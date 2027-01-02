package fuzz

import (
	"math/rand"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// everyCoinLands is a source whose every draw is 0: each coin lands, and each pick is the first.
type everyCoinLands struct{}

func (everyCoinLands) Int63() int64 { return 0 }
func (everyCoinLands) Seed(int64)   {}

// gradeWords is the bench's word on each docketing at grade movement, the play's gaps' apart from the drawn.
func gradeWords(r *stagedPlay) (play, drawn []string) {
	for _, d := range r.docketings() {
		switch {
		case d.Cause != recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT:
		case r.playsParty(d.GapID):
			play = append(play, d.Word())
		default:
			drawn = append(drawn, d.Word())
		}
	}
	return play, drawn
}

// A PLAY'S GAP DOCKETED FOR ITS GRADES IS RULED BY ITS PLAY (run 53214345944, seed 35). The play takes T below
// material and remands it; a drawn gap's movement then takes the board past the threshold, which dockets
// both for their grades, and the bench draws `grades restored` for whatever gap it draws an answer for. T,
// restored, is material again, and no plan routes the remand of a gap that is not.
func TestAPlaysMovedGradesAreNotTheDrawsToRestore(t *testing.T) {
	r := stagePlay(t, gogRemandSeed)
	r.rng = &lockedRand{r: rand.New(everyCoinLands{})}
	r.drawn, r.moves = true, 5
	for range 9 {
		if r.partyForcedErr(r.docketTally()) == "" {
			break
		}
		r.epoch(t)
	}
	play, drawn := gradeWords(r)
	if !slices.Equal(drawn, []string{"grades restored"}) || len(play) != 1 {
		t.Fatalf("the grade docketings read %q on the play's gaps and %q on the drawn gap: want one on each, the drawn one restored", play, drawn)
	}
	if play[0] != "grades kept" {
		t.Errorf("the bench ruled the play's moved grades %q", play[0])
	}
	if msg := r.partyForcedErr(r.docketTally()); msg != "" {
		t.Error(msg)
	}
}

// THE EXIT RULES A PLAY'S GAP BY ITS PLAY TOO: the sitting that answers every docketing still standing when
// the run's term ends draws the answer of a drawn gap's alone.
func TestAPlaysMovedGradesAreKeptAtTheExit(t *testing.T) {
	r := stagePlay(t, gogRemandSeed)
	r.rng = &lockedRand{r: rand.New(everyCoinLands{})}
	r.drawn, r.moves = true, 5
	for range 5 {
		r.epoch(t)
	}
	r.dispatchSits("chair", "red-chair")
	plan := r.dispatchNext("red-chair")
	r.dispatchReturns("red-chair", true)
	r.mu.Lock()
	r.planEpoch, r.planLimit = planEpochs(plan)
	r.benchOccasion = "terminal"
	r.mu.Unlock()
	r.dispatchSits("bench", "judge", "docket")
	r.ruleStandingDockets("judge")
	if r.actErr != "" {
		t.Error(r.actErr)
	}
	play, drawn := gradeWords(r)
	if !slices.Equal(play, []string{"grades kept"}) || !slices.Equal(drawn, []string{"grades restored"}) {
		t.Errorf("the exit's grade rulings read %q on the play's gaps and %q on the drawn gap: want the play's kept and the drawn one restored", play, drawn)
	}
}

// NO DRAWN FILING LANDS ON A PLAY'S GAP. T stands below material with its exchange counted and no proposal on
// it, which is the state blue's drawn escalation files on.
func TestBlueEscalatesNoPlaysGap(t *testing.T) {
	r := stagePlay(t, gogRemandSeed)
	r.partyOnce("proposed T") // the play files nothing on T, so the state stands
	r.rng = &lockedRand{r: rand.New(everyCoinLands{})}
	for range 3 {
		r.epoch(t)
	}
	id := r.partyID("T")
	w, err := record.WorkOfSeat(r.run(), "blue", "blue-respond")
	if err != nil {
		t.Fatal(err)
	}
	if !r.partyDid("lowered T") || !r.exchanged(id) || r.beforeTheBench(id) ||
		!slices.ContainsFunc(w.Open, func(g record.WorkGapJSON) bool { return g.ID == id && !g.Material }) {
		t.Fatalf("T (%s) is not open, below material, exchanged and before no bench: %s", id, r.partyForcedErr(r.docketTally()))
	}
	r.escalateTrifle("blue-respond")
	if on := r.standingProposals(id); len(on) > 0 {
		t.Errorf("blue's drawn escalation filed %s on the play's gap T", strings.Join(on, ", "))
	}
	if r.actErr != "" {
		t.Error(r.actErr)
	}
}

// draws is a source that yields each of its numbers once, as Intn(100) reads them, and 0 after.
type draws []int64

func (d *draws) Int63() int64 {
	if len(*d) == 0 {
		return 0
	}
	n := (*d)[0]
	*d = (*d)[1:]
	return n << 32
}
func (*draws) Seed(int64) {}

// NO DRAWN RULING ON A POSITION NAMES A PLAY'S GAP, which it would remand: the board holds the play's G alone,
// and the bench whose draw is to uphold the chair's position on a gap names a lens.
func TestABenchUpholdingAPositionNamesNoPlaysGap(t *testing.T) {
	r, _ := converseRun(t, redHoldsAPlaysGapAndWithholds)
	if open := r.openGaps(); !slices.Equal(open, []string{r.partyID("G")}) {
		t.Fatalf("the board holds %v open, want the play's gap G (%s) alone", open, r.partyID("G"))
	}
	r.dispatchSits("bench", "judge", "terminal")
	r.rng = &lockedRand{r: rand.New(&draws{60})} // not overruled; every later coin lands, the one on a gap with them
	r.rulePositions("judge", "terminal")
	r.dispatchReturns("judge", false)
	if r.actErr != "" {
		t.Error(r.actErr)
	}
	if r.positionsUpheldGaps != 0 || r.positionsUpheldLens != 1 {
		t.Errorf("the bench's drawn ruling named %v: %d upheld on gaps, %d on a lens; want the one on a lens", r.positionNamedGaps, r.positionsUpheldGaps, r.positionsUpheldLens)
	}
}
