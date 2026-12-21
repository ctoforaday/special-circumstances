package record

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// A CHANGE DELIVERY IS PACKED TO THE ITEM BUDGET (#2040). A seat is handed one item per tool call, so
// a delivery of one item per edit costs a call per edit whatever the edits weigh: 37 to 40 calls for
// 71 to 91 KB in the run the issue measures, most of them filled with calls that read nothing. The
// changes and passages share items while the item fits, as the whole report's sections do.

const (
	changeLabel = "A CHANGE TO THE REPORT"
	manyLabel   = ", EACH UNDER A HEADER NAMING IT"
)

// within is an item budget of n bytes on a piece's label and text together.
func within(n int) func(label, text string) bool {
	return func(label, text string) bool { return len(label)+len(text) <= n }
}

// weight is what within measures of p.
func weight(p DeliveryPiece) int { return len(p.Label) + len(p.Text) }

// under is each text item p holds under label: the item's own text where label is the item's, and
// otherwise what stands between each header holding label and the next piece's, or the item's end.
func under(p DeliveryPiece, label string) []string {
	if p.Label == label {
		return []string{p.Text}
	}
	if !strings.HasSuffix(p.Label, manyLabel) {
		return nil
	}
	var out []string
	for _, piece := range strings.Split("\n\n"+p.Text, "\n\n=== ")[1:] {
		if text, ok := strings.CutPrefix(piece, label+" ===\n\n"); ok {
			out = append(out, text)
		}
	}
	return out
}

// handsUnder is whether the cut hands, under label, a text for which has holds.
func handsUnder(ps []DeliveryPiece, label string, has func(text string) bool) bool {
	return slices.ContainsFunc(ps, func(p DeliveryPiece) bool { return slices.ContainsFunc(under(p, label), has) })
}

func TestChangesAndPassagesThatFitOneItemShareIt(t *testing.T) {
	changes := []DeliveryPiece{
		{Label: changeLabel, Text: "In section: ## Findings\n\nBEFORE:\nThe sky is green.\n\nAFTER:\nThe sky is blue."},
		{Label: changeLabel, Text: "ADDED:\nA new paragraph."},
	}
	passages := []DeliveryPiece{{Label: "THE PASSAGE OF GAP G1", Text: "## Method\n\nThe method is sound."}}
	got := pieces(changes, passages, func(string, string) bool { return true })
	want := []DeliveryPiece{{
		Label: "2 CHANGES AND 1 PASSAGE, EACH UNDER A HEADER NAMING IT",
		Text: "=== A CHANGE TO THE REPORT ===\n\n" +
			"In section: ## Findings\n\nBEFORE:\nThe sky is green.\n\nAFTER:\nThe sky is blue.\n\n" +
			"=== A CHANGE TO THE REPORT ===\n\n" +
			"ADDED:\nA new paragraph.\n\n" +
			"=== THE PASSAGE OF GAP G1 ===\n\n" +
			"## Method\n\nThe method is sound.",
	}}
	if !slices.Equal(got, want) {
		t.Fatalf("three pieces that fit one item were cut as\n%q\nwant\n%q", got, want)
	}
	for label, want := range map[string]string{
		"1 CHANGE AND 2 PASSAGES" + manyLabel: pieces(changes[:1], append(passages, DeliveryPiece{Label: "THE PASSAGE OF GAP G2", Text: "p"}), within(1<<20))[0].Label,
		"2 CHANGES" + manyLabel:               pieces(changes, nil, within(1<<20))[0].Label,
		"2 PASSAGES" + manyLabel:              pieces(nil, append(passages, DeliveryPiece{Label: "THE PASSAGE OF GAP G2", Text: "p"}), within(1<<20))[0].Label,
	} {
		if label != want {
			t.Errorf("an item's label counts its pieces as %q, want %q", want, label)
		}
	}
}

// THE BUDGET IS ASKED OF THE ITEM AS IT RENDERS: the label that counts its pieces and the text with
// every piece's header. At a budget of exactly two pieces joined the third starts the next item; one
// byte less and the second does.
func TestThePieceThatWouldOverflowAnItemStartsTheNext(t *testing.T) {
	var changes []DeliveryPiece
	for _, c := range "abc" {
		changes = append(changes, DeliveryPiece{Label: changeLabel, Text: strings.Repeat(string(c), 100)})
	}
	two := DeliveryPiece{Label: "2 CHANGES" + manyLabel,
		Text: "=== " + changeLabel + " ===\n\n" + changes[0].Text + "\n\n=== " + changeLabel + " ===\n\n" + changes[1].Text}
	three := DeliveryPiece{Label: "3 CHANGES" + manyLabel, Text: two.Text + "\n\n=== " + changeLabel + " ===\n\n" + changes[2].Text}
	for _, c := range []struct {
		name   string
		budget int
		want   []DeliveryPiece
	}{
		{"all three fit", weight(three), []DeliveryPiece{three}},
		{"the third overflows by a byte", weight(three) - 1, []DeliveryPiece{two, changes[2]}},
		{"two fit exactly", weight(two), []DeliveryPiece{two, changes[2]}},
		{"the second overflows by a byte", weight(two) - 1, changes},
	} {
		got := pieces(changes, nil, within(c.budget))
		if !slices.Equal(got, c.want) {
			t.Errorf("%s (budget %d): cut as\n%q\nwant\n%q", c.name, c.budget, got, c.want)
		}
		for i, p := range got {
			if weight(p) > c.budget {
				t.Errorf("%s: item %d weighs %d, over the budget of %d", c.name, i+1, weight(p), c.budget)
			}
		}
	}
}

// A PIECE TOO LARGE FOR AN ITEM IS SPLIT AS IT IS WITH NOTHING BESIDE IT, and the pieces on each side
// of it still share their items.
func TestAPieceTooLargeForAnItemIsSplitAloneAndItsNeighboursStillPack(t *testing.T) {
	small := func(s string) DeliveryPiece { return DeliveryPiece{Label: changeLabel, Text: strings.Repeat(s, 40)} }
	var big strings.Builder
	for i := range 40 {
		fmt.Fprintf(&big, "Sentence %d of a long paragraph. ", i)
	}
	large := DeliveryPiece{Label: changeLabel, Text: big.String()}
	const budget = 400
	alone := pieces([]DeliveryPiece{large}, nil, within(budget))
	if len(alone) < 2 {
		t.Fatalf("fixture: a %d-byte piece was not split at a budget of %d", len(large.Text), budget)
	}
	var joined strings.Builder
	for i, p := range alone {
		if want := changeLabel + " (continued)"; (i == 0 && p.Label != changeLabel) || (i > 0 && p.Label != want) {
			t.Errorf("part %d of the split piece is labelled %q", i+1, p.Label)
		}
		joined.WriteString(p.Text)
	}
	if joined.String() != large.Text {
		t.Fatalf("the split piece's parts do not concatenate to its text")
	}

	got := pieces([]DeliveryPiece{small("a"), small("b"), large, small("c"), small("d")}, nil, within(budget))
	pair := func(a, b string) DeliveryPiece {
		return DeliveryPiece{Label: "2 CHANGES" + manyLabel,
			Text: "=== " + changeLabel + " ===\n\n" + strings.Repeat(a, 40) + "\n\n=== " + changeLabel + " ===\n\n" + strings.Repeat(b, 40)}
	}
	want := append(append([]DeliveryPiece{pair("a", "b")}, alone...), pair("c", "d"))
	if !slices.Equal(got, want) {
		t.Fatalf("an oversize piece between small ones was cut as\n%q\nwant\n%q", got, want)
	}
}

// AN ITEM OF ONE PIECE IS THE PIECE: its own label, its own text, no header added.
func TestAnItemOfOnePieceIsThePiece(t *testing.T) {
	for _, p := range []DeliveryPiece{
		{Label: changeLabel, Text: "BEFORE:\nOld.\n\nAFTER:\nNew."},
		{Label: "CHANGE 1 OF 1 BEHIND red-lens-logic'S PIN", Text: "ADDED:\nA paragraph."},
	} {
		if got := pieces([]DeliveryPiece{p}, nil, func(string, string) bool { return true }); !slices.Equal(got, []DeliveryPiece{p}) {
			t.Errorf("one change was cut as %q, want it unchanged: %q", got, p)
		}
	}
	passage := DeliveryPiece{Label: "THE PASSAGE OF GAP G1, ITS MARKER NOT IN THE REPORT; ITS RECORDED LOCATION", Text: "§2"}
	if got := pieces(nil, []DeliveryPiece{passage}, func(string, string) bool { return true }); !slices.Equal(got, []DeliveryPiece{passage}) {
		t.Errorf("one passage was cut as %q, want it unchanged: %q", got, passage)
	}
	// Pieces that each fill an item share none, and each is handed as it is.
	each := []DeliveryPiece{{Label: changeLabel, Text: strings.Repeat("a", 300)}, {Label: changeLabel, Text: strings.Repeat("b", 300)}}
	if got := pieces(each, nil, within(350)); !slices.Equal(got, each) {
		t.Errorf("two pieces that fit no item together were cut as %q, want each unchanged", got)
	}
}

// A PASSAGE ANOTHER PIECE CARRIES WHOLE IS HANDED ONCE, and the item's count is of what it holds.
func TestAPassageAChangeCarriesIsNotCountedInTheItem(t *testing.T) {
	changes := []DeliveryPiece{
		{Label: changeLabel, Text: "BEFORE:\nThe sky is green.\n\nAFTER:\nThe sky is blue."},
		{Label: changeLabel, Text: "ADDED:\nA new paragraph."},
	}
	got := pieces(changes, []DeliveryPiece{{Label: "THE PASSAGE OF GAP G1", Text: "The sky is blue."}}, func(string, string) bool { return true })
	if len(got) != 1 || got[0].Label != "2 CHANGES"+manyLabel || strings.Contains(got[0].Text, "THE PASSAGE OF GAP G1") {
		t.Fatalf("a passage a change carries whole was cut as %q", got)
	}
}

// THE CHAIR'S CHANGES KEEP THE HEADER THAT NAMES THEIR AREA, AND TWO AREAS SHARE NO ITEM: each stale
// area's changes are packed among themselves.
func TestTheChairsChangesPackWithinTheirArea(t *testing.T) {
	const other = "red-lens-logic"
	b := newStage(t).cast(evLens, other, "red-chair", "blue-respond", "judge").ingest().register("red-chair").
		sitHooked(2, evLens, "a1", true).sitHooked(2, other, "a2", true)
	paragraphs := []string{"The first added paragraph.", "The second added paragraph.", "The third added paragraph."}
	for _, p := range paragraphs {
		b.add("harness", &recordpb.ReportPart{Text: proto.String("\n\n" + p)})
	}
	run := b.seed()

	cut, err := CutDelivery(run, "red-chair", []string{evLens, other}, func(string, string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(cut.Pieces) != 2 {
		t.Fatalf("two areas' changes were cut into %d items, want one for each area: %q", len(cut.Pieces), cut.Pieces)
	}
	budget := 1 << 20
	for i, area := range []string{evLens, other} {
		p := cut.Pieces[i]
		if p.Label != "3 CHANGES"+manyLabel || strings.Count(p.Text, "=== ") != 3 {
			t.Fatalf("item %d is not %s's three changes, each under its header: %q", i+1, area, p)
		}
		// Each change keeps the number its area's spot-check bears it by.
		for k, para := range paragraphs {
			got := under(p, fmt.Sprintf("CHANGE %d OF 3 BEHIND %s'S PIN", k+1, area))
			if len(got) != 1 || !strings.HasPrefix(got[0], "In section: # report\n\nADDED:\n") || !strings.HasSuffix(got[0], para) {
				t.Errorf("change %d under %s's numbered header is %q, want %q as added", k+1, area, got, para)
			}
		}
		budget = min(budget, weight(p)-1)
	}

	// A budget one byte short of an area's three changes: its third starts an item of its own, labelled
	// as it is with nothing beside it, and the next area's first does not join it.
	cut, err = CutDelivery(run, "red-chair", []string{evLens, other}, within(budget))
	if err != nil {
		t.Fatal(err)
	}
	var labels []string
	for _, p := range cut.Pieces {
		labels = append(labels, p.Label)
	}
	if want := []string{"2 CHANGES" + manyLabel, "CHANGE 3 OF 3 BEHIND " + evLens + "'S PIN", "2 CHANGES" + manyLabel, "CHANGE 3 OF 3 BEHIND " + other + "'S PIN"}; !slices.Equal(labels, want) {
		t.Fatalf("at a budget of two changes the chair's items are %q, want %q", labels, want)
	}
}

// A LENS'S CHANGE DELIVERY IS CUT INTO AS FEW ITEMS AS ITS BYTES NEED, IN ORDER: every edit since its
// pin and its own gap's passage reach it, each under its own header, and the item count follows the
// budget, not the edit count.
func TestALensesChangesSinceItsPinArePackedToTheBudget(t *testing.T) {
	const edits = 12
	var report strings.Builder
	report.WriteString("# report\n\n## Findings\n\n")
	for i := range edits {
		fmt.Fprintf(&report, "Finding %d stands as first written, with enough words around it to weigh something.\n\n", i)
	}
	report.WriteString("## Method\n\nThe method is sound " + anchor.Token("G1") + ".\n")
	b := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").
		add("harness", &recordpb.ReportPart{Text: proto.String(report.String())}).
		register("red-chair").readFully(2, evLens).mint(evLens, "G1", "high")
	for i := range edits {
		b.edit("G1", fmt.Sprintf("Finding %d stands as first written", i), fmt.Sprintf("Finding %d stands as reworded", i))
	}
	b = b.sitUnserved(b.head(), evLens)
	run := b.seed()

	check := func(t *testing.T, ps []DeliveryPiece) {
		t.Helper()
		var all strings.Builder
		for _, p := range ps {
			all.WriteString(p.Text + "\n")
		}
		at := 0
		for i := range edits {
			want := fmt.Sprintf("BEFORE:\nFinding %d stands as first written", i)
			j := strings.Index(all.String()[at:], want)
			if j < 0 {
				t.Fatalf("edit %d is not delivered, or not in the order it was made", i)
			}
			at += j
			if !handsUnder(ps, changeLabel, func(text string) bool {
				return strings.Contains(text, want) && strings.Contains(text, fmt.Sprintf("AFTER:\nFinding %d stands as reworded", i))
			}) {
				t.Errorf("edit %d is not delivered under %q as its paragraph before and after", i, changeLabel)
			}
		}
		if !handsUnder(ps, "THE PASSAGE OF GAP G1", func(text string) bool { return strings.Contains(text, "The method is sound") }) {
			t.Errorf("the lens's own gap G1 has no passage under its header: %q", ps)
		}
	}

	whole, err := CutDelivery(run, evLens, nil, func(string, string) bool { return true })
	if err != nil {
		t.Fatal(err)
	}
	if len(whole.Pieces) != 1 || whole.Pieces[0].Label != fmt.Sprintf("%d CHANGES AND 1 PASSAGE", edits)+manyLabel {
		t.Fatalf("with no budget the delivery is %d items, want one holding every change and the passage: %q", len(whole.Pieces), whole.Pieces)
	}
	check(t, whole.Pieces)

	const budget = 1200
	cut, err := CutDelivery(run, evLens, nil, within(budget))
	if err != nil {
		t.Fatal(err)
	}
	check(t, cut.Pieces)
	total := 0
	for i, p := range cut.Pieces {
		if weight(p) > budget {
			t.Errorf("item %d weighs %d, over the budget of %d", i+1, weight(p), budget)
		}
		total += weight(p)
	}
	if most := 2*total/budget + 1; len(cut.Pieces) < 2 || len(cut.Pieces) > most || len(cut.Pieces) >= edits {
		t.Fatalf("%d edits and a passage, %d bytes at a budget of %d, were cut into %d items, want from 2 to %d", edits, total, budget, len(cut.Pieces), most)
	}
}
