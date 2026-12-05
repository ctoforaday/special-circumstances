package cli

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// T-B48, A LENS THE AUTHOR: on a gap about a gap its author, a lens, proposes a close and a regrade,
// and the gap's raiser takes each by its own act — accepts naming the motion, no ruling written.
func TestARaiserTakesALensAuthorsProposal(t *testing.T) {
	for _, act := range []string{"close", "regrade"} {
		t.Run(act, func(t *testing.T) {
			runDir := seatRun(t)
			g := mintGap(t, runDir, "under", "spec_underspecification")
			g2 := aboutGapByOther(t, runDir, g)
			lensExchange(t, runDir, g2)
			flags := closeFlags("not_a_defect")
			if act == "regrade" {
				flags = []string{"--severity", "low"}
			}
			args := append([]string{"motion", "docket", "file", act, "--run", runDir, "--seat-id", lensSeat, "--id", g2, "--reason", "r", "--json"}, flags...)
			out, err := actOnce(t, args...)
			if err != nil {
				t.Fatalf("the author lens's %s proposal: %v\n%s", act, err, out)
			}
			m := filedMotionID(t, out)
			asSeat(t, runDir, otherLens, "register")
			take := []string{act, "--run", runDir, "--seat-id", otherLens, "--accept", m, "--reason", "the author is right"}
			if out, err := actOnce(t, take...); err != nil {
				t.Fatalf("the raiser's %s --accept %s: %v\n%s", act, m, err, out)
			}
			ms, _, evs := partyRecord(t, runDir)
			if got := ms[m]; got == nil || got.Ruling != record.AcceptedWord || got.RulingBy != otherLens {
				t.Errorf("motion %s reads %+v; want answered %q by %s", m, got, record.AcceptedWord, otherLens)
			}
			for _, e := range evs {
				if r, ok := recordpb.BodyAs[*recordpb.MotionRule](e); ok {
					t.Errorf("the accept wrote a ruling: %v", r)
				}
			}
			if p, d := standingCols(t, runDir, g2); p != "" || d != "" {
				t.Errorf("gap_state reads proposal %q and docketing %q standing; want none", p, d)
			}
		})
	}
}

// lensExchange is one exchange on g2, a gap about a gap: its author and its raiser each sit on it twice.
func lensExchange(t *testing.T, runDir, g2 string) {
	t.Helper()
	ensureCast(t, runDir)
	for range 2 {
		for _, seat := range []string{lensSeat, otherLens} {
			if _, err := record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: "red-chair"}, dispatchOf(seat, handleText(t, runDir, g2))); err != nil {
				t.Fatalf("%s dispatched on %s: %v", seat, g2, err)
			}
			if out, err := run(t, "register", "--run", runDir, "--seat-id", seat); err != nil {
				t.Fatalf("%s's sitting: %v\n%s", seat, err, out)
			}
		}
	}
	for _, seat := range []string{lensSeat, otherLens} {
		if out, err := run(t, "register", "--run", runDir, "--seat-id", seat); err != nil {
			t.Fatalf("%s's sitting: %v\n%s", seat, err, out)
		}
	}
}

// T-B48: THE ACCEPT IS HELD TO THE ACT'S OWN CHECKS: a raiser's close --accept of a proposal on a gap
// whose evidence demand is unmet is refused naming the demand, records nothing and leaves M standing.
func TestARaisersAcceptOfACloseMeetsItsGapsDemand(t *testing.T) {
	runDir := acceptRun(t)
	g, err := mintQuote(t, runDir, "S", acceptS+".", "--class", "unsourced_claim", "--check-kind", "source", "--check", "a source states the claim")
	if err != nil {
		t.Fatal(err)
	}
	exchangeOn(t, runDir, g)
	m := proposeClose(t, runDir, blueSeat, g, "repaired", "the sentence holds")
	asSeat(t, runDir, lensSeat, "register")
	closes := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSE)
	out, err := actOnce(t, acceptArgs(runDir, "close", m)...)
	heldRefusal(t, "the raiser's close --accept with the demand unmet", out, err, "source")
	if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_CLOSE); n != closes {
		t.Errorf("closes on the record %d, want %d", n, closes)
	}
	if p, _ := standingCols(t, runDir, g); p != m {
		t.Errorf("gap_state reads proposal %q standing; want %s", p, m)
	}
}

// T-B30: A GRADE-MOVEMENT DOCKETING TAKES NO PROPOSAL, of either act, and AFTER A REMAND ONE LANDS: the
// remand's exchange is had, and the author's proposal is filed.
func TestAProposalMeetsAGradeMovementDocketingAndFollowsARemand(t *testing.T) {
	for act, flags := range map[string][]string{"close": closeFlags("not_a_defect"), "regrade": {"--severity", "low"}} {
		t.Run(act+" under grade movement", func(t *testing.T) {
			runDir := seatRun(t)
			g := mintGap(t, runDir, "moved", "spec_underspecification")
			exchangeOn(t, runDir, g)
			d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
			out, err := propose(t, runDir, blueSeat, act, g, flags...)
			if err != nil && strings.Contains(err.Error()+out, "changed after your sitting opened") {
				out, err = propose(t, runDir, blueSeat, act, g, flags...)
			}
			heldRefusal(t, "blue's "+act+" proposal", out, err, "docketing "+d)
		})
	}
	t.Run("after a remand", func(t *testing.T) {
		runDir := seatRun(t)
		g := mintGap(t, runDir, "remanded", "spec_underspecification")
		exchangeOn(t, runDir, g)
		d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		conveneBench(t, runDir, g)
		if out, err := answerDocketing(t, runDir, d, "remand", "--direction", "one more exchange"); err != nil {
			t.Fatalf("the remand: %v\n%s", err, out)
		}
		exchangeOn(t, runDir, g)
		m := proposeClose(t, runDir, blueSeat, g, "not_a_defect", "after the remand's exchange")
		if p, sd := standingCols(t, runDir, g); p != m || sd != "" {
			t.Errorf("gap_state reads proposal %q and docketing %q; want %s and none", p, sd, m)
		}
	})
}

// T-B44 (the lock): while a gap about gap G is docketed, G's minter takes no proposal on G: its close
// --accept M and its regrade --accept M are refused naming the docketing, and M stands.
func TestAMintersAcceptOfAProposalOnALockedGapIsRefused(t *testing.T) {
	for _, act := range []string{"close", "regrade"} {
		t.Run(act, func(t *testing.T) {
			runDir := seatRun(t)
			g := mintGap(t, runDir, "locked", "spec_underspecification")
			exchangeOn(t, runDir, g)
			var m string
			if act == "close" {
				m = proposeClose(t, runDir, blueSeat, g, "not_a_defect", "the sentence says what the gap asks")
			} else {
				if err := proposeRegradeOf(t, runDir, blueSeat, g, "low"); err != nil {
					t.Fatal(err)
				}
				m = lastBody(t, runDir, &recordpb.Motion{}).GetMotionId()
			}
			asSeat(t, runDir, lensSeat, "register")
			d := docketNow(t, runDir, aboutGapByOther(t, runDir, g), recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			out, err := actOnce(t, acceptArgs(runDir, act, m)...)
			heldRefusal(t, "the minter's "+act+" --accept "+m+" under the lock", out, err, d, "is locked", "Nothing was recorded")
			if p, _ := standingCols(t, runDir, g); p != m {
				t.Errorf("gap_state reads proposal %q standing; want %s", p, m)
			}
		})
	}
}
