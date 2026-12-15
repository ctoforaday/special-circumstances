package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// AN ANSWER THAT LEAVES ITS GAP OPEN IS NO REMAND TO THE NEXT PLAN (T-B10): after each side's answer to a
// regrade proposal and each answer under grade movement, the plan names the gap's next party by its
// exchanges alone — nobody on a gap below material, the author below its limits, an impasse docketing at
// them — states no remand owed, and readies its lens for none. A remand at the limits is owed.
func TestThePlanAfterAnAnswerReadiesNoOneForARemandThatDidNotHappen(t *testing.T) {
	const below, at = 1, 3
	for _, c := range []struct {
		name, answer string
		movement     bool
		exchanges    int
		want         string
	}{
		{"a regrade proposal, for its author", "for-author", false, below, "not material"},
		{"a regrade proposal, for the raiser", "for-raiser", false, below, "below its limits; blue is ready on it"},
		{"a regrade proposal, remanded", "remand", false, below, "below its limits; blue is ready on it"},
		{"grade movement, kept", "keep", true, below, "not material"},
		{"grade movement, restored", "restore", true, below, "below its limits; blue is ready on it"},
		{"at the limits, a regrade proposal for its author", "for-author", false, at, "not material"},
		{"at the limits, a regrade proposal for the raiser", "for-raiser", false, at, "impasse"},
		{"at the limits, a regrade proposal remanded", "remand", false, at, "remand"},
		{"at the limits, grade movement kept", "keep", true, at, "not material"},
		{"at the limits, grade movement restored", "restore", true, at, "impasse"},
	} {
		t.Run(c.name, func(t *testing.T) {
			runDir := seatRun(t)
			g := mintGap(t, runDir, "under", "spec_underspecification")
			for range c.exchanges {
				exchangeOn(t, runDir, g)
			}
			d := ""
			if c.movement {
				if out, err := lensRegrade(t, runDir, g, "severity", "low"); err != nil {
					t.Fatalf("the raiser's move: %v\n%s", err, out)
				}
				d = docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
			} else {
				out, err := propose(t, runDir, blueSeat, "regrade", g, "--severity", "low")
				if err != nil {
					t.Fatal(err)
				}
				d = docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, filedMotionID(t, out))
			}
			conveneBench(t, runDir, g)
			var extra []string
			if c.answer == "remand" {
				extra = []string{"--direction", "one more exchange"}
			}
			if out, err := answerDocketing(t, runDir, d, c.answer, extra...); err != nil {
				t.Fatalf("--%s: %v\n%s", c.answer, err, out)
			}
			plan, err := record.PlanDispatch(runtest.Open(t, runDir))
			if err != nil {
				t.Fatal(err)
			}
			owed := c.answer == "remand" && c.exchanges == at
			if got := slices.ContainsFunc(plan.RemandOwed, func(o record.RemandOwed) bool { return o.GapID == g }); got != owed {
				t.Errorf("the plan owes %s a remand's exchange: %t, want %t", g, got, owed)
			}
			var on []string
			for _, w := range plan.Why {
				if strings.HasPrefix(w, g) {
					on = append(on, w)
				}
			}
			if why := strings.Join(on, "\n"); !strings.Contains(why, c.want) || (c.answer != "remand" && strings.Contains(why, "remand")) {
				t.Errorf("the plan on %s reads %q, want it to say %q and no remand that did not happen", g, why, c.want)
			}
			for _, p := range plan.Parties {
				if p.SeatID != blueSeat && p.SeatID != "judge" && slices.Contains(p.GapIDs, g) {
					t.Errorf("the plan readies %s on %s, which no remand sent back", p.SeatID, g)
				}
			}
		})
	}
}
