// sc-checkpoint-seal is a prosthetic-conscience seal hook (Go binary), registered
// on three events: PreCompact, SessionEnd and SubagentStop.
//
// Contract (Design by Contract):
//
//	BEFORE a seam — a compaction, a session ending, or a seat finishing — it MUST
//	seal the live CHECKPOINT.md to an immutable snapshot and prune the snapshot
//	directory to a bounded size.
//	A compaction or a session end that names an agent is THAT AGENT'S seam: it MUST
//	act on the note only when the note's own agent_id names the same agent
//	(checkpoint.Note.AnothersSeam), and otherwise do nothing — no snapshot, no row,
//	no check, no steer. A subagent's own compaction fires PreCompact with its
//	agent_id beside the parent's session_id, so the session id cannot tell that seam
//	from the session's. A seat finishing is the session's seam as well as the seat's:
//	SubagentStop seals the live note whoever wrote it, keyed by the seat.
//	During the seal it MUST stay cheap and idempotent — auto-compaction thrashes
//	under context pressure (measured: three compactions in three turns), so this
//	hook can fire repeatedly in seconds.
//	AFTER sealing, ON PreCompact ONLY, it MAY emit compact instructions on stdout,
//	which the harness appends as the summarizer's custom instructions (measured: a
//	marker emitted here survived into 2/2 summaries).
//	It MUST NOT block anything — every path exits 0, because blocking would wedge
//	the session it is trying to protect.
//
// # Why three events, and why one binary
//
// Compaction is not the only seam. A session that ends WITHOUT ever compacting
// left nothing behind at all, and `SessionEnd.reason` is `other` for a headless
// `claude -p` run — not one of the interactive reasons — so a seal matching only
// `clear`/`logout`/`prompt_input_exit` never fires in exactly the sessions with
// no human watching. A subagent finishing is the same seam one level down, and
// `SubagentStop` is where a seat's `agent_id` and its trajectory are both in hand.
//
// CORRECTION 2026-08-15 (spike §7, #290): this said "the ONLY point". `PreToolUse`
// also carries `agent_id` — measured on 9 of 9 subagent calls across three tool
// types, stable within an agent and distinct across concurrent ones, and
// byte-identical to the id the same agent reports at `SubagentStop`. What is
// unique to `SubagentStop` is the TRAJECTORY, not the identity. That distinction
// is the whole mechanism #290 needs: a key known before a seat's first call, and
// still valid when it finishes.
//
// One binary rather than three because it is one responsibility — seal the note
// — at three trigger points, over identical snapshot, prune and note-location
// logic. Three near-identical binaries drift; the differences that matter are
// small enough to be data.
//
// # Steering is PreCompact-only, deliberately
//
// The instruction it emits REINFORCES, never INTRODUCES. Asking a summarizer to
// preserve content with no basis in the conversation is indistinguishable from
// prompt injection, and it says so in the summary — which then lands in the
// restored context. So this hook names only categories the live note actually
// carries, and never pastes the note's text into the instruction.
//
// The same reasoning bans it on the other two events outright. `SubagentStop`
// stdout reaches a seat mid-flight; an instruction there is a directive the seat
// never established, which is the rule sc-checkpoint-restore ships a test for.
// `SessionEnd` has nothing left to steer. Only PreCompact has a summarizer to
// address, so only PreCompact speaks.
//
// # How it knows which event fired
//
// From `-event`, passed explicitly by hooks.json, with the payload's
// `hook_event_name` as a fallback.
//
// When this was written the field was UNVERIFIED — the spike had never recorded
// whether hook input carries it — so the flag was made the authority rather than
// building on a guess. Measured 2026-07-29 (hook-surface-spike.md §6): the field
// IS present, on every event checked. The design does not change, because the
// reason for it was never doubt about the field: an explicit flag is the only
// source that cannot drift, and a stale hooks.json remains the only way to reach
// an unflagged invocation. What changed is that the fallback is now known to work
// rather than hoped to.
// Absent both, it seals and stays SILENT — sealing is harmless anywhere, emitting
// instructions is not, so the conservative default is the quiet one.
//
// See plans/context-checkpointing.md and plans/hook-surface-spike.md.
package checkpointseal

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/checkpoint"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/freshness"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hookenv"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hookmain"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/transcript"
	"github.com/ctoforaday/special-circumstances/shared/hookcore"
	"github.com/ctoforaday/special-circumstances/shared/hookfailures"
)

// keepSnapshots bounds the snapshot directory. Recovery reads the newest; older
// ones are history, and an unbounded collection is the resource-ballooning failure
// this design has already hit once in a memory file.
const keepSnapshots = 10

type hookInput struct {
	SessionID          string `json:"session_id"`
	TranscriptPath     string `json:"transcript_path"`
	CWD                string `json:"cwd"`
	Trigger            string `json:"trigger"`             // PreCompact: "manual" | "auto"
	CustomInstructions string `json:"custom_instructions"` // manual /compact only
	AgentID            string `json:"agent_id"`
	// AgentTranscriptPath is the SEAT'S OWN transcript, distinct from the parent's.
	// Measured by gray-area's Phase 0 spike (plans/hook-surface-spike.md): SubagentStop
	// carries it, and it resolves to a real per-seat file. Without it a SubagentStop seal
	// reads the PARENT's transcript and attributes the whole session's writes to the seat.
	AgentTranscriptPath string `json:"agent_transcript_path"`
	AgentType           string `json:"agent_type"` // SubagentStop
	Reason              string `json:"reason"`     // SessionEnd: clear|logout|prompt_input_exit|other
	HookEventName       string `json:"hook_event_name"`

	// BackgroundTasks and SessionCrons are POINTERS on purpose. Measured
	// (hook-surface-spike.md §12): SubagentStop carries these keys and populates them,
	// while PreCompact and SessionEnd do not carry them AT ALL. Decoding into a plain
	// slice maps "absent" and "[]" to the same nil, which would report "no background
	// work" for an event that cannot answer the question. A pointer keeps the two
	// apart, and countHandles turns that into handles_measured.
	BackgroundTasks *json.RawMessage `json:"background_tasks"`
	SessionCrons    *json.RawMessage `json:"session_crons"`
}

// The events this binary is registered on.
const (
	EvPreCompact   = "PreCompact"
	EvSessionEnd   = "SessionEnd"
	EvSubagentStop = "SubagentStop"
)

// Unexported aliases keep the existing body and its tests unchanged.
const (
	evPreCompact   = EvPreCompact
	evSessionEnd   = EvSessionEnd
	evSubagentStop = EvSubagentStop
)

// binaryFor maps a sealing event to the shim that serves it. One binary per event
// (#201 step 3), so this is a total function over the three and falls back to the
// package name only for an unlabelled invocation, which seals silently anyway.
func binaryFor(event string) string {
	switch event {
	case evPreCompact:
		return "sc-precompact"
	case evSessionEnd:
		return "sc-sessionend"
	case evSubagentStop:
		return "sc-subagentstop"
	}
	return "sc-checkpoint-seal"
}

// resolveEvent picks the event name: the explicit flag, then the payload field
// if the client happens to send one, then "" — which seals silently.
//
// The flag wins because it is the only source verified to exist: hooks.json
// writes it. The payload field is a convenience for a stale hooks.json during a
// version skew, never a dependency.
func resolveEvent(flagEvent string, in hookInput) string {
	if flagEvent != "" {
		return flagEvent
	}
	return in.HookEventName
}

// occasion is the seal's reason-for-firing, recorded in the snapshot name and
// stamp so a reader can tell a compaction seal from a session's last words.
// Never empty: an unlabelled seal is one nobody can interpret later.
func occasion(event string, in hookInput) string {
	switch event {
	case evSessionEnd:
		if in.Reason != "" {
			return "end-" + in.Reason
		}
		return "end"
	case evSubagentStop:
		if in.AgentType != "" {
			return "seat-" + in.AgentType
		}
		return "seat"
	case evPreCompact:
		if in.Trigger != "" {
			return in.Trigger
		}
		return "compact"
	}
	if in.Trigger != "" {
		return in.Trigger
	}
	return "unknown"
}

// sectionPhrase maps a checkpoint heading to what the summarizer is asked to keep.
// Order is the emission order: most-dropped first.
var sectionPhrase = []struct{ heading, phrase string }{
	{"Validation loop", "the validation loop — every command verbatim, in order, with each check's last-run state and what re-arms it"},
	{"Next intended steps", "the ordered next actions, with their queue pointers"},
	{"In-flight handles", "the in-flight task handles (background ids, open pull requests, long-running processes)"},
	{"Invariants / foot-guns", "the invariants and foot-guns, verbatim"},
	{"Decisions made / rejected", "which decisions were made and which were rejected, so neither is re-litigated"},
	{"Open threads", "the open threads"},
}

// headings extracts the "## " headings of a checkpoint note. It delegates to the
// shared parser so the seal and the restore agree on what a section is — two
// copies of that rule drift, and a restore reading the note differently than the
// seal wrote it fails with both halves reporting success.
func headings(note string) []string { return checkpoint.Headings(note) }

// steer builds the compact instruction from what the note ACTUALLY carries.
//
// Empty when the note is absent or carries no recognised section: with nothing
// established in the session, there is nothing legitimate to ask a summarizer to
// preserve, and asking anyway reads as an attack.
//
// userInstructions (from a manual /compact) are carried through, because this
// hook's stdout becomes the custom instructions and would otherwise silently
// replace what the human typed.
func steer(note, userInstructions string) (string, []string) {
	// A heading names a section by the rule every section lookup uses
	// (checkpoint.MatchHeading), so "## Validation loop (all last run at …)" is
	// the loop here as it is in the restore.
	present := func(name string) bool {
		for _, h := range headings(note) {
			if checkpoint.MatchHeading(h, name) == checkpoint.Named {
				return true
			}
		}
		return false
	}
	var want, named []string
	for _, sp := range sectionPhrase {
		if present(sp.heading) {
			want = append(want, sp.phrase)
			named = append(named, sp.heading)
		}
	}

	var b strings.Builder
	if u := strings.TrimSpace(userInstructions); u != "" {
		b.WriteString(u)
		if len(want) > 0 {
			b.WriteString("\n\n")
		}
	}
	if len(want) > 0 {
		b.WriteString("Also preserve, from what this conversation already established: ")
		b.WriteString(strings.Join(want, "; "))
		b.WriteString(". These are forward-looking operational state, which a summary drops first.")
	}
	return b.String(), named
}

// snapshotName is the immutable seal filename. agentID disambiguates concurrent
// seats: every subagent shares the parent's session_id, so a name without it has
// parallel seats overwriting each other's seals.
//
// Seconds resolution is the collision risk: three compactions in three turns is
// measured, and SessionEnd can land in the same second as a final SubagentStop.
// The occasion is in the name precisely so those do not overwrite each other,
// and sameSecondSuffix handles the remainder.
func snapshotName(now time.Time, occ, agentID string) string {
	if occ == "" {
		occ = "unknown"
	}
	base := now.UTC().Format("20060102T150405Z") + "-" + sanitize(occ)
	if agentID != "" {
		base += "-" + sanitize(agentID)
	}
	return base + ".md"
}

// sanitize keeps a filename component to characters safe on every platform this
// suite targets. agent_type is vendor-supplied and reason is an enum, but a
// value that arrives with a slash in it must not escape the snapshot directory.
func sanitize(s string) string {
	return strings.Map(func(r rune) rune {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
			return r
		default:
			return '-'
		}
	}, s)
}

// uniqueName resolves a same-second collision by suffixing, rather than
// silently overwriting a seal that is somebody else's evidence.
func uniqueName(dir, name string, exists func(string) bool) string {
	if !exists(filepath.Join(dir, name)) {
		return name
	}
	stem := strings.TrimSuffix(name, ".md")
	for i := 2; i < 100; i++ {
		candidate := fmt.Sprintf("%s-%d.md", stem, i)
		if !exists(filepath.Join(dir, candidate)) {
			return candidate
		}
	}
	return name
}

// prune returns the snapshot names to delete, keeping the newest keep entries.
// Names sort lexicographically because the timestamp prefix is fixed-width UTC.
func prune(names []string, keep int) []string {
	if keep < 0 || len(names) <= keep {
		return nil
	}
	sorted := append([]string(nil), names...)
	sort.Strings(sorted)
	return sorted[:len(sorted)-keep]
}

// maxNamed bounds how many paths a drift line lists. The line is read at a seam, often by
// an operator with a compaction in progress; a wall of paths is not read at all.
const maxNamed = 3

// covers reports whether a watched surface claims a written path. A surface is a directory
// or a file, never a pattern (hook-surface-spike.md §6), so containment is the whole test.
func covers(surface, written string) bool {
	surface = strings.TrimSuffix(surface, "/")
	return written == surface || strings.HasPrefix(written, surface+"/")
}

// name lists up to maxNamed paths, with a count when there are more.
func name(paths []string) string {
	if len(paths) <= maxNamed {
		return strings.Join(paths, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(paths[:maxNamed], ", "), len(paths)-maxNamed)
}

// drift reports, in one line, that the note's validation loop does not cover the work this
// session did. Empty means nothing to say.
//
// THE FAILURE IT NAMES (#166). A session inherited a note whose objective read "next is the
// FEOV verdict-case bypass", then spent 37 minutes building exactly that — new packages, a
// table-driven redesign, golden regeneration, a mutation check — and did not touch the note
// once. An auto-compaction fired at 03:49Z, well inside the window. Worse than the stale
// objective: the inherited loop watched `plugins/prosthetic-conscience/tools/` while every
// edit landed in `plugins/frank-exchange-of-views/tools/`, so the note's checks reported
// `last run: pass` about code nobody had moved, and NO check covered the code that moved.
// Every CI gate was green throughout, because none of them looks at the note.
//
// This is the cheapest real enforcement available: it cannot know whether a loop is honest,
// only whether it points anywhere near the work. Presence, not truth — the same tier as
// rule-sweep, and the tier that catches the failure actually measured, which was nobody
// noticing the loop and the work had come apart.
//
// It NEVER blocks. The seal's contract is that every path exits 0, because a hook that
// wedges a compaction costs more than the drift it reports.
func drift(bin, note string, written []string, within checkpoint.WithinRoot) string {
	// A session that wrote nothing through the edit tools cannot be SHOWN to have
	// drifted. It may have written plenty through Bash — see internal/transcript — so
	// silence here is "no evidence", never "no drift".
	if len(written) == 0 {
		return ""
	}

	n := checkpoint.Parse(note)
	body, _ := n.NonEmptySection("Validation loop")
	checks := checkpoint.ParseValidationLoop(body)
	if len(checks) == 0 {
		if p := checkpoint.LoopHeadingProblem(n); p != "" {
			return fmt.Sprintf("%s: the note's validation loop is unread, and this session wrote %d file(s) (%s): %s.",
				bin, len(written), name(written), p)
		}
		return fmt.Sprintf("%s: the note records NO validation loop, and this session wrote %d file(s) (%s). "+
			"validation-loop says to write the loop BEFORE implementing; a loop written afterwards is the one a compaction loses.",
			bin, len(written), name(written))
	}

	seen := map[string]bool{}
	var surfaces []string
	for _, c := range checks {
		paths, _ := checkpoint.WatchTargets(c.ReArmedBy, within)
		for _, p := range paths {
			if !seen[p] {
				seen[p] = true
				surfaces = append(surfaces, p)
			}
		}
	}
	sort.Strings(surfaces)

	if len(surfaces) == 0 {
		return fmt.Sprintf("%s: none of the loop's %d check(s) records a resolvable trigger surface, so nothing claims the %d file(s) this session wrote (%s). "+
			"A check whose re-armed-by cannot be resolved is a check nothing re-arms.",
			bin, len(checks), len(written), name(written))
	}

	for _, w := range written {
		for _, s := range surfaces {
			if covers(s, w) {
				return "" // the loop reaches the work; nothing to report
			}
		}
	}
	return fmt.Sprintf("%s: the note's validation loop watches %s, and this session wrote %s — NO check covers the work. "+
		"Either the loop is pointed at a tree nobody is touching, or the note belongs to earlier work (#166).",
		bin, name(surfaces), name(written))
}

// driftTranscript picks whose work the drift check is about, and reports a TURN END, for which there
// is none to check.
//
// On SubagentStop the seat has its OWN transcript, and reading the parent's would blame a
// seat for every file the parent touched. gray-area measured this field in the Phase 0
// spike and its capture hook has depended on it since; the fallback covers an event or a
// client that does not send it.
//
// NOT EVERY SubagentStop IS A SEAT (#189). The client also fires it at the MAIN agent's turn end,
// with a freshly minted agent id, no agent_type, and an agent_transcript_path it predicts and nothing
// ever writes — 71 of this repository's 190 manifest rows in one session. The drift check then failed
// to open that path on every turn end. That was a stderr line nobody saw until failures were
// recorded; recorded, it became a "note-check failing" alarm every ten minutes about nothing. The
// classification is gray-area's, and by the same CONJUNCTION: no type AND no file. A typed seat whose
// transcript is missing stays a seat, and its failure stays an alarm.
func driftTranscript(in hookInput, exists func(string) bool) (path string, turnEnd bool) {
	if in.AgentTranscriptPath != "" {
		if in.AgentType == "" && !exists(in.AgentTranscriptPath) {
			return "", true
		}
		return in.AgentTranscriptPath, false
	}
	return in.TranscriptPath, false
}

// notePath returns the live checkpoint location, or "" when none exists.
// Shared with the restore hook — see checkpoint.NotePath for why.
func notePath(projectDir string, exists func(string) bool) string {
	return checkpoint.NotePath(projectDir, exists, filepath.Glob)
}

// The stages a seal can fail at. NONE of this hook's three events displays a message, so every one
// of these waits on the record until a SessionStart, Stop, PreToolUse, PostToolUse or
// PostToolUseFailure reads it out. That is the whole reason the record exists.
const (
	StageSnapshotDir   hookfailures.Stage = "snapshot-dir"
	StageSnapshotRead  hookfailures.Stage = "snapshot-read"
	StageSnapshotWrite hookfailures.Stage = "snapshot-write"
	StageSealRow       hookfailures.Stage = "seal-row"
	StageNoteCheck     hookfailures.Stage = "note-check"
	StageLoopProblems  hookfailures.Stage = "note-loop-problems"
	StageDrift         hookfailures.Stage = "note-drift"
	StageWrittenAt     hookfailures.Stage = "note-written-at"
	StageSteerNoteRead hookfailures.Stage = "note-read"
	StagePrune         hookfailures.Stage = "snapshot-prune"
)

// seal copies the note to an immutable snapshot and prunes. Best-effort by
// design: a seal that cannot be written must never cost the compaction, so
// errors are recorded and never change the exit code.
func seal(projectDir, note string, now time.Time, event string, in hookInput, rec *hookfailures.Recorder, steered bool, steeredSections []string) {
	dir := filepath.Join(projectDir, ".claude", "checkpoints")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		rec.FailIn(StageSnapshotDir, projectDir, binaryFor(event)+": cannot create snapshot dir: "+err.Error())
		return
	}
	rec.OKIn(StageSnapshotDir, projectDir)
	body, err := os.ReadFile(note)
	if err != nil {
		rec.FailIn(StageSnapshotRead, projectDir, binaryFor(event)+": cannot read checkpoint: "+err.Error())
		return
	}
	rec.OKIn(StageSnapshotRead, projectDir)
	occ := occasion(event, in)
	stamp := fmt.Sprintf("<!-- sealed: event=%s occasion=%s session=%s agent=%s at=%s -->\n",
		event, occ, in.SessionID, in.AgentID, now.UTC().Format(time.RFC3339))
	name := uniqueName(dir, snapshotName(now, occ, in.AgentID), func(p string) bool {
		_, err := os.Stat(p)
		return err == nil
	})
	out := filepath.Join(dir, name)
	if err := os.WriteFile(out, append([]byte(stamp), body...), 0o644); err != nil {
		rec.FailIn(StageSnapshotWrite, projectDir, binaryFor(event)+": cannot write snapshot: "+err.Error())
		return
	}
	rec.OKIn(StageSnapshotWrite, projectDir)

	// The record, beside the snapshot: fields a reader cannot mis-parse, hashing the
	// NOTE rather than the stamped file — the stamp carries a timestamp, so hashing
	// the snapshot would make every seal differ and the drift check meaningless.
	age := freshness.Of(projectDir, in.TranscriptPath, string(body),
		freshness.BranchWork(checkpoint.Parse(string(body)).Get("head")), now)
	appendSealRow(dir, projectDir, body, now, event, occ, in, rec, age, steered, steeredSections, checkpoint.Parse(string(body)).Get("written_at"))

	entries, err := os.ReadDir(dir)
	if err != nil {
		// Pruning is what keeps snapshots bounded — unbounded growth is the resource-ballooning
		// failure this design has already hit once — and a prune that cannot list the directory
		// silently stops pruning for good.
		rec.FailIn(StagePrune, projectDir, binaryFor(event)+": cannot list snapshots to prune: "+err.Error())
		return
	}
	var snaps []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".md") && e.Name() != "CHECKPOINT.md" {
			snaps = append(snaps, e.Name())
		}
	}
	var stuck []string
	for _, old := range prune(snaps, keepSnapshots) {
		if err := os.Remove(filepath.Join(dir, old)); err != nil && !errors.Is(err, fs.ErrNotExist) {
			stuck = append(stuck, old+" ("+err.Error()+")")
		}
	}
	if len(stuck) > 0 {
		rec.FailIn(StagePrune, projectDir, fmt.Sprintf("%s: %d old snapshot(s) could not be removed, so snapshots are growing: %s",
			binaryFor(event), len(stuck), strings.Join(stuck, "; ")))
		return
	}
	rec.OKIn(StagePrune, projectDir)
}

// runEvent is run() with the event already known. The flag path stays for the existing
// tests, which drive -event directly; both funnel into the same body.
func runEvent(event string, args []string, stdin io.Reader, stdout, stderr io.Writer, projectDir string, now time.Time) int {
	return runWith(event, args, stdin, stdout, stderr, projectDir, now)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, projectDir string, now time.Time) int {
	return runWith("", args, stdin, stdout, stderr, projectDir, now)
}

func runWith(fixedEvent string, args []string, stdin io.Reader, stdout, stderr io.Writer, projectDir string, now time.Time) int {
	// THE NAME IT WAS INVOKED AS, not the name of the binary these three used to be.
	// #201 step 3 split one merged sealer into three shims; this line kept printing the
	// merged name, so sc-precompact, sc-sessionend and sc-subagentstop all identified as
	// sc-checkpoint-seal. sc-doctor lists binaries by name and prints this line, so three
	// rows carried one name and an operator could not tell WHICH was stale — the only
	// question the line exists to answer.
	//
	// This is why hookmain takes a FUNCTION rather than a string: the name is not knowable
	// until -event has been parsed, and binaryFor is total over the unparsed case too.
	var flagEvent *string
	resolve := func() string {
		name := fixedEvent
		if name == "" && flagEvent != nil {
			name = *flagEvent // a stale hooks.json from before the split still passes -event
		}
		return binaryFor(name)
	}
	if hookmain.Preamble(args, stdout, stderr, resolve, func(fs *flag.FlagSet) {
		// The flag is vestigial in production: each binary now serves one event and passes
		// it to runEvent. It stays because the existing suite drives run() through it, and
		// because a stale hooks.json from before the split still passes -event.
		flagEvent = fs.String("event", "",
			"the hook event this invocation serves: PreCompact | SessionEnd | SubagentStop")
	}) {
		return 0 // a bad flag is never worth wedging a compaction over
	}

	req := hookcore.Read(fixedEvent, stdin)
	in := hookInput{
		SessionID:           req.SessionID,
		TranscriptPath:      req.TranscriptPath,
		CWD:                 req.CWD,
		Trigger:             req.Trigger,
		CustomInstructions:  req.CustomInstructions,
		AgentID:             req.AgentID,
		AgentTranscriptPath: req.AgentTranscriptPath,
		AgentType:           req.AgentType,
		Reason:              req.Reason,
		HookEventName:       req.HookEventName,
		BackgroundTasks:     req.BackgroundTasks,
		SessionCrons:        req.SessionCrons,
	}
	if req.ProjectDir != "" {
		projectDir = req.ProjectDir
	} else {
		projectDir = hookenv.ProjectDir(projectDir, in.CWD)
	}
	// EVERY operator- and agent-facing line names the binary that was INVOKED. #201 step 3
	// retired "sc-checkpoint-seal"; -version was corrected then, and these eleven were not.
	// A reader grepping their logs for sc-precompact found nothing.
	event := fixedEvent
	if event == "" && flagEvent != nil {
		event = resolveEvent(*flagEvent, in)
	}
	req.Event = event
	bin := binaryFor(event)
	// NONE of this binary's three events displays anything, so the recorder only ever records here
	// and a later displaying event says it. SubagentStop additionally must never write to stdout —
	// an emission there re-invokes the seat — and Settle returning "" is what keeps that true.
	rec := hookfailures.New("prosthetic-conscience", bin, event, now, stderr)
	defer rec.Persist()
	if !hookenv.Explain(projectDir, rec, bin) {
		return 0
	}
	note := notePath(projectDir, func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && !st.IsDir()
	})

	var body string
	// Declared out here because the instruction is COMPOSED before the seal (so the row can
	// record it) and EMITTED after the drift checks.
	var steerText string
	if note != "" {
		if b, err := os.ReadFile(note); err == nil {
			body = string(b)
			rec.OKIn(StageSteerNoteRead, projectDir)
		} else {
			// Steering reads the note a second time (the seal has its own read). A failure here
			// skipped steering silently, so a compaction went unsteered and the record of WHY did
			// not exist.
			rec.FailIn(StageSteerNoteRead, projectDir, bin+": cannot read the checkpoint note for steering: "+err.Error())
		}
		// WHOSE SEAM, before anything is made of the note. A subagent's own compaction fires
		// PreCompact with its agent_id beside the parent's session_id. The note is that agent's
		// only when its frontmatter says so; otherwise it is the session's, and this is not the
		// session's seam. Nothing is sealed, checked or recorded then, and nothing is steered: a
		// steer built from the session's note asks the subagent's summarizer to preserve sections
		// the subagent's conversation never established. No stage is settled either way, because
		// none of them ran.
		//
		// SubagentStop is not asked. It always names the agent that finished, and a seat's return
		// is a seam of the session's note too: the seal there is keyed by the seat, steers nothing
		// and writes nothing a seat reads.
		if event != evSubagentStop && checkpoint.Parse(body).AnothersSeam(in.AgentID) {
			return hookcore.Respond(req, hookcore.Response{}, stdout, stderr, rec)
		}
		// Decided BEFORE the seal, because the ROW must record whether this boundary was
		// steered. Written after, it could not: nothing distinguished a compaction the
		// summarizer was instructed about from one where steer() found no heading to name,
		// and the survival ratios in compaction-observations.jsonl were therefore
		// unattributable — a measurement of steering that could not say whether steering
		// happened.
		var steerNamed []string
		if event == evPreCompact {
			steerText, steerNamed = steer(body, in.CustomInstructions)
		}
		seal(projectDir, note, now, event, in, rec, steerText != "", steerNamed)

		// A malformed loop is reported HERE, at the seam, by the session that wrote it
		// (#219). It was previously reported only by sc-checkpoint-restore, which means
		// the next session inherits the fault and is told about it — a different session,
		// after the snapshot froze the bad note, and after the state keyed by ordinal has
		// already disagreed with the labels a human reads.
		//
		// Unconditional on this event, unlike drift: drift needs evidence of what the
		// session wrote, but a bad label is wrong on its own terms and needs nothing but
		// the note. It NEVER refuses — the seal's whole contract is that a note gets
		// written; trading continuity for a numbering slip is the worse failure.
		if problems := checkpoint.NoteLoopProblems(body); len(problems) > 0 {
			detail := fmt.Sprintf("%s: the note just sealed has %d validation-loop problem(s). The snapshot is written either way — fix the LIVE note now, while you still have the context that explains it, or the next session inherits both the fault and the confusion:", bin, len(problems))
			for _, p := range problems {
				detail += "\n  - " + p
			}
			rec.FailIn(StageLoopProblems, projectDir, detail)
		} else {
			rec.OKIn(StageLoopProblems, projectDir)
		}

		// The drift check runs on EVERY event, because drift is drift at any seam: a
		// compaction, a session ending, and a seat finishing all discard the same
		// context. It costs the session no tokens: the finding goes to the record, which a
		// displaying event reads out to the HUMAN, never into the transcript.
		within, closeRoot := checkpoint.RootedWithin(projectDir)
		path, turnEnd := driftTranscript(in, func(p string) bool { _, err := os.Stat(p); return err == nil })
		switch written, unreadable := transcript.Read(path, projectDir); {
		case turnEnd:
			// FIRST, because a turn end's path is empty and its read is therefore "unreadable" — the
			// false alarm this case exists to stop. Nothing is recorded either way: a turn end is
			// neither the check failing nor the check passing, and an OK here would clear a real
			// failure with no evidence the check works.
		case event == evSessionEnd && (errors.Is(unreadable, fs.ErrNotExist) || errors.Is(unreadable, transcript.ErrNoRecords)):
			// A SESSION CLOSED BEFORE ITS FIRST PROMPT. The client names a transcript_path at
			// SessionEnd and writes that file only once there is a turn to write (observed on
			// 2.1.358: open, /exit, no file). There is no work to check the note against, so this
			// records what a turn end records: nothing. The cost is that a transcript deleted under a
			// session that did work is not reported here. A transcript that does not PARSE still is,
			// and at every other event a missing one still is.
		case unreadable != nil:
			// The check cannot run, and MUST NOT read as "no drift". A broken reader
			// that stays quiet is indistinguishable from a healthy session, which is
			// the flattering direction and the one nobody investigates.
			rec.FailIn(StageNoteCheck, projectDir, bin+": cannot check the note against this session's work — "+unreadable.Error())
		default:
			rec.OKIn(StageNoteCheck, projectDir)
			if line := drift(bin, body, written, within); line != "" {
				rec.FailIn(StageDrift, projectDir, line)
			} else {
				rec.OKIn(StageDrift, projectDir)
			}
		}
		_ = closeRoot()
	}

	// Steering is PreCompact-only. On SubagentStop stdout reaches a seat still
	// working, and an instruction there is a directive that seat never
	// established; on SessionEnd there is no summarizer left to address. An
	// unknown event is treated as neither — seal, say nothing.
	if event != evPreCompact {
		return hookcore.Respond(req, hookcore.Response{}, stdout, stderr, rec)
	}
	// Absent a note there is nothing established to preserve; stay silent rather
	// than manufacture an instruction (see the package comment). The text was composed
	// before the seal so the row could record it; emitting a second, separately computed
	// copy would let the record and the instruction disagree.
	return hookcore.Respond(req, hookcore.Response{
		PreCompactSteer: steerText,
	}, stdout, stderr, rec)
}

// MainFor is the process boundary for ONE seal event.
//
// The event is a parameter rather than a flag because each binary now serves exactly one
// event and knows which by construction. That deletes resolveEvent, the -event flag and its
// hook_event_name fallback — machinery that existed solely because one binary served three
// events, and whose only failure mode was a stale hooks.json passing no flag at all.
func MainFor(event string) int {
	return runEvent(event, os.Args[1:], os.Stdin, os.Stdout, os.Stderr,
		os.Getenv("CLAUDE_PROJECT_DIR"), time.Now())
}
