package record

import (
	"fmt"
	"slices"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// THE WRITE PATH ASKS TWO KINDS OF QUESTION OF AN ACT, and only the live write asks both.
//
// THE SHAPE (validate) is what makes an event a record: the fields it requires, the references it
// names resolving on the record, the closed sets its words come from, the roster and the cast. Every
// writer runs it — Append, `dispatch next`, and the migration's replay (replaywriter.go) — because a
// replayed record must be a record.
//
// THE ACT JUDGEMENTS (judgeAct) are what a seat may do NEXT, given the board it acts on: a PASS over
// a blocker, a second gap of one class on one subject (a sentence, an inquiry, a citation — or a citation and the sentence that holds it), a mint of a class a reading defines by a seat whose own reading of its subject does not stand, a mint about an anchor out of the report, a computation citing a citation out of the report, a retire or a cut taking a citation a computation still in the report applies, a retire of an open gap's own marker, a close of a docketed gap, a close whose live-answer demand nothing meets, a close of a gap carrying a failed check still standing, a proposal on a gap
// a standing ruling tombstone protects, an outcome over a docketing or motion the bench never ruled, a mint in the run's own voice, a
// grant that states no order, a cite of a text-bearing source the tool located no span in, a cite that
// does not say when its copy was fetched, a bridge
// that names no kind, a reproduce that names no execution or not the standing one, a spot-check whose one area is not stale or whose bearings are not one for each change its delivery carried. Each is the act's to answer at the moment it is written. An archived act is
// what a seat DID, under the rules of its day, and the replay writes it without asking them: refusing
// it would drop a real event and call the loss a translation.

// validateAct is the live write's validation: the shape, then the act judgements.
func validateAct(w writeView, seatID string, typ recordpb.EventType, body proto.Message) error {
	if err := validate(w, seatID, typ, body); err != nil {
		return err
	}
	if err := requireClosingsOnlySitting(w, seatID, typ); err != nil {
		return err
	}
	return judgeAct(w, seatID, body)
}

// requireClosingsOnlySitting refuses a party's act other than its closing in the sittings that admit
// closings alone (L44′): every party seat's — blue's and the lenses' — once the record is at the run's
// final epoch (isFinalEpoch), and blue's in the epoch that holds it out (blueHeldOut). No lens audits an
// act there, so a party sits for the closings it owes on a docketed gap and nothing else. A seat's
// bookkeeping (recordsql.NotActs) is no act and lands; a dispatch row a party writes is held here as
// any other act (blue's engage is refused first by validate, which owes it none in these epochs:
// blueSittingLast); the chair's verdict and the bench's rulings are no party's acts. Keyed on the
// epoch the record has reached and the run's terms, the two the plan reads (HeardInTime reads the same).
func requireClosingsOnlySitting(w writeView, seatID string, typ recordpb.EventType) error {
	role := seatclass.RoleOfSeat(seatID)
	if !closingsParty(role) {
		return nil
	}
	if typ == recordpb.EventType_EVENT_TYPE_CLOSING || slices.Contains(recordsql.NotActs, typ) {
		return nil
	}
	epochs, err := epochsAt(w.q)
	if err != nil || len(epochs) == 0 {
		return err
	}
	params, err := w.files.params()
	if err != nil {
		return err
	}
	epoch := epochs[len(epochs)-1]
	switch {
	case isFinalEpoch(params, epoch):
		return feov.Errorf(feov.Conflict,
			"no lens sits after this sitting to audit an act of yours, so a party sits in it for the closings it owes and nothing else: this is the final sitting, epoch %d under the run's epoch limit of %d. "+
				"Nothing was recorded; file your closing on each docketed gap your work list names",
			epoch, params.MaxEpochs)
	case role != "lens" && blueHeldOut(params, epoch):
		return feov.Errorf(feov.Conflict,
			"no lens sits after this sitting to audit an act of blue's, so blue sits in it for the closings it owes and nothing else: epoch %d is the last that dispatches a lens under the run's epoch limit of %d. "+
				"Nothing was recorded; file your closing on each docketed gap your work list names",
			epoch, params.MaxEpochs)
	}
	return nil
}

// closingsParty reports whether role is a party's — a lens's or blue's (a lane's) — whose sitting the
// closings-only epochs hold to its closings.
func closingsParty(role string) bool {
	return role == "lens" || role == "blue" || role == seatclass.Lane.Role
}

// closingsOnlyFor reports whether a seat of role, at epoch under params, sits for its closings alone:
// every party at the final epoch (isFinalEpoch), and blue in the epoch that holds it out (blueHeldOut)
// — the sittings requireClosingsOnlySitting holds to their closings.
func closingsOnlyFor(params Params, epoch int, role string) bool {
	return closingsParty(role) && (isFinalEpoch(params, epoch) || role != "lens" && blueHeldOut(params, epoch))
}

// closingsOnlyHolds is what an item a closings-only sitting cannot clear says on the seat's list.
const closingsOnlyHolds = "this sitting admits your closings alone, so this item does not hold your sitting; it still holds the PASS"

// judgeAct asks the act judgements of a body the shape check (validate) has admitted. It runs inside
// the write's transaction, so every question is asked of the record the event lands on.
func judgeAct(w writeView, seatID string, body proto.Message) error {
	q := w.q
	switch b := body.(type) {
	case *recordpb.Mint:
		return judgeMint(w, seatID, b)
	case *recordpb.Inquiry:
		// A LANE SETTLES NO INQUIRY THE LANES DISAGREE ON (requireLanesAgree): archived records hold
		// such contradictions, and an archived fate is what a lane did.
		return requireLanesAgree(w, seatID, b)
	case *recordpb.Computation:
		// --cites NAMES A LIVE CITATION, asked in the write's transaction so a `retire --anchor` of it,
		// or a cut of its sentence, racing the compute cannot both land; universe records that cite a citation retired later
		// replay unrefused.
		return requireLiveCitation(q, b.GetCites(), "--cites", ComputeCitesAdvice)
	case *recordpb.Close:
		if b.CarriedFrom == nil {
			if err := requireGapUnlocked(q, seatID, b.GetGapId(), "", false, "close"); err != nil {
				return err
			}
			if err := requireRaiserActOnGap(q, b.GetGapId(), b.GetAccepts(), "close", b); err != nil {
				return err
			}
			// THE LIVE-ANSWER DEMAND, ASKED OF THE RECORD THE CLOSE LANDS ON. evidence_answered can
			// go false — a retire, or a cut, of the gap's only answer — so the verb's read before the write is
			// not the answer that holds. A carry restates a closure and closes no open gap, and the
			// replay never asks: every archived close replays as it was admitted.
			if err := requireDemandMet(q, b.GetGapId()); err != nil {
				return err
			}
		}
		// A CLOSE OVER A FAILED CHECK STILL STANDING says the defect left the report when it did not;
		// an archived close is what a seat did under the checks of its day.
		return requireFailedCheckAnswered(q, b)
	case *recordpb.Dispatch:
		if r := seatclass.RoleOfSeat(seatID); r == "blue" || r == seatclass.Lane.Role {
			return requireEngageNamesEveryOwed(q, b)
		}
	case *recordpb.Regrade:
		// THE RAISER'S REGRADE meets what stands on its gap; the bench's is a ruling's statement, written
		// in the ruling's transaction under its docketing (requireRegradeWithinBenchLock).
		if seatclass.RoleOfSeat(seatID) != "bench" {
			if err := requireGapUnlocked(q, seatID, b.GetGapId(), b.GetAnswers(), b.GetAccepted(), "regrade"); err != nil {
				return err
			}
			if b.GetAnswers() != "" && b.GetAccepted() {
				return nil // the author's concession of D(answers), which F-CHAIN admits over what stands on G
			}
			return requireRaiserActOnGap(q, b.GetGapId(), b.GetAccepts(), "regrade", b)
		}
	case *recordpb.Amend:
		// THE RAISER'S AMEND meets what stands on its gap, as its regrade does (§III.B5, "Refuse all"):
		// refused while a docketing or a proposal stands on G. Two amends land over a standing
		// docketing: the bench's application of a ruling, and the author's accept of a statement on a
		// gap about G (answers, accepted), which concedes that gap's docketing.
		if err := requireGapUnlocked(q, seatID, b.GetGapId(), b.GetAnswers(), b.GetAccepted(), "amend"); err != nil {
			return err
		}
		if seatclass.RoleOfSeat(seatID) != "bench" && !(b.GetAnswers() != "" && b.GetAccepted()) {
			return requireRaiserActOnGap(q, b.GetGapId(), "", "amend", b)
		}
	case *recordpb.Motion:
		if b.GetDocket() != nil {
			return requireDocketFiling(w, seatID, b)
		}
	case *recordpb.MotionRule:
		if err := requireBenchHeld(q, seatID, b); err != nil {
			return err
		}
		return requirePetitionRelief(b)
	case *recordpb.Reproduce:
		return requireNamedExecution(q, b)
	case *recordpb.SpotCheck:
		return judgeSpotCheck(q, b)
	case *recordpb.Gate:
		// A PASS is a claim that nothing left on the board holds the gate. Enforce it here, at the
		// one write path, so no verdict route can record a PASS over an unadjudicated board (the
		// 2026-07-20 rubber-stamp: PASS with 9 open gaps). What holds it is PassBlockers — the one
		// list the chair's work list and the plan's pass_permitted also read (passblockers.go).
		blockers, err := passBlockersAt(q)
		if err != nil {
			return err
		}
		return requireNoBlockers(blockers)
	case *recordpb.Outcome:
		// THE RUN'S TERMINAL ACT. The verdict itself is derived and needs no defence; a motion whose
		// gavel is the bench's, standing unruled, is a settlement the run would record without it.
		return requireBenchMotionsRuled(q)
	case *recordpb.BlueEdit:
		// L6 HOLDS THE CUT (ruling 9): the same rule as a retire's, of every anchor the cut takes. The
		// edit's guard stamps removed_anchors before this is asked, so it reads the list the write applies.
		return requireCitationUncited(q, b.GetRemovedAnchors(), "cut")
	case *recordpb.Retire:
		// F14: A RETIRE NEVER TAKES AN OPEN GAP'S OWN MARKER. Its sentence stays, and the gap would stand on
		// nothing; a cut of the sentence is the gap's raiser's turn instead. A closed gap's marker may go.
		if err := RequireMarkerOfNoOpenGap(q, b.GetAnchors()); err != nil {
			return err
		}
		// L6, OF THE ANCHOR THE RETIRE TAKES, asked in the write's transaction. It is a rule of the act,
		// not of the record's shape: universe-m37 retired a citation its computation K-93f0a1a7 still
		// applied (event 859), and its replay writes that retire as it was made.
		return requireCitationUncited(q, b.GetAnchors(), "retire")
	case *recordpb.Cite:
		// WHEN THE COPY WAS FETCHED IS STAMPED FROM THE FETCH INDEX: it is the source's accessed date,
		// and a citation that lost it prints none. An archived cite predates the field.
		if b.GetFetchedAt() == "" {
			return fmt.Errorf("cite carries no fetched_at — the tool stamps when the run's fetch took the cited copy, from the fetch index, before it writes, and this write skipped that")
		}
		// A SOURCE WITH TEXT IS CITED AT A SPAN THE TOOL FOUND IN IT: the tool finds the span in the
		// cached text before it writes.
		switch origin := b.GetSourceTextOrigin(); origin {
		case recordpb.SourceTextOrigin_SOURCE_TEXT_ORIGIN_EMBEDDED, recordpb.SourceTextOrigin_SOURCE_TEXT_ORIGIN_OCR:
			if !citeLocated(b) {
				return citeSpanRefusal(origin)
			}
		}
	case *recordpb.Verify:
		if b.GetOutcome() == recordpb.SourceOutcome_SOURCE_OUTCOME_SUPPORTS_WITH_BRIDGE && b.Bridge == nil {
			return fmt.Errorf("supports_with_bridge requires --bridge summary|secondary_citation|near_restatement — WHAT you bridged. A reading whose gap is none of those three (a term on another object, a condition dropped, a relation reversed) bridged nothing: the source says something else, which is refutes or weak")
		}
	}
	return nil
}

// judgeMint is judgeAct's Mint arm, asked of the minting seat.
func judgeMint(w writeView, acting string, b *recordpb.Mint) error {
	q := w.q
	// AN ANCHOR OUT OF THE REPORT IS IN NO DOCUMENT (ruling Retired mint): an archived mint about an
	// anchor retired or cut since replays as it was made, so this is the act's rule, not the record's
	// shape.
	if err := requireAboutAnchorLive(q, b.GetAboutKind(), b.GetAboutRef()); err != nil {
		return err
	}
	// A MINT OF A CLASS A READING DEFINES STANDS ON THE SEAT'S OWN STANDING READING of its subject
	// (standingreading.go), asked after the anchor is known live and before the one-gap rule: a
	// mint refused for its ground is not first told about a held subject.
	if err := requireOwnStandingReading(w, acting, b); err != nil {
		return err
	}
	if err := requireOneGapPerClassAndSubject(w, acting, b); err != nil {
		return err
	}
	return refuseMintReportVoice(b)
}

// citeLocated is whether a cite carries any part of a located span.
func citeLocated(b *recordpb.Cite) bool {
	return b.SourceSpan != nil || b.SpanStart != nil || b.SpanEnd != nil || b.SpanTextSha != nil ||
		b.SourceBefore != nil || b.SourceMatched != nil || b.SourceAfter != nil
}

// citeSpanRefusal refuses a cite of a source with text whose located span is absent or partial.
func citeSpanRefusal(origin recordpb.SourceTextOrigin) error {
	return fmt.Errorf("cite of a source with %s text carries no located span (source_span, span_start, span_end, span_text_sha, source_matched) — the tool finds the span in the cached text before it writes, and this write skipped that", recordpb.Word(origin))
}
