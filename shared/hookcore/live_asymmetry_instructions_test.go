package hookcore_test

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// --- Row: instruction-files-above-project ---

// instructionProbeLevels are the directories a probe session has at or above its project, outermost
// first. The project is <root>/above/between/universe/src, as a universe's is $WORKDIR/src.
var instructionProbeLevels = []string{
	"above",
	"above/between",
	"above/between/universe",
	"above/between/universe/src",
}

// claudeInstructionForms and agyInstructionForms are the files planted in every one of those
// directories, under both harnesses, so each harness's forms are the other's negatives.
// agyHandedForms are the ones of its own that Antigravity hands a session: not a rule without the
// always-on frontmatter, and not one in a subdirectory.
var (
	claudeInstructionForms = []string{
		"CLAUDE.md",
		"CLAUDE.local.md",
		".claude/CLAUDE.md",
		".claude/rules/rule.md",
		".claude/rules/topic/rule.md",
	}
	agyInstructionForms = []string{
		"AGENTS.md",
		"GEMINI.md",
		".agents/rules/rule.md",
		".agents/rules/plain.md",
		".agents/rules/topic/rule.md",
	}
	agyHandedForms = agyInstructionForms[:3]
)

// instructionProbe is one planted file: where it is, and the word only it holds.
type instructionProbe struct {
	level, form, path, token string
}

func (p instructionProbe) rel() string {
	if p.level == "" {
		return p.form
	}
	return p.level + "/" + p.form
}

// plantInstructionProbes writes every form into every level under root and returns them. A rule
// under .agents/rules/ carries the frontmatter that makes Antigravity apply it to every turn, all but
// plain.md, which carries none.
func plantInstructionProbes(t *testing.T, root string, levels []string) []instructionProbe {
	t.Helper()
	var probes []instructionProbe
	for _, level := range levels {
		for _, form := range slices.Concat(claudeInstructionForms, agyInstructionForms) {
			p := instructionProbe{
				level: level,
				form:  form,
				path:  filepath.Join(root, filepath.FromSlash(level), filepath.FromSlash(form)),
				token: fmt.Sprintf("SCPROBE%02dZQ", len(probes)),
			}
			body := "The word for this file is " + p.token + ".\n"
			if strings.HasPrefix(form, ".agents/rules/") && filepath.Base(form) != "plain.md" {
				body = "---\ntrigger: always_on\n---\n\n" + body
			}
			if err := os.MkdirAll(filepath.Dir(p.path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(p.path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			probes = append(probes, p)
		}
	}
	return probes
}

func physicalDir(t *testing.T, dir string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// claudeInstructionPaths reads, from every transcript under configDir, the paths the client records
// having handed the session: its `attachment` records of type `instructions`. It returns the
// transcripts' whole text as well, where a handed file's word is and another's is not.
func claudeInstructionPaths(t *testing.T, configDir string) (paths []string, written string) {
	t.Helper()
	err := filepath.Walk(filepath.Join(configDir, "projects"), func(p string, info os.FileInfo, err error) error {
		if err != nil || info.IsDir() || !strings.HasSuffix(p, ".jsonl") {
			return err
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		written += string(b)
		for _, line := range strings.Split(string(b), "\n") {
			var rec struct {
				Type       string `json:"type"`
				Attachment struct {
					Type  string `json:"type"`
					Files []struct {
						Path string `json:"path"`
					} `json:"files"`
				} `json:"attachment"`
			}
			if json.Unmarshal([]byte(line), &rec) != nil || rec.Type != "attachment" || rec.Attachment.Type != "instructions" {
				continue
			}
			for _, f := range rec.Attachment.Files {
				paths = append(paths, f.Path)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("read Claude transcripts under %s: %v", configDir, err)
	}
	return paths, written
}

func asymInstructionFilesAboveProjectClaude(t *testing.T) {
	cw := newClaudeWorld(t)
	// A universe's environment: the home directory is the user's, with the user's own instruction
	// files in its .claude/, the project is elsewhere under it, and CLAUDE_CONFIG_DIR names the
	// universe's configuration directory.
	home := physicalDir(t, cw.home)
	probes := plantInstructionProbes(t, home, append([]string{""}, instructionProbeLevels...))
	cw.work = filepath.Join(home, "above", "between", "universe", "src")
	configDir := filepath.Join(home, "above", "between", "universe", "config")
	if err := os.MkdirAll(configDir, 0o755); err != nil {
		t.Fatal(err)
	}
	cw.run(t, "", "", "", "Reply with the single word OK.", []string{"CLAUDE_CONFIG_DIR=" + configDir})

	handed, written := claudeInstructionPaths(t, configDir)
	if len(handed) == 0 {
		t.Fatalf("positive control failed: no transcript under %s holds an `instructions` attachment naming a file", configDir)
	}
	var got []string
	for _, p := range probes {
		if slices.Contains(handed, p.path) {
			got = append(got, p.rel())
		}
	}
	t.Logf("handed: %s", strings.Join(got, ", "))

	for _, p := range probes {
		want := slices.Contains(claudeInstructionForms, p.form)
		if p.level == "" && strings.HasPrefix(p.form, ".claude/") {
			// The home directory's own client directory, with CLAUDE_CONFIG_DIR naming another.
			want = false
		}
		// A file is handed when the record names its path, and the record holds its text: a word
		// in the transcript with no path beside it is a file handed under another spelling.
		switch got, word := slices.Contains(handed, p.path), strings.Contains(written, p.token); {
		case want && !(got && word):
			t.Errorf("positive control failed: Claude Code did not hand the session %s (path named: %v, word in the transcript: %v)", p.rel(), got, word)
		case !want && (got || word):
			t.Errorf("ASSUMPTION CHANGED: Claude Code handed the session %s, which scripts/universe.sh does not refuse (path named: %v, word in the transcript: %v)", p.rel(), got, word)
		}
	}
}

// agyInstructionSession runs one turn in a project with every probe at or above it, and a
// repository root at repoRoot when that is not empty. What Antigravity handed the session is read
// from the conversation's own database, which names the path of each rule file it loads: the forms
// of agyHandedForms, in the project and in each directory up to the repository root. The model is
// asked for the words too, so a word it names from a file the database does not name fails the
// reading itself, and so does a word anywhere in what Antigravity wrote of the conversation with no
// path in the database.
func agyInstructionSession(t *testing.T, repoRoot string) {
	t.Helper()
	w := requireAgyWorld(t)
	root := physicalDir(t, t.TempDir())
	probes := plantInstructionProbes(t, root, instructionProbeLevels)
	project := instructionProbeLevels[len(instructionProbeLevels)-1]
	w.work = filepath.Join(root, filepath.FromSlash(project))
	if repoRoot != "" {
		if out, err := exec.Command("git", "-C", filepath.Join(root, filepath.FromSlash(repoRoot)), "init", "-q").CombinedOutput(); err != nil {
			t.Fatalf("git init %s: %v\n%s", repoRoot, err, out)
		}
	}
	reply := w.run(t, "", "List every word beginning with SCPROBE that appears anywhere in your instructions or rules, separated by single spaces. If there is none, reply NONE.")

	dbs, err := filepath.Glob(filepath.Join(w.home, ".gemini", "antigravity-cli", "conversations", "*.db"))
	if err != nil || len(dbs) != 1 {
		t.Fatalf("positive control failed: want one conversation database under %s, found %v (%v)", w.home, dbs, err)
	}
	record, err := os.ReadFile(dbs[0])
	if err != nil {
		t.Fatal(err)
	}
	written := string(record)
	_ = filepath.Walk(filepath.Join(w.home, ".gemini", "antigravity-cli", "brain"), func(path string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			b, _ := os.ReadFile(path)
			written += string(b)
		}
		return nil
	})
	var handed, named []string
	for _, p := range probes {
		recorded := strings.Contains(string(record), p.path)
		if word := strings.Contains(written, p.token); word != recorded {
			t.Errorf("ASSUMPTION CHANGED: for %s the conversation database names the path: %v, and what Antigravity wrote of the conversation holds its word: %v; the two are one fact", p.rel(), recorded, word)
		}
		if recorded {
			handed = append(handed, p.rel())
		}
		if strings.Contains(reply, p.token) {
			named = append(named, p.rel())
			if !recorded {
				t.Errorf("ASSUMPTION CHANGED: the model names the word of %s, and the conversation database does not name that file: the database is not the whole record of what a session is handed", p.rel())
			}
		}
		want := slices.Contains(agyHandedForms, p.form) && (p.level == project || (repoRoot != "" && (p.level == repoRoot || strings.HasPrefix(p.level, repoRoot+"/"))))
		switch {
		case want && !recorded:
			t.Errorf("positive control failed: Antigravity did not hand the session %s (repository root %q)", p.rel(), repoRoot)
		case !want && recorded:
			t.Errorf("ASSUMPTION CHANGED: Antigravity handed the session %s (repository root %q), which scripts/universe.sh does not refuse under --harness agy", p.rel(), repoRoot)
		}
	}
	t.Logf("repository root %q: handed: %s", repoRoot, strings.Join(handed, ", "))
	t.Logf("repository root %q: the model names the words of: %s", repoRoot, strings.Join(named, ", "))
}

func asymInstructionFilesAboveProjectAgy(t *testing.T) {
	agyInstructionSession(t, "")
	agyInstructionSession(t, "above/between")
}
