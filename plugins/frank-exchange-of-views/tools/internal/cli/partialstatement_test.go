package cli

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// A STATEMENT G′ PARTLY CARRIES APPLIES ONLY WHAT G′ DOES NOT CARRY (§III.B0's last row, §III.B4; R9
// finding 2). The raiser's closing on G2, a gap about G, states G's wording and grades; where G already
// carries the stated grades — G's own grade, stated again — and not the wording, the bench's answer for
// the raiser writes the amend alone (at c9045fa86 it wrote both, and the regrade that moved no axis
// refused the ruling), and where G carries the wording and not the grades, the regrade alone. A
// statement G carries whole writes the ruling alone (built). The answer's check holds the bench to
// exactly those acts: a bench amend restating the wording G carries is refused.
func TestAStatementTheGapPartlyCarriesAppliesTheRest(t *testing.T) {
	const newProblem = "the gap states the check it means"
	for _, c := range []struct {
		name            string
		states          []string
		amends, regrade int
	}{
		{"the grades carried", []string{"--problem", newProblem, "--severity", "medium"}, 1, 0},
		{"the wording carried", []string{"--problem", "the defect", "--severity", "low"}, 0, 1},
		{"both carried", []string{"--problem", "the defect", "--severity", "medium"}, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			runDir, g, g2, d := gapOnGapDocketed(t)
			if out, err := closingOn(t, runDir, otherLens, g2, c.states...); err != nil {
				t.Fatalf("the raiser's statement: %v\n%s", err, out)
			}
			if out, err := closingOn(t, runDir, lensSeat, g2, "--as", "not_a_defect"); err != nil {
				t.Fatalf("the author's word: %v\n%s", err, out)
			}
			conveneBench(t, runDir, g2)
			if c.amends == 0 && c.regrade == 1 {
				// THE CHECK REFUSES A BENCH ACT G CARRIES: the amend restating G's own problem, beside
				// the regrade G needs, is refused with the ruling.
				redundant := &recordpb.Amend{GapId: proto.String(g), Problem: proto.String("the defect"), Basis: proto.String("o"), Answers: proto.String(g2)}
				regrade := &recordpb.Regrade{GapId: proto.String(g), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: proto.String("o"), Answers: proto.String(g2)}
				_, err := record.AppendActs(record.Identity{Run: runtest.Open(t, runDir), SeatID: "judge"}, record.Act{Body: redundant}, record.Act{Body: regrade},
					record.Act{Body: benchRuling(lastDocketing(t, runDir, g2), forRaiser, recordpb.Disposition_DISPOSITION_REPAIRED)})
				wantRefusal(t, "a bench amend restating the wording G carries", err, "does not already carry")
			}
			if out, err := answerDocketing(t, runDir, d, "for-raiser", "--final"); err != nil {
				t.Fatalf("--for-raiser: %v\n%s", err, out)
			}
			amends, regrades := benchActs(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND), benchActs(t, runDir, recordpb.EventType_EVENT_TYPE_REGRADE)
			if len(amends) != c.amends || len(regrades) != c.regrade {
				t.Errorf("the bench wrote %d amend(s) and %d regrade(s) of %s, want %d and %d: only what G does not carry", len(amends), len(regrades), g, c.amends, c.regrade)
			}
			if o := openGap(t, runDir, g); o.Problem != c.states[1] || o.Severity != c.states[3] {
				t.Errorf("G %s reads problem %q severity %q after the ruling, want the statement's %q and %q", g, o.Problem, o.Severity, c.states[1], c.states[3])
			}
		})
	}
}
