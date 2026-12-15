package record

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B55: WHERE blueSitsAfter HOLDS, A GAP MINTED AFTER BLUE'S DISPATCH IS ITS NEXT SITTING'S: the next
// plan engages blue on it, and that sitting's work list holds it.
func TestALateGapIsOnBluesNextSittingsWorkList(t *testing.T) {
	for _, c := range []struct {
		name         string
		epoch, limit int
	}{{"an earlier epoch", 3, 6}, {"a run held to no limit", 4, 0}} {
		t.Run(c.name, func(t *testing.T) {
			b, _ := lateGapEpoch(t, c.epoch, c.limit, true)
			b = b.more().stop("blue-a").bracket("red-chair", "chair-b")
			run := b.seed()
			plan, err := PlanDispatch(run)
			if err != nil {
				t.Fatal(err)
			}
			gaps := gapsOf(plan, blueSeatID)
			if !slices.Contains(gaps, engLate) || !slices.Contains(gaps, engLate2) {
				t.Fatalf("the next plan engages blue on %v, want %s and %s", gaps, engLate, engLate2)
			}
			if slices.Contains(gaps, engOnGap) {
				t.Errorf("the next plan engages blue on a gap about a gap, whose author is a lens: %v", gaps)
			}
			b = b.more().storedPlanAt(c.epoch+1, c.limit).add("red-chair", &recordpb.Dispatch{Pin: proto.Int64(2), SeatId: proto.String(blueSeatID), GapIds: gaps}).
				stop("chair-b").bracket(blueSeatID, "blue-b")
			w := workOfBlue(t, b.seed())
			for _, g := range []string{engLate, engLate2} {
				if !slices.ContainsFunc(w.Open, func(o WorkGapJSON) bool { return o.ID == g }) {
					t.Errorf("blue's next sitting's work list does not hold %s: %+v", g, w.Open)
				}
			}
		})
	}
}
