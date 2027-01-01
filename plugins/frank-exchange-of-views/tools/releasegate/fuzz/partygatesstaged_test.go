package fuzz

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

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
// the unread citation, its sitting's own duty, names the first. The oracle then names the second alone, the
// tool engages blue on the second alone as its close is let through, and the oracle names nothing after.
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

	const oracle = "oracle:late_gap_waited_epoch"
	r.blueSits()
	r.fixFailed("blue-respond")
	if r.actErr != "" {
		t.Fatalf("blue's retire of %s, naming %s: %s", cite, acted, r.actErr)
	}
	if n, named := r.partyTally()[oracle], r.partyNamed[oracle]; n != 1 || !strings.HasPrefix(named, waits+",") {
		t.Errorf("the oracle counts %d late gap(s) and names %q, want %s alone", n, named, waits)
	}
	read, err := record.ReadAtClose(r.run(), "blue-respond")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(read.Engage, []string{waits}) {
		t.Fatalf("the tool engages blue's next sitting on %v at its close, want %s alone: blue's retire of %s names %s", read.Engage, waits, cite, acted)
	}
	if n := r.partyTally()[oracle]; n != 0 || r.actErr != "" {
		t.Errorf("the oracle counts %d late gap(s) once blue is engaged on %s, want none: %q (%s)", n, waits, r.partyNamed[oracle], r.actErr)
	}
}

// A CHANGE UNDER NO GAP'S NAME RELEASES NO REMAND'S AUTHOR, WHERE BLUE IS HELD OUT TOO. Blue's cut takes the remanded gap's marker and names no gap, and its sitting fails:
// its remand item admits no envelope before it acts on the gap. The next epoch holds blue out and readies the
// raiser for the cut. The plan lists no remand as owed there, and the oracle counts nothing; over a plan
// that does list it, the oracle counts one and says what it saw.
func TestAHeldOutPlanListsNoRemandThatWaitsOnBlue(t *testing.T) {
	r, _, lens := placeRun(t)
	if err := writeSetup(filepath.Join(r.runDir, "inputs", "run-config.json"), fuzzRunConfig(3, 1, 2, 6)); err != nil {
		t.Fatal(err)
	}
	plans := func(epoch int) map[string]any {
		t.Helper()
		r.dispatchSits("chair", "red-chair")
		plan := r.dispatchNext("red-chair")
		r.dispatchReturns("red-chair", false)
		if at, limit := planEpochs(plan); at != epoch || limit != 6 {
			t.Fatalf("the plan is epoch %d of %d, want %d of 6", at, limit, epoch)
		}
		return plan
	}
	listed := func(plan map[string]any) []any { owed, _ := plan["remand_owed"].([]any); return owed }
	r.dispatchSits("lens", lens)
	r.mustExec(t, "--json", "--seat-id", lens, "show", "report")
	g := gapIDOf(r.mustExec(t, "--json", "--seat-id", lens, "mint", "--quote", placeHeldSentence, "--class", "invalid_inference",
		"--check-kind", "document", "--check", "acc", "--problem", "fuzz problem", "--fix", dirIgnore,
		"--severity", "low", "--impact", "low", "--likelihood", "low", "--reason", "fuzz reason"))
	r.noteMint(lens, g)
	r.dispatchReturns(lens, false)
	docketAtImpasse(t, r.run(), g)
	r.partiesClose(t, lens)
	r.dispatchSits("bench", "judge", "docket")
	r.mustExec(t, "--json", "motion", "docket", "rule", "--seat-id", "judge", "--id", r.standingDocketings(g)[0].ID, "--remand",
		"--direction", "blue pursuing the stated direction", "--principle", "correctness", "--tension", "cost",
		"--review-flag", "none: forced", "--settled", settledByFuzzBench, "--reason", "fuzz: another exchange")
	r.dispatchReturns("judge", false)

	if plan := plans(4); !engages(plan, "blue-respond", g) || len(listed(plan)) != 1 {
		t.Fatalf("epoch 4 of 6 engages %v and lists %v, want blue on %s and its remand owed", plan["parties"], listed(plan), g)
	}
	r.blueSits()
	r.mustExec(t, "--json", "--seat-id", "blue-respond", "edit", "--quote", placeHeldSentence, "--new", "", "--reason", "fuzz: cut, naming no gap")
	r.dispatchReturns("blue-respond", false)

	plan := plans(5)
	if !holdsBlueOut(plan) || !engages(plan, lens, g) || engages(plan, "blue-respond", g) {
		t.Fatalf("epoch 5 of 6 engages %v, want blue held out and %s on %s for the cut", plan["parties"], lens, g)
	}
	if owed := listed(plan); len(owed) != 0 {
		t.Errorf("the plan lists %v as owed, and the exchange waits on blue, which is held out", owed)
	}
	const oracle = "oracle:turn_counted_as_answer"
	if n := r.partyTally()[oracle]; n != 0 || r.actErr != "" {
		t.Errorf("the oracle counts %d, want none: %s (%s)", n, r.partyNamed[oracle], r.actErr)
	}

	// THE SAME STREAM, ITS LAST PLAN LISTING THE REMAND.
	b, ok := r.board()
	if !ok {
		t.Fatal("the record could not be read")
	}
	evs, last := slices.Clone(b.Events), -1
	for i, e := range evs {
		if e.GetType() == recordpb.EventType_EVENT_TYPE_PLAN {
			last = i
		}
	}
	stored, _ := recordpb.BodyAs[*recordpb.Plan](evs[last])
	p, _, err := record.ReadPlan([]byte(stored.GetPrinted()))
	if err != nil {
		t.Fatal(err)
	}
	p.RemandOwed = []record.RemandOwed{{GapID: g, Direction: "blue pursuing the stated direction"}}
	listing := &record.Event{SeatId: evs[last].SeatId}
	if _, err := recordpb.SetBody(listing, &recordpb.Plan{Printed: proto.String(string(printedPlan(t, p)))}); err != nil {
		t.Fatal(err)
	}
	evs[last] = listing
	acts, changes, _ := actsOnGaps(evs, nil)
	named := ""
	got := partyStream(evs, partyRun{limit: 6, epoch: func(*record.Event) int { return 1 }, acts: acts, changes: changes, named: func(o, what string) {
		if "oracle:"+o == oracle {
			named = what
		}
	}})
	if got[oracle] != 1 || !strings.HasPrefix(named, g+",") || !strings.Contains(named, "epoch 5 of 6 (blue held out true), engaging ["+lens+"] on it and not its author blue-respond; changed by blue-respond blue_edit at ") {
		t.Errorf("over a plan listing the remand the oracle counts %d and names %q", got[oracle], named)
	}
}
