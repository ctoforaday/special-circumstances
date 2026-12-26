//go:build unix

package seatprobe

import (
	"crypto/sha256"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/sharetest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/recordtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/testbuild"
)

// TestASecondCommandReusesTheHelper: in a release's layout, one feov-record's search leaves a loaded helper
// that the next one's search uses, and a command after the files changed does not use it. The second search
// runs with other bytes in the model file, under the same size and time, so only a helper that had loaded
// the right ones can answer it.
func TestASecondCommandReusesTheHelper(t *testing.T) {
	const helper, model = "feov-embed", "gte-small.int8.tflite"
	exe, err := nativehelper.Require(t, helper).Locate()
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(t.TempDir(), "libexec")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for src, name := range map[string]string{
		testbuild.Binary(t, "feov-record"):      "feov-record",
		exe:                                     helper,
		filepath.Join(filepath.Dir(exe), model): model,
	} {
		b, err := os.ReadFile(src)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(bin, name), b, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		_, _ = w.Write([]byte("Costs in the region are moderate and rising, as the series shows.\n\nThe harbour was dredged twice in the decade.\n"))
	}))
	defer srv.Close()
	runDir := recordtest.TmpRun(t)
	h := sharetest.Home(t, sharetest.Limits{})
	record := func(seat string, args ...string) (string, error) {
		cmd := exec.Command(filepath.Join(bin, "feov-record"), append(args, "--run", runDir, "--seat-id", seat)...)
		cmd.Env = append(os.Environ(), "CLAUDE_PROJECT_DIR="+runDir)
		out, err := cmd.CombinedOutput()
		return string(out), err
	}
	search := func(words string) (string, time.Duration, error) {
		begun := time.Now()
		out, err := record("red-lens-evidence", "show", "source", "--search", words)
		return out, time.Since(begun), err
	}
	if out, err := record("operator", "fetch", "--url", srv.URL+"/costs.txt"); err != nil {
		t.Fatalf("fetch: %v\n%s", err, out)
	}
	out, first, err := search("how do the costs move")
	if err != nil {
		t.Fatalf("the first search: %v\n%s", err, out)
	}
	locks := h.Locks()
	if len(locks) != 1 {
		t.Fatalf("the first search left the locks %q, want one", locks)
	}
	if held, err := sharetest.Held(locks[0]); err != nil || !held {
		t.Fatalf("the helper's lock is held: %v (%v); want the helper to outlive its command", held, err)
	}

	path := filepath.Join(bin, model)
	right, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	wrong := append([]byte(nil), right...)
	wrong[len(wrong)/2] ^= 1
	write := func(b []byte, at time.Time) {
		t.Helper()
		if err := os.WriteFile(path, b, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
	write(wrong, fi.ModTime())
	out, second, err := search("was the harbour dredged")
	if err != nil {
		t.Errorf("the second search: %v\n%s\nwant it answered by the helper of the first", err, out)
	}
	write(wrong, fi.ModTime().Add(time.Minute))
	out, _, err = search("what does the series show")
	if err == nil {
		t.Errorf("a search beside a changed model was answered:\n%s", out)
	}
	for _, b := range [][]byte{wrong, right} {
		if sum := fmt.Sprintf("%x", sha256.Sum256(b)); !strings.Contains(out, sum) {
			t.Errorf("the refusal of the changed model does not name %s:\n%s", sum, out)
		}
	}
	write(right, fi.ModTime().Add(2*time.Minute))
	if out, _, err = search("which decade"); err != nil {
		t.Errorf("the search after the right model returned: %v\n%s", err, out)
	}
	t.Logf("shared target=%s-%s first_ms=%d second_ms=%d", runtime.GOOS, runtime.GOARCH, first.Milliseconds(), second.Milliseconds())
}
