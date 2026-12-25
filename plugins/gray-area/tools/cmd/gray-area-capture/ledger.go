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
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
	"github.com/ctoforaday/special-circumstances/shared/hookcore"
	"github.com/ctoforaday/special-circumstances/shared/progpath"
)

const maxPointerIDs = 5

// Test seams for live Claude sender socket lookup during SessionStart ledger sweeps.
var (
	ledgerSessionsDir    = defaultSessionsDir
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
// an absent ledger.db without creating it, never prints bodies/titles/notes, and never emits
// pointers for other sessions' dead-letter items.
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

	ctx := context.Background()
	sum, err := st.OpenSummaryForSession(ctx, req.SessionID, now)
	if err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger open summary failed: %v", err))
		return ""
	}
	notices, err := st.UnreadDeadLetterNotices(ctx, req.SessionID, now)
	if err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger dead-letter notice read failed: %v", err))
		return ""
	}
	r.ok(stageLedger)

	return formatLedgerPointer(progpath.Of("telepathy"), sum, notices)
}

func formatLedgerPointer(telepathyBin string, sum ledger.OpenSummary, notices []ledger.DeadLetterNotice) string {
	var lines []string
	totalOpen := sum.Pending + sum.Acked + sum.Deferred
	if totalOpen > 0 {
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
		lines = append(lines, fmt.Sprintf(
			"[telepathy] %d pending, %d open peer request(s) (%s) — run %s inbox to list, inbox show <id> to read, inbox ack|defer|done|decline <id>",
			sum.Pending, totalOpen, strings.Join(parts, ", "), telepathyBin,
		))
	}
	if len(notices) > 0 {
		var ids []string
		for i, n := range notices {
			if i >= maxPointerIDs {
				break
			}
			ids = append(ids, n.ItemID)
		}
		if extra := len(notices) - len(ids); extra > 0 {
			ids = append(ids, fmt.Sprintf("+%d more", extra))
		}
		lines = append(lines, fmt.Sprintf(
			"[telepathy] %d sent request(s) entered dead-letter (%s) — run %s inbox --sent",
			len(notices), strings.Join(ids, ", "), telepathyBin,
		))
	}
	return strings.Join(lines, "\n")
}

// reapLedgerSweep runs during SessionStart sweeps (both Claude `SessionStart -phase sweep` and
// Antigravity `SessionStart` with empty phase). It fast-paths an absent ledger.db without creating
// it, reaps expired open items to dead_letter, dispatches best-effort live Claude sender socket
// notices, and prunes explicitly closed items older than 30 days. Always fail-open.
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
		dispatchSweepClaudeNotices(ctx, st, owed, now)
	}
	if _, err := st.PruneClosed(ctx, now); err != nil {
		r.fail(stageLedger, fmt.Sprintf("ledger prune failed: %v", err))
		return
	}
	r.ok(stageLedger)
}

func dispatchSweepClaudeNotices(ctx context.Context, st ledger.Store, owed []ledger.DeadLetterNotice, now time.Time) {
	sdir := ledgerSessionsDir()
	liveSockets := map[string]string{}
	if sdir != "" {
		if files, err := catalogue.ReadSessionFiles(sdir); err == nil {
			domain := ledgerLocalPidDomain()
			for _, sf := range files {
				if sf.MessagingSocketPath == "" {
					continue
				}
				if catalogue.Of(sf, domain, ledgerProcStart) == catalogue.Live {
					liveSockets[sf.SessionID] = sf.MessagingSocketPath
				}
			}
		}
	}
	bin := progpath.Of("telepathy")
	for _, n := range owed {
		claimed, err := st.ClaimNoticeForSocketDispatch(ctx, n.ID, now)
		if err != nil || !claimed {
			continue
		}
		sock := liveSockets[n.SenderID]
		if sock == "" {
			_ = st.MarkNoticeOffline(ctx, n.ID)
			continue
		}
		msg := fmt.Sprintf("[telepathy] dead-letter: your request %s to antigravity conversation %s expired unclosed; inspect with %s inbox show %s (or %s inbox --sent)",
			n.ItemID, n.RecipientID, bin, n.ItemID, bin)
		if _, err := peer.SendClaude(sock, msg); err != nil {
			_ = st.MarkNoticeOffline(ctx, n.ID)
		}
	}
}
