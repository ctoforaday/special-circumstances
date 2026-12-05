package cli

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// sectionReport is a report whose section "Findings" opens with sectionOpening, a second block after
// it, and a section after that.
const (
	sectionOpening = "The findings stand here."
	sectionSecond  = "A second paragraph follows."
	sectionOther   = "Volume recovered later."
)

// closingArgs is a closing by seat with args: a lens's closing on a gap about a section of blue's text —
// the boards' gaps — states that it states no text.
func closingArgs(seat string, args ...string) []string {
	out := append([]string{"closing"}, args...)
	if seatclass.RoleOfSeat(seat) == "lens" {
		out = append(out, "--no-text")
	}
	return out
}

// sectionDocketed is a section gap on "Findings", minted by lensSeat, docketed at impasse. heading is
// the section's heading line, without its marks; others are lenses cast beside lensSeat.
func sectionDocketed(t *testing.T, heading string, others ...string) (runDir, gap, docketing string) {
	t.Helper()
	runDir = acceptRunOf(t, "# Costs\n\n## "+heading+"\n\n"+sectionOpening+"\n\n"+sectionSecond+"\n\n## Elsewhere\n\n"+sectionOther+"\n")
	if len(others) > 0 {
		seedCastWith(t, runDir, append([]string{lensSeat}, others...)...)
	}
	out, err := runMint(t, "--run", runDir, "--seat-id", lensSeat,
		"--key", "S", "--class", "spec_underspecification", "--about-kind", "section", "--about", heading,
		"--problem", "the section states no limits of its findings",
		"--check-kind", "document", "--check", "the section states its limits",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium")
	if err != nil {
		t.Fatalf("the section gap: %v\n%s", err, out)
	}
	gap = gapID(out)
	return runDir, gap, docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
}

// T-B52 (the pair), T-B42 (the section's estoppel cell): A SECTION GAP'S RAISER STATES A PAIR AT ITS
// HEADING OR ITS OPENING BLOCK (§III.B0 "Sections"). The raiser's closing on a section gap docketed at impasse
// states a road — the pair planned within the section, at the heading (a heading the layout names: the
// opening block only) or the section's opening block — or --no-text; a pair elsewhere in the section,
// or outside it, is refused naming the section. The bench's for-raiser applies the pair as its edit,
// the heading's carrying the gap's marker.
func TestASectionGapsPairPlansWithinTheSection(t *testing.T) {
	for _, c := range []struct {
		name, heading string
		road          []string
		want          string // "" admitted; else the refusal's words
	}{
		{"the heading", "Findings", []string{"--quote", "Findings", "--new", "Findings and their limits"}, ""},
		{"the opening block", "Findings", []string{"--quote", sectionOpening, "--new", "The findings stand here, within their limits."}, ""},
		{"no text", "Findings", []string{"--no-text"}, ""},
		{"the section's second block", "Findings", []string{"--quote", sectionSecond, "--new", "A second paragraph states the limits."}, "opening block"},
		{"another section", "Findings", []string{"--quote", sectionOther, "--new", "Volume recovered within limits."}, "opening block"},
		{"no road", "Findings", nil, "exactly one of a road"},
		{"the heading made a paragraph", "Findings", []string{"--quote", "## Findings", "--new", "Findings and their limits"}, "holding the gap's marker"},
		{"a layout-fixed heading", "TL;DR", []string{"--quote", "TL;DR", "--new", "The short of it"}, "layout names"},
		{"a layout-fixed heading's opening block", "TL;DR", []string{"--quote", sectionOpening, "--new", "The findings stand here, within their limits."}, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			runDir, gap, _ := sectionDocketed(t, c.heading)
			out, err := closingOn(t, runDir, lensSeat, gap, c.road...)
			switch {
			case c.want == "" && err != nil:
				t.Fatalf("the raiser's closing stating %s was refused: %v\n%s", c.name, err, out)
			case c.want != "" && (err == nil || !strings.Contains(err.Error()+out, c.want)):
				t.Fatalf("the raiser's closing stating %s: want a refusal saying %q, got %v\n%s", c.name, c.want, err, out)
			}
		})
	}

	for _, c := range []struct {
		name string
		road []string
		want string // in the report after the ruling
	}{
		{"the heading", []string{"--quote", "Findings", "--new", "Findings and their limits"}, "## Findings and their limits"},
		{"the opening block", []string{"--quote", sectionOpening, "--new", "The findings stand within their limits."}, "The findings stand within their limits."},
	} {
		t.Run("for the raiser, "+c.name, func(t *testing.T) {
			runDir, gap, d := sectionDocketed(t, "Findings")
			if out, err := closingOn(t, runDir, lensSeat, gap, c.road...); err != nil {
				t.Fatalf("the raiser's closing: %v\n%s", err, out)
			}
			conveneBench(t, runDir, gap)
			if out, err := answerDocketing(t, runDir, d, "for-raiser", "--final"); err != nil {
				t.Fatalf("--for-raiser on a section gap: %v\n%s", err, out)
			}
			edits := benchActs(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT)
			if len(edits) != 1 {
				t.Fatalf("the bench wrote %d edits, want the raiser's pair as one", len(edits))
			}
			rep := readReport(t, runDir)
			if !strings.Contains(rep, c.want) {
				t.Errorf("the report does not carry the raiser's text %q:\n%s", c.want, rep)
			}
			if !strings.Contains(rep, "## Findings") || !strings.Contains(rep[strings.Index(rep, "## Findings"):], anchor.Token(gap)) {
				t.Errorf("the section gap's marker left its heading:\n%s", rep)
			}
			if g := gapOf(t, runDir, gap); g == nil || g.Open {
				t.Errorf("gap %s is open after a ruling for the raiser", gap)
			}
		})
	}
}

// A SECTION ASSEMBLY COMPOSES TAKES NO ROAD (§III.B0's inquiry row, #1942): the raiser's closing on a gap about
// one states nothing, and a --no-text or a pair there is refused; for-raiser is refused naming the
// composed section.
func TestAComposedSectionGapTakesNoRoad(t *testing.T) {
	runDir := acceptRun(t)
	out, err := runMint(t, "--run", runDir, "--seat-id", lensSeat,
		"--key", "C", "--class", "spec_underspecification", "--about-kind", "section", "--about", "Future research directions",
		"--problem", "the section omits a direction the evidence opens",
		"--check-kind", "document", "--check", "the direction is recorded",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium")
	if err != nil {
		t.Fatalf("a gap about a composed section: %v\n%s", err, out)
	}
	gap := gapID(out)
	d := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	for _, road := range [][]string{{"--no-text"}, {"--quote", acceptS + ".", "--new", acceptN + "."}} {
		if out, err := closingOn(t, runDir, lensSeat, gap, road...); err == nil || !strings.Contains(err.Error()+out, "takes none") {
			t.Errorf("the raiser's closing %v on a composed section's gap: want refused as taking none, got %v\n%s", road, err, out)
		}
	}
	if out, err := closingOn(t, runDir, lensSeat, gap); err != nil {
		t.Fatalf("the raiser's closing stating nothing on a composed section's gap: %v\n%s", err, out)
	}
	conveneBench(t, runDir, gap)
	if out, err := answerDocketing(t, runDir, d, "for-raiser", "--final"); err == nil || !strings.Contains(err.Error()+out, "assembly composes") {
		t.Errorf("--for-raiser on a composed section's gap: want refused naming the composed section, got %v\n%s", err, out)
	}
}

// T-B42's section cell: A SECTION GAP'S APPLIED PAIR ESTOPS ITS RAISER. The raiser states a pair over the
// section's opening block, blue's --accept applies it, and the raiser's mint quoting the applied text is
// refused as estoppel naming the section gap; another lens's mint over it lands.
func TestASectionGapsAppliedPairEstopsItsRaiser(t *testing.T) {
	const other = "red-lens-logic"
	const applied = "The findings stand here, within their limits."
	runDir, gap, _ := sectionDocketed(t, "Findings", other)
	if out, err := closingOn(t, runDir, lensSeat, gap, "--quote", sectionOpening, "--new", applied); err != nil {
		t.Fatalf("the raiser's closing on the section gap: %v\n%s", err, out)
	}
	if err := acceptEdit(t, runDir, "A", gap, "--accept"); err != nil {
		t.Fatalf("blue's accept of the section gap's pair: %v\n%s", err, readReport(t, runDir))
	}
	if rep := readReport(t, runDir); !strings.Contains(rep, applied) {
		t.Fatalf("the accept did not apply the pair:\n%s", rep)
	}
	mintOver := func(seat, key string) error {
		_, err := runAt(t, "mint", "--run", runDir, "--seat-id", seat,
			"--key", key, "--class", "false_universal", "--quote", applied,
			"--problem", "this sentence overclaims", "--check-kind", "document", "--check", "c",
			"--severity", "medium", "--likelihood", "medium", "--impact", "medium")
		return err
	}
	if err := mintOver(lensSeat, "R1"); err == nil || !strings.Contains(err.Error(), "estoppel") || !strings.Contains(err.Error(), gap) {
		t.Errorf("the raiser's mint over its applied section pair: want estoppel naming %s, got %v", gap, err)
	}
	if out, err := run(t, "register", "--run", runDir, "--seat-id", other); err != nil {
		t.Fatalf("register %s: %v\n%s", other, err, out)
	}
	if err := mintOver(other, "R2"); err != nil {
		t.Errorf("another lens's mint over the applied section pair was refused: %v", err)
	}
}

// AN EDIT THAT DOES WHAT THE RAISER'S SECTION PAIR DOES LEAVES IT STANDING (record.RaiserTextApplied's section
// arm): blue's own edit of the opening block into the raiser's words lands through the freeze, and the
// ruling for the raiser then applies nothing more.
func TestBluesEditDoingTheSectionPairLeavesItApplied(t *testing.T) {
	const applied = "The findings stand here, within their limits."
	runDir, gap, d := sectionDocketed(t, "Findings")
	if out, err := closingOn(t, runDir, lensSeat, gap, "--quote", sectionOpening, "--new", applied); err != nil {
		t.Fatalf("the raiser's closing: %v\n%s", err, out)
	}
	if out, err := blueEditOf(t, runDir, "same", gap, sectionOpening, applied); err != nil {
		t.Fatalf("blue's edit doing the raiser's pair was refused by the freeze: %v\n%s", err, out)
	}
	conveneBench(t, runDir, gap)
	if out, err := answerDocketing(t, runDir, d, "for-raiser", "--final"); err != nil {
		t.Fatalf("--for-raiser after blue applied the pair itself: %v\n%s", err, out)
	}
	if n := len(benchActs(t, runDir, recordpb.EventType_EVENT_TYPE_BLUE_EDIT)); n != 0 {
		t.Errorf("the bench wrote %d edits over text that already stood, want none", n)
	}
}

// THE CLOSING'S REFUSAL NAMES NO ROAD OF BLUE'S. The pair is planned by blue's accept, whose refusals
// teach blue's cut and retire; a lens has neither, so the closing states the fact — the anchor and its
// sentence, or the anchor left bare — and the lens's own roads: another pair, or --no-text.
func TestTheClosingsPairRefusalNamesOnlyTheLensesRoads(t *testing.T) {
	runDir := acceptRun(t)
	cite := citeSentence(t, runDir, "The year opened badly.", "https://costs/1")
	gap, err := mintQuote(t, runDir, "G", acceptS)
	if err != nil {
		t.Fatal(err)
	}
	docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	for _, c := range []struct{ name, quote, new, want string }{
		{"a dropped citation", "The year opened badly. " + acceptS, "Costs rose a little", "the span carries citation " + anchor.Token(cite)},
		{"a bared marker", acceptS, ".", "leaves " + anchor.Token(gap) + " bare"},
	} {
		out, err := closingOn(t, runDir, lensSeat, gap, "--quote", c.quote, "--new", c.new)
		if err == nil || !strings.Contains(err.Error()+out, c.want) {
			t.Errorf("%s: want a refusal saying %q, got %v\n%s", c.name, c.want, err, out)
			continue
		}
		for _, road := range []string{"cut its sentence", "cut it whole", "retire it", "--anchor", "--old"} {
			if strings.Contains(err.Error()+out, road) {
				t.Errorf("%s: the refusal names %q, which no lens does: %v", c.name, road, err)
			}
		}
	}
}
