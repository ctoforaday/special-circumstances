package view

import (
	"encoding/json"
	"fmt"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"google.golang.org/protobuf/proto"
	"math"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode/utf16"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// ---- fixtures ----

// writeShard seeds a run's record. The name is kept because 17 call sites read it as "put these
// events in this run", which is still exactly what it does.
//
// It WROTE A SHARD FILE — `events-<seat>-<nonce>.jsonl`, hand-marshalled through
// record.MarshalEvent. There are no shard files and no nonces: a fixture that still wrote one
// would leave the run's record EMPTY, and every assertion below would keep passing against a board
// that was never built. The seat and nonce parameters are gone for the same reason the fields are.
func writeShard(t *testing.T, runDir string, evs []*record.Event) {
	t.Helper()
	recordtest.Seed(t, runDir, evs...)
}

// chairSits is the red-chair's Nth register: the event that OPENS epoch N. The record carries
// no round, so a fixture that means "this happened in epoch 2" says so by seating the chair
// twice before it (plans/roundless.md §III.A.0), never by a number on the event.
func chairSits(t *testing.T, n int) *record.Event {
	t.Helper()
	return recordtest.At(t, "red-chair", fmt.Sprintf("red-chair:register:%d", n), &recordpb.Register{})
}

// md is view.Markdown or a fatal.
func md(t *testing.T, runDir, name string) string {
	t.Helper()
	b, err := Markdown(runtest.Open(t, runDir), name, "")
	if err != nil {
		t.Fatalf("Markdown(runtest.Open(t, %q)): %v", name, err)
	}
	return string(b)
}

// ---- helper-function tests (moved from record/render_test.go with the funcs) ----

func TestTruncateCountsUTF16CodeUnits(t *testing.T) {
	cases := []struct {
		name string
		in   string
		n    int
		want string
	}{
		{"ascii under the limit is returned whole", "hello", 10, "hello"},
		{"ascii at exactly the limit", "hello", 5, "hello"},
		{"ascii over the limit", "hello world", 5, "hello"},
		{"zero cuts everything", "hello", 0, ""},
		{"empty input", "", 5, ""},
		{"em-dash costs one unit, not three bytes", "a—b—c", 3, "a—b"},
		{"cjk costs one unit each", "日本語です", 3, "日本語"},
		{"cjk under the limit", "日本語", 10, "日本語"},
		{"an astral emoji costs two units", "😀😀😀", 4, "😀😀"},
		{"cutting mid-surrogate keeps the pair count honest", "a😀b", 2, "a\uFFFD"},
		{"mixed scripts, cutting into the surrogate pair", "aé日😀", 4, "aé日\uFFFD"},
		{"mixed scripts, cutting before the pair", "aé日😀", 3, "aé日"},
		{"combining marks are counted separately, as JS does", "e" + string(rune(0x0301)) + "x", 2, "e" + string(rune(0x0301))},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := truncate(tc.in, tc.n)
			if got != tc.want {
				t.Errorf("truncate(%q, %d) = %q, want %q", tc.in, tc.n, got, tc.want)
			}
			if u := len(utf16.Encode([]rune(got))); u > tc.n {
				t.Errorf("result is %d code units, over the limit of %d", u, tc.n)
			}
		})
	}
}

func TestTruncateNeverExceedsTheLimitForAnyScript(t *testing.T) {
	inputs := []string{
		"plain ascii prose that runs on for a while",
		"em—dashes · and ✓ marks throughout the sentence",
		"日本語のタイトルを引用しています",
		"😀😀😀 astral plane emoji sequence 😀😀😀",
		"mixed aé日😀 together in one string",
		strings.Repeat("é", 200),
	}
	for _, in := range inputs {
		total := len(utf16.Encode([]rune(in)))
		for n := 0; n <= total+2; n++ {
			got := truncate(in, n)
			if u := len(utf16.Encode([]rune(got))); u > n {
				t.Fatalf("truncate(%q, %d) returned %d units", in, n, u)
			}
			if n >= total && got != in {
				t.Fatalf("truncate(%q, %d) shortened a string already within the limit", in, n)
			}
		}
	}
}

func TestJsTextMirrorsTemplateLiteralInterpolation(t *testing.T) {
	cases := []struct {
		name string
		in   any
		want string
	}{
		{"nil is the literal word", nil, "undefined"},
		{"a string is itself", "high", "high"},
		{"an empty string stays empty, unlike nil", "", ""},
		{"true", true, "true"},
		{"false", false, "false"},
		{"an int", 3, "3"},
		{"a json.Number keeps its text", json.Number("2.50"), "2.50"},
		{"an integral float drops the decimal point", 46.0, "46"},
		{"a fractional float", 0.5, "0.5"},
		{"a negative integral float", -3.0, "-3"},
		{"zero", 0.0, "0"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := jsText(tc.in); got != tc.want {
				t.Errorf("jsText(%v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

// ABSENT AND EMPTY ARE DIFFERENT ANSWERS, and the distinction moved from a payload KEY to field
// PRESENCE — which is the whole reason every field on the schema is `optional`. A seat that said
// nothing and a seat that said "" are not the same fact, and a projection that renders both blank
// erases the difference in the artifact a reader trusts.
func TestUndefStrDistinguishesAbsentFromEmpty(t *testing.T) {
	if got := undefStr(nil); got != "undefined" {
		t.Errorf("an absent value renders %q, want \"undefined\"", got)
	}
	if got := undefStr(proto.String("")); got != "" {
		t.Errorf("a present-but-empty value renders %q, want empty", got)
	}
	// The explicit-null case is gone with the payload: a proto field is set or it is not, and
	// "set to null" is not a third state the record can hold. Absence covers it, which the nil
	// case above already asserts.
	if got := undefStr(proto.String("v")); got != "v" {
		t.Errorf("a present value renders %q", got)
	}
}

func TestJsNum(t *testing.T) {
	cases := []struct {
		in   float64
		want string
	}{
		{46, "46"}, {0, "0"}, {-1, "-1"}, {0.5, "0.5"}, {2.25, "2.25"},
		{-0.75, "-0.75"}, {12.25, "12.25"},
		{math.NaN(), "null"}, {math.Inf(1), "null"}, {math.Inf(-1), "null"},
	}
	for _, tc := range cases {
		t.Run(tc.want, func(t *testing.T) {
			if got := jsNum(tc.in); got != tc.want {
				t.Errorf("jsNum(%v) = %q, want %q", tc.in, got, tc.want)
			}
		})
	}
}

func TestRound2(t *testing.T) {
	cases := []struct {
		in   float64
		want float64
	}{
		{0.6, 0.6}, {1.0, 1}, {0.666666, 0.67}, {0.664, 0.66}, {1.005, 1.0},
		{2.0 / 3.0, 0.67}, {-0.666, -0.67}, {0, 0}, {100, 100},
	}
	for _, tc := range cases {
		t.Run(jsNum(tc.in), func(t *testing.T) {
			if got := round2(tc.in); got != tc.want {
				t.Errorf("round2(%v) = %v, want %v", tc.in, got, tc.want)
			}
		})
	}
}

func TestMassSumIgnoresUngradedGaps(t *testing.T) {
	// UNGRADED IS THE ENUM'S ZERO NOW, not a nil or a stray non-string. The old fixture needed
	// three shapes to express "no grade" — nil, and a bool that had wandered in — because a
	// payload could hold anything. The schema admits exactly one: UNSPECIFIED, which is what an
	// absent grade decodes to, and mass must skip it rather than score it as the lowest grade.
	gaps := []*record.Gap{
		{Likelihood: recordpb.Grade_GRADE_MEDIUM, Impact: recordpb.Grade_GRADE_HIGH},
		{Likelihood: recordpb.Grade_GRADE_LOW, Impact: recordpb.Grade_GRADE_LOW},
		{Likelihood: recordpb.Grade_GRADE_UNSPECIFIED, Impact: recordpb.Grade_GRADE_HIGH},
		// `realized` scores ZERO BY DESIGN: mass forecasts what is still to come, and a realized
		// defect is measured by its damage instead. It is a grade, not a missing entry.
		{Likelihood: recordpb.Grade_GRADE_REALIZED, Impact: recordpb.Grade_GRADE_HIGH},
	}
	if got, want := massSum(gaps), 7.0; got != want {
		t.Errorf("massSum = %v, want %v", got, want)
	}
	if got := massSum(nil); got != 0 {
		t.Errorf("massSum(nil) = %v, want 0", got)
	}
}

// ---- projection tests (call view.Markdown / TelemetryJSONL and record.BoardCounts) ----

func TestMarkdownOnAnEmptyRun(t *testing.T) {
	runDir := t.TempDir()
	open, closed, err := record.BoardCounts(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	if open != 0 || closed != 0 {
		t.Errorf("empty run reported open=%d closed=%d", open, closed)
	}
	// THE REAL SET, not a copy of it. This loop used to carry its own list, which is how two
	// renderers kept being exercised after their last caller went away.
	for _, name := range MarkdownViews() {
		if _, err := Markdown(runtest.Open(t, runDir), name, ""); err != nil {
			t.Errorf("projection %s errored on an empty run: %v", name, err)
		}
	}
	// Telemetry with no rounds is EMPTY, not a blank line.
	b, err := TelemetryJSONL(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) != 0 {
		t.Errorf("empty telemetry = %q, want zero bytes", b)
	}
}

func TestMarkdownLedgerAndArchive(t *testing.T) {
	runDir := t.TempDir()
	seatID := "red-chair"
	writeShard(t, runDir, []*record.Event{
		recordtest.At(t, seatID, seatID+":mint:G1", &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM), GapId: proto.String("G1"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), AcceptanceCheck: proto.String("the check runs"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Problem: proto.String("an open problem"), Location: proto.String("§2"), RequiredFix: proto.String("do the thing"), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_HIGH)}),
		recordtest.At(t, seatID, seatID+":mint:G2", &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM), GapId: proto.String("G2"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), AcceptanceCheck: proto.String("the check runs"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Problem: proto.String("a closed problem"), Location: proto.String("§3")}),
		recordtest.At(t, seatID, seatID+":mint:G3", &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM), GapId: proto.String("G3"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), AcceptanceCheck: proto.String("the check runs"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Problem: proto.String("an unclassed problem"), Location: proto.String("§4")}),
		recordtest.At(t, seatID, seatID+":close:G2", &recordpb.Close{GapId: proto.String("G2"), Prose: proto.String("verified at the leaf"), ClosureClass: recordtest.P(recordpb.Disposition_DISPOSITION_REPAIRED_WITH_REGRESSION), Successor: proto.String("G3"), AnchorSeat: proto.String("L1"), AnchorTool: proto.String("git show"), AnchorTarget: proto.String("7bc501e:f")}),
	})
	open, closed, err := record.BoardCounts(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	if open != 2 || closed != 1 {
		t.Errorf("counts = %d open / %d closed, want 2/1", open, closed)
	}
	ledger := md(t, runDir, "ledger")
	if !strings.Contains(ledger, "## OPEN GAPS (2)") {
		t.Errorf("open-gap heading missing:\n%s", ledger)
	}
	if !strings.Contains(ledger, "### G1 — an open problem") {
		t.Errorf("the open gap is not in the ledger:\n%s", ledger)
	}
	if strings.Contains(ledger, "### G2") {
		t.Error("a CLOSED gap appears in the open section")
	}
	if !strings.Contains(ledger, "cx undefined") {
		t.Errorf("a gap minted without --cx must render \"cx undefined\":\n%s", ledger)
	}
	// `class` and `acceptance_check` USED TO BE ASSERTED HERE as "undefined", for a gap minted
	// without them. Both are required now — the write path refuses a mint that omits either and
	// the columns are NOT NULL — so a gap in that state cannot reach a projection. What is still
	// worth asserting is that a class the seat DID give is rendered, and `cx` above covers the
	// undefined arm with a field that is genuinely optional.
	if !strings.Contains(ledger, "class spec_underspecification") {
		t.Errorf("a gap's class must be rendered:\n%s", ledger)
	}
	if !strings.Contains(ledger, "G2 | repaired_with_regression | a closed problem | G3") {
		t.Errorf("closure index row is wrong:\n%s", ledger)
	}

	archive := md(t, runDir, "archive")
	if !strings.Contains(archive, "verification anchor: L1 | git show | 7bc501e:f") {
		t.Errorf("the anchor triple is not in the archive:\n%s", archive)
	}
	if !strings.Contains(archive, "successor: G3") {
		t.Errorf("the successor is not in the archive:\n%s", archive)
	}
	if strings.Contains(archive, "G1") {
		t.Error("an OPEN gap appears in the archive")
	}
}

func TestMarkdownArchiveShowsCarriedClosures(t *testing.T) {
	runDir := t.TempDir()
	seatID := "red-chair"
	writeShard(t, runDir, []*record.Event{
		recordtest.At(t, seatID, seatID+":mint:G1", &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), AcceptanceCheck: proto.String("the check runs"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM), GapId: proto.String("G1"), Problem: proto.String("p")}),
		recordtest.At(t, seatID, seatID+":close:G1", &recordpb.Close{GapId: proto.String("G1"), Prose: proto.String("verified at the leaf"), CarriedFrom: proto.String("1")}),
	})
	archive := md(t, runDir, "archive")
	if !strings.Contains(archive, "verification anchor: CARRIED from 1") {
		t.Errorf("a carried closure must say so:\n%s", archive)
	}
	if strings.Contains(archive, "undefined | undefined") {
		t.Errorf("a carried closure printed an empty anchor triple:\n%s", archive)
	}
}

// EACH CLOSING ARM PRINTS ITS OWN BODY. A SUPERSEDED GAP HAS NONE: the successor's mint closed it, and the successor line is
// the whole of what the archive can say about that act.
func TestMarkdownArchivePrintsEachClosingArmsBody(t *testing.T) {
	runDir := t.TempDir()
	seatID := "red-chair"
	mint := func(id, problem string, supersedes ...string) *recordpb.Mint {
		return &recordpb.Mint{GapId: proto.String(id), Problem: proto.String(problem), Supersedes: supersedes,
			Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
			AcceptanceCheck: proto.String("the check runs"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT),
			Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM)}
	}
	writeShard(t, runDir, []*record.Event{
		recordtest.At(t, seatID, seatID+":mint:G1", mint("G1", "p1")),
		recordtest.At(t, seatID, seatID+":mint:G2", mint("G2", "p2", "G1")),
	})
	// A GAP THE LENS CLOSED AND THE BENCH THEN RULED holds both bodies, and the archive prints both:
	// the lens's anchor, and the ruling whose word heads the entry.
	writeShard(t, runDir, []*record.Event{
		recordtest.At(t, seatID, seatID+":mint:G3", mint("G3", "p3")),
		recordtest.At(t, "red-chair", "red-chair:motion:M1", &recordpb.Motion{
			MotionId: proto.String("M1"),
			Basis:    proto.String("red cannot settle G3"),
			Filing:   &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G3")}},
		}),
		recordtest.At(t, seatID, seatID+":close:G3", &recordpb.Close{GapId: proto.String("G3"), Prose: proto.String("verified at the leaf"),
			ClosureClass: recordtest.P(recordpb.Disposition_DISPOSITION_REPAIRED),
			AnchorSeat:   proto.String("L1"), AnchorTool: proto.String("git show"), AnchorTarget: proto.String("7bc501e:f")}),
		recordtest.At(t, "judge", "judge:motion-rule:M1", &recordpb.MotionRule{
			MotionId: proto.String("M1"),
			Opinion:  proto.String("because"),
			Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{
				Disposition: recordtest.P(recordpb.Disposition_DISPOSITION_NOT_A_DEFECT),
				Principle:   proto.String("correctness first"),
				Tension:     proto.String("speed against certainty"),
				ReviewFlag:  proto.String("none"),
				Settled:     proto.String("the claim as it stood may not be re-asserted"),
				Final:       proto.Bool(true),
			}},
		}),
	})
	archive := md(t, runDir, "archive")
	if want := "## G3 — not_a_defect\np3\nverification anchor: L1 | git show | 7bc501e:f\nbench ruling: not_a_defect\n"; !strings.Contains(archive, want) {
		t.Errorf("a gap red closed and the bench ruled is not %q:\n%s", want, archive)
	}
	// The entry is matched to its blank line, so nothing stands between it and the next.
	if want := "## G1 — superseded\np1\nsuccessor: G2\n\n"; !strings.Contains(archive, want) {
		t.Errorf("a superseded gap's archive entry is not %q:\n%s", want, archive)
	}
	if strings.Contains(archive, "undefined") {
		t.Errorf("the archive printed a field no body holds:\n%s", archive)
	}
}

// THE ANOMALY HALF OF THIS TEST IS GONE; the unminted-findings half is what it was really for.
//
// It asserted a "multi-nonce seat" anomaly and a `## render anomalies` footer, produced when one
// seat had two shard files. There are no shards and no nonce: both dispatches are rows, nothing
// selects a winner, and nothing is dropped — so the anomaly it looked for cannot occur and the
// footer that printed it is deleted rather than left permanently empty.
//
// What survives is the question that still has an answer: does the ledger name lens findings that
// no gap names? That footer is a live work list, and it is the half that was ever load-bearing.
func TestMarkdownSurfacesUnmintedFindings(t *testing.T) {
	runDir := t.TempDir()
	lens := "red-lens-evidence"
	writeShard(t, runDir, []*record.Event{
		recordtest.At(t, lens, lens+":finding:F-f0000002", &recordpb.Finding{Id: proto.String("F-f0000002"), Text: proto.String(strings.Repeat("long prose ", 40))}),
		recordtest.At(t, lens, lens+":finding:F-f0000001", &recordpb.Finding{Id: proto.String("F-f0000001"), Text: proto.String("short")}),
	})
	ledger := md(t, runDir, "ledger")
	if !strings.Contains(ledger, "## lens findings no gap was minted from") {
		t.Errorf("the undisposed footer is missing:\n%s", ledger)
	}
	// EACH LINE NAMES ITS FINDING BY ID AND AREA, exactly: the id alone does not say which lens's.
	if want := "\n- red-lens-evidence F-f0000001 (evidence): short\n"; !strings.Contains(ledger, want) {
		t.Errorf("the footer line is not %q:\n%s", want, ledger)
	}
	if want := "\n- red-lens-evidence F-f0000002 (evidence): long prose "; !strings.Contains(ledger, want) {
		t.Errorf("the truncated finding's line does not begin %q:\n%s", want, ledger)
	}
	for _, line := range strings.Split(ledger, "\n") {
		if strings.HasPrefix(line, "- "+lens+" F") {
			prose := line[strings.Index(line, ": ")+2:]
			if len(utf16.Encode([]rune(prose))) > 120 {
				t.Errorf("unminted-finding prose was not truncated: %d units", len(utf16.Encode([]rune(prose))))
			}
		}
	}
}

// A GAP'S found_by NAMES EACH FINDING BY ID AND AREA, exactly, and a finding a gap names leaves the
// footer. Two findings from two lenses: the area is each finding's own lens's, and never the minting
// seat's.
func TestTheBoardNamesAGapsFindingsByIDAndArea(t *testing.T) {
	runDir := t.TempDir()
	writeShard(t, runDir, []*record.Event{
		chairSits(t, 1),
		recordtest.At(t, "red-lens-adversary", "red-lens-adversary:finding:1", &recordpb.Finding{Id: proto.String("F-7cdcd115"), Text: proto.String("the bound is loose")}),
		recordtest.At(t, "red-lens-dark-side", "red-lens-dark-side:finding:1", &recordpb.Finding{Id: proto.String("F-0badf00d"), Text: proto.String("the misuse is unaddressed")}),
		recordtest.At(t, "red-lens-logic", "red-lens-logic:finding:1", &recordpb.Finding{Id: proto.String("F-0000aaa1"), Text: proto.String("nobody minted this")}),
		recordtest.At(t, "red-lens-adversary", "red-lens-adversary:mint:1", &recordpb.Mint{GapId: proto.String("G-5e10a3c2"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
			AcceptanceCheck: proto.String("the check runs"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Problem: proto.String("p1"),
			Severity: recordtest.P(recordpb.Grade_GRADE_HIGH), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_HIGH),
			// The last found_by names no finding on the record: it prints bare, never as nothing.
			FoundBy: []string{"F-7cdcd115", "F-0badf00d", "F-0000dead"}}),
	})
	ledger := md(t, runDir, "ledger")
	if want := " | found_by F-7cdcd115 (adversary),F-0badf00d (dark-side),F-0000dead\n"; !strings.Contains(ledger, want) {
		t.Errorf("the gap's found_by is not %q:\n%s", want, ledger)
	}
	_, footer, ok := strings.Cut(ledger, "## lens findings no gap was minted from")
	if !ok {
		t.Fatalf("the unminted footer is missing:\n%s", ledger)
	}
	if want := "\n- red-lens-logic F-0000aaa1 (logic): nobody minted this\n"; !strings.Contains(footer, want) {
		t.Errorf("the footer line is not %q:\n%s", want, footer)
	}
	if strings.Contains(footer, "F-7cdcd115") || strings.Contains(footer, "F-0badf00d") {
		t.Errorf("a finding a gap names is listed as minted from by none:\n%s", footer)
	}
}

func TestTelemetryIsComputed(t *testing.T) {
	runDir := t.TempDir()
	r1 := "red-chair"
	r2 := "red-chair"
	writeShard(t, runDir, []*record.Event{
		chairSits(t, 1),
		recordtest.At(t, r1, r1+":mint:G1", &recordpb.Mint{GapId: proto.String("G1"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), AcceptanceCheck: proto.String("the check runs"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Problem: proto.String("p1"), Severity: recordtest.P(recordpb.Grade_GRADE_HIGH), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_HIGH)}),
		recordtest.At(t, r1, r1+":mint:G2", &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_LOW), GapId: proto.String("G2"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), AcceptanceCheck: proto.String("the check runs"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Problem: proto.String("p2"), Likelihood: recordtest.P(recordpb.Grade_GRADE_LOW), Impact: recordtest.P(recordpb.Grade_GRADE_LOW)}),
	})
	writeShard(t, runDir, []*record.Event{
		chairSits(t, 2),
		// THE LINEAGE MINT. `supersedes` is what makes a gap a lineage mint — not the closure's
		// successor, which is a different edge — and it is what repair_regression counts. The
		// edge_deltas assertion reads the mass drop across that edge: G1 is medium x high (6),
		// this one is low x low (1), so the repair moved 5 points of mass down.
		recordtest.At(t, r2, r2+":mint:G3", &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_LOW),
			GapId:           proto.String("G3"),
			Class:           recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
			Problem:         proto.String("p3"),
			AcceptanceCheck: proto.String("the check runs"),
			CheckKind:       recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT),
			Supersedes:      []string{"G1"},
			Likelihood:      recordtest.P(recordpb.Grade_GRADE_LOW),
			Impact:          recordtest.P(recordpb.Grade_GRADE_LOW),
		}),
		// A LINEAGE closure: it reports a regression and names the epoch-2 gap carrying it forward,
		// which is what makes repair_regression's ratio 1 rather than 0. The record refuses this
		// closure class without a successor, so the fixture cannot express the half-state.
		recordtest.At(t, r2, r2+":close:G1", &recordpb.Close{
			GapId:        proto.String("G1"),
			ClosureClass: recordtest.P(recordpb.Disposition_DISPOSITION_REPAIRED_WITH_REGRESSION),
			Successor:    proto.String("G3"),
			Prose:        proto.String("verified at the leaf"),
		}),
	})
	raw, err := TelemetryJSONL(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) != 2 {
		t.Fatalf("%d telemetry lines, want one per epoch:\n%s", len(lines), raw)
	}
	// Key order is the contract, not merely the key set.
	if !strings.HasPrefix(lines[0], `{"epoch":1,"mapping_version":"v2","open_count":`) {
		t.Errorf("telemetry key order changed:\n%s", lines[0])
	}

	var r1line map[string]any
	if err := json.Unmarshal([]byte(lines[0]), &r1line); err != nil {
		t.Fatal(err)
	}
	if got := r1line["open_count"]; got != float64(2) {
		t.Errorf("epoch 1 open_count = %v, want 2", got)
	}
	if got := r1line["max_severity"]; got != "high" {
		t.Errorf("epoch 1 max_severity = %v, want high", got)
	}
	if got := r1line["mass"]; got != float64(7) {
		t.Errorf("epoch 1 mass = %v, want 7", got)
	}

	var r2line map[string]any
	if err := json.Unmarshal([]byte(lines[1]), &r2line); err != nil {
		t.Fatal(err)
	}
	rr := r2line["repair_regression"].(map[string]any)
	if rr["closures"] != float64(1) || rr["lineage_mints"] != float64(1) || rr["ratio"] != float64(1) {
		t.Errorf("epoch 2 repair_regression = %v", rr)
	}
	ed := r2line["edge_deltas"].(map[string]any)
	if ed["down_mass"] != float64(5) || ed["up_mass"] != float64(0) {
		t.Errorf("epoch 2 edge_deltas = %v, want down 5 / up 0", ed)
	}
}

// THE STOPPING SIGNAL (#284). Severity answers "how bad"; it can sit flat for epochs while
// the KIND of defect being found moves — and that phase change is what tells the bench the
// remaining work is cheaper to shake out in execution than in review. The distribution and
// the repeat rate against the previous epoch are what make "the findings changed character"
// readable without re-reading every gap's prose.
func TestTelemetryCarriesTheClassDistributionAndRepeatRate(t *testing.T) {
	runDir := t.TempDir()
	r1, r2 := "red-chair", "red-chair"
	writeShard(t, runDir, []*record.Event{
		chairSits(t, 1),
		classMint(t, r1, "G1", recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION),
		classMint(t, r1, "G2", recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION),
		classMint(t, r1, "G3", recordpb.GapClass_GAP_CLASS_FALSE_UNIVERSAL),
	})
	// Epoch 2: one class REPEATS from epoch 1, one is fresh. Repeat rate = 1/2.
	writeShard(t, runDir, []*record.Event{
		chairSits(t, 2),
		classMint(t, r2, "G4", recordpb.GapClass_GAP_CLASS_FALSE_UNIVERSAL),
		classMint(t, r2, "G5", recordpb.GapClass_GAP_CLASS_RISK_COVERAGE_OMISSION),
	})

	lines := telemetryLines(t, runDir, 2)
	one := newMintOf(t, lines[0])
	// Schema order: false_universal precedes spec_underspecification in GapClass, whatever the
	// order they were minted in.
	if got, want := classTally(t, one), []tally{{"false_universal", 1}, {"spec_underspecification", 2}}; !slices.Equal(got, want) {
		t.Errorf("epoch 1 by_class = %v, want %v", got, want)
	}
	// Epoch 1 has no predecessor, so a repeat rate would be a fabricated number.
	if one["class_repeat_rate"] != nil {
		t.Errorf("epoch 1 class_repeat_rate = %v, want null — there is no prior epoch to repeat", one["class_repeat_rate"])
	}

	two := newMintOf(t, lines[1])
	if got := two["class_repeat_rate"]; got != 0.5 {
		t.Errorf("epoch 2 class_repeat_rate = %v, want 0.5 (1 of 2 mints repeats an epoch-1 class)", got)
	}
}

// classMint is a graded mint of one class; an `unclassified` one carries the reason its check
// requires.
func classMint(t *testing.T, seat, id string, class recordpb.GapClass) *record.Event {
	t.Helper()
	m := &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_LOW),
		GapId:           proto.String(id),
		Class:           class.Enum(),
		Problem:         proto.String("p"),
		AcceptanceCheck: proto.String("the check runs"),
		CheckKind:       recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT),
		Likelihood:      recordtest.P(recordpb.Grade_GRADE_LOW),
		Impact:          recordtest.P(recordpb.Grade_GRADE_LOW),
	}
	if class == recordpb.GapClass_GAP_CLASS_UNCLASSIFIED {
		m.MintReason = proto.String("nearest is spec_underspecification; this is a defect of neither the spec nor its reader")
	}
	return recordtest.At(t, seat, seat+":mint:"+id, m)
}

// chairLogs is a chair act that changes nothing on the board: what an epoch holds when its sitting
// opened and minted nothing.
func chairLogs(t *testing.T, n int) *record.Event {
	t.Helper()
	return recordtest.At(t, "red-chair", fmt.Sprintf("red-chair:log:%d", n), &recordpb.Log{Text: proto.String("the board is unchanged"),
		Type: recordpb.LogType_LOG_TYPE_DEFECT.Enum(), Source: recordpb.LogSource_LOG_SOURCE_SEAT.Enum()})
}

// telemetryLines is the run's telemetry, one line per epoch, or a fatal when there are not want.
func telemetryLines(t *testing.T, runDir string, want int) []string {
	t.Helper()
	raw, err := TelemetryJSONL(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimRight(string(raw), "\n"), "\n")
	if len(lines) != want {
		t.Fatalf("%d telemetry lines, want %d:\n%s", len(lines), want, raw)
	}
	return lines
}

func newMintOf(t *testing.T, line string) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(line), &m); err != nil {
		t.Fatal(err)
	}
	return m["new_mint"].(map[string]any)
}

type tally struct {
	Class string
	Count int
}

// classTally decodes new_mint.by_class as the list of {class,count} it is on the wire.
func classTally(t *testing.T, newMint map[string]any) []tally {
	t.Helper()
	list, ok := newMint["by_class"].([]any)
	if !ok {
		t.Fatalf("by_class = %#v, want a list of {class,count}", newMint["by_class"])
	}
	out := make([]tally, 0, len(list))
	for _, e := range list {
		o, ok := e.(map[string]any)
		if !ok || len(o) != 2 {
			t.Fatalf("by_class entry = %#v, want {class,count}", e)
		}
		c, cok := o["class"].(string)
		n, nok := o["count"].(float64)
		if !cok || !nok {
			t.Fatalf("by_class entry = %#v, want a class word and a count", e)
		}
		out = append(out, tally{c, int(n)})
	}
	return out
}

// An epoch that minted nothing measured no share of the catch-all: the rate is `null`, as the
// repeat rate is, and the class tally is the empty list, never `null`.
func TestUnclassifiedRateIsUnsetWhenNothingWasMinted(t *testing.T) {
	runDir := t.TempDir()
	writeShard(t, runDir, []*record.Event{chairSits(t, 1), classMint(t, "red-chair", "G1", recordpb.GapClass_GAP_CLASS_UNCLASSIFIED)})
	writeShard(t, runDir, []*record.Event{chairSits(t, 2), chairLogs(t, 2)})
	lines := telemetryLines(t, runDir, 2)
	if got := newMintOf(t, lines[0])["unclassified_rate"]; got != float64(1) {
		t.Errorf("epoch 1 unclassified_rate = %v, want 1 (its one mint is the catch-all)", got)
	}
	two := newMintOf(t, lines[1])
	if v, present := two["unclassified_rate"]; !present || v != nil {
		t.Errorf("epoch 2 unclassified_rate = %v (present %v), want null — nothing was minted", v, present)
	}
	if got := classTally(t, two); len(got) != 0 {
		t.Errorf("epoch 2 by_class = %v, want []", got)
	}
}

// The catch-all is counted in its own rate and in the repeat rate's denominator, never as a
// repeat: "no class fits" recurring is not one kind of defect recurring.
func TestUnclassifiedRateCountsOnlyTheCatchAll(t *testing.T) {
	runDir := t.TempDir()
	seat := "red-chair"
	writeShard(t, runDir, []*record.Event{
		chairSits(t, 1),
		classMint(t, seat, "G1", recordpb.GapClass_GAP_CLASS_UNCLASSIFIED),
		classMint(t, seat, "G2", recordpb.GapClass_GAP_CLASS_FALSE_UNIVERSAL),
	})
	writeShard(t, runDir, []*record.Event{
		chairSits(t, 2),
		classMint(t, seat, "G3", recordpb.GapClass_GAP_CLASS_UNCLASSIFIED),
		classMint(t, seat, "G4", recordpb.GapClass_GAP_CLASS_FALSE_UNIVERSAL),
		classMint(t, seat, "G5", recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION),
		classMint(t, seat, "G6", recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION),
	})
	lines := telemetryLines(t, runDir, 2)
	if got := newMintOf(t, lines[0])["unclassified_rate"]; got != 0.5 {
		t.Errorf("epoch 1 unclassified_rate = %v, want 0.5 (1 of 2 mints)", got)
	}
	two := newMintOf(t, lines[1])
	if got := two["unclassified_rate"]; got != 0.25 {
		t.Errorf("epoch 2 unclassified_rate = %v, want 0.25 (1 of 4 mints)", got)
	}
	// G4 repeats epoch 1's false_universal; G3's catch-all is in the denominator and is no repeat.
	if got := two["class_repeat_rate"]; got != 0.25 {
		t.Errorf("epoch 2 class_repeat_rate = %v, want 0.25 (1 of 4 mints repeats a class; unclassified never does)", got)
	}
	want := []tally{{"false_universal", 1}, {"spec_underspecification", 2}, {"unclassified", 1}}
	if got := classTally(t, two); !slices.Equal(got, want) {
		t.Errorf("epoch 2 by_class = %v, want %v", got, want)
	}
}

// THE CLASSLESS-MINT TEST IS GONE, because a classless mint is no longer writable.
//
// It asserted that a mint with an empty `class` did not become a bucket in by_class — an empty
// string keying a distribution is a category called "", which reads as a real class to anyone
// looking at the chart. That was a live hazard while class was an optional payload key.
//
// `Mint.class` is REQUIRED now: the write path refuses it and the column is NOT NULL, so the state
// this guarded cannot be reached. Keeping the test would mean seeding a mint the record rejects,
// which is not a test of the projection at all.

// TestTelemetryUndefinedSeverityKey is GONE for the reason its own preamble gave for the class
// test it replaced: `Mint.severity` is REQUIRED now (materiality reads it wherever the class goes by grade —
// plans/roundless.md §III.B.2), the write path refuses a mint without one and the column is NOT
// NULL, so the "undefined" severity bucket cannot be reached from a record. Keeping the test would
// mean seeding a mint the record rejects, which is not a test of the projection at all.

func TestMarkdownDebateAndInquiry(t *testing.T) {
	runDir := t.TempDir()
	merge := "red-chair"
	blue := "blue-respond"
	judge := "judge"
	lens := "red-lens-evidence"
	writeShard(t, runDir, []*record.Event{
		chairSits(t, 1),
		recordtest.At(t, merge, merge+":position", &recordpb.Position{PositionId: proto.String(record.NewID("position")), Text: proto.String("red says so")}),
		// The gap has to EXIST before anything speaks about it — the closing statement and the
		// bench opinion below both reference it, and both are foreign keys onto the mint.
		recordtest.At(t, merge, merge+":mint:G1", &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM),
			GapId:           proto.String("G1"),
			Class:           recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
			Problem:         proto.String("the claim outruns its evidence"),
			AcceptanceCheck: proto.String("the check runs"),
			CheckKind:       recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT),
			Likelihood:      recordtest.P(recordpb.Grade_GRADE_MEDIUM),
			Impact:          recordtest.P(recordpb.Grade_GRADE_MEDIUM),
		}),
		// RED'S CLOSING IS THE MINTING LENS'S: the party to the gap's dispute.
		recordtest.At(t, lens, lens+":closing:G1", &recordpb.Closing{GapId: proto.String("G1"), Text: proto.String("red closes")}),
	})
	writeShard(t, runDir, []*record.Event{
		recordtest.At(t, blue, blue+":closing:G1", &recordpb.Closing{GapId: proto.String("G1"), Text: proto.String("blue says otherwise")}),
		recordtest.At(t, blue, blue+":inquiry:Q1", &recordpb.Inquiry{
			InquiryId: proto.String("Q1"),
			Question:  proto.String("try the archive"),
			Status:    recordtest.P(recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED),
		}),
		recordtest.At(t, blue, blue+":inquiry:Q1:abandoned", &recordpb.Inquiry{
			InquiryId:        proto.String("Q1"),
			SupersedesStatus: proto.String("1"),
			Method:           proto.String("full-text search"),
			Status:           recordtest.P(recordpb.InquiryStatus_INQUIRY_STATUS_ABANDONED),
			Reason:           proto.String("the archive is offline"),
		}),
		recordtest.At(t, blue, blue+":inquiry:Q1:abandoned:2", &recordpb.Inquiry{
			InquiryId:        proto.String("Q1"),
			SupersedesStatus: proto.String("2"),
			Method:           proto.String("catalogue search"),
			Status:           recordtest.P(recordpb.InquiryStatus_INQUIRY_STATUS_ABANDONED),
			Reason:           proto.String("the archive is offline"),
		}),
		recordtest.At(t, blue, blue+":inquiry:Q2", &recordpb.Inquiry{
			InquiryId: proto.String("Q2"),
			Question:  proto.String("read the source"),
			Status:    recordtest.P(recordpb.InquiryStatus_INQUIRY_STATUS_UNDERWAY),
		}),
	})
	// THE BENCH'S DISPOSITION IS A DOCKET MOTION'S RULING, and the LEAD row needs both halves:
	// the gap comes from the FILING through record.Motions, the disposition from the RULING.
	// Seeded alone, the ruling renders a LEAD line naming the empty string for its gap.
	writeShard(t, runDir, []*record.Event{
		recordtest.At(t, merge, merge+":motion:M1", &recordpb.Motion{
			MotionId: proto.String("M1"),
			Basis:    proto.String("red cannot settle G1"),
			Filing:   &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G1")}},
		}),
		recordtest.At(t, judge, judge+":motion-rule:M1", &recordpb.MotionRule{
			MotionId: proto.String("M1"),
			Opinion:  proto.String("because"),
			Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{
				Disposition: recordtest.P(recordpb.Disposition_DISPOSITION_REPAIRED),
				Principle:   proto.String("correctness first"),
				Tension:     proto.String("speed against certainty"),
				ReviewFlag:  proto.String("none"),
				Settled:     proto.String("the claim as it stood may not be re-asserted"),
				Final:       proto.Bool(true),
			}},
		}),
		// The bench's ruling on the chair's position on a PASS it withheld binds as a petition
		// ruling does: the LEAD row carries the ruling, the work it names and the direction.
		recordtest.At(t, judge, judge+":motion-rule:A-0000000d", &recordpb.MotionRule{
			MotionId: proto.String("A-0000000d"),
			Opinion:  proto.String("the objection holds"),
			Ruling: &recordpb.MotionRule_Position{Position: &recordpb.PositionHearing{
				Ruling:    recordtest.P(recordpb.PositionRuling_POSITION_RULING_UPHELD),
				Lens:      proto.String("red-lens-r1-logic"),
				Direction: proto.String("check the inference in §2"),
			}},
		}),
	})
	writeShard(t, runDir, []*record.Event{
		recordtest.At(t, lens, lens+":verify:https://x", &recordpb.Verify{Claim: proto.String("the source says so"), Anchor: proto.String("C-00000abc"), Outcome: recordtest.P(recordpb.SourceOutcome_SOURCE_OUTCOME_SUPPORTS), Confidence: recordtest.P(recordpb.Confidence_CONFIDENCE_MEDIUM), Text: proto.String("read at the leaf")}),
		recordtest.At(t, lens, lens+":verify:https://y", &recordpb.Verify{Claim: proto.String("a second claim"), Outcome: recordtest.P(recordpb.SourceOutcome_SOURCE_OUTCOME_WEAK), Confidence: recordtest.P(recordpb.Confidence_CONFIDENCE_LOW), Text: proto.String("thin support")}),
	})

	debate := md(t, runDir, "debate")
	for _, want := range []string{"## Epoch 1", "### RED\nred says so", "### BLUE CLOSING (epoch 1) — G1\nblue says otherwise",
		"### RED CLOSING (epoch 1) — G1", "### LEAD", "repaired — principle: correctness first",
		"- **POSITION A-0000000d UPHELD** — work: lens red-lens-r1-logic — direction: check the inference in §2\nthe objection holds"} {
		if !strings.Contains(debate, want) {
			t.Errorf("debate is missing %q:\n%s", want, debate)
		}
	}

	inquiry := md(t, runDir, "inquiries")
	underwayAt := strings.Index(inquiry, "## underway (1)")
	abandonedAt := strings.Index(inquiry, "## abandoned (1)")
	if underwayAt < 0 || abandonedAt < 0 || underwayAt > abandonedAt {
		t.Errorf("inquiries sections are wrong or out of order:\n%s", inquiry)
	}
	if !strings.Contains(inquiry, "- **Q1 try the archive** — the archive is offline (blue-respond)") {
		t.Errorf("an abandoned inquiry row is wrong:\n%s", inquiry)
	}
	// A BENCH-CLOSED GAP HAS NO `close` BODY, so the archive names the ruling and prints no anchor.
	archive := md(t, runDir, "archive")
	if want := "## G1 — repaired\nthe claim outruns its evidence\nbench ruling: repaired\n"; !strings.Contains(archive, want) {
		t.Errorf("a bench-closed gap's archive entry is not %q:\n%s", want, archive)
	}
	if strings.Contains(archive, "verification anchor") || strings.Contains(archive, "undefined") {
		t.Errorf("a bench-closed gap printed an anchor it does not have:\n%s", archive)
	}
	// THE METHOD PRINTS ONCE ON THE ROW, THE LATEST, AS THE REASON DOES; THE SUPERSEDED RECORD PRINTS
	// ITS OWN under the path. The first abandoned record's method was superseded by the second, and a
	// check must still be able to read what that fate rested on.
	if !strings.Contains(inquiry, "  - method: catalogue search\n") || strings.Count(inquiry, "catalogue search") != 1 {
		t.Errorf("the latest method does not print once on its row:\n%s", inquiry)
	}
	if !regexp.MustCompile(`  - path: e\d+ proposed -> e\d+ abandoned -> e\d+ abandoned\n`).MatchString(inquiry) {
		t.Errorf("the path is not the fates in order:\n%s", inquiry)
	}
	if !regexp.MustCompile(`\n    - e\d+ abandoned \([^)]+\) — [^\n]*; method: full-text search\n`).MatchString(inquiry) {
		t.Errorf("the superseded record does not print its reason and method on its step:\n%s", inquiry)
	}
	if strings.Contains(inquiry, "## declined") {
		t.Errorf("an empty status produced a heading:\n%s", inquiry)
	}

	// THE CITATION-LEDGER ASSERTIONS ARE GONE WITH THEIR RENDERER. `citation-ledger` and
	// `changelog` lost their last caller and kept passing here, which is what kept them looking
	// alive — the only place either projection still existed was this test. The evidence layer is
	// asserted where it is now read: record.EvidenceJSONOf, and `show evidence` end to end.
}

func TestMarkdownDebateSkipsEmptyEpochs(t *testing.T) {
	runDir := t.TempDir()
	lens := "red-lens-evidence"
	// Three chair sittings, and the only thing done in the third is a log entry.
	writeShard(t, runDir, []*record.Event{
		chairSits(t, 1), chairSits(t, 2), chairSits(t, 3),
		recordtest.At(t, lens, lens+":friction:#1", &recordpb.Log{Text: proto.String("not debate content"), Type: recordpb.LogType_LOG_TYPE_DEFECT.Enum(), Source: recordpb.LogSource_LOG_SOURCE_SEAT.Enum()}),
	})
	debate := md(t, runDir, "debate")
	if strings.Contains(debate, "## Epoch") {
		t.Errorf("an epoch with no positions, closings or opinions got a heading:\n%s", debate)
	}
}

// Views are FULL STATE derived from the record: re-rendering the same log is byte-identical.
func TestMarkdownIsDeterministic(t *testing.T) {
	runDir := t.TempDir()
	seatID := "red-chair"
	writeShard(t, runDir, []*record.Event{
		recordtest.At(t, seatID, seatID+":mint:G1", &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM), GapId: proto.String("G1"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), AcceptanceCheck: proto.String("the check runs"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Problem: proto.String("p <with> & entities"), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_HIGH)}),
		recordtest.At(t, seatID, seatID+":mint:G2", &recordpb.Mint{GapId: proto.String("G2"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), AcceptanceCheck: proto.String("the check runs"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Problem: proto.String("q"), Severity: recordtest.P(recordpb.Grade_GRADE_LOW)}),
	})
	names := MarkdownViews()
	first := map[string]string{}
	for _, n := range names {
		first[n] = md(t, runDir, n)
	}
	for i := 0; i < 3; i++ {
		for _, n := range names {
			if got := md(t, runDir, n); got != first[n] {
				t.Errorf("%s changed on re-render %d — the projection is not full state", n, i+1)
			}
		}
	}
	// Prose entities reach the projection unescaped: a markdown file is not HTML.
	if !strings.Contains(first["ledger"], "p <with> & entities") {
		t.Errorf("prose was escaped in the ledger:\n%s", first["ledger"])
	}
}

// THE LEDGER ROW NAMES ITS CLASS WORD, converted from the enum where the row is formatted.
func TestTheLedgerRowNamesItsClassWord(t *testing.T) {
	runDir := t.TempDir()
	writeShard(t, runDir, []*record.Event{
		recordtest.At(t, "red-chair", "red-chair:mint:G1", &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM), GapId: proto.String("G1"),
			Class: recordpb.GapClass_GAP_CLASS_FALSE_UNIVERSAL.Enum(), AcceptanceCheck: proto.String("count the cases"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT),
			Problem: proto.String("a universal claim"), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM)}),
	})
	ledger := md(t, runDir, "ledger")
	if !strings.Contains(ledger, "| class false_universal") || strings.Contains(ledger, "GAP_CLASS_") {
		t.Errorf("the ledger row must carry `class false_universal`:\n%s", ledger)
	}
}
