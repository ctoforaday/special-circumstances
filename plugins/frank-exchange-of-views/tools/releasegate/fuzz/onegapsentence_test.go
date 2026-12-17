package fuzz

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// TestTheOneGapOracleReadsTheGapsThatQuoteASentence plants two open quote gaps of one class in one
// sentence, which the oracle counts, and every neighbour the rule admits, which it does not: two gaps
// about the section whose heading holds both tokens among them.
func TestTheOneGapOracleReadsTheGapsThatQuoteASentence(t *testing.T) {
	const a, b = "G-0000000a", "G-0000000b"
	class, other := recordpb.GapClass_GAP_CLASS_POLICY_WITHOUT_MECHANISM, recordpb.GapClass_GAP_CLASS_UNCLASSIFIED
	quote := func(id string, c recordpb.GapClass, open bool) *record.Gap {
		return &record.Gap{ID: id, Open: open, Mint: &recordpb.Mint{Class: c.Enum(), Location: proto.String("a sentence")}}
	}
	section := func(id string) *record.Gap {
		return &record.Gap{ID: id, Open: true, Mint: &recordpb.Mint{Class: class.Enum(),
			AboutKind: recordpb.AboutKind_ABOUT_KIND_SECTION.Enum(), AboutRef: proto.String("one")}}
	}
	oneSentence := "# one\n\nIt holds" + anchor.Token(a) + anchor.Token(b) + ".\n"
	twoSentences := "# one\n\nIt holds" + anchor.Token(a) + ". So does this" + anchor.Token(b) + ".\n"
	heading := "# one" + anchor.Token(a) + anchor.Token(b) + "\n\nIt holds.\n"
	for _, c := range []struct {
		name, report string
		gaps         []*record.Gap
		most         int
	}{
		{"two of a class quote one sentence", oneSentence, []*record.Gap{quote(a, class, true), quote(b, class, true)}, 2},
		{"two classes", oneSentence, []*record.Gap{quote(a, class, true), quote(b, other, true)}, 1},
		{"one is closed", oneSentence, []*record.Gap{quote(a, class, false), quote(b, class, true)}, 1},
		{"two sentences", twoSentences, []*record.Gap{quote(a, class, true), quote(b, class, true)}, 1},
		{"two quote one heading", heading, []*record.Gap{quote(a, class, true), quote(b, class, true)}, 2},
		{"two about one section", heading, []*record.Gap{section(a), section(b)}, 0},
		{"one quotes the heading, one is about the section", heading, []*record.Gap{quote(a, class, true), section(b)}, 1},
		{"no token", "# one\n\nIt holds.\n", []*record.Gap{quote(a, class, true), quote(b, class, true)}, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			most, breach := oneGapPerSentence(c.report, c.gaps)
			if most != c.most || (breach != "") != (c.most > 1) {
				t.Errorf("most = %d, breach %q; want %d", most, breach, c.most)
			}
		})
	}
}
