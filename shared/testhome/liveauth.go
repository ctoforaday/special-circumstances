package testhome

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"

	"github.com/gofrs/flock"
)

// AgyRefreshThreshold is the remaining access-token lifetime at which `agy -p` invokes OAuth
// refresh rather than reusing the cached access token. Measured empirically on agy 1.5.17 in an
// isolated HOME: 315s and 305s succeed without refreshing (including refresh-stripped staged
// tokens); 295s, 285s, and 240s trigger refresh (and hang refresh-stripped children on OAuth login).
const AgyRefreshThreshold = 5 * time.Minute

// AgyTestRuntimeBudget is the expected runtime headroom a single live Antigravity test needs
// between StageAgyAccessToken and its final `agy -p` invocation (observed longest caller <=41s
// across telepathy/live_agy_test.go, pluginparity/harness_load_test.go, and hookcore shipped-plugin
// tests; 10m provides margin above agy's 5m refresh cliff).
const AgyTestRuntimeBudget = 10 * time.Minute

// DefaultAgyMinTokenLifetime is the minimum remaining validity required before lending a host
// Antigravity access token into an isolated test HOME (AgyRefreshThreshold + AgyTestRuntimeBudget =
// 15m, #1890), guaranteeing at least 10m of usable lifetime before a refresh-stripped child hits
// agy's 5m OAuth cliff.
const DefaultAgyMinTokenLifetime = AgyRefreshThreshold + AgyTestRuntimeBudget

// AgyCheapModel is the model a cheap `agy -p` turn runs on: the host token-renewal turn, agylend's
// default, and every live test turn that needs a reply rather than a particular model's behaviour.
// Running those turns on a low tier keeps them off the quota of dearer models.
const AgyCheapModel = "gemini-4-hydrogen-low"

// DefaultClaudeMinTokenLifetime is the minimum remaining validity required before lending a host
// Claude OAuth access token via CLAUDE_CODE_OAUTH_TOKEN (#1890), kept independent of Antigravity's
// refresh threshold.
const DefaultClaudeMinTokenLifetime = 15 * time.Minute

// agyRefreshMargin is subtracted from AgyRefreshThreshold to form the 4m55s immediate-renew
// cutoff (and wait target) so clock/startup jitter never triggers a no-op host turn in the
// unmeasured (295s, 305s) cliff gap.
const agyRefreshMargin = 5 * time.Second

// MaxAgyRefreshWait caps how long StageAgyAccessToken will sleep waiting for a host token to reach
// the 4m55s cutoff (AgyRefreshThreshold - agyRefreshMargin) before failing fast with
// ErrAgyTokenWaitTooLong rather than stalling a test.
const MaxAgyRefreshWait = 90 * time.Second

// AgyRenewalAction is the pure decision returned by PlanAgyTokenRenewal.
type AgyRenewalAction int

const (
	AgyTokenStage AgyRenewalAction = iota
	AgyTokenWaitThenRenew
	AgyTokenRenewNow
	AgyTokenFail
)

func (a AgyRenewalAction) String() string {
	switch a {
	case AgyTokenStage:
		return "stage"
	case AgyTokenWaitThenRenew:
		return "wait-then-renew"
	case AgyTokenRenewNow:
		return "renew"
	case AgyTokenFail:
		return "fail"
	default:
		return fmt.Sprintf("unknown(%d)", int(a))
	}
}

// PlanAgyTokenRenewal is the pure decision function governing host Antigravity token lending:
//   - left >= minLifetime: stage immediately (AgyTokenStage).
//   - left <= refreshThreshold - agyRefreshMargin (4m55s): renew immediately via host `agy -p`
//     (AgyTokenRenewNow), staying outside the unmeasured (295s, 305s) cliff gap.
//   - (refreshThreshold - agyRefreshMargin, minLifetime): wait left - (refreshThreshold -
//     agyRefreshMargin) and then renew (AgyTokenWaitThenRenew) if that wait is <= maxWait;
//     otherwise fail fast (AgyTokenFail, returning the needed wait duration for diagnostics) rather
//     than blocking or running a no-op host turn.
func PlanAgyTokenRenewal(left, minLifetime, refreshThreshold, maxWait time.Duration) (AgyRenewalAction, time.Duration) {
	if left >= minLifetime {
		return AgyTokenStage, 0
	}
	effectiveThreshold := refreshThreshold - agyRefreshMargin
	if left <= effectiveThreshold {
		return AgyTokenRenewNow, 0
	}
	wait := left - effectiveThreshold
	if wait > maxWait {
		return AgyTokenFail, wait
	}
	return AgyTokenWaitThenRenew, wait
}

// ErrAgyTokenNotRefreshed is returned when renewHostAgyToken actually ran and exited cleanly
// without advancing the host Antigravity access token's expiry (e.g., if a future agy release
// lowers its refresh threshold below AgyRefreshThreshold).
var ErrAgyTokenNotRefreshed = errors.New("agy did not refresh")

// ErrAgyTokenWaitTooLong is returned when the host Antigravity token is below minLifetime but still
// further above the 4m55s cutoff (AgyRefreshThreshold - agyRefreshMargin) than MaxAgyRefreshWait,
// so neither staging nor waiting is safe and no host `agy -p` renewal turn is attempted.
var ErrAgyTokenWaitTooLong = errors.New("antigravity token wait exceeds max")

// DefaultMaxScanBytes is the per-file ceiling for HostRefreshGuard.CheckTempHome (64 MiB — large
// enough to scan staged Go hook binaries under fakeHome's plugin libexec/ folders while still failing closed "not
// scanned" on arbitrarily huge files).
const DefaultMaxScanBytes int64 = 64 << 20

var (
	liveGoCacheOnce sync.Once
	liveGoCache     string
	liveGoModCache  string
)

func hostGoCaches() (string, string) {
	liveGoCacheOnce.Do(func() {
		goBin, err := exec.LookPath("go")
		if err != nil {
			goBin = "/usr/local/go/bin/go"
		}
		out, err := exec.Command(goBin, "env", "GOCACHE", "GOMODCACHE").Output()
		if err == nil {
			lines := strings.Split(strings.TrimSpace(string(out)), "\n")
			if len(lines) >= 1 {
				liveGoCache = strings.TrimSpace(lines[0])
			}
			if len(lines) >= 2 {
				liveGoModCache = strings.TrimSpace(lines[1])
			}
		}
	})
	return liveGoCache, liveGoModCache
}

// LiveTestingT is the subset of *testing.T needed by NewLiveHome, LiveEnv, LiveClaudeEnv, and
// GuardLiveTempHome so package testhome does not import testing.
type LiveTestingT interface {
	Helper()
	TempDir() string
	Cleanup(func())
	Errorf(format string, args ...any)
	Fatalf(format string, args ...any)
}

// NewLiveHome creates an isolated temporary HOME for a live harness test and registers the #1890
// structural refresh-token guard on it by construction.
func NewLiveHome(t LiveTestingT) string {
	t.Helper()
	dir := t.TempDir()
	GuardLiveTempHome(t, dir)
	return dir
}

// LiveEnv builds an isolated child process environment anchored at fakeHome, asserts that the
// resulting environment carries no path into the host home and no host refresh-token bytes, and
// registers the #1890 structural guard on fakeHome and any external CLAUDE_CONFIG_DIR in extra.
//
// It strips HOME, USERPROFILE, XDG_*, CLAUDE_*, ANTHROPIC_*, ANTIGRAVITY_*, FEOV_*, PLUGIN_ROOT,
// PLUGIN_DATA, GOCACHE, GOMODCACHE, and GOFLAGS so neither harness credentials nor parent session
// attribution leak into the child, disables both clients' auto-updaters, pins host Go caches with
// GOFLAGS=-modcacherw, and appends extra last so lent credentials take effect after stripping.
func LiveEnv(t LiveTestingT, fakeHome string, extra ...string) []string {
	t.Helper()
	hostHome, err := os.UserHomeDir()
	if err != nil {
		t.Fatalf("testhome: resolve user home for LiveEnv: %v", err)
	}
	env, extraDirs, err := BuildLiveEnv(os.Environ(), fakeHome, hostHome, extra...)
	if err != nil {
		t.Fatalf("%v", err)
	}
	GuardLiveTempHome(t, fakeHome, extraDirs...)
	return env
}

// BuildLiveEnv is the pure builder behind LiveEnv, exposed for deterministic unit testing.
// It returns the isolated environment, any external config directories (such as a CLAUDE_CONFIG_DIR
// outside fakeHome) that must also be scanned by CheckTempHome, or an error if the child env points
// into hostHome or contains host refresh-token bytes.
func BuildLiveEnv(base []string, fakeHome, hostHome string, extra ...string) ([]string, []string, error) {
	env := stripAndBuildLiveEnv(base, fakeHome, extra...)
	g := NewHostRefreshGuardFrom(hostHome)
	extraDirs, err := g.CheckLiveEnv(env, fakeHome)
	if err != nil {
		return nil, nil, err
	}
	return env, extraDirs, nil
}

func stripAndBuildLiveEnv(base []string, fakeHome string, extra ...string) []string {
	var env []string
	var baseGoFlags string
	for _, e := range base {
		k, v, _ := strings.Cut(e, "=")
		switch {
		case k == "HOME", k == "USERPROFILE", k == "APPDATA",
			k == "PLUGIN_ROOT", k == "PLUGIN_DATA",
			k == "GOCACHE", k == "GOMODCACHE",
			strings.HasPrefix(k, "XDG_"),
			strings.HasPrefix(k, "CLAUDE_"),
			strings.HasPrefix(k, "ANTHROPIC_"),
			strings.HasPrefix(k, "ANTIGRAVITY_"),
			strings.HasPrefix(k, "FEOV_"):
			continue
		case k == "GOFLAGS":
			baseGoFlags = v
			continue
		}
		env = append(env, e)
	}
	env = append(env,
		"HOME="+fakeHome,
		"USERPROFILE="+fakeHome,
		"AGY_CLI_DISABLE_AUTO_UPDATE=true",
		"DISABLE_AUTOUPDATER=1",
	)
	gc, gmc := hostGoCaches()
	if gc != "" {
		env = append(env, "GOCACHE="+gc)
	}
	if gmc != "" {
		env = append(env, "GOMODCACHE="+gmc)
	}
	goflags := baseGoFlags
	if goflags == "" {
		goflags = "-modcacherw"
	} else if !strings.Contains(goflags, "-modcacherw") {
		goflags += " -modcacherw"
	}
	env = append(env, "GOFLAGS="+goflags)
	env = append(env, extra...)
	return env
}

// LiveClaudeEnv builds a guarded isolated child environment anchored at fakeHome and authenticated
// ONLY via a lent CLAUDE_CODE_OAUTH_TOKEN access token read from the host login (never copying
// .credentials.json or its refreshToken, #1890).
func LiveClaudeEnv(t LiveTestingT, fakeHome string, extra ...string) ([]string, error) {
	t.Helper()
	tokEnv, err := ClaudeOAuthEnv()
	if err != nil {
		return nil, err
	}
	args := make([]string, 0, len(extra)+1)
	args = append(args, tokEnv)
	args = append(args, extra...)
	return LiveEnv(t, fakeHome, args...), nil
}

// ClaudeOAuthEnv returns "CLAUDE_CODE_OAUTH_TOKEN=<accessToken>" read from the host user's
// ~/.claude/.credentials.json, lending ONLY the short-lived access token and enforcing at least
// DefaultClaudeMinTokenLifetime remaining validity (#1890).
func ClaudeOAuthEnv() (string, error) {
	hostHome, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("testhome: resolve user home for Claude credentials: %w", err)
	}
	return ClaudeOAuthEnvFrom(hostHome, DefaultClaudeMinTokenLifetime)
}

// ClaudeOAuthEnvFrom is ClaudeOAuthEnv scoped to an explicit hostHome and minimum remaining
// lifetime (for tests).
func ClaudeOAuthEnvFrom(hostHome string, minLifetime time.Duration) (string, error) {
	credPath := filepath.Join(hostHome, ".claude", ".credentials.json")
	raw, err := os.ReadFile(credPath)
	if err != nil {
		return "", fmt.Errorf("testhome: read Claude credentials %s (sign in with `claude auth login`): %w", credPath, err)
	}
	var creds struct {
		OAuth struct {
			AccessToken string `json:"accessToken"`
			ExpiresAt   int64  `json:"expiresAt"`
		} `json:"claudeAiOauth"`
	}
	if err := json.Unmarshal(raw, &creds); err != nil {
		return "", fmt.Errorf("testhome: parse Claude credentials %s: %w", credPath, err)
	}
	if creds.OAuth.AccessToken == "" {
		return "", fmt.Errorf("testhome: %s has no claudeAiOauth.accessToken (sign in with `claude auth login`)", credPath)
	}
	if creds.OAuth.ExpiresAt <= 0 {
		return "", fmt.Errorf("testhome: %s missing or invalid claudeAiOauth.expiresAt (refusing unverified expiry)", credPath)
	}
	exp := time.UnixMilli(creds.OAuth.ExpiresAt)
	left := time.Until(exp)
	if NeedsRenewal(left, minLifetime) {
		return "", fmt.Errorf("testhome: Claude access token in %s expires in %s (need >= %s; sign in with `claude auth login` or run `claude -p \"Reply with the single word ok\" --model haiku --max-turns 1` in your real HOME)",
			credPath, left.Round(time.Second), minLifetime)
	}
	return "CLAUDE_CODE_OAUTH_TOKEN=" + creds.OAuth.AccessToken, nil
}

// NeedsRenewal is the pure lifetime check shared by Claude and Antigravity token lending: returns
// true whenever the remaining lifetime is strictly below minLifetime.
func NeedsRenewal(left, minLifetime time.Duration) bool {
	return left < minLifetime
}

// renewHostAgyTokenFn, sleepAgyRenewFn, nowAgyRenewFn, agyRenewTimeout, and agyRenewKillGrace
// are swappable in package-internal tests.
var (
	renewHostAgyTokenFn = renewHostAgyToken
	sleepAgyRenewFn     = time.Sleep
	nowAgyRenewFn       = time.Now
	agyRenewTimeout     = 45 * time.Second
	agyRenewKillGrace   = 2 * time.Second
)

// StageAgyAccessToken stages a minimal, refresh-stripped Antigravity OAuth access token into
// fakeHome (plus non-secret antigravity_state.pbtxt and installation_id companion files, #1890).
//
// If the host access token has less than DefaultAgyMinTokenLifetime (15m) remaining, it acquires an
// exclusive cross-process file lock in the user cache directory and decides via PlanAgyTokenRenewal:
// at or below 4m55s (AgyRefreshThreshold - agyRefreshMargin) it renews immediately; within
// MaxAgyRefreshWait (90s) above that cutoff ((4m55s, 6m25s]) it waits and renews; further above
// 6m25s it fails fast with ErrAgyTokenWaitTooLong without calling agy.
func StageAgyAccessToken(fakeHome string) error {
	hostHome, err := os.UserHomeDir()
	if err != nil {
		return fmt.Errorf("testhome: resolve user home for Antigravity credentials: %w", err)
	}
	lockPath := agyRenewLockPath(hostHome)
	return stageAgyAccessTokenWithRenewContext(
		context.Background(),
		hostHome,
		fakeHome,
		DefaultAgyMinTokenLifetime,
		lockPath,
		func(ctx context.Context, hh string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return renewHostAgyTokenFn(hh)
		},
		func(ctx context.Context, d time.Duration) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			sleepAgyRenewFn(d)
			return ctx.Err()
		},
		nil,
	)
}

// LendAgyAccessTokenContext resolves a minimal, refresh-stripped Antigravity OAuth token JSON
// document from hostHome without writing any files into a target home. Acquiring the cross-process
// lock, waiting through the refresh margin, and running the host `agy -p` renewal turn all honour
// ctx, and ctx is checked right before starting the host turn. When cancelled, any in-flight host
// turn receives SIGTERM followed by SIGKILL after agyRenewKillGrace and is reaped before the lock
// is released.
func LendAgyAccessTokenContext(ctx context.Context, hostHome string, minLifetime time.Duration, model string, logf func(string, ...any)) ([]byte, error) {
	lockPath := agyRenewLockPath(hostHome)
	stripped, exp, err := resolveAgyAccessTokenContext(
		ctx,
		hostHome,
		minLifetime,
		lockPath,
		func(rctx context.Context, hh string) error {
			return renewHostAgyTokenContext(rctx, hh, model)
		},
		sleepAgyRenewCtx,
		logf,
	)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if logf != nil {
		logf("antigravity access token lent (refresh_token stripped) for %d min; the run must finish inside it", int(exp.Sub(nowAgyRenewFn())/time.Minute))
	}
	return stripped, nil
}

// StageAgyAccessTokenFrom is StageAgyAccessToken scoped to an explicit hostHome and minimum
// remaining lifetime without attempting host renewal (for unit tests).
func StageAgyAccessTokenFrom(hostHome, fakeHome string, minLifetime time.Duration) error {
	return stageAgyAccessTokenWithRenewContext(context.Background(), hostHome, fakeHome, minLifetime, "", nil, nil, nil)
}

// StageAgyAccessTokenWithRenew is the injectable renewal entry point used by StageAgyAccessToken
// and unit tests (pinning the renewal trigger, wait-then-renew band, fail-fast band, and post-lock
// re-check).
func StageAgyAccessTokenWithRenew(hostHome, fakeHome string, minLifetime time.Duration, lockPath string, renew func(hostHome string) error) error {
	var renewCtx func(context.Context, string) error
	if renew != nil {
		renewCtx = func(ctx context.Context, hh string) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			return renew(hh)
		}
	}
	return stageAgyAccessTokenWithRenewContext(context.Background(), hostHome, fakeHome, minLifetime, lockPath, renewCtx, sleepAgyRenewCtx, nil)
}

func sleepAgyRenewCtx(ctx context.Context, d time.Duration) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if d <= 0 {
		return nil
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return ctx.Err()
	}
}

func resolveAgyAccessTokenContext(
	ctx context.Context,
	hostHome string,
	minLifetime time.Duration,
	lockPath string,
	renew func(context.Context, string) error,
	sleep func(context.Context, time.Duration) error,
	logf func(string, ...any),
) ([]byte, time.Time, error) {
	emit := func(format string, args ...any) {
		if logf != nil {
			logf(format, args...)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, time.Time{}, err
	}
	exp0, _, stripped0, err := buildStrippedAgyToken(hostHome, minLifetime)
	if err == nil {
		return stripped0, exp0, nil
	}
	if renew == nil || !errors.Is(err, errAgyTokenShort) {
		return nil, time.Time{}, err
	}
	var outStripped []byte
	var outExp time.Time
	runLocked := func() error {
		if err := ctx.Err(); err != nil {
			return err
		}
		// Re-check inside the cross-process lock in case another process already renewed.
		beforeExp, srcTok, stripped2, err2 := buildStrippedAgyToken(hostHome, minLifetime)
		if err2 == nil {
			outStripped, outExp = stripped2, beforeExp
			return nil
		}
		if !errors.Is(err2, errAgyTokenShort) {
			return err2
		}
		left := beforeExp.Sub(nowAgyRenewFn())
		action, wait := PlanAgyTokenRenewal(left, minLifetime, AgyRefreshThreshold, MaxAgyRefreshWait)
		effThresh := AgyRefreshThreshold - agyRefreshMargin
		switch action {
		case AgyTokenFail:
			return fmt.Errorf("testhome: %w: %s left (< %s min), agy refreshes only below %s (wait %s or retry after %s; %s)",
				ErrAgyTokenWaitTooLong, left.Round(time.Second), minLifetime, AgyRefreshThreshold,
				wait.Round(time.Second), nowAgyRenewFn().Add(wait).UTC().Format(time.RFC3339), srcTok)
		case AgyTokenWaitThenRenew:
			emit("antigravity access token has %s left (above %s refresh cutoff): waiting %s before renewing through the host login",
				left.Round(time.Second), effThresh.Round(time.Second), wait.Round(time.Second))
			if sleep != nil && wait > 0 {
				if serr := sleep(ctx, wait); serr != nil {
					return serr
				}
			}
			// Re-check and re-plan after sleep: skip renewal if another writer refreshed the token,
			// and renew only when the post-sleep plan is AgyTokenRenewNow (never above 4m55s).
			beforeExp2, srcTok2, stripped3, err3 := buildStrippedAgyToken(hostHome, minLifetime)
			if err3 == nil {
				outStripped, outExp = stripped3, beforeExp2
				return nil
			}
			if !errors.Is(err3, errAgyTokenShort) {
				return err3
			}
			beforeExp, srcTok = beforeExp2, srcTok2
			left3 := beforeExp.Sub(nowAgyRenewFn())
			act3, wait3 := PlanAgyTokenRenewal(left3, minLifetime, AgyRefreshThreshold, MaxAgyRefreshWait)
			switch act3 {
			case AgyTokenStage:
				expS, _, strippedS, errStage := buildStrippedAgyToken(hostHome, minLifetime)
				if errStage != nil {
					return errStage
				}
				outStripped, outExp = strippedS, expS
				return nil
			case AgyTokenRenewNow:
				left = left3
			case AgyTokenFail:
				return fmt.Errorf("testhome: %w: %s left (< %s min), agy refreshes only below %s (wait %s or retry after %s; %s)",
					ErrAgyTokenWaitTooLong, left3.Round(time.Second), minLifetime, AgyRefreshThreshold,
					wait3.Round(time.Second), nowAgyRenewFn().Add(wait3).UTC().Format(time.RFC3339), srcTok)
			case AgyTokenWaitThenRenew:
				return fmt.Errorf("testhome: %w: %s still left after waiting %s (need <= %s before renewing; %s)",
					ErrAgyTokenWaitTooLong, left3.Round(time.Second), wait.Round(time.Second),
					effThresh, srcTok)
			}
		case AgyTokenRenewNow:
			// Proceed directly to single host renewal below.
		}
		// Check ctx right before launching the host renewal turn so a cancelled caller never
		// starts `agy -p`.
		if err := ctx.Err(); err != nil {
			return err
		}
		emit("antigravity access token has %s left (<= %s): renewing through the host login",
			left.Round(time.Second), effThresh.Round(time.Second))
		if rerr := renew(ctx, hostHome); rerr != nil {
			if cerr := ctx.Err(); cerr != nil {
				return cerr
			}
			return fmt.Errorf("testhome: host Antigravity access token needed renewal (%v), and automatic renewal failed (run `agy -p ok --model %s` in your real HOME): %w", err2, AgyCheapModel, rerr)
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		afterExp, _, strippedAfter, errAfter := buildStrippedAgyToken(hostHome, minLifetime)
		if errAfter == nil {
			outStripped, outExp = strippedAfter, afterExp
			return nil
		}
		if errors.Is(errAfter, errAgyTokenShort) && !afterExp.IsZero() && !afterExp.After(beforeExp) {
			return fmt.Errorf("testhome: %w: %s left, its threshold is %s (%s)",
				ErrAgyTokenNotRefreshed, afterExp.Sub(nowAgyRenewFn()).Round(time.Second), AgyRefreshThreshold, srcTok)
		}
		return errAfter
	}
	if lockPath == "" {
		if err := runLocked(); err != nil {
			return nil, time.Time{}, err
		}
		return outStripped, outExp, nil
	}
	if err := withProcessLockContext(ctx, lockPath, runLocked); err != nil {
		return nil, time.Time{}, err
	}
	return outStripped, outExp, nil
}

func stageAgyAccessTokenWithRenewContext(
	ctx context.Context,
	hostHome, fakeHome string,
	minLifetime time.Duration,
	lockPath string,
	renew func(context.Context, string) error,
	sleep func(context.Context, time.Duration) error,
	logf func(string, ...any),
) error {
	stripped, _, err := resolveAgyAccessTokenContext(ctx, hostHome, minLifetime, lockPath, renew, sleep, logf)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return writeStagedAgyFiles(hostHome, fakeHome, stripped)
}

func agyRenewLockPath(hostHome string) string {
	cacheDir, err := os.UserCacheDir()
	if err != nil || cacheDir == "" {
		cacheDir = filepath.Join(hostHome, ".cache")
	}
	return filepath.Join(cacheDir, "special-circumstances", "agy-renew.lock")
}

func withProcessLockContext(ctx context.Context, lockPath string, fn func() error) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(lockPath), 0o700); err != nil {
		return fmt.Errorf("testhome: mkdir lock dir: %w", err)
	}
	fl := flock.New(lockPath)
	locked, err := fl.TryLockContext(ctx, 15*time.Millisecond)
	if err != nil {
		return fmt.Errorf("testhome: flock %s: %w", lockPath, err)
	}
	if !locked {
		return fmt.Errorf("testhome: flock %s: not acquired", lockPath)
	}
	defer func() { _ = fl.Unlock() }()
	return fn()
}

var errAgyTokenShort = errors.New("antigravity access token below minimum lifetime")

// renewHostAgyEnv builds the host-home environment for renewHostAgyTokenContext: strips
// FEOV_*, CLAUDE_*, ANTHROPIC_*, ANTIGRAVITY_*, PLUGIN_ROOT, PLUGIN_DATA, and
// SC_RELEASE_BASE_URL, anchors HOME/USERPROFILE at hostHome, disables auto-updaters, and preserves
// host XDG_* variables (defaulting XDG_CONFIG_HOME, XDG_CACHE_HOME, and XDG_DATA_HOME under
// hostHome when unset). Does not invoke `go env` (host `agy` turns need no Go cache overrides).
func renewHostAgyEnv(base []string, hostHome string) []string {
	lookup := func(key string) string {
		prefix := key + "="
		var val string
		for _, e := range base {
			if strings.HasPrefix(e, prefix) {
				val = strings.TrimPrefix(e, prefix)
			}
		}
		return val
	}
	xdgOr := func(key, fallback string) string {
		if v := lookup(key); v != "" {
			return v
		}
		return fallback
	}
	env := make([]string, 0, len(base)+10)
	for _, e := range base {
		k, _, _ := strings.Cut(e, "=")
		switch {
		case k == "HOME", k == "USERPROFILE", k == "APPDATA",
			k == "PLUGIN_ROOT", k == "PLUGIN_DATA",
			k == "SC_RELEASE_BASE_URL",
			strings.HasPrefix(k, "XDG_"),
			strings.HasPrefix(k, "CLAUDE_"),
			strings.HasPrefix(k, "ANTHROPIC_"),
			strings.HasPrefix(k, "ANTIGRAVITY_"),
			strings.HasPrefix(k, "FEOV_"):
			continue
		}
		env = append(env, e)
	}
	env = append(env,
		"HOME="+hostHome,
		"USERPROFILE="+hostHome,
		"AGY_CLI_DISABLE_AUTO_UPDATE=true",
		"DISABLE_AUTOUPDATER=1",
		"XDG_CONFIG_HOME="+xdgOr("XDG_CONFIG_HOME", filepath.Join(hostHome, ".config")),
		"XDG_CACHE_HOME="+xdgOr("XDG_CACHE_HOME", filepath.Join(hostHome, ".cache")),
		"XDG_DATA_HOME="+xdgOr("XDG_DATA_HOME", filepath.Join(hostHome, ".local", "share")),
	)
	if rt := lookup("XDG_RUNTIME_DIR"); rt != "" {
		env = append(env, "XDG_RUNTIME_DIR="+rt)
	}
	if st := lookup("XDG_STATE_HOME"); st != "" {
		env = append(env, "XDG_STATE_HOME="+st)
	}
	return env
}

// renewHostAgyToken runs one short `agy -p` turn in hostHome to refresh the host's access token.
func renewHostAgyToken(hostHome string) error {
	return renewHostAgyTokenContext(context.Background(), hostHome, "")
}

// renewHostAgyTokenContext runs one bounded `agy -p` turn in hostHome honouring ctx.
// On Linux, Start and Wait execute on the same runtime.LockOSThread goroutine with
// SysProcAttr.Pdeathsig = SIGKILL so an uncatchable kill of the tool kills the turn without
// spurious Pdeathsig delivery from Go thread recycling. Cancellation sends SIGTERM, then SIGKILL
// after agyRenewKillGrace, and Wait reaps the child before returning so the caller's lock is
// released only after the turn is dead and reaped.
func renewHostAgyTokenContext(ctx context.Context, hostHome, model string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	agyBin, err := exec.LookPath("agy")
	if err != nil {
		return fmt.Errorf("agy not found on PATH: %w", err)
	}
	if model == "" {
		model = AgyCheapModel
	}
	turnCtx, cancel := context.WithTimeout(ctx, agyRenewTimeout)
	defer cancel()
	if err := turnCtx.Err(); err != nil {
		return err
	}

	env := renewHostAgyEnv(os.Environ(), hostHome)
	errCh := make(chan error, 1)
	var stderr bytes.Buffer
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		cmd := exec.CommandContext(turnCtx, agyBin, "-p", "Reply with ok.", "--model", model, "--output-format", "text", "--print-timeout", "30s")
		cmd.Dir = hostHome
		cmd.Env = env
		cmd.Stderr = &stderr
		configureHostAgyCmd(cmd, agyRenewKillGrace)
		errCh <- cmd.Run()
	}()
	if err := <-errCh; err != nil {
		// agy says why a turn failed (a retired model, a spent quota) on stderr; without it an
		// exit status is all the caller sees.
		if why := agyRenewStderrTail(stderr.Bytes()); why != "" {
			return fmt.Errorf("host `agy -p` renewal failed: %w: %s", err, why)
		}
		return fmt.Errorf("host `agy -p` renewal failed: %w", err)
	}
	return nil
}

// agyRenewStderrMax bounds how much of agy's stderr a renewal failure quotes.
const agyRenewStderrMax = 1024

// agyRenewStderrTail is the last agyRenewStderrMax bytes of agy's stderr, trimmed, on one line.
func agyRenewStderrTail(b []byte) string {
	if len(b) > agyRenewStderrMax {
		b = b[len(b)-agyRenewStderrMax:]
	}
	return strings.Join(strings.Fields(string(b)), " ")
}

func buildStrippedAgyToken(hostHome string, minLifetime time.Duration) (time.Time, string, []byte, error) {
	srcDir := filepath.Join(hostHome, ".gemini", "antigravity-cli")
	srcTok := filepath.Join(srcDir, "antigravity-oauth-token")
	raw, err := os.ReadFile(srcTok)
	if err != nil {
		return time.Time{}, srcTok, nil, fmt.Errorf("testhome: read Antigravity credentials %s (sign in with `agy`): %w", srcTok, err)
	}
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return time.Time{}, srcTok, nil, fmt.Errorf("testhome: parse Antigravity credentials %s: %w", srcTok, err)
	}
	tokObj, ok := doc["token"].(map[string]any)
	if !ok {
		return time.Time{}, srcTok, nil, fmt.Errorf("testhome: %s missing token object", srcTok)
	}
	accessTok, _ := tokObj["access_token"].(string)
	if accessTok == "" {
		return time.Time{}, srcTok, nil, fmt.Errorf("testhome: %s missing token.access_token", srcTok)
	}
	expStr, _ := tokObj["expiry"].(string)
	if expStr == "" {
		return time.Time{}, srcTok, nil, fmt.Errorf("testhome: %s missing token.expiry (refusing unverified expiry)", srcTok)
	}
	exp, perr := parseExpiry(expStr)
	if perr != nil {
		return time.Time{}, srcTok, nil, fmt.Errorf("testhome: %s has unparseable token.expiry %q (refusing fail-closed): %w", srcTok, expStr, perr)
	}
	left := exp.Sub(nowAgyRenewFn())
	if NeedsRenewal(left, minLifetime) {
		return exp, srcTok, nil, fmt.Errorf("%w: %s expires in %s (need >= %s; `agy -p ok --model %s` refreshes only below %s remaining)",
			errAgyTokenShort, srcTok, left.Round(time.Second), minLifetime, AgyCheapModel, AgyRefreshThreshold)
	}

	// Build a minimal staged token carrying only what agy needs to authenticate with the access
	// token — never copying refresh_token, id_token_email, writer_id, or expires_in.
	minimalTok := map[string]any{
		"access_token": accessTok,
		"expiry":       expStr,
	}
	if tt, _ := tokObj["token_type"].(string); tt != "" {
		minimalTok["token_type"] = tt
	}
	minimalDoc := map[string]any{
		"token": minimalTok,
	}
	if am, ok := doc["auth_method"]; ok {
		minimalDoc["auth_method"] = am
	}

	stripped, err := json.Marshal(minimalDoc)
	if err != nil {
		return exp, srcTok, nil, fmt.Errorf("testhome: marshal refresh-stripped Antigravity token: %w", err)
	}
	if bytes.Contains(stripped, []byte("refresh_token")) {
		return exp, srcTok, nil, errors.New("testhome: refresh_token substring survived strip in Antigravity token JSON")
	}
	return exp, srcTok, stripped, nil
}

func writeStagedAgyFiles(hostHome, fakeHome string, stripped []byte) error {
	srcDir := filepath.Join(hostHome, ".gemini", "antigravity-cli")
	dstDir := filepath.Join(fakeHome, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(dstDir, 0o700); err != nil {
		return fmt.Errorf("testhome: mkdir %s: %w", dstDir, err)
	}
	dstTok := filepath.Join(dstDir, "antigravity-oauth-token")
	if err := writeFileAtomic(dstTok, stripped, 0o600); err != nil {
		return fmt.Errorf("testhome: write %s: %w", dstTok, err)
	}
	for _, extra := range []string{"antigravity_state.pbtxt", "installation_id"} {
		data, err := os.ReadFile(filepath.Join(srcDir, extra))
		if err != nil {
			continue
		}
		if err := os.WriteFile(filepath.Join(dstDir, extra), data, 0o600); err != nil {
			return fmt.Errorf("testhome: write %s: %w", extra, err)
		}
	}
	return nil
}

func parseExpiry(s string) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, s)
}

func writeFileAtomic(dst string, data []byte, perm os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(dst), filepath.Base(dst)+".tmp.*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmp)
		}
	}()
	if runtime.GOOS != "windows" {
		if err := f.Chmod(perm); err != nil {
			_ = f.Close()
			return err
		}
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, dst); err != nil {
		return err
	}
	cleanup = false
	return nil
}

// HostRefreshGuard enforces the #1890 invariant structurally: no refresh token ever reaches the
// child's world. It checks:
//  1. Every symlink in fakeHome (file or directory) resolves inside fakeHome and never into the
//     host's credential paths.
//  2. Every credential file (.credentials.json, antigravity-oauth-token, or JSON under .claude/
//     or .gemini/, including any external CLAUDE_CONFIG_DIR) contains no non-empty refreshToken
//     or refresh_token field regardless of value (catches copy-then-rotate).
//  3. No regular file in fakeHome (or child env value) contains the host's refresh-token bytes
//     (reporting only SHA-256 prefixes, never secret bytes).
//  4. Missing roots, unreadable files, oversized files, and walk errors fail closed as "not scanned".
type HostRefreshGuard struct {
	hostHome         string
	claudeRefresh    []byte
	claudeRefreshSum string
	agyRefresh       []byte
	agyRefreshSum    string
	MaxScanBytes     int64
}

// NewHostRefreshGuard creates a structural guard anchored at the current user's home directory.
func NewHostRefreshGuard() (*HostRefreshGuard, error) {
	hostHome, err := os.UserHomeDir()
	if err != nil {
		return nil, fmt.Errorf("testhome: resolve user home for refresh guard: %w", err)
	}
	return NewHostRefreshGuardFrom(hostHome), nil
}

// NewHostRefreshGuardFrom creates a structural guard anchored at an explicit hostHome (for tests).
func NewHostRefreshGuardFrom(hostHome string) *HostRefreshGuard {
	g := &HostRefreshGuard{
		hostHome:     hostHome,
		MaxScanBytes: DefaultMaxScanBytes,
	}
	if tok := readHostClaudeRefreshToken(hostHome); len(tok) > 0 {
		g.claudeRefresh = tok
		g.claudeRefreshSum = sha256Prefix(tok)
	}
	if tok := readHostAgyRefreshToken(hostHome); len(tok) > 0 {
		g.agyRefresh = tok
		g.agyRefreshSum = sha256Prefix(tok)
	}
	return g
}

// CheckLiveEnv verifies that fakeHome is neither hostHome nor an ancestor of it, that no
// environment entry carries a *REFRESH* key or host refresh-token bytes, and that no home/config
// path variable points into hostHome (outside fakeHome and outside an isolated TMPDIR).
// It returns any external CLAUDE_CONFIG_DIR outside fakeHome so the caller can pass it to CheckTempHome.
func (g *HostRefreshGuard) CheckLiveEnv(env []string, fakeHome string) ([]string, error) {
	if g == nil {
		return nil, nil
	}
	canonHost := cleanOrCanon(g.hostHome)
	canonFake := cleanOrCanon(fakeHome)
	if canonFake != "" && canonHost != "" && (canonFake == canonHost || isInside(canonHost, canonFake)) {
		return nil, fmt.Errorf("testhome(#1890): fakeHome %q is or contains host home %q", fakeHome, g.hostHome)
	}
	hostClaudeDir := cleanOrCanon(filepath.Join(g.hostHome, ".claude"))
	hostAgyDir := cleanOrCanon(filepath.Join(g.hostHome, ".gemini", "antigravity-cli"))
	canonTmp := cleanOrCanon(os.TempDir())
	tmpSafe := canonTmp != "" && canonTmp != canonHost && canonTmp != hostClaudeDir && canonTmp != hostAgyDir &&
		!isInside(hostClaudeDir, canonTmp) && !isInside(hostAgyDir, canonTmp)

	var extraDirs []string
	for _, entry := range env {
		k, v, _ := strings.Cut(entry, "=")
		if strings.Contains(strings.ToUpper(k), "REFRESH") {
			return nil, fmt.Errorf("testhome(#1890): child env key %s carries a refresh credential", k)
		}
		if len(g.claudeRefresh) > 0 && bytes.Contains([]byte(v), g.claudeRefresh) {
			return nil, fmt.Errorf("testhome(#1890): child env %s contains host Claude refresh token (sha256:%s)", k, g.claudeRefreshSum)
		}
		if len(g.agyRefresh) > 0 && bytes.Contains([]byte(v), g.agyRefresh) {
			return nil, fmt.Errorf("testhome(#1890): child env %s contains host Antigravity refresh token (sha256:%s)", k, g.agyRefreshSum)
		}
		switch k {
		case "HOME", "USERPROFILE", "CLAUDE_CONFIG_DIR", "XDG_CONFIG_HOME", "XDG_DATA_HOME", "XDG_STATE_HOME", "XDG_CACHE_HOME":
			if v == "" {
				continue
			}
			canonV := cleanOrCanon(v)
			inFake := canonFake != "" && isInside(canonV, canonFake)
			inTmp := tmpSafe && isInside(canonV, canonTmp)
			if !inFake && !inTmp && canonHost != "" && pathOverlaps(canonV, canonHost) {
				return nil, fmt.Errorf("testhome(#1890): child env %s=%q points into host home %q", k, v, g.hostHome)
			}
			if k == "CLAUDE_CONFIG_DIR" && !inFake {
				extraDirs = append(extraDirs, v)
			}
		}
	}
	return extraDirs, nil
}

// CheckTempHome structurally verifies fakeHome (and any extraDirs such as an external
// CLAUDE_CONFIG_DIR) contains no symlinks escaping fakeHome, no non-empty refreshToken or
// refresh_token fields in credential JSON files, and no bytes matching the host's refresh tokens.
// Missing roots, walk errors, unreadable files, and oversized files fail closed as "not scanned".
func (g *HostRefreshGuard) CheckTempHome(fakeHome string, extraDirs ...string) error {
	if g == nil {
		return errors.New("testhome(#1890): not scanned: nil guard")
	}
	maxBytes := g.MaxScanBytes
	if maxBytes <= 0 {
		maxBytes = DefaultMaxScanBytes
	}
	roots := make([]string, 0, 1+len(extraDirs))
	roots = append(roots, fakeHome)
	for _, d := range extraDirs {
		if d != "" {
			roots = append(roots, d)
		}
	}
	for i, root := range roots {
		// External CLAUDE_CONFIG_DIR may legitimately not be created yet if the test only ran agy;
		// the primary fakeHome root MUST exist (missing fakeHome is a "not scanned" failure).
		info, err := os.Lstat(root)
		if err != nil {
			if i > 0 && errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return fmt.Errorf("testhome(#1890): not scanned: root %s: %w", root, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("testhome(#1890): not scanned: root %s is a symlink", root)
		}
		if !info.IsDir() {
			return fmt.Errorf("testhome(#1890): not scanned: root %s is not a directory", root)
		}
		canonRoot, err := filepath.EvalSymlinks(root)
		if err != nil {
			return fmt.Errorf("testhome(#1890): not scanned: resolve root %s: %w", root, err)
		}
		if err := g.scanRoot(root, canonRoot, maxBytes); err != nil {
			return err
		}
	}
	return nil
}

type tokenCheck struct {
	label string
	raw   []byte
	sum   string
}

func (g *HostRefreshGuard) currentRefreshTokens() []tokenCheck {
	var checks []tokenCheck
	add := func(label string, tok []byte) {
		if len(tok) == 0 {
			return
		}
		sum := sha256Prefix(tok)
		for _, c := range checks {
			if c.label == label && bytes.Equal(c.raw, tok) {
				return
			}
		}
		checks = append(checks, tokenCheck{label: label, raw: tok, sum: sum})
	}
	add("host Claude refresh token", g.claudeRefresh)
	add("host Antigravity refresh token", g.agyRefresh)
	if g.hostHome != "" {
		add("host Claude refresh token", readHostClaudeRefreshToken(g.hostHome))
		add("host Antigravity refresh token", readHostAgyRefreshToken(g.hostHome))
	}
	return checks
}

func (g *HostRefreshGuard) scanRoot(root, canonRoot string, maxBytes int64) error {
	if g.hostHome != "" {
		canonHost := cleanOrCanon(g.hostHome)
		hostCredDirs := []string{
			cleanOrCanon(filepath.Join(g.hostHome, ".claude")),
			cleanOrCanon(filepath.Join(g.hostHome, ".gemini", "antigravity-cli")),
		}
		if canonRoot == canonHost {
			return fmt.Errorf("testhome(#1890): temp home root %s resolves to host home %s", root, g.hostHome)
		}
		for _, hdir := range hostCredDirs {
			if hdir != "" && isInside(hdir, canonRoot) {
				return fmt.Errorf("testhome(#1890): temp home root %s contains host credential path %s", root, hdir)
			}
		}
	}
	tokens := g.currentRefreshTokens()
	return filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("testhome(#1890): not scanned: walk %s: %w", path, walkErr)
		}
		info, lerr := os.Lstat(path)
		if lerr != nil {
			return fmt.Errorf("testhome(#1890): not scanned: lstat %s: %w", path, lerr)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, rerr := filepath.EvalSymlinks(path)
			if rerr != nil {
				link, rlerr := os.Readlink(path)
				if rlerr != nil {
					return fmt.Errorf("testhome(#1890): not scanned: readlink %s: %w", path, rlerr)
				}
				if !filepath.IsAbs(link) {
					link = filepath.Join(filepath.Dir(path), link)
				}
				target = filepath.Clean(link)
			}
			if !isInside(target, canonRoot) {
				return fmt.Errorf("testhome(#1890): symlink %s resolves outside temp home (%s -> %s)", path, path, target)
			}
			return nil
		}
		if info.IsDir() || !info.Mode().IsRegular() {
			return nil
		}
		if info.Size() > maxBytes {
			return fmt.Errorf("testhome(#1890): not scanned: file %s is %d bytes (> %d limit)", path, info.Size(), maxBytes)
		}
		data, rerr := os.ReadFile(path)
		if rerr != nil {
			return fmt.Errorf("testhome(#1890): not scanned: read %s: %w", path, rerr)
		}
		if isCredentialJSONPath(path) {
			field, perr := findNonEmptyRefreshField(data)
			if perr != nil && isStrictCredentialFile(path) {
				return fmt.Errorf("testhome(#1890): not scanned: parse credential file %s: %w", path, perr)
			}
			if field != "" {
				return fmt.Errorf("testhome(#1890): temp home credential file %s contains non-empty %s", path, field)
			}
		}
		for _, tok := range tokens {
			if bytes.Contains(data, tok.raw) {
				return fmt.Errorf("testhome(#1890): temp home file %s contains %s (sha256:%s)", path, tok.label, tok.sum)
			}
		}
		return nil
	})
}

func isStrictCredentialFile(path string) bool {
	base := filepath.Base(path)
	return base == ".credentials.json" || base == "antigravity-oauth-token"
}

func isCredentialJSONPath(path string) bool {
	if isStrictCredentialFile(path) {
		return true
	}
	base := filepath.Base(path)
	if strings.HasSuffix(base, ".json") {
		slashed := filepath.ToSlash(path)
		if strings.Contains(slashed, "/.claude/") || strings.Contains(slashed, "/.gemini/") {
			return true
		}
	}
	return false
}

// findNonEmptyRefreshField parses JSON and returns "refreshToken" or "refresh_token" if any object
// at any depth carries a non-empty string value under either key, or the JSON parse error.
func findNonEmptyRefreshField(raw []byte) (string, error) {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		return "", err
	}
	return walkRefreshField(v), nil
}

func walkRefreshField(v any) string {
	switch x := v.(type) {
	case map[string]any:
		for k, val := range x {
			if k == "refreshToken" || k == "refresh_token" {
				if s, ok := val.(string); ok && strings.TrimSpace(s) != "" {
					return k
				}
			}
			if found := walkRefreshField(val); found != "" {
				return found
			}
		}
	case []any:
		for _, item := range x {
			if found := walkRefreshField(item); found != "" {
				return found
			}
		}
	}
	return ""
}

// GuardLiveTempHome registers a t.Cleanup hook verifying structurally that fakeHome (and any
// extraDirs) never holds a symlink escaping fakeHome, any non-empty refreshToken/refresh_token
// field, or any host refresh-token bytes.
func GuardLiveTempHome(t LiveTestingT, fakeHome string, extraDirs ...string) {
	t.Helper()
	g, err := NewHostRefreshGuard()
	if err != nil {
		t.Errorf("testhome: %v", err)
		return
	}
	guardWith(t, g, fakeHome, extraDirs...)
}

// GuardLiveTempHomeWith is GuardLiveTempHome with an explicit HostRefreshGuard (for unit tests).
func GuardLiveTempHomeWith(t LiveTestingT, g *HostRefreshGuard, fakeHome string, extraDirs ...string) {
	t.Helper()
	guardWith(t, g, fakeHome, extraDirs...)
}

func guardWith(t LiveTestingT, g *HostRefreshGuard, fakeHome string, extraDirs ...string) {
	dirs := append([]string(nil), extraDirs...)
	t.Cleanup(func() {
		if err := g.CheckTempHome(fakeHome, dirs...); err != nil {
			t.Errorf("%v", err)
		}
	})
}

func cleanOrCanon(p string) string {
	if p == "" {
		return ""
	}
	if canon, err := filepath.EvalSymlinks(p); err == nil {
		return canon
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

func isInside(path, root string) bool {
	if path == "" || root == "" {
		return false
	}
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return false
	}
	return rel == "." || filepath.IsLocal(rel)
}

func pathOverlaps(a, b string) bool {
	return isInside(a, b) || isInside(b, a)
}

func readHostClaudeRefreshToken(hostHome string) []byte {
	raw, err := os.ReadFile(filepath.Join(hostHome, ".claude", ".credentials.json"))
	if err != nil {
		return nil
	}
	var creds struct {
		OAuth struct {
			RefreshToken string `json:"refreshToken"`
		} `json:"claudeAiOauth"`
	}
	if json.Unmarshal(raw, &creds) != nil || creds.OAuth.RefreshToken == "" {
		return nil
	}
	return []byte(creds.OAuth.RefreshToken)
}

func readHostAgyRefreshToken(hostHome string) []byte {
	raw, err := os.ReadFile(filepath.Join(hostHome, ".gemini", "antigravity-cli", "antigravity-oauth-token"))
	if err != nil {
		return nil
	}
	var doc struct {
		Token struct {
			RefreshToken string `json:"refresh_token"`
		} `json:"token"`
	}
	if json.Unmarshal(raw, &doc) != nil || doc.Token.RefreshToken == "" {
		return nil
	}
	return []byte(doc.Token.RefreshToken)
}

func sha256Prefix(b []byte) string {
	if len(b) == 0 {
		return "missing"
	}
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:6])
}
