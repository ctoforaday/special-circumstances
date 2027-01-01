//go:build linux

package universetest

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"
)

// stubAgy stands in for `agy` on PATH for lend_agy_access_token tests.
//   - When HOME == $HOST_STUB_HOME, agylend is running the HOST login renewal turn:
//     traps are installed BEFORE publishing agy_renew_started.pid via builtin redirection (never a
//     foreground `mv`). Sleep starts with SIGTERM ignored so group SIGTERM tests the stub's own
//     STUB_AGY_IGNORE_TERM_ONCE handler rather than killing sleep on the first signal.
//   - Otherwise, universe.sh is running the universe shell/run: it copies the lent universe token
//     to a per-universe path $STUB_DIR/agy_lent.<workdir-base>.json, writes its environment to
//     $STUB_DIR/agy_env.<workdir-base> and exits 0.
const stubAgy = `#!/usr/bin/env bash
set -euo pipefail
if [ "${1:-}" = "plugin" ] && [ "${2:-}" = "install" ]; then
  exit 0
fi
if [ "$HOME" = "$HOST_STUB_HOME" ]; then
  if [ -n "${STUB_AGY_RENEW_SLEEP_SEC:-}" ]; then
    # Wait in the shell itself, with no child: a child in the signalled group would die of the
    # signal and end the wait early. The never-ready fd is opened before the pid is published.
    us="$(awk -v s="$STUB_AGY_RENEW_SLEEP_SEC" 'BEGIN{printf "%d", s*1000000}')"
    mkfifo "$STUB_DIR/agy_wait.$$"
    exec 8<>"$STUB_DIR/agy_wait.$$"
    if [ -n "${STUB_AGY_IGNORE_TERM_ONCE:-}" ]; then
      term_seen=0
      trap 'if [ "$term_seen" -eq 0 ]; then term_seen=1; printf "1\n" > "$STUB_DIR/agy_term_ignored"; else exit 143; fi' TERM
    else
      trap 'exit 143' TERM
    fi
    trap 'exit 130' INT
    trap 'exit 129' HUP
    end=$(( ${EPOCHREALTIME/[.,]/} + us ))
    printf '%s\n' "$$" > "$STUB_DIR/agy_renew_started.pid"
    while [ "${EPOCHREALTIME/[.,]/}" -lt "$end" ]; do
      read -r -t 0.02 -u 8 _ || true
    done
    trap - TERM INT HUP
  else
    printf '%s\n' "$$" > "$STUB_DIR/agy_renew_started.pid"
  fi
  n=$(find "$STUB_DIR" -maxdepth 1 -name 'agy_renew.*' | wc -l)
  idx=$((n + 1))
  : > "$STUB_DIR/agy_renew.$idx"
  env > "$STUB_DIR/agy_renew_env.$idx"
  pwd > "$STUB_DIR/agy_renew_pwd.$idx"
  ps -o pgid= -p $$ | tr -d ' ' > "$STUB_DIR/agy_renew_pgid.$idx"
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
wd_tag="$(basename "$(dirname "$HOME")")"
cp "$HOME/.gemini/antigravity-cli/antigravity-oauth-token" "$STUB_DIR/agy_lent.${wd_tag}.json"
env > "$STUB_DIR/agy_env.${wd_tag}"
exit 0
`

var (
	hostGoCacheOnce sync.Once
	hostGoCache     string
	hostGoModCache  string
	hostGoCacheErr  error

	builtAgylendOnce sync.Once
	builtAgylendPath string
	builtAgylendErr  error
)

func resolveHostGoCaches(t *testing.T) (string, string) {
	t.Helper()
	hostGoCacheOnce.Do(func() {
		out, err := exec.Command("go", "env", "GOCACHE", "GOMODCACHE").Output()
		if err != nil {
			hostGoCacheErr = err
			return
		}
		lines := strings.Split(strings.TrimSpace(string(out)), "\n")
		if len(lines) < 2 {
			hostGoCacheErr = fmt.Errorf("unexpected go env output: %q", string(out))
			return
		}
		hostGoCache = strings.TrimSpace(lines[0])
		hostGoModCache = strings.TrimSpace(lines[1])
	})
	if hostGoCacheErr != nil {
		t.Fatalf("resolve host Go caches: %v", hostGoCacheErr)
	}
	return hostGoCache, hostGoModCache
}

// ensureBuiltAgylend compiles scripts/agylend once per test binary so shell-side tests can stage
// $WORKDIR/bin/agylend without paying a link step on every subtest.
func ensureBuiltAgylend(t *testing.T) string {
	t.Helper()
	builtAgylendOnce.Do(func() {
		scriptsDir, err := filepath.Abs("..")
		if err != nil {
			builtAgylendErr = err
			return
		}
		dir, err := os.MkdirTemp("", "universetest-agylend-*")
		if err != nil {
			builtAgylendErr = err
			return
		}
		out := filepath.Join(dir, "agylend")
		cmd := exec.Command("go", "-C", scriptsDir, "build", "-buildvcs=false", "-o", out, "./agylend")
		if b, err := cmd.CombinedOutput(); err != nil {
			builtAgylendErr = fmt.Errorf("build scripts/agylend: %v\n%s", err, b)
			return
		}
		builtAgylendPath = out
	})
	if builtAgylendErr != nil {
		t.Fatalf("%v", builtAgylendErr)
	}
	return builtAgylendPath
}

func stageBuiltAgylend(t *testing.T, workdir string) {
	t.Helper()
	src := ensureBuiltAgylend(t)
	dst := filepath.Join(workdir, "bin", "agylend")
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Link(src, dst); err != nil {
		data, rerr := os.ReadFile(src)
		if rerr != nil {
			t.Fatal(rerr)
		}
		if werr := os.WriteFile(dst, data, 0o755); werr != nil {
			t.Fatal(werr)
		}
	}
}

func newAgyUniverse(t *testing.T) *universe {
	t.Helper()
	goCache, goModCache := resolveHostGoCaches(t)
	u := newUniverse(t)
	stageBuiltAgylend(t, u.workdir)
	bin := filepath.Join(u.scratch, "bin")
	if err := os.WriteFile(filepath.Join(bin, "agy"), []byte(stubAgy), 0o755); err != nil {
		t.Fatal(err)
	}
	filtered := make([]string, 0, len(u.baseEnv))
	for _, kv := range u.baseEnv {
		name, _, _ := strings.Cut(kv, "=")
		if strings.HasPrefix(name, "AGY_") ||
			strings.HasPrefix(name, "XDG_") ||
			strings.HasPrefix(name, "ANTIGRAVITY_") ||
			strings.HasPrefix(name, "ANTHROPIC_") ||
			name == "PLUGIN_ROOT" ||
			name == "PLUGIN_DATA" ||
			name == "SC_RELEASE_BASE_URL" ||
			name == "GOCACHE" ||
			name == "GOMODCACHE" {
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
		"GOCACHE="+goCache,
		"GOMODCACHE="+goModCache,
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

func agyLentPath(u *universe, workdir string) string {
	return filepath.Join(u.stubDir, fmt.Sprintf("agy_lent.%s.json", filepath.Base(workdir)))
}

// findChildByComm returns the PID of a direct child of ppid whose /proc/<pid>/stat comm equals name,
// or 0 if none exists.
func findChildByComm(ppid int, name string) int {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return 0
	}
	wantComm := "(" + name + ")"
	ppidStr := strconv.Itoa(ppid)
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(e.Name())
		if err != nil {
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
		if len(rest) >= 2 && rest[1] == ppidStr {
			return pid
		}
	}
	return 0
}

func waitPidDead(pid int, limit time.Duration) bool {
	if pid <= 0 {
		return true
	}
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) {
			return true
		}
		time.Sleep(15 * time.Millisecond)
	}
	return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH)
}

// waitLockFree retries `flock -n` briefly so a freshly SIGKILLed child not yet reaped by the
// kernel does not produce a spurious transient EWOULDBLOCK.
func waitLockFree(lockPath string, limit time.Duration) error {
	deadline := time.Now().Add(limit)
	var lastErr error
	for {
		lastErr = exec.Command("flock", "-n", lockPath, "true").Run()
		if lastErr == nil || time.Now().After(deadline) {
			return lastErr
		}
		time.Sleep(15 * time.Millisecond)
	}
}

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

// TestAgyTokenBuildCompilesAgylendAndMissingBinaryRefuses verifies that `universe.sh build`
// compiles scripts/agylend with -buildvcs=false using host HOME/GOCACHE/GOMODCACHE (immune to
// caller GOOS/GOFLAGS/GOWORK), and that `shell`/`run` refuse naming `universe.sh ... build` when
// $WORKDIR/bin/agylend is missing.
func TestAgyTokenBuildCompilesAgylendAndMissingBinaryRefuses(t *testing.T) {
	t.Run("missing built agylend refuses shell and run naming universe.sh build", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 45*time.Minute, "ya29.fresh")
		if err := os.Remove(filepath.Join(u.workdir, "bin", "agylend")); err != nil {
			t.Fatal(err)
		}

		for _, args := range [][]string{
			{"--harness", "agy", "shell"},
			{"--harness", "agy", "run", "--no-follow", topic},
		} {
			out, rc := u.verb(args...)
			if rc == 0 || !strings.Contains(out, "universe.sh") || !strings.Contains(out, "build") {
				t.Fatalf("args %v: expected missing-agylend refusal naming universe.sh build (rc=%d):\n%s", args, rc, out)
			}
		}
	})

	t.Run("build verb compiles scripts/agylend with -buildvcs=false and host caches", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 45*time.Minute, "ya29.fresh")
		goCache, goModCache := resolveHostGoCaches(t)
		realRepo, err := filepath.Abs("../..")
		if err != nil {
			t.Fatal(err)
		}
		// Minimal fixture repo with no plugins (so `build` compiles only scripts/agylend in <0.5s).
		fakeRepo := filepath.Join(u.scratch, "repo")
		if err := os.MkdirAll(filepath.Join(fakeRepo, ".claude-plugin"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(fakeRepo, "scripts"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.MkdirAll(filepath.Join(fakeRepo, "plugins"), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(fakeRepo, ".claude-plugin", "marketplace.json"), []byte(`{"name":"special-circumstances","plugins":[]}`), 0o644); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{"universe.sh", "universe-manifest.py", "go.mod", "go.sum", "agylend"} {
			if err := os.Symlink(filepath.Join(realRepo, "scripts", f), filepath.Join(fakeRepo, "scripts", f)); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(filepath.Join(realRepo, "shared"), filepath.Join(fakeRepo, "shared")); err != nil {
			t.Fatal(err)
		}
		// Remove pre-staged binary so `build` must compile it fresh.
		if err := os.Remove(filepath.Join(u.workdir, "bin", "agylend")); err != nil {
			t.Fatal(err)
		}
		realGo, err := exec.LookPath("go")
		if err != nil {
			t.Fatal(err)
		}
		wrapper := fmt.Sprintf("#!/usr/bin/env bash\nif [ \"${1:-}\" = \"-C\" ] && [ \"${3:-}\" = \"build\" ]; then\n  printf '%%s\\n' \"$*\" > \"$STUB_DIR/gobuild.args\"\n  env > \"$STUB_DIR/gobuild.env\"\nfi\nexec %q \"$@\"\n", realGo)
		if err := os.WriteFile(filepath.Join(u.scratch, "bin", "go"), []byte(wrapper), 0o755); err != nil {
			t.Fatal(err)
		}

		// Poison caller GOOS/GOFLAGS/GOWORK to prove build isolates the agylend build from them.
		cmd := exec.Command(filepath.Join(fakeRepo, "scripts", "universe.sh"), "--dir", u.workdir, "--harness", "agy", "build")
		cmd.Env = append(append([]string{}, u.baseEnv...),
			"GOOS=windows",
			"GOFLAGS=-invalid-flag",
			"GOWORK=/nonexistent/go.work",
		)
		outBytes, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("universe.sh --harness agy build failed: %v\n%s", err, outBytes)
		}
		argsRaw, err := os.ReadFile(filepath.Join(u.stubDir, "gobuild.args"))
		if err != nil {
			t.Fatalf("go build was not invoked for scripts/agylend: %v", err)
		}
		if !strings.Contains(string(argsRaw), "-buildvcs=false") || !strings.Contains(string(argsRaw), "./agylend") {
			t.Errorf("go build args = %q, want -buildvcs=false and ./agylend", strings.TrimSpace(string(argsRaw)))
		}
		envRaw, err := os.ReadFile(filepath.Join(u.stubDir, "gobuild.env"))
		if err != nil {
			t.Fatal(err)
		}
		envMap := map[string]string{}
		for _, line := range strings.Split(string(envRaw), "\n") {
			if k, v, ok := strings.Cut(line, "="); ok {
				envMap[k] = v
			}
		}
		for k, want := range map[string]string{
			"HOME":           u.scratch,
			"XDG_CACHE_HOME": filepath.Join(u.scratch, "host-xdg-cache"),
			"GOCACHE":        goCache,
			"GOMODCACHE":     goModCache,
		} {
			if envMap[k] != want {
				t.Errorf("go build %s = %q, want %q", k, envMap[k], want)
			}
		}
		if _, err := os.Stat(filepath.Join(u.workdir, "bin", "agylend")); err != nil {
			t.Fatalf("expected built $WORKDIR/bin/agylend: %v", err)
		}
	})
}

func TestAgyTokenStagesWhenFreshStripsRefreshAndPreservesCompanions(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 45*time.Minute, "ya29.fresh-host")
	// Write host companion files and pre-existing universe companion files (as `build` installs).
	hostDir := filepath.Join(u.scratch, ".gemini", "antigravity-cli")
	if err := os.WriteFile(filepath.Join(hostDir, "antigravity_state.pbtxt"), []byte("host-state\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(hostDir, "installation_id"), []byte("host-install"), 0o600); err != nil {
		t.Fatal(err)
	}
	univDir := filepath.Join(u.workdir, "home", ".gemini", "antigravity-cli")
	if err := os.MkdirAll(univDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(univDir, "antigravity_state.pbtxt"), []byte("universe-state\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(univDir, "installation_id"), []byte("universe-install"), 0o600); err != nil {
		t.Fatal(err)
	}

	out, rc := u.verb("--harness", "agy", "shell")
	if rc != 0 {
		t.Fatalf("exit %d:\n%s", rc, out)
	}
	if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
		t.Fatalf("renewed %d time(s) for fresh 45m token, want 0", n)
	}
	lent, err := os.ReadFile(agyLentPath(u, u.workdir))
	if err != nil {
		t.Fatalf("read lent token: %v", err)
	}
	if !strings.Contains(string(lent), "ya29.fresh-host") {
		t.Errorf("lent token missing access_token: %s", lent)
	}
	if strings.Contains(string(lent), "refresh_token") || strings.Contains(string(lent), "secret-host-refresh") {
		t.Errorf("lent token leaked refresh_token: %s", lent)
	}
	universeTok := filepath.Join(univDir, "antigravity-oauth-token")
	if _, err := os.Stat(universeTok); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("lent universe token survived shell exit (err=%v)", err)
	}
	// lend_agy_access_token writes ONLY the token file; companion files stay untouched.
	if b, err := os.ReadFile(filepath.Join(univDir, "antigravity_state.pbtxt")); err != nil || string(b) != "universe-state\n" {
		t.Errorf("lend_agy_access_token overwrote antigravity_state.pbtxt: err=%v body=%q", err, string(b))
	}
	if b, err := os.ReadFile(filepath.Join(univDir, "installation_id")); err != nil || string(b) != "universe-install" {
		t.Errorf("lend_agy_access_token overwrote installation_id: err=%v body=%q", err, string(b))
	}
}

// Under Antigravity no Claude subscription token is lent, so nothing states a plan to setup: the
// client starts without FEOV_LENT_SUBSCRIPTION even when the caller's shell holds one.
func TestAnAntigravityShellStatesNoLentSubscription(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 45*time.Minute, "ya29.fresh-host")
	writeHostPlan(t, u.scratch)
	u.extraEnv = []string{"FEOV_LENT_SUBSCRIPTION=" + statedPlan}
	out, rc := u.verb("--harness", "agy", "shell")
	if rc != 0 {
		t.Fatalf("exit %d:\n%s", rc, out)
	}
	env := u.readStub("agy_env." + filepath.Base(u.workdir))
	if !strings.Contains(env, "HOME="+filepath.Join(u.workdir, "home")) {
		t.Fatalf("the stub's environment is not the universe shell's:\n%s", env)
	}
	if strings.Contains(env, "FEOV_LENT_SUBSCRIPTION") {
		t.Errorf("an Antigravity shell, which is lent no Claude token, started with a stated plan:\n%s", env)
	}
}

// TestAgyTokenRenewsImmediatelyAtOrBelowCutoff pins immediate renewal through universe.sh ->
// $WORKDIR/bin/agylend, detached-child O_CLOEXEC lock fd non-inheritance, env stripping across
// ANTIGRAVITY_*/ANTHROPIC_*/CLAUDE_*/FEOV_*/PLUGIN_ROOT/SC_RELEASE_BASE_URL, host XDG_*
// preservation, process-group membership, cwd=HOST_HOME, and stdin=/dev/null with a live pipe.
func TestAgyTokenRenewsImmediatelyAtOrBelowCutoff(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 4*time.Minute, "ya29.short-host")
	u.extraEnv = []string{
		"STUB_AGY_SPAWN_DETACHED=1",
		"ANTIGRAVITY_LEAK_TEST=should-be-stripped",
		"ANTHROPIC_LEAK_TEST=should-be-stripped",
		"CLAUDE_LEAK_TEST=should-be-stripped",
		"FEOV_LEAK_TEST=should-be-stripped",
		"PLUGIN_ROOT=/universe/plugin",
	}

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
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	cmd.Stdin = pr
	var buf bytes.Buffer
	cmd.Stdout = &buf
	cmd.Stderr = &buf
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	_ = pr.Close()
	universePid := cmd.Process.Pid
	if err := cmd.Wait(); err != nil {
		t.Fatalf("universe.sh failed: %v\n%s", err, buf.String())
	}

	if n := len(globStub(t, u, "agy_renew.*")); n != 1 {
		t.Fatalf("renewed %d time(s), want 1", n)
	}
	lent, err := os.ReadFile(agyLentPath(u, u.workdir))
	if err != nil {
		t.Fatalf("read lent token: %v", err)
	}
	if !strings.Contains(string(lent), "ya29.renewed-host") || strings.Contains(string(lent), "refresh_token") {
		t.Errorf("unexpected lent token after renew: %s", lent)
	}

	// Detached setsid child is still alive, yet agy-renew.lock MUST be free immediately.
	if err := exec.Command("flock", "-n", agyLockPath(u), "true").Run(); err != nil {
		t.Fatalf("agy-renew.lock still held after lender exited: %v", err)
	}

	// Host turn must stay in the universe/agylend process group.
	pgidRaw, err := os.ReadFile(filepath.Join(u.stubDir, "agy_renew_pgid.1"))
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.TrimSpace(string(pgidRaw)); got != strconv.Itoa(universePid) {
		t.Errorf("host agy renewal pgid = %s, want universe pgid %d", got, universePid)
	}

	envRaw, err := os.ReadFile(filepath.Join(u.stubDir, "agy_renew_env.1"))
	if err != nil {
		t.Fatal(err)
	}
	envMap := map[string]string{}
	for _, line := range strings.Split(string(envRaw), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			envMap[k] = v
		}
	}
	for _, forbidden := range []string{
		"SC_RELEASE_BASE_URL",
		"ANTIGRAVITY_LEAK_TEST",
		"ANTHROPIC_LEAK_TEST",
		"CLAUDE_LEAK_TEST",
		"FEOV_LEAK_TEST",
		"CLAUDE_CONFIG_DIR",
		"FEOV_RUN",
		"PLUGIN_ROOT",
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
	writeHostAgyToken(t, u.scratch, 297*time.Second, "ya29.margin-host")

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
	lent, err := os.ReadFile(agyLentPath(u, u.workdir))
	if err != nil {
		t.Fatalf("read lent token: %v", err)
	}
	if !strings.Contains(string(lent), "ya29.renewed-host") {
		t.Errorf("expected renewed token after wait, got: %s", lent)
	}
}

func TestAgyTokenWaitSkipsRenewWhenExternalWriterRefreshesDuringSleep(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 298*time.Second, "ya29.before-sleep")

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
	if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
		t.Fatalf("renewed %d time(s) after external writer refreshed during sleep, want 0", n)
	}
	lent, err := os.ReadFile(agyLentPath(u, u.workdir))
	if err != nil {
		t.Fatalf("read lent token: %v", err)
	}
	if !strings.Contains(string(lent), "ya29.external-writer") {
		t.Errorf("expected externally refreshed token, got: %s", lent)
	}
}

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
			writeHostAgyToken(t, u.scratch, 298*time.Second, "ya29.before")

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

// TestAgyTokenNohupIgnoresSighupAndCompletes verifies that when universe.sh is launched with
// SIGHUP ignored (as under nohup), agylend honours signal.Ignored(SIGHUP) and completes.
func TestAgyTokenNohupIgnoresSighupAndCompletes(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.nohup")
	u.extraEnv = []string{"STUB_AGY_RENEW_SLEEP_SEC=0.3"}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-c",
		"import os, signal, sys; signal.signal(signal.SIGHUP, signal.SIG_IGN); os.execv(sys.argv[1], sys.argv[1:])",
		u.script, "--harness", "agy", "shell")
	cmd.Env = append(append([]string{}, u.baseEnv...), u.extraEnv...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	logPath := filepath.Join(u.stubDir, "nohup.log")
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

	u.eventually("host agy renewal started under nohup", func() bool {
		b, err := os.ReadFile(filepath.Join(u.stubDir, "agy_renew_started.pid"))
		return err == nil && len(strings.TrimSpace(string(b))) > 0
	})
	if err := syscall.Kill(-cmd.Process.Pid, syscall.SIGHUP); err != nil {
		t.Fatalf("killpg SIGHUP: %v", err)
	}
	if err := cmd.Wait(); err != nil {
		logRaw, _ := os.ReadFile(logPath)
		t.Fatalf("nohup'd universe.sh failed on SIGHUP: %v\n%s", err, logRaw)
	}
	lent, err := os.ReadFile(agyLentPath(u, u.workdir))
	if err != nil || !strings.Contains(string(lent), "ya29.renewed-host") {
		t.Fatalf("expected renewed token after nohup SIGHUP, got err=%v body=%s", err, lent)
	}
}

// TestAgyTokenCancelMatrix pins cancellation through the real universe.sh + built $WORKDIR/bin/agylend
// over the process-substitution pipe across all three phases (lock_wait, sleep_wait, host_turn):
//   - SIGTERM, SIGINT, SIGHUP, SIGKILL to universe.sh pid and to pgid
//   - SIGINT pid-only directly to agylend
//   - SIGKILL pid-only directly to agylend (verifying Pdeathsig: SIGKILL on the agy child)
//   - host_turn with a stub that ignores SIGTERM once (verifying TERM->KILL escalation)
func TestAgyTokenCancelMatrix(t *testing.T) {
	type cancelCase struct {
		name           string
		sig            syscall.Signal
		target         string // "pid" (universe.sh), "pgid", or "agylend"
		ignoreTermOnce bool
	}
	baseCases := []cancelCase{
		{"SIGTERM/pid", syscall.SIGTERM, "pid", false},
		{"SIGTERM/pgid", syscall.SIGTERM, "pgid", false},
		{"SIGINT/pid", syscall.SIGINT, "pid", false},
		{"SIGINT/pgid", syscall.SIGINT, "pgid", false},
		{"SIGHUP/pid", syscall.SIGHUP, "pid", false},
		{"SIGHUP/pgid", syscall.SIGHUP, "pgid", false},
		{"SIGKILL/pid", syscall.SIGKILL, "pid", false},
		{"SIGKILL/pgid", syscall.SIGKILL, "pgid", false},
		{"SIGINT/agylend_pid", syscall.SIGINT, "agylend", false},
	}
	for _, phase := range []string{"lock_wait", "sleep_wait", "host_turn"} {
		for _, cc := range baseCases {
			t.Run(phase+"/"+cc.name, func(t *testing.T) {
				if cc.sig == syscall.SIGKILL && cc.target == "pid" && runtime.GOOS != "linux" {
					t.Skip("SIGKILL to universe.sh pid depends on Linux PR_SET_PDEATHSIG")
				}
				runCancelCase(t, phase, cc.sig, cc.target, cc.ignoreTermOnce)
			})
		}
	}
	for _, cc := range []cancelCase{
		{"SIGKILL/agylend_pid", syscall.SIGKILL, "agylend", false},
		{"ignore_term_once/SIGTERM/pid", syscall.SIGTERM, "pid", true},
		{"ignore_term_once/SIGTERM/pgid", syscall.SIGTERM, "pgid", true},
		{"ignore_term_once/SIGINT/pid", syscall.SIGINT, "pid", true},
		{"ignore_term_once/SIGINT/pgid", syscall.SIGINT, "pgid", true},
		{"ignore_term_once/SIGHUP/pid", syscall.SIGHUP, "pid", true},
	} {
		t.Run("host_turn/"+cc.name, func(t *testing.T) {
			if cc.sig == syscall.SIGKILL && cc.target == "agylend" && runtime.GOOS != "linux" {
				t.Skip("SIGKILL to agylend pid depends on Linux Pdeathsig on the agy child")
			}
			runCancelCase(t, "host_turn", cc.sig, cc.target, cc.ignoreTermOnce)
		})
	}
}

func runCancelCase(t *testing.T, phase string, sig syscall.Signal, target string, ignoreTermOnce bool) {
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
		if ignoreTermOnce {
			u.extraEnv = append(u.extraEnv, "STUB_AGY_IGNORE_TERM_ONCE=1")
		}
	default:
		t.Fatalf("unknown phase %q", phase)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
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
	universePid := cmd.Process.Pid

	var agylendPid, stubPid int
	t.Cleanup(func() {
		if agylendPid > 0 {
			_ = syscall.Kill(agylendPid, syscall.SIGKILL)
		}
		if stubPid > 0 {
			_ = syscall.Kill(stubPid, syscall.SIGKILL)
		}
	})

	switch phase {
	case "lock_wait":
		u.eventually("agylend started and waiting on lock", func() bool {
			agylendPid = findChildByComm(universePid, "agylend")
			return agylendPid > 0
		})
		time.Sleep(60 * time.Millisecond)
	case "sleep_wait":
		u.eventually("agylend entered wait sleep", func() bool {
			agylendPid = findChildByComm(universePid, "agylend")
			b, err := os.ReadFile(logPath)
			return agylendPid > 0 && err == nil && strings.Contains(string(b), "waiting")
		})
	case "host_turn":
		u.eventually("host agy renewal turn started", func() bool {
			agylendPid = findChildByComm(universePid, "agylend")
			b, err := os.ReadFile(filepath.Join(u.stubDir, "agy_renew_started.pid"))
			if err != nil {
				return false
			}
			n, err := strconv.Atoi(strings.TrimSpace(string(b)))
			if err != nil || n <= 0 {
				return false
			}
			stubPid = n
			return agylendPid > 0
		})
	}

	var sigTarget int
	switch target {
	case "pid":
		sigTarget = universePid
	case "pgid":
		sigTarget = -universePid
	case "agylend":
		sigTarget = agylendPid
	default:
		t.Fatalf("unknown target %q", target)
	}

	bound := 2 * time.Second
	if ignoreTermOnce {
		bound = 4 * time.Second
	}
	sendAt := time.Now()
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
	case <-time.After(bound + time.Second):
		_ = syscall.Kill(-universePid, syscall.SIGKILL)
		<-waitDone
		logRaw, _ := os.ReadFile(logPath)
		t.Fatalf("universe.sh did not exit within %s after %v to %s during %s\nlog:\n%s", bound+time.Second, sig, target, phase, logRaw)
	}
	if waitErr == nil {
		logRaw, _ := os.ReadFile(logPath)
		t.Fatalf("universe.sh exited 0 after %v (%s) during %s\nlog:\n%s", sig, target, phase, logRaw)
	}

	if !waitPidDead(agylendPid, bound) {
		t.Fatalf("agylend pid %d still alive after %s (%v to %s during %s)", agylendPid, bound, sig, target, phase)
	}
	if elapsed := time.Since(sendAt); elapsed > bound {
		t.Errorf("cancel took %s, want <= %s", elapsed, bound)
	}

	if stubPid > 0 && !waitPidDead(stubPid, 1*time.Second) {
		t.Fatalf("host agy stub pid %d still alive after %v (%s) during %s", stubPid, sig, target, phase)
	}

	if heldLock != nil {
		_ = syscall.Flock(int(heldLock.Fd()), syscall.LOCK_UN)
		_ = heldLock.Close()
		heldLock = nil
	}

	if err := waitLockFree(lockPath, 500*time.Millisecond); err != nil {
		t.Fatalf("agy-renew.lock still held after %v (%s) during %s: %v", sig, target, phase, err)
	}

	if n := len(globStub(t, u, "agy_renew_done.*")); n != 0 {
		t.Fatalf("cancelled lender completed %d host renewal(s)", n)
	}
	if phase != "host_turn" {
		if _, err := os.Stat(filepath.Join(u.stubDir, "agy_renew_started.pid")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("cancelled %s lender still started host agy (err=%v)", phase, err)
		}
	}
	hostRaw, err := os.ReadFile(hostTokPath)
	if err != nil || !strings.Contains(string(hostRaw), "ya29.cancel-host") {
		t.Fatalf("host token modified after cancel (err=%v): %s", err, hostRaw)
	}
	stagedTok := filepath.Join(u.workdir, "home", ".gemini", "antigravity-cli", "antigravity-oauth-token")
	if _, err := os.Stat(stagedTok); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("left staged token behind after cancel (err=%v)", err)
	}
}

// TestAgyTokenCancelJitterStress sends signals with randomised 0-20 ms delays right after the
// "renewing through the host login" log line across 240 iterations through the real universe.sh
// (30 iterations each across TERM/INT/HUP/KILL pid+pgid), asserting bounded exit, non-zero status,
// no leftover agylend/agy, lock free, host token unchanged, and no staged token.
func TestAgyTokenCancelJitterStress(t *testing.T) {
	type arm struct {
		name   string
		sig    syscall.Signal
		target string
	}
	arms := []arm{
		{"SIGTERM/pid", syscall.SIGTERM, "pid"},
		{"SIGTERM/pgid", syscall.SIGTERM, "pgid"},
		{"SIGINT/pid", syscall.SIGINT, "pid"},
		{"SIGINT/pgid", syscall.SIGINT, "pgid"},
		{"SIGHUP/pid", syscall.SIGHUP, "pid"},
		{"SIGHUP/pgid", syscall.SIGHUP, "pgid"},
		{"SIGKILL/pid", syscall.SIGKILL, "pid"},
		{"SIGKILL/pgid", syscall.SIGKILL, "pgid"},
	}

	const totalIters = 240
	const workers = 6
	rng := rand.New(rand.NewSource(1947))
	type job struct {
		iter  int
		arm   arm
		delay time.Duration
	}
	jobs := make(chan job, totalIters)
	for i := 0; i < totalIters; i++ {
		jobs <- job{
			iter:  i,
			arm:   arms[i%len(arms)],
			delay: time.Duration(rng.Intn(21)) * time.Millisecond,
		}
	}
	close(jobs)

	ensureBuiltAgylend(t)

	errCh := make(chan error, totalIters)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := range jobs {
				if err := runJitterIteration(t, j.arm.sig, j.arm.target, j.delay); err != nil {
					errCh <- fmt.Errorf("iter %d (%s, delay %s): %w", j.iter, j.arm.name, j.delay, err)
					return
				}
			}
		}()
	}
	wg.Wait()
	close(errCh)
	for err := range errCh {
		t.Fatal(err)
	}
}

func runJitterIteration(t *testing.T, sig syscall.Signal, target string, delay time.Duration) error {
	u := newAgyUniverse(t)
	hostTokPath := writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.jitter-host")
	u.extraEnv = []string{"STUB_AGY_RENEW_SLEEP_SEC=5"}

	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "python3", "-c",
		"import os, signal, sys; [signal.signal(s, signal.SIG_DFL) for s in (signal.SIGTERM, signal.SIGINT, signal.SIGHUP)]; os.execv(sys.argv[1], sys.argv[1:])",
		u.script, "--harness", "agy", "shell")
	cmd.Env = append(append([]string{}, u.baseEnv...), u.extraEnv...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	logPath := filepath.Join(u.stubDir, "jitter.log")
	logFile, err := os.Create(logPath)
	if err != nil {
		return err
	}
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	if err := cmd.Start(); err != nil {
		_ = logFile.Close()
		return err
	}
	_ = logFile.Close()
	universePid := cmd.Process.Pid

	var agylendPid int
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if agylendPid == 0 {
			agylendPid = findChildByComm(universePid, "agylend")
		}
		if agylendPid > 0 {
			if b, err := os.ReadFile(logPath); err == nil && strings.Contains(string(b), "renewing through the host login") {
				break
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	if agylendPid == 0 {
		_ = syscall.Kill(-universePid, syscall.SIGKILL)
		_ = cmd.Wait()
		return fmt.Errorf("agylend never appeared before deadline")
	}
	if delay > 0 {
		time.Sleep(delay)
	}
	sigTarget := universePid
	if target == "pgid" {
		sigTarget = -universePid
	}
	_ = syscall.Kill(sigTarget, sig)

	waitDone := make(chan error, 1)
	go func() { waitDone <- cmd.Wait() }()
	var waitErr error
	select {
	case waitErr = <-waitDone:
	case <-time.After(3 * time.Second):
		_ = syscall.Kill(-universePid, syscall.SIGKILL)
		<-waitDone
		return fmt.Errorf("universe.sh hung >3s")
	}
	if waitErr == nil {
		return fmt.Errorf("universe.sh exited 0 after cancel")
	}
	if !waitPidDead(agylendPid, 3*time.Second) {
		_ = syscall.Kill(agylendPid, syscall.SIGKILL)
		return fmt.Errorf("agylend pid %d still alive >3s", agylendPid)
	}
	if b, err := os.ReadFile(filepath.Join(u.stubDir, "agy_renew_started.pid")); err == nil {
		if spid, err := strconv.Atoi(strings.TrimSpace(string(b))); err == nil && spid > 0 {
			if !waitPidDead(spid, 1*time.Second) {
				_ = syscall.Kill(spid, syscall.SIGKILL)
				return fmt.Errorf("stub agy pid %d still alive after cancel", spid)
			}
		}
	}
	if err := waitLockFree(agyLockPath(u), 500*time.Millisecond); err != nil {
		return fmt.Errorf("lock still held: %w", err)
	}
	if dones, _ := filepath.Glob(filepath.Join(u.stubDir, "agy_renew_done.*")); len(dones) != 0 {
		return fmt.Errorf("renewal completed after cancel (%d)", len(dones))
	}
	hostRaw, err := os.ReadFile(hostTokPath)
	if err != nil || !strings.Contains(string(hostRaw), "ya29.jitter-host") {
		return fmt.Errorf("host token changed after cancel: err=%v body=%s", err, hostRaw)
	}
	stagedTok := filepath.Join(u.workdir, "home", ".gemini", "antigravity-cli", "antigravity-oauth-token")
	if _, err := os.Stat(stagedTok); !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("left staged token behind after cancel (err=%v)", err)
	}
	return nil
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
	if _, err := os.Stat(agyLentPath(u, u.workdir)); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("universe agy launched despite fail-fast refusal (err=%v)", err)
	}
	if elapsed > 5*time.Second {
		t.Errorf("fail-fast took %s, want immediate refusal", elapsed)
	}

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
		if _, err := os.Stat(agyLentPath(u, u.workdir)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("universe agy launched despite no-op renewal (err=%v)", err)
		}
	})

	t.Run("renew command non-zero exit fails loudly", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 4*time.Minute, "ya29.fail-host")
		u.extraEnv = []string{"STUB_AGY_RENEW_FAIL=1"}

		out, rc := u.verb("--harness", "agy", "shell")
		if rc == 0 || !strings.Contains(out, "automatic renewal failed") {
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
		if rc == 0 || strings.Contains(out, "agy did not refresh") || !strings.Contains(out, "below minimum lifetime") {
			t.Fatalf("expected still-short refusal (not noop) (rc=%d):\n%s", rc, out)
		}
		if n := len(globStub(t, u, "agy_renew.*")); n != 1 {
			t.Errorf("renewed %d time(s), want 1", n)
		}
	})
}

// TestAgyTokenConcurrentLendersSerializeOnSharedLock verifies that two racing lenders perform
// exactly one host renewal and each receives its own lent token, and that a pre-held lock blocks
// the lender until released.
func TestAgyTokenConcurrentLendersSerializeOnSharedLock(t *testing.T) {
	t.Run("two concurrent lenders run exactly one host renewal", func(t *testing.T) {
		u := newAgyUniverse(t)
		writeHostAgyToken(t, u.scratch, 3*time.Minute, "ya29.race")
		u.extraEnv = []string{"STUB_AGY_RENEW_SLEEP_SEC=0.5"}

		wd2 := filepath.Join(u.scratch, "wd2")
		if err := os.MkdirAll(wd2, 0o755); err != nil {
			t.Fatal(err)
		}
		stageBuiltAgylend(t, wd2)
		var wg sync.WaitGroup
		type res struct {
			out string
			rc  int
		}
		wds := []string{u.workdir, wd2}
		results := make([]res, len(wds))
		for i, wd := range wds {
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
		for _, wd := range wds {
			lent, err := os.ReadFile(agyLentPath(u, wd))
			if err != nil || !strings.Contains(string(lent), "ya29.renewed-host") || strings.Contains(string(lent), "refresh_token") {
				t.Errorf("workdir %s lent invalid token (err=%v): %s", wd, err, lent)
			}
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
		lent, err := os.ReadFile(agyLentPath(u, u.workdir))
		if err != nil || !strings.Contains(string(lent), "ya29.holder-refreshed") {
			t.Fatalf("expected lock-holder refreshed token, got err=%v body=%s", err, lent)
		}
	})
}

func TestAgyTokenInvalidInputsFailClosed(t *testing.T) {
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
}
