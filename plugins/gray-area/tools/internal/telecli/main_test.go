package telecli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// testConfigDir is the configuration directory every test in this package sees as
// $XDG_CONFIG_HOME (and %APPDATA%), testRuntimeDir its $XDG_RUNTIME_DIR, and testStateDir its
// $XDG_STATE_HOME.
var testConfigDir, testRuntimeDir, testStateDir string

// TestMain points $XDG_CONFIG_HOME, %APPDATA%, $XDG_RUNTIME_DIR and $XDG_STATE_HOME at directories
// of the suite's own and clears GRAY_AREA_LEDGER before any test runs. The daemon's token file
// lives under the configuration directory, and with none there no test that builds its Env from
// Defaults() can wake the host's daemon; the runtime directory names the host's systemd user bus,
// which CurrentDaemon asks; the state directory holds catalogue.db and ledger.db.
func TestMain(m *testing.M) {
	cfg, err := os.MkdirTemp("", "telecli-config-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	rt, err := os.MkdirTemp("", "telecli-runtime-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	st, err := os.MkdirTemp("", "telecli-state-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	testConfigDir, testRuntimeDir, testStateDir = cfg, rt, st
	os.Setenv("XDG_CONFIG_HOME", cfg)
	os.Setenv("APPDATA", cfg)
	os.Setenv("XDG_RUNTIME_DIR", rt)
	os.Setenv("XDG_STATE_HOME", st)
	os.Unsetenv("GRAY_AREA_LEDGER")
	code := m.Run()
	os.RemoveAll(cfg)
	os.RemoveAll(rt)
	os.RemoveAll(st)
	os.Exit(code)
}

func TestDefaultsNeverReachTheHostConfig(t *testing.T) {
	d := Defaults()
	for name, p := range map[string]string{"TokenFile": d.TokenFile, "DropInDir": d.DropInDir} {
		if p == "" || !strings.HasPrefix(p, testConfigDir+string(filepath.Separator)) {
			t.Errorf("Defaults().%s = %q, want a path under the suite's own %q", name, p, testConfigDir)
		}
	}
	for name, p := range map[string]string{"Store": d.Store, "Ledger": d.Ledger} {
		if p == "" || !strings.HasPrefix(p, testStateDir+string(filepath.Separator)) {
			t.Errorf("Defaults().%s = %q, want a path under the suite's own %q", name, p, testStateDir)
		}
	}
}
