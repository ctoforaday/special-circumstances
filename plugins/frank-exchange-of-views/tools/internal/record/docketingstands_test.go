package record

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// DOCKETINGSTANDS IS THE TRIGGER'S PREDICATE, PER DOCKETING (R9 finding 4). migrate drops an archived
// ruling whose docketing does not stand where it is written (endedRuling), and the trigger
// motion_rule_docket_answers_a_filing refuses one; the two answer one question. Two docketings on one
// gap — an impasse docketing, then a grade-movement one, which validate admits — each stand until
// ruled or ended, so each is asked of itself, not of the gap's newest.
func TestDocketingStandsAsksTheDocketingItNames(t *testing.T) {
	b := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().register(evLens).mint(evLens, "G1", "high").
		register("red-chair").add("red-chair", docketing("D1", "G1")).
		add("red-chair", &recordpb.Docketing{DocketingId: proto.String("D2"), GapId: proto.String("G1"),
			Cause: recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT.Enum(), Basis: proto.String("moved")}).
		register(evLens).mint(evLens, "G2", "high").
		register("red-chair").add("red-chair", docketing("D3", "G2")).
		closeGap(evLens, "G2")
	db, err := openRunForRead(b.seed())
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"D1", "D2"} {
		stands, err := DocketingStands(db, id)
		if err != nil || !stands {
			t.Errorf("DocketingStands(%s) = %v (%v): unruled and unended, it stands, and the trigger admits its ruling", id, stands, err)
		}
	}
	for _, id := range []string{"D3", "D9"} {
		if stands, err := DocketingStands(db, id); err != nil || stands {
			t.Errorf("DocketingStands(%s) = %v (%v): a docketing its gap's close ended, and an unknown one, stand not", id, stands, err)
		}
	}
}
