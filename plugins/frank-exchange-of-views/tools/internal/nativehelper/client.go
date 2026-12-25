// Package nativehelper runs a native helper executable (feov-ocr, feov-embed) and speaks the frame
// protocol to it: locate, start, handshake, one request at a time under a deadline, and a named error
// for every way that can fail.
//
// A client's helper is one of two. A PRIVATE CHILD (this file) is started by its client, answers it
// alone over a pipe, and ends with it. A SHARED HELPER (shared.go) is started by whichever command first
// finds none, answers every command of this user over a socket, and ends itself. feov-record shares the
// helpers shared.go's table names; any other process, and any other helper, has a private child.
//
// A helper is built from native/<helper>/ with native/frame/'s codec. The client accepts a helper
// only when its handshake reports the source digest compiled into this binary (digest_gen.go),
// so a helper built from other sources is refused, never run.
//
// The client starts a helper with two arguments per line of its ASSETS file, in that file's order:
// the path of the installed file beside the helper, and the sha256 this binary pins for it. The
// helper hashes the file's bytes and refuses to start unless they match the
// pin, before it parses them; it is the one check of an asset, and the source digest is what
// shows the helper running it is one built from the sources that make it.
package nativehelper

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"sync"
	"time"
)

const (
	// EnvDir names the one directory a helper is looked up in. `none` means no helper. Unset,
	// the helper is looked up beside the running executable. The name has no FEOV_ prefix: the
	// agent sessions' environment sweep unsets every FEOV_ variable before a test.
	EnvDir = "NATIVE_HELPER_DIR"
	// EnvCapture names the file a private child points fd 1 and fd 2 at during a request. The client
	// owns it, so a request that crashes the helper still leaves its stderr readable. A shared helper is
	// passed an open descriptor of such a file with each request, and never a name.
	EnvCapture = "NATIVE_HELPER_CAPTURE"
	// EnvSelftestStdout set to 1 makes a native/frame helper write to stdout outside any request:
	// before the first and after each response, as selftest-stdout writes during one. A test sets
	// it to show those writes reach stderr, never the frame stream.
	EnvSelftestStdout = "NATIVE_HELPER_SELFTEST_STDOUT"
	// DefaultDeadline bounds one request to a private child, the handshake included, from the moment its
	// frame is written. Every request the client sends is sized to finish in a quarter of it. A shared
	// helper's requests are bounded by its turn (sharing.Turn).
	DefaultDeadline = 120 * time.Second
	// closeGrace is how long Close waits for a private child to exit on stdin EOF before killing it.
	closeGrace = 2 * time.Second
)

// Pins is what this binary was built to accept from one helper: its source digest, and the
// sha256 of each extra asset its ASSETS file names, which the helper is started with.
type Pins struct {
	Digest string
	Assets []AssetPin
}

// AssetPin is one ASSETS line: the installed file, and its sha256.
type AssetPin struct {
	File, SHA256 string
}

// EnginePins is feov-ocr's engine identity, read by nativedigest from native/feov-ocr/PINS.txt.
type EnginePins struct {
	Tesseract      string
	Leptonica      string
	EngTraineddata string
}

// Response is an op's answer: its status, its result fields, and the helper's stderr captured
// during the request.
type Response struct {
	Status Status
	Result [][]byte
	Stderr []byte
}

// Client is one command's use of one helper. A private child is spawned on first use and re-spawned after
// a failed request; a shared helper is connected to anew for each request, and started when none runs.
// Requests are serialised; no deadline counts the wait for the client's own lock, nor a shared helper's
// queue.
type Client struct {
	name     string
	pins     Pins
	deadline time.Duration
	exeDir   func() (string, error)

	mu      sync.Mutex
	proc    *process // the private child
	latched error
	// share is the shared helper this client uses, once a request has found that it can. private is set
	// once it is settled that this client has a private child, and notShared is why, when its process
	// shares helpers and this one could not be.
	share     *shared
	private   bool
	notShared string
}

// HelperDigest returns the compiled-in source digest for helper, or empty if unknown.
func HelperDigest(helper string) string {
	return helpers[helper].Digest
}

// HelperAssets returns the asset sha256s for helper, in its ASSETS order.
func HelperAssets(helper string) []string {
	var res []string
	for _, a := range helpers[helper].Assets {
		res = append(res, a.SHA256)
	}
	return res
}

// IsAbsent reports whether err means no helper came up (helper-absent,
// helper-digest-mismatch, or a failure before the handshake completed).
func IsAbsent(err error) bool {
	var ne *Error
	if errors.As(err, &ne) {
		return ne.Kind == ErrAbsent || ne.Kind == ErrDigestMismatch || ne.Handshake
	}
	return false
}

// Helpers returns the sorted names of helpers this binary carries pins for.
func Helpers() []string {
	names := make([]string, 0, len(helpers))
	for name := range helpers {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
}

// New is the client for a helper this binary has pins for.
func New(helper string) (*Client, error) {
	pins, ok := helpers[helper]
	if !ok {
		return nil, fmt.Errorf("nativehelper: this binary carries no pins for a helper named %q", helper)
	}
	return newClient(helper, pins), nil
}

// NewBeside returns a client that locates the helper beside recordBin instead of beside the
// current process's executable.
func NewBeside(helper, recordBin string) (*Client, error) {
	pins, ok := helpers[helper]
	if !ok {
		return nil, fmt.Errorf("nativehelper: this binary carries no pins for a helper named %q", helper)
	}
	c := newClient(helper, pins)
	c.exeDir = func() (string, error) {
		abs := recordBin
		if a, err := filepath.Abs(recordBin); err == nil {
			abs = a
		}
		if p, err := filepath.EvalSymlinks(abs); err == nil {
			return filepath.Dir(p), nil
		}
		return filepath.Dir(abs), nil
	}
	return c, nil
}

func newClient(name string, pins Pins) *Client {
	return &Client{name: name, pins: pins, deadline: DefaultDeadline, exeDir: executableDir}
}

func executableDir() (string, error) {
	p, err := os.Executable()
	if err != nil {
		return "", err
	}
	return resolvedDir(p)
}

// resolvedDir is the directory of the file p names once every symlink on the way is followed: an
// executable started through a link finds its helper beside the file the link names, never beside
// the link. os.Executable already resolves on Linux; on macOS and Windows it can return the link.
func resolvedDir(p string) (string, error) {
	p, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "", err
	}
	return filepath.Dir(p), nil
}

// Locate is the path the helper is looked up at: under NATIVE_HELPER_DIR when it is set, and only
// there; otherwise beside the running executable. It is ErrAbsent when no executable is there,
// and when NATIVE_HELPER_DIR is set to none or to the empty string.
func (c *Client) Locate() (string, error) {
	exe := c.name
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	if dir, set := os.LookupEnv(EnvDir); set {
		switch dir {
		case "none":
			return "", &Error{Kind: ErrAbsent, Helper: c.name, Detail: EnvDir + "=none runs without a helper"}
		case "":
			return "", &Error{Kind: ErrAbsent, Helper: c.name,
				Detail: EnvDir + " is set to the empty string; set it to the directory holding the helper, or to none"}
		}
		p := filepath.Join(dir, exe)
		if why := notExecutable(p); why != "" {
			return "", &Error{Kind: ErrAbsent, Helper: c.name, Path: p,
				Detail: why + "; " + EnvDir + " is set, and it is the only directory looked in"}
		}
		return p, nil
	}
	dir, err := c.exeDir()
	if err != nil {
		return "", &Error{Kind: ErrAbsent, Helper: c.name, Detail: "cannot find the running executable: " + err.Error()}
	}
	p := filepath.Join(dir, exe)
	if why := notExecutable(p); why != "" {
		return "", &Error{Kind: ErrAbsent, Helper: c.name, Path: p, Detail: why}
	}
	return p, nil
}

// notExecutable says why p is not an executable file, or is empty when it is one. On Windows a
// regular file under the .exe name is executable; elsewhere it needs an execute bit.
func notExecutable(p string) string {
	fi, err := os.Stat(p)
	switch {
	case err != nil:
		return "no such file"
	case !fi.Mode().IsRegular():
		return "not a regular file"
	case runtime.GOOS != "windows" && fi.Mode().Perm()&0o111 == 0:
		return "a file without an execute bit"
	}
	return ""
}

// Start brings the helper up. A private child is spawned and its handshake run, unless it is already up;
// a handshake that fails latches its error, so every later call returns it and nothing is spawned again.
// On a shared helper it is one turn with a handshake and no request, starting the helper when none runs,
// and what is latched is a failed start of this client's own helper and an answer it cannot accept.
func (c *Client) Start() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, used, err := c.sharedTurn(OpHandshake, nil); used || err != nil {
		return err
	}
	return c.start()
}

func (c *Client) start() error {
	if c.latched != nil {
		return c.latched
	}
	path, err := c.Locate()
	if err != nil {
		if c.proc != nil {
			_ = c.proc.close(c.name)
			c.proc = nil
		}
		return err
	}
	if c.proc != nil {
		if c.proc.path == path {
			return nil
		}
		_ = c.proc.close(c.name)
		c.proc = nil
	}
	args, err := c.assetArgs(path)
	if err != nil {
		c.latched = err
		return err
	}
	p, err := spawn(path, args)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return &Error{Kind: ErrAbsent, Helper: c.name, Path: path, Detail: err.Error()}
		}
		c.latched = &Error{Kind: ErrCrashed, Helper: c.name, Path: path, Op: OpHandshake, Exit: "did not start", Detail: err.Error(), Handshake: true}
		return c.latched
	}
	if err := c.handshake(p); err != nil {
		p.kill()
		var e *Error
		if errors.As(err, &e) {
			e.Handshake = true
		}
		c.latched = err
		return err
	}
	c.proc = p
	return nil
}

// assetArgs is the helper's arguments: for each asset, its path beside the helper at path and
// its pin. An asset with no sha256 is ErrDigestMismatch, and nothing is spawned.
func (c *Client) assetArgs(path string) ([]string, error) {
	var args []string
	for _, a := range c.pins.Assets {
		if a.SHA256 == "" {
			return nil, &Error{Kind: ErrDigestMismatch, Helper: c.name, Path: path, What: a.File + " sha256",
				Detail: "this binary pins no sha256 for " + a.File + ", so the helper is not started", Handshake: true}
		}
		args = append(args, filepath.Join(filepath.Dir(path), a.File), a.SHA256)
	}
	return args, nil
}

func (c *Client) handshake(p *process) error {
	f, err := c.exchange(p, OpHandshake, nil)
	if err != nil {
		return err
	}
	return c.checkHandshake(f, p.path)
}

// checkHandshake holds a handshake's response, from the helper at path, to the source digest this
// binary accepts.
func (c *Client) checkHandshake(f Frame, path string) error {
	if Status(f.Fields[0][0]) != StatusOK {
		return &Error{Kind: ErrProtocol, Helper: c.name, Path: path, Op: OpHandshake,
			Detail: "handshake status " + Status(f.Fields[0][0]).String(), Stderr: f.Fields[1]}
	}
	result := f.Fields[2:]
	if len(result) != 1 {
		return &Error{Kind: ErrProtocol, Helper: c.name, Path: path, Op: OpHandshake,
			Detail: fmt.Sprintf("handshake carries %d fields, want the source digest alone", len(result))}
	}
	if got := string(result[0]); got != c.pins.Digest {
		return &Error{Kind: ErrDigestMismatch, Helper: c.name, Path: path, What: "source digest", Want: c.pins.Digest, Got: got}
	}
	return nil
}

// Do sends one request and returns its response. A helper failure is one of the five errors. A private
// child is then killed, the request is not retried, and the next one spawns a fresh child. A request lost
// with a shared helper is sent again, once or twice (shared.call), before it fails, and the client ends no
// shared helper. An op that ran and refused returns its response and an *OpError. A request over the
// frame's bounds is ErrRequestTooLarge: nothing is sent, and the helper stays up.
func (c *Client) Do(op Op, fields ...[]byte) (Response, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	f, used, err := c.sharedTurn(op, fields)
	if err != nil {
		return Response{}, err
	}
	if !used {
		if err := c.start(); err != nil {
			return Response{}, err
		}
		if f, err = c.exchange(c.proc, op, fields); err != nil {
			if !errors.Is(err, ErrRequestTooLarge) {
				c.proc = nil
			}
			return Response{}, err
		}
	}
	r := Response{Status: Status(f.Fields[0][0]), Stderr: f.Fields[1], Result: f.Fields[2:]}
	if r.Status != StatusOK {
		msg := ""
		if len(r.Result) > 0 {
			msg = string(r.Result[0])
		}
		return r, &OpError{Helper: c.name, Op: op, Status: r.Status, Message: msg, Stderr: r.Stderr}
	}
	return r, nil
}

// Close ends a private child: stdin closes, the child has two seconds to exit, then it is killed. It
// returns an error when the child did not exit cleanly on its own. A shared helper stays for the next
// command, and ends itself.
func (c *Client) Close() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.share != nil {
		c.share.close()
	}
	p := c.proc
	c.proc = nil
	if p == nil {
		return nil
	}
	return p.close(c.name)
}

// Running reports whether this client's private child is up, or a shared helper has served it.
func (c *Client) Running() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.proc != nil || c.share != nil && c.share.served
}

// KillProcessForTest kills the running private child without clearing c.proc, simulating a crash.
func (c *Client) KillProcessForTest() {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.proc != nil {
		c.proc.kill()
	}
}

// exchange writes one request and reads its response under the deadline, and checks the frame:
// the protocol version, the echoed id and op, the status and stderr fields. Any failure kills p,
// except a request over the frame's bounds, which is refused before anything is written.
func (c *Client) exchange(p *process, op Op, fields [][]byte) (Frame, error) {
	b, err := EncodeFrame(Frame{Version: ProtocolVersion, Op: op, ID: p.id + 1, Fields: fields})
	if err != nil {
		return Frame{}, fmt.Errorf("nativehelper: %s: %w: %s not sent, the helper stays up: %w", c.name, ErrRequestTooLarge, op, err)
	}
	p.id++
	// The capture holds the previous request's diagnostics until the helper truncates it at this
	// request's start; a helper that dies before then must not report them as this request's.
	p.captureStale = nil
	if err := os.Truncate(p.capture(), 0); err != nil && !errors.Is(err, fs.ErrNotExist) {
		p.captureStale = err
	}
	type result struct {
		f     Frame
		err   error
		wrote bool
	}
	ch := make(chan result, 1)
	start := time.Now()
	timer := time.NewTimer(c.deadline)
	defer timer.Stop()
	go func() {
		if _, err := p.stdin.Write(b); err != nil {
			ch <- result{err: err}
			return
		}
		f, err := ReadFrame(p.frames)
		ch <- result{f: f, err: err, wrote: true}
	}()
	var r result
	select {
	case r = <-ch:
	case <-timer.C:
		p.kill()
		<-ch
		return Frame{}, &Error{Kind: ErrDeadline, Helper: c.name, Path: p.path, Op: op, Elapsed: time.Since(start)}
	}
	elapsed := time.Since(start)
	if r.err != nil {
		if errors.Is(r.err, errFrame) {
			p.kill()
			return Frame{}, &Error{Kind: ErrProtocol, Helper: c.name, Path: p.path, Op: op, Elapsed: elapsed, Detail: r.err.Error()}
		}
		exit, stderr := p.reap()
		detail := "the helper's frame stream ended"
		if !r.wrote {
			detail = "the request could not be written: " + r.err.Error()
		} else if r.err != io.EOF {
			detail = "reading the response: " + r.err.Error()
		}
		return Frame{}, &Error{Kind: ErrCrashed, Helper: c.name, Path: p.path, Op: op, Elapsed: elapsed, Exit: exit, Stderr: stderr, Detail: detail}
	}
	f := r.f
	bad := badResponse(f, p.id, op)
	if bad != "" {
		p.kill()
		return Frame{}, &Error{Kind: ErrProtocol, Helper: c.name, Path: p.path, Op: op, Elapsed: elapsed, Detail: bad}
	}
	return f, nil
}

// badResponse says what makes f no response to request id of op, or is empty when it is one: the
// protocol version, the echoed id and op, the status and stderr fields.
func badResponse(f Frame, id uint32, op Op) string {
	switch {
	case f.Version != ProtocolVersion:
		return fmt.Sprintf("protocol version %d, this binary speaks %d", f.Version, ProtocolVersion)
	case f.ID != id:
		return fmt.Sprintf("response id %d to request %d", f.ID, id)
	case f.Op != op:
		return fmt.Sprintf("response op %s to a %s request", f.Op, op)
	case len(f.Fields) < 2 || len(f.Fields[0]) != 1:
		return "response without its status and stderr fields"
	case Status(f.Fields[0][0]) > StatusUnknownOp:
		return "response status " + Status(f.Fields[0][0]).String() + ", which the protocol does not define"
	}
	return ""
}

// process is one private child.
type process struct {
	path    string
	cmd     *exec.Cmd
	stdin   *os.File
	frames  *os.File
	stderr  *tail
	dir     string
	done    chan struct{}
	waitErr error
	id      uint32
	// captureStale is why the capture could not be cleared before the request in flight; reap
	// then reports that instead of reading it.
	captureStale error
}

// capture is the file the helper points fd 1 and fd 2 at during a request.
func (p *process) capture() string { return filepath.Join(p.dir, "capture") }

func spawn(path string, args []string) (*process, error) {
	dir, err := os.MkdirTemp("", "nativehelper-")
	if err != nil {
		return nil, err
	}
	inR, inW, err := os.Pipe()
	if err != nil {
		os.RemoveAll(dir)
		return nil, err
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		inR.Close()
		inW.Close()
		os.RemoveAll(dir)
		return nil, err
	}
	p := &process{path: path, stdin: inW, frames: outR, stderr: &tail{}, dir: dir, done: make(chan struct{})}
	p.cmd = exec.Command(path, args...)
	p.cmd.Stdin = inR
	p.cmd.Stdout = outW
	p.cmd.Stderr = p.stderr
	p.cmd.Env = append(os.Environ(), EnvCapture+"="+p.capture())
	p.cmd.WaitDelay = closeGrace
	err = p.cmd.Start()
	inR.Close()
	outW.Close()
	if err != nil {
		inW.Close()
		outR.Close()
		os.RemoveAll(dir)
		return nil, err
	}
	go func() {
		p.waitErr = p.cmd.Wait()
		close(p.done)
	}()
	return p, nil
}

// reap waits for an exiting helper (killing it after the grace period) and returns its exit
// status and its stderr: the capture file of the request it died in, then what it wrote to the
// stderr pipe, each bounded by BoundStderr. The pipe comes last and is bounded on its own, so a
// request that flooded its capture cannot push out the helper's last words.
func (p *process) reap() (string, []byte) {
	select {
	case <-p.done:
	case <-time.After(closeGrace):
		_ = p.cmd.Process.Kill()
		<-p.done
	}
	var b bytes.Buffer
	if p.captureStale != nil {
		fmt.Fprintf(&b, "nativehelper: the capture file was not read: clearing it before the request failed: %v\n", p.captureStale)
	} else if capture, dropped, err := readTail(p.capture()); err == nil {
		b.Write(BoundStderr(capture, dropped))
	}
	b.Write(p.stderr.Bytes())
	p.release()
	return p.cmd.ProcessState.String(), b.Bytes()
}

// readTail reads the last StderrKeep bytes of the file at path, and how many bytes precede them.
func readTail(path string) ([]byte, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, 0, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, 0, err
	}
	skip := max(fi.Size()-StderrKeep, 0)
	if _, err := f.Seek(skip, io.SeekStart); err != nil {
		return nil, 0, err
	}
	b, err := io.ReadAll(io.LimitReader(f, StderrKeep))
	return b, skip, err
}

func (p *process) kill() {
	_ = p.cmd.Process.Kill()
	<-p.done
	p.release()
}

func (p *process) release() {
	p.stdin.Close()
	p.frames.Close()
	os.RemoveAll(p.dir)
}

func (p *process) close(name string) error {
	p.stdin.Close()
	select {
	case <-p.done:
		p.release()
		if p.waitErr != nil {
			return fmt.Errorf("nativehelper: %s exited on stdin EOF with %v", name, p.waitErr)
		}
		return nil
	case <-time.After(closeGrace):
		p.kill()
		return fmt.Errorf("nativehelper: %s did not exit within %s of stdin EOF; killed", name, closeGrace)
	}
}

// tail keeps the last StderrKeep bytes written to it, and counts the bytes it dropped.
type tail struct {
	mu      sync.Mutex
	buf     []byte
	dropped int64
}

func (t *tail) Write(b []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, b...)
	if len(t.buf) > StderrKeep {
		t.dropped += int64(len(t.buf) - StderrKeep)
		t.buf = append([]byte(nil), t.buf[len(t.buf)-StderrKeep:]...)
	}
	return len(b), nil
}

// Bytes is what the tail kept, bounded by BoundStderr.
func (t *tail) Bytes() []byte {
	t.mu.Lock()
	defer t.mu.Unlock()
	return BoundStderr(append([]byte(nil), t.buf...), t.dropped)
}
