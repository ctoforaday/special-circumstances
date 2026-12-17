package view

import (
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// T-B32, the debate view: a LEAD line names the gap of the docketing its ruling answers, for each side,
// where the docketing holds no proposal.
func TestTheLeadLineNamesTheDocketingsGap(t *testing.T) {
	for _, side := range []recordpb.SidedWith{recordpb.SidedWith_SIDED_WITH_RAISER, recordpb.SidedWith_SIDED_WITH_AUTHOR} {
		runDir := t.TempDir()
		writeShard(t, runDir, []*record.Event{
			recordtest.At(t, "red-chair", "red-chair:mint:G1", &recordpb.Mint{GapId: proto.String("G1"), Class: recordpb.GapClass_GAP_CLASS_SPEC_UNDERSPECIFICATION.Enum(),
				Problem: proto.String("p"), RequiredFix: proto.String("f"), AcceptanceCheck: proto.String("c"), Location: proto.String("the sentence"),
				CheckKind: recordpb.CheckKind_CHECK_KIND_DOCUMENT.Enum(), Severity: recordpb.Grade_GRADE_MEDIUM.Enum(),
				Likelihood: recordpb.Grade_GRADE_MEDIUM.Enum(), Impact: recordpb.Grade_GRADE_MEDIUM.Enum()}),
			recordtest.At(t, "red-chair", "red-chair:docketing:D-1", &recordpb.Docketing{DocketingId: proto.String("D-1"), GapId: proto.String("G1"),
				Cause: recordpb.DocketingCause_DOCKETING_CAUSE_IMPASSE.Enum(), Basis: proto.String("at impasse")}),
			recordtest.At(t, "judge", "judge:motion-rule:D-1", &recordpb.MotionRule{Opinion: proto.String("because"),
				Ruling: &recordpb.MotionRule_Docket{Docket: &recordpb.DocketRuling{DocketingId: proto.String("D-1"), SidedWith: side.Enum(),
					Disposition: recordpb.Disposition_DISPOSITION_REPAIRED.Enum(), Principle: proto.String("p"), Tension: proto.String("t"),
					ReviewFlag: proto.String("no"), Settled: proto.String("s"), Final: proto.Bool(true)}}}),
		})
		if got := md(t, runDir, "debate"); !strings.Contains(got, "\n- G1: ") {
			t.Errorf("%v: no LEAD line names the docketing's gap:\n%s", side, got)
		}
	}
}
