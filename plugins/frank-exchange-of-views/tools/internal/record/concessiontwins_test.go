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

// THE BENCH'S FOR-RAISER APPLICATION ON A GAP ABOUT G ENDS WHAT STANDS ON G, WHATEVER ACTS IT WRITES
// (picked 2026-12-09): a ruling of K2, the docketing of G2 about G, for the raiser in the text side's
// cell — its word repaired — ends the docketing and the proposal standing on G in every reader, with
// no act of its own on G, as an amend of G does: a grade-movement docketing on G stands. Every other
// ruling on G2 ends nothing on G — for the author, its word repaired included, for the raiser against a regrade proposal (no
// word), a remand, a restore at grade movement — and neither does an application written before G's
// docketing, one on a gap about another gap, or a ruling for the raiser on a gap whose subject only
// spells G.
func TestTheBenchsApplicationOnAGapAboutItEndsWhatStandsOnIt(t *testing.T) {
	p := proto.String
	impasse, movement, proposal := recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL
	const none = recordpb.DocketingCause_DOCKETING_CAUSE_UNSPECIFIED
	raiser, author := recordpb.SidedWith_SIDED_WITH_RAISER, recordpb.SidedWith_SIDED_WITH_AUTHOR
	applies := func(d *recordpb.DocketRuling) {
		d.SidedWith, d.Disposition, d.Final = raiser.Enum(), recordpb.Disposition_DISPOSITION_REPAIRED.Enum(), proto.Bool(true)
	}
	for _, c := range []struct {
		name   string
		cause  recordpb.DocketingCause // on G; none: the proposal stands undocketed
		held   bool                    // G's docketing holds proposal M
		about  *recordpb.Mint          // G2's mint: about G, or not
		k2     recordpb.DocketingCause // G2's docketing's cause
		before bool                    // K2 is ruled before G's docketing and proposal
		answer func(*recordpb.DocketRuling)
		ends   bool
	}{
		{"the application", impasse, false, aboutGap("G2", "G"), impasse, false, applies, true},
		{"the application, a held proposal", proposal, true, aboutGap("G2", "G"), impasse, false, applies, true},
		{"the application, a proposal", none, false, aboutGap("G2", "G"), impasse, false, applies, true},
		{"the application, grade movement", movement, false, aboutGap("G2", "G"), impasse, false, applies, false},
		{"the application before", impasse, false, aboutGap("G2", "G"), impasse, true, applies, false},
		{"the application before, a proposal", none, false, aboutGap("G2", "G"), impasse, true, applies, false},
		{"an application on a gap about another gap", impasse, false, aboutGap("G2", "H"), impasse, false, applies, false},
		{"an application on a gap about another gap, a proposal", none, false, aboutGap("G2", "H"), impasse, false, applies, false},
		{"for the raiser on a subject that spells G", impasse, false, aboutSection("G2", "G"), impasse, false, applies, false},
		{"for the author", impasse, false, aboutGap("G2", "G"), impasse, false, func(d *recordpb.DocketRuling) {
			d.SidedWith, d.Disposition, d.Final = author.Enum(), recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum(), proto.Bool(true)
		}, false},
		{"for the author, its word repaired", impasse, false, aboutGap("G2", "G"), impasse, false, func(d *recordpb.DocketRuling) {
			d.SidedWith, d.Disposition, d.Final = author.Enum(), recordpb.Disposition_DISPOSITION_REPAIRED.Enum(), proto.Bool(true)
		}, false},
		{"for the author, a proposal", none, false, aboutGap("G2", "G"), impasse, false, func(d *recordpb.DocketRuling) {
			d.SidedWith, d.Disposition, d.Final = author.Enum(), recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum(), proto.Bool(true)
		}, false},
		{"for the raiser against a regrade proposal", impasse, false, aboutGap("G2", "G"), proposal, false, func(d *recordpb.DocketRuling) {
			d.SidedWith = raiser.Enum()
		}, false},
		{"a remand", impasse, false, aboutGap("G2", "G"), impasse, false, func(d *recordpb.DocketRuling) {
			d.Disposition, d.Direction = recordpb.Disposition_DISPOSITION_REMANDED.Enum(), p("one more exchange")
		}, false},
		{"a restore at grade movement", impasse, false, aboutGap("G2", "G"), movement, false, func(d *recordpb.DocketRuling) {
			d.MovedGrades = recordpb.MovedGrades_MOVED_GRADES_RESTORED.Enum()
		}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRawRecord(t)
			for _, g := range []string{"G", "H"} {
				r.mint(g)
			}
			r.must("red-lens-logic", c.about)
			k2m := ""
			if c.k2 == proposal {
				k2m = "N"
				r.must(evLens, &recordpb.Motion{MotionId: p(k2m), Basis: p("b"),
					Filing: &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: p("G2")}},
					Act:    &recordpb.Motion_Regrade{Regrade: &recordpb.Regrade{GapId: p("G2"), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: p("lower")}}})
			}
			r.docket("K2", "G2", c.k2, k2m)
			rule := func() { r.must(benchSeat, ruling("K2", k2m, c.answer)) }
			if c.before {
				rule()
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
				rule()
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
			for _, m := range motionsAt(evs, ids, win) {
				if m.ID == "M" && m.Standing() != (wantM != "") {
					t.Errorf("the motions fold reads M standing %v, want %v", m.Standing(), wantM != "")
				}
			}
			if c.cause == none {
				return
			}
			if stands, err := DocketingStands(r.db, "K"); err != nil || stands != (wantK != "") {
				t.Errorf("DocketingStands(K) = %v, %v; want %v", stands, err, wantK != "")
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
				d.SidedWith, d.Disposition, d.Final = author.Enum(), recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum(), proto.Bool(true)
			}))
			if refused := err != nil && strings.Contains(err.Error(), "none stands behind this ruling"); refused != c.ends || (err != nil && !refused) {
				t.Errorf("a ruling of K = %v, want refused %v", err, c.ends)
			}
		})
	}
}

// THE AUTHOR'S ACCEPT OF A STATEMENT ON A GAP ABOUT G ENDS WHAT STANDS ON G, WHATEVER IT WRITES (picked
// 2026-12-09, the end rule the bench's application shares): G's minter's regrade of G answering G2, a
// gap about G, with accepted ends the docketing and the proposal standing on G in every reader — a
// grades-only accept included — and so does its amend, which the accept writes first where it writes
// both, so the end is the amend's place. A grade-movement docketing on G stands. A regrade not accepted,
// accepted with no answer, another seat's, or written before G's docketing ends nothing. The end is read
// off the answered gap's mint, about the regraded gap, and never off either alone: a regrade of G
// answering H, a gap about the report, ends nothing, by H's author or by G's minter; nor one of G
// answering S, about a section headed G, or Y, about another gap Z; nor G's minter's regrade of Z
// answering G2, which is about G.
// Validate refuses each of these regrades; the twins agree on them as raw rows.
func TestTheAuthorsAcceptOfAGapAboutItEndsWhatStandsOnIt(t *testing.T) {
	p := proto.String
	impasse, movement, proposal := recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL
	const none = recordpb.DocketingCause_DOCKETING_CAUSE_UNSPECIFIED
	regrade := func(answers string, accepted bool) proto.Message {
		r := &recordpb.Regrade{GapId: p("G"), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: p("taken")}
		if answers != "" {
			r.Answers = p(answers)
		}
		if accepted {
			r.Accepted = proto.Bool(true)
		}
		return r
	}
	amend := &recordpb.Amend{GapId: p("G"), Problem: p("restated"), Basis: p("taken"), Answers: p("G2"), Accepted: proto.Bool(true)}
	regradeOf := func(gap, answers string) proto.Message {
		r := regrade(answers, true).(*recordpb.Regrade)
		r.GapId = p(gap)
		return r
	}
	type act struct {
		seat string
		body proto.Message
	}
	accept := []act{{evLens, regrade("G2", true)}}
	// THE ANSWERED GAP'S MINT PRECEDES EVERY ACT ANSWERING IT: Regrade.answers references mint.gap_id,
	// so the accept written before G2's mint is refused at the insert, and no record holds the row on
	// which concessions' aboutGap, filled while walking, and authorTookAtSQL's unordered join of the
	// answered gap's mint would part.
	t.Run("the accept before the mint it answers", func(t *testing.T) {
		r := newRawRecord(t)
		r.mint("G")
		r.docket("K", "G", impasse, "")
		if err := r.add(evLens, regrade("G2", true)); err == nil || !strings.Contains(err.Error(), "FOREIGN KEY") {
			t.Fatalf("G's minter's accept answering G2 before G2's mint: %v, want refused by the reference", err)
		}
	})
	for _, c := range []struct {
		name   string
		cause  recordpb.DocketingCause // on G; none: the proposal stands undocketed
		held   bool                    // G's docketing holds proposal M
		acts   []act
		before bool // the acts are written before G's docketing and proposal
		ends   bool
		amends bool // the end is an amend's place
	}{
		{"the accept, grades alone", impasse, false, accept, false, true, false},
		{"the accept, grades alone, a held proposal", proposal, true, accept, false, true, false},
		{"the accept, grades alone, a proposal", none, false, accept, false, true, false},
		{"the accept, grades alone, grade movement", movement, false, accept, false, false, false},
		{"the accept, wording alone", impasse, false, []act{{evLens, amend}}, false, true, true},
		{"the accept, wording and grades", impasse, false, []act{{evLens, amend}, {evLens, regrade("G2", true)}}, false, true, true},
		{"the accept before", impasse, false, accept, true, false, false},
		{"the accept before, a proposal", none, false, accept, true, false, false},
		{"a regrade answering, not accepted", impasse, false, []act{{evLens, regrade("G2", false)}}, false, false, false},
		{"a regrade answering, not accepted, a proposal", none, false, []act{{evLens, regrade("G2", false)}}, false, false, false},
		{"a regrade accepted, answering nothing", impasse, false, []act{{evLens, regrade("", true)}}, false, false, false},
		{"another seat's regrade accepted", impasse, false, []act{{benchSeat, regrade("G2", true)}}, false, false, false},
		{"another seat's regrade accepted, a proposal", none, false, []act{{benchSeat, regrade("G2", true)}}, false, false, false},
		{"a regrade answering a gap about the report, by its author", impasse, false, []act{{"blue-respond", regrade("H", true)}}, false, false, false},
		{"a regrade answering a gap about the report, by G's minter", impasse, false, []act{{evLens, regrade("H", true)}}, false, false, false},
		{"a regrade answering a gap about another gap, by G's minter", impasse, false, []act{{evLens, regrade("Y", true)}}, false, false, false},
		{"a regrade answering a gap about a section headed G, by G's minter", impasse, false, []act{{evLens, regrade("S", true)}}, false, false, false},
		{"G's minter's regrade of another gap answering G2", impasse, false, []act{{evLens, regradeOf("Z", "G2")}}, false, false, false},
		{"G's minter's regrade of another gap answering G2, a proposal", none, false, []act{{evLens, regradeOf("Z", "G2")}}, false, false, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRawRecord(t)
			r.mint("G")
			r.mint("H")
			r.mint("Z")
			r.must("red-lens-logic", aboutGap("G2", "G"))
			r.must("red-lens-logic", aboutSection("S", "G"))
			r.must("red-lens-logic", aboutGap("Y", "Z"))
			write := func() {
				for _, a := range c.acts {
					r.must(a.seat, a.body)
				}
			}
			if c.before {
				write()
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
				write()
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
			for _, m := range motionsAt(evs, ids, win) {
				if m.ID == "M" && m.Standing() != (wantM != "") {
					t.Errorf("the motions fold reads M standing %v, want %v", m.Standing(), wantM != "")
				}
			}
			if c.cause == none {
				return
			}
			// THE END IS THE AMEND'S PLACE where the accept writes one, so the readers that floor at an
			// amend (amendEndPlaces) restart G's count there; a grades-only end restarts nothing.
			if got := len(amendEndPlaces(evs, ids)["G"]); got != map[bool]int{true: 1, false: 0}[c.amends] {
				t.Errorf("amendEndPlaces holds %d places on G, want %v", got, c.amends)
			}
			if stands, err := DocketingStands(r.db, "K"); err != nil || stands != (wantK != "") {
				t.Errorf("DocketingStands(K) = %v, %v; want %v", stands, err, wantK != "")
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

// aboutGap is gap's mint about the gap on.
func aboutGap(gap, on string) *recordpb.Mint {
	m := rawMint(gap)
	m.AboutKind, m.AboutRef = recordpb.AboutKind_ABOUT_KIND_GAP.Enum(), proto.String(on)
	return m
}

// aboutSection is gap's mint about the section headed heading.
func aboutSection(gap, heading string) *recordpb.Mint {
	m := rawMint(gap)
	m.AboutKind, m.AboutRef = recordpb.AboutKind_ABOUT_KIND_SECTION.Enum(), proto.String(heading)
	return m
}
