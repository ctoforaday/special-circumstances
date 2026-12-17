package cli

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"google.golang.org/protobuf/proto"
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

// ONE DOCKETING STANDS ON A GAP (plans/findings-fold.md §III.B4, picked 2026-12-09). A docketing written on a gap where one stands, of
// any cause, is refused naming the standing one, and nothing lands — the dispatch never writes one
// (routeOf routes the gap to the bench), and the write refuses it from any writer. A docketing the bench
// has answered stands no more, so the gap is docketed again after a remand, or after a grade answer.
func TestASecondStandingDocketingIsRefused(t *testing.T) {
	impasse, movement := recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT
	for _, first := range []recordpb.DocketingCause{impasse, movement} {
		for _, second := range []recordpb.DocketingCause{impasse, movement} {
			t.Run(recordpb.Word(first)+" then "+recordpb.Word(second), func(t *testing.T) {
				runDir := acceptRun(t)
				gap, err := mintQuote(t, runDir, "G", acceptS+".")
				if err != nil {
					t.Fatal(err)
				}
				d1 := docketNow(t, runDir, gap, first, "")
				docketings := countType(t, runDir, recordpb.EventType_EVENT_TYPE_DOCKETING)
				_, err = record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: "red-chair"},
					&recordpb.Docketing{DocketingId: proto.String(record.NewID("docketing")), GapId: proto.String(handleText(t, runDir, gap)),
						Cause: second.Enum(), Basis: proto.String("before the bench")})
				heldRefusal(t, "a second docketing while "+d1+" stands", "", err, d1, gap)
				if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_DOCKETING); got != docketings {
					t.Errorf("docketings on the record %d, want %d", got, docketings)
				}
			})
		}
	}
	// A PROPOSAL DOCKETING holds its proposal, and neither a second docketing of that proposal nor one
	// of another cause lands beside it.
	for _, second := range []recordpb.DocketingCause{recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, impasse} {
		t.Run("proposal then "+recordpb.Word(second), func(t *testing.T) {
			runDir := acceptRun(t)
			gap, err := mintQuote(t, runDir, "G", acceptS+".")
			if err != nil {
				t.Fatal(err)
			}
			exchangeOn(t, runDir, gap)
			m := proposeClose(t, runDir, blueSeat, gap, "not_a_defect", "contested, and not mine to close")
			d1 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, m)
			docketings := countType(t, runDir, recordpb.EventType_EVENT_TYPE_DOCKETING)
			d := &recordpb.Docketing{DocketingId: proto.String(record.NewID("docketing")), GapId: proto.String(handleText(t, runDir, gap)),
				Cause: second.Enum(), Basis: proto.String("before the bench")}
			if second == recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL {
				d.MotionId = proto.String(m)
			}
			_, err = record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: "red-chair"}, d)
			heldRefusal(t, "a second docketing while "+d1+" stands", "", err, d1, gap)
			if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_DOCKETING); got != docketings {
				t.Errorf("docketings on the record %d, want %d", got, docketings)
			}
		})
	}
	t.Run("impasse remanded, then impasse again", func(t *testing.T) {
		runDir, gap, d1 := positionsRun(t)
		conveneBench(t, runDir, gap)
		if out, err := answerDocketing(t, runDir, d1, "remand", "--direction", "a reproduction on the shipped binary"); err != nil {
			t.Fatalf("the remand of %s: %v\n%s", d1, err, out)
		}
		docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	})
	t.Run("grade movement kept, then impasse", func(t *testing.T) {
		runDir := acceptRun(t)
		gap, err := mintQuote(t, runDir, "G", acceptS+".")
		if err != nil {
			t.Fatal(err)
		}
		d1 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
		conveneBench(t, runDir, gap)
		if out, err := answerDocketing(t, runDir, d1, "keep"); err != nil {
			t.Fatalf("the grade answer on %s: %v\n%s", d1, err, out)
		}
		docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	})
}

// EACH DOCKETING HOLDS ITS OWN CLOSINGS (closingSpan.holds). One docketing stands on a gap, and a closing
// filed while it stands is its own: a party's second on it is refused naming that docketing and that
// closing, and its closing duties, its positions and the author's accept read the one. A grade-movement
// docketing states no party's position, and a second closing on it is refused as on any other. A
// docketing the bench answered holds nothing filed after its ruling: the gap's next docketing owes each
// party its closing, and holds the one filed under it.
func TestEachDocketingHoldsItsOwnClosing(t *testing.T) {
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
	t.Run("an impasse docketing", func(t *testing.T) {
		runDir, gap, d := positionsRun(t)
		owes(t, runDir, d, awaited, awaited)
		if out, err := redStates(t, runDir, gap); err != nil {
			t.Fatalf("the raiser's closing on %s: %v\n%s", d, err, out)
		}
		first := lastClosingID(t, runDir)
		reads(t, runDir, gap, d, acceptN+".")
		owes(t, runDir, d, filed, awaited)
		if out, err := blueStates(t, runDir, gap, "not_a_defect"); err != nil {
			t.Fatalf("the author's closing on %s: %v\n%s", d, err, out)
		}
		firstBlue := lastClosingID(t, runDir)
		owes(t, runDir, d, filed, filed)
		asSeat(t, runDir, lensSeat, "register")
		closings := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING)
		out, err := redStates(t, runDir, gap, "--quote", acceptS+".", "--new", acceptS2+".")
		heldRefusal(t, "the raiser's second closing", out, err, gap, first, d)
		asSeat(t, runDir, blueSeat, "register")
		out, err = blueStates(t, runDir, gap, "repaired")
		heldRefusal(t, "the author's second closing", out, err, gap, firstBlue, d)
		if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSING); got != closings {
			t.Errorf("closings on the record %d, want %d", got, closings)
		}
		reads(t, runDir, gap, d, acceptN+".")
	})
	t.Run("a grade-movement docketing", func(t *testing.T) {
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
		owes(t, runDir, d, notOwed, notOwed)
		asSeat(t, runDir, lensSeat, "register")
		out, err := runAt(t, "closing", "--run", runDir, "--seat-id", lensSeat, "--id", gap, "--reason", "again")
		heldRefusal(t, "the raiser's second closing at grade movement", out, err, gap, first, d)
	})
	// A REMAND ENDS THE DOCKETING: the raiser's closing filed under it is its own, and the gap's next
	// docketing owes each party a closing again and holds the one filed under it.
	t.Run("an impasse docketing remanded, then docketed again", func(t *testing.T) {
		runDir, gap, d1 := positionsRun(t)
		if out, err := redStates(t, runDir, gap); err != nil {
			t.Fatalf("the raiser's closing on %s: %v\n%s", d1, err, out)
		}
		if out, err := blueStates(t, runDir, gap, "not_a_defect"); err != nil {
			t.Fatalf("the author's closing on %s: %v\n%s", d1, err, out)
		}
		conveneBench(t, runDir, gap)
		if out, err := answerDocketing(t, runDir, d1, "remand", "--direction", "a reproduction on the shipped binary"); err != nil {
			t.Fatalf("the remand of %s: %v\n%s", d1, err, out)
		}
		d2 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		owes(t, runDir, d2, awaited, awaited)
		asSeat(t, runDir, lensSeat, "register")
		if out, err := redStates(t, runDir, gap, "--quote", acceptS+".", "--new", acceptS2+"."); err != nil {
			t.Fatalf("the raiser's closing on %s, after %s's remand: %v\n%s", d2, d1, err, out)
		}
		second := lastClosingID(t, runDir)
		reads(t, runDir, gap, d2, acceptS2+".")
		owes(t, runDir, d2, filed, awaited)
		if p, _, err := record.PositionsOf(runtest.Open(t, runDir), d1); err != nil || p.Road.GetFixNew() != acceptN+"." {
			t.Errorf("remanded docketing %s's positions read %q (%v), want its own closing's %q", d1, p.Road.GetFixNew(), err, acceptN+".")
		}
		asSeat(t, runDir, lensSeat, "register")
		out, err := redStates(t, runDir, gap)
		heldRefusal(t, "the raiser's second closing on "+d2, out, err, gap, second, d2)
	})
	// A RULED DOCKETING HOLDS NOTHING FILED AFTER ITS RULING: the raiser that closes only after the
	// remand has its closing held by the gap's next docketing, never the remanded one.
	t.Run("a closing filed after the earlier docketing's remand", func(t *testing.T) {
		runDir, gap, d1 := positionsRun(t)
		if out, err := blueStates(t, runDir, gap, "not_a_defect"); err != nil {
			t.Fatalf("the author's closing on %s: %v\n%s", d1, err, out)
		}
		conveneBench(t, runDir, gap)
		if out, err := answerDocketing(t, runDir, d1, "remand", "--direction", "a reproduction on the shipped binary"); err != nil {
			t.Fatalf("the remand of %s: %v\n%s", d1, err, out)
		}
		d2 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := redStates(t, runDir, gap); err != nil {
			t.Fatalf("the raiser's closing on %s: %v\n%s", d2, err, out)
		}
		reads(t, runDir, gap, d2, acceptN+".")
		owes(t, runDir, d2, filed, awaited)
		duties, err := record.ClosingDuties(runtest.Open(t, runDir))
		if err != nil {
			t.Fatal(err)
		}
		for _, dt := range duties {
			if dt.Docketing == d1 && dt.Party == lensSeat && dt.State == filed {
				t.Errorf("remanded docketing %s holds the raiser's closing filed after its ruling", d1)
			}
		}
		if p, _, err := record.PositionsOf(runtest.Open(t, runDir), d1); err != nil || p.Road != nil {
			t.Errorf("remanded docketing %s's positions read a road filed after its ruling: %v (%v)", d1, p.Road, err)
		}
	})
	// A GRADE ANSWER ENDS THE GRADE-MOVEMENT DOCKETING: the closing filed under it is no statement the
	// gap's impasse docketing after it holds, and the raiser states that one's question.
	t.Run("a grade-movement docketing answered, then impasse", func(t *testing.T) {
		runDir := acceptRun(t)
		gap, err := mintQuote(t, runDir, "G", acceptS+".")
		if err != nil {
			t.Fatal(err)
		}
		d1 := docketNow(t, runDir, gap, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
		if out, err := runAt(t, "closing", "--run", runDir, "--seat-id", lensSeat, "--id", gap, "--reason", "the grades moved"); err != nil {
			t.Fatalf("the raiser's closing at grade movement: %v\n%s", err, out)
		}
		conveneBench(t, runDir, gap)
		if out, err := answerDocketing(t, runDir, d1, "keep"); err != nil {
			t.Fatalf("the grade answer on %s: %v\n%s", d1, err, out)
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
}

// A PROPOSAL IN ITS MINTER'S WINDOW HOLDS THE CLOSING FILED THERE (closingSpan.holds): the dispatch readies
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

// THE PROPOSAL REFUSED ON A DOCKETED GAP names the docketing standing there, and offers the author's
// concession only where that docketing has parties: at impasse with the raiser's statement standing,
// never at grade movement.
func TestTheProposalRefusalOnADocketedGapReadsTheStandingDocketing(t *testing.T) {
	for _, tc := range []struct {
		cause   recordpb.DocketingCause
		concede bool
	}{
		{recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, true},
		{recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, false},
	} {
		t.Run(recordpb.Word(tc.cause), func(t *testing.T) {
			runDir := acceptRun(t)
			gap, err := mintQuote(t, runDir, "G", acceptS+".")
			if err != nil {
				t.Fatal(err)
			}
			d := docketNow(t, runDir, gap, tc.cause, "")
			args := []string{"closing", "--run", runDir, "--seat-id", lensSeat, "--id", gap, "--reason", "red's case"}
			if tc.cause == recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE {
				args = append(args, "--quote", acceptS+".", "--new", acceptN+".")
			}
			if out, err := runAt(t, args...); err != nil {
				t.Fatalf("the raiser's closing on %s: %v\n%s", d, err, out)
			}
			out, err := propose(t, runDir, blueSeat, "regrade", gap, "--severity", "low")
			heldRefusal(t, "a proposal on the docketed gap", out, err, d)
			if got := err != nil && strings.Contains(err.Error()+out, "You concede by taking"); got != tc.concede {
				t.Errorf("the refusal offers the author's concession: %v, want %v\n%v", got, tc.concede, err)
			}
		})
	}
}
