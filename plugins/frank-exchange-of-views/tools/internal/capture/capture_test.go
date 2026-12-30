package capture

import (
	"archive/tar"
	"compress/gzip"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"google.golang.org/protobuf/proto"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/runlive"
)

// chairRegister opens an epoch: the epoch is the count of red-chair sittings at or before an event
// (events.epoch), so a fixture that means "in epoch N" must seat the chair N times. The seat id carries
// no number, and a chair that has not sat leaves every event in epoch 0 whatever it is called.
func chairRegister(t *testing.T, sitting int) *recordpb.Event {
	t.Helper()
	return recordtest.At(t, "red-chair", "red-chair:register:#"+itoa(sitting),
		&recordpb.Register{ToolVersion: proto.String("test")})
}

// recordWithEpochs writes a minimal run whose board carries one minted gap per epoch, so the
// derived telemetry (view.Telemetry, which TelemetryAudit now computes) has one row per epoch.
func recordWithEpochs(t *testing.T, n int) string {
	t.Helper()
	dir := t.TempDir()
	var evs []*recordpb.Event
	for r := 1; r <= n; r++ {
		seat := "red-chair"
		evs = append(evs, chairRegister(t, r))
		// Every field the record REQUIRES, because it now refuses a mint that omits one. The
		// fixture used to name four; the other three were absent and nothing said so.
		evs = append(evs, recordtest.At(t, seat, seat+":mint:G"+itoa(r), &recordpb.Mint{Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM),
			GapId:           proto.String("G" + itoa(r)),
			Class:           recordpb.GapClass_GAP_CLASS_POLICY_WITHOUT_MECHANISM.Enum(),
			Problem:         proto.String("p"),
			AcceptanceCheck: proto.String("the check runs"),
			CheckKind:       recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT),
			Likelihood:      recordtest.P(recordpb.Grade_GRADE_MEDIUM),
			Impact:          recordtest.P(recordpb.Grade_GRADE_MEDIUM),
		}))
	}
	recordtest.Seed(t, dir, evs...)
	return dir
}

// These table tests carry the coverage of the deleted tests/simulator/{run-scripts,
// record-readers}.test.mjs. The JS SKIP-without-`--bin` cases have no Go analogue (Go always
// holds the record via BoardState); the record-backed audits are tested here with the projected
// counts the orchestrator feeds them (redRounds/blueBlocks/onRecord), which the differential
// pins row-for-row against the JS's spawned views.

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	neg := n < 0
	if neg {
		n = -n
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	if neg {
		return "-" + string(b)
	}
	return string(b)
}

// telemetryAudit runs TelemetryAudit on dir the way capture does: the family off the record.
func telemetryAudit(t *testing.T, dir string) Audit {
	t.Helper()
	run := runtest.Open(t, dir)
	fam, err := record.FamilyOf(run)
	return TelemetryAudit(run, fam, err)
}

func TestTelemetryAudit(t *testing.T) {
	// The red epochs are the record's epochs, not the chair's positions: these fixtures file no
	// position, as a run that ends in PASS files none, and still hold N epochs.
	for _, n := range []int{1, 7} {
		a := telemetryAudit(t, recordWithEpochs(t, n))
		want := "telemetry covers all " + itoa(n) + " red epoch(s) on the record"
		if a.Verdict != "PASS" || a.Detail != want {
			t.Errorf("%d epochs, no position: want PASS %q, got %s %q", n, want, a.Verdict, a.Detail)
		}
	}
	// A record with no epoch is a measured zero: SKIP, and it says the chair never sat.
	if a := telemetryAudit(t, t.TempDir()); a.Verdict != "SKIP" || !strings.Contains(a.Detail, "the chair never sat") {
		t.Errorf("no record: want SKIP naming the chair never sat, got %s %q", a.Verdict, a.Detail)
	}
	// A record that cannot be read is NOT MEASURED, never a count of 0.
	a := TelemetryAudit(runtest.Open(t, t.TempDir()), record.Family{}, errors.New("disk on fire"))
	if a.Verdict != "SKIP" || !strings.HasPrefix(a.Detail, "NOT MEASURED") || !strings.Contains(a.Detail, "disk on fire") {
		t.Errorf("unreadable record: want SKIP NOT MEASURED with the error, got %s %q", a.Verdict, a.Detail)
	}
}

// named lists dir's agent-<id>.jsonl files as the record's sitting closes would name them.
func named(dir string, ids ...string) []record.Transcript {
	var out []record.Transcript
	for _, id := range ids {
		out = append(out, record.Transcript{AgentID: id, Path: filepath.Join(dir, "agent-"+id+".jsonl")})
	}
	return out
}

func TestContextUse(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "agent-big.jsonl"),
		`{"message":{"role":"assistant","model":"claude-haiku-4-5","usage":{"input_tokens":1000,"cache_read_input_tokens":150000,"cache_creation_input_tokens":0,"output_tokens":10}}}`+"\n")
	write(t, filepath.Join(dir, "agent-small.jsonl"),
		`{"message":{"role":"assistant","model":"claude-fable-5","usage":{"input_tokens":1000,"cache_read_input_tokens":150000,"cache_creation_input_tokens":0,"output_tokens":10}}}`+"\n")
	got := ContextUse(named(dir, "big", "small"))
	if got.Verdict != "WARN" {
		t.Errorf("haiku 4.5 over 50%% of its 200k window: want WARN, got %s (%s)", got.Verdict, got.Detail)
	}
	if !strings.Contains(got.Detail, "big") || !strings.Contains(got.Detail, "50% tripwire") {
		t.Errorf("the breaching seat must be named: %s", got.Detail)
	}
	if got := ContextUse(named(dir, "small")).Verdict; got != "PASS" {
		t.Errorf("same tokens on a 1M window is 15%%: want PASS, got %s", got)
	}
	// THE WINDOW IS THE MODEL'S, NOT THE TIER'S: the same prompt on Haiku 5.5, whose window is 1M, is
	// 15% of it. The 2026-10-17 smoke's 118K Haiku 5.5 seat was reported at 59% of a 200K window.
	write(t, filepath.Join(dir, "agent-newhaiku.jsonl"),
		`{"message":{"role":"assistant","model":"claude-haiku-5-5","usage":{"input_tokens":1000,"cache_read_input_tokens":150000,"cache_creation_input_tokens":0,"output_tokens":10}}}`+"\n")
	if got := ContextUse(named(dir, "newhaiku")); got.Verdict != "PASS" {
		t.Errorf("151K of Haiku 5.5's 1M window: want PASS, got %s (%s)", got.Verdict, got.Detail)
	}
	// No usage records → SKIP.
	empty := t.TempDir()
	write(t, filepath.Join(empty, "agent-none.jsonl"), `{"message":{"role":"assistant"}}`+"\n")
	if got := ContextUse(named(empty, "none")).Verdict; got != "SKIP" {
		t.Errorf("no usage records: want SKIP, got %s", got)
	}
}

// promptOf is a one-request transcript: a prompt of the given size, all of it cache read, served by
// the given model.
func promptOf(model string, tokens int) string {
	return fmt.Sprintf(`{"message":{"role":"assistant","model":%q,"usage":{"input_tokens":0,"cache_read_input_tokens":%d,"cache_creation_input_tokens":0,"output_tokens":10}}}`, model, tokens) + "\n"
}

// OPUS 5.6'S WINDOW IS 1M. The 2026-12-26 run's largest prompt, 892,740 tokens on Opus 5.6, was
// reported as 446% of a 200K window while the model had no row; it is 89% of the window it has.
func TestContextUseMeasuresOpusFivePointSixAgainstItsOwnWindow(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "agent-lane.jsonl"), promptOf("claude-opus-5-6", 892740))
	write(t, filepath.Join(dir, "agent-lens.jsonl"), promptOf("claude-opus-5-6", 258000))
	got := ContextUse(named(dir, "lane", "lens"))
	want := "peak 893k = 89% of its 1000k window (agent lane); 2 seats measured; 1 over the 50% tripwire:\n    - lane: 893k / 1000k"
	if got.Verdict != "WARN" || got.Detail != want {
		t.Errorf("want WARN %q, got %s %q", want, got.Verdict, got.Detail)
	}
	// 258K, over the whole of a 200K window, is a quarter of this one.
	if got := ContextUse(named(dir, "lens")); got.Verdict != "PASS" || !strings.Contains(got.Detail, "26% of its 1000k window") {
		t.Errorf("258K of a 1M window: want PASS at 26%%, got %s (%s)", got.Verdict, got.Detail)
	}
}

// A SEAT WHOSE MODEL HAS NO ROW IS NAMED AS NOT MEASURED. It has no window to be a share of: it
// carries no percentage, it is not among the measured seats, and the audit does not pass with it.
func TestContextUseNamesASeatWhoseModelHasNoWindow(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "agent-known.jsonl"), promptOf("claude-opus-5-6", 100000))
	write(t, filepath.Join(dir, "agent-novel.jsonl"), promptOf("claude-opus-9", 893000))
	write(t, filepath.Join(dir, "agent-unnamed.jsonl"),
		`{"message":{"role":"assistant","usage":{"input_tokens":120000,"output_tokens":10}}}`+"\n")
	got := ContextUse(named(dir, "known", "novel", "unnamed"))
	want := "peak 100k = 10% of its 1000k window (agent known); 1 seats measured; 0 over the 50% tripwire\n" +
		"  NOT MEASURED — 2 seats were served by a model with no row in the cost package's price table (a model its transcript does not name, claude-opus-9), so no context window to measure the peak prompt against:\n" +
		"    - novel: 893k on claude-opus-9\n" +
		"    - unnamed: 120k on a model its transcript does not name"
	if got.Verdict != "WARN" || got.Detail != want {
		t.Errorf("want WARN\n%s\ngot %s\n%s", want, got.Verdict, got.Detail)
	}
	// With no seat measurable there is no peak to report: NOT MEASURED, never a pass.
	got = ContextUse(named(dir, "novel"))
	if got.Verdict != "SKIP" || !strings.HasPrefix(got.Detail, "NOT MEASURED — 1 seat was served by a model with no row") || strings.Contains(got.Detail, "%") {
		t.Errorf("only an unknown model: want SKIP NOT MEASURED with no percentage, got %s %q", got.Verdict, got.Detail)
	}
}

// THE SCREEN RUNS AGAIN, AND ON FIELDS.
//
// It caught a report still citing a source red had refuted, by regex-scanning the confidence
// column of red/citation-ledger.md for REFUTED|ABSENT. Red used to type its verdict there as
// prose ("LOW - REFUTED: closed as duplicate"), and real ledgers carried 5-11 such rows.
//
// Two changes killed it. The grade became a CLOSED ENUM of high|medium|low — three values that
// all mean the source SUPPORTS the claim — so there was nowhere to record that a verification
// failed; and the ledger became a rendered projection, so the file the screen read was a `setup`
// stub (46 bytes on the 2026-08-05 run). The result was PASS on every record-mode run. It was
// then made honest (SKIP, naming the gap), which stopped the false green and left the check
// checking nothing.
//
// `lens verify --as refutes|absent` plus `--anchor` is what brings it back (#296, #382), and the
// prose match does not come with it: the screen joins a source to the verifications OF THAT
// SOURCE and asks whether the assembled report still points a reader at it.
func TestAssemblyScreenFailsOnARefutedCitationStillInTheReport(t *testing.T) {
	for _, outcome := range []recordpb.SourceOutcome{
		recordpb.SourceOutcome_SOURCE_OUTCOME_REFUTES,
		recordpb.SourceOutcome_SOURCE_OUTCOME_ABSENT,
	} {
		t.Run(recordpb.Word(outcome), func(t *testing.T) {
			dir := screenRun(t, outcome, "https://example.test/refuted")
			// The assembled report still cites it.
			write(t, filepath.Join(dir, "report.md"), "A claim, sourced.[^1]\n\n[^1]: https://example.test/refuted\n")

			got := AssemblyScreen(runtest.Open(t, dir))
			if got.Verdict != "FAIL" {
				t.Fatalf("verdict = %s, want FAIL — the report cites a source red found against (%s)", got.Verdict, got.Detail)
			}
			if !strings.Contains(got.Detail, "C-00000001") {
				t.Errorf("the detail must name WHICH citation, or the operator cannot act on it: %s", got.Detail)
			}
		})
	}
}

// AND PASSES WHEN THE REPORT DROPPED IT — a real PASS, over a real comparison. A citation leaves
// the report by blue's retire, which takes its anchor out with the sentence.
func TestAssemblyScreenPassesWhenTheRefutedSourceIsGone(t *testing.T) {
	dir := screenRun(t, recordpb.SourceOutcome_SOURCE_OUTCOME_REFUTES, "https://example.test/refuted")
	recordtest.Seed(t, dir, recordtest.Event(t, "blue-respond", &recordpb.Retire{Claim: proto.String("a claim"),
		Reason: proto.String("the source does not hold it"), Anchors: []string{"C-00000001"}}))
	write(t, filepath.Join(dir, "report.md"), "A claim, now sourced elsewhere.[^1]\n\n[^1]: https://example.test/other\n")

	got := AssemblyScreen(runtest.Open(t, dir))
	if got.Verdict != "PASS" {
		t.Fatalf("verdict = %s, want PASS (%s)", got.Verdict, got.Detail)
	}
	// The PASS must still SAY what it screened. "PASS" over an empty comparison is the shape
	// this check spent two releases in.
	if !strings.Contains(got.Detail, "1 citation(s) ever found against by red and 0 computation(s) ever judged unsound") {
		t.Errorf("the PASS does not state what it compared: %s", got.Detail)
	}
}

// A REFUTATION BLUE ANSWERED IS NOT A SOURCE RED REJECTS. m30: the adversary refuted C-4f4b8cfa
// against an inverted sentence (event 401), blue rewrote the sentence (431), and the adversary and
// the evidence lens each read the new one as supported (447, 450). The screen read "any refutation
// ever recorded" and failed the run; the citation's standing is that it holds.
func TestAssemblyScreenJudgesTheCitationsStandingNotItsHistory(t *testing.T) {
	dir := t.TempDir()
	recordtest.Seed(t, dir,
		recordtest.Event(t, "blue-r1", screenCite("C-00000001", "https://example.test/fermat")),
		recordtest.Event(t, "red-lens-adversary", &recordpb.Register{AgentId: proto.String("adversary-1")}),
		recordtest.Event(t, "red-lens-adversary", screenVerify("C-00000001", recordpb.SourceOutcome_SOURCE_OUTCOME_REFUTES)),
	)
	write(t, filepath.Join(dir, "report.md"), "The liar.[^1]\n\n[^1]: https://example.test/fermat\n")
	if got := AssemblyScreen(runtest.Open(t, dir)); got.Verdict != "FAIL" {
		t.Fatalf("a standing refutation of the sentence the report carries: want FAIL, got %s (%s)", got.Verdict, got.Detail)
	}
	recordtest.Seed(t, dir,
		recordtest.Event(t, "blue-respond", &recordpb.BlueEdit{Old: proto.String("the inverted sentence"), New: proto.String("the fixed sentence"),
			Text: proto.String("the base is the liar"), Reopened: []string{"C-00000001"}}),
		recordtest.Event(t, "red-lens-adversary", &recordpb.Register{AgentId: proto.String("adversary-2")}),
		recordtest.Event(t, "red-lens-adversary", screenVerify("C-00000001", recordpb.SourceOutcome_SOURCE_OUTCOME_SUPPORTS)),
	)
	if got := AssemblyScreen(runtest.Open(t, dir)); got.Verdict != "PASS" {
		t.Errorf("a refutation answered by an edit and a fresh supporting check: want PASS, got %s (%s)", got.Verdict, got.Detail)
	}
}

// KEYED BY THE CITATION, NOT ITS URL. m30's C-3b8d7782 and C-f0ae536b cite the url C-4f4b8cfa does,
// so a screen keyed by url fails on a sibling's footnote after the refuted citation itself is gone,
// and names the wrong citation while the refuted one stands.
func TestAssemblyScreenKeysByTheCitationNotItsURL(t *testing.T) {
	const url = "https://example.test/shared"
	dir := t.TempDir()
	recordtest.Seed(t, dir,
		recordtest.Event(t, "blue-r1", screenCite("C-00000001", url)),
		recordtest.Event(t, "blue-r1", screenCite("C-00000002", url)),
		recordtest.Event(t, "red-lens-evidence", screenVerify("C-00000001", recordpb.SourceOutcome_SOURCE_OUTCOME_REFUTES)),
		recordtest.Event(t, "red-lens-evidence", screenVerify("C-00000002", recordpb.SourceOutcome_SOURCE_OUTCOME_SUPPORTS)),
	)
	write(t, filepath.Join(dir, "report.md"), "One.[^1] Two.[^1]\n\n[^1]: "+url+"\n")
	got := AssemblyScreen(runtest.Open(t, dir))
	if got.Verdict != "FAIL" || !strings.Contains(got.Detail, "C-00000001") || strings.Contains(got.Detail, "C-00000002") {
		t.Fatalf("want FAIL naming C-00000001 alone; got %s (%s)", got.Verdict, got.Detail)
	}
	recordtest.Seed(t, dir, recordtest.Event(t, "blue-respond", &recordpb.Retire{Claim: proto.String("one"),
		Reason: proto.String("the source does not hold it"), Anchors: []string{"C-00000001"}}))
	if got := AssemblyScreen(runtest.Open(t, dir)); got.Verdict != "PASS" {
		t.Errorf("the refuted citation retired, its sibling of the same url still cited: want PASS, got %s (%s)", got.Verdict, got.Detail)
	}
}

// screenCite is a blue citation of url at label.
func screenCite(label, url string) *recordpb.Cite {
	return &recordpb.Cite{SourceTextOrigin: recordpb.SourceTextOrigin_SOURCE_TEXT_ORIGIN_EMBEDDED.Enum(), WorkStatus: recordpb.WorkStatus_WORK_STATUS_STANDING.Enum(),
		SourceCompleteness: recordpb.SourceCompleteness_SOURCE_COMPLETENESS_FULL.Enum(), Label: proto.String(label), Url: proto.String(url), Title: proto.String("A Source")}
}

// screenVerify is red's reading of the citation at anchor.
func screenVerify(anchor string, outcome recordpb.SourceOutcome) *recordpb.Verify {
	return &recordpb.Verify{Anchor: proto.String(anchor), Claim: proto.String("the sentence " + anchor + " backs"), Outcome: outcome.Enum(),
		Confidence: recordtest.P(recordpb.Confidence_CONFIDENCE_HIGH), Text: proto.String("read it at the leaf")}
}

// A SUPPORTED CITATION IS NOT SCREENED OUT. `weak` is thin support, not contradiction, and
// conflating them would turn a grading nuance into an assembly failure.
func TestAssemblyScreenIgnoresSupportingVerdicts(t *testing.T) {
	dir := screenRun(t, recordpb.SourceOutcome_SOURCE_OUTCOME_WEAK, "https://example.test/thin")
	write(t, filepath.Join(dir, "report.md"), "A claim.[^1]\n\n[^1]: https://example.test/thin\n")
	if got := AssemblyScreen(runtest.Open(t, dir)); got.Verdict != "PASS" {
		t.Errorf("verdict = %s on a `weak` verification, want PASS (%s)", got.Verdict, got.Detail)
	}
}

// THE TWO SKIPS STAY DISTINGUISHABLE: nothing to screen, and nothing assembled yet.
func TestAssemblyScreenSkipsAreDistinct(t *testing.T) {
	bare := t.TempDir()
	if got := AssemblyScreen(runtest.Open(t, bare)); got.Verdict != "SKIP" || !strings.Contains(got.Detail, "nothing to screen") {
		t.Errorf("no citations: want SKIP naming the empty set, got %s (%s)", got.Verdict, got.Detail)
	}
	unassembled := screenRun(t, recordpb.SourceOutcome_SOURCE_OUTCOME_REFUTES, "https://example.test/refuted")
	got := AssemblyScreen(runtest.Open(t, unassembled))
	if got.Verdict != "SKIP" || !strings.Contains(got.Detail, "no assembled document") {
		t.Errorf("pre-assembly: want SKIP naming the missing artifact, got %s (%s)", got.Verdict, got.Detail)
	}
}

// screenRun seeds a run with one blue citation and one red verification of it.
func screenRun(t *testing.T, outcome recordpb.SourceOutcome, url string) string {
	t.Helper()
	dir := t.TempDir()
	// SEEDED INTO THE RUN'S RECORD, not hand-marshalled into a shard file. The old helper built an
	// Event literal and appended a line; the literal's shape and the file are both gone, and a
	// fixture that still wrote the file would leave this run's board EMPTY while every assertion
	// below carried on passing.
	seed := func(seat string, body proto.Message) {
		recordtest.Seed(t, dir, recordtest.Event(t, seat, body))
	}
	seed("blue-r1",
		&recordpb.Cite{SourceTextOrigin: recordpb.SourceTextOrigin_SOURCE_TEXT_ORIGIN_EMBEDDED.Enum(), WorkStatus: recordpb.WorkStatus_WORK_STATUS_STANDING.Enum(), SourceCompleteness: recordpb.SourceCompleteness_SOURCE_COMPLETENESS_FULL.Enum(), Label: proto.String("C-00000001"), Url: proto.String(url), Title: proto.String("A Source")})
	seed("red-lens-evidence",
		&recordpb.Verify{
			Anchor:     proto.String("C-00000001"),
			Claim:      proto.String("a claim"),
			Outcome:    &outcome,
			Confidence: recordtest.P(recordpb.Confidence_CONFIDENCE_HIGH),
			Text:       proto.String("read it at the leaf"),
		})
	return dir
}

// docketedRun seeds G1, minted by the logic lens, with blue's proposal M1 on it and, where docketing is
// not "", the dispatch's PROPOSAL docketing of that id holding M1; then each party's acts after it:
// closers file their closings, and sitters sit through a sitting without one. With no docketing the
// proposal stands in its minter's window, whose closings are owed as a docketing's are.
func docketedRun(t *testing.T, docketing string, closers, sitters []string) record.Run {
	t.Helper()
	n := 0
	at := func(seat string, body proto.Message) *record.Event {
		n++
		return recordtest.At(t, seat, fmt.Sprintf("%s:%d", seat, n), body)
	}
	evs := []*record.Event{
		at(record.HarnessSeat, &recordpb.Cast{SeatIds: []string{"red-lens-logic", "red-chair", "blue-respond", "judge"}}),
		at("red-chair", &recordpb.Register{}),
		at("red-lens-logic", &recordpb.Mint{GapId: proto.String("G1"), Problem: proto.String("p"),
			RequiredFix: proto.String("f"), AcceptanceCheck: proto.String("the check runs"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
			CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM),
			Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM)}),
		at("blue-respond", &recordpb.Motion{MotionId: proto.String("M1"), Basis: proto.String("the bench's to settle"),
			Filing: &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G1")}},
			Act: &recordpb.Motion_Regrade{Regrade: &recordpb.Regrade{GapId: proto.String("G1"),
				Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: proto.String("the harm needs two failures")}}}),
	}
	if docketing != "" {
		evs = append(evs, at("red-chair", &recordpb.Docketing{DocketingId: proto.String(docketing), GapId: proto.String("G1"),
			Cause: recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL.Enum(), MotionId: proto.String("M1"), Basis: proto.String("unaccepted in its window")}))
	}
	for _, seat := range closers {
		evs = append(evs, at(seat, &recordpb.Closing{GapId: proto.String("G1"), Text: proto.String("the case of " + seat)}))
	}
	for _, seat := range sitters {
		evs = append(evs, at(seat, &recordpb.Register{AgentId: proto.String(seat + "-agent")}),
			at(record.HarnessSeat, &recordpb.SittingClose{AgentId: proto.String(seat + "-agent")}))
	}
	dir := t.TempDir()
	recordtest.Seed(t, dir, evs...)
	return runtest.Open(t, dir)
}

// RECORD-PARITY HOLDS WHAT IS OWED THE BENCH TO THE RECORD: the chair's position at a sitting that
// withheld a PASS its plan permitted, and each party's closing on a docketing — the minter's
// and blue-respond's. A party that sat since the docketing and filed none is short; one that never
// sat after it had no sitting to file in, and is named, not failed.
func TestRecordParityAudit(t *testing.T) {
	seed := func(evs ...*record.Event) record.Run {
		dir := t.TempDir()
		recordtest.Seed(t, dir, evs...)
		return runtest.Open(t, dir)
	}
	chairAct := func(key string, body proto.Message) *record.Event {
		return recordtest.At(t, "red-chair", "red-chair:"+key, body)
	}
	permitted := []*record.Event{chairRegister(t, 1), chairAct("plan", storedPlan(true))}
	if a := RecordParityAudit(seed(permitted...)); a.Verdict != "FAIL" || !strings.Contains(a.Detail, "red-chair sitting 1, which withheld the PASS its plan permitted, filed no position") {
		t.Errorf("a chair sitting that withheld a permitted PASS and filed no position: want a FAIL naming it, got %s (%s)", a.Verdict, a.Detail)
	}
	if a := RecordParityAudit(seed(append(permitted, chairAct("position", &recordpb.Position{PositionId: proto.String(record.NewID("position")), Text: proto.String("why")}))...)); a.Verdict != "PASS" {
		t.Errorf("the withheld PASS is argued: want PASS, got %s (%s)", a.Verdict, a.Detail)
	}
	if a := RecordParityAudit(seed(append(permitted, chairAct("gate", &recordpb.Gate{}))...)); a.Verdict != "PASS" {
		t.Errorf("the chair recorded the PASS and owes no position: want PASS, got %s (%s)", a.Verdict, a.Detail)
	}
	// THE SMOKE'S SITTINGS 4–5: the chair sat with no PASS permitted and filed no position. Nothing
	// was withheld, so nothing is owed.
	if a := RecordParityAudit(seed(chairRegister(t, 1), chairAct("plan", storedPlan(false)))); a.Verdict != "PASS" || strings.Contains(a.Detail, "filed no position") {
		t.Errorf("a chair sitting with no PASS permitted owes no position: want PASS, got %s (%s)", a.Verdict, a.Detail)
	}

	// EACH CLOSING IS KEYED ON WHAT PUT THE GAP BEFORE THE BENCH: the docketing where one stands, and
	// the proposal in its minter's window where none does yet.
	both := []string{"red-lens-logic", "blue-respond"}
	d := record.NewID("docketing")
	for _, tc := range []struct{ docketing, before string }{{d, "docketing " + d}, {"", "proposal M1"}} {
		if a := RecordParityAudit(docketedRun(t, tc.docketing, both, both)); a.Verdict != "PASS" || !strings.Contains(a.Detail, "2 closing(s) owed on docketed gaps, each filed") {
			t.Errorf("%s: both parties filed: want PASS counting two closings, got %s (%s)", tc.before, a.Verdict, a.Detail)
		}
		a := RecordParityAudit(docketedRun(t, tc.docketing, []string{"blue-respond"}, both))
		if a.Verdict != "FAIL" || !strings.Contains(a.Detail, "red-lens-logic's closing on G1 ("+tc.before+") was not filed, and red-lens-logic sat since the docketing") {
			t.Errorf("%s: the lens sat since and filed none: want a FAIL naming it, got %s (%s)", tc.before, a.Verdict, a.Detail)
		}
		if strings.Contains(a.Detail, "blue-respond's closing") {
			t.Errorf("%s: blue filed and is named short: %s", tc.before, a.Detail)
		}
		if a := RecordParityAudit(docketedRun(t, tc.docketing, []string{"blue-respond"}, nil)); a.Verdict != "PASS" || !strings.Contains(a.Detail, "not reached: red-lens-logic's closing on G1") {
			t.Errorf("%s: the lens never sat after it: want PASS naming it not reached, got %s (%s)", tc.before, a.Verdict, a.Detail)
		}
	}
	// A record with no chair sitting and no docketed gap has nothing to hold to it.
	if a := RecordParityAudit(seed(recordtest.At(t, "red-lens-logic", "red-lens-logic:register:#1", &recordpb.Register{}))); a.Verdict != "SKIP" {
		t.Errorf("no chair sitting and no docketed gap: want SKIP, got %s (%s)", a.Verdict, a.Detail)
	}
}

// CAPTURE CLOSES WHAT A LIVE READER CANNOT (#1002, ruling 1). One record, blue's last sitting with
// no stop and no register after it: a reader while the run runs cannot tell it from a sitting in
// flight and leaves it unresolved; capture reads the finished run, where the end of the record
// closes it. The shape is a headless seat, whose agent fires
// no stop, sitting twice, the second time — G4 still open — filing nothing.
func TestCaptureClosesTheLastSittingALiveReaderCannot(t *testing.T) {
	n := 0
	at := func(seat string, body proto.Message) *record.Event {
		n++
		return recordtest.At(t, seat, fmt.Sprintf("%s:%d", seat, n), body)
	}
	mint := func(g string) *record.Event {
		return at("red-lens-evidence", &recordpb.Mint{GapId: proto.String(g), Problem: proto.String("p"),
			RequiredFix: proto.String("f"), AcceptanceCheck: proto.String("the check runs"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
			CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM),
			Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM)})
	}
	launcher := &recordpb.Register{AgentId: proto.String("agent_blue_respond")}
	dir := t.TempDir()
	recordtest.Seed(t, dir,
		at("red-chair", &recordpb.Register{}), mint("G1"),
		at("red-chair", &recordpb.Dispatch{Pin: proto.Int64(2), SeatId: proto.String("blue-respond"), GapIds: []string{"G1"}}),
		at("blue-respond", launcher),
		at("blue-respond", &recordpb.BlueEdit{Answers: proto.String("G1"), Old: proto.String("a"), New: proto.String("b")}),
		at("red-chair", &recordpb.Register{}), mint("G4"),
		at("red-chair", &recordpb.Dispatch{Pin: proto.Int64(7), SeatId: proto.String("blue-respond"), GapIds: []string{"G4"}}),
		at("blue-respond", launcher),
	)
	run := runtest.Open(t, dir)
	fam, err := record.FamilyOf(run)
	if err != nil {
		t.Fatal(err)
	}

	live := record.BlueSittings(fam.Events, fam.At, record.WhileRunning)
	if len(live) != 2 || live[0].Unresolved || !live[1].Unresolved {
		t.Fatalf("while the run runs, the first sitting is closed by blue's next register and the last is unresolved: %+v", live)
	}
	after := record.BlueSittings(fam.Events, fam.At, record.AfterTheRun)
	if len(after) != 2 || after[0].Unresolved || after[1].Unresolved {
		t.Fatalf("after the run, the end of the record closes the last sitting: %+v", after)
	}
}

func TestModelTierAudit(t *testing.T) {
	run, tr := t.TempDir(), t.TempDir()
	// A judgment seat (red-chair) running on haiku while configured for opus → dearer? No: haiku
	// cheaper than opus → WARN. Configure judgment=haiku, seat on fable → dearer → FAIL.
	write(t, filepath.Join(run, "inputs", "run-config.json"), `{"seats":{"red-chair":{"harness":"claude","model":"claude-haiku-4-5"}}}`)
	write(t, filepath.Join(tr, "agent-m.jsonl"),
		`{"message":{"role":"assistant","model":"claude-fable-5","usage":{"input_tokens":10,"output_tokens":5}}}`+"\n"+
			`{"message":{"role":"assistant","model":"claude-fable-5"}}`+"\n")
	// The transcript head must classify to a tier-bound seat; prepend a red-chair marker.
	write(t, filepath.Join(tr, "agent-m.jsonl"),
		`{"prompt":"Red chair, round 1"}`+"\n"+
			`{"message":{"role":"assistant","model":"claude-fable-5","usage":{"input_tokens":10,"output_tokens":5}}}`+"\n")
	got := ModelTierAudit(runtest.Open(t, run), named(tr, "m"))
	if got.Verdict != "FAIL" {
		t.Errorf("judgment seat dearer than configured: want FAIL, got %s (%s)", got.Verdict, got.Detail)
	}
	// No models in run-config → SKIP.
	bare := t.TempDir()
	write(t, filepath.Join(bare, "inputs", "run-config.json"), `{}`)
	if got := ModelTierAudit(runtest.Open(t, bare), named(tr, "m")).Verdict; got != "SKIP" {
		t.Errorf("no run-config models: want SKIP, got %s", got)
	}
}

// A BOUND AGENT'S TIER IS CHECKED UNDER THE SEAT THE RECORD NAMES. The frontier's prompt states the
// topic before the words that name the seat; under a long topic its head names no seat, and the
// audit warned that the seat could not be identified while the record held its register.
func TestModelTierAuditChecksABoundAgentUnderTheSeatTheRecordNames(t *testing.T) {
	run, tr := t.TempDir(), t.TempDir()
	write(t, filepath.Join(run, "inputs", "run-config.json"),
		`{"seats":{"frontier":{"harness":"claude","model":"claude-opus-5-6"}}}`)
	recordtest.Seed(t, run,
		recordtest.At(t, "frontier", "frontier:register:#1",
			&recordpb.Register{ToolVersion: proto.String("test"), AgentId: proto.String("f")}),
	)
	topic := strings.Repeat("whether the report is a typed tree or marked text, ", 60)
	head := `{"message":{"role":"user","content":"Research debate opening for topic: \"` + topic + `\".\nFormulate 3-5 frontier hypotheses"}}` + "\n"
	write(t, filepath.Join(tr, "agent-f.jsonl"), head+promptOf("claude-opus-5-6", 1000))
	got := ModelTierAudit(runtest.Open(t, run), named(tr, "f"))
	if strings.Contains(got.Detail, "could not be identified") {
		t.Errorf("the record binds the agent to the frontier, so its seat is identified; got %s: %s", got.Verdict, got.Detail)
	}
	// The same transcript on a dearer model than the frontier's configured one fails under its seat.
	write(t, filepath.Join(run, "inputs", "run-config.json"),
		`{"seats":{"frontier":{"harness":"claude","model":"claude-haiku-5-5"}}}`)
	got = ModelTierAudit(runtest.Open(t, run), named(tr, "f"))
	if got.Verdict != "FAIL" || !strings.Contains(got.Detail, "frontier ran on opus, DEARER") {
		t.Errorf("a bound frontier on a dearer tier: want FAIL naming the frontier, got %s: %s", got.Verdict, got.Detail)
	}
}

// The harvest reads THE RECORD. It used to read the harness journal's envelopes — a seat's own
// account of what it ruled — so an under-reported ruling was silently un-harvestable and the
// miss returned the same "0 rulings" as an honest quiet run (#413).
func TestHarvestPrecedents(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "law"), 0o755); err != nil {
		t.Fatal(err)
	}
	runDir := filepath.Join(repo, "research", "2026-07-18_law-test")
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	longRationale := strings.Repeat("context clause ", 45) + "Direction owed: TRAILING_ACTIONABLE_TAIL"
	if len(longRationale) <= 600 {
		t.Fatal("fixture must exceed the old 600-char cap")
	}
	board := record.NewFamily(nil, record.Merged{Events: []*record.Event{
		// THE BENCH'S DISPOSITION IS A DOCKET MOTION'S RULING, and it takes both events. The
		// gap rides the FILING — the harvest joins them through record.Motions to learn which
		// gap a disposition settled — so a fixture with only the ruling would anchor every
		// harvested holding to the empty string and still report a full count.
		recordtest.Event(t, "red-chair", &recordpb.Motion{
			MotionId: proto.String("M3"),
			Basis:    proto.String("red cannot settle G2"),
			Filing:   &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G2")}},
		}),
		recordtest.Event(t, "judge", &recordpb.MotionRule{
			MotionId: proto.String("M3"),
			Opinion:  proto.String("the cost of the repair exceeds the exposure"),
			Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{
				Disposition: recordpb.Disposition_DISPOSITION_DEFECT_ACCEPTED.Enum(),
				Principle:   proto.String("a known cost beats an unknown one"),
				Tension:     proto.String("economy"), ReviewFlag: proto.String("none: the acceptance check settles it"),
				Settled: proto.String("the claim as it stood may not be re-asserted"),
				Final:   proto.Bool(true),
			}},
		}),
		// The petition's FILER is on the motion event, not on the ruling — the ruling names
		// only the motion. Harvesting the petitioner means joining the two.
		recordtest.Event(t, "blue-respond", &recordpb.Motion{
			MotionId: proto.String("M4"),
			Basis:    proto.String("the demand buries a hazard"),
			Filing:   &recordpb.Motion_Petition{Petition: &recordpb.PetitionMotion{}},
		}),
		recordtest.Event(t, "judge", &recordpb.MotionRule{
			MotionId: proto.String("M4"),
			Opinion:  proto.String("scope narrowed to shipped artifacts"),
			Ruling:   &recordpb.MotionRule_Petition{Petition: recordpb.PetitionRuling_PETITION_RULING_GRANTED},
		}),
		// THE RULER'S ARGUMENT IS `MotionRule.opinion` NOW — the prose channel every subject's
		// ruling carries — which is what the no-truncation assertion below reads.
		recordtest.Event(t, "red-chair", &recordpb.Motion{
			MotionId: proto.String("M5"),
			Basis:    proto.String("put G1 to the bench"),
			Filing:   &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G1")}},
		}),
		recordtest.Event(t, "judge", &recordpb.MotionRule{
			MotionId: proto.String("M5"),
			Opinion:  proto.String(longRationale),
			Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{
				Disposition: recordpb.Disposition_DISPOSITION_REMANDED.Enum(),
				Principle:   proto.String("a deferral still owes a direction"),
				Tension:     proto.String("economy"), ReviewFlag: proto.String("none: the acceptance check settles it"),
				Settled:   proto.String(""),
				Direction: proto.String("a reproduction on the shipped binary"),
			}},
		}),
		// #361's verb. It moves no gap and has no envelope field, so it was unreachable by
		// construction — the one verb whose whole purpose is stating a holding.
		recordtest.Event(t, "judge", &recordpb.Declare{
			Holding: proto.String("verified means an act of looking"),
		}),
		// An answer to a proposed act is deliberately NOT harvested: promoting it without the ask it
		// answered would strip its scope. If this ever starts appearing, it was a decision.
		recordtest.Event(t, "judge", &recordpb.MotionRule{
			MotionId: proto.String("M1"),
			Opinion:  proto.String("disclosure does not lower likelihood"),
			Ruling:   &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{SidedWith: recordpb.SidedWith_SIDED_WITH_RAISER.Enum()}},
		}),
	}})

	r := HarvestPrecedents(runtest.New(t, runDir), filepath.Join(repo, "law"), board.Events)
	// ONLY THE DECLARATION. The board above also holds two docket dispositions and a granted
	// petition, and none of them is a candidate holding: they dispose of something, they do not
	// state a rule. Harvesting them produced a corpus of 76 entries in which 68 stated no rule at
	// all, and a reviewer could not find the six that did.
	if r.Count != 1 {
		t.Fatalf("want 1 ruling harvested (the declaration alone), got %d", r.Count)
	}
	out, err := os.ReadFile(r.Path)
	if err != nil {
		t.Fatal(err)
	}
	body := string(out)
	if !strings.Contains(body, "[PERSUASIVE]") || strings.Contains(body, "[AFFIRMED") {
		t.Errorf("everything starts persuasive")
	}
	// A DISPOSITION IS NOT A HOLDING, and it is no longer filed as one. The first repair made
	// that visible — `holding: closed` became a placeholder, so an unpromotable ruling LOOKED
	// unpromotable — which was the right fix at the wrong layer: legible noise is still noise, and
	// it still buried the entries a reviewer could act on. Now the ruling simply is not harvested:
	// it disposed of a gap, it is on the record, and `show debate` renders it.
	for _, gone := range []string{"disposition: defect_accepted", "disposition: granted",
		"holding: <reviewer: state the rule this ruling applied"} {
		if strings.Contains(body, gone) {
			t.Errorf("a ruling that states no rule was harvested as candidate law: %q", gone)
		}
	}
	// ...except a declaration, whose whole purpose is to state a holding.
	if !strings.Contains(body, "holding: verified means an act of looking") {
		t.Errorf("a declaration's text IS the holding and must not be replaced by a placeholder")
	}
	if !strings.Contains(body, "facts: <reviewer: fill from the cited record") {
		t.Errorf("the harvest never invents facts")
	}
	if !strings.Contains(body, "source: 2026-07-18_law-test") {
		t.Errorf("holdings carry their source anchor")
	}
	// A DECLARATION DISPOSES OF NOTHING, so it is not framed as a disposition. This read
	// "disposition of " with an empty gap id while docket rulings filled the file around it.
	if strings.Contains(body, "disposition of \n") || strings.Contains(body, "source: 2026-07-18_law-test,\n") {
		t.Errorf("a declaration carries a disposition's framing with nothing in it:\n%s", body)
	}
	// Petitions are rulings on a request, not statements of a rule, so they are no longer
	// harvested as candidate law.
	if strings.Contains(body, "petition by blue-respond") {
		t.Errorf("a petition ruling was harvested as candidate law:\n%s", body)
	}
	if !strings.Contains(body, "verified means an act of looking") {
		t.Errorf("a declared holding must reach the harvest (#361):\n%s", body)
	}
	if strings.Contains(body, "disclosure does not lower likelihood") {
		t.Errorf("a grade ruling is out of scope by decision — if that changed, change this test deliberately")
	}

	// No law/ dir → not written, reason names law.
	noLaw := HarvestPrecedents(runtest.New(t, runDir), filepath.Join(repo, "absent"), board.Events)
	if noLaw.Written || !strings.Contains(noLaw.Reason, "law") {
		t.Errorf("absent law dir: want not-written with law reason, got %+v", noLaw)
	}
}

// The honest quiet run: no rulings on the record, and the line says so.
func TestAQuietRunHarvestsNoRulings(t *testing.T) {
	runDir := filepath.Join(t.TempDir(), "2026-08-15_quiet")
	quiet := HarvestPrecedents(runtest.New(t, runDir), filepath.Join(t.TempDir(), "law"), nil)
	if quiet.Reason != "" || quiet.Rulings != 0 || precedentLine(quiet) != "precedent harvest: no rulings this run" {
		t.Errorf("a quiet run reads as something else: %+v — %q", quiet, precedentLine(quiet))
	}
}

// docketRuled is one docketed gap and the bench's ruling on it: the two events a disposition takes.
func docketRuled(t *testing.T, motion, gap string) []*record.Event {
	t.Helper()
	return []*record.Event{
		recordtest.Event(t, "red-chair", &recordpb.Motion{
			MotionId: proto.String(motion),
			Basis:    proto.String("at impasse on " + gap),
			Filing:   &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String(gap)}},
		}),
		recordtest.Event(t, "judge", &recordpb.MotionRule{
			MotionId: proto.String(motion),
			Opinion:  proto.String("remanded: two cross-references are unrepaired"),
			Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{
				Disposition: recordpb.Disposition_DISPOSITION_REMANDED.Enum(),
				Direction:   proto.String("the two sentences rewritten"),
			}},
		}),
	}
}

// A BENCH THAT RULED AND DECLARED NOTHING HAS RULINGS ON THE RECORD, AND THE HARVEST SAYS SO.
//
// THE RECORD IS THE ONE COUNT. The #1663 smoke's capture read "the record holds 5 docket and petition
// ruling(s) and the envelopes claim 0": the bench's envelopes carry no ruling, so a count of them held
// against the record called every ruled run divergent.
func TestTheHarvestCountsTheRecordsRulings(t *testing.T) {
	law := filepath.Join(t.TempDir(), "law")
	run := runtest.New(t, filepath.Join(t.TempDir(), "2026-10-09_ruled-not-declared"))
	ruled := docketRuled(t, "M-2623785c", "G-8deb05ed")

	t.Run("a ruling and no declaration: the ruling is named, and nothing else is said of it", func(t *testing.T) {
		r := HarvestPrecedents(run, law, ruled)
		if r.Written || r.Count != 0 || r.Rulings != 1 {
			t.Fatalf("want nothing filed and 1 ruling on the record: %+v", r)
		}
		line := precedentLine(r)
		if !strings.Contains(line, "no declaration this run") || !strings.Contains(line, "holds 1 docket and petition ruling(s)") {
			t.Errorf("the line does not say a ruling is on the record and none is a declaration: %q", line)
		}
		if strings.Contains(line, "envelopes") || strings.Contains(line, "divergence") || strings.Contains(line, "no rulings") {
			t.Errorf("a ruled run is reported as a divergence, or the ruling as absent: %q", line)
		}
	})
	t.Run("a declaration is filed beside the ruling", func(t *testing.T) {
		if err := os.MkdirAll(law, 0o755); err != nil {
			t.Fatal(err)
		}
		evs := append(append([]*record.Event{}, ruled...),
			recordtest.Event(t, "judge", &recordpb.Declare{Holding: proto.String("verified means an act of looking")}))
		r := HarvestPrecedents(run, law, evs)
		if !r.Written || r.Count != 1 || r.Rulings != 1 {
			t.Fatalf("want the declaration filed beside 1 ruling: %+v", r)
		}
		if line := precedentLine(r); !strings.Contains(line, "1 declaration(s) -> ") || strings.Contains(line, "envelopes") {
			t.Errorf("a filed declaration reads as a divergence: %q", line)
		}
	})
}

// A nil board is the harvest having no record to read at all. It must not panic and must not
// promote anything — the caller passes the same board the record-backed audits use.
func TestHarvestWithNoBoardPromotesNothing(t *testing.T) {
	r := HarvestPrecedents(runtest.New(t, filepath.Join(t.TempDir(), "2026-08-15_nil")), t.TempDir(), nil)
	if r.Written || r.Count != 0 {
		t.Errorf("no board, no promotion: %+v", r)
	}
}

func TestWriteScorecardsAppends(t *testing.T) {
	memory := t.TempDir()
	runA := filepath.Join(t.TempDir(), "2026-07-01_first-run")
	runB := filepath.Join(t.TempDir(), "2026-07-18_second-run")
	if err := os.MkdirAll(runA, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(runB, 0o755); err != nil {
		t.Fatal(err)
	}
	a := WriteScorecards(runtest.Open(t, runA), nil, memory, nil)
	if !a.Written || a.Cards < 1 {
		t.Fatalf("every card is written: %+v", a)
	}
	card := filepath.Join(memory, "red-scorecard.md")
	first, _ := os.ReadFile(card)
	if !strings.HasPrefix(string(first), "# red scorecard") {
		t.Errorf("a card born this run gets its header")
	}
	if !strings.Contains(string(first), "## 2026-07-01_first-run") {
		t.Errorf("the run directory name labels the series")
	}
	WriteScorecards(runtest.Open(t, runB), nil, memory, nil)
	second, _ := os.ReadFile(card)
	s := string(second)
	if !strings.Contains(s, "## 2026-07-01_first-run") || !strings.Contains(s, "## 2026-07-18_second-run") {
		t.Errorf("both runs present — the series is appended, never overwritten")
	}
	if strings.Count(s, "# red scorecard") != 1 {
		t.Errorf("the header is written once, not re-stamped each run")
	}
	if strings.Index(s, "2026-07-01_first-run") > strings.Index(s, "2026-07-18_second-run") {
		t.Errorf("chronological, because appended")
	}
	// No memory dir → not written.
	r := WriteScorecards(runtest.Open(t, runA), nil, filepath.Join(memory, "no-such-dir"), nil)
	if r.Written || !strings.Contains(r.Reason, "scorecards need the tracked memory dir") {
		t.Errorf("absent memory dir: want not-written, got %+v", r)
	}
}

// jsSlice must count UTF-16 code units, not bytes — JS String.slice(0,n) does. An em-dash
// (U+2014) is 3 UTF-8 bytes but 1 UTF-16 unit; a byte-based cut lands short and diverges from
// the JS this ports (the real-data differential caught it in the friction 60-char prefix match).
func TestJsSliceCountsUTF16Units(t *testing.T) {
	// 5 chars before the em-dash, then "—" (1 unit / 3 bytes), then more. slice(0,7) in JS keeps
	// "abcde—b" (7 units); a byte cut would stop 2 bytes into the em-dash's 3, dropping it.
	s := "abcde—bcdef"
	if got := jsSlice(s, 7); got != "abcde—b" {
		t.Fatalf("jsSlice(%q,7) = %q, want %q (em-dash is 1 UTF-16 unit, not 3 bytes)", s, got, "abcde—b")
	}
	// Cut landing exactly on the em-dash boundary keeps it.
	if got := jsSlice(s, 6); got != "abcde—" {
		t.Fatalf("jsSlice(%q,6) = %q, want %q", s, got, "abcde—")
	}
	// n past the end returns the whole string.
	if got := jsSlice(s, 100); got != s {
		t.Fatalf("jsSlice past end = %q, want %q", got, s)
	}
	// Pure ASCII still slices by count.
	if got := jsSlice("hello world", 5); got != "hello" {
		t.Fatalf("ascii jsSlice = %q, want %q", got, "hello")
	}
}

func TestFoldCarriesEverySectionToItsHome(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "run.md")
	costMd := filepath.Join(dir, "cost.md")
	auditMd := filepath.Join(dir, "run-record-audit.md")
	os.WriteFile(report, []byte("# The run\n\n## Friction\n\nbody.\n"), 0o644)
	os.WriteFile(costMd, []byte("# Cost audit\n\nMeasured from 3 transcripts in /tmp/x.\n\n"+
		"## Per seat-epoch\n\n| epoch | seat | $ |\n|---|---|---|\n| 1 | red-lens | $0.42 |\n\n"+
		"## Per seat (measured)\n\n| seat | turns |\n|---|---|\n| red-lens | 121 |\n\n"+
		"## Notes\n\n- cache stuff\n\n"+
		"## Tier check\n\n- all seats ran at their configured tier\n\n"+
		"## Board telemetry\n\n| epoch | open |\n|---|---|\n| 1 | 8 |\n"), 0o644)
	os.WriteFile(auditMd, []byte("# Run record audit\n\n- dispatch-parity: PASS\n"), 0o644)

	msg := foldCaptureArtifacts(report, costMd, auditMd)
	if msg == "" {
		t.Fatal("expected a fold message")
	}
	got := string(mustRead(t, report))

	// EVERY SECTION HAS A HOME. The previous fold carried one table of five sections and reported
	// success; the other four were written, archived and never read by anyone reading the run.
	for _, want := range []string{
		"## Cost", "### Per seat-epoch", "### Per seat (measured)", "### Notes",
		"## Tier check", "## Board telemetry", "## Integrity audits",
		"red-lens | $0.42", "| red-lens | 121 |", "cache stuff",
		"configured tier", "| 1 | 8 |", "dispatch-parity: PASS",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("the folded run document is missing %q:\n%s", want, got)
		}
	}

	// NOT EVERYTHING IS "COST". A tier mismatch is a provisioning finding and telemetry is the
	// round trend; filing either under a spending heading puts it where nobody would look.
	if strings.Contains(got, "## Cost\n\n### Tier check") {
		t.Error("the tier check was filed under Cost")
	}
	// The heading a section brings is DEMOTED, not duplicated: "## Cost" immediately followed by
	// another "## " is a heading with nothing beneath it.
	if strings.Contains(got, "## Cost\n\n## ") {
		t.Errorf("## Cost shipped as an empty heading:\n%s", got)
	}
	// The preamble describes cost.md, not the run, and must not be carried in.
	if strings.Contains(got, "Measured from 3 transcripts") {
		t.Errorf("cost.md's own provenance line was folded into the run document:\n%s", got)
	}

	// Idempotent: capture is re-runnable and a second pass must not append the same sections.
	before := got
	foldCaptureArtifacts(report, costMd, auditMd)
	if after := string(mustRead(t, report)); after != before {
		t.Error("a second fold changed the run document — not idempotent")
	}

	// No run document → no-op, no panic.
	if foldCaptureArtifacts(filepath.Join(dir, "nope.md"), costMd, auditMd) != "" {
		t.Error("an absent run document should be a silent no-op")
	}
}

// AN UNROUTED SECTION IS REFUSED, NOT SKIPPED.
//
// This is the exact defect being repaired: a section with no route used to vanish while the fold
// reported success. A new section in cost.md must fail loudly here rather than go missing from
// every future run document.
func TestFoldRefusesASectionItHasNoHomeFor(t *testing.T) {
	dir := t.TempDir()
	report := filepath.Join(dir, "run.md")
	costMd := filepath.Join(dir, "cost.md")
	os.WriteFile(report, []byte("# The run\n"), 0o644)
	os.WriteFile(costMd, []byte("# Cost audit\n\n## Per seat-epoch\n\nx\n\n## Brand New Section\n\ny\n"), 0o644)

	msg := foldCaptureArtifacts(report, costMd, filepath.Join(dir, "absent.md"))
	if !strings.Contains(msg, "REFUSED") || !strings.Contains(msg, "Brand New Section") {
		t.Errorf("an unrouted section must be refused BY NAME; got %q", msg)
	}
	if strings.Contains(string(mustRead(t, report)), "## Cost") {
		t.Error("the fold wrote a partial document rather than refusing whole")
	}
}

func mustRead(t *testing.T, path string) []byte {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// A STRAY IS A RECORDS TREE WITH NO RUN AROUND IT.
//
// Measured (#358): a seat resolved a relative --run against its own working directory and built a
// second blackboard beside the real one — the lane's whole draft, its own shards and locks —
// while the run it was dispatched into stayed empty. The run survived, which is why nothing
// noticed: work landing outside the run is indistinguishable from a seat that produced nothing.
func TestStrayRecordsAuditFindsShardsOutsideAnyRun(t *testing.T) {
	repo := t.TempDir()
	if err := os.MkdirAll(filepath.Join(repo, "plugins"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The run being captured.
	runDir := filepath.Join(repo, "research", "the-run")
	write(t, filepath.Join(runDir, "inputs", "run-config.json"), `{"topic":"t"}`)
	write(t, filepath.Join(runDir, "records", "events-red-chair-aaaaaaaa.jsonl"), "{}\n")

	if got := StrayRecordsAudit(repo, runDir); got.Verdict != "PASS" {
		t.Fatalf("a clean repo reported %s: %s", got.Verdict, got.Detail)
	}

	// A PAST RUN IS NOT A STRAY. Every run has records/, and reporting them would bury the
	// finding under the corpus — the discriminator is whether anything SET THE DIRECTORY UP.
	past := filepath.Join(repo, "research", "an-older-run")
	write(t, filepath.Join(past, "inputs", "run-config.json"), `{"topic":"t"}`)
	write(t, filepath.Join(past, "records", "events-blue-lane-1-bbbbbbbb.jsonl"), "{}\n")
	if got := StrayRecordsAudit(repo, runDir); got.Verdict != "PASS" {
		t.Fatalf("a past run was reported as a stray: %s", got.Detail)
	}

	// The measured shape: a records tree under tools/, from a relative path resolved there.
	write(t, filepath.Join(repo, "plugins", "tools", "research", "the-run", "records", "events-blue-lane-1-cccccccc.jsonl"), "{}\n")
	got := StrayRecordsAudit(repo, runDir)
	if got.Verdict != "FAIL" {
		t.Fatalf("a stray shard tree reported %s: %s", got.Verdict, got.Detail)
	}
	if !strings.Contains(got.Detail, "tools/research/the-run/records") {
		t.Errorf("the detail must name WHERE the stray is, or an operator cannot go and look: %s", got.Detail)
	}
}

// THE DISCARDED-EVENTS TEST IS GONE WITH THE AUDIT IT COVERED.
//
// It built two shard files under one seat id and asserted the audit FAILED the run, because the
// losing shard's events survived nowhere. There are no shards: both sittings are rows in one
// table, told apart by nothing that selects a winner, so the loss it detected is unrepresentable
// rather than merely absent. capture.go records the same reasoning where the audit used to be.
//
// Deleting the test rather than pinning it to a permanent PASS is the same decision as deleting
// the audit: a green check for a condition that cannot occur reads as evidence and is not.

// #270: capture is the step that CLOSES a run, and it used to be silent about the one piece of
// state that says the run is open.
//
// The old code appended a line only when it removed a marker. Absence printed nothing — so a
// capture run from a subdirectory (the path is cwd-rooted) found no marker, removed nothing, and
// reported a clean run, while the real marker stayed behind telling every later un-flagged verb
// it was still inside that run.
func TestCaptureSaysWhatHappenedToTheMarker(t *testing.T) {
	t.Run("removed", func(t *testing.T) {
		cwd := t.TempDir()
		write(t, filepath.Join(cwd, ".claude", "run-live.json"), `{"runs":[{"runDir":"research/x"}]}`)
		got := closeMarker(t, cwd, "research/x")
		if got != "run-live marker: removed" {
			t.Errorf("got %q", got)
		}
		if _, err := os.Stat(filepath.Join(cwd, ".claude", "run-live.json")); !os.IsNotExist(err) {
			t.Error("the marker must actually be gone, not merely reported gone")
		}
	})

	t.Run("absent is STATED, not silent", func(t *testing.T) {
		cwd := t.TempDir()
		got := closeMarker(t, cwd, "research/x")
		if got == "" {
			t.Fatal("silence is the defect: it reads identically to a successful removal being omitted")
		}
		if !strings.Contains(got, "none at") {
			t.Errorf("the line must say there was none: %q", got)
		}
		// The wrong-cwd case is the one that costs something, so the line has to raise it.
		if !strings.Contains(got, "not the project root") {
			t.Errorf("the line must name the reason a marker can be missed rather than absent: %q", got)
		}
		if !strings.Contains(got, cwd) {
			t.Errorf("the line must name the path it looked at, or the operator cannot check it: %q", got)
		}
	})
}

// ---- liveness ----

// writeRunForLiveness lays down `n` events `gap` apart, ending at `last`. `outcome` makes the last
// one a bench `outcome`, which is what separates a finished run from a killed one — see
// LivenessAudit.
//
// SEEDED THROUGH THE STORE. This hand-wrote an `events-<seat>-<nonce>.jsonl` line at a time with
// Fprintf. There are no shards, so it produced a run whose record was EMPTY and LivenessAudit
// answered "no events in this run" for every case — a fixture failing in a way that reads like the
// audit having an opinion.
func writeRunForLiveness(t *testing.T, n int, gap time.Duration, last time.Time, outcome bool) record.Run {
	t.Helper()
	dir := t.TempDir()
	stamp := "2006-01-02T15:04:05.000000000Z07:00"
	evs := make([]*recordpb.Event, 0, n)
	for i := 0; i < n; i++ {
		ts := last.Add(-time.Duration(n-1-i) * gap).UTC().Format(stamp)
		if outcome && i == n-1 {
			evs = append(evs, recordtest.Stamped(recordtest.At(t, "judge-terminal", "judge-terminal:outcome:#1", &recordpb.Outcome{
				Verdict: recordtest.P(recordpb.RunOutcome_RUN_OUTCOME_CEILING),
				Prose:   proto.String("the round ceiling arrived before red could pass the final revision"),
			}), ts))
			continue
		}
		evs = append(evs, recordtest.Stamped(recordtest.At(t, "red-lens-evidence", fmt.Sprintf("red-lens-evidence:verify:k%d", i), &recordpb.Verify{
			Anchor: proto.String(fmt.Sprintf("C-%08x", i)), Text: proto.String("a reading"), Claim: proto.String("c"), Outcome: recordtest.P(recordpb.SourceOutcome_SOURCE_OUTCOME_SUPPORTS), Confidence: recordtest.P(recordpb.Confidence_CONFIDENCE_HIGH),
		}), ts))
	}
	recordtest.Seed(t, dir, evs...)
	return runtest.Open(t, dir)
}

// THE PAIR IS THE POINT. Both runs are equally silent; only one of them finished. This audit's
// own first draft looked at silence alone and failed BOTH of the day's real runs — a gate firing
// on the healthy case, which is the defect class it was written to catch.
func TestLivenessSeparatesFinishedFromTerminatedAtEqualSilence(t *testing.T) {
	now := time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC)
	captureAt := now.Add(41 * time.Minute)

	killed := LivenessAudit(writeRunForLiveness(t, 10, 20*time.Second, now, false), captureAt)
	if killed.Verdict != "FAIL" {
		t.Errorf("a run with no terminal outcome, silent 41m, audited %s — want FAIL:\n%s", killed.Verdict, killed.Detail)
	}
	if !strings.Contains(killed.Detail, "TERMINATED") {
		t.Errorf("the FAIL does not say the run was terminated:\n%s", killed.Detail)
	}

	finished := LivenessAudit(writeRunForLiveness(t, 10, 20*time.Second, now, true), captureAt)
	if finished.Verdict != "PASS" {
		t.Errorf("a run that recorded its outcome and was captured 41m later audited %s — a finished "+
			"run is quiet BECAUSE it finished, and silence must not convict it:\n%s", finished.Verdict, finished.Detail)
	}
}

// Captured while seats are still writing: unusual, the operator's call, and not a finding.
func TestLivenessDoesNotConvictACaptureMidRun(t *testing.T) {
	now := time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC)
	a := LivenessAudit(writeRunForLiveness(t, 10, 20*time.Second, now, false), now.Add(15*time.Second))
	if a.Verdict != "PASS" {
		t.Errorf("captured 15s after the last event audited %s — want PASS:\n%s", a.Verdict, a.Detail)
	}
	if !strings.Contains(a.Detail, "mid-run") {
		t.Errorf("the PASS does not say it was captured mid-run:\n%s", a.Detail)
	}
}

// Too thin to judge reports itself. A capture over a record it cannot age must not tell a reader
// the run finished cleanly.
func TestLivenessReportsNotMeasuredRatherThanPassing(t *testing.T) {
	now := time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC)
	a := LivenessAudit(writeRunForLiveness(t, 3, time.Minute, now, false), now.Add(3*time.Hour))
	if a.Verdict != "SKIP" {
		t.Errorf("a 3-event record audited %s — want SKIP:\n%s", a.Verdict, a.Detail)
	}
}

// A RECORD THAT CANNOT BE READ IS NOT A RUN IN FLIGHT. TerminalVerdict's "" means "no outcome
// recorded", and the audit would convict a healthy, finished run as TERMINATED on a transient read
// failure if the error folded into it. TerminalVerdict makes two reads — the bench's recorded
// outcome, and the record's own derivation when the bench is silent — and each is failed in turn,
// because the fold was removed from the first and left on the second, where a busy record under
// the halt read convicted exactly as before. The failure is made by dropping a table through the
// run's cached handle, the same way every later read of that run would then fail.
func TestLivenessReportsAnUnreadableRecordRatherThanConvicting(t *testing.T) {
	now := time.Date(2026, 8, 22, 12, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name    string
		outcome bool   // the bench recorded one, so RecordedOutcome is the read that answers
		drop    string // what the failing read asks for
		object  string // its name, which the SKIP must carry
	}{
		{"the recorded outcome", true, `DROP TABLE "outcome"`, "outcome"},
		{"the derived verdict", false, `DROP TABLE "halt"`, "halt"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			run := writeRunForLiveness(t, 10, 20*time.Second, now, tc.outcome)
			db, err := recordsql.Open(filepath.Join(run.Records(), "record.db"))
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec(tc.drop); err != nil {
				t.Fatal(err)
			}
			a := LivenessAudit(run, now.Add(41*time.Minute))
			if a.Verdict != "SKIP" {
				t.Errorf("a finished run whose record cannot be read audited %s — want SKIP:\n%s", a.Verdict, a.Detail)
			}
			if !strings.Contains(a.Detail, "could not be read") || !strings.Contains(a.Detail, tc.object) {
				t.Errorf("the SKIP does not carry the read error:\n%s", a.Detail)
			}
		})
	}
}

// ---- record archive ----

func TestArchiveRecordKeepsTheShardsAndRefusesAnEmptyRun(t *testing.T) {
	repo := t.TempDir()
	run := filepath.Join(repo, "research", "2026-08-22_x")
	recs := filepath.Join(run, "records")
	if err := os.MkdirAll(recs, 0o755); err != nil {
		t.Fatal(err)
	}

	// AN EMPTY RECORD IS REFUSED, because an archive preserving nothing is indistinguishable
	// from a preserved run once it is sitting in run-archive/.
	if _, err := ArchiveRecord(runtest.Open(t, run), repo); err == nil {
		t.Fatal("ArchiveRecord wrote an archive for a run with no shards")
	}

	if err := os.WriteFile(filepath.Join(recs, "events-red-lens-evidence-aaaaaaaa.jsonl"),
		[]byte(`{"seq":0,"ts":"2026-08-22T12:00:00.000000000Z","seatId":"red-lens-evidence","nonce":"aaaaaaaa","round":1,"role":"lens","type":"mint","key":"k","payload":{}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	// The run's TERMS. Read at READ time by the dispatch verb, the write path, the tier report and
	// cost — so an archive without them cannot operate on the record it keeps.
	if err := os.MkdirAll(filepath.Join(run, "inputs"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "inputs", "run-config.json"),
		[]byte(`{"kMax":6,"maxEpochs":12,"seats":{"frontier":{"harness":"claude","model":"sonnet"}}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	// The LAW mirror is read by seats during the run and by nothing after it, so it is hashed
	// rather than carried.
	if err := os.MkdirAll(filepath.Join(run, "inputs", "law"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(run, "inputs", "law", "precedents.md"),
		[]byte("# patterns\n\nbody\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, err := ArchiveRecord(runtest.Open(t, run), repo)
	if err != nil {
		t.Fatal(err)
	}
	// What capture leaves in inputs/, its digest included, is no file a person staged there.
	if _, err := os.Stat(filepath.Join(run, record.InputsDir, record.CorpusDigestName)); err != nil {
		t.Errorf("capture left no digest in the run's inputs/: %v", err)
	}
	if staged, err := record.StagedInputs(runtest.Open(t, run)); err != nil || len(staged) != 0 {
		t.Errorf("a captured run lists %v as staged (%v)", staged, err)
	}
	if filepath.Base(out) != "2026-08-22_x.tar.gz" {
		t.Errorf("archive named %q — it must be findable by the run slug", filepath.Base(out))
	}
	if filepath.Dir(out) != filepath.Join(repo, "run-archive") {
		t.Errorf("archive landed in %q — it must sit OUTSIDE research/, which is gitignored and so "+
			"does not survive the container", filepath.Dir(out))
	}

	// And it holds what the audits re-read.
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	digestBody := ""
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		names[h.Name] = true
		if h.Name == "inputs/corpus-sha256.json" {
			b, _ := io.ReadAll(tr)
			digestBody = string(b)
		}
	}
	for _, want := range []string{"records/events-red-lens-evidence-aaaaaaaa.jsonl",
		// WITHOUT THIS THE ARCHIVE IS BROKEN, NOT THIN. Measured on a real archived run against the
		// same run live: `ops tiers` printed configuredBulk/configuredJudgment from the live
		// directory and omitted both from the archive — a run whose terms were discarded reads
		// exactly like a run that never had any.
		"inputs/run-config.json", "inputs/corpus-sha256.json"} {
		if !names[want] {
			t.Errorf("archive is missing %q — it holds %v", want, names)
		}
	}
	// The cache is deliberately absent: 7.3 MB for a real run, re-fetchable, and every source's
	// sha256 is on the record so its integrity stays checkable without it.
	// The BULKY inputs stay out, on the stated line: run-config.json is read to OPERATE on the
	// record; the law mirror was read by seats during the run and is provenance.
	for n := range names {
		// THE PROSE CORPUS MUST NOT BE CARRIED. Read by seats during the run and by nobody after
		// it — the digest names its bytes instead.
		if strings.HasPrefix(n, "inputs/law/") {
			t.Errorf("archived the law mirror (%s) — it is hashed in %s, not carried", n, "corpus-sha256.json")
		}
		if strings.HasPrefix(n, "cache/") {
			t.Errorf("the fetched-source cache was archived (%s) — it is re-fetchable and dwarfs the record", n)
		}
	}

	// A DIGEST THAT NAMES NOTHING IS NOT A DIGEST. The file being present proves only that the
	// hook ran; an empty list would pass that and claim, in the same bytes, that no corpus was
	// staged. Assert the prose corpus is named AND that the hash is the real one.
	var digest []CorpusFile
	if err := json.Unmarshal([]byte(digestBody), &digest); err != nil {
		t.Fatalf("corpus digest does not parse: %v\n%s", err, digestBody)
	}
	want := sha256.Sum256([]byte("# patterns\n\nbody\n"))
	found := false
	for _, d := range digest {
		if d.Path == "inputs/law/precedents.md" {
			found = true
			if d.SHA256 != hex.EncodeToString(want[:]) {
				t.Errorf("digest sha256 = %s, want %s — the hash must name the bytes this run read", d.SHA256, hex.EncodeToString(want[:]))
			}
		}
	}
	if !found {
		t.Errorf("the digest does not name the law mirror: %v", digest)
	}
}

// CAPTURING ONE RUN MUST NOT CLOSE ANOTHER, and the guarantee is now STRUCTURAL.
//
// It used to be a path comparison standing between capture and the wrong marker: the file was a
// singleton naming the one open run, capture removed it by PATH without asking which run it
// named, and a guard was added after capturing an abandoned run A nearly lifted live run B's
// marker on 2026-08-22, eleven minutes into B's first round.
//
// Per-run rows remove the class rather than guard it (#529): the row this capture owns is the
// only one it can take. The guarantee is asserted here in its stronger form — BOTH runs listed,
// one captured, the other still live afterwards — because a class that can no longer occur is
// still a class that must be shown not to occur.
func TestCapturingOneRunLeavesTheOthersOpen(t *testing.T) {
	cwd := t.TempDir()
	marker := filepath.Join(cwd, ".claude", "run-live.json")
	// The other run is LIVE — its directory is there and holds no outcome mark — or capture would
	// rightly prune it (TestCapturePrunesRowsThatAreNotLive).
	if err := os.MkdirAll(filepath.Join(cwd, "research", "live-one"), 0o755); err != nil {
		t.Fatal(err)
	}
	write(t, marker, `{"runs":[{"runDir":"research/live-one"},{"runDir":"research/the-one-being-captured"}]}`)

	got := closeMarker(t, cwd, "research/the-one-being-captured")
	if !strings.Contains(got, "1 other run") {
		t.Errorf("capture did not say another run is still open: %q", got)
	}
	if _, err := os.Stat(marker); err != nil {
		t.Fatal("the marker file must survive while another run is live")
	}
	left := runlive.ReadRunLive(cwd)
	if len(left) != 1 || left[0].RunDir != "research/live-one" {
		t.Errorf("after capturing one run the marker holds %+v, want only research/live-one", left)
	}

	// A relative/absolute spelling of the SAME run still closes it — the marker stores whatever
	// it was given, so a string compare would refuse to close the run in progress.
	write(t, marker, `{"runs":[{"runDir":"research/same"}]}`)
	if got := closeMarker(t, cwd, filepath.Join(cwd, "research", "same")); !strings.Contains(got, "removed") {
		t.Errorf("the same run spelled absolutely was refused: %q", got)
	}

	// AND A FILE NAMING NOTHING IS NOT A CLEAN CLOSE. An unreadable marker looks exactly like
	// this from here, and reporting "nothing to remove" would let it pass for an absent one.
	write(t, marker, `{"runs":[]}`)
	if got := closeMarker(t, cwd, "research/x"); !strings.Contains(got, "names NO open run") {
		t.Errorf("a marker present but naming nothing was reported as an ordinary miss: %q", got)
	}
}

// CAPTURE PRUNES THE ROWS NO LONGER LIVE, AFTER CLOSING ITS OWN, AND NAMES THEM (#1255). A run whose
// outcome is recorded or whose directory is gone is residue; a live run beside them is untouched, and
// this run is reported closed, never pruned.
func TestCapturePrunesRowsThatAreNotLive(t *testing.T) {
	cwd := t.TempDir()
	for _, d := range []string{"live", "ended", "this"} {
		if err := os.MkdirAll(filepath.Join(cwd, "research", d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"ended", "this"} {
		if err := runlive.WriteOutcomeMark(filepath.Join(cwd, "research", d), "a-bench"); err != nil {
			t.Fatal(err)
		}
	}
	marker := filepath.Join(cwd, ".claude", "run-live.json")
	write(t, marker, `{"runs":[{"runDir":"research/live"},{"runDir":"research/ended"},{"runDir":"research/gone"},{"runDir":"research/this"}]}`)

	got := closeMarker(t, cwd, "research/this")
	for _, want := range []string{
		"this run's entry removed", "1 other run still open",
		"research/ended (its outcome is recorded)", "research/gone (its run directory is gone)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("capture must say %q: %q", want, got)
		}
	}
	if strings.Contains(got, "research/this (") {
		t.Errorf("this run was reported pruned rather than closed: %q", got)
	}
	if left := runlive.ReadRunLive(cwd); len(left) != 1 || left[0].RunDir != "research/live" {
		t.Errorf("the marker holds %+v, want the live run alone", left)
	}
}

// AN UNREADABLE SCORECARD IS LEFT ALONE, NOT REPLACED WITH A FRESH HEADER.
//
// The read error used to fall through to scorecard.CardHeader and the write below then
// replaced the file with it, so one unreadable moment discarded every earlier run's rows.
// The series IS the cross-run memory — TestWriteScorecardsAppends above asserts it is
// "appended, never overwritten" — and this is the path that overwrote it while reporting
// success. Absence is the only reason to start from a header.
func TestAnUnreadableScorecardIsNotOverwritten(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("chmod 0000 does not deny reads the same way on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root reads through 0000, so the failure cannot be staged")
	}
	memory := t.TempDir()
	runA := filepath.Join(t.TempDir(), "2026-07-01_first-run")
	if err := os.MkdirAll(runA, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := WriteScorecards(runtest.Open(t, runA), nil, memory, nil); !r.Written {
		t.Fatalf("seeding the history failed: %+v", r)
	}
	card := filepath.Join(memory, "red-scorecard.md")
	before, err := os.ReadFile(card)
	if err != nil {
		t.Fatal(err)
	}

	// Make exactly one card unreadable, then run a later capture over it.
	if err := os.Chmod(card, 0o000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(card, 0o644) })
	runB := filepath.Join(t.TempDir(), "2026-07-18_second-run")
	if err := os.MkdirAll(runB, 0o755); err != nil {
		t.Fatal(err)
	}
	got := WriteScorecards(runtest.Open(t, runB), nil, memory, nil)

	if got.Written {
		t.Error("a card that could not be written must not report Written — that is the whole defect")
	}
	for _, want := range []string{"red", "cannot read", "left untouched"} {
		if !strings.Contains(got.Reason, want) {
			t.Errorf("the reason must carry %q so the operator knows which card and why: %q", want, got.Reason)
		}
	}
	// The other cards still got their rows: a partial failure is partial, not total.
	if got.Cards < 1 {
		t.Errorf("the readable cards must still be written: %+v", got)
	}

	if err := os.Chmod(card, 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(card)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Errorf("the unreadable card was rewritten; its history is gone.\nbefore:\n%s\nafter:\n%s", before, after)
	}
	if !strings.Contains(string(after), "2026-07-01_first-run") {
		t.Error("the earlier run's series must survive an unreadable moment")
	}
}

// A WRITE THAT FAILED MUST NOT REPORT Written: true.
//
// The error was discarded and the result asserted the write had landed, so a read-only
// memory dir or a full disk produced a capture that said the scorecard memory had been updated
// while nothing moved — and the next run reads the stale file as the whole history.
func TestAFailedScorecardWriteIsReported(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("a read-only file does not block writes the same way on Windows")
	}
	if os.Geteuid() == 0 {
		t.Skip("root writes through read-only permissions")
	}
	memory := t.TempDir()
	runA := filepath.Join(t.TempDir(), "2026-07-01_first-run")
	if err := os.MkdirAll(runA, 0o755); err != nil {
		t.Fatal(err)
	}
	if r := WriteScorecards(runtest.Open(t, runA), nil, memory, nil); !r.Written {
		t.Fatalf("seeding failed: %+v", r)
	}
	card := filepath.Join(memory, "red-scorecard.md")
	// Readable, but not writable: the read succeeds and the write is refused.
	if err := os.Chmod(card, 0o444); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(card, 0o644) })

	runB := filepath.Join(t.TempDir(), "2026-07-18_second-run")
	if err := os.MkdirAll(runB, 0o755); err != nil {
		t.Fatal(err)
	}
	got := WriteScorecards(runtest.Open(t, runB), nil, memory, nil)
	if got.Written {
		t.Error("a refused write must not report Written")
	}
	for _, want := range []string{"red", "cannot write"} {
		if !strings.Contains(got.Reason, want) {
			t.Errorf("the reason must name the card and the failure: %q (missing %q)", got.Reason, want)
		}
	}
}

// A card that has never existed is the ordinary first-run path and must still be created
// from the header — the fix above must not turn "absent" into a failure.
func TestAnAbsentScorecardIsStillCreated(t *testing.T) {
	memory := t.TempDir()
	runA := filepath.Join(t.TempDir(), "2026-07-01_first-run")
	if err := os.MkdirAll(runA, 0o755); err != nil {
		t.Fatal(err)
	}
	got := WriteScorecards(runtest.Open(t, runA), nil, memory, nil)
	if !got.Written || got.Cards < 1 || got.Reason != "" {
		t.Fatalf("a fresh memory dir must write every card cleanly: %+v", got)
	}
	b, err := os.ReadFile(filepath.Join(memory, "red-scorecard.md"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(b), "# red scorecard") {
		t.Errorf("a card born this run gets its header: %q", b)
	}
}

// THE RECORD'S ANSWER, AND WHY THE TRANSCRIPT PASS COULD NOT GIVE IT.
//
// The 2026-08-23 incident graded WARN here and capture exited 0: opus is CHEAPER than the
// configured fable, and cheaper had been filed as "verification may be discounted". Now `register`
// records what actually answered each seat, so the audit reads a declared substitution instead of
// deducing a tier from a price — and a substitution fails in either direction.
func TestModelTierAuditFailsOnASubstitutionTheRecordDeclares(t *testing.T) {
	run := t.TempDir()
	write(t, filepath.Join(run, "inputs", "run-config.json"),
		`{"seats":{"blue-lane":{"harness":"claude","model":"claude-fable-5"},"red-chair":{"harness":"claude","model":"claude-sonnet-5"}}}`)
	recordtest.Seed(t, run,
		castWithOneLane(t),
		recordtest.At(t, "blue-lane-1", "blue-lane-1:register:#1", &recordpb.Register{
			ToolVersion: proto.String("test"),
			AgentId:     proto.String(recordtest.ServedBy(t, "aaaa1111", "claude-opus-4-8", "claude-fable-5")),
		}),
		recordtest.At(t, "red-chair", "red-chair:register:#1", &recordpb.Register{
			ToolVersion: proto.String("test"),
			AgentId:     proto.String(recordtest.ServedBy(t, "bbbb2222", "claude-sonnet-5", "")),
		}),
		recordtest.Event(t, record.HarnessSeat, recordtest.StopOf(t, "aaaa1111")),
		recordtest.Event(t, record.HarnessSeat, recordtest.StopOf(t, "bbbb2222")),
	)
	got := ModelTierAudit(runtest.Open(t, run), nil)
	if got.Verdict != "FAIL" {
		t.Fatalf("a declared substitution must FAIL (capture exits 2 on FAIL, and this one exited 0 for real): got %s — %s", got.Verdict, got.Detail)
	}
	for _, want := range []string{"blue-lane-1", "claude-fable-5", "claude-opus-4-8", "declared", "served measured on 2 of 2"} {
		if !strings.Contains(got.Detail, want) {
			t.Errorf("detail must carry %q; got:\n%s", want, got.Detail)
		}
	}
	// The judgment seat was served as configured and must not be swept up with it.
	if strings.Contains(got.Detail, "red-chair") {
		t.Errorf("a seat answered by its configured tier is not a finding; got:\n%s", got.Detail)
	}
}

// A RUN WHERE NOTHING LOOKED MUST NOT READ AS A RUN THAT MATCHED. This is the plausible zero the
// whole thread is about, one level up: the audit's own summary line.
func TestModelTierAuditSaysWhenTheServedModelWasNeverMeasured(t *testing.T) {
	run := t.TempDir()
	write(t, filepath.Join(run, "inputs", "run-config.json"),
		`{"seats":{"blue-lane":{"harness":"claude","model":"claude-fable-5"},"red-chair":{"harness":"claude","model":"claude-sonnet-5"}}}`)
	recordtest.Seed(t, run,
		castWithOneLane(t),
		recordtest.At(t, "blue-lane-1", "blue-lane-1:register:#1",
			&recordpb.Register{ToolVersion: proto.String("test")}),
	)
	got := ModelTierAudit(runtest.Open(t, run), nil)
	if !strings.Contains(got.Detail, "NOT MEASURED") {
		t.Errorf("an unmeasured run must say so, not claim its seats matched; got:\n%s", got.Detail)
	}
	if got.Verdict == "FAIL" {
		t.Errorf("not measured is not a failure either; got %s", got.Verdict)
	}
}

// AN ARCHIVE IS ONE FILE THAT HOLDS THE WHOLE RUN, not a database beside a log that happens to
// contain a third of it.
//
// The record runs journal_mode=WAL and nothing checkpoints it during a run, so a finished run is a
// database plus a large write-ahead log. Shipping both means a later reader that opens only the
// database — copying record.db out of the tarball, or opening it immutable — gets a shorter,
// self-consistent, wrong run. Measured on the 2026-09-20 run: 186 events against 301, and no
// outcome row where the run was `verified`.
//
// This asserts the two properties that make the archive safe to read: the log is empty, and the
// shared-memory file (process scratch, meaningless once the run is over) is not shipped at all.
func TestAnArchivedRecordIsSealedAndShipsNoSharedMemoryFile(t *testing.T) {
	repo := t.TempDir()
	run := filepath.Join(repo, "research", "2026-09-20_sealed")
	recs := filepath.Join(run, "records")
	if err := os.MkdirAll(recs, 0o755); err != nil {
		t.Fatal(err)
	}

	// A real database with enough rows that the log is certainly carrying some of them.
	db, err := recordsql.Open(filepath.Join(recs, "record.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = recordsql.CloseUnder(run) })
	if _, err := db.Exec(`CREATE TABLE ev (id INTEGER PRIMARY KEY, body TEXT)`); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 400; i++ {
		if _, err := db.Exec(`INSERT INTO ev (body) VALUES (?)`, "padding so the log grows past one page"); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := recordsql.SealedSize(filepath.Join(recs, "record.db")); err != nil || n == 0 {
		t.Fatalf("the log is empty before archiving (%d, %v), so this test cannot tell sealing from a no-op", n, err)
	}
	// A shard, because ArchiveRecord refuses a run with no events.
	if err := os.WriteFile(filepath.Join(recs, "events-red-lens-evidence-aaaaaaaa.jsonl"),
		[]byte(`{"seq":0,"ts":"2026-09-20T12:00:00.000000000Z","seatId":"red-lens-evidence","nonce":"aaaaaaaa","round":1,"role":"lens","type":"mint","key":"k","payload":{}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if _, err := ArchiveRecord(runtest.Open(t, run), repo); err != nil {
		t.Fatal(err)
	}

	if n, err := recordsql.SealedSize(filepath.Join(recs, "record.db")); err != nil {
		t.Fatal(err)
	} else if n != 0 {
		t.Errorf("after archiving, %d bytes remain in the write-ahead log", n)
	}

	names := tarNames(t, filepath.Join(repo, "run-archive", "2026-09-20_sealed.tar.gz"))
	for _, n := range names {
		if strings.HasSuffix(n, "-shm") {
			t.Errorf("the archive ships %s — shared memory is process scratch and means nothing once the run is over", n)
		}
		if strings.HasSuffix(n, "-wal") {
			// A zero-length log is harmless, a populated one is the defect.
			t.Logf("archive carries %s (must be empty)", n)
		}
	}
}

// tarNames lists the entries of a gzipped archive, for the assertions that are about WHICH files
// were shipped rather than their contents.
func tarNames(t *testing.T, path string) []string {
	t.Helper()
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err != nil {
			break
		}
		out = append(out, h.Name)
	}
	return out
}

// castWithOneLane is the cast setup writes for a one-lane run.
//
// A LANE IS TIER-BOUND BECAUSE THE CAST SAYS IT IS ONE. Its id carries no such fact — every other
// seat's tier comes from the static roster, and a lane's cannot, because how many a run seats is a
// run parameter. A fixture without this has a seat the tier audit correctly reports as not
// tier-bound, which is the honest answer to a record that never said what the seat was.
func castWithOneLane(t *testing.T) *recordpb.Event {
	t.Helper()
	seats, laneSeats := record.CastFor(1)
	return recordtest.At(t, record.HarnessSeat, "harness:cast:1",
		&recordpb.Cast{SeatIds: seats, LaneSeatIds: laneSeats})
}

// closeMarker is closeRunLiveMarker where the close is expected to succeed.
func closeMarker(t *testing.T, cwd, runDir string) string {
	t.Helper()
	line, err := closeRunLiveMarker(cwd, runDir)
	if err != nil {
		t.Fatalf("closing the marker: %v (line %q)", err, line)
	}
	return line
}

// A MARKER CAPTURE COULD NOT CLOSE IS A FAILED CAPTURE (#1552). The removal's error used to be
// dropped, and the line read as a clean close while the run stayed live for every hook.
func TestCaptureReportsAMarkerItCouldNotClose(t *testing.T) {
	cwd := t.TempDir()
	// A non-empty directory at the marker's path: no platform removes or replaces it.
	if err := os.MkdirAll(filepath.Join(cwd, ".claude", "run-live.json", "occupant"), 0o755); err != nil {
		t.Fatal(err)
	}
	line, err := closeRunLiveMarker(cwd, "research/x")
	if err == nil {
		t.Fatalf("a removal that failed returned no error: %q", line)
	}
	if !strings.Contains(line, "could NOT be removed") || !strings.Contains(line, "still counts as live") {
		t.Errorf("the line must say the run is still live: %q", line)
	}
}

// THE SCREEN READS EVERY EVIDENCE ANCHOR THROUGH ITS KIND'S ROW. A live computation a standing
// judgement calls unsound points a reader at evidence the audit rejected exactly as a refuted
// citation does: the screen FAILs naming it, PASSes once it is retired, and a record with
// computations and no citations is screened, not skipped.
func TestAssemblyScreenFailsOnALiveUnsoundComputation(t *testing.T) {
	const k = "K-00000001"
	dir := t.TempDir()
	recordtest.Seed(t, dir,
		recordtest.Event(t, "blue-r1", &recordpb.Computation{ComputationId: proto.String(k), Argv: []string{"node", "a.js"},
			Basis: recordpb.Basis_BASIS_REPRODUCIBLE.Enum(), BundleSha: proto.String("ab"), Exit: proto.Int32(0)}),
		recordtest.Event(t, "red-lens-computation", &recordpb.Reproduce{ComputationId: proto.String(k), BundleSha: proto.String("ab"),
			Soundness: recordpb.Soundness_SOUNDNESS_UNSOUND.Enum(), Note: proto.String("it prints the answer"), Ran: proto.Bool(false)}),
	)
	write(t, filepath.Join(dir, "report.md"), "A computed claim.[^K1]\n\n[^K1]: evidence.md#"+k+"\n")
	got := AssemblyScreen(runtest.Open(t, dir))
	if got.Verdict != "FAIL" || !strings.Contains(got.Detail, "computation "+k) {
		t.Fatalf("a live computation judged unsound: want FAIL naming computation %s, got %s (%s)", k, got.Verdict, got.Detail)
	}
	recordtest.Seed(t, dir, recordtest.Event(t, "blue-respond", &recordpb.Retire{Claim: proto.String("A computed claim."),
		Reason: proto.String("the program prints its answer"), Anchors: []string{k}}))
	if got := AssemblyScreen(runtest.Open(t, dir)); got.Verdict != "PASS" || !strings.Contains(got.Detail, "0 citation(s) and 1 computation(s)") ||
		!strings.Contains(got.Detail, "0 citation(s) ever found against by red and 1 computation(s) ever judged unsound") {
		t.Errorf("the unsound computation retired: want a PASS that says it screened one computation, got %s (%s)", got.Verdict, got.Detail)
	}
}
