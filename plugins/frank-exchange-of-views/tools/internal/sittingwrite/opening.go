package sittingwrite

import (
	"fmt"
	"io"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
)

// A SEAT WHOSE WORK OPENS WITH REPORT TEXT IS HANDED THE FIRST ITEM OF IT AT DISPATCH, by a SubagentStart
// entry of its own (`-deliver opening`), because each hook on that event has the harness's cap to itself.
// A seat handed only a promise of text has nothing to judge, so it makes a call for nothing: 69 of the 71
// lens sittings of universe-2087 opened by reading their own work list.
//
// THE EVENT'S ENTRIES RUN AT ONCE, and another of them opens the sitting this text is owed in. So this one
// waits until the record binds the agent to its seat, which that opening does and nothing before it can:
// read sooner, the seat's latest sitting is an earlier one's.
//
// THE TEXT IS COUNTED AS HANDED ONLY ONCE IT WENT OUT: WriteOpening prints the item and counts nothing, and
// the hook, its response written, says so (WriteOpeningReached), which counts the item and records the
// delivery where it was the last. A report_read cannot be taken back, so it is never written on a hope.
//
// WHATEVER FAILS HERE LEAVES THE ITEM TO THE SEAT'S FIRST CALL (WriteNext), as for a seat with no
// SubagentStart, a resumed one: that route alone calls a delivery stuck and ends a turn on it.
const (
	// Opening is the phase that prints a dispatched seat's opening text (WriteOpening).
	Opening Phase = "opening"
	// OpeningReached is the phase that counts that text as handed (WriteOpeningReached).
	OpeningReached Phase = "opening-reached"
)

// openingWait is how long WriteOpening waits for the sitting to open (a variable so a test need not wait
// it out).
var openingWait = 5 * time.Second

// WriteOpening prints the first item of report text for a dispatched seat whose queue opens with it, and
// nothing for any other agent. It cuts and stores the delivery (reportCut), with nothing counted as handed.
func WriteOpening(runDir, agentID, agentType string, out io.Writer) error {
	seat, run, err := openingSeat(runDir, agentID, agentType)
	if err != nil || seat == "" {
		return err
	}
	if err := untilSat(run, agentID); err != nil {
		return err
	}
	return withOpening(run, seat, agentID, func(w record.WorkJSON, path string, prev delivered) error {
		q := record.QueueOf(w)
		if len(q) == 0 || q[0].Kind != record.ItemReportText {
			return nil
		}
		text, now, err := nextReportItem(run, seat, record.ReportTextSubjects(w), prev)
		if err != nil {
			return err
		}
		now.Queue = queueKeys(q)
		if err := writeDelivered(path, now); err != nil {
			return err
		}
		_, err = io.WriteString(out, text)
		return err
	})
}

// WriteOpeningReached counts the item WriteOpening printed as handed, and records the delivery where it was
// the last.
func WriteOpeningReached(runDir, agentID, agentType string) error {
	seat, run, err := openingSeat(runDir, agentID, agentType)
	if err != nil || seat == "" {
		return err
	}
	return withOpening(run, seat, agentID, func(_ record.WorkJSON, path string, prev delivered) error {
		if prev.Report == nil {
			return fmt.Errorf("sittingwrite: %s's opening text reached it and its sitting holds no delivery", seat)
		}
		if prev.Report, err = countHanded(run, seat, prev.Report); err != nil {
			return err
		}
		return writeDelivered(path, prev)
	})
}

// openingSeat is the seat agentType names, where report text is delivered to it, and "" otherwise.
func openingSeat(runDir, agentID, agentType string) (string, record.Run, error) {
	if err := deliveryAgent(agentID); err != nil {
		return "", record.Run{}, err
	}
	seat, known := record.SeatOfAgentType(agentType)
	if !known || !record.OwedReportText(seatclass.RoleOfSeat(seat)) {
		return "", record.Run{}, nil
	}
	run, err := record.NewRun(runDir)
	return seat, run, err
}

// untilSat waits until the record binds agentID to a seat: the entry that opens its sitting has.
func untilSat(run record.Run, agentID string) error {
	for by := time.Now().Add(openingWait); ; time.Sleep(20 * time.Millisecond) {
		if _, sat, err := record.SeatOfAgent(run, agentID); err != nil || sat {
			return err
		}
		if time.Now().After(by) {
			return fmt.Errorf("sittingwrite: no sitting of %s opened in %v, so its first call hands its opening text", agentID, openingWait)
		}
	}
}

// withOpening calls f over the seat's work and its sitting's delivery, under the delivery's lock — unless an
// item of that delivery was already handed, when there is nothing for a dispatch to hand or count.
func withOpening(run record.Run, seat, agentID string, f func(record.WorkJSON, string, delivered) error) error {
	w, err := record.WorkOfSeat(run, seatclass.RoleOfSeat(seat), seat)
	if err != nil {
		return err
	}
	path := deliveryPath(run.Dir(), agentID, w.SittingID())
	unlock, err := lockDelivery(path)
	if err != nil {
		return err
	}
	defer unlock()
	prev, _, err := readDelivered(path)
	if err != nil || prev.Report != nil && prev.Report.Handed > 0 {
		return err
	}
	return f(w, path, prev)
}
