package fuzz

import (
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchortext"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// AN ACT ANSWERS ONLY A GAP WHOSE SUBJECT IT CHANGES (§III.B1), so the drive reads where a gap's subject
// stands before it answers the gap, and answers none whose subject no edit, citation or computation of
// the report changes.

// counterLead is the sentence a counter-edit puts before a gap's sentence, or takes off it: an addition
// at the sentence answers the gap (R-MEETS) and leaves every word another drive quotes.
const counterLead = "Seen again. "

// counterPair is an edit changing gapID's subject on the report cur that is not red's proposed text: the
// cost sentence's swap where the gap stands on it, or its section holds it; else counterLead put before
// the gap's sentence, or taken off it. Where no edit of the report changes the subject it is why.
func (r *runner) counterPair(cur, gapID string) (old, new, why string) {
	fam, err := record.FamilyOf(r.run())
	if err != nil {
		return "", "", err.Error()
	}
	g := fam.Gap(gapID)
	if g == nil || g.Mint == nil {
		return "", "", "the record holds no such gap"
	}
	swapOld, swapNew := "rising over time", "climbing sharply"
	if !strings.Contains(cur, swapOld) {
		swapOld, swapNew = swapNew, swapOld
	}
	within := func(start, end int) bool {
		i := strings.Index(cur, swapOld)
		return i >= start && i >= 0 && i < end
	}
	switch g.Mint.GetAboutKind() {
	case recordpb.AboutKind_ABOUT_KIND_SECTION:
		h, ok := anchortext.HeadingHolding(cur, gapID)
		if !ok || !within(h.Start, h.End(cur)) {
			return "", "", "the cost sentence is in no section whose heading holds its marker"
		}
		return swapOld, swapNew, ""
	case recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED, recordpb.AboutKind_ABOUT_KIND_ANCHOR:
	default:
		return "", "", "no edit of the report changes what it is about"
	}
	pos := strings.Index(cur, anchor.Token(gapID))
	if pos < 0 {
		pos = strings.Index(cur, anchor.Token(g.Mint.GetAboutRef()))
	}
	if pos < 0 {
		return "", "", "its marker is not in the report"
	}
	for _, sp := range anchor.Sentences(cur) {
		if pos < sp[0] || pos >= sp[1] {
			continue
		}
		if within(sp[0], sp[1]) {
			return swapOld, swapNew, ""
		}
		words := cur[sp[0]:sp[1]]
		if i := strings.Index(words, "<!--"); i >= 0 {
			words = words[:i]
		}
		if f := strings.Fields(words); len(f) > 5 {
			words = strings.Join(f[:5], " ")
		}
		words = strings.TrimRight(words, ". ")
		if words == "" {
			break
		}
		if strings.HasSuffix(cur[:sp[0]], counterLead) {
			return counterLead + words, words, ""
		}
		return words, counterLead + words, ""
	}
	return "", "", "its marker stands in no sentence of prose"
}

// evidenceAnswers reports whether a citation or a computation placed at quote answers gapID: one on a
// sentence or an anchor, or on the section quote stands in.
func (r *runner) evidenceAnswers(gapID, quote string) bool {
	switch r.aboutKindOf(gapID) {
	case recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED, recordpb.AboutKind_ABOUT_KIND_ANCHOR:
		return true
	case recordpb.AboutKind_ABOUT_KIND_SECTION:
		cur, err := record.RenderRun(r.run())
		if err != nil {
			return false
		}
		h, ok := anchortext.HeadingHolding(cur, gapID)
		return ok && strings.Contains(plainText(cur[h.Start:h.End(cur)]), quote)
	}
	return false
}
