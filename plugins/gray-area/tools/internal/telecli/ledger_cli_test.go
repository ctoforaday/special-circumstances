package telecli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/catalogue"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/ledger"
	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
)

func extractReqID(t *testing.T, out string) string {
	t.Helper()
	m := reqIDRe.FindString(out)
	if m == "" {
		t.Fatalf("no req-<8hex> id found in output:\n%s", out)
	}
	return m
}

// listenAllLines accepts multiple sequential connections on a Unix socket (one line each) so tests
// can observe zero, one, or two dead-letter notices over a live Claude inbox socket.
func listenAllLines(t *testing.T, sock string) <-chan string {
	t.Helper()
	ln, err := net.Listen("unix", sock)
	if err != nil {
		t.Skipf("this platform cannot listen on a Unix socket: %v", err)
	}
	t.Cleanup(func() { ln.Close() })
	ch := make(chan string, 16)
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			line, _ := bufio.NewReader(c).ReadString('\n')
			c.Close()
			if line != "" {
				ch <- line
			}
		}
	}()
	return ch
}

// Required Test (c) — CLI & socket dispatch layer:
//   - live Claude sender gets one dead-letter notice per expiry
//   - racing a claim between reap and socket dispatch sends ZERO false notice
//   - expire -> claim -> expire again sends a second notice
//   - Antigravity sender's owed notice survives later claim/done/decline until the exact sender runs `inbox --sent`
func TestDeadLetterNoticeLifecycleAndRacesCLI(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Claude inbox socket delivery is Unix-only")
	}
	w := newSendWorld(t)
	now := frozen
	w.env.Now = func() time.Time { return now }

	// Make claudePeer look live to catalogue.Of.
	w.env.LocalPidDomain = func() string { return "test-domain" }
	w.env.ProcStart = func(pid int) (string, bool) {
		if pid == 5150 {
			return "start-5150", true
		}
		return "", false
	}
	body, _ := json.Marshal(map[string]any{
		"pid": 5150, "sessionId": claudePeer, "cwd": "/w",
		"procStart": "start-5150", "pidDomain": "test-domain",
		"messagingSocketPath": w.socket,
	})
	if err := os.WriteFile(filepath.Join(w.sessions, "5150.json"), body, 0o644); err != nil {
		t.Fatal(err)
	}
	gotLines := listenAllLines(t, w.socket)

	// 1. Claude sender sends req1 with 1h expiry.
	w.callerEnv = map[string]string{"CLAUDE_CODE_SESSION_ID": claudePeer}
	out, errOut, code := w.run(t, "send", "--expires", "1h", agyPeer, "first request")
	if code != 0 {
		t.Fatalf("send req1: exit %d, stderr %q", code, errOut)
	}
	id1 := extractReqID(t, out)

	// Advance past expiry and reap + dispatch.
	now = now.Add(2 * time.Hour)
	st, err := ledger.Open(w.ledger, ledger.DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	owed, err := st.ReapDeadLetters(context.Background(), now)
	if err != nil {
		t.Fatal(err)
	}
	dispatchClaudeDeadLetterNotices(context.Background(), st, &w.env, owed)
	st.Close()

	select {
	case line := <-gotLines:
		if !strings.Contains(line, id1) || !strings.Contains(line, "dead-letter") {
			t.Errorf("unexpected dead-letter notice: %s", line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for dead-letter notice on live Claude socket")
	}

	// Second reap must NOT send a duplicate notice.
	st, _ = ledger.Open(w.ledger, ledger.DefaultBusyTimeout)
	owed, _ = st.ReapDeadLetters(context.Background(), now)
	dispatchClaudeDeadLetterNotices(context.Background(), st, &w.env, owed)
	st.Close()
	select {
	case dup := <-gotLines:
		t.Fatalf("duplicate notice sent for same expiry: %s", dup)
	case <-time.After(50 * time.Millisecond):
	}

	// 2. Race: reap produces owed notice, then another session claims before socket dispatch.
	out, errOut, code = w.run(t, "send", "--expires", "1h", agyPeer, "raced request")
	if code != 0 {
		t.Fatalf("send req2: exit %d, stderr %q", code, errOut)
	}
	id2 := extractReqID(t, out)
	now = now.Add(2 * time.Hour)
	st, _ = ledger.Open(w.ledger, ledger.DefaultBusyTimeout)
	owed, err = st.ReapDeadLetters(context.Background(), now)
	if err != nil || len(owed) != 1 {
		t.Fatalf("ReapDeadLetters(req2): owed=%v err=%v", owed, err)
	}
	// Claim races BEFORE dispatchClaudeDeadLetterNotices runs.
	w.callerEnv = map[string]string{peer.EnvConversation: agySelf}
	_, errOut, code = w.run(t, "inbox", "claim", id2, "--note", "picking up")
	if code != 0 {
		t.Fatalf("claim raced req2: exit %d, stderr %q", code, errOut)
	}
	dispatchClaudeDeadLetterNotices(context.Background(), st, &w.env, owed)
	st.Close()
	select {
	case bad := <-gotLines:
		t.Fatalf("false socket notice sent for item claimed between reap and dispatch: %s", bad)
	case <-time.After(50 * time.Millisecond):
	}

	// 3. Re-expiry: claimed item expires a second time -> second notice DOES arrive!
	now = now.Add(ledger.DefaultRequestTTL + time.Hour)
	st, _ = ledger.Open(w.ledger, ledger.DefaultBusyTimeout)
	owed, err = st.ReapDeadLetters(context.Background(), now)
	if err != nil || len(owed) != 1 || owed[0].ExpirySeq != 2 {
		t.Fatalf("ReapDeadLetters(second expiry): owed=%+v err=%v", owed, err)
	}
	dispatchClaudeDeadLetterNotices(context.Background(), st, &w.env, owed)
	st.Close()
	select {
	case line := <-gotLines:
		if !strings.Contains(line, id2) {
			t.Errorf("second-expiry notice missing %s: %s", id2, line)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for second-expiry notice after claim->expire")
	}

	// 4. Antigravity sender owed notice survives later claim/done/decline until exact sender runs `inbox --sent`.
	w.callerEnv = map[string]string{peer.EnvConversation: agySelf}
	out, errOut, code = w.run(t, "send", "--expires", "1h", agyPeer, "from agy")
	if code != 0 {
		t.Fatalf("send req3: exit %d, stderr %q", code, errOut)
	}
	id3 := extractReqID(t, out)
	now = now.Add(2 * time.Hour)

	// Unrelated caller closes dead-letter item directly.
	w.callerEnv = map[string]string{"CLAUDE_CODE_SESSION_ID": "other-closer"}
	_, errOut, code = w.run(t, "inbox", "done", id3, "--note", "handled")
	if code != 0 {
		t.Fatalf("close dead-letter req3: exit %d, stderr %q", code, errOut)
	}

	// Viewing with --session override from another caller does NOT clear agySelf's owed notice.
	_, errOut, code = w.run(t, "inbox", "--sent", "--session", agySelf)
	if code != 0 {
		t.Fatalf("inbox --sent --session: exit %d, stderr %q", code, errOut)
	}
	st, _ = ledger.OpenRead(w.ledger)
	unread, err := st.UnreadDeadLetterNotices(context.Background(), agySelf, now)
	st.Close()
	if err != nil || len(unread) != 1 || unread[0].ItemID != id3 || unread[0].CurrentState != ledger.StateDone {
		t.Fatalf("owed notice should survive done + foreign --session view; got %+v err=%v", unread, err)
	}

	// Exact Antigravity sender views its own `inbox --sent` -> clears owed notice.
	w.callerEnv = map[string]string{peer.EnvConversation: agySelf}
	out, errOut, code = w.run(t, "inbox", "--sent")
	if code != 0 || !strings.Contains(out, id3) {
		t.Fatalf("agySelf inbox --sent: exit %d, out=%q, stderr=%q", code, out, errOut)
	}
	st, _ = ledger.OpenRead(w.ledger)
	unread, err = st.UnreadDeadLetterNotices(context.Background(), agySelf, now)
	st.Close()
	if err != nil || len(unread) != 0 {
		t.Fatalf("expected owed notices cleared after exact sender ran inbox --sent; got %+v err=%v", unread, err)
	}
}

// Required Test (d):
//   - whole default stdout of `inbox show <id>` is <= 10,000 bytes even with huge title, note, and multibyte UTF-8 body
//   - consecutive pages split on UTF-8 rune boundaries and concatenate byte-for-byte to exact body
//   - every page labels PEER-TITLE, PEER-NOTE, and PEER BODY with sender
//   - `inbox show` is 100% read-only (never moves pending -> acked) and refuses unrelated agent sessions
func TestInboxShowOutputCapUTF8AndFraming(t *testing.T) {
	w := newSendWorld(t)
	w.callerEnv = map[string]string{"CLAUDE_CODE_SESSION_ID": claudePeer}

	hugeTitle := strings.Repeat("Té中🚀", 600) // ~5400 bytes multibyte UTF-8
	hugeNote := strings.Repeat("Né中🚀", 600)  // ~5400 bytes multibyte UTF-8
	// 25 KB multibyte UTF-8 body mixing 1-, 2-, 3-, and 4-byte runes.
	unit := "line-αβγ-日本語-🚀!\n"
	hugeBody := strings.Repeat(unit, 1100) // > 25,000 bytes
	if len(hugeBody) < 25000 {
		t.Fatalf("body too small: %d", len(hugeBody))
	}

	out, errOut, code := w.run(t, "send", "--title", hugeTitle, agyPeer, hugeBody)
	if code != 0 {
		t.Fatalf("send: exit %d, stderr %q", code, errOut)
	}
	id := extractReqID(t, out)

	// Verify `inbox show` does NOT transition `pending` -> `acked`.
	w.callerEnv = map[string]string{peer.EnvConversation: agyPeer}
	_, errOut, code = w.run(t, "inbox", "show", id)
	if code != 0 {
		t.Fatalf("inbox show(pending): exit %d, stderr %q", code, errOut)
	}
	st, err := ledger.OpenRead(w.ledger)
	if err != nil {
		t.Fatal(err)
	}
	rec, err := st.GetItem(context.Background(), id, frozen)
	st.Close()
	if err != nil || rec.Delivery.State != ledger.StatePending {
		t.Fatalf("inbox show mutated state: got %v err=%v", rec.Delivery.State, err)
	}

	// Unrelated agent session must be refused on a live item.
	w.callerEnv = map[string]string{peer.EnvConversation: agySelf}
	_, errOut, code = w.run(t, "inbox", "show", id)
	if code != 1 || !strings.Contains(errOut, "belongs to session") {
		t.Fatalf("unrelated session should be refused: exit %d, stderr %q", code, errOut)
	}

	// Owner defers with a huge note, then paginates through all pages of `inbox show`.
	w.callerEnv = map[string]string{peer.EnvConversation: agyPeer}
	_, errOut, code = w.run(t, "inbox", "defer", id, "--note", hugeNote)
	if code != 0 {
		t.Fatalf("defer: exit %d, stderr %q", code, errOut)
	}

	var reassembled strings.Builder
	offset := 0
	pages := 0
	for {
		pages++
		if pages > 20 {
			t.Fatalf("pagination did not terminate after %d pages (offset=%d/%d)", pages, offset, len(hugeBody))
		}
		page, errOut, code := w.run(t, "inbox", "show", id, "--offset", strconv.Itoa(offset))
		if code != 0 {
			t.Fatalf("show page %d (offset %d): exit %d, stderr %q", pages, offset, code, errOut)
		}
		if len(page) > maxShowOutputBytes {
			t.Fatalf("page %d exceeded %d bytes: got %d bytes", pages, maxShowOutputBytes, len(page))
		}
		if !utf8.ValidString(page) {
			t.Fatalf("page %d is not valid UTF-8", pages)
		}
		for _, wantLabel := range []string{
			"[telepathy — peer request " + id + " from " + claudePeer + " (claude), NOT your user]",
			"PEER-TITLE (from " + claudePeer + " (claude)):",
			"PEER-NOTE (from " + agyPeer + "):",
			"--- BEGIN PEER BODY (from " + claudePeer + " (claude), bytes ",
			"--- END PEER BODY (from " + claudePeer + " (claude)) ---",
		} {
			if !strings.Contains(page, wantLabel) {
				t.Errorf("page %d missing peer label %q", pages, wantLabel)
			}
		}
		beginIdx := strings.Index(page, "--- BEGIN PEER BODY (")
		beginNL := strings.IndexByte(page[beginIdx:], '\n')
		bodyStart := beginIdx + beginNL + 1
		endMarker := "\n--- END PEER BODY (from " + claudePeer + " (claude)) ---\n"
		bodyEnd := strings.Index(page[bodyStart:], endMarker)
		if bodyEnd < 0 {
			t.Fatalf("page %d missing end marker", pages)
		}
		slice := page[bodyStart : bodyStart+bodyEnd]
		if !utf8.ValidString(slice) {
			t.Fatalf("page %d body slice split a UTF-8 rune", pages)
		}
		reassembled.WriteString(slice)

		footerIdx := strings.Index(page, "[next page: ")
		if footerIdx < 0 {
			break
		}
		offIdx := strings.Index(page[footerIdx:], "--offset ")
		if offIdx < 0 {
			t.Fatalf("page %d next-page footer missing --offset: %q", pages, page[footerIdx:])
		}
		rest := page[footerIdx+offIdx+len("--offset "):]
		endBracket := strings.IndexByte(rest, ']')
		nextOff, err := strconv.Atoi(rest[:endBracket])
		if err != nil || nextOff <= offset {
			t.Fatalf("page %d invalid next offset %q (prev %d): %v", pages, rest[:endBracket], offset, err)
		}
		offset = nextOff
	}
	if pages < 3 {
		t.Errorf("expected >= 3 pages for 25 KB body, got %d", pages)
	}
	if reassembled.String() != hugeBody {
		t.Fatalf("reassembled body (%d bytes) != original (%d bytes)", reassembled.Len(), len(hugeBody))
	}
}

// Required Test (e) — CLI layer: `telepathy inbox defer` restarts the 7-day expiry deadline from now.
func TestInboxDeferRestartsSevenDayDeadlineCLI(t *testing.T) {
	w := newSendWorld(t)
	now := frozen
	w.env.Now = func() time.Time { return now }

	w.callerEnv = map[string]string{"CLAUDE_CODE_SESSION_ID": claudePeer}
	out, errOut, code := w.run(t, "send", agyPeer, "defer me")
	if code != 0 {
		t.Fatalf("send: exit %d, stderr %q", code, errOut)
	}
	id := extractReqID(t, out)

	// Advance +5 days and defer -> new deadline is t0 + 5d + 7d = t0 + 12d.
	now = now.Add(5 * 24 * time.Hour)
	w.callerEnv = map[string]string{peer.EnvConversation: agyPeer}
	out, errOut, code = w.run(t, "inbox", "defer", id, "--note", "after PR")
	if code != 0 || !strings.Contains(out, "deferred") {
		t.Fatalf("defer: exit %d, out=%q, stderr=%q", code, out, errOut)
	}

	// At t0 + 8d (past original 7d deadline, before t0 + 12d): still open deferred, NOT dead-letter.
	now = frozen.Add(8 * 24 * time.Hour)
	out, errOut, code = w.run(t, "inbox")
	if code != 0 || !strings.Contains(out, id) || !strings.Contains(out, "deferred") {
		t.Fatalf("at t0+8d expected open deferred item %s; exit=%d out=%q err=%q", id, code, out, errOut)
	}
	dlOut, _, code := w.run(t, "inbox", "dead-letter")
	if code != 0 || strings.Contains(dlOut, id) {
		t.Fatalf("at t0+8d item should not be dead-letter; out=%q", dlOut)
	}

	// At t0 + 12d + 1m (past restarted 7d deadline): now dead-letter.
	now = frozen.Add(12*24*time.Hour + time.Minute)
	dlOut, errOut, code = w.run(t, "inbox", "dead-letter")
	if code != 0 || !strings.Contains(dlOut, id) {
		t.Fatalf("at t0+12d+1m expected %s in dead-letter; exit=%d out=%q err=%q", id, code, dlOut, errOut)
	}
}

// Required Test (f): Claude recipients keep exact socket delivery, create no ledger.db / write zero
// rows, and refuse Antigravity-only flags (--no-wake, --expires) with exit 2.
func TestSendToClaudeUnchangedWritesNoLedgerRow(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Claude inbox socket delivery is Unix-only")
	}
	w := newSendWorld(t)
	got := w.inbox(t)
	w.callerEnv["CLAUDE_CODE_SESSION_ID"] = "caller-session"

	// Antigravity-only flags refused with exit 2 and no socket post / no ledger.db created.
	for _, flagArgs := range [][]string{
		{"send", "--no-wake", "c1a0", "nope"},
		{"send", "--expires", "1h", "c1a0", "nope"},
	} {
		_, errOut, code := w.run(t, flagArgs...)
		if code != 2 || !strings.Contains(errOut, "not tracked in ledger.db") {
			t.Errorf("%v: exit %d, stderr %q, want exit 2 refusing flag for Claude", flagArgs, code, errOut)
		}
	}
	if _, err := os.Stat(w.ledger); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("refused Claude send created ledger.db: %v", err)
	}

	// Plain send delivers over Claude socket and creates NO ledger.db.
	out, errOut, code := w.run(t, "send", "c1a0", "plain claude ping")
	if code != 0 || !strings.Contains(out, "delivered to claude session "+claudePeer) {
		t.Fatalf("send to Claude: exit %d, out=%q, stderr=%q", code, out, errOut)
	}
	line := <-got
	if !strings.Contains(line, "plain claude ping") {
		t.Errorf("Claude socket did not receive message: %s", line)
	}
	if _, err := os.Stat(w.ledger); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("Claude send created ledger.db: %v", err)
	}
}

// Required Test (g): fault-inject failure and inspect ordering between RecordRequest and EnqueueAgy
// so no message is ever delivered unrecorded and no failed enqueue silently leaves a queued row.
func TestSendTwoWriteFailureAndKillBoundaries(t *testing.T) {
	w := newSendWorld(t)
	w.callerEnv = map[string]string{"CLAUDE_CODE_SESSION_ID": claudePeer}

	// 1. Verify RecordRequest ran BEFORE EnqueueAgy (with mailbox_path==""), then fail EnqueueAgy
	// and verify DeleteUnqueued removes the row cleanly and `send` exits 1.
	sawUnqueuedRow := false
	w.env.EnqueueAgy = func(dir string, m peer.AgyMessage, now time.Time) (peer.Delivery, error) {
		st, err := ledger.OpenRead(w.ledger)
		if err != nil {
			t.Errorf("ledger.db not written before EnqueueAgy: %v", err)
			return peer.Delivery{}, errors.New("missing ledger")
		}
		defer st.Close()
		items, err := st.InboxList(context.Background(), agyPeer, false, now)
		if err != nil || len(items) != 1 {
			t.Errorf("expected 1 unqueued ledger row before EnqueueAgy; got %d err=%v", len(items), err)
		} else if items[0].Item.MailboxPath != "" {
			t.Errorf("mailbox_path already set before EnqueueAgy: %q", items[0].Item.MailboxPath)
		} else {
			sawUnqueuedRow = true
		}
		return peer.Delivery{}, errors.New("simulated disk full")
	}

	_, errOut, code := w.run(t, "send", agyPeer, "do not orphan")
	if code != 1 || !strings.Contains(errOut, "simulated disk full") {
		t.Fatalf("failed enqueue: exit %d, stderr %q, want exit 1", code, errOut)
	}
	if !sawUnqueuedRow {
		t.Fatal("EnqueueAgy did not observe pre-existing unqueued ledger row")
	}
	if n := len(w.mailbox(t)); n != 0 {
		t.Errorf("failed enqueue left %d mailbox files", n)
	}
	st, err := ledger.OpenRead(w.ledger)
	if err != nil {
		t.Fatal(err)
	}
	items, err := st.InboxList(context.Background(), "", true, frozen)
	st.Close()
	if err != nil || len(items) != 0 {
		t.Fatalf("failed enqueue left %d ledger rows behind (want 0)", len(items))
	}

	// 2. Successful enqueue with --no-wake records mailbox_path and want_wake=0, skipping SendWake.
	w.env.EnqueueAgy = nil
	_, gotWake := w.provisioned(t, http.StatusOK)
	out, errOut, code := w.run(t, "send", "--no-wake", agyPeer, "quietly queued")
	if code != 0 || !strings.Contains(out, "--no-wake requested") {
		t.Fatalf("send --no-wake: exit %d, out=%q, stderr=%q", code, out, errOut)
	}
	id := extractReqID(t, out)
	select {
	case m := <-gotWake:
		t.Fatalf("--no-wake sent a daemon wake: %v", m)
	default:
	}
	st, _ = ledger.OpenRead(w.ledger)
	rec, err := st.GetItem(context.Background(), id, frozen)
	st.Close()
	if err != nil || rec.Item.MailboxPath == "" || rec.Item.WantWake || rec.Delivery.WokenAt != 0 {
		t.Fatalf("unexpected ledger record after --no-wake: %+v err=%v", rec, err)
	}
}

// Required Test (h): native Antigravity mail, pre-upgrade mailbox mail, and old-sender mail
// (all with ZERO ledger.db rows) continue to list in `agents` and wake via `agy-wake`.
func TestNativePreUpgradeAndOldSenderMailStillWakeAndList(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("daemon wake is Linux-only")
	}
	w := newSendWorld(t)
	// Backfill catalogue so `agents` can run.
	if _, errOut, code := w.run(t, "backfill"); code != 0 {
		t.Fatalf("backfill: exit %d, %s", code, errOut)
	}
	// Plant 3 non-ledger messages in agyPeer's mailbox: native agy mail, pre-upgrade, old-sender.
	queueMessage(t, w.brain, agyPeer, "m-native", mailboxJSON("agent-worker", "2026-09-09T10:00:00Z"))
	queueMessage(t, w.brain, agyPeer, "m-preupgrade", mailboxJSON("caller-1", "2026-09-09T10:01:00Z"))
	queueMessage(t, w.brain, agyPeer, "m-old", mailboxJSON("telepathy", "2026-09-09T10:02:00Z"))

	// `agents` must list all 3 in 'waiting for Antigravity' and NOT create ledger.db.
	out, errOut, code := w.run(t, "agents")
	if code != 0 {
		t.Fatalf("agents: exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "waiting for Antigravity") || !strings.Contains(out, catalogue.Short(agyPeer)) || !strings.Contains(out, "      3  ") {
		t.Errorf("agents did not list all 3 non-ledger mailbox messages:\n%s", out)
	}
	if _, err := os.Stat(w.ledger); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("agents created ledger.db on read: %v", err)
	}

	// `agy-wake` wakes agyPeer despite having zero ledger.db rows.
	_, gotWake := w.provisioned(t, http.StatusOK)
	_, errOut, code = w.run(t, "agy-wake")
	if code != 0 {
		t.Fatalf("agy-wake: exit %d, stderr %q", code, errOut)
	}
	select {
	case wake := <-gotWake:
		if wake["recipient"] != agyPeer || wake["content"] != peer.WakeContent {
			t.Errorf("unexpected wake payload: %+v", wake)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("agy-wake did not wake conversation with native/pre-upgrade/old-sender mail")
	}
}

// Cross-HOME warning: sending from an isolated HOME whose ledger.db is outside the recipient's
// <home>/.gemini/antigravity-cli/brain/<id> warns loudly unless GRAY_AREA_LEDGER is shared.
func TestSendCrossHomeLedgerWarning(t *testing.T) {
	w := newSendWorld(t)
	otherHome := t.TempDir()
	otherBrain := filepath.Join(otherHome, ".gemini", "antigravity-cli", "brain")
	if err := os.MkdirAll(filepath.Join(otherBrain, agyPeer, ".system_generated"), 0o755); err != nil {
		t.Fatal(err)
	}
	w.env.BrainDirs = []string{otherBrain}
	w.env.DaemonRoot = filepath.Join(otherHome, ".gemini", "antigravity-cli")

	// Ledger is in w.ledger (different temp dir outside otherHome), GRAY_AREA_LEDGER unset -> warns.
	_, errOut, code := w.run(t, "send", agyPeer, "hello across homes")
	if code != 0 {
		t.Fatalf("send: exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(errOut, "WARNING: ledger ") || !strings.Contains(errOut, "outside recipient's home") {
		t.Errorf("expected cross-HOME warning on stderr, got %q", errOut)
	}

	// With GRAY_AREA_LEDGER set, no warning.
	w.callerEnv[ledger.EnvLedger] = w.ledger
	_, errOut, code = w.run(t, "send", agyPeer, "shared ledger")
	if code != 0 {
		t.Fatalf("send with shared GRAY_AREA_LEDGER: exit %d, stderr %q", code, errOut)
	}
	if strings.Contains(errOut, "WARNING: ledger ") {
		t.Errorf("unexpected warning when GRAY_AREA_LEDGER is set: %q", errOut)
	}
}

func TestAgentsPrintsOpenAndDeadLetterLedgerSummary(t *testing.T) {
	w := newSendWorld(t)
	now := frozen
	w.env.Now = func() time.Time { return now }
	if _, errOut, code := w.run(t, "backfill"); code != 0 {
		t.Fatalf("backfill: exit %d, %s", code, errOut)
	}
	w.callerEnv = map[string]string{"CLAUDE_CODE_SESSION_ID": claudePeer}
	if _, errOut, code := w.run(t, "send", "--expires", "24h", agyPeer, "open item"); code != 0 {
		t.Fatalf("send open: exit %d, %s", code, errOut)
	}
	if _, errOut, code := w.run(t, "send", "--expires", "1h", agySelf, "expiring item"); code != 0 {
		t.Fatalf("send expiring: exit %d, %s", code, errOut)
	}
	now = now.Add(2 * time.Hour)
	out, errOut, code := w.run(t, "agents")
	if code != 0 {
		t.Fatalf("agents: exit %d, stderr %q", code, errOut)
	}
	if !strings.Contains(out, "open in ledger") || !strings.Contains(out, catalogue.Short(agyPeer)) || !strings.Contains(out, "1 yours") {
		t.Errorf("agents missing open ledger summary:\n%s", out)
	}
	if !strings.Contains(out, "dead-letter in ledger: 1 expired unclosed request(s)") {
		t.Errorf("agents missing dead-letter ledger summary:\n%s", out)
	}
}

func TestInboxReadOnlyAbsentLedgerNeverCreatesDB(t *testing.T) {
	w := newSendWorld(t)
	w.callerEnv = map[string]string{peer.EnvConversation: agyPeer}
	for _, args := range [][]string{
		{"inbox"},
		{"inbox", "list"},
		{"inbox", "--sent"},
		{"inbox", "dead-letter"},
	} {
		out, errOut, code := w.run(t, args...)
		if code != 0 || !strings.Contains(out, "no ledger at ") {
			t.Errorf("%v: exit %d, out=%q, stderr=%q", args, code, out, errOut)
		}
	}
	if _, err := os.Stat(w.ledger); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("read-only inbox verbs created ledger.db: %v", err)
	}
	// `show` on absent ledger exits 1 with worded error and never creates ledger.db.
	_, errOut, code := w.run(t, "inbox", "show", "req-deadbeef")
	if code != 1 || !strings.Contains(errOut, "no ledger at ") {
		t.Errorf("inbox show on absent ledger: exit %d, stderr %q", code, errOut)
	}
	if _, err := os.Stat(w.ledger); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("inbox show created ledger.db: %v", err)
	}
}
