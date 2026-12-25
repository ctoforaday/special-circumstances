package doctor

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

// The prune deletes files on users' machines, so each test here states what survives it. The rule is
// fetch-bin.sh's; `fetch` runs it after an install, `prune` runs it alone, and sc-doctor -fix runs
// `prune` for each of the suite's plugins.

// pruneFixture is a plugin whose release installs alpha, beta, fake-helper and model.bin.
func pruneFixture(t *testing.T) fetchFixture {
	t.Helper()
	return pruneFixtureAt(t, t.TempDir())
}

func pruneFixtureAt(t *testing.T, root string) fetchFixture {
	t.Helper()
	f := newFetchFixtureAt(t, root, []string{"alpha", "beta"}, nil, nil)
	addNativeToFixture(t, f.root, f.rel, "fake-helper", []string{"model.bin"}, nil, nil)
	mustWrite(t, filepath.Join(f.root, "native", "fake-helper", "PINS.txt"), "")
	return f
}

var pruneInstalled = []string{"alpha", "beta", "fake-helper", "model.bin"}

// orphan is a file no line, helper or command of the fixture names: the earlier release's model.
const orphan = "gte-small.int8.ort"

func (f fetchFixture) lib(name string) string { return filepath.Join(f.root, "libexec", name) }

// complete installs the fixture's release, then puts the orphan in libexec/.
func (f fetchFixture) complete(t *testing.T) {
	t.Helper()
	if _, _, code := f.run(t, "", "fetch"); code != 0 {
		t.Fatalf("fetch failed: %s", f.failedCause(t))
	}
	mustWrite(t, f.lib(orphan), "an earlier release's model")
}

func exists(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

// TestPruneRemovesOnlyWhatTheReleaseDoesNotInstall drives one libexec/ through the three ways a prune
// runs: a fetch over an earlier release's install, `fetch-bin.sh prune`, and the doctor's half of
// -fix. Every way removes the same files and says each, and leaves the rest.
func TestPruneRemovesOnlyWhatTheReleaseDoesNotInstall(t *testing.T) {
	removed := []string{orphan, "alphabet", "alpha_linux_amd64", "model.bin.old", "model.bin.exe", "a file with spaces", "*", "[a]lpha", "-rf", "SHA256SUMS"}
	kept := []string{
		"alpha.exe", "beta.exe", "fake-helper.exe", // the other platforms' spelling of a command
		"alpha~", "alpha.exe~", "model.bin~", // where the Go toolchain moves a running executable
		"Alpha.EXE", "MODEL.BIN", // one file with model.bin where names fold case
		".alpha.swp", ".DS_Store",
	}
	ways := map[string]func(t *testing.T, f fetchFixture) string{
		"fetch": func(t *testing.T, f fetchFixture) string {
			f.stamp(t, "fixture--v0.0.1")
			out, errOut, code := f.run(t, "", "fetch")
			if code != 0 || errOut != "" {
				t.Fatalf("fetch: exit %d, stderr %q", code, errOut)
			}
			return out
		},
		"prune": func(t *testing.T, f fetchFixture) string {
			out, errOut, code := f.run(t, "", "prune")
			if code != 0 || errOut != "" {
				t.Fatalf("prune: exit %d, stderr %q", code, errOut)
			}
			return out
		},
		"doctor": func(t *testing.T, f fetchFixture) string {
			return strings.Join(pruneLibexec(f.root), "\n")
		},
	}
	for way, prune := range ways {
		t.Run(way, func(t *testing.T) {
			isolateDropIn(t)
			f := pruneFixture(t)
			f.complete(t)
			for _, n := range append(slices.Clone(removed), kept...) {
				mustWrite(t, f.lib(n), "x")
			}
			outside := filepath.Join(t.TempDir(), "theirs.bin")
			mustWrite(t, outside, "theirs")
			mustWrite(t, f.lib(filepath.Join("subdir", orphan)), "nested")
			for link, target := range map[string]string{"link.bin": outside, "dangling.bin": outside + ".gone", "linkdir": filepath.Dir(outside)} {
				if err := os.Symlink(target, f.lib(link)); err != nil {
					t.Fatal(err)
				}
			}

			said := prune(t, f)
			for _, n := range removed {
				if exists(f.lib(n)) {
					t.Errorf("%q survived", n)
				}
				if !strings.Contains(said, "removed "+f.lib(n)+", which fixture--v"+fixtureVersion+" does not install") {
					t.Errorf("nothing says %q was removed:\n%s", n, said)
				}
			}
			for _, n := range append(append(slices.Clone(pruneInstalled), kept...), "link.bin", "dangling.bin", "linkdir", filepath.Join("subdir", orphan)) {
				if !exists(f.lib(n)) {
					t.Errorf("%q was removed", n)
				}
			}
			if !exists(outside) {
				t.Error("the target of a symlink in libexec/ was removed")
			}
			if n := strings.Count(said, " removed "); n != len(removed) {
				t.Errorf("%d removals said, want %d:\n%s", n, len(removed), said)
			}
			if _, err := os.Stat(f.state("lock")); err == nil {
				t.Error("the prune left its lock")
			}
			// A second prune finds nothing to do and says nothing.
			if out, _, code := f.run(t, "", "prune"); code != 0 || out != "" {
				t.Errorf("a prune with nothing to remove: exit %d, %q", code, out)
			}
		})
	}
}

// TestPruneRemovesNothingItCannotJudge: over anything but a complete install of the release this
// plugin directory names, whole and readable, a prune removes nothing, says why and exits 0.
func TestPruneRemovesNothingItCannotJudge(t *testing.T) {
	assets := func(f fetchFixture) string { return filepath.Join(f.root, "native", "fake-helper", "ASSETS") }
	must := func(t *testing.T, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, why string
		breakIt   func(t *testing.T, f fetchFixture)
	}{
		{"no stamp", "complete install of fixture--v" + fixtureVersion, func(t *testing.T, f fetchFixture) { must(t, os.Remove(f.state("installed"))) }},
		{"another release's stamp", "complete install of fixture--v" + fixtureVersion, func(t *testing.T, f fetchFixture) { f.stamp(t, "fixture--v0.0.1") }},
		{"no .fetch at all", "installed a release there", func(t *testing.T, f fetchFixture) { must(t, os.RemoveAll(filepath.Join(f.root, ".fetch"))) }},
		{"a command missing", "complete install", func(t *testing.T, f fetchFixture) { must(t, os.Remove(f.lib("beta"))) }},
		{"a helper missing", "complete install", func(t *testing.T, f fetchFixture) { must(t, os.Remove(f.lib("fake-helper"))) }},
		{"an asset missing", "complete install", func(t *testing.T, f fetchFixture) { must(t, os.Remove(f.lib("model.bin"))) }},
		{"an ASSETS line of two names", "is not one file name", func(t *testing.T, f fetchFixture) {
			mustWrite(t, assets(f), "model.bin amd64=model.bin\n")
		}},
		{"an ASSETS that is no file", "cannot read", func(t *testing.T, f fetchFixture) {
			must(t, os.Remove(assets(f)))
			must(t, os.Mkdir(assets(f), 0o755))
		}},
		{"an ASSETS it may not read", "cannot read", func(t *testing.T, f fetchFixture) {
			must(t, os.Chmod(assets(f), 0))
			if _, err := os.ReadFile(assets(f)); err == nil {
				t.Skip("SKIPPED, NOT PASSED: this user reads a file of mode 0")
			}
		}},
		{"a helper without its ASSETS", "has no ASSETS file", func(t *testing.T, f fetchFixture) { must(t, os.Remove(assets(f))) }},
		{"no command listed", "no command is listed", func(t *testing.T, f fetchFixture) {
			must(t, os.RemoveAll(filepath.Join(f.root, "tools", "cmd")))
		}},
		{"no version", "complete install", func(t *testing.T, f fetchFixture) {
			mustWrite(t, filepath.Join(f.root, ".claude-plugin", "plugin.json"), "{\n  \"name\": \"fixture\"\n}\n")
		}},
		{"libexec a symlink", "not a directory of this plugin's own", func(t *testing.T, f fetchFixture) {
			elsewhere := filepath.Join(t.TempDir(), "elsewhere")
			must(t, os.Rename(filepath.Join(f.root, "libexec"), elsewhere))
			must(t, os.Symlink(elsewhere, filepath.Join(f.root, "libexec")))
		}},
		{"a fetch under way", "another fetch holds", func(t *testing.T, f fetchFixture) { f.holdLockBy(t, os.Getpid()) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := pruneFixture(t)
			f.complete(t)
			tc.breakIt(t, f)
			before := f.binEntries(t)
			out, errOut, code := f.run(t, "", "prune")
			if code != 0 || errOut != "" || !strings.Contains(out, "removed nothing from "+filepath.Join(f.root, "libexec")+": ") || !strings.Contains(out, tc.why) {
				t.Errorf("exit %d, stdout %q, stderr %q; want exit 0 and a refusal saying %q", code, out, errOut, tc.why)
			}
			if after := f.binEntries(t); !slices.Equal(after, before) || !slices.Contains(after, orphan) {
				t.Errorf("libexec/ held %v and holds %v", before, after)
			}
		})
	}
}

// TestAPruneWithoutItsToolsRemovesNothingItIsUnsureOf: a name that differs from the release's in case
// alone cannot be judged without tr, and stays.
func TestAPruneWithoutItsToolsRemovesNothingItIsUnsureOf(t *testing.T) {
	f := pruneFixture(t)
	f.complete(t)
	f.run(t, toolPath(t, []string{"tr"}, nil), "prune")
	if !exists(f.lib(orphan)) {
		t.Error("a name whose case could not be folded was removed")
	}
}

// TestAPruneKeepsTheReleasesFilesWhateverTrAnswers: a tr that prints the wrong text must not cost
// libexec/ a file the release installs.
func TestAPruneKeepsTheReleasesFilesWhateverTrAnswers(t *testing.T) {
	f := pruneFixture(t)
	f.complete(t)
	kept := []string{"alpha.exe", "alpha~", "model.bin~"}
	for _, name := range kept {
		mustWrite(t, f.lib(name), "x")
	}
	f.run(t, toolPath(t, nil, map[string]string{"tr": "cat >/dev/null; echo wrong$$"}), "prune")
	for _, name := range append(kept, pruneInstalled...) {
		if !exists(f.lib(name)) {
			t.Errorf("the prune removed %s", name)
		}
	}
}

// TestAFetchPrunesOnlyAfterACompleteInstall: a fetch that fails, or whose release publishes a file for
// this platform the plugin directory does not name, leaves libexec/'s other files alone.
func TestAFetchPrunesOnlyAfterACompleteInstall(t *testing.T) {
	t.Run("a digest is wrong", func(t *testing.T) {
		f := newFetchFixture(t, []string{"alpha", "beta"}, map[string]bool{"beta": true}, nil)
		mustWrite(t, f.lib(orphan), "x")
		if _, _, code := f.run(t, "", "fetch"); code == 0 {
			t.Fatal("the fetch passed a wrong digest")
		}
		if got := f.binEntries(t); len(got) != 1 || got[0] != orphan {
			t.Errorf("libexec/ holds %v, want the orphan alone", got)
		}
	})
	for name, unnamed := range map[string]string{
		"a command it does not name": "tools/cmd/beta",
		"a helper it does not name":  "native/fake-helper",
	} {
		t.Run(name, func(t *testing.T) {
			f := pruneFixture(t)
			mustWrite(t, f.lib(orphan), "x")
			if err := os.RemoveAll(filepath.Join(f.root, filepath.FromSlash(unnamed))); err != nil {
				t.Fatal(err)
			}
			mustWrite(t, f.lib(filepath.Base(unnamed)), "the earlier release's")
			out, _, code := f.run(t, "", "fetch")
			if code != 0 || !strings.Contains(out, "the release publishes "+AssetName(filepath.Base(unnamed), runtime.GOOS, runtime.GOARCH)) {
				t.Errorf("exit %d, %q; want an install and a refusal to prune naming what the release publishes", code, out)
			}
			if !exists(f.lib(orphan)) || !exists(f.lib(filepath.Base(unnamed))) {
				t.Errorf("a plugin directory that is not whole was pruned to %v", f.binEntries(t))
			}
		})
	}
	t.Run("an asset it does not name", func(t *testing.T) {
		f := pruneFixture(t)
		mustWrite(t, filepath.Join(f.root, "native", "fake-helper", "ASSETS"), "")
		mustWrite(t, f.lib("model.bin"), "the earlier release's")
		out, _, code := f.run(t, "", "fetch")
		if code != 0 || !strings.Contains(out, "the release publishes model.bin") || !exists(f.lib("model.bin")) {
			t.Errorf("exit %d, %q, libexec/ %v; want model.bin kept", code, out, f.binEntries(t))
		}
	})
}

// TestAFileThatCannotBeRemovedDoesNotFailTheInstall: the install is stamped, the exit is 0, the file
// is named, and no failure is recorded.
func TestAFileThatCannotBeRemovedDoesNotFailTheInstall(t *testing.T) {
	f := pruneFixture(t)
	mustWrite(t, f.lib(orphan), "x")
	out, _, code := f.run(t, toolPath(t, nil, map[string]string{"rm": `for a; do case "$a" in *` + orphan + `) exit 1 ;; esac; done; exec /bin/rm "$@"`}), "fetch")
	if code != 0 || !strings.Contains(out, "could not remove "+f.lib(orphan)) {
		t.Errorf("exit %d, %q; want exit 0 naming the file left", code, out)
	}
	if got, err := os.ReadFile(f.state("installed")); err != nil || strings.TrimSpace(string(got)) != "fixture--v"+fixtureVersion {
		t.Errorf("the stamp reads %q (%v)", got, err)
	}
	if _, err := os.Stat(f.state("failed")); err == nil {
		t.Error("a file left behind was recorded as a failed fetch")
	}
	for _, n := range pruneInstalled {
		if !exists(f.lib(n)) {
			t.Errorf("%s is not installed", n)
		}
	}
}

// TestADevelopmentCheckoutIsNeverPruned: a developer's own files stay, by the script and by the
// doctor, in a checkout stamped as a complete install.
func TestADevelopmentCheckoutIsNeverPruned(t *testing.T) {
	isolateDropIn(t)
	base := t.TempDir()
	f := pruneFixtureAt(t, filepath.Join(base, "plugins", "fixture"))
	f.complete(t)
	mustWrite(t, filepath.Join(base, ".claude-plugin", "marketplace.json"), "{}\n")
	mustWrite(t, filepath.Join(base, "scripts", "go.mod"), "module scripts\n")
	for _, args := range [][]string{{"prune"}, {"fetch"}} {
		if out, errOut, code := f.run(t, "", args...); code != 0 || out != "" || !strings.Contains(errOut, "source tree") {
			t.Errorf("%v in a checkout: exit %d, stdout %q, stderr %q", args, code, out, errOut)
		}
	}
	if said := strings.Join(pruneLibexec(f.root), "\n"); !strings.Contains(said, "removing nothing from a source tree") {
		t.Errorf("the doctor over a checkout said %q", said)
	}
	if !exists(f.lib(orphan)) {
		t.Fatal("a developer's file was removed")
	}
}

// TestTheDoctorPrunesTheSuitesPluginsAlone: in a flat plugins directory, -fix prunes its own plugin
// and the suite's siblings, and neither another publisher's plugin, one reached through a symlink,
// nor one whose fetch-bin.sh has no prune.
func TestTheDoctorPrunesTheSuitesPluginsAlone(t *testing.T) {
	isolateDropIn(t)
	suiteMarketplace(t, marketplaceName, "fixture", "sibling", "older", "linked", "source-only")
	plugins := filepath.Join(t.TempDir(), "plugins")
	at := func(dir, name string) fetchFixture {
		f := pruneFixtureAt(t, dir)
		f.complete(t)
		if name != "fixture" {
			// The stamp and the manifest name the plugin the doctor reads there.
			mustWrite(t, filepath.Join(dir, ".claude-plugin", "plugin.json"), "{\n  \"name\": \""+name+"\",\n  \"version\": \""+fixtureVersion+"\"\n}\n")
			f.stamp(t, name+"--v"+fixtureVersion)
		}
		return f
	}
	own := at(filepath.Join(plugins, "fixture"), "fixture")
	sibling := at(filepath.Join(plugins, "sibling"), "sibling")
	foreign := at(filepath.Join(plugins, "foreign"), "foreign")
	older := at(filepath.Join(plugins, "older"), "older")
	mustWrite(t, filepath.Join(older.root, "hooks", "fetch-bin.sh"), "echo usage >&2\nexit 2\n")
	linked := at(filepath.Join(t.TempDir(), "linked"), "linked")
	if err := os.Symlink(linked.root, filepath.Join(plugins, "linked")); err != nil {
		t.Fatal(err)
	}
	mustWrite(t, filepath.Join(plugins, "source-only", ".claude-plugin", "plugin.json"), `{"name":"source-only","version":"1.0.0"}`)
	mustWrite(t, filepath.Join(plugins, "source-only", "libexec", orphan), "x")

	said := strings.Join(pruneLibexec(own.root), "\n")
	for _, f := range []fetchFixture{own, sibling} {
		if exists(f.lib(orphan)) || !strings.Contains(said, "removed "+f.lib(orphan)) {
			t.Errorf("%s was not pruned, or not said:\n%s", f.root, said)
		}
	}
	for _, f := range []fetchFixture{foreign, older, linked, {root: filepath.Join(plugins, "source-only")}} {
		if !exists(f.lib(orphan)) {
			t.Errorf("%s was pruned:\n%s", f.root, said)
		}
	}
	if strings.Contains(said, "foreign") || strings.Contains(said, "source-only") {
		t.Errorf("the report speaks of a plugin that is not the doctor's to prune:\n%s", said)
	}
	for _, want := range []string{older.lib("") + ": removed nothing — this release's fetch-bin.sh has no prune", filepath.Join(plugins, "linked", "libexec") + ": removed nothing — "} {
		if !strings.Contains(said, strings.Replace(want, "/:", ":", 1)) {
			t.Errorf("the report lacks %q:\n%s", want, said)
		}
	}

	// Without the suite's manifest a sibling's owner is not known, so only the doctor's own is pruned.
	t.Setenv("SC_MARKETPLACE_REPO", t.TempDir())
	mustWrite(t, sibling.lib(orphan), "x")
	mustWrite(t, own.lib(orphan), "x")
	said = strings.Join(pruneLibexec(own.root), "\n")
	if exists(own.lib(orphan)) || !exists(sibling.lib(orphan)) || !strings.Contains(said, "whether it is this suite's plugin is not measured") {
		t.Errorf("own orphan left %v, sibling's left %v:\n%s", exists(own.lib(orphan)), exists(sibling.lib(orphan)), said)
	}
}

// TestRunPrunesOnFixAlone: sc-doctor removes nothing without -fix, and with it prints each removal.
func TestRunPrunesOnFixAlone(t *testing.T) {
	stubBoxWarnings(t)
	isolateDropIn(t)
	f := pruneFixtureAt(t, filepath.Join(t.TempDir(), "plugins", "fixture"))
	mustWrite(t, filepath.Join(f.root, "requirements.json"), `{"tools":[]}`)
	f.complete(t)
	noFix := func([]binStatus) []string { return nil }
	var out bytes.Buffer
	run([]string{"-root", f.root}, &out, "", noExecutable, noFix)
	if !exists(f.lib(orphan)) || strings.Contains(out.String(), "removed") {
		t.Fatalf("a run without -fix removed something:\n%s", out.String())
	}
	out.Reset()
	run([]string{"-root", f.root, "-fix"}, &out, "", noExecutable, noFix)
	if exists(f.lib(orphan)) || !strings.Contains(out.String(), "removed "+f.lib(orphan)) {
		t.Fatalf("-fix did not remove the orphan and say so:\n%s", out.String())
	}
}
