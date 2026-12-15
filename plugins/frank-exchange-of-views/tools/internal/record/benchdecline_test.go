package record

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// THE BENCH'S APPLICATION IS NEITHER SIDE OF THE DECLINE RATE (plans/findings-fold.md §III.B0: "no
// party's act, so no exchange, no answer"). The bench's edit or retire answering a gap writes the
// raiser's statement under its own seat: blue took no offer (appliedVerbatim) and declined none. G1's
// statement the bench applied verbatim, G2's the bench applied by a retire, G3 blue counter-edited before
// the bench applied it, and G4 blue left unanswered: one decline, blue's own, and three unanswered.
func TestTheBenchsApplicationIsNoDecline(t *testing.T) {
	bench := func(body proto.Message) *Event { return recordtest.Event(t, "judge", body) }
	b := board(t, map[string]string{"G1": prescribed, "G2": prescribed + " Two", "G3": prescribed + " Three", "G4": prescribed + " Four"}, []*Event{
		bench(&recordpb.BlueEdit{Answers: proto.String("G1"), Old: proto.String("x"), New: proto.String(prescribed), Text: proto.String("r"), AppliedVerbatim: proto.Bool(true)}),
		bench(&recordpb.Retire{Claim: proto.String("the claim K-1 backs"), Reason: proto.String("r"), Anchors: []string{"K-1"}, Answers: proto.String("G2")}),
		editTo(t, "G3", "blue's own wording", false),
		bench(&recordpb.BlueEdit{Answers: proto.String("G3"), Old: proto.String("blue's own wording"), New: proto.String(prescribed + " Three"), Text: proto.String("r")}),
	})
	offered, applied, declined := DeclineStatsOf(b.Events, GapsByID(b.Gaps))
	if offered != 4 || applied != 0 || declined != 1 {
		t.Errorf("offered %d, applied %d, declined %d; want 4, 0, 1 — the bench's application is no answer of blue's", offered, applied, declined)
	}
}
