package main

import (
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/nativehelpertest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/nativesrc"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/repotree"
)

// build lays out a directory as native/build.sh writes a helper for this host: the fake under its
// release name, its handshake reporting digest and assets, and each ASSETS export for GOARCH
// unless noExports.
func build(t *testing.T, helper, digest string, assets []string, noExports bool) string {
	t.Helper()
	dir := t.TempDir()
	nativehelpertest.Install(t, dir, helper+"_"+runtime.GOOS+"_"+runtime.GOARCH, nativehelpertest.Spec{Digest: digest, Assets: assets})
	if noExports {
		return dir
	}
	native, err := repotree.Plugin("native")
	if err != nil {
		t.Fatal(err)
	}
	as, err := nativesrc.Assets(native, helper)
	if err != nil {
		t.Fatal(err)
	}
	for _, a := range as {
		writeFile(t, filepath.Join(dir, a.Export[runtime.GOARCH]), "model\n")
	}
	return dir
}

// TestVerifyRunsTheHandshake: -verify accepts a build whose handshake reports the digest -print
// prints and whose asset is the pinned one, and refuses one built for another digest (a cache entry
// copied under another key), one whose asset is not the pin, and one missing its export.
func TestVerifyRunsTheHandshake(t *testing.T) {
	// -verify points the client at its own staging directory; this restores the variable after.
	t.Setenv(nativehelper.EnvDir, "none")
	ocr, embed := nativehelper.HelperDigest("feov-ocr"), nativehelper.HelperDigest("feov-embed")
	embedAssets := nativehelper.HelperAssets("feov-embed")
	if len(embedAssets) == 0 {
		t.Skipf("SKIPPED, NOT PASSED: feov-embed pins no asset for %s", runtime.GOARCH)
	}
	verify := func(helper, dir string) error { return run([]string{"-verify", helper, "-dir", dir}) }

	if err := verify("feov-ocr", build(t, "feov-ocr", ocr, nil, false)); err != nil {
		t.Errorf("-verify refuses a feov-ocr built for %s: %v", ocr, err)
	}
	if err := verify("feov-embed", build(t, "feov-embed", embed, embedAssets, false)); err != nil {
		t.Errorf("-verify refuses a feov-embed built for %s: %v", embed, err)
	}
	other := strings.Repeat("e", 64)
	for name, c := range map[string]struct {
		helper, dir, want string
	}{
		"feov-ocr built for another digest":   {"feov-ocr", build(t, "feov-ocr", other, nil, false), "helper-digest-mismatch"},
		"feov-embed built for another digest": {"feov-embed", build(t, "feov-embed", other, embedAssets, false), "source digest " + other},
		"feov-embed loading another model":    {"feov-embed", build(t, "feov-embed", embed, []string{other}, false), "gte-small.int8.tflite has sha256 " + other + ", and the client pins " + embedAssets[0]},
		"feov-embed without its model":        {"feov-embed", build(t, "feov-embed", embed, embedAssets, true), "gte-small.int8.tflite"},
		"a directory holding no build":        {"feov-ocr", t.TempDir(), "feov-ocr_" + runtime.GOOS},
	} {
		if err := verify(c.helper, c.dir); err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: -verify returned %v, want a refusal naming %q", name, err, c.want)
		}
	}
	if err := run([]string{"-verify", "feov-ocr"}); err == nil || !strings.Contains(err.Error(), "-dir") {
		t.Errorf("-verify without -dir returned %v, want a refusal naming -dir", err)
	}
}

// TestVerifyRefusesATreeThisBinaryWasNotBuiltFrom: the key is the digest -native renders, and the
// handshake checks the pins compiled into nativedigest; when the two disagree no build satisfies
// both, and -verify refuses before running one.
func TestVerifyRefusesATreeThisBinaryWasNotBuiltFrom(t *testing.T) {
	t.Setenv(nativehelper.EnvDir, "none")
	native := filepath.Join(t.TempDir(), "native")
	writeFile(t, filepath.Join(native, "PINS.txt"), "")
	writeFile(t, filepath.Join(native, "build.sh"), "#!/bin/sh\n")
	writeFile(t, filepath.Join(native, "pins.sh"), "")
	writeFile(t, filepath.Join(native, "frame", "frame.cpp"), "// codec\n")
	writeFile(t, filepath.Join(native, "feov-ocr", "ASSETS"), "")
	writeFile(t, filepath.Join(native, "feov-ocr", "main.cpp"), "int main() {}\n")
	dir := build(t, "feov-ocr", nativehelper.HelperDigest("feov-ocr"), nil, true)
	err := run([]string{"-verify", "feov-ocr", "-dir", dir, "-native", native})
	if err == nil || !strings.Contains(err.Error(), "built from other sources") {
		t.Errorf("-verify against another tree returned %v, want a refusal", err)
	}
}
