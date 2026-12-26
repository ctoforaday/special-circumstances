package telecli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
	"github.com/ctoforaday/special-circumstances/shared/agydaemon"
)

// bringBack is how long a restarted Remote Control server brings its own sessions back for: "about
// four hours after the server stopped" (https://code.claude.com/docs/en/remote-control). Neither
// the real daemon nor the limit itself was measured here, which is why every sentence built on it
// says "~4 h".
const bringBack = 4 * time.Hour

// errBootUnmeasured is --lost's refusal: without a boot there is no restart to measure from, and a
// guessed one would list the wrong sessions with the same confidence as the right ones.
var errBootUnmeasured = errors.New("boot time not measurable here — pass --boot")

func newAgentsCmd(env *Env) *cobra.Command {
	var lostOnly bool
	var window time.Duration
	var bootFlag int64
	c := &cobra.Command{
		Use:   "agents",
		Short: "who is running, in which worktree, doing what — after a restart, what it cut off — and which Antigravity conversations have mail waiting",
		Long: `Lists every session the client currently advertises, with its liveness, how much it
has done and what it did last — and below them, the sessions the last restart cut off.
When an Antigravity conversation has an annotation file, its current title is shown
beside its id (display only; Claude rows leave it blank).

Liveness comes from the client's session files and /proc, never from the store: a
transcript cannot say whether the process that wrote it is still there. 'live',
'ended' and 'unknown' are MEASURED, and 'unknown' is a third answer and not a
synonym for 'ended'.

'lost' is INFERRED, from the store and the boot time. A session is lost when its
last sign of life — its newest act, word or thought, in transcript time — precedes
the boot, lies within --window of the newest activity before the boot, was not
closed by the catalogue between that activity and the boot, and is not 'live'. An
advertised session that reads 'ended' and meets that test is listed once, as
'lost'; an 'unknown' one is never 'lost'. The list is candidates for a human: a
session that exited cleanly after the last closure sweep reads the same, and the
resume attempt is the check.

--lost prints only those, one block each: where to resume from, the cloud id when
capture recorded one, the last sign of life, the session's last recorded
permission mode, and the commands that bring it back in that mode. The boot is
/proc/stat's btime on Linux; elsewhere --lost refuses unless --boot is given.

Below the sessions, 'waiting for Antigravity' lists every Antigravity conversation
whose mailbox holds a message its client has not read — running or not, however
old, whatever --window says: a message telepathy send QUEUED waits there until the
conversation's next turn. Each row counts the messages, gives the oldest one's time,
and marks those this session sent ('yours') and those sent from outside any agent
session ('from a shell'). agy's own notices are counted apart, as '+N agy notices',
and so are the wake messages telepathy sends, as '+N wakes': neither is mail.
Once a conversation holds as many unread wakes as agy-wake allows, its row adds
'no more at daemon start': its turns fail before they read the mailbox, and only a
new message telepathy send queues wakes it again.
A message leaves the list when the client reads it: the client's own record, the
same whether or not the recipient runs telepathy. The client records no time of
reading, so none is shown. A message whose file is missing or does not parse is
counted as unreadable, never dropped; a directory that cannot be listed is said to
be unmeasured, never shown as an empty list. --lost does not print it.

Below that, when ledger.db exists and holds open or dead-letter requests for
Antigravity recipients, 'open in ledger' summarizes each owner's open durable
requests (pending, acked, deferred) and 'dead-letter in ledger' reports how many
expired unclosed requests await inspection via ` + selfPath() + ` inbox dead-letter.
Read-only: never creates ledger.db when absent. --lost does not print it.

Last, when this box's Antigravity daemon carries the drop-in agy-provision writes,
and the program that drop-in runs agy-wake with is not at the path it names, or is
not an executable file, it says so and names the remedy: the daemon then starts
without waking any conversation, and systemd reports nothing, because the line is
optional. A drop-in that cannot be read, that holds no agy-wake line, or whose
program cannot be checked is said to be unmeasured, and so is every drop-in under a
$XDG_CONFIG_HOME other than ~/.config, where agy-provision writes none. No drop-in
prints nothing. --lost does not print it either.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if window <= 0 {
				return usagef("--window must be a positive duration, got %s", window)
			}
			if bootFlag < 0 {
				return usagef("--boot is a Unix time in seconds, got %d", bootFlag)
			}
			db, err := env.openRead(cmd.ErrOrStderr())
			if err != nil {
				return err
			}
			defer db.Close()
			// The boot is resolved only AFTER the store opened, so a missing store is still the one
			// sentence it has always been, and an Env without a Boot never reaches it.
			boot, source, measured := env.boot(bootFlag)
			if lostOnly && !measured {
				return errBootUnmeasured
			}
			rows, err := catalogue.Agents(cmd.Context(), db, env.SessionsDir, env.BrainDirs)
			if err != nil {
				return err
			}
			var rep catalogue.LostReport
			if measured {
				// ONLY `live` EXCLUDES, and `unknown` is not ours to judge. An `ended` advertisement
				// is exactly what a SIGKILL or a crash leaves behind, so it stays a candidate.
				exclude := map[string]bool{}
				for _, a := range rows {
					if a.Liveness != catalogue.Ended {
						exclude[a.SessionID] = true
					}
				}
				if rep, err = catalogue.FindLost(cmd.Context(), db, boot, window, exclude); err != nil {
					return err
				}
			}
			out := cmd.OutOrStdout()
			if lostOnly {
				printLost(out, env, rep, source)
				return nil
			}
			printAgents(out, env, rows, rep, measured)
			return nil
		},
	}
	c.Flags().BoolVar(&lostOnly, "lost", false,
		"print only the sessions the last restart cut off, each with the commands that bring it back")
	c.Flags().DurationVar(&window, "window", 48*time.Hour,
		"how long before the newest pre-boot activity a session may have gone quiet and still be listed")
	c.Flags().Int64Var(&bootFlag, "boot", 0,
		"the boot to measure from, in Unix seconds (default /proc/stat's btime, on Linux only)")
	return c
}

// boot resolves the boot a restart is measured from: --boot when given, else Env.Boot.
func (e *Env) boot(flag int64) (at int64, source string, ok bool) {
	if flag > 0 {
		return flag, "--boot", true
	}
	if e.Boot == nil {
		return 0, "", false
	}
	at, ok = e.Boot()
	return at, "/proc/stat", ok
}

func printAgents(out io.Writer, env *Env, rows []catalogue.Agent, rep catalogue.LostReport, measured bool) {
	lost := map[string]bool{}
	for _, l := range rep.Lost {
		lost[l.SessionID] = true
	}
	// AN ENDED ADVERTISEMENT THAT IS ALSO LOST IS SHOWN ONCE, as lost, where its commands are.
	var shown []catalogue.Agent
	for _, a := range rows {
		if a.Liveness == catalogue.Ended && lost[a.SessionID] {
			continue
		}
		shown = append(shown, a)
	}
	sort.Slice(shown, func(i, j int) bool {
		if shown[i].LastAt != shown[j].LastAt {
			return shown[i].LastAt > shown[j].LastAt
		}
		return shown[i].SessionID < shown[j].SessionID // a stable order for equal clocks
	})
	switch {
	case len(rows) == 0:
		// NOT an empty table. The client writes a session file per live session, so none means
		// nothing is running — a different fact from a store with no rows, and said in words.
		// With lost rows present it is printed ABOVE them, and stays true of advertised sessions.
		fmt.Fprintf(out, "no sessions are advertised in %s — nothing is running on this box\n", env.SessionsDir)
	case len(shown) == 0:
		// Every advertisement reads `ended` and moved below — what a crash leaves. "Nothing is
		// advertised" would be false: the files are there.
		fmt.Fprintf(out, "%d session file(s) are advertised and none is live — each was cut off by the restart and is listed below as lost\n", len(rows))
	}
	if len(shown) > 0 || len(rep.Lost) > 0 {
		titles := map[string]string{}
		hasTitles := false
		for _, a := range shown {
			if t := env.agyTitle(a.SessionID); t != "" {
				titles[a.SessionID] = t
				hasTitles = true
			}
		}
		for _, l := range rep.Lost {
			if t := env.agyTitle(l.SessionID); t != "" {
				titles[l.SessionID] = t
				hasTitles = true
			}
		}
		titleWidth := len("TITLE")
		for _, t := range titles {
			if n := len([]rune(t)); n > titleWidth {
				titleWidth = n
			}
		}
		if titleWidth > 48 {
			titleWidth = 48
		}
		if hasTitles {
			fmt.Fprintf(out, "%-10s %-8s %7s  %-14s %-*s  %s\n", "SESSION", "STATE", "ACTS", "LAST", titleWidth, "TITLE", "CWD")
		} else {
			fmt.Fprintf(out, "%-10s %-8s %7s  %-14s %s\n", "SESSION", "STATE", "ACTS", "LAST", "CWD")
		}
		for _, a := range shown {
			if hasTitles {
				fmt.Fprintf(out, "%-10s %-8s %7d  %-14s %-*s  %s\n",
					catalogue.Short(a.SessionID), a.Liveness, a.Acts, env.last(a.LastTool, a.LastAt), titleWidth, formatAgentTitle(titles[a.SessionID], titleWidth), a.CWD)
			} else {
				fmt.Fprintf(out, "%-10s %-8s %7d  %-14s %s\n",
					catalogue.Short(a.SessionID), a.Liveness, a.Acts, env.last(a.LastTool, a.LastAt), a.CWD)
			}
		}
		for _, l := range rep.Lost {
			if hasTitles {
				fmt.Fprintf(out, "%-10s %-8s %7d  %-14s %-*s  %s\n",
					catalogue.Short(l.SessionID), "lost", l.Acts, env.last(l.LastTool, l.LastToolAt), titleWidth, formatAgentTitle(titles[l.SessionID], titleWidth), resumeFrom(l))
			} else {
				fmt.Fprintf(out, "%-10s %-8s %7d  %-14s %s\n",
					catalogue.Short(l.SessionID), "lost", l.Acts, env.last(l.LastTool, l.LastToolAt), resumeFrom(l))
			}
		}
	}
	for _, a := range shown {
		if a.Liveness == catalogue.Unknown {
			fmt.Fprintln(out, "\n  `unknown` means liveness could not be established — a foreign pid namespace, "+
				"or a platform where this is not implemented. It is not `ended`.")
			break
		}
	}
	if len(rep.Lost) > 0 {
		fmt.Fprintf(out, "\n  `lost` is inferred, not measured: last active before the boot at %s and not seen to end. "+
			"`%s agents --lost` prints each with the commands that bring it back.\n", utc(rep.Boot), selfPath())
	}
	if !measured {
		fmt.Fprintf(out, "\n  %v to list the sessions a restart cut off.\n", errBootUnmeasured)
	}
	printWaiting(out, env)
	printLedger(out, env)
	printWakeOff(out, env)
}

// printWakeOff says when the daemon's drop-in runs agy-wake from a program that cannot run there:
// every daemon start then wakes nobody, silently, and the conversations in 'waiting for
// Antigravity' wait for their own next turn. It prints nothing when no drop-in is provisioned, and
// says the drop-in is not measured wherever it could not look.
func printWakeOff(out io.Writer, env *Env) {
	if env.goos() != "linux" {
		// agy-provision provisions on Linux only: elsewhere there is no drop-in to read.
		return
	}
	if why := env.daemonFilesElsewhere(); why != "" {
		fmt.Fprintf(out, "\nagy-wake not measured: %s; ask again with $XDG_CONFIG_HOME unset\n", why)
		return
	}
	if env.DropInDir == "" {
		// No configuration directory: agy-provision refuses an empty drop-in directory, so there is
		// nothing it could have written.
		return
	}
	dropIn := filepath.Join(env.DropInDir, agydaemon.DropInName)
	b, err := os.ReadFile(dropIn)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return
	case err != nil:
		fmt.Fprintf(out, "\nagy-wake not measured: the daemon's drop-in %s cannot be read (%v)\n", dropIn, err)
		return
	}
	program, ok := agydaemon.WakeProgram(string(b))
	if !ok {
		fmt.Fprintf(out, "\nagy-wake not measured: the daemon's drop-in %s holds no %s<program>%s<file> line\n", dropIn, agydaemon.WakeLine, agydaemon.WakeArgs)
		return
	}
	state, err := stateOfProgram(program)
	switch {
	case err != nil:
		fmt.Fprintf(out, "\nagy-wake not measured: the daemon's drop-in %s runs %s, which cannot be checked (%v)\n", dropIn, program, err)
		return
	case state == programRuns:
		return
	}
	fmt.Fprintf(out, "\nagy-wake is OFF: the daemon's drop-in %s runs %s after each start, and %s, so no daemon start wakes a conversation with mail waiting\n", dropIn, program, programFault(state))
	if program == env.AgyTelepathy {
		// Provisioning again writes this same path: the program is what is wrong, not the drop-in.
		// Whether a reinstall puts the program back at this path is the install's to say, so the
		// remedy ends in asking again rather than in a promise.
		fmt.Fprintf(out, "  the drop-in runs agy's install of telepathy: install gray-area into Antigravity again, then ask %s agents again, which says whether the drop-in still names a program that cannot run\n", selfPath())
		return
	}
	if agy, err := stateOfProgram(env.AgyTelepathy); err != nil || agy != programRuns {
		fault := "it cannot be checked"
		if err == nil {
			fault = programFault(agy)
		}
		fmt.Fprintf(out, "  agy's install of telepathy cannot run either: it belongs at %s, and %s; install gray-area into Antigravity again, then the human runs %s agy-provision, which writes the drop-in with that path, and restarts the daemon\n", env.AgyTelepathy, fault, selfPath())
		return
	}
	fmt.Fprintf(out, "  agy's install of telepathy is at %s: the human runs %s agy-provision, which writes the drop-in with that path, then restarts the daemon\n", env.AgyTelepathy, selfPath())
}

// programFault is what is wrong at a program's path, for a state other than programRuns.
func programFault(state programState) string {
	if state == programNotExecutable {
		return "what is at that path is not an executable file"
	}
	return "nothing is at that path"
}

// printWaiting is the 'waiting for Antigravity' section: every conversation whose mailbox holds a
// message its client has not read, by the client's own undelivered markers.
func printWaiting(out io.Writer, env *Env) {
	waiting, errs := peer.ScanMailboxes(env.BrainDirs, senderID(env))
	fmt.Fprintln(out)
	if len(waiting) == 0 && len(errs) == 0 {
		fmt.Fprintln(out, "no Antigravity conversation has a message waiting in its mailbox")
		return
	}
	if len(waiting) > 0 {
		fmt.Fprintln(out, "waiting for Antigravity — messages in a conversation's mailbox that its client has not read:")
		fmt.Fprintf(out, "%-10s %7s  %-23s  %s\n", "SESSION", "WAITING", "OLDEST", "NOTE")
		for _, w := range waiting {
			oldest := "—"
			if !w.Oldest.IsZero() {
				oldest = utc(w.Oldest.Unix())
			}
			notices := "+%d agy notices"
			if w.Notices == 1 {
				notices = "+%d agy notice"
			}
			wakes := "+%d wakes"
			switch {
			case w.Wakes >= peer.MaxUnreadWakes:
				wakes = "+%d wakes, no more at daemon start"
			case w.Wakes == 1:
				wakes = "+%d wake"
			}
			var note []string
			for _, n := range []struct {
				count int
				label string
			}{{w.Yours, "%d yours"}, {w.FromShell, "%d from a shell"}, {w.Unreadable, "%d unreadable"}, {w.Notices, notices}, {w.Wakes, wakes}} {
				if n.count > 0 {
					note = append(note, fmt.Sprintf(n.label, n.count))
				}
			}
			if len(note) == 0 {
				note = []string{"—"}
			}
			fmt.Fprintf(out, "%-10s %7d  %-23s  %s\n", catalogue.Short(w.Conversation), w.Messages, oldest, strings.Join(note, ", "))
		}
	}
	for _, err := range errs {
		fmt.Fprintf(out, "waiting messages not measured: %v\n", err)
	}
}

// printLedger prints open and dead-letter peer requests from ledger.db (strictly read-only;
// never creates ledger.db when absent).
func printLedger(out io.Writer, env *Env) {
	st, exists, err := env.openLedgerRead()
	if err != nil {
		fmt.Fprintf(out, "\nledger requests not measured: %v\n", err)
		return
	}
	if !exists {
		return
	}
	defer st.Close()
	ctx := context.Background()
	now := env.Now()
	caller, _ := senderIdentity(env)
	waiting, wErr := st.WaitingCounts(ctx, caller, now)
	dead, dErr := st.DeadLetterList(ctx, now)
	if wErr != nil {
		fmt.Fprintf(out, "\nledger requests not measured: %v\n", wErr)
		return
	}
	if dErr != nil {
		fmt.Fprintf(out, "\nledger dead-letter requests not measured: %v\n", dErr)
	}
	if len(waiting) == 0 && len(dead) == 0 {
		return
	}
	if len(waiting) > 0 {
		fmt.Fprintln(out, "\nopen in ledger — durable peer requests awaiting intake or closure:")
		fmt.Fprintf(out, "%-10s %7s %5s  %-23s  %s\n", "SESSION", "PENDING", "OPEN", "OLDEST", "NOTE")
		for _, w := range waiting {
			var note []string
			if w.Yours > 0 {
				note = append(note, fmt.Sprintf("%d yours", w.Yours))
			}
			if w.FromShell > 0 {
				note = append(note, fmt.Sprintf("%d from a shell", w.FromShell))
			}
			if len(note) == 0 {
				note = []string{"—"}
			}
			fmt.Fprintf(out, "%-10s %7d %5d  %-23s  %s\n",
				catalogue.Short(w.OwnerSessionID), w.Pending, w.Open, utc(w.OldestCreatedAt), strings.Join(note, ", "))
		}
	}
	if len(dead) > 0 {
		fmt.Fprintf(out, "\ndead-letter in ledger: %d expired unclosed request(s) — run `%s inbox dead-letter` to inspect, claim, or close\n",
			len(dead), selfPath())
	}
}

// formatAgentTitle formats an Antigravity conversation title for the agents table,
// truncating with "..." if it exceeds width.
func formatAgentTitle(title string, width int) string {
	if title == "" {
		return ""
	}
	r := []rune(title)
	if len(r) <= width {
		return title
	}
	return string(r[:width-3]) + "..."
}

// printLost is --lost: the boot and its source, the bring-back arithmetic the restart-recovery
// skill's first step needs — computed HERE, not by the agent reading it — and one block per lost
// session.
func printLost(out io.Writer, env *Env, rep catalogue.LostReport, source string) {
	fmt.Fprintf(out, "boot %s (from %s)\n", utc(rep.Boot), source)
	if rep.NewestSession == "" {
		fmt.Fprintf(out, "newest pre-boot activity: none in the store — run %s backfill, then ask again\n", selfPath())
	} else {
		// NOW MINUS THE NEWEST PRE-BOOT ACTIVITY IS AN UPPER BOUND on the time since a server
		// stopped: it stopped at or after that activity. Inside the window, a restarted server brings
		// its sessions back when they are opened; past it, it may not.
		d := env.Now().Sub(time.Unix(rep.NewestPreBoot, 0))
		verdict := "past the ~4 h a restarted Remote Control server brings its sessions back in"
		if d <= bringBack {
			verdict = "inside the ~4 h window: open server-spawned sessions in the app first"
		}
		fmt.Fprintf(out, "newest pre-boot activity %s (session %s) — %s ago, %s\n",
			utc(rep.NewestPreBoot), catalogue.Short(rep.NewestSession), hm(d), verdict)
	}
	switch {
	case rep.Sessions == 0:
		fmt.Fprintf(out, "the store holds no sessions — run `%s backfill`, or capture has not run here\n", selfPath())
		return
	case len(rep.Lost) == 0:
		fmt.Fprintf(out, "nothing was cut off by the restart at %s\n", utc(rep.Boot))
		return
	}
	for _, l := range rep.Lost {
		mode := ""
		if l.Transcript != "" {
			mode = catalogue.PermissionMode(l.Transcript)
		}
		cloud := catalogue.CloudID(l.BridgeSessionID)
		fmt.Fprintf(out, "\nlost %s\n", l.SessionID)
		fmt.Fprintf(out, "  RESUME FROM %s\n", resumeFrom(l))
		if cloud == "" {
			fmt.Fprintln(out, "  CLOUD unknown")
		} else {
			fmt.Fprintf(out, "  CLOUD %s\n", cloud)
		}
		seen := utc(l.LastAt)
		if l.Registered {
			seen += " (registered, no records)"
		}
		fmt.Fprintf(out, "  LAST SIGN OF LIFE %s\n", seen)
		fmt.Fprintf(out, "  %s\n", catalogue.ModeLine(mode))
		reattach, local := catalogue.RecoveryCommands(l.SessionID, cloud, mode)
		if reattach != "" {
			fmt.Fprintf(out, "  REATTACH %s\n", reattach)
		}
		fmt.Fprintf(out, "  LOCAL RESUME %s\n", local)
	}
}

// resumeFrom is where a lost session resumes from, labelled when it is only a hint.
func resumeFrom(l catalogue.LostSession) string {
	switch {
	case l.CWD == "" && l.ProjectDir != "":
		return "unknown (transcript folder " + l.ProjectDir + ")"
	case l.CWD == "":
		return "unknown"
	case !l.Verified:
		return l.CWD + " (unverified)"
	}
	return l.CWD
}

// last renders the LAST column: the last tool and how long ago, or a dash for a session with none.
func (e *Env) last(tool string, at int64) string {
	if tool == "" {
		return "—"
	}
	if at > 0 {
		return tool + " " + e.ago(at)
	}
	return tool
}

// utc renders an instant the way every line here states one: absolute, and in UTC.
func utc(ts int64) string { return time.Unix(ts, 0).UTC().Format("2006-01-02 15:04:05 UTC") }

// hm renders a span as hours and zero-padded minutes, so "7h29m" and "1h02m" line up.
func hm(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
}
