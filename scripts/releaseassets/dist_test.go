package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

var linuxAMD64 = Target{Pair: "linux/amd64", Name: "linux-amd64", OS: "linux", Arch: "amd64"}
var windowsARM64 = Target{Pair: "windows/arm64", Name: "windows-arm64", OS: "windows", Arch: "arm64", Ext: ".exe"}

// fixturePlugin lays out a plugin with the named commands and helpers, and returns its directory.
func fixturePlugin(t *testing.T, cmds []string, helpers map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for _, c := range cmds {
		if err := os.MkdirAll(filepath.Join(dir, "tools", "cmd", c), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for h, assets := range helpers {
		if err := os.MkdirAll(filepath.Join(dir, "native", h), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(dir, "native", h, "ASSETS"), []byte(assets), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func staticDist(t *testing.T, names ...string) string {
	t.Helper()
	dir := t.TempDir()
	for _, n := range names {
		makeStaticELF(t, filepath.Join(dir, n))
	}
	return dir
}

// TestADynamicELFIsRefused builds what a plain host build of feov-record is (audit round 1): a Go
// program importing net with cgo on, linked against the host's libc, and puts it in a dist.
func TestADynamicELFIsRefused(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skipf("SKIPPED, NOT PASSED: the dynamic program is a host ELF, and this host is %s", runtime.GOOS)
	}
	cc := os.Getenv("CC")
	if cc == "" {
		cc = "cc"
	}
	if _, err := exec.LookPath(cc); err != nil {
		if os.Getenv("GITHUB_ACTIONS") != "" {
			t.Fatalf("no C compiler (%s) on this runner, so a dynamic ELF cannot be built: %v", cc, err)
		}
		t.Skipf("SKIPPED, NOT PASSED: no C compiler (%s): %v", cc, err)
	}
	src := t.TempDir()
	prog := "package main\n\nimport (\n\t\"fmt\"\n\t\"net\"\n)\n\nfunc main() { fmt.Println(net.LookupHost(\"localhost\")) }\n"
	if err := os.WriteFile(filepath.Join(src, "main.go"), []byte(prog), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "go.mod"), []byte("module dyn\n\ngo 1.27\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	dist := t.TempDir()
	out := filepath.Join(dist, "feov-record_linux_amd64")
	build := exec.Command("go", "build", "-o", out, ".")
	build.Dir = src
	build.Env = append(os.Environ(), "CGO_ENABLED=1", "GOOS=linux", "GOARCH="+runtime.GOARCH, "GOFLAGS=")
	if b, err := build.CombinedOutput(); err != nil {
		t.Fatalf("building the cgo program: %v\n%s", err, b)
	}
	plugin := fixturePlugin(t, []string{"feov-record"}, nil)
	target := Target{OS: "linux", Arch: runtime.GOARCH}
	if runtime.GOARCH != "amd64" {
		renamed := filepath.Join(dist, "feov-record_linux_"+runtime.GOARCH)
		if err := os.Rename(out, renamed); err != nil {
			t.Fatal(err)
		}
		out = renamed
	}
	err := CheckDist(dist, plugin, []Target{target}, &bytes.Buffer{})
	if err == nil {
		t.Fatal("CheckDist passed a cgo build importing net, a dynamically linked ELF")
	}
	if !strings.Contains(err.Error(), "not statically linked") || !strings.Contains(err.Error(), out) {
		t.Fatalf("the refusal does not name the dynamic asset as not statically linked: %v", err)
	}
}

// TestEveryExecutableIsProven: three Go assets and one helper. Each kind's dynamic member is
// refused on its own, so a check that skips staticproof for either kind fails here.
func TestEveryExecutableIsProven(t *testing.T) {
	plugin := fixturePlugin(t, []string{"feov-record", "feov-hook", "feov-migrate"}, map[string]string{"feov-ocr": ""})
	all := []string{"feov-record_linux_amd64", "feov-hook_linux_amd64", "feov-migrate_linux_amd64", "feov-ocr_linux_amd64"}

	var out bytes.Buffer
	if err := CheckDist(staticDist(t, all...), plugin, []Target{linuxAMD64}, &out); err != nil {
		t.Fatalf("CheckDist refused an all-static dist: %v", err)
	}
	for _, n := range all {
		if !strings.Contains(out.String(), "proven static: "+n+" ") {
			t.Errorf("%s was not proven static:\n%s", n, out.String())
		}
	}
	for _, dynamic := range []string{"feov-migrate_linux_amd64", "feov-ocr_linux_amd64"} {
		t.Run(dynamic, func(t *testing.T) {
			dist := staticDist(t, all...)
			makeDynamicELF(t, filepath.Join(dist, dynamic))
			err := CheckDist(dist, plugin, []Target{linuxAMD64}, &bytes.Buffer{})
			if err == nil || !strings.Contains(err.Error(), dynamic) {
				t.Fatalf("a dynamic %s passed the check: %v", dynamic, err)
			}
		})
	}
}

func TestAFEOVDistMissingOneHelperIsRefused(t *testing.T) {
	plugin := fixturePlugin(t, []string{"feov-record"}, map[string]string{"feov-ocr": ""})
	dist := staticDist(t, "feov-record_linux_amd64", "feov-record_windows_arm64.exe", "feov-ocr_linux_amd64")
	err := CheckDist(dist, plugin, []Target{linuxAMD64, windowsARM64}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "feov-ocr_windows_arm64.exe") {
		t.Fatalf("a dist missing feov-ocr_windows_arm64.exe was not refused naming it: %v", err)
	}
}

// TestAnUnsuffixedHelperIsRefused: native-build's artifacts merge into the release dist, so a
// stray file in one would be published. The dist holds exactly the release's names.
func TestAnUnsuffixedHelperIsRefused(t *testing.T) {
	plugin := fixturePlugin(t, []string{"feov-record"}, map[string]string{"feov-ocr": ""})
	dist := staticDist(t, "feov-record_linux_amd64", "feov-ocr_linux_amd64", "feov-ocr")
	err := CheckDist(dist, plugin, []Target{linuxAMD64}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "unexpected [feov-ocr]") {
		t.Fatalf("a dist holding an unsuffixed feov-ocr was not refused naming it: %v", err)
	}
}

func TestADistWithoutHelpersNeedsNone(t *testing.T) {
	plugin := fixturePlugin(t, []string{"gray-area"}, nil)
	dist := staticDist(t, "gray-area_linux_amd64", "gray-area_windows_arm64.exe", "SHA256SUMS")
	if err := CheckDist(dist, plugin, []Target{linuxAMD64, windowsARM64}, &bytes.Buffer{}); err != nil {
		t.Fatalf("CheckDist demanded something of a plugin with no helpers: %v", err)
	}
}

// TestAnAssetIsExpectedOnceUnderItsName: a file an ASSETS line names is in the dist under that name,
// once however many pairs are published, and a dist without it is refused.
func TestAnAssetIsExpectedOnceUnderItsName(t *testing.T) {
	plugin := fixturePlugin(t, []string{"feov-record"}, map[string]string{"feov-embed": "model.bin\n"})
	want, err := ExpectedDist(plugin, []Target{linuxAMD64, windowsARM64})
	if err != nil {
		t.Fatal(err)
	}
	if a, ok := want["model.bin"]; !ok || a != "" || len(want) != 5 {
		t.Errorf("ExpectedDist = %v; want the four executables and model.bin as a non-executable", want)
	}
	dist := staticDist(t, "feov-record_linux_amd64", "feov-record_windows_arm64.exe", "feov-embed_linux_amd64", "feov-embed_windows_arm64.exe")
	err = CheckDist(dist, plugin, []Target{linuxAMD64, windowsARM64}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "missing [model.bin]") {
		t.Fatalf("a dist missing an ASSETS file was not refused naming it: %v", err)
	}
}

// TestAnAssetsLineIsOneFileName: blank lines, comments and CRLF aside, a line that is not one file
// name is refused naming it, by both readers of the release's assets. nativesrc, fetch-bin.sh and
// sc-doctor refuse the same lines.
func TestAnAssetsLineIsOneFileName(t *testing.T) {
	for _, line := range []string{"model.bin amd64=model.bin", "model.bin other.bin", "sub/model.bin", `sub\model.bin`, "..", "."} {
		plugin := fixturePlugin(t, []string{"feov-record"}, map[string]string{"feov-embed": "# the model\r\n\r\n" + line + "\r\n"})
		path := filepath.Join(plugin, "native", "feov-embed", "ASSETS")
		_, distErr := ExpectedDist(plugin, []Target{linuxAMD64})
		_, pinErr := AssetPins(plugin)
		for what, err := range map[string]error{"ExpectedDist": distErr, "AssetPins": pinErr} {
			if err == nil || !strings.Contains(err.Error(), path+":3:") || !strings.Contains(err.Error(), "not one file name") {
				t.Errorf("%s over %q = %v; want a refusal naming %s:3", what, line, err, path)
			}
		}
	}
}

func TestPluginFromRef(t *testing.T) {
	if p, err := PluginFromRef("refs/tags/frank-exchange-of-views--v1.2.3"); err != nil || p != "frank-exchange-of-views" {
		t.Errorf("got %q, %v", p, err)
	}
	for _, bad := range []string{"refs/heads/main", "refs/tags/v1.2.3", "refs/tags/--v1", "refs/tags/gray-area--v"} {
		if _, err := PluginFromRef(bad); err == nil {
			t.Errorf("%s names a plugin release", bad)
		}
	}
}

// TestEveryAssetMatchesItsPin: a file an ASSETS line names is held to its sha256 in the helper's
// PINS.txt, never staticproofed; bytes no pin names are refused naming the file, and a file with no
// pin is refused.
func TestEveryAssetMatchesItsPin(t *testing.T) {
	plugin := fixturePlugin(t, []string{"feov-record"}, map[string]string{"feov-embed": "model.bin\nvocab.txt\n"})
	assets := map[string]string{"model.bin": "the model", "vocab.txt": "the vocabulary"}
	pin := func(name string) string {
		return fmt.Sprintf("%x %s https://example.invalid/%s\r\n", sha256.Sum256([]byte(assets[name])), name, name)
	}
	comment := "# <sha256> <file> <url>\r\n"
	pinsPath := filepath.Join(plugin, "native", "feov-embed", "PINS.txt")
	if err := os.WriteFile(pinsPath, []byte(comment+pin("model.bin")+pin("vocab.txt")), 0o644); err != nil {
		t.Fatal(err)
	}
	dist := staticDist(t, "feov-record_linux_amd64", "feov-record_windows_arm64.exe", "feov-embed_linux_amd64", "feov-embed_windows_arm64.exe")
	for name, body := range assets {
		if err := os.WriteFile(filepath.Join(dist, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	targets := []Target{linuxAMD64, windowsARM64}
	if err := CheckDist(dist, plugin, targets, &bytes.Buffer{}); err != nil {
		t.Fatalf("CheckDist refused assets matching their pins: %v", err)
	}
	if err := os.WriteFile(filepath.Join(dist, "vocab.txt"), []byte("other bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckDist(dist, plugin, targets, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "vocab.txt") {
		t.Fatalf("an asset whose bytes no pin names was not refused naming it: %v", err)
	}
	if err := os.WriteFile(pinsPath, []byte(comment+pin("model.bin")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckDist(dist, plugin, targets, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "want exactly one") {
		t.Fatalf("an asset with no pin was not refused: %v", err)
	}
}

// TestTheReleaseExpectsTheRealModel: on the checkout's own native/ tree, a FEOV dist expects
// gte-small.int8.tflite for every published target, one file for every arch, held to the sha256 of
// its record in native/feov-embed/PINS.txt, and nothing else that is not an executable.
func TestTheReleaseExpectsTheRealModel(t *testing.T) {
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	plugin := filepath.Join(root, "plugins", "frank-exchange-of-views")
	pairs, err := ReadReleasePairs(filepath.Join(root, ".github", "workflows", "hooks.yml"))
	if err != nil {
		t.Fatal(err)
	}
	targets, err := ParseTargets(pairs)
	if err != nil {
		t.Fatal(err)
	}
	if len(targets) != 5 {
		t.Fatalf("the release publishes %d targets, want the five", len(targets))
	}
	want, err := ExpectedDist(plugin, targets)
	if err != nil {
		t.Fatal(err)
	}
	var assets []string
	for name, artifact := range want {
		if artifact == "" {
			assets = append(assets, name)
		}
	}
	if len(assets) != 1 || assets[0] != "gte-small.int8.tflite" {
		t.Errorf("a FEOV dist expects the non-executables %v, want exactly gte-small.int8.tflite", assets)
	}
	pins, err := AssetPins(plugin)
	if err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(plugin, "native", "feov-embed", "PINS.txt"))
	if err != nil {
		t.Fatal(err)
	}
	var sha string
	for _, line := range strings.Split(string(b), "\n") {
		if f := strings.Fields(line); len(f) == 3 && f[1] == "gte-small.int8.tflite" {
			sha = f[0]
		}
	}
	if len(pins) != 1 || sha == "" || pins["gte-small.int8.tflite"] != sha {
		t.Errorf("the release holds its assets to %v, want gte-small.int8.tflite to PINS.txt's %q", pins, sha)
	}
}

// TestAssetPinsSkipsTheSources: a helper's PINS.txt holds downloads and git source records;
// AssetPins reads the downloads, skips the sources, and refuses a line of neither shape naming it.
func TestAssetPinsSkipsTheSources(t *testing.T) {
	plugin := fixturePlugin(t, []string{"feov-record"}, map[string]string{
		"feov-embed": "gte-small.int8.tflite\n",
	})
	sha := fmt.Sprintf("%x", sha256.Sum256([]byte("model")))
	source := "git  " + strings.Repeat("5", 40) + "  engine  https://example.invalid/engine\n"
	pinsPath := filepath.Join(plugin, "native", "feov-embed", "PINS.txt")
	body := source + sha + "  gte-small.int8.tflite  https://example.invalid/model\n"
	if err := os.WriteFile(pinsPath, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	pins, err := AssetPins(plugin)
	if err != nil || len(pins) != 1 || pins["gte-small.int8.tflite"] != sha {
		t.Fatalf("AssetPins read %v, %v; want the one model pin", pins, err)
	}
	for _, bad := range []string{"git  " + strings.Repeat("5", 40) + "  engine\n", sha + "  a  b  c\n"} {
		if err := os.WriteFile(pinsPath, []byte(body+bad), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := AssetPins(plugin); err == nil || !strings.Contains(err.Error(), pinsPath+":3:") {
			t.Errorf("a PINS.txt ending %q reads %v, want a refusal naming line 3", bad, err)
		}
	}
}
