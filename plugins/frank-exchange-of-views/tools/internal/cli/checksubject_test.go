package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportheading"
)

// A MINT TAKES CHECK KIND source OR computation EXACTLY WHERE A cite OR A compute CAN ANSWER A GAP ON ITS
// SUBJECT (§III.B0; lead call 2026-11-28). Each row's expectation is stated, and both columns are driven
// through the command tree: the mint under each demanding kind, and blue's citation and computation
// naming a gap minted there. An inverted row fails both columns, and a check asked at one of them alone
// fails the other.
func TestAMintsCheckKindIsOneItsSubjectsAnswerCanMeet(t *testing.T) {
	type subject struct {
		name      string
		evidence  bool
		about     []string // the mint's subject flags
		answer    string   // what the refusal says answers a gap there
		quoteRoad bool     // the refusal offers the sentence as a road
	}
	runDir := seatRunReport(t, subjectReport)
	registerBlue(t, runDir)
	withFetcher(t, &fakeFetcher{resp: map[string][]byte{"https://costs/1": []byte("<html>the cost is high</html>")}})
	blue := func(args ...string) (string, error) {
		return run(t, append(append([]string{}, args...), "--run", runDir, "--seat-id", blueSeat)...)
	}
	id := func(re string, args ...string) string {
		t.Helper()
		out, err := blue(args...)
		if err != nil {
			t.Fatalf("%v: %v\n%s", args, err, out)
		}
		return regexp.MustCompile(re).FindString(out)
	}
	n := 0
	compute := func(quote, answers string) (string, error) {
		n++
		name := "c" + strings.Repeat("x", n) + ".js"
		args := []string{"compute", "--quote", quote, "--dir", script(t, runDir, name, "console.log(1)"), "--run", runDir, "--seat-id", blueSeat, "--reason", "measured"}
		if answers != "" {
			args = append(args, "--answers", answers)
		}
		return run(t, append(args, "--", "node", name)...)
	}
	inquiry := id(`Q-[0-9a-f]{8}`, "inquiry", "propose", "--question", "whether the sky is blue")
	part := id(`S-[0-9a-f]{8}`, "question", "split", "--text", "whether the cost is high")
	citation := id(`C-[0-9a-f]{8}`, "cite", "--quote", "The cost is high.", "--url", "https://costs/1", "--title", "Cost tables", "--reason", "table two")
	out, err := compute("Dogs bark often.", "")
	if err != nil {
		t.Fatalf("compute: %v\n%s", err, out)
	}
	computation := regexp.MustCompile(`K-[0-9a-f]{8}`).FindString(out)
	under, err := mintQuote(t, runDir, "under", "The sky is blue.")
	if err != nil {
		t.Fatal(err)
	}
	asSeat(t, runDir, otherLens, "register")

	subjects := []subject{
		{"a sentence", true, []string{"--quote", "Birds sing early."}, "", false},
		{"a citation", true, []string{"--about-kind", "anchor", "--about", citation}, "", false},
		{"a computation", true, []string{"--about-kind", "anchor", "--about", computation}, "", false},
		{"a section of blue's text", true, []string{"--about-kind", "section", "--about", "Method"}, "", false},
		{"an inquiry", false, []string{"--about-kind", "inquiry", "--about", inquiry}, "a fate of the inquiry", true},
		{"a question part", false, []string{"--about-kind", "question", "--about", part}, "a coverage of the part", true},
		{"the whole question", false, []string{"--about-kind", "question"}, "a part split out of the question", true},
		{"a gap", false, []string{"--about-kind", "gap", "--about", under}, "an amend or regrade of " + under + " by its minter", false},
	}
	for _, s := range reportheading.InquirySections {
		subjects = append(subjects, subject{"the composed section " + s.Heading, false, []string{"--about-kind", "section", "--about", s.Heading}, "a fate of an inquiry the section prints", true})
	}
	for _, s := range subjects {
		t.Run(s.name, func(t *testing.T) {
			mint := func(kind, class string) (string, error) {
				out, err := runMint(t, append([]string{"--run", runDir, "--seat-id", otherLens, "--key", s.name + kind, "--class", class,
					"--problem", "the defect", "--check-kind", kind, "--check", "what settles it",
					"--severity", "medium", "--likelihood", "medium", "--impact", "medium"}, s.about...)...)
				return out, err
			}
			for _, k := range []struct{ kind, class string }{{"source", "spec_underspecification"}, {"computation", "false_universal"}} {
				out, err := mint(k.kind, k.class)
				if s.evidence {
					if err != nil {
						t.Errorf("a %s check on %s = %v, want admitted\n%s", k.kind, s.name, err, out)
					}
					continue
				}
				if err == nil {
					t.Errorf("a %s check on %s landed, and no citation or computation answers it", k.kind, s.name)
					continue
				}
				said := err.Error() + out
				for _, want := range []string{"--check-kind " + k.kind, "takes check kind document only", s.answer, "mint it with --check-kind document"} {
					if !strings.Contains(said, want) {
						t.Errorf("the refusal of a %s check on %s does not say %q: %s", k.kind, s.name, want, said)
					}
				}
				if got := strings.Contains(said, "quote the report sentence that states the claim"); got != s.quoteRoad {
					t.Errorf("the refusal of a %s check on %s offers the sentence = %v, want %v: %s", k.kind, s.name, got, s.quoteRoad, said)
				}
			}
			out, err := mint("document", "unsourced_claim")
			if err != nil {
				t.Fatalf("a document check on %s: %v\n%s", s.name, err, out)
			}
			gap := gapID(out)
			quote := "Cats purr loudly."
			out, err = compute(quote, gap)
			if (err == nil) != s.evidence {
				t.Errorf("compute --answers on %s = %v, want admitted %v\n%s", s.name, err, s.evidence, out)
			}
			out, err = blue("cite", "--quote", quote, "--url", "https://costs/1", "--title", "Cost tables", "--reason", "table two", "--answers", gap)
			if (err == nil) != s.evidence {
				t.Errorf("cite --answers on %s = %v, want admitted %v\n%s", s.name, err, s.evidence, out)
			}
		})
	}
}
