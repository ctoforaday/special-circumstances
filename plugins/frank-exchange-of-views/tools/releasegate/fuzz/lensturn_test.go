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
// and after the bench's latest remand of it; and a gap blue is engaged on whose minting lens's turn HAS
// come must engage that lens too, so the rule never holds a lens off blue's answer. A gap a successor
// superseded closed at the successor's mint, so no plan engages anyone on it.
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

// actsOnGaps reads every act on a gap off evs, and each gap's mint position. carried is each
// citation's gaps that carry a reading of it (carryingOf): with the gap an anchor is about, what a
// retire of the anchor, or a cut that took it, reaches. A cut also reaches the gap whose own marker it
// took: the raiser's turn (F21).
//
// A SUCCESSOR CARRYING ITS ANCESTOR'S DEMAND IS REACHED THROUGH THE ANCESTOR'S ANCHORS (ruled by gblock
// 2026-11-05: a gap that awaits a live answer passes its demand to its successor). The first mint
// superseding a gap, at the gap's check kind where that is one a live answer is demanded under,
// inherits each anchor the ancestor is about, and the ancestor's inherited
// ones: a retire after that mint taking one out is an act on the successor. Without it the oracle
// failed a plan engaging the successor's lens a retire of the ancestor's source had readied.
func actsOnGaps(evs []*record.Event, carried map[string][]string) (acts gapActs, minted map[string]int) {
	acts, minted = gapActs{}, map[string]int{}
	closed := map[string]bool{}               // gap → closed by a close or a superseding mint (the bench's rulings aside)
	supersededAt := map[string]int{}          // gap → the position of the mint that closed it by superseding it
	answering := map[string]string{}          // evidence anchor → the gap it was placed as the answer to
	about := map[string][]string{}            // anchor → the gaps minted about it
	anchored := map[string][]string{}         // inquiry id → the gaps minted about it
	aboutSection := map[string][]string{}     // a section's heading key → the gaps minted about it
	last := map[string]*recordpb.Inquiry{}    // inquiry id → its previous record
	kindOf := map[string]recordpb.CheckKind{} // gap → the check kind it was minted under
	reach := map[string][]string{}            // gap → the anchors a retire reaches it through
	heirs := map[string][]string{}            // anchor → the successors that inherited it
	named := map[string]bool{}                // gap → a mint has named it in its supersedes
	for a, gs := range carried {
		for _, g := range gs {
			reach[g] = append(reach[g], a)
		}
	}
	add := func(seat string, at int, gaps ...string) {
		for _, g := range gaps {
			if g != "" {
				acts[g] = append(acts[g], struct {
					seat string
					at   int
				}{seat, at})
			}
		}
	}
	for i, e := range evs {
		seat := e.GetSeatId()
		if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok {
			if _, seen := minted[m.GetGapId()]; !seen {
				minted[m.GetGapId()] = i
				kindOf[m.GetGapId()] = m.GetCheckKind()
				if m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_ANCHOR {
					reach[m.GetGapId()] = append(reach[m.GetGapId()], m.GetAboutRef())
				}
			}
			for _, s := range m.GetSupersedes() {
				if !named[s] && kindOf[s] == m.GetCheckKind() && (kindOf[s] == recordpb.CheckKind_CHECK_KIND_SOURCE || kindOf[s] == recordpb.CheckKind_CHECK_KIND_COMPUTATION) {
					for _, a := range reach[s] {
						reach[m.GetGapId()] = append(reach[m.GetGapId()], a)
						heirs[a] = append(heirs[a], m.GetGapId())
					}
				}
				named[s] = true
				if !closed[s] {
					closed[s], supersededAt[s] = true, i
				}
			}
			switch m.GetAboutKind() {
			case recordpb.AboutKind_ABOUT_KIND_INQUIRY:
				anchored[m.GetAboutRef()] = append(anchored[m.GetAboutRef()], m.GetGapId())
			case recordpb.AboutKind_ABOUT_KIND_SECTION:
				k := reportheading.HeadingKey(m.GetAboutRef())
				aboutSection[k] = append(aboutSection[k], m.GetGapId())
			case recordpb.AboutKind_ABOUT_KIND_ANCHOR:
				about[m.GetAboutRef()] = append(about[m.GetAboutRef()], m.GetGapId())
			}
			add(seat, i, m.GetSupersedes()...)
		}
		if b, ok := recordpb.BodyAs[*recordpb.Regrade](e); ok {
			add(seat, i, b.GetGapId())
		}
		if b, ok := recordpb.BodyAs[*recordpb.Close](e); ok {
			closed[b.GetGapId()] = true
			add(seat, i, b.GetGapId())
		}
		if b, ok := recordpb.BodyAs[*recordpb.Closing](e); ok {
			add(seat, i, b.GetGapId())
		}
		if b, ok := recordpb.BodyAs[*recordpb.Finding](e); ok && b.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_GAP {
			add(seat, i, b.GetAboutRef())
		}
		// A REMOVAL REACHES THE GAP ABOUT ITS ANCHOR, AND EACH GAP CARRYING A READING OF IT, named or not;
		// a cut also reaches the gap whose own marker it took (F21, the raiser's turn).
		reaches := func(answers string, anchors []string, ownMarker bool) {
			add(seat, i, answers)
			reached := map[string]bool{answers: true}
			for _, a := range anchors {
				gs := slices.Concat(about[a], carried[a], heirs[a])
				if _, gap := minted[a]; gap && ownMarker {
					gs = append(gs, a)
				}
				for _, g := range gs {
					if !reached[g] {
						reached[g] = true
						add(seat, i, g)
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
		// A FATE BLUE CHANGED — status, reason or method against the inquiry's previous record — is an
		// act on the gaps about what it changed (ruled by gblock 2026-11-05): those minted about the
		// inquiry, and those minted about a section that prints it, before the change or after — less
		// those a superseding mint closed before it (ruled by gblock 2026-11-04), whose successor it
		// reaches only by the successor's own anchor.
		if b, ok := recordpb.BodyAs[*recordpb.Inquiry](e); ok {
			was := last[b.GetInquiryId()]
			last[b.GetInquiryId()] = b
			if was != nil && seatclass.RoleOfSeat(seat) == "blue" &&
				(was.GetStatus() != b.GetStatus() || was.GetReason() != b.GetReason() || was.GetMethod() != b.GetMethod()) {
				on := slices.Clone(anchored[b.GetInquiryId()])
				for _, st := range []recordpb.InquiryStatus{was.GetStatus(), b.GetStatus()} {
					on = append(on, aboutSection[reportheading.HeadingKey(reportheading.InquirySectionOf(recordpb.Word(st)))]...)
				}
				for _, g := range on {
					if at, ok := supersededAt[g]; !ok || at > i {
						add(seat, i, g)
					}
				}
			}
		}
		if b, ok := recordpb.BodyAs[*recordpb.Motion](e); ok {
			add(seat, i, b.GetDocket().GetGapId(), b.GetGrade().GetGapId())
		}
	}
	return acts, minted
}

// turnsOnGaps is acts with what else ends or begins a lens's turn: blue's edit of a sentence a gap is
// anchored on, under whatever name it answers (the record's `reopened`), and the opening of each closed
// sitting a lens was dispatched onto the gap for. A sitting nothing has closed yet is no turn taken, and
// nor is one that did not finish (ruled by gblock 2026-11-11): a failed sitting (failed: record.FailedSittings,
// the record's one answer to whether a sitting failed, which runOne holds to the drive's own count). Its
// silence on the gap audited nothing, and the lens's turn stands.
func turnsOnGaps(evs []*record.Event, at record.WindowIndex, failed []record.FailedSitting, acts gapActs) (turns, sittings gapActs) {
	turns, sittings = gapActs{}, gapActs{}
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
		if b, ok := recordpb.BodyAs[*recordpb.BlueEdit](e); ok && b.GetOld() != b.GetNew() {
			add(turns, e.GetSeatId(), i, b.GetReopened()...)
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

// remandRulings is the position of the bench's latest remand of each gap: a docket ruled remanded,
// and an upheld position naming the gap, which the engine reads as the same remand (blueanswered.go).
func remandRulings(evs []*record.Event) map[string]int {
	docketGap := map[string]string{} // docket motion id → its gap
	out := map[string]int{}
	for i, e := range evs {
		if m, ok := recordpb.BodyAs[*recordpb.Motion](e); ok && m.GetDocket().GetGapId() != "" {
			docketGap[m.GetMotionId()] = m.GetDocket().GetGapId()
		}
		if r, ok := recordpb.BodyAs[*recordpb.MotionRule](e); ok && r.GetDocket().GetDisposition() == recordpb.Disposition_DISPOSITION_REMANDED {
			if g := docketGap[r.GetMotionId()]; g != "" {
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
	acts, minted := actsOnGaps(b.Events, carried)
	turnActs, sittings := turnsOnGaps(b.Events, b.At, failed, acts)
	remanded := remandRulings(b.Events)
	minter := map[string]string{}
	for _, e := range b.Events {
		if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok {
			if _, seen := minter[m.GetGapId()]; !seen {
				minter[m.GetGapId()] = e.GetSeatId()
			}
		}
	}
	// turnCame is whether blue moved gap after lens's latest turn there, its mint and the gap's latest
	// remand ruling.
	blueSince := func(lens, gap string) []int {
		last := max(minted[gap], remanded[gap])
		for _, a := range turnActs[gap] {
			if a.seat == lens {
				last = max(last, a.at)
			}
		}
		var out []int
		for _, a := range turnActs[gap] {
			if a.at > last && seatclass.RoleOfSeat(a.seat) == "blue" {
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
			turns = append(turns, fmt.Sprintf("%s@%d:%s", a.seat, a.at, b.Events[a.at].GetType()))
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
		if lens != "" && seats[lens] && !seats["blue-respond"] {
			alone++
		}
		// A REACHING RETIRE GIVES THE LENS ITS TURN: blue is never engaged on a gap whose demand the
		// retire met, so the plan engages the lens alone, and the oracle below holds that its turn came.
		if lens != "" && seats[lens] && reachedByRetire(lens, gap) {
			reaching++
		}
		for seat := range seats {
			if seatclass.RoleOfSeat(seat) == "lens" && !turnCame(seat, gap) {
				r.noteActErr(fmt.Sprintf("lens-turn oracle: the plan engages %s on %s, and blue has recorded no act on %s since %s's last act there — the lens would audit an answer that does not exist yet", seat, gap, gap, seat))
				return
			}
		}
		if lens == "" {
			continue
		}
		// A LENS ALONE ON A GAP whose turn a fate blue changed brought is the same rule measured: the
		// epoch blue is held out of (#1744) re-audits blue's fate with the lens alone, and a tally read
		// only where blue is engaged too never sees it. Its turn has come, or the loop above failed the run.
		if !seats["blue-respond"] {
			if seats[lens] && byFate(lens, gap) {
				fates++
			}
			continue
		}
		switch came := turnCame(lens, gap); {
		case came && !seats[lens]:
			r.noteActErr(fmt.Sprintf("lens-turn oracle: the plan engages blue on %s and not its minting lens %s, whose turn has come — blue acted on %s since the lens's last act there: %s", gap, lens, gap, witness(gap)))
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
	// A DOCKET COMES AFTER THE LENS'S SITTING, read off the record's sittings and not through the fold
	// that holds it back. Only what this dispatch filed: `docket` also names every motion already standing,
	// and a party's filing is not the dispatch's order. The dispatch's motions are the tail of the record,
	// written since the chair last opened a sitting.
	after := 0
	for i := len(b.Events) - 1; i >= 0; i-- {
		e := b.Events[i]
		if _, opens := b.At.Opens(e); opens || e.GetSeatId() != "red-chair" {
			break
		}
		m, ok := recordpb.BodyAs[*recordpb.Motion](e)
		if !ok || m.GetDocket().GetGapId() == "" {
			continue
		}
		gap := m.GetDocket().GetGapId()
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
			r.noteActErr(fmt.Sprintf("docket-order oracle: the dispatch filed %s on %s, blue has moved it since %s's last turn there, and the lens has not sat on it since its floor — the bench is asked before the lens has read the answer: %s", m.GetMotionId(), gap, lens, witness(gap)))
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
