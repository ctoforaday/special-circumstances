package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/scripts/internal/gitx"
)

// TestPluginToolsBuildStandalone pins #1751: every plugin's tools/ module must build all of its
// shipped ./cmd/... binaries from a copy of plugins/<name>/ alone, with no monorepo around it
// (no ../../../shared replace, no go.work). This is the exact build environment sc-doctor -fix
// faces when falling back to `go build` from an installed plugin directory.
func TestPluginToolsBuildStandalone(t *testing.T) {
	if testing.Short() {
		t.Skip("-short: skipping standalone plugin go build")
	}
	root, err := gitx.Root()
	if err != nil {
		t.Fatal(err)
	}
	modFiles, err := filepath.Glob(filepath.Join(root, "plugins", "*", "tools", "go.mod"))
	if err != nil {
		t.Fatal(err)
	}
	if len(modFiles) == 0 {
		t.Fatal("found 0 plugins/*/tools/go.mod files")
	}

	for _, modFile := range modFiles {
		toolsDir := filepath.Dir(modFile)
		pluginDir := filepath.Dir(toolsDir)
		pluginName := filepath.Base(pluginDir)

		t.Run(pluginName, func(t *testing.T) {
			// 1. Static guard: no local filesystem replace directive pointing outside the plugin.
			rawMod, err := os.ReadFile(modFile)
			if err != nil {
				t.Fatal(err)
			}
			for _, line := range strings.Split(string(rawMod), "\n") {
				trimmed := strings.TrimSpace(line)
				if strings.HasPrefix(trimmed, "replace ") && strings.Contains(trimmed, "=> ../") {
					t.Fatalf("%s/tools/go.mod has a relative replace directive outside the plugin: %s", pluginName, trimmed)
				}
			}

			// 2. Copy ONLY plugins/<name>/tools into an isolated temp dir with no monorepo above it.
			isolated := t.TempDir()
			dstTools := filepath.Join(isolated, "plugins", pluginName, "tools")
			copyTrackedPluginTools(t, root, pluginName, dstTools)

			cmdEntries, err := os.ReadDir(filepath.Join(dstTools, "cmd"))
			if err != nil {
				t.Fatalf("read %s/tools/cmd: %v", pluginName, err)
			}
			cmdCount := 0
			for _, e := range cmdEntries {
				if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
					cmdCount++
				}
			}
			if cmdCount == 0 {
				t.Fatalf("%s/tools/cmd has 0 command directories", pluginName)
			}

			// 3. Build every shipped ./cmd/... binary with GOWORK=off.
			outDir := filepath.Join(t.TempDir(), "bin")
			if err := os.MkdirAll(outDir, 0o755); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("go", "build", "-buildvcs=false", "-o", outDir, "./cmd/...")
			cmd.Dir = dstTools
			cmd.Env = append(os.Environ(), "GOWORK=off")
			var combined bytes.Buffer
			cmd.Stdout = &combined
			cmd.Stderr = &combined
			if err := cmd.Run(); err != nil {
				t.Fatalf("standalone `go build ./cmd/...` for %s failed: %v\n%s", pluginName, err, combined.String())
			}
		})
	}
}

func copyTrackedPluginTools(t *testing.T, root, pluginName, dstTools string) {
	t.Helper()
	prefix := "plugins/" + pluginName + "/tools"
	out, err := gitx.Run(root, "ls-files", "-co", "--exclude-standard", "--", prefix)
	if err != nil {
		t.Fatal(err)
	}
	copied := 0
	for _, rel := range gitx.Lines(out) {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			t.Fatal(err)
		}
		sub := strings.TrimPrefix(rel, prefix+"/")
		target := filepath.Join(dstTools, filepath.FromSlash(sub))
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(target, b, 0o644); err != nil {
			t.Fatal(err)
		}
		copied++
	}
	if copied == 0 {
		t.Fatalf("copied 0 files for %s", prefix)
	}
}
