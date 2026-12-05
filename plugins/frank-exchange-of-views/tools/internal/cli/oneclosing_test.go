package cli

import (
	"slices"
	"strconv"
	"strings"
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

// EVERY DOCKETING STANDING ON THE GAP HOLDS THE ONE CLOSING (R11 finding 1; R13 findings A and B).
// Validate admits two docketings standing on one gap, and every reader of a party's closing picks the
// span that holds it through one selector (closingHolds): a closing filed while two stand answers
// each, and one an earlier docketing holds is the closing of every docketing standing beside it. So a
// party whose closing one of them already holds is refused naming that docketing and that closing,
// never only the gap's newest; each docketing's closing duties read it filed, its positions read it,
// and the author's accept takes it. A grade-movement docketing states no party's position, so a
// closing filed beside another is that other's — whichever was written first — and states that
// one's question; on a grade-movement docketing alone a second closing is refused as on any other.
// A docketing ruled while another stands leaves its closing the other's: the side does not restate.
func TestEveryDocketingStandingOnTheGapHoldsTheOneClosing(t *testing.T) {
	reads := func(t *testing.T, runDir, gap, d, want string) {
		t.Helper()
		p, _, err := record.PositionsOf(runtest.Open(t, runDir), d)
		st, _, serr := record.StatementOf(runtest.Open(t, runDir), gap)
		if err != nil || serr != nil || p.Road.GetFixNew() != want || st.FixNew != want {
			t.Errorf("docketing %s's positions read %q and the author's accept takes %q (%v, %v); both read the one closing, %q", d, p.Road.GetFixNew(), st.FixNew, err, serr, want)
		}
	}
	// owes is each party's closing duty on docketing d, raiser's first: want states it.
	owes := func(t *testing.T, runDir, d string, want ...record.ClosingState) {
		t.Helper()
		duties, err := record.ClosingDuties(runtest.Open(t, runDir))
		if err != nil {
			t.Fatal(err)
		}
		var got []record.ClosingState
		for _, dt := range duties {
			if dt.Docketing == d {
				got = append(got, dt.State)
			}
		}
		if !slices.Equal(got, want) {
			t.Errorf("docketing %s's closing duties are %v, want %v", d, got, want)
		}
	}
	filed, awaited, notOwed := record.ClosingFiled, record.ClosingAwaited, record.ClosingNotOwed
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
			d2 := docketNow(t, runDir, gap, tc.cause, "")
			asSeat(t, runDir, lensSeat, "register")
			closings := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING)
			out, err := runAt(t, append([]string{"closing", "--run", runDir, "--seat-id", lensSeat, "--id", gap, "--reason", "again"}, tc.again...)...)
			heldRefusal(t, "the raiser's second closing", out, err, gap, first, d1)
			if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING); got != closings {
				t.Errorf("closings on the record %d, want %d", got, closings)
			}
			reads(t, runDir, gap, d1, acceptN+".")
			owes(t, runDir, d1, filed, awaited)
			if tc.cause != recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE {
				owes(t, runDir, d2, notOwed, notOwed)
				return
			}
			// THE LATER DOCKETING HOLDS THE CLOSING ITS EARLIER ONE HOLDS, filed before its own row.
			reads(t, runDir, gap, d2, acceptN+".")
			owes(t, runDir, d2, filed, awaited)
			if out, err := blueStates(t, runDir, gap, "not_a_defect"); err != nil {
				t.Fatalf("the author's first closing: %v\n%s", err, out)
			}
			owes(t, runDir, d1, filed, filed)
			owes(t, runDir, d2, filed, filed)
			firstBlue := lastClosingID(t, runDir)
			asSeat(t, runDir, blueSeat, "register")
			out, err = blueStates(t, runDir, gap, "repaired")
			heldRefusal(t, "the author's second closing", out, err, gap, firstBlue, d1)
		})
	}
	// GRADE MOVEMENT WRITTEN BESIDE AN IMPASSE before either party closes: the closing states the
	// impasse's question, the raiser's text and the author's word, and the impasse docketing holds it.
	t.Run("an impasse docketing, then grade movement, then the closings", func(t *testing.T) {
		runDir, gap, d1 := positionsRun(t)
		d2 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
		if takes, err := record.ClosingTakesText(runtest.Open(t, runDir), gap); err != nil || !takes {
			t.Errorf("the raiser's closing takes text: %v (%v), want true: the impasse's question is the one it answers", takes, err)
		}
		if out, err := redStates(t, runDir, gap); err != nil {
			t.Fatalf("the raiser's closing stating the impasse's text: %v\n%s", err, out)
		}
		if out, err := blueStates(t, runDir, gap, "not_a_defect"); err != nil {
			t.Fatalf("the author's closing stating its word at the impasse: %v\n%s", err, out)
		}
		reads(t, runDir, gap, d1, acceptN+".")
		if p, _, err := record.PositionsOf(runtest.Open(t, runDir), d1); err != nil || p.AuthorWord == nil {
			t.Errorf("docketing %s's positions read no author's word (%v)", d1, err)
		}
		owes(t, runDir, d1, filed, filed)
		owes(t, runDir, d2, notOwed, notOwed)
	})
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
		d1 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
		if out, err := runAt(t, "closing", "--run", runDir, "--seat-id", lensSeat, "--id", gap, "--reason", "the grades moved"); err != nil {
			t.Fatalf("the raiser's closing at grade movement: %v\n%s", err, out)
		}
		d2 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		owes(t, runDir, d2, awaited, awaited)
		asSeat(t, runDir, lensSeat, "register")
		if out, err := redStates(t, runDir, gap); err != nil {
			t.Fatalf("the raiser's closing the impasse docketing awaits: %v\n%s", err, out)
		}
		reads(t, runDir, gap, d2, acceptN+".")
		owes(t, runDir, d1, notOwed, notOwed)
		owes(t, runDir, d2, filed, awaited)
	})
	// THE EARLIER RULED WHILE THE LATER STANDS: the later docketing keeps the closing both held, filed
	// before its row; no closing is re-owed, and a second one is refused naming the docketing that
	// now holds it.
	t.Run("an impasse docketing ruled while another stands", func(t *testing.T) {
		runDir, gap, d1 := positionsRun(t)
		if out, err := redStates(t, runDir, gap); err != nil {
			t.Fatalf("the raiser's closing on %s: %v\n%s", d1, err, out)
		}
		first := lastClosingID(t, runDir)
		d2 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := blueStates(t, runDir, gap, "not_a_defect"); err != nil {
			t.Fatalf("the author's closing: %v\n%s", err, out)
		}
		conveneBench(t, runDir, gap)
		if out, err := answerDocketing(t, runDir, d1, "remand", "--direction", "a reproduction on the shipped binary"); err != nil {
			t.Fatalf("the remand of %s: %v\n%s", d1, err, out)
		}
		owes(t, runDir, d2, filed, filed)
		reads(t, runDir, gap, d2, acceptN+".")
		asSeat(t, runDir, lensSeat, "register")
		out, err := redStates(t, runDir, gap, "--quote", acceptS+".", "--new", acceptS2+".")
		heldRefusal(t, "the raiser's closing after the earlier docketing's ruling", out, err, gap, first, d2)
		owes(t, runDir, d2, filed, filed)
	})
	// A RULED DOCKETING HOLDS NOTHING FILED AFTER ITS RULING: the raiser that closed only after the
	// earlier docketing's ruling has its closing held by the one still standing, never the ruled one.
	t.Run("a closing filed after the earlier docketing's ruling", func(t *testing.T) {
		runDir, gap, d1 := positionsRun(t)
		d2 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := blueStates(t, runDir, gap, "not_a_defect"); err != nil {
			t.Fatalf("the author's closing: %v\n%s", err, out)
		}
		conveneBench(t, runDir, gap)
		if out, err := answerDocketing(t, runDir, d1, "remand", "--direction", "a reproduction on the shipped binary"); err != nil {
			t.Fatalf("the remand of %s: %v\n%s", d1, err, out)
		}
		if out, err := redStates(t, runDir, gap); err != nil {
			t.Fatalf("the raiser's closing after the ruling: %v\n%s", err, out)
		}
		reads(t, runDir, gap, d2, acceptN+".")
		owes(t, runDir, d2, filed, filed)
		duties, err := record.ClosingDuties(runtest.Open(t, runDir))
		if err != nil {
			t.Fatal(err)
		}
		for _, dt := range duties {
			if dt.Docketing == d1 && dt.Party == lensSeat && dt.State == filed {
				t.Errorf("ruled docketing %s holds the raiser's closing filed after its ruling", d1)
			}
		}
		if p, _, err := record.PositionsOf(runtest.Open(t, runDir), d1); err != nil || p.Road != nil {
			t.Errorf("ruled docketing %s's positions read a road filed after its ruling: %v (%v)", d1, p.Road, err)
		}
	})
}

// A PROPOSAL IN ITS MINTER'S WINDOW HOLDS THE CLOSING FILED THERE (closingHolds): the dispatch readies
// the author for its closing beside the minter's window, and once the author has filed it, readies it
// for no closing there.
func TestTheProposalWindowReadsTheClosingItHolds(t *testing.T) {
	runDir := acceptRun(t)
	gap, err := mintQuote(t, runDir, "G", acceptS+".")
	if err != nil {
		t.Fatal(err)
	}
	exchangeOn(t, runDir, gap)
	proposeClose(t, runDir, blueSeat, gap, "defect_owed_elsewhere", "the engine owns this")
	authorOwes := func() bool {
		t.Helper()
		asSeat(t, runDir, "red-chair", "register")
		for _, w := range planOf(t, asSeat(t, runDir, "red-chair", "dispatch", "next", "--json")).Why {
			if strings.Contains(w, gap) && strings.Contains(w, blueSeat+" to file its closing") {
				return true
			}
		}
		return false
	}
	if !authorOwes() {
		t.Fatalf("the plan does not ready %s for its closing in the minter's window", blueSeat)
	}
	if out, err := blueStates(t, runDir, gap, ""); err != nil {
		t.Fatalf("the author's closing in the window: %v\n%s", err, out)
	}
	if authorOwes() {
		t.Errorf("the plan readies %s for a closing the window already holds", blueSeat)
	}
}
