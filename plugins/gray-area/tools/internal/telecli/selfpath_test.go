package telecli

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
)

// THE REPLY LINE A MESSAGE CARRIES NAMES THE SENDER'S telepathy BY PATH, from either harness: it is
// delivered into another session, whose shell has no plugin's programs on PATH, on the same host.
func TestTheReplyLineNamesThisBinaryByPath(t *testing.T) {
	for name, env := range map[string]map[string]string{
		"antigravity sender": {peer.EnvConversation: "a9e0"},
		"claude sender":      {"CLAUDE_CODE_SESSION_ID": "c1a0"},
	} {
		e := Env{Getenv: func(k string) string { return env[k] }}
		_, reply := e.sender()
		id := env[peer.EnvConversation] + env["CLAUDE_CODE_SESSION_ID"]
		if want := "reply with: /plugin-dir/telepathy send " + id + " '<reply>'"; reply != want {
			t.Errorf("%s: reply = %q, want %q", name, reply, want)
		}
	}
}

// THE RIPGREP REFUSAL KEEPS ITS IDENTITY and names the fallback verb by this binary's path.
func TestNoRipgrepNamesSQLByPath(t *testing.T) {
	err := noRipgrep()
	if !errors.Is(err, errNoRipgrep) || !strings.HasSuffix(err.Error(), "or use `/plugin-dir/telepathy sql`") {
		t.Errorf("noRipgrep() = %v", err)
	}
}

// EVERY TRANSCRIPT GONE: the search refuses and names the verb that still answers, by path.
func TestSearchWithEveryTranscriptGoneNamesSQLByPath(t *testing.T) {
	if _, err := exec.LookPath("rg"); err != nil {
		t.Skip("ripgrep is not installed, so `search` cannot be exercised here — a skipped assertion, not a passing one")
	}
	h := newHarness(t)
	if err := os.RemoveAll(h.projects); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(h.projects), 0o755); err != nil {
		t.Fatal(err)
	}
	_, errOut, code := h.run(t, "search", "anything")
	if code == 0 || !strings.Contains(errOut, "gone from disk") || !strings.Contains(errOut, "`/plugin-dir/telepathy sql` answers for them") {
		t.Errorf("exit %d, stderr %q", code, errOut)
	}
}
