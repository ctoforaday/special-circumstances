package doctor

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

// execDir is the folder under a plugin root that holds its binaries. Every caller runs them by
// path from here: no binary is on PATH, and claude.ai and Cowork refuse a plugin with files in a
// top-level bin/.
const execDir = "libexec"

// strayBinDirs lists a top-level bin/ under this plugin's root and under every sibling plugin root
// the doctor inspects, where that root's hooks run their binaries from libexec/. Such a plugin reads
// nothing from bin/, so one that exists anyway holds binaries a bare name reaches: Claude Code and
// Antigravity both put a plugin's bin/ on the agent shell's PATH, and claude.ai and Cowork refuse a
// plugin that has one. A root whose hooks name no libexec/ binary is a release this rule does not
// describe, and its bin/ is left to that release.
func strayBinDirs(root string) []string {
	roots := []string{root}
	for _, ref := range siblingPluginRoots(root) {
		roots = append(roots, ref.Root)
	}
	var out []string
	for _, r := range roots {
		dir := filepath.Join(r, "bin")
		if _, err := os.Lstat(dir); err == nil && hooksRunFromExecDir(r) {
			out = append(out, dir)
		}
	}
	return out
}

// hooksRunFromExecDir reports whether either of a plugin root's hooks.json files runs a binary
// from its libexec/.
func hooksRunFromExecDir(root string) bool {
	for _, rel := range []string{filepath.Join(".claude-plugin", "hooks.json"), "hooks.json"} {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err == nil && (bytes.Contains(data, []byte("${CLAUDE_PLUGIN_ROOT}/"+execDir+"/")) || bytes.Contains(data, []byte("$R/"+execDir+"/"))) {
			return true
		}
	}
	return false
}

// strayBinWarnings reports each stray bin/; a warning makes the verdict DEGRADED.
func strayBinWarnings(root string) []string {
	var out []string
	for _, dir := range strayBinDirs(root) {
		out = append(out, fmt.Sprintf("STRAY BIN: %s exists, and nothing in the suite reads it — its hooks and skills run binaries from %s/. The harness puts it on the agent shell's PATH, where a bare name reaches whatever it holds, and claude.ai and Cowork refuse a plugin that has one; doctor --fix removes it.", dir, execDir))
	}
	return out
}

// removeStrayBinDirs is -fix's half: it removes each stray bin/ and says what it did.
func removeStrayBinDirs(root string) []string {
	var out []string
	for _, dir := range strayBinDirs(root) {
		if err := os.RemoveAll(dir); err != nil {
			out = append(out, fmt.Sprintf("stray %s: removing it failed: %v", dir, err))
			continue
		}
		out = append(out, fmt.Sprintf("stray %s: removed — nothing in the suite reads it", dir))
	}
	return out
}
