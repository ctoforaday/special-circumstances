package recordsql

import (
	"database/sql"
	"fmt"
	"strings"
)

// GapStateDDL is the stored state of every gap — gap_state — and what maintains it: the marker
// triggers that name the gaps an append touches, the refresh rules (the gap_refresh view), the flush
// trigger that runs them once per append, and the two refusals that keep every state the rules
// fold one the write path can reach.
//
// A STORED PROJECTION, MAINTAINED BY TRIGGER (plans/record-sqlite.md, "a stored projection"). Folding
// every gap's closures, docket, remands, grades and evidence demand from the bodies at every read
// costs the board, the work list and every open-gap question the whole fold. gap_state holds the
// fold's result per gap, and the gap view (ViewsDDL) joins it to the mint and its event. It holds no fact of its own: events is the log, a migration replays every event through
// these triggers, and the source's gap_state is never carried.
//
// TWO STAGES, BECAUSE A TRIGGER'S PROGRAM IS COMPILED INTO EVERY STATEMENT THAT FIRES IT. A refresh
// written into each body table's trigger compiles into every insert on that table, gap-changing or
// not (measured 2026-11-06: +3–6 ms on 15–34% of appends). So each body trigger only names the gaps
// its row can change (gap_dirty), and InsertTx, at the end of the append, inserts the gap_flush row
// when any gap is named; its trigger runs gap_refresh over the named gaps and clears both tables. An
// append that changes no gap compiles one EXISTS and no refresh.
//
// THE RULES ARE ASKED OF THE NAMED GAPS ONLY. gap_refresh answers each column per gap, through the
// statements every other reader reads: evidence_anchor, the remand view, and demand_reach's arms
// rendered over the named gaps (demandReachSQL); the materiality rule is one Go expression
// (materialSQL) gap_refresh renders. Each read is driven from the named gaps
// through an index, so a refresh costs the same on a record of any size. The rules are DDL: the
// event-schema epoch's DDL hash covers them.
var GapStateDDL = `
-- ONE ROW PER GAP: the gap view's columns that change after the mint, as the record now holds them.
-- minted_event is the gap's mint event; closed_event is its first closing act, of any arm (a close, a
-- closing docket ruling), which the window index asks of a point in the
-- record; every other column is the gap view's column of that name.
CREATE TABLE "gap_state" (
  "minted_event"            INTEGER PRIMARY KEY,
  "gap_id"                  TEXT NOT NULL UNIQUE,
  "close_event"             INTEGER,
  "bench_close_event"       INTEGER,
  "closed_by_bench"         INTEGER,
  "bench_closed_last"       INTEGER,
  "open"                    INTEGER NOT NULL,
  "minted_by"               TEXT NOT NULL,
  "current_severity"        TEXT,
  "current_likelihood"      TEXT,
  "current_impact"          TEXT,
  "current_complexity_cost" TEXT,
  "evidence_answered"       INTEGER,
  "awaiting_evidence"       INTEGER,
  "answers_retired_event"   INTEGER,
  "unruled_docket_filed"    INTEGER,
  "docket_direction"        TEXT,
  "docket_settled"          TEXT,
  "material"                INTEGER,
  "remanded"                INTEGER,
  "unruled_docket_motion"   TEXT,
  "closed_event"            INTEGER,
  "standing_docketing"      TEXT,
  "standing_docketing_at"   INTEGER,
  "amend_event"             INTEGER,
  "current_problem"         TEXT,
  "current_required_fix"    TEXT,
  "current_acceptance_check" TEXT,
  "current_fix_new"         TEXT,
  "current_fix_basis"       TEXT
) STRICT;
-- The open gaps, in mint order: the dispatch's open-gap fold and every "is anything open" question.
CREATE INDEX "gap_state_open" ON "gap_state" ("minted_event") WHERE "open";

-- THE GAPS THE APPEND IN FLIGHT HAS TOUCHED. Empty between appends: the flush clears it.
CREATE TABLE "gap_dirty" (
  "gap_id" TEXT PRIMARY KEY
) STRICT, WITHOUT ROWID;

-- THE FLUSH: InsertTx inserts its one row at the end of an append that touched a gap, and the row's
-- trigger refreshes the touched gaps and removes it.
CREATE TABLE "gap_flush" (
  "id" INTEGER PRIMARY KEY CHECK ("id" = 1)
) STRICT;

CREATE TRIGGER "gap_flush_refresh" AFTER INSERT ON "gap_flush" BEGIN
  INSERT OR REPLACE INTO "gap_state" SELECT * FROM "gap_refresh";
  DELETE FROM "gap_dirty";
  DELETE FROM "gap_flush";
END;

-- A DOCKET RULING ANSWERS A STANDING DOCKETING. Every docket ruling is the bench's and names the
-- docketing it answers (docketing_id), which stands: on the record, and no act written after it ends
-- it (concededSQL). A ruling with none behind it would change a gap only once a later row named it,
-- retroactively, and is refused for every writer.
CREATE TRIGGER "motion_rule_docket_answers_a_filing" BEFORE INSERT ON "motion_rule_docket"
WHEN NEW."docketing_id" IS NULL OR NOT EXISTS (
  SELECT 1 FROM "docketing" dk
  WHERE dk."docketing_id" = NEW."docketing_id"
    AND NOT ` + docketingConcededSQL + `)
BEGIN
  SELECT RAISE(ABORT, 'a docket ruling answers a standing docketing: none stands behind this ruling — no docketing on the record has this id, or a party conceded it, or a close or an amend of its gap, or the bench''s application or the author''s accept on a gap about its gap, ended it');
END;
-- AND A FILING COMES BEFORE ITS RULING: a docket filing whose motion id a ruling already answers is refused.
CREATE TRIGGER "motion_docket_precedes_its_ruling" BEFORE INSERT ON "motion_docket"
WHEN EXISTS (
  SELECT 1 FROM "motion" mo
  JOIN "motion_rule" mr ON mr."motion_id" = mo."motion_id"
  WHERE mo."event_id" = NEW."event_id")
BEGIN
  SELECT RAISE(ABORT, 'a docket motion is filed before it is ruled on: a ruling already answers this motion id');
END;
` + gapMarkerTriggersSQL()

// docketingConcededSQL is whether an act written after docketing dk's row ended it unruled
// (concededSQL): a party's concession; the gap's non-carry close; and, but at grade movement, an
// amend of the gap, the bench's for-raiser application on a gap about it, or the author's accept on a
// gap about it. The trigger motion_rule_docket_answers_a_filing's predicate and DocketingStandsSQL's,
// one expression.
var docketingConcededSQL = concededSQL(`dk."gap_id"`, `dk."event_id"`, `dk."motion_id"`, `dk."cause" <> 'grade_movement'`, amendedOrAppliedAtSQL(`dk."gap_id"`),
	authorAcceptedAfterSQL(`dk."gap_id"`, `dk."event_id"`, authorSeatSQL(`dk."gap_id"`)))

// DocketingStandsSQL is whether docketing ?1 stands: on the record, named by no ruling, and ended by
// no act written after it (docketingConcededSQL) — the predicate the trigger
// motion_rule_docket_answers_a_filing holds a ruling to, asked of the docketing itself, and
// record.Docketing.Standing's twin. An indexed read, where the stream's fold is a replay.
var DocketingStandsSQL = `SELECT EXISTS (SELECT 1 FROM "docketing" dk
  WHERE dk."docketing_id" = ?1
    AND NOT EXISTS (SELECT 1 FROM "motion_rule_docket" rd WHERE rd."docketing_id" = dk."docketing_id")
    AND NOT ` + docketingConcededSQL + `)`

// reportAuthorSeat is the seat that authors every report subject: blue's responding seat, which
// record.authorOf returns for a subject in the report.
const reportAuthorSeat = "blue-respond"

// authorSeatSQL is the seat of the author of the subject gap stands on (an SQL expression naming a
// gap id): on a gap about a gap, that gap's minter; else blue's responding seat. record.authorOf's
// twin.
func authorSeatSQL(gap string) string {
	return `(SELECT CASE WHEN am."about_kind" = 'gap'
         THEN (SELECT ae."seat_id" FROM "mint" ag JOIN "events" ae ON ae."id" = ag."event_id" WHERE ag."gap_id" = am."about_ref")
         ELSE '` + reportAuthorSeat + `' END
       FROM "mint" am WHERE am."gap_id" = ` + gap + `)`
}

// authorAcceptTables is every body an author's --accept of the raiser's statement writes, carrying
// answers and accepted.
var authorAcceptTables = []string{"blue_edit", "retire", "regrade", "amend"}

// concededSQL is whether an act written after event `after` ends the docketing or proposal standing
// on gap with no ruling (each an SQL expression): the gap's non-carry close; the raiser's act taking
// motion (accepts), where one is held; the author's act answering the gap with accepted after `after`
// (authorAccepted: authorAcceptedAfterSQL, or a comparison with authorAcceptedAtSQL's place asked once
// per gap), under the seat of the gap's author, so the bench's application never matches; and, where
// amendEnds holds (every reader but a grade-movement docketing's), an amend or an application after
// `after`: amendedOrApplied is the place of the latest (amendedOrAppliedAtSQL) — an amend of the gap,
// by any writer, a change to the demand the parties stated against; the bench's for-raiser application
// on a gap about the gap; or the author's accept of a raiser's statement on a gap about the gap.
func concededSQL(gap, after, motion, amendEnds, amendedOrApplied, authorAccepted string) string {
	return `(EXISTS (SELECT 1 FROM "close" c
                    WHERE c."gap_id" = ` + gap + ` AND c."event_id" > ` + after + ` AND c."carried_from" IS NULL)
    OR EXISTS (SELECT 1 FROM "regrade" ra WHERE ra."accepts" = ` + motion + ` AND ra."event_id" > ` + after + `)
    OR (` + amendEnds + ` AND ` + amendedOrApplied + ` > ` + after + `)
    OR ` + authorAccepted + `)`
}

// authorAcceptedAfterSQL is whether an act of authorSeat's answering gap with accepted is written
// after event `after` (each an SQL expression): one EXISTS per authorAcceptTables row, OR'd, each read
// through that table's answers index.
func authorAcceptedAfterSQL(gap, after, authorSeat string) string {
	arms := make([]string, len(authorAcceptTables))
	for i, t := range authorAcceptTables {
		arms[i] = fmt.Sprintf(`EXISTS (SELECT 1 FROM "%[1]s" x JOIN "events" xe ON xe."id" = x."event_id"
               WHERE x."answers" = %[2]s AND x."event_id" > %[3]s AND x."accepted" AND xe."seat_id" = %[4]s)`, t, gap, after, authorSeat)
	}
	return strings.Join(arms, `
    OR `)
}

// authorAcceptedAtSQL is the place of authorSeat's latest act answering gap with accepted (an SQL
// expression), 0 with none: authorAcceptedAfterSQL's arms as one place, which gap_refresh asks once per
// gap where its proposal and its docketing each compare against it.
func authorAcceptedAtSQL(gap, authorSeat string) string {
	arms := make([]string, len(authorAcceptTables))
	for i, t := range authorAcceptTables {
		arms[i] = fmt.Sprintf(`COALESCE((SELECT max(x."event_id") FROM "%[1]s" x JOIN "events" xe ON xe."id" = x."event_id"
        WHERE x."answers" = %[2]s AND x."accepted" AND xe."seat_id" = %[3]s), 0)`, t, gap, authorSeat)
	}
	return `max(` + strings.Join(arms, `,
      `) + `)`
}

// amendedOrAppliedAtSQL is the place of the latest act that ends what stands on gap by an amend or an
// application (an SQL expression), 0 where none is written: its latest amend; the bench's latest
// for-raiser application on a gap about it (benchAppliedAtSQL); or the author's latest accept on a gap
// about it (authorTookAtSQL). An application restates no demand: only the amend is a restating. Each
// reads an index: amend_gap, and the two helpers'.
func amendedOrAppliedAtSQL(gap string) string {
	return `max(COALESCE((SELECT max(xa."event_id") FROM "amend" xa WHERE xa."gap_id" = ` + gap + `), 0),
      COALESCE(` + benchAppliedAtSQL(gap) + `, 0),
      COALESCE(` + authorTookAtSQL(gap) + `, 0))`
}

// authorTookAtSQL is the place of the author's latest accept of a raiser's statement on a gap about gap
// (an SQL expression), NULL with none: a regrade of gap with accepted, answering a gap whose mint is
// about gap, written by gap's minter — the author of every gap about gap. The answered gap's mint is
// read as record.concessions reads it, so the twins agree on a raw row validate refuses
// (record.requireGapAnswers holds a regrade's answers to a gap about the gap it regrades).
// It ends what stands on gap whatever the accept writes, under the end rule the bench's application
// shares (picked 2026-12-09); the accept's amend of gap, written first where it writes both, ends it as
// any amend does. The bench's regrade in its application is not the minter's. Read through regrade_gap
// and the mints' UNIQUE gap_id.
func authorTookAtSQL(gap string) string {
	return `(SELECT max(xr."event_id") FROM "regrade" xr JOIN "events" xe ON xe."id" = xr."event_id"
           JOIN "mint" ha ON ha."gap_id" = xr."answers"
           JOIN "mint" mg ON mg."gap_id" = xr."gap_id" JOIN "events" me ON me."id" = mg."event_id"
           WHERE xr."gap_id" = ` + gap + ` AND xr."accepted" AND ha."about_kind" = 'gap' AND ha."about_ref" = xr."gap_id"
             AND xe."seat_id" = me."seat_id")`
}

// benchAppliedAtSQL is the place of the bench's latest application of a raiser's statement on a gap
// about gap (an SQL expression), NULL with none: a docket ruling for the raiser whose word is the text side's
// (record.Positions.AnswerWord: repaired, the ruling's applied cell), on a docketing of a gap whose
// mint is about gap. It ends what stands on gap as an amend of it does, whatever acts the ruling's
// transaction writes — an amend, a regrade, or none where gap already carries the statement (picked
// 2026-12-09). A bench regrade outside that cell — a restore at grade movement, a held regrade
// applied — is no application to gap and ends nothing. Read through mint_about, docketing_gap and
// the ruling's UNIQUE docketing_id.
func benchAppliedAtSQL(gap string) string {
	return `(SELECT max(br."event_id") FROM "mint" bm
           JOIN "docketing" bd ON bd."gap_id" = bm."gap_id"
           JOIN "motion_rule_docket" br ON br."docketing_id" = bd."docketing_id"
           WHERE bm."about_kind" = 'gap' AND bm."about_ref" = ` + gap + `
             AND br."sided_with" = 'raiser' AND br."disposition" = 'repaired')`
}

// gapMarker is one body table whose rows can change a gap's state, and the gaps a new row can change:
// an SQL SELECT of gap ids over NEW.
type gapMarker struct {
	table, gaps string
}

// reachingSQL is the gaps whose evidence demand reaches anchor (an SQL expression over NEW): an act on
// the anchor — placing it, taking it out (a retire, or a cut of its sentence), checking it — can meet
// or unmeet each one's demand.
func reachingSQL(anchor string) string {
	return `SELECT "gap_id" FROM "demand_reach" WHERE "anchor" = ` + anchor
}

// acceptsGapSQL is the gap of the docket motion a new row takes (NEW."accepts"), none where it takes
// none.
const acceptsGapSQL = `SELECT md."gap_id" FROM "motion" mo JOIN "motion_docket" md ON md."event_id" = mo."event_id"
      WHERE mo."motion_id" = NEW."accepts"`

// answersGapSQL is the gap a new row answers (NEW."answers"), none where it answers none.
const answersGapSQL = `SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL`

// gapMarkers is every body table whose insert can change a gap's state, and the gaps it touches.
//
// A motion ruling's docket arm (motion_rule_docket) names the docketing it answers, every docket
// ruling being the bench's: its marker names the docketing's gap, whose proposal the ruling answers
// where the docketing holds one. A petition's ruling changes no gap, and a position's names its gaps
// in motion_rule_position_gap_ids.
func gapMarkers() []gapMarker {
	m := []gapMarker{
		// The gap minted.
		{"mint", `SELECT NEW."gap_id"`},
		// A close closes its gap; one taking a motion (accepts) answers that motion's gap's proposal.
		{"close", `SELECT NEW."gap_id" UNION ` + acceptsGapSQL},
		// A regrade moves its gap's grades; one taking a motion answers that motion's gap's proposal; one
		// answering a gap about its gap may end the docketing standing on that gap, and, the author's
		// accept, ends what stands on its own gap.
		{"regrade", `SELECT NEW."gap_id" UNION ` + acceptsGapSQL + ` UNION ` + answersGapSQL},
		// An amend restates the gap's wording, ending the proposal standing on it and the docketing but at
		// grade movement, and may answer a gap about it.
		{"amend", `SELECT NEW."gap_id" UNION ` + answersGapSQL},
		// The author's edit or retire answering a gap may concede the docketing standing on it.
		{"blue_edit", answersGapSQL},
		{"retire", answersGapSQL},
		// A docket filing stands unruled on its gap.
		{"motion_docket", `SELECT NEW."gap_id"`},
		// A docketing stands on its gap.
		{"docketing", `SELECT NEW."gap_id"`},
		// A bench ruling answers its docketing: the gap's standing docketing, and a closing or remanding
		// disposition; on a gap about a gap, its application ends what stands on that gap
		// (benchAppliedAtSQL), with or without an act of its own on it.
		{"motion_rule_docket", `SELECT dk."gap_id" FROM "docketing" dk WHERE dk."docketing_id" = NEW."docketing_id"
      UNION SELECT m."about_ref" FROM "docketing" dk JOIN "mint" m ON m."gap_id" = dk."gap_id"
      WHERE dk."docketing_id" = NEW."docketing_id" AND m."about_kind" = 'gap'`},
		// An upheld position remands every gap it lists.
		{"motion_rule_position_gap_ids", `SELECT NEW."value"`},
		// A retire takes the anchor out: the gaps it answers and the gaps whose demand reaches it. It moves
		// no gap's marker arm (met's arm 4 reads only a cut), so it names no lineage.
		{"retire_anchors", `SELECT "answers" FROM "evidence_anchor" WHERE "anchor_id" = NEW."value" AND "answers" IS NOT NULL
      UNION ` + reachingSQL(`NEW."value"`)},
		// A cut takes the anchor out with its sentence: the gaps it answers, the gaps whose demand reaches
		// it, and, for a gap's own marker, the gap (met's arm 4).
		{"blue_edit_removed_anchors", `SELECT "answers" FROM "evidence_anchor" WHERE "anchor_id" = NEW."value" AND "answers" IS NOT NULL
      UNION ` + reachingSQL(`NEW."value"`) + `
      UNION SELECT "gap_id" FROM "mint" WHERE "gap_id" = NEW."value"`},
	}
	for _, t := range EvidenceTables {
		// Placing an anchor answers the gap it names, and is the anchor every reaching gap's check reads.
		m = append(m, gapMarker{t.Table, `SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL
      UNION ` + reachingSQL(`NEW."`+t.IDColumn+`"`)})
		// A check of an anchor meets or unmeets the demand of every gap reaching it.
		m = append(m, gapMarker{t.CheckTable, reachingSQL(`NEW."` + t.CheckIDColumn + `"`)})
	}
	return m
}

// gapMarkerTriggersSQL is one AFTER INSERT trigger per gapMarkers row: it names the row's gaps in
// gap_dirty, and does nothing else.
func gapMarkerTriggersSQL() string {
	var b strings.Builder
	for _, m := range gapMarkers() {
		fmt.Fprintf(&b, `CREATE TRIGGER "gap_dirty_%[1]s" AFTER INSERT ON "%[1]s" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION %[2]s) WHERE "x" IS NOT NULL;
END;
`, m.table, m.gaps)
	}
	return b.String()
}

// GapRefreshViewDDL is the gap view's rules asked of the gaps in gap_dirty: one row per named gap, in
// gap_state's column order. It reads nothing outside an append in flight — gap_dirty is empty
// between appends — and the flush trigger is its one reader.
//
// EACH QUESTION IS ASKED PER GAP, through the index that answers it, and each set the rules share
// (the demand's reach, the checks of the anchors it reaches, the bench's closing rulings) is
// materialized once for the named gaps.
func GapRefreshViewDDL() string {
	return `
-- THE GAP VIEW'S RULES, ASKED OF THE GAPS THE APPEND IN FLIGHT TOUCHED (gap_dirty), one row each in
-- gap_state's column order. The flush trigger is its one reader; between appends it reads nothing.
-- recordsql.GapStateDDL says why the state is stored.
CREATE VIEW "gap_refresh" AS
WITH "d0" AS MATERIALIZED (
  SELECT m."gap_id" AS "gap_id", m."event_id" AS "minted", m."check_kind" AS "check_kind", m."class_material" AS "class_material",
    ` + authorSeatSQL(`m."gap_id"`) + ` AS "author_seat",
    -- WHERE THE GAP WAS LAST AMENDED, OR A STATEMENT ON A GAP ABOUT IT LAST APPLIED — the bench's
    -- for-raiser application or the author's accept — which ends what stands on it but a grade-movement
    -- docketing (concededSQL).
    ` + amendedOrAppliedAtSQL(`m."gap_id"`) + ` AS "amended_or_applied_at"
  FROM "gap_dirty" g CROSS JOIN "mint" m ON m."gap_id" = g."gap_id"
),
"d" AS MATERIALIZED (
  -- WHERE THE GAP'S AUTHOR LAST ANSWERED IT WITH ACCEPTED, which ends what stands on it (concededSQL):
  -- asked once per gap, where the proposal and the docketing each compare against it.
  SELECT d0.*, ` + authorAcceptedAtSQL(`d0."gap_id"`, `d0."author_seat"`) + ` AS "accepted_at" FROM "d0"
),
"bench" AS MATERIALIZED (
  -- THE BENCH'S CLOSING RULINGS on each gap: a ruling of a docketing on the gap whose disposition
  -- closes. The gap rides the docketing, not the ruling; every docket ruling names its docketing.
  SELECT dk."gap_id" AS "gap_id", rd."event_id" AS "event_id"
  FROM "d"
  CROSS JOIN "docketing" dk ON dk."gap_id" = "d"."gap_id"
  CROSS JOIN "motion_rule_docket" rd ON rd."docketing_id" = dk."docketing_id"
  JOIN "enum_disposition" x ON x."value" = rd."disposition"
  WHERE x."closes"
),
"closure" AS MATERIALIZED (
  -- HOW EACH GAP CLOSED: the last close, and the first; the last close that is not a carry; the
  -- bench's last and first closing ruling.
  SELECT "d"."gap_id" AS "gap_id", "d"."minted" AS "minted", "d"."check_kind" AS "check_kind",
    "d"."class_material" AS "class_material",
    (SELECT max(c."event_id") FROM "close" c WHERE c."gap_id" = "d"."gap_id")                          AS "close_event",
    (SELECT min(c."event_id") FROM "close" c WHERE c."gap_id" = "d"."gap_id")                          AS "close_first",
    (SELECT max(c."event_id") FROM "close" c WHERE c."gap_id" = "d"."gap_id" AND c."carried_from" IS NULL) AS "close_judged",
    (SELECT max(b."event_id") FROM "bench" b WHERE b."gap_id" = "d"."gap_id")                          AS "bench_event",
    (SELECT min(b."event_id") FROM "bench" b WHERE b."gap_id" = "d"."gap_id")                          AS "first_bench",
    -- THE PROPOSAL STANDING: the newest docket filing on the gap that no ruling names and no act
    -- written after it ends (concededSQL). Asked per motion, never as a count (#1201).
    (SELECT max(md."event_id") FROM "motion_docket" md JOIN "motion" mo ON mo."event_id" = md."event_id"
      WHERE md."gap_id" = "d"."gap_id"
        AND NOT EXISTS (SELECT 1 FROM "motion_rule" mr WHERE mr."motion_id" = mo."motion_id")
        AND NOT ` + concededSQL(`md."gap_id"`, `md."event_id"`, `mo."motion_id"`, `1`, `"d"."amended_or_applied_at"`, `"d"."accepted_at" > md."event_id"`) + `) AS "filed",
    -- THE DOCKETING STANDING: the newest docketing on the gap that no ruling names and no act written
    -- after it ends — a party's concession; the gap's non-carry close; and, but at grade movement, whose
    -- question is the grades and not the demand, an amend of the gap, the bench's for-raiser application
    -- on a gap about it, or the author's accept on a gap about it. A carry restates an earlier epoch's
    -- closure and answers no docketing (record.docketingsAt states the same rule).
    (SELECT max(dk."event_id") FROM "docketing" dk
      WHERE dk."gap_id" = "d"."gap_id"
        AND NOT EXISTS (SELECT 1 FROM "motion_rule_docket" rd WHERE rd."docketing_id" = dk."docketing_id")
        AND NOT ` + concededSQL(`dk."gap_id"`, `dk."event_id"`, `dk."motion_id"`, `dk."cause" <> 'grade_movement'`, `"d"."amended_or_applied_at"`, `"d"."accepted_at" > dk."event_id"`) + `) AS "docketed"
  FROM "d"
),
"k" AS MATERIALIZED (
  -- THE LENS'S CLOSING ACTS beside the bench's (red_first, red_last). judged is the last closing act
  -- that is not a carry.
  SELECT c.*,
    COALESCE(c."close_event", c."bench_event") IS NULL                      AS "open",
    c."close_first"                                                         AS "red_first",
    c."close_event"                                                         AS "red_last",
    max(COALESCE(c."close_judged", 0), COALESCE(c."bench_event", 0))        AS "judged"
  FROM "closure" c
),
"reach" AS MATERIALIZED (
  -- THE ANCHOR EACH NAMED GAP'S DEMAND REACHES: demand_reach's rows, over the named gaps.
  ` + demandReachSQL(`"d" CROSS JOIN "mint" h ON h."gap_id" = "d"."gap_id"`) + `
),
"answered" AS MATERIALIZED (
  -- THE EVIDENCE ANCHORS PLACED AS EACH NAMED GAP'S ANSWER: how many, how many are out of the report
  -- (anchor_removal: retired, or cut with their sentence) and the last removal, and how many stand
  -- live of the gap's own check kind. The IN reaches each placing table's
  -- answers index; the join alone materializes every anchor on the record.
  SELECT "d"."gap_id" AS "gap_id", count(*) AS "placed", count(ea."retired_event") AS "retired",
         max(ea."retired_event") AS "last_retired",
         sum(ea."retired_event" IS NULL AND ea."check_kind" = "d"."check_kind") AS "live"
  FROM "d" JOIN "evidence_anchor" ea ON ea."answers" = "d"."gap_id"
  WHERE ea."answers" IN (SELECT "gap_id" FROM "gap_dirty")
  GROUP BY "d"."gap_id"
),
"checks" AS MATERIALIZED (
  -- EVERY CHECK THAT READ AN ANCHOR THE DEMAND REACHES, and whether it holds: one arm per
  -- recordsql.EvidenceTables row, from the row's check table, reads and holds.
` + reachedChecksArmsSQL() + `
),
"met" AS MATERIALIZED (
  -- THE LIVE-ANSWER DEMAND, MET (recordpb.DemandClause):
  --   1. a live evidence anchor of the gap's check kind was placed as its answer;
  --   2. the anchor the demand reaches, the one the gap is about, is out of the report, by a retire
  --      or a cut;
  --   3. for a live anchor the demand reaches, that row's seat's latest check of the gap's kind that
  --      read it is at or after the gap's mint and holds. Another seat's check meets nothing;
  --   4. the gap's own marker has left the report WITH ITS CLAIM. A cut takes a sentence and its
  --      marker together, so anchor_removal's edit arm is the subject's state; a retire keeps the
  --      sentence (and F14 admits one on a closed gap's marker), so it meets nothing here.
  SELECT "gap_id" FROM "answered" WHERE "live" > 0
  UNION
  SELECT r."gap_id"
  FROM "reach" r JOIN "evidence_anchor" ea ON ea."anchor_id" = r."anchor"
  WHERE CASE WHEN ea."retired_event" IS NOT NULL THEN 1
        ELSE (SELECT h."holds" AND h."event_id" >= r."minted" FROM "checks" h
              WHERE h."anchor" = r."anchor" AND h."seat" = r."seat" AND h."check_kind" = r."check_kind"
              ORDER BY h."event_id" DESC LIMIT 1) END
  UNION
  SELECT "d"."gap_id"
  FROM "d"
  WHERE EXISTS (SELECT 1 FROM "blue_edit_removed_anchors" er WHERE er."value" = "d"."gap_id")
),
"latest_remand" AS MATERIALIZED (
  -- THE LATEST REMAND ON EACH NAMED GAP (the remand view): its direction is the live one.
  SELECT "gap_id", "direction", "settled" FROM (
    SELECT r."gap_id" AS "gap_id", r."direction" AS "direction", r."settled" AS "settled",
           row_number() OVER (PARTITION BY r."gap_id" ORDER BY r."event_id" DESC) AS "n"
    FROM "remand" r WHERE r."gap_id" IN (SELECT "gap_id" FROM "d"))
  WHERE "n" = 1
)
SELECT
  k."minted"                                                                  AS "minted_event",
  k."gap_id"                                                                  AS "gap_id",
  k."close_event"                                                             AS "close_event",
  k."bench_event"                                                             AS "bench_close_event",
  -- WHO CLOSED IT is the arm of the first closing act; WHOSE WORD STANDS is the later arm's.
  (k."first_bench" IS NOT NULL AND (k."red_first" IS NULL OR k."first_bench" < k."red_first")) AS "closed_by_bench",
  (k."bench_event" IS NOT NULL AND (k."red_last" IS NULL OR k."bench_event" > k."red_last"))   AS "bench_closed_last",
  k."open"                                                                    AS "open",
  me."seat_id"                                                                AS "minted_by",
  -- THE CURRENT GRADES: the latest regrade's stamped result, else the mint's.
  g."severity"                                                                AS "current_severity",
  g."likelihood"                                                              AS "current_likelihood",
  g."impact"                                                                  AS "current_impact",
  g."complexity_cost"                                                         AS "current_complexity_cost",
  (em."gap_id" IS NOT NULL)                                                   AS "evidence_answered",
  (k."open" AND k."check_kind" IN (` + evidenceChecksSQL() + `) AND em."gap_id" IS NULL) AS "awaiting_evidence",
  -- THE ANSWERS TO A CLOSED GAP, ALL OUT OF THE REPORT: at least one anchor placed as its answer,
  -- every one retired or cut with its sentence, the last removal after the last closing act that is
  -- not a carry.
  CASE WHEN NOT k."open" AND an."placed" = an."retired" AND k."judged" < an."last_retired"
       THEN an."last_retired" END                                            AS "answers_retired_event",
  k."filed"                                                                   AS "unruled_docket_filed",
  lr."direction"                                                              AS "docket_direction",
  lr."settled"                                                                AS "docket_settled",
  ` + materialSQL(`k."class_material"`, `(SELECT eg."mass" FROM "enum_grade" eg WHERE eg."value" = g."severity")`) + ` AS "material",
  -- THE BENCH REMANDED IT AND NOTHING IS PENDING: no proposal and no docketing stands on it.
  (k."open" AND k."filed" IS NULL AND k."docketed" IS NULL AND lr."gap_id" IS NOT NULL) AS "remanded",
  (SELECT um."motion_id" FROM "motion" um WHERE um."event_id" = k."filed")    AS "unruled_docket_motion",
  -- THE FIRST CLOSING ACT, of either party: once written, no later append precedes it.
  CASE WHEN k."first_bench" IS NULL THEN k."red_first"
       WHEN k."red_first" IS NULL THEN k."first_bench"
       ELSE min(k."first_bench", k."red_first") END                          AS "closed_event",
  (SELECT sd."docketing_id" FROM "docketing" sd WHERE sd."event_id" = k."docketed") AS "standing_docketing",
  k."docketed"                                                                AS "standing_docketing_at",
  -- THE CURRENT WORDING: the latest amend's stamped result, else the mint's.
  w."amend_event"                                                             AS "amend_event",
  w."problem"                                                                 AS "current_problem",
  w."required_fix"                                                            AS "current_required_fix",
  w."acceptance_check"                                                        AS "current_acceptance_check",
  w."fix_new"                                                                 AS "current_fix_new",
  w."fix_basis"                                                               AS "current_fix_basis"
FROM "k"
JOIN (SELECT m."event_id" AS "minted_event",
             CASE WHEN rg."event_id" IS NULL THEN m."severity" ELSE rg."result_severity" END               AS "severity",
             CASE WHEN rg."event_id" IS NULL THEN m."likelihood" ELSE rg."result_likelihood" END           AS "likelihood",
             CASE WHEN rg."event_id" IS NULL THEN m."impact" ELSE rg."result_impact" END                   AS "impact",
             CASE WHEN rg."event_id" IS NULL THEN m."complexity_cost" ELSE rg."result_complexity_cost" END AS "complexity_cost"
      FROM "mint" m
      LEFT JOIN "regrade" rg ON rg."event_id" = (SELECT max(r2."event_id") FROM "regrade" r2 WHERE r2."gap_id" = m."gap_id")) g
  ON g."minted_event" = k."minted"
JOIN (SELECT m."event_id" AS "minted_event", am."event_id" AS "amend_event",
             CASE WHEN am."event_id" IS NULL THEN m."problem" ELSE am."result_problem" END                   AS "problem",
             CASE WHEN am."event_id" IS NULL THEN m."required_fix" ELSE am."result_required_fix" END         AS "required_fix",
             CASE WHEN am."event_id" IS NULL THEN m."acceptance_check" ELSE am."result_acceptance_check" END AS "acceptance_check",
             CASE WHEN am."event_id" IS NULL THEN m."fix_new" ELSE am."result_fix_new" END                   AS "fix_new",
             CASE WHEN am."event_id" IS NULL THEN m."fix_basis" ELSE am."result_fix_basis" END               AS "fix_basis"
      FROM "mint" m
      LEFT JOIN "amend" am ON am."event_id" = (SELECT max(a2."event_id") FROM "amend" a2 WHERE a2."gap_id" = m."gap_id")) w
  ON w."minted_event" = k."minted"
JOIN "events" me ON me."id" = k."minted"
LEFT JOIN "met" em ON em."gap_id" = k."gap_id"
LEFT JOIN "latest_remand" lr ON lr."gap_id" = k."gap_id"
LEFT JOIN "answered" an ON an."gap_id" = k."gap_id";
`
}

// materialSQL is THE MATERIALITY RULE over a gap's class default and its severity's mass (SQL
// expressions): the class's default says 'always' or 'never', and a 'by_grade' class is material at a
// severity of medium (mass 2.0) and above (gblock, 2026-09-08). gap_refresh states it over the grades
// that stand now.
func materialSQL(classMaterial, severityMass string) string {
	return `(` + classMaterial + ` = 'always' OR (` + classMaterial + ` = 'by_grade' AND COALESCE(` + severityMass + `, 0.0) >= 2.0))`
}

// reachedChecksArmsSQL is gap_refresh's checks arms: one per EvidenceTables row, every check through
// the row's check table that read an anchor in the reach, with its seat, its kind and whether it holds.
func reachedChecksArmsSQL() string {
	arms := make([]string, len(EvidenceTables))
	for i, t := range EvidenceTables {
		arms[i] = `  SELECT x."` + t.CheckIDColumn + `" AS "anchor", ce."seat_id" AS "seat", '` + t.Check + `' AS "check_kind",
         x."event_id" AS "event_id", (` + t.Holds("x") + `) AS "holds"
  FROM "` + t.CheckTable + `" x
  JOIN "events" ce ON ce."id" = x."event_id"
  WHERE x."` + t.CheckIDColumn + `" IN (SELECT "anchor" FROM "reach") AND ` + t.Reads("x")
	}
	return strings.Join(arms, "\n  UNION ALL\n")
}

// flushGapState ends an append: when any of its rows named a gap in gap_dirty, it inserts the flush
// row, whose trigger refreshes those gaps' gap_state rows.
//
// ASKED FIRST, NOT INSERTED UNCONDITIONALLY: preparing the flush insert compiles the whole refresh
// (measured ~1.4 ms, once per connection: the statement cache keeps it), and most appends touch no
// gap.
func flushGapState(tx *sql.Tx) error {
	var dirty bool
	if err := tx.QueryRow(`SELECT EXISTS (SELECT 1 FROM "gap_dirty")`).Scan(&dirty); err != nil {
		return fmt.Errorf("asking whether this append touched a gap: %w", err)
	}
	if !dirty {
		return nil
	}
	if _, err := tx.Exec(`INSERT INTO "gap_flush" ("id") VALUES (1)`); err != nil {
		return fmt.Errorf("refreshing the gaps this append touched: %w", err)
	}
	return nil
}

// GapStateRefreshDiff holds the stored gap state, as the marker triggers kept it append by append,
// against gap_refresh asked of EVERY gap at once, in a transaction it rolls back. It returns "" when
// they agree row for row and nothing is left named or unflushed, else what differs. The refresh asked
// of every gap is the rules with no marker in the way, so a gap a marker failed to name stands out as
// the row the full refresh moves. db is a write handle (Open): the refresh is the flush trigger's, run
// by inserting the rows that fire it.
func GapStateRefreshDiff(db *sql.DB) (string, error) {
	tx, err := db.Begin()
	if err != nil {
		return "", err
	}
	defer func() { _ = tx.Rollback() }()
	var out []string
	var pending int
	if err := tx.QueryRow(`SELECT (SELECT count(*) FROM "gap_dirty") + (SELECT count(*) FROM "gap_flush")`).Scan(&pending); err != nil {
		return "", err
	}
	if pending != 0 {
		out = append(out, fmt.Sprintf("%d gap(s) named and not flushed", pending))
	}
	stored, err := gapStateRows(tx)
	if err != nil {
		return "", err
	}
	// Two statements, each its own Exec: planguard plans one statement per call.
	if _, err := tx.Exec(`INSERT OR IGNORE INTO "gap_dirty" ("gap_id") SELECT "gap_id" FROM "mint"`); err != nil {
		return "", err
	}
	if _, err := tx.Exec(`INSERT INTO "gap_flush" ("id") VALUES (1)`); err != nil {
		return "", err
	}
	refreshed, err := gapStateRows(tx)
	if err != nil {
		return "", err
	}
	for i := 0; i < max(len(stored), len(refreshed)); i++ {
		var s, f string
		if i < len(stored) {
			s = stored[i]
		}
		if i < len(refreshed) {
			f = refreshed[i]
		}
		if s != f {
			out = append(out, fmt.Sprintf("stored %q, refreshed %q", s, f))
		}
	}
	return strings.Join(out, "\n"), nil
}

// gapStateRows is every gap_state row, in mint order, one string each.
func gapStateRows(tx *sql.Tx) ([]string, error) {
	rows, err := tx.Query(`SELECT * FROM "gap_state" ORDER BY "minted_event"`)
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
