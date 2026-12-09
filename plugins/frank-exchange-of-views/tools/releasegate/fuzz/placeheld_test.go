package fuzz

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// AN ANSWER THE FREEZE HOLDS ON THE FUZZ SENTENCE IS PLACED ON A SENTENCE NO STATEMENT HOLDS (placeHeld):
// the raiser's text on a docketed gap quotes the sentence the first "§ fuzz sentence" stands in, so a
// citation placed there is refused until the ruling, while the `source` gap blue is engaged on is marked
// on another sentence, or is about a citation that stands on another, and the record still owes blue its
// answer (seed 37 of CI run 48218955658, whose blue ended its sitting refused over such a gap with
// nothing said of the hold). A gap about an anchor has no sentence of its own to fall back on.
func TestAnOwedAnswerTheFreezeHoldsOnTheFuzzSentenceLandsElsewhere(t *testing.T) {
	for _, about := range []bool{false, true} {
		t.Run(map[bool]string{false: "marked on another sentence", true: "about a citation on another sentence"}[about], func(t *testing.T) {
			bin := buildBinary(t)
			runDir := recordtest.TmpRun(t)
			stageRun, err := record.NewRun(runDir)
			if err != nil {
				t.Fatal(err)
			}
			cast, lanes := record.CastFor(1)
			if _, err := record.Append(record.Identity{Run: stageRun, SeatID: record.HarnessSeat}, &recordpb.Cast{SeatIds: cast, LaneSeatIds: lanes}); err != nil {
				t.Fatal(err)
			}
			r := newRunner(bin, runDir, newLockedRand(7))
			r.forceVerified = true
			const held, own = "A § fuzz sentence the raiser rewrites.", "Volume recovered later in the year."
			if err := r.stagePart(held + " " + own + "\n"); err != nil {
				t.Fatalf("record the lane's part: %v", err)
			}
			r.chairPlans(t)
			subject := []string{"--quote", own}
			if about {
				// BLUE'S CITATION ON THE OTHER SENTENCE, which the gap is about.
				r.dispatchOpens("blue-respond")
				r.openUnderAgent = true
				r.sit("blue", "blue-respond")
				r.openUnderAgent = false
				r.mustExec(t, "--seat-id", "blue-respond", "cite", "--quote", own, "--url", sourceURL("/blue-shared"), "--title", sourceTitle,
					"--source-span", sourceBody("/blue-shared"), "--reason", "fuzz: the citation the gap is about")
				r.splitQuestion("blue-respond")
				r.coverQuestionParts("blue-respond")
				r.dispatchReturns("blue-respond", r.envelopeEnds("blue-respond"))
				subject = []string{"--about-kind", "anchor", "--about", r.someCitation()}
				r.chairPlans(t)
			}
			lens := fuzzLensSeats[0]
			r.dispatchSits("lens", lens)
			r.mustExec(t, "--json", "--seat-id", lens, "show", "report")
			mint := func(subject []string, extra ...string) string {
				out := r.mustExec(t, append(append([]string{"--json", "--seat-id", lens, "mint",
					"--problem", "fuzz problem", "--fix", dirIgnore, "--severity", "high", "--impact", "high", "--likelihood", "high",
					"--reason", "fuzz reason"}, subject...), extra...)...)
				return gapIDOf(out)
			}
			frozen := mint([]string{"--quote", held}, "--class", "false_universal", "--check-kind", "document", "--check", "acc")
			src := mint(subject, "--class", "unsourced_claim", "--check-kind", "source", "--check", "a source states the claim")
			if _, err := record.Append(record.Identity{Run: stageRun, SeatID: "red-chair"}, &recordpb.Docketing{
				DocketingId: proto.String(record.NewID("docketing")), GapId: proto.String(frozen),
				Cause: recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE.Enum(), Basis: proto.String("before the bench")}); err != nil {
				t.Fatalf("docket %s: %v", frozen, err)
			}
			r.mustExec(t, "--json", "--seat-id", lens, "closing", "--id", frozen, "--reason", "red's case",
				"--quote", held, "--new", "A rewritten sentence the raiser states.")
			r.dispatchReturns(lens, false)

			r.chairPlans(t)
			r.dispatchOpens("blue-respond")
			r.openUnderAgent = true
			r.sit("blue", "blue-respond")
			r.openUnderAgent = false
			if owes, err := r.owesNaming("blue-respond", src); err != nil || !owes {
				t.Fatalf("blue's list owes no blocking item naming %s (%v), so nothing below is about its owed answer", src, err)
			}
			out, err := r.exec("cite", "--seat-id", "blue-respond", "--quote", "§ fuzz sentence", "--url", sourceURL("/blue-shared"),
				"--title", sourceTitle, "--source-span", sourceBody("/blue-shared"), "--answers", src, "--reason", "fuzz: on the held sentence")
			if err == nil || !heldUntilItsRuling([]string{"cite", "--seat-id", "blue-respond"}, out+err.Error()) {
				t.Fatalf("a citation on the fuzz sentence the raiser's text quotes was not held by the freeze: %v %s", err, firstLine(out))
			}

			r.splitQuestion("blue-respond")
			r.coverQuestionParts("blue-respond")
			r.dischargeOwed("blue-respond")
			if !r.envelopeEnds("blue-respond") || r.actErr != "" {
				t.Fatalf("blue's envelope after its drive placed %s's answer: %s", src, r.actErr)
			}
			fam, err := record.FamilyOf(r.run())
			if err != nil {
				t.Fatal(err)
			}
			placed := false
			for _, e := range fam.Events {
				if c, ok := recordpb.BodyAs[*recordpb.Cite](e); ok && c.GetAnswers() == src {
					placed = true
				}
			}
			if !placed {
				t.Errorf("no citation on the record answers %s", src)
			}
		})
	}
}

// THE REMAND'S ACT LIKEWISE (answerRemands): blue owes the remanded gap an act naming it, and its
// computation on the fuzz sentence the freeze holds lands on the remanded gap's own sentence. The
// remanded gap's class is never material, so the remand readies blue's exchange (routeOf) without an
// impasse this staging does not have.
func TestARemandsComputationTheFreezeHoldsOnTheFuzzSentenceLandsOnTheGapsOwn(t *testing.T) {
	bin := buildBinary(t)
	runDir := recordtest.TmpRun(t)
	stageRun, err := record.NewRun(runDir)
	if err != nil {
		t.Fatal(err)
	}
	cast, lanes := record.CastFor(1)
	if _, err := record.Append(record.Identity{Run: stageRun, SeatID: record.HarnessSeat}, &recordpb.Cast{SeatIds: cast, LaneSeatIds: lanes}); err != nil {
		t.Fatal(err)
	}
	r := newRunner(bin, runDir, newLockedRand(7))
	r.forceVerified = true
	const held, own = "A § fuzz sentence the raiser rewrites.", "Volume recovered later in the year."
	if err := r.stagePart(held + " " + own + "\n"); err != nil {
		t.Fatalf("record the lane's part: %v", err)
	}
	r.chairPlans(t)
	lens := fuzzLensSeats[0]
	r.dispatchSits("lens", lens)
	r.mustExec(t, "--json", "--seat-id", lens, "show", "report")
	mint := func(quote, class string) string {
		return gapIDOf(r.mustExec(t, "--json", "--seat-id", lens, "mint", "--quote", quote, "--class", class,
			"--check-kind", "document", "--check", "acc", "--problem", "fuzz problem", "--fix", dirIgnore,
			"--severity", "high", "--impact", "high", "--likelihood", "high", "--reason", "fuzz reason"))
	}
	frozen, remanded := mint(held, "false_universal"), mint(own, "structure_noncompliance")
	docket := map[string]string{}
	for _, g := range []string{remanded, frozen} {
		docket[g] = record.NewID("docketing")
		if _, err := record.Append(record.Identity{Run: stageRun, SeatID: "red-chair"}, &recordpb.Docketing{
			DocketingId: proto.String(docket[g]), GapId: proto.String(g),
			Cause: recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE.Enum(), Basis: proto.String("before the bench")}); err != nil {
			t.Fatalf("docket %s: %v", g, err)
		}
	}
	r.mustExec(t, "--json", "--seat-id", lens, "closing", "--id", frozen, "--reason", "red's case",
		"--quote", held, "--new", "A rewritten sentence the raiser states.")
	r.mustExec(t, "--json", "--seat-id", lens, "closing", "--id", remanded, "--reason", "red's case", "--no-text")
	r.dispatchReturns(lens, false)
	r.chairPlans(t)
	r.dispatchOpens("blue-respond")
	r.openUnderAgent = true
	r.sit("blue", "blue-respond")
	r.openUnderAgent = false
	for _, g := range []string{frozen, remanded} {
		r.mustExec(t, "--json", "--seat-id", "blue-respond", "closing", "--id", g, "--reason", "blue's case")
	}
	r.splitQuestion("blue-respond")
	r.coverQuestionParts("blue-respond")
	r.dispatchReturns("blue-respond", r.envelopeEnds("blue-respond"))
	r.chairPlans(t)
	r.dispatchOpens("judge")
	r.openUnderAgent = true
	r.sit("bench", "judge")
	r.openUnderAgent = false
	r.mustExec(t, "--json", "motion", "docket", "rule", "--seat-id", "judge", "--id", docket[remanded],
		"--remand", "--direction", "fuzz: compute what the sentence claims",
		"--principle", "correctness", "--tension", "cost", "--review-flag", "none: forced",
		"--settled", settledByFuzzBench, "--reason", "fuzz: the remand")
	r.dispatchReturns("judge", true)
	r.chairPlans(t)
	r.dispatchOpens("blue-respond")
	r.openUnderAgent = true
	r.sit("blue", "blue-respond")
	r.openUnderAgent = false
	dir, argv, err := r.writeBundle("fuzz-held.js", "console.log('held');")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := r.exec(append([]string{"compute", "--seat-id", "blue-respond", "--quote", "§ fuzz sentence", "--dir", dir, "--answers", remanded,
		"--reason", "fuzz: on the held sentence", "--"}, argv...)...); err == nil || !strings.Contains(out+err.Error(), "holds until its ruling") {
		t.Fatalf("a computation on the fuzz sentence the raiser's text quotes was not held by the freeze: %v %s", err, firstLine(out))
	}
	if owes, err := r.owesNaming("blue-respond", remanded); err != nil || !owes {
		t.Fatalf("blue's list owes no blocking item naming remanded %s (%v), so nothing below is about the remand's act", remanded, err)
	}
	r.answerRemands("blue-respond")
	if !r.envelopeEnds("blue-respond") || r.actErr != "" {
		t.Fatalf("blue's envelope after its drive acted on remanded %s: %s", remanded, r.actErr)
	}
}
