// Package telecli is telepathy's command tree.
//
// The layout is the one feov-record established and for the same reason: `main` hands over and
// does nothing else, the root and the shared flags are declared once here, and each verb builds
// itself in its own file. A verb is then readable on its own, and adding one cannot quietly change
// another's flags.
//
// Contract (Design by Contract):
//
//	Every absence MUST be worded. No store, no rows for a path, no sessions running and no
//	reasoning captured are four different facts, and a caller that cannot tell them apart will
//	read one as another. YOU MUST NOT print an empty table where a sentence is owed.
//	A search that cannot RUN MUST refuse, never report zero matches.
package telecli

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/ledger"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
	"github.com/ctoforaday/special-circumstances/shared/agydaemon"
	"github.com/ctoforaday/special-circumstances/shared/buildid"
	"github.com/ctoforaday/special-circumstances/shared/progpath"
)

// selfPath is this binary's path, the way every command it prints for someone to run names it. A
// bare 'telepathy' is resolved by the reader's PATH, which holds no plugin's folder on either
// harness, so it reaches another install's copy or nothing; the path is right.
//
// The boundary: a sentence that sends the reader to a verb — to run it, or to read what it prints —
// names the verb by this path. A sentence where telepathy, or one of its verbs, is the subject of a
// description of what it does, or names another install's copy, names it bare.
func selfPath() string { return progpath.Of("telepathy") }

// Env is everything the command tree reads from OUTSIDE its arguments — the two client
// directories, the store, the clock and the boot time.
//
// It is a struct rather than four calls to os.UserHomeDir and time.Now scattered through the verbs
// because those calls are what makes a command-line tool untestable: a golden file cannot be
// written against "however long ago that was in real time". Defaults come from Defaults(); a test
// supplies a fixture corpus and a frozen clock, and then exercises the SAME code path a user gets.
type Env struct {
	Store           string   // the catalogue database
	Ledger          string   // the durable peer-request ledger (ledger.db)
	ProjectsDir     string   // ~/.claude/projects — the transcripts, which we read and never write
	SessionsDir     string   // ~/.claude/sessions — the client's liveness advertisements
	BrainDirs       []string // Antigravity brain directories
	AnnotationsDirs []string // ~/.gemini/antigravity-cli/annotations — Antigravity conversation titles
	Now             func() time.Time
	// Boot is when the host last booted, in Unix seconds, and whether that could be measured —
	// injected for the same reason Now is: no golden may depend on when the test host booted, or on
	// its platform. A NIL Boot reads as "not measurable", never a panic, and it is called only after
	// the store opened, so an Env built without it keeps every verb's behaviour.
	Boot func() (int64, bool)
	// DaemonRoot is the Antigravity CLI root (~/.gemini/antigravity-cli) that the remote-control
	// daemon serves; a wake goes only to conversations under it. TokenFile is the daemon's token
	// (peer.DaemonTokenFile under the configuration directory), DropInDir the daemon unit's
	// systemd drop-in directory, and AgyTelepathy agy's own install of this binary, which the
	// drop-in runs at each daemon start. Getenv reads the calling process's environment.
	// CurrentDaemon, ConversationBusy and DaemonAddress probe the local daemon, the conversation's
	// holders and the daemon's port; DaemonListens re-checks, just before a token is sent, that the
	// daemon's process still holds that port. RunProgram runs a program and reports its error (agy-provision
	// asks AgyTelepathy whether it knows agy-wake). GOOS is the platform a wake is judged for
	// (runtime.GOOS when empty). SendTimeout bounds one request to a language server (5 seconds
	// when zero); WakeBound bounds a whole agy-wake run (60 seconds when zero); Sleep waits between
	// polls (time.Sleep when nil). All are injected so tests can stand in a daemon or platform
	// without being one.
	DaemonRoot       string
	TokenFile        string
	DropInDir        string
	AgyTelepathy     string
	Getenv           func(string) string
	CurrentDaemon    func() (peer.ServerIdentity, bool)
	ConversationBusy func(agyRoot, conversation string, excludePID int) peer.Holder
	DaemonAddress    func(client *http.Client, pid int) (string, error)
	DaemonListens    func(pid int, addr string) (bool, error)
	EnqueueAgy       func(conversationDir string, m peer.AgyMessage, now time.Time) (peer.Delivery, error)
	ProcStart        func(pid int) (string, bool)
	LocalPidDomain   func() string
	RunProgram       func(path string, args ...string) error
	GOOS             string
	SendTimeout      time.Duration
	WakeBound        time.Duration
	Sleep            func(time.Duration)
}

// Defaults resolves the environment a real invocation runs in.
func Defaults() Env {
	e := Env{
		Now:              time.Now,
		Boot:             catalogue.BootTime,
		Getenv:           os.Getenv,
		CurrentDaemon:    peer.CurrentDaemon,
		ConversationBusy: peer.ConversationBusy,
		DaemonAddress:    peer.DaemonAddress,
		DaemonListens:    peer.DaemonListens,
		RunProgram:       runProgram,
		GOOS:             runtime.GOOS,
	}
	if dir, err := catalogue.DefaultDir(); err == nil {
		e.Store = filepath.Join(dir, "catalogue.db")
	}
	if p, err := ledger.DefaultPath(); err == nil {
		e.Ledger = p
	}
	if home, err := os.UserHomeDir(); err == nil {
		e.ProjectsDir = filepath.Join(home, ".claude", "projects")
		e.SessionsDir = filepath.Join(home, ".claude", "sessions")
		e.DaemonRoot = filepath.Join(home, ".gemini", "antigravity-cli")
		e.AgyTelepathy = filepath.Join(home, ".gemini", "config", "plugins", "gray-area", "libexec", "telepathy")
	}
	if dir := agydaemon.ConfigDir(); dir != "" {
		e.TokenFile = peer.DaemonTokenFile(dir)
		e.DropInDir = agydaemon.DropInDir(dir)
	}
	e.BrainDirs = catalogue.DefaultAntigravityBrainDirs()
	e.AnnotationsDirs = peer.DefaultAntigravityAnnotationsDirs()
	return e
}

// runProgram runs path with args, bounded to 10 seconds, with no input and its output discarded.
func runProgram(path string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return exec.CommandContext(ctx, path, args...).Run()
}

func (e *Env) goos() string {
	if e.GOOS != "" {
		return e.GOOS
	}
	return runtime.GOOS
}

func (e *Env) sendTimeout() time.Duration {
	if e.SendTimeout > 0 {
		return e.SendTimeout
	}
	return 5 * time.Second
}

func (e *Env) wakeBound() time.Duration {
	if e.WakeBound > 0 {
		return e.WakeBound
	}
	return 60 * time.Second
}

func (e *Env) sleep(d time.Duration) {
	if e.Sleep != nil {
		e.Sleep(d)
		return
	}
	time.Sleep(d)
}

func (e *Env) ledgerPath() (string, error) {
	p := strings.TrimSpace(e.Ledger)
	if p == "" {
		return "", errors.New("ledger path is empty — pass --ledger or set " + ledger.EnvLedger)
	}
	return p, nil
}

// openLedgerRead opens ledger.db read-only if it exists, returning (nil, false, nil) when absent
// so read-only verbs never create ledger.db.
func (e *Env) openLedgerRead() (*ledger.SQLiteStore, bool, error) {
	p, err := e.ledgerPath()
	if err != nil {
		return nil, false, err
	}
	if _, err := os.Stat(p); errors.Is(err, fs.ErrNotExist) {
		return nil, false, nil
	} else if err != nil {
		return nil, false, fmt.Errorf("ledger: %w", err)
	}
	st, err := ledger.OpenRead(p)
	if err != nil {
		return nil, false, err
	}
	return st, true, nil
}

// openLedgerWrite opens (or creates) ledger.db for writing with the default CLI timeout.
func (e *Env) openLedgerWrite() (*ledger.SQLiteStore, error) {
	return e.openLedgerWriteWithTimeout(ledger.DefaultBusyTimeout)
}

func (e *Env) openLedgerWriteWithTimeout(timeout time.Duration) (*ledger.SQLiteStore, error) {
	p, err := e.ledgerPath()
	if err != nil {
		return nil, err
	}
	return ledger.Open(p, timeout)
}

func (e *Env) dispatchEnv() ledger.DispatchEnv {
	return ledger.DispatchEnv{
		SessionsDir:    e.SessionsDir,
		BrainDirs:      e.BrainDirs,
		TelepathyBin:   selfPath(),
		Now:            e.Now,
		LocalPidDomain: e.LocalPidDomain,
		ProcStart:      e.ProcStart,
		EnqueueAgy:     e.EnqueueAgy,
	}
}

func (e *Env) enqueueAgy(dir string, m peer.AgyMessage, now time.Time) (peer.Delivery, error) {
	if e.EnqueueAgy != nil {
		return e.EnqueueAgy(dir, m, now)
	}
	return peer.EnqueueAgy(dir, m, now)
}

// agyTitle reads the Antigravity conversation's current title at display time from its .pbtxt
// annotation file. Returns "" for Claude sessions or when no annotation file exists.
func (e *Env) agyTitle(id string) string {
	dirs := e.AnnotationsDirs
	if len(dirs) == 0 && len(e.BrainDirs) > 0 {
		for _, b := range e.BrainDirs {
			if b != "" {
				dirs = append(dirs, filepath.Join(filepath.Dir(b), "annotations"))
			}
		}
	}
	return peer.ReadAgyTitle(dirs, id)
}

var longDescription = `telepathy — what every agent on this box did, said and thought

Gray Area is the ship; telepathy is what it does. This reads ACROSS every agent on
the host and answers questions of fact about what ran, from a store built by the
capture hooks out of transcripts the harness already writes.

WHY IT EXISTS. SendMessage asks an agent what it BELIEVES, and needs it alive and
willing to answer. This asks the record what HAPPENED.

WHAT IT CANNOT TELL YOU. An 'unknown' liveness is not 'ended' — liveness is exact
on Linux only, and a session in another pid namespace is not ours to judge. A
session's final turn may be missing if its transcript lagged the last hook. And
reasoning is present only where it was captured: showThinkingSummaries defaults
off, so a session with no thoughts may have had them and not recorded them. After
a gray-area upgrade the store may have been rebuilt empty: an empty or thin answer
then is not evidence, and telepathy warns until ` + selfPath() + ` backfill has run. A
'lost' session is inferred from the store and the boot time, not measured: it is a
candidate for a human, and the resume attempt is the check.

THE STORE KEEPS A MONTH, BY EACH RECORD'S OWN TIME, and the client expires
transcript FILES on a clock of its own (cleanupPeriodDays, measured from a file's
last write). So a session older than a month reads here from its oldest KEPT act,
not its first, and a session can be whole on disk and partial here, or here and
gone from disk. The store records that last case — v_transcript.gone_at, and a
line under ` + selfPath() + ` session — from a look it takes once a UTC day and at every
backfill, so a file that went since the last look is not yet marked.

The six views ARE the contract, and ` + selfPath() + ` sql reads them directly:
v_session, v_action, v_word, v_thought, v_skip, v_transcript.`

// usageError marks a refusal that is the CALLER's phrasing rather than a fact about the world, so
// Execute can exit 2 for it and 1 for everything else. Conflating the two makes a script unable to
// tell "you typed it wrong" from "the search found nothing and said so".
type usageError struct{ error }

func usagef(format string, a ...any) error { return usageError{fmt.Errorf(format, a...)} }

// NewRoot builds the command tree against a given environment.
func NewRoot(env Env) *cobra.Command {
	if env.Now == nil {
		env.Now = time.Now
	}
	root := &cobra.Command{
		Use:   "telepathy",
		Short: "what every agent on this box did, said and thought",
		Long:  longDescription,
		Example: "  " + selfPath() + " agents\n" +
			"  " + selfPath() + " agents --lost\n" +
			"  " + selfPath() + " search 1024\n" +
			"  " + selfPath() + ` send 8a3d5199 "your branch conflicts with mine"` + "\n" +
			"  " + selfPath() + " inbox\n" +
			"  " + selfPath() + " touched internal/catalogue/schema.go\n" +
			"  " + selfPath() + ` sql "SELECT tool, count(*) n FROM v_action GROUP BY 1 ORDER BY 2 DESC"`,
		Version: buildid.Line("telepathy"),
		// The tree prints its own refusals through one path, so a wrong argument does not also
		// dump the full usage block over the answer.
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetVersionTemplate("{{.Version}}\n")

	// THE THREE PATHS EVERY VERB RESOLVES, declared once and inherited. They exist as flags
	// mainly so this tool can be pointed at a corpus that is not the caller's own — which is what
	// the golden tests do, and what anyone debugging a colleague's exported transcripts needs.
	root.PersistentFlags().StringVar(&env.Store, "store", env.Store,
		"the catalogue database the hooks write and every read verb queries")
	root.PersistentFlags().StringVar(&env.Ledger, "ledger", env.Ledger,
		"the durable peer-request ledger (ledger.db) for Antigravity recipients")
	root.PersistentFlags().StringVar(&env.ProjectsDir, "projects", env.ProjectsDir,
		"the transcript root, which this reads and never writes")
	root.PersistentFlags().StringVar(&env.SessionsDir, "sessions", env.SessionsDir,
		"where the client advertises live sessions, which is the only source of liveness")

	// THE HELP STATES THE RULE, NOT THIS MACHINE'S ANSWER TO IT.
	//
	// pflag prints each flag's resolved default, so `--help` carried absolute paths out of
	// the caller's own home directory — different on every machine, and quoted with %q, so on
	// Windows they arrived with escaped separators. Help that varies per machine cannot be a
	// contract, and the resolved value is not the useful half anyway: a reader wants to know WHERE
	// the tool looks, and a caller who needs the literal path gets it from the error that names it
	// ("no store at ..."). DefValue is display only; the values above are the actual defaults.
	for flag, rule := range map[string]string{
		"store":    "$XDG_STATE_HOME/special-circumstances/catalogue/catalogue.db",
		"ledger":   ledger.DisplayDefaultPath,
		"projects": "~/.claude/projects",
		"sessions": "~/.claude/sessions",
	} {
		root.PersistentFlags().Lookup(flag).DefValue = rule
	}

	root.AddCommand(
		newAgentsCmd(&env),
		newSessionCmd(&env),
		newTouchedCmd(&env),
		newSearchCmd(&env),
		newSQLCmd(&env),
		newBackfillCmd(&env),
		newSendCmd(&env),
		newInboxCmd(&env),
		newAgyProvisionCmd(&env),
		newAgyWakeCmd(&env),
	)
	return root
}

// Execute runs the tree against the real environment and returns a process exit code.
func Execute() int {
	root := NewRoot(Defaults())
	err := root.Execute()
	if err == nil {
		return 0
	}
	fmt.Fprintf(root.ErrOrStderr(), "telepathy: %v\n", err)
	return exitCode(err)
}

// exitCode is the ONE mapping from a refusal to a process status, so the golden tests assert the
// same rule the binary applies rather than a re-implementation of it that can drift from it.
//
//	0  the verb ran
//	2  the ARGV was wrong — a caller can fix this by typing something else
//	1  everything else: the store is missing, the query is invalid, ripgrep is absent
func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var ue usageError
	if errors.As(err, &ue) || isFlagError(err) {
		return 2
	}
	return 1
}

// isFlagError reports whether cobra refused the ARGV rather than the work. cobra does not export a
// type for this, so the check is on the prefix its own messages use; a miss costs an exit code of
// 1 where 2 was owed, never a wrong answer.
func isFlagError(err error) bool {
	for _, p := range []string{"unknown flag", "unknown shorthand flag", "flag needs an argument",
		"invalid argument", "unknown command", "accepts ", "requires "} {
		if strings.HasPrefix(err.Error(), p) {
			return true
		}
	}
	return false
}
