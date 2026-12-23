package record

import (
	"fmt"
	"slices"
	"sort"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// LENS READINESS AND RETIREMENT (plans/feov-lens-bar.md III.5).
//
// A LENS WITH NO GAP ENGAGED IS READY WHEN THE REPORT HEAD HAS MOVED SINCE ITS LAST SITTING, AND NOT
// OTHERWISE. A second look at an unchanged report finds what the first did: across the archived
// runs, the lenses readied at the head they had last sat at minted nothing and checked nothing,
// and four in five recorded no act at all. A lens that has never sat is ready for its first look.
// The gaps a lens is engaged on and a check of its that failed ready it on their own grounds
// (foldPlan), whatever the head.
//
// A lens that keeps finding nothing stops being asked: b5's chair readied the voice lens alone
// eleven times as the head moved. So a lens RETIRES at its third sitting in a row that mints no
// fresh material, closes no gap, records no reading and checks no computation or inquiry, and a head
// move outside its own area does not ready a retired lens.
//
// A CHANGE IN ITS OWN AREA READIES IT AGAIN, RETIRED OR NOT (gblock, 2026-11-14): the lens owes the
// change until it is delivered (areaDebtsOf), and a lens that owes is not retired. The logic lens's
// area is the whole report, so every head move readies it. A change outside a retired lens's area
// leaves the area stale, and the chair bears it (staleAreasOf).
//
// A LENS THAT OWES IS NOT RETIRED. A lens's barren sittings can end with work still on its list that no
// other seat may do: universe-m23's voice lens retired with its gap open and
// answered by blue, and nobody was readied to close it; a computation lens with nothing to judge for three
// sittings retired, and every computation recorded after shipped "not judged". What a lens owes is each item its
// work list names as its own to clear that is still undone (lensOwesOf) — on a gap it minted, what is
// new since it last sat; a blocker whose owner it is; a citation it owns that nobody has verified, or
// a computation it owns that nobody has judged; a change in its own area, or one the chair bore
// re_ready for it, that no delivery has brought it — and
// while it owes any of it, the head readies it as it readies an unretired lens. That is the bound: it
// sits at most once per head move its delivery completes at, and the head moves only by blue's edits,
// which the gaps' limits and the run's epoch limit bound — no act of a lens or of the chair moves it,
// so after blue's last edit each lens is delivered the report once and the run can end. What is new on
// a gap is owed only until its next sitting, so past its
// limit it costs at most one sitting per head move that finds it unsat-on; an item it never
// discharges keeps it ready only when the report has changed.
//
//   - A SITTING is the first opening after a dispatch naming the lens (sittingFor) — the hook's
//     bracket, or a register no bracket preceded — including the sittings it is engaged for on its
//     own gaps.
//   - ITS PIN IS THE HEAD OF ITS LATEST COMPLETE DELIVERY (reportread.go): the head of the latest
//     report read the tool recorded in a sitting it sat through, a delivery outside any sitting
//     counting as sat through. Opening a sitting is not auditing
//     the report, and the dispatch's own pin is the head the chair asked it to audit, not one it was
//     given: a lens whose sitting at the head ended without its delivery complete is still behind
//     the head, and ready at it, until a delivery completes or it retires.
//   - IT COUNTS WHEN THE LENS SAT THROUGH IT (satThrough). A sitting stopped at the per-sitting call
//     limit, or one that never closed, is neither sat nor barren: a delivery in it moves no pin, and
//     it adds nothing to the count.
//   - A mint belongs to the sitting whose opening most recently precedes it.
//   - A sitting is PRODUCTIVE when it minted a gap that is material NOW — a re-raise of a defect
//     whose gap closed is a mint like any other; an amend mints nothing and counts nothing — or
//     recorded a close, a verify, a reproduce or an inquiry check. A productive sitting returns
//     the count to zero, a retired lens's included.
//
// Nothing is ready before a report is ingested.

// retiresAfter is how many barren sittings in a row — no fresh material mint, close, reading, computation
// check or inquiry check — retire a lens.
const retiresAfter = 3

// lensFold is one cast lens, folded.
type lensFold struct {
	seat     string
	barren   int      // trailing barren sittings: no fresh material mint, close, reading or check
	sittings int      // sittings it sat through
	pin      int64    // its pin (PinAt): the head of its latest complete delivery; 0 when it has none
	owes     []string // what it owes (lensOwesOf), each named
	composed []string // the composed sources it has not had (composedOwedOf), each named: owes holds them too
	whole    string   // the whole delivery it is owed (wholeOwedWhat), "" when it has both
	ready    bool
	why      string
}

// retired is a lens whose last retiresAfter sittings were barren and that owes nothing.
func (f lensFold) retired() bool { return f.barren >= retiresAfter && len(f.owes) == 0 }

// retiresWhy is the fold's clause on an unretired lens's retirement, in the terms that hold it: a
// lens past its barren limit is unretired only by what it owes, and the clause names each item; one
// below it retires at the limit, provided it then owes nothing.
func (f lensFold) retiresWhy() string {
	switch {
	case f.barren >= retiresAfter:
		return "it does not retire while it owes " + strings.Join(f.owes, ", ")
	case len(f.owes) > 0:
		return fmt.Sprintf("it retires at %d owing nothing, and it owes %s", retiresAfter, strings.Join(f.owes, ", "))
	}
	return fmt.Sprintf("it retires at %d", retiresAfter)
}

// readiness is whether the folded lens is ready at the report head, and its reason. short is
// unsatSitting's clause on the sitting of its latest dispatch, or "" when it sat through that one.
func (f lensFold) readiness(head int64, short string) (bool, string) {
	switch {
	case head == 0:
		return false, fmt.Sprintf("%s: not ready, no report has been ingested", f.seat)
	case f.retired():
		return false, fmt.Sprintf("%s: retired (pin %d) — its last %d sittings minted no fresh material, closed nothing, recorded no reading and checked no computation or inquiry; not ready", f.seat, f.pin, f.barren)
	case f.sittings == 0 && short != "":
		return true, fmt.Sprintf("%s: has sat through no sitting — %s — audits the report at head %d", f.seat, short, head)
	case f.sittings == 0:
		return true, fmt.Sprintf("%s: never sat — audits the report at head %d", f.seat, head)
	case head > f.pin:
		why := fmt.Sprintf("%s: %s, behind head %d — audits the report (%d sitting(s) in a row with no fresh material mint, close, reading, computation check or inquiry check; %s)", f.seat, servedClause(f.pin), head, f.barren, f.retiresWhy())
		if short != "" {
			why += "; " + short
		}
		return true, why
	// A COMPOSED SOURCE READIES THE VOICE LENS AT AN UNMOVED HEAD (composedsource.go): an inquiry's fate
	// and a gap's mint move no report head, so the pin alone would never send it to their text.
	case len(f.composed) > 0:
		why := fmt.Sprintf("%s: %s, at the head — audits the text the tool composes from the record that changed since the last sitting it sat through: %s",
			f.seat, servedClause(f.pin), strings.Join(f.composed, ", "))
		if short != "" {
			why += "; " + short
		}
		return true, why
	}
	// A WHOLE DELIVERY OWED READIES THE LENS AT THIS HEAD (its whole_report_owed blocker, which the plan
	// engages it on), so the pin line names that debt, not a head move it does not wait for.
	when := "ready when the head moves"
	if f.whole != "" {
		when = "it owes " + f.whole + ", which readies it at this head"
	}
	if f.barren >= retiresAfter {
		return false, fmt.Sprintf("%s: its delivery is at the head (pin %d) — %s; %s", f.seat, f.pin, when, f.retiresWhy())
	}
	return false, fmt.Sprintf("%s: its delivery is at the head (pin %d) — %s", f.seat, f.pin, when)
}

// servedClause is the fold's account of a lens's pin: the head of its latest complete delivery of
// report text in a sitting it sat through — a delivery outside any sitting counts as sat through —
// or that it has had none.
func servedClause(pin int64) string {
	if pin == 0 {
		return "no sitting it sat through holds a complete delivery of report text"
	}
	return fmt.Sprintf("its latest complete delivery of report text was cut at its pin %d", pin)
}

// unsatSitting is the clause on a sitting the lens did not sit through: the place it opened at and
// satThrough's reason.
func unsatSitting(opened int64, reason string) string {
	return fmt.Sprintf("its sitting opened at %d %s, so it counts neither as sat nor toward retirement", opened, reason)
}

// owedBlocker is a blocker the lens owns, as lensOwesOf names it among the lens's debts.
func owedBlocker(b Blocker) string { return string(b.Kind) + " " + b.Subject }

// lensOwesOf is what each lens owes, by seat, each named: an item its work list names as its own to
// clear that is still undone. Each name is that item's alone — a remand and a motion by their own
// ids, since one gap may hold several — so a clause listing two items never reads as one listed twice.
//
//   - ON A GAP IT MINTED, WHAT IS NEW SINCE IT LAST SAT (gblock, 2026-10-18): blue's answer to the gap
//     (blueAnswersOf), a reaching removal of it, by a retire or a cut (WindowIndex.Reaches), the bench's
//     remand of it — each owed until the lens
//     sits through a sitting opened after it arrived (satThrough), whether or not that sitting acts
//     on it. A sitting that never closed does not end the debt. A gap it holds with
//     nothing new on it owes nothing: every act a lens has on its own gap waits on another seat's act,
//     or is a judgement it could make at mint, so a later sitting with nothing new gives it nothing to
//     act on. universe-m28's architecture and voice lenses held their own gaps that are not material,
//     which ready nobody and which blue never answers, and sat after every edit to the epoch limit.
//   - A blocker on the stream whose owner it is (events is eventBlockersOf): a citation or
//     computation it owns with no check of the sentence the report carries, a check of its that read
//     nothing or judged a computation unsound and that no gap of its carries yet, a reading of its
//     that finds a source against its sentence with no gap of that class standing on it (the reading
//     debt, readingDebtsOf).
//   - FOR THE VOICE LENS, A COMPOSED SOURCE IT HAS NOT HAD (composedOwedOf): an inquiry's latest fate
//     and an open gap's mint, whose text a section the tool composes prints — each owed until it sits
//     through a sitting opened after the record, which readies it (lensFold.readiness).
//   - A CHANGE TO THE REPORT IN ITS OWN AREA, OR ONE THE CHAIR BORE re_ready FOR IT (areaDebtsOf) —
//     owed until a complete delivery brings it, never by a sitting alone.
//
// The work list keeps offering an item after the lens has sat on it; only the debt ends there.
func lensOwesOf(evs []*Event, ids []int64, win WindowIndex, sa sittingAnswers, gaps []blockerGap, events []Blocker) map[string][]string {
	out := map[string][]string{}
	_, openings := dispatchLedger(evs, ids, win)
	ends := satThroughOf(sa.unsat, openings)
	minted := map[string]string{}
	for _, g := range gaps {
		minted[g.id] = g.minter
	}
	// owe names item for lens while it has sat through no sitting that opened since at.
	owe := func(lens string, at int64, item string) {
		if _, sat := firstAfter(ends.through[lens], at); lens != "" && !sat {
			out[lens] = append(out[lens], item)
		}
	}
	for _, n := range gapNewsOf(evs, ids, win, gaps) {
		owe(minted[n.gap], n.at, n.item)
	}
	for _, b := range events {
		// AN UNREAD OR UNSOUND CHECK OF ITS IS OWED UNTIL ITS GAP IS MINTED: from then the gap carries
		// it to blue, and what clears the blocker is blue's remedy, which the lens cannot make. A
		// reading debt is owed while it stands — the debt IS the owing (Blocker.owed).
		if b.Kind == BlockerFailedCheck && !b.owed() {
			continue
		}
		if b.Owner != "" {
			out[b.Owner] = append(out[b.Owner], owedBlocker(b))
		}
	}
	// A COMPOSED SOURCE THE VOICE LENS HAS NOT HAD IS ITS DEBT (composedsource.go), once per cause, as
	// a blocker's is its owner's.
	for seat, srcs := range composedOwedOf(evs, ids, win, sa, gaps) {
		out[seat] = append(out[seat], composedNames(srcs)...)
	}
	for seat, items := range areaDebtsOf(evs, ids, sa.pins) {
		out[seat] = append(out[seat], items...)
	}
	return out
}

// wholeReportArea is the lens whose area is the whole report: completeness and the inquiries can turn
// on any sentence, so every head move falls in it. It is the inquiries' owner.
const wholeReportArea = inquiryOwner

// areaDebtsOf is, for each lens, the changes to the report after its pin that it owes a delivery of,
// each kind named once with its count:
//
//   - A CHANGE IN ITS OWN AREA (gblock, 2026-11-14, one rule for every lens): an edit that changed the
//     sentence of a gap it minted or cut the gap's marker (BlueEdit.reopened, removed_anchors),
//     whether the gap is open or closed; for the lens whose area is the whole report
//     (wholeReportArea), every head move.
//   - A CHANGE THE CHAIR BORE re_ready for its area: the chair read the change and found it one the
//     lens audits.
//
// IT IS OWED UNTIL THE LENS'S PIN REACHES IT, AND BY NOTHING LESS. The pin moves only with a complete
// delivery in a sitting the lens sat through, so a sitting handed nothing clears nothing, where every
// other debt of a lens ends with its next sitting. The debt is the comparison of two ids, read off the
// record as it stands; no row says it was cleared.
func areaDebtsOf(evs []*Event, ids []int64, pins map[string]int64) map[string][]string {
	minter := map[string]string{}
	inArea, reReadied := map[string]int{}, map[string]int{}
	for i, e := range evs {
		switch b := mustBodyOf(e).(type) {
		case *recordpb.Mint:
			minter[b.GetGapId()] = e.GetSeatId()
		case *recordpb.SpotCheck:
			areas, changes := b.GetAreas(), b.GetChanges()
			for k, bearing := range b.GetBearings() {
				if bearing != recordpb.ChangeBearing_CHANGE_BEARING_RE_READY || k >= len(changes) {
					continue
				}
				for _, a := range areas {
					if changes[k] > pins[a] {
						reReadied[a]++
					}
				}
			}
		}
		if !recordsql.IsHeadMove(e.GetType()) {
			continue
		}
		touched := map[string]bool{wholeReportArea: true}
		if b, ok := recordpb.BodyAs[*recordpb.BlueEdit](e); ok {
			for _, id := range slices.Concat(b.GetReopened(), b.GetRemovedAnchors()) {
				if seat := minter[id]; seat != "" {
					touched[seat] = true
				}
			}
		}
		for seat := range touched {
			if ids[i] > pins[seat] {
				inArea[seat]++
			}
		}
	}
	out := map[string][]string{}
	for seat, n := range inArea {
		out[seat] = append(out[seat], fmt.Sprintf("%d %s", n, changesInItsArea))
	}
	for seat, n := range reReadied {
		out[seat] = append(out[seat], fmt.Sprintf("%d %s", n, changesBorneReReady))
	}
	return out
}

// changesInItsArea and changesBorneReReady name areaDebtsOf's two debts after their counts. A name
// holds no comma, since a fold's clause joins a lens's debts with them.
const (
	changesInItsArea    = "change(s) in its own area since its pin"
	changesBorneReReady = "change(s) since its pin that the chair's spot-check bore re_ready"
)

// gapNews is one act on a gap that its minter has not had: what it is, as a work list names
// it, and the events.id it arrived at.
type gapNews struct {
	gap, item string
	at        int64
}

// gapNewsOf IS "WHAT IS NEW ON A GAP" (gblock, 2026-10-18), for each gap of gaps: blue's answer to it
// (blueAnswersOf), a reaching removal of it, by a retire or a cut (WindowIndex.Reaches), a fate or
// question part that changed what it is about naming no gap (fateActsOf), the bench's
// remand of it. It is one reading with two
// readers: the minter owes each item until it sits through a sitting opened after it
// (lensOwesOf), and a seat's act on the gap is refused while an item arrived after its sitting opened
// (staleOf).
func gapNewsOf(evs []*Event, ids []int64, win WindowIndex, gaps []blockerGap) []gapNews {
	var out []gapNews
	open, minted := map[string]bool{}, map[string]string{}
	for _, g := range gaps {
		open[g.id], minted[g.id] = true, g.minter
	}
	motions := motionsAt(evs, ids, win)
	answers := blueAnswersOf(evs, win, open, motions)
	for _, g := range gaps {
		a := answers[g.id]
		// ONE EVENT, ONE ITEM: the act that closed a blue sitting engaged on the gap is its answer's
		// place (blueAnswer.at), and where that act is a removal reaching the gap — one answering
		// another gap, or none — it is named once, as the reaching removal below. A removal answering
		// the gap reaches it not (Reaches), and is the answer.
		if a.answered() && a.at != a.metAt {
			out = append(out, gapNews{gap: g.id, at: a.at, item: "blue's answer to " + g.id})
		}
		// A REACHING REMOVAL IS NEWS OF ITS OWN: blue's sitting need not have been engaged on the gap,
		// and the retire or cut met the gap's demand all the same.
		if a.metAt != 0 {
			out = append(out, gapNews{gap: g.id, at: a.metAt, item: a.met.news() + ", " + a.met.how(g.id)})
		}
		// A FATE OR QUESTION PART THAT CHANGED WHAT THE GAP IS ABOUT, naming no gap, is news of its own
		// as a reaching retire is: the lens's turn, and no answer of blue's.
		if a.fateTurnAt != 0 {
			out = append(out, gapNews{gap: g.id, at: a.fateTurnAt, item: "blue's fate `" + a.fateTurn + "` on " + string(a.fateTurnOn) + ", which changed what " + g.id + " is about"})
		}
		if a.partTurnAt != 0 {
			out = append(out, gapNews{gap: g.id, at: a.partTurnAt, item: "blue's question part record (" + a.partTurnWhat + "), which changed what " + g.id + " is about"})
		}
	}
	// A BENCH RULING THAT LEAVES A MATERIAL GAP OPEN IS NEWS, IN ITS OWN WORD: a remand, the act of a
	// proposal it sided with, its ruling against one, or its keeping or restoring of the moved grades
	// — every closing word closes the gap. Only a gap that is material carries it back into the debate
	// (routeOf); the bench's ruling on any other leaves it where it was, readying nobody. The bench's
	// rulings are its docketings' (docketingsAt); the minter's own accept is its own act, and no news
	// to it.
	held := map[string]bool{}
	for _, g := range gaps {
		held[g.id] = g.material
	}
	act := map[string]string{}
	for _, m := range motions {
		act[m.ID] = m.Act
	}
	for _, d := range docketingsAt(evs, ids) {
		if !d.Ruled() || !held[d.GapID] {
			continue
		}
		r := d.Docket()
		item := "the bench's remand of " + d.GapID + " in " + d.ID
		switch {
		case r.GetMovedGrades() == recordpb.MovedGrades_MOVED_GRADES_RESTORED:
			item = "the bench's restore of " + d.GapID + "'s moved grades on " + d.ID
		case r.GetMovedGrades() == recordpb.MovedGrades_MOVED_GRADES_KEPT:
			item = "the bench's keeping of " + d.GapID + "'s moved grades on " + d.ID
		case d.appliesProposal():
			item = "the bench's " + act[d.MotionID] + " of " + d.GapID + " on " + d.MotionID
		case r.SidedWith != nil && d.MotionID != "":
			item = "the bench's ruling against the " + act[d.MotionID] + " " + d.MotionID + " proposed on " + d.GapID
		case r.SidedWith != nil:
			item = "the bench's ruling " + d.Word() + " on " + d.GapID + " in " + d.ID
		}
		out = append(out, gapNews{gap: d.GapID, at: d.ruled, item: item})
	}
	return out
}

// StaleArea is a retired lens whose pin the report head has moved past: text it will not audit
// again changed after the head of its latest complete delivery. The chair reads those changes against the area's duties and
// names the area in its spot-check before a PASS.
type StaleArea struct {
	SeatID string `json:"seat_id"`
	Pin    int64  `json:"pin" min:"0"`
}

// lensStates folds every cast lens, in cast order. ids are the events' row ids, aligned with evs;
// head is the report head (0: nothing ingested); fresh is the set of gap ids minted fresh and
// material now; owes is lensOwesOf, and composed composedOwedOf.
func lensStates(evs []*Event, ids []int64, win WindowIndex, sa sittingAnswers, head int64, fresh map[string]bool, owes map[string][]string, composed map[string][]composedSource) []lensFold {
	cast := castOfEvents(evs)
	ds, openings := dispatchLedger(evs, ids, win)
	ends := satThroughOf(sa.unsat, openings)
	whole := map[string]string{}
	for _, b := range wholeReportOwedBlockers(evs, win, sa) {
		whole[b.Owner] = wholeOwedWhat(b)
	}
	var out []lensFold
	for _, seat := range cast {
		if seatclass.RoleOfSeat(seat) != "lens" {
			continue
		}
		f := lensFold{seat: seat, owes: owes[seat], composed: composedNames(composed[seat]), pin: sa.pins[seat], whole: whole[seat]}
		sat := map[int64]bool{}
		var sittings []int64
		var short string // why the sitting of its latest dispatch is not one it sat through; "" when it is
		for _, d := range ds {
			if d.seat != seat {
				continue
			}
			r, ok := sittingFor(openings[seat], d)
			if !ok {
				continue
			}
			short = ""
			if !ends.sat(seat, r) {
				short = unsatSitting(r, ends.short[r])
			}
			if !sat[r] {
				sat[r] = true
				sittings = append(sittings, r)
			}
		}
		sort.Slice(sittings, func(a, b int) bool { return sittings[a] < sittings[b] })
		productive := map[int64]bool{}
		for i, e := range evs {
			if e.GetSeatId() != seat {
				continue
			}
			// A SITTING IS PRODUCTIVE when it minted a fresh gap that is material now, or recorded a close,
			// a verify, a reproduce or an inquiry check: work done on what the lens was delivered, not only
			// new gaps (gblock 2026-11-11, F).
			switch b := mustBodyOf(e).(type) {
			case *recordpb.Mint:
				if !fresh[b.GetGapId()] {
					continue
				}
			case *recordpb.Close, *recordpb.Verify, *recordpb.Reproduce, *recordpb.InquiryCheck:
			default:
				continue
			}
			// the sitting whose opening most recently precedes the act
			k := sort.Search(len(sittings), func(j int) bool { return sittings[j] >= ids[i] }) - 1
			if k >= 0 {
				productive[sittings[k]] = true
			}
		}
		// A SITTING IT DID NOT SIT THROUGH IS NEITHER SAT NOR BARREN (satThrough): it is skipped, so
		// the count runs on as if it had not been dispatched. A fresh material mint, close, reading or check it
		// made is on the record all the same, and resets the count.
		for _, s := range sittings {
			through := ends.sat(seat, s)
			if through {
				f.sittings++
			}
			switch {
			case productive[s]:
				f.barren = 0
			case through:
				f.barren++
			}
		}
		f.ready, f.why = f.readiness(head, short)
		out = append(out, f)
	}
	return out
}

// staleAreasOf is every retired lens with a change behind its pin the chair has not borne, in cast
// order: its pin is behind the head, and no spot-check of the chair's has borne the changes up to the
// head (borneThroughOf). A spot-check bears an area's changes once, whichever sitting filed it, so an
// area nothing has changed in since the chair's last spot-check of it owes no repeat — the
// area_change view reads the same bound.
func staleAreasOf(folds []lensFold, head int64, borne map[string]int64) []StaleArea {
	out := []StaleArea{}
	for _, f := range folds {
		if f.retired() && f.pin < head && borne[f.seat] < head {
			out = append(out, StaleArea{SeatID: f.seat, Pin: f.pin})
		}
	}
	return out
}

// borneThroughOf is, for each area a spot-check named, the highest change its spot-checks stamped:
// the last change to the report the chair has borne for that area.
func borneThroughOf(evs []*Event) map[string]int64 {
	out := map[string]int64{}
	for _, e := range evs {
		sc, ok := recordpb.BodyAs[*recordpb.SpotCheck](e)
		if !ok || e.GetSeatId() != chairSeat {
			continue
		}
		var last int64
		for _, c := range sc.GetChanges() {
			last = max(last, c)
		}
		for _, a := range sc.GetAreas() {
			out[a] = max(out[a], last)
		}
	}
	return out
}

// freshMaterialOf is the gap view's answer to "which gaps are material now": each one's mint is a
// fresh material mint.
func freshMaterialOf(db recordsql.Querier) (map[string]bool, error) {
	rows, err := db.Query(`SELECT "gap_id" FROM "gap" WHERE "material"`)
	if err != nil {
		return nil, fmt.Errorf("asking the record for its fresh material gaps: %w", err)
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// freshMaterialOfStates is the same answer off the work path's gap states, which carry the view's
// columns.
func freshMaterialOfStates(gaps []WorkGapState) map[string]bool {
	out := map[string]bool{}
	for _, g := range gaps {
		if g.Material {
			out[g.ID] = true
		}
	}
	return out
}

// reportHeadOf is the report head off the stream: the last head move (recordsql.HeadMoves), by row id.
func reportHeadOf(evs []*Event, ids []int64) int64 {
	var head int64
	for i, e := range evs {
		if recordsql.IsHeadMove(e.GetType()) && ids[i] > head {
			head = ids[i]
		}
	}
	return head
}

// passLensGate is the PASS gate's lens conditions as ONE fold: passBlockersOf reads its ready
// lenses and stale areas, so the gate, the chair's work list and the plan state them from the same
// answer.
// The dispatch readies from the same lensStates fold.
type passLensGate struct {
	cast   bool
	head   int64
	lenses []lensFold
	stale  []StaleArea
}

func passLensGateOf(evs []*Event, ids []int64, win WindowIndex, sa sittingAnswers, fresh map[string]bool, owes map[string][]string, composed map[string][]composedSource) passLensGate {
	g := passLensGate{cast: castOfEvents(evs) != nil, head: reportHeadOf(evs, ids)}
	if !g.cast {
		return g
	}
	g.lenses = lensStates(evs, ids, win, sa, g.head, fresh, owes, composed)
	g.stale = staleAreasOf(g.lenses, g.head, borneThroughOf(evs))
	return g
}

// ready is each cast lens the fold leaves ready.
func (g passLensGate) ready() []lensFold {
	var out []lensFold
	for _, f := range g.lenses {
		if f.ready {
			out = append(out, f)
		}
	}
	return out
}

// passLensGateOfRun reads the gate's inputs off the run, on one snapshot (readSnapshot): a gap
// minted between the stream read and the fresh-material read would be fresh material no lens fold
// holds, and one closed between it and the open-gap read a debt no fold holds. The fold runs after
// the transaction closes.
func passLensGateOfRun(run Run) (passLensGate, bool, error) {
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
		return passLensGate{}, false, err
	}
	return passLensGateOfReads(r), true, nil
}

// passLensGateOfReads folds the gate's lens conditions from what passBlockerReadsAt read.
func passLensGateOfReads(r planReads) passLensGate {
	ids := r.win.IDs(r.evs)
	open := blockerGapsOfOpen(r.gaps, nil)
	owes := lensOwesOf(r.evs, ids, r.win, r.sat, open, owedBlockersOf(r.evs, ids, r.win, r.sat, open, r.found, r.parts))
	return passLensGateOf(r.evs, ids, r.win, r.sat, r.fresh, owes, composedOwedOf(r.evs, ids, r.win, r.sat, open))
}

// LastReadJSON is a lens's pin as its work view carries it, as of now: the head of its latest
// complete delivery of report text — in a sitting it SAT THROUGH that opened before the one it sits
// for its latest dispatch, or outside any sitting, or in the sitting it is sitting now (lastReadAt)
// — beside that dispatch's head. Kind is
// first | behind | unchanged | served | undispatched: first is a lens no such sitting holds a
// delivery to; served is a lens whose delivery this sitting is complete, cut at Pin.
type LastReadJSON struct {
	Kind string `json:"kind"`
	Pin  int64  `json:"pin"`
	Head int64  `json:"head"`
}
