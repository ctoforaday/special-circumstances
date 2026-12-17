package record

import (
	"fmt"
	"slices"
	"strings"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchortext"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/bluedoc"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/claimcount"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportproj"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportheading"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// THE AUTHOR'S ANSWER NAMES A GAP WHOSE SUBJECT THE ACT CHANGES, AND ONLY THE AUTHOR GIVES IT
// (plans/findings-fold.md §III.B1, "The author's answer"). An inquiry fate and a question part carry
// `answers` the way an edit does, and the turn fold reads an unnamed one as the raiser's turn
// (lensTurnActsOf): a name the act's subject does not hold would answer a gap the act never touched,
// and an answer by a seat that is not the gap's author would spend the author's exchange for it.
//
// What each act changes is what fateActsOf reads: a fate changes its inquiry and the inquiry sections
// that print it — the one its previous record put it under and the one this record puts it under; a
// coverage changes its part; a split changes the question for a gap that names no part.

// requireInquiryAnswers is an inquiry record's `answers` (validate): a gap on the record, about the
// inquiry or a section that prints it before or after this record, whose author is seatID. A
// proposal changes nothing a gap is about, and answers none.
func requireInquiryAnswers(q recordsql.Querier, seatID string, b *recordpb.Inquiry) error {
	g := b.GetAnswers()
	if g == "" {
		return nil
	}
	if b.GetSupersedesStatus() == "" {
		return feov.Errorf(feov.Validation, "--answers names the gap a recorded fate answers — a proposal changes nothing a gap is about, so it answers none")
	}
	kind, ref, err := answeredSubject(q, seatID, g)
	if err != nil {
		return err
	}
	if kind == recordpb.AboutKind_ABOUT_KIND_INQUIRY && ref == b.GetInquiryId() {
		return nil
	}
	if kind == recordpb.AboutKind_ABOUT_KIND_SECTION {
		var prior string
		if _, err := queryRowAt(q, []any{&prior},
			`SELECT "status" FROM "inquiry" WHERE "inquiry_id" = ? ORDER BY "event_id" DESC LIMIT 1`, b.GetInquiryId()); err != nil {
			return err
		}
		key := reportheading.HeadingKey(ref)
		for _, st := range []string{prior, recordpb.Word(b.GetStatus())} {
			if st != "" && reportheading.HeadingKey(reportheading.InquirySectionOf(st)) == key {
				return nil
			}
		}
	}
	return feov.Errorf(feov.Validation, "--answers names %s, which is about %s — a fate of %s answers a gap about that inquiry, or about the inquiry section that prints it before or after this record; it changes nothing %s is about", g, subjectWords(kind, ref), b.GetInquiryId(), g)
}

// requireQuestionPartAnswers is a question part's `answers` (validate): a gap on the record whose
// author is seatID, about the part a coverage is recorded on, or about the question with no part for a
// part split out.
func requireQuestionPartAnswers(q recordsql.Querier, seatID string, b *recordpb.QuestionPart) error {
	g := b.GetAnswers()
	if g == "" {
		return nil
	}
	kind, ref, err := answeredSubject(q, seatID, g)
	if err != nil {
		return err
	}
	want, what := "", "a part split out answers a gap about the question that names no part"
	if b.GetSupersedesCoverage() != "" {
		want, what = b.GetPartId(), "a coverage of "+b.GetPartId()+" answers a gap about that part"
	}
	if kind == recordpb.AboutKind_ABOUT_KIND_QUESTION && ref == want {
		return nil
	}
	return feov.Errorf(feov.Validation, "--answers names %s, which is about %s — %s; it changes nothing %s is about", g, subjectWords(kind, ref), what, g)
}

// requireGapAnswers is an amend's or a regrade's `answers` (validate): an open gap on the record whose
// author is seatID, about gap — the gap the act changes (§III.B0's last row). G's minter answers a gap
// on its gap by changing G's wording or grades and naming it; a name about anything else answers a gap
// the act never touched.
func requireGapAnswers(q recordsql.Querier, seatID, gap, g string) error {
	if g == "" {
		return nil
	}
	kind, ref, err := answeredSubject(q, seatID, g)
	if err != nil {
		return err
	}
	if kind != recordpb.AboutKind_ABOUT_KIND_GAP || ref != gap {
		return feov.Errorf(feov.Validation, "--answers names %s, which is about %s — a change to gap %s's wording or grades answers a gap about %s; it changes nothing %s is about", g, subjectWords(kind, ref), gap, gap, g)
	}
	return requireOpenGap(q, g, "--answers", "an answer is owed only to an open gap")
}

// requireAboutGap is a mint's subject where it is a gap (validate): ref is an open gap on the record,
// not itself about a gap, and not the minting seat's own. A gap on a gap is a defect in that gap's
// printed wording or its grades, which its minter answers; the minter changes its own gap by amending or
// regrading it.
func requireAboutGap(q recordsql.Querier, seatID string, m *recordpb.Mint) error {
	if m.GetAboutKind() != recordpb.AboutKind_ABOUT_KIND_GAP {
		return nil
	}
	ref := m.GetAboutRef()
	if err := requireGap(q, ref, "--about"); err != nil {
		return err
	}
	if err := requireOpenGap(q, ref, "--about",
		"a closed gap's wording answers nothing more, and a defect that stands in the report after its close is a new gap of yours about the report"); err != nil {
		return err
	}
	var kind, under, minter string
	if _, err := queryRowAt(q, []any{&kind, &under, &minter},
		`SELECT COALESCE(m."about_kind", ''), COALESCE(m."about_ref", ''), e."seat_id" FROM "mint" m JOIN "events" e ON e."id" = m."event_id" WHERE m."gap_id" = ?`, ref); err != nil {
		return err
	}
	if kind == recordpb.Word(recordpb.AboutKind_ABOUT_KIND_GAP) {
		return feov.Errorf(feov.Validation,
			"--about names %s, which is itself a gap about gap %s: a gap on a gap on a gap is refused. What you see wrong in %s's wording or grades is argued in the dispute over %s, and a defect in %s's is a gap about %s. Nothing was recorded", ref, under, ref, under, under, under)
	}
	if minter == seatID {
		return feov.Errorf(feov.Validation,
			"--about names %s, which is your own gap: a gap's minter changes its wording with `amend --id %s` and its grades with `regrade --id %s`, and raises no gap on it. Nothing was recorded", ref, ref, ref)
	}
	return nil
}

// A MINT'S CHECK KIND IS ONE ITS SUBJECT'S ANSWER CAN MEET (lead call 2026-11-28, §III.B0). A source or
// computation check demands a citation or computation placed as the gap's answer, and the close asks the
// demand under every disposition. Where no citation or computation answers a gap on the subject, such a
// check could never be met and the gap never closed by its raiser. takesEvidence is the one predicate:
// the mint's check (UnanswerableCheck) and the answer's (changesSubject) both read it.

// takesEvidence reports whether a citation or a computation can answer a gap about (kind, ref): one
// about a sentence, an anchor, or a section of blue's text. A composed section, an inquiry, the question
// and its parts, and a gap are answered by their own acts, which place no evidence.
func takesEvidence(kind recordpb.AboutKind, ref string) bool {
	switch kind {
	case recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED, recordpb.AboutKind_ABOUT_KIND_ANCHOR:
		return true
	case recordpb.AboutKind_ABOUT_KIND_SECTION:
		return !composedSection(ref)
	}
	return false
}

// UnanswerableCheck is the refusal of a mint whose check kind demands evidence no citation or
// computation can place as the answer to a gap on its subject, else nil. Migrate's replay asks this one
// function and writes the mint with check kind document where it refuses, so a check kind migrate moves
// is exactly one the live mint refuses.
func UnanswerableCheck(m *recordpb.Mint) error {
	kind, ref := m.GetAboutKind(), m.GetAboutRef()
	ck := recordpb.Word(m.GetCheckKind())
	if AnswerKindOf(ck) == "" || takesEvidence(kind, ref) {
		return nil
	}
	answer, quote := "", "quote the report sentence that states the claim, with --quote and this check kind, or "
	switch kind {
	case recordpb.AboutKind_ABOUT_KIND_INQUIRY:
		answer = "a fate of the inquiry"
	case recordpb.AboutKind_ABOUT_KIND_QUESTION:
		answer = "a part split out of the question"
		if ref != "" {
			answer = "a coverage of the part"
		}
	case recordpb.AboutKind_ABOUT_KIND_SECTION:
		answer = "a fate of an inquiry the section prints"
	default:
		answer, quote = "an amend or regrade of "+ref+" by its minter", ""
	}
	return feov.Errorf(feov.Validation,
		"--check-kind %s on a gap about %s: a gap on that subject takes check kind document only. Its answer is %s, which places no citation or computation, so a %s check could never be met. Your roads: %smint it with --check-kind document. Nothing was recorded", ck, subjectWords(kind, ref), answer, ck, quote)
}

// requireAnswersChange is an edit's, an evidence-anchor retire's, a citation's or a computation's
// `answers` (validate): a gap on the record whose author is seatID — the bench's application in its
// ruling's transaction aside — and whose subject the act changes (AnswersSubjectRefusal).
func requireAnswersChange(q recordsql.Querier, seatID string, body proto.Message) error {
	g := answersOf(body)
	if g == "" {
		return nil
	}
	kind, ref, err := answeredSubject(q, seatID, g)
	if err != nil {
		return err
	}
	return subjectUnchanged(q, kind, ref, g, body)
}

// answersOf is the gap an edit, a retire, a citation or a computation names as its answer.
func answersOf(body proto.Message) string {
	switch b := body.(type) {
	case *recordpb.BlueEdit:
		return b.GetAnswers()
	case *recordpb.Retire:
		return b.GetAnswers()
	case *recordpb.Cite:
		return b.GetAnswers()
	case *recordpb.Computation:
		return b.GetAnswers()
	}
	return ""
}

// AN ACT ANSWERS ONLY A GAP WHOSE SUBJECT IT CHANGES (§III.B0's "Acts that change S" column; lead
// rulings 2026-11-28). A sweep that repairs a sibling of G's defect elsewhere changes nothing G is
// about, so it answers no gap: G's raiser re-audits G's own subject. Each row below is one way an act
// changes a subject, so a test can remove each in turn (TestEverySubjectChangeRowIsNeeded):
//
//   - an edit whose `reopened` lists G's token (its sentence reworded, its section met), or the anchor
//     an anchor gap is about;
//   - an edit whose `removed_anchors` lists G's token or that anchor: a pure cut took the subject;
//   - an edit whose span meets the sentence G's token (or the anchor's) stands in and changes at least
//     one word: an addition at the sentence repairs it while the sentence's own words stay, and a move
//     of an anchor alone changes no word;
//   - a retire taking the anchor an anchor gap is about, or an anchor standing in a sentence gap's
//     sentence;
//   - a citation or a computation on a sentence or an anchor gap, and one placed inside the section a
//     section gap's token heads.
//
// An inquiry-kind gap and a gap on a gap are answered by their own acts (requireInquiryAnswers,
// requireQuestionPartAnswers, requireGapAnswers), never by one of these four.

// AnswersSubjectRefusal is the subject check asked of one act, as validate asks it once the author
// check passes: the refusal of body's `answers` where the act changes nothing its gap is about, else
// nil. Migrate's replay asks this one function and drops the link where it refuses, so an archived
// answer migrate drops is exactly one the live write refuses.
func AnswersSubjectRefusal(q recordsql.Querier, seatID string, body proto.Message) error {
	g := answersOf(body)
	if g == "" {
		return nil
	}
	kind, ref, err := answeredSubject(q, seatID, g)
	if err != nil {
		return nil // the author check's refusal, which the write returns
	}
	return subjectUnchanged(q, kind, ref, g, body)
}

// UnchangedSubjectError is the subject check's refusal: the act names a gap whose subject it does not
// change. It reaches the seat coded validation; migrate's replay finds it by type.
type UnchangedSubjectError struct{ msg string }

func (e *UnchangedSubjectError) Error() string { return e.msg }

// subjectUnchanged is the refusal of body naming g, about (kind, ref), where no row changes it.
func subjectUnchanged(q recordsql.Querier, kind recordpb.AboutKind, ref, g string, body proto.Message) error {
	ok, err := changesSubject(q, kind, ref, g, body)
	if err != nil || ok {
		return err
	}
	msg := fmt.Sprintf("--answers names %s, which is about %s, and this %s changes nothing %s is about — an act answers only the gap whose subject it changes. A repair of the same defect elsewhere answers no gap: name none, and %s's raiser re-audits its own subject", g, subjectWords(kind, ref), actWord(body), g, g)
	return feov.Wrap(feov.Validation, &UnchangedSubjectError{msg}, "%s", msg)
}

// actWord is the act a subject refusal names.
func actWord(body proto.Message) string {
	switch body.(type) {
	case *recordpb.Retire:
		return "retire"
	case *recordpb.Cite:
		return "citation"
	case *recordpb.Computation:
		return "computation"
	}
	return "edit"
}

// changesSubject reports whether body changes gap g's subject (kind, ref), by the rows above. It reads
// the report as q holds it before the act, so it is asked before the act is written; an edit's
// `reopened` and `removed_anchors` are the tool's stamps.
func changesSubject(q recordsql.Querier, kind recordpb.AboutKind, ref, g string, body proto.Message) (bool, error) {
	quote := kind == recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED
	onAnchor := kind == recordpb.AboutKind_ABOUT_KIND_ANCHOR
	section := kind == recordpb.AboutKind_ABOUT_KIND_SECTION
	ids := []string{g}
	if onAnchor && ref != "" {
		ids = append(ids, ref)
	}
	switch b := body.(type) {
	case *recordpb.BlueEdit:
		for _, id := range ids {
			if slices.Contains(b.GetReopened(), id) || slices.Contains(b.GetRemovedAnchors(), id) {
				return true, nil
			}
		}
		if section {
			return false, nil
		}
		before, ok, err := reportBefore(q)
		if err != nil || !ok {
			return false, err
		}
		return editMeetsSentence(before, ids, b), nil
	case *recordpb.Retire:
		if onAnchor {
			return slices.Contains(b.GetAnchors(), ref), nil
		}
		if !quote {
			return false, nil
		}
		before, ok, err := reportBefore(q)
		if err != nil || !ok {
			return false, err
		}
		gs, found := bluedoc.SentenceAround(before, anchor.Token(g))
		if !found {
			return false, nil
		}
		for _, a := range b.GetAnchors() {
			if s, found := bluedoc.SentenceAround(before, anchor.Token(a)); found && s == gs {
				return true, nil
			}
		}
		return false, nil
	case *recordpb.Cite:
		return placedOn(q, kind, ref, g, b.GetLocation())
	case *recordpb.Computation:
		return placedOn(q, kind, ref, g, b.GetLocation())
	}
	return false, nil
}

// ReasonNamedAnswer is the first gap an edit's reason names whose subject the edit changes, or "":
// the gap the reason rule (#267) asks the edit to name with --answers. --reason lands in
// BlueEdit.text: the flag a seat types and the field the schema carries are two vocabularies, and
// this is the one place the edit's argument lives. Migrate's replay asks this one function and
// links an archived edit to the gap it returns, so the link migrate writes is exactly the one the
// live write asks for.
func ReasonNamedAnswer(q recordsql.Querier, b *recordpb.BlueEdit) (string, error) {
	named, err := gapsNamedIn(q, b.GetText())
	if err != nil {
		return "", err
	}
	for _, g := range named {
		k, ref, err := subjectOf(q, g)
		if err != nil {
			return "", err
		}
		changes, err := changesSubject(q, k, ref, g, b)
		if err != nil {
			return "", err
		}
		if changes {
			return g, nil
		}
	}
	return "", nil
}

// ClosingPairRefusal is the subject check asked of ed, the edit the raiser's closing's pair on ed's gap is
// when applied, on the record the closing lands on (§III.B2, each statement is checked when stated as
// its application would be). Where the question before the bench takes no text it is nil: the write
// refuses the pair in its own words (requireClosingStatement).
func (l *Landing) ClosingPairRefusal(ed *recordpb.BlueEdit) error {
	takes, _, err := closingTakesText(l.w.q, ed.GetAnswers())
	if err != nil || !takes {
		return err
	}
	return AnswersSubjectRefusal(l.w.q, benchSeat, ed)
}

// reportBefore is the report as q holds it, and false where no part of it is recorded yet: an act
// before any part changes no sentence or section a gap is about.
func reportBefore(q recordsql.Querier) (string, bool, error) {
	doc, err := RenderAt(q)
	if err != nil {
		if err.Error() == reportproj.NoPart {
			return "", false, nil
		}
		return "", false, err
	}
	return doc, true, nil
}

// editMeetsSentence reports whether the edit's located span meets the sentence the first of ids'
// tokens standing in before stands in — abutting counts — and changes at least one word of it: its
// old and new differ once anchors are stripped and whitespace runs read as one (bluedoc.SameSentence).
func editMeetsSentence(before string, ids []string, b *recordpb.BlueEdit) bool {
	if bluedoc.SameSentence(b.GetOld(), b.GetNew()) {
		return false
	}
	pos := -1
	for _, id := range ids {
		if pos = strings.Index(before, anchor.Token(id)); pos >= 0 {
			break
		}
	}
	if pos < 0 {
		return false
	}
	start, end, ok := bluedoc.SpliceSpan(before, b.GetOld(), b.GetExactSpan())
	if !ok {
		return false
	}
	sent, found := [2]int{}, false
	for _, sp := range anchor.Sentences(before) {
		if sp[0] <= pos {
			sent, found = sp, true
		}
	}
	return found && start <= sent[1] && end >= sent[0]
}

// placedOn reports whether a citation or a computation placed at location changes gap g's subject, where
// one can (takesEvidence): any placement for a sentence or an anchor gap, and one inside the section
// g's token heads for a section gap — from that heading to the next at its level or above.
func placedOn(q recordsql.Querier, kind recordpb.AboutKind, ref, g, location string) (bool, error) {
	if !takesEvidence(kind, ref) {
		return false, nil
	}
	if kind != recordpb.AboutKind_ABOUT_KIND_SECTION {
		return true, nil
	}
	loc := flatWords(location)
	if loc == "" {
		return false, nil
	}
	before, ok, err := reportBefore(q)
	if err != nil || !ok {
		return false, err
	}
	h, found := anchortext.HeadingHolding(before, g)
	if !found {
		return false, nil
	}
	return strings.Contains(flatWords(before[h.Start:h.End(before)]), loc), nil
}

// flatWords is s with its anchors stripped and its whitespace runs read as one space.
func flatWords(s string) string {
	return strings.Join(strings.Fields(claimcount.StripAnchors(s)), " ")
}

// answeredSubject is gap g's subject, read off its mint, once g is on the record and seatID is its
// author (authorOf) — the bench's application in its ruling's transaction aside.
func answeredSubject(q recordsql.Querier, seatID, g string) (recordpb.AboutKind, string, error) {
	if err := requireGap(q, g, "--answers"); err != nil {
		return 0, "", err
	}
	author, _, err := authorOfGap(q, g)
	if err != nil {
		return 0, "", err
	}
	if seatID != author && seatclass.RoleOfSeat(seatID) != "bench" {
		return 0, "", feov.Errorf(feov.RoleViolation, "--answers names %s, whose subject's author is %s — only a gap's author answers it, and this seat is %s", g, author, seatID)
	}
	return subjectOf(q, g)
}

// subjectOf is gap g's subject, read off its mint: the sentence kind for an unknown gap.
func subjectOf(q recordsql.Querier, g string) (recordpb.AboutKind, string, error) {
	var kind, ref string
	if _, err := queryRowAt(q, []any{&kind, &ref},
		`SELECT COALESCE("about_kind", ''), COALESCE("about_ref", '') FROM "mint" WHERE "gap_id" = ?`, g); err != nil {
		return 0, "", err
	}
	k, _ := AboutKindOf(kind)
	return k, ref, nil
}

// subjectWords is a gap's subject as a refusal names it.
func subjectWords(kind recordpb.AboutKind, ref string) string {
	switch {
	case kind == recordpb.AboutKind_ABOUT_KIND_UNSPECIFIED:
		return "a sentence of the report"
	case ref == "":
		return "the " + recordpb.Word(kind)
	}
	return fmt.Sprintf("the %s %q", recordpb.Word(kind), ref)
}
