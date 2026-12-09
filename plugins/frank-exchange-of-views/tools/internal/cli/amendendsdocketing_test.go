package cli

import (
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/feov"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// proposesRegrade is blue's regrade proposal on gap, made again where the gap moved under its sitting.
func proposesRegrade(t *testing.T, runDir, gap, severity string) string {
	t.Helper()
	out, err := propose(t, runDir, blueSeat, "regrade", gap, "--severity", severity)
	if err != nil && strings.Contains(err.Error()+out, "changed after your sitting opened") {
		out, err = propose(t, runDir, blueSeat, "regrade", gap, "--severity", severity)
	}
	if err != nil {
		t.Fatalf("blue's regrade proposal on %s: %v\n%s", gap, err, out)
	}
	return filedMotionID(t, out)
}

// amendingActs is the two amends of G that land while a docketing stands on G: the bench's, from
// D(G2)'s for-raiser ruling in a sitting convened on every gap named, and A's accept of G2's statement.
var amendingActs = []struct {
	name string
	act  func(t *testing.T, runDir, g2, d2 string, convened ...string)
}{
	{"the bench's amend", func(t *testing.T, runDir, g2, d2 string, convened ...string) {
		t.Helper()
		conveneBench(t, runDir, append([]string{g2}, convened...)...)
		if out, err := answerDocketing(t, runDir, d2, "for-raiser", "--final"); err != nil {
			t.Fatalf("--for-raiser on %s: %v\n%s", d2, err, out)
		}
	}},
	{"the author's accept", func(t *testing.T, runDir, g2, _ string, convened ...string) {
		t.Helper()
		if out, err := actOnce(t, "amend", "--run", runDir, "--seat-id", lensSeat, "--accept", g2, "--reason", "the raiser is right"); err != nil {
			t.Fatalf("amend --accept %s: %v\n%s", g2, err, out)
		}
		conveneBench(t, runDir, append([]string{g2}, convened...)...)
	}},
}

// T-B54: AN AMEND OF G ENDS THE DOCKETING STANDING ON G AND THE PROPOSAL IT HOLDS, UNRULED, IN BOTH
// TWINS. D(G2) is first, D(G) — holding blue's proposal M — is behind it, and D(H), on another gap, is
// last. After either amend: no ruling row of D(G), no tombstone on G, no closing owed on it, and its
// ruling is refused; the docket's first moves on, so D(H) is ruled in the same sitting; blue is
// readied on G, and the plan writes no docketing on G.
func TestAnAmendEndsItsDocketingAndTheProposalItHoldsUnruled(t *testing.T) {
	for _, c := range amendingActs {
		t.Run(c.name, func(t *testing.T) {
			runDir, g, g2, d2 := gapOnGapDocketed(t)
			h := mintGap(t, runDir, "other", "unsourced_claim")
			exchangeOn(t, runDir, g)
			m := proposesRegrade(t, runDir, g, "low")
			dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, m)
			dh := docketNow(t, runDir, h, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "restated"); err != nil {
				t.Fatalf("the raiser's statement: %v\n%s", err, out)
			}
			c.act(t, runDir, g2, d2, g, h)
			ms, ds, evs := partyRecord(t, runDir)
			if k := ds[dg]; k == nil || k.Standing() || k.Ruled() {
				t.Errorf("docketing %s reads %+v in the Go fold after the amend; want ended, unruled", dg, k)
			}
			if got := ms[m]; got == nil || got.Standing() || got.Ruled() {
				t.Errorf("proposal %s reads %+v after the amend; want ended, unanswered", m, got)
			}
			if p, sd := standingCols(t, runDir, g); p != "" || sd != "" {
				t.Errorf("gap_state reads proposal %q and docketing %q standing on %s; want none", p, sd, g)
			}
			for _, e := range evs {
				if r, ok := recordpb.BodyAs[*recordpb.MotionRule](e); ok && r.GetDocket().GetDocketingId() == dg {
					t.Errorf("a ruling row of %s was written: %v", dg, r)
				}
			}
			rows, _ := tombstoneRows(t, runDir)
			for _, r := range rows {
				if r.GetGapId() == handleText(t, runDir, g) {
					t.Errorf("the amend placed a tombstone on %s: %v", g, r)
				}
			}
			for _, duty := range closingDutiesT(t, runDir) {
				if duty.Docketing == dg && (duty.State == record.ClosingAwaited || duty.State == record.ClosingMissing) {
					t.Errorf("a closing is owed on %s after the amend ended it: %+v", dg, duty)
				}
				if duty.Docketing == dg && duty.State == record.ClosingNotOwed && !strings.Contains(duty.NotOwedWhy, "an amend of the gap") {
					t.Errorf("the closing not owed on %s does not name the amend that ended it: %q", dg, duty.NotOwedWhy)
				}
			}
			if out, err := answerDocketing(t, runDir, dg, "for-raiser"); err == nil {
				t.Errorf("the bench's ruling of ended %s landed: %s", dg, out)
			}
			if out, err := answerDocketing(t, runDir, dh, "for-author", "--final"); err != nil {
				t.Errorf("the docket's first did not move on from ended %s: --for-author on %s: %v\n%s", dg, dh, err, out)
			}
			asSeat(t, runDir, "red-chair", "register")
			plan := planOf(t, asSeat(t, runDir, "red-chair", "dispatch", "next", "--json"))
			if !slices.ContainsFunc(plan.Parties, func(p record.Party) bool {
				return p.SeatID == blueSeat && slices.Contains(p.GapIDs, handleText(t, runDir, g))
			}) {
				t.Errorf("blue is not readied on %s after the amend: %+v, why %q", g, plan.Parties, plan.Why)
			}
			if after, _ := docketingsOn(t, runDir, g); len(after) != 1 {
				t.Errorf("the plan after the amend dockets %s again: %d docketings", g, len(after))
			}
		})
	}
}

// T-B54: AN UNDOCKETED PROPOSAL ON G ENDS WITH THE AMEND, in both twins, and is docketed nowhere by the
// next plan; the author files on G again. A grade-movement docketing on G stands through either amend.
// A statement of G's grades alone: the bench's application of it and A's accept of it, a regrade, each
// end the proposal (picked 2026-12-09, one end rule for both parties).
func TestAnAmendEndsAnUndocketedProposalAndNoGradeMovementDocketing(t *testing.T) {
	for _, c := range amendingActs {
		t.Run(c.name+": an undocketed proposal", func(t *testing.T) {
			runDir, g, g2, d2 := gapOnGapDocketed(t)
			exchangeOn(t, runDir, g)
			m := proposesRegrade(t, runDir, g, "low")
			if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "restated"); err != nil {
				t.Fatalf("the raiser's statement: %v\n%s", err, out)
			}
			c.act(t, runDir, g2, d2)
			ms, _, _ := partyRecord(t, runDir)
			if got := ms[m]; got == nil || got.Standing() || got.Ruled() {
				t.Errorf("proposal %s reads %+v after the amend; want ended, unanswered", m, got)
			}
			if p, _ := standingCols(t, runDir, g); p != "" {
				t.Errorf("gap_state reads proposal %q standing on %s after the amend", p, g)
			}
			asSeat(t, runDir, lensSeat, "register")
			out, err := runAt(t, "regrade", "--run", runDir, "--seat-id", lensSeat, "--accept", m, "--reason", "taken")
			if err == nil || !strings.Contains(err.Error()+out, "no longer stands on gap") || !strings.Contains(err.Error()+out, "an amend of the gap") {
				t.Errorf("the raiser's accept of ended %s = %v\n%s; want refused naming the amend among the ends", m, err, out)
			}
			windowEnds(t, runDir, lensSeat)
			asSeat(t, runDir, "red-chair", "register")
			asSeat(t, runDir, "red-chair", "dispatch", "next", "--json")
			if ds, _ := docketingsOn(t, runDir, g); len(ds) != 0 {
				t.Errorf("the plan docketed the ended proposal: %+v", ds)
			}
		})
		t.Run(c.name+": a grade-movement docketing", func(t *testing.T) {
			runDir, g, g2, d2 := gapOnGapDocketed(t)
			dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
			if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "restated"); err != nil {
				t.Fatalf("the raiser's statement: %v\n%s", err, out)
			}
			c.act(t, runDir, g2, d2)
			_, ds, _ := partyRecord(t, runDir)
			if k := ds[dg]; k == nil || !k.Standing() {
				t.Errorf("grade-movement docketing %s reads %+v after the amend; want standing", dg, k)
			}
			if _, sd := standingCols(t, runDir, g); sd != dg {
				t.Errorf("gap_state reads docketing %q on %s after the amend; want %s", sd, g, dg)
			}
		})
	}
	for _, c := range amendingActs {
		const ends = true
		t.Run(c.name+", grades alone: a proposal", func(t *testing.T) {
			runDir, g, g2, d2 := gapOnGapDocketed(t)
			exchangeOn(t, runDir, g)
			m := proposesRegrade(t, runDir, g, "low")
			if out, err := closingOn(t, runDir, otherLens, g2, "--impact", "low"); err != nil {
				t.Fatalf("the raiser's statement: %v\n%s", err, out)
			}
			c.act(t, runDir, g2, d2)
			if ms, _, _ := partyRecord(t, runDir); ms[m] == nil || ms[m].Standing() == ends {
				t.Errorf("proposal %s reads %+v after %s of grades alone; want ended %v", m, ms[m], c.name, ends)
			}
			want := m
			if ends {
				want = ""
			}
			if p, _ := standingCols(t, runDir, g); p != want {
				t.Errorf("gap_state reads proposal %q on %s after %s of grades alone; want %q", p, g, c.name, want)
			}
		})
	}
}

// T-B54, D(G) FIRST: its ruling stands, and D(G2)'s for-raiser then amends G where the ruling left it
// open; where the ruling closed G, for-raiser is refused, naming the closed gap, and --for-author lands.
func TestAGapOnAGapRuledAfterItsSubject(t *testing.T) {
	for _, c := range []struct {
		name   string
		closes bool
		states []string
	}{{"G's ruling leaves it open", false, []string{"--problem", "restated"}}, {"G's ruling closes it", true, []string{"--problem", "restated"}},
		{"G's ruling closes it, a grade stated", true, []string{"--severity", "high"}}} {
		t.Run(c.name, func(t *testing.T) {
			runDir := seatRun(t)
			g := mintGap(t, runDir, "under", "spec_underspecification")
			exchangeOn(t, runDir, g)
			var dg string
			if c.closes {
				dg = docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			} else {
				dg = docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, proposesRegrade(t, runDir, g, "low"))
			}
			g2 := aboutGapByOther(t, runDir, g)
			d2 := docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			if out, err := closingOn(t, runDir, otherLens, g2, c.states...); err != nil {
				t.Fatalf("the statement: %v\n%s", err, out)
			}
			conveneBench(t, runDir, g, g2)
			var extra []string
			if c.closes {
				extra = []string{"--final"}
			}
			if out, err := answerDocketing(t, runDir, dg, "for-author", extra...); err != nil {
				t.Fatalf("D(G)'s ruling: %v\n%s", err, out)
			}
			out, err := answerDocketing(t, runDir, d2, "for-raiser", "--final")
			if c.closes {
				heldRefusal(t, "--for-raiser on a gap about a closed gap", out, err, handleText(t, runDir, g), "CLOSED", "rule the docketing --for-author")
				if feov.CodeOf(err) != string(feov.Conflict) {
					t.Errorf("the refusal is %s, want a conflict", feov.CodeOf(err))
				}
				if strings.Contains(err.Error()+out, "--id names gap") {
					t.Errorf("the refusal names an --id the bench did not type: %v", err)
				}
				if n := len(benchActs(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND)); n != 0 {
					t.Errorf("the refused answer left %d bench amends", n)
				}
				if out, err := answerDocketing(t, runDir, d2, "for-author", "--final"); err != nil {
					t.Errorf("--for-author on the gap about the closed gap: %v\n%s", err, out)
				}
			} else if err != nil {
				t.Errorf("--for-raiser amending the open G after its ruling: %v\n%s", err, out)
			} else if got := openGap(t, runDir, g); got.Problem != "restated" || got.Severity != "low" {
				t.Errorf("G reads problem %q severity %q, want the amend over the standing ruling's grade", got.Problem, got.Severity)
			}
			_, ds, _ := partyRecord(t, runDir)
			if k := ds[dg]; k == nil || !k.Ruled() {
				t.Errorf("D(G)'s ruling does not stand: %+v", k)
			}
		})
	}
}

// aboutGapByOther is otherLens's gap about gap g.
func aboutGapByOther(t *testing.T, runDir, g string) string {
	t.Helper()
	asSeat(t, runDir, otherLens, "register")
	g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
	if err != nil {
		t.Fatal(err)
	}
	return g2
}

// closingDutiesT is the run's closing duties (record.ClosingDuties), failing the test on a read error.
func closingDutiesT(t *testing.T, runDir string) []record.ClosingDuty {
	t.Helper()
	duties, err := record.ClosingDuties(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	return duties
}
