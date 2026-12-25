package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
	"github.com/ctoforaday/special-circumstances/shared/progpath"
)

// EVERYTHING HERE IS BEST-EFFORT, AND EVERY FAILURE IS RECORDED BY STAGE.
//
// A hook that cannot write its store must never cost a session its turn — the contract
// `appendRow` has held since this binary existed. Every failure below is swallowed with the exit
// code unaffected, and goes to the report: stderr, plus failures.json and the systemMessage a
// displaying event shows (see failures.go). Each stage's success clears its own entry.
//
// AND `Stop`/`SessionEnd` WRITE ZERO MANIFEST ROWS. main.go's final line routes every
// non-`SessionStart` event to `appendRow(buildRow(...))`, a seat row. A `Stop` binding that merely
// added ingest without leaving that path would write one `event-names-no-seat` row per turn into
// the manifest — inflating the very population #189 measured. These are explicit branches for
// that reason, not a fall-through.

// openCatalogue also checks, on every open, whether the store was rebuilt empty and not backfilled
// since. Open's own rebuild notice goes to stderr, which a hook's user never sees, and the first
// open after an upgrade is almost always a hook's — so the markers are read here and recorded.
func openCatalogue(r *report) *sql.DB {
	dir, err := catalogue.DefaultDir()
	if err != nil {
		r.fail(stageOpen, fmt.Sprintf("catalogue unavailable: %v (capture unaffected)", err))
		return nil
	}
	db, err := catalogue.Open(filepath.Join(dir, "catalogue.db"), r.stderr)
	if err != nil {
		r.fail(stageOpen, fmt.Sprintf("catalogue unavailable: %v (capture unaffected)", err))
		return nil
	}
	r.ok(stageOpen)
	switch at, from, pending, err := catalogue.RebuildPending(db); {
	case err != nil:
		r.fail(stageBackfill, fmt.Sprintf("catalogue rebuild markers unreadable: %v", err))
	case pending:
		r.fail(stageBackfill, fmt.Sprintf("the catalogue was rebuilt empty at %s (it was stamped %d) and has not been backfilled since — run `%s backfill`",
			at.Format(time.RFC3339), from, progpath.Of("telepathy")))
	default:
		r.ok(stageBackfill)
	}
	return db
}

func projectsRoot() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "projects")
}

// ingestForSession brings one session's transcripts up to date. Called at SessionEnd, which only
// ingests: the session file the registration reads is already gone by then.
func ingestForSession(sessionID string, r *report) {
	if sessionID == "" {
		return
	}
	db := openCatalogue(r)
	if db == nil {
		return
	}
	defer db.Close()
	root := projectsRoot()
	brainDirs := catalogue.DefaultAntigravityBrainDirs()
	files, err := catalogue.SessionTranscriptFilesMulti(root, brainDirs, sessionID)
	if err != nil {
		r.fail(stageEnumerate, fmt.Sprintf("catalogue: enumerating transcripts: %v (capture unaffected)", err))
		return
	}
	r.ok(stageEnumerate)
	for _, f := range files {
		if _, err := catalogue.IngestFile(db, f); err != nil {
			r.fail(stageIngest, fmt.Sprintf("catalogue: %v (capture unaffected)", err))
			return
		}
	}
	r.ok(stageIngest)
}

// atStop runs at every turn end: ONE open, then the registration, then the ingest. Registering
// here as well as at SessionStart is what keeps a session resumed after closure reopened, and
// catches the cloud id of a session whose SessionStart ran before capture was installed.
func atStop(in hookInput, r *report) {
	if in.SessionID == "" {
		return
	}
	db := openCatalogue(r)
	if db == nil {
		return
	}
	defer db.Close()
	register(db, in, r)
	if in.TranscriptPath != "" {
		tf := catalogue.TranscriptFile{
			Path:      in.TranscriptPath,
			SessionID: in.SessionID,
			AgentID:   in.AgentID,
			Engine:    in.Engine,
		}
		if _, err := catalogue.IngestFile(db, tf); err != nil {
			r.fail(stageIngest, fmt.Sprintf("catalogue: %v (capture unaffected)", err))
		} else {
			r.ok(stageIngest)
		}
	}
	root := projectsRoot()
	brainDirs := catalogue.DefaultAntigravityBrainDirs()
	ingestInto(db, root, brainDirs, in.SessionID, r)
}

// register records this session as running (catalogue.RegisterSession). Best-effort, like
// everything here: a failure is reported and the hook's exit code is untouched.
func register(db *sql.DB, in hookInput, r *report) {
	if in.SessionID == "" {
		return
	}
	bridge := ""
	if home, err := os.UserHomeDir(); err == nil {
		bridge = bridgeIDFor(filepath.Join(home, ".claude", "sessions"), os.Getppid(), in.SessionID)
	}
	pDir := projectDirOf(in.TranscriptPath, in.CWD)
	if err := catalogue.RegisterSession(db, in.SessionID, pDir, bridge, time.Now()); err != nil {
		r.fail(stageRegister, fmt.Sprintf("%v (capture unaffected)", err))
		return
	}
	r.ok(stageRegister)
}

// projectDirOf is the folder the session's transcript lives in, or ” — NEVER ".", which is what
// filepath.Dir makes of an empty path and which would then read as a directory.
func projectDirOf(transcriptPath, cwd string) string {
	if transcriptPath == "" {
		return ""
	}
	clean := filepath.Clean(filepath.Dir(transcriptPath))
	if strings.Contains(transcriptPath, "/brain/") {
		if cwd != "" {
			return cwd
		}
		if strings.HasSuffix(clean, filepath.Join(".system_generated", "logs")) {
			return filepath.Clean(filepath.Join(clean, "..", ".."))
		}
	}
	return clean
}

// bridgeIDFor reads the Remote Control cloud id from THIS session's own file.
//
// The file is `<sessionsDir>/<ppid>.json`: the hook command `exec`s this binary, so its parent is
// the client process that fired the hook, and the client names each session file by its pid. The
// id is taken ONLY when that file's sessionId is the payload's — a pid is a guess until the file
// confirms it, and a cloud id attributed to the wrong session would send a reattach to someone
// else's conversation. Any miss is ”, which RegisterSession never lets overwrite a known id.
func bridgeIDFor(sessionsDir string, ppid int, sessionID string) string {
	body, err := os.ReadFile(filepath.Join(sessionsDir, strconv.Itoa(ppid)+".json"))
	if err != nil {
		return ""
	}
	var sf catalogue.SessionFile
	if json.Unmarshal(body, &sf) != nil || sf.SessionID != sessionID {
		return ""
	}
	return sf.BridgeSessionID
}

// ingestInto reads every transcript file of one session into an open store. It enumerates that
// session's files only (catalogue.SessionTranscriptFilesMulti): this runs at every turn end, and the
// sweep's walk of the whole tree belongs to SessionStart.
func ingestInto(db *sql.DB, root string, brainDirs []string, sessionID string, r *report) {
	files, err := catalogue.SessionTranscriptFilesMulti(root, brainDirs, sessionID)
	if err != nil {
		r.fail(stageEnumerate, fmt.Sprintf("catalogue: enumerating transcripts: %v (capture unaffected)", err))
		return
	}
	r.ok(stageEnumerate)
	for _, f := range files {
		if _, err := catalogue.IngestFile(db, f); err != nil {
			r.fail(stageIngest, fmt.Sprintf("catalogue: %v (capture unaffected)", err))
			return
		}
	}
	r.ok(stageIngest)
}

// sweep runs at SessionStart: closure on EVERY invocation, retention at most once a UTC day.
//
// The two are separate because they cost differently — a closure tail read measured 2.4 ms, a
// retention DELETE 325 ms — and conflating them made an earlier draft of the design claim both
// "the next SessionStart resolves it" and "a no-op on every SessionStart but the first of a day".
//
// THIS SESSION REGISTERS FIRST AND COUNTS ITSELF LIVE. Registration reopens a resumed session that
// closure had settled; the closure pass right after it must then not settle it again, and the
// session's own file is not proof of that — so the payload's id joins the live set directly.
func sweep(in hookInput, sweepNow time.Time, r *report) {
	reapLedgerSweep(sweepNow, r)
	root := projectsRoot()
	if root == "" {
		return
	}
	db := openCatalogue(r)
	if db == nil {
		return
	}
	defer db.Close()
	register(db, in, r)

	brainDirs := catalogue.DefaultAntigravityBrainDirs()
	files, err := catalogue.TranscriptFilesMulti(root, brainDirs)
	if err != nil {
		r.fail(stageEnumerate, fmt.Sprintf("catalogue: enumerating transcripts: %v (capture unaffected)", err))
		return
	}
	r.ok(stageEnumerate)
	home, _ := os.UserHomeDir()
	live := map[string]bool{}
	if in.SessionID != "" {
		live[in.SessionID] = true
	}
	if sfs, err := catalogue.ReadSessionFiles(filepath.Join(home, ".claude", "sessions")); err == nil {
		for _, sf := range sfs {
			live[sf.SessionID] = true
		}
	}
	for convID := range catalogue.ActiveAntigravitySessions() {
		live[convID] = true
	}
	lim := catalogue.DefaultLimits()
	if st, err := catalogue.Closure(db, files, live, lim); err != nil {
		r.fail(stageClosure, fmt.Sprintf("catalogue closure: %v (capture unaffected)", err))
	} else {
		r.ok(stageClosure)
		if st.Deferred > 0 {
			// SAID OUT LOUD: a backlog that drains silently is indistinguishable from an empty queue.
			// Routine, not a failure: it stays on stderr and is never shown.
			fmt.Fprintf(r.stderr, "gray-area-capture: catalogue closed %d session(s), %d deferred to the next SessionStart\n",
				st.SessionsShut, st.Deferred)
		}
	}
	now := time.Now()
	if catalogue.DueForRetention(db, now) {
		// THE DAILY LOOK AT THE DISK rides the daily half: a stat per transcript the store names is
		// cheap, and a day is finer than the client's own cleanup, which runs when a client starts.
		if _, err := catalogue.MarkGone(db, now); err != nil {
			r.fail(stageRetention, fmt.Sprintf("catalogue gone transcripts: %v (capture unaffected)", err))
			return
		}
		if _, err := catalogue.Retain(db, lim, now, live); err != nil {
			r.fail(stageRetention, fmt.Sprintf("catalogue retention: %v (capture unaffected)", err))
			return
		}
		r.ok(stageRetention)
		if err := catalogue.MarkRetained(db, now); err != nil {
			r.fail(stageRetentionMarker, fmt.Sprintf("catalogue retention marker: %v", err))
			return
		}
		r.ok(stageRetentionMarker)
	}
}
