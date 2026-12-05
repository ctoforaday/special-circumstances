package cli

import (
	"fmt"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// A STATEMENT RESTATING AN EARLIER RULING'S DECIDED VALUE BESIDE A PART G′ LACKS (§III.B4, R10): two
// gaps on G, G2's ruling for its raiser decides a value of G, and G3's raiser then states that value
// again beside a part G does not carry. Restating a decided value moves nothing an earlier ruling
// decided (requireAxesUndecided and requireWordingUndecided skip an equal value), so neither the
// bench's application nor the author's accept of G3 is refused by the earlier ruling, and each ends
// D(G3). The bench writes only the part G lacks (GapCarriesParts) and leaves G2's ruling tombstone
// standing (a bench application ends none); the author's accept writes the statement whole — the
// restated decided part included, as an amend or regrade that changes nothing — and, as A's change to
// G, ends that tombstone. Per reading of "part": across parts (the decided grades beside new wording,
// the decided wording beside new grades) and within one (the decided axis beside a new axis, the
// decided field beside a new field).
func TestAStatementRestatingADecidedValueBesideANewPart(t *testing.T) {
	const third = "red-lens-dark-side"
	type acts struct{ amends, regrades int }
	for _, c := range []struct {
		name            string
		decides, states []string // G2's statement, ruled for its raiser first; G3's
		bench, accept   acts     // the acts each arm writes on G
		problem, check  string   // G's problem and acceptance check once G3's statement applies
		sev, lik        string   // G's severity and likelihood once it applies
	}{
		{"decided grades beside new wording", []string{"--severity", "high"}, []string{"--severity", "high", "--problem", "the new wording"},
			acts{1, 0}, acts{1, 1}, "the new wording", mintCheck, "high", "medium"},
		{"decided wording beside new grades", []string{"--problem", "the decided wording"}, []string{"--problem", "the decided wording", "--severity", "high"},
			acts{0, 1}, acts{1, 1}, "the decided wording", mintCheck, "high", "medium"},
		{"decided axis beside a new axis", []string{"--severity", "high"}, []string{"--severity", "high", "--likelihood", "low"},
			acts{0, 1}, acts{0, 1}, "the defect", mintCheck, "high", "low"},
		{"decided field beside a new field", []string{"--problem", "the decided wording"}, []string{"--problem", "the decided wording", "--acceptance-check", "the new check"},
			acts{1, 0}, acts{1, 0}, "the decided wording", "the new check", "medium", "medium"},
	} {
		for _, arm := range []string{"the bench's for-raiser", "the author's accept"} {
			t.Run(c.name+"/"+arm, func(t *testing.T) {
				runDir := seatRun(t)
				g := mintGap(t, runDir, "under", "spec_underspecification")
				g2 := aboutGapBy(t, runDir, otherLens, "g2", "spec_underspecification", g)
				g3 := aboutGapBy(t, runDir, third, "g3", "unsourced_claim", g)
				d2 := docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
				d3 := docketNow(t, runDir, g3, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
				if out, err := closingOn(t, runDir, otherLens, g2, c.decides...); err != nil {
					t.Fatalf("G2's statement: %v\n%s", err, out)
				}
				conveneBench(t, runDir, g2)
				if out, err := answerDocketing(t, runDir, d2, "for-raiser", "--final"); err != nil {
					t.Fatalf("the first ruling: %v\n%s", err, out)
				}
				if standingRuling(t, runDir, g2) != d2 {
					t.Fatalf("no ruling tombstone of %s stands on %s", d2, g2)
				}
				asSeat(t, runDir, third, "register")
				if out, err := closingOn(t, runDir, third, g3, c.states...); err != nil {
					t.Fatalf("G3's statement restating the decided value: %v\n%s", err, out)
				}
				amends, regrades := countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND), countType(t, runDir, recordpb.EventType_EVENT_TYPE_REGRADE)
				want, tombstone := c.bench, d2
				if arm == "the bench's for-raiser" {
					conveneBench(t, runDir, g3)
					if out, err := answerDocketing(t, runDir, d3, "for-raiser", "--final"); err != nil {
						t.Fatalf("--for-raiser on %s: %v\n%s", d3, err, out)
					}
				} else {
					want, tombstone = c.accept, ""
					asSeat(t, runDir, lensSeat, "register")
					if out, err := runAt(t, "amend", "--run", runDir, "--seat-id", lensSeat, "--accept", g3, "--reason", "the raiser is right"); err != nil {
						t.Fatalf("amend --accept %s: %v\n%s", g3, err, out)
					}
				}
				got := acts{countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND) - amends, countType(t, runDir, recordpb.EventType_EVENT_TYPE_REGRADE) - regrades}
				if got != want {
					t.Errorf("%s wrote %d amend(s) and %d regrade(s) of %s, want %d and %d", arm, got.amends, got.regrades, g, want.amends, want.regrades)
				}
				if _, standing, err := record.StandingOnGap(runtest.Open(t, runDir), g3); err != nil || standing != "" {
					t.Errorf("D(G3) after %s: %q (%v), want none standing", arm, standing, err)
				}
				if r := standingRuling(t, runDir, g2); r != tombstone {
					t.Errorf("the ruling tombstone on G2 after %s = %q, want %q", arm, r, tombstone)
				}
				o := openGap(t, runDir, g)
				if o.Problem != c.problem || o.AcceptanceGate != c.check || fmt.Sprint(o.Severity) != c.sev || fmt.Sprint(o.Likelihood) != c.lik {
					t.Errorf("G reads problem %q check %q severity %v likelihood %v, want %q %q %s %s",
						o.Problem, o.AcceptanceGate, o.Severity, o.Likelihood, c.problem, c.check, c.sev, c.lik)
				}
			})
		}
	}
}

// mintCheck is the acceptance check mintGap mints.
const mintCheck = "the acceptance check red runs at re-audit"
