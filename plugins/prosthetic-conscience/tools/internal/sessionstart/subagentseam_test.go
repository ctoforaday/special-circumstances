package sessionstart

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/checkpointrestore"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hooktest"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hookunit"
)

// sessionsProject is a project holding the session's note: a watched surface that exists, and a
// frontmatter that names no agent as its writer.
func sessionsProject(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	for _, d := range []string{filepath.Join(".claude", "checkpoints"), "tools"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	note := "---\nschema: 3\nagent_id: null\nobjective: finish the merge\n---\n" +
		"## Validation loop\n1. `go test ./...`  → ok  · re-armed by: tools/\n   last run: pass\n"
	if err := os.WriteFile(filepath.Join(dir, ".claude", "checkpoints", "CHECKPOINT.md"), []byte(note), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// THE SHIPPED PATH. This binary is the one SessionStart runs, and it hands the restore unit the
// raw payload. A subagent whose own context compacts starts with source compact and its agent_id
// beside the parent's session_id (recorded); the restore unit alone, on that payload, says nothing
// and watches nothing, where it handed over the session's digest and its resume instruction.
func TestASubagentsCompactionIsNotRestoredTheSessionsNote(t *testing.T) {
	dir := sessionsProject(t)
	out, _, code := fire(t, dir,
		hooktest.Recorded(t, "subagent-compaction/subagent-sessionstart-compact", dir),
		[]hookunit.Unit{checkpointrestore.Unit()})
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	// The unit's two products, and not whether the hook spoke: the failure record's message for
	// the human rides the same response and is none of the restore's.
	if out.HookSpecificOutput.AdditionalContext != "" || len(out.HookSpecificOutput.WatchPaths) != 0 {
		t.Errorf("a subagent's compaction was handed the session's note: context %q, watch %v",
			out.HookSpecificOutput.AdditionalContext, out.HookSpecificOutput.WatchPaths)
	}
}

// The session's own start names no agent, and the same unit on that recorded payload restores.
func TestTheSessionsOwnStartIsRestoredItsNote(t *testing.T) {
	dir := sessionsProject(t)
	out, spoke, code := fire(t, dir,
		hooktest.Recorded(t, "subagent-compaction/sessionstart-startup", dir),
		[]hookunit.Unit{checkpointrestore.Unit()})
	if code != 0 || !spoke {
		t.Fatalf("expected a restore: spoke=%v exit=%d", spoke, code)
	}
	if !strings.Contains(out.HookSpecificOutput.AdditionalContext, "finish the merge") {
		t.Errorf("the objective did not reach the session: %q", out.HookSpecificOutput.AdditionalContext)
	}
	if len(out.HookSpecificOutput.WatchPaths) != 1 {
		t.Errorf("watchPaths = %v, want the note's one surface", out.HookSpecificOutput.WatchPaths)
	}
}
