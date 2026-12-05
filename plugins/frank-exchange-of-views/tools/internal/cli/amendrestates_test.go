package cli

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// statementT is gap g's standing statement (record.StatementOf), failing the test on a read error.
func statementT(t *testing.T, runDir, g string) record.Statement {
	t.Helper()
	st, found, err := record.StatementOf(runtest.Open(t, runDir), g)
	if err != nil || !found {
		t.Fatalf("the statement of %s: found %v, %v", g, found, err)
	}
	return st
}

// positionsT is docketing d's positions (record.PositionsOf), failing the test on a read error.
func positionsT(t *testing.T, runDir, d string) record.Positions {
	t.Helper()
	p, found, err := record.PositionsOf(runtest.Open(t, runDir), d)
	if err != nil || !found {
		t.Fatalf("the positions of %s: found %v, %v", d, found, err)
	}
	return p
}

// T-B54, the positions an amend ends: AN AMEND OF G RESTATES ITS DEMAND, so no position stated before
// it is read, ruled or printed (§III.B4). The raiser's closing on D(G) states a pair; either amend of G
// ends D(G), and then: the raiser's statement is G's prescription in force, which the board prints,
// and not the closing's pair; the author's accept takes nothing stale; a fresh docketing on G reads
// only the closings filed on it, and owes the raiser's; the proposal refused on it offers no concession
// of a statement nobody stands on; and the ended D(G) reads no closing filed after the amend.
func TestAnAmendRestatesTheRaisersStatement(t *testing.T) {
	const stated, restated = "Findings and their limits", "Findings, limited"
	for _, c := range amendingActs {
		t.Run(c.name, func(t *testing.T) {
			runDir, g, g2, d2 := gapOnGapDocketed(t)
			dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			if out, err := closingOn(t, runDir, lensSeat, g, "--quote", "Findings", "--new", stated); err != nil {
				t.Fatalf("G's raiser's closing: %v\n%s", err, out)
			}
			if st := statementT(t, runDir, g); st.FixNew != stated {
				t.Fatalf("before the amend the raiser's statement is %+v; want its closing's pair", st)
			}
			if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "restated"); err != nil {
				t.Fatalf("G2's raiser's statement: %v\n%s", err, out)
			}
			c.act(t, runDir, g2, d2, g)
			if _, ds, _ := partyRecord(t, runDir); ds[dg] == nil || ds[dg].Standing() {
				t.Fatalf("D(G) %s stands after the amend: %+v", dg, ds[dg])
			}
			st := statementT(t, runDir, g)
			if st.FixNew == stated {
				t.Errorf("after the amend the raiser's statement is its pre-amend closing's pair: %+v", st)
			}
			if board := openGap(t, runDir, g); st.FixNew != board.FixNew {
				t.Errorf("the statement's text %q is not the prescription the board prints, %q", st.FixNew, board.FixNew)
			}
			// THE FRESH DOCKETING owes and reads only its own closings.
			d3 := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			if p := positionsT(t, runDir, d3); p.Road != nil || p.Stated(recordpb.SidedWith_SIDED_WITH_RAISER) {
				t.Errorf("the fresh docketing %s reads a raiser's statement no closing on it made: %v", d3, p.Road)
			}
			owed := false
			for _, duty := range closingDutiesT(t, runDir) {
				if duty.Docketing == d3 && duty.Party == lensSeat {
					owed = duty.State == record.ClosingAwaited || duty.State == record.ClosingMissing
				}
			}
			if !owed {
				t.Errorf("the raiser's closing on the fresh docketing %s is not owed", d3)
			}
			out, err := propose(t, runDir, blueSeat, "regrade", g, "--severity", "low")
			heldRefusal(t, "a proposal on the re-docketed gap", out, err, d3)
			if err != nil && strings.Contains(err.Error()+out, "You concede by taking") {
				t.Errorf("the refusal offers a concession of a statement that no longer stands: %v", err)
			}
			// THE AUTHOR'S ACCEPT TAKES NOTHING STALE: G prescribes no text, so it is refused.
			if out, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat, "--key", "A1", "--accept", g, "--reason", "take it"); err == nil {
				t.Errorf("blue's accept of G landed with no statement standing: %s", out)
			}
			if rep, _ := run(t, "show", "report", "--run", runDir, "--seat-id", lensSeat); strings.Contains(rep, stated) {
				t.Errorf("the report holds the pre-amend closing's text:\n%s", rep)
			}
			// THE RAISER'S CLOSING ON THE FRESH DOCKETING is its statement, and is no statement of D(G).
			asSeat(t, runDir, lensSeat, "register")
			if out, err := closingOn(t, runDir, lensSeat, g, "--quote", "Findings", "--new", restated); err != nil {
				t.Fatalf("the raiser's closing on %s: %v\n%s", d3, err, out)
			}
			if p := positionsT(t, runDir, d3); p.Road.GetFixNew() != restated {
				t.Errorf("the fresh docketing reads road %v; want its own closing's", p.Road)
			}
			if st := statementT(t, runDir, g); st.FixNew != restated {
				t.Errorf("the raiser's statement after its closing on %s is %+v", d3, st)
			}
			if p := positionsT(t, runDir, dg); p.Road.GetFixNew() == restated {
				t.Errorf("the ended D(G) %s reads the closing filed on %s after the amend ended it", dg, d3)
			}
		})
	}
	// THE ENDED DOCKETING'S SPAN ENDS AT THE AMEND: no closing either party files after it is its
	// statement, though D(G) holds none of its own.
	t.Run("the ended docketing reads nothing after the amend", func(t *testing.T) {
		runDir, g, g2, d2 := gapOnGapDocketed(t)
		dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "restated"); err != nil {
			t.Fatalf("G2's raiser's statement: %v\n%s", err, out)
		}
		amendingActs[0].act(t, runDir, g2, d2, g)
		d3 := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		asSeat(t, runDir, lensSeat, "register")
		if out, err := closingOn(t, runDir, lensSeat, g, "--quote", "Findings", "--new", restated); err != nil {
			t.Fatalf("the raiser's closing on %s: %v\n%s", d3, err, out)
		}
		if out, err := blueStates(t, runDir, g, ""); err != nil {
			t.Fatalf("blue's closing on %s: %v\n%s", d3, err, out)
		}
		if p := positionsT(t, runDir, d3); p.Road.GetFixNew() != restated {
			t.Errorf("the fresh docketing reads road %v; want its own closing's", p.Road)
		}
		if p := positionsT(t, runDir, dg); p.Road != nil || p.AuthorWord != nil {
			t.Errorf("the ended D(G) %s reads closings filed on %s after the amend ended it: road %v, word %v", dg, d3, p.Road, p.AuthorWord)
		}
	})
	// AN UNDOCKETED PROPOSAL'S WINDOW: the raiser's closing there states a pair, and the amend that ends
	// the proposal ends that statement.
	t.Run("an undocketed proposal", func(t *testing.T) {
		runDir, g, g2, d2 := gapOnGapDocketed(t)
		exchangeOn(t, runDir, g)
		if out, err := propose(t, runDir, blueSeat, "close", g, closeFlags("not_a_defect")...); err != nil {
			t.Fatalf("blue's close proposal: %v\n%s", err, out)
		}
		if out, err := closingOn(t, runDir, lensSeat, g, "--quote", "Findings", "--new", stated); err != nil {
			t.Fatalf("the raiser's closing in its window: %v\n%s", err, out)
		}
		if st := statementT(t, runDir, g); st.FixNew != stated {
			t.Fatalf("before the amend the raiser's statement is %+v; want its closing's pair", st)
		}
		if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "restated"); err != nil {
			t.Fatalf("G2's raiser's statement: %v\n%s", err, out)
		}
		amendingActs[0].act(t, runDir, g2, d2)
		if st := statementT(t, runDir, g); st.FixNew == stated {
			t.Errorf("after the amend the raiser's statement is its window closing's pair: %+v", st)
		}
	})
}

// AN AMEND THAT ENDS NOTHING RESTATES THE DEMAND TOO, and a remand restates nothing (§III.B2, the
// author's accept: "the latest of G's current prescription — the mint's, or its latest amend's — and
// its closing's pair"). After a remand the raiser's closing is still its latest statement, and a
// docketing written after it reads none (§III.B4: its closings are read from its own row); the raiser's
// own amend after the remand makes the prescription the statement, which the author's accept writes.
func TestARemandKeepsTheStatementAndALaterAmendRestatesIt(t *testing.T) {
	const closingText = "Costs rose in the quarter."
	remanded := func(t *testing.T) (runDir, g string) {
		t.Helper()
		runDir = acceptRun(t)
		g, err := mintQuote(t, runDir, "G", acceptS+".", "--new", acceptN+".")
		if err != nil {
			t.Fatal(err)
		}
		d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := redStates(t, runDir, g, "--quote", acceptS+".", "--new", closingText); err != nil {
			t.Fatalf("the raiser's closing: %v\n%s", err, out)
		}
		conveneBench(t, runDir, g)
		if out, err := answerDocketing(t, runDir, d, "remand", "--direction", "a reproduction"); err != nil {
			t.Fatalf("--remand: %v\n%s", err, out)
		}
		if st := statementT(t, runDir, g); st.FixNew != closingText {
			t.Errorf("after the remand the raiser's statement is %+v; want its closing's pair", st)
		}
		return runDir, g
	}
	t.Run("a docketing after the remand", func(t *testing.T) {
		runDir, g := remanded(t)
		d2 := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if p := positionsT(t, runDir, d2); p.Road != nil {
			t.Errorf("the docketing after the remand reads the closing filed before it: %v", p.Road)
		}
		if st := statementT(t, runDir, g); st.FixNew != closingText {
			t.Errorf("after the second docketing the raiser's statement is %+v; want its closing's pair", st)
		}
	})
	t.Run("the raiser's amend after the remand", func(t *testing.T) {
		runDir, g := remanded(t)
		asSeat(t, runDir, lensSeat, "register")
		if out, err := runAt(t, "amend", "--run", runDir, "--seat-id", lensSeat, "--id", g, "--problem", "the restated defect", "--reason", "restating"); err != nil {
			t.Fatalf("the raiser's amend: %v\n%s", err, out)
		}
		if st := statementT(t, runDir, g); st.FixNew != acceptN+"." {
			t.Errorf("after the raiser's amend the statement is %+v; want the prescription in force, %q", st, acceptN+".")
		}
		if err := acceptEdit(t, runDir, "A", g, "--accept"); err != nil {
			t.Fatalf("blue's accept of the amended prescription: %v", err)
		}
		if rep, _ := run(t, "show", "report", "--run", runDir, "--seat-id", lensSeat); strings.Contains(rep, closingText) || !strings.Contains(rep, acceptN) {
			t.Errorf("the accept wrote the closing filed before the amend, or not the prescription:\n%s", rep)
		}
	})
}
