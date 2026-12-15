package report

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// THE CHANGELOG NAMES NO EDIT BLUE'S THAT THE BENCH WROTE (plans/findings-fold.md §III.B0): the bench's
// ruling for the raiser applies the raiser's text as an edit under its own seat, so the changelog's
// heading line says whose edits it lists, and its group names the bench's sitting.
func TestTheChangelogNamesTheBenchsEditAsTheBenchs(t *testing.T) {
	out := editHistory(famOf(t, []*record.Event{
		recordtest.At(t, "blue-respond", "", &recordpb.Register{}),
		recordtest.At(t, "blue-respond", "", &recordpb.BlueEdit{Answers: proto.String("G1"), Old: proto.String("a"), New: proto.String("b"), Text: proto.String("blue's case")}),
		recordtest.At(t, "judge", "", &recordpb.Register{}),
		recordtest.At(t, "judge", "", &recordpb.BlueEdit{Answers: proto.String("G2"), Old: proto.String("c"), New: proto.String("d"), Text: proto.String("the raiser's text")}),
	}))
	for _, want := range []string{"_Every edit recorded to this report (2)", "a `judge` sitting is the bench's", "the reason its seat gave", "### `judge` #1"} {
		if !strings.Contains(out, want) {
			t.Errorf("the changelog does not say %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "Every edit blue recorded") || strings.Contains(out, "blue's reason") {
		t.Errorf("the changelog names the bench's edit as blue's:\n%s", out)
	}
}
