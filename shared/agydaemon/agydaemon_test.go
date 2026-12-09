package agydaemon

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// THE PATH A READER READS IS THE PATH agy-provision WROTE: one format, written by DropInBody and
// read by WakeProgram, so a reword of the drop-in cannot leave a reader finding nothing.
func TestWakeProgramReadsWhatDropInBodyWrites(t *testing.T) {
	body := DropInBody("/plugin-dir/telepathy", "/cfg/gray-area/antigravity-daemon.env", "/home/u/.gemini/config/plugins/gray-area/x/telepathy")
	got, ok := WakeProgram(body)
	if !ok || got != "/home/u/.gemini/config/plugins/gray-area/x/telepathy" {
		t.Errorf("WakeProgram(DropInBody(...)) = %q, %v", got, ok)
	}
	if _, ok := WakeProgram("[Service]\nEnvironmentFile=-/x\n"); ok {
		t.Error("a drop-in with no agy-wake line read as having one")
	}
	// A line that names no program is not one DropInBody writes: there is no path to check.
	if got, ok := WakeProgram(WakeLine + WakeArgs + "/cfg/token.env\n"); ok {
		t.Errorf("an agy-wake line with no program read as naming %q", got)
	}
	// A body written with CRLF line ends still names its program.
	if got, ok := WakeProgram(strings.ReplaceAll(body, "\n", "\r\n")); !ok || got != "/home/u/.gemini/config/plugins/gray-area/x/telepathy" {
		t.Errorf("a CRLF drop-in read as %q, %v", got, ok)
	}
}

// The drop-in directory is the unit's, under the systemd user manager's directory.
func TestDropInDirIsTheUnitsUnderSystemdUser(t *testing.T) {
	if got, want := DropInDir(filepath.FromSlash("/h/.config")), filepath.FromSlash("/h/.config/systemd/user/antigravity-cli-daemon.service.d"); got != want {
		t.Errorf("DropInDir = %q, want %q", got, want)
	}
}

// Only a configuration directory other than ~/.config puts the files elsewhere; an unset one, or
// an unset HOME, does not.
func TestFilesElsewhere(t *testing.T) {
	env := func(cfg, home string) func(string) string {
		return func(k string) string {
			switch k {
			case "XDG_CONFIG_HOME":
				return cfg
			case "HOME":
				return home
			}
			return ""
		}
	}
	home := filepath.FromSlash("/h")
	for _, c := range []struct {
		cfg, home string
		elsewhere bool
	}{
		{"", home, false},
		{filepath.Join(home, ".config"), home, false},
		{filepath.Join(home, ".config") + string(filepath.Separator), home, false},
		{filepath.FromSlash("/elsewhere"), home, true},
		{filepath.FromSlash("/elsewhere"), "", false},
	} {
		why := FilesElsewhere(env(c.cfg, c.home))
		if (why != "") != c.elsewhere {
			t.Errorf("FilesElsewhere(XDG_CONFIG_HOME=%q, HOME=%q) = %q, want elsewhere=%v", c.cfg, c.home, why, c.elsewhere)
		}
		if c.elsewhere && !strings.Contains(why, c.cfg) {
			t.Errorf("the reason does not name the directory %s: %q", c.cfg, why)
		}
	}
}

// An absolute $XDG_CONFIG_HOME is the configuration directory; a relative one is ignored, as the
// XDG specification says, for the platform's own.
func TestConfigDir(t *testing.T) {
	abs := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", abs)
	if got := ConfigDir(); got != abs {
		t.Errorf("ConfigDir with an absolute $XDG_CONFIG_HOME = %q, want %q", got, abs)
	}
	t.Setenv("XDG_CONFIG_HOME", "relative/config")
	want, err := os.UserConfigDir()
	if err != nil {
		want = ""
	}
	if got := ConfigDir(); got != want || got == "relative/config" {
		t.Errorf("ConfigDir with a relative $XDG_CONFIG_HOME = %q, want the platform's %q", got, want)
	}
}
