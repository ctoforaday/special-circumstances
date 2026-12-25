package record

import (
	"slices"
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

// closes is blue-respond's envelope let through: the read the hook puts on it, with the row the tool
// writes on the way.
func closes(t *testing.T, run Run) RecordRead {
	t.Helper()
	read, err := ReadAtClose(run, blueSeatID)
	if err != nil {
		t.Fatal(err)
	}
	return read
}

// toolRows is the gaps of each dispatch row the tool wrote, one string a row; each engages blue-respond
// and is pinned to the report head.
func toolRows(t *testing.T, run Run) []string {
	t.Helper()
	m, err := MergedEvents(run)
	if err != nil {
		t.Fatal(err)
	}
	var head int64
	if err := readSnapshot(run, func(q recordsql.Querier) (err error) {
		head, err = ReportHeadAt(q)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	rows := []string{}
	for _, e := range m.Events {
		d, ok := recordpb.BodyAs[*recordpb.Dispatch](e)
		if !ok || e.GetSeatId() == chairSeat {
			continue
		}
		if e.GetSeatId() != HarnessSeat || d.GetSeatId() != blueSeatID || d.GetPin() != head {
			t.Errorf("a dispatch row of %q engages %q at %d, want the tool's, engaging %s at the head, %d", e.GetSeatId(), d.GetSeatId(), d.GetPin(), blueSeatID, head)
		}
		rows = append(rows, strings.Join(d.GetGapIds(), ","))
	}
	return rows
}

// engagedAtClose closes blue's sitting and holds the row the tool writes, and the read, to want: the
// gaps in mint order, or no row for none.
func engagedAtClose(t *testing.T, run Run, want ...string) {
	t.Helper()
	before := toolRows(t, run)
	read := closes(t, run)
	if !slices.Equal(read.Engage, append([]string{}, want...)) {
		t.Errorf("the read at blue's close engages it on %v, want %v", read.Engage, want)
	}
	if len(want) > 0 {
		before = append(before, strings.Join(want, ","))
	}
	if got := toolRows(t, run); !slices.Equal(got, before) {
		t.Errorf("the tool's rows are %v after the close, want %v", got, before)
	}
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
// Under a limit of 6, epoch 4 is the last blue answers in: epoch 5 holds it out. There the tool engages
// blue, at its close, on each gap blue authors minted after its dispatch, with or without a close of the
// gap it was engaged on, and on neither a gap about a gap (its author is a lens) nor a gap already
// engaged. A second close of the same sitting writes no second row and its read still names the first's
// gaps. Where blueSitsAfter holds (epoch 3, no limit), and in the held-out and final epochs, no row is
// written.
func TestBlueSitsAgainOnlyWhereNoLaterSittingAnswers(t *testing.T) {
	for _, found := range []bool{false, true} {
		t.Run(map[bool]string{false: "nothing found closed", true: "its engaged gap found closed"}[found], func(t *testing.T) {
			_, run := lateGapEpoch(t, 4, 6, found)
			engagedAtClose(t, run, engLate, engLate2)
			first := toolRows(t, run)
			if again := closes(t, run); !slices.Equal(again.Engage, []string{engLate, engLate2}) {
				t.Errorf("the read at a second close engages blue on %v, want the first close's gaps", again.Engage)
			}
			if got := toolRows(t, run); len(got) != 1 || !slices.Equal(got, first) {
				t.Errorf("the tool's rows are %v after a second close, want the first alone, %v", got, first)
			}
		})
	}
	for _, c := range []struct {
		name         string
		epoch, limit int
	}{
		{"an earlier epoch", 3, 6},
		{"a run held to no limit", 4, 0},
		{"the held-out epoch", 5, 6},
		{"the final epoch", 6, 6},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, run := lateGapEpoch(t, c.epoch, c.limit, true)
			engagedAtClose(t, run)
		})
	}
}

// ONE ROW AN EPOCH: a gap of blue's minted once the tool's row stands buys no second one, at the same
// sitting's close made again or at the close of the sitting the row engaged.
func TestTheToolEngagesBlueOnceAnEpoch(t *testing.T) {
	b, run := lateGapEpoch(t, 4, 6, true)
	engagedAtClose(t, run, engLate, engLate2)
	after := b.more().bracket(engOther, "lens-b").mint(engOther, "G-0a000005", "high").stop("lens-b")
	recordtest.Seed(t, run.Dir(), after.evs...)
	closes(t, run)
	recordtest.Seed(t, run.Dir(), after.more().stop("blue-a").bracket(blueSeatID, "blue-b").evs...)
	if read := closes(t, run); len(read.Engage) != 0 {
		t.Errorf("the close of blue's second sitting engages it on %v, want nothing: it sits twice an epoch at most", read.Engage)
	}
	if rows := toolRows(t, run); !slices.Equal(rows, []string{engLate + "," + engLate2}) {
		t.Errorf("the tool's rows are %v, want the epoch's one", rows)
	}
}

// BLUE IS TOLD NOTHING ABOUT ITS NEXT SITTING: the tool engages it at the close, so its work list holds
// no item and no gap for it.
func TestTheWorkListAsksForNoEngagement(t *testing.T) {
	_, run := lateGapEpoch(t, 4, 6, false)
	w := workOfBlue(t, run)
	for _, it := range w.Sitting.Open {
		if strings.Contains(it.What, "engag") || strings.Contains(it.What, engLate) || strings.Contains(it.What, engLate2) {
			t.Errorf("the work list holds %+v, for a gap the tool engages blue's next sitting on", it)
		}
	}
	if strings.Join(w.Engaged.GapIDs, ",") != engCarried {
		t.Errorf("the sitting is told it is engaged on %v, want its own row's gap, %s", w.Engaged.GapIDs, engCarried)
	}
}

// NO OTHER SEAT'S CLOSE ENGAGES BLUE: the row belongs to the sitting it follows.
func TestAnotherSeatsCloseEngagesNobody(t *testing.T) {
	_, run := lateGapEpoch(t, 4, 6, true)
	for _, seat := range []string{engLens, "red-chair", "judge", seatclass.LaneSeatPrefix + "1"} {
		read, err := ReadAtClose(run, seat)
		if err != nil {
			t.Fatal(err)
		}
		if rows := toolRows(t, run); len(rows) != 0 || len(read.Engage) != 0 {
			t.Fatalf("the close of %s left the tool's rows %v and a read engaging blue on %v, want none", seat, rows, read.Engage)
		}
	}
}

// A DISPATCH ROW HAS TWO WRITERS: the chair, and the tool for blue's next sitting. A party's row is
// refused, blue's own included, and so is a row of the tool's engaging anyone else or on nothing.
func TestOnlyTheChairAndTheToolWriteADispatchRow(t *testing.T) {
	_, run := lateGapEpoch(t, 4, 6, true)
	put := func(writer, seat string, gaps ...string) error {
		_, err := Append(Identity{Run: run, SeatID: writer}, &recordpb.Dispatch{Pin: proto.Int64(2), SeatId: proto.String(seat), GapIds: gaps})
		return err
	}
	for _, writer := range []string{blueSeatID, seatclass.LaneSeatPrefix + "1", engLens, "judge"} {
		if err := put(writer, blueSeatID, engLate, engLate2); err == nil || !strings.Contains(err.Error(), writer+" writes no dispatch row") {
			t.Errorf("a dispatch row of %s's = %v, want refused naming it", writer, err)
		}
	}
	for _, c := range []struct {
		name, seat string
		gaps       []string
	}{{"engaging a lens", engLens, []string{engLate}}, {"engaging blue on nothing", blueSeatID, nil}} {
		if err := put(HarnessSeat, c.seat, c.gaps...); err == nil || !strings.Contains(err.Error(), "the tool engages "+blueSeatID) {
			t.Errorf("the tool's row %s = %v, want refused", c.name, err)
		}
	}
	if rows := toolRows(t, run); len(rows) != 0 {
		t.Errorf("refused rows stand on the record: %v", rows)
	}
}

// THE ROW FOLLOWS FROM THE SITTING BLUE IS IN, and from no other: a sitting that answers no dispatch,
// and one the chair has sat since, are followed by none.
func TestTheRowFollowsOnlyFromTheSittingBlueIsIn(t *testing.T) {
	b, run := lateGapEpoch(t, 4, 6, true)
	recordtest.Seed(t, run.Dir(), b.more().stop("blue-a").bracket(blueSeatID, "blue-x").evs...)
	engagedAtClose(t, run)
	b2, run2 := lateGapEpoch(t, 4, 6, true)
	next := b2.more().stop("blue-a").bracket("red-chair", "chair-b").dispatch(2, engLens, engLate).dispatch(2, blueSeatID, engLate)
	recordtest.Seed(t, run2.Dir(), next.stop("chair-b").evs...)
	if closes(t, run2); len(toolRows(t, run2)) != 0 {
		t.Errorf("the tool engaged blue from a sitting the chair has sat since: %v", toolRows(t, run2))
	}
}

// NOBODY SITS AFTER A HALT OR THE OUTCOME, AND A CAPTURED RUN TAKES NO EVENT: blue's close writes no
// row, and is not refused for it.
func TestARunNobodySitsInAgainEngagesNobody(t *testing.T) {
	for name, end := range map[string]proto.Message{
		"halted":  &recordpb.Halt{Opinion: proto.String("the bench halts the run")},
		"outcome": &recordpb.Outcome{Verdict: recordpb.RunOutcome_RUN_OUTCOME_UNVERIFIED.Enum(), Prose: proto.String("the limit is reached")},
	} {
		t.Run(name, func(t *testing.T) {
			b, run := lateGapEpoch(t, 4, 6, true)
			recordtest.Seed(t, run.Dir(), b.more().add("judge", end).evs...)
			engagedAtClose(t, run)
		})
	}
	t.Run("captured", func(t *testing.T) {
		_, run := lateGapEpoch(t, 4, 6, true)
		if err := MarkCaptured(run, "2026-12-25T00:00:00Z"); err != nil {
			t.Fatal(err)
		}
		engagedAtClose(t, run)
	})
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
	// EPOCH 10, six gaps against eight. The epoch is the last blue answers in, so the tool
	// engages it at its close, and its next sitting reads the list before it registers. It read the chair's row, every
	// gap of which its lenses had closed.
	t.Run("the list read before the second sitting registers", func(t *testing.T) {
		b, run := lateGapEpoch(t, 4, 6, true)
		if got := readOfBlue(t, run); len(got.Engage) != 0 || strings.Join(got.FoundClosed, ",") != engCarried {
			t.Errorf("before the close the read says engage %v, found closed %v; want none and %s", got.Engage, got.FoundClosed, engCarried)
		}
		engagedAtClose(t, run, engLate, engLate2)
		want := engLate + "," + engLate2
		// The sitting the row follows still sits for the chair's.
		if w := workOfBlue(t, run); strings.Join(w.Engaged.GapIDs, ",") != engCarried {
			t.Errorf("the sitting the tool's row follows is told it is engaged on %v, want %s", w.Engaged.GapIDs, engCarried)
		}
		after := b.more().stop("blue-a")
		recordtest.Seed(t, run.Dir(), after.evs...)
		check := func(when string) {
			t.Helper()
			w := workOfBlue(t, run)
			if strings.Join(w.Engaged.GapIDs, ",") != want || len(w.Engaged.FoundClosed) != 0 {
				t.Errorf("%s: engaged = %+v, want exactly the gaps the tool engaged blue on, %s, none closed", when, w.Engaged, want)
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
		if got := closes(t, run); len(got.Engage) != 0 || len(got.FoundClosed) != 0 || len(toolRows(t, run)) != 1 {
			t.Errorf("once blue sat for the tool's row the read says engage %v, found closed %v; want none", got.Engage, got.FoundClosed)
		}
	})
	// EPOCH 7, one gap against sixteen. A later sitting of blue's answers its late gap, so blue is owed
	// no second sitting and the tool writes no row: the read engages it on nothing, whatever ids
	// blue types, and the list keeps naming the chair's row.
	t.Run("no row of the tool's", func(t *testing.T) {
		b, run := lateGapEpoch(t, 3, 6, false)
		engagedAtClose(t, run)
		recordtest.Seed(t, run.Dir(), b.more().stop("blue-a").evs...)
		if w := workOfBlue(t, run); strings.Join(w.Engaged.GapIDs, ",") != engCarried {
			t.Errorf("engaged = %+v, want the chair's row, %s", w.Engaged, engCarried)
		}
	})
}

// A GAP THE SITTING HAS ACTED ON IS OWED NO SECOND SITTING (ruled by gblock 2026-11-17): the act that
// names it is its answer. The tool's row leaves it out, and with every late gap acted on there is none.
func TestAGapBlueActedOnIsOwedNoEngagement(t *testing.T) {
	answer := func(gap, key string) *recordpb.BlueEdit {
		return &recordpb.BlueEdit{Answers: proto.String(gap), Old: proto.String("x"), New: proto.String("y"), EditKey: proto.String(key)}
	}
	t.Run("one of two", func(t *testing.T) {
		b, run := lateGapEpoch(t, 4, 6, false)
		recordtest.Seed(t, run.Dir(), b.more().add(blueSeatID, answer(engLate, "E-1")).evs...)
		engagedAtClose(t, run, engLate2)
	})
	t.Run("every one", func(t *testing.T) {
		b, run := lateGapEpoch(t, 4, 6, false)
		recordtest.Seed(t, run.Dir(), b.more().add(blueSeatID, answer(engLate, "E-1")).add(blueSeatID, answer(engLate2, "E-2")).evs...)
		engagedAtClose(t, run)
		// An archived engagement on such gaps is one its sitting owed under the rule of its day: migrate
		// keeps it (EngagementOwesNone).
		if owesNone(t, run) {
			t.Error("migrate would drop an engagement on a gap blue had acted on")
		}
	})
	t.Run("nothing late", func(t *testing.T) {
		if _, run := lateGapEpoch(t, 3, 6, false); !owesNone(t, run) {
			t.Error("migrate would keep an engagement whose sitting owes none")
		}
	})
}

func owesNone(t *testing.T, run Run) bool {
	t.Helper()
	var none bool
	if err := readSnapshot(run, func(q recordsql.Querier) (err error) {
		none, err = EngagementOwesNone(q)
		return err
	}); err != nil {
		t.Fatal(err)
	}
	return none
}
