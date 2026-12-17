package record

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"google.golang.org/protobuf/proto"
)

// A MOTION MUST BE READABLE BY THE SEAT THAT HAS TO ANSWER IT.
//
// An unruled motion blocks `chair verdict`, and before this view the refusal's id was
// all a seat could ever learn: no read verb, no projection. A probed chair seat blocked here
// searched six views and three help pages, then ruled `rejected` on an argument it had not read.
func TestMotionsViewCarriesTheAskNotJustTheAnswer(t *testing.T) {
	runDir := newRun(t)
	mustAppend(t, Identity{Run: mustRun(t, runDir), SeatID: HarnessSeat}, castBody([]string{evLens, "red-chair", "blue-respond", "judge"}, nil))
	for _, s := range []string{"blue-respond", "red-chair"} {
		if _, _, err := RegisterSeat(Identity{Run: mustRun(t, runDir), SeatID: s}, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Append(Identity{Run: mustRun(t, runDir), SeatID: "red-chair"}, &recordpb.Mint{AboutKind: recordpb.AboutKind_ABOUT_KIND_SECTION.Enum(), AboutRef: proto.String("Findings"), Severity: recordtest.P(recordpb.Grade_GRADE_CERTAIN), GapId: proto.String("G1"), AcceptanceCheck: proto.String("the check runs"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), Problem: proto.String("p"), RequiredFix: proto.String("f"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_COMPUTATION), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM)}); err != nil {
		t.Fatal(err)
	}
	basis := "the defect is presentational, so `certain` severity prices a rewrite as a data error"
	// Blue's proposal is admitted once G1 has had its one exchange.
	exchangeOn(t, mustRun(t, runDir), "G1")
	if _, err := Append(Identity{Run: mustRun(t, runDir), SeatID: "blue-respond"}, &recordpb.Motion{
		MotionId: proto.String("M1"),
		Basis:    proto.String(basis),
		Filing:   &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String("G1")}},
		Act: &recordpb.Motion_Regrade{Regrade: &recordpb.Regrade{
			GapId:    proto.String("G1"),
			Severity: recordtest.P(recordpb.Grade_GRADE_MEDIUM),
			Basis:    proto.String(basis),
		}},
	}); err != nil {
		t.Fatal(err)
	}

	b, err := FamilyOf(mustRun(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	j := motionsJSONOf(b.Events, b.At)
	if len(j.Motions) != 1 {
		t.Fatalf("projected %d motions, want 1", len(j.Motions))
	}
	m := j.Motions[0]
	// BASIS IS THE LOAD-BEARING FIELD. A view carrying id, subject and grades but not the
	// argument leaves the seat exactly as blind while looking like it solved the problem.
	if m.Basis != basis {
		t.Errorf("basis = %q, want the filer's own argument — the ruling exists to answer it", m.Basis)
	}
	if m.Ruled {
		t.Error("an unruled motion must report ruled=false: that is the field a blocked seat is looking for")
	}
	if j.Counts.Outstanding != 1 {
		t.Errorf("outstanding = %d, want 1 — this is the count that blocks a PASS", j.Counts.Outstanding)
	}
	if m.Fields["gap_id"] != "G1" {
		t.Errorf("subject-specific fields lost: %v", m.Fields)
	}

	// And once answered, the answer sits beside the ask rather than replacing it.
	d := docketProposal(t, mustRun(t, runDir), "G1", "M1")
	if _, err := Append(convene(t, mustRun(t, runDir), "G1"), sidedWithRaiser(heldBy(actRule("M1", false, "judge"), d))); err != nil {
		t.Fatal(err)
	}
	b, _ = FamilyOf(mustRun(t, runDir))
	j = motionsJSONOf(b.Events, b.At)
	m = j.Motions[0]
	if !m.Ruled || m.Ruling != "for raiser" || m.Opinion == "" {
		t.Fatalf("ruling not projected: %+v", m)
	}
	if m.Basis != basis {
		t.Error("the ask was dropped once answered — a reader cannot weigh a ruling without it")
	}
	if j.Counts.Outstanding != 0 {
		t.Errorf("outstanding = %d after ruling, want 0", j.Counts.Outstanding)
	}
}

// The PASS refusal must say how to unblock. Handing a seat an id with no read is what produced
// the fabricated ruling in the first place.
func TestThePassRefusalNamesTheRead(t *testing.T) {
	runDir := newRun(t)
	mustAppend(t, Identity{Run: mustRun(t, runDir), SeatID: HarnessSeat}, castBody([]string{evLens, "red-chair", "blue-respond", "judge"}, nil))
	withReport(t, mustRun(t, runDir))
	for _, sid := range []string{"blue-respond", "red-chair", evLens} {
		if _, _, err := RegisterSeat(Identity{Run: mustRun(t, runDir), SeatID: sid}, "", ""); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := Append(Identity{Run: mustRun(t, runDir), SeatID: evLens}, &recordpb.Mint{AboutKind: recordpb.AboutKind_ABOUT_KIND_SECTION.Enum(), AboutRef: proto.String("Findings"), Severity: recordtest.P(recordpb.Grade_GRADE_CERTAIN), GapId: proto.String("G1"), AcceptanceCheck: proto.String("the check runs"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(), Problem: proto.String("p"), RequiredFix: proto.String("f"), CheckKind: recordtest.P(recordpb.CheckKind_CHECK_KIND_DOCUMENT), Likelihood: recordtest.P(recordpb.Grade_GRADE_MEDIUM), Impact: recordtest.P(recordpb.Grade_GRADE_MEDIUM)}); err != nil {
		t.Fatal(err)
	}
	// Blue's proposal is admitted once G1 has had its one exchange.
	exchangeOn(t, mustRun(t, runDir), "G1")
	// The board must be otherwise CLEAN, or the open-gap arm answers first and the motion arm
	// — the one under test — is never reached. The minting lens closes from its delivered sitting.
	deliver(t, mustRun(t, runDir), evLens)
	if _, err := Append(Identity{Run: mustRun(t, runDir), SeatID: evLens}, &recordpb.Close{
		GapId:        proto.String("G1"),
		AnchorSeat:   proto.String("L1"),
		AnchorTool:   proto.String("Read"),
		AnchorTarget: proto.String("blue/report.md"),
		Prose:        proto.String("verified at the leaf"),
	}); err != nil {
		t.Fatal(err)
	}
	// The motion is a petition, filed after the close: the board is clean but for it.
	if _, err := Append(Identity{Run: mustRun(t, runDir), SeatID: "blue-respond"}, &recordpb.Motion{
		MotionId: proto.String("M1"),
		Basis:    proto.String("the required fix asks me to assert a search nobody ran"),
		Relief:   proto.String("strike the requirement"),
		Filing: &recordpb.Motion_Petition{Petition: &recordpb.PetitionMotion{
			Class: recordtest.P(recordpb.PetitionClass_PETITION_CLASS_INTEGRITY)}},
	}); err != nil {
		t.Fatal(err)
	}

	err := passRefusalOver(t, mustRun(t, runDir), BlockerUnruledMotion)
	if err == nil {
		t.Fatal("PASS was allowed over an unruled motion")
	}
	if !strings.Contains(err.Error(), "inquest motions") {
		t.Errorf("the refusal does not name the read that unblocks it — handing a seat an id with "+
			"no way to look it up is what produced a ruling written blind: %v", err)
	}
}
