package record

import (
	"fmt"
	"math"
	"slices"
	"sort"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// GapExchanges is what the record says about one gap's dispute (plans/roundless.md §III.B.2).
//
// THE ROUND ENDS ON THE LENS'S RE-AUDIT (ruled by gblock 2026-10-31). One exchange on G is blue's
// answer followed by its minter's audit of that answer: the turn is blue's from the mint, from a
// remand ruling and from the end of the last exchange, and the exchange ends when a sitting of the
// lens engaged on G, opened with its turn come (lensTurnOn), ends. A sitting that closes having
// recorded nothing on G is a NULL TURN: silence is a turn taken, and the exchange still counts. Where
// blue's sitting leaves nothing to audit the lens's turn never comes, so the exchange ends with blue's
// sitting, and a gap blue never acts on reaches impasse with no lens readied on it. A sitting that did
// not finish — failed: no envelope admitted — is NO TURN (ruled by gblock 2026-11-11, gapSittingsOf):
// its silence judges nothing.
//
// Movement is a STATE change by a party's act on G: the gap's grade changed, an act naming G (its
// `answers`) changed what G is about — a blue edit with old != new, a retire, a citation or
// computation placed as its answer (ruled by gblock 2026-10-31), a fate or question part that changed
// the inquiry, section or part G is about (fateActsOf), the minter's moving regrade of the gap G is
// about — or it closed. A change to G's subject that names no gap — a cut of its marker, a retire or a
// cut taking out the anchor it is about — is G's raiser's turn and no movement (lensTurnActsOf;
// F-FATE, 2026-11-24). A closing argument, a spot-check, a regrade to the same grade or an edit that
// changed nothing are acts but not movement; a proposal is neither.
//
// THE COUNTS ARE A FLOOR AND UNRESOLVED IS THE REST OF THE ANSWER. Exchanges and Stalled state
// what the record can establish; Unresolved states what it cannot, so a reader is never handed a
// zero that might mean either.
type GapExchanges struct {
	GapID     string
	Exchanges int // total exchanges on G — monotone, never resets
	Stalled   int // consecutive exchanges with no movement — resets on movement
	// Impasse is the run's terms applied to the exchanges (impasseOf): Stalled >= K or Exchanges
	// >= KMax, and after the bench remands it at impasse, the terms counted from that ruling (impasseOf).
	Impasse bool
	// Unresolved is the sittings engaged on G that the record cannot close (see partySitting):
	// the seat sat, and neither its next sitting nor its agent's stop is on the record since.
	// They are NOT counted as exchanges and NOT reported as zero — the miss and the honest zero are
	// different answers, and Counted words them apart.
	Unresolved int
	// Remand is where the gap stands against the bench's remands (remandStage): the dispatch plan,
	// the work lists and the chair's row read it from here, so no reader re-derives it.
	Remand remandStage
	// rounds is each counted exchange in order — where it began, where it ended, whether it moved the
	// gap and whether blue acted on it — so "was the gap at impasse when the bench ruled" and "has the
	// remand's exchange been had" are asked of the same fold that counts.
	rounds []exchangeRound
	// pending is the exchange blue's answer has opened and no lens sitting has ended: what its round
	// would be if the lens's next sitting ended it now.
	pending exchangeRound
	// lensTurn is whether the minter's turn on the gap has come (lensTurnOn), lensRead the place
	// that turn is read from: its last act or sitting on the gap, the mint, the latest remand ruling.
	lensTurn bool
	lensRead int64
	// answeredRemand: blue has acted on the gap since the latest remand ruling on it (gapActsOf).
	answeredRemand bool
	// lensFirst: the gap is at its limits, or the audit the lens now owes would bring it there, and the
	// lens has not had that audit: the plan readies the lens alone, and any docket waits on its sitting.
	lensFirst bool
	// lensAudit: the lens's turn stands and its last re-audit was not already at impasse (auditSpent): a
	// docket for the open gaps' grade movement waits on it too.
	lensAudit bool
	// subjectClosed: the gap is about a gap, and that gap is closed (subjectClosesOf), so no act of its
	// author's answers it.
	subjectClosed bool
	// remandSittings is the place of each bench sitting the fold COUNTED as a remand: one that remanded
	// the gap while it was at impasse, keyed on the latest remand ruling in that sitting.
	remandSittings []int64
	// latestRemandOwed is the latest remand the bench ruled on the gap, counted or not, with no
	// exchange since its ruling in which blue acted on the gap (latestRemandOwed): what routes a
	// remand of a gap that is not material (routeOf).
	latestRemandOwed bool
	// latestRemand is the place of that ruling (the latest of remandSittingsOf), 0 where the bench
	// never remanded the gap: each party's act on the gap after it is what clears the remand's item
	// on that party's work list (remandItemsOf).
	latestRemand int64
	// amended is the place of each amend that ended a docketing on the gap, in order: the exchange
	// restarts there (impasseOf).
	amended []int64
}

// exchangeRound is one counted exchange: the places it opened and ended, whether anything moved the
// gap between them, whether blue recorded an act on the gap there (gapActsOf) — the exchange a remand
// grants begins only in a round in which blue acted — and whether a lens's re-audit ended it.
type exchangeRound struct {
	start, end int64
	moved      bool
	acted      bool
	audited    bool
}

// Counted is the fold's numbers in the words a seat reads, and it is THE ONE PLACE the not-measured
// case is worded — a consumer that formats the fields itself can fold the miss back into a zero,
// which is the whole defect (#1002), so every consumer renders through here.
func (x *GapExchanges) Counted() string {
	switch {
	case x.Unresolved == 0:
		return fmt.Sprintf("%d exchange(s) (%d stalled)", x.Exchanges, x.Stalled)
	case x.Exchanges == 0:
		return fmt.Sprintf("exchanges NOT MEASURED — %d sitting(s) the record cannot close (the seat has not sat again since and its agent's stop is not on the record), so this is not a count of zero", x.Unresolved)
	default:
		return fmt.Sprintf("%d exchange(s) (%d stalled), %d sitting(s) NOT MEASURED — the record cannot close them", x.Exchanges, x.Stalled, x.Unresolved)
	}
}

// partySitting is one seat's sitting engaged on a gap by a dispatch: when it began (the first
// sitting the seat opened after the dispatch, by a hook's bracket or a register — sittingFor), the
// window its acts fall in, whether the record can say it ENDED (sittingCloser, the one rule every
// sitting-bounding read shares), and its side.
//
// A sitting closed by the seat's next opening alone would close only when the seat sat AGAIN,
// putting every exchange — and so every impasse — one epoch behind the sittings that made it; under
// an epoch limit landing on that epoch, the run would end at its ceiling with a material gap the
// bench was never asked to rule. The agent's stop closes it when it ends.
//
// AN UNRESOLVED SITTING IS NOT COUNTED AND NOT ZERO. Counting it would let an in-flight sitting be
// scored as a null turn and stall a gap that is still being answered; reporting it as zero would
// make the miss read exactly like a gap nobody has disputed. So it is neither: it is its own answer.
type partySitting struct {
	start, end int64
	red        bool
	// open is the sitting the record cannot close: end is the end of the record rather than an
	// act, so the acts in the window are everything written since — a floor, not a sitting.
	open bool
}

// Exchanges folds the record into per-gap exchange counts under the run's terms. It reads the
// dispatch events for who was engaged on what, the sittings each party opened (a hook's bracket or
// a register) for when it actually sat, and the acts for movement — nothing is asserted by a seat;
// the counts are the record's.
//
// The stream and the remands are read on one snapshot (readSnapshot) and folded after it closes: a
// remand ruled between two reads would count against a stream that does not hold its ruling.
func Exchanges(run Run, p Params) (map[string]*GapExchanges, error) {
	var evs []*Event
	var win WindowIndex
	var remands map[string][]remandRow
	var failed []FailedSitting
	absent := false
	if err := readSnapshot(run, func(q recordsql.Querier) error {
		if absent = noRecord(q); absent {
			return nil
		}
		var err error
		if evs, win, err = eventsAt(q); err != nil {
			return err
		}
		if remands, err = remandRulingsOf(q); err != nil {
			return err
		}
		failed, err = failedSittingsAt(q)
		return err
	}); err != nil {
		return nil, err
	}
	if absent {
		return map[string]*GapExchanges{}, nil
	}
	return exchangesOf(evs, win.IDs(evs), win, p, WhileRunning, remands, failed), nil
}

// exchangesOf is the fold under the run's terms and the bench's remands. It takes when the record
// is read from its caller: the chair's dispatch plan is its reader, and a plan is computed while the
// run is running. ids is evs's places; remands is the "remand" view's rows by gap (remandRulingsOf),
// and failed the record's failed sittings (failedSittingsAt), each read beside the stream.
func exchangesOf(evs []*Event, ids []int64, win WindowIndex, p Params, when ReadWhen, remands map[string][]remandRow, failed []FailedSitting) map[string]*GapExchanges {
	out := exchangeFold(evs, ids, win, when, remands, failed)
	for g, x := range out {
		ruled := remandSittingsOf(remands[g])
		x.remandSittings = countedRemands(x.rounds, ruled, x.amended, p)
		x.latestRemandOwed = latestRemandOwed(x.rounds, ruled)
		if len(ruled) > 0 {
			x.latestRemand = ruled[len(ruled)-1]
		}
		x.Impasse = impasseOf(x.rounds, x.remandSittings, x.amended, p, math.MaxInt64)
		x.Remand = remandStageOf(x)
		x.lensFirst = lensGoesFirst(x, p)
		x.lensAudit = x.lensTurn && !auditSpent(x, p)
	}
	return out
}

// lensGoesFirst is THE LENS'S PREFERENCE IN THE ORDER (ruled by gblock 2026-10-31): a gap at its
// limits, or whose owed audit would bring it there, readies its minter alone, and the docket
// comes only after that lens's sitting. Blue is held off the gap for that epoch, because blue sits
// after the lens and its answer would be one the lens has not read when the bench is asked.
//
// ONE AUDIT PAST THE LIMIT, then the docket. Blue can still move the sentence under another gap's
// name, which gives the lens its turn every epoch (lensTurnOn), so a deferral resting on the turn
// alone would never file: the round its audit ended is what spends the preference (auditSpent).
func lensGoesFirst(x *GapExchanges, p Params) bool {
	switch {
	case auditSpent(x, p):
		return false
	case x.Impasse:
		return x.lensTurn
	case !x.lensTurn:
		return false
	}
	return impasseOf(append(slices.Clone(x.rounds), x.pending), x.remandSittings, x.amended, p, math.MaxInt64)
}

// auditSpent reports whether the lens's last re-audit was already at impasse: every round before it
// put the gap there. A remand's own exchange is exempt, since a remand holds the gap at impasse until
// that exchange has been had, and that audit is the one the ruling orders.
func auditSpent(x *GapExchanges, p Params) bool {
	n := len(x.rounds)
	if n == 0 || !x.rounds[n-1].audited {
		return false
	}
	last := x.rounds[n-1]
	if len(x.remandSittings) > 0 {
		ruled := x.remandSittings[len(x.remandSittings)-1]
		had := false
		for _, r := range x.rounds[:n-1] {
			had = had || (r.start >= ruled && r.acted)
		}
		if ruled > last.start || !had {
			return false
		}
	}
	return impasseOf(x.rounds[:n-1], x.remandSittings, x.amended, p, last.end)
}

// gapSittingsOf is each gap's party sittings for the dispatches engaging them, in place order: a
// party's sitting for a dispatch is sittingFor, the first it opened after the dispatch, ended where
// sittingCloser says — by facts about THAT seat alone, so no rule enforced at another seat's write
// path can decide what this read reports. Two rows answered by one sitting are that one sitting.
//
// A gap's parties are its minter and its subject's author (authorOf); a dispatch of any other seat on
// it is no sitting of the gap's.
//
// A SITTING THAT DID NOT FINISH IS NO TURN (noTurnSittingsOf): a failed sitting is not among them.
// Its seat stays engaged, and the next sitting it opens is the one that answers. The acts it recorded before it ended stay on the record, and the
// round they fall in reads them as movement like any other.
func gapSittingsOf(evs []*Event, ids []int64, win WindowIndex, when ReadWhen, minted map[string]string, failed []FailedSitting) map[string][]partySitting {
	dispatches, openings := dispatchLedger(evs, ids, win)
	closer := sittingCloserOf(evs, ids, win, openings, when)
	noTurn := noTurnSittingsOf(failed)
	authorOf := authorsOn(evs)
	ordinal := map[int64]int{} // an opening's place -> its stored sitting ordinal for its seat
	for i, e := range evs {
		if _, opens := win.Opens(e); opens {
			ordinal[ids[i]] = win.Of(e).Sitting
		}
	}
	out := map[string][]partySitting{}
	for _, d := range dispatches {
		start, sat := sittingFor(openings[d.seat], d)
		if !sat {
			continue // engaged, never sat: no exchange yet, and rule 1 keeps readying it
		}
		if noTurn[seatSitting{d.seat, ordinal[start]}] {
			continue
		}
		_, end, closed := closer.bounds(d.seat, start) // unclosed: the window runs to the end of the record
		for _, g := range d.gaps {
			switch {
			case d.seat == minted[g]:
				out[g] = append(out[g], partySitting{start: start, end: end, red: true, open: !closed})
			case d.seat == authorOf(g):
				out[g] = append(out[g], partySitting{start: start, end: end, open: !closed})
			}
		}
	}
	for g, ss := range out {
		sort.Slice(ss, func(a, b int) bool { return ss[a].start < ss[b].start })
		out[g] = slices.Compact(ss)
	}
	return out
}

// exchangeFold counts each gap's exchanges and stalls, and records each counted exchange as a round;
// exchangesOf applies the run's terms and the remands to them. remands is the "remand" view's rows
// by gap (remandRulingsOf), read here for where each ruling hands the turn to blue.
//
// THE TURN IS BLUE'S WHEN A ROUND OPENS, and a round opens at the mint, at a remand ruling, at the bench's amend of the gap and at the
// end of the last round. Blue's sitting then either leaves the lens something to audit (lensTurnOn),
// and the round stays open until the lens's sitting ends it, or leaves nothing: the lens's turn does
// not come, and the round ends with blue's sitting, so a gap blue never answers stalls exchange by
// exchange. A minter that is no lens has no re-audit to wait on, and blue's sitting ends its round. A
// lens sitting with no turn come, which only an archived dispatch has, ends nothing.
func exchangeFold(evs []*Event, ids []int64, win WindowIndex, when ReadWhen, remands map[string][]remandRow, failed []FailedSitting) map[string]*GapExchanges {
	minters := mintersOf(evs)
	minted := map[string]string{}     // gap -> its minter, the lens party of its exchanges
	mintedAt := map[string]int64{}    // gap -> the place of its mint
	grades := map[string][3]string{}  // gap -> current severity, likelihood, impact
	wording := map[string][4]string{} // gap -> current problem, required fix, acceptance check, fix_new
	movement := map[string][]int64{}  // gap -> ids of movement events
	fates := fateActsOf(evs)
	acts := gapActsOf(evs, ids)

	for i, e := range evs {
		id := ids[i]
		switch b := mustBody(e).(type) {
		case *recordpb.Mint:
			g := b.GetGapId()
			if _, seen := minted[g]; !seen {
				minted[g] = minters[g]
				mintedAt[g] = id
				grades[g] = [3]string{recordpb.Word(b.GetSeverity()), recordpb.Word(b.GetLikelihood()), recordpb.Word(b.GetImpact())}
				wording[g] = [4]string{b.GetProblem(), b.GetRequiredFix(), b.GetAcceptanceCheck(), b.GetFixNew()}
			}
		case *recordpb.Amend:
			g := b.GetGapId()
			cur := wording[g]
			moved := false
			for k, w := range []*string{b.Problem, b.RequiredFix, b.AcceptanceCheck, b.FixNew} {
				if w != nil && *w != cur[k] {
					cur[k], moved = *w, true
				}
			}
			wording[g] = cur
			// THE BENCH'S AMEND IS NO PARTY'S ACT (§III.B3): it applies a for-raiser ruling's statement,
			// so it is no movement, and it opens a round on the gap with its author's turn, as a remand
			// ruling does. The raiser's moving amend is its half of the exchange, counted as its moving
			// regrade is; one naming a gap about this gap is that gap's author's answer, and movement there.
			switch {
			case seatclass.RoleOfSeat(e.GetSeatId()) == "bench":
				// benchAmendPlaces reads it as the round it opens.
			case moved:
				movement[g] = append(movement[g], id)
				if g2 := b.GetAnswers(); g2 != "" {
					movement[g2] = append(movement[g2], id)
				}
			}
		case *recordpb.Regrade:
			g := b.GetGapId()
			cur := grades[g]
			moved := false
			for k, w := range []string{recordpb.Word(b.GetSeverity()), recordpb.Word(b.GetLikelihood()), recordpb.Word(b.GetImpact())} {
				if w != "" && w != cur[k] {
					cur[k], moved = w, true
				}
			}
			grades[g] = cur
			// MOVEMENT IS A PARTY'S ACT. The bench's regrade is the statement a ruling applies, written
			// by the tool (benchgrade.go); counted here, a bench regrade before a remand would read as the
			// remand's exchange moving the gap and undo the one-remand limit.
			if moved && seatclass.RoleOfSeat(e.GetSeatId()) != "bench" {
				movement[g] = append(movement[g], id)
				// The minter's moving regrade naming a gap about this gap is that gap's author's answer,
				// and it changed what the gap is about: movement there too, as an answering edit is.
				if g2 := b.GetAnswers(); g2 != "" {
					movement[g2] = append(movement[g2], id)
				}
			}
		case *recordpb.BlueEdit:
			// The bench's edit applies the raiser's text in a ruling's transaction: no party's act, so no
			// exchange counts it.
			if g := b.GetAnswers(); g != "" && b.GetOld() != b.GetNew() && seatclass.RoleOfSeat(e.GetSeatId()) != "bench" {
				movement[g] = append(movement[g], id)
			}
		case *recordpb.Computation:
			if g := b.GetAnswers(); g != "" && seatclass.RoleOfSeat(e.GetSeatId()) == "blue" {
				movement[g] = append(movement[g], id)
			}
		case *recordpb.Cite:
			// AN EVIDENCE ANCHOR PLACED AS THE ANSWER MOVES THE GAP, of either kind.
			if g := b.GetAnswers(); g != "" && seatclass.RoleOfSeat(e.GetSeatId()) == "blue" {
				movement[g] = append(movement[g], id)
			}
		case *recordpb.QuestionPart:
			// A QUESTION PART NAMING THE GAP MOVES IT where it changed what the gap is about (fateActsOf);
			// one naming none is its raiser's turn and no movement (lensTurnActsOf).
			if g := b.GetAnswers(); slices.Contains(fates[e], g) {
				movement[g] = append(movement[g], id)
			}
		case *recordpb.Inquiry:
			// A FATE NAMING THE GAP MOVES IT where it changed what the gap is about (fateActsOf): an
			// inquiry the gap is anchored on, which no edit can answer, or a section that prints it, which
			// only a fate changes. A fate repeated moves nothing; a fate naming no gap is each such gap's
			// raiser's turn and no movement (lensTurnActsOf).
			if g := b.GetAnswers(); slices.Contains(fates[e], g) {
				movement[g] = append(movement[g], id)
			}
		case *recordpb.Retire:
			// A retire naming the gap moves the report as an edit does: the anchor leaves a sentence that
			// stays. A retire or a cut that takes out the anchor a gap is about without naming it is that
			// gap's raiser's turn and no movement (lensTurnActsOf). The bench's retire applies the
			// raiser's text in a ruling's transaction: no party's act, so no movement, as its edit is none.
			if g := retireAnswers(e); g != "" && seatclass.RoleOfSeat(e.GetSeatId()) != "bench" {
				movement[g] = append(movement[g], id)
			}
		case *recordpb.Close:
			movement[b.GetGapId()] = append(movement[b.GetGapId()], id)
		}
	}

	sittings := gapSittingsOf(evs, ids, win, when, minted, failed)
	turns := lensTurnActsOf(evs, ids, win, acts, sittings, minted, remands)
	closes := subjectClosesOf(evs, ids)
	authorOf := authorsOn(evs)
	opens := benchAmendPlaces(evs, ids)
	ends := amendEndPlaces(evs, ids)

	out := map[string]*GapExchanges{}
	for g := range minted {
		x := &GapExchanges{GapID: g, amended: ends[g]}
		out[g] = x
		lens, author, moves := minted[g], authorOf(g), movement[g]
		audits := seatclass.RoleOfSeat(lens) == "lens"
		movedIn := func(from, to int64) bool {
			return slices.ContainsFunc(moves, func(m int64) bool { return m > from && m <= to })
		}
		rulings := remandPlaces(remands[g])
		openers := roundOpeners(rulings, opens[g])
		floors := lensFloors(rulings, opens[g], closes[g])
		start, next := mintedAt[g], 0
		end := func(at int64, audited bool) {
			x.Exchanges++
			moved := movedIn(start, at)
			if moved {
				x.Stalled = 0
			} else {
				x.Stalled++
			}
			x.rounds = append(x.rounds, exchangeRound{start: start, end: at, moved: moved, acted: authorActed(acts[g], author, start, at), audited: audited})
			start = at
		}
		// A LENS SITTING THE RECORD CANNOT CLOSE IS UNMEASURED, so no blue sitting after it ends a
		// round: whether the lens is auditing the answer is what the record cannot yet say.
		unmeasured := false
		for _, s := range sittings[g] {
			for ; next < len(openers) && openers[next] < s.start; next++ {
				start = openers[next] // a ruling or the bench's amend hands the turn to the author: what it heard opens nothing
			}
			// THE ROUND AFTER AN AMEND THAT ENDED A DOCKETING BEGINS AT IT, so the author's next answer
			// is an exchange of the new count.
			start = max(start, latestBefore(x.amended, s.start-1))
			switch {
			case s.open:
				// NOT COUNTED AND NOT ZERO. A sitting the record cannot close is reported as itself;
				// folding it either way would state something the record does not hold.
				x.Unresolved++
				unmeasured = unmeasured || s.red
			case s.red:
				unmeasured = false
				if audits && lensTurnOn(turns[g], lens, author, mintedAt[g], latestBefore(floors, s.start), s.start-1) {
					end(s.end, true)
				}
			case unmeasured:
			default:
				// A SITTING NO STOP CLOSED ENDS AT ITS SEAT'S NEXT OPENING, after the lens's next sitting
				// opened: the round holds blue's acts from where blue's sitting began, and what blue left
				// unread is read off where the lens stood when blue sat.
				start = min(start, s.start)
				floor := latestBefore(floors, s.end)
				read := lensReadAt(turns[g], lens, mintedAt[g], floor, s.start)
				if !audits || !authorActed(turns[g], author, read, s.end) {
					end(s.end, false)
				}
			}
		}
		for ; next < len(openers); next++ {
			start = openers[next]
		}
		start = max(start, latestBefore(x.amended, math.MaxInt64))
		x.subjectClosed = closes[g] > 0
		// The author's acts before an opener answered what it replaced: the lens reads from the latest
		// floor. A remand is discharged only by an act after the remand ruling itself.
		floor := latestBefore(floors, math.MaxInt64)
		x.lensRead = lensReadAt(turns[g], lens, mintedAt[g], floor, math.MaxInt64)
		x.lensTurn = audits && lensTurnOn(turns[g], lens, author, mintedAt[g], floor, math.MaxInt64)
		x.answeredRemand = authorActed(acts[g], author, latestBefore(rulings, math.MaxInt64), math.MaxInt64)
		x.pending = exchangeRound{start: start, end: math.MaxInt64 - 1, moved: movedIn(start, math.MaxInt64), acted: authorActed(acts[g], author, start, math.MaxInt64), audited: true}
	}
	return out
}

// benchAmendPlaces is the place of each bench's amend of each gap, in record order: the application of
// a for-raiser ruling on a gap about it, which opens a round on the gap with its author's turn
// (§III.B3). ids are evs's places.
func benchAmendPlaces(evs []*Event, ids []int64) map[string][]int64 {
	out := map[string][]int64{}
	for i, e := range evs {
		if a, ok := recordpb.BodyAs[*recordpb.Amend](e); ok && seatclass.RoleOfSeat(e.GetSeatId()) == "bench" {
			out[a.GetGapId()] = append(out[a.GetGapId()], ids[i])
		}
	}
	return out
}

// amendEndPlaces is the place of each amend that ended a docketing standing on the gap it amends
// (docketingsAt), by gap and in record order. ids are evs's places.
func amendEndPlaces(evs []*Event, ids []int64) map[string][]int64 {
	amendOf := map[int64]string{}
	for i, e := range evs {
		if a, ok := recordpb.BodyAs[*recordpb.Amend](e); ok {
			amendOf[ids[i]] = a.GetGapId()
		}
	}
	out := map[string][]int64{}
	for _, d := range docketingsAt(evs, ids) {
		if d.ended != 0 && amendOf[d.ended] == d.GapID {
			out[d.GapID] = append(out[d.GapID], d.ended)
		}
	}
	for g := range out {
		slices.Sort(out[g])
	}
	return out
}

// roundOpeners is the places a gap's round opens at besides its mint, sorted: its remand rulings and
// the bench's amends of it.
func roundOpeners(rulings, amends []int64) []int64 {
	return slices.Sorted(slices.Values(slices.Concat(rulings, amends)))
}

// lensFloors is the places the lens reads the author's acts from (lensTurnOn's floor): the openers that
// hand the turn to the author. A remand ruling after closed — the place the gap this one is about
// closed, 0 where it stands open — hands it to the raiser instead, as an entry of its own
// (lensTurnActsOf), and is no floor.
func lensFloors(rulings, amends []int64, closed int64) []int64 {
	if closed > 0 {
		rulings = slices.DeleteFunc(slices.Clone(rulings), func(at int64) bool { return at > closed })
	}
	return roundOpeners(rulings, amends)
}

// remandPlaces is the place of each of a gap's remand rulings, in record order.
func remandPlaces(rows []remandRow) []int64 {
	out := make([]int64, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.eventID)
	}
	slices.Sort(out)
	return out
}

// latestBefore is the latest of places (sorted) at or before upto, 0 when none is.
func latestBefore(places []int64, upto int64) int64 {
	var at int64
	for _, p := range places {
		if p <= upto {
			at = p
		}
	}
	return at
}
