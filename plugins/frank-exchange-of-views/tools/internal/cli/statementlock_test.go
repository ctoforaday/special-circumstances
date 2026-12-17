package cli

import (
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B44, T-B50: A STATEMENT MOVES NO AXIS A RULING LOCKED: the bench's grade ruling on G decides its
// severity, and the closing of a gap about G stating another severity is refused; one stating an axis
// the ruling left open lands.
func TestAStatementMovesNoLockedAxis(t *testing.T) {
	runDir := seatRun(t)
	g := mintGap(t, runDir, "under", "spec_underspecification")
	exchangeOn(t, runDir, g)
	dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, proposesRegrade(t, runDir, g, "low"))
	conveneBench(t, runDir, g)
	if out, err := answerDocketing(t, runDir, dg, "for-author"); err != nil {
		t.Fatalf("D(G)'s ruling: %v\n%s", err, out)
	}
	g2 := aboutGapByOther(t, runDir, g)
	docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	closings := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING)
	out, err := closingOn(t, runDir, otherLens, g2, "--severity", "high")
	heldRefusal(t, "a statement moving the locked axis", out, err, "severity")
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING); n != closings {
		t.Errorf("closings on the record %d, want %d", n, closings)
	}
	if out, err := closingOn(t, runDir, otherLens, g2, "--impact", "low"); err != nil {
		t.Errorf("a statement on an axis the ruling left open: %v\n%s", err, out)
	}
}
