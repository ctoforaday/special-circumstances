package record

import (
	"cmp"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// A SITTING'S ENDS AND A SEAT'S DELIVERIES ARE ASKED OF THE STORED ROWS, ONE STATEMENT A QUESTION.
// The record keeps each sitting's ends (sitting_state) and each completed delivery (seat_delivery) at
// the write, by trigger; a reader asks the question it has — which sittings failed, how each sitting
// ended, which were not sat through, a lens's pin, how many deliveries it has had, whether an upheld
// position was heard — as a statement over those rows or the views that read them (agent_sitting,
// report_delivery), on the snapshot its events come off. No fold loads the rows to answer in Go, and
// none of these rules is stated here a second time: a statement names the stored column that holds
// the rule's answer.

// notSatThroughSQL is every sitting its seat did not sit through, with whether it is over — the seat
// opened a later one. A sitting whose opening names no agent is sat through (sitting_state), so each
// row here is an agent's.
const notSatThroughSQL = `SELECT "sitting_id", "next_opening" IS NOT NULL FROM "sitting_state" WHERE NOT "sat_through"`

// notSatThrough is the sittings not sat through, by opening: whether each is over. An opening it
// does not hold was sat through.
//
// ONE READ, COMPARED BY EVERY READER OF "DID THIS SEAT SIT THROUGH A SITTING SINCE" (satThroughOf):
// each of them asks it once per debt, and the set is the few sittings a run cut short, so the set is
// read once on the loader's snapshot and each debt's place is compared against it.
type notSatThrough map[int64]bool

// notSatThroughAt reads the sittings not sat through off q.
func notSatThroughAt(q recordsql.Querier) (notSatThrough, error) {
	out := notSatThrough{}
	if noRecord(q) {
		return out, nil
	}
	rows, err := q.Query(notSatThroughSQL)
	if err != nil {
		return nil, fmt.Errorf("asking which sittings were not sat through: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var opening int64
		var over bool
		if err := rows.Scan(&opening, &over); err != nil {
			return nil, fmt.Errorf("asking which sittings were not sat through: %w", err)
		}
		out[opening] = over
	}
	return out, rows.Err()
}

// hadDeliveriesSQL is how many complete deliveries a seat has had in sittings it sat through, counted
// to two: a lens is owed the whole report until it has had two (report_delivery's whole). A delivery
// outside any sitting counts as sat through (report_delivery's sat_through).
const hadDeliveriesSQL = `SELECT COUNT(*) FROM (SELECT 1 FROM "report_delivery" WHERE "seat_id" = ?1 AND "sat_through" LIMIT 2)`

// positionHeardSQL is whether seat ?1 has a complete delivery in a sitting it sat through that
// OPENED after event ?2 — an upheld position's ruling. A delivery that completes after the ruling in
// a sitting opened before it is not one, and neither is a delivery in no sitting: the lens audits
// its area on the ruling's direction in a sitting that began under it.
const positionHeardSQL = `SELECT EXISTS (SELECT 1 FROM "seat_delivery" d JOIN "sitting_state" s ON s."sitting_id" = d."sitting_id"
  WHERE d."seat_id" = ?1 AND d."sitting_id" > ?2 AND s."sat_through")`

// sittingAnswers is what the folds over the whole record take of the stored sittings and
// deliveries, each a statement asked on the loader's snapshot beside the stream (sittingAnswersAt).
type sittingAnswers struct {
	// unsat is the sittings not sat through (notSatThroughAt), which satThroughOf compares each
	// opening against.
	unsat notSatThrough
	// pins is each cast lens's pin (PinAt), 0 where it has had no delivery that sets one.
	pins map[string]int64
	// had is each cast lens's complete deliveries that count as sat through, counted to two
	// (hadDeliveriesSQL).
	had map[string]int
	// heard is each upheld position that names a lens (upheldLensPositions), by motion id: whether
	// that lens has had a delivery in a sitting it sat through that opened after the ruling
	// (positionHeardSQL).
	heard map[string]bool
}

// sittingAnswersAt reads the folds' answers off q: the sittings not sat through, each cast lens's
// pin and count of deliveries, and each upheld position's hearing. evs and win are the stream read
// on the same snapshot, which say who is cast and which positions the bench upheld.
func sittingAnswersAt(q recordsql.Querier, evs []*Event, win WindowIndex) (sittingAnswers, error) {
	sa := sittingAnswers{pins: map[string]int64{}, had: map[string]int{}, heard: map[string]bool{}}
	var err error
	if sa.unsat, err = notSatThroughAt(q); err != nil || noRecord(q) {
		return sa, err
	}
	for _, seat := range castOfEvents(evs) {
		if seatclass.RoleOfSeat(seat) != "lens" {
			continue
		}
		if sa.pins[seat], err = PinAt(q, seat); err != nil {
			return sa, err
		}
		var had int
		if err := q.QueryRow(hadDeliveriesSQL, seat).Scan(&had); err != nil {
			return sa, fmt.Errorf("asking how many deliveries %s has had: %w", seat, err)
		}
		sa.had[seat] = had
	}
	for _, m := range upheldLensPositions(evs, win.IDs(evs), win) {
		var heard bool
		if err := q.QueryRow(positionHeardSQL, m.Work.Lens, m.ruled).Scan(&heard); err != nil {
			return sa, fmt.Errorf("asking whether %s has had its audit under position %s: %w", m.Work.Lens, m.ID, err)
		}
		sa.heard[m.ID] = heard
	}
	return sa, nil
}

// pinBeforeSQL is a seat's pin over its deliveries before event ?2: pinSQL, bounded by the
// delivery's own place.
const pinBeforeSQL = pinSQL + ` AND "event_id" < ?2`

// lastReadAt is a lens's pin as its work view carries it, as of now, asked of q. It is NOT the
// fold's pin, which counts a delivery only once its sitting closes. The lens reads its work view in
// its current sitting, before and after its delivery completes, and the view answers as of the read:
// a complete delivery in this sitting is the kind served, never unchanged, which would tell a lens
// halfway through the audit just delivered to it that it has nothing to audit. D is the latest
// dispatch naming the seat (the one it sits for, or owes); this sitting is the latest it opened
// since D (lastAfter), and the pin before it is its pin over the deliveries that precede that opening
// (pinBeforeSQL): a delivery in a sitting that never closed moves none. evs and win are the stream
// on q's snapshot.
//
// THE HEAD IS THE REPORT'S AS OF THE READ (ReportHeadAt), not the one D was issued against: the
// report text is cut there (CutDelivery), the report-text item speaks of it, and the PASS gate holds
// a lens behind it. Read against D's head, a lens whose report moved after its dispatch was told it
// was unchanged beside report text owed up to the new head (#1986).
func lastReadAt(q recordsql.Querier, evs []*Event, win WindowIndex, seatID string) (LastReadJSON, error) {
	ds, openings := dispatchLedger(evs, win.IDs(evs), win)
	var cur *dispatchRow
	for i := len(ds) - 1; i >= 0; i-- {
		if ds[i].seat == seatID {
			cur = &ds[i]
			break
		}
	}
	if cur == nil {
		return LastReadJSON{Kind: "undispatched"}, nil
	}
	// THIS SITTING IS THE ONE THE LENS IS IN: the latest it opened since D, not the first (sittingFor,
	// which the readiness fold, the bench and the exchange count ask). A lens whose first sitting for
	// D ended without a close and is seated again is delivered the report in the sitting it is in, as
	// its report-text item and the delivery say; placed by the first, it read that delivery as no
	// read at all (#1985, ruled 2026-12-15).
	now, sitting := lastAfter(openings[seatID], cur.at)
	before := int64(math.MaxInt64)
	if sitting {
		before = now
	}
	head, err := ReportHeadAt(q)
	if err != nil {
		return LastReadJSON{}, err
	}
	ls := LastReadJSON{Head: head}
	if err := q.QueryRow(pinBeforeSQL, seatID, before).Scan(&ls.Pin); err != nil {
		return LastReadJSON{}, fmt.Errorf("asking %s's pin before its sitting: %w", seatID, err)
	}
	if sitting {
		var head int64
		switch err := q.QueryRow(deliveryThisSittingSQL, seatID, now).Scan(&head); {
		case errors.Is(err, sql.ErrNoRows):
		case err != nil:
			return LastReadJSON{}, fmt.Errorf("asking whether %s's sitting holds its delivery: %w", seatID, err)
		default:
			ls.Kind, ls.Pin = "served", head
		}
	}
	switch {
	case ls.Kind != "":
	case ls.Pin == 0:
		ls.Kind = "first"
	case ls.Pin < head:
		ls.Kind = "behind"
	default:
		ls.Kind = "unchanged"
	}
	return ls, nil
}

// servedRowSQL is the completed delivery report read ?1 records (report_delivery): the seat it
// reached, the head it was cut at, and for a lens whether it was the whole report.
const servedRowSQL = `SELECT "seat_id", "head", "whole" FROM "report_delivery" WHERE "event_id" = ?1`

// servedRowsAt is the debate view's served row for each report read in evs, by the read's event id,
// each asked of q by that id.
func servedRowsAt(q recordsql.Querier, evs []*Event, win WindowIndex) (map[int64]DebateServedJSON, error) {
	out := map[int64]DebateServedJSON{}
	for _, e := range evs {
		if e.GetType() != recordpb.EventType_EVENT_TYPE_REPORT_READ {
			continue
		}
		id := win.Of(e).ID
		var row DebateServedJSON
		var whole sql.NullBool
		if err := q.QueryRow(servedRowSQL, id).Scan(&row.SeatID, &row.Head, &whole); err != nil {
			return nil, fmt.Errorf("asking what report read %d delivered: %w", id, err)
		}
		row.Whole = whole.Bool
		out[id] = row
	}
	return out, nil
}

// headMovesAfterSQL is each event that moved the report head after event ?1. The view reads the
// events by type, so its reader restores record order.
const headMovesAfterSQL = `SELECT "event_id" FROM "head_move" WHERE "event_id" > ?1`

// failedSittingsSQL is every sitting that closed and was never admitted, in the order they opened. A
// sitting whose opening names no agent is never closed, so each row carries its agent.
const failedSittingsSQL = `SELECT "sitting_id", "seat_id", "sitting", "epoch", "agent_id" FROM "sitting_state"
  WHERE "closed" AND NOT "admitted" ORDER BY "sitting_id"`

// failedSittingsAt IS THE ONE ANSWER TO "DID THIS SITTING FAIL", asked of q: a sitting of a seat
// whose work arrives as items that closed and was never admitted (sitting_state's closed and
// admitted), in the order they opened.
//
// A SITTING NOT YET CLOSED HAS NOT FAILED: it may be in flight. An opening with no agent — a headless
// seat, a register no hook reached — can never be joined to a close, so it is never a row here, and
// neither is a seat whose work never arrives as items (WorkArrivesAsItems): the frontier, a lane
// and the synthesizer return no envelope the gate asks about.
func failedSittingsAt(q recordsql.Querier) ([]FailedSitting, error) {
	if noRecord(q) {
		return nil, nil
	}
	rows, err := q.Query(failedSittingsSQL)
	if err != nil {
		return nil, fmt.Errorf("asking which sittings failed: %w", err)
	}
	defer rows.Close()
	var out []FailedSitting
	for rows.Next() {
		var f FailedSitting
		var agent sql.NullString
		if err := rows.Scan(&f.SittingID, &f.SeatID, &f.Sitting, &f.Epoch, &agent); err != nil {
			return nil, fmt.Errorf("asking which sittings failed: %w", err)
		}
		f.AgentID = agent.String
		if WorkArrivesAsItems(seatclass.RoleOfSeat(f.SeatID), f.SeatID) {
			out = append(out, f)
		}
	}
	return out, rows.Err()
}

// agentSittingsSQL is every sitting opened under an agent, with its ends (agent_sitting). The view
// reads the sittings by agent, so the order they opened in is restored after the read.
const agentSittingsSQL = `SELECT "sitting_id", "seat_id", "sitting", "epoch", "agent_id", "over", "closed", "admitted" FROM "agent_sitting"`

// agentSittingsAt is each sitting opened under an agent, with its ends, in the order they opened,
// read off the agent_sitting view — the one statement of the join of a sitting to its ends:
//
//   - the event that OPENED the sitting names the agent that sat it (the hook's bracket, or a
//     register no bracket preceded);
//   - a sitting_close of that agent says the agent returned;
//   - an envelope_admitted of that agent says the call that ends the sitting succeeded;
//   - a later opening of the same seat, with or without an agent, says the sitting is over.
//
// A close and an admission belong to the agent's latest opening before them. An opening with no
// agent can never be joined to a close, so it is not a row here; it still ends the seat's sitting
// before it.
func agentSittingsAt(q recordsql.Querier) ([]AgentSitting, error) {
	if noRecord(q) {
		return nil, nil
	}
	rows, err := q.Query(agentSittingsSQL)
	if err != nil {
		return nil, fmt.Errorf("asking how each sitting ended: %w", err)
	}
	defer rows.Close()
	type opened struct {
		at int64
		AgentSitting
	}
	var read []opened
	for rows.Next() {
		var s opened
		if err := rows.Scan(&s.at, &s.SeatID, &s.Sitting, &s.Epoch, &s.AgentID, &s.Over, &s.Closed, &s.Admitted); err != nil {
			return nil, fmt.Errorf("asking how each sitting ended: %w", err)
		}
		read = append(read, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	slices.SortFunc(read, func(a, b opened) int { return cmp.Compare(a.at, b.at) })
	out := make([]AgentSitting, len(read))
	for i, s := range read {
		out[i] = s.AgentSitting
	}
	return out, nil
}
