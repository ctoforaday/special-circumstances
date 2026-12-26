//go:build unix

package vecembed

import (
	"bufio"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/sharetest"
)

// These are the ends of a shared helper, one test for each state that has one, and what the commands
// using it are told. shared_test.go says how they run.

// modelBeside is the model of the helper beside bin.
func modelBeside(bin string) string {
	return filepath.Join(filepath.Dir(bin), "gte-small.int8.tflite")
}

// holdTheLoad makes the model beside bin a pipe nobody writes to, so that a helper started now waits in its
// load. The returned function puts the model back: the helper that waits goes on waiting, the next loads it.
func holdTheLoad(t *testing.T, bin string) (release func()) {
	t.Helper()
	model := modelBeside(bin)
	if err := os.Rename(model, model+".kept"); err != nil {
		t.Fatal(err)
	}
	if err := syscall.Mkfifo(model, 0o600); err != nil {
		t.Fatal(err)
	}
	return func() {
		if err := os.Rename(model+".kept", model); err != nil {
			t.Error(err)
		}
	}
}

// oneIsUp fails the test unless exactly one started helper has not ended.
func oneIsUp(t *testing.T, h *sharetest.Helpers) {
	t.Helper()
	until(t, "one helper left of those started", func() bool { return len(h.Running()) <= 1 })
	if n := len(h.Running()); n != 1 {
		t.Errorf("%d helpers are up of the %d started, want 1", n, len(h.Started()))
	}
}

// noneHoldsAName fails the test if a lock in h's directory is held.
func noneHoldsAName(t *testing.T, h *sharetest.Helpers) {
	t.Helper()
	locks := h.Locks()
	if len(locks) == 0 {
		t.Error("the directory holds no lock file, so none held says nothing")
	}
	for _, l := range locks {
		if held, err := sharetest.Held(l); err != nil || held {
			t.Errorf("%s is held: %v (%v), and every helper has failed", filepath.Base(l), held, err)
		}
	}
}

// inATurn waits until the turn after the one at before has begun.
func inATurn(t *testing.T, lock string, before time.Time) {
	t.Helper()
	until(t, "in the turn", func() bool { return !turnAt(t, lock).Equal(before) })
}

// turnAt is when the last turn of the helper holding lock began.
func turnAt(t *testing.T, lock string) time.Time {
	t.Helper()
	fi, err := os.Stat(lock)
	if err != nil {
		t.Fatal(err)
	}
	return fi.ModTime()
}

// TestAReplacedHelperFinishesItsCommand: the executable is replaced between two requests of one command. The
// process that answered the first answers the second, and the next command starts one from the new file.
func TestAReplacedHelperFinishesItsCommand(t *testing.T) {
	bin := standIn(t)
	h := sharetest.Home(t, sharetest.Limits{})
	e := sharer(t, bin)
	if err := embedOne(e, "before"); err != nil {
		t.Fatal(err)
	}
	exe := filepath.Join(filepath.Dir(bin), HelperName)
	copyFile(t, exe, exe)
	if err := embedOne(e, "after"); err != nil {
		t.Fatal(err)
	}
	if n := len(h.Started()); n != 1 {
		t.Errorf("one command started %d helpers, want its second request answered by the first", n)
	}
	if err := embedOne(sharer(t, bin), "another command"); err != nil {
		t.Fatal(err)
	}
	if n, up := len(h.Started()), len(h.Running()); n != 2 || up != 2 {
		t.Errorf("%d helpers were started and %d are up, want the old one and one of the new file", n, up)
	}
}

// TestAFailedStartIsReported: the helper refuses its model, with 16 commands waiting. Each is told the
// reason and the exit status, by a helper of its own, and later calls of the same command start none.
func TestAFailedStartIsReported(t *testing.T) {
	bin := standIn(t)
	b, err := os.ReadFile(filepath.Join(refusedDir, "truncated.tflite"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelBeside(bin), b, 0o600); err != nil {
		t.Fatal(err)
	}
	h := sharetest.Home(t, sharetest.Limits{})
	es := make([]*ClientEmbedder, 16)
	for i := range es {
		es[i] = sharer(t, bin)
	}
	refused := func(when string) {
		for i, err := range together(len(es), func(i int) error { return embedOne(es[i], "a text") }) {
			var he *nativehelper.Error
			if !errors.As(err, &he) || he.Kind != nativehelper.ErrCrashed || !he.Handshake || he.Exit != "exit status 1" ||
				!strings.Contains(string(he.Stderr), "has sha256 "+sha256Hex(b)) {
				t.Errorf("command %d, %s: %v; want the refused start with its exit status and reason", i, when, err)
			}
		}
	}
	refused("first call")
	n := len(h.Started())
	if n != len(es) {
		t.Errorf("%d helpers were started, want one for each of the %d commands", n, len(es))
	}
	refused("second call")
	if again := len(h.Started()); again != n {
		t.Errorf("calls after a failed start started %d more helpers", again-n)
	}
	noneHoldsAName(t, h)
}

// TestAHungStartEnds: a load that never ends is ended by the helper's own timer. Its starter reports what the
// timer wrote, and every one of 8 commands has reported by the time no turn has begun for long.
func TestAHungStartEnds(t *testing.T) {
	bin := standIn(t)
	const turn = time.Second
	h := sharetest.Home(t, sharetest.Limits{Turn: turn})
	holdTheLoad(t, bin)
	begun := time.Now()
	starters, waiters := 0, 0
	for i, err := range together(8, func(int) error { return embedOne(sharer(t, bin), "a text") }) {
		var he *nativehelper.Error
		switch {
		case !errors.As(err, &he) || !he.Handshake:
			t.Errorf("command %d: %v; want no helper to have come up", i, err)
		case he.Kind == nativehelper.ErrCrashed:
			starters++
			if want := "the start ran past 2000 ms"; !strings.Contains(string(he.Stderr), want) || he.Exit != "exit status 1" {
				t.Errorf("command %d: %v; want exit status 1 and %q", i, err, want)
			}
		case he.Kind == nativehelper.ErrDeadline:
			waiters++
		default:
			t.Errorf("command %d: %v", i, err)
		}
	}
	took := time.Since(begun)
	// The command that started the last one may give up waiting before that one ends.
	if n := len(h.Started()); starters == 0 || starters < n-1 || starters > n {
		t.Errorf("%d commands report a start and %d helpers were started; want all but the last to be reported", starters, n)
	}
	until(t, "every helper ended by its timer", func() bool { return len(h.Running()) == 0 })
	// Twice the wait for a helper that does nothing, and 6 s; a start that has begun by then has its bound to go.
	if giveUp := 2*(turn+2*time.Second) + 6*time.Second; took > giveUp+turn+5*time.Second {
		t.Errorf("the last command reported after %s; they give up after %s without a turn", took, giveUp)
	}
	noneHoldsAName(t, h)
	t.Logf("shared target=%s starters=%d waiters=%d ms=%d", target(), starters, waiters, took.Milliseconds())
}

// TestAStuckTurnEnds: a turn that does not end is ended by the helper's own timer, after the command it
// serves has reported its deadline and with nobody waiting to take its name; the next command is answered
// by another helper.
func TestAStuckTurnEnds(t *testing.T) {
	bin := standIn(t)
	const turn = time.Second
	h := sharetest.Home(t, sharetest.Limits{Turn: turn})
	if err := embedOne(sharer(t, bin), "a text"); err != nil {
		t.Fatal(err)
	}
	lock := h.Locks()[0]
	before := turnAt(t, lock)
	stuck := make(chan error, 1)
	go func() { stuck <- sleepOp(sharer(t, bin), time.Minute) }()
	inATurn(t, lock, before)
	begun := time.Now()
	if err := <-stuck; !errors.Is(err, nativehelper.ErrDeadline) {
		t.Errorf("the stuck command: %v; want helper-deadline", err)
	}
	// The timer has the turn's bound and 1 s, and looks every half second.
	if !h.Started()[0].Ended(5 * time.Second) {
		t.Fatalf("%s after its turn began the helper is still in it", time.Since(begun))
	}
	if d := time.Since(begun); d < turn {
		t.Errorf("the helper left its turn after %s, before its bound", d)
	}
	if err := embedOne(sharer(t, bin), "a text"); err != nil {
		t.Errorf("the next command: %v", err)
	}
	oneIsUp(t, h)
}

// TestALostNameEndsAStart: a helper's name is taken from it during its load. It leaves, and its starter is
// answered by another and reports no failed start.
func TestALostNameEndsAStart(t *testing.T) {
	bin := standIn(t)
	const turn = 2 * time.Second
	// held starts one command whose helper waits in its load, past the timer's first look.
	held := func(t *testing.T) (h *sharetest.Helpers, answer chan error) {
		h = sharetest.Home(t, sharetest.Limits{Turn: turn})
		release := holdTheLoad(t, bin)
		answer = make(chan error, 1)
		go func() { answer <- embedOne(sharer(t, bin), "a text") }()
		until(t, "a helper started", func() bool { return len(h.Started()) == 1 })
		time.Sleep(700 * time.Millisecond)
		release()
		return h, answer
	}
	answered := func(t *testing.T, h *sharetest.Helpers, answer chan error) {
		if err := <-answer; err != nil {
			t.Errorf("the starter: %v", err)
		}
		if !h.Started()[0].Ended(3 * time.Second) {
			t.Error("the helper whose name was taken is still in its load")
		}
		oneIsUp(t, h)
		if n := len(h.Started()); n != 2 {
			t.Errorf("%d helpers were started, want 2", n)
		}
	}
	t.Run("the directory is deleted", func(t *testing.T) {
		h, answer := held(t)
		if err := os.RemoveAll(h.Dir); err != nil {
			t.Fatal(err)
		}
		answered(t, h, answer)
	})
	t.Run("stopped, replaced, and continued", func(t *testing.T) {
		h, answer := held(t)
		first := h.Started()[0]
		first.Stop(t)
		until(t, "a helper in its place", func() bool { return len(h.Started()) == 2 })
		first.Continue(t)
		answered(t, h, answer)
	})
}

// envStarter names the executable a starter process of TestAFreezeIsNotAHang is to look beside.
const envStarter = "SHARED_TEST_STARTER"

// TestAFreezeIsNotAHang: a helper and the command that started it are stopped together during the load, for
// longer than the load's bound. Continued, the same helper answers: the time it was not running does not
// count. The starter is this test binary run again, so that both can be stopped.
func TestAFreezeIsNotAHang(t *testing.T) {
	const turn = 5 * time.Second // a load on a busy machine is well inside it
	if bin := os.Getenv(envStarter); bin != "" {
		h := sharetest.Home(t, sharetest.Limits{Turn: turn})
		answer := make(chan error, 1)
		go func() { answer <- embedOne(sharer(t, bin), "a text") }()
		until(t, "a helper started", func() bool { return len(h.Started()) == 1 })
		fmt.Printf("\nstarted %d %s\n", h.Started()[0].PID, h.Locks()[0])
		err := <-answer
		fmt.Printf("\nanswered %d %v\n", len(h.Started()), err)
		return
	}
	bin := standIn(t)
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestAFreezeIsNotAHang$")
	cmd.Env = append(os.Environ(), envStarter+"="+bin)
	cmd.Stderr = os.Stderr
	out, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = cmd.Process.Kill(); _ = cmd.Wait() })
	lines := bufio.NewScanner(out)
	word := func(first string) []string {
		for lines.Scan() {
			if f := strings.Fields(lines.Text()); len(f) > 1 && f[0] == first {
				return f[1:]
			}
		}
		t.Fatalf("the starter ended without saying %q", first)
		return nil
	}
	f := word("started")
	pid, err := strconv.Atoi(f[0])
	if err != nil {
		t.Fatal(err)
	}
	helper, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = helper.Kill() })
	// A load that the timer already counts: its thread is there. Where threads cannot be counted, 50 ms.
	created := turnAt(t, f[1])
	for end := time.Now().Add(50 * time.Millisecond); threadsOf(pid) < 2 && (runtime.GOOS == "linux" || time.Now().Before(end)); {
		time.Sleep(time.Millisecond)
	}
	for _, p := range []*os.Process{helper, cmd.Process} {
		if err := p.Signal(syscall.SIGSTOP); err != nil {
			t.Fatal(err)
		}
	}
	if !turnAt(t, f[1]).Equal(created) {
		t.Error("the helper had loaded before it was stopped, so this froze no load")
	}
	time.Sleep(turn + time.Second + 2*time.Second) // the load's bound, and 2 s
	for _, p := range []*os.Process{helper, cmd.Process} {
		if err := p.Signal(syscall.SIGCONT); err != nil {
			t.Fatal(err)
		}
	}
	if got := strings.Join(word("answered"), " "); got != "1 <nil>" {
		t.Errorf("after the freeze the starter answered %q; want 1 helper started and no error", got)
	}
	_, _ = io.Copy(io.Discard, out)
	if err := cmd.Wait(); err != nil {
		t.Errorf("the starter: %v", err)
	}
}

// TestAThawGivesNoExtraTurn: an idle helper is stopped for longer than a turn's bound and continued with a
// request that hangs. That turn ends at its own bound: the time spent frozen is not added to it.
func TestAThawGivesNoExtraTurn(t *testing.T) {
	bin := standIn(t)
	const turn, frozen = time.Second, 8 * time.Second
	h := sharetest.Home(t, sharetest.Limits{Turn: turn})
	if err := embedOne(sharer(t, bin), "a text"); err != nil {
		t.Fatal(err)
	}
	helper := h.Started()[0]
	helper.Stop(t)
	time.Sleep(frozen)
	hangs := make(chan error, 1)
	go func() { hangs <- sleepOp(sharer(t, bin), time.Minute) }()
	time.Sleep(200 * time.Millisecond) // it is in the queue when the helper runs again
	helper.Continue(t)
	continued := time.Now()
	if err := <-hangs; !errors.Is(err, nativehelper.ErrDeadline) {
		t.Errorf("the request that hangs: %v; want helper-deadline", err)
	}
	bound := turn + time.Second
	if !helper.Ended(frozen + bound + 5*time.Second) {
		t.Fatal("the helper is still in the turn")
	}
	if d := time.Since(continued); d > bound+frozen/2 {
		t.Errorf("the turn ended %s after the thaw; its bound is %s, and the helper had been frozen for %s", d, bound, frozen)
	}
}

// TestARecreatedLockIsNotAFailedStart: a starter's helper has left because its name was taken, and before the
// starter looks, the lock file has been deleted and created again. The new file is not the one its helper was
// given, even if it has the same inode number, so this is no failed start. It runs in the user's cache
// directory, whose file system may give a deleted file's number to the next one.
func TestARecreatedLockIsNotAFailedStart(t *testing.T) {
	bin := standIn(t)
	var h *sharetest.Helpers
	var looks atomic.Int32
	h = sharetest.Home(t, sharetest.Limits{Turn: 2 * time.Second, InUserCache: true, BeforeJudge: func() {
		if looks.Add(1) > 1 {
			return
		}
		for _, l := range h.Locks() {
			if err := os.Remove(l); err != nil {
				t.Error(err)
			}
			if err := os.WriteFile(l, nil, 0o600); err != nil {
				t.Error(err)
			}
		}
	}})
	release := holdTheLoad(t, bin)
	answer := make(chan error, 1)
	go func() { answer <- embedOne(sharer(t, bin), "a text") }()
	until(t, "a helper started", func() bool { return len(h.Started()) == 1 })
	time.Sleep(700 * time.Millisecond)
	release()
	lock := h.Locks()[0]
	if err := errors.Join(os.Remove(lock), os.WriteFile(lock, nil, 0o600)); err != nil {
		t.Fatal(err)
	}
	if err := <-answer; err != nil {
		t.Errorf("the starter: %v; want an answer from another helper", err)
	}
	if looks.Load() == 0 {
		t.Error("the starter never judged its helper's end")
	}
	oneIsUp(t, h)
}

// TestANameTakenBeforeTheFirstLook: another command takes the name while one is between its lock and its
// listener, or between its listener and its helper. All 16 commands are answered and one helper is left.
func TestANameTakenBeforeTheFirstLook(t *testing.T) {
	bin := standIn(t)
	for _, tc := range []struct {
		name string
		set  func(l *sharetest.Limits, hook func())
	}{
		{"before listening", func(l *sharetest.Limits, hook func()) { l.BeforeListen = hook }},
		{"before starting", func(l *sharetest.Limits, hook func()) { l.BeforeStart = hook }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var h *sharetest.Helpers
			var hooks atomic.Int32
			l := sharetest.Limits{Turn: 2 * time.Second}
			tc.set(&l, func() {
				if hooks.Add(1) > 1 {
					return
				}
				// What a command does that takes the name (rule 5), and then its start.
				for _, lock := range h.Locks() {
					_ = os.Remove(strings.TrimSuffix(lock, ".lock") + ".sock")
					_ = os.Remove(lock)
				}
				for end := time.Now().Add(10 * time.Second); len(h.Started()) == 0; time.Sleep(time.Millisecond) {
					if time.Now().After(end) {
						t.Error("no other command took the name")
						return
					}
				}
			})
			h = sharetest.Home(t, l)
			noneFailed(t, "command", together(16, func(int) error { return embedOne(sharer(t, bin), "a text") }))
			oneIsUp(t, h)
			if n := len(h.Started()); n < 2 {
				t.Errorf("%d helpers were started, so no name was taken from one", n)
			}
		})
	}
}

// TestOnlyAnAnswerKeepsAHelper: handshakes, refused requests and a connection that says nothing do not carry a
// helper past the idle limit it has after its last answer.
func TestOnlyAnAnswerKeepsAHelper(t *testing.T) {
	bin := standIn(t)
	const idle = 2 * time.Second
	for _, tc := range []struct {
		name string
		do   func(t *testing.T, h *sharetest.Helpers) error
	}{
		{"handshakes", func(t *testing.T, _ *sharetest.Helpers) error { return sharer(t, bin).client.Start() }},
		{"refused requests", func(t *testing.T, _ *sharetest.Helpers) error {
			_, err := sharer(t, bin).client.Do(OpEmbed)
			if oe := (*nativehelper.OpError)(nil); !errors.As(err, &oe) {
				return fmt.Errorf("an embed of nothing: %w; want it refused", err)
			}
			return nil
		}},
		{"a silent connection", func(t *testing.T, h *sharetest.Helpers) error {
			c, err := net.Dial("unix", strings.TrimSuffix(h.Locks()[0], ".lock")+".sock")
			if err == nil {
				t.Cleanup(func() { c.Close() })
			}
			return err
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sharetest.Home(t, sharetest.Limits{Idle: idle})
			if err := embedOne(sharer(t, bin), "a text"); err != nil {
				t.Fatal(err)
			}
			answered, helper, n := time.Now(), h.Started()[0], 0
			for ; !helper.Ended(150 * time.Millisecond); n++ {
				if d := time.Since(answered); d > idle+3*time.Second {
					t.Fatalf("%s after its last answer, and %d of these, the helper is still there; its idle limit is %s", d, n, idle)
				}
				if err := tc.do(t, h); err != nil && !helper.Ended(time.Second) {
					t.Fatal(err)
				}
			}
			if n < 5 {
				t.Errorf("only %d of these before the helper left", n)
			}
		})
	}
}

// TestASilentConnectionIsDropped: a client that connects and says nothing holds the helper for 5 s. The
// command behind it is then answered, by the same helper.
func TestASilentConnectionIsDropped(t *testing.T) {
	bin := standIn(t)
	h := sharetest.Home(t, sharetest.Limits{})
	if err := embedOne(sharer(t, bin), "a text"); err != nil {
		t.Fatal(err)
	}
	c, err := net.Dial("unix", strings.TrimSuffix(h.Locks()[0], ".lock")+".sock")
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	begun := time.Now()
	if err := embedOne(sharer(t, bin), "a text"); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(begun); d < 4*time.Second || d > 12*time.Second {
		t.Errorf("the command behind the silent one was answered after %s, want about 5 s", d)
	}
	if n := len(h.Started()); n != 1 {
		t.Errorf("%d helpers were started, want 1", n)
	}
}

// TestALongQueueIsNotFrozen: 16 commands wait up to three times longer than a helper without progress gets.
// Turns begin all the while, so nobody takes the name from it, and all are answered.
func TestALongQueueIsNotFrozen(t *testing.T) {
	bin := standIn(t)
	const turn = time.Second
	h := sharetest.Home(t, sharetest.Limits{Turn: turn})
	begun := time.Now()
	noneFailed(t, "command", together(16, func(int) error { return sleepOp(sharer(t, bin), 600*time.Millisecond) }))
	if d, wait := time.Since(begun), turn+2*time.Second; d < 3*wait {
		t.Errorf("the queue took %s, not three times the %s that a helper without progress gets", d, wait)
	}
	if n := len(h.Started()); n != 1 {
		t.Errorf("%d helpers were started, want 1", n)
	}
}

// TestAHelperKilledWhileLoading: 16 commands wait for a helper that is killed in its load, and all are
// answered, its starter too.
func TestAHelperKilledWhileLoading(t *testing.T) {
	bin := standIn(t)
	h := sharetest.Home(t, sharetest.Limits{})
	release := holdTheLoad(t, bin)
	killed := make(chan struct{})
	go func() {
		defer close(killed)
		for end := time.Now().Add(10 * time.Second); len(h.Started()) == 0 && time.Now().Before(end); {
			time.Sleep(time.Millisecond)
		}
		time.Sleep(500 * time.Millisecond) // all 16 wait by now, for the helper of the held model
		release()
		for _, c := range h.Running() {
			c.Kill()
		}
	}()
	noneFailed(t, "command", together(16, func(int) error { return embedOne(sharer(t, bin), "a text") }))
	<-killed
	if n := len(h.Started()); n != 2 {
		t.Errorf("%d helpers were started, want the killed one and one more", n)
	}
	oneIsUp(t, h)
}

// TestAHelperKilledWhileServing: a helper is killed in the turn of the command that started it, with 16
// waiting. All 17 are answered.
func TestAHelperKilledWhileServing(t *testing.T) {
	bin := standIn(t)
	h := sharetest.Home(t, sharetest.Limits{})
	starter := sharer(t, bin)
	if err := embedOne(starter, "a text"); err != nil {
		t.Fatal(err)
	}
	lock := h.Locks()[0]
	before := turnAt(t, lock)
	served := make(chan error, 1)
	go func() { served <- sleepOp(starter, time.Second) }()
	inATurn(t, lock, before)
	time.AfterFunc(300*time.Millisecond, h.Started()[0].Kill)
	noneFailed(t, "waiting command", together(16, func(int) error { return embedOne(sharer(t, bin), "a text") }))
	if err := <-served; err != nil {
		t.Errorf("the served command: %v", err)
	}
	if n := len(h.Started()); n != 2 {
		t.Errorf("%d helpers were started, want the killed one and one more", n)
	}
	oneIsUp(t, h)
}

// TestTheStarterTakesItsHelperWithIt: where a harness ends everything a command started when the command
// ends, each of 16 commands is answered all the same. The first ends with the others waiting on its helper.
func TestTheStarterTakesItsHelperWithIt(t *testing.T) {
	bin := standIn(t)
	h := sharetest.Home(t, sharetest.Limits{})
	begun := time.Now()
	end := func(e *ClientEmbedder) {
		_ = e.Close()
		for _, c := range h.Started() {
			if c.By == e.client {
				c.Kill()
			}
		}
	}
	first := sharer(t, bin)
	if err := embedOne(first, "a text"); err != nil {
		t.Fatal(err)
	}
	lock := h.Locks()[0]
	before := turnAt(t, lock)
	served := make(chan error, 1)
	go func() {
		err := sleepOp(first, time.Second)
		end(first)
		served <- err
	}()
	inATurn(t, lock, before)
	noneFailed(t, "waiting command", together(15, func(int) error {
		e := sharer(t, bin)
		defer end(e)
		return embedOne(e, "a text")
	}))
	if err := <-served; err != nil {
		t.Errorf("the first command: %v", err)
	}
	n := len(h.Started())
	if n < 2 {
		t.Errorf("%d helpers were started, so no command lost one", n)
	}
	t.Logf("shared target=%s starts=%d ms=%d", target(), n, time.Since(begun).Milliseconds())
}

// TestASearchWaitsForTexts: 15 commands embed text after text, and a search arrives. It waits for a text of
// each at most, not for their documents, which go on until the last search is answered. Nothing here is timed:
// a helper that hangs fails the documents by the client's own rules.
func TestASearchWaitsForTexts(t *testing.T) {
	bin := standIn(t)
	sharetest.Home(t, sharetest.Limits{})
	texts := len200Texts(t)
	const documents = 15
	var answered atomic.Int32
	var searched atomic.Bool
	var errs []error
	ended := make(chan struct{})
	go func() {
		defer close(ended)
		errs = together(documents, func(i int) error {
			e := sharer(t, bin)
			for n := 0; !searched.Load(); n++ {
				if err := embedOne(e, texts[(i*7+n)%len(texts)]); err != nil {
					return fmt.Errorf("text %d: %w", n, err)
				}
				answered.Add(1)
			}
			return nil
		})
	}()
	defer func() {
		searched.Store(true)
		<-ended
		noneFailed(t, "document", errs)
	}()
	for answered.Load() < 2*documents {
		select {
		case <-ended:
			t.Fatal("the documents ended before every one was under way")
		case <-time.After(5 * time.Millisecond):
		}
	}
	for i := range 5 {
		before := answered.Load()
		if err := embedOne(sharer(t, bin), "a query"); err != nil {
			t.Fatal(err)
		}
		// One text of each document is ahead of it, and one may have been answered and not yet counted when
		// the search came.
		if ahead := answered.Load() - before; ahead > documents+1 {
			t.Errorf("search %d waited for %d texts, want at most one of each of the %d documents", i, ahead, documents)
		} else {
			t.Logf("search %d: %d texts answered while it waited", i, ahead)
		}
	}
}

// TestAStreamOfBadRequests: 10 commands, one after another, whose request ends the helper each time, beside 8
// that embed. All of the 8 are answered, though a start is under way whenever an old helper's queue closes.
func TestAStreamOfBadRequests(t *testing.T) {
	bin := standIn(t)
	h := sharetest.Home(t, sharetest.Limits{})
	kills := killStuck(h)
	badDone := make(chan struct{})
	go func() {
		defer close(badDone)
		for i := range 10 {
			if err := sleepOp(sharer(t, bin), 10*time.Second); !errors.Is(err, nativehelper.ErrCrashed) {
				t.Errorf("bad request %d: %v; want helper-crashed", i, err)
			}
		}
	}()
	texts := len200Texts(t)
	var good atomic.Int32
	noneFailed(t, "command beside them", together(8, func(i int) error {
		for n := 0; ; n++ {
			select {
			case <-badDone:
				return nil
			default:
			}
			if err := embedOne(sharer(t, bin), texts[(i*12+n)%len(texts)]); err != nil {
				return fmt.Errorf("text %d: %w", n, err)
			}
			good.Add(1)
		}
	}))
	t.Logf("shared target=%s kills=%d starts=%d answered=%d", target(), kills(), len(h.Started()), good.Load())
}

// TestNothingInheritedIsHeld: a command is started holding the end of a pipe that its children inherit, a
// shell's or a harness's. Once the command lets go the pipe ends, though its helper stays.
func TestNothingInheritedIsHeld(t *testing.T) {
	bin := standIn(t)
	h := sharetest.Home(t, sharetest.Limits{})
	var p [2]int
	if err := syscall.Pipe(p[:]); err != nil { // no close-on-exec: inherited by the helper
		t.Fatal(err)
	}
	r, w := os.NewFile(uintptr(p[0]), "read"), os.NewFile(uintptr(p[1]), "write")
	defer r.Close()
	err := embedOne(sharer(t, bin), "a text")
	w.Close()
	if err != nil {
		t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { _, err := r.Read(make([]byte, 1)); ended <- err }()
	select {
	case err := <-ended:
		if err != io.EOF {
			t.Errorf("reading the pipe: %v, want EOF", err)
		}
	case <-time.After(5 * time.Second):
		t.Error("the pipe is still open 5 s after the command let go of it")
	}
	oneIsUp(t, h)
	// Nor is the file it wrote to while starting, where the system says what a process has open.
	if runtime.GOOS == "linux" {
		for fd := range 3 {
			if to, err := os.Readlink(fmt.Sprintf("/proc/%d/fd/%d", h.Started()[0].PID, fd)); err != nil || to != os.DevNull {
				t.Errorf("the helper's descriptor %d is %s (%v), want %s", fd, to, err, os.DevNull)
			}
		}
	}
}
