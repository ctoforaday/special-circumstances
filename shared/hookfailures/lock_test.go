package hookfailures

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gofrs/flock"
)

const (
	writerEnv    = "HOOKFAILURES_TEST_WRITER"
	writers      = 8
	writerRounds = 40
)

// TestWriterProcess is one hook process of TestProcessesEndingTogetherKeepEveryFailure, and nothing on
// its own.
func TestWriterProcess(t *testing.T) {
	name := os.Getenv(writerEnv)
	if name == "" {
		t.Skip("a child of TestProcessesEndingTogetherKeepEveryFailure")
	}
	// EIGHT WRITERS THAT NEVER PAUSE CAN KEEP ONE OUT PAST THE BOUND, and past it a merge goes ahead
	// without the lock. This test is of the exclusion; TestAHeldLockIsNotWaitedForLongerThanItsBound is of
	// the bound.
	lockWait = time.Minute
	for i := range writerRounds {
		// The two entries of one dispatch: neither event displays, so nothing here is ever shown.
		r := New("test-plugin", "test-hook", "SubagentStart", noon, os.Stderr)
		r.FailIn(stageA, fmt.Sprintf("%s-%02d", name, i), "boom")
		r.Settle()
	}
}

// TWO ENTRIES ON ONE EVENT ARE TWO PROCESSES, and they end together on every dispatch. Each one's
// failure is still on the record afterwards.
func TestProcessesEndingTogetherKeepEveryFailure(t *testing.T) {
	_, path := isolate(t)
	var wg sync.WaitGroup
	said := make([]string, writers)
	for w := range writers {
		wg.Go(func() {
			cmd := exec.Command(os.Args[0], "-test.run=^TestWriterProcess$")
			cmd.Env = append(os.Environ(), fmt.Sprintf("%s=w%d", writerEnv, w))
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Errorf("writer %d: %v", w, err)
			}
			said[w] = string(out)
		})
	}
	wg.Wait()
	rec, err := load(path)
	if err != nil {
		t.Fatal(err)
	}
	var missing []string
	for w := range writers {
		for i := range writerRounds {
			scope := fmt.Sprintf("w%d-%02d", w, i)
			if !slices.ContainsFunc(rec.Failures, func(f Failure) bool { return f.Scope == scope }) {
				missing = append(missing, scope)
			}
		}
	}
	if len(missing) > 0 {
		t.Fatalf("%d of %d failures are not on the record: %s\nthe writers said:\n%s", len(missing), writers*writerRounds, strings.Join(missing, " "), strings.Join(said, ""))
	}
}

// An invocation that shows an entry stamps it as said. What another hook records between the load and
// that stamp is kept, so the lock covers the second save too: held by someone else, neither happens.
func TestAnInvocationWaitsForTheRecordsHolder(t *testing.T) {
	plugin, path := isolate(t)
	first := New(plugin, "test-hook", "SubagentStart", noon, io.Discard)
	first.Fail(stageA, "boom")
	first.Settle()
	held := flock.New(path + ".lock")
	if err := held.Lock(); err != nil {
		t.Fatal(err)
	}
	said := make(chan string)
	go func() { said <- New(plugin, "test-hook", "Stop", noon, io.Discard).Settle() }()
	select {
	case msg := <-said:
		t.Fatalf("settled past the lock's holder: %q", msg)
	case <-time.After(150 * time.Millisecond):
	}
	other := Record{Schema: Schema, Failures: []Failure{
		{Stage: stageA, Error: "boom", Since: noon, Last: noon},
		{Stage: stageB, Error: "added while it was held", Since: noon, Last: noon},
	}}
	if err := save(path, other); err != nil {
		t.Fatal(err)
	}
	if err := held.Unlock(); err != nil {
		t.Fatal(err)
	}
	if msg := <-said; !strings.Contains(msg, "added while it was held") {
		t.Errorf("the message is from before the holder's write: %q", msg)
	}
}

// A holder that never lets go costs the bounded wait and the exclusion, never the failure.
func TestAHeldLockIsNotWaitedForLongerThanItsBound(t *testing.T) {
	plugin, path := isolate(t)
	seed := New(plugin, "test-hook", "SubagentStart", noon, io.Discard)
	seed.Fail(stageB, "earlier")
	seed.Settle()
	held := flock.New(path + ".lock")
	if err := held.Lock(); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = held.Unlock() }()
	var stderr strings.Builder
	r := New(plugin, "test-hook", "Stop", noon, &stderr)
	r.Fail(stageA, "boom")
	if msg := r.Settle(); !strings.Contains(msg, "- stage-a") {
		t.Errorf("the failure was not said: %q", msg)
	}
	if !strings.Contains(stderr.String(), "merged without its lock") {
		t.Errorf("the debug log does not say so: %q", stderr.String())
	}
}
