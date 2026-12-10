package record

import (
	"fmt"
	"os"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/planguard"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// This package's tests open records, so the process must not exit while a cached database handle
// outlives the directory it lived in — the leak that is invisible on Linux and fails the Windows
// leg. See recordtest.Main (#666).
//
// AND EVERY STATEMENT THE RECORD ISSUES IS PLANNED. The whole suite runs under the query-plan
// guard: each statement this package or recordsql issues is planned, every statement their source
// spells must have been, and the plans and their shape findings are held to testdata/plans.golden
// and testdata/shapes.golden (planguard.Suite).
func TestMain(m *testing.M) {
	suite, err := planguard.StartSuite(planguard.SuiteConfig{
		Dirs:      []string{".", "recordsql"},
		Excluded:  censusExcluded,
		Unindexed: unindexed,
		Route:     recordsql.UseDriver,
	})
	if err != nil {
		fmt.Fprintln(os.Stderr, "planguard:", err)
		os.Exit(1)
	}
	recordtest.MainThen(m, suite.Finish)
}

// censusExcluded is each statement the source spells that no run of the guard can plan.
var censusExcluded = map[string]string{
	// The enum vocabularies' rows, written into the schema script. The script runs as one
	// multi-statement Exec beginning CREATE, which the guard does not plan, and an insert of literal
	// rows reads no table, so there is no plan to take.
	`INSERT INTO %q (%s) VALUES (%s);`: "a line of the schema script, not a statement of its own",
	// The arms recordsql generates from EvidenceTables into a view body: each is planned with the
	// view it is part of (view evidence_anchor, view gap_refresh), never issued alone.
	`SELECT x." … " AS "anchor_id", ' … ' AS "kind", ' … ' AS "check_kind", x."answers" AS "answers", x."event_id" AS "placed_event" FROM " … " x WHERE x." … " IS NOT NULL`:                                                                "an arm of the evidence_anchor view's body, planned as that view",
	`SELECT x." … " AS "anchor", ce."seat_id" AS "seat", ' … ' AS "check_kind", x."event_id" AS "event_id", ( … ) AS "holds" FROM " … " x JOIN "events" ce ON ce."id" = x."event_id" WHERE x." … " IN (SELECT "anchor" FROM "reach") AND …`: "an arm of gap_refresh's checks, planned as that view",
	// demand_reach's body (recordsql.demandReachSQL), rendered into the view and into gap_refresh:
	// planned as those views.
	`SELECT h."gap_id" AS "gap_id", h."check_kind" AS "check_kind", h."event_id" AS "minted", h."about_ref" AS "anchor", e."seat_id" AS "seat", h."event_id" AS "reached" FROM … JOIN "events" e ON e."id" = h."event_id" WHERE h."about_kind" = 'anchor'`: "the demand_reach view's body, planned as that view",
	// The scalars recordsql.firstEventSQL takes, each planned with the view it is part of.
	`SELECT MIN(ra."event_id") FROM "retire_anchors" ra WHERE ra."value" = p."anchor_id"`:            "a scalar of the evidence_anchor view's body, planned as that view",
	`SELECT MIN(er."event_id") FROM "blue_edit_removed_anchors" er WHERE er."value" = p."anchor_id"`: "a scalar of the evidence_anchor view's body, planned as that view",
	`SELECT MIN(x."event_id") FROM "regrade" x WHERE x."accepts" = ai."motion_id"`:                   "a scalar of the motion_answers view's body, planned as that view",
	`SELECT MIN(x."event_id") FROM "close" x WHERE x."accepts" = ai."motion_id"`:                     "a scalar of the motion_answers view's body, planned as that view",
	// The gap-state marker triggers' bodies (recordsql.gapMarkers): each reads NEW, the row its
	// trigger fires on, and runs only inside that trigger, so it has no plan of its own.
	`SELECT "gap_id" FROM "demand_reach" WHERE "anchor" = …`: "a gap-state marker trigger's body, over NEW",
	`SELECT NEW."gap_id"`: "a gap-state marker trigger's body, over NEW",
	`SELECT NEW."gap_id" UNION SELECT md."gap_id" FROM "motion" mo JOIN "motion_docket" md ON md."event_id" = mo."event_id" WHERE mo."motion_id" = NEW."accepts"`:                                                            "a gap-state marker trigger's body, over NEW",
	`SELECT NEW."gap_id" UNION SELECT md."gap_id" FROM "motion" mo JOIN "motion_docket" md ON md."event_id" = mo."event_id" WHERE mo."motion_id" = NEW."accepts" UNION SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL`: "a gap-state marker trigger's body, over NEW",
	`SELECT NEW."gap_id" UNION SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL`:                                                                                                                                         "a gap-state marker trigger's body, over NEW",
	`SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL`: "a gap-state marker trigger's body, over NEW",
	`SELECT "answers" FROM "evidence_anchor" WHERE "anchor_id" = NEW."value" AND "answers" IS NOT NULL UNION … UNION SELECT "gap_id" FROM "mint" WHERE "gap_id" = NEW."value"`: "a gap-state marker trigger's body, over NEW",
	`SELECT NEW."value"`: "a gap-state marker trigger's body, over NEW",
	`SELECT dk."gap_id" FROM "docketing" dk WHERE dk."docketing_id" = NEW."docketing_id" UNION SELECT m."about_ref" FROM "docketing" dk JOIN "mint" m ON m."gap_id" = dk."gap_id" WHERE dk."docketing_id" = NEW."docketing_id" AND m."about_kind" = 'gap'`: "a gap-state marker trigger's body, over NEW",
	`SELECT "answers" FROM "evidence_anchor" WHERE "anchor_id" = NEW."value" AND "answers" IS NOT NULL UNION …`:                                                                                                                                            "a gap-state marker trigger's body, over NEW",
	`SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL UNION …`: "a gap-state marker trigger's body, over NEW",
	// The sitting-state triggers' store of an opening (recordsql.sittingMarkerTriggersSQL): it reads NEW,
	// the row its trigger fires on, and runs only inside that trigger, so it has no plan of its own.
	`INSERT INTO "sitting_state" ("sitting_id", "seat_id", "sitting", "epoch", "agent_id", "next_opening", "closed", "admitted", "sat_through") SELECT o."sitting_id", o."seat_id", o."sitting", o."epoch", o."agent_id", NULL, 0, 0, … FROM "sitting_opened" o WHERE o."sitting_id" = NEW."event_id";`: "a sitting-state trigger's body, over NEW",
}

// unindexed is each walk of a growing table that no index can serve, keyed by its shapes.golden
// line, with the reason the index cannot exist. A statement's own walk of a growing table is a
// missing index, and planguard refuses it: the index lands with the statement. An entry here is
// the exception argued in review; one whose finding is gone fails the suite.
var unindexed = map[string]string{}
