// Package agydaemon is Antigravity's remote-control daemon as the suite meets it on Linux: the
// systemd user unit that runs it, and the drop-in gray-area's `telepathy agy-provision` writes for
// it — where the drop-in lives, what it says, and how the program it runs agy-wake with is read
// back. gray-area writes and reads the drop-in; prosthetic-conscience's doctor reads it before it
// removes a plugin's bin/, which a drop-in can run a program from.
package agydaemon

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Unit is the systemd user unit that runs Antigravity's remote-control daemon.
const Unit = "antigravity-cli-daemon.service"

// DropInName is the drop-in agy-provision writes into the unit's drop-in directory.
const DropInName = "telepathy.conf"

// WakeLine opens the drop-in's line that runs agy-wake after each daemon start: this prefix, the
// program's path, then WakeArgs. The "-" tells systemd a failure there is not the unit's, so a
// program missing from that path fails without a word; its readers read the path back to say so.
const (
	WakeLine = "ExecStartPost=-"
	WakeArgs = " agy-wake --token-file "
)

// ConfigDir is $XDG_CONFIG_HOME when it is an absolute path, else the platform's configuration
// directory, else "".
func ConfigDir() string {
	if d := os.Getenv("XDG_CONFIG_HOME"); filepath.IsAbs(d) {
		return d
	}
	if d, err := os.UserConfigDir(); err == nil {
		return d
	}
	return ""
}

// DropInDir is the unit's drop-in directory under a configuration directory.
func DropInDir(configDir string) string {
	return filepath.Join(configDir, "systemd", "user", Unit+".d")
}

// DropInBody is the drop-in agy-provision writes: the token file as the daemon's environment, and
// program's agy-wake after each start. self names the program that wrote it.
func DropInBody(self, tokenFile, program string) string {
	return "# Written by " + self + " agy-provision; run it again to rotate the token.\n" +
		"[Service]\n" +
		"EnvironmentFile=-" + tokenFile + "\n" +
		WakeLine + program + WakeArgs + tokenFile + "\n"
}

// WakeProgram is the path of the program a drop-in body runs agy-wake with, read from the line
// DropInBody writes, and false when the body holds no such line.
func WakeProgram(body string) (string, bool) {
	for _, line := range strings.Split(body, "\n") {
		rest, ok := strings.CutPrefix(strings.TrimRight(line, "\r"), WakeLine)
		if !ok {
			continue
		}
		if program, _, ok := strings.Cut(rest, WakeArgs); ok && program != "" {
			return program, true
		}
		return "", false
	}
	return "", false
}

// FilesElsewhere says why the daemon's token file and drop-in are not at the paths ConfigDir
// names, or "" when they are. Both paths follow $XDG_CONFIG_HOME, and agy-provision writes them
// only where it is ~/.config, the directory the systemd user manager reads drop-ins from: under
// any other, no file at those paths is provision's. agy-provision refuses on it, and every reader
// of the two files says it read nothing, rather than read an empty directory as an unprovisioned
// box. getenv reads the environment the paths were resolved in.
func FilesElsewhere(getenv func(string) string) string {
	cfg, home := getenv("XDG_CONFIG_HOME"), getenv("HOME")
	if cfg == "" || home == "" || filepath.Clean(cfg) == filepath.Join(home, ".config") {
		return ""
	}
	return fmt.Sprintf("$XDG_CONFIG_HOME is %s, not ~/.config, and agy-provision writes the daemon's token and drop-in only under ~/.config, where the systemd user manager reads drop-ins", cfg)
}
