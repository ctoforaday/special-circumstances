package cli

import (
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// THE DOCKET'S FIRST IS READIED FOR THE BENCH AGAIN, ONCE PER CHAIR SITTING (§III.B4, the docket order;
// R9 finding 3). The bench rules only the docket's first, so a first the bench sat on and left unruled
// would hold every docketing behind it to the terminal sitting. A and B are docketed with their
// closings in; the bench sits on A and B and rules nothing; C is docketed after. At the chair's next
// sitting the plan convenes the bench on A again — on A alone: B, which the bench also sat on and is
// not the first, is not readied again, and C waits behind it. Within a chair sitting a first the bench
// has sat for is not readied again (the plan read after the bench's sitting); once A is ruled, B is the
// first and is readied again in that sitting, C with it, and after a bench sitting on B that rules
// nothing, B alone at the chair's next sitting.
func TestTheDocketsFirstIsReadiedAgainOncePerSitting(t *testing.T) {
	runDir := acceptRun(t)
	a, err := mintQuote(t, runDir, "A", acceptS+".")
	if err != nil {
		t.Fatal(err)
	}
	b, err := mintQuote(t, runDir, "B", freezeLater, "--class", otherClass)
	if err != nil {
		t.Fatal(err)
	}
	c, err := mintQuote(t, runDir, "C", freezeElse)
	if err != nil {
		t.Fatal(err)
	}
	a, b, c = handleText(t, runDir, a), handleText(t, runDir, b), handleText(t, runDir, c)
	da := docketNow(t, runDir, a, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	docketNow(t, runDir, b, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	states := func(gap, quote, with string) {
		t.Helper()
		if out, err := redStates(t, runDir, gap, "--quote", quote, "--new", with); err != nil {
			t.Fatalf("the raiser's closing on %s: %v\n%s", gap, err, out)
		}
		if out, err := blueStates(t, runDir, gap, ""); err != nil {
			t.Fatalf("blue's closing on %s: %v\n%s", gap, err, out)
		}
	}
	plan := func(register bool) ([]string, []string) {
		t.Helper()
		if register {
			asSeat(t, runDir, "red-chair", "register")
		}
		p := planOf(t, asSeat(t, runDir, "red-chair", "dispatch", "next", "--json"))
		for _, s := range p.Parties {
			if s.SeatID == "judge" {
				return s.GapIDs, p.Why
			}
		}
		return nil, p.Why
	}
	// sittingPlan is the plan read within the chair's sitting, after the bench's: the chair's own
	// `dispatch next` there is refused until it registers again, and the record's plan is the same fold.
	sittingPlan := func() ([]string, []string) {
		t.Helper()
		p, err := record.PlanDispatch(runtest.Open(t, runDir))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range p.Parties {
			if s.SeatID == "judge" {
				return s.GapIDs, p.Why
			}
		}
		return nil, p.Why
	}
	want := func(what string, got, why []string, gaps ...string) {
		t.Helper()
		if !slices.Equal(got, gaps) {
			t.Errorf("%s: the bench is convened on %v, want %v:\n%s", what, got, gaps, strings.Join(why, "\n"))
		}
	}
	states(a, acceptS+".", acceptN+".")
	states(b, freezeLater, "Volume recovered by June.")
	gaps, why := plan(true)
	want("the first plan", gaps, why, a, b)
	asSeat(t, runDir, "judge", "register", "--occasion", "docket") // sits, and rules nothing
	docketNow(t, runDir, c, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
	states(c, freezeElse, "The year opened poorly.")
	gaps, why = plan(true)
	want("the chair's next sitting", gaps, why, a)
	asSeat(t, runDir, "judge", "register", "--occasion", "docket") // sits, and rules nothing
	gaps, why = sittingPlan()
	want("after a second sitting on A that ruled nothing, in the same chair sitting", gaps, why)
	if out, err := answerDocketing(t, runDir, da, "for-author", "--final"); err != nil {
		t.Fatalf("A's ruling: %v\n%s", err, out)
	}
	gaps, why = sittingPlan()
	want("once A is ruled, in the same chair sitting", gaps, why, b, c)
	gaps, why = plan(true)
	want("the chair's sitting after A's ruling", gaps, why, b, c)
	asSeat(t, runDir, "judge", "register", "--occasion", "docket") // sits, and rules nothing
	gaps, why = sittingPlan()
	want("after a sitting on B that ruled nothing, in the same chair sitting", gaps, why)
	gaps, why = plan(true)
	want("the chair's sitting after that", gaps, why, b)
}
