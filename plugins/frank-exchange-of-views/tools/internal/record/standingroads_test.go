package record

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// THE ROAD STANDING IN A PROPOSAL'S WINDOW IS ITS RAISER'S OWN: the closing the gap's raiser files after
// the proposal's filing, on the one proposal standing on the gap, and one road where a docketing holds it.
func TestTheRoadsStandingInAProposalsWindow(t *testing.T) {
	const blue, other = "blue-respond", "red-lens-logic"
	propose := func(b *stage, m string) *stage {
		return b.register(blue).add(blue, &recordpb.Motion{MotionId: proto.String(m), Basis: proto.String("b"),
			Filing: &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G1")}},
			Act:    &recordpb.Motion_Regrade{Regrade: &recordpb.Regrade{GapId: proto.String("G1"), Severity: recordpb.Grade_GRADE_HIGH.Enum(), Basis: proto.String("b")}}})
	}
	argues := func(b *stage, seat, with string) *stage {
		return b.register(seat).add(seat, &recordpb.Closing{GapId: proto.String("G1"), Text: proto.String("the case"),
			Location: proto.String("the span"), FixNew: proto.String(with)})
	}
	dockets := func(b *stage, d string) *stage {
		return b.register("red-chair").add("red-chair", &recordpb.Docketing{DocketingId: proto.String(d), GapId: proto.String("G1"),
			Cause: recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL.Enum(), MotionId: proto.String("M1"), Basis: proto.String("unaccepted")})
	}
	for _, c := range []struct {
		name string
		with func(b *stage) *stage
		want []Road
	}{
		{"its raiser's closing", func(b *stage) *stage { return argues(propose(b, "M1"), evLens, "new") }, []Road{{By: "M1", GapID: "G1", Location: "the span", FixNew: "new"}}},
		{"a closing before the filing", func(b *stage) *stage { return propose(argues(b, evLens, "new"), "M1") }, nil},
		{"another seat's closing", func(b *stage) *stage { return argues(propose(b, "M1"), other, "new") }, nil},
		{"a closing on a proposal its gap's close ended", func(b *stage) *stage {
			return argues(propose(b, "M1"), evLens, "new").add(evLens, &recordpb.Close{GapId: proto.String("G1"),
				ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum(), Prose: proto.String("verified")})
		}, nil},
		{"a docketed proposal's", func(b *stage) *stage { return dockets(argues(propose(b, "M1"), evLens, "new"), "D1") },
			[]Road{{By: "D1", GapID: "G1", Location: "the span", FixNew: "new"}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := c.with(newStage(t).cast(evLens, other, "red-chair", blue, "judge").ingest().register(evLens).mint(evLens, "G1", "low"))
			db, err := openRunForRead(b.seed())
			if err != nil {
				t.Fatal(err)
			}
			got, err := standingRoadsAt(db)
			if err != nil || len(got) != len(c.want) || len(got) == 1 && got[0] != c.want[0] {
				t.Errorf("the roads standing = %+v (%v), want %+v", got, err, c.want)
			}
		})
	}
}
