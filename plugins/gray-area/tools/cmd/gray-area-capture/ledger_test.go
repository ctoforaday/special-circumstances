package main

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/ledger"
	"github.com/ctoforaday/special-circumstances/shared/hookfailures"
)

func isolateLedger(t *testing.T) string {
	t.Helper()
	t.Setenv("XDG_STATE_HOME", t.TempDir())
	p := filepath.Join(t.TempDir(), "ledger.db")
	t.Setenv(ledger.EnvLedger, p)
	origEnsure := ensure
	ensure = func(string) (string, error) { return "", nil }
	t.Cleanup(func() { ensure = origEnsure })
	return p
}

func TestPreInvocationLedgerPointerAndFiveIDCap(t *testing.T) {
	lp := isolateLedger(t)
	st, err := ledger.Open(lp, ledger.DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	const conv = "a1b2c3d4-0000-4000-8000-000000000001"
	ctx := context.Background()
	var ids []string
	for i := 0; i < 7; i++ {
		item, err := st.RecordRequest(ctx, ledger.RequestInput{
			SenderID:      "sender-claude",
			SenderHarness: "claude",
			RecipientID:   conv,
			Title:         fmt.Sprintf("SECRET_TITLE_%d", i),
			Body:          fmt.Sprintf("SECRET_BODY_%d", i),
			Now:           noon.Add(-time.Duration(7-i) * time.Minute),
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, item.ID)
	}
	if _, err := st.SetState(ctx, ids[0], conv, conv, ledger.StateDeferred, "SECRET_NOTE_0", noon); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// invocationNum == 0 emits bounded pointer with 5 IDs + "+2 more" and NEVER includes title/body/note.
	in0 := fmt.Sprintf(`{"hookEventName":"PreInvocation","conversationId":%q,"invocationNum":0}`, conv)
	stdout, stderr, code := call(t, in0, "", okStat(0), "-event", "PreInvocation")
	if code != 0 {
		t.Fatalf("exit %d, stderr: %s", code, stderr)
	}
	if !strings.Contains(stdout, "6 pending, 7 open peer request(s)") || !strings.Contains(stdout, "+2 more") {
		t.Fatalf("unexpected PreInvocation(0) pointer:\n%s", stdout)
	}
	if !strings.Contains(stdout, ids[0]+"(deferred)") {
		t.Errorf("pointer missing deferred state for %s:\n%s", ids[0], stdout)
	}
	if strings.Contains(stdout, ids[5]) || strings.Contains(stdout, ids[6]) {
		t.Errorf("pointer exceeded 5-ID cap:\n%s", stdout)
	}
	for _, secret := range []string{"SECRET_TITLE", "SECRET_BODY", "SECRET_NOTE"} {
		if strings.Contains(stdout, secret) {
			t.Errorf("pointer leaked %s:\n%s", secret, stdout)
		}
	}

	// invocationNum == 1 (mid-turn) must emit NO pointer.
	in1 := fmt.Sprintf(`{"hookEventName":"PreInvocation","conversationId":%q,"invocationNum":1}`, conv)
	stdout1, _, code := call(t, in1, "", okStat(0), "-event", "PreInvocation")
	if code != 0 {
		t.Fatalf("invocationNum 1 exit %d", code)
	}
	if strings.Contains(stdout1, "[telepathy]") {
		t.Errorf("mid-turn PreInvocation(1) emitted pointer:\n%s", stdout1)
	}
}

func TestPreInvocationNeverRepeatsDeadLetterPointers(t *testing.T) {
	lp := isolateLedger(t)
	st, err := ledger.Open(lp, ledger.DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	const agySender = "aaaa1111-0000-4000-8000-000000000001"
	const agyTarget = "bbbb2222-0000-4000-8000-000000000002"
	const bystander = "cccc3333-0000-4000-8000-000000000003"
	ctx := context.Background()
	item, err := st.RecordRequest(ctx, ledger.RequestInput{
		SenderID:      agySender,
		SenderHarness: "antigravity",
		RecipientID:   agyTarget,
		Body:          "expires",
		Now:           noon.Add(-ledger.DefaultRequestTTL - time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	st.Close()

	// Neither sender nor bystander gets a repeating PreInvocation pointer for dead-letter items
	// (the ONE sender notice travels through the sender's native mailbox during sweep).
	for _, conv := range []string{agySender, bystander} {
		in := fmt.Sprintf(`{"hookEventName":"PreInvocation","conversationId":%q,"invocationNum":0}`, conv)
		stdout, _, code := call(t, in, "", okStat(0), "-event", "PreInvocation")
		if code != 0 {
			t.Fatalf("PreInvocation(%s) exit %d", conv, code)
		}
		if strings.Contains(stdout, "[telepathy]") || strings.Contains(stdout, item.ID) {
			t.Errorf("PreInvocation(%s) emitted unexpected dead-letter pointer:\n%s", conv, stdout)
		}
	}
}

func TestPreInvocationSubagentAgentIDGuard(t *testing.T) {
	lp := isolateLedger(t)
	st, err := ledger.Open(lp, ledger.DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	const parentConv = "11111111-0000-4000-8000-000000000001"
	const childConv = "22222222-0000-4000-8000-000000000002"
	if _, err := st.RecordRequest(context.Background(), ledger.RequestInput{
		SenderID:      "claude-1",
		SenderHarness: "claude",
		RecipientID:   parentConv,
		Body:          "for parent only",
		Now:           noon.Add(-time.Minute),
	}); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// Antigravity subagent payload carries parentConversationId (hookcore promotes parent into
	// req.SessionID and sets req.AgentID = childConv). Must emit ZERO pointer!
	inSub := fmt.Sprintf(`{"hookEventName":"PreInvocation","conversationId":%q,"parentConversationId":%q,"invocationNum":0}`, childConv, parentConv)
	stdout, _, code := call(t, inSub, "", okStat(0), "-event", "PreInvocation")
	if code != 0 {
		t.Fatalf("subagent PreInvocation exit %d", code)
	}
	if strings.Contains(stdout, "[telepathy]") {
		t.Errorf("subagent stole parent's ledger pointer:\n%s", stdout)
	}
}

// Required Test (i): Antigravity SessionStart with empty -phase "" runs sweep() cleanly:
//   - fast-paths absent ledger.db without creating it
//   - when ledger.db exists, reaps expired items to dead_letter, dispatches ONE notice to the
//     Antigravity sender's native mailbox, and prunes closed items > 30d
//   - emits NO duplicate reminder pointer on turn 1 (pointer is PreInvocation(0)'s job only)
func TestAgySessionStartEmptyPhaseRunsSweep(t *testing.T) {
	lp := isolateLedger(t)
	brainDir := t.TempDir()
	const agySender = "aaaa9999-0000-4000-8000-000000000009"
	if err := os.MkdirAll(filepath.Join(brainDir, agySender, ".system_generated"), 0o755); err != nil {
		t.Fatal(err)
	}
	origBrain := ledgerBrainDirs
	ledgerBrainDirs = func() []string { return []string{brainDir} }
	t.Cleanup(func() { ledgerBrainDirs = origBrain })

	dir := t.TempDir()
	transcript := filepath.Join(dir, "transcript.jsonl")
	if err := os.WriteFile(transcript, []byte(`{"step_index":0}`+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	const conv = "33333333-0000-4000-8000-000000000003"
	in := fmt.Sprintf(`{"hookEventName":"SessionStart","conversationId":%q,"workspacePaths":[%s],"transcriptPath":%s}`,
		conv, strconv.Quote(dir), strconv.Quote(transcript))

	// 1. Absent ledger.db: runs cleanly, does NOT create ledger.db, emits no pointer.
	stdout, stderr, code := call(t, in, "", okStat(10), "-event", "SessionStart")
	if code != 0 {
		t.Fatalf("SessionStart (absent DB): exit %d, stderr: %s", code, stderr)
	}
	if _, err := os.Stat(lp); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Antigravity SessionStart created ledger.db when absent: %v", err)
	}
	if strings.Contains(stdout, "[telepathy]") {
		t.Errorf("SessionStart emitted unexpected pointer:\n%s", stdout)
	}

	// 2. Populated ledger.db with open, expired (from agySender), and old-closed (>30d) items.
	st, err := ledger.Open(lp, ledger.DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	openItem, err := st.RecordRequest(ctx, ledger.RequestInput{
		SenderID: "s1", SenderHarness: "claude", RecipientID: conv,
		Body: "still open", Now: noon.Add(-10 * time.Minute),
	})
	if err != nil {
		t.Fatal(err)
	}
	expItem, err := st.RecordRequest(ctx, ledger.RequestInput{
		SenderID: agySender, SenderHarness: "antigravity", RecipientID: conv,
		Body: "expired", Now: noon.Add(-ledger.DefaultRequestTTL - 2*time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	oldClosed, err := st.RecordRequest(ctx, ledger.RequestInput{
		SenderID: "s3", SenderHarness: "claude", RecipientID: conv,
		Body: "old closed", Now: noon.Add(-35 * 24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetState(ctx, oldClosed.ID, conv, conv, ledger.StateDone, "", noon.Add(-31*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	st.Close()

	stdout, stderr, code = call(t, in, "", okStat(10), "-event", "SessionStart")
	if code != 0 {
		t.Fatalf("SessionStart (populated DB): exit %d, stderr: %s", code, stderr)
	}
	if strings.Contains(stdout, "[telepathy]") || strings.Contains(stdout, openItem.ID) {
		t.Errorf("Antigravity SessionStart emitted a duplicate reminder pointer (should be PreInvocation(0) only):\n%s", stdout)
	}

	// Verify agySender received EXACTLY ONE dead-letter notice in its native mailbox!
	msgs, _ := filepath.Glob(filepath.Join(brainDir, agySender, ".system_generated", "messages", "*.json"))
	if len(msgs) != 1 {
		t.Fatalf("expected 1 dead-letter mailbox notice for agySender, got %d", len(msgs))
	}
	b, _ := os.ReadFile(msgs[0])
	if !strings.Contains(string(b), expItem.ID) || !strings.Contains(string(b), "expired unclosed at ") {
		t.Errorf("unexpected agySender mailbox notice: %s", b)
	}

	// A second SessionStart sweep must NOT duplicate the notice!
	if _, _, code = call(t, in, "", okStat(10), "-event", "SessionStart"); code != 0 {
		t.Fatalf("second SessionStart exit %d", code)
	}
	msgs2, _ := filepath.Glob(filepath.Join(brainDir, agySender, ".system_generated", "messages", "*.json"))
	if len(msgs2) != 1 {
		t.Fatalf("second sweep duplicated agySender mailbox notice: got %d", len(msgs2))
	}

	// Verify oldClosed was pruned.
	st, err = ledger.OpenRead(lp)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	if _, err := st.GetItem(ctx, oldClosed.ID, noon); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("expected old closed item %s pruned by sweep, got err=%v", oldClosed.ID, err)
	}
}

func TestLedgerHooksAbsentDBNeverCreates(t *testing.T) {
	lp := isolateLedger(t)
	inPre := `{"hookEventName":"PreInvocation","conversationId":"c1","invocationNum":0}`
	if _, _, code := call(t, inPre, "", okStat(0), "-event", "PreInvocation"); code != 0 {
		t.Fatalf("PreInvocation exit %d", code)
	}
	if _, err := os.Stat(lp); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("PreInvocation created ledger.db when absent: %v", err)
	}
	inSweep := fmt.Sprintf(`{"session_id":"s1","cwd":%s}`, strconv.Quote(t.TempDir()))
	if _, _, code := call(t, inSweep, "", okStat(0), "-event", "SessionStart", "-phase", "sweep"); code != 0 {
		t.Fatalf("SessionStart -phase sweep exit %d", code)
	}
	if _, err := os.Stat(lp); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("SessionStart -phase sweep created ledger.db when absent: %v", err)
	}
}

func TestLedgerHooksFailOpenOnCorruptDB(t *testing.T) {
	lp := isolateLedger(t)
	if err := os.WriteFile(lp, []byte("not a sqlite file"), 0o600); err != nil {
		t.Fatal(err)
	}
	inPre := `{"hookEventName":"PreInvocation","conversationId":"c1","invocationNum":0}`
	if _, _, code := call(t, inPre, "", okStat(0), "-event", "PreInvocation"); code != 0 {
		t.Fatalf("PreInvocation failed closed on corrupt DB: exit %d", code)
	}
	fPath, err := hookfailures.Path("gray-area")
	if err != nil {
		t.Fatal(err)
	}
	fb, err := os.ReadFile(fPath)
	if err != nil || (!strings.Contains(string(fb), `"stage": "ledger"`) && !strings.Contains(string(fb), `"stage":"ledger"`)) {
		t.Errorf("PreInvocation did not persist stageLedger failure to %s: err=%v body=%s", fPath, err, fb)
	}
	inSweep := fmt.Sprintf(`{"session_id":"s1","cwd":%s}`, strconv.Quote(t.TempDir()))
	if _, _, code := call(t, inSweep, "", okStat(0), "-event", "SessionStart", "-phase", "sweep"); code != 0 {
		t.Fatalf("SessionStart -phase sweep failed closed on corrupt DB: exit %d", code)
	}
}

func TestSweepLiveClaudeSenderSocketNoticeAndOfflineRetry(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Claude inbox socket delivery is Unix-only")
	}
	lp := isolateLedger(t)
	sockDir, err := os.MkdirTemp("", "cap-sock-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(sockDir) })
	sock := filepath.Join(sockDir, "s.sock")
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("cannot listen on unix socket: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	got := make(chan string, 4)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			c.Close()
			if line != "" {
				got <- line
			}
		}
	}()

	sdir := t.TempDir()
	const claudeSender = "c1a0de99-0000-4000-8000-000000000099"
	body, _ := json.Marshal(map[string]any{
		"pid": 6161, "sessionId": claudeSender, "cwd": "/w",
		"procStart": "start-6161", "pidDomain": "cap-domain",
		"messagingSocketPath": sock,
	})
	if err := os.WriteFile(filepath.Join(sdir, "6161.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}

	isLive := false
	origDir, origDomain, origStart := ledgerSessionsDir, ledgerLocalPidDomain, ledgerProcStart
	ledgerSessionsDir = func() string { return sdir }
	ledgerLocalPidDomain = func() string { return "cap-domain" }
	ledgerProcStart = func(pid int) (string, bool) {
		if pid == 6161 && isLive {
			return "start-6161", true
		}
		return "", false
	}
	t.Cleanup(func() {
		ledgerSessionsDir, ledgerLocalPidDomain, ledgerProcStart = origDir, origDomain, origStart
	})

	st, err := ledger.Open(lp, ledger.DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	item, err := st.RecordRequest(context.Background(), ledger.RequestInput{
		SenderID: claudeSender, SenderHarness: "claude", RecipientID: "agy-target",
		Body: "expired in sweep", Now: noon.Add(-ledger.DefaultRequestTTL - 2*time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	st.Close()

	inSweep := fmt.Sprintf(`{"session_id":"other","cwd":%s}`, strconv.Quote(t.TempDir()))
	// Sweep 1 while Claude sender is offline -> 0 posts, notice remains owed!
	if _, stderr, code := call(t, inSweep, "", okStat(0), "-event", "SessionStart", "-phase", "sweep"); code != 0 {
		t.Fatalf("sweep 1: exit %d, stderr: %s", code, stderr)
	}
	select {
	case unexpected := <-got:
		t.Fatalf("offline Claude sender received post: %s", unexpected)
	case <-time.After(50 * time.Millisecond):
	}

	// Claude sender comes live -> Sweep 2 retries and delivers 1 notice!
	isLive = true
	if _, stderr, code := call(t, inSweep, "", okStat(0), "-event", "SessionStart", "-phase", "sweep"); code != 0 {
		t.Fatalf("sweep 2: exit %d, stderr: %s", code, stderr)
	}
	select {
	case line := <-got:
		if !strings.Contains(line, item.ID) || !strings.Contains(line, "expired unclosed at ") {
			t.Errorf("unexpected dead-letter socket notice: %s", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for retried dead-letter socket notice from sweep 2")
	}

	// Sweep 3 sends 0 duplicates.
	if _, _, code := call(t, inSweep, "", okStat(0), "-event", "SessionStart", "-phase", "sweep"); code != 0 {
		t.Fatalf("sweep 3 exit %d", code)
	}
	select {
	case dup := <-got:
		t.Fatalf("sweep 3 sent duplicate notice: %s", dup)
	case <-time.After(50 * time.Millisecond):
	}
}
