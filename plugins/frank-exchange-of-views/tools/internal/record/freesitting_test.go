package record

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// A WOKEN SEAT WITH NOTHING TO DO RUNS NO COMMANDS AT ALL. This is the acceptance test for #1089.
//
// Measured across eight runs and 199 wakeups: 48% recorded nothing and cost as much as the
// productive ones — 46% of every command in the run. Two writes made an empty sitting cost
// anything: `register`, to put the sitting on the record, and `log --type nominal`, to close the
// log channel. Both restate what the hooks already capture at both ends of the sitting.
//
// The seat here NEVER REGISTERS AND NEVER LOGS. Its sitting exists because the SubagentStart hook
// wrote `sitting_open` naming the configuration it was dispatched as, and that configuration seats
// exactly one seat. So the dispatch is satisfied, the log is not owed, and the work list is
// complete — at a cost of zero commands.
// AND THE SEAT CAN READ ITS OWN WORK LIST WITHOUT REGISTERING, which is what makes the free
// sitting reachable rather than merely permitted.
//
// The CLI scopes its surface to whoever is asking, and it asks the record. While that lookup read
// only the register table, an unregistered agent had no identity and got the OPERATOR surface — on
// which `show work` does not exist. A seat could therefore skip `register` only by never looking,
// and could only learn it need not look BY looking. Measured: 8 of 9 sittings with nothing owed
// registered anyway. The sibling test above proved the RECORD owed nothing; nothing proved the
// seat could find that out.
// AND ITS SECOND SITTING IS SITTING TWO, which is what keeps its acts writable.
//
// The idempotency key is `<seat>:<verb>:#<sitting>` under a globally unique index, and the sitting
// ordinal counted REGISTERS. A seat that takes the free sitting never registers, so the ordinal
// stayed 0 for every sitting it ever had — and its second singleton act (position, revision,
// verdict, spot-check) keyed identically to its first and was refused as a duplicate. The affordance
// would have been safe only for seats that never act, enforced by nothing but the prose that says so.
func TestABracketedSeatsSittingsAreNumberedWithoutRegisters(t *testing.T) {
	open := func(agent string) *recordpb.SittingOpen {
		return &recordpb.SittingOpen{
			AgentId:   proto.String(agent),
			AgentType: proto.String("frank-exchange-of-views:red-lens-evidence"),
			SeatId:    proto.String(evLens),
		}
	}
	run := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().
		register("red-chair").dispatch(2, evLens).
		add(HarnessSeat, open("agent-1")).
		add(HarnessSeat, open("agent-2")).seed()

	m, err := MergedEvents(run)
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range m.Events {
		if s, opens := m.At.Opens(e); opens && s == evLens {
			n++
		}
	}
	if n != 2 {
		t.Errorf("a seat bracketed twice has had %d sitting(s), want 2 — the ordinal counts what "+
			"OPENS a sitting, and a register is only one of the two ways", n)
	}
}

// AND IT IS NOT ANONYMOUS IN THE VIEWS EITHER, which is what keeps the saving measurable.
//
// `seat_metrics` LEFT JOINs `seat_of_agent`, and that view read the register table alone. A seat
// that takes the free sitting therefore appeared with a NULL seat_id — its turns counted, its
// identity gone — so the per-seat cost table would name every seat except the cheapest ones, and
// the acts subquery keyed on seat_id would find nothing. The saving would have made the run harder
// to read, which is the opposite of the point.
func TestABracketedSeatIsNamedInSeatOfAgent(t *testing.T) {
	run := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().
		register("red-chair").dispatch(2, evLens).
		add(HarnessSeat, &recordpb.SittingOpen{
			AgentId:   proto.String("agent-lens-1"),
			AgentType: proto.String("frank-exchange-of-views:red-lens-evidence"),
			SeatId:    proto.String(evLens),
		}).seed()

	db, err := openRunForRead(run)
	if err != nil || db == nil {
		t.Fatalf("open: %v", err)
	}
	var seat string
	found, err := queryRow(run, []any{&seat},
		`SELECT "seat_id" FROM "seat_of_agent" WHERE "agent_id" = ?`, "agent-lens-1")
	if err != nil {
		t.Fatalf("seat_of_agent: %v", err)
	}
	if !found || seat != evLens {
		t.Errorf("a bracketed agent is %q (found=%v) in seat_of_agent — it must be %q, or every "+
			"view joined to it reports the cheapest sittings as anonymous", seat, found, evLens)
	}
}

func TestAHookOpenedSeatIsIdentifiedWithoutRegistering(t *testing.T) {
	run := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().
		register("red-chair").dispatch(2, evLens).
		add(HarnessSeat, &recordpb.SittingOpen{
			AgentId:   proto.String("agent-lens-1"),
			AgentType: proto.String("frank-exchange-of-views:red-lens-evidence"),
			SeatId:    proto.String(evLens),
		}).seed()

	seat, found, err := SeatOfAgent(run, "agent-lens-1")
	if err != nil {
		t.Fatalf("SeatOfAgent: %v", err)
	}
	if !found || seat != evLens {
		t.Errorf("a hook-opened agent resolved to (%q, %v) — it must resolve to %q, or the seat is "+
			"handed the operator surface and has to register to see its own work list", seat, found, evLens)
	}

	// AN AGENT THE HARNESS NEVER BRACKETED IS STILL UNBOUND. The fallback reads a recorded
	// bracket, never a guess from the ambient environment.
	if _, found, err := SeatOfAgent(run, "agent-nobody"); err != nil || found {
		t.Errorf("an agent with no register and no bracket resolved to a seat (found=%v, err=%v)", found, err)
	}
}

func TestAWokenLensWithNothingToDoOwesNothingAndRunsNoCommands(t *testing.T) {
	// hookOpened is the lens's hook-opened sitting; after its full sitting before it, it is the lens's
	// full re-read.
	hookOpenedAfter := func(prior bool) *stage {
		b := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().register("red-chair")
		if prior {
			b.sit(2, evLens)
		}
		return b.dispatch(2, evLens).
			add(HarnessSeat, &recordpb.SittingOpen{
				AgentId:   proto.String("agent-lens-1"),
				AgentType: proto.String("frank-exchange-of-views:red-lens-evidence"),
				SeatId:    proto.String(evLens),
			})
	}
	hookOpened := func() *stage { return hookOpenedAfter(false) }

	// The writer hands the report text the sitting owes after the seat's calls, so the woken lens
	// runs no command for it either; until it is handed, the list is not complete (#1986).
	s := sittingOfRunT(t, hookOpened().served(evLens, 2).seed(), "lens", evLens)
	if owed := owedItems(s); len(owed) != 0 {
		t.Errorf("a hook-opened sitting still owes %+v — the seat would have to run a command to discharge it", owed)
	}
	if !s.Complete {
		t.Errorf("a hook-opened empty sitting is not complete, so the seat cannot end its turn: %+v", s.Open)
	}

	// AND THE SITTING COUNTED, which is the half that keeps the saving from becoming a loop.
	// `dispatch` readies a seat until it has SAT: if a hook-opened sitting did not count, the lens
	// would be re-dispatched for the same unsat dispatch forever.
	//
	// THE LENS IS NOT READIED AGAIN once the report was served to it in that sitting, its full re-read
	// after a first sitting that was served it too: its pin is the
	// head (retirement.go), and the fold that says so reads the hook-opened sitting through the same
	// ledger the work list does. The chair plans after the lens returned, so its agent's stop is on
	// the record: a sitting still open is not one it sat through (satThrough).
	plan, err := PlanDispatch(hookOpenedAfter(true).served(evLens, 2).stop("agent-lens-1").seed())
	if err != nil {
		t.Fatal(err)
	}
	why := strings.Join(plan.Why, " | ")
	if len(plan.Parties) != 0 || strings.Contains(why, "never sat") {
		t.Errorf("the lens sat (hook-opened) and dispatch still treats it as unsat: parties %+v, why %s", plan.Parties, why)
	}
	if !strings.Contains(why, evLens+": its delivery is at the head (pin 2)") {
		t.Errorf("the lens fold did not count the hook-opened sitting, so it reached the ledger "+
			"for the work list and not for the fold: %s", why)
	}

	// A SITTING THAT WAS NEVER SERVED THE REPORT COUNTS AS SAT, AND LEAVES THE LENS BEHIND THE HEAD.
	// It is one sitting toward retirement, so the readying is bounded; it moves no pin, so the lens
	// that skipped its audit is ready at the head again rather than read as having done it (#1458).
	plan, err = PlanDispatch(hookOpened().stop("agent-lens-1").seed())
	if err != nil {
		t.Fatal(err)
	}
	why = strings.Join(plan.Why, " | ")
	if _, ready := partyOf(plan, evLens); !ready || strings.Contains(why, "never sat") ||
		!strings.Contains(why, evLens+": no sitting it sat through holds a complete delivery of report text, behind head 2 — audits the report (1 sitting(s) in a row") {
		t.Errorf("a sat sitting that was never served the report: parties %+v, why %s — want the lens ready behind the head, one sitting counted", plan.Parties, why)
	}
}

// BLUE STILL PAYS, AND THE TABLE SAYS WHY. `blue-researcher` is dispatched as blue-lane-N,
// blue-respond and frontier, so a sitting_open naming it cannot say which of the three sat. The
// honest answer is that the sitting is not knowable from the hook, and blue's register stays
// load-bearing — not a guess at the most likely seat.
func TestBlueGetsNoFreeSittingBecauseItsConfigurationSeatsThree(t *testing.T) {
	st := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().
		register("red-chair").dispatch(2, "blue-respond", "G1").
		add(HarnessSeat, &recordpb.SittingOpen{
			AgentId:   proto.String("agent-blue-1"),
			AgentType: proto.String("frank-exchange-of-views:blue-researcher"),
		})
	s := sittingOfRunT(t, st.seed(), "blue", "blue-respond")
	if len(owedItems(s)) == 0 {
		t.Error("blue's sitting was satisfied by a hook that cannot know which of three seats sat")
	}
}

// AN UNKNOWN CONFIGURATION OPENS NOTHING. While a run is live the SubagentStart hook attributes
// every subagent in that project to it — a dev session's included. A type this build has not been
// taught must resolve to no seat rather than forge a sitting for one.
func TestAnUnknownConfigurationOpensNoSitting(t *testing.T) {
	st := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().
		register("red-chair").dispatch(2, evLens).
		add(HarnessSeat, &recordpb.SittingOpen{
			AgentId:   proto.String("agent-stranger"),
			AgentType: proto.String("some-other-plugin:general-purpose"),
		})
	s := sittingOfRunT(t, st.seed(), "lens", evLens)
	if len(owedItems(s)) == 0 {
		t.Error("a subagent from another plugin opened a sitting for a lens that never ran")
	}
}
