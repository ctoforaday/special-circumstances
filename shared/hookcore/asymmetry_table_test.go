package hookcore_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

// asymmetryRow declares one harness asymmetry the repository relies on, paired directly with its
// Claude Code and Antigravity live verification functions. Storing the two func(*testing.T) values
// directly in this table makes Claude/Antigravity pairing compiler-checked and eliminates any
// string-to-test lookup table or AST scanner.
type asymmetryRow struct {
	ID              string
	Claim           string
	ClaudeBehaviour string
	AgyBehaviour    string
	RelyingOn       []string
	Upstream        []string
	Claude          func(*testing.T)
	Agy             func(*testing.T)
}

// harnessAsymmetries is the single authoritative catalogue of cross-harness behavioural
// asymmetries relied on by this repository (#1926). Adding a new workaround for either harness
// requires adding a paired row here.
var harnessAsymmetries = []asymmetryRow{
	{
		ID:              "session-start-on-resume",
		Claim:           "Resuming an existing session fires SessionStart(source=resume) on Claude Code, whereas Antigravity does not fire SessionStart on --conversation (even across a fresh language server); only PreInvocation with invocationNum==0 fires.",
		ClaudeBehaviour: "Fires SessionStart with source=\"resume\" and the resumed session_id on `claude --resume <id>`.",
		AgyBehaviour:    "Fires SessionStart on turn 1, then fires no SessionStart on `agy --conversation <id>` (fresh language server); only PreInvocation with invocationNum==0 fires.",
		RelyingOn: []string{
			"plugins/prosthetic-conscience/tools/internal/sessionstart/main.go",
			"plugins/gray-area/tools/cmd/gray-area-capture/main.go",
			"shared/hookcore/hookcore.go",
			"docs/local-development.md",
		},
		Claude: asymSessionStartOnResumeClaude,
		Agy:    asymSessionStartOnResumeAgy,
	},
	{
		ID:              "hook-plugin-root-env",
		Claim:           "Claude Code passes CLAUDE_PLUGIN_ROOT (and no PLUGIN_ROOT) to hook processes; Antigravity passes PLUGIN_ROOT, PLUGIN_DATA, and ANTIGRAVITY_CONVERSATION_ID (and no CLAUDE_PLUGIN_ROOT) on both SessionStart and PreInvocation.",
		ClaudeBehaviour: "Hook environment includes CLAUDE_PLUGIN_ROOT and omits PLUGIN_ROOT.",
		AgyBehaviour:    "Both SessionStart and PreInvocation hook environments include PLUGIN_ROOT, PLUGIN_DATA, and ANTIGRAVITY_CONVERSATION_ID, and omit CLAUDE_PLUGIN_ROOT.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"shared/hookfailures/failures.go",
		},
		Claude: asymHookPluginRootEnvClaude,
		Agy:    asymHookPluginRootEnvAgy,
	},
	{
		ID:              "hook-wake-credentials",
		Claim:           "Antigravity hooks receive no language-server address or CSRF token (only ANTIGRAVITY_CONVERSATION_ID), while the agent shell receives all three; Claude Code advertises every running session in ~/.claude/sessions/<pid>.json visible directly to hooks with no step in an agent's shell.",
		ClaudeBehaviour: "Creates ~/.claude/sessions/<pid>.json containing pid, sessionId, and cwd readable during SessionStart with no command in an agent's shell.",
		AgyBehaviour:    "Hook processes never receive ANTIGRAVITY_LS_ADDRESS or ANTIGRAVITY_CSRF_TOKEN (only ANTIGRAVITY_CONVERSATION_ID); the agent's run_command shell receives all three.",
		RelyingOn: []string{
			"plugins/gray-area/tools/internal/peer/peer.go",
			"plugins/gray-area/tools/internal/telecli/agyprovision.go",
			"docs/local-development.md",
		},
		Upstream: []string{"google-antigravity/antigravity-cli#1741"},
		Claude:   asymHookWakeCredentialsClaude,
		Agy:      asymHookWakeCredentialsAgy,
	},
	{
		ID:              "standalone-server-daemon-wake-route",
		Claim:           "A standalone Claude Code session advertises its live session file (~/.claude/sessions/<pid>.json) and removes it on exit; a standalone non-daemon Antigravity session (measured via `agy -p` as proxy) writes no wake-credential or bare-port discovery file under ~/.gemini (outside `cli*.log`) even while alive with ANTIGRAVITY_LS_ADDRESS and ANTIGRAVITY_CSRF_TOKEN in its shell.",
		ClaudeBehaviour: "Writes ~/.claude/sessions/<pid>.json matching pid, sessionId, and cwd while alive, and removes that file when the standalone process exits.",
		AgyBehaviour:    "While alive with ANTIGRAVITY_LS_ADDRESS and ANTIGRAVITY_CSRF_TOKEN in its shell, standalone `agy -p` leaves zero files under ~/.gemini containing either wake credential or (outside `cli*.log`) the bare server port.",
		RelyingOn: []string{
			"plugins/gray-area/tools/internal/telecli/agyprovision.go",
			"plugins/gray-area/tools/internal/telecli/send.go",
			"plugins/gray-area/tools/internal/peer/agy_proc_linux.go",
		},
		Claude: asymStandaloneWakeRouteClaude,
		Agy:    asymStandaloneWakeRouteAgy,
	},
	{
		ID:              "hooks-manifest-location",
		Claim:           "Antigravity loads hooks only from the plugin root hooks.json (.antigravity-plugin/hooks.json is never loaded and a hooks field in .antigravity-plugin/plugin.json is ignored); Claude Code loads hooks from .claude-plugin/hooks.json referenced by .claude-plugin/plugin.json.",
		ClaudeBehaviour: "Reads \"hooks\": \"./.claude-plugin/hooks.json\" from .claude-plugin/plugin.json, validates it cleanly, and invokes those hooks at runtime.",
		AgyBehaviour:    "Rejects .antigravity-plugin/hooks.json as never loaded and ignores \"hooks\" in .antigravity-plugin/plugin.json; neither fires hooks at runtime unless root hooks.json is present.",
		RelyingOn: []string{
			"scripts/validatejson/hooks.go",
			"scripts/pluginparity/main.go",
			"plans/dual-target-claude-antigravity.md",
		},
		Claude: asymHooksManifestLocationClaude,
		Agy:    asymHooksManifestLocationAgy,
	},
	{
		ID:              "plugin-manifest-accepted-fields",
		Claim:           "Antigravity's .antigravity-plugin/plugin.json accepts only identity and display fields and fails strict validation on Claude-only fields (dependencies, hooks); Claude Code's .claude-plugin/plugin.json accepts hooks and agents.",
		ClaudeBehaviour: "`claude plugin validate` accepts \"hooks\" and \"agents\" in .claude-plugin/plugin.json.",
		AgyBehaviour:    "`agy plugin validate --strict` emits unknown-field warnings and exits non-zero when .antigravity-plugin/plugin.json carries \"dependencies\" or \"hooks\".",
		RelyingOn: []string{
			"scripts/marketplacegen/main.go",
			"scripts/pluginparity/main.go",
			"plans/dual-target-claude-antigravity.md",
		},
		Claude: asymPluginManifestAcceptedFieldsClaude,
		Agy:    asymPluginManifestAcceptedFieldsAgy,
	},
	{
		ID:              "failed-shell-command-hook",
		Claim:           "A failing shell command fires PostToolUseFailure with a non-empty error on Claude Code, whereas Antigravity fires PostToolUse with empty error and a non-zero exit header in `result` (which `hookcore.Read` promotes into `ToolError`).",
		ClaudeBehaviour: "Fires PostToolUseFailure with a non-empty error string when a Bash command exits non-zero.",
		AgyBehaviour:    "Fires no PostToolUseFailure on a non-zero run_command exit; PostToolUse carries `error:\"\"` and `result:\"Command exited with code 2.\\n\\nCommand output:\\n...\"`, which `hookcore.Read` normalizes to `ToolError:\"Exit code 2\\n...\"`.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"plugins/frank-exchange-of-views/tools/internal/hookcmd/post.go",
			"plugins/prosthetic-conscience/tools/internal/posttooluse/main.go",
		},
		Claude: asymFailedShellCommandHookClaude,
		Agy:    asymFailedShellCommandHookAgy,
	},
	{
		ID:              "workspace-plugin-shadowing",
		Claim:           "On Antigravity, a workspace .agents/plugins.json completely shadows the installed plugin copy under ~/.gemini/config/plugins; on Claude Code, a workspace .agents/plugins.json is ignored and does not shadow a loaded plugin.",
		ClaudeBehaviour: "Ignores .agents/plugins.json in the workspace; hooks from the explicitly loaded plugin still fire (while passing the workspace plugin via --plugin-dir fires normally as positive control).",
		AgyBehaviour:    "Loads the workspace plugin named in .agents/plugins.json instead of the installed copy in ~/.gemini/config/plugins, so the installed copy's hooks never fire.",
		RelyingOn: []string{
			"scripts/pluginparity/main.go",
			"AGENTS.md",
			"shared/hookcore/live_system_install_test.go",
		},
		Claude: asymWorkspacePluginShadowingClaude,
		Agy:    asymWorkspacePluginShadowingAgy,
	},
	{
		ID:              "remote-control-serve-help",
		Claim:           "Both `claude remote-control --help` and `agy remote-control serve --help` (alongside `agy remote-control --help`) print usage text and exit 0 immediately.",
		ClaudeBehaviour: "`claude remote-control --help` prints help text and exits 0.",
		AgyBehaviour:    "Both `agy remote-control --help` and `agy remote-control serve --help` print usage text and exit 0 immediately without entering sign-in.",
		RelyingOn: []string{
			"plugins/gray-area/tools/internal/peer/agy_proc_linux.go",
		},
		Claude: asymRemoteControlServeHelpClaude,
		Agy:    asymRemoteControlServeHelpAgy,
	},
	{
		ID:              "system-message-metadata-panic",
		Claim:           "Both Claude Code and Antigravity accept a systemMessage carrying metadata.user_markdown on SessionStart without panicking and deliver it cleanly.",
		ClaudeBehaviour: "Accepts {\"systemMessage\":\"...\",\"metadata\":{\"user_markdown\":\"...\"}} from SessionStart with exit_code 0 and completes cleanly.",
		AgyBehaviour:    "Delivers both plain systemMessage and systemMessage carrying metadata.user_markdown into transcript.jsonl cleanly with no hookcaller panic.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
		},
		Claude: asymSystemMessageMetadataPanicClaude,
		Agy:    asymSystemMessageMetadataPanicAgy,
	},
	{
		ID:              "workflow-child-attribution",
		Claim:           "Claude Code's Agent subagents fire SubagentStart/SubagentStop and carry agent_id on child tool hooks; Antigravity's run_workflow child agents fire neither and carry neither parentConversationId nor agentName.",
		ClaudeBehaviour: "Fires SubagentStart and SubagentStop with non-empty agent_id and stamps agent_id on the child's PostToolUse hooks.",
		AgyBehaviour:    "Fires no SubagentStart or SubagentStop for run_workflow child agents, child PostToolUse hooks carry empty agent_id/agent_type and no parentConversationId/agentName, and child.conversation_id is populated after the awaited run completes.",
		RelyingOn: []string{
			"plugins/frank-exchange-of-views/tools/internal/hookcmd/agysitting.go",
			"plugins/frank-exchange-of-views/skills/research-protocol/scripts/debate.py",
		},
		Claude: asymWorkflowChildAttributionClaude,
		Agy:    asymWorkflowChildAttributionAgy,
	},
	{
		ID:              "finish-tool-overwrite",
		Claim:           "Claude Code honors PreToolUse updatedInput on StructuredOutput; Antigravity ignores PreToolUse overwrite on the run_workflow finish tool.",
		ClaudeBehaviour: "Replaces the StructuredOutput payload with PreToolUse hookSpecificOutput.updatedInput.",
		AgyBehaviour:    "Fires PreToolUse for RawToolName=\"finish\" but discards overwrite and returns the child agent's original answer.",
		RelyingOn: []string{
			"plugins/frank-exchange-of-views/skills/research-protocol/scripts/debate.py",
		},
		Claude: asymFinishToolOverwriteClaude,
		Agy:    asymFinishToolOverwriteAgy,
	},
	{
		ID:              "post-tool-use-feedback",
		Claim:           "Claude Code delivers additive `PostToolUse` `hookSpecificOutput.additionalContext` alongside the tool output, whereas Antigravity `PostToolUse` `overwriteResult` destructively replaces the tool output in the step (requiring `pending_*.jsonl` -> `PreInvocation` for additive feedback and context).",
		ClaudeBehaviour: "Delivers hookSpecificOutput.additionalContext returned by PostToolUse directly into the model's context alongside stdout.",
		AgyBehaviour:    "`PostToolUse` `overwriteResult` lands in the transcript step in place of the command's real stdout (`REAL_TOOL_OUT_1` is absent), so additive hook feedback queues through `pending_*.jsonl` for the next `PreInvocation`.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"plugins/frank-exchange-of-views/tools/internal/hookcmd/post.go",
			"plugins/frank-exchange-of-views/hooks/README.md",
		},
		Claude: asymPostToolUseFeedbackClaude,
		Agy:    asymPostToolUseFeedbackAgy,
	},
	{
		ID:              "unknown-pretool-hook-stdout",
		Claim:           "Both Claude Code and Antigravity ignore unknown JSON fields on `PreToolUse` stdout and execute the command, while Antigravity enforces strict protojson on `PostToolUse` (`strict-protojson-posttool-hook`).",
		ClaudeBehaviour: "Ignores non-schema JSON {\"not_claude_schema\":\"...\"} from PreToolUse and executes the Bash command normally.",
		AgyBehaviour:    "Executes `run_command` cleanly when `PreToolUse` emits unknown `{\"systemMessage\":\"...\"}` without recording a hook unmarshal error in `transcript_full.jsonl`.",
		RelyingOn: []string{
			"plugins/prosthetic-conscience/tools/internal/pretooluse/main.go",
			"scripts/fetchbingen/fetch-bin.sh",
			"shared/hookcore/hookcore.go",
		},
		Claude: asymUnknownPreToolHookStdoutClaude,
		Agy:    asymUnknownPreToolHookStdoutAgy,
	},
	{
		ID:              "strict-protojson-posttool-hook",
		Claim:           "Antigravity's strict protojson unmarshaler rejects unknown fields such as {\"systemMessage\":\"...\"} on PostToolUse hooks too (recording \"failed to unmarshal result from hook\"), whereas Claude Code tolerates non-schema JSON on PostToolUse.",
		ClaudeBehaviour: "Tolerates non-schema JSON on PostToolUse stdout and finishes cleanly without hook unmarshal errors.",
		AgyBehaviour:    "Records \"failed to unmarshal result from hook\" when a PostToolUse hook emits {\"systemMessage\":\"...\"}.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"scripts/fetchbingen/fetch-bin.sh",
			"plans/dual-target-claude-antigravity.md",
		},
		Claude: asymStrictProtojsonPostToolHookClaude,
		Agy:    asymStrictProtojsonPostToolHookAgy,
	},
	{
		ID:              "session-end-hook-event",
		Claim:           "Claude Code fires SessionEnd when a headless -p session finishes; Antigravity does not support SessionEnd (never invokes it on exit).",
		ClaudeBehaviour: "Fires SessionEnd (with reason=\"other\" in headless -p mode) when the session exits.",
		AgyBehaviour:    "Does not invoke a SessionEnd entry declared in hooks.json when the session exits.",
		RelyingOn: []string{
			"scripts/validatejson/hooks.go",
			"plugins/prosthetic-conscience/hooks.json",
			"plugins/prosthetic-conscience/.claude-plugin/hooks.json",
		},
		Claude: asymSessionEndHookEventClaude,
		Agy:    asymSessionEndHookEventAgy,
	},
	{
		ID:              "root-plugin-manifest-discovery",
		Claim:           "Antigravity accepts a plugin with only a root plugin.json; Claude Code rejects a plugin directory lacking .claude-plugin/plugin.json.",
		ClaudeBehaviour: "`claude plugin validate` fails with \"No manifest found in directory. Expected .claude-plugin/marketplace.json or .claude-plugin/plugin.json\".",
		AgyBehaviour:    "`agy plugin validate --strict` passes on a plugin containing only root plugin.json.",
		RelyingOn: []string{
			"scripts/pluginparity/main.go",
			"plans/dual-target-claude-antigravity.md",
		},
		Claude: asymRootPluginManifestDiscoveryClaude,
		Agy:    asymRootPluginManifestDiscoveryAgy,
	},
	{
		ID:              "agent-frontmatter-scalar-tools",
		Claim:           "Claude Code parses a scalar comma-separated string for `tools:` in agent frontmatter at runtime; Antigravity fails YAML unmarshaling into `[]string` and skips the agent.",
		ClaudeBehaviour: "Spawns shared-body live subagents with neutral names/paths varying scalar CSV `tools:`: `tools: Bash, Write` executes both `Bash` and `Write` under one clean spawn, while comma-bearing control `tools: Read, WebFetch` completes cleanly with exact report `MISSING_TOOLS` and neither `Bash` nor `Write`.",
		AgyBehaviour:    "`agy plugin validate --strict` fails with \"cannot unmarshal !!str ... into []string\" and registers 0 agents.",
		RelyingOn: []string{
			"scripts/frontmatter/main.go",
			"scripts/pluginparity/harness_load_test.go",
		},
		Claude: asymAgentFrontmatterScalarToolsClaude,
		Agy:    asymAgentFrontmatterScalarToolsAgy,
	},
	{
		ID:              "agent-frontmatter-foreign-tool-names",
		Claim:           "Claude Code accepts foreign tool names in an agent's tools: frontmatter without failing execution; Antigravity passes both `agy plugin validate --strict` and `agy agents` on a Claude tool name (Read) but fails `agy -p --agent` executor construction with \"not found in registry\".",
		ClaudeBehaviour: "Executes an agent whose tools: lists Antigravity tool names (`view_file`, `run_command`) alongside `Bash` without failing agent construction.",
		AgyBehaviour:    "Both `agy plugin validate --strict` and `agy agents` accept an agent declaring `tools: [Read]`, but `agy -p --agent` fails with `tool \"Read\" not found in registry`.",
		RelyingOn: []string{
			"scripts/frontmatter/main.go",
			"scripts/agentgen/main.go",
			"scripts/pluginparity/harness_load_test.go",
		},
		Claude: asymAgentFrontmatterForeignToolNamesClaude,
		Agy:    asymAgentFrontmatterForeignToolNamesAgy,
	},
	{
		ID:              "skill-size-ceiling",
		Claim:           "Antigravity enforces a 24,000-byte body ceiling on SKILL.md (failing strict validation); Claude Code imposes no 24 KB limit on SKILL.md.",
		ClaudeBehaviour: "`claude plugin validate` accepts a 26,000-byte SKILL.md body with no size warning or error.",
		AgyBehaviour:    "`agy plugin validate --strict` warns \"only the first 24000 are loaded\" and exits non-zero.",
		RelyingOn: []string{
			"plans/dual-target-claude-antigravity.md",
			"plans/hide-non-user-facing-skills-slash-commands.md",
		},
		Claude: asymSkillSizeCeilingClaude,
		Agy:    asymSkillSizeCeilingAgy,
	},
	{
		ID:              "logged-out-session-start",
		Claim:           "Logged-out `claude -p` (empty isolated HOME with no credentials) still fires SessionStart hooks before exiting non-zero; logged-out `agy -p` blocks on interactive authentication and never fires SessionStart.",
		ClaudeBehaviour: "Fires SessionStart in an unauthenticated HOME before exiting non-zero.",
		AgyBehaviour:    "Prints an interactive OAuth authentication prompt, waits for login, and fires zero SessionStart hooks.",
		RelyingOn: []string{
			"scripts/installshape/contract_test.go",
			"scripts/installshape/env_test.go",
		},
		Claude: asymLoggedOutSessionStartClaude,
		Agy:    asymLoggedOutSessionStartAgy,
	},
	{
		ID:              "transcript-model-field",
		Claim:           "Both Claude Code (`message.model`) and Antigravity (`PLANNER_RESPONSE.model`) record served model IDs in their session transcripts (read by servedmodel.Observe), while `agy -p --output-format json` still omits any model field (unlike `claude -p --output-format json` modelUsage).",
		ClaudeBehaviour: "Records non-empty `message.model` on assistant turns in `~/.claude/projects/*/*.jsonl` and non-empty `modelUsage` in `claude -p --output-format json`.",
		AgyBehaviour:    "Records non-empty top-level `model` on `PLANNER_RESPONSE` lines in `transcript.jsonl`, while `agy -p --output-format json` still omits `model` and `modelUsage`.",
		RelyingOn: []string{
			"plugins/frank-exchange-of-views/tools/internal/servedmodel/servedmodel.go",
			"plugins/frank-exchange-of-views/tools/internal/cost/cost.go",
			"plans/cross-model-seats.md",
		},
		Claude: asymTranscriptModelFieldClaude,
		Agy:    asymTranscriptModelFieldAgy,
	},
	{
		ID:              "bash-oauth-token-stripping",
		Claim:           "Claude Code strips CLAUDE_CODE_OAUTH_TOKEN from a Bash tool's environment so lent subscription access tokens cannot leak into archived transcripts, and passes an ordinary inherited variable (FEOV_LENT_SUBSCRIPTION) through to it unchanged; Antigravity passes an inherited CLAUDE_CODE_OAUTH_TOKEN through to run_command.",
		ClaudeBehaviour: "A Bash tool invoked inside `claude -p` sees an unset/empty CLAUDE_CODE_OAUTH_TOKEN even when the parent process authenticated with it, and sees FEOV_LENT_SUBSCRIPTION with the value the parent process held.",
		AgyBehaviour:    "A run_command tool invoked inside `agy -p` inherits CLAUDE_CODE_OAUTH_TOKEN from the parent process environment.",
		RelyingOn: []string{
			"scripts/universe.sh",
			"plugins/frank-exchange-of-views/tools/internal/setup/billing.go",
		},
		Claude: asymBashOAuthTokenStrippingClaude,
		Agy:    asymBashOAuthTokenStrippingAgy,
	},
	{
		ID:              "thinking-summaries-persistence",
		Claim:           "Antigravity persists model reasoning (`thinking`) into transcript.jsonl natively with default settings; Claude Code defaults `showThinkingSummaries` to off and omits readable thinking summaries from transcripts unless explicitly enabled.",
		ClaudeBehaviour: "With default settings (no showThinkingSummaries), Claude Code persists no non-empty thinking text in the session transcript.",
		AgyBehaviour:    "With default settings, Antigravity persists a non-empty `thinking` field on PLANNER_RESPONSE records in transcript.jsonl.",
		RelyingOn: []string{
			"plugins/prosthetic-conscience/tools/internal/doctor/capture.go",
			"plugins/frank-exchange-of-views/tools/internal/seatturn/seatturn.go",
		},
		Claude: asymThinkingSummariesPersistenceClaude,
		Agy:    asymThinkingSummariesPersistenceAgy,
	},
	{
		ID:              "post-tool-delivery-cap",
		Claim:           "Claude Code delivers a 9,000-byte (DeliveryBudget) PostToolUse additionalContext inline but spills a 12,000-byte payload (>10,000 cap) to tool-results/*-additionalContext.txt with a <persisted-output> stub; Antigravity PreInvocation injectSteps systemMessage delivers a 12,000-byte payload intact into transcript_full.jsonl (PostToolUse cannot deliver text at all, covered by post-tool-use-feedback).",
		ClaudeBehaviour: "Delivers 9,000-byte PostToolUse additionalContext inline with zero spill file, and spills 12,000-byte additionalContext to tool-results/*-additionalContext.txt replacing inline text with <persisted-output>.",
		AgyBehaviour:    "Delivers a 12,000-byte PreInvocation injectSteps systemMessage intact with head, middle, and tail markers present on a single >=12,000-byte step in transcript_full.jsonl.",
		RelyingOn: []string{
			"plugins/frank-exchange-of-views/tools/internal/sittingwrite/delivery.go",
			"shared/hookcore/hookcore.go",
		},
		Claude: asymPostToolDeliveryCapClaude,
		Agy:    asymPostToolDeliveryCapAgy,
	},
	{
		ID:              "strict-protojson-postinvocation-hook",
		Claim:           "Antigravity's strict protojson unmarshaler rejects unknown fields such as {\"systemMessage\":\"...\"} on PostInvocation hooks (recording \"failed to unmarshal result from hook\"), whereas Claude Code tolerates {\"systemMessage\":\"...\"} on SubagentStop without error.",
		ClaudeBehaviour: "Executes SubagentStop hook emitting {\"systemMessage\":\"...\"} exactly once (stopCount==1) with clean JSON parse/validation in --debug-file.",
		AgyBehaviour:    "Logs post-invocation hook \"failed to unmarshal result from hook\" when PostInvocation emits {\"systemMessage\":\"...\"}.",
		RelyingOn: []string{
			"scripts/fetchbingen/fetch-bin.sh",
			"shared/hookcore/hookcore.go",
		},
		Claude: asymStrictProtojsonPostInvocationHookClaude,
		Agy:    asymStrictProtojsonPostInvocationHookAgy,
	},
	{
		ID:              "strict-protojson-stop-hook",
		Claim:           "Antigravity's strict protojson unmarshaler rejects unknown fields such as {\"systemMessage\":\"...\"} on Stop hooks (recording \"failed to unmarshal result from hook\"), whereas Claude Code accepts {\"systemMessage\":\"...\"} on Stop cleanly.",
		ClaudeBehaviour: "Executes Stop hook emitting {\"systemMessage\":\"...\"} cleanly without unmarshal failure.",
		AgyBehaviour:    "Logs stop hook \"failed to unmarshal result from hook\" when Stop emits {\"systemMessage\":\"...\"}.",
		RelyingOn: []string{
			"scripts/fetchbingen/fetch-bin.sh",
			"shared/hookcore/hookcore.go",
		},
		Claude: asymStrictProtojsonStopHookClaude,
		Agy:    asymStrictProtojsonStopHookAgy,
	},
	{
		ID:              "headless-workspace-paths",
		Claim:           "Both Claude Code (`cwd`) and headless `agy -p` (`workspacePaths`) populate the workspace path in hook stdin payloads across SessionStart and PreInvocation.",
		ClaudeBehaviour: "SessionStart stdin JSON carries `cwd` equal to the session working directory.",
		AgyBehaviour:    "Headless `agy -p` SessionStart and PreInvocation stdin JSON both carry a non-empty `workspacePaths` slice containing the session working directory.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"plans/dual-target-claude-antigravity.md",
			"plans/antigravity-hooks-empirical-proof.md",
		},
		Claude: asymHeadlessWorkspacePathsClaude,
		Agy:    asymHeadlessWorkspacePathsAgy,
	},
	{
		ID:              "pretool-deny-transcript-step",
		Claim:           "A PreToolUse deny is recorded in Claude Code's transcript as a `tool_result` block with `is_error: true` carrying the deny reason, whereas Antigravity records it as a `GENERIC` step with `status: \"ERROR\"` and the deny reason in `error`.",
		ClaudeBehaviour: "Blocks Bash execution and records a `tool_result` with `is_error: true` containing the PreToolUse deny reason.",
		AgyBehaviour:    "Blocks run_command execution and records a `GENERIC` step with `status: \"ERROR\"` whose `error` field carries the PreToolUse deny reason.",
		RelyingOn: []string{
			"shared/hookcore/live_system_install_test.go",
		},
		Claude: asymPreToolDenyTranscriptStepClaude,
		Agy:    asymPreToolDenyTranscriptStepAgy,
	},
	{
		ID:              "plugin-root-inheritance-precedence",
		Claim:           "Antigravity's `run_command` shell does not populate `PLUGIN_ROOT` on its own (requiring skill fallbacks) yet inherits an existing `PLUGIN_ROOT` from its parent process; a Claude Code session spawned under that shell sees both its own `CLAUDE_PLUGIN_ROOT` and the inherited `PLUGIN_ROOT`, so `pluginroot.Resolve` must prefer `CLAUDE_PLUGIN_ROOT` over `PLUGIN_ROOT`.",
		ClaudeBehaviour: "When parent env sets `PLUGIN_ROOT`, Claude SessionStart hooks receive both `CLAUDE_PLUGIN_ROOT` (the Claude plugin) and the inherited `PLUGIN_ROOT`.",
		AgyBehaviour:    "Antigravity `run_command` sees empty `PLUGIN_ROOT` when unset in parent, and inherits `PLUGIN_ROOT` verbatim when set in parent.",
		RelyingOn: []string{
			"shared/pluginroot/pluginroot.go",
			"plugins/frank-exchange-of-views/skills/research/SKILL.md",
		},
		Claude: asymPluginRootInheritancePrecedenceClaude,
		Agy:    asymPluginRootInheritancePrecedenceAgy,
	},
	{
		ID:              "workflow-resume-from-run-id",
		Claim:           "Claude Code's `Workflow` tool accepts `resumeFromRunId` and replays cached `agent()` steps without re-executing them; Antigravity's `run_workflow` tool rejects `ResumeFromRunId` at tool-schema validation and carries no `resumeFromRunId`/`resume_from_run_id` parameter.",
		ClaudeBehaviour: "Executes a native `Workflow` script with a cached `agent()` step that appends a tick, replays it via `resumeFromRunId` returning the cached result with 0 new ticks (1 total), and verifies an uncached control call without `resumeFromRunId` appends a second tick (2 total).",
		AgyBehaviour:    "Executes `run_workflow` cleanly, rejects `ResumeFromRunId` at runtime tool validation (`additional properties 'ResumeFromRunId' not allowed`), and its isolated builtin `run-workflow/SKILL.md` documents `ScriptPath`/`Args` with no case-insensitive `resumeFromRunId`/`resume_from_run_id` parameter.",
		RelyingOn: []string{
			"scripts/universe.sh",
		},
		Claude: asymWorkflowResumeFromRunIDClaude,
		Agy:    asymWorkflowResumeFromRunIDAgy,
	},
	{
		ID:              "post-compact-cannot-inject",
		Claim:           "On a real `/compact` followed by a post-compact turn, Claude Code's `PostCompact` hook fires but cannot inject `hookSpecificOutput.additionalContext` into model-visible context (while `SessionStart(source=compact)` does); Antigravity does not support `PostCompact` at all.",
		ClaudeBehaviour: "Real `/compact` followed by turn 3 fires both `SessionStart(source=compact)` and `PostCompact`; the session's transcript `hook_additional_context` carries `SessionStart`'s marker and omits `PostCompact`'s marker.",
		AgyBehaviour:    "`agy plugin validate --strict` rejects `PostCompact` with `unknown event \"PostCompact\"`, and runtime still loads the plugin and fires `SessionStart` cleanly without crashing.",
		RelyingOn: []string{
			"plugins/prosthetic-conscience/tools/internal/postcompactobserve/main.go",
			"plugins/prosthetic-conscience/requirements.json",
			"plugins/prosthetic-conscience/README.md",
			"plugins/gray-area/tools/cmd/gray-area-capture/ledger.go",
		},
		Claude: asymPostCompactCannotInjectClaude,
		Agy:    asymPostCompactCannotInjectAgy,
	},
	{
		ID:              "tool-search-lazy-loading",
		Claim:           "Claude Code registers `ToolSearch` in its session tool set for deferred tool loading; Antigravity loads tools directly without `ToolSearch` and fails `agy -p --agent` with `not found in registry` when an agent declares `ToolSearch`.",
		ClaudeBehaviour: "Lists `ToolSearch` in the `tools` array of `claude -p --output-format stream-json --verbose` `system/init`.",
		AgyBehaviour:    "Runs an agent with native `tools: [read_file]` cleanly, but fails `agy -p --agent` with `not found in registry` when an agent declares `tools: [ToolSearch]`.",
		RelyingOn: []string{
			"scripts/agentgen/main.go",
		},
		Claude: asymToolSearchLazyLoadingClaude,
		Agy:    asymToolSearchLazyLoadingAgy,
	},
	{
		ID:              "hooks-json-unknown-keys",
		Claim:           "In hooks manifests carrying top-level `_comment` and `description`, Claude Code passes `claude plugin validate`, runs the hooks, accepts `description`, and emits a runtime debug warning ignoring `_comment`; Antigravity rejects both `_comment` and `description` in root `hooks.json` with `failed to parse hooks` and loads zero hooks from that file.",
		ClaudeBehaviour: "Passes `claude plugin validate`, runs `SessionStart`, logs `unknown key \"_comment\" ignored` in `--debug-file`, and accepts `description` without warning.",
		AgyBehaviour:    "Logs `failed to parse hooks` in `cli.log` and fires zero hooks for both `_comment` and `description` top-level string keys in root `hooks.json` (while a clean sibling plugin fires `SessionStart`).",
		RelyingOn: []string{
			"scripts/validatejson/main.go",
			"scripts/validatejson/hooks.go",
			"shared/hookcore/live_shipped_plugins_test.go",
		},
		Claude: asymHooksJSONUnknownKeysClaude,
		Agy:    asymHooksJSONUnknownKeysAgy,
	},
	{
		ID:              "agy-oauth-refresh-threshold",
		Claim:           "Antigravity enforces a 5-minute OAuth refresh threshold (`shared/testhome.AgyRefreshThreshold`): a refresh-stripped staged token succeeds at 315s (>5m) remaining but hangs prompting for OAuth login at 240s (<5m); Claude Code accepts a lent `CLAUDE_CODE_OAUTH_TOKEN` via environment with no credentials file on disk.",
		ClaudeBehaviour: "Runs `claude -p` cleanly with `CLAUDE_CODE_OAUTH_TOKEN` in env and no `~/.claude/.credentials.json` file on disk.",
		AgyBehaviour:    "Succeeds with a refresh-stripped staged token at 315s remaining, and prompts `Authentication required` at 240s remaining.",
		RelyingOn: []string{
			"shared/testhome/liveauth.go",
		},
		Claude: asymAgyOAuthRefreshThresholdClaude,
		Agy:    asymAgyOAuthRefreshThresholdAgy,
	},
	{
		ID:              "hook-process-cwd",
		Claim:           "Claude Code spawns hook processes with working directory equal to the session workspace (matching payload cwd); Antigravity spawns plugin hook processes with working directory equal to the installed plugin directory (disagreeing with payload cwd), so relative `./bin/...` paths resolve without a root env var while hooks must resolve projectDir from env/payload rather than os.Getwd().",
		ClaudeBehaviour: "Hook os.Getwd() equals both the session workspace and payload cwd.",
		AgyBehaviour:    "Hook os.Getwd() equals the installed plugin directory under ~/.gemini/config/plugins/<name> and differs from payload cwd, while relative ./bin/... invocation succeeds.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"plugins/prosthetic-conscience/tools/internal/hookenv/hookenv.go",
			"plugins/prosthetic-conscience/hooks.json",
		},
		Claude: asymHookProcessCWDClaude,
		Agy:    asymHookProcessCWDAgy,
	},
	{
		ID:              "posttool-feedback-and-turn-termination",
		Claim:           "Claude Code PostToolUse delivers synchronous blocking feedback on exit 2 stderr and can immediately halt the turn via `continue: false` + `stopReason` on exit 0; Antigravity PostToolUse ignores stop termination and queues feedback in PluginDataDir for next-PreInvocation `injectSteps`, while only PreInvocation `terminationBehavior: \"terminate\"` halts the turn.",
		ClaudeBehaviour: "PostToolUse exit 2 stderr reaches the model immediately; PostToolUse `continue: false` + `stopReason` on exit 0 stops the turn before subsequent tool calls and is validated cleanly.",
		AgyBehaviour:    "PostToolUse queues Feedback to the next PreInvocation `ephemeralMessage` and ignores TerminateTurn (subsequent tool call runs); PreInvocation `terminationBehavior: \"terminate\"` halts the turn before any tool call runs.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
		},
		Claude: asymPostToolFeedbackAndTurnTerminationClaude,
		Agy:    asymPostToolFeedbackAndTurnTerminationAgy,
	},
	{
		ID:              "hook-stderr-at-exit0-visibility",
		Claim:           "On both harnesses, a hook writing to stderr and exiting 0 keeps that stderr out of model-visible prompt/context (reaching debug logs and raw hook_success audit metadata on Claude, never hook_additional_context or model reply).",
		ClaudeBehaviour: "SessionStart stderr at exit 0 appears in --debug-file and raw hook_success audit metadata, never enters hook_additional_context or model reply, while AdditionalContext on the same hook reaches hook_additional_context and model reply.",
		AgyBehaviour:    "SessionStart stderr at exit 0 never enters transcript or model reply, while PreInvocation AdditionalContext on the same session reaches transcript SYSTEM_SDK injection and model reply.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"plugins/prosthetic-conscience/tools/internal/hookenv/hookenv.go",
			"plugins/prosthetic-conscience/tools/internal/strikecounter/main.go",
		},
		Claude: asymHookStderrAtExit0VisibilityClaude,
		Agy:    asymHookStderrAtExit0VisibilityAgy,
	},
	{
		ID:              "posttoolusefailure-additional-context-delivery",
		Claim:           "Claude Code fires `PostToolUseFailure` on failed Bash calls and delivers its `additionalContext` synchronously in the same turn; Antigravity rejects `PostToolUseFailure` in `hooks.json`, fires `PostToolUse` with a non-zero exit in `result` (`hookcore.Read` promotes `ToolError`), and queues additive `AdditionalContext` through `pending_*.jsonl` for the next `PreInvocation`.",
		ClaudeBehaviour: "PostToolUseFailure fires on failing Bash and synchronously delivers `additionalContext` in `hook_additional_context` attachments during that turn.",
		AgyBehaviour:    "`validatejson` rejects `PostToolUseFailure`; failing `run_command` fires `PostToolUse` with `result` promoted into `ToolError` and queues `AdditionalContext` into `ephemeralMessage` on the next `PreInvocation`.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"plugins/prosthetic-conscience/tools/internal/posttooluse/main.go",
			"plugins/prosthetic-conscience/tools/internal/strikecounter/main.go",
		},
		Claude: asymPostToolUseFailureAdditionalContextDeliveryClaude,
		Agy:    asymPostToolUseFailureAdditionalContextDeliveryAgy,
	},
	{
		ID:              "background-run-command-no-exit-code",
		Claim:           "Claude Code routes a backgrounded `Bash` launch to `PostToolUse` (distinct from `PostToolUseFailure` on non-zero foreground exits); Antigravity records `Tool is running as a background task` in `transcript_full.jsonl` with no exit code, fires no `PostToolUse` at background launch (canceling a surviving daemon task at `-p` exit via `PostToolUse` with `error: \"context canceled\"`, normalized to `IsInterrupt: true`, and no exit code), and fires `PostToolUse` on foreground `run_command` exits (exit 0 leaves `ToolError` empty; non-zero promotes `Exit code N` with `IsInterrupt: false`).",
		ClaudeBehaviour: "Backgrounded `Bash` (`run_in_background: true`) fires `PostToolUse` with result metadata, while foreground `exit 7` fires `PostToolUseFailure` with `Exit code 7`.",
		AgyBehaviour:    "Backgrounded `run_command` records `Tool is running as a background task` in `transcript_full.jsonl` and fires no `PostToolUse` before synchronous `echo BG_DONE_CTRL` (`PostToolUse` with empty `ToolError`); `-p` teardown cancels the surviving daemon task via `PostToolUse` with `error: \"context canceled\"` (`IsInterrupt: true`) and no exit code, while foreground `exit 7` fires `PostToolUse` whose `ToolError` contains `Exit code 7` (`IsInterrupt: false`).",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"plugins/frank-exchange-of-views/tools/internal/hookcmd/post.go",
			"plugins/frank-exchange-of-views/tools/internal/hookcmd/postfailure.go",
			"plugins/prosthetic-conscience/tools/internal/posttooluse/main.go",
		},
		Claude: asymBackgroundRunCommandNoExitCodeClaude,
		Agy:    asymBackgroundRunCommandNoExitCodeAgy,
	},
	{
		ID:              "precompact-steer-plain-text-vs-unsupported",
		Claim:           "Claude Code supports `PreCompact` hooks and consumes plain-text stdout to steer compaction; Antigravity rejects `PreCompact` in `validatejson` and never fires a `PreCompact` hook.",
		ClaudeBehaviour: "`/compact` fires `PreCompact`, accepts plain-text `PreCompactSteer` stdout without schema errors, and fires `PostCompact`.",
		AgyBehaviour:    "`validatejson` rejects `PreCompact` in Antigravity `hooks.json`, and registering `PreCompact` in a live plugin fires `SessionStart` cleanly while firing zero `PreCompact` events.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"scripts/validatejson/hooks.go",
			"plugins/prosthetic-conscience/tools/internal/checkpointseal/main.go",
		},
		Claude: asymPreCompactSteerPlainTextClaude,
		Agy:    asymPreCompactSteerUnsupportedAgy,
	},
	{
		ID:              "stop-hook-continue-and-active-flag",
		Claim:           "Claude Code `Stop` continues turns via `{\"decision\":\"block\",\"reason\":...}` (setting `stop_hook_active: true` on the next `Stop`, whereas `hookSpecificOutput` is not `Stop` schema); Antigravity `Stop` continues turns via `{\"decision\":\"continue\",\"reason\":...}` and increments `executionNum` (`> 0`, so `req.StopHookActive == true` even when `continuationActive` remains `false`).",
		ClaudeBehaviour: "Returning `{\"decision\":\"block\"}` on first `Stop` forces a second turn where `Stop` sees `stop_hook_active: true` and schema-validates cleanly, breaking recursion cleanly on retry.",
		AgyBehaviour:    "Returning `{\"decision\":\"continue\"}` on first `Stop` (via `hookcore` `AdditionalContext`) forces continuation where retry `Stop` carries `executionNum: 1` (`StopHookActive == true`) and exits cleanly.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"plugins/prosthetic-conscience/tools/internal/stopnudge/main.go",
		},
		Claude: asymStopHookContinueAndActiveFlagClaude,
		Agy:    asymStopHookContinueAndActiveFlagAgy,
	},
	{
		ID:              "subagent-lifecycle-routing-and-start-injection",
		Claim:           "Claude Code routes subagent dispatch/completion through distinct `SubagentStart` and silent `SubagentStop` hooks where `SubagentStart` injects context only into the child transcript; Antigravity rejects `SubagentStart`/`SubagentStop` and routes `invoke_subagent` children through `SessionStart`/`PreInvocation`/`Stop` under a separate child `conversationId` (with empty `lastUserInput` and neither `parentConversationId` nor `agentName` on agy 1.5.18).",
		ClaudeBehaviour: "`SubagentStart` carries distinct `agent_id` + `agent_type` (with `session_id != agent_id`) and injects `additionalContext` into child transcript attachments only; `SubagentStop` carries matching `agent_id` + `agent_transcript_path` and exits silently.",
		AgyBehaviour:    "`validatejson` rejects `SubagentStart`/`SubagentStop`; `invoke_subagent` child runs fire `SessionStart`, `PreInvocation`, and `Stop` under a separate `conversationId` (`SessionID != parentSessionID`, `lastUserInput == \"\"`, `AgentID == \"\"`) with child-isolated `SYSTEM_SDK` PreInvocation injection.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"scripts/validatejson/hooks.go",
			"plugins/frank-exchange-of-views/tools/cmd/feov-subagentstart/main.go",
			"plugins/frank-exchange-of-views/tools/cmd/feov-subagentstop/main.go",
			"plugins/frank-exchange-of-views/tools/internal/sittingwrite/worklist.go",
		},
		Claude: asymSubagentLifecycleRoutingAndStartInjectionClaude,
		Agy:    asymSubagentLifecycleRoutingAndStartInjectionAgy,
	},
	{
		ID:              "subagent-resume-and-continuation-hooks",
		Claim:           "Claude Code subagents share their parent's `sessionId` and refuse direct `claude -p --resume <agentId>` on the CLI (nor do resumed Agent calls re-fire `SubagentStart`); Antigravity subagents have their own top-level `conversationId`, so `agy -p --conversation <childConvId>` resumes them directly and fires continuation hooks.",
		ClaudeBehaviour: "`claude -p --resume <agentId>` fails non-zero (not a resumable top-level session ID), whereas `--resume <parentSessionId>` succeeds and fires `SessionStart(resume)`.",
		AgyBehaviour:    "`agy -p --conversation <childConvId>` succeeds directly, echoes resumed output, and fires continuation hooks (`PreInvocation`) with `SessionID == childConvId`.",
		RelyingOn: []string{
			"plugins/gray-area/skills/elicitation-testing/SKILL.md",
			"plugins/frank-exchange-of-views/tools/internal/sittingwrite/worklist.go",
		},
		Claude: asymSubagentResumeAndContinuationHooksClaude,
		Agy:    asymSubagentResumeAndContinuationHooksAgy,
	},
	{
		ID:              "sessionstart-transcript-path",
		Claim:           "On fresh startup `SessionStart`, Claude Code passes a non-empty `transcript_path` that does not yet contain completed turns (absent/empty at hook time, non-empty after exit and on `--resume` `SessionStart`); Antigravity passes non-empty `transcriptPath` on startup `SessionStart` and on `--conversation` resume delivers the grown `transcriptPath` via `PreInvocation` (firing no second `SessionStart`).",
		ClaudeBehaviour: "Startup `SessionStart` passes `transcript_path` absent/empty at hook time and non-empty after exit; `--resume` `SessionStart` sees the same path existing and non-empty on disk.",
		AgyBehaviour:    "Startup `SessionStart` passes non-empty `transcriptPath`; `--conversation` resume fires `PreInvocation` (and no `SessionStart`) with the same `transcriptPath` existing and grown on disk.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"plugins/prosthetic-conscience/tools/internal/checkpointrestore/main.go",
		},
		Claude: asymSessionStartTranscriptPathClaude,
		Agy:    asymSessionStartTranscriptPathAgy,
	},
	{
		ID:              "permission-mode-headless-tool-approval",
		Claim:           "Headless `claude -p --permission-mode dontAsk` refuses ungranted `Bash` calls unless explicitly granted via `--allowedTools` (or bypass); Antigravity rejects `--permission-mode` and `--allowedTools` CLI flags and governs headless `run_command` approval via settings/`--dangerously-skip-permissions`/`--mode`.",
		ClaudeBehaviour: "`claude -p --permission-mode dontAsk` refuses `Bash` without `--allowedTools Bash`, while `--permission-mode dontAsk --allowedTools Bash` executes it cleanly.",
		AgyBehaviour:    "`agy` rejects unknown flags `--permission-mode` and `--allowedTools`, while headless `run_command` executes with configured approval (`toolPermission: always-proceed`) without any tool allowlist flag.",
		RelyingOn: []string{
			"plugins/frank-exchange-of-views/tools/internal/seatprobe/grant.go",
			"plugins/frank-exchange-of-views/tools/devcmd/seatprobe/main.go",
		},
		Claude: asymPermissionModeHeadlessToolApprovalClaude,
		Agy:    asymPermissionModeHeadlessToolApprovalAgy,
	},
	{
		ID:              "peer-inbox-socket-vs-mailbox-delivery",
		Claim:           "Claude Code routes cross-session peer messages live over a session-advertised `messagingSocketPath` UNIX socket in `~/.claude/sessions/<pid>.json`; Antigravity delivers cross-session mail offline through `<brain>/<id>/.system_generated/messages/<msg>.json` + `undelivered/<msg>` markers read at the start of the conversation's next turn without a daemon token.",
		ClaudeBehaviour: "While running, `claude -p` advertises `messagingSocketPath` in `~/.claude/sessions/<pid>.json`, accepts NDJSON user messages over that UNIX socket between tool calls into the session transcript, and cleans up the session file on exit.",
		AgyBehaviour:    "Writing a mailbox JSON file + `undelivered/` marker while idle (no daemon token) delivers the queued message at the start of the next `agy --conversation <id>` turn and clears `undelivered/<msg>`.",
		RelyingOn: []string{
			"plugins/gray-area/tools/internal/peer/claude.go",
			"plugins/gray-area/tools/internal/peer/agy.go",
			"plugins/gray-area/tools/internal/ledger/sqlite.go",
			"plugins/gray-area/tools/internal/telecli/send.go",
			"plugins/gray-area/tools/internal/telecli/inbox.go",
		},
		Claude: asymPeerInboxSocketDeliveryClaude,
		Agy:    asymPeerMailboxDeliveryAgy,
	},
	{
		ID:              "marketplace-file-url-refusal",
		Claim:           "`claude plugin marketplace add file://…` is refused while local directory paths succeed; Antigravity has no `plugin marketplace` subcommand and refuses `file://…` in `agy plugin install` while local directory paths succeed.",
		ClaudeBehaviour: "`claude plugin marketplace add file://<dir>` exits non-zero refusing `file://` URLs, while `claude plugin marketplace add <dir>` exits 0 and appears in `marketplace list`.",
		AgyBehaviour:    "`agy plugin marketplace` and `agy plugin install file://<dir>` exit non-zero, while `agy plugin install <dir>` exits 0 and appears in `agy plugin list --json`.",
		RelyingOn: []string{
			"scripts/installshape/contract_test.go",
		},
		Claude: asymMarketplaceFileURLRefusalClaude,
		Agy:    asymMarketplaceFileURLRefusalAgy,
	},
	{
		ID:              "plugin-bin-on-path",
		Claim:           "Both harnesses put an installed plugin's `bin/` on the agent shell's PATH, and only `bin/`: an executable in the same plugin's `scripts/` or `libexec/` does not resolve by bare name on either. A binary moved out of `bin/` is reachable only by path.",
		ClaudeBehaviour: "Claude's Bash tool resolves `bin/probe-a` to `<plugin root>/bin/probe-a`; `scripts/probe-b` and `libexec/probe-c` do not resolve (plugin installed from a local directory marketplace, which Claude runs in place).",
		AgyBehaviour:    "agy's run_command resolves `bin/probe-a` to `~/.gemini/config/plugins/<p>/bin/probe-a` (that `bin` is a PATH entry); `scripts/probe-b` and `libexec/probe-c` do not resolve (plugin installed with `agy plugin install`).",
		RelyingOn: []string{
			"plugins/frank-exchange-of-views/skills/research/SKILL.md",
			"plugins/gray-area/skills/telepathy/SKILL.md",
			"scripts/fetchbingen/fetch-bin.sh",
		},
		Claude: asymPluginBinOnPathClaude,
		Agy:    asymPluginBinOnPathAgy,
	},
	{
		ID:              "skill-body-root-substitution",
		Claim:           "Claude Code substitutes `${CLAUDE_PLUGIN_ROOT}`, `${CLAUDE_PLUGIN_DATA}` and `${CLAUDE_SKILL_DIR}` into a plugin skill's body when it loads the skill; Antigravity substitutes no root token (`${CLAUDE_PLUGIN_ROOT}`, `${PLUGIN_ROOT}`, `${PLUGIN_DATA}`, `${extensionPath}` and the rest reach the model literally), and its model opens the skill by the SKILL.md install path through a tool call, so a `${CLAUDE_PLUGIN_ROOT}/…` command expands to `/…` in the agy shell and fails.",
		ClaudeBehaviour: "A skill loaded by its slash command delivers `${CLAUDE_PLUGIN_ROOT}` as the plugin root, `${CLAUDE_PLUGIN_DATA}` as `~/.claude/plugins/data/<plugin>-<marketplace>` and `${CLAUDE_SKILL_DIR}` as `<root>/skills/<skill>`; `${PLUGIN_ROOT}`, `${PLUGIN_DATA}` and `${extensionPath}` stay literal; `\"${CLAUDE_PLUGIN_ROOT}/scripts/probe.sh\"` runs the plugin's script.",
		AgyBehaviour:    "Every probed token reaches the model literally; the model reads `~/.gemini/config/plugins/<p>/skills/<skill>/SKILL.md` through a tool call, and `\"${CLAUDE_PLUGIN_ROOT}/scripts/probe.sh\"` does not run.",
		RelyingOn: []string{
			"plugins/frank-exchange-of-views/skills/research/SKILL.md",
			"plugins/gray-area/skills/audit-checkpoint/SKILL.md",
			"plugins/prosthetic-conscience/skills/doctor/SKILL.md",
		},
		Claude: asymSkillBodyRootSubstitutionClaude,
		Agy:    asymSkillBodyRootSubstitutionAgy,
	},
	{
		ID:              "agent-body-root-substitution",
		Claim:           "Claude Code substitutes `${CLAUDE_PLUGIN_ROOT}` and `${CLAUDE_PLUGIN_DATA}` into a plugin agent's body (not `${CLAUDE_SKILL_DIR}`), and all three into a skill preloaded through the agent's `skills:`; Antigravity substitutes no root token in an agent body run by `agy -p --agent`, nor in a skill its `skills:` names.",
		ClaudeBehaviour: "A subagent spawned through the Agent tool runs its body's `\"${CLAUDE_PLUGIN_ROOT}/scripts/probe.sh\"` and its preloaded skill's, both from the plugin root; the body delivers `${CLAUDE_SKILL_DIR}` literally, the preloaded skill as `<root>/skills/<skill>`.",
		AgyBehaviour:    "`agy -p --agent` delivers every probed token in the agent body literally and the `${CLAUDE_PLUGIN_ROOT}` script does not run; when the agent runs the commands of the skill its `skills:` names, those tokens are literal too. Observed in both live runs, not asserted: the agent reads that skill by `cat`-ing its SKILL.md install path, so `skills:` hands the model a path rather than the body.",
		RelyingOn: []string{
			"scripts/agentgen/main.go",
			"plugins/frank-exchange-of-views/agents",
		},
		Claude: asymAgentBodyRootSubstitutionClaude,
		Agy:    asymAgentBodyRootSubstitutionAgy,
	},
	{
		ID:              "hook-model-and-context-window",
		Claim:           "Claude Code includes `model` and `context_window.context_window_size` on `PreToolUse`, `PostToolUse`, and `Stop` hook payloads (`hookcore.Read` extracts both); Antigravity omits both fields on `PreToolUse`, `PostToolUse`, and `Stop`.",
		ClaudeBehaviour: "Populates non-empty `model` and positive `context_window.context_window_size` on `PreToolUse`, `PostToolUse`, and `Stop` stdin JSON payloads.",
		AgyBehaviour:    "Omits both `model` and `context_window` from `PreToolUse`, `PostToolUse`, and `Stop` stdin JSON payloads.",
		RelyingOn: []string{
			"shared/hookcore/hookcore.go",
			"plugins/prosthetic-conscience/tools/internal/stopnudge/main.go",
		},
		Claude: asymHookModelAndContextWindowClaude,
		Agy:    asymHookModelAndContextWindowAgy,
	},
	{
		ID:              "instruction-files-above-project",
		Claim:           "Each harness hands a session the instruction files of its own kind from the project and from directories above it, and none of the other's: Claude Code hands `CLAUDE.md`, `CLAUDE.local.md`, `.claude/CLAUDE.md` and every `.md` under `.claude/rules/` from every directory above the project, and nothing of the home directory's own `.claude/` when `CLAUDE_CONFIG_DIR` names another directory; Antigravity hands `AGENTS.md`, `GEMINI.md` and an always-on `.agents/rules/*.md` from the project and from each directory up to the root of the repository the project is in, and from no directory above a project that is in no repository.",
		ClaudeBehaviour: "With `HOME` holding the user's own `.claude/CLAUDE.md` and `.claude/rules/`, `CLAUDE_CONFIG_DIR` naming another directory and the project three directories below `HOME`, the transcript's `instructions` attachment names `CLAUDE.md`, `CLAUDE.local.md`, `.claude/CLAUDE.md`, `.claude/rules/rule.md` and `.claude/rules/topic/rule.md` of the project and of each directory above it, and `CLAUDE.md` and `CLAUDE.local.md` of `HOME`; it names neither file of `HOME`'s own `.claude/`, and no `AGENTS.md`, `GEMINI.md` or `.agents/rules/` file of any directory.",
		AgyBehaviour:    "The conversation database names `AGENTS.md`, `GEMINI.md` and `.agents/rules/rule.md` (frontmatter `trigger: always_on`) of the project alone when no repository is around it, and of the project and each directory up to the repository root, and none above that root, when one is two directories above; in both it names no `.agents/rules/plain.md` (no frontmatter), no `.agents/rules/topic/rule.md` and none of Claude Code's files, and the model names no word of a file the database does not name.",
		RelyingOn: []string{
			"scripts/universe.sh",
			"docs/local-development.md",
		},
		Claude: asymInstructionFilesAboveProjectClaude,
		Agy:    asymInstructionFilesAboveProjectAgy,
	},
}

func halfSkipError(label string, skipped bool) error {
	if !skipped {
		return nil
	}
	return fmt.Errorf("%s called t.Skip; paired asymmetry halves must FAIL rather than skip", label)
}

func runAsymmetryHalf(t *testing.T, label string, fn func(*testing.T)) {
	t.Helper()
	var skipped bool
	t.Run(label, func(sub *testing.T) {
		sub.Cleanup(func() { skipped = sub.Skipped() })
		fn(sub)
	})
	if err := halfSkipError(label, skipped); err != nil {
		t.Error(err)
	}
}

func logLiveAsymmetryProvenance(t *testing.T) {
	t.Helper()
	headStr := "unknown"
	if headOut, err := exec.Command("git", "rev-parse", "HEAD").Output(); err == nil {
		headStr = strings.TrimSpace(string(headOut))
	}
	treeCleanStr := "unknown"
	if dirtyOut, err := exec.Command("git", "status", "--porcelain").Output(); err == nil {
		if strings.TrimSpace(string(dirtyOut)) == "" {
			treeCleanStr = "true"
		} else {
			treeCleanStr = "false"
		}
	}
	claudeOut, _ := exec.Command(requireClaudeBin(t), "--version").CombinedOutput()
	agyOut, _ := exec.Command(requireAgyBin(t), "--version").CombinedOutput()
	t.Logf("provenance: git_head=%s tree_clean=%s claude=%q agy=%q rows=%d",
		headStr,
		treeCleanStr,
		strings.TrimSpace(string(claudeOut)),
		strings.TrimSpace(string(agyOut)),
		len(harnessAsymmetries))
}

// TestLiveAsymmetries is the single entry point executing every paired row in harnessAsymmetries
// against the real Claude Code and Antigravity CLIs under HOOKCORE_LIVE=1.
func TestLiveAsymmetries(t *testing.T) {
	requireLiveAsymmetry(t)
	logLiveAsymmetryProvenance(t)
	for _, row := range harnessAsymmetries {
		t.Run(row.ID, func(t *testing.T) {
			runAsymmetryHalf(t, "Claude", row.Claude)
			runAsymmetryHalf(t, "Antigravity", row.Agy)
		})
	}
}

var reAsymmetryRowID = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

func funcShortName(fn func(*testing.T)) string {
	if fn == nil {
		return ""
	}
	full := runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
	if i := strings.LastIndex(full, "."); i >= 0 {
		return full[i+1:]
	}
	return full
}

func validateAsymmetryTable(rows []asymmetryRow, repoRoot string) []string {
	var problems []string
	if len(rows) == 0 {
		return []string{"harnessAsymmetries table is empty"}
	}
	seenIDs := map[string]bool{}
	seenFuncs := map[uintptr]string{}
	for i, r := range rows {
		label := r.ID
		if label == "" {
			label = fmt.Sprintf("row[%d]", i)
		}
		if !reAsymmetryRowID.MatchString(r.ID) {
			problems = append(problems, fmt.Sprintf("%s: id %q must be kebab-case", label, r.ID))
		}
		if seenIDs[r.ID] {
			problems = append(problems, fmt.Sprintf("%s: duplicate id", label))
		}
		seenIDs[r.ID] = true
		if strings.TrimSpace(r.Claim) == "" {
			problems = append(problems, fmt.Sprintf("%s: empty Claim", label))
		}
		if strings.TrimSpace(r.ClaudeBehaviour) == "" {
			problems = append(problems, fmt.Sprintf("%s: empty ClaudeBehaviour", label))
		}
		if strings.TrimSpace(r.AgyBehaviour) == "" {
			problems = append(problems, fmt.Sprintf("%s: empty AgyBehaviour", label))
		}
		if len(r.RelyingOn) == 0 {
			problems = append(problems, fmt.Sprintf("%s: RelyingOn must list at least one repo path", label))
		}
		for _, rel := range r.RelyingOn {
			if strings.TrimSpace(rel) == "" || filepath.IsAbs(rel) {
				problems = append(problems, fmt.Sprintf("%s: invalid RelyingOn path %q", label, rel))
				continue
			}
			if _, err := os.Stat(filepath.Join(repoRoot, filepath.FromSlash(rel))); err != nil {
				problems = append(problems, fmt.Sprintf("%s: RelyingOn path %q does not exist: %v", label, rel, err))
			}
		}
		if r.Claude == nil {
			problems = append(problems, fmt.Sprintf("%s: Claude func is nil", label))
		}
		if r.Agy == nil {
			problems = append(problems, fmt.Sprintf("%s: Agy func is nil", label))
		}
		if r.Claude != nil && r.Agy != nil {
			cPtr := reflect.ValueOf(r.Claude).Pointer()
			aPtr := reflect.ValueOf(r.Agy).Pointer()
			if cPtr == aPtr {
				problems = append(problems, fmt.Sprintf("%s: Claude and Agy point to the same function", label))
			}
			if prev, dup := seenFuncs[cPtr]; dup {
				problems = append(problems, fmt.Sprintf("%s: Claude func shared with %s", label, prev))
			} else {
				seenFuncs[cPtr] = label + "/Claude"
			}
			if prev, dup := seenFuncs[aPtr]; dup {
				problems = append(problems, fmt.Sprintf("%s: Agy func shared with %s", label, prev))
			} else {
				seenFuncs[aPtr] = label + "/Agy"
			}
			if name := funcShortName(r.Claude); !strings.HasSuffix(name, "Claude") {
				problems = append(problems, fmt.Sprintf("%s: Claude func %q must end with Claude (guards against Claude/Agy swap)", label, name))
			}
			if name := funcShortName(r.Agy); !strings.HasSuffix(name, "Agy") {
				problems = append(problems, fmt.Sprintf("%s: Agy func %q must end with Agy (guards against Claude/Agy swap)", label, name))
			}
		}
	}
	return problems
}

// findStrayAsymmetryTests is an advisory static scan over the `shared/` module catching
// `TestLiveAsymmetry*` functions that bypass the `harnessAsymmetries` table.
func findStrayAsymmetryTests(rootDir string) ([]string, error) {
	fset := token.NewFileSet()
	var stray []string
	err := filepath.WalkDir(rootDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if d.Name() == ".git" || d.Name() == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		f, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(rootDir, path)
		for _, decl := range f.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv != nil {
				continue
			}
			if strings.HasPrefix(fn.Name.Name, "TestLiveAsymmetry") && fn.Name.Name != "TestLiveAsymmetries" {
				stray = append(stray, fmt.Sprintf("%s: stray top-level test %s bypasses harnessAsymmetries table", filepath.ToSlash(rel), fn.Name.Name))
			}
		}
		return nil
	})
	return stray, err
}

// TestAsymmetryTableIntegrity runs in normal CI (without HOOKCORE_LIVE=1) and enforces that every
// row in harnessAsymmetries is complete, distinct, points at real relying_on paths, uses unique
// correctly-sided Claude/Agy funcs, and that no unregistered TestLiveAsymmetry* function bypasses
// the table anywhere under shared/.
func TestAsymmetryTableIntegrity(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}
	for _, p := range validateAsymmetryTable(harnessAsymmetries, repoRoot) {
		t.Error(p)
	}
	stray, err := findStrayAsymmetryTests(filepath.Join(repoRoot, "shared"))
	if err != nil {
		t.Fatalf("scan stray asymmetry tests: %v", err)
	}
	for _, s := range stray {
		t.Error(s)
	}
}

// TestAsymmetryGateDefaultOff pins both M4a (TestLiveAsymmetries calls requireLiveAsymmetry) and
// M4b (requireLiveAsymmetry skips when HOOKCORE_LIVE is unset) without invoking claude or agy.
func TestAsymmetryGateDefaultOff(t *testing.T) {
	t.Setenv("HOOKCORE_LIVE", "")
	if liveAsymmetryEnabled() {
		t.Fatal("liveAsymmetryEnabled() returned true with HOOKCORE_LIVE unset")
	}
	var directSkipped bool
	t.Run("requireLiveAsymmetry skips when unset", func(sub *testing.T) {
		sub.Cleanup(func() { directSkipped = sub.Skipped() })
		requireLiveAsymmetry(sub)
		sub.Fatal("requireLiveAsymmetry did not skip with HOOKCORE_LIVE unset")
	})
	if !directSkipped {
		t.Fatal("expected requireLiveAsymmetry to skip when HOOKCORE_LIVE is unset")
	}
	var runnerSkipped bool
	t.Run("TestLiveAsymmetries skips when unset (M4a)", func(sub *testing.T) {
		sub.Setenv("PATH", "")
		sub.Cleanup(func() { runnerSkipped = sub.Skipped() })
		TestLiveAsymmetries(sub)
	})
	if !runnerSkipped {
		t.Fatal("expected TestLiveAsymmetries to skip when HOOKCORE_LIVE is unset (gate call removed?)")
	}
	t.Setenv("HOOKCORE_LIVE", "1")
	if !liveAsymmetryEnabled() {
		t.Fatal("liveAsymmetryEnabled() returned false with HOOKCORE_LIVE=1")
	}
}

// TestRunAsymmetryHalfFailsOnSkip pins M11 end to end: exercises the real runAsymmetryHalf helper
// in a child test binary subprocess and asserts a skipping half causes a non-zero exit naming
// "called t.Skip". Disabling the skip check in runAsymmetryHalf turns this test red.
func TestRunAsymmetryHalfFailsOnSkip(t *testing.T) {
	if os.Getenv("ASYMMETRY_SKIP_SUBPROC_PROBE") == "1" {
		runAsymmetryHalf(t, "probe", func(sub *testing.T) {
			sub.Skip("simulated skip")
		})
		return
	}
	if err := halfSkipError("probe", false); err != nil {
		t.Fatalf("halfSkipError(false) = %v, want nil", err)
	}
	if err := halfSkipError("probe", true); err == nil || !strings.Contains(err.Error(), "probe called t.Skip") {
		t.Fatalf("halfSkipError(true) = %v, want error naming 'probe called t.Skip'", err)
	}
	cmd := exec.Command(os.Args[0], "-test.run=^TestRunAsymmetryHalfFailsOnSkip$")
	cmd.Env = append(os.Environ(), "ASYMMETRY_SKIP_SUBPROC_PROBE=1")
	out, err := cmd.CombinedOutput()
	if err == nil {
		t.Fatalf("expected runAsymmetryHalf subprocess to fail when half calls t.Skip, got exit 0:\n%s", out)
	}
	if !strings.Contains(string(out), "probe called t.Skip") {
		t.Fatalf("expected failure output to name 'probe called t.Skip', got:\n%s", out)
	}
}

func dummySampleClaude(*testing.T) {}
func dummySampleAgy(*testing.T)    {}
func dummyOtherClaude(*testing.T)  {}
func dummyOtherAgy(*testing.T)     {}

func TestValidateAsymmetryTableCatchesDefects(t *testing.T) {
	repoRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	valid := asymmetryRow{
		ID:              "sample-row",
		Claim:           "claim",
		ClaudeBehaviour: "claude",
		AgyBehaviour:    "agy",
		RelyingOn:       []string{"shared/hookcore/hookcore.go"},
		Claude:          dummySampleClaude,
		Agy:             dummySampleAgy,
	}
	second := asymmetryRow{
		ID:              "second-row",
		Claim:           "claim2",
		ClaudeBehaviour: "claude2",
		AgyBehaviour:    "agy2",
		RelyingOn:       []string{"shared/hookcore/hookcore.go"},
		Claude:          dummyOtherClaude,
		Agy:             dummyOtherAgy,
	}

	cases := []struct {
		name string
		rows []asymmetryRow
		want string
	}{
		{"empty table", nil, "table is empty"},
		{"bad id", []asymmetryRow{func() asymmetryRow { r := valid; r.ID = "Bad_ID"; return r }()}, "kebab-case"},
		{"duplicate id", []asymmetryRow{valid, func() asymmetryRow { r := second; r.ID = valid.ID; return r }()}, "duplicate id"},
		{"empty claim", []asymmetryRow{func() asymmetryRow { r := valid; r.Claim = ""; return r }()}, "empty Claim"},
		{"missing relying_on", []asymmetryRow{func() asymmetryRow { r := valid; r.RelyingOn = nil; return r }()}, "at least one repo path"},
		{"nonexistent relying_on", []asymmetryRow{func() asymmetryRow { r := valid; r.RelyingOn = []string{"no/such/file.go"}; return r }()}, "does not exist"},
		{"nil Claude func", []asymmetryRow{func() asymmetryRow { r := valid; r.Claude = nil; return r }()}, "Claude func is nil"},
		{"nil Agy func", []asymmetryRow{func() asymmetryRow { r := valid; r.Agy = nil; return r }()}, "Agy func is nil"},
		{"same func pointer", []asymmetryRow{func() asymmetryRow { r := valid; r.Agy = dummySampleClaude; return r }()}, "same function"},
		{"shared func across rows (M6b)", []asymmetryRow{valid, func() asymmetryRow { r := second; r.Claude = dummySampleClaude; return r }()}, "shared with"},
		{"swapped Claude/Agy funcs (M7)", []asymmetryRow{func() asymmetryRow { r := valid; r.Claude = dummySampleAgy; r.Agy = dummySampleClaude; return r }()}, "must end with Claude"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			probs := validateAsymmetryTable(tc.rows, repoRoot)
			joined := strings.Join(probs, "\n")
			if !strings.Contains(joined, tc.want) {
				t.Fatalf("expected error containing %q, got:\n%s", tc.want, joined)
			}
		})
	}

	t.Run("detects stray top-level TestLiveAsymmetry function in nested directory (M3c)", func(t *testing.T) {
		tmp := t.TempDir()
		nested := filepath.Join(tmp, "subpkg", "nested")
		if err := os.MkdirAll(nested, 0o755); err != nil {
			t.Fatal(err)
		}
		src := "package hookcore_test\nimport \"testing\"\nfunc TestLiveAsymmetryStray(t *testing.T) {}\n"
		if err := os.WriteFile(filepath.Join(nested, "stray_test.go"), []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		stray, err := findStrayAsymmetryTests(tmp)
		if err != nil {
			t.Fatal(err)
		}
		if len(stray) != 1 || !strings.Contains(stray[0], "TestLiveAsymmetryStray") {
			t.Fatalf("expected stray detection, got %v", stray)
		}
	})
}
