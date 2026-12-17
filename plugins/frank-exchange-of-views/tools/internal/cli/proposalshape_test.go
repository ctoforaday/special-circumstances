package cli

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// T-B2: THE SHAPE OF THE ACT A PROPOSAL STORES is refused by the record, whatever wrote it: a close that
// closes nothing, a carry, a close with no verification triple, and an act on a gap other than the
// motion's. Each records nothing, and the act whole lands.
func TestAProposalsStoredActHasItsActsShape(t *testing.T) {
	runDir := seatRun(t)
	g := mintGap(t, runDir, "shape", "spec_underspecification")
	other := mintGap(t, runDir, "other", "policy_without_mechanism")
	exchangeOn(t, runDir, g)
	g, other = handleText(t, runDir, g), handleText(t, runDir, other)
	closeOn := func(edit func(*recordpb.Close)) *recordpb.Motion {
		c := &recordpb.Close{GapId: proto.String(g), ClosureClass: recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum(), Prose: proto.String("r"),
			AnchorSeat: proto.String(blueSeat), AnchorTool: proto.String("the report read"), AnchorTarget: proto.String("the sentence")}
		edit(c)
		return &recordpb.Motion{Act: &recordpb.Motion_Close{Close: c}}
	}
	file := func(m *recordpb.Motion) error {
		m.MotionId, m.Basis = proto.String(record.NewID("motion")), proto.String("the act this gap wants")
		m.Filing = &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String(g)}}
		_, err := record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: blueSeat}, m)
		return err
	}
	for _, c := range []struct {
		name string
		m    *recordpb.Motion
		want string
	}{
		{"a close that closes nothing", closeOn(func(c *recordpb.Close) { c.ClosureClass = recordpb.Disposition_DISPOSITION_REMANDED.Enum() }), "closes nothing"},
		{"a carry", closeOn(func(c *recordpb.Close) { c.CarriedFrom = proto.String("earlier-run") }), "not a carry"},
		{"no triple", closeOn(func(c *recordpb.Close) { c.AnchorTool = nil }), "verification triple"},
		{"a close of another gap", closeOn(func(c *recordpb.Close) { c.GapId = proto.String(other) }), "proposed close names gap " + other},
		{"a regrade of another gap", &recordpb.Motion{Act: &recordpb.Motion_Regrade{Regrade: &recordpb.Regrade{GapId: proto.String(other),
			Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: proto.String("r")}}}, "proposed regrade names gap " + other},
	} {
		motions := countType(t, runDir, recordpb.EventType_EVENT_TYPE_MOTION)
		heldRefusal(t, c.name, "", file(c.m), c.want)
		if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_MOTION); n != motions {
			t.Errorf("%s: motions on the record %d, want %d", c.name, n, motions)
		}
	}
	if err := file(closeOn(func(*recordpb.Close) {})); err != nil {
		t.Errorf("the whole act: %v", err)
	}
}

// T-B2: a proposed close's anchor is held as a close's is: one the record does not hold is refused.
func TestAProposedClosesAnchorIsOnTheRecord(t *testing.T) {
	runDir := seatRun(t)
	g := mintGap(t, runDir, "anchored", "spec_underspecification")
	exchangeOn(t, runDir, g)
	motions := countType(t, runDir, recordpb.EventType_EVENT_TYPE_MOTION)
	out, err := propose(t, runDir, blueSeat, "close", g, append(closeFlags("not_a_defect"), "--anchor", "C-0badbad0")...)
	heldRefusal(t, "a proposed close resting on no anchor of the record", out, err, "C-0badbad0")
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_MOTION); n != motions {
		t.Errorf("motions on the record %d, want %d", n, motions)
	}
}
