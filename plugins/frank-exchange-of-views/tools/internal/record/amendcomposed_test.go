package record

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B53: THE VOICE LENS IS HANDED THE WORDING THE RISK MATRIX PRINTS — the gap's current problem and
// fix, not its mint's.
func TestTheVoiceLensIsHandedTheAmendedWording(t *testing.T) {
	run := voiceBoard(t).add(evLens, composedMint("G1")).add(evLens, &recordpb.Amend{GapId: proto.String("G1"),
		Problem: proto.String("The amended problem words."), RequiredFix: proto.String("The amended fix words."), AcceptanceCheck: proto.String("The amended check."),
		FixBasis: proto.String("proposed"), Basis: proto.String("narrower")}).seed()
	w, err := WorkOfSeat(run, "lens", composedSourceAuditor)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range w.Sitting.Open {
		if it.Kind != ItemComposedSource {
			continue
		}
		if !strings.Contains(it.What, "The amended problem words") || !strings.Contains(it.What, "The amended fix words") {
			t.Errorf("the voice lens's item quotes another version: %q", it.What)
		}
		return
	}
	t.Fatalf("the voice lens's list holds no composed source: %+v", w.Sitting.Open)
}
