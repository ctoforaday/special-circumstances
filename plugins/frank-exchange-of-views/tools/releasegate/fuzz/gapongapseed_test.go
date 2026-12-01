package fuzz

import (
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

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

// playsGapOnGap reports whether gapID is the gap on a gap gapOnGapSeed's drive raised, which its raiser's
// drawn acts leave alone. Its class goes by grade and it is raised at medium, so one drawn regrade below
// medium leaves it material to nobody: no seat is readied on it, and the dispatch dockets it never.
func (r *runner) playsGapOnGap(gapID string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.forceGapOnGap && r.gogLive == gapID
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
			args = append(args, "--as", authorClosingWords[gogWordTurn.Add(1)%int64(len(authorClosingWords))])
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
	// ONE AT A TIME: a mint counted and not yet live is in flight. Two on one gap, docketed together, each
	// lock it to the other's take, and the author then takes neither.
	if n >= gogMintsMax || (n > 0 && (conceded || live == "")) || (live != "" && r.openOnRecord(live)) {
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
// answering G2, and the docketing ends with no ruling. The raiser sitting beside it states its statement
// in its own time, so the author waits for that (raiserStates): an author that sat through first left its
// gap on a gap to the bench, and a run whose two tries both did took nothing. Where the raiser is not
// sitting, or ends its sitting without stating, the bench rules it.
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
		if !r.raiserStates(seatID, d.GapID) {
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

// raiserWait bounds the author's wait for the raiser's statement (raiserStates): a raiser that neither
// states nor returns in it is left to the bench.
const raiserWait = 90 * time.Second

// raiserStates reports whether the raiser's statement stands on g2, a gap about a gap, waiting for it
// while the raiser's own sitting is open beside the author's.
func (r *runner) raiserStates(author, g2 string) bool {
	raiser := r.minterOf(g2)
	for deadline := time.Now().Add(raiserWait); ; time.Sleep(20 * time.Millisecond) {
		// What a lens beside it asks of it is served meanwhile (askSubjectAct): that raiser may be waiting on it.
		r.serveSubjectActs(author)
		// READ BEFORE THE STATEMENT: a raiser that states and returns between the two reads has stated.
		r.mu.Lock()
		sitting := r.unreturned[raiser] > 0
		r.mu.Unlock()
		st, found, err := record.StatementOf(r.run(), g2)
		if err != nil || !found || st.Withdrawn {
			return false
		}
		if st.Wording != nil || st.Grades != nil {
			return true
		}
		if !sitting || time.Now().After(deadline) {
			return false
		}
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

// THE AUTHOR WAITS FOR THE STATEMENT OF A RAISER SITTING BESIDE IT, and takes it: the raiser states once the
// author is already waiting, and the author's `amend --accept` lands and ends the docketing unruled. A raiser
// that is not sitting, and one whose sitting ends with nothing stated, leave the gap to the bench.
func TestTheAuthorLensWaitsForTheRaisersStatement(t *testing.T) {
	r, author, g := proposalRun(t, dirDisputeLost)
	r.forceGapOnGap = true
	raiser, g2 := docketedGapOnGap(t, r, author, g)
	r.dispatchSits("lens", author)
	takes := func() bool {
		start := time.Now()
		r.authorTakesGapOnGap(author)
		if r.actErr != "" {
			t.Fatalf("the author's take: %s", r.actErr)
		}
		if d := time.Since(start); d > raiserWait/2 {
			t.Errorf("the author waited %s for a raiser that left nothing to wait for", d)
		}
		return r.docketTally()["concession:author:amend"] == 1
	}
	if takes() {
		t.Fatal("the author took a statement nobody made")
	}
	for _, states := range []bool{false, true} {
		r.dispatchSits("lens", raiser)
		waited := make(chan struct{})
		go func() {
			defer close(waited)
			time.Sleep(300 * time.Millisecond)
			if states {
				r.fileClosings(raiser)
				return
			}
			r.dispatchReturns(raiser, false)
		}()
		got := takes()
		<-waited
		if got != states {
			t.Fatalf("the raiser stating %t beside the author: the author took it %t", states, got)
		}
	}
	if len(r.standingDocketings(g2)) > 0 || r.docketings()[0].Ruled() {
		t.Errorf("%s's docketing stands, or was ruled, after its author's take", g2)
	}
}

// docketedGapOnGap is another lens's material gap on g, author's, docketed at impasse: its raiser's seat and
// its id.
func docketedGapOnGap(t *testing.T, r *runner, author, g string) (raiser, g2 string) {
	t.Helper()
	raiser = fuzzLensSeats[1]
	r.dispatchSits("lens", raiser)
	g2 = gapIDOf(r.mustExec(t, "--json", "--seat-id", raiser, "mint", "--about-kind", "gap", "--about", g, "--class", "spec_underspecification",
		"--check-kind", "document", "--check", "acc", "--problem", "the gap's check cannot fail", "--fix", dirDisputeLost,
		"--severity", "high", "--impact", "high", "--likelihood", "high", "--reason", "fuzz reason"))
	r.noteMint(raiser, g2)
	r.dispatchReturns(raiser, false)
	// THE AUTHOR SITS ON IT AND MOVES NOTHING until the dispatch dockets it at impasse.
	for range 6 {
		r.chairPlans(t)
		if len(r.standingDocketings(g2)) > 0 {
			break
		}
		r.openUnderAgent = true
		r.dispatchSits("lens", author)
		r.openUnderAgent = false
		r.dispatchReturns(author, r.envelopeEnds(author))
	}
	ds := r.standingDocketings(g2)
	if r.actErr != "" || len(ds) != 1 || ds[0].Cause != recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE {
		t.Fatalf("docketings standing on %s: %v (%s)", g2, ds, r.actErr)
	}
	return raiser, g2
}

// A CLOSING RESTATED AFTER THE AUTHOR TOOK IT IS NO DEFECT (seed 29): the raiser states its closing, the author
// sitting alongside concedes the docketing by it, and the restatement is refused for want of a docketing.
// It is one while the docketing stands, where nothing ever docketed the gap, and where the bench ruled it.
func TestAClosingRestatedAfterAConcessionIsNoDefect(t *testing.T) {
	r, author, g := proposalRun(t, dirDisputeLost)
	restate := func(seat, id string) string {
		was := r.repeatsRefused
		r.repeatRefused(seat, "closing", "--id", id, "--reason", "fuzz: the closing again, restated", "--no-text")
		got := r.repeatErr
		if r.repeatErr = ""; got == "" && r.repeatsRefused > was {
			return "refused"
		}
		return got
	}
	raiser, g2 := docketedGapOnGap(t, r, author, g)
	r.dispatchSits("lens", raiser)
	if got := restate(author, g); !strings.Contains(got, "was refused without naming") {
		t.Errorf("a closing on a gap nothing docketed: %q, want the defect", got)
	}
	r.mustExec(t, append([]string{"--json", "--seat-id", raiser, "closing", "--id", g2, "--reason", "fuzz: closing"}, gogStatements[0]...)...)
	if got := restate(raiser, g2); got != "refused" {
		t.Errorf("restated while its docketing stands: %q, want refused", got)
	}
	ended := func() bool { return r.closingDocketEnded([]string{"--id", g2}) }
	if ended() {
		t.Error("a standing docketing reads as ended")
	}
	r.dispatchSits("lens", author)
	r.mustExec(t, "--json", "--seat-id", author, "amend", "--accept", g2, "--reason", "fuzz: taken")
	if got := restate(raiser, g2); got != "" || !ended() {
		t.Errorf("restated after the author's take: %q, ended %t; want no defect", got, ended())
	}
	// ANOTHER REFUSAL OF IT IS THE DEFECT STILL: the ending answers for the words it causes alone.
	if r.repeatRefused(raiser, "closing", "--id", g2, "--no-text"); !strings.Contains(r.repeatErr, "was refused without naming") {
		t.Errorf("a closing with no reason, after the take: %q, want the defect", r.repeatErr)
	}
	r.repeatErr = ""
	// A READ THAT MISSES IS NOT AN ENDING, and the excuse is the closing's alone.
	if r.closingDocketEnded([]string{"--reason", "x"}) || r.closingDocketEnded([]string{"--id"}) || r.closingDocketEnded([]string{"--id", "G-00000000"}) {
		t.Error("a closing naming no docketed gap reads as ended")
	}
}

// A GAP THE ROTATION LEAVES HIDES NONE AFTER IT: blue's sitting meets a dispute scenario's docketed gap first,
// which it concedes none of, and takes the raiser's statement on the next one.
func TestAGapTheAuthorLeavesHidesNoneAfterIt(t *testing.T) {
	r, lens, first := proposalRun(t, dirDisputeLost, "--new", "A § fuzz sentence, repaired.")
	r.dispatchSits("lens", lens)
	second := gapIDOf(r.mustExec(t, "--json", "--seat-id", lens, "mint", "--quote", "A § fuzz sentence to anchor findings.",
		"--class", "spec_underspecification", "--check-kind", "document", "--check", "acc", "--problem", "fuzz problem two", "--fix", dirApply,
		"--new", "A § fuzz sentence, rewritten.", "--severity", "high", "--impact", "high", "--likelihood", "high", "--reason", "fuzz reason"))
	r.noteMint(lens, second)
	r.dispatchReturns(lens, false)
	r.exchangeOn(t)
	r.dispatchSits("blue", "blue-respond")
	for _, g := range []string{first, second} {
		if r.authorProposal("blue-respond", "close", g) != g {
			t.Fatalf("blue's close on %s: %s", g, r.actErr)
		}
	}
	r.dispatchReturns("blue-respond", false)
	r.dispatchSits("lens", lens)
	r.dispatchReturns(lens, false)
	r.chairPlans(t)
	ds := r.standingDocketings("")
	if r.actErr != "" || len(ds) != 2 || ds[0].GapID != first {
		t.Fatalf("docketings %v, want %s's and then %s's (%s)", ds, first, second, r.actErr)
	}
	r.dispatchSits("blue", "blue-respond")
	rotationAt(t, &authorAcceptTurn, 0)
	r.concedeByAccept("blue-respond")
	if left := r.standingDocketings(""); r.actErr != "" || len(left) != 1 || left[0].GapID != first {
		t.Errorf("after blue's concession %d docketing(s) stand, want %s's alone: %s", len(left), first, r.actErr)
	}
}

// THE AUTHOR TAKES WHAT THE RAISER'S CLOSING STATES, a wording, grades or both, and waits for none where the
// closing states no text.
func TestTheAuthorLensTakesEachStatementAndWaitsForNoText(t *testing.T) {
	for _, c := range []struct {
		name      string
		statement []string
		takes     bool
	}{
		{"a wording and grades", gogStatements[0], true},
		{"a wording", gogStatements[1], true},
		{"grades", gogStatements[2], true},
		{"no text", []string{"--no-text"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r, author, g := proposalRun(t, dirDisputeLost)
			raiser, g2 := docketedGapOnGap(t, r, author, g)
			r.forceGapOnGap = true
			r.dispatchSits("lens", raiser)
			r.mustExec(t, append([]string{"--json", "--seat-id", raiser, "closing", "--id", g2, "--reason", "fuzz: closing"}, c.statement...)...)
			r.dispatchSits("lens", author)
			start := time.Now()
			r.authorTakesGapOnGap(author)
			if d := time.Since(start); d > raiserWait/2 {
				t.Errorf("the author waited %s for a raiser that has argued its closing", d)
			}
			if got := r.docketTally()["concession:author:amend"] == 1; r.actErr != "" || got != c.takes {
				t.Errorf("the author took it %t, want %t: %s", got, c.takes, r.actErr)
			}
		})
	}
}

// THE DRIVE RAISES ONE GAP ON A GAP AT A TIME: a second lens raises none while the first's mint is in flight,
// or its gap stands open, and one more once that gap is closed with the take not landed.
func TestTheDriveRaisesOneGapOnAGapAtATime(t *testing.T) {
	r, _, g := proposalRun(t, dirDisputeLost)
	r.forceGapOnGap = true
	raiser, other := fuzzLensSeats[1], fuzzLensSeats[2]
	onGap := func() (n int) {
		b, ok := r.board()
		if !ok {
			t.Fatal("the board could not be read")
		}
		for _, e := range b.Events {
			if m := e.GetMint(); m != nil && m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_GAP {
				n++
			}
		}
		return n
	}
	raises := func(seat, when string, want int) {
		t.Helper()
		before := onGap()
		r.dispatchSits("lens", seat)
		r.raiseGapOnGap(seat)
		r.dispatchReturns(seat, false)
		if got := onGap() - before; r.actErr != "" || got != want {
			t.Fatalf("%s: %d gap(s) on a gap raised, want %d: %s", when, got, want, r.actErr)
		}
	}
	r.gogMints = 1
	raises(other, "the first mint in flight", 0)
	r.gogMints = 0
	raises(raiser, "none raised yet", 1)
	first := r.gogLive
	if s, _ := r.subjectOfGapOnGap(first); s != g {
		t.Fatalf("the gap raised is about %q, want %s", s, g)
	}
	// A GAP ON A GAP THAT ONCE STOOD KEEPS THE DRIVE OFF ITS SUBJECT: the second is about another gap.
	r.mustExec(t, "--json", "--seat-id", raiser, "mint", "--quote", "A § fuzz sentence to anchor findings.", "--class", "spec_underspecification",
		"--check-kind", "document", "--check", "acc", "--problem", "fuzz problem two", "--fix", dirDisputeLost,
		"--severity", "high", "--impact", "high", "--likelihood", "high", "--reason", "fuzz reason")
	raises(other, "the first standing open", 0)
	r.dispatchSits("lens", raiser)
	r.admitFresh(first, "close", "--seat-id", raiser, "--id", first, "--as", "not_a_defect", "--reason", "fuzz: closed",
		"--verified-by", raiser, "--verified-with", "fuzz", "--verified-against", "rec")
	r.gogConceded = true
	raises(other, "the first closed, its take landed", 0)
	r.gogConceded = false
	raises(other, "the first closed, its take not landed", 1)
}

// A DRAWN REGRADE BELOW MEDIUM TAKES THE PLAY'S GAP ON A GAP OFF THE DOCKET: at medium its author's silent
// sitting brings it to impasse, and at low no plan readies its author or dockets it. The drive's raiser
// leaves the play's gap alone (playsGapOnGap).
func TestARegradedGapOnGapIsNeverDocketed(t *testing.T) {
	for _, low := range []bool{false, true} {
		r, author, g := proposalRun(t, dirDisputeLost)
		raiser := fuzzLensSeats[1]
		r.dispatchSits("lens", raiser)
		g2 := gapIDOf(r.mustExec(t, "--json", "--seat-id", raiser, "mint", "--about-kind", "gap", "--about", g, "--class", "spec_underspecification",
			"--check-kind", "document", "--check", "acc", "--problem", "the gap's check cannot fail", "--fix", dirDisputeLost,
			"--severity", "medium", "--impact", "medium", "--likelihood", "medium", "--reason", "fuzz reason"))
		r.noteMint(raiser, g2)
		if low {
			r.mustExec(t, "--json", "regrade", "--seat-id", raiser, "--id", g2, "--severity", "low", "--reason", "fuzz: the raiser's drawn regrade")
		}
		r.dispatchReturns(raiser, false)
		for range 4 {
			r.chairPlans(t)
			r.openUnderAgent = true
			r.dispatchSits("lens", author)
			r.openUnderAgent = false
			r.dispatchReturns(author, r.envelopeEnds(author))
		}
		if got := len(r.standingDocketings(g2)) > 0; r.actErr != "" || got == low {
			t.Errorf("regraded low %t: docketed %t; %s", low, got, r.actErr)
		}
	}
	r := &runner{gogLive: "G-00000001"}
	if r.playsGapOnGap("G-00000001") {
		t.Error("a run that is not gapOnGapSeed's plays a gap on a gap")
	}
	if r.forceGapOnGap = true; !r.playsGapOnGap("G-00000001") || r.playsGapOnGap("G-00000002") {
		t.Error("gapOnGapSeed's play is the gap it raised, and no other")
	}
}
