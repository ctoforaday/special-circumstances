package record

import (
	"fmt"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// DID BLUE ANSWER THIS GAP, AND CAN THE RECORD SAY? (#1122)
//
// THE ANSWERING PREDICATE IS THE ONE EVERY OTHER READER USES. `BlueEdit.answers` is blue's CLAIM to
// have answered, validated at the write (requireGap refuses an unknown gap), and with `old != new` it
// is what `exchangesOf` counts as movement. An edit that
// changed a gap's sentence without naming the gap (WorkGapState.Edits) is not an answer: reading it
// would invent a third definition of "answered", disagreeing with the impasse fold, and would accuse blue on any gap anchored by --about, which has no sentence to change. It
// gives the lens its turn all the same (lensTurnActsOf), and the item says which of the two it is.
//
// A GAP ANCHORED ON AN INQUIRY IS ANSWERED BY A FATE THAT NAMES IT, NOT BY AN EDIT. A mint made with
// `--about-kind inquiry` names no report text, so no edit can be its answer: blue answers it by
// recording a fate on the inquiry with --answers. A GAP ANCHORED ON A SECTION THE TOOL COMPOSES FROM
// FATES is answered the same way, by a fate that section prints, and a gap about the question by a
// question part's coverage or split, each naming the gap. A changed fate or part naming no gap changes
// what the gap is about and is NOT an answer (F-FATE, 2026-11-24): it is the lens's turn, read off the
// one predicate the turn reads (fateActsOf), and the item says so — as it says of an edit that changed
// the gap's sentence and of a retire that took out its anchor without naming it.
//
// A GAP WHOSE ANCHOR LEFT THE REPORT IS NOT UNANSWERED. Blue cutting the sentence is an act on it
// whether or not the edit named the gap: the cut of its marker is its raiser's turn (ruled by gblock
// 2026-11-26, F21), so a `gone` gap is put to its lens to judge on that turn, or once blue was engaged
// on it, never reported as silence.
//
// THE NOT-MEASURED ARM IS THE POINT OF THE WHOLE FUNCTION. "Blue has not answered" and "blue is
// still sitting and may yet answer" are the same silence on the record, and a lens handed the first
// where the second is true files a closing argument about a dispute that is still in progress.
// BlueSitting.Unresolved is that fact, and it is read here rather than re-derived.
//
// A REMAND IS ANSWERED ONLY AFTER IT (ruled by gblock 2026-10-27). The bench remanded the gap
// having heard every answer blue gave before the ruling, so none of them answers the remand: on
// universe-m35 the voice lens's list said "ANSWERED by an edit" beside the remand item while every
// answering edit predated the ruling. blueAnswersOf reads each gap's answers after its latest remand
// ruling, so this list, the lens's debt (lensOwesOf) and blue's kept-grade items agree.
//
// IT IS ITEMS ON THE LENS'S TURN (ruled by gblock 2026-10-31). A gap whose turn has not come and that
// the route does not engage its lens on (partiesOnRoute) has nothing here, and a docketed gap is off
// the list altogether (sittingOf): universe-m37's lenses closed docketed gaps from this list and kept
// grades on gaps whose turn had not come, because it read "open, and I minted it" while the plan read
// the route. And an answer the lens has read is no news: only what arrived after lensRead is named, so
// ANSWERED clears once the lens has audited that answer. A gap that is not material readies nobody,
// and its lens hears of blue's answer here all the same when it sits for anything else.
func blueAnswers(evs []*Event, win WindowIndex, gaps []WorkGapState, seatID string) []Item {
	minted := mintersOf(evs)
	var mine []string
	open, gone, read, turn := map[string]bool{}, map[string]bool{}, map[string]int64{}, map[string]bool{}
	about, closed := map[string]string{}, map[string]bool{} // the gap a gap is about, and whether it is closed
	demand := map[string]bool{}                             // the gap's check kind is one an evidence anchor answers
	for _, g := range gaps {
		if g.Open && (g.lensDue || g.lensTurn || g.LocationState == LocationGone) && minted[g.ID] == seatID {
			mine = append(mine, g.ID)
			open[g.ID] = true
			gone[g.ID] = g.LocationState == LocationGone
			read[g.ID], turn[g.ID] = g.lensRead, g.lensTurn
			if g.AboutKind == recordpb.Word(recordpb.AboutKind_ABOUT_KIND_GAP) {
				about[g.ID], closed[g.ID] = g.AboutRef, g.subjectClosed
			}
			_, demand[g.ID] = recordsql.EvidenceTableOf(AnswerKindOf(g.CheckKind))
		}
	}
	if len(mine) == 0 {
		return nil
	}
	answers := blueAnswersOf(evs, win, open, motionsAt(evs, win.IDs(evs), win))
	var out []Item
	say := func(g, what string) { out = append(out, gapItem(ItemReaudit, g, what)) }
	for _, g := range mine {
		a := answers[g]
		switch {
		// A REACHING REMOVAL FIRST, by a retire or a cut (gblock, 2026-11-03): "NO edit answers it"
		// would be false of this gap. Blue or the bench took out the anchor the gap is about, naming
		// another gap or none, so the gap's demand is met and only its lens can act on it now.
		case a.metAt > read[g]:
			say(g, fmt.Sprintf("gap %s: %s, %s, at event %d, %s, %s — a change to what the gap is about and your turn, not blue's answer: judge the report against the acceptance check you set at mint, then close it, or keep its grade with a regrade that says what still fails",
				g, a.met.took(), a.met.how(g), a.metAt, a.met.result(demand[g]), a.met.naming()))
		case a.editedAt > read[g]:
			say(g, fmt.Sprintf("gap %s has been ANSWERED by a change to the report (an edit or a retire answering it) — re-audit it against the acceptance check you set at mint, and either close it or keep its grade with a regrade that states what your own check still fails — blue reads that beside the gap, and the bench in the transcript", g))
		case a.placedAt > read[g]:
			say(g, fmt.Sprintf("gap %s has been ANSWERED by a %s — blue placed %s as its answer; re-audit it against the acceptance check you set at mint, and either close it or keep its grade with a regrade that states what your own check still fails — blue reads that beside the gap, and the bench in the transcript", g, a.placedNoun(), a.placed))
		case a.fateAt > read[g]:
			say(g, fmt.Sprintf("gap %s has been ANSWERED by an inquiry record naming it — blue recorded the fate `%s` on %s; re-audit it against the acceptance check you set at mint, and either close it or keep its grade with a regrade that states what your own check still fails — blue reads that beside the gap, and the bench in the transcript", g, a.fate, a.fateOn.where(a.inquiry)))
		case a.partAt > read[g]:
			say(g, fmt.Sprintf("gap %s has been ANSWERED by a question part record naming it — blue %s; re-audit it against the acceptance check you set at mint, and either close it or keep its grade with a regrade that states what your own check still fails — blue reads that beside the gap, and the bench in the transcript", g, a.partWhat))
		case a.fateTurnAt > read[g]:
			say(g, fmt.Sprintf("gap %s: blue recorded the fate `%s` on %s, changing its fate, reason or method and naming no gap — a change to what the gap is about and your turn, not blue's answer: re-audit it against the acceptance check you set at mint, and either close it or keep its grade with a regrade that states what your own check still fails", g, a.fateTurn, a.fateTurnOn.where(a.inquiry)))
		case a.partTurnAt > read[g]:
			say(g, fmt.Sprintf("gap %s: blue %s, naming no gap — a change to what the gap is about and your turn, not blue's answer: re-audit it against the acceptance check you set at mint, and either close it or keep its grade with a regrade that states what your own check still fails", g, a.partTurnWhat))
		case a.pending:
			say(g, fmt.Sprintf("gap %s: whether blue has answered it is NOT MEASURED — a blue sitting engaged on it is open on the record, so nothing here is a report that no answer came", g))
		case gone[g] && (turn[g] || a.engaged && a.at > read[g]):
			say(g, fmt.Sprintf("gap %s is open and its anchor is no longer in the report — judge whether the report as it stands meets your acceptance check, then close it, or keep its grade with a regrade that says what still fails", g))
		case turn[g] && closed[g]:
			say(g, fmt.Sprintf("gap %s: the gap it is about, %s, is closed — a change to what the gap is about and your turn: judge it with %s closed, then close it, or keep it with a regrade that says what still fails", g, about[g], about[g]))
		case turn[g] && about[g] != "":
			say(g, fmt.Sprintf("gap %s: its author acted on it, or the gap it is about, %s, was amended or regraded, since you last acted on it — re-audit %s as it stands against the acceptance check you set at mint, and either close your gap or keep its grade with a regrade that states what your own check still fails", g, about[g], about[g]))
		case turn[g]:
			// THE LENS'S TURN, NOT BLUE'S ANSWER: an edit answering another gap changed this gap's
			// sentence, and the row's `edited_since` lists it.
			say(g, fmt.Sprintf("gap %s: an edit changed its sentence since you last acted on it, and no act of blue's answers it — `edited_since` lists the edit; re-audit the sentence as it stands against the acceptance check you set at mint, and either close it or keep its grade with a regrade that states what your own check still fails", g))
		case a.engaged && a.inquiry != "":
			say(g, fmt.Sprintf("gap %s is open and NO inquiry record answers it since you last acted on it — it is anchored on %s, which an edit cannot answer, and blue has been engaged on it and its sitting closed without recording a fate that names it", g, a.inquiry))
		case a.engaged:
			say(g, fmt.Sprintf("gap %s is open and NO edit, citation, computation, fate or question part naming it answers it since you last acted on it — blue has been engaged on it and its sitting closed without one", g))
		}
		// A GAP BLUE HAS NEVER BEEN ENGAGED ON GETS NOTHING, and the silence is correct: it is
		// waiting for a dispatch, which is the chair's business and not news about blue.
	}
	return out
}

// blueAnswer is what the record says of blue's answer to one gap: what blueAnswers words for the
// gap's lens, and when it last arrived, which its debt reads (lensOwesOf).
type blueAnswer struct {
	editedAt int64  // the latest change to the report answering it: an edit, old != new, or a retire
	placedAt int64  // the latest evidence anchor — a citation or a computation — placed as its answer
	placed   string // that anchor's id
	// metAt is the latest reaching removal of it (WindowIndex.Reaches): a retire or a cut, blue's or the
	// bench's, that took out the anchor it is about and named another gap or none. met is what it
	// reached the gap through.
	metAt  int64
	met    reaching
	fateAt int64     // the latest fate naming it (Inquiry.answers), whatever its sitting was engaged on
	fate   string    // that fate
	fateOn fateOnRef // the inquiry that fate is on
	// partAt is the latest question part naming it (QuestionPart.answers), and partWhat what that
	// record was: a part split out, or a coverage recorded on one.
	partAt   int64
	partWhat string
	// fateTurnAt and partTurnAt are the latest fate and question part that changed what it is about
	// (fateActsOf) naming no gap — its lens's turn, not blue's answer (lensTurnActsOf): no answer
	// place (at) moves with them.
	fateTurnAt   int64
	fateTurn     string
	fateTurnOn   fateOnRef
	partTurnAt   int64
	partTurnWhat string
	inquiry      string // the inquiry it is anchored on; "" for a gap anchored on report text
	pending      bool   // a blue sitting engaged on it is open on the record
	engaged      bool   // a blue sitting was engaged on it
	// at is the events.id of blue's latest answer to it: an edit answering it, a computation, a fate on
	// its inquiry, or the latest act of a closed sitting engaged on it — the rebuttal, or the silence
	// its lens states. 0 when blue has given none.
	at int64
}

// fateOnRef is the inquiry a fate is on, as a work list says where it stands to a gap.
type fateOnRef string

// where is the inquiry, said of a gap anchored on inquiry: the inquiry the gap is anchored on, or the
// one a section the gap is anchored on prints.
func (q fateOnRef) where(inquiry string) string {
	if string(q) == inquiry {
		return string(q) + ", the inquiry the gap is anchored on"
	}
	return string(q) + ", which the section the gap is anchored on prints"
}

// placedNoun is the kind of the anchor placed as the answer, as the evidence row names it.
func (a blueAnswer) placedNoun() string {
	row, _ := recordsql.EvidenceTableOf(anchor.Kind(a.placed))
	return row.Noun
}

// took is the reaching removal's act as a work list says it, by the seat that recorded it (seatName): a
// retire of the anchor, whose sentence stays, or a cut of the sentence holding it.
func (r reaching) took() string {
	if r.by == RemovedByEdit {
		return seatName(r.seat) + "'s edit cut the sentence holding " + r.anchor
	}
	return seatName(r.seat) + " retired " + r.anchor
}

// news is the reaching removal as an item of news on a gap names it (gapNewsOf), by the seat that
// recorded it.
func (r reaching) news() string {
	if r.by == RemovedByEdit {
		return seatName(r.seat) + "'s cut of " + r.anchor + "'s sentence"
	}
	return seatName(r.seat) + "'s retire of " + r.anchor
}

// naming is the gap the reaching removal answers, as a work list says it: the act names another gap
// than the one it reaches, or none (Reaches).
func (r reaching) naming() string {
	if r.answers != "" {
		return "naming gap " + r.answers
	}
	return "naming no gap"
}

// how is what a reaching removal reached gap g through, as a work list says it.
func (r reaching) how(g string) string {
	return "which " + g + " is about"
}

// result is what a reaching removal leaves of the gap: its demand met, where its check kind is one an
// evidence anchor answers (recordpb.DemandClause), and otherwise the anchor gone from the report.
func (r reaching) result(demand bool) string {
	if demand {
		return "so its demand is met"
	}
	return "so the anchor is out of the report"
}

// answered is whether blue has given an answer the record can state — an edit, a fate, or a closed
// sitting engaged on it. A sitting still open is no answer yet: whether it answers is not measured.
func (a blueAnswer) answered() bool { return a.at != 0 }

// blueAnswersOf is blue's answer to each gap of open, by gap: the one reading of it, which the gap's
// lens is handed (blueAnswers) and owes while it has not sat since (lensOwesOf). The inquiry a gap is
// anchored on is its mint's, as the gap view's about columns are. A remanded or amended gap's answer
// is read after its floor only (answerFloorsOf: its latest remand ruling, off motions — motionsAt's
// fold of evs, which a caller that already holds it passes rather than folding twice — or its latest
// amend): a sitting opened before it, and an act recorded before it, answers nothing the remand asks
// or the amended demand states.
func blueAnswersOf(evs []*Event, win WindowIndex, open map[string]bool, motions []*Motion) map[string]blueAnswer {
	out := map[string]blueAnswer{}
	inquiryOf := map[string]string{} // gap -> the inquiry it is anchored on
	for _, e := range evs {
		if m, ok := recordpb.BodyAs[*recordpb.Mint](e); ok && open[m.GetGapId()] && m.GetAboutKind() == recordpb.AboutKind_ABOUT_KIND_INQUIRY {
			inquiryOf[m.GetGapId()] = m.GetAboutRef()
		}
	}
	floor := answerFloorsOf(evs, win, motions, open)
	fateGaps := fateActsOf(evs)
	after := func(g string, e *Event) bool { return win.Of(e).ID > floor[g] }
	at := func(g string, e *Event) {
		a := out[g]
		if id := win.Of(e).ID; id > a.at {
			a.at = id
		}
		out[g] = a
	}
	// WhileRunning, because this list is read by a seat that is sitting: a later reading is not the
	// question, and the latest blue sitting is exactly the one that may still be answering.
	for _, s := range BlueSittings(evs, win, WhileRunning) {
		opening := evs[s.opened]
		for _, g := range s.Engaged {
			if !open[g] || !after(g, opening) {
				continue
			}
			a := out[g]
			a.engaged, a.inquiry = true, inquiryOf[g]
			a.pending = a.pending || s.Unresolved
			out[g] = a
			if !s.Unresolved && len(s.Acts) > 0 {
				at(g, s.Acts[len(s.Acts)-1])
			}
		}
		for _, e := range s.Acts {
			if qp, ok := recordpb.BodyAs[*recordpb.QuestionPart](e); ok {
				what := "split out question part " + qp.GetPartId()
				if qp.GetSupersedesCoverage() != "" {
					what = "recorded question part " + qp.GetPartId() + " as `" + recordpb.Word(qp.GetCoverage()) + "`"
				}
				if g := qp.GetAnswers(); open[g] && after(g, e) {
					a := out[g]
					a.partAt, a.partWhat = win.Of(e).ID, what
					out[g] = a
					at(g, e)
				}
				for _, g := range fateGaps[e] {
					if g != qp.GetAnswers() && open[g] && after(g, e) {
						a := out[g]
						a.partTurnAt, a.partTurnWhat = win.Of(e).ID, what
						out[g] = a
					}
				}
				continue
			}
			if in, ok := recordpb.BodyAs[*recordpb.Inquiry](e); ok {
				// THE GAPS THE FATE CHANGES ARE THE ONES THE LENS'S TURN READS (fateActsOf), whatever
				// blue's sitting was engaged on; the one it names is the one it answers.
				if g := in.GetAnswers(); open[g] && after(g, e) {
					a := out[g]
					a.fate, a.fateOn, a.fateAt, a.inquiry = recordpb.Word(in.GetStatus()), fateOnRef(in.GetInquiryId()), win.Of(e).ID, inquiryOf[g]
					out[g] = a
					at(g, e)
				}
				for _, g := range fateGaps[e] {
					if g != in.GetAnswers() && open[g] && after(g, e) {
						a := out[g]
						a.fateTurn, a.fateTurnOn, a.fateTurnAt, a.inquiry = recordpb.Word(in.GetStatus()), fateOnRef(in.GetInquiryId()), win.Of(e).ID, inquiryOf[g]
						out[g] = a
					}
				}
				continue
			}
			if g := retireAnswers(e); g != "" && open[g] && after(g, e) {
				a := out[g]
				a.editedAt, a.inquiry = win.Of(e).ID, inquiryOf[g]
				out[g] = a
				at(g, e)
				continue
			}
			if id, g, ok := placedAnswer(e); ok {
				if g != "" && open[g] && after(g, e) {
					a := out[g]
					a.placedAt, a.placed, a.inquiry = win.Of(e).ID, id, inquiryOf[g]
					out[g] = a
					at(g, e)
				}
				continue
			}
			be, ok := recordpb.BodyAs[*recordpb.BlueEdit](e)
			if !ok {
				continue
			}
			// old != new is the same substantive-movement test exchangesOf applies: an edit that
			// replaced a span with itself is an act and not an answer.
			// The bench's edit is the raiser's text applied by a ruling, not blue's answer.
			if g := be.GetAnswers(); g != "" && open[g] && be.GetOld() != be.GetNew() && after(g, e) && seatclass.RoleOfSeat(e.GetSeatId()) != "bench" {
				a := out[g]
				a.editedAt, a.inquiry = win.Of(e).ID, inquiryOf[g]
				out[g] = a
				at(g, e)
			}
		}
	}
	// A REACHING REMOVAL, by a retire or a cut, IS READ OFF THE WHOLE STREAM, not a sitting's acts: it
	// meets the gap's demand whichever sitting recorded it, the bench's included. The gap the act
	// answers is not among those it reaches (Reaches): blue's act there is its answer, above, and the
	// bench's comes with the ruling that closes that gap.
	for _, e := range evs {
		for _, r := range win.Reaches(e) {
			if open[r.gap] && after(r.gap, e) {
				a := out[r.gap]
				a.metAt, a.met = win.Of(e).ID, r
				out[r.gap] = a
			}
		}
	}
	return out
}

// placedAnswer is the evidence anchor e places and the gap it was placed as the answer to ("" for
// none), and false for an event that places no evidence anchor.
func placedAnswer(e *Event) (id, gap string, ok bool) {
	switch b := mustBody(e).(type) {
	case *recordpb.Computation:
		return b.GetComputationId(), b.GetAnswers(), true
	case *recordpb.Cite:
		return b.GetLabel(), b.GetAnswers(), true
	}
	return "", "", false
}

// retireAnswers is the gap a retire answers — the key BlueEdit.answers is too: a retire takes an
// anchor off a sentence that stays, and an edit changes the text, a cut taking its sentences'
// anchors with it; every reader of blue's answers reads both. "" for any
// other event, and for a retire answering no gap.
func retireAnswers(e *Event) string {
	if r, ok := recordpb.BodyAs[*recordpb.Retire](e); ok {
		return r.GetAnswers()
	}
	return ""
}

// answerFloorsOf is the events.id after which the author's answer to each gap of open is read
// (blueAnswersOf): the later of its latest remand ruling — off the motion fold the bench's other
// readers take (motionsAt, read at events.id), so a remand is the ruling the docket's disposition
// says it is — and its latest amend, by its minter or the bench's for-raiser application (§III.B3):
// an amend restates the demand, so an answer before it answers a wording the gap no longer states.
// A regrade moves no floor: it changes no fix or check an answer must meet. A gap neither remanded
// nor amended has none, and every answer counts.
func answerFloorsOf(evs []*Event, win WindowIndex, motions []*Motion, open map[string]bool) map[string]int64 {
	out := map[string]int64{}
	for _, e := range evs {
		if a, ok := recordpb.BodyAs[*recordpb.Amend](e); ok && open[a.GetGapId()] {
			out[a.GetGapId()] = max(out[a.GetGapId()], win.Of(e).ID)
		}
	}
	remanded := recordpb.Word(recordpb.Disposition_DISPOSITION_REMANDED)
	for _, m := range motions {
		if m.Subject == "docket" && m.Ruling == remanded && open[m.GapID] {
			out[m.GapID] = max(out[m.GapID], m.ruled)
		}
		// AN UPHELD POSITION NAMING GAPS REMANDS EACH, as the docket's disposition does.
		for _, g := range upheldPositionGaps(m) {
			if open[g] {
				out[g] = max(out[g], m.ruled)
			}
		}
	}
	return out
}
