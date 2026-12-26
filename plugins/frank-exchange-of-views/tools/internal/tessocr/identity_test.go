package tessocr

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/nativehelpertest"
)

// TestIdentityNeverSpawns: Identity reads compiled constants only. With NATIVE_HELPER_DIR at a
// helper that logs every start it returns the compiled string and starts nothing, and with none it
// returns the same string, so the cache-reuse paths that call it never start a helper.
func TestIdentityNeverSpawns(t *testing.T) {
	dir := t.TempDir()
	nativehelpertest.Install(t, dir, "feov-ocr", nativehelpertest.Spec{Digest: nativehelper.HelperDigest("feov-ocr")})
	starts := filepath.Join(t.TempDir(), "starts")
	t.Setenv("FAKEHELPER_START_LOG", starts)
	t.Setenv(nativehelper.EnvDir, dir)

	with := Identity()
	if _, err := os.Stat(starts); !os.IsNotExist(err) {
		b, _ := os.ReadFile(starts)
		t.Fatalf("Identity started the helper (start log: %q)", b)
	}
	t.Setenv(nativehelper.EnvDir, "none")
	if without := Identity(); without != with {
		t.Errorf("Identity is %q with a helper and %q without one", with, without)
	}

	// The control: the fake does log a start when the client spawns it.
	t.Setenv(nativehelper.EnvDir, dir)
	en, err := New()
	if err != nil {
		t.Fatal(err)
	}
	defer en.Close()
	if _, err := os.Stat(starts); err != nil {
		t.Fatalf("the fake logged no start when spawned, so the check above measures nothing: %v", err)
	}
}

// TestAClosedEngineRefuses: a closed engine starts no other process for a request that comes late.
func TestAClosedEngineRefuses(t *testing.T) {
	dir := t.TempDir()
	nativehelpertest.Install(t, dir, "feov-ocr", nativehelpertest.Spec{Digest: nativehelper.HelperDigest("feov-ocr")})
	t.Setenv(nativehelper.EnvDir, dir)
	en, err := New()
	if err != nil {
		t.Fatal(err)
	}
	if err := en.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := en.InkFraction([]byte("a page")); err == nil || !strings.Contains(err.Error(), "closed") {
		t.Errorf("err = %v, want a refusal that says the engine is closed", err)
	}
}
