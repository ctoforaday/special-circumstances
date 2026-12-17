// Package hookinvocation tests the SHIPPED COMMAND LINES against the BUILT BINARIES.
//
// Nothing else in this plugin does. Every other test constructs a run() and calls it
// in-process, which cannot see the two failures that actually shipped:
//
//   - `1082275` — the hook could not run the binary it names, so the plugin disabled
//     every session it was installed into. In-process tests were green throughout.
//   - `e40b35d` — the hook was registered as a verb rather than a program.
//
// Both are properties of the COMMAND STRING and the PROCESS, not of any function. This
// file reads hooks.json, builds what it names, runs it the way the client would, and
// asserts the I/O contract that the client actually depends on.
package hookinvocation

import (
	"bytes"
	"encoding/json"
	"github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/hooktest"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
	"time"

	st "github.com/ctoforaday/special-circumstances/plugins/prosthetic-conscience/tools/internal/secrets/secretstest"
	"github.com/ctoforaday/special-circumstances/shared/buildid"
)

// binRef pulls the binary name out of the shipped command string. The commands are
// `B="${CLAUDE_PLUGIN_ROOT}/libexec/<name>"; if [ -x "$B" ] …`, and that shape is itself
// load-bearing: a bare path to a missing binary is what disabled sessions in 1082275,
// so the wrapper degrades instead of failing the event.
var binRef = regexp.MustCompile(`\$\{CLAUDE_PLUGIN_ROOT\}/libexec/([a-z0-9-]+)`)

// agyBinRef pulls the binary name out of the Antigravity root hooks.json command string (`B="$R/libexec/<name>"`).
var agyBinRef = regexp.MustCompile(`\$R/libexec/([a-z0-9-]+)`)

type hooksFile struct {
	Hooks map[string][]struct {
		Matcher string `json:"matcher"`
		Hooks   []struct {
			Type    string `json:"type"`
			Command string `json:"command"`
		} `json:"hooks"`
	} `json:"hooks"`
}

func load(t *testing.T) hooksFile {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", ".claude-plugin", "hooks.json"))
	if err != nil {
		t.Fatalf("cannot read the shipped hooks.json: %v", err)
	}
	var h hooksFile
	if err := json.Unmarshal(b, &h); err != nil {
		t.Fatalf("shipped hooks.json is not valid JSON: %v", err)
	}
	if len(h.Hooks) == 0 {
		t.Fatal("hooks.json declares no hooks; this test would pass vacuously")
	}
	return h
}

// registered maps each event to the binary it invokes.
func registered(t *testing.T) map[string]string {
	t.Helper()
	out := map[string]string{}
	for event, entries := range load(t).Hooks {
		for _, e := range entries {
			for _, h := range e.Hooks {
				m := binRef.FindStringSubmatch(h.Command)
				if m == nil {
					t.Errorf("%s: command names no ${CLAUDE_PLUGIN_ROOT}/libexec/<binary>: %q", event, h.Command)
					continue
				}
				out[event] = m[1]
			}
		}
	}
	return out
}

// REGISTRATION PARITY, which NOTHING ELSE GATES.
//
// scripts/pluginparity does not read hooks.json (grep returns 0) and the only hooks.json
// check in CI tests bootstrap-guard degradation. So a binary that is built, declared in
// requirements.json and counted in the docs — but never registered — passes every other
// command in the suite, and sits on disk doing nothing while the gates read green.
//
// This is the check for the direction that matters: every registration must name a
// binary that exists. The reverse (a cmd/ with no registration) is deliberately NOT an
// error — sc-doctor is a command an operator runs, not a hook.
func TestEveryRegistrationNamesABinaryThatExists(t *testing.T) {
	for event, bin := range registered(t) {
		if _, err := os.Stat(filepath.Join("..", "..", "cmd", bin)); err != nil {
			t.Errorf("%s registers %q, which has no cmd/ directory: %v", event, bin, err)
		}
	}
}

// The degradation wrapper is not decoration. A bare path to a missing binary made every
// hook fail its event, which disabled the session (1082275). Every command must test for
// the binary and exit cleanly when it is absent.
func TestEveryCommandDegradesWhenTheBinaryIsMissing(t *testing.T) {
	for event, entries := range load(t).Hooks {
		for _, e := range entries {
			for _, h := range e.Hooks {
				if !strings.Contains(h.Command, "if [ -x") {
					t.Errorf("%s: command does not check the binary exists before running it — "+
						"a missing binary would fail the event rather than degrade:\n%s", event, h.Command)
				}
			}
		}
	}
	// And prove the degradation actually works, rather than trusting the shape: run one
	// command with a plugin root that holds no binaries at all.
	var cmd *exec.Cmd
	for _, entries := range load(t).Hooks {
		cmd = exec.Command("bash", "-c", entries[0].Hooks[0].Command)
		break
	}
	cmd.Env = append(os.Environ(), "CLAUDE_PLUGIN_ROOT="+t.TempDir())
	cmd.Stdin = strings.NewReader("{}")
	out, err := cmd.Output()
	if err != nil {
		t.Errorf("a hook with no binary present exited non-zero (%v); it must degrade, not fail the event", err)
	}
	if len(out) != 0 {
		t.Errorf("a degraded hook wrote to STDOUT: %q — stdout is the client's channel and must stay clean", out)
	}
}

// build compiles every registered binary once, into one directory laid out the way the
// plugin ships: <root>/libexec/<name>.
func build(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	bin := filepath.Join(root, "libexec")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, name := range registered(t) {
		if seen[name] {
			continue
		}
		seen[name] = true
		cmd := exec.Command("go", "build", "-o", filepath.Join(bin, buildid.ExeName(name)), "./cmd/"+name)
		cmd.Dir = filepath.Join("..", "..") // the tools module root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("building %s: %v\n%s", name, err, out)
		}
	}
	return root
}

// stdoutContract is what the CLIENT does with a hook's stdout, per event.
//
// It differs by event, which is exactly why this must be asserted rather than assumed:
// PreCompact's stdout becomes the custom compact instructions (spike §5, VERIFIED), so
// plain prose there is correct. Everywhere else the client parses stdout as the
// hookSpecificOutput document, so anything that is neither empty nor JSON is corruption
// — and it fails silently, because a client that cannot parse it simply ignores it.
func stdoutContract(event string) string {
	if event == "PreCompact" {
		return "prose" // becomes the compact instructions
	}
	return "json-or-empty"
}

// marshal builds a payload the way the client does. Concatenating a path into a JSON
// literal is not portable: on Windows the separators become escape sequences, and \t is
// a tab.
func marshal(t *testing.T, kv map[string]any) string {
	t.Helper()
	b, err := json.Marshal(kv)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// THE I/O CONTRACT, against the real processes, with the payloads a client sends and
// several it never would.
func TestTheShippedBinariesHonourTheIOContract(t *testing.T) {
	root := build(t)
	project := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".claude", "checkpoints"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, ".claude", "checkpoints", "CHECKPOINT.md"),
		[]byte("---\nschema: 3\nwritten_at: 2026-08-23T00:00:00Z\n---\n## Validation loop\n1. go test ./...\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	payloads := map[string]string{
		"realistic":   marshal(t, map[string]any{"session_id": "s1", "cwd": project, "hook_event_name": "X", "trigger": "auto", "stop_hook_active": false}),
		"empty":       ``,
		"not json":    `{`,
		"json null":   `null`,
		"wrong types": `{"session_id":42,"cwd":[],"stop_hook_active":"yes"}`,
	}

	for event, name := range registered(t) {
		for label, payload := range payloads {
			t.Run(event+"/"+label, func(t *testing.T) {
				cmd := exec.Command(filepath.Join(root, "libexec", buildid.ExeName(name)))
				cmd.Env = append(os.Environ(),
					"CLAUDE_PLUGIN_ROOT="+root,
					"CLAUDE_PROJECT_DIR="+project,
				)
				cmd.Dir = project
				cmd.Stdin = strings.NewReader(payload)
				var out, errb strings.Builder
				cmd.Stdout, cmd.Stderr = &out, &errb

				done := make(chan error, 1)
				if err := cmd.Start(); err != nil {
					t.Fatalf("cannot start %s: %v", name, err)
				}
				go func() { done <- cmd.Wait() }()
				select {
				case err := <-done:
					// A hook that exits non-zero can deny a tool call or fail an event. None
					// of these are gates, so all of them must exit 0 whatever they are fed.
					if err != nil {
						t.Errorf("%s (%s) exited non-zero: %v\nstderr: %s", name, label, err, errb.String())
					}
				case <-time.After(20 * time.Second):
					_ = cmd.Process.Kill()
					t.Fatalf("%s (%s) did not terminate — a hanging hook stalls the event", name, label)
				}

				s := strings.TrimSpace(out.String())
				if s == "" {
					return // silence is always contract-clean
				}
				switch stdoutContract(event) {
				case "json-or-empty":
					var any map[string]any
					if err := json.Unmarshal([]byte(s), &any); err != nil {
						t.Errorf("%s (%s) wrote non-JSON to stdout, which the client parses as its "+
							"response document and will silently ignore:\n%s", name, label, s)
					}
				case "prose":
					// PreCompact's stdout IS the instruction text; any content is valid. What
					// would not be is JSON pretending to be a response document.
					if strings.HasPrefix(s, "{") {
						t.Errorf("%s (%s) wrote a JSON document to stdout, but this event's stdout "+
							"becomes the compact instructions verbatim:\n%s", name, label, s)
					}
				}
			})
		}
	}
}

// THE SECRETS GATE, as the client runs it: hooks.json's PreToolUse command, through bash, on the
// built binary. A key of each vendor is refused under its gitleaks rule id, and the key reaches
// neither stdout nor stderr — gitleaks logs findings, secret included, unless told not to.
func TestTheShippedSecretsGateRefusesWithoutEchoing(t *testing.T) {
	root := build(t)
	var command string
	for _, e := range load(t).Hooks["PreToolUse"] {
		for _, h := range e.Hooks {
			command = h.Command
		}
	}
	if command == "" {
		t.Fatal("hooks.json registers no PreToolUse command")
	}
	for _, f := range st.Vendors {
		key := st.Key(f.Name)
		payload, _ := json.Marshal(map[string]any{"tool_name": "Bash", "tool_input": map[string]string{"command": "echo " + key}})
		cmd := exec.Command("bash", "-c", command)
		cmd.Env = append(os.Environ(), "CLAUDE_PLUGIN_ROOT="+root, "CLAUDE_PROJECT_DIR="+t.TempDir())
		cmd.Stdin = strings.NewReader(string(payload))
		var out, errb strings.Builder
		cmd.Stdout, cmd.Stderr = &out, &errb
		if err := cmd.Run(); err != nil {
			t.Fatalf("%s: the hook exited non-zero: %v\n%s", f.Name, err, errb.String())
		}
		if !strings.Contains(out.String(), `"permissionDecision":"deny"`) || !strings.Contains(out.String(), f.Rule) {
			t.Errorf("%s: not refused under %s: %s", f.Name, f.Rule, out.String())
		}
		for _, w := range []string{key, key[len(key)-16:]} {
			if strings.Contains(out.String()+errb.String(), w) {
				t.Fatalf("%s: the key reached the hook's output", f.Name)
			}
		}
	}
}

type agyHookEntry struct {
	Command string `json:"command"`
	Matcher string `json:"matcher"`
	Hooks   []struct {
		Command string `json:"command"`
	} `json:"hooks"`
}

func loadAntigravityHooks(t *testing.T) map[string][]string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "..", "hooks.json"))
	if err != nil {
		t.Fatalf("cannot read root Antigravity hooks.json: %v", err)
	}
	var raw map[string]map[string][]agyHookEntry
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatalf("root hooks.json is not valid JSON: %v", err)
	}
	out := map[string][]string{}
	for _, events := range raw {
		for ev, list := range events {
			for _, item := range list {
				if item.Command != "" {
					out[ev] = append(out[ev], item.Command)
				}
				for _, h := range item.Hooks {
					if h.Command != "" {
						out[ev] = append(out[ev], h.Command)
					}
				}
			}
		}
	}
	if len(out) == 0 {
		t.Fatal("root hooks.json declares no hooks")
	}
	return out
}

// validateStrictAgyStdout decodes stdout with DisallowUnknownFields against the exact .exa.hooks_pb.*HookResult schema.
func validateStrictAgyStdout(t *testing.T, event, stdout string) {
	t.Helper()
	s := strings.TrimSpace(stdout)
	if s == "" {
		return
	}
	dec := json.NewDecoder(bytes.NewReader([]byte(s)))
	dec.DisallowUnknownFields()

	switch event {
	case "SessionStart", "PreInvocation", "PostInvocation":
		var res struct {
			InjectSteps []struct {
				EphemeralMessage string `json:"ephemeralMessage"`
				SystemMessage    *struct {
					SystemMessage string         `json:"systemMessage"`
					Metadata      map[string]any `json:"metadata"`
				} `json:"systemMessage"`
				ErrorMessage *struct {
					ModelMessage string `json:"modelMessage"`
					UserMessage  string `json:"userMessage"`
				} `json:"errorMessage"`
			} `json:"injectSteps"`
			TerminationBehavior string `json:"terminationBehavior"`
		}
		if err := dec.Decode(&res); err != nil {
			t.Errorf("%s stdout failed strict .exa.hooks_pb schema: %v\nstdout: %s", event, err, s)
		}
	case "PreToolUse":
		var res struct {
			Decision   string         `json:"decision"`
			Reason     string         `json:"reason"`
			DenyReason string         `json:"deny_reason"`
			Overwrite  map[string]any `json:"overwrite"`
		}
		if err := dec.Decode(&res); err != nil {
			t.Errorf("%s stdout failed strict .exa.hooks_pb.PreToolHookResult schema: %v\nstdout: %s", event, err, s)
		}
	case "PostToolUse":
		var res struct{}
		if err := dec.Decode(&res); err != nil {
			t.Errorf("%s stdout failed strict .exa.hooks_pb.PostToolHookResult schema: %v\nstdout: %s", event, err, s)
		}
	case "Stop":
		var res struct {
			Decision string `json:"decision"`
			Reason   string `json:"reason"`
		}
		if err := dec.Decode(&res); err != nil {
			t.Errorf("%s stdout failed strict .exa.hooks_pb.StopHookResult schema: %v\nstdout: %s", event, err, s)
		}
	default:
		t.Fatalf("unhandled Antigravity event %q", event)
	}
}

func TestAntigravityHooksResolveAndHonourStrictProtojsonContract(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("hooks.json invokes POSIX sh")
	}
	root := build(t)
	project := t.TempDir()
	pluginData := t.TempDir()
	if err := os.MkdirAll(filepath.Join(project, ".claude", "checkpoints"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(project, ".claude", "checkpoints", "CHECKPOINT.md"),
		[]byte("---\nschema: 3\nwritten_at: 2026-08-23T00:00:00Z\n---\n## Validation loop\n1. go test ./...\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	agyHooks := loadAntigravityHooks(t)
	for event, cmds := range agyHooks {
		for _, command := range cmds {
			m := agyBinRef.FindStringSubmatch(command)
			if m == nil {
				t.Fatalf("%s command names no $R/libexec/<binary>: %q", event, command)
			}
			binName := m[1]
			if _, err := os.Stat(filepath.Join("..", "..", "cmd", binName)); err != nil {
				t.Errorf("%s registers %q, which has no cmd/ directory: %v", event, binName, err)
			}

			// 1. Degrades cleanly when binary is missing
			emptyPluginDir := t.TempDir()
			degCmd := exec.Command("sh", "-c", command)
			degCmd.Dir = emptyPluginDir
			degCmd.Env = append(os.Environ(), "PLUGIN_ROOT="+emptyPluginDir, "PLUGIN_DATA="+pluginData)
			degCmd.Stdin = strings.NewReader("{}")
			if out, err := degCmd.Output(); err != nil || len(out) != 0 {
				t.Errorf("%s command failed to degrade cleanly when binary missing: err=%v out=%q", event, err, out)
			}

			// 2. Runs against built binary with agy 1.5.4-1.5.6 payload and satisfies strict .exa.hooks_pb schema
			payload := marshal(t, map[string]any{
				"hookEventName":      event,
				"conversationId":     "conv-agy-1873",
				"cwd":                project,
				"workspacePaths":     []string{project},
				"invocationNum":      0,
				"continuationActive": false,
				"toolCall": map[string]any{
					"id":   "call_1873",
					"name": "run_command",
					"args": map[string]any{"CommandLine": "echo ok"},
				},
			})
			runCmd := exec.Command("sh", "-c", command)
			runCmd.Dir = root
			runCmd.Env = append(os.Environ(),
				"ANTIGRAVITY_CONVERSATION_ID=conv-agy-1873",
				"PLUGIN_ROOT="+root,
				"PLUGIN_DATA="+pluginData,
			)
			runCmd.Stdin = strings.NewReader(payload)
			var out, errb strings.Builder
			runCmd.Stdout, runCmd.Stderr = &out, &errb
			if err := runCmd.Run(); err != nil {
				t.Errorf("%s (%s) exited non-zero: %v\nstderr: %s", event, binName, err, errb.String())
			}
			validateStrictAgyStdout(t, event, out.String())
		}
	}

	// 3. Verify Antigravity PreToolUse secrets gate denies without echoing and satisfies strict PreToolHookResult
	preCmd := agyHooks["PreToolUse"][0]
	key := st.Key(st.Vendors[0].Name)
	secPayload := marshal(t, map[string]any{
		"hookEventName":  "PreToolUse",
		"conversationId": "conv-sec-1873",
		"cwd":            project,
		"workspacePaths": []string{project},
		"toolCall": map[string]any{
			"id":   "call_sec_1",
			"name": "run_command",
			"args": map[string]any{"CommandLine": "echo " + key},
		},
	})
	secRun := exec.Command("sh", "-c", preCmd)
	secRun.Dir = root
	secRun.Env = append(os.Environ(), "ANTIGRAVITY_CONVERSATION_ID=conv-sec-1873", "PLUGIN_ROOT="+root, "PLUGIN_DATA="+pluginData)
	secRun.Stdin = strings.NewReader(secPayload)
	var secOut, secErr strings.Builder
	secRun.Stdout, secRun.Stderr = &secOut, &secErr
	if err := secRun.Run(); err != nil {
		t.Fatalf("Antigravity PreToolUse secrets gate exited non-zero: %v\n%s", err, secErr.String())
	}
	validateStrictAgyStdout(t, "PreToolUse", secOut.String())
	if !strings.Contains(secOut.String(), `"decision":"deny"`) {
		t.Errorf("Antigravity PreToolUse secrets gate did not deny: %s", secOut.String())
	}
	if strings.Contains(secOut.String()+secErr.String(), key) {
		t.Fatal("Antigravity PreToolUse secrets gate echoed the secret key")
	}
}

// No test in this package may write the developer's own state.
func TestMain(m *testing.M) { os.Exit(hooktest.Isolated(m)) }
