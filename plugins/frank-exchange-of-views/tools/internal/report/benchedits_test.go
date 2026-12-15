package report

import (
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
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

// THE CHANGELOG'S LAYOUT ROW AND ITS INDEX LINE SAY WHOSE EDITS IT LISTS: blue's, and the bench's ruling
// for the raiser, each with its seat's reason.
func TestTheChangelogsRowAndBlurbNameTheBench(t *testing.T) {
	i := slices.IndexFunc(layout, func(s Section) bool { return s.Heading == "Edits to the report" })
	if i < 0 {
		t.Fatal("no Edits to the report row in the layout")
	}
	if r := layout[i]; !strings.Contains(r.From, "its seat's reason") || !strings.Contains(r.Path, "the bench's ruling for the raiser") || strings.Contains(r.From, "blue's reason") {
		t.Errorf("the changelog row says From %q, Path %q", r.From, r.Path)
	}
	run := runtest.Open(t, newRun(t))
	id := record.Identity{Run: run, SeatID: "blue-synthesize"}
	if _, _, err := record.RegisterSeat(id, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := record.Append(id, &recordpb.ReportPart{Text: proto.String("# On 91\n\n## TL;DR\n\nIt is not.\n")}); err != nil {
		t.Fatal(err)
	}
	blue := record.Identity{Run: run, SeatID: "blue-respond"}
	if _, _, err := record.RegisterSeat(blue, "", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := record.Append(blue, &recordpb.BlueEdit{Old: proto.String("It is not."), New: proto.String("It is not prime."), Text: proto.String("say what it is not")}); err != nil {
		t.Fatal(err)
	}
	docs, err := shippedDocs(run)
	if err != nil {
		t.Fatal(err)
	}
	k := slices.IndexFunc(docs, func(d Doc) bool { return d.File == FileChangelog })
	if k < 0 || !strings.Contains(docs[k].Blurb, "every edit made to it, blue's and the bench's, with its seat's reason") {
		t.Errorf("the changelog's blurb does not name the bench's edits: %+v", docs)
	}
}
