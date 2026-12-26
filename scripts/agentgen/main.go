// Command agentgen writes each seat's VERB SURFACE into its agent definition, so a seat arrives
// knowing its surface instead of spending tool calls and turns fetching it; with -check it fails
// when a committed definition is stale.
//
// Dev tooling for this repository only. Nothing here ships to an installing project.
//
// # What this is for, measured
//
// Across one completed 69-seat run: 171 tool calls — 10% of every call in the run — went on
// obtaining the seat manual, and 4,280,752 characters of it entered seat context, 92% of all Read
// traffic. A single BARREN lens sitting reads 100,565 characters of which 69,603 (69.2%) is the
// lens reading its own manual, before it looks at the report. The document is identical for every
// seat of a role and unchanged between runs.
//
// The manual mechanism itself is sound and is NOT what this replaces: only 8 `--help` calls
// happened in that whole run, against ~16 per seat under per-verb help. What is wasteful is the
// FETCH — a static document obtained at runtime in 2–7 tool calls, each a turn that re-reads the
// seat's grown context. This moves the same bytes into the agent definition, where they arrive
// once with the system prompt and cost no turns.
//
// # Why four renders and not thirteen
//
// The surface is scoped by ROLE (record/roles.go), so every seat of a role gets a byte-identical
// manual apart from ONE header line naming the seat. Measured: red-lens-evidence and red-lens-voice
// differ by exactly one line; blue-respond and blue-synthesize likewise. So the tool is asked once
// per role and the header is written here, naming the role rather than a sample seat — otherwise
// blue-respond's constitution would open by calling itself frontier.
//
// # The binary's own name is part of the output
//
// `manual` renders "<argv0> manual — the lens surface, seat <id>: N commands…", so a probe built to
// a scratch path emits a tool name that does not exist. The seat would read it and type it. The
// build below therefore writes to a file NAMED feov-record, and checkBinaryName refuses anything
// else before a byte is generated.
//
// # The preloaded skills are generated too
//
// A seat is handed its definition AND the skills that definition declares, and a duty shared by
// several seats lives in a skill. A skill kept by hand beside the fragments is a second copy of
// whatever fragment text it carries, so each skill with a source under src/skills/<name>/SKILL.md
// is expanded through the same `@include` and written to the plugin, with a comment naming its
// source. A fragment no source includes is refused: it reaches no seat.
//
// # Every definition carries the turn cap
//
// The client ends a subagent at its definition's `maxTurns`, and that is the only bound on the
// length of one sitting: every bound the record holds counts epochs, exchanges or sittings, and a
// sitting that never ends advances none of them. The value is one constant, maxTurns, written into
// every definition's frontmatter here and never in a source.
package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/ctoforaday/special-circumstances/scripts/internal/gitx"
	"gopkg.in/yaml.v3"
)

const (
	srcDir          = "scripts/agentgen/src"
	agentsDir       = "plugins/frank-exchange-of-views/agents"
	agentsClaudeDir = "plugins/frank-exchange-of-views/agents-claude"
	pcAgentsDir     = "plugins/prosthetic-conscience/agents"
	pcAgentsClaude  = "plugins/prosthetic-conscience/agents-claude"
	skillsDir       = "plugins/frank-exchange-of-views/skills"
	toolsDir        = "plugins/frank-exchange-of-views/tools"
	beginMark       = "<!-- BEGIN GENERATED SURFACE — scripts/agentgen writes this. DO NOT EDIT BY HAND. -->"
	endMark         = "<!-- END GENERATED SURFACE -->"
)

// claudeToAgyTools maps each Claude Code built-in tool name to its Antigravity tool registry
// equivalent(s). Antigravity loads tools directly without ToolSearch, so ToolSearch maps to nil.
var claudeToAgyTools = map[string][]string{
	"Read":       {"read_file"},
	"Write":      {"write_file"},
	"Edit":       {"edit_file"},
	"Glob":       {"find_by_name", "list_dir"},
	"Grep":       {"grep_search"},
	"Bash":       {"run_command"},
	"WebSearch":  {"search_web"},
	"WebFetch":   {"read_url_content"},
	"ToolSearch": nil,
}

// maxTurns is the model turns one sitting may take before the client ends it — an API round trip,
// however many tool calls it carries, and the call returning the envelope is a turn of its own. A
// seat stopped there returns no envelope, which the record reads as a failed sitting.
//
// MEASURED, 2026-11-12, over the seat_turn rows (one per API round trip) of 3,216 agents in 23
// archived runs and 39 smoke universes: p50 9, p90 34, p99 74. The longest is 143 turns, one
// continuous sitting (no gap between turns over 156 s) of red-lens-evidence on the 2026-09-10 B3
// run, opus-5; the longest since the one-item work list (2026-10-17) is 61. The cap is about three
// times the longest, so it ends a sitting that is looping and leaves every observed one untouched.
// Per-seat values would rest on a handful of sittings each; one value holds them all.
const maxTurns = 430

// surfaceOf names, per agent definition, the role whose surface it carries and a seat the tool will
// accept to render it. The seat is a RENDERING HANDLE, not the definition's identity: the header
// the tool writes from it is replaced below, because one definition can serve several seats.
//
// Bound to the roster by TestEveryAgentDefinitionNamesADispatchableSeat, so a definition added here
// against a seat no dispatch produces fails rather than generating a surface nobody can use.
var surfaceOf = map[string]struct{ role, sample string }{
	"red-lens-adversary":    {"lens", "red-lens-adversary"},
	"red-lens-architecture": {"lens", "red-lens-architecture"},
	"red-lens-computation":  {"lens", "red-lens-computation"},
	"red-lens-dark-side":    {"lens", "red-lens-dark-side"},
	"red-lens-evidence":     {"lens", "red-lens-evidence"},
	"red-lens-logic":        {"lens", "red-lens-logic"},
	"red-lens-voice":        {"lens", "red-lens-voice"},
	"red-chair":             {"chair", "red-chair"},
	"blue-researcher":       {"blue", "blue-respond"},
	"blue-frontier":         {"blue", "frontier"},
	"blue-lane":             {"lane", "blue-lane-1"},
	"blue-synthesizer":      {"blue", "blue-synthesize"},
	"lead-judge":            {"bench", "judge"},
}

func main() {
	check := flag.Bool("check", false, "verify the committed definitions and generated skills match their sources and the surface the tool renders, instead of writing them")
	flag.Parse()

	root, err := gitx.Root()
	if err != nil {
		fail(err)
	}
	bin, cleanup, err := buildTool(root)
	if err != nil {
		fail(err)
	}
	defer cleanup()

	// ONE RENDER PER ROLE, not per definition: the surface is the role's and the tool would
	// otherwise be asked the same question eleven times.
	byRole := map[string][]byte{}
	for name, s := range surfaceOf {
		if _, done := byRole[s.role]; done {
			continue
		}
		out, err := renderSurface(bin, s.sample, s.role)
		if err != nil {
			fail(fmt.Errorf("rendering the %s surface for %s: %w", s.role, name, err))
		}
		byRole[s.role] = out
	}

	layout, err := renderLayout(root)
	if err != nil {
		fail(err)
	}

	srcRoot := filepath.Join(root, srcDir)
	_, skills, err := sourceRoots(srcRoot)
	if err != nil {
		fail(err)
	}
	// name -> the bytes the committed file must hold. Agent definitions (both Antigravity in
	// agents/ and Claude Code in agents-claude/) and skills are one kind of output from here on:
	// a source expanded, written when it differs, reported when -check finds it stale.
	want := map[string][]byte{}
	var feovClaudeNames []string
	for name, s := range surfaceOf {
		claudeOut, err := renderDefinition(srcRoot, name, byRole[s.role], layout)
		if err != nil {
			fail(fmt.Errorf("%s: %w", name, err))
		}
		agyOut, err := toAntigravityTools(claudeOut)
		if err != nil {
			fail(fmt.Errorf("%s (antigravity tools): %w", name, err))
		}
		want[filepath.Join(agentsClaudeDir, name+".md")] = claudeOut
		want[filepath.Join(agentsDir, name+".md")] = agyOut
		feovClaudeNames = append(feovClaudeNames, name+".md")
	}
	pcSources, err := filepath.Glob(filepath.Join(root, pcAgentsClaude, "*.md"))
	if err != nil {
		fail(err)
	}
	var pcClaudeNames []string
	for _, p := range pcSources {
		base := filepath.Base(p)
		raw, err := os.ReadFile(p)
		if err != nil {
			fail(err)
		}
		agyOut, err := toAntigravityTools(raw)
		if err != nil {
			fail(fmt.Errorf("%s (antigravity tools): %w", base, err))
		}
		want[filepath.Join(pcAgentsDir, base)] = agyOut
		pcClaudeNames = append(pcClaudeNames, base)
	}
	for _, name := range skills {
		out, err := renderSkill(srcRoot, name)
		if err != nil {
			fail(err)
		}
		want[filepath.Join(skillsDir, name, "SKILL.md")] = out
	}

	if err := checkPluginAgentsManifest(filepath.Join(root, "plugins/frank-exchange-of-views/.claude-plugin/plugin.json"), feovClaudeNames); err != nil {
		fail(err)
	}
	if err := checkPluginAgentsManifest(filepath.Join(root, "plugins/prosthetic-conscience/.claude-plugin/plugin.json"), pcClaudeNames); err != nil {
		fail(err)
	}

	stale := []string{}
	for rel, out := range want {
		path := filepath.Join(root, rel)
		cur, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			fail(fmt.Errorf("reading %s: %w", rel, err))
		}
		if bytes.Equal(cur, out) {
			continue
		}
		if *check {
			stale = append(stale, rel)
			continue
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			fail(err)
		}
		if err := os.WriteFile(path, out, 0o644); err != nil {
			fail(err)
		}
		fmt.Printf("agentgen: wrote %s\n", rel)
	}

	if !*check {
		fmt.Printf("agentgen: %d definition(s) carry %d role surface(s); %d skill(s) generated\n", len(surfaceOf), len(byRole), len(skills))
		return
	}
	if len(stale) > 0 {
		sort.Strings(stale)
		fmt.Fprintf(os.Stderr, "agentgen: %d generated file(s) are stale: %s\n"+
			"An agent definition and a generated skill are written from %s; the surface block in a definition is the tool's own `manual`. "+
			"Edit the source or the verb, never the generated file.\n"+
			"Regenerate: (cd scripts && go run ./agentgen)\n", len(stale), strings.Join(stale, ", "), srcDir)
		os.Exit(1)
	}
	fmt.Printf("agentgen: %d definition(s) match the surface the tool renders; %d skill(s) match their source\n", len(surfaceOf), len(skills))
}

func fail(err error) {
	fmt.Fprintln(os.Stderr, "agentgen:", err)
	os.Exit(1)
}

// buildTool compiles feov-record TO A FILE OF THAT NAME. `manual` prints argv0 as the command a
// seat should type, so a binary at ./probe renders "probe manual — …" and the generated
// constitution would name a tool that does not exist on any box.
func buildTool(root string) (string, func(), error) {
	dir, err := os.MkdirTemp("", "agentgen")
	if err != nil {
		return "", func() {}, err
	}
	cleanup := func() { os.RemoveAll(dir) }
	bin := filepath.Join(dir, "feov-record")
	cmd := exec.Command("go", "build", "-o", bin, "./cmd/feov-record")
	cmd.Dir = filepath.Join(root, toolsDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		cleanup()
		return "", func() {}, fmt.Errorf("building feov-record: %v\n%s", err, out)
	}
	if filepath.Base(bin) != "feov-record" {
		cleanup()
		return "", func() {}, fmt.Errorf("the tool must be built to a file named feov-record — manual renders argv0 as the command a seat types")
	}
	return bin, cleanup, nil
}

// renderSurface asks the tool for a seat's whole surface and replaces the tool's own header.
//
// THE HEADER NAMES THE SAMPLE SEAT, AND SEVERAL SEATS SHARE ONE DEFINITION. Left alone,
// blue-respond's constitution would open "the blue surface, seat blue-synthesize". The header is
// therefore written here, naming the ROLE, which is the thing that is actually true of every seat
// the block reaches.
func renderSurface(bin, seat, role string) ([]byte, error) {
	// RENDERED FROM THE OPERATOR SURFACE, because `manual` is no longer on a seat's. The seat is
	// handed what this prints, so the verb that prints it was taken off the seat surface — which
	// means the generator cannot ask the seat to render its own. --for names whose surface to walk.
	cmd := exec.Command(bin, "--seat-id", "operator", "manual", "--for", seat)
	// A SEAT'S ENVIRONMENT MUST NOT REACH THE GENERATOR. FEOV_RUN and friends make the tool answer
	// as a seat inside a live run; the surface would then be rendered against that run's state.
	cmd.Env = scrubbed(os.Environ())
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("`feov-record --seat-id operator manual --for %s` failed: %w", seat, err)
	}
	lines := bytes.SplitN(out, []byte("\n"), 2)
	if len(lines) != 2 {
		return nil, fmt.Errorf("the %s surface rendered no body", role)
	}
	// THE HEADER LABELS THE BLOCK AND STATES NO DUTY. Reading the whole surface before acting, and
	// treating an unread name as a guess, is one fragment (fragments/surface-discovery.md) that every
	// seat holds once; a second wording here is the copy the next edit misses.
	head := fmt.Sprintf("Your surface — the %s surface, rendered from the record tool's own `manual`: "+
		"every command you may run, each under a header naming it and followed by the help it prints.", role)
	return append([]byte(head+"\n"), lines[1]...), nil
}

// layoutDirective, as the last line of an agent-definition source, puts the report set's description
// (renderLayout) into that definition's generated block after its role's surface: the text is the
// tool's, so the gates that hold authored prose to naming no command skip it as they skip the
// surface. It belongs to the seat that writes the report's authored surfaces. A skill is refused it,
// because a skill is preloaded into every seat that declares it; so is a definition whose surface
// already carries `assemble`'s page, which renders the same text.
const layoutDirective = "@report-layout"

// renderLayout asks the tools module for the report set's description — report.LayoutDescription,
// the text `assemble`'s page renders — so the definition describes the set the layout table ships.
// Nothing printed is a failure: a description of the report that came out blank would read as a set
// with no sections.
func renderLayout(root string) ([]byte, error) {
	cmd := exec.Command("go", "run", "./devcmd/reportlayout")
	cmd.Dir = filepath.Join(root, toolsDir)
	cmd.Env = scrubbed(os.Environ())
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("rendering the report set's description (go run ./devcmd/reportlayout): %w\n%s", err, stderr.Bytes())
	}
	out = bytes.TrimRight(out, "\n")
	if len(bytes.TrimSpace(out)) == 0 {
		return nil, fmt.Errorf("./devcmd/reportlayout printed nothing — the report set's description is the layout table's, and an empty one would describe no section")
	}
	return out, nil
}

func scrubbed(env []string) []string {
	out := env[:0:0]
	for _, kv := range env {
		if strings.HasPrefix(kv, "FEOV_") {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// expand reads a source and inlines every `@include <path>` line, relative to the source root.
//
// THE OUTPUT MUST BE SELF-CONTAINED, so this is a GENERATION-TIME directive and never survives into
// a committed definition. The harness loads an agent .md as the seat's system prompt and expands
// nothing; a definition that shipped an `@include` would hand the seat a line naming a file it
// cannot read, in the document that tells it what it may do.
//
// The depth bound is not decoration: a fragment that includes itself would otherwise hang the
// generator, and a gate that hangs is a gate nobody runs.
func expand(srcRoot, rel string, depth int) ([]byte, error) {
	if depth > 8 {
		return nil, fmt.Errorf("@include nested more than 8 deep at %s — a fragment probably includes itself", rel)
	}
	raw, err := os.ReadFile(filepath.Join(srcRoot, rel))
	if err != nil {
		return nil, err
	}
	var out bytes.Buffer
	for _, line := range strings.SplitAfter(string(raw), "\n") {
		t := strings.TrimSpace(strings.TrimSuffix(line, "\n"))
		inc, ok := strings.CutPrefix(t, "@include ")
		if !ok {
			out.WriteString(line)
			continue
		}
		body, err := expand(srcRoot, strings.TrimSpace(inc), depth+1)
		if err != nil {
			return nil, fmt.Errorf("%s includes %s: %w", rel, inc, err)
		}
		// EXACTLY ONE TRAILING NEWLINE IS THE @include LINE'S OWN. Trimming all of them eats a
		// fragment that ends in a deliberate blank line, and the blank lines between duties are
		// not decoration — they are what makes the rendered constitution readable. Measured: the
		// first extraction silently dropped four of them across the two blue definitions.
		out.Write(bytes.TrimSuffix(body, []byte("\n")))
		if strings.HasSuffix(line, "\n") {
			out.WriteString("\n")
		}
	}
	return out.Bytes(), nil
}

// skillSource is a generated skill's source, relative to the source root.
func skillSource(name string) string { return filepath.Join("skills", name, "SKILL.md") }

// skillNames lists the skills this generator writes: every directory under src/skills holding a
// SKILL.md. Read from the tree, so a skill becomes generated by its source existing.
func skillNames(srcRoot string) ([]string, error) {
	found, err := filepath.Glob(filepath.Join(srcRoot, "skills", "*", "SKILL.md"))
	if err != nil {
		return nil, err
	}
	names := make([]string, 0, len(found))
	for _, p := range found {
		names = append(names, filepath.Base(filepath.Dir(p)))
	}
	sort.Strings(names)
	return names, nil
}

// sourceRoots are the sources a generated file is written from — one per agent definition, one per
// skill — and the skill names among them. It refuses a tree holding a fragment none of them reaches.
func sourceRoots(srcRoot string) (roots, skills []string, err error) {
	if skills, err = skillNames(srcRoot); err != nil {
		return nil, nil, err
	}
	for name := range surfaceOf {
		roots = append(roots, name+".md")
	}
	for _, name := range skills {
		roots = append(roots, skillSource(name))
	}
	sort.Strings(roots)
	dead, err := deadFragments(srcRoot, roots)
	if err != nil {
		return nil, nil, err
	}
	if len(dead) > 0 {
		return nil, nil, fmt.Errorf("%d fragment(s) under %s/fragments are included by no source: %s\n"+
			"A fragment nothing includes reaches no seat and reads as a duty somebody holds. `@include` it or delete it.",
			len(dead), srcDir, strings.Join(dead, ", "))
	}
	return roots, skills, nil
}

// renderSkill expands a skill source and names that source in a comment under the frontmatter.
//
// THE COMMENT GOES UNDER THE FRONTMATTER, NEVER ABOVE IT: the harness reads a skill's name and
// description from a frontmatter block that opens the file, and a skill whose first line is
// anything else is a skill with no description.
func renderSkill(srcRoot, name string) ([]byte, error) {
	rel := skillSource(name)
	body, err := expand(srcRoot, rel, 0)
	if err != nil {
		return nil, fmt.Errorf("skill %s: %w", name, err)
	}
	if _, asks, err := takeLayoutDirective(body); asks || err != nil {
		return nil, fmt.Errorf("skill %s: %s asks for the report set's description, and a skill is preloaded into every seat that declares it — the description belongs to the definition of the seat that authors the report", name, layoutDirective)
	}
	const fence = "---\n"
	end := -1
	if bytes.HasPrefix(body, []byte(fence)) {
		end = bytes.Index(body[len(fence):], []byte("\n"+fence))
	}
	if end < 0 {
		return nil, fmt.Errorf("skill %s: %s opens with no frontmatter block — the harness reads the skill's name and description from it", name, rel)
	}
	cut := len(fence) + end + 1 + len(fence)
	head := fmt.Sprintf("\n<!-- GENERATED by scripts/agentgen from %s/%s — DO NOT EDIT BY HAND. -->\n", srcDir, filepath.ToSlash(rel))
	out := append([]byte{}, body[:cut]...)
	out = append(out, head...)
	return append(out, body[cut:]...), nil
}

// deadFragments lists the fragments no root reaches through `@include`, transitively.
func deadFragments(srcRoot string, roots []string) ([]string, error) {
	reached := map[string]bool{}
	var walk func(rel string, depth int) error
	walk = func(rel string, depth int) error {
		if depth > 8 {
			return fmt.Errorf("@include nested more than 8 deep at %s — a fragment probably includes itself", rel)
		}
		raw, err := os.ReadFile(filepath.Join(srcRoot, rel))
		if err != nil {
			return err
		}
		for _, line := range strings.Split(string(raw), "\n") {
			inc, ok := strings.CutPrefix(strings.TrimSpace(line), "@include ")
			if !ok {
				continue
			}
			inc = filepath.Clean(strings.TrimSpace(inc))
			reached[inc] = true
			if err := walk(inc, depth+1); err != nil {
				return fmt.Errorf("%s includes %s: %w", rel, inc, err)
			}
		}
		return nil
	}
	for _, r := range roots {
		if err := walk(r, 0); err != nil {
			return nil, err
		}
	}
	all, err := filepath.Glob(filepath.Join(srcRoot, "fragments", "*.md"))
	if err != nil {
		return nil, err
	}
	var dead []string
	for _, p := range all {
		if rel := filepath.Join("fragments", filepath.Base(p)); !reached[rel] {
			dead = append(dead, rel)
		}
	}
	sort.Strings(dead)
	return dead, nil
}

// renderDefinition is one agent definition: its source expanded, maxTurns written into its
// frontmatter, and its role's surface spliced in — followed, in the same generated block, by the
// report set's description where the source's last line is the layout directive.
func renderDefinition(srcRoot, name string, surface, layout []byte) ([]byte, error) {
	authored, err := expand(srcRoot, name+".md", 0)
	if err != nil {
		return nil, err
	}
	authored, asks, err := takeLayoutDirective(authored)
	if err != nil {
		return nil, err
	}
	if asks {
		if len(bytes.TrimSpace(layout)) == 0 {
			return nil, fmt.Errorf("%s asks for the report set's description and none was rendered", layoutDirective)
		}
		if bytes.Contains(surface, layout) {
			return nil, fmt.Errorf("%s asks for the report set's description, and its role's surface already carries it on `assemble`'s page — a second copy is a second thing to read", layoutDirective)
		}
		surface = append(append(bytes.TrimRight(append([]byte{}, surface...), "\n"), "\n\n"...), layout...)
		surface = append(surface, '\n')
	}
	capped, err := withMaxTurns(authored)
	if err != nil {
		return nil, err
	}
	return splice(capped, surface)
}

// takeLayoutDirective removes the layout directive from an expanded source and says whether it was
// there. The directive stands as the source's last line, where the generated block opens, because
// that block is what carries the description; anywhere else, or twice, it is refused.
func takeLayoutDirective(body []byte) ([]byte, bool, error) {
	lines := strings.Split(strings.TrimRight(string(body), "\n"), "\n")
	at := -1
	for i, l := range lines {
		if strings.TrimSpace(l) != layoutDirective {
			continue
		}
		if at >= 0 {
			return nil, false, fmt.Errorf("%s stands twice — the report set's description is carried once", layoutDirective)
		}
		at = i
	}
	if at < 0 {
		return body, false, nil
	}
	if at != len(lines)-1 {
		return nil, false, fmt.Errorf("%s stands on line %d of %d — it is the source's last line, where the generated block that carries the description opens", layoutDirective, at+1, len(lines))
	}
	return []byte(strings.Join(lines[:at], "\n") + "\n"), true, nil
}

// withMaxTurns writes `maxTurns: <maxTurns>` as the last line of a definition's frontmatter. A source
// that states its own is refused: the constant is the one place the value is set.
func withMaxTurns(def []byte) ([]byte, error) {
	const fence = "---\n"
	if !bytes.HasPrefix(def, []byte(fence)) {
		return nil, fmt.Errorf("the definition opens with no frontmatter block, so it has nowhere to carry maxTurns")
	}
	end := bytes.Index(def[len(fence):], []byte("\n"+fence))
	if end < 0 {
		return nil, fmt.Errorf("the definition's frontmatter block never closes")
	}
	end += len(fence) + 1 // the closing fence's first byte
	for _, line := range strings.Split(string(def[:end]), "\n") {
		if strings.HasPrefix(line, "maxTurns:") {
			return nil, fmt.Errorf("the source states its own maxTurns; agentgen writes it from one constant")
		}
	}
	out := append([]byte{}, def[:end]...)
	out = append(out, fmt.Sprintf("maxTurns: %d\n", maxTurns)...)
	return append(out, def[end:]...), nil
}

// splice replaces the generated block, or appends one when the definition has none yet.
func splice(cur, surface []byte) ([]byte, error) {
	block := []byte(beginMark + "\n\n" + string(surface) + "\n" + endMark + "\n")
	i := bytes.Index(cur, []byte(beginMark))
	if i < 0 {
		body := bytes.TrimRight(cur, "\n")
		return append(append(body, []byte("\n\n")...), block...), nil
	}
	j := bytes.Index(cur[i:], []byte(endMark))
	if j < 0 {
		return nil, fmt.Errorf("the generated block opens and never closes — %s is missing", endMark)
	}
	tail := cur[i+j+len(endMark):]
	out := append(append([]byte{}, cur[:i]...), block...)
	return append(out, bytes.TrimLeft(tail, "\n")...), nil
}

// toAntigravityTools translates the `tools: [...]` frontmatter line of a Claude Code agent
// definition into Antigravity's tool registry names via claudeToAgyTools. Refuses any unknown
// Claude tool name so a new tool is mapped deliberately rather than silently dropped.
func toAntigravityTools(def []byte) ([]byte, error) {
	const fence = "---\n"
	if !bytes.HasPrefix(def, []byte(fence)) {
		return nil, fmt.Errorf("definition opens with no frontmatter block")
	}
	end := bytes.Index(def[len(fence):], []byte("\n"+fence))
	if end < 0 {
		return nil, fmt.Errorf("definition frontmatter block never closes")
	}
	block := string(def[len(fence) : len(fence)+end])
	var doc map[string]any
	if err := yaml.Unmarshal([]byte(block), &doc); err != nil {
		return nil, fmt.Errorf("parse frontmatter: %w", err)
	}
	rawTools, ok := doc["tools"]
	if !ok {
		return def, nil
	}
	items, ok := rawTools.([]any)
	if !ok || len(items) == 0 {
		return nil, fmt.Errorf("tools must be a non-empty YAML sequence, got %T", rawTools)
	}
	seen := map[string]bool{}
	var agy []string
	for _, it := range items {
		name, ok := it.(string)
		if !ok {
			return nil, fmt.Errorf("tool entry %v is not a string", it)
		}
		mapped, known := claudeToAgyTools[name]
		if !known {
			return nil, fmt.Errorf("unknown Claude tool %q — add its Antigravity equivalent to claudeToAgyTools in scripts/agentgen/main.go", name)
		}
		for _, t := range mapped {
			if !seen[t] {
				seen[t] = true
				agy = append(agy, t)
			}
		}
	}
	if len(agy) == 0 {
		return nil, fmt.Errorf("tools mapped to an empty Antigravity tool list")
	}
	replacement := "tools: [" + strings.Join(agy, ", ") + "]"
	lines := strings.Split(block, "\n")
	replaced := false
	for i, line := range lines {
		if strings.HasPrefix(line, "tools:") {
			lines[i] = replacement
			replaced = true
			break
		}
	}
	if !replaced {
		return nil, fmt.Errorf("could not locate tools: line in frontmatter")
	}
	out := append([]byte{}, []byte(fence)...)
	out = append(out, strings.Join(lines, "\n")...)
	return append(out, def[len(fence)+end:]...), nil
}

// checkPluginAgentsManifest verifies that a plugin's .claude-plugin/plugin.json declares
// `"agents": ["./agents-claude/<file>", ...]` matching every file in agents-claude/ 1-to-1.
func checkPluginAgentsManifest(manifestPath string, fileNames []string) error {
	b, err := os.ReadFile(manifestPath)
	if err != nil {
		return err
	}
	var m struct {
		Agents []string `json:"agents"`
	}
	if err := json.Unmarshal(b, &m); err != nil {
		return fmt.Errorf("%s: %w", manifestPath, err)
	}
	want := make([]string, len(fileNames))
	for i, f := range fileNames {
		want[i] = "./agents-claude/" + f
	}
	sort.Strings(want)
	got := append([]string(nil), m.Agents...)
	sort.Strings(got)
	if strings.Join(want, "\x00") != strings.Join(got, "\x00") {
		return fmt.Errorf("%s: \"agents\" = %v, want %v (must match agents-claude/*.md 1-to-1)", manifestPath, got, want)
	}
	return nil
}
