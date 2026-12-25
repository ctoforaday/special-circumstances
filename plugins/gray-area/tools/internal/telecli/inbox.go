package telecli

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/ledger"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
)

// maxShowOutputBytes bounds the ENTIRE default stdout output of `telepathy inbox show <id>`
// (peer framing + metadata + bounded title/note + body slice + continuation footer), strictly
// below Antigravity's measured 10,233-byte foreground command-output truncation boundary.
const maxShowOutputBytes = 10000

const maxHeaderPeerFieldBytes = 256

func newInboxCmd(env *Env) *cobra.Command {
	var sessionFlag string
	var allSessions bool
	var sentFlag bool

	callerIdentity := func() (id, harness string) {
		if cid := env.getenv(peer.EnvConversation); cid != "" {
			return cid, "antigravity"
		}
		if cid := env.getenv("CLAUDE_CODE_SESSION_ID"); cid != "" {
			return cid, "claude"
		}
		return "", ""
	}

	runList := func(cmd *cobra.Command) error {
		if allSessions && strings.TrimSpace(sessionFlag) != "" {
			return usagef("--all and --session cannot be used together")
		}
		callerID, callerHarness := callerIdentity()
		sid := strings.TrimSpace(sessionFlag)
		if sid == "" {
			sid = callerID
		}
		if !allSessions && sid == "" {
			return usagef("not inside an agent session — pass --session <id> or --all")
		}
		out := cmd.OutOrStdout()
		if sentFlag {
			st, exists, err := env.openLedgerRead()
			if err != nil {
				return err
			}
			if !exists {
				p, _ := env.ledgerPath()
				fmt.Fprintf(out, "no ledger at %s — no sent peer requests recorded yet\n", p)
				return nil
			}
			items, err := st.SentList(cmd.Context(), sid, allSessions, env.Now())
			st.Close()
			if err != nil {
				return err
			}
			// Clear owed Antigravity sender dead-letter notices ONLY when exact Antigravity sender
			// views its own sent list (no --session / --all override).
			if !allSessions && strings.TrimSpace(sessionFlag) == "" && callerHarness == "antigravity" && callerID != "" {
				if wst, werr := env.openLedgerWrite(); werr == nil {
					_, _ = wst.ClearSenderNotices(cmd.Context(), callerID, env.Now())
					wst.Close()
				}
			}
			if len(items) == 0 {
				if allSessions {
					fmt.Fprintln(out, "no sent peer requests in the ledger")
				} else {
					fmt.Fprintf(out, "no sent peer requests from session %s\n", sid)
				}
				return nil
			}
			printSentTable(out, items, allSessions)
			return nil
		}

		st, exists, err := env.openLedgerRead()
		if err != nil {
			return err
		}
		if !exists {
			p, _ := env.ledgerPath()
			fmt.Fprintf(out, "no ledger at %s — no peer requests recorded yet\n", p)
			return nil
		}
		defer st.Close()
		items, err := st.InboxList(cmd.Context(), sid, allSessions, env.Now())
		if err != nil {
			return err
		}
		if len(items) == 0 {
			if allSessions {
				fmt.Fprintln(out, "no open peer requests in the ledger")
			} else {
				fmt.Fprintf(out, "no open peer requests for session %s\n", sid)
			}
			return nil
		}
		printInboxTable(out, items, allSessions)
		return nil
	}

	cmd := &cobra.Command{
		Use:   "inbox",
		Short: "inspect and acknowledge durable peer requests to Antigravity in ledger.db",
		Long: `Inspects and updates durable peer requests recorded in ledger.db for Antigravity
recipients. (Requests to Claude Code recipients travel over Claude's inbox socket
and are not recorded in ledger.db.)

Running ` + selfPath() + ` inbox (or ` + selfPath() + ` inbox list) prints compact
one-line summaries of open requests (pending, acked, deferred) for the calling
session (from ANTIGRAVITY_CONVERSATION_ID or CLAUDE_CODE_SESSION_ID), or across
all sessions with --all. Pass --sent to list requests you sent, including their
current state and any dead-letter expiry. Outside an agent session, pass
--session <id> or --all.

Subcommands:
  list                  list open requests (100% read-only; no bodies printed)
  show <id>             print peer-framed metadata and body (<= 10,000 bytes per page;
                        100% read-only; never changes request state)
  dead-letter           list expired unclosed requests available to inspect, claim, or close
  claim <id> [--note]   take ownership of a dead-letter request as acked (restarts 7d deadline;
                        preserves original recipient)
  ack <id> [--note]     record that you received and accepted the request
  defer <id> [--note]   defer the request and restart its 7-day deadline from now
  done <id> [--note]    mark the request completed (closes it; anyone may close dead-letter)
  decline <id> [--note] decline the request (closes it; anyone may close dead-letter)

OWNERSHIP & ACCESS. list, dead-letter, and show never mutate request state. show
refuses unrelated agent sessions reading a live non-dead-letter item (allowed for
owner, sender, human plain shell, or anyone on a dead-letter item). ack and defer
enforce owner identity (unless --session is passed) and refuse dead-letter items
(use claim first). done and decline enforce owner identity on live items and allow
any caller to close a dead-letter item for everyone.

WHAT IT CANNOT TELL YOU. Only requests sent to Antigravity recipients live here.
Read-only verbs never create ledger.db when absent and compute effective
dead-letter status on read even before a sweep runs.`,
		Example: "  " + selfPath() + " inbox\n" +
			"  " + selfPath() + " inbox --sent\n" +
			"  " + selfPath() + " inbox dead-letter\n" +
			"  " + selfPath() + " inbox show req-1a2b3c4d\n" +
			"  " + selfPath() + ` inbox defer req-1a2b --note "after PR #2070 CI finishes"` + "\n" +
			"  " + selfPath() + ` inbox claim req-1a2b --note "picking up after archived session"` + "\n" +
			"  " + selfPath() + ` inbox done req-1a2b --note "rebased on main"`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runList(cmd)
		},
	}

	cmd.PersistentFlags().StringVar(&sessionFlag, "session", "", "target session id (default: calling agent session)")
	cmd.PersistentFlags().BoolVar(&allSessions, "all", false, "include items across all sessions (for list/--sent)")
	cmd.PersistentFlags().BoolVar(&sentFlag, "sent", false, "list requests sent by this session (or all with --all)")

	listCmd := &cobra.Command{
		Use:   "list",
		Short: "list open peer requests for this session (read-only)",
		Long:  "Lists open peer requests (pending, acked, deferred) as compact one-line summaries (no bodies, no state changes). Never creates ledger.db when absent.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runList(cmd)
		},
	}

	deadLetterCmd := &cobra.Command{
		Use:   "dead-letter",
		Short: "list expired unclosed peer requests available to inspect, claim, or close",
		Long:  "Lists all requests in the shared dead-letter list (including expired open items not yet swept). 100% read-only; never creates ledger.db when absent.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			st, exists, err := env.openLedgerRead()
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			if !exists {
				p, _ := env.ledgerPath()
				fmt.Fprintf(out, "no ledger at %s — no dead-letter requests\n", p)
				return nil
			}
			defer st.Close()
			items, err := st.DeadLetterList(cmd.Context(), env.Now())
			if err != nil {
				return err
			}
			if len(items) == 0 {
				fmt.Fprintln(out, "no dead-letter peer requests in the ledger")
				return nil
			}
			printDeadLetterTable(out, items)
			return nil
		},
	}

	var showOffset, showLimit int
	showCmd := &cobra.Command{
		Use:   "show <id>",
		Short: "print peer-framed metadata and UTF-8-paginated body for one request (read-only)",
		Long: `Prints peer-framed metadata and a UTF-8 rune-boundary page of the request body.
The entire default output (framing, metadata, bounded title/note, body slice, and
continuation footer) is capped at 10,000 bytes (strictly under Antigravity's
10,233-byte foreground command truncation boundary) so consecutive pages
concatenate byte-for-byte back to the exact body. 100% read-only: never creates
ledger.db and never transitions request state.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if showOffset < 0 {
				return usagef("--offset must be non-negative, got %d", showOffset)
			}
			if showLimit < 0 {
				return usagef("--limit must be non-negative, got %d", showLimit)
			}
			st, exists, err := env.openLedgerRead()
			if err != nil {
				return err
			}
			if !exists {
				p, _ := env.ledgerPath()
				return fmt.Errorf("no ledger at %s — item %q not found", p, args[0])
			}
			defer st.Close()
			rec, err := st.GetItem(cmd.Context(), args[0], env.Now())
			if err != nil {
				return mapLedgerErr(err)
			}
			// Access check: allowed for owner, sender, human plain shell (callerID == ""),
			// or anyone when item is dead_letter. Unrelated agent sessions are refused.
			callerID, _ := callerIdentity()
			if callerID != "" &&
				rec.Delivery.State != ledger.StateDeadLetter &&
				callerID != rec.Delivery.OwnerSessionID &&
				callerID != rec.Item.SenderID {
				return fmt.Errorf("item %s belongs to session %s (sender %s), not %s",
					rec.Item.ID, rec.Delivery.OwnerSessionID, rec.Item.SenderID, callerID)
			}
			page := formatShowPage(rec, showOffset, showLimit)
			_, err = io.WriteString(cmd.OutOrStdout(), page)
			return err
		},
	}
	showCmd.Flags().IntVar(&showOffset, "offset", 0, "byte offset into body for paginated reading")
	showCmd.Flags().IntVar(&showLimit, "limit", 0, "maximum body bytes to print on this page (clamped so whole output stays <= 10,000 bytes)")

	var claimNote string
	claimCmd := &cobra.Command{
		Use:   "claim <id>",
		Short: "claim a dead-letter request as your own (acked, 7d deadline)",
		Long:  "Transfers ownership of a dead-letter request to the calling session as acked, restarting the 7-day expiry deadline while preserving the immutable original recipient. Refuses non-dead-letter items.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			callerID, callerHarness := callerIdentity()
			sid := strings.TrimSpace(sessionFlag)
			if sid != "" {
				if sid != callerID {
					callerHarness = "antigravity"
				}
			} else {
				sid = callerID
			}
			if sid == "" {
				return usagef("not inside an agent session — pass --session <id>")
			}
			if callerHarness == "" {
				callerHarness = "shell"
			}
			p, err := env.ledgerPath()
			if err != nil {
				return err
			}
			if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
				return fmt.Errorf("no ledger at %s — item %q not found", p, args[0])
			} else if err != nil {
				return fmt.Errorf("ledger: %w", err)
			}
			st, err := env.openLedgerWrite()
			if err != nil {
				return err
			}
			defer st.Close()
			rec, err := st.Claim(cmd.Context(), args[0], sid, callerHarness, claimNote, env.Now())
			if err != nil {
				return mapLedgerErr(err)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s -> claimed (state: acked, owner: %s, original recipient: %s, expires: %s)\n",
				rec.Item.ID, rec.Delivery.OwnerSessionID, rec.Item.RecipientID, utc(rec.Item.ExpiresAt))
			if callerHarness != "antigravity" {
				fmt.Fprintln(out, "  note: turn-start reminder pointers run on Antigravity only; track via inbox")
			}
			return nil
		},
	}
	claimCmd.Flags().StringVar(&claimNote, "note", "", "optional intake note stored with the claim")

	newTransitionCmd := func(verb string, target ledger.State, short, long string) *cobra.Command {
		var note string
		sub := &cobra.Command{
			Use:   verb + " <id>",
			Short: short,
			Long:  long,
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				callerID, _ := callerIdentity()
				sid := strings.TrimSpace(sessionFlag)
				if sid == "" {
					sid = callerID
				}
				if sid == "" {
					if target == ledger.StateDone || target == ledger.StateDeclined {
						sid = "shell"
					} else {
						return usagef("not inside an agent session — pass --session <id>")
					}
				}
				p, err := env.ledgerPath()
				if err != nil {
					return err
				}
				if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
					return fmt.Errorf("no ledger at %s — item %q not found", p, args[0])
				} else if err != nil {
					return fmt.Errorf("ledger: %w", err)
				}
				st, err := env.openLedgerWrite()
				if err != nil {
					return err
				}
				defer st.Close()
				updated, err := st.SetState(cmd.Context(), args[0], sid, target, note, env.Now())
				if err != nil {
					return mapLedgerErr(err)
				}
				out := cmd.OutOrStdout()
				var extra []string
				if target == ledger.StateDeferred && updated.Item.ExpiresAt > 0 {
					extra = append(extra, "expires: "+utc(updated.Item.ExpiresAt))
				}
				if updated.Delivery.Note != "" {
					extra = append(extra, "note: "+updated.Delivery.Note)
				}
				if len(extra) > 0 {
					fmt.Fprintf(out, "%s -> %s (session %s; %s)\n",
						updated.Item.ID, updated.Delivery.State, sid, strings.Join(extra, "; "))
				} else {
					fmt.Fprintf(out, "%s -> %s (session %s)\n",
						updated.Item.ID, updated.Delivery.State, sid)
				}
				return nil
			},
		}
		sub.Flags().StringVar(&note, "note", "", "optional intake note stored with the state transition")
		return sub
	}

	cmd.AddCommand(
		listCmd,
		showCmd,
		deadLetterCmd,
		claimCmd,
		newTransitionCmd("ack", ledger.StateAcked, "acknowledge receipt of a peer request",
			"Transitions a peer request's delivery state to acked for its owner (refuses dead-letter items and other sessions' items unless --session is passed)."),
		newTransitionCmd("defer", ledger.StateDeferred, "defer a peer request and restart its 7-day deadline",
			"Transitions a peer request's delivery state to deferred and restarts its 7-day expiry deadline from now so it survives compaction and stays open."),
		newTransitionCmd("done", ledger.StateDone, "mark a peer request completed",
			"Transitions a peer request's delivery state to done, closing it. Anyone may close a dead-letter request for everyone."),
		newTransitionCmd("decline", ledger.StateDeclined, "decline a peer request",
			"Transitions a peer request's delivery state to declined, closing it. Anyone may close a dead-letter request for everyone."),
	)
	return cmd
}

func mapLedgerErr(err error) error {
	if errors.Is(err, ledger.ErrAmbiguous) {
		return usagef("%v", err)
	}
	return err
}

func boundPeerField(s string, maxBytes int) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= maxBytes {
		return s
	}
	suffix := fmt.Sprintf("... [truncated; %d bytes total]", len(s))
	keep := maxBytes - len(suffix)
	if keep < 16 {
		keep = 16
	}
	chunk, _ := ledger.SliceUTF8(s, 0, keep)
	return chunk + suffix
}

// formatShowPage renders one peer-framed, UTF-8 rune-safe page of rec.Item.Body whose ENTIRE
// string length is guaranteed <= maxShowOutputBytes (10,000 bytes) for any title, note, and body.
func formatShowPage(rec ledger.Record, offset, limit int) string {
	senderLabel := fmt.Sprintf("%s (%s)", rec.Item.SenderID, rec.Item.SenderHarness)
	noteAuthor := rec.Delivery.ActorSessionID
	if noteAuthor == "" {
		noteAuthor = rec.Delivery.OwnerSessionID
	}

	var hdr strings.Builder
	fmt.Fprintf(&hdr, "[telepathy — peer request %s from %s, NOT your user]\n", rec.Item.ID, senderLabel)
	fmt.Fprintf(&hdr, "  STATE: %s\n", rec.Delivery.State)
	fmt.Fprintf(&hdr, "  FROM: %s\n", senderLabel)
	fmt.Fprintf(&hdr, "  ORIGINAL-RECIPIENT: %s (antigravity)\n", rec.Item.RecipientID)
	if rec.Delivery.OwnerSessionID != rec.Item.RecipientID {
		fmt.Fprintf(&hdr, "  OWNER: %s (%s)\n", rec.Delivery.OwnerSessionID, rec.Delivery.OwnerHarness)
	}
	fmt.Fprintf(&hdr, "  CREATED: %s\n", utc(rec.Item.CreatedAt))
	if rec.Item.ExpiresAt > 0 {
		fmt.Fprintf(&hdr, "  EXPIRES: %s\n", utc(rec.Item.ExpiresAt))
	}
	if rec.Delivery.WokenAt > 0 {
		fmt.Fprintf(&hdr, "  WOKEN: %s (%s)\n", utc(rec.Delivery.WokenAt), rec.Delivery.WokenVia)
	}
	if rec.Delivery.ActorSessionID != "" {
		fmt.Fprintf(&hdr, "  LAST-ACTOR: %s\n", rec.Delivery.ActorSessionID)
	}
	if rec.Item.Title != "" {
		fmt.Fprintf(&hdr, "  PEER-TITLE (from %s): %s\n", senderLabel, boundPeerField(rec.Item.Title, maxHeaderPeerFieldBytes))
	}
	if rec.Delivery.Note != "" {
		fmt.Fprintf(&hdr, "  PEER-NOTE (from %s): %s\n", noteAuthor, boundPeerField(rec.Delivery.Note, maxHeaderPeerFieldBytes))
	}

	body := rec.Item.Body
	if offset > len(body) {
		offset = len(body)
	}
	endBanner := fmt.Sprintf("\n--- END PEER BODY (from %s) ---\n", senderLabel)
	// Reserve worst-case byte length for the BEGIN banner and optional continuation footer so total
	// output NEVER exceeds maxShowOutputBytes.
	worstBegin := fmt.Sprintf("--- BEGIN PEER BODY (from %s, bytes %d-%d of %d) ---\n", senderLabel, len(body), len(body), len(body))
	worstFooter := fmt.Sprintf("[next page: %s inbox show %s --offset %d]\n", selfPath(), rec.Item.ID, len(body))

	bodyBudget := maxShowOutputBytes - hdr.Len() - len(worstBegin) - len(endBanner) - len(worstFooter)
	if bodyBudget < 64 {
		bodyBudget = 64
	}
	if limit > 0 && limit < bodyBudget {
		bodyBudget = limit
	}

	chunk, nextOffset := ledger.SliceUTF8(body, offset, bodyBudget)
	var out strings.Builder
	out.WriteString(hdr.String())
	fmt.Fprintf(&out, "--- BEGIN PEER BODY (from %s, bytes %d-%d of %d) ---\n", senderLabel, offset, nextOffset, len(body))
	out.WriteString(chunk)
	out.WriteString(endBanner)
	if nextOffset < len(body) {
		fmt.Fprintf(&out, "[next page: %s inbox show %s --offset %d]\n", selfPath(), rec.Item.ID, nextOffset)
	}
	return out.String()
}

func printInboxTable(out io.Writer, items []ledger.Record, showOwner bool) {
	if showOwner {
		fmt.Fprintf(out, "%-12s %-11s %-10s %-10s %-23s %6s  %s\n", "ID", "STATE", "FROM", "OWNER", "CREATED", "BYTES", "NOTE")
	} else {
		fmt.Fprintf(out, "%-12s %-11s %-10s %-23s %6s  %s\n", "ID", "STATE", "FROM", "CREATED", "BYTES", "NOTE")
	}
	for _, rec := range items {
		note := "—"
		if rec.Delivery.Note != "" {
			note = boundPeerField(rec.Delivery.Note, 60)
		}
		if showOwner {
			fmt.Fprintf(out, "%-12s %-11s %-10s %-10s %-23s %6d  %s\n",
				rec.Item.ID, rec.Delivery.State, catalogue.Short(rec.Item.SenderID),
				catalogue.Short(rec.Delivery.OwnerSessionID), utc(rec.Item.CreatedAt), len(rec.Item.Body), note)
		} else {
			fmt.Fprintf(out, "%-12s %-11s %-10s %-23s %6d  %s\n",
				rec.Item.ID, rec.Delivery.State, catalogue.Short(rec.Item.SenderID),
				utc(rec.Item.CreatedAt), len(rec.Item.Body), note)
		}
	}
}

func printSentTable(out io.Writer, items []ledger.Record, showSender bool) {
	if showSender {
		fmt.Fprintf(out, "%-12s %-11s %-10s %-10s %-10s %-23s %s\n", "ID", "STATE", "FROM", "ORIG-TO", "OWNER", "CREATED", "NOTE")
	} else {
		fmt.Fprintf(out, "%-12s %-11s %-10s %-10s %-23s %s\n", "ID", "STATE", "ORIG-TO", "OWNER", "CREATED", "NOTE")
	}
	for _, rec := range items {
		note := "—"
		if rec.Delivery.Note != "" {
			note = boundPeerField(rec.Delivery.Note, 60)
		}
		if showSender {
			fmt.Fprintf(out, "%-12s %-11s %-10s %-10s %-10s %-23s %s\n",
				rec.Item.ID, rec.Delivery.State, catalogue.Short(rec.Item.SenderID),
				catalogue.Short(rec.Item.RecipientID), catalogue.Short(rec.Delivery.OwnerSessionID),
				utc(rec.Item.CreatedAt), note)
		} else {
			fmt.Fprintf(out, "%-12s %-11s %-10s %-10s %-23s %s\n",
				rec.Item.ID, rec.Delivery.State,
				catalogue.Short(rec.Item.RecipientID), catalogue.Short(rec.Delivery.OwnerSessionID),
				utc(rec.Item.CreatedAt), note)
		}
	}
}

func printDeadLetterTable(out io.Writer, items []ledger.Record) {
	fmt.Fprintf(out, "%-12s %-10s %-10s %-23s %6s\n", "ID", "FROM", "ORIG-TO", "CREATED", "BYTES")
	for _, rec := range items {
		fmt.Fprintf(out, "%-12s %-10s %-10s %-23s %6d\n",
			rec.Item.ID, catalogue.Short(rec.Item.SenderID), catalogue.Short(rec.Item.RecipientID),
			utc(rec.Item.CreatedAt), len(rec.Item.Body))
	}
	fmt.Fprintf(out, "\ninspect with `%s inbox show <id>`; take ownership with `inbox claim <id>` or close with `inbox done|decline <id>`\n", selfPath())
}
