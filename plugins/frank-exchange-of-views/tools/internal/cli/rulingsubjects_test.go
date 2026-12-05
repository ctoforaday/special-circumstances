package cli

import (
	"regexp"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportheading"
)

// T-B42, the ruling column of §III.B6's table, per subject kind: while the ruling tombstone on G stands, a
// mint of G's class on G's subject is refused naming the ruling, and a mint of it on the whole question
// or on a section assembly composes is not.
func TestARulingBarsItsClassOnEachSubjectKind(t *testing.T) {
	for _, s := range []struct {
		name  string
		bars  bool
		about func(t *testing.T, runDir string) []string
	}{
		{"a sentence", true, func(*testing.T, string) []string { return []string{"--quote", acceptS + "."} }},
		{"an inquiry", true, func(t *testing.T, runDir string) []string {
			return []string{"--about-kind", "inquiry", "--about",
				regexp.MustCompile(`Q-[0-9a-f]{8}`).FindString(asSeat(t, runDir, blueSeat, "inquiry", "propose", "--question", "whether costs fall"))}
		}},
		{"a question part", true, func(t *testing.T, runDir string) []string {
			return []string{"--about-kind", "question", "--about",
				regexp.MustCompile(`S-[0-9a-f]{8}`).FindString(asSeat(t, runDir, blueSeat, "question", "split", "--text", "whether the cost is high"))}
		}},
		{"the whole question", false, func(*testing.T, string) []string { return []string{"--about-kind", "question"} }},
		{"a section of the author's", true, func(*testing.T, string) []string { return []string{"--about-kind", "section", "--about", "Costs"} }},
		{"a composed section", false, func(*testing.T, string) []string {
			return []string{"--about-kind", "section", "--about", reportheading.InquirySections[0].Heading}
		}},
	} {
		t.Run(s.name, func(t *testing.T) {
			runDir := acceptRun(t)
			about := s.about(t, runDir)
			mint := func(key string) (string, error) {
				return runMint(t, append([]string{"--run", runDir, "--seat-id", lensSeat, "--key", key, "--class", "spec_underspecification",
					"--problem", "the defect", "--fix", "state it", "--check-kind", "document", "--check", "what settles it",
					"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--complexity", "low"}, about...)...)
			}
			out, err := mint("first")
			if err != nil {
				t.Fatalf("the mint: %v\n%s", err, out)
			}
			g := gapID(out)
			d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			conveneBench(t, runDir, g)
			if out, err := answerDocketing(t, runDir, d, "for-author", "--final"); err != nil {
				t.Fatalf("--for-author: %v\n%s", err, out)
			}
			asSeat(t, runDir, lensSeat, "register")
			out, err = mint("second")
			if s.bars {
				heldRefusal(t, "the mint of the ruled gap's class on its subject", out, err, handleText(t, runDir, g), d, "tombstone")
			} else if err != nil {
				t.Errorf("the mint on a subject no ruling bars: %v\n%s", err, out)
			}
		})
	}
	t.Run("a gap", func(t *testing.T) {
		runDir, g, g2, d2 := gapOnGapDocketed(t)
		conveneBench(t, runDir, g2)
		if out, err := answerDocketing(t, runDir, d2, "for-author", "--final"); err != nil {
			t.Fatalf("--for-author: %v\n%s", err, out)
		}
		asSeat(t, runDir, otherLens, "register")
		_, err := mintOnGap(t, runDir, otherLens, "again", g)
		heldRefusal(t, "the mint of the ruled gap's class about the same gap", "", err, handleText(t, runDir, g2), d2, "tombstone")
	})
}
