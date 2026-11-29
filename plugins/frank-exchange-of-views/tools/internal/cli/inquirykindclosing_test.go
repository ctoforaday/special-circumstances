package cli

import (
	"regexp"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportheading"
)

// ON AN INQUIRY KIND THE RAISER'S CLOSING STATES NO STATEMENT (plans/findings-fold.md §III.B0, §III.B4):
// an inquiry, the question, a part of it, a section assembly composes. At impasse a closing stating a
// pair, or that it states none, is refused; the plain closing lands; and the bench's answer for the
// raiser is refused naming the subject, where no road of red's text exists.
func TestTheRaisersClosingOnAnInquiryKindStatesNothing(t *testing.T) {
	for _, s := range []struct {
		name, refused string
		about         func(t *testing.T, runDir string) []string
	}{
		{"an inquiry", "is about an inquiry, where no road of red's text exists", func(t *testing.T, runDir string) []string {
			return []string{"--about-kind", "inquiry", "--about",
				regexp.MustCompile(`Q-[0-9a-f]{8}`).FindString(asSeat(t, runDir, blueSeat, "inquiry", "propose", "--question", "whether costs fall"))}
		}},
		{"the whole question", "is about the question, where no road of red's text exists", func(*testing.T, string) []string {
			return []string{"--about-kind", "question"}
		}},
		{"a question part", "is about the question, where no road of red's text exists", func(t *testing.T, runDir string) []string {
			return []string{"--about-kind", "question", "--about",
				regexp.MustCompile(`S-[0-9a-f]{8}`).FindString(asSeat(t, runDir, blueSeat, "question", "split", "--text", "whether the cost is high"))}
		}},
		{"a composed section", "which assembly composes, where no road of red's text exists", func(*testing.T, string) []string {
			return []string{"--about-kind", "section", "--about", reportheading.InquirySections[0].Heading}
		}},
	} {
		t.Run(s.name, func(t *testing.T) {
			runDir := acceptRun(t)
			out, err := runMint(t, append([]string{"--run", runDir, "--seat-id", lensSeat, "--key", "g", "--class", "spec_underspecification",
				"--problem", "the defect", "--check-kind", "document", "--check", "what settles it",
				"--severity", "medium", "--likelihood", "medium", "--impact", "medium"}, s.about(t, runDir)...)...)
			if err != nil {
				t.Fatalf("the mint: %v\n%s", err, out)
			}
			g := gapID(out)
			d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			for _, stated := range [][]string{{"--no-text"}, {"--quote", acceptS + ".", "--new", acceptN + "."}} {
				out, err := redStates(t, runDir, g, stated...)
				if err == nil {
					t.Errorf("the raiser's closing stating %v landed: %s", stated, out)
				} else if said := err.Error() + out; stated[0] == "--no-text" && !strings.Contains(said, "states no text") {
					t.Errorf("the refusal of a closing stating %v does not say the question takes no text: %s", stated, said)
				}
			}
			asSeat(t, runDir, lensSeat, "closing", "--id", g, "--reason", "the account is thin")
			conveneBench(t, runDir, g)
			if out, err := answerDocketing(t, runDir, d, "for-raiser", "--final"); err == nil || !strings.Contains(err.Error()+out, s.refused) {
				t.Errorf("the ruling for the raiser = %v, want a refusal saying %q\n%s", err, s.refused, out)
			}
			if out, err := answerDocketing(t, runDir, d, "for-author", "--final"); err != nil {
				t.Errorf("the ruling for the author: %v\n%s", err, out)
			}
		})
	}
}
