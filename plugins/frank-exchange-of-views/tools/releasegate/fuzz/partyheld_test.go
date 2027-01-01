package fuzz

import (
	"strings"
	"testing"
)

// TestAStepThatNeverRanIsNamedWithWhatHeldIt drives the recorders a play's guards and the chair's
// relayed plan call (partyHeld, partyPlanHolds) through a run of gogBenchSeed's play that never files
// blue's proposal, and reads what partyForcedErr says of it (partyNeverRan): the step, each epoch, and
// the cause, a seat the plan names among no party told from a guard of the play.
func TestAStepThatNeverRanIsNamedWithWhatHeldIt(t *testing.T) {
	plan := func(seats ...string) map[string]any {
		var parties []any
		for _, s := range seats {
			parties = append(parties, map[string]any{"seat_id": s, "gap_ids": []any{}})
		}
		return map[string]any{"parties": parties}
	}
	r := &runner{party: gogBenchSeed, planLimit: 12}
	blue := []string{"answered G", "answered G again", "proposed G"}
	// Epoch 2: blue answers the subject, which has no counted exchange yet.
	r.planEpoch, r.planThisSitting = 2, plan(partyA, "blue-respond")
	r.partyPlanHolds()
	r.partyHeld(heldByNoDocketing, "G2", "locked")
	r.partyHeld(heldByNoExchange, "G", "answered G again", "proposed G")
	r.partyOnce("answered G")
	// Epoch 3: blue answers again, the plan engaging no author on the gap on the subject.
	r.planEpoch, r.planThisSitting = 3, plan(partyA, partyB, "blue-respond")
	r.partyPlanHolds()
	r.partyHeld(heldByNoDocketing, "G2", "locked")
	r.partyHeld(heldByAuthorNotEngaged, "G2", "proposed G")
	r.partyOnce("answered G again")
	// Epoch 4: the plan names the lenses alone.
	r.planEpoch, r.planThisSitting = 4, plan(partyA, partyB)
	r.partyPlanHolds()
	r.partyHeld(heldByNoDocketing, "G2", "locked")
	// Epochs 5 and 6: the subject is before the bench, and blue's sitting says so twice in one epoch.
	for _, epoch := range []int{5, 6} {
		r.planEpoch, r.planThisSitting = epoch, plan(partyA, partyB, "blue-respond")
		r.partyPlanHolds()
		r.partyHeld(heldByTheBench, "G", blue...)
		r.partyHeld(heldByTheBench, "G", blue...)
	}
	r.partyOnce("locked")
	// A step of no play that states its steps is recorded for no seed.
	r.partyHeld(heldByTheBench, "P1", "proposed P1")

	got := partyNeverRan(partyPlays[r.party], r.partySteps, r.partyHolds)
	want := `"proposed G" (epoch 2: G has had no counted exchange; epoch 3: the plan does not engage G2's author on it; ` +
		`epoch 4: blue-respond is no party of the plan; epochs 5-6: G is before the bench)`
	if got != want {
		t.Errorf("the steps that never ran:\n got %s\nwant %s", got, want)
	}
	// The run's error carries it, after the steps the play took, and a run that counted every gate has none.
	if msg := r.partyForcedErr(map[string]int{}); !strings.HasSuffix(msg, "steps [answered G answered G again locked]; never ran: "+want) {
		t.Errorf("the forced seed's error does not end on the steps that never ran: %s", msg)
	}
	counted := map[string]int{}
	for _, k := range partyMust[gogBenchSeed] {
		counted[k] = 1
	}
	if msg := r.partyForcedErr(counted); msg != "" {
		t.Errorf("a run that counted every gate it forces fails on %q", msg)
	}

	// The plan at the run's epoch limit seats blue for its closings alone: no party's absence.
	r.planEpoch, r.planThisSitting = 12, plan("blue-respond")
	r.partyPlanHolds()
	if got := partyNeverRan(partyPlays[r.party], r.partySteps, r.partyHolds); !strings.HasSuffix(got, "epoch 12: blue-respond sits for its closings alone)") {
		t.Errorf("a sitting for closings alone is not told from a seat the plan does not name: %s", got)
	}

	// Every step run leaves nothing to name, and a step no guard or plan held says so.
	ran := map[string]bool{}
	for _, p := range partyPlays[gogBenchSeed] {
		ran[p.step] = true
	}
	if got := partyNeverRan(partyPlays[gogBenchSeed], ran, r.partyHolds); got != "" {
		t.Errorf("a play whose every step ran names %q", got)
	}
	delete(ran, "locked")
	if got, want := partyNeverRan(partyPlays[gogBenchSeed], ran, nil), `"locked" (no sitting of `+partyA+` reached it)`; got != want {
		t.Errorf("a step nothing held:\n got %s\nwant %s", got, want)
	}
	if got := partyNeverRan(nil, nil, r.partyHolds); got != "" {
		t.Errorf("a seed whose play states no steps names %q", got)
	}
}
