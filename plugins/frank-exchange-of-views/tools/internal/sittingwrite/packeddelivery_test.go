package sittingwrite

import (
	"fmt"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// measuredChanges is the text of each change, in bytes and in order, of the voice lens's delivery at
// its third sitting in the run #2040 measures: 36 edits since its pin, handed with its own gap's
// passage of about 6.2 KB as 37 items, 56 KB of text.
var measuredChanges = []int{797, 1103, 1766, 1421, 609, 904, 1086, 560, 496, 366, 1576, 1535, 1027, 308, 1528, 1919, 2200, 1307,
	1924, 2728, 1386, 2355, 1490, 996, 2185, 2361, 1127, 1340, 899, 926, 3624, 2153, 310, 1119, 629, 1885}

// prose is n bytes of report prose after opening: sentences that carry what a report's do and the
// hook's JSON document escapes — quotes, a dash, a citation's anchor — then a run that fills it out.
func prose(opening string, salt, n int) string {
	var b strings.Builder
	b.WriteString(opening)
	for k := 0; ; k++ {
		s := fmt.Sprintf(" The \"adjusted\" series rose to %d.%d percent — against %d the year before%s.", 10+k, salt%10, 7+k, anchor.Token(fmt.Sprintf("C-%04x%04x", salt, k)))
		// A sentence that would leave one byte is left out: the fill is a word and its full stop.
		if left := n - b.Len() - len(s); left < 0 || left == 1 {
			break
		}
		b.WriteString(s)
	}
	if fill := n - b.Len(); fill >= 2 {
		b.WriteString(" " + strings.Repeat("n", fill-2) + ".")
	}
	return b.String()
}

// A DELIVERY AT THE MEASURED SCALE IS HANDED IN AS MANY CALLS AS ITS BYTES NEED (#2040): 36 edits and
// a passage were 37 items, a tool call each, and the lenses filled the calls with commands that read
// nothing. Packed to the item budget as the hook measures it, the same pieces are at most 9 items,
// every one within the budget, and each piece's text reaches the seat as it was cut, in order.
func TestAChangeDeliveryAtTheMeasuredScaleIsHandedInFewItems(t *testing.T) {
	dir := newRun(t)
	const lens, other = "red-lens-voice", "red-lens-logic"
	const (
		lead   = len("In section: ## Area 00\n\nBEFORE:\n")
		middle = len("\n\nAFTER:\n")
	)
	var report strings.Builder
	report.WriteString("# report\n\n")
	olds, news := make([]string, len(measuredChanges)), make([]string, len(measuredChanges))
	for i, size := range measuredChanges {
		if i%6 == 0 {
			fmt.Fprintf(&report, "## Area %02d\n\n", i/6)
		}
		olds[i], news[i] = fmt.Sprintf("Paragraph %02d holds the first figure", i), fmt.Sprintf("Paragraph %02d holds the second figure", i)
		// The change is the paragraph before and after, the new one a byte longer.
		report.WriteString(prose(olds[i]+".", i, (size-lead-middle)/2) + "\n\n")
	}
	report.WriteString("## Method\n\n" + prose("The method opens here.", 100, 3400) + "\n\n" +
		prose("The method is sound "+anchor.Token("G1")+".", 101, 3400) + "\n")

	evs := []*recordpb.Event{
		recordtest.At(t, record.HarnessSeat, "harness:cast", &recordpb.Cast{SeatIds: []string{"red-chair", lens, other, "blue-respond", "judge"}}),
		recordtest.At(t, record.HarnessSeat, "harness:ingest", &recordpb.ReportPart{Text: proto.String(report.String())}),
	}
	// The lens's first sitting and its full re-read, each with the whole report delivered at head 2.
	for i := range 2 {
		evs = append(evs,
			recordtest.At(t, "red-chair", fmt.Sprintf("chair:dispatch:%d", i), &recordpb.Dispatch{SeatId: proto.String(lens), Pin: proto.Int64(2)}),
			recordtest.At(t, lens, fmt.Sprintf("lens:register:%d", i), &recordpb.Register{}),
			recordtest.At(t, lens, fmt.Sprintf("lens:read:%d", i), &recordpb.ReportRead{Head: proto.Int64(2)}))
	}
	evs = append(evs,
		recordtest.At(t, lens, "lens:mint", &recordpb.Mint{GapId: proto.String("G1"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
			Problem: proto.String("p"), AcceptanceCheck: proto.String("c"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT),
			Severity: recordtest.P(recordpb.Grade_GRADE_LOW), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM)}),
		recordtest.At(t, "blue-respond", "blue:register", &recordpb.Register{}))
	for i := range measuredChanges {
		evs = append(evs, recordtest.At(t, "blue-respond", fmt.Sprintf("blue:edit:%d", i), &recordpb.BlueEdit{
			Answers: proto.String("G1"), Old: proto.String(olds[i]), New: proto.String(news[i]), EditKey: proto.String(fmt.Sprintf("E%d", i))}))
	}
	head := int64(len(evs))
	evs = append(evs,
		recordtest.At(t, "red-chair", "chair:dispatch:2", &recordpb.Dispatch{SeatId: proto.String(lens), Pin: proto.Int64(head)}),
		recordtest.At(t, lens, "lens:register:2", &recordpb.Register{}))
	recordtest.Seed(t, dir, append(evs, recordtest.SettledQuestion(t)...)...)
	run := mustRun(t, dir)

	// THE PIECES AS THEY STAND ALONE: a budget that refuses every item of several is the delivery of
	// one item for each edit and passage, and the fixture is held to the measured sizes by it.
	alone, err := record.CutDelivery(run, lens, nil, func(label, text string) bool {
		return !strings.HasSuffix(label, "EACH UNDER A HEADER NAMING IT") && itemFits("lens")(label, text)
	})
	if err != nil {
		t.Fatal(err)
	}
	if alone.Whole || len(alone.Pieces) != len(measuredChanges)+1 {
		t.Fatalf("fixture: the delivery is %d pieces (whole %v), want the %d changes and the passage", len(alone.Pieces), alone.Whole, len(measuredChanges))
	}
	text := 0
	for i, p := range alone.Pieces {
		text += len(p.Text)
		if i == len(measuredChanges) {
			if p.Label != "THE PASSAGE OF GAP G1" || len(p.Text) < 6000 {
				t.Fatalf("fixture: the last piece is %q of %d bytes, want G1's passage of 6 KB", p.Label, len(p.Text))
			}
			continue
		}
		if want := measuredChanges[i]; p.Label != "A CHANGE TO THE REPORT" || len(p.Text) < want-1 || len(p.Text) > want+1 {
			t.Fatalf("fixture: piece %d is %q of %d bytes, want a change of %d", i+1, p.Label, len(p.Text), want)
		}
	}

	var d delivered
	var items []string
	for range len(alone.Pieces) + 1 {
		item, now, err := handReportText(run, lens, nil, d)
		if err != nil {
			t.Fatalf("handing item %d: %v", len(items)+1, err)
		}
		if item == "" {
			break
		}
		items, d = append(items, item), now
	}
	if d.Report == nil || d.Report.Handed != len(d.Report.Pieces) || len(items) != len(d.Report.Pieces) {
		t.Fatalf("the delivery was not handed to its end in %d calls: %+v", len(items), d.Report)
	}
	t.Logf("%d pieces, %d bytes of text: %d items packed, %d as one item each", len(alone.Pieces), text, len(items), len(alone.Pieces))
	if len(items) > 9 {
		t.Errorf("%d pieces, %d bytes of text, were handed in %d items, want at most 9", len(alone.Pieces), text, len(items))
	}
	var all strings.Builder
	for i, item := range items {
		if !strings.HasPrefix(item, fmt.Sprintf("REPORT TEXT, item %d of %d of this sitting's delivery — ", i+1, len(items))) {
			t.Errorf("item %d opens %q", i+1, item[:80])
		}
		if n := renderedSize(item); n > DeliveryBudget {
			t.Errorf("item %d renders to %d bytes, over the item budget of %d", i+1, n, DeliveryBudget)
		}
		all.WriteString(item)
	}
	// EVERY PIECE REACHES THE SEAT AS IT WAS CUT, UNDER ITS OWN LABEL, IN ORDER: its label in the header
	// above its text, or in the item's opening line where the item holds it alone.
	at, handed := 0, all.String()
	for i, p := range alone.Pieces {
		j := strings.Index(handed[at:], "=== "+p.Label+" ===\n\n"+p.Text)
		if j < 0 {
			j = strings.Index(handed[at:], " — "+p.Label+". ")
			if k := strings.Index(handed[at:], "\n\n"+p.Text+"\n"); j < 0 || k < j {
				t.Fatalf("piece %d (%s, %d bytes) is not handed under its label after the piece before it", i+1, p.Label, len(p.Text))
			}
		}
		at += j + len(p.Text)
	}
}
