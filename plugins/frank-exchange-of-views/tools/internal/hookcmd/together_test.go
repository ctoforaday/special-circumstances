package hookcmd

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/sittinghook"
	"github.com/ctoforaday/special-circumstances/shared/hookfailures"
)

const (
	togetherEnv    = "HOOKCMD_TEST_ENTRY"
	togetherState  = "HOOKCMD_TEST_STATE"
	togetherRounds = 40
)

// togetherEntries are the SubagentStart hook's entries, each with the stage its writer fails under.
var togetherEntries = map[string]struct {
	run   func(string, string, Entry, io.Reader, io.Writer) int
	stage hookfailures.Stage
}{
	"work":     {Run, sittinghook.StageWrite},
	"question": {RunQuestion, sittinghook.StageQuestionWrite},
	"opening":  {RunOpening, sittinghook.StageOpeningWrite},
}

func togetherScope(round int) string { return fmt.Sprintf("dispatch-%02d", round) }

// TestEntryProcess is one entry's process of TestEntriesFailingTogetherAreAllOnRecord, and nothing
// on its own.
func TestEntryProcess(t *testing.T) {
	entry, ok := togetherEntries[os.Getenv(togetherEnv)]
	if !ok {
		t.Skip("a child of TestEntriesFailingTogetherAreAllOnRecord")
	}
	// TestMain gave this process a home of its own; the entries share one record.
	t.Setenv("XDG_STATE_HOME", os.Getenv(togetherState))
	for i := range togetherRounds {
		entry.run("feov-test", "SubagentStart", func(_ io.Reader, _ io.Writer, rec *hookfailures.Recorder) error {
			rec.FailIn(entry.stage, togetherScope(i), "boom")
			return nil
		}, strings.NewReader("{}"), io.Discard)
	}
}

// ONE DISPATCH RUNS EVERY ENTRY AT ONCE, each a process, and they end together. Where all fail, every
// failure is on the record: no process's save loses another's.
func TestEntriesFailingTogetherAreAllOnRecord(t *testing.T) {
	state := t.TempDir()
	t.Setenv("XDG_STATE_HOME", state)
	var wg sync.WaitGroup
	for name := range togetherEntries {
		wg.Go(func() {
			cmd := exec.Command(os.Args[0], "-test.run=^TestEntryProcess$")
			cmd.Env = append(os.Environ(), togetherEnv+"="+name, togetherState+"="+state)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Errorf("the %s entry: %v\n%s", name, err, out)
			}
		})
	}
	wg.Wait()
	for name, entry := range togetherEntries {
		lost := 0
		for i := range togetherRounds {
			if !onRecord(t, string(entry.stage), togetherScope(i)) {
				lost++
			}
		}
		if lost > 0 {
			t.Errorf("%d of the %s entry's %d failures are not on the record", lost, name, togetherRounds)
		}
	}
}
