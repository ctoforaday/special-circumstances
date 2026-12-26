package fetchcache

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/tessocr"
)

// NOTHING HERE NEEDS THE C STACK. DefaultPageEngine is a variable for exactly this reason:
// the read loops' plumbing — receipts, records, staleness, assembly — is pure Go, and only
// internal/tessocr's own suite exercises the real engine. The fake counts its calls,
// because a page derived twice where a receipt should have served it is a real defect even
// now that the second derivation costs seconds instead of dollars: it can replace text a
// seat already cited from.
type fakeEngine struct {
	// perCall returns the result for the nth call (1-based), so a test can make successive
	// pages differ and can prove which call produced which page.
	perCall func(n int) (tessocr.PageResult, error)
	calls   int
	id      string
}

func (f *fakeEngine) Identity() string {
	if f.id == "" {
		return "fake@test"
	}
	return f.id
}

// AtOnce is 1, so the nth call reads page n.
func (f *fakeEngine) AtOnce() int { return 1 }
func (f *fakeEngine) Close()      {}

func (f *fakeEngine) ReadPage(_ []byte, _ int) (tessocr.PageResult, error) {
	f.calls++
	return f.perCall(f.calls)
}

// textEngine is the common case: a fake whose pages are prose.
func textEngine(perCall func(n int) (string, error)) *fakeEngine {
	return &fakeEngine{perCall: func(n int) (tessocr.PageResult, error) {
		text, err := perCall(n)
		return tessocr.PageResult{Text: text}, err
	}}
}

func withEngine(t *testing.T, e PageEngine) {
	t.Helper()
	prev := DefaultPageEngine
	DefaultPageEngine = e
	t.Cleanup(func() { DefaultPageEngine = prev })
}

// fakeRender writes a render a test controls page by page: arbitrary bytes stand in for
// images (nothing in the read loop decodes them; the receipt key is their hash), and the
// render record binds them exactly as RenderPages would. DPI matters: the read path
// refuses a page outside the 300-600 band its constants are derived over, so these
// fixtures render inside it.
func fakeRender(t *testing.T, run record.Run, sha string, pages [][]byte, dpi float64) RenderRecord {
	t.Helper()
	dir := PagesDir(run, sha)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	rec := RenderRecord{Sha: sha, RenderedAt: time.Now().UTC(), Renderer: "test"}
	for i, b := range pages {
		if err := os.WriteFile(PagePath(run, sha, i+1), b, 0o644); err != nil {
			t.Fatal(err)
		}
		rec.Renders = append(rec.Renders, PageRender{Sha: Sha(b), DPI: AtDPI(dpi), WidthPx: 1, HeightPx: 1})
	}
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(renderRecordPath(run, sha), append(b, '\n'), 0o644); err != nil {
		t.Fatal(err)
	}
	return rec
}

func onePageRender(t *testing.T) (record.Run, string, RenderRecord) {
	t.Helper()
	run := runtest.New(t, t.TempDir())
	sha := "doc-under-test"
	rd := fakeRender(t, run, sha, [][]byte{[]byte("page-one")}, tessocr.RenderDPI)
	return run, sha, rd
}

func threePageRender(t *testing.T) (record.Run, string, RenderRecord) {
	t.Helper()
	run := runtest.New(t, t.TempDir())
	sha := "doc-under-test"
	rd := fakeRender(t, run, sha, [][]byte{[]byte("page-one"), []byte("page-two"), []byte("page-three")}, tessocr.RenderDPI)
	return run, sha, rd
}

// THE RECORD SUPPORTS RE-DERIVATION, and this pins what it must carry to do so: the
// engine identity, the resolution, and the hash of every image read. A field missing here
// is a `reproduce` that cannot run.
func TestAPageIsReadOnceAndTheRecordKeysTheEngine(t *testing.T) {
	fe := textEngine(func(int) (string, error) { return "Hello leaf verification\n", nil })
	withEngine(t, fe)
	run, sha, rd := onePageRender(t)

	got, err := ReadRenderedPages(run, sha, rd)
	if err != nil {
		t.Fatalf("ReadRenderedPages: %v", err)
	}
	if len(got.Pages) != 1 {
		t.Fatalf("Pages = %d, want 1", len(got.Pages))
	}
	if fe.calls != 1 {
		t.Errorf("the engine ran %d times for one page, want 1", fe.calls)
	}

	// THE RE-DERIVATION KEY: engine identity, DPI, and the exact images read.
	gotLo, gotHi := got.DPIRange()
	wantLo, wantHi := rd.DPIRange()
	if got.Engine != "fake@test" || got.ReadAt.IsZero() || gotLo != wantLo || gotHi != wantHi {
		t.Errorf("re-derivation key incomplete: engine=%q readAt=%v dpi=%g-%g", got.Engine, got.ReadAt, gotLo, gotHi)
	}
	if len(got.RenderShas) != 1 || got.RenderShas[0] != rd.Renders[0].Sha {
		t.Error("the reading does not name the exact images it read — a re-render would go unnoticed")
	}

	body, err := os.ReadFile(OCRTextPath(run, sha))
	if err != nil {
		t.Fatalf("assembled text: %v", err)
	}
	if !strings.Contains(string(body), "Hello leaf verification") {
		t.Errorf("assembled text = %q", body)
	}
	if Sha(body) != got.TextSha {
		t.Error("text_sha does not hash the text on disk")
	}

	// The page's own reading sits beside its image, and the record's hash is of that text.
	pageText, err := os.ReadFile(PageTextPath(run, sha, 1))
	if err != nil {
		t.Fatalf("page text was not kept: %v — a citation lands on a page, and a reader "+
			"checking it against the scan wants that page's text beside that page's image", err)
	}
	if Sha(pageText) != got.Pages[0].TextSha {
		t.Error("the page's recorded text_sha does not hash the page text on disk")
	}
	if got.Pages[0].Length != len([]rune(string(pageText))) {
		t.Errorf("Length = %d, want the reading's rune count %d",
			got.Pages[0].Length, len([]rune(string(pageText))))
	}
}

// EVERY PAGE IS READ, IN ORDER, AND THE ASSEMBLY IS THE PAGES. A loop that skipped a page
// or reused one page's text for another would leave the record looking complete.
func TestEveryPageIsReadOnceAndAssembledInOrder(t *testing.T) {
	fe := textEngine(func(n int) (string, error) { return fmt.Sprintf("page %d body", n), nil })
	withEngine(t, fe)
	run, sha, rd := threePageRender(t)

	got, err := ReadRenderedPages(run, sha, rd)
	if err != nil {
		t.Fatalf("ReadRenderedPages: %v", err)
	}
	if fe.calls != 3 || len(got.Pages) != 3 {
		t.Fatalf("%d engine runs for %d recorded pages, want 3 and 3 — one run a page", fe.calls, len(got.Pages))
	}
	text, err := os.ReadFile(OCRTextPath(run, sha))
	if err != nil {
		t.Fatal(err)
	}
	if want := "page 1 body\n\npage 2 body\n\npage 3 body"; string(text) != want {
		t.Errorf("assembled text = %q, want %q", text, want)
	}
	for i := 1; i <= 3; i++ {
		if got.Pages[i-1].Page != i {
			t.Errorf("Pages[%d].Page = %d, want %d", i-1, got.Pages[i-1].Page, i)
		}
	}
}

// AN ENGINE THAT FAILED MUST NOT LOOK LIKE A BLANK PAGE. An empty string is a legitimate
// reading — a blank page reads as nothing — so a failure has to arrive as an error or the
// two are indistinguishable. This is also the path the helper-absent refusal travels.
func TestReadingPropagatesAnEngineFailureRatherThanRecordingAnEmptyPage(t *testing.T) {
	withEngine(t, textEngine(func(int) (string, error) {
		return "", errors.New("engine exploded mid-page")
	}))
	run, sha, rd := onePageRender(t)
	_, err := ReadRenderedPages(run, sha, rd)
	if err == nil {
		t.Fatal("a failing engine produced a reading record")
	}
	if !strings.Contains(err.Error(), "engine exploded") {
		t.Errorf("err = %v, want the engine's own message", err)
	}
	// And nothing was recorded, so a retry is clean.
	if _, ok, _ := ReadReadingRecord(run, sha); ok {
		t.Error("a reading record was written despite the failure")
	}
}

// A BLANK PAGE IS A READING, and must be recorded as one rather than as a failure.
func TestReadingAcceptsAGenuinelyBlankPage(t *testing.T) {
	withEngine(t, textEngine(func(int) (string, error) { return "", nil }))
	run, sha, rd := onePageRender(t)
	got, err := ReadRenderedPages(run, sha, rd)
	if err != nil {
		t.Fatalf("a blank page was treated as a failure: %v", err)
	}
	if got.Pages[0].Length != 0 {
		t.Errorf("Length = %d, want 0 for a blank page", got.Pages[0].Length)
	}
}

// A BLANK PAGE AND A READ THAT PRODUCED NOTHING WRITE DIFFERENT RECEIPTS (#1029). Both come back
// as the same empty text, so text_sha and length are the same bytes; the engine's ink measurement
// is what differs, and it has to reach the receipt AND the record's row, or the honest zero and the
// silent failure are again indistinguishable to everything that reads them.
func TestABlankPageAndACollapsedReadWriteDifferentReceipts(t *testing.T) {
	const blankInk, printedInk = 0.0008, 0.015
	withEngine(t, &fakeEngine{perCall: func(n int) (tessocr.PageResult, error) {
		if n == 1 {
			return tessocr.PageResult{Text: "", InkFraction: blankInk}, nil
		}
		return tessocr.PageResult{Text: "", InkFraction: printedInk}, nil
	}})
	run := runtest.New(t, t.TempDir())
	sha := "doc-under-test"
	rd := fakeRender(t, run, sha, [][]byte{[]byte("blank page"), []byte("printed page")}, tessocr.RenderDPI)
	rec, err := ReadRenderedPages(run, sha, rd)
	if err != nil {
		t.Fatal(err)
	}

	// What came back, without the page's identity (number, pixels, time): the part of a receipt
	// that describes the READ.
	facts := func(page int) map[string]any {
		t.Helper()
		b, err := os.ReadFile(receiptPath(run, sha, page))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		if err := json.Unmarshal(b, &m); err != nil {
			t.Fatal(err)
		}
		for _, k := range []string{"page", "render_sha", "read_at"} {
			delete(m, k)
		}
		return m
	}
	blank, collapsed := facts(1), facts(2)
	if blank["text_sha"] != collapsed["text_sha"] || blank["length"] != collapsed["length"] {
		t.Fatalf("the fixture is meant to be two empty readings: %v and %v", blank, collapsed)
	}
	if fmt.Sprint(blank) == fmt.Sprint(collapsed) {
		t.Errorf("a blank page and a collapsed read wrote the same receipt: %v", blank)
	}
	if blank["ink_fraction"] != blankInk || collapsed["ink_fraction"] != printedInk {
		t.Errorf("receipt ink_fraction = %v and %v, want the engine's %v and %v",
			blank["ink_fraction"], collapsed["ink_fraction"], blankInk, printedInk)
	}
	if got := []float64{rec.Pages[0].InkFraction, rec.Pages[1].InkFraction}; got[0] != blankInk || got[1] != printedInk {
		t.Errorf("reading record ink = %v, want [%v %v] — the row must carry what the receipt measured", got, blankInk, printedInk)
	}
}

// A ZERO INK FRACTION IS WRITTEN, NOT OMITTED: a page measured at no ink and a receipt that never
// measured are different facts, and omitempty would make them the same absent key.
func TestAZeroInkFractionIsWritten(t *testing.T) {
	withEngine(t, textEngine(func(int) (string, error) { return "", nil }))
	run, sha, rd := onePageRender(t)
	if _, err := ReadRenderedPages(run, sha, rd); err != nil {
		t.Fatal(err)
	}
	read := func(path string, into any) {
		t.Helper()
		b, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(b, into); err != nil {
			t.Fatal(err)
		}
	}
	var receipt map[string]any
	read(receiptPath(run, sha, 1), &receipt)
	var reading struct {
		Pages []map[string]any `json:"pages"`
	}
	read(readingRecordPath(run, sha), &reading)
	for name, row := range map[string]map[string]any{"receipt": receipt, "reading record row": reading.Pages[0]} {
		if v, ok := row["ink_fraction"]; !ok || v != 0.0 {
			t.Errorf("the %s states ink_fraction %v (present: %v), want an explicit 0", name, v, ok)
		}
	}
}

// WHAT THE ENGINE REMOVED IS ON THE RECEIPT AND THE RECORD'S ROW, AND SO IS "NOTHING" (#1030). A
// page that lost two rule lines states both as they were read; a page that lost none states an
// empty list, because an absent key is what a receipt written by nobody would also say.
func TestRemovedLinesReachTheReceiptAndTheRecord(t *testing.T) {
	removed := []string{"9S SS SSS SS 9539", "rer oe [orem fr f rr rr sf errr ferret eer"}
	withEngine(t, &fakeEngine{perCall: func(n int) (tessocr.PageResult, error) {
		if n == 1 {
			return tessocr.PageResult{Text: "Machine Tool 2.8 3.4", RemovedLines: removed}, nil
		}
		return tessocr.PageResult{Text: "prose"}, nil
	}})
	run := runtest.New(t, t.TempDir())
	sha := "doc-under-test"
	rd := fakeRender(t, run, sha, [][]byte{[]byte("ruled page"), []byte("prose page")}, tessocr.RenderDPI)
	rec, err := ReadRenderedPages(run, sha, rd)
	if err != nil {
		t.Fatal(err)
	}
	for page, want := range map[int][]string{1: removed, 2: {}} {
		b, err := os.ReadFile(receiptPath(run, sha, page))
		if err != nil {
			t.Fatal(err)
		}
		var receipt map[string]json.RawMessage
		if err := json.Unmarshal(b, &receipt); err != nil {
			t.Fatal(err)
		}
		var got []string
		if err := json.Unmarshal(receipt["removed_lines"], &got); err != nil || got == nil || fmt.Sprint(got) != fmt.Sprint(want) {
			t.Errorf("page %d receipt removed_lines = %s (%v), want %q", page, receipt["removed_lines"], err, want)
		}
		if got := rec.Pages[page-1].RemovedLines; fmt.Sprint(got) != fmt.Sprint(want) || got == nil {
			t.Errorf("page %d record row removed_lines = %#v, want %#v", page, got, want)
		}
	}
	b, err := os.ReadFile(readingRecordPath(run, sha))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"removed_lines": []`) || !strings.Contains(string(b), removed[1]) {
		t.Errorf("reading.json does not carry both pages' removed_lines:\n%s", b)
	}
}

// THE STORED TEXT IS TIDIED AT ITS EDGES AND UNTOUCHED IN ITS MIDDLE.
//
// Line endings and trailing whitespace are noise in an artifact about to be cited from.
// Paragraph structure is not noise — it is how the page reads, and flattening it would be
// this normalisation editing the content instead of tidying it.
func TestStoredTextSettlesLineEndingsButKeepsParagraphStructure(t *testing.T) {
	withEngine(t, textEngine(func(int) (string, error) {
		return "  line one   \r\n\r\nline two\n\n  ", nil
	}))
	run, sha, rd := onePageRender(t)
	if _, err := ReadRenderedPages(run, sha, rd); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(PageTextPath(run, sha, 1))
	if err != nil {
		t.Fatal(err)
	}
	if want := "line one\n\nline two"; string(got) != want {
		t.Errorf("stored text = %q, want %q — CRLF and trailing space settled, the paragraph "+
			"break between them kept", got, want)
	}
}

// THE ENGINE'S CONSTANTS ARE PER-DPI FACTS, so a render at another resolution is refused
// by name rather than read with thresholds tuned for different pixels — that failure
// would be a quiet misdetection, not an error.
func TestReadingRefusesARenderAtAnotherResolution(t *testing.T) {
	fe := textEngine(func(int) (string, error) { return "x", nil })
	withEngine(t, fe)
	run := runtest.New(t, t.TempDir())
	sha := "doc-under-test"
	rd := fakeRender(t, run, sha, [][]byte{[]byte("page-one")}, 200)

	_, err := ReadRenderedPages(run, sha, rd)
	if err == nil {
		t.Fatal("a 200-DPI render was read, and 200 is below the band the constants are derived over")
	}
	// The refusal names the render's resolution, the band, and the way out. The BAND rather than one
	// number since #1031: a scan is read at its own resolution, and what stays refused is a render
	// outside the range that derivation was measured over.
	for _, want := range []string{"200", "300", "600", "derived over", "re-render"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal = %q, want it to mention %q", err, want)
		}
	}
	if fe.calls != 0 {
		t.Errorf("the engine ran %d times over a refused render", fe.calls)
	}
}

// THE BUDGET REFUSES; IT DOES NOT TRUNCATE — and it is denominated in DISK, which is what
// remains bounded now that a page is local compute rather than a model call. Both
// directions of the boundary are pinned, with the arithmetic restated so a change has to
// face it.
func TestRenderBudgetRefusesByStatedArithmetic(t *testing.T) {
	pagesAtBudget := MaxRenderBudgetBytes / approxPageBytesAt300DPI // ~2995 at 1 GB / 350 KB
	if err := renderWithinDiskBudget(pagesAtBudget, tessocr.RenderDPI); err != nil {
		t.Errorf("a document at the budget was refused: %v", err)
	}
	err := renderWithinDiskBudget(pagesAtBudget+1, tessocr.RenderDPI)
	if err == nil {
		t.Fatal("a document over the disk budget was accepted")
	}
	for _, want := range []string{"budget", "nothing was rendered", "KB a page"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal = %q, want it to mention %q", err, want)
		}
	}
	// The estimate scales with the square of the resolution: at 400 DPI the same budget
	// holds (400/300)² ≈ 1.78× fewer pages.
	if err := renderWithinDiskBudget(pagesAtBudget, 400); err == nil {
		t.Error("the 300-DPI page count fit at 400 DPI — the resolution-squared scaling is gone")
	}
	// And the 534-page CJK chart that motivated the OLD cap now fits: it was always a
	// disk question wearing a billing cap.
	if err := renderWithinDiskBudget(534, tessocr.RenderDPI); err != nil {
		t.Errorf("534 pages at 300 DPI (~187 MB) was refused: %v", err)
	}
}

func TestReadReadingRecordReportsAbsenceAndRefusesAMisfiledRecord(t *testing.T) {
	run := runtest.New(t, t.TempDir())
	if _, ok, err := ReadReadingRecord(run, "never-read"); err != nil || ok {
		t.Errorf("ReadReadingRecord on an unread document = (%v, %v), want (false, nil)", ok, err)
	}
	if err := os.MkdirAll(PagesDir(run, "x"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(readingRecordPath(run, "x"), []byte(`{"sha":"someone-else"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ReadReadingRecord(run, "x"); err == nil || !strings.Contains(err.Error(), "names document") {
		t.Errorf("a record naming another document was accepted: %v", err)
	}
}

// THE GRID BRANCH'S FACTS ARE FIELDS ON THE PAGE ROW — table, rotation, the detector's
// intersection count, the reconstruction stats, and the stated fallback — because
// confidence inferred from the emitted table's shape is exactly what the plan forbids.
func TestTableAndReconstructionFactsLandOnTheRecord(t *testing.T) {
	recon := &tessocr.Stats{
		ColumnsFound: 11, SubColumnsFound: 11, RowsFound: 35, HeaderNamesFound: 11,
		MarksTotal: 191, MarksPlaced: 189, MarksUnplaced: 2, PSMDisagreement: 0.1,
	}
	fe := &fakeEngine{perCall: func(n int) (tessocr.PageResult, error) {
		switch n {
		case 1:
			return tessocr.PageResult{Text: "prose page"}, nil
		case 2:
			return tessocr.PageResult{
				Text: "| corner | H |\n|---|---|\n| row | X |", Table: true, RotatedPage: true,
				Grid:           tessocr.GridStats{HPix: 20000, VPix: 9000, Intersections: 432},
				Reconstruction: recon,
			}, nil
		default:
			return tessocr.PageResult{
				Text: "fallback prose", Table: true,
				Grid:     tessocr.GridStats{HPix: 16000, VPix: 5000, Intersections: 120},
				Fallback: "grid detected but the TSV held no mark tokens; page kept as plain text",
			}, nil
		}
	}}
	withEngine(t, fe)
	run, sha, rd := threePageRender(t)

	rec, err := ReadRenderedPages(run, sha, rd)
	if err != nil {
		t.Fatal(err)
	}
	if rec.TablePages() != 2 {
		t.Errorf("TablePages = %d, want 2", rec.TablePages())
	}
	p1, p2, p3 := rec.Pages[0], rec.Pages[1], rec.Pages[2]
	if p1.Table || p1.Reconstruction != nil || p1.GridIntersections != 0 {
		t.Errorf("the prose page carries grid facts: %+v", p1)
	}
	if !p2.Table || !p2.RotatedPage || p2.GridIntersections != 432 {
		t.Errorf("page 2 = %+v, want table+rotated with the measured intersections", p2)
	}
	if p2.Reconstruction == nil || p2.Reconstruction.MarksPlaced != 189 {
		t.Fatalf("page 2 reconstruction = %+v, want the engine's stats", p2.Reconstruction)
	}
	if got := p2.Reconstruction.ExpectedIntersections(); got != 432 {
		t.Errorf("ExpectedIntersections = %d, want (35+1)x(11+1) = 432 — the denominator "+
			"readers compare grid_intersections against", got)
	}
	if !p3.Table || p3.ReconstructionFallback == "" || !strings.Contains(p3.ReconstructionFallback, "plain text") {
		t.Errorf("page 3 = %+v, want the fallback STATED on the record", p3)
	}

	// AND THEY SURVIVE A RESUME FROM RECEIPTS ALONE: with the record gone, a re-run
	// reconstructs every page row — grid facts included — without running the engine.
	if err := os.Remove(readingRecordPath(run, sha)); err != nil {
		t.Fatal(err)
	}
	poisoned := &fakeEngine{perCall: func(int) (tessocr.PageResult, error) {
		return tessocr.PageResult{}, errors.New("must not be asked")
	}}
	withEngine(t, poisoned)
	again, err := ReadRenderedPages(run, sha, rd)
	if err != nil {
		t.Fatal(err)
	}
	if poisoned.calls != 0 {
		t.Errorf("reconstruction from receipts ran the engine %d times, want 0", poisoned.calls)
	}
	q2 := again.Pages[1]
	if !q2.Table || !q2.RotatedPage || q2.GridIntersections != 432 || q2.Reconstruction == nil ||
		q2.Reconstruction.MarksPlaced != 189 {
		t.Errorf("grid facts did not survive the receipt round-trip: %+v", q2)
	}
	if again.Pages[2].ReconstructionFallback == "" {
		t.Error("the stated fallback did not survive the receipt round-trip")
	}
}

// EVERY TABLE PAGE NAMES THE PATH THAT FOUND ITS RULES (#1027), and the check lives at the
// PROJECTION, where the fact crosses from the receipt to the record's row.
//
// That is the site this repository has already been bitten at: #1058 added a per-page DPI, the
// projection did not carry it, and every page recorded dpi 0 while each row still read as complete.
// A field nothing asserts is a field that can stop being written, so the assertion is here rather
// than over hand-built values a unit test constructs and the engine never produces.
//
// The invariant itself is the one D6 exists for: RuleSource's zero value denotes NO VERDICT, never
// the detector. A page with Table set and no RuleSource is a defect, and this refuses it.
func TestEveryTablePageNamesItsRuleSource(t *testing.T) {
	for _, tc := range []struct {
		name string
		res  tessocr.PageResult
		want tessocr.RuleSource
	}{
		{"a prose page names no path", tessocr.PageResult{Text: "prose"}, ""},
		{
			"a detector page", tessocr.PageResult{
				Text: "t", Table: true, RuleSource: tessocr.RuleSourceDetector,
				Grid: tessocr.GridStats{Intersections: 432},
			}, tessocr.RuleSourceDetector,
		},
		{
			"a repaired page", tessocr.PageResult{
				Text: "t", Table: true, RuleSource: tessocr.RuleSourceRepair, RepairedCrossings: 64,
			}, tessocr.RuleSourceRepair,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res := tc.res
			fe := &fakeEngine{perCall: func(int) (tessocr.PageResult, error) { return res, nil }}
			withEngine(t, fe)
			run, sha, rd := onePageRender(t)

			rec, err := ReadRenderedPages(run, sha, rd)
			if err != nil {
				t.Fatal(err)
			}
			got := rec.Pages[0]
			if got.RuleSource != tc.want {
				t.Errorf("RuleSource = %q, want %q — the projection dropped it between the receipt "+
					"and the row, which is how #1058 recorded dpi 0 on every page", got.RuleSource, tc.want)
			}
			if got.Table && got.RuleSource == "" {
				t.Errorf("page reads as a table and names no path that found its rules: %+v — an "+
					"empty RuleSource denotes NO VERDICT, so this row claims a table nobody detected", got)
			}
			if got.RepairedCrossings != res.RepairedCrossings {
				t.Errorf("RepairedCrossings = %d, want %d", got.RepairedCrossings, res.RepairedCrossings)
			}
		})
	}
}

// WINDOWS RENAME CONTENTION (nightly run 41293190037, seed 7). MoveFileEx with
// MOVEFILE_REPLACE_EXISTING returns ERROR_ACCESS_DENIED (5) or ERROR_SHARING_VIOLATION (32)
// when another process is reading or replacing dst at the same moment; a directory at dst
// returns ERROR_ACCESS_DENIED permanently and must fail without retrying.
func TestWriteReplacingWaitsOutTransientWindowsRenameLocks(t *testing.T) {
	prevRename, prevOS, prevBudget := renameFile, transientRenameOS, renameBusyBudget
	t.Cleanup(func() {
		renameFile, transientRenameOS, renameBusyBudget = prevRename, prevOS, prevBudget
	})
	transientRenameOS = "windows"
	renameBusyBudget = 50 * time.Millisecond

	t.Run("transient access denied and sharing violation succeed on retry", func(t *testing.T) {
		dir := t.TempDir()
		dst := filepath.Join(dir, "p0001.png")
		if err := os.WriteFile(dst, []byte("old"), 0o644); err != nil {
			t.Fatal(err)
		}
		calls := 0
		renameFile = func(from, to string) error {
			calls++
			switch calls {
			case 1:
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: winErrorAccessDenied}
			case 2:
				return &os.LinkError{Op: "rename", Old: from, New: to, Err: winErrorSharingViolation}
			default:
				return os.Rename(from, to)
			}
		}
		if err := writeReplacing(dst, []byte("new")); err != nil {
			t.Fatalf("writeReplacing failed under transient lock: %v", err)
		}
		if calls != 3 {
			t.Errorf("renameFile calls = %d, want 3", calls)
		}
		got, err := os.ReadFile(dst)
		if err != nil || string(got) != "new" {
			t.Errorf("dst = %q (%v), want \"new\"", got, err)
		}
		assertNoTempDebris(t, dir, "p0001.png")
	})

	t.Run("a directory at dst fails once without retrying and cleans up", func(t *testing.T) {
		dir := t.TempDir()
		dst := filepath.Join(dir, "p0001.png")
		if err := os.MkdirAll(filepath.Join(dst, "occupied"), 0o755); err != nil {
			t.Fatal(err)
		}
		calls := 0
		renameFile = func(from, to string) error {
			calls++
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: winErrorAccessDenied}
		}
		if err := writeReplacing(dst, []byte("new")); err == nil {
			t.Fatal("writeReplacing onto a directory reported success")
		}
		if calls != 1 {
			t.Errorf("renameFile calls = %d, want 1 (a directory at dst is not transient)", calls)
		}
		assertNoTempDebris(t, dir, "p0001.png")
	})

	t.Run("an exhausted budget returns the error and cleans up", func(t *testing.T) {
		dir := t.TempDir()
		dst := filepath.Join(dir, "p0001.png")
		renameBusyBudget = 5 * time.Millisecond
		calls := 0
		renameFile = func(from, to string) error {
			calls++
			return &os.LinkError{Op: "rename", Old: from, New: to, Err: winErrorAccessDenied}
		}
		if err := writeReplacing(dst, []byte("new")); !errors.Is(err, winErrorAccessDenied) {
			t.Fatalf("err = %v, want winErrorAccessDenied", err)
		}
		if calls < 2 {
			t.Errorf("renameFile calls = %d, want at least 2 attempts before budget expiry", calls)
		}
		assertNoTempDebris(t, dir, "")
	})
}

func TestWriteReplacingSurvivesConcurrentWriters(t *testing.T) {
	dir := t.TempDir()
	dst := filepath.Join(dir, "p0001.png")
	var wg sync.WaitGroup
	errs := make(chan error, 64)
	for w := range 8 {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for iter := range 8 {
				payload := fmt.Appendf(nil, "concurrent page image bytes worker=%d iter=%d", worker, iter)
				if err := writeReplacing(dst, payload); err != nil {
					errs <- err
					return
				}
			}
		}(w)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent writeReplacing: %v", err)
	}
	got, err := os.ReadFile(dst)
	if err != nil || !strings.HasPrefix(string(got), "concurrent page image bytes worker=") {
		t.Errorf("dst = %q (%v), want a complete worker payload", got, err)
	}
	assertNoTempDebris(t, dir, "p0001.png")
}

func assertNoTempDebris(t *testing.T, dir, keep string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if e.Name() != keep {
			t.Errorf("temp debris left behind: %s", e.Name())
		}
	}
}
