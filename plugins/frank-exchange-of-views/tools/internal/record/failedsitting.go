package record

import (
	"database/sql"
	"errors"
	"fmt"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// OneAdmissionASitting is the guard on an envelope_admitted: a sitting ends once, so its envelope is
// admitted once.
//
// A SEAT CAN RETURN TWICE. The harness tells a seat to call the envelope tool exactly once, and
// nothing stops a second call that also succeeds; an admission of this agent after its latest
// opening is the same fact, and the second writes nothing (ErrWritesNothing). The key is the
// sitting, as OneCloseASitting's is: an agent opened again after its close has a new sitting.
func OneAdmissionASitting(a *recordpb.EnvelopeAdmitted) Guard {
	return Check(func(l *Landing) error {
		agent := a.GetAgentId()
		var held int64
		err := l.w.q.QueryRow(
			`SELECT a."event_id" FROM "envelope_admitted" a
			  WHERE a."agent_id" = ?
			    AND a."event_id" > COALESCE((SELECT MAX(o."event_id") FROM "sitting_open" o WHERE o."agent_id" = ?), 0)
			  LIMIT 1`, agent, agent).Scan(&held)
		if errors.Is(err, sql.ErrNoRows) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("asking whether agent %s's envelope was already admitted: %w", agent, err)
		}
		return ErrWritesNothing
	})
}

// FailedSitting is a sitting that closed with no admitted envelope, of a seat whose work arrives as
// items: the seat was dispatched with an envelope schema, its sitting ends only through the call that
// returns its envelope, and its agent returned without that call succeeding. Its envelope was refused
// by the record or rejected by its schema until the harness gave up, or its agent died.
type FailedSitting struct {
	SeatID string `json:"seat_id"`
	// Sitting is the seat's own sitting number, and Epoch the chair sittings at or before its
	// opening — the two windows stored on every row (events.sitting, events.epoch).
	Sitting int    `json:"sitting"`
	Epoch   int    `json:"epoch"`
	AgentID string `json:"agent_id"`
	// SittingID is the id of the event that opened the sitting (events.sitting_id), which every act in
	// it carries.
	SittingID int64 `json:"sitting_id"`
}

// FailedSittings is every failed sitting on the run's record, in the order they opened
// (failedSittingsAt).
func FailedSittings(run Run) ([]FailedSitting, error) {
	var out []FailedSitting
	err := readSnapshot(run, func(q recordsql.Querier) error {
		var err error
		out, err = failedSittingsAt(q)
		return err
	})
	return out, err
}

// FailedSittingsWithEvents is FailedSittings beside the record they were read off, on one snapshot:
// the read of a caller that names each failed sitting's own events (its tool defects, the stop it
// follows).
func FailedSittingsWithEvents(run Run) ([]FailedSitting, Merged, error) {
	var failed []FailedSitting
	var m Merged
	err := readSnapshot(run, func(q recordsql.Querier) error {
		var err error
		if m.Events, m.At, err = eventsAt(q); err != nil {
			return err
		}
		failed, err = failedSittingsAt(q)
		return err
	})
	return failed, m, err
}

// ToolDefectsIn is the text of every (TOOL, DEFECT) log row stored in the sitting sittingID, in record
// order: a tool that failed internally while the seat sat. Joined on the row's source, type and stored
// sitting (events.sitting_id), never on its text.
//
// NONE OF THEM IS A SITTING'S FAILURE REASON. cite, compute and reproduce log defects that fail no
// sitting, so a defect in a failed sitting sits beside its failure, and is not said to cause it.
func ToolDefectsIn(evs []*Event, win WindowIndex, sittingID int64) []string {
	var out []string
	for _, e := range evs {
		l := e.GetLog()
		if l == nil || l.GetSource() != recordpb.LogSource_LOG_SOURCE_TOOL || l.GetType() != recordpb.LogType_LOG_TYPE_DEFECT {
			continue
		}
		if win.Of(e).SittingID == sittingID {
			out = append(out, l.GetText())
		}
	}
	return out
}

// seatSitting is one sitting by its seat and the seat's own sitting number — the ordinal stored on
// the opening's row (events.sitting).
type seatSitting struct {
	seat    string
	sitting int
}

// noTurnSittingsOf is each sitting that did not finish what it was dispatched for, as the record holds
// it: a failed sitting (failedSittingsAt, read by the loader beside the stream), which closed with no
// envelope admitted — a seat stopped at its agent definition's maxTurns among them, since the client
// ends it before the call returning its envelope. It is not a turn in an exchange (gapSittingsOf):
// its silence on a gap is no judgement on it (ruled by gblock 2026-11-11). What bounds a seat whose
// sittings keep failing is the failed-sitting bound — a lens retires, and the engine stops the run on
// blue's or the chair's failures in a row — never the gap's limits.
func noTurnSittingsOf(failed []FailedSitting) map[seatSitting]bool {
	out := map[seatSitting]bool{}
	for _, f := range failed {
		out[seatSitting{f.SeatID, f.Sitting}] = true
	}
	return out
}

// AgentSitting is a sitting whose opening carries an agent, with what the record holds of its end.
type AgentSitting struct {
	SeatID string `json:"seat_id"`
	// Sitting and Epoch are the windows stored on the opening's row (events.sitting, events.epoch).
	Sitting int    `json:"sitting"`
	Epoch   int    `json:"epoch"`
	AgentID string `json:"agent_id"`
	// Closed is a sitting_close of the agent, which the SubagentStop hook writes when the agent
	// returns; Admitted is an envelope_admitted of the agent, which the PostToolUse hook writes when
	// the call that ends the sitting succeeds.
	Closed   bool `json:"closed"`
	Admitted bool `json:"admitted"`
	// Over is the seat having opened a later sitting: this one has ended, closed or not. The seat's
	// latest sitting is not over, and with no close it may be in flight.
	Over bool `json:"over"`
}

// AgentSittings is every sitting on the run's record whose opening carries an agent, in the order
// they opened (agentSittingsAt).
func AgentSittings(run Run) ([]AgentSitting, error) {
	var out []AgentSitting
	err := readSnapshot(run, func(q recordsql.Querier) error {
		var err error
		out, err = agentSittingsAt(q)
		return err
	})
	return out, err
}
