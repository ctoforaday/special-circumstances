package report

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// RUN.MD'S COVERAGE TABLE PRINTS THE STANDING CHECK WITH ITS SEAT AND ITS REASON. A part no check
// stands on reads "no" whatever its coverage, a sound one reads the seat and then the reason that
// seat gave, as one table cell, and a record with no part prints no table.
func TestTheCoverageTablePrintsTheStandingChecksReason(t *testing.T) {
	if got := coverageTable(nil); got != "" {
		t.Errorf("a record with no part prints a coverage table:\n%s", got)
	}
	got := coverageTable([]record.QuestionPartRow{
		{ID: "S-0000000a", Text: "whether 91 is prime", State: record.PartOpen},
		{ID: "S-0000000b", Text: "which factors it has", Coverage: "covered", Reason: "§2 lists them", CoveredBy: "blue-respond", State: record.PartUnchecked},
		{ID: "S-0000000c", Text: "whether the method is sound", Coverage: "covered", Reason: "§3 states it", CoveredBy: "blue-respond",
			State: record.PartSound, CheckedBy: "red-lens-logic", Check: "§3 runs trial division to 9 | the part's own test\nand names 7"},
	})
	for _, want := range []string{
		"| Part | Question part | Coverage | Reason | Checked |",
		"| S-0000000a | whether 91 is prime | none recorded | — | no |",
		"| S-0000000b | which factors it has | covered | §2 lists them | no |",
		`| S-0000000c | whether the method is sound | covered | §3 states it | yes (red-lens-logic): §3 runs trial division to 9 \| the part's own test and names 7 |`,
	} {
		if !strings.Contains(got, want+"\n") {
			t.Errorf("the coverage table lacks the row\n%s\nin:\n%s", want, got)
		}
	}
}
