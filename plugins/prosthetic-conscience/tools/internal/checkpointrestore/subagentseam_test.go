package checkpointrestore

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hooktest"
)

// The agent the recorded sequence's subagent is.
const recordedSeat = "a0000000000000001"

// seatsWatchNote is watchNote as the seat itself writes it: the frontmatter names its writer.
func seatsWatchNote(agent string) string {
	return strings.Replace(watchNote, "status: in-progress\n", "status: in-progress\nagent_id: "+agent+"\n", 1)
}

// A SUBAGENT'S COMPACTION IS NOT THE SESSION'S SEAM. Recorded: when a subagent's own context
// compacts, its SessionStart arrives with source compact and its agent_id beside the PARENT's
// session_id. The note in the project is the session's, and handed to the subagent it reads as
// "the checkpoint it wrote itself", followed by an instruction to take the session's next action.
// The subagent gets nothing, and the session's trigger surfaces are not registered again.
func TestASubagentsCompactionIsNotHandedTheSessionsNote(t *testing.T) {
	for name, body := range map[string]string{
		"the note names no writer":     watchNote,
		"the note says agent_id: null": seatsWatchNote("null"),
		"the note names another agent": seatsWatchNote("a0000000000000002"),
	} {
		t.Run(name, func(t *testing.T) {
			dir := withTree(t, body)
			stdout, _, code := call(t, dir, hooktest.Recorded(t, "subagent-compaction/subagent-sessionstart-compact", dir))
			if code != 0 {
				t.Fatalf("exit %d", code)
			}
			if strings.TrimSpace(stdout) != "" {
				t.Errorf("a subagent's compaction was handed the session's note:\n%s", stdout)
			}
		})
	}
}

// The note a seat wrote itself is its own cursor, and its compaction hands it back whole.
func TestASubagentsCompactionRestoresItsOwnNote(t *testing.T) {
	dir := withTree(t, seatsWatchNote(recordedSeat))
	stdout, _, _ := call(t, dir, hooktest.Recorded(t, "subagent-compaction/subagent-sessionstart-compact", dir))
	got := injected(t, stdout)
	for _, want := range []string{"wire the watcher", "agent: " + recordedSeat, "After this compaction"} {
		if !strings.Contains(got, want) {
			t.Errorf("the seat's own digest lacks %q:\n%s", want, got)
		}
	}
	if w := watchOf(t, stdout); len(w) != 2 {
		t.Errorf("watchPaths = %v, want the seat's own two surfaces", w)
	}
}

// The session's own start names no agent — recorded, not assumed — and restores as it always has,
// whoever the note names as its writer.
func TestTheSessionsOwnStartRestoresTheNote(t *testing.T) {
	for name, body := range map[string]string{
		"the note names no writer":     watchNote,
		"the note says agent_id: null": seatsWatchNote("null"),
		"the note names an agent":      seatsWatchNote(recordedSeat),
	} {
		t.Run(name, func(t *testing.T) {
			dir := withTree(t, body)
			stdout, _, _ := call(t, dir, hooktest.Recorded(t, "subagent-compaction/sessionstart-startup", dir))
			if got := injected(t, stdout); !strings.Contains(got, "wire the watcher") {
				t.Errorf("the session's start did not restore its note:\n%s", got)
			}
			if w := watchOf(t, stdout); len(w) != 2 {
				t.Errorf("watchPaths = %v, want tools and manifest", w)
			}
		})
	}
}
