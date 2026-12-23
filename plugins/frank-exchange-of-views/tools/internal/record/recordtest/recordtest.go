// Package recordtest builds record events for fixtures.
//
// It exists because the migration turned every test's event literal into a shape no one wants to
// type: an identity, a typed body message, and a `body` oneof whose arm must agree with the
// EventType beside it. Written out at each of the ~45 fixture sites, that agreement is a fact
// stated twice, and the second copy is the one a hurried edit gets wrong — a fixture whose Type
// says `cite` while its body is a Mint tests a state the record cannot hold.
//
// So the type is DERIVED from the body here, by the same recordpb.SetBody the production write
// path uses. A fixture cannot express the disagreement, which is the point.
//
// It imports recordpb rather than record, so `internal/record`'s own tests can use it without an
// import cycle: record.Event is an alias of recordpb.Event, and both sides see the same type.
package recordtest

import (
	"database/sql"
	"errors"
	"fmt"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nonet"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/testbuild"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/bluedoc"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportproj"
)

// Event is the common fixture: a seat, an epoch, and what it recorded.
//
// It takes *testing.T and fails rather than returning an error. A fixture that could not be built
// is not a test condition — it is a broken test, and returning an error here would let a caller
// ignore it and assert against an empty event, which passes for the wrong reason.
func Event(t *testing.T, seatID string, body proto.Message) *recordpb.Event {
	t.Helper()
	ev := &recordpb.Event{
		SeatId: proto.String(seatID),
	}
	typ, err := recordpb.SetBody(ev, body)
	if err != nil {
		t.Fatalf("recordtest: %v", err)
	}
	ev.Type = &typ
	return ev
}

// At is Event with the shard coordinates a replay-ordering test needs. Most fixtures do not care
// about seq, nonce or key; the ones that are ABOUT ordering care about nothing else.
func At(t *testing.T, seatID string, key string, body proto.Message) *recordpb.Event {
	t.Helper()
	ev := Event(t, seatID, body)
	if key != "" {
		ev.Key = proto.String(key)
	}
	return ev
}

// P is a pointer to a value, for the optional scalar and enum fields a fixture sets inline.
//
// Every field on these messages is optional, so every one is a pointer — and ABSENT IS NOT ZERO
// here: the zero of an enum is UNSPECIFIED, which the record reserves for "the seat never said".
// A fixture that wants to say "this gap is graded high" must therefore pass a pointer to
// Grade_GRADE_HIGH, and a fixture that wants to say "ungraded" passes nil. Writing that as a
// three-line closure at each site is how the distinction gets quietly collapsed.
func P[T any](v T) *T { return &v }

// Stamped sets an event's timestamp, for the fixtures that are ABOUT time — seat spans, ordering
// across shards, the parse-failure count. Most fixtures do not set one and must not: an invented
// stamp that happens to sort correctly hides an ordering bug rather than exposing it.
func Stamped(ev *recordpb.Event, ts string) *recordpb.Event {
	ev.Ts = proto.String(ts)
	return ev
}

// Seed writes events straight into a run's record, for fixtures that need a board to exist before
// the thing under test reads it.
//
// # Why fixtures need this at all
//
// They used to write a shard FILE — `events-<seat>-<nonce>.jsonl` — with a local helper copied
// into each test package. That worked because the storage was a file format anyone could produce.
// It is a database now, so a fixture that writes a file produces a run whose record is EMPTY, and
// a test asserting on an empty board passes for entirely the wrong reason. That failure is silent
// and it looks exactly like success, which is why the helper is here rather than re-copied.
//
// # Why not go through record.Append
//
// Append is the production write path: it validates, derives idempotency keys, and requires the
// seat to have registered. A fixture that wants a gap already closed would have to perform the
// whole debate to get one. Seed writes the state directly, which is what a fixture IS — and the
// constraints still apply, so a fixture that seeds a closure for a gap it never minted is refused
// by the foreign key rather than quietly producing a board nobody could have reached.
func Seed(t *testing.T, runDir string, evs ...*recordpb.Event) {
	t.Helper()
	// RELEASE THE RUN'S HANDLE WHEN THE TEST ENDS. recordsql caches one *sql.DB per database and
	// production never closes one — a seat is a process per command, and the dashboard wants it
	// held. A TEST is the other shape: one process, hundreds of run directories, every handle
	// retained. Unlinking an open file succeeds on Linux, so the leak is invisible here; on
	// WINDOWS the file cannot be removed and `t.TempDir` cleanup fails, which is exactly how it
	// surfaced — ten packages at once, all reporting `TempDir RemoveAll cleanup: unlinkat`.
	//
	// Registered AFTER the caller's t.TempDir, so LIFO ordering runs this FIRST and the directory
	// is removable by the time cleanup reaches it.
	//
	// ONE DATABASE, NOT ALL OF THEM. CloseAll from here takes a parent test's and a sibling
	// subtest's handles with it, and the next act on a still-live run fails with "sql: database is
	// closed". A fixture releases the run it created.
	t.Cleanup(func() { _ = recordsql.Close(filepath.Join(runDir, "records", "record.db")) })
	CreatedRecord(t, runDir)
	db, err := recordsql.Open(filepath.Join(runDir, "records", "record.db"))
	if err != nil {
		t.Fatalf("recordtest: opening the run's record: %v", err)
	}
	// NO db.Close() HERE. The handle is CACHED by recordsql, so closing it does not release a
	// private connection — it poisons the cache, and the next Open hands the same closed handle
	// back as "sql: database is closed". The cache owns the lifetime; t.Cleanup above releases it.
	for i, ev := range evs {
		// A SEEDED MINT CARRIES A CLASS MATERIAL, because the write path that stamps one is the path
		// Seed bypasses and the column is NOT NULL. `by_grade` is the default of every placeholder
		// class, so a seeded fixture and a written one agree; a fixture that is about class
		// materiality sets the field itself, with its class from ClassFor.
		if m := ev.GetMint(); m != nil && m.ClassMaterial == nil {
			m.ClassMaterial = recordpb.ClassMaterial_CLASS_MATERIAL_BY_GRADE.Enum()
		}
		// A SEEDED EDIT IS STAMPED WITH THE PARAGRAPHS IT TOUCHED, as the edit's write stamps them
		// (cli/blue/edit.go): the reword chain and the retried-reading check read them, and an edit
		// without them is a record they refuse. Cut from the report the seeded edit lands on; an edit
		// the report does not replay through is a fixture of a failed render, which every read
		// refuses first, and is left as written. A fixture that sets either field keeps its own.
		if e := ev.GetBlueEdit(); e != nil && e.OldParagraphs == nil && e.NewParagraphs == nil {
			stampEdit(t, db, e)
		}
		if ev.Ts == nil {
			// A STAMP EVERY EVENT, because `ts` is NOT NULL and several audits read it. The
			// spacing is one second per event so a fixture that does not care about time still
			// produces a plausible span rather than a burst — BackfillAudit reads exactly that
			// shape, and zero-width spans would make every seeded run look like narration.
			ev.Ts = proto.String(fmt.Sprintf("2026-01-01T00:%02d:%02dZ", i/60, i%60))
		}
		if _, err := recordsql.Insert(db, ev); err != nil {
			t.Fatalf("recordtest: seeding event %d (%s by %s): %v",
				i, recordpb.Word(ev.GetType()), ev.GetSeatId(), err)
		}
	}
}

// stampEdit gives e the paragraphs it touches on the report db holds now (bluedoc.TouchedParagraphs).
func stampEdit(t *testing.T, db *sql.DB, e *recordpb.BlueEdit) {
	t.Helper()
	src, err := recordsql.ReportSourceAt(db)
	if err != nil {
		return
	}
	report, err := src.Fold(reportproj.Replay)
	if err != nil {
		return
	}
	start, end, ok := bluedoc.SpliceSpan(report, e.GetOld(), e.GetExactSpan())
	if !ok {
		return
	}
	oldParas, newParas := bluedoc.TouchedParagraphs(report, reportproj.ApplySplice(report, start, end, e.GetNew()), start, end)
	e.OldParagraphs, e.NewParagraphs = proto.String(oldParas), proto.String(newParas)
}

// CreatedRecord gives runDir the empty record `setup` leaves behind — the database as this binary
// creates it, before any event — unless the run already holds one. It returns the database's path.
//
// IT IS A COPY, AND THE COPY IS THE POINT. Creating the record's schema is roughly a tenth of a
// fixture-heavy package's test CPU (#1337): every fresh database parses the whole DDL and fsyncs it.
// The bytes copied are the ones this test binary's own recordsql.Open wrote into a scratch directory
// the first time any test asked, so they cannot fall behind the schema. A checked-in file could.
//
// THE COPY IS OPENED AS A RECORD THIS BINARY DID NOT CREATE, so it is held to the binary's epoch
// (recordsql.requireThisEpoch), which a database the binary creates itself skips. It states this
// binary's epoch by construction, so it passes, and a template from any other epoch is refused.
func CreatedRecord(t *testing.T, runDir string) string {
	t.Helper()
	dir := filepath.Join(runDir, "records")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("recordtest: %v", err)
	}
	path := filepath.Join(dir, "record.db")
	if _, err := os.Stat(path); err == nil {
		return path
	} else if !os.IsNotExist(err) {
		t.Fatalf("recordtest: %v", err)
	}
	createdOnce.Do(func() { createdBytes, createdErr = createRecordBytes() })
	if createdErr != nil {
		t.Fatalf("recordtest: creating the empty record this binary writes: %v", createdErr)
	}
	if err := os.WriteFile(path, createdBytes, 0o644); err != nil {
		t.Fatalf("recordtest: %v", err)
	}
	return path
}

var (
	createdOnce  sync.Once
	createdBytes []byte
	createdErr   error
)

// createRecordBytes has recordsql create a record in a scratch directory and returns the database
// file as it stands once the handle is closed.
//
// ONE FILE, OR NOTHING. The record is in WAL mode; closing the last connection checkpoints the log
// into the database and removes the -wal and -shm files. A log left behind holds pages the main file
// does not, so copying the main file alone would hand every test a database missing part of its
// schema — refused here instead.
func createRecordBytes() ([]byte, error) {
	scratch, err := os.MkdirTemp("", "recordtest-created-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(scratch)
	path := filepath.Join(scratch, "record.db")
	if _, err := recordsql.Open(path); err != nil {
		return nil, err
	}
	if err := recordsql.Close(path); err != nil {
		return nil, err
	}
	for _, side := range []string{"-wal", "-shm"} {
		if _, err := os.Stat(path + side); !os.IsNotExist(err) {
			return nil, fmt.Errorf("closing the record left %s behind (stat: %v) — the database file alone is not the record", filepath.Base(path+side), err)
		}
	}
	return os.ReadFile(path)
}

// TmpRun is a scratch run directory whose cached record handle is released when the test ends.
//
// The two lines matter in the opposite order to how they read. t.TempDir gives the directory;
// recordsql.CloseUnder gives back the *sql.DB the record layer caches per run — and THAT is the
// correctness half. On Linux an open file can still be unlinked, so a missed release is
// invisible; on Windows it is the difference between a passing test and a cleanup that cannot
// delete a locked file. A helper whose value shows up on one platform only is exactly the kind
// that gets copied without its cleanup.
//
// It was copied, eight times, byte-identical in seven of them. The eighth lives inside recordsql
// itself and calls CloseUnder unqualified — a real import cycle, so that one stays where it is.
func TmpRun(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	t.Cleanup(func() { _ = recordsql.CloseUnder(dir) })
	return dir
}

// Main is the TestMain for any package whose tests open a record. It runs the suite, then refuses
// to exit clean while a cached database handle outlived the directory it lived in.
//
// WHY THIS EXISTS RATHER THAN ANOTHER COMMENT ON TmpRun. The helper's own doc already explained
// the trap, at length, and the trap was walked into nine times anyway — because the person about
// to make the mistake is not reading the helper. They are writing `t.TempDir()` in a new file,
// which is the obviously correct thing to write and IS correct in most tests. Nothing connected
// the two at the moment of writing, and the one platform that would object is the one nobody runs
// locally: the tenth instance would have been found by a Windows CI leg, one push and one
// round-trip later, exactly as the ninth was.
//
// So the check moved to where the mistake lands rather than where it is described. It measures
// the leak itself — a cached handle whose file is gone — so it holds for a run directory obtained
// any way at all, not just the spellings a source sweep would have known to look for.
//
// It runs AFTER m.Run, which is the only point where every test's cleanup has fired.
func Main(m *testing.M) { MainThen(m, nil) }

// MainThen is Main with a post-suite step: after runs once every test's cleanup has fired, before
// the orphaned-handle check, and returns the exit code the run ends with.
func MainThen(m *testing.M, after func(code int) int) {
	// Off the public internet, the same guard testbuild.Main installs — the two entry points
	// between them cover every package in this module that shares a TestMain.
	nonet.OnlyLoopback()
	// The dispatch environment is outside this process too — see testbuild.ClearDispatch for the
	// measured case. Both shared TestMains install it, because a package gets one or the other.
	testbuild.ClearDispatch()
	code := m.Run()
	if after != nil {
		code = after(code)
	}
	if err := CheckOrphanedHandles(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		if code == 0 {
			code = 1
		}
	}
	os.Exit(code)
}

// CheckOrphanedHandles reports cached record handles whose database file is gone.
//
// Separate from Main so a package with its own TestMain — one already sandboxing a build
// directory, say — can run it as a post-suite hook without giving up the TestMain it has.
func CheckOrphanedHandles() error {
	orphans := recordsql.OrphanedHandles()
	if len(orphans) == 0 {
		return nil
	}
	var b strings.Builder
	fmt.Fprintf(&b, "recordtest: %d record handle(s) outlived the directory holding them:\n", len(orphans))
	for _, p := range orphans {
		fmt.Fprintf(&b, "  %s\n", p)
	}
	b.WriteString("\nEach path above is a database this process still holds open while the directory it lived\n" +
		"in has already been removed. On Linux that removal SUCCEEDS and the test passes; on Windows\n" +
		"it fails with `RemoveAll cleanup: ... being used by another process`.\n\n" +
		"The test that owns the path never released the handle. Two remedies, and WHICH ONE depends\n" +
		"on where the directory came from — the first run of this check found both shapes:\n" +
		"  - the directory is a t.TempDir()  -> use recordtest.TmpRun(t), which is t.TempDir plus\n" +
		"    the release;\n" +
		"  - the test manages the directory itself (os.MkdirTemp, a fixture path) -> release it\n" +
		"    with recordsql.CloseUnder(dir) BEFORE removing it, in that order.")
	return errors.New(b.String())
}

// ServedBy writes a seat's TRAJECTORY so a reader can resolve which model answered it, and
// returns the agent id to put on the event that opens its sitting. StopOf is the stop that names
// the file: without it the seat is still sitting, and the record names no trajectory for it.
//
// THE TRAJECTORY IS THE STATEMENT OF RECORD for the serving model, so a fixture that wants a
// seat to have been answered by something has to say it where the reader looks. It used to be a
// field on the register, which every test set and production never once did — the fixture proved
// the reader and nothing proved the write, and the write could not have worked: register is the
// seat's first act and the model appears on the first assistant turn.
//
// THE FILE IS NOT NAMED agent-<id>.jsonl, as the harness names it, so a reader that composes that
// name, or searches a directory for it, finds nothing here: the path the stop carries is the only
// way in.
//
// requested is optional: pass it to declare a substitution the way the harness does, with a
// `fallback` block naming both ends.
func ServedBy(t *testing.T, agentID, served, requested string) string {
	t.Helper()
	content := `[{"type":"text","text":"hi"}]`
	if requested != "" {
		content = `[{"from":{"model":"` + requested + `"},"to":{"model":"` + served + `"},"type":"fallback"}]`
	}
	line := `{"agentId":"` + agentID + `","type":"assistant","message":{"model":"` + served +
		`","role":"assistant","content":` + content + `}}` + "\n"
	if err := os.WriteFile(trajectoryPath(t, agentID), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
	return agentID
}

// StopOf is the sitting_close the SubagentStop hook writes when agentID returns, naming the
// trajectory ServedBy wrote for it. Write it under the harness seat.
func StopOf(t *testing.T, agentID string) *recordpb.SittingClose {
	t.Helper()
	return &recordpb.SittingClose{AgentId: proto.String(agentID), AgentTranscriptPath: proto.String(trajectoryPath(t, agentID))}
}

var trajectoryRoots sync.Map // *testing.T -> its directory of fixture trajectories

func trajectoryPath(t *testing.T, agentID string) string {
	t.Helper()
	root, ok := trajectoryRoots.Load(t)
	if !ok {
		root, _ = trajectoryRoots.LoadOrStore(t, t.TempDir())
		t.Cleanup(func() { trajectoryRoots.Delete(t) })
	}
	return filepath.Join(root.(string), "trajectory-of-"+agentID+".jsonl")
}

// ClassFor is the fixture GapClass whose material default is cm: `spec_underspecification` for
// `by_grade`, `false_universal` for `always`, `structure_noncompliance` for `never`. A seeded mint
// that sets its class material by hand takes its class from here, so the class and the stamp agree.
func ClassFor(cm recordpb.ClassMaterial) recordpb.GapClass {
	switch cm {
	case recordpb.ClassMaterial_CLASS_MATERIAL_ALWAYS:
		return recordpb.GapClass_GAP_CLASS_FALSE_UNIVERSAL
	case recordpb.ClassMaterial_CLASS_MATERIAL_NEVER:
		return recordpb.GapClass_GAP_CLASS_STRUCTURE_NONCOMPLIANCE
	default:
		return recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION
	}
}

// SettledQuestionPart is the part SettledQuestion splits out.
const SettledQuestionPart = "S-5e771ed0"

// SettledQuestion is the events of a question split into one part, covered, and checked, each by the
// harness (#1830 P5): a record with a cast and no question part holds the PASS as question_unsplit,
// and a part needs coverage and a standing check before it lets one stand, so a fixture about
// something else that reaches a PASS seeds these after its own events — after, so every id the
// fixture states stays the id it names.
func SettledQuestion(t *testing.T) []*recordpb.Event {
	t.Helper()
	covered := recordpb.PartCoverage_PART_COVERAGE_COVERED
	return []*recordpb.Event{
		At(t, "harness", "question-split", &recordpb.QuestionPart{PartId: proto.String(SettledQuestionPart), Text: proto.String("the question as asked")}),
		At(t, "harness", "question-cover", &recordpb.QuestionPart{PartId: proto.String(SettledQuestionPart), SupersedesCoverage: proto.String("1"), Coverage: &covered, Reason: proto.String("the report answers it")}),
		At(t, "harness", "question-check", &recordpb.QuestionPartCheck{PartId: proto.String(SettledQuestionPart), Reason: proto.String("the report's text answers the part")}),
	}
}

// SettleQuestion seeds SettledQuestion onto runDir's record, after whatever it holds: a fixture about
// something else, whose PASS the question would otherwise hold.
func SettleQuestion(t *testing.T, runDir string) {
	t.Helper()
	Seed(t, runDir, SettledQuestion(t)...)
}
