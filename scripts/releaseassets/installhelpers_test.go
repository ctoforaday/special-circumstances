package main

import (
	"os"
	"os/exec"
	"path/filepath"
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
// `from` directory holding the named files, for one target.
func runInstallHelpers(t *testing.T, hos, harch string, files map[string]string) (to string, out string, err error) {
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
	cmd.Env = append(os.Environ(), "FROM="+from, "TO="+to, "HOS="+hos, "HARCH="+harch)
	b, err := cmd.CombinedOutput()
	return to, string(b), err
}

// TestInstallHelpersInstallsEachHelperAndItsAssets: for each target, a leg's NATIVE_HELPER_DIR holds
// each helper under its lookup name AND each file its ASSETS names, and nothing else, so feov-embed
// finds its model. The file names are nativedigest -assets', read from the checkout's real ASSETS. An
// artifact set missing the model fails, naming it.
func TestInstallHelpersInstallsEachHelperAndItsAssets(t *testing.T) {
	for _, tc := range []struct{ hos, harch, ext string }{{"linux", "amd64", ""}, {"darwin", "arm64", ""}, {"windows", "arm64", ".exe"}} {
		suffix := "_" + tc.hos + "_" + tc.harch + tc.ext
		files := map[string]string{
			"feov-embed" + suffix:   "embed helper",
			"feov-ocr" + suffix:     "ocr helper",
			"gte-small.int8.tflite": "the model",
			"unnamed.bin":           "a file no ASSETS names",
		}
		to, out, err := runInstallHelpers(t, tc.hos, tc.harch, files)
		if err != nil {
			t.Fatalf("%s/%s: install-helpers failed: %v\n%s", tc.hos, tc.harch, err, out)
		}
		want := map[string]string{"feov-embed" + tc.ext: "embed helper", "feov-ocr" + tc.ext: "ocr helper", "gte-small.int8.tflite": "the model"}
		entries, err := os.ReadDir(to)
		if err != nil || len(entries) != len(want) {
			t.Errorf("%s/%s: installed %v (%v), want exactly %v\n%s", tc.hos, tc.harch, entries, err, want, out)
		}
		for name, body := range want {
			if got, err := os.ReadFile(filepath.Join(to, name)); err != nil || string(got) != body {
				t.Errorf("%s/%s: %s = %q (%v), want %q\n%s", tc.hos, tc.harch, name, got, err, body, out)
			}
		}

		delete(files, "gte-small.int8.tflite")
		_, out, err = runInstallHelpers(t, tc.hos, tc.harch, files)
		if err == nil || !strings.Contains(out, "holds no gte-small.int8.tflite, which feov-embed loads") {
			t.Errorf("%s/%s: install-helpers without the model = %v; want a refusal naming it\n%s", tc.hos, tc.harch, err, out)
		}
	}
}
