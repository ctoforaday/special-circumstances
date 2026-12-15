package fuzz

import (
	"fmt"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE BENCH'S RETIRE FOR THE RAISER IS THE TURN OF EVERY OTHER LENS ON THE ANCHOR (plans/findings-fold.md
// §III.B0, "Who writes --for-raiser's application"; T-B45): two lenses mint gaps about blue's citation,
// the first is docketed at impasse with a closing that retires the citation, and the bench sides with
// the raiser, which writes the retire under the bench's seat. That retire is no party's act and a
// change of the second gap's subject, so the next plan engages the second lens on its gap, the
// lens-turn oracle passes that plan, and what the plan says of the retire names the seat that wrote it.
// Seed 21 at c8b5a32e2 failed the oracle on this shape: it entered the retire under the judge, whose
// role is no author's, and found no turn.
func TestTheBenchsRetireForTheRaiserIsTheTurnOfEveryOtherLensOnTheAnchor(t *testing.T) {
	r, stageRun, lens := placeRun(t)
	other := fuzzLensSeats[1]
	r.blueSits()
	r.mustExec(t, "--seat-id", "blue-respond", "cite", "--quote", placeOwnSentence, "--url", sourceURL("/blue-shared"), "--title", sourceTitle,
		"--source-span", sourceBody("/blue-shared"), "--reason", "fuzz: the citation both gaps are about")
	r.blueReturns()
	r.chairPlans(t)
	cite := r.someCitation()
	about := []string{"--about-kind", "anchor", "--about", cite}
	mint := func(seat, class, kind, check string) string {
		r.dispatchSits("lens", seat)
		r.mustExec(t, "--json", "--seat-id", seat, "show", "report")
		g := mintOn(t, r, seat, about, class, kind, check)
		r.noteMint(seat, g)
		return g
	}
	ruled := mint(lens, "unsourced_claim", "source", "a source states the claim")
	r.dispatchReturns(lens, false)
	gap := mint(other, "false_universal", "document", "acc")
	r.dispatchReturns(other, false)

	// THE ORACLE STILL FIRES where nothing changed the subject since the second lens's mint.
	alone := map[string]any{"parties": []any{map[string]any{"seat_id": other, "gap_ids": []any{gap}}}}
	r.tallyLensTurns(alone)
	if !strings.Contains(r.actErr, "lens-turn oracle: the plan engages "+other+" on "+gap) {
		t.Fatalf("a plan engaging %s on %s before any change to its subject passes the oracle: %q", other, gap, r.actErr)
	}
	r.actErr = ""

	docketAtImpasse(t, stageRun, ruled)
	r.dispatchSits("lens", lens)
	r.mustExec(t, "--json", "--seat-id", lens, "closing", "--id", ruled, "--reason", "red's case", "--retire")
	r.dispatchReturns(lens, false)
	r.chairPlans(t)
	r.blueSits()
	r.mustExec(t, "--json", "--seat-id", "blue-respond", "closing", "--id", ruled, "--reason", "blue's case")
	r.blueReturns()
	r.chairPlans(t)
	r.dispatchOpens("judge")
	r.openUnderAgent = true
	r.sit("bench", "judge")
	r.openUnderAgent = false
	d := r.standingDocketings(ruled)
	if len(d) != 1 {
		t.Fatalf("docketings standing on %s = %d, want one", ruled, len(d))
	}
	r.mustExec(t, "--json", "motion", "docket", "rule", "--seat-id", "judge", "--id", d[0].ID, "--for-raiser", "--final",
		"--principle", "correctness", "--tension", "cost", "--review-flag", "none: forced",
		"--settled", settledByFuzzBench, "--reason", "fuzz: the raiser's retire")
	r.dispatchReturns("judge", true)
	b, ok := r.board()
	if !ok {
		t.Fatal("the record could not be read after the ruling")
	}
	retire, seat := -1, ""
	for i, e := range b.Events {
		if _, ok := recordpb.BodyAs[*recordpb.Retire](e); ok {
			retire, seat = i, e.GetSeatId()
		}
	}
	if retire < 0 || seat != "judge" {
		t.Fatalf("the ruling for the raiser wrote no retire under the bench's seat: event %d by %q", retire, seat)
	}
	if r.openOnRecord(ruled) {
		t.Fatalf("%s stands open after the ruling applied its raiser's retire", ruled)
	}

	r.dispatchSits("chair", "red-chair")
	plan := r.dispatchNext("red-chair")
	r.dispatchReturns("red-chair", false)
	if !engages(plan, other, gap) {
		t.Fatalf("the plan after the bench's retire of %s does not engage %s on %s, which is about it: %v", cite, other, gap, plan["parties"])
	}
	r.tallyLensTurns(plan)
	if r.actErr != "" {
		t.Errorf("the oracle refuses the plan engaging %s on %s after the bench's retire: %s", other, gap, r.actErr)
	}
	w, err := record.WorkOfSeat(r.run(), "lens", other)
	if err != nil {
		t.Fatal(err)
	}
	said := fmt.Sprintf("%+v", w)
	if want := "judge retired " + cite; !strings.Contains(said, want) {
		t.Errorf("%s's work list does not name the bench's act as %q: %s", other, want, said)
	}
	if strings.Contains(said, "blue retired "+cite) || strings.Contains(said, "blue's retire of "+cite) {
		t.Errorf("%s's work list names the bench's retire of %s as blue's: %s", other, cite, said)
	}
}
