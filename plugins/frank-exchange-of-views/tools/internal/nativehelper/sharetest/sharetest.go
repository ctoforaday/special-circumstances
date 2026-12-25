//go:build unix

// Package sharetest is the one way a test turns the sharing of native helpers on: in a home of its own,
// with a check at the end that no helper outlived the test. It is test-only.
package sharetest

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
)

// leaves is how long a helper has to go: ten looks of its timer, which is what ends it.
const leaves = 5 * time.Second

// Limits is what a test sets. A limit left zero is the product's.
type Limits struct {
	Idle, Turn time.Duration
	Cores      int
	// BeforeListen, BeforeStart and BeforeJudge are nativehelper.ShareKnobs' hooks.
	BeforeListen, BeforeStart, BeforeJudge func()
	// NoHelper says that no shared helper may appear, so a run without one is not a check that saw nothing.
	NoHelper bool
	// InUserCache puts the home on the file system of the user's cache directory, for a test of what that
	// file system does.
	InUserCache bool
}

// Helpers is one test's home, and every helper a client of this process started in it.
type Helpers struct {
	// Home is the home directory, and Dir the directory of the helpers' sockets and locks, which the first
	// start makes.
	Home, Dir string

	mu      sync.Mutex
	started []*Child
}

// Child is a helper a client of this process started. A test signals no other process.
type Child struct {
	PID   int
	By    *nativehelper.Client // the client that started it
	proc  *os.Process
	ended <-chan struct{}
}

// Home points this process's home and cache directories at a new directory, turns sharing on with l, and
// returns the view of what starts there. Every NATIVE_HELPER_* variable is unset, so call
// nativehelper.Require before it; and build what the go command is to build before it, since a new home has
// an empty module cache.
//
// When the test ends it takes the directory away from the helpers and fails for each one that does not
// leave within 5 s, then kills what this process started and waits for that. A helper that still runs
// under a name no longer in the directory is caught by the second half alone. It fails too when it saw no
// helper at all, unless l.NoHelper.
func Home(t testing.TB, l Limits) *Helpers {
	t.Helper()
	parent := os.TempDir()
	if l.InUserCache {
		cache, err := os.UserCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(cache, 0o700); err != nil {
			t.Fatal(err)
		}
		parent = cache
	} else if runtime.GOOS == "darwin" {
		parent = "/tmp" // $TMPDIR alone takes half of what a socket's path may hold
	}
	home, err := os.MkdirTemp(parent, "fsh-")
	if err != nil {
		t.Fatal(err)
	}
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, "NATIVE_HELPER_") {
			t.Setenv(name, "") // restored when the test ends
			os.Unsetenv(name)
		}
	}
	t.Setenv("HOME", home)
	t.Setenv("XDG_CACHE_HOME", filepath.Join(home, ".cache"))
	cache, err := os.UserCacheDir()
	if err != nil {
		t.Fatal(err)
	}
	h := &Helpers{Home: home, Dir: filepath.Join(cache, "feov", "helpers")}
	undo := nativehelper.SetShareKnobs(nativehelper.ShareKnobs{
		Idle: l.Idle, Turn: l.Turn, Cores: l.Cores,
		BeforeListen: l.BeforeListen, BeforeStart: l.BeforeStart, BeforeJudge: l.BeforeJudge,
		Started: func(by *nativehelper.Client, p *os.Process, ended <-chan struct{}) {
			h.mu.Lock()
			defer h.mu.Unlock()
			h.started = append(h.started, &Child{PID: p.Pid, By: by, proc: p, ended: ended})
		},
	})
	nativehelper.ShareHelpers()
	t.Cleanup(func() {
		undo()
		h.check(t, l.NoHelper)
		if err := os.RemoveAll(home); err != nil {
			t.Errorf("sharetest: %v", err)
		}
	})
	return h
}

// Started is every helper a client of this process has started, in order.
func (h *Helpers) Started() []*Child {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]*Child(nil), h.started...)
}

// Running is the started helpers that have not ended.
func (h *Helpers) Running() []*Child {
	var up []*Child
	for _, c := range h.Started() {
		if !c.Ended(0) {
			up = append(up, c)
		}
	}
	return up
}

// Locks is the path of every lock file in the directory.
func (h *Helpers) Locks() []string {
	return locksIn(h.Dir)
}

func locksIn(dir string) []string {
	paths, _ := filepath.Glob(filepath.Join(dir, "*.lock"))
	return paths
}

// Held reports whether a process holds the lock file at path.
func Held(path string) (bool, error) {
	f, err := os.Open(path)
	if err != nil {
		return false, err
	}
	defer f.Close()
	err = syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
	if errors.Is(err, syscall.EWOULDBLOCK) {
		return true, nil
	}
	return false, err
}

func (h *Helpers) check(t testing.TB, none bool) {
	t.Helper()
	gone := h.Dir + ".gone"
	err := os.Rename(h.Dir, gone)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		t.Errorf("sharetest: %v", err)
	}
	locks := locksIn(gone)
	started := h.Started()
	switch {
	case none && len(locks)+len(started) > 0:
		t.Errorf("sharetest: %d lock files and %d started helpers, where no shared helper may appear", len(locks), len(started))
	case !none && len(locks) == 0:
		t.Error("sharetest: the test ended without a lock file in its directory, so this check saw no shared helper")
	}
	until := time.Now().Add(leaves)
	for _, path := range locks {
		for {
			held, err := Held(path)
			if err != nil {
				t.Errorf("sharetest: %v", err)
				break
			}
			if !held {
				break
			}
			if time.Now().After(until) {
				t.Errorf("sharetest: a helper still holds %s, %s after its directory was taken away", filepath.Base(path), leaves)
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
	}
	for _, c := range started {
		c.Kill()
	}
	for _, c := range started {
		if !c.Ended(leaves) {
			t.Errorf("sharetest: helper %d has not ended %s after it was killed", c.PID, leaves)
		}
	}
}

// Ended reports whether c has ended, waiting up to wait for it.
func (c *Child) Ended(wait time.Duration) bool {
	select {
	case <-c.ended:
		return true
	default:
	}
	select {
	case <-c.ended:
		return true
	case <-time.After(wait):
		return false
	}
}

// Kill ends c and does nothing when it has ended.
func (c *Child) Kill() { _ = c.proc.Kill() }

// Stop suspends c, and Continue lets it run again.
func (c *Child) Stop(t testing.TB)     { c.signal(t, syscall.SIGSTOP) }
func (c *Child) Continue(t testing.TB) { c.signal(t, syscall.SIGCONT) }

func (c *Child) signal(t testing.TB, s syscall.Signal) {
	t.Helper()
	if err := c.proc.Signal(s); err != nil {
		t.Fatalf("signalling helper %d: %v", c.PID, err)
	}
}
