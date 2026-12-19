// Command validate-frontmatter fails loudly on frontmatter the loader would silently drop.
//
// Dev tooling for this repository only. Nothing here ships to an installing project.
//
// THE FAILURE. Every agent and skill declares its capabilities in YAML
// frontmatter, and Claude Code's loader responds to a parse failure by dropping the WHOLE
// block — name, tools, skills, model, all of it — and loading the file anyway with empty
// metadata. Nothing raises. An agent that declared `tools: [Read, Write, Bash]` and
// `skills: [...]` runs with neither, behaving exactly like an agent whose declarations do
// not work.
//
// probe.md sat broken this way: an unquoted description containing "skills: " ended the
// scalar early and broke the block. `claude plugin validate` catches it, and nothing in CI
// ran `claude plugin validate` — the declaration was policy with no mechanism.
//
// # Why this now uses a real YAML parser
//
// The .mjs version was deliberately dependency-free and did NOT parse YAML: it pattern-
// matched the constructs that make an unquoted scalar mean something other than it looks
// like. That reasoning held for unquoted scalars and broke for everything else, because its
// escape hatch waved through any value starting with " ' [ { > | as "already quoted,
// flow-style, or a block scalar" WITHOUT checking that it terminates. Measured (#157 §2) —
// three genuine parse failures that a real parser rejects and it reported valid:
//
//	tools: [Read, Write            ParserError   -> "32 blocks valid", exit 0
//	description: "unclosed         ScannerError  -> "32 blocks valid", exit 0
//	tools: + a tab-indented item   ScannerError  -> "32 blocks valid", exit 0
//
// All three produce exactly the silent whole-block drop this guard exists to catch. So the
// parser is now the authority on "does this parse", which is the only question the loader
// actually asks.
//
// # What the parser still cannot see, and why the heuristic stays
//
// `description: does things # oops` is VALID YAML. It parses, and the value silently
// becomes "does things" — the field loads TRUNCATED with nothing to show for it. No parser
// will ever flag that, because nothing is wrong with it as YAML; it is wrong as an
// intention. That check is therefore kept, and it is the reason this is not simply
// `yaml.Unmarshal` in a loop.
package main

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/ctoforaday/special-circumstances/scripts/internal/gitx"
	"gopkg.in/yaml.v3"
)

// keyLine matches a top-level `key: value` in a frontmatter block.
var keyLine = regexp.MustCompile(`^([A-Za-z_][\w-]*):\s+(\S.*)$`)

// agentFile and skillFile are the two files a plugin declares its contract in. A skill is its
// directory's SKILL.md only; the markdown under references/ beside it is ordinary prose.
var (
	agentFile       = regexp.MustCompile(`^plugins/[^/]+/agents(?:-claude)?/[^/]+\.md$`)
	agyAgentFile    = regexp.MustCompile(`^plugins/[^/]+/agents/[^/]+\.md$`)
	claudeAgentFile = regexp.MustCompile(`^plugins/[^/]+/agents-claude/[^/]+\.md$`)
	skillFile       = regexp.MustCompile(`^plugins/([^/]+)/skills/([^/]+)/SKILL\.md$`)
)

// problem is one finding, pre-formatted for the operator.
type problem string

// check validates one file's frontmatter and returns findings plus whether a block was
// scanned at all.
func check(file, text string) (problems []problem, scanned bool) {
	// CRLF FIRST, AND THIS WAS A REAL MISS (#323). The prefix test was `---\n`, so a file
	// written with CRLF line endings starts `---\r\n`, fails the test, and is reported as
	// HAVING NO FRONTMATTER — silently skipped, not flagged. Claude Code's loader reads it
	// fine; only this guard could not.
	//
	// Measured 2026-08-08: an edit that rewrote two agent constitutions with CRLF dropped the
	// count from 36 to 34 and the gate EXITED 0. Two constitutions stopped being checked and
	// the run reported success. On Windows the trigger is ordinary — any editor or script that
	// writes CRLF removes a file from this gate without a word.
	text = strings.ReplaceAll(text, "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return nil, false // no frontmatter is fine HERE; mustCarryFrontmatter decides where it is not
	}
	end := strings.Index(text[3:], "\n---")
	if end < 0 {
		return []problem{problem(fmt.Sprintf(
			"%s: frontmatter opens with --- and never closes; the loader reads the entire file as YAML.", file))}, false
	}
	block := text[4 : end+3]

	// The parser is the authority on whether the loader gets a block at all.
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(block), &doc); err != nil {
		return []problem{problem(fmt.Sprintf(
			"%s: frontmatter does not parse as YAML, so the loader drops EVERY field in it and loads the file anyway with empty metadata: %v",
			file, strings.ReplaceAll(strings.TrimSpace(err.Error()), "\n", " ")))}, true
	}

	problems = append(problems, skillNameProblems(file, doc)...)
	problems = append(problems, skillVisibilityProblems(file, doc)...)
	problems = append(problems, skillBackgroundProblems(file, doc)...)
	problems = append(problems, agentToolsProblems(file, doc)...)

	// Then the thing no parser can see: valid YAML that does not mean what it says.
	for i, line := range strings.Split(block, "\n") {
		m := keyLine.FindStringSubmatch(line)
		if m == nil {
			continue // blank, comment, list item, or a block-scalar continuation
		}
		key, value := m[1], m[2]
		if strings.HasPrefix(value, `"`) || strings.HasPrefix(value, "'") {
			continue // an explicit quote makes " #" literal, so there is nothing to warn about
		}
		if strings.Contains(value, " #") {
			problems = append(problems, problem(fmt.Sprintf(
				"%s:%d: %s is an unquoted value containing \" #\" — YAML reads the rest as a comment, so the field loads truncated with nothing to show for it. Wrap the value in double quotes.",
				file, i+2, key)))
		}
	}
	return problems, true
}

// skillNameProblems refuses a skill whose `name` is absent or differs from its directory.
//
// THE NAME IS THE SLASH COMMAND. In a plugin skill `name` sets the last segment of
// `/<plugin>:<name>`, and nothing in the harness compares it with the directory — so a typo
// renames the command a hook tells the agent to run, and every file still loads.
func skillNameProblems(file string, doc map[string]any) []problem {
	m := skillFile.FindStringSubmatch(filepath.ToSlash(file))
	if m == nil {
		return nil
	}
	plugin, dir := m[1], m[2]
	name, _ := doc["name"].(string)
	if name == "" {
		return []problem{problem(fmt.Sprintf(
			"%s: no `name`. Give it `name: %s` — the slash command is `/%s:%s` only while the two agree, and nothing else checks that they do.",
			file, dir, plugin, dir))}
	}
	if name != dir {
		return []problem{problem(fmt.Sprintf(
			"%s: name `%s` does not match its directory `%s` — the slash command is `/%s:%s`, not `/%s:%s`.",
			file, name, dir, plugin, name, plugin, dir))}
	}
	return nil
}

// shippedPlugins are the repository's four plugins whose skills are held to the 12-operator vs
// procedural visibility split (plans/hide-non-user-facing-skills-slash-commands.md).
var shippedPlugins = map[string]bool{
	"frank-exchange-of-views": true,
	"gray-area":               true,
	"prosthetic-conscience":   true,
	"sleeper-service":         true,
}

// operatorSkills are the 12 user-invocable slash commands across the shipped plugins. Every other
// skill in a shipped plugin is an internal procedural skill and must be hidden in both harnesses.
var operatorSkills = map[string]bool{
	"frank-exchange-of-views/adversarial-audit": true,
	"frank-exchange-of-views/research":          true,
	"gray-area/audit-checkpoint":                true,
	"gray-area/audit-pr-body":                   true,
	"gray-area/audit-repetition":                true,
	"gray-area/audit-seat-coverage":             true,
	"gray-area/elicitation-testing":             true,
	"prosthetic-conscience/checkpoint":          true,
	"prosthetic-conscience/doctor":              true,
	"prosthetic-conscience/plan-audit":          true,
	"prosthetic-conscience/probe":               true,
	"prosthetic-conscience/resume":              true,
}

// skillVisibilityProblems enforces that every skill agrees across Claude Code (`user-invocable`)
// and Antigravity (`disable-slash-command`), that the 12 operator skills stay visible, and that
// every procedural skill in a shipped plugin carries both hiding flags.
func skillVisibilityProblems(file string, doc map[string]any) []problem {
	m := skillFile.FindStringSubmatch(filepath.ToSlash(file))
	if m == nil {
		return nil
	}
	plugin, dir := m[1], m[2]
	dscRaw, hasDSC := doc["disable-slash-command"]
	uiRaw, hasUI := doc["user-invocable"]
	dsc, dscBool := dscRaw.(bool)
	ui, uiBool := uiRaw.(bool)

	if operatorSkills[plugin+"/"+dir] {
		if hasDSC || hasUI {
			return []problem{problem(fmt.Sprintf(
				"%s: operator skill `/%s:%s` carries hiding flags (`disable-slash-command` / `user-invocable`). Everything that was a command is intended to be visible — do not mark former commands hidden.",
				file, plugin, dir))}
		}
		return nil
	}
	if shippedPlugins[plugin] {
		if !hasDSC || !dscBool || !dsc || !hasUI || !uiBool || ui {
			return []problem{problem(fmt.Sprintf(
				"%s: internal procedural skill `/%s:%s` must carry both `disable-slash-command: true` (Antigravity) and `user-invocable: false` (Claude Code) so it stays out of the `/` menu in both harnesses.",
				file, plugin, dir))}
		}
		return nil
	}
	if hasDSC || hasUI {
		if !hasDSC || !dscBool || !dsc || !hasUI || !uiBool || ui {
			return []problem{problem(fmt.Sprintf(
				"%s: slash-command hiding requires both `disable-slash-command: true` and `user-invocable: false` together so Claude Code and Antigravity agree.",
				file))}
		}
	}
	return nil
}

// skillBackgroundProblems refuses a skill whose optional `background` field is not a YAML boolean
// (`true` or `false`), matching Claude Code's skill frontmatter schema.
func skillBackgroundProblems(file string, doc map[string]any) []problem {
	if !skillFile.MatchString(filepath.ToSlash(file)) {
		return nil
	}
	raw, exists := doc["background"]
	if !exists {
		return nil
	}
	if _, ok := raw.(bool); !ok {
		return []problem{problem(fmt.Sprintf(
			"%s: `background` must be a YAML boolean (`true` or `false`), got %T — quoting it breaks skill frontmatter loading.",
			file, raw))}
	}
	return nil
}

// agentListKeys are the agent frontmatter fields Antigravity's loader decodes as `[]string`.
var agentListKeys = []string{"tools", "skills"}

// antigravityTools are the Antigravity built-in tool registry names verified against `agy -p --agent`.
// Putting a Claude Code tool name (e.g. Read, Bash) in plugins/*/agents/*.md causes Antigravity to
// fail executor construction (`unknown component: tool "Read" not found in registry`), even though
// `agy plugin validate --strict` and `agy agents` do not catch it.
var antigravityTools = map[string]bool{
	"read_file":        true,
	"write_file":       true,
	"edit_file":        true,
	"grep_search":      true,
	"find_by_name":     true,
	"list_dir":         true,
	"run_command":      true,
	"search_web":       true,
	"read_url_content": true,
}

// claudeTools are the Claude Code built-in tool names allowed in plugins/*/agents-claude/*.md.
var claudeTools = map[string]bool{
	"Read":       true,
	"Write":      true,
	"Edit":       true,
	"Glob":       true,
	"Grep":       true,
	"Bash":       true,
	"WebSearch":  true,
	"WebFetch":   true,
	"ToolSearch": true,
}

// agentToolsProblems refuses an agent whose `tools` or `skills` frontmatter field is not a YAML
// sequence of non-empty strings, and verifies every tool name belongs to the target harness's
// tool registry (`agents/` -> Antigravity, `agents-claude/` -> Claude Code).
func agentToolsProblems(file string, doc map[string]any) []problem {
	slash := filepath.ToSlash(file)
	if !agentFile.MatchString(slash) {
		return nil
	}
	var problems []problem
	for _, key := range agentListKeys {
		raw, exists := doc[key]
		if !exists {
			continue
		}
		items, ok := raw.([]any)
		if !ok || len(items) == 0 {
			problems = append(problems, problem(fmt.Sprintf(
				"%s: `%s` must be a non-empty YAML sequence (e.g. `%s: [a, b]`), got %T — Antigravity's loader unmarshals it into `[]string` and skips the whole agent on a scalar.",
				file, key, key, raw)))
			continue
		}
		for _, it := range items {
			s, ok := it.(string)
			if !ok || strings.TrimSpace(s) == "" {
				problems = append(problems, problem(fmt.Sprintf(
					"%s: every entry in `%s` must be a non-empty string, got %v.",
					file, key, it)))
				break
			}
			if key != "tools" {
				continue
			}
			if agyAgentFile.MatchString(slash) && !antigravityTools[s] {
				problems = append(problems, problem(fmt.Sprintf(
					"%s: tool %q is not in Antigravity's tool registry (plugins/*/agents/*.md serves Antigravity; put Claude tool names in agents-claude/ and regenerate with `go -C scripts run ./agentgen`).",
					file, s)))
			}
			if claudeAgentFile.MatchString(slash) && !claudeTools[s] {
				problems = append(problems, problem(fmt.Sprintf(
					"%s: tool %q is not a known Claude Code tool (plugins/*/agents-claude/*.md serves Claude Code).",
					file, s)))
			}
		}
	}
	return problems
}

// mustCarryFrontmatter says which files are BROKEN rather than merely plain when they have no
// frontmatter block: a plugin's agents and skills, whose whole contract is declared there.
//
// Everything else this guard scans — READMEs, skill prose, docs, the root documents — is
// ordinary markdown, and a missing block means nothing. Naming the mandatory set is what turns
// "the count went down" into a failure with a filename on it.
func mustCarryFrontmatter(file string) bool {
	slash := filepath.ToSlash(file)
	return agentFile.MatchString(slash) || skillFile.MatchString(slash)
}

// markdownFiles lists the tracked .md files this guard owns: everything under plugins/, plus
// the repo-root documents. Tracked only — an untracked scratch file is the author's business.
func markdownFiles(root string) ([]string, error) {
	out, err := gitx.Run(root, "ls-files", "*.md", "**/*.md")
	if err != nil {
		return nil, err
	}
	var kept []string
	for _, f := range gitx.Lines(out) {
		slash := filepath.ToSlash(f)
		if strings.HasPrefix(slash, "plugins/") || !strings.Contains(slash, "/") {
			kept = append(kept, slash)
		}
	}
	sort.Strings(kept)
	return kept, nil
}

func main() {
	root, err := gitx.Root()
	if err != nil {
		fmt.Fprintln(os.Stderr, "validate-frontmatter:", err)
		os.Exit(1)
	}
	files, err := markdownFiles(root)
	if err != nil {
		fmt.Fprintln(os.Stderr, "validate-frontmatter:", err)
		os.Exit(1)
	}
	if len(files) == 0 {
		fmt.Fprintln(os.Stderr, "validate-frontmatter: matched no markdown at all — the listing is wrong, not the tree")
		os.Exit(1)
	}

	var problems []problem
	scanned := 0
	for _, f := range files {
		b, err := os.ReadFile(filepath.Join(root, f))
		if err != nil {
			problems = append(problems, problem(fmt.Sprintf("%s: %v", f, err)))
			continue
		}
		p, did := check(f, string(b))
		problems = append(problems, p...)
		if did {
			scanned++
			continue
		}
		// THE MISS IS LOUD WHERE A BLOCK IS MANDATORY. A file that stops being recognized is
		// not invalid — it is ABSENT, and absence was indistinguishable from a clean board:
		// the count moved and nothing failed. An agent or skill with no frontmatter loads
		// with empty metadata and behaves like one whose declarations do not work, which is
		// the exact failure this guard exists to prevent.
		if mustCarryFrontmatter(f) {
			problems = append(problems, problem(fmt.Sprintf(
				"%s: no frontmatter block at all. An agent or skill without one loads with EMPTY metadata — no name, no tools, no skills — and runs anyway. If this file is not an agent or skill, it is in the wrong directory.", f)))
		}
	}

	if len(problems) > 0 {
		for _, p := range problems {
			fmt.Fprintln(os.Stderr, string(p))
		}
		fmt.Fprintf(os.Stderr, "\n%d frontmatter problem(s). These do not fail loudly at runtime; that is why they are checked here.\n", len(problems))
		os.Exit(1)
	}
	fmt.Printf("%d frontmatter blocks valid\n", scanned)
}
