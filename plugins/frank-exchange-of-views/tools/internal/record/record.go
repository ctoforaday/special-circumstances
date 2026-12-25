// Package record is the written record: an append-only per-process-shard event log
// (plans/record-tool.md).
//
// Physics, not legislation: an append-only per-process-shard event log with
// structural idempotency keys, render-time deterministic merge, and projections
// written atomically. Seats write ONLY through the per-role subcommands of
// feov-record, whose verb sets encode role boundaries; this package owns append,
// validation, id minting, replay, merge, dedup, and render.
//
// THE ORACLE IS GONE, AND THIS HEADER OUTLIVED IT BY SEVERAL RELEASES.
//
// What stood here until 2026-08-16 declared FAITHFUL-FIRST (R2g.1): that
// skills/research-protocol/scripts/lib/record.mjs was "the frozen ORACLE", that this
// package was "a semantically exact port", and that improvements had to wait for R2g.2
// because a behavioural difference would be indistinguishable from a port bug at the
// differential gate.
//
// Every clause of that is now false. The mjs library does not exist — the path it names
// resolves to nothing, and scripts/ holds debate.js alone. The differential gate ran, caught
// three real port bugs (JS ${undefined} interpolation, UTF-16 vs byte slicing, HTML escaping
// in encoding/json), and was retired; internal/difftest/harness_test.go records the
// retirement in its own words. What replaced the oracle is the GOLDEN SUITE: every byte in
// internal/difftest/testdata was recorded while the gate was green, so the oracle's
// validation is preserved in the files rather than in a running comparison.
//
// This matters because a dead constraint still binds. Decisions in this package were made
// FOR the oracle and are still load-bearing today with nothing left to justify them — the
// Payload insertion ordering (payload.go), the hand-rolled noEscape, and MassMappingVersion,
// which is pinned below to a value the engine stopped using. A reader who believed this
// header would defend all three as port fidelity. They are the goldens' contract now, which
// is a different and weaker claim: change them and re-record deliberately, rather than
// treating them as frozen.
package record

import (
	"database/sql"
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
	"github.com/ctoforaday/special-circumstances/shared/buildid"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/flags"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatenv"
)

// MassMappingVersion stamps every telemetry line (view.go) with WHICH mass mapping produced
// its numbers. cost.go reads it back.
//
// The engine names the same mapping to blue in its response prompt, as `MASS_MAPPING_VERSION` in
// debate.js's generated seat block, which devcmd/enginegen writes from this constant: a reader
// joining runs by mapping_version must find one population, not two. The stamp moves when the
// SEMANTICS of a grade move, even where no weight does.
const MassMappingVersion = "v2"

// MASS IS DERIVED FROM THE VOCABULARY, not typed here.
//
// A grade's weight is a facet on the Grade enum (`record.proto`), so this map is the SAME source
// the schema uses to build `enum_grade.mass` and the same one a SQL view joins on. It is the only
// table of weights there is: the engine scores nothing itself.
var MASS = massFromVocabulary()

func massFromVocabulary() map[string]float64 {
	ed := recordpb.Grade(0).Descriptor()
	out := make(map[string]float64, ed.Values().Len())
	for i := 0; i < ed.Values().Len(); i++ {
		vd := ed.Values().Get(i)
		w := recordpb.Word(recordpb.Grade(vd.Number()))
		if w == "" {
			continue // the UNSPECIFIED zero is absence, and GapMass already reads an absent grade as 0
		}
		out[w] = recordpb.GradeMass(recordpb.Grade(vd.Number()))
	}
	return out
}

// GapMass is `MASS[likelihood] * MASS[impact]`: an unknown or absent grade contributes zero
// rather than erroring.
func GapMass(likelihood, impact string) float64 { return MASS[likelihood] * MASS[impact] }

// THE EPOCH IS NOT A FACT A SEAT SUPPLIES. It is the record's — events.epoch, stamped at the write:
// the count of the chair's sittings at or before a row — and a seat id carries no epoch at all. A terminal
// seat's epoch is read the same way, so it acts in the epoch the chair has reached.

var seatIDRe = regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9-]*$`)

// Event IS the schema's event — `record.Event` and `recordpb.Event` are ONE TYPE, not two that
// convert at a boundary.
//
// A hand-written struct that marshalled itself to proto would be exactly the value object this
// migration exists to delete: two declarations of one shape kept in step by hand, where the schema
// can refuse a wrong write and the hand-written half cannot. The cost of the alias is real and is
// paid at every reader — generated spellings differ (`TS` -> `Ts`, `SeatID` -> `SeatId`) and every
// field is read through its `GetX()` accessor, because presence is meaningful and a zero value is
// not the same fact as an absent one.
//
// The field documentation that lived here now lives on the schema, where a reader of any language
// finds it: see `ts`, `role` and `seq` in record.proto.
type Event = recordpb.Event

// Identity is WHO IS WRITING, carried to the write instead of recovered at it.
//
// An Identity carries no epoch: the epoch is the record's (events.epoch, the chair's sittings at or
// before the row, stamped at the write), so no caller supplies it.
//
// ROLE IS DELIBERATELY NOT A FIELD HERE. The PARTY that wrote an event is the role of its seat
// (PartyOf), and seat.Context.Role answers a different question — which command group the verb is
// mounted under. They disagree: `motion docket file` run by
// `blue-respond` is party `blue` and command-group `docket`. Passing the wrong one would
// silently re-label who wrote every motion event.
type Identity struct {
	// Run, not a path. RunDir was a string, and the empty string reached Append as a legitimate
	// value: openRun("") resolves through filepath.Abs("") to the WORKING DIRECTORY and writes
	// the event into <cwd>/records. That is the second-blackboard incident RegisterSeat's own
	// refusal describes forty lines below — RegisterSeat guarded it, Append never did.
	//
	// A Run cannot hold the empty string, so the state stops existing rather than being checked
	// for. Valid() is asserted at the write anyway, because a zero Run can still arrive from a
	// struct literal that skipped the constructor.
	Run    Run
	SeatID string
}

// RegisterSeat is every seat's FIRST record action, and it returns the dispatch number: the rank of
// the sitting this register belongs to among its seat's sittings.
//
// ONCE PER SITTING. An agent id names one dispatch until its stop: a second register by the same
// agent as the same seat, with no stop of that agent recorded since the first, is REFUSED and writes
// nothing. Answering it with the stored registration made the tool the author of a fact the seat had
// stated wrongly (gblock, 2026-10-23: the tool never answers for the seat). A warm session resumed
// for a later sitting keeps its agent id, and the stop recorded between its sittings is what makes
// its next register open the next sitting. Measured on universe-m31: every repeat was a seat whose
// first act had already registered it (requireBound's autoRegister) calling `register` itself, so
// register's page says which acts register a seat for it. A register with no agent id cannot be tied
// to a dispatch, so each one opens a sitting as before.
//
// runVia says which path supplied the run directory — see seatenv.RunSource. It is recorded on
// the register event because a run whose seats all resolve by INFERENCE is a run the PreToolUse
// hook is not reaching, and the hook records that nowhere (#512).
func RegisterSeat(id Identity, runVia, occasion string) (dispatch int, where string, err error) {
	run, seatID := id.Run, id.SeatID
	if seatID == "" || !seatIDRe.MatchString(seatID) {
		return 0, "", fmt.Errorf("invalid --seat-id %s", strconv.Quote(seatID))
	}
	// THE ROSTER GATE, AND IT BELONGS HERE RATHER THAN AT EVERY VERB. Register is the one call
	// that takes a seat's word for who it is; everything after it reads the binding this call
	// writes. So this is where an id no dispatch could have produced has to be refused — after
	// it, the wrong id is not a claim any more, it is the record.
	if err := requireDispatchableSeat(run, seatID); err != nil {
		return 0, "", err
	}
	// AND THE MEMBERSHIP HALF, which the roster gate says outright that it cannot reach. The shape
	// check above admits any well-formed id; this refuses one whose FAMILY the attested agent
	// configuration cannot seat. Unattested callers — an operator, CI, a hookless run — pass
	// through unchanged, so this adds a refusal where a fact exists and nothing anywhere else.
	// THE CAST IS THE ADMISSIBLE LIST (plans/roundless.md §III.B.1). A record with no cast admits
	// any dispatchable seat — that is the test fixtures' world and a migrated archive's before its
	// cast is synthesized — but once setup has written one, a seat outside it is refused here, at
	// the door, rather than discovered later as a party the dispatch verb never named.
	if member, hasCast, err := InCast(run, seatID); err != nil {
		return 0, "", err
	} else if hasCast && !member {
		return 0, "", fmt.Errorf("%q is not in this run's cast. The cast is the run's admissible seats, written by setup before any seat registered; a seat outside it is one the workflow was never told to dispatch", seatID)
	}
	if err := CheckAttestedRole(seatenv.AgentType(), seatID); err != nil {
		return 0, "", err
	}
	// THE OCCASION IS CHECKED HERE, WITH THE OTHER IDENTITY GATES, because it answers the half of
	// identity the seat id stopped answering when the bench collapsed to one seat: who was asked is
	// the id, what they were asked is this. Refused before anything is written, in both directions —
	// see occasion.go.
	occ, err := checkOccasion(seatID, occasion)
	if err != nil {
		return 0, "", err
	}
	// A SEAT RECORDS INTO A RUN THAT EXISTS. IT NEVER CREATES ONE.
	//
	// `setup` makes run directories; every seat is dispatched into one that is already there. So
	// a run directory that does not exist is not an empty run — it is a seat pointed at the wrong
	// place, and the only honest answer is to say so.
	//
	// MEASURED, and it cost a run's worth of work (#358). The run directory reaches a seat as a
	// path it resolves against its OWN working directory, and a helpful MkdirAll built a second
	// blackboard: a full duplicate tree with the lane's entire draft, its own events, and the real
	// run's `blue/candidates/` empty for the whole run. Nothing announced it — the seat was told
	// `registered red-merge-r1`. A seat's work landing outside the run is indistinguishable from a
	// seat that produced nothing.
	//
	// The check is CHEAP AND EXACT: does the run directory exist? It is not a guess about what a
	// run should contain, so it cannot reject a legitimately sparse one.
	// A Run resolved and made this absolute already, so the relative-path half of the old
	// message no longer describes anything reachable. What remains is the half that still is:
	// the directory has to EXIST, because a seat records into a run `setup` already made.
	if !run.Valid() {
		return 0, "", feov.Errorf(feov.MissingField,
			"this registration names no run — pass --run <runDir>, or run inside a dispatch that injects it")
	}
	if st, err := os.Stat(run.Dir()); err != nil || !st.IsDir() {
		return 0, "", feov.Errorf(feov.NotFound,
			"no run directory at %s — a seat records into a run `setup` already made and never creates one",
			run.Dir())
	}
	// A CAPTURED RUN TAKES NOTHING (captured.go), a register included.
	if err := requireRunNotCaptured(run); err != nil {
		return 0, "", err
	}
	// REGISTER IS WHERE A SEPARATION IS ADOPTED. It is every seat's first record action, so
	// resolving here means the root is bound (and its pointer written) before any event exists.
	db, err := openRun(run)
	if err != nil {
		return 0, "", err
	}

	// THERE IS NO POINTER FILE AND NO LOCK. Which sitting is live is a query (recordsql's
	// sittingOf, inside the inserting transaction), and the ordering SQLite gives settles two
	// registers racing: the seat's latest stored sitting IS the answer.
	ev := &Event{}
	// agent_id and run_via are ENGINE-OBSERVED, never typed by the seat. Both are set only when
	// actually observed: an absent field says "not measured", which is the honest answer for a run
	// whose hook never fired, and is a different fact from an agent whose handle is empty.
	// The COMMIT, not a release number. tool_version exists so a run that mixes binaries says
	// so, and a revision identifies the binary exactly where a semver only identifies an
	// intent to ship. buildid reads it from the build itself, so nothing has to remember it.
	reg := &recordpb.Register{ToolVersion: proto.String(buildid.Revision())}
	// THE AGENT ID IS WHAT THIS CAN MEASURE. It names the seat's trajectory, and the trajectory is
	// where the serving model is stated — read from it when a reader asks, which is any moment
	// after this one. `register` is the seat's FIRST act: a fresh trajectory's opening records are
	// all `user` turns and the model appears on the first ASSISTANT turn, which has not happened.
	//
	// Engine-observed, like run_via, and for the same reason: a seat asked which model is
	// answering it can only report what it was told.
	if at := seatenv.AgentType(); at != "" {
		reg.AgentType = proto.String(at)
	}
	if agent := seatenv.AgentID(); agent != "" {
		reg.AgentId = proto.String(agent)
	}
	if runVia != "" {
		reg.RunVia = proto.String(runVia)
	}
	// WHICH HOOK SERVED THIS SEAT (#751). run_via already says WHETHER a hook injected; this says
	// which BUILD did. The hook exports it when it fires, so an absent field means no hook stamped
	// this register — and run_via distinguishes "no hook fired" from "a hook that predates the
	// variable". Engine-observed like the two above: a seat cannot honestly report which binary
	// injected its own environment.
	if hv := seatenv.HookVersion(); hv != "" {
		reg.HookVersion = proto.String(hv)
	}
	// TYPED BY THE SEAT, unlike the four fields above. The engine tells the bench which question
	// this sitting answers and the bench says so here — the same shape as the seat id itself, which
	// register has always taken the seat's word for and then held it to.
	if occ != nil {
		reg.Occasion = occ.Enum()
	}
	if _, err := recordpb.SetBody(ev, reg); err != nil {
		return 0, "", err
	}
	// THE REGISTER IS NO LONGER A SPECIAL CASE. It used to be the one key deriveKey did not mint,
	// because it carried the nonce — two registers for one seat are a legitimate re-dispatch and
	// must not dedup into one. With the ordinal scoped to the seat, `red-merge-r1:register:#2` is
	// what the general rule already produces, so the exception is gone rather than restated.
	//
	// THE REPEAT CHECK, THE WRITE AND THE COUNT ARE ONE TRANSACTION, which holds the write lock from
	// its BEGIN: two registers by one agent racing each other resolve to one row and one answer.
	WriteBegins()
	tx, err := db.Begin()
	if err != nil {
		return 0, "", err
	}
	defer tx.Rollback() //nolint:errcheck // the commit below is what matters; a rollback after it is a no-op
	held, found, err := registeredSitting(tx, reg.GetAgentId(), seatID)
	if err != nil {
		return 0, "", err
	}
	sitting := held.sitting
	if !found {
		if _, err := writeIn(tx, ev, seatID, recordpb.EventType_EVENT_TYPE_REGISTER, ev.GetRegister(), nil, stamp); err != nil {
			return 0, "", err
		}
		// The row just written is the newest: the transaction holds the write lock.
		if err := tx.QueryRow(`SELECT "sitting_id" FROM "events" WHERE "id" = (SELECT max("id") FROM "events")`).Scan(&sitting); err != nil {
			return 0, "", err
		}
	}
	// THE DISPATCH NUMBER IS THE SITTING'S RANK, NOT A COUNT OF REGISTERS. A sitting the bracket
	// opened that the seat never registered in is still a dispatch of it, and a register that joined
	// its bracket's sitting is not a second one. The rank is stored on the opening (events.sitting).
	if err := tx.QueryRow(`SELECT "sitting" FROM "events" WHERE "id" = ?`, sitting).Scan(&dispatch); err != nil {
		return 0, "", err
	}
	if found {
		return 0, "", repeatRegister(seatID, dispatch, held, occ)
	}
	// AT THE EXIT NO PLAN FOLLOWS, SO THE BENCH'S REGISTER DOCKETS EVERY PROPOSAL NO DOCKETING HOLDS
	// (L29), in its own transaction: every exit ruling then names a docketing.
	if occ != nil && (*occ == recordpb.Occasion_OCCASION_TERMINAL || *occ == recordpb.Occasion_OCCASION_ASSEMBLE) {
		if err := docketStandingProposals(tx, filesOf(id.Run), seatID); err != nil {
			return 0, "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return 0, "", err
	}
	// THE TIER GATE FIRES AFTER THE WRITE, AND THAT ORDER IS THE POINT.
	//
	// The substitution is now a fact on the record whether or not the seat honours the refusal, so
	// `verify` and `capture` can hold the run to it even if this seat works around the error the
	// way the log footer teaches. Refusing BEFORE the write would leave the one piece of
	// evidence unrecorded in exactly the case it matters.

	// WHAT THE TWO RETURNS ARE NOW. The first was a NONCE, an opaque sitting id a seat could do
	// nothing with; it is the dispatch NUMBER, which is the thing that was actually being
	// communicated ("this is your second dispatch"). The second was the shard path a seat wrote to
	// — there is no shard, so it is the record's location.
	return dispatch, dbName, nil
}

// heldRegister is the registration a sitting already holds for an agent: its sitting, the register's
// event, the occasion it stated, and the seat's first record after it in that sitting (0 and "" where
// none follows) — the act that made the register for the seat, where the seat did not run one.
type heldRegister struct {
	sitting, event int64
	occasion       string
	nextID         int64
	nextKind       string
}

// registeredSitting is the registration this agent's earlier register as seatID holds, if it made
// one and no stop of the agent (a sitting_close naming it) is on the record since. No agent id finds
// nothing: such a register cannot be tied to a sitting.
func registeredSitting(tx *sql.Tx, agentID, seatID string) (h heldRegister, found bool, err error) {
	if agentID == "" {
		return h, false, nil
	}
	// CROSS JOIN fixes the loop order: an agent's registers (register_agent) are a handful, the
	// seat's events (events_seat) are every act it has made, and SQLite has no statistics to tell
	// the two apart.
	err = tx.QueryRow(
		`SELECT e."sitting_id", e."id", COALESCE(r."occasion", '') FROM "register" r CROSS JOIN "events" e ON e."id" = r."event_id"
		  WHERE r."agent_id" = ? AND e."seat_id" = ?
		    AND NOT EXISTS (SELECT 1 FROM "sitting_close" c WHERE c."agent_id" = r."agent_id" AND c."event_id" > e."id")
		  ORDER BY r."event_id" DESC LIMIT 1`,
		agentID, seatID).Scan(&h.sitting, &h.event, &h.occasion)
	if errors.Is(err, sql.ErrNoRows) {
		return h, false, nil
	}
	if err != nil {
		return h, false, fmt.Errorf("asking whether this agent already registered as %s: %w", seatID, err)
	}
	err = tx.QueryRow(`SELECT "id", "type" FROM "events" WHERE "seat_id" = ? AND "sitting_id" = ? AND "id" > ? ORDER BY "id" LIMIT 1`,
		seatID, h.sitting, h.event).Scan(&h.nextID, &h.nextKind)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return h, false, fmt.Errorf("asking what %s recorded after its register: %w", seatID, err)
	}
	return h, true, nil
}

// ErrAlreadyRegistered is the cause a repeated register's refusal carries where the repeat states
// nothing the record does not hold: this agent is registered as this seat in this sitting. A caller
// that wanted the registration, and not the act of registering, has it.
var ErrAlreadyRegistered = errors.New("this agent is already registered as this seat in this sitting")

// repeatRegister is the refusal of a second register in one sitting: it names the registration the
// record holds — the dispatch, the register's event, the occasion where the seat states one, and
// the seat's first record after it, which is the act that registered the seat where it ran no
// register itself — and records nothing. A repeat naming another occasion contradicts the stored
// one, and says so.
//
// THE FIRST RECORD IS NAMED BECAUSE THE SEAT CANNOT SEE IT. Measured on the #1565 smoke: four lenses
// whose first recorded act registered them ran `register` next, were refused naming only the
// dispatch, and each blamed the dispatch bracket.
func repeatRegister(seatID string, dispatch int, h heldRegister, occ *recordpb.Occasion) error {
	held := fmt.Sprintf("dispatch %d, register at event %d", dispatch, h.event)
	if h.occasion != "" {
		held += fmt.Sprintf(", occasion %q", h.occasion)
	}
	asked := ""
	if occ != nil {
		asked = recordpb.Word(*occ)
	}
	if asked != h.occasion {
		return feov.Errorf(feov.Conflict,
			"%s is already registered in this sitting (%s); a sitting is convened for one occasion, so a register naming %q is refused and records nothing",
			seatID, held, asked)
	}
	first := ""
	if h.nextID != 0 {
		first = fmt.Sprintf(" — your %s at event %d is your first record after it", h.nextKind, h.nextID)
	}
	return feov.Wrap(feov.Conflict, ErrAlreadyRegistered,
		"%s is already registered in this sitting (%s), so this register is refused and records nothing: a register is once per sitting, "+
			"and where this command takes nothing but your seat id, your first act that records makes it for you%s. "+
			"Every act you record in this sitting is already attributed to %s",
		seatID, held, first, seatID)
}

// envelope stamps the fields EVERY event carries whatever its body, in ONE place — so a second
// write path cannot come to exist that forgets one.
//
// SCHEMA_VERSION IS NOT AMONG THEM ANY MORE. It was stamped here on every event and read by
// nothing — the line reader that once gated on it went with the shard lines. What actually
// refuses a binary that cannot read a record is the event-schema epoch, compared once at setup,
// so the per-row copy was a fact restated where no one asked it.
func envelope(ev *Event, ts, seatID string, key string) {
	ev.Ts = proto.String(ts)
	ev.SeatId = proto.String(seatID)
	ev.Key = proto.String(key)
}

// singleton verbs key on seat+verb+SITTING; multi-instance verbs on their stable labels; the rest on
// a per-seat ordinal.
//
// SINGLETON MEANS ONCE PER SITTING, AND THE DUTY IS NOT THE KEY. One chair sits many times
// (plans/roundless.md §III.A.1), so a key of `red-chair:position` would make a position once per
// RUN. The ordinal below is the rank of this seat's latest sitting, stored on its opening
// (events.sitting) and read inside the writing transaction. The duty itself is asked of the
// ATTRIBUTED sitting, in requireOncePerSitting (oncepersitting.go), which is what makes the
// refusal's "this sitting" true.
//
// REGISTER IS NOT ONE, and it never really was. It sat here and then had its key overridden in
// RegisterSeat to carry the nonce, precisely because two registers for one seat are a legitimate
// re-dispatch that must not collapse into one. The override is gone with the nonce, so the
// exception is expressed where it belongs: a register is an ordinary numbered act, and a
// re-dispatched seat gets `#2`.
var singleton = map[recordpb.EventType]bool{
	recordpb.EventType_EVENT_TYPE_POSITION:   true,
	recordpb.EventType_EVENT_TYPE_VERDICT:    true,
	recordpb.EventType_EVENT_TYPE_SPOT_CHECK: true,
}

// defines is the label-keyed verbs whose label IS the identity the event brings into being — a
// gap id, a citation id, an anchor. Those are run-unique by construction (the
// tool mints them: NewID), so their key stays
// `seat:verb:label` and a second event with the same label is the SAME act whichever sitting
// records it. Every other label-keyed verb REFERENCES something that already exists — a verify
// names a source, a regrade names a gap — and there the label alone would make
// the act possible once per run; see deriveKey.
var defines = map[recordpb.EventType]bool{
	recordpb.EventType_EVENT_TYPE_MINT:   true,
	recordpb.EventType_EVENT_TYPE_CITE:   true,
	recordpb.EventType_EVENT_TYPE_ANCHOR: true,
}

// numbered is the types whose every write is a new act even where the body carries a label, so they
// key on the per-seat ordinal. A stale refusal names its gap, and a seat refused twice on one gap in
// one sitting — a change landed after the first refusal — is shown two different sets of changes:
// keyed on the gap, the second would be refused as a retry of the first and the read point would
// stop at the first. A tombstone names its gap too, and a place, an end and a place again on one gap
// in one sitting are three acts. A docketing names its gap as well, and is the tool's row as the plan
// is: two docketings on one gap written in one sitting — one ruled, and the gap docketed again — are
// two rows, so it keys on the writer's ordinal as the plan does.
var numbered = map[recordpb.EventType]bool{
	recordpb.EventType_EVENT_TYPE_STALE:     true,
	recordpb.EventType_EVENT_TYPE_TOMBSTONE: true,
	recordpb.EventType_EVENT_TYPE_DOCKETING: true,
}

// keyFields IS THE IDEMPOTENCY CONTRACT, in priority order, and it goes stale silently: a field
// no writer sets any more simply never matches, and the ordinal fallback then records a second
// event where the first should have been updated in place. `reference` was on this list after the
// verify verbs stopped writing it, so re-verifying one source counted as two.
//
// It is matched against the BODY'S OWN FIELD NAMES rather than against a per-type switch, so the
// list stays the single statement of the rule: a body carrying two of these names takes the one
// earlier here. A name the schema no
// longer has is skipped — which is the same silent staleness the paragraph above warns about, and
// the reason a name is only ever REMOVED from this list deliberately.
//
// `url` IS NOT ON IT. A reading of a source the lens found carries no anchor and takes the ordinal
// key, because its identity is TWO fields — its source and its sentence — and one sentence may be
// read against several sources in a sitting, one source against several sentences.
// requireNotARetriedReading holds it to one reading per (url, sentence) per sitting and names the
// stored reading when it refuses.
var keyFields = []protoreflect.Name{"gap_id", "label", "id", "anchor"}

// deriveKey builds the idempotency key, and its ordinal arm COUNTS INSIDE THE WRITING
// TRANSACTION.
//
// That arm used to walk the seat's own shard, which was correct only because one seat owned one
// file. Counting in Go from a list read earlier is a read-then-write with a gap in it; counting in
// the transaction that does the insert has no gap. The uniqueness of the result is no longer a
// property of the counting either way — `events.key` carries a UNIQUE index, so a duplicate key is
// refused rather than silently written twice.
func deriveKey(tx *sql.Tx, seatID string, typ recordpb.EventType, body proto.Message) (string, error) {
	slug := recordpb.Word(typ)
	// IT ASKS THE RECORD WHICH SITTING, IT DOES NOT WORK IT OUT. The rank of the seat's latest
	// sitting is stored on its opening (events.sitting), stamped at the write; a seat that has never
	// sat is on sitting 0. Counting registers here left a seat woken with nothing to do (#1089) on
	// sitting 0 for every sitting it ever had, so a singleton act in its second sitting keyed
	// identically to its first and was refused as a duplicate.
	_, sitting, err := recordsql.LatestSitting(tx, seatID)
	if err != nil {
		return "", fmt.Errorf("counting %s's sittings for its key: %w", seatID, err)
	}
	if singleton[typ] {
		key := fmt.Sprintf("%s:%s:#%d", seatID, slug, sitting)
		// A SPOT-CHECK NAMING AN AREA IS KEYED ON IT TOO: a sitting holds one for each (onceInASitting).
		if sc, ok := body.(*recordpb.SpotCheck); ok && len(sc.GetAreas()) > 0 {
			key += ":" + strings.Join(sc.GetAreas(), ",")
		}
		return key, nil
	}
	if v := keyLabel(body); v != "" && !numbered[typ] {
		if defines[typ] {
			return seatID + ":" + slug + ":" + v, nil
		}
		// A REFERENCING LABEL KEY CARRIES THE SITTING. It never had to: `red-lens-r2-L1:verify:c-ea33`
		// was scoped to round 2 by the seat id, so the same lens re-verifying the same citation in
		// round 3 was a different seat and a different key. Roundless (plans/roundless.md §III.A.1)
		// it is one seat, and `red-lens-evidence:verify:c-ea33` would have made a citation verifiable
		// once per RUN — 53 of the quadratic-formula run's re-verifications refused at migration, and
		// the same refusal waiting for the first live lens that sat twice. Within a sitting the label
		// still dedups a crash-retry to one event; across sittings a re-verification is a new act.
		//
		// THE BENCH'S APPLICATIONS OF TWO RULINGS ON ONE GAP ARE TWO ACTS, in one sitting as in two: each
		// is keyed on the gap about it that it answers as well.
		if seatclass.RoleOfSeat(seatID) == "bench" {
			if g := gapAnswers(body); g != "" {
				v += ":" + g
			}
		}
		return fmt.Sprintf("%s:%s:#%d:%s", seatID, slug, sitting, v), nil
	}
	var prior int
	// SCOPED TO THE SEAT, NOT TO A SITTING. It was `seat_id AND nonce AND type`, which restarted the
	// count on every re-dispatch while `events.key` carries a GLOBAL unique index — so a
	// re-registered seat's first act collided with its own earlier one and was refused outright.
	if err := tx.QueryRow(`SELECT count(*) FROM "events" WHERE "seat_id" = ? AND "type" = ?`,
		seatID, slug).Scan(&prior); err != nil {
		return "", fmt.Errorf("counting this seat's %s events: %w", slug, err)
	}
	return fmt.Sprintf("%s:%s:#%d", seatID, slug, prior+1), nil
}

// keyLabel is the first non-empty keyFields value this body carries, or "".
func keyLabel(body proto.Message) string {
	if body == nil {
		return ""
	}
	m := body.ProtoReflect()
	fds := m.Descriptor().Fields()
	for _, name := range keyFields {
		fd := fds.ByName(name)
		if fd == nil || fd.Kind() != protoreflect.StringKind || fd.IsList() {
			continue
		}
		if v := m.Get(fd).String(); v != "" {
			return v
		}
	}
	return ""
}

// Now is the clock every live event is stamped from; the replay writer stamps each act with the time
// its caller hands it (replaywriter.go). It is a variable so the golden harness
// can pin it: a raw wall-clock in a recorded artifact makes every golden
// non-reproducible, which is the machine-dependence that has already bitten this repo
// twice (a developer's home directory baked into goldens, and a live-run marker leaking
// into the difftest harness).
var Now = func() time.Time { return time.Now().UTC() }

// stamp formats an event time at NANOSECOND precision.
//
// It was milliseconds, justified as "seats act on a scale of seconds, and a fixed width
// keeps the shard lines readable". That reasoning is for a field a human reads. This field
// is the ORDERING KEY, and the cost of a coarse one is not readability.
//
// When two events share a stamp the sort falls through to (SeatID, Seq) — and ordering by
// seat name is the exact defect that silently dropped the bench's closures, because
// "judge" sorts before "red-merge-r1" and every ruling replayed before the mint it
// referenced. A millisecond clock reintroduces that defect for any two events inside the
// same tick, which under a fast seat or a test is most of them. The test harness had been
// papering over it by ranking positions instead of instants; the ties were real.
//
// Nanoseconds do not make ordering PERFECT across processes — wall clocks can skew or step
// backwards, which is why (SeatID, Seq) remains the tiebreak — but they take ties from
// routine to vanishing. The principled alternative is a logical clock (a per-run counter
// under the append lock), which needs no wall clock at all; noted in
// plans/tool-is-the-contract.md rather than built here, because a monotonic COUNTER is a
// schema change and this is one line.
//
// Fixed width is preserved, so lexicographic order is still time order.
func stamp() string { return Now().UTC().Format(stampLayout) }

// Stamp is stamp, for a test that lands another seat's act on that seat's own connection: the act
// carries the stamp its write path would give it.
func Stamp() string { return stamp() }

const stampLayout = "2006-01-02T15:04:05.000000000Z"

// ParseStamp reads an event's TS back as a time.
//
// Exported so a reader does not have to know the layout. That is the point: a caller that
// re-declares the format string has forked the schema, and the fork is invisible until a stamp
// changes width and one side starts failing to parse while the other keeps writing. The error is
// returned rather than swallowed to a zero time for the same reason — a caller that cannot tell
// "unparseable" from "the epoch" will report the epoch.
func ParseStamp(ts string) (time.Time, error) {
	return time.Parse(stampLayout, strings.TrimSpace(ts))
}

// Append writes ONE typed body as an event, in a transaction of its own. The body IS the type —
// there is no type argument to disagree with it, which is the pair recordpb.SetBody exists to
// retire.
//
// A NIL BODY IS NOT AN EMPTY ONE. The old signature substituted an empty Payload for a nil one, so
// a caller that built nothing wrote a well-formed event carrying nothing and was told it succeeded.
// SetBody refuses it by name instead: every EventType names a body message, so "no body" is not a
// state an event can be in.
//
// GUARDS ARE THE VERB'S OWN CHECKS, asked of the record the event lands on (Guard): each runs inside
// the write's transaction, in order, before validation, and may fill the body's derived fields.
func Append(id Identity, body proto.Message, guards ...Guard) (*Event, error) {
	return appendOwn(id, []proto.Message{body}, guards)
}

// AppendPlaced writes act and the Anchor that places its marker — anchorID's, at loc — in ONE
// transaction, the guards asked first; an act with no anchorID or no loc places nothing and is
// written alone.
//
// ONE TRANSACTION BECAUSE THE PAIR IS ONE ACT. Written as two, another seat's edit could commit
// between them and take the quoted text out of the report, and the Anchor then names a location
// replay cannot place: every render of the report fails from that write on (#1252). The placement
// guard a verb passes reads the report this Anchor lands on.
func AppendPlaced(id Identity, act proto.Message, anchorID, loc string, guards ...Guard) (*Event, error) {
	evs, err := appendBodies(id, PlacedActs(act, anchorID, loc, guards...))
	if len(evs) == 0 {
		return nil, err
	}
	return evs[0], err
}

// PlacedActs is AppendPlaced's write as acts: act with its guards, then the Anchor placing
// anchorID's marker at loc where both are given.
func PlacedActs(act proto.Message, anchorID, loc string, guards ...Guard) []Act {
	acts := []Act{{Body: act, Guards: guards}}
	if anchorID != "" && strings.TrimSpace(loc) != "" {
		acts = append(acts, Act{Body: &recordpb.Anchor{Id: proto.String(anchorID), Location: proto.String(loc)}})
	}
	return acts
}

// appendOwn writes bodies, in order, in one transaction of its own, the guards asked with the first:
// each body is one appendAct over the same transaction. It returns the first body's event.
func appendOwn(id Identity, bodies []proto.Message, guards []Guard) (*Event, error) {
	acts := make([]Act, len(bodies))
	for i, b := range bodies {
		acts[i] = Act{Body: b}
	}
	if len(acts) > 0 {
		acts[0].Guards = guards
	}
	evs, err := appendBodies(id, acts)
	if len(evs) == 0 {
		return nil, err
	}
	return evs[0], err
}

// Act is one body of a multi-act write and the guards asked with it, against the record that body
// lands on.
type Act struct {
	Body   proto.Message
	Guards []Guard
}

// AppendActs writes acts, in order, in ONE transaction of its own, each with its own guards: an
// answer to a proposed act and the act it applies are one write, so a refusal of either leaves the
// motion standing and nothing written. It returns every event written.
func AppendActs(id Identity, acts ...Act) ([]*Event, error) { return appendBodies(id, acts) }

// appendBodies is AppendActs; on a refusal it returns the events written before it (rolled back)
// and the refused body's.
func appendBodies(id Identity, acts []Act) ([]*Event, error) {
	var tx *recordsql.Tx
	defer func() {
		if tx != nil {
			_ = tx.Rollback()
		}
	}()
	begin := func() (*recordsql.Tx, error) {
		if tx != nil {
			return tx, nil
		}
		db, err := openRun(id.Run)
		if err != nil {
			return nil, err
		}
		WriteBegins()
		tx, err = recordsql.BeginWrite(db)
		return tx, err
	}
	var out []*Event
	for _, a := range acts {
		ev, _, err := appendAct(id, a.Body, begin, a.Guards, liveWrite)
		out = append(out, ev)
		if err != nil {
			return out, err
		}
	}
	// WHAT THE ACTS LEAVE, asked of the record with every act of the transaction on it — a mint with
	// the anchor that places it, an edit with the report it leaves: each verb's landed guards
	// (CheckLanded), the freeze's road arm among them. A refusal rolls the whole transaction back.
	w := writeView{q: tx, files: filesOf(id.Run)}
	if err := requireRulingBeside(w.q, id.SeatID, acts); err != nil {
		return out, err
	}
	for i, a := range acts {
		if err := landedAt(w, a.Guards); err != nil {
			return out[:i+1], err
		}
	}
	return out, tx.Commit()
}

// writeMode is what a writer brings to an act besides the act: the stamp the event carries, read
// under the write lock, and whether the act is judged (judgeAct). Every writer runs the shape check
// (validate); only the live write judges the act.
type writeMode struct {
	stamp func() string // the event's time
	judge bool          // the act judgements run: every writer but the replay (replaywriter.go)
}

// liveWrite is every writer's mode but the replay's: stamped from Now, and the act judged.
var liveWrite = writeMode{stamp: stamp, judge: true}

// appendAct is one act's write, whoever holds the transaction, and the id the act took (writeIn): the checks every act passes, then
// the write itself inside the transaction begin hands it — the verb's guards (Guard) first, against
// that transaction, then validation, the act judgements where mode judges, the key and the insert.
// Append's begin opens the record and a transaction of its own; a Replay's hands over the replay's
// (replaywriter.go). appendAct neither commits nor rolls back — a refusal it returns leaves its
// caller to undo what the act wrote.
//
// begin is called only once the checks before it have passed, so a refused act opens nothing, and
// a write that names no run is refused by name before any handle is asked for.
func appendAct(id Identity, body proto.Message, begin func() (*recordsql.Tx, error), guards []Guard, mode writeMode) (*Event, int64, error) {
	run, seatID := id.Run, id.SeatID
	// THE GUARD RegisterSeat HAS AND Append DID NOT. A write into an unresolved run is the one
	// failure this package is least able to report afterwards: it succeeds, and the events are
	// somewhere nobody reads.
	if !run.Valid() {
		return nil, 0, feov.Errorf(feov.MissingField,
			"this write names no run — pass --run <runDir>, or run inside a dispatch that injects it. "+
				"A write with no run has no board to land on, and it is the one failure this tool cannot report after the fact")
	}
	// A CAPTURED RUN TAKES NOTHING (captured.go), asked before anything is opened.
	if err := requireRunNotCaptured(run); err != nil {
		return nil, 0, err
	}
	ev := &Event{}
	typ, err := recordpb.SetBody(ev, body)
	if err != nil {
		return nil, 0, err
	}
	tx, err := begin()
	if err != nil {
		return nil, 0, err
	}
	files := filesOf(run)
	// THE RECORD'S OWN REFUSAL OF A SEAT ACT COMES BEFORE THE VERB'S GUARDS (outcomeclosed.go): an
	// act after the outcome is told the run ended, not what a guard finds wrong with it. writeIn asks
	// it again, which costs one query and keeps it first for the writers that hold no guards.
	if err := requireSeatMayWriteAt(tx, seatID, typ, body); err != nil {
		return ev, 0, err
	}
	if err := guardsAt(writeView{q: tx, files: files}, guards, false); err != nil {
		return ev, 0, err
	}
	// THE CHECKS, THE KEY AND THE INSERT ARE ONE TRANSACTION. The shard version read the file,
	// counted the lines and appended — two steps with a gap, held together only by one seat owning
	// one file. Validation asks the same transaction (writeView), so what it admits is the record the
	// event lands on.
	actID, err := writeIn(tx.Tx, ev, seatID, typ, body, func(*sql.Tx) error {
		w := writeView{q: tx, files: files}
		if err := validate(w, seatID, typ, body); err != nil {
			return err
		}
		if mode.judge {
			if err := requireClosingsOnlySitting(w, seatID, typ); err != nil {
				return err
			}
			if err := judgeAct(w, seatID, body); err != nil {
				return err
			}
		}
		return guardsAt(w, guards, true)
	}, mode.stamp)
	if err != nil {
		return ev, 0, err
	}
	return ev, actID, nil
}

// WriteBegins runs as a write is about to open its transaction, holding nothing. It does nothing;
// a test sets it to commit another seat's act at that instant, on that seat's own connection — the
// moment a check made before the transaction is overtaken, and one made inside it is not.
//
// It is a variable a test sets, as Now is, and exported because a verb's guards (Guard) are the
// verb's code: they are tested from the verb's own package, through runtest.Overtaken.
var WriteBegins = func() {}

// writeIn is one event's write inside a transaction the caller holds and commits: the check, the key,
// the once-per-sitting and answered-once duties, and the insert, stamped by at under the write lock.
// Append's act and RegisterSeat each hold a transaction of their own; `dispatch next` writes several
// acts through it in one transaction (DispatchNext), and a migration's Replay every act of a run,
// each inside a savepoint of the replay's one transaction (replaywriter.go).
//
// # The one read that is left, and why
//
// It used to make TWO queries before the insert: the seat's event count (for `seq`) and its
// per-type count (for the idempotency key's ordinal). `seq` is gone — nothing read it — so only
// the key's ordinal remains, and that is genuinely read: the key names the act in the artifact a
// seat reads back, and `#3` has to know what came before it.
//
// A read followed by a write in one transaction is exactly the deferred-BEGIN upgrade SQLite
// refuses to apply busy_timeout to, which is why the DSN takes the write lock at BEGIN. Measured
// before that: 8 concurrent seat processes lost about half their acts to SQLITE_BUSY.
//
// check, when set, is the write's validation, run first inside the transaction: a refusal it
// returns rolls the transaction back with nothing written.
func writeIn(tx *sql.Tx, ev *Event, seatID string, typ recordpb.EventType, body proto.Message, check func(*sql.Tx) error, at func() string) (int64, error) {
	// A RUN WITH AN OUTCOME IS CLOSED TO SEAT ACTS, AND ITS OUTCOME IS THE ASSEMBLY SITTING'S
	// (outcomeclosed.go), asked FIRST: an act after the outcome is told the run ended, not what else
	// is wrong with it. appendAct asks it before its guards as well; this covers every other writer
	// (RegisterSeat, DispatchNext, a migration's Replay).
	if err := requireSeatMayWriteAt(tx, seatID, typ, body); err != nil {
		return 0, err
	}
	if check != nil {
		if err := check(tx); err != nil {
			return 0, err
		}
	}
	key, err := deriveKey(tx, seatID, typ, body)
	if err != nil {
		return 0, err
	}
	// THE ONCE-PER-SITTING DUTY IS ASKED HERE, NOT LEFT TO THE KEY. The key carries the seat's
	// stored sitting count, so a repair's act shares the ordinal of the sitting it repairs and
	// would collide only as a raw key error; this asks which SITTING the act is attributed to
	// (oncepersitting.go). It runs before the insert and inside the same transaction, which holds
	// the write lock from its BEGIN.
	if err := requireOncePerSitting(tx, seatID, typ, body); err != nil {
		return 0, err
	}
	// A MOTION IS ANSWERED ONCE, asked here for the same reason: under the lock, so two rulings
	// racing each other resolve to one answer and one refusal (motion.go).
	if err := requireUnanswered(tx, seatID, body); err != nil {
		return 0, err
	}
	envelope(ev, at(), seatID, key)
	actID, err := recordsql.InsertTx(tx, ev)
	if err != nil {
		// A KEY COLLISION IS A SEAT REPEATING A LABELLED ACT, and the raw constraint text teaches
		// nothing about that. The shard record met this by DEDUPING — two events with one key, one
		// of them silently discarded on read — so a seat that filed the same row twice never
		// learned that only one survived. Refusing is the better answer and it has to say what was
		// refused. A SINGLETON NEVER ARRIVES HERE: equal keys mean one stored-sitting count, so
		// both acts are attributed to one sitting and the duty above has already refused the
		// second.
		if isDuplicateKey(err) {
			// THE TAIL NAMES THE ACT THAT ANSWERS THE FIRST, read from the one table that holds it
			// (supersede.go). A generic "say so in the act that supersedes it" names an act that, for
			// a regrade, does not exist this sitting, and sending a seat to it is
			// what moved clean text into a log. Where the table holds no row — a key the tool
			// minted, which only a retried write lands on twice — the refusal ends without one.
			tail := ""
			if a := SupersedingAnswer(seatID, typ, body); a != "" {
				tail = " " + a
			}
			return 0, feov.Errorf(feov.Validation,
				"%s has already recorded a %s on %q this sitting — the record keeps your first one "+
					"rather than quietly replacing it (a retried write lands on the same key on purpose).%s",
				seatID, recordpb.Word(typ), keyLabel(body), tail)
		}
		return 0, err
	}
	// THE TOMBSTONES THE ACT OWES, written in its transaction, under its identity and stamp, right
	// after it (tombstone.go): every writer shares this line, the replay's included.
	if err := writeTombstones(tx, ev, seatID, body, at); err != nil {
		return 0, err
	}
	return actID, nil
}

// validate mirrors the oracle's append-time checks: anchors, the gap class's
// enum check, and the requirements no schema can express. Error strings are matched verbatim — seats read
// them, and the golden suite compares them.
//
// IT SWITCHES ON THE BODY, NOT ON A TYPE STRING. The type and the fields are one fact now, so an
// arm cannot go stale against the value it reads: a `close` arm that reaches for a Mint field does
// not compile, where the map-shaped version returned "" and validated nothing.
//
// WHAT LEFT THIS FUNCTION AND WHY IS ON THE SCHEMA. The grade loop
// (`record: mint.severity=… not in grade enum`) policed four payload keys that are now `Grade`
// fields; a non-grade cannot be represented, so the loop had nothing left to refuse. The same is
// true of the closure_class near-miss (`closed-with-regression`), the motion subject's enumerated
// filing fields, and the ruling vocabulary — each is now a closed enum or a oneof case. Where the
// schema replaced a VALUE check with a STRUCTURAL one, the structural check is made here rather
// than assumed: see the filing/ruling arms below.
//
// W IS THE WRITING TRANSACTION AND THE RUN'S FILES (writeView), and every question below is asked of
// it: a check another seat's commit could falsify is a check of the record the event lands on only
// when it is asked under the write lock the insert holds.
func validate(w writeView, seatID string, typ recordpb.EventType, body proto.Message) error {
	q := w.q
	// THE UNCONDITIONAL REQUIREMENTS COME FROM THE FIELDS THEMSELVES, once, before any verb's own
	// rules run. What stays below is everything an annotation CANNOT say: requirements that depend
	// on another field's value, references that must resolve against the record, and the closed
	// sets keyed on (subject, key) that no single field owns.
	//
	// The split is the one required.go always stated and could not enforce — "ONLY UNCONDITIONAL
	// REQUIREMENTS BELONG HERE" — and the reason it could not is that it was a list somewhere else.
	//
	// TEN GUARDS BELOW WERE DELETED FOR RESTATING THIS ONE, and they could never run: an empty
	// `problem`, `gap_id`, `text`, `basis`, `opinion`, `statement`, `prose`, `claim` or
	// `rationale` is refused HERE, above, with the annotation's own words. The copies read as
	// live — present, commented, explaining themselves — and one of them named `--claim` where
	// the annotation declares the flag `--quote`, so the unreachable copy was also the wrong one.
	//
	// The dangerous variant is the eleventh, which was NOT a restatement: `close` exempts a carry
	// from the closure argument, and `prose` was annotated required anyway, so the exemption was
	// refused before it could run and `chair carry --id R2-3 --carried-from 2` — the invocation
	// its own help documents — was rejected. That annotation is conditional now, like Inquiry.question.
	// The lesson is the ordering: anything an annotation makes UNCONDITIONAL is decided before a
	// single line here executes, so a `required` marking silently deletes every exemption below.
	//
	// WHICH IS WHY A MINT'S CLASS MATERIAL IS STAMPED FIRST. The field is required and the tool is
	// its only writer, so the required-field walk would otherwise ask the seat for a value it may
	// not supply; stamped here, every caller of validation gets the same stamp and the same refusal
	// of a seat-supplied value.
	if m, ok := body.(*recordpb.Mint); ok {
		if err := stampClassMaterial(m); err != nil {
			return err
		}
	}
	// ORDER IS THE MESSAGE. A ruling's motion is established FIRST — that it exists and was filed
	// under the subject this act names — because every later refusal is phrased in terms of it: a
	// bench typing `motion docket rule` at a petition should be told it named the wrong subject,
	// not that a docket ruling needs --settled, which is true, irrelevant, and sends it to the wrong
	// fix. With no id there is no motion to establish, and the required-field walk below names the
	// missing --id in the annotation's words.
	switch b := body.(type) {
	case *recordpb.MotionRule:
		// A BENCH RULING OF A DOCKETING WITH NO PROPOSAL NAMES NO MOTION: it answers the docketing
		// (requireDocketAnswer). Every other ruling names the motion it answers.
		if b.GetMotionId() != "" || b.GetDocket().GetDocketingId() == "" {
			if err := requireSubjectMatches(q, b.Subject(), b.GetMotionId()); err != nil {
				return err
			}
		}
		// A docketing or motion already ruled is told so before any other refusal: no field would let
		// a second ruling stand (requireUnanswered asks it again under the write lock). A ruling
		// stands on the parties' statements on the record, not on report text delivered to the
		// bench, so the delivered-text rule asks nothing of it.
		if err := requireUnanswered(q, seatID, b); err != nil {
			return err
		}
	}
	if err := recordpb.CheckRequired(body); err != nil {
		return err
	}
	if err := requireAuthorAccept(q, seatID, body); err != nil {
		return err
	}
	switch b := body.(type) {
	case *recordpb.Anchor:
		// An Anchor places one marker, of any kind, at its quote's end, or at the end of the sentence
		// another anchor's token sits in (sentence_of, a reading's gap). It keys on `id` via
		// deriveKey, so a retry writes one event rather than a second marker.
		// An id no anchor kind claims spells no token a reader recognises, so its gap would read `gone`
		// beside a stray comment in the report: the empty id and every such id are refused here.
		if anchor.Kind(b.GetId()) == "" {
			return fmt.Errorf("anchor requires id — the id of the citation, computation or gap whose marker this places; %q is none of them", b.GetId())
		}
		if (b.GetLocation() == "") == (b.GetSentenceOf() == "") {
			return fmt.Errorf("anchor requires location or sentence_of, not both (the quote the marker sits at the end of, or the anchor whose sentence it ends)")
		}
	case *recordpb.Mint:
		// The one-gap-per-class rule, the report-voice refusal and an --about anchor out of the report —
		// retired, or cut with its sentence — judge
		// what a seat may mint next, and run on the live write alone (judgeAct); the minting seat's
		// place on the roster is asked of every writer.
		if err := mintShape(q, b); err != nil {
			return err
		}
		if err := requireMinterOnRoster(seatID); err != nil {
			return err
		}
		if err := requireAboutGap(q, seatID, b); err != nil {
			return err
		}
	case *recordpb.Computation:
		// A COMPUTATION NAMES ITS BUNDLE AND ITS COMMAND. The sha is the bundle's address in the store
		// and the key every re-run and verdict joins on, and argv is what a re-run executes; a
		// computation without either can never be re-run or judged, so the lens that owns computations
		// would owe it a check no act can record (lensOwesOf). `compute` derives both; a write that
		// carries none is refused rather than held as an undischargeable debt.
		if b.GetBundleSha() == "" || len(b.GetArgv()) == 0 {
			return fmt.Errorf("computation %s names no bundle or no command: bundle_sha and argv are what `compute` derives from the program it ran, and a computation without them can never be re-run or judged", b.GetComputationId())
		}
		// The same key rule as blue_edit's --answers: a computation may name the gap it settles,
		// and a dangling reference is refused HERE rather than accepted and dropped at
		// replay. It is optional — a computation can back a claim nobody challenged — but a
		// `computation` gap can be closed ONLY by one that names it (see `lens close`).
		if err := requireAnswersChange(q, seatID, b); err != nil {
			return err
		}
		// That the citation is still live is the act's to answer (judgeAct): an archived computation
		// citing a citation retired or cut since replays as it was made.
		if err := requireCitation(q, b.GetCites(), "--cites", ComputeCitesAdvice); err != nil {
			return err
		}
	case *recordpb.Reproduce:
		if err := validateReproduce(q, b); err != nil {
			return err
		}
		if err := requireNotARepeatFailedCheck(q, seatID, b.GetComputationId(), b.GetSoundness() == recordpb.Soundness_SOUNDNESS_UNSOUND); err != nil {
			return err
		}
	case *recordpb.BlueEdit:
		// PROVENANCE IS A KEY, NOT A CONVENTION.
		//
		// --answers names the gap this edit responds to, and it is checked against the board
		// like every other reference in this file (refs.go: twelve of twelve were once
		// unchecked, and a dangling reference is ACCEPTED here and DROPPED at replay).
		if err := requireAnswersChange(q, seatID, b); err != nil {
			return err
		}
		// And the convention it replaces is REFUSED, not merely deprecated. Measured on the
		// 2026-08-04 smoke: 19 of 26 edits opened --reason with the gap id ("R1-5: Quantify
		// confidence…") and 7 did not, so the link existed 73% of the time — reliable enough
		// to look like a key and not reliable enough to be one. Every #267 measurement joins
		// `required_fix` to the change blue actually made; a 73% join silently drops the
		// quarter of the data most likely to be the interesting quarter.
		//
		// Only a gap the board actually knows triggers this, and only one whose subject the edit
		// changes: an edit whose reason names a gap it repairs a sibling of answers none, and says so
		// in its argument (§III.B1, lead ruling 2026-11-28 on #267).
		if b.GetAnswers() == "" {
			g, err := ReasonNamedAnswer(q, b)
			if err != nil {
				return err
			}
			if g != "" {
				return fmt.Errorf("--reason names gap %s, whose subject this edit changes, but --answers is empty — say it with --answers %s so the edit joins to the fix red asked for; --reason is the argument, not the key", g, g)
			}
		}
	case *recordpb.Declare:
		if err := requireGaps(q, b.GetGapIds(), "--"+flags.IDs); err != nil {
			return err
		}
	case *recordpb.Close:
		if b.CarriedFrom == nil {
			if err := requireOriginator(q, b.GetGapId(), seatID, "close"); err != nil {
				return err
			}
			// A CLOSE STANDS ON THE TEXT DELIVERED TO THE LENS: its sitting's delivery, and no change
			// to the gap's sentence since — a gap whose sentence a cut took, its marker with it,
			// included, its passage being the cut that did it.
			if err := DeliveredTextRefusal(q, seatID, b); err != nil {
				return err
			}
		}
		if err := requireClosureAnchors(q, b.GetGapId(), b.GetAnchors(), "--"+flags.Anchor); err != nil {
			return err
		}
		ids, err := allGapIDs(q)
		if err != nil {
			return err
		}
		if !ids[b.GetGapId()] {
			return fmt.Errorf("--id names gap %s, which no mint event created", b.GetGapId())
		}
		anchored := b.GetAnchorSeat() != "" && b.GetAnchorTool() != "" && b.GetAnchorTarget() != ""
		// PRESENCE, NOT EMPTINESS, on carried_from throughout this arm. It is a CLAIM about an earlier closure,
		// and `--carried-from ""` is a claim made badly rather than a claim not made — the old
		// `p.Has` asked exactly that and the check below is what stops it laundering an
		// unverified closure past the anchor requirement.
		if !anchored && b.CarriedFrom == nil {
			return fmt.Errorf("requires the verification triple (--verified-by --verified-with --verified-against) — an unverified closure is unauditable (E0.5a). A closure an earlier sitting already made is restated by the chair's `carry --carried-from <epoch>`, not closed again")
		}
		// --carried-from CLAIMS AN EARLIER CLOSURE, so it is checked like one.
		//
		// It was presence-only: any value at all satisfied it, and satisfying it skips
		// the anchor. That made it a laundering path — a fresh, unverified closure
		// wearing a carry's clothes, counted as closed by every projection and by
		// anchored_closures_pct. The help offers it right where a seat that cannot
		// produce an anchor will read it, which is precisely the seat that should not
		// have an easy way out.
		//
		// A CARRY RESTATES AN EARLIER CLOSURE. If no earlier closure of this gap exists,
		// the claim is false. Checked as every reference is.
		//
		// The run used it zero times out of nine closures, so this costs nothing today.
		// It is here for the cheaper tier, where an anchor is exactly the work a seat
		// under pressure would rather skip.
		if !anchored && b.CarriedFrom != nil {
			prior, err := priorClosureEpochs(q, b.GetGapId())
			if err != nil {
				return err
			}
			if len(prior) == 0 {
				return fmt.Errorf("--carried-from says gap %s was closed in an earlier sitting, but no closure of it exists in the record — a carry RESTATES an earlier closure, so a first closure must go through the lens's `close` with --verified-by/--verified-with/--verified-against, which asks the gap's live-answer demand: %s", b.GetGapId(), recordpb.DemandClause)
			}
			// THE EPOCH IS PART OF THE CLAIM. Any value passed once some closure existed, so a carry
			// naming the wrong sitting was recorded as the seat's statement of where the closure
			// came from.
			if n, err := strconv.Atoi(b.GetCarriedFrom()); err != nil || !slices.Contains(prior, n) {
				return feov.Errorf(feov.Validation, "--carried-from %q names no closure of gap %s: the record closed it in epoch %s. A carry restates one of those closures, by its epoch",
					b.GetCarriedFrom(), b.GetGapId(), joinInts(prior))
			}
		}
		// A FRESH close of a closed gap double-counts closure history (see replay.go on
		// ClosedByBench). A --carried-from close is exempt: restating an earlier closure is
		// exactly what it means, and it is separately checked against a real prior closure below.
		if b.CarriedFrom == nil {
			if err := requireOpenGap(q, b.GetGapId(), "--id",
				"closing it twice double-counts closure history; the chair's `carry --carried-from <epoch>` RESTATES an earlier closure"); err != nil {
				return err
			}
		}
		// NO NEAR-MISS CAN BE REPRESENTED HERE: `ClosureClass` is a closed enum, so the refusal of
		// one moves to wherever a seat's word is resolved to a value (recordpb.BySpelling, and the enum refusal's near-miss
		// sentence through recordpb.SameWord), and that resolution is the CLI's parse, not this
		// write path.
		// A closure is a claim, and the claim's substance is its argument: what was verified and
		// why it holds. Checked after the verification triple so the more specific refusal (an
		// unauditable closure) leads when both are absent, and EXEMPT for a carry — a carry
		// restates an earlier closure that already stated its reason, so demanding a fresh one
		// would be asking the same argument twice.
		if b.CarriedFrom == nil && b.GetProse() == "" {
			return fmt.Errorf("requires --reason (the closure's argument — what was verified and why it holds; the report renders it and the re-audit reads it)")
		}
	case *recordpb.Closing:
		// `dispute` and `dispute-respond` were in this arm until #344. Their checks did not
		// disappear with them — they moved to the motion verbs, which is where the gap
		// reference, the open-gap requirement and the prose requirement now live.
		// PRESENCE FIRST, THEN RESOLVABILITY. requireGap returns nil on an empty id — an
		// ABSENT reference is not a DANGLING one, and that is right for the check it makes —
		// so absence needs its own. Without it a bare `closing` files an argument about nothing.
		if b.GetGapId() == "" {
			return fmt.Errorf("requires --id (the gap this is about; an argument naming no gap cannot be audited against anything)")
		}
		if err := requireGap(q, b.GetGapId(), "--id"); err != nil {
			return err
		}
		if err := ClosingRefusal(q, seatID, b); err != nil {
			return err
		}
	// A DUTY DISCHARGED BY NOTHING IS THE DUTY'S OWN DEFEAT.
	//
	// None of these required anything, so the bare verb recorded an event with empty text and
	// returned success — and two of them GATE THE SITTING. Measured: two of blue's
	// free-text verbs, run with no flags, took a seat from two outstanding duties to `complete: true`,
	// and the friction projection then read `total: 1, attested: 0` with `text: ""`. A channel
	// reporting one entry that says nothing is worse than a channel reporting none, because the
	// count is what an audit reads.
	//
	// This class was found once already and fixed at ONE instance: `lens verify` required no
	// flag at all, and the note in RequiredFields records it ("A VERIFICATION OF NOTHING WAS
	// RECORDABLE"). The siblings were never swept. They are swept here.
	//
	// `spot-check` is deliberately NOT in this arm. Its bare form is a documented decision with
	// a test pinning it, and its --reason says why it named nothing.
	case *recordpb.Log:
		if b.GetText() == "" {
			return fmt.Errorf("a log entry requires --reason. Every entry asserts a problem, and an entry with no sentence is silence with an event attached — say what you hit")
		}
		// A TOOL-ONLY WORD MUST CARRY THE TOOL AS ITS SOURCE (#782).
		//
		// This is the invariant, and it is here rather than in the CLI because the CLI's own
		// enum set now excludes `estoppel` — so a check up there could never fire and would be
		// a guard that reads as one without being one. Stated over (type, source) it holds for
		// EVERY writer: the tool's estoppel write passes, and anything claiming a tool-written
		// word under a seat's name is refused whatever path built it.
		//
		// `seat_may_file` is read off the schema, so a second tool-written word added later is
		// covered by annotating the value — and the schema already refuses a facet declared on
		// some of an enum's values and not others, so it cannot be added without an answer.
		if lt := b.GetType(); lt != recordpb.LogType_LOG_TYPE_UNSPECIFIED {
			may, declared, ferr := recordpb.SeatMayFile(lt)
			if ferr != nil {
				return ferr
			}
			if declared && !may && b.GetSource() != recordpb.LogSource_LOG_SOURCE_TOOL {
				return fmt.Errorf("a `%s` log entry is the TOOL's own record of what it "+
					"refused, so it cannot be filed under a seat's name — an entry claiming one "+
					"would be a refusal that never happened, and the operator triage channel "+
					"filters on this type", recordpb.Word(lt))
			}
		}
	case *recordpb.Position:
		if err := PositionRefusal(seatID); err != nil {
			return err
		}
		if b.GetText() == "" {
			return fmt.Errorf("requires --reason (an empty %s is a duty discharged by nothing, and it counts as discharged)", "position")
		}
		if err := requireNoRepeatedPosition(w, seatID); err != nil {
			return err
		}
	case *recordpb.Regrade:
		// THE MINTER REGRADES; THE BENCH'S REGRADE IS THE TOOL'S (benchgrade.go): the statement a
		// ruling applies, written in that ruling's transaction.
		if seatclass.RoleOfSeat(seatID) != "bench" {
			if err := requireOriginator(q, b.GetGapId(), seatID, "regrade"); err != nil {
				return err
			}
		}
		if err := requireGap(q, b.GetGapId(), "--id"); err != nil {
			return err
		}
		if err := requireBenchAppliesToOpen(q, seatID, b.GetGapId()); err != nil {
			return err
		}
		if err := requireOpenGap(q, b.GetGapId(), "--id",
			"a grade only decides what happens NEXT to a gap, so moving one on a finished gap changes a number nobody reads"); err != nil {
			return err
		}
		if err := requireRegradeWithinBenchLock(w, seatID, b); err != nil {
			return err
		}
		if err := requireGapAnswers(q, seatID, b.GetGapId(), b.GetAnswers()); err != nil {
			return err
		}
		if err := requireNoRegradeResult(b); err != nil {
			return err
		}
	case *recordpb.Amend:
		// A GAP'S WORDING IS ITS MINTER'S TO RESTATE, on its open gap (plans/findings-fold.md §III.B7):
		// an amend is a change to the demand, which only the party that raised it may make. The bench's
		// application of a for-raiser ruling on a gap about this gap is written in that ruling's
		// transaction.
		if seatclass.RoleOfSeat(seatID) != "bench" {
			if err := requireOriginator(q, b.GetGapId(), seatID, "amend"); err != nil {
				return err
			}
		} else if err := requireBenchAmendRuled(q, b); err != nil {
			return err
		}
		// AN AMEND CHANGES SOMETHING: the schema's CHECK holds it for every writer; refused here first,
		// in the verb's words.
		if b.Problem == nil && b.RequiredFix == nil && b.AcceptanceCheck == nil && b.FixNew == nil {
			return feov.Errorf(feov.Validation, "an amend restates at least one of the gap's wording: --problem, --required-fix, --acceptance-check or --fix-new; each one you omit keeps the current one, so an amend naming none restates nothing. Nothing was recorded")
		}
		if err := requireGap(q, b.GetGapId(), "--id"); err != nil {
			return err
		}
		if err := requireBenchAppliesToOpen(q, seatID, b.GetGapId()); err != nil {
			return err
		}
		if err := requireOpenGap(q, b.GetGapId(), "--id",
			"a gap's wording is what the next act on it answers, so restating it on a finished gap changes a demand nobody owes"); err != nil {
			return err
		}
		if err := requireGapAnswers(q, seatID, b.GetGapId(), b.GetAnswers()); err != nil {
			return err
		}
		if err := requireNoAmendResult(b); err != nil {
			return err
		}
		if err := refuseAmendReportVoice(b); err != nil {
			return err
		}
	case *recordpb.Motion:
		if b.Subject() == recordpb.MotionSubject_MOTION_SUBJECT_UNSPECIFIED || b.GetBasis() == "" {
			return fmt.Errorf("a motion requires a filing — its subject, one of %s — and --reason (the ASK in the filer's words — a motion with no argument is a demand, and the ruler has nothing to rule on)", strings.Join(MotionSubjects, " | "))
		}
		// THE FILER DOES NOT RULE THE SUBJECT (rulerfiles.go) — asked of every writer, because the
		// verb's absence from the ruler's surface refuses only a seat that types it.
		if err := requireFilerHoldsNoGavel(seatID, b.Subject()); err != nil {
			return err
		}
		// A DOCKET MOTION IS ABOUT A GAP, and this check came across with the verb.
		//
		// `bench opinion` carried `requireGap(run, b.GetGapId(), "opinion", "--id")` because the
		// 2026-07-18 damage was exactly this: eight judicial acts naming gaps nothing had minted,
		// ACCEPTED at write time and dropped at replay. The gap moved from the disposition to the
		// filing, so the check moves here with it.
		//
		// THE FOREIGN KEY IS NOT A SUBSTITUTE. `motion_docket.gap_id` references `mint.gap_id`, so
		// the row genuinely cannot be stored — but a CHECK's or an FK's `why` does not reach the
		// seat, and the refusal arrives as "constraint failed: FOREIGN KEY constraint failed
		// (787)". The record is safe and the seat is untaught, which is half of what a refusal is
		// for.
		//
		// NO requireOpenGap: the retired verb did not demand one, and a bench ruling on a gap red
		// has already closed is a real act (the consistency oracle has a fixture for exactly that
		// order). Adding the demand here would be a new gate wearing a migration's clothes.
		if b.Subject() == recordpb.MotionSubject_MOTION_SUBJECT_DOCKET {
			if err := requireGap(q, b.GetDocket().GetGapId(), "--id"); err != nil {
				return err
			}
			if err := requireFiledByAuthor(q, seatID, b.GetDocket().GetGapId()); err != nil {
				return err
			}
			if err := requireNoClosingThisSitting(q, seatID, b.GetDocket().GetGapId()); err != nil {
				return err
			}
			if err := requireProposedAct(q, b); err != nil {
				return err
			}
		}
	case *recordpb.MotionRule:
		// WHAT WOULD REOPEN THIS, ANSWERED ONE WAY OR THE OTHER (#502) — the bench's ruling only.
		//
		// A losing party's three questions are which proposition fell, what still stands, and what
		// would change the outcome. `settled` answers the first (annotated, refused before this
		// switch); this answers the third; the second is derivable and deliberately not stored.
		//
		// EITHER FIELD SATISFIES IT. `final: true` says nothing would reopen it, which is a real
		// answer and not an omission — the `friction --none` shape, for the same measured reason:
		// an empty channel that cannot assert its own emptiness goes unclosed.
		//
		// THE SCHEMA CARRIES THIS TOO, as four (check) options on DocketRuling, and the two are not
		// a restatement: the tool refuses in words a bench can act on, and the database refuses
		// independently of the tool, because a CHECK's `why` does not currently reach the seat —
		// its violation arrives as raw driver text. Close that and this guard becomes redundant.
		//
		// It moved here with the verb. The other three subjects rule with a word and a reason and
		// have no reopening to answer for, so the check is on the arm rather than the event.
		//
		// A REMAND ANSWERS WITH --direction, ALWAYS, AND WITH NOTHING ELSE. The remand's one more
		// exchange owes the research the ruling states, and the dispatch hands the gap's author and raiser
		// its direction; --reopens-on and --final say what would reopen a gap the remand never
		// closed. Asked first, so a remand is told what a remand owes rather than offered --final. A
		// blank direction is no direction. A ruling that closes the gap states no direction: it sends
		// no exchange.
		if h, ok := b.GetRuling().(*recordpb.MotionRule_Position); ok {
			if err := requirePositionHearing(w, seatID, b.GetMotionId(), h.Position); err != nil {
				return err
			}
		}
		if err := requirePetitionOrder(b); err != nil {
			return err
		}
		if d, ok := b.GetRuling().(*recordpb.MotionRule_Docket); ok {
			// WHO ANSWERS, AND WHICH ANSWERS FIT: the bench on a docketing, or the gap's minter
			// accepting the act a proposal on its gap proposes (docketing.go).
			if err := requireDocketAnswer(q, seatID, b); err != nil {
				return err
			}
			if err := requireBenchOpinion(seatID, d.Docket); err != nil {
				return err
			}
			closes := d.Docket.Disposition != nil && d.Docket.GetDisposition() != recordpb.Disposition_DISPOSITION_REMANDED
			if d.Docket.GetDisposition() == recordpb.Disposition_DISPOSITION_REMANDED {
				if strings.TrimSpace(d.Docket.GetDirection()) == "" || d.Docket.ReopensOn != nil || d.Docket.Final != nil {
					return fmt.Errorf("a remand requires --direction, and never --reopens-on or --final: --direction is the research the remand's one more exchange owes the gap's author and its raiser, and --reopens-on and --final say what would reopen a closed gap — a remand closes nothing")
				}
				// A REMAND PAST THE LIMIT IS REFUSED (gblock, 2026-10-25): a second remand at impasse
				// has no exchange to grant (requireRemandWithinLimit), asked of the gap of the docketing
				// the remand answers. That gap is open: the dispatch dockets an open gap, a proposal on a
				// closed one is refused at its filing (requireDocketFiling), and a close ends the docketing.
				gap, err := docketRulingGapAt(q, b)
				if err != nil {
					return err
				}
				if err := requireRemandWithinLimit(w, seatID, gap, remandSubject(b)); err != nil {
					return err
				}
			} else if d.Docket.Direction != nil {
				return fmt.Errorf("--direction is the research a remand's one more exchange owes, and a ruling that is no remand sends no exchange; what would reopen a gap it closes is --reopens-on, or --final for nothing")
			} else if !closes && (d.Docket.ReopensOn != nil || d.Docket.Final != nil) {
				return fmt.Errorf("--reopens-on and --final say what would reopen a gap the ruling closes, and this ruling closes nothing by its own word")
			} else if closes && d.Docket.ReopensOn == nil && d.Docket.Final == nil {
				return fmt.Errorf("requires --reopens-on (what would change this outcome) or --final (nothing would). A ruling that says neither leaves the losing party unable to tell a settled question from an unanswered one")
			}
			if d.Docket.ReopensOn != nil && d.Docket.Final != nil {
				return fmt.Errorf("--final says nothing would reopen this and --reopens-on names what would. They are opposite answers to one question; pass exactly one")
			}
		}
		// The motion's reference, its subject and the subject's being one at all were settled above,
		// before the required fields. A MOTION IS ANSWERED ONCE (#1205), and that is asked by
		// requireUnanswered, after the key is derived, in the same writing transaction as this.
		//
		// THE VERDICT SET IS KEYED ON (SUBJECT, RULING), which EnumFields cannot express: it is
		// keyed by event TYPE, and one `motion-rule` carries granted|denied for a petition and a
		// disposition, or an accept or a reject, for a docket. So the check lives here, and the
		// CLI's help is generated from the SAME table (MotionVerdictEnum) — one source, two
		// readers, which is the rule enums.go exists to keep.
		//
		// A DOCKET RULING STATES ITS ANSWER: requireDocketAnswer refused every docket ruling without
		// exactly one of a side, a grade answer and a remand, above.
		//
		// THE VERDICT SET IS KEYED ON (SUBJECT, RULING), and the schema now says so in its own
		// syntax: one `ruling` oneof, one case per subject, each with its own closed enum. So a
		// ruling from the WRONG subject's vocabulary is unrepresentable, and what remains to
		// refuse is the ruling that is absent or UNSPECIFIED — which is exactly the failure the
		// old message names, because an unrecognized ruling reads as no ruling at all.
		//
		// The set offered back is MotionVerdicts[subject], the table the ruler's help renders
		// (MotionVerdictEnum), which evsOf generates from the subject's ruling enum — so the
		// refusal and the help offer one list.
		if w := rulingWord(b); w == "" {
			return fmt.Errorf("%q is not a ruling on a %s motion — one of %s. The ruling is what BINDS the coming seats, and an unrecognized one reads as no ruling at all, so a refusal silently becomes permission",
				w, recordpb.Word(b.Subject()), strings.Join(Names(MotionVerdicts[recordpb.Word(b.Subject())]), " | "))
		}
	case *recordpb.Retire:
		// THE REASON IS THE ANNOTATIONS' TO REFUSE: it carries `required: true` with its `why`, and the
		// annotation sweep refuses before this arm runs, so a copy of that refusal here could never
		// execute and would drift unread. The claim is the verb's stamp of the anchor's sentence.
		//
		// --answers is the key blue_edit carries too, checked against the board the same way: a retire
		// changes the report's anchors where an edit changes its text, and either may answer a gap.
		if err := requireAnswersChange(q, seatID, b); err != nil {
			return err
		}
	case *recordpb.Cast:
		if len(b.GetSeatIds()) == 0 {
			return fmt.Errorf("a cast with no seats — setup writes the run's admissible seats, and a run nobody may sit in is not a run")
		}
		// A LANE THE CAST DOES NOT SEAT IS REFUSED AT THE WRITE, which is what makes lane_seat_ids a
		// field rather than a second opinion. The tier join and the register gate both read it, so a
		// lane named here and absent from seat_ids would be dispatchable and uncastable at once.
		{
			seated := map[string]bool{}
			for _, id := range b.GetSeatIds() {
				seated[id] = true
			}
			for _, id := range b.GetLaneSeatIds() {
				if !seated[id] {
					return fmt.Errorf("the cast names lane %q, which is not among its seats — a lane is a SUBSET of the cast, and one outside it would be admitted at register and absent from the run's own membership", id)
				}
			}
		}
		if existing, err := castAt(q); err != nil {
			return err
		} else if existing != nil {
			return fmt.Errorf("the cast is written ONCE, before any seat registers, and this record already holds one (%d seats) — a second cast would make membership a question of which one a reader picked", len(existing))
		}
	case *recordpb.Dispatch:
		if b.GetPin() <= 0 {
			return fmt.Errorf("a dispatch requires a pin — the events.id of the report head the party audits; the verb computes it, and a dispatch against nothing is a dispatch against a moving target")
		}
		member, hasCast, err := inCastAt(q, b.GetSeatId())
		if err != nil {
			return err
		}
		if !hasCast {
			return fmt.Errorf("the record holds no cast, so there is nothing to admit %q against", b.GetSeatId())
		}
		if !member {
			return fmt.Errorf("%q is not in this run's cast. The cast is the run's admissible seats, written by setup; a party outside it would be a seat the workflow invents", b.GetSeatId())
		}
		if err := requireGaps(q, b.GetGapIds(), "--seat"); err != nil {
			return err
		}
		if err := requireBenchDocket(b); err != nil {
			return err
		}
		// A ROW BLUE WRITES IS ITS `engage`: the gaps its responding seat's sitting owes, and
		// nothing else — a lane, the frontier and the synthesizer are dispatched by no row.
		if r := seatclass.RoleOfSeat(seatID); r == "blue" || r == seatclass.Lane.Role {
			if err := requireEngage(q, seatID, b); err != nil {
				return err
			}
		}
	case *recordpb.Plan:
		if err := requirePrintedPlan(b.GetPrinted()); err != nil {
			return err
		}
	case *recordpb.Tombstone:
		if err := requireTombstoneShape(q, b); err != nil {
			return err
		}
	case *recordpb.Docketing:
		if err := requireDocketingShape(q, b); err != nil {
			return err
		}
	case *recordpb.ReportRead:
		if err := requireReportRead(q, seatID, b); err != nil {
			return err
		}
	case *recordpb.SpotCheck:
		if err := DeliveredTextRefusal(q, seatID, b); err != nil {
			return err
		}
		if err := requireGaps(q, b.GetIds(), "--ids"); err != nil {
			return err
		}
		// AN AREA IS A CAST LENS SEAT: the plan's stale_areas name seats, and a spot-check that
		// named anything else could never discharge the stale-area gate.
		if areas := b.GetAreas(); len(areas) > 0 {
			cast, err := castAt(q)
			if err != nil {
				return err
			}
			inCast := map[string]bool{}
			for _, s := range cast {
				inCast[s] = true
			}
			for _, a := range areas {
				if seatclass.RoleOfSeat(a) != "lens" || !inCast[a] {
					return fmt.Errorf("--areas names %q, which is not a lens seat in this run's cast — name the stale areas the chair's `dispatch next` lists, by seat", a)
				}
			}
		}
		if err := requireClosedGaps(q, b.GetIds(), "--ids"); err != nil {
			return err
		}
		// WHAT CHANGED BEHIND EACH AREA'S PIN IS STAMPED, never taken from the seat: every writer —
		// the verb, the replay — gets the same stamp off the record the act lands on.
		if err := stampSpotCheckChanges(q, seatID, b); err != nil {
			return err
		}
	case *recordpb.Inquiry:
		// EVERY INQUIRY HAS AN ID, exactly as every gap and citation does. A
		// record without one does not replay: a compatibility path for one subsystem is an
		// asymmetry every reader then has to learn.
		// A RECORDED FATE names an inquiry that exists. A proposal ASSIGNS the id, so only a
		// recorded fate (which carries supersedes_status) is checked against the record.
		if b.GetSupersedesStatus() != "" {
			if err := requireInquiry(q, b.GetInquiryId(), "--id"); err != nil {
				return err
			}
		}
		if b.GetInquiryId() == "" {
			return fmt.Errorf("an inquiry requires an id — the tool assigns one on a proposal and --id names it when its fate is recorded; an inquiry with no identity has no lifecycle and cannot be checked or revisited")
		}
		// A PROPOSAL HOLDS NO METHOD. A method is the account of a fate — what was done, or what would
		// settle the question — and one written at proposal is written before any research, printed
		// on the row as if it were what the research did, with nothing that can check or change it.
		if b.SupersedesStatus == nil && b.GetMethod() != "" {
			return fmt.Errorf("a proposal holds no method — the method is the account of a fate: give it with `inquiry record` when you record what became of this inquiry")
		}
		// A RECORD of a fate (--id) carries only the new status, its reason and its method; the
		// substance lives on the proposal it names, so requiring the question here would make
		// recording a fate impossible.
		if b.GetSupersedesStatus() == "" && b.GetQuestion() == "" {
			// THE FLAG NAME IS DERIVED, NOT SPELLED: the refusal names the flag that fills the
			// payload key, so it can only point a seat at a flag the verb registers. A refusal naming
			// something the seat cannot type is a false lead with the tool's authority behind it.
			return fmt.Errorf("requires --%s (the question this inquiry asks — an unnamed inquiry teaches a future run nothing)", flags.ForPayloadKey("question"))
		}
		// An inquiry given a fate with no reason is the decoration this verb exists to prevent: the
		// road not taken is worthless without why, and an approach that ran with nothing said about
		// what it found reads as one that was dropped.
		// The guard excludes the zero, so the reason rule never reports a missing status as a
		// missing reason. An unset status is refused before this arm by the required-field walk
		// (recordpb.CheckRequired at the top of validate), which names `--as` because `status` is
		// `required`. An explicit zero is refused at the insert by the `status` column's foreign
		// key into `enum_inquiry_status`, which holds declared values only. Every other
		// InquiryStatus is a declared value.
		if st := b.GetStatus(); st != recordpb.InquiryStatus_INQUIRY_STATUS_UNSPECIFIED &&
			st != recordpb.InquiryStatus_INQUIRY_STATUS_UNDERWAY &&
			st != recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED && b.GetReason() == "" {
			if st == recordpb.InquiryStatus_INQUIRY_STATUS_DEFERRED {
				return fmt.Errorf("a deferred inquiry requires --reason — what the question still leaves unsettled, in the subject's terms; the method says what would settle it. A deferral with no stated reason is indistinguishable from forgetting, and the report prints it under Future research directions")
			}
			if st == recordpb.InquiryStatus_INQUIRY_STATUS_CONFIRMED || st == recordpb.InquiryStatus_INQUIRY_STATUS_REFUTED {
				return fmt.Errorf("a %s inquiry requires --reason — what the approach found, in the subject's terms. It is printed in the report on the inquiry's row, and an approach that ran with nothing said about what it found reads as one that was dropped", recordpb.Word(st))
			}
			return fmt.Errorf("a %s inquiry requires --reason (why it was not run, or what stopped it — the part a future run actually needs; a bare list of roads not taken is decoration)", recordpb.Word(st))
		}
		if err := requireInquiryAnswers(q, seatID, b); err != nil {
			return err
		}
	// AN INQUIRY'S CHECK JUDGES IT AS IT STANDS, by its owner, with a reason (inquirycheck.go).
	case *recordpb.InquiryCheck:
		if err := requireInquiryCheck(w, seatID, b); err != nil {
			return err
		}
	// A QUESTION PART IS SPLIT OUT WITH ITS TEXT, AND ITS COVERAGE IS RECORDED WITH A REASON
	// (questionpart.go); its check judges it as it stands, by its owner.
	case *recordpb.QuestionPart:
		if err := requireQuestionPart(q, b); err != nil {
			return err
		}
		if err := requireQuestionPartAnswers(q, seatID, b); err != nil {
			return err
		}
	case *recordpb.QuestionPartCheck:
		if err := requireQuestionPartCheck(w, seatID, b); err != nil {
			return err
		}
	case *recordpb.Halt:
	case *recordpb.Certify:
	case *recordpb.Cite:
		// THE GAP A CITATION ANSWERS RESOLVES, as a computation's does: a dangling --answers is refused
		// here rather than accepted and dropped at replay.
		if err := requireAnswersChange(q, seatID, b); err != nil {
			return err
		}
		// WHERE THE CITED TEXT CAME FROM IS THE TOOL'S TO STAMP, and an unstamped cite is a tool
		// defect, not a seat's omission — so the refusal names no flag. The OCR pins are refused
		// on any other origin: a page list on an author's own text has no reading to have been
		// found in, and it would read as a page check owed where none is.
		origin := b.GetSourceTextOrigin()
		if origin == recordpb.SourceTextOrigin_SOURCE_TEXT_ORIGIN_UNSPECIFIED {
			return fmt.Errorf("cite carries no source_text_origin — the tool stamps where the cited text came from (embedded, ocr or none) before it writes, and this write skipped that")
		}
		if origin != recordpb.SourceTextOrigin_SOURCE_TEXT_ORIGIN_OCR &&
			(len(b.GetPages()) > 0 || b.OcrEngine != nil || b.OcrTextSha != nil) {
			return fmt.Errorf("cite carries pages or reading pins on a source whose text origin is %s — those place a span in the local engine's reading, and this source has none", recordpb.Word(origin))
		}
		if len(b.GetPages()) > 0 && (b.GetSourceSpan() == "" || b.GetOcrEngine() == "" || b.GetOcrTextSha() == "") {
			return fmt.Errorf("cite carries pages without the span and the reading (source_span, ocr_engine, ocr_text_sha) they were found in — a page nobody can re-locate is a claim nothing can check")
		}
		// WHAT THE LITERATURE SAYS ABOUT THE WORK IS ALSO THE TOOL'S TO STAMP, and for the same
		// reason the origin above is: no flag teaches it, so an unstamped value is a write path
		// that skipped the index rather than a seat that forgot. The zero must not reach a
		// reader — it renders as an ordinary source, which is exactly what a retracted one is
		// not.
		if b.GetWorkStatus() == recordpb.WorkStatus_WORK_STATUS_UNSPECIFIED {
			return fmt.Errorf("cite carries no work_status — the tool stamps what the indexes say about the cited work (standing, retracted, or not_checked) before it writes, and this write skipped that")
		}
		// AND WHICH PART OF THE WORK THE COPY IS, for the same reason: a cite of an abstract with
		// the field unstamped renders exactly like a cite of the paper.
		if b.GetSourceCompleteness() == recordpb.SourceCompleteness_SOURCE_COMPLETENESS_UNSPECIFIED {
			return fmt.Errorf("cite carries no source_completeness — the tool stamps which part of the work the cited copy is (full, abstract, unverified, not_the_work, or not_asked) before it writes, and this write skipped that")
		}
		// AND WHOSE BYTES WERE READ, for the same reason: an unstamped cite of a recovered copy
		// renders exactly like a cite of the typed url. copy_url belongs to a substitution — on the
		// url's own bytes it would name a second place nothing read — and a followed pointer or a
		// fuller copy is always fetched from somewhere, so either without one is a write that lost it.
		// A citation fetches what it records, so the cache always held its copy: not_cached is a
		// reading's word and on a cite is a write that lost the entry.
		if b.GetCopySubstitution() == recordpb.CopySubstitution_COPY_SUBSTITUTION_NOT_CACHED {
			return fmt.Errorf("cite carries copy_substitution not_cached — cite fetches the source it records, so the cache holds the copy it read, and the tool stamps that copy before it writes")
		}
		if err := copyProvenance("cite", b.GetCopySubstitution(), b.CopyUrl); err != nil {
			return err
		}
		// WHEN THE COPY WAS FETCHED IS A TIME, as the fetch index stamped it: a value no reader can
		// parse would print no accessed date and say nothing of why.
		if b.FetchedAt != nil && AccessedOn(b.GetFetchedAt()) == "" {
			return fmt.Errorf("cite carries fetched_at %q, which is not an RFC 3339 time — the tool stamps it from the fetch index's record of when the copy was fetched", b.GetFetchedAt())
		}
		// WHEN A WEB ARCHIVE TOOK THE COPY belongs to a copy read at a copy url: the url's own bytes
		// were taken live, and no archive took them. It is a time, as the fetch index stamped it.
		if b.CopyCapturedAt != nil {
			if b.CopyUrl == nil {
				return fmt.Errorf("cite carries copy_captured_at and no copy_url — a capture time is when a web archive took the copy the citation read, and the url's own bytes were not taken from one")
			}
			if AccessedOn(b.GetCopyCapturedAt()) == "" {
				return fmt.Errorf("cite carries copy_captured_at %q, which is not an RFC 3339 time — the tool stamps it from the fetch index's record of when the web archive took the copy", b.GetCopyCapturedAt())
			}
		}
		// A SOURCE WITH TEXT IS CITED AT A SPAN THE TOOL FOUND IN IT, and a source without text at
		// none. The span, its place and the text around it are one fact: a span without the source's
		// own bytes around it is blue's word for what the source says, which is what this exists to
		// stop a lens reading as the source's. That a source with text is cited at a span at all is
		// the tool's act at the write (judgeAct): an archived cite predates the offsets, and carries
		// none of them. A span a cite does carry is whole, and only on text.
		switch {
		case !citeLocated(b):
		case origin != recordpb.SourceTextOrigin_SOURCE_TEXT_ORIGIN_EMBEDDED && origin != recordpb.SourceTextOrigin_SOURCE_TEXT_ORIGIN_OCR:
			return fmt.Errorf("cite carries a span on a source whose text origin is %s — the tool holds no text to have found it in", recordpb.Word(origin))
		case b.GetSourceSpan() == "" || b.GetSourceMatched() == "" || b.GetSpanTextSha() == "" || b.SpanStart == nil || b.GetSpanEnd() <= b.GetSpanStart():
			return citeSpanRefusal(origin)
		case origin == recordpb.SourceTextOrigin_SOURCE_TEXT_ORIGIN_OCR && len(b.GetPages()) != 1:
			return fmt.Errorf("cite of OCR text carries %d pages — a span found once sits on one page", len(b.GetPages()))
		}
	case *recordpb.Verify:
		// THE PAGE AND ITS TWO HASHES ARE ONE FACT: which image red checked, and which render the
		// reading came from. One without the others is a check nobody can re-run.
		if pinned := b.GetPageRenderSha() != "" || b.GetReadingRenderSha() != ""; b.Page != nil || pinned {
			if b.GetPage() < 1 || b.GetPageRenderSha() == "" || b.GetReadingRenderSha() == "" {
				return fmt.Errorf("verify carries a page without both render hashes, or hashes without a page — the page red checked, the sha of its image and the reading's render sha are written together")
			}
		}
		// A VERIFICATION OF NOTHING WAS RECORDABLE. The bare verb — no flags at all — printed
		// "source verified:" and appended an event that counted as red's audit volume. Enforced
		// HERE and not only in the cobra verb, for the reason `outcome` states above: validate is
		// the single write path, and a requirement the CLI holds alone is one every other caller
		// skips.
		//
		// The ANCHOR case is the verb's own, because it needs the record to answer it (does that
		// citation exist?) and because "a reading names an anchor or a url, never both" is a
		// shape this table cannot express. What is enforced here is that the row says something: which claim, what the
		// source did for it, and the reading behind that verdict.
		if b.GetOutcome() == recordpb.SourceOutcome_SOURCE_OUTCOME_UNSPECIFIED {
			return fmt.Errorf("requires --as (what the source ACTUALLY DID for the claim: supports | supports_with_bridge | weak | refutes | absent | unreachable — the negative half is the point: a citation that does NOT hold is recorded here, not left as prose)")
		}
		// A BRIDGE IS NAMED OR IT IS NOT A BRIDGE. That supports_with_bridge names its kind is the
		// reader's act at the write (judgeAct): an archive from before the field holds the absence,
		// and no kind can be read back out of its prose. A kind beside any other outcome is refused
		// for every writer: it describes a bridge the reading did not make.
		swb := b.GetOutcome() == recordpb.SourceOutcome_SOURCE_OUTCOME_SUPPORTS_WITH_BRIDGE
		switch {
		case swb && b.Bridge != nil && b.GetBridge() == recordpb.BridgeKind_BRIDGE_KIND_UNSPECIFIED:
			return fmt.Errorf("--bridge takes summary|secondary_citation|near_restatement")
		case !swb && b.Bridge != nil:
			return fmt.Errorf("--bridge names what a supports_with_bridge reading bridged, and this reading is %s — drop --bridge, or record supports_with_bridge if that is what the source did", recordpb.Word(b.GetOutcome()))
		}
		if b.GetConfidence() == recordpb.Confidence_CONFIDENCE_UNSPECIFIED {
			return fmt.Errorf("requires --confidence high|medium|low — how sure you are of that determination, which is a DIFFERENT question from what the determination was. `refutes` you would defend and `refutes` you are unsure of are different facts, and low confidence is a call for more evidence rather than a fail")
		}
		// WHOSE BYTES THE READING WAS MADE AGAINST is the tool's to stamp, as on a cite.
		if err := copyProvenance("verify", b.GetCopySubstitution(), b.CopyUrl); err != nil {
			return err
		}
		// A RETRY IS REFUSED FIRST, then a repeat: a lens re-recording a reading of this sitting is
		// told of the stored one; a lens re-recording a check that read nothing of an unread citation
		// whose gap of its stands is told of that gap.
		if err := requireNotARetriedReading(w, seatID, b); err != nil {
			return err
		}
		if err := requireNotARepeatReading(q, seatID, b); err != nil {
			return err
		}
	}
	return nil
}

// copyProvenance holds an act's copy pair to one shape. An unstamped kind renders exactly like the
// url's own bytes. copy_url belongs to a substitution — beside the url's own bytes, or where the
// record holds no copy, it would name a place nothing read — and a followed pointer or a fuller
// copy is always fetched from somewhere, so either without one is a write that lost it.
func copyProvenance(act string, kind recordpb.CopySubstitution, copyURL *string) error {
	switch kind {
	case recordpb.CopySubstitution_COPY_SUBSTITUTION_UNSPECIFIED:
		return fmt.Errorf("%s carries no copy_substitution — the tool stamps whose bytes were read (none, followed_link, recovered, fuller_copy, named_backend or not_cached) before it writes, and this write skipped that", act)
	case recordpb.CopySubstitution_COPY_SUBSTITUTION_NONE, recordpb.CopySubstitution_COPY_SUBSTITUTION_NOT_RECORDED,
		recordpb.CopySubstitution_COPY_SUBSTITUTION_NOT_CACHED:
		if copyURL != nil {
			return fmt.Errorf("%s carries copy_url %q with copy_substitution %s — a copy url names where substituted bytes came from, and this act records none", act, *copyURL, recordpb.Word(kind))
		}
	case recordpb.CopySubstitution_COPY_SUBSTITUTION_FOLLOWED_LINK, recordpb.CopySubstitution_COPY_SUBSTITUTION_FULLER_COPY:
		if copyURL == nil || *copyURL == "" {
			return fmt.Errorf("%s carries copy_substitution %s and no copy_url — that route always fetches its bytes from a url, and the tool records it before it writes", act, recordpb.Word(kind))
		}
	}
	return nil
}

// rulingWord is the ruling as a seat spells it, and "" when nothing was ruled. It is the one
// reading of a ruling's word: the write's refusal and MotionsOf call it.
//
// THE VERDICT SET IS KEYED ON THE SUBJECT — the schema's `ruling` oneof carries one arm per
// subject — so there is no single field to read, and it reads whichever arm is set. An unset arm
// and an arm holding its enum's zero both read "", which is what Motion.Ruled() tests; the write
// refuses both, and refuses an arm that is not the ruling's own subject's.
// RulingWord is rulingWord, for a verb that prints the word it wrote.
func RulingWord(r *recordpb.MotionRule) string { return rulingWord(r) }

func rulingWord(r *recordpb.MotionRule) string {
	switch v := r.GetRuling().(type) {
	case *recordpb.MotionRule_Petition:
		return recordpb.Word(v.Petition)
	case *recordpb.MotionRule_Docket:
		// THE WORD IS ON THE MESSAGE, not the arm — the docket arm is the only one carrying a
		// message rather than an enum, because the bench records reasoning as well as a verdict.
		//
		// Left out, this returns "" for every bench ruling: Motion.Ruled() is false, the motions
		// view reports the whole docket as filed-and-unanswered, and Compute's
		// gaps_with_disposition is 0. Not an error anywhere — the honest "nobody ruled" and the
		// broken read are the same number.
		//
		// ITS CLOSING WORD WHERE ONE IS SET, else the side it sided with or what it did with the moved
		// grades — recordsql's docketWordSQL spells the same.
		switch {
		case v.Docket.Disposition != nil:
			return recordpb.Word(v.Docket.GetDisposition())
		case v.Docket.SidedWith != nil:
			return "for " + recordpb.Word(v.Docket.GetSidedWith())
		case v.Docket.MovedGrades != nil:
			return "grades " + recordpb.Word(v.Docket.GetMovedGrades())
		}
		return ""
	case *recordpb.MotionRule_Position:
		// A message arm too, for the work an upheld ruling names: the word is on the message.
		return recordpb.Word(v.Position.GetRuling())
	}
	return ""
}

// isDuplicateKey recognises the one constraint a SEAT can walk into, so it can be answered in the
// seat's own terms rather than SQLite's.
//
// Matched on the driver's message because modernc.org/sqlite reports constraint violations as a
// generic error rather than a typed one. That is a string match on a foreign library's prose and
// it is the shape facts-are-fields warns about — so it FAILS SAFE: an unrecognised error is
// returned unchanged rather than folded into this explanation, which means a miss shows the raw
// constraint text instead of confidently mislabelling something else.
func isDuplicateKey(err error) bool {
	return err != nil && strings.Contains(err.Error(), "UNIQUE constraint failed: events.key")
}

// requireOriginator is "the minter closes" (plans/roundless.md §III.B.3): a gap is its minter's —
// the lens that minted it — for its whole life, so
// its regrade and its close are that lens's acts and nobody else's — the chair dispatches the lens when the gap needs acting on, and the bench
// disposes of a docketed gap through its ruling, not through a close. A carry is exempt at the
// call site: it restates a closure the archive already holds and is the chair's account.
//
// Migration is not exempt and needs no exemption: an archived run's closes were the merge's on
// the merge's own mints, and both translate to the chair.
func requireOriginator(q recordsql.Querier, gapID, seatID, act string) error {
	if gapID == "" {
		return nil // the missing-id refusal is the verb's own
	}
	var minter string
	found, err := queryRowAt(q, []any{&minter}, `SELECT COALESCE("minted_by", '') FROM "gap" WHERE "gap_id" = ?`, gapID)
	if err != nil || !found || minter == "" || minter == seatID {
		return err // an unknown gap is requireGap's refusal, not this one's
	}
	return feov.Errorf(feov.Validation,
		"%s is %s's — the lens that minted it — and only its minter %ss it; %s cannot. "+
			"If the gap needs acting on, the chair's `dispatch next` engages its minter; if it needs the bench, it is docketed at impasse",
		gapID, minter, act, seatID)
}

// requireNoDocketingOnFiling refuses a proposal on a gap a docketing stands on (L38): the docketed gap
// is the bench's, and each party's position at it is its closing. A docketing holds a proposal exactly
// when its cause is PROPOSAL, and that one was filed before it.
func requireNoDocketingOnFiling(q recordsql.Querier, gapID string) error {
	k, found, err := standingDocketing(q, gapID)
	if err != nil || !found {
		return err
	}
	// THE AUTHOR'S CONCESSION is its accept of the statement the raiser made, where one stands; a
	// grade-movement docketing has no parties, and takes none.
	st, _, err := statementAt(q, gapID)
	if err != nil {
		return err
	}
	concede := ""
	if k.Cause != recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT && st.States() {
		concede = fmt.Sprintf(" You concede by taking %s's raiser's statement (--accept %s), which ends the docketing with no ruling.", gapID, gapID)
	}
	return feov.Errorf(feov.Conflict,
		"gap %s is docketed for the bench: docketing %s stands on it, and no proposal is filed on a docketed gap — your position goes in your closing on %s, which the bench reads before it rules for a side.%s Nothing was recorded",
		gapID, k.ID, gapID, concede)
}

// closingThisSittingSQL is the seat's closing on a gap attributed to its current sitting, or no row
// (the sitting reading oncePerSittingSQL's).
const closingThisSittingSQL = `SELECT e."id" FROM "events" e JOIN "closing" c ON c."event_id" = e."id"
     WHERE e."seat_id" = ?1 AND c."gap_id" = ?2
       AND e."sitting_id" IS ?3
     ORDER BY e."id" LIMIT 1`

// requireNoClosingThisSitting refuses a proposal on a gap whose closing its filer has already filed in
// the sitting it is in (gblock, 2026-10-24: the tool refuses the act that would create an obligation
// nobody can discharge). A proposal is filed on an undocketed gap only (L38), and its docketing's span
// opens at the filing, so it owes each party a closing after it; that sitting holds one closing per
// gap, so the filer's sitting could not end (EnvelopeRefusal). It is filed in a later sitting. On a
// docketed gap the docketing's closings are owed already and the proposal is refused for the docketing
// itself (L38, the act judgement's, naming it), so this check asks nothing there.
func requireNoClosingThisSitting(q recordsql.Querier, seatID, gapID string) error {
	if gapID == "" {
		return nil
	}
	if docketing, _, err := standingOnGap(q, gapID); err != nil || docketing != "" {
		return err
	}
	sitting, _, err := latestSittingAt(q, seatID)
	if err != nil {
		return err
	}
	var closing int64
	found, err := queryRowAt(q, []any{&closing}, closingThisSittingSQL, seatID, gapID, sitting)
	if err != nil || !found {
		return err
	}
	return feov.Errorf(feov.Conflict,
		"%s already filed its closing on %s in this sitting (event %d), and a proposal now would owe it a second closing on %s that this sitting cannot file — it holds one closing per gap, so your sitting could not end. "+
			"Nothing was recorded; file the proposal in a later sitting",
		seatID, gapID, closing, gapID)
}

// ClosingRefusal is who may file a closing, when, and what it states: a party to the gap's dispute —
// its raiser, or its author — while a docketing or a proposal stands on it (closingowed.go),
// stating its side's position (requireClosingStatement). A closing is an argument the bench reads when
// it rules a docketing, so one with nothing before the bench answers no docketing, one from a seat that
// is no party argues a dispute it is not in, and one that states no position the bench can side with
// argues nothing. The write path refuses on it, and migrate writes no event for an archived closing it
// refuses.
func ClosingRefusal(q recordsql.Querier, seatID string, c *recordpb.Closing) error {
	if c.GetGapId() == "" {
		return nil // an absent gap is validate's refusal, not this one's
	}
	if err := closingPartyRefusal(q, c.GetGapId(), seatID); err != nil {
		return err
	}
	return requireClosingStatement(q, seatID, c)
}

// closingPartyRefusal is ClosingRefusal's who and when.
func closingPartyRefusal(q recordsql.Querier, gapID, seatID string) error {
	var minter string
	var docketed int64
	found, err := queryRowAt(q, []any{&minter, &docketed}, `SELECT COALESCE("minted_by", ''), COALESCE("standing_docketing_at", "unruled_docket_filed", 0) FROM "gap" WHERE "gap_id" = ?`, gapID)
	if err != nil || !found {
		return err // an unknown gap is requireGap's refusal, not this one's
	}
	author, _, err := authorOfGap(q, gapID)
	if err != nil {
		return err
	}
	if !IsClosingParty(seatID, minter, author) {
		return feov.Errorf(feov.RoleViolation,
			"a closing is the argument of a party to the gap's dispute — %s, which minted %s, and %s, its subject's author — and %s is party to none; nothing was recorded. "+
				"An argument about no one gap is the chair's position",
			minter, gapID, author, seatID)
	}
	if docketed == 0 {
		return feov.Errorf(feov.Validation,
			"%s is not before the bench: no docketing and no proposal stands on it, so a closing on it answers none and nothing was recorded. "+
				"A closing is owed once the gap is docketed — your work list names each one you owe — and while the dispute runs, your argument is in your acts on the gap",
			gapID)
	}
	first, by, found, err := restatedClosing(q, seatID, gapID)
	if err != nil || !found {
		return err
	}
	return feov.Wrap(feov.Conflict, &RestatedClosingRefusal{First: first, By: by},
		"%s already filed its closing on %s for %s (event %d), and a party states its position once per docketing: the bench rules on that closing, and the statement it states holds until the ruling — a statement broken since loses. Nothing was recorded. %s",
		seatID, gapID, by, first, SupersedingAnswer(seatID, recordpb.EventType_EVENT_TYPE_CLOSING, &recordpb.Closing{GapId: &gapID}))
}

// RestatedClosingRefusal is what a refusal of a party's second closing names (restatedClosing): the
// event of the closing the record holds, and the docketing or proposal whose span holds it. migrate
// lists the archived closing it refuses for this (DocketResidue.RestatedClosings), reading it off the
// refusal rather than asking again.
type RestatedClosingRefusal struct {
	First int64
	By    string
}

func (r *RestatedClosingRefusal) Error() string {
	return fmt.Sprintf("closing restated: event %d holds the first, for %s", r.First, r.By)
}

// restatedClosing is seatID's closing on gapID held by a span a closing filed now answers — its event
// and the docketing or proposal whose span holds it — found false where none holds one of seatID's.
// A STATEMENT IS NOT RESTATED (§III.B4: "its side does not restate"): each party files one closing per
// docketing, which the bench rules on, the freeze holds and the author's accept takes, so a second one
// is refused (closingPartyRefusal) and every reader reads the one. Which span holds a closing is
// standingSpan's: a closing filed now answers the span standing on its gap, so one it already holds
// would be a second there.
func restatedClosing(q recordsql.Querier, seatID, gapID string) (first int64, by string, found bool, err error) {
	// A SEAT WITH NO CLOSING ON THE GAP RESTATES NOTHING, read off the closing table: the replay below
	// is asked only of a seat that has filed one, which every first closing — and migrate's replay of
	// each archived one — is not.
	var filed int64
	if found, err = queryRowAt(q, []any{&filed}, firstClosingInSpanSQL, seatID, gapID, 0); err != nil || !found {
		return 0, "", false, err
	}
	evs, win, err := eventsAt(q)
	if err != nil {
		return 0, "", false, err
	}
	ids := win.IDs(evs)
	head, ok := standingSpan(closingSpansOf(evs, ids, win), gapID)
	if !ok {
		return 0, "", false, nil
	}
	for i, e := range evs {
		if e.GetSeatId() != seatID || !head.holds(ids[i]) {
			continue
		}
		if c, ok := mustBody(e).(*recordpb.Closing); ok && c.GetGapId() == gapID {
			by = head.docketing
			if by == "" {
				by = head.proposal
			}
			return ids[i], by, true, nil
		}
	}
	return 0, "", false, nil
}

// firstClosingInSpanSQL is the seat's first closing on a gap filed after ?3, or no row.
const firstClosingInSpanSQL = `SELECT e."id" FROM "events" e JOIN "closing" c ON c."event_id" = e."id"
     WHERE e."seat_id" = ?1 AND c."gap_id" = ?2 AND e."id" > ?3
     ORDER BY e."id" LIMIT 1`

// reasonBlank is what Mint's (check) trims before it calls a reason empty — space, tab, LF, CR, its
// `char(9, 10, 13)` — so the write and the database refuse the same reasons
// (TestTheWriteAndTheDatabaseAgreeOnABlankReason).
const reasonBlank = " \t\n\r"

// requireMintSubject refuses a gap with no subject: a location that is empty or blank, with no
// --about-kind/--about naming what the gap is about instead. A gap is one sentence of the report or
// a section, inquiry or gap the record checks, and the board shows it there; a gap with neither is a
// problem nothing locates, which no reader can find and no re-audit can return to.
//
// A BLANK QUOTE IS NO QUOTE: a location of whitespace places nothing and states nothing, so it is
// refused whether or not an --about rides beside it — beside one it would be a second subject that
// says nothing.
func requireMintSubject(m *recordpb.Mint) error {
	loc := m.GetLocation()
	switch {
	case loc != "" && strings.TrimSpace(loc) == "":
		return fmt.Errorf("--quote is blank: a gap's quote is the ONE sentence of the report the defect lives at, quoted exactly — pass that sentence, or name a subject that is not report text with --about-kind/--about and no --quote")
	case loc == "" && m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED:
		return feov.Errorf(feov.MissingField, "a gap needs a subject: --quote for the one sentence of the report the defect lives at, or --about-kind/--about for what it is about when that is not report text — a section for what is missing from it, an inquiry, the question or one of its question parts, or a citation or computation whose check failed")
	// OUT OF SCOPE IS AN INQUIRY'S DEFECT, always material, and blue answers it with the inquiry's
	// fate; on report text it would hold the PASS with no fate to answer it.
	case m.GetClass() == recordpb.GapClass_GAP_CLASS_OUT_OF_SCOPE && m.GetAboutKind() != recordpb.AboutKind_ABOUT_KIND_INQUIRY:
		return fmt.Errorf("--class out_of_scope is an inquiry's defect — a real question, but not the one this run was asked — and blue answers it with the inquiry's fate, so its gap is about the inquiry: `--about-kind inquiry --about <its id>`. Report text that strays from the question is a defect of another class")
	// COVERAGE MISSTATED IS THE QUESTION'S DEFECT, always material, and blue answers it with a question
	// part or its coverage; on report text it would hold the PASS with no such act to answer it.
	case m.GetClass() == recordpb.GapClass_GAP_CLASS_COVERAGE_MISSTATED && m.GetAboutKind() != recordpb.AboutKind_ABOUT_KIND_QUESTION:
		return fmt.Errorf("--class coverage_misstated is the question's defect — a question part's coverage the report does not bear out, or a part of the question no part covers — and blue answers it with `question cover` or `question split`, so its gap is about the question: `--about-kind question --about <the part's id>`, or `--about-kind question` alone for a part of the question no part covers")
	}
	return nil
}

// requireUnclassifiedReason refuses a catch-all mint that says nothing about why no class fits, in
// the words of Mint's own (check) — the database refuses the row whatever writes it, and this names
// the duty to the seat rather than leaving it a constraint's column name.
func requireUnclassifiedReason(m *recordpb.Mint) error {
	if m.GetClass() != recordpb.GapClass_GAP_CLASS_UNCLASSIFIED || strings.Trim(m.GetMintReason(), reasonBlank) != "" {
		return nil
	}
	why := "a gap no class fits says why in --reason"
	for _, c := range recordsql.MessageChecks(m.ProtoReflect().Descriptor()) {
		if strings.Contains(c.GetExpr(), "'unclassified'") {
			why = c.GetWhy()
		}
	}
	return fmt.Errorf("--class unclassified requires --reason — %s", why)
}

// joinInts renders epochs as a refusal names them: "2", "2, 4".
func joinInts(ns []int) string {
	parts := make([]string, len(ns))
	for i, n := range ns {
		parts[i] = strconv.Itoa(n)
	}
	return strings.Join(parts, ", ")
}

// mintShape is what a gap's statement must hold whoever writes it: its reason where it is
// unclassified, one subject, an --about that resolves, a check kind, and the two grades its mass
// multiplies. The seat-keyed checks (roster, the act judgements) are the write's.
func mintShape(q recordsql.Querier, b *recordpb.Mint) error {
	if err := requireUnclassifiedReason(b); err != nil {
		return err
	}
	if err := requireMintSubject(b); err != nil {
		return err
	}
	if err := requireAboutAnchor(q, b.GetAboutKind(), b.GetAboutRef()); err != nil {
		return err
	}
	// REQUIRED, not optional, and that is the whole remedy (#277).
	//
	// The 2026-08-05 smoke produced ZERO computations across a full run. Not because blue
	// ignored the invitation — because NOTHING ASKED: all ten of red's acceptance checks
	// were document probes. An optional field would be answered the same way the
	// inquiry propose --hypothesis was before it was required, which is to say not at all. Making
	// red state what would settle each check is the behaviour change; `document` stays a
	// legitimate answer, but it now has to be chosen.
	//
	// UNSPECIFIED IS THE SCHEMA'S SPELLING OF ABSENT, and it is what the old
	// `!p.Has || == ""` pair asked in one question: a seat that passed no --check-kind and
	// a seat that passed an empty one were both refused, and both land here.
	if b.GetCheckKind() == recordpb.CheckKind_CHECK_KIND_UNSPECIFIED {
		return fmt.Errorf("requires --check-kind (document | computation | source) — what would SETTLE your acceptance check. A run where every check is a document probe can never ask for a computation")
	}
	if err := UnanswerableCheck(b); err != nil {
		return err
	}
	// LIKELIHOOD AND IMPACT ARE REQUIRED; severity and cx are not. The rule is not
	// "grade everything" — it is that a field whose ABSENCE IS INDISTINGUISHABLE FROM
	// A LEGITIMATE VALUE cannot be optional.
	//
	// GapMass is MASS[likelihood] * MASS[impact], and an absent grade contributes
	// ZERO by design. So an ungraded gap has mass 0 and reads exactly like a harmless
	// one: it sinks to the bottom of every telemetry line that ranks by mass, and
	// nothing anywhere says a number is missing rather than small. That is the same
	// silent-zero confusion that has produced several defects in this codebase.
	//
	// Severity and complexity_cost are reported, not multiplied. When they are absent
	// the projection shows them absent, which a reader can see and act on, so the
	// prompt can go on carrying them.
	//
	// Cost of requiring, measured: the 2026-07-18 run minted 18 gaps and ALL 18
	// carried all four grades unprompted. No seat is inconvenienced today. This is
	// insurance against the cheaper tier, where grading is exactly the step a seat
	// under pressure would drop — and it drops silently, into a zero.
	for _, g := range []struct {
		flag  string
		grade recordpb.Grade
	}{{"likelihood", b.GetLikelihood()}, {"impact", b.GetImpact()}} {
		if g.grade == recordpb.Grade_GRADE_UNSPECIFIED {
			return fmt.Errorf("requires --%s — it multiplies into the gap's mass, so an absent grade is scored as ZERO and the gap reads as harmless rather than ungraded", g.flag)
		}
	}
	return nil
}
