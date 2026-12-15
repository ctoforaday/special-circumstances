package cli

import (
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B23, the position hearing's read of a standing docketing: an upheld ruling names no docketed gap,
// and is refused naming the docketing its fate is decided on.
func TestAnUpheldPositionNamesNoDocketedGap(t *testing.T) {
	d := positionFixture(t)
	id := heardPosition(t, d.run)
	g := onlyID(t, d.run, "G")
	docketing := docketNow(t, d.run, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	out, err := runAt(t, "motion", "position", "rule", "--run", d.run, "--seat-id", "judge", "--id", id, "--reason", "the bench's reasoning",
		"--as", "upheld", "--ids", "G1", "--direction", "source the figure")
	heldRefusal(t, "an upheld position naming a docketed gap", out, err, g, docketing, "stands docketed")
}
