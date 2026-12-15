package cli

import (
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
)

// T-B13, T-B53, T-B44: AN AMEND'S WORDING, AND A STATEMENT'S, IS HELD TO THE REPORT'S VOICE as a mint's
// is: each printed field naming a seat is refused, and records nothing.
func TestAnAmendsWordingIsHeldToTheReportsVoice(t *testing.T) {
	const told = "red-lens-logic found the claim wrong."
	for _, f := range []string{"--problem", "--required-fix", "--fix-new"} {
		t.Run("amend "+f, func(t *testing.T) {
			runDir := acceptRun(t)
			g, err := mintQuote(t, runDir, "G", acceptS+".")
			if err != nil {
				t.Fatal(err)
			}
			amends := countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND)
			out, err := amendGap(t, runDir, lensSeat, g, f, told, "--reason", "r")
			heldRefusal(t, "amend "+f, out, err, "reader of the subject", "- "+f+" carries", "a --fix-new replacement")
			if n := countType(t, runDir, recordpb.EventType_EVENT_TYPE_AMEND); n != amends {
				t.Errorf("amends on the record %d, want %d", n, amends)
			}
		})
	}
	for _, f := range []string{"--problem", "--required-fix"} {
		t.Run("a statement's "+f, func(t *testing.T) {
			runDir, _, g2, _ := gapOnGapDocketed(t)
			out, err := closingOn(t, runDir, otherLens, g2, f, told)
			heldRefusal(t, "the raiser's statement "+f, out, err, "reader of the subject", "- "+f+" carries")
		})
	}
}
