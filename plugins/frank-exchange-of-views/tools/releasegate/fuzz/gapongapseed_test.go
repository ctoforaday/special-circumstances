package fuzz

import (
	"slices"
	"strings"
	"sync/atomic"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// A GAP ON A GAP BEFORE THE BENCH (plans/findings-fold.md §III.B7, §III.B0's gap row). Lens B raises a
// material gap G2 on lens A's gap G; A is G2's author. Neither moves it, so the dispatch dockets it at
// impasse, and each party owes a closing: B's states the wording and grades G should carry (the
// statement), A's its word (`--as`). A concedes by taking B's statement (`amend --accept G2`), which
// writes the statement on G and ends the docketing unruled; else the bench rules it, for B writing the
// statement as its own amend and regrade of G. While the docketing stands G is locked: A's amend,
// regrade and close of it are refused naming the docketing (record/gaplock.go).
//
// The stale drive's gap on a gap is graded below material and is never docketed, so this is the run
// that reaches the docketing's statements: gapOnGapSeed's. Its gap carries dirDisputeLost, so blue
// leaves it alone, no party's concession rotation takes it, and the bench answers it with a side.

// gogMintsMax bounds the gaps on a gap gapOnGapSeed's drive raises: the first, and one more where the
// first closed with the author's take never landed.
const gogMintsMax = 2

// The wording and grades B's closing states for G, subject prose the voice check reads as an amend's.
const (
	gogProblem         = "The gap's acceptance check names no outcome a reader could observe."
	gogRequiredFix     = "State the acceptance check as an outcome a reader can observe."
	gogAcceptanceCheck = "The acceptance check names an outcome a reader can observe."
)

// gogStatements is each statement B's closing tries, in order: the wording and the grades, the wording
// alone, the grades alone. A grade an earlier ruling on G decided is refused, so the wording alone
// follows; --no-text is the last road (fileClosing).
var gogStatements = [][]string{
	{"--problem", gogProblem, "--required-fix", gogRequiredFix, "--acceptance-check", gogAcceptanceCheck,
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--complexity", "low"},
	{"--problem", gogProblem, "--required-fix", gogRequiredFix, "--acceptance-check", gogAcceptanceCheck},
	{"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--complexity", "low"},
}

// subjectOfGapOnGap is the gap gapID is about and that gap's minter, G2's author, where gapID is a gap
// about a gap; ("", "") otherwise.
func (r *runner) subjectOfGapOnGap(gapID string) (subject, author string) {
	fam, err := record.FamilyOf(r.run())
	if err != nil {
		return "", ""
	}
	g := fam.Gap(gapID)
	if g == nil || g.Mint == nil || g.Mint.GetAboutKind() != recordpb.AboutKind_ABOUT_KIND_GAP {
		return "", ""
	}
	a, err := record.AuthorOfGap(r.run(), gapID)
	if err != nil {
		return "", ""
	}
	return g.Mint.GetAboutRef(), a
}

// lockedByGapOnGap reports whether a docketing stands on a gap about gapID, which locks gapID to its
// minter's every act but the take of that gap's statement (record/gaplock.go).
func (r *runner) lockedByGapOnGap(gapID string) bool {
	for _, d := range r.standingDocketings("") {
		if s, _ := r.subjectOfGapOnGap(d.GapID); s == gapID {
			return true
		}
	}
	return false
}

// heldForGapOnGap reports whether gapOnGapSeed's author keeps its gap open for the drive's gap about it:
// while that gap stands, the author closes nothing under it, so the bench's answer for the raiser has an
// open gap to apply the statement to. What a ruling for the raiser applies to a gap closed under its
// docketing's gap is a question the plan leaves open (reported, not driven).
func (r *runner) heldForGapOnGap(gapID string) bool {
	r.mu.Lock()
	live := r.gogLive
	r.mu.Unlock()
	if !r.forceGapOnGap || live == "" || !r.openOnRecord(live) {
		return false
	}
	s, _ := r.subjectOfGapOnGap(live)
	return s == gapID
}

// lockedBySubjectDocketing reports whether refusal is the lock on a lens's own gap while a gap about it
// is docketed: a conflict naming the lock. A drive acting on its own gap meets it as the record's
// answer, counted as the draw's.
func lockedBySubjectDocketing(args []string, refusal string) bool {
	if len(args) == 0 || !slices.Contains([]string{"amend", "regrade", "close"}, args[0]) {
		return false
	}
	env, ok := refusalEnvelopeIn(refusal)
	if !ok || env.Code != string(feov.Conflict) || !strings.Contains(env.Error, "is locked: gap") {
		return false
	}
	noteEither(args, "a lens's act on its gap while a gap about it is docketed", false)
	return true
}

// fileGapOnGapClosing is seatID's closing on gap id, a gap about a gap, docketed: the author's states
// its word where the docketing is at impasse, and the raiser's the statement (gogStatements), or
// --no-text where the record refuses every one.
func (r *runner) fileGapOnGapClosing(seatID, id, author string, args []string) bool {
	if seatID == author {
		impasse := false
		for _, d := range r.standingDocketings(id) {
			impasse = d.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE
		}
		if impasse {
			args = append(args, "--as", blueClosingWords[gogWordTurn.Add(1)%int64(len(blueClosingWords))])
			r.countGate("gog:author_word")
		}
		_, ok := r.admitFresh(id, args...)
		return ok
	}
	for _, st := range gogStatements {
		if _, err := r.exec(withJSON(append(slices.Clone(args), st...))...); err == nil {
			r.countGate("gog:statement")
			return true
		}
	}
	_, ok := r.admitFresh(id, append(args, "--no-text")...)
	if ok {
		r.countGate("closing_no_text")
	}
	return ok
}

// gogWordTurn rotates the author lens's closing word across the sweep, so each word is stated.
var gogWordTurn atomic.Int64

// raiseGapOnGap is gapOnGapSeed's lens raising a material gap on another lens's open gap, once a run and
// once more where the first closed with the author's take not yet landed: G is the first open gap of
// another lens's about a sentence, an anchor or a section, with no gap about it and nothing before the
// bench.
func (r *runner) raiseGapOnGap(seatID string) {
	if !r.forceGapOnGap {
		return
	}
	r.mu.Lock()
	n, live, conceded := r.gogMints, r.gogLive, r.gogConceded
	r.mu.Unlock()
	if n >= gogMintsMax || (n > 0 && conceded) || (live != "" && r.openOnRecord(live)) {
		return
	}
	b, ok := r.board()
	if !ok {
		return
	}
	open := r.openGaps()
	about := map[string]bool{}
	for _, e := range b.Events {
		if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok && m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_GAP {
			about[m.GetAboutRef()] = true
		}
	}
	var g string
	for _, e := range b.Events {
		m, ok := recordpb.BodyAs[*recordpb.Mint](e)
		if !ok || m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_GAP || m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_INQUIRY ||
			!strings.HasPrefix(e.GetSeatId(), "red-lens") || e.GetSeatId() == seatID || !slices.Contains(open, m.GetGapId()) ||
			about[m.GetGapId()] || r.beforeTheBench(m.GetGapId()) {
			continue
		}
		g = m.GetGapId()
		break
	}
	if g == "" {
		return
	}
	r.mu.Lock()
	if r.gogMints != n {
		r.mu.Unlock()
		return
	}
	r.gogMints++
	r.mu.Unlock()
	out, err := r.exec(withJSON([]string{"mint", "--seat-id", seatID, "--key", "gog-" + g, "--about-kind", "gap", "--about", g,
		"--class", "spec_underspecification", "--problem", "The gap's required fix names no outcome a reader could check.",
		"--fix", dirDisputeLost, "--check-kind", "document", "--check", "the required fix names an outcome a reader can check",
		"--reason", "fuzz: the subject gap's fix, raised on " + g,
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--complexity", "low"})...)
	g2 := gapIDOf(out)
	if err != nil || g2 == "" {
		r.noteActErr("gapOnGapSeed's mint of a gap on " + g + " was refused: " + firstLine(out))
		return
	}
	r.noteMint(seatID, g2)
	r.mu.Lock()
	r.gogLive = g2
	r.mu.Unlock()
	r.countGate("gog:raised")
}

// authorTakesGapOnGap is gapOnGapSeed's author lens conceding a docketing on a gap about its gap by
// taking the raiser's statement (`amend --accept G2`), once a run: the tool writes the statement on G
// answering G2, and the docketing ends with no ruling. Where the raiser has not stated yet, the bench
// rules it.
func (r *runner) authorTakesGapOnGap(seatID string) {
	r.mu.Lock()
	done := !r.forceGapOnGap || r.gogConceded
	r.mu.Unlock()
	if done {
		return
	}
	for _, d := range r.standingDocketings("") {
		if d.Cause != recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE {
			continue
		}
		subject, author := r.subjectOfGapOnGap(d.GapID)
		if subject == "" || author != seatID || !r.openOnRecord(subject) {
			continue
		}
		st, found, err := record.StatementOf(r.run(), d.GapID)
		if err != nil || !found || st.Withdrawn || (st.Wording == nil && st.Grades == nil) {
			continue
		}
		if _, ok := r.admitFresh(subject, "amend", "--seat-id", seatID, "--accept", d.GapID,
			"--reason", "fuzz: "+seatID+" takes "+d.GapID+"'s statement on its gap "+subject+", conceding the docketing"); !ok {
			return
		}
		r.mu.Lock()
		r.gogConceded = true
		r.mu.Unlock()
		r.countGate("concession:author:amend")
		r.endedUnruled([]*record.Docketing{d}, seatID+"'s take of "+d.GapID+"'s statement")
		return
	}
}

// closeTakenGapOnGap is the raiser closing its gap on a gap once the author took its statement: the
// amend answering it wrote what it stated, so the defect is repaired.
func (r *runner) closeTakenGapOnGap(seatID string) {
	r.mu.Lock()
	live, conceded := r.gogLive, r.gogConceded
	r.mu.Unlock()
	if !r.forceGapOnGap || !conceded || live == "" || r.minterOf(live) != seatID || !r.openOnRecord(live) || r.beforeTheBench(live) {
		return
	}
	r.admitFresh(live, "close", "--seat-id", seatID, "--id", live, "--as", "repaired",
		"--reason", "fuzz: the author's amend took the statement on "+live,
		"--verified-by", seatID, "--verified-with", "fuzz", "--verified-against", "rec")
}
