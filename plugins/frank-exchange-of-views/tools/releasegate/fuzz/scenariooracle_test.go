package fuzz

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// scenarioFacts is what the scenario oracle reads off a run's record, per gap.
type scenarioFacts struct {
	// answered is the gaps an edit answers; disputed those a proposed regrade contests; proved those a
	// computation answers.
	answered, disputed, proved map[string]bool
	// answeredBy is the seats whose edit answered each gap: the bench's ruling for red applies red's
	// text as an edit answering the gap, which is no act of blue's.
	answeredBy map[string]map[string]bool
	// byItsAct is the gaps a fate or a question part names: the answer to a gap about an inquiry, the
	// question or a section the fates compose, which no edit answers.
	byItsAct map[string]bool
	// left is every anchor and gap marker an act took out of the report: a gap whose subject left has
	// nothing in the report an edit changes.
	left map[string]bool
}

// scenarioFactsOf folds evs into the scenario oracle's facts.
func scenarioFactsOf(evs []*record.Event) scenarioFacts {
	f := scenarioFacts{answered: map[string]bool{}, disputed: map[string]bool{}, proved: map[string]bool{},
		answeredBy: map[string]map[string]bool{}, byItsAct: map[string]bool{}, left: map[string]bool{}}
	// THE SWITCH IS ON THE BODY, not on a type string beside it. Each arm reaches straight for
	// a field, so binding the message and the type in one step removes the pair that could
	// disagree — and a proposed regrade's gap id comes off the motion's act rather than from a
	// payload key that petitions and directions also had.
	for _, e := range evs {
		body, ok := recordpb.Body(e)
		if !ok {
			continue
		}
		switch t := body.(type) {
		case *recordpb.Computation:
			if t.GetAnswers() != "" {
				f.proved[t.GetAnswers()] = true
			}
		case *recordpb.BlueEdit:
			for _, a := range t.GetRemovedAnchors() {
				f.left[a] = true
			}
			if g := t.GetAnswers(); g != "" {
				f.answered[g] = true
				if f.answeredBy[g] == nil {
					f.answeredBy[g] = map[string]bool{}
				}
				f.answeredBy[g][e.GetSeatId()] = true
			}
		case *recordpb.Inquiry:
			f.byItsAct[t.GetAnswers()] = true
		case *recordpb.QuestionPart:
			f.byItsAct[t.GetAnswers()] = true
		case *recordpb.Retire:
			for _, a := range t.GetAnchors() {
				f.left[a] = true
			}
		case *recordpb.Motion:
			if g := t.GetRegrade(); g != nil && g.GetGapId() != "" {
				f.disputed[g.GetGapId()] = true
			}
		}
	}
	return f
}

// scenarioFault is how gap g's terminal state contradicts the scenario it was minted with, "" where it
// does not: each arm is one scenario's, and each clause that excuses a gap names the record's answer to it
// (TestTheScenarioOracleFiresOnEachPlantedDefect).
func (r *runner) scenarioFault(board record.Family, f scenarioFacts, g *record.Gap) string {
	// Only gaps a responder was SHOWN can be judged: one minted in the terminal round
	// never reaches blue, so its scenario was never dispatched.
	if g == nil || g.Mint == nil || !r.presented.has(g.ID) {
		return ""
	}
	id := g.ID
	switch g.Mint.GetRequiredFix() {
	case dirIgnore:
		// BLUE'S OWN EDIT, not the bench's: a gap blue ignored reaches impasse, and the bench's ruling
		// for red applies the raiser's text as an edit answering it.
		var blue []string
		for seat := range f.answeredBy[id] {
			if seatclass.RoleOfSeat(seat) != "bench" {
				blue = append(blue, seat)
			}
		}
		if len(blue) > 0 {
			slices.Sort(blue)
			return "scenario IGNORE: " + id + " was answered by a blue_edit of " + strings.Join(blue, ", ") + ", but the scenario said blue does nothing — either a writer ignored the directive or --answers is attaching provenance nobody claimed"
		}
	case dirDisputeWon, dirDisputeLost:
		// A DISPUTE THE EXCHANGE GATE HELD TO THE END IS THE RECORD'S ANSWER, NOT A MISSING ONE: the
		// gate refuses a proposal until the gap's first counted exchange, and a lens sitting engaged on
		// the gap that no stop closes, by a seat that never sits again, holds every later blue sitting
		// uncounted (TestAProposalWaitsOnALensSittingTheRecordCannotClose). Excused only where the
		// drive's last attempt was refused by that gate.
		if !f.disputed[id] && r.heldUnexchanged(id) {
			return ""
		}
		if !f.disputed[id] {
			msg := "scenario DISPUTE: " + id + " has no dispute event — the contest the scenario specified is absent from the record"
			if why := r.disputeRefusals[id]; why != "" {
				msg += "\nthe filing was REFUSED, and this is what it said:\n  " + why
			} else {
				msg += "\nno refusal was recorded for it either, so the drive never reached `motion docket file regrade` at all"
			}
			return msg
		}
	case dirCompute, dirComputeDrifts:
		// The chain must be VISIBLE ON THE RECORD, not merely to have happened: a computation
		// answering this gap, and the gap closed only behind a reproduction that held.
		if !f.proved[id] {
			return "scenario COMPUTE: " + id + " has no computation answering it — the computation the scenario specified left no artifact red could re-run"
		}
		// A gap ONLY the bench closed is not red accepting anything: the terminal bench rules
		// a docket standing at the exit, whatever its scenario had still to show. The test is
		// red's own closing body, not ClosedByBench — that flag follows the last closing
		// event, so a ruling on a gap red had already closed would hide red's closure here.
		if r.evaluated.has(id) && !g.Open && g.Closure != nil && !r.reproduced.has(id) {
			return "scenario COMPUTE: " + id + " was CLOSED without its computation reproducing — red accepted a computation on somebody's word, which is the one thing re-running exists to prevent"
		}
	case dirApply:
		// A GAP THE BENCH CLOSED IS THE BENCH'S ANSWER: docketed, the gap is off blue's list and
		// the raiser's closing road freezes its span, so blue's apply is refused or never reached, and a
		// ruling for blue closes it with no edit (a ruling for red applies the raiser's text as an edit
		// answering it). The bench's close of a gap is that gap's answer, as COMPUTE reads it.
		// AND A SPAN THE FREEZE HOLDS IS THE RECORD'S ANSWER: the raiser's text in its closing on a docketed
		// gap holds the sentence until its ruling, and blue's edit of it is refused naming the
		// statement (record/freeze.go).
		// AND A PARTY'S ANSWER CLOSED IT where the raiser took blue's proposed close (takeProposals)
		// or conceded a docketing on it by closing (closeBeforeTheBench): the gap closes with no
		// edit of blue's.
		// AND A GAP WHOSE SUBJECT AN ACT TOOK OUT OF THE REPORT has nothing there an edit changes.
		if !f.answered[id] && !f.byItsAct[id] && !f.left[id] && !(g.Mint.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_ANCHOR && f.left[g.Mint.GetAboutRef()]) && !(g.HasClosed && g.ClosedByBench) && !r.applyHeldByFreeze(id) && !(!g.Open && r.closedByParty(board.Events, id)) {
			r.mu.Lock()
			why := cmp.Or(r.unanswered[id], "no refusal of blue's edit answering it was recorded")
			r.mu.Unlock()
			return "scenario APPLY: " + id + " has no blue_edit answering it — a repair the scenario specified left no provenance (blue's last attempt: " + why + ")"
		}
	}
	// THE TERMINAL FATE, which is the assertion the first pass was missing. Found by
	// probe: making red never close a repaired gap produced ZERO oracle failures — the
	// run simply ended CEILING with work sitting done-but-open, and nothing said so.
	// Scoped to gaps red actually sat on after blue answered: a repair landed in the
	// final round leaves the gap legitimately open, because red never sits again.
	if r.doneButOpen(id, g.Mint.GetRequiredFix(), g.Open) {
		return "scenario " + g.Mint.GetRequiredFix() + ": " + id + " is still OPEN after red sat on the repaired board — work was done and the board never recorded it as finished" + actsOn(board, id)
	}
	return ""
}
