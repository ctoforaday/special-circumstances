package record

import (
	"database/sql"
	"fmt"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// THE BENCH ANSWERS A DOCKETING BY NAMING A SIDE, AND THE TOOL APPLIES THAT SIDE'S STATEMENT (#1695,
// §III.B14). Each docketing puts two positions before the bench, and each side states its own in the
// closing it owes there: the raiser's its replacement text (on a gap about a gap, that gap's wording and grades), the author's its
// word. A held proposal is its filer's statement; G's grades are the statement against a regrade proposal.
// The bench writes no word, grade
// or text of its own: its answer names a side — `--for-raiser | --for-author` — or `--keep | --restore` at grade movement, or remands; the tool
// writes the side's statement in the ruling's transaction, before the ruling, and validate holds the
// transaction to exactly those bytes (requireBenchAnswerApplied). A side wins only by what it stated:
// siding with the side whose statement is text, where its closing states none, is refused.

// Positions is what a docketing puts before the bench, as the record holds it at the ruling.
type Positions struct {
	ID, GapID, MotionID string
	Cause               recordpb.DocketingCause
	// Pair is the two sides a ruling may side with; zero at grade movement, whose answer is a grade
	// answer.
	Pair [2]recordpb.SidedWith
	// Act is the held proposal's stored act (Regrade or Close); nil with none.
	Act proto.Message
	// GapOpen is whether G is open; AboutKind what it is about ("" for a sentence).
	GapOpen   bool
	AboutKind string
	// AboutRef is what G is about as its mint names it: the anchor, on a gap about a citation or a
	// computation, whose retire the road's retire is; the heading, on a gap about a section; the gap, on a
	// gap about a gap.
	AboutRef string
	// TextSide is the side whose statement is text — the raiser's at impasse and against a close
	// proposal on open G — zero where neither side's is.
	TextSide recordpb.SidedWith
	// Road is the closing of G's minter filed for this docketing, nil where it filed none: its text,
	// or its no_text.
	Road *recordpb.Closing
	// AuthorWord is the word blue's closing states at an impasse docketing, nil where it states none.
	AuthorWord *recordpb.Disposition
	// Restoring is the regrade `--restore` writes at grade movement: each axis the window moved set back
	// to the grade it measured from; nil where no axis moved net.
	Restoring *recordpb.Regrade
	// Ruled is whether the bench has ruled the docketing.
	Ruled bool

	at int64 // the docketing's row
	// roadAt is the row of Road's closing, 0 with none: a statement filed in a proposal's window stands
	// from there, before the docketing's row.
	roadAt int64
	// bench is the bench's acts on G written since the docketing's row: the statement a ruling applies,
	// written in its transaction before it.
	bench []benchAct
}

// HeldSide is the side a held proposal is: its author's, the one party that files on a gap; zero
// where the docketing holds none.
func (p Positions) HeldSide() recordpb.SidedWith {
	if p.Act == nil {
		return 0
	}
	return recordpb.SidedWith_SIDED_WITH_AUTHOR
}

// benchAct is one act of the bench's on a docketed gap since its docketing.
type benchAct struct {
	at   int64
	body proto.Message
}

// Stated reports whether side stated a position the tool can apply: every side but the text side
// states one by the record itself; the text side states one by a road in its closing — the pair, or the
// anchor's retire — on a gap about a sentence, a citation, a computation or a section of blue's text.
func (p Positions) Stated(side recordpb.SidedWith) bool {
	if side != p.TextSide || side == 0 {
		return true
	}
	return p.missingText() == ""
}

// missingText is why the text side states no text, "" where it does.
func (p Positions) missingText() string {
	switch p.AboutKind {
	case recordpb.Word(recordpb.AboutKind_ABOUT_KIND_INQUIRY):
		return fmt.Sprintf("gap %s is about an inquiry, on which its raiser states no text", p.GapID)
	case recordpb.Word(recordpb.AboutKind_ABOUT_KIND_QUESTION):
		return fmt.Sprintf("gap %s is about the question, on which its raiser states no text", p.GapID)
	case recordpb.Word(recordpb.AboutKind_ABOUT_KIND_SECTION):
		if composedSection(p.AboutRef) {
			return fmt.Sprintf("gap %s is about the section %q, which assembly composes, on which its raiser states no text", p.GapID, p.AboutRef)
		}
	case recordpb.Word(recordpb.AboutKind_ABOUT_KIND_GAP):
		switch {
		case p.Road == nil:
			return fmt.Sprintf("gap %s's raiser filed no closing on docketing %s, so it states no wording or grades for gap %s", p.GapID, p.ID, p.AboutRef)
		case p.Road.GetNoText():
			return fmt.Sprintf("gap %s's raiser's closing on docketing %s states nothing (--no-text)", p.GapID, p.ID)
		case !closingWording(p.Road) && !closingGrades(p.Road):
			return fmt.Sprintf("gap %s's raiser's closing on docketing %s states no wording or grades for gap %s", p.GapID, p.ID, p.AboutRef)
		}
		return ""
	}
	switch {
	case p.Road == nil:
		return fmt.Sprintf("gap %s's raiser filed no closing on docketing %s, so it states no text", p.GapID, p.ID)
	case p.Road.GetNoText():
		return fmt.Sprintf("gap %s's raiser's closing on docketing %s states no text (--no-text)", p.GapID, p.ID)
	case p.Road.Location == nil && !p.Road.GetRetire():
		return fmt.Sprintf("gap %s's raiser's closing on docketing %s carries no road", p.GapID, p.ID)
	}
	return ""
}

// article is "an" before a word opening with a vowel, else "a".
func article(w string) string {
	if w != "" && (w[0] == 'a' || w[0] == 'e' || w[0] == 'i' || w[0] == 'o' || w[0] == 'u') {
		return "an"
	}
	return "a"
}

// PairWords is the docketing's answers in the flags' words: `--for-raiser | --for-author`, or
// `--keep | --restore` at grade movement.
func (p Positions) PairWords() string {
	if p.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
		return "--keep | --restore"
	}
	return "--for-" + recordpb.Word(p.Pair[0]) + " | --for-" + recordpb.Word(p.Pair[1])
}

// PositionsOf is positionsAt asked of run's record.
func PositionsOf(run Run, docketingID string) (p Positions, found bool, err error) {
	err = readSnapshot(run, func(q recordsql.Querier) error {
		if noRecord(q) {
			return nil
		}
		p, found, err = positionsAt(q, docketingID)
		return err
	})
	return p, found, err
}

// Positions is positionsAt asked of the record the write lands on.
func (l *Landing) Positions(docketingID string) (Positions, bool, error) {
	return positionsAt(l.w.q, docketingID)
}

// positionsAt is docketing id's positions on q's record.
func positionsAt(q recordsql.Querier, id string) (Positions, bool, error) {
	evs, win, err := eventsAt(q)
	if err != nil {
		return Positions{}, false, err
	}
	ids := win.IDs(evs)
	for _, k := range docketingsAt(evs, ids) {
		if k.ID == id {
			p, err := positionsOf(q, evs, ids, win, k, closingHoldsOf(closingSpansOf(evs, ids, win)).ofSpan(k.ID, ""))
			return p, err == nil, err
		}
	}
	return Positions{}, false, nil
}

// positionsOf is docketing d's positions on q's record, read off evs — q's events — its places ids and
// win, with holds whether d's span holds a closing filed at a place (closingHolds): a reader asking
// for several docketings' replays the record once (standingRoadsAt).
func positionsOf(q recordsql.Querier, evs []*Event, ids []int64, win WindowIndex, d *Docketing, holds func(at int64) bool) (Positions, error) {
	p := Positions{ID: d.ID, GapID: d.GapID, MotionID: d.MotionID, Cause: d.Cause, Ruled: d.Ruled(), at: d.at}
	var about sql.NullString
	if _, err := queryRowAt(q, []any{&p.GapOpen, &about}, `SELECT "open", "about_kind" FROM "gap" WHERE "gap_id" = ?`, d.GapID); err != nil {
		return p, err
	}
	p.AboutKind = about.String
	var ref sql.NullString
	if _, err := queryRowAt(q, []any{&ref}, `SELECT "about_ref" FROM "mint" WHERE "gap_id" = ?`, d.GapID); err != nil {
		return p, err
	}
	p.AboutRef = ref.String
	if d.MotionID != "" {
		dp, found, err := docketProposalAt(q, d.MotionID)
		if err != nil {
			return p, err
		}
		if found {
			p.Act = StoredAct(dp.Motion)
		}
	}
	switch {
	case d.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT:
	default:
		p.Pair = [2]recordpb.SidedWith{recordpb.SidedWith_SIDED_WITH_RAISER, recordpb.SidedWith_SIDED_WITH_AUTHOR}
	}
	// THE TEXT SIDE: the raiser's at impasse and against a close proposal on open G. Against a regrade its statement is G's grades; on a closed G, G's closure.
	if p.GapOpen && p.Pair[0] != 0 {
		textual := d.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE
		switch p.Act.(type) {
		case *recordpb.Close:
			textual = true
		}
		if textual {
			p.TextSide = recordpb.SidedWith_SIDED_WITH_RAISER
		}
	}
	// EACH PARTY'S STATEMENT IS ITS CLOSING FOR THIS DOCKETING, the one its span holds (closingHolds):
	// filed after its span opened — its row, or the held proposal's filing (L30) — and before its span
	// ends: its ruling, or the act that ended it unruled (an amend of its gap among them), after which
	// nothing is its statement. The bench's acts are read from its row to that end.
	minter, author := mintersOf(evs)[d.GapID], authorsOn(evs)(d.GapID)
	restoreTo := len(evs)
	end := d.spanEnd()
	for i, e := range evs {
		switch b := mustBody(e).(type) {
		case *recordpb.Closing:
			if b.GetGapId() != d.GapID || !holds(ids[i]) {
				continue
			}
			switch e.GetSeatId() {
			case minter:
				if p.Road == nil && seatclass.RoleOfSeat(minter) == "lens" {
					p.Road, p.roadAt = b, ids[i]
				}
			case author:
				if b.ClosureClass != nil && p.AuthorWord == nil && d.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE {
					p.AuthorWord = b.ClosureClass
				}
			}
		case *recordpb.BlueEdit, *recordpb.Retire, *recordpb.Regrade, *recordpb.Amend:
			if ids[i] <= d.at || (end != 0 && ids[i] >= end) || seatclass.RoleOfSeat(e.GetSeatId()) != "bench" || benchActGap(b) != d.GapID {
				continue
			}
			p.bench = append(p.bench, benchAct{at: ids[i], body: b})
			if rg, ok := b.(*recordpb.Regrade); ok && rg.GetAnswers() == "" && restoreTo == len(evs) {
				restoreTo = i
			}
		}
	}
	// THE RESTORE IS READ FROM THE WINDOW AS IT STOOD BEFORE THE BENCH'S OWN REGRADE: that regrade ends
	// the window on the axes it names (L41′), so a window read after it holds nothing to restore.
	if d.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT {
		gm := gradeMovementOf(evs[:restoreTo], ids[:restoreTo], win, map[string]bool{d.GapID: true})
		p.Restoring = gm.restoring(d.GapID, "")
	}
	return p, nil
}

// benchActGap is the docketed gap a bench edit, retire, regrade or amend applies a statement on: the gap
// an edit or a retire answers; the gap a regrade grades, or, where it names one, the gap about it whose
// ruling applies it (a for-raiser ruling on a gap about a gap writes the bench's amend and regrade of
// the gap it is about, answering the docketed one).
func benchActGap(b proto.Message) string {
	switch b := b.(type) {
	case *recordpb.BlueEdit:
		return b.GetAnswers()
	case *recordpb.Retire:
		return b.GetAnswers()
	case *recordpb.Regrade:
		if a := b.GetAnswers(); a != "" {
			return a
		}
		return b.GetGapId()
	case *recordpb.Amend:
		return b.GetAnswers()
	}
	return ""
}

// AnswerWord is the closing word a ruling for side writes, nil where it writes none: `repaired` for the
// text side, whose text the tool applies; the author's closing's word at impasse, or `not_a_defect` where it
// states none — its text stands; the stored word of a held close for the filer's side. A side whose
// statement is a regrade, or G's grades or closure writes none.
func (p Positions) AnswerWord(side recordpb.SidedWith) *recordpb.Disposition {
	switch {
	case side == 0:
		return nil
	case side == p.TextSide:
		return recordpb.Disposition_DISPOSITION_REPAIRED.Enum()
	case side == recordpb.SidedWith_SIDED_WITH_AUTHOR && p.Cause == recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE:
		if p.AuthorWord != nil {
			return p.AuthorWord.Enum()
		}
		return recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum()
	case side == p.HeldSide():
		if c, ok := p.Act.(*recordpb.Close); ok {
			return c.GetClosureClass().Enum()
		}
	}
	return nil
}

// requireBenchAnswerApplied is validate's check of a bench ruling's bytes against its docketing's
// positions (§III.B14): a side that stated nothing is refused, naming the missing statement; the
// closing word is the one the side's statement gives (AnswerWord); and the bench's acts on G since the
// docketing's row are exactly the statement the answer applies — the edit or retire of the raiser's road for
// the text side, re-planned on the report before it; the stored regrade for the filer's side of a
// regrade proposal; the restoring regrade on --restore; none for every other answer. So a bench
// regrade, edit or retire written on G with no ruling applying it is refused at the ruling.
func requireBenchAnswerApplied(q recordsql.Querier, r *recordpb.MotionRule) error {
	d := r.GetDocket()
	p, found, err := positionsAt(q, d.GetDocketingId())
	if err != nil || !found {
		return err
	}
	side := d.GetSidedWith()
	if side != 0 && !p.Stated(side) {
		return feov.Errorf(feov.Validation,
			"the bench sides with a party by what it stated, and %s: --for-%s is refused. Answer for the other side, or remand. Nothing was recorded",
			p.missingText(), recordpb.Word(side))
	}
	remand := d.GetDisposition() == recordpb.Disposition_DISPOSITION_REMANDED
	if !remand {
		if want := p.AnswerWord(side); (want == nil) != (d.Disposition == nil) || (want != nil && *want != d.GetDisposition()) {
			return feov.Errorf(feov.Validation, "%s. Nothing was recorded", p.wordRefusal(side, want, d.Disposition))
		}
	}
	var wantRegrade *recordpb.Regrade
	wantText := false
	switch {
	case remand, d.GetMovedGrades() == recordpb.MovedGrades_MOVED_GRADES_KEPT:
	case d.GetMovedGrades() == recordpb.MovedGrades_MOVED_GRADES_RESTORED:
		wantRegrade = p.Restoring
	case side == p.TextSide:
		wantText = true
	case side == p.HeldSide():
		if rg, ok := p.Act.(*recordpb.Regrade); ok {
			wantRegrade = rg
		}
	}
	// ON A GAP ABOUT A GAP the bench's regrade of the gap it is about is the raiser's statement applied,
	// as its amend is, never a grade of the docketed gap's own; its regrade of the docketed gap itself —
	// the restoring regrade at grade movement — is a grade like any gap's.
	onGap := p.AboutKind == recordpb.Word(recordpb.AboutKind_ABOUT_KIND_GAP)
	var regrades, texts []benchAct
	for _, a := range p.bench {
		if rg, ok := a.body.(*recordpb.Regrade); ok && (!onGap || rg.GetGapId() == p.GapID) {
			regrades = append(regrades, a)
		} else {
			texts = append(texts, a)
		}
	}
	// WHO SITS AFTER: a raiser's statement applied in this transaction, and a remand, each need the
	// sitting its reason names (lensSitsAfter, partiesSitAfter).
	if err := requireSitsAfter(q, p, d, len(texts) > 0); err != nil {
		return err
	}
	switch {
	case wantRegrade == nil && len(regrades) > 0:
		return feov.Errorf(feov.Validation, "the bench writes no grade of its own: a bench regrade of %s at event %d stands since docketing %s, and this answer applies none. Nothing was recorded", p.GapID, regrades[0].at, p.ID)
	case wantRegrade != nil && (len(regrades) != 1 || !sameAxes(regrades[0].body.(*recordpb.Regrade), wantRegrade)):
		return feov.Errorf(feov.Validation, "this answer applies %s's grades as %s — exactly those axes at those grades, written as the bench's regrade before the ruling, and nothing else. Nothing was recorded", p.GapID, regradeWords(wantRegrade))
	case !wantText && len(texts) > 0:
		return feov.Errorf(feov.Validation, "the bench writes no text of its own: a bench edit or retire answering %s at event %d stands since docketing %s, and this answer applies none. Nothing was recorded", p.GapID, texts[0].at, p.ID)
	case wantText && onGap:
		return requireGapStatementApplied(q, p, texts)
	case wantText:
		return requireRoadApplied(q, p, texts)
	}
	return nil
}

// requireGapStatementApplied is the for-raiser answer's check on a gap about a gap G′ (§III.B0): the
// bench's acts are exactly the parts of the raiser's statement G′ did not already carry, written on
// G′ — an amend naming each wording field the closing states, at its bytes, where G′ did not carry
// that wording; a regrade naming each axis it states, at its grade, where G′ did not carry those
// grades — each answering the docketed gap. A part G′ carried — its author took it, or the statement
// restates what G′ holds — is applied by nothing, and a statement G′ carries whole by no act at all.
func requireGapStatementApplied(q recordsql.Querier, p Positions, texts []benchAct) error {
	r := p.Road
	var amends, regrades int
	var amendAt int64
	for _, a := range texts {
		switch b := a.body.(type) {
		case *recordpb.Amend:
			amends, amendAt = amends+1, a.at
			if b.GetGapId() != p.AboutRef || !sameStrPtr(b.Problem, r.Problem) || !sameStrPtr(b.RequiredFix, r.RequiredFix) ||
				!sameStrPtr(b.AcceptanceCheck, r.AcceptanceCheck) || b.FixNew != nil {
				return feov.Errorf(feov.Validation, "the bench's amend at event %d is not the wording %s's raiser states for gap %s: exactly the fields its closing states, at its bytes. Nothing was recorded", a.at, p.GapID, p.AboutRef)
			}
		case *recordpb.Regrade:
			regrades++
			if b.GetGapId() != p.AboutRef || !sameAxes(b, &recordpb.Regrade{Severity: r.Severity, Likelihood: r.Likelihood, Impact: r.Impact, ComplexityCost: r.ComplexityCost}) {
				return feov.Errorf(feov.Validation, "the bench's regrade at event %d is not the grades %s's raiser states for gap %s: exactly the axes its closing states, at its grades. Nothing was recorded", a.at, p.GapID, p.AboutRef)
			}
		default:
			return feov.Errorf(feov.Validation, "the raiser's statement on %s is gap %s's wording or grades, and the bench's act at event %d is neither its amend nor its regrade. Nothing was recorded", p.GapID, p.AboutRef, a.at)
		}
	}
	// WHAT G′ CARRIED BEFORE THE BENCH'S ACTS: read now, a part no bench act wrote is as it was; the
	// wording an amend wrote is read as it stood before that amend; grades a bench regrade wrote were
	// not carried, since the bench's regrade moves an axis or is refused (requireRegradeWithinBenchLock).
	wording, grades, err := gapCarriesPartsAt(q, p.AboutRef, r, amendAt)
	if err != nil {
		return err
	}
	grades = grades && regrades == 0
	wantAmend, wantRegrade := closingWording(r) && !wording, closingGrades(r) && !grades
	if amends > 1 || regrades > 1 || (amends == 1) != wantAmend || (regrades == 1) != wantRegrade {
		return feov.Errorf(feov.Validation, "--for-raiser applies %s's statement on gap %s as the bench's amend of the wording and regrade of the grades it states that %s does not already carry — here %d amend and %d regrade — and the record holds %d amend(s) and %d regrade(s). Nothing was recorded",
			p.GapID, p.AboutRef, p.AboutRef, b2i(wantAmend), b2i(wantRegrade), amends, regrades)
	}
	return nil
}

// b2i is 1 for true, 0 for false: a count of one act wanted.
func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// sameStrPtr reports whether two optional strings are both absent or both the same bytes.
func sameStrPtr(a, b *string) bool {
	return (a == nil) == (b == nil) && (a == nil || *a == *b)
}

// gapCarriesPartsAt reports which parts of closing c's statement gap g carries on q's record: the
// wording, where each wording field c states is g's — as it stood before event before, where before is
// not 0, else its current one; the grades, where each axis c states is g's current grade. A part c
// states nothing of is carried.
func gapCarriesPartsAt(q recordsql.Querier, g string, c *recordpb.Closing, before int64) (wording, grades bool, err error) {
	var problem, fix, check, sev, lik, imp, cx sql.NullString
	found, err := queryRowAt(q, []any{&problem, &fix, &check, &sev, &lik, &imp, &cx},
		`SELECT "current_problem", "current_required_fix", "current_acceptance_check",
		        "current_severity", "current_likelihood", "current_impact", "current_complexity_cost" FROM "gap" WHERE "gap_id" = ?`, g)
	if err != nil || !found {
		return false, false, err
	}
	if before != 0 {
		if _, err := queryRowAt(q, []any{&problem, &fix, &check},
			`SELECT COALESCE(a."result_problem", m."problem"), COALESCE(a."result_required_fix", m."required_fix"), COALESCE(a."result_acceptance_check", m."acceptance_check")
			   FROM "mint" m LEFT JOIN "amend" a ON a."event_id" = (SELECT max(a2."event_id") FROM "amend" a2 WHERE a2."gap_id" = m."gap_id" AND a2."event_id" < ?)
			  WHERE m."gap_id" = ?`, before, g); err != nil {
			return false, false, err
		}
	}
	wording, grades = true, true
	for _, f := range []struct {
		want *string
		have sql.NullString
	}{{c.Problem, problem}, {c.RequiredFix, fix}, {c.AcceptanceCheck, check}} {
		if f.want != nil && *f.want != f.have.String {
			wording = false
		}
	}
	for _, f := range []struct {
		want *recordpb.Grade
		have sql.NullString
	}{{c.Severity, sev}, {c.Likelihood, lik}, {c.Impact, imp}, {c.ComplexityCost, cx}} {
		if f.want != nil && recordpb.Word(*f.want) != f.have.String {
			grades = false
		}
	}
	return wording, grades, nil
}

// requireRoadApplied is the for-raiser answer's check that the bench's act is the raiser's road:
// the anchor's retire where the road is a retire, else the edit blue's `edit --accept` makes of the
// pair, its span the one record.ProposalOver plans on the report as it stood before the edit. Where
// the raiser's text already stands — the anchor retired, or the report holding the pair's replacement at the
// gap's place — the answer applies no act.
func requireRoadApplied(q recordsql.Querier, p Positions, texts []benchAct) error {
	// A RETIRE ROAD ALREADY DONE: the anchor is out of the report — retired, or cut with its sentence —
	// which matches the raiser's text, and the freeze admits it, so the answer for the raiser applies nothing more.
	if len(texts) == 0 && p.Road.GetRetire() {
		_, removed, err := anchorRemovedAt(q, p.AboutRef)
		if err != nil || removed {
			return err
		}
	}
	// A PAIR ROAD ALREADY DONE: the report holds the raiser's text at the gap's place, as an edit of blue's that
	// matched it left it, so the answer for the raiser applies nothing more.
	if len(texts) == 0 && !p.Road.GetRetire() && p.Road.GetFixNew() != "" {
		report, err := RenderAt(q)
		if err != nil {
			return err
		}
		if done, err := raiserTextAppliedAt(q, report, p.GapID, p.Road.GetLocation(), p.Road.GetFixNew()); err != nil || done {
			return err
		}
	}
	if len(texts) != 1 {
		return feov.Errorf(feov.Validation, "--for-%s applies the raiser's text on %s as one bench act before the ruling — the edit or the retire its closing states — and the record holds %d. Nothing was recorded", recordpb.Word(p.TextSide), p.GapID, len(texts))
	}
	a := texts[0]
	if p.Road.GetRetire() {
		rt, ok := a.body.(*recordpb.Retire)
		if !ok || len(rt.GetAnchors()) != 1 {
			return feov.Errorf(feov.Validation, "the raiser's closing on %s states the anchor's retire, and the bench's act at event %d is not that retire. Nothing was recorded", p.GapID, a.at)
		}
		if rt.GetAnchors()[0] != p.AboutRef {
			return feov.Errorf(feov.Validation, "the raiser's closing on %s retires %s, the anchor the gap is about; the bench's retire at event %d takes %s. Nothing was recorded", p.GapID, p.AboutRef, a.at, rt.GetAnchors()[0])
		}
		return nil
	}
	ed, ok := a.body.(*recordpb.BlueEdit)
	if !ok {
		return feov.Errorf(feov.Validation, "the raiser's closing on %s states a replacement, and the bench's act at event %d is no edit. Nothing was recorded", p.GapID, a.at)
	}
	// THE ROAD IS RE-CHECKED AGAINST THE ESTOPPELS STANDING AT THE RULING (L43), on the stream before the
	// bench's own edit, which applies the road verbatim.
	fam, err := familyAt(q)
	if err != nil {
		return err
	}
	evs, win, err := eventsAt(q)
	if err != nil {
		return err
	}
	ids := win.IDs(evs)
	n := 0
	for n < len(evs) && ids[n] < a.at {
		n++
	}
	if err := roadEstoppel(fam, evs[:n], p.GapID, p.Road.GetLocation()); err != nil {
		return err
	}
	// THE TEXT BEFORE THE EDIT IS ITS OWN STAMPED PARAGRAPHS (stampedParagraphs): the edit's write
	// records the paragraphs it changed, so nothing is rebuilt as the report stood before it.
	before, _, err := stampedParagraphs(editAt{id: a.at, ed: ed})
	if err != nil {
		return err
	}
	old, _ := ProposalOver(before, p.GapID, p.Road.GetLocation(), p.Road.GetFixNew())
	if ed.GetOld() != old || !ed.GetAppliedVerbatim() {
		return feov.Errorf(feov.Validation, "the bench's edit at event %d is not the raiser's text on %s as blue's `edit --accept` applies it: the span its closing quotes, replaced by its text. Nothing was recorded", a.at, p.GapID)
	}
	return nil
}

// sameAxes reports whether a and b name the same axes at the same grades.
func sameAxes(a, b *recordpb.Regrade) bool {
	for k, ga := range regradeAxes(a) {
		gb := regradeAxes(b)[k]
		if (ga == nil) != (gb == nil) || (ga != nil && *ga != *gb) {
			return false
		}
	}
	return true
}

// regradeWords is a regrade's axes in words.
func regradeWords(r *recordpb.Regrade) string {
	s := ""
	for k, g := range regradeAxes(r) {
		if g == nil {
			continue
		}
		if s != "" {
			s += ", "
		}
		s += recordpb.Word(gradeAxes[k]) + " " + recordpb.Word(*g)
	}
	return s
}

// wordRefusal is the refusal of a ruling whose closing word is not the one its side's statement gives.
func (p Positions) wordRefusal(side recordpb.SidedWith, want, got *recordpb.Disposition) string {
	if want == nil {
		return fmt.Sprintf("--for-%s on docketing %s writes no closing word: that side's statement is a grade, or %s as it stands, and the ruling carries %s", recordpb.Word(side), p.ID, p.GapID, wordOr(got))
	}
	return fmt.Sprintf("--for-%s on docketing %s writes %s, the word that side stated; the ruling carries %q", recordpb.Word(side), p.ID, wordOr(want), wordOr(got))
}

// wordOr is a closing word's spelling, "" for none.
func wordOr(d *recordpb.Disposition) string {
	if d == nil {
		return ""
	}
	return recordpb.Word(d)
}

// AboutAnchor is the anchor gapID is about on the record the write lands on: a citation or a
// computation, "" for a gap about anything else.
func (l *Landing) AboutAnchor(gapID string) (string, error) {
	var kind, ref sql.NullString
	if _, err := queryRowAt(l.w.q, []any{&kind, &ref}, `SELECT "about_kind", "about_ref" FROM "mint" WHERE "gap_id" = ?`, gapID); err != nil {
		return "", err
	}
	if kind.String != recordpb.Word(recordpb.AboutKind_ABOUT_KIND_ANCHOR) {
		return "", nil
	}
	return ref.String, nil
}

// AboutSection is the heading a gap about a section of blue's text names on the record the write lands
// on (HeadingSection), false for any other gap: its raiser's pair is planned within that section.
func (l *Landing) AboutSection(gapID string) (string, bool, error) {
	var kind, ref sql.NullString
	if _, err := queryRowAt(l.w.q, []any{&kind, &ref}, `SELECT "about_kind", "about_ref" FROM "mint" WHERE "gap_id" = ?`, gapID); err != nil {
		return "", false, err
	}
	if kind.String != recordpb.Word(recordpb.AboutKind_ABOUT_KIND_SECTION) || composedSection(ref.String) {
		return "", false, nil
	}
	return ref.String, true, nil
}

// AboutGap reports whether gapID is a gap about a gap on the record the write lands on: its statement is
// that gap's wording or grades, never report text.
func (l *Landing) AboutGap(gapID string) (bool, error) {
	var kind sql.NullString
	if _, err := queryRowAt(l.w.q, []any{&kind}, `SELECT "about_kind" FROM "mint" WHERE "gap_id" = ?`, gapID); err != nil {
		return false, err
	}
	return kind.String == recordpb.Word(recordpb.AboutKind_ABOUT_KIND_GAP), nil
}

// GapCarriesParts is gapCarriesPartsAt asked of run's record as it stands: which parts of closing
// c's statement gap g carries — its wording, its grades.
func GapCarriesParts(run Run, g string, c *recordpb.Closing) (wording, grades bool, err error) {
	err = readSnapshot(run, func(q recordsql.Querier) error {
		if noRecord(q) {
			return nil
		}
		wording, grades, err = gapCarriesPartsAt(q, g, c, 0)
		return err
	})
	return wording, grades, err
}
