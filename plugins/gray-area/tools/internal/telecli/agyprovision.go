package telecli

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
)

// dropInName is the drop-in agy-provision writes into the daemon unit's drop-in directory.
const dropInName = "telepathy.conf"

// wakeLine opens the drop-in's line that runs agy-wake after each daemon start: this prefix, the
// program's path, then wakeArgs. The "-" tells systemd a failure there is not the unit's, so a
// program missing from that path fails without a word; `agents` reads the path back to say so.
const (
	wakeLine = "ExecStartPost=-"
	wakeArgs = " agy-wake --token-file "
)

// dropInBody is the drop-in agy-provision writes: the token file as the daemon's environment, and
// agyTelepathy's agy-wake after each start. self names the program that wrote it.
func dropInBody(self, tokenFile, agyTelepathy string) string {
	return "# Written by " + self + " agy-provision; run it again to rotate the token.\n" +
		"[Service]\n" +
		"EnvironmentFile=-" + tokenFile + "\n" +
		wakeLine + agyTelepathy + wakeArgs + tokenFile + "\n"
}

// dropInWakeProgram is the path of the program a drop-in body runs agy-wake with, read from the
// line dropInBody writes, and false when the body holds no such line.
func dropInWakeProgram(body string) (string, bool) {
	for _, line := range strings.Split(body, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), wakeLine)
		if !ok {
			continue
		}
		if program, _, ok := strings.Cut(rest, wakeArgs); ok && program != "" {
			return program, true
		}
		return "", false
	}
	return "", false
}

// daemonFilesElsewhere says why the daemon's token file and drop-in are not at the paths this Env
// names, or "" when they are. Both paths follow $XDG_CONFIG_HOME, and agy-provision writes them
// only where it is ~/.config, the directory the systemd user manager reads drop-ins from: under
// any other, no file at those paths is provision's. agy-provision refuses on it, and every reader
// of the two files says it read nothing, rather than read an empty directory as an unprovisioned
// box.
func (e *Env) daemonFilesElsewhere() string {
	cfg, home := e.getenv("XDG_CONFIG_HOME"), e.getenv("HOME")
	if cfg == "" || home == "" || filepath.Clean(cfg) == filepath.Join(home, ".config") {
		return ""
	}
	return fmt.Sprintf("$XDG_CONFIG_HOME is %s, not ~/.config, and agy-provision writes the daemon's token and drop-in only under ~/.config, where the systemd user manager reads drop-ins", cfg)
}

// programState is whether the file at a path can run as a program.
type programState int

const (
	programRuns          programState = iota
	programAbsent                     // nothing is at the path
	programNotExecutable              // something is there, and it is not an executable file
)

// stateOfProgram is the state of the program at path, as systemd's exec of it would find it; the
// error is a stat failure that tells neither. Windows reports no execute bit for any file, and runs
// no systemd, so there the bit is not asked.
func stateOfProgram(path string) (programState, error) {
	st, err := os.Stat(path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return programAbsent, nil
	case err != nil:
		return 0, err
	case !st.Mode().IsRegular(), runtime.GOOS != "windows" && st.Mode()&0o111 == 0:
		return programNotExecutable, nil
	}
	return programRuns, nil
}

// restartCommand is what the human runs for the daemon to read a provisioned token and drop-in.
const restartCommand = "systemctl --user daemon-reload && systemctl --user restart " + peer.DaemonUnit

func newAgyProvisionCmd(env *Env) *cobra.Command {
	return &cobra.Command{
		Use:   "agy-provision",
		Short: "give Antigravity's daemon a token telepathy send can wake it with (the human runs it)",
		Long: `Lets telepathy send wake Antigravity conversations on this box's remote-control
daemon. It writes files OUTSIDE any repository, rotates the daemon's token, and
takes effect only when the daemon restarts, which ends every turn running on it, so
it runs when the human runs it, or when an agent runs it with the human's agreement.
No hook and no other verb runs it.

On Linux it:

  1. writes a new random token to ~/.config/gray-area/antigravity-daemon.env
     (directory 0700, file 0600), one line
     ANTIGRAVITY_SERVER_CSRF_TOKEN=<token>. Antigravity's language server adopts
     that variable as its token; no hook, MCP server or agent shell receives it.
     A running daemon keeps its old token, so wakes fail until it restarts;
  2. writes the systemd drop-in
     ~/.config/systemd/user/antigravity-cli-daemon.service.d/telepathy.conf, which
     gives the daemon that file as its environment and runs
     ~/.gemini/config/plugins/gray-area/libexec/telepathy agy-wake --token-file <file>
     (agy's own install, whose path does not change between releases) after each
     start;
  3. prints the restart the human runs. It runs no systemctl itself.

It refuses a $XDG_CONFIG_HOME other than ~/.config, because the systemd user manager
reads drop-ins from ~/.config/systemd/user; under one, telepathy send, agy-wake
without --token-file and telepathy agents read neither file, and say so. The file
is handed to every command the unit runs (its other ExecStart and ExecStartPre lines
too), all of which run as the same user.

It warns when agy's install of telepathy is missing or does not know agy-wake: the
drop-in then runs nothing useful until a release carrying agy-wake is installed
there. The token is never printed.

WHAT IT CANNOT TELL YOU. Whether the daemon has restarted since: until it has, every
wake is refused and the message stays queued, saying so. The first start after the
restart wakes every daemon conversation with mail waiting, however old;
` + selfPath() + ` agents lists them beforehand.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if env.goos() != "linux" {
				return errors.New("the daemon's token is provisioned on Linux only")
			}
			if why := env.daemonFilesElsewhere(); why != "" {
				return fmt.Errorf("%s; run it with $XDG_CONFIG_HOME unset", why)
			}
			for _, p := range []string{env.TokenFile, env.DropInDir, env.AgyTelepathy} {
				if !unitSafePath(p) {
					return fmt.Errorf("%q cannot be written into a systemd unit: it is empty, relative, or holds whitespace, a quote, a backslash, $ or %%", p)
				}
			}
			if err := peer.WriteDaemonToken(env.TokenFile); err != nil {
				return fmt.Errorf("the token was not written: %w", err)
			}
			dropIn := filepath.Join(env.DropInDir, dropInName)
			body := dropInBody(selfPath(), env.TokenFile, env.AgyTelepathy)
			if err := writeFileAtomic(dropIn, []byte(body), 0o644); err != nil {
				return fmt.Errorf("the token is written to %s, but the drop-in was not: %w", env.TokenFile, err)
			}
			out := cmd.OutOrStdout()
			fmt.Fprintf(out, "wrote a new daemon token to %s (a running daemon refuses wakes until it restarts)\n", env.TokenFile)
			fmt.Fprintf(out, "wrote %s: the daemon reads its token from that file and runs %s agy-wake --token-file %s after each start\n", dropIn, env.AgyTelepathy, env.TokenFile)
			if why := env.wakeVerbMissing(); why != "" {
				fmt.Fprintf(out, "WARNING: %s; the drop-in's agy-wake does nothing until a release carrying it is installed there\n", why)
			}
			fmt.Fprintf(out, "for live wakes the human runs:\n  %s\n", restartCommand)
			fmt.Fprintf(out, "the restart ends every turn running on the daemon, waits until agy-wake has finished (up to about a minute), and the start wakes every daemon conversation with mail waiting (%s agents lists them)\n", selfPath())
			return nil
		},
	}
}

// wakeVerbMissing says why agy's install of telepathy cannot run agy-wake, or "" when it can.
func (e *Env) wakeVerbMissing() string {
	state, err := stateOfProgram(e.AgyTelepathy)
	switch {
	case err != nil:
		return fmt.Sprintf("agy's install of telepathy at %s cannot be checked (%v)", e.AgyTelepathy, err)
	case state == programAbsent:
		return fmt.Sprintf("agy's install of telepathy is not at %s", e.AgyTelepathy)
	case state == programNotExecutable:
		return fmt.Sprintf("%s is not executable", e.AgyTelepathy)
	}
	run := e.RunProgram
	if run == nil {
		run = runProgram
	}
	if err := run(e.AgyTelepathy, "agy-wake", "--help"); err != nil {
		return fmt.Sprintf("%s does not know agy-wake (%v)", e.AgyTelepathy, err)
	}
	return ""
}

// unitSafePath reports whether p can stand in a systemd unit line unquoted: absolute, and free of
// whitespace, quotes, backslashes, $ (systemd's variable expansion) and % (its specifier character).
func unitSafePath(p string) bool {
	return filepath.IsAbs(p) && !strings.ContainsAny(p, " \t\r\n\"'\\%$")
}

// writeFileAtomic writes b to path with mode, creating its directory, by rename of a temporary file.
func writeFileAtomic(path string, b []byte, mode os.FileMode) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+"-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	if err := tmp.Chmod(mode); err != nil {
		tmp.Close()
		return err
	}
	if _, err := tmp.Write(b); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmp.Name(), path)
}
