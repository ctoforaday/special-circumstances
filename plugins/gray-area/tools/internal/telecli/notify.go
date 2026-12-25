package telecli

import (
	"context"
	"fmt"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/ledger"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
)

// dispatchClaudeDeadLetterNotices attempts ONE best-effort socket notice per owed Claude-sender
// dead-letter notice returned by ReapDeadLetters. Before posting, it atomically claims the notice
// ONLY if the item is still in state='dead_letter' for that exact expiry_seq — so a claim racing
// between reap and dispatch never sends a false notice.
//
// A socket post is best-effort transport (not proof of acceptance under Claude's hold/refuse
// controls); `telepathy inbox --sent` always shows the authoritative state.
func dispatchClaudeDeadLetterNotices(ctx context.Context, st ledger.Store, env *Env, owed []ledger.DeadLetterNotice) {
	if len(owed) == 0 || env == nil {
		return
	}
	files, err := catalogue.ReadSessionFiles(env.SessionsDir)
	liveSockets := map[string]string{}
	if err == nil {
		domain := localPidDomain(env)
		startFn := procStartFn(env)
		for _, sf := range files {
			if sf.MessagingSocketPath == "" {
				continue
			}
			if catalogue.Of(sf, domain, startFn) == catalogue.Live {
				liveSockets[sf.SessionID] = sf.MessagingSocketPath
			}
		}
	}
	for _, n := range owed {
		claimed, err := st.ClaimNoticeForSocketDispatch(ctx, n.ID, env.Now())
		if err != nil || !claimed {
			continue
		}
		sock := liveSockets[n.SenderID]
		if sock == "" {
			_ = st.MarkNoticeOffline(ctx, n.ID)
			continue
		}
		msg := fmt.Sprintf("[telepathy] dead-letter: your request %s to antigravity conversation %s expired unclosed; inspect with %s inbox show %s (or %s inbox --sent)",
			n.ItemID, n.RecipientID, selfPath(), n.ItemID, selfPath())
		if _, err := peer.SendClaude(sock, msg); err != nil {
			_ = st.MarkNoticeOffline(ctx, n.ID)
		}
	}
}

func localPidDomain(env *Env) string {
	if env != nil && env.LocalPidDomain != nil {
		return env.LocalPidDomain()
	}
	return catalogue.LocalPidDomain()
}

func procStartFn(env *Env) func(int) (string, bool) {
	if env != nil && env.ProcStart != nil {
		return env.ProcStart
	}
	return catalogue.ProcStart
}
