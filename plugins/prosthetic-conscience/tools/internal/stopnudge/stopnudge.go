// Package stopnudge is the guarded single emission at a turn boundary.
//
// THE HAZARD AND THE FEATURE ARE THE SAME MECHANISM. Injecting on `Stop` re-invokes the
// model, which is exactly what a nudge wants — one extra turn in which to act on what it
// was told — and is also a loop: measured on client 2.1.240, an unguarded injector fired
// **16 times, produced 35 assistant entries and burned 4,326 output tokens** on a single
// prompt (hook-surface-spike.md §13; 9 firings and 1,186 tokens on 2.1.235, so the cost
// is client-specific and grew).
//
// Everything here exists to make that emission happen at most once. The guards are
// deliberately redundant, because they fail for different reasons:
//
//   - `stop_hook_active` — the client's own flag, false on the first firing and true on
//     all fifteen re-entries (§13). It needs no state and cannot be lost.
//   - the band record — our state, which answers "have we already said this?" across
//     turns, where the client's flag cannot help.
//
// FAIL CLOSED, inverting this package family's posture on purpose. `checkpointseal` and
// `postcompactobserve` are recorders: a failed write costs one observation, so they
// report to stderr and continue. This is not a recorder. An unwritable state file, an
// unresolvable project directory or a marshal error means NO EMISSION — silence is a
// missed nudge, while emitting on an unrecorded band is the loop above.
package stopnudge

import (
	"errors"
	"fmt"
	"github.com/ctoforaday/special-circumstances/shared/hookfailures"
	"path/filepath"
	"slices"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/checkpoint"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/ctxusage"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/freshness"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/statefile"
)

// Band names the severity that fired. They are ordered, and only the highest one that a
// reading crosses is emitted.
type Band string

const (
	BandNotice Band = "NOTICE"
	BandWarn   Band = "WARN"
	BandUrgent Band = "URGENT"
)

// Thresholds are the band edges, in each measure's own units.
//
// THEY SHIP UNSET, and unset means the nudge does not exist yet. Phase 1 collects the
// distribution these are supposed to come from, and §III fixes the RULE — P50/P75/P90 of
// that distribution, per measure, any-of — before any data exists, so the numbers cannot
// be chosen to suit the result once it does.
type Thresholds struct {
	TurnsNotice, TurnsWarn, TurnsUrgent    int
	GrowthNotice, GrowthWarn, GrowthUrgent int

	// BRANCH WAS IN THE RULE FROM THE START AND HAD NOWHERE TO GO. §III fixed three measures,
	// each with its own edges, and `freshness.Measures` has collected `BranchCommits` all along —
	// but this struct carried two, so a third of the preregistered rule was unimplementable
	// rather than declined. Adding the fields is what makes the shipped gate the gate that was
	// specified; it is not a new measure arriving after the data.
	BranchNotice, BranchWarn, BranchUrgent int

	// CONTEXT BANDS ARE FOR THE SESSION WITH NO NOTE, which the three measures above cannot see:
	// each is an age relative to a note, so a session that never wrote one had nothing to measure
	// and runs to automatic compaction in silence. These edges are live context tokens, absolute,
	// so they apply across harnesses; when the harness supplies context_window_size, the emitted
	// no-note line also reports that window denominator and percentage.
	ContextNotice, ContextWarn, ContextUrgent int
}

// Configured reports whether any band edge has been set. An unconfigured nudge emits
// nothing AND WRITES NOTHING — see State's doc for why the second half matters.
func (t Thresholds) Configured() bool {
	return t.TurnsNotice > 0 || t.GrowthNotice > 0
}

// State is .claude/checkpoints/nudge.json, owned by this package alone.
//
// A SEPARATE FILE FROM freshness.json, and the separation is a safety property rather
// than tidiness. `freshness.json` is written by four record-writing binaries via
// json.Marshal of a fixed struct, so every write erases keys that struct does not
// declare. Band state living there would be destroyed by an unrelated hook firing on an
// unrelated event — and an erased band is a re-emission on `Stop`, which is the loop.
//
// ITS EXISTENCE IS ALSO A FACT OTHERS READ: the seal record derives `nudge_enabled` from
// whether this file is present, because the file is written by the thing whose liveness
// is the question. So an inert build must not create it — otherwise every row claims the
// nudge was live while it has never fired, and criterion 6 compares an "after" population
// against a "before" that is not one.
type State struct {
	// SessionID scopes everything below. Without it the counters outlive the session
	// they describe: four emissions EVER would suppress the nudge permanently in a
	// project, and "once per band per session" would have no session boundary.
	SessionID string `json:"session_id"`

	BandsSpent []Band `json:"bands_spent"`
	// ContextBandsSpent is the no-note path's own record. It is kept apart from BandsSpent
	// because the two re-arm differently — a note band on an answer, a context band when the
	// context falls back below its edge — and nudge_answered reads BandsSpent as note bands.
	ContextBandsSpent []Band `json:"context_bands_spent,omitempty"`
	// AnsweredAtSeen is the note's newest timestamp at the moment a band was spent. Bands
	// re-arm by comparing it against the note's current timestamps — the band record is
	// NOT cleared on an answer, because `nudge_answered`'s derivation reads it to know a
	// band fired at all.
	AnsweredAtSeen time.Time `json:"answered_at_seen"`

	Emissions     int `json:"emissions_this_session"`
	EmissionBytes int `json:"emission_bytes_max"`

	BranchHeadSeen    string `json:"branch_head_seen"`
	BranchCommitsSeen int    `json:"branch_commits_seen"`

	Model             string `json:"model,omitempty"`
	ContextWindowSize int    `json:"context_window_size,omitempty"`
}

// maxEmissions is criterion 4's hard cap. It suppresses unconditionally, whatever the
// bands say: bands reset when the note is answered, so three bands per note-write cycle
// times two checkpoint writes already exceeds four without a cap that does not reset.
const maxEmissions = 4

// The F7 floor, fixed here rather than discovered later. A session that has done less
// than either of these has nothing a nudge could usefully say, and being told about a
// note it wrote twenty minutes ago is how a mechanism becomes wallpaper.
const (
	floorTurns  = 20
	floorGrowth = 50_000
)

// Decision is what a turn boundary produced.
type Decision struct {
	Emit string // "" means say nothing
	Band Band
}

var (
	errNotConfigured   = errors.New("stopnudge: no thresholds configured")
	errUnreadableState = errors.New("stopnudge: state record exists and cannot be read")
)

// Decide is the whole guard, and it WRITES BEFORE IT RETURNS ANYTHING TO EMIT.
//
// The order is the point. A guard that emits and then records has re-emitted whenever the
// write fails or the process dies between the two — and on `Stop` a re-emission is not a
// duplicate nudge, it is the sixteen-firing loop.
func Decide(rec *hookfailures.Recorder, dir, sessionID string, stopHookActive bool, m freshness.Measures, notePath string,
	noteNewest time.Time, th Thresholds, now time.Time) Decision {

	// 1. The client's own re-entry flag. No state, nothing to lose, checked first.
	if stopHookActive {
		return Decision{}
	}
	// 2. An unconfigured nudge does not exist: no emission, and NO FILE, because the file
	//    is how the seal record learns the nudge is live.
	if !th.Configured() {
		return Decision{}
	}
	// 3. The floor. Below it the session has done too little to be worth interrupting.
	if !aboveFloor(m) {
		return Decision{}
	}

	st, err := load(dir, sessionID)
	if err != nil {
		// FAIL CLOSED, AND SAY SO. Failing closed is right — a nudge that cannot read its own
		// record must not guess — but the silence was total: an unreadable state file turns the
		// nudge off for the session and looked exactly like a session with nothing to say.
		rec.FailIn(StageStateRead, dir, "cannot read the nudge state for this session: "+err.Error()+
			" — the freshness nudge is OFF until it can be read")
		return Decision{}
	}
	rec.OKIn(StageStateRead, dir)
	// 4. Bands re-arm when the note has moved since we last spoke — an answer, of either
	//    kind. The record is not cleared; the comparison is what re-arms it.
	if !st.AnsweredAtSeen.IsZero() && noteNewest.After(st.AnsweredAtSeen) {
		st.BandsSpent = nil
	}
	// 5. The hard cap, which does not reset when bands do.
	if st.Emissions >= maxEmissions {
		return Decision{}
	}

	band, ok := highestBand(m, th)
	if !ok || slices.Contains(st.BandsSpent, band) {
		return Decision{}
	}

	line := freshness.Render(m, notePath)
	st.BandsSpent = append(st.BandsSpent, band)
	st.AnsweredAtSeen = noteNewest
	st.Emissions++
	if len(line) > st.EmissionBytes {
		st.EmissionBytes = len(line)
	}

	// WRITE BEFORE EMIT. If this fails, nothing is emitted — the band would be unrecorded
	// and the next boundary would say it again.
	if err := save(dir, st); err != nil {
		// An unwritable state file disables the nudge PERMANENTLY — every later turn
		// re-reads a record that never records anything — so it is the failure most
		// worth saying, and it said nothing.
		rec.FailIn(StageStateWrite, dir, "cannot write the nudge state: "+err.Error()+
			" — the nudge will not fire again until it can be written")
		return Decision{}
	}

	rec.OKIn(StageStateWrite, dir)
	return Decision{Emit: line, Band: band}
}

func aboveFloor(m freshness.Measures) bool {
	if m.TurnsMeasured && m.Turns >= floorTurns {
		return true
	}
	return m.GrowthKnown && m.Growth >= floorGrowth
}

// highestBand returns the most severe band any measure crosses — ANY-OF, taking the max.
//
// Any-of because the measures fail independently: a session that burned 400k tokens in
// twelve turns and one that took 300 turns without moving the token count are both stale,
// and an all-of rule would silence exactly the lopsided cases three measures exist to
// catch.
func highestBand(m freshness.Measures, th Thresholds) (Band, bool) {
	// AN UNMEASURED MEASURE ABSTAINS, it does not read as zero. Each arm is guarded by its own
	// *Known/*Measured flag, so a session whose turns could not be counted is judged on growth and
	// branch work rather than being handed a turn count of 0 it never had.
	crosses := func(turns, growth, branch int) bool {
		if turns > 0 && m.TurnsMeasured && m.Turns >= turns {
			return true
		}
		if growth > 0 && m.GrowthKnown && m.Growth >= growth {
			return true
		}
		return branch > 0 && m.BranchKnown && m.BranchCommits >= branch
	}
	switch {
	case crosses(th.TurnsUrgent, th.GrowthUrgent, th.BranchUrgent):
		return BandUrgent, true
	case crosses(th.TurnsWarn, th.GrowthWarn, th.BranchWarn):
		return BandWarn, true
	case crosses(th.TurnsNotice, th.GrowthNotice, th.BranchNotice):
		return BandNotice, true
	}
	return "", false
}

// DecideContext is the guard for a session with NO NOTE, and it keeps every property Decide has:
// the client's re-entry flag first, this session's record, the hard cap, and the write before
// anything is emitted.
//
// What differs is what a band means. There is no note to answer, so a spent band re-arms when
// the context falls back below its edge — a compaction or a fresh start — and the next climb
// past it is said again. That is the only re-arm, and it costs a write only on the reading that
// drops a band.
func DecideContext(rec *hookfailures.Recorder, dir, sessionID string, stopHookActive bool, u ctxusage.Measure, windowSize int, model string, th Thresholds) Decision {
	if stopHookActive {
		return Decision{}
	}
	// No edges, no band: no emission and NO FILE, for the same reason as Decide.
	if th.ContextNotice <= 0 {
		return Decision{}
	}
	// An unmeasured context abstains; it is not a light one.
	if !u.TokensKnown {
		return Decision{}
	}

	band, crossed := contextBand(u.Tokens, th)
	st, status := statefile.Read[State](statePath(dir))
	switch {
	case status == statefile.Unreadable:
		// statefile.Read reports the STATUS rather than the error, so the detail names the file:
		// what a reader needs is which path to go and look at.
		rec.FailIn(StageStateRead, dir, "cannot read the nudge state at "+statePath(dir)+
			" — the context nudge is OFF for this session until it can be read")
		return Decision{}
	case status == statefile.Absent && !crossed:
		return Decision{} // nothing said, nothing to re-arm, nothing to write
	}
	if status == statefile.Absent || st.SessionID != sessionID {
		st = State{SessionID: sessionID}
	}

	kept := slices.DeleteFunc(slices.Clone(st.ContextBandsSpent), func(b Band) bool {
		return u.Tokens < contextEdge(b, th)
	})
	rearmed := len(kept) != len(st.ContextBandsSpent)
	st.ContextBandsSpent = kept

	if !crossed || slices.Contains(st.ContextBandsSpent, band) || st.Emissions >= maxEmissions {
		if rearmed {
			if err := save(dir, st); err != nil {
				// An unwritable state file disables the nudge PERMANENTLY — every later turn
				// re-reads a record that never records anything — so it is the failure most
				// worth saying, and it said nothing.
				rec.FailIn(StageStateWrite, dir, "cannot write the nudge state: "+err.Error()+
					" — the nudge will not fire again until it can be written")
				return Decision{}
			}

			rec.OKIn(StageStateWrite, dir)
		}
		return Decision{}
	}

	line := renderContext(u.Tokens, windowSize, band)
	st.ContextBandsSpent = append(st.ContextBandsSpent, band)
	st.Emissions++
	if len(line) > st.EmissionBytes {
		st.EmissionBytes = len(line)
	}
	if model != "" {
		st.Model = model
	}
	if windowSize > 0 {
		st.ContextWindowSize = windowSize
	}
	if err := save(dir, st); err != nil {
		// An unwritable state file disables the nudge PERMANENTLY — every later turn
		// re-reads a record that never records anything — so it is the failure most
		// worth saying, and it said nothing.
		rec.FailIn(StageStateWrite, dir, "cannot write the nudge state: "+err.Error()+
			" — the nudge will not fire again until it can be written")
		return Decision{}
	}

	rec.OKIn(StageStateWrite, dir)
	return Decision{Emit: line, Band: band}
}

func contextBand(tokens int, th Thresholds) (Band, bool) {
	for _, b := range []Band{BandUrgent, BandWarn, BandNotice} {
		if edge := contextEdge(b, th); edge > 0 && tokens >= edge {
			return b, true
		}
	}
	return "", false
}

func contextEdge(b Band, th Thresholds) int {
	switch b {
	case BandUrgent:
		return th.ContextUrgent
	case BandWarn:
		return th.ContextWarn
	}
	return th.ContextNotice
}

// renderContext is the line the agent reads, and it names two acts in order. The note first,
// because the human may not be there — an automatic compaction with a note on disk loses nothing
// a resume needs. Then the human, because when to shed the context is theirs to choose. Once the
// note exists this path goes quiet and the note's own bands take over.
//
// It names WHERE the note goes. A live session told only "write the checkpoint" wrote one at the
// project root, where the search does not look, so the warning would have kept firing at a
// session that had complied. Criterion 4 caps the line at 200 bytes.
func formatWindow(tokens int) string {
	if tokens >= 1_000_000 && tokens%1_000_000 == 0 {
		return fmt.Sprintf("%dM", tokens/1_000_000)
	}
	return fmt.Sprintf("%dk", tokens/1000)
}

func renderContext(tokens, windowSize int, band Band) string {
	plain := fmt.Sprintf("context %dk tokens, no checkpoint note (%s): write %s now unless nothing is "+
		"in flight, then tell the human and propose a moment to compact or start fresh",
		tokens/1000, band, checkpoint.FallbackPath(""))
	if windowSize <= 0 {
		return plain
	}
	pct := (int64(tokens)*100 + int64(windowSize)/2) / int64(windowSize)
	withWin := fmt.Sprintf("context %dk/%s (%d%%), no checkpoint note (%s): write %s now unless nothing is "+
		"in flight, then tell the human and propose a moment to compact or start fresh",
		tokens/1000, formatWindow(windowSize), pct, band, checkpoint.FallbackPath(""))
	if len(withWin) <= 200 {
		return withWin
	}
	return plain
}

// StatePath is exported because the SEALER reads this file. seals.jsonl must carry the
// emission counters — the plan's criterion-4 gate queries them there — and this package
// owns where they live. A second spelling of the path in checkpointseal would be the
// filename standing in for the record all over again.
func StatePath(dir string) string {
	return filepath.Join(dir, ".claude", "checkpoints", "nudge.json")
}

func statePath(dir string) string { return StatePath(dir) }

// load reads this session's state.
//
// A record belonging to a DIFFERENT session is not this session's state: the counters
// reset and the bands clear, because a new session has a fresh budget and has been told
// nothing yet.
//
// THIS COPY PREVIOUSLY LACKED THE RETRY AND THE TRI-STATE that freshness had. Both now
// come from internal/statefile, so a transient read failure on Windows no longer silently
// suppresses a nudge — and an unreadable record is still refused, which is this package's
// own policy and stricter than the gauge's.
func load(dir, sessionID string) (State, error) {
	st, status := statefile.Read[State](statePath(dir))
	switch status {
	case statefile.Absent:
		return State{SessionID: sessionID}, nil
	case statefile.Unreadable:
		// A corrupt or unreadable record is NOT an empty one. Treating it as empty
		// re-emits every band this session already spent, and on Stop a re-emission is a
		// loop rather than a duplicate.
		return State{}, errUnreadableState
	}
	if st.SessionID != sessionID {
		return State{SessionID: sessionID}, nil
	}
	return st, nil
}

// save writes the record, atomically, before anything is emitted.
//
// The atomicity matters for the same reason it does in the gauge — a truncating write
// leaves a window in which a concurrent reader sees an empty file and concludes no band
// has been spent — and the implementation is shared rather than repeated.
func save(dir string, st State) error {
	return statefile.Write(statePath(dir), st)
}
