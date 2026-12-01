//go:build linux

package main

import (
	"bytes"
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

var (
	agylendTestBinOnce sync.Once
	agylendTestBinPath string
	agylendTestBinErr  error
)

func buildTestAgylend(t *testing.T) string {
	t.Helper()
	agylendTestBinOnce.Do(func() {
		dir, err := os.MkdirTemp("", "agylend-test-*")
		if err != nil {
			agylendTestBinErr = err
			return
		}
		out := filepath.Join(dir, "agylend")
		cmd := exec.Command("go", "build", "-buildvcs=false", "-o", out, ".")
		if b, err := cmd.CombinedOutput(); err != nil {
			agylendTestBinErr = errors.New(string(b))
			return
		}
		agylendTestBinPath = out
	})
	if agylendTestBinErr != nil {
		t.Fatalf("build agylend: %v", agylendTestBinErr)
	}
	return agylendTestBinPath
}

func writeTestHostTok(t *testing.T, home string, left time.Duration, tok string) {
	t.Helper()
	dir := filepath.Join(home, ".gemini", "antigravity-cli")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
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
	if err := os.WriteFile(filepath.Join(dir, "antigravity-oauth-token"), b, 0o600); err != nil {
		t.Fatal(err)
	}
}

// TestAgylendMinMinutesBase10 pins base-10 parsing of --min-minutes so "015" means 15 (not octal
// 13) and "08" is accepted (not rejected as invalid octal).
func TestAgylendMinMinutesBase10(t *testing.T) {
	bin := buildTestAgylend(t)

	t.Run("015 parses as decimal 15 and rejects a 14m token", func(t *testing.T) {
		host := t.TempDir()
		cache := t.TempDir()
		writeTestHostTok(t, host, 14*time.Minute, "ya29.14m")
		cmd := exec.Command(bin, "--host-home", host, "--min-minutes", "015")
		cmd.Env = append(os.Environ(), "HOME="+host, "XDG_CACHE_HOME="+cache)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err == nil {
			t.Fatalf("expected 14m token to be refused under --min-minutes 015; stdout=%q stderr=%q", stdout.String(), stderr.String())
		}
		if stdout.Len() != 0 {
			t.Fatalf("refused run wrote to stdout: %q", stdout.String())
		}
	})

	t.Run("08 parses as decimal 8 and accepts a 10m token", func(t *testing.T) {
		host := t.TempDir()
		cache := t.TempDir()
		writeTestHostTok(t, host, 10*time.Minute, "ya29.10m")
		cmd := exec.Command(bin, "--host-home", host, "--min-minutes", "08")
		cmd.Env = append(os.Environ(), "HOME="+host, "XDG_CACHE_HOME="+cache)
		var stdout, stderr bytes.Buffer
		cmd.Stdout = &stdout
		cmd.Stderr = &stderr
		if err := cmd.Run(); err != nil {
			t.Fatalf("expected 10m token to succeed under --min-minutes 08: %v\nstderr=%s", err, stderr.String())
		}
		out := stdout.String()
		if !strings.HasSuffix(out, "\n") || strings.Count(out, "\n") != 1 {
			t.Fatalf("stdout must be exactly one JSON line with trailing newline, got %q", out)
		}
		if !strings.Contains(out, "ya29.10m") || strings.Contains(out, "refresh_token") {
			t.Fatalf("unexpected lent JSON: %q", out)
		}
	})
}

// TestAgylendParentPIDRecheck pins the Linux getppid() recheck after arming PR_SET_PDEATHSIG so a
// tool whose parent already exited before prctl ran refuses immediately without starting agy.
func TestAgylendParentPIDRecheck(t *testing.T) {
	bin := buildTestAgylend(t)
	host := t.TempDir()
	cache := t.TempDir()
	writeTestHostTok(t, host, 45*time.Minute, "ya29.fresh")

	// Pass a mismatched --parent-pid (never equal to os.Getppid()).
	bogusParent := os.Getpid() + 100000
	cmd := exec.Command(bin, "--host-home", host, "--parent-pid", strconv.Itoa(bogusParent))
	cmd.Env = append(os.Environ(), "HOME="+host, "XDG_CACHE_HOME="+cache)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err == nil {
		t.Fatalf("expected non-zero exit when --parent-pid mismatches getppid; stdout=%q stderr=%q", stdout.String(), stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("expected empty stdout on parent mismatch, got %q", stdout.String())
	}
	if !strings.Contains(stderr.String(), "parent") {
		t.Fatalf("expected parent-exited diagnostic on stderr, got %q", stderr.String())
	}
}

// TestAgylendCancelExitsNonZeroWithEmptyStdout pins that cancelling agylend directly with SIGTERM
// or SIGINT exits non-zero, writes nothing to stdout, kills the stub agy, and frees the lock.
func TestAgylendCancelExitsNonZeroWithEmptyStdout(t *testing.T) {
	bin := buildTestAgylend(t)

	for _, tc := range []struct {
		name      string
		sig       syscall.Signal
		ignoreInt bool
	}{
		{"SIGTERM", syscall.SIGTERM, false},
		{"SIGINT", syscall.SIGINT, false},
		{"SIGINT_inherited_SIG_IGN", syscall.SIGINT, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			host := t.TempDir()
			cache := t.TempDir()
			stubDir := t.TempDir()
			binDir := t.TempDir()
			writeTestHostTok(t, host, 3*time.Minute, "ya29.cancel")

			stub := `#!/usr/bin/env bash
set -euo pipefail
spid=""
trap '[ -n "$spid" ] && kill -KILL "$spid" 2>/dev/null || true; exit 143' TERM INT HUP
printf '%s\n' "$$" > "$STUB_DIR/started.pid"
( trap '' TERM; exec sleep 15 ) &
spid=$!
while kill -0 "$spid" 2>/dev/null; do
  wait "$spid" 2>/dev/null || true
done
`
			if err := os.WriteFile(filepath.Join(binDir, "agy"), []byte(stub), 0o755); err != nil {
				t.Fatal(err)
			}

			var cmd *exec.Cmd
			if tc.ignoreInt {
				cmd = exec.Command("python3", "-c",
					"import os, signal, sys; signal.signal(signal.SIGINT, signal.SIG_IGN); os.execv(sys.argv[1], sys.argv[1:])",
					bin, "--host-home", host, "--min-minutes", "15")
			} else {
				cmd = exec.Command(bin, "--host-home", host, "--min-minutes", "15")
			}
			cmd.Env = append(os.Environ(),
				"HOME="+host,
				"XDG_CACHE_HOME="+cache,
				"STUB_DIR="+stubDir,
				"PATH="+binDir+string(os.PathListSeparator)+os.Getenv("PATH"),
			)
			var stdout, stderr bytes.Buffer
			cmd.Stdout = &stdout
			cmd.Stderr = &stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}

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
				_ = cmd.Process.Kill()
				_ = cmd.Wait()
				t.Fatal("stub agy never started")
			}
			t.Cleanup(func() { _ = syscall.Kill(stubPid, syscall.SIGKILL) })

			if err := cmd.Process.Signal(tc.sig); err != nil {
				t.Fatal(err)
			}
			waitDone := make(chan error, 1)
			go func() { waitDone <- cmd.Wait() }()
			var err error
			select {
			case err = <-waitDone:
			case <-time.After(3 * time.Second):
				_ = cmd.Process.Kill()
				<-waitDone
				t.Fatalf("agylend did not exit within 3s on %s; stdout=%q stderr=%q", tc.name, stdout.String(), stderr.String())
			}
			if err == nil {
				t.Fatalf("agylend exited 0 on %s; stdout=%q stderr=%q", tc.name, stdout.String(), stderr.String())
			}
			if stdout.Len() != 0 {
				t.Fatalf("agylend wrote stdout on cancel: %q", stdout.String())
			}
			if kerr := syscall.Kill(stubPid, 0); !errors.Is(kerr, syscall.ESRCH) {
				t.Fatalf("stub pid %d still alive after agylend cancel (err=%v)", stubPid, kerr)
			}
			lockPath := filepath.Join(cache, "special-circumstances", "agy-renew.lock")
			if err := exec.Command("flock", "-n", lockPath, "true").Run(); err != nil {
				t.Fatalf("lock still held after agylend cancel: %v", err)
			}
		})
	}
}
