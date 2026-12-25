package fuzz

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// plantA minted G1 and plantB G2 about G1 in every planted stream, so G1's author is blue and G2's plantA.
const (
	plantA = "red-lens-evidence"
	plantB = "red-lens-logic"
)

// plant is one event of a planted stream, at epoch at.
type plant struct {
	seat string
	body proto.Message
	at   int
}

// plantedParty is partyStream over base, then the planted events: G1 by plantA on a sentence, G2 by plantB
// about G1.
func plantedParty(t *testing.T, limit int, changes gapActs, ps ...plant) map[string]int {
	t.Helper()
	s := proto.String
	ps = append([]plant{
		{plantA, &recordpb.Mint{GapId: s("G1"), Location: s("a sentence"), Severity: recordpb.Grade_GRADE_HIGH.Enum()}, 1},
		{plantB, &recordpb.Mint{GapId: s("G2"), AboutKind: recordpb.AboutKind_ABOUT_KIND_GAP.Enum(), AboutRef: s("G1")}, 1},
	}, ps...)
	epoch := map[*record.Event]int{}
	var evs []*record.Event
	for _, p := range ps {
		e := &record.Event{SeatId: s(p.seat)}
		if _, err := recordpb.SetBody(e, p.body); err != nil {
			t.Fatal(err)
		}
		evs, epoch[e] = append(evs, e), p.at
	}
	if changes == nil {
		changes = gapActs{}
	}
	acts, _, _ := actsOnGaps(evs, nil)
	return partyStream(evs, partyRun{limit: limit, epoch: func(e *record.Event) int { return epoch[e] }, acts: acts, changes: changes})
}

func plantDocketing(id, gap string, c recordpb.DocketingCause, motion string) proto.Message {
	d := &recordpb.Docketing{DocketingId: proto.String(id), GapId: proto.String(gap), Cause: c.Enum()}
	if motion != "" {
		d.MotionId = proto.String(motion)
	}
	return d
}

func plantMotion(id, gap string, axes ...recordpb.Grade) proto.Message {
	m := &recordpb.Motion{MotionId: proto.String(id), Filing: &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String(gap)}}}
	if len(axes) == 0 {
		m.Act = &recordpb.Motion_Close{Close: &recordpb.Close{}}
		return m
	}
	m.Act = &recordpb.Motion_Regrade{Regrade: &recordpb.Regrade{Severity: axes[0].Enum()}}
	return m
}

func plantRuling(docketing, motion string, side recordpb.SidedWith, disposition recordpb.Disposition) proto.Message {
	d := &recordpb.DocketRuling{DocketingId: proto.String(docketing)}
	if side != 0 {
		d.SidedWith = side.Enum()
	}
	if disposition != 0 {
		d.Disposition = disposition.Enum()
	}
	r := &recordpb.MotionRule{Ruling: &recordpb.MotionRule_Docket{Docket: d}}
	if motion != "" {
		r.MotionId = proto.String(motion)
	}
	return r
}

// EACH PARTY ORACLE COUNTS ITS PLANTED DEFECT AND NOT ITS CLEAN TWIN: one stream that commits the defect,
// and the same shape that does not. An oracle of partyOracles with no row here fails the test.
func TestThePartyOraclesCountAPlantedDefect(t *testing.T) {
	s := proto.String
	const (
		impasse   = recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE
		proposal  = recordpb.DocketingCause_DOCKETING_CAUSE_PROPOSAL
		raiser    = recordpb.SidedWith_SIDED_WITH_RAISER
		author    = recordpb.SidedWith_SIDED_WITH_AUTHOR
		remand    = recordpb.Disposition_DISPOSITION_REMANDED
		low, med  = recordpb.Grade_GRADE_LOW, recordpb.Grade_GRADE_MEDIUM
		high      = recordpb.Grade_GRADE_HIGH
		ruledKind = recordpb.TombstoneKind_TOMBSTONE_KIND_RULING
		estop     = recordpb.TombstoneKind_TOMBSTONE_KIND_ESTOPPEL
	)
	d1 := plant{"red-chair", plantDocketing("D1", "G1", impasse, ""), 1}
	d2 := plant{"red-chair", plantDocketing("D2", "G2", impasse, ""), 1}
	rule := func(d string, side recordpb.SidedWith) plant { return plant{"judge", plantRuling(d, "", side, 0), 1} }
	closes := plant{plantA, &recordpb.Close{GapId: s("G1")}, 1}
	amendAccept := plant{plantA, &recordpb.Amend{GapId: s("G1"), Problem: s("p"), Answers: s("G2"), Accepted: proto.Bool(true)}, 1}
	stated := plant{plantA, &recordpb.Closing{GapId: s("G1"), Location: s("a"), FixNew: s("b")}, 1}
	edit := func(seat, answers, text string) plant {
		return plant{seat, &recordpb.BlueEdit{Answers: s(answers), Old: s("x"), New: s(text)}, 1}
	}
	stone := func(gap string, k recordpb.TombstoneKind, d string, ends bool) plant {
		b := &recordpb.Tombstone{GapId: s(gap), Kind: k.Enum()}
		if d != "" {
			b.DocketingId = s(d)
		}
		if ends {
			b.Ends = proto.Bool(true)
		}
		return plant{"judge", b, 1}
	}
	regrade := func(seat, gap, answers string, g recordpb.Grade) plant {
		r := &recordpb.Regrade{GapId: s(gap), Severity: g.Enum()}
		if answers != "" {
			r.Answers = s(answers)
		}
		return plant{seat, r, 1}
	}
	amend := func(seat, answers, problem string) plant {
		a := &recordpb.Amend{GapId: s("G1"), Problem: s(problem)}
		if answers != "" {
			a.Answers = s(answers)
		}
		return plant{seat, a, 1}
	}
	closing := func(c *recordpb.Closing) plant { c.GapId = s("G2"); return plant{plantB, c, 1} }
	const long = "a passage the raiser prescribed that the author applied word for word"
	plan := func(p record.Plan) plant {
		return plant{"red-chair", &recordpb.Plan{Printed: s(string(printedPlan(t, p)))}, 1}
	}
	engagedA := record.Plan{Epoch: 2, Parties: []record.Party{{SeatID: plantA, GapIDs: []string{"G1"}}}}
	owed := engagedA
	owed.RemandOwed = []record.RemandOwed{{GapID: "G1", Direction: "more"}}
	blueRow := func(seat string, at int, gaps ...string) plant {
		return plant{seat, &recordpb.Dispatch{SeatId: s("blue-respond"), GapIds: gaps}, at}
	}
	late := plant{plantA, &recordpb.Mint{GapId: s("G3"), Location: s("z")}, 4}
	blueWorks := plant{"blue-respond", &recordpb.Log{}, 4}
	works := func(b proto.Message, at int) plant { return plant{"blue-respond", b, at} }
	ends := plant{"harness", &recordpb.Outcome{}, 1}
	wording := closing(&recordpb.Closing{Problem: s("p")})
	takes := func(seat string, accepted bool) plant {
		return plant{seat, &recordpb.Regrade{GapId: s("G1"), Severity: low.Enum(), Answers: s("G2"), Accepted: proto.Bool(accepted)}, 1}
	}
	moved := plant{"red-chair", plantDocketing("D1", "G1", recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, ""), 1}
	held := plant{"red-chair", plantDocketing("D2", "G2", proposal, "M"), 1}
	third, d3 := plant{plantA, &recordpb.Mint{GapId: s("G3"), Location: s("z")}, 1}, plant{"red-chair", plantDocketing("D3", "G3", impasse, ""), 1}
	planted := map[string]bool{}
	for i, c := range []struct {
		oracle        string
		limit         int
		changes       gapActs
		defect, clean []plant
	}{
		{"docketing_without_landing_answer", 0, nil,
			[]plant{d1, {"harness", &recordpb.Outcome{}, 1}},
			[]plant{d1, rule("D1", author), {"harness", &recordpb.Outcome{}, 1}}},
		// A STATEMENT ON G2 TAKEN ENDS WHAT STANDS ON G1, G2's subject, though the ruling writes no act on G1
		// (seed 29): a ruling for the author takes none, and grade movement on G1 stands.
		{"docketing_without_landing_answer", 0, nil,
			[]plant{d2, d1, wording, rule("D2", author), ends},
			[]plant{d2, d1, wording, rule("D2", raiser), ends}},
		{"docketing_without_landing_answer", 0, nil,
			[]plant{d2, moved, wording, rule("D2", raiser), ends},
			[]plant{d2, d1, wording, rule("D2", raiser), ends}},
		// The raiser's side of a held regrade is its gap's grades as they stand, and applies nothing.
		{"docketing_without_landing_answer", 0, nil,
			[]plant{{plantA, plantMotion("M", "G2", low), 1}, held, d1, rule("D2", raiser), ends},
			[]plant{{plantA, plantMotion("M", "G2"), 1}, held, d1, rule("D2", raiser), ends}},
		{"docketing_without_landing_answer", 0, nil, // the author's accept, by a regrade alone
			[]plant{d2, d1, takes(plantA, false), rule("D2", author), ends},
			[]plant{d2, d1, takes(plantA, true), ends}},
		{"docketing_without_landing_answer", 0, nil, // and by no seat but G1's minter
			[]plant{d2, d1, takes("red-lens-voice", true), ends},
			[]plant{d2, d1, takes(plantA, true), ends}},
		{"statement_applied_no_lens_after", 0, nil,
			[]plant{d1, stated, {"judge", &recordpb.Register{Occasion: recordpb.Occasion_OCCASION_TERMINAL.Enum()}, 1}, edit("judge", "G1", "b"), rule("D1", raiser)},
			[]plant{d1, stated, {"judge", &recordpb.Register{Occasion: recordpb.Occasion_OCCASION_DOCKET.Enum()}, 1}, edit("judge", "G1", "b"), rule("D1", raiser)}},
		{"statement_applied_no_lens_after", 3, nil,
			[]plant{d1, stated, edit("judge", "G1", "b"), plant{"judge", plantRuling("D1", "", raiser, 0), 2}},
			[]plant{d1, stated, edit("judge", "G1", "b"), plant{"judge", plantRuling("D1", "", raiser, 0), 1}}},
		{"turn_counted_as_answer", 0, gapActs{"G1": {{"blue-respond", 5}}},
			[]plant{d1, {"judge", plantRuling("D1", "", 0, remand), 1}, {"judge", &recordpb.Log{}, 1}, edit("blue-respond", "", "y"), plan(owed)},
			[]plant{d1, {"judge", plantRuling("D1", "", 0, remand), 1}, {"judge", &recordpb.Log{}, 1}, edit("blue-respond", "G1", "y"), plan(owed)}},
		{"non_author_filed", 0, nil, []plant{{plantA, plantMotion("M", "G1"), 1}}, []plant{{"blue-respond", plantMotion("M", "G1"), 1}}},
		{"non_author_filed", 0, nil, []plant{{"blue-respond", plantMotion("M", "G2"), 1}}, []plant{{plantA, plantMotion("M", "G2"), 1}}},
		{"accept_written_as_ruling", 0, nil,
			[]plant{{"blue-respond", plantMotion("M", "G1"), 1}, {plantA, plantRuling("", "M", author, 0), 1}},
			[]plant{{"blue-respond", plantMotion("M", "G1"), 1}, {plantA, &recordpb.Close{GapId: s("G1"), Accepts: s("M")}, 1}}},
		{"side_stated_nothing", 0, nil, []plant{d1, rule("D1", raiser)}, []plant{d1, stated, rule("D1", raiser)}},
		{"side_stated_nothing", 0, nil,
			[]plant{d1, {plantA, &recordpb.Closing{GapId: s("G1"), NoText: proto.Bool(true)}, 1}, rule("D1", raiser)},
			[]plant{{"blue-respond", plantMotion("M", "G1", low), 1}, {"red-chair", plantDocketing("D1", "G1", proposal, "M"), 1}, rule("D1", raiser)}},
		{"side_stated_nothing", 0, nil, // a closing in the proposal's window
			[]plant{{"blue-respond", plantMotion("M", "G1"), 1}, {"red-chair", plantDocketing("D1", "G1", proposal, "M"), 1}, rule("D1", raiser)},
			[]plant{{"blue-respond", plantMotion("M", "G1"), 1}, stated, {"red-chair", plantDocketing("D1", "G1", proposal, "M"), 1}, rule("D1", raiser)}},
		{"bench_grade_of_its_own", 0, nil,
			[]plant{d2, closing(&recordpb.Closing{Severity: low.Enum()}), regrade("judge", "G1", "G2", med), rule("D2", raiser)},
			[]plant{d2, closing(&recordpb.Closing{Severity: low.Enum()}), regrade("judge", "G1", "G2", low), rule("D2", raiser)}},
		{"bench_grade_of_its_own", 0, nil,
			[]plant{{"blue-respond", plantMotion("M", "G1", low), 1}, {"red-chair", plantDocketing("D1", "G1", proposal, "M"), 1}, regrade("judge", "G1", "", med), rule("D1", author)},
			[]plant{{"blue-respond", plantMotion("M", "G1", low), 1}, {"red-chair", plantDocketing("D1", "G1", proposal, "M"), 1}, regrade("judge", "G1", "", low), rule("D1", author)}},
		{"ruled_off_the_docket_first", 0, nil, []plant{d1, d2, rule("D2", author)}, []plant{d1, d2, rule("D1", author), rule("D2", author)}},
		{"ruled_off_the_docket_first", 0, nil, // D1 ended by the application of the statement on G2 (seed 29)
			[]plant{third, d2, d1, d3, wording, rule("D2", author), rule("D3", author)},
			[]plant{third, d2, d1, d3, wording, rule("D2", raiser), rule("D3", author)}},
		{"estopped_landed", 0, nil,
			[]plant{edit("blue-respond", "G1", long), stone("G1", estop, "", false), {plantA, &recordpb.Mint{GapId: s("G3"), Location: s(long)}, 1}},
			[]plant{edit("blue-respond", "G1", long), stone("G1", estop, "", false), {plantB, &recordpb.Mint{GapId: s("G3"), Location: s(long)}, 1}}},
		{"estopped_landed", 0, nil,
			[]plant{d1, rule("D1", author), stone("G1", ruledKind, "D1", false), {"blue-respond", plantMotion("M", "G1"), 1}},
			[]plant{d1, rule("D1", author), stone("G1", ruledKind, "D1", false), stone("G1", ruledKind, "", true), {"blue-respond", plantMotion("M", "G1"), 1}}},
		{"ruling_overturned", 0, nil, // grades
			[]plant{d2, closing(&recordpb.Closing{Severity: low.Enum()}), regrade("judge", "G1", "G2", low), rule("D2", raiser), stone("G2", ruledKind, "D2", false), regrade("judge", "G1", "", med)},
			[]plant{d2, closing(&recordpb.Closing{Severity: low.Enum()}), regrade("judge", "G1", "G2", low), rule("D2", raiser), stone("G2", ruledKind, "D2", false), stone("G2", ruledKind, "", true), regrade("judge", "G1", "", med)}},
		{"ruling_overturned", 0, nil, // the author's losing regrade
			[]plant{{"blue-respond", plantMotion("M", "G1", low), 1}, {"red-chair", plantDocketing("D1", "G1", proposal, "M"), 1}, rule("D1", raiser), regrade(plantA, "G1", "", med)},
			[]plant{{"blue-respond", plantMotion("M", "G1", low), 1}, {"red-chair", plantDocketing("D1", "G1", proposal, "M"), 1}, rule("D1", raiser), regrade(plantA, "G1", "", high)}},
		{"ruling_overturned", 0, nil, // wording
			[]plant{d2, amend("judge", "G2", "p1"), rule("D2", raiser), amend("judge", "G3", "p2")},
			[]plant{d2, amend("judge", "G2", "p1"), rule("D2", raiser), amend("judge", "G3", "p1")}},
		{"answer_counted_across_amend", 0, nil,
			[]plant{edit("blue-respond", "G1", "y"), amend(plantA, "", "p"), plan(engagedA)},
			[]plant{amend(plantA, "", "p"), edit("blue-respond", "G1", "y"), plan(engagedA)}},
		{"ruled_after_concession", 0, nil, []plant{d1, closes, rule("D1", author)}, []plant{d1, rule("D1", author), closes}},
		{"proposal_standing_after_concession", 0, nil,
			[]plant{{"blue-respond", plantMotion("M", "G1"), 1}, {"blue-respond", &recordpb.BlueEdit{Answers: s("G1"), Accepted: proto.Bool(true)}, 1}, {"red-chair", plantDocketing("D1", "G1", proposal, "M"), 1}},
			[]plant{{"blue-respond", plantMotion("M", "G1"), 1}, {"blue-respond", &recordpb.BlueEdit{Answers: s("G1")}, 1}, {"red-chair", plantDocketing("D1", "G1", proposal, "M"), 1}}},
		{"proposal_standing_after_concession", 0, nil,
			[]plant{{"blue-respond", plantMotion("M", "G1"), 1}, {"blue-respond", &recordpb.BlueEdit{Answers: s("G1"), Accepted: proto.Bool(true)}, 1}, {plantA, &recordpb.Close{GapId: s("G1"), Accepts: s("M")}, 1}},
			[]plant{{"blue-respond", plantMotion("M", "G1"), 1}, {plantA, &recordpb.Close{GapId: s("G1"), Accepts: s("M")}, 1}}},
		{"concession_placed_ruling_tombstone", 0, nil,
			[]plant{d1, closes, stone("G1", ruledKind, "D1", false)},
			[]plant{d1, rule("D1", author), stone("G1", ruledKind, "D1", false)}},
		{"ruled_after_amend_end", 0, nil, []plant{d1, amendAccept, rule("D1", author)}, []plant{d1, amend(plantA, "", "p"), rule("D1", author)}},
		// An amend ends no grade-movement docketing, whose question is the grades, so its ruling stands.
		{"ruled_after_amend_end", 0, nil, []plant{d1, amendAccept, rule("D1", author)},
			[]plant{{"red-chair", plantDocketing("D1", "G1", recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT, ""), 1}, amendAccept, rule("D1", author)}},
		{"ruled_after_amend_end", 0, nil,
			[]plant{d2, d1, wording, rule("D2", raiser), rule("D1", author)},
			[]plant{d2, d1, wording, rule("D2", author), rule("D1", author)}},
		// BLUE'S ACT NAMING THE LATE GAP ANSWERS IT (ruled by gblock 2026-11-17), and nothing short of one
		// does: an edit changing its sentence under no gap's name, a proposal, another seat's act, or an act
		// of a later epoch.
		{"late_gap_waited_epoch", 6, nil,
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.BlueEdit{Old: s("x"), New: s("y"), Reopened: []string{"G3"}}, 4)},
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.BlueEdit{Old: s("x"), New: s("y"), Answers: s("G3")}, 4)}},
		{"late_gap_waited_epoch", 6, nil,
			[]plant{blueRow("red-chair", 4, "G1"), late, works(plantMotion("M", "G3"), 4)},
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.Cite{Label: s("C1"), Answers: s("G3")}, 4)}},
		{"late_gap_waited_epoch", 6, nil,
			[]plant{blueRow("red-chair", 4, "G1"), late, {plantA, &recordpb.Regrade{GapId: s("G3"), Severity: low.Enum()}, 4}, blueWorks},
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.Retire{Anchors: []string{"C1"}, Answers: s("G3")}, 4)}},
		{"late_gap_waited_epoch", 6, nil,
			[]plant{blueRow("red-chair", 4, "G1"), late, blueWorks, works(&recordpb.Closing{GapId: s("G3")}, 5)},
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.Closing{GapId: s("G3")}, 4)}},
		{"late_gap_waited_epoch", 6, nil,
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.Computation{ComputationId: s("P1")}, 4)},
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.Computation{ComputationId: s("P1"), Answers: s("G3")}, 4)}},
		{"late_gap_waited_epoch", 6, nil,
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.Inquiry{InquiryId: s("I1")}, 4)},
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.Inquiry{InquiryId: s("I1"), Answers: s("G3")}, 4)}},
		{"late_gap_waited_epoch", 6, nil,
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.QuestionPart{PartId: s("Q1")}, 4)},
			[]plant{blueRow("red-chair", 4, "G1"), late, works(&recordpb.QuestionPart{PartId: s("Q1"), Answers: s("G3")}, 4)}},
		{"late_gap_waited_epoch", 6, nil,
			[]plant{blueRow("red-chair", 4, "G1"), late, blueWorks},
			[]plant{blueRow("red-chair", 4, "G1"), late, blueWorks, blueRow("blue-respond", 4, "G3")}},
	} {
		key := "oracle:" + c.oracle
		if got := plantedParty(t, c.limit, c.changes, c.defect...); got[key] == 0 {
			t.Errorf("%s over a stream planted with one counts 0; tally %v (row %d)", c.oracle, got, i)
		}
		if got := plantedParty(t, c.limit, c.changes, c.clean...); got[key] != 0 {
			t.Errorf("%s over its clean twin counts %d (row %d)", c.oracle, got[key], i)
		}
		planted[key] = true
	}
	// A FIXED FIELD IS NO BODY FIELD OF AN AMEND, so its oracle compares the gap read with its mint.
	m := &recordpb.Mint{GapId: s("G1"), Class: recordpb.GapClass_GAP_CLASS_FALSE_UNIVERSAL.Enum(), Location: s("a"),
		AboutKind: recordpb.AboutKind_ABOUT_KIND_ANCHOR.Enum(), AboutRef: s("C1"), CheckKind: recordpb.CheckKind_CHECK_KIND_DOCUMENT.Enum()}
	row := record.GapJSON{ID: "G1", Class: recordpb.Word(m.GetClass()), Location: "a", AboutKind: recordpb.Word(m.GetAboutKind()),
		AboutRef: "C1", CheckKind: recordpb.Word(m.GetCheckKind())}
	if amendMoved(m, row) {
		t.Error("a row read as its mint reads as moved")
	}
	for name, move := range map[string]func(*record.GapJSON){
		"class":      func(g *record.GapJSON) { g.Class = "unclassified" },
		"about kind": func(g *record.GapJSON) { g.AboutKind = "" },
		"about":      func(g *record.GapJSON) { g.AboutRef = "C2" },
		"location":   func(g *record.GapJSON) { g.Location = "b" },
		"check kind": func(g *record.GapJSON) { g.CheckKind = recordpb.Word(recordpb.CheckKind_CHECK_KIND_SOURCE) },
	} {
		now := row
		move(&now)
		if !amendMoved(m, now) {
			t.Errorf("a row whose %s moved reads as unmoved", name)
		}
	}
	planted["oracle:amend_moved_fixed_field"] = true
	for _, o := range partyOracles {
		if !planted[o.key] {
			t.Errorf("%s has no planted defect here", o.key)
		}
		delete(planted, o.key)
	}
	for _, k := range slices.Sorted(maps.Keys(planted)) {
		t.Errorf("%s is planted and no oracle of partyOracles", strings.TrimPrefix(k, "oracle:"))
	}
}

// printedPlan is p as the dispatch stores it.
func printedPlan(t *testing.T, p record.Plan) []byte {
	t.Helper()
	b, err := json.Marshal(p)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// EVERY GATE A PARTY SEED MUST REACH IS ONE THE SWEEP JUDGES, under the name it judges: a play held to a
// key no table names is held by its own run and by no sweep.
func TestEveryPartySeedsGateIsJudged(t *testing.T) {
	judged := map[string]bool{}
	for _, g := range slices.Concat(proposalGateKeys, partyGateKeys) {
		if judged[g.key] {
			t.Errorf("gate %q is judged twice", g.key)
		}
		judged[g.key] = true
	}
	for seed, keys := range partyMust {
		for _, k := range keys {
			if !judged[k] {
				t.Errorf("party seed %d must reach %q, which the sweep does not judge", seed, k)
			}
		}
	}
}
