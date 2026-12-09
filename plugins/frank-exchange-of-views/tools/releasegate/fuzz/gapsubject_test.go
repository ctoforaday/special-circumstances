package fuzz

import (
	"cmp"
	"slices"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchortext"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportheading"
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
	kind := r.aboutKindOf(gapID)
	if kind != recordpb.AboutKind_ABOUT_KIND_SECTION {
		return evidenceAnswersIn("", kind, gapID, quote)
	}
	cur, err := record.RenderRun(r.run())
	if err != nil {
		return false
	}
	return evidenceAnswersIn(cur, kind, gapID, quote)
}

// evidenceAnswersIn is evidenceAnswers on report cur, for a gap about a subject of kind.
func evidenceAnswersIn(cur string, kind recordpb.AboutKind, gapID, quote string) bool {
	switch kind {
	case recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED, recordpb.AboutKind_ABOUT_KIND_ANCHOR:
		return true
	case recordpb.AboutKind_ABOUT_KIND_SECTION:
		h, ok := anchortext.HeadingHolding(cur, gapID)
		return ok && strings.Contains(plainText(cur[h.Start:h.End(cur)]), quote)
	}
	return false
}

// evidenceKind reports whether a gap about a subject of kind takes a citation or a computation
// anywhere: a sentence, an anchor or a section.
func evidenceKind(kind recordpb.AboutKind) bool {
	switch kind {
	case recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED, recordpb.AboutKind_ABOUT_KIND_ANCHOR, recordpb.AboutKind_ABOUT_KIND_SECTION:
		return true
	}
	return false
}

// composedHeading reports whether ref names a section assembly composes from the inquiries' fates.
func composedHeading(ref string) bool {
	key := reportheading.HeadingKey(ref)
	return slices.ContainsFunc(reportheading.InquirySections, func(s reportheading.InquirySection) bool { return reportheading.HeadingKey(s.Heading) == key })
}

// evidenceSubject reports whether a citation or a computation answers a gap on the subject a mint's args
// name, read off its flags and not off the record's own predicate, which it is the drive's check on.
func evidenceSubject(args []string) bool {
	arg := func(flag string) string {
		if i := slices.Index(args, flag); i >= 0 && i+1 < len(args) {
			return args[i+1]
		}
		return ""
	}
	switch arg("--about-kind") {
	case "inquiry", "question", "gap":
		return false
	case "section":
		return !composedHeading(arg("--about"))
	}
	return true
}

// takesEvidence is evidenceSubject for a gap on the record.
func (r *runner) takesEvidence(gapID string) bool {
	kind, ref := r.subjectOfGap(gapID)
	return evidenceSubject([]string{"--about-kind", kind, "--about", ref})
}

// subjectOfGap is the about kind's word and the reference gapID was minted with, "" for a sentence.
func (r *runner) subjectOfGap(gapID string) (kind, ref string) {
	fam, err := record.FamilyOf(r.run())
	if err != nil {
		r.noteActErr("the board could not be read for what " + gapID + " is about: " + err.Error())
		return "", ""
	}
	if g := fam.Gap(gapID); g != nil && g.Mint != nil && g.Mint.AboutKind != nil {
		return recordpb.Word(g.Mint.GetAboutKind()), g.Mint.GetAboutRef()
	}
	return "", ""
}

// unanswerableMint drives the mint args state — a source or computation check about a subject no citation
// or computation answers — and holds it to its refusal, which names the check kind the subject takes. A
// mint another rule refuses first (an open gap of its class on the subject, a ruling's tombstone) says
// nothing about this one, and is not counted; one that lands fails the run.
func (r *runner) unanswerableMint(args []string) {
	out, err := r.exec(args...)
	if err == nil {
		r.noteActErr("a mint whose check no answer to its subject can meet landed: " + strings.Join(args, " "))
		return
	}
	if strings.Contains(out, "takes check kind document only") {
		r.mu.Lock()
		r.unanswerableMintsRefused++
		r.mu.Unlock()
	}
}

// answerByItsAct is blue's act answering a gap no evidence answers, which is the act that changes what the
// gap is about: the inquiry's fate, a fate of an inquiry the composed section prints (or one that moves an
// inquiry into it, where it prints none), the part's coverage, or a part split out of the question. The
// fate or coverage keeps its value; with why it states why for its reason, and with none it is recorded
// again with nothing changed. A part split out is a new part, whichever.
func (r *runner) answerByItsAct(seatID, gapID, why string) bool {
	kind, ref := r.subjectOfGap(gapID)
	if kind == "question" {
		if ref == "" {
			return r.splitAnswering(seatID, "whether the trend holds where "+gapID+" doubts it", gapID)
		}
		parts, ok := r.questionParts()
		if !ok {
			return false
		}
		for _, p := range parts {
			if p.ID == ref {
				_, ok := r.do("question cover", seatID).set("--id", ref).set("--as", cmp.Or(p.Coverage, "covered")).
					set("--reason", cmp.Or(why, p.Reason, "fuzz: what the report says of the part")).set("--answers", gapID).admit()
				return ok
			}
		}
		r.noteActErr("gap " + gapID + " is about question part " + ref + ", which the record does not hold")
		return false
	}
	b, ok := r.board()
	if !ok {
		return false
	}
	status := ""
	var act *record.Inquiry
	for _, q := range record.InquiriesOf(b.Events, b.At) {
		if kind == "inquiry" && q.ID == ref || kind == "section" && reportheading.InquirySectionOf(q.Status) == sectionNamed(ref) {
			act, status = q, q.Status
			break
		}
	}
	if act == nil && kind == "section" {
		// A SECTION THAT PRINTS NO INQUIRY CHANGES ONLY BY A FATE THAT PUTS ONE THERE.
		for _, q := range record.InquiriesOf(b.Events, b.At) {
			act = q
		}
		for _, st := range settlingFates {
			if reportheading.InquirySectionOf(st) == sectionNamed(ref) {
				status = st
				break
			}
		}
	}
	if act == nil {
		r.noteActErr("gap " + gapID + " is about the " + kind + " " + ref + ", and the record holds no inquiry whose fate changes it")
		return false
	}
	if status == "proposed" {
		status = "underway" // a proposal has no fate to record again
	}
	a := r.do("inquiry record", seatID).set("--id", act.ID).set("--as", status).
		set("--reason", cmp.Or(why, act.Reason, "fuzz: what the approach found")).set("--answers", gapID)
	if act.Method != "" {
		a = a.set("--method", act.Method)
	}
	_, ok = a.admit()
	return ok
}

// sectionNamed is the composed section's own heading ref names, "" for none.
func sectionNamed(ref string) string {
	for _, s := range reportheading.InquirySections {
		if reportheading.HeadingKey(s.Heading) == reportheading.HeadingKey(ref) {
			return s.Heading
		}
	}
	return ""
}
