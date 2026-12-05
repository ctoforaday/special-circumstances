package cli

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// tombstonesOn is how many rows of kind, ends or not, the record holds on gap.
func tombstonesOn(t *testing.T, runDir, gap string, kind recordpb.TombstoneKind, ends bool) int {
	t.Helper()
	evs, _, err := record.EventsOf(runtest.Open(t, runDir), recordpb.EventType_EVENT_TYPE_TOMBSTONE)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range evs {
		if s, ok := recordpb.BodyAs[*recordpb.Tombstone](e); ok && s.GetKind() == kind && s.GetGapId() == gap && s.GetEnds() == ends {
			n++
		}
	}
	return n
}

// proposed is a section gap with the author's proposal standing on it: a regrade to low, or a close as
// not_a_defect.
func proposed(t *testing.T, act string) (runDir, gap, motion string) {
	t.Helper()
	runDir = seatRun(t)
	gap = mintGap(t, runDir, "proposed", barClass)
	exchangeOn(t, runDir, gap)
	if act == "regrade" {
		if err := proposeRegradeOf(t, runDir, blueSeat, gap, "low"); err != nil {
			t.Fatal(err)
		}
		return runDir, gap, lastBody(t, runDir, &recordpb.Motion{}).GetMotionId()
	}
	return runDir, gap, proposeClose(t, runDir, blueSeat, gap, "not_a_defect", "it is none")
}

func closeOf(gap string, word recordpb.Disposition, accepts string) *recordpb.Close {
	c := &recordpb.Close{GapId: proto.String(gap), ClosureClass: word.Enum(), Prose: proto.String("the author is right"),
		AnchorSeat: proto.String(lensSeat), AnchorTool: proto.String("a re-read"), AnchorTarget: proto.String("the report")}
	if accepts != "" {
		c.Accepts = proto.String(accepts)
	}
	return c
}

func regradeOf(gap string, severity recordpb.Grade) *recordpb.Regrade {
	return &recordpb.Regrade{GapId: proto.String(gap), Severity: severity.Enum(), Basis: proto.String("b")}
}

// AN ACCEPT PLACES NO ESTOPPEL ROW: it is the verbatim application of stated text alone that estops; the
// author's accept of a gap's wording or grades and the raiser's accept of a proposal apply none.
func TestAnAcceptOfAGapOrAProposalPlacesNoEstoppel(t *testing.T) {
	none := func(t *testing.T, runDir string, gaps ...string) {
		t.Helper()
		for _, g := range gaps {
			if n := tombstonesOn(t, runDir, g, recordpb.TombstoneKind_TOMBSTONE_KIND_ESTOPPEL, false); n != 0 {
				t.Errorf("%d estoppel row(s) placed on %s", n, g)
			}
		}
	}
	for verb, statement := range map[string][]string{"amend": {"--problem", "restated"}, "regrade": {"--severity", "low"}} {
		t.Run(verb+" --accept G2", func(t *testing.T) {
			runDir, g, g2, _ := gapOnGapDocketed(t)
			if out, err := closingOn(t, runDir, otherLens, g2, statement...); err != nil {
				t.Fatal(err, out)
			}
			if out, err := runAt(t, verb, "--run", runDir, "--seat-id", lensSeat, "--accept", g2, "--reason", "r"); err != nil {
				t.Fatal(err, out)
			}
			none(t, runDir, g, g2)
		})
	}
	for _, act := range []string{"regrade", "close"} {
		t.Run(act+" --accept M", func(t *testing.T) {
			runDir, g, m := proposed(t, act)
			body := proto.Message(closeOf(g, recordpb.Disposition_DISPOSITION_NOT_A_DEFECT, m))
			if act == "regrade" {
				r := regradeOf(g, recordpb.Grade_GRADE_LOW)
				r.Accepts = proto.String(m)
				body = r
			}
			if err := writes(t, runDir, lensSeat, body); err != nil {
				t.Fatal(err)
			}
			none(t, runDir, g)
		})
	}
}

// EACH ACT OF ITS AUTHOR'S ON A GAP ENDS THE RULING TOMBSTONE OF A GAP ABOUT IT: its regrade, and its close.
func TestEachActOnAGapEndsTheTombstoneOfAGapAboutIt(t *testing.T) {
	for name, act := range map[string]func(g string) proto.Message{
		"regrade": func(g string) proto.Message { return regradeOf(g, recordpb.Grade_GRADE_HIGH) },
		"close":   func(g string) proto.Message { return closeOf(g, recordpb.Disposition_DISPOSITION_NOT_A_DEFECT, "") },
	} {
		t.Run(name, func(t *testing.T) {
			runDir, g, g2, d := gapOnGapDocketed(t)
			conveneBench(t, runDir, g2)
			if out, err := answerDocketing(t, runDir, d, "for-author", "--final"); err != nil {
				t.Fatal(err, out)
			}
			ruling := recordpb.TombstoneKind_TOMBSTONE_KIND_RULING
			if tombstonesOn(t, runDir, g2, ruling, false) != 1 || tombstonesOn(t, runDir, g2, ruling, true) != 0 {
				t.Fatalf("the ruling placed no standing tombstone on %s", g2)
			}
			if err := writes(t, runDir, lensSeat, act(g)); err != nil {
				t.Fatal(err)
			}
			if n := tombstonesOn(t, runDir, g2, ruling, true); n != 1 {
				t.Errorf("the author's %s of %s ended %d tombstone(s) on %s, want 1", name, g, n, g2)
			}
		})
	}
}

// A SPLIT IS NO CHANGE OF THE PART: a ruling tombstone on a gap about a part ends at the part's next
// coverage, and a row that records no coverage ends none.
func TestASplitEndsNoTombstoneOnItsPart(t *testing.T) {
	runDir := barRun(t)
	asSeat(t, runDir, blueSeat, "question", "split", "--text", "whether the cost is high")
	id := lastBody(t, runDir, &recordpb.QuestionPart{}).GetPartId()
	g, err := mintAbout(t, runDir, lensSeat, "question", id)
	if err != nil {
		t.Fatal(err)
	}
	ruledForAuthor(t, runDir, g, blueSeat)
	if err := writes(t, runDir, blueSeat, &recordpb.QuestionPart{PartId: proto.String(id), Text: proto.String("whether it is low")}); err != nil {
		t.Fatal(err)
	}
	if n := tombstonesOn(t, runDir, g, recordpb.TombstoneKind_TOMBSTONE_KIND_RULING, true); n != 0 {
		t.Errorf("a split ended %d tombstone(s) on %s", n, g)
	}
}

// AN ACT TAKING PROPOSAL M IS M's, whatever writes it: on M's own gap, at exactly its grades, with its word.
func TestTheWriteTakesAProposalExactly(t *testing.T) {
	take := func(r *recordpb.Regrade, m string) *recordpb.Regrade { r.Accepts = proto.String(m); return r }
	runDir, g, m := proposed(t, "regrade")
	other := mintGap(t, runDir, "other", "unsourced_claim")
	wantRefusal(t, "the regrade of another gap", writes(t, runDir, lensSeat, take(regradeOf(other, recordpb.Grade_GRADE_LOW), m)), "proposes an act on gap "+g)
	wantRefusal(t, "the regrade to another grade", writes(t, runDir, lensSeat, take(regradeOf(g, recordpb.Grade_GRADE_HIGH), m)), "is that regrade, exactly")
	if err := writes(t, runDir, lensSeat, take(regradeOf(g, recordpb.Grade_GRADE_LOW), m)); err != nil {
		t.Errorf("the regrade M proposes: %v", err)
	}
	runDir, g, m = proposed(t, "close")
	wantRefusal(t, "the close with another word", writes(t, runDir, lensSeat, closeOf(g, recordpb.Disposition_DISPOSITION_MOOT, m)), "is that close, exactly")
}

// NAMING A GAP'S RAISER TAKES NOTHING. An amend and a regrade that answer G2 without accepting its raiser's
// statement meet what stands on G as any act of its raiser's does: D(G), and G's lock while D(G2) stands.
func TestAnActNamingAGapUntakenConcedesNothing(t *testing.T) {
	acts := func(g, g2 string) map[string]proto.Message {
		r := regradeOf(g, recordpb.Grade_GRADE_HIGH)
		r.Answers = proto.String(g2)
		return map[string]proto.Message{"regrade": r,
			"amend": &recordpb.Amend{GapId: proto.String(g), Problem: proto.String("restated"), Basis: proto.String("b"), Answers: proto.String(g2)}}
	}
	runDir, g, g2, _ := gapOnGapDocketed(t)
	for name, act := range acts(g, g2) {
		wantRefusal(t, "the "+name+" answering docketed G2", writes(t, runDir, lensSeat, act), "is locked")
	}
	runDir = seatRun(t)
	g = mintGap(t, runDir, "under", barClass)
	asSeat(t, runDir, otherLens, "register")
	g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
	if err != nil {
		t.Fatal(err)
	}
	docketNow(t, runDir, g, atImpasse, "")
	for name, act := range acts(g, g2) {
		wantRefusal(t, "the "+name+" answering G2 over D(G)", writes(t, runDir, lensSeat, act), "is docketed")
	}
}

// THE AUTHOR'S REGRADE TAKING G2's STATED GRADES LANDS OVER D(G), as its amend does.
func TestTheAuthorsRegradeAcceptLandsOverTheGapsDocketing(t *testing.T) {
	runDir, g, g2, _ := gapOnGapDocketed(t)
	docketNow(t, runDir, g, atImpasse, "")
	if out, err := closingOn(t, runDir, otherLens, g2, "--severity", "low"); err != nil {
		t.Fatal(err, out)
	}
	if out, err := runAt(t, "regrade", "--run", runDir, "--seat-id", lensSeat, "--accept", g2, "--reason", "r"); err != nil {
		t.Errorf("regrade --accept %s over the docketing of %s: %v\n%s", g2, g, err, out)
	}
}

// THE LOCK HOLDS THE RAISER'S TAKING OF A PROPOSAL ON G, as it holds its own regrade and close of it.
func TestTheLockHoldsTheTakingOfAProposal(t *testing.T) {
	for _, act := range []string{"regrade", "close"} {
		runDir, g, m := proposed(t, act)
		asSeat(t, runDir, otherLens, "register")
		g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
		if err != nil {
			t.Fatal(err)
		}
		docketNow(t, runDir, g2, atImpasse, "")
		body := proto.Message(closeOf(g, recordpb.Disposition_DISPOSITION_NOT_A_DEFECT, m))
		if act == "regrade" {
			r := regradeOf(g, recordpb.Grade_GRADE_LOW)
			r.Accepts = proto.String(m)
			body = r
		}
		wantRefusal(t, act+" --accept M while D(G2) stands", writes(t, runDir, lensSeat, body), "is locked")
	}
}

// A LENS MAY NAME A RULED AXIS AT ITS RULED GRADE, and the raiser's closing on a gap about the gap may
// state no other grade for it. The bench's regrade stands under a docketing and moves an axis.
func TestTheRuledAxisAndTheBenchsRegrade(t *testing.T) {
	runDir, g, g2, _ := gapOnGapDocketed(t)
	if out, err := closingOn(t, runDir, otherLens, g2, "--severity", "low"); err != nil {
		t.Fatal(err, out)
	}
	conveneBench(t, runDir, g2)
	same := regradeOf(g, recordpb.Grade_GRADE_MEDIUM)
	same.Answers = proto.String(g2)
	wantRefusal(t, "a bench regrade that moves no axis", writes(t, runDir, "judge", same), "moves no axis")
	wantRefusal(t, "a bench regrade of an undocketed gap", writes(t, runDir, "judge", regradeOf(g, recordpb.Grade_GRADE_HIGH)), "no docketing on gap "+g)

	runDir, g, m := proposed(t, "regrade")
	d := docketNow(t, runDir, g, atProposal, m)
	conveneBench(t, runDir, g)
	if out, err := answerDocketing(t, runDir, d, "for-author"); err != nil {
		t.Fatal(err, out)
	}
	keeps := regradeOf(g, recordpb.Grade_GRADE_LOW)
	keeps.Likelihood = recordpb.Grade_GRADE_HIGH.Enum()
	if err := writes(t, runDir, lensSeat, keeps); err != nil {
		t.Errorf("a regrade naming the ruled axis at its grade: %v", err)
	}
	asSeat(t, runDir, otherLens, "register")
	g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
	if err != nil {
		t.Fatal(err)
	}
	docketNow(t, runDir, g2, atImpasse, "")
	out, err := closingOn(t, runDir, otherLens, g2, "--severity", "high")
	wantRefusal(t, "a closing stating another grade for a ruled axis", withOut(err, out), "a ruled grade is not moved back")
}

// THE ACCEPT IS ITS AUTHOR'S AND TAKES ONLY WHAT WAS STATED: another seat's accepting act, a retire of more
// than the one anchor, and an amend where no wording was stated are refused.
func TestTheWriteTakesAnAcceptOnlyAsStated(t *testing.T) {
	runDir, g, g2, _ := gapOnGapDocketed(t)
	if out, err := closingOn(t, runDir, otherLens, g2, "--severity", "low"); err != nil {
		t.Fatal(err, out)
	}
	amend := &recordpb.Amend{GapId: proto.String(g), Basis: proto.String("b"), Answers: proto.String(g2), Accepted: proto.Bool(true)}
	amend.Problem = proto.String("restated")
	wantRefusal(t, "an amend taking a wording none stated", writes(t, runDir, lensSeat, amend), "takes the wording")

	asSeat(t, runDir, "red-lens-dark-side", "register")
	taken := regradeOf(g, recordpb.Grade_GRADE_LOW)
	taken.Answers, taken.Accepted = proto.String(g2), proto.Bool(true)
	wantRefusal(t, "another lens's accept", writes(t, runDir, "red-lens-dark-side", taken), "is its author's to take")

	runDir = acceptRun(t)
	cite := func(quote string) string {
		if out, err := run(t, "cite", "--run", runDir, "--seat-id", blueSeat, "--quote", quote, "--url", "https://costs/1", "--title", "Source"); err != nil {
			t.Fatal(err, out)
		}
		return lastBody(t, runDir, &recordpb.Cite{}).GetLabel()
	}
	id, beside := cite(acceptS+"."), cite("Volume recovered later.")
	out, err := runMint(t, aboutMintArgs(runDir, lensSeat, barClass, "anchor", id)...)
	if err != nil {
		t.Fatal(err, out)
	}
	gap := gapID(out)
	docketNow(t, runDir, gap, atImpasse, "")
	if out, err := redStates(t, runDir, gap, "--retire"); err != nil {
		t.Fatal(err, out)
	}
	wantRefusal(t, "a retire of two anchors", writes(t, runDir, blueSeat, &recordpb.Retire{Claim: proto.String(acceptS + "."), Anchors: []string{id, beside},
		Answers: proto.String(gap), Accepted: proto.Bool(true), Reason: proto.String("r")}), "takes the raiser's stated retire")
}

// A REMAND'S PARTIES ARE THE GAP'S OWN: in the epoch before blue is held out, a gap a lens authors is
// remanded, for its author sits after for more than its closings.
func TestARemandReadsTheGapsOwnAuthor(t *testing.T) {
	runDir, _, g2, d := gapOnGapDocketed(t)
	storePlan(t, runDir, 4, 6)
	conveneBench(t, runDir, g2)
	if out, err := answerDocketing(t, runDir, d, "remand", "--direction", "a reproduction"); err != nil {
		t.Errorf("the remand of a gap its lens author answers: %v\n%s", err, out)
	}
}

// AN ESTOPPEL BARS A QUOTE WHICHEVER TEXT HOLDS THE OTHER: a quote within the applied text, and a quote that
// holds it whole.
func TestAnEstoppelBarsAQuoteHoldingItsText(t *testing.T) {
	runDir := acceptRun(t)
	p, err := mintQuote(t, runDir, "P", acceptS+".", "--class", otherClass, "--new", acceptN+".")
	if err != nil {
		t.Fatal(err)
	}
	if err := acceptEdit(t, runDir, "accept-p", p, "--accept"); err != nil {
		t.Fatal(err)
	}
	_, err = mintQuote(t, runDir, "IN", "only modestly across the first quarter")
	wantRefusal(t, "a quote within the applied text", err, "estoppel")
	_, err = mintQuote(t, runDir, "OVER", "The year opened badly. "+acceptN+". Volume recovered later.")
	wantRefusal(t, "a quote holding the applied text whole", err, "estoppel")
}

// THE BOARD COUNTS EVERY AMEND OF A GAP, across its raiser's sittings.
func TestTheBoardCountsEveryAmend(t *testing.T) {
	runDir := seatRun(t)
	g, other := mintGap(t, runDir, "amended", barClass), mintGap(t, runDir, "other", "unsourced_claim")
	for _, problem := range []string{"restated", "restated again"} {
		asSeat(t, runDir, lensSeat, "register")
		if out, err := amendGap(t, runDir, lensSeat, g, "--problem", problem, "--reason", "r"); err != nil {
			t.Fatal(err, out)
		}
	}
	if a, b := openGap(t, runDir, g).Amends, openGap(t, runDir, other).Amends; a != 2 || b != 0 {
		t.Errorf("the board counts %d and %d amends, want 2 and 0", a, b)
	}
}

// A CLOSINGS-ONLY SITTING HOLDS EVERY PARTY'S ACT, a lane's too, on the write and on the question a retry
// asks of it; the sitting's bookkeeping lands.
func TestAClosingsOnlySittingHoldsEveryPartysAct(t *testing.T) {
	const final, lens = "this is the final sitting", "red-lens-evidence"
	runDir := newRun(t)
	impasseBoard(t, runDir, 2, 2)
	writeTerms(t, runDir, 2, 5)
	asSeat(t, runDir, "red-chair", "dispatch", "next", "--json")
	asSeat(t, runDir, "blue-respond", "register")
	asSeat(t, runDir, lens, "register")
	inquiry := &recordpb.Inquiry{InquiryId: proto.String(record.NewID("inquiry")), Question: proto.String("whether costs fall"),
		Status: recordpb.InquiryStatus_INQUIRY_STATUS_PROPOSED.Enum()}
	wantRefusal(t, "a lane's inquiry", writes(t, runDir, "blue-lane-1", inquiry), final)
	wantRefusal(t, "a retried inquiry of blue's",
		record.WouldRefuse(runtest.Open(t, runDir), "blue-respond", recordpb.EventType_EVENT_TYPE_INQUIRY, inquiry), final)
	if err := writes(t, runDir, "blue-respond", &recordpb.Register{}); err != nil {
		t.Errorf("a party's bookkeeping in its closings-only sitting: %v", err)
	}
}

// A PARTY'S DISPATCH ROW IS AN ACT IN A CLOSINGS-ONLY SITTING: blue's engage there owes none, and a row a
// lens writes at the final sitting is held as any other act of its own.
func TestAPartysDispatchRowIsHeldInAClosingsOnlySitting(t *testing.T) {
	const final, owesNone, lens = "this is the final sitting", "this sitting owes none", "red-lens-evidence"
	for _, limit := range []int{5, 6} {
		runDir := newRun(t)
		impasseBoard(t, runDir, 2, 2)
		writeTerms(t, runDir, 2, limit)
		asSeat(t, runDir, "red-chair", "dispatch", "next", "--json")
		asSeat(t, runDir, "blue-respond", "register")
		asSeat(t, runDir, lens, "register")
		row := func(seat string) *recordpb.Dispatch {
			return &recordpb.Dispatch{Pin: proto.Int64(2), SeatId: proto.String(seat), GapIds: []string{boardGap}}
		}
		wantRefusal(t, "blue's engage", writes(t, runDir, "blue-respond", row("blue-respond")), owesNone)
		if limit == 5 {
			wantRefusal(t, "a lens's dispatch row at the final sitting", writes(t, runDir, lens, row(lens)), final)
		}
	}
}
