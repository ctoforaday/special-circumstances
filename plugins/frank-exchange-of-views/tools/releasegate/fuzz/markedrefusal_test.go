package fuzz

import (
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
)

// A RUN THAT HAS SEEN NO BACKING READING OF A MARKED SENTENCE REFUSED DRAWS ONE: the marked sentence
// where the report holds it, and none once the refusal is seen, where nothing is marked, or where a
// forced drive reserves it.
func TestARunOwesTheMarkedSentenceRefusalUntilItSeesIt(t *testing.T) {
	plain, cited := foundSourceSentences[0], foundSourceSentences[1]
	mark := anchor.Token("C-00000001")
	marked := "# R\n\n" + plain + " " + cited[:len(cited)-1] + mark + ".\n"
	r := &runner{rng: newLockedRand(1)}
	if q := r.markedRefusalQuote(marked); q != cited {
		t.Errorf("with the refusal owed the draw reads %q, want the marked %q", q, cited)
	}
	if q := r.markedRefusalQuote("# R\n\n" + plain + " " + cited + "\n"); q != "" {
		t.Errorf("with nothing marked the draw reads %q, want none", q)
	}
	r.forceScreenUnsound, r.limitDebtCite, r.limitDebtSentenceCited = true, "C-00000001", cited
	if q := r.markedRefusalQuote(marked); q != "" {
		t.Errorf("the draw reads %q, a forced drive's own sentence", q)
	}
	r = &runner{rng: newLockedRand(1), markedSentenceRefused: 1}
	if q := r.markedRefusalQuote(marked); q != "" {
		t.Errorf("with the refusal seen the draw reads %q, want none", q)
	}
}

// THE DRIVE'S OWN READING REACHES THE REFUSAL, over the built binary: blue's citation marks one of the two
// sentences, the first backing reading is refused on it, and the next reads the unmarked one. A reading
// naming no bridge is refused for that and spends nothing.
func TestTheFirstBackingReadingMeetsTheMarkedSentence(t *testing.T) {
	r := stagedRunner(t)
	if err := r.stagePart(lanePartText("blue-lane-1") + "\n" + lanePartText("blue-lane-2") + "\n" + lanePartText("blue-lane-3")); err != nil {
		t.Fatalf("record the lanes' parts: %v", err)
	}
	const blue, lens = "blue-respond", "red-lens-logic"
	r.sit("blue", blue)
	r.citeAs(t, blue, "§ fuzz sentence", "/marked-refusal")
	r.sit("lens", lens)
	r.readFoundSource(lens, "supports_with_bridge", true, true, plainAxes)
	if r.markedSentenceRefused != 0 || r.bridgesRefused != 1 || r.actErr != "" {
		t.Fatalf("a reading naming no bridge: %d marked refusal(s), %d bridge refusal(s) (%s)", r.markedSentenceRefused, r.bridgesRefused, r.actErr)
	}
	for range 2 {
		r.readFoundSource(lens, "supports", false, true, plainAxes)
	}
	if r.markedSentenceRefused != 1 || r.actErr != "" {
		t.Errorf("two backing readings met %d marked refusal(s), want the first alone (%s)", r.markedSentenceRefused, r.actErr)
	}
}
