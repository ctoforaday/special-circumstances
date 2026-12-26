package fetchcache

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/tessocr"
)

// Reading a rendered page is the second half of #644 — and since plans/local-ocr.md it is
// LOCAL: tesseract + leptonica in the standalone `feov-ocr` helper, no model, no
// credentials, no network, no filter. What used to be the expensive, uncorroborated half
// of the pipeline is now the cheap, re-derivable one.
//
// THE READING RE-DERIVES, WHICH IS THE PROPERTY THE MODEL READER HAD TO DISCLAIM. A model
// re-reading the same page returned different bytes, so its record could offer only an
// attestation of provenance — which model, when, against which image hashes — and had to
// say plainly that nothing corroborated it. A deterministic engine restores #636's
// extractor model: the record keys the reading to the engine identity (tessocr.Identity():
// library pins, language data and a hash of the engine's own source), and the same engine
// over the same pixels returns the same bytes, so an audit can re-run the read and compare
// hashes instead of taking anyone's word. That is strictly stronger than the
// one-pass/corroboration argument this comment used to carry, and it is why the token
// fields, the call-count economics and the content-filter machinery are gone from this
// file rather than merely disused.

// PageEngine turns one page image into a reading — text for prose, a reconstructed table
// with stats where a ruled grid fires. It is an interface for the reason the extractor
// is a variable: the command layer's tests exercise the read loops' plumbing with a
// pure-Go fake, and production calls the standalone `feov-ocr` helper.
//
// It returns an error when it could not read: an empty Text is a legitimate reading (a
// blank page) and must never be how a failure arrives. When the helper is absent
// every call fails with the engine-absent error, loudly.
type PageEngine interface {
	// ReadPage reads one page rendered at dpi. The resolution is a parameter because a scan is
	// read at ITS OWN resolution (#1031): the grid thresholds are derived per page through
	// tessocr.GridFor rather than assumed to be the 300-DPI tune, and the geometry below the
	// detector is fed measurements converted into the space its constants were fitted in (#1074).
	ReadPage(png []byte, dpi int) (tessocr.PageResult, error)
	// AtOnce is how many ReadPage calls may run at once.
	AtOnce() int
	// Close ends what the engine started and is not using. A later ReadPage starts it again.
	Close()
	// Identity keys the reading record — the #636 extractor model. Same identity, same
	// pixels, same bytes; a reading whose recorded identity matches this engine's is
	// re-derivable by it.
	Identity() string
}

// DefaultPageEngine is the process-wide engine. A test replaces it; production never does.
var DefaultPageEngine PageEngine = &TessocrPageEngine{}

// pagesPerEngine is how many pages one feov-ocr process reads before another takes its place. A process
// holds more the more pages it has read (about 200 MB after this many), and starting one takes 14 ms.
const pagesPerEngine = 25

// TessocrPageEngine is the production engine: up to AtOnce processes of the standalone `feov-ocr`
// helper (tesseract + leptonica, statically linked into the helper), each reading one page at a time,
// because a helper answers one request at a time and its TessBaseAPI carries per-recognition state. A
// process is started when a page finds none free, and reads page after page (pagesPerEngine). The zero
// value is ready to use.
type TessocrPageEngine struct {
	once   sync.Once
	places chan struct{} // one for each page being read

	mu   sync.Mutex
	free []*pooledEngine
}

type pooledEngine struct {
	*tessocr.Engine
	pages int
}

func (t *TessocrPageEngine) Identity() string { return tessocr.Identity() }

func (t *TessocrPageEngine) ReadPage(png []byte, dpi int) (tessocr.PageResult, error) {
	t.once.Do(func() { t.places = make(chan struct{}, t.AtOnce()) })
	t.places <- struct{}{}
	defer func() { <-t.places }()
	en, err := t.take()
	if err != nil {
		return tessocr.PageResult{}, engineAbsentLoudly(err)
	}
	defer t.put(en)
	res, err := en.ReadPage(png, tessocr.GridFor(dpi))
	if err != nil {
		return tessocr.PageResult{}, engineAbsentLoudly(err)
	}
	return res, nil
}

func (t *TessocrPageEngine) AtOnce() int { return tessocr.AtOnce() }

// take is a free engine, or a new one when none is free.
func (t *TessocrPageEngine) take() (*pooledEngine, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if n := len(t.free); n > 0 {
		en := t.free[n-1]
		t.free = t.free[:n-1]
		return en, nil
	}
	en, err := tessocr.New()
	if err != nil {
		return nil, err
	}
	return &pooledEngine{Engine: en}, nil
}

// put frees an engine for the next page, or closes one that has read its share.
func (t *TessocrPageEngine) put(en *pooledEngine) {
	en.pages++
	if en.pages >= pagesPerEngine {
		_ = en.Close() // the page is read; how its helper left says nothing about it
		return
	}
	t.mu.Lock()
	defer t.mu.Unlock()
	t.free = append(t.free, en)
}

// Close ends the free engines' helpers. One that is reading a page is freed after it.
func (t *TessocrPageEngine) Close() {
	t.mu.Lock()
	free := t.free
	t.free = nil
	t.mu.Unlock()
	for _, en := range free {
		_ = en.Close() // as in put
	}
}

// engineAbsentLoudly turns the helper-absent refusal into the sentence a seat reads in
// ocr_reason. The wrap matters because that reason is the ONLY thing standing between
// "this binary cannot read scans" and a seat concluding the source itself is unreadable
// — and an empty reading in place of this error would be the plausible zero
// [[facts-are-fields]] names.
func engineAbsentLoudly(err error) error {
	return err
}

// Disk-denominated render budget. The old cap was denominated in MODEL CALLS ("a page is
// a model call") and left with the model; what remains bounded is the disk a render can
// fill by typo. The arithmetic: a letter-size grayscale scan page measures ~350 KB of PNG
// at 300 DPI, the floor a page renders at, so the 1 GB budget is ~3000 pages there — the 534-page Unicode CJK
// chart that motivated the old cap estimates to ~187 MB and now renders, which is the
// point: it was always a disk question wearing a billing cap. Cost scales with the square
// of the resolution, so the estimate does too.
const (
	approxPageBytesAt300DPI = 350 << 10
	MaxRenderBudgetBytes    = 1 << 30
)

// renderWithinDiskBudget refuses a document whose full render would exceed the budget,
// by name and before any page is rasterised.
func renderWithinDiskBudget(pages int, dpi float64) error {
	est := int64(pages) * approxPageBytesAt300DPI * int64(dpi) * int64(dpi) / (300 * 300)
	if est <= MaxRenderBudgetBytes {
		return nil
	}
	return fmt.Errorf("%d pages at %g DPI estimate to %d MB of page images (~%d KB a page at "+
		"300 DPI, scaled by resolution squared), over the %d MB render budget; nothing was "+
		"rendered — render a subset, or raise the budget deliberately: this refuses rather "+
		"than filling the disk and calling it the document",
		pages, dpi, est>>20, approxPageBytesAt300DPI>>10, MaxRenderBudgetBytes>>20)
}

// PageReading is what the engine produced for one page.
type PageReading struct {
	// Page is 1-based, matching PagePath and how a document is cited.
	Page int `json:"page"`
	// TextSha is the sha256 of this page's reading. The text itself is on disk beside
	// the image; the hash keeps the record small and makes a changed page visible.
	TextSha string `json:"text_sha"`
	// Length is the reading's length in runes — a cheap shape check on a page that came
	// back far shorter than its neighbours, which is what a truncation looks like.
	Length int `json:"length"`
	// InkFraction is the share of the page's pixels that are ink, measured by the engine without
	// recognition (tessocr.PageResult.InkFraction). It is what an empty reading is read against: a
	// Length of 0 beside an ink fraction near zero is a blank page, and the same Length beside ink is
	// a read that produced nothing (#1029). Never omitted — a zero here is a measurement.
	InkFraction float64 `json:"ink_fraction"`
	// DPI is the resolution THIS page was rendered and read at, and part of the re-derivation
	// key: the grid constants are derived from it (tessocr.GridFor). It sits on the page rather
	// than on the document because a scan is read at its own resolution (#1031), and a document
	// that mixes them has no single number that is true of every page.
	DPI float64 `json:"dpi"`
	// Table reports the grid detector fired on this page. Kept even when reconstruction
	// fell back: a grid that was seen and could not be rebuilt is a different fact from
	// no grid.
	Table bool `json:"table,omitempty"`
	// RotatedPage reports the page read better rotated 90° clockwise — a landscape table
	// on a portrait scan — and that the reading came from the rotated pixels.
	RotatedPage bool `json:"rotated_page,omitempty"`
	// GridIntersections is the detector's measured rule-crossing count AT THE PAGE'S OWN
	// RESOLUTION, the OCR-independent denominator: compared against
	// Reconstruction.ExpectedIntersections(), a lattice far larger than the
	// reconstruction accounts for means the OCR dropped grid content leptonica can still
	// see — and past tessocr.MaxIntersectionRatio the reconstruction is discarded, which
	// ReconstructionFallback then states.
	//
	// THE COMPARISON IS NOT MADE IN THESE UNITS, and the field says so rather than leaving a
	// reader to divide two numbers that do not divide. Crossings are PIXELS and scale with the
	// square of the resolution; ExpectedIntersections counts lattice POINTS and does not scale at
	// all, so the ratio is taken after converting the crossings to 300 DPI (#1074). This field is
	// what the detector measured; ReconstructionFallback prints what the gate compared.
	GridIntersections int `json:"grid_intersections,omitempty"`
	// RuleSource names the path whose rules this page's lattice was built from: the detector, or
	// the dashed-rule repair (#1027). A page with Table set and no RuleSource is a defect, not a
	// detector page — the zero value denotes NO VERDICT, because inferring the common case from an
	// empty field is how a missing fact comes to read like the ordinary one.
	RuleSource tessocr.RuleSource `json:"rule_source,omitempty"`
	// RepairedCrossings counts where the repaired rules MEET — crossing POINTS in the 300-DPI
	// space, over the filtered rules the lattice was actually built from. It is not
	// GridIntersections, which counts crossing PIXELS at the page's own resolution and, on a
	// repaired page, is the detector's zero: a number indistinguishable from a page with no rules.
	RepairedCrossings int `json:"repaired_crossings,omitempty"`
	// Reconstruction is the grid branch's confidence, a FIELD rather than something
	// inferred from the emitted table's shape (plan §II). Nil on prose pages and on grid
	// pages whose TSV held no marks at all.
	Reconstruction *tessocr.Stats `json:"reconstruction,omitempty"`
	// ReconstructionFallback states why a fired grid's reconstruction was not used as the
	// page text — a bad reconstruction must never read as a good one, and this field is
	// where it says so.
	ReconstructionFallback string `json:"reconstruction_fallback,omitempty"`

	// TextCells is what the rules' own cells recovered on a page whose marks did not answer
	// (#932): the lattice's shape and how much of the page it explained. Absent when the mark
	// reconstruction stood, and absent when the cells were refused — TextCellFallback says why,
	// and one of the two is always present on a table page that is not a mark grid.
	TextCells *tessocr.CellStats `json:"text_cells,omitempty"`
	// TextCellFallback states why the rules' cells were not used as the page text either.
	TextCellFallback string `json:"text_cell_fallback,omitempty"`

	// RemovedLines is every line the engine read and this page's text does not carry, as it was
	// read: letters and digits in boxes far wider than they can fill — a rule, a leader, a script
	// the language data does not hold, read as characters (tessocr.PageResult.RemovedLines,
	// #1030). Their count is the removal's size; their text is what lets a quote of one be
	// refused as removed (LocateSourceSpan) rather than as a misquote. Never omitted: an empty list is
	// the engine saying it removed nothing.
	RemovedLines []string `json:"removed_lines"`
}

// pageReceipt is one page's provenance row: what was rendered, what read it, and what
// came back. Receipts are written as the loop runs — the reading record is a PROJECTION
// of them, assembled last (#757) — so a crash mid-document leaves rows a re-run validates
// page by page. Their original resume purpose (protecting model spend) retired with the
// model; what keeps them is the render-sha validation, which is what guarantees a reading
// is never served for pixels it did not come from.
type pageReceipt struct {
	Page      int       `json:"page"`
	RenderSha string    `json:"render_sha"`
	DPI       float64   `json:"dpi"`
	Engine    string    `json:"engine"`
	ReadAt    time.Time `json:"read_at"`
	TextSha   string    `json:"text_sha"`
	Length    int       `json:"length"`
	// InkFraction is PageReading.InkFraction, measured when the page was read.
	InkFraction float64 `json:"ink_fraction"`

	Table                  bool               `json:"table,omitempty"`
	RuleSource             tessocr.RuleSource `json:"rule_source,omitempty"`
	RotatedPage            bool               `json:"rotated_page,omitempty"`
	GridIntersections      int                `json:"grid_intersections,omitempty"`
	RepairedCrossings      int                `json:"repaired_crossings,omitempty"`
	Reconstruction         *tessocr.Stats     `json:"reconstruction,omitempty"`
	ReconstructionFallback string             `json:"reconstruction_fallback,omitempty"`

	TextCells        *tessocr.CellStats `json:"text_cells,omitempty"`
	TextCellFallback string             `json:"text_cell_fallback,omitempty"`

	// RemovedLines is PageReading.RemovedLines; written as [] when the page lost nothing.
	RemovedLines []string `json:"removed_lines"`
}

// pageReading projects the receipt's page-level facts into the record's row — one
// projection, used by both read loops, so the two cannot select different fields.
func (r pageReceipt) pageReading() PageReading {
	return PageReading{
		Page: r.Page, TextSha: r.TextSha, Length: r.Length, InkFraction: r.InkFraction, DPI: r.DPI,
		Table: r.Table, RuleSource: r.RuleSource, RotatedPage: r.RotatedPage,
		GridIntersections: r.GridIntersections, RepairedCrossings: r.RepairedCrossings,
		Reconstruction: r.Reconstruction, ReconstructionFallback: r.ReconstructionFallback,
		TextCells: r.TextCells, TextCellFallback: r.TextCellFallback,
		RemovedLines: r.RemovedLines,
	}
}

// receiptPath is one page's receipt, beside its text.
func receiptPath(run record.Run, sha string, n int) string {
	return filepath.Join(PagesDir(run, sha), fmt.Sprintf("p%04d.receipt.json", n))
}

// readReceipt returns a page's receipt, and whether one exists. A malformed receipt is an
// ERROR, never an absence: treated as absence it would silently redo work over a row
// somebody may already have cited from — the same rule every record reader here follows.
func readReceipt(run record.Run, sha string, n int) (pageReceipt, bool, error) {
	b, err := os.ReadFile(receiptPath(run, sha, n))
	if os.IsNotExist(err) {
		return pageReceipt{}, false, nil
	}
	if err != nil {
		return pageReceipt{}, false, err
	}
	var r pageReceipt
	if err := json.Unmarshal(b, &r); err != nil {
		return pageReceipt{}, false, fmt.Errorf("receipt for page %d of %s is unreadable: %w — "+
			"`ocr read --force` discards receipts and reads again", n, sha, err)
	}
	return r, true, nil
}

// ClearReceipts removes every receipt, which is what `ocr read --force` means: discard
// the rows and derive everything again. Force is cheap now — seconds of local compute —
// but it keeps its meaning, because the receipts are also what a citation's provenance
// hangs on and discarding them must stay a deliberate act.
func ClearReceipts(run record.Run, sha string) error {
	matches, err := filepath.Glob(filepath.Join(PagesDir(run, sha), "p????.receipt.json"))
	if err != nil {
		return err
	}
	for _, m := range matches {
		if err := os.Remove(m); err != nil {
			return err
		}
	}
	return nil
}

// readPageStep is the ONE per-page act both loops share — the deliberate `ocr read` over
// rendered images and fetch's fused rasterise-and-read (#679 required them identical, and
// a copy would let them drift on semantics that took a plan to settle).
//
// Given the page's PNG bytes as rendered NOW, it: reuses a receipt whose render sha and
// engine identity match — the reading re-derives, so a matching receipt IS the reading —
// after verifying the text on disk still matches the receipt's hash; otherwise runs the
// engine. Text first, receipt second, so a crash between the two leaves a page that
// re-reads rather than a receipt naming text that was never written.
func readPageStep(run record.Run, sha string, page int, png []byte, dpi float64) (pageReceipt, string, error) {
	renderSha := Sha(png)
	if r, ok, err := readReceipt(run, sha, page); err != nil {
		return pageReceipt{}, "", err
	} else if ok && r.RenderSha == renderSha && r.Engine == DefaultPageEngine.Identity() {
		b, rerr := os.ReadFile(PageTextPath(run, sha, page))
		if rerr != nil || Sha(b) != r.TextSha {
			return pageReceipt{}, "", fmt.Errorf("page %d of %s has a receipt but its text is missing or "+
				"altered (%v) — the pair is corrupt; `ocr read --force` discards receipts and reads again",
				page, sha, rerr)
		}
		return r, string(b), nil
	}

	// THE THRESHOLDS TAKE A WHOLE NUMBER AND THE RASTER DOES NOT (#1105). GridFor derives lengths
	// and areas, and 350 against 350.207 moves SEL by a tenth of a pixel — immaterial. What was NOT
	// immaterial was rounding before the RENDER, where the same tenth of a pixel resampled the
	// scan. So the rounding happens here, where it costs nothing, and the record keeps the exact
	// resolution the page was rasterised at.
	res, rerr := DefaultPageEngine.ReadPage(png, int(dpi+0.5))
	if rerr != nil {
		// AN ENGINE ERROR IS AN ERROR, NOT AN EMPTY PAGE — including the helper-absent
		// refusal, which must reach the operator as a sentence, never as a blank reading.
		return pageReceipt{}, "", rerr
	}

	if err := writePageEvidence(run, sha, page, res); err != nil {
		return pageReceipt{}, "", err
	}
	norm := tessocr.NormalizeReading(res.Text)
	if err := writeReplacing(PageTextPath(run, sha, page), []byte(norm)); err != nil {
		return pageReceipt{}, "", err
	}
	r := pageReceipt{
		Page: page, RenderSha: renderSha, DPI: dpi, Engine: DefaultPageEngine.Identity(),
		ReadAt: time.Now().UTC(), TextSha: Sha([]byte(norm)), Length: len([]rune(norm)),
		InkFraction: res.InkFraction,
		Table:       res.Table, RotatedPage: res.RotatedPage,
		Reconstruction: res.Reconstruction, ReconstructionFallback: res.Fallback,
		TextCells: res.TextCells, TextCellFallback: res.TextCellFallback,
		RemovedLines: append([]string{}, res.RemovedLines...),
	}
	if res.Table {
		r.GridIntersections = res.Grid.Intersections
		r.RuleSource = res.RuleSource
		r.RepairedCrossings = res.RepairedCrossings
	}
	b, err := json.MarshalIndent(r, "", "  ")
	if err != nil {
		return pageReceipt{}, "", err
	}
	if err := writeReplacing(receiptPath(run, sha, page), append(b, '\n')); err != nil {
		return pageReceipt{}, "", err
	}
	return r, norm, nil
}

// pageRead is what one page came to: its receipt, its text, and the hash of the image it was read from.
type pageRead struct {
	receipt pageReceipt
	text    string
	sha     string
}

// readPages reads pages 1 to n, as many at once as the engine takes, and returns them in page order.
// page makes one page's image and names its resolution. It is called on this goroutine, in page order
// and never twice at once, because PDFium has one instance. The next image is made while the pages
// before it are read, so at most one image waits for a place.
//
// A PAGE THAT FAILS IS NAMED AND FATAL, and it is the lowest one that failed. No page is started after a
// failure; those being read are finished and keep their text and receipt, which the next attempt uses.
// Pages start in order, so every page below a failed one has been read when this returns.
func readPages(run record.Run, sha string, n int, page func(i int) ([]byte, float64, error)) ([]pageRead, error) {
	eng := DefaultPageEngine
	defer eng.Close()
	out := make([]pageRead, n)
	errs := make([]error, n)
	places := make(chan struct{}, eng.AtOnce())
	var failed atomic.Bool
	var wg sync.WaitGroup
	for i := range n {
		png, dpi, err := page(i + 1)
		if err != nil {
			errs[i] = err
			break
		}
		places <- struct{}{}
		if failed.Load() {
			break
		}
		wg.Go(func() {
			defer func() { <-places }()
			// The shared per-page step: reuse a matching receipt, keep every error fatal.
			r, text, err := readPageStep(run, sha, i+1, png, dpi)
			if err != nil {
				errs[i] = fmt.Errorf("page %d: %w", i+1, err)
				failed.Store(true)
				return
			}
			out[i] = pageRead{receipt: r, text: text, sha: r.RenderSha}
		})
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			return nil, err
		}
	}
	return out, nil
}

// DPIRange is the lowest and highest resolution any page of this reading was read at. Equal values
// are the ordinary case — a scan is usually uniform — and a spread is the document that mixes,
// which is the one a summary of a single number used to misreport.
func (r ReadingRecord) DPIRange() (lo, hi float64) {
	for i, p := range r.Pages {
		if i == 0 || p.DPI < lo {
			lo = p.DPI
		}
		if p.DPI > hi {
			hi = p.DPI
		}
	}
	return lo, hi
}

// TablePages is how many pages of this reading carried a detected grid. Derived from the
// pages slice rather than stored — a count field beside it would be a second copy of the
// same fact, free to disagree.
func (r ReadingRecord) TablePages() int {
	n := 0
	for _, p := range r.Pages {
		if p.Table {
			n++
		}
	}
	return n
}

// TextCellPages is how many of those grid pages were rebuilt from the RULES' own cells — a
// ruled table of text, where the marks path has nothing to infer a grid from (#932). Derived
// for the same reason TablePages is.
func (r ReadingRecord) TextCellPages() int {
	n := 0
	for _, p := range r.Pages {
		if p.TextCells != nil {
			n++
		}
	}
	return n
}

// ReadingRecord is one document's reading, written beside its page images.
//
// IT IS ITS OWN RECORD FOR THE REASON RenderRecord IS: the cache index is append-only and
// Lookup takes the first match, so it cannot express an update. A reading is also a
// distinct later act with its own facts — which engine, when, against which rendered
// images.
//
// THE RECORD SUPPORTS RE-DERIVATION, which is #636's extractor model restored. Engine is
// a deterministic identity: the same binary over the pixels RenderShas names produces the
// same bytes, so `reproduce` can re-run the reading and compare hashes — the check the
// model reader's record had to state it could not offer.
type ReadingRecord struct {
	Sha string `json:"sha"`
	// Engine is the identity key of what did the reading — tessocr.Identity(), naming the
	// library pins, the language data and a hash of the engine package's source (or a
	// test fake's own name). Unlike a model name, it does not change underneath itself:
	// any change to what decides the bytes is a new identity.
	Engine string `json:"engine"`
	// ReadAt is when — provenance for a human, not part of the re-derivation key.
	ReadAt time.Time `json:"read_at"`
	// RenderShas binds this reading to the exact images it read. On the deliberate path
	// those images are on disk under `ocr pages`; on fetch's automatic path they were
	// released as they were read and these hashes are the only identity the pixels have.
	// A re-render at a new DPI makes the reading stale, and this is what lets a reader
	// notice rather than assume.
	RenderShas []string      `json:"render_shas"`
	Pages      []PageReading `json:"pages"`
	TextSha    string        `json:"text_sha"`
}

func readingRecordPath(run record.Run, sha string) string {
	return filepath.Join(PagesDir(run, sha), "reading.json")
}

// PageTextPath is one page's reading, beside the image it was read from.
//
// THE PER-PAGE FILES ARE KEPT EVEN THOUGH THE ASSEMBLED TEXT CONTAINS THEM. A citation
// lands on a page, and a reader checking one against the scan wants that page's text next
// to that page's image — not an offset into a document-length file they must count into.
func PageTextPath(run record.Run, sha string, page int) string {
	return filepath.Join(PagesDir(run, sha), fmt.Sprintf("p%04d.txt", page))
}

// evidenceKinds are the per-page evidence files kept beside a reading, by suffix, each
// with the engine output it holds. They are debugging artifacts, not the reading: no
// receipt, record or hash names them, and a page served from its receipt keeps the ones
// its original read wrote.
var evidenceKinds = []struct {
	suffix string
	of     func(tessocr.PageResult) string
}{
	{"engine.log", func(r tessocr.PageResult) string { return r.Diagnostics }},
	{"portrait.tsv", func(r tessocr.PageResult) string { return r.Evidence.PortraitTSV }},
	{"rotated.tsv", func(r tessocr.PageResult) string { return r.Evidence.RotatedTSV }},
	{"sparse.tsv", func(r tessocr.PageResult) string { return r.Evidence.SparseTSV }},
	{"band.txt", func(r tessocr.PageResult) string { return r.Evidence.HeaderBand }},
	{"refused.md", func(r tessocr.PageResult) string { return r.Evidence.RefusedTable }},
}

// EvidencePath is one page's evidence file of the given kind (a suffix in evidenceKinds).
func EvidencePath(run record.Run, sha string, page int, suffix string) string {
	return filepath.Join(PagesDir(run, sha), fmt.Sprintf("p%04d.%s", page, suffix))
}

// writePageEvidence replaces a page's evidence with what this read produced. Every kind is
// removed first, so a page re-read under a new engine never keeps evidence from the old one
// beside the new reading; an empty kind (no diagnostics, or a prose page's TSVs) leaves no
// file, and an absent file means the engine produced nothing of that kind.
func writePageEvidence(run record.Run, sha string, page int, res tessocr.PageResult) error {
	for _, k := range evidenceKinds {
		p := EvidencePath(run, sha, page, k.suffix)
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return fmt.Errorf("clearing page %d's old %s: %w", page, k.suffix, err)
		}
		if body := k.of(res); body != "" {
			if err := writeReplacing(p, []byte(body)); err != nil {
				return err
			}
		}
	}
	return nil
}

// OCRTextPath is the assembled reading, beside the extraction TextPath would hold.
// The suffix says which is which to a human listing the directory; no reader recovers a
// fact from it — `ocr_derived` on the record is what states the difference.
func OCRTextPath(run record.Run, sha string) string { return Path(run, sha) + ".ocr.txt" }

// ReadRenderedPages reads every rendered page through the engine and records what came
// back.
func ReadRenderedPages(run record.Run, sha string, rd RenderRecord) (ReadingRecord, error) {
	if rd.Pages() == 0 {
		return ReadingRecord{}, fmt.Errorf("the render record for %s names no pages", sha)
	}
	// THE RESOLUTION IS A BAND, AND IT IS CHECKED PER PAGE (#1031). The grid thresholds are derived
	// from each page's own DPI (tessocr.GridFor), so pixels at 350 are read with a tune for 350; the
	// geometry below the detector reaches its 300-DPI constants already converted (#1074).
	// What stays refused is a page outside the band the derivation was measured over: below the
	// floor a page is read small and content is lost, above the ceiling nothing is recovered and a
	// boundary page was measured flipping to a false table.
	for i, pr := range rd.Renders {
		if m := pr.DPI.Max(); m < DefaultRenderDPI || m > MaxRenderDPI {
			return ReadingRecord{}, fmt.Errorf("page %d was rendered at %g DPI, outside the %d–%d "+
				"the engine's constants are derived over — re-render with `ocr pages --sha %s` and read again",
				i+1, m, DefaultRenderDPI, MaxRenderDPI, sha)
		}
	}

	out := ReadingRecord{
		Sha: sha, Engine: DefaultPageEngine.Identity(), ReadAt: time.Now().UTC(),
		RenderShas: rd.Shas(),
	}
	var texts []string

	pages, err := readPages(run, sha, rd.Pages(), func(i int) ([]byte, float64, error) {
		png, err := os.ReadFile(PagePath(run, sha, i))
		if err != nil {
			return nil, 0, fmt.Errorf("page %d image: %w", i, err)
		}
		return png, rd.Renders[i-1].DPI.Max(), nil
	})
	if err != nil {
		return ReadingRecord{}, err
	}
	for _, p := range pages {
		out.Pages = append(out.Pages, p.receipt.pageReading())
		texts = append(texts, p.text)
	}

	text := tessocr.AssembleReading(texts)
	if err := writeReplacing(OCRTextPath(run, sha), []byte(text)); err != nil {
		return ReadingRecord{}, err
	}
	out.TextSha = Sha([]byte(text))

	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return ReadingRecord{}, err
	}
	// The record is written LAST, so a crash leaves pages with no record — which reads as
	// "not read" and re-reads cleanly, the same ordering RenderPages relies on.
	if err := writeReplacing(readingRecordPath(run, sha), append(b, '\n')); err != nil {
		return ReadingRecord{}, err
	}
	prewarmReadingVectors(run, sha)
	return out, nil
}

// ReadReadingRecord returns a document's reading, and whether one exists. A malformed
// record is an error rather than an absence, for the reason ReadRenderRecord gives.
func ReadReadingRecord(run record.Run, sha string) (ReadingRecord, bool, error) {
	b, err := os.ReadFile(readingRecordPath(run, sha))
	if os.IsNotExist(err) {
		return ReadingRecord{}, false, nil
	}
	if err != nil {
		return ReadingRecord{}, false, err
	}
	var r ReadingRecord
	if err := json.Unmarshal(b, &r); err != nil {
		return ReadingRecord{}, false, fmt.Errorf("reading record for %s is unreadable: %w", sha, err)
	}
	if r.Sha != sha {
		return ReadingRecord{}, false, fmt.Errorf("reading record under %s names document %s", sha, r.Sha)
	}
	return r, true, nil
}

// writeReplacing writes b to dst, REPLACING whatever is there.
//
// Not writeAtomic, and the difference is the bug #658 shipped and caught: writeAtomic
// treats an existing destination as already done, which is right for a content-addressed
// path and wrong for a stable name whose content varies. A second reading of the same
// page is new content at the same path, exactly as a re-render at a new DPI was.
func writeReplacing(dst string, b []byte) error {
	if existing, err := os.ReadFile(dst); err == nil && bytes.Equal(existing, b) {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".tmp-*")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := renameReplacing(name, dst); err != nil {
		os.Remove(name)
		return err
	}
	return nil
}

// renameBusyBudget is how long renameReplacing waits out a transient Windows lock on dst.
// A variable so a test can shorten it.
var renameBusyBudget = 5 * time.Second

// renameFile is the os.Rename seam renameReplacing calls, replaceable in tests.
var renameFile = os.Rename

// transientRenameOS is the GOOS under which Windows MoveFileEx lock errors are treated as
// transient; a variable so a test on Unix can exercise the retry path with synthetic Errno
// values.
var transientRenameOS = runtime.GOOS

// Windows error codes MoveFileEx(MOVEFILE_REPLACE_EXISTING) returns when dst is concurrently
// open or being replaced by another process (golang/go#31247, #32188).
const (
	winErrorAccessDenied     syscall.Errno = 5
	winErrorSharingViolation syscall.Errno = 32
)

// renameReplacing moves from onto dst, waiting out the transient access or sharing refusal
// Windows returns when another process is reading or replacing dst at the same moment.
//
// Two lens seats in the same epoch can both draw p0001.png of the same cached scan (or one
// draws it while another's verify reads it): on Unix rename(2) replaces the directory entry
// without opening the target, and on Windows MoveFileEx opens dst for DELETE and fails with
// ERROR_ACCESS_DENIED (5) or ERROR_SHARING_VIOLATION (32) until the other handle closes
// (seen in nightly run 41293190037, seed 7). A directory at dst also fails with
// ERROR_ACCESS_DENIED on Windows and is never transient, so isTransientRename checks
// Lstat(dst) before retrying.
func renameReplacing(from, dst string) error {
	deadline := time.Now().Add(renameBusyBudget)
	delay := time.Millisecond
	for {
		err := renameFile(from, dst)
		if err == nil {
			return nil
		}
		if !isTransientRename(err, dst) || time.Now().After(deadline) {
			return err
		}
		time.Sleep(delay + rand.N(delay))
		delay = min(delay*2, 50*time.Millisecond)
	}
}

func isTransientRename(err error, dst string) bool {
	if transientRenameOS != "windows" {
		return false
	}
	var errno syscall.Errno
	if !errors.As(err, &errno) {
		return false
	}
	if errno != winErrorAccessDenied && errno != winErrorSharingViolation {
		return false
	}
	if fi, statErr := os.Lstat(dst); statErr == nil && fi.IsDir() {
		return false
	}
	return true
}
