// Command wasmhost runs a wasm32-wasip1 command module under wazero's compiler, with the host
// filesystem mounted at / and the real monotonic and wall clocks (wazero's defaults are fake clocks).
// Usage: wasmhost <module.wasm> <args passed to the module...>
// Module compilation happens before the module starts, so it is outside any timer the module keeps;
// it is reported on stderr.
package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"

	"github.com/tetratelabs/wazero"
	"github.com/tetratelabs/wazero/imports/wasi_snapshot_preview1"
	"github.com/tetratelabs/wazero/sys"
)

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, "usage: wasmhost <module.wasm> <args...>")
		os.Exit(2)
	}
	ctx := context.Background()
	r := wazero.NewRuntimeWithConfig(ctx, wazero.NewRuntimeConfigCompiler())
	defer r.Close(ctx)
	wasi_snapshot_preview1.MustInstantiate(ctx, r)
	bin, err := os.ReadFile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	t0 := time.Now()
	cm, err := r.CompileModule(ctx, bin)
	if err != nil {
		fmt.Fprintln(os.Stderr, "compile:", err)
		os.Exit(1)
	}
	fmt.Fprintf(os.Stderr, "wazero compile=%.2fs\n", time.Since(t0).Seconds())
	cfg := wazero.NewModuleConfig().
		WithArgs(append([]string{"module"}, os.Args[2:]...)...).
		WithStdout(os.Stdout).WithStderr(os.Stderr).
		WithSysNanotime().WithSysWalltime().WithSysNanosleep().
		WithFSConfig(wazero.NewFSConfig().WithDirMount("/", "/"))
	if _, err := r.InstantiateModule(ctx, cm, cfg); err != nil {
		var ee *sys.ExitError
		if errors.As(err, &ee) {
			if ee.ExitCode() != 0 {
				os.Exit(int(ee.ExitCode()))
			}
			return
		}
		fmt.Fprintln(os.Stderr, "run:", err)
		os.Exit(1)
	}
}
