package report

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B53: EVERY FIELD OF AN AMENDED GAP'S BOARD ROWS IS THE CURRENT VERSION'S, on the open row and in the
// closed row's detail: the fix, the prescription's basis and text, and the acceptance check.
func TestEveryFieldOfAnAmendedGapsRowIsTheCurrentVersions(t *testing.T) {
	gap := func(open bool) *record.Gap {
		g := &record.Gap{Open: open, Mint: &recordpb.Mint{Location: proto.String("the sentence"),
			Class: recordpb.GapClass_GAP_CLASS_FALSE_UNIVERSAL.Enum(), Problem: proto.String("minted problem"), RequiredFix: proto.String("minted fix"),
			AcceptanceCheck: proto.String("minted check"), FixBasis: proto.String("proposed")},
			Amends: []*recordpb.Amend{{ResultProblem: proto.String("current problem"), ResultRequiredFix: proto.String("current fix"),
				ResultAcceptanceCheck: proto.String("current check"), ResultFixNew: proto.String("current prescription"), ResultFixBasis: proto.String("verified")}}}
		if !open {
			g.HasClosed, g.Closure = true, &recordpb.Close{ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum()}
		}
		return g
	}
	for _, open := range []bool{true, false} {
		g := gap(open)
		g.ID = "G1"
		got := boardSection(record.Run{}, (&boardT{GapOrder: []string{"G1"}, Gaps: map[string]*record.Gap{"G1": g}}).fam())
		want := []string{"current problem", "required_fix: current fix", "acceptance_check: current check"}
		if open {
			want = append(want, "fix_basis: **verified**", `with: "current prescription"`)
		}
		for _, w := range want {
			if !strings.Contains(got, w) {
				t.Errorf("open=%v: the row does not hold %q:\n%s", open, w, got)
			}
		}
		for _, old := range []string{"minted problem", "minted fix", "minted check"} {
			if strings.Contains(got, old) {
				t.Errorf("open=%v: the row prints the superseded %q:\n%s", open, old, got)
			}
		}
	}
}
