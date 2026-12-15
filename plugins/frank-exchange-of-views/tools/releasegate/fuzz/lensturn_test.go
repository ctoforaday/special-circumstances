package fuzz

import (
	"fmt"
	"slices"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportheading"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// THE LENS'S TURN ON A GAP COMES WITH BLUE'S ACT (ruled by gblock 2026-10-30), OR WITH AN EDIT OF ITS
// SENTENCE UNDER ANOTHER GAP'S NAME, AND THE LENS GOES BEFORE THE DOCKET (ruled by gblock 2026-10-31).
//
// The engine sits the lenses before blue in an epoch, so a lens engaged on a gap blue has not acted
// on since the lens's own last act there audits an answer that does not exist yet: on universe-m36,
// seven lens sittings each recorded "blue has not edited" before blue sat. tallyLensTurns holds every
// plan the chair relays to the rule from the record's own acts, read here and not through the
// dispatch's fold: a lens engaged on a gap is a failure unless blue moved it after the lens's latest
// turn there — its mint, an act, or the opening of a closed sitting it was engaged on, silent or not —
// where blue's acts include an evidence anchor placed as the gap's answer and a REACHING RETIRE, one
// taking out the anchor the gap is about or whose reading it carries (gblock, 2026-11-03),
// and after the bench's latest remand of it; and a gap blue is engaged on whose minter's turn HAS
// come must engage that lens too, so the rule never holds a lens off blue's answer.
//
// A plan's docket comes after the lens: on universe-m37 the dispatch docketed six gaps with the lens's
// audit of blue's answer still to come, and the lens closed five of them minutes after. A gap the plan
// dockets whose lens's turn stands is a failure unless the lens has sat on it since its floor, which is
// the audit the docket waited for.

// gapActs is, per gap, the stream position of each act on it and the seat that recorded it, by the
// fields the acts name a gap in.
type gapActs map[string][]struct {
	seat string
	at   int
}

// actsOnGaps reads every act on a gap off evs — an act naming it — and every change to what a gap is
// about that names no gap (changes: a reaching retire or cut, a changed fate, a question part's record), each its lens's turn and
// no act of blue's on it (F-FATE, 2026-11-24), and each gap's mint position. carried is each citation's
// gaps that carry a reading of it (carryingOf): with the gap an anchor is about, what a retire of the
// anchor, or a cut that took it, reaches. A cut of a gap's own marker is that gap's raiser's turn too
// (F21), whatever gap the cut names.
func actsOnGaps(evs []*record.Event, carried map[string][]string) (acts, changes gapActs, minted map[string]int) {
	acts, changes, minted = gapActs{}, gapActs{}, map[string]int{}
	author := record.AuthorsOn(evs)
	answering := map[string]string{}                // evidence anchor → the gap it was placed as the answer to
	about := map[string][]string{}                  // anchor → the gaps minted about it
	anchored := map[string][]string{}               // inquiry id → the gaps minted about it
	aboutSection := map[string][]string{}           // a section's heading key → the gaps minted about it
	last := map[string]*recordpb.Inquiry{}          // inquiry id → its previous record
	aboutPart := map[string][]string{}              // a question part's id, "" for the question → the gaps minted about it
	lastPart := map[string]*recordpb.QuestionPart{} // part id → its previous coverage
	onGap := map[string][]string{}                  // gap → the gaps minted about it
	minterOf := map[string]string{}                 // gap → its minter
	addTo := func(to gapActs, seat string, at int, gaps ...string) {
		for _, g := range gaps {
			if g != "" {
				to[g] = append(to[g], struct {
					seat string
					at   int
				}{seat, at})
			}
		}
	}
	add := func(seat string, at int, gaps ...string) { addTo(acts, seat, at, gaps...) }
	for i, e := range evs {
		seat := e.GetSeatId()
		if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok {
			if _, seen := minted[m.GetGapId()]; !seen {
				minted[m.GetGapId()] = i
			}
			if _, seen := minterOf[m.GetGapId()]; !seen {
				minterOf[m.GetGapId()] = seat
			}
			switch m.GetAboutKind() {
			case recordpb.AboutKind_ABOUT_KIND_GAP:
				onGap[m.GetAboutRef()] = append(onGap[m.GetAboutRef()], m.GetGapId())
			case recordpb.AboutKind_ABOUT_KIND_INQUIRY:
				anchored[m.GetAboutRef()] = append(anchored[m.GetAboutRef()], m.GetGapId())
			case recordpb.AboutKind_ABOUT_KIND_SECTION:
				k := reportheading.HeadingKey(m.GetAboutRef())
				aboutSection[k] = append(aboutSection[k], m.GetGapId())
			case recordpb.AboutKind_ABOUT_KIND_ANCHOR:
				about[m.GetAboutRef()] = append(about[m.GetAboutRef()], m.GetGapId())
			case recordpb.AboutKind_ABOUT_KIND_QUESTION:
				aboutPart[m.GetAboutRef()] = append(aboutPart[m.GetAboutRef()], m.GetGapId())
			}
		}
		// THE RAISER'S REGRADE AND ITS AMEND ARE ITS ACTS ON THE GAP (§III.B3: the amend is the author's
		// turn), and the minter's naming a gap about its gap is its act there.
		// AND ITS CLOSE, AMEND OR REGRADE OF ITS GAP CHANGES WHAT EACH OTHER GAP ABOUT IT IS ABOUT (§III.B7):
		// each one's raiser's turn, and no answer there.
		// THE BENCH'S AMEND AND REGRADE OF A GAP ANSWERING A GAP ABOUT IT, its application of a ruling for
		// that gap's raiser, are the gap's minter's version of it, as the bench's application edit is the
		// author's change to a sentence (turnsOnGaps): the minter's act on the gap, and its answer on the
		// gap the ruling was on. Any other bench regrade (a restore at grade movement) is the bench's own.
		asMinter := func(gap, answers string) string {
			if answers != "" && seatclass.RoleOfSeat(seat) == "bench" && minterOf[gap] != "" {
				return minterOf[gap]
			}
			return seat
		}
		// THE GAP'S CHANGE BY ITS MINTER, OR BY THE BENCH, reaches each gap about it but the one it names as
		// its author's change there (record.lensTurnActsOf).
		reachesOnGap := func(gap, answers string) {
			if seat != minterOf[gap] && seatclass.RoleOfSeat(seat) != "bench" {
				return
			}
			addTo(changes, minterOf[gap], i, slices.DeleteFunc(slices.Clone(onGap[gap]), func(g string) bool { return g == answers })...)
		}
		if b, ok := recordpb.BodyAs[*recordpb.Regrade](e); ok {
			add(asMinter(b.GetGapId(), b.GetAnswers()), i, b.GetGapId(), b.GetAnswers())
			reachesOnGap(b.GetGapId(), b.GetAnswers())
		}
		if b, ok := recordpb.BodyAs[*recordpb.Amend](e); ok {
			add(asMinter(b.GetGapId(), b.GetAnswers()), i, b.GetGapId(), b.GetAnswers())
			reachesOnGap(b.GetGapId(), b.GetAnswers())
		}
		if b, ok := recordpb.BodyAs[*recordpb.Close](e); ok {
			add(seat, i, b.GetGapId())
			reachesOnGap(b.GetGapId(), "")
		}
		if b, ok := recordpb.BodyAs[*recordpb.Closing](e); ok {
			add(seat, i, b.GetGapId())
		}
		// A REMOVAL REACHES THE GAP ABOUT ITS ANCHOR, AND EACH GAP CARRYING A READING OF IT: the one it
		// names is its act, every other its lens's turn. A cut also changes the gap whose own marker it
		// took (F21, the raiser's turn), named or not. A CHANGE IT REACHES IS ENTERED UNDER THE REACHED
		// GAP'S AUTHOR, whoever wrote it (record.lensTurnActsOf): the bench's retire or cut applying a
		// ruling for the raiser is no party's act and the raiser's turn on every other gap on the anchor
		// (plans/findings-fold.md §III.B0), and entered under the bench it gave no lens its turn (seed 21
		// at c8b5a32e2).
		reaches := func(answers string, anchors []string, ownMarker bool) {
			add(seat, i, answers)
			reached := map[string]bool{answers: true}
			for _, a := range anchors {
				if _, gap := minted[a]; gap && ownMarker {
					addTo(changes, author(a), i, a)
				}
				for _, g := range slices.Concat(about[a], carried[a]) {
					if !reached[g] {
						reached[g] = true
						addTo(changes, author(g), i, g)
					}
				}
			}
		}
		if b, ok := recordpb.BodyAs[*recordpb.BlueEdit](e); ok {
			reaches(b.GetAnswers(), b.GetRemovedAnchors(), true)
		}
		if b, ok := recordpb.BodyAs[*recordpb.Retire](e); ok {
			reaches(b.GetAnswers(), b.GetAnchors(), false)
		}
		if b, ok := recordpb.BodyAs[*recordpb.Computation](e); ok {
			answering[b.GetComputationId()] = b.GetAnswers()
			add(seat, i, b.GetAnswers())
		}
		if b, ok := recordpb.BodyAs[*recordpb.Cite](e); ok {
			answering[b.GetLabel()] = b.GetAnswers()
			add(seat, i, b.GetAnswers())
		}
		if b, ok := recordpb.BodyAs[*recordpb.Reproduce](e); ok {
			add(seat, i, answering[b.GetComputationId()])
		}
		if b, ok := recordpb.BodyAs[*recordpb.Verify](e); ok {
			add(seat, i, answering[b.GetAnchor()])
		}
		// A FATE BLUE CHANGED — status, reason or method against the inquiry's previous record — changes
		// what the gaps about it are about (ruled by gblock 2026-11-05): those minted about the inquiry,
		// and those minted about a section that prints it, before the change or after. It gives each
		// one's lens its turn; the one it names (`answers`) it answers, changed or not (F-FATE,
		// 2026-11-24). A proposal is no act and no turn.
		if b, ok := recordpb.BodyAs[*recordpb.Inquiry](e); ok {
			add(seat, i, b.GetAnswers())
			was := last[b.GetInquiryId()]
			last[b.GetInquiryId()] = b
			if was != nil && seatclass.RoleOfSeat(seat) == "blue" &&
				(was.GetStatus() != b.GetStatus() || was.GetReason() != b.GetReason() || was.GetMethod() != b.GetMethod()) {
				on := slices.Clone(anchored[b.GetInquiryId()])
				for _, st := range []recordpb.InquiryStatus{was.GetStatus(), b.GetStatus()} {
					on = append(on, aboutSection[reportheading.HeadingKey(reportheading.InquirySectionOf(recordpb.Word(st)))]...)
				}
				addTo(changes, seat, i, slices.DeleteFunc(on, func(g string) bool { return g == b.GetAnswers() })...)
			}
		}
		// A QUESTION PART'S RECORD IS ITS AUTHOR'S ANSWER ON THE GAP IT NAMES (§III.B0's inquiry row). Naming
		// none, one blue records changes what a gap about the question is about: a split gives the gap about
		// the whole question its raiser's turn, and a part's coverage, changed in its word or its reason from
		// the one before, or its first, gives each gap about that part its raiser's.
		if b, ok := recordpb.BodyAs[*recordpb.QuestionPart](e); ok {
			add(seat, i, b.GetAnswers())
			part := ""
			moved := seatclass.RoleOfSeat(seat) == "blue"
			if b.GetSupersedesCoverage() != "" {
				part = b.GetPartId()
				was := lastPart[part]
				moved = moved && (was == nil || was.GetCoverage() != b.GetCoverage() || was.GetReason() != b.GetReason())
				if seatclass.RoleOfSeat(seat) == "blue" {
					lastPart[part] = b
				}
			}
			if moved {
				addTo(changes, seat, i, slices.DeleteFunc(slices.Clone(aboutPart[part]), func(g string) bool { return g == b.GetAnswers() })...)
			}
		}
	}
	return acts, changes, minted
}

// turnsOnGaps is acts with what else ends or begins a lens's turn: blue's edit of a sentence a gap is
// anchored on, under whatever name it answers (the record's `reopened`), and the opening of each closed
// sitting a lens was dispatched onto the gap for. A sitting nothing has closed yet is no turn taken, and
// nor is one that did not finish (ruled by gblock 2026-11-11): a failed sitting (failed: record.FailedSittings,
// the record's one answer to whether a sitting failed, which runOne holds to the drive's own count). Its
// silence on the gap audited nothing, and the lens's turn stands.
func turnsOnGaps(evs []*record.Event, at record.WindowIndex, failed []record.FailedSitting, acts gapActs) (turns, sittings gapActs) {
	turns, sittings = gapActs{}, gapActs{}
	author := record.AuthorsOn(evs)
	for g, as := range acts {
		turns[g] = append(turns[g], as...)
	}
	add := func(to gapActs, seat string, i int, gaps ...string) {
		for _, g := range gaps {
			to[g] = append(to[g], struct {
				seat string
				at   int
			}{seat, i})
		}
	}
	type seatSitting struct {
		seat    string
		sitting int
	}
	noTurn := map[seatSitting]bool{}
	for _, f := range failed {
		noTurn[seatSitting{f.SeatID, f.Sitting}] = true
	}
	openings := map[string][]int{}
	agentOf := map[int]string{}
	stops := map[string][]int{}
	for i, e := range evs {
		if seat, opens := at.Opens(e); opens {
			openings[seat] = append(openings[seat], i)
		}
		if a := recordpb.AgentOpening(e); a != "" {
			agentOf[i] = a
		}
		if b, ok := recordpb.BodyAs[*recordpb.SittingClose](e); ok && b.GetAgentId() != "" {
			stops[b.GetAgentId()] = append(stops[b.GetAgentId()], i)
		}
		// A CHANGE TO A GAP'S SENTENCE IS ITS AUTHOR'S TURN-GIVING CHANGE, whoever wrote it: the bench's
		// application of a ruling included.
		if b, ok := recordpb.BodyAs[*recordpb.BlueEdit](e); ok && b.GetOld() != b.GetNew() {
			for _, g := range b.GetReopened() {
				add(turns, author(g), i, g)
			}
		}
	}
	firstAfter := func(xs []int, i int) (int, bool) {
		for _, x := range xs {
			if x > i {
				return x, true
			}
		}
		return 0, false
	}
	for i, e := range evs {
		d, ok := recordpb.BodyAs[*recordpb.Dispatch](e)
		if !ok {
			continue
		}
		start, sat := firstAfter(openings[d.GetSeatId()], i)
		if !sat {
			continue
		}
		_, closed := firstAfter(openings[d.GetSeatId()], start)
		if !closed && agentOf[start] != "" {
			_, closed = firstAfter(stops[agentOf[start]], start)
		}
		// A LENS'S SITTING ONLY: a sitting of blue's opens nothing to audit. Its acts do, and they are read
		// as acts.
		if closed && seatclass.RoleOfSeat(d.GetSeatId()) == "lens" && !noTurn[seatSitting{d.GetSeatId(), at.Of(evs[start]).Sitting}] {
			add(sittings, d.GetSeatId(), start, d.GetGapIds()...)
			add(turns, d.GetSeatId(), start, d.GetGapIds()...)
		}
	}
	return turns, sittings
}

// carryingOf is each citation's gaps of a class a reading defines minted about it, by any seat, in
// mint order (record.ReadingBehind names the reading each stands on).
func (r *runner) carryingOf() (map[string][]string, bool) {
	b, ok := r.board()
	if !ok {
		return nil, false
	}
	out := map[string][]string{}
	for _, e := range b.Events {
		if m, isM := recordpb.BodyAs[*recordpb.Mint](e); isM && m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_ANCHOR &&
			slices.Contains(record.ReadingMintedClasses(), m.GetClass()) {
			out[m.GetAboutRef()] = append(out[m.GetAboutRef()], m.GetGapId())
		}
	}
	return out, true
}

// remandRulings is the position of the bench's latest remand of each gap: a docketing ruled remanded,
// its gap the docketing's (record.DocketRulingGap), and an upheld position naming the gap, which the
// engine reads as the same remand (blueanswered.go).
func remandRulings(evs []*record.Event) map[string]int {
	gapOf := record.DocketRulingGap(evs)
	out := map[string]int{}
	for i, e := range evs {
		if r, ok := recordpb.BodyAs[*recordpb.MotionRule](e); ok && r.GetDocket().GetDisposition() == recordpb.Disposition_DISPOSITION_REMANDED {
			if g := gapOf(r); g != "" {
				out[g] = i
			}
		}
		if r, ok := recordpb.BodyAs[*recordpb.MotionRule](e); ok && r.GetPosition().GetRuling() == recordpb.PositionRuling_POSITION_RULING_UPHELD {
			for _, g := range r.GetPosition().GetGapIds() {
				out[g] = i
			}
		}
	}
	return out
}

// readClosedSubjects folds into acts and remanded what the close of the gap a gap is about does there: the
// gap's first close, by its minter or by the bench's docket ruling, is its raiser's turn (the author's
// change), and so is each remand of it after that, which hands the turn to no author and is no floor
// (§III.B3, "A closed subject gap").
func readClosedSubjects(evs []*record.Event, acts gapActs, remanded map[string]int) {
	author, gapOf := record.AuthorsOn(evs), record.DocketRulingGap(evs)
	onGap, closedAt, floor := map[string][]string{}, map[string]int{}, map[string]int{}
	for i, e := range evs {
		closed := ""
		switch b, _ := recordpb.Body(e); b := b.(type) {
		case *recordpb.Mint:
			if b.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_GAP {
				onGap[b.GetAboutRef()] = append(onGap[b.GetAboutRef()], b.GetGapId())
			}
		case *recordpb.Close:
			closed = b.GetGapId()
		case *recordpb.MotionRule:
			if d := b.GetDocket(); d != nil && recordpb.Closes(d.GetDisposition()) {
				closed = gapOf(b)
			}
			named := slices.Clone(b.GetPosition().GetGapIds())
			if b.GetPosition().GetRuling() != recordpb.PositionRuling_POSITION_RULING_UPHELD {
				named = nil
			}
			if b.GetDocket().GetDisposition() == recordpb.Disposition_DISPOSITION_REMANDED {
				named = append(named, gapOf(b))
			}
			for _, g := range named {
				if _, shut := closedAt[g]; !shut {
					floor[g] = i
					continue
				}
				remanded[g] = floor[g]
				acts[g] = append(acts[g], struct {
					seat string
					at   int
				}{author(g), i})
			}
		}
		for _, g := range onGap[closed] {
			if _, shut := closedAt[g]; !shut {
				closedAt[g] = i
				acts[g] = append(acts[g], struct {
					seat string
					at   int
				}{author(g), i})
			}
		}
	}
}

// tallyLensTurns holds plan, as relayed, to the lens-turn rule on the record as the plan read it.
func (r *runner) tallyLensTurns(plan map[string]any) {
	if plan["epoch_limit_reached"] == true {
		return // the plan at the epoch limit dispatches nobody
	}
	b, ok := r.board()
	if !ok {
		r.noteActErr("lens-turn oracle: the record could not be read after the chair's dispatch")
		return
	}
	carried, ok := r.carryingOf()
	if !ok {
		r.noteActErr("lens-turn oracle: the record's carrying readings could not be read after the chair's dispatch")
		return
	}
	failed, err := record.FailedSittings(r.runHandle)
	if err != nil {
		r.noteActErr("lens-turn oracle: the record's failed sittings could not be read after the chair's dispatch")
		return
	}
	acts, changes, minted := actsOnGaps(b.Events, carried)
	for g, cs := range changes {
		acts[g] = append(acts[g], cs...)
	}
	remanded := remandRulings(b.Events)
	readClosedSubjects(b.Events, acts, remanded)
	turnActs, sittings := turnsOnGaps(b.Events, b.At, failed, acts)
	minter := map[string]string{}
	for _, e := range b.Events {
		if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok {
			if _, seen := minter[m.GetGapId()]; !seen {
				minter[m.GetGapId()] = e.GetSeatId()
			}
		}
	}
	// THE AUTHOR OF A GAP ABOUT A GAP IS THE LENS THAT MINTED THE GAP IT IS ABOUT (record.AuthorsOn), and
	// that lens's acts there are the author's, as blue's are on every other gap: its turn comes with the
	// raiser's act, so its engagement is no audit of an answer, and the raiser's turn comes with its act.
	author := record.AuthorsOn(b.Events)
	byAuthor := func(seat, gap string) bool {
		if a := author(gap); seatclass.RoleOfSeat(a) == "lens" {
			return seat == a
		}
		return seatclass.RoleOfSeat(seat) == "blue"
	}
	authorSeat := func(gap string) string {
		if a := author(gap); seatclass.RoleOfSeat(a) == "lens" {
			return a
		}
		return "blue-respond"
	}
	// turnCame is whether the gap's author moved gap after lens's latest turn there, its mint and the
	// gap's latest remand ruling.
	blueSince := func(lens, gap string) []int {
		last := max(minted[gap], remanded[gap])
		for _, a := range turnActs[gap] {
			if a.seat == lens {
				last = max(last, a.at)
			}
		}
		// AN AUTHOR LENS'S SITTING IS NO ACT OF ITS OWN THERE, as blue's sitting is none: a silent one is
		// a stalled exchange, which gives the raiser no turn.
		sat := map[int]bool{}
		for _, s := range sittings[gap] {
			sat[s.at] = true
		}
		var out []int
		for _, a := range turnActs[gap] {
			if a.at > last && byAuthor(a.seat, gap) && !sat[a.at] {
				out = append(out, a.at)
			}
		}
		return out
	}
	turnCame := func(lens, gap string) bool { return len(blueSince(lens, gap)) > 0 }
	// byFate is whether a fate blue changed is among what gave the lens its turn on a gap about a section:
	// the act the ruling of 2026-11-05 counts.
	aboutSection := map[string]bool{}
	for _, e := range b.Events {
		if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok && m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_SECTION {
			aboutSection[m.GetGapId()] = true
		}
	}
	byFate := func(lens, gap string) bool {
		return aboutSection[gap] && slices.ContainsFunc(blueSince(lens, gap), func(i int) bool {
			_, fate := recordpb.BodyAs[*recordpb.Inquiry](b.Events[i])
			return fate
		})
	}
	// reachedByRetire is whether blue's act on gap since lens's latest turn there is a REACHING retire: one
	// taking out the anchor gap is about, or whose reading it carries, naming no gap.
	reachedByRetire := func(lens, gap string) bool {
		return slices.ContainsFunc(blueSince(lens, gap), func(i int) bool {
			rt, ok := recordpb.BodyAs[*recordpb.Retire](b.Events[i])
			return ok && rt.GetAnswers() != gap
		})
	}
	// witness is what the oracle read on gap, and the plan's and the fold's readings beside it: a failure
	// here is one reading of the record against another, and the sweep's log is all a red leaves behind.
	witness := func(gap string) string {
		fold := "unread"
		if p, err := record.RunParams(r.run()); err == nil {
			if xs, err := record.Exchanges(r.run(), p); err == nil && xs[gap] != nil {
				x := xs[gap]
				fold = fmt.Sprintf("%d exchange(s), %d stalled, %d unresolved, impasse %v, remand %v", x.Exchanges, x.Stalled, x.Unresolved, x.Impasse, x.Remand)
			}
		}
		var turns, why []string
		for _, a := range turnActs[gap] {
			turn := fmt.Sprintf("%s@%d:%s", a.seat, a.at, b.Events[a.at].GetType())
			if by := b.Events[a.at].GetSeatId(); by != a.seat {
				turn += " by " + by
			}
			turns = append(turns, turn)
		}
		whys, _ := plan["why"].([]any)
		for _, w := range whys {
			if text := fmt.Sprint(w); strings.Contains(text, gap) {
				why = append(why, text)
			}
		}
		return fmt.Sprintf("minted %d, remanded %d, of %d events; turns %v; sittings %v; the fold: %s; the plan: %v", minted[gap], remanded[gap], len(b.Events), turns, sittings[gap], fold, why)
	}
	engaged := map[string]map[string]bool{} // gap → seats the plan engages on it
	parties, _ := plan["parties"].([]any)
	for _, p := range parties {
		m, _ := p.(map[string]any)
		gs, _ := m["gap_ids"].([]any)
		for _, g := range gs {
			id := fmt.Sprint(g)
			if engaged[id] == nil {
				engaged[id] = map[string]bool{}
			}
			engaged[id][fmt.Sprint(m["seat_id"])] = true
		}
	}
	turns, waits, alone, reaching, fates := 0, 0, 0, 0, 0
	for gap, seats := range engaged {
		lens := minter[gap]
		if lens != "" && seats[lens] && !seats[authorSeat(gap)] {
			alone++
		}
		// A REACHING RETIRE GIVES THE LENS ITS TURN: blue is never engaged on a gap whose demand the
		// retire met, so the plan engages the lens alone, and the oracle below holds that its turn came.
		if lens != "" && seats[lens] && reachedByRetire(lens, gap) {
			reaching++
		}
		for seat := range seats {
			if seatclass.RoleOfSeat(seat) == "lens" && seat != authorSeat(gap) && !turnCame(seat, gap) {
				r.noteActErr(fmt.Sprintf("lens-turn oracle: the plan engages %s on %s, and its author %s has recorded no act on it since %s's last act there — the lens would audit an answer that does not exist yet: %s", seat, gap, authorSeat(gap), seat, witness(gap)))
				return
			}
		}
		if lens == "" {
			continue
		}
		// A LENS ALONE ON A GAP whose turn a fate blue changed brought is the same rule measured: the
		// epoch blue is held out of (#1744) re-audits blue's fate with the lens alone, and a tally read
		// only where blue is engaged too never sees it. Its turn has come, or the loop above failed the run.
		if !seats[authorSeat(gap)] {
			if seats[lens] && byFate(lens, gap) {
				fates++
			}
			continue
		}
		switch came := turnCame(lens, gap); {
		case came && !seats[lens]:
			r.noteActErr(fmt.Sprintf("lens-turn oracle: the plan engages %s on %s and not its minter %s, whose turn has come — its author acted on %s since the lens's last act there: %s", authorSeat(gap), gap, lens, gap, witness(gap)))
			return
		case came:
			turns++
			if byFate(lens, gap) {
				fates++
			}
		default:
			waits++
		}
	}
	// A LENS WHOSE TURN HAS COME ON A MATERIAL GAP NOTHING HOLDS IS ENGAGED ON IT, with its author or alone:
	// no docketing or proposal stands on the gap and no docketed gap about it locks it. The terminal-fate
	// oracle excuses a gap the record held open when red last sat to close it (heldOpen), and a plan that
	// then readied nobody on it would leave it open behind that excuse. The final sitting takes closings
	// alone (plan's final_sitting).
	if plan["final_sitting"] != true {
		for _, g := range b.Gaps {
			if g == nil || g.Mint == nil || !g.Open || !g.Material || seatclass.RoleOfSeat(minter[g.ID]) != "lens" || !turnCame(minter[g.ID], g.ID) ||
				engaged[g.ID][minter[g.ID]] || r.beforeTheBench(g.ID) || r.lockedByGapOnGap(g.ID) {
				continue
			}
			r.noteActErr(fmt.Sprintf("lens-turn oracle: the plan engages nobody to re-audit %s, material and open with nothing standing on it, and its raiser %s's turn has come: %s", g.ID, minter[g.ID], witness(g.ID)))
			return
		}
	}
	// A DOCKET COMES AFTER THE LENS'S SITTING, read off the record's sittings and not through the fold
	// that holds it back. Only what this dispatch wrote: the dispatch's docketings — the tool's rows, no
	// seat's motion — are the tail of the record, written since the chair last opened a sitting. Only at
	// IMPASSE: a proposal's docketing ends its minter's window, and one at grade movement reads grades
	// already on the record, so neither waits on the lens reading blue's answer.
	after := 0
	for i := len(b.Events) - 1; i >= 0; i-- {
		e := b.Events[i]
		if _, opens := b.At.Opens(e); opens || e.GetSeatId() != "red-chair" {
			break
		}
		m, ok := recordpb.BodyAs[*recordpb.Docketing](e)
		if !ok || m.GetGapId() == "" || m.GetCause() != recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE {
			continue
		}
		gap := m.GetGapId()
		lens := minter[gap]
		if seatclass.RoleOfSeat(lens) != "lens" {
			continue
		}
		floor, sat := max(minted[gap], remanded[gap]), false
		for _, s := range sittings[gap] {
			sat = sat || (s.seat == lens && s.at > floor)
		}
		switch {
		case sat:
			after++
		case turnCame(lens, gap):
			r.noteActErr(fmt.Sprintf("docket-order oracle: the dispatch wrote docketing %s on %s, blue has moved it since %s's last turn there, and the lens has not sat on it since its floor — the bench is asked before the lens has read the answer: %s", m.GetDocketingId(), gap, lens, witness(gap)))
			return
		}
	}
	r.mu.Lock()
	r.lensTurns += turns
	r.fateTurns += fates
	r.lensWaits += waits
	r.lensAlone += alone
	r.docketsAfterAudit += after
	r.lifecycle.reachingRetireTurns += reaching
	r.mu.Unlock()
}
