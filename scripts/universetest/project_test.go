//go:build linux

package universetest

import (
	"os"
	"os/exec"
	"path/filepath"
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

// A universe's project is a consumer's. A client hands the instruction files of its working
// directory to every seat, so a project inside a checkout of this repository hands every seat this
// repository's developer rules. The project here holds this repository's commits through an
// alternates file, which is what a worktree or a clone of it holds, and which leaves the checkout
// under test untouched.
func TestRunAndShellRefuseThisRepositoryAsTheProject(t *testing.T) {
	u := newUniverse(t)
	src := u.projectRepo()
	common := gitIn(t, filepath.Dir(u.script), "rev-parse", "--path-format=absolute", "--git-common-dir")
	alternates := filepath.Join(src, ".git", "objects", "info", "alternates")
	if err := os.WriteFile(alternates, []byte(filepath.Join(common, "objects")+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	u.record("")
	for _, args := range [][]string{{"run", "--no-follow", topic}, {"shell"}} {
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

// Another repository is a consumer's own project, and a run starts in it.
func TestARunStartsInAProjectThatIsAnotherRepository(t *testing.T) {
	u := newUniverse(t)
	src := u.projectRepo()
	gitIn(t, src, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "a consumer's project")
	u.startDetached()
}
