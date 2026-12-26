package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/ledger"
	"github.com/ctoforaday/special-circumstances/shared/hookcore"
	"github.com/ctoforaday/special-circumstances/shared/progpath"
)

const maxPointerIDs = 5

// Test seams for live Claude sender socket / Antigravity mailbox lookup during SessionStart sweeps.
var (
	ledgerSessionsDir    = defaultSessionsDir
	ledgerBrainDirs      = catalogue.DefaultAntigravityBrainDirs
	ledgerLocalPidDomain = catalogue.LocalPidDomain
	ledgerProcStart      = catalogue.ProcStart
)

func defaultSessionsDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".claude", "sessions")
}

// preInvocationLedgerPointer emits a bounded, strictly read-only reminder pointer on Antigravity
// turn-start PreInvocation(0) for top-level conversations only (req.AgentID == ""). It fast-paths
// an absent ledger.db without creating it, never prints bodies/titles/notes, and only reminds this
// conversation of its own open requests (dead-letter sender notices are delivered once via the
// shared dispatcher to the sender's native mailbox or Claude socket, never repeated every turn).
func preInvocationLedgerPointer(req hookcore.Request, now time.Time, r *report) string {
	if req.Engine != hookcore.EngineAntigravity ||
		!hookcore.IsTurnStartPreInvocation(req.Raw) ||
		req.AgentID != "" ||
		req.SessionID == "" {
		return ""
	}
	path, err := ledger.DefaultPath()
	if err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger path unavailable: %v", err))
		return ""
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		r.ok(stageLedger)
		return ""
	} else if err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger stat failed: %v", err))
		return ""
	}

	st, err := ledger.OpenRead(path)
	if err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger read open failed: %v", err))
		return ""
	}
	defer st.Close()

	sum, err := st.OpenSummaryForSession(context.Background(), req.SessionID, now)
	if err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger open summary failed: %v", err))
		return ""
	}
	r.ok(stageLedger)

	return formatLedgerPointer(progpath.Of("telepathy"), sum)
}

func formatLedgerPointer(telepathyBin string, sum ledger.OpenSummary) string {
	totalOpen := sum.Pending + sum.Acked + sum.Deferred
	if totalOpen == 0 {
		return ""
	}
	var parts []string
	for i, e := range sum.Entries {
		if i >= maxPointerIDs {
			break
		}
		parts = append(parts, fmt.Sprintf("%s(%s)", e.ID, e.State))
	}
	if extra := totalOpen - len(parts); extra > 0 {
		parts = append(parts, fmt.Sprintf("+%d more", extra))
	}
	return fmt.Sprintf(
		"[telepathy] %d pending, %d open peer request(s) (%s) — run %s inbox to list, inbox show <id> to read, inbox ack|defer|done|decline <id>",
		sum.Pending, totalOpen, strings.Join(parts, ", "), telepathyBin,
	)
}

// reapLedgerSweep runs during SessionStart sweeps (both Claude `SessionStart -phase sweep` and
// Antigravity `SessionStart` with empty phase). It fast-paths an absent ledger.db without creating
// it, reaps expired open items to dead_letter, dispatches ONE truthful notice per expiry via the
// shared ledger.DispatchDeadLetterNotices (Claude live inbox socket with offline retry; Antigravity
// native mailbox), and prunes explicitly closed items older than 30 days. Always fail-open with a
// short 250ms lock budget.
func reapLedgerSweep(now time.Time, r *report) {
	path, err := ledger.DefaultPath()
	if err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger path unavailable: %v", err))
		return
	}
	if _, err := os.Stat(path); errors.Is(err, fs.ErrNotExist) {
		r.ok(stageLedger)
		return
	} else if err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger stat failed: %v", err))
		return
	}

	st, err := ledger.Open(path, ledger.HookBusyTimeout)
	if err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger open failed: %v", err))
		return
	}
	defer st.Close()

	ctx := context.Background()
	owed, err := st.ReapDeadLetters(ctx, now)
	if err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger reap failed: %v", err))
		return
	}
	if len(owed) > 0 {
		ledger.DispatchDeadLetterNotices(ctx, st, owed, ledger.DispatchEnv{
			SessionsDir:    ledgerSessionsDir(),
			BrainDirs:      ledgerBrainDirs(),
			TelepathyBin:   progpath.Of("telepathy"),
			Now:            func() time.Time { return now },
			LocalPidDomain: ledgerLocalPidDomain,
			ProcStart:      ledgerProcStart,
		})
	}
	if _, err := st.PruneClosed(ctx, now); err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger prune failed: %v", err))
		return
	}
	r.ok(stageLedger)
}
