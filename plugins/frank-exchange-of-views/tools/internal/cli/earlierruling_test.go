package cli

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// aboutGapBy is seat's mint of a gap of class about gap on, with grades.
func aboutGapBy(t *testing.T, runDir, seat, key, class, on string) string {
	t.Helper()
	asSeat(t, runDir, seat, "register")
	out, err := run(t, "mint", "--run", runDir, "--seat-id", seat, "--key", key, "--about-kind", "gap", "--about", on,
		"--class", class, "--problem", "the gap's wording is at fault", "--fix", "restate it",
		"--check-kind", "document", "--check", "the gap's wording is right",
		"--severity", "medium", "--likelihood", "medium", "--impact", "medium", "--complexity", "low")
	if err != nil {
		t.Fatalf("%s's gap on %s: %v\n%s", seat, on, err, out)
	}
	return gapID(out)
}

// AN EARLIER RULING'S DECIDED WORDING HOLDS AGAINST EVERY LATER APPLICATION (§III.B4, T-B54): two gaps
// on G, each docketed with its raiser stating G's problem. The first, ruled for its raiser, writes the
// bench's amend of G; the second's for-raiser ruling changes the field that amend wrote, and is
// refused naming the first ruling's docketing while its tombstone stands. The author's side lands.
// After A's next amend of G ends that tombstone, a statement of the field lands. Either order.
func TestALaterApplicationChangesNoWordingAnEarlierRulingDecided(t *testing.T) {
	const third = "red-lens-dark-side"
	for _, order := range []string{"G2 then G3", "G3 then G2"} {
		for _, after := range []string{"for-author lands", "lands after A's next amend"} {
			t.Run(order+": "+after, func(t *testing.T) {
				runDir := seatRun(t)
				g := mintGap(t, runDir, "under", "spec_underspecification")
				g2 := aboutGapBy(t, runDir, otherLens, "g2", "spec_underspecification", g)
				g3 := aboutGapBy(t, runDir, third, "g3", "unsourced_claim", g)
				if order == "G3 then G2" {
					g2, g3 = g3, g2
				}
				raiser := map[string]string{g2: otherLens, g3: third}
				if order == "G3 then G2" {
					raiser = map[string]string{g2: third, g3: otherLens}
				}
				d2 := docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
				d3 := docketNow(t, runDir, g3, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
				for gap, problem := range map[string]string{g2: "the first ruling's wording", g3: "the second statement's wording"} {
					if out, err := closingOn(t, runDir, raiser[gap], gap, "--problem", problem); err != nil {
						t.Fatalf("%s's statement: %v\n%s", raiser[gap], err, out)
					}
				}
				conveneBench(t, runDir, g2, g3)
				if out, err := answerDocketing(t, runDir, d2, "for-raiser", "--final"); err != nil {
					t.Fatalf("the first ruling: %v\n%s", err, out)
				}
				// The second is ruled in a sitting of its own: the bench writes one amend of a gap a sitting.
				conveneBench(t, runDir, g3)
				amends := countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND)
				out, err := answerDocketing(t, runDir, d3, "for-raiser", "--final")
				heldRefusal(t, "a later bench amend of the problem the first ruling wrote", out, err, d2)
				if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND); got != amends {
					t.Fatalf("amends on the record %d, want %d: G's problem reads %q", got, amends, openGap(t, runDir, g).Problem)
				}
				if after == "for-author lands" {
					if out, err := answerDocketing(t, runDir, d3, "for-author", "--final"); err != nil {
						t.Errorf("--for-author on the second: %v\n%s", err, out)
					}
					return
				}
				if out, err := answerDocketing(t, runDir, d3, "remand", "--direction", "state another field"); err != nil {
					t.Fatalf("--remand of the second: %v\n%s", err, out)
				}
				asSeat(t, runDir, lensSeat, "register")
				if out, err := amendGap(t, runDir, lensSeat, g, "--acceptance-check", "A's own check", "--reason", "narrower"); err != nil {
					t.Fatalf("A's next amend of G: %v\n%s", err, out)
				}
				if standingRuling(t, runDir, g2) != "" {
					t.Fatalf("A's amend of %s left the ruling tombstone on %s standing", g, g2)
				}
				d4 := docketNow(t, runDir, g3, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
				asSeat(t, runDir, raiser[g3], "register")
				if out, err := closingOn(t, runDir, raiser[g3], g3, "--problem", "the second statement's wording"); err != nil {
					t.Fatalf("the statement again: %v\n%s", err, out)
				}
				conveneBench(t, runDir, g3)
				if out, err := answerDocketing(t, runDir, d4, "for-raiser", "--final"); err != nil {
					t.Errorf("--for-raiser after the tombstone ended: %v\n%s", err, out)
				}
			})
		}
	}
}

// AN EARLIER RULING'S DECIDED AXES HOLD AGAINST EVERY LATER APPLICATION (§III.B4, T-B50): per pair of
// grade-deciding rulings on one gap G, the later application moving the axis the earlier decided is
// refused naming its docketing, and the other side lands. The pairs: a regrade proposal on G ruled
// either way, then a gap-on-gap grade; grade movement on G kept or restored, then a gap-on-gap grade; a
// gap-on-gap grade, then a regrade proposal for its author.
func TestALaterApplicationMovesNoAxisAnEarlierRulingDecided(t *testing.T) {
	// onGap docketes G2 about g stating severity high.
	onGap := func(t *testing.T, runDir, g string) (g2, d2 string) {
		g2 = aboutGapBy(t, runDir, otherLens, "g2", "spec_underspecification", g)
		d2 = docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := closingOn(t, runDir, otherLens, g2, "--severity", "high"); err != nil {
			t.Fatalf("the statement: %v\n%s", err, out)
		}
		return g2, d2
	}
	later := func(t *testing.T, runDir, gap, dFirst, dLater, answer, other string, extra ...string) {
		t.Helper()
		conveneBench(t, runDir, gap)
		regrades := countType(t, runDir, recordpb.EventType_EVENT_TYPE_REGRADE)
		out, err := answerDocketing(t, runDir, dLater, answer, extra...)
		heldRefusal(t, "--"+answer+" moving the axis the earlier ruling decided", out, err, dFirst)
		if got := countType(t, runDir, recordpb.EventType_EVENT_TYPE_REGRADE); got != regrades {
			t.Fatalf("regrades on the record %d, want %d", got, regrades)
		}
		if out, err := answerDocketing(t, runDir, dLater, other, extra...); err != nil {
			t.Errorf("--%s on the later docketing: %v\n%s", other, err, out)
		}
	}
	for _, first := range []string{"for-author", "for-raiser"} {
		t.Run("a regrade proposal "+first+", then a gap-on-gap grade", func(t *testing.T) {
			runDir := seatRun(t)
			g := mintGap(t, runDir, "under", "spec_underspecification")
			exchangeOn(t, runDir, g)
			out, err := propose(t, runDir, blueSeat, "regrade", g, "--severity", "low")
			if err != nil {
				t.Fatal(err)
			}
			dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, filedMotionID(t, out))
			g2, d2 := onGap(t, runDir, g)
			conveneBench(t, runDir, g, g2)
			if out, err := answerDocketing(t, runDir, dg, first); err != nil {
				t.Fatalf("the first ruling: %v\n%s", err, out)
			}
			later(t, runDir, g2, dg, d2, "for-raiser", "for-author", "--final")
		})
	}
	for _, first := range []string{"keep", "restore"} {
		t.Run("grade movement "+first+", then a gap-on-gap grade", func(t *testing.T) {
			runDir := seatRun(t)
			g := mintGap(t, runDir, "under", "spec_underspecification")
			if out, err := lensRegrade(t, runDir, g, "severity", "low"); err != nil {
				t.Fatalf("the raiser's move: %v\n%s", err, out)
			}
			dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, "")
			g2, d2 := onGap(t, runDir, g)
			conveneBench(t, runDir, g, g2)
			if out, err := answerDocketing(t, runDir, dg, first); err != nil {
				t.Fatalf("the first ruling: %v\n%s", err, out)
			}
			later(t, runDir, g2, dg, d2, "for-raiser", "for-author", "--final")
		})
	}
	// The application ends a proposal on G filed before it (§III.B4, picked 2026-12-09), so the
	// regrade proposal is filed after the ruling.
	t.Run("a gap-on-gap grade, then a regrade proposal for its author", func(t *testing.T) {
		runDir := seatRun(t)
		g := mintGap(t, runDir, "under", "spec_underspecification")
		g2, d2 := onGap(t, runDir, g)
		conveneBench(t, runDir, g2)
		if out, err := answerDocketing(t, runDir, d2, "for-raiser", "--final"); err != nil {
			t.Fatalf("the first ruling: %v\n%s", err, out)
		}
		exchangeOn(t, runDir, g)
		out, err := propose(t, runDir, blueSeat, "regrade", g, "--severity", "low")
		if err != nil && strings.Contains(err.Error()+out, "changed after your sitting opened") {
			out, err = propose(t, runDir, blueSeat, "regrade", g, "--severity", "low")
		}
		if err != nil {
			t.Fatal(err)
		}
		dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, filedMotionID(t, out))
		later(t, runDir, g, d2, dg, "for-author", "for-raiser")
	})
}

// A READY RUN IS RULED IN ONE SITTING (§III.B4): two docketings whose applications write one gap, on
// fields and axes neither shares, are each ruled for their raiser in the one docket sitting convened on
// both — two wordings of G, two grades of G, and a regrade proposal's grade with a gap-on-gap's.
func TestOneSittingRulesTwoApplicationsOnOneGap(t *testing.T) {
	const third = "red-lens-dark-side"
	for _, c := range []struct {
		name       string
		one, other []string
	}{
		{"two wordings", []string{"--problem", "restated"}, []string{"--acceptance-check", "a check that can fail"}},
		{"two grades", []string{"--severity", "high"}, []string{"--impact", "low"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			runDir := seatRun(t)
			g := mintGap(t, runDir, "under", "spec_underspecification")
			g2 := aboutGapBy(t, runDir, otherLens, "g2", "spec_underspecification", g)
			g3 := aboutGapBy(t, runDir, third, "g3", "unsourced_claim", g)
			d2 := docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			d3 := docketNow(t, runDir, g3, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			for _, s := range []struct {
				seat, gap string
				args      []string
			}{{otherLens, g2, c.one}, {third, g3, c.other}} {
				if out, err := closingOn(t, runDir, s.seat, s.gap, s.args...); err != nil {
					t.Fatalf("%s's statement: %v\n%s", s.seat, err, out)
				}
			}
			conveneBench(t, runDir, g2, g3)
			for _, d := range []string{d2, d3} {
				if out, err := answerDocketing(t, runDir, d, "for-raiser", "--final"); err != nil {
					t.Errorf("--for-raiser on %s, in the sitting convened on both: %v\n%s", d, err, out)
				}
			}
		})
	}
	t.Run("a regrade proposal, then a gap-on-gap grade on another axis", func(t *testing.T) {
		runDir := seatRun(t)
		g := mintGap(t, runDir, "under", "spec_underspecification")
		exchangeOn(t, runDir, g)
		dg := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, proposesRegrade(t, runDir, g, "low"))
		g2 := aboutGapBy(t, runDir, otherLens, "g2", "spec_underspecification", g)
		d2 := docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := closingOn(t, runDir, otherLens, g2, "--impact", "low"); err != nil {
			t.Fatalf("the statement: %v\n%s", err, out)
		}
		conveneBench(t, runDir, g, g2)
		if out, err := answerDocketing(t, runDir, dg, "for-author"); err != nil {
			t.Fatalf("the first ruling: %v\n%s", err, out)
		}
		if out, err := answerDocketing(t, runDir, d2, "for-raiser", "--final"); err != nil {
			t.Errorf("--for-raiser on %s, in the sitting convened on both: %v\n%s", d2, err, out)
		}
	})
}

// T-B54: THE EXCHANGE RESTARTS AT THE AMEND, AND A FRESH IMPASSE READS ITS OWN CLOSINGS. G was at
// impasse and docketed, with both parties' closings in, when the bench's amend from D(G2) ended D(G).
// The plans after it write no docketing on G until blue has answered the amended demand; then a fresh
// impasse writes a new docketing, on which both parties owe a closing again, and whose positions read
// neither closing stated before the amend.
func TestAFreshImpasseAfterAnAmendReadsItsOwnClosings(t *testing.T) {
	for _, c := range amendingActs {
		t.Run(c.name, func(t *testing.T) { freshImpasseAfter(t, c.act) })
	}
}

// amendEndsImpasse is gap g brought to its limits by one exchange, docketed, and that docketing ended by
// act's amend of g.
func amendEndsImpasse(t *testing.T, act func(t *testing.T, runDir, g2, d2 string, convened ...string)) (runDir, g string) {
	t.Helper()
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
	if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "restated"); err != nil {
		t.Fatalf("the statement on %s: %v\n%s", d2, err, out)
	}
	act(t, runDir, g2, d2, g)
	return runDir, g
}

// A REMAND AFTER THE AMEND IS JUDGED BY THE COUNT THE AMEND BEGAN (§III.B4, "Amend ends it"): with no
// exchange had since, it is no remand at impasse, and the plan owes it no exchange of its own.
func TestARemandAfterAnAmendIsCountedOffTheAmendsOwnExchanges(t *testing.T) {
	for _, c := range amendingActs {
		t.Run(c.name, func(t *testing.T) {
			runDir, g := amendEndsImpasse(t, c.act)
			registerBlue(t, runDir)
			out, err := propose(t, runDir, blueSeat, "regrade", g, "--severity", "high")
			if err != nil && strings.Contains(err.Error()+out, "changed after your sitting opened") {
				out, err = propose(t, runDir, blueSeat, "regrade", g, "--severity", "high")
			}
			if err != nil {
				t.Fatalf("%v\n%s", err, out)
			}
			d := docketNow(t, runDir, g, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, filedMotionID(t, out))
			conveneBench(t, runDir, g)
			if out, err := answerDocketing(t, runDir, d, "remand", "--direction", "one more exchange"); err != nil {
				t.Fatalf("the remand: %v\n%s", err, out)
			}
			plan, err := record.PlanDispatch(runtest.Open(t, runDir))
			if err != nil {
				t.Fatal(err)
			}
			for _, o := range plan.RemandOwed {
				if o.GapID == g {
					t.Errorf("the plan owes %s the exchange of a remand at impasse, counting the exchange before the amend", g)
				}
			}
		})
	}
}

// THE ROUND AFTER THE AMEND BEGINS AT IT, so the author's first answer, unaudited, is the exchange that
// brings the gap back to its limits: the lens audits it before the author sits again.
func TestTheAnswerAfterAnAmendIsTheLenssFirst(t *testing.T) {
	for _, engaged := range []bool{true, false} {
		for _, c := range amendingActs {
			t.Run(fmt.Sprintf("%s, engaged on it %t", c.name, engaged), func(t *testing.T) {
				runDir, g := amendEndsImpasse(t, c.act)
				gaps := []string{g}
				if !engaged {
					gaps = nil
				}
				if _, err := record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: "red-chair"},
					&recordpb.Dispatch{Pin: proto.Int64(1), SeatId: proto.String(blueSeat), GapIds: gaps}); err != nil {
					t.Fatal(err)
				}
				registerBlue(t, runDir)
				if out, err := run(t, "edit", "--run", runDir, "--seat-id", blueSeat, "--answers", g,
					"--quote", "The findings this run reports stand in this section.", "--new", "The findings this run reports stand in this section. They are measured.", "--reason", "measured"); err != nil {
					t.Fatalf("blue's answer: %v\n%s", err, out)
				}
				plan, err := record.PlanDispatch(runtest.Open(t, runDir))
				if err != nil {
					t.Fatal(err)
				}
				var on []string
				for _, p := range plan.Parties {
					if slices.Contains(p.GapIDs, g) {
						on = append(on, p.SeatID)
					}
				}
				if !slices.Equal(on, []string{lensSeat}) {
					t.Errorf("the plan engages %v on %s, want its lens alone: %q", on, g, plan.Why)
				}
			})
		}
	}
}

func freshImpasseAfter(t *testing.T, act func(t *testing.T, runDir, g2, d2 string, convened ...string)) {
	t.Helper()
	runDir, g := amendEndsImpasse(t, act)
	for i := range 2 {
		asSeat(t, runDir, "red-chair", "register")
		asSeat(t, runDir, "red-chair", "dispatch", "next", "--json")
		if ds, _ := docketingsOn(t, runDir, g); len(ds) != 1 {
			t.Fatalf("plan %d after the amend, before blue's sitting answers it, dockets %s again: %+v", i+1, g, ds)
		}
	}
	// Blue sits on the amended demand and answers nothing: one counted, stalled exchange, which the terms ask.
	exchangeOn(t, runDir, g)
	asSeat(t, runDir, "red-chair", "register")
	asSeat(t, runDir, "red-chair", "dispatch", "next", "--json")
	ds, _ := docketingsOn(t, runDir, g)
	if len(ds) != 2 {
		t.Fatalf("a fresh impasse on %s wrote %d docketings, want the second", g, len(ds))
	}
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
		t.Fatal(err)
	}
	if p.Road != nil || p.AuthorWord != nil {
		t.Errorf("the fresh docketing's positions read a closing stated before the amend: raiser %v, author %v", p.Road, p.AuthorWord)
	}
}

// A RAISER'S CLOSING STATES NO FIELD AND NO AXIS AN EARLIER RULING DECIDED, while its tombstone stands
// (§III.B4, "checked when stated as its application would be"): refused naming the docketing that decided
// it. Restating the decided bytes beside a field no ruling decided is admitted, and its application lands;
// and the gap's minter's next act on it ends the tombstone, and the hold on both with it.
func TestARaisersStatementOverturnsNoRuling(t *testing.T) {
	const third = "red-lens-dark-side"
	ruled := func(t *testing.T) (runDir, g, g3, d2 string) {
		runDir = seatRun(t)
		g = mintGap(t, runDir, "under", "spec_underspecification")
		g2 := aboutGapBy(t, runDir, otherLens, "g2", "spec_underspecification", g)
		g3 = aboutGapBy(t, runDir, third, "g3", "unsourced_claim", g)
		d2 = docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := closingOn(t, runDir, otherLens, g2, "--problem", "the ruled problem", "--severity", "high"); err != nil {
			t.Fatalf("the statement: %v\n%s", err, out)
		}
		conveneBench(t, runDir, g2)
		if out, err := answerDocketing(t, runDir, d2, "for-raiser", "--final"); err != nil {
			t.Fatalf("the ruling: %v\n%s", err, out)
		}
		return runDir, g, g3, d2
	}
	for _, c := range []struct {
		name  string
		state []string
	}{{"the problem", []string{"--problem", "another problem"}}, {"the severity", []string{"--severity", "low"}}} {
		t.Run(c.name+" is refused", func(t *testing.T) {
			runDir, _, g3, d2 := ruled(t)
			docketNow(t, runDir, g3, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			out, err := closingOn(t, runDir, third, g3, c.state...)
			heldRefusal(t, "a statement of "+c.name, out, err, d2, "--no-text")
		})
		t.Run(c.name+" lands after the minter's next act", func(t *testing.T) {
			runDir, g, g3, _ := ruled(t)
			asSeat(t, runDir, lensSeat, "register")
			if out, err := amendGap(t, runDir, lensSeat, g, "--acceptance-check", "A's own check", "--reason", "narrower"); err != nil {
				t.Fatalf("the minter's amend: %v\n%s", err, out)
			}
			docketNow(t, runDir, g3, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
			if out, err := closingOn(t, runDir, third, g3, c.state...); err != nil {
				t.Errorf("a statement of %s after the tombstone ended: %v\n%s", c.name, err, out)
			}
		})
	}
	t.Run("the ruled bytes beside undecided fields land", func(t *testing.T) {
		runDir, _, g3, _ := ruled(t)
		d3 := docketNow(t, runDir, g3, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
		if out, err := closingOn(t, runDir, third, g3, "--problem", "the ruled problem", "--acceptance-check", "a check that can fail",
			"--severity", "high", "--impact", "low"); err != nil {
			t.Fatalf("the statement: %v\n%s", err, out)
		}
		conveneBench(t, runDir, g3)
		if out, err := answerDocketing(t, runDir, d3, "for-raiser", "--final"); err != nil {
			t.Errorf("its application: %v\n%s", err, out)
		}
	})
}
