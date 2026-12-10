package doctor

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/shared/agydaemon"
)

// suiteNames are the plugins the test marketplace names.
var suiteNames = []string{"prosthetic-conscience", "frank-exchange-of-views", "sleeper-service", "gray-area"}

// suiteMarketplace points the doctor at a marketplace manifest called name that names plugins.
func suiteMarketplace(t *testing.T, name string, plugins ...string) {
	t.Helper()
	repo := t.TempDir()
	var entries []string
	for _, p := range plugins {
		entries = append(entries, `{"name":"`+p+`","source":"./plugins/`+p+`"}`)
	}
	mustWrite(t, filepath.Join(repo, ".claude-plugin", "marketplace.json"), `{"name":"`+name+`","plugins":[`+strings.Join(entries, ",")+`]}`)
	t.Setenv("SC_MARKETPLACE_REPO", repo)
}

// isolateDropIn gives the test a home and configuration directory of its own, reads the drop-in
// as Linux does, and returns where agy-provision's drop-in lives there.
func isolateDropIn(t *testing.T) string {
	t.Helper()
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("USERPROFILE", home)
	t.Setenv("XDG_CONFIG_HOME", filepath.Join(home, ".config"))
	old := dropInGOOS
	dropInGOOS = "linux"
	t.Cleanup(func() { dropInGOOS = old })
	return filepath.Join(agydaemon.DropInDir(filepath.Join(home, ".config")), agydaemon.DropInName)
}

// libexecPlugin writes a plugin root named name whose hooks run from libexec/.
func libexecPlugin(t *testing.T, r, name string) {
	t.Helper()
	mustWrite(t, filepath.Join(r, ".claude-plugin", "plugin.json"), `{"name":"`+name+`"}`)
	mustWrite(t, filepath.Join(r, "hooks.json"), `{"p-hooks":{"Stop":[{"command":"R=\"${PWD}\"; B=\"$R/libexec/x\""}]}}`)
	mustWrite(t, filepath.Join(r, "libexec", "kept"), "x")
}

// kindOf is strayBins' verdict on dir, and whether it judged dir at all.
func kindOf(root, dir string) (strayKind, string, bool) {
	for _, s := range strayBins(root) {
		if s.Dir == dir {
			return s.Kind, s.Reason, true
		}
	}
	return 0, "", false
}

// An agy install is flat: ~/.gemini/config/plugins/<plugin>. A bin/ under the doctor's own root or
// a sibling's is reported, and -fix's half removes exactly those, leaving libexec/ alone.
func TestStrayBinIsReportedAndRemovedInAFlatLayout(t *testing.T) {
	isolateDropIn(t)
	suiteMarketplace(t, marketplaceName, suiteNames...)
	plugins := filepath.Join(t.TempDir(), "plugins")
	root := filepath.Join(plugins, "prosthetic-conscience")
	sib := filepath.Join(plugins, "gray-area")
	clean := filepath.Join(plugins, "frank-exchange-of-views")
	older := filepath.Join(plugins, "sleeper-service")
	for _, r := range []string{root, sib, clean} {
		libexecPlugin(t, r, filepath.Base(r))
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

// ANOTHER PUBLISHER'S PLUGIN IS NOT OURS, however its hooks are laid out: bin/ for the user's
// commands and libexec/ for hook programs is the ordinary split. A sibling the marketplace does
// not name is neither reported nor touched.
func TestStrayBinLeavesAThirdPartyPluginAlone(t *testing.T) {
	isolateDropIn(t)
	suiteMarketplace(t, marketplaceName, suiteNames...)
	plugins := filepath.Join(t.TempDir(), "plugins")
	root := filepath.Join(plugins, "prosthetic-conscience")
	theirs := filepath.Join(plugins, "someone-elses-plugin")
	libexecPlugin(t, root, "prosthetic-conscience")
	libexecPlugin(t, theirs, "someone-elses-plugin")
	mustWrite(t, filepath.Join(theirs, "bin", "their-cli"), "theirs")

	for _, w := range strayBinWarnings(root) {
		if strings.Contains(w, theirs) {
			t.Errorf("another publisher's bin/ is reported as the suite's: %q", w)
		}
	}
	for _, line := range removeStrayBinDirs(root) {
		if strings.Contains(line, theirs) {
			t.Errorf("-fix speaks of another publisher's bin/: %q", line)
		}
	}
	if _, err := os.Stat(filepath.Join(theirs, "bin", "their-cli")); err != nil {
		t.Fatalf("-fix removed another publisher's command: %v", err)
	}
}

// WHOSE A SIBLING IS COMES FROM THE MANIFEST, so a manifest that cannot be read, or is another
// marketplace's, leaves a sibling not measured: reported as such and never removed.
func TestStrayBinOfASiblingIsNotMeasuredWithoutTheSuitesManifest(t *testing.T) {
	for name, setup := range map[string]func(t *testing.T){
		"no manifest":           func(t *testing.T) { t.Setenv("SC_MARKETPLACE_REPO", t.TempDir()) },
		"another marketplace's": func(t *testing.T) { suiteMarketplace(t, "someone-else", suiteNames...) },
		"a manifest that is not JSON": func(t *testing.T) {
			repo := t.TempDir()
			mustWrite(t, filepath.Join(repo, ".claude-plugin", "marketplace.json"), "{")
			t.Setenv("SC_MARKETPLACE_REPO", repo)
		},
	} {
		t.Run(name, func(t *testing.T) {
			isolateDropIn(t)
			setup(t)
			plugins := filepath.Join(t.TempDir(), "plugins")
			root := filepath.Join(plugins, "prosthetic-conscience")
			sib := filepath.Join(plugins, "gray-area")
			libexecPlugin(t, root, "prosthetic-conscience")
			libexecPlugin(t, sib, "gray-area")
			mustWrite(t, filepath.Join(sib, "bin", "telepathy"), "old")

			kind, reason, ok := kindOf(root, filepath.Join(sib, "bin"))
			if !ok || kind != strayNotMeasured || !strings.Contains(reason, "marketplace.json") {
				t.Fatalf("want gray-area's bin/ not measured, naming the manifest; got kind %d, %q, found %v", kind, reason, ok)
			}
			if ws := strings.Join(strayBinWarnings(root), "\n"); !strings.Contains(ws, "STRAY BIN NOT MEASURED: "+filepath.Join(sib, "bin")) {
				t.Errorf("the warning does not say not measured:\n%s", ws)
			}
			removeStrayBinDirs(root)
			if _, err := os.Stat(filepath.Join(sib, "bin", "telepathy")); err != nil {
				t.Fatalf("-fix removed a bin/ it could not say was the suite's: %v", err)
			}
		})
	}
}

// -fix REMOVES NOTHING THROUGH A SYMLINK. A sibling root that is a link resolves outside the
// plugins directory, into a checkout or another install; its bin/ is reported and kept.
func TestStrayBinKeepsASymlinkedSiblingRoot(t *testing.T) {
	isolateDropIn(t)
	suiteMarketplace(t, marketplaceName, suiteNames...)
	base := t.TempDir()
	plugins := filepath.Join(base, "plugins")
	root := filepath.Join(plugins, "prosthetic-conscience")
	libexecPlugin(t, root, "prosthetic-conscience")
	target := filepath.Join(base, "checkout", "plugins", "gray-area")
	libexecPlugin(t, target, "gray-area")
	mustWrite(t, filepath.Join(target, "bin", "telepathy"), "checkout's")
	if err := os.Symlink(target, filepath.Join(plugins, "gray-area")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(plugins, "gray-area", "bin")

	kind, reason, ok := kindOf(root, dir)
	if !ok || kind != strayThroughSymlink || !strings.Contains(reason, "symlink") {
		t.Fatalf("want the symlinked root's bin/ kept, naming the symlink; got kind %d, %q, found %v", kind, reason, ok)
	}
	if ws := strings.Join(strayBinWarnings(root), "\n"); !strings.Contains(ws, "STRAY BIN KEPT: "+dir) {
		t.Errorf("the warning does not say kept:\n%s", ws)
	}
	removeStrayBinDirs(root)
	if _, err := os.Stat(filepath.Join(target, "bin", "telepathy")); err != nil {
		t.Fatalf("-fix removed a bin/ outside the plugins directory, through a symlink: %v", err)
	}
}

// The same in a versioned cache, where the link can sit one level up: <market>/<plugin> is a
// symlink and <version> beneath it a real directory.
func TestStrayBinKeepsASymlinkedPluginDirInAVersionedCache(t *testing.T) {
	isolateDropIn(t)
	suiteMarketplace(t, marketplaceName, suiteNames...)
	base := t.TempDir()
	market := filepath.Join(base, "cache", "special-circumstances")
	root := filepath.Join(market, "prosthetic-conscience", "0.56.0")
	libexecPlugin(t, root, "prosthetic-conscience")
	elsewhere := filepath.Join(base, "elsewhere", "gray-area")
	libexecPlugin(t, filepath.Join(elsewhere, "0.24.0"), "gray-area")
	mustWrite(t, filepath.Join(elsewhere, "0.24.0", "bin", "telepathy"), "elsewhere's")
	if err := os.Symlink(elsewhere, filepath.Join(market, "gray-area")); err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(market, "gray-area", "0.24.0", "bin")

	if kind, reason, ok := kindOf(root, dir); !ok || kind != strayThroughSymlink {
		t.Fatalf("want the bin/ under a symlinked plugin dir kept; got kind %d, %q, found %v", kind, reason, ok)
	}
	removeStrayBinDirs(root)
	if _, err := os.Stat(filepath.Join(elsewhere, "0.24.0", "bin", "telepathy")); err != nil {
		t.Fatalf("-fix removed a bin/ through a symlinked plugin dir: %v", err)
	}
}

// A bin that is itself a symlink is reported and left as it is: -fix follows no link, and does not
// unlink one either.
func TestStrayBinKeepsABinThatIsASymlink(t *testing.T) {
	isolateDropIn(t)
	base := t.TempDir()
	root := filepath.Join(base, "plugins", "prosthetic-conscience")
	libexecPlugin(t, root, "prosthetic-conscience")
	target := filepath.Join(base, "shared-bin")
	mustWrite(t, filepath.Join(target, "tool"), "x")
	dir := filepath.Join(root, "bin")
	if err := os.Symlink(target, dir); err != nil {
		t.Fatal(err)
	}

	kind, reason, ok := kindOf(root, dir)
	if !ok || kind != strayBinIsSymlink || !strings.Contains(reason, target) {
		t.Fatalf("want a bin symlink kept, naming its target; got kind %d, %q, found %v", kind, reason, ok)
	}
	if report := strings.Join(removeStrayBinDirs(root), "\n"); !strings.Contains(report, "stray "+dir+": not removed") {
		t.Errorf("-fix does not say it left the link:\n%s", report)
	}
	if fi, err := os.Lstat(dir); err != nil || fi.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("-fix removed or replaced the bin symlink: %v", err)
	}
	if _, err := os.Stat(filepath.Join(target, "tool")); err != nil {
		t.Fatalf("-fix reached through the bin symlink: %v", err)
	}
}

// A DROP-IN WRITTEN BEFORE THE MOVE RUNS agy-wake FROM bin/: the doctor keeps that bin/ and says
// how to move the drop-in, rather than end every wake without a word. Each state the drop-in can
// be in is its own case.
func TestStrayBinAndTheDaemonDropIn(t *testing.T) {
	cases := []struct {
		name    string
		goos    string
		dropIn  func(t *testing.T, path, sib string)
		want    strayKind
		removed bool
		says    func(sib string) []string
	}{
		{
			name: "the drop-in runs a program in bin",
			goos: "linux",
			dropIn: func(t *testing.T, path, sib string) {
				mustWrite(t, path, agydaemon.DropInBody("/x/telepathy", "/cfg/token.env", filepath.Join(sib, "bin", "telepathy")))
			},
			want: strayDropInRuns,
			says: func(sib string) []string {
				return []string{"STRAY BIN KEPT: ", filepath.Join(sib, "libexec", "telepathy") + " agy-provision", "the daemon restart it prints", "the human's agreement"}
			},
		},
		{
			name: "the drop-in runs the program in libexec",
			goos: "linux",
			dropIn: func(t *testing.T, path, sib string) {
				mustWrite(t, path, agydaemon.DropInBody("/x/telepathy", "/cfg/token.env", filepath.Join(sib, "libexec", "telepathy")))
			},
			want: strayRemove, removed: true,
		},
		{name: "no drop-in", goos: "linux", dropIn: func(*testing.T, string, string) {}, want: strayRemove, removed: true},
		{
			name: "the drop-in cannot be read",
			goos: "linux",
			dropIn: func(t *testing.T, path, _ string) {
				if err := os.MkdirAll(path, 0o755); err != nil {
					t.Fatal(err)
				}
			},
			want: strayNotMeasured,
			says: func(string) []string { return []string{"STRAY BIN NOT MEASURED: ", "cannot be read"} },
		},
		{
			name: "the drop-in holds no agy-wake line",
			goos: "linux",
			dropIn: func(t *testing.T, path, _ string) {
				mustWrite(t, path, "[Service]\nEnvironmentFile=-/cfg/token.env\n")
			},
			want: strayNotMeasured,
			says: func(string) []string { return []string{"STRAY BIN NOT MEASURED: ", "holds no " + agydaemon.WakeLine} },
		},
		{
			name:   "the configuration directory is elsewhere",
			goos:   "linux",
			dropIn: func(t *testing.T, _, _ string) { t.Setenv("XDG_CONFIG_HOME", t.TempDir()) },
			want:   strayNotMeasured,
			says:   func(string) []string { return []string{"STRAY BIN NOT MEASURED: ", "$XDG_CONFIG_HOME is "} },
		},
		{
			// agy-provision writes a drop-in on Linux only: elsewhere there is none to read.
			name: "off Linux",
			goos: "darwin",
			dropIn: func(t *testing.T, path, sib string) {
				mustWrite(t, path, agydaemon.DropInBody("/x/telepathy", "/cfg/token.env", filepath.Join(sib, "bin", "telepathy")))
			},
			want: strayRemove, removed: true,
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := isolateDropIn(t)
			dropInGOOS = c.goos
			suiteMarketplace(t, marketplaceName, suiteNames...)
			plugins := filepath.Join(t.TempDir(), "plugins")
			root := filepath.Join(plugins, "prosthetic-conscience")
			sib := filepath.Join(plugins, "gray-area")
			libexecPlugin(t, root, "prosthetic-conscience")
			libexecPlugin(t, sib, "gray-area")
			mustWrite(t, filepath.Join(sib, "bin", "telepathy"), "old")
			c.dropIn(t, path, sib)
			dir := filepath.Join(sib, "bin")

			kind, reason, ok := kindOf(root, dir)
			if !ok || kind != c.want {
				t.Fatalf("want kind %d for %s, got %d (%q), found %v", c.want, dir, kind, reason, ok)
			}
			ws := strings.Join(strayBinWarnings(root), "\n")
			if c.says != nil {
				for _, s := range c.says(sib) {
					if !strings.Contains(ws, s) {
						t.Errorf("the warning does not say %q:\n%s", s, ws)
					}
				}
			}
			if kind != strayRemove && strings.Contains(ws, "nothing in the suite reads it") {
				t.Errorf("a kept bin/ is said to be read by nothing:\n%s", ws)
			}
			removeStrayBinDirs(root)
			_, err := os.Stat(filepath.Join(dir, "telepathy"))
			if gone := os.IsNotExist(err); gone != c.removed {
				t.Fatalf("bin/telepathy removed=%v, want %v (%v)", gone, c.removed, err)
			}
		})
	}
}

// Through run: a stray bin/ in a Claude cache version dir pulls READY down to DEGRADED, and -fix
// removes it and reprints READY.
func TestRunReportsAndFixesAStrayBin(t *testing.T) {
	isolateDropIn(t)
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
	if !strings.Contains(buf.String(), "stray "+filepath.Join(root, "bin")+": removed") || strings.Contains(buf.String(), "STRAY BIN") || !strings.Contains(buf.String(), "VERDICT: READY") {
		t.Fatalf("-fix must remove the stray bin/ and reprint READY:\n%s", buf.String())
	}
	if _, err := os.Lstat(filepath.Join(root, "bin")); !os.IsNotExist(err) {
		t.Fatalf("bin/ survived -fix: %v", err)
	}
}
