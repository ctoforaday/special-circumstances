package record

import (
	"fmt"
	"maps"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordsql"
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
	// The release fuzz's gap-state and sitting-state oracles (releasegate/fuzz/anchororacle_test.go).
	// The gap state's rows are asserted by recordsql's gap-state tests; the sitting state's are asserted
	// here as well, on this record: the triggers kept it through every act above.
	if db, err := openRun(run); err == nil && db != nil {
		_, _ = recordsql.GapStateRefreshDiff(db)
		if d, err := recordsql.SittingStateRefreshDiff(db); err != nil || d != "" {
			t.Errorf("the stored sitting state is not the rules asked of every sitting (%v):\n%s", err, d)
		}
		if d, err := recordsql.SittingStateViewsDiff(db); err != nil || d != "" {
			t.Errorf("the stored sitting state is not what the computing views give (%v):\n%s", err, d)
		}
		// area_change's rule over the stored rows, which no statement of the record's issues: the view
		// is its rule over the bodies, and the two give this record the same rows.
		rowsOf := func(query string) map[string]bool {
			rows, err := db.Query(query)
			if err != nil {
				t.Fatal(err)
			}
			defer rows.Close()
			out := map[string]bool{}
			for rows.Next() {
				var seat string
				var change int64
				if err := rows.Scan(&seat, &change); err != nil {
					t.Fatal(err)
				}
				out[fmt.Sprintf("%s %d", seat, change)] = true
			}
			return out
		}
		if view, stored := rowsOf(`SELECT * FROM "area_change"`), rowsOf(recordsql.StoredAreaChangeSQL()); !maps.Equal(view, stored) {
			t.Errorf("area_change gives %v, and its rule over the stored rows %v", view, stored)
		}
	} else {
		t.Errorf("the record could not be opened for the sitting-state oracles: %v", err)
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
