package main

import (
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
)

// fixtureHome builds a fake ~/.claude with one session's transcript in it, and redirects every
// variable the code under test resolves a home directory through.
//
// EVERY variable, and USERPROFILE is the one that matters: os.UserHomeDir reads $HOME on Unix and
// %USERPROFILE% on Windows, so setting HOME alone leaves this test reading the real profile and
// writing the store into the developer's actual state directory. It failed loudly in CI, which was
// lucky — on a developer's own Windows box it would have passed while quietly ingesting their real
// transcripts. A test that writes to the machine's own state is worse than no test.
func fixtureHome(t *testing.T, sessionID string, tools ...string) (home string, storePath string) {
	t.Helper()
	home = t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	storePath = filepath.Join(home, "state", "special-circumstances", "catalogue", "catalogue.db")

	var blocks []string
	for i, tl := range tools {
		blocks = append(blocks, `{"type":"tool_use","id":"t`+strconv.Itoa(i)+`","name":"`+tl+
			`","input":{"file_path":"/w/f`+strconv.Itoa(i)+`.go"}}`)
	}
	lines := []string{
		`{"uuid":"u1","promptId":"p1","sessionId":"` + sessionID + `","cwd":"/w","type":"user",` +
			`"timestamp":"2026-09-09T12:00:00Z","message":{"role":"user","content":[{"type":"text","text":"go"}]}}`,
		`{"uuid":"a1","parentUuid":"u1","sessionId":"` + sessionID + `","cwd":"/w","type":"assistant",` +
			`"timestamp":"2026-09-09T12:00:01Z","message":{"role":"assistant","content":[` +
			strings.Join(blocks, ",") + `]}}`,
	}
	p := filepath.Join(home, ".claude", "projects", "-w", sessionID+".jsonl")
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(strings.Join(lines, "\n")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return home, storePath
}

func actCount(t *testing.T, storePath, sessionID string) int {
	t.Helper()
	db, err := catalogue.OpenRead(storePath)
	if err != nil {
		return -1 // no store at all, which is a different answer from zero acts
	}
	defer db.Close()
	var n int
	if err := db.QueryRow(`SELECT count(*) FROM v_action WHERE session_id = ?`, sessionID).Scan(&n); err != nil {
		t.Fatalf("counting acts: %v", err)
	}
	return n
}

// THE HOOK ACTUALLY FILLS THE STORE.
//
// Every other test here asserts what the hook does NOT do — it does not block, it does not write a
// manifest row. Those all pass equally well against a hook that does nothing at all, which is
// exactly the shape of failure this plugin exists to refuse: the manifest stays correct, the
// session is never slowed, and the catalogue is empty for a reason nobody notices until they query
// it and read the zero as "that session did nothing".
func TestStopIngestsTheSessionIntoTheStore(t *testing.T) {
	sid := "sess-ingest-1"
	_, store := fixtureHome(t, sid, "Read", "Edit", "Bash")

	if n := actCount(t, store, sid); n != -1 {
		t.Fatalf("a store exists before the hook ran (%d acts) — the fixture is not isolated", n)
	}
	dir := t.TempDir()
	in := `{"session_id":"` + sid + `","cwd":` + strconv.Quote(dir) + `}`
	if _, stderr, code := call(t, in, dir, okStat(9), "-event", "Stop"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if n := actCount(t, store, sid); n != 3 {
		t.Fatalf("the store holds %d acts after Stop, want 3 — the hook is wired but not ingesting", n)
	}

	// And a second Stop does not double-count. Every turn fires this hook, so a projection that
	// re-read from zero each time would multiply every session's act count by its turn count.
	if _, _, code := call(t, in, dir, okStat(9), "-event", "Stop"); code != 0 {
		t.Fatalf("second Stop exited %d", code)
	}
	if n := actCount(t, store, sid); n != 3 {
		t.Errorf("a second Stop took the store to %d acts — the stored offset is not being honoured", n)
	}
}

// SessionEnd ingests too, and it is the LAST chance to: after it the session may be archived or
// deleted, and gray-area's data is meant to outlive the transcript by design.
func TestSessionEndIngests(t *testing.T) {
	sid := "sess-ingest-2"
	_, store := fixtureHome(t, sid, "Grep", "Write")
	dir := t.TempDir()
	in := `{"session_id":"` + sid + `","cwd":` + strconv.Quote(dir) + `}`
	if _, stderr, code := call(t, in, dir, okStat(9), "-event", "SessionEnd"); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if n := actCount(t, store, sid); n != 2 {
		t.Fatalf("the store holds %d acts after SessionEnd, want 2", n)
	}
}

// A hook fires for ONE session and must ingest only that one. Ingesting the whole corpus on every
// turn is the cold read the per-invocation cap exists to avoid, and it would arrive as a pause on
// somebody's Stop.
func TestStopIngestsOnlyItsOwnSession(t *testing.T) {
	sid := "sess-mine"
	home, store := fixtureHome(t, sid, "Read")
	other := filepath.Join(home, ".claude", "projects", "-w", "sess-theirs.jsonl")
	if err := os.WriteFile(other,
		[]byte(`{"uuid":"x1","sessionId":"sess-theirs","cwd":"/w","type":"assistant",`+
			`"timestamp":"2026-09-09T12:00:00Z","message":{"role":"assistant","content":`+
			`[{"type":"tool_use","id":"z","name":"Bash","input":{"command":"ls"}}]}}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in := `{"session_id":"` + sid + `","cwd":` + strconv.Quote(dir) + `}`
	if _, _, code := call(t, in, dir, okStat(9), "-event", "Stop"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if n := actCount(t, store, sid); n != 1 {
		t.Errorf("own session: %d acts, want 1", n)
	}
	if n := actCount(t, store, "sess-theirs"); n != 0 {
		t.Errorf("a Stop for one session ingested another's transcript (%d acts)", n)
	}
}

// SessionStart runs the sweep, and the retention marker must be set exactly once a day. The sweep
// is best-effort, so the assertion is on its EFFECT rather than on an exit code every path returns
// 0 from anyway.
func TestSessionStartRunsTheSweepAndMarksRetention(t *testing.T) {
	sid := "sess-sweep"
	_, store := fixtureHome(t, sid, "Read")
	dir := t.TempDir()
	in := `{"session_id":"` + sid + `","transcript_path":"/t/s.jsonl","cwd":` + strconv.Quote(dir) + `}`
	if _, _, code := call(t, in, dir, okStat(9), "-event", "SessionStart"); code != 0 {
		t.Fatalf("exit %d", code)
	}
	db, err := sql.Open("sqlite", store)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var marked string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key = ?`, catalogue.MetaRetainedOn).Scan(&marked); err != nil {
		t.Fatalf("SessionStart did not record that retention ran: %v", err)
	}
	if len(marked) != len("2006-01-02") {
		t.Errorf("the retention marker is %q, which is not a UTC date", marked)
	}
}

// THE DAILY PASS LOOKS AT THE DISK. A transcript the store read and the client has since removed is
// recorded as gone by the first SessionStart of the day — the call site, which a test of MarkGone
// alone would not miss. The session is this hook's own, so it is live and retention spares its row.
func TestSessionStartRecordsATranscriptGoneFromDisk(t *testing.T) {
	sid := "sess-gone"
	home, store := fixtureHome(t, sid, "Read")
	dir := t.TempDir()
	tp := filepath.Join(home, ".claude", "projects", "-w", sid+".jsonl")
	in := `{"session_id":"` + sid + `","transcript_path":` + strconv.Quote(tp) + `,"cwd":` + strconv.Quote(dir) + `}`
	if _, stderr, code := call(t, in, dir, okStat(9), "-event", "Stop"); code != 0 {
		t.Fatalf("Stop exited %d: %s", code, stderr)
	}
	if err := os.Remove(tp); err != nil {
		t.Fatal(err)
	}
	if _, stderr, code := call(t, in, dir, okStat(9), "-event", "SessionStart"); code != 0 {
		t.Fatalf("SessionStart exited %d: %s", code, stderr)
	}
	db, err := sql.Open("sqlite", store)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var gone sql.NullInt64
	if err := db.QueryRow(`SELECT gone_at FROM v_transcript WHERE path = ?`, tp).Scan(&gone); err != nil {
		t.Fatalf("the store no longer names the transcript it read: %v", err)
	}
	if !gone.Valid {
		t.Error("SessionStart's daily pass left a removed transcript unmarked")
	}
}

// registration is one session's row as the registration left it.
type registration struct {
	projectDir, bridge string
	closed             sql.NullInt64
}

func registeredRow(t *testing.T, storePath, sid string) (registration, bool) {
	t.Helper()
	db, err := catalogue.OpenRead(storePath)
	if err != nil {
		t.Fatalf("no store: %v", err)
	}
	defer db.Close()
	var r registration
	if err := db.QueryRow(`SELECT project_dir, bridge_session_id, closed_at FROM v_session WHERE session_id = ?`, sid).
		Scan(&r.projectDir, &r.bridge, &r.closed); err != nil {
		return r, false
	}
	return r, true
}

// ownSessionFile writes the client's session file for the process that runs these hooks: the test
// binary's parent, which is exactly the pid a real hook's `exec` reads.
func ownSessionFile(t *testing.T, home, sid, bridge string) string {
	t.Helper()
	dir := filepath.Join(home, ".claude", "sessions")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(dir, strconv.Itoa(os.Getppid())+".json")
	body := `{"pid":` + strconv.Itoa(os.Getppid()) + `,"sessionId":"` + sid + `","bridgeSessionId":"` + bridge + `"}`
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// SESSIONSTART REGISTERS THIS SESSION, AND ITS OWN CLOSURE PASS DOES NOT SETTLE IT AGAIN.
//
// The resumed case: closure settled the session while it was gone, and no session file names it
// (the file is not proof it is running — the payload is). Registration must reopen it and the
// sweep right after must count it live; either half missing leaves closed_at set.
func TestSessionStartRegistersAndCountsItselfLive(t *testing.T) {
	sid := "sess-resumed"
	home, store := fixtureHome(t, sid, "Read")
	dir := t.TempDir()
	tp := filepath.Join(home, ".claude", "projects", "-w", sid+".jsonl")
	in := `{"session_id":"` + sid + `","transcript_path":` + strconv.Quote(tp) + `,"cwd":` + strconv.Quote(dir) + `}`
	// A Stop reads the transcript, which is what puts the session in closure's queue at all.
	if _, stderr, code := call(t, in, dir, okStat(9), "-event", "Stop"); code != 0 {
		t.Fatalf("Stop exited %d: %s", code, stderr)
	}
	db, err := catalogue.Open(store, io.Discard)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`UPDATE session SET closed_at = 1 WHERE session_id = ?`, sid); err != nil {
		t.Fatal(err)
	}
	db.Close()

	if _, stderr, code := call(t, in, dir, okStat(9), "-event", "SessionStart"); code != 0 {
		t.Fatalf("SessionStart exited %d: %s", code, stderr)
	}
	r, ok := registeredRow(t, store, sid)
	if !ok {
		t.Fatal("SessionStart left no row for its own session")
	}
	if r.closed.Valid {
		t.Errorf("closed_at = %d after this session's own SessionStart — it was not reopened, or its own sweep closed it again", r.closed.Int64)
	}
	if r.projectDir != filepath.Dir(tp) {
		t.Errorf("project_dir = %q, want the transcript's folder %q", r.projectDir, filepath.Dir(tp))
	}
}

// THE CLOUD ID COMES FROM THIS SESSION'S OWN FILE, and only when that file names this session;
// once captured, a later hook that cannot read the file does not erase it.
func TestTheCloudIDIsTakenOnlyFromTheSessionsOwnFile(t *testing.T) {
	sid := "sess-bridge"
	home, store := fixtureHome(t, sid, "Read")
	dir := t.TempDir()
	tp := filepath.Join(home, ".claude", "projects", "-w", sid+".jsonl")
	in := `{"session_id":"` + sid + `","transcript_path":` + strconv.Quote(tp) + `,"cwd":` + strconv.Quote(dir) + `}`

	// A file at our parent's pid naming ANOTHER session: a pid is a guess until the file confirms it.
	ownSessionFile(t, home, "someone-else", "session_01WRONG")
	call(t, in, dir, okStat(9), "-event", "Stop")
	if r, _ := registeredRow(t, store, sid); r.bridge != "" {
		t.Errorf("a session file naming another session supplied the cloud id %q", r.bridge)
	}

	f := ownSessionFile(t, home, sid, "session_01RIGHT")
	call(t, in, dir, okStat(9), "-event", "SessionStart")
	if r, _ := registeredRow(t, store, sid); r.bridge != "session_01RIGHT" {
		t.Errorf("SessionStart recorded cloud id %q, want session_01RIGHT", r.bridge)
	}

	// The file is gone by SessionEnd; a Stop that cannot read it keeps what was captured.
	if err := os.Remove(f); err != nil {
		t.Fatal(err)
	}
	call(t, in, dir, okStat(9), "-event", "Stop")
	if r, _ := registeredRow(t, store, sid); r.bridge != "session_01RIGHT" {
		t.Errorf("a Stop with no session file left cloud id %q, want session_01RIGHT kept", r.bridge)
	}
}

// A PAYLOAD WITH NO transcript_path REGISTERS NO DIRECTORY — ” and never ".", which is what
// filepath.Dir makes of an empty path.
func TestARegistrationWithNoTranscriptPathRecordsNoDirectory(t *testing.T) {
	sid := "sess-nopath"
	_, store := fixtureHome(t, "another-session", "Read") // no transcript for sid at all
	dir := t.TempDir()
	in := `{"session_id":"` + sid + `","cwd":` + strconv.Quote(dir) + `}`
	if _, stderr, code := call(t, in, dir, okStat(9), "-event", "Stop"); code != 0 {
		t.Fatalf("Stop exited %d: %s", code, stderr)
	}
	r, ok := registeredRow(t, store, sid)
	if !ok {
		t.Fatal("Stop registered nothing for a session with no transcript yet")
	}
	if r.projectDir != "" {
		t.Errorf("project_dir = %q, want ''", r.projectDir)
	}
}

// A BROKEN STORE MUST NOT COST A SESSION ITS TURN. This is the contract every other failure path
// in this binary holds, and the catalogue is the newest and largest way to break it.
func TestACorruptStoreDoesNotBlockTheSession(t *testing.T) {
	sid := "sess-corrupt"
	_, store := fixtureHome(t, sid, "Read")
	if err := os.MkdirAll(filepath.Dir(store), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store, []byte("this is not a SQLite database"), 0o644); err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	in := `{"session_id":"` + sid + `","transcript_path":"/t/s.jsonl","cwd":` + strconv.Quote(dir) + `}`
	for _, ev := range []string{"Stop", "SessionEnd", "SessionStart"} {
		_, stderr, code := call(t, in, dir, okStat(9), "-event", ev)
		if code != 0 {
			t.Errorf("%s exited %d against an unreadable store — the hook must degrade, not block", ev, code)
		}
		if !strings.Contains(stderr, "capture unaffected") && !strings.Contains(stderr, "catalogue") {
			t.Errorf("%s failed silently against an unreadable store: %q", ev, stderr)
		}
	}
}

func TestSessionStartPhasesSplitFastAndSweep(t *testing.T) {
	prev := ensure
	t.Cleanup(func() { ensure = prev })
	ensureCalls := 0
	ensure = func(string) (string, error) {
		ensureCalls++
		return "", nil
	}

	// 1. -phase fast runs ensure and writes the kindSession manifest row without opening catalogue.db.
	sid := "sess-split"
	home, store := fixtureHome(t, sid, "Read")
	dir := t.TempDir()
	tp := filepath.Join(home, ".claude", "projects", "-w", sid+".jsonl")
	in := `{"session_id":"` + sid + `","transcript_path":` + strconv.Quote(tp) + `,"cwd":` + strconv.Quote(dir) + `}`
	if _, stderr, code := call(t, in, dir, okStat(9), "-event", "SessionStart", "-phase", "fast"); code != 0 {
		t.Fatalf("fast exited %d: %s", code, stderr)
	}
	if ensureCalls != 1 {
		t.Errorf("ensure calls after fast = %d, want 1", ensureCalls)
	}
	if rows := readManifest(t, dir, sid); len(rows) != 1 || rows[0].Kind != kindSession {
		t.Errorf("fast manifest rows = %+v, want 1 kindSession row", rows)
	}
	if _, err := os.Stat(store); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("fast opened or created catalogue.db (stat err=%v)", err)
	}

	// 2. -phase sweep skips ensure and manifest rows while registering cloud id, running closure, and marking retention.
	sidSweep := "sess-sweep-only"
	home2, store2 := fixtureHome(t, sidSweep, "Read")
	dir2 := t.TempDir()
	tp2 := filepath.Join(home2, ".claude", "projects", "-w", sidSweep+".jsonl")
	priorTP := filepath.Join(home2, ".claude", "projects", "-w", "sess-prior.jsonl")
	recentTS := time.Now().UTC().Add(-time.Hour).Format(time.RFC3339)
	priorLine := `{"uuid":"u1","promptId":"p1","sessionId":"sess-prior","cwd":"/w","type":"user","timestamp":"` + recentTS + `","message":{"role":"user","content":[{"type":"text","text":"go"}]}}` + "\n"
	if err := os.WriteFile(priorTP, []byte(priorLine), 0o644); err != nil {
		t.Fatal(err)
	}
	priorIn := `{"session_id":"sess-prior","transcript_path":` + strconv.Quote(priorTP) + `,"cwd":` + strconv.Quote(dir2) + `}`
	if _, stderr, code := call(t, priorIn, dir2, okStat(9), "-event", "Stop"); code != 0 {
		t.Fatalf("Stop prior exited %d: %s", code, stderr)
	}
	ownSessionFile(t, home2, sidSweep, "session_01SPLIT")
	in2 := `{"session_id":"` + sidSweep + `","transcript_path":` + strconv.Quote(tp2) + `,"cwd":` + strconv.Quote(dir2) + `}`
	if _, stderr, code := call(t, in2, dir2, okStat(9), "-event", "SessionStart", "-phase", "sweep"); code != 0 {
		t.Fatalf("sweep exited %d: %s", code, stderr)
	}
	if ensureCalls != 1 {
		t.Errorf("ensure calls after sweep = %d, want 1 (unchanged)", ensureCalls)
	}
	if rows := readManifest(t, dir2, sidSweep); len(rows) != 0 {
		t.Errorf("sweep wrote %d manifest rows, want 0: %+v", len(rows), rows)
	}
	r, ok := registeredRow(t, store2, sidSweep)
	if !ok || r.bridge != "session_01SPLIT" || r.closed.Valid {
		t.Errorf("sweep registration = %+v (ok=%v), want bridge=session_01SPLIT and open", r, ok)
	}
	prior, ok := registeredRow(t, store2, "sess-prior")
	if !ok || !prior.closed.Valid {
		t.Errorf("sweep did not close prior session = %+v (ok=%v)", prior, ok)
	}
	db, err := sql.Open("sqlite", store2)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var marked string
	if err := db.QueryRow(`SELECT value FROM meta WHERE key = ?`, catalogue.MetaRetainedOn).Scan(&marked); err != nil {
		t.Errorf("sweep did not record retention marker: %v", err)
	}

	// 3. Invalid -phase combinations exit 0, log to stderr, and write nothing.
	for _, tc := range []struct {
		event, phase string
	}{
		{"SessionStart", "bogus"},
		{"Stop", "fast"},
	} {
		_, store3 := fixtureHome(t, "sess-invalid", "Read")
		dir3 := t.TempDir()
		badIn := `{"session_id":"sess-invalid","transcript_path":"/t/i.jsonl","cwd":` + strconv.Quote(dir3) + `}`
		_, stderr, code := call(t, badIn, dir3, okStat(9), "-event", tc.event, "-phase", tc.phase)
		if code != 0 {
			t.Errorf("%s -phase %s exited %d, want 0", tc.event, tc.phase, code)
		}
		if !strings.Contains(stderr, "invalid -phase") {
			t.Errorf("%s -phase %s stderr = %q, want invalid -phase", tc.event, tc.phase, stderr)
		}
		if rows := readManifest(t, dir3, "sess-invalid"); len(rows) != 0 {
			t.Errorf("%s -phase %s wrote manifest rows: %+v", tc.event, tc.phase, rows)
		}
		if _, err := os.Stat(store3); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s -phase %s created catalogue.db (stat err=%v)", tc.event, tc.phase, err)
		}
	}
}
