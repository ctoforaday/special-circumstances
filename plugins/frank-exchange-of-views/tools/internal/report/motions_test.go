package report

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"google.golang.org/protobuf/proto"
)

// AN UNRULED MOTION IS SAID, not omitted. A filing with no answer means the sitting did not
// happen, and silence there reads identically to a run that never asked.
func TestAnUnruledMotionIsReported(t *testing.T) {
	b := famOf(t, []*record.Event{
		recordtest.Event(t, "blue-respond", &recordpb.Motion{
			MotionId: proto.String("M1"),
			Basis:    proto.String("the demand would bury a hazard"),
			Filing: &recordpb.Motion_Petition{Petition: &recordpb.PetitionMotion{
				Class: recordtest.P(recordpb.PetitionClass_PETITION_CLASS_SAFETY),
			}},
		}),
	})
	out := motions(b)
	if !strings.Contains(out, "NOT RULED") || !strings.Contains(out, "1 question(s) received no ruling") {
		t.Errorf("an unanswered motion must be named, both on its row and in the tally:\n%s", out)
	}
}

// THE BENCH'S RULING ON THE CHAIR'S POSITION ON A WITHHELD PASS is one row with the position, and an
// upheld ruling's row names the work and the direction it owes.
func TestAPositionRulingRendersTheWorkItNames(t *testing.T) {
	p := record.Plan{PassPermitted: true, Parties: []record.Party{}, Docket: []string{}, RemandOwed: []record.RemandOwed{}, Exchanges: []record.ExchangeCount{}, Why: []string{}, StaleAreas: []record.StaleArea{}, Blockers: []record.PlanBlocker{}}
	for _, c := range []struct {
		name string
		h    *recordpb.PositionHearing
		want []string
	}{
		{"upheld on a lens", &recordpb.PositionHearing{Ruling: recordpb.PositionRuling_POSITION_RULING_UPHELD.Enum(), Lens: proto.String("red-lens-r1-logic"), Direction: proto.String("check the inference in §2")},
			[]string{"ruled upheld", "work named: lens red-lens-r1-logic — check the inference in §2"}},
		{"upheld on gaps", &recordpb.PositionHearing{Ruling: recordpb.PositionRuling_POSITION_RULING_UPHELD.Enum(), GapIds: []string{"G-00000001", "G-00000002"}, Direction: proto.String("source the figure")},
			[]string{"ruled upheld", "work named: gaps G-00000001, G-00000002, each sent back for one more exchange — source the figure"}},
		{"overruled", &recordpb.PositionHearing{Ruling: recordpb.PositionRuling_POSITION_RULING_OVERRULED.Enum()},
			[]string{"ruled overruled"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			// The gaps an upheld ruling names are gaps the record holds: its list references mint.gap_id.
			b := famOf(t, []*record.Event{
				mintT(t, "red-lens-r1-logic", "G-00000001"),
				mintT(t, "red-lens-r1-logic", "G-00000002"),
				recordtest.Event(t, "red-chair", &recordpb.Plan{Printed: proto.String(p.WithKey().Printed())}),
				recordtest.Event(t, "red-chair", &recordpb.Position{PositionId: proto.String("A-0000000c"), Text: proto.String("the PASS is withheld")}),
				recordtest.Event(t, "judge", &recordpb.MotionRule{MotionId: proto.String("A-0000000c"), Opinion: proto.String("the bench's reasoning"),
					Ruling: &recordpb.MotionRule_Position{Position: c.h}}),
			})
			out := motions(b)
			for _, w := range append(c.want, "A-0000000c** · the chair's position on a PASS it withheld", "asked: the PASS is withheld", "the bench's reasoning") {
				if !strings.Contains(out, w) {
					t.Errorf("the motions section lacks %q:\n%s", w, out)
				}
			}
			if c.h.GetRuling() == recordpb.PositionRuling_POSITION_RULING_OVERRULED && strings.Contains(out, "work named") {
				t.Errorf("an overruled position names no work:\n%s", out)
			}
		})
	}
}

// A POSITION'S CLASS IS ON ITS ROW, with the material default that binds the hearing: the bench
// reads there that a position over narration of the run is upheld, never overruled (gblock,
// 2026-11-05).
func TestAPositionsClassRendersOnItsRow(t *testing.T) {
	p := record.Plan{PassPermitted: true, Parties: []record.Party{}, Docket: []string{}, RemandOwed: []record.RemandOwed{}, Exchanges: []record.ExchangeCount{}, Why: []string{}, StaleAreas: []record.StaleArea{}, Blockers: []record.PlanBlocker{}}
	b := famOf(t, []*record.Event{
		recordtest.Event(t, "red-chair", &recordpb.Plan{Printed: proto.String(p.WithKey().Printed())}),
		recordtest.Event(t, "red-chair", &recordpb.Position{PositionId: proto.String("A-0000000c"), Text: proto.String("two sentences narrate the run"),
			Class: recordpb.GapClass_GAP_CLASS_REPORT_VOICE.Enum()}),
	})
	if out := motions(b); !strings.Contains(out, "A-0000000c** · the chair's position on a PASS it withheld, over a defect of class report_voice (material: always)") {
		t.Errorf("the position's row does not name its class and materiality:\n%s", out)
	}
}

// A WRITER WITH NO SITTING IS NAMED WITHOUT ONE. The harness files the docket motion migrate
// translates from a bench opinion and sits in no sitting, so its row names it bare; a seat's row
// keeps its sitting.
func TestAFilerWithNoSittingIsNamedWithoutANumber(t *testing.T) {
	var unruled int
	row := motionRow(&record.Motion{ID: "M1", Subject: "docket", GapID: "G1", Filer: record.HarnessSeat,
		Ruling: "repaired", RulingBy: "judge", RulingSitting: 2}, &unruled)
	if !strings.Contains(row, "filed by "+record.HarnessSeat+"\n") || strings.Contains(row, "#0") {
		t.Errorf("the harness's filing is named with a sitting number:\n%s", row)
	}
	if !strings.Contains(row, "by judge #2") {
		t.Errorf("the bench's ruling lost its sitting:\n%s", row)
	}
}

// A DOCKETING AN ACT ENDED UNRULED NAMES THAT ACT, read off the record at its end: the close of its
// gap, the author's accept of the raiser's statement,
// an amend of its gap, the bench's for-raiser application on a gap about its gap (its amend, or its
// ruling where it writes none), or the author's accept on one (its amend, or its regrade). The raiser's
// accept of a proposal ends the docketing holding it, which is answered on the proposal's row.
func TestADocketingEndedUnruledNamesTheActThatEndedIt(t *testing.T) {
	p := proto.String
	const g, g2, d, d2 = "G-00000001", "G-00000002", "D-00000001", "D-00000002"
	docket := func(id, gap string) *record.Event {
		return recordtest.Event(t, "red-chair", &recordpb.Docketing{DocketingId: p(id), GapId: p(gap),
			Cause: recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE.Enum(), Basis: p("before the bench")})
	}
	about := recordtest.Event(t, "red-lens-voice", &recordpb.Mint{AboutKind: recordpb.AboutKind_ABOUT_KIND_GAP.Enum(), AboutRef: p(g), GapId: p(g2),
		Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), Problem: p("p"), AcceptanceCheck: p("c"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT),
		Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM)})
	low := recordpb.Grade_GRADE_LOW.Enum()
	forRaiser := recordtest.Event(t, "judge", &recordpb.MotionRule{Opinion: p("the raiser's text stands"),
		Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{DocketingId: p(d2), SidedWith: recordpb.SidedWith_SIDED_WITH_RAISER.Enum(),
			Disposition: recordtest.P(recordpb.Disposition_DISPOSITION_REPAIRED), Final: proto.Bool(true), Principle: p("correctness"), Tension: p("cost"),
			ReviewFlag: p("false"), Settled: p("settled")}}})
	for _, c := range []struct {
		name string
		evs  []*record.Event
		want string
	}{
		{"the close", []*record.Event{docket(d, g), closeT(t, "red-lens-logic", g)}, "the close of gap " + g},
		{"the author's accept of the raiser's statement", []*record.Event{docket(d, g),
			recordtest.Event(t, "blue-respond", &recordpb.Retire{Claim: p("C-00000001"), Reason: p("taken"), Answers: p(g), Accepted: proto.Bool(true)})},
			"the author's accept of the raiser's statement on gap " + g},
		{"an amend", []*record.Event{docket(d, g),
			recordtest.Event(t, "red-lens-logic", &recordpb.Amend{GapId: p(g), Problem: p("restated"), Basis: p("narrower")})},
			"an amend of gap " + g},
		{"the bench's application, by its amend", []*record.Event{about, docket(d, g), docket(d2, g2),
			recordtest.Event(t, "judge", &recordpb.Amend{GapId: p(g), Problem: p("restated"), Basis: p("the raiser's text stands"), Answers: p(g2)}), forRaiser},
			"the bench's for-raiser application of the statement on " + g2 + ", a gap about " + g},
		{"the bench's application, by its ruling", []*record.Event{about, docket(d, g), docket(d2, g2), forRaiser},
			"the bench's for-raiser application of the statement on " + g2 + ", a gap about " + g},
		{"the author's accept on a gap about it, by its amend", []*record.Event{about, docket(d, g),
			recordtest.Event(t, "red-lens-logic", &recordpb.Amend{GapId: p(g), Problem: p("restated"), Basis: p("taken"), Answers: p(g2), Accepted: proto.Bool(true)})},
			"the author's accept of the statement on " + g2 + ", a gap about " + g},
		{"the author's accept on a gap about it, by its regrade", []*record.Event{about, docket(d, g),
			recordtest.Event(t, "red-lens-logic", &recordpb.Regrade{GapId: p(g), Severity: low, Basis: p("taken"), Answers: p(g2), Accepted: proto.Bool(true)})},
			"the author's accept of the statement on " + g2 + ", a gap about " + g},
	} {
		t.Run(c.name, func(t *testing.T) {
			out := motions(famOf(t, append([]*record.Event{mintT(t, "red-lens-logic", g)}, c.evs...)))
			want := "**" + d + "** · docketing " + g + " · cause "
			i := strings.Index(out, want)
			if i < 0 {
				t.Fatalf("no row for %s:\n%s", d, out)
			}
			row := out[i:]
			if k := strings.Index(row[1:], "\n- "); k >= 0 {
				row = row[:k+1]
			}
			if line := "ended unruled: " + c.want + ", written after it and before the bench ruled, ended it."; !strings.Contains(row, line) || strings.Contains(row, "NOT RULED") {
				t.Errorf("the row lacks %q:\n%s", line, row)
			}
		})
	}
}
