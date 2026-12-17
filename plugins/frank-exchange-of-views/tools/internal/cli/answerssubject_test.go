package cli

import (
	"regexp"
	"strings"
	"testing"
)

// subjectReport is the report the subject check's rows are driven on: a sentence gap's sentence beside
// a sibling, and a section with sentences of its own.
const subjectReport = "# Costs\n\n## Findings\n\nThe cost is high. The sky is blue.\n\n## Method\n\nCats purr loudly. Dogs bark often. Birds sing early.\n"

// AN ACT ANSWERS ONLY A GAP WHOSE SUBJECT IT CHANGES (§III.B1; lead rulings 2026-11-28): each row of
// §III.B0's "Acts that change S" column lands an answer, and an act on a sibling site of the defect
// is refused naming why. The reason rule (#267) refuses an edit whose reason names a gap only where the
// edit changes that gap's subject and names no answer: a sweep whose reason names the gap it mirrors
// lands answering none.
func TestAnActAnswersOnlyAGapWhoseSubjectItChanges(t *testing.T) {
	runDir := seatRunReport(t, subjectReport)
	onCost, err := mintQuote(t, runDir, "cost", "The cost is high.")
	if err != nil {
		t.Fatal(err)
	}
	onDogs, err := mintQuote(t, runDir, "dogs", "Dogs bark often.")
	if err != nil {
		t.Fatal(err)
	}
	onMethod := mintAboutKind(t, runDir, "method", "section", "Method")
	registerBlue(t, runDir)

	blue := func(args ...string) (string, error) {
		t.Helper()
		return run(t, append([]string{args[0], "--run", runDir, "--seat-id", blueSeat}, args[1:]...)...)
	}
	lands := func(what string, out string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v\n%s", what, err, out)
		}
	}
	refused := func(what string, out string, err error, want string) {
		t.Helper()
		if err == nil || !strings.Contains(err.Error()+out, want) {
			t.Fatalf("%s = %v; want refused naming %q\n%s", what, err, want, out)
		}
	}

	// A sweep of a sibling site answers no gap: named, it is refused; its reason may name the gap.
	out, err := blue("edit", "--key", "sweep", "--quote", "The sky is blue.", "--new", "The sky is grey", "--answers", onCost, "--reason", "the same overclaim")
	refused("a sweep naming the gap it mirrors", out, err, "changes nothing "+onCost+" is about")
	out, err = blue("edit", "--key", "sweep", "--quote", "The sky is blue.", "--new", "The sky is grey", "--reason", "the sibling of "+onCost)
	lands("a sweep whose reason names the gap it mirrors", out, err)

	// An edit changing a gap's subject whose reason names it names it as its answer.
	out, err = blue("edit", "--key", "dogs", "--quote", "Dogs bark often.", "--new", "Dogs bark at night", "--reason", "fixes "+onDogs)
	refused("an edit of a gap's sentence whose reason names it", out, err, "--answers is empty")

	// Every gap the reason names is asked, the one it mirrors first or not.
	out, err = blue("edit", "--key", "dogs2", "--quote", "Dogs bark often.", "--new", "Dogs bark at night", "--reason", "as at "+onCost+", fixes "+onDogs)
	refused("an edit whose reason names its gap after another", out, err, "--reason names gap "+onDogs)

	// An addition at the sentence answers it (R-MEETS), its words unchanged.
	out, err = blue("edit", "--key", "add", "--quote", "The cost is high<!--gap:"+onCost+"-->.", "--new", "The cost is high<!--gap:"+onCost+"-->. It was measured twice.", "--answers", onCost, "--reason", "the measurement backs it")
	lands("an addition at the gap's sentence", out, err)

	// An edit meeting the section answers the gap about it.
	out, err = blue("edit", "--key", "method", "--quote", "Birds sing early.", "--new", "Birds sing at dawn.", "--answers", onMethod, "--reason", "the method states its hour")
	lands("an edit in the section", out, err)

	// A computation placed in the section answers the gap about it (R-SECTION); one placed elsewhere does not.
	dir := script(t, runDir, "purr.js", "console.log(1)")
	out, err = blue("compute", "--quote", "Cats purr loudly.", "--dir", dir, "--answers", onMethod, "--reason", "the loudness is measured", "--", "node", "purr.js")
	lands("a computation in the section", out, err)
	out, err = blue("compute", "--quote", "The sky is grey.", "--dir", dir, "--answers", onMethod, "--reason", "the colour is measured", "--", "node", "purr.js")
	refused("a computation outside the section", out, err, "changes nothing "+onMethod+" is about")

	// A retire of an anchor standing in the gap's sentence answers it (R-RETIRE); one of an anchor
	// elsewhere does not.
	withFetcher(t, &fakeFetcher{resp: map[string][]byte{
		"https://costs/1": []byte("<html>the cost is high</html>"),
		"https://sky/1":   []byte("<html>the sky is grey</html>"),
	}})
	cite := func(quote, url string) string {
		t.Helper()
		out, err := blue("cite", "--quote", quote, "--url", url, "--title", "Cost tables", "--reason", "table two")
		lands("cite "+quote, out, err)
		return regexp.MustCompile(`C-[0-9a-f]{8}`).FindString(out)
	}
	onSentence, elsewhere := cite("The cost is high.", "https://costs/1"), cite("The sky is grey.", "https://sky/1")
	out, err = blue("retire", "--anchor", elsewhere, "--answers", onCost, "--reason", "it does not hold")
	refused("a retire of an anchor off the gap's sentence", out, err, "changes nothing "+onCost+" is about")
	out, err = blue("retire", "--anchor", onSentence, "--answers", onCost, "--reason", "it does not hold")
	lands("a retire of an anchor in the gap's sentence", out, err)

	// A citation outside the section does not answer the gap about it.
	out, err = blue("cite", "--quote", "The sky is grey.", "--url", "https://sky/1", "--title", "Cost tables", "--reason", "table two", "--answers", onMethod)
	refused("a citation outside the section", out, err, "changes nothing "+onMethod+" is about")

	// A cut of the gap's sentence answers it (R-CUT).
	out, err = blue("edit", "--key", "cut", "--quote", "Dogs bark often.", "--new", "", "--answers", onDogs, "--reason", "the claim is unsupported")
	lands("a cut of the gap's sentence", out, err)
}

// A SECTION GAP IS ANSWERED BY ITS STAMPS ALONE: an edit in the section lists the section's token in
// `reopened`, and a cut of the section lists it in `removed_anchors`; R-MEETS reads no sentence there.
// Each row is driven on its own section, so deleting either row fails its case.
func TestASectionGapIsAnsweredByAnEditInItOrACutOfIt(t *testing.T) {
	runDir := seatRunReport(t, "# Costs\n\n## Findings\n\nThe cost is high.\n\n## Method\n\nCats purr loudly.\n\n## Limits\n\nDogs bark often.\n")
	onMethod := mintAboutKind(t, runDir, "method", "section", "Method")
	onLimits := mintAboutKind(t, runDir, "limits", "section", "Limits")
	registerBlue(t, runDir)
	blue := func(args ...string) (string, error) {
		t.Helper()
		return run(t, append([]string{args[0], "--run", runDir, "--seat-id", blueSeat}, args[1:]...)...)
	}
	if out, err := blue("edit", "--key", "in", "--quote", "Cats purr loudly.", "--new", "Cats purr at dusk.", "--answers", onMethod, "--reason", "the method states its hour"); err != nil {
		t.Fatalf("an edit in the section (reopened): %v\n%s", err, out)
	}
	rep := readReport(t, runDir)
	i := strings.Index(rep, "## Limits")
	if i < 0 {
		t.Fatalf("no Limits section:\n%s", rep)
	}
	section := strings.TrimRight(rep[i:], "\n")
	if out, err := blue("edit", "--key", "cut", "--quote", section, "--new", "", "--answers", onLimits, "--reason", "the limits are stated elsewhere"); err != nil {
		t.Fatalf("a cut of the section (removed_anchors): %v\n%s", err, out)
	}
}

// THE REASON RULE ASKS ONLY AN EDIT NAMING NO ANSWER (#267, narrowed 2026-11-28): two gaps stand on one
// sentence; an edit of it answering one may name the other in its reason, and one answering none is
// refused naming the gap its reason names.
func TestTheReasonRuleAsksOnlyAnEditNamingNoAnswer(t *testing.T) {
	runDir := seatRunReport(t, subjectReport)
	g1, err := mintQuote(t, runDir, "one", "The cost is high.")
	if err != nil {
		t.Fatal(err)
	}
	g2, err := mintQuote(t, runDir, "two", "The cost is high.", "--class", otherClass)
	if err != nil {
		t.Fatal(err)
	}
	registerBlue(t, runDir)
	blue := func(args ...string) (string, error) {
		t.Helper()
		return run(t, append([]string{args[0], "--run", runDir, "--seat-id", blueSeat}, args[1:]...)...)
	}
	out, err := blue("edit", "--key", "none", "--quote", "The cost is high.", "--new", "The cost is moderate", "--reason", "also settles "+g2)
	if err == nil || !strings.Contains(err.Error()+out, "--answers is empty") {
		t.Fatalf("an edit of both gaps' sentence naming no answer, its reason naming %s = %v; want refused\n%s", g2, err, out)
	}
	if out, err := blue("edit", "--key", "one", "--quote", "The cost is high.", "--new", "The cost is moderate", "--answers", g1, "--reason", "also settles "+g2); err != nil {
		t.Fatalf("an edit answering %s whose reason names %s: %v\n%s", g1, g2, err, out)
	}
}
