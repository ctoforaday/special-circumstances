package capture

import (
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// T-B48, AttestationAudit: the raiser's close that takes the author's proposal is sampled as any close is —
// reconciled where the raiser's sitting read the anchors the proposal states, and a finding where it did
// not, though the accept's own command names none.
func TestAnAcceptedCloseReconcilesOnTheRaisersReads(t *testing.T) {
	for _, read0 := range []bool{true, false} {
		run := attestRunAt(t, "2026-01-01T00:00:08.000000000Z", "show report", "report text at line 103", attestOther)
		const m = "M-11112222"
		const gap = attestOther
		c := func(accepts string) *recordpb.Close {
			out := &recordpb.Close{GapId: proto.String(gap), ClosureClass: recordpb.Disposition_DISPOSITION_NOT_A_DEFECT.Enum(),
				AnchorSeat: proto.String("blue-respond"), AnchorTool: proto.String("show report"), AnchorTarget: proto.String("the sentence"),
				Anchors: []string{attestGap}, Prose: proto.String("the author is right")}
			if accepts != "" {
				out.Accepts = proto.String(accepts)
			}
			return out
		}
		recordtest.Seed(t, run,
			recordtest.Stamped(recordtest.At(t, "blue-respond", "blue-respond:motion:M", &recordpb.Motion{MotionId: proto.String(m), Basis: proto.String("b"),
				Filing: &recordpb.Motion_Docket{Docket: &recordpb.DocketMotion{GapId: proto.String(gap)}}, Act: &recordpb.Motion_Close{Close: c("")}}), "2026-01-01T00:00:08.500000000Z"),
			recordtest.Stamped(recordtest.At(t, "red-lens-logic", "red-lens-logic:close:G2", c(m)), closeLands))
		calls := []call{read("feov-record show report --anchor "+attestOther, "x")}
		if read0 {
			calls = append(calls, read("feov-record show report --anchor "+attestGap, "the sentence"))
		}
		calls = append(calls,
			call{closeCommand(attestOther), "closed " + attestGap, "2026-01-01T00:00:07.500Z", "2026-01-01T00:00:08.200Z"},
			call{"feov-record close --accept " + m, "closed " + gap, "2026-01-01T00:00:09.500Z", "2026-01-01T00:00:10.500Z"})
		got := AttestationAudit(runtest.Open(t, run), []record.Transcript{transcriptOf(t, closerAgent, calls...)}, 5)
		if pass := got.Verdict == "PASS"; pass != read0 {
			t.Errorf("read %v: %s: %s", read0, got.Verdict, got.Detail)
		}
	}
}
