package cli

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// blue edit is the write path for the report's text once the parts are recorded. These drive the
// real command tree: an exact span replace that PRESERVES red's invisible markers, rejects
// a marker-spanning edit, records a report op, and reconciles idempotently after a crash.

func writeReport(t *testing.T, runDir, body string) {
	t.Helper()
	ingestReport(t, runDir, body)
}

// ingestReport puts body on the record as the report: blue-synthesize registers, as the seat that
// works on the report from here, and body is recorded as one part under the harness. A fixture
// stands for a run whose lanes recorded their parts and whose synthesizer framed them; the ingest
// verb's own rules, a lane's, are ingestpart_test.go's. Every later verb reads and mutates the report
// THROUGH THE RECORD — read it with readReport, which renders the projection.
func ingestReport(t *testing.T, runDir, body string) {
	t.Helper()
	if _, err := run(t, "register", "--run", runDir, "--seat-id", "blue-synthesize"); err != nil {
		t.Fatalf("register blue-synthesize: %v", err)
	}
	if _, err := record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: record.HarnessSeat},
		&recordpb.ReportPart{Text: proto.String(body)}); err != nil {
		t.Fatalf("record the report's part: %v", err)
	}
}

func readReport(t *testing.T, runDir string) string {
	t.Helper()
	md, err := record.RenderRun(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	return md
}

func countType(t *testing.T, runDir string, typ recordpb.EventType) int {
	t.Helper()
	m, err := record.MergedEvents(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range m.Events {
		if e.GetType() == typ {
			n++
		}
	}
	return n
}

const blueSeat = "blue-respond"

func registerBlue(t *testing.T, runDir string) {
	t.Helper()
	if _, err := run(t, "register", "--run", runDir, "--seat-id", blueSeat); err != nil {
		t.Fatal(err)
	}
}

func TestBlueEditReplacesSpanPreservingMarker(t *testing.T) {
	runDir := newRun(t)
	// A trailing gap marker after "time"; a footnote after "grows".
	writeReport(t, runDir, "# Findings\n\nThe cost is high and rising over time<!--gap:G-00abc123-->. Volume grows[^v] steadily.\n")
	registerBlue(t, runDir)

	// THE QUOTE CARRIES THE MARKER, because the span ends exactly where the marker begins —
	// "rising over time" IS the text G-00abc123 is attached to. Quoting it without the token was
	// accepted before and left the anchor beside prose it was never placed against; now the seat
	// quotes what `show report` prints and copies the token into --new like any other character.
	out, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--quote", "rising over time<!--gap:G-00abc123-->",
		"--new", "climbing sharply<!--gap:G-00abc123-->", "--reason", "sharper phrasing")
	if err != nil {
		t.Fatalf("blue edit: %v (out %q)", err, out)
	}
	rep := readReport(t, runDir)
	if !strings.Contains(rep, "climbing sharply") || strings.Contains(rep, "rising over time") {
		t.Errorf("span not replaced: %q", rep)
	}
	if !strings.Contains(rep, "<!--gap:G-00abc123-->") {
		t.Errorf("gap marker was dropped: %q", rep)
	}
	// THE MARKERS ARE IN THE RECORDED OP, on both sides. The diff stack is the record of what
	// text moved, and the anchor is part of the text — an op showing a replacement that silently
	// omits the token would describe an edit nobody made. Carrying it in `old` and `new` is also
	// what lets the stack be replayed or reviewed without the document to hand.
	ev := lastBody(t, runDir, &recordpb.BlueEdit{})
	if ev.GetOld() != "rising over time<!--gap:G-00abc123-->" || ev.GetNew() != "climbing sharply<!--gap:G-00abc123-->" {
		t.Errorf("blue_edit op payload wrong: old=%q new=%q", ev.GetOld(), ev.GetNew())
	}
	// AND THE EDIT REOPENED THE ANCHOR, because it rewrote the words the gap is anchored to.
	if got := ev.GetReopened(); len(got) != 1 || got[0] != "G-00abc123" {
		t.Errorf("reopened = %v, want [G-00abc123] — the marker survived onto different words, which is exactly the case that needs re-reading", got)
	}
	if ev.GetText() != "sharper phrasing" {
		t.Errorf("reason not recorded: %q", ev.GetText())
	}
}

func TestBlueEditRejectsMarkerSpanningEdit(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nThe value is context<!--gap:G-00000001-->: important here.\n")
	registerBlue(t, runDir)

	out, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--quote", "context: important", "--new", "context: vital", "--reason", "x")
	if err == nil {
		t.Fatalf("expected a reject; out %q", out)
	}
	// An edit whose span holds an anchor is refused only when --new DROPS it. The message must
	// name the marker and tell blue how to succeed — carry the token across — rather than the old
	// "edit around it", which deadlocked against the uniqueness guard whenever the disambiguating
	// context was the anchored text itself.
	if !strings.Contains(err.Error(), "G-00000001") || !strings.Contains(err.Error(), "<!--gap:G-00000001-->") {
		t.Errorf("reject message should name the marker and quote the token to reproduce: %v", err)
	}
	if strings.Contains(readReport(t, runDir), "vital") {
		t.Error("report was mutated on a rejected marker-spanning edit")
	}
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT); n != 0 {
		t.Errorf("a rejected edit recorded %d stack ops, want 0", n)
	}
}

func TestBlueEditRejectsAbsentOld(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nThe scheduler is preemptive.\n")
	registerBlue(t, runDir)

	_, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--quote", "the scheduler is cooperative", "--new", "x", "--reason", "y")
	if err == nil {
		t.Fatal("a mis-quote must be rejected")
	}
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT); n != 0 {
		t.Errorf("a mis-quote recorded %d stack ops, want 0 (no phantom event)", n)
	}
}

func TestBlueEditIdempotentRetry(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nThe cost is rising fast.\n")
	registerBlue(t, runDir)
	args := []string{"edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--quote", "rising fast.", "--new", "climbing fast.", "--reason", "r"}
	if _, err := run(t, args...); err != nil {
		t.Fatal(err)
	}
	// Same --key again: old is now gone, new present. Reconcile → no-op, no second op.
	out, err := run(t, args...)
	if err != nil {
		t.Fatalf("idempotent retry errored: %v (%q)", err, out)
	}
	if !strings.Contains(out, repeatedWords) {
		t.Errorf("the retry does not say it wrote nothing: %q", out)
	}
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT); n != 1 {
		t.Errorf("retry recorded %d ops, want exactly 1", n)
	}
	if strings.Count(readReport(t, runDir), "climbing fast") != 1 {
		t.Error("retry double-applied the edit")
	}
}

// Crash after the event append, before the write lands (event-first ordering): the op is
// on the stack but the report still holds `old`. A retry under the same key reconciles
// FORWARD — applies the write — and appends no second op. No wedge.
func TestBlueEditReconcilesEventWithoutWrite(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nThe cost is rising fast.\n")
	registerBlue(t, runDir)
	// Simulate the crash window: the intent event exists, the write never happened.
	intent := &recordpb.BlueEdit{
		EditKey: proto.String("E1"),
		Old:     proto.String("rising fast."),
		New:     proto.String("climbing fast."),
		Text:    proto.String("r"),
	}
	if _, err := record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: blueSeat}, intent); err != nil {
		t.Fatal(err)
	}
	// Retry with the same key → reconcile forward.
	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--quote", "rising fast.", "--new", "climbing fast.", "--reason", "r"); err != nil {
		t.Fatalf("reconcile retry errored: %v", err)
	}
	if !strings.Contains(readReport(t, runDir), "climbing fast") {
		t.Error("reconcile did not apply the pending write")
	}
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT); n != 1 {
		t.Errorf("reconcile appended a second op (%d), want 1", n)
	}
}

// ---- --answers: provenance as a join key (#267) ----

// The happy path: --answers lands on the event as the join key every #267 measurement reads.
func TestBlueEditRecordsTheGapItAnswers(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\n## Findings\n\nFive independent verification approaches agree.\n")
	gap := mintGap(t, runDir, "G1", "policy_without_mechanism")
	registerBlue(t, runDir)

	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--quote", "Five independent verification", "--new", "Five verification",
		"--answers", gap, "--reason", "drop the independence claim"); err != nil {
		t.Fatalf("blue edit --answers: %v", err)
	}
	if got := lastBody(t, runDir, &recordpb.BlueEdit{}).GetAnswers(); got != gap {
		t.Errorf("answers = %q, want %q — without it required_fix and the actual change cannot be joined", got, gap)
	}
}

// A gap no mint created is refused HERE, while the seat is still there to fix it. An
// unchecked reference is accepted at write time and DROPPED at replay (refs.go).
func TestBlueEditRefusesAnUnknownGap(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nSome text to change here.\n")
	mintGap(t, runDir, "G1", "policy_without_mechanism")
	registerBlue(t, runDir)

	_, err := runAt(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--quote", "text to change", "--new", "prose to revise",
		"--answers", "G99", "--reason", "why")
	if err == nil {
		t.Fatal("an edit answering a gap no mint created was accepted")
	}
	if !strings.Contains(err.Error(), handleText(t, runDir, "G99")) {
		t.Errorf("the refusal must name the dangling id: %v", err)
	}
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT); n != 0 {
		t.Errorf("a refused edit still recorded %d op(s) — validation must precede the append", n)
	}
	if strings.Contains(readReport(t, runDir), "prose to revise") {
		t.Error("a refused edit still wrote to report.md")
	}
}

// THE CONVENTION IS REFUSED, NOT DEPRECATED. 19 of 26 smoke edits opened --reason with the
// gap id and 7 did not; a 73% link looks like a key and is not one.
func TestBlueEditRefusesAGapIDHidingInTheReason(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\n## Findings\n\nSome text to change here.\n")
	gap := mintGap(t, runDir, "G1", "policy_without_mechanism")
	registerBlue(t, runDir)

	_, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--quote", "text to change", "--new", "prose to revise",
		"--reason", gap+": acknowledge the shared definition")
	if err == nil {
		t.Fatal("the free-text convention was accepted while --answers was empty")
	}
	if !strings.Contains(err.Error(), "--answers") || !strings.Contains(err.Error(), gap) {
		t.Errorf("the refusal must name both the gap and the flag that fixes it: %v", err)
	}
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT); n != 0 {
		t.Errorf("a refused edit recorded %d op(s)", n)
	}
}

// The guard matches the BOARD, not a pattern: prose that merely looks id-shaped, or names
// a gap this run never minted, is blue's business and passes.
func TestBlueEditAllowsProseThatNamesNoRealGap(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nSome text to change here.\n")
	mintGap(t, runDir, "G1", "policy_without_mechanism")
	registerBlue(t, runDir)

	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--quote", "text to change", "--new", "prose to revise",
		"--reason", "tightened per G99 and section 3-2 of the style note"); err != nil {
		t.Fatalf("prose naming no real gap was refused: %v", err)
	}
	if countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT) != 1 {
		t.Error("the edit did not land")
	}
}

// An edit that answers no gap — blue's own authorial work, or the punctuation repair that
// was 6 of the smoke's 26 edits — stays legal with --answers absent.
func TestBlueEditWithoutAnswersIsStillLegal(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nSome text to change here.\n")
	mintGap(t, runDir, "G1", "policy_without_mechanism")
	registerBlue(t, runDir)

	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--quote", "text to change", "--new", "prose to revise",
		"--reason", "clearer phrasing, self-directed"); err != nil {
		t.Fatalf("a self-directed edit was refused: %v", err)
	}
	if got := lastBody(t, runDir, &recordpb.BlueEdit{}).GetAnswers(); got != "" {
		t.Errorf("answers = %q, want empty", got)
	}
}

// The help IS the seat's contract (contract_test.go's premise). A flag whose description
// drifts out of the help teaches nothing, and the seat's only teacher is what it can read.
func TestBlueEditHelpTeachesTheProvenanceFlag(t *testing.T) {
	h := help(t, "edit", "--help", "--seat-id", "blue-respond")
	if !strings.Contains(h, "--answers ") {
		t.Fatalf("blue edit --help never names --answers, so the join key is undiscoverable:\n%s", h)
	}
	for _, want := range []string{"gap id", "provenance"} {
		if !strings.Contains(h, want) {
			t.Errorf("blue edit --help does not say %q — a seat cannot tell what --answers takes:\n%s", want, h)
		}
	}
}

// ---- concrete proposals: fix_basis is DERIVED, never claimed (#267 stage 3) ----

// Prose alone stays legal and is honestly labelled `proposed`. This is the substantive
// channel — "research X", "enumerate the residual risks" — and it must not be second-class.
func TestMintWithoutAConcreteProposalIsBasisProposed(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n")
	mintGap(t, runDir, "G1", "spec_underspecification")

	ev := lastBody(t, runDir, &recordpb.Mint{})
	if got := ev.GetFixBasis(); got != "proposed" {
		t.Errorf("fix_basis = %q, want %q — a prose fix red did not check against the document is proposed", got, "proposed")
	}
}

// A validated pair EARNS `verified`. The basis is computed from the check passing, so red
// cannot assert it: there is no flag to type.
func TestConcreteProposalEarnsBasisVerified(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n")
	registerLensOnce(t, runDir)
	if _, err := runAt(t, "mint", "--run", runDir, "--seat-id", lensSeat,
		"--key", "G1", "--class", "spec_underspecification",
		"--quote", "Five independent verification approaches agree.", "--problem", "the defect",
		"--fix", "drop the independence claim", "--check-kind", "document", "--check", "the section no longer claims independence",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--complexity", "low",
		"--new", "Five verification approaches agree."); err != nil {
		t.Fatalf("a legal concrete proposal was refused: %v", err)
	}
	ev := lastBody(t, runDir, &recordpb.Mint{})
	if got := ev.GetFixBasis(); got != "verified" {
		t.Errorf("fix_basis = %q, want %q — a replacement validated against the live report is verified", got, "verified")
	}
	if ev.GetLocation() == "" || ev.GetFixNew() == "" {
		t.Error("the proposal itself was not recorded, so blue cannot apply what red proposed")
	}
}

// There is NO --fix-basis flag. A seat asked to self-report verified|proposed reports the
// flattering one; the whole axis depends on the basis being unclaimable.
func TestThereIsNoWayToClaimAVerifiedBasis(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nSome text.\n")
	registerLensOnce(t, runDir)
	_, err := runAt(t, "mint", "--about-kind", "section", "--about", "Findings", "--run", runDir, "--seat-id", lensSeat,
		"--key", "G1", "--class", "risk_coverage_omission", "--check-kind", "document", "--check", "c", "--problem", "p",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--fix-basis", "verified")
	if err == nil {
		t.Fatal("--fix-basis was accepted — the basis must be derived, never asserted")
	}
	if !strings.Contains(err.Error(), "fix-basis") {
		t.Errorf("the refusal should name the unknown flag: %v", err)
	}
}

// THE HALF-PROPOSAL CLASS IS GONE, not untested. --fix-old and --location were the same span
// checked by two matchers, so a proposal is now --quote (the span, required anyway) plus --new
// (the replacement) — there is no half of it left to refuse. What the axis still rests on is
// below: a --quote naming text that is not in the report is refused, which is what forces red to
// have read the document before prescribing against it.

// A proposal red could not have written without reading the document is the point of the
// axis; one quoting text that is not there proves the opposite, and is refused.
func TestAProposalAgainstTextThatIsNotThereIsRefused(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n")
	registerLensOnce(t, runDir)
	_, err := runAt(t, "mint", "--run", runDir, "--seat-id", lensSeat,
		"--key", "G1", "--class", "risk_coverage_omission", "--check-kind", "document", "--check", "c", "--problem", "p",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium",
		"--quote", "a sentence the report never contained", "--new", "anything")
	if err == nil {
		t.Fatal("a proposal against absent text was accepted, so nothing forced red to read the report")
	}
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_MINT); n != 0 {
		t.Errorf("a refused mint still recorded %d event(s)", n)
	}
}

// ---- estoppel: red is bound by the fix it prescribed (#267 stage 4) ----

const prescribedText = "Five verification approaches agree, all sharing one definition of primality."

// mintWithProposal mints a gap carrying a concrete proposal, from the fixture lens, and returns its id.
func mintWithProposal(t *testing.T, runDir, key, fixOld, fixNew string) string {
	t.Helper()
	registerChairOnce(t, runDir)
	registerLensOnce(t, runDir)
	out, err := runMint(t, "--run", runDir, "--seat-id", lensSeat,
		"--key", key, "--class", "spec_underspecification", "--problem", "the defect",
		"--fix", "drop the independence claim", "--check-kind", "document", "--check", "the section no longer claims it",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium",
		"--quote", fixOld, "--new", fixNew)
	if err != nil {
		t.Fatalf("mint with proposal: %v", err)
	}
	return gapID(out)
}

// seedProposalApplied mints a proposal and has blue apply it VERBATIM — typing the pair the board
// serves, the gap's anchor as `show report` prints it — which is the only state that estops red.
func seedProposalApplied(t *testing.T, runDir string) string {
	t.Helper()
	// TWO sentences: the second is UNRELATED text the estoppel case points at.
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n\nSieve costs grow with the bound.\n")
	// A first gap so the class exists, then the one that carries the proposal.
	mintGap(t, runDir, "G0", "spec_underspecification")
	gap := mintWithProposal(t, runDir, "G1", "Five independent verification approaches agree", prescribedText)
	registerBlue(t, runDir)
	old, new := boardPair(t, runDir, gap)
	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--answers", gap,
		"--quote", old, "--new", new,
		"--reason", "applying red's proposed text verbatim"); err != nil {
		t.Fatalf("blue applying red's proposal: %v", err)
	}
	return gap
}

// boardPair is the fix_old/fix_new the board serves for gap — the pair `--accept` sends.
func boardPair(t *testing.T, runDir, gap string) (string, string) {
	t.Helper()
	out, err := run(t, "show", "board", "--run", runDir, "--seat-id", blueSeat)
	if err != nil {
		t.Fatalf("show board: %v", err)
	}
	var b record.BoardJSON
	if err := json.Unmarshal([]byte(out), &b); err != nil {
		t.Fatal(err)
	}
	for _, g := range append(b.Open, b.Closed...) {
		if g.ID == gap {
			return g.FixOld, g.FixNew
		}
	}
	t.Fatalf("gap %s is not on the board:\n%s", gap, out)
	return "", ""
}

// Applying red's exact text is recorded by the TOOL comparing bytes — never claimed.
func TestApplyingRedsProposalVerbatimIsRecorded(t *testing.T) {
	runDir := newRun(t)
	seedProposalApplied(t, runDir)
	if !lastBody(t, runDir, &recordpb.BlueEdit{}).GetAppliedVerbatim() {
		t.Error("an edit identical to red's proposal was not recorded as verbatim, so nothing estops red")
	}
}

// A counter-edit does NOT set the flag: blue's right to disagree stays real, and the text it
// authored stays auditable.
func TestACounterEditIsNotRecordedAsVerbatim(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n")
	mintGap(t, runDir, "G0", "spec_underspecification")
	gap := mintWithProposal(t, runDir, "G1", "Five independent verification approaches agree", prescribedText)
	registerBlue(t, runDir)
	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E1", "--answers", gap,
		"--quote", "Five independent verification approaches agree<!--gap:"+gap+"-->", "--new", "Five approaches agree, on one shared definition<!--gap:"+gap+"-->",
		"--reason", "red's wording overstates it; mine is tighter"); err != nil {
		t.Fatalf("counter-edit: %v", err)
	}
	if lastBody(t, runDir, &recordpb.BlueEdit{}).GetAppliedVerbatim() {
		t.Error("a counter-edit was recorded as verbatim application — blue's own text would then estop red")
	}
}

// THE GUARD. A fresh gap located in text red prescribed and blue applied verbatim is
// refused, and the refusal is LOGGED, AS AN ESTOPPEL, so the pathology is countable rather than
// silently prevented.
func TestEstoppelRefusesAFreshGapAgainstRedsOwnPrescription(t *testing.T) {
	runDir := newRun(t)
	prior := seedProposalApplied(t, runDir)

	before := countType(t, runDir, recordpb.EventType_EVENT_TYPE_MINT)
	_, err := runAt(t, "mint", "--run", runDir, "--seat-id", lensSeat,
		"--key", "G2", "--class", "spec_underspecification", "--quote", prescribedText,
		"--problem", "this sentence overclaims", "--check-kind", "document", "--check", "c",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium")
	if err == nil {
		t.Fatal("red opened a fresh gap against text it prescribed itself")
	}
	for _, want := range []string{"estoppel", prior, "`amend --id " + prior + "`", "your fix for " + prior} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal must name %q so red knows where to argue it: %v", want, err)
		}
	}
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_MINT); n != before {
		t.Errorf("a refused mint still landed on the board (%d -> %d)", before, n)
	}
	// A guard that silently blocks is invisible.
	if countType(t, runDir, recordpb.EventType_EVENT_TYPE_LOG) == 0 {
		t.Error("the estoppel rejection wrote no log entry — the block is unmeasurable, which is how a dead guard survives")
	}
}

// ESTOPPEL BINDS ONLY THE PRESCRIBING LENS (#1695 X11, T-B42): another lens's mint quoting the applied
// text is no relitigation of its own words, and lands as any gap on blue's text does — asked in a class
// no gap on the sentence holds, so the one-gap rule does not refuse it first.
func TestEstoppelBindsOnlyThePrescribingLens(t *testing.T) {
	runDir := newRun(t)
	seedProposalApplied(t, runDir)
	const other = "red-lens-logic"
	if out, err := run(t, "register", "--run", runDir, "--seat-id", other); err != nil {
		t.Fatalf("register %s: %v\n%s", other, err, out)
	}
	if out, err := runAt(t, "mint", "--run", runDir, "--seat-id", other,
		"--key", "G2", "--class", "risk_coverage_omission", "--quote", prescribedText,
		"--problem", "this sentence overclaims", "--check-kind", "document", "--check", "c",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium"); err != nil {
		t.Fatalf("another lens's mint over %s's applied prescription was refused: %v\n%s", lensSeat, err, out)
	}
	if _, err := runAt(t, "mint", "--run", runDir, "--seat-id", lensSeat,
		"--key", "G3", "--class", "false_universal", "--quote", prescribedText,
		"--problem", "this sentence overclaims", "--check-kind", "document", "--check", "c",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium"); err == nil || !strings.Contains(err.Error(), "estoppel") {
		t.Errorf("the prescribing lens's mint over its own applied text was not refused as estoppel: %v", err)
	}
}

// A CLOSING'S PAIR BARS AS A MINT'S PRESCRIPTION DOES (T-B42, X11): G's mint prescribes nothing, its
// raiser states a pair in its closing at the docketing, and blue's --accept G applies it; the raiser's
// mint quoting the applied text is refused as estoppel, another lens's lands, and the raiser's closing
// road over it on another gap is refused the same way.
func TestAClosingsAppliedPairEstopsItsRaiser(t *testing.T) {
	const other = "red-lens-logic"
	runDir := acceptRun(t)
	seedCastWith(t, runDir, lensSeat, other)
	g, err := mintQuote(t, runDir, "G", acceptS+".")
	if err != nil {
		t.Fatal(err)
	}
	docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	if out, err := redStates(t, runDir, g); err != nil {
		t.Fatalf("the raiser's closing on G: %v\n%s", err, out)
	}
	if err := acceptEdit(t, runDir, "A", g, "--accept"); err != nil {
		t.Fatalf("blue's accept of G's closing pair: %v\n%s", err, readReport(t, runDir))
	}
	mintOver := func(seat, key, class string) error {
		_, err := runAt(t, "mint", "--run", runDir, "--seat-id", seat,
			"--key", key, "--class", class, "--quote", acceptN+".",
			"--problem", "this sentence overclaims", "--check-kind", "document", "--check", "c",
			"--severity", "medium", "--likelihood", "medium", "--impact", "medium")
		return err
	}
	if err := mintOver(lensSeat, "R1", "false_universal"); err == nil || !strings.Contains(err.Error(), "estoppel") || !strings.Contains(err.Error(), g) {
		t.Errorf("the raiser's mint over its applied closing pair: want estoppel naming %s, got %v", g, err)
	}
	if out, err := run(t, "register", "--run", runDir, "--seat-id", other); err != nil {
		t.Fatalf("register %s: %v\n%s", other, err, out)
	}
	if err := mintOver(other, "R2", "false_universal"); err != nil {
		t.Errorf("another lens's mint over the applied closing pair was refused: %v", err)
	}
}

// Text blue authored is auditable normally — the guard is not a shield over the report.
func TestEstoppelDoesNotBlockAGapAgainstUnrelatedText(t *testing.T) {
	runDir := newRun(t)
	seedProposalApplied(t, runDir)

	if _, err := runAt(t, "mint", "--run", runDir, "--seat-id", lensSeat,
		// UNRELATED, but PRESENT. Since 0.63.0 a mint's --quote is matched against the report,
		// so "text the guard should not cover" can no longer mean "text that does not exist".
		"--key", "G2", "--class", "spec_underspecification", "--quote", "Sieve costs grow with the bound.",
		"--problem", "unsupported", "--check-kind", "document", "--check", "c",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium"); err != nil {
		t.Fatalf("an unrelated gap was estopped — the guard is over-broad: %v", err)
	}
}

// A REWORD ENDS ESTOPPEL AND A RE-APPLY RESTORES IT (plans/gap-is-the-one-holder.md F12), through
// the verbs: the prescribing lens's mint quoting its applied text is refused naming the prescribing gap; once blue
// rewords the sentence the same mint lands, the span being blue's; once blue puts its words back and
// accepts the raiser's text again, the mint is refused again. record.TestARewordEndsEstoppel pins the fold;
// this pins the refusal the mint verb gives on the record the edits wrote.
func TestARewordEndsEstoppelAndAReapplyRestoresIt(t *testing.T) {
	runDir := newRun(t)
	prior := seedProposalApplied(t, runDir)
	// 76 characters of the raiser's text, the sentence's end left out so the reword can extend it.
	const quote = "Five verification approaches agree, all sharing one definition of primality"
	// Each admitted-or-refused question is asked in a class no gap on the sentence holds, so the only
	// refusal open to it is estoppel's: one class per subject would refuse (c)'s mint on its own.
	mint := func(key, class string) error {
		t.Helper()
		_, err := runAt(t, "mint", "--run", runDir, "--seat-id", lensSeat,
			"--key", key, "--class", class, "--quote", quote,
			"--problem", "this sentence overclaims", "--check-kind", "document", "--check", "c",
			"--severity", "medium", "--likelihood", "medium", "--impact", "medium")
		return err
	}
	estopped := func(stage string, err error) {
		t.Helper()
		if err == nil {
			t.Fatalf("%s: a mint quoting red's applied text landed", stage)
		}
		for _, want := range []string{"estoppel", prior} {
			if !strings.Contains(err.Error(), want) {
				t.Fatalf("%s: the refusal does not name %q: %v", stage, want, err)
			}
		}
	}
	editAt := func(key, from, to string) {
		t.Helper()
		if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
			"--key", key, "--quote", from, "--new", to, "--reason", "r"); err != nil {
			t.Fatalf("blue's edit %s: %v\n%s", key, err, readReport(t, runDir))
		}
	}
	tok := "<!--gap:" + prior + "-->"
	// rowsAre fails unless the record's estoppel rows on prior are want, in order: "place" or "end",
	// each right after a blue edit.
	rowsAre := func(stage string, want ...string) {
		t.Helper()
		rows, after := tombstoneRows(t, runDir)
		var got []string
		for i, r := range rows {
			if r.GetGapId() != prior || r.GetKind() != recordpb.TombstoneKind_TOMBSTONE_KIND_ESTOPPEL || after[i] != "*recordpb.BlueEdit" {
				t.Fatalf("%s: row %v after %s, want an estoppel row on %s after a blue edit", stage, r, after[i], prior)
			}
			if r.GetEnds() {
				got = append(got, "end")
			} else {
				got = append(got, "place")
			}
		}
		if strings.Join(got, ",") != strings.Join(want, ",") {
			t.Fatalf("%s: estoppel rows %v, want %v", stage, got, want)
		}
	}

	// (a) the raiser's text applied verbatim writes P's estoppel row, and estops.
	rowsAre("(a) applied", "place")
	estopped("(a) applied", mint("R1", "risk_coverage_omission"))

	// (b) blue rewords the sentence the fix placed the gap's token in; the mint lands.
	applied := quote + tok + "."
	if !strings.Contains(readReport(t, runDir), applied) {
		t.Fatalf("the applied sentence %q is not in the report:\n%s", applied, readReport(t, runDir))
	}
	editAt("W1", applied, quote+", on every input tried"+tok+".")
	rowsAre("(b) reworded", "place", "end")
	if err := mint("R2", "risk_coverage_omission"); err != nil {
		t.Fatalf("(b) reworded: a mint of the text blue reworded was refused — a reword ends estoppel: %v", err)
	}

	// (c) blue puts its own words back and accepts the raiser's text again; the mint is refused again.
	report := readReport(t, runDir)
	at := strings.Index(report, quote)
	if at < 0 {
		t.Fatalf("the reworded sentence is not in the report:\n%s", report)
	}
	end := strings.Index(report[at:], "\n")
	if end < 0 {
		t.Fatalf("the reworded sentence has no line end:\n%s", report)
	}
	reworded := report[at : at+end]
	var anchors strings.Builder
	for _, id := range anchor.IDs(reworded) {
		anchors.WriteString(anchor.Token(id))
	}
	editAt("W2", reworded, "Five independent verification approaches agree"+anchors.String()+".")
	rowsAre("(b) a second reword, nothing standing", "place", "end")
	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "A2", "--accept", prior, "--reason", "red's wording after all"); err != nil {
		t.Fatalf("(c) blue's re-application of the raiser's text: %v\n%s", err, readReport(t, runDir))
	}
	if !lastBody(t, runDir, &recordpb.BlueEdit{}).GetAppliedVerbatim() {
		t.Fatal("(c) the re-application is not recorded as verbatim")
	}
	rowsAre("(c) re-applied", "place", "end", "place")
	estopped("(c) re-applied", mint("R3", "false_universal"))

	// (d) a keyed retry of the re-application is answered at its own key — the act it names, no second
	// edit — and writes no row; one with another reason is refused there. Place, end and place again
	// stood in blue's one sitting, each under its own key.
	edits := countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT)
	out, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "A2", "--accept", prior, "--reason", "red's wording after all")
	if err != nil || !strings.Contains(out, "nothing was written") {
		t.Errorf("(d) the identical keyed retry was not answered at its key: %v\n%s", err, out)
	}
	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "A2", "--accept", prior, "--reason", "another reason"); err == nil {
		t.Error("(d) a keyed retry with another reason landed")
	}
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT); n != edits {
		t.Errorf("(d) the keyed retries wrote %d edits", n-edits)
	}
	rowsAre("(d) retried", "place", "end", "place")
}

// T-B19 (14), the cut: a pure cut that takes the applied sentence out with P's token stamps P in
// removed_anchors (F16), so it is a change to P's sentence and writes P's estoppel end row; a mint quoting red's
// applied text, back in blue's own sentence, then lands — the estoppel bound the text it applied.
func TestACutOfAnEstoppedSentenceEndsItsEstoppel(t *testing.T) {
	runDir := newRun(t)
	prior := seedProposalApplied(t, runDir)
	const other = "red-lens-logic"
	if out, err := run(t, "register", "--run", runDir, "--seat-id", other); err != nil {
		t.Fatalf("register %s: %v\n%s", other, err, out)
	}
	const quote = "Five verification approaches agree, all sharing one definition of primality"
	tok := "<!--gap:" + prior + "-->"
	report := readReport(t, runDir)
	at := strings.Index(report, quote)
	if at < 0 {
		t.Fatalf("the applied sentence is not in the report:\n%s", report)
	}
	end := strings.Index(report[at:], tok+".") + len(tok+".")
	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat, "--key", "CUT", "--quote", report[at:at+end],
		"--new", "", "--reason", "the sentence goes"); err != nil {
		t.Fatalf("blue's cut: %v\n%s", err, readReport(t, runDir))
	}
	if rows, _ := tombstoneRows(t, runDir); len(rows) != 2 || rows[0].GetEnds() || !rows[1].GetEnds() || rows[1].GetGapId() != prior {
		t.Fatalf("the cut wrote estoppel rows %v, want P's place and its end", rows)
	}
	if strings.Contains(readReport(t, runDir), tok) || strings.Contains(readReport(t, runDir), quote) {
		t.Fatalf("the cut left %q, want the sentence gone with its token", readReport(t, runDir))
	}
	// The text is gone from the report, so the mint is asked of a sentence holding red's words again.
	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat, "--key", "BACK", "--quote", "Sieve costs grow with the bound.",
		"--new", "Sieve costs grow with the bound. "+quote+", on every input.", "--reason", "blue's own sentence"); err != nil {
		t.Fatalf("blue's own sentence: %v\n%s", err, readReport(t, runDir))
	}
	_, err := runAt(t, "mint", "--run", runDir, "--seat-id", other, "--key", "M", "--class", "risk_coverage_omission", "--quote", quote,
		"--problem", "this sentence overclaims", "--check-kind", "document", "--check", "c",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium")
	if err != nil {
		t.Errorf("after the cut ended %s's estoppel, a mint quoting red's applied text was refused: %v", prior, err)
	}
}

// --- blue edit --accept: the tool supplies the raiser's text so blue cannot mis-transcribe it -------

// ACCEPTING APPLIES RED'S RECORDED FIX, with blue passing neither span nor replacement.
func TestAcceptAppliesTheRecordedFix(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n")
	mintGap(t, runDir, "G0", "spec_underspecification")
	gap := mintWithProposal(t, runDir, "G1", "Five independent verification approaches agree", prescribedText)
	registerBlue(t, runDir)
	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "A1", "--accept", gap,
		"--reason", "red is right and its wording is the one I would have written"); err != nil {
		t.Fatalf("accept: %v", err)
	}
	b := lastBody(t, runDir, &recordpb.BlueEdit{})
	if want := strings.Replace(prescribedText, "primality.", "primality<!--gap:"+gap+"-->.", 1); b.GetNew() != want {
		t.Errorf("accepted edit applied %q, want red's prescribed text carrying the gap's anchor %q", b.GetNew(), want)
	}
	if !b.GetAccepted() {
		t.Error("the edit is not marked accepted, so an acceptance is indistinguishable from a perfect transcription")
	}
	// BOTH facts, and applied_verbatim is the one estoppel reads — it must be true here for the
	// same reason it is true after a byte-perfect retype.
	if !b.GetAppliedVerbatim() {
		t.Error("an accepted edit is not applied_verbatim, so nothing estops red on text red itself wrote")
	}
}

// BLUE'S ARGUMENT IS STILL BLUE'S. Accepting removes the transcription, not the duty to say why.
func TestAcceptStillRequiresBluesReason(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n")
	mintGap(t, runDir, "G0", "spec_underspecification")
	gap := mintWithProposal(t, runDir, "G1", "Five independent verification approaches agree", prescribedText)
	registerBlue(t, runDir)
	_, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "A1", "--accept", gap)
	if err == nil {
		t.Fatal("accepting with no --reason was allowed; the argument red re-audits against would be absent")
	}
	if !strings.Contains(err.Error(), "--reason") {
		t.Errorf("refusal does not name --reason: %v", err)
	}
}

// A GAP WITH NO PRESCRIBED TEXT HAS NOTHING TO ACCEPT, and the refusal says which gap and why.
func TestAcceptRefusedWithoutFixNew(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n")
	gap := mintGap(t, runDir, "G0", "spec_underspecification")
	registerBlue(t, runDir)
	_, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "A1", "--accept", gap, "--reason", "accepting")
	if err == nil {
		t.Fatal("accepted a gap that prescribes no text")
	}
	for _, want := range []string{gap, "nothing to accept"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("refusal does not name %q: %v", want, err)
		}
	}
}

// TWO SOURCES FOR ONE FACT IS REFUSED, not silently merged.
func TestAcceptRefusesSuppliedText(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n")
	mintGap(t, runDir, "G0", "spec_underspecification")
	gap := mintWithProposal(t, runDir, "G1", "Five independent verification approaches agree", prescribedText)
	registerBlue(t, runDir)
	_, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "A1", "--accept", gap,
		"--quote", "Five independent verification approaches agree", "--new", "my own wording",
		"--reason", "accepting")
	if err == nil {
		t.Fatal("--accept alongside --quote/--new was allowed — two sources for one fact")
	}
}

// A STALE PRESCRIPTION IS REFUSED WITH ADVICE AN ACCEPTING CALLER CAN ACT ON. The ordinary
// path's message tells blue to adjust --quote or copy an anchor into --new; blue passes neither.
func TestAcceptRefusedWhenThePrescriptionNoLongerApplies(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n")
	mintGap(t, runDir, "G0", "spec_underspecification")
	gap := mintWithProposal(t, runDir, "G1", "Five independent verification approaches agree", prescribedText)
	registerBlue(t, runDir)
	// Blue moves the span first, so red's located text is no longer there to replace.
	if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "E0", "--quote", "Five independent verification approaches agree<!--gap:"+gap+"-->",
		"--new", "Several approaches agree<!--gap:"+gap+"-->", "--reason", "tightening first"); err != nil {
		t.Fatalf("moving the span: %v", err)
	}
	_, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
		"--key", "A1", "--accept", gap, "--reason", "accepting")
	if err == nil {
		t.Fatal("accepted a prescription whose span is gone")
	}
	if !strings.Contains(err.Error(), "--quote") {
		t.Errorf("refusal does not point at the path blue can actually take: %v", err)
	}
}

// IDEMPOTENT ON RETRY, exactly like any edit — the accept path takes --key and does not exempt
// itself from the crash-retry reconciliation.
func TestAcceptIsIdempotentOnRetry(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# H\n\nFive independent verification approaches agree.\n")
	mintGap(t, runDir, "G0", "spec_underspecification")
	gap := mintWithProposal(t, runDir, "G1", "Five independent verification approaches agree", prescribedText)
	registerBlue(t, runDir)
	for i := 0; i < 2; i++ {
		if _, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat,
			"--key", "A1", "--accept", gap, "--reason", "accepting"); err != nil {
			t.Fatalf("accept attempt %d: %v", i+1, err)
		}
	}
	// One op on the stack, not two: the second call reconciled through ExistingBlueEditByKey.
	n := 0
	for _, e := range events(t, runDir) {
		if _, ok := recordpb.BodyAs[*recordpb.BlueEdit](e); ok {
			n++
		}
	}
	if n != 1 {
		t.Errorf("a retried accept appended %d blue_edit ops, want 1", n)
	}
}

// THE TOOL PUTS BACK AN ANCHOR WHOSE SENTENCE SURVIVES, and refuses by the sentence otherwise. An
// edit that leaves an anchor out of --new while keeping its sentence word for word, once, records
// the replacement a hand carry would have written; a repeated or rewritten sentence is refused,
// naming it, with nothing recorded; a fragment edit keeping its fragment re-places the anchor and
// reopens it, because the document's sentence moved.
func TestBlueEditPutsBackAnAnchorWhoseSentenceSurvives(t *testing.T) {
	const high, cite, rose, climb = "<!--gap:G-aaaa1111-->", "<!--cite:C-bbbb2222-->", "<!--gap:G-cccc3333-->", "<!--gap:G-dddd4444-->"
	runDir := newRun(t)
	writeReport(t, runDir, "# Findings\n\nOld intro. The cost is high"+high+".\n\nRevenue fell sharply in Q1"+cite+".\n\n"+
		"Costs rose"+rose+".\n\nPrices climbed"+climb+".\n")
	registerBlue(t, runDir)
	edit := func(quote, replacement string) error {
		t.Helper()
		_, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat, "--quote", quote, "--new", replacement, "--reason", "r")
		return err
	}
	refused := func(quote, replacement string, want ...string) {
		t.Helper()
		before := countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT)
		err := edit(quote, replacement)
		if err == nil {
			t.Fatalf("%q → %q was accepted", quote, replacement)
		}
		for _, w := range want {
			if !strings.Contains(err.Error(), w) {
				t.Errorf("the refusal does not say %q: %v", w, err)
			}
		}
		if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT); n != before {
			t.Errorf("a refused edit recorded %d op(s)", n-before)
		}
	}

	t.Run("the sentence once in the replacement", func(t *testing.T) {
		if err := edit("Old intro. The cost is high"+high, "New intro. The cost is high"); err != nil {
			t.Fatal(err)
		}
		if ev := lastBody(t, runDir, &recordpb.BlueEdit{}); ev.GetNew() != "New intro. The cost is high"+high {
			t.Errorf("recorded new = %q, want the hand-carried %q", ev.GetNew(), "New intro. The cost is high"+high)
		}
		if md := readReport(t, runDir); !strings.Contains(md, "\nNew intro. The cost is high"+high+".\n") {
			t.Errorf("the anchor is not back on its sentence:\n%s", md)
		}
	})
	t.Run("the sentence twice in the replacement", func(t *testing.T) {
		refused("Prices climbed"+climb, "Prices climbed. Prices climbed", `"Prices climbed"`)
	})
	t.Run("the sentence rewritten", func(t *testing.T) {
		refused("Prices climbed"+climb, "Prices soared", `on the sentence "Prices climbed"`, `nearest sentence there reads "Prices soared"`, climb)
	})
	t.Run("a repeat that only a trimmed match finds", func(t *testing.T) {
		refused("Costs rose"+rose+".", "Costs rose sharply. Costs rose.", `"Costs rose`)
	})
	t.Run("a fragment kept inside a rewritten sentence", func(t *testing.T) {
		if err := edit("fell sharply in Q1"+cite, "rose, then fell sharply in Q1"); err != nil {
			t.Fatal(err)
		}
		ev := lastBody(t, runDir, &recordpb.BlueEdit{})
		if ev.GetNew() != "rose, then fell sharply in Q1"+cite {
			t.Errorf("recorded new = %q", ev.GetNew())
		}
		if !slices.Contains(ev.GetReopened(), "C-bbbb2222") {
			t.Errorf("reopened = %v, want C-bbbb2222: the sentence it backs now reads differently", ev.GetReopened())
		}
	})
}
