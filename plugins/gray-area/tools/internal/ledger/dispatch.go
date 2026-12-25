package ledger

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
)

// DispatchEnv supplies the host directories, liveness probes, and transport hooks used by
// DispatchDeadLetterNotices. Zero function fields fall back to production implementations.
type DispatchEnv struct {
	SessionsDir    string
	BrainDirs      []string
	TelepathyBin   string
	Now            func() time.Time
	LocalPidDomain func() string
	ProcStart      func(int) (string, bool)
	SendClaude     func(socket, body string) (peer.Delivery, error)
	EnqueueAgy     func(conversationDir string, m peer.AgyMessage, now time.Time) (peer.Delivery, error)
}

// DispatchDeadLetterNotices is the single shared dead-letter notice dispatcher for both harnesses
// (used by `gray-area-capture` SessionStart sweeps and any CLI caller).
//
// Properties:
//   - One notice per expiry (`dead_letter_notices(item_id, expiry_seq)`), claimed atomically so
//     concurrent sweeps never double-deliver.
//   - Truthful wording: reads the delivery's current state/owner/actor inside the claim transaction
//     so an item claimed or closed before dispatch says "expired at <T> and has since been claimed/marked ...".
//   - Offline retry: a Claude sender that is not live (or whose socket fails) and an unreachable
//     Antigravity sender keep `dispatched_at = 0` so a later sweep delivers the notice once reachable.
//   - Antigravity senders receive their ONE notice through their native mailbox (never repeating
//     on every PreInvocation turn start); Claude senders receive theirs over their live inbox socket.
//   - Notice text carries no reply command, preventing notice loops.
func DispatchDeadLetterNotices(ctx context.Context, st *SQLiteStore, owed []DeadLetterNotice, env DispatchEnv) int {
	if st == nil || len(owed) == 0 {
		return 0
	}
	nowFn := env.Now
	if nowFn == nil {
		nowFn = time.Now
	}
	domainFn := env.LocalPidDomain
	if domainFn == nil {
		domainFn = catalogue.LocalPidDomain
	}
	procStartFn := env.ProcStart
	if procStartFn == nil {
		procStartFn = catalogue.ProcStart
	}
	sendClaudeFn := env.SendClaude
	if sendClaudeFn == nil {
		sendClaudeFn = peer.SendClaude
	}
	enqueueAgyFn := env.EnqueueAgy
	if enqueueAgyFn == nil {
		enqueueAgyFn = peer.EnqueueAgy
	}
	bin := env.TelepathyBin
	if bin == "" {
		bin = "telepathy"
	}

	liveSockets := map[string]string{}
	if env.SessionsDir != "" {
		if files, err := catalogue.ReadSessionFiles(env.SessionsDir); err == nil {
			domain := domainFn()
			for _, sf := range files {
				if sf.MessagingSocketPath == "" {
					continue
				}
				if catalogue.Of(sf, domain, procStartFn) == catalogue.Live {
					liveSockets[sf.SessionID] = sf.MessagingSocketPath
				}
			}
		}
	}

	sent := 0
	for _, n := range owed {
		switch n.SenderHarness {
		case "shell", "":
			if _, claimed, err := st.ClaimNoticeForDispatch(ctx, n.ID, nowFn()); err == nil && claimed {
				_ = st.MarkNoticeSkipped(ctx, n.ID)
			}
			continue

		case "claude":
			sock := liveSockets[n.SenderID]
			if sock == "" {
				// Keep dispatched_at = 0 so a later sweep delivers once the sender is live again.
				continue
			}
			now := nowFn()
			cur, claimed, err := st.ClaimNoticeForDispatch(ctx, n.ID, now)
			if err != nil || !claimed {
				continue
			}
			msg := FormatNoticeMessage(cur, bin)
			if _, err := sendClaudeFn(sock, msg); err != nil {
				_ = st.ResetNoticeOwed(ctx, n.ID)
				continue
			}
			sent++

		case "antigravity":
			convDir := findAgyConversationDir(env.BrainDirs, n.SenderID)
			if convDir == "" {
				// Keep dispatched_at = 0 so a later sweep can deliver if reachable.
				continue
			}
			now := nowFn()
			cur, claimed, err := st.ClaimNoticeForDispatch(ctx, n.ID, now)
			if err != nil || !claimed {
				continue
			}
			msg := FormatNoticeMessage(cur, bin)
			m := peer.AgyMessage{
				Recipient: cur.SenderID,
				Sender:    peer.ShellSender,
				Title:     "Dead-letter notice for " + cur.ItemID,
				Content:   msg,
			}
			if _, err := enqueueAgyFn(convDir, m, now); err != nil {
				_ = st.ResetNoticeOwed(ctx, n.ID)
				continue
			}
			sent++
		}
	}
	return sent
}

func findAgyConversationDir(brainDirs []string, convID string) string {
	if convID == "" || strings.ContainsAny(convID, `/\`) {
		return ""
	}
	for _, root := range brainDirs {
		if root == "" {
			continue
		}
		dir := filepath.Join(root, convID)
		if st, err := os.Stat(dir); err == nil && st.IsDir() {
			return dir
		}
	}
	return ""
}

// FormatNoticeMessage formats one truthful dead-letter notice reflecting the delivery's current
// state at dispatch time, with no reply command so no notice loop can form.
func FormatNoticeMessage(n DeadLetterNotice, telepathyBin string) string {
	expUTC := time.Unix(n.ExpiredAt, 0).UTC().Format("2006-01-02 15:04:05 UTC")
	switch n.CurrentState {
	case StateDeadLetter:
		return fmt.Sprintf(
			"[telepathy] dead-letter: your request %s to antigravity conversation %s expired unclosed at %s; inspect with %s inbox show %s (or %s inbox --sent)",
			n.ItemID, n.RecipientID, expUTC, telepathyBin, n.ItemID, telepathyBin,
		)
	case StateAcked, StateDeferred:
		owner := n.CurrentOwner
		if owner == "" {
			owner = n.CurrentActor
		}
		return fmt.Sprintf(
			"[telepathy] dead-letter: your request %s to antigravity conversation %s expired at %s and has since been claimed by %s (state: %s); inspect with %s inbox show %s (or %s inbox --sent)",
			n.ItemID, n.RecipientID, expUTC, owner, n.CurrentState, telepathyBin, n.ItemID, telepathyBin,
		)
	case StateDone, StateDeclined:
		actor := n.CurrentActor
		if actor == "" {
			actor = n.CurrentOwner
		}
		return fmt.Sprintf(
			"[telepathy] dead-letter: your request %s to antigravity conversation %s expired at %s and has since been marked %s by %s; inspect with %s inbox show %s (or %s inbox --sent)",
			n.ItemID, n.RecipientID, expUTC, n.CurrentState, actor, telepathyBin, n.ItemID, telepathyBin,
		)
	default:
		return fmt.Sprintf(
			"[telepathy] dead-letter: your request %s to antigravity conversation %s expired at %s (current state: %s); inspect with %s inbox show %s (or %s inbox --sent)",
			n.ItemID, n.RecipientID, expUTC, n.CurrentState, telepathyBin, n.ItemID, telepathyBin,
		)
	}
}
