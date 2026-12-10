package cli

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE REFUSAL OF A PROPOSAL ON A DOCKETED GAP NAMES THE AUTHOR'S CONCESSION where one lands: a standing
// statement of the raiser's, at impasse. With none stated, and at grade movement, which no party
// concedes, it names none.
func TestARefusedProposalOnADocketedGapNamesTheConcession(t *testing.T) {
	for _, c := range []struct {
		name  string
		cause recordpb.DocketingCause
		text  []string
		want  bool
	}{
		{"impasse, a pair stated", recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, []string{"--new", "Costs rose a little."}, true},
		{"impasse, nothing stated", recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, nil, false},
		{"grade movement, a pair stated", recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, []string{"--new", "Costs rose a little."}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			runDir := acceptRun(t)
			g, err := mintQuote(t, runDir, "p", acceptS+".", c.text...)
			if err != nil {
				t.Fatal(err)
			}
			docketNow(t, runDir, g, c.cause, "")
			out, err := runAt(t, append([]string{"motion", "docket", "file", "close", "--run", runDir, "--seat-id", "blue-respond", "--id", g, "--reason", "r"}, closeFlags("not_a_defect")...)...)
			if err == nil {
				t.Fatalf("a proposal on a docketed gap landed: %s", out)
			}
			text := err.Error() + out
			if !strings.Contains(text, "no proposal is filed on a docketed gap") || strings.Contains(text, "(--accept "+g+")") != c.want {
				t.Errorf("names the concession %t, want %t: %s", !c.want, c.want, text)
			}
		})
	}
}
