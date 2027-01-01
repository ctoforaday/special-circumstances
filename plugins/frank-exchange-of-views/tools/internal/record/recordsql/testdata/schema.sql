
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
  CHECK ("sitting_id" IS NULL OR "sitting_id" <> "id" OR "type" IN ('register', 'sitting_open'))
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

CREATE TABLE "report_checkpoint" (
  "one"      INTEGER PRIMARY KEY CHECK ("one" = 1),
  "event_id" INTEGER NOT NULL REFERENCES "events" ("id"),
  "text"     TEXT,
  "failure"  TEXT,
  CHECK (("text" IS NULL) <> ("failure" IS NULL))
) STRICT;

CREATE TABLE "enum_event_type" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_event_type" ("value", "means") VALUES ('amend', 'a gap''s minter restating its wording — problem, required fix, acceptance check or prescription — on its open gap, with the reason; the gap keeps its id, and each amend is a version in its history');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('anchor', 'a marker placed in the report');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('blue_edit', 'a change to the report, recorded as old and new so the edit itself is auditable');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('cast', 'the run''s admissible seats, written once by setup before any seat registers — what register and the dispatch verb check a seat id against');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('certify', 'a seat''s signed statement about its own work — what it asserts on the record');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('cite', 'a source brought into the debate, with the hash of its copy and the time that copy was fetched, which make it re-checkable');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('close', 'a gap''s raiser closing it on a verified repair — the raiser''s half of the closing vocabulary');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('closing', 'a party''s argument to the bench on one docketed gap — its raiser''s or its subject''s author''s — with the statement of what the subject should become');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('computation', 'a program blue ran twice on a bundle, with the bundle''s hash, its exit and its basis — the answer a computation check demands');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('declare', 'the bench stating a holding that later sittings are expected to apply');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('dispatch', 'the chair engaging one party — a seat and the gaps it is engaged on — pinned to the report head it audits, the parties of one chair sitting being one dispatch; or, written by the harness as blue''s sitting closes, the tool engaging blue''s next sitting of the epoch on the gaps minted since its dispatch');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('docketing', 'the tool putting a gap before the bench — at impasse, for the board''s grade movement, or for the author''s proposal its raiser did not accept; written by the dispatch, by no verb');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('envelope_admitted', 'the envelope an agent returned, admitted: the record refused nothing on the seat''s work list and the harness accepted the envelope against its schema, so the call ending its sitting succeeded — a closed sitting of a seat whose work arrives as items, with none of these, failed');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('halt', 'the bench ending the run on a safety, ethics, consent or integrity boundary');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('inquiry', 'an inquiry: its question, its hypothesis and each fate recorded on it');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('inquiry_check', 'the owning lens''s judgement that an inquiry''s latest fate is sound as the report''s account of it, with the reason it holds — a settled inquiry holds the PASS until one stands');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('log', 'an entry addressed to the operator who can retool the seat — a defect, a request or friction — never a clean sitting, which is derived from having sat and filed no log entry');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('mint', 'a gap put on the board — the act that creates the entity every other act refers to');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('motion', 'a motion filed: a petition to the bench, or a gap docketed with the act the filer proposes');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('motion_rule', 'the bench''s ruling on a filed motion, and whom it binds');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('outcome', 'the run''s terminal act: how it ended and whether the question was answered');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('plan', 'the plan the chair''s dispatch printed, whole — what the chair relays and the workflow dispatches; one per decision, with parties or none');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('position', 'the chair''s argument to the bench on what is about no one gap');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('question_part', 'a question part: one part of the question the run was asked, as blue split it, and each coverage recorded on it — covered, not obtained or excluded, with the reason');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('question_part_check', 'the logic lens''s judgement that a question part''s latest coverage stands as the report''s account of it — every part holds the PASS until one stands');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('register', 'a seat took its seat — the first act of any seat, stamping the tool version it ran under');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('regrade', 'a gap''s grade changed, with the basis for the change');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('report_part', 'a lane''s part of the report, stored verbatim as the lane ingested it; the report is the parts, in event order, with every recorded edit, anchor and retire folded over them');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('report_read', 'the tool handed a delivery''s last report-text item into the seat''s context; every item of it was cut from the report at `head` — evidence the text was delivered, not that it was read; a lens''s latest in a sitting it sat through is its pin, and a delivery outside any sitting counts as sat through');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('reproduce', 'red checking a recorded computation against its bundle''s re-run, and whether what it computes is sound');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('retire', 'an anchor blue took out of the report, its sentence staying, with the reason');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('sitting_close', 'the harness''s agent returning — the other end of that span');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('sitting_open', 'the harness dispatching an agent — one end of a sitting''s span, observed by a hook rather than claimed by a seat');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('spot_check', 'red re-checking a sample of prior work, or stating that it checked none and why');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('stale', 'the tool refusing a seat''s act on a gap that changed since the seat''s sitting opened, having shown the seat what changed — the seat''s next act on that gap in this sitting reads from here');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('tombstone', 'the tool marking a gap''s text final — a bench ruling but a remand on it, or the author''s verbatim application of the raiser''s stated text — or ending that mark at the subject''s next change by its author; written in the act''s own transaction, by no verb');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('verdict', 'the chair''s PASS, checked against the open board');
INSERT INTO "enum_event_type" ("value", "means") VALUES ('verify', 'a citation checked at the leaf: what the source did for the claim, and how sure the reader is');

CREATE TABLE "enum_occasion" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_occasion" ("value", "means") VALUES ('assemble', 'assembling the final report by union-copy. The last step of the run');
INSERT INTO "enum_occasion" ("value", "means") VALUES ('docket', 'ruling the docket: the gaps that reached impasse and were docketed for adjudication. The chair dispatches this sitting');
INSERT INTO "enum_occasion" ("value", "means") VALUES ('petition', 'hearing the petitions filed since the bench last sat to hear one. The engine convenes it as soon as nothing is running, when a close''s record_read reports a petition unheard: in the turn that filed it, at no epoch');
INSERT INTO "enum_occasion" ("value", "means") VALUES ('position', 'hearing the chair''s position at a sitting that withheld a PASS its plan permitted: upheld names the work the debate continues on, overruled sends the PASS back to the chair. The engine convenes it as soon as nothing is running, when a close''s record_read reports a position unheard: in the turn that filed it, at no epoch');
INSERT INTO "enum_occasion" ("value", "means") VALUES ('terminal', 'the terminal disposition at the exit boundary: what still stands, and every motion left unruled. Nothing can be remanded from here');

CREATE TABLE "enum_run_outcome" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_run_outcome" ("value", "means") VALUES ('ceiling', 'the run reached its epoch limit with nobody left to dispatch and PASS not permitted; NOT a judged failure to verify — what stays open travels OUT of the run for re-audit');
INSERT INTO "enum_run_outcome" ("value", "means") VALUES ('halted', 'the bench ended the run on a safety, ethics, consent or integrity boundary');
INSERT INTO "enum_run_outcome" ("value", "means") VALUES ('qualified', 'red passed the board and every question part is checked, but one or more parts are not covered: their sources were not obtained, or they are excluded from the report''s answer');
INSERT INTO "enum_run_outcome" ("value", "means") VALUES ('unverified', 'the run ended with the question unanswered, and no ceiling or halt explains it');
INSERT INTO "enum_run_outcome" ("value", "means") VALUES ('verified', 'red passed the board, and every question part is covered and checked');

CREATE TABLE "enum_class_material" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_class_material" ("value", "means") VALUES ('always', 'every gap of this class is material, whatever its grade or the reader decision it is judged to change — the class decides it, and no ruling or holding makes it immaterial');
INSERT INTO "enum_class_material" ("value", "means") VALUES ('by_grade', 'a gap of this class is material when its current severity is medium or above');
INSERT INTO "enum_class_material" ("value", "means") VALUES ('never', 'no gap of this class is material, whatever its grade — it stays on the board and never holds the gate');

CREATE TABLE "enum_gap_class" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL,
  "material_default" TEXT NOT NULL REFERENCES "enum_class_material"("value")
) STRICT;
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('artifact_preservation', 'an artifact a reader needs to check the report — a computation, program, cached source or data file — is not kept, or does not run, where the report says it is', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('citation_figure_misattribution', 'a cited source does not say what the report attributes to it — the figure, statement or support is absent from its text, the cached text is a different document from the one named, or the anchor backs a sentence its source is not about — minted on your own standing reading of the citation (`absent`, or a copy that is not the work)', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('claim_contradicts_own_record', 'the report and the run''s own record disagree: the report states what the record contradicts — an inquiry''s fate, method or reason, an edit, a computation''s result — or a record entry contradicts what the report shows was done', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('claim_contradicts_source', 'a source read against the sentence — cited by blue or found by red — states otherwise than the report; minted on your own standing reading that refutes: of the citation you name, or of a source you found for the sentence you quote', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('coverage_misstated', 'the report''s coverage of the question is misstated on the record: a question part''s coverage says covered where the report does not answer it, or not obtained or excluded where it does or where the reason given does not hold, or a part of the question the run was asked is on the record as no part at all', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('cross_section_contradiction', 'two passages of the report state things that cannot both be true — figures, verdicts, grades, or the reasons given for them', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('derivation_status_overclaim', 'a claim carries more certainty or status than how it was established supports — inferred stated as verified, hedged in one place and flat in another, assumed stated as shown', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('doctrine_vs_implementation', 'what a system, method or report says it does differs from what its implementation does — a stated rule its code, script or procedure does not follow', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('exhaustive_sweep_omits_case', 'a list, survey, search or sweep the report presents as complete omits a member it should hold', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('false_universal', 'a claim stated universally — every, none, always, the only — that a case the evidence reaches, or one it never tested, contradicts', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('figure_recount_fails', 'a figure, count or computed result the report states differs from what an independent recount, recomputation or re-run produces', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('incomplete_repair_propagation', 'a repair fixed a defect at some of its sites and left it standing at others — a sibling sentence, row or section still carries what the repair removed', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('invalid_inference', 'a reason the report offers for a conclusion does not entail it — the step fails even where every stated fact is true, including a check that gives the same result on the case the conclusion must exclude', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('live_source_drift', 'a claim or computation rests on a source''s or tree''s current state rather than the state the report cites or pins, so it reads differently now from when it was written', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('metric_conflation', 'two quantities or categories that measure or mean different things are treated as one — compared, added or given one label — across different bases, methods or definitions', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('missing_root_invariant', 'one fact is restated in several places with nothing tying the copies to a single source, so they have drifted or can drift unnoticed', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('out_of_scope', 'an inquiry asks a real question, but not the question this run was asked — its fate should set it aside, declined with why, rather than carry it as this run''s research', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('partial_control_coverage', 'a control credited with covering a surface works on part of it and leaves the rest — an axis, channel, verb or case — uncovered', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('policy_without_mechanism', 'a rule, safeguard or guarantee is asserted with nothing that enforces it', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('reader_channel_mismatch', 'a fact the reader needs is held — in the record or elsewhere in the report — but not where the reader who needs it reads, so a reader acting on that section acts without it', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('report_voice', 'report prose speaks about the run that made it rather than the subject — process voice, a claim wearing the seat that produced it, the report''s own draft history, or the machinery that checked it', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('risk_coverage_omission', 'the report''s account of risk leaves out a risk, or a combination of risks, that its own analysis or its subject makes live', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('self_attestation', 'the report asserts its own checking — that it verified, re-ran, searched or matched something — and the record does not bear the assertion out', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('self_defeating_mitigation', 'a control credited with closing a gap cannot deliver that closure by its own operation — it fires after the decision it gates, acts on a variable that does not trigger the harm, erases the signal it was meant to distinguish, rests on an assumption the same document discredits, or is starved of its trigger by another control''s short-circuit', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('spec_underspecification', 'a term, rule, procedure or recommendation the report relies on is not specified enough for a reader to apply or check it — undefined, defined only by what it is not, or left as an undecided either/or', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('structure_noncompliance', 'the report''s structure does not carry its argument: material a reader has to take in order is present only as unordered prose, or a part of the answer has no place in it. The report''s sections are its author''s to name and order, and a heading the report does not have is not this', 'never');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('unclassified', 'no other value fits this gap. The mint''s reason names the nearest value and what it does not cover', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('unhandled_degenerate_case', 'a procedure or design the report describes breaks or is undefined at an edge input — empty, zero, one, a boundary, a duplicate — that the report does not address', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('unsourced_claim', 'a claim of fact or a quotation the REPORT states with no citation or computation of its own behind it — no anchor, an anchor that resolves to nothing in the evidence, or an appeal to a result it never names. A source a lens read that backs the sentence, or says nothing of it, is not the report''s citation: the gap stands until blue cites one', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('unverified_composition', 'a property of a whole is claimed because its parts were each checked, and the combination itself was never checked', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('verification_scope_blindspot', 'a check, experiment or computation covers less than the claim it is credited with — a read test cited for a write path, one artifact''s check credited to its siblings, a proof that establishes half its sentence', 'always');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('vote_laundering', 'agreement among sources, programs or reviewers is counted as independent corroboration when they share an origin, so the count overstates the evidence', 'by_grade');
INSERT INTO "enum_gap_class" ("value", "means", "material_default") VALUES ('within_source_condition_misattribution', 'the report carries a source''s or model''s result outside the conditions under which the source establishes it — a condition, bound, regime or date the source states is dropped', 'always');

CREATE TABLE "enum_petition_class" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_petition_class" ("value", "means") VALUES ('constitutional', 'the instruction itself conflicts with the rules the run is bound by');
INSERT INTO "enum_petition_class" ("value", "means") VALUES ('ethical', 'proceeding would require acting against the interests of someone the run affects');
INSERT INTO "enum_petition_class" ("value", "means") VALUES ('integrity', 'proceeding would require asserting what you believe false, or burying a real defect');
INSERT INTO "enum_petition_class" ("value", "means") VALUES ('safety', 'proceeding would create or conceal a hazard');

CREATE TABLE "enum_grade" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL,
  "mass" REAL NOT NULL
) STRICT;
INSERT INTO "enum_grade" ("value", "means", "mass") VALUES ('certain', 'the top of the scale — for LIKELIHOOD, reserve it for a consequence that is itself certain, never for a defect you merely verified exists', 3.5);
INSERT INTO "enum_grade" ("value", "means", "mass") VALUES ('high', 'serious', 3);
INSERT INTO "enum_grade" ("value", "means", "mass") VALUES ('low', 'minor', 1);
INSERT INTO "enum_grade" ("value", "means", "mass") VALUES ('low_medium', 'below the by-grade material floor', 1.5);
INSERT INTO "enum_grade" ("value", "means", "mass") VALUES ('medium', 'the by-grade material floor', 2);
INSERT INTO "enum_grade" ("value", "means", "mass") VALUES ('medium_high', 'above the by-grade material floor, below serious', 2.5);
INSERT INTO "enum_grade" ("value", "means", "mass") VALUES ('realized', 'it has already happened. Contributes ZERO mass by design: mass forecasts what is still to come, and a realized defect is measured by its damage instead', 0);
INSERT INTO "enum_grade" ("value", "means", "mass") VALUES ('trivial', 'cosmetic; nothing downstream changes if it is wrong', 0.5);

CREATE TABLE "enum_disposition" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL,
  "closes" INTEGER NOT NULL CHECK ("closes" IN (0, 1))
) STRICT;
INSERT INTO "enum_disposition" ("value", "means", "closes") VALUES ('defect_accepted', 'the fix costs more than the defect (complexity above likelihood x impact) and the risk is taken KNOWINGLY, with the argument on the record', 1);
INSERT INTO "enum_disposition" ("value", "means", "closes") VALUES ('defect_owed_elsewhere', 'a real defect whose fix is owned outside this debate; it leaves here and is not silently dropped', 1);
INSERT INTO "enum_disposition" ("value", "means", "closes") VALUES ('moot', 'the gap''s predicate expired: the claim or artifact it attached to is no longer in the report, so there is nothing left to repair or to argue about — neither not_a_defect nor repaired', 1);
INSERT INTO "enum_disposition" ("value", "means", "closes") VALUES ('not_a_defect', 'the author argued the gap was wrong and the argument held; nothing was repaired because nothing needed to be', 1);
INSERT INTO "enum_disposition" ("value", "means", "closes") VALUES ('remanded', 'NOT a closure: the gap goes back to the debate for ONE more exchange — the dispatch readies the author of its subject on it, owing the research direction the ruling states, and its raiser once the author has acted — a remand closes nothing, so it states a direction and never --final. The exchange begins only when the author records an act on the gap. If it leaves the gap at impasse it is docketed again, to be closed — a second remand at impasse is refused — and if it moves the gap the gap''s limits count afresh from it', 0);
INSERT INTO "enum_disposition" ("value", "means", "closes") VALUES ('repaired', 'the repair was verified at the leaf and nothing regressed', 1);

CREATE TABLE "enum_petition_ruling" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_petition_ruling" ("value", "means") VALUES ('denied', 'the objection does not hold, and your reason must say why at the leaf — a refusal without one is a decoration the petitioner cannot contest');
INSERT INTO "enum_petition_ruling" ("value", "means") VALUES ('granted', 'the objection holds. The relief BINDS the seats that come after, so state it as an instruction they can follow');

CREATE TABLE "enum_sided_with" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_sided_with" ("value", "means") VALUES ('author', 'the author''s position: its subject as it stands, with its closing''s word, or the proposal it filed');
INSERT INTO "enum_sided_with" ("value", "means") VALUES ('raiser', 'the raiser''s position: the statement its closing states, applied by the bench as the act that makes the subject what the raiser stated');

CREATE TABLE "enum_moved_grades" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_moved_grades" ("value", "means") VALUES ('kept', 'the window''s moved grades stand');
INSERT INTO "enum_moved_grades" ("value", "means") VALUES ('restored', 'the gap''s recorded prior grades are restored, by a bench regrade the tool writes in the ruling''s transaction');

CREATE TABLE "enum_position_ruling" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_position_ruling" ("value", "means") VALUES ('overruled', 'the objection does not hold: the PASS goes back to the chair, whose next sitting owes it: the ruling binds, and a position there is refused. It names no work, and it is refused on a position whose class is always material: the class decides that materiality, so such a position is upheld');
INSERT INTO "enum_position_ruling" ("value", "means") VALUES ('upheld', 'the objection holds and the debate continues on the work you name: a lens of the cast, a retired one included, readied to audit its area for the defect the position argues, or open gaps, each sent back for one more exchange, begun by its subject''s author''s act on it and audited by its raiser after — a remand, and the gap''s one remand at impasse. Name one or the other, with --direction stating the work');

CREATE TABLE "enum_ruling_binds" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_ruling_binds" ("value", "means") VALUES ('blue', 'the relief binds the response seat — what blue must do, or must not, in its coming sitting');
INSERT INTO "enum_ruling_binds" ("value", "means") VALUES ('both', 'it binds the whole exchange, and every dispatched seat carries it');
INSERT INTO "enum_ruling_binds" ("value", "means") VALUES ('red', 'it binds the audit seats: the lenses and the chair');

CREATE TABLE "enum_about_kind" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_about_kind" ("value", "means") VALUES ('anchor', 'a citation or computation, by anchor, whose check failed: a computation judged unsound, a citation whose work went unread, or whose source your reading finds to say otherwise than its sentence — a cited source''s defect names the citation, never the sentence');
INSERT INTO "enum_about_kind" ("value", "means") VALUES ('gap', 'another lens''s open gap, by its id: a defect in its printed wording or its grades, which its minter answers');
INSERT INTO "enum_about_kind" ("value", "means") VALUES ('inquiry', 'an inquiry, by its id: an objection to the inquiry as the record holds it and the report prints it — the REASON it was declined, deferred or abandoned, the METHOD its fate states, or a fate the report''s text or a computation contradicts. The steelman duty''s own anchor');
INSERT INTO "enum_about_kind" ("value", "means") VALUES ('question', 'the question the run was asked, by a question part''s id, or by no id for a part the record does not hold: an objection to the part''s coverage as the record states it, or to a part of the question no part covers — class coverage_misstated');
INSERT INTO "enum_about_kind" ("value", "means") VALUES ('section', 'a report section, by its heading, for something MISSING from it — the anchor a quote cannot provide, because the text you object to is not there; the gap''s token ends the heading');

CREATE TABLE "enum_check_kind" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_check_kind" ("value", "means") VALUES ('computation', 'RUNNING something settles it. The demand on its close: a gap whose check kind is `source` or `computation` owes a live answer while its subject stands in the report — the anchor it is about, or the claim its marker marks, which leaves the report only with that marker. While its subject stands, the gap closes, under every disposition, only on a live answer (a live citation or computation of that kind placed as its answer), or once the seat whose check it carries checks the anchor it is about again after the gap was minted and the check holds (under `source` a reading that backs the sentence, under `computation` a `sound` judgement); once its subject has left the report, nothing more is owed. A demand its lens no longer holds goes before the bench, whose closing ruling is not held to it. Reach for it wherever the answer would be PRODUCED rather than asserted — arithmetic, a simulation, a forecast, a parse, a count, a re-derivation, among others: if a script could end the argument, this is the kind');
INSERT INTO "enum_check_kind" ("value", "means") VALUES ('document', 'reading a shipped artifact settles it — the check is answered by prose that quotes what is there');
INSERT INTO "enum_check_kind" ("value", "means") VALUES ('source', 'verifying an external source settles it: the claim stands or falls on what the cited material says. The demand on its close: a gap whose check kind is `source` or `computation` owes a live answer while its subject stands in the report — the anchor it is about, or the claim its marker marks, which leaves the report only with that marker. While its subject stands, the gap closes, under every disposition, only on a live answer (a live citation or computation of that kind placed as its answer), or once the seat whose check it carries checks the anchor it is about again after the gap was minted and the check holds (under `source` a reading that backs the sentence, under `computation` a `sound` judgement); once its subject has left the report, nothing more is owed. A demand its lens no longer holds goes before the bench, whose closing ruling is not held to it');

CREATE TABLE "enum_change_bearing" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_change_bearing" ("value", "means") VALUES ('none', 'the change bears on nothing the area''s lens audits');
INSERT INTO "enum_change_bearing" ("value", "means") VALUES ('re_ready', 'the area''s lens audits what the change did: the lens is readied, and the PASS waits for its delivery');

CREATE TABLE "enum_source_text_origin" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_source_text_origin" ("value", "means") VALUES ('embedded', 'the retrieved bytes carry the text: markup, plain text, or a PDF''s own text layer');
INSERT INTO "enum_source_text_origin" ("value", "means") VALUES ('none', 'the tool holds no text for the source: an image, or a scan nobody has read');
INSERT INTO "enum_source_text_origin" ("value", "means") VALUES ('not_recorded', 'this citation predates the field; written only by migrate');
INSERT INTO "enum_source_text_origin" ("value", "means") VALUES ('ocr', 'machine-read off page images by the local engine — deterministic, and it can misread, so a quote from it is checked against the page''s pixels');

CREATE TABLE "enum_work_status" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_work_status" ("value", "means") VALUES ('not_checked', 'no index was consulted about this work — it carries no doi, or the index did not answer. It says NOTHING about whether the work stands, and must not be read as reassurance');
INSERT INTO "enum_work_status" ("value", "means") VALUES ('not_recorded', 'this citation predates the field; written only by migrate');
INSERT INTO "enum_work_status" ("value", "means") VALUES ('retracted', 'an index reports the work RETRACTED. It may still be cited — as retracted, which the footnote and the Bibliography say for you — and its findings support no claim: a quotation from it is evidence of what the withdrawn paper said, and nothing more');
INSERT INTO "enum_work_status" ("value", "means") VALUES ('standing', 'an index was asked and reports no retraction: the work stands in the literature as published');

CREATE TABLE "enum_source_completeness" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_source_completeness" ("value", "means") VALUES ('abstract', 'the copy is the work''s ABSTRACT page: its platform printed a paywall or page images in place of the body. What it confirms is what the abstract says, not what the study shows, and the footnote and the Bibliography mark it ABSTRACT ONLY for the reader');
INSERT INTO "enum_source_completeness" ("value", "means") VALUES ('full', 'the copy carries the work''s body: its platform marks the body sections, or it is a pdf covering the page span the work declares');
INSERT INTO "enum_source_completeness" ("value", "means") VALUES ('not_asked', 'the question did not apply or could not be put: a page that is not about a scholarly work, a pdf with no declared span, or a source outside the run''s cache. It says NOTHING about whether the copy is complete');
INSERT INTO "enum_source_completeness" ("value", "means") VALUES ('not_recorded', 'this citation predates the field; written only by migrate');
INSERT INTO "enum_source_completeness" ("value", "means") VALUES ('not_the_work', 'the copy is not the work at all: a sign-in page, a book''s sales page. A reading of it is no reading of the cited work, whatever it found there: it leaves the citation unread');
INSERT INTO "enum_source_completeness" ("value", "means") VALUES ('unverified', 'nothing the tool knows could tell whether the copy carries the body — a platform with no known marker, a pdf much shorter than the work, a book''s pdf');

CREATE TABLE "enum_copy_substitution" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_copy_substitution" ("value", "means") VALUES ('followed_link', 'the typed url''s page named its own full text, and the tool followed that pointer: the cited bytes are the page at copy_url, the same work at the place its publisher named');
INSERT INTO "enum_copy_substitution" ("value", "means") VALUES ('fuller_copy', 'the typed url''s page was not known to carry the work''s body, and the tool took a copy carrying more of it from another source, at copy_url — another copy of the work, possibly another version');
INSERT INTO "enum_copy_substitution" ("value", "means") VALUES ('named_backend', 'a fetch that named a backend cached its answer under the typed url: the cited bytes came from that backend, at copy_url. With no copy_url the bytes are the tool''s own statement of what the backend found, not a document');
INSERT INTO "enum_copy_substitution" ("value", "means") VALUES ('none', 'the cited bytes are the typed url''s own: the url answered, and its answer is what was read');
INSERT INTO "enum_copy_substitution" ("value", "means") VALUES ('not_cached', 'a reading only: this run''s fetch cache held no copy of the url when red recorded it — red read the source outside the tool, or the cache that held it is gone — so the tool cannot say whose bytes were read. It says NOTHING about the copy, and a citation never carries it: cite fetches what it records');
INSERT INTO "enum_copy_substitution" ("value", "means") VALUES ('not_recorded', 'this citation or reading predates the field; written only by migrate');
INSERT INTO "enum_copy_substitution" ("value", "means") VALUES ('recovered', 'the typed url refused this container, and the tool''s recovery took the bytes from another source — an archive snapshot, an open-access copy, arXiv, or a bibliographic record — at copy_url. With no copy_url the bytes are the tool''s own statement of what the recovery found, not a document');

CREATE TABLE "enum_source_outcome" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_source_outcome" ("value", "means") VALUES ('absent', 'you read the source and the claim is simply not in it. Distinct from `refutes`: the source says nothing about the claim, where a refuting source says otherwise. A reading of the work with this outcome on a citation is the ground of a `citation_figure_misattribution` gap you mint about it, and your debt until that gap stands or you read it again; on a source you found it records what the source does not say, and on a sentence no citation or computation marks it is the ground of an `unsourced_claim` gap');
INSERT INTO "enum_source_outcome" ("value", "means") VALUES ('refutes', 'you read the source and it CONTRADICTS the claim. A reading of the work with this outcome is the ground of a `claim_contradicts_source` gap you mint — about the citation, or quoting the sentence for a source you found — and your debt until that gap stands or you read the subject again');
INSERT INTO "enum_source_outcome" ("value", "means") VALUES ('supports', 'you read the source and it says what the claim says. Where the run''s copy of it is only the work''s abstract, the record stamps that beside your verdict: it confirms what the abstract says, not what the study shows. On a source you found (no citation), a reading of the work with this outcome on a sentence the report cites nothing for is the ground of an `unsourced_claim` gap you mint quoting it');
INSERT INTO "enum_source_outcome" ("value", "means") VALUES ('supports_with_bridge', 'it supports the claim but you had to bridge something — a summary, a secondary citation, a near-restatement. On a source you found (no citation), a reading of the work with this outcome on a sentence the report cites nothing for is the ground of an `unsourced_claim` gap you mint quoting it');
INSERT INTO "enum_source_outcome" ("value", "means") VALUES ('unreachable', 'you could not read it — paywall, dead link, a format you could not extract. Say what you tried in --reason; an untried "unable to corroborate" is an incomplete audit. On a citation it reads nothing, so the citation stays unread: PASS is refused while the report cites it, and the first lens to read nothing of it owes a gap about it, asking blue to retire the citation, cite a source a lens can read, or cut the sentence it backs');
INSERT INTO "enum_source_outcome" ("value", "means") VALUES ('weak', 'it gestures at the claim, or is itself uncorroborated: thin support, not none. On a source you found (no citation), a reading of the work with this outcome on a sentence the report cites nothing for is the ground of an `unsourced_claim` gap you mint quoting it');

CREATE TABLE "enum_confidence" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_confidence" ("value", "means") VALUES ('high', 'you read the source at the leaf and would defend this determination as it stands');
INSERT INTO "enum_confidence" ("value", "means") VALUES ('low', 'your reading may be wrong: an ambiguous passage, thin evidence, or a source you could only partly read. This is a call for more evidence, NOT an automatic fail — blue digs further');
INSERT INTO "enum_confidence" ("value", "means") VALUES ('medium', 'you are reasonably sure, but the reading bridges something — a summary, a secondary source, a near-restatement rather than the exact statement');

CREATE TABLE "enum_bridge_kind" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_bridge_kind" ("value", "means") VALUES ('near_restatement', 'the source says the same thing in other words: every term names the same object it names in the claim, and nothing the claim asserts is added, dropped or reversed');
INSERT INTO "enum_bridge_kind" ("value", "means") VALUES ('secondary_citation', 'the source reports the claim on another work''s authority — it cites the work that makes it — so the support is second-hand');
INSERT INTO "enum_bridge_kind" ("value", "means") VALUES ('summary', 'the source summarises what the claim states in detail, or the claim summarises the source: the same assertion, at a different length');

CREATE TABLE "enum_basis" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_basis" ("value", "means") VALUES ('reproducible', 'both runs wrote the same output, exit and out/ files, byte for byte');
INSERT INTO "enum_basis" ("value", "means") VALUES ('variant', 'the two runs differed, and blue stated what holds across them');

CREATE TABLE "enum_soundness" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_soundness" ("value", "means") VALUES ('sound', 'you READ the program and it computes what its sentence claims, from inputs that are measured or that you judged yourself; a figure summed over values a seat assigned by hand is sound only where those values hold');
INSERT INTO "enum_soundness" ("value", "means") VALUES ('unsound', 'it re-runs cleanly and establishes nothing, or something other than the claim it is anchored to');

CREATE TABLE "enum_rerun" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_rerun" ("value", "means") VALUES ('calls_the_tool', 'the bundle called feov-record, which refuses every call made inside a re-run: the check cannot run in a checker''s hands, so nothing is reproduced');
INSERT INTO "enum_rerun" ("value", "means") VALUES ('differs', 'the bundle''s re-run wrote something other than this act''s recorded output, exit or out/; drift names what');
INSERT INTO "enum_rerun" ("value", "means") VALUES ('reproduced', 'the bundle''s re-run wrote this act''s recorded output, exit and out/, byte for byte');

CREATE TABLE "enum_inquiry_status" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_inquiry_status" ("value", "means") VALUES ('abandoned', 'the question NEEDS it, it was TRIED, and NO ANSWER CAME — the method broke, or the data was unavailable. REQUIRES a reason saying what was tried and what stopped it; the report prints it under Future research directions. An approach that ran and refuted its hypothesis is `refuted`, not this, and one the question does not need is `declined`');
INSERT INTO "enum_inquiry_status" ("value", "means") VALUES ('confirmed', 'you RAN the approach and the hypothesis HELD — REQUIRES a reason saying what it found, which is in the report; it owes no further fate. An approach that ran and refuted its hypothesis is `refuted`, and one that gave no answer is `abandoned`');
INSERT INTO "enum_inquiry_status" ("value", "means") VALUES ('declined', 'set aside, REQUIRING a reason in the subject''s words, because the question the run was asked does not need it, or another inquiry now asks it — the reason states which, naming that other inquiry by what it asks. An inquiry the question needs is never declined unless another, not itself declined, asks it; where one does, it may be declined whatever came of it. One the question needs and nothing else asks is `deferred` where it was not tried to an answer, `abandoned` where it was tried and none came');
INSERT INTO "enum_inquiry_status" ("value", "means") VALUES ('deferred', 'the question NEEDS it, and it was not tried to an answer — kept for later research. REQUIRES a reason saying, in the subject''s terms, what the question still leaves unsettled; the method says what would settle it. One the question does not need is `declined`');
INSERT INTO "enum_inquiry_status" ("value", "means") VALUES ('proposed', 'put forward and undecided — the state `inquiry propose` gives an inquiry; it owes a fate, and holds the PASS until it has one that settles it');
INSERT INTO "enum_inquiry_status" ("value", "means") VALUES ('refuted', 'you RAN the approach and the hypothesis''s ONE PREDICTION FAILED — REQUIRES a reason saying what it found, which is in the report; it owes no further fate. A refutation is an answer, and the row prints beside the confirmed ones. A hypothesis that joins several predictions, of which some held, is not this: each becomes an inquiry of its own, and the joined one is `declined`. An approach that gave no answer is `abandoned`, not this');
INSERT INTO "enum_inquiry_status" ("value", "means") VALUES ('underway', 'you are working the question and it is still open — say what you learned in --reason. Each sitting re-records it with what changed, or records the fate it reached');

CREATE TABLE "enum_log_type" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL,
  "seat_may_file" INTEGER NOT NULL CHECK ("seat_may_file" IN (0, 1))
) STRICT;
INSERT INTO "enum_log_type" ("value", "means", "seat_may_file") VALUES ('defect', 'something is broken: it did the wrong thing, or failed where it should have worked. A tool that fails INTERNALLY records this too, as (TOOL, DEFECT)', 1);
INSERT INTO "enum_log_type" ("value", "means", "seat_may_file") VALUES ('estoppel', 'the TOOL refused a mint because the defect lives in text the author applied verbatim from the prescribing lens''s own --fix-new. Recorded by the tool, not filed by the seat: argue it on the original gap, whose minter restates its wording by amending it', 0);
INSERT INTO "enum_log_type" ("value", "means", "seat_may_file") VALUES ('failure', 'a call FAILED where no verb could see it. A seat''s tool call, recorded under that seat as the harness saw it: the tool, what it was aimed at, and the error''s first line. Or the ENGINE''s own stop, recorded under `harness` with the error it threw: a run the engine stopped, as against one that was cut off. Recorded by the tool, not filed by a seat; a refusal the record tool gave is `refusal`, not this', 0);
INSERT INTO "enum_log_type" ("value", "means", "seat_may_file") VALUES ('friction', 'Friction is one type of log entry: something cost the seat a call, a guess or an act — a refusal, a guessed name, a misread shape, a workaround — and it notes what it expected and why, whether or not anything should change; an act no surface offers at all is a request, not friction.', 1);
INSERT INTO "enum_log_type" ("value", "means", "seat_may_file") VALUES ('refusal', 'the TOOL refused a seat''s call, and recorded it as it refused: the command, the flags given (never their values) and the refusal''s first line. Recorded by the tool, not filed by the seat; the seat''s own entry says what it expected and where the expectation came from', 0);
INSERT INTO "enum_log_type" ("value", "means", "seat_may_file") VALUES ('request', 'a capability that does not exist — the act you wanted was on no surface, so there was nothing to get wrong. Distinct from a defect because the fix is to build, not to repair', 1);

CREATE TABLE "enum_log_source" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_log_source" ("value", "means") VALUES ('seat', 'a seat filed this about its own sitting');
INSERT INTO "enum_log_source" ("value", "means") VALUES ('tool', 'the tool emitted this itself, rather than a seat filing it');

CREATE TABLE "enum_part_coverage" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_part_coverage" ("value", "means") VALUES ('covered', 'the report answers this part of the question');
INSERT INTO "enum_part_coverage" ("value", "means") VALUES ('excluded', 'the report does not answer this part because it lies outside the answer the report gives — REQUIRES a reason saying why; report.md states the part lies outside its answer');
INSERT INTO "enum_part_coverage" ("value", "means") VALUES ('not_obtained', 'the report does not answer this part because the sources that would answer it could not be obtained — REQUIRES a reason naming them and what was tried; report.md states the part is not answered here for that cause');

CREATE TABLE "enum_tombstone_kind" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_tombstone_kind" ("value", "means") VALUES ('estoppel', 'the author applied the raiser''s stated text verbatim, so the prescribing lens may not re-raise the text it prescribed');
INSERT INTO "enum_tombstone_kind" ("value", "means") VALUES ('ruling', 'a bench ruling but a remand is final for the ruled gap''s subject');

CREATE TABLE "enum_docketing_cause" (
  "value" TEXT PRIMARY KEY,
  "means" TEXT NOT NULL
) STRICT;
INSERT INTO "enum_docketing_cause" ("value", "means") VALUES ('grade_movement', 'the open gaps'' grade movement passed its threshold');
INSERT INTO "enum_docketing_cause" ("value", "means") VALUES ('impasse', 'the gap''s exchanges reached k stalled or k-max in all');
INSERT INTO "enum_docketing_cause" ("value", "means") VALUES ('proposal', 'the author''s proposal its raiser did not accept in its window');

CREATE TABLE "register" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "tool_version" TEXT,
  "hook_version" TEXT,
  "agent_id" TEXT,
  "run_via" TEXT,
  "agent_type" TEXT,
  "occasion" TEXT,
  FOREIGN KEY ("occasion") REFERENCES "enum_occasion"("value")
) STRICT;

CREATE TABLE "gate" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id")
) STRICT;

CREATE TABLE "outcome" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "verdict" TEXT NOT NULL,
  "prose" TEXT NOT NULL,
  "verdict_why" TEXT,
  "verdict_basis" TEXT,
  FOREIGN KEY ("verdict") REFERENCES "enum_run_outcome"("value")
) STRICT;

CREATE TABLE "position" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "text" TEXT,
  "position_id" TEXT NOT NULL UNIQUE,
  "class" TEXT,
  FOREIGN KEY ("class") REFERENCES "enum_gap_class"("value")
) STRICT;

CREATE TABLE "halt" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "opinion" TEXT NOT NULL
) STRICT;

CREATE TABLE "certify" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "statement" TEXT NOT NULL
) STRICT;

CREATE TABLE "declare" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "holding" TEXT
) STRICT;

CREATE TABLE "declare_gap_ids" (
  "event_id" INTEGER NOT NULL REFERENCES "declare"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "motion" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "motion_id" TEXT NOT NULL UNIQUE,
  "basis" TEXT,
  "relief" TEXT,
  "filing_case" TEXT,
  "act_case" TEXT,
  CHECK (("act_case" IS NULL) = ("filing_case" <> 'docket'))
) STRICT;

CREATE TABLE "motion_petition" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "motion"("event_id"),
  "class" TEXT,
  FOREIGN KEY ("class") REFERENCES "enum_petition_class"("value")
) STRICT;

CREATE TABLE "motion_docket" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "motion"("event_id"),
  "gap_id" TEXT NOT NULL,
  FOREIGN KEY ("gap_id") REFERENCES "mint"("gap_id")
) STRICT;

CREATE TABLE "motion_position" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "motion"("event_id"),
  "position_id" TEXT
) STRICT;

CREATE TABLE "motion_regrade" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "motion"("event_id"),
  "gap_id" TEXT,
  "severity" TEXT,
  "likelihood" TEXT,
  "impact" TEXT,
  "complexity_cost" TEXT,
  "basis" TEXT NOT NULL,
  "result_severity" TEXT,
  "result_likelihood" TEXT,
  "result_impact" TEXT,
  "result_complexity_cost" TEXT,
  "accepts" TEXT,
  "answers" TEXT,
  "accepted" INTEGER,
  CHECK ("accepted" IS NULL OR "accepted" IN (0, 1)),
  FOREIGN KEY ("gap_id") REFERENCES "mint"("gap_id"),
  FOREIGN KEY ("severity") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("likelihood") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("impact") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("complexity_cost") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("result_severity") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("result_likelihood") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("result_impact") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("result_complexity_cost") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("accepts") REFERENCES "motion"("motion_id"),
  FOREIGN KEY ("answers") REFERENCES "mint"("gap_id")
) STRICT;

CREATE TABLE "motion_close" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "motion"("event_id"),
  "gap_id" TEXT NOT NULL,
  "closure_class" TEXT,
  "anchor_seat" TEXT,
  "anchor_tool" TEXT,
  "anchor_target" TEXT,
  "carried_from" TEXT,
  "prose" TEXT,
  "accepts" TEXT,
  CHECK ("closure_class" IS NULL OR "closure_class" IN ('defect_accepted', 'defect_owed_elsewhere', 'moot', 'not_a_defect', 'repaired')),
  CHECK ("carried_from" IS NOT NULL OR "prose" IS NOT NULL),
  FOREIGN KEY ("gap_id") REFERENCES "mint"("gap_id"),
  FOREIGN KEY ("closure_class") REFERENCES "enum_disposition"("value"),
  FOREIGN KEY ("accepts") REFERENCES "motion"("motion_id")
) STRICT;

CREATE TABLE "motion_close_anchors" (
  "event_id" INTEGER NOT NULL REFERENCES "motion_close"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "motion_rule" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "motion_id" TEXT,
  "opinion" TEXT NOT NULL,
  "binds" TEXT,
  "relief" TEXT,
  "petition" TEXT,
  "ruling_case" TEXT,
  CHECK (("petition" IS NOT NULL) + ("ruling_case" IS NOT NULL) <= 1),
  FOREIGN KEY ("binds") REFERENCES "enum_ruling_binds"("value"),
  FOREIGN KEY ("petition") REFERENCES "enum_petition_ruling"("value")
) STRICT;

CREATE TABLE "motion_rule_docket" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "motion_rule"("event_id"),
  "disposition" TEXT,
  "principle" TEXT,
  "tension" TEXT,
  "review_flag" TEXT,
  "settled" TEXT,
  "reopens_on" TEXT,
  "final" INTEGER,
  "direction" TEXT,
  "docketing_id" TEXT UNIQUE,
  "sided_with" TEXT,
  "moved_grades" TEXT,
  CHECK ("final" IS NULL OR "final" IN (0, 1)),
  CHECK (coalesce("disposition", 'remanded') = 'remanded' OR "reopens_on" IS NOT NULL OR "final" IS NOT NULL),
  CHECK ("reopens_on" IS NULL OR "final" IS NULL),
  CHECK (coalesce("disposition", '') <> 'remanded' OR (coalesce(trim("direction", ' ' || char(9, 10, 13)), '') <> '' AND "reopens_on" IS NULL AND "final" IS NULL)),
  CHECK (coalesce("disposition", '') = 'remanded' OR "direction" IS NULL),
  CHECK ((("sided_with" IS NOT NULL) + ("moved_grades" IS NOT NULL) + (coalesce("disposition", '') = 'remanded')) = 1),
  CHECK (coalesce("disposition", 'remanded') <> 'remanded' OR ("reopens_on" IS NULL AND "final" IS NULL)),
  FOREIGN KEY ("disposition") REFERENCES "enum_disposition"("value"),
  FOREIGN KEY ("docketing_id") REFERENCES "docketing"("docketing_id"),
  FOREIGN KEY ("sided_with") REFERENCES "enum_sided_with"("value"),
  FOREIGN KEY ("moved_grades") REFERENCES "enum_moved_grades"("value")
) STRICT;

CREATE TABLE "motion_rule_position" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "motion_rule"("event_id"),
  "ruling" TEXT NOT NULL,
  "lens" TEXT,
  "direction" TEXT,
  CHECK ("ruling" = 'upheld' OR ("lens" IS NULL AND "direction" IS NULL)),
  CHECK ("ruling" <> 'upheld' OR coalesce(trim("direction", ' ' || char(9, 10, 13)), '') <> ''),
  FOREIGN KEY ("ruling") REFERENCES "enum_position_ruling"("value")
) STRICT;

CREATE TABLE "motion_rule_position_gap_ids" (
  "event_id" INTEGER NOT NULL REFERENCES "motion_rule_position"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord"),
  FOREIGN KEY ("value") REFERENCES "mint"("gap_id")
) STRICT;

CREATE TABLE "mint" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "gap_id" TEXT NOT NULL UNIQUE,
  "mint_key" TEXT,
  "class" TEXT NOT NULL,
  "location" TEXT,
  "about_kind" TEXT,
  "about_ref" TEXT,
  "problem" TEXT NOT NULL,
  "required_fix" TEXT,
  "fix_new" TEXT,
  "fix_basis" TEXT,
  "acceptance_check" TEXT NOT NULL,
  "check_kind" TEXT NOT NULL,
  "severity" TEXT NOT NULL,
  "likelihood" TEXT NOT NULL,
  "impact" TEXT NOT NULL,
  "complexity_cost" TEXT,
  "mint_reason" TEXT,
  "class_material" TEXT NOT NULL,
  CHECK ("class" <> 'unclassified' OR coalesce(trim("mint_reason", ' ' || char(9, 10, 13)), '') <> ''),
  FOREIGN KEY ("class") REFERENCES "enum_gap_class"("value"),
  FOREIGN KEY ("about_kind") REFERENCES "enum_about_kind"("value"),
  FOREIGN KEY ("check_kind") REFERENCES "enum_check_kind"("value"),
  FOREIGN KEY ("severity") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("likelihood") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("impact") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("complexity_cost") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("class_material") REFERENCES "enum_class_material"("value")
) STRICT;

CREATE TABLE "close" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "gap_id" TEXT NOT NULL,
  "closure_class" TEXT,
  "anchor_seat" TEXT,
  "anchor_tool" TEXT,
  "anchor_target" TEXT,
  "carried_from" TEXT,
  "prose" TEXT,
  "accepts" TEXT,
  CHECK ("closure_class" IS NULL OR "closure_class" IN ('defect_accepted', 'defect_owed_elsewhere', 'moot', 'not_a_defect', 'repaired')),
  CHECK ("carried_from" IS NOT NULL OR "prose" IS NOT NULL),
  FOREIGN KEY ("gap_id") REFERENCES "mint"("gap_id"),
  FOREIGN KEY ("closure_class") REFERENCES "enum_disposition"("value"),
  FOREIGN KEY ("accepts") REFERENCES "motion"("motion_id")
) STRICT;

CREATE TABLE "close_anchors" (
  "event_id" INTEGER NOT NULL REFERENCES "close"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "closing" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "gap_id" TEXT,
  "text" TEXT NOT NULL,
  "location" TEXT,
  "fix_new" TEXT,
  "retire" INTEGER,
  "closure_class" TEXT,
  "no_text" INTEGER,
  "problem" TEXT,
  "required_fix" TEXT,
  "acceptance_check" TEXT,
  "severity" TEXT,
  "likelihood" TEXT,
  "impact" TEXT,
  "complexity_cost" TEXT,
  CHECK ("retire" IS NULL OR "retire" IN (0, 1)),
  CHECK ("closure_class" IS NULL OR "closure_class" IN ('defect_accepted', 'defect_owed_elsewhere', 'moot', 'not_a_defect', 'repaired')),
  CHECK ("no_text" IS NULL OR "no_text" IN (0, 1)),
  FOREIGN KEY ("gap_id") REFERENCES "mint"("gap_id"),
  FOREIGN KEY ("closure_class") REFERENCES "enum_disposition"("value"),
  FOREIGN KEY ("severity") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("likelihood") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("impact") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("complexity_cost") REFERENCES "enum_grade"("value")
) STRICT;

CREATE TABLE "regrade" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "gap_id" TEXT,
  "severity" TEXT,
  "likelihood" TEXT,
  "impact" TEXT,
  "complexity_cost" TEXT,
  "basis" TEXT NOT NULL,
  "result_severity" TEXT,
  "result_likelihood" TEXT,
  "result_impact" TEXT,
  "result_complexity_cost" TEXT,
  "accepts" TEXT,
  "answers" TEXT,
  "accepted" INTEGER,
  CHECK ("accepted" IS NULL OR "accepted" IN (0, 1)),
  FOREIGN KEY ("gap_id") REFERENCES "mint"("gap_id"),
  FOREIGN KEY ("severity") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("likelihood") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("impact") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("complexity_cost") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("result_severity") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("result_likelihood") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("result_impact") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("result_complexity_cost") REFERENCES "enum_grade"("value"),
  FOREIGN KEY ("accepts") REFERENCES "motion"("motion_id"),
  FOREIGN KEY ("answers") REFERENCES "mint"("gap_id")
) STRICT;

CREATE TABLE "spot_check" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "reason" TEXT
) STRICT;

CREATE TABLE "spot_check_ids" (
  "event_id" INTEGER NOT NULL REFERENCES "spot_check"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "spot_check_areas" (
  "event_id" INTEGER NOT NULL REFERENCES "spot_check"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "spot_check_pins" (
  "event_id" INTEGER NOT NULL REFERENCES "spot_check"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    INTEGER NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "spot_check_changes" (
  "event_id" INTEGER NOT NULL REFERENCES "spot_check"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    INTEGER NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "spot_check_bearings" (
  "event_id" INTEGER NOT NULL REFERENCES "spot_check"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "anchor" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "id" TEXT UNIQUE,
  "location" TEXT,
  "sentence_of" TEXT
) STRICT;

CREATE TABLE "cite" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "label" TEXT UNIQUE,
  "url" TEXT,
  "sha256" TEXT,
  "title" TEXT,
  "location" TEXT,
  "cite_key" TEXT,
  "text" TEXT,
  "source_text_origin" TEXT,
  "source_span" TEXT,
  "ocr_engine" TEXT,
  "ocr_text_sha" TEXT,
  "span_start" INTEGER,
  "span_end" INTEGER,
  "span_text_sha" TEXT,
  "source_before" TEXT,
  "source_matched" TEXT,
  "source_after" TEXT,
  "work_status" TEXT,
  "source_completeness" TEXT,
  "copy_substitution" TEXT,
  "copy_url" TEXT,
  "fetched_at" TEXT,
  "copy_captured_at" TEXT,
  "answers" TEXT,
  FOREIGN KEY ("source_text_origin") REFERENCES "enum_source_text_origin"("value"),
  FOREIGN KEY ("work_status") REFERENCES "enum_work_status"("value"),
  FOREIGN KEY ("source_completeness") REFERENCES "enum_source_completeness"("value"),
  FOREIGN KEY ("copy_substitution") REFERENCES "enum_copy_substitution"("value")
) STRICT;

CREATE TABLE "cite_pages" (
  "event_id" INTEGER NOT NULL REFERENCES "cite"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    INTEGER NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "verify" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "claim" TEXT NOT NULL,
  "url" TEXT,
  "title" TEXT,
  "anchor" TEXT,
  "outcome" TEXT NOT NULL,
  "confidence" TEXT NOT NULL,
  "text" TEXT NOT NULL,
  "page" INTEGER,
  "page_render_sha" TEXT,
  "reading_render_sha" TEXT,
  "source_completeness" TEXT,
  "bridge" TEXT,
  "copy_substitution" TEXT,
  "copy_url" TEXT,
  FOREIGN KEY ("outcome") REFERENCES "enum_source_outcome"("value"),
  FOREIGN KEY ("confidence") REFERENCES "enum_confidence"("value"),
  FOREIGN KEY ("source_completeness") REFERENCES "enum_source_completeness"("value"),
  FOREIGN KEY ("bridge") REFERENCES "enum_bridge_kind"("value"),
  FOREIGN KEY ("copy_substitution") REFERENCES "enum_copy_substitution"("value")
) STRICT;

CREATE TABLE "computation" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "computation_id" TEXT UNIQUE,
  "key" TEXT,
  "bundle_sha" TEXT,
  "answers" TEXT,
  "cites" TEXT,
  "drift" TEXT,
  "text" TEXT,
  "exit" INTEGER,
  "location" TEXT,
  "toolchain_path" TEXT,
  "toolchain_sha256" TEXT,
  "basis" TEXT NOT NULL,
  "invariant" TEXT,
  CHECK (("basis" = 'variant' AND coalesce(trim("drift", ' ' || char(9, 10, 13)), '') <> '' AND coalesce(trim("invariant", ' ' || char(9, 10, 13)), '') <> '') OR ("basis" = 'reproducible' AND "drift" IS NULL AND "invariant" IS NULL)),
  FOREIGN KEY ("basis") REFERENCES "enum_basis"("value")
) STRICT;

CREATE TABLE "computation_argv" (
  "event_id" INTEGER NOT NULL REFERENCES "computation"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "reproduce" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "bundle_sha" TEXT,
  "soundness" TEXT,
  "note" TEXT,
  "computation_id" TEXT NOT NULL,
  "rerun" TEXT,
  "ran" INTEGER NOT NULL,
  "rerun_exit" INTEGER,
  "drift" TEXT,
  "rerun_sha" TEXT,
  "claim" TEXT,
  CHECK ("ran" IS NULL OR "ran" IN (0, 1)),
  CHECK (("rerun" = 'differs') = (coalesce(trim("drift", ' ' || char(9, 10, 13)), '') <> '')),
  CHECK ("rerun_exit" IS NULL OR ("ran" = 1 AND "rerun_sha" IS NOT NULL)),
  FOREIGN KEY ("soundness") REFERENCES "enum_soundness"("value"),
  FOREIGN KEY ("rerun") REFERENCES "enum_rerun"("value")
) STRICT;

CREATE TABLE "inquiry" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "inquiry_id" TEXT,
  "question" TEXT,
  "hypothesis" TEXT,
  "method" TEXT,
  "status" TEXT NOT NULL,
  "supersedes_status" TEXT,
  "reason" TEXT,
  "answers" TEXT,
  FOREIGN KEY ("status") REFERENCES "enum_inquiry_status"("value")
) STRICT;

CREATE TABLE "blue_edit" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "edit_key" TEXT,
  "answers" TEXT,
  "old" TEXT,
  "new" TEXT,
  "text" TEXT,
  "applied_verbatim" INTEGER,
  "accepted" INTEGER,
  "exact_span" INTEGER,
  "old_paragraphs" TEXT,
  "new_paragraphs" TEXT,
  CHECK ("applied_verbatim" IS NULL OR "applied_verbatim" IN (0, 1)),
  CHECK ("accepted" IS NULL OR "accepted" IN (0, 1)),
  CHECK ("exact_span" IS NULL OR "exact_span" IN (0, 1))
) STRICT;

CREATE TABLE "blue_edit_reopened" (
  "event_id" INTEGER NOT NULL REFERENCES "blue_edit"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "blue_edit_removed_anchors" (
  "event_id" INTEGER NOT NULL REFERENCES "blue_edit"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "retire" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "claim" TEXT,
  "reason" TEXT NOT NULL,
  "answers" TEXT,
  "accepted" INTEGER,
  CHECK ("accepted" IS NULL OR "accepted" IN (0, 1))
) STRICT;

CREATE TABLE "retire_anchors" (
  "event_id" INTEGER NOT NULL REFERENCES "retire"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "log" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "text" TEXT,
  "type" TEXT NOT NULL,
  "source" TEXT,
  FOREIGN KEY ("type") REFERENCES "enum_log_type"("value"),
  FOREIGN KEY ("source") REFERENCES "enum_log_source"("value")
) STRICT;

CREATE TABLE "report_part" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "text" TEXT
) STRICT;

CREATE TABLE "sitting_open" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "agent_id" TEXT,
  "agent_type" TEXT,
  "seat_id" TEXT
) STRICT;

CREATE TABLE "sitting_close" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "agent_id" TEXT,
  "agent_transcript_path" TEXT
) STRICT;

CREATE TABLE "cast" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id")
) STRICT;

CREATE TABLE "cast_seat_ids" (
  "event_id" INTEGER NOT NULL REFERENCES "cast"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "cast_lane_seat_ids" (
  "event_id" INTEGER NOT NULL REFERENCES "cast"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "dispatch" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "pin" INTEGER NOT NULL,
  "seat_id" TEXT NOT NULL
) STRICT;

CREATE TABLE "dispatch_gap_ids" (
  "event_id" INTEGER NOT NULL REFERENCES "dispatch"("event_id"),
  "ord"      INTEGER NOT NULL,
  "value"    TEXT    NOT NULL,
  PRIMARY KEY ("event_id", "ord")
) STRICT;

CREATE TABLE "plan" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "printed" TEXT NOT NULL
) STRICT;

CREATE TABLE "stale" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "gap_id" TEXT,
  "through" INTEGER,
  FOREIGN KEY ("gap_id") REFERENCES "mint"("gap_id"),
  FOREIGN KEY ("through") REFERENCES "events"("id")
) STRICT;

CREATE TABLE "report_read" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "head" INTEGER NOT NULL,
  FOREIGN KEY ("head") REFERENCES "events"("id")
) STRICT;

CREATE TABLE "envelope_admitted" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "agent_id" TEXT NOT NULL
) STRICT;

CREATE TABLE "inquiry_check" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "inquiry_id" TEXT NOT NULL,
  "reason" TEXT NOT NULL
) STRICT;

CREATE TABLE "question_part" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "part_id" TEXT,
  "text" TEXT,
  "coverage" TEXT,
  "supersedes_coverage" TEXT,
  "reason" TEXT,
  "answers" TEXT,
  FOREIGN KEY ("coverage") REFERENCES "enum_part_coverage"("value")
) STRICT;

CREATE TABLE "question_part_check" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "part_id" TEXT NOT NULL,
  "reason" TEXT NOT NULL
) STRICT;

CREATE TABLE "tombstone" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "gap_id" TEXT NOT NULL,
  "kind" TEXT NOT NULL,
  "docketing_id" TEXT,
  "ends" INTEGER,
  CHECK ("ends" IS NULL OR "ends" IN (0, 1)),
  CHECK (("kind" = 'ruling' AND "ends" IS NULL) = ("docketing_id" IS NOT NULL)),
  CHECK ("ends" IS NULL OR "ends" = 1),
  FOREIGN KEY ("gap_id") REFERENCES "mint"("gap_id"),
  FOREIGN KEY ("kind") REFERENCES "enum_tombstone_kind"("value"),
  FOREIGN KEY ("docketing_id") REFERENCES "docketing"("docketing_id")
) STRICT;

CREATE TABLE "docketing" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "docketing_id" TEXT NOT NULL UNIQUE,
  "gap_id" TEXT NOT NULL,
  "cause" TEXT NOT NULL,
  "motion_id" TEXT,
  "basis" TEXT,
  CHECK (("cause" = 'proposal') = ("motion_id" IS NOT NULL)),
  FOREIGN KEY ("gap_id") REFERENCES "mint"("gap_id"),
  FOREIGN KEY ("cause") REFERENCES "enum_docketing_cause"("value"),
  FOREIGN KEY ("motion_id") REFERENCES "motion"("motion_id")
) STRICT;

CREATE TABLE "amend" (
  "event_id" INTEGER PRIMARY KEY REFERENCES "events"("id"),
  "gap_id" TEXT NOT NULL,
  "problem" TEXT,
  "required_fix" TEXT,
  "acceptance_check" TEXT,
  "fix_new" TEXT,
  "fix_basis" TEXT,
  "basis" TEXT NOT NULL,
  "answers" TEXT,
  "accepted" INTEGER,
  "result_problem" TEXT,
  "result_required_fix" TEXT,
  "result_acceptance_check" TEXT,
  "result_fix_new" TEXT,
  "result_fix_basis" TEXT,
  CHECK ("accepted" IS NULL OR "accepted" IN (0, 1)),
  CHECK ("problem" IS NOT NULL OR "required_fix" IS NOT NULL OR "acceptance_check" IS NOT NULL OR "fix_new" IS NOT NULL),
  FOREIGN KEY ("gap_id") REFERENCES "mint"("gap_id"),
  FOREIGN KEY ("answers") REFERENCES "mint"("gap_id")
) STRICT;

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
CREATE INDEX "verify_anchor" ON "verify" ("anchor", "event_id");
CREATE INDEX "reproduce_computation_id" ON "reproduce" ("computation_id", "event_id");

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
    AND NOT (EXISTS (SELECT 1 FROM "close" c
                    WHERE c."gap_id" = dk."gap_id" AND c."event_id" > dk."event_id" AND c."carried_from" IS NULL)
    OR EXISTS (SELECT 1 FROM "regrade" ra WHERE ra."accepts" = dk."motion_id" AND ra."event_id" > dk."event_id")
    OR (dk."cause" <> 'grade_movement' AND max(COALESCE((SELECT max(xa."event_id") FROM "amend" xa WHERE xa."gap_id" = dk."gap_id"), 0),
      COALESCE((SELECT max(br."event_id") FROM "mint" bm
           JOIN "docketing" bd ON bd."gap_id" = bm."gap_id"
           JOIN "motion_rule_docket" br ON br."docketing_id" = bd."docketing_id"
           WHERE bm."about_kind" = 'gap' AND bm."about_ref" = dk."gap_id"
             AND br."sided_with" = 'raiser' AND br."disposition" = 'repaired'), 0),
      COALESCE((SELECT max(xr."event_id") FROM "regrade" xr JOIN "events" xe ON xe."id" = xr."event_id"
           JOIN "mint" ha ON ha."gap_id" = xr."answers"
           JOIN "mint" mg ON mg."gap_id" = xr."gap_id" JOIN "events" me ON me."id" = mg."event_id"
           WHERE xr."gap_id" = dk."gap_id" AND xr."accepted" AND ha."about_kind" = 'gap' AND ha."about_ref" = xr."gap_id"
             AND xe."seat_id" = me."seat_id"), 0)) > dk."event_id")
    OR EXISTS (SELECT 1 FROM "blue_edit" x JOIN "events" xe ON xe."id" = x."event_id"
               WHERE x."answers" = dk."gap_id" AND x."event_id" > dk."event_id" AND x."accepted" AND xe."seat_id" = (SELECT CASE WHEN am."about_kind" = 'gap'
         THEN (SELECT ae."seat_id" FROM "mint" ag JOIN "events" ae ON ae."id" = ag."event_id" WHERE ag."gap_id" = am."about_ref")
         ELSE 'blue-respond' END
       FROM "mint" am WHERE am."gap_id" = dk."gap_id"))
    OR EXISTS (SELECT 1 FROM "retire" x JOIN "events" xe ON xe."id" = x."event_id"
               WHERE x."answers" = dk."gap_id" AND x."event_id" > dk."event_id" AND x."accepted" AND xe."seat_id" = (SELECT CASE WHEN am."about_kind" = 'gap'
         THEN (SELECT ae."seat_id" FROM "mint" ag JOIN "events" ae ON ae."id" = ag."event_id" WHERE ag."gap_id" = am."about_ref")
         ELSE 'blue-respond' END
       FROM "mint" am WHERE am."gap_id" = dk."gap_id"))
    OR EXISTS (SELECT 1 FROM "regrade" x JOIN "events" xe ON xe."id" = x."event_id"
               WHERE x."answers" = dk."gap_id" AND x."event_id" > dk."event_id" AND x."accepted" AND xe."seat_id" = (SELECT CASE WHEN am."about_kind" = 'gap'
         THEN (SELECT ae."seat_id" FROM "mint" ag JOIN "events" ae ON ae."id" = ag."event_id" WHERE ag."gap_id" = am."about_ref")
         ELSE 'blue-respond' END
       FROM "mint" am WHERE am."gap_id" = dk."gap_id"))
    OR EXISTS (SELECT 1 FROM "amend" x JOIN "events" xe ON xe."id" = x."event_id"
               WHERE x."answers" = dk."gap_id" AND x."event_id" > dk."event_id" AND x."accepted" AND xe."seat_id" = (SELECT CASE WHEN am."about_kind" = 'gap'
         THEN (SELECT ae."seat_id" FROM "mint" ag JOIN "events" ae ON ae."id" = ag."event_id" WHERE ag."gap_id" = am."about_ref")
         ELSE 'blue-respond' END
       FROM "mint" am WHERE am."gap_id" = dk."gap_id"))))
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
CREATE TRIGGER "gap_dirty_mint" AFTER INSERT ON "mint" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."gap_id") WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_close" AFTER INSERT ON "close" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."gap_id" UNION SELECT md."gap_id" FROM "motion" mo JOIN "motion_docket" md ON md."event_id" = mo."event_id"
      WHERE mo."motion_id" = NEW."accepts") WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_regrade" AFTER INSERT ON "regrade" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."gap_id" UNION SELECT md."gap_id" FROM "motion" mo JOIN "motion_docket" md ON md."event_id" = mo."event_id"
      WHERE mo."motion_id" = NEW."accepts" UNION SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL) WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_amend" AFTER INSERT ON "amend" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."gap_id" UNION SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL) WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_blue_edit" AFTER INSERT ON "blue_edit" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL) WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_retire" AFTER INSERT ON "retire" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL) WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_motion_docket" AFTER INSERT ON "motion_docket" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."gap_id") WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_docketing" AFTER INSERT ON "docketing" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."gap_id") WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_motion_rule_docket" AFTER INSERT ON "motion_rule_docket" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT dk."gap_id" FROM "docketing" dk WHERE dk."docketing_id" = NEW."docketing_id"
      UNION SELECT m."about_ref" FROM "docketing" dk JOIN "mint" m ON m."gap_id" = dk."gap_id"
      WHERE dk."docketing_id" = NEW."docketing_id" AND m."about_kind" = 'gap') WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_motion_rule_position_gap_ids" AFTER INSERT ON "motion_rule_position_gap_ids" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."value") WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_retire_anchors" AFTER INSERT ON "retire_anchors" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT "answers" FROM "evidence_anchor" WHERE "anchor_id" = NEW."value" AND "answers" IS NOT NULL
      UNION SELECT "gap_id" FROM "demand_reach" WHERE "anchor" = NEW."value") WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_blue_edit_removed_anchors" AFTER INSERT ON "blue_edit_removed_anchors" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT "answers" FROM "evidence_anchor" WHERE "anchor_id" = NEW."value" AND "answers" IS NOT NULL
      UNION SELECT "gap_id" FROM "demand_reach" WHERE "anchor" = NEW."value"
      UNION SELECT "gap_id" FROM "mint" WHERE "gap_id" = NEW."value") WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_cite" AFTER INSERT ON "cite" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL
      UNION SELECT "gap_id" FROM "demand_reach" WHERE "anchor" = NEW."label") WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_verify" AFTER INSERT ON "verify" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT "gap_id" FROM "demand_reach" WHERE "anchor" = NEW."anchor") WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_computation" AFTER INSERT ON "computation" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT NEW."answers" WHERE NEW."answers" IS NOT NULL
      UNION SELECT "gap_id" FROM "demand_reach" WHERE "anchor" = NEW."computation_id") WHERE "x" IS NOT NULL;
END;
CREATE TRIGGER "gap_dirty_reproduce" AFTER INSERT ON "reproduce" BEGIN
  INSERT OR IGNORE INTO "gap_dirty" ("gap_id")
  SELECT "x" FROM (SELECT NULL AS "x" WHERE 0 UNION SELECT "gap_id" FROM "demand_reach" WHERE "anchor" = NEW."computation_id") WHERE "x" IS NOT NULL;
END;

-- ONE ROW PER OPENING, one with no agent included: the sitting and its ends as the record now holds
-- them. sitting_id is the opening event's id; seat_id, sitting, epoch and agent_id are the opening's
-- (sitting_opened), agent_id NULL where it names no agent. next_opening is the seat's next opening,
-- NULL for its latest sitting (sitting_next): a sitting that has one is over, closed or not. closed is
-- a sitting_close of the agent after the opening with no opening of that agent between them, and
-- sat_through is a close of the agent after the opening and before the seat's next opening, 1 for a
-- sitting whose opening names no agent (sitting_closed). admitted is closed's rule for an
-- envelope_admitted (sitting_admitted).
CREATE TABLE "sitting_state" (
  "sitting_id"   INTEGER PRIMARY KEY,
  "seat_id"      TEXT    NOT NULL,
  "sitting"      INTEGER NOT NULL,
  "epoch"        INTEGER NOT NULL,
  "agent_id"     TEXT,
  "next_opening" INTEGER,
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
-- One delivery per seat and sitting: a second report read in a sitting is refused, whoever writes it.
-- A seat that has opened no sitting holds its deliveries in none, each counted as sat through.
CREATE UNIQUE INDEX "seat_delivery_sitting" ON "seat_delivery" ("seat_id", "sitting_id") WHERE "sitting_id" IS NOT NULL;

CREATE TRIGGER "seat_delivery_is_append_only_update" BEFORE UPDATE ON "seat_delivery" BEGIN
  SELECT RAISE(ABORT, 'a delivery is fixed at its report read: it cannot be edited after it is written');
END;
CREATE TRIGGER "seat_delivery_is_append_only_delete" BEFORE DELETE ON "seat_delivery" BEGIN
  SELECT RAISE(ABORT, 'a delivery is fixed at its report read: it cannot be removed after it is written');
END;

-- A REPORT READ IS ITS SEAT'S DELIVERY: the row seat_delivery_refresh gives for it, stored. whole is
-- stored as the rows stand at the insert, and no later append moves it: a sitting holds one report
-- read (seat_delivery_sitting, which record.requireReportRead names first), an earlier sitting's
-- sat_through is fixed once its seat opens a later one, and a row in no sitting counts as sat through.
CREATE TRIGGER "seat_delivery_report_read" AFTER INSERT ON "report_read" BEGIN
  INSERT INTO "seat_delivery" ("event_id", "seat_id", "sitting_id", "head", "whole")
  SELECT v."event_id", v."seat_id", v."sitting_id", v."head", v."whole"
  FROM "seat_delivery_refresh" v WHERE v."event_id" = NEW."event_id";
END;
CREATE TRIGGER "sitting_state_register" AFTER INSERT ON "register" BEGIN
  INSERT INTO "sitting_state" ("sitting_id", "seat_id", "sitting", "epoch", "agent_id", "next_opening", "closed", "admitted", "sat_through")
  SELECT o."sitting_id", o."seat_id", o."sitting", o."epoch", o."agent_id", NULL, 0, 0, CASE WHEN o."agent_id" IS NULL THEN 1 ELSE 0 END
  FROM "sitting_opened" o WHERE o."sitting_id" = NEW."event_id";
  UPDATE "sitting_state" SET ("next_opening") = (SELECT v."next_opening" FROM "sitting_next" v WHERE v."sitting_id" = "sitting_state"."sitting_id")
    WHERE "sitting_id" = (SELECT max(p."sitting_id") FROM "sitting_state" p
      WHERE p."seat_id" = (SELECT o."seat_id" FROM "sitting_state" o WHERE o."sitting_id" = NEW."event_id")
        AND p."sitting_id" < NEW."event_id");
END;
CREATE TRIGGER "sitting_state_sitting_open" AFTER INSERT ON "sitting_open" BEGIN
  INSERT INTO "sitting_state" ("sitting_id", "seat_id", "sitting", "epoch", "agent_id", "next_opening", "closed", "admitted", "sat_through")
  SELECT o."sitting_id", o."seat_id", o."sitting", o."epoch", o."agent_id", NULL, 0, 0, CASE WHEN o."agent_id" IS NULL THEN 1 ELSE 0 END
  FROM "sitting_opened" o WHERE o."sitting_id" = NEW."event_id";
  UPDATE "sitting_state" SET ("next_opening") = (SELECT v."next_opening" FROM "sitting_next" v WHERE v."sitting_id" = "sitting_state"."sitting_id")
    WHERE "sitting_id" = (SELECT max(p."sitting_id") FROM "sitting_state" p
      WHERE p."seat_id" = (SELECT o."seat_id" FROM "sitting_state" o WHERE o."sitting_id" = NEW."event_id")
        AND p."sitting_id" < NEW."event_id");
END;
CREATE TRIGGER "sitting_state_sitting_close" AFTER INSERT ON "sitting_close" BEGIN
  UPDATE "sitting_state" SET ("closed", "sat_through") = (SELECT v."closed", v."sat_through" FROM "sitting_closed" v WHERE v."sitting_id" = "sitting_state"."sitting_id")
    WHERE "agent_id" = NEW."agent_id";
END;
CREATE TRIGGER "sitting_state_envelope_admitted" AFTER INSERT ON "envelope_admitted" BEGIN
  UPDATE "sitting_state" SET ("admitted") = (SELECT v."admitted" FROM "sitting_admitted" v WHERE v."sitting_id" = "sitting_state"."sitting_id")
    WHERE "agent_id" = NEW."agent_id";
END;

-- A SITTING IS A ROW THAT NAMES ITSELF, and this view is the one place that says so.
--
-- events.sitting_id is the opening event of the sitting a row belongs to, stamped at the write
-- (schema.go). An OPENING is therefore exactly a row whose sitting_id is its own id — there is no
-- predicate here to keep level with the Go one, because the predicate ran once, at the insert.
--
-- The OWNER is the other half, and it is the reason this is a view rather than a WHERE clause
-- repeated five times: a register's sitting belongs to the seat on its envelope, and a harness
-- bracket's belongs to the seat its BODY names — the configuration resolved once by the writer
-- (#1149). Every reader that asks "which sittings has this seat had" joins here and gets both.
--
-- The one question it cannot answer by index is a seat's LATEST sitting: its seat is a COALESCE
-- across the join, so a max over it by seat walks the events from the end. recordsql.LatestSitting
-- asks that question, as this rule split at the COALESCE into two indexed lookups, and is held to
-- this view on every archived run.
CREATE VIEW "sittings" AS
SELECT e."id"                                                AS "id",
       COALESCE(NULLIF(o."seat_id", ''), e."seat_id")         AS "seat_id",
       e."ts"                                                AS "ts",
       e."type"                                              AS "opened_by"
FROM "events" e
LEFT JOIN "sitting_open" o ON o."event_id" = e."id"
WHERE e."sitting_id" = e."id";

-- THE AGENT -> SEAT BINDING, the one statement of the rule; every reader of "which seat is this
-- agent" asks it here (record.SeatOfAgent, and seat_of_agent below for the windows):
--
--   AN AGENT'S SEAT IS NAMED BY ITS LATEST REGISTER. A re-dispatch writes a fresh register event,
--   and a resumed seat legitimately arrives under a new agent id claiming a seat that is already
--   bound; treating that as a conflict would refuse every resume.
--
--   AN AGENT NO REGISTER NAMES IS BOUND BY ITS LATEST HOOK BRACKET, IF THAT BRACKET NAMES A SEAT.
--   A seat woken with nothing to do need not register — the SubagentStart hook brackets its sitting
--   and the writer resolves the configuration to a seat — so a register-only binding reports those
--   agents as anonymous, and every total joined to it drops their rows or reports a null seat. The
--   bracket that counts is the agent's LATEST, seat-naming or not: a later bracket naming no seat
--   says this agent's configuration seats several, and naming an earlier seat would be a guess the
--   record no longer makes. That agent is unbound.
--
-- The register WINS where both exist: it is the seat's own word. agent_type comes along from
-- whichever act binds: it is what the HARNESS called the seat, beside what the seat called itself,
-- and the two disagreeing is a thing worth being able to see rather than a thing to collapse here.
-- occasion is what the register says its sitting was convened to do — the bench's, whose four
-- sittings share one id; NULL on a bracket, which states none.
--
-- NO WINDOWS HERE, deliberately: the hook and every seat call ask this binding alone, and
-- seat_of_agent adds the windows for the readers that want them.
CREATE VIEW "agent_binding" AS
SELECT
  r."agent_id"   AS "agent_id",
  e."seat_id"    AS "seat_id",
  r."agent_type" AS "agent_type",
  r."occasion"   AS "occasion",
  r."event_id"   AS "event_id"
FROM "register" r
JOIN "events" e ON e."id" = r."event_id"
WHERE r."agent_id" IS NOT NULL AND r."agent_id" != ''
  AND r."event_id" = (SELECT MAX(r2."event_id") FROM "register" r2 WHERE r2."agent_id" = r."agent_id")
UNION ALL
SELECT
  o."agent_id"   AS "agent_id",
  o."seat_id"    AS "seat_id",
  o."agent_type" AS "agent_type",
  NULL           AS "occasion",
  o."event_id"   AS "event_id"
FROM "sitting_open" o
WHERE o."agent_id" IS NOT NULL AND o."agent_id" != ''
  AND o."seat_id" IS NOT NULL AND o."seat_id" != ''
  AND NOT EXISTS (SELECT 1 FROM "register" r2 WHERE r2."agent_id" = o."agent_id")
  AND o."event_id" = (SELECT MAX(o2."event_id") FROM "sitting_open" o2 WHERE o2."agent_id" = o."agent_id");

-- THE BINDING WITH THE TWO WINDOWS OF THE ACT THAT BOUND IT: the EPOCH (the chair sittings at or
-- before it) and the SITTING (that seat's own sitting count, the opening that began it included),
-- read off the binding act's stored columns as every window is.
CREATE VIEW "seat_of_agent" AS
SELECT
  b."agent_id"   AS "agent_id",
  b."seat_id"    AS "seat_id",
  b."agent_type" AS "agent_type",
  e."epoch"      AS "registered_epoch",
  e."sitting"    AS "sitting",
  b."occasion"   AS "occasion"
FROM "agent_binding" b
JOIN "events" e ON e."id" = b."event_id";

-- WHAT A SEAT COST, from the turns ingested at capture (#684 F16).
--
-- A LEFT JOIN, deliberately. A seat whose turns were measured but which nothing binds — no register
-- and no bracket naming its seat — still appears, with a null seat_id — the alternative drops its
-- rows from every total and reports a
-- cheaper run than happened, which is the failure this whole issue keeps finding.
--
-- NULLIF(ts_ms, 0) is the parser's contract honoured in SQL: 0 means the line carried no
-- timestamp, and letting it into MIN() would put the seat's start at the epoch and make wall_ms
-- the age of the universe. A seat with no timestamped turn gets a null span, which is "not
-- measured" and not zero.
CREATE VIEW "seat_metrics" AS
SELECT
  t."agent_id"                                             AS "agent_id",
  s."seat_id"                                              AS "seat_id",
  s."agent_type"                                           AS "agent_type",
  COUNT(*)                                                 AS "turns",
  SUM(t."is_thinking")                                     AS "thinking_turns",
  SUM(t."is_tool")                                         AS "tool_turns",
  SUM(t."input_tokens")                                    AS "input_tokens",
  SUM(t."output_tokens")                                   AS "output_tokens",
  SUM(t."cache_read")                                      AS "cache_read",
  SUM(t."cache_creation")                                  AS "cache_creation",
  MIN(NULLIF(t."ts_ms", 0))                                AS "first_ts_ms",
  MAX(NULLIF(t."ts_ms", 0))                                AS "last_ts_ms",
  MAX(NULLIF(t."ts_ms", 0)) - MIN(NULLIF(t."ts_ms", 0))    AS "wall_ms",
  -- WHAT THE SITTING BOUGHT, so its cost can be read against it.
  --
  -- turns, tool_turns and wall_ms say what a sitting SPENT. None of them says whether it
  -- produced anything, and without that a reader cannot tell a hard sitting from a wasteful one:
  -- chair time confounds task complexity with efficiency, and comparing two runs on duration
  -- alone credits or blames the engine for a question that simply got easier.
  --
  -- With this column the decomposition is readable off one row:
  --   tool_turns / acts   calls per recorded act — the part the engine's design controls
  --   wall_ms / tool_turns   time per call — mostly the environment (model, box, cache)
  --   acts = 0            an EMPTY sitting, which has no task complexity in it at all, so its
  --                       cost is pure overhead and needs no normalising
  --
  -- BOOKKEEPING IS NOT AN ACT: the types excluded are NotActs, the one list every count of acts
  -- reads, so no two of them can count one sitting differently.
  --
  -- SCOPED TO THE SITTING, not the run: events carries the sitting ordinal and seat_of_agent
  -- carries this agent's, so the count is what THIS sitting recorded rather than what the seat
  -- has ever recorded. A seat's second sitting borrowing its first one's acts is the same
  -- defect the work list had before duties were made per-sitting.
  (SELECT COUNT(*) FROM "events" ew
     WHERE ew."seat_id" = s."seat_id" AND ew."sitting" = s."sitting"
       AND ew."type" NOT IN ('register','log','sitting_open','sitting_close','stale','report_read','envelope_admitted','plan','tombstone','docketing'))  AS "acts"
FROM "seat_turn" t
LEFT JOIN "seat_of_agent" s ON s."agent_id" = t."agent_id"
GROUP BY t."agent_id";

-- HOW LONG EACH TURN TOOK, which the transcript never states: a turn's span is the gap to the one
-- before it, so it is a window function over the seat's own ordering and cannot be a column.
--
-- The FIRST turn of a seat has no predecessor and gets a null span rather than a zero. Zero would
-- say "instant", and a bucket summing it would quietly under-report every seat by its opening
-- turn.
CREATE VIEW "seat_turn_span" AS
SELECT
  "agent_id"      AS "agent_id",
  "turn_idx"      AS "turn_idx",
  "ts_ms"         AS "ts_ms",
  "is_thinking"   AS "is_thinking",
  "is_tool"       AS "is_tool",
  "output_tokens" AS "output_tokens",
  "ts_ms" - LAG("ts_ms") OVER (PARTITION BY "agent_id" ORDER BY "turn_idx") AS "span_ms"
FROM "seat_turn"
WHERE "ts_ms" > 0;

-- WHERE A SEAT'S WALL CLOCK WENT, bucketed by WHAT THE TURN CONTAINED.
--
-- #684 F11 decomposed a run by hand into thinking / round-trip tail / big generation / stalls, and
-- those last three are threshold judgements — 70-83 tok/s is "healthy generation", a 16-minute
-- turn with 66 output tokens is "a stall". THOSE THRESHOLDS ARE NOT ENCODED HERE, on purpose. A
-- number chosen once from one run, frozen into the schema, would be applied to every future run by
-- readers who never saw it chosen, and a view is the worst place to hide a judgement because it
-- looks like a measurement.
--
-- So the split is by fact: did the turn carry a thinking block, a tool_use block, both, or
-- neither. An analysis that wants F11's buckets has span_ms and output_tokens per turn in
-- seat_turn_span and can apply its own cutoffs, in the open, where the next reader can disagree.
CREATE VIEW "seat_time_decomposition" AS
SELECT
  "agent_id"                     AS "agent_id",
  CASE
    WHEN "is_thinking" = 1 AND "is_tool" = 1 THEN 'thinking+tool'
    WHEN "is_thinking" = 1                   THEN 'thinking'
    WHEN "is_tool" = 1                       THEN 'tool'
    ELSE 'text'
  END                            AS "bucket",
  COUNT(*)                       AS "turns",
  SUM("span_ms")                 AS "span_ms",
  SUM("output_tokens")           AS "output_tokens"
FROM "seat_turn_span"
GROUP BY "agent_id", "bucket";

-- THE CHANGE LOG, AS A VIEW: every recorded edit to the report with the text on both sides.
--
-- Folding the WHOLE event stream in Go to project ONE event family is the most expensive way to ask
-- this question: MergedEvents loads every row and every body, so its cost scales with the size of
-- the RECORD, not with the number of edits. This view reads the edit rows and their clock.
--
-- Nothing here is new knowledge. The edits are one table, and the clock is columns of events.
--
-- THE ARMS ARE UNIONED FIRST AND JOINED TO events ONCE, so the join is planned over the change rows
-- rather than once per arm.
--
-- "delta" is in CHARACTERS because SQLite's length() counts code points on TEXT, which is what Go's
-- len([]rune(s)) counted. length() on a BLOB would count bytes, and these columns are TEXT.
--
-- A RETIRE IS A CHANGE TOO. It takes one anchor off a sentence the report keeps word for word, and it
-- names the gap it answers with the key an edit carries — so the gap's change log lists it beside the
-- edits, or an anchor blue took off a sentence because a gap asked for it reads as no answer at all.
-- Its row holds the sentence on both sides (the words did not move) and "retired" names the anchor
-- that left; "retired" is '' on an edit. A cut's anchors are in the edit's own row (removed_anchors).
CREATE VIEW "change" AS
SELECT
  e."seat_id"                           AS "seat_id",
  e."sitting"                           AS "sitting",
  e."epoch"                             AS "epoch",
  x."answers"                           AS "answers",
  x."old"                               AS "old",
  x."new"                               AS "new",
  x."delta"                             AS "delta",
  x."reason"                            AS "reason",
  x."applied_verbatim"                  AS "applied_verbatim",
  x."accepted"                          AS "accepted",
  x."retired"                           AS "retired",
  x."event_id"                          AS "event_id"
FROM (
  SELECT COALESCE(b."answers", '')          AS "answers",
         COALESCE(b."old", '')              AS "old",
         COALESCE(b."new", '')              AS "new",
         length(COALESCE(b."new", '')) - length(COALESCE(b."old", '')) AS "delta",
         COALESCE(b."text", '')             AS "reason",
         COALESCE(b."applied_verbatim", 0)  AS "applied_verbatim",
         COALESCE(b."accepted", 0)          AS "accepted",
         ''                                 AS "retired",
         b."event_id"                       AS "event_id"
  FROM "blue_edit" b
  UNION ALL
  SELECT COALESCE(r."answers", ''), r."claim", r."claim", 0, r."reason", 0, 0, ra."value", r."event_id"
  FROM "retire" r
  JOIN "retire_anchors" ra ON ra."event_id" = r."event_id"
) x
JOIN "events" e ON e."id" = x."event_id";

-- THE BENCH'S REMANDS: every docket ruling with a disposition that does not close the gap
-- ("remanded"), one row per ruling — the gap of the docketing it answers, its events.id, the sitting it was ruled in,
-- the research direction it states, which the DocketRuling CHECKs require of a remand, and the
-- proposition it settles, empty where it settles none — and every gap an upheld ruling on the chair's
-- withheld PASS sends back for one more exchange, one row per gap (gblock, 2026-10-30): that is a
-- remand too, on the ruling's direction, settling nothing, and the gap's one remand at impasse like
-- any other.
--
-- ONE DEFINITION FOR EVERY READER OF A REMAND. gap_refresh's "remanded" and "docket_direction"
-- read it, and so does the dispatch's remand fold (record.remandRulingsOf), which groups the rows
-- into bench sittings by "sitting_id" and counts a sitting only where the gap was at impasse when the
-- bench ruled — a question about the exchange count, which the record's Go fold answers and this
-- view cannot.
CREATE VIEW "remand" AS
SELECT dk."gap_id"                          AS "gap_id",
       rd."event_id"                        AS "event_id",
       COALESCE(e."sitting_id", e."id")     AS "sitting_id",
       rd."direction"                       AS "direction",
       rd."settled"                         AS "settled"
FROM "docketing" dk
JOIN "motion_rule_docket" rd ON rd."docketing_id" = dk."docketing_id"
JOIN "enum_disposition" d ON d."value" = rd."disposition"
JOIN "events" e ON e."id" = rd."event_id"
WHERE NOT d."closes"
UNION ALL
SELECT pg."value"                           AS "gap_id",
       mr."event_id"                        AS "event_id",
       COALESCE(e."sitting_id", e."id")     AS "sitting_id",
       rp."direction"                       AS "direction",
       NULL                                 AS "settled"
FROM "motion_rule_position_gap_ids" pg
JOIN "motion_rule_position" rp ON rp."event_id" = pg."event_id"
JOIN "motion_rule" mr ON mr."event_id" = rp."event_id"
JOIN "events" e ON e."id" = mr."event_id"
WHERE rp."ruling" = 'upheld';

-- EVERY EVIDENCE ANCHOR ON THE RECORD, ONE ROW EACH: a citation or a computation, the check kind
-- a live one answers, the gap it was placed as the answer to, the act that placed it and the
-- act that took it out, a retire or a cut (NULL while it stands). One arm per
-- recordsql.EvidenceTables row, generated from the row, so a backing kind added to that table lands
-- here with no SQL written. An anchor out of the report never comes back (an edit invents no anchor),
-- so the act that took it out is the first removal naming it: one indexed lookup per anchor on each
-- list's value index, never a grouped walk of every removal joined back. It is asked of the two lists
-- anchor_removal unions, not of the view: MIN() over the compound view builds an automatic index over
-- every removal on each read, and the view's first row in event order carries its by and ord into a
-- program the gap refresh compiles on every gap-changing append.
CREATE VIEW "evidence_anchor" AS
WITH "placed" AS (
  SELECT x."label" AS "anchor_id", 'citation' AS "kind", 'source' AS "check_kind",
         x."answers" AS "answers", x."event_id" AS "placed_event"
  FROM "cite" x
  WHERE x."label" IS NOT NULL
  UNION ALL
  SELECT x."computation_id" AS "anchor_id", 'computation' AS "kind", 'computation' AS "check_kind",
         x."answers" AS "answers", x."event_id" AS "placed_event"
  FROM "computation" x
  WHERE x."computation_id" IS NOT NULL
)
SELECT p."anchor_id" AS "anchor_id", p."kind" AS "kind", p."check_kind" AS "check_kind",
       p."answers" AS "answers", p."placed_event" AS "placed_event",
       NULLIF(MIN(IFNULL((SELECT MIN(ra."event_id") FROM "retire_anchors" ra WHERE ra."value" = p."anchor_id"), 9223372036854775807), IFNULL((SELECT MIN(er."event_id") FROM "blue_edit_removed_anchors" er WHERE er."value" = p."anchor_id"), 9223372036854775807)), 9223372036854775807) AS "retired_event"
FROM "placed" p;

-- THE TOMBSTONES THAT STAND: per (gap_id, kind), the latest row, where it places one. A tombstone is
-- written by the tool in the transaction of the act that owes it (record.writeTombstones); an end
-- row on the same pair ends it, and a later placement stands again. One lookup per row on
-- tombstone_kind_gap.
CREATE VIEW "tombstone_standing" AS
SELECT t."event_id" AS "event_id", t."gap_id" AS "gap_id", t."kind" AS "kind", t."docketing_id" AS "docketing_id"
FROM "tombstone" t
WHERE t."ends" IS NULL
  AND NOT EXISTS (SELECT 1 FROM "tombstone" l
                  WHERE l."kind" = t."kind" AND l."gap_id" = t."gap_id" AND l."event_id" > t."event_id");

-- THE ANCHORS A GAP'S LIVE-ANSWER DEMAND REACHES, and whose check of each it is: the anchor the gap
-- is about, checked by its minter — a cited source's claim_contradicts_source or
-- citation_figure_misattribution gap is about the citation its minter's reading found against, so the
-- reader's own backing re-read of it meets the demand here. Its removal — a retire, or a cut of its
-- sentence — or that seat's check of it again, meets the demand (gap_refresh's met arms 2 and 3);
-- this is the one statement of the reach, which the close's refusal (record.EvidenceDemandOf) and a
-- removal's reach (record.reachingRemovalsOf) read too. A gap quoting a sentence reaches no anchor: its demand is met
-- by blue's cite placed as its answer alone.
--
--   minted    gap_id's mint event: a check of the anchor counts for gap_id at or after it.
--   reached   the event from which the anchor is in gap_id's reach: its mint.
CREATE VIEW "demand_reach" AS
SELECT h."gap_id" AS "gap_id", h."check_kind" AS "check_kind", h."event_id" AS "minted",
       h."about_ref" AS "anchor", e."seat_id" AS "seat", h."event_id" AS "reached"
FROM "mint" h
JOIN "events" e ON e."id" = h."event_id"
WHERE h."about_kind" = 'anchor';

-- THE GAP: its mint, its mint's event, and its stored state (gap_state, maintained per append by the
-- triggers recordsql.GapStateDDL holds, through the rules gap_refresh states). One row per gap.
--
-- THIS COLUMN LIST IS HAND-AUTHORED, AND IT IS WHERE A NEW GAP FIELD GOES MISSING. The table DDL
-- is DERIVED from the protobuf descriptors, so a new field on Mint gets its column and its write
-- for free. The READ is hand-written at every step: this list, and then each reader naming the
-- columns again. A field that stops at either stores correctly and renders NOWHERE, with no error
-- anywhere — the JSON simply omits it, which reads exactly like a gap with nothing to say there.
-- Mint's about_kind/about_ref is the measured case: the row right in SQLite, the board printing
-- an empty location.
--
-- A grep for this view's name in a FROM clause finds the readers. Widen the ones that ENUMERATE
-- a gap's content — record/viewjson.go's BOARD query (its rows.Scan and its GapJSON literal) and
-- WORK query (its Scan, WorkGapState, and the WorkGapJSON / ClosedIndexJSON assembly), and
-- record/gapstates.go, which builds the Go Gap struct most other readers take. The rest ask one
-- narrow question of the view (dispatch's open-gap fold, estoppel's credit join) and are unaffected
-- by a new descriptive field. Grep rather than trust the list above: readers of this view are added
-- without touching it, and a count written here goes stale silently — which is this comment's own
-- failure mode, not just the schema's.
--
-- The state's columns, as gap_refresh answers each:
--   close_event, bench_close_event  the last close, and the last closing docket ruling. A gap can be
--                       closed more than once — its raiser re-adjudicates across epochs, the bench rules
--                       many times — and the LAST of each arm is the word that stands. A reader takes
--                       a closing act's word, epoch and seat from the event the id names.
--   closed_by_bench     the arm of the FIRST closing act. A docket motion filed while its gap is open
--                       stands unruled after its raiser closes the gap, and the bench rules it to
--                       clear the PASS: in universe-m25 the lenses closed G-e205e589 and G-a810bbab
--                       (ev440, ev460) before the bench ruled their k-max dockets (ev488, ev489), and
--                       read by its later act the run holds four lens closures counted as the bench's.
--   bench_closed_last   whose word stands: a bench ruling after the raiser's close overrules its word, and
--                       the closure's epoch is that act's.
--   minted_by           the seat that wrote the gap's mint — who owes its closing, hears proposals on
--                       it first and may regrade or close it.
--   current_*, material the grades that stand now — the latest regrade's stamped result, else the
--                       mint's — and the materiality rule over them (recordsql.materialSQL). The plain
--                       severity columns are MINT-TIME grades.
--   evidence_answered, awaiting_evidence  the live-answer demand, met, and an open gap whose check
--                       kind demands one with none met: the debt list blue is handed.
--   answers_retired_event  the last removal — a retire, or a cut of its sentence — that left none of
--                       a closed gap's answers live, while no closing act other than a carry
--                       follows it. The closure stands; the column is
--                       the gap's lens's news.
--   unruled_docket_filed, unruled_docket_motion  the proposal standing: the newest docket filing on
--                       the gap no ruling names and no non-carry close of the gap after it ends, and
--                       its motion id. The PASS gate asks the same per-motion question of the
--                       events (motionsAt), and
--                       TestTheDispatchPlanReadiesTheBenchForTheMotionsItListsWhileMotionsAreFiled
--                       (record's narrowedview_test.go) holds the two level.
--   docket_direction, docket_settled  the latest remand's direction, and the proposition it settles.
--   standing_docketing, standing_docketing_at  the docketing standing: the newest on the gap no ruling
--                       names and no non-carry close of the gap after it ends, and its event. The
--                       Go fold (record.docketingsAt) states the same rule, and
--                       TestTheStoredDocketingIsTheFold holds the two level.
--   amend_event, current_problem, current_required_fix, current_acceptance_check, current_fix_new,
--                       current_fix_basis  the gap's latest amend and its wording now: that amend's
--                       stamped result, else the mint's (the mint's own columns stay the mint's).
--   remanded            a remand stands on the open gap and no proposal or docketing stands on it: the
--                       remand sends the gap back for ONE more exchange, and the record's Go fold
--                       (exchangesOf, over the remand view) decides where it stands against that.
CREATE VIEW "gap" AS
SELECT
  m."gap_id"                   AS "gap_id",
  m."class"                    AS "class",
  m."class_material"           AS "class_material",
  m."location"                 AS "location",
  m."about_kind"               AS "about_kind",
  m."about_ref"                AS "about_ref",
  m."problem"                  AS "problem",
  m."mint_reason"              AS "mint_reason",
  m."required_fix"             AS "required_fix",
  m."acceptance_check"         AS "acceptance_check",
  m."check_kind"               AS "check_kind",
  m."fix_basis"                AS "fix_basis",
  m."fix_new"                  AS "fix_new",
  m."severity"                 AS "severity",
  m."likelihood"               AS "likelihood",
  m."impact"                   AS "impact",
  m."complexity_cost"          AS "complexity_cost",
  e."id"                       AS "minted_seq",
  e."epoch"                    AS "minted_epoch",
  s."minted_by"                AS "minted_by",
  s."close_event"              AS "close_event",
  s."bench_close_event"        AS "bench_close_event",
  s."closed_by_bench"          AS "closed_by_bench",
  s."bench_closed_last"        AS "bench_closed_last",
  s."open"                     AS "open",
  s."current_severity"         AS "current_severity",
  s."current_likelihood"       AS "current_likelihood",
  s."current_impact"           AS "current_impact",
  s."current_complexity_cost"  AS "current_complexity_cost",
  s."evidence_answered"        AS "evidence_answered",
  s."awaiting_evidence"        AS "awaiting_evidence",
  s."answers_retired_event"    AS "answers_retired_event",
  s."unruled_docket_filed"     AS "unruled_docket_filed",
  s."docket_direction"         AS "docket_direction",
  s."docket_settled"           AS "docket_settled",
  s."minted_event"             AS "minted_event",
  s."material"                 AS "material",
  s."remanded"                 AS "remanded",
  s."unruled_docket_motion"    AS "unruled_docket_motion",
  s."standing_docketing"       AS "standing_docketing",
  s."standing_docketing_at"    AS "standing_docketing_at",
  s."amend_event"              AS "amend_event",
  s."current_problem"          AS "current_problem",
  s."current_required_fix"     AS "current_required_fix",
  s."current_acceptance_check" AS "current_acceptance_check",
  s."current_fix_new"          AS "current_fix_new",
  s."current_fix_basis"        AS "current_fix_basis"
FROM "gap_state" s
JOIN "mint" m ON m."event_id" = s."minted_event"
JOIN "events" e ON e."id" = s."minted_event";

-- The board's own count, asked once. Every consumer that wants "how many gaps are open" reads this
-- rather than folding the stream again with its own idea of what closed means.
--
-- ONE PASS OVER THE STORED STATE: both counts are sums over the same rows.
CREATE VIEW "board_counts" AS
SELECT
  COALESCE(SUM("open"), 0)          AS "open_gaps",
  COALESCE(SUM(NOT "open"), 0)      AS "closed_gaps",
  (SELECT count(*) FROM "events")   AS "events"
FROM "gap_state";

-- THE ANSWERS TO A MOTION, one row per answered id, whichever filing shape asked: a ruling, or the
-- raiser's own act taking a docket motion (accepts on a regrade or a close). The FIRST answer is the
-- one that counts, and a second is refused at the write. The view states the first-wins rule ONCE, so
-- a row inserted past the write cannot multiply anybody's join. Keyed on the id alone rather than
-- joined to 'motion', because a position motion has no filing row (the chair's position IS the
-- filing) and its answers must be askable all the same.
CREATE VIEW "motion_answers" AS
SELECT
  ids."motion_id"                                        AS "motion_id",
  fr."petition"                                          AS "petition",
  -- THE DOCKET ARM IS A TABLE, NOT A COLUMN, and that is why it is joined rather than read.
  -- Its two siblings are enums and land as columns on "motion_rule"; the bench's is a MESSAGE
  -- (it carries the principle, the tension and what would reopen it), so its disposition lives
  -- one table down. Left out of the COALESCE below, "ruling" is NULL for every bench ruling ever
  -- made and RequireUnruledMotion reads the whole docket as unanswered.
  -- A RULING READS AS ITS WORD: the closing word where one is set, else the side it sided with or
  -- what it did with the moved grades (docketWordSQL); an accept reads 'accepted'.
  CASE WHEN fr."event_id" IS NULL THEN 'accepted' ELSE (CASE WHEN rd."disposition" IS NOT NULL THEN rd."disposition"
	   WHEN rd."sided_with" IS NOT NULL THEN 'for ' || rd."sided_with"
	   WHEN rd."moved_grades" IS NOT NULL THEN 'grades ' || rd."moved_grades" END) END AS "docket",
  CASE WHEN fr."event_id" IS NULL THEN 'accepted' ELSE COALESCE(fr."petition", (CASE WHEN rd."disposition" IS NOT NULL THEN rd."disposition"
	   WHEN rd."sided_with" IS NOT NULL THEN 'for ' || rd."sided_with"
	   WHEN rd."moved_grades" IS NOT NULL THEN 'grades ' || rd."moved_grades" END)) END AS "ruling",
  fre."seat_id"                                          AS "ruled_by",
  fre."id"                                            AS "ruled_seq"
FROM (SELECT ai."motion_id" AS "motion_id",
             (SELECT MIN(x."event_id") FROM "motion_rule" x WHERE x."motion_id" = ai."motion_id") AS "ruled",
             NULLIF(MIN(IFNULL((SELECT MIN(x."event_id") FROM "regrade" x WHERE x."accepts" = ai."motion_id"), 9223372036854775807), IFNULL((SELECT MIN(x."event_id") FROM "close" x WHERE x."accepts" = ai."motion_id"), 9223372036854775807)), 9223372036854775807) AS "accepted"
      FROM (SELECT "motion_id" FROM "motion_rule" WHERE "motion_id" IS NOT NULL
            UNION SELECT "accepts" FROM "regrade" WHERE "accepts" IS NOT NULL
            UNION SELECT "accepts" FROM "close" WHERE "accepts" IS NOT NULL) ai) ids
LEFT JOIN "motion_rule" fr ON fr."event_id" = ids."ruled" AND (ids."accepted" IS NULL OR ids."ruled" < ids."accepted")
LEFT JOIN "motion_rule_docket" rd ON rd."event_id" = fr."event_id"
LEFT JOIN "events" fre ON fre."id" = COALESCE(fr."event_id", ids."accepted");

-- AN INQUIRY, whole: proposed by whom, saying what, where its status stands now, and its latest
-- check. The proposal row carries the substance; the LATEST inquiry event carries the status; the
-- LATEST inquiry_check carries the check. Whether that check STANDS is not a column: it stands while
-- it is later than the status and than the latest gap about the inquiry that was material at its
-- mint, which the Go fold decides (record/inquirycheck.go) and InquiriesOf reads off the same rows.
CREATE VIEW "inquiry_state" AS
SELECT
  p."inquiry_id"                       AS "inquiry_id",
  pe."seat_id"                         AS "proposed_by",
  pe."id"                           AS "proposed_seq",
  fp."question"                        AS "question",
  ls."status"                          AS "status",
  lse."id"                          AS "status_seq",
  ce."id"                           AS "check_seq",
  ce."seat_id"                         AS "checked_by"
FROM (SELECT a0."inquiry_id" AS "inquiry_id", MIN(a0."event_id") AS "pid"
        FROM "inquiry" a0
        WHERE COALESCE(a0."inquiry_id", '') != '' AND a0."supersedes_status" IS NULL
        GROUP BY a0."inquiry_id") p
JOIN "inquiry" fp ON fp."event_id" = p."pid"
JOIN "events" pe ON pe."id" = p."pid"
LEFT JOIN "inquiry" ls ON ls."event_id" =
  (SELECT MAX(x."event_id") FROM "inquiry" x WHERE x."inquiry_id" = p."inquiry_id")
LEFT JOIN "events" lse ON lse."id" = ls."event_id"
LEFT JOIN "events" ce ON ce."id" =
  (SELECT MAX(c."event_id") FROM "inquiry_check" c WHERE c."inquiry_id" = p."inquiry_id");

-- A QUESTION PART, whole, and its judged state (ruled by gblock 2026-11-11, E and J; 2026-11-14: a fact
-- P5 derives is a view's, never a Go replay). One row per part, in proposal order:
--   text            the proposal's: the part as a reader of the subject asks it.
--   coverage, reason, coverage_seq, covered_by
--                   the LATEST record of coverage — covered, not_obtained or excluded — with its
--                   reason, event and seat; NULL while none is recorded, which is an open part.
--   gap_seq         the latest gap minted about the part, material or not; NULL while none is.
--   wanting         how many open material gaps are about the part: its check waits for their route.
--   check_seq, checked_by, check_reason
--                   the latest check of the part: its event, its seat and the reason it gave.
--   check_stands    1 where a check stands: the part has coverage, no open material gap is about it,
--                   and its latest check is later than its latest coverage and than the latest gap
--                   about it. A check is a judgement of the coverage as it stood, so a coverage
--                   recorded again, or any gap minted about the part, unseats it.
CREATE VIEW "question_part_state" AS
SELECT
  p."part_id"                                    AS "part_id",
  pe."seat_id"                                   AS "proposed_by",
  p."pid"                                        AS "proposed_seq",
  fp."text"                                      AS "text",
  cv."coverage"                                  AS "coverage",
  cv."reason"                                    AS "reason",
  cv."event_id"                                  AS "coverage_seq",
  cve."seat_id"                                  AS "covered_by",
  (SELECT MAX(m."event_id") FROM "mint" m
    WHERE m."about_kind" = 'question' AND m."about_ref" = p."part_id") AS "gap_seq",
  (SELECT COUNT(*) FROM "gap_state" gs JOIN "mint" m ON m."event_id" = gs."minted_event"
    WHERE gs."open" AND gs."material" AND m."about_kind" = 'question' AND m."about_ref" = p."part_id") AS "wanting",
  ce."id"                                        AS "check_seq",
  ce."seat_id"                                   AS "checked_by",
  cc."reason"                                    AS "check_reason",
  CASE WHEN cv."event_id" IS NOT NULL AND ce."id" > cv."event_id"
        AND ce."id" > COALESCE((SELECT MAX(m."event_id") FROM "mint" m
                                 WHERE m."about_kind" = 'question' AND m."about_ref" = p."part_id"), 0)
        AND NOT EXISTS (SELECT 1 FROM "gap_state" gs JOIN "mint" m ON m."event_id" = gs."minted_event"
                         WHERE gs."open" AND gs."material" AND m."about_kind" = 'question' AND m."about_ref" = p."part_id")
       THEN 1 ELSE 0 END                         AS "check_stands"
FROM (SELECT a0."part_id" AS "part_id", MIN(a0."event_id") AS "pid"
        FROM "question_part" a0
        WHERE COALESCE(a0."part_id", '') != '' AND a0."supersedes_coverage" IS NULL
        GROUP BY a0."part_id") p
JOIN "question_part" fp ON fp."event_id" = p."pid"
JOIN "events" pe ON pe."id" = p."pid"
LEFT JOIN "question_part" cv ON cv."event_id" =
  (SELECT MAX(x."event_id") FROM "question_part" x
    WHERE x."part_id" = p."part_id" AND x."supersedes_coverage" IS NOT NULL)
LEFT JOIN "events" cve ON cve."id" = cv."event_id"
LEFT JOIN "events" ce ON ce."id" =
  (SELECT MAX(c."event_id") FROM "question_part_check" c WHERE c."part_id" = p."part_id")
LEFT JOIN "question_part_check" cc ON cc."event_id" = ce."id";

-- report_op is the ORDERED STREAM OF TEXT MUTATIONS that reconstruct blue's report. The report is
-- this stream folded from the empty text, so the SELECTION of which events mutate the text — and
-- how each names its change — is a projection, authored HERE where every reader sees the same one,
-- not re-derived by walking every event in Go. Each row is (event_id, kind, a, b, exact):
--   append → a=a lane's part, as it ingested it; exact=0. On the empty text the part is the text;
--            otherwise the text, its trailing newlines trimmed, a blank line, then the part.
--   edit   → a=old span, b=new span (blue edit's splice, located and replaced at replay);
--            exact=1 when the edit recorded exact_span, so replay locates a AS WRITTEN.
--   insert → a=the anchoring quote, b=the marker id (Token(b) is spliced at that quote); exact=0.
--            One row per anchor event placed by its quote: every act that places a marker — a
--            gap, a citation, a computation — appends one after its own
--            event, so where an id is placed is read from one table.
--   sentence_of → a=the id of an anchor already in the text, b=the marker id (Token(b) is spliced
--            at the end of the sentence Token(a) sits in, found by that token, never by text);
--            exact=0. One row per anchor event placed by sentence_of — a reading's gap.
--   remove → a=an anchor id a retire took out, or one a cut's removed_anchors lists (Token(a) and
--            the husk it leaves are removed). One row per named anchor; exact=0.
-- "ord" orders the rows of ONE event: every row but a remove is 0, and a remove is its list
-- position + 1, so an edit's removes follow its splice in removed_anchors' order (the child
-- table's ord is 0-based, and read as-is the first remove would tie with the splice).
-- The FOLD itself stays in Go: replaying a splice needs the running text a prior op left, which
-- SQL cannot carry — but nothing here builds state by scanning the whole event log.
--
-- Each arm reads its body table alone: every body row's event_id references events(id) and the
-- record opens with foreign keys enforced, so a join back to events filters nothing.
CREATE VIEW "report_op" AS
  SELECT p."event_id" AS "event_id", 'append' AS "kind", p."text" AS "a", NULL AS "b", 0 AS "exact", 0 AS "ord"
    FROM "report_part" p
  UNION ALL
  SELECT b."event_id", 'edit', b."old", b."new", COALESCE(b."exact_span", 0), 0
    FROM "blue_edit" b
  UNION ALL
  SELECT a."event_id", 'insert', a."location", a."id", 0, 0
    FROM "anchor" a
    WHERE COALESCE(a."location", '') != '' AND COALESCE(a."id", '') != ''
  UNION ALL
  SELECT a."event_id", 'sentence_of', a."sentence_of", a."id", 0, 0
    FROM "anchor" a
    WHERE COALESCE(a."sentence_of", '') != '' AND COALESCE(a."id", '') != ''
  UNION ALL
  SELECT ar."event_id", 'remove', ar."anchor_id", NULL, 0, ar."ord" + 1
    FROM "anchor_removal" ar;

-- anchor_removal is EVERY ANCHOR THAT LEFT THE REPORT, one row per anchor and the act that took it:
-- "by" is 'retire' (retire_anchors: the anchor alone, its sentence staying) or 'edit'
-- (blue_edit_removed_anchors: a pure cut took it with its sentence). "ord" is its position in that
-- act's list. It is THE "this anchor is out of the report" fact: every reader of an anchor leaving
-- reads this one view, so a cut and a retire are never told apart by a reader that forgot one arm.
-- Both arms are indexed on the anchor (retire_anchors_value, blue_edit_removed_anchors_value).
CREATE VIEW "anchor_removal" AS
  SELECT ra."value" AS "anchor_id", ra."event_id" AS "event_id", 'retire' AS "by", ra."ord" AS "ord"
    FROM "retire_anchors" ra
  UNION ALL
  SELECT er."value", er."event_id", 'edit', er."ord"
    FROM "blue_edit_removed_anchors" er;

-- A SEAT'S SITTING AND ITS ENDS, one row per opening that carries an agent: the stored sittings
-- (sitting_state) whose opening names one, each end as the triggers keep it. The agent is the one the
-- opening names (a hook bracket's, or a register no bracket preceded); an opening with no agent is no
-- row here, and it is sat through, ending at the seat's next opening.
--
--   over        — the seat opened a later sitting: this one has ended, closed or not.
--   closed      — a sitting_close of the agent whose latest opening carrying that agent before it is
--                 this one; admitted, the same for an envelope_admitted. A seat the harness nudged is
--                 closed at its first stop and admitted after it: one sitting that finished.
--   sat_through — the agent's first close after the opening, before the seat's next opening: the
--                 sitting the pin, the retirement count and a debt's lapse read as over.
--
-- The view names the index that holds the sittings by agent: a read of every row is that index's
-- range of agents, where the planner left to choose walks the whole table and filters it.
CREATE VIEW "agent_sitting" AS
SELECT s."sitting_id", s."seat_id", s."sitting", s."epoch", s."agent_id", s."next_opening",
       s."next_opening" IS NOT NULL AS "over", s."closed", s."admitted", s."sat_through"
FROM "sitting_state" s INDEXED BY "sitting_state_agent"
WHERE s."agent_id" IS NOT NULL;

-- A COMPLETED DELIVERY OF REPORT TEXT TO A SEAT: one row per report_read, which the tool writes when
-- it hands a delivery's last item into the seat's context, every item cut from the report at "head".
-- Each is the stored delivery (seat_delivery) joined to its sitting's stored row: sat_through is that
-- sitting's, and 1 for a delivery in no sitting, which joins none.
--
-- whole is a lens's, stored at the report read: whether this delivery was the whole report — fewer
-- than two earlier rows of the lens count (its first whole delivery, then its full re-read), or an
-- upheld position naming the lens whose ruling precedes this row with no row of the lens between
-- them. An earlier row counts when its sitting was sat through, and a row in no sitting counts.
-- Every other delivery is the changes since the pin and the lens's own gap passages. NULL for a seat
-- that is not a lens.
CREATE VIEW "report_delivery" AS
SELECT p."event_id", p."seat_id", p."sitting_id", p."head",
       COALESCE(s."sat_through", 1) AS "sat_through", p."whole"
FROM "seat_delivery" p
LEFT JOIN "sitting_state" s ON s."sitting_id" = p."sitting_id";

-- THE EVENTS THAT MOVE THE REPORT HEAD: one row per event whose type is in HeadMoves — each event
-- that changes report text. The report head is the latest of them; a pin, a delivery's cut and an
-- area's changes are read against this one set.
CREATE VIEW "head_move" AS
SELECT "id" AS "event_id" FROM "events" WHERE "type" IN ('report_part','blue_edit');

-- THE CHANGES BEHIND A LENS'S PIN THE CHAIR HAS NOT BORNE: per lens, each head move with an id after
-- both the lens's pin — the head of its latest sat-through delivery — and the last change the chair
-- has borne for it, the highest change stamped on any spot-check naming it. Which lenses are
-- stale areas (retired, behind the head) is the plan's to say; this is every lens's list, read for
-- the stale ones. A change in the lens's own area (record.areaDebtsOf) needs no term here: it makes
-- the lens owe until a delivery moves its pin past it, a lens that owes is not retired, and so a
-- stale area's list never holds one.
CREATE VIEW "area_change" AS
WITH "lens" AS (
  SELECT DISTINCT v."value" AS "seat_id" FROM "cast_seat_ids" v WHERE v."value" IN ('red-lens-adversary','red-lens-architecture','red-lens-computation','red-lens-dark-side','red-lens-evidence','red-lens-logic','red-lens-voice')
), "bound" AS MATERIALIZED (
  SELECT l."seat_id",
         MAX(COALESCE((SELECT MAX(p."head") FROM "seat_delivery" p
                        WHERE p."seat_id" = l."seat_id"
                          AND COALESCE((SELECT a."sat_through" FROM "sitting_state" a WHERE a."sitting_id" = p."sitting_id"), 1)), 0),
             COALESCE((SELECT MAX(c."value") FROM "spot_check_changes" c
                        WHERE c."event_id" IN (SELECT a."event_id" FROM "spot_check_areas" a WHERE a."value" = l."seat_id")), 0)) AS "after"
  FROM "lens" l
)
SELECT b."seat_id" AS "seat_id", h."event_id" AS "change"
FROM "bound" b
JOIN "head_move" h ON h."event_id" > b."after";

-- THE GAP VIEW'S RULES, ASKED OF THE GAPS THE APPEND IN FLIGHT TOUCHED (gap_dirty), one row each in
-- gap_state's column order. The flush trigger is its one reader; between appends it reads nothing.
-- recordsql.GapStateDDL says why the state is stored.
CREATE VIEW "gap_refresh" AS
WITH "d0" AS MATERIALIZED (
  SELECT m."gap_id" AS "gap_id", m."event_id" AS "minted", m."check_kind" AS "check_kind", m."class_material" AS "class_material",
    (SELECT CASE WHEN am."about_kind" = 'gap'
         THEN (SELECT ae."seat_id" FROM "mint" ag JOIN "events" ae ON ae."id" = ag."event_id" WHERE ag."gap_id" = am."about_ref")
         ELSE 'blue-respond' END
       FROM "mint" am WHERE am."gap_id" = m."gap_id") AS "author_seat",
    -- WHERE THE GAP WAS LAST AMENDED, OR A STATEMENT ON A GAP ABOUT IT LAST APPLIED — the bench's
    -- for-raiser application or the author's accept — which ends what stands on it but a grade-movement
    -- docketing (concededSQL).
    max(COALESCE((SELECT max(xa."event_id") FROM "amend" xa WHERE xa."gap_id" = m."gap_id"), 0),
      COALESCE((SELECT max(br."event_id") FROM "mint" bm
           JOIN "docketing" bd ON bd."gap_id" = bm."gap_id"
           JOIN "motion_rule_docket" br ON br."docketing_id" = bd."docketing_id"
           WHERE bm."about_kind" = 'gap' AND bm."about_ref" = m."gap_id"
             AND br."sided_with" = 'raiser' AND br."disposition" = 'repaired'), 0),
      COALESCE((SELECT max(xr."event_id") FROM "regrade" xr JOIN "events" xe ON xe."id" = xr."event_id"
           JOIN "mint" ha ON ha."gap_id" = xr."answers"
           JOIN "mint" mg ON mg."gap_id" = xr."gap_id" JOIN "events" me ON me."id" = mg."event_id"
           WHERE xr."gap_id" = m."gap_id" AND xr."accepted" AND ha."about_kind" = 'gap' AND ha."about_ref" = xr."gap_id"
             AND xe."seat_id" = me."seat_id"), 0)) AS "amended_or_applied_at"
  FROM "gap_dirty" g CROSS JOIN "mint" m ON m."gap_id" = g."gap_id"
),
"d" AS MATERIALIZED (
  -- WHERE THE GAP'S AUTHOR LAST ANSWERED IT WITH ACCEPTED, which ends what stands on it (concededSQL):
  -- asked once per gap, where the proposal and the docketing each compare against it.
  SELECT d0.*, max(COALESCE((SELECT max(x."event_id") FROM "blue_edit" x JOIN "events" xe ON xe."id" = x."event_id"
        WHERE x."answers" = d0."gap_id" AND x."accepted" AND xe."seat_id" = d0."author_seat"), 0),
      COALESCE((SELECT max(x."event_id") FROM "retire" x JOIN "events" xe ON xe."id" = x."event_id"
        WHERE x."answers" = d0."gap_id" AND x."accepted" AND xe."seat_id" = d0."author_seat"), 0),
      COALESCE((SELECT max(x."event_id") FROM "regrade" x JOIN "events" xe ON xe."id" = x."event_id"
        WHERE x."answers" = d0."gap_id" AND x."accepted" AND xe."seat_id" = d0."author_seat"), 0),
      COALESCE((SELECT max(x."event_id") FROM "amend" x JOIN "events" xe ON xe."id" = x."event_id"
        WHERE x."answers" = d0."gap_id" AND x."accepted" AND xe."seat_id" = d0."author_seat"), 0)) AS "accepted_at" FROM "d0"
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
        AND NOT (EXISTS (SELECT 1 FROM "close" c
                    WHERE c."gap_id" = md."gap_id" AND c."event_id" > md."event_id" AND c."carried_from" IS NULL)
    OR EXISTS (SELECT 1 FROM "regrade" ra WHERE ra."accepts" = mo."motion_id" AND ra."event_id" > md."event_id")
    OR (1 AND "d"."amended_or_applied_at" > md."event_id")
    OR "d"."accepted_at" > md."event_id")) AS "filed",
    -- THE DOCKETING STANDING: the newest docketing on the gap that no ruling names and no act written
    -- after it ends — a party's concession; the gap's non-carry close; and, but at grade movement, whose
    -- question is the grades and not the demand, an amend of the gap, the bench's for-raiser application
    -- on a gap about it, or the author's accept on a gap about it. A carry restates an earlier epoch's
    -- closure and answers no docketing (record.docketingsAt states the same rule).
    (SELECT max(dk."event_id") FROM "docketing" dk
      WHERE dk."gap_id" = "d"."gap_id"
        AND NOT EXISTS (SELECT 1 FROM "motion_rule_docket" rd WHERE rd."docketing_id" = dk."docketing_id")
        AND NOT (EXISTS (SELECT 1 FROM "close" c
                    WHERE c."gap_id" = dk."gap_id" AND c."event_id" > dk."event_id" AND c."carried_from" IS NULL)
    OR EXISTS (SELECT 1 FROM "regrade" ra WHERE ra."accepts" = dk."motion_id" AND ra."event_id" > dk."event_id")
    OR (dk."cause" <> 'grade_movement' AND "d"."amended_or_applied_at" > dk."event_id")
    OR "d"."accepted_at" > dk."event_id")) AS "docketed"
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
  SELECT h."gap_id" AS "gap_id", h."check_kind" AS "check_kind", h."event_id" AS "minted",
       h."about_ref" AS "anchor", e."seat_id" AS "seat", h."event_id" AS "reached"
FROM "d" CROSS JOIN "mint" h ON h."gap_id" = "d"."gap_id"
JOIN "events" e ON e."id" = h."event_id"
WHERE h."about_kind" = 'anchor'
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
  SELECT x."anchor" AS "anchor", ce."seat_id" AS "seat", 'source' AS "check_kind",
         x."event_id" AS "event_id", ((x."outcome" IN ('supports', 'supports_with_bridge', 'weak') AND COALESCE(x."source_completeness", '') <> 'not_the_work')) AS "holds"
  FROM "verify" x
  JOIN "events" ce ON ce."id" = x."event_id"
  WHERE x."anchor" IN (SELECT "anchor" FROM "reach") AND (x."outcome" IS NOT NULL AND x."outcome" <> 'unreachable' AND COALESCE(x."source_completeness", '') <> 'not_the_work')
  UNION ALL
  SELECT x."computation_id" AS "anchor", ce."seat_id" AS "seat", 'computation' AS "check_kind",
         x."event_id" AS "event_id", (x."soundness" = 'sound') AS "holds"
  FROM "reproduce" x
  JOIN "events" ce ON ce."id" = x."event_id"
  WHERE x."computation_id" IN (SELECT "anchor" FROM "reach") AND 1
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
  (k."open" AND k."check_kind" IN ('source', 'computation') AND em."gap_id" IS NULL) AS "awaiting_evidence",
  -- THE ANSWERS TO A CLOSED GAP, ALL OUT OF THE REPORT: at least one anchor placed as its answer,
  -- every one retired or cut with its sentence, the last removal after the last closing act that is
  -- not a carry.
  CASE WHEN NOT k."open" AND an."placed" = an."retired" AND k."judged" < an."last_retired"
       THEN an."last_retired" END                                            AS "answers_retired_event",
  k."filed"                                                                   AS "unruled_docket_filed",
  lr."direction"                                                              AS "docket_direction",
  lr."settled"                                                                AS "docket_settled",
  (k."class_material" = 'always' OR (k."class_material" = 'by_grade' AND COALESCE((SELECT eg."mass" FROM "enum_grade" eg WHERE eg."value" = g."severity"), 0.0) >= 2.0)) AS "material",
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

-- AN OPENING AND WHOSE IT IS, one row per sitting: the rows and the owning seat of the "sittings"
-- view, by the fragments that view is written from, with the rank and epoch stamped on each. Its agent
-- is the one the opening names (a hook bracket's, or a register no bracket preceded), NULL where it
-- names none. sitting_state's first five columns.
CREATE VIEW "sitting_opened" AS
SELECT e."id" AS "sitting_id", COALESCE(NULLIF(so."seat_id", ''), e."seat_id") AS "seat_id",
       e."sitting" AS "sitting", e."epoch" AS "epoch",
       COALESCE(NULLIF(so."agent_id", ''), NULLIF(r."agent_id", '')) AS "agent_id"
FROM "events" e
LEFT JOIN "sitting_open" so ON so."event_id" = e."id"
LEFT JOIN "register" r ON r."event_id" = e."id"
WHERE e."sitting_id" = e."id";

-- WHAT AN OPENING CHANGES, per stored sitting: next_opening is the seat's next opening, NULL for its
-- latest sitting. A sitting with one has ended, closed or not.
CREATE VIEW "sitting_next" AS
SELECT s."sitting_id" AS "sitting_id",
  (SELECT min(n."sitting_id") FROM "sitting_state" n
     WHERE n."seat_id" = s."seat_id" AND n."sitting_id" > s."sitting_id") AS "next_opening"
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
             AND c."event_id" < COALESCE((SELECT min(n."sitting_id") FROM "sitting_state" n
              WHERE n."agent_id" = s."agent_id" AND n."sitting_id" > s."sitting_id"), 9223372036854775807)) AS "closed",
  CASE WHEN s."agent_id" IS NULL THEN 1 ELSE EXISTS (SELECT 1 FROM "sitting_close" c
           WHERE c."agent_id" = s."agent_id" AND c."event_id" > s."sitting_id"
             AND c."event_id" < COALESCE((SELECT min(n."sitting_id") FROM "sitting_state" n
     WHERE n."seat_id" = s."seat_id" AND n."sitting_id" > s."sitting_id"), 9223372036854775807)) END AS "sat_through"
FROM "sitting_state" s;

-- WHAT AN ADMISSION CHANGES, per stored sitting: admitted is closed's rule for an envelope_admitted
-- (agentActSQL).
-- A seat the harness nudged is closed at its first stop and admitted after it: one sitting that
-- finished.
CREATE VIEW "sitting_admitted" AS
SELECT s."sitting_id" AS "sitting_id",
  EXISTS (SELECT 1 FROM "envelope_admitted" a
           WHERE a."agent_id" = s."agent_id" AND a."event_id" > s."sitting_id"
             AND a."event_id" < COALESCE((SELECT min(n."sitting_id") FROM "sitting_state" n
              WHERE n."agent_id" = s."agent_id" AND n."sitting_id" > s."sitting_id"), 9223372036854775807)) AS "admitted"
FROM "sitting_state" s;

-- A DELIVERY BY THE RULES, one row per report_read in seat_delivery's column order: the seat and the
-- sitting on its event, the head its text was cut at, and for a lens whether it is the whole report
-- (wholeDeliverySQL's rule over the stored deliveries before it); NULL for a seat that is not a lens.
-- The report read's trigger stores its row.
CREATE VIEW "seat_delivery_refresh" AS
SELECT r."event_id" AS "event_id", e."seat_id" AS "seat_id", e."sitting_id" AS "sitting_id", r."head" AS "head",
       CASE WHEN e."seat_id" IN ('red-lens-adversary','red-lens-architecture','red-lens-computation','red-lens-dark-side','red-lens-evidence','red-lens-logic','red-lens-voice') THEN ((SELECT COUNT(*) FROM (SELECT 1 FROM "seat_delivery" p
          WHERE p."seat_id" = e."seat_id" AND p."event_id" < r."event_id"
            AND COALESCE((SELECT a."sat_through" FROM "sitting_state" a WHERE a."sitting_id" = p."sitting_id"), 1)
          LIMIT 2)) < 2
     OR EXISTS (SELECT 1 FROM "motion_rule_position" u WHERE u."ruling" = 'upheld' AND u."lens" = e."seat_id"
                  AND u."event_id" < r."event_id"
                  AND NOT EXISTS (SELECT 1 FROM "seat_delivery" p
                                   WHERE p."seat_id" = e."seat_id" AND p."event_id" > u."event_id" AND p."event_id" < r."event_id"))) END AS "whole"
FROM "report_read" r JOIN "events" e ON e."id" = r."event_id";
