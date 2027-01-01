// Package reportheading is the report's headings as every reader compares them, and the three
// sections assembly composes from the inquiries on the record, with the fates each holds.
//
// IT IS A LEAF so the record can ask what the report prints. Assembly (internal/report) lays the
// inquiry sections out from InquirySections and parts the report's text by HeadingKey; the record
// (internal/record) reads the same two to say which gaps a fate blue changed is an act on: a gap
// anchored on the section that prints that inquiry (ruled by gblock 2026-11-05). internal/report
// imports the record, so neither could ask the other.
package reportheading

import (
	"slices"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
)

// NoteOpen is what opens a footnote reference or definition.
const NoteOpen = "[^"

// HEADINGS ARE READ ONE WAY, by every reader: the composer that parts the report's text, the refusals
// at the write, the view that slices the assembled document, and the record's reading of a gap
// anchored on a section.
//
// HeadingKey folds a heading to its comparison key: two headings name the same section when they agree
// after their anchors and note references are taken out, case is folded, runs of whitespace are single
// spaces and a trailing "(in full)" is dropped. The note references are read as text (NoteRefsIn): a
// heading is read one line at a time, with no definition in reach to resolve them.
func HeadingKey(h string) string {
	h = anchor.Replace(h, func(string, string) string { return "" })
	for _, sp := range slices.Backward(NoteRefsIn(h)) {
		h = h[:sp[0]] + h[sp[1]:]
	}
	h = strings.ToLower(strings.Join(strings.Fields(h), " "))
	return strings.TrimSpace(strings.TrimSuffix(h, " (in full)"))
}

// NoteRefsIn is the span of each `[^label]` s holds as text: not escaped, its label one or more
// characters up to the first "]", with no "[" and no line break in it. It is how a reference reads
// where no definition is in reach to resolve it — a run the parser left as prose, or one line read
// alone.
func NoteRefsIn(s string) (spans [][2]int) {
	for i := 0; ; {
		j := strings.Index(s[i:], NoteOpen)
		if j < 0 {
			return spans
		}
		at := i + j
		i = at + len(NoteOpen)
		if EscapedAt(s, at) {
			continue
		}
		end := strings.IndexAny(s[i:], "]\n[")
		if end <= 0 || s[i+end] != ']' {
			continue
		}
		spans = append(spans, [2]int{at, i + end + 1})
	}
}

// EscapedAt reports whether the byte at i of s is escaped, and so is text: an odd run of backslashes
// stands before it. It is the one reading of the escape, for a `[^` and for a `<`.
func EscapedAt[T ~string | ~[]byte](s T, i int) bool {
	n := 0
	for j := i - 1; j >= 0 && s[j] == '\\'; j-- {
		n++
	}
	return n%2 == 1
}

// InquirySection is one section assembly composes from the inquiries: its heading, and the fates it
// holds, by the status word.
type InquirySection struct {
	Heading string
	Holds   func(status string) bool
}

// EACH SECTION MEANS ONE THING, in the three descriptive areas a reader gets:
//
//	Research areas               what was ANSWERED: `confirmed` and `refuted`. A refutation is an
//	                             answer, and it stands beside the confirmations.
//	Future research directions   what the question STILL NEEDS: `deferred` (not tried to an answer),
//	                             `abandoned` (tried, and no answer came), and `proposed` and
//	                             `underway`, which are not finished. An unfinished inquiry holds the
//	                             PASS, so one is on a final report only where the run ended without
//	                             a PASS, and its fate, on its row, is why it stands here.
//	Alternatives considered      `declined`: what the question does NOT need, or another inquiry on
//	                             the record asks.
//
// # Every fate has a section
//
// A seat's recorded reasoning must reach the reader, so an undecided inquiry prints as every other
// does: a status no section held would vanish from the report entirely.
//
// setAside is the COMPLEMENT of the other two, so a status no predicate names cannot silently match
// nothing.
var InquirySections = []InquirySection{
	{Heading: "Research areas", Holds: Ran},
	{Heading: "Future research directions", Holds: needed},
	{Heading: "Alternatives considered", Holds: setAside},
}

// InquirySectionOf is the heading of the section that prints an inquiry whose fate is status.
func InquirySectionOf(status string) string {
	for _, s := range InquirySections {
		if s.Holds(status) {
			return s.Heading
		}
	}
	return "" // unreachable: setAside is the complement of the other two
}

// Ran is the fates of an approach that ran and ANSWERED: its reason is what it FOUND, where the reason
// of any other is WHY it stands where it does.
func Ran(status string) bool { return status == "confirmed" || status == "refuted" }

// needed is the fates of an inquiry the question needs and nothing has answered.
func needed(status string) bool {
	return status == "proposed" || status == "underway" || status == "deferred" || status == "abandoned"
}

func setAside(status string) bool { return !Ran(status) && !needed(status) }
