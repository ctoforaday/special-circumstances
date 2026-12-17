package record

import (
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// The readers migrate's Translation 3 asks of the record it is replaying (EventSchema 86): an
// archived docket the dispatch filed becomes the Docketing the dispatch writes now, and its ruling the
// ruling of that docketing. Each answers off the record as the replay has written it, by the rules the
// live write path holds — no reader here is a tolerance the live path lacks.

// DocketingCauseAt is the cause a docketing of gapID takes on q by the dispatch's rule: grade
// movement where the board's movement past the threshold carries movement on gapID the bench has not
// ruled on (gradeMovementOf's docketed, which routeOf reads), else impasse. It names the cause of a
// docketing written there, and does not ask whether the dispatch would write one: an archived dispatch
// docketed at impasse before the lens's re-audit that lensGoesFirst now asks for (capture's
// EarlyDockets names each). A PROPOSAL docketing is written at a proposal's window end, and no archived
// docket held a proposal.
func DocketingCauseAt(q recordsql.Querier, gapID string) (recordpb.DocketingCause, error) {
	r, err := planReadsAt(q)
	if err != nil || r.cast == nil {
		return recordpb.DocketingCause_DOCKETING_CAUSE_UNSPECIFIED, err
	}
	moved := gradeMovementOf(r.evs, r.win.IDs(r.evs), r.win, openSet(blockerGapsOfOpen(r.gaps, nil)))
	if moved.docketed(gapID) {
		return recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, nil
	}
	return recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, nil
}

// DocketingStands reports whether docketing id stands on q: written, unruled, and not ended by an act
// written after it (Docketing.Standing) — the trigger motion_rule_docket_answers_a_filing's predicate,
// asked of the docketing itself, not of its gap's newest. It reads that predicate
// (recordsql.DocketingStandsSQL) rather than replaying the stream: migrate asks it of every archived
// docket ruling (TestDocketingStandsReadsNoReplay).
func DocketingStands(q recordsql.Querier, id string) (bool, error) {
	var stands bool
	_, err := queryRowAt(q, []any{&stands}, recordsql.DocketingStandsSQL, id)
	return stands, err
}

// GapOpen reports whether gap id is open on q; an unknown gap is not.
func GapOpen(q recordsql.Querier, id string) (bool, error) {
	var open bool
	found, err := queryRowAt(q, []any{&open}, `SELECT "open" FROM "gap" WHERE "gap_id" = ?`, id)
	if err != nil || !found {
		return false, err
	}
	return open, nil
}

// GapOpenOf is GapOpen asked of run's record.
func GapOpenOf(run Run, id string) (open bool, err error) {
	err = readSnapshot(run, func(q recordsql.Querier) error {
		if noRecord(q) {
			return nil
		}
		open, err = GapOpen(q, id)
		return err
	})
	return open, err
}

// OpenMaterialGapsAboutInquiry is the open material gaps about inquiry id on q, in mint order: what
// holds its check wanting (requireInquiryCheck refuses a check while one stands).
func OpenMaterialGapsAboutInquiry(q recordsql.Querier, id string) ([]string, error) {
	rows, err := q.Query(`SELECT "gap_id" FROM "gap" WHERE "open" AND "material" AND "about_kind" = 'inquiry' AND "about_ref" = ? ORDER BY "minted_event"`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var g string
		if err := rows.Scan(&g); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}
