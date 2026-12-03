//go:build !windows

package testhome

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// A FAILED RENEWAL SAYS WHAT AGY SAID. agy reports a retired model or a spent quota on stderr and
// exits non-zero; the renewal error carries that text, not only the exit status.
func TestRenewHostAgyTokenQuotesAgyStderr(t *testing.T) {
	bin := t.TempDir()
	stub := "#!/bin/sh\necho 'reply text on stdout'\necho 'error: Individual quota reached.' >&2\necho 'Resets in 2h50m32s.' >&2\nexit 3\n"
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(stub), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin)
	err := renewHostAgyTokenContext(context.Background(), t.TempDir(), "")
	if err == nil {
		t.Fatal("renewal with an agy that exits 3 returned nil")
	}
	for _, want := range []string{"exit status 3", "error: Individual quota reached. Resets in 2h50m32s."} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q lacks %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "reply text on stdout") {
		t.Errorf("error %q quotes agy's stdout, which is the turn's reply", err)
	}
}
