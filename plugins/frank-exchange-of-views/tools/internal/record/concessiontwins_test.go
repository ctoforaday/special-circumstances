package record

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// EVERY ACT THAT ENDS A DOCKETING OR A PROPOSAL UNRULED ENDS IT IN EVERY READER OF IT. The rule has
// five: the docketings fold (docketingsAt), the proposals' (proposalStates), the gap state's docketing
// and proposal, and the trigger that refuses a ruling of an ended docketing. Each is asked after each
// act, and after its near misses — written before the row, by a seat that is not the author, taking
// nothing, taking another gap's or another proposal's, a carry — none of which ends anything.
func TestEachConcessionEndsItsDocketingAndItsProposalInEveryReader(t *testing.T) {
	p := proto.String
	edit := func(g string, accepted bool) proto.Message {
		e := editAccepting(g)
		if !accepted {
			e.Accepted = nil
		}
		return e
	}
	retire := func(g string, accepted bool) proto.Message {
		r := &recordpb.Retire{Claim: p("c"), Reason: p("r"), Answers: p(g)}
		if accepted {
			r.Accepted = proto.Bool(true)
		}
		return r
	}
	regrade := func(g string, accepted bool) proto.Message {
		r := &recordpb.Regrade{GapId: p("U"), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: p("b"), Answers: p(g)}
		if accepted {
			r.Accepted = proto.Bool(true)
		}
		return r
	}
	amend := func(g string, accepted bool) proto.Message {
		a := &recordpb.Amend{GapId: p("U"), Problem: p("restated"), Basis: p("b"), Answers: p(g)}
		if accepted {
			a.Accepted = proto.Bool(true)
		}
		return a
	}
	takes := func(m string) proto.Message {
		return &recordpb.Regrade{GapId: p("G"), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: p("taken"), Accepts: p(m)}
	}
	closes := func(g, carried string) proto.Message {
		c := &recordpb.Close{GapId: p(g), ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum(), Prose: p("closed")}
		if carried != "" {
			c.CarriedFrom = p(carried)
		}
		return c
	}
	amends := func(g string) proto.Message {
		return &recordpb.Amend{GapId: p(g), Problem: p("narrowed"), Basis: p("b")}
	}
	impasse, movement, proposal := recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL
	const none = recordpb.DocketingCause_DOCKETING_CAUSE_UNSPECIFIED
	const blue, author = "blue-respond", evLens
	for _, c := range []struct {
		name   string
		cause  recordpb.DocketingCause // none: the proposal stands undocketed
		held   bool                    // the docketing holds proposal M
		onGap  bool                    // G is a gap about U, so evLens, U's minter, is G's author
		before bool                    // the act is written before the docketing and the proposal
		seat   string
		act    proto.Message
		ends   bool
	}{
		{"the raiser's close", impasse, false, false, false, evLens, closes("G", ""), true},
		{"the raiser's close, grade movement", movement, false, false, false, evLens, closes("G", ""), true},
		{"the raiser's close, a proposal", none, false, false, false, evLens, closes("G", ""), true},
		{"a carry close", impasse, false, false, false, evLens, closes("G", "G"), false},
		{"a carry close, a proposal", none, false, false, false, evLens, closes("G", "G"), false},
		{"a close before", impasse, false, false, true, evLens, closes("G", ""), false},
		{"a close before, a proposal", none, false, false, true, evLens, closes("G", ""), false},
		{"another gap's close", impasse, false, false, false, evLens, closes("H", ""), false},
		{"another gap's close, a proposal", none, false, false, false, evLens, closes("H", ""), false},
		{"the raiser takes the proposal", proposal, true, false, false, evLens, takes("M"), true},
		{"the raiser takes the proposal, undocketed", none, false, false, false, evLens, takes("M"), true},
		{"the raiser takes another proposal", proposal, true, false, false, evLens, takes("N"), false},
		{"the raiser takes another proposal, undocketed", none, false, false, false, evLens, takes("N"), false},
		{"the author's edit takes the statement", impasse, false, false, false, blue, edit("G", true), true},
		{"the author's edit, a held proposal", proposal, true, false, false, blue, edit("G", true), true},
		{"the author's edit, a proposal", none, false, false, false, blue, edit("G", true), true},
		{"the author's edit takes nothing", impasse, false, false, false, blue, edit("G", false), false},
		{"the author's edit takes nothing, a proposal", none, false, false, false, blue, edit("G", false), false},
		{"the author's edit takes another gap's", impasse, false, false, false, blue, edit("H", true), false},
		{"the author's edit takes another gap's, a proposal", none, false, false, false, blue, edit("H", true), false},
		{"another seat's edit", impasse, false, false, false, benchSeat, edit("G", true), false},
		{"another seat's edit, a proposal", none, false, false, false, benchSeat, edit("G", true), false},
		{"the author's edit before", impasse, false, false, true, blue, edit("G", true), false},
		{"the author's edit before, a proposal", none, false, false, true, blue, edit("G", true), false},
		{"the author's retire takes the statement", impasse, false, false, false, blue, retire("G", true), true},
		{"the author's retire, a proposal", none, false, false, false, blue, retire("G", true), true},
		{"the author's retire takes nothing", impasse, false, false, false, blue, retire("G", false), false},
		{"the author's retire takes nothing, a proposal", none, false, false, false, blue, retire("G", false), false},
		{"another seat's retire", impasse, false, false, false, benchSeat, retire("G", true), false},
		{"another seat's retire, a proposal", none, false, false, false, benchSeat, retire("G", true), false},
		{"the author's regrade takes the statement", impasse, false, true, false, author, regrade("G", true), true},
		{"the author's regrade, a proposal", none, false, true, false, author, regrade("G", true), true},
		{"the author's regrade takes nothing", impasse, false, true, false, author, regrade("G", false), false},
		{"the author's regrade takes nothing, a proposal", none, false, true, false, author, regrade("G", false), false},
		{"another seat's regrade", impasse, false, true, false, benchSeat, regrade("G", true), false},
		{"another seat's regrade, a proposal", none, false, true, false, benchSeat, regrade("G", true), false},
		{"the author's regrade before", impasse, false, true, true, author, regrade("G", true), false},
		{"the author's regrade before, a proposal", none, false, true, true, author, regrade("G", true), false},
		{"the author's amend takes the statement", impasse, false, true, false, author, amend("G", true), true},
		{"the author's amend, a proposal", none, false, true, false, author, amend("G", true), true},
		{"the author's amend takes nothing", impasse, false, true, false, author, amend("G", false), false},
		{"the author's amend takes nothing, a proposal", none, false, true, false, author, amend("G", false), false},
		{"another seat's amend of its subject", impasse, false, true, false, benchSeat, amend("G", true), false},
		{"another seat's amend of its subject, a proposal", none, false, true, false, benchSeat, amend("G", true), false},
		{"an amend of the gap", impasse, false, false, false, evLens, amends("G"), true},
		{"the bench's amend of the gap", impasse, false, false, false, benchSeat, amends("G"), true},
		{"an amend of the gap, a held proposal", proposal, true, false, false, evLens, amends("G"), true},
		{"an amend of the gap, a proposal", none, false, false, false, evLens, amends("G"), true},
		{"an amend of the gap, grade movement", movement, false, false, false, evLens, amends("G"), false},
		{"an amend of the gap before", impasse, false, false, true, evLens, amends("G"), false},
		{"an amend of the gap before, a proposal", none, false, false, true, evLens, amends("G"), false},
		{"another gap's amend", impasse, false, false, false, evLens, amends("H"), false},
		{"another gap's amend, a proposal", none, false, false, false, evLens, amends("H"), false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRawRecord(t)
			for _, g := range []string{"U", "H"} {
				r.mint(g)
			}
			r.propose("N", "H")
			if c.onGap {
				m := rawMint("G")
				m.AboutKind, m.AboutRef = recordpb.AboutKind_ABOUT_KIND_GAP.Enum(), p("U")
				r.must("red-lens-logic", m)
			} else {
				r.mint("G")
			}
			if c.before {
				r.must(c.seat, c.act)
			}
			proposes := c.held || c.cause == none
			if proposes {
				r.propose("M", "G")
			}
			if c.cause != none {
				m := ""
				if c.held {
					m = "M"
				}
				r.docket("K", "G", c.cause, m)
			}
			if !c.before {
				r.must(c.seat, c.act)
			}
			want := func(id string, there bool) string {
				if there && !c.ends {
					return id
				}
				return ""
			}
			wantK, wantM := want("K", c.cause != none), want("M", proposes)
			if got := r.standingOf("G"); got != strings.TrimSpace(wantK+" "+wantM) {
				t.Errorf("the gap state stands %q, want docketing %q and proposal %q", got, wantK, wantM)
			}
			evs, win, err := eventsAt(r.db)
			if err != nil {
				t.Fatal(err)
			}
			ids := win.IDs(evs)
			if k := standingDocketings(docketingsAt(evs, ids))["G"]; (k != nil) != (wantK != "") {
				t.Errorf("the docketings fold stands %+v, want %q", k, wantK)
			}
			if _, ended := proposalStates(evs, ids, win); ended["M"] != (proposes && c.ends) {
				t.Errorf("proposalStates reads M ended %v, want %v", ended["M"], proposes && c.ends)
			}
			if c.cause == none {
				return
			}
			m := ""
			if c.held {
				m = "M"
			}
			err = r.add(benchSeat, ruling("K", m, func(d *recordpb.DocketRuling) {
				if c.cause == movement {
					d.MovedGrades = recordpb.MovedGrades_MOVED_GRADES_KEPT.Enum()
					return
				}
				d.SidedWith, d.Disposition, d.Final = recordpb.SidedWith_SIDED_WITH_AUTHOR.Enum(), recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum(), proto.Bool(true)
			}))
			if refused := err != nil && strings.Contains(err.Error(), "none stands behind this ruling"); refused != c.ends || (err != nil && !refused) {
				t.Errorf("a ruling of K = %v, want refused %v", err, c.ends)
			}
		})
	}
}

// AN ACT ENDS WHAT STOOD BEFORE IT AND IS UNRULED: the taking of a proposal ends that proposal and no
// docketing written after it, in the fold and the gap state alike; and a docketing the bench ruled is
// ended by its ruling, whatever act follows.
func TestAConcessionEndsOnlyAnUnruledDocketingBeforeIt(t *testing.T) {
	r := newRawRecord(t)
	r.mint("G")
	r.propose("M", "G")
	r.must(evLens, &recordpb.Regrade{GapId: proto.String("G"), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: proto.String("taken"), Accepts: proto.String("M")})
	r.docket("K", "G", recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL, "M")
	if got := strings.Fields(r.standingOf("G")); len(got) != 1 || got[0] != "K" {
		t.Errorf("the gap state stands %v, want K alone: the taking precedes it, and M was taken", got)
	}
	fold := func() *Docketing {
		evs, win, err := eventsAt(r.db)
		if err != nil {
			t.Fatal(err)
		}
		return docketingsAt(evs, win.IDs(evs))[0]
	}
	if k := fold(); k.ended != 0 {
		t.Errorf("the fold reads K ended at %d by an act before its row", k.ended)
	}
	if err := r.add(evLens, &recordpb.Regrade{GapId: proto.String("G"), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: proto.String("b"), Accepts: proto.String("M9")}); err == nil {
		t.Error("an act taking a proposal no row filed was stored: a taking then precedes its filing")
	}
	r.must(benchSeat, ruling("K", "M", func(d *recordpb.DocketRuling) {
		d.SidedWith = recordpb.SidedWith_SIDED_WITH_RAISER.Enum()
	}))
	r.close("G", recordpb.Disposition_DISPOSITION_REPAIRED, "")
	if k := fold(); k.ended != 0 || k.ruled == 0 {
		t.Errorf("K reads ended at %d, ruled at %d after a close that followed its ruling; want ruled alone", k.ended, k.ruled)
	}
}
