package record

import (
	"database/sql"
	"fmt"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// A DOCKETING PUTS A GAP BEFORE THE BENCH (#1695, §III.B13). The tool writes one — at impasse, for the
// board's grade movement, or for a proposal its minter did not accept in its window — and no verb
// does. The bench's ruling names it (DocketRuling.docketing_id), once; a non-carry Close of the gap
// written after it ends it unanswered. A docketing holds a proposal exactly when its cause is PROPOSAL.
//
// TWO STATEMENTS OF ONE RULE: gap_state.standing_docketing (recordsql.GapRefreshViewDDL) and
// docketingsAt below. Every duty reader of a standing docketing reads one of them, and
// TestTheStoredDocketingIsTheFold holds the two level after every step.

// Docketing is one docketing after replay: the gap before the bench, why, the proposal it holds, and
// how it ended.
type Docketing struct {
	ID       string
	GapID    string
	Cause    recordpb.DocketingCause
	MotionID string // the proposal a PROPOSAL docketing holds; "" for every other cause
	Basis    string

	// Ruling is the bench's ruling naming the docketing, nil until ruled; RulingSeat its seat.
	Ruling     *recordpb.MotionRule
	RulingSeat string

	// at, ruled and ended are places on the stream (seq, or the stream position where none is given):
	// the docketing's row, its ruling's, and the act written after it that ended it unruled (zero for
	// none); endedBy is that act's kind and endedVia the gap about the docketing's gap it answered,
	// where it is an application or an accept on one.
	at, ruled, ended int64
	endedBy          DocketingEnd
	endedVia         string
}

// DocketingEnd is the kind of act that ended a docketing unruled (concessions).
type DocketingEnd int

const (
	// EndNone: ruled, or standing.
	EndNone DocketingEnd = iota
	// EndClose: a non-carry Close of its gap.
	EndClose
	// EndProposalAccepted: the raiser's accept of the proposal the docketing holds (Regrade.accepts).
	EndProposalAccepted
	// EndStatementAccepted: the author's accept of the raiser's statement on its gap, by an act
	// answering the gap with accepted.
	EndStatementAccepted
	// EndAmend: an amend of its gap that applies no statement on a gap about it.
	EndAmend
	// EndBenchApplied: the bench's for-raiser application on a gap about its gap — its ruling, or the
	// amend its ruling's transaction writes first.
	EndBenchApplied
	// EndAuthorTook: the author's accept on a gap about its gap — its regrade, or the amend it writes
	// first.
	EndAuthorTook
)

// EndedBy is the kind of act that ended the docketing unruled, EndNone where it is ruled or stands,
// and via the gap about its gap the act answered, for EndBenchApplied and EndAuthorTook.
func (d *Docketing) EndedBy() (by DocketingEnd, via string) {
	if d.Ruling != nil || d.ended == 0 {
		return EndNone, ""
	}
	return d.endedBy, d.endedVia
}

// Ruled reports whether the bench has ruled the docketing.
func (d *Docketing) Ruled() bool { return d.Ruling != nil }

// Standing reports whether the docketing is before the bench: unruled, and no Close of its gap ended
// it.
func (d *Docketing) Standing() bool { return d.Ruling == nil && d.ended == 0 }

// spanEnd is where the docketing's span ends: its ruling's place, else the act that ended it unruled,
// zero while it stands. Every reader of a party's statement on it — its closings owed
// (closingSpansOf) and its positions (positionsOf) — reads nothing at or after it.
func (d *Docketing) spanEnd() int64 {
	if d.ruled != 0 {
		return d.ruled
	}
	return d.ended
}

// Word is the ruling's word (rulingWord): its closing word, else its side or grade answer; "" unruled.
func (d *Docketing) Word() string {
	if d.Ruling == nil {
		return ""
	}
	return rulingWord(d.Ruling)
}

// appliesProposal reports whether the ruling sided with the proposal the docketing holds: the
// author's, whose statement is the proposal's act.
func (d *Docketing) appliesProposal() bool {
	return d.MotionID != "" && d.Docket().GetSidedWith() == recordpb.SidedWith_SIDED_WITH_AUTHOR
}

// movesGap reports whether the ruling's transaction moved its gap: a closing word or a remand, the
// restored grades, or the act of the proposal it sided with. A ruling for the side whose position is
// the gap as it stands, and grades kept, move nothing.
func (d *Docketing) movesGap() bool {
	r := d.Docket()
	if r == nil {
		return false
	}
	return r.Disposition != nil || r.GetMovedGrades() == recordpb.MovedGrades_MOVED_GRADES_RESTORED || d.appliesProposal()
}

// Docket is the ruling's docket arm, nil unruled.
func (d *Docketing) Docket() *recordpb.DocketRuling { return d.Ruling.GetDocket() }

// DocketingsOf is docketingsAt over the events themselves, places by stream position.
func DocketingsOf(evs []*Event) []*Docketing { return docketingsAt(evs, nil) }

// concession is what one act ends with no ruling (recordsql.concededSQL's twin): the docketing and
// the proposal standing on gap, ended by the gap's non-carry close, the author's act answering it with
// accepted, or an amend of it (which ends no grade-movement docketing); and the docketing holding
// motion, which the raiser's act takes (accepts). amend is an amend of gap; applied is a raiser's
// statement on a gap about gap taken — the bench's for-raiser application (recordsql.benchAppliedAtSQL)
// or the author's accept (recordsql.authorTookAtSQL) — which ends what stands on gap as the amend does,
// grade movement excepted, whatever acts it writes (one end rule, picked 2026-12-09). An application
// restates no demand of its own: the readers that floor at an amend (statementAt, amendEndPlaces) read
// the amend it writes, where it writes one.
type concession struct {
	gap, motion    string
	amend, applied bool
	// by is the act's kind, and via the gap about gap it answered, for an application or an accept on one.
	by  DocketingEnd
	via string
}

// concessions reads each act's concession off the stream, in order: f is called with the act's place
// in evs and what it ends. The author of a gap's subject is authorOf's, read off the stream's mints.
func concessions(evs []*Event, f func(i int, c concession)) {
	// A gap is minted before any act on it, so the authors read off the whole stream are the ones in
	// force at each act.
	authorSeat := authorsOn(evs)
	authorAccept := func(e *Event, answers string, accepted bool) bool {
		return accepted && answers != "" && e.GetSeatId() == authorSeat(answers)
	}
	// aboutGap is the gap each gap about a gap is about; docketed is each docketing's gap. Both are
	// written before any ruling that reads them.
	aboutGap, docketed := map[string]string{}, map[string]string{}
	for i, e := range evs {
		body, ok := recordpb.Body(e)
		if !ok {
			continue
		}
		switch b := body.(type) {
		case *recordpb.Mint:
			if b.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_GAP && b.GetGapId() != "" {
				if _, seen := aboutGap[b.GetGapId()]; !seen {
					aboutGap[b.GetGapId()] = b.GetAboutRef()
				}
			}
		case *recordpb.Docketing:
			if _, seen := docketed[b.GetDocketingId()]; !seen {
				docketed[b.GetDocketingId()] = b.GetGapId()
			}
		case *recordpb.MotionRule:
			// THE BENCH'S APPLICATION ON A GAP ABOUT G′: a ruling for the raiser in the text side's cell
			// (its word repaired) ends what stands on G′, as an amend of G′ does.
			r := b.GetDocket()
			if r.GetSidedWith() == recordpb.SidedWith_SIDED_WITH_RAISER && r.GetDisposition() == recordpb.Disposition_DISPOSITION_REPAIRED {
				if g2 := docketed[r.GetDocketingId()]; aboutGap[g2] != "" {
					f(i, concession{gap: aboutGap[g2], applied: true, by: EndBenchApplied, via: g2})
				}
			}
		case *recordpb.Close:
			if b.GetCarriedFrom() == "" {
				f(i, concession{gap: b.GetGapId(), by: EndClose})
			}
		case *recordpb.Regrade:
			if b.GetAccepts() != "" {
				f(i, concession{motion: b.GetAccepts(), by: EndProposalAccepted})
			}
			if authorAccept(e, b.GetAnswers(), b.GetAccepted()) {
				f(i, concession{gap: b.GetAnswers(), by: EndStatementAccepted})
			}
			// THE AUTHOR'S ACCEPT OF A STATEMENT ON A GAP ABOUT G′ ends what stands on G′, whatever it
			// writes: its regrade of G′ here, by G′'s minter (authorSeat of the answered gap), answering a gap
			// about G′ — the gap the regrade's row names, as recordsql.authorTookAtSQL keys it; its amend,
			// written first where it writes both, through the amend arm.
			if about := aboutGap[b.GetAnswers()]; about != "" && about == b.GetGapId() && b.GetAccepted() && e.GetSeatId() == authorSeat(b.GetAnswers()) {
				f(i, concession{gap: about, applied: true, by: EndAuthorTook, via: b.GetAnswers()})
			}
		case *recordpb.Amend:
			// AN AMEND THAT APPLIES A STATEMENT ON A GAP ABOUT ITS GAP is named for the act it is
			// written in: the author's accept (accepted, by the answered gap's author), or the bench's
			// application (written in its ruling's transaction, before the ruling).
			c := concession{gap: b.GetGapId(), amend: true, by: EndAmend}
			if g2 := b.GetAnswers(); g2 != "" && aboutGap[g2] == b.GetGapId() {
				switch {
				case b.GetAccepted() && e.GetSeatId() == authorSeat(g2):
					c.by, c.via = EndAuthorTook, g2
				case seatclass.RoleOfSeat(e.GetSeatId()) == "bench":
					c.by, c.via = EndBenchApplied, g2
				}
			}
			f(i, c)
			if authorAccept(e, b.GetAnswers(), b.GetAccepted()) {
				f(i, concession{gap: b.GetAnswers(), by: EndStatementAccepted})
			}
		case *recordpb.BlueEdit:
			if authorAccept(e, b.GetAnswers(), b.GetAccepted()) {
				f(i, concession{gap: b.GetAnswers(), by: EndStatementAccepted})
			}
		case *recordpb.Retire:
			if authorAccept(e, b.GetAnswers(), b.GetAccepted()) {
				f(i, concession{gap: b.GetAnswers(), by: EndStatementAccepted})
			}
		}
	}
}

// docketingsAt is every docketing on the stream, in the order written, with the bench's ruling naming
// each and the act that ended each unruled. seq is evs's places (events.id), aligned with it; nil
// places by stream position. A ruling names its docketing by id (one per docketing: the column is
// UNIQUE), so the first is the one that stands. An act ends a docketing when it is written after the
// docketing's row (concessions): a party's concession; a Close of its gap when it is no carry (L42: a
// carry restates an earlier epoch's closure and answers nothing); and, but at grade movement, whose
// question is the grades, an amend of its gap, the bench's for-raiser application on a gap about it,
// or the author's accept on a gap about it.
func docketingsAt(evs []*Event, seq []int64) []*Docketing {
	byID := map[string]*Docketing{}
	var order []*Docketing
	byGap := map[string][]*Docketing{}
	byMotion := map[string][]*Docketing{}
	place := func(i int) int64 {
		if seq != nil {
			return seq[i]
		}
		return int64(i + 1)
	}
	for i, e := range evs {
		body, ok := recordpb.Body(e)
		if !ok {
			continue
		}
		switch b := body.(type) {
		case *recordpb.Docketing:
			if b.GetDocketingId() == "" || byID[b.GetDocketingId()] != nil {
				continue
			}
			d := &Docketing{ID: b.GetDocketingId(), GapID: b.GetGapId(), Cause: b.GetCause(), MotionID: b.GetMotionId(),
				Basis: b.GetBasis(), at: place(i)}
			byID[d.ID] = d
			order = append(order, d)
			byGap[d.GapID] = append(byGap[d.GapID], d)
			if d.MotionID != "" {
				byMotion[d.MotionID] = append(byMotion[d.MotionID], d)
			}
		case *recordpb.MotionRule:
			id := b.GetDocket().GetDocketingId()
			if d := byID[id]; d != nil && d.Ruling == nil {
				d.Ruling, d.RulingSeat, d.ruled = b, e.GetSeatId(), place(i)
			}
		}
	}
	concessions(evs, func(i int, c concession) {
		at := place(i)
		end := func(ds []*Docketing) {
			for _, d := range ds {
				if (d.Ruling == nil || d.ruled > at) && d.ended == 0 && d.at < at &&
					!((c.amend || c.applied) && d.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT) {
					d.ended, d.endedBy, d.endedVia = at, c.by, c.via
				}
			}
		}
		if c.gap != "" {
			end(byGap[c.gap])
		}
		if c.motion != "" {
			end(byMotion[c.motion])
		}
	})
	return order
}

// standingDocketings is each gap's standing docketing (Docketing.Standing): the newest, where a gap
// holds more than one — gap_state.standing_docketing's rule.
func standingDocketings(ds []*Docketing) map[string]*Docketing {
	out := map[string]*Docketing{}
	for _, d := range ds {
		if d.Standing() {
			out[d.GapID] = d
		}
	}
	return out
}

// proposalStates is, per proposal (a docket motion) on the stream: held, where a standing docketing
// holds it — the docketed arm's, not its own; and ended, where a non-carry Close of its gap was written
// after its filing — answered by nobody, holding nothing (gap_state.unruled_docket_filed's rule). ids is
// evs's places, aligned with it.
func proposalStates(evs []*Event, ids []int64, win WindowIndex) (held, ended map[string]bool) {
	held, ended = map[string]bool{}, map[string]bool{}
	for _, d := range docketingsAt(evs, ids) {
		if d.MotionID != "" && d.Standing() {
			held[d.MotionID] = true
		}
	}
	byGap, byMotion := map[string][]int64{}, map[string][]int64{}
	concessions(evs, func(i int, c concession) {
		byGap[c.gap] = append(byGap[c.gap], ids[i])
		byMotion[c.motion] = append(byMotion[c.motion], ids[i])
	})
	for _, m := range motionsAt(evs, ids, win) {
		if m == nil || m.Subject != "docket" {
			continue
		}
		for _, at := range append(byGap[m.GapID], byMotion[m.ID]...) {
			if at > m.filed {
				ended[m.ID] = true
			}
		}
	}
	return held, ended
}

// docketStandingProposals writes Docketing{PROPOSAL} for each proposal standing with no docketing holding
// it (L29), through the write path's validation, as seatID — the bench's register at the terminal
// sitting or the assembly, where no plan follows to end the proposal's window.
func docketStandingProposals(tx *sql.Tx, files runFiles, seatID string) error {
	evs, win, err := eventsAt(tx)
	if err != nil {
		return err
	}
	ids := win.IDs(evs)
	held, ended := proposalStates(evs, ids, win)
	minters := mintersOf(evs)
	for _, m := range motionsAt(evs, ids, win) {
		if m == nil || m.Subject != "docket" || m.Ruled() || held[m.ID] || ended[m.ID] {
			continue
		}
		body := &recordpb.Docketing{
			DocketingId: proto.String(NewID("docketing")),
			GapId:       proto.String(m.GapID),
			Cause:       recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL.Enum(),
			MotionId:    proto.String(m.ID),
			Basis:       proto.String(proposalBasis(m, m.GapID, minters[m.GapID])),
		}
		ev := &Event{}
		typ, err := recordpb.SetBody(ev, body)
		if err != nil {
			return err
		}
		if _, err := writeIn(tx, ev, seatID, typ, body, func(*sql.Tx) error {
			return validateAct(writeView{q: tx, files: files}, seatID, typ, body)
		}, stamp); err != nil {
			return fmt.Errorf("docketing proposal %s at the exit: %w", m.ID, err)
		}
	}
	return nil
}

// DocketRulingGap is the gap of a docket ruling: its docketing's gap where it names one (every bench
// ruling), else the gap its motion's filing names. ONE FUNCTION for every
// reader of a docket ruling's gap — the views, the report, capture — over the
// stream the caller holds; a stream without the DOCKETING and MOTION events resolves every ruling to
// "", so every caller's typed read asks for both alongside MOTION_RULE.
func DocketRulingGap(evs []*Event) func(*recordpb.MotionRule) string {
	byMotion, byDocketing := map[string]string{}, map[string]string{}
	for _, e := range evs {
		body, ok := recordpb.Body(e)
		if !ok {
			continue
		}
		switch b := body.(type) {
		case *recordpb.Motion:
			if d, isDocket := b.GetFiling().(*recordpb.Motion_Docket); isDocket && b.GetMotionId() != "" {
				byMotion[b.GetMotionId()] = d.Docket.GetGapId()
			}
		case *recordpb.Docketing:
			if b.GetDocketingId() != "" {
				byDocketing[b.GetDocketingId()] = b.GetGapId()
			}
		}
	}
	return func(r *recordpb.MotionRule) string {
		if id := r.GetDocket().GetDocketingId(); id != "" {
			return byDocketing[id]
		}
		return byMotion[r.GetMotionId()]
	}
}

// docketingRow is a docketing as the write checks read it.
type docketingRow struct {
	ID, GapID, MotionID string
	Cause               recordpb.DocketingCause
	EventID             int64
}

// docketingAt is the docketing id on q's record.
func docketingAt(q recordsql.Querier, id string) (docketingRow, bool, error) {
	var r docketingRow
	var cause string
	var motion sql.NullString
	found, err := queryRowAt(q, []any{&r.EventID, &r.GapID, &cause, &motion},
		`SELECT "event_id", "gap_id", "cause", "motion_id" FROM "docketing" WHERE "docketing_id" = ?`, id)
	if err != nil || !found {
		return r, found, err
	}
	r.ID, r.MotionID = id, motion.String
	if vd, ok := recordpb.BySpelling(recordpb.DocketingCause(0).Descriptor(), cause); ok {
		r.Cause = recordpb.DocketingCause(vd.Number())
	}
	return r, true, nil
}

// standingOnGap is the gap's standing docketing and standing proposal, as gap_state holds them ("" for
// none): one docketing stands on a gap (requireDocketingShape), so it is the span a closing filed now
// answers (standingSpan's), and every reader of the record's tables asks here.
func standingOnGap(q recordsql.Querier, gapID string) (docketing, proposal string, err error) {
	var d, p sql.NullString
	if _, err := queryRowAt(q, []any{&d, &p},
		`SELECT "standing_docketing", "unruled_docket_motion" FROM "gap_state" WHERE "gap_id" = ?`, gapID); err != nil {
		return "", "", err
	}
	return d.String, p.String, nil
}

// standingDocketing is the one docketing standing on gapID (standingOnGap), its row; found is false
// where none stands.
func standingDocketing(q recordsql.Querier, gapID string) (k docketingRow, found bool, err error) {
	id, _, err := standingOnGap(q, gapID)
	if err != nil || id == "" {
		return docketingRow{}, false, err
	}
	return docketingAt(q, id)
}

// requireDocketingShape is validate's arm for a Docketing: a docketing is written by the tool, and by
// no verb, and the arm refuses a row the dispatch would not write, whichever writer wrote it. The
// gap is a gap. A PROPOSAL docketing holds the proposal standing on it, and the CHECK holds cause
// and proposal together; the refusal here is the one in words. ONE DOCKETING STANDS ON A GAP: a
// docketing on a gap where one stands, of any cause, is refused naming the standing one — the bench
// answers that one first, and the dispatch routes the gap to the bench while it stands (routeOf). No
// proposal stands on the gap of any other docketing (L28: a proposal in its minter's window outranks
// impasse and grade movement).
func requireDocketingShape(q recordsql.Querier, d *recordpb.Docketing) error {
	if err := requireGap(q, d.GetGapId(), "gap_id"); err != nil {
		return err
	}
	proposalCause := d.GetCause() == recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL
	if proposalCause != (d.GetMotionId() != "") {
		return fmt.Errorf("a docketing holds a proposal exactly when its cause is the proposal its raiser did not accept: cause %s with motion %q", recordpb.Word(d.GetCause()), d.GetMotionId())
	}
	standing, proposal, err := standingOnGap(q, d.GetGapId())
	if err != nil {
		return err
	}
	switch {
	case standing != "":
		return fmt.Errorf("docketing %s stands on %s, and one docketing stands on a gap: the %s waits until the bench answers %s or an act ends it", standing, d.GetGapId(), recordpb.Word(d.GetCause()), standing)
	case proposalCause && d.GetMotionId() != proposal:
		return fmt.Errorf("a proposal docketing on %s holds the proposal standing on it; motion %s is no docket motion standing unanswered on that gap", d.GetGapId(), d.GetMotionId())
	case !proposalCause && proposal != "":
		return fmt.Errorf("proposal %s stands on %s in its raiser's window, and it outranks the %s: the gap is docketed for the proposal once the window ends, and for nothing else while it stands", proposal, d.GetGapId(), recordpb.Word(d.GetCause()))
	}
	return nil
}

// docketingPair is the two sides a docketing's ruling may side with: the raiser's and the author's at
// impasse and on a proposal; none at grade movement, whose answer is a grade answer.
func docketingPair(q recordsql.Querier, k docketingRow) ([2]recordpb.SidedWith, error) {
	pair := [2]recordpb.SidedWith{recordpb.SidedWith_SIDED_WITH_RAISER, recordpb.SidedWith_SIDED_WITH_AUTHOR}
	if k.Cause != recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL {
		return pair, nil
	}
	if _, found, err := docketProposalAt(q, k.MotionID); err != nil || !found {
		return [2]recordpb.SidedWith{}, err
	}
	return pair, nil
}

// requireDocketAnswer is a docket ruling against what it answers (validate): the bench's alone, naming
// the docketing it answers, with exactly one of a side, a grade answer and a remand (the CHECK's rule,
// in words), from the docketing's pair.
func requireDocketAnswer(q recordsql.Querier, seatID string, r *recordpb.MotionRule) error {
	d := r.GetDocket()
	if d == nil {
		return nil
	}
	n := 0
	if d.SidedWith != nil {
		n++
	}
	if d.MovedGrades != nil {
		n++
	}
	if d.GetDisposition() == recordpb.Disposition_DISPOSITION_REMANDED {
		n++
	}
	if n != 1 {
		return feov.Errorf(feov.Validation, "a docket ruling answers with exactly one of a side of its docketing's pair, a grade answer (--keep or --restore) at grade movement, or a remand. Nothing was recorded")
	}
	if seatclass.RoleOfSeat(seatID) == "bench" {
		return requireBenchDocketAnswer(q, r)
	}
	// A DOCKET RULING IS THE BENCH'S. The raiser takes the author's proposal by its own act — the
	// regrade or close it proposes, carrying accepts — never by a ruling.
	return feov.Errorf(feov.RoleViolation,
		"a docket ruling is the bench's: a gap's raiser takes its author's proposal by its own act — the regrade or close the proposal states, accepting it — and a docketing is answered by the bench alone. Nothing was recorded")
}

// requireBenchDocketAnswer is the bench's docket ruling against its docketing: it names a docketing on
// the record, the proposal the docketing holds and no other, and an answer from the docketing's cause —
// a grade answer at grade movement and nowhere else, no side and no remand there (L40), a side of the
// docketing's pair elsewhere.
func requireBenchDocketAnswer(q recordsql.Querier, r *recordpb.MotionRule) error {
	d := r.GetDocket()
	if d.GetDocketingId() == "" {
		return feov.Errorf(feov.MissingField, "a bench docket ruling names the docketing it answers. Nothing was recorded")
	}
	k, found, err := docketingAt(q, d.GetDocketingId())
	if err != nil {
		return err
	}
	if !found {
		return feov.Errorf(feov.Validation, "names docketing %s, which no docketing on the record carries. Nothing was recorded", d.GetDocketingId())
	}
	// A DOCKETING IS RULED ONCE: its second answer is refused by the first-wins guard (requireUnanswered),
	// under the write lock, before this check is reached.
	if k.MotionID != r.GetMotionId() {
		if k.MotionID == "" {
			return feov.Errorf(feov.Validation, "docketing %s holds no proposal, so its ruling names no motion; it names %s. Nothing was recorded", k.ID, r.GetMotionId())
		}
		return feov.Errorf(feov.Validation, "docketing %s holds proposal %s, and its ruling names it. Nothing was recorded", k.ID, k.MotionID)
	}
	movement := k.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT
	switch {
	case movement && d.MovedGrades == nil:
		return feov.Errorf(feov.Validation, "docketing %s is the board's grade movement: its ruling keeps or restores the moved grades (--keep | --restore), and neither sides with a party nor remands. Nothing was recorded", k.ID)
	case !movement && d.MovedGrades != nil:
		return feov.Errorf(feov.Validation, "docketing %s is no grade movement: --keep and --restore answer a grade-movement docketing only. Nothing was recorded", k.ID)
	case d.SidedWith != nil:
		pair, err := docketingPair(q, k)
		if err != nil {
			return err
		}
		if s := d.GetSidedWith(); s != pair[0] && s != pair[1] {
			return feov.Errorf(feov.Validation, "docketing %s is between %s and %s, and its ruling sides with one of them (--for-%s | --for-%s), not %s. Nothing was recorded",
				k.ID, recordpb.Word(pair[0]), recordpb.Word(pair[1]), recordpb.Word(pair[0]), recordpb.Word(pair[1]), recordpb.Word(s))
		}
	}
	// THE ANSWER'S BYTES ARE ITS SIDE'S STATEMENT, and nothing the bench wrote of its own.
	return requireBenchAnswerApplied(q, r)
}

// docketRulingGapAt is the gap of the docketing a bench docket ruling answers on q's record
// (DocketRulingGap's rule for the bench); "" for none.
func docketRulingGapAt(q recordsql.Querier, r *recordpb.MotionRule) (string, error) {
	k, _, err := docketingAt(q, r.GetDocket().GetDocketingId())
	return k.GapID, err
}

// ClosingTakesText is closingTakesText asked of the run's record: whether the raiser's closing on gapID
// states a road or that it states none.
func ClosingTakesText(run Run, gapID string) (takes bool, err error) {
	err = readSnapshot(run, func(q recordsql.Querier) error {
		if noRecord(q) {
			return nil
		}
		takes, _, err = closingTakesText(q, gapID)
		return err
	})
	return takes, err
}

// closingTakesText reports whether the raiser's closing on gapID states text (L37, L49): the gap is open and
// about a sentence, a citation or a computation, and before the bench at impasse, or for a close
// its author proposed on it — standing in its raiser's window, or held by its docketing. On a
// regrade proposal the raiser's statement is the gap's grades, at grade movement the recorded grades; a gap
// about a section of blue's text takes the pair its heading's token locates (§III.B0 "Sections"), and a
// gap about an inquiry, the question or a part of it, or a section assembly composes — the inquiry
// kinds — has no road (§III.B0; F-T2 (a), #1942); a closed gap takes none (L46).
func closingTakesText(q recordsql.Querier, gapID string) (takes bool, aboutKind string, err error) {
	var open bool
	var about sql.NullString
	found, err := queryRowAt(q, []any{&open, &about}, `SELECT "open", "about_kind" FROM "gap" WHERE "gap_id" = ?`, gapID)
	if err != nil || !found || !open {
		return false, about.String, err
	}
	switch about.String {
	case recordpb.Word(recordpb.AboutKind_ABOUT_KIND_INQUIRY), recordpb.Word(recordpb.AboutKind_ABOUT_KIND_QUESTION):
		return false, about.String, nil
	case recordpb.Word(recordpb.AboutKind_ABOUT_KIND_SECTION):
		var ref sql.NullString
		if _, err := queryRowAt(q, []any{&ref}, `SELECT "about_ref" FROM "mint" WHERE "gap_id" = ?`, gapID); err != nil || composedSection(ref.String) {
			return false, about.String, err
		}
	}
	docketing, motion, err := standingOnGap(q, gapID)
	if err != nil {
		return false, about.String, err
	}
	if docketing != "" {
		k, _, err := docketingAt(q, docketing)
		if err != nil {
			return false, about.String, err
		}
		switch k.Cause {
		case recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE:
			return true, about.String, nil
		case recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT:
			return false, about.String, nil
		}
		motion = k.MotionID
	}
	if motion == "" {
		return false, about.String, nil
	}
	var act sql.NullString
	if _, err := queryRowAt(q, []any{&act}, `SELECT "act_case" FROM "motion" WHERE "motion_id" = ?`, motion); err != nil {
		return false, about.String, err
	}
	return act.String == "close", about.String, nil
}

// requireClosingStatement is validate's arm for what a closing states (§III.B14): the raiser's text, blue's
// word, each on its own side's closing and nowhere else. Blue's closing carries no road, and states a
// word only at an impasse docketing — one of the five words a for-author answer writes. The raiser's closing
// carries no word; where its docketing's question takes text (closingTakesText) it carries exactly one
// of a road — the pair, or the anchor's retire on a gap about a citation or computation — and
// no_text, so an omitted road is never recorded as a statement of none; elsewhere it carries none.
// Whether the pair plans on the report, and whether a standing estoppel row refuses it, is the closing
// verb's and the for-raiser answer's to ask.
func requireClosingStatement(q recordsql.Querier, seatID string, c *recordpb.Closing) error {
	pair := c.Location != nil || c.FixNew != nil
	road := pair || c.GetRetire()
	wording, grades := closingWording(c), closingGrades(c)
	author, _, err := authorOfGap(q, c.GetGapId())
	if err != nil {
		return err
	}
	if seatID == author {
		if road || c.GetNoText() || wording || grades {
			return feov.Errorf(feov.Validation, "the author's closing states its word, never the raiser's statement: --quote, --new, --retire, a wording, grades and --no-text are the raiser's closing's. Nothing was recorded")
		}
		if c.ClosureClass == nil {
			return nil
		}
		docketing, _, err := standingOnGap(q, c.GetGapId())
		if err != nil {
			return err
		}
		k, _, err := docketingAt(q, docketing)
		if err != nil {
			return err
		}
		if k.Cause != recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE {
			return feov.Errorf(feov.Validation, "--as states the author's word on a gap docketed at impasse, and %s is not: on a proposal the author's statement is the proposal, and at grade movement the recorded grades. Nothing was recorded", c.GetGapId())
		}
		return nil
	}
	if c.ClosureClass != nil {
		return feov.Errorf(feov.Validation, "a closing word is the author's statement, and you are %s's raiser: your closing states what the gap's subject should become — its text, or, on a gap about a gap, that gap's wording or grades. Nothing was recorded", c.GetGapId())
	}
	if pair && (c.Location == nil || c.FixNew == nil) {
		return feov.Errorf(feov.Validation, "--quote and --new are one road: the span of the report as it stands, ending at the gap's marker, and what it becomes. Pass both. Nothing was recorded")
	}
	takes, about, err := closingTakesText(q, c.GetGapId())
	if err != nil {
		return err
	}
	// ON A GAP ABOUT A GAP the raiser's statement is G′'s wording, its grades, or both (§III.B0's last
	// row): no pair or retire, since no report text is its subject.
	if about == recordpb.Word(recordpb.AboutKind_ABOUT_KIND_GAP) {
		return requireGapStatement(q, seatID, c, takes, road, wording, grades)
	}
	if wording || grades {
		return feov.Errorf(feov.Validation, "a wording or grades state what a gap about a gap should make of that gap, and %s is about %s. Nothing was recorded", c.GetGapId(), subjectWord(about))
	}
	n := 0
	for _, set := range []bool{pair, c.GetRetire(), c.GetNoText()} {
		if set {
			n++
		}
	}
	switch {
	case !takes && n > 0:
		return feov.Errorf(feov.Validation, "the raiser's closing on %s states no text: the question before the bench there takes none (a regrade, grade movement, a closed gap, or a gap about an inquiry, the question or a part of it, or a section assembly composes). Nothing was recorded", c.GetGapId())
	case takes && n != 1:
		return feov.Errorf(feov.Validation, "the raiser's closing on %s states its text: exactly one of a road — --quote with --new, or --retire on a gap about a citation or a computation — and --no-text, where every road it can state is refused. Nothing was recorded", c.GetGapId())
	case c.GetRetire() && about != recordpb.Word(recordpb.AboutKind_ABOUT_KIND_ANCHOR):
		return feov.Errorf(feov.Validation, "--retire retires the citation or computation a gap is about, and %s is about none. Nothing was recorded", c.GetGapId())
	}
	// A RETIRE ROAD IS HELD TO L6 AS ITS APPLICATION IS: the bench's retire for red, or blue's
	// `retire --accept`, of a citation a computation still in the report applies is refused, so a
	// statement of it would be a road no ruling and no concession can take.
	if c.GetRetire() {
		var kind, ref sql.NullString
		if _, err := queryRowAt(q, []any{&kind, &ref}, `SELECT "about_kind", "about_ref" FROM "mint" WHERE "gap_id" = ?`, c.GetGapId()); err != nil {
			return err
		}
		live, err := computationsApplying(q, ref.String, nil)
		if err != nil {
			return err
		}
		if len(live) > 0 {
			return feov.Errorf(feov.Conflict, "the raiser's closing on %s states the retire of citation %s, and computation %s, still in the report, applies its method: that retire is refused while it does (L6), so neither the bench's answer for the raiser nor the author's accept could take this road. "+
				"State a pair over the citation's sentence, or file --no-text where every road you can state is refused. Nothing was recorded", c.GetGapId(), ref.String, strings.Join(live, ", "))
		}
	}
	// THE ROAD IS ESTOPPED AS A RED MINT IS (L43): text red could not mint is never applied through the
	// bench.
	if pair {
		fam, err := familyAt(q)
		if err != nil {
			return err
		}
		return roadEstoppel(fam, fam.Events, c.GetGapId(), c.GetLocation())
	}
	return nil
}

// StandingOnGap is gap_state's standing proposal and standing docketing on gap g in run's record (""
// for none): the readers' twin a test holds the stream folds to.
func StandingOnGap(run Run, g string) (proposal, docketing string, err error) {
	err = readSnapshot(run, func(q recordsql.Querier) error {
		if noRecord(q) {
			return nil
		}
		docketing, proposal, err = standingOnGap(q, g)
		return err
	})
	return proposal, docketing, err
}

// RaiserRulingSince is raiserRulingSinceAt asked of the record the write lands on.
func (l *Landing) RaiserRulingSince(id string) (string, error) {
	return raiserRulingSinceAt(l.w.q, id)
}

// raiserRulingSinceAt is the latest docketing other than id ruled for its raiser since the statement
// stated on id stood on q's record — the earlier ruling in the docket order whose applied statement can
// have broken it — "" for none. The statement stands from its closing's row, which on a proposal's
// docketing can precede the docketing's own (a closing filed in the proposal's window), and from the
// docketing's row where no closing states one.
func raiserRulingSinceAt(q recordsql.Querier, id string) (string, error) {
	p, found, err := positionsAt(q, id)
	if err != nil || !found {
		return "", err
	}
	at := p.at
	if p.roadAt != 0 {
		at = p.roadAt
	}
	evs, win, err := eventsAt(q)
	if err != nil {
		return "", err
	}
	ds := docketingsAt(evs, win.IDs(evs))
	broke, latest := "", int64(0)
	for _, d := range ds {
		if d.ID != id && d.ruled > at && d.ruled > latest && d.Docket().GetSidedWith() == recordpb.SidedWith_SIDED_WITH_RAISER {
			broke, latest = d.ID, d.ruled
		}
	}
	return broke, nil
}

// closingWording reports whether c states a gap's wording (Closing.problem, required_fix,
// acceptance_check).
func closingWording(c *recordpb.Closing) bool {
	return c.Problem != nil || c.RequiredFix != nil || c.AcceptanceCheck != nil
}

// closingGrades reports whether c states a gap's grades on any axis.
func closingGrades(c *recordpb.Closing) bool {
	return c.Severity != nil || c.Likelihood != nil || c.Impact != nil || c.ComplexityCost != nil
}

// subjectWord is an about_kind word as a refusal names it: "a sentence" for none.
func subjectWord(about string) string {
	if about == "" {
		return "a sentence"
	}
	return article(about) + " " + about
}

// requireGapStatement is the raiser's closing on a gap G2 about a gap G′ (§III.B2, Closings): where the
// docketing's question takes a statement, exactly one of a statement — G′'s wording, its grades, or
// both — and --no-text; elsewhere none. A wording is checked for voice as an amend is, and a grade
// through the lock a ruling on G′ holds, as the raiser's own regrade of G′ would be: so a statement no
// ruling could apply is refused when stated.
func requireGapStatement(q recordsql.Querier, seatID string, c *recordpb.Closing, takes, road, wording, grades bool) error {
	g := c.GetGapId()
	if road {
		return feov.Errorf(feov.Validation, "%s is about a gap, whose statement is that gap's wording or grades: --quote, --new and --retire state report text, which it is not about. Nothing was recorded", g)
	}
	stated := wording || grades
	switch {
	case !takes && (stated || c.GetNoText()):
		return feov.Errorf(feov.Validation, "the raiser's closing on %s states nothing: the question before the bench there takes no statement (a regrade proposal, grade movement or a closed gap). Nothing was recorded", g)
	case takes && stated == c.GetNoText():
		return feov.Errorf(feov.Validation, "the raiser's closing on %s states its statement: exactly one of the wording and grades the gap it is about should carry, and --no-text. Nothing was recorded", g)
	case !stated:
		return nil
	}
	var under sql.NullString
	if _, err := queryRowAt(q, []any{&under}, `SELECT "about_ref" FROM "mint" WHERE "gap_id" = ?`, g); err != nil {
		return err
	}
	if err := refuseAmendReportVoice(&recordpb.Amend{Problem: c.Problem, RequiredFix: c.RequiredFix}); err != nil {
		return err
	}
	if err := requireWordingUndecided(q, &recordpb.Amend{GapId: proto.String(under.String),
		Problem: c.Problem, RequiredFix: c.RequiredFix, AcceptanceCheck: c.AcceptanceCheck}); err != nil {
		return err
	}
	if !grades {
		return nil
	}
	rg := &recordpb.Regrade{GapId: proto.String(under.String),
		Severity: c.Severity, Likelihood: c.Likelihood, Impact: c.Impact, ComplexityCost: c.ComplexityCost}
	if err := requireRegradeWithinBenchLock(writeView{q: q}, seatID, rg); err != nil {
		return err
	}
	axes, err := benchSetAxesAt(writeView{q: q})
	if err != nil {
		return err
	}
	return requireAxesUndecided(rg, axes[under.String])
}
