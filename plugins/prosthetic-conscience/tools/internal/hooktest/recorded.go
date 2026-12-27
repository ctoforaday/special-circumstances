package hooktest

import (
	"embed"
	"encoding/json"
	"testing"
)

// recorded holds hook payloads as a client sent them, one file per event.
//
// testdata/subagent-compaction is one sequence from Claude Code 2.1.358: a session starts, its
// subagent's context compacts, the subagent finishes. Every key is as recorded. The values that
// name the machine or the run are neutral: the ids, the paths, and the summary text. In it the
// subagent's PreCompact, SessionStart (source compact), PostCompact and SubagentStop each carry
// the subagent's agent_id and agent_type beside the PARENT's session_id and transcript_path; the
// session's own SessionStart carries no agent_id. The summarizer's SubagentStop is the compaction's
// own agent finishing: no agent_type, and an agent_transcript_path no file is written at.
//
//go:embed testdata
var recorded embed.FS

// Recorded returns a recorded payload with its cwd set to projectDir, so the hook under test
// resolves the test's own project where the recording named the recorder's. name is the file's
// path under testdata, without the extension.
func Recorded(t testing.TB, name, projectDir string) string {
	t.Helper()
	raw, err := recorded.ReadFile("testdata/" + name + ".json")
	if err != nil {
		t.Fatalf("no recorded payload %q: %v", name, err)
	}
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err != nil {
		t.Fatalf("recorded payload %q is not a JSON object: %v", name, err)
	}
	if _, ok := payload["cwd"]; !ok {
		t.Fatalf("recorded payload %q carries no cwd to point at the test's project", name)
	}
	cwd, err := json.Marshal(projectDir)
	if err != nil {
		t.Fatal(err)
	}
	payload["cwd"] = cwd
	out, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	return string(out)
}
