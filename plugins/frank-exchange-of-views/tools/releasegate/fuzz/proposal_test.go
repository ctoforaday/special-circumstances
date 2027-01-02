package fuzz

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// A PROPOSAL PROPOSES ONE ACT on its gap — a regrade or a close — and the dispatch dockets it. THE
// BENCH ANSWERS A DOCKETING, never a motion: it names a side of the docketing's pair — `--for-raiser |
// --for-author`, or `--keep | --restore` at grade movement — or remands, and the tool applies that
// side's statement. A side wins only by what it stated (record.Positions.Stated).

// proposeCloseArgs is a seat's `motion docket file close` on gapID: class is the disposition the close
// proposes, and the verification triple is the filer's own.
func proposeCloseArgs(seatID, gapID, class, reason string) []string {
	return []string{"motion", "docket", "file", "close", "--seat-id", seatID, "--id", gapID, "--as", class,
		"--verified-by", seatID, "--verified-with", "fuzz: the record read",
		"--verified-against", "fuzz: the gap as it stands", "--reason", reason}
}

// docketings is every docketing on the record, in the order written, with the ruling that answers each
// and the concession that ended each unruled: the gap's close, the raiser's take of the proposal it
// holds, or the author's accept of the raiser's statement (an edit, a retire, a regrade or an amend
// carrying accepted), whose author the mints name.
func (r *runner) docketings() []*record.Docketing {
	evs, _, err := record.EventsOf(r.run(), recordpb.EventType_EVENT_TYPE_DOCKETING,
		recordpb.EventType_EVENT_TYPE_MOTION_RULE, recordpb.EventType_EVENT_TYPE_CLOSE,
		recordpb.EventType_EVENT_TYPE_MINT, recordpb.EventType_EVENT_TYPE_REGRADE, recordpb.EventType_EVENT_TYPE_AMEND,
		recordpb.EventType_EVENT_TYPE_BLUE_EDIT, recordpb.EventType_EVENT_TYPE_RETIRE)
	if err != nil {
		r.noteActErr("the record's docketings could not be read: " + err.Error())
		return nil
	}
	return record.DocketingsOf(evs)
}

// standingDocketings is each docketing standing before the bench — unruled, and ended by no concession on its
// gap — on gapID, or on every gap for "", in the order the record wrote them.
func (r *runner) standingDocketings(gapID string) []*record.Docketing {
	var out []*record.Docketing
	for _, d := range r.docketings() {
		if d.Standing() && (gapID == "" || d.GapID == gapID) {
			out = append(out, d)
		}
	}
	return out
}

// answeredSincePlan reports whether the latest docketing on gapID stood when the latest chair plan was
// read and has since been answered, so the bench the plan convened on the gap has nothing on it to rule:
// ended with no ruling, by a party's concession or an amend of the gap (record.Docketing: neither standing
// nor ruled); or, at the terminal sitting, ruled — the bench's docket sitting of the plan's own epoch ruled
// it and left the gap open (a remand, a ruling on a grade), or the terminal sitting's own pass over every
// standing docketing did. A docket sitting is the plan's one sitting on the gap, so a docketing it finds
// ruled is one the plan convened it on twice. One that ended or was ruled before the plan is one the plan
// should not have convened the bench on.
func (r *runner) answeredSincePlan(gapID string) bool {
	var last *record.Docketing
	for _, d := range r.docketings() {
		if d.GapID == gapID {
			last = d
		}
	}
	r.mu.Lock()
	stood, terminal := last != nil && r.standingAtPlan[last.ID], r.benchOccasion == "terminal"
	r.mu.Unlock()
	return stood && !last.Standing() && (!last.Ruled() || terminal)
}

// docketingWords is each docketing on gapID as the failure quotes it: its cause, whether the latest chair
// plan found it standing, how it ended, and the occasion of the bench's sitting now.
func (r *runner) docketingWords(gapID string) string {
	r.mu.Lock()
	at, occasion := r.standingAtPlan, r.benchOccasion
	r.mu.Unlock()
	// The occasion of the bench's sitting that ruled each docketing: its latest register before the ruling.
	ruledIn, sat := map[string]string{}, ""
	if b, ok := r.board(); ok {
		for _, e := range b.Events {
			if g := e.GetRegister(); g != nil && e.GetSeatId() == "judge" {
				sat = recordpb.Word(g.GetOccasion())
			}
			if m := e.GetMotionRule(); m != nil {
				ruledIn[m.GetDocket().GetDocketingId()] = sat
			}
		}
	}
	var out []string
	for _, d := range r.docketings() {
		if d.GapID == gapID {
			out = append(out, fmt.Sprintf("%s at %s, standing at the plan %t, ruled %q in the %q sitting, standing now %t", d.ID, recordpb.Word(d.Cause), at[d.ID], d.Word(), ruledIn[d.ID], d.Standing()))
		}
	}
	return fmt.Sprintf("in the %s sitting, its docketings %v", occasion, out)
}

// standingOn is the ids of what holds gapID for the bench: each docketing standing on it, and each
// proposal on it that awaits its minter's window or its docketing.
func (r *runner) standingOn(gapID string) []string {
	var ids []string
	for _, d := range r.standingDocketings(gapID) {
		ids = append(ids, d.ID)
	}
	return append(ids, r.standingProposals(gapID)...)
}

// beforeTheBench reports whether anything holds gapID for the bench (standingOn).
func (r *runner) beforeTheBench(gapID string) bool { return len(r.standingOn(gapID)) > 0 }

// docketAnswer is the bench's answer to docketing id, for the outcome its scenario wants (want), with
// the ruling's own flags in extra. It reports whether the answer is a remand.
//
//   - want "remanded": --remand, with extra's --direction; a docketing at grade movement takes no remand,
//     and is answered as below;
//   - at grade movement: --keep or --restore, on a coin;
//   - otherwise a side of the pair: on a held proposal, the filer's where the proposal is a close or the
//     gap's scenario is a dispute red loses the argument on to blue (dirDisputeWon), the other side
//     otherwise; at impasse, red's where want is `repaired`, blue's otherwise. A side that stated
//     nothing is not named: the other side is.
//
// --final and --reopens-on stay on an answer that closes the gap by its own word (AnswerWord), and leave
// every other; an answer that closes the gap with neither in extra states --final.
//
// unstated is the side the draw first named where that side stated nothing, "" otherwise: the caller
// answers for it first, and the record refuses it naming the missing statement (refuseUnstated).
func (r *runner) docketAnswer(id, want string, extra []string) (answer []string, remand bool, unstated recordpb.SidedWith) {
	p, found, err := record.PositionsOf(r.run(), id)
	switch {
	case err != nil:
		r.noteActErr("docketing " + id + "'s positions could not be read: " + err.Error())
		return nil, false, 0
	case !found:
		r.noteActErr("docketing " + id + " is not on the record")
		return nil, false, 0
	}
	if r.playsParty(p.GapID) {
		r.noteActErr("the bench drew its answer to docketing " + id + " on " + p.GapID + ", a play's gap, which its play alone rules")
		return nil, false, 0
	}
	gradeMovement := p.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT
	if want == "remanded" && !gradeMovement {
		return append([]string{"--remand"}, extra...), true, 0
	}
	closes := false
	switch {
	case gradeMovement:
		answer = []string{"--keep"}
		if r.coin(50) {
			answer = []string{"--restore"}
		}
	default:
		other := func(s recordpb.SidedWith) recordpb.SidedWith {
			if s == p.Pair[0] {
				return p.Pair[1]
			}
			return p.Pair[0]
		}
		var side recordpb.SidedWith
		switch {
		case p.HeldSide() != 0:
			// A CLOSE IS THE FILER'S MOST OFTEN, and on a coin the other side's: the raiser's text.
			side = p.HeldSide()
			_, isClose := p.Act.(*recordpb.Close)
			if (!isClose && r.scenarioOf(p.GapID) != dirDisputeWon) || (isClose && r.coin(30)) {
				side = other(side)
			}
		case want == "repaired":
			side = p.Pair[0]
		default:
			side = p.Pair[1]
		}
		if !p.Stated(side) {
			unstated, side = side, other(side)
		}
		answer = []string{"--for-" + recordpb.Word(side)}
		closes = p.AnswerWord(side) != nil
	}
	reopens := false
	for i := 0; i < len(extra); i++ {
		switch extra[i] {
		case "--final":
			if closes {
				answer, reopens = append(answer, extra[i]), true
			}
		case "--reopens-on", "--direction":
			if closes && extra[i] == "--reopens-on" {
				answer, reopens = append(answer, extra[i], extra[i+1]), true
			}
			i++
		default:
			answer = append(answer, extra[i])
		}
	}
	if closes && !reopens {
		answer = append(answer, "--final")
	}
	return answer, false, unstated
}

// sitsAfterRuling is the drive's read of who sits after a bench ruling in the sitting it holds now
// (record.lensSitsAfter, record.partiesSitAfter): no lens at the terminal sitting or the assembly, nor
// where the next epoch is the run's final one; and the gap's author — blue, for every gap the drive
// mints — not where the next epoch holds it to its closings.
func (r *runner) sitsAfterRuling() (lens, parties bool) {
	r.mu.Lock()
	occasion, epoch, limit := r.benchOccasion, r.planEpoch, r.planLimit
	r.mu.Unlock()
	lens = occasion != "terminal" && occasion != "assemble" && !closingsOnlyAt(epoch+1, limit, "lens")
	return lens, lens && !closingsOnlyAt(epoch+1, limit, "blue")
}

// remandWithNoPartiesAfterRefused drives the bench's remand of each docketing in ds where the gap's
// parties do not both sit after the ruling, and holds the tool to refusing it as a conflict that names
// the gap and says a remand's exchange cannot be had (remand_no_parties_after_refused).
func (r *runner) remandWithNoPartiesAfterRefused(seatID, gapID string, ds []*record.Docketing) {
	for _, d := range ds {
		if d.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
			continue
		}
		out, err := r.exec("motion", "docket", "rule", "--seat-id", seatID, "--id", d.ID,
			"--remand", "--direction", "fuzz: a remand no plan follows",
			"--principle", "correctness", "--tension", "cost", "--review-flag", "none: driven to be refused",
			"--settled", settledByFuzzBench, "--reason", "fuzz: a remand where the parties do not sit after", "--json")
		env, ok := refusalEnvelopeIn(out)
		switch {
		case err == nil:
			r.noteActErr(fmt.Sprintf("the bench's remand of docketing %s on gap %s, where its parties do not both sit after the ruling, was admitted: %s", d.ID, gapID, firstLine(out)))
		case !ok || env.Code != string(feov.Conflict) || !strings.Contains(env.Error, gapID) || !strings.Contains(env.Error, "a remand grants one more exchange"):
			r.noteActErr(fmt.Sprintf("the bench's remand of docketing %s on gap %s, where its parties do not both sit after the ruling, was refused without naming why: %s", d.ID, gapID, firstLine(out)))
		default:
			r.countGate("remand_no_parties_after_refused")
		}
	}
}

// refuseUnstated is the bench answering docketing id for side, which stated nothing, with the rest of
// its ruling in common: the record refuses it naming the missing statement, and the sweep counts the
// refusal by the docketing's cause and the side (unstated_side_refused).
func (r *runner) refuseUnstated(id string, side recordpb.SidedWith, common []string) {
	cause := ""
	for _, d := range r.docketings() {
		if d.ID == id {
			cause = recordpb.Word(d.Cause)
		}
	}
	before := r.actErr
	r.refuse(feov.Validation, append(slices.Clone(common), "--for-"+recordpb.Word(side), "--final")...)
	if r.actErr == before {
		r.countGate("unstated_side_refused:" + cause + ":" + recordpb.Word(side))
	}
}

// benchRules admits the bench's answer args. An answer for the side whose text the tool applies —
// --for-raiser — is refused where an earlier ruling's applied text broke the statement, a conflict
// naming that ruling (bench_ruling_broke_refused), and where no lens sits after the ruling to audit
// the text (bench_no_lens_after_refused); the bench then answers for the other side of the pair, as
// the refusal directs. It reports whether an answer was admitted.
func (r *runner) benchRules(args []string) bool {
	out, err := r.exec(withJSON(args)...)
	if err == nil {
		return true
	}
	env, ok := refusalEnvelopeIn(out)
	at, other := -1, ""
	for i, a := range args {
		switch a {
		case "--for-raiser":
			at, other = i, "--for-author"
		}
	}
	if at < 0 || !ok {
		r.noteActErr("refused, and the drive expects it admitted: " + err.Error())
		return false
	}
	switch {
	case env.Code == string(feov.Conflict) && strings.Contains(env.Error, "a statement an earlier ruling broke cannot win"):
		r.countGate("bench_ruling_broke_refused")
	case env.Code == string(feov.Conflict) && strings.Contains(env.Error, "decided, and no later statement moves it"):
		r.countGate("overturn_refused:grades")
	case env.Code == string(feov.Conflict) && strings.Contains(env.Error, "wrote, and no later statement changes it"):
		r.countGate("overturn_refused:wording")
	case env.Code == string(feov.Conflict) && strings.Contains(env.Error, "no lens sits after this ruling"):
		if lens, _ := r.sitsAfterRuling(); lens {
			r.noteActErr("the bench's --for-raiser was refused for want of a lens after the ruling, where the drive reads one sitting after it: " + firstLine(env.Error))
			return false
		}
		r.countGate("bench_no_lens_after_refused")
	case env.Code == string(feov.Validation) || env.Code == string(feov.Conflict):
		// THE RAISER'S TEXT THE RECORD WILL NOT APPLY AS IT STANDS — a retire of a citation a computation still
		// applies, say — is refused like any act of that text: the bench answers the other side.
		noteEither(args, "the bench's answer applying the raiser's text the record refuses as it stands", false)
		r.countGate("bench_text_refused")
	default:
		r.noteActErr("refused, and the drive expects it admitted: " + err.Error())
		return false
	}
	swapped := slices.Clone(args)
	swapped[at] = other
	_, serr := r.exec(withJSON(swapped)...)
	if serr == nil {
		return true
	}
	r.noteActErr("refused, and the drive expects it admitted: " + serr.Error())
	return false
}

// exchangeOn is one counted exchange on the gaps the chair's plan engages blue on: the chair plans,
// blue sits under an agent, and its sitting closes at its return with its envelope admitted — a
// stalled exchange where blue moved nothing. A proposal on a gap is refused until the gap has one.
func (r *runner) exchangeOn(t *testing.T) {
	t.Helper()
	r.chairPlans(t)
	underAgent := r.openUnderAgent
	r.openUnderAgent = true
	r.dispatchSits("blue", "blue-respond")
	r.openUnderAgent = underAgent
	// Blue's sitting ends admitted only with the question split and each part covered: each is a
	// blocking item on blue-respond's list.
	r.splitQuestion("blue-respond")
	r.coverQuestionParts("blue-respond")
	r.dispatchReturns("blue-respond", r.envelopeEnds("blue-respond"))
}

// exchanged reports whether gapID has had a counted exchange, as the record folds it under the run's
// terms: a proposal on it is refused until it has.
func (r *runner) exchanged(gapID string) bool {
	p, err := record.RunParams(r.run())
	if err != nil {
		return false
	}
	xs, err := record.Exchanges(r.run(), p)
	if err != nil {
		return false
	}
	return xs[gapID] != nil && xs[gapID].Exchanges >= 1
}

// partiesClose is a docketed gap's parties filing their closings on it, which the bench's docket
// sitting waits for: the chair plans, the gap's lens and blue each sit and file theirs, leaving the
// proposal standing, and the chair plans the sitting that convenes the bench.
func (r *runner) partiesClose(t *testing.T, lens string) {
	t.Helper()
	r.chairPlans(t)
	for _, p := range []struct{ role, seat string }{{"lens", lens}, {"blue", "blue-respond"}} {
		r.dispatchSits(p.role, p.seat)
		r.fileClosings(p.seat)
		r.dispatchReturns(p.seat, false)
	}
	r.chairPlans(t)
}

// chairPlans is the chair's sitting that asks the dispatch for the plan and returns.
func (r *runner) chairPlans(t *testing.T) {
	t.Helper()
	r.dispatchSits("chair", "red-chair")
	r.mustExec(t, "--json", "dispatch", "next", "--seat-id", "red-chair")
	r.dispatchReturns("red-chair", false)
}

// mustExec is exec failing the test on a refusal.
func (r *runner) mustExec(t *testing.T, args ...string) string {
	t.Helper()
	out, err := r.exec(args...)
	if err != nil {
		t.Fatalf("%v: %v\n%s", args, err, out)
	}
	return out
}

// THE BENCH THE PLAN CONVENED FINDS NOTHING TO RULE ON AN OPEN GAP only where its docketing was answered
// since that plan. A ruling on a grade leaves the gap open: the terminal sitting, whose plan is the stop
// epoch's, may find it ruled by that epoch's docket sitting, and a docket sitting may not. A docketing
// ruled before the plan, and a gap nothing ever docketed, answer for neither.
func TestTheBenchConvenedOnNothingIsADefect(t *testing.T) {
	r, lens, gapID := proposalRun(t, dirCounter)
	const fault = "the bench sat on open gap "
	sits := func(occasion string, atPlan ...string) string {
		r.benchOccasion, r.standingAtPlan = occasion, map[string]bool{}
		for _, id := range atPlan {
			r.standingAtPlan[id] = true
		}
		r.benchDisposes("judge", gapID, "not_a_defect", "--reason", "fuzz: nothing stands", "--final")
		got := r.actErr
		r.actErr, r.laterActErrs = "", nil
		return got
	}
	for _, occasion := range []string{"docket", "terminal"} {
		if got := sits(occasion); !strings.HasPrefix(got, fault+gapID) {
			t.Errorf("a %s sitting on a gap nothing docketed says %q", occasion, got)
		}
	}
	d := r.docketProposal(t, lens, "regrade", gapID)
	r.partiesClose(t, lens)
	r.dispatchSits("bench", "judge", "docket")
	if got := sits("docket", d.ID); got != "" || len(r.standingDocketings(gapID)) > 0 || !r.openOnRecord(gapID) {
		t.Fatalf("the bench's ruling on the regrade: %q, standing %v, open %t", got, r.standingDocketings(gapID), r.openOnRecord(gapID))
	}
	if r.closingDocketEnded([]string{"--id", gapID}) {
		t.Error("a docketing the bench ruled reads as ended by a concession")
	}
	for _, c := range []struct {
		name, occasion string
		atPlan         []string
		fault          bool
	}{
		{"the terminal sitting, ruled since the plan", "terminal", []string{d.ID}, false},
		{"the terminal sitting, ruled before the plan", "terminal", nil, true},
		{"the terminal sitting, another docketing standing at the plan", "terminal", []string{"D-00000000"}, true},
		{"a docket sitting, ruled since the plan", "docket", []string{d.ID}, true},
		{"a docket sitting, ruled before the plan", "docket", nil, true},
	} {
		if got := sits(c.occasion, c.atPlan...); strings.HasPrefix(got, fault+gapID) != c.fault || (got != "") != c.fault {
			t.Errorf("%s: %q, want a fault %t", c.name, got, c.fault)
		}
	}
}
