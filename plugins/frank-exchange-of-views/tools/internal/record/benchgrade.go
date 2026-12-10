package record

import (
	"fmt"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// A RULING ON A GRADE LOCKS THE AXES IT DECIDED (gblock 2026-10-30; #1695 L35′, "A ruling re-locks",
// 2026-11-21).
//
// A docket ruling decides a gap's grades where its question is a grade: a regrade proposal's ruling,
// either side, decides the axes the proposal names, and a grade-movement docketing's ruling — --keep or
// --restore — every axis the window moved. The ruling locks each axis it decided at the grade its
// transaction leaves: the stored or the restored grade where the tool wrote the bench's regrade before
// it, the grade standing where it wrote none. The bench writes no grade of its own; its regrade is the
// tool's, in a ruling's transaction, and sets no lock of its own — benchSetAxesOf folds the regrade and
// the ruling after it as one step. While an axis is locked:
//
//   - a lens's regrade that MOVES it is refused; one that keeps it is the lens saying its gap stands,
//     and is admitted;
//   - a later ruling's application that moves it is refused (requireAxesUndecided).
//
// No move lifts a lock. The lock ends with the
// ruling's tombstone (gblock 2026-11-21, "Ends with the tombstone"): the Tombstone row that ends the
// ruled gap's RULING tombstone — blue's reword of its sentence, or whatever act the rule says ends it
// (tombstone.go) — ends the lock of every axis a ruling on that gap decided. The fold reads the rows the write path wrote; it keeps no end list of its own.

// gradeAxes is the four axes in the order the folds below index them.
var gradeAxes = [4]recordpb.GradeDimension{
	recordpb.GradeDimension_GRADE_DIMENSION_SEVERITY,
	recordpb.GradeDimension_GRADE_DIMENSION_LIKELIHOOD,
	recordpb.GradeDimension_GRADE_DIMENSION_IMPACT,
	recordpb.GradeDimension_GRADE_DIMENSION_COMPLEXITY,
}

// regradeAxes is r's grades in gradeAxes' order, nil where it names none.
func regradeAxes(r *recordpb.Regrade) [4]*recordpb.Grade {
	return [4]*recordpb.Grade{r.Severity, r.Likelihood, r.Impact, r.ComplexityCost}
}

// regradeResultAxes is the grades r stored as the gap's once it stands, in gradeAxes' order; the
// zero where the gap is graded on no such axis.
func regradeResultAxes(r *recordpb.Regrade) [4]recordpb.Grade {
	return [4]recordpb.Grade{r.GetResultSeverity(), r.GetResultLikelihood(), r.GetResultImpact(), r.GetResultComplexityCost()}
}

// mintAxes is m's grades in gradeAxes' order.
func mintAxes(m *recordpb.Mint) [4]recordpb.Grade {
	return [4]recordpb.Grade{m.GetSeverity(), m.GetLikelihood(), m.GetImpact(), m.GetComplexityCost()}
}

// axisGrade is where one axis of one gap stands: its grade, and — where a ruling locked it — the place
// of the ruling that locked it.
type axisGrade struct {
	grade recordpb.Grade
	// benchAt is the place of the ruling that locked the axis, 0 while it is unlocked.
	benchAt int64
	// ruled is the docketing whose ruling decided the axis, "" while no ruling's tombstone holds it: a
	// later ruling's application moves no such axis (requireUndecided). A ruling on a gap about this one
	// decides the axes its applied statement names, and locks none of them to the gap's minter, whose
	// regrade ends that ruling's tombstone.
	ruled string
}

// benchSetAxesOf folds evs into every gap's four axes. ids is evs's places, aligned with it.
func benchSetAxesOf(evs []*Event, ids []int64) map[string][4]axisGrade {
	out := map[string][4]axisGrade{}
	// THE AXES A RULING DECIDES. A grade-movement docketing's ruling decides every axis the window
	// moved — a party's regrade that moved it since the axis's last ruling (gradeMovementOf's window,
	// TestTheLockedAxesAreTheWindowsMovedAxes holds the two level); a regrade proposal's ruling the
	// axes the proposal names.
	moved := map[string][4]bool{}
	named := map[string][4]bool{} // a regrade proposal's motion id -> the axes it names
	type docketed struct {
		gap, motion string
		cause       recordpb.DocketingCause
	}
	docketings := map[string]docketed{}
	applied := map[string]*recordpb.Regrade{} // a docketed gap -> the bench's regrade of the gap it is about, applying its statement
	rulingsOn := map[string]map[int64]bool{}  // a gap -> the places of the grade rulings on it that locked an axis
	for i, e := range evs {
		switch b := mustBody(e).(type) {
		case *recordpb.Mint:
			if _, seen := out[b.GetGapId()]; seen {
				continue
			}
			var cur [4]axisGrade
			for k, g := range mintAxes(b) {
				cur[k].grade = g
			}
			out[b.GetGapId()] = cur
		case *recordpb.Motion:
			if r := b.GetRegrade(); r != nil {
				var n [4]bool
				for k, g := range regradeAxes(r) {
					n[k] = g != nil
				}
				named[b.GetMotionId()] = n
			}
		case *recordpb.Docketing:
			docketings[b.GetDocketingId()] = docketed{gap: b.GetGapId(), motion: b.GetMotionId(), cause: b.GetCause()}
		case *recordpb.Regrade:
			g := b.GetGapId()
			cur := out[g]
			bench := seatclass.RoleOfSeat(e.GetSeatId()) == "bench"
			if bench && b.GetAnswers() != "" {
				applied[b.GetAnswers()] = b
			}
			// THE GRADES ARE THE ONES THE REGRADE STORED (recordsql.stampRegradeResult, the one
			// statement of the overlay); this fold re-derives none. An axis whose stored grade differs
			// from the one before is an axis this regrade moved. The bench's regrade is a ruling's
			// statement, and the ruling after it locks; a party's move is movement in the window, and on
			// a locked axis — which the write refuses — leaves it unlocked.
			m := moved[g]
			for k, now := range regradeResultAxes(b) {
				if now == cur[k].grade {
					continue
				}
				cur[k].grade = now
				if !bench {
					cur[k].benchAt = 0
					m[k] = k < 3
				}
			}
			moved[g] = m
			out[g] = cur
		case *recordpb.MotionRule:
			r := b.GetDocket()
			k, ok := docketings[r.GetDocketingId()]
			if r == nil || !ok || r.GetDisposition() == recordpb.Disposition_DISPOSITION_REMANDED {
				continue
			}
			if rg := applied[k.gap]; rg != nil {
				delete(applied, k.gap)
				under := out[rg.GetGapId()]
				for ax, g := range regradeAxes(rg) {
					if g != nil {
						under[ax].ruled = r.GetDocketingId()
					}
				}
				out[rg.GetGapId()] = under
			}
			var decided [4]bool
			switch {
			case k.cause == recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT:
				decided = moved[k.gap]
			case k.motion != "":
				decided = named[k.motion]
			}
			cur := out[k.gap]
			m := moved[k.gap]
			for ax, d := range decided {
				if d {
					cur[ax].benchAt, cur[ax].ruled = ids[i], r.GetDocketingId()
					m[ax] = false
					if rulingsOn[k.gap] == nil {
						rulingsOn[k.gap] = map[int64]bool{}
					}
					rulingsOn[k.gap][ids[i]] = true
				}
			}
			moved[k.gap] = m
			out[k.gap] = cur
		case *recordpb.Tombstone:
			// THE RULING'S TOMBSTONE ENDS, AND EVERY LOCK A RULING ON ITS GAP SET ENDS WITH IT.
			if !b.GetEnds() || b.GetKind() != recordpb.TombstoneKind_TOMBSTONE_KIND_RULING {
				continue
			}
			for g, axes := range out {
				for ax := range axes {
					if axes[ax].ruled != "" && docketings[axes[ax].ruled].gap == b.GetGapId() {
						axes[ax].ruled = ""
					}
				}
				out[g] = axes
			}
			if len(rulingsOn[b.GetGapId()]) == 0 {
				continue
			}
			ended := rulingsOn[b.GetGapId()]
			delete(rulingsOn, b.GetGapId())
			axes := out[b.GetGapId()]
			for k := range axes {
				if ended[axes[k].benchAt] {
					axes[k].benchAt = 0
				}
			}
			out[b.GetGapId()] = axes
		}
	}
	return out
}

// benchSetAxesAt is benchSetAxesOf over the record q's write is landing on.
func benchSetAxesAt(w writeView) (map[string][4]axisGrade, error) {
	evs, win, err := eventsAt(w.q)
	if err != nil {
		return nil, err
	}
	return benchSetAxesOf(evs, win.IDs(evs)), nil
}

// benchLockWords is the refusal's account of one locked axis.
func benchLockWords(gap string, k int, ax axisGrade) string {
	return fmt.Sprintf("gap %s's %s is %s, which the bench's ruling at event %d decided", gap, recordpb.Word(gradeAxes[k]), recordpb.Word(ax.grade), ax.benchAt)
}

// requireRegradeWithinBenchLock is the regrade arm of the lock. A lens's regrade may move no axis a
// ruling holds locked. The bench's regrade is a ruling's statement, written by the tool before the
// ruling: it needs a docketing standing on the gap, unruled, must move an axis, and moves none that an
// earlier ruling decided while that ruling's tombstone stands (requireAxesUndecided).
func requireRegradeWithinBenchLock(w writeView, seatID string, r *recordpb.Regrade) error {
	if r.GetGapId() == "" {
		return nil
	}
	axes, err := benchSetAxesAt(w)
	if err != nil {
		return err
	}
	cur := axes[r.GetGapId()]
	if seatclass.RoleOfSeat(seatID) == "bench" {
		// THE BENCH'S REGRADE OF A GAP ABOUT WHICH ANOTHER GAP IS DOCKETED is that docketing's for-raiser
		// application: it stands in the docketed gap's ruling transaction.
		ruled := r.GetGapId()
		if a := r.GetAnswers(); a != "" {
			ruled = a
		}
		docketing, _, err := standingOnGap(w.q, ruled)
		if err != nil {
			return err
		}
		if docketing == "" {
			return feov.Errorf(feov.Conflict,
				"no docketing on gap %s stands unruled: the bench's regrade is the statement a ruling applies, written in that ruling's transaction. Nothing was recorded", ruled)
		}
		for k, g := range regradeAxes(r) {
			if g != nil && *g != cur[k].grade {
				return requireAxesUndecided(r, cur)
			}
		}
		return feov.Errorf(feov.Validation,
			"this regrade moves no axis of gap %s: the grades it states are the ones the gap holds, so no ruling applies it — the bench answers for the other side. Nothing was recorded", r.GetGapId())
	}
	for k, g := range regradeAxes(r) {
		if g == nil || *g == cur[k].grade || cur[k].benchAt == 0 {
			continue
		}
		return feov.Errorf(feov.Conflict,
			"%s, and a ruled grade is not moved back. A regrade that keeps it — naming it at %s, or naming no grade — is yours to file. Nothing was recorded",
			benchLockWords(r.GetGapId(), k, cur[k]), recordpb.Word(cur[k].grade))
	}
	return nil
}

// requireAxesUndecided refuses a later application that moves an axis an earlier ruling decided, while
// that ruling's tombstone stands (plans/findings-fold.md §III.B4): a ruling is overturned by no later one,
// and the side whose statement would overturn it loses.
func requireAxesUndecided(r *recordpb.Regrade, cur [4]axisGrade) error {
	for k, g := range regradeAxes(r) {
		if g == nil || *g == cur[k].grade || cur[k].ruled == "" {
			continue
		}
		return feov.Errorf(feov.Conflict,
			"gap %s's %s is %s, which the bench's ruling on docketing %s decided, and no later statement moves it while that ruling's tombstone stands. %s",
			r.GetGapId(), recordpb.Word(gradeAxes[k]), recordpb.Word(cur[k].grade), cur[k].ruled, decidedRoads)
	}
	return nil
}

// decidedRoads is what a statement an earlier ruling decides against leaves each writer of it.
const decidedRoads = "The bench answers for the other side, or remands where both parties sit after; a raiser's closing states what no ruling decided, or --no-text. Nothing was recorded"

// wordingFields is an amend's four wording fields, by the flag that states each.
var wordingFields = [4]string{"problem", "required fix", "acceptance check", "prescription"}

func amendFields(a *recordpb.Amend) [4]*string {
	return [4]*string{a.Problem, a.RequiredFix, a.AcceptanceCheck, a.FixNew}
}

// requireWordingUndecided is requireAxesUndecided for a gap's wording: an amend applying a later ruling
// changes no field an earlier ruling's amend wrote, while that ruling's tombstone stands. Two gaps on one
// gap, of different classes, reach it in either order; the minter's next amend of the gap ends the earlier
// ruling's tombstone, and the hold with it.
func requireWordingUndecided(q recordsql.Querier, a *recordpb.Amend) error {
	evs, _, err := eventsAt(q)
	if err != nil {
		return err
	}
	var cur, ruled [4]string // the gap's wording, and the docketing whose ruling wrote each field
	var applied *recordpb.Amend
	docketed := map[string]string{} // a docketing -> its gap
	for _, e := range evs {
		switch b := mustBody(e).(type) {
		case *recordpb.Mint:
			if b.GetGapId() == a.GetGapId() {
				cur = [4]string{b.GetProblem(), b.GetRequiredFix(), b.GetAcceptanceCheck(), b.GetFixNew()}
			}
		case *recordpb.Docketing:
			docketed[b.GetDocketingId()] = b.GetGapId()
		case *recordpb.Amend:
			if b.GetGapId() != a.GetGapId() {
				continue
			}
			for k, w := range amendFields(b) {
				if w != nil {
					cur[k] = *w
				}
			}
			if seatclass.RoleOfSeat(e.GetSeatId()) == "bench" {
				applied = b
			}
		case *recordpb.MotionRule:
			d := b.GetDocket().GetDocketingId()
			if d == "" || applied == nil || docketed[d] != applied.GetAnswers() {
				continue
			}
			for k, w := range amendFields(applied) {
				if w != nil {
					ruled[k] = d
				}
			}
			applied = nil
		case *recordpb.Tombstone:
			if !b.GetEnds() || b.GetKind() != recordpb.TombstoneKind_TOMBSTONE_KIND_RULING {
				continue
			}
			for k := range ruled {
				if ruled[k] != "" && docketed[ruled[k]] == b.GetGapId() {
					ruled[k] = ""
				}
			}
		}
	}
	for k, w := range amendFields(a) {
		if w == nil || *w == cur[k] || ruled[k] == "" {
			continue
		}
		return feov.Errorf(feov.Conflict,
			"gap %s's %s is the wording the bench's ruling on docketing %s wrote, and no later statement changes it while that ruling's tombstone stands. %s",
			a.GetGapId(), wordingFields[k], ruled[k], decidedRoads)
	}
	return nil
}

// requireBenchAmendRuled holds the bench's amend to a docketing standing on the gap it answers: it is
// that docketing's for-raiser application and nothing else's, as the bench's regrade is.
func requireBenchAmendRuled(q recordsql.Querier, a *recordpb.Amend) error {
	docketing := ""
	if g := a.GetAnswers(); g != "" {
		var err error
		if docketing, _, err = standingOnGap(q, g); err != nil {
			return err
		}
	}
	if docketing == "" {
		return feov.Errorf(feov.Conflict,
			"the bench's amend of gap %s answers no gap a docketing stands on unruled: it is the statement a ruling applies, written in that ruling's transaction. Nothing was recorded", a.GetGapId())
	}
	return requireWordingUndecided(q, a)
}

// requireBenchAppliesToOpen refuses the bench's amend or regrade of a closed gap, in a ruling's terms: the
// bench names a docketing, and the gap its ruling would apply a statement to has closed.
func requireBenchAppliesToOpen(q recordsql.Querier, seatID, gapID string) error {
	if seatclass.RoleOfSeat(seatID) != "bench" {
		return nil
	}
	closed, err := gapState(q, gapID)
	if err != nil || !closed {
		return err
	}
	return feov.Errorf(feov.Conflict,
		"gap %s is already CLOSED, so the statement this ruling would apply to it has nothing left to change, and the raiser's side cannot win: rule the docketing --for-author. Nothing was recorded", gapID)
}

// requireRulingBeside refuses a transaction in which the bench's amend of a gap, or its regrade, answers a
// gap about it whose docketing the transaction leaves unruled: the bench acts on a gap only as a ruling's
// application. Each such act found its docketing standing at its own write (requireBenchAmendRuled,
// requireRegradeWithinBenchLock), so one standing once every act is on the record has no ruling beside it.
func requireRulingBeside(q recordsql.Querier, seatID string, acts []Act) error {
	if seatclass.RoleOfSeat(seatID) != "bench" {
		return nil
	}
	for _, a := range acts {
		switch a.Body.(type) {
		case *recordpb.Amend, *recordpb.Regrade:
		default:
			continue
		}
		g := gapAnswers(a.Body)
		if g == "" {
			continue
		}
		docketing, _, err := standingOnGap(q, g)
		if err != nil {
			return err
		}
		if docketing != "" {
			return feov.Errorf(feov.Conflict,
				"the bench's act answering gap %s stands in no ruling's transaction: the bench writes a gap's wording or grades only as the statement its ruling applies, and docketing %s is unruled. Nothing was recorded", g, docketing)
		}
	}
	return nil
}

// requireNoRegradeResult refuses a regrade that arrives with result grades. The insert stamps them
// from the gap's grades and the axes the regrade names (recordsql.stampRegradeResult); a writer that
// could set them could give a gap any grade without naming the axis it moved.
// requireNoAmendResult refuses an amend that arrives with the wording the write stamps
// (recordsql.stampAmendResult): the result is the gap's wording once the amend stands, never a seat's.
func requireNoAmendResult(a *recordpb.Amend) error {
	if recordsql.HasAmendResult(a) {
		return fmt.Errorf("an amend's resulting wording is stamped by the tool from the gap's wording and the fields the amend names, never supplied by a seat — amend without it")
	}
	return nil
}

func requireNoRegradeResult(r *recordpb.Regrade) error {
	if recordsql.HasRegradeResult(r) {
		return fmt.Errorf("a regrade's result grades are stamped by the tool from the gap's grades and the axes the regrade names, never supplied by a seat — regrade without them")
	}
	return nil
}
