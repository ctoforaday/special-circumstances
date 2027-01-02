package fuzz

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// A DRAWN EDIT OF BLUE'S LANDS OUTSIDE THE PLAY'S SECTION, AND THE PLAY REACHES EVERY GATE IT FORCES
// WHATEVER THE DRAW GIVES ITS SEATS (run 53187379401, seed 33; #2057, seed 31). Each of these plays seats
// blue by a gap about its section (key E), and a change inside that section naming no gap is the turn of
// the gap's raiser: under the sweep's k 1 the next plan readies that lens alone on the gap, and blue sits
// in that epoch only where a drawn gap seats it. The parts after the first lane's read under the last
// heading before them, so the play's section ends at a heading of its own.
//
// Every sitting of blue's here edits both of the sentences the drawn drives do. With no other draw, the
// play alone seats blue and keeps its lenses; the drawn work of #2057's run, as its failing steps imply
// it, is a gap that seats blue in the proposals' window and no later, and lenses that do not retire.
func TestADrawnEditLeavesThePlaysSectionAlone(t *testing.T) {
	for name, c := range map[string]struct {
		seed  int64
		drawn bool
	}{
		"the bench's amend, no other draw":    {gogBenchSeed, false},
		"the docketed takes, no other draw":   {partyProposalSeed, false},
		"the docketed takes, with drawn work": {partyProposalSeed, true},
	} {
		t.Run(name, func(t *testing.T) {
			r := stagePlay(t, c.seed)
			r.drawn = c.drawn
			for range 9 {
				if r.partyForcedErr(r.docketTally()) == "" {
					break
				}
				r.epoch(t)
			}
			b, ok := r.board()
			if !ok {
				t.Fatal("the record could not be read")
			}
			edits := 0
			for _, e := range b.Events {
				edit, ok := recordpb.BodyAs[*recordpb.BlueEdit](e)
				if !ok || edit.GetText() != drawnEdit {
					continue
				}
				edits++
				if slices.Contains(edit.GetReopened(), r.partyID("E")) {
					t.Errorf("the drawn edit of %q changed what the play's gap E (%s) is about", edit.GetOld(), r.partyID("E"))
				}
			}
			if edits == 0 || r.partyID("E") == "" {
				t.Errorf("%d drawn edit(s) landed and the play's gap E is %q: nothing here is about one beside the other", edits, r.partyID("E"))
			}
			if msg := r.partyForcedErr(r.docketTally()); msg != "" {
				t.Error(msg)
			}
			if never := partyNeverRan(partyPlays[c.seed], r.partySteps, r.partyHolds); never != "" {
				t.Errorf("the play states steps it never ran: %s", never)
			}
		})
	}
}

// THE TAKE OF THE RAISER'S TEXT NAMES WHAT HELD IT (#2057): the run ended with no "took P4" among its
// steps and nothing saying which of blue's sittings lacked what. Here P4's raiser states no text in the
// proposal's window, so the docketing holds nothing for blue to take.
func TestATakeWithNoStatementIsNamed(t *testing.T) {
	r := stagePlay(t, partyProposalSeed)
	r.noText = "P4"
	for range 5 {
		r.epoch(t)
	}
	if r.partyDid("took P4") {
		t.Fatal("blue took a statement P4's raiser never made")
	}
	msg := r.partyForcedErr(r.docketTally())
	want := `"took P4" (epoch 1: blue-respond is no party of the plan; epochs 2-4: no docketing stands on P4; epoch 5: P4 is docketed and its raiser states no text)`
	if !strings.Contains(msg, want) {
		t.Errorf("the forced seed's error:\n got %s\nwant it to hold %s", msg, want)
	}
}

// drawnEdit is the reason of the edits a stagedPlay makes as the drawn drives do.
const drawnEdit = "fuzz: a drawn edit, answering no gap"

// stagedPlay is a party seed's play run epoch by epoch with no draw but what it states.
type stagedPlay struct {
	*runner
	// drawn is whether the lenses hold drawn work: a gap raised in the second epoch that blue answers at
	// each sitting it is engaged on it, and for the play's two lenses a gap raised and closed in each.
	drawn  bool
	gap    string // the drawn gap
	noText string // the key of the play's gap whose raiser states no text, "" for none
	// moves is the epoch the drawn gap's raiser regrades it in, far enough that it takes the board past the
	// threshold with what the play moved; 0 for none. The bench of such a run rules its docket as the sweep's
	// does (benchRulesDocket), the drawn gap's answer drawn.
	moves int
}

// stagePlay is a party seed's run as its base phase leaves it: the three lanes' parts on the record, the
// first with the play's text, under the sweep's own terms.
func stagePlay(t *testing.T, seed int64) *stagedPlay {
	t.Helper()
	bin, runDir := buildBinary(t), recordtest.TmpRun(t)
	if err := writeSetup(filepath.Join(runDir, "inputs", "run-config.json"), fuzzRunConfig(3, 1, 2, record.DefaultParams.MaxEpochs)); err != nil {
		t.Fatal(err)
	}
	stageRun, err := record.NewRun(runDir)
	if err != nil {
		t.Fatal(err)
	}
	cast, lanes := record.CastFor(3)
	if _, err := record.Append(record.Identity{Run: stageRun, SeatID: record.HarnessSeat}, &recordpb.Cast{SeatIds: cast, LaneSeatIds: lanes}); err != nil {
		t.Fatal(err)
	}
	recordtest.SettleQuestion(t, stageRun.Dir()) // the question is not this fixture's subject
	r := newRunner(bin, runDir, newLockedRand(7))
	r.party = seed
	r.openUnderAgent = true
	r.forceVerified = true // no draw leaves a sitting open or tries to end one early
	for _, lane := range lanes {
		part := lanePartText(lane)
		if lane == seatclass.LaneSeatPrefix+"1" {
			part += r.partyText()
		}
		r.register(seatclass.Lane.Role, lane)
		r.writePart(lane, part)
		r.mustExec(t, "ingest", "--seat-id", lane)
	}
	r.register("blue", "blue-synthesize")
	return &stagedPlay{runner: r}
}

// epoch is one epoch of the play: the chair plans, and each seat the plan names that has a part in it sits
// in the engine's order: a lens with none never sits here.
func (r *stagedPlay) epoch(t *testing.T) {
	t.Helper()
	r.dispatchSits("chair", "red-chair")
	plan := r.dispatchNext("red-chair")
	r.mu.Lock()
	r.planThisSitting = plan
	r.planEpoch, r.planLimit = planEpochs(plan)
	r.mu.Unlock()
	r.partyPlanHolds()
	r.tallyTrifleRoutes(plan)
	r.dispatchReturns("red-chair", true)
	lenses := []string{partyA, partyB}
	if r.drawn {
		lenses = append(lenses, fuzzLensSeats[0])
	}
	for _, seat := range lenses {
		if r.planReadies(seat) {
			r.lensSits(t, seat)
		}
	}
	if r.planReadies("blue-respond") {
		r.blueSitsOnce(t)
	}
	if r.planReadies("judge") {
		r.dispatchSits("bench", "judge", "docket")
		if r.moves != 0 {
			r.benchRulesDocket("judge")
		} else {
			for _, id := range r.engaged("judge") {
				if !r.playsParty(id) {
					r.benchDisposes("judge", id, "not_a_defect", "--reason", "fuzz: the drawn gap is settled")
					continue
				}
				r.partyBench("judge", id)
			}
		}
		r.dispatchReturns("judge", r.envelopeEnds("judge"))
	}
	if r.actErr != "" {
		t.Fatalf("epoch %d: %s", r.planEpoch, r.actErr)
	}
}

// lensSits is a lens's sitting: its part in the play and its closings, and the drawn work it holds.
func (r *stagedPlay) lensSits(t *testing.T, seat string) {
	t.Helper()
	r.dispatchSits("lens", seat)
	r.mustExec(t, "--json", "--seat-id", seat, "show", "report")
	r.partyLens(seat)
	if id := r.partyID(r.noText); id != "" && seat == r.minterOf(id) && r.closingOwed(seat, id) {
		r.mustExec(t, "--json", "--seat-id", seat, "closing", "--id", id, "--no-text", "--reason", "fuzz: no text is stated")
	}
	r.fileClosings(seat)
	r.partyTakes(seat)
	raises := func(sentence string) string {
		return mintOn(t, r.runner, seat, []string{"--quote", sentence}, "unclassified", "document", "acc")
	}
	switch {
	case !r.drawn:
	case seat != fuzzLensSeats[0]:
		r.mustExec(t, "--json", "close", "--seat-id", seat, "--id", raises("A § fuzz sentence to anchor findings."), "--as", "moot", "--reason", "fuzz: the lens takes its gap back",
			"--verified-by", seat, "--verified-with", "fuzz", "--verified-against", "rec")
	case r.planEpoch == 2:
		r.gap = raises("The sample closed with costs rising steeply.")
	case r.planEpoch == r.moves && r.openOnRecord(r.gap):
		r.mustExec(t, "--json", "regrade", "--seat-id", seat, "--id", r.gap, "--severity", "low", "--likelihood", "low", "--impact", "low", "--reason", "fuzz: the drawn gap's grades moved")
	}
	r.dispatchReturns(seat, r.envelopeEnds(seat))
}

// blueSitsOnce is blue's sitting: its closings, its part in the play, its answer to the drawn gap, and
// an edit of each sentence the drawn drives edit.
func (r *stagedPlay) blueSitsOnce(t *testing.T) {
	t.Helper()
	const seat = "blue-respond"
	r.dispatchSits("blue", seat)
	r.fileClosings(seat)
	r.partyBlue(seat)
	swaps := func(answers, one, other string) {
		if !r.partyEdit(seat, answers, one, other) && !r.partyEdit(seat, answers, other, one) {
			t.Fatalf("epoch %d: the report holds neither %q nor %q", r.planEpoch, one, other)
		}
	}
	if r.gap != "" && r.openOnRecord(r.gap) && slices.Contains(r.engaged(seat), r.gap) {
		swaps(r.gap, "costs rising steeply", "costs climbing steeply")
	}
	for _, pair := range [][2]string{{"rising over time", "climbing sharply"}, {"Across the sampled corpus", "In the whole sampled corpus"}} {
		cur, err := record.RenderRun(r.run())
		if err != nil {
			t.Fatal(err)
		}
		old, now := pair[0], pair[1]
		if !strings.Contains(cur, old) {
			old, now = now, old
		}
		r.mustExec(t, "--json", "edit", "--seat-id", seat, "--quote", old, "--new", now, "--reason", drawnEdit)
	}
	r.answerRemands(seat)
	r.dispatchReturns(seat, r.envelopeEnds(seat))
}
