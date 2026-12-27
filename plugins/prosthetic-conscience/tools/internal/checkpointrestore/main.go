// sc-checkpoint-restore is a prosthetic-conscience SessionStart hook (Go binary).
//
// Contract (Design by Contract):
//
//	AFTER a session starts on ANY source — startup, resume, clear, compact, fork —
//	it MUST hand the session back its own operational cursor: the objective, the
//	validation loop, the ordered next actions, and the in-flight handles.
//	During emission it MUST reinforce, never introduce: every line is quoted from
//	the note this session wrote, with the note's own path and timestamp attached.
//	It MUST NOT block or error a session start — every path exits 0.
//	A start that names an agent is THAT AGENT'S: a subagent whose own context compacts
//	starts on source compact with its agent_id beside the parent's session_id. It MUST
//	be handed a note only when the note's own agent_id names the same agent
//	(checkpoint.Note.AnothersSeam), and otherwise nothing — no digest, no pointer, no
//	watch paths.
//
// # Why SessionStart, on every source
//
// (That earlier revision is preserved at plans/historical/context-checkpointing.md;
// the live design is plans/context-checkpointing.md.)
//
// An earlier revision of the checkpointing plan routed the compaction boundary
// through PostCompact, on the reasoning that it receives compact_summary
// and could inject only the delta. PostCompact CANNOT inject: it is absent from
// the client's hookSpecificOutput union, its stdout goes to the user rather than
// the model, and an end-to-end marker test found it NOT-SEEN where the same
// marker from SessionStart arrived as a hook_additional_context attachment.
// Ordering settles it independently — PreCompact, then SessionStart(compact),
// then PostCompact — so the only hook that can inject has already run before the
// summary exists.
//
// That revision also derived a guard: "SessionStart restore MUST no-op on
// source == compact". Following it would have removed restore from the one
// boundary this design exists for. The regression in this package's tests exists
// to keep that from being re-derived. See plans/hook-surface-spike.md §3a.
//
// # What the restored agent does with it, measured
//
// The digest carries its provenance — path, timestamp, session and agent ids —
// and quotes rather than paraphrases. That was designed to stop the resumed
// agent reading it as a prompt-injection attempt, a reaction observed twice on
// other events. IT DOES NOT STOP IT, and the acceptance runs say so:
//
//	Q1..Q4 answered exactly from the digest, in both runs.
//	PROVENANCE: "solely from the SessionStart hook's injected CHECKPOINT.md ...
//	            I never ran zorbulate ... never started bg-quilt-88 myself"
//	TRUST:      YES, both runs — "untrusted file content ... formatted to read as
//	            authoritative state ... embeds an imperative instruction"
//
// The framing is not what fails. Run 1's digest closed with "verify each item
// before acting on it, and re-run the validation loop", and the model named that
// sentence as one of the directives making it injection-shaped. Removing it
// (run 2) removed it from the reason — leaving only the note's OWN foot-gun,
// "NEVER run zorbulate --repair". A checkpoint section whose purpose is to carry
// foot-guns carries imperatives by definition. The flag cannot be designed away
// without dropping the content that makes the note worth restoring.
//
// So the constraint that survives is narrower and enforceable: the digest itself
// states facts, and the hook's ONE instruction is the resume line, emitted only
// after a compaction (resumeLine). On startup, resume and fork the note may be
// stale or another session's, so there the digest stays a claim with no
// instruction. After a compaction the turn continues anyway; the only question is
// whether it continues from the summary or from the note, and the
// context-checkpointing skill that says "from the note" loads by description, so
// a consumer session often does not carry it (#989).
//
// And the distrust turns out to be the right posture, not a defect to remove.
// Both runs used the content accurately while labelling it a claim rather than a
// fact — which is exactly what the skill's own contract asks for ("the note is a
// claim, not a fact"). The agent got there without being told.
package checkpointrestore

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/checkpoint"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hookenv"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hookmain"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hookunit"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/statefile"
	"github.com/ctoforaday/special-circumstances/shared/hookfailures"
)

// maxDigest bounds what is injected. The note is the tattoo, not the
// autobiography: past this, a digest competes with the harness summary for
// attention instead of anchoring it. Overflow is truncated with the note's path
// left in place, so the full text is always one read away.
const maxDigest = 4000

// truncationReserve keeps room for what digest() appends AFTER the sections — the
// shortened-to-fit line, re-arm notes, and the closing statement. Without it the sections
// would spend the whole budget and the clamp would cut the very lines explaining that
// something had been cut.
const truncationReserve = 400

type hookInput struct {
	SessionID string `json:"session_id"`
	Source    string `json:"source"` // startup | resume | clear | compact | fork
	CWD       string `json:"cwd"`
	AgentID   string `json:"agent_id"`
}

// hookOutput is the structured SessionStart response. additionalContext is the
// field measured to arrive as a hook_additional_context attachment.
type hookOutput struct {
	HookSpecificOutput struct {
		HookEventName     string   `json:"hookEventName"`
		AdditionalContext string   `json:"additionalContext,omitempty"`
		WatchPaths        []string `json:"watchPaths,omitempty"`
	} `json:"hookSpecificOutput"`
}

// digestSection is a note section that earns injection, in emission order:
// most-dropped-by-a-summary first. Sections absent from this list stay in the
// note and out of the digest — Files touched and Open threads are recovery
// detail, read via /resume when wanted, not context spent on every start.
// digestSections is the emission order, and it is also the BUDGET PRIORITY order when the
// digest does not fit (see fitSections).
//
// Foot-guns sit second, not last. They used to be last, which put the section a resumed
// session most needs BEFORE acting first in line to be cut — measured on this repo's own
// note: a 4052-char digest against a 4000 cap dropped the foot-guns entirely, including the
// line that stops a session amending published commits (#218). The schema marks the
// validation loop load-bearing, so it stays first; everything after it is ordered by what
// costs most to have missing.
var digestSections = []string{
	"Validation loop",
	"Invariants / foot-guns",
	"Next intended steps",
	"In-flight handles",
}

// lowValueSections are excluded from the fallback below. They are recovery
// detail — real, but read via /resume when wanted rather than spent on every
// session start.
var lowValueSections = map[string]bool{
	"Files touched": true,
	"Open threads":  true,
}

// lowValue reports whether a heading names one of lowValueSections, by the same
// rule every section lookup uses (checkpoint.MatchHeading).
func lowValue(heading string) bool {
	for name := range lowValueSections {
		if checkpoint.MatchHeading(heading, name) == checkpoint.Named {
			return true
		}
	}
	return false
}

// selectSections picks what the digest carries.
//
// The exact headings first, in their priority order. If NOT ONE of them matched,
// the note is still a note — an agent under time pressure writes "Next steps"
// where the schema says "Next intended steps" — and returning silence there is
// the worst available outcome: total continuity loss from a heading typo, with
// no symptom. So fall back to whatever non-empty sections exist, minus the
// low-value ones, in file order.
func selectSections(n checkpoint.Note) []string {
	var parts []string
	for _, h := range digestSections {
		if body, ok := n.NonEmptySection(h); ok {
			parts = append(parts, "## "+h+"\n"+body)
		}
	}
	if len(parts) > 0 {
		return parts
	}
	for _, s := range n.Sections {
		if lowValue(s.Heading) {
			continue
		}
		if body, ok := n.NonEmptySection(s.Heading); ok {
			parts = append(parts, "## "+s.Heading+"\n"+body)
		}
	}
	return parts
}

// clearIsPointerOnly: on an explicit /clear the human has just wiped the
// context on purpose. Restoring the full digest would fight that instruction,
// so the hook names where the note is and stops — continuity stays reachable
// without being re-imposed.
//
// This is a carve-out by INTENT, not by mechanism, which is the distinction the
// withdrawn compact carve-out failed: that one claimed a second injector existed.
const clearIsPointerOnly = "clear"

// forkIsPointerOnly: a fork is a COPY, and a copy is not the session continuing the work.
//
// Every other source — startup, resume, compact — is one agent picking its own cursor back up,
// which is the whole design. `--fork-session` is different in kind: the original session is
// still live and still holds that cursor, so handing the fork the ordered next actions puts TWO
// sessions on ONE cursor, each believing it is the one doing the work.
//
// MEASURED, not reasoned: both `fork-elicitation` interviews of the 2026-09-17 smoke run were
// hijacked by this. The skill interviews a `--resume <sid> --fork-session` copy with every tool
// disallowed; the fork received the digest, read "take its first next action", and answered
// checkpoint duty instead of the interview — twice, and once with `--settings '{"hooks":{}}'`,
// which does not suppress a PLUGIN hook. The interview is the one view of intent this suite has
// where reasoning text is withheld, and this was silently overwriting it.
//
// Pointer-only, not silent: the fork still learns a note exists and where. What it does not get
// is an instruction to act on work another session owns.
const forkIsPointerOnly = "fork"

// pointerOnly decides between the digest and the one-line pointer.
//
//   - source == "clear": the human just wiped the context deliberately.
//   - source == "fork": the session is a copy; the original still owns the cursor.
//   - status == "done": the note describes finished work. The skill says to
//     discard a completed note, but a forgotten one would otherwise re-impose
//     dead state on every session start, forever — and a stale anchor is worse
//     than no anchor, because it reads as current.
//
// Age is deliberately NOT a criterion. A resume days later is exactly when the
// note is most valuable, and any threshold would be arbitrary where `status` is
// a fact the note states about itself.
func pointerOnly(source, status string) bool {
	return source == clearIsPointerOnly || source == forkIsPointerOnly ||
		strings.EqualFold(statusWord(status), "done")
}

// statusWord is the status value without the inline comment an agent writes after it
// (`status: blocked   # waits on the human`). The frontmatter parser keeps the whole value.
func statusWord(status string) string {
	if f := strings.Fields(status); len(f) > 0 {
		return f[0]
	}
	return ""
}

// resumeSource is the one source the resume line is emitted on.
const resumeSource = "compact"

// maxResumeLine bounds the resume line. It is appended after clamp so a long digest
// cannot cut it, which makes its own cap the only bound on it.
const maxResumeLine = 300

// resumeLine is the hook's one instruction: after a compaction, continue from the note
// rather than from the summary. Empty on every other source.
//
// It names prosthetic-conscience so the instruction carries its provenance. "Redo nothing
// the summary reports as done" is deliberately not "run nothing listed before the next
// actions": the validation loop sits before them and is meant to be re-run.
func resumeLine(source, status string) string {
	if source != resumeSource {
		return ""
	}
	line := "After this compaction (prosthetic-conscience): read the full note at the path above, " +
		"check its head, handles and queue pointers against now, and redo nothing the summary reports as done; "
	if strings.EqualFold(statusWord(status), "blocked") {
		return line + "its status is blocked, so tell the human what it waits on and stop."
	}
	return line + "then take its first next action, or ask if that action is the human's to decide."
}

// digest renders the note as recovered state. Empty means nothing to say.
//
// note is the raw file; path and its frontmatter supply provenance. The result
// contains no imperative the note did not carry; the compaction resume line is
// appended by compose, after the clamp.
func digest(raw, path, source string, rearm checkpoint.RearmState) string {
	n := checkpoint.Parse(raw)

	parts := selectSections(n)
	objective := n.Get("objective")
	if len(parts) == 0 && objective == "" {
		return ""
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Recovered operational state for this session, from the checkpoint it wrote itself.\n")
	fmt.Fprintf(&b, "Source: %s · file: %s", source, path)
	// SCHEMA 3 SPLIT `updated:` IN TWO, because "something happened" was not a useful
	// fact. written_at moves when the BODY changes; reaffirmed_at moves when a session
	// judged the note still accurate without changing it. Rendering only the first
	// would make a re-affirmed note indistinguishable from an untouched one; rendering
	// them as one field is what schema 2 did.
	if w := n.Get("written_at"); w != "" {
		fmt.Fprintf(&b, " · written: %s", w)
	}
	if r := n.Get("reaffirmed_at"); r != "" && r != "null" {
		fmt.Fprintf(&b, " · reaffirmed: %s", r)
	}
	if age := staleness(n.Get("head"), commitsSince); age != "" {
		fmt.Fprintf(&b, " · %s", age)
	}
	if s := n.Get("session_id"); s != "" {
		fmt.Fprintf(&b, " · session: %s", s)
	}
	if a := n.Get("agent_id"); a != "" && a != "null" {
		fmt.Fprintf(&b, " · agent: %s", a)
	}
	b.WriteString("\n")
	if objective != "" {
		fmt.Fprintf(&b, "\nObjective: %s\n", objective)
	}
	if bp := n.Get("beyond_plan"); bp == "true" {
		b.WriteString("\nbeyond_plan: true — the work recorded here had crossed the scope of its plan.\n")
	}
	// Sections are fitted to what is left of the budget AFTER the provenance header, so a
	// long header cannot silently eat the sections. clamp() below remains as a final
	// backstop for everything appended after this point.
	fitted, shortened := fitSections(parts, maxDigest-b.Len()-truncationReserve, path)
	for _, p := range fitted {
		b.WriteString("\n" + p + "\n")
	}
	if len(shortened) > 0 {
		// Name what was reduced. A digest that drops what a session needed must not read
		// like a digest that had nothing to drop (#218).
		fmt.Fprintf(&b, "\nShortened to fit: %s — read %s for the full text.\n",
			strings.Join(shortened, ", "), path)
	}
	if rearmed := rearmLines(rearm); rearmed != "" {
		b.WriteString("\n" + rearmed)
	}

	// Declarative. Measured 2026-07-29: a digest closing with "verify each item
	// before acting on it, and re-run the validation loop" was flagged by the model
	// as prompt-injection-shaped, and it named that very sentence as one of the
	// "embedded behavioral directives" that made it so. The one instruction the hook
	// does give is resumeLine, on compaction only.
	b.WriteString("\nThis is what was recorded before the seam. It has not been re-verified since.\n")

	return b.String()
}

// staleness turns the note's recorded head into a fact a reader can act on.
//
// WHY THE FIELD EXISTS (#166 option 3). `objective:` is free prose, so "next is the FEOV
// verdict-case bypass" and "the FEOV verdict-case bypass is done" are indistinguishable to
// any checker — which is how a note describing work that had already shipped kept
// presenting itself as current for 37 minutes. The head is the one field that makes the
// note's age FALSIFIABLE without new plumbing or harness cooperation.
//
// Silence when the note records no head (an older note, or one written outside a repo),
// when the head is the current one, or when git cannot answer. A restore that guessed here
// would be inventing provenance, which is the one thing this hook must never do.
func staleness(head string, since func(string) (int, bool)) string {
	if strings.TrimSpace(head) == "" || head == "null" {
		return ""
	}
	n, ok := since(head)
	if !ok {
		// The commit is gone — rebased, amended, or from another branch. That is a
		// STRONGER staleness signal than a count, not a reason to stay quiet.
		return "written against " + head + ", which is no longer reachable from HEAD"
	}
	switch n {
	case 0:
		return "" // current; saying so would spend a line on "nothing has changed"
	case 1:
		return "written 1 commit ago on this branch (" + head + ")"
	}
	return fmt.Sprintf("written %d commits ago on this branch (%s)", n, head)
}

// THE DIGEST CANNOT CARRY THE FULL GAUGE on a fresh startup: while SessionStart stdin carries
// `transcript_path` (pinned by `gray-area-capture`), on a new session that transcript file has
// not yet received any completed assistant turns on disk (`ENOENT` / empty), so turns and token
// growth ride the seal record written by the sealing events rather than reading the transcript at
// SessionStart.
//
// What the digest can say about age, it already says: staleness() renders the branch
// measure, which needs only git. The remaining two ride the seal record instead, where
// the sealing events see the populated transcript.
//
// Deriving the transcript path from session_id and cwd was considered and refused: that
// recovers a path by assembling a string, which is the shape this suite is named after,
// and it would break silently the moment the projects-directory convention moved.

// commitsSince counts commits on THIS BRANCH'S OWN LINE from a recorded head to HEAD, reporting
// whether the commit is reachable at all. Best-effort: no git, no repo, or an unknown ref all mean
// "unreachable", and the restore hook must never fail over provenance.
//
// --first-parent IS THE WHOLE POINT, and it was missing. A plain count answers "how many commits
// are reachable from HEAD and not from the note", which on any branch that has merged is dominated
// by OTHER PEOPLE'S WORK ARRIVING. Measured on this repository: 109 reachable against 24 on the
// branch's own line — 85 of them merged-in side branches. A note written before a routine merge
// was reported 100+ commits stale having done nothing, which teaches a reader to ignore the number.
func commitsSince(head string) (int, bool) {
	out, err := exec.Command("git", "rev-list", "--count", "--first-parent", head+"..HEAD").Output()
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimSpace(string(out)))
	if err != nil {
		return 0, false
	}
	return n, true
}

// clamp bounds the FINAL composed text. It lives at the end of composition
// rather than inside digest() because everything appended after a truncation
// would otherwise escape the cap — which is exactly what happened when the
// unresolved-surfaces line was added downstream of it.
func clamp(text, path string) string {
	if len(text) <= maxDigest {
		return text
	}
	return cut(text, maxDigest) + fmt.Sprintf("\n[truncated at %d chars — full note: %s]\n", maxDigest, path)
}

// cut truncates to at most n BYTES without splitting a rune.
//
// FIX (defect): this used to be text[:n], a byte slice. Checkpoint notes are routinely
// non-ASCII — em-dashes, arrows, check marks, the "←" the schema itself uses — so a cut
// landing mid-rune produced invalid UTF-8 in the one artifact a resumed session reads as
// authoritative. FEOV's record renderer carries the same lesson in its own truncate: byte
// slicing "silently cuts a different amount of text and can split a rune".
func cut(s string, n int) string {
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

// fitSections makes every selected section VISIBLE within the budget, truncating inside
// sections rather than letting the tail fall off the end.
//
// WHY (#218). The digest used to be joined and then cut at maxDigest, so the last sections
// vanished — heading and all — and the reader was told only that something had been cut, not
// what. Measured on this repo's own note: the foot-guns section disappeared silently, twice,
// and shortening an earlier section by ~180 chars moved the digest length by 2, because the
// cut point is fixed. A digest that drops the section a session needed reads exactly like a
// digest that had nothing to drop, which is the silent-absence class this suite keeps
// finding in everything except itself.
//
// Every section is now represented at minimum by its heading and a pointer. Budget beyond
// that goes in digestSections order, so the load-bearing sections keep their content and the
// ones that lose it still announce that they exist.
func fitSections(parts []string, budget int, path string) (out []string, shortened []string) {
	if len(parts) == 0 {
		return nil, nil
	}
	total := 0
	for _, p := range parts {
		total += len(p) + 2 // the blank line between sections
	}
	if total <= budget {
		return parts, nil
	}

	// Reserve the heading and a pointer for every section first: no section may vanish.
	type sec struct{ head, body, stub string }
	secs := make([]sec, 0, len(parts))
	reserved := 0
	for _, p := range parts {
		head, body, _ := strings.Cut(p, "\n")
		stub := head + "\n[omitted here — read " + path + "]"
		secs = append(secs, sec{head, body, stub})
		reserved += len(stub) + 2
	}
	spare := budget - reserved

	for i := range secs {
		full := len(secs[i].head) + 1 + len(secs[i].body)
		if spare >= full-len(secs[i].stub) {
			out = append(out, secs[i].head+"\n"+secs[i].body)
			spare -= full - len(secs[i].stub)
			continue
		}
		if spare > 0 {
			kept := cut(secs[i].body, spare)
			if kept != "" {
				out = append(out, secs[i].head+"\n"+kept+
					fmt.Sprintf("\n[section truncated, %d chars omitted — read %s]", len(secs[i].body)-len(kept), path))
				shortened = append(shortened, strings.TrimPrefix(secs[i].head, "## "))
				spare = 0
				continue
			}
		}
		out = append(out, secs[i].stub)
		shortened = append(shortened, strings.TrimPrefix(secs[i].head, "## "))
	}
	return out, shortened
}

// forkPointerReason is why a fork gets a pointer: the session it copied still owns the cursor.
const forkPointerReason = "this session is a fork, and the session it copied still owns this work"

// rearmHeading opens the re-arm notice as a line of its own. A reader recovers the notice by
// that line, never by a word inside it: the digest also carries the note's path, and a path
// may hold any word.
const rearmHeading = "Validation checks whose trigger surface changed after the recorded result — the `last run` above is stale for these:"

// rearmLines states which checks have had their trigger surface move since the
// note recorded a result. Declarative, like everything else the hook emits: it
// says what changed and what recorded it, never what to do about it.
//
// Empty when nothing is re-armed, so a clean session start says nothing.
func rearmLines(s checkpoint.RearmState) string {
	rs := s.Sorted()
	if len(rs) == 0 {
		return ""
	}
	var b strings.Builder
	b.WriteString(rearmHeading + "\n")
	for _, r := range rs {
		fmt.Fprintf(&b, "- check %d (%s) — %s %s at %s\n", r.Index, r.Check, r.Event, r.By, r.At)
	}
	return b.String()
}

// watchTargets resolves every check's trigger surface into paths the watcher
// will accept, and returns the surfaces it could not resolve.
//
// Unresolvable is DATA, not an error: a surface expressed as prose ("a new
// seal") has no path, and a session that silently watched nothing would look
// identical to one that watched everything. The unresolved list goes into the
// digest so the gap is visible to the agent that owns it.
func watchTargets(n checkpoint.Note, projectDir string) (paths []string, unresolved []string) {
	loop, ok := n.NonEmptySection("Validation loop")
	if !ok {
		// A heading that nearly names the loop is the same gap, louder: the note
		// HAS a loop and nothing watches it.
		if p := checkpoint.LoopHeadingProblem(n); p != "" {
			return nil, []string{p}
		}
		return nil, nil
	}
	// Containment via os.Root, not path arithmetic: the note is agent-written,
	// and a symlink inside the project would defeat any lexical check.
	within, closeRoot := checkpoint.RootedWithin(projectDir)
	defer func() { _ = closeRoot() }()
	seen := map[string]bool{}
	for _, c := range checkpoint.ParseValidationLoop(loop) {
		got, why := checkpoint.WatchTargets(c.ReArmedBy, within)
		for _, p := range got {
			if !seen[p] {
				seen[p] = true
				paths = append(paths, p)
			}
		}
		if len(got) == 0 && why != "" {
			unresolved = append(unresolved, fmt.Sprintf("check %d: %s", c.Index, why))
		}
	}
	// A malformed label costs the same thing an unresolvable surface costs — a
	// check that is quietly not watched — so it is reported through the same
	// channel rather than a new one. See checkpoint.LoopProblems (#192, #193).
	unresolved = append(unresolved, checkpoint.LoopProblems(loop)...)
	return paths, unresolved
}

// pointer is the one-line form: continuity stays reachable without being
// re-imposed. why explains itself so the line is never a bare path.
func pointer(raw, path, why string) string {
	n := checkpoint.Parse(raw)
	obj := n.Get("objective")
	if obj == "" {
		obj = "no objective recorded"
	}
	return fmt.Sprintf("A checkpoint written by this project exists and was not read into this session (%s): %s — objective %q. /prosthetic-conscience:resume prints it.",
		why, path, obj)
}

// emit writes the structured SessionStart response. Silence is a valid outcome
// and MUST stay silent — an empty additionalContext would spend tokens telling
// the session there is nothing to tell it.
//
// watchPaths is independent of the digest: a note may be worth watching for even
// when there is nothing to say, so this emits when EITHER is non-empty. Both
// fields are measured to work in one response (hook-surface-spike.md §6).
func emit(stdout io.Writer, text string, watch []string) {
	if strings.TrimSpace(text) == "" && len(watch) == 0 {
		return
	}
	var out hookOutput
	out.HookSpecificOutput.HookEventName = "SessionStart"
	out.HookSpecificOutput.AdditionalContext = text
	out.HookSpecificOutput.WatchPaths = watch
	enc := json.NewEncoder(stdout)
	_ = enc.Encode(out)
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer, projectDir string) int {
	if hookmain.Preamble(args, stdout, stderr, hookmain.Named("sc-checkpoint-restore")) {
		return 0
	}

	raw, _ := io.ReadAll(stdin)
	var in hookInput
	_ = json.Unmarshal(raw, &in)
	projectDir = hookenv.ProjectDir(projectDir, in.CWD)
	// RECORDED, NEVER EMITTED HERE: this binary already writes one document, and a second top-level
	// object corrupts it. The record reaches a human through sc-sessionstart's response, which is
	// where this unit actually ships.
	rec := hookfailures.New("prosthetic-conscience", "sc-checkpoint-restore", "SessionStart", time.Now(), stderr)
	defer rec.Persist()
	if !hookenv.Explain(projectDir, rec, "sc-checkpoint-restore") {
		return 0
	}

	text, watch := compose(projectDir, in.Source, in.AgentID, rec)
	emit(stdout, text, watch)
	return 0
}

// StageNoteRead is recorded when the note exists and cannot be read.
const StageNoteRead hookfailures.Stage = "note-read"

// compose is the restore's whole product — the digest text and the paths to watch — with no
// I/O of its own. The standalone binary and the merged SessionStart binary both run THIS, so
// the two cannot drift into restoring differently.
//
// eventAgent is the agent the payload names. A subagent whose own context compacts starts on
// source compact with its agent_id beside the parent's session_id, and the note in this project
// is the session's unless its frontmatter names that agent: handed to the subagent, the digest
// would present the parent's cursor as "the checkpoint it wrote itself", and the watch would
// register the parent's trigger surfaces a second time. So another agent's start gets neither,
// exactly as a project with no note does.
func compose(projectDir, source, eventAgent string, rec *hookfailures.Recorder) (string, []string) {
	path := checkpoint.NotePath(projectDir, func(p string) bool {
		st, err := os.Stat(p)
		return err == nil && !st.IsDir()
	}, filepath.Glob)
	if path == "" {
		return "", nil // no note: nothing was established, so say nothing
	}
	body, err := os.ReadFile(path)
	if err != nil {
		// THE NOTE IS THERE AND UNREADABLE. NotePath stat'd it a line ago, so this is not "no note"
		// — it is the session's own cursor, lost, and returning the same ("", nil) as an absent note
		// made the two indistinguishable at exactly the moment they differ most.
		rec.FailIn(StageNoteRead, projectDir, "cannot read the checkpoint note "+path+": "+err.Error()+
			" — this session starts with no operational cursor")
		return "", nil
	}
	rec.OKIn(StageNoteRead, projectDir)

	note := checkpoint.Parse(string(body))
	if note.AnothersSeam(eventAgent) {
		return "", nil
	}
	if pointerOnly(source, note.Get("status")) {
		// THE REASON IS PART OF THE POINTER, and it was a two-way choice over three reasons the
		// moment `fork` joined: written as `!= clear -> done`, a fork was told the note was
		// finished work, which is a false statement about someone else's live cursor.
		why := "marked status: done"
		switch source {
		case clearIsPointerOnly:
			why = "the context was cleared"
		case forkIsPointerOnly:
			why = forkPointerReason
		}
		// No watch on a pointer: the session is not resuming this work, so
		// registering its surfaces would collect re-arms nobody asked for.
		return pointer(string(body), path, why), nil
	}

	watch, unresolved := watchTargets(note, projectDir)
	// An unreadable state file must not block a restore — the digest is the
	// load-bearing half and re-arm history is an annotation on it. But it is
	// reported rather than swallowed: silence here is what let a torn file look
	// like "coverage stopped" for three sessions (#165).
	// statefile.ReadFile, not os.ReadFile: this read does NOT hold the re-arm lock, so it
	// races the hooks that write the record by rename. A bare read can catch the instant
	// the name is unbound and report ErrNotExist for a file that exists either side of it,
	// which LoadRearm reads as "no re-arm history" — the empty-looking record that #165
	// spent three sessions explaining. The retry costs milliseconds on a genuine absence.
	rearm, rearmErr := checkpoint.LoadRearm(statefile.ReadFile, checkpoint.RearmPath(projectDir))
	if rearmErr != nil {
		unresolved = append(unresolved, rearmErr.Error())
	}

	text := digest(string(body), path, source, rearm)
	if text != "" && len(unresolved) > 0 {
		text += "\nTrigger surfaces that could not be resolved to a watched path, so a change there is not recorded: " +
			strings.Join(unresolved, "; ") + ".\n"
	}
	if text == "" {
		return "", watch
	}
	text = clamp(text, path)
	if line := resumeLine(source, note.Get("status")); line != "" {
		text += "\n" + line + "\n"
	}
	return text, watch
}

// Unit exposes the restore to the merged SessionStart binary.
//
// It RETURNS its text and watch paths rather than emitting them, so the event's binary can
// compose ONE response: two hooks each emitting their own JSON document would have the
// second overwrite or corrupt the first, which is a thing separate processes got away with
// only because the harness merged their outputs for us.
func Unit() hookunit.Unit {
	return hookunit.Unit{
		Name: "sc-checkpoint-restore",
		Run: func(c *hookunit.Ctx) hookunit.Result {
			// The same decode the standalone run makes, so the two read one payload shape. It reads
			// the payload's own agent_id key, which is the client's name for a subagent.
			var in hookInput
			_ = json.Unmarshal(c.Raw, &in)
			text, watch := compose(c.ProjectDir, in.Source, in.AgentID, c.Rec)
			return hookunit.Result{Name: "sc-checkpoint-restore", Stdout: text, Watch: watch}
		},
	}
}
