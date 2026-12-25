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
			ExpiresAt:     noon.Add(24 * time.Hour),
		})
		if err != nil {
			t.Fatal(err)
		}
		ids = append(ids, item.ID)
	}
	// Mark one deferred with a secret note to prove notes never leak into pointer either.
	if _, err := st.SetState(ctx, ids[0], conv, ledger.StateDeferred, "SECRET_NOTE_0", noon); err != nil {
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

func TestPreInvocationSentDeadLetterNoticePointer(t *testing.T) {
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
		Body:          "expires soon",
		Now:           noon.Add(-2 * time.Hour),
		ExpiresAt:     noon.Add(-1 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	// Another session closes the expired item -> owed notice for agySender MUST survive!
	if _, err := st.SetState(ctx, item.ID, bystander, ledger.StateDone, "picked up", noon); err != nil {
		t.Fatal(err)
	}
	st.Close()

	// Sender receives the dead-letter pointer.
	inSender := fmt.Sprintf(`{"hookEventName":"PreInvocation","conversationId":%q,"invocationNum":0}`, agySender)
	stdout, _, code := call(t, inSender, "", okStat(0), "-event", "PreInvocation")
	if code != 0 {
		t.Fatalf("sender PreInvocation exit %d", code)
	}
	if !strings.Contains(stdout, "1 sent request(s) entered dead-letter") || !strings.Contains(stdout, item.ID) || !strings.Contains(stdout, "inbox --sent") {
		t.Errorf("sender missing sent dead-letter pointer:\n%s", stdout)
	}

	// Bystander MUST NOT receive any pointer for another session's dead-letter request.
	inBystander := fmt.Sprintf(`{"hookEventName":"PreInvocation","conversationId":%q,"invocationNum":0}`, bystander)
	stdoutB, _, code := call(t, inBystander, "", okStat(0), "-event", "PreInvocation")
	if code != 0 {
		t.Fatalf("bystander PreInvocation exit %d", code)
	}
	if strings.Contains(stdoutB, "[telepathy]") || strings.Contains(stdoutB, item.ID) {
		t.Errorf("bystander received another session's dead-letter pointer:\n%s", stdoutB)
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
		ExpiresAt:     noon.Add(time.Hour),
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
//   - when ledger.db exists, reaps expired items to dead_letter and prunes closed items > 30d
//   - emits NO duplicate reminder pointer on turn 1 (pointer is PreInvocation(0)'s job only)
func TestAgySessionStartEmptyPhaseRunsSweep(t *testing.T) {
	lp := isolateLedger(t)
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

	// 2. Populated ledger.db with:
	//    - one open item for conv (must NOT trigger a SessionStart pointer — PreInvocation(0) owns that!)
	//    - one expired item (must be reaped to dead_letter by SessionStart's empty-phase sweep!)
	//    - one closed item older than 30d (must be pruned!)
	st, err := ledger.Open(lp, ledger.DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	openItem, err := st.RecordRequest(ctx, ledger.RequestInput{
		SenderID: "s1", SenderHarness: "claude", RecipientID: conv,
		Body: "still open", Now: noon.Add(-10 * time.Minute), ExpiresAt: noon.Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	expItem, err := st.RecordRequest(ctx, ledger.RequestInput{
		SenderID: "s2", SenderHarness: "antigravity", RecipientID: conv,
		Body: "expired", Now: noon.Add(-2 * time.Hour), ExpiresAt: noon.Add(-1 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	oldClosed, err := st.RecordRequest(ctx, ledger.RequestInput{
		SenderID: "s3", SenderHarness: "claude", RecipientID: conv,
		Body: "old closed", Now: noon.Add(-35 * 24 * time.Hour), ExpiresAt: noon.Add(-28 * 24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.SetState(ctx, oldClosed.ID, conv, ledger.StateDone, "", noon.Add(-31*24*time.Hour)); err != nil {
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

	st, err = ledger.OpenRead(lp)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	// Verify expItem was persisted as dead_letter (not just effective-on-read) by checking notices.
	notices, err := st.UnreadDeadLetterNotices(ctx, "s2", noon)
	if err != nil || len(notices) != 1 || notices[0].ItemID != expItem.ID || notices[0].ID == 0 {
		t.Fatalf("SessionStart empty-phase sweep did not reap %s into dead_letter_notices: notices=%+v err=%v", expItem.ID, notices, err)
	}
	// Verify oldClosed was pruned.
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
	if err != nil || !strings.Contains(string(fb), `"stage": "ledger"`) && !strings.Contains(string(fb), `"stage":"ledger"`) {
		t.Errorf("PreInvocation did not persist stageLedger failure to %s: err=%v body=%s", fPath, err, fb)
	}
	inSweep := fmt.Sprintf(`{"session_id":"s1","cwd":%s}`, strconv.Quote(t.TempDir()))
	if _, _, code := call(t, inSweep, "", okStat(0), "-event", "SessionStart", "-phase", "sweep"); code != 0 {
		t.Fatalf("SessionStart -phase sweep failed closed on corrupt DB: exit %d", code)
	}
}

func TestSweepLiveClaudeSenderSocketNotice(t *testing.T) {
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

	origDir, origDomain, origStart := ledgerSessionsDir, ledgerLocalPidDomain, ledgerProcStart
	ledgerSessionsDir = func() string { return sdir }
	ledgerLocalPidDomain = func() string { return "cap-domain" }
	ledgerProcStart = func(pid int) (string, bool) {
		if pid == 6161 {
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
		Body: "expired in sweep", Now: noon.Add(-2 * time.Hour), ExpiresAt: noon.Add(-1 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	st.Close()

	inSweep := fmt.Sprintf(`{"session_id":"other","cwd":%s}`, strconv.Quote(t.TempDir()))
	if _, stderr, code := call(t, inSweep, "", okStat(0), "-event", "SessionStart", "-phase", "sweep"); code != 0 {
		t.Fatalf("SessionStart -phase sweep: exit %d, stderr: %s", code, stderr)
	}
	select {
	case line := <-got:
		if !strings.Contains(line, item.ID) || !strings.Contains(line, "dead-letter") {
			t.Errorf("unexpected dead-letter socket notice: %s", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for dead-letter socket notice from sweep")
	}
}
