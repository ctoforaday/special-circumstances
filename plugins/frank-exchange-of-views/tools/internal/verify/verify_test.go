package verify

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// find returns the named check from a Run result.
func find(t *testing.T, checks []Check, name string) Check {
	t.Helper()
	for _, c := range checks {
		if c.Name == name {
			return c
		}
	}
	t.Fatalf("no check named %q", name)
	return Check{}
}

// A gap closed by a chair carries closure_class; one closed by a bench opinion carries a
// disposition. BOTH are recorded reasons — the check must accept either. This is the
// regression that shipped in the first cut (it looked only for closure_class and flagged all
// eight opinion-closed gaps in the 2026-07-22 run).
func TestGapsDisposedAcceptsBothClosureFields(t *testing.T) {
	b := &boardT{
		GapOrder: []string{"C1", "C2", "OPEN", "TORN"},
		Gaps: map[string]*record.Gap{
			// The two closures land in DIFFERENT FIELDS now, which is the distinction this test is
			// about made structural: a chair writes a Close, the bench writes a DocketRuling on a
			// docket motion, and the old map-shaped payload let one field hold either — which is
			// why every reader spelled the same question twice.
			"C1": {ID: "C1", Open: false, Closure: &recordpb.Close{
				ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum()}},
			"C2": {ID: "C2", Open: false, BenchClosure: &recordpb.DocketRuling{
				Disposition: recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum()}},
			"OPEN": {ID: "OPEN", Open: true}, // ignored
			// Closed with NO stated reason: a Close whose class was never set. The old fixture
			// wrote an unrelated key to express that; absence is now the honest way to say it.
			"TORN": {ID: "TORN", Open: false, Closure: &recordpb.Close{}},
		},
	}
	c := find(t, Run(b.fam(t)), "gaps-disposed")
	if c.OK {
		t.Fatalf("expected a torn closure to fail the check:\n%+v", c)
	}
	if len(c.Violations) != 1 || c.Violations[0] != "TORN" {
		t.Errorf("only TORN should be flagged (C1/C2 are validly closed, OPEN is open): %v", c.Violations)
	}
}

func TestFoundByResolves(t *testing.T) {
	b := &boardT{
		GapOrder: []string{"G1", "G2"},
		Gaps: map[string]*record.Gap{
			"G1": {ID: "G1", Mint: &recordpb.Mint{FoundBy: []string{"F-f0000001"}}},
			"G2": {ID: "G2", Mint: &recordpb.Mint{FoundBy: []string{"GHOST"}}},
		},
		Events: []*record.Event{
			recordtest.Event(t, "red-lens-evidence", &recordpb.Finding{Id: proto.String("F-f0000001")}),
		},
	}
	c := find(t, Run(b.fam(t)), "found-by-resolves")
	if c.OK || len(c.Violations) != 1 || c.Violations[0] != "G2→GHOST" {
		t.Errorf("a found_by naming a finding nobody recorded must be flagged: %+v", c)
	}
}

func TestDialecticRefsResolve(t *testing.T) {
	b := &boardT{
		GapOrder: []string{"G1"},
		Gaps:     map[string]*record.Gap{"G1": {ID: "G1"}},
		Events: []*record.Event{
			// A DOCKET MOTION IS THE DIALECTIC ACT THAT NAMES A GAP, not the ruling. A ruling
			// carries only the ask's id, so there is no gap on it to dangle — the reference this
			// check can still test is the FILING's, and that is what is seeded here.
			recordtest.Event(t, "red-chair", &recordpb.Motion{
				MotionId: proto.String("M1"),
				Basis:    proto.String("put it to the bench"),
				Filing:   &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G1")}},
			}),
			recordtest.Event(t, "blue-r1", &recordpb.Closing{GapId: proto.String("PHANTOM"), Text: proto.String("closing on a gap the record never minted")}),
		},
	}
	c := dialecticRefsResolve(b.handFam())
	if c.OK || len(c.Violations) != 1 || c.Violations[0] != "blue-r1/closing→PHANTOM" {
		t.Errorf("a closing about a nonexistent gap must be flagged: %+v", c)
	}
}

// CORRECTED: this test used to build `{Type: "outcome", verdict: "PASS"}` and assert the gate
// fired. It passed — against an implementation that read `outcome` events — and BOTH were wrong
// about the tree they describe.
//
// An `outcome` event's vocabulary is VERIFIED|CEILING|HALTED|UNVERIFIED, validated at the write.
// It can never carry "PASS"; PASS lives on a `verdict` event. So the board this test constructed
// was one the tool cannot produce, the implementation was reading a field that never held the
// value it compared against, and the two agreed with each other while the gate ran on nothing.
//
// A hand-built board is the right tool for testing an after-the-fact verifier — that is the
// whole point of one — but building it past a validation the real writer enforces turns the test
// into a mirror of the implementation. The fixture has to be a state the WRITER could reach.
func TestPassClosesAllGaps(t *testing.T) {
	openUnderPass := &boardT{
		GapOrder: []string{"G1"},
		Gaps:     map[string]*record.Gap{"G1": {ID: "G1", Open: true, Severity: recordpb.Grade_GRADE_HIGH, Material: true}},
		Events:   []*record.Event{recordtest.Event(t, "red-chair", &recordpb.Gate{})},
	}
	if c := find(t, Run(openUnderPass.fam(t)), "pass-closes-all-gaps"); c.OK {
		t.Error("PASS with an open gap must fail the #67 gate")
	}
	// A gap that is not material does not hold the gate: the trifle stays open on the board, the
	// chair's PASS lists it by class, and the PASS is legal.
	trifleUnderPass := &boardT{
		GapOrder: []string{"G1"},
		Gaps:     map[string]*record.Gap{"G1": {ID: "G1", Open: true, Severity: recordpb.Grade_GRADE_LOW}},
		Events:   []*record.Event{recordtest.Event(t, "red-chair", &recordpb.Gate{})},
	}
	if c := find(t, Run(trifleUnderPass.fam(t)), "pass-closes-all-gaps"); !c.OK {
		t.Errorf("PASS over an open LOW gap must pass the gate — it does not hold it: %s", c.Detail)
	}
	// And a terminal CEILING outcome, which is a different event and a different question.
	// Whether outcome=VERIFIED with open gaps should ALSO be a violation is a live design
	// question, not something this fix decided — see the issue at passClosesAllGaps.
	ceiling := &boardT{
		GapOrder: []string{"G1"},
		Gaps:     map[string]*record.Gap{"G1": {ID: "G1", Open: true, Severity: recordpb.Grade_GRADE_HIGH, Material: true}},
		Events:   []*record.Event{recordtest.Event(t, "judge", &recordpb.Outcome{Verdict: recordpb.RunOutcome_RUN_OUTCOME_CEILING.Enum(), Prose: proto.String("the ceiling was reached")})},
	}
	if c := find(t, Run(ceiling.fam(t)), "pass-closes-all-gaps"); !c.OK {
		t.Error("a CEILING outcome must not trip the PASS gate")
	}
}

func TestRegisterBeforeAppend(t *testing.T) {
	b := &boardT{
		Events: []*record.Event{
			recordtest.Event(t, "blue-r1", &recordpb.Register{}),
			recordtest.Event(t, "blue-r1", &recordpb.Position{PositionId: proto.String(record.NewID("position"))}),
			recordtest.Event(t, "red-lens-logic", &recordpb.Finding{Id: proto.String("F-f0000009")}), // never registered
		},
	}
	c := find(t, Run(b.fam(t)), "register-before-append")
	if c.OK || len(c.Violations) != 1 {
		t.Errorf("a seat whose first event is not register must be flagged: %+v", c)
	}
}

// WHAT THE TOOL WRITES ABOUT A SEAT IS NOT THE SEAT'S FIRST EVENT (record.ToolWritten).
//
// universe m18, events 27 and 28: blue-synthesize, bracketed into a sitting by the harness, tried
// `ingest` before `register`; the tool refused it and logged the refusal under the seat, and the
// seat registered next. The smoke at #1889's candidate: a lens whose first call was a read had the
// PostToolUse hook record its report_read before its register. One row per tool-written kind — the
// tool's log entry, the report_read, the stale refusal — passes ahead of a register; the controls
// hold the invariant where it was: a tool-written event does not excuse a seat whose own first event
// is not its register, and a seat's own log before its register is still a violation.
//
// The fixtures seat blue-respond: the act after the register is a position, which the verb admits
// from a seat that owes one.
func TestRegisterBeforeAppendReadsPastWhatTheToolWrote(t *testing.T) {
	tool := func(seat string) *record.Event {
		return recordtest.Event(t, seat, &recordpb.Log{
			Text:   proto.String("refused `ingest`: `register` is your first act"),
			Type:   recordpb.LogType_LOG_TYPE_REFUSAL.Enum(),
			Source: recordpb.LogSource_LOG_SOURCE_TOOL.Enum(),
		})
	}
	// A report_read names the head it was cut at, and a stale refusal the last act it showed: each
	// references a stored event, which this other seat's register is.
	other := func() *record.Event { return recordtest.Event(t, "blue-synthesize", &recordpb.Register{}) }
	reportRead := func(seat string) *record.Event {
		return recordtest.Event(t, seat, &recordpb.ReportRead{Head: proto.Int64(1)})
	}
	for name, c := range map[string]struct {
		events []*record.Event
		bad    int
	}{
		"the tool's refusal, then the register": {[]*record.Event{
			tool("blue-respond"),
			recordtest.Event(t, "blue-respond", &recordpb.Register{}),
			recordtest.Event(t, "blue-respond", &recordpb.Position{PositionId: proto.String(record.NewID("position"))}),
		}, 0},
		"the tool's refusal, then an act with no register": {[]*record.Event{
			tool("blue-respond"),
			recordtest.Event(t, "blue-respond", &recordpb.Position{PositionId: proto.String(record.NewID("position"))}),
		}, 1},
		"the seat's own log, then the register": {[]*record.Event{
			recordtest.Event(t, "blue-respond", &recordpb.Log{
				Text: proto.String("friction"), Type: recordpb.LogType_LOG_TYPE_FRICTION.Enum(),
				Source: recordpb.LogSource_LOG_SOURCE_SEAT.Enum()}),
			recordtest.Event(t, "blue-respond", &recordpb.Register{}),
		}, 1},
		"the delivery's report_read, then the register": {[]*record.Event{
			other(), reportRead("blue-respond"),
			recordtest.Event(t, "blue-respond", &recordpb.Register{}),
			recordtest.Event(t, "blue-respond", &recordpb.Position{PositionId: proto.String(record.NewID("position"))}),
		}, 0},
		"the delivery's report_read, then an act, then the register": {[]*record.Event{
			other(), reportRead("blue-respond"),
			recordtest.Event(t, "blue-respond", &recordpb.Position{PositionId: proto.String(record.NewID("position"))}),
			recordtest.Event(t, "blue-respond", &recordpb.Register{}),
		}, 1},
		"the delivery's report_read, then an act with no register": {[]*record.Event{
			other(), reportRead("blue-respond"),
			recordtest.Event(t, "blue-respond", &recordpb.Position{PositionId: proto.String(record.NewID("position"))}),
		}, 1},
		"the tool's stale refusal, then the register": {[]*record.Event{
			other(), recordtest.Event(t, "blue-respond", &recordpb.Stale{Through: proto.Int64(1)}),
			recordtest.Event(t, "blue-respond", &recordpb.Register{}),
		}, 0},
	} {
		t.Run(name, func(t *testing.T) {
			b := &boardT{Events: c.events}
			got := find(t, Run(b.fam(t)), "register-before-append")
			if len(got.Violations) != c.bad || got.OK != (c.bad == 0) {
				t.Errorf("want %d violation(s), got %+v", c.bad, got)
			}
		})
	}
}

func TestComputeStatsReproducesCoverage(t *testing.T) {
	b := &boardT{
		GapOrder: []string{"G1", "G2"},
		Gaps: map[string]*record.Gap{
			"G1": {ID: "G1", Open: true, Mint: &recordpb.Mint{FoundBy: []string{"F-f0000002"}}},
			"G2": {ID: "G2", Open: false, BenchClosure: &recordpb.DocketRuling{Disposition: recordpb.Disposition_DISPOSITION_REPAIRED.Enum()}},
		},
		Events: []*record.Event{
			recordtest.Event(t, "red-lens-logic", &recordpb.Finding{Id: proto.String("F-f0000002")}), // minted
			recordtest.Event(t, "red-lens-logic", &recordpb.Finding{Id: proto.String("F-f0000003")}), // un-minted
			// BOTH HALVES, because gaps_with_disposition is a JOIN: the gap rides the filing and
			// the disposition rides the ruling. Seeded with only the ruling the count is 0, which
			// is the same number an honest run with no bench sitting produces.
			recordtest.Event(t, "red-chair", &recordpb.Motion{
				MotionId: proto.String("M1"),
				Basis:    proto.String("put G2 to the bench"),
				Filing:   &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G2")}},
			}),
			recordtest.Event(t, "judge", &recordpb.MotionRule{
				MotionId: proto.String("M1"),
				Opinion:  proto.String("the repair holds"),
				Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{
					Disposition: recordpb.Disposition_DISPOSITION_REPAIRED.Enum(),
					Principle:   proto.String("a claim rests on its weakest citation"),
					Tension:     proto.String("economy"), ReviewFlag: proto.String("none: the acceptance check settles it"),
					Settled: proto.String(""), Final: proto.Bool(true),
				}},
			}),
			recordtest.Event(t, "red-lens-logic", &recordpb.Verify{Claim: proto.String("c1"), Anchor: proto.String("r1"), Outcome: recordtest.P(recordpb.SourceOutcome_SOURCE_OUTCOME_SUPPORTS), Confidence: recordtest.P(recordpb.Confidence_CONFIDENCE_HIGH), Text: proto.String("read it")}),
			recordtest.Event(t, "red-lens-logic", &recordpb.Verify{Claim: proto.String("c2"), Anchor: proto.String("r2"), Outcome: recordtest.P(recordpb.SourceOutcome_SOURCE_OUTCOME_SUPPORTS), Confidence: recordtest.P(recordpb.Confidence_CONFIDENCE_HIGH), Text: proto.String("read it")}),
			recordtest.Event(t, "judge", &recordpb.Outcome{Verdict: recordpb.RunOutcome_RUN_OUTCOME_CEILING.Enum(), Prose: proto.String("the ceiling was reached")}),
		},
	}
	s := Compute(b.fam(t))
	if s.GapsTotal != 2 || s.GapsOpen != 1 || s.GapsClosed != 1 {
		t.Errorf("gap counts wrong: %+v", s)
	}
	if s.Findings != 2 || s.FindingsMinted != 1 || s.FindingsUnminted != 1 {
		t.Errorf("finding coverage wrong: %+v", s)
	}
	// citations_checked's canonical source: one per cite event the replay carries.
	// Cite events are reference-keyed, so a re-verification is deduped upstream in the
	// board replay before Compute sees it — this is a pure count of what survives.
	if s.Citations != 2 {
		t.Errorf("citations tally wrong: got %d, want 2: %+v", s.Citations, s)
	}
	if s.GapsWithDisposition != 1 || s.GapsWithClosing != 0 {
		t.Errorf("dialectic coverage wrong: %+v", s)
	}
	if s.Verdict != "CEILING" {
		t.Errorf("verdict not read: %q", s.Verdict)
	}
}

// THE AFTER-THE-FACT GATE, which had never run.
//
// passClosesAllGaps scanned `outcome` events for verdict "PASS". An outcome's vocabulary is
// VERIFIED|CEILING|HALTED|UNVERIFIED, validated at the write, so the comparison could not match
// and the check reported "gate not applicable" on every run ever recorded.
//
// The board is built DIRECTLY here rather than through the CLI, and that is the point: the live
// gate in record.Append refuses `chair verdict` while a gap is open, so the
// contradiction cannot be produced the normal way. A record assembled some other way — a
// hand-edited shard, a legacy run, a regressed live gate — is the only thing this check is for,
// and it is what a test of it has to construct.
func TestPassClosesAllGapsFiresOnAPassWithAnOpenGap(t *testing.T) {
	b := &boardT{
		Events:   []*record.Event{recordtest.Event(t, "", &recordpb.Gate{})},
		GapOrder: []string{"G1"},
		Gaps:     map[string]*record.Gap{"G1": {ID: "G1", Open: true, Severity: recordpb.Grade_GRADE_HIGH, Material: true}},
	}
	got := passClosesAllGaps(b.fam(t))
	if got.OK {
		t.Fatalf("a PASS verdict with G1 still open must FAIL the gate; got ok with detail %q", got.Detail)
	}
	if len(got.Violations) != 1 || got.Violations[0] != "G1" {
		t.Errorf("the violation must name the open gap, got %v", got.Violations)
	}
}

func TestPassClosesAllGapsPassesWhenPassClosedEverything(t *testing.T) {
	b := &boardT{
		Events:   []*record.Event{recordtest.Event(t, "", &recordpb.Gate{})},
		GapOrder: []string{"G1"},
		Gaps:     map[string]*record.Gap{"G1": {ID: "G1", Open: false}},
	}
	if got := passClosesAllGaps(b.fam(t)); !got.OK {
		t.Errorf("a PASS with every gap closed must pass; got %q %v", got.Detail, got.Violations)
	}
}

// A terminal `outcome` is not the gate's business — reading it is what made the check dead. It must
// leave the gate inapplicable rather than firing.
func TestPassClosesAllGapsIsNotApplicableWithoutAPassVerdict(t *testing.T) {
	for _, ev := range []*record.Event{
		recordtest.Event(t, "", &recordpb.Outcome{Verdict: recordtest.P(recordpb.RunOutcome_RUN_OUTCOME_VERIFIED), Prose: proto.String("verified")}),
	} {
		b := &boardT{
			Events:   []*record.Event{ev},
			GapOrder: []string{"G1"},
			Gaps:     map[string]*record.Gap{"G1": {ID: "G1", Open: true, Severity: recordpb.Grade_GRADE_HIGH, Material: true}},
		}
		if got := passClosesAllGaps(b.fam(t)); !got.OK {
			t.Errorf("%s must leave the gate inapplicable, not fire it: %q",
				recordpb.Word(ev.GetType()), got.Detail)
		}
	}
}

// THE PASS-VERDICT VOCABULARY GUARD IS GONE, because the confusion it caught is now a COMPILE
// ERROR.
//
// It existed because `verdict` and `outcome` events both carried their word under the payload key
// "verdict" while their vocabularies were disjoint — PASS against
// VERIFIED|CEILING|HALTED|UNVERIFIED. Reading the wrong event type did not fail loudly: the
// comparison simply never matched and the gate reported "not applicable" forever, which is
// indistinguishable from a gate that holds. This test asserted the pair against the declared
// vocabulary so the gate could not go quietly dark again.
//
// The PASS is the verdict event itself, and `Outcome.Verdict` is a `recordpb.RunOutcome`; the gate
// switches on the event type, so the two cannot be confused. A runtime test for a state the type system forbids is dead
// code that reads like a live guard, and the next reader would take its passing as evidence the
// hazard is still being watched.

// THE THIRD STATE (#411). `pass-closes-all-gaps` was inapplicable on every run ever recorded
// and printed as `[ok  ]`, which reads as a check that held. These pin the distinction.
func TestAnInapplicableCheckIsMarkedNAAndIsNotAFailure(t *testing.T) {
	// A REGISTERED seat, because this test also asserts the whole run has no failures — and a
	// bare event with no seat id trips register-before-append, which would make the assertion
	// pass or fail for a reason that has nothing to do with the third state.
	b := &boardT{
		Events: []*record.Event{
			recordtest.Event(t, "red-chair", &recordpb.Register{}),
		},
		GapOrder: []string{"G1"},
		Gaps:     map[string]*record.Gap{"G1": {ID: "G1", Open: true, Severity: recordpb.Grade_GRADE_HIGH, Material: true}},
	}
	got := find(t, Run(b.fam(t)), "pass-closes-all-gaps")
	if !got.NA {
		t.Errorf("no recorded verdict leaves the PASS gate inapplicable; NA must say so: %+v", got)
	}
	if got.Status() != "n/a" {
		t.Errorf("Status() = %q, want n/a", got.Status())
	}
	// The exit code must not move. An inapplicable check is not a violation — a legitimately
	// halted run leaves this gate inapplicable and that is correct.
	if !got.OK {
		t.Error("an inapplicable check must not read as failed; the exit code is for violations")
	}
	if len(Failed(Run(b.fam(t)))) != 0 {
		t.Error("an inapplicable check must not appear in Failed()")
	}
	// The PASS gate is n/a, and nothing else is.
	if na := NotApplicable(Run(b.fam(t))); len(na) != 1 || na[0].Name != "pass-closes-all-gaps" {
		t.Errorf("NotApplicable() = %+v, want exactly the PASS gate", na)
	}
	if got.Detail == "" {
		t.Error("an unexplained 'did not apply' is the unreadable zero this state exists to remove")
	}
}

// A check that HELD must not be marked n/a — the distinction has to cut both ways or it is
// decoration.
func TestAHeldCheckIsNotMarkedNA(t *testing.T) {
	b := &boardT{
		Events:   []*record.Event{recordtest.Event(t, "", &recordpb.Gate{})},
		GapOrder: []string{"G1"},
		Gaps: map[string]*record.Gap{
			"G1": {ID: "G1", Open: false, Closure: &recordpb.Close{ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum()}},
		},
	}
	got := find(t, Run(b.fam(t)), "pass-closes-all-gaps")
	if got.NA {
		t.Errorf("a PASS that closed everything HELD; it did not fail to apply: %+v", got)
	}
	if got.Status() != "ok" {
		t.Errorf("Status() = %q, want ok", got.Status())
	}
}

// A violated check reports FAIL, and is neither n/a nor ok.
func TestAViolatedCheckReportsFail(t *testing.T) {
	b := &boardT{
		Events:   []*record.Event{recordtest.Event(t, "", &recordpb.Gate{})},
		GapOrder: []string{"G1"},
		Gaps:     map[string]*record.Gap{"G1": {ID: "G1", Open: true, Severity: recordpb.Grade_GRADE_HIGH, Material: true}},
	}
	got := find(t, Run(b.fam(t)), "pass-closes-all-gaps")
	if got.OK || got.NA || got.Status() != "FAIL" {
		t.Errorf("a PASS over an open gap must be FAIL, got %+v (status %q)", got, got.Status())
	}
}

// A CHAIR SITTING WITHOUT A SPOT-CHECK IS A SOUND RECORD. The spot-check is owed before a PASS and
// at no other time, and the write refuses the PASS (record's
// TestPassRefusedUntilSpotCheckCoversStaleAreas), so no invariant here holds a sitting to one: a
// chair that sat over an archived closure, acted, and sampled nothing fails no check. This is the
// shape of the 2026-10-12 smoke's eighth chair sitting.
func TestAChairSittingWithoutASpotCheckFailsNoInvariant(t *testing.T) {
	chair := func(body proto.Message) *record.Event { return recordtest.Event(t, "red-chair", body) }
	b := &boardT{
		GapOrder: []string{"G1"},
		Gaps: map[string]*record.Gap{
			"G1": {ID: "G1", Open: false, HasClosed: true, ClosedEpoch: 1, Closure: &recordpb.Close{ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum()}},
		},
		Events: []*record.Event{
			chair(&recordpb.Register{}),
			chair(&recordpb.Register{}),
			chair(&recordpb.Position{PositionId: proto.String(record.NewID("position")), Text: proto.String("a PASS is not in view")}),
		},
	}
	for _, c := range Run(b.fam(t)) {
		if c.Status() == "FAIL" {
			t.Errorf("%s fails a record whose chair sat without a spot-check: %v", c.Name, c.Violations)
		}
	}
}
