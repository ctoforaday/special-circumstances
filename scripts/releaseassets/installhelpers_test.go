package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

// installHelpersScript is the install-helpers action's one bash step, read from its action.yml.
func installHelpersScript(t *testing.T) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", ".github", "actions", "install-helpers", "action.yml"))
	if err != nil {
		t.Fatal(err)
	}
	var action struct {
		Runs struct {
			Steps []struct {
				Run string `yaml:"run"`
			} `yaml:"steps"`
		} `yaml:"runs"`
	}
	if err := yaml.Unmarshal(b, &action); err != nil {
		t.Fatal(err)
	}
	if len(action.Runs.Steps) != 1 || action.Runs.Steps[0].Run == "" {
		t.Fatalf("install-helpers has %d steps, want one bash step", len(action.Runs.Steps))
	}
	return action.Runs.Steps[0].Run
}

// runInstallHelpers runs the action's step from the repository root, as a job runs it, over a
// `from` directory holding the named files, for linux/amd64.
func runInstallHelpers(t *testing.T, files map[string]string) (to string, out string, err error) {
	return runInstallHelpersFor(t, "linux", "amd64", files, nil)
}

// runInstallHelpersFor runs the action's step for one target, with env added to the job's.
func runInstallHelpersFor(t *testing.T, hos, harch string, files map[string]string, env []string) (to string, out string, err error) {
	t.Helper()
	bash, lookErr := exec.LookPath("bash")
	if lookErr != nil {
		t.Skip("no bash on PATH")
	}
	root, absErr := filepath.Abs(filepath.Join("..", ".."))
	if absErr != nil {
		t.Fatal(absErr)
	}
	from := t.TempDir()
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(from, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	to = filepath.Join(t.TempDir(), "helpers")
	cmd := exec.Command(bash, "-e", "-c", installHelpersScript(t))
	cmd.Dir = root
	cmd.Env = append(append(os.Environ(), "FROM="+from, "TO="+to, "HOS="+hos, "HARCH="+harch), env...)
	b, err := cmd.CombinedOutput()
	return to, string(b), err
}

// TestInstallHelpersStagesEachExportUnderItsInstalledName: a leg's NATIVE_HELPER_DIR holds each
// helper under its lookup name AND each ASSETS export for the leg's arch under the name the helper
// loads it by, so feov-embed finds its model. The arch -> export pairs are nativedigest -assets',
// read from the checkout's real feov-embed ASSETS. An artifact set missing the export fails,
// naming it.
func TestInstallHelpersStagesEachExportUnderItsInstalledName(t *testing.T) {
	to, out, err := runInstallHelpers(t, map[string]string{
		"feov-embed_linux_amd64": "embed helper",
		"feov-ocr_linux_amd64":   "ocr helper",
		"gte-small.int8.tflite":  "the model",
	})
	if err != nil {
		t.Fatalf("install-helpers failed: %v\n%s", err, out)
	}
	for name, want := range map[string]string{
		"feov-embed":            "embed helper",
		"feov-ocr":              "ocr helper",
		"gte-small.int8.tflite": "the model",
	} {
		got, err := os.ReadFile(filepath.Join(to, name))
		if err != nil || string(got) != want {
			t.Errorf("%s = %q (%v), want %q\n%s", name, got, err, want, out)
		}
	}

	_, out, err = runInstallHelpers(t, map[string]string{
		"feov-embed_linux_amd64": "embed helper",
		"feov-ocr_linux_amd64":   "ocr helper",
	})
	if err == nil {
		t.Fatalf("install-helpers passed an artifact set without the model:\n%s", out)
	}
	if !strings.Contains(out, "gte-small.int8.tflite") {
		t.Fatalf("the refusal does not name the missing export:\n%s", out)
	}
}

// TestInstallHelpersPicksEachArchsExportAndRenamesIt: over an ASSETS file whose exports differ per
// arch and from the installed name, the action installs, for each target, that arch's export under
// the installed name, and never the other arch's: the arch -> export choice is nativedigest -assets'
// for the leg's arch, and the rename is the action's. The checkout's own ASSETS maps both arches to
// one file under its installed name, so it cannot show either; this native tree, put in front of
// nativedigest by a go on PATH that adds -native, does.
func TestInstallHelpersPicksEachArchsExportAndRenamesIt(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("SKIPPED, NOT PASSED: the go wrapper is a shell script; the Linux and macOS runs drive this")
	}
	realGo, err := exec.LookPath("go")
	if err != nil {
		t.Skip("SKIPPED, NOT PASSED: no go on PATH")
	}
	native := filepath.Join(t.TempDir(), "native")
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(native, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	sha := strings.Repeat("a", 64)
	write("PINS.txt", "")
	write("build.sh", "#!/bin/sh\n")
	write("pins.sh", "")
	write("feov-ocr/ASSETS", "")
	write("feov-ocr/PINS.txt", "")
	write("feov-embed/ASSETS", "model.bin amd64=model.x86.bin arm64=model.arm.bin\n")
	write("feov-embed/PINS.txt", sha+"  model.x86.bin  https://example.invalid/x\n"+sha+"  model.arm.bin  https://example.invalid/a\n")
	bin := t.TempDir()
	shim := "#!/bin/sh\nexec \"$REAL_GO\" \"$@\" -native \"$SYNTHETIC_NATIVE\"\n"
	if err := os.WriteFile(filepath.Join(bin, "go"), []byte(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{"PATH=" + bin + string(os.PathListSeparator) + os.Getenv("PATH"), "REAL_GO=" + realGo, "SYNTHETIC_NATIVE=" + native}
	for _, tc := range []struct{ hos, harch, export, other string }{
		{"linux", "amd64", "model.x86.bin", "model.arm.bin"},
		{"linux", "arm64", "model.arm.bin", "model.x86.bin"},
		{"darwin", "arm64", "model.arm.bin", "model.x86.bin"},
	} {
		suffix := "_" + tc.hos + "_" + tc.harch
		to, out, err := runInstallHelpersFor(t, tc.hos, tc.harch, map[string]string{
			"feov-embed" + suffix: "embed helper",
			"model.x86.bin":       "the x86 export",
			"model.arm.bin":       "the arm export",
		}, env)
		if err != nil {
			t.Fatalf("%s/%s: install-helpers failed: %v\n%s", tc.hos, tc.harch, err, out)
		}
		want := map[string]string{"model.x86.bin": "the x86 export", "model.arm.bin": "the arm export"}[tc.export]
		if got, err := os.ReadFile(filepath.Join(to, "model.bin")); err != nil || string(got) != want {
			t.Errorf("%s/%s: model.bin = %q (%v), want %q, the %s export\n%s", tc.hos, tc.harch, got, err, want, tc.harch, out)
		}
		for _, stray := range []string{tc.export, tc.other} {
			if _, err := os.Stat(filepath.Join(to, stray)); err == nil {
				t.Errorf("%s/%s: %s is installed under its release name\n%s", tc.hos, tc.harch, stray, out)
			}
		}
		// The other arch's export alone is not this arch's: the refusal names the missing one.
		_, out, err = runInstallHelpersFor(t, tc.hos, tc.harch, map[string]string{
			"feov-embed" + suffix: "embed helper",
			tc.other:              "the other export",
		}, env)
		if err == nil || !strings.Contains(out, tc.export) {
			t.Errorf("%s/%s: install-helpers with only %s = %v; want a refusal naming %s\n%s", tc.hos, tc.harch, tc.other, err, tc.export, out)
		}
	}
}
