//go:build linux

package testhome

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// TestStageAgyAccessTokenContextLinuxHostTurn pins the Linux-specific host-turn contract directly
// on StageAgyAccessTokenContext: O_CLOEXEC lock fd (M1), env stripping + SC_RELEASE_BASE_URL,
// concurrent-lender serialization, and TERM->KILL escalation while holding the lock until the
// stub agy process is dead and reaped.
func TestStageAgyAccessTokenContextLinuxHostTurn(t *testing.T) {
	writeHostTok := func(t *testing.T, host string, left time.Duration, tok string) string {
		t.Helper()
		dir := filepath.Join(host, ".gemini", "antigravity-cli")
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		p := filepath.Join(dir, "antigravity-oauth-token")
		b, err := json.Marshal(map[string]any{
			"auth_method": "oauth",
			"token": map[string]any{
				"access_token":  tok,
				"refresh_token": "1//host-refresh",
				"expiry":        time.Now().Add(left).UTC().Format(time.RFC3339Nano),
			},
		})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, b, 0o600); err != nil {
			t.Fatal(err)
		}
		return p
	}

	t.Run("strips env, closes lock fd for detached child (M1), and serializes concurrent callers", func(t *testing.T) {
		host := t.TempDir()
		cache := t.TempDir()
		stubDir := t.TempDir()
		binDir := t.TempDir()
		writeHostTok(t, host, 3*time.Minute, "ya29.short")

		stubScript := `#!/usr/bin/env bash
set -euo pipefail
n=$(find "$STUB_DIR" -maxdepth 1 -name 'renew.*' | wc -l)
idx=$((n + 1))
: > "$STUB_DIR/renew.$idx"
env > "$STUB_DIR/env.$idx"
setsid sleep 30 </dev/null >/dev/null 2>&1 &
printf '%s\n' "$!" > "$STUB_DIR/detached.pid"
sleep 0.25
python3 - "$HOME/.gemini/antigravity-cli/antigravity-oauth-token" <<'PY'
import datetime, json, os, sys
exp = (datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(minutes=55)).strftime("%Y-%m-%dT%H:%M:%S.%fZ")
tmp = sys.argv[1] + ".tmp"
with open(tmp, "w") as f:
    json.dump({"auth_method":"oauth","token":{"access_token":"ya29.go-renewed","refresh_token":"1//new","expiry":exp}}, f)
os.replace(tmp, sys.argv[1])
PY
`
		if err := os.WriteFile(filepath.Join(binDir, "agy"), []byte(stubScript), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if b, err := os.ReadFile(filepath.Join(stubDir, "detached.pid")); err == nil {
				if pid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && pid > 0 {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			}
		})

		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("XDG_CACHE_HOME", cache)
		t.Setenv("STUB_DIR", stubDir)
		t.Setenv("SC_RELEASE_BASE_URL", "file:///universe.release")
		t.Setenv("ANTIGRAVITY_GO_LEAK", "strip-me")
		t.Setenv("CLAUDE_GO_LEAK", "strip-me")
		t.Setenv("FEOV_GO_LEAK", "strip-me")

		var wg sync.WaitGroup
		errs := make([]error, 2)
		fakes := []string{t.TempDir(), t.TempDir()}
		for i := range fakes {
			wg.Add(1)
			go func(idx int) {
				defer wg.Done()
				errs[idx] = StageAgyAccessTokenContext(context.Background(), host, fakes[idx], DefaultAgyMinTokenLifetime, "", nil)
			}(i)
		}
		wg.Wait()
		for i, err := range errs {
			if err != nil {
				t.Fatalf("caller %d failed: %v", i, err)
			}
		}

		renews, _ := filepath.Glob(filepath.Join(stubDir, "renew.*"))
		if len(renews) != 1 {
			t.Fatalf("two concurrent callers ran %d host renewals, want 1", len(renews))
		}
		// M1: detached setsid child is still alive, yet agy-renew.lock MUST be free immediately.
		lockPath := filepath.Join(cache, "special-circumstances", "agy-renew.lock")
		if err := exec.Command("flock", "-n", lockPath, "true").Run(); err != nil {
			t.Fatalf("M1 violated: lock still held by detached child: %v", err)
		}
		envRaw, err := os.ReadFile(filepath.Join(stubDir, "env.1"))
		if err != nil {
			t.Fatal(err)
		}
		for _, forbidden := range []string{"SC_RELEASE_BASE_URL=", "ANTIGRAVITY_GO_LEAK=", "CLAUDE_GO_LEAK=", "FEOV_GO_LEAK="} {
			if strings.Contains(string(envRaw), forbidden) {
				t.Errorf("host agy turn inherited %s", forbidden)
			}
		}
		for i, fake := range fakes {
			b, err := os.ReadFile(filepath.Join(fake, ".gemini", "antigravity-cli", "antigravity-oauth-token"))
			if err != nil || !strings.Contains(string(b), "ya29.go-renewed") || strings.Contains(string(b), "refresh_token") {
				t.Errorf("caller %d staged invalid token (err=%v): %s", i, err, b)
			}
		}
	})

	t.Run("TERM then KILL escalation holds lock until stub is dead and reaped", func(t *testing.T) {
		origGrace := agyRenewKillGrace
		agyRenewKillGrace = 300 * time.Millisecond
		t.Cleanup(func() { agyRenewKillGrace = origGrace })

		host := t.TempDir()
		cache := t.TempDir()
		stubDir := t.TempDir()
		binDir := t.TempDir()
		hostTok := writeHostTok(t, host, 3*time.Minute, "ya29.untouched")

		// Stub ignores TERM completely, setting trap before publishing pid via builtin redirection.
		stubScript := `#!/usr/bin/env bash
set -euo pipefail
trap 'printf "1\n" > "$STUB_DIR/got_term"' TERM
printf '%s\n' "$$" > "$STUB_DIR/started.pid"
sleep 15 &
spid=$!
while kill -0 "$spid" 2>/dev/null; do
  wait "$spid" 2>/dev/null || true
done
`
		if err := os.WriteFile(filepath.Join(binDir, "agy"), []byte(stubScript), 0o755); err != nil {
			t.Fatal(err)
		}
		t.Setenv("PATH", binDir+string(os.PathListSeparator)+os.Getenv("PATH"))
		t.Setenv("XDG_CACHE_HOME", cache)
		t.Setenv("STUB_DIR", stubDir)

		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		fake := t.TempDir()
		done := make(chan error, 1)
		go func() {
			done <- StageAgyAccessTokenContext(ctx, host, fake, DefaultAgyMinTokenLifetime, "", nil)
		}()

		var stubPid int
		deadline := time.Now().Add(5 * time.Second)
		for time.Now().Before(deadline) {
			if b, err := os.ReadFile(filepath.Join(stubDir, "started.pid")); err == nil {
				if n, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && n > 0 {
					stubPid = n
					break
				}
			}
			time.Sleep(10 * time.Millisecond)
		}
		if stubPid == 0 {
			t.Fatal("stub agy never started")
		}
		t.Cleanup(func() { _ = syscall.Kill(stubPid, syscall.SIGKILL) })

		lockPath := filepath.Join(cache, "special-circumstances", "agy-renew.lock")
		cancel()

		// While the stub is ignoring TERM during the 300ms grace window, the lock MUST still be held.
		time.Sleep(100 * time.Millisecond)
		if err := exec.Command("flock", "-n", lockPath, "true").Run(); err == nil {
			t.Fatal("lock was released before TERM-ignoring stub was killed and reaped")
		}

		select {
		case err := <-done:
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("err = %v, want context.Canceled", err)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("StageAgyAccessTokenContext did not escalate to SIGKILL within 3s")
		}

		if _, err := os.Stat(filepath.Join(stubDir, "got_term")); err != nil {
			t.Fatalf("stub did not receive SIGTERM before SIGKILL escalation: %v", err)
		}
		if err := syscall.Kill(stubPid, 0); !errors.Is(err, syscall.ESRCH) {
			t.Fatalf("stub pid %d still alive after StageAgyAccessTokenContext returned (err=%v)", stubPid, err)
		}
		if err := exec.Command("flock", "-n", lockPath, "true").Run(); err != nil {
			t.Fatalf("lock still held after stub reaped and call returned: %v", err)
		}
		if _, err := os.Stat(filepath.Join(fake, ".gemini", "antigravity-cli", "antigravity-oauth-token")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("left staged token behind after cancel (err=%v)", err)
		}
		raw, err := os.ReadFile(hostTok)
		if err != nil || !strings.Contains(string(raw), "ya29.untouched") {
			t.Fatalf("host token changed after cancel: err=%v body=%s", err, raw)
		}
	})
}
