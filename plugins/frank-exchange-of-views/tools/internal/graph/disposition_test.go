package graph

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// T-B32, the graph: a bench ruling of a docketing counts as a disposition of the docketing's gap, for
// each side, and a docketing unruled as none.
func TestABenchRulingIsADispositionOfItsDocketingsGap(t *testing.T) {
	for side, want := range map[recordpb.SidedWith]string{
		recordpb.SidedWith_SIDED_WITH_UNSPECIFIED: "disposition×0",
		recordpb.SidedWith_SIDED_WITH_RAISER:      "disposition×1",
		recordpb.SidedWith_SIDED_WITH_AUTHOR:      "disposition×1",
	} {
		b := &boardT{GapOrder: []string{"G1"}, Gaps: map[string]*record.Gap{"G1": {ID: "G1", Open: true, Mint: mint()}}}
		b.Events = []*record.Event{recordtest.Event(t, "red-chair", &recordpb.Docketing{DocketingId: proto.String("D1"), GapId: proto.String("G1"),
			Cause: recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE.Enum(), Basis: proto.String("impasse")})}
		if side != recordpb.SidedWith_SIDED_WITH_UNSPECIFIED {
			b.Events = append(b.Events, recordtest.Event(t, "judge", &recordpb.MotionRule{Opinion: proto.String("heard"),
				Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{DocketingId: proto.String("D1"), SidedWith: side.Enum(),
					Disposition: recordpb.Disposition_DISPOSITION_REPAIRED.Enum(), Principle: proto.String("p"), Tension: proto.String("t"),
					ReviewFlag: proto.String("none"), Settled: proto.String("s"), Final: proto.Bool(true)}}}))
		}
		if out := gapFlowMermaid(b.fam(t)); !strings.Contains(out, want) {
			t.Errorf("%v: the gap's node does not read %s:\n%s", side, want, out)
		}
	}
}
