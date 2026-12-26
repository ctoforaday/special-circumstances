package postcompactobserve

import (
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hooktest"
)

// The agent the recorded sequence's subagent is.
const recordedSeat = "a0000000000000001"

// seatsNote is note as the seat itself writes it: the frontmatter names its writer.
func seatsNote(agent string) string {
	return strings.Replace(note, "session_id: sess-abc\n", "session_id: sess-abc\nagent_id: "+agent+"\n", 1)
}

// A SUBAGENT'S COMPACTION IS NOT AN OBSERVATION OF THE SESSION'S NOTE. Recorded: the subagent's
// PostCompact carries its agent_id beside the parent's session_id, and its compact_summary is of
// the subagent's conversation. Scored against the session's note it is a row about a compaction the
// session did not have, so no row is written.
func TestASubagentsCompactionIsNotObservedAgainstTheSessionsNote(t *testing.T) {
	for name, body := range map[string]string{
		"the note names no writer":     note,
		"the note says agent_id: null": seatsNote("null"),
		"the note names another agent": seatsNote("a0000000000000002"),
	} {
		t.Run(name, func(t *testing.T) {
			dir := withNote(t, body)
			stdout, _, code := call(t, dir, hooktest.Recorded(t, "subagent-compaction/subagent-postcompact", dir))
			if code != 0 || stdout != "" {
				t.Fatalf("PostCompact stays silent and never blocks: exit %d, stdout %q", code, stdout)
			}
			if got := rows(t, dir); len(got) != 0 {
				t.Errorf("a subagent's compaction was scored against the session's note: %+v", got)
			}
		})
	}
}

// The note a seat wrote itself is observed at that seat's compaction, and the row names the seat.
func TestASubagentsCompactionIsObservedAgainstItsOwnNote(t *testing.T) {
	dir := withNote(t, seatsNote(recordedSeat))
	call(t, dir, hooktest.Recorded(t, "subagent-compaction/subagent-postcompact", dir))
	got := rows(t, dir)
	if len(got) != 1 {
		t.Fatalf("rows = %d, want 1", len(got))
	}
	if got[0].AgentID != recordedSeat || got[0].Trigger != "auto" {
		t.Errorf("the row does not name the seat's compaction: %+v", got[0])
	}
}
