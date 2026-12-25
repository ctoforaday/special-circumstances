package ledger

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ctoforaday/special-circumstances/plugins/gray-area/tools/internal/peer"
)

func TestOpenReadAbsentDoesNotCreate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nonexistent", "ledger.db")
	st, err := OpenRead(p)
	if err == nil {
		st.Close()
		t.Fatal("OpenRead on absent path succeeded; want ErrNotExist")
	}
	if !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("OpenRead error = %v, want fs.ErrNotExist", err)
	}
	if _, statErr := os.Stat(p); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("OpenRead created file %s (stat err: %v)", p, statErr)
	}
}

func TestOpenReadRefusesWrites(t *testing.T) {
	p := filepath.Join(t.TempDir(), "ledger.db")
	rw, err := Open(p, DefaultBusyTimeout)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	rw.Close()

	ro, err := OpenRead(p)
	if err != nil {
		t.Fatalf("OpenRead: %v", err)
	}
	defer ro.Close()

	for _, stmt := range []string{
		`INSERT INTO items (id, sender_id, sender_harness, recipient_id, body, created_at) VALUES ('req-deadbeef', 's', 'claude', 'r', 'b', 1)`,
		`DELETE FROM items`,
		`CREATE TABLE sneaky (x INT)`,
	} {
		if _, err := ro.db.Exec(stmt); err == nil {
			t.Errorf("OpenRead permitted mutating statement: %s", stmt)
		}
	}
	// Defensive mode: PRAGMA writable_schema = 1 must stay 0.
	_, _ = ro.db.Exec(`PRAGMA writable_schema = 1`)
	var ws int
	if err := ro.db.QueryRow(`PRAGMA writable_schema`).Scan(&ws); err != nil {
		t.Fatalf("query writable_schema: %v", err)
	}
	if ws != 0 {
		t.Errorf("OpenRead allowed writable_schema = %d, want 0 (defensive mode off)", ws)
	}
}

func TestOpenPermissionsAndSchemaVersion(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "state")
	p := filepath.Join(dir, "ledger.db")
	st, err := Open(p, DefaultBusyTimeout)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer st.Close()

	if runtime.GOOS != "windows" {
		if fi, err := os.Stat(dir); err != nil || fi.Mode().Perm() != 0o700 {
			t.Errorf("dir perm = %o (err=%v), want 0700", fi.Mode().Perm(), err)
		}
		if fi, err := os.Stat(p); err != nil || fi.Mode().Perm() != 0o600 {
			t.Errorf("file perm = %o (err=%v), want 0600", fi.Mode().Perm(), err)
		}
	}
	var v int
	if err := st.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil || v != SchemaVersion {
		t.Fatalf("user_version = %d (err=%v), want %d", v, err, SchemaVersion)
	}
}

func TestOpenAndOpenReadRefuseForeignAndNewerDBs(t *testing.T) {
	makeDB := func(t *testing.T, stmts ...string) string {
		t.Helper()
		p := filepath.Join(t.TempDir(), "test.db")
		uri, err := uriFor(p, "")
		if err != nil {
			t.Fatal(err)
		}
		db, err := sql.Open("sqlite", uri)
		if err != nil {
			t.Fatal(err)
		}
		defer db.Close()
		for _, q := range stmts {
			if _, err := db.Exec(q); err != nil {
				t.Fatalf("exec %q: %v", q, err)
			}
		}
		return p
	}

	t.Run("foreign table refused", func(t *testing.T) {
		p := makeDB(t, `CREATE TABLE notes(id INTEGER PRIMARY KEY)`)
		if _, err := Open(p, DefaultBusyTimeout); err == nil || !strings.Contains(err.Error(), "not a gray-area ledger") {
			t.Fatalf("Open(foreign) = %v, want foreign refusal", err)
		}
		if _, err := OpenRead(p); err == nil || !strings.Contains(err.Error(), "not a gray-area ledger") {
			t.Fatalf("OpenRead(foreign) = %v, want foreign refusal", err)
		}
	})

	t.Run("extra table at v1 refused", func(t *testing.T) {
		p := makeDB(t, schemaDDL, `CREATE TABLE extra(x INT)`, `PRAGMA user_version = 1`)
		if _, err := Open(p, DefaultBusyTimeout); err == nil || !strings.Contains(err.Error(), "not a gray-area ledger") {
			t.Fatalf("Open(extra table) = %v, want foreign refusal", err)
		}
	})

	t.Run("newer version with extra tables reported as newer not foreign", func(t *testing.T) {
		p := makeDB(t, schemaDDL, `CREATE TABLE v2_future(x INT)`, `PRAGMA user_version = 2`)
		if _, err := Open(p, DefaultBusyTimeout); err == nil || !strings.Contains(err.Error(), "schema version 2, newer than supported version 1") {
			t.Fatalf("Open(v2) = %v, want newer-version refusal", err)
		}
		if _, err := OpenRead(p); err == nil || !strings.Contains(err.Error(), "schema version 2, newer than supported version 1") {
			t.Fatalf("OpenRead(v2) = %v, want newer-version refusal", err)
		}
	})
}

// Required Test (e): `defer` restarts the 7-day expiry deadline from the moment of deferral.
func TestDeferRestartsSevenDayDeadline(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ledger.db"), DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	t0 := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	item, err := st.RecordRequest(ctx, RequestInput{
		SenderID:      "claude-1",
		SenderHarness: "claude",
		RecipientID:   "agy-1",
		Title:         "Review PR",
		Body:          "Please review #1856",
		Now:           t0,
	})
	if err != nil {
		t.Fatal(err)
	}

	tDefer := t0.Add(5 * 24 * time.Hour)
	rec, err := st.SetState(ctx, item.ID, "agy-1", "agy-1", StateDeferred, "after current PR", tDefer)
	if err != nil {
		t.Fatalf("SetState(defer): %v", err)
	}
	wantExp := tDefer.Add(DefaultRequestTTL).UTC().Unix()
	if rec.Item.ExpiresAt != wantExp {
		t.Fatalf("expires_at after defer = %d, want %d (t0+5d+7d)", rec.Item.ExpiresAt, wantExp)
	}

	// At t0 + 8d (past original 7d deadline, before tDefer + 7d): still open deferred, NOT dead_letter!
	t8 := t0.Add(8 * 24 * time.Hour)
	got, err := st.GetItem(ctx, item.ID, t8)
	if err != nil {
		t.Fatal(err)
	}
	if got.Delivery.State != StateDeferred {
		t.Fatalf("at t0+8d state = %s, want deferred", got.Delivery.State)
	}

	// At tDefer + 7d + 1s: now effectively dead_letter.
	gotAfter, err := st.GetItem(ctx, item.ID, tDefer.Add(DefaultRequestTTL+time.Second))
	if err != nil {
		t.Fatal(err)
	}
	if gotAfter.Delivery.State != StateDeadLetter {
		t.Fatalf("at tDefer+7d+1s state = %s, want dead_letter", gotAfter.Delivery.State)
	}
}

func TestNoteAuthorPreservedAndClosedCannotFlip(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ledger.db"), DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	item, err := st.RecordRequest(ctx, RequestInput{
		SenderID: "claude-1", SenderHarness: "claude", RecipientID: "agy-1",
		Body: "body", Now: t0,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Recipient defers with a note -> note_author = "agy-1".
	rec, err := st.SetState(ctx, item.ID, "agy-1", "agy-1", StateDeferred, "recipient note", t0.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Delivery.Note != "recipient note" || rec.Delivery.NoteAuthor != "agy-1" {
		t.Fatalf("after defer: note=%q author=%q", rec.Delivery.Note, rec.Delivery.NoteAuthor)
	}

	// Expire -> another session claims WITHOUT a note -> preserves recipient's note AND note_author!
	tExp := t0.Add(DefaultRequestTTL + 2*time.Hour)
	claimed, err := st.Claim(ctx, item.ID, "agy-2", "antigravity", "agy-2", "", tExp)
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}
	if claimed.Delivery.Note != "recipient note" || claimed.Delivery.NoteAuthor != "agy-1" {
		t.Fatalf("Claim without note misattributed note: note=%q author=%q, want recipient note / agy-1",
			claimed.Delivery.Note, claimed.Delivery.NoteAuthor)
	}
	// Claim must refresh deadline to full 7 days from claim time.
	if claimed.Item.ExpiresAt < tExp.Add(DefaultRequestTTL-time.Minute).UTC().Unix() {
		t.Fatalf("Claim did not refresh full 7d deadline: got %d, want >= %d",
			claimed.Item.ExpiresAt, tExp.Add(DefaultRequestTTL-time.Minute).UTC().Unix())
	}

	// Done WITHOUT a note -> STILL preserves note_author = "agy-1" while actor_session_id = "agy-2"!
	doneRec, err := st.SetState(ctx, item.ID, "agy-2", "agy-2", StateDone, "", tExp.Add(time.Minute))
	if err != nil {
		t.Fatalf("SetState(done): %v", err)
	}
	if doneRec.Delivery.Note != "recipient note" || doneRec.Delivery.NoteAuthor != "agy-1" || doneRec.Delivery.ActorSessionID != "agy-2" {
		t.Fatalf("done without note: note=%q author=%q actor=%q",
			doneRec.Delivery.Note, doneRec.Delivery.NoteAuthor, doneRec.Delivery.ActorSessionID)
	}

	// Flipping a closed item (done -> declined or done -> done) MUST be refused with ErrAlreadyClose!
	for _, target := range []State{StateDeclined, StateDone, StateAcked, StateDeferred} {
		if _, err := st.SetState(ctx, item.ID, "agy-2", "agy-2", target, "flip", tExp.Add(2*time.Minute)); !errors.Is(err, ErrAlreadyClose) {
			t.Errorf("SetState(closed -> %s) = %v, want ErrAlreadyClose", target, err)
		}
	}
}

func TestOwnershipAndStateTransitionGuards(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ledger.db"), DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	item, err := st.RecordRequest(ctx, RequestInput{
		SenderID: "claude-1", SenderHarness: "claude", RecipientID: "agy-1",
		Body: "body", Now: t0,
	})
	if err != nil {
		t.Fatal(err)
	}

	// Cannot claim a live non-dead-letter item.
	if _, err := st.Claim(ctx, item.ID, "agy-2", "antigravity", "agy-2", "", t0.Add(time.Hour)); !errors.Is(err, ErrNotDead) {
		t.Fatalf("Claim(live) = %v, want ErrNotDead", err)
	}

	// Stranger cannot ack, defer, done, or decline a live item, and error must NOT print a --session bypass hint.
	for _, target := range []State{StateAcked, StateDeferred, StateDone, StateDeclined} {
		_, err := st.SetState(ctx, item.ID, "agy-stranger", "agy-stranger", target, "", t0.Add(time.Hour))
		if !errors.Is(err, ErrNotOwner) {
			t.Errorf("SetState(stranger, %s) = %v, want ErrNotOwner", target, err)
		}
		if err != nil && strings.Contains(err.Error(), "--session") {
			t.Errorf("ErrNotOwner leaked --session bypass hint: %v", err)
		}
	}

	// Expired item: cannot ack or defer directly (must claim first).
	tExp := t0.Add(DefaultRequestTTL + time.Hour)
	for _, target := range []State{StateAcked, StateDeferred} {
		if _, err := st.SetState(ctx, item.ID, "agy-1", "agy-1", target, "", tExp); !errors.Is(err, ErrDeadLetter) {
			t.Errorf("SetState(dead_letter, %s) = %v, want ErrDeadLetter", target, err)
		}
	}

	// Human shell override on live item records realActorID = "shell" while matching expectedOwnerID = "agy-1".
	item2, err := st.RecordRequest(ctx, RequestInput{
		SenderID: "claude-1", SenderHarness: "claude", RecipientID: "agy-1",
		Body: "body2", Now: t0,
	})
	if err != nil {
		t.Fatal(err)
	}
	rec2, err := st.SetState(ctx, item2.ID, "agy-1", "shell", StateAcked, "operator ack", t0.Add(time.Minute))
	if err != nil {
		t.Fatalf("shell override ack: %v", err)
	}
	if rec2.Delivery.ActorSessionID != "shell" || rec2.Delivery.NoteAuthor != "shell" {
		t.Fatalf("shell override recorded wrong actor/author: actor=%q author=%q",
			rec2.Delivery.ActorSessionID, rec2.Delivery.NoteAuthor)
	}
}

// Required Test (c) — shared dispatcher:
//   - live Claude sender receives 1 notice per expiry
//   - offline Claude sender stays owed (dispatched_at = 0) and receives its 1 notice on later sweep when live
//   - item claimed or closed BEFORE first sweep STILL sends 1 truthful notice ("expired at ...; since claimed/marked ...")
//   - expire -> claim -> expire again produces a 2nd notice
//   - Antigravity sender receives 1 notice via its native mailbox
//   - 8 concurrent dispatches deliver exactly 1 notice
func TestDispatchDeadLetterNoticesLifecycleRacesAndOfflineRetry(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ledger.db"), DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	sessionsDir := t.TempDir()
	brainDir := t.TempDir()
	const claudeSender = "c1a0de00-0000-4000-8000-000000000001"
	const agySender = "a9e5e1f0-0000-4000-8000-000000000003"
	if err := os.MkdirAll(filepath.Join(brainDir, agySender, ".system_generated"), 0o755); err != nil {
		t.Fatal(err)
	}

	isClaudeLive := false
	claudeSock := filepath.Join(t.TempDir(), "c.sock")
	sfBytes, _ := json.Marshal(map[string]any{
		"pid": 7777, "sessionId": claudeSender, "cwd": "/w",
		"procStart": "start-7777", "pidDomain": "dom",
		"messagingSocketPath": claudeSock,
	})
	if err := os.WriteFile(filepath.Join(sessionsDir, "7777.json"), sfBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	var claudePosts []string
	var agyPosts []peer.AgyMessage

	t0 := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	now := t0
	env := DispatchEnv{
		SessionsDir:    sessionsDir,
		BrainDirs:      []string{brainDir},
		TelepathyBin:   "/bin/telepathy",
		Now:            func() time.Time { return now },
		LocalPidDomain: func() string { return "dom" },
		ProcStart: func(pid int) (string, bool) {
			if pid == 7777 && isClaudeLive {
				return "start-7777", true
			}
			return "", false
		},
		SendClaude: func(_, body string) (peer.Delivery, error) {
			mu.Lock()
			claudePosts = append(claudePosts, body)
			mu.Unlock()
			return peer.Delivery{Via: claudeSock}, nil
		},
		EnqueueAgy: func(dir string, m peer.AgyMessage, _ time.Time) (peer.Delivery, error) {
			mu.Lock()
			agyPosts = append(agyPosts, m)
			mu.Unlock()
			return peer.Delivery{Via: filepath.Join(dir, "msg.json")}, nil
		},
	}

	// 1. Offline Claude sender -> sweep 1 leaves notice owed (0 posts) -> Claude becomes live -> sweep 2 delivers 1 notice!
	item1, err := st.RecordRequest(ctx, RequestInput{
		SenderID: claudeSender, SenderHarness: "claude", RecipientID: "agy-target",
		Body: "offline retry", Now: t0,
	})
	if err != nil {
		t.Fatal(err)
	}
	now = t0.Add(DefaultRequestTTL + time.Hour)
	owed, err := st.ReapDeadLetters(ctx, now)
	if err != nil || len(owed) != 1 {
		t.Fatalf("ReapDeadLetters(1): owed=%+v err=%v", owed, err)
	}
	if n := DispatchDeadLetterNotices(ctx, st, owed, env); n != 0 {
		t.Fatalf("offline Claude got %d posts, want 0", n)
	}
	// Now Claude comes online; next sweep MUST retry and deliver!
	isClaudeLive = true
	owed, err = st.ReapDeadLetters(ctx, now.Add(time.Minute))
	if err != nil || len(owed) != 1 {
		t.Fatalf("offline notice was dropped instead of staying owed: owed=%+v err=%v", owed, err)
	}
	if n := DispatchDeadLetterNotices(ctx, st, owed, env); n != 1 {
		t.Fatalf("live Claude got %d posts, want 1", n)
	}
	if !strings.Contains(claudePosts[0], item1.ID) || !strings.Contains(claudePosts[0], "expired unclosed at ") {
		t.Errorf("unexpected dead-letter post: %s", claudePosts[0])
	}
	if strings.Contains(claudePosts[0], "reply with:") {
		t.Errorf("notice must not carry a reply command (loop risk): %s", claudePosts[0])
	}

	// 2. Claimed BEFORE first sweep -> Claude sender STILL gets 1 truthful notice ("since claimed by")!
	item2, err := st.RecordRequest(ctx, RequestInput{
		SenderID: claudeSender, SenderHarness: "claude", RecipientID: "agy-target",
		Body: "claimed before sweep", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(DefaultRequestTTL + time.Hour)
	if _, err := st.Claim(ctx, item2.ID, "agy-rescuer", "antigravity", "agy-rescuer", "taking over", now); err != nil {
		t.Fatalf("Claim before sweep: %v", err)
	}
	owed, err = st.ReapDeadLetters(ctx, now)
	if err != nil || len(owed) != 1 {
		t.Fatalf("owed notice lost when claimed before sweep: owed=%+v err=%v", owed, err)
	}
	if n := DispatchDeadLetterNotices(ctx, st, owed, env); n != 1 {
		t.Fatalf("claimed-before-sweep notice sent %d, want 1", n)
	}
	last := claudePosts[len(claudePosts)-1]
	if !strings.Contains(last, item2.ID) || !strings.Contains(last, "since been claimed by agy-rescuer") || strings.Contains(last, "expired unclosed") {
		t.Errorf("claimed-before-sweep notice was not truthful: %s", last)
	}

	// 3. Re-expiry after claim -> produces a 2nd notice (expiry_seq = 2)!
	now = now.Add(DefaultRequestTTL + time.Hour)
	owed, err = st.ReapDeadLetters(ctx, now)
	if err != nil || len(owed) != 1 || owed[0].ExpirySeq != 2 {
		t.Fatalf("second expiry owed = %+v (err=%v), want 1 with ExpirySeq=2", owed, err)
	}
	// 8 concurrent dispatches must deliver EXACTLY ONE notice!
	var totalSent atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			totalSent.Add(int32(DispatchDeadLetterNotices(ctx, st, owed, env)))
		}()
	}
	wg.Wait()
	if totalSent.Load() != 1 {
		t.Fatalf("8 concurrent dispatches sent %d notices, want 1", totalSent.Load())
	}

	// 4. Antigravity sender closed BEFORE first sweep -> gets ONE truthful notice in its native mailbox!
	item3, err := st.RecordRequest(ctx, RequestInput{
		SenderID: agySender, SenderHarness: "antigravity", RecipientID: "agy-target",
		Body: "agy sent", Now: now,
	})
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(DefaultRequestTTL + time.Hour)
	if _, err := st.SetState(ctx, item3.ID, "other-closer", "other-closer", StateDone, "finished", now); err != nil {
		t.Fatalf("done on expired item3: %v", err)
	}
	owed, err = st.ReapDeadLetters(ctx, now)
	if err != nil || len(owed) != 1 {
		t.Fatalf("agy owed notice after done: owed=%+v err=%v", owed, err)
	}
	if n := DispatchDeadLetterNotices(ctx, st, owed, env); n != 1 {
		t.Fatalf("agy mailbox notice sent %d, want 1", n)
	}
	if len(agyPosts) != 1 || agyPosts[0].Recipient != agySender || !strings.Contains(agyPosts[0].Content, "since been marked done by other-closer") {
		t.Fatalf("unexpected agy mailbox notice: %+v", agyPosts)
	}
	// Subsequent sweep sends 0 repeats.
	owed, _ = st.ReapDeadLetters(ctx, now.Add(time.Hour))
	if len(owed) != 0 {
		t.Fatalf("expected 0 remaining owed notices, got %+v", owed)
	}
}

func TestPruneClosedNeverDeletesOpenOrDeadLetter(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ledger.db"), DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	t0 := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC)
	closedItem, _ := st.RecordRequest(ctx, RequestInput{
		SenderID: "s", SenderHarness: "claude", RecipientID: "r", Body: "closed", Now: t0,
	})
	deadItem, _ := st.RecordRequest(ctx, RequestInput{
		SenderID: "s", SenderHarness: "claude", RecipientID: "r", Body: "dead", Now: t0,
	})
	if _, err := st.SetState(ctx, closedItem.ID, "r", "r", StateDone, "", t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	tLate := t0.Add(40 * 24 * time.Hour)
	if _, err := st.ReapDeadLetters(ctx, tLate); err != nil {
		t.Fatal(err)
	}
	n, err := st.PruneClosed(ctx, tLate)
	if err != nil || n != 1 {
		t.Fatalf("PruneClosed = %d (err=%v), want 1", n, err)
	}
	if _, err := st.GetItem(ctx, closedItem.ID, tLate); !errors.Is(err, ErrNotFound) {
		t.Errorf("closedItem still present: %v", err)
	}
	if got, err := st.GetItem(ctx, deadItem.ID, tLate); err != nil || got.Delivery.State != StateDeadLetter {
		t.Errorf("deadItem pruned or wrong state: %+v err=%v", got, err)
	}
}

func TestSliceUTF8ValidAndInvalidNonUTF8(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		checkUTF8 bool
	}{
		{"multibyte valid UTF-8", strings.Repeat("aé中🚀", 1500), true},
		{"20KB raw 0x80 continuation bytes", strings.Repeat("\x80", 20000), false},
		{"valid UTF-8 with stray 0x80 bytes", strings.Repeat("helloé\x80中🚀\x80", 1200), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var reassembled strings.Builder
			off := 0
			pages := 0
			for off < len(tc.body) {
				pages++
				if pages > 100 {
					t.Fatalf("SliceUTF8 stalled at offset %d/%d", off, len(tc.body))
				}
				chunk, next := SliceUTF8(tc.body, off, 333)
				if next <= off {
					t.Fatalf("SliceUTF8 did not advance: off=%d next=%d", off, next)
				}
				if len(chunk) > 333 {
					t.Fatalf("chunk len %d > 333", len(chunk))
				}
				if tc.checkUTF8 && !utf8.ValidString(chunk) {
					t.Fatalf("chunk split a UTF-8 rune at off=%d", off)
				}
				reassembled.WriteString(chunk)
				off = next
			}
			if reassembled.String() != tc.body {
				t.Fatalf("reassembled (%d bytes) != original (%d bytes)", reassembled.Len(), len(tc.body))
			}
		})
	}
}

func TestConcurrentOpenAndWrite(t *testing.T) {
	p := filepath.Join(t.TempDir(), "concurrent.db")
	const workers = 8
	var wg sync.WaitGroup
	errs := make(chan error, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			st, err := Open(p, DefaultBusyTimeout)
			if err != nil {
				errs <- err
				return
			}
			defer st.Close()
			_, err = st.RecordRequest(context.Background(), RequestInput{
				SenderID:      fmt.Sprintf("sender-%d", idx),
				SenderHarness: "claude",
				RecipientID:   "agy-1",
				Body:          fmt.Sprintf("hello %d", idx),
				Now:           time.Now(),
			})
			if err != nil {
				errs <- err
			}
		}(i)
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Fatalf("concurrent open/write failed: %v", err)
	}
	ro, err := OpenRead(p)
	if err != nil {
		t.Fatal(err)
	}
	defer ro.Close()
	items, err := ro.InboxList(context.Background(), "agy-1", false, time.Now())
	if err != nil || len(items) != workers {
		t.Fatalf("expected %d recorded items, got %d (err=%v)", workers, len(items), err)
	}
}
