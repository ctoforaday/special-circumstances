package record

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// A REMOVAL IS NAMED BY THE SEAT THAT RECORDED IT (seatName): the bench writes the raiser's retire or
// cut when it rules for the raiser (plans/findings-fold.md §III.B0), and that act is no party's — every
// sentence that names it names the bench, never blue. The reaching removal is still the lens's turn on
// each other gap about the anchor (T-B45): the plan engages it there, its list holds the removal, it
// owes it (lensOwesOf), the refusal that finds the anchor gone says who took it out, and a closed gap
// whose answers the bench took out says so to its lens. The gap the removal answers, G0, is closed
// `repaired` by the ruling that writes it, so G0's raiser has nothing on G0 to audit. Seed 21 at c8b5a32e2 printed the bench's
// retire as "blue's retire".
func TestABenchRemovalIsNamedByTheSeatThatRecordedIt(t *testing.T) {
	minted := func(t *testing.T) *stage {
		return newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingestCited().
			register("red-chair").dispatch(2, evLens).registerAs(evLens, "lens-mints").served(evLens, 2).
			computation("K-x", "s1").mintAbout(evLens, "G1", recordpb.CheckKind_CHECK_KIND_COMPUTATION, "K-x").
			mintAbout(evLens, "G0", recordpb.CheckKind_CHECK_KIND_DOCUMENT, "K-x").stop("lens-mints").register("red-chair").
			// the head moves past the lens's delivery, so the plan says what the lens owes (seed 21's line)
			edit("", "a", "b")
	}
	for _, c := range []struct {
		name       string
		removal    proto.Message
		took, news string // the lens's list item and what it owes
		said       string // AnchorRemoval.Said
	}{
		{"a retire", &recordpb.Retire{Claim: proto.String("the claim K-x backs"), Reason: proto.String("docket-rationale"), Anchors: []string{"K-x"}, Answers: proto.String("G0")},
			"gap G1: the bench retired K-x, which G1 is about", "the bench's retire of K-x, which G1 is about", "the bench retired it at event"},
		{"a cut", &recordpb.BlueEdit{Old: proto.String("the sentence K-x backs."), New: proto.String(""), Text: proto.String("docket-rationale"),
			EditKey: proto.String("E-bench-cut"), RemovedAnchors: []string{"K-x"}, Answers: proto.String("G0")},
			"gap G1: the bench's edit cut the sentence holding K-x, which G1 is about", "the bench's cut of K-x's sentence, which G1 is about", "the bench's edit at event"},
	} {
		t.Run(c.name, func(t *testing.T) {
			// AS `motion docket rule --for-raiser` WRITES IT: D(G0) at impasse, the bench's removal answering G0,
			// then the ruling closing G0 `repaired`, one transaction (applyText).
			ruling := &recordpb.MotionRule{Opinion: proto.String("the raiser's road"), Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{
				DocketingId: proto.String("D0"), SidedWith: recordpb.SidedWith_SIDED_WITH_RAISER.Enum(), Disposition: recordpb.Disposition_DISPOSITION_REPAIRED.Enum(),
				Final: proto.Bool(true), Principle: proto.String("p"), Tension: proto.String("t"), ReviewFlag: proto.String("none"), Settled: proto.String("s")}}}
			run := minted(t).docketMotion("red-chair", "D0", "G0").register("judge").add("judge", c.removal).add("judge", ruling).register("red-chair").seed()
			// G0 IS CLOSED BY THE RULING THAT APPLIED THE REMOVAL, so the act answering it leaves its raiser
			// nothing to audit there: no item names G0 as its subject. Reaches leaves the answered gap out on
			// that ground, not because the bench's act is blue's answer.
			fam, err := FamilyOf(run)
			if err != nil {
				t.Fatal(err)
			}
			if g0 := fam.Gap("G0"); g0 == nil || g0.Open || !g0.ClosedByBench {
				t.Fatalf("G0 after the ruling applying the bench's removal: %+v, want it closed by the bench", g0)
			}
			plan, err := PlanDispatch(run)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(gapsOf(plan, evLens), "G1") {
				t.Errorf("after the bench's removal the plan does not engage %s on G1: parties %+v, why %q", evLens, plan.Parties, plan.Why)
			}
			if why := strings.Join(plan.Why, "\n"); !strings.Contains(why, "it owes "+c.news) || strings.Contains(why, "blue's retire of K-x") || strings.Contains(why, "blue's cut of K-x") {
				t.Errorf("the plan must say %s owes %q and name no act of blue's: %s", evLens, c.news, why)
			}
			lens := sittingOfRunT(t, run, "lens", evLens)
			for _, it := range lens.Open {
				if it.Subject != nil && it.Subject.Kind == SubjectGap && it.Subject.ID == "G0" {
					t.Errorf("closed G0 carries an item for its raiser: %q", it.What)
				}
			}
			if !listsItem(lens, c.took) || !listsItem(lens, "naming gap G0 — a change to what the gap is about") || listsItem(lens, "blue retired") || listsItem(lens, "blue's edit cut") || listsItem(lens, "judge retired") || listsItem(lens, "judge's") {
				t.Errorf("the lens's list must name the bench's act as %q: %+v", c.took, lens.Open)
			}
			merged, err := MergedEvents(run)
			if err != nil {
				t.Fatal(err)
			}
			owes := lensOwesOf(merged.Events, merged.At.IDs(merged.Events), merged.At, sittingAnswersT(t, run), []blockerGap{{id: "G1", minter: evLens}}, nil)
			if !slices.Contains(owes[evLens], c.news) {
				t.Errorf("the lens owes %q, want %q", owes[evLens], c.news)
			}
			// THE BENCH'S REMOVAL ANSWERING G0 IS NO MOVEMENT ON G0: no party's act (impasse.go's Retire and
			// BlueEdit arms).
			if x, err := Exchanges(run, DefaultParams); err != nil || x["G0"] == nil || x["G0"].pending.moved {
				t.Errorf("the bench's removal answering G0 moved it: %+v (%v)", x["G0"], err)
			}
			r, found, err := AnchorRemovedAt(run, "K-x")
			if err != nil || !found || r.Seat != "judge" || !strings.HasPrefix(r.Said(), c.said) {
				t.Errorf("the removal of K-x reads %+v (found %v, %v), said %q, want it to open %q", r, found, err, r.Said(), c.said)
			}
		})
	}
	for _, c := range []struct {
		name    string
		removal proto.Message
		by      string
	}{
		{"retire", &recordpb.Retire{Claim: proto.String("the claim K-1 backs"), Reason: proto.String("docket-rationale"), Anchors: []string{"K-1"}}, "the bench's retire"},
		{"cut", &recordpb.BlueEdit{Old: proto.String("the sentence K-1 backs."), New: proto.String(""), Text: proto.String("docket-rationale"),
			EditKey: proto.String("E-bench-cut"), RemovedAnchors: []string{"K-1"}}, "the bench's cut"},
	} {
		t.Run("a closed gap's answers, by the bench's "+c.name, func(t *testing.T) {
			st := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().
				register("red-chair").dispatch(2, evLens).registerAs(evLens, "lens-mints").served(evLens, 2).mint(evLens, "G1", "high").stop("lens-mints")
			st.add("blue-respond", &recordpb.Computation{Argv: []string{"python3", "s.py"}, Basis: recordpb.Basis_BASIS_REPRODUCIBLE.Enum(), ComputationId: proto.String("K-1"),
				BundleSha: proto.String("sha-K-1"), Answers: proto.String("G1")})
			run := st.register("red-chair").dispatch(2, evLens).registerAs(evLens, "lens-closes").closeGap(evLens, "G1").stop("lens-closes").
				add("judge", c.removal).seed()
			if lens := sittingOfRunT(t, run, "lens", evLens); !listsItem(lens, "have all left the report, the last by "+c.by+" at event") {
				t.Errorf("the lens's news on closed G1 does not name the bench's %s: %+v", c.name, lens.Open)
			}
		})
	}
}
