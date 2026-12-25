package ledger

import (
	"context"
	"database/sql"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite"
)

func TestOpenReadAbsentDoesNotCreate(t *testing.T) {
	p := filepath.Join(t.TempDir(), "nested", "ledger.db")
	st, err := OpenRead(p)
	if !errors.Is(err, fs.ErrNotExist) {
		if st != nil {
			st.Close()
		}
		t.Fatalf("OpenRead(absent) err = %v, want fs.ErrNotExist", err)
	}
	if _, statErr := os.Stat(p); !errors.Is(statErr, fs.ErrNotExist) {
		t.Fatalf("OpenRead created %s", p)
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
		if dfi, err := os.Stat(dir); err != nil || dfi.Mode().Perm() != 0o700 {
			t.Errorf("dir perm = %v (err=%v), want 0700", dfi, err)
		}
		if ffi, err := os.Stat(p); err != nil || ffi.Mode().Perm() != 0o600 {
			t.Errorf("file perm = %v (err=%v), want 0600", ffi, err)
		}
	}
	var v int
	if err := st.db.QueryRow(`PRAGMA user_version`).Scan(&v); err != nil || v != SchemaVersion {
		t.Fatalf("user_version = (%d, %v), want %d", v, err, SchemaVersion)
	}
}

func TestOpenAndOpenReadRefuseForeignAndNewerDBs(t *testing.T) {
	t.Run("foreign_v0", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "other.db")
		createRawDB(t, p, `CREATE TABLE notes (id INT PRIMARY KEY);`)
		if _, err := Open(p, DefaultBusyTimeout); err == nil || !strings.Contains(err.Error(), "not a gray-area ledger") {
			t.Fatalf("Open(foreign v0) = %v", err)
		}
		if _, err := OpenRead(p); err == nil || !strings.Contains(err.Error(), "not a gray-area ledger") {
			t.Fatalf("OpenRead(foreign v0) = %v", err)
		}
		assertJournalMode(t, p, "delete")
	})
	t.Run("foreign_v1_extra_table", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "extra.db")
		st, err := Open(p, DefaultBusyTimeout)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := st.db.Exec(`CREATE TABLE rogue (x INT);`); err != nil {
			t.Fatal(err)
		}
		st.Close()
		if _, err := Open(p, DefaultBusyTimeout); err == nil || !strings.Contains(err.Error(), "not a gray-area ledger") {
			t.Fatalf("Open(extra) = %v", err)
		}
	})
	t.Run("newer_v2", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "v2.db")
		createRawDB(t, p, `CREATE TABLE items (id TEXT PRIMARY KEY); CREATE TABLE future_v2 (x INT); PRAGMA user_version = 2;`)
		if _, err := Open(p, DefaultBusyTimeout); err == nil || !strings.Contains(err.Error(), "newer than supported version") {
			t.Fatalf("Open(v2) = %v", err)
		}
		if _, err := OpenRead(p); err == nil || !strings.Contains(err.Error(), "newer than supported version") {
			t.Fatalf("OpenRead(v2) = %v", err)
		}
		assertJournalMode(t, p, "delete")
	})
}

func createRawDB(t *testing.T, path, sqlText string) {
	t.Helper()
	uri, err := uriFor(path, "")
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if _, err := db.Exec(sqlText); err != nil {
		t.Fatal(err)
	}
}

func assertJournalMode(t *testing.T, path, want string) {
	t.Helper()
	uri, err := uriFor(path, readQuery)
	if err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var mode string
	if err := db.QueryRow(`PRAGMA journal_mode`).Scan(&mode); err != nil {
		t.Fatal(err)
	}
	if strings.ToLower(mode) != want {
		t.Errorf("journal_mode = %q, want %q", mode, want)
	}
}

// Required Test (e): defer restarts the 7-day deadline from the moment of deferral.
func TestDeferRestartsSevenDayDeadline(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ledger.db"), DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	it, err := st.RecordRequest(ctx, RequestInput{
		SenderID: "claude-1", SenderHarness: "claude",
		RecipientID: "agy-1", Body: "check PR", WantWake: true,
		Now: t0, ExpiresAt: t0.Add(DefaultRequestTTL),
	})
	if err != nil {
		t.Fatal(err)
	}

	// Defer at t0 + 5 days: deadline must move to t0 + 5d + 7d = t0 + 12d!
	tDefer := t0.Add(5 * 24 * time.Hour)
	rec, err := st.SetState(ctx, it.ID, "agy-1", StateDeferred, "after CI", tDefer)
	if err != nil {
		t.Fatalf("SetState(defer): %v", err)
	}
	wantExp := tDefer.Add(DefaultRequestTTL).Unix()
	if rec.Item.ExpiresAt != wantExp {
		t.Fatalf("after defer at t0+5d, expires_at = %d, want %d (t0+12d)", rec.Item.ExpiresAt, wantExp)
	}

	// At t0 + 8d (past original 7d deadline!), item MUST STILL be deferred (NOT dead_letter).
	got, err := st.GetItem(ctx, it.ID, t0.Add(8*24*time.Hour))
	if err != nil || got.Delivery.State != StateDeferred {
		t.Fatalf("at t0+8d state = (%v, %v), want deferred", got.Delivery.State, err)
	}
	// At t0 + 12d + 1s (past restarted deadline), item becomes effective dead_letter.
	gotLate, err := st.GetItem(ctx, it.ID, tDefer.Add(DefaultRequestTTL+time.Second))
	if err != nil || gotLate.Delivery.State != StateDeadLetter {
		t.Fatalf("at t0+12d+1s state = (%v, %v), want dead_letter", gotLate.Delivery.State, err)
	}
}

// Required Test (c): Each expiry gives exactly one notice; survives later claim/done/decline;
// racing a claim between reap and Claude socket dispatch sends zero false notice; expire -> claim ->
// expire again gives a second notice.
func TestDeadLetterNoticeLifecycleAndRaces(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ledger.db"), DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	t0 := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)

	// Case 1: Antigravity sender — owed notice survives a later claim AND a later done/decline by another session.
	itAgy, err := st.RecordRequest(ctx, RequestInput{
		SenderID: "agy-sender", SenderHarness: "antigravity",
		RecipientID: "agy-orig", Body: "for agy-orig", WantWake: true,
		Now: t0, ExpiresAt: t0.Add(DefaultRequestTTL),
	})
	if err != nil {
		t.Fatal(err)
	}
	tExp1 := t0.Add(DefaultRequestTTL + time.Minute)
	// Claim by another session BEFORE ReapDeadLetters ran (effective dead-letter!).
	claimed, err := st.Claim(ctx, itAgy.ID, "agy-claimer", "antigravity", "taking over", tExp1)
	if err != nil {
		t.Fatalf("Claim: %v", err)
	}
	// Immutable original recipient_id preserved!
	if claimed.Item.RecipientID != "agy-orig" || claimed.Delivery.OwnerSessionID != "agy-claimer" {
		t.Fatalf("claim overwrote original recipient: item.RecipientID=%q owner=%q", claimed.Item.RecipientID, claimed.Delivery.OwnerSessionID)
	}
	// Antigravity sender STILL has its owed notice for expiry_seq=1 despite the claim!
	owed, err := st.UnreadDeadLetterNotices(ctx, "agy-sender", tExp1.Add(time.Minute))
	if err != nil || len(owed) != 1 || owed[0].ItemID != itAgy.ID || owed[0].ExpirySeq != 1 || owed[0].CurrentState != StateAcked {
		t.Fatalf("owed after claim = (%+v, %v), want 1 notice (seq=1, current=acked)", owed, err)
	}
	// Even after claimer marks it done, the owed notice still survives until sender clears it!
	if _, err := st.SetState(ctx, itAgy.ID, "agy-claimer", StateDone, "finished", tExp1.Add(2*time.Minute)); err != nil {
		t.Fatalf("SetState(done): %v", err)
	}
	owed2, err := st.UnreadDeadLetterNotices(ctx, "agy-sender", tExp1.Add(3*time.Minute))
	if err != nil || len(owed2) != 1 || owed2[0].CurrentState != StateDone {
		t.Fatalf("owed after done = (%+v, %v), want 1 notice (current=done)", owed2, err)
	}
	// Sender runs inbox --sent -> clears the owed notice once.
	cleared, err := st.ClearSenderNotices(ctx, "agy-sender", tExp1.Add(4*time.Minute))
	if err != nil || cleared != 1 {
		t.Fatalf("ClearSenderNotices = (%d, %v), want 1", cleared, err)
	}
	owedAfter, err := st.UnreadDeadLetterNotices(ctx, "agy-sender", tExp1.Add(5*time.Minute))
	if err != nil || len(owedAfter) != 0 {
		t.Fatalf("owed after clear = (%+v, %v), want 0", owedAfter, err)
	}

	// Case 2: Claude sender — race a Claim between ReapDeadLetters and ClaimNoticeForSocketDispatch,
	// then expire a SECOND time -> second expiry gives a clean second notice!
	itClaude, err := st.RecordRequest(ctx, RequestInput{
		SenderID: "claude-sender", SenderHarness: "claude",
		RecipientID: "agy-orig2", Body: "for agy-orig2", WantWake: true,
		Now: t0, ExpiresAt: t0.Add(DefaultRequestTTL),
	})
	if err != nil {
		t.Fatal(err)
	}
	claudeOwed1, err := st.ReapDeadLetters(ctx, tExp1)
	if err != nil || len(claudeOwed1) != 1 || claudeOwed1[0].ItemID != itClaude.ID || claudeOwed1[0].ExpirySeq != 1 {
		t.Fatalf("ReapDeadLetters #1 = (%+v, %v), want 1 notice (seq=1)", claudeOwed1, err)
	}
	// Race: another session claims it BEFORE the reaper dispatches the socket notice!
	if _, err := st.Claim(ctx, itClaude.ID, "agy-rescuing", "antigravity", "claimed", tExp1.Add(time.Second)); err != nil {
		t.Fatalf("raced Claim: %v", err)
	}
	// Reaper tries to claim the notice for socket dispatch -> MUST return false (row is NOT dead now!).
	ok, err := st.ClaimNoticeForSocketDispatch(ctx, claudeOwed1[0].ID, tExp1.Add(2*time.Second))
	if err != nil || ok {
		t.Fatalf("ClaimNoticeForSocketDispatch on claimed row = (%v, %v), want (false, nil)", ok, err)
	}

	// Now let the claimed item expire a SECOND time -> MUST produce exactly ONE second notice (expiry_seq=2)!
	tExp2 := tExp1.Add(DefaultRequestTTL + 2*time.Minute)
	claudeOwed2, err := st.ReapDeadLetters(ctx, tExp2)
	if err != nil || len(claudeOwed2) != 1 || claudeOwed2[0].ItemID != itClaude.ID || claudeOwed2[0].ExpirySeq != 2 {
		t.Fatalf("ReapDeadLetters #2 = (%+v, %v), want exactly 1 notice (seq=2)", claudeOwed2, err)
	}
	seq2ID := claudeOwed2[0].ID
	if ok, err := st.ClaimNoticeForSocketDispatch(ctx, seq2ID, tExp2.Add(time.Second)); err != nil || !ok {
		t.Fatalf("first dispatch claim on seq=2 = (%v, %v), want (true, nil)", ok, err)
	}
	if ok, err := st.ClaimNoticeForSocketDispatch(ctx, seq2ID, tExp2.Add(2*time.Second)); err != nil || ok {
		t.Fatalf("duplicate dispatch claim on seq=2 = (%v, %v), want (false, nil)", ok, err)
	}
}

func TestPruneClosedNeverDeletesOpenOrDeadLetter(t *testing.T) {
	ctx := context.Background()
	st, err := Open(filepath.Join(t.TempDir(), "ledger.db"), DefaultBusyTimeout)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	t0 := time.Date(2026, 10, 1, 10, 0, 0, 0, time.UTC)
	closedIt, _ := st.RecordRequest(ctx, RequestInput{SenderID: "s", SenderHarness: "claude", RecipientID: "a1", Body: "done", Now: t0, ExpiresAt: t0.Add(DefaultRequestTTL)})
	deadIt, _ := st.RecordRequest(ctx, RequestInput{SenderID: "s", SenderHarness: "claude", RecipientID: "a2", Body: "dead", Now: t0, ExpiresAt: t0.Add(DefaultRequestTTL)})
	openIt, _ := st.RecordRequest(ctx, RequestInput{SenderID: "s", SenderHarness: "claude", RecipientID: "a3", Body: "no-expiry", Now: t0})

	if _, err := st.SetState(ctx, closedIt.ID, "a1", StateDone, "ok", t0.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := st.ReapDeadLetters(ctx, t0.Add(8*24*time.Hour)); err != nil {
		t.Fatal(err)
	}

	// 40 days later: PruneClosed deletes ONLY closedIt, NEVER deadIt or openIt!
	n, err := st.PruneClosed(ctx, t0.Add(40*24*time.Hour))
	if err != nil || n != 1 {
		t.Fatalf("PruneClosed = (%d, %v), want (1, nil)", n, err)
	}
	if _, err := st.GetItem(ctx, closedIt.ID, t0.Add(40*24*time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Errorf("closed item survived 40d prune: %v", err)
	}
	if _, err := st.GetItem(ctx, deadIt.ID, t0.Add(40*24*time.Hour)); err != nil {
		t.Errorf("dead_letter item was pruned: %v", err)
	}
	if _, err := st.GetItem(ctx, openIt.ID, t0.Add(40*24*time.Hour)); err != nil {
		t.Errorf("open item was pruned: %v", err)
	}
}

func TestSliceUTF8SplitsCleanlyAndConcatenatesExact(t *testing.T) {
	orig := strings.Repeat("hello 世界 🚀 café — ", 600) // ~16 KB multibyte UTF-8
	var rejoined strings.Builder
	for off := 0; off < len(orig); {
		chunk, next := SliceUTF8(orig, off, 333)
		if !utf8.ValidString(chunk) {
			t.Fatalf("chunk at offset %d is invalid UTF-8", off)
		}
		if len(chunk) > 333 {
			t.Fatalf("chunk len %d > 333", len(chunk))
		}
		if next <= off {
			t.Fatalf("no progress at offset %d", off)
		}
		rejoined.WriteString(chunk)
		off = next
	}
	if rejoined.String() != orig {
		t.Fatalf("rejoined len %d != orig len %d", rejoined.Len(), len(orig))
	}
}

func TestConcurrentOpenAndWrite(t *testing.T) {
	ctx := context.Background()
	p := filepath.Join(t.TempDir(), "concurrent.db")
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)

	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			st, err := Open(p, 5*time.Second)
			if err != nil {
				errs <- err
				return
			}
			defer st.Close()
			it, err := st.RecordRequest(ctx, RequestInput{
				SenderID: "claude-1", SenderHarness: "claude",
				RecipientID: "agy-1", Body: "concurrent", WantWake: true,
				Now: now, ExpiresAt: now.Add(DefaultRequestTTL),
			})
			if err != nil {
				errs <- err
				return
			}
			if err := st.MarkQueued(ctx, it.ID, "/brain/agy-1/msg.json", now); err != nil {
				errs <- err
			}
		}()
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
	sum, err := ro.OpenSummaryForSession(ctx, "agy-1", now)
	if err != nil || sum.Pending != 8 || len(sum.Entries) != 5 {
		t.Fatalf("OpenSummaryForSession = (%+v, %v), want pending=8, entries=5", sum, err)
	}
}
