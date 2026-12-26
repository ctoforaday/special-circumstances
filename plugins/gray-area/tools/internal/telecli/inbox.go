package telecli

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	"github.com/spf13/cobra"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/ledger"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
)

// maxShowOutputBytes bounds the ENTIRE stdout output of `telepathy inbox show <id>` and list
// views, strictly below Antigravity's measured 10,233-byte foreground command truncation boundary.
const maxShowOutputBytes = 10000

const (
	maxListOutputBytes      = 9500
	maxHeaderPeerFieldBytes = 256
	maxDisplayIDBytes       = 128
	maxEchoNoteBytes        = 80
)

func sanitizeSingleLine(s string, maxBytes int) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r == '\r' || r == '\n' || r == '\t' || r == '\u2028' || r == '\u2029' || r == '\u0085':
			b.WriteByte(' ')
		case unicode.IsControl(r):
			// Strip C0 (0x00..0x1F incl. ESC), DEL (0x7F), and C1 (0x80..0x9F incl. U+009B).
		case r == '\u200b' || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0x200e || r == 0x200f:
			// Strip zero-width space and Unicode bidi override/isolate controls.
		default:
			b.WriteRune(r)
		}
	}
	clean := b.String()
	if maxBytes <= 0 || len(clean) <= maxBytes {
		return clean
	}
	suffix := fmt.Sprintf("... [truncated; %d bytes total]", len(clean))
	keep := maxBytes - len(suffix)
	if keep < 16 {
		keep = 16
	}
	chunk, _ := ledger.SliceUTF8(clean, 0, keep)
	return chunk + suffix
}

func validateSessionFlag(sid string) error {
	if sid == "" {
		return nil
	}
	if len(sid) > maxDisplayIDBytes {
		return usagef("--session is too long (%d bytes; max %d)", len(sid), maxDisplayIDBytes)
	}
	for _, r := range sid {
		if unicode.IsControl(r) || r == '\u2028' || r == '\u2029' || r == '\u200b' ||
			(r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) || r == 0x200e || r == 0x200f {
			return usagef("--session contains control characters")
		}
	}
	return nil
}

// inferSessionHarness inspects local Antigravity brain directories and Claude session/transcript
// locations to classify a session id supplied via plain-shell `inbox claim --session <id>`.
func inferSessionHarness(env *Env, sid string) string {
	if sid == "" || strings.ContainsAny(sid, `/\`) {
		return "unknown"
	}
	for _, root := range env.BrainDirs {
		if root == "" {
			continue
		}
		if st, err := os.Stat(filepath.Join(root, sid)); err == nil && st.IsDir() {
			return "antigravity"
		}
	}
	if env.SessionsDir != "" {
		if files, err := catalogue.ReadSessionFiles(env.SessionsDir); err == nil {
			for _, sf := range files {
				if sf.SessionID == sid {
					return "claude"
				}
			}
		}
	}
	if env.ProjectsDir != "" {
		if entries, err := os.ReadDir(env.ProjectsDir); err == nil {
			for _, e := range entries {
				if !e.IsDir() {
					continue
				}
				if _, err := os.Stat(filepath.Join(env.ProjectsDir, e.Name(), sid+".jsonl")); err == nil {
					return "claude"
				}
			}
		}
	}
	return "unknown"
}

func randomBoundary() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "0000000000000000"
	}
	return hex.EncodeToString(b[:])
}

func newInboxCmd(env *Env) *cobra.Command {
	callerIdentity := func() (id, harness string) {
		if cid := env.getenv(peer.EnvConversation); cid != "" {
			return cid, "antigravity"
		}
		if cid := env.getenv("CLAUDE_CODE_SESSION_ID"); cid != "" {
			return cid, "claude"
		}
		return "", ""
	}

	runList := func(cmd *cobra.Command, sessionFlag string, allSessions, sentFlag bool, offset int) error {
		if offset < 0 {
			return usagef("--offset must be non-negative, got %d", offset)
		}
		if allSessions && strings.TrimSpace(sessionFlag) != "" {
			return usagef("--all and --session cannot be used together")
		}
		callerID, _ := callerIdentity()
		sid := strings.TrimSpace(sessionFlag)
		if sid == "" {
			sid = callerID
		}
		if !allSessions && sid == "" {
			return usagef("not inside an agent session — pass --session <id> or --all")
		}
		st, exists, err := env.openLedgerRead()
		if err != nil {
			return err
		}
		out := cmd.OutOrStdout()
		if !exists {
			p, _ := env.ledgerPath()
			if sentFlag {
				fmt.Fprintf(out, "no ledger at %s — no sent peer requests recorded yet\n", p)
			} else {
				fmt.Fprintf(out, "no ledger at %s — no peer requests recorded yet\n", p)
			}
			return nil
		}
		defer st.Close()

		if sentFlag {
			items, err := st.SentList(cmd.Context(), sid, allSessions, env.Now())
			if err != nil {
				return err
			}
			if len(items) == 0 {
				if allSessions {
					fmt.Fprintln(out, "no sent peer requests in the ledger")
				} else {
					fmt.Fprintf(out, "no sent peer requests from session %s\n", sanitizeSingleLine(sid, maxDisplayIDBytes))
				}
				return nil
			}
			printSentTable(out, items, allSessions, offset)
			return nil
		}

		items, err := st.InboxList(cmd.Context(), sid, allSessions, env.Now())
		if err != nil {
			return err
		}
		if len(items) == 0 {
			if allSessions {
				fmt.Fprintln(out, "no open peer requests in the ledger")
			} else {
				fmt.Fprintf(out, "no open peer requests for session %s\n", sanitizeSingleLine(sid, maxDisplayIDBytes))
			}
			return nil
		}
		printInboxTable(out, items, allSessions, offset)
		return nil
	}

	var rootSession string
	var rootAll, rootSent bool
	var rootOffset int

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
current state (or 'unconfirmed' if queueing may or may not have completed —
interrupted before mailbox confirmation or MarkQueued failed). Outside an agent
session, pass --session <id> or --all. List outputs are capped under 10,000
bytes with --offset pagination.

Expired unclosed requests move to the shared dead-letter list and send an
at-most-once dead-letter notice per expiry to the sender (marked dispatched
before transport posting, so a kill between marking and posting, or a failed
reset after transport failure, can drop the notice; inbox --sent remains
authoritative).

Subcommands:
  list                  list open requests (100% read-only; no bodies printed)
  show <id>             print peer-framed metadata and body (<= 10,000 bytes per page,
                        nonce-delimited; 100% read-only; never changes request state)
  dead-letter           list expired unclosed requests available to inspect, claim, or close
  claim <id> [--note]   take ownership of a dead-letter request as acked (restarts 7d deadline;
                        preserves original recipient and prior note author if --note is empty)
  ack <id> [--note]     record that you received and accepted the request
  defer <id> [--note]   defer the request and restart its 7-day deadline from now
  done <id> [--note]    mark the request completed (closes it; anyone may close dead-letter)
  decline <id> [--note] decline the request (closes it; anyone may close dead-letter)

OWNERSHIP & ACCESS. list, --sent, dead-letter, and show are 100% read-only and
never mutate request state. show refuses unrelated agent sessions reading a live
non-dead-letter item (allowed for owner, sender, plain shell, or anyone on
a dead-letter item). ack and defer enforce owner identity and refuse dead-letter
items (use claim first). done and decline enforce owner identity on live items,
allow any caller to close a dead-letter item for everyone, and refuse flipping an
already closed item. An agent session cannot pass --session to act as another
session; a plain shell may pass --session and is recorded as 'shell'.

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
			return runList(cmd, rootSession, rootAll, rootSent, rootOffset)
		},
	}
	cmd.Flags().StringVar(&rootSession, "session", "", "target session id (default: calling agent session)")
	cmd.Flags().BoolVar(&rootAll, "all", false, "include items across all sessions")
	cmd.Flags().BoolVar(&rootSent, "sent", false, "list requests sent by this session (or all with --all)")
	cmd.Flags().IntVar(&rootOffset, "offset", 0, "starting item index for paginated list output")

	var listSession string
	var listAll, listSent bool
	var listOffset int
	listCmd := &cobra.Command{
		Use:   "list",
		Short: "list open peer requests for this session (read-only)",
		Long:  "Lists open peer requests (pending, acked, deferred) as compact one-line summaries (no bodies, no state changes, capped under 10,000 bytes). Never creates ledger.db when absent.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return runList(cmd, listSession, listAll, listSent, listOffset)
		},
	}
	listCmd.Flags().StringVar(&listSession, "session", "", "target session id (default: calling agent session)")
	listCmd.Flags().BoolVar(&listAll, "all", false, "include items across all sessions")
	listCmd.Flags().BoolVar(&listSent, "sent", false, "list requests sent by this session (or all with --all)")
	listCmd.Flags().IntVar(&listOffset, "offset", 0, "starting item index for paginated list output")

	var dlOffset int
	deadLetterCmd := &cobra.Command{
		Use:   "dead-letter",
		Short: "list expired unclosed peer requests available to inspect, claim, or close",
		Long:  "Lists all requests in the shared dead-letter list (including expired open items not yet swept), capped under 10,000 bytes with --offset pagination. 100% read-only; never creates ledger.db when absent.",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if dlOffset < 0 {
				return usagef("--offset must be non-negative, got %d", dlOffset)
			}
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
			printDeadLetterTable(out, items, dlOffset)
			return nil
		},
	}
	deadLetterCmd.Flags().IntVar(&dlOffset, "offset", 0, "starting item index for paginated dead-letter output")

	var showOffset int
	showCmd := &cobra.Command{
		Use:   "show <id>",
		Short: "print peer-framed metadata and UTF-8-paginated body for one request (read-only)",
		Long: `Prints peer-framed metadata and a rune-boundary-safe page of the request body.
The entire stdout output (framing, metadata, sanitized/bounded ids, title, note,
raw verbatim body slice, nonce-delimited banners, and continuation footer) is
strictly capped at 10,000 bytes (below Antigravity's 10,233-byte foreground
command truncation boundary) so consecutive pages concatenate byte-for-byte back
to the exact body. 100% read-only: never creates ledger.db and never transitions
request state.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if showOffset < 0 {
				return usagef("--offset must be non-negative, got %d", showOffset)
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
			// Access check: allowed for owner, sender, plain shell (callerID == ""),
			// or anyone when item is dead_letter. Unrelated agent sessions are refused.
			callerID, _ := callerIdentity()
			if callerID != "" &&
				rec.Delivery.State != ledger.StateDeadLetter &&
				callerID != rec.Delivery.OwnerSessionID &&
				callerID != rec.Item.SenderID {
				return fmt.Errorf("item %s belongs to session %s (sender %s), not %s",
					rec.Item.ID, sanitizeSingleLine(rec.Delivery.OwnerSessionID, maxDisplayIDBytes),
					sanitizeSingleLine(rec.Item.SenderID, maxDisplayIDBytes),
					sanitizeSingleLine(callerID, maxDisplayIDBytes))
			}
			page := formatShowPage(rec, showOffset)
			_, err = io.WriteString(cmd.OutOrStdout(), page)
			return err
		},
	}
	showCmd.Flags().IntVar(&showOffset, "offset", 0, "byte offset into body for paginated reading")

	var claimSession, claimNote string
	claimCmd := &cobra.Command{
		Use:   "claim <id>",
		Short: "claim a dead-letter request as your own (acked, 7d deadline)",
		Long:  "Transfers ownership of a dead-letter request to the calling session as acked, restarting the 7-day expiry deadline while preserving the immutable original recipient. Refuses non-dead-letter items.",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			sid := strings.TrimSpace(claimSession)
			if err := validateSessionFlag(sid); err != nil {
				return err
			}
			callerID, callerHarness := callerIdentity()
			if callerID != "" && sid != "" && sid != callerID {
				return fmt.Errorf("session %s cannot pass --session %s to claim as another session",
					sanitizeSingleLine(callerID, maxDisplayIDBytes), sanitizeSingleLine(sid, maxDisplayIDBytes))
			}
			realActor := callerID
			ownerID := callerID
			ownerHarness := callerHarness
			if callerID == "" {
				realActor = "shell"
				if sid == "" {
					return usagef("not inside an agent session — pass --session <id>")
				}
				ownerID = sid
				ownerHarness = inferSessionHarness(env, sid)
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
			now := env.Now()
			rec, err := st.Claim(cmd.Context(), args[0], ownerID, ownerHarness, realActor, claimNote, now)
			if err != nil {
				return mapLedgerErr(err)
			}
			if owed, rerr := st.ReapDeadLetters(cmd.Context(), now); rerr == nil && len(owed) > 0 {
				ledger.DispatchDeadLetterNotices(cmd.Context(), st, owed, env.dispatchEnv())
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "%s -> claimed (state: acked, owner: %s, actor: %s, original recipient: %s, expires: %s)\n",
				rec.Item.ID, sanitizeSingleLine(rec.Delivery.OwnerSessionID, maxDisplayIDBytes),
				sanitizeSingleLine(rec.Delivery.ActorSessionID, maxDisplayIDBytes),
				sanitizeSingleLine(rec.Item.RecipientID, maxDisplayIDBytes), utc(rec.Item.ExpiresAt))
			if ownerHarness != "antigravity" {
				fmt.Fprintln(out, "  note: turn-start reminder pointers run on Antigravity only; track via inbox")
			}
			return nil
		},
	}
	claimCmd.Flags().StringVar(&claimSession, "session", "", "owner session id (for plain shell operator use only)")
	claimCmd.Flags().StringVar(&claimNote, "note", "", "optional intake note stored with the claim")

	newTransitionCmd := func(verb string, target ledger.State, short, long string) *cobra.Command {
		var sessionFlag, note string
		sub := &cobra.Command{
			Use:   verb + " <id>",
			Short: short,
			Long:  long,
			Args:  cobra.ExactArgs(1),
			RunE: func(cmd *cobra.Command, args []string) error {
				sid := strings.TrimSpace(sessionFlag)
				if err := validateSessionFlag(sid); err != nil {
					return err
				}
				callerID, _ := callerIdentity()
				if callerID != "" && sid != "" && sid != callerID {
					return fmt.Errorf("session %s cannot pass --session %s to act as another session",
						sanitizeSingleLine(callerID, maxDisplayIDBytes), sanitizeSingleLine(sid, maxDisplayIDBytes))
				}
				expectedOwner := callerID
				realActor := callerID
				if callerID == "" {
					realActor = "shell"
					expectedOwner = sid
					if expectedOwner == "" && target != ledger.StateDone && target != ledger.StateDeclined {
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
				now := env.Now()
				updated, err := st.SetState(cmd.Context(), args[0], expectedOwner, realActor, target, note, now)
				if err != nil {
					return mapLedgerErr(err)
				}
				if target == ledger.StateDone || target == ledger.StateDeclined {
					if owed, rerr := st.ReapDeadLetters(cmd.Context(), now); rerr == nil && len(owed) > 0 {
						ledger.DispatchDeadLetterNotices(cmd.Context(), st, owed, env.dispatchEnv())
					}
				}
				out := cmd.OutOrStdout()
				var extra []string
				if target == ledger.StateDeferred && updated.Item.ExpiresAt > 0 {
					extra = append(extra, "expires: "+utc(updated.Item.ExpiresAt))
				}
				if updated.Delivery.Note != "" {
					author := sanitizeSingleLine(updated.Delivery.NoteAuthor, maxDisplayIDBytes)
					if author == "" {
						author = sanitizeSingleLine(updated.Delivery.ActorSessionID, maxDisplayIDBytes)
					}
					extra = append(extra, fmt.Sprintf("note (by %s): %s", catalogue.Short(author), sanitizeSingleLine(updated.Delivery.Note, maxEchoNoteBytes)))
				}
				if len(extra) > 0 {
					fmt.Fprintf(out, "%s -> %s (actor %s; %s)\n",
						updated.Item.ID, updated.Delivery.State, sanitizeSingleLine(realActor, maxDisplayIDBytes), strings.Join(extra, "; "))
				} else {
					fmt.Fprintf(out, "%s -> %s (actor %s)\n",
						updated.Item.ID, updated.Delivery.State, sanitizeSingleLine(realActor, maxDisplayIDBytes))
				}
				return nil
			},
		}
		sub.Flags().StringVar(&sessionFlag, "session", "", "owner session id (for plain shell operator use only)")
		sub.Flags().StringVar(&note, "note", "", "optional intake note stored with the state transition")
		return sub
	}

	cmd.AddCommand(
		listCmd,
		showCmd,
		deadLetterCmd,
		claimCmd,
		newTransitionCmd("ack", ledger.StateAcked, "acknowledge receipt of a peer request",
			"Transitions a peer request's delivery state to acked for its owner (refuses dead-letter items, closed items, and other sessions' items)."),
		newTransitionCmd("defer", ledger.StateDeferred, "defer a peer request and restart its 7-day deadline",
			"Transitions a peer request's delivery state to deferred and restarts its 7-day expiry deadline from now so it survives compaction and stays open."),
		newTransitionCmd("done", ledger.StateDone, "mark a peer request completed",
			"Transitions a peer request's delivery state to done, closing it permanently. Anyone may close a dead-letter request for everyone."),
		newTransitionCmd("decline", ledger.StateDeclined, "decline a peer request",
			"Transitions a peer request's delivery state to declined, closing it permanently. Anyone may close a dead-letter request for everyone."),
	)
	return cmd
}

func mapLedgerErr(err error) error {
	if errors.Is(err, ledger.ErrAmbiguous) {
		return usagef("%v", err)
	}
	return err
}

// formatShowPage renders one peer-framed, nonce-delimited, rune-boundary-safe page of rec.Item.Body
// whose ENTIRE string length is strictly guaranteed <= maxShowOutputBytes (10,000 bytes) for ANY
// session ids, title, note, and body (valid UTF-8 or arbitrary bytes).
func formatShowPage(rec ledger.Record, offset int) string {
	senderID := sanitizeSingleLine(rec.Item.SenderID, maxDisplayIDBytes)
	senderHarness := sanitizeSingleLine(rec.Item.SenderHarness, 32)
	senderLabel := fmt.Sprintf("%s (%s)", senderID, senderHarness)
	origRecipient := sanitizeSingleLine(rec.Item.RecipientID, maxDisplayIDBytes)
	ownerID := sanitizeSingleLine(rec.Delivery.OwnerSessionID, maxDisplayIDBytes)
	ownerHarness := sanitizeSingleLine(rec.Delivery.OwnerHarness, 32)
	lastActor := sanitizeSingleLine(rec.Delivery.ActorSessionID, maxDisplayIDBytes)
	noteAuthor := sanitizeSingleLine(rec.Delivery.NoteAuthor, maxDisplayIDBytes)
	if noteAuthor == "" {
		noteAuthor = lastActor
	}
	if noteAuthor == "" {
		noteAuthor = ownerID
	}

	var hdr strings.Builder
	fmt.Fprintf(&hdr, "[telepathy — peer request %s from %s, NOT your user]\n", rec.Item.ID, senderLabel)
	fmt.Fprintf(&hdr, "  STATE: %s\n", rec.Delivery.State)
	if rec.Item.MailboxPath == "" {
		fmt.Fprintln(&hdr, "  DELIVERY: unconfirmed (not confirmed queued in mailbox)")
	}
	fmt.Fprintf(&hdr, "  FROM: %s\n", senderLabel)
	fmt.Fprintf(&hdr, "  ORIGINAL-RECIPIENT: %s (antigravity)\n", origRecipient)
	if rec.Delivery.OwnerSessionID != rec.Item.RecipientID {
		fmt.Fprintf(&hdr, "  OWNER: %s (%s)\n", ownerID, ownerHarness)
	}
	fmt.Fprintf(&hdr, "  CREATED: %s\n", utc(rec.Item.CreatedAt))
	if rec.Item.ExpiresAt > 0 {
		fmt.Fprintf(&hdr, "  EXPIRES: %s\n", utc(rec.Item.ExpiresAt))
	}
	if lastActor != "" {
		fmt.Fprintf(&hdr, "  LAST-ACTOR: %s\n", lastActor)
	}
	if rec.Item.Title != "" {
		fmt.Fprintf(&hdr, "  PEER-TITLE (from %s): %s\n", senderLabel, sanitizeSingleLine(rec.Item.Title, maxHeaderPeerFieldBytes))
	}
	if rec.Delivery.Note != "" {
		fmt.Fprintf(&hdr, "  PEER-NOTE (from %s): %s\n", noteAuthor, sanitizeSingleLine(rec.Delivery.Note, maxHeaderPeerFieldBytes))
	}

	body := rec.Item.Body
	if offset > len(body) {
		offset = len(body)
	}
	boundary := randomBoundary()
	endBanner := fmt.Sprintf("\n--- END PEER BODY [boundary=%s] (from %s) ---\n", boundary, senderLabel)
	worstBegin := fmt.Sprintf("--- BEGIN PEER BODY [boundary=%s] (from %s, bytes %d-%d of %d, raw verbatim) ---\n",
		boundary, senderLabel, len(body), len(body), len(body))
	worstFooter := fmt.Sprintf("[next page: %s inbox show %s --offset %d]\n", selfPath(), rec.Item.ID, len(body))

	bodyBudget := maxShowOutputBytes - hdr.Len() - len(worstBegin) - len(endBanner) - len(worstFooter)
	if bodyBudget < 1 {
		bodyBudget = 1
	}

	chunk, nextOffset := ledger.SliceUTF8(body, offset, bodyBudget)
	var out strings.Builder
	out.WriteString(hdr.String())
	fmt.Fprintf(&out, "--- BEGIN PEER BODY [boundary=%s] (from %s, bytes %d-%d of %d, raw verbatim) ---\n",
		boundary, senderLabel, offset, nextOffset, len(body))
	out.WriteString(chunk)
	out.WriteString(endBanner)
	if nextOffset < len(body) {
		fmt.Fprintf(&out, "[next page: %s inbox show %s --offset %d]\n", selfPath(), rec.Item.ID, nextOffset)
	}
	return out.String()
}

func formatListNote(rec ledger.Record) string {
	if rec.Delivery.Note == "" {
		return "—"
	}
	author := sanitizeSingleLine(rec.Delivery.NoteAuthor, maxDisplayIDBytes)
	if author == "" {
		author = sanitizeSingleLine(rec.Delivery.ActorSessionID, maxDisplayIDBytes)
	}
	if author == "" {
		author = sanitizeSingleLine(rec.Delivery.OwnerSessionID, maxDisplayIDBytes)
	}
	return fmt.Sprintf("by %s: %s", catalogue.Short(author), sanitizeSingleLine(rec.Delivery.Note, 60))
}

func printInboxTable(out io.Writer, items []ledger.Record, showOwner bool, offset int) {
	if offset >= len(items) {
		fmt.Fprintf(out, "offset %d is past the %d open peer request(s)\n", offset, len(items))
		return
	}
	var buf strings.Builder
	if showOwner {
		fmt.Fprintf(&buf, "%-12s %-11s %-10s %-10s %-23s %6s  %s\n", "ID", "STATE", "FROM", "OWNER", "CREATED", "BYTES", "NOTE")
	} else {
		fmt.Fprintf(&buf, "%-12s %-11s %-10s %-23s %6s  %s\n", "ID", "STATE", "FROM", "CREATED", "BYTES", "NOTE")
	}
	shown := 0
	for i := offset; i < len(items); i++ {
		rec := items[i]
		var line string
		if showOwner {
			line = fmt.Sprintf("%-12s %-11s %-10s %-10s %-23s %6d  %s\n",
				rec.Item.ID, rec.Delivery.State, catalogue.Short(sanitizeSingleLine(rec.Item.SenderID, maxDisplayIDBytes)),
				catalogue.Short(sanitizeSingleLine(rec.Delivery.OwnerSessionID, maxDisplayIDBytes)),
				utc(rec.Item.CreatedAt), len(rec.Item.Body), formatListNote(rec))
		} else {
			line = fmt.Sprintf("%-12s %-11s %-10s %-23s %6d  %s\n",
				rec.Item.ID, rec.Delivery.State, catalogue.Short(sanitizeSingleLine(rec.Item.SenderID, maxDisplayIDBytes)),
				utc(rec.Item.CreatedAt), len(rec.Item.Body), formatListNote(rec))
		}
		if shown > 0 && buf.Len()+len(line) > maxListOutputBytes {
			break
		}
		buf.WriteString(line)
		shown++
	}
	if next := offset + shown; next < len(items) {
		fmt.Fprintf(&buf, "\n[showing %d-%d of %d open request(s); pass --offset %d for more]\n", offset+1, next, len(items), next)
	}
	_, _ = io.WriteString(out, buf.String())
}

func printSentTable(out io.Writer, items []ledger.Record, showSender bool, offset int) {
	if offset >= len(items) {
		fmt.Fprintf(out, "offset %d is past the %d sent peer request(s)\n", offset, len(items))
		return
	}
	var buf strings.Builder
	if showSender {
		fmt.Fprintf(&buf, "%-12s %-11s %-10s %-10s %-10s %-23s %s\n", "ID", "STATE", "FROM", "ORIG-TO", "OWNER", "CREATED", "NOTE")
	} else {
		fmt.Fprintf(&buf, "%-12s %-11s %-10s %-10s %-23s %s\n", "ID", "STATE", "ORIG-TO", "OWNER", "CREATED", "NOTE")
	}
	shown := 0
	for i := offset; i < len(items); i++ {
		rec := items[i]
		stateLabel := string(rec.Delivery.State)
		if rec.Item.MailboxPath == "" && rec.Delivery.State == ledger.StatePending {
			stateLabel = "unconfirmed"
		}
		var line string
		if showSender {
			line = fmt.Sprintf("%-12s %-11s %-10s %-10s %-10s %-23s %s\n",
				rec.Item.ID, stateLabel,
				catalogue.Short(sanitizeSingleLine(rec.Item.SenderID, maxDisplayIDBytes)),
				catalogue.Short(sanitizeSingleLine(rec.Item.RecipientID, maxDisplayIDBytes)),
				catalogue.Short(sanitizeSingleLine(rec.Delivery.OwnerSessionID, maxDisplayIDBytes)),
				utc(rec.Item.CreatedAt), formatListNote(rec))
		} else {
			line = fmt.Sprintf("%-12s %-11s %-10s %-10s %-23s %s\n",
				rec.Item.ID, stateLabel,
				catalogue.Short(sanitizeSingleLine(rec.Item.RecipientID, maxDisplayIDBytes)),
				catalogue.Short(sanitizeSingleLine(rec.Delivery.OwnerSessionID, maxDisplayIDBytes)),
				utc(rec.Item.CreatedAt), formatListNote(rec))
		}
		if shown > 0 && buf.Len()+len(line) > maxListOutputBytes {
			break
		}
		buf.WriteString(line)
		shown++
	}
	if next := offset + shown; next < len(items) {
		fmt.Fprintf(&buf, "\n[showing %d-%d of %d sent request(s); pass --offset %d for more]\n", offset+1, next, len(items), next)
	}
	_, _ = io.WriteString(out, buf.String())
}

func printDeadLetterTable(out io.Writer, items []ledger.Record, offset int) {
	if offset >= len(items) {
		fmt.Fprintf(out, "offset %d is past the %d dead-letter peer request(s)\n", offset, len(items))
		return
	}
	var buf strings.Builder
	fmt.Fprintf(&buf, "%-12s %-10s %-10s %-23s %6s\n", "ID", "FROM", "ORIG-TO", "CREATED", "BYTES")
	shown := 0
	for i := offset; i < len(items); i++ {
		rec := items[i]
		line := fmt.Sprintf("%-12s %-10s %-10s %-23s %6d\n",
			rec.Item.ID,
			catalogue.Short(sanitizeSingleLine(rec.Item.SenderID, maxDisplayIDBytes)),
			catalogue.Short(sanitizeSingleLine(rec.Item.RecipientID, maxDisplayIDBytes)),
			utc(rec.Item.CreatedAt), len(rec.Item.Body))
		if shown > 0 && buf.Len()+len(line) > maxListOutputBytes {
			break
		}
		buf.WriteString(line)
		shown++
	}
	if next := offset + shown; next < len(items) {
		fmt.Fprintf(&buf, "\n[showing %d-%d of %d dead-letter request(s); pass --offset %d for more]\n", offset+1, next, len(items), next)
	}
	fmt.Fprintf(&buf, "\ninspect with `%s inbox show <id>`; take ownership with `inbox claim <id>` or close with `inbox done|decline <id>`\n", selfPath())
	_, _ = io.WriteString(out, buf.String())
}
