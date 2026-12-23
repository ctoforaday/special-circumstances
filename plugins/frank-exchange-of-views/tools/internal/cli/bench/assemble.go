package bench

import (
	"fmt"

	"github.com/spf13/cobra"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/cli/seat"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/report"
)

// THE PAGE DESCRIBES THE SET IT WRITES from the layout table itself (report.LayoutDescription), so
// what the bench is told the documents hold is what assembly composes.
func init() { seat.HelpValues["ReportLayout"] = report.LayoutDescription() }

// newAssemble builds `feov-record bench assemble` — the report assembler.
//
// It is a run-level operation like render, not a board act, so it writes no event and renders no
// envelope — but it WRITES the run's documents, so it goes through seat.Begin like every writer,
// and then asks the record that this is the bench's assemble sitting (record.RequireAssemblySitting):
// the bench seat the agent registered as, on the run it was dispatched into. It reads the record and blue/report.md and writes report.md:
// blue's text (title, TL;DR, Catechism, the report's own sections, open questions)
// ships verbatim; the verdict, risk matrix, expansions, alternatives, gaps, and the
// debate transcript are composed from the event log. It takes NO inputs — everything it
// needs is in the record (the verdict via the terminal `bench outcome` event) or in blue's
// audited report. The seat's whole job is to run it; what it prints is the confirmation.
func newAssemble() *cobra.Command {
	c := seat.Paged(&cobra.Command{
		Use:          "assemble",
		Args:         cobra.NoArgs,
		SilenceUsage: true,
	}, "assemble")
	seat.Returns(c, assembleResult{})
	c.RunE = seat.HandlerRunE(func(s seat.Context, _ *cobra.Command) (seat.Result, error) {
		run, err := s.Run()
		if err != nil {
			return nil, err
		}
		if err := record.RequireAssemblySitting(run, s.SeatID); err != nil {
			return nil, err
		}
		a, err := report.Assemble(run)
		if err != nil {
			return nil, err
		}
		return assembleResult{Documents: a.Documents, Verdict: a.Verdict}, nil
	})
	return c
}

// assembleResult is what an assembly confirms: how many documents it wrote, and the verdict it
// stamped from the outcome on the record.
type assembleResult struct {
	Documents int    `json:"documents"`
	Verdict   string `json:"verdict"`
}

func (r assembleResult) Human() string {
	return fmt.Sprintf("feov-record bench: assembled %d documents for the human reader, the verdict stamped %s from the outcome on the record. "+
		"They are not for a seat to open — the report is read with `show report`.", r.Documents, r.Verdict)
}
