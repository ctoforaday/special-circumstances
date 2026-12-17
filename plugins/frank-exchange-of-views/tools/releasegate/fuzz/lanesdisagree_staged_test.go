package fuzz

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
)

// THE LANES-DISAGREE DRIVE, STAGED: three lanes settle the frontier's shared inquiry at three
// different fates, one after another, through the built binary. The first is admitted; the second and
// third are refused as the lanes disagreeing and record it `underway`; the synthesizer's envelope is
// refused while the inquiry stands open on its list, and admitted once it has recorded a fate; and the
// base-phase gate finds nothing. Plain `go test` runs it, where the sweep runs only under the release
// gate.
func TestTheLanesDisagreeDriveStaged(t *testing.T) {
	bin := buildBinary(t)
	runDir := recordtest.TmpRun(t)
	run, err := record.NewRun(runDir)
	if err != nil {
		t.Fatal(err)
	}
	cast, lanes := record.CastFor(3)
	if _, err := record.Append(record.Identity{Run: run, SeatID: record.HarnessSeat}, &recordpb.Cast{SeatIds: cast, LaneSeatIds: lanes}); err != nil {
		t.Fatal(err)
	}
	recordtest.SettleQuestion(t, run.Dir())
	r := newRunner(bin, runDir, newLockedRand(7))
	r.forceParts = true

	r.sit("blue", "frontier")
	r.frontierProposesShared("frontier")
	if r.sharedInquiry == "" || r.actErr != "" {
		t.Fatalf("the frontier's shared inquiry: %q (%s)", r.sharedInquiry, r.actErr)
	}
	for _, lane := range lanes {
		r.sit("lane", lane)
		r.laneSettlesShared(lane)
	}
	if r.actErr != "" {
		t.Fatalf("the lanes' fates on the shared inquiry: %s", r.actErr)
	}
	if n := r.partRefused[partLanesDisagree]; n != len(lanes)-1 {
		t.Errorf("%d lanes-disagree refusals, want %d: every lane after the first to settle it", n, len(lanes)-1)
	}

	const synth = "blue-synthesize"
	r.sit("blue", synth)
	if refusal, err := record.EnvelopeRefusal(r.run(), synth, false); err != nil || !strings.Contains(refusal, "inquiry "+r.sharedInquiry) || !strings.Contains(refusal, "the lanes disagree") {
		t.Fatalf("the synthesizer's envelope with the shared inquiry open (%v): %q — want it refused naming the inquiry and that the lanes disagree", err, refusal)
	}
	r.synthesizerSettlesLeftOpen(synth)
	if refusal, err := record.EnvelopeRefusal(r.run(), synth, false); err != nil || strings.Contains(refusal, "inquiry "+r.sharedInquiry) {
		t.Errorf("the synthesizer's envelope after its fate on the shared inquiry (%v): %q", err, refusal)
	}
	r.sharedInquiryEndsBase(synth)
	if r.actErr != "" {
		t.Errorf("the base-phase gate: %s", r.actErr)
	}
}
