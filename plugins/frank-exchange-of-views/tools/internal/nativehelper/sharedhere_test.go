//go:build unix

package nativehelper_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/nativehelpertest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/sharetest"
)

// TestWhereAHelperCannotBeShared: a command that cannot share a helper has a private child, which answers,
// and says why; setup prints that reason (setup's TestSetupSaysWhyAHelperIsNotShared).
func TestWhereAHelperCannotBeShared(t *testing.T) {
	const name = "feov-embed"
	fake := nativehelpertest.Spec{Digest: nativehelper.HelperDigest(name), Assets: nativehelper.HelperAssets(name)}
	nativehelpertest.Build(t, fake) // before Home, which would give the go command another module cache
	for _, tc := range []struct {
		name    string
		says    []string
		arrange func(t *testing.T, h *sharetest.Helpers) (dir string)
	}{
		{"a NATIVE_HELPER_ variable is set", []string{"NATIVE_HELPER_SHARE is set"}, func(t *testing.T, h *sharetest.Helpers) string {
			t.Setenv("NATIVE_HELPER_SHARE", "off")
			return t.TempDir()
		}},
		{"the socket's path is too long", []string{"the socket's path", "over this system's 10"}, func(t *testing.T, h *sharetest.Helpers) string {
			long := filepath.Join(h.Home, strings.Repeat("d", 100))
			t.Setenv("HOME", long)
			t.Setenv("XDG_CACHE_HOME", filepath.Join(long, ".cache"))
			return t.TempDir()
		}},
		{"no cache directory is known", []string{"no user cache directory"}, func(t *testing.T, h *sharetest.Helpers) string {
			t.Setenv("HOME", "")
			t.Setenv("XDG_CACHE_HOME", "")
			return t.TempDir()
		}},
		{"the helpers' directory cannot be made", []string{"not a directory"}, func(t *testing.T, h *sharetest.Helpers) string {
			if err := errors.Join(os.MkdirAll(filepath.Dir(h.Dir), 0o700), os.WriteFile(h.Dir, nil, 0o600)); err != nil {
				t.Fatal(err)
			}
			return t.TempDir()
		}},
		{"a path holds a newline", []string{"holds a newline"}, func(t *testing.T, h *sharetest.Helpers) string {
			dir := filepath.Join(t.TempDir(), "a\nb")
			if err := os.Mkdir(dir, 0o700); err != nil {
				t.Fatal(err)
			}
			return dir
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := sharetest.Home(t, sharetest.Limits{NoHelper: true})
			dir := tc.arrange(t, h)
			nativehelpertest.Install(t, dir, name, fake)
			c, err := nativehelper.NewBeside(name, filepath.Join(dir, "feov-record"))
			if err != nil {
				t.Fatal(err)
			}
			for i := range 2 { // it keeps its private child
				if _, err := c.Do(nativehelper.OpSelftestStdout); err != nil {
					t.Fatalf("request %d: %v", i, err)
				}
			}
			for _, s := range tc.says {
				if why := c.NotShared(); !strings.Contains(why, s) {
					t.Errorf("NotShared says %q, not %q", why, s)
				}
			}
			if err := c.Close(); err != nil {
				t.Errorf("closing the private child: %v", err)
			}
		})
	}
}

// TestAnotherBuildLeaves: a command built for another source digest starts the helper it finds beside itself
// and is told that the two do not match. That helper serves nobody, so it leaves at once.
func TestAnotherBuildLeaves(t *testing.T) {
	const name = "feov-embed"
	exe, err := nativehelper.Require(t, name).Locate()
	if err != nil {
		t.Fatal(err)
	}
	h := sharetest.Home(t, sharetest.Limits{})
	c, err := nativehelper.NewBeside(name, filepath.Join(filepath.Dir(exe), "feov-record"))
	if err != nil {
		t.Fatal(err)
	}
	other := nativehelper.OfAnotherBuild(c, "another-digest")
	for i := range 2 {
		_, err = other.Do(nativehelper.OpSelftestStdout)
		var he *nativehelper.Error
		if !errors.As(err, &he) || he.Kind != nativehelper.ErrDigestMismatch || he.Want != "another-digest" || he.Got != nativehelper.HelperDigest(name) {
			t.Fatalf("request %d: %v; want helper-digest-mismatch naming both", i, err)
		}
	}
	started := h.Started()
	if len(started) != 1 {
		t.Fatalf("%d helpers were started, want 1: the mismatch is latched", len(started))
	}
	if !started[0].Ended(5 * time.Second) {
		t.Error("the helper of another build is still there")
	}
}
