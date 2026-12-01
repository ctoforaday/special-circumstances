package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/bluedoc"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// A RAISER'S STATED SPAN IS BROKEN ONLY WHERE THE RECORD SAYS WHY (#1695 X21, §III.B4; seed 29 of the
// release fuzz, whose bench's --for-raiser was refused with the planner's raw "quoted span was not
// found"). Per act that can change the span the raiser's closing quotes, the act is refused by the freeze
// (roadsHold), or the later ruling for the raiser is refused naming the ruling that broke it
// (RaiserRulingSince) — never the planner's bare refusal.
func TestABrokenStatedSpanIsRefusedNamingItsCause(t *testing.T) {
	const steep = "Costs rose steeply across the first quarter."
	rawSpan := bluedoc.ErrMisQuote.Error()[:40]
	// twoGaps is acceptRun with G and H minted on acceptS.
	twoGaps := func(t *testing.T) (runDir, g, h string) {
		t.Helper()
		runDir = acceptRun(t)
		var err error
		if g, err = mintQuote(t, runDir, "G", acceptS+"."); err != nil {
			t.Fatal(err)
		}
		if h, err = mintQuote(t, runDir, "H", acceptS+".", "--class", otherClass); err != nil {
			t.Fatal(err)
		}
		return runDir, g, h
	}
	notRaw := func(t *testing.T, what, out string, err error) {
		t.Helper()
		if err != nil && strings.Contains(err.Error()+out, rawSpan) {
			t.Errorf("%s was refused with the planner's raw span error, naming no cause:\n%v\n%s", what, err, out)
		}
	}

	// THE BLUE ACTS ON THE SPAN, each held by the freeze from the raiser's closing on.
	for _, c := range []struct {
		name string
		act  func(t *testing.T, runDir, g string) (string, error)
	}{
		{"an edit over the span", func(t *testing.T, runDir, g string) (string, error) {
			return blueEditOf(t, runDir, "over", "", acceptS, "Costs rose a little across the first quarter")
		}},
		{"a cut of the span", func(t *testing.T, runDir, g string) (string, error) {
			// The sentence whole, its anchors with it: a cut takes them.
			rep := readReport(t, runDir)
			i := strings.Index(rep, acceptS)
			j := strings.Index(rep, freezeLater)
			return blueEditOf(t, runDir, "cut", "", strings.TrimSpace(rep[i:j]), "")
		}},
		{"a citation placed on the span", func(t *testing.T, runDir, g string) (string, error) {
			return run(t, "cite", "--run", runDir, "--seat-id", blueSeat, "--quote", acceptS+".",
				"--url", "https://costs/1", "--title", "Quarterly cost tables", "--reason", "table two gives the first quarter's rise")
		}},
		{"a computation placed on the span", func(t *testing.T, runDir, g string) (string, error) {
			return run(t, "compute", "--run", runDir, "--seat-id", blueSeat, "--quote", acceptS+".",
				"--dir", script(t, runDir, "rise.js", "console.log(3-1)"), "--reason", "the difference of the two quarters is computed", "--", "node", "rise.js")
		}},
		{"an edit answering the gap (its engagement)", func(t *testing.T, runDir, g string) (string, error) {
			return blueEditOf(t, runDir, "engage", g, acceptS, "Costs rose a little across the first quarter")
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			runDir, g, _ := twoGaps(t)
			d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			if out, err := redStates(t, runDir, g); err != nil {
				t.Fatalf("the raiser's closing: %v\n%s", err, out)
			}
			out, err := c.act(t, runDir, g)
			heldRefusal(t, c.name, out, err, d, g)
			conveneBench(t, runDir, g)
			out, err = answerDocketing(t, runDir, d, "for-raiser", "--final")
			notRaw(t, "--for-raiser after "+c.name, out, err)
			if err != nil {
				t.Errorf("--for-raiser after the freeze held %s: %v\n%s", c.name, err, out)
			}
		})
	}

	// A RETIRE OF A CITATION THE ROAD CARRIES: the raiser's text keeps the sentence's citation, and blue's
	// retire of it after the closing leaves the road no longer planning — held by the freeze.
	t.Run("a retire of a citation the road carries", func(t *testing.T) {
		runDir := acceptRun(t)
		if out, err := run(t, "cite", "--run", runDir, "--seat-id", blueSeat, "--quote", acceptS+".",
			"--url", "https://costs/1", "--title", "Quarterly cost tables", "--reason", "table two gives the first quarter's rise"); err != nil {
			t.Fatalf("the citation: %v\n%s", err, out)
		}
		g, err := mintQuote(t, runDir, "G", acceptS+".")
		if err != nil {
			t.Fatal(err)
		}
		cite := regexp.MustCompile(`<!--cite:[A-Z]-[0-9a-f]{8}-->`).FindString(readReport(t, runDir))
		if cite == "" {
			t.Fatalf("no citation token in the report:\n%s", readReport(t, runDir))
		}
		d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := redStates(t, runDir, g, "--quote", acceptS+".", "--new", acceptN+cite+"."); err != nil {
			t.Fatalf("the raiser's closing carrying the citation: %v\n%s", err, out)
		}
		id := strings.TrimSuffix(strings.TrimPrefix(cite, "<!--cite:"), "-->")
		out, err := run(t, "retire", "--run", runDir, "--seat-id", blueSeat, "--anchor", id, "--reason", "it does not hold")
		notRaw(t, "the retire", out, err)
		if err == nil {
			conveneBench(t, runDir, g)
			out, err = answerDocketing(t, runDir, d, "for-raiser", "--final")
			notRaw(t, "--for-raiser after the retire", out, err)
		}
	})

	// AN EARLIER RULING'S RETIRE: H is about the sentence's citation and its raiser's road retires it; H,
	// the docket's first, is ruled for its raiser, and G's road, which carries the citation, is refused
	// for the raiser naming H's docketing.
	t.Run("an earlier ruling's retire, both at impasse", func(t *testing.T) {
		runDir := acceptRun(t)
		if out, err := run(t, "cite", "--run", runDir, "--seat-id", blueSeat, "--quote", acceptS+".",
			"--url", "https://costs/1", "--title", "Quarterly cost tables", "--reason", "table two gives the first quarter's rise"); err != nil {
			t.Fatalf("the citation: %v\n%s", err, out)
		}
		cite := regexp.MustCompile(`<!--cite:[A-Z]-[0-9a-f]{8}-->`).FindString(readReport(t, runDir))
		id := strings.TrimSuffix(strings.TrimPrefix(cite, "<!--cite:"), "-->")
		g, err := mintQuote(t, runDir, "G", acceptS+".")
		if err != nil {
			t.Fatal(err)
		}
		out, err := runMint(t, "--run", runDir, "--seat-id", lensSeat, "--key", "H", "--class", otherClass,
			"--about-kind", "anchor", "--about", id, "--problem", "the source says otherwise", "--check-kind", "document",
			"--check", "c", "--severity", "medium", "--likelihood", "medium", "--impact", "medium")
		if err != nil {
			t.Fatalf("the gap about the citation: %v\n%s", err, out)
		}
		h := gapID(out)
		dh := docketNow(t, runDir, h, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := redStates(t, runDir, g, "--quote", acceptS+".", "--new", acceptN+cite+"."); err != nil {
			t.Fatalf("the raiser's closing on G carrying the citation: %v\n%s", err, out)
		}
		if out, err := redStates(t, runDir, h, "--retire"); err != nil {
			t.Fatalf("red's retire road on H: %v\n%s", err, out)
		}
		conveneBench(t, runDir, h, g)
		if out, err := answerDocketing(t, runDir, dh, "for-raiser", "--final"); err != nil {
			t.Fatalf("--for-raiser on H: %v\n%s", err, out)
		}
		out, err = answerDocketing(t, runDir, dg, "for-raiser", "--final")
		notRaw(t, "--for-raiser on G after H's retire", out, err)
		if err != nil {
			heldRefusal(t, "--for-raiser on G after H's retire", out, err, dh)
		}
	})

	// A SECTION GAP'S PAIR OVER ITS OPENING BLOCK, broken by an earlier ruling for the raiser of a gap on
	// that block's sentence: the section's for-raiser is refused naming that ruling.
	t.Run("an earlier ruling over a section gap's opening block", func(t *testing.T) {
		runDir := acceptRunOf(t, "# Costs\n\n## Findings\n\n"+sectionOpening+"\n\n"+sectionSecond+"\n")
		x, err := mintQuote(t, runDir, "X", sectionOpening)
		if err != nil {
			t.Fatal(err)
		}
		out, err := runMint(t, "--run", runDir, "--seat-id", lensSeat, "--key", "S", "--class", otherClass,
			"--about-kind", "section", "--about", "Findings", "--problem", "the section states no limits",
			"--check-kind", "document", "--check", "c", "--severity", "medium", "--likelihood", "medium", "--impact", "medium")
		if err != nil {
			t.Fatalf("the section gap: %v\n%s", err, out)
		}
		sg := gapID(out)
		dx := docketNow(t, runDir, x, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		ds := docketNow(t, runDir, sg, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		// X's marker stands on the block's sentence: the section's pair quotes it and carries it.
		xt := "<!--gap:" + x + "-->"
		open := strings.TrimSuffix(sectionOpening, ".")
		if out, err := closingOn(t, runDir, lensSeat, sg, "--quote", open+xt+".", "--new", "The findings stand within limits"+xt+"."); err != nil {
			t.Fatalf("the raiser's closing on the section gap: %v\n%s", err, out)
		}
		if out, err := closingOn(t, runDir, lensSeat, x, "--quote", sectionOpening, "--new", "The findings stand, as measured."); err != nil {
			t.Fatalf("the raiser's closing on X: %v\n%s", err, out)
		}
		conveneBench(t, runDir, x, sg)
		if out, err := answerDocketing(t, runDir, dx, "for-raiser", "--final"); err != nil {
			t.Fatalf("--for-raiser on X: %v\n%s", err, out)
		}
		out, err = answerDocketing(t, runDir, ds, "for-raiser", "--final")
		notRaw(t, "--for-raiser on the section gap", out, err)
		heldRefusal(t, "--for-raiser on the section gap", out, err, dx)
	})

	// A LENS'S AMEND OF ITS GAP CHANGES NO REPORT TEXT: the road stands, and for-raiser applies it.
	t.Run("the raiser's amend of its gap", func(t *testing.T) {
		runDir, g, _ := twoGaps(t)
		d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := redStates(t, runDir, g); err != nil {
			t.Fatalf("the raiser's closing: %v\n%s", err, out)
		}
		out, err := amendGap(t, runDir, lensSeat, g, "--acceptance-check", "the quarter's rise is stated as modest")
		notRaw(t, "the amend", out, err)
		conveneBench(t, runDir, g)
		out, err = answerDocketing(t, runDir, d, "for-raiser", "--final")
		notRaw(t, "--for-raiser after the amend", out, err)
	})

	// AN EARLIER RULING'S TEXT, at impasse: H is the docket's first, its raiser's text applies over the
	// span G's road quotes, and G's for-raiser is refused naming H's docketing.
	for _, c := range []struct {
		name string
		road []string
	}{
		{"an earlier ruling's text", []string{"--quote", acceptS + ".", "--new", steep}},
		{"an earlier ruling's cut", []string{"--quote", "The year opened badly. " + acceptS + ".", "--new", "The year opened badly."}},
	} {
		t.Run(c.name+", both at impasse", func(t *testing.T) {
			runDir, g, h := twoGaps(t)
			dh := docketNow(t, runDir, h, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			if out, err := redStates(t, runDir, g); err != nil {
				t.Fatalf("the raiser's closing on G: %v\n%s", err, out)
			}
			if out, err := redStates(t, runDir, h, c.road...); err != nil {
				t.Fatalf("the raiser's closing on H: %v\n%s", err, out)
			}
			conveneBench(t, runDir, h, g)
			if out, err := answerDocketing(t, runDir, dh, "for-raiser", "--final"); err != nil {
				t.Fatalf("--for-raiser on H: %v\n%s", err, out)
			}
			out, err := answerDocketing(t, runDir, dg, "for-raiser", "--final")
			notRaw(t, "--for-raiser on G after "+c.name, out, err)
			heldRefusal(t, "--for-raiser on G after "+c.name, out, err, dh)
		})
	}

	// AN EARLIER RULING BETWEEN A WINDOW CLOSING AND ITS DOCKETING: red states G's road in the window of
	// blue's close proposal; H, docketed at impasse, is ruled for its raiser over the same span before
	// the window ends; the window's docketing of G holds the road, and its for-raiser is refused naming H.
	t.Run("an earlier ruling between a window closing and its docketing", func(t *testing.T) {
		runDir, g, h := twoGaps(t)
		m := docketFile(t, runDir, blueSeat, g, "not a defect, and the lens will not close it")
		if out, err := redStates(t, runDir, g); err != nil {
			t.Fatalf("the raiser's closing in the window: %v\n%s", err, out)
		}
		dh := docketNow(t, runDir, h, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := redStates(t, runDir, h, "--quote", acceptS+".", "--new", steep); err != nil {
			t.Fatalf("the raiser's closing on H: %v\n%s", err, out)
		}
		conveneBench(t, runDir, h)
		if out, err := answerDocketing(t, runDir, dh, "for-raiser", "--final"); err != nil {
			t.Fatalf("--for-raiser on H: %v\n%s", err, out)
		}
		dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, m)
		conveneBench(t, runDir, g)
		out, err := answerDocketing(t, runDir, dg, "for-raiser", "--final")
		notRaw(t, "--for-raiser on G's window docketing", out, err)
		heldRefusal(t, "--for-raiser on G's window docketing", out, err, dh)
	})
}
