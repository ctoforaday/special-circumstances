package nativehelper

import (
	"errors"
	"fmt"
	"strings"
	"time"
)

// The five ways a helper fails, each a distinct error a caller matches with errors.Is. None of
// them ever comes back as an empty result: a missing helper is not a page with no text.
var (
	// ErrAbsent: no executable at the looked-up path, or NATIVE_HELPER_DIR set to none or empty.
	ErrAbsent = errors.New("helper-absent")
	// ErrDigestMismatch: the handshake reported another source digest, or this binary pins no
	// sha256 for one of the helper's assets on its arch.
	ErrDigestMismatch = errors.New("helper-digest-mismatch")
	// ErrCrashed: the helper's stream ended or the process exited during a request; a shared helper's
	// during each try of it, or while this client's own was starting.
	ErrCrashed = errors.New("helper-crashed")
	// ErrDeadline: a request overran its deadline, and the helper is ended: a private child by its client,
	// a shared one by its own timer, or by a waiting command that takes its name when it is not running.
	// Also no command's turn on a shared helper began for long (sharing.giveUpAfter).
	ErrDeadline = errors.New("helper-deadline")
	// ErrProtocol: a frame the client refuses, or a protocol version other than ProtocolVersion.
	ErrProtocol = errors.New("helper-protocol")
)

// ErrRequestTooLarge is a request the client refuses to send: its frame exceeds MaxPayload or
// MaxFields. It is none of the five failures: nothing is written, and the helper, private or shared,
// stays up.
var ErrRequestTooLarge = errors.New("request-too-large")

// Error carries the details each failure names. Kind is one of the five sentinels above.
type Error struct {
	Kind   error
	Helper string
	// Path is the executable looked up (ErrAbsent) or run.
	Path string
	// Want and Got are the compiled and reported source digest (ErrDigestMismatch); both are empty
	// for an asset with no pin on the arch.
	Want, Got string
	// What names the compared value: "source digest", or an asset's file name and arch.
	What string
	// Exit is the process's exit status (ErrCrashed), or "ended" for a shared helper lost during a
	// request, whose status only the command that started it learns.
	Exit string
	// Stderr is the helper's stderr (ErrCrashed): the capture of the request it died in, then what a
	// private child wrote to the stderr pipe, each its last StderrKeep bytes. A shared helper's is the
	// capture alone, or what it wrote while starting; never another command's.
	Stderr []byte
	// Op and Elapsed name the request (ErrDeadline, ErrCrashed, ErrProtocol).
	Op      Op
	Elapsed time.Duration
	// Detail is the rest: the lookup rule, the decoder's complaint.
	Detail string
	// Handshake is set when no helper came up for this client: the failure came before a handshake was
	// accepted. The client has latched it, unless it is the deadline of waiting for a shared helper.
	Handshake bool
}

func (e *Error) Is(target error) bool { return target == e.Kind }

func (e *Error) Error() string {
	var b strings.Builder
	fmt.Fprintf(&b, "%s: %s", e.Kind, e.Helper)
	switch e.Kind {
	case ErrAbsent:
		if e.Path != "" {
			fmt.Fprintf(&b, ": no executable at %s", e.Path)
		}
	case ErrDigestMismatch:
		if e.Want == "" {
			fmt.Fprintf(&b, " at %s: no %s pinned", e.Path, e.What)
		} else {
			fmt.Fprintf(&b, " at %s: %s %s, this binary was built for %s", e.Path, e.What, e.Got, e.Want)
		}
	case ErrCrashed:
		fmt.Fprintf(&b, " at %s: %s during %s (%s)", e.Path, e.Exit, e.Op, e.Elapsed.Round(time.Millisecond))
	case ErrDeadline:
		fmt.Fprintf(&b, " at %s: %s ran %s, over the deadline; ended", e.Path, e.Op, e.Elapsed.Round(time.Millisecond))
	case ErrProtocol:
		fmt.Fprintf(&b, " at %s: %s", e.Path, e.Op)
	}
	if e.Detail != "" {
		fmt.Fprintf(&b, " — %s", e.Detail)
	}
	if len(e.Stderr) > 0 {
		fmt.Fprintf(&b, "\nhelper stderr:\n%s", strings.TrimRight(string(e.Stderr), "\n"))
	}
	return b.String()
}

// OpError is an op that ran and refused (StatusOpError, StatusUnknownOp). The helper is healthy
// and stays up; it is none of the five failures.
type OpError struct {
	Helper  string
	Op      Op
	Status  Status
	Message string
	Stderr  []byte
}

func (e *OpError) Error() string {
	return fmt.Sprintf("%s: %s: %s: %s", e.Helper, e.Op, e.Status, e.Message)
}
