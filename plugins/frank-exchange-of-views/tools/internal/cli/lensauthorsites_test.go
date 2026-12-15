package cli

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// authorItems is seat's work-list items whose text names every want.
func authorItems(t *testing.T, runDir, role, seat string, want ...string) []record.Item {
	t.Helper()
	w, err := record.WorkOfSeat(runtest.Open(t, runDir), role, seat)
	if err != nil {
		t.Fatal(err)
	}
	var out []record.Item
	for _, it := range w.Sitting.Open {
		named := true
		for _, x := range want {
			named = named && strings.Contains(it.What, x)
		}
		if named {
			out = append(out, it)
		}
	}
	return out
}

// T-B47, A LENS THE AUTHOR, its work list: the remand of a gap about its gap is the author's own act to
// record, and its raiser's kept grade is the author's item until the author acts naming the gap. Blue,
// no party to it, carries neither.
func TestALensAuthorCarriesItsRemandAndItsRaisersKeptGrade(t *testing.T) {
	t.Run("the remand", func(t *testing.T) {
		c := newClosedSubject(t, "", false, false, false) // the subject stays open
		runDir, g2 := c.runDir, c.g2
		author, raiser := authorItems(t, runDir, "lens", lensSeat, g2), authorItems(t, runDir, "lens", otherLens, g2)
		var authors, raisers string
		for _, it := range author {
			if it.Kind == record.ItemKind(record.BlockerRemandOwed) {
				authors = it.What
			}
		}
		for _, it := range raiser {
			if it.Kind == record.ItemKind(record.BlockerRemandOwed) {
				raisers = it.What
			}
		}
		if !strings.Contains(authors, "look again") || !strings.Contains(authors, "Your sitting cannot end until you record an act that names "+g2) {
			t.Errorf("the author's remand item reads %q; want the direction and its act naming %s", authors, g2)
		}
		if !strings.Contains(raisers, "which you minted") {
			t.Errorf("the raiser's remand item reads %q; want the remand of the gap it minted", raisers)
		}
		for _, it := range authorItems(t, runDir, "blue", blueSeat, g2) {
			t.Errorf("blue, no party to %s, carries %s: %s", g2, it.Kind, it.What)
		}
	})
	t.Run("the kept grade", func(t *testing.T) {
		runDir := seatRun(t)
		g := mintGap(t, runDir, "under", "spec_underspecification")
		g2 := aboutGapByOther(t, runDir, g)
		if out, err := actOnce(t, "regrade", "--run", runDir, "--seat-id", otherLens, "--id", g2, "--reason", "the gap still reads both ways"); err != nil {
			t.Fatalf("the raiser keeps the grade: %v\n%s", err, out)
		}
		if got := authorItems(t, runDir, "lens", lensSeat, g2, "the gap still reads both ways"); len(got) != 1 {
			t.Errorf("the author's items carrying the raiser's reason: %+v; want one", got)
		}
		if got := authorItems(t, runDir, "blue", blueSeat, g2); len(got) != 0 {
			t.Errorf("blue, no party to %s, carries %+v", g2, got)
		}
		asSeat(t, runDir, lensSeat, "register")
		if out, err := amendGap(t, runDir, lensSeat, g, "--answers", g2, "--problem", "restated", "--reason", "r"); err != nil {
			t.Fatalf("the author's amend naming %s: %v\n%s", g2, err, out)
		}
		if got := authorItems(t, runDir, "lens", lensSeat, g2, "the gap still reads both ways"); len(got) != 0 {
			t.Errorf("after the author's act naming %s its list still carries %+v", g2, got)
		}
	})
}

// T-B51, A GAP ITS SUBJECT: the ruling tombstone on a gap about a gap ends at that gap's minter's next
// amend, and stands through an act of blue's.
func TestAMintersAmendEndsTheRulingOnTheGapAboutItsGap(t *testing.T) {
	runDir, g, g2, d2 := gapOnGapDocketed(t)
	conveneBench(t, runDir, g2)
	if out, err := answerDocketing(t, runDir, d2, "for-author", "--final"); err != nil {
		t.Fatalf("--for-author: %v\n%s", err, out)
	}
	stands := func() bool {
		w, err := record.WorkJSONOfRun(runtest.Open(t, runDir))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range w.Estopped {
			if e.ID == handleText(t, runDir, g2) && e.Ruling.Docketing == d2 {
				return true
			}
		}
		return false
	}
	if !stands() {
		t.Fatalf("no ruling tombstone stands on %s after its ruling", g2)
	}
	asSeat(t, runDir, lensSeat, "register")
	if out, err := amendGap(t, runDir, lensSeat, g, "--problem", "restated", "--reason", "r"); err != nil {
		t.Fatalf("the minter's amend: %v\n%s", err, out)
	}
	if stands() {
		t.Errorf("the ruling tombstone on %s stands after its subject's minter amended %s", g2, g)
	}
}

// T-B54: THE TERMINAL REGISTER DOCKETS NO PROPOSAL AN AMEND ENDED: an undocketed proposal on G, ended by
// the amend of G, is not docketed at the bench's terminal sitting, which dockets every standing one.
func TestTheTerminalRegisterDocketsNoProposalAnAmendEnded(t *testing.T) {
	for _, c := range amendingActs {
		t.Run(c.name, func(t *testing.T) {
			runDir, g, g2, d2 := gapOnGapDocketed(t)
			exchangeOn(t, runDir, g)
			proposesRegrade(t, runDir, g, "low")
			if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "restated"); err != nil {
				t.Fatalf("the raiser's statement: %v\n%s", err, out)
			}
			c.act(t, runDir, g2, d2)
			dockets := countType(t, runDir, recordpb.EventType_EVENT_TYPE_DOCKETING)
			asSeat(t, runDir, "judge", "register", "--occasion", "terminal")
			if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_DOCKETING); n != dockets {
				t.Errorf("the terminal register wrote %d docketings; want none, the proposal on %s ended", n-dockets, g)
			}
		})
	}
}
