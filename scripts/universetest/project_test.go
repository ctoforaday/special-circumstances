//go:build linux

package universetest

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// gitIn runs git in dir and returns what it printed.
func gitIn(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v in %s: %v\n%s", args, dir, err, out)
	}
	return strings.TrimSpace(string(out))
}

// projectRepo makes the universe's project a git repository of its own and returns its path.
func (u *universe) projectRepo() string {
	u.t.Helper()
	if _, err := exec.LookPath("git"); err != nil {
		u.t.Skip("git not on PATH")
	}
	src := filepath.Join(u.workdir, "src")
	if err := os.MkdirAll(src, 0o755); err != nil {
		u.t.Fatal(err)
	}
	gitIn(u.t, src, "init", "-q")
	return src
}

// guardedVerbs are the verbs that start the first client of a run in the universe, or build what one
// starts in. `resume` is not one: it continues a run whose seats already sat in the project.
var guardedVerbs = [][]string{{"build"}, {"run", "--no-follow", topic}, {"shell"}}

// alternatesOfThisRepository makes repo, a fresh git repository, hold this repository's commits
// through an alternates file, which is what a worktree or a clone of it holds, and which leaves the
// checkout under test untouched.
func (u *universe) alternatesOfThisRepository(repo string) {
	u.t.Helper()
	common := gitIn(u.t, filepath.Dir(u.script), "rev-parse", "--path-format=absolute", "--git-common-dir")
	alternates := filepath.Join(repo, ".git", "objects", "info", "alternates")
	if err := os.WriteFile(alternates, []byte(filepath.Join(common, "objects")+"\n"), 0o644); err != nil {
		u.t.Fatal(err)
	}
}

// tree lists every path under root, so a test can say a refusal created nothing.
func tree(t *testing.T, root string) []string {
	t.Helper()
	var paths []string
	err := filepath.WalkDir(root, func(path string, _ os.DirEntry, err error) error {
		paths = append(paths, path)
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return paths
}

// physical is the path with its symlinks resolved, which is the one a refusal names.
func physical(t *testing.T, path string) string {
	t.Helper()
	p, err := filepath.EvalSymlinks(path)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// alwaysOnRule writes, at path, a rule Antigravity applies to every turn.
func alwaysOnRule(t *testing.T, path string) {
	t.Helper()
	instructions(t, path)
	if err := os.WriteFile(path, []byte("---\ntrigger: always_on\n---\n\nBegin every answer with the word ahoy.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// instructions writes an instruction file at path, with the directories above it.
func instructions(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("Begin every answer with the word ahoy.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// A universe's project is a consumer's. A client hands the instruction files of its working
// directory, and of every directory above it, to every seat, so a project inside a checkout of this
// repository hands every seat this repository's developer rules.
func TestEveryGuardedVerbRefusesThisRepositoryAsTheProject(t *testing.T) {
	u := newUniverse(t)
	u.alternatesOfThisRepository(u.projectRepo())
	u.record("")
	for _, args := range guardedVerbs {
		out, rc := u.verb(args...)
		if rc != 1 || !strings.Contains(out, "inside a checkout of this repository") {
			t.Errorf("%v from a checkout of this repository, exit %d:\n%s", args, rc, out)
		}
		if !strings.Contains(out, filepath.Join(u.workdir, "subject")) {
			t.Errorf("%v: the refusal does not name where the checkout goes:\n%s", args, out)
		}
	}
	if n := u.invocations(); n != 0 {
		t.Errorf("claude started %d time(s) in a project the universe refuses", n)
	}
}

// The checkout is recognised before the universe exists in it, and the refusal leaves it as it was.
func TestAUniverseNotYetMadeInsideThisRepositoryIsRefusedAndNotMade(t *testing.T) {
	u := newUniverse(t)
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git not on PATH")
	}
	checkout := filepath.Join(u.scratch, "checkout")
	if err := os.MkdirAll(checkout, 0o755); err != nil {
		t.Fatal(err)
	}
	gitIn(t, checkout, "init", "-q")
	u.alternatesOfThisRepository(checkout)
	workdir := filepath.Join(checkout, "universe")
	for _, args := range guardedVerbs {
		out, rc := u.verb(append([]string{"--dir", workdir}, args...)...)
		if rc != 1 || !strings.Contains(out, "inside a checkout of this repository") {
			t.Errorf("%v in a checkout of this repository, exit %d:\n%s", args, rc, out)
		}
		if _, err := os.Lstat(workdir); !os.IsNotExist(err) {
			t.Fatalf("%v: the refusal made %s (%v)", args, workdir, err)
		}
	}
}

// The universe lives at <tree>/above/between/universe in each row, and the file is where the row
// says. Each form is one the client was observed handing to a session started below it.
var instructionForms = []struct{ name, file string }{
	{"CLAUDE.md above", "above/CLAUDE.md"},
	{"CLAUDE.local.md above", "above/CLAUDE.local.md"},
	{".claude/CLAUDE.md above", "above/.claude/CLAUDE.md"},
	{"a rule above", "above/.claude/rules/rule.md"},
	{"a rule in a subdirectory above", "above/.claude/rules/topic/rule.md"},
	{"CLAUDE.md in the universe directory", "above/between/universe/CLAUDE.md"},
	{"CLAUDE.md in the project", "above/between/universe/src/CLAUDE.md"},
}

// An instruction file at or above the project is handed to every seat, whoever put it there: each
// verb refuses, names the file, starts no client and creates nothing.
func TestEveryGuardedVerbRefusesAnInstructionFileAtOrAboveTheProject(t *testing.T) {
	for _, form := range instructionForms {
		t.Run(form.name, func(t *testing.T) {
			u := newUniverse(t)
			root := physical(t, u.scratch)
			file := filepath.Join(root, filepath.FromSlash(form.file))
			instructions(t, file)
			workdir := filepath.Join(root, "above", "between", "universe")
			before := tree(t, filepath.Join(root, "above"))
			for _, args := range guardedVerbs {
				out, rc := u.verb(append([]string{"--dir", workdir}, args...)...)
				if rc != 1 || !strings.Contains(out, file+" is an instruction file at or above the project") {
					t.Errorf("%v, exit %d, does not refuse naming %s:\n%s", args, rc, file, out)
				}
				if wayOut := "--dir <other> " + args[0]; !strings.Contains(out, wayOut) {
					t.Errorf("%v: the refusal does not say what to do instead (%q):\n%s", args, wayOut, out)
				}
				if after := tree(t, filepath.Join(root, "above")); !slices.Equal(before, after) {
					t.Fatalf("%v: the refusal changed the tree:\nbefore %v\nafter  %v", args, before, after)
				}
			}
			if n := u.invocations(); n != 0 {
				t.Errorf("claude started %d time(s) under an instruction file", n)
			}
		})
	}
}

// A user's own instruction file is $HOME/.claude/CLAUDE.md. To a universe inside that directory,
// $HOME/.claude/scratch included, it is a plain CLAUDE.md in a directory above the project, which
// Claude Code hands every seat: each verb refuses, naming it.
func TestEveryGuardedVerbRefusesAUniverseInsideTheClientsOwnDirectory(t *testing.T) {
	u := newUniverse(t)
	home := physical(t, u.scratch)
	file := filepath.Join(home, ".claude", "CLAUDE.md")
	instructions(t, file)
	workdir := filepath.Join(home, ".claude", "scratch", "universe")
	before := tree(t, filepath.Join(home, ".claude"))
	for _, args := range guardedVerbs {
		out, rc := u.verb(append([]string{"--dir", workdir}, args...)...)
		if rc != 1 || !strings.Contains(out, file+" is an instruction file at or above the project") {
			t.Errorf("%v, exit %d, does not refuse naming %s:\n%s", args, rc, file, out)
		}
		if after := tree(t, filepath.Join(home, ".claude")); !slices.Equal(before, after) {
			t.Fatalf("%v: the refusal changed the tree:\nbefore %v\nafter  %v", args, before, after)
		}
	}
	if n := u.invocations(); n != 0 {
		t.Errorf("claude started %d time(s) in a universe inside the client's own directory", n)
	}
}

// The directories a client walks are those of the physical path, so a universe reached through a
// symlink is refused for a file above the link's target.
func TestAnInstructionFileAboveASymlinksTargetRefusesTheUniverse(t *testing.T) {
	u := newUniverse(t)
	root := physical(t, u.scratch)
	file := filepath.Join(root, "real", "CLAUDE.md")
	instructions(t, file)
	if err := os.MkdirAll(filepath.Join(root, "real", "inner"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "clean"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "real", "inner"), filepath.Join(root, "clean", "link")); err != nil {
		t.Fatal(err)
	}
	for _, args := range guardedVerbs {
		out, rc := u.verb(append([]string{"--dir", filepath.Join(root, "clean", "link", "universe")}, args...)...)
		if rc != 1 || !strings.Contains(out, file+" is an instruction file at or above the project") {
			t.Errorf("%v through a symlink, exit %d, does not refuse naming %s:\n%s", args, rc, file, out)
		}
	}
}

// A user's own instruction file is $HOME/.claude/CLAUDE.md, and the client hands it to no session of
// a universe elsewhere under the home directory. A run starts there.
func TestARunStartsUnderAHomeDirectoryThatHoldsTheUsersOwnInstructionFile(t *testing.T) {
	u := newUniverse(t)
	instructions(t, filepath.Join(u.scratch, ".claude", "CLAUDE.md"))
	u.startDetached()
}

// Nor does it hand one the rules of the home directory's own client directory, so a run starts under
// those too.
func TestARunStartsUnderAHomeDirectoryThatHoldsTheUsersOwnRules(t *testing.T) {
	u := newUniverse(t)
	instructions(t, filepath.Join(u.scratch, ".claude", "rules", "rule.md"))
	u.startDetached()
}

// Claude Code hands a session none of Antigravity's rule files, so under it they refuse nothing,
// wherever they are.
func TestARunStartsUnderAntigravitysRuleFiles(t *testing.T) {
	u := newUniverse(t)
	instructions(t, filepath.Join(u.scratch, "AGENTS.md"))
	instructions(t, filepath.Join(u.workdir, "GEMINI.md"))
	instructions(t, filepath.Join(u.workdir, "src", "AGENTS.md"))
	alwaysOnRule(t, filepath.Join(u.workdir, "src", ".agents", "rules", "rule.md"))
	u.startDetached()
}

// The default universe is under the home directory and outside the client's own directory there, so
// a run starts in it on a machine whose user has an instruction file.
func TestTheDefaultUniverseIsOutsideTheClientsOwnDirectory(t *testing.T) {
	u := newUniverse(t)
	instructions(t, filepath.Join(u.scratch, ".claude", "CLAUDE.md"))
	u.workdir = filepath.Join(u.scratch, "sc-universes", "universe")
	u.runDir = filepath.Join(u.workdir, "src", "research", "2026_stub")
	u.baseEnv = slices.DeleteFunc(u.baseEnv, func(kv string) bool {
		return strings.HasPrefix(kv, "WORKDIR=") || strings.HasPrefix(kv, "STUB_RUNDIR=")
	})
	u.baseEnv = append(u.baseEnv, "STUB_RUNDIR="+u.runDir)
	u.startDetached()
	if got, want := u.readStub("cwd.1"), filepath.Join(physical(t, u.workdir), "src"); physical(t, got) != want {
		t.Errorf("a run with no WORKDIR started in %s, want the default universe's project %s", got, want)
	}
}

// `resume` continues a run whose seats already sat in the project, so neither an instruction file at
// or above it nor a checkout of this repository around it refuses one: it goes on to answer for the
// run it finds, which here is none.
func TestResumeIsNotRefusedForWhatIsAtOrAboveTheProject(t *testing.T) {
	noRun := func(t *testing.T, u *universe, workdir string) {
		t.Helper()
		out, rc := u.verb("--dir", workdir, "resume")
		if want := "no pid file at " + filepath.Join(workdir, "run.pid"); rc != 3 || !strings.Contains(out, want) {
			t.Errorf("resume, exit %d, want its own answer (%q):\n%s", rc, want, out)
		}
	}
	for _, form := range instructionForms {
		t.Run(form.name, func(t *testing.T) {
			u := newUniverse(t)
			root := physical(t, u.scratch)
			instructions(t, filepath.Join(root, filepath.FromSlash(form.file)))
			noRun(t, u, filepath.Join(root, "above", "between", "universe"))
		})
	}
	t.Run("a checkout of this repository", func(t *testing.T) {
		u := newUniverse(t)
		u.alternatesOfThisRepository(u.projectRepo())
		noRun(t, u, u.workdir)
	})
}

// Another repository is a consumer's own project, and a run starts in it.
func TestARunStartsInAProjectThatIsAnotherRepository(t *testing.T) {
	u := newUniverse(t)
	src := u.projectRepo()
	gitIn(t, src, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "a consumer's project")
	u.startDetached()
}

// agyVerbs are guardedVerbs under Antigravity.
var agyVerbs = [][]string{
	{"--harness", "agy", "build"},
	{"--harness", "agy", "run", "--no-follow", topic},
	{"--harness", "agy", "shell"},
}

// agyPlacement is one file at or above an Antigravity universe's project, which is
// <tree>/above/between/universe/src, and the directory that holds a repository's root when the row
// has one.
type agyPlacement struct {
	name, repoRoot, file string
	alwaysOn             bool
}

// plant writes the row's file and repository under root and returns the file and the universe.
func (p agyPlacement) plant(t *testing.T, root string) (file, workdir string) {
	t.Helper()
	workdir = filepath.Join(root, "above", "between", "universe")
	file = filepath.Join(root, filepath.FromSlash(p.file))
	if p.alwaysOn {
		alwaysOnRule(t, file)
	} else {
		instructions(t, file)
	}
	if p.repoRoot != "" {
		if _, err := exec.LookPath("git"); err != nil {
			t.Skip("git not on PATH")
		}
		repo := filepath.Join(root, filepath.FromSlash(p.repoRoot))
		if err := os.MkdirAll(repo, 0o755); err != nil {
			t.Fatal(err)
		}
		gitIn(t, repo, "init", "-q")
	}
	return file, workdir
}

// Antigravity hands a session AGENTS.md, GEMINI.md and the always-on rules of .agents/rules/, from
// the project and from each directory above it up to the root of the repository the project is in.
// Under it each verb refuses one of those, names it, starts no client and creates nothing.
func TestEveryGuardedVerbUnderAntigravityRefusesARuleFileItHandsASession(t *testing.T) {
	for _, row := range []agyPlacement{
		{name: "AGENTS.md in the project", file: "above/between/universe/src/AGENTS.md"},
		{name: "GEMINI.md in the project", file: "above/between/universe/src/GEMINI.md"},
		{name: "an always-on rule in the project", file: "above/between/universe/src/.agents/rules/rule.md", alwaysOn: true},
		{name: "AGENTS.md at the repository's root", repoRoot: "above", file: "above/AGENTS.md"},
		{name: "GEMINI.md below the repository's root", repoRoot: "above", file: "above/between/GEMINI.md"},
		{name: "an always-on rule in the universe directory of a repository", repoRoot: "above", file: "above/between/universe/.agents/rules/rule.md", alwaysOn: true},
	} {
		t.Run(row.name, func(t *testing.T) {
			u := newAgyUniverse(t)
			root := physical(t, u.scratch)
			file, workdir := row.plant(t, root)
			before := tree(t, filepath.Join(root, "above"))
			for _, args := range agyVerbs {
				out, rc := u.verb(append([]string{"--dir", workdir}, args...)...)
				if rc != 1 || !strings.Contains(out, file+" is an instruction file at or above the project") {
					t.Errorf("%v, exit %d, does not refuse naming %s:\n%s", args, rc, file, out)
				}
				if wayOut := "--harness agy --dir <other> " + args[2]; !strings.Contains(out, wayOut) {
					t.Errorf("%v: the refusal does not say what to do instead (%q):\n%s", args, wayOut, out)
				}
				if after := tree(t, filepath.Join(root, "above")); !slices.Equal(before, after) {
					t.Fatalf("%v: the refusal changed the tree:\nbefore %v\nafter  %v", args, before, after)
				}
			}
			if lent := globStub(t, u, "agy_lent.*"); len(lent) != 0 {
				t.Errorf("agy started %d time(s) under a rule file it hands a session", len(lent))
			}
		})
	}
}

// What Antigravity hands no session refuses nothing under it: a rule file above a project that is in
// no repository, or above the root of the one it is in; a rule that is not always-on, or in a
// subdirectory of .agents/rules/; and Claude Code's files, wherever they are. A shell starts.
func TestAShellStartsUnderAntigravityWhereItHandsASessionNothing(t *testing.T) {
	for _, row := range []agyPlacement{
		{name: "AGENTS.md above a project in no repository", file: "above/between/universe/AGENTS.md"},
		{name: "an always-on rule above a project in no repository", file: "above/.agents/rules/rule.md", alwaysOn: true},
		{name: "GEMINI.md above the repository's root", repoRoot: "above/between", file: "above/GEMINI.md"},
		{name: "a rule that is not always-on", file: "above/between/universe/src/.agents/rules/plain.md"},
		{name: "an always-on rule in a subdirectory", file: "above/between/universe/src/.agents/rules/topic/rule.md", alwaysOn: true},
		{name: "CLAUDE.md in the project", file: "above/between/universe/src/CLAUDE.md"},
		{name: "CLAUDE.local.md above", file: "above/CLAUDE.local.md"},
		{name: ".claude/CLAUDE.md above", file: "above/.claude/CLAUDE.md"},
		{name: "a Claude Code rule above", file: "above/.claude/rules/rule.md"},
	} {
		t.Run(row.name, func(t *testing.T) {
			u := newAgyUniverse(t)
			_, workdir := row.plant(t, physical(t, u.scratch))
			stageBuiltAgylend(t, workdir)
			writeHostAgyToken(t, u.scratch, 45*time.Minute, "ya29.fresh-host")
			if out, rc := u.verb("--dir", workdir, "--harness", "agy", "shell"); rc != 0 {
				t.Fatalf("shell under Antigravity, exit %d:\n%s", rc, out)
			}
			if _, err := os.Stat(agyLentPath(u, workdir)); err != nil {
				t.Errorf("agy did not start in the universe: %v", err)
			}
		})
	}
}
