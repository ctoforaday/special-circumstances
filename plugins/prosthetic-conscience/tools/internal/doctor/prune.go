package doctor

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// pruneLibexec is -fix's half of the prune: it runs `fetch-bin.sh prune` for this plugin and for
// every sibling of this suite the doctor inspects, and returns what each said, removals and
// refusals both. The rule and the list of files a release installs are each plugin's own
// fetch-bin.sh's, so the doctor holds no second copy, and a plugin whose ASSETS another release
// wrote is judged by that release's reader. The doctor adds only which plugins to ask: none that
// another publisher owns, and none reached through a symlink.
func pruneLibexec(root string) []string {
	var out []string
	refs := append([]pluginRef{{Root: root}}, siblingPluginRoots(root)...)
	suite := lazy(suitePluginNames)
	for i, ref := range refs {
		script := filepath.Join(ref.Root, "hooks", "fetch-bin.sh")
		lib := filepath.Join(ref.Root, execDir)
		if _, err := os.Lstat(lib); err != nil {
			continue
		}
		if _, err := os.Stat(script); err != nil {
			continue // nothing installs a release here
		}
		if i > 0 {
			names, err := suite()
			if err != nil {
				out = append(out, fmt.Sprintf("%s: removed nothing — whether it is this suite's plugin is not measured: %v", lib, err))
				continue
			}
			if !names[ref.Name] {
				continue
			}
		}
		if why := reachedThroughSymlink(ref.Root); why != "" {
			out = append(out, fmt.Sprintf("%s: removed nothing — %s, and doctor --fix removes nothing through a symlink", lib, why))
			continue
		}
		cmd := exec.Command("sh", script, "prune")
		cmd.Env = append(os.Environ(), "CLAUDE_PLUGIN_ROOT="+ref.Root)
		said, err := cmd.CombinedOutput()
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() == 2 {
			out = append(out, fmt.Sprintf("%s: removed nothing — this release's fetch-bin.sh has no prune", lib))
			continue
		}
		for _, line := range strings.Split(strings.TrimSpace(string(said)), "\n") {
			if line != "" {
				out = append(out, line)
			}
		}
		if err != nil {
			out = append(out, fmt.Sprintf("%s: pruning failed: %v", lib, err))
		}
	}
	return out
}
