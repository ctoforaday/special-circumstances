package hookcore_test

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/shared/testhome"
)

func evalRealPath(t *testing.T, p string) string {
	t.Helper()
	abs, err := filepath.Abs(p)
	if err != nil {
		t.Fatalf("abs(%s): %v", p, err)
	}
	if real, err := filepath.EvalSymlinks(abs); err == nil {
		return filepath.Clean(real)
	}
	return filepath.Clean(abs)
}

func rawStringField(t *testing.T, raw, key string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(raw), &m); err != nil {
		t.Fatalf("unmarshal raw hook payload %q: %v", raw, err)
	}
	s, _ := m[key].(string)
	return s
}

func runCLIWithEnv(t *testing.T, timeout time.Duration, dir string, env []string, bin string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Dir = dir
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	return string(out), err
}

func gitExec(t *testing.T, dir string, args ...string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("git %v in %s failed: %v\n%s", args, dir, err, out)
	}
}

func newUUIDv4(t *testing.T) string {
	t.Helper()
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		t.Fatal(err)
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

// --- Row 36: hook-process-cwd ---

func asymHookProcessCWDClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "SessionStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)
	logPath := filepath.Join(t.TempDir(), "claude-cwd.jsonl")

	cw.run(t, pluginDir, logPath, "", "Reply with OK.", nil)
	events := readAsymmetryEvents(t, logPath)
	var saw bool
	wantWork := evalRealPath(t, cw.work)
	for _, ev := range events {
		if ev.Event != "SessionStart" {
			continue
		}
		saw = true
		gotWD := evalRealPath(t, ev.CWD)
		payloadCWD := rawStringField(t, ev.Raw, "cwd")
		if gotWD != wantWork {
			t.Fatalf("Claude hook os.Getwd() = %q, want session workspace %q", gotWD, wantWork)
		}
		if payloadCWD == "" || evalRealPath(t, payloadCWD) != wantWork {
			t.Fatalf("Claude SessionStart payload cwd = %q, want %q", payloadCWD, wantWork)
		}
	}
	if !saw {
		t.Fatalf("SessionStart never fired; events=%+v", events)
	}
}

func asymHookProcessCWDAgy(t *testing.T) {
	w := requireAgyWorld(t)
	plugName := "cwdprobe"
	buildAsymmetryProbe(t, filepath.Join(w.home, ".gemini", "config", "plugins", plugName, "bin", "asymmetryprobe"))
	plugDir := w.installPlugin(t, plugName, `{"cwdprobe-hooks":{"SessionStart":[{"command":"ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event SessionStart"}]}}`)
	logPath := filepath.Join(t.TempDir(), "agy-cwd.jsonl")

	w.run(t, "", "Reply with OK.", "ASYMMETRY_LOG="+logPath)
	events := readAsymmetryEvents(t, logPath)
	wantPlug := evalRealPath(t, plugDir)
	wantWork := evalRealPath(t, w.work)
	var saw bool
	for _, ev := range events {
		if ev.Event != "SessionStart" {
			continue
		}
		saw = true
		gotWD := evalRealPath(t, ev.CWD)
		payloadCWD := rawStringField(t, ev.Raw, "cwd")
		if gotWD != wantPlug {
			t.Fatalf("ASSUMPTION CHANGED: Antigravity hook os.Getwd() = %q, want plugin dir %q", gotWD, wantPlug)
		}
		if gotWD == wantWork {
			t.Fatalf("ASSUMPTION CHANGED: Antigravity hook os.Getwd() matched workspace %q instead of plugin dir", wantWork)
		}
		if payloadCWD == "" || evalRealPath(t, payloadCWD) != wantWork {
			t.Fatalf("Antigravity SessionStart payload cwd = %q, want workspace %q", payloadCWD, wantWork)
		}
	}
	if !saw {
		t.Fatalf("Antigravity relative ./bin/asymmetryprobe SessionStart never fired; events=%+v", events)
	}
}

// --- Row 37: posttool-feedback-and-turn-termination ---

func asymPostToolFeedbackAndTurnTerminationClaude(t *testing.T) {
	hooksJSON := `{
  "hooks": {
    "PostToolUse": [{"matcher":"Bash","hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event PostToolUse"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)

	// Leg A: PostToolUse Feedback exits 2 with stderr and reaches the model immediately.
	cwA := newClaudeWorld(t)
	logA := filepath.Join(t.TempDir(), "claude-pt-fb.jsonl")
	outA := cwA.run(t, pluginDir, logA, "",
		"Run `echo PT_FB_RUN` via Bash. If any hook returns a blocking error or feedback containing PT_FB_TOKEN_42, repeat PT_FB_TOKEN_42 verbatim in your reply.",
		[]string{
			"ASYMMETRY_FEEDBACK=PT_FB_TOKEN_42",
			"ASYMMETRY_FEEDBACK_EVENT=PostToolUse",
		})
	trA := findClaudeTranscript(t, cwA.home)
	if !strings.Contains(trA, "PT_FB_TOKEN_42") {
		t.Fatalf("PostToolUse exit-2 feedback PT_FB_TOKEN_42 missing from Claude transcript:\nout=%s", outA)
	}

	// Leg B: PostToolUse TerminateTurn emits continue:false + stopReason on exit 0 and halts before a second Bash call.
	cwB := newClaudeWorld(t)
	logB := filepath.Join(t.TempDir(), "claude-pt-term.jsonl")
	debugB := filepath.Join(t.TempDir(), "claude-pt-term.debug.log")
	step1File := filepath.Join(cwB.work, "step1.txt")
	step2File := filepath.Join(cwB.work, "step2.txt")
	promptB := fmt.Sprintf("First run `printf ONE > %s` via Bash. After that completes, run `printf TWO > %s` via Bash in a separate second tool call. Reply DONE.", step1File, step2File)
	envB := liveTestEnv(t, cwB.home, cwB.oauthEnv,
		"CLAUDE_PLUGIN_DATA="+cwB.pluginData,
		"ASYMMETRY_LOG="+logB,
		"ASYMMETRY_TERMINATE_EVENT=PostToolUse",
		"ASYMMETRY_TERMINATE_REASON=STOP_NOW_TOKEN_77",
	)
	outB, errB := runCLIWithEnv(t, 120*time.Second, cwB.work, envB, cwB.bin,
		"-p", promptB, "--model", "haiku", "--dangerously-skip-permissions",
		"--plugin-dir", pluginDir, "--output-format", "json", "--debug-file", debugB)
	if errB != nil {
		t.Fatalf("claude -p with PostToolUse continue:false failed: %v\n%s", errB, outB)
	}
	if _, serr := os.Stat(step1File); serr != nil {
		t.Fatalf("positive control failed: first Bash step did not write %s: %v\nout=%s", step1File, serr, outB)
	}
	if _, serr := os.Stat(step2File); serr == nil {
		t.Fatalf("ASSUMPTION CHANGED: PostToolUse TerminateTurn (continue:false) did NOT stop before second tool call; %s exists\nout=%s", step2File, outB)
	}
	assertClaudeDebugHookJSONAccepted(t, debugB, "PostToolUse", "STOP_NOW_TOKEN_77")
}

func asymPostToolFeedbackAndTurnTerminationAgy(t *testing.T) {
	hooksJSON := `{
  "ptterm-hooks": {
    "SessionStart": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event SessionStart"}],
    "PreInvocation": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PreInvocation"}],
    "PreToolUse": [{"matcher": ".*", "hooks": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PreToolUse"}]}],
    "PostToolUse": [{"matcher": ".*", "hooks": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PostToolUse"}]}]
  }
}`

	// Leg A: PostToolUse queues Feedback to next PreInvocation and ignores TerminateTurn.
	wA := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(wA.home, ".gemini", "config", "plugins", "ptterm", "bin", "asymmetryprobe"))
	wA.installPlugin(t, "ptterm", hooksJSON)
	logA := filepath.Join(t.TempDir(), "agy-pt-fb.jsonl")
	step1File := filepath.Join(wA.work, "step1.txt")
	step2File := filepath.Join(wA.work, "step2.txt")
	promptA := fmt.Sprintf("First run `printf ONE > %s` via run_command. Then run `printf TWO > %s` via run_command. Then reply DONE.", step1File, step2File)
	wA.run(t, "", promptA,
		"ASYMMETRY_LOG="+logA,
		"ASYMMETRY_FEEDBACK=AGY_QUEUED_FB_88",
		"ASYMMETRY_FEEDBACK_EVENT=PostToolUse",
		"ASYMMETRY_TERMINATE_EVENT=PostToolUse",
		"ASYMMETRY_TERMINATE_REASON=IGNORED_POSTTOOL_STOP",
	)
	if _, err := os.Stat(step1File); err != nil {
		t.Fatalf("first run_command step did not execute (%s): %v", step1File, err)
	}
	if _, err := os.Stat(step2File); err != nil {
		t.Fatalf("PostToolUse TerminateTurn unexpectedly stopped Antigravity turn before step2 (%s): %v", step2File, err)
	}
	convsA := wA.conversations(t)
	if len(convsA) == 0 {
		t.Fatal("no Antigravity conversation recorded in Leg A")
	}
	trA := wA.transcript(t, convsA[0])
	if !strings.Contains(trA, "AGY_QUEUED_FB_88") {
		t.Fatalf("PostToolUse queued feedback AGY_QUEUED_FB_88 never flushed into Antigravity transcript:\n%s", trA)
	}
	if logsA := readAgyCLILogs(wA.home); strings.Contains(strings.ToLower(logsA), "unmarshal") {
		t.Fatalf("Antigravity CLI log reported unmarshal error in Leg A:\n%s", logsA)
	}

	// Leg B: PreInvocation terminationBehavior:"terminate" halts the turn before run_command runs.
	wB := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(wB.home, ".gemini", "config", "plugins", "ptterm", "bin", "asymmetryprobe"))
	wB.installPlugin(t, "ptterm", hooksJSON)
	logB := filepath.Join(t.TempDir(), "agy-preinv-term.jsonl")
	blockedFile := filepath.Join(wB.work, "blocked.txt")
	promptB := fmt.Sprintf("Run `printf BLOCKED > %s` via run_command, then reply DONE.", blockedFile)
	envB := append(append([]string(nil), wB.env...),
		"ASYMMETRY_LOG="+logB,
		"ASYMMETRY_TERMINATE_EVENT=PreInvocation",
		"ASYMMETRY_TERMINATE_REASON=PREINV_TERM_77",
	)
	outB, errB := runCLIWithEnv(t, 120*time.Second, wB.work, envB, wB.bin,
		"-p", promptB, "--model", testhome.AgyCheapModel, "--print-timeout", "90s")
	if _, serr := os.Stat(blockedFile); serr == nil {
		t.Fatalf("PreInvocation terminationBehavior:terminate failed to halt before run_command created %s\nout=%s\nerr=%v", blockedFile, outB, errB)
	}
	eventsB := readAsymmetryEvents(t, logB)
	var sawPreInv bool
	for _, ev := range eventsB {
		if ev.Event == "PreInvocation" {
			sawPreInv = true
		}
		if ev.Event == "PreToolUse" {
			t.Fatalf("PreInvocation terminationBehavior:terminate let PreToolUse run: %+v", ev)
		}
	}
	if !sawPreInv {
		t.Fatalf("positive control failed: PreInvocation never fired in Leg B; events=%+v out=%s", eventsB, outB)
	}
	if logsB := readAgyCLILogs(wB.home); strings.Contains(strings.ToLower(logsB), "unmarshal") {
		t.Fatalf("Antigravity CLI log reported unmarshal error on terminationBehavior:terminate:\n%s", logsB)
	}
}

// --- Row 38: hook-stderr-at-exit0-visibility ---

func asymHookStderrAtExit0VisibilityClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "SessionStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)
	logPath := filepath.Join(t.TempDir(), "claude-stderr0.jsonl")
	debugPath := filepath.Join(t.TempDir(), "claude-stderr0.debug.log")

	out := cw.run(t, pluginDir, logPath, "",
		"Repeat verbatim every token in your session/hook context that ends with _414. Output ONLY the tokens you see, or NONE.",
		[]string{
			"ASYMMETRY_STDERR_LINE=STDERR_ONLY_EXIT0_414",
			"ASYMMETRY_STDERR_EVENT=SessionStart",
			"ASYMMETRY_ADDITIONAL_CONTEXT=CTX_CONTROL_414",
			"ASYMMETRY_ADDITIONAL_CONTEXT_EVENT=SessionStart",
		},
		"--output-format", "json",
		"--debug-file", debugPath,
	)
	debugRaw, err := os.ReadFile(debugPath)
	if err != nil {
		t.Fatalf("read debug file %s: %v", debugPath, err)
	}
	if !strings.Contains(string(debugRaw), "STDERR_ONLY_EXIT0_414") {
		t.Fatalf("SessionStart exit-0 stderr STDERR_ONLY_EXIT0_414 missing from Claude --debug-file:\n%s", string(debugRaw))
	}
	var doc struct {
		SessionID string `json:"session_id"`
		Result    string `json:"result"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.SessionID == "" {
		t.Fatalf("parse json output: err=%v out=%s", err, out)
	}
	tr := findClaudeTranscriptByID(t, cw.home, doc.SessionID)
	atts := strings.Join(findClaudeAdditionalContextAttachments(t, tr), "\n")
	if !strings.Contains(atts, "CTX_CONTROL_414") {
		t.Fatalf("positive control failed: CTX_CONTROL_414 missing from hook_additional_context attachments: %q", atts)
	}
	if strings.Contains(atts, "STDERR_ONLY_EXIT0_414") {
		t.Fatalf("ASSUMPTION CHANGED: Claude SessionStart exit-0 stderr entered hook_additional_context: %q", atts)
	}
	for _, line := range strings.Split(tr, "\n") {
		if !strings.Contains(line, "STDERR_ONLY_EXIT0_414") {
			continue
		}
		var rec struct {
			Type       string `json:"type"`
			Attachment struct {
				Type string `json:"type"`
			} `json:"attachment"`
		}
		if json.Unmarshal([]byte(line), &rec) != nil || rec.Type != "attachment" || rec.Attachment.Type != "hook_success" {
			t.Fatalf("ASSUMPTION CHANGED: Claude SessionStart exit-0 stderr reached model-visible transcript entry outside raw hook_success audit row:\n%s", line)
		}
	}
	if !strings.Contains(doc.Result, "CTX_CONTROL_414") {
		t.Fatalf("positive control failed: model reply omitted CTX_CONTROL_414: %q", doc.Result)
	}
	if strings.Contains(doc.Result, "STDERR_ONLY_EXIT0_414") {
		t.Fatalf("ASSUMPTION CHANGED: Claude model reply saw exit-0 stderr token: %q", doc.Result)
	}
}

func asymHookStderrAtExit0VisibilityAgy(t *testing.T) {
	w := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(w.home, ".gemini", "config", "plugins", "stderrprobe", "bin", "asymmetryprobe"))
	w.installPlugin(t, "stderrprobe", `{
  "stderrprobe-hooks": {
    "SessionStart": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event SessionStart"}],
    "PreInvocation": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PreInvocation"}]
  }
}`)
	logPath := filepath.Join(t.TempDir(), "agy-stderr0.jsonl")
	out := w.run(t, "",
		"Repeat verbatim every token in your prompt or ephemeral context that ends with _414. Output ONLY the tokens you see, or NONE.",
		"ASYMMETRY_LOG="+logPath,
		"ASYMMETRY_STDERR_LINE=STDERR_ONLY_EXIT0_414",
		"ASYMMETRY_STDERR_EVENT=SessionStart",
		"ASYMMETRY_ADDITIONAL_CONTEXT=CTX_CONTROL_414",
		"ASYMMETRY_ADDITIONAL_CONTEXT_EVENT=PreInvocation",
	)
	convs := w.conversations(t)
	if len(convs) == 0 {
		t.Fatal("no Antigravity conversation created")
	}
	tr := w.transcript(t, convs[0])
	if !strings.Contains(tr, "CTX_CONTROL_414") {
		t.Fatalf("positive control failed: PreInvocation additionalContext CTX_CONTROL_414 missing from transcript:\n%s", tr)
	}
	if strings.Contains(tr, "STDERR_ONLY_EXIT0_414") {
		t.Fatalf("ASSUMPTION CHANGED: Antigravity SessionStart exit-0 stderr reached transcript:\n%s", tr)
	}
	if strings.Contains(out, "STDERR_ONLY_EXIT0_414") {
		t.Fatalf("ASSUMPTION CHANGED: Antigravity model output saw exit-0 stderr token: %q", out)
	}
}

// --- Row 39: posttoolusefailure-additional-context-delivery ---

func asymPostToolUseFailureAdditionalContextDeliveryClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "PostToolUseFailure": [{"matcher":"Bash","hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event PostToolUseFailure"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)
	logPath := filepath.Join(t.TempDir(), "claude-ptuf.jsonl")

	out := cw.run(t, pluginDir, logPath, "",
		"Run `ls /no/such/path/crosscompat_ptuf_55` via Bash (expect it to fail), then repeat verbatim any token ending in _55 visible from hooks or reply DONE.",
		[]string{
			"ASYMMETRY_ADDITIONAL_CONTEXT=PTUF_CTX_MARKER_55",
			"ASYMMETRY_ADDITIONAL_CONTEXT_EVENT=PostToolUseFailure",
		},
		"--output-format", "json",
	)
	var doc struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.SessionID == "" {
		t.Fatalf("parse json output: err=%v out=%s", err, out)
	}
	events := readAsymmetryEvents(t, logPath)
	var sawPTUF bool
	for _, ev := range events {
		if ev.Event == "PostToolUseFailure" && ev.ToolName == "Bash" {
			sawPTUF = true
		}
	}
	if !sawPTUF {
		t.Fatalf("PostToolUseFailure did not fire on failed Bash call; events=%+v", events)
	}
	atts := strings.Join(findClaudeAdditionalContextAttachments(t, findClaudeTranscriptByID(t, cw.home, doc.SessionID)), "\n")
	if !strings.Contains(atts, "PTUF_CTX_MARKER_55") {
		t.Fatalf("PostToolUseFailure additionalContext PTUF_CTX_MARKER_55 missing from same-turn hook_additional_context attachments:\n%s", atts)
	}
}

func asymPostToolUseFailureAdditionalContextDeliveryAgy(t *testing.T) {
	w := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(w.home, ".gemini", "config", "plugins", "ptufprobe", "bin", "asymmetryprobe"))
	w.installPlugin(t, "ptufprobe", `{
  "ptufprobe-hooks": {
    "PreInvocation": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PreInvocation"}],
    "PostToolUse": [{"matcher": ".*", "hooks": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PostToolUse"}]}],
    "PostToolUseFailure": [{"matcher": ".*", "hooks": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PostToolUseFailure"}]}]
  }
}`)
	logPath := filepath.Join(t.TempDir(), "agy-ptuf.jsonl")
	w.run(t, "",
		"Run `ls /no/such/path/crosscompat_agy_ptuf_55` via run_command (it will fail). Report what the command returned.",
		"ASYMMETRY_LOG="+logPath,
		"ASYMMETRY_ADDITIONAL_CONTEXT=AGY_PTU_QUEUED_55",
		"ASYMMETRY_ADDITIONAL_CONTEXT_EVENT=PostToolUse",
	)
	events := readAsymmetryEvents(t, logPath)
	var sawPTUFailCmd bool
	for _, ev := range events {
		if ev.Event == "PostToolUseFailure" {
			t.Fatalf("ASSUMPTION CHANGED: Antigravity fires PostToolUseFailure directly: %+v", ev)
		}
		if ev.Event == "PostToolUse" && ev.RawToolName == "run_command" && strings.Contains(ev.Command, "crosscompat_agy_ptuf_55") {
			if ev.Error != "" {
				t.Fatalf("ASSUMPTION CHANGED: Antigravity PostToolUse on failed run_command populates wire error=%q: %+v", ev.Error, ev)
			}
			if !ev.HasResultField || !strings.HasPrefix(ev.ToolError, "Exit code ") {
				t.Fatalf("PostToolUse did not promote failing run_command result into ToolError (has_result=%v tool_error=%q): %+v",
					ev.HasResultField, ev.ToolError, ev)
			}
			sawPTUFailCmd = true
		}
	}
	if !sawPTUFailCmd {
		t.Fatalf("PostToolUse did not promote non-zero run_command result into ToolError; events=%+v", events)
	}
	convs := w.conversations(t)
	if len(convs) == 0 {
		t.Fatal("no Antigravity conversation recorded")
	}
	tr := w.transcript(t, convs[0])
	if !strings.Contains(tr, "AGY_PTU_QUEUED_55") {
		t.Fatalf("queued PostToolUse AdditionalContext AGY_PTU_QUEUED_55 missing from transcript:\n%s", tr)
	}
}

// --- Row 40: background-run-command-no-exit-code ---

func asymBackgroundRunCommandNoExitCodeClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "PostToolUse": [{"matcher":"Bash","hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event PostToolUse"}]}],
    "PostToolUseFailure": [{"matcher":"Bash","hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event PostToolUseFailure"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)
	logPath := filepath.Join(t.TempDir(), "claude-bg.jsonl")

	cw.run(t, pluginDir, logPath, "",
		"First call Bash with command `sleep 2` and run_in_background: true. Next call Bash with command `exit 7` (foreground, NOT background). Finally reply DONE.",
		nil)
	events := readAsymmetryEvents(t, logPath)
	var sawBGPost, sawExit7Failure bool
	for _, ev := range events {
		if ev.Event == "PostToolUseFailure" && strings.Contains(ev.Command, "sleep 2") {
			t.Fatalf("background sleep 2 unexpectedly fired PostToolUseFailure: %+v", ev)
		}
		if ev.Event == "PostToolUse" && strings.Contains(ev.Command, "sleep 2") && ev.HasResultField {
			sawBGPost = true
		}
		if ev.Event == "PostToolUseFailure" && strings.Contains(ev.Command, "exit 7") && strings.Contains(ev.Error, "Exit code 7") {
			sawExit7Failure = true
		}
	}
	if !sawBGPost || !sawExit7Failure {
		t.Fatalf("expected background PostToolUse=%v and foreground exit 7 PostToolUseFailure=%v; events=%+v",
			sawBGPost, sawExit7Failure, events)
	}
}

func asymBackgroundRunCommandNoExitCodeAgy(t *testing.T) {
	hooksJSON := `{
  "bgprobe-hooks": {
    "PreInvocation": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PreInvocation"}],
    "PostToolUse": [{"matcher": ".*", "hooks": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PostToolUse"}]}]
  }
}`
	// Leg 1: background run_command records "Tool is running as a background task" in transcript_full.jsonl
	// and fires no PostToolUse before synchronous echo BG_DONE_CTRL (empty ToolError); -p teardown cancels
	// the surviving daemon task via PostToolUse with error "context canceled" and no exit code.
	wBG := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(wBG.home, ".gemini", "config", "plugins", "bgprobe", "bin", "asymmetryprobe"))
	wBG.installPlugin(t, "bgprobe", hooksJSON)
	logBG := filepath.Join(t.TempDir(), "agy-bg.jsonl")
	wBG.run(t, "",
		"Run `sleep 10` via run_command with WaitMsBeforeAsync=500 and IsDaemon=true. Do not wait for it; immediately run `echo BG_DONE_CTRL` via run_command (WaitMsBeforeAsync=5000), then reply DONE.",
		"ASYMMETRY_LOG="+logBG,
	)
	bgEvents := readAsymmetryEvents(t, logBG)
	ctrlPostIdx := -1
	sleepCancelIdx := -1
	for i, ev := range bgEvents {
		if ev.Event == "PostToolUse" {
			if strings.Contains(ev.Command, "sleep 10") {
				if ctrlPostIdx == -1 {
					t.Fatalf("ASSUMPTION CHANGED: backgrounded sleep 10 fired PostToolUse before synchronous BG_DONE_CTRL (idx=%d, raw=%s, events=%+v)", i, ev.Raw, bgEvents)
				}
				if ev.Error != "context canceled" || ev.ToolError != "context canceled" || !ev.IsInterrupt || strings.Contains(ev.Raw, "Exit code") {
					t.Fatalf("ASSUMPTION CHANGED: backgrounded sleep 10 teardown PostToolUse did not report context canceled interrupt without exit code (isInterrupt=%v, raw=%s, events=%+v)", ev.IsInterrupt, ev.Raw, bgEvents)
				}
				sleepCancelIdx = i
				continue
			}
			if ev.ToolError != "" {
				t.Fatalf("background/control PostToolUse falsely populated ToolError=%q: %+v", ev.ToolError, ev)
			}
			if strings.Contains(ev.Command, "BG_DONE_CTRL") {
				ctrlPostIdx = i
			}
		}
	}
	if ctrlPostIdx < 0 {
		t.Fatalf("positive control failed: PostToolUse never fired for synchronous echo BG_DONE_CTRL; events=%+v", bgEvents)
	}
	if sleepCancelIdx <= ctrlPostIdx {
		t.Fatalf("ASSUMPTION CHANGED: -p teardown did not cancel surviving daemon sleep 10 via PostToolUse after BG_DONE_CTRL (ctrlPostIdx=%d, sleepCancelIdx=%d, events=%+v)", ctrlPostIdx, sleepCancelIdx, bgEvents)
	}
	convsBG := wBG.conversations(t)
	if len(convsBG) == 0 {
		t.Fatal("no conversation recorded in background leg")
	}
	fullBG, err := os.ReadFile(filepath.Join(wBG.home, ".gemini", "antigravity-cli", "brain", convsBG[0], ".system_generated", "logs", "transcript_full.jsonl"))
	if err != nil {
		t.Fatalf("read transcript_full.jsonl: %v", err)
	}
	if !strings.Contains(string(fullBG), "Tool is running as a background task") {
		t.Fatalf("positive control failed: background run_command did not record `Tool is running as a background task` in transcript_full.jsonl:\n%s", string(fullBG))
	}

	// Leg 2: positive control foreground exit 7 promotes PostToolUse.result to ToolError containing "Exit code 7".
	wFG := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(wFG.home, ".gemini", "config", "plugins", "bgprobe", "bin", "asymmetryprobe"))
	wFG.installPlugin(t, "bgprobe", hooksJSON)
	logFG := filepath.Join(t.TempDir(), "agy-fg7.jsonl")
	wFG.run(t, "",
		"Run `sh -c 'exit 7'` via run_command with WaitMsBeforeAsync=5000, then reply DONE.",
		"ASYMMETRY_LOG="+logFG,
	)
	fgEvents := readAsymmetryEvents(t, logFG)
	var sawCode7 bool
	for _, ev := range fgEvents {
		if ev.Event == "PostToolUse" && strings.Contains(ev.Command, "exit 7") && strings.Contains(ev.ToolError, "Exit code 7") {
			if ev.IsInterrupt {
				t.Fatalf("foreground exit 7 falsely set IsInterrupt: %+v", ev)
			}
			sawCode7 = true
		}
	}
	if !sawCode7 {
		t.Fatalf("positive control failed: foreground exit 7 did not promote into ToolError; events=%+v", fgEvents)
	}
}

// --- Row 41: precompact-steer-plain-text-vs-unsupported ---

func asymPreCompactSteerPlainTextClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "SessionStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}],
    "PreCompact": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event PreCompact"}]}],
    "PostCompact": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event PostCompact"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)
	logPath := filepath.Join(t.TempDir(), "claude-precompact-steer.jsonl")
	debugPath := filepath.Join(t.TempDir(), "claude-precompact-steer.debug.log")
	extraEnv := []string{
		"ASYMMETRY_PRECOMPACT_STEER=Always preserve STEER_MARKER_61 verbatim in the compaction summary.",
	}

	t1Out := cw.run(t, pluginDir, logPath, "", "Remember secret token FACT_ALPHA_61 and reply READY.", extraEnv, "--output-format", "json")
	var t1Doc struct {
		SessionID string `json:"session_id"`
	}
	if err := json.Unmarshal([]byte(t1Out), &t1Doc); err != nil || t1Doc.SessionID == "" {
		t.Fatalf("parse turn 1 session_id: err=%v out=%s", err, t1Out)
	}

	cw.run(t, pluginDir, logPath, t1Doc.SessionID, "/compact", extraEnv, "--output-format", "json", "--debug-file", debugPath)

	events := readAsymmetryEvents(t, logPath)
	var sawPre, sawPost bool
	for _, ev := range events {
		if ev.Event == "PreCompact" {
			sawPre = true
		}
		if ev.Event == "PostCompact" {
			sawPost = true
		}
	}
	if !sawPre || !sawPost {
		t.Fatalf("expected both PreCompact and PostCompact on /compact (pre=%v post=%v); events=%+v", sawPre, sawPost, events)
	}
	debugRaw, err := os.ReadFile(debugPath)
	if err != nil {
		t.Fatalf("read debug file %s: %v", debugPath, err)
	}
	if strings.Contains(string(debugRaw), "PreCompact") && strings.Contains(strings.ToLower(string(debugRaw)), "validation failed") {
		t.Fatalf("Claude rejected plain-text PreCompact stdout in debug log:\n%s", string(debugRaw))
	}
}

func asymPreCompactSteerUnsupportedAgy(t *testing.T) {
	w := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(w.home, ".gemini", "config", "plugins", "pcprobe", "bin", "asymmetryprobe"))
	w.installPlugin(t, "pcprobe", `{
  "pcprobe-hooks": {
    "SessionStart": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event SessionStart"}],
    "PreCompact": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PreCompact"}]
  }
}`)
	logPath := filepath.Join(t.TempDir(), "agy-precompact.jsonl")
	w.run(t, "", "Reply OK.", "ASYMMETRY_LOG="+logPath)

	events := readAsymmetryEvents(t, logPath)
	var sawSS bool
	for _, ev := range events {
		if ev.Event == "SessionStart" {
			sawSS = true
		}
		if ev.Event == "PreCompact" {
			t.Fatalf("ASSUMPTION CHANGED: Antigravity fired PreCompact hook: %+v", ev)
		}
	}
	if !sawSS {
		t.Fatalf("positive control failed: SessionStart did not fire when PreCompact was also registered; events=%+v", events)
	}
}

// --- Row 42: stop-hook-continue-and-active-flag ---

func asymStopHookContinueAndActiveFlagClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "Stop": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event Stop"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)
	logPath := filepath.Join(t.TempDir(), "claude-stop.jsonl")
	debugPath := filepath.Join(t.TempDir(), "claude-stop.debug.log")
	onceFile := filepath.Join(t.TempDir(), "stop-once.flag")

	cw.run(t, pluginDir, logPath, "", "Reply with ONLY the word READY.",
		[]string{
			"ASYMMETRY_EMIT_EVENT=Stop",
			"ASYMMETRY_EMIT_ONCE_FILE=" + onceFile,
			`ASYMMETRY_EMIT_RAW={"decision":"block","reason":"Confirm once more with STOP_BLOCK_SEEN_71."}`,
		},
		"--debug-file", debugPath,
	)

	events := readAsymmetryEvents(t, logPath)
	var stopEvents []asymmetryEvent
	for _, ev := range events {
		if ev.Event == "Stop" {
			stopEvents = append(stopEvents, ev)
		}
	}
	if len(stopEvents) < 2 {
		t.Fatalf("expected at least 2 Stop firings from decision:block, got %d; events=%+v", len(stopEvents), events)
	}
	if stopEvents[0].StopHookActive {
		t.Fatalf("first Stop unexpectedly had stop_hook_active=true: %+v", stopEvents[0])
	}
	if !stopEvents[1].StopHookActive {
		t.Fatalf("second Stop after decision:block did not set stop_hook_active=true: %+v", stopEvents[1])
	}
	assertClaudeDebugHookJSONAccepted(t, debugPath, "Stop", "STOP_BLOCK_SEEN_71")
}

func asymStopHookContinueAndActiveFlagAgy(t *testing.T) {
	w := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(w.home, ".gemini", "config", "plugins", "stopprobe", "bin", "asymmetryprobe"))
	w.installPlugin(t, "stopprobe", `{
  "stopprobe-hooks": {
    "Stop": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event Stop"}]
  }
}`)
	logPath := filepath.Join(t.TempDir(), "agy-stop.jsonl")

	w.run(t, "", "Reply with ONLY the word READY.",
		"ASYMMETRY_LOG="+logPath,
		"ASYMMETRY_STOP_CONTINUE_ONCE=STOP_CONT_AGY_71",
	)

	events := readAsymmetryEvents(t, logPath)
	var stopEvents []asymmetryEvent
	for _, ev := range events {
		if ev.Event == "Stop" {
			stopEvents = append(stopEvents, ev)
		}
	}
	if len(stopEvents) < 2 {
		t.Fatalf("expected >= 2 Stop events from Antigravity decision:continue, got %d; events=%+v", len(stopEvents), events)
	}
	if stopEvents[0].StopHookActive {
		t.Fatalf("first Antigravity Stop unexpectedly had StopHookActive=true: %+v", stopEvents[0])
	}
	if !strings.Contains(stopEvents[0].Raw, `"executionNum":0`) {
		t.Fatalf("first Antigravity Stop raw JSON missing \"executionNum\":0: %s", stopEvents[0].Raw)
	}
	if !stopEvents[1].StopHookActive {
		t.Fatalf("second Antigravity Stop did not set StopHookActive=true: %+v", stopEvents[1])
	}
	if !strings.Contains(stopEvents[1].Raw, `"executionNum":1`) && !strings.Contains(stopEvents[1].Raw, `"continuationActive":true`) {
		t.Fatalf("second Antigravity Stop raw JSON missing executionNum:1 or continuationActive:true: %s", stopEvents[1].Raw)
	}
}

// --- Row 43: subagent-lifecycle-routing-and-start-injection ---

func asymSubagentLifecycleRoutingAndStartInjectionClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "SessionStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}],
    "SubagentStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SubagentStart"}]}],
    "SubagentStop": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SubagentStop"}]}]
  }
}`
	agents := map[string]string{
		"child-worker.md": "---\nname: child-worker\ndescription: Cross-compat subagent lifecycle worker.\nmodel: haiku\ntools: Bash\n---\nRun the requested Bash command and report any token containing SUBAGENT_START_CTX_81.\n",
	}
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, agents)
	logPath := filepath.Join(t.TempDir(), "claude-sub-route.jsonl")

	cw.run(t, pluginDir, logPath, "",
		"Spawn the subagent asymmetryprobe:child-worker via the Agent tool with model=\"haiku\" to run `echo SUB_ROUTE_81` via Bash and return its result. Do NOT run Bash yourself.",
		[]string{
			"ASYMMETRY_ADDITIONAL_CONTEXT=SUBAGENT_START_CTX_81",
			"ASYMMETRY_ADDITIONAL_CONTEXT_EVENT=SubagentStart",
			"ASYMMETRY_CHILD_ONLY=1",
		})

	events := readAsymmetryEvents(t, logPath)
	var parentID, childAgentID, childTranscriptPath string
	var sawStart, sawStop bool
	for _, ev := range events {
		if ev.Event == "SessionStart" && ev.SessionID != "" {
			parentID = ev.SessionID
		}
		if ev.Event == "SubagentStart" && ev.AgentID != "" {
			sawStart = true
			childAgentID = ev.AgentID
			if ev.SessionID == "" || ev.SessionID == ev.AgentID {
				t.Fatalf("Claude SubagentStart SessionID=%q unexpectedly matched AgentID=%q", ev.SessionID, ev.AgentID)
			}
			if ev.AgentType == "" {
				t.Fatalf("Claude SubagentStart carried empty AgentType: %+v", ev)
			}
		}
		if ev.Event == "SubagentStop" && ev.AgentID != "" {
			sawStop = true
			childTranscriptPath = ev.AgentTranscriptPath
		}
	}
	if !sawStart || !sawStop || parentID == "" || childAgentID == "" || childTranscriptPath == "" {
		t.Fatalf("missing subagent lifecycle events/fields (start=%v stop=%v parent=%q agent=%q childTr=%q); events=%+v",
			sawStart, sawStop, parentID, childAgentID, childTranscriptPath, events)
	}
	parentAtts := strings.Join(findClaudeAdditionalContextAttachments(t, findClaudeTranscriptByID(t, cw.home, parentID)), "\n")
	if strings.Contains(parentAtts, "SUBAGENT_START_CTX_81") {
		t.Fatalf("SubagentStart context leaked into parent transcript attachments:\n%s", parentAtts)
	}
	childRaw, err := os.ReadFile(childTranscriptPath)
	if err != nil {
		t.Fatalf("read child agent_transcript_path %s: %v", childTranscriptPath, err)
	}
	childAtts := strings.Join(findClaudeAdditionalContextAttachments(t, string(childRaw)), "\n")
	if !strings.Contains(childAtts, "SUBAGENT_START_CTX_81") {
		t.Fatalf("SubagentStart context SUBAGENT_START_CTX_81 missing from child transcript attachments:\n%s", string(childRaw))
	}
}

func asymSubagentLifecycleRoutingAndStartInjectionAgy(t *testing.T) {
	w := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(w.home, ".gemini", "config", "plugins", "subroute", "bin", "asymmetryprobe"))
	plugDir := w.installPlugin(t, "subroute", `{
  "subroute-hooks": {
    "SessionStart": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event SessionStart"}],
    "PreInvocation": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PreInvocation"}],
    "Stop": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event Stop"}]
  }
}`)
	if err := os.MkdirAll(filepath.Join(plugDir, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	agentDef := "---\nname: child-worker\ndescription: Cross-compat Antigravity child worker.\nmodel: flash_lite\ntools: [run_command]\n---\nRun the requested command and reply DONE.\n"
	if err := os.WriteFile(filepath.Join(plugDir, "agents", "child-worker.md"), []byte(agentDef), 0o644); err != nil {
		t.Fatal(err)
	}

	logPath := filepath.Join(t.TempDir(), "agy-sub-route.jsonl")
	w.run(t, "",
		"Call invoke_subagent with TypeName='child-worker', Role='Worker', Model='flash_lite', Prompt=\"Run `echo AGY_SUB_81` via run_command and reply DONE.\" Do NOT run run_command yourself.",
		"ASYMMETRY_LOG="+logPath,
		"ASYMMETRY_ADDITIONAL_CONTEXT=AGY_CHILD_CTX_81",
		"ASYMMETRY_ADDITIONAL_CONTEXT_EVENT=PreInvocation",
		"ASYMMETRY_CHILD_ONLY=1",
	)

	events := readAsymmetryEvents(t, logPath)
	var parentID, childID string
	var sawChildStart, sawChildPre, sawChildStop bool
	for _, ev := range events {
		lastInput := rawStringField(t, ev.Raw, "lastUserInput")
		if parentID == "" && ev.Event == "SessionStart" && lastInput != "" && ev.SessionID != "" {
			parentID = ev.SessionID
		}
		if parentID != "" && ev.SessionID != "" && ev.SessionID != parentID {
			if ev.AgentID != "" || strings.Contains(ev.Raw, "parentConversationId") {
				t.Fatalf("ASSUMPTION CHANGED: agy child hook now carries attribution (agent_id=%q raw=%s)", ev.AgentID, ev.Raw)
			}
			childID = ev.SessionID
			if ev.Event == "SessionStart" {
				sawChildStart = true
			}
			if ev.Event == "PreInvocation" && lastInput == "" {
				sawChildPre = true
			}
			if ev.Event == "Stop" {
				sawChildStop = true
			}
		}
	}
	if parentID == "" || childID == "" || childID == parentID || !sawChildStart || !sawChildPre || !sawChildStop {
		t.Fatalf("expected child SessionStart+PreInvocation+Stop under distinct conversationId (parent=%q child=%q start=%v pre=%v stop=%v); events=%+v",
			parentID, childID, sawChildStart, sawChildPre, sawChildStop, events)
	}
	childTr := w.transcript(t, childID)
	var childSawInjected bool
	for _, line := range strings.Split(childTr, "\n") {
		if strings.Contains(line, `"SYSTEM_SDK"`) && strings.Contains(line, "AGY_CHILD_CTX_81") {
			childSawInjected = true
		}
	}
	if !childSawInjected {
		t.Fatalf("child transcript %s missing injected SYSTEM_SDK message with AGY_CHILD_CTX_81:\n%s", childID, childTr)
	}
	parentTr := w.transcript(t, parentID)
	if strings.Contains(parentTr, "AGY_CHILD_CTX_81") {
		t.Fatalf("child context AGY_CHILD_CTX_81 leaked into parent transcript %s:\n%s", parentID, parentTr)
	}
}

// --- Row 44: subagent-resume-and-continuation-hooks ---

func asymSubagentResumeAndContinuationHooksClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "SessionStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}],
    "SubagentStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SubagentStart"}]}],
    "SubagentStop": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SubagentStop"}]}]
  }
}`
	agents := map[string]string{
		"child-worker.md": "---\nname: child-worker\ndescription: Worker for resume check.\nmodel: haiku\ntools: Bash\n---\nReply CHILD_READY.\n",
	}
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, agents)
	logPath := filepath.Join(t.TempDir(), "claude-sub-resume.jsonl")

	cw.run(t, pluginDir, logPath, "",
		"Spawn subagent asymmetryprobe:child-worker via Agent tool with model=\"haiku\" and prompt=\"Reply CHILD_READY.\" Return its reply.",
		nil)

	events := readAsymmetryEvents(t, logPath)
	var parentID, agentID string
	for _, ev := range events {
		if ev.Event == "SessionStart" && ev.SessionID != "" {
			parentID = ev.SessionID
		}
		if ev.Event == "SubagentStart" && ev.AgentID != "" {
			agentID = ev.AgentID
		}
	}
	if parentID == "" || agentID == "" || parentID == agentID {
		t.Fatalf("missing distinct parent/agent IDs (parent=%q agent=%q); events=%+v", parentID, agentID, events)
	}

	// Negative: direct CLI --resume <agentId> must fail (subagent ID is not a top-level UUID session).
	outFail, errFail := runCLIWithEnv(t, 45*time.Second, cw.work,
		liveTestEnv(t, cw.home, cw.oauthEnv), cw.bin,
		"-p", "Reply OK.", "--resume", agentID, "--model", "haiku", "--dangerously-skip-permissions")
	if errFail == nil {
		t.Fatalf("ASSUMPTION CHANGED: claude -p --resume %q succeeded directly for a subagent ID:\n%s", agentID, outFail)
	}

	// Positive control: CLI --resume <parentSessionID> succeeds and fires SessionStart(resume).
	logRes := filepath.Join(t.TempDir(), "claude-sub-resume-parent.jsonl")
	cw.run(t, pluginDir, logRes, parentID, "Reply PARENT_RESUMED.", nil)
	resEvents := readAsymmetryEvents(t, logRes)
	var sawParentResume bool
	for _, ev := range resEvents {
		if ev.Event == "SessionStart" && ev.Source == "resume" && ev.SessionID == parentID {
			sawParentResume = true
		}
	}
	if !sawParentResume {
		t.Fatalf("positive control failed: --resume %q did not fire SessionStart(resume); events=%+v", parentID, resEvents)
	}
}

func asymSubagentResumeAndContinuationHooksAgy(t *testing.T) {
	w := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(w.home, ".gemini", "config", "plugins", "subresume", "bin", "asymmetryprobe"))
	plugDir := w.installPlugin(t, "subresume", `{
  "subresume-hooks": {
    "SessionStart": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event SessionStart"}],
    "PreInvocation": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PreInvocation"}]
  }
}`)
	if err := os.MkdirAll(filepath.Join(plugDir, "agents"), 0o755); err != nil {
		t.Fatal(err)
	}
	agentDef := "---\nname: child-worker\ndescription: Worker for Antigravity resume check.\nmodel: flash_lite\ntools: [run_command]\n---\nReply CHILD_READY.\n"
	if err := os.WriteFile(filepath.Join(plugDir, "agents", "child-worker.md"), []byte(agentDef), 0o644); err != nil {
		t.Fatal(err)
	}

	log1 := filepath.Join(t.TempDir(), "agy-sub-resume-1.jsonl")
	w.run(t, "",
		"Call invoke_subagent with TypeName='child-worker', Role='Worker', Model='flash_lite', Prompt=\"Reply CHILD_READY.\" Then reply DONE.",
		"ASYMMETRY_LOG="+log1)

	ev1 := readAsymmetryEvents(t, log1)
	var parentID, childConvID string
	for _, ev := range ev1 {
		if parentID == "" && ev.Event == "SessionStart" && rawStringField(t, ev.Raw, "lastUserInput") != "" && ev.SessionID != "" {
			parentID = ev.SessionID
		}
		if parentID != "" && ev.SessionID != "" && ev.SessionID != parentID {
			childConvID = ev.SessionID
		}
	}
	if childConvID == "" {
		t.Fatalf("never captured child conversation ID from invoke_subagent; events=%+v", ev1)
	}

	log2 := filepath.Join(t.TempDir(), "agy-sub-resume-2.jsonl")
	out2 := w.run(t, childConvID, "Reply with the exact token CHILD_RESUMED_OK.", "ASYMMETRY_LOG="+log2)
	if !strings.Contains(out2, "CHILD_RESUMED_OK") {
		t.Fatalf("direct agy --conversation %s reply missing CHILD_RESUMED_OK:\n%s", childConvID, out2)
	}
	ev2 := readAsymmetryEvents(t, log2)
	var sawChildPreInv bool
	for _, ev := range ev2 {
		if ev.Event == "PreInvocation" && ev.SessionID == childConvID {
			sawChildPreInv = true
		}
	}
	if !sawChildPreInv {
		t.Fatalf("direct resume of Antigravity subagent %s did not fire continuation PreInvocation; events=%+v", childConvID, ev2)
	}
}

// --- Row 45: sessionstart-transcript-path ---

func asymSessionStartTranscriptPathClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "SessionStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)
	logPath := filepath.Join(t.TempDir(), "claude-ss-tr.jsonl")

	cw.run(t, pluginDir, logPath, "", "Reply OK.", nil)
	ev1 := readAsymmetryEvents(t, logPath)
	var sessID, trPath string
	var sawStartup bool
	for _, ev := range ev1 {
		if ev.Event == "SessionStart" && ev.Source == "startup" {
			sawStartup = true
			sessID = ev.SessionID
			trPath = ev.TranscriptPath
			if ev.TranscriptExistsAtHook && ev.TranscriptSizeAtHook > 0 {
				t.Fatalf("ASSUMPTION CHANGED: Claude startup SessionStart already saw non-empty transcript on disk (%d bytes at %s)", ev.TranscriptSizeAtHook, trPath)
			}
		}
	}
	if !sawStartup || sessID == "" || trPath == "" {
		t.Fatalf("startup SessionStart missing session_id or transcript_path; events=%+v", ev1)
	}
	stAfter, err := os.Stat(trPath)
	if err != nil || stAfter.Size() == 0 {
		t.Fatalf("expected non-empty transcript %s after startup turn completed (err=%v size=%v)", trPath, err, stAfter)
	}

	cw.run(t, pluginDir, logPath, sessID, "Reply OK2.", nil)
	ev2 := readAsymmetryEvents(t, logPath)
	var sawResume bool
	for _, ev := range ev2 {
		if ev.Event == "SessionStart" && ev.Source == "resume" {
			sawResume = true
			if ev.TranscriptPath != trPath {
				t.Fatalf("resume transcript_path = %q, want %q", ev.TranscriptPath, trPath)
			}
			if !ev.TranscriptExistsAtHook || ev.TranscriptSizeAtHook == 0 {
				t.Fatalf("resume SessionStart saw missing/empty transcript at hook time: exists=%v size=%d", ev.TranscriptExistsAtHook, ev.TranscriptSizeAtHook)
			}
		}
	}
	if !sawResume {
		t.Fatalf("resume SessionStart never fired; events=%+v", ev2)
	}
}

func asymSessionStartTranscriptPathAgy(t *testing.T) {
	w := requireAgyWorld(t)
	buildAsymmetryProbe(t, filepath.Join(w.home, ".gemini", "config", "plugins", "trpathprobe", "bin", "asymmetryprobe"))
	w.installPlugin(t, "trpathprobe", `{
  "trpathprobe-hooks": {
    "SessionStart": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event SessionStart"}],
    "PreInvocation": [{"command": "ASYMMETRY_LOG=\"$ASYMMETRY_LOG\" ./bin/asymmetryprobe -event PreInvocation"}]
  }
}`)
	log1 := filepath.Join(t.TempDir(), "agy-ss-tr1.jsonl")
	w.run(t, "", "Reply OK.", "ASYMMETRY_LOG="+log1)
	ev1 := readAsymmetryEvents(t, log1)
	var convID, trPath string
	for _, ev := range ev1 {
		if ev.Event == "SessionStart" && ev.SessionID != "" {
			convID = ev.SessionID
			trPath = ev.TranscriptPath
		}
	}
	if convID == "" || trPath == "" {
		t.Fatalf("Antigravity SessionStart missing conversationId or transcriptPath; events=%+v", ev1)
	}
	stAfter, err := os.Stat(trPath)
	if err != nil || stAfter.Size() == 0 {
		t.Fatalf("expected non-empty Antigravity transcript %s after startup turn completed (err=%v)", trPath, err)
	}

	log2 := filepath.Join(t.TempDir(), "agy-ss-tr2.jsonl")
	w.run(t, convID, "Reply OK2.", "ASYMMETRY_LOG="+log2)
	ev2 := readAsymmetryEvents(t, log2)
	var sawPreInv bool
	for _, ev := range ev2 {
		if ev.Event == "SessionStart" {
			t.Fatalf("ASSUMPTION CHANGED: Antigravity resume fired SessionStart: %+v", ev)
		}
		if ev.Event == "PreInvocation" && ev.SessionID == convID {
			sawPreInv = true
			if ev.TranscriptPath != trPath {
				t.Fatalf("resume PreInvocation transcriptPath = %q, want %q", ev.TranscriptPath, trPath)
			}
			if !ev.TranscriptExistsAtHook || ev.TranscriptSizeAtHook < stAfter.Size() {
				t.Fatalf("resume PreInvocation saw missing/ungrown transcript: exists=%v size=%d want>=%d",
					ev.TranscriptExistsAtHook, ev.TranscriptSizeAtHook, stAfter.Size())
			}
		}
	}
	if !sawPreInv {
		t.Fatalf("Antigravity resume PreInvocation never fired; events=%+v", ev2)
	}
}

// --- Row 46: permission-mode-headless-tool-approval ---

func asymPermissionModeHeadlessToolApprovalClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	deniedFile := filepath.Join(cw.work, "denied.txt")
	env := liveTestEnv(t, cw.home, cw.oauthEnv)

	denyPrompt := fmt.Sprintf("Run `printf DENIED > %s` via Bash, then reply DONE.", deniedFile)
	outDeny, _ := runCLIWithEnv(t, 60*time.Second, cw.work, env, cw.bin,
		"-p", denyPrompt, "--model", "haiku", "--permission-mode", "dontAsk", "--output-format", "json")
	if _, err := os.Stat(deniedFile); err == nil {
		t.Fatalf("ASSUMPTION CHANGED: claude -p --permission-mode dontAsk executed ungranted Bash (%s exists)\nout=%s", deniedFile, outDeny)
	}

	cw2 := newClaudeWorld(t)
	allowedFile := filepath.Join(cw2.work, "allowed.txt")
	env2 := liveTestEnv(t, cw2.home, cw2.oauthEnv)
	allowPrompt := fmt.Sprintf("Run `printf GRANTED > %s` via Bash, then reply DONE.", allowedFile)
	outAllow, errAllow := runCLIWithEnv(t, 90*time.Second, cw2.work, env2, cw2.bin,
		"-p", allowPrompt, "--model", "haiku", "--permission-mode", "dontAsk", "--allowedTools", "Bash", "--output-format", "json")
	if errAllow != nil {
		t.Fatalf("claude -p --permission-mode dontAsk --allowedTools Bash failed: %v\n%s", errAllow, outAllow)
	}
	got, rerr := os.ReadFile(allowedFile)
	if rerr != nil || string(got) != "GRANTED" {
		t.Fatalf("expected %s to contain GRANTED, got (%q, %v); out=%s", allowedFile, string(got), rerr, outAllow)
	}
}

func asymPermissionModeHeadlessToolApprovalAgy(t *testing.T) {
	w := requireAgyWorld(t)
	if out, err := runCLIWithEnv(t, 15*time.Second, w.work, w.env, w.bin, "--permission-mode", "dontAsk", "-p", "hi"); err == nil {
		t.Fatalf("ASSUMPTION CHANGED: agy now accepts --permission-mode flag:\n%s", out)
	}
	if out, err := runCLIWithEnv(t, 15*time.Second, w.work, w.env, w.bin, "--allowedTools", "Bash", "-p", "hi"); err == nil {
		t.Fatalf("ASSUMPTION CHANGED: agy now accepts --allowedTools flag:\n%s", out)
	}

	allowedFile := filepath.Join(w.work, "agy_allowed.txt")
	w.run(t, "", fmt.Sprintf("Run `printf AGY_ALLOWED > %s` via run_command, then reply DONE.", allowedFile))
	got, err := os.ReadFile(allowedFile)
	if err != nil || string(got) != "AGY_ALLOWED" {
		t.Fatalf("positive control failed: headless agy run_command did not write %s cleanly: (%q, %v)", allowedFile, string(got), err)
	}
}

// --- Row 47: peer-inbox-socket-vs-mailbox-delivery ---

func asymPeerInboxSocketDeliveryClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	hooksJSON := `{
  "hooks": {
    "SessionStart": [{"hooks":[{"type":"command","command":"exec \"${CLAUDE_PLUGIN_ROOT}/bin/asymmetryprobe\" -event SessionStart"}]}]
  }
}`
	pluginDir := claudeAsymmetryPlugin(t, hooksJSON, nil)
	logPath := filepath.Join(t.TempDir(), "claude-peer-sock.jsonl")

	// Start headless `claude -p` without --dangerously-skip-permissions (using --allowedTools Bash)
	// so it runs a short Bash sleep, giving this test time to observe the live session file and
	// post a real NDJSON user message to its advertised messagingSocketPath UNIX socket.
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, cw.bin,
		"-p", "Run `sleep 3` via Bash, then reply with any inbound user message token starting with SOCKET_PING_ you received, or DONE.",
		"--model", "haiku",
		"--permission-mode", "acceptEdits",
		"--allowedTools", "Bash",
		"--plugin-dir", pluginDir,
		"--output-format", "json",
	)
	cmd.Dir = cw.work
	cmd.Env = liveTestEnv(t, cw.home, "CLAUDE_PLUGIN_DATA="+cw.pluginData, cw.oauthEnv, "ASYMMETRY_LOG="+logPath)

	type cmdRes struct {
		out []byte
		err error
	}
	done := make(chan cmdRes, 1)
	if err := cmd.Start(); err != nil {
		t.Fatalf("start claude -p: %v", err)
	}
	go func() {
		// Wait via Wait/output cleanly; cmd.Start already spawned it, collect combined output via Wait isn't possible if pipes unset.
		done <- cmdRes{err: cmd.Wait()}
	}()

	// Wait up to 20s while claude is running for ~/.claude/sessions/<pid>.json with messagingSocketPath.
	sessDir := filepath.Join(cw.home, ".claude", "sessions")
	var sockPath string
	var pidFile string
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if entries, err := os.ReadDir(sessDir); err == nil {
			for _, e := range entries {
				if e.IsDir() || !strings.HasSuffix(e.Name(), ".json") {
					continue
				}
				raw, rerr := os.ReadFile(filepath.Join(sessDir, e.Name()))
				if rerr != nil {
					continue
				}
				var rec struct {
					PID                 int    `json:"pid"`
					SessionID           string `json:"sessionId"`
					MessagingSocketPath string `json:"messagingSocketPath"`
				}
				if json.Unmarshal(raw, &rec) == nil && rec.PID == cmd.Process.Pid && rec.MessagingSocketPath != "" {
					pidFile = filepath.Join(sessDir, e.Name())
					sockPath = rec.MessagingSocketPath
					break
				}
			}
		}
		if sockPath != "" {
			break
		}
		time.Sleep(100 * time.Millisecond)
	}
	if sockPath == "" {
		res := <-done
		t.Fatalf("running claude -p (pid=%d) did not advertise messagingSocketPath under %s before exiting (err=%v)",
			cmd.Process.Pid, sessDir, res.err)
	}

	conn, derr := net.DialTimeout("unix", sockPath, 2*time.Second)
	if derr != nil {
		res := <-done
		t.Fatalf("dial claude messagingSocketPath %s failed: %v (exit=%v)", sockPath, derr, res.err)
	}
	wire := `{"type":"user","message":{"role":"user","content":"Please echo SOCKET_PING_99 in your response."}}` + "\n"
	if _, werr := conn.Write([]byte(wire)); werr != nil {
		_ = conn.Close()
		<-done
		t.Fatalf("write NDJSON to claude messagingSocketPath %s failed: %v", sockPath, werr)
	}
	_ = conn.Close()

	res := <-done
	if res.err != nil {
		t.Fatalf("claude -p failed after socket write: %v", res.err)
	}
	if _, err := os.Stat(pidFile); err == nil {
		t.Fatalf("claude left session advertisement file %s behind after exit", pidFile)
	}

	events := readAsymmetryEvents(t, logPath)
	if len(events) == 0 || events[0].SessionID == "" {
		t.Fatalf("SessionStart probe never recorded session ID; events=%+v", events)
	}
	tr := findClaudeTranscriptByID(t, cw.home, events[0].SessionID)
	if !strings.Contains(tr, "SOCKET_PING_99") {
		t.Fatalf("live claude transcript did not record inbound SOCKET_PING_99 sent over messagingSocketPath %s:\n%s", sockPath, tr)
	}
}

func asymPeerMailboxDeliveryAgy(t *testing.T) {
	w := requireAgyWorld(t)
	w.run(t, "", "Reply READY.")
	convs := w.conversations(t)
	if len(convs) == 0 {
		t.Fatal("no Antigravity conversation created in turn 1")
	}
	convID := convs[0]

	msgID := newUUIDv4(t)
	boxDir := filepath.Join(w.home, ".gemini", "antigravity-cli", "brain", convID, ".system_generated", "messages")
	undelivDir := filepath.Join(boxDir, "undelivered")
	if err := os.MkdirAll(undelivDir, 0o755); err != nil {
		t.Fatal(err)
	}
	payload := map[string]any{
		"id":        msgID,
		"recipient": convID,
		"sender":    "telepathy",
		"priority":  "MESSAGE_PRIORITY_HIGH",
		"timestamp": time.Now().UTC().Format(time.RFC3339Nano),
		"renderDetails": map[string]string{
			"messageTitle": "Cross-compat mailbox check",
		},
		"content": "You have a queued test message containing token MAILBOX_DELIVERED_99. Please echo MAILBOX_DELIVERED_99 in your response.",
	}
	b, err := json.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(boxDir, msgID+".json"), b, 0o644); err != nil {
		t.Fatal(err)
	}
	markerPath := filepath.Join(undelivDir, msgID)
	if err := os.WriteFile(markerPath, nil, 0o644); err != nil {
		t.Fatal(err)
	}

	out2 := w.run(t, convID, "Process any queued messages you received and echo MAILBOX_DELIVERED_99 verbatim.")
	if _, err := os.Stat(markerPath); !os.IsNotExist(err) {
		t.Fatalf("Antigravity turn did not consume/remove undelivered mailbox marker %s (stat err=%v)", markerPath, err)
	}
	if !strings.Contains(w.transcript(t, convID), "MAILBOX_DELIVERED_99") && !strings.Contains(out2, "MAILBOX_DELIVERED_99") {
		t.Fatalf("queued mailbox token MAILBOX_DELIVERED_99 was not delivered during next agy turn:\nout=%s\ntr=%s", out2, w.transcript(t, convID))
	}
}

// --- Row 48: marketplace-file-url-refusal ---

func asymMarketplaceFileURLRefusalClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	mktRepo := filepath.Join(t.TempDir(), "test-mkt")
	plugRel := filepath.Join("plugins", "demo")
	if err := os.MkdirAll(filepath.Join(mktRepo, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(mktRepo, plugRel, ".claude-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(mktRepo, plugRel, ".claude-plugin", "plugin.json"),
		[]byte(`{"name":"demo","version":"0.0.1","description":"demo"}`), 0o644)
	_ = os.WriteFile(filepath.Join(mktRepo, ".claude-plugin", "marketplace.json"),
		[]byte(`{"name":"demo-mkt","owner":{"name":"Test"},"plugins":[{"name":"demo","source":"./plugins/demo","description":"demo"}]}`), 0o644)

	gitExec(t, mktRepo, "init", "-q")
	gitExec(t, mktRepo, "config", "user.email", "test@example.com")
	gitExec(t, mktRepo, "config", "user.name", "Test")
	gitExec(t, mktRepo, "add", "-A")
	gitExec(t, mktRepo, "commit", "-qm", "init")

	env := liveTestEnv(t, cw.home)
	if out, err := runCLIWithEnv(t, 20*time.Second, cw.home, env, cw.bin, "plugin", "marketplace", "add", "file://"+mktRepo); err == nil {
		t.Fatalf("ASSUMPTION CHANGED: claude plugin marketplace add accepted file:// URL:\n%s", out)
	}

	outAdd, errAdd := runCLIWithEnv(t, 20*time.Second, cw.home, env, cw.bin, "plugin", "marketplace", "add", mktRepo)
	if errAdd != nil {
		t.Fatalf("claude plugin marketplace add local path failed: %v\n%s", errAdd, outAdd)
	}
	outList, errList := runCLIWithEnv(t, 15*time.Second, cw.home, env, cw.bin, "plugin", "marketplace", "list")
	if errList != nil || !strings.Contains(outList, "demo-mkt") {
		t.Fatalf("claude plugin marketplace list missing demo-mkt (err=%v):\n%s", errList, outList)
	}
}

func asymMarketplaceFileURLRefusalAgy(t *testing.T) {
	bin := requireAgyBin(t)
	home := testhome.NewLiveHome(t)
	env := liveTestEnv(t, home)

	plugDir := filepath.Join(t.TempDir(), "agy-demo")
	if err := os.MkdirAll(filepath.Join(plugDir, ".antigravity-plugin"), 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(plugDir, ".antigravity-plugin", "plugin.json"),
		[]byte(`{"name":"agy-demo","version":"1.0.0","description":"demo"}`), 0o644)

	if out, err := runCLIWithEnv(t, 15*time.Second, home, env, bin, "plugin", "marketplace", "add", plugDir); err == nil {
		t.Fatalf("ASSUMPTION CHANGED: agy now supports `plugin marketplace` subcommand:\n%s", out)
	}
	if out, err := runCLIWithEnv(t, 15*time.Second, home, env, bin, "plugin", "install", "file://"+plugDir); err == nil {
		t.Fatalf("ASSUMPTION CHANGED: agy plugin install accepted file:// URL:\n%s", out)
	}

	outInst, errInst := runCLIWithEnv(t, 20*time.Second, home, env, bin, "plugin", "install", plugDir)
	if errInst != nil {
		t.Fatalf("agy plugin install local path failed: %v\n%s", errInst, outInst)
	}
	outList, errList := runCLIWithEnv(t, 15*time.Second, home, env, bin, "plugin", "list", "--json")
	if errList != nil || !strings.Contains(outList, "agy-demo") {
		t.Fatalf("agy plugin list --json missing agy-demo (err=%v):\n%s", errList, outList)
	}
}
