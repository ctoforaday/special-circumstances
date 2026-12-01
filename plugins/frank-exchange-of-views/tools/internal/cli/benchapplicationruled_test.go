package cli

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// T-B41: THE BENCH'S AMEND AND REGRADE OF A GAP LAND ONLY IN A FOR-RAISER RULING'S TRANSACTION on a gap
// about it (TestForTheRaiserTheBenchAmendsAndRegradesTheGap): handed to the record on their own they are
// refused and move nothing — with no docketing standing, and with one standing that no ruling in the
// same transaction answers.
func TestNoBenchActOnAGapLandsOutsideItsRulingsTransaction(t *testing.T) {
	amend := func(g string) proto.Message {
		return &recordpb.Amend{GapId: proto.String(g), Problem: proto.String("the bench's wording"), Basis: proto.String("ruled")}
	}
	regrade := func(g string) proto.Message {
		return &recordpb.Regrade{GapId: proto.String(g), Severity: recordpb.Grade_GRADE_LOW.Enum(), Basis: proto.String("ruled")}
	}
	named := func(m proto.Message, g2 string) proto.Message {
		switch b := m.(type) {
		case *recordpb.Amend:
			b.Answers = proto.String(g2)
		case *recordpb.Regrade:
			b.Answers = proto.String(g2)
		}
		return m
	}
	for _, c := range []struct {
		name     string
		docketed bool
		body     func(g, g2 string) proto.Message
	}{
		{"amend, nothing docketed", false, func(g, g2 string) proto.Message { return amend(g) }},
		{"amend naming the gap about it, nothing docketed", false, func(g, g2 string) proto.Message { return named(amend(g), g2) }},
		{"regrade, nothing docketed", false, func(g, g2 string) proto.Message { return regrade(g) }},
		{"regrade naming the gap about it, nothing docketed", false, func(g, g2 string) proto.Message { return named(regrade(g), g2) }},
		{"amend naming the docketed gap, no ruling beside it", true, func(g, g2 string) proto.Message { return named(amend(g), g2) }},
		{"regrade naming the docketed gap, no ruling beside it", true, func(g, g2 string) proto.Message { return named(regrade(g), g2) }},
	} {
		t.Run(c.name, func(t *testing.T) {
			runDir := seatRun(t)
			g := mintGap(t, runDir, "under", "spec_underspecification")
			asSeat(t, runDir, otherLens, "register")
			g2, err := mintOnGap(t, runDir, otherLens, "on-gap", g)
			if err != nil {
				t.Fatal(err)
			}
			if c.docketed {
				docketNow(t, runDir, g2, recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE, "")
				conveneBench(t, runDir, g2)
			}
			before := openGap(t, runDir, g)
			if _, err := record.Append(record.Identity{Run: runtest.Open(t, runDir), SeatID: "judge"}, c.body(g, g2)); err == nil {
				t.Errorf("the bench's act landed outside a ruling's transaction")
			}
			if after := openGap(t, runDir, g); after.Problem != before.Problem || after.Severity != before.Severity {
				t.Errorf("the gap moved: %q %s, want %q %s", after.Problem, after.Severity, before.Problem, before.Severity)
			}
		})
	}
}
