package report

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE BOARD PRINTS EVERY WORDING FIELD OF AN AMENDED GAP FROM ITS CURRENT VERSION: the fix, the check and
// the prescribed pair on the open row, the fix and the check in the closed gap's detail.
func TestTheBoardPrintsEveryAmendedField(t *testing.T) {
	p := proto.String
	mint := func() *recordpb.Mint {
		return &recordpb.Mint{Class: recordpb.GapClass_GAP_CLASS_FALSE_UNIVERSAL.Enum(), Location: p("the span"), Problem: p("minted problem"),
			RequiredFix: p("minted fix"), AcceptanceCheck: p("minted check"), FixBasis: p("verified"), FixNew: p("minted pair")}
	}
	amend := func() *recordpb.Amend {
		return &recordpb.Amend{ResultProblem: p("amended problem"), ResultRequiredFix: p("amended fix"), ResultAcceptanceCheck: p("amended check"),
			ResultFixBasis: p("verified"), ResultFixNew: p("amended pair")}
	}
	board := &boardT{GapOrder: []string{"G1", "G2"}, Gaps: map[string]*record.Gap{
		"G1": {ID: "G1", Open: true, Mint: mint(), Amends: []*recordpb.Amend{amend()}},
		"G2": {ID: "G2", HasClosed: true, Mint: mint(), Amends: []*recordpb.Amend{amend()},
			Closure: &recordpb.Close{ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum()}},
	}}
	got := boardSection(record.Run{}, board.fam())
	for _, f := range []string{"fix", "check"} {
		if n := strings.Count(got, "amended "+f); n != 2 {
			t.Errorf("the amended %s prints %d time(s), want on the open row and in the closed gap's detail:\n%s", f, n, got)
		}
	}
	if !strings.Contains(got, `with: "amended pair"`) || strings.Contains(got, "minted ") {
		t.Errorf("the board prints a superseded version, or not the amended pair:\n%s", got)
	}
}

// THE RISK CELL MARKS AN AMENDED GAP, with its count, and an unamended one not at all.
func TestTheRiskCellMarksAnAmendedGapAlone(t *testing.T) {
	got := riskMatrix(record.BoardJSON{Open: []record.GapJSON{{ID: "G1", Problem: "restated twice", Amends: 2}, {ID: "G2", Problem: "never restated"}}})
	if !strings.Contains(got, "restated twice **[amended ×2]**") || strings.Count(got, "[amended") != 1 {
		t.Errorf("the risk cells mark the amended gaps wrongly:\n%s", got)
	}
}
