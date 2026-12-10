package fuzz

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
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

// placeRun is a run staged with the two sentences the placement tests act on — the fuzz sentence
// (held) and another (own) — its first plan read, and the seat ids the tests sit.
func placeRun(t *testing.T) (r *runner, stageRun record.Run, lens string) {
	t.Helper()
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
	r = newRunner(bin, runDir, newLockedRand(7))
	r.forceVerified = true
	if err := r.stagePart(placeHeldSentence + " " + placeOwnSentence + "\n"); err != nil {
		t.Fatalf("record the lane's part: %v", err)
	}
	r.chairPlans(t)
	return r, stageRun, fuzzLensSeats[0]
}

const placeHeldSentence, placeOwnSentence = "A § fuzz sentence the raiser rewrites.", "Volume recovered later in the year."

// blueSits opens blue-respond's sitting; blueReturns covers the question and returns its envelope.
func (r *runner) blueSits() {
	r.dispatchOpens("blue-respond")
	r.openUnderAgent = true
	r.sit("blue", "blue-respond")
	r.openUnderAgent = false
}

func (r *runner) blueReturns() {
	r.splitQuestion("blue-respond")
	r.coverQuestionParts("blue-respond")
	r.dispatchReturns("blue-respond", r.envelopeEnds("blue-respond"))
}

// mintOn is lens's gap of class and check kind on subject.
func mintOn(t *testing.T, r *runner, lens string, subject []string, class, kind, check string) string {
	t.Helper()
	return gapIDOf(r.mustExec(t, append(append([]string{"--json", "--seat-id", lens, "mint",
		"--problem", "fuzz problem", "--fix", dirIgnore, "--severity", "high", "--impact", "high", "--likelihood", "high",
		"--reason", "fuzz reason"}, subject...), "--class", class, "--check-kind", kind, "--check", check)...))
}

// docketAtImpasse files gap's docketing at impasse, as the chair's plan files it.
func docketAtImpasse(t *testing.T, stageRun record.Run, gap string) {
	t.Helper()
	if _, err := record.Append(record.Identity{Run: stageRun, SeatID: "red-chair"}, &recordpb.Docketing{
		DocketingId: proto.String(record.NewID("docketing")), GapId: proto.String(gap),
		Cause: recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE.Enum(), Basis: proto.String("before the bench")}); err != nil {
		t.Fatalf("docket %s: %v", gap, err)
	}
}

// THE FUZZ SENTENCE CAN BE GONE, AND EVERY ANCHORING ACT OF THE DRIVE STILL STANDS ON THE REPORT
// (reportQuote, placeHeld): the text replacing the whole seeded sentence leaves "§ fuzz sentence"
// nowhere, and on seed 40 at R19 a drawn citation, a computation and three owed citations quoting it
// were each refused as a quote the report does not hold and failed the run. Here blue's edit
// replaces it — the drive's answer is to the report's state, whichever act left it — and a `source`
// gap marked on the other sentence is owed its citation.
func TestAnActOnTheFuzzSentenceTheReportNoLongerHoldsLandsOnASentenceItHolds(t *testing.T) {
	r, _, lens := placeRun(t)
	r.blueSits()
	r.mustExec(t, "--json", "--seat-id", "blue-respond", "edit", "--quote", placeHeldSentence,
		"--new", "A rewritten sentence blue states.", "--reason", "fuzz: the seeded sentence replaced")
	r.blueReturns()
	r.chairPlans(t)
	r.dispatchSits("lens", lens)
	r.mustExec(t, "--json", "--seat-id", lens, "show", "report")
	src := mintOn(t, r, lens, []string{"--quote", placeOwnSentence}, "unsourced_claim", "source", "a source states the claim")
	r.dispatchReturns(lens, false)
	r.chairPlans(t)
	r.blueSits()
	if owes, err := r.owesNaming("blue-respond", src); err != nil || !owes {
		t.Fatalf("blue's list owes no blocking item naming %s (%v), so nothing below is about its owed answer", src, err)
	}
	out, err := r.exec("--json", "cite", "--seat-id", "blue-respond", "--quote", fuzzQuote, "--url", sourceURL("/blue-shared"),
		"--title", sourceTitle, "--source-span", sourceBody("/blue-shared"), "--answers", src, "--reason", "fuzz: on the gone sentence")
	if env, ok := refusalEnvelopeIn(out); err == nil || !ok || env.Code != string(feov.Validation) || !strings.Contains(env.Error, "was not found in report.md") {
		t.Fatalf("a citation quoting the fuzz sentence the report no longer holds was not refused as a quote it does not hold: %v %s", err, firstLine(out))
	}

	// THE DRAWN ACTS' QUOTE.
	for _, verb := range []string{"cite", "compute"} {
		if q, _ := r.sentenceOrEdited(); q == fuzzQuote || !r.reportPlacesOnce(t, q) {
			t.Errorf("the drawn %s quotes %q, which the report does not place once", verb, q)
		}
	}
	r.proveExpectedError("blue-respond", src)
	r.forceAbsentSpan = true
	// A MOVED QUOTE IS TALLIED BY WHAT ITS ACT GOT: the absent-span cite and the two cut spans are
	// refused, each for its span, and the tally says so.
	before := movedQuoteTally("cite")
	r.citeAbsentSpan("blue-respond")
	if r.spanAdmittedErr != "" || r.spansRefused != 1 {
		t.Errorf("the absent-span cite on the report as it stands: refused for its span %d times, %q", r.spansRefused, r.spanAdmittedErr)
	}
	if after := movedQuoteTally("cite"); after[0] != before[0] || after[1] != before[1]+3 {
		t.Errorf("the moved quote's cites tallied %v after %v, want three more refused and none admitted", after, before)
	}

	// THE OWED ANSWER.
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
			if c.GetLocation() != placeOwnSentence {
				t.Errorf("the citation answering %s stands on %q, not the gap's own sentence %q", src, c.GetLocation(), placeOwnSentence)
			}
		}
	}
	if !placed {
		t.Errorf("no citation on the record answers %s", src)
	}

	// A REFUSAL THAT IS NOT THE FREEZE'S FAILS THE RUN, on a sentence the report holds: the drive
	// falls back past a hold, never past the record's refusal.
	r.actErr = ""
	if r.placeHeld("blue-respond", src, func(quote string) []string {
		return r.do("cite", "blue-respond").set("--quote", quote).set("--url", "http://127.0.0.1:1/unreachable").
			set("--title", sourceTitle).set("--answers", src).set("--reason", "fuzz: an unreachable source").all()
	}) || !strings.Contains(r.actErr, "unreachable") || len(r.laterActErrs) != 0 {
		t.Errorf("a placement the record refuses for its source: run's error %q, then %q", r.actErr, r.laterActErrs)
	}
}

// movedQuoteTally is the either tally's row for verb's acts whose quote reportQuote moved (noteMovedQuote):
// admitted, refused.
func movedQuoteTally(verb string) [2]int {
	eitherMu.Lock()
	defer eitherMu.Unlock()
	if row := eitherRow[commandPathOf([]string{verb})+" — an act's quote of the seeded fuzz sentence the report no longer holds, placed on another sentence"]; row != nil {
		return *row
	}
	return [2]int{}
}

// reportPlacesOnce is whether the report as it renders now places q once.
func (r *runner) reportPlacesOnce(t *testing.T, q string) bool {
	t.Helper()
	cur, err := record.RenderRun(r.run())
	if err != nil {
		t.Fatal(err)
	}
	return placedOnce(cur, q)
}

// AN OWED ANSWER THE FREEZE HOLDS ON EVERY SENTENCE IS KEPT FOR THE ENVELOPE'S REFUSAL (placeHeld's
// noteOwedRecheck), not the drive's error: the gap is about blue's citation on the other sentence, so
// it has no marker a quoted span could hold it unowed by, and the raiser's text on a docketed gap on
// each sentence holds both.
func TestAnOwedAnswerTheFreezeHoldsOnEverySentenceIsNotedForTheEnvelope(t *testing.T) {
	r, stageRun, lens := placeRun(t)
	r.blueSits()
	r.mustExec(t, "--seat-id", "blue-respond", "cite", "--quote", placeOwnSentence, "--url", sourceURL("/blue-shared"), "--title", sourceTitle,
		"--source-span", sourceBody("/blue-shared"), "--reason", "fuzz: the citation the gap is about")
	r.blueReturns()
	r.chairPlans(t)
	r.dispatchSits("lens", lens)
	r.mustExec(t, "--json", "--seat-id", lens, "show", "report")
	src := mintOn(t, r, lens, []string{"--about-kind", "anchor", "--about", r.someCitation()}, "unsourced_claim", "source", "a source states the claim")
	cur, err := record.RenderRun(r.run())
	if err != nil {
		t.Fatal(err)
	}
	ownWords := strings.TrimSuffix(placeOwnSentence, ".")
	ownRun := abuttingRun(cur, ownWords)
	for _, s := range []struct{ quote, class, new string }{
		{placeHeldSentence, "false_universal", "A rewritten sentence the raiser states."},
		{ownWords + ownRun, "structure_noncompliance", "Volume the raiser restates" + ownRun},
	} {
		g := mintOn(t, r, lens, []string{"--quote", s.quote}, s.class, "document", "acc")
		docketAtImpasse(t, stageRun, g)
		r.mustExec(t, "--json", "--seat-id", lens, "closing", "--id", g, "--reason", "red's case", "--quote", s.quote, "--new", s.new)
	}
	r.dispatchReturns(lens, false)
	r.chairPlans(t)
	r.blueSits()
	if owes, err := r.owesNaming("blue-respond", src); err != nil || !owes {
		t.Fatalf("blue's list owes no blocking item naming %s (%v), so nothing below is about its owed answer", src, err)
	}
	if r.placeAnswer("blue-respond", src, "citation", "", "fuzz: the citation its sitting owes") {
		t.Fatalf("an answer to %s was placed while the freeze holds every sentence", src)
	}
	if r.actErr != "" {
		t.Errorf("the freeze's hold on every sentence was counted the drive's error: %s", r.actErr)
	}
	if why := r.owedRecheck["blue-respond"]; !strings.Contains(why, "held by the freeze on every sentence") || !strings.Contains(why, src) {
		t.Errorf("the hold on every sentence was not kept for the envelope's refusal: %q", why)
	}
}

// A SENTENCE OUTSIDE A SECTION GAP'S SECTION IS NO PLACE FOR ITS ANSWER (placeHeld): the record admits
// a citation or a computation as a section gap's answer only inside the section its token heads
// (evidenceAnswers), so with the fuzz sentence inside it held by the freeze the drive places the
// answer on a sentence inside, never on the first sentence of the report, which stands outside it
// and whose refusal is no hold.
func TestAnOwedAnswerToASectionGapTheFreezeHoldsLandsInsideTheSection(t *testing.T) {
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
	const outside, heading = "Volume fell outside the section.", "Recovery"
	if err := r.stagePart(outside + "\n\n## " + heading + "\n\n" + placeHeldSentence + " " + placeOwnSentence + "\n"); err != nil {
		t.Fatalf("record the lane's part: %v", err)
	}
	r.chairPlans(t)
	lens := fuzzLensSeats[0]
	r.dispatchSits("lens", lens)
	r.mustExec(t, "--json", "--seat-id", lens, "show", "report")
	src := mintOn(t, r, lens, []string{"--about-kind", "section", "--about", heading}, "unsourced_claim", "source", "a source states the claim")
	frozen := mintOn(t, r, lens, []string{"--quote", placeHeldSentence}, "false_universal", "document", "acc")
	docketAtImpasse(t, stageRun, frozen)
	r.mustExec(t, "--json", "--seat-id", lens, "closing", "--id", frozen, "--reason", "red's case",
		"--quote", placeHeldSentence, "--new", "A rewritten sentence the raiser states.")
	r.dispatchReturns(lens, false)
	r.chairPlans(t)
	r.blueSits()
	if owes, err := r.owesNaming("blue-respond", src); err != nil || !owes {
		t.Fatalf("blue's list owes no blocking item naming %s (%v), so nothing below is about its owed answer", src, err)
	}
	out, err := r.exec("--json", "cite", "--seat-id", "blue-respond", "--quote", outside, "--url", sourceURL("/blue-shared"),
		"--title", sourceTitle, "--source-span", sourceBody("/blue-shared"), "--answers", src, "--reason", "fuzz: outside the section")
	if err == nil || heldUntilItsRuling([]string{"cite", "--seat-id", "blue-respond"}, out+err.Error()) {
		t.Fatalf("a citation outside %s's section answering it was not refused for its place: %v %s", src, err, firstLine(out))
	}
	if !r.placeAnswer("blue-respond", src, "citation", "", "fuzz: the citation its sitting owes") || r.actErr != "" {
		t.Fatalf("the answer to %s inside its section: run's error %q, recheck %q", src, r.actErr, r.owedRecheck["blue-respond"])
	}
	fam, err := record.FamilyOf(r.run())
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range fam.Events {
		if c, ok := recordpb.BodyAs[*recordpb.Cite](e); ok && c.GetAnswers() == src && c.GetLocation() != placeOwnSentence {
			t.Errorf("the citation answering %s stands on %q, not the section's unheld sentence %q", src, c.GetLocation(), placeOwnSentence)
		}
	}
}

// AN ANSWER BY EVIDENCE TO A GAP WHOSE SUBJECT TAKES NONE IS THE DRIVE'S ERROR (placeHeld): a gap
// about the question has no place a citation answers it, which no hold explains, so the drive says
// so rather than keep it for the envelope.
func TestAnEvidencePlacementOnAGapAboutTheQuestionIsTheDrivesError(t *testing.T) {
	r, _, lens := placeRun(t)
	r.dispatchSits("lens", lens)
	r.mustExec(t, "--json", "--seat-id", lens, "show", "report")
	g := mintOn(t, r, lens, []string{"--about-kind", "question"}, "false_universal", "document", "acc")
	if r.placeAnswer("blue-respond", g, "citation", "", "fuzz: evidence on the question") {
		t.Fatalf("a citation was placed as the answer to %s, about the question", g)
	}
	if !strings.Contains(r.actErr, g) || !strings.Contains(r.actErr, "takes none") || r.owedRecheck["blue-respond"] != "" {
		t.Errorf("the placement on a gap about the question: run's error %q, recheck %q", r.actErr, r.owedRecheck["blue-respond"])
	}
}
