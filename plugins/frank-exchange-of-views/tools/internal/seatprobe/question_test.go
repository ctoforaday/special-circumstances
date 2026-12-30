package seatprobe

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
)

// A PROBE'S SEAT READS THE QUESTION ITS PROMPT SAYS IS HANDED TO IT. No plugin hook fires for it, so the
// probe stores each board's question where setup does and puts the hooks' own delivery behind the prompt.
func TestEveryProbePromptHoldsItsBoardsQuestion(t *testing.T) {
	for name, b := range Boards() {
		dir := recordtest.TmpRun(t)
		if err := StoreQuestion(dir, b); err != nil {
			t.Fatal(err)
		}
		run := runtest.Open(t, dir)
		question, err := record.AskedQuestion(run)
		if err != nil {
			t.Errorf("%s asks no question: %v", name, err)
			continue
		}
		if question != b.Name && !strings.Contains(b.Report, "# "+question) {
			t.Errorf("%s asks %q, which is neither its report's title nor its name", name, question)
		}
		got := Handed("the prompt", run)
		if !strings.HasPrefix(got, "the prompt\n\nTHE QUESTION THIS RUN WAS ASKED, in the operator's words") || !strings.Contains(got, "\n\n"+question+"\n") {
			t.Errorf("%s: the probe's seat is not handed its question:\n%s", name, got)
		}
	}
}
