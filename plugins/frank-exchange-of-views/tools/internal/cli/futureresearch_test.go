package cli

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/report"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/repotree"
)

// pluginText is a text the plugin ships, read as the seat is handed it, its line wrapping undone.
func pluginText(t *testing.T, path ...string) string {
	t.Helper()
	p, err := repotree.Plugin(path...)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	return flat(string(b))
}

func flat(s string) string { return strings.Join(strings.Fields(s), " ") }

// says fails a text that lacks any of the phrases.
func says(t *testing.T, where, text string, phrases ...string) {
	t.Helper()
	for _, p := range phrases {
		if !strings.Contains(flat(text), p) {
			t.Errorf("%s does not say %q:\n%s", where, p, text)
		}
	}
}

// A SEAT IS TOLD THE SAME TWO REASONS TO DECLINE, AND THE SAME LIMIT, WHEREVER IT MEETS THE FATE: in
// the meaning the record holds, in the item that asks blue or the synthesizer for a fate, in the line
// that holds a PASS, in the refusal of a fate with no reason, and on the pages of the acts that record
// a fate and check one. Each is read as the seat is shown it.
func TestTheFatesReadOneWayWhereverASeatMeetsThem(t *testing.T) {
	declines := []string{"does not need it", "another inquiry", "now asks it", "never declined unless another", "not itself declined, asks it", "it may be declined whatever came of it"}

	meaning, err := recordpb.EnumValueDoc(recordpb.InquiryStatus_INQUIRY_STATUS_DECLINED.Descriptor().Values().ByNumber(recordpb.InquiryStatus_INQUIRY_STATUS_DECLINED.Number()))
	if err != nil {
		t.Fatal(err)
	}
	says(t, "the meaning of `declined`", meaning, declines...)

	runDir := newRun(t)
	writeReport(t, runDir, "# On 91\n\n## TL;DR\n\n91 is 7 x 13.\n")
	registerBlue(t, runDir)
	if _, err := run(t, "inquiry", "propose", "--run", runDir, "--seat-id", blueSeat, "--question", "whether 91 is prime", "--hypothesis", "it is not"); err != nil {
		t.Fatal(err)
	}
	for _, seat := range []string{blueSeat, "blue-synthesize"} {
		if _, err := run(t, "register", "--run", runDir, "--seat-id", seat); err != nil {
			t.Fatal(err)
		}
		w, err := record.WorkOfSeat(runtest.Open(t, runDir), "blue", seat)
		if err != nil {
			t.Fatal(err)
		}
		i := slices.IndexFunc(w.Sitting.Open, func(it record.Item) bool { return it.Kind == record.ItemKind(record.BlockerOpenInquiry) })
		if i < 0 {
			t.Fatalf("%s holds no item on the open inquiry: %+v", seat, w.Sitting.Open)
		}
		says(t, seat+"'s item", w.Sitting.Open[i].What, declines...)
		says(t, seat+"'s item", w.Sitting.Open[i].What, "`deferred` where the question needs it and it was not tried to an answer", "needs it and it was tried without an answer", "its one prediction held or failed")
	}
	registerChairOnce(t, runDir)
	out, err := run(t, "verdict", "--run", runDir, "--seat-id", "red-chair")
	if err == nil {
		t.Fatalf("a PASS over an open inquiry was recorded:\n%s", out)
	}
	says(t, "the refusal of a PASS over an open inquiry", err.Error(), declines...)
	_, err = runAt(t, "inquiry", "record", "--run", runDir, "--seat-id", blueSeat, "--id", "Q1", "--as", "declined")
	if err == nil {
		t.Fatal("a declined inquiry with no reason was recorded")
	}
	says(t, "the refusal of a declined fate with no reason", err.Error(), declines...)

	says(t, "the page of the act that records a fate", help(t, "inquiry", "record", "--help", "--seat-id", blueSeat), declines...)
	says(t, "the page of the act that checks one", help(t, "inquiry", "check", "--help", "--seat-id", record.InquiryOwner()), declines...)
}

// ONE PREDICTION PER HYPOTHESIS, AND THE SPLIT OF ONE THAT HOLDS MORE, stand wherever a seat writes a
// hypothesis, its fate or its check: the three acts' pages, and the prompts of the seats that open the
// research. (The other engine's prompts are read in enginegen's py_test.go, promptsStateTheOpening.)
func TestAHypothesisMakesOnePredictionWhereverOneIsWritten(t *testing.T) {
	const one = "one that could turn out true or false by itself"
	split := []string{"propose each prediction as an inquiry of its own", "record the joined inquiry `declined`, as asked piece by piece", "A clause nobody tested is no contradiction"}
	propose := help(t, "inquiry", "propose", "--help", "--seat-id", blueSeat)
	says(t, "the proposal page", propose, "ONE HYPOTHESIS MAKES ONE PREDICTION", one, "the fate that declines that inquiry names the gap")
	says(t, "the proposal page", propose, split...)
	fate := help(t, "inquiry", "record", "--help", "--seat-id", blueSeat)
	says(t, "the fate page", fate, "`refuted` where its one prediction failed")
	says(t, "the fate page", fate, split...)
	says(t, "the check page", help(t, "inquiry", "check", "--help", "--seat-id", record.InquiryOwner()),
		"Where one clause held and another failed, the fix is the split", "never the word `refuted`")
	for _, seat := range []string{"frontier", "blue-lane-1", "blue-lane-3"} {
		says(t, "the "+seat+" prompt", pluginText(t, "tests", "simulator", "testdata", "prompt-"+seat+".golden"), one, "cannot say that half of a hypothesis held")
	}
}

// THE SYNTHESIZER MAY PROPOSE AN INQUIRY TO SPLIT ONE, in its prompt and its constitution alike, and
// neither says it proposes none.
func TestTheSynthesizerIsToldItMaySplit(t *testing.T) {
	for _, c := range [][]string{
		{"tests", "simulator", "testdata", "prompt-blue-synthesize.golden"},
		{"agents", "blue-synthesizer.md"},
		{"agents-claude", "blue-synthesizer.md"},
	} {
		text := pluginText(t, c...)
		says(t, strings.Join(c, "/"), text, "propose each as an inquiry of its own, record the fate each one had, and decline the joined one as asked piece by piece")
		if strings.Contains(text, "proposes none") || strings.Contains(text, "propose none") {
			t.Errorf("%s still says the synthesizer proposes no inquiry", strings.Join(c, "/"))
		}
	}
}

// OPEN QUESTIONS HOLDS WHAT NOBODY TOOK UP, so the two sections that carry unanswered questions hold
// different ones: both seats that write the section are told so.
func TestOpenQuestionsHoldsWhatNobodyTookUp(t *testing.T) {
	for _, seat := range []string{"blue-synthesize", "blue-respond"} {
		says(t, "the "+seat+" prompt", pluginText(t, "tests", "simulator", "testdata", "prompt-"+seat+".golden"),
			"answers raise and nobody took up", " question the research took up is never listed there alone")
	}
}

// A JOINED HYPOTHESIS IS SPLIT WITH THE ACTS THE SEATS HAVE, and the split passes its check. The seat
// proposes each prediction, records what became of each, and declines the joined inquiry; the lens's
// check of it, and of the two that replaced it, stands, and the report prints each once, in the section
// of its fate. The synthesizer splits before any lens has sat. Blue's responding seat splits to answer
// the logic lens's gap about the joined inquiry, and the declining fate is what names that gap.
func TestAJoinedHypothesisIsSplitAndDeclined(t *testing.T) {
	for _, c := range []struct {
		seat string
		gap  bool
	}{{"blue-synthesize", false}, {blueSeat, true}} {
		t.Run(c.seat, func(t *testing.T) { splitsAndDeclines(t, c.seat, c.gap) })
	}
}

func splitsAndDeclines(t *testing.T, blue string, gap bool) {
	t.Helper()
	runDir := newRun(t)
	writeReport(t, runDir, "# On 91\n\n## TL;DR\n\n91 is 7 x 13.\n")
	logic := record.InquiryOwner()
	sit := func(seat string) {
		t.Helper()
		if _, err := run(t, "register", "--run", runDir, "--seat-id", seat); err != nil {
			t.Fatalf("register %s: %v", seat, err)
		}
	}
	act := func(args ...string) string {
		t.Helper()
		out, err := runAt(t, append(args, "--run", runDir)...)
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return out
	}
	sit(blue)
	act("inquiry", "propose", "--seat-id", blue, "--question", "whether a Fermat test settles 91", "--hypothesis", "it passes in base 3 and in base 2")
	act("inquiry", "record", "--seat-id", blue, "--id", "Q1", "--as", "refuted", "--reason", "it passes in base 3 and fails in base 2")
	sit("red-chair")
	sit(logic)
	deliverIfOwed(t, runDir, logic)
	if gap {
		act("mint", "--seat-id", logic, "--key", "G1", "--class", "false_universal", "--about-kind", "inquiry", "--about", handleText(t, runDir, "Q1"),
			"--problem", "one of its two predictions held", "--fix", "each prediction stands as a question of its own", "--check-kind", "document", "--check", "each prediction has its own row",
			"--severity", "medium", "--likelihood", "medium", "--impact", "medium")
	}

	sit(blue)
	act("inquiry", "propose", "--seat-id", blue, "--question", "whether 91 passes a Fermat test in base 3", "--hypothesis", "it does")
	act("inquiry", "record", "--seat-id", blue, "--id", "Q2", "--as", "confirmed", "--reason", "3^90 leaves 1")
	act("inquiry", "propose", "--seat-id", blue, "--question", "whether 91 passes a Fermat test in base 2", "--hypothesis", "it does so too")
	act("inquiry", "record", "--seat-id", blue, "--id", "Q3", "--as", "refuted", "--reason", "2^90 leaves 64")
	decline := []string{"inquiry", "record", "--seat-id", blue, "--id", "Q1", "--as", "declined",
		"--reason", "asked in two pieces: whether 91 passes in base 3, and whether it passes in base 2"}
	if gap {
		decline = append(decline, "--answers", handleText(t, runDir, "G1"))
	}
	act(decline...)

	sit(logic)
	deliverIfOwed(t, runDir, logic)
	if gap {
		act("close", "--seat-id", logic, "--id", handleText(t, runDir, "G1"), "--as", "repaired", "--reason", "the check holds", "--verified-against", "the report", "--verified-by", logic, "--verified-with", "show inquiries")
	}
	for _, q := range []string{"Q1", "Q2", "Q3"} {
		act("inquiry", "check", "--seat-id", logic, "--id", q, "--reason", "the row says what the report's division shows")
	}
	out, err := run(t, "show", "inquiries", "--json", "--run", runDir, "--seat-id", logic)
	if err != nil {
		t.Fatal(err)
	}
	var got record.InquiriesJSON
	if err := json.Unmarshal([]byte(out), &got); err != nil || len(got.Inquiries) != 3 {
		t.Fatalf("show inquiries --json: %v\n%s", err, out)
	}
	for _, q := range got.Inquiries {
		if q.State != record.InquirySound {
			t.Errorf("inquiry %s stands %q after its check, want %q", q.ID, q.State, record.InquirySound)
		}
	}
	by := layoutByHeading(t, runDir)
	for heading, want := range map[string][]string{
		"Research areas":          {"in base 3\n", "in base 2\n"},
		"Alternatives considered": {"whether a Fermat test settles 91\n"},
	} {
		if n := strings.Count(by[heading].Text, "**Question:**"); n != len(want) {
			t.Errorf("%s holds %d question(s), want %d:\n%s", heading, n, len(want), by[heading].Text)
		}
		for _, w := range want {
			if !strings.Contains(by[heading].Text, w) {
				t.Errorf("%s does not hold %q:\n%s", heading, w, by[heading].Text)
			}
		}
	}
}

func layoutByHeading(t *testing.T, runDir string) map[string]report.LayoutSection {
	t.Helper()
	l, err := report.Layout(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]report.LayoutSection{}
	for _, s := range l.Sections {
		by[s.Heading] = s
	}
	return by
}

// THE RISK MATRIX SHIPS WHILE A GAP IS OPEN AND NOT OTHERWISE, and every reader of the layout tells it
// the same way: the assembled report.md and its table of contents, the operator's listing, its --json
// form, and a selection by text or by quote. Its name is the tool's in both states, so a gap about it
// is refused in both.
func TestTheRiskMatrixShipsOnlyWhileAGapIsOpen(t *testing.T) {
	runDir := newRun(t)
	writeReport(t, runDir, "# On 91\n\n## TL;DR\n\n91 is 7 x 13.\n")
	operator := func(args ...string) string {
		t.Helper()
		out, err := run(t, append([]string{"ops", "assembled", "--run", runDir, "--seat-id", "operator"}, args...)...)
		if err != nil {
			t.Fatalf("ops assembled %v: %v\n%s", args, err, out)
		}
		return out
	}
	check := func(state string, open bool) {
		t.Helper()
		docs, err := shippedDocs(runtest.Open(t, runDir))
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range docs {
			if d.File != report.FileReport {
				continue
			}
			if got := strings.Contains(d.Body, "## Risk matrix\n"); got != open {
				t.Errorf("%s: report.md holds the heading = %v, want %v:\n%s", state, got, open, d.Body)
			}
			// Nothing else names it: no contents line, and no link to a heading that is not there.
			if !open && strings.Contains(strings.ToLower(d.Body), "risk") {
				t.Errorf("%s: report.md still speaks of a risk matrix:\n%s", state, d.Body)
			}
		}
		if got := !strings.Contains(operator(), "`## Risk matrix` — NOT IN THE SET"); got != open {
			t.Errorf("%s: the operator's listing says it ships = %v, want %v", state, got, open)
		}
		if s := layoutByHeading(t, runDir)["Risk matrix"]; s.Ships != open || (s.Text != "") != open {
			t.Errorf("%s: the layout's row is %+v, want ships %v", state, s, open)
		}
		for _, sel := range [][]string{{"--match", "risk matrix"}, {"--quote", "Risk matrix"}} {
			// A selection reads a row's heading too, so it finds the row in both states, and the row says
			// whether it ships.
			var got report.LayoutJSON
			if err := json.Unmarshal([]byte(operator(sel...)), &got); err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(got.Sections, func(s report.LayoutSection) bool { return s.Heading == "Risk matrix" })
			if i < 0 || got.Sections[i].Ships != open || (got.Sections[i].Text != "") != open {
				t.Errorf("%s: %v does not find the row with ships %v: %+v", state, sel, open, got.Sections)
			}
		}
		out, err := run(t, "mint", "--run", runDir, "--seat-id", lensSeat, "--key", "about-"+state, "--class", "spec_underspecification",
			"--about-kind", "section", "--about", "Risk matrix", "--problem", "p", "--check-kind", "document", "--check", "c",
			"--severity", "low", "--likelihood", "low", "--impact", "low")
		if err == nil || !strings.Contains(err.Error(), "the tool composes") {
			t.Errorf("%s: a gap about the Risk matrix: want it refused as the tool's section, got %v\n%s", state, err, out)
		}
	}
	registerChairOnce(t, runDir)
	registerLensOnce(t, runDir)
	check("no gap ever opened", false)
	id := mintGap(t, runDir, "G1", "spec_underspecification")
	check("a gap open", true)
	lensRereads(t, runDir)
	if out, err := runAt(t, "close", "--run", runDir, "--seat-id", lensSeat, "--id", id, "--as", "not_a_defect", "--reason", "the check holds", "--verified-against", "the report", "--verified-by", lensSeat, "--verified-with", "show report"); err != nil {
		t.Fatalf("close: %v\n%s", err, out)
	}
	check("the gap closed", false)
}

// EACH EMPTY INQUIRY SECTION SAYS ONE THING, THAT ITS OWN LIST IS EMPTY, which is true beside a full
// Open questions section and a body that weighs options of its own. Read in the shipped report.md, for
// a record that holds no inquiry and for each fate alone, over every section that fate leaves empty.
func TestAnEmptyInquirySectionSpeaksOnlyOfItsOwnList(t *testing.T) {
	empty := map[string]string{
		"Research areas":             "No question is listed separately here.",
		"Future research directions": "No question taken up here was kept for later research.",
		"Alternatives considered":    "No question taken up here was set aside.",
	}
	for _, fate := range append([]string{""}, record.InquiryStatusNames()...) {
		t.Run("fate "+fate, func(t *testing.T) {
			runDir := newRun(t)
			writeReport(t, runDir, "# On 91\n\n## TL;DR\n\n91 is 7 x 13.\n\n## Options\n\nA sieve was weighed and set aside.\n\n## Open questions\n\nWhether 13 divides 1001.\n")
			registerBlue(t, runDir)
			if fate != "" {
				if _, err := run(t, "inquiry", "propose", "--run", runDir, "--seat-id", blueSeat, "--question", "whether 91 is prime", "--hypothesis", "it is not"); err != nil {
					t.Fatal(err)
				}
				if _, err := runAt(t, "inquiry", "record", "--run", runDir, "--seat-id", blueSeat, "--id", "Q1", "--as", fate, "--reason", "r"); err != nil {
					t.Fatal(err)
				}
			}
			docs, err := shippedDocs(runtest.Open(t, runDir))
			if err != nil {
				t.Fatal(err)
			}
			md := docs[0].Body
			says(t, "report.md", md, "A sieve was weighed and set aside.", "Whether 13 divides 1001.")
			held := 0
			for heading, sentence := range empty {
				_, rest, found := strings.Cut(md, "## "+heading+"\n")
				if !found {
					t.Fatalf("report.md holds no `## %s`:\n%s", heading, md)
				}
				body, _, _ := strings.Cut(rest, "\n## ")
				if strings.Contains(body, "**Question:** whether 91 is prime") {
					held++
					if strings.Contains(body, sentence) {
						t.Errorf("%s holds a row and says it is empty:\n%s", heading, body)
					}
					continue
				}
				if got := strings.TrimSpace(body); got != sentence {
					t.Errorf("an empty %s reads %q, want %q alone", heading, got, sentence)
				}
			}
			if want := 1; fate != "" && held != want || fate == "" && held != 0 {
				t.Errorf("the inquiry prints in %d section(s)", held)
			}
			for _, gone := range []string{"No approach", "nothing remains", "no open gaps"} {
				if strings.Contains(md, gone) {
					t.Errorf("report.md says %q:\n%s", gone, md)
				}
			}
		})
	}
}

// A FATE ANSWERS A GAP ABOUT THE SECTION ITS WORD PRINTS UNDER, and about no other: an inquiry blue
// settles from `underway` was printed under Future research directions, so every fate answers a gap about
// that section, and only the fate that moves it to another section answers a gap about that one.
func TestAFateAnswersAGapAboutTheSectionItsWordPrintsUnder(t *testing.T) {
	moves := map[string]string{"confirmed": "Research areas", "refuted": "Research areas", "declined": "Alternatives considered"}
	for _, fate := range []string{"confirmed", "refuted", "deferred", "abandoned", "declined"} {
		for _, section := range []string{"Research areas", "Future research directions", "Alternatives considered"} {
			t.Run(fate+" on "+section, func(t *testing.T) {
				runDir := newRun(t)
				writeReport(t, runDir, "# On 91\n\n## TL;DR\n\n91 is 7 x 13.\n")
				registerBlue(t, runDir)
				if _, err := run(t, "inquiry", "propose", "--run", runDir, "--seat-id", blueSeat, "--question", "whether 91 is prime"); err != nil {
					t.Fatal(err)
				}
				if _, err := runAt(t, "inquiry", "record", "--run", runDir, "--seat-id", blueSeat, "--id", "Q1", "--as", "underway", "--reason", "r"); err != nil {
					t.Fatal(err)
				}
				gap := mintAboutKind(t, runDir, "G1", "section", section)
				registerBlue(t, runDir)
				_, err := runAt(t, "inquiry", "record", "--run", runDir, "--seat-id", blueSeat, "--id", "Q1", "--as", fate, "--reason", "r2", "--answers", gap)
				if prints := section == "Future research directions" || section == moves[fate]; prints && err != nil {
					t.Errorf("refused: %v", err)
				} else if !prints && (err == nil || !strings.Contains(err.Error(), "changes nothing")) {
					t.Errorf("want it refused as changing nothing the gap is about, got %v", err)
				}
			})
		}
	}
}
