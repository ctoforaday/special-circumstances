package recordsql

import (
	"database/sql"
	"fmt"
	"strings"
)

// SittingStateDDL is the stored ends of every sitting — sitting_state — and the stored row of every
// completed delivery of report text — seat_delivery — with the triggers that maintain them: one per
// body table whose insert changes a sitting's ends, and the one that writes a delivery's row at its
// report_read.
//
// A STORED PROJECTION, MAINTAINED BY TRIGGER (plans/record-sqlite.md, "a stored projection"). A
// sitting's ends — the seat's next opening, its agent's close and admission, whether it was sat
// through — are id comparisons over the openings, closes and admissions, and computing them per
// sitting at every read costs each reader the whole fold. sitting_state holds the fold's result per
// opening. It holds no fact of its own: events is the log, a migration replays every event through
// these triggers, and the source's rows are never carried.
//
// THE RULES ARE VIEWS, ONE PER KIND OF APPEND, AND A TRIGGER WRITES WHAT ITS VIEW SAYS
// (SittingRefreshViewDDL). An opening stores its sitting as sitting_opened gives it and sets its
// seat's previous sitting's next opening by sitting_next; a close sets closed and sat_through on its
// agent's sittings by sitting_closed; an admission sets admitted on them by sitting_admitted. Each
// trigger updates the columns its table can change, on the sittings it can change, to the value the
// view gives for that sitting: no trigger states a rule.
//
// ONE VIEW PER KIND OF APPEND, BECAUSE A TRIGGER'S PROGRAM IS COMPILED INTO THE STATEMENT THAT FIRES
// IT, and a view a trigger reads is resolved whole. One view of every column, refreshed whole by each
// trigger, costs the first marked append of a process 0.5–0.6 ms (measured 2026-11-28 on modernc
// SQLite: its prepare 0.39–0.45 ms against 0.011 ms with no trigger, on any of the four tables); a
// view of the columns one table changes costs it 0.08–0.15 ms to prepare. The cost follows the
// subqueries the planner resolves, not the instructions compiled.
//
// THE TRIGGERS ARE COMPLETE BECAUSE AN ID IS MINTED ABOVE EVERY ROW ON THE RECORD (sittingOf). A new
// opening exceeds every close and admission already written, so it never falls between an earlier
// opening and its close: at an opening only its seat's previous sitting, whose next opening it is,
// can change, and the new sitting has no end yet. A close or an admission can change the sittings
// its agent opened, on whichever seat, and no other. An opening is a register or a seat-naming
// sitting_open whose sitting_id is its own id, which the CHECK on events holds every other type to
// (EnvelopeDDL).
var SittingStateDDL = `
-- ONE ROW PER OPENING, one with no agent included: the sitting and its ends as the record now holds
-- them. sitting_id is the opening event's id; seat_id, sitting, epoch and agent_id are the opening's
-- (sitting_opened), agent_id NULL where it names no agent. next_opening is the seat's next opening,
-- NULL for its latest sitting, and over says there is one (sitting_next). closed is a sitting_close of
-- the agent after the opening with no opening of that agent between them, and sat_through is a close
-- of the agent after the opening and before the seat's next opening, 1 for a sitting whose opening
-- names no agent (sitting_closed). admitted is closed's rule for an envelope_admitted
-- (sitting_admitted).
CREATE TABLE "sitting_state" (
  "sitting_id"   INTEGER PRIMARY KEY,
  "seat_id"      TEXT    NOT NULL,
  "sitting"      INTEGER NOT NULL,
  "epoch"        INTEGER NOT NULL,
  "agent_id"     TEXT,
  "next_opening" INTEGER,
  "over"         INTEGER NOT NULL,
  "closed"       INTEGER NOT NULL,
  "admitted"     INTEGER NOT NULL,
  "sat_through"  INTEGER NOT NULL
) STRICT;
-- The sittings an agent opened, in order: the rows its close or its admission can change, and its
-- next opening after one of them.
CREATE INDEX "sitting_state_agent" ON "sitting_state" ("agent_id");
-- A seat's sittings in order: its latest, and its next opening after one of them.
CREATE INDEX "sitting_state_seat" ON "sitting_state" ("seat_id");
-- The sittings not sat through.
CREATE INDEX "sitting_state_not_sat_through" ON "sitting_state" ("sitting_id") WHERE NOT "sat_through";
-- The sittings closed and not admitted.
CREATE INDEX "sitting_state_closed_unadmitted" ON "sitting_state" ("sitting_id") WHERE "closed" AND NOT "admitted";

-- A COMPLETED DELIVERY OF REPORT TEXT TO A SEAT, one row per report_read, written once at its insert.
-- seat_id and sitting_id are its event's (sitting_id NULL for a row in no sitting); head is the report
-- head its text was cut at. whole is a lens's: whether the delivery was the whole report, by
-- wholeDeliverySQL's rule asked of the row as it is written; NULL for a seat that is not a lens.
CREATE TABLE "seat_delivery" (
  "event_id"   INTEGER PRIMARY KEY,
  "seat_id"    TEXT    NOT NULL,
  "sitting_id" INTEGER,
  "head"       INTEGER NOT NULL,
  "whole"      INTEGER
) STRICT;
-- A seat's deliveries in record order: its pin, and the earlier deliveries a lens's whole is counted over.
CREATE INDEX "seat_delivery_seat" ON "seat_delivery" ("seat_id", "event_id");

CREATE TRIGGER "seat_delivery_is_append_only_update" BEFORE UPDATE ON "seat_delivery" BEGIN
  SELECT RAISE(ABORT, 'a delivery is fixed at its report read: it cannot be edited after it is written');
END;
CREATE TRIGGER "seat_delivery_is_append_only_delete" BEFORE DELETE ON "seat_delivery" BEGIN
  SELECT RAISE(ABORT, 'a delivery is fixed at its report read: it cannot be removed after it is written');
END;

-- A REPORT READ IS ITS SEAT'S DELIVERY: the row seat_delivery_refresh gives for it, stored. whole is
-- stored as the rows stand at the insert, and no later append moves it: a sitting holds one report
-- read (record.requireReportRead), an earlier sitting's sat_through is fixed once its seat opens a
-- later one, and a row in no sitting counts as sat through.
CREATE TRIGGER "seat_delivery_report_read" AFTER INSERT ON "report_read" BEGIN
  INSERT INTO "seat_delivery" ("event_id", "seat_id", "sitting_id", "head", "whole")
  SELECT v."event_id", v."seat_id", v."sitting_id", v."head", v."whole"
  FROM "seat_delivery_refresh" v WHERE v."event_id" = NEW."event_id";
END;
` + sittingMarkerTriggersSQL()

// sittingMarker is one body table whose rows change a sitting's ends: whether a row can be an
// opening, whose sitting the trigger stores first; the ends its insert can change; the view that
// states their rules; and the stored sittings it can change, a condition on sitting_state over NEW.
type sittingMarker struct {
	table   string
	opening bool
	ends    []string
	rules   string
	changes string
}

// seatsPreviousSittingSQL is the stored sitting an opening can change: the latest sitting, before
// it, of the seat whose sitting it opens, which it ends. The seat is the stored opening's, and a row
// that opens no sitting (a register joining its agent's bracket) stores none and names nothing.
const seatsPreviousSittingSQL = `"sitting_id" = (SELECT max(p."sitting_id") FROM "sitting_state" p
      WHERE p."seat_id" = (SELECT o."seat_id" FROM "sitting_state" o WHERE o."sitting_id" = NEW."event_id")
        AND p."sitting_id" < NEW."event_id")`

// agentsSittingsSQL is the stored sittings a close or an admission can change: every sitting its
// agent opened, on whichever seat. One agent can hold two openings, on one seat or on two; the act
// closes or admits the one with no opening of that agent after it, and a close is one each of them
// may be sat through by.
const agentsSittingsSQL = `"agent_id" = NEW."agent_id"`

// sittingMarkers is every body table whose insert changes a sitting's ends, with the ends it changes
// and the sittings it names.
func sittingMarkers() []sittingMarker {
	next := []string{"next_opening", "over"}
	return []sittingMarker{
		{"register", true, next, "sitting_next", seatsPreviousSittingSQL},
		{"sitting_open", true, next, "sitting_next", seatsPreviousSittingSQL},
		{"sitting_close", false, []string{"closed", "sat_through"}, "sitting_closed", agentsSittingsSQL},
		{"envelope_admitted", false, []string{"admitted"}, "sitting_admitted", agentsSittingsSQL},
	}
}

// sittingMarkerTriggersSQL is one AFTER INSERT trigger per sittingMarkers row: it sets the row's ends
// on the sittings the row names to what the row's view gives for each. An opening's trigger first
// stores the opening as sitting_opened gives it, with the ends of a sitting nothing follows: no next
// opening, no close and no admission (an id is minted above every row on the record), and sat
// through by satThroughSQL's rule with no close. A row that opens no sitting has no row in
// sitting_opened and stores nothing.
func sittingMarkerTriggersSQL() string {
	var b strings.Builder
	for _, m := range sittingMarkers() {
		opened := ""
		if m.opening {
			opened = `
  INSERT INTO "sitting_state" ("sitting_id", "seat_id", "sitting", "epoch", "agent_id", "next_opening", "over", "closed", "admitted", "sat_through")
  SELECT o."sitting_id", o."seat_id", o."sitting", o."epoch", o."agent_id", NULL, 0, 0, 0, ` + satThroughSQL(`o."agent_id"`, `0`) + `
  FROM "sitting_opened" o WHERE o."sitting_id" = NEW."event_id";`
		}
		set, get := make([]string, len(m.ends)), make([]string, len(m.ends))
		for i, c := range m.ends {
			set[i], get[i] = `"`+c+`"`, `v."`+c+`"`
		}
		fmt.Fprintf(&b, `CREATE TRIGGER "sitting_state_%[1]s" AFTER INSERT ON "%[1]s" BEGIN%[2]s
  UPDATE "sitting_state" SET (%[3]s) = (SELECT %[4]s FROM "%[5]s" v WHERE v."sitting_id" = "sitting_state"."sitting_id")
    WHERE %[6]s;
END;
`, m.table, opened, strings.Join(set, ", "), strings.Join(get, ", "), m.rules, m.changes)
	}
	return b.String()
}

// noLaterEvent stands for "no such event" where an id is compared as a bound: above every id.
const noLaterEvent = `9223372036854775807`

// satThroughSQL is THE SAT-THROUGH RULE over a sitting's agent and whether a close of that agent
// follows its opening before its seat's next opening (SQL expressions): a sitting whose opening names
// no agent is sat through, and it ends at the seat's next opening. sitting_closed states it over the
// closes on the record, and an opening's trigger over a sitting no close follows.
func satThroughSQL(agent, closedBeforeNext string) string {
	return `CASE WHEN ` + agent + ` IS NULL THEN 1 ELSE ` + closedBeforeNext + ` END`
}

// agentsNextOpeningSQL is the bound a close or an admission of sitting s's agent must precede to be
// that sitting's: the agent's next opening after it, on whichever seat, or no bound.
const agentsNextOpeningSQL = `COALESCE((SELECT min(n."sitting_id") FROM "sitting_state" n
              WHERE n."agent_id" = s."agent_id" AND n."sitting_id" > s."sitting_id"), ` + noLaterEvent + `)`

// seatsNextOpeningSQL is the seat's next opening after sitting s, NULL for the seat's latest.
const seatsNextOpeningSQL = `(SELECT min(n."sitting_id") FROM "sitting_state" n
     WHERE n."seat_id" = s."seat_id" AND n."sitting_id" > s."sitting_id")`

// SittingRefreshViewDDL is a sitting's rules: what an opening is (sitting_opened, read off the
// events), and each end of each stored sitting — sitting_next, sitting_closed, sitting_admitted —
// one view per kind of append that changes ends, each read by that append's trigger. sitting_refresh
// is all of them, one row per opening in sitting_state's column order: what sitting_state holds when
// every trigger has kept it, which SittingStateRefreshDiff compares it with. seat_delivery_refresh is
// the same for seat_delivery: a delivery's row by the rules, which its report read's trigger stores.
//
// AN END IS READ OFF THE STORED OPENINGS AND THE BODIES. Which sittings a seat and an agent opened is
// sitting_state's own seat_id and agent_id, each indexed, so an end is one or two index probes from
// the sitting it is asked of and costs the same on a record of any size. The stored openings are
// sitting_opened's rows, which the refresh oracle holds them to.
func SittingRefreshViewDDL() string {
	return `
-- AN OPENING AND WHOSE IT IS, one row per sitting: a row of events whose sitting_id is its own id,
-- owned by the seat its bracket names where it has one, else the seat on its envelope ("sittings"),
-- with the rank and epoch stamped on it. Its agent is the one the opening names (a hook bracket's, or
-- a register no bracket preceded), NULL where it names none. sitting_state's first five columns.
CREATE VIEW "sitting_opened" AS
SELECT e."id" AS "sitting_id", COALESCE(NULLIF(so."seat_id", ''), e."seat_id") AS "seat_id",
       e."sitting" AS "sitting", e."epoch" AS "epoch",
       COALESCE(NULLIF(so."agent_id", ''), NULLIF(r."agent_id", '')) AS "agent_id"
FROM "events" e
LEFT JOIN "sitting_open" so ON so."event_id" = e."id"
LEFT JOIN "register" r ON r."event_id" = e."id"
WHERE e."sitting_id" = e."id";

-- WHAT AN OPENING CHANGES, per stored sitting: next_opening is the seat's next opening, NULL for its
-- latest sitting; over says the seat opened a later sitting, so this one has ended, closed or not.
CREATE VIEW "sitting_next" AS
SELECT s."sitting_id" AS "sitting_id",
  ` + seatsNextOpeningSQL + ` AS "next_opening",
  ` + seatsNextOpeningSQL + ` IS NOT NULL AS "over"
FROM "sitting_state" s;

-- WHAT A CLOSE CHANGES, per stored sitting. closed is a sitting_close of the sitting's agent after its
-- opening and before that agent's next opening: a close belongs to the latest sitting its agent
-- opened before it. sat_through is a close of the agent after the opening and before the SEAT's next
-- opening — the sitting the pin, the retirement count and a debt's lapse read as over — and a sitting
-- whose opening names no agent is sat through (satThroughSQL).
CREATE VIEW "sitting_closed" AS
SELECT s."sitting_id" AS "sitting_id",
  EXISTS (SELECT 1 FROM "sitting_close" c
           WHERE c."agent_id" = s."agent_id" AND c."event_id" > s."sitting_id"
             AND c."event_id" < ` + agentsNextOpeningSQL + `) AS "closed",
  ` + satThroughSQL(`s."agent_id"`, `EXISTS (SELECT 1 FROM "sitting_close" c
           WHERE c."agent_id" = s."agent_id" AND c."event_id" > s."sitting_id"
             AND c."event_id" < COALESCE(`+seatsNextOpeningSQL+`, `+noLaterEvent+`))`) + ` AS "sat_through"
FROM "sitting_state" s;

-- WHAT AN ADMISSION CHANGES, per stored sitting: admitted is closed's rule for an envelope_admitted.
-- A seat the harness nudged is closed at its first stop and admitted after it: one sitting that
-- finished.
CREATE VIEW "sitting_admitted" AS
SELECT s."sitting_id" AS "sitting_id",
  EXISTS (SELECT 1 FROM "envelope_admitted" a
           WHERE a."agent_id" = s."agent_id" AND a."event_id" > s."sitting_id"
             AND a."event_id" < ` + agentsNextOpeningSQL + `) AS "admitted"
FROM "sitting_state" s;

-- EVERY DELIVERY BY THE RULES, one row per report_read in seat_delivery's column order: the seat and
-- the sitting on its event, the head its text was cut at, and for a lens whether it was the whole
-- report (wholeDeliverySQL's rule over the stored deliveries before it); NULL for a seat that is not
-- a lens. The report read's trigger stores its row, and the refresh oracle reads them all.
CREATE VIEW "seat_delivery_refresh" AS
SELECT r."event_id" AS "event_id", e."seat_id" AS "seat_id", e."sitting_id" AS "sitting_id", r."head" AS "head",
       CASE WHEN e."seat_id" IN (` + lensSeatsSQL() + `) THEN (` + wholeDeliveryOver(storedDeliveries, `r."event_id"`, `e."seat_id"`) + `) END AS "whole"
FROM "report_read" r JOIN "events" e ON e."id" = r."event_id";

-- EVERY SITTING BY THE RULES, one row per opening on the record in sitting_state's column order: the
-- opening off the events, and each end as its view gives it. The refresh oracle
-- (recordsql.SittingStateRefreshDiff) is its reader; an opening sitting_state does not hold has no ends.
CREATE VIEW "sitting_refresh" AS
SELECT o."sitting_id" AS "sitting_id", o."seat_id" AS "seat_id", o."sitting" AS "sitting", o."epoch" AS "epoch",
       o."agent_id" AS "agent_id",
       (SELECT v."next_opening" FROM "sitting_next" v WHERE v."sitting_id" = o."sitting_id") AS "next_opening",
       (SELECT v."over" FROM "sitting_next" v WHERE v."sitting_id" = o."sitting_id") AS "over",
       (SELECT v."closed" FROM "sitting_closed" v WHERE v."sitting_id" = o."sitting_id") AS "closed",
       (SELECT v."admitted" FROM "sitting_admitted" v WHERE v."sitting_id" = o."sitting_id") AS "admitted",
       (SELECT v."sat_through" FROM "sitting_closed" v WHERE v."sitting_id" = o."sitting_id") AS "sat_through"
FROM "sitting_opened" o;
`
}

// deliveryRows is where the whole-delivery rule (wholeDeliveryOver) reads a seat's deliveries and
// their sittings' ends: the FROM term of the seat's earlier rows and of its rows between two ids, each
// aliasing a delivery p and ending where the seat is compared; the column holding a row's sitting;
// and the relation holding a sitting's sat_through.
type deliveryRows struct {
	earlier, between, sitting, ends string
}

// computedDeliveries reads the deliveries off the bodies and each sitting's ends off agent_sitting.
var computedDeliveries = deliveryRows{
	earlier: `"report_read" p CROSS JOIN "events" pe ON pe."id" = p."event_id"
          WHERE pe."seat_id" = `,
	between: `"report_read" p JOIN "events" pe ON pe."id" = p."event_id"
                                   WHERE pe."seat_id" = `,
	sitting: `pe."sitting_id"`,
	ends:    `"agent_sitting"`,
}

// storedDeliveries reads the stored rows: seat_delivery and sitting_state.
var storedDeliveries = deliveryRows{
	earlier: `"seat_delivery" p
          WHERE p."seat_id" = `,
	between: `"seat_delivery" p
                                   WHERE p."seat_id" = `,
	sitting: `p."sitting_id"`,
	ends:    `"sitting_state"`,
}

// SittingStateRefreshDiff holds the stored sitting state and the stored deliveries, as the triggers
// kept them append by append, against the rules asked of the whole record at once, in one read
// transaction. It returns "" when they agree row for row, else what differs.
//
// EVERY SITTING IS NAMED FROM THE EVENTS, never from sitting_state, where a missing row would hide
// itself: sitting_refresh is one row per opening on the record, with each end by its view and no
// trigger in the way, so a sitting a trigger failed to store or to update stands out as the row that
// differs. The ends are read off the stored openings; where those agree with the events, every end is
// the rules' value, and where they do not, the opening that differs is reported. Every delivery is
// seat_delivery_refresh's: recomputed from report_read and its event, whole by wholeDeliverySQL's
// rule asked of the row's own id over the stored rows.
func SittingStateRefreshDiff(db *sql.DB) (string, error) {
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	stored, err := rowStrings(tx, `SELECT * FROM "sitting_state" ORDER BY "sitting_id"`)
	if err != nil {
		return "", err
	}
	ruled, err := rowStrings(tx, `SELECT * FROM "sitting_refresh" ORDER BY "sitting_id"`)
	if err != nil {
		return "", err
	}
	out := rowsDiff("sitting_state", stored, ruled)

	delivered, err := rowStrings(tx, `SELECT * FROM "seat_delivery" ORDER BY "event_id"`)
	if err != nil {
		return "", err
	}
	recomputed, err := rowStrings(tx, `SELECT * FROM "seat_delivery_refresh" ORDER BY "event_id"`)
	if err != nil {
		return "", err
	}
	out = append(out, rowsDiff("seat_delivery", delivered, recomputed)...)
	return strings.Join(out, "\n"), nil
}

// rowsDiff is each row of table's stored rows the rules do not give and each row the rules give that
// is not stored, one line each; both are in key order with the key first.
func rowsDiff(table string, stored, ruled []string) []string {
	held := map[string]bool{}
	for _, s := range ruled {
		held[s] = true
	}
	var out []string
	for _, s := range stored {
		if !held[s] {
			out = append(out, fmt.Sprintf("%s stores %s, which the rules do not give", table, s))
		}
		delete(held, s)
	}
	for _, s := range ruled {
		if held[s] {
			out = append(out, fmt.Sprintf("%s does not store %s, which the rules give", table, s))
		}
	}
	return out
}

// rowStrings is every row query returns, one string each.
func rowStrings(tx *sql.Tx, query string) ([]string, error) {
	rows, err := tx.Query(query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []string
	for rows.Next() {
		v := make([]any, len(cols))
		p := make([]any, len(cols))
		for i := range v {
			p[i] = &v[i]
		}
		if err := rows.Scan(p...); err != nil {
			return nil, err
		}
		out = append(out, fmt.Sprint(v))
	}
	return out, rows.Err()
}
