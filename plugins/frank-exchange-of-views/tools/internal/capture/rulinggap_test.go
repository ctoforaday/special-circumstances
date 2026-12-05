package capture

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// T-B32, the precedent harvest: a bench ruling's gap is its docketing's, where the docketing holds no
// proposal.
func TestTheHarvestedRulingsGapIsItsDocketings(t *testing.T) {
	got := rulingsFromRecord([]*record.Event{
		recordtest.At(t, "red-chair", "red-chair:docketing:D-1", &recordpb.Docketing{DocketingId: proto.String("D-1"), GapId: proto.String("G1"),
			Cause: recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE.Enum(), Basis: proto.String("at impasse")}),
		recordtest.At(t, "judge", "judge:motion-rule:D-1", &recordpb.MotionRule{Opinion: proto.String("because"),
			Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{DocketingId: proto.String("D-1"),
				SidedWith:   recordpb.SidedWith_SIDED_WITH_AUTHOR.Enum(),
				Disposition: recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum(), Final: proto.Bool(true)}}}),
	})
	if len(got) != 1 || got[0].gapID != "G1" {
		t.Errorf("harvested rulings %+v, want one on G1", got)
	}
}
