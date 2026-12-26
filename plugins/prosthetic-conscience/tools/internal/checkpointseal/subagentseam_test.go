package checkpointseal

import (
	"bytes"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hooktest"
)

// The agent the recorded sequence's subagent is, and its compaction's summarizer.
const (
	recordedSeat       = "a0000000000000001"
	recordedSummarizer = "a0000000000000002"
)

// seatsNote is sampleNote as the seat itself writes it: the frontmatter names its writer.
func seatsNote(agent string) string {
	return strings.Replace(sampleNote, "status: in-progress\n", "status: in-progress\nagent_id: "+agent+"\n", 1)
}

// shim runs one event as its own binary does: the event fixed by the shim, no flag.
func shim(t *testing.T, event, stdin, projectDir string) (stdout string, code int) {
	t.Helper()
	var o, e bytes.Buffer
	code = runEvent(event, nil, strings.NewReader(stdin), &o, &e, projectDir, noon)
	return o.String(), code
}

// A SUBAGENT'S COMPACTION IS NOT THE SESSION'S SEAM. Recorded: the subagent's PreCompact carries
// its agent_id beside the parent's session_id, and nothing else tells the two compactions apart.
// The session's note is not sealed for it, no row counts it as one of the session's compactions,
// nothing is checked or recorded against the note, and the subagent's summarizer is not asked to
// preserve sections of a note the subagent never wrote.
func TestASubagentsCompactionDoesNotSealOrSteerTheSessionsNote(t *testing.T) {
	for name, note := range map[string]string{
		"the note names no writer":     sampleNote,
		"the note says agent_id: null": seatsNote("null"),
		"the note names another agent": seatsNote(recordedSummarizer),
	} {
		t.Run(name, func(t *testing.T) {
			dir := sealProject(t, note)
			stdout, code := shim(t, evPreCompact, hooktest.Recorded(t, "subagent-compaction/subagent-precompact", dir), dir)
			if code != 0 {
				t.Fatalf("exit %d — a seal never blocks a compaction", code)
			}
			if strings.TrimSpace(stdout) != "" {
				t.Errorf("the subagent's summarizer was steered from the session's note: %q", stdout)
			}
			if s := snapshots(t, dir); len(s) != 0 {
				t.Errorf("the session's note was sealed at a subagent's compaction: %v", s)
			}
			if r := rows(t, dir); len(r) != 0 {
				t.Errorf("a subagent's compaction was recorded as a seal of the session's note: %v", r)
			}
			if f := sealRecord(t); len(f) != 0 {
				t.Errorf("a subagent's compaction recorded findings against the session's note: %+v", f)
			}
		})
	}
}

// The note a seat wrote itself is its own, and its own compaction seals and steers it.
func TestASubagentsCompactionSealsAndSteersItsOwnNote(t *testing.T) {
	dir := sealProject(t, seatsNote(recordedSeat))
	stdout, code := shim(t, evPreCompact, hooktest.Recorded(t, "subagent-compaction/subagent-precompact", dir), dir)
	if code != 0 {
		t.Fatalf("exit %d", code)
	}
	snaps := snapshots(t, dir)
	if len(snaps) != 1 || snaps[0] != "20260728T120000Z-auto-"+recordedSeat+".md" {
		t.Fatalf("snapshots = %v, want the seat's own seal", snaps)
	}
	r := rows(t, dir)
	if len(r) != 1 || r[0]["agent_id"] != recordedSeat || r[0]["seal_trigger"] != "precompact" {
		t.Errorf("rows = %v, want one precompact row naming the seat", r)
	}
	if !strings.Contains(stdout, "the validation loop") {
		t.Errorf("the seat's summarizer was not steered from the seat's own note: %q", stdout)
	}
}

// A seat finishing is a seam of the session's note: SubagentStop always names the agent that
// finished, and the live note is sealed whoever wrote it, keyed by the seat.
func TestASeatFinishingSealsTheSessionsNote(t *testing.T) {
	dir := sealProject(t, sampleNote)
	stdout, code := shim(t, evSubagentStop, hooktest.Recorded(t, "subagent-compaction/subagent-subagentstop", dir), dir)
	if code != 0 || stdout != "" {
		t.Fatalf("SubagentStop stays silent and never blocks: exit %d, stdout %q", code, stdout)
	}
	if s := snapshots(t, dir); len(s) != 1 || !strings.Contains(s[0], recordedSeat) {
		t.Fatalf("snapshots = %v, want one seal of the session's note keyed by the seat", s)
	}
	r := rows(t, dir)
	if len(r) != 1 || r[0]["agent_id"] != recordedSeat || r[0]["seal_trigger"] != "seat_return" {
		t.Errorf("rows = %v, want one seat_return row naming the seat", r)
	}
}

// The seat's own note is sealed when the seat finishes, keyed by the seat.
func TestASeatFinishingSealsItsOwnNote(t *testing.T) {
	dir := sealProject(t, seatsNote(recordedSeat))
	stdout, code := shim(t, evSubagentStop, hooktest.Recorded(t, "subagent-compaction/subagent-subagentstop", dir), dir)
	if code != 0 || stdout != "" {
		t.Fatalf("SubagentStop stays silent and never blocks: exit %d, stdout %q", code, stdout)
	}
	snaps := snapshots(t, dir)
	if len(snaps) != 1 || snaps[0] != "20260728T120000Z-seat-general-purpose-"+recordedSeat+".md" {
		t.Fatalf("snapshots = %v, want the seat's own seal", snaps)
	}
	r := rows(t, dir)
	if len(r) != 1 || r[0]["agent_id"] != recordedSeat || r[0]["seal_trigger"] != "seat_return" {
		t.Errorf("rows = %v, want one seat_return row naming the seat", r)
	}
}
