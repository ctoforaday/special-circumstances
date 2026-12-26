//go:build unix

package nativehelper

import (
	"bytes"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"
)

// These hold the client's half of a shared helper: a listener and a lock held by the test stand for the
// helper, speaking frame.go's codec, and /bin/sh stands for one that a client starts and that ends before
// it serves. vecembed's tests run the built helper.

const (
	testDigest = "the digest"
	testTurn   = 300 * time.Millisecond // frozen after 2.3 s without progress, given up after 10.6 s without a turn
	testOp     = FirstHelperOp
)

// stage is one client's view of a helper's name in a directory of the test's own.
type stage struct {
	*shared
	starts atomic.Int32
}

func newStage(t *testing.T) *stage {
	t.Helper()
	return newStageIn(t, shortDir(t, os.TempDir()))
}

// shortDir is a new directory under parent, or under /tmp where parent leaves no room for a socket's path.
func shortDir(t *testing.T, parent string) string {
	t.Helper()
	if runtime.GOOS == "darwin" {
		parent = "/tmp"
	}
	dir, err := os.MkdirTemp(parent, "fsh-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func newStageIn(t *testing.T, dir string) *stage {
	c := newClient("feov-embed", Pins{Digest: testDigest})
	st := &stage{shared: &shared{sharing: sharing{Idle: time.Minute, Turn: testTurn, Cores: 1}, c: c, base: filepath.Join(dir, "h", "name"), now: time.Now}}
	st.willStart("echo no helper was to be started >&2; exit 9")
	st.knobs.Started = func(*Client, *os.Process, <-chan struct{}) { st.starts.Add(1) }
	if err := os.Mkdir(filepath.Dir(st.base), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(st.shared.close)
	return st
}

// willStart makes script what the client starts for a helper.
func (st *stage) willStart(script string) { st.path, st.args = "/bin/sh", []string{"-c", script} }

// ask sends one request of n bytes and returns what came of it, and how long that took.
func (st *stage) ask(n int) (Frame, time.Duration, error) {
	begun := time.Now()
	f, err := st.call(testOp, [][]byte{bytes.Repeat([]byte("x"), n)})
	return f, time.Since(begun), err
}

// stand is a helper the test stands for: the lock held, and a listener whose nth connection, from 0,
// goes to serve.
type stand struct {
	lock *os.File
	l    *net.UnixListener
}

// lockName creates the lock file afresh and holds it.
func (st *stage) lockName(t *testing.T) *stand {
	t.Helper()
	os.Remove(st.shared.lock())
	f, err := os.OpenFile(st.shared.lock(), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		t.Error(err)
		return nil
	}
	if err := flock(f); err != nil {
		t.Error(err)
	}
	h := &stand{lock: f}
	t.Cleanup(h.end)
	return h
}

// takeName gives the name to another holder while a command waits, in displace's order: the socket goes
// first, so a command that sees the lock replaced finds no old listener to wait on. The new lock file is
// held before it is at the path, so the command cannot take it in between.
func (st *stage) takeName(t *testing.T) *stand {
	t.Helper()
	f, err := os.CreateTemp(filepath.Dir(st.base), "lock-")
	if err != nil {
		t.Error(err)
		return nil
	}
	if err := errors.Join(flock(f), os.Remove(st.sock()), os.Rename(f.Name(), st.shared.lock())); err != nil {
		t.Error(err)
	}
	h := &stand{lock: f}
	t.Cleanup(h.end)
	return h
}

func (st *stage) listen(t *testing.T, h *stand, serve func(n int, c *net.UnixConn)) {
	t.Helper()
	os.Remove(st.sock())
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: st.sock()})
	if err != nil {
		t.Error(err)
		return
	}
	l.SetUnlinkOnClose(false)
	h.l = l
	if serve == nil {
		return // nobody accepts
	}
	go func() {
		for n := 0; ; n++ {
			c, err := l.AcceptUnix()
			if err != nil {
				return
			}
			serve(n, c)
			c.Close()
		}
	}()
}

// end is the helper's death: the kernel frees the lock and the socket together.
func (h *stand) end() {
	if h.l != nil {
		h.l.Close()
	}
	h.lock.Close()
}

// greeting reads a client's handshake and the descriptor beside it.
func greeting(c *net.UnixConn) (*os.File, error) {
	b, oob := make([]byte, HeaderSize), make([]byte, syscall.CmsgSpace(4))
	n, on, _, _, err := c.ReadMsgUnix(b, oob)
	if err != nil {
		return nil, err
	}
	if f, err := DecodeFrame(b[:n]); err != nil || f.Op != OpHandshake {
		return nil, fmt.Errorf("the first frame is %+v (%v), not a handshake", f, err)
	}
	msgs, err := syscall.ParseSocketControlMessage(oob[:on])
	if err != nil || len(msgs) != 1 {
		return nil, fmt.Errorf("%d control messages beside the handshake (%v), want 1", len(msgs), err)
	}
	fds, err := syscall.ParseUnixRights(&msgs[0])
	if err != nil || len(fds) != 1 {
		return nil, fmt.Errorf("%d descriptors beside the handshake (%v), want 1", len(fds), err)
	}
	return os.NewFile(uintptr(fds[0]), "capture"), nil
}

func okFields(result ...string) [][]byte {
	f := [][]byte{{byte(StatusOK)}, nil}
	for _, r := range result {
		f = append(f, []byte(r))
	}
	return f
}

// begin answers the handshake as the helper does, and marks the turn on the lock.
func (st *stage) begin(c *net.UnixConn, h *stand) (*os.File, error) {
	capture, err := greeting(c)
	if err != nil {
		return nil, err
	}
	err = WriteFrame(c, Frame{Version: ProtocolVersion, ID: handshakeID, Fields: okFields(testDigest)})
	now := time.Now()
	_ = os.Chtimes(h.lock.Name(), now, now)
	return capture, err
}

// serveOne answers one request whole.
func (st *stage) serveOne(t *testing.T, h *stand) func(int, *net.UnixConn) {
	return func(_ int, c *net.UnixConn) {
		capture, err := st.begin(c, h)
		if err != nil {
			t.Errorf("the stand-in's greeting: %v", err)
			return
		}
		capture.Close()
		f, err := ReadFrame(c)
		if err != nil {
			t.Errorf("the stand-in's request: %v", err)
			return
		}
		_ = WriteFrame(c, Frame{Version: ProtocolVersion, Op: f.Op, ID: f.ID, Fields: okFields("answer")})
	}
}

func wantAnswer(t *testing.T, st *stage, f Frame, err error, starts int32) {
	t.Helper()
	if err != nil {
		t.Fatalf("the command was not answered: %v", err)
	}
	if len(f.Fields) != 3 || string(f.Fields[2]) != "answer" {
		t.Errorf("the answer is %q", f.Fields)
	}
	if n := st.starts.Load(); n != starts {
		t.Errorf("the command started %d helpers, want %d", n, starts)
	}
}

func wantError(t *testing.T, err error, kind error, handshake bool, says ...string) *Error {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) || e.Kind != kind || e.Handshake != handshake {
		t.Fatalf("%v (%+v); want %v with Handshake %v", err, e, kind, handshake)
	}
	for _, s := range says {
		if !strings.Contains(err.Error(), s) {
			t.Errorf("the error %q does not say %q", err, s)
		}
	}
	return e
}

func between(t *testing.T, what string, d, lo, hi time.Duration) {
	t.Helper()
	if d < lo || d > hi {
		t.Errorf("%s after %s, want between %s and %s", what, d.Round(time.Millisecond), lo, hi)
	}
}

// slack is what a loaded machine may add to a bound.
const slack = 5 * time.Second

// TestTheWaitingRules is the rules of one request (shared.go's call), each against a helper the test stands
// for.
//
//racescope:covers internal/nativehelper/shared.go:shared.exchange
//racescope:covers internal/nativehelper/start_unix.go:shared.startWith
func TestTheWaitingRules(t *testing.T) {
	for _, tc := range []struct {
		name string
		run  func(t *testing.T, st *stage)
	}{
		{"1 no listener and the lock held: it waits for the one that is starting", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			time.AfterFunc(400*time.Millisecond, func() { st.listen(t, h, st.serveOne(t, h)) })
			f, _, err := st.ask(1)
			wantAnswer(t, st, f, err, 0)
		}},
		{"2 a full queue: it tries again until there is room", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			fd, err := syscall.Socket(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
			if err != nil {
				t.Fatal(err)
			}
			if err := errors.Join(syscall.Bind(fd, &syscall.SockaddrUnix{Name: st.sock()}), syscall.Listen(fd, 1)); err != nil {
				t.Fatal(err)
			}
			ln, err := net.FileListener(os.NewFile(uintptr(fd), "listener"))
			if err != nil {
				t.Fatal(err)
			}
			h.l = ln.(*net.UnixListener)
			h.l.SetUnlinkOnClose(false)
			var ahead []net.Conn
			for full := false; !full; {
				c, err := net.Dial("unix", st.sock())
				if full = err != nil; !full {
					ahead = append(ahead, c)
				}
				if len(ahead) > 1000 {
					t.Fatal("1,000 connections do not fill a queue of 1")
				}
			}
			time.AfterFunc(400*time.Millisecond, func() {
				for _, c := range ahead {
					c.Close()
				}
				for {
					c, err := h.l.AcceptUnix()
					if err != nil {
						return
					}
					// Those ahead have hung up: their greeting fails.
					if capture, err := st.begin(c, h); err == nil {
						capture.Close()
						if f, err := ReadFrame(c); err == nil {
							_ = WriteFrame(c, Frame{Version: ProtocolVersion, Op: f.Op, ID: f.ID, Fields: okFields("answer")})
						}
					}
					c.Close()
				}
			})
			f, _, err := st.ask(1)
			wantAnswer(t, st, f, err, 0)
		}},
		{"3 closed before the turn: another's helper, so it reconnects", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			serve := st.serveOne(t, h)
			st.listen(t, h, func(n int, c *net.UnixConn) {
				if n >= 4 {
					serve(n, c)
				}
			})
			f, _, err := st.ask(1)
			wantAnswer(t, st, f, err, 0)
		}},
		{"3 the queue closed while another command's start is under way", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			st.listen(t, h, nil)
			time.AfterFunc(300*time.Millisecond, func() {
				h.l.Close()
				time.Sleep(400 * time.Millisecond)
				st.listen(t, h, st.serveOne(t, h))
			})
			f, _, err := st.ask(1)
			wantAnswer(t, st, f, err, 0)
		}},
		{"3 its own helper exits while starting: reported at once", func(t *testing.T, st *stage) {
			st.willStart("echo the model is refused >&2; exit 3")
			_, _, err := st.ask(1)
			e := wantError(t, err, ErrCrashed, true, "exit status 3", "the model is refused")
			if n := st.starts.Load(); n != 1 {
				t.Errorf("%d starts before a helper that exits is reported, want 1", n)
			}
			if string(e.Stderr) != "the model is refused\n" {
				t.Errorf("Stderr is %q", e.Stderr)
			}
		}},
		{"3 its own helper has ended before it connects: judged before another start", func(t *testing.T, st *stage) {
			st.willStart("echo the model is refused >&2; exit 3")
			st.knobs.Started = func(_ *Client, _ *os.Process, ended <-chan struct{}) { st.starts.Add(1); <-ended }
			_, _, err := st.ask(1)
			wantError(t, err, ErrCrashed, true, "exit status 3")
			if n := st.starts.Load(); n != 1 {
				t.Errorf("%d starts, want 1", n)
			}
		}},
		{"3 a signal ends its own helper while starting: reported the second time", func(t *testing.T, st *stage) {
			st.willStart("kill -9 $$")
			_, _, err := st.ask(1)
			wantError(t, err, ErrCrashed, true, "signal: killed")
			if n := st.starts.Load(); n != 2 {
				t.Errorf("%d starts before a killed helper is reported, want 2", n)
			}
		}},
		{"3 its own helper left because its name was taken: no failed start", func(t *testing.T, st *stage) {
			st.willStart("exit 0")
			st.knobs.Started = func(_ *Client, _ *os.Process, ended <-chan struct{}) {
				st.starts.Add(1)
				h := st.lockName(t)
				st.listen(t, h, st.serveOne(t, h))
				<-ended
			}
			f, _, err := st.ask(1)
			wantAnswer(t, st, f, err, 1)
		}},
		{"1 the name taken between its opening the lock file and comparing it: it starts none", func(t *testing.T, st *stage) {
			st.willStart("exit 0")
			st.knobs.Started = func(_ *Client, _ *os.Process, ended <-chan struct{}) { st.starts.Add(1); <-ended }
			var once sync.Once
			st.knobs.BeforeJudge = func() { // within its next try, which holds the lock of the file it opened
				once.Do(func() {
					h := st.lockName(t)
					st.listen(t, h, st.serveOne(t, h))
				})
			}
			f, _, err := st.ask(1)
			wantAnswer(t, st, f, err, 1)
		}},
		{"4 lost twice during its turn on others' helpers: sent a third time", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			serve := st.serveOne(t, h)
			st.listen(t, h, func(n int, c *net.UnixConn) {
				if n >= 2 {
					serve(n, c)
				} else if capture, err := st.begin(c, h); err == nil {
					capture.Close()
				}
			})
			f, _, err := st.ask(1)
			wantAnswer(t, st, f, err, 0)
		}},
		{"4 lost a third time: reported with its own capture", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			var tries atomic.Int32
			st.listen(t, h, func(n int, c *net.UnixConn) {
				capture, err := st.begin(c, h)
				if err != nil {
					t.Error(err)
					return
				}
				defer capture.Close()
				_ = capture.Truncate(0)
				_, _ = capture.WriteAt(fmt.Appendf(nil, "try %d\n", tries.Add(1)), 0)
			})
			_, _, err := st.ask(1)
			e := wantError(t, err, ErrCrashed, false, "ended during op-16")
			if string(e.Stderr) != "try 3\n" || tries.Load() != 3 {
				t.Errorf("reported after %d tries with stderr %q; want 3 and the third's", tries.Load(), e.Stderr)
			}
		}},
		{"5 no progress: it takes the name from the helper and starts another", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			st.listen(t, h, nil)
			st.willStart("exit 4")
			_, took, err := st.ask(1)
			wantError(t, err, ErrCrashed, true, "exit status 4")
			between(t, "the helper was replaced", took, st.frozenAfter(), st.frozenAfter()+slack)
			if isFileAt(h.lock, st.shared.lock()) {
				t.Error("the lock file of the helper that does nothing is still there")
			}
		}},
		{"5 a request larger than the socket's buffer does not hold up the looking", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			st.listen(t, h, nil)
			st.willStart("exit 4")
			_, took, err := st.ask(16 << 20)
			wantError(t, err, ErrCrashed, true, "exit status 4")
			between(t, "the helper was replaced", took, st.frozenAfter(), st.frozenAfter()+slack)
		}},
		{"5 the lock replaced by another command: it reconnects at once", func(t *testing.T, st *stage) {
			st.Turn = 20 * time.Second // so that only the replacement can bring it back
			h := st.lockName(t)
			st.listen(t, h, nil)
			time.AfterFunc(500*time.Millisecond, func() {
				h2 := st.takeName(t)
				st.listen(t, h2, st.serveOne(t, h2))
			})
			f, took, err := st.ask(1)
			wantAnswer(t, st, f, err, 0)
			between(t, "answered", took, 0, slack)
		}},
		{"5 turns that begin are progress: it waits on", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			st.listen(t, h, nil)
			var beats sync.WaitGroup
			beats.Add(1)
			go func() {
				defer beats.Done()
				for range 8 { // 4 s, over the 2.3 s that a helper without progress gets
					time.Sleep(500 * time.Millisecond)
					now := time.Now()
					_ = os.Chtimes(st.shared.lock(), now, now)
				}
				c, err := h.l.AcceptUnix()
				if err != nil {
					t.Error(err)
					return
				}
				st.serveOne(t, h)(0, c)
				c.Close()
			}()
			f, _, err := st.ask(1)
			wantAnswer(t, st, f, err, 0)
			beats.Wait()
		}},
		{"6 a helper that closes every connection before its handshake: given up", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			st.listen(t, h, func(int, *net.UnixConn) {})
			_, took, err := st.ask(1)
			wantError(t, err, ErrDeadline, true, "no helper has begun a command's turn")
			between(t, "given up", took, st.giveUpAfter(), st.giveUpAfter()+slack)
		}},
		{"7 a turn that does not end: helper-deadline", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			done := make(chan struct{})
			t.Cleanup(func() { close(done) })
			st.listen(t, h, func(_ int, c *net.UnixConn) {
				if capture, err := st.begin(c, h); err == nil {
					capture.Close()
				}
				<-done
			})
			_, took, err := st.ask(1)
			wantError(t, err, ErrDeadline, false, "op-16 ran")
			between(t, "reported", took, st.Turn, st.Turn+slack)
		}},
		{"a command that was not running for an hour goes on waiting, and goes on being served", func(t *testing.T, st *stage) {
			h := st.lockName(t)
			var ahead atomic.Int64
			st.now = func() time.Time { return time.Now().Add(time.Duration(ahead.Load())) }
			st.listen(t, h, func(n int, c *net.UnixConn) {
				time.Sleep(600 * time.Millisecond)
				ahead.Add(int64(time.Hour))
				time.Sleep(600 * time.Millisecond)
				capture, err := st.begin(c, h)
				if err != nil {
					t.Error(err)
					return
				}
				capture.Close()
				f, err := ReadFrame(c)
				if err != nil {
					t.Error(err)
					return
				}
				ahead.Add(int64(time.Hour))
				_ = WriteFrame(c, Frame{Version: ProtocolVersion, Op: f.Op, ID: f.ID, Fields: okFields("answer")})
			})
			st.Turn = 2 * time.Second
			f, _, err := st.ask(1)
			wantAnswer(t, st, f, err, 0)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tc.run(t, newStage(t))
		})
	}
	// Rule 6 again: a new lock file is no turn, even one with the old one's inode number. The user's cache
	// directory has the file system the product meets; ext4 gives a deleted file's number to the next one.
	t.Run("6 the lock deleted and created again and again: no turn, so given up", func(t *testing.T) {
		t.Parallel()
		cache, err := os.UserCacheDir()
		if err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(cache, 0o700); err != nil {
			t.Fatal(err)
		}
		st := newStageIn(t, shortDir(t, cache))
		h := st.lockName(t)
		st.listen(t, h, func(int, *net.UnixConn) { time.Sleep(50 * time.Millisecond) })
		// again puts a new lock file in the old one's place and reports whether it got the same inode number.
		// Nothing of the test's has the old one open, so only a client that does can prevent that.
		h.lock.Close()
		again := func() bool {
			before, err := os.Stat(st.shared.lock())
			if err != nil {
				t.Error(err)
				return false
			}
			if err := errors.Join(os.Remove(st.shared.lock()), os.WriteFile(st.shared.lock(), nil, 0o600)); err != nil {
				t.Error(err)
			}
			after, err := os.Stat(st.shared.lock())
			if err != nil {
				t.Error(err)
				return false
			}
			return os.SameFile(before, after)
		}
		reused := 0
		for range 20 {
			if again() {
				reused++
			}
		}
		stop, stopped := make(chan struct{}), make(chan struct{})
		go func() {
			defer close(stopped)
			for {
				select {
				case <-stop:
					return
				case <-time.After(400 * time.Millisecond):
					again()
				}
			}
		}()
		_, took, err := st.ask(1)
		close(stop)
		<-stopped
		wantError(t, err, ErrDeadline, true, "no helper has begun a command's turn")
		between(t, "given up", took, st.giveUpAfter(), st.giveUpAfter()+slack)
		t.Logf("this file system gave a deleted lock's inode number to the next one %d times of 20; at 0 this case is the one above", reused)
	})
}

// TestTheCommandsOwnFailures: what goes wrong on the command's own side is never read as the helper's end.
// What stops it from sharing here is a notShareable, on which the client goes on with a private child
// (TestWhereAHelperCannotBeShared); an answer it cannot take is reported at once.
func TestTheCommandsOwnFailures(t *testing.T) {
	notHere := func(says string, arrange func(t *testing.T, st *stage)) func(*testing.T) {
		return func(t *testing.T) {
			st := newStage(t)
			arrange(t, st)
			_, _, err := st.ask(1)
			var no *notShareable
			if !errors.As(err, &no) || !strings.Contains(err.Error(), says) {
				t.Errorf("%v; want no shared helper possible, saying %q", err, says)
			}
		}
	}
	t.Run("no capture file", notHere("no capture file", func(t *testing.T, st *stage) {
		t.Setenv("TMPDIR", filepath.Join(t.TempDir(), "gone"))
	}))
	t.Run("no directory", notHere("h", func(t *testing.T, st *stage) {
		dir := filepath.Dir(st.base)
		if err := errors.Join(os.Remove(dir), os.WriteFile(dir, nil, 0o600)); err != nil {
			t.Fatal(err)
		}
	}))
	t.Run("no lock", notHere("opening the lock file", func(t *testing.T, st *stage) {
		if err := os.Mkdir(st.shared.lock(), 0o700); err != nil {
			t.Fatal(err)
		}
	}))
	t.Run("no socket", notHere("name.sock", func(t *testing.T, st *stage) {
		if err := os.MkdirAll(filepath.Join(st.sock(), "in the way"), 0o700); err != nil {
			t.Fatal(err)
		}
	}))
	t.Run("no child", notHere("starting", func(t *testing.T, st *stage) { st.path = filepath.Join(t.TempDir(), "none") }))
	t.Run("the descriptor is not passed", func(t *testing.T) {
		st := newStage(t)
		h := st.lockName(t)
		st.listen(t, h, nil)
		conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: st.sock()})
		if err != nil {
			t.Fatal(err)
		}
		defer conn.Close()
		closed, err := unlinkedTemp("closed-")
		if err != nil {
			t.Fatal(err)
		}
		closed.Close()
		w := newWatcher(st.shared.lock(), time.Now)
		defer w.close()
		_, _, err = st.exchange(conn, testOp, []byte("x"), closed, w)
		var no *notShareable
		if !errors.As(err, &no) {
			t.Errorf("%v; want no shared helper possible", err)
		}
	})

	answer := func(kind error, handshake bool, says string, hs Frame, resp []byte) func(*testing.T) {
		return func(t *testing.T) {
			st := newStage(t)
			h := st.lockName(t)
			var conns atomic.Int32
			st.listen(t, h, func(_ int, c *net.UnixConn) {
				conns.Add(1)
				capture, err := greeting(c)
				if err != nil {
					t.Error(err)
					return
				}
				capture.Close()
				_ = WriteFrame(c, hs)
				if resp != nil {
					_, _ = c.Write(resp)
					_, _ = c.Read(make([]byte, 64))
				}
				time.Sleep(50 * time.Millisecond)
			})
			_, _, err := st.ask(1)
			wantError(t, err, kind, handshake, says)
			if conns.Load() != 1 || st.starts.Load() != 0 {
				t.Errorf("%d connections and %d starts, want it reported on the first", conns.Load(), st.starts.Load())
			}
		}
	}
	good := Frame{Version: ProtocolVersion, ID: handshakeID, Fields: okFields(testDigest)}
	with := func(f Frame, change func(*Frame)) Frame { change(&f); return f }
	enc := func(f Frame) []byte {
		b, err := EncodeFrame(f)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	t.Run("handshake version", answer(ErrProtocol, true, "protocol version 9", with(good, func(f *Frame) { f.Version = 9 }), nil))
	t.Run("handshake id", answer(ErrProtocol, true, "response id 7", with(good, func(f *Frame) { f.ID = 7 }), nil))
	t.Run("handshake op", answer(ErrProtocol, true, "response op", with(good, func(f *Frame) { f.Op = testOp }), nil))
	t.Run("handshake status", answer(ErrProtocol, true, "handshake status", with(good, func(f *Frame) { f.Fields = [][]byte{{1}, nil, []byte(testDigest)} }), nil))
	t.Run("handshake fields", answer(ErrProtocol, true, "handshake carries 2 fields", with(good, func(f *Frame) { f.Fields = okFields(testDigest, "more") }), nil))
	t.Run("another digest", answer(ErrDigestMismatch, true, "source digest another", with(good, func(f *Frame) { f.Fields = okFields("another") }), nil))
	resp := Frame{Version: ProtocolVersion, Op: testOp, ID: requestID, Fields: okFields("answer")}
	t.Run("answer magic", answer(ErrProtocol, false, "malformed frame", good, bytes.Repeat([]byte{7}, HeaderSize)))
	t.Run("answer version", answer(ErrProtocol, false, "protocol version 9", good, enc(with(resp, func(f *Frame) { f.Version = 9 }))))
	t.Run("answer id", answer(ErrProtocol, false, "response id 1 to request 2", good, enc(with(resp, func(f *Frame) { f.ID = 1 }))))
	t.Run("answer op", answer(ErrProtocol, false, "response op", good, enc(with(resp, func(f *Frame) { f.Op = testOp + 1 }))))
	t.Run("answer status", answer(ErrProtocol, false, "status-9", good, enc(with(resp, func(f *Frame) { f.Fields = [][]byte{{9}, nil} }))))
	t.Run("answer fields", answer(ErrProtocol, false, "without its status", good, enc(with(resp, func(f *Frame) { f.Fields = [][]byte{{0}} }))))

	t.Run("a request over the bounds", func(t *testing.T) {
		st := newStage(t)
		_, err := st.call(testOp, [][]byte{make([]byte, MaxPayload)})
		if !errors.Is(err, ErrRequestTooLarge) {
			t.Errorf("%v; want request-too-large", err)
		}
		if n := st.starts.Load(); n != 0 {
			t.Errorf("%d helpers started for a request that is never sent", n)
		}
	})
}

// TestALateCommandLeavesTheReplacement: two commands see the same helper not running. The first takes its
// name and starts another; the second, which had looked before that, leaves the new one's files. While
// another command is replacing a helper, one that would does nothing.
func TestALateCommandLeavesTheReplacement(t *testing.T) {
	st := newStage(t)
	stands := func(want bool, when string) {
		t.Helper()
		for _, p := range []string{st.sock(), st.shared.lock()} {
			if _, err := os.Lstat(p); (err == nil) != want {
				t.Errorf("%s: %s is there: %v, want %v", when, filepath.Base(p), err == nil, want)
			}
		}
	}
	frozen := st.lockName(t)
	st.listen(t, frozen, nil)
	first, late := newWatcher(st.shared.lock(), time.Now), newWatcher(st.shared.lock(), time.Now)
	defer first.close()
	defer late.close()
	first.look()
	late.look()

	dir, err := os.Open(filepath.Dir(st.base))
	if err != nil {
		t.Fatal(err)
	}
	if err := flock(dir); err != nil {
		t.Fatal(err)
	}
	st.displace(first.held)
	stands(true, "while another command is replacing it")
	dir.Close()

	st.displace(first.held)
	stands(false, "after the first command took the name")
	st.listen(t, st.lockName(t), nil)
	st.displace(late.held)
	stands(true, "after the late command")

	os.Remove(st.shared.lock())
	st.displace(nil)
	stands(false, "after a command that found a socket and no lock file")
}

// TestTheNameMovesWithEachInput: whatever the helper is started from is in its name, and nothing else is.
func TestTheNameMovesWithEachInput(t *testing.T) {
	t.Setenv("HOME", shortDir(t, os.TempDir()))
	dir := t.TempDir()
	at := time.Unix(1700000000, 0)
	write := func(name, body string, at time.Time) string {
		p := filepath.Join(dir, name)
		if err := errors.Join(os.MkdirAll(filepath.Dir(p), 0o700), os.WriteFile(p, []byte(body), 0o755), os.Chtimes(p, at, at)); err != nil {
			t.Fatal(err)
		}
		return p
	}
	exe := write("a/feov-embed", "exe", at)
	write("a/model", "model", at)
	write("b/feov-embed", "exe", at)
	write("b/model", "model", at)
	pins := Pins{Digest: "d", Assets: []AssetPin{{"model", "s"}}}
	base := func(name string, pins Pins, exe string) string {
		t.Helper()
		b, err := newClient(name, pins).sharedBase(exe)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	first := base("feov-embed", pins, exe)
	if again := base("feov-embed", pins, exe); again != first {
		t.Fatalf("the same helper has the names %s and %s", first, again)
	}
	link := filepath.Join(dir, "link")
	if err := os.Symlink(filepath.Join(dir, "a"), link); err != nil {
		t.Fatal(err)
	}
	if linked := base("feov-embed", pins, filepath.Join(link, "feov-embed")); linked != first {
		t.Error("the helper reached through a link has another name")
	}
	for what, name := range map[string]string{
		"the helper's name":  base("feov-ocr", pins, exe),
		"the digest":         base("feov-embed", Pins{Digest: "e", Assets: pins.Assets}, exe),
		"an asset's sha256":  base("feov-embed", Pins{Digest: "d", Assets: []AssetPin{{"model", "t"}}}, exe),
		"the install's path": base("feov-embed", pins, filepath.Join(dir, "b/feov-embed")),
	} {
		if name == first {
			t.Errorf("another value of %s gives the same name", what)
		}
	}
	c := newClient("feov-embed", pins)
	here := c.sharedName("host", "linux-amd64", exe)
	if c.sharedName("other", "linux-amd64", exe) == here {
		t.Error("another host gives the same name")
	}
	if c.sharedName("host", "darwin-arm64", exe) == here {
		t.Error("another target gives the same name")
	}
	for _, file := range []string{"a/feov-embed", "a/model"} {
		body := map[string]string{"a/feov-embed": "exe", "a/model": "model"}[file]
		write(file, body, at.Add(time.Nanosecond))
		if base("feov-embed", pins, exe) == first {
			t.Errorf("%s with another modification time gives the same name", file)
		}
		write(file, body+"+", at)
		if base("feov-embed", pins, exe) == first {
			t.Errorf("%s with another size gives the same name", file)
		}
		write(file, body, at)
		if base("feov-embed", pins, exe) != first {
			t.Fatalf("%s put back gives another name", file)
		}
	}
}

// TestTheHelperEnvironment: a helper serves commands of every session, so it gets nothing of the
// environment of the one that starts it, and runs in the root directory and a session of its own.
func TestTheHelperEnvironment(t *testing.T) {
	st := newStage(t)
	t.Setenv("FEOV_RUN", "/a/run")
	t.Setenv("A_TOKEN", "sekrit")
	// $(( )) drops the spaces ps pads a short process id with.
	st.willStart("env >&2; echo group=$((`ps -o pgid= -p $$`)) >&2; echo dir=`pwd` >&2; exit 1")
	var pid int
	st.knobs.Started = func(_ *Client, p *os.Process, _ <-chan struct{}) { pid = p.Pid }
	_, _, err := st.ask(1)
	e := wantError(t, err, ErrCrashed, true)
	env := string(e.Stderr)
	for _, bad := range []string{"FEOV_RUN", "sekrit", "HOME="} {
		if strings.Contains(env, bad) {
			t.Errorf("the helper's environment holds %s:\n%s", bad, env)
		}
	}
	if want := envServe + "=" + st.serveEnv() + "\n"; !strings.Contains(env, want) {
		t.Errorf("the helper's environment lacks %q:\n%s", want, env)
	}
	if want := fmt.Sprintf("group=%d\n", pid); !strings.Contains(env, want) {
		t.Errorf("the helper does not lead a process group of its own, %q, so it ends with its starter's:\n%s", want, env)
	}
	if !strings.HasSuffix(env, "dir=/\n") {
		t.Errorf("the helper does not run in /:\n%s", env)
	}
}

// TestTheHelperWritesToTheCommandsFile: the built helper's output during a request goes to the file whose
// descriptor the command passed, so a command whose request ends the helper has its own words.
func TestTheHelperWritesToTheCommandsFile(t *testing.T) {
	c := Require(t, "feov-embed")
	path, err := c.Locate()
	if err != nil {
		t.Fatal(err)
	}
	st := newStage(t)
	st.c, st.path = c, path
	if st.args, err = c.assetArgs(path); err != nil {
		t.Fatal(err)
	}
	st.Turn = 15 * time.Second
	ended := make(chan (<-chan struct{}), 1)
	st.knobs.Started = func(_ *Client, p *os.Process, e <-chan struct{}) {
		t.Cleanup(func() { _ = p.Kill() })
		ended <- e
	}
	if _, err := st.call(OpHandshake, nil); err != nil {
		t.Fatal(err)
	}
	conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: st.sock()})
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	capture, err := unlinkedTemp("capture-")
	if err != nil {
		t.Fatal(err)
	}
	defer capture.Close()
	req, err := EncodeFrame(Frame{Version: ProtocolVersion, Op: OpSelftestStdout, ID: requestID})
	if err != nil {
		t.Fatal(err)
	}
	w := newWatcher(st.shared.lock(), time.Now)
	defer w.close()
	f, how, err := st.exchange(conn, OpSelftestStdout, req, capture, w)
	if err != nil || how != answered {
		t.Fatalf("selftest-stdout: %v, %v", how, err)
	}
	if b, _ := tailOf(capture); len(b) == 0 || !bytes.Equal(b, f.Fields[1]) {
		t.Errorf("the command's file holds %q, and the helper reports that it wrote %q", b, f.Fields[1])
	}
	if err := os.RemoveAll(filepath.Dir(st.base)); err != nil {
		t.Fatal(err)
	}
	select {
	case <-<-ended:
	case <-time.After(5 * time.Second):
		t.Error("the helper outlived its directory by 5 s")
	}
}

// TestTheUsersDirectoryIsPrivate: a start makes the directory of the sockets the user's alone, whatever
// it was.
func TestTheUsersDirectoryIsPrivate(t *testing.T) {
	st := newStage(t)
	st.willStart("exit 1")
	dir := filepath.Dir(st.base)
	for _, arrange := range []func() error{
		func() error { return os.Chmod(dir, 0o755) },
		func() error { return os.RemoveAll(dir) },
	} {
		if err := arrange(); err != nil {
			t.Fatal(err)
		}
		if _, _, err := st.ask(1); err == nil {
			t.Fatal("a helper that exits answered")
		}
		fi, err := os.Stat(dir)
		if err != nil {
			t.Fatal(err)
		}
		if fi.Mode().Perm() != 0o700 {
			t.Errorf("the directory's mode is %v, want 0700", fi.Mode().Perm())
		}
	}
}

// TestTheHelpersSettings: what NATIVE_HELPER_SERVE says is what native/frame's share reads: two lines,
// the helper's own turn bound a second over the command's.
func TestTheHelpersSettings(t *testing.T) {
	st := newStage(t)
	st.sharing = sharing{Idle: 10 * time.Minute, Turn: 15 * time.Second, Cores: 8}
	if got, want := st.serveEnv(), "600000 16000 8 the digest\n"+st.shared.lock(); got != want {
		t.Errorf("%q, want %q", got, want)
	}
	if st.frozenAfter() != 17*time.Second || st.giveUpAfter() != 40*time.Second {
		t.Errorf("a 15 s turn is frozen after %s and given up after %s, want 17 s and 40 s", st.frozenAfter(), st.giveUpAfter())
	}
}
