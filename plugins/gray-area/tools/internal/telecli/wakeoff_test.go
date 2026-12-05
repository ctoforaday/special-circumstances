package telecli

import (
	"os"
	"path/filepath"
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
}

// wakeOffHarness is a backfilled store whose Env names a drop-in directory and an agy install of
// the test's own; the drop-in, when written, runs program.
func wakeOffHarness(t *testing.T, program string) (*harness, string) {
	t.Helper()
	h := newHarness(t)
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
		want := "agy's install of telepathy is not at " + slash(h.env.AgyTelepathy) + " either: install gray-area into Antigravity again, then the human runs /plugin-dir/telepathy agy-provision"
		if !strings.Contains(out, want) {
			t.Errorf("agents does not say %q:\n%s", want, out)
		}
	})
	t.Run("agy's install itself is missing: provisioning again changes nothing", func(t *testing.T) {
		h, _ := wakeOffHarness(t, "")
		_, dropIn := wakeOffHarnessAt(t, h, h.env.AgyTelepathy)
		out := agentsOut(t, h)
		if !strings.Contains(out, "agy-wake is OFF: the daemon's drop-in "+slash(dropIn)+" runs "+slash(h.env.AgyTelepathy)) ||
			!strings.Contains(out, "install gray-area into Antigravity again") ||
			strings.Contains(out, "agy-provision") {
			t.Errorf("a drop-in naming agy's missing install:\n%s", out)
		}
	})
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

// A DROP-IN THAT HOLDS NO agy-wake LINE IS UNMEASURED, never read as a working one.
func TestAgentsSaysAnUnreadableDropInIsUnmeasured(t *testing.T) {
	h, dropIn := wakeOffHarness(t, "")
	if err := os.MkdirAll(h.env.DropInDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dropIn, []byte("[Service]\nExecStartPost=/bin/true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if out := agentsOut(t, h); !strings.Contains(out, "agy-wake not measured: the daemon's drop-in "+slash(dropIn)+" holds no ExecStartPost=-<program> agy-wake --token-file <file> line") {
		t.Errorf("a drop-in with no agy-wake line:\n%s", out)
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
