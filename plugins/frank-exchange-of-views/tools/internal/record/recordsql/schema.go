// Package recordsql derives the record's SQLite schema from the protobuf descriptors.
//
// # Why the schema is derived and not written down
//
// A committed .sql file is a second copy of the proto, and this repository has spent a migration
// removing second copies. It would need a staleness gate, the gate would need an allowlist, and the
// allowlist would be hand-kept — the defect reproduced one level up, which [[facts-are-fields]]
// names directly. Struct tags have the same shape with an ORM attached.
//
// Deriving it in process means the schema cannot disagree with the schema. There is nothing to keep
// in step and no gate to write, because there is only one artifact.
//
// # Why there are no migrations
//
// A run directory IS the database: every run creates its own, so a schema change never meets an old
// one. That is the ground `a12362c` already stands on — a project in building mode whose every
// record is a test run — and it is what makes derivation affordable rather than reckless.
package recordsql

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// EnvelopeDDL is the one table written by hand, because it is the one thing the body messages do
// not describe: WHO recorded an act, WHEN, and in what order.
//
// STRICT is not decoration. SQLite's default column affinity accepts a string into an INTEGER
// column and stores it as a string, which would undo the typing this migration exists to create.
//
// The append-only guarantee is a TRIGGER rather than a convention. The record is evidence in an
// adversarial process: red audits what blue wrote and the bench rules on both, so a row that can be
// edited after the fact is not evidence. Nothing in the application layer is trusted to remember.
var EnvelopeDDL = `
-- THE EPOCH IS A FIELD ON THE RECORD, not a shape a reader infers from it.
--
-- A reader has to know whether the binary in its hands and the record in front of it agree about
-- what an event IS. That was answered twice and neither answer was the question: setup compares
-- the binary's epoch against the plugin manifest ONCE, at the start of a run, which cannot see a
-- seat invoking a different binary later; and the open path inferred it from SCHEMA SHAPE, asking
-- whether the record carried a table or view the binary did not declare. Shape cannot tell a stale
-- binary from a view the current binary deliberately DROPPED, so it made removing a view a two-step
-- change and reported the wrong party as stale.
--
-- One row, written in the transaction that creates the schema, so a database cannot exist without
-- its epoch. Compared at every open: lower than this binary's is an older run and migrates; higher
-- means THIS binary is the stale one. Equal proceeds.
CREATE TABLE "schema_epoch" (
  -- The CHECK is the whole point of the column: one record has ONE epoch, and a second row would
  -- make "the record's epoch" a question with two answers.
  "id"    INTEGER PRIMARY KEY CHECK ("id" = 1),
  "epoch" INTEGER NOT NULL
) STRICT;

CREATE TABLE "events" (
  "id"      INTEGER PRIMARY KEY,
  "seat_id" TEXT    NOT NULL,
  "ts"      TEXT    NOT NULL,
  "type"    TEXT    NOT NULL REFERENCES "enum_event_type"("value"),
  -- The key is the fact that has to be unique, and the partial index below enforces it globally.
  -- This was UNIQUE (seat_id, nonce, seq): a counter nothing read, scoped by a sitting that no
  -- longer exists. Both are gone.
  "key"     TEXT,
  -- THE SITTING IS A FIELD, NOT A NUMBER EACH READER RECOUNTS (#1151). It is the id of the event
  -- that OPENED the sitting this act belongs to; an opening event's own id, for itself. NULL is
  -- the honest answer for a row with no sitting open for its seat — the harness's own bookkeeping,
  -- and anything a seat writes before it has opened a sitting.
  --
  -- It is stamped by recordpb.SeatOpeningSitting at the write, inside the inserting transaction,
  -- and no reader re-derives it. Five readers used to recount openings for themselves and two of
  -- the spellings had already drifted: a window counting openings counted EVERY register while the
  -- idempotency key's count excluded a repair, so one seat's repair sitting was 2 to the view and
  -- 1 to the key. A stored id cannot disagree with itself.
  --
  -- It is not a value a SEAT can stamp wrong, which is the objection the two windows were built to
  -- answer: nothing on the wire carries it, the foreign key requires the event it names to exist,
  -- and the only thing a seat can do to move it is open a sitting.
  "sitting_id" INTEGER REFERENCES "events" ("id"),
  -- THE TWO WINDOWS (plans/roundless.md §III.A.0), STAMPED BESIDE sitting_id IN THE SAME WRITE.
  --
  -- "sitting" is the rank of the row's sitting among its owner's sittings — which sitting of that
  -- seat this act belongs to, its opening included; 0 for a row in no sitting. "epoch" is the count
  -- of red-chair's sittings opened at or before this row, whoever wrote it; 0 before the chair's
  -- first, which is the base phase (frontier, lanes, synthesis).
  --
  -- STORED BECAUSE BOTH ARE FIXED THE MOMENT THE ROW IS WRITTEN. Each depends only on rows with a
  -- lower id, and the record is append-only, so no later write can move either; a view that
  -- re-ranked every sitting on every read was paying, on every reader, for a number the write
  -- already knew. The write path (recordsql.sittingOf) is the one statement of both rules.
  --
  -- A ROW IN A SITTING HAS A RANK AND A ROW IN NONE HAS 0, and the CHECK refuses the two
  -- disagreeing.
  "sitting"    INTEGER NOT NULL CHECK ("sitting" >= 0),
  "epoch"      INTEGER NOT NULL CHECK ("epoch" >= 0),
  CHECK (("sitting_id" IS NULL) = ("sitting" = 0)),
  -- A REGISTER WITHOUT A SITTING IS UNREPRESENTABLE, and that is what retires the degradation rule
  -- this column replaces. A register opens a sitting (its own id), joins the one its agent's
  -- bracket opened (the bracket's id), or repairs one (the sitting it repairs), so NULL here means
  -- the row went in without the write path deciding — a forged event, which the readers used to
  -- have to agree about in six places and disagreed about in three. It is refused instead: the
  -- forger holds the file, but it does not hold the trigger.
  CHECK ("type" <> 'register' OR "sitting_id" IS NOT NULL),
  -- AN OPENING IS A REGISTER OR A SITTING_OPEN: a row whose sitting_id is its own id is one of the
  -- two. The write path (recordsql.sittingOf) gives an event its own id only where
  -- recordpb.SeatOpeningSitting says it opens a sitting; every other event joins its seat's latest
  -- sitting or none. The stored sitting state (recordsql.SittingStateDDL) rests on it: its triggers
  -- sit on those two body tables, and an opening of a third type would fire none. The list is the
  -- tables that carry an opening's trigger (openingTypesSQL).
  CHECK ("sitting_id" IS NULL OR "sitting_id" <> "id" OR "type" IN (` + openingTypesSQL() + `))
) STRICT;

CREATE UNIQUE INDEX "events_key" ON "events" ("key") WHERE "key" IS NOT NULL;
CREATE INDEX "events_type" ON "events" ("type");
CREATE INDEX "events_sitting" ON "events" ("sitting_id");
-- The rows that opened a sitting, by the seat on their envelope: one half of a seat's latest
-- sitting (recordsql.LatestSitting). Partial, so it holds the openings and none of the acts.
CREATE INDEX "events_opening" ON "events" ("seat_id") WHERE "sitting_id" = "id";
-- The openings in record order: a read of every sitting (the sittings view) walks the openings,
-- never the acts between them.
CREATE INDEX "events_opening_order" ON "events" ("id") WHERE "sitting_id" = "id";
-- A seat's own acts of one type, where the type's body table holds nothing to narrow by: the
-- report parts a seat filed (ReportAtPart, partStandingAt).
CREATE INDEX "events_seat" ON "events" ("seat_id");

CREATE TRIGGER "events_are_append_only_update" BEFORE UPDATE ON "events" BEGIN
  SELECT RAISE(ABORT, 'the record is append-only: an event cannot be edited after it is written');
END;
CREATE TRIGGER "events_are_append_only_delete" BEFORE DELETE ON "events" BEGIN
  SELECT RAISE(ABORT, 'the record is append-only: an event cannot be removed after it is written');
END;
`

// SeatTurnDDL is the second table written by hand, and it is deliberately NOT an event.
//
// # Why this is not an event type
//
// Every other row in this database is an ACT BY A SEAT: minted, closed, cited, ruled. A turn is
// not an act — it is a MEASUREMENT ABOUT a seat, taken from outside, and the seat cannot report
// it (a seat has no access to its own token accounting or wall clock). Modelling it as an event
// would put thousands of rows a run into the log that seats are held to, and make "the record" a
// mixture of testimony and telemetry.
//
// # Why a raw table and not computed metrics
//
// The temptation is to store tokens/s, wall_ms, a thinking share. Every one of those is a
// question someone will want asked differently later, and a stored answer to a question is a
// second place the question lives. The raw turn goes in; seat_metrics and the time decomposition
// are VIEWS over it (#684 F16). One writer, many readers, and no derived column anyone has to
// keep in step.
//
// THE REPORT CHECKPOINT IS THE ONE STORED ANSWER, and it is stored for three reasons none of these
// metrics has (ReportCheckpointDDL). Its question is asked one way only — what the report says
// now — by every reader of the report. A checkpoint's answer is fixed once its event N is written:
// the record is append-only and the report is a left fold of its ops (reportproj.Replay), so no later
// write moves the text at N. And asking it again is the expensive read: a replay of every op from the empty text,
// on every board, work list and report read. The second place the question lives is the renderer's
// code at the time of the write: a record written before the renderer changed, at the same epoch,
// keeps the text the older renderer gave, and nothing compares the two.
//
// # Identity is a JOIN, not a copy
//
// A row is keyed by the HARNESS AGENT ID, and that is all the identity it carries. Which seat
// that agent sat as is already on the record — its register, or where the configuration seats
// exactly one seat the hook's bracket, binds it, and the agent_binding view states which. Copying
// a seat id in here would be a second statement of a fact the record already holds, free to
// disagree with it.
//
// APPEND-ONLY BY KEY RATHER THAN BY TRIGGER. `capture` is re-runnable, and a transcript GROWS
// between runs, so ingest must be able to add turn 122 without rewriting turns 1..121. The
// primary key makes a re-ingest of an already-recorded turn a no-op (INSERT OR IGNORE) rather
// than an update: nothing here is ever rewritten, which is the same guarantee the events triggers
// give, obtained from the key instead.
const SeatTurnDDL = `
CREATE TABLE "seat_turn" (
  "agent_id"       TEXT    NOT NULL,
  "turn_idx"       INTEGER NOT NULL,
  "ts_ms"          INTEGER NOT NULL,
  "model"          TEXT    NOT NULL,
  "input_tokens"   INTEGER NOT NULL,
  "output_tokens"  INTEGER NOT NULL,
  "cache_read"     INTEGER NOT NULL,
  "cache_creation" INTEGER NOT NULL,
  -- A turn that carried a thinking block, and a turn that carried a tool_use block. Both are
  -- read off the content blocks rather than inferred from token counts: the run-4 forensics
  -- inferred thinking from a low output_tokens with a long span, which is a correlation, and
  -- the block is the fact.
  "is_thinking"    INTEGER NOT NULL,
  "is_tool"        INTEGER NOT NULL,
  PRIMARY KEY ("agent_id", "turn_idx")
) STRICT;

CREATE INDEX "seat_turn_agent" ON "seat_turn" ("agent_id");
`

// ReportCheckpointDDL is the third table written by hand: the report's text as it stands after an
// event, stamped by the insert that writes the event (stampReportCheckpoint). It is not a
// body — no seat writes it, and nothing on the wire carries it.
//
// ONE ROW, THE REPORT AS IT STANDS. No reader reads the report as it stood at a past event (what an
// edit changed is on its row, BlueEdit.old_paragraphs/new_paragraphs), so the table holds the newest
// checkpoint only: restamped at the first event that adds a report op, and after that at the first
// event that brings the ops since the row to reportCheckpointEvery, the row replaced each time. A
// reader reads the report from it and replays fewer than reportCheckpointEvery ops after it.
//
// A ROW HOLDS THE TEXT OR THE REPLAY'S FAILURE, never both. The write path's guards decide which ops
// land; the checkpoint records what folding them gives, and an op the report cannot replay through —
// a change before any part, a quote the text no longer holds — leaves a report every later read fails
// on with the replay's own words, as a replay from the empty text does. A checkpoint after a failed
// one carries the failure on: a left fold that failed at an op fails at every op after it.
//
// THE ONE ROW IS HELD BY THE SCHEMA: "one" is its only key value, so a second row is refused.
const ReportCheckpointDDL = `
CREATE TABLE "report_checkpoint" (
  "one"      INTEGER PRIMARY KEY CHECK ("one" = 1),
  "event_id" INTEGER NOT NULL REFERENCES "events" ("id"),
  "text"     TEXT,
  "failure"  TEXT,
  CHECK (("text" IS NULL) <> ("failure" IS NULL))
) STRICT;
`

// Schema returns the full DDL: the envelope, then one table per body type in a stable order.
// QueryIndexDDL is the authored index set for the QUESTIONS the readers ask of growing body
// tables — the storage half of a view conversion. The table DDL is generated from the
// descriptors and carries only its primary key (event_id), so a reader narrowing by any OTHER
// column scans the whole table, which is what planguard refuses on a growing table. An index
// lands here when a guarded read path narrows by the column; it is authored, like ViewsDDL,
// because which questions get asked is a decision, not a derivation.
var QueryIndexDDL = `
-- A gap's latest regrade, whose stored result grades the write path overlays the next regrade on
-- (recordsql.stampRegradeResult).
CREATE INDEX "regrade_gap" ON "regrade" ("gap_id", "event_id");
-- A gap's latest amend, whose stored result wording the write path overlays the next amend on
-- (recordsql.stampAmendResult) and the refresh reads as the current wording.
CREATE INDEX "amend_gap" ON "amend" ("gap_id", "event_id");
-- A party's concession of a docketing or a proposal on a gap (gap_refresh's standing docketing and
-- proposal, and the ruling's trigger): the raiser's act taking the author's motion (accepts), and the
-- author's act answering the gap (answers), on each body that carries one.
CREATE INDEX "regrade_accepts" ON "regrade" ("accepts");
CREATE INDEX "close_accepts" ON "close" ("accepts");
CREATE INDEX "regrade_answers" ON "regrade" ("answers", "event_id");
CREATE INDEX "amend_answers" ON "amend" ("answers", "event_id");
CREATE INDEX "blue_edit_answers" ON "blue_edit" ("answers", "event_id");
CREATE INDEX "retire_answers" ON "retire" ("answers", "event_id");
-- The inquiry fates and question parts naming a gap, which the change view scoped to it lists beside its edits
-- (record.fatesAndPartsAt).
CREATE INDEX "inquiry_answers" ON "inquiry" ("answers", "event_id");
CREATE INDEX "question_part_answers" ON "question_part" ("answers", "event_id");
-- A motion's rulings: motion_answers, inquiry_state, gap_refresh's unruled docket filing, and the
-- bench's docket readers.
CREATE INDEX "motion_rule_motion" ON "motion_rule" ("motion_id");
-- The docket motions on a gap: the bench's latest ruling on it and its unruled filing.
CREATE INDEX "motion_docket_gap" ON "motion_docket" ("gap_id");
-- The docketings on a gap: the refresh's standing docketing and every reader of a gap's docketings.
-- The ruling of a docketing reads motion_rule_docket ("docketing_id") through its UNIQUE index.
CREATE INDEX "docketing_gap" ON "docketing" ("gap_id", "event_id");
-- The evidence anchors placed as a gap's answer, which gap_refresh's live-answer demand and the
-- closing and estoppel checks ask per gap: a computation's and a citation's.
CREATE INDEX "computation_answers" ON "computation" ("answers");
CREATE INDEX "cite_answers" ON "cite" ("answers");
-- The retires naming an anchor: anchor_removal's retire arm, read per anchor (the evidence_anchor
-- view's removal, record.AnchorRemovedAt).
CREATE INDEX "retire_anchors_value" ON "retire_anchors" ("value", "event_id");
-- The spot-checks naming a stale area: the changes already borne for it, read per lens (area_change).
CREATE INDEX "spot_check_areas_value" ON "spot_check_areas" ("value", "event_id");
-- The cuts naming an anchor: anchor_removal's edit arm, read per anchor as its retire arm is.
CREATE INDEX "blue_edit_removed_anchors_value" ON "blue_edit_removed_anchors" ("value", "event_id");
-- The computations applying a citation as their method (Computation.cites): what a retire, or a
-- cut, of that citation is refused over (record.requireCitationUncited).
CREATE INDEX "computation_cites" ON "computation" ("cites");
-- The gaps minted about an evidence anchor, read on the gap's side of a removal's reach — a
-- retire, or a cut of its sentence (record.reachingRemovalsOf) and by the demand_reach view gap_refresh and the gap-state markers read;
-- and the gaps about the question, which the logic lens's item for a part's check and blue-respond's
-- question item list (record.questionGapsAt).
CREATE INDEX "mint_about" ON "mint" ("about_kind", "about_ref");
-- The harness brackets naming a seat: the other half of a seat's latest sitting
-- (recordsql.LatestSitting).
CREATE INDEX "sitting_open_seat" ON "sitting_open" ("seat_id");
-- An agent's latest bracket, which its admission and its close are each held to (OneAdmissionASitting,
-- OneCloseASitting), and which sittingOf reads on every write.
CREATE INDEX "sitting_open_agent" ON "sitting_open" ("agent_id");
-- An agent's registrations: the seat it registered as (RegisteredSeatOfAgent) and the sitting it
-- holds (registeredSitting).
CREATE INDEX "register_agent" ON "register" ("agent_id");
-- A seat's keyed retry of an act, found by the key it sent (ExistingBlueEditByKey,
-- ExistingMintByKey, ExistingCiteByKey, ExistingComputationByKey, ExistingProposalByText).
CREATE INDEX "blue_edit_key" ON "blue_edit" ("edit_key");
CREATE INDEX "mint_key" ON "mint" ("mint_key");
CREATE INDEX "cite_key" ON "cite" ("cite_key");
CREATE INDEX "computation_key" ON "computation" ("key");
CREATE INDEX "inquiry_question" ON "inquiry" ("question");
-- The anchors an act names, each checked to exist: a citation by its label and a computation by
-- its id (requireAboutAnchor, requireComputationAnchor), an inquiry by its id
-- (requireInquiry, requireInquiryRef, requireClosureAnchors).
CREATE INDEX "cite_label" ON "cite" ("label");
CREATE INDEX "computation_id" ON "computation" ("computation_id");
CREATE INDEX "inquiry_id" ON "inquiry" ("inquiry_id");
-- A question part's records and checks by its id, in order: its latest coverage and latest check
-- (question_part_state, partCoveragesAtSQL, requireQuestionPartRef).
CREATE INDEX "question_part_id" ON "question_part" ("part_id", "event_id");
CREATE INDEX "question_part_check_id" ON "question_part_check" ("part_id", "event_id");
-- A computation bundle's latest execution (requireNamedExecution).
CREATE INDEX "reproduce_bundle" ON "reproduce" ("bundle_sha");
-- A gap's closures (priorClosureEpochs, requireNoStandingDocket).
CREATE INDEX "close_gap" ON "close" ("gap_id");
-- A gap's tombstones of one kind, in order (tombstone_standing; the readers by gap, every standing
-- ruling row, every standing estoppel row): each read knows its kind.
CREATE INDEX "tombstone_kind_gap" ON "tombstone" ("kind", "gap_id", "event_id");
-- The edits whose reopened names an anchor, in order: the latest is the last edit that changed its
-- sentence, whose stamped old paragraphs still hold it, and the first after a head is the change that
-- touched it since; an edit that took its sentence lists it in removed_anchors instead.
CREATE INDEX "blue_edit_reopened_value" ON "blue_edit_reopened" ("value", "event_id");
-- An agent's closes and admissions in order: one after an opening and before a later one, which
-- sitting_closed and sitting_admitted ask per sitting for closed, sat_through and admitted.
CREATE INDEX "sitting_close_agent" ON "sitting_close" ("agent_id", "event_id");
CREATE INDEX "envelope_admitted_agent" ON "envelope_admitted" ("agent_id", "event_id");
` + evidenceCheckIndexesSQL()

func Schema() (string, error) {
	var b strings.Builder
	b.WriteString(EnvelopeDDL)
	b.WriteString(SeatTurnDDL)
	b.WriteString(ReportCheckpointDDL)
	bodies, err := Bodies()
	if err != nil {
		return "", err
	}
	// THE VOCABULARIES COME FIRST, because every enum column points at one. Emitting them in a
	// stable order keeps the DDL byte-identical across runs; a map walk here would make every
	// derivation a different string for the same schema.
	vocab, err := enumTables(bodies)
	if err != nil {
		return "", err
	}
	b.WriteString(vocab)
	for _, body := range bodies {
		ddl, err := tableFor(body)
		if err != nil {
			return "", err
		}
		b.WriteString("\n")
		b.WriteString(ddl)
	}
	b.WriteString(QueryIndexDDL)
	b.WriteString(GapStateDDL)
	b.WriteString(SittingStateDDL)
	return b.String(), nil
}

// Bodies lists the body messages, in the order the `body` oneof declares them, so the DDL is
// byte-stable across runs. A map iteration here would make every regeneration a diff.
func Bodies() ([]protoreflect.MessageDescriptor, error) {
	md := (&recordpb.Event{}).ProtoReflect().Descriptor()
	od := md.Oneofs().ByName("body")
	if od == nil {
		return nil, fmt.Errorf("Event has no `body` oneof — the schema cannot be derived")
	}
	out := make([]protoreflect.MessageDescriptor, 0, od.Fields().Len())
	for i := 0; i < od.Fields().Len(); i++ {
		f := od.Fields().Get(i)
		if f.Message() == nil {
			return nil, fmt.Errorf("body arm %q is not a message", f.Name())
		}
		out = append(out, f.Message())
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("the body oneof declares no arms — an empty schema would apply cleanly and hold nothing")
	}
	return out, nil
}

// TableName is the SQL name for a body message: its own name in snake_case, which is what the
// proto already calls the oneof field.
func TableName(md protoreflect.MessageDescriptor) string { return snake(string(md.Name())) }

// scalarField is EVERY constraint one non-repeated field contributes, in one place.
//
// # Why this is extracted rather than written twice
//
// It was written twice. `tableFor` emitted the column, its CHECK, its `references` foreign key, its
// enum foreign key and its subset CHECK; `armTable` — the same job for a oneof's message arm —
// emitted the column and the CHECK and silently stopped there. The golden schema is what made that
// visible: `motion_grade.dimension`, `motion_grade.proposed` and `motion_petition.class` are enum
// columns sitting in the record with no vocabulary behind them, next to `mint.severity` and
// `motion_rule.binds` which have one. Nothing failed. No test could have failed, because a test
// asserts a constraint somebody thought of, and nobody thinks of the constraint that was never
// emitted.
//
// That is the argument for the golden and the argument for this function at the same time: two
// copies of "what a field owes the schema" will diverge, and the divergence is invisible from the
// behaviour side.
func scalarField(fd protoreflect.FieldDescriptor) (col string, checks []string, fks []string, err error) {
	col, check, err := column(fd)
	if err != nil {
		return "", nil, nil, err
	}
	if check != "" {
		checks = append(checks, check)
	}
	fk, err := references(fd)
	if err != nil {
		return "", nil, nil, err
	}
	if fk != "" {
		fks = append(fks, fk)
	}
	if fd.Kind() == protoreflect.EnumKind {
		fks = append(fks, fmt.Sprintf("FOREIGN KEY (%q) REFERENCES %q(\"value\")", fd.Name(), EnumTableName(fd.Enum())))
		// A column may reach only PART of its vocabulary — `lens close` may close and may not
		// carry. The admitted words are expanded from the values' own facet annotation, so the
		// constraint and the Go refusal beside it read the same declaration.
		if facet := Opts(fd).GetSubset(); facet != "" {
			sc, err := subsetCheck(fd, facet)
			if err != nil {
				return "", nil, nil, err
			}
			checks = append(checks, sc)
		}
	}
	return col, checks, fks, nil
}

func tableFor(md protoreflect.MessageDescriptor) (string, error) {
	var cols []string
	var checks []string
	var fks []string
	var children []string

	cols = append(cols, `  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id")`)

	for i := 0; i < md.Fields().Len(); i++ {
		fd := md.Fields().Get(i)
		if fd.ContainingOneof() != nil && !fd.ContainingOneof().IsSynthetic() {
			continue // handled below, as a group
		}
		if fd.IsList() {
			lt, err := listTable(md, fd)
			if err != nil {
				return "", err
			}
			children = append(children, lt)
			continue
		}
		col, fchecks, ffks, err := scalarField(fd)
		if err != nil {
			return "", err
		}
		cols = append(cols, "  "+col)
		checks = append(checks, fchecks...)
		fks = append(fks, ffks...)
	}

	// REAL oneofs, which proto3 `optional` also uses under the hood — IsSynthetic tells them apart,
	// and conflating the two would turn every optional field into a mutually-exclusive group.
	for i := 0; i < md.Oneofs().Len(); i++ {
		od := md.Oneofs().Get(i)
		if od.IsSynthetic() {
			continue
		}
		oc, ochecks, ofks, ochildren, err := oneofColumns(md, od)
		if err != nil {
			return "", err
		}
		cols = append(cols, oc...)
		checks = append(checks, ochecks...)
		fks = append(fks, ofks...)
		children = append(children, ochildren...)
	}

	mc, err := messageCheckExprs(md)
	if err != nil {
		return "", err
	}
	checks = append(checks, mc...)

	var b strings.Builder
	fmt.Fprintf(&b, "CREATE TABLE %q (\n%s", TableName(md), strings.Join(cols, ",\n"))
	for _, c := range checks {
		fmt.Fprintf(&b, ",\n  CHECK (%s)", c)
	}
	for _, f := range fks {
		fmt.Fprintf(&b, ",\n  %s", f)
	}
	b.WriteString("\n) STRICT;\n")
	for _, c := range children {
		b.WriteString(c)
	}
	return b.String(), nil
}

// Opts reads the field's own SQL annotation. Nil when it has none, which is the ordinary case: a
// plain optional column with no constraint beyond its type.
func Opts(fd protoreflect.FieldDescriptor) *recordpb.Sql {
	o, _ := proto.GetExtension(fd.Options(), recordpb.E_Sql).(*recordpb.Sql)
	return o
}

// column maps one scalar field. NOT NULL comes from the field's OWN annotation, so the constraint
// and the refusal a seat reads are one statement rather than two artifacts a file apart.
func column(fd protoreflect.FieldDescriptor) (col, check string, err error) {
	name := string(fd.Name())
	typ, err := sqlType(fd)
	if err != nil {
		return "", "", err
	}
	col = fmt.Sprintf("%q %s", name, typ)
	o := Opts(fd)
	if o.GetRequired() {
		col += " NOT NULL"
	}
	if o.GetUnique() {
		col += " UNIQUE"
	}
	// A BOOLEAN IS A TWO-VALUE SET, and STRICT does not make it one: the column type is INTEGER,
	// so 7 and -1 store happily and every reader downstream treats non-zero as true. The
	// vocabulary tables got this CHECK on their `closes` column and the body tables did not,
	// which is the inconsistency the golden made visible.
	if fd.Kind() == protoreflect.BoolKind {
		check = fmt.Sprintf("%q IS NULL OR %q IN (0, 1)", name, name)
	}
	// NO `IN (…)` CHECK FOR AN ENUM. It points at its VOCABULARY TABLE instead — same enforcement,
	// and the meanings come with it. See enumTable.
	return col, check, nil
}

// references renders the field's foreign key, if it declared one. "table.column" is split rather
// than passed through so a malformed annotation fails HERE, at derivation, instead of producing a
// schema SQLite refuses at open with a syntax error nobody can trace back to a field.
func references(fd protoreflect.FieldDescriptor) (string, error) {
	return referencesAs(fd, string(fd.Name()))
}

// referencesAs renders the field's foreign key on the named column: the field's own for a scalar,
// the list table's "value" for a repeated field, whose every element must point at its row.
func referencesAs(fd protoreflect.FieldDescriptor, column string) (string, error) {
	ref := Opts(fd).GetReferences()
	if ref == "" {
		return "", nil
	}
	table, col, ok := strings.Cut(ref, ".")
	if !ok || table == "" || col == "" {
		return "", fmt.Errorf("%s declares references %q — it must be \"table.column\"", fd.FullName(), ref)
	}
	return fmt.Sprintf("FOREIGN KEY (%q) REFERENCES %q(%q)", column, table, col), nil
}

func sqlType(fd protoreflect.FieldDescriptor) (string, error) {
	switch fd.Kind() {
	case protoreflect.StringKind:
		return "TEXT", nil
	case protoreflect.BoolKind, protoreflect.Int32Kind, protoreflect.Int64Kind:
		return "INTEGER", nil
	case protoreflect.BytesKind:
		return "BLOB", nil
	case protoreflect.EnumKind:
		// TEXT AND NOT AN INTEGER, deliberately. The number is an implementation detail of the
		// wire format; the WORD is what every reader and every human already uses, and a database
		// nobody can read with a plain SELECT is one people will build a second view over.
		return "TEXT", nil
	}
	return "", fmt.Errorf("%s has no SQL type for kind %s", fd.FullName(), fd.Kind())
}

// enumTable is one vocabulary, as rows.
//
// # Why a table and not a CHECK
//
// `CHECK (x IN ('repaired', 'defect_accepted', …))` enforces the same set and throws away everything
// about it. descriptions.go exists to stop exactly that: "A VALUE CARRIES ITS OWN MEANING, OR THE
// SET IS A LIST OF NOUNS" — the meanings were already lost once, sitting in source comments where
// no seat could read them, and putting only the words into the schema would lose them again at the
// layer that is supposed to be the record.
//
// As a table the vocabulary is IN the database: a human reading the record can join a closure class
// to what it means without leaving SQL, and the foreign key gives the same refusal the CHECK did.
//
// # There are no longer any enums nobody documents
//
// EventType used to be exempt (with SchemaVersion, since removed), on the reason that no seat types it so no
// --help renders them. True, and scoped to the only consumer `means` had at the time. This table
// is a second consumer with a different audience — a human reading the record in SQL — and
// `events.type` is the column every join keys on. So they are documented, the exemption is gone,
// and an undocumented value is now a hard error rather than a placeholder sentence.
func enumTable(ed protoreflect.EnumDescriptor) (string, error) {
	type row struct {
		word, means string
		facets      map[string]bool
		numbers     map[string]float64
		words       map[string]string
	}
	var rows []row

	// declared is the facets ANY value of this enum carries. A facet is a column only if the
	// vocabulary declares it, so `enum_grade` does not grow a `closes` column it has no opinion on.
	declared := map[string]int{}
	for i := 0; i < ed.Values().Len(); i++ {
		v := ed.Values().Get(i)
		w := recordpb.Word(dummyEnum{ed, v.Number()})
		if w == "" {
			continue // the UNSPECIFIED zero is absence, and absence is NULL here
		}
		// EVERY VALUE CARRIES ITS MEANING NOW, so a miss is an error rather than a placeholder.
		// The fallback string stood in for the EventType exemption, which is gone —
		// and a default sentence is the shape this package refuses everywhere else: it puts a
		// plausible value in the record where an unanswered question was.
		means, err := recordpb.EnumValueDoc(v)
		if err != nil {
			return "", fmt.Errorf("%s: %w", ed.FullName(), err)
		}
		fs := map[string]bool{}
		ns := map[string]float64{}
		ws := map[string]string{}
		for _, name := range recordpb.FacetNames() {
			// AN ENUM-VALUED FACET IS READ AS A WORD of the vocabulary it references, and stored as
			// that word: the column REFERENCES the target's table, so the database checks it too.
			if recordpb.IsEnumFacet(name) {
				n, ok, err := recordpb.EnumFacet(v, name)
				if err != nil {
					return "", err
				}
				if ok {
					target, _ := recordpb.EnumFacetTarget(name)
					ws[name] = recordpb.Word(dummyEnum{target, n})
					declared[name]++
				}
				continue
			}
			// A NUMERIC FACET IS READ AS A NUMBER, and the split is on the facet's declared kind
			// rather than on a guess about its value: `mass` 0 is a real weight (GRADE_REALIZED),
			// so reading it as a flag would turn "weighs nothing" into false and lose it.
			if recordpb.IsNumeric(name) {
				val, ok, err := recordpb.Number(v, name)
				if err != nil {
					return "", err
				}
				if ok {
					ns[name] = val
					declared[name]++
				}
				continue
			}
			val, ok, err := recordpb.Facet(v, name)
			if err != nil {
				return "", err
			}
			if ok {
				fs[name] = val
				declared[name]++
			}
		}
		rows = append(rows, row{w, means, fs, ns, ws})
	}

	// A PARTLY-ANNOTATED FACET IS REFUSED, for the reason the facet exists. `closes` was added
	// because "everything except carried" answered the question for values nobody had asked about;
	// letting one value skip the annotation and defaulting its column would rebuild that exact
	// behaviour inside the schema, where it would be even harder to see.
	var cols []string
	for _, name := range recordpb.FacetNames() {
		n := declared[name]
		if n == 0 {
			continue
		}
		if n != len(rows) {
			return "", fmt.Errorf("%s declares `%s` on %d of its %d values — a facet the "+
				"machinery switches on cannot have a default, because the default is an answer given "+
				"on behalf of whoever added the value without one",
				ed.FullName(), name, n, len(rows))
		}
		cols = append(cols, recordpb.FacetColumn(name))
	}
	sort.Slice(rows, func(i, j int) bool { return rows[i].word < rows[j].word })

	name := EnumTableName(ed)
	var b strings.Builder
	fmt.Fprintf(&b, "\nCREATE TABLE %q (\n  \"value\" TEXT PRIMARY KEY,\n  \"means\" TEXT NOT NULL", name)
	for _, c := range cols {
		// REAL, NOT INTEGER-WITH-A-CHECK, for a numeric facet: the CHECK that keeps a flag honest
		// (0 or 1) is exactly wrong for a weight, and a mass of 0.5 stored into an INTEGER column
		// under STRICT is a refusal rather than a rounding — which is the good failure, but only
		// if the column was never declared that way in the first place.
		if recordpb.IsNumeric(c) {
			fmt.Fprintf(&b, ",\n  %q REAL NOT NULL", c)
			continue
		}
		if target, ok := recordpb.EnumFacetTarget(c); ok {
			fmt.Fprintf(&b, ",\n  %q TEXT NOT NULL REFERENCES %q(\"value\")", c, EnumTableName(target))
			continue
		}
		fmt.Fprintf(&b, ",\n  %q INTEGER NOT NULL CHECK (%q IN (0, 1))", c, c)
	}
	b.WriteString("\n) STRICT;\n")
	for _, r := range rows {
		lhs, vals := `"value", "means"`, fmt.Sprintf("'%s', '%s'", r.word, escape(r.means))
		for _, c := range cols {
			lhs += fmt.Sprintf(", %q", c)
			if recordpb.IsNumeric(c) {
				vals += ", " + strconv.FormatFloat(r.numbers[c], 'g', -1, 64)
				continue
			}
			if recordpb.IsEnumFacet(c) {
				vals += fmt.Sprintf(", '%s'", escape(r.words[c]))
				continue
			}
			vals += fmt.Sprintf(", %d", b2i(r.facets[c]))
		}
		fmt.Fprintf(&b, "INSERT INTO %q (%s) VALUES (%s);\n", name, lhs, vals)
	}
	return b.String(), nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// subsetCheck turns `subset: "closes"` into a CHECK over the words that actually carry the facet.
//
// The list is EXPANDED FROM THE DESCRIPTOR at build time, never typed. The alternative that was
// nearly written — `CHECK ("closure_class" <> 'carried')` — encodes the answer to "which words may
// a merge write" as a single literal in an expression, and nothing anywhere could notice when a
// second non-closing word joined the vocabulary. That is the same defect as the negative predicate
// this whole change removed, moved into SQL.
func subsetCheck(fd protoreflect.FieldDescriptor, facet string) (string, error) {
	ed := fd.Enum()
	if ed == nil {
		return "", fmt.Errorf("%s declares subset %q but is not an enum — a subset of what?", fd.FullName(), facet)
	}
	var words []string
	for i := 0; i < ed.Values().Len(); i++ {
		v := ed.Values().Get(i)
		w := recordpb.Word(dummyEnum{ed, v.Number()})
		if w == "" {
			continue
		}
		val, ok, err := recordpb.Facet(v, facet)
		if err != nil {
			return "", fmt.Errorf("%s: %w", fd.FullName(), err)
		}
		if !ok {
			return "", fmt.Errorf("%s restricts to `%s` but %s does not declare it — the "+
				"subset would silently exclude a value nobody ruled on", fd.FullName(), facet, v.Name())
		}
		if val {
			words = append(words, "'"+w+"'")
		}
	}
	if len(words) == 0 {
		return "", fmt.Errorf("%s restricts to `%s` and no value in %s carries it — the "+
			"column would admit nothing, which is a constraint that reads as strict and is simply broken",
			fd.FullName(), facet, ed.FullName())
	}
	sort.Strings(words)
	// The bare expression: the caller wraps it, and wrapping it here produced `CHECK (CHECK (...))`.
	return fmt.Sprintf("%q IS NULL OR %q IN (%s)", fd.Name(), fd.Name(), strings.Join(words, ", ")), nil
}

// EnumTableName is the vocabulary table for an enum: `enum_` plus its own name in snake_case.
func EnumTableName(ed protoreflect.EnumDescriptor) string {
	return "enum_" + snake(string(ed.Name()))
}

func escape(s string) string { return strings.ReplaceAll(s, "'", "''") }

// listTable keeps a repeated field JOINABLE. Flattening it to a comma string would put a list back
// inside a value, which is the shape nothing can query.
//
// THE VALUE COLUMN TAKES THE ELEMENT'S OWN TYPE. Every list was a list of strings until Cite's
// `pages`, and a TEXT column read back into an int32 list panics on the first element: the type
// is the field's, as it is for a scalar column.
func listTable(parent protoreflect.MessageDescriptor, fd protoreflect.FieldDescriptor) (string, error) {
	return listTableNamed(TableName(parent), TableName(parent), fd)
}

// listTableNamed is a list field's table, named after the table that holds its message — a body's,
// or a oneof arm's — and keyed on that table's rows.
func listTableNamed(owner, references string, fd protoreflect.FieldDescriptor) (string, error) {
	name := owner + "_" + string(fd.Name())
	typ, err := sqlType(fd)
	if err != nil {
		return "", err
	}
	fk, err := referencesAs(fd, "value")
	if err != nil {
		return "", err
	}
	if fk != "" {
		fk = ",\n  " + fk
	}
	return fmt.Sprintf(`
CREATE TABLE %q (
  "event_id" INTEGER NOT NULL REFERENCES %q("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    %-7s NOT NULL,
  PRIMARY KEY ("event_id", "ord")%s
) STRICT;
`, name, references, typ, fk), nil
}

// oneofColumns models a real oneof.
//
// Scalar and enum arms become nullable columns with a CHECK that at most one is present — the
// schema saying, structurally, that a docket motion cannot carry a petition's verdict.
//
// Message arms cannot be columns, so each becomes its own table and the parent carries a `_case`
// discriminator. The exactly-one rule then spans tables and is enforced on the write instead; that
// is stated here rather than left for a reader to discover it missing.
// A SCALAR ONEOF ARM IS STILL A FIELD, AND OWES THE SCHEMA WHAT EVERY OTHER FIELD OWES.
//
// This was the third copy of "what a field contributes", and the one my own reading of the golden
// missed: `motion_rule`'s grade, petition and inquiry arms ARE the bench's ruling on a motion,
// and all three sat unconstrained beside `binds`, which was constrained, in the same table. The
// structural test found them after the golden showed me the message-arm hole — which is the honest
// order of events and the reason both exist.
func oneofColumns(md protoreflect.MessageDescriptor, od protoreflect.OneofDescriptor) (cols, checks, fks, children []string, err error) {
	var scalars []string
	messageArms := false
	for i := 0; i < od.Fields().Len(); i++ {
		fd := od.Fields().Get(i)
		if fd.Message() != nil {
			messageArms = true
			arm, aerr := armTable(md, fd)
			if aerr != nil {
				return nil, nil, nil, nil, aerr
			}
			children = append(children, arm)
			continue
		}
		col, fchecks, ffks, cerr := scalarField(fd)
		if cerr != nil {
			return nil, nil, nil, nil, cerr
		}
		cols = append(cols, "  "+col)
		checks = append(checks, fchecks...)
		fks = append(fks, ffks...)
		scalars = append(scalars, fmt.Sprintf("(%q IS NOT NULL)", fd.Name()))
	}
	// THE MESSAGE ARMS COUNT TOO, THROUGH THE DISCRIMINATOR.
	//
	// This summed the SCALAR arms alone, and while every arm of every oneof was a scalar that WAS
	// the oneof: at most one column non-null said exactly "at most one arm set". `MotionRule.ruling`
	// gained a message arm (`docket`, #681 Scope 2) and the sentence stopped being true without
	// changing a character — a row with `grade='accepted'` AND a `motion_rule_docket` child
	// satisfies `(grade IS NOT NULL) + (petition IS NOT NULL) + (inquiry IS NOT NULL) <= 1`. The
	// constraint went on READING like a complete statement of exclusivity while covering three of
	// four arms, which is the failure mode this schema exists to remove: not a check that broke,
	// a check that quietly narrowed.
	//
	// insertBody writes `<oneof>_case` for message arms ONLY, so it is NULL on every scalar-arm
	// row and non-null on exactly one message arm. That makes it the right term: one column
	// standing for all the message arms at once, because a single column cannot name two of them.
	if messageArms {
		cols = append(cols, fmt.Sprintf("  %q TEXT", string(od.Name())+"_case"))
		scalars = append(scalars, fmt.Sprintf("(%q IS NOT NULL)", string(od.Name())+"_case"))
	}
	if len(scalars) > 1 {
		checks = append(checks, strings.Join(scalars, " + ")+" <= 1")
	}
	return cols, checks, fks, children, nil
}

// armTable is a oneof arm's own table, and it owes the schema everything a body's table does.
//
// IT DID NOT. It emitted columns and CHECKs and dropped foreign keys on the floor — the golden
// schema is where that became visible, as three enum columns (`motion_grade.dimension`,
// `motion_grade.proposed`, `motion_petition.class`) sitting with no vocabulary behind them beside
// `motion_rule.binds`, which has one. The arms are where a motion's SUBSTANCE lives, so the record
// enforced its vocabulary everywhere except on the part a seat actually argues about.
//
// It also swallowed a column error with `continue`, which is worse than dropping the constraint: a
// field the generator could not map simply vanished from the table, and the schema built clean with
// a column missing. That reads, from every other test in this package, exactly like a schema that
// has no such field.
func armTable(parent protoreflect.MessageDescriptor, fd protoreflect.FieldDescriptor) (string, error) {
	md := fd.Message()
	var cols []string
	var checks []string
	var fks []string
	var lists []string
	armName := TableName(parent) + "_" + string(fd.Name())
	cols = append(cols, fmt.Sprintf(`  "event_id" INTEGER PRIMARY KEY REFERENCES %q("event_id")`, TableName(parent)))
	for i := 0; i < md.Fields().Len(); i++ {
		f := md.Fields().Get(i)
		// AN ARM'S LIST IS A TABLE OF ITS OWN, as a body's is: a list is rows, never a column.
		if f.IsList() {
			lt, err := listTableNamed(armName, armName, f)
			if err != nil {
				return "", fmt.Errorf("%s (arm %s of %s): %w", f.FullName(), fd.Name(), TableName(parent), err)
			}
			lists = append(lists, lt)
			continue
		}
		col, fchecks, ffks, err := scalarField(f)
		if err != nil {
			return "", fmt.Errorf("%s (arm %s of %s): %w", f.FullName(), fd.Name(), TableName(parent), err)
		}
		cols = append(cols, "  "+col)
		checks = append(checks, fchecks...)
		fks = append(fks, ffks...)
	}
	// THE ARM'S OWN TABLE-LEVEL RULES, which this function used to drop on the floor.
	//
	// A oneof's message arm gets a table of its own, and a table takes CHECKs — but only tableFor
	// asked for them, so a rule spanning two fields of an ARM was authored, generated nothing, and
	// left no trace: the DDL applied cleanly and the constraint simply was not there. Latent rather
	// than live when it was found (no arm declared one yet), which is the only reason it cost
	// nothing; the first arm to need one would have been the first to be silently unprotected.
	mc, err := messageCheckExprs(md)
	if err != nil {
		return "", fmt.Errorf("arm %s of %s: %w", fd.Name(), TableName(parent), err)
	}
	checks = append(checks, mc...)
	var b strings.Builder
	fmt.Fprintf(&b, "\nCREATE TABLE %q (\n%s", armName, strings.Join(cols, ",\n"))
	for _, c := range checks {
		fmt.Fprintf(&b, ",\n  CHECK (%s)", c)
	}
	for _, f := range fks {
		fmt.Fprintf(&b, ",\n  %s", f)
	}
	b.WriteString("\n) STRICT;\n")
	for _, lt := range lists {
		b.WriteString(lt)
	}
	return b.String(), nil
}

// dummyEnum lets recordpb.Word spell a value we hold only as a descriptor and a number, so the
// CHECK constraint carries the SAME words the readers and the seats use. Spelling them here from
// the constant names would be a second vocabulary.
type dummyEnum struct {
	ed protoreflect.EnumDescriptor
	n  protoreflect.EnumNumber
}

func (d dummyEnum) Descriptor() protoreflect.EnumDescriptor { return d.ed }
func (d dummyEnum) Type() protoreflect.EnumType             { return nil }
func (d dummyEnum) Number() protoreflect.EnumNumber         { return d.n }

func snake(s string) string {
	var b strings.Builder
	for i, r := range s {
		if r >= 'A' && r <= 'Z' {
			if i > 0 {
				b.WriteByte('_')
			}
			b.WriteRune(r + 32)
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

// enumTables emits one vocabulary table per enum any column uses, once each and in a stable order.
func enumTables(bodies []protoreflect.MessageDescriptor) (string, error) {
	var order []protoreflect.EnumDescriptor
	seen := map[protoreflect.FullName]bool{}
	// add is DEPENDENCY-FIRST: an enum whose values carry an enum-valued facet references that
	// facet's vocabulary, and each table's INSERTs follow its CREATE with foreign keys on, so the
	// referenced table is emitted before the one that references it — whatever order the field walk
	// reaches them in. `Mint.class` (GapClass) is field 3 and `Mint.class_material` field 25.
	var add func(ed protoreflect.EnumDescriptor)
	add = func(ed protoreflect.EnumDescriptor) {
		if seen[ed.FullName()] {
			return
		}
		seen[ed.FullName()] = true
		for _, dep := range recordpb.EnumFacetTargets(ed) {
			add(dep)
		}
		order = append(order, ed)
	}
	var walk func(md protoreflect.MessageDescriptor)
	walk = func(md protoreflect.MessageDescriptor) {
		for i := 0; i < md.Fields().Len(); i++ {
			fd := md.Fields().Get(i)
			if m := fd.Message(); m != nil {
				walk(m) // the oneof's message arms get their own tables, and their enums too
				continue
			}
			if fd.Kind() != protoreflect.EnumKind {
				continue
			}
			add(fd.Enum())
		}
	}
	// THE ENVELOPE'S OWN VOCABULARY, which no body column reaches.
	//
	// `events.type` is written by the tool, not by a seat, so the walk above never sees it — and it
	// was therefore the only enum-valued column in the record with no wall behind it, in the column
	// every join keys on. It is seeded explicitly rather than inferred, because "the walk did not
	// find it" and "no such vocabulary is wanted" are the same silence.
	for _, ed := range []protoreflect.EnumDescriptor{
		recordpb.EventType(0).Descriptor(),
	} {
		add(ed)
	}
	for _, md := range bodies {
		walk(md)
	}
	var b strings.Builder
	for _, ed := range order {
		t, err := enumTable(ed)
		if err != nil {
			return "", err
		}
		b.WriteString(t)
	}
	return b.String(), nil
}

// messageCheckExprs validates a message's table-level rules and returns their expressions.
//
// ONE IMPLEMENTATION, TWO CALLERS: a body message's table (tableFor) and a oneof arm's table
// (armTable). It was inlined in the first and absent from the second, which is how the arms came
// to generate tables with no message-level CHECKs at all.
//
// THE `why` IS REQUIRED, and that is not decoration. A CHECK that fires carrying only its
// expression tells a reader what was refused and nothing about which invariant they walked into.
func messageCheckExprs(md protoreflect.MessageDescriptor) ([]string, error) {
	var out []string
	for _, c := range MessageChecks(md) {
		if c.GetExpr() == "" {
			return nil, fmt.Errorf("%s declares a check with no expression", md.FullName())
		}
		if c.GetWhy() == "" {
			return nil, fmt.Errorf("%s declares the check %q and does not say what it protects — "+
				"a constraint that fires with only its expression tells a reader what was refused and nothing "+
				"about which invariant they walked into", md.FullName(), c.GetExpr())
		}
		out = append(out, c.GetExpr())
	}
	return out, nil
}

// MessageChecks reads the table-level rules a message declares.
func MessageChecks(md protoreflect.MessageDescriptor) []*recordpb.SqlCheck {
	out, _ := proto.GetExtension(md.Options(), recordpb.E_Check).([]*recordpb.SqlCheck)
	return out
}

// evidenceCheckIndexesSQL is one index per recordsql.EvidenceTables row, on its check table's anchor
// column and event: a seat's latest check of an anchor (gap_refresh's checks), and the checks
// of the anchor one gap's demand reaches, asked per anchor.
func evidenceCheckIndexesSQL() string {
	var b strings.Builder
	for _, t := range EvidenceTables {
		b.WriteString(`CREATE INDEX "` + t.CheckTable + `_` + t.CheckIDColumn + `" ON "` + t.CheckTable +
			`" ("` + t.CheckIDColumn + `", "event_id");` + "\n")
	}
	return b.String()
}
