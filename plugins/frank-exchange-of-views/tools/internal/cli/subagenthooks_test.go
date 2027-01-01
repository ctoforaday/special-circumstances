package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/repotree"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/runlive"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatenv"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/testbuild"
)

// THE SHIPPED SUBAGENT HOOKS LAND BOTH ENDS OF A SITTING, AS THE HARNESS RUNS THEM: hooks.json's own
// SubagentStart and SubagentStop commands, through /bin/sh, against the built hook binaries with the
// built writer beside them, in a project whose live run the dispatching session leads. Every other
// test of the span stubs one link — sittinghook's join test the spawn, the fuzz the hook — so a chain
// that stopped writing closes would leave them green, and a run with no close reads zero failed
// sittings while no lens ever retires (capture's sitting-closes audit names that run).
func TestTheShippedSubagentHooksLandBothEndsOfASitting(t *testing.T) {
	if testing.Short() {
		t.Skip("builds three binaries")
	}
	if runtime.GOOS == "windows" {
		t.Skip("hooks.json's commands are /bin/sh; the record they land is platform-independent")
	}
	for _, v := range []string{seatenv.Var, seatenv.AgentVar, seatenv.TypeVar} {
		t.Setenv(v, "")
	}
	const lead, agent, agentType = "session-lead", "agent_span_01", "frank-exchange-of-views:red-chair"
	cwd := t.TempDir()
	runDir := newRun(t)
	if _, err := runlive.WriteRunLiveMarker(cwd, runDir, nil, time.Now(), "run_test", "", lead); err != nil {
		t.Fatal(err)
	}

	// THE PLUGIN ROOT the commands name, its libexec/ holding the built binaries. The writer goes beside
	// the hooks, which is where the hook looks for it.
	root := t.TempDir()
	bin := filepath.Join(root, "libexec")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"feov-subagentstart", "feov-subagentstop", "feov-sitting-write"} {
		built := testbuild.Binary(t, name)
		if err := os.Symlink(built, filepath.Join(bin, filepath.Base(built))); err != nil {
			t.Fatal(err)
		}
	}

	transcript := filepath.Join(t.TempDir(), "agent-"+agent+".jsonl")
	if err := os.WriteFile(transcript, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	asked := "Is `rm -rf $HOME` safe?\n\n## Say \"why\""
	storeQuestion(t, runDir, asked)
	var handed []string
	for _, event := range []string{"SubagentStart", "SubagentStop"} {
		body := map[string]string{"hook_event_name": event, "session_id": lead, "cwd": cwd, "agent_id": agent, "agent_type": agentType}
		if event == "SubagentStop" {
			body["agent_transcript_path"] = transcript
		}
		payload, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		// THE CLIENT STARTS AN EVENT'S COMMANDS TOGETHER, so they run together here.
		commands := shippedHookCommands(t, event)
		said := make([]string, len(commands))
		var wg sync.WaitGroup
		for i, command := range commands {
			wg.Go(func() {
				hook := exec.Command("/bin/sh", "-c", command)
				hook.Dir = cwd
				hook.Env = append(os.Environ(), "CLAUDE_PLUGIN_ROOT="+root)
				hook.Stdin = strings.NewReader(string(payload))
				var stderr strings.Builder
				hook.Stderr = &stderr
				out, err := hook.Output()
				if err != nil {
					t.Errorf("the %s hook: %v: %s", event, err, stderr.String())
				}
				if stderr.Len() > 0 {
					t.Logf("the %s hook said on stderr: %s", event, stderr.String())
				}
				said[i] = additionalContext(t, string(out))
			})
		}
		wg.Wait()
		for _, text := range said {
			if text != "" {
				handed = append(handed, text)
			}
		}
	}

	// ONE DISPATCH, TWO CONTEXTS: the seat's work and the question its run was asked, each once.
	questions, works := 0, 0
	for _, text := range handed {
		questions += strings.Count(text, asked)
		if strings.Contains(text, `"seat": "red-chair"`) {
			works++
		}
	}
	if len(handed) != 2 || questions != 1 || works != 1 {
		t.Errorf("the dispatch handed %d context(s), the question %d time(s), the work %d time(s): %q", len(handed), questions, works, handed)
	}

	m, err := record.MergedEvents(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	opened, closed := 0, 0
	for _, e := range m.Events {
		switch {
		case e.GetSittingOpen().GetAgentId() == agent:
			opened++
		case e.GetSittingClose().GetAgentId() == agent:
			closed++
			if got := e.GetSittingClose().GetAgentTranscriptPath(); got != transcript {
				t.Errorf("the close names transcript %q, want the one SubagentStop carried, %q", got, transcript)
			}
		}
	}
	if opened != 1 || closed != 1 {
		t.Fatalf("agent %s's sitting has %d opening(s) and %d close(s) on the record, want one of each", agent, opened, closed)
	}
	sittings, err := record.AgentSittings(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	if len(sittings) != 1 || sittings[0].SeatID != "red-chair" || !sittings[0].Closed {
		t.Errorf("the record joins the hooks' ends as %+v, want one closed red-chair sitting", sittings)
	}
}

// storeQuestion stores question in runDir's settings, as setup does.
func storeQuestion(t *testing.T, runDir, question string) {
	t.Helper()
	b, err := json.Marshal(record.RunConfig{Topic: question})
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(runDir, record.InputsDir)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, record.RunConfigName), b, 0o644); err != nil {
		t.Fatal(err)
	}
}

// additionalContext is what a hook that printed out hands its seat, "" where it hands nothing.
func additionalContext(t *testing.T, out string) string {
	t.Helper()
	if strings.TrimSpace(out) == "" {
		return ""
	}
	var doc struct {
		HookSpecificOutput struct {
			AdditionalContext string `json:"additionalContext"`
		} `json:"hookSpecificOutput"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Errorf("a hook printed %q: %v", out, err)
	}
	return doc.HookSpecificOutput.AdditionalContext
}

// shippedHookCommands is event's commands in the shipped .claude-plugin/hooks.json, in its order.
func shippedHookCommands(t *testing.T, event string) []string {
	t.Helper()
	path, err := repotree.Plugin(".claude-plugin", "hooks.json")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var manifest struct {
		Hooks map[string][]struct {
			Hooks []struct {
				Command string `json:"command"`
			} `json:"hooks"`
		} `json:"hooks"`
	}
	if err := json.Unmarshal(raw, &manifest); err != nil {
		t.Fatalf("hooks.json does not parse: %v", err)
	}
	var commands []string
	for _, m := range manifest.Hooks[event] {
		for _, h := range m.Hooks {
			commands = append(commands, h.Command)
		}
	}
	if len(commands) == 0 {
		t.Fatalf("hooks.json holds no %s command", event)
	}
	return commands
}
