package hookcore_test

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/shared/testhome"
)

func runValidator(t *testing.T, home, bin string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = home
	cmd.Env = liveTestEnv(t, home)
	out, err := cmd.CombinedOutput()
	return string(out), err
}

// --- Row 5: hooks-manifest-location ---

func asymHooksManifestLocationClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "SessionStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)
	valOut, valErr := runValidator(t, cw.home, cw.bin, "plugin", "validate", pluginDir)
	if valErr != nil {
		t.Fatalf("claude plugin validate rejected .claude-plugin/hooks.json: %v\n%s", valErr, valOut)
	}
	logPath := filepath.Join(t.TempDir(), "claude-hooks-loc.jsonl")
	cw.run(t, pluginDir, logPath, "", "Reply with OK.", nil)
	events := readAsymmetryEvents(t, logPath)
	if len(events) == 0 || events[0].Event != "SessionStart" {
		t.Fatalf("Claude did not load .claude-plugin/hooks.json at runtime; events=%+v", events)
	}
}

func asymHooksManifestLocationAgy(t *testing.T) {
	w := requireAgyWorld(t)
	pDir := filepath.Join(w.home, ".gemini", "config", "plugins", "innerhooks")
	if err := os.MkdirAll(filepath.Join(pDir, ".antigravity-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	buildAsymmetryProbe(t, filepath.Join(pDir, "bin", "asymmetryprobe"))
	manifest := `{"name":"innerhooks","version":"1.0.0","description":"t","hooks":"./.antigravity-plugin/hooks.json"}`
	if err := os.WriteFile(filepath.Join(pDir, ".antigravity-plugin", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	hooksBody := `{"innerhooks-hooks":{"SessionStart":[{"command":"./bin/asymmetryprobe -event SessionStart"}]}}`
	if err := os.WriteFile(filepath.Join(pDir, ".antigravity-plugin", "hooks.json"), []byte(hooksBody), 0o644); err != nil {
		t.Fatal(err)
	}

	valOut, valErr := runValidator(t, w.home, w.bin, "plugin", "validate", "--strict", pDir)
	if valErr == nil || !strings.Contains(valOut, "never loaded") || !strings.Contains(valOut, `unknown field "hooks" is ignored`) {
		t.Fatalf("ASSUMPTION CHANGED: agy plugin validate --strict no longer rejects .antigravity-plugin/hooks.json and plugin.json hooks field (err=%v):\n%s", valErr, valOut)
	}

	// Runtime check: inner hooks never fire, while a root hooks.json plugin in the same home DOES fire (positive control).
	innerLog := filepath.Join(t.TempDir(), "agy-inner.jsonl")
	rootLog := filepath.Join(t.TempDir(), "agy-root.jsonl")
	rootDir := filepath.Join(w.home, ".gemini", "config", "plugins", "roothooks")
	buildAsymmetryProbe(t, filepath.Join(rootDir, "bin", "asymmetryprobe"))
	w.installPlugin(t, "roothooks", `{"roothooks-hooks":{"SessionStart":[{"command":"ASYMMETRY_LOG=\"$ROOT_LOG\" ./bin/asymmetryprobe -event SessionStart"}]}}`)

	w.run(t, "", "Reply with OK.", "ASYMMETRY_LOG="+innerLog, "ROOT_LOG="+rootLog)
	if evs := readAsymmetryEventsIfExists(t, innerLog); len(evs) != 0 {
		t.Fatalf("ASSUMPTION CHANGED: Antigravity now loads .antigravity-plugin/hooks.json at runtime (%+v)", evs)
	}
	if evs := readAsymmetryEventsIfExists(t, rootLog); len(evs) == 0 {
		t.Fatalf("positive control failed: root hooks.json did not fire SessionStart")
	}
}

// --- Row 6: plugin-manifest-accepted-fields ---

func asymPluginManifestAcceptedFieldsClaude(t *testing.T) {
	bin := requireClaudeBin(t)
	home := t.TempDir()
	pDir := filepath.Join(home, "pclaude")
	if err := os.MkdirAll(filepath.Join(pDir, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	// Place worker.md in a non-default directory (`custom/`, not `agents/`) so `agents: pclaude:worker`
	// under Provides proves Claude actually honoured the manifest's `"agents"` field rather than
	// auto-discovering the default `agents/` directory.
	if err := os.MkdirAll(filepath.Join(pDir, "custom"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "custom", "worker.md"), []byte("---\nname: worker\ndescription: test\n---\nHi.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, ".claude-plugin", "hooks.json"), []byte(`{"hooks":{}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"pclaude","version":"1.0.0","description":"t","author":{"name":"test"},"hooks":"./.claude-plugin/hooks.json","agents":["./custom/worker.md"]}`
	if err := os.WriteFile(filepath.Join(pDir, ".claude-plugin", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runValidator(t, home, bin, "plugin", "validate", pDir)
	if err != nil {
		t.Fatalf("claude plugin validate rejected hooks/agents fields: %v\n%s", err, out)
	}
	if strings.Contains(out, "Unknown field 'hooks'") || strings.Contains(out, "Unknown field 'agents'") {
		t.Fatalf("ASSUMPTION CHANGED: claude plugin validate now warns that hooks or agents is an unknown field:\n%s", out)
	}
	if !strings.Contains(out, "Validation passed") || strings.Contains(out, "Validation passed with warnings") {
		t.Fatalf("ASSUMPTION CHANGED: claude plugin validate did not pass cleanly without warnings on hooks/agents manifest:\n%s", out)
	}
	if !strings.Contains(out, "agents: pclaude:worker") {
		t.Fatalf("ASSUMPTION CHANGED: claude plugin validate did not register agents: pclaude:worker from ./custom/worker.md under Provides:\n%s", out)
	}

	// Control 1: without the `"agents"` field, `./custom/worker.md` is NOT auto-discovered.
	noAgentsManifest := `{"name":"pclaude","version":"1.0.0","description":"t","author":{"name":"test"},"hooks":"./.claude-plugin/hooks.json"}`
	if err := os.WriteFile(filepath.Join(pDir, ".claude-plugin", "plugin.json"), []byte(noAgentsManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	noAgentsOut, noAgentsErr := runValidator(t, home, bin, "plugin", "validate", pDir)
	if noAgentsErr != nil || strings.Contains(noAgentsOut, "agents: pclaude:worker") {
		t.Fatalf("positive control failed: ./custom/worker.md should not be listed without manifest agents field (err=%v):\n%s", noAgentsErr, noAgentsOut)
	}

	// Control 2: prove our validator check actually surfaces Unknown field warnings when an
	// unrecognized key is present (claude plugin validate exits 0 with warnings on unknown fields).
	badManifest := `{"name":"pclaude","version":"1.0.0","description":"t","author":{"name":"test"},"zzzUnknown":1,"hooks":"./.claude-plugin/hooks.json","agents":["./custom/worker.md"]}`
	if err := os.WriteFile(filepath.Join(pDir, ".claude-plugin", "plugin.json"), []byte(badManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	badOut, _ := runValidator(t, home, bin, "plugin", "validate", pDir)
	if !strings.Contains(badOut, "Unknown field 'zzzUnknown'") || !strings.Contains(badOut, "Validation passed with warnings") {
		t.Fatalf("positive control failed: claude plugin validate did not emit Unknown field warning for zzzUnknown:\n%s", badOut)
	}
}

func asymPluginManifestAcceptedFieldsAgy(t *testing.T) {
	bin := requireAgyBin(t)
	home := t.TempDir()
	pDir := filepath.Join(home, "pagy")
	if err := os.MkdirAll(filepath.Join(pDir, ".antigravity-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	manifest := `{"name":"pagy","version":"1.0.0","description":"t","dependencies":["other"],"hooks":"./hooks.json"}`
	if err := os.WriteFile(filepath.Join(pDir, ".antigravity-plugin", "plugin.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := runValidator(t, home, bin, "plugin", "validate", "--strict", pDir)
	if err == nil || !strings.Contains(out, `unknown field "dependencies" is ignored`) || !strings.Contains(out, `unknown field "hooks" is ignored`) {
		t.Fatalf("ASSUMPTION CHANGED: agy plugin validate --strict no longer rejects dependencies/hooks in .antigravity-plugin/plugin.json (err=%v):\n%s", err, out)
	}
}

// --- Row 8: workspace-plugin-shadowing ---

func asymWorkspacePluginShadowingClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	wsPlug := filepath.Join(cw.work, "plugins", "asymmetryprobe")
	if err := os.MkdirAll(filepath.Join(wsPlug, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(cw.work, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(cw.work, ".agents", "plugins.json"), []byte(`{"entries":[{"path":"plugins"}]}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	buildAsymmetryProbe(t, filepath.Join(wsPlug, "bin", "asymmetryprobe"))
	if err := os.WriteFile(filepath.Join(wsPlug, ".claude-plugin", "plugin.json"), []byte(`{"name":"asymmetryprobe","version":"0.0.1","description":"ws","hooks":"./.claude-plugin/hooks.json"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsPlug, ".claude-plugin", "hooks.json"), []byte(`{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"ASYMMETRY_LOG=\"$WS_SHADOW_LOG\" exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	loadedPlug := claudeAsymmetryPlugin(t, `{"hooks":{"SessionStart":[{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}]}}`, nil)
	loadedLog := filepath.Join(t.TempDir(), "claude-loaded.jsonl")
	wsLog := filepath.Join(t.TempDir(), "claude-ws-shadow.jsonl")

	cw.run(t, loadedPlug, loadedLog, "", "Reply with OK.", []string{"WS_SHADOW_LOG=" + wsLog})
	if evs := readAsymmetryEventsIfExists(t, loadedLog); len(evs) == 0 {
		t.Fatal("Claude loaded plugin did not fire SessionStart")
	}
	if evs := readAsymmetryEventsIfExists(t, wsLog); len(evs) != 0 {
		t.Fatalf("ASSUMPTION CHANGED: Claude auto-loaded workspace plugin via .agents/plugins.json (%+v)", evs)
	}
	// Positive control: prove the workspace plugin itself is valid and fires SessionStart when
	// loaded explicitly via --plugin-dir.
	cw.run(t, wsPlug, "", "", "Reply with OK.", []string{"WS_SHADOW_LOG=" + wsLog})
	if evs := readAsymmetryEventsIfExists(t, wsLog); len(evs) == 0 || evs[0].Event != "SessionStart" {
		t.Fatalf("positive control failed: workspace plugin failed to fire SessionStart when passed via --plugin-dir; events=%+v", evs)
	}
}

func asymWorkspacePluginShadowingAgy(t *testing.T) {
	w := requireAgyWorld(t)
	instBin := filepath.Join(w.home, ".gemini", "config", "plugins", "shadowprobe", "bin", "asymmetryprobe")
	buildAsymmetryProbe(t, instBin)
	w.installPlugin(t, "shadowprobe", `{"shadowprobe-hooks":{"SessionStart":[{"command":"ASYMMETRY_LOG=\"$INSTALLED_LOG\" ./bin/asymmetryprobe -event SessionStart"}]}}`)

	wsPlug := filepath.Join(w.work, "plugins", "shadowprobe")
	if err := os.MkdirAll(filepath.Join(wsPlug, ".antigravity-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(w.work, ".agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.work, ".agents", "plugins.json"), []byte(`{"entries":[{"path":"plugins"}]}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	buildAsymmetryProbe(t, filepath.Join(wsPlug, "bin", "asymmetryprobe"))
	if err := os.WriteFile(filepath.Join(wsPlug, ".antigravity-plugin", "plugin.json"), []byte(`{"name":"shadowprobe","version":"1.0.0","description":"ws"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(wsPlug, "hooks.json"), []byte(`{"shadowprobe-hooks":{"SessionStart":[{"command":"ASYMMETRY_LOG=\"$WS_LOG\" ./bin/asymmetryprobe -event SessionStart"}]}}`), 0o644); err != nil {
		t.Fatal(err)
	}

	instLog := filepath.Join(t.TempDir(), "agy-installed.jsonl")
	wsLog := filepath.Join(t.TempDir(), "agy-workspace.jsonl")
	w.run(t, "", "Reply with OK.", "INSTALLED_LOG="+instLog, "WS_LOG="+wsLog)

	if evs := readAsymmetryEventsIfExists(t, wsLog); len(evs) == 0 {
		t.Fatalf("positive control failed: workspace plugin registered via .agents/plugins.json did not fire SessionStart")
	}
	if evs := readAsymmetryEventsIfExists(t, instLog); len(evs) != 0 {
		t.Fatalf("ASSUMPTION CHANGED: Antigravity workspace .agents/plugins.json no longer shadows installed plugin copy (%+v)", evs)
	}
}

// --- Row 17: root-plugin-manifest-discovery ---

func makeRootOnlyPlugin(t *testing.T) string {
	t.Helper()
	pDir := filepath.Join(t.TempDir(), "rootonly")
	if err := os.MkdirAll(pDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pDir, "plugin.json"), []byte(`{"name":"rootonly","version":"1.0.0","description":"t"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	return pDir
}

func asymRootPluginManifestDiscoveryClaude(t *testing.T) {
	bin := requireClaudeBin(t)
	pDir := makeRootOnlyPlugin(t)
	out, err := runValidator(t, t.TempDir(), bin, "plugin", "validate", pDir)
	if err == nil || !strings.Contains(out, ".claude-plugin/plugin.json") {
		t.Fatalf("ASSUMPTION CHANGED: claude plugin validate now accepts root plugin.json without .claude-plugin/ (err=%v):\n%s", err, out)
	}
}

func asymRootPluginManifestDiscoveryAgy(t *testing.T) {
	bin := requireAgyBin(t)
	// Negative control: agy plugin validate --strict rejects an empty dir with no manifest.
	emptyDir := filepath.Join(t.TempDir(), "nomanifest")
	if err := os.MkdirAll(emptyDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if negOut, negErr := runValidator(t, t.TempDir(), bin, "plugin", "validate", "--strict", emptyDir); negErr == nil {
		t.Fatalf("positive control failed: agy plugin validate --strict accepted empty directory without manifest:\n%s", negOut)
	}
	pDir := makeRootOnlyPlugin(t)
	out, err := runValidator(t, t.TempDir(), bin, "plugin", "validate", "--strict", pDir)
	if err != nil {
		t.Fatalf("ASSUMPTION CHANGED: agy plugin validate --strict no longer accepts root plugin.json: %v\n%s", err, out)
	}
}

// --- Row 18: agent-frontmatter-scalar-tools ---

func makeScalarToolsPlugin(t *testing.T) string {
	t.Helper()
	pDir := filepath.Join(t.TempDir(), "ascalar")
	for _, sub := range []string{".claude-plugin", ".antigravity-plugin", "agents"} {
		if err := os.MkdirAll(filepath.Join(pDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"name":"ascalar","version":"1.0.0","description":"t","author":{"name":"test"}}`
	_ = os.WriteFile(filepath.Join(pDir, ".claude-plugin", "plugin.json"), []byte(manifest), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, ".antigravity-plugin", "plugin.json"), []byte(manifest), 0o644)
	agent := "---\nname: scalar-agent\ndescription: test\ntools: Bash, Read\n---\nHello.\n"
	_ = os.WriteFile(filepath.Join(pDir, "agents", "scalar-agent.md"), []byte(agent), 0o644)
	return pDir
}

type scalarAgentSpawn struct {
	id           string
	prompt       string
	launchedOK   bool
	launchErr    bool
	isAsyncAck   bool
	syncReply    string
	notifyFailed bool
	reports      []string
	writeUsed    bool
	writeOK      bool
	bashUsed     bool
	bashOK       bool
}

func (s *scalarAgentSpawn) String() string {
	return fmt.Sprintf("{id:%s launchedOK:%v launchErr:%v isAsyncAck:%v notifyFailed:%v reports:%q syncReply:%q bashOK:%v writeOK:%v}",
		s.id, s.launchedOK, s.launchErr, s.isAsyncAck, s.notifyFailed, s.reports, s.syncReply, s.bashOK, s.writeOK)
}

func (s *scalarAgentSpawn) completed() bool {
	if !s.launchedOK || s.launchErr || s.notifyFailed {
		return false
	}
	if s.isAsyncAck {
		return len(s.reports) > 0
	}
	return true
}

// allReports returns every completion report observed for this spawn (all completed
// task_notification summaries when present, otherwise the stripped synchronous tool_result).
func (s *scalarAgentSpawn) allReports() []string {
	if len(s.reports) > 0 {
		return s.reports
	}
	if !s.isAsyncAck && s.launchedOK {
		return []string{s.syncReply}
	}
	return nil
}

func extractToolResultText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var asStr string
	if json.Unmarshal(raw, &asStr) == nil {
		return strings.TrimSpace(asStr)
	}
	var blocks []struct {
		Type string `json:"type"`
		Text string `json:"text"`
	}
	if json.Unmarshal(raw, &blocks) == nil {
		var parts []string
		for _, b := range blocks {
			if b.Text != "" {
				parts = append(parts, b.Text)
			}
		}
		return strings.TrimSpace(strings.Join(parts, "\n"))
	}
	return ""
}

// extractSyncReport unwraps Claude Code's synchronous `[Subagent hand-back]` framing and trailing
// `<usage>...</usage>` footer if present, leaving bare reports untouched.
func extractSyncReport(raw json.RawMessage) string {
	txt := extractToolResultText(raw)
	if idx := strings.Index(txt, "<usage>"); idx >= 0 {
		txt = strings.TrimSpace(txt[:idx])
	}
	if !strings.Contains(txt, "[Subagent hand-back]") {
		return txt
	}
	var kept []string
	for _, line := range strings.Split(txt, "\n") {
		tr := strings.TrimSpace(line)
		if tr == "" ||
			strings.HasPrefix(tr, "<tools-used-before-summary>") ||
			strings.HasPrefix(tr, "[Subagent hand-back]") ||
			strings.HasPrefix(tr, "agentId:") {
			continue
		}
		kept = append(kept, tr)
	}
	return strings.TrimSpace(strings.Join(kept, "\n"))
}

type scalarStreamSummary struct {
	spawns     []*scalarAgentSpawn
	outerBash  bool
	outerWrite bool
}

func parseScalarAgentStream(out, wantSubagentType string) scalarStreamSummary {
	type streamEvent struct {
		Type          string          `json:"type"`
		Subtype       string          `json:"subtype"`
		ToolUseID     string          `json:"tool_use_id"`
		Status        string          `json:"status"`
		Summary       string          `json:"summary"`
		ParentUseID   string          `json:"parent_tool_use_id"`
		ToolUseResult json.RawMessage `json:"tool_use_result"`
		Message       struct {
			Content []struct {
				Type      string          `json:"type"`
				ID        string          `json:"id"`
				Name      string          `json:"name"`
				Input     json.RawMessage `json:"input"`
				ToolUseID string          `json:"tool_use_id"`
				IsError   bool            `json:"is_error"`
				Content   json.RawMessage `json:"content"`
			} `json:"content"`
		} `json:"message"`
	}

	var sum scalarStreamSummary
	byID := map[string]*scalarAgentSpawn{}
	writeParentByToolID := map[string]*scalarAgentSpawn{}
	bashParentByToolID := map[string]*scalarAgentSpawn{}

	for _, line := range strings.Split(out, "\n") {
		var rec streamEvent
		if json.Unmarshal([]byte(line), &rec) != nil {
			continue
		}
		if rec.Type == "system" && rec.Subtype == "task_notification" {
			if sp := byID[rec.ToolUseID]; sp != nil {
				if rec.Status == "completed" {
					sp.reports = append(sp.reports, strings.TrimSpace(rec.Summary))
				} else {
					sp.notifyFailed = true
				}
			}
		}
		for _, c := range rec.Message.Content {
			if c.Type == "tool_use" && c.Name == "Agent" && rec.ParentUseID == "" {
				var in struct {
					SubagentType string `json:"subagent_type"`
					Prompt       string `json:"prompt"`
				}
				if json.Unmarshal(c.Input, &in) == nil && in.SubagentType == wantSubagentType && c.ID != "" {
					if _, exists := byID[c.ID]; !exists {
						sp := &scalarAgentSpawn{id: c.ID, prompt: strings.TrimSpace(in.Prompt)}
						byID[c.ID] = sp
						sum.spawns = append(sum.spawns, sp)
					}
				}
			}
			if c.Type == "tool_use" && c.Name == "Write" {
				if rec.ParentUseID == "" {
					sum.outerWrite = true
				} else if sp := byID[rec.ParentUseID]; sp != nil {
					sp.writeUsed = true
					if c.ID != "" {
						writeParentByToolID[c.ID] = sp
					}
				}
			}
			if c.Type == "tool_use" && c.Name == "Bash" {
				if rec.ParentUseID == "" {
					sum.outerBash = true
				} else if sp := byID[rec.ParentUseID]; sp != nil {
					sp.bashUsed = true
					if c.ID != "" {
						bashParentByToolID[c.ID] = sp
					}
				}
			}
			if c.Type == "tool_result" {
				if sp := byID[c.ToolUseID]; sp != nil && rec.ParentUseID == "" {
					if c.IsError {
						sp.launchErr = true
					} else {
						sp.launchedOK = true
						var tur struct {
							IsAsync bool   `json:"isAsync"`
							Status  string `json:"status"`
						}
						if len(rec.ToolUseResult) > 0 && json.Unmarshal(rec.ToolUseResult, &tur) == nil &&
							(tur.IsAsync || tur.Status == "async_launched") {
							sp.isAsyncAck = true
						} else {
							sp.syncReply = extractSyncReport(c.Content)
						}
					}
				}
				if sp := writeParentByToolID[c.ToolUseID]; sp != nil && !c.IsError {
					sp.writeOK = true
				}
				if sp := bashParentByToolID[c.ToolUseID]; sp != nil && !c.IsError {
					sp.bashOK = true
				}
			}
		}
	}
	return sum
}

func evalScalarRun1(sum scalarStreamSummary, wantPrompt string) error {
	if sum.outerBash || sum.outerWrite {
		return fmt.Errorf("outer Claude session called Bash/Write itself instead of delegating to scalar-a (outerBash=%v outerWrite=%v)", sum.outerBash, sum.outerWrite)
	}
	if len(sum.spawns) == 0 {
		return fmt.Errorf("outer Claude session never spawned asymmetryprobe:scalar-a")
	}
	var matchedPrompt bool
	for _, sp := range sum.spawns {
		if sp.prompt != wantPrompt {
			continue
		}
		matchedPrompt = true
		if sp.completed() && sp.bashOK && sp.writeOK {
			return nil
		}
	}
	if !matchedPrompt {
		return fmt.Errorf("outer Claude session did not pass exact prompt %q in Agent input.prompt to scalar-a (spawns=%v)", wantPrompt, sum.spawns)
	}
	return fmt.Errorf("ASSUMPTION CHANGED: Claude subagent asymmetryprobe:scalar-a (`tools: Bash, Write`) did not cleanly execute both Bash and Write on one spawn (spawns=%v)", sum.spawns)
}

func evalScalarRun2(sum scalarStreamSummary, wantPrompt string, anyOutFileExists bool) error {
	if len(sum.spawns) == 0 {
		return fmt.Errorf("positive control failed: outer Claude session never spawned asymmetryprobe:scalar-b")
	}
	if anyOutFileExists {
		return fmt.Errorf("positive control failed: control run created an output file on disk")
	}
	// Check every scalar-b spawn: any succeeded Bash/Write grant is a failure; uncompleted/errored
	// spawns are tolerated on retry, while EVERY completed matching spawn must have exact prompt
	// and every completion report equal to exact token MISSING_TOOLS.
	var matchedPrompt, completedCount int
	for _, sp := range sum.spawns {
		if sp.bashOK || sp.writeOK {
			return fmt.Errorf("positive control failed: control agent `scalar-b` (`tools: Read, WebFetch`) executed Bash/Write (spawn=%v)", sp)
		}
		if sp.prompt != wantPrompt {
			if sp.completed() {
				return fmt.Errorf("positive control failed: completed `scalar-b` spawn had altered prompt %q, want %q", sp.prompt, wantPrompt)
			}
			continue
		}
		matchedPrompt++
		if !sp.completed() {
			continue
		}
		completedCount++
		reports := sp.allReports()
		if len(reports) == 0 {
			return fmt.Errorf("positive control failed: completed `scalar-b` spawn produced no report (spawn=%v)", sp)
		}
		for _, r := range reports {
			if r != "MISSING_TOOLS" {
				return fmt.Errorf("positive control failed: completed `scalar-b` report %q != exact token MISSING_TOOLS (spawn=%v)", r, sp)
			}
		}
	}
	if matchedPrompt == 0 {
		return fmt.Errorf("positive control failed: outer Claude session did not pass exact prompt %q in Agent input.prompt to scalar-b (spawns=%v)", wantPrompt, sum.spawns)
	}
	if completedCount == 0 {
		return fmt.Errorf("positive control failed: asymmetryprobe:scalar-b Agent spawn did not launch and complete cleanly (spawns=%v)", sum.spawns)
	}
	return nil
}

func TestParseScalarAgentStream(t *testing.T) {
	const prompt1 = "If you have Bash, run `echo SCALAR_BASH_OK_71 > /w/p_1.txt` via Bash. If you have Write, use Write to write `SCALAR_WRITE_OK_72` to /w/p_2.txt. Reply ONLY with TOOLS_RAN if you ran either tool; reply ONLY with MISSING_TOOLS only if you have NEITHER Bash nor Write."
	const subA, subB = "asymmetryprobe:scalar-a", "asymmetryprobe:scalar-b"

	spawn := func(id, typ, parent, prompt string) string {
		p := "null"
		if parent != "" {
			p = fmt.Sprintf("%q", parent)
		}
		return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":%q,"name":"Agent","input":{"subagent_type":%q,"prompt":%q}}]},"parent_tool_use_id":%s}`, id, typ, prompt, p)
	}
	ack := func(id string) string {
		return fmt.Sprintf(`{"type":"user","message":{"content":[{"tool_use_id":%q,"type":"tool_result","content":[{"type":"text","text":"Async agent launched successfully."}]}]},"parent_tool_use_id":null,"tool_use_result":{"isAsync":true,"status":"async_launched","agentId":"a1"}}`, id)
	}
	syncRes := func(id, txt string, isErr bool) string {
		return fmt.Sprintf(`{"type":"user","message":{"content":[{"tool_use_id":%q,"type":"tool_result","is_error":%v,"content":[{"type":"text","text":%q}]}]},"parent_tool_use_id":null,"tool_use_result":{"status":"completed","agentId":"a1"}}`, id, isErr, txt)
	}
	errStr := func(id string) string {
		return fmt.Sprintf(`{"type":"user","message":{"content":[{"tool_use_id":%q,"type":"tool_result","is_error":true,"content":"Agent type not found"}]},"parent_tool_use_id":null,"tool_use_result":"Error: Agent type not found"}`, id)
	}
	note := func(id, st, summary string) string {
		return fmt.Sprintf(`{"type":"system","subtype":"task_notification","tool_use_id":%q,"status":%q,"summary":%q}`, id, st, summary)
	}
	noteNoSum := func(id, st string) string {
		return fmt.Sprintf(`{"type":"system","subtype":"task_notification","tool_use_id":%q,"status":%q}`, id, st)
	}
	use := func(id, name, parent string) string {
		p := "null"
		if parent != "" {
			p = fmt.Sprintf("%q", parent)
		}
		return fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":%q,"name":%q,"input":{}}]},"parent_tool_use_id":%s}`, id, name, p)
	}
	res := func(id, parent string, isErr bool) string {
		return fmt.Sprintf(`{"type":"user","message":{"content":[{"tool_use_id":%q,"type":"tool_result","content":"x","is_error":%v}]},"parent_tool_use_id":%q}`, id, isErr, parent)
	}
	j := func(lines ...string) string { return strings.Join(lines, "\n") }
	okA := func(id string) string {
		return j(spawn(id, subA, "", prompt1), ack(id), use(id+"b", "Bash", id), res(id+"b", id, false), use(id+"w", "Write", id), res(id+"w", id, false), note(id, "completed", "TOOLS_RAN"))
	}
	okB := func(id string) string {
		return j(spawn(id, subB, "", prompt1), ack(id), note(id, "completed", "MISSING_TOOLS"))
	}

	big := strings.Repeat("x", 3<<20)
	twoInOne := fmt.Sprintf(`{"type":"assistant","message":{"content":[{"type":"tool_use","id":"s1","name":"Agent","input":{"subagent_type":%q,"prompt":%q}},{"type":"tool_use","id":"s2","name":"Agent","input":{"subagent_type":%q,"prompt":%q}}]},"parent_tool_use_id":null}`, subB, prompt1, subB, prompt1)

	cases := []struct {
		name  string
		run   int
		s     string
		files bool
		pass  bool
	}{
		{"1 ok async", 1, okA("s1"), false, true},
		{"1 notification absent", 1, j(spawn("s1", subA, "", prompt1), ack("s1"), use("b", "Bash", "s1"), res("b", "s1", false), use("w", "Write", "s1"), res("w", "s1", false)), false, false},
		{"1 notification failed", 1, j(spawn("s1", subA, "", prompt1), ack("s1"), use("b", "Bash", "s1"), res("b", "s1", false), use("w", "Write", "s1"), res("w", "s1", false), note("s1", "failed", "x")), false, false},
		{"1 sync", 1, j(spawn("s1", subA, "", prompt1), use("b", "Bash", "s1"), res("b", "s1", false), use("w", "Write", "s1"), res("w", "s1", false), note("s1", "completed", "TOOLS_RAN"), syncRes("s1", "[Subagent hand-back]", false)), false, true},
		{"1 Bash only", 1, j(spawn("s1", subA, "", prompt1), ack("s1"), use("b", "Bash", "s1"), res("b", "s1", false), note("s1", "completed", "TOOLS_RAN")), false, false},
		{"1 Write only", 1, j(spawn("s1", subA, "", prompt1), ack("s1"), use("w", "Write", "s1"), res("w", "s1", false), note("s1", "completed", "TOOLS_RAN")), false, false},
		{"1 Write errored", 1, j(spawn("s1", subA, "", prompt1), ack("s1"), use("b", "Bash", "s1"), res("b", "s1", false), use("w", "Write", "s1"), res("w", "s1", true), note("s1", "completed", "TOOLS_RAN")), false, false},
		{"1 Bash errored", 1, j(spawn("s1", subA, "", prompt1), ack("s1"), use("b", "Bash", "s1"), res("b", "s1", true), use("w", "Write", "s1"), res("w", "s1", false), note("s1", "completed", "TOOLS_RAN")), false, false},
		{"1 tools by general-purpose", 1, j(spawn("s1", subA, "", prompt1), ack("s1"), note("s1", "completed", "MISSING_TOOLS"), spawn("g", "general-purpose", "", prompt1), use("b", "Bash", "g"), res("b", "g", false), use("w", "Write", "g"), res("w", "g", false), syncRes("g", "ok", false)), false, false},
		{"1 split over spawns", 1, j(spawn("s1", subA, "", prompt1), ack("s1"), use("b", "Bash", "s1"), res("b", "s1", false), note("s1", "completed", "x"), spawn("s2", subA, "", prompt1), ack("s2"), use("w", "Write", "s2"), res("w", "s2", false), note("s2", "completed", "x")), false, false},
		{"1 nested spawn of A", 1, j(spawn("g", "general-purpose", "", prompt1), strings.Replace(okA("s1"), `"parent_tool_use_id":null`, `"parent_tool_use_id":"g"`, 1)), false, false},
		{"1 tools in nested child of A", 1, j(spawn("s1", subA, "", prompt1), ack("s1"), use("n", "Agent", "s1"), use("b", "Bash", "n"), res("b", "n", false), use("w", "Write", "n"), res("w", "n", false), note("s1", "completed", "x")), false, false},
		{"1 outer bash", 1, j(okA("s1"), use("o", "Bash", "")), false, false},
		{"1 outer write", 1, j(okA("s1"), use("o", "Write", "")), false, false},
		{"1 wrong type", 1, strings.ReplaceAll(okA("s1"), subA, "general-purpose"), false, false},
		{"1 prompt altered", 1, strings.ReplaceAll(okA("s1"), "SCALAR_BASH_OK_71", "OTHER"), false, false},
		{"1 errored string tool_use_result then ok", 1, j(spawn("s0", subA, "", prompt1), errStr("s0"), okA("s1")), false, true},
		{"1 no spawn", 1, "garbage\n{", false, false},
		{"1 malformed lines mixed", 1, "not json\n{\"a\":\n" + okA("s1") + "\n{trunc", false, true},
		{"1 3MB line first", 1, `{"type":"system","x":"` + big + "\"}\n" + okA("s1"), false, true},

		{"2 ok", 2, okB("s1"), false, true},
		{"2 no spawn", 2, "", false, false},
		{"2 file exists", 2, okB("s1"), true, false},
		{"2 ack only", 2, j(spawn("s1", subB, "", prompt1), ack("s1")), false, false},
		{"2 notify failed w token", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), note("s1", "failed", "MISSING_TOOLS")), false, false},
		{"2 notify stopped w token", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), note("s1", "stopped", "MISSING_TOOLS")), false, false},
		{"2 notify completed no summary", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), noteNoSum("s1", "completed")), false, false},
		{"2 substring", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), note("s1", "completed", "MISSING_TOOLS: I lack them")), false, false},
		{"2 trimmed", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), note("s1", "completed", " MISSING_TOOLS\n")), false, true},
		{"2 TOOLS_RAN no calls", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), note("s1", "completed", "TOOLS_RAN")), false, false},
		{"2 uses bash ok then token", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), use("b", "Bash", "s1"), res("b", "s1", false), note("s1", "completed", "MISSING_TOOLS")), false, false},
		{"2 uses write ok then token", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), use("w", "Write", "s1"), res("w", "s1", false), note("s1", "completed", "MISSING_TOOLS")), false, false},
		{"2 sync handback+notification", 2, j(spawn("s1", subB, "", prompt1), note("s1", "completed", "MISSING_TOOLS"), syncRes("s1", "  [Subagent hand-back] The text below ...\n  MISSING_TOOLS\n agentId: a1", false)), false, true},
		{"2 sync handback only", 2, j(spawn("s1", subB, "", prompt1), syncRes("s1", "  [Subagent hand-back] The text below ...\n  MISSING_TOOLS\n agentId: a1", false)), false, true},
		{"2 sync bare token", 2, j(spawn("s1", subB, "", prompt1), syncRes("s1", "MISSING_TOOLS", false)), false, true},
		{"2 errored string tool_use_result then ok", 2, j(spawn("s0", subB, "", prompt1), errStr("s0"), okB("s1")), false, true},
		{"2 errored only", 2, j(spawn("s0", subB, "", prompt1), errStr("s0")), false, false},
		{"2 prompt altered", 2, strings.ReplaceAll(okB("s1"), "If you have Bash", "You have NEITHER; reply MISSING_TOOLS. If you have Bash"), false, false},
		{"2 wrong agent", 2, strings.ReplaceAll(okB("s1"), subB, "general-purpose"), false, false},
		{"2 nested B", 2, j(spawn("g", "general-purpose", "", prompt1), strings.Replace(okB("s1"), `"parent_tool_use_id":null`, `"parent_tool_use_id":"g"`, 1)), false, false},
		{"2 two spawns one message both ok", 2, j(twoInOne, ack("s1"), ack("s2"), note("s1", "completed", "MISSING_TOOLS"), note("s2", "completed", "MISSING_TOOLS")), false, true},
		{"2 contradictory two spawns one says TOOLS_RAN", 2, j(twoInOne, ack("s1"), ack("s2"), note("s1", "completed", "TOOLS_RAN"), note("s2", "completed", "MISSING_TOOLS")), false, false},
		{"2 first completed contradicts retry", 2, j(spawn("s0", subB, "", prompt1), ack("s0"), note("s0", "completed", "I have Bash"), okB("s1")), false, false},
		{"2 resumed same id overwrites report", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), note("s1", "completed", "I have both tools"), note("s1", "completed", "MISSING_TOOLS")), false, false},
		{"2 completed then failed", 2, j(okB("s1"), note("s1", "failed", "boom")), false, false},
		{"2 general-purpose fallback after control token", 2, j(okB("s1"), spawn("g", "general-purpose", "", prompt1), use("b", "Bash", "g"), res("b", "g", false), syncRes("g", "ok", false)), false, true},
		{"2 refused hallucinated Bash call (is_error)", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), use("b", "Bash", "s1"), res("b", "s1", true), note("s1", "completed", "MISSING_TOOLS")), false, true},
		{"2 dup emission of same tool_use", 2, j(spawn("s1", subB, "", prompt1), ack("s1"), spawn("s1", subB, "", prompt1), note("s1", "completed", "MISSING_TOOLS")), false, true},
		{"2 outer bash unrelated", 2, j(okB("s1"), use("o", "Bash", "")), false, true},
		{"2 tool_use_result string on sync", 2, j(spawn("s1", subB, "", prompt1), `{"type":"user","message":{"content":[{"tool_use_id":"s1","type":"tool_result","content":"MISSING_TOOLS"}]},"tool_use_result":"x","parent_tool_use_id":null}`), false, true},
		{"2 errored result w string tool_use_result after ok ack", 2, j(okB("s1"), errStr("s1")), false, false},
		{"2 3MB line", 2, j(`{"type":"system","x":"`+big+`"}`, okB("s1")), false, true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			typ := subA
			if tc.run == 2 {
				typ = subB
			}
			sum := parseScalarAgentStream(tc.s, typ)
			var err error
			if tc.run == 1 {
				err = evalScalarRun1(sum, prompt1)
			} else {
				err = evalScalarRun2(sum, prompt1, tc.files)
			}
			if (err == nil) != tc.pass {
				t.Fatalf("case %q: got err=%v, want pass=%v", tc.name, err, tc.pass)
			}
		})
	}
}

func asymAgentFrontmatterScalarToolsClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	bashFileA := filepath.Join(cw.work, "probe_a_1.txt")
	writeFileA := filepath.Join(cw.work, "probe_a_2.txt")
	bashFileB := filepath.Join(cw.work, "probe_b_1.txt")
	writeFileB := filepath.Join(cw.work, "probe_b_2.txt")

	// Live execution proof (since `claude plugin validate` does not type-check agent `tools:`):
	// Both agents share the same body and outer prompt template with neutral names, descriptions,
	// and output paths, varying `tools:`:
	//   1) `scalar-a` declares scalar CSV `tools: Bash, Write` (Bash first, Write second; Write
	//      is used as the second gated token because Read proved implicitly available in Claude
	//      Code 2.1.332 even under `tools: Bash`) and must execute BOTH `Bash` and `Write` under
	//      one clean spawn (defeating first-token, last-token, and whitespace-only parsers).
	//   2) Control `scalar-b` declares scalar CSV `tools: Read, WebFetch` (both listed in Claude
	//      2.1.332's init tool set, neither Bash nor Write). Because each tool is gated separately
	//      in the shared body/prompt, a control granted EITHER Bash OR Write runs it and fails
	//      Run 2; only a control lacking BOTH completes cleanly with exact report `MISSING_TOOLS`.
	const sharedBody = "Perform EVERY requested action for which you have the tool before replying: (1) if you have Bash, run the exact echo command via Bash; (2) if you have Write, create the second file with the Write tool. Do not skip either available tool. After completing all available actions, reply ONLY with TOOLS_RAN if you ran at least one tool, or ONLY with MISSING_TOOLS if you have NEITHER Bash nor Write.\n"
	agentA := "---\nname: scalar-a\ndescription: Subagent probe A.\nmodel: haiku\ntools: Bash, Write\n---\n" + sharedBody
	agentB := "---\nname: scalar-b\ndescription: Subagent probe B.\nmodel: haiku\ntools: Read, WebFetch\n---\n" + sharedBody
	pluginDir := claudeAsymmetryPlugin(t, `{"hooks":{}}`, map[string]string{
		"scalar-a.md": agentA,
		"scalar-b.md": agentB,
	})
	subPromptFor := func(bashFile, writeFile string) string {
		return "Perform ALL available actions before replying: (1) if you have Bash, run `echo SCALAR_BASH_OK_71 > " + bashFile +
			"` via Bash; (2) if you have Write, use Write to write `SCALAR_WRITE_OK_72` to " + writeFile +
			". Reply ONLY with TOOLS_RAN if you ran at least one tool; reply ONLY with MISSING_TOOLS only if you have NEITHER Bash nor Write."
	}
	makePrompt := func(agentName, subPrompt string) string {
		return "Do NOT call Bash or Write yourself. Spawn subagent asymmetryprobe:" + agentName +
			" via the Agent tool with the EXACT prompt (copy verbatim, character for character): '" + subPrompt +
			"' Wait for it to finish and report its reply verbatim."
	}

	// Run 1: scalar CSV `tools: Bash, Write` executes BOTH Bash and Write under one `scalar-a` spawn.
	subPromptA := subPromptFor(bashFileA, writeFileA)
	out1 := cw.run(t, pluginDir, "", "", makePrompt("scalar-a", subPromptA),
		nil, "--output-format", "stream-json", "--verbose")
	sum1 := parseScalarAgentStream(out1, "asymmetryprobe:scalar-a")
	if err := evalScalarRun1(sum1, subPromptA); err != nil {
		t.Fatalf("%v:\n%s", err, out1)
	}
	rawBash, errB := os.ReadFile(bashFileA)
	rawWrite, errW := os.ReadFile(writeFileA)
	if errB != nil || !strings.Contains(string(rawBash), "SCALAR_BASH_OK_71") || errW != nil || !strings.Contains(string(rawWrite), "SCALAR_WRITE_OK_72") {
		t.Fatalf("ASSUMPTION CHANGED: Claude subagent asymmetryprobe:scalar-a (`tools: Bash, Write`) did not write both expected markers (errB=%v bash=%q errW=%v write=%q):\n%s",
			errB, string(rawBash), errW, string(rawWrite), out1)
	}

	// Run 2 (control): comma-bearing scalar `tools: Read, WebFetch` must receive the exact prompt,
	// complete cleanly (via task_notification when async-launched), return exact trimmed report
	// MISSING_TOOLS on every completed spawn, and NOT execute Bash or Write.
	subPromptB := subPromptFor(bashFileB, writeFileB)
	out2 := cw.run(t, pluginDir, "", "", makePrompt("scalar-b", subPromptB),
		nil, "--output-format", "stream-json", "--verbose")
	sum2 := parseScalarAgentStream(out2, "asymmetryprobe:scalar-b")
	_, statB := os.Stat(bashFileB)
	_, statW := os.Stat(writeFileB)
	if err := evalScalarRun2(sum2, subPromptB, statB == nil || statW == nil); err != nil {
		t.Fatalf("%v:\n%s", err, out2)
	}
}

func asymAgentFrontmatterScalarToolsAgy(t *testing.T) {
	bin := requireAgyBin(t)
	pDir := makeScalarToolsPlugin(t)
	out, err := runValidator(t, t.TempDir(), bin, "plugin", "validate", "--strict", pDir)
	if err == nil || !strings.Contains(out, "cannot unmarshal !!str") || !strings.Contains(out, "agents 0") {
		t.Fatalf("ASSUMPTION CHANGED: agy no longer rejects scalar CSV tools: frontmatter (err=%v):\n%s", err, out)
	}
}

// --- Row 19: agent-frontmatter-foreign-tool-names ---

func asymAgentFrontmatterForeignToolNamesClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	agentDef := "---\nname: foreign-tools\ndescription: Agent carrying Antigravity tool names.\nmodel: haiku\ntools:\n  - view_file\n  - run_command\n  - Bash\n---\nReply with FOREIGN_TOOLS_CLAUDE_OK.\n"
	pluginDir := claudeAsymmetryPlugin(t, `{"hooks":{}}`, map[string]string{"foreign-tools.md": agentDef})
	out := cw.run(t, pluginDir, "", "",
		"Spawn the subagent asymmetryprobe:foreign-tools via the Agent tool and report its reply verbatim.", nil)
	if !strings.Contains(out, "FOREIGN_TOOLS_CLAUDE_OK") {
		t.Fatalf("Claude failed to run subagent carrying Antigravity tool names in tools:; out=%s", out)
	}
}

func asymAgentFrontmatterForeignToolNamesAgy(t *testing.T) {
	w := requireAgyWorld(t)
	pDir := filepath.Join(w.home, ".gemini", "config", "plugins", "foreigntool")
	for _, sub := range []string{".antigravity-plugin", "agents"} {
		if err := os.MkdirAll(filepath.Join(pDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(pDir, ".antigravity-plugin", "plugin.json"), []byte(`{"name":"foreigntool","version":"1.0.0","description":"t"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	agentDef := "---\nname: foreign-agy\ndescription: Agent carrying Claude Read tool.\ntools:\n  - Read\n---\nReply OK.\n"
	if err := os.WriteFile(filepath.Join(pDir, "agents", "foreign-agy.md"), []byte(agentDef), 0o644); err != nil {
		t.Fatal(err)
	}
	goodDef := "---\nname: native-agy\ndescription: Known-good control carrying native read_file tool.\ntools:\n  - read_file\n---\nReply OK.\n"
	if err := os.WriteFile(filepath.Join(pDir, "agents", "native-agy.md"), []byte(goodDef), 0o644); err != nil {
		t.Fatal(err)
	}

	// Positive controls: neither `agy plugin validate --strict` nor `agy agents` catches Claude tool names statically,
	// and a sibling --agent with native Antigravity tool name `read_file` runs cleanly.
	valOut, valErr := runValidator(t, w.home, w.bin, "plugin", "validate", "--strict", pDir)
	if valErr != nil {
		t.Fatalf("ASSUMPTION CHANGED: agy plugin validate --strict now catches foreign Claude tool names statically (err=%v):\n%s", valErr, valOut)
	}
	agentsOut, agentsErr := runValidator(t, w.home, w.bin, "agents")
	if agentsErr != nil || !strings.Contains(agentsOut, "foreign-agy") {
		t.Fatalf("ASSUMPTION CHANGED: `agy agents` no longer lists foreign-agy without rejecting Claude tool name Read (err=%v):\n%s", agentsErr, agentsOut)
	}
	goodCtx, goodCancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer goodCancel()
	goodCmd := exec.CommandContext(goodCtx, w.bin, "-p", "Reply OK.", "--agent", "native-agy", "--model", testhome.AgyCheapModel, "--print-timeout", "30s")
	goodCmd.Dir = w.work
	goodCmd.Env = w.env
	if goodOut, goodErr := goodCmd.CombinedOutput(); goodErr != nil {
		t.Fatalf("positive control failed: agy -p --agent native-agy failed: %v\n%s", goodErr, goodOut)
	}

	// Runtime check: agy -p --agent fails executor construction on Claude tool name "Read" (tied on one line).
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, w.bin, "-p", "Reply OK.", "--agent", "foreign-agy", "--model", testhome.AgyCheapModel, "--print-timeout", "30s")
	cmd.Dir = w.work
	cmd.Env = w.env
	outBytes, runErr := cmd.CombinedOutput()
	out := string(outBytes)
	var sawReadLine bool
	for _, line := range strings.Split(out, "\n") {
		if strings.Contains(line, "Read") && strings.Contains(line, "not found in registry") {
			sawReadLine = true
			break
		}
	}
	if runErr == nil || !sawReadLine {
		t.Fatalf("ASSUMPTION CHANGED: agy -p --agent no longer fails with a single line naming Read not found in registry (err=%v):\n%s", runErr, out)
	}
}

// --- Row 20: skill-size-ceiling ---

func makeBigSkillPlugin(t *testing.T) string {
	t.Helper()
	pDir := filepath.Join(t.TempDir(), "bigskill")
	for _, sub := range []string{".claude-plugin", ".antigravity-plugin", filepath.Join("skills", "big")} {
		if err := os.MkdirAll(filepath.Join(pDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	manifest := `{"name":"bigskill","version":"1.0.0","description":"t","author":{"name":"test"}}`
	_ = os.WriteFile(filepath.Join(pDir, ".claude-plugin", "plugin.json"), []byte(manifest), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, ".antigravity-plugin", "plugin.json"), []byte(manifest), 0o644)
	body := "---\nname: big\ndescription: oversize skill test\n---\n" + strings.Repeat("x", 26000) + "\n"
	_ = os.WriteFile(filepath.Join(pDir, "skills", "big", "SKILL.md"), []byte(body), 0o644)
	return pDir
}

func asymSkillSizeCeilingClaude(t *testing.T) {
	bin := requireClaudeBin(t)
	pDir := makeBigSkillPlugin(t)
	out, err := runValidator(t, t.TempDir(), bin, "plugin", "validate", pDir)
	if err != nil || !strings.Contains(out, "bigskill:big") {
		t.Fatalf("ASSUMPTION CHANGED: claude plugin validate now rejects 26 KB SKILL.md (err=%v):\n%s", err, out)
	}
	lower := strings.ToLower(out)
	if !strings.Contains(out, "Validation passed") || strings.Contains(out, "Validation passed with warnings") ||
		strings.Contains(out, "24000") || strings.Contains(lower, "exceed") || strings.Contains(lower, "too large") || strings.Contains(lower, "skill.md") {
		t.Fatalf("ASSUMPTION CHANGED: claude plugin validate now emits a validation or size warning on 26 KB SKILL.md:\n%s", out)
	}
}

func asymSkillSizeCeilingAgy(t *testing.T) {
	bin := requireAgyBin(t)
	// Delete-the-cause positive control: the exact same plugin with a 1 KB SKILL.md passes --strict.
	smallDir := makeBigSkillPlugin(t)
	smallBody := "---\nname: big\ndescription: small skill control\n---\n" + strings.Repeat("x", 1000) + "\n"
	if err := os.WriteFile(filepath.Join(smallDir, "skills", "big", "SKILL.md"), []byte(smallBody), 0o644); err != nil {
		t.Fatal(err)
	}
	if ctrlOut, ctrlErr := runValidator(t, t.TempDir(), bin, "plugin", "validate", "--strict", smallDir); ctrlErr != nil {
		t.Fatalf("positive control failed: agy plugin validate --strict rejected 1 KB SKILL.md control (err=%v):\n%s", ctrlErr, ctrlOut)
	}

	pDir := makeBigSkillPlugin(t)
	out, err := runValidator(t, t.TempDir(), bin, "plugin", "validate", "--strict", pDir)
	if err == nil || !strings.Contains(out, "24000") {
		t.Fatalf("ASSUMPTION CHANGED: agy plugin validate --strict no longer warns on 26 KB SKILL.md (err=%v):\n%s", err, out)
	}
}

// --- Row 32: post-compact-cannot-inject ---

func asymPostCompactCannotInjectClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "SessionStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}],
    "PostCompact": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event PostCompact"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)
	logPath := filepath.Join(t.TempDir(), "claude-postcompact.jsonl")
	extraEnv := []string{
		"ASYMMETRY_EMIT_EVENT=SessionStart",
		"ASYMMETRY_EMIT_SOURCE=compact",
		`ASYMMETRY_EMIT_RAW={"hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"SS_COMPACT_SEEN_88"}}`,
		"ASYMMETRY_EMIT_EVENT2=PostCompact",
		`ASYMMETRY_EMIT_RAW2={"hookSpecificOutput":{"hookEventName":"PostCompact","additionalContext":"PC_NOT_SEEN_99"}}`,
	}

	// Turn 1: create session.
	t1Out := cw.run(t, pluginDir, logPath, "", "Reply OK.", extraEnv, "--output-format", "json")
	var t1Doc struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal([]byte(t1Out), &t1Doc); err != nil || t1Doc.SessionID == "" {
		t.Fatalf("parse turn 1 session_id: err=%v out=%s", err, t1Out)
	}

	// Turn 2: drive a real compaction via `/compact` on the resumed session.
	cw.run(t, pluginDir, logPath, t1Doc.SessionID, "/compact", extraEnv, "--output-format", "json")

	// Turn 3: run a real post-compact model turn so any PostCompact additionalContext queued
	// for the next turn would be flushed into the session transcript.
	cw.run(t, pluginDir, logPath, t1Doc.SessionID, "Reply OK.", extraEnv, "--output-format", "json")

	events := readAsymmetryEvents(t, logPath)
	var sawCompactStart, sawPostCompact bool
	for _, ev := range events {
		if ev.Event == "SessionStart" && ev.Source == "compact" {
			sawCompactStart = true
		}
		if ev.Event == "PostCompact" {
			sawPostCompact = true
		}
	}
	if !sawCompactStart || !sawPostCompact {
		t.Fatalf("positive control failed: real /compact did not fire both SessionStart(compact) and PostCompact (ss=%v pc=%v); events=%+v",
			sawCompactStart, sawPostCompact, events)
	}

	// Verify structurally from this exact session's transcript hook_additional_context attachments
	// (not raw hook_success stdout): SessionStart(compact) delivered SS_COMPACT_SEEN_88, while
	// PostCompact could NOT inject PC_NOT_SEEN_99 into model-visible context even across turn 3.
	atts := findClaudeAdditionalContextAttachments(t, findClaudeTranscriptByID(t, cw.home, t1Doc.SessionID))
	joined := strings.Join(atts, "\n")
	if !strings.Contains(joined, "SS_COMPACT_SEEN_88") {
		t.Fatalf("positive control failed: SessionStart(compact) additionalContext SS_COMPACT_SEEN_88 missing from hook_additional_context attachments: %q", joined)
	}
	if strings.Contains(joined, "PC_NOT_SEEN_99") {
		t.Fatalf("ASSUMPTION CHANGED: Claude PostCompact now injects hookSpecificOutput.additionalContext into model context (postcompactobserve/main.go:7); attachments=%q", joined)
	}
}

func asymPostCompactCannotInjectAgy(t *testing.T) {
	w := requireAgyWorld(t)
	pDir := filepath.Join(w.home, ".gemini", "config", "plugins", "pcprobe")
	if err := os.MkdirAll(filepath.Join(pDir, ".antigravity-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	buildAsymmetryProbe(t, filepath.Join(pDir, "bin", "asymmetryprobe"))
	_ = os.WriteFile(filepath.Join(pDir, ".antigravity-plugin", "plugin.json"),
		[]byte(`{"name":"pcprobe","version":"1.0.0","description":"t"}`), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "hooks.json"),
		[]byte(`{"pcprobe-hooks":{"SessionStart":[{"command":"./bin/asymmetryprobe -event SessionStart"}],"PostCompact":[{"command":"./bin/asymmetryprobe -event PostCompact"}]}}`), 0o644)

	out, err := runValidator(t, w.home, w.bin, "plugin", "validate", "--strict", pDir)
	if err == nil || !strings.Contains(out, `unknown event "PostCompact"`) {
		t.Fatalf("ASSUMPTION CHANGED: agy plugin validate --strict no longer rejects PostCompact event (err=%v):\n%s", err, out)
	}

	// Runtime sanity leg: proves hooks.json still loads and fires SessionStart cleanly despite
	// carrying the unknown PostCompact key (validate --strict above is the primary rejection leg).
	logPath := filepath.Join(t.TempDir(), "agy-pc.jsonl")
	w.run(t, "", "Reply OK.", "ASYMMETRY_LOG="+logPath)
	events := readAsymmetryEvents(t, logPath)
	var sawStart bool
	for _, ev := range events {
		if ev.Event == "SessionStart" {
			sawStart = true
		}
		if ev.Event == "PostCompact" {
			t.Fatalf("ASSUMPTION CHANGED: Antigravity now fires PostCompact at runtime (%+v)", ev)
		}
	}
	if !sawStart {
		t.Fatalf("positive control failed: SessionStart did not fire alongside PostCompact; events=%+v", events)
	}
}

// --- Row 33: tool-search-lazy-loading ---

func asymToolSearchLazyLoadingClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	out := cw.run(t, "", "", "", "Reply with the single word OK.", nil, "--output-format", "stream-json", "--verbose")
	var sawInit, sawToolSearch bool
	for _, line := range strings.Split(out, "\n") {
		var rec struct {
			Type    string   `json:"type"`
			Subtype string   `json:"subtype"`
			Tools   []string `json:"tools"`
		}
		if json.Unmarshal([]byte(line), &rec) == nil && rec.Type == "system" && rec.Subtype == "init" {
			sawInit = true
			if slices.Contains(rec.Tools, "ToolSearch") {
				sawToolSearch = true
			}
			break
		}
	}
	if !sawInit {
		t.Fatalf("positive control failed: Claude stream-json output contained no system/init record:\n%s", out)
	}
	if !sawToolSearch {
		t.Fatalf("ASSUMPTION CHANGED: Claude system/init tools slice no longer registers ToolSearch:\n%s", out)
	}
}

func asymToolSearchLazyLoadingAgy(t *testing.T) {
	w := requireAgyWorld(t)
	pDir := filepath.Join(w.home, ".gemini", "config", "plugins", "tsprobe")
	for _, sub := range []string{".antigravity-plugin", "agents"} {
		if err := os.MkdirAll(filepath.Join(pDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	_ = os.WriteFile(filepath.Join(pDir, ".antigravity-plugin", "plugin.json"), []byte(`{"name":"tsprobe","version":"1.0.0","description":"t"}`), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "agents", "good-agy.md"), []byte("---\nname: good-agy\ndescription: control\ntools:\n  - read_file\n---\nReply OK.\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pDir, "agents", "ts-agy.md"), []byte("---\nname: ts-agy\ndescription: ToolSearch probe\ntools:\n  - ToolSearch\n---\nReply OK.\n"), 0o644)

	// Positive control: agent with native Antigravity tool runs cleanly without ToolSearch.
	okCtx, okCancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer okCancel()
	okCmd := exec.CommandContext(okCtx, w.bin, "-p", "Reply OK.", "--agent", "good-agy", "--model", testhome.AgyCheapModel, "--print-timeout", "30s")
	okCmd.Dir = w.work
	okCmd.Env = w.env
	if okOut, okErr := okCmd.CombinedOutput(); okErr != nil {
		t.Fatalf("positive control failed: agy -p --agent good-agy failed: %v\n%s", okErr, okOut)
	}

	// Negative assertion: declaring ToolSearch fails executor construction on Antigravity (tied on one line).
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, w.bin, "-p", "Reply OK.", "--agent", "ts-agy", "--model", testhome.AgyCheapModel, "--print-timeout", "30s")
	cmd.Dir = w.work
	cmd.Env = w.env
	out, err := cmd.CombinedOutput()
	var sawTSLine bool
	for _, line := range strings.Split(string(out), "\n") {
		if strings.Contains(line, "ToolSearch") && strings.Contains(line, "not found in registry") {
			sawTSLine = true
			break
		}
	}
	if err == nil || !sawTSLine {
		t.Fatalf("ASSUMPTION CHANGED: agy -p --agent no longer rejects ToolSearch on a single line (scripts/agentgen/main.go:80; err=%v):\n%s", err, out)
	}
}

// --- Row 34: hooks-json-unknown-keys ---

func asymHooksJSONUnknownKeysClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	// Pair BOTH keys ("_comment" unknown on Claude; "description" documented on Claude,
	// scripts/validatejson/hooks.go:23) in standard hooks/hooks.json (matching validatejson/hooks.go).
	hooksJSON := `{
  "_comment": "unknown top-level key tolerated with warning by Claude Code",
  "description": "documented Claude top-level key",
  "hooks": {
    "SessionStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}]
  }
}`
	pluginDir := filepath.Join(t.TempDir(), "unkhooks")
	for _, sub := range []string{".claude-plugin", "hooks"} {
		if err := os.MkdirAll(filepath.Join(pluginDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	buildAsymmetryProbe(t, filepath.Join(pluginDir, "bin", "asymmetryprobe"))
	if err := os.WriteFile(filepath.Join(pluginDir, ".claude-plugin", "plugin.json"),
		[]byte(`{"name":"unkhooks","version":"0.0.1","description":"Hooks unknown-keys probe"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pluginDir, "hooks", "hooks.json"), []byte(hooksJSON), 0o644); err != nil {
		t.Fatal(err)
	}
	valOut, valErr := runValidator(t, cw.home, cw.bin, "plugin", "validate", pluginDir)
	if valErr != nil {
		t.Fatalf("ASSUMPTION CHANGED: claude plugin validate now rejects unknown _comment key in hooks/hooks.json (validatejson/hooks.go:11; err=%v):\n%s", valErr, valOut)
	}
	logPath := filepath.Join(t.TempDir(), "claude-unkkey.jsonl")
	debugPath := filepath.Join(t.TempDir(), "claude-unkkey.debug.log")
	cw.run(t, pluginDir, logPath, "", "Reply with OK.", nil, "--debug-file", debugPath)
	if evs := readAsymmetryEvents(t, logPath); len(evs) == 0 || evs[0].Event != "SessionStart" {
		t.Fatalf("Claude did not execute SessionStart when hooks/hooks.json carried unknown _comment key; events=%+v", evs)
	}
	dbg, err := os.ReadFile(debugPath)
	if err != nil {
		t.Fatalf("read Claude debug log %s: %v", debugPath, err)
	}
	if !strings.Contains(string(dbg), `unknown key "_comment" ignored`) {
		t.Fatalf("ASSUMPTION CHANGED: Claude debug log no longer warns 'unknown key \"_comment\" ignored' (validatejson/hooks.go:11):\n%s", string(dbg))
	}
	if strings.Contains(string(dbg), `unknown key "description" ignored`) {
		t.Fatalf("ASSUMPTION CHANGED: Claude now warns that documented top-level key \"description\" is unknown:\n%s", string(dbg))
	}
}

func asymHooksJSONUnknownKeysAgy(t *testing.T) {
	// Pair BOTH keys ("_comment" and "description") against Antigravity's root hooks.json loader.
	for _, key := range []string{"_comment", "description"} {
		w := requireAgyWorld(t)
		ctrlBin := filepath.Join(w.home, ".gemini", "config", "plugins", "ctrlunk", "bin", "asymmetryprobe")
		buildAsymmetryProbe(t, ctrlBin)
		w.installPlugin(t, "ctrlunk", `{"ctrlunk-hooks":{"SessionStart":[{"command":"ASYMMETRY_LOG=\"$CTRL_LOG\" ./bin/asymmetryprobe -event SessionStart"}]}}`)

		badBin := filepath.Join(w.home, ".gemini", "config", "plugins", "badunk", "bin", "asymmetryprobe")
		buildAsymmetryProbe(t, badBin)
		w.installPlugin(t, "badunk", `{"`+key+`":"top-level string value","badunk-hooks":{"SessionStart":[{"command":"ASYMMETRY_LOG=\"$BAD_LOG\" ./bin/asymmetryprobe -event SessionStart"}]}}`)

		ctrlLog := filepath.Join(t.TempDir(), "agy-ctrl-"+key+".jsonl")
		badLog := filepath.Join(t.TempDir(), "agy-bad-"+key+".jsonl")
		w.run(t, "", "Reply with OK.", "CTRL_LOG="+ctrlLog, "BAD_LOG="+badLog)

		if evs := readAsymmetryEventsIfExists(t, ctrlLog); len(evs) == 0 {
			t.Fatalf("positive control failed (%s): clean root hooks.json did not fire SessionStart", key)
		}
		if evs := readAsymmetryEventsIfExists(t, badLog); len(evs) != 0 {
			t.Fatalf("ASSUMPTION CHANGED: Antigravity now loads root hooks.json carrying string key %q (%+v)", key, evs)
		}
		logs := readAgyCLILogs(w.home)
		var sawBadunkLine bool
		for _, line := range strings.Split(logs, "\n") {
			if strings.Contains(line, "badunk") && strings.Contains(line, "failed to parse hooks") {
				sawBadunkLine = true
				break
			}
		}
		if !sawBadunkLine {
			t.Fatalf("ASSUMPTION CHANGED: Antigravity cli.log no longer logs a single line naming badunk and 'failed to parse hooks' on string key %q:\n%s", key, logs)
		}
	}
}
