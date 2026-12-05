// Package progpath names a plugin's program by the path it runs at: the file of that name in the
// directory of the running executable.
//
// A plugin installs all its programs into one folder, so the one rule names the running binary
// itself and every sibling, in whatever layout the plugin is installed. Text a binary prints for
// someone to run — a refusal's remedy, a hook message, a help example, the reply line telepathy
// send delivers into another session — names the program through Of. A bare name is resolved by
// whatever PATH the reader's shell has, and reaches whichever copy PATH finds first, or none:
// today both harnesses put a plugin's bin/ folder on PATH, and a folder outside PATH, or another
// plugin's copy ahead of it, turns the same bare name into another program or no program. The
// path is right in either case.
package progpath

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/shared/buildid"
)

// TestDir is the directory Of names every program in inside a test binary. There os.Executable is
// the test binary in the build cache, a different directory on every build, and no golden could
// hold it; a fixed directory keeps every printed command stable while the program's name in it
// stays under test. The value is a forward-slash path on every platform for the same reason.
const TestDir = "/plugin-dir"

// unlocated stands in for the directory when the running executable cannot be located (no /proc on
// Linux): the command still names the program and where it lives, and it cannot run as a bare name
// that PATH resolves to some other copy. It is not quoted: it is a description, not a path.
const unlocated = "<the folder of this program>"

// Of is the path of the program name — its basename without any platform suffix — beside the
// running executable, written as Word writes it.
func Of(name string) string {
	if testing.Testing() {
		return TestDir + "/" + name
	}
	return of(name, os.Executable, runtime.GOOS)
}

// of is Of with the executable's locator and the platform injected.
func of(name string, executable func() (string, error), goos string) string {
	name = buildid.ExeNameOn(goos, name)
	exe, err := executable()
	if err != nil || exe == "" {
		return unlocated + "/" + name
	}
	// A link's own folder holds no siblings: the program is named beside the file the link names.
	// os.Executable already resolves on Linux; on macOS and Windows it can return the link.
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return word(filepath.Join(filepath.Dir(exe), name), goos)
}

// Word is the path p written as one word of the shells a command is printed for, on this platform,
// by the rule word states.
func Word(p string) string { return word(p, runtime.GOOS) }

// word is p as one shell word for goos.
//
// The shells are Bash — the shell an agent's Bash tool runs, Git Bash on Windows — and, on
// Windows, PowerShell. On Windows every backslash becomes a forward slash, which both shells and
// Windows itself read as a separator, and which Bash would otherwise read as an escape. The path is
// then quoted for a POSIX shell only when it holds a byte the shell would read: an ordinary install
// path is printed bare, and runs as printed in both shells. A quoted path runs as printed in Bash;
// PowerShell runs it with `& ` before it. cmd.exe is not a target.
func word(p, goos string) string {
	if goos == "windows" {
		p = strings.ReplaceAll(p, `\`, "/")
	}
	return quote(p)
}

// safe holds every byte a POSIX shell reads literally in a word.
const safe = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789_-./:+@%,="

// quote returns p as one POSIX shell word: unchanged when every byte is safe, else single-quoted,
// with each embedded single quote closed, escaped and reopened.
func quote(p string) string {
	if p != "" && strings.Trim(p, safe) == "" {
		return p
	}
	return "'" + strings.ReplaceAll(p, "'", `'\''`) + "'"
}
