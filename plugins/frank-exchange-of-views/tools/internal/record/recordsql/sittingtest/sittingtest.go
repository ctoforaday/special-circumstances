// Package sittingtest is the rules of a sitting's ends and of a delivery's row STATED A SECOND TIME,
// outside every shipped binary, to validate what the triggers store: in tests, and to validate a
// migration.
//
// The record keeps two stored projections by trigger, sitting_state (one row per opening) and
// seat_delivery (one row per report read), and every reader of a sitting's ends or a delivery's row
// reads them (recordsql.SittingStateDDL, and the agent_sitting, report_delivery and area_change
// views). The triggers write what recordsql's rule views give, so nothing inside recordsql can show
// that a rule there is wrong: the stored rows follow it. This package asks the same questions of the
// events and the body tables alone, in SQL text of its own.
//
// IT SHARES NOTHING WITH THE PRODUCT'S SQL. It imports neither recordsql nor record, reads no view and
// neither stored table to answer a rule, and every rule is written out here in full. The roster's lens
// seats are data, read from seatclass. A rule changed in recordsql and not here, or here and not
// there, is a difference Diff reports.
//
// No seat-side binary links it (pluginparity's migrate confinement): a second statement of the rules
// a binary could answer from is a second answer, and the record has one.
package sittingtest

import (
	"database/sql"
	"fmt"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// openingsSQL is the head of both rules statements: every sitting on the record with its ends.
//
// AN OPENING is an event whose sitting_id is its own id, and its sitting is named by that id. The
// sitting belongs to the seat its harness bracket names, else to the seat on its envelope; its agent
// is the one its bracket or its register names, none where it names none or names the empty string.
//
// A SITTING'S ENDS, each an id comparison over the rows as they stand:
//
//   - next_opening: the seat's first opening after this one; none for the seat's latest sitting.
//   - closed: a sitting_close of the sitting's agent after the opening, with no opening of that agent
//     between the two: a close is the latest sitting its agent opened before it. admitted is the same
//     for an envelope_admitted. A sitting with no agent holds neither.
//   - sat_through: the agent's first close after the opening precedes the seat's next opening, or
//     there is a close and no next opening. A sitting with no agent is sat through.
const openingsSQL = `WITH "opening" AS MATERIALIZED (
  SELECT e."id" AS "sitting_id",
         COALESCE(NULLIF(b."seat_id", ''), e."seat_id") AS "seat_id",
         e."sitting" AS "sitting",
         e."epoch" AS "epoch",
         COALESCE(NULLIF(b."agent_id", ''), NULLIF(g."agent_id", '')) AS "agent_id"
  FROM "events" e
  LEFT JOIN "sitting_open" b ON b."event_id" = e."id"
  LEFT JOIN "register" g ON g."event_id" = e."id"
  WHERE e."sitting_id" = e."id"
), "ends" AS MATERIALIZED (
  SELECT o."sitting_id" AS "sitting_id", o."seat_id" AS "seat_id", o."sitting" AS "sitting", o."epoch" AS "epoch",
         o."agent_id" AS "agent_id",
         (SELECT MIN(n."sitting_id") FROM "opening" n
           WHERE n."seat_id" = o."seat_id" AND n."sitting_id" > o."sitting_id") AS "next_opening",
         EXISTS (SELECT 1 FROM "sitting_close" c
                  WHERE c."agent_id" = o."agent_id" AND c."event_id" > o."sitting_id"
                    AND NOT EXISTS (SELECT 1 FROM "opening" again
                                     WHERE again."agent_id" = o."agent_id"
                                       AND again."sitting_id" > o."sitting_id" AND again."sitting_id" < c."event_id")) AS "closed",
         EXISTS (SELECT 1 FROM "envelope_admitted" a
                  WHERE a."agent_id" = o."agent_id" AND a."event_id" > o."sitting_id"
                    AND NOT EXISTS (SELECT 1 FROM "opening" again
                                     WHERE again."agent_id" = o."agent_id"
                                       AND again."sitting_id" > o."sitting_id" AND again."sitting_id" < a."event_id")) AS "admitted",
         (SELECT MIN(c."event_id") FROM "sitting_close" c
           WHERE c."agent_id" = o."agent_id" AND c."event_id" > o."sitting_id") AS "first_close"
  FROM "opening" o
), "sitting" AS MATERIALIZED (
  SELECT n."sitting_id" AS "sitting_id", n."seat_id" AS "seat_id", n."sitting" AS "sitting", n."epoch" AS "epoch",
         n."agent_id" AS "agent_id", n."next_opening" AS "next_opening", n."closed" AS "closed", n."admitted" AS "admitted",
         CASE WHEN n."agent_id" IS NULL THEN 1
              WHEN n."first_close" IS NULL THEN 0
              WHEN n."next_opening" IS NULL THEN 1
              ELSE n."first_close" < n."next_opening" END AS "sat_through"
  FROM "ends" n
)`

// sittingsSQL is one row per opening on the record, in sitting_state's column order.
const sittingsSQL = openingsSQL + `
SELECT s."sitting_id", s."seat_id", s."sitting", s."epoch", s."agent_id", s."next_opening", s."closed", s."admitted", s."sat_through"
FROM "sitting" s
ORDER BY s."sitting_id"`

// deliveriesSQL is one row per report_read on the record, in seat_delivery's column order: the seat
// and the sitting on its event, and the head its text was cut at.
//
// WHOLE is a lens's, and no other seat's row holds one: whether the delivery was the whole report.
// It was when fewer than two earlier deliveries to the lens count, or when a position that names the
// lens was upheld before it with no delivery to the lens between the ruling and this one. An earlier
// delivery counts when the sitting it stands in was sat through, and a delivery in no sitting counts.
//
// %s is the roster's lens seats, quoted and comma-separated.
const deliveriesSQL = openingsSQL + `, "delivery" AS MATERIALIZED (
  SELECT r."event_id" AS "event_id", e."seat_id" AS "seat_id", e."sitting_id" AS "sitting_id", r."head" AS "head",
         CASE WHEN e."sitting_id" IS NULL THEN 1
              ELSE (SELECT s."sat_through" FROM "sitting" s WHERE s."sitting_id" = e."sitting_id") END AS "counts"
  FROM "report_read" r
  JOIN "events" e ON e."id" = r."event_id"
)
SELECT d."event_id", d."seat_id", d."sitting_id", d."head",
       CASE WHEN d."seat_id" IN (%s) THEN
         (SELECT COUNT(*) FROM "delivery" p
           WHERE p."seat_id" = d."seat_id" AND p."event_id" < d."event_id" AND p."counts") < 2
         OR EXISTS (SELECT 1 FROM "motion_rule_position" u
                     WHERE u."ruling" = 'upheld' AND u."lens" = d."seat_id" AND u."event_id" < d."event_id"
                       AND NOT EXISTS (SELECT 1 FROM "delivery" p
                                        WHERE p."seat_id" = d."seat_id"
                                          AND p."event_id" > u."event_id" AND p."event_id" < d."event_id"))
       END AS "whole"
FROM "delivery" d
ORDER BY d."event_id"`

// The stored rows, each table in its own column order and in key order.
const (
	storedSittingsSQL = `SELECT "sitting_id", "seat_id", "sitting", "epoch", "agent_id", "next_opening", "closed", "admitted", "sat_through"
FROM "sitting_state" ORDER BY "sitting_id"`
	storedDeliveriesSQL = `SELECT "event_id", "seat_id", "sitting_id", "head", "whole" FROM "seat_delivery" ORDER BY "event_id"`
)

// Diff holds the stored sitting state and the stored deliveries of the record db opens, as the
// triggers kept them append by append, against the rules asked of the whole record at once, in one
// read transaction. It returns "" when they agree row for row, else one line per row that differs,
// naming the side that holds it.
//
// EVERY SITTING IS NAMED FROM THE EVENTS and every delivery from report_read, never from the stored
// tables, where a missing row would hide itself: a sitting or a delivery a trigger did not store is
// a row the rules give and the table does not hold.
func Diff(db *sql.DB) (string, error) {
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	var out []string
	for _, side := range []struct{ table, stored, rules string }{
		{"sitting_state", storedSittingsSQL, sittingsSQL},
		{"seat_delivery", storedDeliveriesSQL, fmt.Sprintf(deliveriesSQL, lensSeats())},
	} {
		stored, err := rowsOf(tx, side.stored)
		if err != nil {
			return "", fmt.Errorf("reading %s: %w", side.table, err)
		}
		ruled, err := rowsOf(tx, side.rules)
		if err != nil {
			return "", fmt.Errorf("asking the rules of every row of %s: %w", side.table, err)
		}
		out = append(out, differing(side.table, stored, ruled)...)
	}
	return strings.Join(out, "\n"), nil
}

// lensSeats is the roster's lens seats as quoted words, comma-separated.
func lensSeats() string {
	seats := seatclass.SeatsOfRole("lens")
	words := make([]string, len(seats))
	for i, id := range seats {
		words[i] = "'" + strings.ReplaceAll(id, "'", "''") + "'"
	}
	return strings.Join(words, ",")
}

// differing is each stored row of table the rules do not give and each row the rules give that table
// does not store, one line each.
func differing(table string, stored, ruled []string) []string {
	given := map[string]int{}
	for _, r := range ruled {
		given[r]++
	}
	var out []string
	for _, s := range stored {
		if given[s] > 0 {
			given[s]--
			continue
		}
		out = append(out, fmt.Sprintf("%s stores %s, which the rules do not give", table, s))
	}
	for _, r := range ruled {
		if given[r] > 0 {
			given[r]--
			out = append(out, fmt.Sprintf("%s does not store %s, which the rules give", table, r))
		}
	}
	return out
}

// rowsOf is every row query returns, one string each, a text column as its text.
func rowsOf(tx *sql.Tx, query string) ([]string, error) {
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
		for i := range v {
			if b, ok := v[i].([]byte); ok {
				v[i] = string(b)
			}
		}
		out = append(out, fmt.Sprint(v))
	}
	return out, rows.Err()
}
