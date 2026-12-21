// Command reportlayout prints the report set's description (report.LayoutDescription): every
// document, its sections in shipping order, who composes each and from what, and how content reaches
// it — the text `assemble`'s page renders. scripts/agentgen runs it to inline the same text into the
// research-protocol skill, so the skill's account of the set is the layout table's and `agentgen
// -check` fails a stale copy.
//
// It lives in this module because it reads internal/report, which nothing outside the module can
// import.
//
//	go run ./devcmd/reportlayout
package main

import (
	"fmt"
	"os"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/report"
)

func main() {
	if _, err := fmt.Print(report.LayoutDescription()); err != nil {
		fmt.Fprintln(os.Stderr, "reportlayout:", err)
		os.Exit(1)
	}
}
