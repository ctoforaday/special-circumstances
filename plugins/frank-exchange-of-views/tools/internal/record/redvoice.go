package record

import (
	"fmt"
	"strings"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordpb"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/reportvoice"
)

// RED'S TEXT IN THE REPORT IS WRITTEN TO THE READER (gblock, 2026-09-11: "if notes are going into
// the report, red has to follow the rules on voice. no inside baseball"). Red's text reaches
// report.md two ways, and each is held here at the write where red authors it:
//
//   - the first sentence of a gap's `problem` and of its `required_fix` is a row of the risk matrix
//     while the gap is open;
//   - a `fix_new` prescription becomes the report's text when blue accepts it.
//
// A reading's title reaches no report text: no reading places a citation.
//
// Only the UNAMBIGUOUS tells are refused — a seat or lens id, a gap id,
// a lane tag — because none of them has a reading as subject prose; the rest ("this
// run", "the red team", "epoch 3") are advice, returned by the verb (gblock's fork ruling, D9; the
// title and fix_new rulings, gblock 2026-09-15, plans/feov-lens-bar.md §III.9). Blue's edit advisory
// on accepted text stays as a second net under fix_new: the refusal here is the first.
//
// `mint_reason` and a reading's reason ARE NEVER CHECKED. They are red's argument to the other
// seats and stay on the record; they are where the run's part of a gap goes, so refusing process
// words there would close the one channel the refusal points to.
//
// The mint's check is an act judgement (judgeAct): an archived mint is what a seat DID, and the
// replay does not re-judge it under a rule it predates.

// reportSpan is one field of red's text that the report prints, named by the flag that sets it.
type reportSpan struct{ flag, text string }

// refusedTells lists every refused tell in the spans, one line each, naming the flag and the term.
func refusedTells(spans ...reportSpan) []string {
	var hits []string
	for _, s := range spans {
		for _, f := range reportvoice.Refused(s.text) {
			hits = append(hits, fmt.Sprintf("%s carries %q: %s", s.flag, f.Match, f.Redirect))
		}
	}
	return hits
}

// refuseMintReportVoice holds the three mint fields the report prints to the report's voice.
func refuseMintReportVoice(m *recordpb.Mint) error {
	return refuseGapReportVoice(m.GetProblem(), reportSpan{"--fix", m.GetRequiredFix()}, reportSpan{"--new", m.GetFixNew()})
}

// refuseAmendReportVoice holds the same fields of an amend, or of a closing's statement of another gap's
// wording, under the flags those verbs take.
func refuseAmendReportVoice(a *recordpb.Amend) error {
	return refuseGapReportVoice(a.GetProblem(), reportSpan{"--required-fix", a.GetRequiredFix()}, reportSpan{"--fix-new", a.GetFixNew()})
}

func refuseGapReportVoice(problem string, fix, replacement reportSpan) error {
	hits := refusedTells(reportSpan{"--problem", problem}, fix, replacement)
	if len(hits) == 0 {
		return nil
	}
	return fmt.Errorf("the first sentence of the problem and of the fix prints in the report's risk matrix while the gap is open, a %s replacement becomes the report's text when blue accepts it, and the report is written to a reader of the subject:\n  - %s\nWrite all three to that reader. The run's part — which seat, which gap, which lane — goes in --reason, beside a --problem that says what is wrong",
		replacement.flag, strings.Join(hits, "\n  - "))
}
