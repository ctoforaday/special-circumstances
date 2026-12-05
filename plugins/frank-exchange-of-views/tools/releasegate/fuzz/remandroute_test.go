package fuzz

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync/atomic"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE BENCH'S REMAND, ON A GAP THAT IS NOT MATERIAL (gblock, 2026-10-24).
//
// A remand of an open gap routes its raiser and its author to one more exchange whatever its
// materiality, and holds the PASS until that exchange has begun. On universe-m33 a remand was stored
// and never acted on, and the run passed against the bench's holding.
//
// The drive reaches it: blue escalates a gap that is not material to the bench, which the dispatch
// never dockets on its own. The sweep gates it at zero.

// escalateTrifle files blue's proposed close of an open gap that is not material, so the bench's
// remand of such a gap is a path the drive takes. One with a remand already on it, a docket motion
// standing on it, a closing of blue's this sitting, no counted exchange yet, a ruling's tombstone
// standing on it (which refuses every proposal on the gap), or a dispute scenario (whose proposed
// regrade the gap's one proposal is kept for) is skipped.
func (r *runner) escalateTrifle(seatID string) {
	if !r.coin(25) {
		return
	}
	w, err := record.WorkOfSeat(r.run(), "blue", seatID)
	if err != nil {
		r.noteActErr("blue's work list could not be read to escalate a gap that is not material: " + err.Error())
		return
	}
	var trifles []string
	for _, g := range w.Open {
		if g.Material || g.Remanded || g.RemandStage != "" || r.closedThisSitting(seatID, g.ID) || r.beforeTheBench(g.ID) || !r.exchanged(g.ID) || g.RulingTombstone != nil || r.scenarioOf(g.ID) == dirDisputeWon || r.scenarioOf(g.ID) == dirDisputeLost {
			continue
		}
		trifles = append(trifles, g.ID)
	}
	if len(trifles) == 0 {
		return
	}
	id := trifles[r.rng.Intn(len(trifles))]
	r.admitFresh(id, proposeCloseArgs(seatID, id, "not_a_defect",
		"fuzz: "+id+" is not material, and blue escalates it to the bench all the same")...)
}

// closeDocketed is a lens reaching for the close of a gap of its own while a docketing or the author's
// proposal stands on it (closeBeforeTheBench).
func (r *runner) closeDocketed(seatID string) {
	if !r.coin(30) {
		return
	}
	for _, id := range r.openGaps() {
		if r.minterOf(id) == seatID && r.beforeTheBench(id) {
			r.closeBeforeTheBench(seatID, id)
			return
		}
	}
}

// closeBeforeTheBench drives the raiser's close of gapID while something holds it for the bench.
//
//   - Under a standing docketing the close is the raiser's concession, admitted under every cause and
//     ending the docketing with no ruling: on the concession rotation (concedes) it lands, counted
//     concession:raiser:close; otherwise the gap is left to the bench.
//   - While the author's proposal stands undocketed the raiser answers it by taking it, and its own
//     close is refused as a conflict naming the proposal and that nothing was recorded.
//
// A gap whose live-answer demand nothing meets, or on which a failed check stands, refuses the close
// first whatever the docket says: the verb's guard runs before the write. A gap that moved under the
// seat's reading refuses first; the same close then lands on the refusal this drive drives.
func (r *runner) closeBeforeTheBench(seatID, gapID string) {
	// A GAP A DOCKETED GAP ABOUT IT LOCKS is refused naming that docketing first (record/gaplock.go).
	if r.lockedByGapOnGap(gapID) {
		return
	}
	if d, ok := r.demandOf(gapID); !ok || d.Unmet() {
		return
	}
	if _, standing := r.standingFailedCheckOf(gapID); standing {
		return
	}
	args := []string{"close", "--seat-id", seatID, "--id", gapID, "--as", "repaired", "--reason", "fuzz: a close of a gap before the bench",
		"--verified-by", seatID, "--verified-with", "fuzz", "--verified-against", "rec"}
	if ds := r.standingDocketings(gapID); len(ds) > 0 {
		if !r.concedes(gapID, &concessionTurn) {
			return
		}
		if _, ok := r.admitFresh(gapID, args...); !ok {
			return
		}
		r.countGate("concession:raiser:close")
		r.endedUnruled(ds, seatID+"'s close of "+gapID)
		return
	}
	motions := r.standingProposals(gapID)
	args = withJSON(args)
	for {
		before := r.readPointOf(seatID, gapID)
		out, err := r.exec(args...)
		if err == nil {
			r.noteActErr(fmt.Sprintf("the close of %s, with the author's proposal %v standing on it undocketed, was admitted: %s", gapID, motions, firstLine(out)))
			return
		}
		env, ok := refusalEnvelopeIn(out)
		if !ok || env.Code != string(feov.Conflict) {
			r.noteActErr(fmt.Sprintf("the close of %s under the author's proposal was refused, and not as a conflict: %s", gapID, firstLine(out)))
			return
		}
		if r.staleMoved(seatID, gapID, before) {
			continue
		}
		named := false
		for _, m := range motions {
			named = named || strings.Contains(env.Error, m)
		}
		if !named || !strings.Contains(env.Error, "Nothing was recorded") {
			r.noteActErr(fmt.Sprintf("the close of %s under the author's proposal was refused without naming it (%v) and that nothing was recorded: %s", gapID, motions, firstLine(env.Error)))
			return
		}
		r.mu.Lock()
		r.docketedClosesRefused++
		r.mu.Unlock()
		r.countGate("raiser_act_refused_while_standing")
		return
	}
}

// docketedOffTheList holds a party's list to the docket (ruled by gblock 2026-10-31): a gap a docketing
// or a proposal stands on is on no row of `open` and in no item, apart from the closing it owes. A
// failed check's item names the gap that states its defect, and is about the citation or computation:
// the PASS gate holds it whatever the gap's state.
func (r *runner) docketedOffTheList(role, seatID string) {
	b, ok := r.board()
	if !ok {
		r.noteActErr("the record could not be read to hold " + seatID + "'s list to the docket")
		return
	}
	w, err := record.WorkOfSeat(r.run(), role, seatID)
	if err != nil {
		r.noteActErr(seatID + "'s work list could not be read to hold it to the docket: " + err.Error())
		return
	}
	type holder struct{ gapID, id string }
	var held []holder
	for _, d := range r.standingDocketings("") {
		held = append(held, holder{d.GapID, d.ID})
	}
	for _, m := range record.MotionsOf(b.Events, b.At) {
		if m.Subject == "docket" && m.Standing() && m.GapID != "" {
			held = append(held, holder{m.GapID, m.ID})
		}
	}
	for _, h := range held {
		for _, g := range w.Open {
			if g.ID == h.gapID {
				r.noteActErr(fmt.Sprintf("%s's list holds gap %s in `open`, with %s standing on it", seatID, h.gapID, h.id))
			}
		}
		for _, it := range w.Sitting.Open {
			if itemAbout(it, h.gapID, "") && it.Kind != record.ItemKind(record.BlockerClosingOwed) {
				r.noteActErr(fmt.Sprintf("%s's list names gap %s, with %s standing on it, in an item that is no closing: %s", seatID, h.gapID, h.id, firstLine(it.What)))
			}
		}
	}
	r.mu.Lock()
	r.docketedOffList += len(held)
	r.mu.Unlock()
}

// closableNow is the lens arm's close condition on gap id, by its scenario: satisfied once blue has
// sat on it, a computation once it has reproduced, a dispute red loses once blue has argued it.
func (r *runner) closableNow(id string) bool {
	switch d := r.scenarioOf(id); {
	case satisfied(d):
		return r.presented.has(id)
	case d == dirCompute:
		return r.reproduced.has(id)
	case d == dirDisputeWon:
		return r.presented.has(id)
	}
	return false
}

// remandableDocketings is each docketing standing on gapID whose question a remand may answer: every
// cause but grade movement, whose question is grades already on the record.
func (r *runner) remandableDocketings(gapID string) []*record.Docketing {
	var out []*record.Docketing
	for _, d := range r.standingDocketings(gapID) {
		if d.Cause != recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
			out = append(out, d)
		}
	}
	return out
}

// remandRouted holds the gate's list to a remand the bench just ruled on open gap gapID: a gap that
// is not material — no material_gap holds it — holds a remand_owed blocker until its
// exchange has begun, and the drive remembers it, so the chair's next plan is held to readying it.
func (r *runner) remandRouted(gapID string) {
	bs, err := record.PassBlockers(r.run())
	if err != nil {
		r.noteActErr("the PASS gate's list could not be read after a remand: " + err.Error())
		return
	}
	material, owed := false, false
	for _, b := range bs {
		if b.Subject != gapID {
			continue
		}
		switch b.Kind {
		case record.BlockerMaterialGap:
			material = true
		case record.BlockerRemandOwed:
			owed = true
		}
	}
	switch {
	case material && owed:
		r.noteActErr(fmt.Sprintf("gap %s holds the PASS both as material and as a remand owed — the remand_owed blocker is a gap's that is not material", gapID))
	case !material && !owed && r.remandStands(gapID):
		r.noteActErr(fmt.Sprintf("the bench remanded gap %s, which is not material, and the PASS gate's list holds no remand_owed for it — the remand would be stored and never acted on", gapID))
	case owed:
		r.mu.Lock()
		if r.trifleRemanded == nil {
			r.trifleRemanded = map[string]bool{}
		}
		r.trifleRemanded[gapID] = true
		r.mu.Unlock()
	}
}

// remandStands reports whether the record holds gapID open and remanded with nothing pending — the
// state a remand the bench just ruled leaves; a ruling the drive never landed is the act's own
// failure, reported where it was refused.
func (r *runner) remandStands(gapID string) bool {
	w, err := record.WorkOfSeat(r.run(), "blue", "blue-respond")
	if err != nil {
		return false
	}
	for _, g := range w.Open {
		if g.ID == gapID {
			return g.Remanded
		}
	}
	return false
}

// tallyTrifleRoutes counts each remanded gap that is not material whose one more exchange the plan
// readies: named in remand_owed, with blue among the parties for it — the exchange begins with
// blue's act, and the lens-turn oracle (tallyLensTurns) holds the minter to waiting for it. Once
// blue has answered, the plan readies the lens alone to audit the answer, and blue owes nothing more.
func (r *runner) tallyTrifleRoutes(plan map[string]any) {
	r.mu.Lock()
	pending := map[string]bool{}
	for g := range r.trifleRemanded {
		pending[g] = true
	}
	r.mu.Unlock()
	// A plan at the epoch limit dispatches nobody, whatever it names as owed.
	if len(pending) == 0 || plan["epoch_limit_reached"] == true {
		return
	}
	raw, _ := json.Marshal(plan["remand_owed"])
	var owed []struct {
		GapID string `json:"gap_id"`
	}
	_ = json.Unmarshal(raw, &owed)
	engagedOn := map[string]map[string]bool{} // gap -> seats the plan engages on it
	parties, _ := plan["parties"].([]any)
	for _, p := range parties {
		m, _ := p.(map[string]any)
		gs, _ := m["gap_ids"].([]any)
		for _, g := range gs {
			id := fmt.Sprint(g)
			if engagedOn[id] == nil {
				engagedOn[id] = map[string]bool{}
			}
			engagedOn[id][fmt.Sprint(m["seat_id"])] = true
		}
	}
	// A PLAN THAT HOLDS BLUE OUT (holdsBlueOut) lists no remand whose exchange waits on blue: blue sits
	// neither there nor at the final sitting, so that exchange cannot be had, and an entry is a remand a
	// party of this plan is engaged on — its lens, once blue has acted. The check below holds it to
	// that: an entry engaging nobody fails, and so does blue engaged where the plan holds it out.
	blueOut := holdsBlueOut(plan)
	for _, o := range owed {
		if !pending[o.GapID] {
			continue
		}
		if blueOut && engagedOn[o.GapID]["blue-respond"] {
			r.noteActErr(fmt.Sprintf("the plan holds blue out of epoch %v and engages it on gap %s's remand: parties %v", plan["epoch"], o.GapID, parties))
			continue
		}
		if !engagedOn[o.GapID]["blue-respond"] {
			if len(engagedOn[o.GapID]) == 0 {
				r.noteActErr(fmt.Sprintf("the plan names gap %s's remand as owed and engages nobody on it: parties %v", o.GapID, parties))
			}
			continue
		}
		r.mu.Lock()
		delete(r.trifleRemanded, o.GapID)
		r.trifleRemandsRouted++
		r.mu.Unlock()
	}
}

// A REMAND'S ITEM HOLDS BLUE UNTIL BLUE ACTS ON THE GAP (gblock, 2026-10-25), AND NEVER HOLDS THE
// MINTER (ruled by gblock 2026-10-30): the exchange begins with blue's act, and the lens's turn
// on the gap comes with it.
//
// answerRemands is the act blue owes before its envelope (record.EnvelopeRefusal refuses it while
// the item blocks): a computation answering the gap, or where no evidence answers it the subject's own
// act, recorded again with nothing changed where the subject takes that. It acts on a gap only
// where the item blocks blue's list, so a sitting that already acted, or whose dispatch was made
// before the ruling, is held to nothing here. On the minter's list the item must not block.
func (r *runner) answerRemands(seatID string) {
	role := "lens"
	if seatID == "blue-respond" {
		role = "blue"
	}
	w, err := record.WorkOfSeat(r.run(), role, seatID)
	if err != nil {
		r.noteActErr(seatID + "'s work list could not be read for the remands it owes: " + err.Error())
		return
	}
	for _, g := range w.Open {
		if role == "lens" && g.RemandStage == "owed" && r.remandOnClosedSubject(seatID, w, g) {
			continue
		}
		if g.RemandStage != "owed" || g.DocketDirection == "" || !blocksOn(w.Sitting, g.ID, g.DocketDirection) {
			continue
		}
		if role == "lens" {
			// THE AUTHOR OF A GAP ABOUT ITS GAP OWES THE REMAND'S ACT, as blue owes it on a gap about the
			// report: its amend of its own gap naming the remanded one.
			if subject, author := r.subjectOfGapOnGap(g.ID); author == seatID {
				args := []string{"amend", "--seat-id", seatID, "--id", subject, "--answers", g.ID,
					"--acceptance-check", "fuzz: the check for " + subject + ", restated on the remand of " + g.ID,
					"--reason", "fuzz: the remand's direction on " + g.ID}
				r.admitFresh(subject, args...)
				continue
			}
			r.noteActErr(fmt.Sprintf("%s's remand item on gap %s blocks its list — the exchange begins with its author's act, so the minter owes the gap nothing before it", seatID, g.ID))
			continue
		}
		// A GAP NO EVIDENCE ANSWERS IS ACTED ON BY ITS SUBJECT'S OWN ACT. OWEDCOMPUTATIONSEED'S RUN RECORDS
		// NO COMPUTATION BUT computeOwed's: its blue answers the remand with a citation, an act on the gap
		// all the same.
		if !r.takesEvidence(g.ID) {
			if !r.answerByItsAct(seatID, g.ID, "") {
				continue
			}
		} else if r.forceOwedComputation {
			if !r.placeAnswer(seatID, g.ID, "citation", "", "fuzz: what the remand's direction found for "+g.ID) {
				continue
			}
		} else {
			dir, argv, err := r.writeBundle("fuzz-remand-"+g.ID+".js", "console.log('the remand direction for "+g.ID+"');")
			if err != nil {
				continue
			}
			if _, ok := r.admit(append([]string{"compute", "--seat-id", seatID, "--quote", "§ fuzz sentence", "--dir", dir, "--answers", g.ID,
				"--reason", "fuzz: what the remand's direction found for " + g.ID, "--"}, argv...)...); !ok {
				continue
			}
		}
		if w2, err := record.WorkOfSeat(r.run(), role, seatID); err == nil && blocksOn(w2.Sitting, g.ID, g.DocketDirection) {
			r.noteActErr(fmt.Sprintf("%s recorded an act on remanded gap %s and the remand's item still blocks its list", seatID, g.ID))
			continue
		}
		r.mu.Lock()
		r.blueRemandActs++
		r.mu.Unlock()
	}
}

// stageOf is the remand_stage w states for gapID, "" where it states none or the gap is closed.
func stageOf(w record.WorkJSON, gapID string) string {
	for _, g := range w.Open {
		if g.ID == gapID {
			return g.RemandStage
		}
	}
	return ""
}

// itemsOn is the text of every item on s's open list about gapID, for a failure to quote.
func itemsOn(s record.SittingJSON, gapID string) []string {
	var out []string
	for _, it := range s.Open {
		if itemAbout(it, gapID, "") {
			out = append(out, it.What)
		}
	}
	return out
}

// closedSubjectTurn alternates the raiser's close and its keep of a remanded gap whose subject is closed.
var closedSubjectTurn atomic.Int64

// remandOnClosedSubject is seatID's part in gap g, remanded and about a gap that is closed; false where g is
// about none, or its subject stands open. No amend or regrade of a closed gap lands, so the remand holds
// neither party: an item of it that blocks, or that names the author's answer as owed, fails the run. The
// turn is the raiser's: on alternate turns it closes the gap, and otherwise leaves it as it stands; the
// author proposes its close, whose closing it then owes. The other party sits alongside, so either act is
// the draw's.
func (r *runner) remandOnClosedSubject(seatID string, w record.WorkJSON, g record.WorkGapJSON) bool {
	subject, author := r.subjectOfGapOnGap(g.ID)
	if subject == "" || r.openOnRecord(subject) {
		return false
	}
	for _, it := range w.Sitting.Open {
		if it.Kind == record.ItemKind(record.BlockerRemandOwed) && itemAbout(it, g.ID, "") && (it.Blocks || strings.Contains(it.What, "until you record")) {
			r.noteActErr(fmt.Sprintf("%s's remand item on gap %s asks an act of it, and %s, which the gap is about, is closed: %q (blocking %t)", seatID, g.ID, subject, it.What, it.Blocks))
		}
	}
	switch {
	case !r.openOnRecord(g.ID) || r.beforeTheBench(g.ID):
	case seatID == r.minterOf(g.ID):
		if closedSubjectTurn.Add(1)%2 == 0 {
			break
		}
		r.closeMoot(seatID, g.ID, subject)
	case seatID == author && slices.ContainsFunc(itemsOn(w.Sitting, g.ID), func(it string) bool { return strings.Contains(it, "a proposal to close it or regrade it") }):
		// WHERE ITS ITEM NAMES IT: a gap with no counted exchange takes no proposal, and the item names none.
		args := proposeCloseArgs(seatID, g.ID, "moot", "fuzz: "+subject+" is closed")
		landed := r.drawnFresh(g.ID, args...)
		noteEither(args, "the author's proposal on a remanded gap whose subject is closed", landed)
		if landed && r.fileClosing(seatID, g.ID) {
			r.noteClosed(seatID, g.ID)
			r.countGate("closed_subject:author")
		}
	}
	return true
}

// closeMoot is seatID's close of its gap gapID, whose subject is closed; it reports whether the close landed.
func (r *runner) closeMoot(seatID, gapID, subject string) bool {
	args := []string{"close", "--seat-id", seatID, "--id", gapID, "--as", "moot", "--reason", "fuzz: " + subject + ", which it is about, is closed",
		"--verified-by", seatID, "--verified-with", "fuzz", "--verified-against", "rec"}
	landed := r.drawnFresh(gapID, args...)
	noteEither(args, "the raiser's close of a remanded gap whose subject is closed", landed)
	if landed {
		r.countGate("closed_subject:raiser")
	}
	return landed
}

// closesOverClosedSubject is the raiser of a run forced to a verdict or a position ruling closing gapID, a gap
// the plan engages it on whose subject is closed, before any other act of its sitting on it. Such a run ends
// with the gap closed, and a raiser that keeps one leaves it open to the epoch limit: its author has no
// answer to give, and the remand stays owed (reported on #1695, R4h).
func (r *runner) closesOverClosedSubject(seatID, gapID string) bool {
	if r.forcePosition == "" && !r.forcedVerdict() {
		return false
	}
	subject, author := r.subjectOfGapOnGap(gapID)
	return subject != "" && author != seatID && !r.openOnRecord(subject) && !r.beforeTheBench(gapID) && r.closeMoot(seatID, gapID, subject)
}

// blocksOn reports whether a blocking item on the list is the remand's on gapID: a remand item about
// the gap, carrying the ruling's direction.
func blocksOn(s record.SittingJSON, gapID, direction string) bool {
	for _, it := range s.Open {
		if it.Blocks && it.Kind == record.ItemKind(record.BlockerRemandOwed) && itemAbout(it, gapID, "") && strings.Contains(it.What, direction) {
			return true
		}
	}
	return false
}

// remandPastLimit reports whether the bench's work list says a remand of gapID is refused — the
// gap's one remand at impasse is had — so the drive's bench reaches for the remand and is held to
// the refusal, and rules a disposition that closes instead.
func (r *runner) remandPastLimit(seatID, gapID string) bool {
	w, err := record.WorkOfSeat(r.run(), "bench", seatID)
	if err != nil {
		r.noteActErr("the bench's work list could not be read before it ruled: " + err.Error())
		return false
	}
	for _, it := range w.Sitting.Open {
		if strings.Contains(it.What, "a remand of "+gapID+" is refused") {
			return true
		}
	}
	return false
}

// remandPastLimitRefused drives the bench's remand of every docketing standing on gapID, a gap its work
// list says is at its remand limit, and holds the tool to refusing each as a conflict that names the
// docketing, the gap, the limit and the answer it takes instead: a side of the docketing's pair.
func (r *runner) remandPastLimitRefused(seatID, gapID string) {
	for _, d := range r.remandableDocketings(gapID) {
		out, err := r.exec("motion", "docket", "rule", "--seat-id", seatID, "--id", d.ID,
			"--remand", "--direction", "fuzz: a second remand at impasse",
			"--principle", "correctness", "--tension", "cost", "--review-flag", "none: driven to be refused",
			"--settled", settledByFuzzBench, "--reason", "fuzz: a remand past the limit", "--json")
		env, ok := refusalEnvelopeIn(out)
		named := ok && strings.Contains(env.Error, d.ID) && strings.Contains(env.Error, gapID) && strings.Contains(env.Error, record.RemandLimitRule) &&
			strings.Contains(env.Error, "a side of the docketing's pair")
		switch {
		case err == nil:
			r.noteActErr(fmt.Sprintf("the bench's remand of docketing %s on gap %s, past its remand limit, was admitted: %s", d.ID, gapID, firstLine(out)))
		case !ok || env.Code != string(feov.Conflict):
			r.noteActErr(fmt.Sprintf("the bench's remand of docketing %s on gap %s, past its remand limit, was refused, and not as a conflict: %s", d.ID, gapID, firstLine(out)))
		case !named:
			r.noteActErr(fmt.Sprintf("the bench's remand of docketing %s on gap %s was refused without naming the limit and the answer it takes instead: %s", d.ID, gapID, firstLine(env.Error)))
		default:
			r.mu.Lock()
			r.pastLimitRemandsRefused++
			r.mu.Unlock()
		}
	}
}

// A REMAND'S EXCHANGE BEGINS WITH BLUE (ruled by gblock 2026-10-27), and blue's item holds the sitting
// its dispatch owes until blue acts.
//
// remandHeldBeforeRegister reads blue's list BEFORE blue registers, when blue's sitting is not yet
// blue-respond's on the record, at the first blue sitting after each chair plan, for each gap that
// plan owes a remand's exchange and that is still owed with no docket motion standing on it. Whether
// the item must block is read off the record here, not off the plan: it blocks exactly while blue has
// recorded no act on the gap since the bench's latest remand of it, that ruling precedes blue's
// latest dispatch, AND the gap's grade movement has not routed it to the bench. A plan can owe a
// remand blue has already acted on — the round holding blue's act is not yet counted — and the record
// then rightly says the item no longer holds blue. The lenses sit between the plan and blue, and a
// regrade there can put the open gaps' movement past the threshold with this gap's own movement in
// it: the dispatch then dockets the gap for the bench (routeOf ranks movement above the remand), and
// the item goes with the stage, both read off the route. The movement is read here off the gate's
// list, apart from the stage, so a stage that kept saying "owed" for such a gap fails as well as an
// item that stayed; and a gap the plan owed whose stage no longer says so must hold no blocking item.
// On universe-m35 the item read
// "the ruling landed after this sitting opened" and did not block while all of it held, and after
// blue's sitting closed it was gone; either direction fails here.
func (r *runner) remandHeldBeforeRegister() {
	r.mu.Lock()
	first := !r.blueSatSincePlan
	r.blueSatSincePlan = true
	plan := r.planThisSitting
	r.mu.Unlock()
	if !first || plan == nil {
		return
	}
	raw, _ := json.Marshal(plan["remand_owed"])
	var owedByPlan []struct {
		GapID     string `json:"gap_id"`
		Direction string `json:"direction"`
	}
	_ = json.Unmarshal(raw, &owedByPlan)
	if len(owedByPlan) == 0 {
		return
	}
	w, err := record.WorkOfSeat(r.run(), "blue", "blue-respond")
	if err != nil {
		r.noteActErr("blue's work list could not be read before it registered: " + err.Error())
		return
	}
	b, ok := r.board()
	if !ok {
		r.noteActErr("the record could not be read before blue registered")
		return
	}
	carried, ok := r.carryingOf()
	if !ok {
		r.noteActErr("the record's carrying readings could not be read before blue registered")
		return
	}
	acts, _, _ := actsOnGaps(b.Events, carried)
	ruled := remandRulings(b.Events)
	dispatched := -1 // blue's latest dispatch row, a stream position
	for i, e := range b.Events {
		if d, ok := recordpb.BodyAs[*recordpb.Dispatch](e); ok && d.GetSeatId() == "blue-respond" {
			dispatched = i
		}
	}
	owed := map[string]bool{}
	for _, g := range w.Open {
		owed[g.ID] = g.RemandStage == "owed"
	}
	blockers, err := record.PassBlockers(r.run())
	if err != nil {
		r.noteActErr("the gate's list could not be read before blue registered: " + err.Error())
		return
	}
	moved := map[string]bool{} // the gaps the dispatch dockets for their grade movement
	for _, bl := range blockers {
		moved[bl.Subject] = moved[bl.Subject] || bl.Kind == record.BlockerGradeMovement
	}
	author := record.AuthorsOn(b.Events)
	for _, o := range owedByPlan {
		// A LENS'S GAP ABOUT ITS SUBJECT IS ITS AUTHOR LENS'S EXCHANGE: no item of it is blue's.
		if a := author(o.GapID); a != "blue-respond" {
			if blocksOn(w.Sitting, o.GapID, o.Direction) {
				r.noteActErr(fmt.Sprintf("blue's remand item on gap %s blocks its list, and %s is its author", o.GapID, a))
			}
			continue
		}
		if !owed[o.GapID] || r.beforeTheBench(o.GapID) {
			// closed, put before the bench again, or sent there for its grade movement since: no
			// exchange is owed, and no item holds blue
			if blocksOn(w.Sitting, o.GapID, o.Direction) {
				r.noteActErr(fmt.Sprintf("blue's remand item on gap %s blocks its list before blue registered, though its remand_stage no longer says the exchange is owed (%q)", o.GapID, stageOf(w, o.GapID)))
			}
			continue
		}
		if moved[o.GapID] {
			r.noteActErr(fmt.Sprintf("blue's work list states remand_stage owed on gap %s, which the dispatch sends to the bench for its grade movement", o.GapID))
			continue
		}
		acted := false
		for _, a := range acts[o.GapID] {
			acted = acted || a.at > ruled[o.GapID] && a.seat == "blue-respond"
		}
		want := !acted && ruled[o.GapID] < dispatched
		switch got := blocksOn(w.Sitting, o.GapID, o.Direction); {
		case want && !got:
			r.noteActErr(fmt.Sprintf("the plan dispatching blue owes remanded gap %s its exchange, its remand_stage says owed, blue has recorded no act on it since the ruling, and before blue registered its remand item does not block its list — the list's items on it: %q", o.GapID, itemsOn(w.Sitting, o.GapID)))
		case !want && got:
			r.noteActErr(fmt.Sprintf("blue's remand item on gap %s blocks its list before blue registered, though %s", o.GapID,
				map[bool]string{true: "blue has recorded an act on it since the ruling", false: "the ruling landed after blue's latest dispatch"}[acted]))
		case got:
			r.mu.Lock()
			r.remandHolds++
			r.mu.Unlock()
		default:
			r.mu.Lock()
			r.remandReleases++
			r.mu.Unlock()
		}
	}
}
