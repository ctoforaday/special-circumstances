package fuzz

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// THE SPOT-CHECK STATES WHAT CHANGED BEHIND THE PIN, AND THE TOOL STATES IT (gblock, 2026-11-10).
// m40's chair wrote "Changes since 260: 42 edits" over a record holding 4. The write stamps the named
// area's pin and the event id of every change it bears; the chair states one bearing for each, and its
// prose states neither the count nor the ids.
//
// The oracle walks the record once at the run's end and asks, from the events alone — never the
// area_change view the write and the delivery both read:
//
//   - each spot-check naming an area names one; its pin is the pin the chair's last plan before it
//     listed for that stale area; its changes are the head moves after both that pin and the last change
//     an earlier spot-check bore for the area, up to the head of the chair's latest delivery — so no
//     change is borne twice; and it gives one bearing for each;
//   - a plan's stale area holds no change its lens owes: no edit after its pin changed or cut the
//     sentence of a gap that lens minted, none was borne re_ready, and the logic lens, whose area is the
//     whole report, is never one;
//   - the chair's first plan after a re_ready bearing readies the area's lens, or ends the run at its
//     epoch limit.
//
// Its tally gate: spot-checks naming areas were recorded, every one agrees, some stamp names changes, and
// some bearing is re_ready.

// spotCheckStamps is the stamp arm's count over one run's record.
type spotCheckStamps struct {
	// named is the spot-checks naming a stale area, stamped those the record agrees with, and withChanges
	// the stamped ones naming at least one change.
	named, stamped, withChanges int
	// reReady is the spot-checks bearing a change re_ready, and answered those the chair's next plan
	// readied the lens for, or ended the run at its epoch limit after.
	reReady, answered int
}

// areaLedger is what checkSpotCheckStamps has read of the record so far.
type areaLedger struct {
	planPins map[string]int64 // the latest plan's stale areas, by seat
	changes  []int64          // every head move, in order
	borne    map[string]int64 // the highest change borne for each area
	owed     map[string]int64 // the highest change each lens was owed for its area
	minter   map[string]string
	head     int64    // the head of the chair's latest delivery
	awaiting []string // the lenses a re_ready readied that no plan has answered
}

// checkSpotCheckStamps is the stamp arm, read at the run's end. It returns the counts, and why the
// first act the record disagrees with fails the run.
func checkSpotCheckStamps(fam record.Family) (got spotCheckStamps, msg string) {
	return checkSpotCheckStampsAt(fam.Events, func(e *record.Event) int64 { return fam.At.Of(e).ID })
}

// checkSpotCheckStampsAt is the arm over evs, whose ids idOf gives.
func checkSpotCheckStampsAt(evs []*record.Event, idOf func(*record.Event) int64) (got spotCheckStamps, msg string) {
	l := areaLedger{planPins: map[string]int64{}, borne: map[string]int64{}, owed: map[string]int64{}, minter: map[string]string{}}
	fail := func(id int64, why string) {
		if msg == "" && why != "" {
			msg = fmt.Sprintf("spot-check stamp: event %d %s", id, why)
		}
	}
	for _, e := range evs {
		id := idOf(e)
		if recordsql.IsHeadMove(e.GetType()) {
			l.changes = append(l.changes, id)
		}
		switch b := e.GetBody().(type) {
		case *recordpb.Event_Mint:
			l.minter[b.Mint.GetGapId()] = e.GetSeatId()
		case *recordpb.Event_BlueEdit:
			for _, anchor := range slices.Concat(b.BlueEdit.GetReopened(), b.BlueEdit.GetRemovedAnchors()) {
				if lens := l.minter[anchor]; lens != "" {
					l.owed[lens] = id
				}
			}
		case *recordpb.Event_ReportRead:
			if e.GetSeatId() == "red-chair" {
				l.head = b.ReportRead.GetHead()
			}
		case *recordpb.Event_Plan:
			answered, why := l.plan(b.Plan)
			got.answered += answered
			fail(id, why)
		case *recordpb.Event_SpotCheck:
			sc := b.SpotCheck
			if len(sc.GetAreas()) == 0 {
				continue
			}
			got.named++
			if bad := l.disagrees(sc); bad != "" {
				fail(id, bad)
				continue
			}
			got.stamped++
			if len(sc.GetChanges()) > 0 {
				got.withChanges++
			}
			area := sc.GetAreas()[0]
			for i, c := range sc.GetChanges() {
				l.borne[area] = max(l.borne[area], c)
				if sc.GetBearings()[i] == recordpb.ChangeBearing_CHANGE_BEARING_RE_READY {
					l.owed[area] = max(l.owed[area], c)
				}
			}
			if slices.Contains(sc.GetBearings(), recordpb.ChangeBearing_CHANGE_BEARING_RE_READY) {
				got.reReady++
				l.awaiting = append(l.awaiting, area)
			}
		}
	}
	if len(l.awaiting) > 0 {
		fail(0, fmt.Sprintf("bore a change re_ready for %v, and no plan of the chair's follows it", l.awaiting))
	}
	return got, msg
}

// plan reads one stored plan: its stale areas hold nothing their lenses owe, and it answers every
// re_ready bearing recorded since the plan before it.
func (l *areaLedger) plan(p *recordpb.Plan) (answered int, why string) {
	var plan struct {
		StaleAreas []struct {
			SeatID string `json:"seat_id"`
			Pin    int64  `json:"pin"`
		} `json:"stale_areas"`
		Parties []struct {
			SeatID string `json:"seat_id"`
		} `json:"parties"`
		Limit bool `json:"epoch_limit_reached"`
	}
	if err := json.Unmarshal([]byte(p.GetPrinted()), &plan); err != nil {
		return 0, fmt.Sprintf("is a plan that does not parse: %v", err)
	}
	l.planPins = map[string]int64{}
	for _, a := range plan.StaleAreas {
		l.planPins[a.SeatID] = a.Pin
		switch {
		case a.SeatID == record.InquiryOwner():
			why = fmt.Sprintf("lists %s as a stale area, and its area is the whole report: every head move readies it", a.SeatID)
		case l.owed[a.SeatID] > a.Pin:
			why = fmt.Sprintf("lists %s as a stale area at pin %d, and that lens owes change %d of its own area", a.SeatID, a.Pin, l.owed[a.SeatID])
		}
	}
	for _, lens := range l.awaiting {
		if plan.Limit || slices.ContainsFunc(plan.Parties, func(s struct {
			SeatID string `json:"seat_id"`
		}) bool {
			return s.SeatID == lens
		}) {
			answered++
		} else if why == "" {
			why = fmt.Sprintf("is the first plan after the chair bore a change re_ready for %s, and it neither readies that lens nor ends the run", lens)
		}
	}
	l.awaiting = nil
	return answered, why
}

// disagrees is how a spot-check naming an area disagrees with the plan before it and the changes on the
// record before it, or "" where it agrees.
func (l *areaLedger) disagrees(sc *recordpb.SpotCheck) string {
	areas, pins := sc.GetAreas(), sc.GetPins()
	if len(areas) != 1 || len(pins) != 1 {
		return fmt.Sprintf("is a spot-check naming %d area(s) and carrying %d pin(s), and a spot-check bears one area", len(areas), len(pins))
	}
	want, listed := l.planPins[areas[0]]
	if !listed || want != pins[0] {
		return fmt.Sprintf("is a spot-check stamping %s at pin %d, and the plan before it lists it at %d (listed: %v)", areas[0], pins[0], want, listed)
	}
	after := max(pins[0], l.borne[areas[0]])
	var changes []int64
	for _, c := range l.changes {
		if c > after && c <= l.head {
			changes = append(changes, c)
		}
	}
	if !slices.Equal(sc.GetChanges(), changes) {
		return fmt.Sprintf("is a spot-check stamping changes %v after %d, and the record holds %v up to the delivery's head %d", sc.GetChanges(), after, changes, l.head)
	}
	if len(sc.GetBearings()) != len(changes) {
		return fmt.Sprintf("is a spot-check giving %d bearing(s) for %d change(s)", len(sc.GetBearings()), len(changes))
	}
	return ""
}

// spotCheckAreas files seatID's spot-check of each stale area, each carrying closures and a reason from
// rest and one bearing for each change the sitting was delivered behind its pin. Before the first, where
// the plan permits a PASS, the chair tries it: a stale area with no bearing holds it.
//
// EVERY BEARING IS none IN A RUN FORCED TO A VERDICT AND AT A FINAL SITTING, where a lens readied is the
// run ended CEILING. Elsewhere every other spot-check of the run, the first included, bears its first
// change re_ready: by count and never by draw, so a run that spot-checks an area drives both words.
func (r *runner) spotCheckAreas(seatID string, stale, rest []string) {
	final, _ := r.planThisSitting["final_sitting"].(bool)
	limit, _ := r.planThisSitting["epoch_limit_reached"].(bool)
	if permitted, _ := r.planThisSitting["pass_permitted"].(bool); permitted {
		if out, err := r.exec("--json", "verdict", "--seat-id", seatID); err == nil || !strings.Contains(out, "no spot-check has borne") {
			r.noteActErr(fmt.Sprintf("a PASS over stale areas %v holding changes nobody has borne was not refused for them (%v): %s", stale, err, firstLine(out)))
		}
	}
	for _, area := range stale {
		n, ok := r.deliveredBehind(seatID, area)
		if !ok {
			return
		}
		r.mu.Lock()
		r.areaSpotChecks++
		reReady := r.areaSpotChecks%2 == 1 && n > 0 && !final && !limit && !r.forcedVerdict() && r.forcePosition == ""
		r.mu.Unlock()
		bearings := slices.Repeat([]string{"none"}, n)
		if reReady {
			bearings[0] = "re_ready"
		}
		args := append(slices.Clone(rest), "--areas", area, "--bearing", strings.Join(bearings, ","))
		if _, ok := r.admit(args...); ok && reReady {
			r.mu.Lock()
			r.reReadied = true
			r.mu.Unlock()
		}
	}
}

// takeReReadied is whether a spot-check of the chair sitting in progress bore a change re_ready, and
// clears it.
func (r *runner) takeReReadied() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	was := r.reReadied
	r.reReadied = false
	return was
}

// deliveredBehind is how many changes of area seatID's sitting was delivered: the count a live chair
// reads off its items' numbers, CHANGE i OF n BEHIND the area's pin.
func (r *runner) deliveredBehind(seatID, area string) (int, bool) {
	db, err := recordsql.Open(filepath.Join(r.run().Records(), "record.db"))
	if err != nil {
		r.noteActErr("the record does not open to count " + seatID + "'s delivered changes: " + err.Error())
		return 0, false
	}
	head, _, err := record.DeliveryThisSitting(db, seatID)
	if err != nil {
		r.noteActErr("what " + seatID + "'s sitting was delivered does not read: " + err.Error())
		return 0, false
	}
	var n int
	if err := db.QueryRow(`SELECT COUNT(*) FROM "area_change" WHERE "seat_id" = ? AND "change" <= ?`, area, head).Scan(&n); err != nil {
		r.noteActErr("the changes of " + area + "'s area do not read: " + err.Error())
		return 0, false
	}
	return n, true
}
