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

// EVERY DOCKETING STANDING ON THE GAP IS ASKED FOR THE ONE CLOSING (R11 finding 1). Validate admits two
// docketings standing on one gap, and a closing filed while both stand answers each, so a party whose
// closing one of them already holds is refused naming that docketing and that closing — never only the
// gap's newest, which holds none, and the refusal's docketing and event are the same span's. Every
// reader then reads the one closing: the earlier docketing's positions and the author's accept. A
// grade-movement docketing states no party's position, so a closing it holds is asked only where no
// other stands: the closing a later impasse docketing awaits lands, and is the one both read, and on a
// grade-movement docketing alone a second closing is refused as on any other.
func TestEveryDocketingStandingOnTheGapHoldsTheOneClosing(t *testing.T) {
	reads := func(t *testing.T, runDir, gap, d, want string) {
		t.Helper()
		p, _, err := record.PositionsOf(runtest.Open(t, runDir), d)
		st, _, serr := record.StatementOf(runtest.Open(t, runDir), gap)
		if err != nil || serr != nil || p.Road.GetFixNew() != want || st.FixNew != want {
			t.Errorf("docketing %s's positions read %q and the author's accept takes %q (%v, %v); both read the one closing, %q", d, p.Road.GetFixNew(), st.FixNew, err, serr, want)
		}
	}
	for _, tc := range []struct {
		name  string
		cause recordpb.DocketingCause
		again []string // the raiser's second closing, as the later docketing's question admits it
	}{
		{"an impasse docketing, then grade movement", recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, nil},
		{"an impasse docketing, then another", recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, []string{"--quote", acceptS + ".", "--new", acceptS2 + "."}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			runDir, gap, d1 := positionsRun(t)
			if out, err := redStates(t, runDir, gap); err != nil {
				t.Fatalf("the raiser's closing on %s: %v\n%s", d1, err, out)
			}
			first := lastClosingID(t, runDir)
			docketNow(t, runDir, gap, tc.cause, "")
			asSeat(t, runDir, lensSeat, "register")
			closings := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING)
			out, err := runAt(t, append([]string{"closing", "--run", runDir, "--seat-id", lensSeat, "--id", gap, "--reason", "again"}, tc.again...)...)
			heldRefusal(t, "the raiser's second closing", out, err, gap, first, d1)
			if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING); got != closings {
				t.Errorf("closings on the record %d, want %d", got, closings)
			}
			reads(t, runDir, gap, d1, acceptN+".")
			if tc.cause != recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE {
				return
			}
			if out, err := blueStates(t, runDir, gap, "not_a_defect"); err != nil {
				t.Fatalf("the author's first closing: %v\n%s", err, out)
			}
			firstBlue := lastClosingID(t, runDir)
			asSeat(t, runDir, blueSeat, "register")
			out, err = blueStates(t, runDir, gap, "repaired")
			heldRefusal(t, "the author's second closing", out, err, gap, firstBlue, d1)
		})
	}
	// GRADE MOVEMENT ALONE still holds the one closing: with no other docketing standing, its span is
	// asked, and a second closing on it is refused naming it.
	t.Run("a grade-movement docketing alone", func(t *testing.T) {
		runDir := acceptRun(t)
		gap, err := mintQuote(t, runDir, "G", acceptS+".")
		if err != nil {
			t.Fatal(err)
		}
		d := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
		if out, err := runAt(t, "closing", "--run", runDir, "--seat-id", lensSeat, "--id", gap, "--reason", "the grades moved"); err != nil {
			t.Fatalf("the raiser's closing at grade movement: %v\n%s", err, out)
		}
		first := lastClosingID(t, runDir)
		asSeat(t, runDir, lensSeat, "register")
		out, err := runAt(t, "closing", "--run", runDir, "--seat-id", lensSeat, "--id", gap, "--reason", "again")
		heldRefusal(t, "the raiser's second closing at grade movement", out, err, gap, first, d)
	})
	t.Run("a grade-movement docketing, then impasse", func(t *testing.T) {
		runDir := acceptRun(t)
		gap, err := mintQuote(t, runDir, "G", acceptS+".")
		if err != nil {
			t.Fatal(err)
		}
		docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
		if out, err := runAt(t, "closing", "--run", runDir, "--seat-id", lensSeat, "--id", gap, "--reason", "the grades moved"); err != nil {
			t.Fatalf("the raiser's closing at grade movement: %v\n%s", err, out)
		}
		d2 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		asSeat(t, runDir, lensSeat, "register")
		if out, err := redStates(t, runDir, gap); err != nil {
			t.Fatalf("the raiser's closing the impasse docketing awaits: %v\n%s", err, out)
		}
		reads(t, runDir, gap, d2, acceptN+".")
	})
}
