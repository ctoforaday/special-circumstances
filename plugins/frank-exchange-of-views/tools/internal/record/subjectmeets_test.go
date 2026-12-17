package record

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// AN EDIT MEETING A GAP'S SENTENCE ANSWERS IT ONLY WHERE IT CHANGES A WORD (R-MEETS, ruled 2026-11-28):
// an addition at the sentence repairs it while the sentence's own words stay, and a move of the gap's
// marker alone changes no word. Each half is a row: the span meeting the sentence, and the word change.
func TestAnEditMeetingAGapsSentenceAnswersItOnlyByChangingAWord(t *testing.T) {
	const g = "G-0000000a"
	tok := anchor.Token(g)
	before := "# Costs\n\nThe sea is green. The cost is high" + tok + ". The sky is blue.\n" // the marker as a mint places it
	for _, c := range []struct {
		name     string
		old, new string
		want     bool
	}{
		{"an addition at the sentence", "The cost is high" + tok + ".", "The cost is high" + tok + ". It was measured twice.", true},
		{"a reword of the sentence", "The cost is high", "The cost is moderate", true},
		{"a move of the marker alone", "The cost is high" + tok + ".", "The cost" + tok + " is high.", false},
		{"a whitespace change alone", "The cost is high", "The cost  is high", false},
		{"an edit of the sentence before", "The sea is green", "The sea is teal", false},
		{"an edit of the next sentence", "The sky is blue.", "The sky is grey.", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := &recordpb.BlueEdit{Old: proto.String(c.old), New: proto.String(c.new)}
			if got := editMeetsSentence(before, []string{g}, b); got != c.want {
				t.Errorf("editMeetsSentence(%q -> %q) = %v, want %v", c.old, c.new, got, c.want)
			}
		})
	}
}
