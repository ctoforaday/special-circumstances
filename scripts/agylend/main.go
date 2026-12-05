// Command agylend resolves a refresh-stripped Antigravity OAuth access token from a host HOME via
// shared/testhome.LendAgyAccessTokenContext and writes ONE compact JSON line to stdout on success.
// Progress and error messages go to stderr; on any refusal or cancellation nothing is written to
// stdout and the process exits non-zero.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"strconv"
	"time"

	"github.com/ctoforaday/special-circumstances/shared/testhome"
)

func main() {
	// Keep main on one OS thread so Linux PR_SET_PDEATHSIG stays bound to this thread until exit.
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()

	ctx, stop := signal.NotifyContext(context.Background(), cancelSignals()...)
	defer stop()

	fs := flag.NewFlagSet("agylend", flag.ContinueOnError)
	hostHome := fs.String("host-home", "", "host user HOME holding ~/.gemini/antigravity-cli/antigravity-oauth-token")
	minMinutesStr := fs.String("min-minutes", strconv.Itoa(int(testhome.DefaultAgyMinTokenLifetime/time.Minute)), "minimum remaining access-token lifetime in minutes (base 10)")
	model := fs.String("model", testhome.AgyCheapModel, "model passed to host `agy -p` renewal turn")
	parentPID := fs.Int("parent-pid", 0, "expected parent PID; if already gone after arming PR_SET_PDEATHSIG, exit non-zero")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	minMinutes, err := strconv.ParseInt(*minMinutesStr, 10, 64)
	if *hostHome == "" || err != nil || minMinutes <= 0 {
		fmt.Fprintln(os.Stderr, "[universe] ERROR: agylend requires --host-home and a positive base-10 --min-minutes")
		os.Exit(2)
	}
	if err := armParentDeathSignal(*parentPID); err != nil {
		fmt.Fprintf(os.Stderr, "[universe] ERROR: %v\n", err)
		os.Exit(143)
	}
	if err := ctx.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "[universe] ERROR: cancelled: %v\n", err)
		os.Exit(1)
	}

	logf := func(format string, args ...any) {
		fmt.Fprintf(os.Stderr, "[universe] "+format+"\n", args...)
	}
	minLife := time.Duration(minMinutes) * time.Minute
	tokJSON, err := testhome.LendAgyAccessTokenContext(ctx, *hostHome, minLife, *model, logf)
	if err != nil {
		fmt.Fprintf(os.Stderr, "[universe] ERROR: %v\n", err)
		os.Exit(1)
	}
	if err := ctx.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "[universe] ERROR: cancelled: %v\n", err)
		os.Exit(1)
	}
	if _, err := fmt.Fprintf(os.Stdout, "%s\n", tokJSON); err != nil {
		fmt.Fprintf(os.Stderr, "[universe] ERROR: write lent token: %v\n", err)
		os.Exit(1)
	}
}
