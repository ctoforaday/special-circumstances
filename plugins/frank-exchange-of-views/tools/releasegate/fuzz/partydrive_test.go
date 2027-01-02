package fuzz

import (
	"encoding/json"
	"fmt"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// THE PARTIES' RARE SHAPES, FORCED (plans/findings-fold.md §III.B10). Each party seed's run raises the gaps
// below on sentences of its own (partyLines), under the scenario dirParty that no drawn drive acts on, and
// its two parties and the bench act on them by that seed's play alone: nothing here draws, so a seed
// reaches its shapes in every process that runs it, whatever ran before it. partyMust is what each seed's
// run counts at least once, and a run short of one is red (partyForcedErr).
//
// A party's act runs in its own sitting, never from another seat's. What it does next it reads off the
// record — a docketing standing, a statement stated, a plan's engagement — so a sitting the engine skips
// or repeats moves the play only as far as the record has moved.

// partyMust is the gates each party seed's run counts.
var partyMust = map[int64][]string{
	partyTextSeed: {"author_accept:blue_edit:sentence", "author_accept:blue_edit:section", "author_accept:retire:anchor",
		"concession:author:edit", "conceded:author:impasse", "raiser_act_refused_while_standing", "estoppel_other_lens_admitted", "tombstone_ended:estoppel", "conceded:author:retire"},
	partyProposalSeed: {"conceded:raiser:accept_close", "conceded:raiser:accept_regrade", "bench:close:raiser", "one_gap_redirects_ruled",
		"accept:proposal:concession", "conceded:author:proposal", "unstated_side_refused:proposal:raiser", "conceded:raiser:proposal", "estopped_refused:close"},
	blueFailsSeed:     {"bench_sitting:assemble"},
	partyMovementSeed: {"grade_movement_ended_by_close", "unstated_side_refused:impasse:raiser"},
	gogGradesSeed:     {"author_accept:regrade:gap", "gap_on_gap_grades", "conceded:author:impasse", "conceded:author:regrade"},
	gogBenchSeed:      {"gap_lock_refused", "amend:bench", "bench_gog:raiser", "docketings_ended_by_amend:bench"},
	gogProposalSeed:   {"motion:lens:regrade", "motion:lens:close", "raiser_accept:gog:regrade", "raiser_accept:gog:close", "amend:answer"},
	gogRemandSeed:     {"bench_gog:remand", "answers:regrade", "bench_gog:author"},
	gogTwiceSeed:      {"overturn_refused:grades", "overturn_refused:wording", "bench_gog:raiser", "bench_gog:author"},
	gogAmendEndSeed:   {"docketings_ended_by_amend:accept", "author_accept:amend:gap", "amend:accept", "conceded:author:amend"},
	partyBrokenSeed:   {"ruling_refused_off_first", "bench_ruling_broke_refused"},
	partyAnswersSeed: {"turn:cut", "turn:question_part", "answers:question_part:cover", "answers:question_part:split", "section_turns",
		"amend:raiser", "author_turns_after_amend"},
}

// dirParty is the scenario of a party seed's gap: its play's alone.
const dirParty = "FUZZ-PARTY: the forced seed's play alone moves this gap"

// partyLines are the sentences a party seed's first lane adds to its part, one paragraph each, and
// partySection the section after them.
var partyLines = []string{
	"The first party line states a plain count drawn from the sampled corpus.",
	"The second party line states a plain share drawn from the sampled corpus.",
	"The third party line states a plain range drawn from the sampled corpus.",
	"The fourth party line states a plain rank drawn from the sampled corpus.",
	"The fifth party line states a plain mean drawn from the sampled corpus.",
}

const (
	partyHeading = "Sampled years"
	partyBlock   = "The sampled years run without a gap between them."
	// partyAfter is the heading the play's section ends at, and its first sentence: the lanes' parts
	// after this one read under the last heading before them.
	partyAfter = "## Sampled costs\n\nThe sampled costs follow the years."
	// partyFixed is the first line as the raiser prescribes it.
	partyFixed = "The first party line states a plain and checkable count drawn from the whole sampled corpus."
)

// partyText is a party seed's first lane's part after its own sentences. THE PLAY'S SECTION HOLDS THE
// PLAY'S SENTENCE ALONE: a change inside a section is the turn of the raiser of each gap about it
// (record.lensTurnActsOf), so a sentence a drawn drive edits there would move the play's gaps by the draw.
func (r *runner) partyText() string {
	if r.party == 0 {
		return ""
	}
	return "\n" + strings.Join(partyLines, "\n\n") + "\n\n## " + partyHeading + "\n\n" + partyBlock + "\n\n" + partyAfter + "\n"
}

// The party seeds' two lenses: the raiser of the report's gaps, and the lens that raises a gap on one.
var partyA, partyB = fuzzLensSeats[1], fuzzLensSeats[2]

// playsParty reports whether gapID is a party seed's, which no drawn drive acts on. A drive that files on,
// names or closes a gap by a draw leaves such a gap out, and the bench rules each docketing of one by
// partyBench, whatever the docketing's cause and whichever of its sittings rules it: a drawn answer there
// fails the run (docketAnswer).
func (r *runner) playsParty(gapID string) bool {
	return r.party != 0 && r.scenarioOf(gapID) == dirParty
}

// partyID is the gap the play raised under key, "" before it stands.
func (r *runner) partyID(key string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.partyGaps[key]
}

// partyKey is the key gapID was raised under, "" for a gap of no play.
func (r *runner) partyKey(gapID string) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	for k, id := range r.partyGaps {
		if id == gapID {
			return k
		}
	}
	return ""
}

// partyMint raises the play's gap under key, once: subject is the mint's own subject flags.
func (r *runner) partyMint(seatID, key, grade string, subject ...string) {
	if r.partyID(key) != "" {
		return
	}
	args := append([]string{"mint", "--seat-id", seatID, "--key", "party-" + key, "--problem", "The text claims more than its source shows.",
		"--fix", dirParty, "--check-kind", "document", "--check", "the text claims what its source shows",
		"--severity", grade, "--likelihood", grade, "--impact", grade, "--complexity", "low", "--reason", "fuzz: the play's gap " + key}, subject...)
	if !slices.Contains(args, "--class") {
		args = append(args, "--class", "spec_underspecification")
	}
	out, err := r.exec(withJSON(args)...)
	id := gapIDOf(out)
	if err != nil || id == "" {
		r.noteActErr("the play's mint of " + key + " was refused: " + firstLine(out))
		return
	}
	r.noteMint(seatID, id)
	r.mu.Lock()
	if r.partyGaps == nil {
		r.partyGaps = map[string]string{}
	}
	r.partyGaps[key] = id
	r.mu.Unlock()
}

// partyWaits waits, in a lens's sitting beside another's, until the play's gap key stands or that seat's
// sitting has ended.
func (r *runner) partyWaits(seat, key string) string {
	for deadline := time.Now().Add(raiserWait); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
		sitting := r.sitsNow(seat)
		if id := r.partyID(key); id != "" || !sitting {
			return id
		}
	}
	return ""
}

// partyOnce reports whether the play's step has not run yet, and marks it run.
func (r *runner) partyOnce(step string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.partySteps == nil {
		r.partySteps = map[string]bool{}
	}
	was := r.partySteps[step]
	r.partySteps[step] = true
	return !was
}

// partyDid reports whether the play's step has run.
func (r *runner) partyDid(step string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.partySteps[step]
}

// partyLands marks the play's step run where its edit landed, and fails the run naming the step where
// it did not: no later step of the play answers for an edit that is not on the record.
func (r *runner) partyLands(step string, landed bool) {
	if landed {
		r.partyOnce(step)
		return
	}
	r.noteActErr(fmt.Sprintf("the play's step %q did not land: the report does not hold the words its edit replaces, or the record refused the edit", step))
}

// partyStep is one step of a party seed's play and the seat whose sitting takes it.
type partyStep struct{ step, seat string }

// partyPlays is the steps of a play in the order it takes them, for each party seed whose play states
// what holds a step (partyHeld): partyForcedErr names each that never ran with what held it.
var partyPlays = map[int64][]partyStep{
	gogBenchSeed: {{"answered G", "blue-respond"}, {"answered G again", "blue-respond"}, {"proposed G", "blue-respond"}, {"locked", partyA}},
	partyProposalSeed: {{"answered P1", "blue-respond"}, {"answered P2", "blue-respond"}, {"answered P3", "blue-respond"}, {"answered P4", "blue-respond"},
		{"answered P5", "blue-respond"}, {"proposed P1", "blue-respond"}, {"proposed P2", "blue-respond"}, {"proposed P3", "blue-respond"},
		{"proposed P4", "blue-respond"}, {"proposed P5", "blue-respond"}, {"took P1", partyA}, {"took P2", partyA}, {"took P4", "blue-respond"},
		{"redirected", partyB}, {"estopped P5", "blue-respond"}},
}

// partyHeldBy is what holds a step of a play in one epoch.
type partyHeldBy int

const (
	heldByNoParty          partyHeldBy = iota + 1 // the plan names the step's seat among no party
	heldByClosingsOnly                            // the plan seats the step's seat for its closings alone
	heldByNotOpen                                 // the gap is not open on the record: not raised, or closed
	heldByTheBench                                // a docketing or a proposal stands on the gap
	heldByNoEngagement                            // the plan does not engage the step's seat on the gap
	heldByNoExchange                              // the gap has had no counted exchange
	heldByAuthorNotEngaged                        // the plan does not engage the gap's author on it
	heldByNoDocketing                             // no docketing stands on the gap
	heldByUnlandedEdit                            // the step's edit did not land
	heldByNoStatement                             // the gap is docketed and its raiser's closing states no text
	heldByNoRuling                                // the bench has ruled no docketing of the gap
	heldByStillOpen                               // the bench has ruled the gap, which stands open
)

// partyHold is one epoch a step of a play did not run in: what held it, and the key of the play's gap
// the cause is about ("" where it is about the step's seat).
type partyHold struct {
	step  string
	epoch int
	by    partyHeldBy
	key   string
}

// words is the hold as partyForcedErr states it, of a step seat takes.
func (h partyHold) words(seat string) string {
	switch h.by {
	case heldByNoParty:
		return seat + " is no party of the plan"
	case heldByClosingsOnly:
		return seat + " sits for its closings alone"
	case heldByNotOpen:
		return h.key + " is not open on the record"
	case heldByTheBench:
		return h.key + " is before the bench"
	case heldByNoEngagement:
		return "the plan does not engage " + seat + " on " + h.key
	case heldByNoExchange:
		return h.key + " has had no counted exchange"
	case heldByAuthorNotEngaged:
		return "the plan does not engage " + h.key + "'s author on it"
	case heldByNoDocketing:
		return "no docketing stands on " + h.key
	case heldByUnlandedEdit:
		return "its edit on " + h.key + " did not land"
	case heldByNoStatement:
		return h.key + " is docketed and its raiser states no text"
	case heldByNoRuling:
		return "the bench has not ruled " + h.key
	case heldByStillOpen:
		return h.key + " is ruled and still open"
	}
	return fmt.Sprintf("held by an unnamed cause (%d)", h.by)
}

// partyHeld records what holds each of steps in the epoch of the latest chair plan, for a step of the
// seed's play (partyPlays) that has not run: once for a step, an epoch and a cause.
func (r *runner) partyHeld(by partyHeldBy, key string, steps ...string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, p := range partyPlays[r.party] {
		h := partyHold{step: p.step, epoch: r.planEpoch, by: by, key: key}
		if slices.Contains(steps, p.step) && !r.partySteps[p.step] && !slices.Contains(r.partyHolds, h) {
			r.partyHolds = append(r.partyHolds, h)
		}
	}
}

// partyPlanHolds records, of the plan the chair relays, each step of the play whose seat it seats for
// no act of the play: a seat that is no party of the plan has no sitting in its epoch, and one seated
// for its closings alone reaches no step.
func (r *runner) partyPlanHolds() {
	r.mu.Lock()
	epoch, limit := r.planEpoch, r.planLimit
	r.mu.Unlock()
	for _, p := range partyPlays[r.party] {
		switch {
		case !r.planReadies(p.seat):
			r.partyHeld(heldByNoParty, "", p.step)
		case closingsOnlyAt(epoch, limit, seatclass.RoleOfSeat(p.seat)):
			r.partyHeld(heldByClosingsOnly, "", p.step)
		}
	}
}

// partyNeverRan is each step of play that is not among ran, with what held it epoch by epoch; "" where
// every step ran. Consecutive epochs one cause held are stated as one span.
func partyNeverRan(play []partyStep, ran map[string]bool, holds []partyHold) string {
	var out []string
	for _, p := range play {
		if ran[p.step] {
			continue
		}
		var spans []string
		for i := 0; i < len(holds); i++ {
			h := holds[i]
			if h.step != p.step {
				continue
			}
			last := h.epoch
			for _, n := range holds[i+1:] {
				if n.step == h.step && n.by == h.by && n.key == h.key && n.epoch == last+1 {
					last = n.epoch
				}
			}
			if slices.ContainsFunc(holds[:i], func(b partyHold) bool {
				return b.step == h.step && b.by == h.by && b.key == h.key && b.epoch == h.epoch-1
			}) {
				continue
			}
			span := fmt.Sprintf("epoch %d", h.epoch)
			if last > h.epoch {
				span = fmt.Sprintf("epochs %d-%d", h.epoch, last)
			}
			spans = append(spans, span+": "+h.words(p.seat))
		}
		if len(spans) == 0 {
			spans = []string{"no sitting of " + p.seat + " reached it"}
		}
		out = append(out, fmt.Sprintf("%q (%s)", p.step, strings.Join(spans, "; ")))
	}
	return strings.Join(out, ", ")
}

// partyDocket is the docketing standing on the play's gap key.
func (r *runner) partyDocket(key string) *record.Docketing {
	id := r.partyID(key)
	if id == "" {
		return nil
	}
	if ds := r.standingDocketings(id); len(ds) > 0 {
		return ds[0]
	}
	return nil
}

// partyRuled is the docketing on the play's gap key the bench ruled last.
func (r *runner) partyRuled(key string) *record.Docketing {
	id, last := r.partyID(key), (*record.Docketing)(nil)
	for _, d := range r.docketings() {
		if id != "" && d.GapID == id && d.Ruled() {
			last = d
		}
	}
	return last
}

// partyProposal is the docket motion standing on the play's gap key.
func (r *runner) partyProposal(key string) string {
	if id := r.partyID(key); id != "" {
		if ms := r.standingProposals(id); len(ms) > 0 {
			return ms[0]
		}
	}
	return ""
}

// partyRefused drives an act of the play the record must refuse as a conflict saying want, and counts
// gate. A stale read the refusal moved is no answer to it, and the act is driven again.
func (r *runner) partyRefused(gate, gapID, want string, args ...string) {
	seatID := seatOfArgs(args)
	for {
		before := r.readPointOf(seatID, gapID)
		out, err := r.exec(withJSON(args)...)
		env, ok := refusalEnvelopeIn(out)
		switch {
		case err == nil:
			r.noteActErr(strings.Join(args, " ") + ": admitted, and the play drives it to be refused (" + want + "): " + firstLine(out))
		case ok && env.Code == string(feov.Conflict) && strings.Contains(env.Error, want):
			r.countGate(gate)
		case ok && env.Code == string(feov.Conflict) && r.staleMoved(seatID, gapID, before):
			continue
		default:
			r.noteActErr(strings.Join(args, " ") + ": refused, and not as the play drives it (" + want + "): " + firstLine(out))
		}
		return
	}
}

// partyClose is the raiser's close of the play's gap key, where nothing holds it.
func (r *runner) partyClose(seatID, key string, class string) {
	id := r.partyID(key)
	if id == "" || !r.openOnRecord(id) || r.beforeTheBench(id) || r.lockedByGapOnGap(id) {
		return
	}
	r.admitFresh(id, "close", "--seat-id", seatID, "--id", id, "--as", class, "--reason", "fuzz: the play ends "+key,
		"--verified-by", seatID, "--verified-with", "fuzz", "--verified-against", "rec")
}

// partyEdit is blue's edit of words, carrying the anchors standing at their end, answering gapID ("" for
// none).
func (r *runner) partyEdit(seatID, gapID, old, now string) bool {
	cur, err := record.RenderRun(r.run())
	if err != nil || !strings.Contains(cur, old) {
		return false
	}
	run := r.edgeRun(cur, old)
	e := r.do("edit", seatID).set("--quote", old+run).set("--new", now+run).set("--reason", "fuzz: the play's edit")
	if gapID != "" {
		e = e.set("--answers", gapID)
	}
	_, ok := e.admit()
	return ok
}

// partyLens is a lens's part in the play, in its own sitting before its drawn acts.
func (r *runner) partyLens(seatID string) {
	a, b := seatID == partyA, seatID == partyB
	onA := func(key string) []string { return []string{"--about-kind", "gap", "--about", r.partyID(key)} }
	switch r.party {
	case partyTextSeed:
		if a {
			r.partyMint(seatID, "S", "high", "--quote", partyLines[0], "--new", partyFixed)
			r.partyMint(seatID, "X", "high", "--about-kind", "section", "--about", partyHeading, "--class", "false_universal")
			if label := r.partyID("cite"); label != "" {
				r.partyMint(seatID, "C", "high", "--about-kind", "anchor", "--about", label)
			}
			if r.partyDocket("S") != nil && r.partyOnce("standing") {
				id := r.partyID("S")
				r.partyRefused("raiser_act_refused_while_standing", id, "docketed", "amend", "--seat-id", seatID, "--id", id,
					"--acceptance-check", "the line names a count a reader can find", "--reason", "fuzz: the raiser restating a docketed gap")
			}
			for _, k := range []string{"S", "X", "C"} {
				// WHAT BLUE TOOK IS REPAIRED, and closed under a second docketing as much as before one.
				if id := r.partyID(k); r.partyDid("took "+k) && r.openOnRecord(id) {
					r.admitFresh(id, "close", "--seat-id", seatID, "--id", id, "--as", "repaired", "--reason", "fuzz: blue took the text stated on "+k,
						"--verified-by", seatID, "--verified-with", "fuzz", "--verified-against", "rec")
				}
			}
		}
		if b && r.partyDid("took S") && r.partyID("E") == "" {
			r.partyMint(seatID, "E", "high", "--quote", partyFixed, "--class", "false_universal")
		}
		if b && r.partyDid("reworded S") {
			r.partyClose(seatID, "E", "repaired")
		}
	case partyProposalSeed:
		if a {
			for i, k := range []string{"P1", "P2", "P3", "P4"} {
				r.partyMint(seatID, k, "high", "--quote", partyLines[i])
			}
			r.partyMint(seatID, "P5", "high", "--about-kind", "section", "--about", partyHeading)
			if r.partyDid("took P4") {
				if id := r.partyID("P4"); r.openOnRecord(id) {
					r.admitFresh(id, "close", "--seat-id", seatID, "--id", id, "--as", "repaired", "--reason", "fuzz: blue took the text stated on P4",
						"--verified-by", seatID, "--verified-with", "fuzz", "--verified-against", "rec")
				}
			}
			// LEFT IN ITS WINDOW, TAKEN ONCE DOCKETED: the raiser's concession.
			for k, verb := range map[string]string{"P1": "close", "P2": "regrade"} {
				if d := r.partyDocket(k); d == nil || d.MotionID == "" {
					r.partyHeld(heldByNoDocketing, k, "took "+k)
				} else {
					if _, ok := r.admitFresh(d.GapID, verb, "--seat-id", seatID, "--accept", d.MotionID, "--reason", "fuzz: the raiser takes the docketed proposal on "+k); ok {
						r.partyOnce("took " + k)
						r.countGate("accept:proposal:" + verb)
						r.countGate("accept:proposal:concession")
					}
				}
			}
		}
		// A GAP RAISED ONCE BLUE HAS ANSWERED THE OTHERS, beside blue's proposals, seats blue in both epochs
		// after it, where every other gap of its own may be in its raiser's window or before the bench: the
		// plan engages blue on it in the proposals' window, where blue's edit moves the head and so readies
		// their raiser for the next epoch, and in that epoch, where they are docketed, dockets it and owes
		// blue's closing on it.
		if b && r.partyDid("answered P4") {
			r.partyMint(seatID, "E", "high", "--about-kind", "section", "--about", partyHeading, "--class", "false_universal")
		}
		switch {
		case !b:
		case r.partyRuled("P3") == nil:
			r.partyHeld(heldByNoRuling, "P3", "redirected")
		case r.openOnRecord(r.partyID("P3")):
			r.partyHeld(heldByStillOpen, "P3", "redirected")
		case r.partyOnce("redirected"):
			r.partyRefused("one_gap_redirects_ruled", r.partyID("P3"), "the bench ruled gap", "mint", "--seat-id", seatID, "--quote", r.partyLine("P3"),
				"--class", "spec_underspecification", "--problem", "The text claims more than its source shows.", "--fix", dirParty, "--check-kind", "document",
				"--check", "the text claims what its source shows", "--severity", "low", "--likelihood", "low", "--impact", "low", "--reason", "fuzz: the ruled defect again")
		}
	case blueFailsSeed:
		if a {
			r.partyMint(seatID, "V", "high", "--quote", partyLines[0])
		}
	case partyMovementSeed:
		if a {
			// THE SECOND GAP KEEPS ITS RAISER SITTING: grade movement owes no closing, so nothing readies the
			// raiser on the gap docketed for it.
			r.partyMint(seatID, "M", "low", "--quote", partyLines[0])
			r.partyMint(seatID, "N", "high", "--quote", partyLines[1])
			id := r.partyID("M")
			if r.partyDid("answered N") && r.openOnRecord(id) && !r.beforeTheBench(id) && !r.partyDid("moved M") {
				if _, ok := r.admitFresh(id, "regrade", "--seat-id", seatID, "--id", id, "--severity", "high", "--likelihood", "high", "--impact", "high",
					"--reason", "fuzz: the raiser moves the grades past the threshold"); ok {
					r.partyOnce("moved M")
				}
			}
			if d := r.partyDocket("M"); d != nil && d.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
				r.admitFresh(id, "close", "--seat-id", seatID, "--id", id, "--as", "repaired", "--reason", "fuzz: the raiser closes a gap docketed for its grades",
					"--verified-by", seatID, "--verified-with", "fuzz", "--verified-against", "rec")
			}
		}
	case partyBrokenSeed:
		if a {
			r.partyMint(seatID, "B1", "high", "--quote", partyLines[0])
		}
		if b {
			r.partyMint(seatID, "B2", "high", "--quote", partyLines[0], "--class", "false_universal")
			for i := range 3 {
				if c := r.partyID(fmt.Sprint("arm", i)); c != "" && r.partyOnce(fmt.Sprint("drove arm", i)) {
					if why := r.crossArmChain(seatID, c, i); why != "" {
						r.noteActErr(fmt.Sprintf("the play's one-gap arm %d stopped: %s", i, why))
					} else {
						r.partyOnce(fmt.Sprintf("arm %d done", i))
					}
				}
			}
		}
	case partyAnswersSeed:
		if a {
			if parts, ok := r.questionParts(); ok && len(parts) > 0 {
				r.partyMint(seatID, "Q", "high", "--about-kind", "question", "--about", parts[0].ID)
			}
			r.partyMint(seatID, "W", "high", "--about-kind", "question", "--class", "false_universal")
			r.partyMint(seatID, "K", "high", "--quote", partyLines[1])
			r.partyMint(seatID, "X", "high", "--about-kind", "section", "--about", partyHeading)
			r.partyMint(seatID, "F", "high", "--quote", partyLines[0], "--new", partyFixed)
			if id := r.partyID("F"); id != "" && !r.partyDid("amended F") {
				if _, ok := r.admitFresh(id, "amend", "--seat-id", seatID, "--id", id, "--fix-new", partyFixed+" The count is exact.", "--reason", "fuzz: the raiser restates its prescription"); ok {
					r.partyOnce("amended F")
				}
			}
			for k, step := range map[string]string{"Q": "turned Q", "W": "answered W", "K": "cut K", "X": "turned X", "F": "answered F"} {
				if r.partyDid(step) {
					r.partyClose(seatID, k, map[bool]string{true: "moot", false: "repaired"}[k == "K"])
				}
			}
		}
	case gogGradesSeed, gogProposalSeed, gogRemandSeed, gogTwiceSeed:
		// THE SUBJECT IS BELOW MATERIAL, so nothing readies blue on it and nothing dockets it: the gap on
		// it is the one the play moves.
		if a {
			r.partyMint(seatID, "G", "low", "--quote", partyLines[0], "--class", "unclassified")
			if r.party == gogTwiceSeed {
				r.partyMint(seatID, "H", "low", "--quote", partyLines[1], "--class", "unclassified")
			}
			if r.party == gogRemandSeed {
				// A GAP ONE GRADE ABOVE ITS MATERIAL BAR, answered and then taken below it in its audit: blue
				// proposes on it, and the bench's remand of it is the one a plan routes on a gap that is not
				// material.
				r.partyMint(seatID, "T", "medium", "--quote", partyLines[2], "--class", "unclassified")
				if t := r.partyID("T"); r.partyDid("answered T") && r.openOnRecord(t) && !r.beforeTheBench(t) && !r.partyDid("lowered T") {
					if _, ok := r.admitFresh(t, "regrade", "--seat-id", seatID, "--id", t, "--severity", "low", "--reason", "fuzz: the raiser takes the gap below its material bar"); ok {
						r.partyOnce("lowered T")
					}
				}
			}
			r.partyAnswersAsAuthor(seatID)
		}
		if b && r.partyWaits(partyA, "G") != "" {
			r.partyMint(seatID, "G2", "high", onA("G")...)
			if r.party == gogProposalSeed {
				r.partyMint(seatID, "G3", "high", append(onA("G"), "--class", "false_universal")...)
			}
			if r.party == gogTwiceSeed && r.partyWaits(partyA, "H") != "" {
				r.partyMint(seatID, "G3", "high", append(onA("G"), "--class", "false_universal")...)
				r.partyMint(seatID, "H2", "high", onA("H")...)
				r.partyMint(seatID, "H3", "high", append(onA("H"), "--class", "false_universal")...)
			}
			if r.party == gogProposalSeed {
				for k, verb := range map[string]string{"G2": "regrade", "G3": "close"} {
					if m := r.partyProposal(k); m != "" {
						r.admitFresh(r.partyID(k), verb, "--seat-id", seatID, "--accept", m, "--reason", "fuzz: the raiser takes the author lens's proposal")
					}
				}
			}
			if r.party == gogGradesSeed && r.partyDid("took G2") {
				r.partyClose(seatID, "G2", "repaired")
			}
		}
	case gogBenchSeed, gogAmendEndSeed:
		if a {
			r.partyMint(seatID, "G", "high", "--quote", partyLines[0])
			switch {
			case r.partyDocket("G2") == nil:
				r.partyHeld(heldByNoDocketing, "G2", "locked")
			case r.partyOnce("locked"):
				id := r.partyID("G")
				r.partyRefused("gap_lock_refused", id, "is locked: gap", "amend", "--seat-id", seatID, "--id", id,
					"--acceptance-check", "the line names a count a reader can find", "--reason", "fuzz: the minter restating a locked gap")
			}
		}
		// ONCE BLUE HAS ANSWERED THE SUBJECT, so the gap on it is docketed in the plan its subject would be
		// next.
		if id := r.partyID("G"); b && id != "" && r.partyDid("answered G") && !r.beforeTheBench(id) {
			r.partyMint(seatID, "G2", "high", onA("G")...)
			// A GAP ON BLUE'S TEXT, RAISED WITH THE GAP ON THE SUBJECT, seats blue in the epoch it files its
			// proposal where the bench is to amend: that plan takes the subject's lens first and readies no
			// blue on it, and the gap on the subject engages a lens, its author. Raised after that gap, it
			// is docketed behind it, so the bench reaches that gap's docketing no later for it.
			if r.party == gogBenchSeed {
				r.partyMint(seatID, "E", "high", "--about-kind", "section", "--about", partyHeading, "--class", "false_universal")
			}
		}
		// WHAT THE AUTHOR TOOK IS REPAIRED.
		if b && r.partyDid("took G2") {
			r.partyClose(seatID, "G2", "repaired")
		}
	}
}

// partyWait bounds a play's wait for another lens's sitting of its own epoch: a sitting's whole length on a
// loaded box, which nothing in the run outlasts.
const partyWait = 5 * time.Minute

// partyRaw is the paragraph that holds the play's gap key's marker, as the report holds it now.
func (r *runner) partyRaw(key string) string {
	cur, err := record.RenderRun(r.run())
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(cur, "\n") {
		if strings.Contains(line, anchor.Token(r.partyID(key))) {
			return line
		}
	}
	return ""
}

// partyLine is that paragraph as a reader sees it.
func (r *runner) partyLine(key string) string { return plainText(r.partyRaw(key)) }

// partyAnswersAsAuthor is A, the author of a gap on its gap, in its own sitting.
func (r *runner) partyAnswersAsAuthor(seatID string) {
	g, g2 := r.partyID("G"), r.partyID("G2")
	if g2 == "" || !r.openOnRecord(g2) || !r.openOnRecord(g) {
		return
	}
	switch r.party {
	case gogProposalSeed:
		// THE FIRST SITTING ANSWERS EACH, and the next proposes on each once its raiser, sitting beside it,
		// has ended the exchange: a proposal before a counted exchange is refused, and the plan after the
		// second dockets the gap.
		g3 := r.partyID("G3")
		if g3 == "" || !slices.Contains(r.engaged(seatID), g2) {
			return
		}
		if !r.partyDid("amended G") || !r.partyDid("regraded G") {
			if !r.partyDid("amended G") {
				if _, ok := r.admitFresh(g, "amend", "--seat-id", seatID, "--id", g, "--answers", g2, "--acceptance-check", "the line names a count a reader can find",
					"--reason", "fuzz: the author's answer on the gap on its gap"); ok {
					r.partyOnce("amended G")
				}
			}
			if !r.partyDid("regraded G") {
				if _, ok := r.admitFresh(g, "regrade", "--seat-id", seatID, "--id", g, "--answers", g3, "--complexity", "medium",
					"--reason", "fuzz: the author's answer on the other gap on its gap"); ok {
					r.partyOnce("regraded G")
				}
			}
			return
		}
		if r.partyDid("proposed") {
			return
		}
		// THE RECORD ENDS THE EXCHANGE AT B'S CLOSE, so the wait is on that, and only where this plan engages B on
		// both gaps: B's sitting ends in it whatever its place among the sittings beside this one.
		engagedB := r.engaged(partyB)
		if !slices.Contains(engagedB, g2) && !r.exchanged(g2) || !slices.Contains(engagedB, g3) && !r.exchanged(g3) {
			return
		}
		for deadline := time.Now().Add(partyWait); !(r.exchanged(g2) && r.exchanged(g3)) && time.Now().Before(deadline); {
			time.Sleep(20 * time.Millisecond)
		}
		if r.beforeTheBench(g2) || r.beforeTheBench(g3) || !r.exchanged(g2) || !r.exchanged(g3) {
			return
		}
		r.partyOnce("proposed")
		r.admitFresh(g2, "motion", "docket", "file", "regrade", "--seat-id", seatID, "--id", g2, "--impact", "medium",
			"--reason", "fuzz: the author lens contests the grade")
		r.admitFresh(g3, proposeCloseArgs(seatID, g3, "not_a_defect", "fuzz: the author lens proposes the close")...)
	case gogRemandSeed:
		if d := r.partyRuled("G2"); d != nil && d.Word() == "remanded" && !r.partyDid("answered G2") {
			if _, ok := r.admitFresh(g, "regrade", "--seat-id", seatID, "--id", g, "--answers", g2, "--complexity", "medium",
				"--reason", "fuzz: the author's regrade answers the remanded gap on its gap"); ok {
				r.partyOnce("answered G2")
			}
		}
	}
}

// partyTakes is a party's take of the other's statement once it is stated, in its own sitting after its
// closings: A's on the gap on its gap, where the play concedes.
func (r *runner) partyTakes(seatID string) {
	if seatID != partyA || (r.party != gogGradesSeed && r.party != gogAmendEndSeed) || r.partyDid("took G2") {
		return
	}
	d, g := r.partyDocket("G2"), r.partyID("G")
	if d == nil || !r.openOnRecord(g) || !r.raiserStates(seatID, d.GapID) {
		return
	}
	verb := "amend"
	if r.party == gogGradesSeed {
		verb = "regrade"
	}
	if _, ok := r.admitFresh(g, verb, "--seat-id", seatID, "--accept", d.GapID, "--reason", "fuzz: the author lens takes the statement on its gap"); ok {
		r.partyOnce("took G2")
		r.endedUnruled([]*record.Docketing{d}, "the author lens's take of "+d.GapID)
	}
}

// partyClosing is the play's closing of seatID on gapID; ok is false where the play states none of its own.
func (r *runner) partyClosing(seatID, gapID string) (states []string, ok bool) {
	key := r.partyKey(gapID)
	if key == "" {
		return nil, false
	}
	if seatID == partyB && (strings.HasPrefix(key, "G") || strings.HasPrefix(key, "H")) {
		switch {
		case r.party == gogGradesSeed:
			return gogStatements[2], true
		case r.party == gogTwiceSeed && strings.HasPrefix(key, "G"):
			sev := map[string]string{"G2": "medium", "G3": "high"}[key]
			return []string{"--severity", sev}, true
		case r.party == gogTwiceSeed:
			return []string{"--problem", "The gap's problem, as " + key + "'s raiser states it."}, true
		}
		// THE WORDING ALONE: a grade taken on the subject would be its own movement, and its docketing.
		return gogStatements[1], true
	}
	switch {
	case key == "C" && r.party == partyTextSeed && seatID == partyA:
		return []string{"--retire"}, true
	case (key == "P5" || key == "N" && r.party == partyMovementSeed) && seatID == partyA:
		return []string{"--no-text"}, true
	case key == "X" && r.party == partyTextSeed && seatID == partyA:
		return []string{"--quote", partyBlock, "--new", "The sampled years run without any gap between them."}, true
	}
	return nil, false
}

// citeLabelOf is the label a cite's --json result names, "" for none.
func citeLabelOf(out string) string {
	var env struct {
		Result struct {
			Label string `json:"label"`
		} `json:"result"`
	}
	if json.Unmarshal([]byte(strings.TrimSpace(out)), &env) != nil {
		return ""
	}
	return env.Result.Label
}

// partyBlue is blue's part in the play, after its closings and before its drawn acts.
func (r *runner) partyBlue(seatID string) {
	engaged := r.engaged(seatID)
	open := func(key string) string {
		if id := r.partyID(key); id != "" && r.openOnRecord(id) {
			return id
		}
		return ""
	}
	switch r.party {
	case partyTextSeed:
		if r.partyID("cite") == "" {
			out, ok := r.do("cite", seatID).set("--quote", partyLines[1]).set("--url", sourceURL("/blue-shared")).set("--title", sourceTitle).
				set("--source-span", sourceBody("/blue-shared")).bare("--json").admit()
			if label := citeLabelOf(out); ok && label != "" {
				r.mu.Lock()
				if r.partyGaps == nil {
					r.partyGaps = map[string]string{}
				}
				r.partyGaps["cite"] = label
				r.mu.Unlock()
			}
		}
		for _, k := range []string{"S", "X", "C"} {
			d := r.partyDocket(k)
			if d == nil {
				continue
			}
			st, found, err := record.StatementOf(r.run(), d.GapID)
			if err != nil || !found || st.Withdrawn {
				continue
			}
			verb := "edit"
			if st.Retire {
				verb = "retire"
			}
			if _, ok := r.do(verb, seatID).set("--accept", d.GapID).set("--reason", "fuzz: blue takes the raiser's statement on "+k).admit(); ok {
				r.partyOnce("took " + k)
				r.countGate("concession:author:" + verb)
				r.endedUnruled([]*record.Docketing{d}, "blue's accept of "+d.GapID)
			}
		}
		// THE OTHER LENS'S GAP IS ANSWERED BY REWORDING THE APPLIED SENTENCE, which ends the estoppel.
		if id := open("E"); id != "" && slices.Contains(engaged, id) && !r.beforeTheBench(id) && r.partyEdit(seatID, id, "states a plain and checkable count", "states a bare and checkable count") {
			r.partyOnce("reworded S")
		}
	case partyProposalSeed:
		// A LINE NO GAP IS ABOUT MOVES THE HEAD, so the raiser, its closings in, sits again with its gaps
		// docketed.
		if !r.partyEdit(seatID, "", "The fifth party line states a plain", "The fifth party line states a bare") {
			r.partyEdit(seatID, "", "The fifth party line states a bare", "The fifth party line states a plain")
		}
		if id := r.partyID("P5"); r.partyRuled("P5") == nil {
			r.partyHeld(heldByNoRuling, "P5", "estopped P5")
		} else if r.partyOnce("estopped P5") {
			r.partyRefused("estopped_refused:close", id, tombstoneStands, proposeCloseArgs(seatID, id, "not_a_defect", "fuzz: the author proposes on a ruled gap")...)
		}
		for i, k := range []string{"P1", "P2", "P3", "P4", "P5"} {
			id := open(k)
			if k == "P4" && r.partyDocket(k) == nil {
				r.partyHeld(heldByNoDocketing, k, "took "+k)
			}
			switch {
			case k == "P4" && r.partyDocket(k) != nil:
				// THE AUTHOR TAKES THE TEXT STATED IN ITS OWN PROPOSAL'S WINDOW: its concession.
				d := r.partyDocket(k)
				st, found, err := record.StatementOf(r.run(), d.GapID)
				if err != nil || !found || st.Withdrawn {
					r.partyHeld(heldByNoStatement, k, "took "+k)
					continue
				}
				if _, ok := r.do("edit", seatID).set("--accept", d.GapID).set("--reason", "fuzz: blue takes the raiser's statement on "+k).admit(); ok {
					r.partyOnce("took " + k)
					r.countGate("concession:author:edit")
					r.endedUnruled([]*record.Docketing{d}, "blue's accept of "+d.GapID)
				}
			case id == "":
				r.partyHeld(heldByNotOpen, k, "answered "+k, "proposed "+k)
			case r.beforeTheBench(id):
				r.partyHeld(heldByTheBench, k, "answered "+k, "proposed "+k)
			case !r.exchanged(id):
				r.partyHeld(heldByNoExchange, k, "proposed "+k)
				w := strings.Fields(partyLines[i])
				old, now := strings.Join(w[:5], " ")+" a plain", strings.Join(w[:5], " ")+" a bare"
				if k == "P5" {
					old, now = "The sampled years run without a gap", "The sampled years run without one gap"
				}
				switch {
				case !slices.Contains(engaged, id):
					r.partyHeld(heldByNoEngagement, k, "answered "+k)
				case r.partyEdit(seatID, id, old, now):
					r.partyOnce("answered " + k)
				default:
					r.partyHeld(heldByUnlandedEdit, k, "answered "+k)
				}
			case !r.partyDid("proposed " + k):
				r.partyOnce("proposed " + k)
				if k == "P2" {
					r.admitFresh(id, "motion", "docket", "file", "regrade", "--seat-id", seatID, "--id", id, "--impact", "low", "--reason", "fuzz: the author contests the grade")
				} else {
					r.admitFresh(id, proposeCloseArgs(seatID, id, "not_a_defect", "fuzz: the author proposes the close")...)
				}
			}
		}
	case gogRemandSeed:
		if t := open("T"); t != "" && !r.beforeTheBench(t) {
			switch {
			case !r.exchanged(t) && slices.Contains(engaged, t):
				if r.partyEdit(seatID, t, "The third party line states a plain", "The third party line states a bare") {
					r.partyOnce("answered T")
				}
			case r.partyDid("lowered T") && r.partyRuled("T") == nil && r.partyOnce("proposed T"):
				r.admitFresh(t, proposeCloseArgs(seatID, t, "not_a_defect", "fuzz: the author escalates a gap below material")...)
			}
		}
	case partyBrokenSeed:
		// THREE CITATIONS, one for each arm of the one-gap rule over a reading (crossArmChain).
		for i := range 3 {
			key := fmt.Sprint("arm", i)
			if r.partyID(key) != "" {
				continue
			}
			out, ok := r.do("cite", seatID).set("--quote", partyLines[2+i]).set("--url", sourceURL("/blue-shared")).set("--title", sourceTitle).
				set("--source-span", sourceBody("/blue-shared")).bare("--json").admit()
			if label := citeLabelOf(out); ok && label != "" {
				r.mu.Lock()
				r.partyGaps[key] = label
				r.mu.Unlock()
			}
		}
	case partyAnswersSeed:
		if id := open("Q"); id != "" && slices.Contains(engaged, id) && !r.beforeTheBench(id) {
			if parts, ok := r.questionParts(); ok && len(parts) > 0 {
				c := r.do("question cover", seatID).set("--id", parts[0].ID).set("--as", "covered")
				if r.partyOnce("answered Q") {
					c.set("--reason", "fuzz: what the report says of the part, answering the gap").set("--answers", id).admit()
				} else if r.partyOnce("turned Q") {
					c.set("--reason", "fuzz: what the report says of the part, told again").admit()
				}
			}
		}
		if id := open("W"); id != "" && slices.Contains(engaged, id) && !r.beforeTheBench(id) && r.partyOnce("answered W") {
			r.splitAnswering(seatID, "whether the trend holds where the gap doubts it", id)
		}
		if id := open("K"); id != "" && !r.beforeTheBench(id) && !r.partyDid("cut K") {
			// THE WHOLE SENTENCE, THE GAP'S MARKER IN IT, cut under no gap's name.
			if line := r.partyRaw("K"); line != "" {
				if _, ok := r.do("edit", seatID).set("--quote", line).set("--new", "").set("--reason", "fuzz: the line is out of scope").admit(); ok {
					r.partyOnce("cut K")
				}
			}
		}
		if id := open("X"); id != "" && !r.beforeTheBench(id) && !r.partyDid("turned X") {
			r.partyLands("turned X", r.partyEdit(seatID, "", "The sampled years run without a gap", "The sampled years run without one gap"))
		}
		if id := open("F"); id != "" && slices.Contains(engaged, id) && !r.beforeTheBench(id) && !r.partyDid("answered F") {
			r.partyLands("answered F", r.partyEdit(seatID, id, "The first party line states a plain", "The first party line states a bare"))
		}
	case blueFailsSeed:
		r.lastFailProposes(seatID)
	case partyMovementSeed:
		id := open("N")
		if id == "" || !slices.Contains(engaged, id) || r.beforeTheBench(id) {
			return
		}
		old, now := "The second party line states a plain", "The second party line states a bare"
		if r.partyDid("answered N") {
			old, now = now, old
		}
		if r.partyEdit(seatID, id, old, now) {
			r.partyOnce("answered N")
		}
	case gogBenchSeed, gogAmendEndSeed:
		id := open("G")
		switch {
		case id == "":
			r.partyHeld(heldByNotOpen, "G", "answered G", "answered G again", "proposed G")
			return
		case r.beforeTheBench(id):
			r.partyHeld(heldByTheBench, "G", "answered G", "answered G again", "proposed G")
			return
		}
		// BLUE FILES ITS PROPOSAL ON THE SUBJECT so its docketing stands beside the gap on it: in the epoch
		// the author is first engaged on that gap where the bench is to amend (the docketing is then
		// written one plan behind it), and one before where the author takes the statement.
		g2 := r.partyID("G2")
		ready, unready := g2 != "", heldByNotOpen
		if r.party == gogBenchSeed && ready && !slices.Contains(r.engaged(partyA), g2) {
			ready, unready = false, heldByAuthorNotEngaged
		}
		on := slices.Contains(engaged, id)
		switch {
		case !r.exchanged(id):
			r.partyHeld(heldByNoExchange, "G", "answered G again", "proposed G")
			switch {
			case !on:
				r.partyHeld(heldByNoEngagement, "G", "answered G")
			case r.partyEdit(seatID, id, "The first party line states a plain", "The first party line states a bare"):
				r.partyOnce("answered G")
			default:
				r.partyHeld(heldByUnlandedEdit, "G", "answered G")
			}
		case !ready && r.partyDid("answered G"):
			r.partyHeld(unready, "G2", "proposed G")
			// AN ANSWER IN THE EPOCH BETWEEN, so the subject meets no limit before its proposal is filed: an
			// exchange blue leaves unanswered is a stall.
			switch {
			case r.partyDid("answered G again"):
			case !on:
				r.partyHeld(heldByNoEngagement, "G", "answered G again")
			default:
				r.partyLands("answered G again", r.partyEdit(seatID, id, "The first party line states a bare", "The first party line states a plain"))
			}
		case !ready:
			r.partyHeld(unready, "G2", "proposed G")
		case r.partyOnce("proposed G"):
			r.admitFresh(id, "motion", "docket", "file", "regrade", "--seat-id", seatID, "--id", id, "--impact", "low", "--reason", "fuzz: the author contests the grade")
		}
	}
}

// partyBench is the bench's answer to the docketings standing on gapID by the play; it reports whether the
// play rules gapID.
func (r *runner) partyBench(seatID, gapID string) bool {
	key := r.partyKey(gapID)
	if key == "" || key == "cite" || strings.HasPrefix(key, "arm") {
		return false
	}
	want := "author"
	switch {
	case r.party == partyProposalSeed && key == "P3", r.party == partyBrokenSeed, r.party == gogTwiceSeed,
		r.party == gogBenchSeed && key == "G2":
		want = "raiser"
	case r.party == gogRemandSeed && r.partyRuled(key) == nil:
		want = "remand"
	}
	ds := r.standingDocketings(gapID)
	for _, d := range ds {
		common := []string{"motion", "docket", "rule", "--seat-id", seatID, "--id", d.ID, "--principle", "correctness", "--tension", "cost",
			"--review-flag", "none: the play settles it", "--settled", settledByFuzzBench, "--reason", "fuzz: the play's ruling on " + key}
		if r.party == partyBrokenSeed && !r.partyDid("off first") {
			r.rulesOffFirst(seatID)
		}
		// THE PLAY'S GRADES ARE KEPT. A play's lens moves its gap's grade for what the play does next, and the
		// docketing for it comes of the whole board: the total of every open gap's movement crosses the
		// threshold by the drawn gaps' beside it. Restored, a gap the play took below material is material
		// again, and the remand the play rules on it routes as any material gap's (run 53214345944, seed 35).
		if d.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
			r.benchRules(append(common, "--keep"))
			continue
		}
		if _, parties := r.sitsAfterRuling(); parties && r.remandPastLimit(seatID, gapID) {
			r.remandPastLimitRefused(seatID, gapID)
		}
		if key == "T" && r.partyRuled(key) == nil {
			want = "remand"
		}
		if _, parties := r.sitsAfterRuling(); want == "remand" && parties {
			if _, ok := r.admit(append(common, "--remand", "--direction", "the author answering the gap")...); ok {
				r.remandRouted(gapID)
			}
			continue
		} else if want == "remand" {
			want = "author"
		}
		p, found, err := record.PositionsOf(r.run(), d.ID)
		if err != nil || !found {
			r.noteActErr("docketing " + d.ID + "'s positions could not be read")
			continue
		}
		side := recordpb.SidedWith_SIDED_WITH_AUTHOR
		subject, _ := r.subjectOfGapOnGap(gapID)
		if (key == "P5" || key == "N") && r.partyOnce("unstated "+key) && !p.Stated(recordpb.SidedWith_SIDED_WITH_RAISER) {
			r.refuseUnstated(d.ID, recordpb.SidedWith_SIDED_WITH_RAISER, common)
		}
		if want == "raiser" && p.Stated(recordpb.SidedWith_SIDED_WITH_RAISER) && (subject == "" || r.openOnRecord(subject)) {
			side = recordpb.SidedWith_SIDED_WITH_RAISER
		}
		args := append(slices.Clone(common), "--for-"+recordpb.Word(side))
		if p.AnswerWord(side) != nil {
			args = append(args, "--final")
		}
		r.benchRules(args)
	}
	return len(ds) > 0
}

// rulesOffFirst is the bench reaching for the last docketing before its sitting while an earlier one
// stands: the record refuses it naming the docket's first.
func (r *runner) rulesOffFirst(seatID string) {
	ds, engaged := r.standingDocketings(""), r.engaged(seatID)
	for len(ds) > 1 && !slices.Contains(engaged, ds[len(ds)-1].GapID) {
		ds = ds[:len(ds)-1]
	}
	if len(ds) < 2 || !r.partyOnce("off first") {
		return
	}
	last := ds[len(ds)-1]
	// AN ANSWER THE RECORD WOULD ADMIT BUT FOR THE DOCKET'S FIRST, so the refusal is that one: the
	// author's side, which always states (Positions.Stated: only the raiser's is a text side), and
	// --final only where the ruling for it writes a closing word (Positions.AnswerWord), as benchRules'
	// own rulings pass it. --final on a ruling that closes nothing is refused first, for itself, and on
	// a docketing for a proposal the author's side writes none (seed 37 of CI run 47484099917).
	answer := []string{"--keep"}
	if last.Cause != recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
		p, found, err := record.PositionsOf(r.run(), last.ID)
		if err != nil || !found {
			r.noteActErr("docketing " + last.ID + "'s positions could not be read")
			return
		}
		side := recordpb.SidedWith_SIDED_WITH_AUTHOR
		answer = []string{"--for-" + recordpb.Word(side)}
		if p.AnswerWord(side) != nil {
			answer = append(answer, "--final")
		}
	}
	r.partyRefused("ruling_refused_off_first", last.GapID, ds[0].ID, append([]string{"motion", "docket", "rule", "--seat-id", seatID, "--id", last.ID,
		"--principle", "correctness", "--tension", "cost", "--review-flag", "none: driven to be refused", "--settled", settledByFuzzBench,
		"--reason", "fuzz: a ruling ahead of the docket's first"}, answer...)...)
}

// partyForcedErr is the run's error where a party seed's run counted none of a gate it forces (partyMust),
// naming each, the docketings its gaps held, the steps the play took and, for a play that states its
// steps (partyPlays), each that never ran with what held it in each epoch; "" otherwise.
func (r *runner) partyForcedErr(tally map[string]int) string {
	var missed []string
	for _, c := range []struct {
		seed int64
		n    int
		what string
	}{
		{gogRemandSeed, r.pastLimitRemandsRefused, "a remand past the limit refused"},
		{gogRemandSeed, r.trifleRemandsRouted, "a remand of a gap not material routed"},
		{partyBrokenSeed, btoi(r.partySteps["arm 0 done"] && r.partySteps["arm 1 done"] && r.partySteps["arm 2 done"]), "the one-gap rule's three arms over a reading"},
	} {
		if r.party == c.seed && c.n == 0 {
			missed = append(missed, c.what)
		}
	}
	for _, k := range partyMust[r.party] {
		if tally[k] == 0 {
			missed = append(missed, k)
		}
	}
	if len(missed) == 0 {
		return ""
	}
	var held []string
	for _, k := range slices.Sorted(maps.Keys(r.partyGaps)) {
		held = append(held, fmt.Sprintf("%s=%s (open %t)", k, r.partyGaps[k], r.openOnRecord(r.partyGaps[k])))
		for _, d := range r.docketings() {
			if d.GapID == r.partyGaps[k] {
				held = append(held, fmt.Sprintf("%s at %s ruled %q standing %t", d.ID, recordpb.Word(d.Cause), d.Word(), d.Standing()))
			}
		}
	}
	msg := fmt.Sprintf("forced party seed %d: the run drove none of %s; its gaps %s; steps %v", r.party, strings.Join(missed, ", "), strings.Join(held, "; "), slices.Sorted(maps.Keys(r.partySteps)))
	if never := partyNeverRan(partyPlays[r.party], r.partySteps, r.partyHolds); never != "" {
		msg += "; never ran: " + never
	}
	return msg
}

// amendedRowsMarked is how many open amended gaps the shipped set marks on their rows (`**[amended ×N]**`), and
// the fault where it marks fewer than the board holds.
func (r *runner) amendedRowsMarked(set string) (marked int, fault string) {
	bj, err := record.BoardJSONOfRun(r.runHandle)
	if err != nil {
		return 0, "the board could not be read for its amended gaps: " + err.Error()
	}
	want := map[int]int{}
	for _, g := range bj.Open {
		if g.Amends > 0 {
			want[g.Amends]++
			marked++
		}
	}
	for n, rows := range want {
		if got := strings.Count(set, fmt.Sprintf("**[amended ×%d]**", n)); got < rows {
			return 0, fmt.Sprintf("the shipped set marks %d row(s) amended ×%d, and the board holds %d such open gap(s)", got, n, rows)
		}
	}
	return marked, ""
}
