package doctor

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// An agy install is flat: ~/.gemini/config/plugins/<plugin>. A bin/ under the doctor's own root or
// a sibling's is reported, and -fix's half removes exactly those, leaving libexec/ alone.
func TestStrayBinIsReportedAndRemovedInAFlatLayout(t *testing.T) {
	plugins := filepath.Join(t.TempDir(), "plugins")
	root := filepath.Join(plugins, "prosthetic-conscience")
	sib := filepath.Join(plugins, "gray-area")
	clean := filepath.Join(plugins, "frank-exchange-of-views")
	older := filepath.Join(plugins, "sleeper-service")
	for _, r := range []string{root, sib, clean} {
		mustWrite(t, filepath.Join(r, "requirements.json"), `{"tools":[]}`)
		mustWrite(t, filepath.Join(r, "hooks.json"), `{"p-hooks":{"Stop":[{"command":"R=\"${PWD}\"; B=\"$R/libexec/x\""}]}}`)
		mustWrite(t, filepath.Join(r, "libexec", "kept"), "x")
	}
	mustWrite(t, filepath.Join(root, "bin", "sc-doctor"), "old")
	mustWrite(t, filepath.Join(sib, "bin", "telepathy"), "old")
	// A sibling whose hooks run nothing from libexec/ is another release; its bin/ is its own.
	mustWrite(t, filepath.Join(older, "requirements.json"), `{"tools":[]}`)
	mustWrite(t, filepath.Join(older, "bin", "theirs"), "live")

	ws := strayBinWarnings(root)
	if len(ws) != 2 {
		t.Fatalf("want a warning for each of the two stray bin/ dirs, got %v", ws)
	}
	for i, dir := range []string{filepath.Join(root, "bin"), filepath.Join(sib, "bin")} {
		if !strings.HasPrefix(ws[i], "STRAY BIN: "+dir+" ") || !strings.Contains(ws[i], "doctor --fix removes it") {
			t.Errorf("warning %d does not name %s and its remedy: %q", i, dir, ws[i])
		}
	}

	report := removeStrayBinDirs(root)
	if len(report) != 2 || !strings.Contains(report[0], "removed") || !strings.Contains(report[1], "removed") {
		t.Fatalf("want two removals reported, got %v", report)
	}
	for _, r := range []string{root, sib} {
		if _, err := os.Lstat(filepath.Join(r, "bin")); !os.IsNotExist(err) {
			t.Errorf("%s/bin survived -fix: %v", r, err)
		}
	}
	for _, r := range []string{root, sib, clean} {
		if _, err := os.Stat(filepath.Join(r, "libexec", "kept")); err != nil {
			t.Errorf("%s/libexec lost its file: %v", r, err)
		}
	}
	if ws := strayBinWarnings(root); len(ws) != 0 {
		t.Fatalf("nothing stray is left, yet: %v", ws)
	}
	if _, err := os.Stat(filepath.Join(older, "bin", "theirs")); err != nil {
		t.Fatalf("-fix removed the bin/ of a release whose hooks run from it: %v", err)
	}
}

// Through run: a stray bin/ in a Claude cache version dir pulls READY down to DEGRADED, and -fix
// removes it and reprints READY.
func TestRunReportsAndFixesAStrayBin(t *testing.T) {
	root := doctorRoot(t, manifestJSON("optional"))
	mustWrite(t, filepath.Join(root, ".claude-plugin", "hooks.json"), `{"hooks":{"Stop":[{"hooks":[{"type":"command","command":"B=\"${CLAUDE_PLUGIN_ROOT}/libexec/x\""}]}]}}`)
	mustWrite(t, filepath.Join(root, "bin", "sc-doctor"), "old")

	out, _ := doctor(t, root)
	if !strings.Contains(out, "STRAY BIN: "+filepath.Join(root, "bin")) || !strings.Contains(out, "VERDICT: DEGRADED") {
		t.Fatalf("a stray bin/ must be reported and degrade the verdict:\n%s", out)
	}

	var buf bytes.Buffer
	var fixed []binStatus
	if code := run([]string{"-root", root, "-fix"}, &buf, "", noExecutable, noFix(&fixed)); code != 0 {
		t.Fatalf("exit %d", code)
	}
	if !strings.Contains(buf.String(), "stray "+filepath.Join(root, "bin")+": removed") || strings.Contains(buf.String(), "STRAY BIN:") || !strings.Contains(buf.String(), "VERDICT: READY") {
		t.Fatalf("-fix must remove the stray bin/ and reprint READY:\n%s", buf.String())
	}
	if _, err := os.Lstat(filepath.Join(root, "bin")); !os.IsNotExist(err) {
		t.Fatalf("bin/ survived -fix: %v", err)
	}
}
