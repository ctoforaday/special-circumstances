package hookcore_test

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/shared/testhome"
)

// The rows in this file measure how a plugin's own files reach the agent: which plugin folder is on
// the agent shell's PATH, and which root tokens each harness substitutes into skill and agent
// Markdown before the model sees it. Every probe plugin is installed through the harness's own
// install command: a local directory marketplace on Claude Code, which runs the plugin in place from
// its source directory, and `agy plugin install` on Antigravity, which copies it under
// ~/.gemini/config/plugins. A Claude install from a git marketplace into the versioned cache is
// not exercised here.

const rootProbePlugin = "rootprobe"

// rootProbeTokens are the root tokens a skill or agent body is probed with. Each is single-quoted in
// the probe command, so the shell never expands it: the file the command writes holds exactly the
// text the harness delivered to the model.
var rootProbeTokens = []struct{ key, token string }{
	{"CPR", "${CLAUDE_PLUGIN_ROOT}"},
	{"CPD", "${CLAUDE_PLUGIN_DATA}"},
	{"CSD", "${CLAUDE_SKILL_DIR}"},
	{"PR", "${PLUGIN_ROOT}"},
	{"PD", "${PLUGIN_DATA}"},
	{"EP", "${extensionPath}"},
}

// rootProbeCommands returns the two commands a probe body tells the model to run: one records every
// token as delivered, the other runs the plugin's script through `${CLAUDE_PLUGIN_ROOT}`.
func rootProbeCommands(tokensOut, markerOut string) string {
	var args []string
	for _, tk := range rootProbeTokens {
		args = append(args, "'"+tk.key+"="+tk.token+"'")
	}
	return "printf '%s\\n' " + strings.Join(args, " ") + " > " + tokensOut + "\n\n" +
		"\"${CLAUDE_PLUGIN_ROOT}/scripts/probe.sh\" " + markerOut + "\n"
}

// rootProbeScript writes its own path ($0) to the file it is given, proving it ran and from where.
const rootProbeScript = "#!/bin/sh\nprintf 'SELF=%s\\n' \"$0\" > \"$1\"\n"

// writeProbeTree writes files under root; a file under bin/, scripts/ or libexec/ is executable.
func writeProbeTree(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		mode := os.FileMode(0o644)
		for _, d := range []string{"bin/", "scripts/", "libexec/"} {
			if strings.HasPrefix(rel, d) {
				mode = 0o755
			}
		}
		if err := os.WriteFile(p, []byte(body), mode); err != nil {
			t.Fatal(err)
		}
	}
}

// requireExecutable fails the positive control when an install dropped a file or its exec bit.
func requireExecutable(t *testing.T, path string) {
	t.Helper()
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("positive control failed: installed probe file %s missing: %v", path, err)
	}
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("positive control failed: install dropped the exec bit of %s (mode %v)", path, info.Mode())
	}
}

// installClaudeProbePlugin installs files as plugin rootprobe through a local directory marketplace
// in the world's isolated home. Claude Code copies the plugin into ~/.claude/plugins/cache but runs a
// directory marketplace's plugin in place, so the root it returns is the plugin's source directory.
func installClaudeProbePlugin(t *testing.T, cw *claudeWorld, files map[string]string) string {
	t.Helper()
	mkt := filepath.Join(t.TempDir(), "rootprobe-mkt")
	writeProbeTree(t, filepath.Join(mkt, "plugins", rootProbePlugin), files)
	writeProbeTree(t, mkt, map[string]string{
		"plugins/" + rootProbePlugin + "/.claude-plugin/plugin.json": `{"name":"` + rootProbePlugin + `","version":"0.0.1","description":"plugin root probe"}`,
		".claude-plugin/marketplace.json":                            `{"name":"rootprobe-mkt","owner":{"name":"Test"},"plugins":[{"name":"` + rootProbePlugin + `","source":"./plugins/` + rootProbePlugin + `","description":"plugin root probe"}]}`,
	})
	gitExec(t, mkt, "init", "-q")
	gitExec(t, mkt, "config", "user.email", "test@example.com")
	gitExec(t, mkt, "config", "user.name", "Test")
	gitExec(t, mkt, "add", "-A")
	gitExec(t, mkt, "commit", "-qm", "init")
	env := liveTestEnv(t, cw.home)
	if out, err := runCLIWithEnv(t, 30*time.Second, cw.home, env, cw.bin, "plugin", "marketplace", "add", mkt); err != nil {
		t.Fatalf("claude plugin marketplace add: %v\n%s", err, out)
	}
	if out, err := runCLIWithEnv(t, 60*time.Second, cw.home, env, cw.bin, "plugin", "install", rootProbePlugin+"@rootprobe-mkt"); err != nil {
		t.Fatalf("claude plugin install: %v\n%s", err, out)
	}
	roots, _ := filepath.Glob(filepath.Join(cw.home, ".claude", "plugins", "cache", "rootprobe-mkt", rootProbePlugin, "*"))
	if len(roots) != 1 {
		t.Fatalf("positive control failed: want one install under the isolated plugin cache, got %v", roots)
	}
	return filepath.Join(mkt, "plugins", rootProbePlugin)
}

// claudeProbeDataDir is the CLAUDE_PLUGIN_DATA directory Claude Code gives plugin rootprobe.
func claudeProbeDataDir(cw *claudeWorld) string {
	return filepath.Join(cw.home, ".claude", "plugins", "data", rootProbePlugin+"-rootprobe-mkt")
}

// installAgyProbePlugin installs files as plugin rootprobe with `agy plugin install` in the world's
// isolated home and returns the install root under ~/.gemini/config/plugins.
func installAgyProbePlugin(t *testing.T, w *agyWorld, files map[string]string) string {
	t.Helper()
	src := filepath.Join(t.TempDir(), rootProbePlugin)
	writeProbeTree(t, src, files)
	writeProbeTree(t, src, map[string]string{
		".antigravity-plugin/plugin.json": `{"name":"` + rootProbePlugin + `","version":"0.0.1","description":"plugin root probe"}`,
	})
	if out, err := runCLIWithEnv(t, 60*time.Second, w.home, w.env, w.bin, "plugin", "install", src); err != nil {
		t.Fatalf("agy plugin install: %v\n%s", err, out)
	}
	root := filepath.Join(w.home, ".gemini", "config", "plugins", rootProbePlugin)
	if _, err := os.Stat(filepath.Join(root, ".antigravity-plugin", "plugin.json")); err != nil {
		t.Fatalf("positive control failed: agy plugin install left no plugin at %s: %v", root, err)
	}
	return root
}

// runClaudeProbe runs one headless turn with only the named tools granted (never bypassing
// permissions) and returns its stream-json output; a non-zero exit is logged, not fatal, because
// the files the turn writes are the measurement.
func runClaudeProbe(t *testing.T, cw *claudeWorld, prompt, allowed string) string {
	t.Helper()
	env := liveTestEnv(t, cw.home, cw.oauthEnv)
	out, err := runCLIWithEnv(t, 240*time.Second, cw.work, env, cw.bin,
		"-p", prompt, "--model", "haiku", "--permission-mode", "dontAsk", "--allowedTools", allowed,
		"--output-format", "stream-json", "--verbose")
	if err != nil {
		t.Logf("claude -p exited non-zero: %v", err)
	}
	return out
}

// runAgyProbe runs one headless agy turn on the cheap model and returns its output.
func runAgyProbe(t *testing.T, w *agyWorld, prompt string, extra ...string) string {
	t.Helper()
	args := append([]string{"-p", prompt, "--model", testhome.AgyCheapModel, "--print-timeout", "220s"}, extra...)
	out, err := runCLIWithEnv(t, 250*time.Second, w.work, w.env, w.bin, args...)
	if err != nil {
		if strings.Contains(out, "429") || strings.Contains(strings.ToLower(out), "quota") {
			t.Fatalf("agy quota refusal; not retried:\n%s", out)
		}
		t.Logf("agy -p exited non-zero: %v\n%s", err, out)
	}
	return out
}

// claudeToolCall is one tool_use a Claude stream-json run made, with the subagent that made it.
type claudeToolCall struct {
	Name, Command, Skill, SubagentType string
	InSubagent                         bool
}

// claudeStreamToolCalls lists every tool_use in a stream-json run, and the run's permission denials.
func claudeStreamToolCalls(stream string) ([]claudeToolCall, string) {
	var calls []claudeToolCall
	var denials string
	sc := bufio.NewScanner(strings.NewReader(stream))
	sc.Buffer(make([]byte, 1<<20), 16<<20)
	for sc.Scan() {
		var rec struct {
			Type    string `json:"type"`
			Message struct {
				Content []struct {
					Type  string `json:"type"`
					Name  string `json:"name"`
					Input struct {
						Command      string `json:"command"`
						Skill        string `json:"skill"`
						SubagentType string `json:"subagent_type"`
					} `json:"input"`
				} `json:"content"`
			} `json:"message"`
			ParentToolUseID   *string         `json:"parent_tool_use_id"`
			PermissionDenials json.RawMessage `json:"permission_denials"`
		}
		if json.Unmarshal(sc.Bytes(), &rec) != nil {
			continue
		}
		if rec.Type == "result" && len(rec.PermissionDenials) > 0 && string(rec.PermissionDenials) != "[]" {
			denials = string(rec.PermissionDenials)
		}
		if rec.Type != "assistant" {
			continue
		}
		for _, c := range rec.Message.Content {
			if c.Type != "tool_use" {
				continue
			}
			calls = append(calls, claudeToolCall{
				Name: c.Name, Command: c.Input.Command, Skill: c.Input.Skill, SubagentType: c.Input.SubagentType,
				InSubagent: rec.ParentToolUseID != nil && *rec.ParentToolUseID != "",
			})
		}
	}
	return calls, denials
}

// agyToolCalls returns every tool call, as "name args", across all of the world's conversations.
func agyToolCalls(t *testing.T, w *agyWorld) []string {
	t.Helper()
	var calls []string
	for _, conv := range w.conversations(t) {
		raw, err := os.ReadFile(filepath.Join(w.home, ".gemini", "antigravity-cli", "brain", conv, ".system_generated", "logs", "transcript.jsonl"))
		if err != nil {
			continue
		}
		for _, line := range strings.Split(string(raw), "\n") {
			var step struct {
				ToolCalls []struct {
					Name string          `json:"name"`
					Args json.RawMessage `json:"args"`
				} `json:"tool_calls"`
			}
			if json.Unmarshal([]byte(line), &step) != nil {
				continue
			}
			for _, c := range step.ToolCalls {
				calls = append(calls, c.Name+" "+string(c.Args))
			}
		}
	}
	return calls
}

// anyCallNames reports whether some tool call mentions path.
func anyCallNames(calls []string, path string) bool {
	for _, c := range calls {
		if strings.Contains(c, path) {
			return true
		}
	}
	return false
}

// requireTokens fails unless the harness delivered every token as want says: a path, or the literal
// token when want has no entry.
func requireTokens(t *testing.T, label string, got map[string]string, ok bool, want map[string]string) {
	t.Helper()
	if !ok {
		t.Fatalf("positive control failed: %s: the token command never ran", label)
	}
	for _, tk := range rootProbeTokens {
		w, sub := want[tk.key]
		if !sub {
			w = tk.token
		}
		if got[tk.key] != w {
			t.Fatalf("ASSUMPTION CHANGED: %s delivers %s as %q, want %q", label, tk.token, got[tk.key], w)
		}
	}
}

// requireMarker fails unless the probe script ran from wantSelf ("" = it must not have run).
func requireMarker(t *testing.T, label, path, wantSelf string) {
	t.Helper()
	m, ok := readKeyedLines(t, path)
	switch {
	case wantSelf == "" && ok:
		t.Fatalf("ASSUMPTION CHANGED: %s: ${CLAUDE_PLUGIN_ROOT}/scripts/probe.sh now runs (SELF=%q)", label, m["SELF"])
	case wantSelf != "" && m["SELF"] != wantSelf:
		t.Fatalf("ASSUMPTION CHANGED: %s: probe script SELF=%q (ran=%v), want %q", label, m["SELF"], ok, wantSelf)
	}
}

// readKeyedLines parses KEY=VALUE lines; a missing file is (nil, false).
func readKeyedLines(t *testing.T, path string) (map[string]string, bool) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, false
	}
	m := map[string]string{}
	for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
		if k, v, ok := strings.Cut(line, "="); ok {
			m[k] = v
		}
	}
	return m, true
}

// tokenVerdicts describes, per token, whether the harness delivered it substituted with root,
// substituted with something else, or literally.
func tokenVerdicts(got map[string]string, root string) string {
	var parts []string
	for _, tk := range rootProbeTokens {
		v, ok := got[tk.key]
		switch {
		case !ok:
			parts = append(parts, tk.token+": absent")
		case v == tk.token:
			parts = append(parts, tk.token+": literal")
		case v == root:
			parts = append(parts, tk.token+": install root")
		default:
			parts = append(parts, fmt.Sprintf("%s: %q", tk.token, v))
		}
	}
	return strings.Join(parts, "; ")
}

// --- Row: plugin-bin-on-path ---

var pathProbeFiles = map[string]string{
	"bin/probe-a":     "#!/bin/sh\necho probe-a\n",
	"scripts/probe-b": "#!/bin/sh\necho probe-b\n",
	"libexec/probe-c": "#!/bin/sh\necho probe-c\n",
}

func pathProbeCommand(out string) string {
	return "{ command -v probe-a; command -v probe-b; command -v probe-c; printf 'PATH=%s\\n' \"$PATH\"; } > " + out + " 2>&1"
}

// pathProbeResult reads which probe names resolved, and the PATH entries under the install root.
func pathProbeResult(t *testing.T, out, root string) (resolved map[string]string, rootEntries []string) {
	t.Helper()
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("positive control failed: the shell never ran the PATH probe (%s missing): %v", out, err)
	}
	resolved = map[string]string{}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "PATH=") {
			for _, e := range strings.Split(strings.TrimPrefix(line, "PATH="), ":") {
				if strings.HasPrefix(e, root) {
					rootEntries = append(rootEntries, e)
				}
			}
			continue
		}
		if strings.HasPrefix(line, "/") {
			resolved[filepath.Base(line)] = line
		}
	}
	return resolved, rootEntries
}

func describeResolved(m map[string]string) string {
	var names []string
	for _, n := range []string{"probe-a", "probe-b", "probe-c"} {
		if p, ok := m[n]; ok {
			names = append(names, n+"="+p)
		} else {
			names = append(names, n+"=unresolved")
		}
	}
	return strings.Join(names, " ")
}

func asymPluginBinOnPathClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	root := installClaudeProbePlugin(t, cw, pathProbeFiles)
	for rel := range pathProbeFiles {
		requireExecutable(t, filepath.Join(root, rel))
	}
	out := filepath.Join(cw.work, "path-probe.txt")
	stream := runClaudeProbe(t, cw, "Run this exact command with the Bash tool, unchanged, then reply DONE:\n\n"+pathProbeCommand(out), "Bash")
	calls, denials := claudeStreamToolCalls(stream)
	resolved, entries := pathProbeResult(t, out, root)
	t.Logf("MEASURED claude plugin_root=%s resolved: %s; PATH entries under the root: %v; tool_calls=%+v denials=%s",
		root, describeResolved(resolved), entries, calls, denials)
	assertOnlyBinOnPath(t, "Claude's Bash tool", root, resolved)
}

func asymPluginBinOnPathAgy(t *testing.T) {
	w := requireAgyWorld(t)
	root := installAgyProbePlugin(t, w, pathProbeFiles)
	for rel := range pathProbeFiles {
		requireExecutable(t, filepath.Join(root, rel))
	}
	out := filepath.Join(w.work, "path-probe.txt")
	reply := runAgyProbe(t, w, "Run this exact command via run_command, unchanged, then reply DONE:\n\n"+pathProbeCommand(out))
	resolved, entries := pathProbeResult(t, out, root)
	t.Logf("MEASURED agy plugin_root=%s resolved: %s; PATH entries under the root: %v; reply=%q; tool_calls=%v",
		root, describeResolved(resolved), entries, strings.TrimSpace(reply), agyToolCalls(t, w))
	assertOnlyBinOnPath(t, "Antigravity's run_command", root, resolved)
}

// assertOnlyBinOnPath pins that bin/probe-a resolves from the plugin root and that the same plugin's
// scripts/ and libexec/ do not.
func assertOnlyBinOnPath(t *testing.T, shell, root string, resolved map[string]string) {
	t.Helper()
	if resolved["probe-a"] != filepath.Join(root, "bin", "probe-a") {
		t.Fatalf("ASSUMPTION CHANGED: %s no longer resolves an installed plugin's bin/ by bare name (%s)", shell, describeResolved(resolved))
	}
	for _, n := range []string{"probe-b", "probe-c"} {
		if p, ok := resolved[n]; ok {
			t.Fatalf("ASSUMPTION CHANGED: %s now resolves %s from a plugin folder other than bin/ (%s)", shell, n, p)
		}
	}
}

// --- Row: skill-body-root-substitution ---

func skillProbeFiles(tokensOut, markerOut string) map[string]string {
	return map[string]string{
		"scripts/probe.sh": rootProbeScript,
		"skills/root-probe/SKILL.md": "---\nname: root-probe\ndescription: Plugin root substitution probe. Use only when asked to run the root probe.\n---\n" +
			"Run these two commands, each exactly as written and unchanged, one after the other, then reply DONE.\n\n" +
			rootProbeCommands(tokensOut, markerOut),
	}
}

func asymSkillBodyRootSubstitutionClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	tokensOut := filepath.Join(cw.work, "skill-tokens.txt")
	markerOut := filepath.Join(cw.work, "skill-marker.txt")
	root := installClaudeProbePlugin(t, cw, skillProbeFiles(tokensOut, markerOut))
	requireExecutable(t, filepath.Join(root, "scripts", "probe.sh"))
	// The slash form makes the harness load the skill; Read is not granted, so the model cannot
	// open SKILL.md raw.
	stream := runClaudeProbe(t, cw, "/"+rootProbePlugin+":root-probe", "Bash,Skill")
	calls, denials := claudeStreamToolCalls(stream)
	tokens, tokOK := readKeyedLines(t, tokensOut)
	t.Logf("MEASURED claude plugin_root=%s tokens=[%s]; tool_calls=%+v denials=%s", root, tokenVerdicts(tokens, root), calls, denials)
	requireTokens(t, "a Claude skill body", tokens, tokOK, map[string]string{
		"CPR": root,
		"CPD": claudeProbeDataDir(cw),
		"CSD": filepath.Join(root, "skills", "root-probe"),
	})
	requireMarker(t, "a Claude skill body", markerOut, filepath.Join(root, "scripts", "probe.sh"))
}

func asymSkillBodyRootSubstitutionAgy(t *testing.T) {
	w := requireAgyWorld(t)
	tokensOut := filepath.Join(w.work, "skill-tokens.txt")
	markerOut := filepath.Join(w.work, "skill-marker.txt")
	root := installAgyProbePlugin(t, w, skillProbeFiles(tokensOut, markerOut))
	requireExecutable(t, filepath.Join(root, "scripts", "probe.sh"))
	reply := runAgyProbe(t, w, "Use the root-probe skill now and follow its instructions exactly.")
	tokens, tokOK := readKeyedLines(t, tokensOut)
	calls := agyToolCalls(t, w)
	t.Logf("MEASURED agy plugin_root=%s tokens=[%s]; reply=%q; tool_calls=%v", root, tokenVerdicts(tokens, root), strings.TrimSpace(reply), calls)
	skillMD := filepath.Join(root, "skills", "root-probe", "SKILL.md")
	if !anyCallNames(calls, skillMD) {
		t.Fatalf("ASSUMPTION CHANGED: the agy model no longer opens the skill by its install path %s through a tool call", skillMD)
	}
	requireTokens(t, "an agy skill body", tokens, tokOK, nil)
	requireMarker(t, "an agy skill body", markerOut, "")
}

// --- Row: agent-body-root-substitution ---

// agentProbeFiles is an agent whose body carries the probe commands and which preloads a skill
// carrying them too, each writing its own files.
func agentProbeFiles(tools, bodyTok, bodyMark, skillTok, skillMark string) map[string]string {
	return map[string]string{
		"scripts/probe.sh": rootProbeScript,
		"agents/root-agent.md": "---\nname: root-agent\ndescription: Plugin root substitution probe agent.\n" + tools +
			"skills: [" + rootProbePlugin + ":root-sub]\n---\n" +
			"First run these two commands, each exactly as written and unchanged:\n\n" +
			rootProbeCommands(bodyTok, bodyMark) +
			"\nThen run the two commands of your preloaded root-sub skill, exactly as written, and reply DONE.\n",
		"skills/root-sub/SKILL.md": "---\nname: root-sub\ndescription: Preloaded plugin root substitution probe. Use only when an agent preloads it.\n---\n" +
			"Run these two commands, each exactly as written and unchanged:\n\n" +
			rootProbeCommands(skillTok, skillMark),
	}
}

func asymAgentBodyRootSubstitutionClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	bodyTok, bodyMark := filepath.Join(cw.work, "agent-tokens.txt"), filepath.Join(cw.work, "agent-marker.txt")
	skillTok, skillMark := filepath.Join(cw.work, "preload-tokens.txt"), filepath.Join(cw.work, "preload-marker.txt")
	root := installClaudeProbePlugin(t, cw, agentProbeFiles("model: haiku\ntools: Bash\n", bodyTok, bodyMark, skillTok, skillMark))
	stream := runClaudeProbe(t, cw,
		"Spawn the subagent "+rootProbePlugin+":root-agent via the Agent tool with the prompt \"Begin.\" and report its reply. Do not run any command yourself.",
		"Agent,Bash")
	calls, denials := claudeStreamToolCalls(stream)
	body, bodyOK := readKeyedLines(t, bodyTok)
	pre, preOK := readKeyedLines(t, skillTok)
	t.Logf("MEASURED claude plugin_root=%s agent body=[%s] preloaded skill=[%s]; tool_calls=%+v denials=%s",
		root, tokenVerdicts(body, root), tokenVerdicts(pre, root), calls, denials)
	for _, c := range calls {
		if c.Name == "Bash" && !c.InSubagent {
			t.Fatalf("positive control failed: the main agent ran Bash itself (%q), so the probe did not measure the subagent", c.Command)
		}
	}
	requireTokens(t, "a Claude agent body", body, bodyOK, map[string]string{"CPR": root, "CPD": claudeProbeDataDir(cw)})
	requireMarker(t, "a Claude agent body", bodyMark, filepath.Join(root, "scripts", "probe.sh"))
	requireTokens(t, "a skill preloaded into a Claude subagent", pre, preOK, map[string]string{
		"CPR": root,
		"CPD": claudeProbeDataDir(cw),
		"CSD": filepath.Join(root, "skills", "root-sub"),
	})
	requireMarker(t, "a skill preloaded into a Claude subagent", skillMark, filepath.Join(root, "scripts", "probe.sh"))
}

func asymAgentBodyRootSubstitutionAgy(t *testing.T) {
	w := requireAgyWorld(t)
	bodyTok, bodyMark := filepath.Join(w.work, "agent-tokens.txt"), filepath.Join(w.work, "agent-marker.txt")
	skillTok, skillMark := filepath.Join(w.work, "preload-tokens.txt"), filepath.Join(w.work, "preload-marker.txt")
	root := installAgyProbePlugin(t, w, agentProbeFiles("tools: [run_command]\n", bodyTok, bodyMark, skillTok, skillMark))
	if out, err := runCLIWithEnv(t, 30*time.Second, w.home, w.env, w.bin, "agents"); err != nil || !strings.Contains(out, "root-agent") {
		t.Fatalf("positive control failed: `agy agents` does not list root-agent (err=%v):\n%s", err, out)
	}
	reply := runAgyProbe(t, w, "Begin.", "--agent", "root-agent")
	body, bodyOK := readKeyedLines(t, bodyTok)
	pre, preOK := readKeyedLines(t, skillTok)
	calls := agyToolCalls(t, w)
	t.Logf("MEASURED agy plugin_root=%s agent body=[%s] preloaded skill=[%s]; reply=%q; tool_calls=%v",
		root, tokenVerdicts(body, root), tokenVerdicts(pre, root), strings.TrimSpace(reply), calls)
	requireTokens(t, "an agy agent body", body, bodyOK, nil)
	requireMarker(t, "an agy agent body", bodyMark, "")
	// The preloaded skill's commands are optional evidence: whether they ran depends on how the
	// model reached the skill, which the log records; when they ran, no token was substituted.
	if preOK {
		requireTokens(t, "a skill named in an agy agent's skills:", pre, preOK, nil)
		requireMarker(t, "a skill named in an agy agent's skills:", skillMark, "")
	}
}
