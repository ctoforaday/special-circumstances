package record

import (
	"errors"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// BLUE SITS AGAIN IN THE LAST EPOCH IT ANSWERS IN, ON THE GAPS MINTED AFTER ITS DISPATCH
// (plans/findings-fold.md X22a, §III.B4 blueSitsAfter; R2 2026-10-23, generalized and narrowed).
//
// The lenses sit before blue in an epoch, so a gap of blue's minted after the chair's dispatch named
// blue's gaps is on no dispatch row blue sits for that epoch. Where a later sitting of blue's follows
// (blueSitsAfter), that sitting answers it, with a lens sitting after to audit the answer. Where none
// follows — the last epoch blue answers in, the one before the epoch that holds blue out — the gap
// would wait for a sitting that never comes: on universe-m31 a repair landed in the final epoch and no
// lens sat after it. So there, and only there, the record engages blue on those gaps at its close — a
// dispatch row naming blue-respond — and the engine sits it once more that epoch.
//
// THE TOOL WRITES THE ROW, UNDER ITS OWN NAME (picked by gblock 2026-12-25). Which gaps they are is a
// fact the record derives, so there is nothing in it for a seat to state: the hook on the call returning
// blue's envelope writes it (ReadAtClose) under HarnessSeat, and blue's name is on no act it did not take.
//
// THE SET is every open gap blue authors (authorOf) minted after the dispatch row engaging the sitting,
// engaged by no dispatch row of this epoch, and not yet acted on by blue. The bound is one more
// sitting an epoch: once the tool's row stands this epoch, there is nothing more.
//
// A GAP BLUE HAS ALREADY ACTED ON IS OWED NO SITTING (ruled by gblock 2026-11-17): the act that names it
// (gapActsOf) is its answer, and its lens audits that answer in the next epoch. On universe-p247 blue
// answered six late gaps in the sitting they landed in, was engaged on all six, and sat again on gaps
// it had already answered.

// ReadAtClose is what the hook does as seatID's envelope is let through: it engages blue's next sitting
// where the record owes blue one (engageBlueAgain), and reads the record with that row on it, so the
// read names it (RecordRead.Engage). One function holds the two, so no caller reads a close
// without the write that belongs to it. A close the record refuses never reaches here.
func ReadAtClose(run Run, seatID string) (RecordRead, error) {
	if seatID == blueRespondSeat {
		if err := engageBlueAgain(run); err != nil {
			return RecordRead{}, err
		}
	}
	return ReadRecord(run)
}

// engageBlueAgain writes the dispatch row engaging blue-respond's next sitting this epoch on the gaps
// blueSitsAgainOn names, pinned to the report head, under HarnessSeat; where it names none, nothing.
//
// THE SET IS READ UNDER THE WRITE'S LOCK, so a call the harness hands back, a second call that also
// succeeds and two hooks at once all find the first one's row standing and write nothing. A captured run
// takes no event and seats nobody, so there is nothing to write there either.
func engageBlueAgain(run Run) error {
	if err := recordPresent(run); err != nil {
		return err
	}
	row := &recordpb.Dispatch{SeatId: proto.String(blueRespondSeat)}
	_, err := Append(Identity{Run: run, SeatID: HarnessSeat}, row, Check(func(l *Landing) error {
		gaps, err := blueSitsAgainOn(l.w.q)
		if err != nil {
			return err
		}
		if len(gaps) == 0 {
			return ErrWritesNothing
		}
		head, err := ReportHeadAt(l.w.q)
		if err != nil {
			return err
		}
		row.GapIds, row.Pin = gaps, proto.Int64(head)
		return nil
	}))
	if errors.Is(err, ErrWritesNothing) || errors.Is(err, ErrRunCaptured) {
		return nil
	}
	return err
}

// blueSitsAgainOn is the gaps blue-respond, closing the sitting it is in, sits on again this epoch, in
// mint order. None once the run is halted or has its outcome: nobody sits after either.
func blueSitsAgainOn(q recordsql.Querier) ([]string, error) {
	evs, win, err := eventsAt(q)
	if err != nil || len(evs) == 0 {
		return nil, err
	}
	if now := readOf(evs, win); now.Halted || now.Outcome != "" {
		return nil, nil
	}
	owed, _, _, err := lateGapsAt(q, evs, win)
	return owed, err
}

// lateGapsAt is lateGapsOf the sitting blue-respond is in now, asked of q. sitting is false where
// blue-respond is not sitting a sitting for a dispatch — between sittings, or in a sitting that
// answers no dispatch of this epoch — so there is no sitting for another to follow.
func lateGapsAt(q recordsql.Querier, evs []*Event, win WindowIndex) (owed, acted []string, sitting bool, err error) {
	s, sitting := blueSittingNow(evs, win)
	if !sitting {
		return nil, nil, false, nil
	}
	owed, acted = lateGapsOf(evs, win, s, func(id string) bool {
		closed, stateErr := gapState(q, id)
		if stateErr != nil && err == nil {
			err = stateErr
		}
		return !closed
	})
	return owed, acted, true, err
}

// lateGapsOf is the gaps blue-respond's sitting s is owed one more sitting on, and beside them those it
// has already acted on: where blue sits again in no later epoch but answers in this one
// (blueSittingLast), and the tool has engaged it on nothing this epoch, each open gap blue authors
// minted after s's dispatch row that no dispatch row naming blue-respond in this epoch engages, in mint
// order.
//
// THE BOUND IS THE EPOCH'S ROWS. The chair's row engages blue on its gaps, and the tool's on the
// rest; a gap either names is engaged this epoch and owed no further sitting, and the tool's row is
// blue's one more sitting.
func lateGapsOf(evs []*Event, win WindowIndex, s BlueSitting, open func(string) bool) (owed, acted []string) {
	if !blueSittingLast(evs) {
		return nil, nil
	}
	epoch := win.LastEpoch(evs)
	for _, e := range evs {
		if isEngageRow(e) && win.Of(e).Epoch == epoch {
			return nil, nil
		}
	}
	engaged := blueEngagedThisEpoch(evs, win)
	ids := win.IDs(evs)
	acts := gapActsOf(evs, ids)
	minter := map[string]string{}
	for i, e := range evs {
		m, ok := recordpb.BodyAs[*recordpb.Mint](e)
		if !ok {
			continue
		}
		g := m.GetGapId()
		minter[g] = e.GetSeatId()
		if int64(i) <= s.dispatched || engaged[g] || !open(g) {
			continue
		}
		if authorOf(m.GetAboutKind(), m.GetAboutRef(), func(gap string) string { return minter[gap] }) != blueRespondSeat {
			continue
		}
		if seatActedSince(acts[g], blueRespondSeat, ids[i]) {
			acted = append(acted, g)
		} else {
			owed = append(owed, g)
		}
	}
	return owed, acted
}

// blueSittingLast reports whether the latest stored plan's epoch is the last blue answers in: blue is
// dispatched in it not for its closings only, and in no epoch after it but for its closings
// (blueSitsAfter fails). A record with no stored plan states no limit, and a run held to none has a
// later sitting after every epoch.
func blueSittingLast(evs []*Event) bool {
	params, epoch, ok := latestPlanTermsOf(evs)
	return ok && !blueSitsAfter(params, epoch) && !closingsOnlyFor(params, epoch, "blue")
}

// latestPlanTermsOf is the latest stored plan's epoch and limit on evs, as rulingSittingAt reads them
// off the record; ok is false where no plan is stored or the stored plan does not read.
func latestPlanTermsOf(evs []*Event) (Params, int, bool) {
	for i := len(evs) - 1; i >= 0; i-- {
		b, ok := recordpb.BodyAs[*recordpb.Plan](evs[i])
		if !ok {
			continue
		}
		p, _, err := ReadPlan([]byte(b.GetPrinted()))
		if err != nil {
			return Params{}, 0, false
		}
		return Params{MaxEpochs: p.MaxEpochs}, p.Epoch, true
	}
	return Params{}, 0, false
}

// blueSittingNow is blue-respond's latest sitting for a dispatch, when it is the sitting blue is in
// now: its opening is blue's latest, in the epoch the record has reached. A sitting of an earlier
// epoch is not one another follows this epoch — the chair has sat since, and its plan says who sits on
// what.
func blueSittingNow(evs []*Event, win WindowIndex) (BlueSitting, bool) {
	ss := BlueSittings(evs, win, WhileRunning)
	if len(ss) == 0 {
		return BlueSitting{}, false
	}
	s := ss[len(ss)-1]
	at := win.Of(evs[s.opened])
	if at.SittingID != win.LatestSittingOf(blueRespondSeat) || at.Epoch != win.LastEpoch(evs) {
		return BlueSitting{}, false
	}
	return s, true
}

// blueEngagedThisEpoch is every gap a dispatch row naming blue-respond engages it on in the epoch
// the record has reached.
func blueEngagedThisEpoch(evs []*Event, win WindowIndex) map[string]bool {
	epoch := win.LastEpoch(evs)
	out := map[string]bool{}
	for _, e := range evs {
		if b, ok := recordpb.BodyAs[*recordpb.Dispatch](e); ok && b.GetSeatId() == blueRespondSeat && win.Of(e).Epoch == epoch {
			for _, g := range b.GetGapIds() {
				out[g] = true
			}
		}
	}
	return out
}

// EngagementOwesNone reports whether blue-respond is in a sitting this record's rule owes no other after:
// every late gap counted, those it has acted on included. Migrate asks it before an archived engagement
// of blue's, and writes no event for one whose sitting owes none (X22a). An engagement on gaps blue had
// acted on is what its sitting owed under the rule of its day, and is kept.
func EngagementOwesNone(q recordsql.Querier) (bool, error) {
	evs, win, err := eventsAt(q)
	if err != nil {
		return false, err
	}
	owed, acted, sitting, err := lateGapsAt(q, evs, win)
	return sitting && len(owed)+len(acted) == 0, err
}

// isEngageRow reports whether e is the tool's dispatch row, which engages blue's next sitting in the
// epoch the chair's dispatch opened rather than opening a dispatch of its own.
func isEngageRow(e *Event) bool {
	_, ok := recordpb.BodyAs[*recordpb.Dispatch](e)
	return ok && e.GetSeatId() == HarnessSeat
}

// requireDispatchWriter holds a dispatch row to its two writers: the chair, whose dispatch says who sits,
// and the tool, which engages blue's next sitting and nobody else's. No party engages a seat, itself
// included.
func requireDispatchWriter(writer string, b *recordpb.Dispatch) error {
	switch {
	case writer == chairSeat:
		return nil
	case writer != HarnessSeat:
		return feov.Errorf(feov.Validation, "%s writes no dispatch row: the chair's dispatch says who sits, and the tool engages %s's next sitting", writer, blueRespondSeat)
	case b.GetSeatId() != blueRespondSeat || len(b.GetGapIds()) == 0:
		return feov.Errorf(feov.Validation, "the tool engages %s's next sitting, on the gaps it sits for, and no other: this row names %q on %d gap(s)", blueRespondSeat, b.GetSeatId(), len(b.GetGapIds()))
	}
	return nil
}
