package report

import (
	"encoding/json"
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// servedT is every served row of the debate's JSON over evs as the write path stores them, in order.
func servedT(t *testing.T, evs []*record.Event) []record.DebateServedJSON {
	t.Helper()
	dir := recordtest.TmpRun(t)
	recordtest.Seed(t, dir, evs...)
	raw, err := record.DebateJSONBytes(runtest.Open(t, dir))
	if err != nil {
		t.Fatal(err)
	}
	var j record.DebateJSON
	if err := json.Unmarshal(raw, &j); err != nil {
		t.Fatal(err)
	}
	var served []record.DebateServedJSON
	for _, e := range j.Epochs {
		served = append(served, e.Served...)
	}
	return served
}

// THE REPORT TEXT DELIVERED TO A LENS IS ON THE DEBATE'S JSON: which lens had which delivery completed
// at which head — delivered, which is all the tool can see.
func TestTheDebateSaysWhichLensWasDeliveredWhatAtWhichHead(t *testing.T) {
	const lens = "red-lens-evidence"
	evs := []*record.Event{
		recordtest.Event(t, "harness", &recordpb.ReportPart{Text: proto.String("# report")}),
		recordtest.Event(t, "red-chair", &recordpb.Register{}),
		recordtest.Event(t, lens, &recordpb.Register{}),
		recordtest.Event(t, lens, &recordpb.ReportRead{Head: proto.Int64(1)}),
	}
	served := servedT(t, evs)
	if len(served) != 1 || served[0] != (record.DebateServedJSON{SeatID: lens, Head: 1, Whole: true}) {
		t.Errorf("the debate's JSON serves %+v, want %s at head 1", served, lens)
	}
}

// A LENS'S THIRD DELIVERY IS THE CHANGES SINCE ITS PIN: its first whole delivery and its full re-read
// behind it, the debate's JSON marks the third not whole.
func TestTheDebateMarksALensThirdDeliveryNotWhole(t *testing.T) {
	const lens = "red-lens-evidence"
	evs := []*record.Event{
		recordtest.Event(t, "harness", &recordpb.ReportPart{Text: proto.String("# report")}),
		recordtest.Event(t, "red-chair", &recordpb.Register{}),
	}
	for range 3 {
		evs = append(evs, recordtest.Event(t, lens, &recordpb.Register{}),
			recordtest.Event(t, lens, &recordpb.ReportRead{Head: proto.Int64(1)}))
	}
	var whole []bool
	for _, s := range servedT(t, evs) {
		whole = append(whole, s.Whole)
	}
	if !slices.Equal(whole, []bool{true, true, false}) {
		t.Errorf("the debate's JSON marks the deliveries whole = %v, want [true true false]", whole)
	}
}
