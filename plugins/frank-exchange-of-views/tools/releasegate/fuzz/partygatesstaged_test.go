package fuzz

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// A RULING THAT APPLIES A STATEMENT ITS SUBJECT CARRIES ALREADY WRITES NOTHING ON IT, AND ENDS WHAT STANDS
// THERE ALL THE SAME (ruled by gblock 2026-12-09). The author takes the raiser's wording for its gap; the
// gap on it comes before the bench again, its raiser states the same wording, and the bench rules for it.
// The record writes the ruling and no amend, and the docketing on the author's gap ends with no ruling of
// its own. Seed 29 of PR #2080's sweep counted that docketing as standing at the run's end, and every
// ruling after it as one off the docket's first: the oracle ended it at a bench's amend alone.
func TestAnApplicationThatWritesNothingEndsItsSubjectsDocketing(t *testing.T) {
	r, author, g := proposalRun(t, dirDisputeLost)
	raiser, g2 := docketedGapOnGap(t, r, author, g)
	states := func() {
		r.dispatchSits("lens", raiser)
		r.mustExec(t, append([]string{"--json", "--seat-id", raiser, "closing", "--id", g2, "--reason", "fuzz: closing"}, gogStatements[1]...)...)
		r.dispatchReturns(raiser, false)
	}
	states()
	r.dispatchSits("lens", author)
	r.mustExec(t, "--json", "--seat-id", author, "amend", "--accept", g2, "--reason", "fuzz: taken")
	r.dispatchReturns(author, false)
	docketAtImpasse(t, r.run(), g2)
	docketAtImpasse(t, r.run(), g)
	states()
	for _, p := range []struct{ role, seat string }{{"lens", author}, {"blue", "blue-respond"}} {
		r.dispatchSits(p.role, p.seat)
		r.fileClosings(p.seat)
		r.dispatchReturns(p.seat, false)
	}
	r.chairPlans(t)
	on, under := r.standingDocketings(g2), r.standingDocketings(g)
	if len(on) != 1 || len(under) != 1 || r.actErr != "" {
		t.Fatalf("%d docketing(s) stand on %s and %d on %s, want one on each (%s)", len(on), g2, len(under), g, r.actErr)
	}
	r.dispatchSits("bench", "judge")
	r.mustExec(t, "--json", "motion", "docket", "rule", "--seat-id", "judge", "--id", on[0].ID, "--for-raiser", "--final",
		"--principle", "correctness", "--tension", "cost", "--review-flag", "none: forced",
		"--settled", settledByFuzzBench, "--reason", "fuzz: the raiser's wording")

	b, ok := r.board()
	if !ok {
		t.Fatal("the record could not be read after the ruling")
	}
	for _, e := range b.Events {
		switch e.GetType() {
		case recordpb.EventType_EVENT_TYPE_AMEND, recordpb.EventType_EVENT_TYPE_REGRADE:
			if e.GetSeatId() == "judge" {
				t.Fatalf("the ruling wrote %s, and this test is of one that writes nothing on %s", e.GetType(), g)
			}
		}
	}
	for _, d := range r.docketings() {
		if by, via := d.EndedBy(); d.ID == under[0].ID && (by != record.EndBenchApplied || via != g2) {
			t.Fatalf("%s's docketing ended by %v via %q, want the bench's application via %s", g, by, via, g2)
		}
	}
	// THE RUN'S END IS THE OUTCOME, which the record writes only over a finished debate: it is added to the
	// stream here.
	end := &record.Event{}
	if _, err := recordpb.SetBody(end, &recordpb.Outcome{}); err != nil {
		t.Fatal(err)
	}
	acts, changes, _ := actsOnGaps(b.Events, nil)
	got := partyStream(append(slices.Clone(b.Events), end), partyRun{epoch: func(*record.Event) int { return 1 }, acts: acts, changes: changes})
	if got["bench_gog:raiser"] != 1 || got["oracle:docketing_without_landing_answer"] != 0 {
		t.Errorf("the oracle counts %s's docketing standing at the end, and the application ended it: %v", g, got)
	}
}

// BLUE'S ACT NAMING A LATE GAP LEAVES IT OWED NO SITTING, ON THE RECORD AND IN THE ORACLE (ruled by gblock
// 2026-11-17). In the last epoch blue answers in, two gaps are minted after its dispatch. Blue's remedy of
// the unread citation, its sitting's own duty, names the first. The record then owes an engagement on the
// second alone, and the oracle names the second alone until blue is engaged on it, and nothing after.
func TestALateGapBlueActedOnIsNoDefectAndOneItDidNotIs(t *testing.T) {
	r, _, lens := placeRun(t)
	if err := writeSetup(filepath.Join(r.runDir, "inputs", "run-config.json"), fuzzRunConfig(3, 1, 2, 4)); err != nil {
		t.Fatal(err)
	}
	mint := func(subject ...string) string {
		g := mintOn(t, r, lens, subject, "false_universal", "document", "acc")
		r.noteMint(lens, g)
		return g
	}
	r.dispatchSits("lens", lens)
	r.mustExec(t, "--json", "--seat-id", lens, "show", "report")
	first := mint("--quote", placeHeldSentence)
	r.dispatchReturns(lens, false)
	r.blueSits()
	cite := r.citeAs(t, "blue-respond", placeOwnSentence, "/late-unread")
	r.blueReturns()

	r.dispatchSits("chair", "red-chair")
	plan := r.dispatchNext("red-chair")
	r.dispatchReturns("red-chair", false)
	if epoch, limit := planEpochs(plan); epoch != 2 || limit != 4 || !engages(plan, "blue-respond", first) {
		t.Fatalf("the plan is epoch %d of %d and engages %v, want epoch 2 of 4 engaging blue on %s", epoch, limit, plan["parties"], first)
	}
	r.dispatchSits("lens", lens)
	r.do("verify", lens).set("--anchor", cite).set("--as", "unreachable").set("--confidence", "high").
		set("--reason", "fuzz: the host did not answer").admit()
	acted := r.mintAbout(t, lens, cite)
	waits := mint("--quote", placeOwnSentence)
	r.dispatchReturns(lens, false)

	owed := func() []string {
		w, err := record.WorkOfSeat(r.run(), "blue", "blue-respond")
		if err != nil || w.Engaged == nil {
			t.Fatalf("blue's work list: %+v, %v", w.Engaged, err)
		}
		return w.Engaged.Owed
	}
	const oracle = "oracle:late_gap_waited_epoch"
	r.blueSits()
	if got := owed(); !slices.Equal(got, []string{acted, waits}) {
		t.Fatalf("blue owes an engagement on %v before it acts, want %s and %s", got, acted, waits)
	}
	r.fixFailed("blue-respond")
	if got := owed(); r.actErr != "" || !slices.Equal(got, []string{waits}) {
		t.Fatalf("blue owes an engagement on %v once its retire of %s names %s, want %s alone (%s)", got, cite, acted, waits, r.actErr)
	}
	if n, named := r.partyTally()[oracle], r.partyNamed[oracle]; n != 1 || !strings.HasPrefix(named, waits+",") {
		t.Errorf("the oracle counts %d late gap(s) and names %q, want %s alone", n, named, waits)
	}
	r.engageOwed("blue-respond")
	if n := r.partyTally()[oracle]; n != 0 || r.actErr != "" {
		t.Errorf("the oracle counts %d late gap(s) once blue is engaged on %s, want none: %q (%s)", n, waits, r.partyNamed[oracle], r.actErr)
	}
}
