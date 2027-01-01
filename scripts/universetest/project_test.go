//go:build linux

package universetest

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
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

// clientVerbs are the verbs that start a client in the universe, or build what one starts in.
var clientVerbs = [][]string{{"build"}, {"run", "--no-follow", topic}, {"resume"}, {"shell"}}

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
func TestEveryClientVerbRefusesThisRepositoryAsTheProject(t *testing.T) {
	u := newUniverse(t)
	u.alternatesOfThisRepository(u.projectRepo())
	u.record("")
	for _, args := range clientVerbs {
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
	for _, args := range clientVerbs {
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
func TestEveryClientVerbRefusesAnInstructionFileAtOrAboveTheProject(t *testing.T) {
	for _, form := range instructionForms {
		t.Run(form.name, func(t *testing.T) {
			u := newUniverse(t)
			root := physical(t, u.scratch)
			file := filepath.Join(root, filepath.FromSlash(form.file))
			instructions(t, file)
			workdir := filepath.Join(root, "above", "between", "universe")
			before := tree(t, filepath.Join(root, "above"))
			for _, args := range clientVerbs {
				out, rc := u.verb(append([]string{"--dir", workdir}, args...)...)
				if rc != 1 || !strings.Contains(out, file+" is an instruction file at or above the project") {
					t.Errorf("%v, exit %d, does not refuse naming %s:\n%s", args, rc, file, out)
				}
				wayOut := "--dir <other> " + args[0]
				if args[0] == "resume" {
					wayOut = "resumed only with that file gone"
				}
				if !strings.Contains(out, wayOut) {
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
	for _, args := range clientVerbs {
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

// The home directory's .claude/rules/ is not covered: what the client does with a rule there is not
// tested, so one refuses nothing.
func TestARuleInTheHomeDirectorysOwnClientDirectoryRefusesNothing(t *testing.T) {
	u := newUniverse(t)
	instructions(t, filepath.Join(u.scratch, ".claude", "rules", "rule.md"))
	out, rc := u.verb("resume")
	if want := "no pid file at " + filepath.Join(u.workdir, "run.pid"); rc != 3 || !strings.Contains(out, want) {
		t.Errorf("resume under a home directory with a rule of the user's, exit %d, want %q:\n%s", rc, want, out)
	}
}

// The default universe is under the home directory and outside the client's own directory there, so
// it passes the refusal on a machine whose user has an instruction file; `resume` then answers for the
// universe it found, which names the default.
func TestTheDefaultUniverseIsOutsideTheClientsOwnDirectory(t *testing.T) {
	u := newUniverse(t)
	instructions(t, filepath.Join(u.scratch, ".claude", "CLAUDE.md"))
	u.baseEnv = slices.DeleteFunc(u.baseEnv, func(kv string) bool { return strings.HasPrefix(kv, "WORKDIR=") })
	out, rc := u.verb("resume")
	want := "no pid file at " + filepath.Join(u.scratch, "sc-universes", "universe", "run.pid")
	if rc != 3 || !strings.Contains(out, want) {
		t.Errorf("resume with no WORKDIR, exit %d, want the default universe (%q):\n%s", rc, want, out)
	}
}

// Another repository is a consumer's own project, and a run starts in it.
func TestARunStartsInAProjectThatIsAnotherRepository(t *testing.T) {
	u := newUniverse(t)
	src := u.projectRepo()
	gitIn(t, src, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "a consumer's project")
	u.startDetached()
}
