package record

import (
	"slices"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// A CLOSING IS A PARTY'S ARGUMENT TO THE BENCH ON ONE DOCKETED GAP, AND THIS FILE IS WHERE WHO OWES
// ONE IS SAID (gblock, 2026-10-20).
//
// A gap's dispute has two parties: its minter, which holds it from mint to close, and
// blue's responding seat, which answers it. Once the gap is docketed — the dispatch writes a docketing
// at impasse, for its grade movement, or for a proposal its minter did not accept — the bench rules it
// on the two parties' closings, the transcript and the artifacts as they stand, so each party owes one
// closing for each docketing but grade movement, which states no party's position. The chair is party to no dispute and files none. A lens's regrade that keeps
// its grade is its move while the dispute runs; the closing is its brief once the gap is before the
// bench.
//
// ONE READING, AND EVERY SURFACE THAT ENFORCES, LISTS OR AUDITS THE DUTY CALLS IT: the PASS gate's
// list (closing_owed, passBlockersOf) — through which the plan readies the party that owes and
// convenes the bench only once no party is awaited, the work list blocks the party, and the lens
// stays unretired — and capture's record-parity audit.
//
// A CLOSING ANSWERS ONE DOCKETING: a closing of the party's on the gap filed after the docketing and
// before its ruling. A PROPOSAL docketing's span opens at the proposal's filing (L30), so the closing
// its minter files in its window sitting answers it. The write path refuses a closing on a gap no
// docketing and no proposal stands on, so one filed for an earlier docketing, before a remand, answers
// that docketing and no later one.
//
// OWED BY EACH PARTY, WITH THREE EXCEPTIONS, each a state of its own (ClosingNotOwed):
//   - the docketing is for grade movement: the bench keeps or restores the moved grades, and no party
//     states a position on it;
//   - the gap closed after the docketing: its raiser's concession, which ends the docketing with no
//     ruling (requireRaiserActOnGap), so no closing is owed on it; and so for every other act that
//     ended it unruled — the raiser's accept of the proposal it holds, the author's accept of the
//     raiser's statement, an amend of its gap, the bench's for-raiser application or the author's
//     accept on a gap about its gap;
//   - the gap's minter is no lens the cast seats — an archived run's merge mints translate to the
//     chair — so there is no minting party to dispatch, and blue's closing is the only one owed.
//
// AWAITED AND MISSING ARE APART BY WHETHER THE PARTY HAS SAT SINCE THE DOCKETING. A party that has
// sat through no sitting opened after the docketing's span opened is awaited: the plan readies it, and the
// bench waits. One that sat through such a sitting and filed none is missing: the plan readies it no
// more for this docketing (once per cause, as for every blocker another seat owes), the bench sits
// on the record as it stands, the item stays on the party's work list while the docketing stands, and
// capture fails it.

// ClosingState is what the record says of one party's closing on one docketing.
type ClosingState string

const (
	// ClosingNotOwed: the docketing is for grade movement, the gap closed after the docketing, or the
	// party is a minter the cast seats as no lens. NotOwedWhy says which.
	ClosingNotOwed ClosingState = "not_owed"
	// ClosingFiled: the party filed a closing on the gap after the docketing and before its ruling.
	ClosingFiled ClosingState = "filed"
	// ClosingAwaited: none filed, and the party has sat through no sitting opened since the docketing
	// (before the ruling, where there is one). Read after the run it never sat after the docketing:
	// nothing it could have filed was refused it, and nothing is short.
	ClosingAwaited ClosingState = "awaited"
	// ClosingMissing: none filed, and the party sat through a sitting opened after the docketing —
	// before the ruling, where there is one — and filed none.
	ClosingMissing ClosingState = "missing"
)

// ClosingDuty is one party's closing on one docketing.
type ClosingDuty struct {
	GapID string
	// Docketing is the docketing's id; Ruled whether the bench has ruled it. Proposal is the proposal
	// in its minter's window a row of no docketing yet is owed for ("" on a docketing's row).
	Docketing string
	Proposal  string
	Ruled     bool
	Party     string
	State     ClosingState
	// NotOwedWhy is the exception that holds, for ClosingNotOwed; "" otherwise.
	NotOwedWhy string
	// filed is where the docketing's span opens — its row, or for a PROPOSAL docketing the proposal's
	// filing — and ruled its ruling's place, or the place of the act that ended it unruled (0 while
	// it stands).
	filed, ruled int64
}

// Why a closing is not owed.
const (
	closingGapClosed     = "the gap closed after it was docketed, so the dispute it would argue is over"
	closingEndedUnruled  = "an act after the docketing ended it with no ruling — a party's concession, an amend of the gap, or the bench's for-raiser application or the author's accept on a gap about it — so no closing is owed on it; a later docketing of the gap owes its own"
	closingMinterNoLens  = "the gap's minter is no lens the cast seats, so there is no minting party"
	closingGradeMovement = "the docketing is for grade movement, which states no party's position: the bench keeps or restores the moved grades"
)

// closingPartiesOf is the raiser a gap's docketing owes a closing from: its minter where the cast seats
// it as a lens. ok is false for a minter that is not one. The other party is the subject's author
// (authorOf).
func closingPartiesOf(cast []string, minter string) (lens string, ok bool) {
	if seatclass.RoleOfSeat(minter) == "lens" && slices.Contains(cast, minter) {
		return minter, true
	}
	return "", false
}

// IsClosingParty reports whether seatID is a party to the dispute on a gap minter
// minted about a subject author wrote (authorOf): the minter itself, or the author — the seats the
// write path admits a closing from.
func IsClosingParty(seatID, minter, author string) bool {
	return seatID == author || (seatID == minter && seatclass.RoleOfSeat(seatID) == "lens")
}

// ClosingDuties is one row per party per docketing on the run's record, in the docketings' order,
// read off the whole stream and the sittings not sat through on one snapshot: the reading capture
// audits after the run.
func ClosingDuties(run Run) ([]ClosingDuty, error) {
	var evs []*Event
	var win WindowIndex
	var unsat notSatThrough
	if err := readSnapshot(run, func(q recordsql.Querier) error {
		var err error
		if evs, win, err = eventsAt(q); err != nil {
			return err
		}
		unsat, err = notSatThroughAt(q)
		return err
	}); err != nil {
		return nil, err
	}
	ids := win.IDs(evs)
	return closingDutiesOf(closingReadsOf(evs, ids, win, unsat), closingSpansOf(evs, ids, win)), nil
}

// closingReads is what every closing duty is read against: the cast, each gap's minter and its
// subject's author, where each gap first closed, the closings filed, and the sittings each seat sat
// through.
type closingReads struct {
	cast     []string
	minters  map[string]string
	author   func(gap string) string
	closedAt map[string]int64
	closings []closingFiled
	through  map[string][]int64
}

type closingFiled struct {
	seat, gap string
	at        int64
}

// closingReadsOf reads closingReads off evs and its places ids. Of the stored sittings' answers it
// reads the sittings not sat through and no other, so it takes that set alone.
func closingReadsOf(evs []*Event, ids []int64, win WindowIndex, unsat notSatThrough) closingReads {
	r := closingReads{cast: castOfEvents(evs), minters: mintersOf(evs), author: authorsOn(evs), closedAt: map[string]int64{}}
	for i, e := range evs {
		body, _ := recordpb.Body(e)
		switch b := body.(type) {
		case *recordpb.Close:
			if _, seen := r.closedAt[b.GetGapId()]; !seen {
				r.closedAt[b.GetGapId()] = ids[i]
			}
		case *recordpb.Closing:
			r.closings = append(r.closings, closingFiled{seat: e.GetSeatId(), gap: b.GetGapId(), at: ids[i]})
		}
	}
	_, openings := dispatchLedger(evs, ids, win)
	r.through = satThroughOf(unsat, openings).through
	return r
}

// dutiesOn is the closing rows of one span on gapID — from its opening place to end (0 while it
// stands) — for the docketing id (the gap's minter's row where the cast seats it, then its subject's
// author's). holds is whether the span holds a closing filed at a place (closingSpan.holds).
func (r closingReads) dutiesOn(gapID, docketing string, from, end int64, ruled bool, holds func(at int64) bool) []ClosingDuty {
	row := func(party string) ClosingDuty {
		d := ClosingDuty{GapID: gapID, Docketing: docketing, Ruled: ruled, Party: party, filed: from, ruled: end}
		for _, c := range r.closings {
			if c.seat == party && c.gap == gapID && holds(c.at) {
				d.State = ClosingFiled
				return d
			}
		}
		// The Close that ended the docketing unruled is the span's end, and owes nothing after it.
		if at, closed := r.closedAt[gapID]; closed && at > from && (end == 0 || at <= end) {
			d.State, d.NotOwedWhy = ClosingNotOwed, closingGapClosed
			return d
		}
		// A SPAN ENDED WITH NO RULING by any other act — the raiser's accept of the proposal, the
		// author's accept of the raiser's statement, an amend of the gap, the bench's for-raiser
		// application or the author's accept on a gap about it — owes nothing after it either.
		if end != 0 && !ruled {
			d.State, d.NotOwedWhy = ClosingNotOwed, closingEndedUnruled
			return d
		}
		d.State = ClosingAwaited
		if o, sat := firstAfter(r.through[party], from); sat && (end == 0 || o < end) {
			d.State = ClosingMissing
		}
		return d
	}
	var out []ClosingDuty
	if lens, ok := closingPartiesOf(r.cast, r.minters[gapID]); ok {
		out = append(out, row(lens))
	} else {
		out = append(out, ClosingDuty{GapID: gapID, Docketing: docketing, Ruled: ruled, Party: r.minters[gapID],
			State: ClosingNotOwed, NotOwedWhy: closingMinterNoLens, filed: from, ruled: end})
	}
	return append(out, row(r.author(gapID)))
}

// closingSpan is one docketing's span on its gap, or a proposal's in its minter's window: where it
// opens — the docketing's row, or for a PROPOSAL docketing the proposal's filing (L30), and for a
// proposal of no docketing yet its filing — and where it ends, its ruling's place or the act that
// ended it unruled (0 while it stands). Docketing is "" on a proposal's span, and Proposal "" on a
// docketing's.
type closingSpan struct {
	gapID, docketing, proposal string
	cause                      recordpb.DocketingCause
	from, end                  int64
	ruled                      bool
}

// closingSpansOf is every span a closing answers, read off evs and its places ids: each docketing's,
// in the docketings' order, then each proposal's standing in its minter's window with no docketing
// yet — one its minter accepted was answered with no docketing, and opens none.
func closingSpansOf(evs []*Event, ids []int64, win WindowIndex) []closingSpan {
	filed := map[string]int64{}
	for _, m := range motionsAt(evs, ids, win) {
		if m != nil && m.Subject == "docket" {
			filed[m.ID] = m.filed
		}
	}
	var out []closingSpan
	docketed := map[string]bool{} // the proposals a docketing holds
	for _, d := range docketingsAt(evs, ids) {
		from := d.at
		if f, ok := filed[d.MotionID]; ok && d.MotionID != "" {
			from = f
			docketed[d.MotionID] = true
		}
		out = append(out, closingSpan{gapID: d.GapID, docketing: d.ID, cause: d.Cause, from: from, end: d.spanEnd(), ruled: d.Ruled()})
	}
	_, ended := proposalStates(evs, ids, win)
	for _, m := range motionsAt(evs, ids, win) {
		if m == nil || m.Subject != "docket" || m.Ruled() || docketed[m.ID] || ended[m.ID] {
			continue
		}
		out = append(out, closingSpan{gapID: m.GapID, proposal: m.ID, from: m.filed})
	}
	return out
}

// WHICH SPAN HOLDS A PARTY'S CLOSING ON A GAP is the one selector every reader of the closing over
// the stream asks: its duties (closingDutiesOf), the docketing's positions (positionsOf) and the
// refusal of a second (restatedClosing). Each party states its position once per docketing (§III.B4,
// "its side does not restate"). A closing filed at a place answers the span standing on its gap there
// (closingSpansOf): one docketing stands on a gap (requireDocketingShape), no proposal is filed while
// one does (L38), and none is docketed but its own while a proposal stands (L28), so at most one span
// stands on a gap at any place. A reader of the record's tables asks the gap view for the same span
// (standingOnGap).
//
// holds reports whether sp holds a closing on its gap filed at place at: filed while sp stands, after
// it opens and before it ends.
func (sp closingSpan) holds(at int64) bool {
	return sp.from < at && (sp.end == 0 || at < sp.end)
}

// standingSpan is the span of spans (closingSpansOf's) a closing on gapID filed now answers: the one
// standing on it; false for none.
func standingSpan(spans []closingSpan, gapID string) (closingSpan, bool) {
	for _, sp := range spans {
		if sp.gapID == gapID && sp.end == 0 {
			return sp, true
		}
	}
	return closingSpan{}, false
}

// holdsOf is holds asked of the span of docketing among spans, or where docketing is "" of
// proposal's in its minter's window; it holds nothing where there is no such span.
func holdsOf(spans []closingSpan, docketing, proposal string) func(at int64) bool {
	for _, sp := range spans {
		if sp.docketing == docketing && (docketing != "" || sp.proposal == proposal) {
			return sp.holds
		}
	}
	return func(int64) bool { return false }
}

// closingDutiesOf is ClosingDuties over the closing reads r and the spans (closingReadsOf's and
// closingSpansOf's of one stream): per docketing, its span from its row — for a PROPOSAL docketing
// from the proposal's filing (L30) — to its ruling, or to the act that ended it unruled.
func closingDutiesOf(r closingReads, spans []closingSpan) []ClosingDuty {
	var out []ClosingDuty
	for _, sp := range spans {
		duties := r.dutiesOn(sp.gapID, sp.docketing, sp.from, sp.end, sp.ruled, sp.holds)
		// A PROPOSAL IN ITS MINTER'S WINDOW OWES THE CLOSINGS ITS DOCKETING WILL: that docketing's span
		// opens at the filing (L30), so the window sitting is the closing sitting.
		for i := range duties {
			duties[i].Proposal = sp.proposal
		}
		// GRADE MOVEMENT STATES NO PARTY'S POSITION: the bench keeps the moved grades or restores them,
		// on the record's grades alone, so neither party owes a closing on it.
		if sp.cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
			for i := range duties {
				duties[i].State, duties[i].NotOwedWhy = ClosingNotOwed, closingGradeMovement
			}
		}
		out = append(out, duties...)
	}
	return out
}

// standingClosingDuties is the duties of each gap's standing docketing: one docketing stands per gap,
// and one ended — ruled, or unruled by a Close of its gap, a party's concession, an amend of the gap,
// or the bench's for-raiser application or the author's accept on a gap about it — owes nothing more.
func standingClosingDuties(duties []ClosingDuty) []ClosingDuty {
	var out []ClosingDuty
	for _, d := range duties {
		if !d.Ruled && d.ruled == 0 {
			out = append(out, d)
		}
	}
	return out
}

// closingBlockersOf is the gate list's closing arm: each party's closing an open gap's standing
// docketing still lacks — awaited or missing — owned by the party.
func closingBlockersOf(evs []*Event, ids []int64, win WindowIndex, sa sittingAnswers, gaps []blockerGap) []Blocker {
	open := openSet(gaps)
	var out []Blocker
	for _, d := range standingClosingDuties(closingDutiesOf(closingReadsOf(evs, ids, win, sa.unsat), closingSpansOf(evs, ids, win))) {
		if !open[d.GapID] || (d.State != ClosingAwaited && d.State != ClosingMissing) {
			continue
		}
		before := "docketing " + d.Docketing
		if d.Docketing == "" {
			before = "proposal " + d.Proposal + " in its minter's window"
		}
		out = append(out, Blocker{Kind: BlockerClosingOwed, Subject: d.GapID, Owner: d.Party, Detail: before, About: d.GapID, since: d.filed,
			awaited: d.State == ClosingAwaited})
	}
	return out
}

// owedBlockersOf is the blockers a seat owes by an act of its own beyond the gaps' own: the stream's
// arms (eventBlockersOf, the reading debts among them, read off found), the closings owed
// (closingBlockersOf), the inquiries' (inquiryBlockersOf), which read the open gaps for the wanting
// ones, and the question's (partBlockersOf), off parts — the question_part_state view's rows on the
// same snapshot. A lens owes each one it owns (lensOwesOf).
func owedBlockersOf(evs []*Event, ids []int64, win WindowIndex, sa sittingAnswers, gaps []blockerGap, found []locatedReading, parts []QuestionPartRow) []Blocker {
	out := append(eventBlockersOf(evs, ids, win, sa, openSet(gaps), found), closingBlockersOf(evs, ids, win, sa, gaps)...)
	out = append(out, inquiryBlockersOf(evs, ids, win, gaps)...)
	return append(out, partBlockersOf(castOfEvents(evs) != nil, parts)...)
}
