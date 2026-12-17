package cli

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// T-B41: THE BENCH REGRADES NO GAP NOTHING IS DOCKETED ON, naming the gap about it or none: handed to
// the record on its own the regrade is refused and moves nothing.
func TestTheBenchRegradesNoGapThatNothingDockets(t *testing.T) {
	for _, names := range []bool{false, true} {
		runDir := seatRun(t)
		g := mintGap(t, runDir, "under", "spec_underspecification")
		asSeat(t, runDir, otherLens, "register")
		g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
		if err != nil {
			t.Fatal(err)
		}
		r := &recordpb.Regrade{GapId: proto.String(g), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: proto.String("ruled")}
		if names {
			r.Answers = proto.String(g2)
		}
		before := openGap(t, runDir, g).Severity
		_, err = record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: "judge"}, r)
		heldRefusal(t, "the bench's regrade", "", err, "stands unruled", "Nothing was recorded")
		if after := openGap(t, runDir, g).Severity; after != before {
			t.Errorf("names=%v: the grade moved to %s, want %s", names, after, before)
		}
	}
}
