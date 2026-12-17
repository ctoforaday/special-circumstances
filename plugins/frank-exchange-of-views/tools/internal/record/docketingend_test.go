package record

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// EVERY ACT THAT ENDS A DOCKETING UNRULED IS NAMED BY ITS KIND (Docketing.EndedBy), read off the act at
// the end place: a Close of its gap; the raiser's accept of the proposal it holds; the author's accept
// of the raiser's statement, by each act that carries one (a regrade, an edit, a retire, an amend of
// another gap); an amend of its gap; the author's accept of a statement on a gap about its gap, by its
// amend or its regrade; and the bench's for-raiser application on one, by the amend its ruling's
// transaction writes first or by the ruling. The minter's own amend answering a gap about its gap,
// accepting nothing, is an amend. G is blue's sentence; G2 is a gap about Z, so Z's minter is its
// author.
func TestEveryActThatEndsADocketingIsNamedByItsKind(t *testing.T) {
	p := proto.String
	yes := proto.Bool(true)
	impasse := recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE
	low := recordpb.Grade_GRADE_LOW.Enum()
	type act struct {
		seat string
		body proto.Message
	}
	for _, c := range []struct {
		name    string
		on      string // the docketing K's gap
		motion  bool   // K holds proposal M on G
		g2      bool   // G2 is docketed (K2) before the acts
		acts    []act
		by      DocketingEnd
		via     string
		benchK2 bool // the bench rules K2 for the raiser, repaired
	}{
		{"a close", "G", false, false, []act{{evLens, &recordpb.Close{GapId: p("G"), ClosureClass: recordpb.Disposition_DISPOSITION_REPAIRED.Enum(), Prose: p("closed")}}}, EndClose, "", false},
		{"the raiser's accept of the proposal", "G", true, false, []act{{evLens, &recordpb.Regrade{GapId: p("G"), Severity: low, Basis: p("taken"), Accepts: p("M")}}}, EndProposalAccepted, "", false},
		{"the author's accept by a regrade", "G", false, false, []act{{"blue-respond", &recordpb.Regrade{GapId: p("G"), Severity: low, Basis: p("taken"), Answers: p("G"), Accepted: yes}}}, EndStatementAccepted, "", false},
		{"the author's accept by an edit", "G", false, false, []act{{"blue-respond", &recordpb.BlueEdit{EditKey: p("E"), Answers: p("G"), Old: p("a"), New: p("b"), Accepted: yes}}}, EndStatementAccepted, "", false},
		{"the author's accept by a retire", "G", false, false, []act{{"blue-respond", &recordpb.Retire{Claim: p("C-00000001"), Reason: p("taken"), Answers: p("G"), Accepted: yes}}}, EndStatementAccepted, "", false},
		{"the author's accept by an amend of the gap its gap is about", "G2", false, false, []act{{evLens, &recordpb.Amend{GapId: p("Z"), Problem: p("restated"), Basis: p("taken"), Answers: p("G2"), Accepted: yes}}}, EndStatementAccepted, "", false},
		{"an amend", "G", false, false, []act{{evLens, &recordpb.Amend{GapId: p("G"), Problem: p("restated"), Basis: p("narrower")}}}, EndAmend, "", false},
		{"the minter's amend answering a gap about it, accepting nothing", "Z", false, false, []act{{evLens, &recordpb.Amend{GapId: p("Z"), Problem: p("restated"), Basis: p("narrower"), Answers: p("G2")}}}, EndAmend, "", false},
		{"the author's accept on a gap about it, by its amend", "Z", false, false, []act{{evLens, &recordpb.Amend{GapId: p("Z"), Problem: p("restated"), Basis: p("taken"), Answers: p("G2"), Accepted: yes}}}, EndAuthorTook, "G2", false},
		{"the author's accept on a gap about it, by its regrade", "Z", false, false, []act{{evLens, &recordpb.Regrade{GapId: p("Z"), Severity: low, Basis: p("taken"), Answers: p("G2"), Accepted: yes}}}, EndAuthorTook, "G2", false},
		{"the bench's application, by its amend", "Z", false, true, []act{{benchSeat, &recordpb.Amend{GapId: p("Z"), Problem: p("restated"), Basis: p("applied"), Answers: p("G2")}}}, EndBenchApplied, "G2", true},
		{"the bench's application, by its ruling", "Z", false, true, nil, EndBenchApplied, "G2", true},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := newRawRecord(t)
			r.mint("G")
			r.mint("Z")
			r.must("red-lens-logic", aboutGap("G2", "Z"))
			m := ""
			if c.motion {
				r.propose("M", "G")
				m = "M"
			}
			cause := impasse
			if c.motion {
				cause = recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL
			}
			r.docket("K", c.on, cause, m)
			if c.g2 {
				r.docket("K2", "G2", impasse, "")
			}
			for _, a := range c.acts {
				r.must(a.seat, a.body)
			}
			if c.benchK2 {
				r.must(benchSeat, ruling("K2", "", func(d *recordpb.DocketRuling) {
					d.SidedWith, d.Disposition, d.Final = recordpb.SidedWith_SIDED_WITH_RAISER.Enum(), recordpb.Disposition_DISPOSITION_REPAIRED.Enum(), proto.Bool(true)
				}))
			}
			evs, win, err := eventsAt(r.db)
			if err != nil {
				t.Fatal(err)
			}
			for _, d := range docketingsAt(evs, win.IDs(evs)) {
				if d.ID != "K" {
					continue
				}
				if by, via := d.EndedBy(); by != c.by || via != c.via || d.Standing() {
					t.Errorf("K ended by %v via %q (standing %v), want %v via %q", by, via, d.Standing(), c.by, c.via)
				}
				return
			}
			t.Fatal("no docketing K on the stream")
		})
	}
}
