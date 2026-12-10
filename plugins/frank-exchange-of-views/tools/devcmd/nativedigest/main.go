// Command nativedigest writes internal/nativehelper/digest_gen.go from native/: each helper's
// source digest, the sha256 of each asset its ASSETS file names per arch, and feov-ocr's engine
// pins. A binary accepts a helper only when the helper's handshake reports the digest compiled
// in, so the constant must be the sources' and nothing else's.
//
// It lives in this module because it reads internal/nativehelper/nativesrc and finds the
// checkout through internal/repotree.
//
// Run from the tools module:
//
//	go run ./devcmd/nativedigest                 write digest_gen.go
//	go run ./devcmd/nativedigest -check          exit 1 when the committed digest_gen.go is stale
//	go run ./devcmd/nativedigest -print <helper> print one helper's digest, for its build
//	go run ./devcmd/nativedigest -assets <helper> -arch <arch>
//	                                             print `<installed file> <pinned export>` for each
//	                                             ASSETS line, the files a build for that arch stages
//	go run ./devcmd/nativedigest -verify <helper> -dir <dir>
//	                                             exit 1 unless the helper built into <dir> passes the
//	                                             handshake a binary of this checkout runs on it
//
// -native names another native/ tree, for the tests' copies.
package main

import (
	"bytes"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/nativehelper/nativesrc"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/repotree"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "nativedigest:", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	fs := flag.NewFlagSet("nativedigest", flag.ContinueOnError)
	check := fs.Bool("check", false, "exit 1 when the committed digest_gen.go is not what native/ renders")
	print := fs.String("print", "", "print this helper's source digest and exit")
	assets := fs.String("assets", "", "print this helper's `<installed file> <pinned export>` pairs for -arch and exit")
	arch := fs.String("arch", "", "the GOARCH -assets resolves the exports for")
	verify := fs.String("verify", "", "run this helper's handshake on the build in -dir and exit 1 unless it passes")
	dir := fs.String("dir", "", "the directory -verify reads: <helper>_<GOOS>_<GOARCH>[.exe] and each ASSETS export for GOARCH, as native/build.sh writes them")
	native := fs.String("native", "", "the native/ tree to read (default: the checkout's)")
	out := fs.String("out", "", "the file to write or check (default: the checkout's internal/nativehelper/digest_gen.go)")
	if err := fs.Parse(args); err != nil {
		return err
	}
	if fs.NArg() > 0 {
		return fmt.Errorf("unexpected arguments %q", fs.Args())
	}
	if *native == "" {
		p, err := repotree.Plugin("native")
		if err != nil {
			return err
		}
		*native = p
	}
	if *assets != "" {
		if *arch == "" {
			return fmt.Errorf("-assets needs -arch")
		}
		if err := isHelper(*native, *assets); err != nil {
			return err
		}
		as, err := nativesrc.Assets(*native, *assets)
		if err != nil {
			return err
		}
		for _, a := range as {
			export, ok := a.Export[*arch]
			if !ok {
				return fmt.Errorf("%s/%s/ASSETS names no %s export of %s", *native, *assets, *arch, a.File)
			}
			fmt.Println(a.File, export)
		}
		return nil
	}
	if *arch != "" {
		return fmt.Errorf("-arch is read only with -assets")
	}
	if *verify != "" {
		if *dir == "" {
			return fmt.Errorf("-verify needs -dir")
		}
		if err := isHelper(*native, *verify); err != nil {
			return err
		}
		return verifyBuild(*native, *verify, *dir)
	}
	if *dir != "" {
		return fmt.Errorf("-dir is read only with -verify")
	}
	if *print != "" {
		if err := isHelper(*native, *print); err != nil {
			return err
		}
		d, err := nativesrc.Digest(*native, *print)
		if err != nil {
			return err
		}
		fmt.Println(d)
		return nil
	}
	if *out == "" {
		p, err := repotree.Plugin("tools", "internal", "nativehelper", "digest_gen.go")
		if err != nil {
			return err
		}
		*out = p
	}
	want, err := nativesrc.Render(*native)
	if err != nil {
		return err
	}
	if *check {
		got, err := os.ReadFile(*out)
		if err != nil {
			return err
		}
		if !bytes.Equal(bytes.ReplaceAll(got, []byte("\r\n"), []byte("\n")), want) {
			return fmt.Errorf("%s is stale: native/ renders other pins. Run `go run ./devcmd/nativedigest` in plugins/frank-exchange-of-views/tools", *out)
		}
		return nil
	}
	return os.WriteFile(*out, want, 0o644)
}

// isHelper refuses a name that is not a helper under native.
func isHelper(native, name string) error {
	names, err := nativesrc.Helpers(native)
	if err != nil {
		return err
	}
	for _, n := range names {
		if n == name {
			return nil
		}
	}
	return fmt.Errorf("%s holds no helper %q (a helper is a directory holding an ASSETS file)", native, name)
}

// verifyBuild runs the handshake the runtime runs (nativehelper's client, with the pins compiled
// into this binary from digest_gen.go) on the helper native/build.sh wrote into dir for this
// host. The pins must be the ones native renders, the digest -print prints: a build is accepted
// only for the digest its cache key names. The helper runs from a scratch directory holding it and
// each export under its installed name, the layout fetch-bin.sh installs.
func verifyBuild(native, helper, dir string) error {
	want, err := nativesrc.Digest(native, helper)
	if err != nil {
		return err
	}
	if got := nativehelper.HelperDigest(helper); got != want {
		return fmt.Errorf("this nativedigest carries %s digest %s, and %s renders %s: it was built from other sources than the ones it reads. Run it from the checkout that holds %s", helper, got, native, want, native)
	}
	assets, err := nativesrc.Assets(native, helper)
	if err != nil {
		return err
	}
	suffix := ""
	if runtime.GOOS == "windows" {
		suffix = ".exe"
	}
	stage, err := os.MkdirTemp("", "nativedigest-verify-")
	if err != nil {
		return err
	}
	defer os.RemoveAll(stage)
	files := map[string]string{helper + suffix: helper + "_" + runtime.GOOS + "_" + runtime.GOARCH + suffix}
	for _, a := range assets {
		export, ok := a.Export[runtime.GOARCH]
		if !ok {
			return fmt.Errorf("%s/%s/ASSETS names no %s export of %s", native, helper, runtime.GOARCH, a.File)
		}
		files[a.File] = export
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	for installed, built := range files {
		if err := place(filepath.Join(abs, built), filepath.Join(stage, installed)); err != nil {
			return err
		}
	}
	// The client looks the helper up there, and the helper looks there for its assets.
	if err := os.Setenv(nativehelper.EnvDir, stage); err != nil {
		return err
	}
	c, err := nativehelper.New(helper)
	if err != nil {
		return err
	}
	defer c.Close()
	if err := c.Start(); err != nil {
		return fmt.Errorf("%s in %s: %w", helper, dir, err)
	}
	return nil
}

// place puts src at dst: a symlink, or a copy where the filesystem refuses one.
func place(src, dst string) error {
	if _, err := os.Stat(src); err != nil {
		return err
	}
	if err := os.Symlink(src, dst); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	fi, err := in.Stat()
	if err != nil {
		return err
	}
	out, err := os.OpenFile(dst, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fi.Mode().Perm())
	if err != nil {
		return err
	}
	_, err = io.Copy(out, in)
	return errors.Join(err, out.Close())
}
