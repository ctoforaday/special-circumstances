package progpath

import (
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// INSIDE A TEST BINARY every program is named in TestDir, so a golden holding a printed command is
// the same on every build and every platform, and the program's own name is still asserted.
func TestOfInATestBinaryNamesTheProgramInTestDir(t *testing.T) {
	if got, want := Of("telepathy"), "/plugin-dir/telepathy"; got != want {
		t.Errorf("Of(telepathy) = %q, want %q", got, want)
	}
}

// THE SIBLING BESIDE THE RUNNING EXECUTABLE, whatever the executable is called: a hook names the
// record tool in its own folder, and a binary naming itself gets its own path back.
func TestOfNamesTheProgramBesideTheExecutable(t *testing.T) {
	dir := t.TempDir()
	exe := filepath.Join(dir, "gray-area-capture")
	if err := os.WriteFile(exe, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	dir, err := filepath.EvalSymlinks(dir) // a temp dir behind a link (macOS /var) is named resolved
	if err != nil {
		t.Fatal(err)
	}
	located := func() (string, error) { return exe, nil }
	if got, want := of("telepathy", located, "linux"), filepath.Join(dir, "telepathy"); got != quote(want) {
		t.Errorf("sibling = %q, want %q", got, quote(want))
	}
	if got, want := of("gray-area-capture", located, "linux"), filepath.Join(dir, "gray-area-capture"); got != quote(want) {
		t.Errorf("self = %q, want %q", got, quote(want))
	}
}

// ON WINDOWS THE FILE IS name.exe, and a command naming `telepathy` there names a file that is not.
func TestOfAppendsExeOnWindows(t *testing.T) {
	located := func() (string, error) { return "/opt/p/feov-record", nil }
	got := of("feov-migrate", located, "windows")
	if !strings.HasSuffix(strings.TrimSuffix(got, "'"), "feov-migrate.exe") {
		t.Errorf("of on windows = %q, want a path ending feov-migrate.exe", got)
	}
}

// A LINK IS FOLLOWED: the siblings live beside the file the link names, not beside the link.
func TestOfFollowsALinkToTheRealFolder(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlinks need privileges on Windows")
	}
	real, links := t.TempDir(), t.TempDir()
	target := filepath.Join(real, "telepathy")
	if err := os.WriteFile(target, nil, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(links, "telepathy")
	if err := os.Symlink(target, link); err != nil {
		t.Fatal(err)
	}
	real, _ = filepath.EvalSymlinks(real)
	got := of("telepathy", func() (string, error) { return link, nil }, "linux")
	if want := quote(filepath.Join(real, "telepathy")); got != want {
		t.Errorf("of through a link = %q, want %q", got, want)
	}
}

// AN UNLOCATABLE EXECUTABLE STILL NAMES THE PROGRAM, and never as a bare name PATH would resolve,
// nor as an empty string a remedy would print as "run ` backfill`".
func TestOfWhenTheExecutableCannotBeLocated(t *testing.T) {
	for name, fn := range map[string]func() (string, error){
		"error": func() (string, error) { return "", errors.New("no /proc") },
		"empty": func() (string, error) { return "", nil },
	} {
		if got, want := of("telepathy", fn, "linux"), "<the folder of this program>/telepathy"; got != want {
			t.Errorf("%s: of = %q, want %q", name, got, want)
		}
	}
}

// A PATH A SHELL WOULD SPLIT OR REINTERPRET IS QUOTED as one word; an ordinary install path is not,
// so the command reads as typed.
func TestQuote(t *testing.T) {
	for in, want := range map[string]string{
		"/home/u/.claude/plugins/cache/sc/gray-area/0.23.0/telepathy": "/home/u/.claude/plugins/cache/sc/gray-area/0.23.0/telepathy",
		"/Users/First Last/p/telepathy":                               "'/Users/First Last/p/telepathy'",
		`C:\Users\u\p\telepathy.exe`:                                  `'C:\Users\u\p\telepathy.exe'`,
		"/o'brien/telepathy":                                          `'/o'\''brien/telepathy'`,
		"/a$b/telepathy":                                              "'/a$b/telepathy'",
	} {
		if got := quote(in); got != want {
			t.Errorf("quote(%q) = %q, want %q", in, got, want)
		}
	}
}
