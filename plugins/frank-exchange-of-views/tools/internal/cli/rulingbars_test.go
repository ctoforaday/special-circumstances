package cli

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// ruledForAuthor has the bench rule an impasse docketing of gap for its author, seated at author, and
// returns the docketing: a ruling tombstone stands on gap after it.
func ruledForAuthor(t *testing.T, runDir, gap, author string) string {
	t.Helper()
	d := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	asSeat(t, runDir, author, "register")
	if out, err := closingOn(t, runDir, author, gap, "--as", "not_a_defect"); err != nil {
		t.Fatalf("the author's word on %s: %v\n%s", gap, err, out)
	}
	conveneBench(t, runDir, gap)
	if out, err := answerDocketing(t, runDir, d, "for-author", "--final"); err != nil {
		t.Fatalf("--for-author on %s: %v\n%s", gap, err, out)
	}
	return d
}

// barRun is a run whose report holds two sections and a composed one's name is free to raise on, with
// both lenses seated.
func barRun(t *testing.T) string {
	t.Helper()
	runDir := seatRunReport(t, "# Costs\n\n## Method\n\nWe read the tables.\n\n## Results\n\nCosts rose sharply.\n")
	asSeat(t, runDir, otherLens, "register")
	return runDir
}

const barClass = "spec_underspecification"

func mintAbout(t *testing.T, runDir, seat, kind, ref string) (string, error) {
	t.Helper()
	out, err := mintArgs(t, aboutMintArgs(runDir, seat, barClass, kind, ref)...)
	return gapID(out), withOut(err, out)
}

// A RULING BARS ITS CLASS ON ITS SECTION AND NOTHING WIDER. A mint of the class on the ruled section is
// refused naming the docketing, to the other lens as to the minter; on another section it lands, and so
// does a second open gap of the class on a section no ruling stands on.
func TestARulingOnASectionBarsThatSectionAlone(t *testing.T) {
	runDir := barRun(t)
	g, err := mintAbout(t, runDir, lensSeat, "section", "Method")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mintAbout(t, runDir, otherLens, "section", "Method"); err != nil {
		t.Fatalf("a second open gap of the class on a section no ruling stands on: %v", err)
	}
	d := ruledForAuthor(t, runDir, g, blueSeat)
	asSeat(t, runDir, otherLens, "register")
	if _, err := mintAbout(t, runDir, otherLens, "section", "Method"); err == nil || !strings.Contains(err.Error(), "docketing "+d) {
		t.Errorf("a mint of the class on the ruled section = %v, want refused naming docketing %s", err, d)
	}
	if _, err := mintAbout(t, runDir, otherLens, "section", "Results"); err != nil {
		t.Errorf("a mint of the class on another section: %v", err)
	}
}

// A RULING ON A GAP OF ANOTHER KIND BARS NO SECTION: a ruled gap about an inquiry names the inquiry's id,
// and a section headed by those words is another subject.
func TestARulingOnAnInquiryBarsNoSectionOfItsName(t *testing.T) {
	runDir := barRun(t)
	q := proposeInquiry(t, runDir, "whether costs rose")
	asSeat(t, runDir, blueSeat, "register")
	if out, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat, "--key", "H", "--quote", "We read the tables.",
		"--new", "We read the tables.\n\n## "+q+"\n\nThe question is open.", "--reason", "a section for the question"); err != nil {
		t.Fatalf("the heading: %v\n%s", err, out)
	}
	g, err := mintAbout(t, runDir, lensSeat, "inquiry", q)
	if err != nil {
		t.Fatal(err)
	}
	ruledForAuthor(t, runDir, g, blueSeat)
	asSeat(t, runDir, otherLens, "register")
	if _, err := mintAbout(t, runDir, otherLens, "section", q); err != nil {
		t.Errorf("a section gap where a ruled inquiry gap names the heading's words: %v", err)
	}
}

// A SECTION ASSEMBLY COMPOSES TAKES NO BAR: no act of a seat's rewrites it, so no act ends a tombstone on it.
func TestARulingOnAComposedSectionBarsNothing(t *testing.T) {
	const section = "Future research directions"
	runDir := barRun(t)
	g, err := mintAbout(t, runDir, lensSeat, "section", section)
	if err != nil {
		t.Fatal(err)
	}
	ruledForAuthor(t, runDir, g, blueSeat)
	asSeat(t, runDir, otherLens, "register")
	if _, err := mintAbout(t, runDir, otherLens, "section", section); err != nil {
		t.Errorf("a mint of the class on a ruled composed section: %v", err)
	}
}

// A RULING ON A GAP ABOUT A GAP BARS ITS CLASS ON THAT GAP ALONE: a mint of the class about the same gap
// is refused naming the docketing, about another gap it lands, and an open gap about a gap, unruled,
// bars none.
func TestARulingOnAGapAboutAGapBarsThatGapAlone(t *testing.T) {
	runDir := seatRun(t)
	g, other := mintGap(t, runDir, "under", barClass), mintGap(t, runDir, "other", "unsourced_claim")
	asSeat(t, runDir, otherLens, "register")
	g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
	if err != nil {
		t.Fatal(err)
	}
	const third = "red-lens-dark-side"
	asSeat(t, runDir, third, "register")
	if _, err := mintOnGap(t, runDir, third, "beside", g); err != nil {
		t.Fatalf("a second gap of the class about %s, none ruled: %v", g, err)
	}
	d := ruledForAuthor(t, runDir, g2, lensSeat)
	asSeat(t, runDir, third, "register")
	if _, err := mintOnGap(t, runDir, third, "again", g); err == nil || !strings.Contains(err.Error(), "docketing "+d) {
		t.Errorf("a mint of the class about the gap a ruling stands on = %v, want refused naming docketing %s", err, d)
	}
	if _, err := mintOnGap(t, runDir, third, "elsewhere", other); err != nil {
		t.Errorf("a mint of the class about another gap: %v", err)
	}
}

// THE ONE-GAP REFUSAL QUOTES THE GAP AS IT NOW READS: the standing gap's amended problem, never the
// mint's, is what the refused lens compares its own with.
func TestTheOneGapRefusalQuotesTheAmendedProblem(t *testing.T) {
	runDir := acceptRun(t)
	g, err := mintQuote(t, runDir, "G", acceptS+".")
	if err != nil {
		t.Fatal(err)
	}
	if out, err := amendGap(t, runDir, lensSeat, g, "--problem", "the quarter is not dated", "--reason", "narrower"); err != nil {
		t.Fatal(err, out)
	}
	out, err := mintQuote(t, runDir, "again", acceptS+".")
	heldRefusal(t, "a second gap of the class on the sentence", out, err, "the quarter is not dated", "amend --id "+g)
}

// A BUNCHED RUN'S REFUSAL SAYS WHAT A GAP'S TOKEN MARKS AS THE GAP NOW READS.
func TestABunchedRefusalQuotesTheAmendedProblem(t *testing.T) {
	runDir := acceptRun(t)
	var toks string
	for _, c := range [][2]string{{"G", barClass}, {"H", "unsourced_claim"}} {
		g, err := mintQuote(t, runDir, c[0], acceptS+".", "--class", c[1])
		if err != nil {
			t.Fatal(err)
		}
		if out, err := amendGap(t, runDir, lensSeat, g, "--problem", "restated "+c[0], "--reason", "narrower"); err != nil {
			t.Fatal(err, out)
		}
		toks = g
	}
	md := readReport(t, runDir)
	at := strings.Index(md, acceptS) + len(acceptS)
	run := md[at : at+strings.Index(md[at:], ".")]
	err := acceptEdit(t, runDir, "E", toks, "--quote", acceptS+run+".", "--new", "Costs rose in the first quarter. The rise was sharp"+run+".")
	if err == nil {
		t.Fatal("the bunched split applied")
	}
	for _, want := range []string{"restated G", "restated H"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("the refusal lacks %q: %v", want, err)
		}
	}
}
