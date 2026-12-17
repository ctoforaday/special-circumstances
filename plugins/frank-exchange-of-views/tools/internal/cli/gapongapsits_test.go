package cli

import (
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B46, A LENS THE AUTHOR: on a gap about a gap, in the epoch before the one that holds blue out, the
// remand blue's authorship refuses is admitted — both parties sit again — and --for-raiser lands; in
// the held-out epoch both are refused and --for-author lands.
func TestALensAuthorIsRemandedInTheEpochBeforeTheHeldOutOne(t *testing.T) {
	for _, c := range []struct {
		epoch  int
		answer string
		lands  bool
		want   string
	}{
		{4, "remand", true, ""},
		{4, "for-raiser", true, ""},
		{5, "remand", false, "a remand grants one more exchange"},
		{5, "for-raiser", false, "no lens sits after this ruling"},
		{5, "for-author", true, ""},
	} {
		t.Run(c.answer+" at epoch "+string(rune('0'+c.epoch)), func(t *testing.T) {
			runDir, g, g2, d2 := gapOnGapDocketed(t)
			if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "restated"); err != nil {
				t.Fatalf("the raiser's statement: %v\n%s", err, out)
			}
			storePlan(t, runDir, c.epoch, 6)
			conveneBench(t, runDir, g2)
			extra := []string{"--final"}
			if c.answer == "remand" {
				extra = []string{"--direction", "a reproduction"}
			}
			out, err := answerDocketing(t, runDir, d2, c.answer, extra...)
			if !c.lands {
				heldRefusal(t, "--"+c.answer, out, err, c.want, "Nothing was recorded")
			} else if err != nil {
				t.Fatalf("--%s refused: %v\n%s", c.answer, err, out)
			}
			want := "the defect"
			if c.lands && c.answer == "for-raiser" {
				want = "restated"
			}
			if got := openGap(t, runDir, g).Problem; got != want {
				t.Errorf("the gap under it reads %q, want %q", got, want)
			}
		})
	}
}

// T-B44: THE BENCH'S AMEND OF G AND THE AUTHOR'S ACCEPT LAND AFTER BLUE'S EDIT OF G'S SENTENCE, WITH THE
// READING ITS CLASS STANDS ON LAPSED. G is of a class a reading defines; blue rewords its sentence, so
// its raiser holds no standing reading of it. G keeps its id and its raiser.
func TestAGapOnAGapIsAppliedWithTheSubjectsReadingLapsed(t *testing.T) {
	for _, c := range amendingActs {
		t.Run(c.name, func(t *testing.T) {
			b := readingRunCast(t, rdReport, rdCited, rdBacked)
			b.mustRead(lensL, urlReading(rdU3, rdFree1, "refutes")...)
			out, err := b.plainMint(lensL, rdFree1, "claim_contradicts_source")
			if err != nil {
				t.Fatalf("the gap on a reading: %v\n%s", err, out)
			}
			g := out
			b.sit(otherLens)
			g2, err := mintOnGap(t, b.runDir, otherLens, "on-gap", g)
			if err != nil {
				t.Fatal(err)
			}
			d2 := docketNow(t, b.runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			if out, err := closingOn(t, b.runDir, otherLens, g2, "--problem", "restated"); err != nil {
				t.Fatalf("the raiser's statement: %v\n%s", err, out)
			}
			registerBlue(t, b.runDir)
			if out, err := run(t, "edit", "--run", b.runDir, "--seat-id", blueSeat, "--key", "RW", "--quote", "Volume recovered later",
				"--new", "Volume recovered slowly later", "--reason", "blue's wording"); err != nil {
				t.Fatalf("blue's reword: %v\n%s", err, out)
			}
			if _, err := b.plainMint(lensL, "Volume recovered slowly later in the year.", "claim_contradicts_source"); err == nil {
				t.Fatal("the raiser's reading of the sentence has not lapsed: a mint on it lands")
			}
			c.act(t, b.runDir, g2, d2)
			got := openGap(t, b.runDir, g)
			if got.Problem != "restated" || got.MintedBy != lensL || got.ID != g {
				t.Errorf("after %s the gap reads %s %q minted by %s", c.name, got.ID, got.Problem, got.MintedBy)
			}
		})
	}
}

// T-B9 (5): A DOCKET RULING IN A PETITION SITTING IS REFUSED: the hearing holds no docketing.
func TestAPetitionSittingRulesNoDocketing(t *testing.T) {
	runDir, _, d := positionsRun(t)
	if out, err := run(t, "motion", "petition", "file", "--run", runDir, "--seat-id", blueSeat, "--class", "safety",
		"--relief", "the bench rules whether the sentence may stand", "--reason", "it may harm a reader"); err != nil {
		t.Fatalf("the petition: %v\n%s", err, out)
	}
	asSeat(t, runDir, "judge", "register", "--occasion", "petition")
	out, err := answerDocketing(t, runDir, d, "for-author", "--final")
	heldRefusal(t, "a docket ruling in a petition sitting", out, err, d, "is not before this sitting", "Nothing was recorded")
}
