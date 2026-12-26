//go:build unix

package vecembed

import (
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/sharetest"
)

// These run the built feov-embed as a shared helper (nativehelper's shared.go), on every native-run
// target but Windows, whose commands each have a private child. Every client is of this process, and a
// test signals only what those clients started.

// standIn is the path of a feov-record that need not run, with the built helper and its model beside it:
// what nativehelper.NewBeside looks beside. Call it before sharetest.Home.
func standIn(t *testing.T) string {
	t.Helper()
	exe, dir := builtHelper(t)
	to := t.TempDir()
	for _, f := range []string{exe, filepath.Join(dir, "gte-small.int8.tflite")} {
		copyFile(t, f, filepath.Join(to, filepath.Base(f)))
	}
	return filepath.Join(to, "feov-record")
}

// copyFile puts a copy of the file at src at dst, replacing what is there as an installer does: a new
// file renamed into place.
func copyFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst+".new", b, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(dst+".new", dst); err != nil {
		t.Fatal(err)
	}
}

// sharer is a new command's embedder on the helper beside bin.
func sharer(t *testing.T, bin string) *ClientEmbedder {
	t.Helper()
	c, err := nativehelper.NewBeside(HelperName, bin)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = c.Close() })
	return NewWithClient(c)
}

// embedOne embeds one text and checks that a vector came back.
func embedOne(e *ClientEmbedder, text string) error {
	v, err := e.Embed([]string{text})
	if err == nil && (len(v) != 1 || len(v[0]) != Dim) {
		err = fmt.Errorf("%d vectors for one text", len(v))
	}
	return err
}

// sleepOp occupies the helper for d.
func sleepOp(e *ClientEmbedder, d time.Duration) error {
	_, err := e.client.Do(nativehelper.OpSelftestSleep, binary.LittleEndian.AppendUint32(nil, uint32(d.Milliseconds())))
	return err
}

// together runs f for each of n commands at once and returns their errors, once all are done.
func together(n int, f func(i int) error) []error {
	errs := make([]error, n)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = f(i)
		}()
	}
	wg.Wait()
	return errs
}

func noneFailed(t *testing.T, who string, errs []error) {
	t.Helper()
	for i, err := range errs {
		if err != nil {
			t.Errorf("%s %d: %v", who, i, err)
		}
	}
}

// until waits for ok, 10 s at most.
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for end := time.Now().Add(10 * time.Second); !ok(); time.Sleep(5 * time.Millisecond) {
		if time.Now().After(end) {
			t.Fatalf("after 10 s: not yet %s", what)
		}
	}
}

// TestAnIdleHelperEnds: a helper is there for its idle limit after the last op it answered, and gone soon
// after it; the next command starts another.
func TestAnIdleHelperEnds(t *testing.T) {
	bin := standIn(t)
	const idle = 1500 * time.Millisecond
	h := sharetest.Home(t, sharetest.Limits{Idle: idle})
	begun := time.Now()
	if err := embedOne(sharer(t, bin), "a text"); err != nil {
		t.Fatal(err)
	}
	answered := time.Now()
	started := h.Started()
	if len(started) != 1 {
		t.Fatalf("one command started %d helpers", len(started))
	}
	locks := h.Locks()
	if len(locks) != 1 {
		t.Fatalf("the directory holds the locks %q, want one", locks)
	}
	held, err := sharetest.Held(locks[0])
	if err != nil || !held {
		t.Fatalf("the helper's lock is held: %v (%v); want it held by the helper alone, its starter having let go", held, err)
	}
	if !started[0].Ended(idle + 5*time.Second) {
		t.Fatalf("the helper is still there %s after its last answer; its idle limit is %s", time.Since(answered), idle)
	}
	stayed := time.Since(answered)
	if stayed < idle-100*time.Millisecond {
		t.Errorf("the helper left %s after its last answer, before its idle limit of %s", stayed, idle)
	}
	if held, err := sharetest.Held(locks[0]); err != nil || held {
		t.Errorf("the lock of a helper that has ended is held: %v (%v)", held, err)
	}
	if err := embedOne(sharer(t, bin), "another"); err != nil {
		t.Fatal(err)
	}
	if n := len(h.Started()); n != 2 {
		t.Errorf("%d helpers started for two commands an idle limit apart, want 2", n)
	}
	t.Logf("shared target=%s socket=%d bytes cold_ms=%d stayed_ms=%d idle_ms=%d", target(),
		len(strings.TrimSuffix(locks[0], ".lock")+".sock"), answered.Sub(begun).Milliseconds(), stayed.Milliseconds(), idle.Milliseconds())
}

// TestSixteenColdStartsMakeOne: 16 commands with no helper running start one, and all are answered.
func TestSixteenColdStartsMakeOne(t *testing.T) {
	bin := standIn(t)
	h := sharetest.Home(t, sharetest.Limits{})
	begun := time.Now()
	es := make([]*ClientEmbedder, 16)
	for i := range es {
		es[i] = sharer(t, bin)
	}
	noneFailed(t, "command", together(len(es), func(i int) error { return embedOne(es[i], "a text") }))
	cold := time.Since(begun)
	if n := len(h.Started()); n != 1 {
		t.Errorf("%d helpers were started, want 1", n)
	}
	begun = time.Now()
	noneFailed(t, "warm command", together(len(es), func(i int) error { return embedOne(sharer(t, bin), "a text") }))
	if n := len(h.Started()); n != 1 {
		t.Errorf("after 16 more commands %d helpers were started, want 1", n)
	}
	t.Logf("shared target=%s cores=%d commands=16 cold_ms=%d warm_ms=%d", target(), runtime.GOMAXPROCS(0), cold.Milliseconds(), time.Since(begun).Milliseconds())
}

// killStuck stands for requests that end the helper: it kills the helper whose turn has lasted two seconds,
// so the one that is in a selftest-sleep. A load is no turn, however long a busy machine takes over it. The
// returned function stops it and says how often it did.
func killStuck(h *sharetest.Helpers) (stop func() int) {
	done, killed := make(chan struct{}), make(chan int)
	go func() {
		kills, starts, inTurn := 0, 0, false
		var turn, since time.Time
		for {
			select {
			case <-done:
				killed <- kills
				return
			case <-time.After(20 * time.Millisecond):
			}
			at := turn
			for _, l := range h.Locks() {
				if fi, err := os.Stat(l); err == nil {
					at = fi.ModTime()
				}
			}
			switch n := len(h.Started()); {
			case n != starts:
				starts, turn, inTurn = n, at, false
			case !at.Equal(turn):
				turn, inTurn, since = at, true, time.Now()
			case inTurn && time.Since(since) > 2*time.Second:
				for _, c := range h.Running() {
					c.Kill()
					kills++
				}
				inTurn = false
			}
		}
	}()
	return func() int { close(done); return <-killed }
}

// TestABadRequestFailsAlone: one command's request ends the helper every time it is tried. That command
// is told, with its own stderr and nobody else's, and six commands beside it are all answered.
func TestABadRequestFailsAlone(t *testing.T) {
	bin := standIn(t)
	h := sharetest.Home(t, sharetest.Limits{})
	bad := make(chan error, 1)
	go func() { bad <- sleepOp(sharer(t, bin), 10*time.Second) }()
	kills := killStuck(h)
	texts := len200Texts(t)
	var badErr error
	var once sync.Once
	badDone := make(chan struct{})
	go func() { badErr = <-bad; once.Do(func() { close(badDone) }) }()
	errs := together(6, func(i int) error {
		e := sharer(t, bin)
		for n := 0; ; n++ { // at least one text each, and for as long as the bad request is tried
			if err := embedOne(e, texts[(i*16+n)%len(texts)]); err != nil {
				return fmt.Errorf("text %d: %w", n, err)
			}
			select {
			case <-badDone:
				return nil
			default:
			}
		}
	})
	<-badDone
	killed := kills()
	noneFailed(t, "command beside it", errs)
	var he *nativehelper.Error
	if !errors.As(badErr, &he) || !errors.Is(badErr, nativehelper.ErrCrashed) || he.Op != nativehelper.OpSelftestSleep || he.Exit != "ended" {
		t.Fatalf("the bad request: %v; want helper-crashed, ended during it", badErr)
	}
	if len(he.Stderr) != 0 {
		t.Errorf("the bad request wrote nothing, and its error carries another's stderr:\n%s", he.Stderr)
	}
	if killed < 2 || killed > 3 {
		t.Errorf("the bad request was tried %d times, want 2 or 3", killed)
	}
	t.Logf("shared target=%s kills=%d starts=%d bad=%v", target(), killed, len(h.Started()), badErr)
}

// TestAFrozenHelperIsReplaced: a helper is stopped while it serves one command and 16 wait. The served one
// is told of its deadline; the 16 are answered after one start, in one wait and not two. Continued while
// its replacement loads, the old helper leaves, and nobody takes that for a failed start.
func TestAFrozenHelperIsReplaced(t *testing.T) {
	bin := standIn(t)
	const turn = 2 * time.Second
	h := sharetest.Home(t, sharetest.Limits{Turn: turn})
	if err := embedOne(sharer(t, bin), "a text"); err != nil {
		t.Fatal(err)
	}
	old := h.Started()[0]
	lock := h.Locks()[0]
	before, err := os.Stat(lock)
	if err != nil {
		t.Fatal(err)
	}
	served := make(chan error, 1)
	go func() { served <- sleepOp(sharer(t, bin), 900*time.Millisecond) }()
	until(t, "in the served command's turn", func() bool {
		fi, err := os.Stat(lock)
		return err == nil && !fi.ModTime().Equal(before.ModTime())
	})
	old.Stop(t)
	stopped := time.Now()
	replaced := make(chan time.Duration, 1)
	go func() {
		for len(h.Started()) < 2 && time.Since(stopped) < 20*time.Second {
			time.Sleep(time.Millisecond)
		}
		replaced <- time.Since(stopped)
		old.Continue(t)
	}()
	noneFailed(t, "waiting command", together(16, func(i int) error { return embedOne(sharer(t, bin), "a text") }))
	took := <-replaced
	if err := <-served; !errors.Is(err, nativehelper.ErrDeadline) {
		t.Errorf("the served command: %v; want helper-deadline", err)
	}
	if n := len(h.Started()); n != 2 {
		t.Errorf("%d helpers were started, want the first and one replacement", n)
		for i, c := range h.Started() {
			t.Logf("helper %d, process %d, has ended: %v", i, c.PID, c.Ended(0))
		}
	}
	// The wait is the turn's bound and 2 s; a second one would double it.
	if wait := turn + 2*time.Second; took > 2*wait {
		t.Errorf("the helper was replaced after %s; one wait is %s", took, wait)
	}
	if !old.Ended(3 * time.Second) {
		t.Error("the replaced helper runs again and has not left")
	}
	t.Logf("shared target=%s turn_ms=%d held_ms=%d", target(), turn.Milliseconds(), took.Milliseconds())
}

// TestCoresDoNotChangeTheBytes: every text of testdata gives the same bytes on 1 to 8 cores. Each count has
// a helper of its own, in a home of its own: the count is not part of a helper's name. It is minutes
// of work for every core, so it runs where the helper is measured.
func TestCoresDoNotChangeTheBytes(t *testing.T) {
	measured(t)
	bin := standIn(t)
	texts := append(len200Texts(t), speedTexts(t)...)
	var want [][]float32
	for cores := 1; cores <= 8; cores++ {
		t.Run(fmt.Sprint(cores), func(t *testing.T) {
			h := sharetest.Home(t, sharetest.Limits{Cores: cores})
			begun := time.Now()
			got, err := sharer(t, bin).Embed(texts)
			if err != nil {
				t.Fatal(err)
			}
			took := time.Since(begun)
			up := h.Running()
			if len(up) != 1 {
				t.Fatalf("%d helpers run, want 1", len(up))
			}
			t.Logf("shared target=%s cores=%d texts=%d ms=%d", target(), cores, len(texts), took.Milliseconds())
			// The serving thread is one of the cores' threads; the timer is one more.
			if runtime.GOOS != "linux" {
				t.Log("threads not counted: /proc is Linux's")
			} else if threads := threadsOf(up[0].PID); threads != cores+1 {
				t.Errorf("a helper given %d cores runs %d threads, want %d", cores, threads, cores+1)
			}
			if want == nil {
				want = got
				return
			}
			for i := range got {
				for d := range got[i] {
					if math.Float32bits(got[i][d]) != math.Float32bits(want[i][d]) {
						t.Fatalf("text %d, dimension %d: %v on %d cores, %v on 1", i, d, got[i][d], cores, want[i][d])
					}
				}
			}
		})
	}
}

// threadsOf is how many threads pid has, or 0 where /proc does not say.
func threadsOf(pid int) int {
	tasks, err := os.ReadDir(fmt.Sprintf("/proc/%d/task", pid))
	if err != nil {
		return 0
	}
	return len(tasks)
}
