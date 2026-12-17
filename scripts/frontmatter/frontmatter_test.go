package main

import (
	"fmt"
	"strings"
	"testing"
)

// THE THREE CASES #157 §2 MEASURED THE .mjs VERSION PASSING.
//
// Each is a genuine YAML parse failure, which means the loader drops every field in the
// block and loads the file anyway with empty metadata. The old escape hatch waved them
// through because the value STARTED with a quote or a bracket, without checking that it
// terminated — "already quoted, flow-style, or a block scalar" was assumed, not verified.
func TestCatchesTheParseFailuresTheHeuristicMissed(t *testing.T) {
	cases := []struct{ name, block string }{
		{"unterminated flow sequence", "name: probe\ntools: [Read, Write\n"},
		{"unclosed double quote", "name: probe\ndescription: \"unclosed quote\n"},
		{"tab-indented list item", "name: probe\ntools:\n\t- Read\n"},
		{"unterminated flow mapping", "name: probe\nmeta: {a: 1\n"},
		{"unclosed single quote", "name: probe\ndescription: 'unclosed\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			problems, scanned := check("x.md", "---\n"+c.block+"---\n")
			if !scanned {
				t.Fatal("the block should have been scanned")
			}
			if len(problems) == 0 {
				t.Fatalf("no problem reported — this is the silent whole-block drop the guard exists to catch:\n%s", c.block)
			}
			if !strings.Contains(string(problems[0]), "drops EVERY field") {
				t.Errorf("the message must name the consequence, got %q", problems[0])
			}
		})
	}
}

// The original case this guard was written for: an unquoted description containing ": "
// ends the scalar early. probe.md shipped broken this way.
func TestCatchesTheUnquotedColonThatBrokeProbe(t *testing.T) {
	problems, _ := check("probe.md", "---\nname: probe\ndescription: does things skills: Read and more\n---\n")
	if len(problems) == 0 {
		t.Fatal("an unquoted value containing \": \" must be reported")
	}
}

// What no parser can see: valid YAML that does not mean what it says. This is why the
// guard is not simply yaml.Unmarshal in a loop.
func TestCatchesCommentTruncationWhichIsValidYAML(t *testing.T) {
	problems, scanned := check("a.md", "---\nname: a\ndescription: does things # oops\n---\n")
	if !scanned {
		t.Fatal("valid YAML must still be scanned for truncation")
	}
	if len(problems) != 1 {
		t.Fatalf("expected exactly one truncation finding, got %v", problems)
	}
	if !strings.Contains(string(problems[0]), "loads truncated") {
		t.Errorf("message must explain the truncation, got %q", problems[0])
	}
	if !strings.Contains(string(problems[0]), "a.md:3") {
		t.Errorf("finding must cite the line, got %q", problems[0])
	}

	// Quoted, the "#" is literal and there is nothing to warn about. Flagging it would
	// train people to ignore this guard.
	for _, quoted := range []string{
		"---\nname: a\ndescription: \"does things # fine\"\n---\n",
		"---\nname: a\ndescription: 'does things # fine'\n---\n",
	} {
		if p, _ := check("a.md", quoted); len(p) != 0 {
			t.Errorf("a quoted value containing \" #\" must not be flagged: %v", p)
		}
	}
	// A "#" with no preceding space is not a comment in YAML.
	if p, _ := check("a.md", "---\nname: a\ntag: red#5\n---\n"); len(p) != 0 {
		t.Errorf("`red#5` is not a comment and must not be flagged: %v", p)
	}
}

func TestValidBlocksPass(t *testing.T) {
	valid := []string{
		"---\nname: probe\ndescription: \"does things skills: Read\"\ntools: [Read, Write]\n---\n",
		"---\nname: a\ntools:\n  - Read\n  - Write\n---\n",
		"---\nname: a\ndescription: >\n  a folded block\n  over two lines\n---\n",
		"---\nname: a\n# a comment line\nmodel: opus\n---\n",
		"---\nname: a\n---\n",
	}
	for _, block := range valid {
		problems, scanned := check("a.md", block)
		if !scanned {
			t.Errorf("block should be scanned:\n%s", block)
		}
		if len(problems) != 0 {
			t.Errorf("valid block reported %v:\n%s", problems, block)
		}
	}
}

func TestFrontmatterBoundaries(t *testing.T) {
	// No frontmatter at all is fine and is NOT counted as scanned.
	if p, scanned := check("a.md", "# just a heading\n"); len(p) != 0 || scanned {
		t.Errorf("a file without frontmatter must be silently skipped: problems=%v scanned=%v", p, scanned)
	}
	// Opens and never closes: the loader reads the entire file as YAML.
	p, scanned := check("a.md", "---\nname: a\nbody text with no closing marker\n")
	if len(p) != 1 || scanned {
		t.Fatalf("unclosed frontmatter: problems=%v scanned=%v", p, scanned)
	}
	if !strings.Contains(string(p[0]), "never closes") {
		t.Errorf("message must name the cause, got %q", p[0])
	}
	// A body containing "---" later must not be mistaken for the opener.
	if p, scanned := check("a.md", "text\n---\nnot frontmatter: true\n---\n"); len(p) != 0 || scanned {
		t.Errorf("frontmatter must be at the very start: problems=%v scanned=%v", p, scanned)
	}
}

// A CRLF FILE IS A CHECKED FILE. The prefix test was `---\n`, so a file written with CRLF
// starts `---\r\n`, fails it, and is reported as having no frontmatter — silently skipped
// rather than flagged, while Claude Code's loader reads it fine.
//
// Measured (#323): an edit that rewrote two agent constitutions with CRLF dropped the count
// from 36 to 34 and the gate EXITED 0. Two constitutions stopped being checked and the run
// reported success. On Windows the trigger is ordinary — any editor that writes CRLF removes
// a file from this gate without a word.
func TestCRLFFrontmatterIsStillChecked(t *testing.T) {
	valid := "---\r\nname: agent\r\ndescription: does a thing\r\n---\r\n\r\nbody\r\n"
	problems, scanned := check("plugins/x/agents/a.md", valid)
	if !scanned {
		t.Fatal("a CRLF frontmatter block must be SCANNED; skipping it silently is how two constitutions left the count while the gate passed")
	}
	if len(problems) > 0 {
		t.Errorf("a valid CRLF block must not be reported as a problem: %v", problems)
	}

	// And the defects must still be caught THROUGH the CRLF, not merely tolerated.
	broken := "---\r\nname: agent\r\ndescription: has skills: embedded unquoted\r\n---\r\n\r\nbody\r\n"
	if p, _ := check("plugins/x/agents/b.md", broken); len(p) == 0 {
		t.Error("a CRLF file's defects must be caught too — normalizing line endings must not become a way of skipping the checks")
	}
}

// AN AGENT WITH NO BLOCK IS BROKEN, NOT PLAIN. It loads with empty metadata — no name, no
// tools, no skills — and runs anyway. Absence used to be indistinguishable from a clean board.
func TestAMandatoryFileWithNoFrontmatterFails(t *testing.T) {
	for _, f := range []string{"plugins/p/agents/a.md", "plugins/p/skills/s/SKILL.md"} {
		if !mustCarryFrontmatter(f) {
			t.Errorf("%s must be in the mandatory set", f)
		}
	}
	for _, f := range []string{"README.md", "plugins/p/README.md", "plugins/p/skills/s/references/r.md", "plugins/p/docs/d.md"} {
		if mustCarryFrontmatter(f) {
			t.Errorf("%s is ordinary markdown; demanding frontmatter of it would be noise", f)
		}
	}
}

// A SKILL'S NAME IS ITS SLASH COMMAND, so a name that drifts from the directory renames the
// command while the file still loads. Absent is refused too: nothing else would say so.
func TestASkillNameMustMatchItsDirectory(t *testing.T) {
	const f = "plugins/p/skills/doctor/SKILL.md"
	for _, tc := range []struct {
		block string
		want  string
	}{
		{"---\nname: doctor\ndescription: d\n---\n", ""},
		{"---\nname: doctors\ndescription: d\n---\n", "the slash command is `/p:doctors`, not `/p:doctor`"},
		{"---\ndescription: d\n---\n", "no `name`"},
	} {
		problems, _ := check(f, tc.block)
		got := fmt.Sprint(problems)
		if tc.want == "" && len(problems) > 0 {
			t.Errorf("a matching name must pass: %v", problems)
		}
		if tc.want != "" && !strings.Contains(got, tc.want) {
			t.Errorf("block %q: want a problem containing %q, got %v", tc.block, tc.want, problems)
		}
	}
	// Only a skill's own SKILL.md carries the contract; an agent has no directory to agree with.
	if p, _ := check("plugins/p/agents/doctor.md", "---\nname: other\ndescription: d\n---\n"); len(p) > 0 {
		t.Errorf("an agent is not held to a directory name: %v", p)
	}
}

// AN AGENT'S tools AND skills ARE SEQUENCES, and every tool name must belong to the target
// harness's tool registry (`agents/` -> Antigravity, `agents-claude/` -> Claude Code).
func TestAnAgentToolsFieldMustBeAList(t *testing.T) {
	const agyF = "plugins/p/agents/probe.md"
	const claudeF = "plugins/p/agents-claude/probe.md"
	if p, _ := check(agyF, "---\nname: probe\ndescription: d\ntools: [read_file, write_file, run_command]\nskills: [a, b]\n---\n"); len(p) > 0 {
		t.Errorf("valid Antigravity agent frontmatter must pass: %v", p)
	}
	if p, _ := check(claudeF, "---\nname: probe\ndescription: d\ntools: [Read, Write, Bash]\nskills: [a, b]\n---\n"); len(p) > 0 {
		t.Errorf("valid Claude agent frontmatter must pass: %v", p)
	}
	for _, tc := range []struct{ file, block, want string }{
		{agyF, "---\nname: probe\ndescription: d\ntools: read_file, write_file\n---\n", "`tools` must be a non-empty YAML sequence"},
		{agyF, "---\nname: probe\ndescription: d\ntools: []\n---\n", "`tools` must be a non-empty YAML sequence"},
		{agyF, "---\nname: probe\ndescription: d\ntools: [read_file, \"\"]\n---\n", "every entry in `tools`"},
		{agyF, "---\nname: probe\ndescription: d\nskills: a, b\n---\n", "`skills` must be a non-empty YAML sequence"},
		{agyF, "---\nname: probe\ndescription: d\ntools: [Read, Write, Bash]\n---\n", "not in Antigravity's tool registry"},
		{claudeF, "---\nname: probe\ndescription: d\ntools: [read_file, run_command]\n---\n", "not a known Claude Code tool"},
	} {
		p, _ := check(tc.file, tc.block)
		if got := fmt.Sprint(p); !strings.Contains(got, tc.want) {
			t.Errorf("%s block %q: want a problem containing %q, got %v", tc.file, tc.block, tc.want, p)
		}
	}
	// Only agents are held to it: a skill's own SKILL.md is not an agent definition.
	if p, _ := check("plugins/p/skills/s/SKILL.md", "---\nname: s\ndescription: d\ntools: Read, Write\n---\n"); len(p) > 0 {
		t.Errorf("a SKILL.md is not an agent and must not be held to the agent list rule: %v", p)
	}
}

func TestSkillVisibilityParityAndOperatorGuard(t *testing.T) {
	// Operator skill must stay visible.
	const op = "plugins/prosthetic-conscience/skills/doctor/SKILL.md"
	if p, _ := check(op, "---\nname: doctor\ndescription: d\n---\n"); len(p) > 0 {
		t.Errorf("visible operator skill must pass: %v", p)
	}
	for _, hidden := range []string{
		"---\nname: doctor\ndescription: d\ndisable-slash-command: true\nuser-invocable: false\n---\n",
		"---\nname: doctor\ndescription: d\ndisable-slash-command: true\n---\n",
		"---\nname: doctor\ndescription: d\nuser-invocable: false\n---\n",
	} {
		p, _ := check(op, hidden)
		if got := fmt.Sprint(p); !strings.Contains(got, "Everything that was a command is intended to be visible") {
			t.Errorf("hiding operator skill must be rejected with the operator guard message, got %v", p)
		}
	}

	// Internal procedural skill in a shipped plugin must carry both hiding flags.
	const proc = "plugins/prosthetic-conscience/skills/terse-communication/SKILL.md"
	if p, _ := check(proc, "---\nname: terse-communication\ndescription: d\ndisable-slash-command: true\nuser-invocable: false\n---\n"); len(p) > 0 {
		t.Errorf("properly hidden procedural skill must pass: %v", p)
	}
	for _, partial := range []string{
		"---\nname: terse-communication\ndescription: d\n---\n",
		"---\nname: terse-communication\ndescription: d\ndisable-slash-command: true\n---\n",
		"---\nname: terse-communication\ndescription: d\nuser-invocable: false\n---\n",
	} {
		p, _ := check(proc, partial)
		if got := fmt.Sprint(p); !strings.Contains(got, "must carry both `disable-slash-command: true`") {
			t.Errorf("unhidden or half-hidden procedural skill must fail, got %v", p)
		}
	}
}

func TestSkillBackgroundMustBeBoolean(t *testing.T) {
	const op = "plugins/prosthetic-conscience/skills/doctor/SKILL.md"
	for _, valid := range []string{
		"---\nname: doctor\ndescription: d\n---\n",
		"---\nname: doctor\ndescription: d\nbackground: false\n---\n",
		"---\nname: doctor\ndescription: d\nbackground: true\n---\n",
	} {
		if p, _ := check(op, valid); len(p) > 0 {
			t.Errorf("valid background block must pass (%q): %v", valid, p)
		}
	}
	for _, invalid := range []string{
		"---\nname: doctor\ndescription: d\nbackground: \"false\"\n---\n",
		"---\nname: doctor\ndescription: d\nbackground: 0\n---\n",
	} {
		p, _ := check(op, invalid)
		if got := fmt.Sprint(p); !strings.Contains(got, "`background` must be a YAML boolean") {
			t.Errorf("non-boolean background must fail (%q), got %v", invalid, p)
		}
	}
}
