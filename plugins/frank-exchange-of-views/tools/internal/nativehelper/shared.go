package nativehelper

import (
	"bytes"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"syscall"
	"time"
)

// A SHARED HELPER serves every command of this user, one connection at a time. A command connects to
// a socket named after everything the helper is started from (sharedBase). Where nobody listens, it
// takes a lock on a file beside the socket, listens, and starts the helper with the listening socket
// and the lock, which are then the helper's until it dies. The socket's backlog is the queue, from the
// moment the socket exists, and the helper's answer to the handshake begins a command's turn. The
// helper ends itself (native/frame/frame.h's share): there is no process id, state record or log to
// read, and no command judges a helper by what another command's helper left.
//
// call is the client's half: the rules of one request, from connecting to its answer.

// sharing is how one helper is shared.
type sharing struct {
	// Idle is how long the helper stays after the last op it answered.
	Idle time.Duration
	// Turn bounds the helper's load, and one command's turn.
	Turn time.Duration
	// Cores is how many CPU cores one request may use.
	Cores int
}

// sharedHelpers is every helper that is shared. One with no row is always a private child.
var sharedHelpers = map[string]sharing{
	// Up to 8 cores: a text of 400 tokens takes 243, 126, 65 and 39 ms on 1, 2, 4 and 8, for the same CPU time
	// and the same bytes. Half of the CPUs at most leaves room for the rest of the machine.
	"feov-embed": {Idle: 10 * time.Minute, Turn: 15 * time.Second, Cores: min(8, max(1, runtime.GOMAXPROCS(0)/2))},
}

const (
	// envServe carries a shared helper's settings to it, and is the whole of its environment.
	envServe = "NATIVE_HELPER_SERVE"
	// envPrefix begins every variable that sets how a helper is found, run or tested. A command with
	// one set uses a private child, so NATIVE_HELPER_SHARE=off, or any other value, turns sharing off.
	envPrefix = "NATIVE_HELPER_"

	// turnMargin is what the helper's own bound has over the command's, so the command reports first.
	turnMargin = time.Second
	// lookEvery is how often a waiting command looks at the lock file.
	lookEvery = 250 * time.Millisecond
	// longestLook is what a gap between two looks counts for at most: past it, this command was not
	// running, and its own absence is no reason to give up on a helper.
	longestLook = 500 * time.Millisecond
	// retryEvery is the pause before another try at a name somebody else is starting a helper for.
	retryEvery = 3 * time.Millisecond
	// yield is how long a command whose place in the queue was lost waits before it reconnects, so that
	// one whose request was lost starts the next helper.
	yield = 25 * time.Millisecond
	// exitWait is how long a command waits for its own helper's exit once its connection has closed.
	exitWait = 100 * time.Millisecond

	handshakeID uint32 = 1
	requestID   uint32 = 2
)

// frozenAfter is how long a waiting command sees no progress before it replaces the helper: past the
// helper's own bound, so one that does nothing for so long is not running.
func (l sharing) frozenAfter() time.Duration { return l.Turn + 2*time.Second }

// giveUpAfter is how long a waiting command sees no command's turn begin before it reports it.
func (l sharing) giveUpAfter() time.Duration { return 2*l.frozenAfter() + 6*time.Second }

// ShareKnobs is what a test of shared helpers sets, through sharetest. The zero value changes nothing.
type ShareKnobs struct {
	// Idle, Turn and Cores replace the table's limits where they are set.
	Idle, Turn time.Duration
	Cores      int
	// Started is told of each helper a client starts, and of the channel that closes when it has ended.
	Started func(p *os.Process, ended <-chan struct{})
	// BeforeListen runs between taking the lock and listening, BeforeStart between listening and starting
	// the helper, and BeforeJudge before a client judges whether its ended helper had failed to start.
	BeforeListen, BeforeStart, BeforeJudge func()
}

var (
	shareOn    bool
	shareKnobs ShareKnobs
)

// ShareHelpers makes this process's clients share the helpers sharedHelpers names. cmd/feov-record is
// its one caller in the product, so no test binary and no developer tool shares by accident.
func ShareHelpers() { shareOn = true }

// SetShareKnobs sets the knobs of the clients that decide to share from now on, and returns what puts
// them back and turns sharing off.
func SetShareKnobs(k ShareKnobs) (undo func()) {
	shareKnobs = k
	return func() { shareOn, shareKnobs = false, ShareKnobs{} }
}

// shared is one client's use of a shared helper: its name, and the helper this client started, if any.
type shared struct {
	sharing
	c     *Client
	path  string
	args  []string
	base  string // the name: the socket is base.sock and the lock file base.lock
	knobs ShareKnobs
	now   func() time.Time
	child *child // the last helper this client started, until its end is judged
	// served is set once a turn has succeeded.
	served bool
}

// child is a helper this client started.
type child struct {
	cmd   *exec.Cmd
	ended chan struct{} // closed once its exit status is known
	// lock is a descriptor of the lock file it was given, from an open of its own: while it is open that
	// file's inode number names no other file, and it holds no lock.
	lock *os.File
	// stderr is what it writes while starting; the last line is readyLine once it has loaded.
	stderr *os.File
}

const readyLine = "ready\n"

func (ch *child) release() {
	ch.lock.Close()
	ch.stderr.Close()
}

// notShareable is why a helper cannot be shared here, whatever state any helper is in. The client then
// uses a private child, whose own errors stand.
type notShareable struct{ why string }

func (e *notShareable) Error() string { return "no shared helper is possible here: " + e.why }

func notShareableFor(what string, err error) error {
	return &notShareable{why: what + ": " + err.Error()}
}

// NotShared is why this client uses a private child although its process shares helpers: empty when it
// does not, when the helper is not one that is shared, and until a request has decided it.
func (c *Client) NotShared() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.notShared
}

// sharedTurn runs one request on a shared helper, or a handshake alone for OpHandshake. used is false
// when this client has a private child instead.
func (c *Client) sharedTurn(op Op, fields [][]byte) (f Frame, used bool, err error) {
	if c.latched != nil {
		return f, true, c.latched
	}
	if c.share == nil && !c.private {
		if _, ok := sharedHelpers[c.name]; !shareOn || !ok {
			c.private = true
			return f, false, nil
		}
		path, err := c.Locate()
		if err != nil {
			return f, false, nil // a private child's start reports it
		}
		if c.share, err = c.shareAt(path); err != nil {
			return f, false, c.usePrivate(err)
		}
	}
	if c.private {
		return f, false, nil
	}
	f, err = c.share.call(op, fields)
	var no *notShareable
	if errors.As(err, &no) {
		return f, false, c.usePrivate(err)
	}
	if err == nil {
		c.share.served = true
	}
	// A failed start of this client's own helper and an answer no later one would change are returned
	// again by every later call. A deadline is not: another helper may be running by then.
	var e *Error
	if errors.As(err, &e) && e.Handshake && e.Kind != ErrDeadline {
		c.latched = err
	}
	return f, true, err
}

// usePrivate settles this client on a private child for as long as it lives. An err that is no reason
// against sharing is returned, for the caller to report.
func (c *Client) usePrivate(err error) error {
	if c.share != nil {
		c.share.close()
		c.share = nil
	}
	c.private = true
	var no *notShareable
	if !errors.As(err, &no) {
		return err
	}
	c.notShared = no.why
	return nil
}

// shareAt is the shared helper the executable at path would be, or why it cannot be shared here.
func (c *Client) shareAt(path string) (*shared, error) {
	for _, kv := range os.Environ() {
		if name, _, _ := strings.Cut(kv, "="); strings.HasPrefix(name, envPrefix) {
			return nil, &notShareable{why: name + " is set"}
		}
	}
	if why := platformRefusal; why != "" {
		return nil, &notShareable{why: why}
	}
	args, err := c.assetArgs(path)
	if err != nil {
		return nil, err
	}
	s := &shared{sharing: sharedHelpers[c.name], c: c, path: path, args: args, knobs: shareKnobs, now: time.Now}
	if s.knobs.Idle != 0 {
		s.Idle = s.knobs.Idle
	}
	if s.knobs.Turn != 0 {
		s.Turn = s.knobs.Turn
	}
	if s.knobs.Cores != 0 {
		s.Cores = s.knobs.Cores
	}
	if s.base, err = c.sharedBase(path); err != nil {
		return nil, err
	}
	for _, p := range append([]string{s.base}, append(args, path)...) {
		if strings.Contains(p, "\n") {
			return nil, &notShareable{why: fmt.Sprintf("the path %q holds a newline", p)}
		}
	}
	if sock := s.sock(); len(sock) > maxSocketPath {
		return nil, &notShareable{why: fmt.Sprintf("the socket's path %s is %d bytes, over this system's %d", sock, len(sock), maxSocketPath)}
	}
	return s, nil
}

// sharedBase is the name of the helper at path, as a path without its ending in this user's cache
// directory: a hash of everything the helper is started from. Two installs, a rebuild, and another host
// on the same network home never share a name, and a file replaced on disk is a new name.
func (c *Client) sharedBase(path string) (string, error) {
	cache, err := os.UserCacheDir()
	if err != nil {
		return "", notShareableFor("no user cache directory", err)
	}
	host, err := os.Hostname()
	if err != nil {
		return "", notShareableFor("no host name", err)
	}
	h := sha256.New()
	fmt.Fprintf(h, "%q %q %q %q\n", c.name, host, runtime.GOOS+"-"+runtime.GOARCH, c.pins.Digest)
	files := []string{path}
	for _, a := range c.pins.Assets {
		fmt.Fprintf(h, "%q %q\n", a.File, a.SHA256)
		files = append(files, filepath.Join(filepath.Dir(path), a.File))
	}
	for _, f := range files {
		// A file that is not there names itself: the helper refuses to start without it, saying so.
		if p, err := filepath.EvalSymlinks(f); err == nil {
			f = p
		}
		size, at := int64(-1), int64(0)
		if fi, err := os.Stat(f); err == nil {
			size, at = fi.Size(), fi.ModTime().UnixNano()
		}
		fmt.Fprintf(h, "%q %d %d\n", f, size, at)
	}
	return filepath.Join(cache, "feov", "helpers", fmt.Sprintf("%x", h.Sum(nil)[:8])), nil
}

func (s *shared) sock() string { return s.base + ".sock" }
func (s *shared) lock() string { return s.base + ".lock" }

// close lets go of what this client holds of a helper it started. The helper stays.
func (s *shared) close() {
	if s.child != nil {
		s.child.release()
		s.child = nil
	}
}

// displace takes the name from a helper that is not running, so that the next command to find no
// listener starts another. The old one leaves when it runs again and finds the name gone.
func (s *shared) displace() {
	_ = os.Remove(s.sock())
	_ = os.Remove(s.lock())
}

// serveEnv is envServe's value (native/frame/frame.h's share).
func (s *shared) serveEnv() string {
	return fmt.Sprintf("%d %d %d %s\n%s\n%s", s.Idle.Milliseconds(), (s.Turn + turnMargin).Milliseconds(), s.Cores, s.c.pins.Digest, s.path, s.lock())
}

// outcome is how one connection ended without an error to report.
type outcome int

const (
	answered      outcome = iota
	stillWaiting          // no turn yet, and the queue is to be judged again
	lostWaiting           // closed before the turn began
	lostInTheTurn         // closed after it began
)

// call runs one request: it waits for its turn and is served, or reports why not. Every counter and
// clock begins again with the next request.
func (s *shared) call(op Op, fields [][]byte) (Frame, error) {
	var req []byte
	if op != OpHandshake {
		b, err := EncodeFrame(Frame{Version: ProtocolVersion, Op: op, ID: requestID, Fields: fields})
		if err != nil {
			return Frame{}, fmt.Errorf("nativehelper: %s: %w: %s not sent, the helper stays up: %w", s.c.name, ErrRequestTooLarge, op, err)
		}
		req = b
	}
	capture, err := unlinkedTemp("nativehelper-capture-")
	if err != nil {
		return Frame{}, notShareableFor("no capture file", err)
	}
	defer capture.Close()
	w := newWatcher(s.lock(), s.now)
	defer w.close()

	failed, lost := 0, 0
	// judge reports this command's own helper when it ended before it had loaded: at once when it exited,
	// the second time when a signal ended it, since a kill from outside is no reason to fail.
	judge := func() error {
		e, killed := s.failedStart(exitWait)
		if e == nil {
			return nil
		}
		if failed++; killed && failed < 2 {
			return nil
		}
		return e
	}
	for {
		w.look()
		if w.sinceTurn() > s.giveUpAfter() {
			return Frame{}, &Error{Kind: ErrDeadline, Helper: s.c.name, Path: s.path, Op: OpHandshake, Elapsed: w.elapsed(),
				Detail: "no helper has begun a command's turn", Handshake: true}
		}
		if w.sinceProgress() > s.frozenAfter() {
			s.displace()
			w.restart()
		}
		conn, err := net.DialUnix("unix", nil, &net.UnixAddr{Name: s.sock()})
		switch {
		case err == nil:
		case errors.Is(err, syscall.EAGAIN): // the queue is full
			time.Sleep(retryEvery)
			continue
		case errors.Is(err, syscall.ECONNREFUSED), errors.Is(err, fs.ErrNotExist):
			started, err := s.tryStart(judge)
			switch {
			case err != nil:
				return Frame{}, err
			case started:
				w.restart()
			default:
				time.Sleep(retryEvery)
			}
			continue
		default:
			return Frame{}, notShareableFor("connecting to "+s.sock(), err)
		}
		f, how, err := s.exchange(conn, op, req, capture, w)
		conn.Close()
		if err != nil || how == answered {
			return f, err
		}
		switch how {
		case lostWaiting:
			w.restart()
			if err := judge(); err != nil {
				return Frame{}, err
			}
			time.Sleep(yield)
		case lostInTheTurn:
			w.restart()
			own := s.ownEnded(exitWait)
			if own {
				s.close()
			}
			// A helper another command started can die for that command's reasons; one's own cannot.
			if lost++; own && lost >= 2 || lost >= 3 {
				b, dropped := tailOf(capture)
				return Frame{}, &Error{Kind: ErrCrashed, Helper: s.c.name, Path: s.path, Op: op, Elapsed: w.elapsed(), Exit: "ended",
					Stderr: BoundStderr(b, dropped), Detail: fmt.Sprintf("the helper ended during this request %d times", lost)}
			}
		}
	}
}

// ownEnded reports whether the helper this client started has ended, waiting up to wait for it.
func (s *shared) ownEnded(wait time.Duration) bool {
	if s.child == nil {
		return false
	}
	select {
	case <-s.child.ended:
		return true
	default:
	}
	select {
	case <-s.child.ended:
		return true
	case <-time.After(wait):
		return false
	}
}

// failedStart is the error of this client's own helper when it ended before it had loaded and while its
// name was still its own. killed says a signal ended it. Any other end is no failed start: a helper that
// had loaded, or one that left because its name was taken.
func (s *shared) failedStart(wait time.Duration) (e *Error, killed bool) {
	if !s.ownEnded(wait) {
		return nil, false
	}
	if s.knobs.BeforeJudge != nil {
		s.knobs.BeforeJudge()
	}
	defer s.close()
	b, dropped := tailOf(s.child.stderr)
	if bytes.HasSuffix(b, []byte(readyLine)) || !isFileAt(s.child.lock, s.lock()) {
		return nil, false
	}
	ps := s.child.cmd.ProcessState
	return &Error{Kind: ErrCrashed, Helper: s.c.name, Path: s.path, Op: OpHandshake, Exit: ps.String(), Stderr: BoundStderr(b, dropped),
		Detail: "the helper ended while starting", Handshake: true}, !ps.Exited()
}

// exchange waits on conn for this command's turn and is served: the handshake with the capture's
// descriptor beside it, and the request, are sent at once.
func (s *shared) exchange(conn *net.UnixConn, op Op, req []byte, capture *os.File, w *watcher) (Frame, outcome, error) {
	hello, err := EncodeFrame(Frame{Version: ProtocolVersion, Op: OpHandshake, ID: handshakeID})
	if err != nil {
		return Frame{}, 0, err
	}
	if err := sendWithFile(conn, hello, capture); err != nil {
		if closedByPeer(err) {
			return Frame{}, lostWaiting, nil
		}
		return Frame{}, 0, notShareableFor("passing the capture file", err)
	}
	type read struct {
		f   Frame
		err error
	}
	frames := make(chan read, 2)
	go func() {
		for range cap(frames) {
			f, err := ReadFrame(conn)
			frames <- read{f, err}
			if err != nil {
				return
			}
		}
	}()
	// The request is written beside the looking: one larger than the socket's buffer is taken only when
	// the turn comes. A write that fails is the connection closing, which the reader reports.
	go func() {
		if len(req) > 0 {
			_, _ = conn.Write(req)
		}
	}()
	tick := time.NewTicker(lookEvery)
	defer tick.Stop()

	fail := func(op Op, since time.Duration, detail string) error {
		return &Error{Kind: ErrProtocol, Helper: s.c.name, Path: s.path, Op: op, Elapsed: since, Detail: detail, Handshake: op == OpHandshake}
	}
	var r read
	for waiting := true; waiting; {
		select {
		case r = <-frames:
			waiting = false
		case <-tick.C:
			if w.look() || w.sinceProgress() > s.frozenAfter() || w.sinceTurn() > s.giveUpAfter() {
				return Frame{}, stillWaiting, nil
			}
		}
	}
	switch {
	case errors.Is(r.err, errFrame):
		return Frame{}, 0, fail(OpHandshake, w.elapsed(), r.err.Error())
	case r.err != nil:
		return Frame{}, lostWaiting, nil
	}
	if bad := badResponse(r.f, handshakeID, OpHandshake); bad != "" {
		return Frame{}, 0, fail(OpHandshake, w.elapsed(), bad)
	}
	if err := s.c.checkHandshake(r.f, s.path); err != nil {
		var e *Error
		if errors.As(err, &e) {
			e.Handshake = true
		}
		return Frame{}, 0, err
	}
	if req == nil {
		return r.f, answered, nil
	}

	begun, turn := time.Now(), w.clock.ran()
	for serving := true; serving; {
		select {
		case r = <-frames:
			serving = false
		case <-tick.C:
			if w.clock.ran()-turn > s.Turn {
				return Frame{}, 0, &Error{Kind: ErrDeadline, Helper: s.c.name, Path: s.path, Op: op, Elapsed: time.Since(begun)}
			}
		}
	}
	switch {
	case errors.Is(r.err, errFrame):
		return Frame{}, 0, fail(op, time.Since(begun), r.err.Error())
	case r.err != nil:
		return Frame{}, lostInTheTurn, nil
	}
	if bad := badResponse(r.f, requestID, op); bad != "" {
		return Frame{}, 0, fail(op, time.Since(begun), bad)
	}
	return r.f, answered, nil
}

// closedByPeer reports whether a write failed because the helper's end of the connection is gone.
func closedByPeer(err error) bool {
	return errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET) || errors.Is(err, syscall.ENOTCONN)
}

// runClock counts the time this command was running.
type runClock struct {
	now func() time.Time
	at  time.Time
	sum time.Duration
}

func (c *runClock) ran() time.Duration {
	n := c.now()
	c.sum += min(max(n.Sub(c.at), 0), longestLook)
	c.at = n
	return c.sum
}

// watcher is one waiting command's view of the lock file. The helper sets that file's time when a turn
// begins, and another command that takes the name replaces the file. Neither is compared with a clock:
// the watcher notes on its own when it saw a change.
type watcher struct {
	path  string
	clock runClock
	began time.Time
	// held is an open descriptor of the file last seen, so its inode number names no other file while it
	// is compared, and a new file is never taken for a turn of the old one.
	held           *os.File
	at             time.Time // held's modification time when last seen
	turn, progress time.Duration
}

func newWatcher(path string, now func() time.Time) *watcher {
	t := now()
	return &watcher{path: path, clock: runClock{now: now, at: t}, began: t}
}

func (w *watcher) close() {
	if w.held != nil {
		w.held.Close()
		w.held = nil
	}
}

// look looks at the lock file, and reports whether the one last seen is gone or is another file now:
// another command has taken the name from its helper.
func (w *watcher) look() (replaced bool) {
	now := w.clock.ran()
	fi, err := os.Stat(w.path)
	if w.held != nil && (err != nil || !isFile(w.held, fi)) {
		w.close()
		w.progress, replaced = now, true
	}
	if err != nil {
		return replaced
	}
	if w.held == nil {
		if w.held, err = os.Open(w.path); err != nil {
			w.held = nil
			return replaced
		}
		if fi, err = w.held.Stat(); err != nil {
			w.close()
			return replaced
		}
		w.at = fi.ModTime()
		return replaced
	}
	if !fi.ModTime().Equal(w.at) {
		w.at, w.turn, w.progress = fi.ModTime(), now, now
	}
	return replaced
}

// restart begins the wait for progress again; the wait for a turn goes on.
func (w *watcher) restart() { w.progress = w.clock.ran() }

func (w *watcher) sinceTurn() time.Duration     { return w.clock.ran() - w.turn }
func (w *watcher) sinceProgress() time.Duration { return w.clock.ran() - w.progress }

// elapsed is how long the command has waited, the time it was not running included.
func (w *watcher) elapsed() time.Duration { return w.clock.now().Sub(w.began) }

// isFile reports whether fi describes the file f has open.
func isFile(f *os.File, fi fs.FileInfo) bool {
	have, err := f.Stat()
	return err == nil && os.SameFile(have, fi)
}

// isFileAt reports whether the file at path is the one f has open.
func isFileAt(f *os.File, path string) bool {
	fi, err := os.Stat(path)
	return err == nil && isFile(f, fi)
}

// unlinkedTemp is an open temporary file with no name left: it goes with its last descriptor.
func unlinkedTemp(pattern string) (*os.File, error) {
	f, err := os.CreateTemp("", pattern)
	if err != nil {
		return nil, err
	}
	if err := os.Remove(f.Name()); err != nil {
		f.Close()
		return nil, err
	}
	return f, nil
}

// tailOf is the last StderrKeep bytes of f, and how many bytes precede them. It reads by offset, since
// a helper that holds the same open file moves its position.
func tailOf(f *os.File) ([]byte, int64) {
	fi, err := f.Stat()
	if err != nil {
		return nil, 0
	}
	skip := max(fi.Size()-StderrKeep, 0)
	b := make([]byte, fi.Size()-skip)
	n, _ := f.ReadAt(b, skip)
	return b[:n], skip
}
