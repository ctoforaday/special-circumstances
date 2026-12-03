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
// ended — as a statement over those rows or the views that read them (agent_sitting,
// report_delivery), on the snapshot its events come off. None of these rules is stated here a second
// time: a statement names the stored column that holds the rule's answer.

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
