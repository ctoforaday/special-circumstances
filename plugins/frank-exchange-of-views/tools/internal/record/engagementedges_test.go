package record

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// WHAT BLUE OWES AN ENGAGEMENT ON, one conjunct at a time: a gap closed before blue sits is owed to
// nobody, a row engaging another seat on a gap engages blue on nothing, an engage row of an earlier epoch
// spends none of this one's, the latest stored plan's epoch is the one asked, a record with no stored
// plan states no last epoch, and a gap is named once.
func TestTheOwedEngagementsConjuncts(t *testing.T) {
	owed := func(t *testing.T, b *stage, want ...string) Run {
		t.Helper()
		run := b.seed()
		w := workOfBlue(t, run)
		if w.Engaged == nil || strings.Join(w.Engaged.Owed, ",") != strings.Join(want, ",") {
			t.Errorf("engaged = %+v, want owed %v", w.Engaged, want)
		}
		return run
	}
	opened := func(t *testing.T) *stage {
		return newStage(t).cast(engLens, engOther, "red-chair", blueSeatID, "judge").ingest().
			bracket(engLens, "lens-0").mint(engLens, engCarried, "high").stop("lens-0")
	}
	dispatched := func(b *stage, chair string) *stage {
		return b.dispatch(2, engLens, engCarried).dispatch(2, blueSeatID, engCarried).stop(chair)
	}
	t.Run("a gap closed before blue sits", func(t *testing.T) {
		b := dispatched(opened(t).bracket("red-chair", "chair-a").storedPlanAt(4, 6), "chair-a").
			bracket(engLens, "lens-a").mint(engLens, engLate, "high").mint(engLens, engLate2, "high").closeGap(engLens, engLate2).stop("lens-a")
		owed(t, b.bracket(blueSeatID, "blue-a"), engLate)
	})
	t.Run("a row engaging another seat", func(t *testing.T) {
		b := opened(t).bracket("red-chair", "chair-a").storedPlanAt(4, 6).dispatch(2, engLens, engCarried, engLate).dispatch(2, blueSeatID, engCarried).stop("chair-a").
			bracket(engLens, "lens-a").mint(engLens, engLate, "high").stop("lens-a")
		owed(t, b.bracket(blueSeatID, "blue-a"), engLate)
	})
	t.Run("no stored plan", func(t *testing.T) {
		b := dispatched(opened(t).bracket("red-chair", "chair-a"), "chair-a").bracket(engLens, "lens-a").mint(engLens, engLate, "high").stop("lens-a")
		owed(t, b.bracket(blueSeatID, "blue-a"))
	})
	twice := func(t *testing.T, first int) *stage {
		b := dispatched(opened(t).bracket("red-chair", "chair-a").storedPlanAt(first, 6), "chair-a").
			bracket(engLens, "lens-a").mint(engLens, engLate, "high").stop("lens-a").bracket(blueSeatID, "blue-a")
		if first == 4 {
			b.add(blueSeatID, &recordpb.Dispatch{Pin: proto.Int64(2), SeatId: proto.String(blueSeatID), GapIds: []string{engLate}})
		}
		b = dispatched(b.stop("blue-a").bracket("red-chair", "chair-b").storedPlanAt(4, 6), "chair-b")
		return b.bracket(engLens, "lens-b").mint(engLens, engLate2, "high").stop("lens-b").bracket(blueSeatID, "blue-b")
	}
	t.Run("a gap minted before the dispatch that engages blue on none of it", func(t *testing.T) {
		b := dispatched(opened(t).bracket(engOther, "lens-b").mint(engOther, engLate2, "high").stop("lens-b").bracket("red-chair", "chair-a").storedPlanAt(4, 6), "chair-a").
			bracket(engLens, "lens-a").mint(engLens, engLate, "high").stop("lens-a")
		owed(t, b.bracket(blueSeatID, "blue-a"), engLate)
	})
	t.Run("a gap a later row of this epoch engages blue on", func(t *testing.T) {
		b := dispatched(opened(t).bracket("red-chair", "chair-a").storedPlanAt(4, 6), "chair-a").
			bracket(engLens, "lens-a").mint(engLens, engLate, "high").mint(engLens, engLate2, "high").stop("lens-a").bracket(blueSeatID, "blue-a")
		if err := engage(t, b.dispatch(2, blueSeatID, engLate).seed(), engLate2); err != nil {
			t.Errorf("engage naming every owed gap but the one a later row engages: %v", err)
		}
	})
	t.Run("before blue registers for its dispatch", func(t *testing.T) {
		b := dispatched(opened(t).bracket("red-chair", "chair-a").storedPlanAt(4, 6), "chair-a").
			bracket(engLens, "lens-a").mint(engLens, engLate, "high").stop("lens-a")
		owed(t, b, engLate)
	})
	t.Run("an engage row of an earlier epoch", func(t *testing.T) { owed(t, twice(t, 4), engLate2) })
	t.Run("the latest stored plan", func(t *testing.T) {
		run := owed(t, twice(t, 3), engLate2)
		if err := engage(t, run, engLate2, engLate2); err == nil || !strings.Contains(err.Error(), "twice") {
			t.Errorf("engage naming a gap twice = %v, want refused", err)
		}
	})
}
