package cli

import (
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B10, staleOf: a bench ruling written after a seat's sitting opened is named, in the ruling's word, to
// that seat's act on the gap, and the act records nothing.
func TestABenchRulingIsNewsToAnActOnItsGap(t *testing.T) {
	runDir := seatRun(t)
	g := mintGap(t, runDir, "stale", "spec_underspecification")
	d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	asSeat(t, runDir, lensSeat, "register")
	conveneBench(t, runDir, g)
	if out, err := answerDocketing(t, runDir, d, "remand", "--direction", "a reproduction"); err != nil {
		t.Fatalf("the remand: %v\n%s", err, out)
	}
	out, err := runAt(t, "regrade", "--run", runDir, "--seat-id", lensSeat, "--id", g, "--severity", "high", "--reason", "r")
	heldRefusal(t, "the raiser's regrade over an unread ruling", out, err, "changed after your sitting opened",
		"the bench ruled "+handleText(t, runDir, g)+" remanded in "+d)
}
