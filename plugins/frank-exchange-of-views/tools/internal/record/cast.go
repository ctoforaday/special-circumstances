package record

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// HarnessSeat is the seat the harness itself writes under — the cast at setup, the sitting span
// from the hooks. It is not a debate seat: nothing dispatches it and it never registers.
const HarnessSeat = "harness"

// ToolWritten reports whether the tool wrote e under its seat's id about that seat, rather than the
// seat writing it: the tool's own log entry (source `tool` — a refusal, a failed call, a defect it
// hit), the report_read the delivery writer records as it hands a delivery's last item into the
// seat's context, and the stale refusal recorded when a seat's act on a gap meets a change it has not
// read. Each records what the tool did to or for the seat; none is an act the seat took.
//
// It is about AUTHORSHIP, not about acts: recordsql.NotActs also lists the seat's own register, its
// own log entries and the chair's plan, which the seat wrote. The harness's events are under
// HarnessSeat and are not listed here.
func ToolWritten(e *Event) bool {
	switch e.GetType() {
	case recordpb.EventType_EVENT_TYPE_REPORT_READ, recordpb.EventType_EVENT_TYPE_STALE:
		return true
	}
	l, ok := recordpb.BodyAs[*recordpb.Log](e)
	return ok && l.GetSource() == recordpb.LogSource_LOG_SOURCE_TOOL
}

// CastFor is the run's admissible seats for a lane count (plans/roundless.md §III.B.1): a lens per
// area in LensAreas, the chair, the blue lanes, the synthesizer and responder, the frontier, the
// bench in its three sittings. Every run seats every lens: a lens that finds nothing sits once per
// report head and, owing nothing, retires at its third such sitting. Petition sittings are not
// listed — InCast admits exactly the seat ids the cast names.
func CastFor(lanes int) (seats, laneSeats []string) {
	sorted := append([]string{}, LensAreas...)
	sort.Strings(sorted)
	out := []string{}
	for _, a := range sorted {
		out = append(out, "red-lens-"+a)
	}
	out = append(out, "red-chair")
	laneSeats = LaneSeatIDs(lanes)
	out = append(out, laneSeats...)
	return append(out, "blue-synthesize", "blue-respond", "frontier", "judge"), laneSeats
}

// LaneSeatIDs are the lane seat ids a run with this many lanes seats, and this is the ONE place
// that composes one.
//
// A LANE ID IS GENERATED, SO IT IS COMPARED RATHER THAN PARSED. How many lanes a run has is a run
// parameter, so no table compiled into this binary can enumerate them — which is why the roster
// carried a pattern for lanes and the tier join, the register gate and the coverage audit each
// asked that pattern a question. A pattern bounds a shape and answers nothing about membership,
// and the coverage audit went further and read the lane's INDEX back out of its name.
//
// Generating the set closes both. "Is this a lane" is `slices.Contains`, and "which lane is
// missing" is a NAME the caller already holds rather than a number recovered from one. Nothing in
// the tree matches a seat id against a pattern any more.
//
// A run that declares no lanes still seats one: a debate with no blue lane has nothing to audit.
func LaneSeatIDs(lanes int) []string {
	if lanes < 1 {
		lanes = 1
	}
	out := make([]string, 0, lanes)
	for i := 1; i <= lanes; i++ {
		out = append(out, fmt.Sprintf("%s%d", seatclass.LaneSeatPrefix, i))
	}
	return out
}

// LanesDeclared is the lane count the run's config declares, and whether it declares one.
//
// THE THREE ANSWERS ARE KEPT APART: a declared count (n, true, nil), a run that declared none
// (0, false, nil — `--lanes` is optional), and a config that could not be read, or whose lane count
// is not a positive whole number (a non-nil error). Only the first can be checked, and the other two must not read as agreement, nor as each
// other: "the operator named no lane count" and "nobody could read what the operator named" are
// different facts, and a caller that folds the error into the second reports an unread file as a
// choice the operator made.
//
// It lives beside LaneSeatIDs because the two are one question: how many lanes, and therefore
// which ids. The coverage audit in internal/capture had its own copy of this reader beside its own
// copy of the lane pattern.
func LanesDeclared(run Run) (n int, declared bool, err error) {
	rc, err := readRunConfig(run.Dir())
	if err != nil {
		return 0, false, err
	}
	if rc == nil || rc.Lanes == nil {
		return 0, false, nil
	}
	n, err = ParseLanes(*rc.Lanes)
	if err != nil {
		return 0, false, fmt.Errorf("run-config.json: %w", err)
	}
	return n, true, nil
}

// ParseLanes reads a lane count as setup's `--lanes` flag takes it and run-config stores it: a
// positive integer, as a string. setup refuses anything else before the run exists, so a stored
// value that fails here is a damaged config, never a run that declared no lanes.
func ParseLanes(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if err != nil || n <= 0 {
		return 0, fmt.Errorf("lanes %q is not a positive whole number", s)
	}
	return n, nil
}

// LaneSeatsOf is the lane seat ids this run's CAST names, or none.
//
// THE CAST AND NOT run-config, and the difference is which way the answer FAILS. run-config's
// `lanes` is optional and absent on an older run; keying lane-ness on it made a lane whose count
// was never declared undispatchable — the register gate refused a seat that had done nothing
// wrong. The cast is written by setup before any seat registers and is the record's own statement
// of which seats exist, so a run that has lanes says so.
//
// A record that cannot be read is an error, never "no lanes": the register gate refuses a lane seat
// on this answer, and a read failure told as "not an id the engine dispatches" sends the seat to
// re-copy an id it had right.
func LaneSeatsOf(run Run) ([]string, error) {
	db, err := openRunForRead(run)
	if err != nil {
		return nil, fmt.Errorf("the record's cast could not be read: %w", err)
	}
	if db == nil {
		return nil, nil
	}
	rows, err := db.Query(`SELECT v."value" FROM "cast_lane_seat_ids" v
	  WHERE v."event_id" = (SELECT MAX("event_id") FROM "cast")
	  ORDER BY v."ord"`)
	if err != nil {
		return nil, fmt.Errorf("the record's cast could not be read: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, fmt.Errorf("the record's cast could not be read: %w", err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("the record's cast could not be read: %w", err)
	}
	return out, nil
}

// castOfEvents is CastOf read off a stream already in hand: the seats of the LAST cast event, or
// nil when the stream holds none — the same answer as the cast table, for a fold that holds only
// the events.
func castOfEvents(evs []*Event) []string {
	var out []string
	for _, e := range evs {
		if c, ok := recordpb.BodyAs[*recordpb.Cast](e); ok {
			out = append([]string{}, c.GetSeatIds()...)
		}
	}
	return out
}

// CastOf is the run's admissible seats — the Cast event setup wrote under `harness` before any
// seat registered (plans/roundless.md §III.B.1). Nil with no error when the record holds no cast:
// that is a fact the callers say something about (register and the dispatch verb refuse to act
// without one), not one to invent a default for. The LAST cast written wins, and setup writes one.
func CastOf(run Run) ([]string, error) {
	db, err := openRunForRead(run)
	if err != nil || db == nil {
		return nil, err
	}
	return castAt(db)
}

// castAt is CastOf asked of q, which is nil on a run with no record yet.
func castAt(q recordsql.Querier) ([]string, error) {
	if noRecord(q) {
		return nil, nil
	}
	rows, err := q.Query(`SELECT v."value" FROM "cast_seat_ids" v
	  WHERE v."event_id" = (SELECT MAX("event_id") FROM "cast")
	  ORDER BY v."ord"`)
	if err != nil {
		return nil, fmt.Errorf("asking the record for its cast: %w", err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// InCast reports whether seatID is admissible: a member of the cast, or a petition sitting by a
// member (`judge-petition-<s>`, the shape roster.go admits for a cast seat s). The second value is
// whether the record HAS a cast at all, so a caller can tell "not in it" from "nothing to be in".
func InCast(run Run, seatID string) (member, hasCast bool, err error) {
	db, err := openRunForRead(run)
	if err != nil {
		return false, false, err
	}
	return inCastAt(db, seatID)
}

// inCastAt is InCast asked of q — the write path's transaction, or the run's handle.
func inCastAt(q recordsql.Querier, seatID string) (member, hasCast bool, err error) {
	cast, err := castAt(q)
	if err != nil {
		return false, false, err
	}
	if cast == nil {
		return false, false, nil
	}
	// THE CAST ADMITS A SEAT ID AND NOTHING DERIVED FROM ONE. It used to also admit
	// "judge-petition-"+s, because a petition sitting was its own seat id named for the petitioner.
	// The bench is one seat now: a petition is a question put to `judge`, and who filed is on the
	// petition rather than in the identity of the seat ruling it.
	for _, s := range cast {
		if s == seatID {
			return true, true, nil
		}
	}
	return false, true, nil
}
