//go:build linux

package universetest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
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

// stubAgy stands in for `agy` on PATH for lend_agy_access_token tests.
//   - When HOME == $HOST_STUB_HOME, universe.sh is running the HOST login renewal turn: it records
//     agy_renew_started.pid before any sleep, then records agy_renew.<n>, env, pwd, and stdin; can
//     spawn a detached setsid child (STUB_AGY_SPAWN_DETACHED) to prove fd 9 is not inherited; can
//     sleep (STUB_AGY_RENEW_SLEEP_SEC) for concurrency/timeout/cancel tests; and writes a fresh 55m
//     token atomically plus agy_renew_done.<n> unless NOOP/SHORT/FAIL is set.
//   - Otherwise, universe.sh is running the universe shell/run: it copies the lent universe token
//     to $STUB_DIR/agy_lent.json and exits 0.
const stubAgy = `#!/usr/bin/env bash
set -euo pipefail
if [ "$HOME" = "$HOST_STUB_HOME" ]; then
  printf '%s\n' "$$" > "$STUB_DIR/agy_renew_started.pid.tmp.$$"
  mv "$STUB_DIR/agy_renew_started.pid.tmp.$$" "$STUB_DIR/agy_renew_started.pid"
  if [ -n "${STUB_AGY_RENEW_SLEEP_SEC:-}" ]; then
    trap 'kill "$spid" 2>/dev/null || true; exit 143' TERM INT HUP
    sleep "$STUB_AGY_RENEW_SLEEP_SEC" &
    spid=$!
    wait "$spid"
    trap - TERM INT HUP
  fi
  n=$(find "$STUB_DIR" -maxdepth 1 -name 'agy_renew.*' | wc -l)
  idx=$((n + 1))
  : > "$STUB_DIR/agy_renew.$idx"
  env > "$STUB_DIR/agy_renew_env.$idx"
  pwd > "$STUB_DIR/agy_renew_pwd.$idx"
  readlink /proc/$$/fd/0 > "$STUB_DIR/agy_renew_stdin.$idx" 2>/dev/null || true
  if [ -n "${STUB_AGY_SPAWN_DETACHED:-}" ]; then
    setsid sleep 30 </dev/null >/dev/null 2>&1 &
    printf '%s\n' "$!" > "$STUB_DIR/agy_detached.pid"
  fi
  if [ -n "${STUB_AGY_RENEW_FAIL:-}" ]; then
    exit 1
  fi
  if [ -n "${STUB_AGY_RENEW_NOOP:-}" ]; then
    exit 0
  fi
  mins=55
  if [ -n "${STUB_AGY_RENEW_SHORT:-}" ]; then
    mins=2
  fi
  python3 - "$HOME/.gemini/antigravity-cli/antigravity-oauth-token" "$mins" <<'PY'
import datetime, json, os, sys
p, mins = sys.argv[1], int(sys.argv[2])
exp = (datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(minutes=mins)).strftime("%Y-%m-%dT%H:%M:%S.%fZ")
tmp = p + ".stub.tmp"
with open(tmp, "w") as f:
    json.dump({"auth_method": "oauth", "token": {"access_token": "ya29.renewed-host", "refresh_token": "1//host-refresh-new", "expiry": exp}}, f)
os.replace(tmp, p)
PY
  : > "$STUB_DIR/agy_renew_done.$idx"
  exit 0
fi
cp "$HOME/.gemini/antigravity-cli/antigravity-oauth-token" "$STUB_DIR/agy_lent.json"
exit 0
`

func newAgyUniverse(t *testing.T) *universe {
	t.Helper()
	u := newUniverse(t)
	bin := filepath.Join(u.scratch, "bin")
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(stubAgy), 0o755); err != nil {
		t.Fatal(err)
	}
	// Strip ambient AGY_* and XDG_* (and SC_RELEASE_BASE_URL / ANTIGRAVITY_*) so host settings
	// never leak into or mutate the developer's real cache directory.
	filtered := make([]string, 0, len(u.baseEnv))
	for _, kv := range u.baseEnv {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "AGY_") ||
			strings.HasPrefix(name, "XDG_") ||
			strings.HasPrefix(name, "ANTIGRAVITY_") ||
			name == "SC_RELEASE_BASE_URL" {
			continue
		}
		filtered = append(filtered, kv)
	}
	hostXdgCfg := filepath.Join(u.scratch, "host-xdg-config")
	hostXdgCache := filepath.Join(u.scratch, "host-xdg-cache")
	hostXdgData := filepath.Join(u.scratch, "host-xdg-data")
	hostXdgRuntime := filepath.Join(u.scratch, "host-xdg-runtime")
	hostXdgState := filepath.Join(u.scratch, "host-xdg-state")
	for _, d := range []string{hostXdgCfg, hostXdgCache, hostXdgData, hostXdgRuntime, hostXdgState} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	u.baseEnv = append(filtered,
		"HOST_STUB_HOME="+u.scratch,
		"XDG_CONFIG_HOME="+hostXdgCfg,
		"XDG_CACHE_HOME="+hostXdgCache,
		"XDG_DATA_HOME="+hostXdgData,
		"XDG_RUNTIME_DIR="+hostXdgRuntime,
		"XDG_STATE_HOME="+hostXdgState,
	)
	t.Cleanup(func() {
		for _, pidFile := range []string{"agy_detached.pid", "agy_renew_started.pid"} {
			if b, err := os.ReadFile(filepath.Join(u.stubDir, pidFile)); err == nil {
				var pid int
				if _, err := fmt.Sscanf(strings.TrimSpace(string(b)), "%d", &pid); err == nil && pid > 0 {
					_ = syscall.Kill(pid, syscall.SIGKILL)
				}
			}
		}
	})
	return u
}

func agyLockPath(u *universe) string {
	return filepath.Join(u.scratch, "host-xdg-cache", "special-circumstances", "agy-renew.lock")
}

// hasChildNamed reports whether ppid currently has a direct child process whose /proc/<pid>/stat
// comm equals name.
func hasChildNamed(ppid int, name string) bool {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return false
	}
	wantComm := "(" + name + ")"
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if _, err := strconv.Atoi(e.Name()); err != nil {
			continue
		}
		b, err := os.ReadFile(filepath.Join("/proc", e.Name(), "stat"))
		if err != nil {
			continue
		}
		s := string(b)
		lp := strings.IndexByte(s, '(')
		rp := strings.LastIndexByte(s, ')')
		if lp < 0 || rp <= lp || s[lp:rp+1] != wantComm {
			continue
		}
		rest := strings.Fields(s[rp+1:])
		if len(rest) >= 2 && rest[1] == strconv.Itoa(ppid) {
			return true
		}
	}
	return false
}

// writeHostAgyTokenAtomic writes the host Antigravity token via temp+rename (safe for concurrent goroutines).
func writeHostAgyTokenAtomic(home string, left time.Duration, accessToken string) (string, error) {
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", err
	}
	tokPath := filepath.Join(dir, "antigravity-oauth-token")
	doc := map[string]any{
		"auth_method": "oauth",
		"token": map[string]any{
			"access_token":  accessToken,
			"refresh_token": "1//secret-host-refresh",
			"expiry":        time.Now().Add(left).UTC().Format(time.RFC3339Nano),
		},
	}
	b, err := json.Marshal(doc)
	if err != nil {
		return "", err
	}
	tmp := fmt.Sprintf("%s.tmp.%d", tokPath, time.Now().UnixNano())
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return "", err
	}
	if err := os.Rename(tmp, tokPath); err != nil {
		return "", err
	}
	return tokPath, nil
}

func writeHostAgyToken(t *testing.T, home string, left time.Duration, accessToken string) string {
	t.Helper()
	p, err := writeHostAgyTokenAtomic(home, left, accessToken)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// TestAgyTokenPlannerBoundaries pins agy_token_plan directly at the 900s/385s/295s edges, ceil
// rounding, and retry_after timestamp formatting while tolerating up to ~0.7s of Python startup
// jitter without crossing a boundary.
func TestAgyTokenPlannerBoundaries(t *testing.T) {
	u := newAgyUniverse(t)
	rawScript, err := os.ReadFile(u.script)
	if err != nil {
		t.Fatal(err)
	}
	idx := strings.LastIndex(string(rawScript), "\ncase \"${1:-}\" in")
	if idx < 0 {
		t.Fatal("could not locate case dispatch in universe.sh")
	}
	libPath := filepath.Join(u.scratch, "universe_lib.sh")
	if err := os.WriteFile(libPath, rawScript[:idx], 0o644); err != nil {
		t.Fatal(err)
	}

	cases := []struct {
		name       string
		left       time.Duration
		wantAction string
		minWait    int
		maxWait    int
	}{
		{"900.8s (>=15m) stages immediately", 900*time.Second + 800*time.Millisecond, "stage", 0, 0},
		{"899.9s (<15m) fails fast", 899*time.Second + 900*time.Millisecond, "fail", 604, 605},
		{"385.8s (wait=91s > 90s) fails fast", 385*time.Second + 800*time.Millisecond, "fail", 91, 91},
		{"384.9s (wait=90s <= 90s) waits", 384*time.Second + 900*time.Millisecond, "wait", 89, 90},
		{"295.85s (ceil->1s) waits", 295*time.Second + 850*time.Millisecond, "wait", 1, 1},
		{"294.9s (<=295s) renews immediately", 294*time.Second + 900*time.Millisecond, "renew", 0, 0},
		{"expired (-30s) renews immediately", -30 * time.Second, "renew", 0, 0},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tok := writeHostAgyToken(t, u.scratch, tc.left, "ya29.edge")
			cmd := exec.Command("bash", "-c", fmt.Sprintf("source %q && agy_token_plan %q", libPath, tok))
			cmd.Env = u.baseEnv
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("agy_token_plan failed: %v\n%s", err, out)
			}
			fields := strings.Fields(strings.TrimSpace(string(out)))
			if len(fields) != 5 {
				t.Fatalf("expected 5 fields, got %q", string(out))
			}
			action := fields[0]
			var waitSec int
			if _, err := fmt.Sscanf(fields[2], "%d", &waitSec); err != nil {
				t.Fatalf("bad waitSec %q: %v", fields[2], err)
			}
			if action != tc.wantAction {
				t.Fatalf("action=%q, want %q (line=%q)", action, tc.wantAction, string(out))
			}
			if waitSec < tc.minWait || waitSec > tc.maxWait {
				t.Fatalf("waitSec=%d, want in [%d, %d] (line=%q)", waitSec, tc.minWait, tc.maxWait, string(out))
			}
			retryAt, err := time.Parse(time.RFC3339, fields[3])
			if err != nil {
				t.Fatalf("invalid retry_after %q: %v", fields[3], err)
			}
			wantRetry := time.Now().Add(time.Duration(waitSec) * time.Second)
			if diff := retryAt.Sub(wantRetry); diff < -5*time.Second || diff > 5*time.Second {
				t.Fatalf("retry_after=%s drifted %s from now+%ds", fields[3], diff, waitSec)
			}
		})
	}
}

func TestAgyTokenStagesWhenFreshAndStripsRefreshToken(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 45*time.Minute, "ya29.fresh-host")

	out, rc := u.verb("--harness", "agy", "shell")
	if rc != 0 {
		t.Fatalf("exit %d:\n%s", rc, out)
	}
	if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
		t.Fatalf("renewed %d time(s) for fresh 45m token, want 0", n)
	}
	lent, err := os.ReadFile(filepath.Join(u.stubDir, "agy_lent.json"))
	if err != nil {
		t.Fatalf("read lent token: %v", err)
	}
	if !strings.Contains(string(lent), "ya29.fresh-host") {
		t.Errorf("lent token missing access_token: %s", lent)
	}
	if strings.Contains(string(lent), "refresh_token") || strings.Contains(string(lent), "secret-host-refresh") {
		t.Errorf("lent token leaked refresh_token: %s", lent)
	}
	universeTok := filepath.Join(u.workdir, "home", ".gemini", "antigravity-cli", "antigravity-oauth-token")
	if _, err := os.Stat(universeTok); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("lent universe token survived shell exit (err=%v)", err)
	}
}

// TestAgyTokenRenewsImmediatelyAtOrBelowCutoff pins immediate renewal, detached-child fd 9
// non-inheritance, env stripping across all three prefixes (ANTIGRAVITY_*, CLAUDE_*, FEOV_*) plus
// SC_RELEASE_BASE_URL, host XDG_* preservation, cwd=HOST_HOME, and stdin=/dev/null even when the
// lender itself is launched with a real pipe on stdin.
func TestAgyTokenRenewsImmediatelyAtOrBelowCutoff(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 4*time.Minute, "ya29.short-host")
	u.extraEnv = []string{
		"STUB_AGY_SPAWN_DETACHED=1",
		"ANTIGRAVITY_LEAK_TEST=should-be-stripped",
		"CLAUDE_LEAK_TEST=should-be-stripped",
		"FEOV_LEAK_TEST=should-be-stripped",
	}

	// Pass a real pipe on stdin (not nil, which exec.Cmd maps to /dev/null) so the host renewal's
	// /dev/null stdin check actually fails if </dev/null is removed.
	pr, pw, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		_ = pr.Close()
		_ = pw.Close()
	}()
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	cmd := u.command(ctx, "--harness", "agy", "shell")
	cmd.Stdin = pr
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = pr.Close()
	if err := cmd.Wait(); err != nil {
		t.Fatalf("universe.sh failed: %v\n%s", err, buf.String())
	}

	if n := len(globStub(t, u, "agy_renew.*")); n != 1 {
		t.Fatalf("renewed %d time(s), want 1", n)
	}
	lent, err := os.ReadFile(filepath.Join(u.stubDir, "agy_lent.json"))
	if err != nil {
		t.Fatalf("read lent token: %v", err)
	}
	if !strings.Contains(string(lent), "ya29.renewed-host") || strings.Contains(string(lent), "refresh_token") {
		t.Errorf("unexpected lent token after renew: %s", lent)
	}

	// Detached setsid child is still alive, yet agy-renew.lock MUST be FREE immediately.
	lockPath := agyLockPath(u)
	if err := exec.Command("flock", "-n", lockPath, "true").Run(); err != nil {
		t.Fatalf("agy-renew.lock still held after lender exited (detached child inherited fd 9): %v", err)
	}

	envRaw, err := os.ReadFile(filepath.Join(u.stubDir, "agy_renew_env.1"))
	if err != nil {
		t.Fatal(err)
	}
	envMap := map[string]string{}
	for _, line := range strings.Split(string(envRaw), "\n") {
		k, v, ok := strings.Cut(line, "=")
		if ok {
			envMap[k] = v
		}
	}
	for _, forbidden := range []string{
		"SC_RELEASE_BASE_URL",
		"ANTIGRAVITY_LEAK_TEST",
		"CLAUDE_LEAK_TEST",
		"FEOV_LEAK_TEST",
		"CLAUDE_CONFIG_DIR",
		"FEOV_RUN",
	} {
		if v, ok := envMap[forbidden]; ok {
			t.Errorf("host agy renewal inherited %s=%q", forbidden, v)
		}
	}
	wantXDG := map[string]string{
		"HOME":            u.scratch,
		"XDG_CONFIG_HOME": filepath.Join(u.scratch, "host-xdg-config"),
		"XDG_CACHE_HOME":  filepath.Join(u.scratch, "host-xdg-cache"),
		"XDG_DATA_HOME":   filepath.Join(u.scratch, "host-xdg-data"),
		"XDG_RUNTIME_DIR": filepath.Join(u.scratch, "host-xdg-runtime"),
		"XDG_STATE_HOME":  filepath.Join(u.scratch, "host-xdg-state"),
	}
	for k, want := range wantXDG {
		if envMap[k] != want {
			t.Errorf("host agy renewal %s=%q, want %q", k, envMap[k], want)
		}
	}
	pwdRaw, err := os.ReadFile(filepath.Join(u.stubDir, "agy_renew_pwd.1"))
	if err != nil || strings.TrimSpace(string(pwdRaw)) != u.scratch {
		t.Errorf("host agy renewal pwd=%q (err=%v), want %q", strings.TrimSpace(string(pwdRaw)), err, u.scratch)
	}
	stdinRaw, err := os.ReadFile(filepath.Join(u.stubDir, "agy_renew_stdin.1"))
	if err != nil || strings.TrimSpace(string(stdinRaw)) != "/dev/null" {
		t.Errorf("host agy renewal stdin=%q (err=%v), want /dev/null", strings.TrimSpace(string(stdinRaw)), err)
	}
}

func TestAgyTokenWaitThenRenewInDeadZoneMargin(t *testing.T) {
	u := newAgyUniverse(t)
	// 298s = 3s above 295s cutoff: ample margin over process startup so universe.sh always sleeps.
	writeHostAgyToken(t, u.scratch, 298*time.Second, "ya29.margin-host")

	out, rc := u.verb("--harness", "agy", "shell")
	if rc != 0 {
		t.Fatalf("exit %d:\n%s", rc, out)
	}
	if !strings.Contains(out, "waiting") {
		t.Errorf("expected wait log message in output:\n%s", out)
	}
	if n := len(globStub(t, u, "agy_renew.*")); n != 1 {
		t.Fatalf("renewed %d time(s), want 1", n)
	}
	lent, err := os.ReadFile(filepath.Join(u.stubDir, "agy_lent.json"))
	if err != nil {
		t.Fatalf("read lent token: %v", err)
	}
	if !strings.Contains(string(lent), "ya29.renewed-host") {
		t.Errorf("expected renewed token after wait, got: %s", lent)
	}
}

func TestAgyTokenWaitSkipsRenewWhenExternalWriterRefreshesDuringSleep(t *testing.T) {
	u := newAgyUniverse(t)
	// 299s => ~4s sleep; key the external refresh directly on the "waiting" log line rather than
	// lock-file stat + fixed delay, so slow Python startup cannot race the refresh ahead of sleep.
	writeHostAgyToken(t, u.scratch, 299*time.Second, "ya29.before-sleep")

	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	cmd := u.command(ctx, "--harness", "agy", "shell")
	logPath := filepath.Join(u.stubDir, "wait-skip.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		t.Fatal(err)
	}
	_ = logFile.Close()

	u.eventually("lender entered wait sleep", func() bool {
		b, err := os.ReadFile(logPath)
		return err == nil && strings.Contains(string(b), "waiting")
	})
	if _, err := writeHostAgyTokenAtomic(u.scratch, 50*time.Minute, "ya29.external-writer"); err != nil {
		t.Fatalf("external writer: %v", err)
	}

	waitErr := cmd.Wait()
	outBytes, _ := os.ReadFile(logPath)
	out := string(outBytes)
	if waitErr != nil {
		t.Fatalf("universe.sh failed: %v\n%s", waitErr, out)
	}
	if !strings.Contains(out, "waiting") {
		t.Errorf("expected wait branch to run before external refresh:\n%s", out)
	}
	if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
		t.Fatalf("renewed %d time(s) after external writer refreshed during sleep, want 0", n)
	}
	lent, err := os.ReadFile(filepath.Join(u.stubDir, "agy_lent.json"))
	if err != nil {
		t.Fatalf("read lent token: %v", err)
	}
	if !strings.Contains(string(lent), "ya29.external-writer") {
		t.Errorf("expected externally refreshed token, got: %s", lent)
	}
}

// TestAgyTokenPostSleepStillInWaitOrFailBandRefusesRenew verifies that if the token after sleep is
// still in the wait band (e.g. 5m20s) or moved into fail band (10m), universe.sh refuses without calling agy.
func TestAgyTokenPostSleepStillInWaitOrFailBandRefusesRenew(t *testing.T) {
	for _, tc := range []struct {
		name     string
		postLeft time.Duration
	}{
		{"post-sleep still in wait band", 5*time.Minute + 20*time.Second},
		{"post-sleep moved into fail band", 10 * time.Minute},
	} {
		t.Run(tc.name, func(t *testing.T) {
			u := newAgyUniverse(t)
			writeHostAgyToken(t, u.scratch, 299*time.Second, "ya29.before")

			ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
			defer cancel()
			cmd := u.command(ctx, "--harness", "agy", "shell")
			logPath := filepath.Join(u.stubDir, "post-sleep.log")
			logFile, err := os.Create(logPath)
			if err != nil {
				t.Fatal(err)
			}
			cmd.Stdout = logFile
			cmd.Stderr = logFile
			if err := cmd.Start(); err != nil {
				_ = logFile.Close()
				t.Fatal(err)
			}
			_ = logFile.Close()

			u.eventually("lender entered wait sleep", func() bool {
				b, err := os.ReadFile(logPath)
				return err == nil && strings.Contains(string(b), "waiting")
			})
			if _, err := writeHostAgyTokenAtomic(u.scratch, tc.postLeft, "ya29.shifted"); err != nil {
				t.Fatalf("external writer: %v", err)
			}

			waitErr := cmd.Wait()
			outBytes, _ := os.ReadFile(logPath)
			if waitErr == nil {
				t.Fatalf("expected refusal when post-sleep plan is not renew:\n%s", outBytes)
			}
			if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
				t.Fatalf("called host agy %d time(s) when post-sleep plan was not renew, want 0", n)
			}
		})
	}
}

// TestAgyTokenCancelSignals pins cancellation across all three blocking phases (lock_wait,
// sleep_wait, host_turn), all three catchable signals (SIGTERM/143, SIGINT/130, SIGHUP/129), and
// both pid and process-group delivery, plus process-group SIGKILL during host_turn (proving
// timeout --foreground keeps the host renewal turn in the lender's process group).
func TestAgyTokenCancelSignals(t *testing.T) {
	type sigCase struct {
		name   string
		sig    syscall.Signal
		wantRC int
	}
	signals := []sigCase{
		{"SIGTERM", syscall.SIGTERM, 143},
		{"SIGINT", syscall.SIGINT, 130},
		{"SIGHUP", syscall.SIGHUP, 129},
	}
	phases := []string{"lock_wait", "sleep_wait", "host_turn"}
	targets := []string{"pid", "pgid"}

	for _, phase := range phases {
		for _, sc := range signals {
			for _, target := range targets {
				name := fmt.Sprintf("%s/%s/%s", phase, sc.name, target)
				t.Run(name, func(t *testing.T) {
					runCancelCase(t, phase, sc.sig, target, sc.wantRC, false)
				})
			}
		}
	}
	t.Run("host_turn/SIGKILL/pgid", func(t *testing.T) {
		runCancelCase(t, "host_turn", syscall.SIGKILL, "pgid", -1, true)
	})
}

func runCancelCase(t *testing.T, phase string, sig syscall.Signal, target string, wantRC int, expectSignaledKill bool) {
	t.Helper()
	u := newAgyUniverse(t)
	lockPath := agyLockPath(u)

	var heldLock *os.File
	defer func() {
		if heldLock != nil {
			_ = syscall.Flock(int(heldLock.Fd()), syscall.LOCK_UN)
			_ = heldLock.Close()
		}
	}()

	var hostTokPath string
	switch phase {
	case "lock_wait":
		hostTokPath = writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.cancel-host")
		if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
			t.Fatal(err)
		}
		var err error
		heldLock, err = os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Flock(int(heldLock.Fd()), syscall.LOCK_EX); err != nil {
			t.Fatal(err)
		}
	case "sleep_wait":
		hostTokPath = writeHostAgyToken(t, u.scratch, 305*time.Second, "ya29.cancel-host")
	case "host_turn":
		hostTokPath = writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.cancel-host")
		u.extraEnv = []string{"STUB_AGY_RENEW_SLEEP_SEC=15"}
	default:
		t.Fatalf("unknown phase %q", phase)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	// Reset TERM/INT/HUP to SIG_DFL before exec'ing universe.sh: POSIX forbids non-interactive bash
	// from trapping a signal that was SIG_IGN on entry (for example SIGHUP under a daemon/nohup parent).
	cmd := exec.CommandContext(ctx, "python3", "-c",
		"import os, signal, sys; [signal.signal(s, signal.SIG_DFL) for s in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP)]; os.execv(sys.argv[1], sys.argv[1:])",
		u.script, "--harness", "agy", "shell")
	cmd.Env = append(append([]string{}, u.baseEnv...), u.extraEnv...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	logPath := filepath.Join(u.stubDir, "cancel.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		t.Fatal(err)
	}
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		t.Fatal(err)
	}
	_ = logFile.Close()
	pid := cmd.Process.Pid

	var stubPid int
	switch phase {
	case "lock_wait":
		u.eventually("lender blocked in flock", func() bool {
			return hasChildNamed(pid, "flock")
		})
		time.Sleep(50 * time.Millisecond)
	case "sleep_wait":
		u.eventually("lender entered wait sleep", func() bool {
			b, err := os.ReadFile(logPath)
			return err == nil && strings.Contains(string(b), "waiting") && hasChildNamed(pid, "sleep")
		})
		time.Sleep(50 * time.Millisecond)
	case "host_turn":
		u.eventually("host agy renewal turn started", func() bool {
			b, err := os.ReadFile(filepath.Join(u.stubDir, "agy_renew_started.pid"))
			if err != nil {
				return false
			}
			n, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil || n <= 0 {
				return false
			}
			stubPid = n
			return true
		})
	}

	sendAt := time.Now()
	sigTarget := pid
	if target == "pgid" {
		sigTarget = -pid
	}
	if err := syscall.Kill(sigTarget, sig); err != nil {
		t.Fatalf("kill(%d, %v): %v", sigTarget, sig, err)
	}

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()
	var waitErr error
	select {
	case waitErr = <-waitDone:
	case <-time.After(3 * time.Second):
		_ = syscall.Kill(-pid, syscall.SIGKILL)
		<-waitDone
		logRaw, _ := os.ReadFile(logPath)
		t.Fatalf("lender did not exit within 3s after %v to %s during %s\nlog:\n%s", sig, target, phase, logRaw)
	}
	elapsed := time.Since(sendAt)
	if elapsed > 2*time.Second {
		t.Errorf("cancel exit took %s, want <= 2s", elapsed)
	}

	if expectSignaledKill {
		ws, ok := cmd.ProcessState.Sys().(syscall.WaitStatus)
		if !ok || !ws.Signaled() || ws.Signal() != syscall.SIGKILL {
			t.Fatalf("expected SIGKILL termination, got waitErr=%v state=%v", waitErr, cmd.ProcessState)
		}
	} else {
		var exitErr *exec.ExitError
		if !errors.As(waitErr, &exitErr) || exitErr.ExitCode() != wantRC {
			logRaw, _ := os.ReadFile(logPath)
			t.Fatalf("exit=%v (code=%d), want code %d\nlog:\n%s", waitErr, cmd.ProcessState.ExitCode(), wantRC, logRaw)
		}
	}

	// Release test's pre-held lock for lock_wait so we can assert the cancelled lender holds nothing.
	if heldLock != nil {
		_ = syscall.Flock(int(heldLock.Fd()), syscall.LOCK_UN)
		_ = heldLock.Close()
		heldLock = nil
	}

	// Lock MUST be FREE immediately after cancel exit.
	if err := exec.Command("flock", "-n", lockPath, "true").Run(); err != nil {
		t.Fatalf("agy-renew.lock still held after %v (%s) during %s: %v", sig, target, phase, err)
	}

	// For host_turn, the host agy child MUST also be dead (not orphaned into its own pgrp).
	if stubPid > 0 {
		deadline := time.Now().Add(1 * time.Second)
		for {
			err := syscall.Kill(stubPid, 0)
			if errors.Is(err, syscall.ESRCH) {
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("host agy stub pid %d still alive after %v (%s) during host_turn", stubPid, sig, target)
			}
			time.Sleep(25 * time.Millisecond)
		}
	}

	// Host token MUST remain untouched and no renewal may complete.
	if n := len(globStub(t, u, "agy_renew_done.*")); n != 0 {
		t.Fatalf("cancelled lender completed %d host renewal(s)", n)
	}
	if phase != "host_turn" {
		if _, err := os.Stat(filepath.Join(u.stubDir, "agy_renew_started.pid")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("cancelled %s lender still started host agy (err=%v)", phase, err)
		}
	}
	hostRaw, err := os.ReadFile(hostTokPath)
	if err != nil {
		t.Fatalf("read host token: %v", err)
	}
	if !strings.Contains(string(hostRaw), "ya29.cancel-host") {
		t.Fatalf("host token modified after cancel: %s", hostRaw)
	}
}

func TestAgyTokenFailsFastAboveMaxWaitWithoutCallingAgy(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 10*time.Minute, "ya29.deadzone-host")

	start := time.Now()
	out, rc := u.verb("--harness", "agy", "shell")
	elapsed := time.Since(start)
	if rc == 0 {
		t.Fatalf("expected non-zero exit for 10m dead-zone token:\n%s", out)
	}
	if !strings.Contains(out, "antigravity token wait exceeds max") || !strings.Contains(out, "retry after") {
		t.Errorf("expected wait/retry-after diagnostics, got:\n%s", out)
	}
	if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
		t.Errorf("called host agy %d time(s) on fail-fast path, want 0", n)
	}
	if _, err := os.Stat(filepath.Join(u.stubDir, "agy_lent.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("universe agy launched despite fail-fast refusal (err=%v)", err)
	}
	if elapsed > 5*time.Second {
		t.Errorf("fail-fast took %s, want immediate refusal", elapsed)
	}

	// Also confirm `run` verb exercises lend_agy_access_token and fails fast without launching.
	outRun, rcRun := u.verb("--harness", "agy", "run", "--no-follow", topic)
	if rcRun == 0 || !strings.Contains(outRun, "antigravity token wait exceeds max") {
		t.Fatalf("run verb did not fail fast on dead-zone token (rc=%d):\n%s", rcRun, outRun)
	}
	if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
		t.Errorf("run verb called host agy %d time(s) on fail-fast path, want 0", n)
	}
}

func TestAgyTokenPostRenewFailureModes(t *testing.T) {
	t.Run("noop renewal fails naming agy did not refresh", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 4*time.Minute, "ya29.stuck-host")
		u.extraEnv = []string{"STUB_AGY_RENEW_NOOP=1"}

		out, rc := u.verb("--harness", "agy", "shell")
		if rc == 0 || !strings.Contains(out, "agy did not refresh") {
			t.Fatalf("expected 'agy did not refresh' failure (rc=%d):\n%s", rc, out)
		}
		if n := len(globStub(t, u, "agy_renew.*")); n != 1 {
			t.Errorf("renewed %d time(s), want 1", n)
		}
		if _, err := os.Stat(filepath.Join(u.stubDir, "agy_lent.json")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("universe agy launched despite no-op renewal (err=%v)", err)
		}
	})

	t.Run("renew command non-zero exit fails loudly", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 4*time.Minute, "ya29.fail-host")
		u.extraEnv = []string{"STUB_AGY_RENEW_FAIL=1"}

		out, rc := u.verb("--harness", "agy", "shell")
		if rc == 0 || !strings.Contains(out, "failed to renew host antigravity access token") {
			t.Fatalf("expected renew failure message (rc=%d):\n%s", rc, out)
		}
		if n := len(globStub(t, u, "agy_renew.*")); n != 1 {
			t.Errorf("renewed %d time(s), want 1", n)
		}
	})

	t.Run("renew advancing expiry but still below floor fails without claiming noop", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 30*time.Second, "ya29.veryshort")
		u.extraEnv = []string{"STUB_AGY_RENEW_SHORT=1"}

		out, rc := u.verb("--harness", "agy", "shell")
		if rc == 0 || strings.Contains(out, "agy did not refresh") || !strings.Contains(out, "still has only") {
			t.Fatalf("expected still-short refusal (not noop) (rc=%d):\n%s", rc, out)
		}
		if n := len(globStub(t, u, "agy_renew.*")); n != 1 {
			t.Errorf("renewed %d time(s), want 1", n)
		}
	})
}

// TestAgyTokenConcurrentLendersSerializeOnSharedLock verifies that two racing lenders perform
// exactly one host renewal, and a pre-held lock blocks the lender until released.
func TestAgyTokenConcurrentLendersSerializeOnSharedLock(t *testing.T) {
	t.Run("two concurrent lenders run exactly one host renewal", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.race")
		u.extraEnv = []string{"STUB_AGY_RENEW_SLEEP_SEC=0.5"}

		wd2 := filepath.Join(u.scratch, "wd2")
		if err := os.MkdirAll(wd2, 0o755); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		type res struct {
			out string
			rc  int
		}
		results := make([]res, 2)
		for i, wd := range []string{u.workdir, wd2} {
			wg.Add(1)
			go func(idx int, dir string) {
				defer wg.Done()
				out, rc := u.verb("--dir", dir, "--harness", "agy", "shell")
				results[idx] = res{out, rc}
			}(i, wd)
		}
		wg.Wait()
		for i, r := range results {
			if r.rc != 0 {
				t.Fatalf("lender %d exited %d:\n%s", i, r.rc, r.out)
			}
		}
		if n := len(globStub(t, u, "agy_renew.*")); n != 1 {
			t.Fatalf("two concurrent lenders ran %d host renewals, want 1", n)
		}
	})

	t.Run("held shared lock blocks lender and skips renew if holder refreshes", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.held")
		lockPath := agyLockPath(u)
		if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
			t.Fatal(err)
		}
		lf, err := os.OpenFile(lockPath, os.O_CREATE|os.O_RDWR, 0o600)
		if err != nil {
			t.Fatal(err)
		}
		if err := syscall.Flock(int(lf.Fd()), syscall.LOCK_EX); err != nil {
			_ = lf.Close()
			t.Fatal(err)
		}

		done := make(chan struct{})
		var out string
		var rc int
		go func() {
			defer close(done)
			out, rc = u.verb("--harness", "agy", "shell")
		}()

		select {
		case <-done:
			_ = lf.Close()
			t.Fatalf("lender did not block while %s was locked (rc=%d):\n%s", lockPath, rc, out)
		case <-time.After(350 * time.Millisecond):
		}

		if _, err := writeHostAgyTokenAtomic(u.scratch, 50*time.Minute, "ya29.holder-refreshed"); err != nil {
			_ = lf.Close()
			t.Fatal(err)
		}
		_ = syscall.Flock(int(lf.Fd()), syscall.LOCK_UN)
		_ = lf.Close()

		<-done
		if rc != 0 {
			t.Fatalf("lender failed after lock release (rc=%d):\n%s", rc, out)
		}
		if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
			t.Fatalf("lender ran %d host renewals after lock holder refreshed, want 0", n)
		}
		lent, err := os.ReadFile(filepath.Join(u.stubDir, "agy_lent.json"))
		if err != nil || !strings.Contains(string(lent), "ya29.holder-refreshed") {
			t.Fatalf("expected lock-holder refreshed token, got err=%v body=%s", err, lent)
		}
	})
}

func TestAgyTokenInvalidInputsAndMissingToolsFailClosed(t *testing.T) {
	cases := []struct {
		name string
		body string // empty means omit file
	}{
		{"missing file", ""},
		{"invalid JSON", "{not-json"},
		{"missing access_token", `{"token":{"expiry":"2099-01-01T00:00:00Z"}}`},
		{"missing expiry", `{"token":{"access_token":"ya29.noexp"}}`},
		{"unparseable expiry", `{"token":{"access_token":"ya29.badexp","expiry":"not-a-date"}}`},
		{"naive expiry without timezone", `{"token":{"access_token":"ya29.naive","expiry":"2099-01-01T00:00:00"}}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			u := newAgyUniverse(t)
			if tc.body != "" {
				dir := filepath.Join(u.scratch, ".gemini", "antigravity-cli")
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(dir, "antigravity-oauth-token"), []byte(tc.body), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			out, rc := u.verb("--harness", "agy", "shell")
			if rc == 0 {
				t.Fatalf("expected fail-closed refusal for %s:\n%s", tc.name, out)
			}
			if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
				t.Errorf("called host agy %d time(s) on %s, want 0", n, tc.name)
			}
		})
	}

	makeFilteredBin := func(t *testing.T, u *universe, omit string) string {
		t.Helper()
		dir := filepath.Join(u.scratch, "no-"+omit+"-bin")
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		for _, tool := range []string{"bash", "python3", "mkdir", "chmod", "rm", "ps", "dirname", "cat", "sed", "tr", "sleep", "flock", "timeout"} {
			if tool == omit {
				continue
			}
			if p, err := exec.LookPath(tool); err == nil {
				_ = os.Symlink(p, filepath.Join(dir, tool))
			}
		}
		_ = os.Symlink(filepath.Join(u.scratch, "bin", "agy"), filepath.Join(dir, "agy"))
		return dir
	}

	t.Run("missing flock fails closed", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.noflock")
		u.extraEnv = []string{"PATH=" + makeFilteredBin(t, u, "flock")}
		out, rc := u.verb("--harness", "agy", "shell")
		if rc == 0 || !strings.Contains(out, "flock not on PATH") {
			t.Fatalf("expected flock refusal (rc=%d):\n%s", rc, out)
		}
		if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
			t.Errorf("renewed %d time(s) without flock, want 0", n)
		}
	})

	t.Run("missing timeout fails closed", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.notimeout")
		u.extraEnv = []string{"PATH=" + makeFilteredBin(t, u, "timeout")}
		out, rc := u.verb("--harness", "agy", "shell")
		if rc == 0 || !strings.Contains(out, "timeout not on PATH") {
			t.Fatalf("expected timeout refusal (rc=%d):\n%s", rc, out)
		}
		if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
			t.Errorf("renewed %d time(s) without timeout, want 0", n)
		}
		if _, err := os.Stat(filepath.Join(u.stubDir, "agy_renew_started.pid")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("started host agy without timeout (err=%v)", err)
		}
	})

	t.Run("unopenable lock file refuses without using inherited fd 9", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.badlock")
		// Make agy-renew.lock an unopenable directory so `exec 9>"$lock_file"` fails.
		if err := os.MkdirAll(agyLockPath(u), 0o700); err != nil {
			t.Fatal(err)
		}
		callerFd9 := filepath.Join(u.stubDir, "caller_fd9.lock")
		cmd := exec.Command("bash", "-c", fmt.Sprintf("exec 9>%q; %q --harness agy shell", callerFd9, u.script))
		cmd.Env = u.baseEnv
		outBytes, err := cmd.CombinedOutput()
		out := string(outBytes)
		if err == nil || !strings.Contains(out, "could not open lock file") {
			t.Fatalf("expected 'could not open lock file' refusal (err=%v):\n%s", err, out)
		}
		if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
			t.Errorf("renewed %d time(s) despite unopenable lock file, want 0", n)
		}
		if _, err := os.Stat(filepath.Join(u.stubDir, "agy_renew_started.pid")); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("started host agy despite unopenable lock file (err=%v)", err)
		}
	})
}

// TestAgyTokenRenewWrappedInTimeout pins that host agy renewal runs under
// `timeout --foreground -k 5 45` so a hung host turn cannot hold agy-renew.lock indefinitely and
// stays in the lender's process group.
func TestAgyTokenRenewWrappedInTimeout(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.hang")
	realTimeout, err := exec.LookPath("timeout")
	if err != nil {
		t.Skip("timeout not on PATH")
	}
	wrapper := fmt.Sprintf("#!/usr/bin/env bash\nprintf '%%s\\n' \"$*\" > \"$STUB_DIR/timeout.args\"\nshift 4\nexec %q --foreground -k 1 1 \"$@\"\n", realTimeout)
	if err := os.WriteFile(filepath.Join(u.scratch, "bin", "timeout"), []byte(wrapper), 0o755); err != nil {
		t.Fatal(err)
	}
	u.extraEnv = []string{"STUB_AGY_RENEW_SLEEP_SEC=30"}

	out, rc := u.verb("--harness", "agy", "shell")
	if rc == 0 || !strings.Contains(out, "failed to renew host antigravity access token") {
		t.Fatalf("expected timeout failure (rc=%d):\n%s", rc, out)
	}
	argsRaw, err := os.ReadFile(filepath.Join(u.stubDir, "timeout.args"))
	if err != nil {
		t.Fatalf("timeout was not invoked: %v", err)
	}
	if !strings.HasPrefix(strings.TrimSpace(string(argsRaw)), "--foreground -k 5 45 agy ") {
		t.Errorf("timeout args = %q, want prefix '--foreground -k 5 45 agy '", strings.TrimSpace(string(argsRaw)))
	}
	if err := exec.Command("flock", "-n", agyLockPath(u), "true").Run(); err != nil {
		t.Fatalf("agy-renew.lock still held after timed-out renewal: %v", err)
	}
}
