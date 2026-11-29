// Command agylend stages a refresh-stripped Antigravity OAuth access token from a host HOME into
// an isolated universe HOME via shared/testhome.StageAgyAccessTokenContext.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"runtime"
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
	fakeHome := fs.String("fake-home", "", "isolated universe HOME to stage the refresh-stripped token into")
	minMinutes := fs.Int("min-minutes", int(testhome.DefaultAgyMinTokenLifetime/time.Minute), "minimum remaining access-token lifetime in minutes")
	model := fs.String("model", "gemini-3.8-flash-low", "model passed to host `agy -p` renewal turn")
	parentPID := fs.Int("parent-pid", 0, "expected parent PID; if already gone after arming PR_SET_PDEATHSIG, exit non-zero")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	if *hostHome == "" || *fakeHome == "" || *minMinutes <= 0 {
		fmt.Fprintln(os.Stderr, "[universe] ERROR: agylend requires --host-home, --fake-home, and positive --min-minutes")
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
		fmt.Fprintf(os.Stdout, "[universe] "+format+"\n", args...)
	}
	minLife := time.Duration(*minMinutes) * time.Minute
	if err := testhome.StageAgyAccessTokenContext(ctx, *hostHome, *fakeHome, minLife, *model, logf); err != nil {
		fmt.Fprintf(os.Stderr, "[universe] ERROR: %v\n", err)
		os.Exit(1)
	}
}
