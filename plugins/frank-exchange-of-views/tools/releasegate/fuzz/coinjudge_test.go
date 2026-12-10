package fuzz

import (
	"math/rand"
	"testing"
)

// THE OWNER'S COIN NEVER JUDGES THE LIMIT SEED'S COMPUTATION (coinJudgeTarget, limitArmAnchor): the
// limit run must end on that computation judged unsound, and a drawn `sound` on it ended seed 7's run
// on nothing for the screen to fail. Offered alone it draws nothing; offered beside another it is never
// drawn; with no limit seed it is drawn like any other.
func TestTheOwnersCoinNeverJudgesTheLimitComputation(t *testing.T) {
	const limit, other = "K-11111111", "K-22222222"
	r := &runner{rng: &lockedRand{r: rand.New(rand.NewSource(7))}, forceScreenUnsound: true, screenUnsoundComputation: limit}
	if a, ok := r.coinJudgeTarget([]string{limit}); ok {
		t.Fatalf("the coin drew %s with only the limit seed's computation offered", a)
	}
	for range 200 {
		if a, ok := r.coinJudgeTarget([]string{limit, other}); !ok || a != other {
			t.Fatalf("the coin drew %q (%t), want %s: the limit seed's computation is never drawn", a, ok, other)
		}
	}
	r.forceScreenUnsound = false
	seen := false
	for range 200 {
		if a, _ := r.coinJudgeTarget([]string{limit, other}); a == limit {
			seen = true
		}
	}
	if !seen {
		t.Errorf("with no limit seed the coin never drew %s, so the guard above proves nothing", limit)
	}
}
