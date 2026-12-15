package doctor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ctoforaday/special-circumstances/shared/agydaemon"
)

// execDir is the folder under a plugin root that holds its binaries. Every caller runs them by
// path from here: no binary is on PATH, and claude.ai and Cowork refuse a plugin with files in a
// top-level bin/.
const execDir = "libexec"

// strayKind is what the doctor makes of a stray bin/: whether -fix removes it, and if not, why.
type strayKind int

const (
	strayRemove         strayKind = iota // nothing reads it; -fix removes it
	strayThroughSymlink                  // its plugin root is reached through a symlink
	strayBinIsSymlink                    // bin itself is a symlink
	strayDropInRuns                      // the Antigravity daemon's drop-in runs a program inside it
	strayNotMeasured                     // whose it is, or what reads it, could not be read
)

// strayBin is one stray bin/ and the verdict on it; Reason says why -fix leaves it, and is "" for
// strayRemove.
type strayBin struct {
	Dir    string
	Kind   strayKind
	Reason string
}

// strayBins lists a top-level bin/ under this plugin's root and under every sibling root of this
// suite's plugins the doctor inspects, where that root's hooks run their binaries from libexec/.
// Such a plugin reads nothing from bin/, so one that exists anyway holds binaries a bare name
// reaches: Claude Code and Antigravity both put a plugin's bin/ on the agent shell's PATH, and
// claude.ai and Cowork refuse a plugin that has one. A root whose hooks name no libexec/ binary is
// a release this rule does not describe, and its bin/ is left to that release.
//
// A sibling is this suite's when the marketplace manifest names it: a plugins directory holds
// other publishers' plugins too, and their bin/ is theirs, so it is neither reported nor removed.
// -fix removes nothing reached through a symlink, at the root or at bin itself, and no bin/ that
// holds the program the Antigravity daemon's drop-in runs.
func strayBins(root string) []strayBin {
	type candidate struct {
		ref     pluginRef
		sibling bool
	}
	cands := []candidate{{ref: pluginRef{Root: root}}}
	for _, ref := range siblingPluginRoots(root) {
		cands = append(cands, candidate{ref: ref, sibling: true})
	}
	suite := lazy(suitePluginNames)
	wake := lazy(readDaemonWake)
	var out []strayBin
	for _, c := range cands {
		r := c.ref.Root
		dir := filepath.Join(r, "bin")
		if _, err := os.Lstat(dir); err != nil || !hooksRunFromExecDir(r) {
			continue
		}
		if c.sibling {
			names, err := suite()
			if err != nil {
				out = append(out, strayBin{dir, strayNotMeasured, fmt.Sprintf("whether %s is this suite's plugin is not measured: %v", r, err)})
				continue
			}
			if !names[c.ref.Name] {
				continue
			}
		}
		out = append(out, classifyStrayBin(r, dir, wake))
	}
	return out
}

// classifyStrayBin judges one stray bin/ of this suite's plugin root r.
func classifyStrayBin(r, dir string, wake func() (daemonWake, error)) strayBin {
	if why := reachedThroughSymlink(r); why != "" {
		return strayBin{dir, strayThroughSymlink, why + ", and doctor --fix removes nothing through a symlink; remove it by hand if it is this suite's"}
	}
	if fi, err := os.Lstat(dir); err == nil && fi.Mode()&fs.ModeSymlink != 0 {
		target, _ := os.Readlink(dir)
		return strayBin{dir, strayBinIsSymlink, fmt.Sprintf("it is a symlink to %s, and doctor --fix follows none; remove the link by hand", target)}
	}
	w, err := wake()
	if err != nil {
		return strayBin{dir, strayNotMeasured, fmt.Sprintf("the Antigravity daemon's drop-in is not measured (%v), and a drop-in can run a program from this bin/", err)}
	}
	if w.program != "" && pathWithin(w.program, dir) {
		fix := filepath.Join(r, execDir, filepath.Base(w.program))
		return strayBin{dir, strayDropInRuns, fmt.Sprintf("the Antigravity daemon's drop-in %s runs %s agy-wake after each daemon start, so removing this bin/ would end every wake without a word. The remedy, with the human's agreement: run %s agy-provision, which rewrites the drop-in with its libexec/ path, then the daemon restart it prints; doctor --fix then removes this bin/", w.dropIn, w.program, fix)}
	}
	return strayBin{Dir: dir, Kind: strayRemove}
}

// lazy calls f at most once, on first use, and returns its result every time.
func lazy[T any](f func() (T, error)) func() (T, error) {
	var (
		done bool
		v    T
		err  error
	)
	return func() (T, error) {
		if !done {
			v, err = f()
			done = true
		}
		return v, err
	}
}

// suitePluginNames is the set of plugins the marketplace manifest names: this suite's plugins.
func suitePluginNames() (map[string]bool, error) {
	data, err := readMarketplaceManifest(findMarketplaceRepo())
	if err != nil {
		return nil, fmt.Errorf("cannot read .claude-plugin/marketplace.json (%w)", err)
	}
	var m marketplaceManifest
	if err := json.Unmarshal(data, &m); err != nil {
		return nil, fmt.Errorf("malformed .claude-plugin/marketplace.json (%w)", err)
	}
	if m.Name != marketplaceName {
		return nil, fmt.Errorf("the .claude-plugin/marketplace.json found is the %q marketplace's, not %s's", m.Name, marketplaceName)
	}
	pins, err := parseMarketplacePins(data)
	if err != nil {
		return nil, fmt.Errorf("malformed .claude-plugin/marketplace.json (%w)", err)
	}
	names := make(map[string]bool, len(pins))
	for _, p := range pins {
		names[p.Name] = true
	}
	return names, nil
}

// pluginContainer is the directory a plugin root's layout puts it in: <dir>/<plugin> in a flat
// plugins directory, <dir>/<plugin>/<version> in a versioned cache.
func pluginContainer(root string) string {
	if isSemver(filepath.Base(root)) {
		return filepath.Dir(filepath.Dir(root))
	}
	return filepath.Dir(root)
}

// reachedThroughSymlink says how a plugin root resolves outside its container, or "" when every
// step from the container down to it is a real directory.
func reachedThroughSymlink(root string) string {
	container := pluginContainer(root)
	rc, err := filepath.EvalSymlinks(container)
	if err != nil {
		return fmt.Sprintf("its plugins directory %s cannot be resolved (%v)", container, err)
	}
	rr, err := filepath.EvalSymlinks(root)
	if err != nil {
		return fmt.Sprintf("its plugin root %s cannot be resolved (%v)", root, err)
	}
	rel, err := filepath.Rel(container, root)
	if err != nil || filepath.Join(rc, rel) != rr {
		return fmt.Sprintf("its plugin root %s resolves to %s, not to the directory of that name under %s", root, rr, container)
	}
	return ""
}

// pathWithin reports whether path lies inside dir, as written or as resolved.
func pathWithin(path, dir string) bool {
	within := func(p, d string) bool {
		rel, err := filepath.Rel(d, p)
		return err == nil && rel != "." && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	if within(filepath.Clean(path), filepath.Clean(dir)) {
		return true
	}
	rp, err1 := filepath.EvalSymlinks(path)
	rd, err2 := filepath.EvalSymlinks(dir)
	return err1 == nil && err2 == nil && within(rp, rd)
}

// daemonWake is the program the Antigravity daemon's drop-in runs agy-wake with, and the drop-in's
// path; both are "" when no drop-in is provisioned.
type daemonWake struct {
	program, dropIn string
}

// dropInGOOS is the platform whose drop-in the doctor reads: agy-provision writes one on Linux
// only. Tests set it so every platform runs both arms.
var dropInGOOS = runtime.GOOS

// readDaemonWake reads the drop-in gray-area's agy-provision writes, at the path agydaemon
// defines. No drop-in is no program; a drop-in that cannot be read, or holds no agy-wake line, is
// an error, never an empty answer.
func readDaemonWake() (daemonWake, error) {
	if dropInGOOS != "linux" {
		return daemonWake{}, nil
	}
	if why := agydaemon.FilesElsewhere(os.Getenv); why != "" {
		return daemonWake{}, errors.New(why)
	}
	cfg := agydaemon.ConfigDir()
	if cfg == "" {
		return daemonWake{}, errors.New("no configuration directory resolves")
	}
	dropIn := filepath.Join(agydaemon.DropInDir(cfg), agydaemon.DropInName)
	b, err := os.ReadFile(dropIn)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return daemonWake{}, nil
	case err != nil:
		return daemonWake{}, fmt.Errorf("%s cannot be read: %v", dropIn, err)
	}
	program, ok := agydaemon.WakeProgram(string(b))
	if !ok {
		return daemonWake{}, fmt.Errorf("%s holds no %s<program>%s<file> line", dropIn, agydaemon.WakeLine, agydaemon.WakeArgs)
	}
	return daemonWake{program: program, dropIn: dropIn}, nil
}

// hooksRunFromExecDir reports whether either of a plugin root's hooks.json files runs a binary
// from its libexec/.
func hooksRunFromExecDir(root string) bool {
	for _, rel := range []string{filepath.Join(".claude-plugin", "hooks.json"), "hooks.json"} {
		data, err := os.ReadFile(filepath.Join(root, rel))
		if err == nil && (bytes.Contains(data, []byte("${CLAUDE_PLUGIN_ROOT}/"+execDir+"/")) || bytes.Contains(data, []byte("$R/"+execDir+"/"))) {
			return true
		}
	}
	return false
}

// strayBinWarnings reports each stray bin/; a warning makes the verdict DEGRADED.
func strayBinWarnings(root string) []string {
	var out []string
	for _, s := range strayBins(root) {
		switch s.Kind {
		case strayRemove:
			out = append(out, fmt.Sprintf("STRAY BIN: %s exists, and nothing in the suite reads it — its hooks and skills run binaries from %s/. The harness puts it on the agent shell's PATH, where a bare name reaches whatever it holds, and claude.ai and Cowork refuse a plugin that has one; doctor --fix removes it.", s.Dir, execDir))
		case strayNotMeasured:
			out = append(out, fmt.Sprintf("STRAY BIN NOT MEASURED: %s exists, and doctor --fix leaves it: %s.", s.Dir, s.Reason))
		default:
			out = append(out, fmt.Sprintf("STRAY BIN KEPT: %s exists, and doctor --fix leaves it: %s.", s.Dir, s.Reason))
		}
	}
	return out
}

// removeStrayBinDirs is -fix's half: it removes each stray bin/ strayBins judges removable, and
// says what it did with every one.
func removeStrayBinDirs(root string) []string {
	var out []string
	for _, s := range strayBins(root) {
		if s.Kind != strayRemove {
			out = append(out, fmt.Sprintf("stray %s: not removed — %s", s.Dir, s.Reason))
			continue
		}
		if err := os.RemoveAll(s.Dir); err != nil {
			out = append(out, fmt.Sprintf("stray %s: removing it failed: %v", s.Dir, err))
			continue
		}
		out = append(out, fmt.Sprintf("stray %s: removed — nothing in the suite reads it", s.Dir))
	}
	return out
}
