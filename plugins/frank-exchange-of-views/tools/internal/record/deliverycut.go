package record

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchortext"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportheading"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// WHAT A DELIVERY OF REPORT TEXT CARRIES (constitution-gaps P3, §III.3.2).
//
// A seat's delivery is cut ONCE, when its first item is handed, from the report as it then stands;
// its head is the report head at that moment. The writer keeps the cut pieces and hands every later
// one from there, so every piece of one delivery is cut from one text and none is rebuilt from the
// report at a past event. The changes are read from the edits' own stamped paragraphs, never located
// in the report: only the whole report and the gaps' passages are read from report text, and only
// from the report now.
//
//   - A lens with no complete whole delivery, and at its full re-read, is cut the whole report: its
//     sections in order, packed into pieces; their text concatenated is the report at the cut.
//   - Every other lens sitting is cut each head move after its pin — an edit as its stamped paragraphs
//     before and after it, a part's text as the new side — then the passage of each gap it minted,
//     open or closed. With neither, one piece says the report has not changed since its pin.
//   - The chair is cut each stale area's changes it has not borne (area_change), as change pieces
//     numbered for each area: its spot-check gives one bearing per number.
//
// The changes and passages are packed as the whole report's sections are: consecutive ones share an
// item while the item fits (pieces), a lens's across its changes and passages, the chair's within one
// area. A packed change stands under a header holding its own label, so a chair's change keeps its
// number. The item budget is on bytes and a seat is handed one item per tool call, so a delivery's
// call count is its bytes over the budget, never its count of edits.

// DeliveryPiece is one item of report text: a label saying what it is, and its text. Text is never
// trimmed; a piece too large for one item is split across consecutive pieces, each labelled as
// continuing, and changes and passages that fit one item together are joined into it, each under a
// header holding its own label (joinPieces).
type DeliveryPiece struct {
	Label string `json:"label"`
	Text  string `json:"text"`
}

// DeliveryCut is a seat's delivery as cut: the head it was cut at, whether it is the whole report,
// and its pieces in the order they are handed.
type DeliveryCut struct {
	Head   int64           `json:"head"`
	Whole  bool            `json:"whole"`
	Pieces []DeliveryPiece `json:"pieces"`
}

// CutDelivery cuts seatID's delivery from the record as it stands, each piece small enough that
// fits(label, text) holds. subjects is what the seat's report-text items are about
// (ReportTextSubjects): the chair's stale areas; a lens's are cut from the report.
// A seat owed no report text — no report yet, or a role that is handed none — is cut nothing (nil
// pieces).
func CutDelivery(run Run, seatID string, subjects []string, fits func(label, text string) bool) (DeliveryCut, error) {
	var cut DeliveryCut
	role := seatclass.RoleOfSeat(seatID)
	err := readSnapshot(run, func(q recordsql.Querier) error {
		head, err := ReportHeadAt(q)
		if err != nil || head == 0 {
			return err
		}
		report, err := RenderAt(q)
		if err != nil {
			return err
		}
		cut.Head = head
		switch role {
		case "lens":
			if cut.Whole, err = NextDeliveryWhole(q, seatID); err != nil {
				return err
			}
			if cut.Whole {
				cut.Pieces = packWhole(report, fits)
				return nil
			}
			pin, err := PinAt(q, seatID)
			if err != nil {
				return err
			}
			changes, err := changeItemsAfter(q, report, pin, head, seatID)
			if err != nil {
				return err
			}
			passages, err := ownPassages(q, report, seatID)
			if err != nil {
				return err
			}
			cut.Pieces = pieces(changes, passages, fits)
			if len(cut.Pieces) == 0 {
				cut.Pieces = []DeliveryPiece{{Label: "THE REPORT SINCE YOUR PIN", Text: "The report has not changed since your pin, and you hold no gap of your own: nothing of it is new to you this sitting."}}
			}
		case "chair":
			for _, area := range subjects {
				cs, err := areaChangeItems(q, report, area, head)
				if err != nil {
					return err
				}
				cut.Pieces = append(cut.Pieces, pieces(cs, nil, fits)...)
			}
		}
		return nil
	})
	return cut, err
}

// packWhole is the report's sections in order, packed into pieces that fit; a section that does not
// fit alone is split (splitFit). The pieces' text, concatenated, is the report.
func packWhole(report string, fits func(label, text string) bool) []DeliveryPiece {
	const label = "THE WHOLE REPORT"
	var units []string
	for rest := report; rest != ""; {
		i := strings.Index(rest[1:], "\n## ")
		if i < 0 {
			units = append(units, rest)
			break
		}
		units = append(units, rest[:i+2])
		rest = rest[i+2:]
	}
	var out []DeliveryPiece
	cur := ""
	flush := func() {
		if cur != "" {
			out = append(out, DeliveryPiece{Label: label, Text: cur})
			cur = ""
		}
	}
	for _, u := range units {
		if fits(label, cur+u) {
			cur += u
			continue
		}
		flush()
		if fits(label, u) {
			cur = u
			continue
		}
		for _, part := range splitFit(u, func(s string) bool { return fits(label, s) }) {
			out = append(out, DeliveryPiece{Label: label, Text: part})
		}
	}
	flush()
	return out
}

// splitFit splits text into consecutive pieces that each fit, at block boundaries, then sentence
// boundaries, then word boundaries, then characters; the pieces concatenated are text.
func splitFit(text string, fits func(string) bool) []string {
	if fits(text) {
		return []string{text}
	}
	for _, cuts := range [][]int{blockCuts(text), sentenceCuts(text), wordCuts(text)} {
		if len(cuts) == 0 {
			continue
		}
		var out []string
		from, last := 0, 0
		ok := true
		for _, c := range append(cuts, len(text)) {
			if c <= from {
				continue
			}
			if fits(text[from:c]) {
				last = c
				continue
			}
			if last == from {
				ok = false
				break
			}
			out = append(out, text[from:last])
			from = last
			if !fits(text[from:c]) {
				ok = false
				break
			}
			last = c
		}
		if ok {
			if from < len(text) {
				out = append(out, text[from:])
			}
			return out
		}
	}
	// A single word over the budget: cut by characters.
	var out []string
	rs := []rune(text)
	from := 0
	for from < len(rs) {
		to := from + 1
		for to < len(rs) && fits(string(rs[from:to+1])) {
			to++
		}
		out = append(out, string(rs[from:to]))
		from = to
	}
	return out
}

func blockCuts(text string) []int {
	var out []int
	for _, b := range anchor.Blocks(text) {
		if b.Start > 0 {
			out = append(out, b.Start)
		}
	}
	return out
}

func sentenceCuts(text string) []int {
	var out []int
	for _, s := range anchor.Sentences(text) {
		if s[0] > 0 {
			out = append(out, s[0])
		}
	}
	return out
}

func wordCuts(text string) []int {
	var out []int
	for i, r := range text {
		if i > 0 && unicode.IsSpace(r) {
			out = append(out, i)
		}
	}
	return out
}

// change is one head move: the edit's stamped paragraphs before and after it, or a part's text as
// the new side, under the heading of the section its new side now stands in.
type change struct {
	event                  int64
	heading, before, after string
}

// sameWords is whether the change moved anchors alone.
func (c change) sameWords() bool { return anchortext.Visible(c.before) == anchortext.Visible(c.after) }

// changesAfterSQL is the head moves (the head_move view) after ?1 and at or before ?2, in record
// order: each edit's stamped paragraphs, and each part's text as the new side. With ?3 set, only the
// area_change rows of that lens.
const changesAfterSQL = `SELECT h."event_id",
    COALESCE(ed."old_paragraphs", ''), COALESCE(ed."new_paragraphs", p."text", '')
  FROM "head_move" h
  LEFT JOIN "blue_edit" ed ON ed."event_id" = h."event_id"
  LEFT JOIN "report_part" p ON p."event_id" = h."event_id"
  WHERE h."event_id" > ?1 AND h."event_id" <= ?2
    AND (?3 = '' OR h."event_id" IN (SELECT a."change" FROM "area_change" a WHERE a."seat_id" = ?3))
  ORDER BY h."event_id"`

// headMoveTextAfter is each head move after pin and at or before head; with area set, the area_change
// rows of that lens (pin is then not read).
func headMoveTextAfter(q recordsql.Querier, report string, pin, head int64, area string) ([]change, error) {
	rows, err := q.Query(changesAfterSQL, pin, head, area)
	if err != nil {
		return nil, fmt.Errorf("reading the changes after the pin: %w", err)
	}
	defer rows.Close()
	var out []change
	for rows.Next() {
		var c change
		if err := rows.Scan(&c.event, &c.before, &c.after); err != nil {
			return nil, err
		}
		c.heading = headingOf(report, c.after)
		out = append(out, c)
	}
	return out, rows.Err()
}

// changeItemsAfter is a lens's changes after its pin and at or before head, as change pieces, each
// naming the lens's own gaps whose sentence it changed or cut. A move whose two sides differ only in
// anchors is no change.
func changeItemsAfter(q recordsql.Querier, report string, pin, head int64, seatID string) ([]DeliveryPiece, error) {
	changes, err := headMoveTextAfter(q, report, pin, head, "")
	if err != nil {
		return nil, err
	}
	var out []DeliveryPiece
	for _, c := range changes {
		if c.sameWords() {
			continue
		}
		own, err := ownGapsChanged(q, c.event, seatID)
		if err != nil {
			return nil, err
		}
		out = append(out, DeliveryPiece{Label: "A CHANGE TO THE REPORT", Text: own + c.text()})
	}
	return out, nil
}

// areaChangeItems is the changes of a stale area the chair has not borne, at or before head: one piece
// for each area_change row, numbered in record order.
//
// EVERY ROW IS A PIECE, ONE THAT MOVED ONLY ANCHORS INCLUDED. The spot-check stamps the same rows
// (stampSpotCheckChanges) and takes one bearing for each, by position, so a row left out here would be
// a change the chair is asked to bear and was never handed.
func areaChangeItems(q recordsql.Querier, report, area string, head int64) ([]DeliveryPiece, error) {
	changes, err := headMoveTextAfter(q, report, -1, head, area)
	if err != nil {
		return nil, err
	}
	out := make([]DeliveryPiece, 0, len(changes))
	for i, c := range changes {
		text := c.text()
		if c.sameWords() {
			text = "Only anchors moved here: the words are the same before and after.\n\n" + text
		}
		out = append(out, DeliveryPiece{Label: fmt.Sprintf("CHANGE %d OF %d BEHIND %s'S PIN", i+1, len(changes), area), Text: text})
	}
	return out, nil
}

// ownGapsChangedSQL is the gaps ?2 minted whose sentence edit ?1 changed or cut, in mint order, with
// whether each is open and its recorded location.
const ownGapsChangedSQL = `SELECT m."gap_id", g."open", COALESCE(m."location", '')
  FROM "mint" m JOIN "events" e ON e."id" = m."event_id" JOIN "gap" g ON g."gap_id" = m."gap_id"
  WHERE e."seat_id" = ?2 AND m."gap_id" IN (
    SELECT r."value" FROM "blue_edit_reopened" r WHERE r."event_id" = ?1
    UNION
    SELECT x."value" FROM "blue_edit_removed_anchors" x WHERE x."event_id" = ?1)
  ORDER BY m."event_id"`

// ownGapsChanged is the lines a lens's change item opens with: each gap of its own whose sentence the
// edit changed or cut, with its recorded location, "" where there is none.
func ownGapsChanged(q recordsql.Querier, edit int64, seatID string) (string, error) {
	rows, err := q.Query(ownGapsChangedSQL, edit, seatID)
	if err != nil {
		return "", fmt.Errorf("asking which of %s's gaps the change touched: %w", seatID, err)
	}
	defer rows.Close()
	var b strings.Builder
	for rows.Next() {
		var id, location string
		var open bool
		if err := rows.Scan(&id, &open, &location); err != nil {
			return "", err
		}
		state := "closed"
		if open {
			state = "open"
		}
		fmt.Fprintf(&b, "It changed or cut the sentence of your %s gap %s", state, id)
		if location != "" {
			fmt.Fprintf(&b, ", recorded at: %s", location)
		}
		b.WriteString("\n\n")
	}
	return b.String(), rows.Err()
}

// headingOf is the heading of the section of report the text stands in, "" where it is not found.
func headingOf(report, text string) string {
	i := strings.Index(report, text)
	if text == "" || i < 0 {
		return ""
	}
	from, level := reportheading.SectionStart(report, i)
	if level == 0 {
		return ""
	}
	line := report[from:]
	if j := strings.IndexByte(line, '\n'); j >= 0 {
		line = line[:j]
	}
	return line
}

// text renders a change: its section, then its paragraphs before and after; an empty side is shown as
// added or removed.
func (c change) text() string {
	var b strings.Builder
	if c.heading != "" {
		b.WriteString("In section: " + c.heading + "\n\n")
	}
	switch {
	case c.before == "":
		b.WriteString("ADDED:\n" + c.after)
	case c.after == "":
		b.WriteString("REMOVED:\n" + c.before)
	default:
		b.WriteString("BEFORE:\n" + c.before + "\n\nAFTER:\n" + c.after)
	}
	return b.String()
}

// ownPassagesSQL is the gaps seatID minted, in mint order, with their recorded location.
const ownPassagesSQL = `SELECT m."gap_id", COALESCE(m."location", '') FROM "mint" m JOIN "events" e ON e."id" = m."event_id"
  WHERE e."seat_id" = ?1 ORDER BY m."event_id"`

// ownPassages is the passage of each gap the lens minted, open or closed.
func ownPassages(q recordsql.Querier, report, seatID string) ([]DeliveryPiece, error) {
	return gapPassages(q, report, ownPassagesSQL, seatID)
}

// gapPassageSQL is gap ?1 and its recorded location.
const gapPassageSQL = `SELECT "gap_id", COALESCE("location", '') FROM "mint" WHERE "gap_id" = ?1`

// latestReopeningSQL is the stamped paragraphs before the latest edit whose reopened lists gap ?1,
// or whose removed_anchors does: a pure cut of the gap's marker, whose old paragraphs are the gap's
// passage once its text is gone.
const latestReopeningSQL = `SELECT COALESCE(b."old_paragraphs", '') FROM (
    SELECT r."event_id" FROM "blue_edit_reopened" r WHERE r."value" = ?1
    UNION ALL
    SELECT x."event_id" FROM "blue_edit_removed_anchors" x WHERE x."value" = ?1
  ) w JOIN "blue_edit" b ON b."event_id" = w."event_id"
  ORDER BY w."event_id" DESC LIMIT 1`

// gapPassages is the passage of each gap the statement names: the gap's section as it stands
// (PassageAround); for a gap whose anchor is gone, the paragraph that held it before the
// latest edit that reopened it or cut it; with neither, its recorded location.
func gapPassages(q recordsql.Querier, report, stmt, arg string) ([]DeliveryPiece, error) {
	rows, err := q.Query(stmt, arg)
	if err != nil {
		return nil, fmt.Errorf("reading the gaps whose passages are delivered: %w", err)
	}
	type gap struct{ id, location string }
	var gaps []gap
	for rows.Next() {
		var g gap
		if err := rows.Scan(&g.id, &g.location); err != nil {
			rows.Close()
			return nil, err
		}
		gaps = append(gaps, g)
	}
	rows.Close()
	var out []DeliveryPiece
	for _, g := range gaps {
		tok := anchor.Token(g.id)
		if at := strings.Index(report, tok); at >= 0 {
			out = append(out, DeliveryPiece{Label: "THE PASSAGE OF GAP " + g.id, Text: PassageAround(report, at)})
			continue
		}
		var before string
		if err := q.QueryRow(latestReopeningSQL, g.id).Scan(&before); err == nil && before != "" {
			for _, b := range anchor.Blocks(before) {
				if p := before[b.Start:b.End]; strings.Contains(p, tok) {
					out = append(out, DeliveryPiece{Label: "THE PASSAGE OF GAP " + g.id + ", AS IT STOOD BEFORE THE LATEST EDIT THAT CHANGED OR CUT ITS SENTENCE", Text: p})
					break
				}
			}
			continue
		}
		out = append(out, DeliveryPiece{Label: "THE PASSAGE OF GAP " + g.id + ", ITS MARKER NOT IN THE REPORT; ITS RECORDED LOCATION", Text: g.location})
	}
	return out, nil
}

// pieces is the changes, then each passage no other piece carries whole, packed into items that fit.
// Consecutive ones share an item while the item as it is joined (joinPieces) fits. One too large for
// an item of its own is split across consecutive items that hold nothing else, each after the first
// labelled as continuing.
func pieces(changes, passages []DeliveryPiece, fits func(label, text string) bool) []DeliveryPiece {
	var out, held []DeliveryPiece
	heldChanges := 0
	flush := func() {
		if len(held) > 0 {
			out = append(out, joinPieces(held, heldChanges))
			held, heldChanges = nil, 0
		}
	}
	all := append(append([]DeliveryPiece{}, changes...), passages...)
	for i, p := range all {
		passage := i >= len(changes)
		if passage && carriedElsewhere(p.Text, all, i) {
			continue
		}
		parts := splitFit(p.Text, func(s string) bool { return fits(p.Label+" (continued)", s) })
		if len(parts) != 1 {
			flush()
			for k, t := range parts {
				label := p.Label
				if k > 0 {
					label += " (continued)"
				}
				out = append(out, DeliveryPiece{Label: label, Text: t})
			}
			continue
		}
		change := 0
		if !passage {
			change = 1
		}
		if j := joinPieces(append(held[:len(held):len(held)], p), heldChanges+change); len(held) > 0 && !fits(j.Label, j.Text) {
			flush()
		}
		held, heldChanges = append(held, p), heldChanges+change
	}
	flush()
	return out
}

// joinPieces is the item that holds ps, of which the first changes are changes and the rest passages.
// One piece is the item, as cut. Several take a label counting them, and their text is each piece's
// own label as a header, a line of its own above the piece's text, in order: the item's label is all
// a seat is told of what the item is, so a piece keeps its own where the item's can no longer say it.
// A header is the word a seat's surface already has for the line that names what stands under it.
func joinPieces(ps []DeliveryPiece, changes int) DeliveryPiece {
	if len(ps) == 1 {
		return ps[0]
	}
	var counts []string
	for _, k := range []struct {
		n    int
		noun string
	}{{changes, "CHANGE"}, {len(ps) - changes, "PASSAGE"}} {
		switch {
		case k.n == 1:
			counts = append(counts, "1 "+k.noun)
		case k.n > 1:
			counts = append(counts, fmt.Sprintf("%d %sS", k.n, k.noun))
		}
	}
	texts := make([]string, len(ps))
	for i, p := range ps {
		texts[i] = "=== " + p.Label + " ===\n\n" + p.Text
	}
	return DeliveryPiece{Label: strings.Join(counts, " AND ") + ", EACH UNDER A HEADER NAMING IT", Text: strings.Join(texts, "\n\n")}
}

// carriedElsewhere is whether another piece of the delivery holds every character of text.
func carriedElsewhere(text string, all []DeliveryPiece, self int) bool {
	for j, q := range all {
		if j != self && strings.Contains(q.Text, text) && (j < self || len(q.Text) > len(text)) {
			return true
		}
	}
	return false
}
