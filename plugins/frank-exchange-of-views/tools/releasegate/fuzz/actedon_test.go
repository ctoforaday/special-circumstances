package fuzz

import (
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
)

// THE QUEUE ORACLE READS BLUE'S ACTS OFF THE RECORD, never off the list it judges: over a sitting driven
// through the binary it holds before and after blue's answer, and it fails a list that drops a gap no act
// of blue's names and one that keeps a gap blue answered.
func TestTheQueueOracleHoldsBluesQueueToWhatBlueDid(t *testing.T) {
	r, gap := blueEngagedRun(t)
	r.dispatchSits("blue", "blue-respond")
	read := func() (record.WorkJSON, []record.QueueEntry) {
		t.Helper()
		w, err := record.WorkOfSeat(r.run(), "blue", "blue-respond")
		if err != nil {
			t.Fatal(err)
		}
		return w, record.QueueOf(w)
	}
	isGap := func(e record.QueueEntry) bool { return e.Gap != nil && e.Gap.ID == gap }
	held := func(when, want string, w record.WorkJSON, q []record.QueueEntry) {
		t.Helper()
		r.actErr = ""
		r.actedOnHolds("blue-respond", w, q)
		if want == "" && r.actErr != "" || !strings.Contains(r.actErr, want) {
			t.Errorf("%s the oracle said %q, want %q", when, r.actErr, want)
		}
	}
	w, before := read()
	at := slices.IndexFunc(before, isGap)
	if at < 0 {
		t.Fatalf("blue's queue does not hold %s: %+v", gap, before)
	}
	held("before blue acts", "", w, before)
	held("over a queue that drops the gap unanswered", "it is not queued", w, slices.DeleteFunc(slices.Clone(before), isGap))

	if out, err := r.exec("--json", "--seat-id", "blue-respond", "edit", "--quote", strings.TrimSuffix(sentenceOf(t, w, gap), "."), "--new", "A narrower claim stands here", "--answers", gap, "--reason", "narrowed"); err != nil {
		t.Fatalf("blue's edit: %v\n%s", err, out)
	}
	w, after := read()
	if slices.ContainsFunc(after, isGap) {
		t.Fatalf("%s is still queued after blue's edit answers it: %+v", gap, after)
	}
	held("after blue answers", "", w, after)
	held("over a queue that keeps the answered gap", "it is still queued", w, append(after, before[at]))
}

// sentenceOf is the sentence w's row for gap quotes.
func sentenceOf(t *testing.T, w record.WorkJSON, gap string) string {
	t.Helper()
	for _, g := range w.Open {
		if g.ID == gap {
			return g.Location
		}
	}
	t.Fatalf("no row for %s", gap)
	return ""
}
