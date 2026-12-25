package nativesrc

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/repotree"
)

const (
	shaA = "1111111111111111111111111111111111111111111111111111111111111111"
	shaB = "2222222222222222222222222222222222222222222222222222222222222222"
	shaC = "3333333333333333333333333333333333333333333333333333333333333333"
	shaD = "4444444444444444444444444444444444444444444444444444444444444444"

	commitE = "5555555555555555555555555555555555555555"
)

// fixture is a copy of the checkout's native/ with two fixture helpers and the toolchain pins
// added: feov-ocr with its engine pins, feov-embed with a model.
func fixture(t *testing.T) string {
	t.Helper()
	src, err := repotree.Plugin("native")
	if err != nil {
		t.Fatal(err)
	}
	dst := filepath.Join(t.TempDir(), "native")
	err = filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		if d.IsDir() {
			return os.MkdirAll(filepath.Join(dst, rel), 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(filepath.Join(dst, rel), b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"PINS.txt":            "# toolchain\n" + shaA + "  zig-0.17.0.tar.xz  https://example.invalid/zig\n",
		"build.sh":            "#!/bin/sh\n",
		"pins.sh":             "# shellcheck shell=bash\n",
		"feov-ocr/ASSETS":     "",
		"feov-ocr/main.cpp":   "int main() { return 0; }\n",
		"feov-ocr/PINS.txt":   shaB + "  tesseract-5.5.3.tar.gz  https://example.invalid/t\n" + shaC + "  leptonica-1.87.0.tar.gz  https://example.invalid/l\n" + shaD + "  eng.traineddata  https://example.invalid/e\n",
		"feov-embed/ASSETS":   "model.bin\n",
		"feov-embed/main.cpp": "int main() { return 1; }\n",
		"feov-embed/PINS.txt": shaB + "  model.bin  https://example.invalid/m\n" + "git  " + commitE + "  engine  https://example.invalid/e\n",
	}
	for rel, body := range files {
		write(t, dst, rel, body)
	}
	return dst
}

func write(t *testing.T, native, rel, body string) {
	t.Helper()
	p := filepath.Join(native, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func appendLine(t *testing.T, native, rel, line string) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(native, filepath.FromSlash(rel)))
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	write(t, native, rel, string(b)+line+"\n")
}

func digests(t *testing.T, native string) (ocr, embed string) {
	t.Helper()
	var err error
	if ocr, err = Digest(native, "feov-ocr"); err != nil {
		t.Fatal(err)
	}
	if embed, err = Digest(native, "feov-embed"); err != nil {
		t.Fatal(err)
	}
	return ocr, embed
}

func TestTheHelpersAreTheDirectoriesWithAnASSETSFile(t *testing.T) {
	native := fixture(t)
	got, err := Helpers(native)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Join(got, ",") != "feov-embed,feov-ocr" {
		t.Errorf("helpers = %v; frame/ holds no ASSETS and is not one", got)
	}
}

func TestADigestCoversOnlyItsHelpersInputs(t *testing.T) {
	native := fixture(t)
	ocr0, embed0 := digests(t, native)

	appendLine(t, native, "feov-embed/PINS.txt", "# a pin bump")
	ocr1, embed1 := digests(t, native)
	if embed1 == embed0 {
		t.Errorf("a change to feov-embed/PINS.txt left feov-embed's digest")
	}
	if ocr1 != ocr0 {
		t.Errorf("a change to feov-embed/PINS.txt moved feov-ocr's digest")
	}

	for _, rel := range []string{"PINS.txt", "frame/frame.cpp", "build.sh", "pins.sh"} {
		before, beforeE := digests(t, native)
		appendLine(t, native, rel, "# shared input")
		after, afterE := digests(t, native)
		if after == before || afterE == beforeE {
			t.Errorf("a change to native/%s did not move both digests", rel)
		}
	}

	write(t, native, "README", "not an input")
	before, beforeE := digests(t, native)
	appendLine(t, native, "README", "still not")
	if after, afterE := digests(t, native); after != before || afterE != beforeE {
		t.Errorf("a file outside every helper's inputs moved a digest")
	}
}

func TestNativeDigestFoldsCRLF(t *testing.T) {
	native := fixture(t)
	lf, _ := digests(t, native)
	inputs, err := Inputs(native, "feov-ocr")
	if err != nil {
		t.Fatal(err)
	}
	crlf := 0
	for _, rel := range inputs {
		p := filepath.Join(native, filepath.FromSlash(rel))
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		s := strings.ReplaceAll(strings.ReplaceAll(string(b), "\r\n", "\n"), "\n", "\r\n")
		crlf += strings.Count(s, "\r\n")
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if crlf == 0 {
		t.Fatal("the fixture has no line to convert")
	}
	if got, _ := digests(t, native); got != lf {
		t.Errorf("a CRLF checkout digests to %s, an LF one to %s", got, lf)
	}
	appendLine(t, native, "frame/frame.h", "// a real change")
	if got, _ := digests(t, native); got == lf {
		t.Errorf("a content change is folded away with the line endings")
	}
}

// TestAHelperNeedsItsSharedInputs: native/build.sh, native/pins.sh and native/PINS.txt are inputs
// of every helper, and no helper digests without any of them.
func TestAHelperNeedsItsSharedInputs(t *testing.T) {
	for _, shared := range []string{"PINS.txt", "build.sh", "pins.sh"} {
		t.Run(shared, func(t *testing.T) {
			native := fixture(t)
			if err := os.Remove(filepath.Join(native, shared)); err != nil {
				t.Fatal(err)
			}
			if _, err := Digest(native, "feov-ocr"); err == nil || !strings.Contains(err.Error(), shared) {
				t.Errorf("a helper digests without native/%s: %v", shared, err)
			}
		})
	}
}

// TestAnAssetsLineIsOnePinnedFile: each ASSETS line is one file name, read with its sha256 from the
// helper's PINS.txt; blank lines, comments and CRLF aside, a line of any other shape, or a file with
// no pin, is refused naming the line or the file. fetch-bin.sh, sc-doctor and releaseassets refuse
// the same lines.
func TestAnAssetsLineIsOnePinnedFile(t *testing.T) {
	native := fixture(t)
	want := []Asset{{File: "model.bin", SHA256: shaB}}
	for _, body := range []string{"model.bin\n", "model.bin", "model.bin\r\n", "\n# the model\n  model.bin\n"} {
		write(t, native, "feov-embed/ASSETS", body)
		if a, err := Assets(native, "feov-embed"); err != nil || !slices.Equal(a, want) {
			t.Errorf("%q reads %+v, %v; want %+v", body, a, err, want)
		}
	}
	if a, err := Assets(native, "feov-ocr"); err != nil || len(a) != 0 {
		t.Errorf("an empty ASSETS file reads %+v, %v", a, err)
	}
	path := filepath.Join(native, "feov-embed", "ASSETS")
	for _, line := range []string{"model.bin amd64=model.bin", "model.bin other.bin", "sub/model.bin", `sub\model.bin`, "..", "."} {
		write(t, native, "feov-embed/ASSETS", "\n"+line+"\n")
		if a, err := Assets(native, "feov-embed"); err == nil || !strings.Contains(err.Error(), path+":2:") || !strings.Contains(err.Error(), "not one file name") {
			t.Errorf("%q reads %+v, %v; want a refusal naming %s:2", line, a, err, path)
		}
	}
	write(t, native, "feov-embed/ASSETS", "missing.bin\n")
	if _, err := Assets(native, "feov-embed"); err == nil || !strings.Contains(err.Error(), "missing.bin") {
		t.Errorf("an unpinned asset reads as %v, want an error naming it", err)
	}
}

// TestEnginePinsReadTheOCRPins: EnginePins reads the one tesseract, leptonica and eng.traineddata
// record each, and refuses none or two. devcmd/nativedigest's TestAnEnginePinBumpReachesTheGeneratedFile
// carries a bump through the command build.sh runs.
func TestEnginePinsReadTheOCRPins(t *testing.T) {
	native := fixture(t)
	pins := filepath.Join(native, "feov-ocr", "PINS.txt")
	e, err := EnginePins(pins)
	if err != nil {
		t.Fatal(err)
	}
	if e != (Engine{Tesseract: "5.5.3", Leptonica: "1.87.0", EngTraineddata: shaD}) {
		t.Fatalf("engine pins = %+v", e)
	}
	b, _ := os.ReadFile(pins)
	write(t, native, "feov-ocr/PINS.txt", strings.Replace(string(b), "tesseract-5.5.3", "tesseract-5.5.4", 1))
	if e, err := EnginePins(pins); err != nil || e.Tesseract != "5.5.4" {
		t.Errorf("a renamed tesseract record reads %+v, %v; want 5.5.4", e, err)
	}
	write(t, native, "feov-ocr/PINS.txt", strings.Replace(string(b), "tesseract-5.5.3.tar.gz", "something.tar.gz", 1))
	if _, err := EnginePins(pins); err == nil || !strings.Contains(err.Error(), pins) {
		t.Errorf("no tesseract record reads %v, want an error naming %s", err, pins)
	}
	appendLine(t, native, "feov-ocr/PINS.txt", shaA+"  tesseract-5.5.3.tar.gz  https://example.invalid/t")
	appendLine(t, native, "feov-ocr/PINS.txt", shaA+"  tesseract-5.5.4.tar.gz  https://example.invalid/t")
	if _, err := EnginePins(pins); err == nil || !strings.Contains(err.Error(), "2 records") {
		t.Errorf("two tesseract records read %v, want an error", err)
	}
}

// TestAPinsRecordIsOneOfTwoKinds: a PINS.txt line is a download, <sha256> <file> <url>, or a
// source, git <commit> <name> <url>. The download readers skip the git records, and a line of
// neither shape, or a git record whose commit is not 40 lowercase hex, is refused naming its line.
func TestAPinsRecordIsOneOfTwoKinds(t *testing.T) {
	native := fixture(t)
	path := filepath.Join(native, "feov-embed", "PINS.txt")
	gits, err := GitPins(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(gits) != 1 || gits[0] != (Git{Commit: commitE, Name: "engine", URL: "https://example.invalid/e"}) {
		t.Errorf("the git records read %+v", gits)
	}
	if a, err := Assets(native, "feov-embed"); err != nil || len(a) != 1 {
		t.Errorf("a PINS.txt holding a git record reads assets %+v, %v", a, err)
	}
	b, _ := os.ReadFile(path)
	for _, tc := range []struct{ name, line, says string }{
		{"a git record of three fields", "git  " + commitE + "  engine", "got 3 fields"},
		{"a download of four fields", shaA + "  a.tar.gz  https://example.invalid/a  extra", "got 4 fields"},
		{"a short commit", "git  5555  engine  https://example.invalid/e", "not 40 lowercase hex"},
		{"an upper-case commit", "git  " + strings.ToUpper(commitE[:39]) + "A  engine  https://example.invalid/e", "not 40 lowercase hex"},
	} {
		write(t, native, "feov-embed/PINS.txt", string(b)+tc.line+"\n")
		want := path + ":" + fmt.Sprint(strings.Count(string(b), "\n")+1)
		for _, read := range []func() error{
			func() error { _, err := GitPins(path); return err },
			func() error { _, err := Assets(native, "feov-embed"); return err },
		} {
			if err := read(); err == nil || !strings.Contains(err.Error(), tc.says) || !strings.Contains(err.Error(), want) {
				t.Errorf("%s reads %v, want a refusal naming %s and saying %q", tc.name, err, want, tc.says)
			}
		}
	}
}

// TestNoPinNamesMicrosoft (plans/feov-embed-litert.md E1): no record of any PINS.txt under the
// checkout's native/, download or source, names github.com/microsoft, and feov-embed's holds the 14
// source commits its LiteRT build fetches, so a reader that returns nothing fails here.
func TestNoPinNamesMicrosoft(t *testing.T) {
	native, err := repotree.Plugin("native")
	if err != nil {
		t.Fatal(err)
	}
	paths := []string{filepath.Join(native, "PINS.txt")}
	helpers, err := Helpers(native)
	if err != nil {
		t.Fatal(err)
	}
	for _, h := range helpers {
		paths = append(paths, filepath.Join(native, h, "PINS.txt"))
	}
	for _, path := range paths {
		pins, gits, err := readRecords(path)
		if err != nil {
			t.Fatal(err)
		}
		var urls []string
		for _, p := range pins {
			urls = append(urls, p.url)
		}
		for _, g := range gits {
			urls = append(urls, g.URL)
		}
		if len(urls) == 0 {
			t.Errorf("%s holds no record", path)
		}
		for _, u := range urls {
			if strings.Contains(strings.ToLower(u), "github.com/microsoft") {
				t.Errorf("%s pins %s", path, u)
			}
		}
		if strings.HasSuffix(filepath.ToSlash(path), "feov-embed/PINS.txt") && len(gits) != 14 {
			t.Errorf("%s holds %d git records, want the 14 source commits of the LiteRT build", path, len(gits))
		}
	}
}

// TestTheShellReaderReadsTheGitRecords: native/feov-embed/pins.sh's git_record, the reader the
// LiteRT build fetches by, reads the checkout's records as GitPins does, and refuses a git record
// of the wrong field count, a commit that is not 40 lowercase hex, a github.com/microsoft URL, and
// a name with no record or two, each naming what it refused.
func TestTheShellReaderReadsTheGitRecords(t *testing.T) {
	bash, err := exec.LookPath("bash")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("SKIPPED, NOT PASSED: no bash to run pins.sh with; the Linux and macOS runs drive it")
	}
	native, err := repotree.Plugin("native")
	if err != nil {
		t.Fatal(err)
	}
	read := func(pins, name string) (string, error) {
		cmd := exec.Command(bash, "-c", `set -euo pipefail; die() { echo "$*" >&2; exit 1; }; EMBED_PINS=$1; . "$2"; git_record "$3"`,
			"bash", pins, filepath.Join(native, "feov-embed", "pins.sh"), name)
		var out, errb strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &errb
		err := cmd.Run()
		if err != nil {
			return errb.String(), err
		}
		return strings.TrimSpace(out.String()), nil
	}
	real := filepath.Join(native, "feov-embed", "PINS.txt")
	gits, err := GitPins(real)
	if err != nil || len(gits) == 0 {
		t.Fatalf("GitPins(%s) = %v, %v", real, gits, err)
	}
	for _, g := range gits {
		if got, err := read(real, g.Name); err != nil || got != g.Commit+" "+g.URL {
			t.Errorf("git_record %s = %q, %v; GitPins reads %s %s", g.Name, got, err, g.Commit, g.URL)
		}
	}
	good := "git  " + commitE + "  engine  https://example.invalid/e\n"
	for _, tc := range []struct{ name, body, ask, says string }{
		{"three fields", good + "git  " + commitE + "  other\n", "engine", "got 3 fields"},
		{"five fields", good + "git  " + commitE + "  other  https://example.invalid/o  x\n", "engine", "got 5 fields"},
		{"a short commit", good + "git  5555  other  https://example.invalid/o\n", "engine", "not 40 lowercase hex"},
		{"an upper-case commit", good + "git  " + strings.Repeat("A", 40) + "  other  https://example.invalid/o\n", "engine", "not 40 lowercase hex"},
		{"a Microsoft source", good + "git  " + commitE + "  other  https://GitHub.com/Microsoft/x\n", "engine", "github.com/microsoft"},
		{"no record", good, "other", "holds 0 git records for other"},
		{"two records", good + good, "engine", "holds 2 git records for engine"},
	} {
		pins := filepath.Join(t.TempDir(), "PINS.txt")
		if err := os.WriteFile(pins, []byte(tc.body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := read(pins, tc.ask); err == nil || !strings.Contains(got, tc.says) {
			t.Errorf("%s: git_record %s = %q, %v; want a refusal saying %q", tc.name, tc.ask, got, err, tc.says)
		}
	}
}

// shell runs script under bash -euo pipefail with die defined, the native tree's pins.sh files
// sourced, and args as $1..., in dir; it returns stdout, or stderr and the error.
func shell(t *testing.T, dir, script string, env []string, args ...string) (string, error) {
	t.Helper()
	bash, err := exec.LookPath("bash")
	if err != nil || runtime.GOOS == "windows" {
		t.Skip("SKIPPED, NOT PASSED: no bash to run the pin readers with; the Linux and macOS runs drive them")
	}
	native, err := repotree.Plugin("native")
	if err != nil {
		t.Fatal(err)
	}
	pre := `set -euo pipefail; die() { echo "$*" >&2; exit 1; }; . "$NATIVE/pins.sh"; . "$NATIVE/feov-embed/pins.sh"; `
	cmd := exec.Command(bash, append([]string{"-c", pre + script, "bash"}, args...)...)
	cmd.Dir = dir
	cmd.Env = append(append(os.Environ(), "NATIVE="+native), env...)
	var out, errb strings.Builder
	cmd.Stdout, cmd.Stderr = &out, &errb
	if err := cmd.Run(); err != nil {
		return errb.String(), err
	}
	return strings.TrimSpace(out.String()), nil
}

func hexSHA(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// TestTheShellPinReadersReadTheRecords: native/pins.sh's pin_record reads every download record of
// the checkout's PINS.txt files as readPins does, and refuses a file with no record, with two (where
// the first or the second could win), a sha256 that is not 64 lowercase hex, and a record of the
// wrong field count. fetch_pinned checks a file already present against its record every time: a
// file of other bytes, and a file of two records, are refused though nothing is downloaded.
func TestTheShellPinReadersReadTheRecords(t *testing.T) {
	native, err := repotree.Plugin("native")
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{"PINS.txt", "feov-ocr/PINS.txt", "feov-embed/PINS.txt"} {
		path := filepath.Join(native, filepath.FromSlash(rel))
		pins, err := readPins(path)
		if err != nil || len(pins) == 0 {
			t.Fatalf("readPins(%s) = %v, %v", rel, pins, err)
		}
		for _, p := range pins {
			if got, err := shell(t, native, `pin_record "$1" "$2"`, nil, p.file, path); err != nil || got != p.sha+" "+p.url {
				t.Errorf("pin_record %s %s = %q, %v; readPins reads %s %s", p.file, rel, got, err, p.sha, p.url)
			}
		}
	}

	dir := t.TempDir()
	body := []byte("the pinned bytes\n")
	sha := hexSHA(body)
	good := sha + "  thing.tar.gz  https://example.invalid/thing\n"
	other := hexSHA([]byte("other bytes")) + "  thing.tar.gz  https://example.invalid/other\n"
	for _, tc := range []struct{ name, body, says string }{
		{"no record", "# nothing\n", "holds 0 records for thing.tar.gz"},
		{"two records, the pin first", good + other, "holds 2 records for thing.tar.gz"},
		{"two records, the pin second", other + good, "holds 2 records for thing.tar.gz"},
		{"the same record twice", good + good, "holds 2 records for thing.tar.gz"},
		{"a short sha256", "abcd  thing.tar.gz  https://example.invalid/thing\n", "is not 64 lowercase hex"},
		{"an upper-case sha256", strings.ToUpper(sha) + "  thing.tar.gz  https://example.invalid/thing\n", "is not 64 lowercase hex"},
		{"four fields", sha + "  thing.tar.gz  https://example.invalid/thing  x\n", "got 4 fields"},
	} {
		pins := filepath.Join(t.TempDir(), "PINS.txt")
		if err := os.WriteFile(pins, []byte(tc.body), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := shell(t, dir, `pin_record "$1" "$2"`, nil, "thing.tar.gz", pins); err == nil || !strings.Contains(got, tc.says) {
			t.Errorf("%s: pin_record = %q, %v; want a refusal saying %q", tc.name, got, err, tc.says)
		}
		// fetch_pinned on a file already present downloads nothing, and refuses all the same.
		src := t.TempDir()
		if err := os.WriteFile(filepath.Join(src, "thing.tar.gz"), body, 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := shell(t, dir, `fetch_pinned "$1" "$2" "$3"`, nil, "thing.tar.gz", pins, src); err == nil || !strings.Contains(got, tc.says) {
			t.Errorf("%s: fetch_pinned = %q, %v; want a refusal saying %q", tc.name, got, err, tc.says)
		}
	}

	pins := filepath.Join(t.TempDir(), "PINS.txt")
	if err := os.WriteFile(pins, []byte(good), 0o644); err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	present := filepath.Join(src, "thing.tar.gz")
	if err := os.WriteFile(present, body, 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := shell(t, dir, `fetch_pinned "$1" "$2" "$3"`, nil, "thing.tar.gz", pins, src); err != nil {
		t.Fatalf("fetch_pinned refuses the pinned bytes: %q, %v", got, err)
	}
	if err := os.WriteFile(present, []byte("other bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := shell(t, dir, `fetch_pinned "$1" "$2" "$3"`, nil, "thing.tar.gz", pins, src); err == nil || !strings.Contains(got, "thing.tar.gz has sha256 "+hexSHA([]byte("other bytes"))+"; "+pins+" pins "+sha) {
		t.Errorf("fetch_pinned on other bytes = %q, %v; want a refusal naming both sha256s", got, err)
	}
}

// TestTheEngineSourcesAreThePinsAtEveryBuild: native/feov-embed/pins.sh's fetch_git leaves the
// checkout at the pinned commit with exactly its tree, a reused checkout included: a tracked file
// changed, an untracked file and an ignored one, left by an earlier build, are gone after it. Its
// unpack_pinned unpacks the pinned archive afresh each time, checking the archive's sha256, so an
// edited tree from an earlier unpack is replaced and an archive of other bytes is refused.
func TestTheEngineSourcesAreThePinsAtEveryBuild(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("SKIPPED, NOT PASSED: no git")
	}
	run := func(dir string, args ...string) string {
		t.Helper()
		cmd := exec.Command(git, args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t",
			"GIT_COMMITTER_EMAIL=t@example.invalid", "GIT_CONFIG_GLOBAL="+os.DevNull, "GIT_CONFIG_NOSYSTEM=1")
		b, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, b)
		}
		return strings.TrimSpace(string(b))
	}
	upstream := t.TempDir()
	run(upstream, "init", "-q")
	write(t, upstream, "src.c", "int pinned;\n")
	write(t, upstream, ".gitignore", "*.o\n")
	run(upstream, "add", ".")
	run(upstream, "commit", "-q", "-m", "pinned")
	commit := run(upstream, "rev-parse", "HEAD")

	work := t.TempDir()
	pins := filepath.Join(work, "PINS.txt")
	archive := filepath.Join(t.TempDir(), "thing-1.0.tar.gz")
	tarDir := t.TempDir()
	write(t, tarDir, "thing-1.0/thing.h", "#define PINNED 1\n")
	cmd := exec.Command("tar", "czf", archive, "-C", tarDir, "thing-1.0")
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("SKIPPED, NOT PASSED: no tar to build the archive with: %v %s", err, b)
	}
	tgz, err := os.ReadFile(archive)
	if err != nil {
		t.Fatal(err)
	}
	write(t, work, "PINS.txt", "git  "+commit+"  thing  file://"+filepath.ToSlash(upstream)+"\n"+
		hexSHA(tgz)+"  thing-1.0.tar.gz  https://example.invalid/thing-1.0.tar.gz\n")
	write(t, work, "cm", "#!/bin/sh\n[ \"$1\" = -E ] && [ \"$2\" = tar ] && exec tar \"$3\" \"$4\"\n")
	if err := os.Chmod(filepath.Join(work, "cm"), 0o755); err != nil {
		t.Fatal(err)
	}
	env := []string{"EMBED_PINS=" + pins, "WORK=" + work, "CM=" + filepath.Join(work, "cm"), "GIT_CONFIG_GLOBAL=" + os.DevNull, "GIT_CONFIG_NOSYSTEM=1"}
	mp := `mp() { echo "$1"; }; `
	checkout := filepath.Join(work, "src", "git", "thing")

	for round := range 2 {
		if got, err := shell(t, work, `fetch_git thing "$1"`, env, checkout); err != nil {
			t.Fatalf("round %d: fetch_git: %q, %v", round, got, err)
		}
		if got := run(checkout, "rev-parse", "HEAD"); got != commit {
			t.Fatalf("round %d: HEAD is %s, want %s", round, got, commit)
		}
		if b, err := os.ReadFile(filepath.Join(checkout, "src.c")); err != nil || string(b) != "int pinned;\n" {
			t.Errorf("round %d: src.c reads %q, %v; want the pinned commit's", round, b, err)
		}
		for _, f := range []string{"stray.c", "src.o"} {
			if _, err := os.Stat(filepath.Join(checkout, f)); err == nil {
				t.Errorf("round %d: %s, left by an earlier build, survives fetch_git", round, f)
			}
		}
		// What an earlier build leaves in a reused checkout: the next round must undo it.
		write(t, checkout, "src.c", "int changed;\n")
		write(t, checkout, "stray.c", "int stray;\n")
		write(t, checkout, "src.o", "object\n")
	}

	src := filepath.Join(work, "src")
	if err := os.WriteFile(filepath.Join(src, "thing-1.0.tar.gz"), tgz, 0o644); err != nil {
		t.Fatal(err)
	}
	unpacked := filepath.Join(work, "archives", "thing")
	for round := range 2 {
		if got, err := shell(t, work, mp+`unpack_pinned thing-1.0.tar.gz "$1"`, env, unpacked); err != nil {
			t.Fatalf("round %d: unpack_pinned: %q, %v", round, got, err)
		}
		if b, err := os.ReadFile(filepath.Join(unpacked, "thing.h")); err != nil || string(b) != "#define PINNED 1\n" {
			t.Errorf("round %d: thing.h reads %q, %v; want the archive's", round, b, err)
		}
		write(t, unpacked, "thing.h", "#define PINNED 0\n")
	}
	if err := os.WriteFile(filepath.Join(src, "thing-1.0.tar.gz"), append(tgz, 0), 0o644); err != nil {
		t.Fatal(err)
	}
	if got, err := shell(t, work, mp+`unpack_pinned thing-1.0.tar.gz "$1"`, env, unpacked); err == nil || !strings.Contains(got, "thing-1.0.tar.gz has sha256") {
		t.Errorf("unpack_pinned on an archive of other bytes = %q, %v; want the sha256 refusal", got, err)
	}
}
