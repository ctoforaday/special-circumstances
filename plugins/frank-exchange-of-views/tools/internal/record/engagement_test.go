package record

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

const (
	engLens    = "red-lens-logic"
	engOther   = "red-lens-evidence"
	engCarried = "G-0a000001" // dispatched to blue and its lens this epoch
	engLate    = "G-0a000002" // minted by the lens after the dispatch, before blue sits
	engOnGap   = "G-0a000003" // a gap about engCarried, minted after the dispatch: its author is the lens
	engLate2   = "G-0a000004" // a second gap the lens mints after the dispatch
)

// more continues a seeded stage: the next events seed onto the same record, after any live write.
func (b *stage) more() *stage { return &stage{t: b.t, runDir: b.runDir, n: b.n + 100} }

// storedPlanAt is the plan event a chair's `dispatch next` stores for epoch under an epoch limit.
func (b *stage) storedPlanAt(epoch, limit int) *stage {
	p := emptyPlan()
	p.Head, p.Epoch, p.MaxEpochs = 1, epoch, limit
	return b.add("red-chair", &recordpb.Plan{Printed: proto.String(p.WithKey().Printed())})
}

// lateGapEpoch is one epoch up to blue's first sitting: the chair stores its plan for epoch under
// limit and dispatches the lens and blue on engCarried; the lens mints engLate, engOnGap (about
// engCarried), closing engCarried where closes says; blue registers.
func lateGapEpoch(t *testing.T, epoch, limit int, closes bool) (*stage, Run) {
	t.Helper()
	b := newStage(t).cast(engLens, engOther, "red-chair", blueSeatID, "judge").ingest().
		bracket(engLens, "lens-0").mint(engLens, engCarried, "high").stop("lens-0").
		bracket("red-chair", "chair-a").storedPlanAt(epoch, limit).dispatch(2, engLens, engCarried).dispatch(2, blueSeatID, engCarried).stop("chair-a").
		bracket(engLens, "lens-a").mint(engLens, engLate, "high").mintOnGap(engOther, engOnGap, engCarried).mint(engLens, engLate2, "high")
	if closes {
		b = b.closeGap(engLens, engCarried)
	}
	b = b.stop("lens-a").bracket(blueSeatID, "blue-a")
	return b, b.seed()
}

func engage(t *testing.T, run Run, gaps ...string) error {
	t.Helper()
	_, err := Append(Identity{Run: run, SeatID: blueSeatID}, &recordpb.Dispatch{Pin: proto.Int64(2), SeatId: proto.String(blueSeatID), GapIds: gaps})
	return err
}

func workOfBlue(t *testing.T, run Run) WorkJSON {
	t.Helper()
	w, err := WorkOfSeat(run, "blue", blueSeatID)
	if err != nil {
		t.Fatal(err)
	}
	return w
}

func blocking(w WorkJSON, sub string) bool {
	for _, it := range w.Sitting.Open {
		if it.Blocks && strings.Contains(it.What, sub) {
			return true
		}
	}
	return false
}

// T-B55: BLUE SITS AGAIN ONLY WHERE NO LATER SITTING ANSWERS (plans/findings-fold.md X22a, §III.B4).
// Under a limit of 6, epoch 4 is the last blue answers in: epoch 5 holds it out. There a gap blue
// authors minted after its dispatch is owed on its work list, with or without a close of the gap it
// was engaged on; `engage` naming exactly that set lands, once; a gap about a gap (its author is a
// lens) and a gap already engaged are not owed. Where blueSitsAfter holds (epoch 3, no limit) nothing
// is owed, and in the held-out and final epochs nothing is owed either — each refusal states why.
func TestBlueSitsAgainOnlyWhereNoLaterSittingAnswers(t *testing.T) {
	for _, closes := range []bool{false, true} {
		t.Run(map[bool]string{false: "nothing found closed", true: "its engaged gap found closed"}[closes], func(t *testing.T) {
			_, run := lateGapEpoch(t, 4, 6, closes)
			w := workOfBlue(t, run)
			if w.Engaged == nil || strings.Join(w.Engaged.Owed, ",") != engLate+","+engLate2 {
				t.Fatalf("engaged = %+v, want owed exactly %s,%s (not the gap about a gap, not the dispatched gap)", w.Engaged, engLate, engLate2)
			}
			if !blocking(w, "record `engage`") {
				t.Errorf("the owed engagement does not block the work list: %+v", w.Sitting.Open)
			}
			if err := engage(t, run, engLate, engLate2, engOnGap); err == nil || !strings.Contains(err.Error(), engOnGap+" is not owed") {
				t.Errorf("engage naming a gap about a gap = %v, want refused naming it", err)
			}
			if err := engage(t, run, engCarried); err == nil || !strings.Contains(err.Error(), engCarried+" is not owed") {
				t.Errorf("engage naming the dispatched gap = %v, want refused naming it", err)
			}
			if err := engage(t, run, engLate); err == nil || !strings.Contains(err.Error(), "leaves out "+engLate2) {
				t.Errorf("engage naming part of the owed set = %v, want refused naming %s", err, engLate2)
			}
			if err := engage(t, run, engLate, engLate2); err != nil {
				t.Fatalf("engage naming exactly the owed set: %v", err)
			}
			w = workOfBlue(t, run)
			if len(w.Engaged.Owed) != 0 || blocking(w, "record `engage`") {
				t.Errorf("after the engage, owed = %v, want none", w.Engaged.Owed)
			}
			if err := engage(t, run, engLate); err == nil || !strings.Contains(err.Error(), "already engaged") {
				t.Errorf("a second engage this epoch = %v, want refused: blue sits at most twice", err)
			}
		})
	}
	for _, c := range []struct {
		name         string
		epoch, limit int
		why          string
	}{
		{"an earlier epoch", 3, 6, "a later sitting of yours answers"},
		{"a run held to no limit", 4, 0, "a later sitting of yours answers"},
		{"the held-out epoch", 5, 6, "holds your sittings to their closings"},
		{"the final epoch", 6, 6, "holds your sittings to their closings"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, run := lateGapEpoch(t, c.epoch, c.limit, true)
			w := workOfBlue(t, run)
			if w.Engaged == nil || len(w.Engaged.Owed) != 0 || blocking(w, "record `engage`") {
				t.Errorf("engaged = %+v, want nothing owed", w.Engaged)
			}
			if err := engage(t, run, engLate); err == nil || !strings.Contains(err.Error(), "owes none") || !strings.Contains(err.Error(), c.why) {
				t.Errorf("engage = %v, want refused: owes none, %s", err, c.why)
			}
		})
	}
}

// ONLY blue-respond ENGAGES: a lane writing a dispatch row is refused at the write path.
func TestOnlyTheRespondingSeatEngages(t *testing.T) {
	_, run := lateGapEpoch(t, 4, 6, true)
	_, err := Append(Identity{Run: run, SeatID: seatclass.LaneSeatPrefix + "1"}, &recordpb.Dispatch{Pin: proto.Int64(2), SeatId: proto.String(blueSeatID), GapIds: []string{engLate}})
	if err == nil || !strings.Contains(err.Error(), "only "+blueSeatID+" engages") {
		t.Errorf("a lane's dispatch row = %v, want refused", err)
	}
}

// AN ENGAGE FOLLOWS FROM THE SITTING BLUE IS IN, and from no other: a sitting that answers no
// dispatch, and a dispatch blue has not yet sat for, owe none.
func TestEngageFollowsOnlyFromTheSittingBlueIsIn(t *testing.T) {
	b, run := lateGapEpoch(t, 4, 6, true)
	stray := b.more().stop("blue-a").bracket(blueSeatID, "blue-x")
	recordtest.Seed(t, run.Dir(), stray.evs...)
	if blocking(workOfBlue(t, run), "record `engage`") {
		t.Error("a sitting that answers no dispatch is told it owes an engage")
	}
	if err := engage(t, run, engLate); err == nil || !strings.Contains(err.Error(), "not sitting a sitting for a dispatch in this epoch") {
		t.Errorf("engage from a sitting no dispatch answers = %v, want refused", err)
	}
	b2, run2 := lateGapEpoch(t, 4, 6, true)
	next := b2.more().stop("blue-a").bracket("red-chair", "chair-b").dispatch(2, engLens, engLate).dispatch(2, blueSeatID, engLate)
	recordtest.Seed(t, run2.Dir(), next.stop("chair-b").evs...)
	if err := engage(t, run2, engLate); err == nil || !strings.Contains(err.Error(), "not sitting a sitting for a dispatch in this epoch") {
		t.Errorf("engage after the chair sat again = %v, want refused", err)
	}
}

// readOfBlue is the read the hook writes on an envelope returned now.
func readOfBlue(t *testing.T, run Run) RecordRead {
	t.Helper()
	read, err := ReadRecord(run)
	if err != nil {
		t.Fatal(err)
	}
	return read
}

// THE GAPS BLUE IS DISPATCHED ON AND THE GAPS ITS WORK LIST NAMES ARE ONE DISPATCH ROW, read twice: the
// read at blue's close, which the engine sits it again on, and `engaged.gap_ids`. Two sittings of
// universe-p247 read them apart, and each case is one of them.
func TestBluesSecondSittingAndItsWorkListNameOneSet(t *testing.T) {
	// EPOCH 10, six gaps against eight. The epoch is the last blue answers in, so blue records its
	// `engage`, and its next sitting reads the list before it registers. It read the chair's row, every
	// gap of which its lenses had closed.
	t.Run("the list read before the second sitting registers", func(t *testing.T) {
		b, run := lateGapEpoch(t, 4, 6, true)
		if got := readOfBlue(t, run); len(got.Engage) != 0 || strings.Join(got.FoundClosed, ",") != engCarried {
			t.Errorf("before the engage the read says engage %v, found closed %v; want none and %s", got.Engage, got.FoundClosed, engCarried)
		}
		if err := engage(t, run, engLate, engLate2); err != nil {
			t.Fatal(err)
		}
		want := engLate + "," + engLate2
		if got := readOfBlue(t, run); strings.Join(got.Engage, ",") != want {
			t.Errorf("at blue's close the read says engage %v, want %s", got.Engage, want)
		}
		// The sitting that wrote the row still sits for the chair's.
		if w := workOfBlue(t, run); strings.Join(w.Engaged.GapIDs, ",") != engCarried {
			t.Errorf("the sitting that recorded the engage is told it is engaged on %v, want %s", w.Engaged.GapIDs, engCarried)
		}
		after := b.more().stop("blue-a")
		recordtest.Seed(t, run.Dir(), after.evs...)
		check := func(when string) {
			t.Helper()
			w := workOfBlue(t, run)
			if strings.Join(w.Engaged.GapIDs, ",") != want || len(w.Engaged.FoundClosed) != 0 || len(w.Engaged.Owed) != 0 {
				t.Errorf("%s: engaged = %+v, want exactly the gaps blue engaged, %s, none closed and none owed", when, w.Engaged, want)
			}
			for _, row := range w.Open {
				if row.YourTurn != strings.Contains(want, row.ID) {
					t.Errorf("%s: %s says your_turn %v", when, row.ID, row.YourTurn)
				}
			}
		}
		check("before the register")
		if !blocking(workOfBlue(t, run), "register for this sitting") {
			t.Error("the second sitting is not told it has not registered")
		}
		next := after.more().bracket(blueSeatID, "blue-b")
		recordtest.Seed(t, run.Dir(), next.evs...)
		check("after the register")
		if got := readOfBlue(t, run); len(got.Engage) != 0 || len(got.FoundClosed) != 0 {
			t.Errorf("once blue sat for its engage the read says engage %v, found closed %v; want none", got.Engage, got.FoundClosed)
		}
	})
	// EPOCH 7, one gap against sixteen. A later sitting of blue's answers its late gap, so blue is owed
	// no second sitting and the record holds no `engage`: the read engages it on nothing, whatever ids
	// blue types, and the list keeps naming the chair's row.
	t.Run("no engage on the record", func(t *testing.T) {
		b, run := lateGapEpoch(t, 3, 6, false)
		if got := readOfBlue(t, run); len(got.Engage) != 0 {
			t.Errorf("the read engages blue on %v with no engage row of its on the record", got.Engage)
		}
		recordtest.Seed(t, run.Dir(), b.more().stop("blue-a").evs...)
		if w := workOfBlue(t, run); strings.Join(w.Engaged.GapIDs, ",") != engCarried {
			t.Errorf("engaged = %+v, want the chair's row, %s", w.Engaged, engCarried)
		}
	})
}

// A GAP THE SITTING HAS ACTED ON IS OWED NO SECOND SITTING (ruled by gblock 2026-11-17): the act that
// names it is its answer. It leaves the owed set, `engage` may not name it, and with every late gap
// acted on the sitting owes none.
func TestAGapBlueActedOnIsOwedNoEngagement(t *testing.T) {
	answer := func(gap, key string) *recordpb.BlueEdit {
		return &recordpb.BlueEdit{Answers: proto.String(gap), Old: proto.String("x"), New: proto.String("y"), EditKey: proto.String(key)}
	}
	b, run := lateGapEpoch(t, 4, 6, false)
	b = b.more().add(blueSeatID, answer(engLate, "E-1"))
	recordtest.Seed(t, run.Dir(), b.evs...)
	if w := workOfBlue(t, run); strings.Join(w.Engaged.Owed, ",") != engLate2 {
		t.Errorf("owed = %v, want %s alone: blue acted on %s", w.Engaged.Owed, engLate2, engLate)
	}
	if err := engage(t, run, engLate, engLate2); err == nil || !strings.Contains(err.Error(), "already acted on "+engLate) {
		t.Errorf("engage naming a gap blue acted on = %v, want refused naming it", err)
	}
	b = b.more().add(blueSeatID, answer(engLate2, "E-2"))
	recordtest.Seed(t, run.Dir(), b.evs...)
	if w := workOfBlue(t, run); len(w.Engaged.Owed) != 0 || blocking(w, "record `engage`") {
		t.Errorf("owed = %v with every late gap acted on, want none", w.Engaged.Owed)
	}
	if err := engage(t, run, engLate2); err == nil || !strings.Contains(err.Error(), "owes none") || !strings.Contains(err.Error(), "already acted on each gap") {
		t.Errorf("engage with every late gap acted on = %v, want refused: owes none", err)
	}
	// An archived engagement on such gaps is one its sitting owed under the rule of its day: migrate
	// keeps it (EngagementOwesNone).
	err := readSnapshot(run, func(q recordsql.Querier) error {
		none, err := EngagementOwesNone(q, blueSeatID, &recordpb.Dispatch{SeatId: proto.String(blueSeatID), GapIds: []string{engLate2}})
		if none {
			t.Error("migrate would drop an engagement on a gap blue had acted on")
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
}
