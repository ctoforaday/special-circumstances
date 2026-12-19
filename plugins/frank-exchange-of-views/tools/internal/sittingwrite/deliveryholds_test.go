package sittingwrite

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// A SEAT IS TOLD EVERY ACT ITS DELIVERY HOLDS, IN ITS OWN ROLE'S WORDS, at dispatch and on every item:
// the chair closes nothing, and a lens spot-checks nothing (#2006).
func TestTheDeliveryLinesNameTheActEachRoleWaitsOn(t *testing.T) {
	for role, want := range map[string]string{
		"lens":  "your envelope and every close of yours wait until",
		"chair": "your envelope and every spot-check of yours wait until",
	} {
		for where, text := range map[string]string{
			"the dispatch line": reportTextArrives(role),
			"an item":           reportItemDelivery(role, record.DeliveryPiece{Label: "L", Text: "T"}, 1, 2),
		} {
			if !strings.Contains(text, want) {
				t.Errorf("%s for the %s does not say %q: %q", where, role, want, text)
			}
		}
	}
}
