package record

import (
	"cmp"
	"database/sql"
	"fmt"
	"slices"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// A SITTING'S ENDS AND A SEAT'S DELIVERIES ARE ASKED OF THE STORED ROWS, ONE STATEMENT A QUESTION.
// The record keeps each sitting's ends (sitting_state) and each completed delivery (seat_delivery) at
// the write, by trigger; a reader asks the question it has — which sittings failed, how each sitting
// ended, which were not sat through — as a statement over those rows or the views that read them (agent_sitting,
// report_delivery), on the snapshot its events come off. None of these rules is stated here a second
// time: a statement names the stored column that holds the rule's answer.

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

// sittingAnswers is what the folds over the whole record take of the stored sittings, each a
// statement asked on the loader's snapshot beside the stream (sittingAnswersAt).
type sittingAnswers struct {
	// unsat is the sittings not sat through (notSatThroughAt), which satThroughOf compares each
	// opening against.
	unsat notSatThrough
}

// sittingAnswersAt reads the folds' answers off q.
func sittingAnswersAt(q recordsql.Querier) (sittingAnswers, error) {
	var sa sittingAnswers
	var err error
	sa.unsat, err = notSatThroughAt(q)
	return sa, err
}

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
