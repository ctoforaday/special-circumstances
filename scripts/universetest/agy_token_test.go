//go:build linux

package universetest

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// stubAgy stands in for `agy` on PATH for lend_agy_access_token tests.
//   - When HOME == $HOST_STUB_HOME, universe.sh is running the HOST login renewal turn: it records
//     agy_renew.<n>, and unless STUB_AGY_RENEW_NOOP or STUB_AGY_RENEW_SHORT or STUB_AGY_RENEW_FAIL
//     is set, writes a fresh 55-minute host token.
//   - Otherwise, universe.sh is running the universe shell/run: it copies the lent universe token
//     to $STUB_DIR/agy_lent.json so the test can assert refresh_token stripping and EXIT cleanup.
const stubAgy = `#!/usr/bin/env bash
set -euo pipefail
if [ "$HOME" = "$HOST_STUB_HOME" ]; then
  n=$(find "$STUB_DIR" -maxdepth 1 -name 'agy_renew.*' | wc -l)
  : > "$STUB_DIR/agy_renew.$((n + 1))"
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
import datetime, json, sys
p, mins = sys.argv[1], int(sys.argv[2])
exp = (datetime.datetime.now(datetime.timezone.utc) + datetime.timedelta(minutes=mins)).strftime("%Y-%m-%dT%H:%M:%SZ")
json.dump({"auth_method": "oauth", "token": {"access_token": "ya29.renewed-host", "refresh_token": "1//host-refresh-new", "expiry": exp}}, open(p, "w"))
PY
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
	u.baseEnv = append(u.baseEnv, "HOST_STUB_HOME="+u.scratch)
	return u
}

func writeHostAgyToken(t *testing.T, home string, left time.Duration, accessToken string) string {
	t.Helper()
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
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
		t.Fatal(err)
	}
	if err := os.WriteFile(tokPath, b, 0o600); err != nil {
		t.Fatal(err)
	}
	return tokPath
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

func TestAgyTokenRenewsImmediatelyAtOrBelowCutoff(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 4*time.Minute, "ya29.short-host")

	out, rc := u.verb("--harness", "agy", "shell")
	if rc != 0 {
		t.Fatalf("exit %d:\n%s", rc, out)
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
}

func TestAgyTokenWaitThenRenewInDeadZoneMargin(t *testing.T) {
	u := newAgyUniverse(t)
	// 4m57s = 297s: 2s above the 295s effective refresh cutoff, inside the (4m55s, 6m25s] wait band
	// (2s gives ample margin over process startup so Python never sees <= 295s before waiting).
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
	// 297s => 2s sleep; overwrite host token after 300ms to simulate an external refresher.
	writeHostAgyToken(t, u.scratch, 297*time.Second, "ya29.before-sleep")

	done := make(chan struct{})
	go func() {
		defer close(done)
		time.Sleep(300 * time.Millisecond)
		writeHostAgyToken(t, u.scratch, 50*time.Minute, "ya29.external-writer")
	}()

	out, rc := u.verb("--harness", "agy", "shell")
	<-done
	if rc != 0 {
		t.Fatalf("exit %d:\n%s", rc, out)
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

func TestAgyTokenFailsFastAboveMaxWaitWithoutCallingAgy(t *testing.T) {
	u := newAgyUniverse(t)
	// 10m left is in (6m25s, 15m): must fail fast without sleeping or invoking agy -p.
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
}

func TestAgyTokenPostRenewNoopFailsNamingNoRefresh(t *testing.T) {
	u := newAgyUniverse(t)
	writeHostAgyToken(t, u.scratch, 4*time.Minute, "ya29.stuck-host")
	u.extraEnv = []string{"STUB_AGY_RENEW_NOOP=1"}

	out, rc := u.verb("--harness", "agy", "shell")
	if rc == 0 {
		t.Fatalf("expected non-zero exit when agy exits 0 without refreshing:\n%s", out)
	}
	if !strings.Contains(out, "agy did not refresh") {
		t.Errorf("expected 'agy did not refresh' diagnostic, got:\n%s", out)
	}
	if n := len(globStub(t, u, "agy_renew.*")); n != 1 {
		t.Errorf("renewed %d time(s), want exactly 1", n)
	}
	if _, err := os.Stat(filepath.Join(u.stubDir, "agy_lent.json")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("universe agy launched despite no-op renewal (err=%v)", err)
	}
}

func TestAgyTokenMissingExpiryFailsClosedWithoutCallingAgy(t *testing.T) {
	u := newAgyUniverse(t)
	dir := filepath.Join(u.scratch, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "antigravity-oauth-token"), []byte(`{"token":{"access_token":"ya29.noexp"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	out, rc := u.verb("--harness", "agy", "shell")
	if rc == 0 {
		t.Fatalf("expected fail-closed refusal on missing token.expiry:\n%s", out)
	}
	if n := len(globStub(t, u, "agy_renew.*")); n != 0 {
		t.Errorf("called host agy %d time(s) on invalid token, want 0", n)
	}
}
