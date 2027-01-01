package cli

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/record/runtest"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/runlive"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatclass"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/seatenv"
	"github.com/ctoforaday/special-circumstances/plugins/frank-exchange-of-views/tools/internal/testbuild"
	"github.com/ctoforaday/special-circumstances/shared/hookfailures"
)

// A SEAT NO DISPATCH HOOK REACHED, AS THE HARNESS RUNS THE REST: a resumed run fires no SubagentStart, so
// the shipped PostToolUse command hands a seat the question alone on its first call and never again,
// while an agent of another configuration in the same lead session is handed nothing. And a delivery the
// binary does not know opens no sitting: it is on the failure record instead.
func TestTheShippedHooksHandAResumedSeatItsQuestion(t *testing.T) {
	if testing.Short() {
		t.Skip("builds three binaries")
	}
	if runtime.GOOS == "windows" {
		t.Skip("hooks.json's commands are /bin/sh; the record they land is platform-independent")
	}
	for _, v := range []string{seatenv.Var, seatenv.AgentVar, seatenv.TypeVar} {
		t.Setenv(v, "")
	}
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	const lead, asked = "session-lead", "Why did first-quarter costs rise?"
	cwd := t.TempDir()
	runDir := newRun(t)
	storeQuestion(t, runDir, asked)
	if _, err := runlive.WriteRunLiveMarker(cwd, runDir, nil, time.Now(), "run_test", "", lead); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	bin := filepath.Join(root, "libexec")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"feov-subagentstart", "feov-posttooluse", "feov-sitting-write"} {
		built := testbuild.Binary(t, name)
		if err := os.Symlink(built, filepath.Join(bin, filepath.Base(built))); err != nil {
			t.Fatal(err)
		}
	}
	fire := func(command, event, agent, agentType string) string {
		t.Helper()
		payload, err := json.Marshal(map[string]any{"hook_event_name": event, "session_id": lead, "cwd": cwd, "agent_id": agent, "agent_type": agentType,
			"tool_name": "Read", "tool_input": map[string]string{}, "tool_response": map[string]string{}})
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("/bin/sh", "-c", command)
		cmd.Dir, cmd.Env, cmd.Stdin = cwd, append(os.Environ(), "CLAUDE_PLUGIN_ROOT="+root), strings.NewReader(string(payload))
		out, err := cmd.Output()
		if err != nil {
			t.Fatalf("%s: %v", command, err)
		}
		return additionalContext(t, string(out))
	}
	call := func(agent, agentType string) (handed string) {
		t.Helper()
		for _, command := range shippedHookCommands(t, "PostToolUse") {
			handed += fire(command, "PostToolUse", agent, agentType)
		}
		return handed
	}

	lane := seatclass.Lane.AgentType
	if got := call("agent_resumed", lane); !strings.Contains(got, "\n\n"+asked+"\n") {
		t.Errorf("the resumed lane's first call handed %q, want the question", got)
	}
	if got := call("agent_resumed", lane); strings.Contains(got, asked) {
		t.Errorf("its second call handed the question again: %q", got)
	}
	for _, event := range []string{"SubagentStart", "PostToolUse"} {
		for _, command := range shippedHookCommands(t, event) {
			if got := fire(command, event, "agent_explore", "Explore"); got != "" {
				t.Errorf("an Explore agent of the lead's session was handed %q at %s", got, event)
			}
		}
	}

	if n := runtest.SittingsOpened(t, runtest.Open(t, runDir), "red-chair"); n != 0 {
		t.Fatalf("%d sittings before any dispatch", n)
	}
	const chair = "frank-exchange-of-views:red-chair"
	if got := fire(`"$CLAUDE_PLUGIN_ROOT/libexec/feov-subagentstart" -deliver nonsense`, "SubagentStart", "agent_chair", chair); got != "" {
		t.Errorf("a delivery the binary does not know handed %q", got)
	}
	sittings, err := record.AgentSittings(runtest.Open(t, runDir))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range sittings {
		if s.SeatID == "red-chair" {
			t.Errorf("a delivery the binary does not know opened a sitting: %+v", s)
		}
	}
	path, err := hookfailures.Path("frank-exchange-of-views")
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(path); err != nil || !strings.Contains(string(b), "nonsense") {
		t.Errorf("the unknown delivery is not on the failure record (%v): %s", err, b)
	}
}
