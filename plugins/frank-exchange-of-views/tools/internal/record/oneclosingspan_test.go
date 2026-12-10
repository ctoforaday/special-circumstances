package record

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// ONE CLOSING PER PARTY PER DOCKETING, AND A LATER DOCKETING IS A NEW SPAN (R9 finding 1): the
// raiser's closing on D1 holds its one; once the bench's remand ends D1, D2 on the same gap owes the
// raiser a closing again, and the one it files there is again its only one. migrate asks the same
// question of an archived closing (refusedArgument) and writes a refused one as no event.
func TestALaterDocketingOwesANewClosing(t *testing.T) {
	stated := &recordpb.Closing{GapId: proto.String("G1"), Text: proto.String("the case"), NoText: proto.Bool(true)}
	onD1 := func() *stage {
		return newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().register(evLens).mint(evLens, "G1", "high").
			register("red-chair").add("red-chair", docketing("D1", "G1")).
			register(evLens).add(evLens, stated)
	}
	onD2 := func() *stage {
		return onD1().register("judge").add("judge", docketRuling("D1", recordpb.Disposition_DISPOSITION_REMANDED)).
			register("red-chair").add("red-chair", docketing("D2", "G1"))
	}
	refusal := func(b *stage) error {
		t.Helper()
		db, err := openRunForRead(b.seed())
		if err != nil {
			t.Fatal(err)
		}
		return ClosingRefusal(db, evLens, stated)
	}
	if err := refusal(onD1()); err == nil {
		t.Errorf("the raiser's second closing on D1 is admitted")
	}
	if err := refusal(onD2()); err != nil {
		t.Errorf("the raiser's first closing on D2, after the remand ended D1: %v", err)
	}
	if err := refusal(onD2().register(evLens).add(evLens, stated)); err == nil {
		t.Errorf("the raiser's second closing on D2 is admitted")
	}
}
