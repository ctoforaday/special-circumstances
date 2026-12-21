package record

import (
	"fmt"
	"slices"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// WHAT HOLDS A PASS IS DECIDED HERE, ONCE.
//
// Each reader once worked it out for itself — the verdict gate, the chair's work list and
// `dispatch next`'s pass_permitted — and they disagreed: the plan said pass_permitted over an
// unruled petition, a source reading nothing answered and a docket motion on a gap that had since
// closed, and the gate refused the PASS the chair then tried (#1202). Each copy had been realigned
// by hand before (B9, 6a67e0bf), and the next rule added reached only some of them.
//
// So every reader calls passBlockersOf, and words the blockers it returns from the kind table
// below: the gate's refusal teaches the verb, the work list names the item, the plan says why it
// is not permitted. A new reason a PASS is held is a row here, and TestEveryPassBlockerKind…
// fails until a fixture produces it and every surface agrees about it.

// BlockerKind is one reason the PASS gate refuses.
type BlockerKind string

const (
	BlockerMaterialGap      BlockerKind = "material_gap"
	BlockerRemandOwed       BlockerKind = "remand_owed"
	BlockerUnchecked        BlockerKind = "unchecked"
	BlockerFailedCheck      BlockerKind = "failed_check"
	BlockerReadingDebt      BlockerKind = "reading_debt"
	BlockerNoReport         BlockerKind = "no_report"
	BlockerLensReady        BlockerKind = "lens_ready"
	BlockerStaleArea        BlockerKind = "stale_area"
	BlockerGradeMovement    BlockerKind = "grade_movement"
	BlockerClosingOwed      BlockerKind = "closing_owed"
	BlockerDocketed         BlockerKind = "docketed"
	BlockerUnruledMotion    BlockerKind = "unruled_motion"
	BlockerUpheldPosition   BlockerKind = "upheld_position"
	BlockerOpenInquiry      BlockerKind = "open_inquiry"
	BlockerUncheckedInquiry BlockerKind = "unchecked_inquiry"
	BlockerWholeReportOwed  BlockerKind = "whole_report_owed"
	BlockerQuestionUnsplit  BlockerKind = "question_unsplit"
	BlockerOpenPart         BlockerKind = "open_part"
	BlockerUncheckedPart    BlockerKind = "unchecked_part"
)

// Blocker is one thing on the board holding the PASS gate, and the seat whose act clears it.
type Blocker struct {
	Kind BlockerKind
	// Subject is what holds it: a gap id, an anchor, a lens seat, a motion id, an inquiry id, a question
	// part's id, the
	// sentence a source a lens found was read against (reading_debt, visible text, whitespace
	// collapsed) — "" for the kinds that are about the run as a whole (no_report, question_unsplit).
	Subject string
	// Owner is the seat whose act clears it — the gap's minter, the seat whose check failed, the lens
	// whose reading finds against, the ready lens, the motion's gavel-holder, the chair for its own
	// reads — and "" where no seat on the record can.
	Owner string
	// Detail is what the wording needs beyond the subject: a motion's subject and gavel, a stale
	// area's pin, an unchecked or failed-check computation's sha256 ("" for a citation), the url a
	// reading debt's lens read ("" for a reading of a citation).
	Detail string
	// state is a failed check's state (CheckState); "" for every other kind.
	state CheckState
	// About is the gap an unruled motion is about, "" for a motion about no gap.
	About string
	// foldWhy is a ready lens's reason in the lens fold's own words, for the refusal.
	foldWhy string
	// motionSubject is an unruled motion's subject — which sitting dispatch convenes its gavel for.
	motionSubject string
	// act is the act a docket motion blocker proposes (Motion.Act), "" for none.
	act string
	// cause and basis are a docketed blocker's cause, as its word, and the words the bench rules on.
	cause, basis string
	// since is the events.id the blocker arose at — a motion's filing, the edit that changed an
	// unchecked anchor's sentence (0 for one no edit has changed), the failed check, the reading a
	// debt stands on, an inquiry's latest fate — so dispatch can ask whether its owner has sat since, and an unchecked anchor's
	// wording can name its edit; 0 for the other kinds.
	since int64
	// placed is the events.id of the act that put an unchecked anchor on the record, which dispatch
	// readies its owner off (a cite or a computation moves no report head), and of an unchecked
	// inquiry's latest cause (InquiryJudgement.cause); 0 for every other blocker.
	placed int64
	// lastCheck is the events.id of an unchecked anchor's or inquiry's latest check, which does not
	// clear it, 0 when it has none.
	lastCheck int64
	// gaps is the gaps minted about an unchecked inquiry since its last check (InquiryJudgement.gaps),
	// and gapMint the latest one's events.id (Inquiry.GapMint); nil and 0 for every other blocker.
	gaps    []string
	gapMint int64
	// rerun is an unchecked computation's script state (unchecked.rerun), "" for every other blocker.
	rerun string
	// answeredBy is the gap that carries a failed check — the gap its seat minted about the anchor —
	// "" while none does, and answeredAt that gap's mint's events.id.
	answeredBy string
	answeredAt int64
	// carriers is every gap that carries a failed check, answeredBy among them — every gap its seat
	// minted about the anchor from the check's sitting on — each a gap whose close the record refuses
	// while the check stands (requireFailedCheckAnswered); nil for every other kind.
	carriers []string
	// outcome is the reading a debt stands on's outcome; UNSPECIFIED for every other kind.
	outcome recordpb.SourceOutcome
	// lost is the edit that took a found-source reading's claim out of its sentence (a reading debt
	// standing on a lost quote), 0 while the claim locates or no edit is named; reworded is the
	// sentence the report now holds at the place, named edit or not, "" where the claim locates or the
	// sentence's fate is unknown; unlocated is whether the claim no longer locates on the report as it
	// stands.
	lost      int64
	reworded  string
	unlocated bool
	// awaited is a closing blocker whose party has sat through no sitting opened since the
	// docketing (ClosingAwaited); false for a missing one, whose party sat and filed none.
	awaited bool
	// moved is a grade-movement blocker's gap's movement the bench has not ruled on, and totalMoved
	// the open gaps' total (gradeMovementOf).
	moved, totalMoved float64
}

// AnsweredBy is the gap that carries a failed check, "" while none does — and for every other kind.
func (b Blocker) AnsweredBy() string { return b.answeredBy }

// Carriers is every gap that carries a failed check, each one's close refused while the check
// stands; nil for every other kind.
func (b Blocker) Carriers() []string { return b.carriers }

// CheckState is a failed check's state, "" for every other kind.
func (b Blocker) CheckState() CheckState { return b.state }

// Since is the events.id a blocker arose at — for a failed check, the reading that failed it — and 0
// for the kinds that carry none.
func (b Blocker) Since() int64 { return b.since }

// owed reports whether the blocker's own seat owes an act for it that its sitting is held to: a
// failed check no gap carries (failedCheck.owed), or a reading debt — the debt IS the owing.
func (b Blocker) owed() bool {
	return b.Kind == BlockerReadingDebt || (b.Kind == BlockerFailedCheck && b.answeredBy == "")
}

// Outcome is the reading a debt stands on's outcome; UNSPECIFIED for every other kind.
func (b Blocker) Outcome() recordpb.SourceOutcome { return b.outcome }

// Lost is the edit that took a found-source reading debt's claim out of its sentence, 0 while the
// claim locates or no edit is named — and for every other kind.
func (b Blocker) Lost() int64 { return b.lost }

// Reworded is the sentence the report now holds at the place of a found-source reading debt's
// sentence — the edit Lost names left it, or an edit under the floor that is named by none — "" where
// the claim locates or the sentence's fate is unknown, and for every other kind.
func (b Blocker) Reworded() string { return b.reworded }

// Unlocated reports whether a found-source reading debt's claim no longer locates on the report as it
// stands; false for every other kind.
func (b Blocker) Unlocated() bool { return b.unlocated }

// ChairOwned reports whether the chair clears it in its own sitting.
func (b Blocker) ChairOwned() bool { return b.Owner == chairSeat }

// blockerKind is one row of the table every surface words a blocker from.
type blockerKind struct {
	kind BlockerKind
	// subject is what kind of thing a blocker's Subject names (ItemSubject).
	subject SubjectKind
	// gloss is the help page's phrase for the kind.
	gloss string
	// item is the chair's work-list sentence for one blocker.
	item func(Blocker) string
	// refusal is the gate's paragraph for every blocker of the kind, after the gate's head ("PASS refused — ").
	refusal func([]Blocker) string
	// why is the plan's reason for one blocker, or nil where a readiness source already states it.
	why func(Blocker) string
}

// ownerPhrase names the seat that clears a blocker, as the subject of a sentence: "its minter,
// red-lens-logic," — or the fallback where the record names no seat.
func ownerPhrase(b Blocker, role, fallback string) string {
	if b.Owner == "" {
		return fallback
	}
	return "its " + role + ", " + b.Owner + ","
}

// ownerOr is the seat that clears a blocker, bare, or the fallback where the record names no seat —
// the same fallback the kind's other wordings use, so no surface prints an empty name.
func ownerOr(b Blocker, fallback string) string {
	if b.Owner == "" {
		return fallback
	}
	return b.Owner
}

// uncheckedFact is the one sentence every wording of an unchecked blocker states: which anchor, the
// edit that changed its sentence where one did, and its latest check — each as the record holds it,
// so a reader can go to each.
func uncheckedFact(b Blocker) string {
	switch {
	case b.since == 0 && b.Detail != "":
		return "computation " + b.Subject + " is on the record and nobody has judged whether its program establishes the sentence it backs"
	case b.since == 0:
		return "citation " + b.Subject + " is on the record and nobody has read its source against the sentence it backs"
	case b.lastCheck == 0:
		return fmt.Sprintf("%s's sentence changed at edit %d, and nobody has checked it", b.Subject, b.since)
	}
	return fmt.Sprintf("%s's sentence changed at edit %d and no sitting opened since has checked it (its last check is event %d)", b.Subject, b.since, b.lastCheck)
}

// uncheckedAct is the check an unchecked blocker is owed, in the order the act needs: a citation's
// source read against its sentence; a computation's program read, then compared against its bundle's
// re-run — executing the bundle where nobody has — then its sentence judged. An execution belongs to
// the bundle, so a bundle with a standing re-run is never executed again; the comparison belongs to
// this computation, so it is made against this computation's own recorded output whatever another
// computation on the bundle showed.
//
// THE COMPUTATION ITEM CARRIES THE ID THE VERB TAKES: the computation's anchor, which `reproduce --anchor` takes
// and the seat reads in the report. When the verb took the script's sha256 and the item named the
// anchor, three lenses on universe-m11 spent 22 computation-file reads and 14 filesystem hunts translating
// one into the other, for 12 re-runs. AND IT SAYS WHERE THE PROGRAM IS READ FIRST: an item that handed
// over the re-run's id let a lens record a verdict on a script it had not read (wave A, 2026-10-09:
// three placeholder verdicts, each of which stands).
func uncheckedAct(b Blocker) string {
	if b.Detail == "" {
		return "reading its source against the sentence as it now stands (`verify --anchor " + b.Subject + "`)"
	}
	read := "`show evidence --anchor " + b.Subject + "` prints the program and its recorded output"
	switch b.rerun {
	case RerunNone, "":
		return "READING its program and then RE-RUNNING it, never by reading alone: " + read + ", and `reproduce --anchor " + b.Subject + "` then executes its bundle, compares this computation's recorded output, and records your verdict on its sentence in one act"
	case RerunNotCompared:
		return "judging whether its program establishes THIS sentence — its bundle has a standing re-run, so `reproduce --anchor " + b.Subject + "` executes nothing, compares THIS computation's own output, exit and out/ against that re-run, and records your verdict on its sentence: " + read
	}
	showed := "did not reproduce (" + b.rerun + ")"
	if b.rerun == recordpb.Word(recordpb.Rerun_RERUN_REPRODUCED) {
		showed = "REPRODUCED"
	}
	return "judging whether its program establishes THIS sentence — compared against its bundle's re-run, its own output " + showed + ", and one bundle can back several sentences, so a verdict on another is not a verdict on this one: " +
		read + ", and `reproduce --anchor " + b.Subject + "` records your verdict on its sentence, executing nothing once the bundle has a standing re-run"
}

// uncheckedOwed is the other sentence every wording of an unchecked blocker states: whose the check
// is. Its owner owes it (anchorOwnerOf) — dispatch readies that seat and its work list blocks on
// the anchor — and it is not the only seat whose check clears: the fold reads no seat.
func uncheckedOwed(b Blocker) string {
	return ownerOr(b, uncheckedOwner) + " owes that check and is the seat readied for it; another lens's check clears it as well"
}

// uncheckedAfter is when a check clears an unchecked blocker: any check when no edit changed the
// sentence, else one from a sitting opened after the edit.
func uncheckedAfter(b Blocker) string {
	if b.since == 0 {
		return ""
	}
	return " from a sitting opened after the edit"
}

// uncheckedOwner is who owes an unchecked anchor's check when the record names no seat.
const uncheckedOwner = "the lens that owns it"

// failedFact is the one sentence every wording of a failed-check blocker states: which anchor, whose
// check failed and how, and where it is on the record.
func failedFact(b Blocker) string {
	if b.state == CheckUnsound {
		return fmt.Sprintf("%s judged the sentence computation %s backs unsound at event %d, and that judgement stands", ownerOr(b, failedChecker), b.Subject, b.since)
	}
	return fmt.Sprintf("%s's check of citation %s at event %d read nothing of its source — it was unreachable, or the copy read was not the work — and no check of the sentence as it stands has read it", ownerOr(b, failedChecker), b.Subject, b.since)
}

// failedClears is what clears a failed-check blocker, stated by every wording of it.
func failedClears(b Blocker) string {
	if b.state == CheckUnsound {
		return "it clears when the computation is judged sound again — by the judging lens's own later judgement, or by a judgement from a sitting opened after blue's rewrite changed the sentence, since a rewrite leaves it unchecked — or when the computation leaves the report, by blue's retire or a cut of its sentence, which owes no fresh judgement; another lens's `sound` beside a standing `unsound` is a disagreement and clears nothing. The close of the gap that carries it is refused while it stands. " + demandAfterClear
	}
	return "it clears when a lens reads the source — any result but `unreachable`, of a copy that is the work — or when blue rewrites its sentence, which leaves it unchecked, or when the citation leaves the report, by blue's retire or a cut of its sentence, which owes no fresh check; the close of the gap that carries it is refused while it stands, and no bench ruling clears it. " + demandAfterClear
}

// failedChecker is whose check failed when the record names no seat.
const failedChecker = "a lens"

// failedRemedy is blue's act on a failed check.
func failedRemedy(b Blocker) string {
	if b.state == CheckUnsound {
		return "fixes the computation, retires it, or cuts the sentence it backs"
	}
	return "retires the citation, cuts the sentence it backs, or cites a source a lens can read"
}

// failedOwed is whose act is owed on a failed-check blocker: the gap of the seat whose check failed
// until it is minted, and blue's remedy.
func failedOwed(b Blocker) string {
	if b.owed() {
		return fmt.Sprintf("%s owes its gap about the anchor (`mint --about-kind anchor --about %s`), and blue %s", ownerOr(b, failedChecker), b.Subject, failedRemedy(b))
	}
	return fmt.Sprintf("gap %s carries it to blue, which %s", b.answeredBy, failedRemedy(b))
}

// blueFailedItem is blue-respond's work-list sentence for a failed-check blocker: the remedy it owes.
func blueFailedItem(b Blocker) string {
	carried := "the lens whose check failed has minted no gap about it yet"
	if b.answeredBy != "" {
		carried = "gap " + b.answeredBy + " states the defect and its fix"
	}
	if b.state == CheckUnsound {
		return fmt.Sprintf("%s — PASS is refused while it does, and %s. Fix it — an edit that makes its sentence say what the program shows, which leaves the computation unchecked for a fresh judgement, or a new computation with this one retired — or cut the sentence it backs, which takes the computation with it", failedFact(b), carried)
	}
	retire := "Retire the citation"
	if b.answeredBy != "" {
		retire = "Retire the citation, answering gap " + b.answeredBy + ","
	}
	return fmt.Sprintf("%s — PASS is refused while it stands, and %s. %s — its sentence may stay word for word, backed by whatever else backs it — or cite a source a lens can read and retire this one; a rewrite of its sentence leaves it unchecked, owed a fresh check, and a cut of the sentence takes the citation and its check out, owing nothing; a retire of the citation or a cut of its sentence is refused while a computation in the report applies the citation", failedFact(b), carried, retire)
}

// failedCheckRefusal is the gate's paragraph for the failed checks that hold it: each named, then
// what is owed and what clears it.
func failedCheckRefusal(bs []Blocker) string {
	var named []string
	for _, b := range bs {
		gap := "no gap carries it yet"
		if b.answeredBy != "" {
			gap = "gap " + b.answeredBy + " carries it"
		}
		how := map[CheckState]string{CheckUnread: "read nothing of its source", CheckUnsound: "judged unsound"}[b.state]
		named = append(named, fmt.Sprintf("%s (%s by %s at event %d; %s)", b.Subject, how, ownerOr(b, failedChecker), b.since, gap))
	}
	return fmt.Sprintf("%d citation(s) or computation(s) stand on a failed check:\n  %s\n"+
		"A PASS would certify a sentence whose computation the record calls unsound, or whose cited source nobody could read. The lens whose check failed mints its gap about the anchor (the lens's `mint --about-kind anchor --about <its anchor>`), and blue fixes or retires the computation, or retires the citation or cites a source a lens can read. "+
		"A computation clears when it is judged sound again, a citation when a lens reads its source, and either when blue's rewrite changes its sentence, which leaves it unchecked, or when it leaves the report, by blue's retire or a cut of its sentence, which owes nothing; the close of the gap that carries it is refused while the check stands, and no bench ruling clears it. "+demandAfterClear+". "+
		"`show evidence --anchor <id>` reads each check. PASS waits for that",
		len(bs), strings.Join(named, "\n  "))
}

// planHold is the plan's verdict on a blocker, by its owner: the chair's own is cleared in its
// sitting and leaves pass_permitted standing, so its line must not say a PASS is not permitted;
// another seat's holds pass_permitted false, and the line says so.
func planHold(b Blocker, notPermitted string) string {
	if b.ChairOwned() {
		return "yours to clear before a PASS"
	}
	return notPermitted
}

func subjects(bs []Blocker) []string {
	out := make([]string, 0, len(bs))
	for _, b := range bs {
		out = append(out, b.Subject)
	}
	return out
}

// blockerKinds is the table, in the order the work list and the refusal state them.
var blockerKinds = []blockerKind{
	{
		kind:    BlockerMaterialGap,
		subject: SubjectGap,
		gloss:   "an open material gap (material by its class, else graded medium or above)",
		item: func(b Blocker) string {
			return fmt.Sprintf("gap %s is open and material — PASS is refused while it is; %s closes it", b.Subject, ownerPhrase(b, "minter", "its minter"))
		},
		refusal: func(bs []Blocker) string {
			return fmt.Sprintf("%d material gap(s) still OPEN: %s. PASS requires every material gap resolved, and a gap is closed only by its minter, with the lens's `close --id <id> --as repaired|defect_accepted|not_a_defect|defect_owed_elsewhere`. PASS waits for those closures",
				len(bs), strings.Join(subjects(bs), ", "))
		},
	},
	// A REMAND OF A GAP THAT IS NOT MATERIAL HOLDS THE PASS UNTIL ITS EXCHANGE HAS BEGUN (ruled by
	// gblock 2026-10-24). A material gap holds it as material_gap
	// whatever its remand; this row is the one a gap below material holds once the bench has sent it
	// back, so the plan that readies blue for the exchange never reads as permitting a PASS over it
	// (routeOf).
	{
		kind:    BlockerRemandOwed,
		subject: SubjectGap,
		gloss:   "a gap that is not material, remanded by the bench, whose one more exchange has not been had",
		item: func(b Blocker) string {
			return fmt.Sprintf("gap %s is not material and the BENCH REMANDED it — PASS is refused until the one more exchange the remand grants, between %s and its author, has been had — an exchange that begins when the author records an act on the gap; the dispatch readies them on the ruling's direction", b.Subject, ownerOr(b, "its raiser"))
		},
		refusal: func(bs []Blocker) string {
			return fmt.Sprintf("%d gap(s) the bench REMANDED are owed the one more exchange each remand grants: %s. The bench's remand outranks materiality, so a gap that is not material holds the PASS until its raiser and its author have had that exchange — one that begins when the author records an act on the gap — on the ruling's direction; the dispatch readies the author for it. PASS waits for it",
				len(bs), strings.Join(subjects(bs), ", "))
		},
	},
	// A CITATION OR COMPUTATION NOBODY HAS CHECKED AS IT STANDS HOLDS THE PASS (unchecked.go). The owner is
	// the anchor's (anchorOwnerOf) whichever lens made any earlier check: a citation's is the evidence
	// lens, a computation's the computation lens. The owner owes the check, so it is not retired, and the
	// act that placed or changed the anchor moved the head past its last sitting: dispatch readies it.
	//
	// THE OWNER IS WHO IS READIED, NOT WHO ALONE MAY CLEAR. Any lens's check clears the blocker, so
	// each wording says both: the check that clears it, and the seat that owes it and is readied.
	{
		kind:    BlockerUnchecked,
		subject: SubjectAnchor,
		gloss:   "a citation or computation with no check of the sentence the report carries",
		item: func(b Blocker) string {
			return fmt.Sprintf("%s — PASS is refused until a lens checks it%s, by %s. %s",
				uncheckedFact(b), uncheckedAfter(b), uncheckedAct(b), uncheckedOwed(b))
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, uncheckedFact(b)+" — "+ownerOr(b, uncheckedOwner)+" owes the check and is the seat readied for it")
			}
			return fmt.Sprintf("%d citation(s) or computation(s) have no check of the sentence the report carries:\n  %s\n"+
				"A citation nobody has read against its sentence, or a computation nobody has judged, is a claim nothing on the record backs yet; a check of a sentence an edit has since replaced is of a sentence the report no longer carries. `show evidence --anchor <id>` reads each as it now stands. "+
				"The lens's `verify` of the citation that reads its source (any result but `unreachable`, of a copy that is the work) or the lens's `reproduce` naming the computation's anchor — from a sitting opened after the edit, where an edit changed the sentence — clears it, whichever lens records it; "+
				"PASS waits for the check",
				len(bs), strings.Join(named, "\n  "))
		},
		why: func(b Blocker) string {
			return fmt.Sprintf("%s — %s", uncheckedFact(b), planHold(b, "PASS is not permitted until a lens checks it"+uncheckedAfter(b)+". "+uncheckedOwed(b)))
		},
	},
	// A CHECK THAT FAILED AND STANDS HOLDS THE PASS (failedcheck.go): a computation judged unsound, a
	// citation whose source no check could read. Its owner is the seat whose check failed, which owes
	// the gap that carries the check to blue. Blue's remedy, or a check that holds, clears it.
	{
		kind:    BlockerFailedCheck,
		subject: SubjectAnchor,
		gloss:   "a citation whose source no check could read, or a computation a lens's standing judgement calls unsound",
		item: func(b Blocker) string {
			return fmt.Sprintf("%s — PASS is refused while it stands; %s. %s", failedFact(b), failedClears(b), failedOwed(b))
		},
		refusal: failedCheckRefusal,
		why: func(b Blocker) string {
			if b.state == CheckUnsound {
				return fmt.Sprintf("%s — %s", failedFact(b), planHold(b, "PASS is not permitted until the computation is judged sound again or leaves the report, by a retire or a cut"))
			}
			return fmt.Sprintf("%s — %s", failedFact(b), planHold(b, "PASS is not permitted until a lens reads its source or the citation leaves the report, by blue's retire or a cut"))
		},
	},
	// A LENS'S READING THAT FINDS A SOURCE AGAINST ITS SENTENCE IS THE LENS'S DEBT until a gap of the
	// class the reading obliges stands on the subject (readingDebtsOf; gblock, 2026-11-06, #1727): red's
	// unfinished promise holds the PASS, on the chair's list with the lens named, and the lens clears
	// it by minting that gap on its reading, graded as it judges, or by reading the subject again.
	// From the mint on, the gap's materiality alone holds the PASS. Blue is readied by the gap, never
	// by the debt.
	{
		kind:    BlockerReadingDebt,
		subject: SubjectAnchor,
		gloss:   "a lens's reading that finds a source against its sentence, with no gap of its class standing on it",
		item: func(b Blocker) string {
			return fmt.Sprintf("%s, and no gap of class %s stands on it — PASS is refused while it stands; %s", readingDebtFact(b), recordpb.Word(readingDebtClass(b)), readingDebtClears(b))
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, fmt.Sprintf("%s (%s; %s)", readingDebtFact(b), recordpb.Word(readingDebtClass(b)), readingDebtClears(b)))
			}
			return fmt.Sprintf("%d reading(s) find a source against its sentence with no gap of their class standing on it:\n  %s\n"+
				"A reading records what one source did for one sentence and holds nothing by itself; a gap is the one thing that holds a PASS for a defect and the one thing blue answers. A reading that finds against is its lens's unfinished promise: the lens mints the gap on that reading, graded as it judges, or reads the subject again, and until it does the PASS waits. "+
				"From the mint on, the gap's materiality decides the PASS. `show evidence` reads each reading",
				len(bs), strings.Join(named, "\n  "))
		},
		why: func(b Blocker) string {
			return fmt.Sprintf("%s: %s and no gap of class %s stands on it — %s", ownerOr(b, failedChecker), readingDebtFact(b), recordpb.Word(readingDebtClass(b)), planHold(b, "PASS is not permitted until it mints the gap or reads again"))
		},
	},
	{
		kind:    BlockerNoReport,
		subject: SubjectReport,
		gloss:   "no ingested report",
		item:    func(Blocker) string { return "no report has been ingested — PASS is refused" },
		refusal: func([]Blocker) string {
			return "no report has been ingested or edited, so there is nothing a lens could have audited"
		},
	},
	{
		kind:    BlockerLensReady,
		subject: SubjectSeat,
		gloss:   "a ready lens",
		item: func(b Blocker) string {
			return fmt.Sprintf("lens %s is ready — PASS is refused while it is", b.Subject)
		},
		refusal: func(bs []Blocker) string {
			var why []string
			for _, b := range bs {
				why = append(why, b.foldWhy)
			}
			return fmt.Sprintf("%d cast lens(es) are ready: %s. A lens is ready when it has never sat or its pin — the head of the latest report text the tool delivered to it, in a sitting it sat through; a delivery outside any sitting counts as sat through — is behind the head, until three sittings in a row with no fresh material mint, close, reading, computation check or inquiry check retire it — and it is not retired while it owes: something new on a gap it minted since it last sat, a check it owns, the gap about a check of its that read nothing or judged a computation unsound, a change in its own area since its pin, a change since its pin your spot-check bore re_ready. A sitting that never closed is not a sitting it sat: a delivery in it moves no pin, and it counts toward no retirement; `dispatch next` readies them",
				len(bs), strings.Join(why, "; "))
		},
	},
	{
		kind:    BlockerStaleArea,
		subject: SubjectArea,
		gloss:   "a stale area: a retired lens's area holding changes no spot-check has borne",
		item: func(b Blocker) string {
			return fmt.Sprintf("area %s holds changes behind its pin %s that no spot-check has borne — PASS is refused until a spot-check names it, with one bearing for each change", b.Subject, b.Detail)
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, fmt.Sprintf("%s (pin %s)", b.Subject, b.Detail))
			}
			return fmt.Sprintf("the report changed behind %d retired lens(es): %s. Read the changes no spot-check has borne against that area's duties, and before a PASS record one spot-check for each area, naming it (--areas) and giving each change one bearing (--bearing): none, or re_ready to ready the area's lens. An area nothing has changed in since a spot-check of it is not stale and owes none",
				len(bs), strings.Join(named, ", "))
		},
	},
	// GRADE MOVEMENT IN TOTAL IS THE BENCH'S (grademovement.go). The gap's movement is not the reason
	// alone: the board's total past the threshold is, so every wording states both. The dispatch dockets
	// the gap, and from then its docket motion holds the PASS as an unruled motion. The gap's own reason
	// in the plan states its readiness, so the kind has no plan line of its own.
	{
		kind:    BlockerGradeMovement,
		subject: SubjectGap,
		gloss:   "grade movement the bench has not ruled on past its threshold in total",
		item: func(b Blocker) string {
			return gradeMovementFact(b) + " — PASS is refused until the bench rules on it or its raiser closes it; the dispatch dockets the gap for the bench"
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, fmt.Sprintf("%s: %.1f (%s)", b.Subject, b.moved, b.Detail))
			}
			return fmt.Sprintf("%d gap(s) carry grade movement the bench has not ruled on, and the open gaps' total of %.1f mass is past the %.1f at which the bench rules on it:\n  %s\n"+
				"A moved grade changes what the gate reads: a gap regraded below medium stops holding a PASS, and one regraded to medium or above starts to, so grade movement in total goes before the bench before it stands. "+
				"`dispatch next` dockets each gap for the bench, and the bench's ruling on the gap's docketing rules on its movement. PASS waits for those rulings",
				len(bs), bs[0].totalMoved, GradeMovementThreshold, strings.Join(named, "\n  "))
		},
	},
	// A DOCKETED GAP IS RULED ON ITS PARTIES' CLOSINGS (closingowed.go). The owner is the party — the
	// gap's raiser, or its author — and the docketing holds the PASS as a docketed gap as well,
	// so every wording says the bench rules once the closings are in. The gap's own reason in
	// the plan states who is readied and whether the bench sits, so the kind has no plan line of its own.
	{
		kind:    BlockerClosingOwed,
		subject: SubjectGap,
		gloss:   "a docketed gap's closing argument a party has not filed",
		item: func(b Blocker) string {
			state := "is not on the record — the bench rules the gap once each party has filed its closing, and waits for this one"
			if !b.awaited {
				state = "is not on the record, and " + ownerOr(b, "the party") + " has sat since the docketing without filing it — the bench rules on the record as it stands"
			}
			return fmt.Sprintf("gap %s is before the bench (%s) and the closing argument of %s on it %s; PASS is refused until the bench rules it or a party concedes it", b.Subject, b.Detail, ownerOr(b, "a party"), state)
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, fmt.Sprintf("%s (%s, %s)", b.Subject, ownerOr(b, "a party"), b.Detail))
			}
			return fmt.Sprintf("%d closing argument(s) on docketed gaps are not filed: %s. Each party to a docketed gap — its raiser and its subject's author — files its closing, and the bench rules the gap on them, the transcript and the artifacts, unless a party concedes first. PASS waits for that",
				len(bs), strings.Join(named, ", "))
		},
	},
	// A DOCKETING IS THE BENCH'S UNTIL IT RULES IT OR AN ACT ENDS IT UNRULED (§III.B13). The tool wrote it — at impasse,
	// for the board's grade movement, or for a proposal its minter did not accept — and the bench answers
	// it, once; a party's concession or the gap's close ends it unruled, and, but at grade movement, an
	// amend of the gap, the bench's for-raiser application or the author's accept on a gap about it, so a
	// docketing stands only on an open gap, and the plan states its readiness on the gap's own route.
	{
		kind:    BlockerDocketed,
		subject: SubjectGap,
		gloss:   "a gap before the bench, docketed and not yet ruled",
		item: func(b Blocker) string {
			return fmt.Sprintf("gap %s is docketed for the bench (docketing %s, %s) and the bench has not ruled it — PASS is refused while it stands", b.Subject, b.Detail, b.cause)
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, fmt.Sprintf("%s (docketing %s, %s)", b.Subject, b.Detail, b.cause))
			}
			return fmt.Sprintf("%d gap(s) are docketed for the bench and unruled: %s. The bench rules each docketing once, on the parties' closings, the transcript and the artifacts, by naming the side whose position stands or remanding it, the docket's first before the next; a party's concession ends one unruled. "+
				"PASS waits for them",
				len(bs), strings.Join(named, ", "))
		},
		why: func(b Blocker) string {
			return fmt.Sprintf("%s: docketing %s (%s) stands unruled — %s", b.Subject, b.Detail, b.cause, planHold(b, "PASS is not permitted while it stands"))
		},
	},
	{
		kind:    BlockerUnruledMotion,
		subject: SubjectMotion,
		gloss:   "an unruled motion",
		item: func(b Blocker) string {
			return "motion " + b.Subject + " (" + b.Detail + ") was filed and never ruled — PASS is refused while it stands"
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, b.Subject+" ("+b.Detail+")")
			}
			return fmt.Sprintf("%d motion(s) filed and never ruled: %s. "+
				"Read what each one asks with `inquest motions` (its `basis` is the filer's argument, which your ruling answers), "+
				"then answer it — IF THE GAVEL NAMED ABOVE IS YOURS: a proposal is its gap's raiser's to accept in its window, else the dispatch dockets it for the bench; a petition or a position the bench rules with `motion <subject> rule --id <id> --as <verdict> --reason \"...\"`. "+
				"Where it is not, the answer is not yours to give: record no verdict this sitting, and the plan readies the seat whose gavel it is. "+
				"A motion is answered before the debate moves on, so a PASS over an unanswered ask claims a settlement that did not happen",
				len(bs), strings.Join(named, ", "))
		},
		why: func(b Blocker) string {
			return fmt.Sprintf("%s: motion (%s) filed and never ruled — %s", b.Subject, b.Detail, planHold(b, "PASS is not permitted while it stands"))
		},
	},
	// AN UPHELD POSITION NAMING A LENS HOLDS THE PASS UNTIL THAT LENS HAS AUDITED ITS AREA (gblock,
	// 2026-10-30; positionheard.go): the whole report is delivered to the lens in a sitting opened
	// after the ruling. The owner is the lens, so the plan readies it; the subject is the position's id.
	{
		kind:    BlockerUpheldPosition,
		subject: SubjectMotion,
		gloss:   "an audit the bench named in upholding the chair's position, not yet had",
		item: func(b Blocker) string {
			return fmt.Sprintf("the bench upheld the chair's position %s and named %s's area: it owes an audit of it on the ruling's direction — %q — and has had the whole report delivered in no sitting since the ruling; PASS is refused until it has", b.Subject, ownerOr(b, "a lens"), b.Detail)
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, fmt.Sprintf("%s (%s, on %q)", b.Subject, ownerOr(b, "a lens"), b.Detail))
			}
			return fmt.Sprintf("%d position(s) the bench upheld name a lens whose audit of its area has not been had: %s. "+
				"The bench held that the PASS was rightly withheld and named the work the debate continues on; the lens is readied to audit its area on the ruling's direction, and a defect it finds enters the board as a gap. "+
				"PASS waits for that audit",
				len(bs), strings.Join(named, ", "))
		},
		why: func(b Blocker) string {
			return fmt.Sprintf("%s: the bench upheld the chair's position, naming %s to audit its area on %q — %s", b.Subject, ownerOr(b, "a lens"), b.Detail, planHold(b, "PASS is not permitted until it has"))
		},
	},
	// A LENS THAT HAS SAT OWES THE WHOLE REPORT TWICE: its first whole delivery, and its full re-read
	// at its next sitting after it (gblock 2026-11-13, F11). The record of every item of a delivery
	// handed into the lens's context is the read (report_delivery); the PASS waits on both, and the
	// debt readies the lens itself, at any head. Under a harness that cannot yet deliver report text
	// into a seat's context — Antigravity today — no delivery is recorded and the debt never clears.
	{
		kind:    BlockerWholeReportOwed,
		subject: SubjectSeat,
		gloss:   "a lens that has sat and has not had the whole report delivered to it twice — its first whole delivery and its full re-read",
		item: func(b Blocker) string {
			return fmt.Sprintf("lens %s owes %s: the whole report arrives on its work list at its next sitting — PASS is refused until all of it has been delivered", b.Subject, wholeOwedWhat(b))
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, fmt.Sprintf("%s (%s)", b.Subject, wholeOwedWhat(b)))
			}
			return fmt.Sprintf("%d lens(es) that have sat have not had the whole report delivered to them as owed: %s. "+
				"A lens is delivered the whole report at its first sitting and once more at its next, its full re-read; the tool records each delivery when its last item reaches the lens, and the lens is readied until it has both. "+
				"A lens on a harness whose hooks cannot yet deliver report text into its context — Antigravity today — records no delivery and holds the PASS for good",
				len(bs), strings.Join(named, ", "))
		},
	},
	// AN OPEN INQUIRY HOLDS THE PASS UNTIL BLUE RECORDS A FATE THAT SETTLES IT (ruled by gblock
	// 2026-11-01; inquirycheck.go). Its owner is blue-respond, which dispatch readies while any
	// inquiry is open; the plan's line names the latest fate's event, so a re-recorded `underway`
	// moves it, and a run that cannot settle its inquiries reaches its epoch limit and ends CEILING.
	{
		kind:    BlockerOpenInquiry,
		subject: SubjectInquiry,
		gloss:   "an inquiry still proposed or underway, with no fate that settles it",
		item: func(b Blocker) string {
			return openInquiryFact(b) + " — PASS is refused until blue records a fate that settles it: confirmed or refuted for an approach that ran, abandoned for one that gave no answer, declined or deferred with why"
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, fmt.Sprintf("%s (%s)", b.Subject, b.Detail))
			}
			return fmt.Sprintf("%d inquiry(ies) are still OPEN: %s. An open inquiry is a decision the report has not made, and a PASS would certify research the record says is unfinished. "+
				"Blue records a fate that settles each — confirmed or refuted for an approach that ran, abandoned for one that gave no answer, declined or deferred with why — and the logic lens then checks it. "+
				"PASS waits for those fates",
				len(bs), strings.Join(named, ", "))
		},
		why: func(b Blocker) string {
			return openInquiryFact(b) + " — " + planHold(b, "PASS is not permitted until blue records a fate that settles it")
		},
	},
	// A SETTLED INQUIRY HOLDS THE PASS UNTIL A CHECK STANDS ON IT (ruled by gblock 2026-11-01). Its
	// owner is the logic lens (inquiryOwner), which dispatch readies once per cause; a wanting inquiry
	// holds the PASS through its gap's material_gap row instead, and has no row here.
	{
		kind:    BlockerUncheckedInquiry,
		subject: SubjectInquiry,
		gloss:   "a settled inquiry with no check of its latest fate",
		item: func(b Blocker) string {
			return uncheckedInquiryFact(b) + " — PASS is refused until one does. " + uncheckedInquiryAct(b)
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, uncheckedInquiryFact(b))
			}
			return fmt.Sprintf("%d settled inquiry(ies) have no check of their latest fate:\n  %s\n"+
				"A settled inquiry is the report's account of research the run did or set aside, and nothing on the record has judged that account. "+
				"The logic lens judges each: `inquiry check --id <id> --reason \"...\"` where its fate stands as the report's account of it, or the gap about it where it is wanting. "+
				"A fate recorded again, or any gap minted about it, material or not, leaves its check stale. PASS waits for those checks",
				len(bs), strings.Join(named, "\n  "))
		},
		why: func(b Blocker) string {
			return uncheckedInquiryFact(b) + " — " + planHold(b, "PASS is not permitted until "+ownerOr(b, inquiryOwner)+" checks it")
		},
	},
	// A RECORD WITH NO QUESTION PART HOLDS THE PASS (ruled by gblock 2026-11-11, E; questionpart.go): a
	// run that never split its question has no account of whether it answered it. Its owner is
	// blue-respond, which dispatch readies while it stands; the frontier owes the split at e0.
	{
		kind:    BlockerQuestionUnsplit,
		subject: SubjectQuestionPart,
		gloss:   "a question with no question part on the record",
		item: func(b Blocker) string {
			return unsplitFact() + " — PASS is refused until blue's `question split` splits it"
		},
		refusal: func([]Blocker) string {
			return unsplitFact() + ". A PASS would certify an answer to a question the record never states the parts of, so nothing could say a part went unanswered. " +
				"Blue splits it with blue's `question split`, one part for each part of it a reader would ask answered, records each part's coverage, and the logic lens then checks each. PASS waits for that"
		},
		why: func(b Blocker) string {
			return unsplitFact() + " — " + planHold(b, "PASS is not permitted until blue splits it")
		},
	},
	// A QUESTION PART WITH NO COVERAGE HOLDS THE PASS UNTIL BLUE RECORDS ONE (questionpart.go). Its owner
	// is blue-respond, which dispatch readies while any part has none.
	{
		kind:    BlockerOpenPart,
		subject: SubjectQuestionPart,
		gloss:   "a question part with no coverage recorded",
		item: func(b Blocker) string {
			return openPartFact(b) + " — PASS is refused until blue records it: covered, not_obtained or excluded, with the reason"
		},
		refusal: func(bs []Blocker) string {
			return fmt.Sprintf("%d question part(s) have no coverage recorded: %s. A PASS would certify an answer without saying whether the report answers these parts of the question. "+
				"Blue records each one's coverage with blue's `question cover` — covered, not_obtained or excluded, with the reason — and the logic lens then checks it. A part not covered lets the PASS stand and derives QUALIFIED. "+
				"PASS waits for those records",
				len(bs), strings.Join(subjects(bs), ", "))
		},
		why: func(b Blocker) string {
			return openPartFact(b) + " — " + planHold(b, "PASS is not permitted until blue records its coverage")
		},
	},
	// A QUESTION PART WITH COVERAGE HOLDS THE PASS UNTIL A CHECK STANDS ON IT. Its owner is the logic lens
	// (questionPartOwner), which dispatch readies once per cause; a wanting part holds the PASS through
	// its gap's material_gap row instead, and has no row here.
	{
		kind:    BlockerUncheckedPart,
		subject: SubjectQuestionPart,
		gloss:   "a question part whose latest coverage no check stands on",
		item: func(b Blocker) string {
			return uncheckedPartFact(b) + " — PASS is refused until one does. " + uncheckedPartAct(b)
		},
		refusal: func(bs []Blocker) string {
			var named []string
			for _, b := range bs {
				named = append(named, uncheckedPartFact(b))
			}
			return fmt.Sprintf("%d question part(s) have no check of their latest coverage:\n  %s\n"+
				"A part's coverage is the record's account of whether the report answers that part of the question, and nothing on the record has judged that account. "+
				"The logic lens judges each, with the lens's `question check --id <id> --reason \"...\"` where its coverage stands, or the gap about it, class coverage_misstated, where it does not. "+
				"A coverage recorded again, or any gap minted about the part, leaves its check stale. PASS waits for those checks",
				len(bs), strings.Join(named, "\n  "))
		},
		why: func(b Blocker) string {
			return uncheckedPartFact(b) + " — " + planHold(b, "PASS is not permitted until "+ownerOr(b, questionPartOwner)+" checks it")
		},
	},
}

func kindOf(k BlockerKind) blockerKind {
	for _, r := range blockerKinds {
		if r.kind == k {
			return r
		}
	}
	panic("record: blocker kind " + string(k) + " has no row in blockerKinds")
}

// WorkItem is the chair's work-list sentence for the blocker.
func (b Blocker) WorkItem() string { return kindOf(b.Kind).item(b) }

// asItem is the blocker as a work-list item worded what: its kind, and the subject its row names.
func (b Blocker) asItem(what string, blocks bool) Item {
	return Item{What: what, Blocks: blocks, Kind: ItemKind(b.Kind), Subject: about(b.subjectKind(), b.Subject)}
}

// subjectKind is what kind of thing b's Subject names: its row's, except that a reading debt of a
// source a lens found names the sentence it was read against.
func (b Blocker) subjectKind() SubjectKind {
	if b.Kind == BlockerReadingDebt && !readingDebtCited(b) {
		return SubjectSentence
	}
	return kindOf(b.Kind).subject
}

// PassBlockerGlosses is each kind's help phrase, in table order — what `verdict --help` lists.
func PassBlockerGlosses() []string {
	out := make([]string, 0, len(blockerKinds))
	for _, r := range blockerKinds {
		out = append(out, r.gloss)
	}
	return out
}

// blockerGap is an open gap as the list reads it: the gap view's columns, off whichever reader
// the caller already holds (the work path's states, the plan's open gaps).
type blockerGap struct {
	id, minter string
	material   bool
	// latestRemandOwed is the gap's latest remand with no exchange since its ruling in which blue
	// acted on the gap (latestRemandOwed).
	latestRemandOwed bool
	// inquiry is the inquiry the gap is about, "" for a gap about anything else: an open material
	// one holds the inquiry wanting (inquiryJudgementsOf).
	inquiry string
}

// inquiryAbout is the inquiry a gap about kind and ref is about, "" where it is about anything else.
func inquiryAbout(kind, ref string) string {
	if kind != recordpb.Word(recordpb.AboutKind_ABOUT_KIND_INQUIRY) {
		return ""
	}
	return ref
}

func blockerGapsOfStates(gaps []WorkGapState) []blockerGap {
	var out []blockerGap
	for _, g := range gaps {
		if !g.Open {
			continue
		}
		out = append(out, blockerGap{id: g.ID, minter: g.MintedBy, material: g.Material, latestRemandOwed: g.latestRemandOwed,
			inquiry: inquiryAbout(g.AboutKind, g.AboutRef)})
	}
	return out
}

// blockerGapsOfOpen is the plan's open gaps as the list reads them, with owed the gaps whose latest
// remand's exchange is owed (remandsOwedOf) — nil where the reader asks only each gap's id and
// minter, as the lens fold does (lensOwesOf, owedBlockersOf).
func blockerGapsOfOpen(gaps []openGap, owed map[string]bool) []blockerGap {
	out := make([]blockerGap, 0, len(gaps))
	for _, g := range gaps {
		out = append(out, blockerGap{id: g.id, minter: g.minter, material: g.material, latestRemandOwed: owed[g.id], inquiry: g.inquiry})
	}
	return out
}

// passBlockersOf is THE answer to "what holds a PASS", off the stream, its row ids, the open gaps
// and the fresh-material set. The order is the kind table's, and within a kind the record's.
//
// TWO SETS OF ARMS. The stream alone answers eventBlockersOf's; the gap arms and the lens arms read
// the open gaps and the fresh-material set, which are SQL as it stands now.
func passBlockersOf(evs []*Event, ids []int64, win WindowIndex, sa sittingAnswers, gaps []blockerGap, fresh map[string]bool, found []locatedReading, parts []QuestionPartRow) []Blocker {
	var out []Blocker
	for _, g := range gaps {
		if g.material {
			out = append(out, Blocker{Kind: BlockerMaterialGap, Subject: g.id, Owner: g.minter})
		}
	}
	for _, g := range gaps {
		if !g.material && g.latestRemandOwed {
			out = append(out, Blocker{Kind: BlockerRemandOwed, Subject: g.id, Owner: g.minter})
		}
	}
	events := owedBlockersOf(evs, ids, win, sa, gaps, found, parts)
	out = append(out, events...)
	out = append(out, gradeMovementOf(evs, ids, win, openSet(gaps)).blockers()...)
	if lg := passLensGateOf(evs, ids, win, sa, fresh, lensOwesOf(evs, ids, win, sa, gaps, events), composedOwedOf(evs, ids, win, sa, gaps)); lg.cast && lg.head != 0 {
		for _, f := range lg.ready() {
			out = append(out, Blocker{Kind: BlockerLensReady, Subject: f.seat, Owner: f.seat, foldWhy: f.why})
		}
		for _, a := range lg.stale {
			out = append(out, Blocker{Kind: BlockerStaleArea, Subject: a.SeatID, Owner: chairSeat, Detail: fmt.Sprint(a.Pin)})
		}
	}
	slices.SortStableFunc(out, func(a, b Blocker) int { return kindRank(a.Kind) - kindRank(b.Kind) })
	return out
}

// kindRank is a kind's place in the table.
func kindRank(k BlockerKind) int {
	return slices.IndexFunc(blockerKinds, func(r blockerKind) bool { return r.kind == k })
}

// eventBlockersOf is the arms of the gate's list that the stream alone answers, in table order: a
// citation or computation with no check of the sentence the report carries, a standing failed check
// of one, a lens's reading debt, no ingested report, an unruled motion, an upheld position's audit not
// yet had. ids is evs's places, aligned with it; open is the gap view's open set on the same snapshot
// and found the located readings (locatedReadingsAt), which the debt arm reads.
//
// THE DEBT ARM IS HERE AND NOT IN passBlockersOf: lensOwesOf reads the events slice owedBlockersOf
// returns, and dispatch and the lens gate call owedBlockersOf directly — an arm appended in
// passBlockersOf would hold the PASS while retirement never saw it, and the lens would retire while
// it owes.
//
// THE STREAM'S ARMS ANSWER FOR THE STREAM THEY ARE HANDED; the two delivery arms — an upheld
// position's audit, a whole delivery owed — answer for the stored deliveries as they stand (sa), read
// beside the whole stream.
func eventBlockersOf(evs []*Event, ids []int64, win WindowIndex, sa sittingAnswers, open map[string]bool, found []locatedReading) []Blocker {
	var out []Blocker
	// ids IS evs's events.id, aligned with it — the place dispatchLedger and benchOccasionSittings read
	// sittings by, and the one a stored sitting is named by — so a blocker's `since` and the
	// sitting it is compared with are places in one sequence.
	for _, u := range uncheckedAnchors(evs, win) {
		out = append(out, Blocker{Kind: BlockerUnchecked, Subject: u.anchor, Owner: anchorOwnerOf(u.computation), Detail: u.sha, since: u.edit, placed: u.placed, lastCheck: u.lastCheck, rerun: u.rerun})
	}
	for _, f := range failedChecksOf(evs, win) {
		out = append(out, Blocker{Kind: BlockerFailedCheck, Subject: f.anchor, Owner: f.owner, Detail: f.sha, state: f.state, since: f.since, answeredBy: f.answeredBy, answeredAt: f.answeredAt, carriers: f.answers})
	}
	out = append(out, readingDebtsOf(evs, win, open, found)...)
	if castOfEvents(evs) != nil && reportHeadOf(evs, ids) == 0 {
		out = append(out, Blocker{Kind: BlockerNoReport})
	}
	out = append(out, docketedBlockers(evs, ids)...)
	out = append(out, unruledMotionBlockers(evs, ids, win)...)
	out = append(out, upheldPositionBlockers(evs, ids, win, sa)...)
	out = append(out, wholeReportOwedBlockers(evs, win, sa)...)
	return out
}

// docketedBlockers is the gate list's docketed arm: every standing docketing (docketingsAt), owned by
// the bench. ids is evs's places, aligned with it.
func docketedBlockers(evs []*Event, ids []int64) []Blocker {
	var out []Blocker
	for _, d := range docketingsAt(evs, ids) {
		if d.Standing() {
			out = append(out, Blocker{Kind: BlockerDocketed, Subject: d.GapID, Owner: benchSeat, Detail: d.ID, About: d.GapID,
				since: d.at, cause: recordpb.Word(d.Cause), basis: d.Basis})
		}
	}
	return out
}

// wholeReportOwedBlockers is the gate list's whole_report_owed arm: each cast lens that has opened a
// sitting and has had fewer than two complete deliveries in sittings it sat through, a delivery
// outside any sitting counting as sat through (sittingAnswers.had, hadDeliveriesSQL over
// report_delivery). Detail is "first" or "re-read".
func wholeReportOwedBlockers(evs []*Event, win WindowIndex, sa sittingAnswers) []Blocker {
	var out []Blocker
	for _, seat := range castOfEvents(evs) {
		if seatclass.RoleOfSeat(seat) != "lens" || win.LatestSittingOf(seat) == 0 || sa.had[seat] >= 2 {
			continue
		}
		detail := "first"
		if sa.had[seat] == 1 {
			detail = "re-read"
		}
		out = append(out, Blocker{Kind: BlockerWholeReportOwed, Subject: seat, Owner: seat, Detail: detail})
	}
	return out
}

// wholeOwedWhat is which whole delivery a whole_report_owed blocker is owed.
func wholeOwedWhat(b Blocker) string {
	if b.Detail == "re-read" {
		return "its full re-read, the whole report once more"
	}
	return "its first whole delivery of the report"
}

// unruledMotionBlockers is the gate list's unruled-motion arm: every motion with no ruling, owned by
// the seat whose gavel its subject is — but a proposal (a docket motion), which a docketing holding it
// puts on the docketed arm instead, and which in its window is its minter's to accept. A proposal a
// Close of its gap ended is answered by nobody and holds nothing (docketingsAt's rule). ids is evs's
// places, aligned with it.
func unruledMotionBlockers(evs []*Event, ids []int64, win WindowIndex) []Blocker {
	var out []Blocker
	held, ended := proposalStates(evs, ids, win)
	minters := mintersOf(evs)
	for _, m := range motionsAt(evs, ids, win) {
		if m == nil || m.Ruled() {
			continue
		}
		if m.Subject == "docket" {
			if held[m.ID] || ended[m.ID] {
				continue
			}
			out = append(out, Blocker{Kind: BlockerUnruledMotion, Subject: m.ID, Owner: minters[m.GapID],
				Detail: "docket, a proposal its raiser " + minters[m.GapID] + " may accept in its window", About: m.GapID,
				motionSubject: m.Subject, since: m.filed, act: m.Act})
			continue
		}
		g, err := gavelOf(m.Subject)
		if err != nil {
			// A SCHEMA DEFECT MUST NOT SILENTLY SHORTEN THE LIST. The motion still holds the gate,
			// owned by no seat, and the wording says what could not be resolved.
			g = gavel{phrase: m.Subject + ", and this binary cannot say who rules it: " + err.Error()}
		}
		out = append(out, Blocker{Kind: BlockerUnruledMotion, Subject: m.ID, Owner: g.seat, Detail: g.phrase, About: m.GapID,
			motionSubject: m.Subject, since: m.filed, act: m.Act})
	}
	return out
}

// BlockerKinds is every kind of the table, in its order.
func BlockerKinds() []BlockerKind {
	out := make([]BlockerKind, 0, len(blockerKinds))
	for _, r := range blockerKinds {
		out = append(out, r.kind)
	}
	return out
}

// PassBlockers is passBlockersOf over the run, read as the gate reads it — the stream, the fresh
// material gaps and the open gaps on one snapshot (readSnapshot), as the dispatch plan reads them, so
// the gate and the plan cannot disagree about a blocker over a write landing between two reads. The
// fold runs after the transaction closes.
func PassBlockers(run Run) ([]Blocker, error) {
	var r planReads
	absent := false
	if err := readSnapshot(run, func(q recordsql.Querier) error {
		if absent = noRecord(q); absent {
			return nil
		}
		var err error
		r, err = passBlockerReadsAt(q)
		return err
	}); err != nil || absent {
		return nil, err
	}
	return passBlockersOfReads(r), nil
}

// passBlockersAt is PassBlockers asked of q, the write path's transaction: the gate and the outcome
// read the blockers on the record their verdict lands on, so a mint or a motion another
// seat commits cannot fall between the blockers read and the verdict written.
func passBlockersAt(q recordsql.Querier) ([]Blocker, error) {
	if noRecord(q) {
		return nil, nil
	}
	r, err := passBlockerReadsAt(q)
	if err != nil {
		return nil, err
	}
	return passBlockersOfReads(r), nil
}

// passBlockerReadsAt is every answer the gate's list takes off the record: the stream, the fresh
// material gaps, the open gaps, the located readings, the question parts and the bench's remands.
func passBlockerReadsAt(q recordsql.Querier) (planReads, error) {
	var r planReads
	var err error
	if r.evs, r.win, err = eventsAt(q); err != nil {
		return r, err
	}
	if r.fresh, err = freshMaterialOf(q); err != nil {
		return r, err
	}
	if r.gaps, err = openGaps(q); err != nil {
		return r, err
	}
	if r.found, err = locatedReadingsAt(q, r.evs, r.win); err != nil {
		return r, err
	}
	if r.parts, err = questionPartsAt(q); err != nil {
		return r, err
	}
	if r.remands, err = remandRulingsOf(q); err != nil {
		return r, err
	}
	if r.failed, err = failedSittingsAt(q); err != nil {
		return r, err
	}
	r.sat, err = sittingAnswersAt(q, r.evs, r.win)
	return r, err
}

// passBlockersOfReads folds the gate's list from what passBlockerReadsAt read.
func passBlockersOfReads(r planReads) []Blocker {
	ids := r.win.IDs(r.evs)
	return passBlockersOf(r.evs, ids, r.win, r.sat, blockerGapsOfOpen(r.gaps, remandsOwedOf(r.evs, ids, r.win, r.remands, r.failed)), r.fresh, r.found, r.parts)
}

// requireNoBlockers is the verdict gate: the PASS is refused over every blocker.
//
// AN ACT JUDGEMENT (judgeAct; gblock, 2026-10-24): an archived verdict is carried as history. The
// archived b7 and b9 runs' PASSes stand over gaps their classes now make material, and the replay
// writes them as the chair issued them.
func requireNoBlockers(blockers []Blocker) error {
	if len(blockers) > 0 {
		return blockerRefusal(blockers)
	}
	return nil
}

// requireBenchMotionsRuled refuses the run's outcome while a docketing stands, or a proposal, or a
// motion whose gavel is the bench's stands unruled — every proposal is the bench's at the exit, where
// its register dockets it (L29). The terminal bench sitting exists to rule them, and it fires on the bench-owned
// blockers of the chair's last plan, which the record computes and capture holds to the record. A
// motion filed after that plan is on no plan, so the terminal sitting does not convene for it: this
// refusal is its backstop (#1202). Refused here, such a motion is loud at the one write path, and
// the bench recording the outcome holds the gavel, so it rules the motion and records the outcome
// after.
//
// A HALT IS EXEMPT. It is the bench's own decision to end the run, taken with the record in view;
// refusing it would force rulings after the bench has already stopped the run.
//
// AN ACT JUDGEMENT (judgeAct): an archived run's positions were argued to a bench that was never
// convened for them, and its outcome is what the run did. The migrated record holds the position
// unruled.
func requireBenchMotionsRuled(q recordsql.Querier) error {
	halted, err := recordHasAt(q, `SELECT 1 FROM "halt" LIMIT 1`)
	if err != nil || halted {
		return err
	}
	blockers, err := passBlockersAt(q)
	if err != nil {
		return err
	}
	var named []string
	for _, b := range blockers {
		switch {
		case b.Kind == BlockerDocketed:
			named = append(named, "docketing "+b.Detail+" on "+b.About)
		case b.Kind == BlockerUnruledMotion && (b.Owner == benchSeat || b.motionSubject == "docket"):
			named = append(named, "motion "+b.Subject+" ("+b.Detail+")")
		}
	}
	if len(named) == 0 {
		return nil
	}
	return fmt.Errorf("%d docketing(s) and motion(s) the bench answers stand unruled: %s. "+
		"The outcome is the run's last act, and a run that ends over an ask the bench never answered records a settlement that did not happen. "+
		"You hold the gavel: read each docketing with `inquest motions` and, the docket's first before the next, rule it with `motion docket rule --id <docketing>` and one answer from its pair — `--for-raiser | --for-author`, `--keep | --restore` at grade movement — or `--remand`; rule each petition or position with `motion <subject> rule --id <id> --as <verdict> --reason \"...\"` — then record the outcome",
		len(named), strings.Join(named, ", "))
}

// blockerRefusal words the holding blockers, every one, grouped by kind in table order with each
// kind's paragraph once. It is a Conflict: the verdict contradicts the board, and a caller reading
// the refusal envelope tells it from a tool failure by the code, not the sentence.
func blockerRefusal(holding []Blocker) error {
	head := "PASS refused — "
	var paras []string
	for _, r := range blockerKinds {
		var of []Blocker
		for _, b := range holding {
			if b.Kind == r.kind {
				of = append(of, b)
			}
		}
		if len(of) > 0 {
			paras = append(paras, r.refusal(of))
		}
	}
	if len(paras) == 1 {
		return feov.Errorf(feov.Conflict, "%s%s", head, paras[0])
	}
	for i := range paras {
		paras[i] = fmt.Sprintf("%d. %s", i+1, paras[i])
	}
	return feov.Errorf(feov.Conflict, "%s%d things hold it, in %d kinds, each with what clears it:\n\n%s", head, len(holding), len(paras), strings.Join(paras, "\n\n"))
}

// readingDebtCited reports whether a reading debt stands on a reading of a citation (its subject the
// citation) rather than of a source the lens found (its subject the sentence).
func readingDebtCited(b Blocker) bool { return anchor.Kind(b.Subject) == "citation" }

// readingDebtClass is the class a reading debt's lens owes a gap of: claim_contradicts_source on a
// `refutes`; citation_figure_misattribution on an `absent` of a citation; unsourced_claim, by any
// seat, on an `absent` of a source the lens found for an uncited sentence (F7 (a)).
func readingDebtClass(b Blocker) recordpb.GapClass {
	v := &recordpb.Verify{Outcome: b.outcome.Enum()}
	if readingDebtCited(b) {
		v.Anchor = &b.Subject
	}
	return obligedClass(v)
}

// readingDebtFact is the one sentence every wording of a reading debt states: whose reading, of what,
// at which event, and what it found.
func readingDebtFact(b Blocker) string {
	how := "finds the source against its sentence (`" + recordpb.Word(b.outcome) + "`)"
	if b.outcome == recordpb.SourceOutcome_SOURCE_OUTCOME_ABSENT {
		how = "finds the source silent on its sentence (`absent`)"
	}
	if readingDebtCited(b) {
		return fmt.Sprintf("lens %s's reading of citation %s at event %d %s", ownerOr(b, failedChecker), b.Subject, b.since, how)
	}
	if b.lost != 0 {
		to := "a sentence the report no longer carries in those words"
		if b.reworded != "" {
			to = fmt.Sprintf("%q", b.reworded)
		}
		return fmt.Sprintf("lens %s's reading of %s at event %d read it against %q and %s, and the edit at event %d changed that sentence to %s", ownerOr(b, failedChecker), b.Detail, b.since, b.Subject, how, b.lost, to)
	}
	if b.reworded != "" {
		return fmt.Sprintf("lens %s's reading of %s at event %d read it against %q and %s, and an edit of a phrase inside it changed that sentence to %q", ownerOr(b, failedChecker), b.Detail, b.since, b.Subject, how, b.reworded)
	}
	if b.unlocated {
		return fmt.Sprintf("lens %s's reading of %s at event %d read it against %q and %s, and the report no longer holds that sentence once", ownerOr(b, failedChecker), b.Detail, b.since, b.Subject, how)
	}
	return fmt.Sprintf("lens %s's reading of %s at event %d %s %q", ownerOr(b, failedChecker), b.Detail, b.since, how, b.Subject)
}

// readingDebtClears is what clears a reading debt, stated by every wording of it: the lens's gap of
// the class on its reading, or its re-read of the subject — the sentence as it now stands for a lost
// quote whose sentence is known, the same url against any sentence where it is not; for a found
// source read silent on an uncited sentence, any seat's unsourced_claim gap or blue's cite of the
// sentence as well; and blue's act that ends it — an edit of a cited sentence or a retire of its citation, and of a sentence a
// found source was read against only an edit that removes it or applies the raiser's text verbatim
// (the estoppel discharge), as the lens's constitution and the help state it.
func readingDebtClears(b Blocker) string {
	who := ownerOr(b, failedChecker)
	class := recordpb.Word(readingDebtClass(b))
	switch {
	case readingDebtCited(b):
		return fmt.Sprintf("%s clears it by minting that gap about the citation on this reading, graded as it judges, or by reading the work again at its next sitting and finding the sentence backed; blue's edit of the sentence or retire of the citation ends it", who)
	case b.lost != 0 || b.reworded != "":
		return fmt.Sprintf("%s clears it by reading a source against the sentence as it now stands, or by minting a %s gap on a reading of it; blue's edit that removes the sentence, or applies the raiser's text verbatim, ends it", who, class)
	case b.unlocated:
		return fmt.Sprintf("%s clears it by reading %s again against a sentence the report holds; a reading there that finds against owes its %s gap on that sentence", who, b.Detail, class)
	case readingDebtClass(b) == recordpb.GapClass_GAP_CLASS_UNSOURCED_CLAIM:
		return fmt.Sprintf("%s clears it by minting that gap quoting the sentence, as any seat may, or by reading another source for the sentence; blue's cite of the sentence, or edit that removes it, ends it", who)
	}
	return fmt.Sprintf("%s clears it by minting that gap quoting the sentence on this reading, graded as it judges, or by reading a source for the sentence again; blue's edit that removes the sentence, or applies the raiser's text verbatim, ends it", who)
}
