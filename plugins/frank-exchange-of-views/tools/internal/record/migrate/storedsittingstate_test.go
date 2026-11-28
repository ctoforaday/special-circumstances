package migrate_test

import (
	"database/sql"
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/migrate"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// storedAreaChangeSQL is area_change asked of the stored rows: each lens's bound is the later of its
// pin — the head of its latest delivery in a sitting sat through, a delivery in no sitting counting —
// read off seat_delivery and sitting_state, and the last change the chair has borne for it.
func storedAreaChangeSQL() string {
	lenses := seatclass.SeatsOfRole("lens")
	words := make([]string, len(lenses))
	for i, id := range lenses {
		words[i] = "'" + id + "'"
	}
	return `WITH "lens" AS (
  SELECT DISTINCT v."value" AS "seat_id" FROM "cast_seat_ids" v WHERE v."value" IN (` + strings.Join(words, ",") + `)
), "bound" AS MATERIALIZED (
  SELECT l."seat_id",
         MAX(COALESCE((SELECT MAX(d."head") FROM "seat_delivery" d
                        WHERE d."seat_id" = l."seat_id"
                          AND COALESCE((SELECT s."sat_through" FROM "sitting_state" s WHERE s."sitting_id" = d."sitting_id"), 1)), 0),
             COALESCE((SELECT MAX(c."value") FROM "spot_check_changes" c
                        WHERE c."event_id" = (SELECT MAX(a."event_id") FROM "spot_check_areas" a WHERE a."value" = l."seat_id")), 0)) AS "after"
  FROM "lens" l
)
SELECT b."seat_id" AS "seat_id", h."event_id" AS "change"
FROM "bound" b
JOIN "head_move" h ON h."event_id" > b."after"`
}

// THE STORED SITTING STATE EQUALS THE COMPUTING VIEWS ON EVERY ARCHIVED RUN. Each archive is migrated
// through the write path, so its sitting_state and seat_delivery rows are the triggers' own, kept
// append by append. They are held to what the views compute from the bodies, both ways: agent_sitting
// against the stored sittings that carry an agent, report_delivery (whole included) against the stored
// deliveries with their sitting's sat_through, and area_change against the same bound read off the
// stored rows. The refresh oracle is asked of each run as well.
//
// A QUESTION NO ARCHIVE ANSWERS COMPARES NOTHING, so each is counted over the whole set: a count of
// zero fails where the archives are known to answer, and a question they are known not to answer (a
// close after the seat's next opening, a delivery to a seat that is no lens, a delivery in no sitting
// — recordsql's seeded record holds each) fails when one starts to, so the list is moved.
func TestStoredSittingStateEqualsTheViewsOnEveryArchivedRun(t *testing.T) {
	const storedDelivery = `SELECT d."event_id", d."seat_id", d."sitting_id", d."head", COALESCE(s."sat_through", 1) AS "sat_through", d."whole"
  FROM "seat_delivery" d LEFT JOIN "sitting_state" s ON s."sitting_id" = d."sitting_id"`
	pairs := []struct{ name, view, stored string }{
		{"agent_sitting", `SELECT * FROM "agent_sitting"`, `SELECT * FROM "sitting_state" WHERE "agent_id" IS NOT NULL`},
		{"report_delivery", `SELECT "event_id", "seat_id", "sitting_id", "head", "sat_through", "whole" FROM "report_delivery"`, storedDelivery},
		{"area_change", `SELECT * FROM "area_change"`, storedAreaChangeSQL()},
	}
	counts := []struct {
		question, sql string
		answered      bool
	}{
		{"agent sittings", `SELECT count(*) FROM "sitting_state" WHERE "agent_id" IS NOT NULL`, true},
		{"sittings still open (not closed, not over)", `SELECT count(*) FROM "sitting_state" WHERE "agent_id" IS NOT NULL AND NOT "closed" AND NOT "over"`, true},
		{"sittings over and never closed", `SELECT count(*) FROM "sitting_state" WHERE "agent_id" IS NOT NULL AND NOT "closed" AND "over"`, true},
		{"sittings closed and not admitted", `SELECT count(*) FROM "sitting_state" WHERE "closed" AND NOT "admitted"`, true},
		{"sittings closed after the seat's next opening", `SELECT count(*) FROM "sitting_state" WHERE "closed" AND NOT "sat_through"`, false},
		{"sittings not sat through", `SELECT count(*) FROM "sitting_state" WHERE NOT "sat_through"`, true},
		{"openings with no agent", `SELECT count(*) FROM "sitting_state" WHERE "agent_id" IS NULL`, true},
		{"deliveries", `SELECT count(*) FROM "seat_delivery"`, true},
		{"whole deliveries", `SELECT count(*) FROM "seat_delivery" WHERE "whole" = 1`, true},
		{"deliveries of the changes", `SELECT count(*) FROM "seat_delivery" WHERE "whole" = 0`, true},
		{"deliveries to a seat that is no lens", `SELECT count(*) FROM "seat_delivery" WHERE "whole" IS NULL`, false},
		{"deliveries in a sitting not sat through", `SELECT count(*) FROM (` + storedDelivery + `) WHERE NOT "sat_through"`, true},
		{"deliveries in no sitting", `SELECT count(*) FROM "seat_delivery" WHERE "sitting_id" IS NULL`, false},
		{"area changes", `SELECT count(*) FROM "area_change"`, true},
	}
	totals := map[string]int{}
	archives := migrate.ArchivedRuns(t)
	for _, tb := range archives {
		name := tb
		t.Run(strings.TrimSuffix(name, ".tar.gz"), func(t *testing.T) {
			_, runDir := migrate.MigratedArchive(t, name)
			db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(runDir, "records", "record.db"))+"?mode=ro")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			for _, p := range pairs {
				view, stored := `SELECT * FROM (`+p.view+`)`, `SELECT * FROM (`+p.stored+`)`
				for _, q := range []string{view + ` EXCEPT ` + stored, stored + ` EXCEPT ` + view} {
					var n int
					if err := db.QueryRow(`SELECT count(*) FROM (` + q + `)`).Scan(&n); err != nil {
						t.Fatalf("%s: %v\n%s", p.name, err, q)
					}
					if n != 0 {
						t.Errorf("%s and the stored rows differ in %d row(s):\n%s", p.name, n, q)
					}
				}
			}
			if d, err := recordsql.SittingStateRefreshDiff(db); err != nil || d != "" {
				t.Errorf("the stored rows are not the rules asked of the whole record (%v):\n%s", err, d)
			}
			for _, c := range counts {
				var n int
				if err := db.QueryRow(c.sql).Scan(&n); err != nil {
					t.Fatalf("%s: %v", c.question, err)
				}
				totals[c.question] += n
			}
		})
	}
	var lines []string
	for _, c := range counts {
		lines = append(lines, fmt.Sprintf("%s: %d", c.question, totals[c.question]))
		switch {
		case c.answered && totals[c.question] == 0:
			t.Errorf("no archived run answers %q: the comparison is of nothing", c.question)
		case !c.answered && totals[c.question] != 0:
			t.Errorf("an archived run answers %q, %d time(s): mark it answered", c.question, totals[c.question])
		}
	}
	t.Logf("%d archives; %s", len(archives), strings.Join(lines, "; "))
}

// AN OPENING IS THE SITTINGS VIEW'S, ON EVERY ARCHIVED RUN. sitting_opened, which the stored sitting
// state is written from, states which rows open a sitting and which seat owns each, as the sittings
// view does; the two are held to the same rows on every migrated run, a bracket's and a register's
// among them.
func TestAnOpeningIsTheSittingsViewsOnEveryArchivedRun(t *testing.T) {
	const opened, sittings = `SELECT "sitting_id", "seat_id" FROM "sitting_opened"`, `SELECT "id", "seat_id" FROM "sittings"`
	byBracket, byRegister := 0, 0
	for _, tb := range migrate.ArchivedRuns(t) {
		name := tb
		t.Run(strings.TrimSuffix(name, ".tar.gz"), func(t *testing.T) {
			_, runDir := migrate.MigratedArchive(t, name)
			db, err := sql.Open("sqlite", "file:"+filepath.ToSlash(filepath.Join(runDir, "records", "record.db"))+"?mode=ro")
			if err != nil {
				t.Fatal(err)
			}
			defer db.Close()
			var off, brackets, registers int
			if err := db.QueryRow(`SELECT (SELECT count(*) FROM (`+opened+` EXCEPT `+sittings+`)) + (SELECT count(*) FROM (`+sittings+` EXCEPT `+opened+`)),
			    (SELECT count(*) FROM "sittings" WHERE "opened_by" = 'sitting_open'), (SELECT count(*) FROM "sittings" WHERE "opened_by" = 'register')`).
				Scan(&off, &brackets, &registers); err != nil {
				t.Fatal(err)
			}
			if off != 0 {
				t.Errorf("sitting_opened and the sittings view differ in %d opening(s) or owning seat(s)", off)
			}
			byBracket += brackets
			byRegister += registers
		})
	}
	if byBracket == 0 || byRegister == 0 {
		t.Errorf("across every archived run, %d sitting(s) a bracket opened and %d a register opened: one kind was never compared", byBracket, byRegister)
	}
}
