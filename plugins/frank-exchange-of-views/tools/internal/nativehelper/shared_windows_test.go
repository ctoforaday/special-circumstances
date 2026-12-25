package nativehelper

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/nativehelpertest"
)

// TestWindowsSharesNoHelper: a command that shares helpers has a private child on Windows, which answers,
// and it says so.
func TestWindowsSharesNoHelper(t *testing.T) {
	if dir, set := os.LookupEnv(EnvDir); set {
		os.Unsetenv(EnvDir)
		t.Cleanup(func() { os.Setenv(EnvDir, dir) })
	}
	shareOn = true
	t.Cleanup(func() { shareOn = false })
	const name = "feov-embed"
	dir := t.TempDir()
	nativehelpertest.Install(t, dir, name, nativehelpertest.Spec{Digest: HelperDigest(name), Assets: HelperAssets(name)})
	c, err := NewBeside(name, filepath.Join(dir, "feov-record.exe"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Do(OpSelftestStdout); err != nil {
		t.Fatal(err)
	}
	if got := c.NotShared(); got != platformRefusal {
		t.Errorf("NotShared says %q, want %q", got, platformRefusal)
	}
	if err := c.Close(); err != nil {
		t.Errorf("closing the private child: %v", err)
	}
}
