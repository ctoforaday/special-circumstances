package sittingwrite

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchor"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/anchortext"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/bluedoc"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// EVERY SEAT IS HANDED ITS WORK ONE ITEM AT A TIME (gblock 2026-11-06 and 2026-11-13).
//
// The whole work list was the lens's delivery, and most of it was not the lens's work: across 248
// archived lens sittings over nine runs, 217 held no blocking or readied item of the lens's own,
// and the bulk of each delivery was other lenses' open gaps — every one with its passage, backing
// and problem. A delivery over the harness's 10,000-character cap is not delivered at all: it is
// spilled to a file in the PARENT session, and the seat sees a two-kilobyte preview (measured on
// claude 2.1.358, at SubagentStart and PostToolUse: 10,000 decoded characters arrive whole, 10,050 do
// not, and each hook on the event has the cap to itself). So a seat is handed a header, the head of its queue (record.QueueOf) in full,
// and one line for everything else, and the next item arrives after the call that discharged this
// one (WriteNextItem). Report text is handed the same way: a seat whose queue opens with it is handed its standing here
// and the first item of text beside it (WriteOpening), and each other item after a call.

// DeliveryBudget is the most a seat's delivery may hold, in bytes of additionalContext, below the
// harness's 10,000-character cap with room for the document that carries it. A delivery over it
// gives way in a fixed order until it fits (fitted), and says what it cut in a field.
const DeliveryBudget = 9000

// passageUnplaced is what an item says where its gap's sentence is not in the gap's passage.
const passageUnplaced = "the sentence in `location` was not found in its section of the report, so no passage is " +
	"handed here; your work list holds the section whole"

// clipContext is how much of a clipped passage is kept on each side of the gap's location.
const clipContext = 400

const (
	// dispatchArrived is the preamble on a seat's delivery at dispatch. It names no command: the surface
	// owns the verbs, and the whole list is where the seat finds everything else.
	dispatchArrived = "YOUR WORK, read from this run's record as it is handed to you, " +
		"one item at a time. `current` is the item to work now, in full, with the gap it is about; `index` " +
		"is one line for each other item queued for you and each other open gap on the board, and " +
		"`estopped` one line for each bench ruling you may not re-raise. " + standingFields +
		" A field ending `_clipped` marks a part of the current gap cut short for the same reason: a clipped `backing` is its anchors " +
		"without their readings, which the evidence view gives an anchor at a time, and a clipped `edited_since` is each " +
		"edit's epoch and editor without its text, which the changes view gives for the gap; a clipped passage, problem, " +
		"fix or check is whole on your work list. Everything you owe is handed to you this way, so nothing need be " +
		"looked up before you start: the next item arrives after the call of yours that the record shows discharged this one."

	// standingFields says what a delivery's `sitting` holds, and what a cut in it looks like.
	standingFields = "`sitting` is your standing: " +
		"whether anything blocks you finishing, a lens's pin (`last_read`), the items " +
		"that are not queued (`notes`), the bench's holdings (`declarations`), each gap one names beside " +
		"where the board says it stands now, granted relief (`relief`), and each gap blue is engaged on that its lens closed " +
		"before blue sat (`found_closed`), which owes no answer. A count in a field ending " +
		"`_omitted` is that many entries left out to keep this delivery whole; your work list holds them."

	// nextArrived is the preamble on the item handed after a call that discharged the one before it.
	nextArrived = "YOUR NEXT ITEM: the record shows the one you were working discharged, or gone from your list. " +
		"`current` is the item to work now, in full; `index` is the rest of your queue and the other open gaps."

	// changedArrived is the preamble on the current item handed again because the record moved it.
	changedArrived = "YOUR CURRENT ITEM CHANGED on the record since it was handed to you " +
		"(`changed_since_delivered`): it is still the item to work, and this is it as it stands now."
)

// textArrives is the preamble on a seat's delivery at dispatch when its work opens with report text: the
// text is `current`, and this is the standing it is worked under. ITS FIRST ITEM IS HANDED BY ANOTHER HOOK
// OF THE SAME EVENT (WriteOpening), which can fail while this one works, so the words hold in both cases.
func textArrives(role string) string {
	return "YOUR STANDING, read from this run's record as it is handed to you. YOUR WORK THIS SITTING OPENS WITH REPORT TEXT (`current`), " +
		"and it arrives one numbered item at a time. Item 1 is handed to you beside this, under `REPORT TEXT`: start by judging it. Each later item arrives after a tool call of yours, whichever tool, and so does item 1 where it is not here. Work each item as it arrives; " + record.DeliveryHolds(role) +
		" wait until all of the report text owed to you has been delivered, and the rest of your work follows it on the same chain. " + standingFields +
		" `index` is one line for each other item queued for you, and `estopped` one line for each bench ruling you may not re-raise; the other open gaps on the board come as one line each with the first item after the text. " +
		"Everything you owe is handed to you this way, so nothing need be looked up before you start."
}

// seatDelivery is what a seat is handed: its standing, the current item, and the index.
type seatDelivery struct {
	Sitting  *seatStanding  `json:"sitting,omitempty"`
	Current  *deliveredItem `json:"current"`
	Index    []string       `json:"index"`
	Estopped []string       `json:"estopped,omitempty"`
	// IndexOmitted and EstoppedOmitted count the lines cut from the end of Index and Estopped to keep
	// the delivery within DeliveryBudget (fitted); the work list on the seat's surface holds them all.
	IndexOmitted    int `json:"index_omitted,omitempty"`
	EstoppedOmitted int `json:"estopped_omitted,omitempty"`
}

// seatStanding is the sitting's header: the work list's sitting without its items, the counts, the
// items that are not queued, and the bench's holdings and granted relief — inline where they fit,
// one line each where they do not.
type seatStanding struct {
	Seat     string               `json:"seat"`
	Role     string               `json:"role"`
	Complete bool                 `json:"complete"`
	LastRead *record.LastReadJSON `json:"last_read,omitempty"`
	Counts   struct {
		Open     int `json:"open"`
		Estopped int `json:"estopped"`
		Queued   int `json:"queued"`
	} `json:"counts"`
	// Notes are the list's items that are not queued: the log channel, news of a closure,
	// an anchor no check of this sitting can reach, the statement that nothing is owed.
	// Each is whole where the delivery fits, and one line an entry where it would not (fitted).
	Notes        any `json:"notes"`
	Declarations any `json:"declarations"`
	Relief       any `json:"relief"`
	// FoundClosed is one line for each gap blue's dispatch engages it on that its lens closed before
	// blue sat (EngagedJSON.FoundClosed): the gap, the seat that closed it, and the fate it gave.
	FoundClosed []string `json:"found_closed,omitempty"`
	// NotesOmitted, DeclarationsOmitted, ReliefOmitted and FoundClosedOmitted count the lines cut from the end of each to
	// keep the delivery within DeliveryBudget; the work list on the seat's surface holds them all.
	NotesOmitted        int `json:"notes_omitted,omitempty"`
	DeclarationsOmitted int `json:"declarations_omitted,omitempty"`
	ReliefOmitted       int `json:"relief_omitted,omitempty"`
	FoundClosedOmitted  int `json:"found_closed_omitted,omitempty"`
	// w is the list the standing was read from, for the one-line forms; never rendered.
	w record.WorkJSON
}

// deliveredItem is a queue entry as the seat is handed it.
type deliveredItem struct {
	Key     string              `json:"key"`
	Kind    record.ItemKind     `json:"kind"`
	Subject *record.ItemSubject `json:"subject,omitempty"`
	Blocks  bool                `json:"blocks"`
	// ChangedSinceDelivered marks an item handed again because the record moved it under the seat.
	ChangedSinceDelivered bool          `json:"changed_since_delivered,omitempty"`
	Items                 []record.Item `json:"items"`
	// ItemsOmitted counts the items cut from the end of Items to keep the delivery within
	// DeliveryBudget (fitted); the work list holds them all.
	ItemsOmitted int           `json:"items_omitted,omitempty"`
	Gap          *deliveredGap `json:"gap,omitempty"`
}

// deliveredGap is the work list's row for the current item's gap, without the synopsis of a problem
// it carries whole.
type deliveredGap struct {
	record.WorkGapJSON
	// ProblemSynopsis shadows the row's synopsis, and is never set: the shallower field wins the
	// name, and a nil one is omitted.
	ProblemSynopsis *struct{} `json:"problem_synopsis,omitempty"`
	// PassageClipped marks a passage cut to its anchor's sentence and the context around it, to keep
	// the delivery within DeliveryBudget; the whole passage is on the work list.
	PassageClipped bool `json:"passage_clipped,omitempty"`
	// PassageUnplaced stands in for a passage over the budget that does not hold the gap's sentence
	// (passageUnplaced): nothing could be kept of it that is about the gap.
	PassageUnplaced string `json:"passage_unplaced,omitempty"`
	// Backing and EditedSince shadow the row's own: the row's lists where the delivery fits, and the
	// short forms (anchorIDs, editMarks) where it does not — marked BackingClipped and
	// EditedSinceClipped, with entries cut from the end counted in BackingOmitted and
	// EditedSinceOmitted. Never omitted, as on the row: an empty list is an answer.
	Backing            any  `json:"backing"`
	EditedSince        any  `json:"edited_since"`
	BackingClipped     bool `json:"backing_clipped,omitempty"`
	EditedSinceClipped bool `json:"edited_since_clipped,omitempty"`
	BackingOmitted     int  `json:"backing_omitted,omitempty"`
	EditedSinceOmitted int  `json:"edited_since_omitted,omitempty"`
	// ProblemClipped, RequiredFixClipped, AcceptanceCheckClipped, FixOldClipped and FixNewClipped mark
	// that text cut short, the last thing given way; the work list holds it whole.
	ProblemClipped         bool `json:"problem_clipped,omitempty"`
	RequiredFixClipped     bool `json:"required_fix_clipped,omitempty"`
	AcceptanceCheckClipped bool `json:"acceptance_check_clipped,omitempty"`
	FixOldClipped          bool `json:"fix_old_clipped,omitempty"`
	FixNewClipped          bool `json:"fix_new_clipped,omitempty"`
}

// editMark is an edit of the gap's sentence without its text: the changes view holds the pair.
type editMark struct {
	Epoch    int    `json:"epoch"`
	EditedBy string `json:"edited_by"`
}

// inlineHoldings is the most the declarations and relief may take inline before each is one line.
const inlineHoldings = 1500

// RenderDispatchDelivery is a seat's delivery at dispatch, over its work list w: its standing, the head
// of its queue (record.QueueOf) in full, and the index.
func RenderDispatchDelivery(w record.WorkJSON) string { return renderDispatch(w, record.QueueOf(w)) }

// renderDispatch is RenderDispatchDelivery over the queue already read off w. Where the queue opens with
// report text, the index is the seat's own queue and no more: the other open gaps are the board's, and
// come with the list handed whole after the text (WriteNextItem).
func renderDispatch(w record.WorkJSON, q []record.QueueEntry) string {
	if len(q) > 0 && q[0].Kind == record.ItemReportText {
		return fitted(textArrives(w.Sitting.Role), seatDelivery{Sitting: standingOf(w, q), Current: itemOf(q[0], false),
			Index: queueLines(q, 0), Estopped: estoppedLines(w)})
	}
	return renderDispatchAt(w, q, 0)
}

// renderDispatchAt is renderDispatch with the entry at at as the current item.
func renderDispatchAt(w record.WorkJSON, q []record.QueueEntry, at int) string {
	d := seatDelivery{Sitting: standingOf(w, q), Index: indexOf(w, q, at), Estopped: estoppedLines(w)}
	if at < len(q) {
		d.Current = itemOf(q[at], false)
	}
	return fitted(dispatchArrived, d)
}

// renderNext is the item handed after a call: the current entry, and the index of the rest.
func renderNext(w record.WorkJSON, q []record.QueueEntry, at int, changed bool) string {
	d := seatDelivery{Current: itemOf(q[at], changed), Index: indexOf(w, q, at)}
	preamble := nextArrived
	if changed {
		preamble = changedArrived
	}
	return fitted(preamble, d)
}

// fitted renders d under its preamble within DeliveryBudget, measured in BYTES of the rendered
// text — the harness's cap counts characters, and a byte count is never below it. The CURRENT ITEM IS
// ALWAYS DELIVERED, whole but for its gap's passage; everything else gives way, in a fixed order,
// until the delivery fits:
//
//  1. the current gap's passage is cut to the sentence the gap is about and the context around it, or left
//     out, and passage_unplaced says so, where that sentence is not in it;
//  2. the header's notes, declarations and relief become one line an entry;
//  3. lines are cut from the end of the index, then of the estopped lines, then of the notes,
//     the declarations, the relief and the gaps found closed, each cut counted in its *_omitted field;
//  4. the current gap's passage is cut to that sentence alone, as the report prints it;
//  5. its backing becomes its anchor ids (backing_clipped), and its edited_since each edit's epoch and
//     editor (edited_since_clipped) — what a seat needs to ask the evidence and changes views;
//  6. the passage goes, since location holds its sentence and the anchors on it have no limit; then
//     anchor ids, then edit marks, are cut from the end, counted in backing_omitted and
//     edited_since_omitted — each is a pointer the views hold, where the prose below is the work;
//  7. its problem, required fix, acceptance check and fix pair are cut, each to a length halved until
//     the delivery fits, down to nothing, each cut marked in its *_clipped field.
//
// THE RECORD HOLDS NO LIMIT on the length of any of these — a mint's problem, fix and check are the
// lens's prose, a sentence may carry any number of anchors — so no maximum size of the current item
// can be computed from the record, and the budget holds because steps 6 and 7 can cut that prose and
// those lists to nothing. What is never cut is the item's key, kind and items, and the gap's id,
// grades, location and short fields, beside the fixed header (the seat, its standing, its read of
// the report and its budget).
func fitted(preamble string, d seatDelivery) string {
	text := render(preamble, d)
	fits := func() bool { text = render(preamble, d); return len(text) <= DeliveryBudget }
	if len(text) <= DeliveryBudget {
		return text
	}
	var g *deliveredGap
	if d.Current != nil {
		g = d.Current.Gap
	}
	if g != nil {
		if whole := g.Passage; len(whole) > 2*clipContext+len(g.Location) {
			if g.Passage = clipPassage(whole, g.ID, g.Location, clipContext); g.Passage == "" {
				g.PassageUnplaced = passageUnplaced
			} else {
				g.PassageClipped = true
			}
			if fits() {
				return text
			}
		}
	}
	if s := d.Sitting; s != nil {
		s.Notes, s.Declarations, s.Relief = noteLines(s.Notes), oneLine(holdingLines(s.w)), oneLine(reliefLines(s.w))
		if fits() {
			return text
		}
	}
	cuts := []struct {
		lines   *[]string
		omitted *int
	}{{&d.Index, &d.IndexOmitted}, {&d.Estopped, &d.EstoppedOmitted}}
	if s := d.Sitting; s != nil {
		notes, decls, relief := s.Notes.([]string), s.Declarations.([]string), s.Relief.([]string)
		s.Notes, s.Declarations, s.Relief = &notes, &decls, &relief
		cuts = append(cuts, struct {
			lines   *[]string
			omitted *int
		}{&notes, &s.NotesOmitted}, struct {
			lines   *[]string
			omitted *int
		}{&decls, &s.DeclarationsOmitted}, struct {
			lines   *[]string
			omitted *int
		}{&relief, &s.ReliefOmitted}, struct {
			lines   *[]string
			omitted *int
		}{&s.FoundClosed, &s.FoundClosedOmitted})
	}
	for _, c := range cuts {
		for len(*c.lines) > 0 {
			*c.lines = (*c.lines)[:len(*c.lines)-1]
			*c.omitted++
			if fits() {
				return text
			}
		}
	}
	if g == nil {
		// AN ENTRY OF MANY ITEMS AND NO GAP — the voice lens's composed sources (record.QueueOf) — gives
		// way item by item from its end, counted, as the index does: each one is whole on the work list.
		if c := d.Current; c != nil {
			for len(c.Items) > 1 {
				c.Items = c.Items[:len(c.Items)-1]
				c.ItemsOmitted++
				if fits() {
					return text
				}
			}
		}
		return text
	}
	if alone := clipPassage(g.Passage, g.ID, g.Location, 0); alone != "" {
		g.Passage, g.PassageClipped = alone, true
		if fits() {
			return text
		}
	}
	ids, marks := anchorIDs(g.WorkGapJSON.Backing), editMarks(g.WorkGapJSON.EditedSince)
	g.Backing, g.BackingClipped = ids, len(ids) > 0
	g.EditedSince, g.EditedSinceClipped = marks, len(marks) > 0
	if fits() {
		return text
	}
	if g.Passage != "" {
		g.Passage, g.PassageClipped = "", true
		if fits() {
			return text
		}
	}
	for len(ids) > 0 {
		ids = ids[:len(ids)-1]
		g.Backing, g.BackingOmitted = ids, g.BackingOmitted+1
		if fits() {
			return text
		}
	}
	for len(marks) > 0 {
		marks = marks[:len(marks)-1]
		g.EditedSince, g.EditedSinceOmitted = marks, g.EditedSinceOmitted+1
		if fits() {
			return text
		}
	}
	prose := []struct {
		whole   string
		text    *string
		clipped *bool
	}{
		{g.WorkGapJSON.Problem, &g.Problem, &g.ProblemClipped},
		{g.WorkGapJSON.RequiredFix, &g.RequiredFix, &g.RequiredFixClipped},
		{g.WorkGapJSON.AcceptanceCheck, &g.AcceptanceCheck, &g.AcceptanceCheckClipped},
		{g.WorkGapJSON.FixOld, &g.FixOld, &g.FixOldClipped},
		{g.WorkGapJSON.FixNew, &g.FixNew, &g.FixNewClipped},
	}
	longest := 0
	for _, p := range prose {
		longest = max(longest, len([]rune(p.whole)))
	}
	for n := longest / 2; ; n /= 2 {
		for _, p := range prose {
			if len([]rune(p.whole)) > n {
				*p.text, *p.clipped = clip(p.whole, n), true
			}
		}
		if fits() || n == 0 {
			return text
		}
	}
}

// anchorIDs is a gap's backing as its anchor ids alone; the evidence view holds each one's reading.
func anchorIDs(backing []record.GapBackingJSON) []string {
	out := []string{}
	for _, b := range backing {
		out = append(out, b.Anchor)
	}
	return out
}

// editMarks is a gap's edits without their text; the changes view holds each pair.
func editMarks(edits []record.GapEdit) []editMark {
	out := []editMark{}
	for _, e := range edits {
		out = append(out, editMark{Epoch: e.Epoch, EditedBy: e.EditedBy})
	}
	return out
}

// noteLines is the notes, one line each: the item's kind, what it is about, and its sentence cut
// short. Already lines, they are returned as they are.
func noteLines(notes any) []string {
	items, ok := notes.([]record.Item)
	if !ok {
		lines, _ := notes.([]string)
		return lines
	}
	out := []string{}
	for _, it := range items {
		line := string(it.Kind)
		if it.Subject != nil {
			line += " · " + string(it.Subject.Kind) + " " + it.Subject.ID
		}
		out = append(out, line+" · "+clip(it.What, 160))
	}
	return out
}

func oneLine(lines []string) []string {
	if lines == nil {
		return []string{}
	}
	return lines
}

func render(preamble string, d seatDelivery) string {
	b, err := json.MarshalIndent(d, "", " ")
	if err != nil {
		return fmt.Sprintf("%s\n\nthe delivery could not be rendered: %v\n", unreadable, err)
	}
	return preamble + "\n\n" + string(b) + "\n"
}

// standingOf is the delivery's header.
func standingOf(w record.WorkJSON, q []record.QueueEntry) *seatStanding {
	s := &seatStanding{Seat: w.Sitting.Seat, Role: w.Sitting.Role, Complete: w.Sitting.Complete,
		LastRead: w.Sitting.LastRead, w: w}
	notes := []record.Item{}
	s.Counts.Open, s.Counts.Estopped, s.Counts.Queued = w.Counts.Open, w.Counts.Estopped, len(q)
	queued := map[string]bool{}
	for _, e := range q {
		for _, it := range e.Items {
			queued[itemID(it)] = true
		}
	}
	for _, it := range w.Sitting.Open {
		if !queued[itemID(it)] {
			notes = append(notes, it)
		}
	}
	s.Notes = notes
	s.Declarations, s.Relief = holdingsOf(w)
	if w.Engaged != nil {
		for _, c := range w.Engaged.FoundClosed {
			s.FoundClosed = append(s.FoundClosed, fmt.Sprintf("%s · closed by %s · %s", c.ID, c.ClosedBySeat, c.Fate))
		}
	}
	return s
}

// itemID is an item's identity within one read of the list: its fields, the sentence included.
func itemID(it record.Item) string {
	b, _ := json.Marshal(it)
	return string(b)
}

// holdingsOf is the bench's declarations and granted relief, inline where together they fit within
// inlineHoldings, and otherwise one line each.
func holdingsOf(w record.WorkJSON) (declarations, relief any) {
	b, _ := json.Marshal([]any{w.Declarations, w.Relief})
	if len(b) <= inlineHoldings {
		return w.Declarations, w.Relief
	}
	return holdingLines(w), reliefLines(w)
}

// holdingLines is each declaration in one line: its epoch, its holding cut short, and the gaps it
// names with where each stands.
func holdingLines(w record.WorkJSON) []string {
	out := []string{}
	for _, d := range w.Declarations {
		var ids []string
		for _, g := range d.Gaps {
			ids = append(ids, g.ID+" "+g.Status)
		}
		out = append(out, fmt.Sprintf("epoch %d: %s · gaps: %s", d.Epoch, clip(d.Holding, 240), strings.Join(ids, ", ")))
	}
	return out
}

// reliefLines is each granted petition's order in one line.
func reliefLines(w record.WorkJSON) []string {
	out := []string{}
	for _, r := range w.Relief {
		out = append(out, fmt.Sprintf("%s (%s, binds %s, epoch %d): %s", r.Motion, r.Petitioner, r.Binds, r.Epoch, clip(r.Relief, 240)))
	}
	return out
}

// itemOf is a queue entry as the seat is handed it.
func itemOf(e record.QueueEntry, changed bool) *deliveredItem {
	d := &deliveredItem{Key: e.Key, Kind: e.Kind, Subject: e.Subject, Blocks: e.Blocks, ChangedSinceDelivered: changed, Items: e.Items}
	if e.Gap != nil {
		d.Gap = &deliveredGap{WorkGapJSON: *e.Gap, Backing: e.Gap.Backing, EditedSince: e.Gap.EditedSince}
	}
	return d
}

// queueLines is one line per queue entry other than the one at current.
func queueLines(q []record.QueueEntry, current int) []string {
	out := []string{}
	for i, e := range q {
		if i == current {
			continue
		}
		state := "open"
		switch {
		case e.Blocks:
			state = "blocks"
		case e.Kind == record.ItemReaudit && e.Gap != nil && e.Gap.YourTurn:
			state = "readied"
		}
		if e.Gap != nil {
			out = append(out, fmt.Sprintf("%s · %s/%s · %s · %s", e.Gap.ID, e.Kind, e.Gap.Class, e.Gap.MintedBy, state))
			continue
		}
		out = append(out, fmt.Sprintf("%s · %s", e.Key, state))
	}
	return out
}

// indexOf is queueLines, then one line per open gap no queue entry is about.
func indexOf(w record.WorkJSON, q []record.QueueEntry, current int) []string {
	out := queueLines(q, current)
	about := map[string]bool{}
	for _, e := range q {
		if e.Gap != nil {
			about[e.Gap.ID] = true
		}
	}
	for _, list := range [][]record.WorkGapJSON{w.Open, w.ClosingsOwed} {
		for _, g := range list {
			if !about[g.ID] {
				about[g.ID] = true
				state := "open"
				if g.ActedOn {
					state = "acted on"
				}
				out = append(out, fmt.Sprintf("%s · %s · %s · %s", g.ID, g.Class, g.MintedBy, state))
			}
		}
	}
	return out
}

// estoppedLines is one line per gap a standing bench ruling bars: the gap, its class, the ruling's word
// and docketing, what ends its tombstone, and what the ruling settled.
func estoppedLines(w record.WorkJSON) []string {
	out := []string{}
	for _, e := range w.Estopped {
		line := fmt.Sprintf("%s · %s · ruled %s on %s · ends on %s", e.ID, e.Class, e.Ruling.Word, e.Ruling.Docketing, e.Ends)
		if e.Settled != "" {
			line += " · settled: " + clip(e.Settled, 200)
		}
		out = append(out, line)
	}
	return out
}

// clipPassage cuts a gap's passage to the sentence it is about and context bytes either side, widened to
// sentence ends where context is given, and prints what it keeps as the report does, its anchors whole.
// It is "" where the sentence is not in the passage.
func clipPassage(passage, gapID, location string, context int) string {
	from, to, ok := sentenceIn(passage, gapID, location)
	if !ok {
		return ""
	}
	start, end := max(from-context, 0), min(to+context, len(passage))
	if context > 0 {
		if i := strings.LastIndex(passage[:start], ". "); start > 0 && i >= 0 && start-i < context/2 {
			start = i + 2
		}
		if i := strings.Index(passage[end:], ". "); end < len(passage) && i >= 0 && i < context/2 {
			end += i + 1
		}
	}
	start, end = runeStart(passage, start), runeStart(passage, end)
	anchor.Each(passage, func(s, e int, _ string) {
		if s < start && start < e {
			start = s
		}
		if s < end && end < e {
			end = e
		}
	})
	out := passage[start:end]
	if start > 0 {
		out = "…" + out
	}
	if end < len(passage) {
		out += "…"
	}
	return out
}

// sentenceIn is where passage holds the sentence gap gapID is about, its anchors and its full stop
// included. LOCATION IS THE SENTENCE WITH ITS ANCHORS STRIPPED and the passage is the report's own text, so
// it is matched as an acting verb matches a quote (anchortext.LocateAll), which reads past anchors. A
// section may say one sentence twice: the gap's own anchor says which is its.
func sentenceIn(passage, gapID, location string) (from, to int, ok bool) {
	for _, sp := range anchortext.LocateAll(passage, location) {
		run, punct := bluedoc.AbuttingRun(passage, sp[1])
		end := sp[1] + punct + len(run)
		end += len(passage[end:]) - len(strings.TrimLeft(passage[end:], anchortext.TrailingPunct))
		if its := strings.Contains(passage[sp[0]:end], anchor.Token(gapID)); its || !ok {
			from, to, ok = sp[0], end, true
			if its {
				break
			}
		}
	}
	return from, to, ok
}

// runeStart moves i back to the start of the rune it falls in.
func runeStart(s string, i int) int {
	for i > 0 && i < len(s) && s[i]&0xC0 == 0x80 {
		i--
	}
	return i
}

func clip(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n]) + "…"
	}
	return s
}
