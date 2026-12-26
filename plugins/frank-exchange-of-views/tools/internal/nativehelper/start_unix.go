//go:build unix

package nativehelper

import (
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"time"
)

// platformRefusal is why no helper is shared on this system, or empty.
const platformRefusal = ""

// maxSocketPath is the longest path a socket can have here: 107 bytes on Linux, 103 on macOS.
const maxSocketPath = len(syscall.RawSockaddrUnix{}.Path) - 1

// SetShareKnobs sets the knobs of the clients that decide to share from now on, and returns what puts
// them back and turns sharing off.
func SetShareKnobs(k ShareKnobs) (undo func()) {
	shareKnobs = k
	return func() { shareOn, shareKnobs = false, ShareKnobs{} }
}

// serveEnv is envServe's value (native/frame/frame.h's share).
func (s *shared) serveEnv() string {
	return fmt.Sprintf("%d %d %d %s\n%s", s.Idle.Milliseconds(), (s.Turn + turnMargin).Milliseconds(), s.Cores, s.c.pins.Digest, s.lock())
}

// tryStart starts the helper when no process holds its name, and reports whether it did. judge is asked
// first about the last helper this client started, and its error is returned. Every error of making the
// directory, the lock, the socket or the process is a reason why no helper can be shared here.
func (s *shared) tryStart(judge func() error) (bool, error) {
	dir := filepath.Dir(s.base)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return false, notShareableFor("making "+dir, err)
	}
	if err := os.Chmod(dir, 0o700); err != nil {
		return false, notShareableFor("making "+dir+" private", err)
	}
	lock, err := os.OpenFile(s.lock(), os.O_RDWR|os.O_CREATE, 0o600)
	if errors.Is(err, os.ErrNotExist) {
		return false, nil // the directory was deleted after it was made
	}
	if err != nil {
		return false, notShareableFor("opening the lock file", err)
	}
	defer lock.Close()
	if err := flock(lock); errors.Is(err, syscall.EWOULDBLOCK) {
		return false, nil
	} else if err != nil {
		return false, notShareableFor("locking "+s.lock(), err)
	}
	if err := judge(); err != nil {
		return false, err
	}
	// Opened a second time and not dup'd, which would keep the lock held. It is the locked file unless the
	// name was given to another between opening that and locking it.
	held, err := os.Open(s.lock())
	if errors.Is(err, os.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, notShareableFor("opening the lock file again", err)
	}
	if fi, err := held.Stat(); err != nil || !isFile(lock, fi) {
		held.Close()
		return false, nil
	}
	ch, err := s.startWith(lock)
	if err != nil {
		held.Close()
		return false, err
	}
	ch.lock = held
	s.close()
	s.child = ch
	if s.knobs.Started != nil {
		s.knobs.Started(s.c, ch.cmd.Process, ch.ended)
	}
	return true, nil
}

// displace takes the name from a helper that is not running, so that the next command to find no listener
// starts another. The old one leaves when it runs again and finds the name gone. held is the lock file as
// this command last saw it, nil for none. Every command that waited judges the helper at about the same moment, so the
// name may have gone to a new helper since: a file that is not held stays. The look and the removal are
// one step among commands, under a lock on the directory; one that finds it taken leaves the name to the
// command that has it.
func (s *shared) displace(held *os.File) {
	dir, err := os.Open(filepath.Dir(s.base))
	if err != nil {
		return
	}
	defer dir.Close()
	// A file system that locks no directory leaves the look alone, which at worst costs one more start.
	if err := flock(dir); errors.Is(err, syscall.EWOULDBLOCK) {
		return
	}
	// Without a lock file, somebody deleted it, and the socket alone is left to remove.
	if _, err := os.Lstat(s.lock()); err == nil && (held == nil || !isFileAt(held, s.lock())) {
		return
	}
	_ = os.Remove(s.sock())
	_ = os.Remove(s.lock())
}

// startWith listens on the name whose lock is held and starts the helper with both. The helper runs in a
// session of its own, so what ends the command's process group does not end it, with nothing of the
// command's environment and no descriptor but its own.
func (s *shared) startWith(lock *os.File) (*child, error) {
	if s.knobs.BeforeListen != nil {
		s.knobs.BeforeListen()
	}
	_ = os.Remove(s.sock())
	l, err := net.ListenUnix("unix", &net.UnixAddr{Name: s.sock()})
	if err != nil {
		return nil, notShareableFor("listening on "+s.sock(), err)
	}
	l.SetUnlinkOnClose(false) // the socket is the helper's from here on
	defer l.Close()
	lf, err := l.File()
	if err != nil {
		return nil, notShareableFor("handing over the socket", err)
	}
	defer lf.Close()
	stderr, err := unlinkedTemp("nativehelper-start-")
	if err != nil {
		return nil, notShareableFor("no file for the helper's stderr", err)
	}
	if s.knobs.BeforeStart != nil {
		s.knobs.BeforeStart()
	}
	cmd := exec.Command(s.path, s.args...)
	cmd.Dir = "/"
	cmd.Env = []string{envServe + "=" + s.serveEnv()}
	cmd.Stderr = stderr
	cmd.ExtraFiles = []*os.File{lf, lock} // descriptors 3 and 4
	cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	if err := cmd.Start(); err != nil {
		stderr.Close()
		return nil, notShareableFor("starting "+s.path, err)
	}
	ch := &child{cmd: cmd, ended: make(chan struct{}), stderr: stderr}
	// A command that lives on collects its helper's exit, and knows that it is its own that ended.
	go func() {
		_ = cmd.Wait()
		close(ch.ended)
	}()
	return ch, nil
}

// flock takes the lock on f without waiting; EWOULDBLOCK means that another open file holds it. It is
// flock(2) itself, which gofrs/flock takes too, because the locked descriptor is handed to the helper and
// gofrs does not give its own away.
func flock(f *os.File) error {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if !errors.Is(err, syscall.EINTR) {
			return err
		}
		time.Sleep(time.Millisecond)
	}
}

// sendWithFile writes b on conn with f's descriptor beside it.
func sendWithFile(conn *net.UnixConn, b []byte, f *os.File) error {
	_, _, err := conn.WriteMsgUnix(b, syscall.UnixRights(int(f.Fd())), nil)
	return err
}
