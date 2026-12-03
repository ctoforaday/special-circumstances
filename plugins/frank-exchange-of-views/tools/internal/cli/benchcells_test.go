package cli

import (
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

const (
	forRaiser  = recordpb.SidedWith_SIDED_WITH_RAISER
	forAuthor  = recordpb.SidedWith_SIDED_WITH_AUTHOR
	noWord     = recordpb.Disposition_DISPOSITION_UNSPECIFIED
	atImpasse  = recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE
	atMovement = recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT
	atProposal = recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL
)

// writes records body as seat through the record's write, below the verbs.
func writes(t *testing.T, runDir, seat string, bodies ...proto.Message) error {
	t.Helper()
	for _, b := range bodies {
		if _, err := record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: seat}, b); err != nil {
			return err
		}
	}
	return nil
}

func wantRefusal(t *testing.T, what string, err error, want string) {
	t.Helper()
	if err == nil || !strings.Contains(err.Error(), want) {
		t.Errorf("%s = %v, want refused saying %q", what, err, want)
	}
}

func positionsNow(t *testing.T, runDir, docketing string) record.Positions {
	t.Helper()
	p, found, err := record.PositionsOf(runtest.Open(t, runDir), docketing)
	if err != nil || !found {
		t.Fatalf("the positions of %s: found %v, %v", docketing, found, err)
	}
	return p
}

// THE WRITE HOLDS A RULING TO ITS DOCKETING'S ANSWERS, whatever writes it: exactly one answer, a side of
// the pair, and a grade answer at grade movement alone.
func TestTheWriteHoldsARulingToOneAnswerOfItsDocketing(t *testing.T) {
	runDir, gap, _ := positionsRun(t)
	conveneBench(t, runDir, gap)
	d := lastDocketing(t, runDir, gap)
	kept := benchRuling(d, 0, noWord)
	kept.GetDocket().SidedWith, kept.GetDocket().MovedGrades = nil, recordpb.MovedGrades_MOVED_GRADES_KEPT.Enum()
	wantRefusal(t, "--keep at impasse", writes(t, runDir, "judge", kept), "answer a grade-movement docketing only")
	wantRefusal(t, "a side that is neither party's", writes(t, runDir, "judge", benchRuling(d, 0, noWord)), "its ruling sides with one of them")
	two := benchRuling(d, forAuthor, recordpb.Disposition_DISPOSITION_REMANDED)
	wantRefusal(t, "a side and a remand", writes(t, runDir, "judge", two), "exactly one of a side")
}

// THE WRITE REFUSES A BENCH ACT THE ANSWER APPLIES NONE OF, OR MORE THAN: an edit under a ruling for the
// author, a proposed regrade with an axis beside, and a side's statement on a gap about a gap unapplied.
func TestTheWriteHoldsTheBenchsActsToTheAnswer(t *testing.T) {
	for _, limit := range []int{0, 6} { // under a limit of 6, no lens sits after epoch 5: the refusal is the same
		t.Run(fmt.Sprintf("for the author at impasse applies no text, limit %d", limit), func(t *testing.T) {
			runDir := acceptRun(t)
			if out, err := run(t, "cite", "--run", runDir, "--seat-id", blueSeat, "--quote", acceptS+".", "--url", "https://costs/1", "--title", "Source"); err != nil {
				t.Fatalf("blue's cite: %v %s", err, out)
			}
			id := lastBody(t, runDir, &recordpb.Cite{}).GetLabel()
			out, err := runMint(t, aboutMintArgs(runDir, lensSeat, barClass, "anchor", id)...)
			gap := gapID(out)
			if err != nil {
				t.Fatalf("the gap about %s: %v %s", id, err, out)
			}
			docketNow(t, runDir, gap, atImpasse, "")
			if out, err := redStates(t, runDir, gap, "--retire"); err != nil {
				t.Fatalf("the raiser's retire: %v %s", err, out)
			}
			storePlan(t, runDir, 5, limit)
			conveneBench(t, runDir, gap)
			if err := writes(t, runDir, "judge", &recordpb.Retire{Claim: proto.String(acceptS + "."), Anchors: []string{id}, Answers: proto.String(gap), Reason: proto.String("r")}); err != nil {
				t.Fatalf("the bench's retire: %v", err)
			}
			err = writes(t, runDir, "judge", benchRuling(lastDocketing(t, runDir, gap), forAuthor, recordpb.Disposition_DISPOSITION_NOT_A_DEFECT))
			wantRefusal(t, "a ruling for the author over a bench retire", err, "the bench writes no text of its own")
		})
	}
	t.Run("a regrade proposal is applied at exactly its axes", func(t *testing.T) {
		runDir := acceptRun(t)
		gap, err := mintQuote(t, runDir, "G", acceptS+".")
		if err != nil {
			t.Fatal(err)
		}
		exchangeOn(t, runDir, gap)
		if err := proposeRegradeOf(t, runDir, blueSeat, gap, "low"); err != nil {
			t.Fatal(err)
		}
		docketNow(t, runDir, gap, atProposal, lastBody(t, runDir, &recordpb.Motion{}).GetMotionId())
		conveneBench(t, runDir, gap)
		low := recordpb.Grade_GRADE_LOW.Enum()
		err = writes(t, runDir, "judge", &recordpb.Regrade{GapId: proto.String(gap), Severity: low, Likelihood: low, Basis: proto.String("b")},
			benchRuling(lastDocketing(t, runDir, gap), forAuthor, noWord))
		wantRefusal(t, "a ruling applying an axis the proposal does not state", err, "exactly those axes at those grades")
	})
	t.Run("for the raiser on a gap about a gap applies its statement", func(t *testing.T) {
		runDir, _, g2, _ := gapOnGapDocketed(t)
		if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "the gap states the check it means"); err != nil {
			t.Fatal(err, out)
		}
		conveneBench(t, runDir, g2)
		err := writes(t, runDir, "judge", benchRuling(lastDocketing(t, runDir, g2), forRaiser, recordpb.Disposition_DISPOSITION_REPAIRED))
		wantRefusal(t, "a ruling for the raiser applying nothing", err, "0 amend(s)")
	})
}

// A STATEMENT THE GAP ALREADY CARRIES IS APPLIED BY THE RULING ALONE: the bench writes no amend and no
// regrade, and the record takes the ruling without one.
func TestAStatementTheGapCarriesIsRuledAlone(t *testing.T) {
	runDir, g, g2, d := gapOnGapDocketed(t)
	if out, err := closingOn(t, runDir, otherLens, g2, "--problem", openGap(t, runDir, g).Problem); err != nil {
		t.Fatal(err, out)
	}
	conveneBench(t, runDir, g2)
	if out, err := answerDocketing(t, runDir, d, "for-raiser", "--final"); err != nil {
		t.Fatalf("--for-raiser on a statement the gap carries: %v\n%s", err, out)
	}
	if n := len(benchActs(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND)); n != 0 {
		t.Errorf("the bench wrote %d amend(s), want the ruling alone", n)
	}
}

// A RAISER WITH NO CLOSING ON A GAP ABOUT A GAP STATES NOTHING to be sided with, and the refusal says so.
func TestARaiserWithNoClosingOnAGapAboutAGapStatesNone(t *testing.T) {
	runDir, _, _, d := gapOnGapDocketed(t)
	if positionsNow(t, runDir, d).Stated(forRaiser) {
		t.Error("a raiser that filed no closing reads as having stated something")
	}
}

// WHAT TAKES NO TEXT: the raiser's closing on a gap at grade movement states none, whatever the gap is
// about, and the docketing owes no closing: the bench is ready on it at once.
func TestGradeMovementTakesNoTextAndOwesNoClosing(t *testing.T) {
	runDir := acceptRun(t)
	gap, err := mintQuote(t, runDir, "G", acceptS+".")
	if err != nil {
		t.Fatal(err)
	}
	gap = handleText(t, runDir, gap)
	if _, err := lensRegrade(t, runDir, gap, "severity", "high"); err != nil {
		t.Fatal(err)
	}
	docketNow(t, runDir, gap, atMovement, "")
	if takes, err := record.ClosingTakesText(runtest.Open(t, runDir), gap); err != nil || takes {
		t.Errorf("a closing at grade movement takes text: %v, %v", takes, err)
	}
	asSeat(t, runDir, "red-chair", "register")
	plan := planOf(t, asSeat(t, runDir, "red-chair", "dispatch", "next", "--json"))
	bench := false
	for _, p := range plan.Parties {
		bench = bench || p.SeatID == "judge"
	}
	for _, b := range plan.Blockers {
		if b.Kind == record.BlockerClosingOwed {
			t.Errorf("a closing is owed at grade movement: %+v", b)
		}
	}
	if !bench {
		t.Errorf("the bench is not ready on a grade movement: %+v", plan.Parties)
	}
}

// WHAT A CLOSING ON AN INQUIRY KIND TAKES: no text, on an inquiry, the question and a composed section.
func TestAClosingOnAnInquiryKindTakesNoText(t *testing.T) {
	for _, s := range []struct{ kind, ref string }{{"inquiry", ""}, {"question", ""}, {"section", "Future research directions"}} {
		t.Run(s.kind, func(t *testing.T) {
			runDir := acceptRun(t)
			if s.kind == "inquiry" {
				s.ref = proposeInquiry(t, runDir, "whether costs fall")
			}
			gap, err := mintAbout(t, runDir, lensSeat, s.kind, s.ref)
			if err != nil {
				t.Fatal(err)
			}
			gap = handleText(t, runDir, gap)
			d := docketNow(t, runDir, gap, atImpasse, "")
			if takes, err := record.ClosingTakesText(runtest.Open(t, runDir), gap); err != nil || takes {
				t.Errorf("a closing on a gap about %s takes text: %v, %v", s.kind, takes, err)
			}
			asSeat(t, runDir, lensSeat, "closing", "--id", gap, "--reason", "thin")
			conveneBench(t, runDir, gap)
			err = writes(t, runDir, "judge", benchRuling(lastDocketing(t, runDir, gap), forRaiser, recordpb.Disposition_DISPOSITION_REPAIRED))
			wantRefusal(t, "a ruling for the raiser", err, "on which its raiser states no text")
			_ = d
		})
	}
}

// A DOCKETING READS THE CLOSINGS OF ITS OWN SPAN: the one each party files after it opens — a second
// is refused (TestAPartysSecondClosingOnADocketingIsRefused) — and none filed for an earlier
// docketing, or after its ruling.
func TestADocketingReadsTheClosingsOfItsSpan(t *testing.T) {
	runDir, gap, first := positionsRun(t)
	road := func(with string) []string { return []string{"--quote", acceptS + ".", "--new", with} }
	states := func(with, word string) {
		t.Helper()
		asSeat(t, runDir, lensSeat, "register")
		asSeat(t, runDir, blueSeat, "register")
		if out, err := redStates(t, runDir, gap, road(with)...); err != nil {
			t.Fatal(err, out)
		}
		if out, err := blueStates(t, runDir, gap, word); err != nil {
			t.Fatal(err, out)
		}
	}
	reads := func(d, with string, word recordpb.Disposition) {
		t.Helper()
		p := positionsNow(t, runDir, d)
		if p.Road.GetFixNew() != with || (p.AuthorWord == nil) != (word == noWord) || p.AuthorWord != nil && *p.AuthorWord != word {
			t.Errorf("%s reads the road %q and the word %v, want %q and %v", d, p.Road.GetFixNew(), p.AuthorWord, with, word)
		}
	}
	states("Costs fell.", "moot")
	asSeat(t, runDir, lensSeat, "register")
	asSeat(t, runDir, blueSeat, "register")
	out, err := redStates(t, runDir, gap, road("Costs held.")...)
	heldRefusal(t, "the raiser's second closing", out, err, "once per docketing")
	out, err = blueStates(t, runDir, gap, "defect_accepted")
	heldRefusal(t, "the author's second closing", out, err, "once per docketing")
	reads(first, "Costs fell.", recordpb.Disposition_DISPOSITION_MOOT)
	conveneBench(t, runDir, gap)
	if out, err := answerDocketing(t, runDir, first, "remand", "--direction", "a reproduction"); err != nil {
		t.Fatal(err, out)
	}
	second := docketNow(t, runDir, gap, atImpasse, "")
	reads(second, "", noWord)
	states("Costs rose a little.", "not_a_defect")
	reads(second, "Costs rose a little.", recordpb.Disposition_DISPOSITION_NOT_A_DEFECT)

	runDir, gap, first = positionsRun(t)
	conveneBench(t, runDir, gap)
	if out, err := answerDocketing(t, runDir, first, "remand", "--direction", "a reproduction"); err != nil {
		t.Fatal(err, out)
	}
	docketNow(t, runDir, gap, atImpasse, "")
	states("Costs rose a little.", "moot")
	reads(first, "", noWord)
}

// THE BENCH'S ACTS ALONE ARE THE ANSWER'S: blue's edit that writes the raiser's text while the gap is
// docketed leaves the ruling for the raiser to land alone.
func TestBluesMatchingEditIsNoBenchAct(t *testing.T) {
	runDir, gap, d := positionsRun(t)
	if out, err := redStates(t, runDir, gap, "--quote", acceptS, "--new", acceptN); err != nil {
		t.Fatal(err, out)
	}
	out, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat, "--key", "E", "--answers", gap, "--quote", acceptS, "--new", acceptN, "--reason", "the raiser is right")
	if err != nil {
		t.Fatalf("blue's matching edit: %v\n%s", err, out)
	}
	conveneBench(t, runDir, gap)
	if out, err := answerDocketing(t, runDir, d, "for-raiser", "--final"); err != nil {
		t.Errorf("--for-raiser over blue's matching edit: %v\n%s", err, out)
	}
}

// THE PLAN NAMES THE DOCKET'S FIRST UNREADY GAP as the one every later ready gap waits behind.
func TestALaterReadyGapWaitsBehindTheFirstUnready(t *testing.T) {
	runDir := acceptRun(t)
	var ids []string
	for i, q := range []string{acceptS + ".", freezeLater, "The year opened badly."} {
		g, err := mintQuote(t, runDir, string(rune('G'+i)), q, "--class", []string{barClass, otherClass, "unsourced_claim"}[i])
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, handleText(t, runDir, g))
		docketNow(t, runDir, ids[i], atImpasse, "")
	}
	last := ids[2]
	if out, err := redStates(t, runDir, last, "--no-text"); err != nil {
		t.Fatal(err, out)
	}
	if out, err := blueStates(t, runDir, last, ""); err != nil {
		t.Fatal(err, out)
	}
	asSeat(t, runDir, "red-chair", "register")
	why := strings.Join(planOf(t, asSeat(t, runDir, "red-chair", "dispatch", "next", "--json")).Why, "\n")
	if !strings.Contains(why, ids[0]+" is ahead of it and not ready") {
		t.Errorf("the plan does not name %s as the gap %s waits behind:\n%s", ids[0], last, why)
	}
}

// A RULING READS THE BENCH'S ACTS FROM ITS DOCKETING ON: the regrade an earlier ruling applied, before the
// docketing's row, is no act of this one's.
func TestAnActBeforeTheDocketingIsNoActOfItsRuling(t *testing.T) {
	runDir, g, m := proposed(t, "regrade")
	conveneBench(t, runDir, g)
	if out, err := answerDocketing(t, runDir, docketNow(t, runDir, g, atProposal, m), "for-author"); err != nil {
		t.Fatal(err, out)
	}
	d := docketNow(t, runDir, g, atImpasse, "")
	conveneBench(t, runDir, g)
	if out, err := answerDocketing(t, runDir, d, "for-author", "--final"); err != nil {
		t.Errorf("the ruling for the author over the bench's regrade of an earlier docketing's ruling: %v\n%s", err, out)
	}
}
