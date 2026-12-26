package nativehelper

import (
	"errors"
	"net"
	"os"
)

// platformRefusal is why no helper is shared on this system. Every command here has a private child.
const platformRefusal = "Windows has no shared helper"

// maxSocketPath is not reached: platformRefusal is asked first, as for the functions below.
const maxSocketPath = 0

func (s *shared) tryStart(func() error) (bool, error) {
	return false, &notShareable{why: platformRefusal}
}

func (s *shared) displace(*os.File) {}

func sendWithFile(*net.UnixConn, []byte, *os.File) error { return errors.ErrUnsupported }
