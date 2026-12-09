package cli

import (
	"fmt"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// gradesOnlyEnds is each end of what stands on G that writes no amend of G: the raiser's statement on G2,
// a gap about G, states G's grades alone, and the bench applies it for the raiser or G's minter accepts it.
var gradesOnlyEnds = []struct {
	name string
	act  func(t *testing.T, runDir, g, g2, d2 string)
}{
	{"the bench's application", func(t *testing.T, runDir, g, g2, d2 string) {
		t.Helper()
		conveneBench(t, runDir, g2, g)
		if out, err := answerDocketing(t, runDir, d2, "for-raiser", "--final"); err != nil {
			t.Fatalf("--for-raiser on %s: %v\n%s", d2, err, out)
		}
	}},
	{"the author's accept", func(t *testing.T, runDir, g, g2, _ string) {
		t.Helper()
		if out, err := actOnce(t, "regrade", "--run", runDir, "--seat-id", lensSeat, "--accept", g2, "--reason", "the raiser is right"); err != nil {
			t.Fatalf("regrade --accept %s: %v\n%s", g2, err, out)
		}
		conveneBench(t, runDir, g2, g)
	}},
}

// A GRADES-ONLY END RESTARTS NO COUNT, SO G STILL MATERIAL AT IMPASSE IS DOCKETED AGAIN AT THE NEXT PLAN
// (§III.B4). G is at its limits and docketed, with both parties' closings in, when the bench's
// application of a grades-only statement on G2, or A's grades-only accept of it, ends D(G); the end
// writes no amend of G, and G stays material and at impasse. The next plan dockets G again at impasse,
// on which both parties owe a closing from the new row, and whose positions read neither closing stated
// before the end; a second plan writes no third docketing.
func TestAGradesOnlyEndRedocketsTheGapAtTheNextPlan(t *testing.T) {
	for _, c := range gradesOnlyEnds {
		t.Run(c.name, func(t *testing.T) {
			runDir, g, g2, d2 := gapOnGapDocketed(t)
			writeTerms(t, runDir, 1, 0)
			g = handleText(t, runDir, g)
			exchangeOn(t, runDir, g)
			dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			if out, err := blueStates(t, runDir, g, "moot"); err != nil {
				t.Fatalf("blue's closing on %s: %v\n%s", dg, err, out)
			}
			asSeat(t, runDir, lensSeat, "register")
			if out, err := closingOn(t, runDir, lensSeat, g, "--no-text"); err != nil {
				t.Fatalf("the raiser's closing on %s: %v\n%s", dg, err, out)
			}
			if out, err := closingOn(t, runDir, otherLens, g2, "--severity", "high"); err != nil {
				t.Fatalf("the statement on %s: %v\n%s", d2, err, out)
			}
			materialAtImpasse := func(when string) {
				t.Helper()
				run := runtest.Open(t, runDir)
				fam, err := record.FamilyOf(run)
				if err != nil {
					t.Fatal(err)
				}
				p, err := record.RunParams(run)
				if err != nil {
					t.Fatal(err)
				}
				xs, err := record.Exchanges(run, p)
				if err != nil {
					t.Fatal(err)
				}
				if gp := fam.Gap(g); gp == nil || !gp.Material {
					t.Fatalf("%s, %s is not material", when, g)
				}
				if x := xs[g]; x == nil || !x.Impasse {
					t.Fatalf("%s, %s is not at impasse: %+v", when, g, x)
				}
			}
			if _, docketing, err := record.StandingOnGap(runtest.Open(t, runDir), g); err != nil || docketing != dg {
				t.Fatalf("before the end the gap state stands docketing %q (%v), want %s", docketing, err, dg)
			}
			materialAtImpasse("before the end")
			amends := countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND)
			c.act(t, runDir, g, g2, d2)
			if _, docketing, err := record.StandingOnGap(runtest.Open(t, runDir), g); err != nil || docketing != "" {
				t.Fatalf("after the end the gap state stands docketing %q (%v), want none", docketing, err)
			}
			if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND); got != amends {
				t.Fatalf("the end wrote %d amend(s), want none", got-amends)
			}
			materialAtImpasse("after the end")
			for i := range 2 {
				asSeat(t, runDir, "red-chair", "register")
				asSeat(t, runDir, "red-chair", "dispatch", "next", "--json")
				ds, _ := docketingsOn(t, runDir, g)
				if len(ds) != 2 {
					t.Fatalf("plan %d after the end wrote %d docketing(s) on %s, want the second", i+1, len(ds), g)
				}
				if ds[1].GetCause() != recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE {
					t.Fatalf("the second docketing on %s is %s, want impasse", g, recordpb.Word(ds[1].GetCause()))
				}
			}
			ds, _ := docketingsOn(t, runDir, g)
			fresh := ds[1].GetDocketingId()
			owed := map[string]bool{}
			for _, duty := range closingDutiesT(t, runDir) {
				if duty.Docketing == fresh && duty.State == record.ClosingAwaited {
					owed[duty.Party] = true
				}
			}
			if fmt.Sprint(owed) != fmt.Sprint(map[string]bool{lensSeat: true, blueSeat: true}) {
				t.Errorf("closings awaited on %s from %v, want both parties", fresh, owed)
			}
			p, found, err := record.PositionsOf(runtest.Open(t, runDir), fresh)
			if err != nil || !found {
				t.Fatalf("positions of %s: found=%v err=%v", fresh, found, err)
			}
			if p.Road != nil || p.AuthorWord != nil {
				t.Errorf("the fresh docketing's positions read a closing stated before the end: raiser %v, author %v", p.Road, p.AuthorWord)
			}
		})
	}
}
