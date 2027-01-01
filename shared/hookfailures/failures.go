// Package hookfailures keeps the failures a hook swallows, and says them where a human looks.
//
// # The defect this closes
//
// A hook's stdout and stderr at exit 0 reach the client's debug log and nowhere else — measured:
// a token written to stderr appears in the transcript only inside a `hook_success` record whose
// `content` is empty, in no tool result, and a live session asked straight afterwards reported it
// had received no such text. Every hook in this suite exits 0 by contract, so every failure
// reported that way was reported to nobody, for as long as it lasted.
//
// # The shape
//
// Each failure is a FIELD on a record, keyed by the STAGE that failed and the SCOPE it failed in
// (a project, a conversation, or empty for the machine), and cleared by that stage's own next
// success — so "no entry" means the stage last WORKED, never "nothing looked". A failure on an
// event the client displays nothing for is KEPT until one that does: that is what the record buys
// over speaking at the moment of failure, and five of the events in this suite display nothing.
//
// Stages declared as TTLStage (via FailTTL, such as conversation-scoped drain stages) carry an
// ExpiresAfter on the Failure itself: once shown at least once, an entry that stops failing ages
// out after its TTL on any subsequent merge, and if it recovers before ever being shown it is
// shown once as recovered and dropped immediately.
//
// An entry whose scope is a directory that no longer exists (a removed worktree) can never see its
// stage work again, so once shown it is dropped on any subsequent merge.
//
// The events that display a top-level systemMessage are SessionStart, PreToolUse, PostToolUse,
// PostToolUseFailure and Stop. Settle returns the message rather than printing it, because most
// hooks here already emit a JSON document of their own and a second top-level object would corrupt
// it: each binary merges the text into its own response, and one with nothing to emit calls Emit.
//
// SubagentStart and SubagentStop CARRY NO MESSAGE TO A HUMAN, whatever happens: neither is a
// displaying event, so nothing special is needed beyond never calling Emit on them. A failure at
// either waits for the next event that displays.
//
// THAT IS NOT THE SAME AS SILENCE. SubagentStop must emit nothing at all — an emission there
// re-invokes the seat, nine firings measured — while SubagentStart's document is a per-seat
// injection channel that a plugin may legitimately use. What this package governs is the FAULT
// channel, and a fault is never said on either.
//
// # Two hooks at once
//
// A plugin's hooks share one record and end together: two entries on one event, or two seats'
// dispatches in the same second. Whoever has something to change holds a lock BESIDE the record from
// its load to its last save, so neither writer's failure is renamed away by the other. The lock is a
// file of its own because the record is replaced by rename and removed when it empties. An invocation
// that failed at nothing and finds no record takes no lock and writes nothing. The wait is bounded by
// lockWait, because a hook holds up the call it runs on; past it the merge goes ahead without the
// lock, says so on stderr, and the last writer wins.
package hookfailures

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"

	"github.com/ctoforaday/special-circumstances/shared/pluginroot"
)

// Stage names what failed. Each stage is declared by the package that can fail it, so a new failure
// path cannot be added without naming what it is. The set is the record's key space: a reader asks
// "is the catalogue opening", never parses a message for it.
type Stage string

// NotifyEvery is how long a stage that is still failing stays unannounced after being shown. Stop
// and PreToolUse fire constantly; without it a broken machine would speak on every turn.
const NotifyEvery = 10 * time.Minute

// Schema versions failures.json.
const Schema = 1

// TTLStage pairs a Stage with a bounded-lifetime TTL (such as a single conversation) so
// FailTTL persists ExpiresAfter on the Failure itself with no process-global registry.
type TTLStage struct {
	Stage Stage
	TTL   time.Duration
}

// Failure is one entry.
type Failure struct {
	Stage Stage `json:"stage"`
	// Scope is the project a project-scoped failure happened in, and empty for a machine-scoped
	// one. It is part of the identity: a manifest that works in one project must not clear the
	// entry of another whose manifest does not.
	Scope        string        `json:"scope,omitempty"`
	Error        string        `json:"error"`
	Event        string        `json:"event"` // the hook event that last hit it
	Since        time.Time     `json:"since"` // first failure since the stage last worked
	Last         time.Time     `json:"last"`
	Notified     time.Time     `json:"notified,omitzero"`  // last time a displaying event showed it
	Recovered    time.Time     `json:"recovered,omitzero"` // set when a TTL stage recovered before being shown
	ExpiresAfter time.Duration `json:"expires_after,omitempty"`
}

// Record is the file's shape.
type Record struct {
	Schema   int       `json:"schema"`
	Failures []Failure `json:"failures"`
}

type key struct {
	stage Stage
	scope string
}

func (f Failure) key() key { return key{f.Stage, f.Scope} }

// Recorder collects one invocation's outcomes and settles them into the record at the end.
//
// IT IS SHARED BY CONCURRENT UNITS, so its maps are guarded: prosthetic-conscience's hookunit fans
// an event's units out over goroutines, and every one of them records — which crashed the process
// with "concurrent map writes" the first time a second unit was wired in. A hook that PANICS is
// worse than the silence this package exists to end, so the lock is not optional and the race
// detector runs over this in CI.
type Recorder struct {
	mu        sync.Mutex
	plugin    string
	speaker   string
	event     string
	now       time.Time
	stderr    io.Writer
	failed    map[key]string
	failedTTL map[key]time.Duration
	worked    map[key]bool
}

// New starts a recorder for one hook invocation.
//
// plugin names the record's DIRECTORY, and is the plugin because a plugin's binaries share one
// record: a session wants one message listing what is broken, not one per binary. speaker names the
// BINARY, and is what every line and message it writes is prefixed with, because the debug log and
// the human both need to know which of a plugin's hooks is talking. event decides whether anything
// can be said at all.
func New(plugin, speaker, event string, now time.Time, stderr io.Writer) *Recorder {
	return &Recorder{plugin: plugin, speaker: speaker, event: event, now: now, stderr: stderr,
		failed: map[key]string{}, worked: map[key]bool{}}
}

// Fail says the failure on stderr, for the debug log, and records it.
func (r *Recorder) Fail(s Stage, detail string) { r.FailIn(s, "", detail) }

// OK records that a stage worked: non-TTL entries and already-shown TTL entries clear immediately,
// while an un-shown TTL entry is marked Recovered so the next displaying event reports it once and
// drops it.
func (r *Recorder) OK(s Stage) { r.OKIn(s, "") }

// FailIn records a failure for a stage whose entries are per scope (with no TTL).
func (r *Recorder) FailIn(s Stage, scope, detail string) {
	r.recordFail(s, scope, detail, 0)
}

// FailTTL records a failure for a TTLStage, persisting its TTL on the Failure itself so
// any plugin hook on any event or harness prunes it after TTL past Last once shown.
func (r *Recorder) FailTTL(s TTLStage, scope, detail string) {
	r.recordFail(s.Stage, scope, detail, s.TTL)
}

// OKTTL records that a TTLStage worked in scope (delegating to OKIn without exposing the raw Stage).
func (r *Recorder) OKTTL(s TTLStage, scope string) {
	r.OKIn(s.Stage, scope)
}

func (r *Recorder) recordFail(s Stage, scope, detail string, ttl time.Duration) {
	r.mu.Lock()
	defer r.mu.Unlock()
	fmt.Fprintln(r.stderr, r.speaker+": "+detail)
	k := key{s, scope}
	r.failed[k] = detail
	if r.failedTTL == nil {
		r.failedTTL = map[key]time.Duration{}
	}
	r.failedTTL[k] = ttl
}

// OKIn records that stage s worked in scope. Non-TTL entries and already-shown TTL entries clear
// immediately; a TTL entry that has not yet been shown is marked Recovered so the next displaying
// event reports it once as recovered and drops it.
func (r *Recorder) OKIn(s Stage, scope string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.worked[key{s, scope}] = true
}

// Failed reports whether anything failed in this invocation, for a caller that must know before it
// composes its response.
func (r *Recorder) Failed() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.failed) > 0
}

// Displays reports whether the client shows a top-level systemMessage from this hook event.
func Displays(event string) bool {
	switch event {
	case "SessionStart", "PreToolUse", "PostToolUse", "PostToolUseFailure", "Stop":
		return true
	}
	return false
}

// Path is the record's location: beside the plugin's state, never inside a directory a failure may
// be about — a catalogue directory that cannot be created must not take its own failure record down
// with it.
func Path(plugin string) (string, error) {
	if x := os.Getenv("XDG_STATE_HOME"); x != "" {
		return filepath.Join(x, "special-circumstances", plugin, "failures.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("no home directory: %w", err)
	}
	return filepath.Join(home, ".local", "state", "special-circumstances", plugin, "failures.json"), nil
}

// Settle merges this invocation into the record and returns the message the caller should show, or
// "" when there is nothing due or the event displays nothing.
//
// It RETURNS the text rather than printing it: a hook that already emits a JSON document must merge
// this into that document's systemMessage field, because two top-level objects on stdout are not a
// response. Emit is for a hook with nothing else to say.
func (r *Recorder) Settle() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	path, pathErr := Path(r.plugin)
	if pathErr == nil {
		if r.nothingToDo(path) {
			return ""
		}
		defer r.hold(path)()
	}
	rec, persistErr := r.merge(path, pathErr)
	if persistErr != nil {
		// NO RECORD, SO NO THROTTLE: say what this invocation saw, and why it could not be kept.
		fmt.Fprintf(r.stderr, "%s: failure record not kept: %v\n", r.speaker, persistErr)
		if !Displays(r.event) || len(r.failed) == 0 {
			return ""
		}
		var due []Failure
		for k, d := range r.failed {
			due = append(due, Failure{Stage: k.stage, Scope: k.scope, Error: d, Event: r.event, Since: r.now, Last: r.now})
		}
		sortFailures(due)
		return render(r.speaker, due, "", persistErr)
	}
	if !Displays(r.event) {
		return ""
	}
	var due []Failure
	remaining := rec.Failures[:0]
	for _, f := range rec.Failures {
		if !f.Recovered.IsZero() {
			// Recovered before ever being shown: report once as recovered and drop immediately.
			due = append(due, f)
			continue
		}
		if r.due(f) {
			f.Notified = r.now
			due = append(due, f)
		}
		remaining = append(remaining, f)
	}
	rec.Failures = remaining
	if len(due) == 0 {
		return ""
	}
	if err := save(path, rec); err != nil {
		fmt.Fprintf(r.stderr, "%s: failure record not kept: %v\n", r.speaker, err)
	}
	return render(r.speaker, due, path, nil)
}

// Persist merges this invocation into the record and says NOTHING — and, unlike a Settle whose
// message is thrown away, marks nothing as said.
//
// That difference is the whole method. A caller that cannot speak on this call — no project root,
// so no stdout at all; or a response that just failed to write — used to call Settle and discard the
// result. On a displaying event Settle stamps every due entry as NOTIFIED, so the discarded message
// counted as shown: the human was never told, and the entry then sat out the full quiet period
// before anything would try again. Persist keeps the record and leaves the telling to the next call
// that can.
func (r *Recorder) Persist() {
	r.mu.Lock()
	defer r.mu.Unlock()
	path, pathErr := Path(r.plugin)
	if pathErr == nil {
		if r.nothingToDo(path) {
			return
		}
		defer r.hold(path)()
	}
	if _, err := r.merge(path, pathErr); err != nil {
		fmt.Fprintf(r.stderr, "%s: failure record not kept: %v\n", r.speaker, err)
	}
}

// Emit writes the one top-level object a hook with no document of its own uses to speak. It writes
// nothing for an empty message, because silence is a valid response and an empty object is not.
func Emit(stdout io.Writer, msg string) {
	if msg == "" {
		return
	}
	b, err := json.Marshal(struct {
		SystemMessage string `json:"systemMessage"`
	}{msg})
	if err != nil {
		return
	}
	fmt.Fprintln(stdout, string(b))
}

// StageEnsure is the version check a SessionStart hook runs through Ensure: a binary set that is not
// this plugin's own release, and the fetch that heals it.
const StageEnsure Stage = "ensure"

// Ensure runs this plugin's `fetch-bin.sh ensure <event>` — are the installed binaries this plugin's
// own release, and if not, start the fetch — and returns what it would have said.
//
// ONE ENTRY ANSWERS SESSIONSTART IN EACH PLUGIN: two would be two processes answering one event, and
// either could speak. A plugin that has its own SessionStart binary calls this from it and merges the message into its ONE response;
// a plugin with none keeps the check as its SessionStart entry. fetch-bin.sh stays the one
// implementation of the check, the fetch and the throttle on what it says.
//
// Outside a plugin hook — neither CLAUDE_PLUGIN_ROOT nor PLUGIN_ROOT is set and the binary's
// grandparent carries no plugin marker — there is nothing to ensure and it returns nothing.
// Whether the root is a development checkout, which is never healed, is fetch-bin.sh's question too:
// it refuses there and says nothing on stdout, so Ensure returns nothing.
func Ensure(event string) (string, error) {
	return ensureWith(event, os.Executable)
}

func ensureWith(event string, executable func() (string, error)) (string, error) {
	root := pluginroot.Resolve(os.Getenv("CLAUDE_PLUGIN_ROOT"), os.Getenv("PLUGIN_ROOT"), executable)
	if root == "" {
		return "", nil
	}
	script := filepath.Join(root, "hooks", "fetch-bin.sh")
	if _, err := os.Stat(script); err != nil {
		return "", fmt.Errorf("the version check cannot run, so a stale binary would stay: %w", err)
	}
	out, err := exec.Command("sh", script, "ensure", event).Output()
	if err != nil {
		return "", fmt.Errorf("fetch-bin.sh ensure %s: %w", event, err)
	}
	line := strings.TrimSpace(string(out))
	if line == "" {
		return "", nil
	}
	var doc struct {
		SystemMessage string `json:"systemMessage"`
	}
	if err := json.Unmarshal([]byte(line), &doc); err == nil && doc.SystemMessage != "" {
		return doc.SystemMessage, nil
	}
	var agyDoc struct {
		InjectSteps []struct {
			SystemMessage struct {
				SystemMessage string `json:"systemMessage"`
			} `json:"systemMessage"`
		} `json:"injectSteps"`
	}
	if err := json.Unmarshal([]byte(line), &agyDoc); err == nil && len(agyDoc.InjectSteps) > 0 {
		return agyDoc.InjectSteps[0].SystemMessage.SystemMessage, nil
	}
	return "", fmt.Errorf("fetch-bin.sh ensure %s printed %q, which is not the message document it speaks in", event, line)
}

// JoinMessages is two messages as the one a response carries: either alone, or both, a blank line
// apart.
func JoinMessages(a, b string) string {
	switch {
	case a == "":
		return b
	case b == "":
		return a
	}
	return a + "\n\n" + b
}

// lockWait bounds how long an invocation waits for the record. A holder keeps it for two small file
// writes, so a wait this long means a holder that is stopped, not one that is busy. A variable so a test can outwait
// a crowd no plugin has.
var lockWait = 2 * time.Second

// hold takes the record's lock and returns its release. A lock that cannot be had is said on stderr and
// not waited for further: a hook that hung on its own fault channel would be worse than an entry lost.
func (r *Recorder) hold(path string) (release func()) {
	ctx, cancel := context.WithTimeout(context.Background(), lockWait)
	defer cancel()
	err := os.MkdirAll(filepath.Dir(path), 0o700)
	lock := flock.New(path + ".lock")
	if err == nil {
		_, err = lock.TryLockContext(ctx, 5*time.Millisecond)
	}
	if err != nil {
		fmt.Fprintf(r.stderr, "%s: the failure record is merged without its lock: %v\n", r.speaker, err)
		return func() {}
	}
	return func() { _ = lock.Unlock() }
}

// nothingToDo reports that this invocation failed at nothing and there is no record for it to clear or to
// say. IT ASKS WHETHER THE RECORD EXISTS AND NEVER OPENS IT: on Windows an open file cannot be replaced by
// rename, so reading it outside the lock makes the holder's save fail.
func (r *Recorder) nothingToDo(path string) bool {
	if len(r.failed) > 0 {
		return false
	}
	_, err := os.Stat(path)
	return errors.Is(err, fs.ErrNotExist)
}

// due reports whether a displaying event says f now: one that recovered before it was shown, one never
// shown, or one whose quiet period is over.
func (r *Recorder) due(f Failure) bool {
	return !f.Recovered.IsZero() || f.Notified.IsZero() || r.now.Sub(f.Notified) >= NotifyEvery
}

// merge loads the record, applies this invocation and saves it when anything changed.
func (r *Recorder) merge(path string, pathErr error) (Record, error) {
	if pathErr != nil {
		return Record{}, pathErr
	}
	rec, err := load(path)
	replacing := false
	var unreadable errUnreadable
	switch {
	case errors.As(err, &unreadable):
		// Replaced, not kept broken: an unreadable record would otherwise disable the throttle for
		// good. What it held is lost; any stage still failing is recorded again as it fails.
		fmt.Fprintf(r.stderr, "%s: replacing the failure record: %v\n", r.speaker, err)
		replacing = true
	case err != nil:
		return Record{}, err
	}
	rec, changed := r.apply(rec)
	if changed || replacing {
		if err := save(path, rec); err != nil {
			return rec, err
		}
	}
	return rec, nil
}

// apply is rec with this invocation's outcomes in it, and whether that changed anything.
func (r *Recorder) apply(rec Record) (_ Record, changed bool) {
	kept := rec.Failures[:0]
	for _, f := range rec.Failures {
		_, failedNow := r.failed[f.key()]
		if !failedNow {
			if r.worked[f.key()] {
				if f.ExpiresAfter == 0 || !f.Notified.IsZero() {
					changed = true
					continue
				}
				if f.Recovered.IsZero() {
					f.Recovered = r.now
					changed = true
				}
			}
			if f.ExpiresAfter > 0 && !f.Notified.IsZero() && !f.Last.IsZero() && r.now.Sub(f.Last) >= f.ExpiresAfter {
				changed = true
				continue
			}
			if !f.Notified.IsZero() && scopeGone(f.Scope) {
				changed = true
				continue
			}
		}
		kept = append(kept, f)
	}
	rec.Failures = kept
	for k, d := range r.failed {
		i := slices.IndexFunc(rec.Failures, func(f Failure) bool { return f.key() == k })
		if i < 0 {
			rec.Failures = append(rec.Failures, Failure{Stage: k.stage, Scope: k.scope, Since: r.now})
			i = len(rec.Failures) - 1
		}
		f := &rec.Failures[i]
		if !f.Recovered.IsZero() {
			// The stage had worked since its previous failure, so this is a fresh failure run.
			f.Since = r.now
			f.Recovered = time.Time{}
		}
		f.Error, f.Event, f.Last = d, r.event, r.now
		f.ExpiresAfter = r.failedTTL[k]
		changed = true
	}
	sortFailures(rec.Failures)
	return rec, changed
}

// scopeGone reports a scope that is a directory path and is not there. A scope that is not an
// absolute path (a conversation, a unit's name) is never gone, and neither is one the stat could not
// answer for: only a definite absence drops an entry.
func scopeGone(scope string) bool {
	if !filepath.IsAbs(scope) {
		return false
	}
	_, err := os.Stat(scope)
	return errors.Is(err, fs.ErrNotExist)
}

// load reads the record; an absent file is an empty record. A file that does not parse is an ERROR
// alongside the empty record, never a silent empty record: merge says so and replaces it.
func load(path string) (Record, error) {
	rec := Record{Schema: Schema}
	b, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return rec, nil
	}
	if err != nil {
		return rec, err
	}
	var got Record
	if err := json.Unmarshal(b, &got); err != nil || got.Schema != Schema {
		return rec, errUnreadable{path: path, err: err, schema: got.Schema}
	}
	rec.Failures = got.Failures
	return rec, nil
}

type errUnreadable struct {
	path   string
	err    error
	schema int
}

func (e errUnreadable) Error() string {
	if e.err != nil {
		return fmt.Sprintf("%s does not parse: %v", e.path, e.err)
	}
	return fmt.Sprintf("%s has schema %d, want %d", e.path, e.schema, Schema)
}

// save replaces the record by rename, so a reader never sees a half-written file. An empty record
// removes the file.
func save(path string, rec Record) error {
	if len(rec.Failures) == 0 {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
		return nil
	}
	rec.Schema = Schema
	b, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), "failures-*.json")
	if err != nil {
		return err
	}
	if _, err := tmp.Write(append(b, '\n')); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	if err := os.Rename(tmp.Name(), path); err != nil {
		_ = os.Remove(tmp.Name())
		return err
	}
	return nil
}

func sortFailures(fs []Failure) {
	slices.SortFunc(fs, func(a, b Failure) int {
		return cmp.Or(cmp.Compare(a.Stage, b.Stage), cmp.Compare(a.Scope, b.Scope))
	})
}

func render(speaker string, due []Failure, path string, persistErr error) string {
	var b strings.Builder
	var failing, recovered int
	ages := ""
	for _, f := range due {
		if f.Recovered.IsZero() {
			failing++
			if f.ExpiresAfter > 0 {
				ages = " (or, for one with a time limit, ages out once shown)"
			}
		} else {
			recovered++
		}
	}
	switch {
	case failing > 0 && recovered > 0:
		fmt.Fprintf(&b, "%s: %d stage(s) failing, %d recovered — the session is unaffected; what it records is not:", speaker, failing, recovered)
	case failing == 0 && recovered == 1:
		fmt.Fprintf(&b, "%s: 1 stage failed and has since worked — the session is unaffected; what it recorded may not be:", speaker)
	case failing == 0:
		fmt.Fprintf(&b, "%s: %d stages failed and have since worked — the session is unaffected; what they recorded may not be:", speaker, recovered)
	default:
		fmt.Fprintf(&b, "%s: %d stage(s) failing — the session is unaffected; what it records is not:", speaker, failing)
	}
	for _, f := range due {
		where := ""
		if f.Scope != "" {
			where = " in " + f.Scope
		}
		if !f.Recovered.IsZero() {
			fmt.Fprintf(&b, "\n- %s%s: %s (failed at %s, has since worked at %s)",
				f.Stage, where, f.Error, f.Since.UTC().Format(time.RFC3339), f.Recovered.UTC().Format(time.RFC3339))
		} else {
			fmt.Fprintf(&b, "\n- %s%s: %s (failing since %s, last at %s)",
				f.Stage, where, f.Error, f.Since.UTC().Format(time.RFC3339), f.Event)
		}
	}
	switch {
	case persistErr != nil:
		fmt.Fprintf(&b, "\nThis is shown on every displaying event while it lasts: the failure record cannot be kept (%v).", persistErr)
	case failing == 0:
		fmt.Fprintf(&b, "\nRecord: %s. Each recovered entry above has been cleared.", path)
	case recovered > 0:
		fmt.Fprintf(&b, "\nRecord: %s. Each recovered entry above has been cleared; each failing entry clears when its stage next works%s and is shown again after %d minutes.",
			path, ages, int(NotifyEvery.Minutes()))
	default:
		fmt.Fprintf(&b, "\nRecord: %s. Each entry clears when its stage next works%s; a failing stage is shown again after %d minutes.",
			path, ages, int(NotifyEvery.Minutes()))
	}
	return b.String()
}
