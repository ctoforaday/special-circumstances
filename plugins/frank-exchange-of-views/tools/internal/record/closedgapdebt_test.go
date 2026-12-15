package record

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/bluedoc"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// A CLOSE IS FINAL (gblock, 2026-12-15): a reading debt a gap discharged stays discharged once the gap
// is closed, whether or not the gap's marker is still in the report (readingDebtsOf's discharged).
// Release-fuzz seed 12 on PR #1889's branch, reproduced on main: voice's `refutes` debt (event 79) was
// discharged by its closed gap; blue retired that gap's marker (event 241); the debt revived; the lens
// had sat since the reading, so once-per-cause held it out, the plan readied nobody for the debt, and
// the run ended UNVERIFIED.

// retireMarker is blue's retire of gap's marker, its claim stamped as the verb stamps it: the sentence
// holding the marker on the report the retire lands on (bluedoc.SentenceAround).
func (b *stage) retireMarker(gap string) *stage {
	b.t.Helper()
	report, err := RenderRun(runOf(b))
	if err != nil {
		b.t.Fatal(err)
	}
	claim, ok := bluedoc.SentenceAround(report, anchor.Token(gap))
	if !ok {
		b.t.Fatalf("the report holds no marker of %s to retire:\n%s", gap, report)
	}
	return b.add("blue-respond", &recordpb.Retire{Claim: proto.String(claim), Reason: proto.String("the gap is closed"), Anchors: []string{gap}})
}

// sitAgain is evLens's next dispatched sitting, served the head, returning its envelope: the lens has
// sat since its reading, which is what once-per-cause keys on.
func (b *stage) sitAgain(agent string) *stage {
	return b.register("red-chair").dispatch(2, evLens).registerAs(evLens, agent).served(evLens, 2).stop(agent)
}

// The seed-12 shape: the lens reads a source against dbFirst, mints its gap quoting the sentence,
// closes it, sits again; blue retires the closed gap's marker. The debt stays discharged, and the
// chair's next plan relays no reading debt and holds no lens out on one.
func TestARetiredClosedGapsMarkerStrandsNoDebt(t *testing.T) {
	refutes := recordpb.SourceOutcome_SOURCE_OUTCOME_REFUTES
	cc := recordpb.GapClass_GAP_CLASS_CLAIM_CONTRADICTS_SOURCE
	b := debtBoard(t)
	b.readFound(evLens, dbURL, dbFirst, refutes).quoteGap(evLens, "G-00000001", dbFirst, cc).closeGap(evLens, "G-00000001")
	b.sitAgain("a2")
	wantDebts(t, runOf(b.register("red-chair")))
	b.retireMarker("G-00000001")
	run := runOf(b.register("red-chair"))
	if report, err := RenderRun(run); err != nil || strings.Contains(report, anchor.Token("G-00000001")) {
		t.Fatalf("the retire left the marker (%v):\n%s", err, report)
	}
	wantDebts(t, run)
	plan, err := PlanDispatch(run)
	if err != nil {
		t.Fatal(err)
	}
	for _, bl := range plan.Blockers {
		if bl.Kind == BlockerReadingDebt {
			t.Errorf("the plan relays a reading debt %+v", bl)
		}
	}
	for _, w := range plan.Why {
		if strings.Contains(w, "so not again") {
			t.Errorf("the plan holds a lens out on a reading debt: %s", w)
		}
	}
}

// A closed gap's retired marker discharges by the whole of the rule it discharged by with the marker
// there — its class, the reading's sitting, the subject — and an open gap's does not. Each row is one
// condition of the arm, the debts the board holds after the retire.
func TestARetiredGapMarkerDischargesOnlyAsAClosedGapOnTheSubject(t *testing.T) {
	refutes := recordpb.SourceOutcome_SOURCE_OUTCOME_REFUTES
	cc := recordpb.GapClass_GAP_CLASS_CLAIM_CONTRADICTS_SOURCE
	for _, c := range []struct {
		name  string
		stage func(b *stage)
		want  []string
	}{
		{
			// The control: no write admits it (F14 refuses a retire of an open gap's marker, and no close
			// reopens), so this is the record's own answer, seeded. The open gap stands on no sentence
			// the debt's subject holds, which discharges nothing — today's behaviour.
			"an open gap's marker, retired", func(b *stage) {
				b.readFound(evLens, dbURL, dbFirst, refutes).quoteGap(evLens, "G-00000001", dbFirst, cc).retireMarker("G-00000001")
			}, []string{evLens + ":" + dbFirst},
		},
		{
			"a closed gap of another class", func(b *stage) {
				b.readFound(evLens, dbURL, dbFirst, refutes).quoteGap(evLens, "G-00000001", dbFirst, recordpb.GapClass_GAP_CLASS_UNSOURCED_CLAIM).
					closeGap(evLens, "G-00000001").retireMarker("G-00000001")
			}, []string{evLens + ":" + dbFirst},
		},
		{
			// The lens read after the adjudication and found against anew (debtBound).
			"a gap closed before the reading's sitting", func(b *stage) {
				b.readFound(evLens, dbURL, dbFirst, refutes).quoteGap(evLens, "G-00000001", dbFirst, cc).closeGap(evLens, "G-00000001")
				b.sitAgain("a2").register("red-chair").dispatch(2, evLens).registerAs(evLens, "a3").served(evLens, 2)
				b.readFound(evLens, dbURL2, dbFirst, refutes).stop("a3").retireMarker("G-00000001")
			}, []string{evLens + ":" + dbFirst},
		},
		{
			"another sentence's closed gap", func(b *stage) {
				b.readFound(evLens, dbURL, dbFirst, refutes).readFound(evLens, dbURL2, dbSecond, refutes).
					quoteGap(evLens, "G-00000001", dbFirst, cc).closeGap(evLens, "G-00000001").retireMarker("G-00000001")
			}, []string{evLens + ":" + dbSecond},
		},
		{
			// The citation's form (F9): a gap quoting the sentence that holds the citation.
			"a citation's reading, its closed gap quoting the sentence", func(b *stage) {
				b.verify(evLens, "C-00000001", refutes).quoteGap(evLens, "G-00000001", dbCited, cc).closeGap(evLens, "G-00000001").retireMarker("G-00000001")
			}, nil,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := debtBoard(t)
			c.stage(b)
			wantDebts(t, runOf(b.register("red-chair")), c.want...)
		})
	}
}
