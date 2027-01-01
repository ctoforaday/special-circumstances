package sittingwrite

import (
	"fmt"
	"io"
	"os"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	// THE REPORT RENDERER, LINKED FOR ITS REGISTRATION. The work list places each quote gap in the
	// report as it stands, and record renders the report through whatever internal/reportproj
	// registered at init — record cannot import it (reportproj imports record). A binary that
	// renders a view without this line reads every quote gap `unrendered` while feov-record, over
	// the same record at the same head, reads it `marked`; integration/surface holds every binary
	// that links the record to linking the renderer.
	_ "github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportproj"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// THE WORK LIST ARRIVES WITH THE SEAT (#1122).
//
// A seat could not learn that it owed nothing without asking, so the cheapest empty sitting was one
// call and never zero: measured on the 2026-09-22 smoke, 0 of 13 empty sittings took the affordance
// #1089 gave them, and on universe-m9 the floor across 37 sittings was two calls, five no-work lens
// sittings sitting exactly on it.
//
// The record knows the answer at dispatch. SubagentStart fires once and delivers to the SEAT's
// context (plans/hook-surface-spike.md §10, re-measured 2026-09-25), the configuration names the seat
// wherever it is one-to-one, and the sitting_open this process has just written is what satisfies the
// dispatch — so by the time this runs the list is both computable and correct.
//
// IT IS THE PROJECTION'S OWN BYTES, NOT A SECOND AUTHOR OF THE SEAT'S DUTIES. Everything the seat is
// told about what it owes, what it may do, and whether ending its turn now is the correct act is
// written by record.SittingOf and reaches every other reader identically. What the preamble adds is
// the ONE fact only this channel can state — that the seat is already holding it — because the help
// page cannot say it (a resumed dispatch fires no SubagentStart, #1111, and that seat must still ask).
const (
	// unreadable is the preamble on a list that could NOT be read, and it exists so that this case
	// and an empty list are not the same bytes. A seat handed "nothing is open to you" when the truth
	// is "nothing was determined" ends its turn on a measurement that never happened.
	unreadable = "YOUR WORK LIST COULD NOT BE READ, and that is NOT the same as nothing being open to " +
		"you: nothing was determined. Read it from your own surface before you act, and treat what " +
		"follows as the reason this delivery failed rather than as your work."
)

// injectWorkList renders the seat's work list for the SubagentStart hook to hand to the seat, or the
// loud statement that it could not be rendered.
//
// IT RETURNS NOTHING RATHER THAN A PLACEHOLDER WHERE THE SEAT IS UNKNOWABLE. blue-lane seats every
// lane, so nothing but a lane's own register can say which one sat; an injection there would have to
// guess. Every other configuration seats one seat.
//
// A WRITE FAULT IS NOT THIS FUNCTION'S TO REPORT. The caller has already appended the span and
// returns its own error; this one either produces text for the seat or produces nothing.
func injectWorkList(run record.Run, agentID, agentType, engine string, out io.Writer) {
	seat, known := record.SeatOfAgentType(agentType)
	if !known {
		return
	}
	injectSeatWork(run, agentID, seat, engine, out)
}

// injectSeatWork is a seat's delivery at dispatch (delivery.go): its standing, the head of its queue
// in full, and the index — and what it was handed, stored for the first call after it to compare
// against (WriteNextItem). A store that fails costs the comparison and never the delivery: the first
// call after it hands the head of the queue again.
//
// THIS DELIVERY HOLDS NO REPORT TEXT. Where the head of the queue is report text, the seat is handed its
// standing — a lens's pin decides how it audits the text — with the text named as the current item, and
// nothing is stored: the text's first item comes from an entry of its own (WriteOpening), which stores it.
func injectSeatWork(run record.Run, agentID, seat, engine string, out io.Writer) {
	role := seatclass.RoleOfSeat(seat)
	w, err := record.WorkOfSeat(run, role, seat)
	if err != nil {
		fmt.Fprintf(out, "%s\n\n%v\n", unreadable, err)
		return
	}
	w = deliverable(w, engine)
	q := record.QueueOf(w)
	if !record.WorkArrivesAsItems(role, seat) && len(q) == 0 {
		return
	}
	if len(q) == 0 || q[0].Kind != record.ItemReportText {
		if err := recordDelivered(run.Dir(), agentID, w, q); err != nil {
			fmt.Fprintf(os.Stderr, "sittingwrite: storing what %s was handed: %v\n", agentID, err)
		}
	}
	io.WriteString(out, renderDispatch(w, q))
}
