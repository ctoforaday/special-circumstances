package record

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
)

// THE SPOT-CHECKS ON THE RECORD, JOINED TO THE BOARD.
//
// A spot-check is owed before a PASS and at no other time, and the write enforces it: a PASS is
// refused while a stale area stands — a retired lens's area holding changes no spot-check has borne
// (BlockerStaleArea, passblockers.go; borneThroughOf, retirement.go). Nothing here is a second statement of that rule. This file
// is the reader's account of the spot-checks the chair filed — which stale areas each read, which
// closures it re-read, what it found, and what the board says the archive held at that point, a
// number no seat can author.
//
// THE CHAIR'S PROSE IS ITS JUDGEMENT AND NOTHING ELSE. What there was to read is the record's: the
// archive's size at the epoch, and, for each stale area named, the pin and the changes to the report
// behind it, which the write stamps (stampSpotCheckChanges). m40's chair wrote "Changes since 260: 42
// edits" over a record holding 4 and claimed source re-reads it never made; the count and the ids
// are now the tool's, and no seat states them.

// SpotCheck is one spot-check the chair filed, joined to what the board says was available to
// sample.
type SpotCheck struct {
	Epoch   int
	Sitting int
	SeatID  string
	// Areas are the stale areas the chair named, each with the pin and the changes the write stamped.
	Areas []SpotCheckArea
	// Sampled are the archived closures the chair says it re-verified.
	Sampled []string
	// Prose is what the spot-check found — a defect in a stale area is stated here — or why it
	// named nothing.
	Prose string
	// Archived is the board's count of closures available at the START of this epoch — what there
	// was to sample.
	Archived int
}

// SpotCheckArea is one area a spot-check named: the lens seat, its pin when the chair named it, and
// the event id of each change to the report after that pin — the tool's count, never the chair's.
type SpotCheckArea struct {
	SeatID  string
	Pin     int64
	Changes []int64
	// Bearings is what the chair judged each of Changes to bear on, aligned with it; empty on an
	// archived spot-check, which gives none.
	Bearings []recordpb.ChangeBearing
}

// SpotCheckAreasOf pairs each named area with its stamped pin and the stamped changes after it.
func SpotCheckAreasOf(b *recordpb.SpotCheck) []SpotCheckArea {
	pins := b.GetPins()
	out := make([]SpotCheckArea, 0, len(b.GetAreas()))
	for i, a := range b.GetAreas() {
		ar := SpotCheckArea{SeatID: a}
		if i < len(pins) {
			ar.Pin = pins[i]
			ar.Changes = changesAfter(b.GetChanges(), ar.Pin)
			// The bearings are the one area's the spot-check names (judgeSpotCheck).
			if len(b.GetBearings()) == len(ar.Changes) {
				ar.Bearings = b.GetBearings()
			}
		}
		out = append(out, ar)
	}
	return out
}

// changesAfter is each change id in changes after pin, in record order.
func changesAfter(changes []int64, pin int64) []int64 {
	out := []int64{}
	for _, c := range changes {
		if c > pin {
			out = append(out, c)
		}
	}
	return out
}

// deliveredAreaChangesSQL is the changes of area ?1 the chair has not borne (area_change), at or before
// the head ?2 its delivery was cut at: exactly the changes the delivery carried for the area.
const deliveredAreaChangesSQL = `SELECT "change" FROM "area_change" WHERE "seat_id" = ?1 AND "change" <= ?2`

// stampSpotCheckChanges writes each named area's pin and the changes the spot-check bears onto it,
// which no writer may do itself. A spot-check that ARRIVES with either is refused: a seat that could
// state the changes could state 42 over a record holding 4.
//
// The pin is the seat's (PinAt): the head of the lens's latest complete delivery of report text in a
// sitting it sat through, a delivery outside any sitting counting as sat through. The changes are the
// area's area_change rows — the head moves after both that pin and the last change the chair bore for
// the area — up to the head of the delivery seatID's sitting holds. THE STAMP IS THE DELIVERY'S OWN
// LIST: the cut reads the same rows up to the same head (changesAfterSQL), so a change the chair was
// handed is stamped, and one recorded after the cut is not and reaches its next sitting. Both are asked
// of q, the write's transaction, and the changes are stamped in record order. DeliveredTextRefusal has
// already refused a sitting that holds no delivery.
func stampSpotCheckChanges(q recordsql.Querier, seatID string, b *recordpb.SpotCheck) error {
	if len(b.GetPins()) > 0 || len(b.GetChanges()) > 0 {
		return fmt.Errorf("a spot-check's pins and changes are stamped by the tool from the record — the changes to the report behind each area's pin — and never supplied by a seat; record it without them")
	}
	if len(b.GetAreas()) == 0 {
		return nil
	}
	head, _, err := DeliveryThisSitting(q, seatID)
	if err != nil {
		return err
	}
	changes := map[int64]bool{}
	for _, a := range b.GetAreas() {
		pin, err := PinAt(q, a)
		if err != nil {
			return err
		}
		b.Pins = append(b.Pins, pin)
		rows, err := q.Query(deliveredAreaChangesSQL, a, head)
		if err != nil {
			return fmt.Errorf("asking which changes of %s's area the chair was delivered: %w", a, err)
		}
		for rows.Next() {
			var change int64
			if err := rows.Scan(&change); err != nil {
				rows.Close()
				return fmt.Errorf("asking which changes of %s's area the chair was delivered: %w", a, err)
			}
			changes[change] = true
		}
		if err := rows.Err(); err != nil {
			return err
		}
	}
	b.Changes = slices.Sorted(maps.Keys(changes))
	return nil
}

// judgeSpotCheck asks what a chair's spot-check may bear, of the body the write has stamped: the one
// area it names is stale, its delivery carried changes of it, and each change has its bearing. These
// are the live write's alone: an archived spot-check names several areas and gives no bearing, and the
// replay writes it as it was done.
//
// ONE AREA, BECAUSE A BEARING IS ON ONE CHANGE FOR ONE LENS. The same change bears on one lens's area
// and not on another's, and the bearings align with the changes by position, so two areas behind two
// pins have no one list to align with.
func judgeSpotCheck(q recordsql.Querier, b *recordpb.SpotCheck) error {
	areas, bearings := b.GetAreas(), b.GetBearings()
	switch {
	case len(areas) > 1:
		return feov.Errorf(feov.Validation, "--areas names %d areas, and a spot-check bears the changes of one: a bearing says what a change bears on for one lens. Record one spot-check for each area, in this sitting", len(areas))
	case len(areas) == 0 && len(bearings) > 0:
		return feov.Errorf(feov.Validation, "--bearing is your judgement of each change behind a stale area's pin, and this spot-check names no area: name the area with --areas")
	case len(areas) == 0:
		return nil
	}
	area := areas[0]
	stale, err := staleAreaAt(q, area)
	if err != nil {
		return err
	}
	if !stale {
		return feov.Errorf(feov.Conflict, "%s's area is not stale, so it owes no spot-check. A lens that is not retired is delivered each change itself, and an area whose changes you have borne owes nothing until the report changes again. Name an area your work list holds", area)
	}
	n := len(b.GetChanges())
	if n == 0 {
		return feov.Errorf(feov.Conflict, "this sitting's delivery held no change of %s's area that you have not borne: what changed there since arrives on your work list at your next sitting, and the area's spot-check is recorded then", area)
	}
	if len(bearings) != n {
		return feov.Errorf(feov.Validation, "your delivery held %d change(s) behind %s's pin and --bearing gives %d: give one for each change, in the order its items number them, as one comma-separated list of %s", n, area, len(bearings), strings.Join(recordpb.Words(recordpb.ChangeBearing(0).Descriptor()), " | "))
	}
	return nil
}

// staleAreaAt is whether area is stale on the record q reads, by the fold the PASS gate and the plan
// read (passLensGateOf).
func staleAreaAt(q recordsql.Querier, area string) (bool, error) {
	r, err := passBlockerReadsAt(q)
	if err != nil {
		return false, err
	}
	return slices.ContainsFunc(passLensGateOfReads(r).stale, func(s StaleArea) bool { return s.SeatID == area }), nil
}

// Archive is the epoch each closed gap on the board closed in: what the archive held at the start
// of any epoch, replayed rather than reported.
type Archive struct{ closed []int }

// ArchiveOf is the archive of a family's gaps.
func ArchiveOf(gaps []*Gap) Archive {
	var a Archive
	for _, g := range gaps {
		if g != nil && g.HasClosed {
			a.closed = append(a.closed, g.ClosedEpoch)
		}
	}
	return a
}

// Before is the archive at the START of epoch R: every gap closed in an epoch strictly before R.
//
// The epoch is the closing event's, stamped by the record from the chair's sittings (events.epoch),
// so no seat-id shape stands between a closure and its epoch.
func (a Archive) Before(epoch int) int {
	n := 0
	for _, c := range a.closed {
		if c < epoch {
			n++
		}
	}
	return n
}

// archiveOfGapView is the archive as the `gap` view closes each gap, with the closing acts' bodies looked
// up in evs. A narrowed read that renders spot-checks loads the close and docket-ruling families
// for it, and closeStateOf refuses loudly when it did not.
func archiveOfGapView(q recordsql.Querier, evs []*Event, win WindowIndex) (Archive, error) {
	var a Archive
	if noRecord(q) {
		return a, nil
	}
	rows, err := q.Query(`SELECT "gap_id", ` + gapClosureColumns + ` FROM "gap"`)
	if err != nil {
		return a, fmt.Errorf("asking the record for its archive: %w", err)
	}
	defer rows.Close()
	byID := eventsByID(evs, win)
	for rows.Next() {
		var id string
		var cl gapClosure
		if err := rows.Scan(append([]any{&id}, cl.dest()...)...); err != nil {
			return a, err
		}
		c, err := closeStateOf(id, cl, byID, win)
		if err != nil {
			return a, err
		}
		if c != nil {
			a.closed = append(a.closed, c.closedEpoch)
		}
	}
	return a, rows.Err()
}

// SpotCheckOf is the spot-check e records, joined to the archive at the start of its epoch; false
// when e is not a spot-check. Every reader that shows a spot-check takes it from here and renders
// it with Describe.
func SpotCheckOf(e *Event, at WindowIndex, a Archive) (SpotCheck, bool) {
	// The BODY is the type test. Named `body` because the row this fills is ALSO called SpotCheck —
	// record.SpotCheck is the reader's row, recordpb.SpotCheck the event body.
	body, ok := recordpb.BodyAs[*recordpb.SpotCheck](e)
	if !ok {
		return SpotCheck{}, false
	}
	w := at.Of(e)
	return SpotCheck{
		Epoch: w.Epoch, Sitting: w.Sitting, SeatID: e.GetSeatId(),
		Areas: SpotCheckAreasOf(body), Sampled: body.GetIds(), Prose: body.GetReason(),
		Archived: a.Before(w.Epoch),
	}, true
}

// SpotChecks is each standing spot-check, in order, joined to the board's archive.
func SpotChecks(f Family) (checks []SpotCheck) {
	if len(f.Gaps) == 0 && len(f.Events) == 0 {
		return nil
	}
	// THE STORED EPOCH, because the number goes on a recorded ACT (the spot-check the chair filed),
	// and the record holds which of the chair's sittings each act is in.
	a := ArchiveOf(f.Gaps)
	for _, e := range f.Events {
		sc, ok := SpotCheckOf(e, f.At, a)
		if !ok {
			continue
		}
		checks = append(checks, sc)
	}
	return checks
}

// Describe renders one spot-check as a reader-facing line: what it names, then its prose. It is the
// ONE rendering of a spot-check — the board's list and every debate transcript print it — so what
// the chair found reaches each of them whatever the spot-check names.
//
// THE PROSE IS PRINTED ON EVERY FORM. A spot-check naming no closure printed "naming no closures"
// and dropped its prose, so a defect the chair stated in a stale area's spot-check — where its duty
// puts it, with no verdict recorded — reached no reader.
func (s SpotCheck) Describe() string {
	var named []string
	if len(s.Areas) > 0 {
		named = append(named, "read stale area(s) "+DescribeAreas(s.Areas))
	}
	if len(s.Sampled) > 0 {
		named = append(named, fmt.Sprintf("re-verified %s of %d archived closure(s)", strings.Join(s.Sampled, ", "), s.Archived))
	}
	if len(named) == 0 {
		named = append(named, "naming no stale area and no closure")
	}
	line := fmt.Sprintf("#%d (%s): %s", s.Sitting, s.SeatID, strings.Join(named, "; "))
	if s.Prose != "" {
		line += " — " + s.Prose
	}
	return line
}

// DescribeAreas renders the areas a spot-check named with what the record holds behind each pin,
// grouped by pin in the order the areas were named: "a (pin 260: 2 change(s) behind it — event 320
// none, event 321 re_ready)". The count and the ids are the stamp's and the words the chair's bearings,
// left off where it gave none; the chair's echo and every reader of a spot-check print them from here.
func DescribeAreas(areas []SpotCheckArea) string {
	var order []int64
	byPin := map[int64][]SpotCheckArea{}
	for _, a := range areas {
		if _, seen := byPin[a.Pin]; !seen {
			order = append(order, a.Pin)
		}
		byPin[a.Pin] = append(byPin[a.Pin], a)
	}
	groups := make([]string, 0, len(order))
	for _, pin := range order {
		as := byPin[pin]
		seats := make([]string, 0, len(as))
		for _, a := range as {
			seats = append(seats, a.SeatID)
		}
		changes := as[0].Changes
		ids := make([]string, 0, len(changes))
		for i, c := range changes {
			id := fmt.Sprintf("event %d", c)
			if i < len(as[0].Bearings) {
				id += " " + recordpb.Word(as[0].Bearings[i])
			}
			ids = append(ids, id)
		}
		behind := fmt.Sprintf("pin %d: %d change(s) behind it", pin, len(changes))
		if len(ids) > 0 {
			behind += " — " + strings.Join(ids, ", ")
		}
		groups = append(groups, strings.Join(seats, ", ")+" ("+behind+")")
	}
	return strings.Join(groups, "; ")
}
