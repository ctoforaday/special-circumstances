package sittingwrite

import (
	"encoding/json"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

const passageGap, otherGap, aCite = "G-0a1b2c3d", "G-ffffffff", "C-0a1b2c3d"

// A CLIPPED PASSAGE HOLDS THE SENTENCE ITS GAP IS ABOUT, as the report prints it: location is that
// sentence with its anchors stripped, and the report carries them inside it.
func TestAClippedPassageHoldsItsGapsSentenceAsPrinted(t *testing.T) {
	gap, other, cite := anchor.Token(passageGap), anchor.Token(otherGap), anchor.Token(aCite)
	filler := strings.Repeat("Ünïcödé filler of no interest. ", 100)
	// wall is anchors enough that any cut beside the sentence falls in one of them.
	wall := strings.Repeat("w"+cite, 60)
	for _, tc := range []struct{ name, location, before, sentence, after string }{
		{"no anchor inside", "Costs rose sharply.", filler, "Costs rose sharply.", " " + filler},
		{"the gap's anchor before the stop", "Costs rose sharply.", filler, "Costs rose sharply" + gap + ".", " " + filler},
		{"anchors mid-sentence and at the stop", "Costs rose, then fell.", filler, "Costs rose" + cite + ", then fell" + cite + gap + ".", " " + filler},
		{"a line break the location folds", "Costs rose sharply.", filler, "Costs rose\nsharply" + gap + ".", " " + filler},
		{"said twice, its own the second", "Costs rose sharply.", "Costs rose sharply" + other + ". " + filler, "Costs rose sharply" + gap + ".", " " + filler},
		{"said twice, neither its own", "Costs rose sharply.", filler, "Costs rose sharply.", " " + filler + "Again: Costs rose sharply."},
		{"anchors where the cuts fall", "Costs rose sharply.", filler + wall + " ", "Costs rose sharply" + gap + ".", " " + wall + filler},
	} {
		passage := tc.before + tc.sentence + tc.after
		for _, context := range []int{clipContext, 0} {
			got := clipPassage(passage, passageGap, tc.location, context)
			kept := strings.TrimSuffix(strings.TrimPrefix(got, "…"), "…")
			at := strings.Index(passage, kept)
			if at < 0 || at > len(tc.before) || at+len(kept) < len(tc.before)+len(tc.sentence) {
				t.Errorf("%s, context %d: the sentence as printed is not in it:\n%s", tc.name, context, got)
			}
			if context == 0 && kept != tc.sentence {
				t.Errorf("%s: the sentence alone is %q, want %q", tc.name, kept, tc.sentence)
			}
			anchors := 0
			anchor.Each(kept, func(_, _ int, _ string) { anchors++ })
			if opened, closed := strings.Count(kept, "<!"), strings.Count(kept, "->"); opened != anchors || closed != anchors {
				t.Errorf("%s, context %d: an anchor is cut through:\n%s", tc.name, context, got)
			}
			if !utf8.ValidString(got) || len(kept) > len(tc.sentence)+3*clipContext {
				t.Errorf("%s, context %d: %d bytes kept, valid %v", tc.name, context, len(kept), utf8.ValidString(got))
			}
		}
	}
}

// A PASSAGE THAT DOES NOT HOLD THE SENTENCE IS NOT HANDED AS IF IT DID: the item says so in a field of its
// own, and carries none of it.
func TestAPassageWithoutItsGapsSentenceIsLeftOutAndSaysSo(t *testing.T) {
	g := record.WorkGapJSON{ID: passageGap, Problem: "the problem", YourTurn: true, Location: "Costs rose sharply.",
		Passage: strings.Repeat("Prose about something else. ", 600), MintedBy: "red-lens-logic", Backing: []record.GapBackingJSON{}}
	text := RenderDispatchDelivery(record.WorkJSON{Open: []record.WorkGapJSON{g}, Sitting: record.SittingJSON{Seat: "red-lens-logic", Role: "lens", Open: []record.Item{}}})
	var d struct {
		Current struct {
			Gap map[string]any `json:"gap"`
		} `json:"current"`
	}
	if err := json.Unmarshal([]byte(text[strings.Index(text, "{"):]), &d); err != nil {
		t.Fatal(err)
	}
	got := d.Current.Gap
	if got["passage_unplaced"] != passageUnplaced || got["passage_clipped"] != nil || strings.Contains(text, "something else") || got["location"] != g.Location {
		t.Errorf("unplaced %v, clipped %v, passage %.80v", got["passage_unplaced"], got["passage_clipped"], got["passage"])
	}
}
