package cli

import (
	"strconv"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// acceptS2 is a second replacement of acceptS, other than acceptN.
const acceptS2 = "Costs rose by a third across the first quarter"

// A STATEMENT IS NOT RESTATED: ONE CLOSING PER PARTY PER DOCKETING (§III.B4, "its side does not
// restate"; closing-red, "no restatement: a broken statement loses"; R9 finding 1). The bench rules on
// each party's closing, the freeze holds it, and the author's accept takes it, so a second closing of
// the same party on the docketing standing — in a later sitting, the envelope holding one per sitting —
// is refused naming the first, and every reader reads the one closing. The span opens at the
// docketing's row, and for a proposal at its filing, so a closing filed in the raiser's window is the
// first of the docketing that holds the proposal.
func TestAPartysSecondClosingOnADocketingIsRefused(t *testing.T) {
	firstClosing := func(t *testing.T, runDir, gap string) string {
		t.Helper()
		if out, err := redStates(t, runDir, gap); err != nil {
			t.Fatalf("the raiser's first closing: %v\n%s", err, out)
		}
		return lastClosingID(t, runDir)
	}
	restate := func(t *testing.T, runDir, gap, first string) {
		t.Helper()
		asSeat(t, runDir, lensSeat, "register")
		closings := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING)
		out, err := redStates(t, runDir, gap, "--quote", acceptS+".", "--new", acceptS2+".")
		heldRefusal(t, "the raiser's second closing", out, err, gap, first)
		if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING); got != closings {
			st, _, _ := record.StatementOf(runtest.Open(t, runDir), gap)
			t.Errorf("closings on the record %d, want %d: the author's accept now takes %q", got, closings, st.FixNew)
		}
	}
	t.Run("at impasse", func(t *testing.T) {
		runDir, gap, d := positionsRun(t)
		first := firstClosing(t, runDir, gap)
		restate(t, runDir, gap, first)
		p, _, err := record.PositionsOf(runtest.Open(t, runDir), d)
		st, _, serr := record.StatementOf(runtest.Open(t, runDir), gap)
		if err != nil || serr != nil || p.Road.GetFixNew() != acceptN+"." || st.FixNew != acceptN+"." {
			t.Errorf("the bench reads %q and the author's accept takes %q (%v, %v); both read the one closing, %q", p.Road.GetFixNew(), st.FixNew, err, serr, acceptN+".")
		}
		// THE AUTHOR'S SECOND CLOSING is refused as the raiser's is.
		if out, err := blueStates(t, runDir, gap, "not_a_defect"); err != nil {
			t.Fatalf("the author's first closing: %v\n%s", err, out)
		}
		firstBlue := lastClosingID(t, runDir)
		asSeat(t, runDir, blueSeat, "register")
		out, err := blueStates(t, runDir, gap, "repaired")
		heldRefusal(t, "the author's second closing", out, err, gap, firstBlue)
	})
	t.Run("in the raiser's window, then docketed", func(t *testing.T) {
		runDir := acceptRun(t)
		gap, err := mintQuote(t, runDir, "G", acceptS+".")
		if err != nil {
			t.Fatal(err)
		}
		exchangeOn(t, runDir, gap)
		m := proposeClose(t, runDir, blueSeat, gap, "defect_owed_elsewhere", "the engine owns this")
		first := firstClosing(t, runDir, gap)
		restate(t, runDir, gap, first)
		docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, m)
		restate(t, runDir, gap, first)
	})
}

// lastClosingID is the event id of the latest closing on the run's record, as a refusal names it.
func lastClosingID(t *testing.T, runDir string) string {
	t.Helper()
	var id int64
	if err := openRunDB(t, runDir).QueryRow(`SELECT max("event_id") FROM "closing"`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return "event " + strconv.FormatInt(id, 10)
}
