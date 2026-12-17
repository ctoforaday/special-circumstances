package record

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// DOCKETINGSTANDS IS THE TRIGGER'S PREDICATE, PER DOCKETING (R9 finding 4). migrate drops an archived
// ruling whose docketing does not stand where it is written (endedRuling), and the trigger
// motion_rule_docket_answers_a_filing refuses one; the two answer one question. One docketing stands
// on a gap, and a gap may hold an earlier one an act ended before it — an impasse docketing its amend
// ended, then the impasse docketed again — so each is asked of itself, not of its gap.
func TestDocketingStandsAsksTheDocketingItNames(t *testing.T) {
	b := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().register(evLens).mint(evLens, "G1", "high").
		register("red-chair").add("red-chair", docketing("D1", "G1")).
		register(evLens).add(evLens, &recordpb.Amend{GapId: proto.String("G1"), Problem: proto.String("restated"), Basis: proto.String("b")}).
		register("red-chair").add("red-chair", docketing("D2", "G1")).
		register(evLens).mint(evLens, "G2", "high").
		register("red-chair").add("red-chair", docketing("D3", "G2")).
		closeGap(evLens, "G2")
	db, err := openRunForRead(b.seed())
	if err != nil {
		t.Fatal(err)
	}
	if stands, err := DocketingStands(db, "D2"); err != nil || !stands {
		t.Errorf("DocketingStands(D2) = %v (%v): unruled and unended, it stands, and the trigger admits its ruling", stands, err)
	}
	for _, id := range []string{"D1", "D3", "D9"} {
		if stands, err := DocketingStands(db, id); err != nil || stands {
			t.Errorf("DocketingStands(%s) = %v (%v): a docketing its gap's amend ended though the gap is docketed again, one its gap's close ended, and an unknown one, stand not", id, stands, err)
		}
	}
}

// DOCKETINGSTANDS READS NO REPLAY (R11 finding 5): migrate asks it of every archived docket ruling
// (endedRuling), so a replay of the record per call made the migration quadratic in the ruled
// docketings. It asks the trigger's own predicate of the docketing, an indexed read, and answers what
// the stream's fold (Docketing.Standing) answers for every way a docketing stands or ends: standing on
// a gap whose earlier docketing an amend ended, ruled, ended by its gap's close, by an amend of its
// gap (but at grade movement, which an amend does not end), and by the author's accept.
func TestDocketingStandsReadsNoReplay(t *testing.T) {
	impasse := func(id, gap string) *recordpb.Docketing { return docketing(id, gap) }
	movement := func(id, gap string) *recordpb.Docketing {
		return &recordpb.Docketing{DocketingId: proto.String(id), GapId: proto.String(gap),
			Cause: recordpb.DocketingCause_DOCKETING_CAUSE_GRADE_MOVEMENT.Enum(), Basis: proto.String("moved")}
	}
	keep := &recordpb.MotionRule{Opinion: proto.String("o"), Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{
		DocketingId: proto.String("D4"), MovedGrades: recordpb.MovedGrades_MOVED_GRADES_KEPT.Enum(),
		Principle: proto.String("p"), Tension: proto.String("t"), ReviewFlag: proto.String("none"), Settled: proto.String("s")}}}
	b := newStage(t).cast(evLens, "red-chair", "blue-respond", "judge").ingest().register(evLens)
	for _, g := range []string{"G1", "G2", "G3", "G4", "G5", "G6"} {
		b = b.mint(evLens, g, "high")
	}
	amend := func(gap string) *recordpb.Amend {
		return &recordpb.Amend{GapId: proto.String(gap), Problem: proto.String("restated"), Basis: proto.String("b")}
	}
	b = b.register("red-chair").add("red-chair", impasse("D1", "G1")).
		add("red-chair", impasse("D3", "G2")).add("red-chair", movement("D4", "G3")).
		add("red-chair", impasse("D5", "G4")).add("red-chair", movement("D6", "G5")).add("red-chair", impasse("D7", "G6")).
		register("judge").add("judge", keep).
		register(evLens).closeGap(evLens, "G2").add(evLens, amend("G1")).add(evLens, amend("G4")).add(evLens, amend("G5")).
		register("blue-respond").add("blue-respond", &recordpb.Regrade{GapId: proto.String("G6"), Severity: recordpb.Grade_GRADE_LOW.Enum(),
		Basis: proto.String("taken"), Answers: proto.String("G6"), Accepted: proto.Bool(true)}).
		register("red-chair").add("red-chair", impasse("D2", "G1"))
	db, err := openRunForRead(b.seed())
	if err != nil {
		t.Fatal(err)
	}
	evs, win, err := eventsAt(db)
	if err != nil {
		t.Fatal(err)
	}
	fold := map[string]bool{}
	for _, d := range docketingsAt(evs, win.IDs(evs)) {
		fold[d.ID] = d.Standing()
	}
	want := map[string]bool{"D1": false, "D2": true, "D3": false, "D4": false, "D5": false, "D6": true, "D7": false, "D9": false}
	for id, w := range want {
		q := &eventReads{Querier: db}
		stands, err := DocketingStands(q, id)
		if err != nil {
			t.Fatal(err)
		}
		if stands != w || (id != "D9" && stands != fold[id]) {
			t.Errorf("DocketingStands(%s) = %v, want %v (the stream's fold says %v)", id, stands, w, fold[id])
		}
		if q.n != 0 {
			t.Errorf("DocketingStands(%s) replayed the record %d times, want none", id, q.n)
		}
	}
}
