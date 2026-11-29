package testhome

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestStageAgyAccessTokenWiresRenewHostAgyToken pins the production StageAgyAccessToken wiring
// through renewHostAgyTokenFn so passing a nil renewer fails in CI (closes X4b).
func TestStageAgyAccessTokenWiresRenewHostAgyToken(t *testing.T) {
	host := t.TempDir()
	cache := t.TempDir()
	t.Setenv("HOME", host)
	t.Setenv("USERPROFILE", host)
	t.Setenv("XDG_CACHE_HOME", cache)

	tokPath := filepath.Join(host, ".gemini", "antigravity-cli", "antigravity-oauth-token")
	if err := os.MkdirAll(filepath.Dir(tokPath), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(tokPath, []byte(`{"token":{"access_token":"ya29.expired","refresh_token":"1//r","expiry":"2020-01-01T00:00:00Z"}}`), 0o600); err != nil {
		t.Fatal(err)
	}

	orig := renewHostAgyTokenFn
	t.Cleanup(func() { renewHostAgyTokenFn = orig })
	calls := 0
	renewHostAgyTokenFn = func(hh string) error {
		calls++
		fresh := time.Now().Add(50 * time.Minute).UTC().Format(time.RFC3339)
		return os.WriteFile(filepath.Join(hh, ".gemini", "antigravity-cli", "antigravity-oauth-token"),
			[]byte(fmt.Sprintf(`{"auth_method":"oauth","token":{"access_token":"ya29.renewed","refresh_token":"1//r2","expiry":%q}}`, fresh)), 0o600)
	}

	fake := t.TempDir()
	if err := StageAgyAccessToken(fake); err != nil {
		t.Fatalf("StageAgyAccessToken: %v", err)
	}
	if calls != 1 {
		t.Fatalf("renewHostAgyTokenFn called %d times, want 1", calls)
	}
	staged, err := os.ReadFile(filepath.Join(fake, ".gemini", "antigravity-cli", "antigravity-oauth-token"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(staged), "ya29.renewed") || strings.Contains(string(staged), "refresh_token") {
		t.Fatalf("staged token invalid: %s", string(staged))
	}
}

// TestStageAgyAccessTokenWaitThenRenew exercises the (4m55s, 6m25s] wait-then-renew branch end to
// end with an injected clock sleep so it runs deterministically in 0ms and proves it sleeps to
// 4m55s (below AgyRefreshThreshold), renews once, and stages the fresh token.
func TestStageAgyAccessTokenWaitThenRenew(t *testing.T) {
	host := t.TempDir()
	cache := t.TempDir()
	t.Setenv("HOME", host)
	t.Setenv("USERPROFILE", host)
	t.Setenv("XDG_CACHE_HOME", cache)

	tokPath := filepath.Join(host, ".gemini", "antigravity-cli", "antigravity-oauth-token")
	if err := os.MkdirAll(filepath.Dir(tokPath), 0o700); err != nil {
		t.Fatal(err)
	}
	inBand := time.Now().Add(5*time.Minute + 20*time.Second).UTC().Format(time.RFC3339)
	if err := os.WriteFile(tokPath, []byte(fmt.Sprintf(`{"token":{"access_token":"ya29.inband","refresh_token":"1//r","expiry":%q}}`, inBand)), 0o600); err != nil {
		t.Fatal(err)
	}

	origRenew := renewHostAgyTokenFn
	origSleep := sleepAgyRenewFn
	origNow := nowAgyRenewFn
	t.Cleanup(func() {
		renewHostAgyTokenFn = origRenew
		sleepAgyRenewFn = origSleep
		nowAgyRenewFn = origNow
	})

	fakeNow := time.Now()
	nowAgyRenewFn = func() time.Time { return fakeNow }
	var slept []time.Duration
	sleepAgyRenewFn = func(d time.Duration) {
		slept = append(slept, d)
		fakeNow = fakeNow.Add(d)
	}
	calls := 0
	renewHostAgyTokenFn = func(hh string) error {
		calls++
		fresh := fakeNow.Add(55 * time.Minute).UTC().Format(time.RFC3339)
		return os.WriteFile(filepath.Join(hh, ".gemini", "antigravity-cli", "antigravity-oauth-token"),
			[]byte(fmt.Sprintf(`{"auth_method":"oauth","token":{"access_token":"ya29.afterwait","refresh_token":"1//r2","expiry":%q}}`, fresh)), 0o600)
	}

	fake := t.TempDir()
	if err := StageAgyAccessToken(fake); err != nil {
		t.Fatalf("StageAgyAccessToken in (4m55s, 6m25s] band: %v", err)
	}
	if len(slept) != 1 || slept[0] < 20*time.Second || slept[0] > 30*time.Second {
		t.Fatalf("expected single wait around 25s (20s + 5s margin), got %v", slept)
	}
	if calls != 1 {
		t.Fatalf("renewHostAgyTokenFn called %d times, want 1", calls)
	}
	staged, err := os.ReadFile(filepath.Join(fake, ".gemini", "antigravity-cli", "antigravity-oauth-token"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(staged), "ya29.afterwait") || strings.Contains(string(staged), "refresh_token") {
		t.Fatalf("staged token invalid after wait-then-renew: %s", string(staged))
	}

	// M4: if another writer (e.g. host agy or universe.sh) refreshes the token during sleep,
	// post-sleep re-check stages the refreshed token and skips renewHostAgyTokenFn (0 calls).
	t.Run("skips renew when external writer refreshes token during sleep (M4)", func(t *testing.T) {
		inBand2 := fakeNow.Add(5*time.Minute + 15*time.Second).UTC().Format(time.RFC3339)
		if err := os.WriteFile(tokPath, []byte(fmt.Sprintf(`{"token":{"access_token":"ya29.beforewait","refresh_token":"1//r","expiry":%q}}`, inBand2)), 0o600); err != nil {
			t.Fatal(err)
		}
		sleepCalls := 0
		sleepAgyRenewFn = func(d time.Duration) {
			sleepCalls++
			fakeNow = fakeNow.Add(d)
			fresh := fakeNow.Add(55 * time.Minute).UTC().Format(time.RFC3339)
			_ = os.WriteFile(tokPath, []byte(fmt.Sprintf(`{"auth_method":"oauth","token":{"access_token":"ya29.external","refresh_token":"1//r3","expiry":%q}}`, fresh)), 0o600)
		}
		renewCalls := 0
		renewHostAgyTokenFn = func(string) error {
			renewCalls++
			return fmt.Errorf("unexpected renew after external refresh during sleep")
		}
		fake2 := t.TempDir()
		if err := StageAgyAccessToken(fake2); err != nil {
			t.Fatalf("StageAgyAccessToken after external refresh during sleep: %v", err)
		}
		if sleepCalls != 1 {
			t.Fatalf("sleep called %d times, want 1", sleepCalls)
		}
		if renewCalls != 0 {
			t.Fatalf("renew called %d times after external refresh during sleep, want 0", renewCalls)
		}
		staged2, err := os.ReadFile(filepath.Join(fake2, ".gemini", "antigravity-cli", "antigravity-oauth-token"))
		if err != nil || !strings.Contains(string(staged2), "ya29.external") {
			t.Fatalf("expected externally refreshed token staged, got err=%v body=%s", err, string(staged2))
		}
	})

	t.Run("fails fast through StageAgyAccessToken without sleeping or renewing in (6m25s, 15m)", func(t *testing.T) {
		midBand := fakeNow.Add(10 * time.Minute).UTC().Format(time.RFC3339)
		if err := os.WriteFile(tokPath, []byte(fmt.Sprintf(`{"token":{"access_token":"ya29.midband","refresh_token":"1//r","expiry":%q}}`, midBand)), 0o600); err != nil {
			t.Fatal(err)
		}
		sleepCalls := 0
		sleepAgyRenewFn = func(time.Duration) { sleepCalls++ }
		renewCalls := 0
		renewHostAgyTokenFn = func(string) error {
			renewCalls++
			return nil
		}
		err := StageAgyAccessToken(t.TempDir())
		if !errors.Is(err, ErrAgyTokenWaitTooLong) {
			t.Fatalf("expected ErrAgyTokenWaitTooLong, got %v", err)
		}
		if sleepCalls != 0 || renewCalls != 0 {
			t.Fatalf("expected 0 sleeps and 0 renews on fail-fast path, got sleeps=%d renews=%d", sleepCalls, renewCalls)
		}
	})

	t.Run("refuses renewal if post-sleep token is still in wait or fail band (S3)", func(t *testing.T) {
		for _, tc := range []struct {
			name     string
			postLeft time.Duration
		}{
			{"post-sleep still in wait band (5m20s)", 5*time.Minute + 20*time.Second},
			{"post-sleep moved into fail band (10m)", 10 * time.Minute},
		} {
			t.Run(tc.name, func(t *testing.T) {
				inBand := fakeNow.Add(5*time.Minute + 20*time.Second).UTC().Format(time.RFC3339)
				if err := os.WriteFile(tokPath, []byte(fmt.Sprintf(`{"token":{"access_token":"ya29.before","refresh_token":"1//r","expiry":%q}}`, inBand)), 0o600); err != nil {
					t.Fatal(err)
				}
				sleepAgyRenewFn = func(d time.Duration) {
					fakeNow = fakeNow.Add(d)
					shifted := fakeNow.Add(tc.postLeft).UTC().Format(time.RFC3339)
					_ = os.WriteFile(tokPath, []byte(fmt.Sprintf(`{"token":{"access_token":"ya29.shifted","refresh_token":"1//r","expiry":%q}}`, shifted)), 0o600)
				}
				renewCalls := 0
				renewHostAgyTokenFn = func(string) error {
					renewCalls++
					return nil
				}
				err := StageAgyAccessToken(t.TempDir())
				if !errors.Is(err, ErrAgyTokenWaitTooLong) {
					t.Fatalf("expected ErrAgyTokenWaitTooLong, got %v", err)
				}
				if renewCalls != 0 {
					t.Fatalf("renew called %d times when post-sleep plan was not AgyTokenRenewNow, want 0", renewCalls)
				}
			})
		}
	})

	t.Run("fails closed without renewing when token becomes corrupt during sleep", func(t *testing.T) {
		inBand := fakeNow.Add(5*time.Minute + 20*time.Second).UTC().Format(time.RFC3339)
		if err := os.WriteFile(tokPath, []byte(fmt.Sprintf(`{"token":{"access_token":"ya29.beforecorrupt","refresh_token":"1//r","expiry":%q}}`, inBand)), 0o600); err != nil {
			t.Fatal(err)
		}
		sleepAgyRenewFn = func(d time.Duration) {
			fakeNow = fakeNow.Add(d)
			_ = os.WriteFile(tokPath, []byte("{corrupt"), 0o600)
		}
		renewCalls := 0
		renewHostAgyTokenFn = func(string) error {
			renewCalls++
			return nil
		}
		err := StageAgyAccessToken(t.TempDir())
		if err == nil || errors.Is(err, ErrAgyTokenWaitTooLong) || !strings.Contains(err.Error(), "parse Antigravity credentials") {
			t.Fatalf("expected parse error on post-sleep corrupt token, got %v", err)
		}
		if renewCalls != 0 {
			t.Fatalf("renew called %d times on post-sleep corrupt token, want 0", renewCalls)
		}
	})
}

func TestRenewHostAgyEnvAndLockPath(t *testing.T) {
	host := t.TempDir()
	base := []string{
		"PATH=/usr/bin",
		"SC_RELEASE_BASE_URL=file:///universe.release",
		"ANTIGRAVITY_FOO=1",
		"CLAUDE_CONFIG_DIR=/universe/config",
		"FEOV_RUN=/some/run",
		"XDG_CONFIG_HOME=/custom/cfg",
		"XDG_CACHE_HOME=/custom/cache",
		"XDG_DATA_HOME=/custom/data",
		"XDG_RUNTIME_DIR=/run/user/1000",
		"XDG_STATE_HOME=/custom/state",
	}
	env := renewHostAgyEnv(base, host)
	got := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	for _, forbidden := range []string{"SC_RELEASE_BASE_URL", "ANTIGRAVITY_FOO", "CLAUDE_CONFIG_DIR", "FEOV_RUN"} {
		if _, ok := got[forbidden]; ok {
			t.Errorf("renewHostAgyEnv leaked %s=%q", forbidden, got[forbidden])
		}
	}
	want := map[string]string{
		"HOME":            host,
		"XDG_CONFIG_HOME": "/custom/cfg",
		"XDG_CACHE_HOME":  "/custom/cache",
		"XDG_DATA_HOME":   "/custom/data",
		"XDG_RUNTIME_DIR": "/run/user/1000",
		"XDG_STATE_HOME":  "/custom/state",
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("renewHostAgyEnv[%s] = %q, want %q", k, got[k], w)
		}
	}

	// Lock path must live under the user cache dir (XDG_CACHE_HOME on Linux, LocalAppData on Windows).
	cache := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cache)
	t.Setenv("LocalAppData", cache)
	wantCache, err := os.UserCacheDir()
	if err != nil {
		t.Fatalf("os.UserCacheDir: %v", err)
	}
	if lp, wantLP := agyRenewLockPath(host), filepath.Join(wantCache, "special-circumstances", "agy-renew.lock"); lp != wantLP {
		t.Errorf("agyRenewLockPath = %q, want %q", lp, wantLP)
	}
}
