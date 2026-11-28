package record

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql/sittingtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatturn"
)

// THE ENTRY POINTS NO OTHER TEST OF THIS PACKAGE CALLS, CALLED ONCE SO THE GUARD PLANS THEIR
// STATEMENTS. Their behaviour is tested by the packages that use them (the CLI, the dashboard,
// the hooks); what this suite owes them is a plan, and planguard.Suite fails the run naming any
// statement in the source that no test reached. Nothing here is asserted: an entry point that
// stops reaching its statement is reported by that census, by file and line.
func TestPlanSweepReachesTheStatementsNoOtherTestIssues(t *testing.T) {
	b := retBoard(t).sit(2, evLens).mint(evLens, "G1", "high").edit("G1", "report", "account").
		add(evLens, &recordpb.Motion{MotionId: proto.String("M1"), Basis: proto.String("b"),
			Filing: &recordpb.Motion_Position{Position: &recordpb.PositionMotion{PositionId: proto.String("P1")}}})
	run := b.seed()

	_, _, _ = RegisteredSeatOfAgent(run, "agent-1")
	_, _ = ExistingBlueEditByKey(run, "blue-respond", "E1")
	_, _ = ChangesOf(run, "G1")
	_, _ = ExistingCiteByKey(run, evLens, "k")
	_, _ = ExistingComputationByKey(run, evLens, "k")
	_, _, _ = AnchorRemovedAt(run, "A1")
	_, _ = EvidenceDemandOf(run, "G1")
	if db, err := openRunForRead(run); err == nil && db != nil {
		_ = requireCitationUncited(db, []string{"C-1"}, "retire")
	}
	_, _ = ReportAtPart(run, "harness")
	_, _ = ReportHasParts(run)
	_, _, _ = PartStanding(run, "harness")
	_, _ = ExistingProposalByText(run, "blue-respond", "q", "h")
	for _, seat := range []string{evLens, "red-chair", "judge"} {
		_, _ = CutDelivery(run, seat, []string{evLens}, func(string, string) bool { return true })
	}
	if db, err := openRunForRead(run); err == nil && db != nil {
		_, _, _ = DeliveryThisSitting(db, evLens)
		_, _ = NextDeliveryWhole(db, evLens)
		_, _ = PinAt(db, evLens)
		_ = requireDeliveredText(db, evLens, "a close", []string{"G1"})
		_, _ = motionGaps(db, "M1")
		_ = requireReportRead(db, evLens, &recordpb.ReportRead{Head: proto.Int64(1)})
	}
	// The release fuzz's gap-state oracle (releasegate/fuzz/anchororacle_test.go), whose rows recordsql's
	// gap-state tests assert. The stored sitting state is asserted here, on this record, against the
	// rules stated outside the record's own SQL (sittingtest.Diff): the triggers kept it through every
	// act above.
	if db, err := openRun(run); err == nil && db != nil {
		_, _ = recordsql.GapStateRefreshDiff(db)
		if d, err := sittingtest.Diff(db); err != nil || d != "" {
			t.Errorf("the stored sitting state is not the rules asked of every sitting (%v):\n%s", err, d)
		}
	} else {
		t.Errorf("the record could not be opened for the sitting-state oracle: %v", err)
	}
	_, _ = MergedEvents(run) // decodes every arm some row names, the position motion's included

	_, _ = AppendSeatTurns(run, "agent-1", []seatturn.Turn{{Index: 0, Model: "m"}})
	_, _ = SeatTimingOf(run)
	_, _ = SeatMetrics(run)

	admitted := &recordpb.EnvelopeAdmitted{AgentId: proto.String("agent-1")}
	_, _ = Append(Identity{Run: run, SeatID: "harness"}, admitted, OneAdmissionASitting(admitted))
	_, _ = Append(Identity{Run: run, SeatID: "harness"}, &recordpb.Log{Text: proto.String("t")}, Check(func(l *Landing) error {
		return ErrWritesNothing
	}))
}
