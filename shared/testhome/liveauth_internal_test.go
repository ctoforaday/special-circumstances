package testhome

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gofrs/flock"
)

// TestStageAgyAccessTokenWiresRenewHostAgyToken pins the production StageAgyAccessToken wiring
// through renewHostAgyTokenFn so passing a nil renewer fails in CI.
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

	// If another writer refreshes the token during sleep, the post-sleep re-check stages the
	// refreshed token and skips renewHostAgyTokenFn (0 calls).
	t.Run("skips renew when external writer refreshes token during sleep", func(t *testing.T) {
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

	t.Run("refuses renewal if post-sleep token is still in wait or fail band", func(t *testing.T) {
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
	// Put a trap `go` binary on PATH to prove renewHostAgyEnv never runs `go env` inside the lock.
	trapBin := t.TempDir()
	trapMarker := filepath.Join(trapBin, "go_ran")
	if err := os.WriteFile(filepath.Join(trapBin, "go"), []byte("#!/usr/bin/env sh\n: > "+trapMarker+"\nexit 1\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", trapBin)

	base := []string{
		"PATH=/usr/bin",
		"SC_RELEASE_BASE_URL=file:///universe.release",
		"ANTIGRAVITY_FOO=1",
		"ANTHROPIC_API_KEY=sk-ant-test",
		"CLAUDE_CONFIG_DIR=/universe/config",
		"FEOV_RUN=/some/run",
		"PLUGIN_ROOT=/universe/plugin",
		"PLUGIN_DATA=/universe/data",
		"XDG_CONFIG_HOME=/custom/cfg",
		"XDG_CACHE_HOME=/custom/cache",
		"XDG_DATA_HOME=/custom/data",
		"XDG_RUNTIME_DIR=/run/user/1000",
		"XDG_STATE_HOME=/custom/state",
	}
	env := renewHostAgyEnv(base, host)
	if _, err := os.Stat(trapMarker); err == nil {
		t.Fatalf("renewHostAgyEnv invoked `go` (must not run hostGoCaches inside renewal path)")
	}
	got := map[string]string{}
	for _, kv := range env {
		k, v, _ := strings.Cut(kv, "=")
		got[k] = v
	}
	for _, forbidden := range []string{
		"SC_RELEASE_BASE_URL",
		"ANTIGRAVITY_FOO",
		"ANTHROPIC_API_KEY",
		"CLAUDE_CONFIG_DIR",
		"FEOV_RUN",
		"PLUGIN_ROOT",
		"PLUGIN_DATA",
		"GOFLAGS",
	} {
		if _, ok := got[forbidden]; ok {
			t.Errorf("renewHostAgyEnv leaked %s=%q", forbidden, got[forbidden])
		}
	}
	want := map[string]string{
		"HOME":            host,
		"USERPROFILE":     host,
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

// TestStageAgyAccessTokenContextFakeClockBoundaries pins exact planner edges with a faked clock
// (no real sleeps, no +/-0.5s margins).
func TestStageAgyAccessTokenContextFakeClockBoundaries(t *testing.T) {
	baseNow := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	origNow := nowAgyRenewFn
	t.Cleanup(func() { nowAgyRenewFn = origNow })

	cases := []struct {
		name      string
		left      time.Duration
		wantWait  time.Duration
		wantRenew bool
		wantErr   error
	}{
		{"exact 15m stages immediately", 15 * time.Minute, 0, false, nil},
		{"15m-1ns fails fast", 15*time.Minute - time.Nanosecond, 0, false, ErrAgyTokenWaitTooLong},
		{"6m25s+1ns fails fast", 6*time.Minute + 25*time.Second + time.Nanosecond, 0, false, ErrAgyTokenWaitTooLong},
		{"exact 6m25s waits 90s then renews", 6*time.Minute + 25*time.Second, 90 * time.Second, true, nil},
		{"4m55s+1ms waits 1ms then renews", 4*time.Minute + 55*time.Second + time.Millisecond, time.Millisecond, true, nil},
		{"exact 4m55s renews immediately", 4*time.Minute + 55*time.Second, 0, true, nil},
		{"expired (-30s) renews immediately", -30 * time.Second, 0, true, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			fakeNow := baseNow
			nowAgyRenewFn = func() time.Time { return fakeNow }

			host := t.TempDir()
			tokPath := filepath.Join(host, ".gemini", "antigravity-cli", "antigravity-oauth-token")
			if err := os.MkdirAll(filepath.Dir(tokPath), 0o700); err != nil {
				t.Fatal(err)
			}
			exp := fakeNow.Add(tc.left).UTC().Format(time.RFC3339Nano)
			if err := os.WriteFile(tokPath, []byte(fmt.Sprintf(`{"token":{"access_token":"ya29.edge","refresh_token":"1//r","expiry":%q}}`, exp)), 0o600); err != nil {
				t.Fatal(err)
			}

			var slept time.Duration
			sleepFn := func(ctx context.Context, d time.Duration) error {
				slept += d
				fakeNow = fakeNow.Add(d)
				return ctx.Err()
			}
			renewCalls := 0
			renewFn := func(ctx context.Context, hh string) error {
				renewCalls++
				fresh := fakeNow.Add(55 * time.Minute).UTC().Format(time.RFC3339Nano)
				return os.WriteFile(filepath.Join(hh, ".gemini", "antigravity-cli", "antigravity-oauth-token"),
					[]byte(fmt.Sprintf(`{"auth_method":"oauth","token":{"access_token":"ya29.renewed","refresh_token":"1//r2","expiry":%q}}`, fresh)), 0o600)
			}

			fake := t.TempDir()
			lockPath := filepath.Join(t.TempDir(), "agy-renew.lock")
			err := stageAgyAccessTokenWithRenewContext(context.Background(), host, fake, DefaultAgyMinTokenLifetime, lockPath, renewFn, sleepFn, nil)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("err = %v, want %v", err, tc.wantErr)
				}
				if _, serr := os.Stat(filepath.Join(fake, ".gemini", "antigravity-cli", "antigravity-oauth-token")); !errors.Is(serr, os.ErrNotExist) {
					t.Fatalf("left staged token behind on refusal (err=%v)", serr)
				}
			} else if err != nil {
				t.Fatalf("unexpected err: %v", err)
			}
			if slept != tc.wantWait {
				t.Fatalf("slept = %s, want %s", slept, tc.wantWait)
			}
			wantCalls := 0
			if tc.wantRenew {
				wantCalls = 1
			}
			if renewCalls != wantCalls {
				t.Fatalf("renewCalls = %d, want %d", renewCalls, wantCalls)
			}
		})
	}
}

// TestStageAgyAccessTokenContextCancellation verifies ctx propagation across lock acquire,
// wait sleep, and the pre-turn check right before launching `agy -p`.
func TestStageAgyAccessTokenContextCancellation(t *testing.T) {
	writeShort := func(t *testing.T, left time.Duration) (string, string) {
		t.Helper()
		host := t.TempDir()
		tokPath := filepath.Join(host, ".gemini", "antigravity-cli", "antigravity-oauth-token")
		if err := os.MkdirAll(filepath.Dir(tokPath), 0o700); err != nil {
			t.Fatal(err)
		}
		exp := time.Now().Add(left).UTC().Format(time.RFC3339Nano)
		if err := os.WriteFile(tokPath, []byte(fmt.Sprintf(`{"token":{"access_token":"ya29.orig","refresh_token":"1//r","expiry":%q}}`, exp)), 0o600); err != nil {
			t.Fatal(err)
		}
		return host, tokPath
	}

	t.Run("cancelled while waiting for lock", func(t *testing.T) {
		host, _ := writeShort(t, 3*time.Minute)
		lockPath := filepath.Join(t.TempDir(), "held.lock")
		fl := flock.New(lockPath)
		if err := fl.Lock(); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = fl.Unlock() }()

		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(60 * time.Millisecond)
			cancel()
		}()
		renewCalls := 0
		fake := t.TempDir()
		start := time.Now()
		err := stageAgyAccessTokenWithRenewContext(ctx, host, fake, DefaultAgyMinTokenLifetime, lockPath,
			func(context.Context, string) error { renewCalls++; return nil }, sleepAgyRenewCtx, nil)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("lock cancel took %s, want bounded", elapsed)
		}
		if renewCalls != 0 {
			t.Fatalf("renewCalls = %d, want 0", renewCalls)
		}
		if _, serr := os.Stat(filepath.Join(fake, ".gemini", "antigravity-cli", "antigravity-oauth-token")); !errors.Is(serr, os.ErrNotExist) {
			t.Fatalf("left staged token behind on lock cancel (err=%v)", serr)
		}
	})

	t.Run("cancelled during wait sleep", func(t *testing.T) {
		host, _ := writeShort(t, 325*time.Second) // ~30s wait
		lockPath := filepath.Join(t.TempDir(), "sleep.lock")
		ctx, cancel := context.WithCancel(context.Background())
		go func() {
			time.Sleep(60 * time.Millisecond)
			cancel()
		}()
		renewCalls := 0
		fake := t.TempDir()
		start := time.Now()
		err := stageAgyAccessTokenWithRenewContext(ctx, host, fake, DefaultAgyMinTokenLifetime, lockPath,
			func(context.Context, string) error { renewCalls++; return nil }, sleepAgyRenewCtx, nil)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if elapsed := time.Since(start); elapsed > 2*time.Second {
			t.Fatalf("sleep cancel took %s, want immediate wakeup", elapsed)
		}
		if renewCalls != 0 {
			t.Fatalf("renewCalls = %d, want 0", renewCalls)
		}
		if _, serr := os.Stat(filepath.Join(fake, ".gemini", "antigravity-cli", "antigravity-oauth-token")); !errors.Is(serr, os.ErrNotExist) {
			t.Fatalf("left staged token behind on sleep cancel (err=%v)", serr)
		}
	})

	t.Run("cancelled right before agy turn starts does not call renew", func(t *testing.T) {
		origNow := nowAgyRenewFn
		t.Cleanup(func() { nowAgyRenewFn = origNow })
		fakeNow := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

		host := t.TempDir()
		tokPath := filepath.Join(host, ".gemini", "antigravity-cli", "antigravity-oauth-token")
		if err := os.MkdirAll(filepath.Dir(tokPath), 0o700); err != nil {
			t.Fatal(err)
		}
		// 4m left => AgyTokenRenewNow immediately (no sleep branch). Cancel ctx inside the 3rd
		// nowAgyRenewFn call (right when computing left for PlanAgyTokenRenewal inside runLocked),
		// so ONLY the single pre-turn `if err := ctx.Err()` guard sits between that cancel and renew.
		exp := fakeNow.Add(4 * time.Minute).UTC().Format(time.RFC3339Nano)
		if err := os.WriteFile(tokPath, []byte(fmt.Sprintf(`{"token":{"access_token":"ya29.preturn","refresh_token":"1//r","expiry":%q}}`, exp)), 0o600); err != nil {
			t.Fatal(err)
		}

		ctx, cancel := context.WithCancel(context.Background())
		nowCalls := 0
		nowAgyRenewFn = func() time.Time {
			nowCalls++
			if nowCalls == 3 {
				cancel()
			}
			return fakeNow
		}
		renewCalls := 0
		lockPath := filepath.Join(t.TempDir(), "preturn.lock")
		_, _, err := resolveAgyAccessTokenContext(ctx, host, DefaultAgyMinTokenLifetime, lockPath,
			func(context.Context, string) error { renewCalls++; return nil }, sleepAgyRenewCtx, nil)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("err = %v, want context.Canceled", err)
		}
		if renewCalls != 0 {
			t.Fatalf("renew called %d times after ctx cancelled right before turn, want 0", renewCalls)
		}
	})

	t.Run("LendAgyAccessTokenContext returns stripped JSON without writing files and rejects cancelled ctx", func(t *testing.T) {
		host, _ := writeShort(t, 45*time.Minute)
		cache := t.TempDir()
		t.Setenv("XDG_CACHE_HOME", cache)
		t.Setenv("LocalAppData", cache)

		var logged []string
		tokJSON, err := LendAgyAccessTokenContext(context.Background(), host, DefaultAgyMinTokenLifetime, "", func(f string, a ...any) {
			logged = append(logged, fmt.Sprintf(f, a...))
		})
		if err != nil {
			t.Fatalf("LendAgyAccessTokenContext fresh: %v", err)
		}
		if !strings.Contains(string(tokJSON), "ya29.orig") || strings.Contains(string(tokJSON), "refresh_token") || strings.Contains(string(tokJSON), "\n") {
			t.Fatalf("unexpected lent token JSON: %q", string(tokJSON))
		}
		if len(logged) == 0 || !strings.Contains(logged[0], "antigravity access token lent") {
			t.Fatalf("expected lent log line, got %v", logged)
		}

		cctx, ccancel := context.WithCancel(context.Background())
		ccancel()
		if tok2, err := LendAgyAccessTokenContext(cctx, host, DefaultAgyMinTokenLifetime, "", nil); !errors.Is(err, context.Canceled) || len(tok2) != 0 {
			t.Fatalf("LendAgyAccessTokenContext cancelled = (%q, %v), want (empty, context.Canceled)", string(tok2), err)
		}
	})
}
