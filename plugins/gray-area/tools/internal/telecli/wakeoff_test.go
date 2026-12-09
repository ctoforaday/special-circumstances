package telecli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// THE PATH agents READS IS THE PATH agy-provision WROTE: one format, written by dropInBody and read
// by dropInWakeProgram, so a reword of the drop-in cannot leave the reader finding nothing.
func TestDropInWakeProgramReadsWhatProvisionWrites(t *testing.T) {
	body := dropInBody("/plugin-dir/telepathy", "/cfg/gray-area/antigravity-daemon.env", "/home/u/.gemini/config/plugins/gray-area/x/telepathy")
	got, ok := dropInWakeProgram(body)
	if !ok || got != "/home/u/.gemini/config/plugins/gray-area/x/telepathy" {
		t.Errorf("dropInWakeProgram(dropInBody(...)) = %q, %v", got, ok)
	}
	if _, ok := dropInWakeProgram("[Service]\nEnvironmentFile=-/x\n"); ok {
		t.Error("a drop-in with no agy-wake line read as having one")
	}
	// A line that names no program is not one dropInBody writes: there is no path to check.
	if got, ok := dropInWakeProgram(wakeLine + wakeArgs + "/cfg/token.env\n"); ok {
		t.Errorf("an agy-wake line with no program read as naming %q", got)
	}
}

// wakeOffHarness is a backfilled store whose Env names a drop-in directory and an agy install of
// the test's own; the drop-in, when written, runs program.
func wakeOffHarness(t *testing.T, program string) (*harness, string) {
	t.Helper()
	h := newHarness(t)
	h.env.GOOS = "linux"
	h.env.DropInDir = filepath.Join(t.TempDir(), "antigravity-cli-daemon.service.d")
	h.env.AgyTelepathy = filepath.Join(t.TempDir(), "agy-install", "telepathy")
	dropIn := filepath.Join(h.env.DropInDir, dropInName)
	if program != "" {
		if err := os.MkdirAll(h.env.DropInDir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(dropIn, []byte(dropInBody("/plugin-dir/telepathy", "/cfg/token.env", program)), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return h, dropIn
}

// slash is p as the harness's scrub prints it: every separator a forward slash.
func slash(p string) string { return strings.ReplaceAll(p, "\\", "/") }

func agentsOut(t *testing.T, h *harness) string {
	t.Helper()
	out, errOut, code := h.run(t, "agents")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	return out
}

// A DROP-IN RUNNING A PROGRAM THAT IS NOT THERE IS REPORTED: systemd says nothing about an
// ExecStartPost=- that fails, so without this line agy-wake is off and every reader sees a box
// that wakes its conversations.
func TestAgentsReportsADanglingWakeProgram(t *testing.T) {
	t.Run("another path than agy's install: provision again, by path", func(t *testing.T) {
		gone := filepath.Join(t.TempDir(), "old-folder", "telepathy")
		h, dropIn := wakeOffHarness(t, gone)
		if err := os.MkdirAll(filepath.Dir(h.env.AgyTelepathy), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(h.env.AgyTelepathy, []byte("#!/bin/sh\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		out := agentsOut(t, h)
		for _, want := range []string{
			"agy-wake is OFF: the daemon's drop-in " + slash(dropIn) + " runs " + slash(gone) + " after each start, and nothing is at that path",
			"agy's install of telepathy is at " + slash(h.env.AgyTelepathy) + ": the human runs /plugin-dir/telepathy agy-provision, which writes the drop-in with that path, then restarts the daemon",
		} {
			if !strings.Contains(out, want) {
				t.Errorf("agents does not say %q:\n%s", want, out)
			}
		}
	})
	t.Run("another path, and agy's install missing too: reinstall, then provision", func(t *testing.T) {
		gone := filepath.Join(t.TempDir(), "old-folder", "telepathy")
		h, _ := wakeOffHarness(t, gone)
		out := agentsOut(t, h)
		want := "agy's install of telepathy cannot run either: it belongs at " + slash(h.env.AgyTelepathy) + ", and nothing is at that path; install gray-area into Antigravity again, then the human runs /plugin-dir/telepathy agy-provision"
		if !strings.Contains(out, want) {
			t.Errorf("agents does not say %q:\n%s", want, out)
		}
	})
	// Provisioning again writes the same path, so the remedy is the install; whether the install
	// lands at that path is the install's to say, so agents is asked again rather than promised.
	t.Run("agy's install itself is missing: reinstall, then ask again", func(t *testing.T) {
		h, _ := wakeOffHarness(t, "")
		_, dropIn := wakeOffHarnessAt(t, h, h.env.AgyTelepathy)
		out := agentsOut(t, h)
		if !strings.Contains(out, "agy-wake is OFF: the daemon's drop-in "+slash(dropIn)+" runs "+slash(h.env.AgyTelepathy)) ||
			!strings.Contains(out, "install gray-area into Antigravity again, then ask /plugin-dir/telepathy agents again") ||
			strings.Contains(out, "agy-provision") || strings.Contains(out, "next daemon start") {
			t.Errorf("a drop-in naming agy's missing install:\n%s", out)
		}
	})
}

// A WAKE PROGRAM THAT IS THERE AND CANNOT RUN IS OFF TOO: systemd's exec of a file without an
// execute bit fails as silently as one of a missing file. The rule is wakeVerbMissing's.
func TestAgentsReportsANonExecutableWakeProgram(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports no execute bit for any file, so a non-executable file cannot be made")
	}
	plain := filepath.Join(t.TempDir(), "old-folder", "telepathy")
	if err := os.MkdirAll(filepath.Dir(plain), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(plain, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	h, dropIn := wakeOffHarness(t, plain)
	out := agentsOut(t, h)
	for _, want := range []string{
		"agy-wake is OFF: the daemon's drop-in " + slash(dropIn) + " runs " + slash(plain) + " after each start, and what is at that path is not an executable file",
		"agy's install of telepathy cannot run either: it belongs at " + slash(h.env.AgyTelepathy) + ", and nothing is at that path",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("agents does not say %q:\n%s", want, out)
		}
	}
	// agy's own install, not executable: the same rule, in the remedy.
	if err := os.MkdirAll(filepath.Dir(h.env.AgyTelepathy), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(h.env.AgyTelepathy, []byte("#!/bin/sh\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := agentsOut(t, h); !strings.Contains(out, "it belongs at "+slash(h.env.AgyTelepathy)+", and what is at that path is not an executable file") {
		t.Errorf("a non-executable agy install read as one that runs:\n%s", out)
	}
}

// wakeOffHarnessAt writes h's drop-in to run program.
func wakeOffHarnessAt(t *testing.T, h *harness, program string) (*harness, string) {
	t.Helper()
	dropIn := filepath.Join(h.env.DropInDir, dropInName)
	if err := os.MkdirAll(h.env.DropInDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dropIn, []byte(dropInBody("/plugin-dir/telepathy", "/cfg/token.env", program)), 0o644); err != nil {
		t.Fatal(err)
	}
	return h, dropIn
}

// NOTHING IS SAID WHEN THERE IS NOTHING TO SAY: no drop-in (agy-wake was never provisioned), no
// drop-in directory, or a drop-in whose program is there.
func TestAgentsIsSilentWhenTheWakeProgramIsThereOrUnprovisioned(t *testing.T) {
	present := filepath.Join(t.TempDir(), "telepathy")
	if err := os.WriteFile(present, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	for name, setup := range map[string]func(*harness){
		"no drop-in":           func(*harness) {},
		"no drop-in directory": func(h *harness) { h.env.DropInDir = "" },
		"program present":      func(h *harness) { wakeOffHarnessAt(t, h, present) },
	} {
		t.Run(name, func(t *testing.T) {
			h, _ := wakeOffHarness(t, "")
			setup(h)
			if out := agentsOut(t, h); strings.Contains(out, "agy-wake") {
				t.Errorf("agents spoke of agy-wake:\n%s", out)
			}
		})
	}
}

// A DROP-IN THAT HOLDS NO agy-wake LINE IS UNMEASURED, never read as a working one — and neither is
// one whose agy-wake line names no program.
func TestAgentsSaysADropInWithNoWakeLineIsUnmeasured(t *testing.T) {
	for name, body := range map[string]string{
		"no agy-wake line":         "[Service]\nExecStartPost=/bin/true\n",
		"a line naming no program": "[Service]\n" + wakeLine + wakeArgs + "/cfg/token.env\n",
	} {
		t.Run(name, func(t *testing.T) {
			h, dropIn := wakeOffHarness(t, "")
			if err := os.MkdirAll(h.env.DropInDir, 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(dropIn, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
			if out := agentsOut(t, h); !strings.Contains(out, "agy-wake not measured: the daemon's drop-in "+slash(dropIn)+" holds no ExecStartPost=-<program> agy-wake --token-file <file> line") {
				t.Errorf("a drop-in with no agy-wake program:\n%s", out)
			}
		})
	}
}

// A DROP-IN THAT CANNOT BE READ IS UNMEASURED: a read error is not the absence that means nothing
// was provisioned.
func TestAgentsSaysAnUnreadableDropInIsUnmeasured(t *testing.T) {
	h, dropIn := wakeOffHarness(t, "")
	// A directory where the file belongs: it reads as an error on every platform, and as root too.
	if err := os.MkdirAll(dropIn, 0o755); err != nil {
		t.Fatal(err)
	}
	if out := agentsOut(t, h); !strings.Contains(out, "agy-wake not measured: the daemon's drop-in "+slash(dropIn)+" cannot be read (") {
		t.Errorf("an unreadable drop-in:\n%s", out)
	}
}

// A WAKE PROGRAM THAT CANNOT BE CHECKED IS UNMEASURED: a stat error other than not-found says
// neither that the program is there nor that it is not.
func TestAgentsSaysAWakeProgramThatCannotBeCheckedIsUnmeasured(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports a path through a file as not found, so this error cannot be made there")
	}
	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	through := filepath.Join(file, "telepathy") // ENOTDIR, which is not fs.ErrNotExist
	h, dropIn := wakeOffHarness(t, through)
	if out := agentsOut(t, h); !strings.Contains(out, "agy-wake not measured: the daemon's drop-in "+slash(dropIn)+" runs "+slash(through)+", which cannot be checked (") ||
		strings.Contains(out, "agy-wake is OFF") {
		t.Errorf("a program that cannot be checked:\n%s", out)
	}
}

// UNDER A $XDG_CONFIG_HOME OTHER THAN ~/.config THE DROP-IN IS UNMEASURED: agy-provision refuses to
// write there, so the drop-in directory that follows the variable is one nothing writes, and its
// emptiness would read as an unprovisioned box.
func TestAgentsSaysTheDropInIsUnmeasuredUnderAnotherConfigHome(t *testing.T) {
	h, _ := wakeOffHarness(t, "")
	h.env.Getenv = func(k string) string {
		return map[string]string{"HOME": "/home/u", "XDG_CONFIG_HOME": "/home/u/elsewhere"}[k]
	}
	if out := agentsOut(t, h); !strings.Contains(out, "agy-wake not measured: $XDG_CONFIG_HOME is /home/u/elsewhere, not ~/.config, and agy-provision writes the daemon's token and drop-in only under ~/.config") {
		t.Errorf("a drop-in under another configuration home:\n%s", out)
	}
	h.env.Getenv = func(k string) string {
		return map[string]string{"HOME": "/home/u", "XDG_CONFIG_HOME": "/home/u/.config/"}[k]
	}
	if out := agentsOut(t, h); strings.Contains(out, "agy-wake") {
		t.Errorf("~/.config spelled out read as another configuration home:\n%s", out)
	}
}

// NO DROP-IN DIRECTORY READS NOTHING, not a drop-in in the working directory, which is where the
// file's name alone would resolve.
func TestAgentsReadsNoDropInFromTheWorkingDirectory(t *testing.T) {
	h, _ := wakeOffHarness(t, "")
	h.env.DropInDir = ""
	cwd := t.TempDir()
	if err := os.WriteFile(filepath.Join(cwd, dropInName), []byte(dropInBody("/plugin-dir/telepathy", "/cfg/token.env", filepath.Join(cwd, "gone", "telepathy"))), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Chdir(cwd)
	if out := agentsOut(t, h); strings.Contains(out, "agy-wake") {
		t.Errorf("agents read a drop-in from the working directory:\n%s", out)
	}
}

// OFF LINUX NOTHING IS SAID: agy-provision provisions on Linux only, so no drop-in exists to read,
// and a line about one would be noise on every call.
func TestAgentsSaysNothingOfAgyWakeOffLinux(t *testing.T) {
	h, _ := wakeOffHarness(t, filepath.Join(t.TempDir(), "gone", "telepathy"))
	h.env.GOOS = "darwin"
	h.env.Getenv = func(k string) string {
		return map[string]string{"HOME": "/home/u", "XDG_CONFIG_HOME": "/home/u/elsewhere"}[k]
	}
	if out := agentsOut(t, h); strings.Contains(out, "agy-wake") {
		t.Errorf("agents spoke of agy-wake off Linux:\n%s", out)
	}
}

// A DIRECTORY AT THE PROGRAM'S PATH IS NO PROGRAM: systemd cannot exec it, whatever its mode bits.
func TestAgentsReportsADirectoryAsTheWakeProgram(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "telepathy")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	h, dropIn := wakeOffHarness(t, dir)
	if out := agentsOut(t, h); !strings.Contains(out, "agy-wake is OFF: the daemon's drop-in "+slash(dropIn)+" runs "+slash(dir)+" after each start, and what is at that path is not an executable file") {
		t.Errorf("a directory as the wake program:\n%s", out)
	}
}

// AGY'S INSTALL THAT CANNOT BE CHECKED is said to be so in the remedy, never read as present.
func TestAgentsRemedySaysAgysInstallCannotBeChecked(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Windows reports a path through a file as not found, so this error cannot be made there")
	}
	h, _ := wakeOffHarness(t, filepath.Join(t.TempDir(), "gone", "telepathy"))
	file := filepath.Join(t.TempDir(), "a-file")
	if err := os.WriteFile(file, nil, 0o644); err != nil {
		t.Fatal(err)
	}
	h.env.AgyTelepathy = filepath.Join(file, "telepathy")
	if out := agentsOut(t, h); !strings.Contains(out, "agy's install of telepathy cannot run either: it belongs at "+slash(h.env.AgyTelepathy)+", and it cannot be checked;") {
		t.Errorf("an agy install that cannot be checked:\n%s", out)
	}
}

// --lost PRINTS ONLY THE LOST SESSIONS, and the wake report is not one of them.
func TestAgentsLostDoesNotPrintTheWakeReport(t *testing.T) {
	h, _ := wakeOffHarness(t, filepath.Join(t.TempDir(), "gone", "telepathy"))
	out, _, _ := h.run(t, "agents", "--lost")
	if strings.Contains(out, "agy-wake") {
		t.Errorf("--lost printed the wake report:\n%s", out)
	}
}
