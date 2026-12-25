package ledger

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io/fs"
	"math/rand/v2"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"

	"modernc.org/sqlite"
	sqlite3 "modernc.org/sqlite/lib"
)

const schemaDDL = `
CREATE TABLE IF NOT EXISTS items (
    id                TEXT PRIMARY KEY,
    sender_id         TEXT NOT NULL,
    sender_harness    TEXT NOT NULL,
    sender_cwd        TEXT NOT NULL DEFAULT '',
    recipient_id      TEXT NOT NULL,
    title             TEXT NOT NULL DEFAULT '',
    body              TEXT NOT NULL,
    want_wake         INTEGER NOT NULL DEFAULT 1,
    mailbox_path      TEXT NOT NULL DEFAULT '',
    created_at        INTEGER NOT NULL,
    expires_at        INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS idx_items_recipient ON items(recipient_id, expires_at);
CREATE INDEX IF NOT EXISTS idx_items_sender    ON items(sender_id, created_at);
CREATE INDEX IF NOT EXISTS idx_items_expires   ON items(expires_at);

CREATE TABLE IF NOT EXISTS deliveries (
    item_id          TEXT PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE,
    owner_session_id TEXT NOT NULL,
    owner_harness    TEXT NOT NULL,
    state            TEXT NOT NULL CHECK (state IN ('pending', 'acked', 'deferred', 'done', 'declined', 'dead_letter')),
    expiry_count     INTEGER NOT NULL DEFAULT 0,
    woken_at         INTEGER NOT NULL DEFAULT 0,
    woken_via        TEXT NOT NULL DEFAULT '',
    actor_session_id TEXT NOT NULL DEFAULT '',
    updated_at       INTEGER NOT NULL,
    note             TEXT NOT NULL DEFAULT ''
);
CREATE INDEX IF NOT EXISTS idx_deliveries_owner_state ON deliveries(owner_session_id, state);
CREATE INDEX IF NOT EXISTS idx_deliveries_state       ON deliveries(state, updated_at);

CREATE TABLE IF NOT EXISTS dead_letter_notices (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    item_id        TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
    expiry_seq     INTEGER NOT NULL,
    sender_id      TEXT NOT NULL,
    sender_harness TEXT NOT NULL,
    recipient_id   TEXT NOT NULL,
    expired_at     INTEGER NOT NULL,
    dispatched_at  INTEGER NOT NULL DEFAULT 0,
    UNIQUE(item_id, expiry_seq)
);
CREATE INDEX IF NOT EXISTS idx_dln_sender_owed ON dead_letter_notices(sender_id, dispatched_at);
`

var expectedTables = []string{"dead_letter_notices", "deliveries", "items"}

const readQuery = "mode=ro&_pragma=query_only(1)&_defensive=1&_pragma=busy_timeout(2000)"

func writeQuery(busyTimeout time.Duration) string {
	return fmt.Sprintf("_txlock=immediate"+
		"&_pragma=busy_timeout(%d)"+
		"&_pragma=journal_mode(WAL)"+
		"&_pragma=synchronous(NORMAL)"+
		"&_pragma=foreign_keys(1)", busyTimeout.Milliseconds())
}

// uriFor renders path as a SQLite `file:` URI so modernc honors `mode=ro` and escapes reserved
// path characters (`?`, `#`, `%`, Windows drive letters).
func uriFor(path, rawQuery string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", fmt.Errorf("ledger: resolving %s: %w", path, err)
	}
	p := filepath.ToSlash(abs)
	if !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	u := url.URL{Scheme: "file", Path: p, RawQuery: rawQuery}
	return u.String(), nil
}

type querier interface {
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

type dbClass int

const (
	classFresh dbClass = iota
	classCurrent
	classNewer
	classForeign
)

// classify inspects PRAGMA user_version FIRST (so a future v2 ledger with new tables is reported
// as newer-version, not foreign) and then checks the exact v1 table set.
func classify(q querier) (version int, class dbClass, tables []string, err error) {
	if err := q.QueryRow(`PRAGMA user_version`).Scan(&version); err != nil {
		return 0, classForeign, nil, err
	}
	if version > SchemaVersion {
		return version, classNewer, nil, nil
	}
	rows, err := q.Query(`SELECT name FROM sqlite_master WHERE type = 'table' AND name NOT LIKE 'sqlite\_%' ESCAPE '\' ORDER BY name`)
	if err != nil {
		return version, classForeign, nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return version, classForeign, nil, err
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		return version, classForeign, nil, err
	}
	switch {
	case version == 0 && len(tables) == 0:
		return 0, classFresh, nil, nil
	case version == SchemaVersion && slices.Equal(tables, expectedTables):
		return version, classCurrent, tables, nil
	default:
		return version, classForeign, tables, nil
	}
}

func newerRefusal(path string, v int) error {
	return fmt.Errorf("ledger: %s has schema version %d, newer than supported version %d — usually a newer gray-area wrote it while this session still runs an older binary; do not delete the ledger", path, v, SchemaVersion)
}

func foreignRefusal(path string, tables []string) error {
	if len(tables) == 0 {
		return fmt.Errorf("ledger: %s is not a gray-area ledger (unexpected schema version with no tables) — refusing to touch it; check `--ledger`", path)
	}
	return fmt.Errorf("ledger: %s is not a gray-area ledger (tables: %s) — refusing to touch it; check `--ledger`", path, strings.Join(tables, ", "))
}

func isBusy(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code()&0xff == sqlite3.SQLITE_BUSY
}

func isConstraint(err error) bool {
	var se *sqlite.Error
	return errors.As(err, &se) && se.Code()&0xff == sqlite3.SQLITE_CONSTRAINT
}

func busyBackoff(attempt int) time.Duration {
	base := 5 * time.Millisecond << min(attempt, 5)
	return base + rand.N(base)
}

// SQLiteStore implements Store backed by a single SQLite database file (`ledger.db`).
type SQLiteStore struct {
	db   *sql.DB
	path string
}

var _ Store = (*SQLiteStore)(nil)

// classifySnapshot reads PRAGMA user_version and sqlite_master inside a single read transaction
// so a concurrent initializer committing DDL + user_version cannot produce a torn (v=0, tables!=nil)
// read.
func classifySnapshot(db *sql.DB) (version int, class dbClass, tables []string, err error) {
	tx, err := db.BeginTx(context.Background(), &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return 0, classForeign, nil, err
	}
	defer func() { _ = tx.Rollback() }()
	return classify(tx)
}

// OpenRead opens an existing ledger.db strictly read-only (`mode=ro`, `query_only(1)`, `_defensive=1`).
// If path does not exist, it returns an error wrapping fs.ErrNotExist without creating the file.
func OpenRead(path string) (*SQLiteStore, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("ledger: empty ledger path")
	}
	if _, err := os.Stat(path); err != nil {
		return nil, fmt.Errorf("ledger: %w", err)
	}
	uri, err := uriFor(path, readQuery)
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, fmt.Errorf("ledger: open read-only %s: %w", path, err)
	}
	v, class, tables, err := classifySnapshot(db)
	if err != nil {
		db.Close()
		return nil, fmt.Errorf("ledger: classifying %s: %w", path, err)
	}
	switch class {
	case classCurrent:
		return &SQLiteStore{db: db, path: path}, nil
	case classNewer:
		db.Close()
		return nil, newerRefusal(path, v)
	case classFresh:
		db.Close()
		return nil, fmt.Errorf("ledger: %s is empty (uninitialized)", path)
	default:
		db.Close()
		return nil, foreignRefusal(path, tables)
	}
}

// Open opens ledger.db for reading and writing, creating it (directory 0700, file 0600) if absent.
// An existing non-empty file is classified read-only first so foreign or newer databases are
// refused before opening a write connection or altering journal_mode.
func Open(path string, busyTimeout time.Duration) (*SQLiteStore, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("ledger: empty ledger path")
	}
	if busyTimeout <= 0 {
		busyTimeout = DefaultBusyTimeout
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return nil, fmt.Errorf("ledger: %w", err)
	}
	deadline := time.Now().Add(busyTimeout)
	for attempt := 0; ; attempt++ {
		st, err := openOnce(path, busyTimeout)
		if err == nil {
			return st, nil
		}
		if !isBusy(err) {
			return nil, err
		}
		if !time.Now().Before(deadline) {
			return nil, fmt.Errorf("%w — still busy after %v", err, busyTimeout)
		}
		time.Sleep(busyBackoff(attempt))
	}
}

func openOnce(path string, busyTimeout time.Duration) (*SQLiteStore, error) {
	settled := false
	existed := false
	switch fi, err := os.Stat(path); {
	case err == nil:
		existed = true
		if fi.Size() > 0 {
			s, err := preclassify(path)
			if err != nil {
				return nil, err
			}
			settled = s
		}
	case !errors.Is(err, fs.ErrNotExist):
		return nil, fmt.Errorf("ledger: %w", err)
	}

	uri, err := uriFor(path, writeQuery(busyTimeout))
	if err != nil {
		return nil, err
	}
	db, err := sql.Open("sqlite", uri)
	if err != nil {
		return nil, fmt.Errorf("ledger: open %s: %w", path, err)
	}
	if settled {
		if err := db.Ping(); err != nil {
			db.Close()
			return nil, fmt.Errorf("ledger: opening %s: %w", path, err)
		}
		return &SQLiteStore{db: db, path: path}, nil
	}
	if err := settle(db, path); err != nil {
		db.Close()
		return nil, err
	}
	if !existed && runtime.GOOS != "windows" {
		_ = os.Chmod(path, 0o600)
	}
	return &SQLiteStore{db: db, path: path}, nil
}

func preclassify(path string) (settled bool, err error) {
	uri, err := uriFor(path, readQuery)
	if err != nil {
		return false, err
	}
	ro, err := sql.Open("sqlite", uri)
	if err != nil {
		return false, fmt.Errorf("ledger: open read-only %s: %w", path, err)
	}
	defer ro.Close()
	v, class, tables, err := classifySnapshot(ro)
	if err != nil {
		return false, fmt.Errorf("ledger: classifying %s: %w", path, err)
	}
	switch class {
	case classCurrent:
		return true, nil
	case classFresh:
		return false, nil
	case classNewer:
		return false, newerRefusal(path, v)
	default:
		return false, foreignRefusal(path, tables)
	}
}

func settle(db *sql.DB, path string) (err error) {
	tx, err := db.Begin()
	if err != nil {
		return fmt.Errorf("ledger: opening %s: %w", path, err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	v, class, tables, err := classify(tx)
	if err != nil {
		return fmt.Errorf("ledger: classifying %s: %w", path, err)
	}
	switch class {
	case classCurrent:
		if err = tx.Commit(); err != nil {
			return fmt.Errorf("ledger: committing %s: %w", path, err)
		}
		return nil
	case classNewer:
		return newerRefusal(path, v)
	case classForeign:
		return foreignRefusal(path, tables)
	case classFresh:
		if _, err = tx.Exec(schemaDDL); err != nil {
			return fmt.Errorf("ledger: schema: %w", err)
		}
		if _, err = tx.Exec(fmt.Sprintf(`PRAGMA user_version = %d`, SchemaVersion)); err != nil {
			return fmt.Errorf("ledger: setting user_version: %w", err)
		}
		if err = tx.Commit(); err != nil {
			return fmt.Errorf("ledger: committing %s: %w", path, err)
		}
		return nil
	default:
		return foreignRefusal(path, tables)
	}
}

// Close closes the underlying SQLite connection.
func (s *SQLiteStore) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

func isOpenState(st State) bool {
	return st == StatePending || st == StateAcked || st == StateDeferred
}

func effectiveState(st State, expiresAt, nowUnix int64) State {
	if isOpenState(st) && expiresAt > 0 && expiresAt < nowUnix {
		return StateDeadLetter
	}
	return st
}

// RecordRequest writes a durable peer request to an Antigravity conversation and its initial
// `pending` delivery atomically (before EnqueueAgy writes the mailbox file). Retries ID generation
// up to 5 times on PK constraint collision.
func (s *SQLiteStore) RecordRequest(ctx context.Context, in RequestInput) (Item, error) {
	if in.RecipientID == "" {
		return Item{}, errors.New("ledger: recipient_id is required")
	}
	if in.Body == "" {
		return Item{}, errors.New("ledger: body is required")
	}
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	var expiresUnix int64
	if !in.ExpiresAt.IsZero() {
		expiresUnix = in.ExpiresAt.UTC().Unix()
	}
	wantWakeInt := 0
	if in.WantWake {
		wantWakeInt = 1
	}

	var lastErr error
	for attempt := 0; attempt < 5; attempt++ {
		id, err := NewItemID()
		if err != nil {
			return Item{}, err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return Item{}, fmt.Errorf("ledger: begin record request: %w", err)
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO items (
				id, sender_id, sender_harness, sender_cwd, recipient_id,
				title, body, want_wake, mailbox_path, created_at, expires_at
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, '', ?, ?)`,
			id, in.SenderID, in.SenderHarness, in.SenderCWD, in.RecipientID,
			in.Title, in.Body, wantWakeInt, nowUnix, expiresUnix,
		)
		if err != nil {
			_ = tx.Rollback()
			if isConstraint(err) {
				lastErr = err
				continue
			}
			return Item{}, fmt.Errorf("ledger: insert request: %w", err)
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO deliveries (item_id, owner_session_id, owner_harness, state, expiry_count, woken_at, woken_via, actor_session_id, updated_at, note)
			VALUES (?, ?, 'antigravity', 'pending', 0, 0, '', '', ?, '')`,
			id, in.RecipientID, nowUnix,
		)
		if err != nil {
			_ = tx.Rollback()
			return Item{}, fmt.Errorf("ledger: insert delivery: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return Item{}, fmt.Errorf("ledger: commit request: %w", err)
		}
		return Item{
			ID:            id,
			SenderID:      in.SenderID,
			SenderHarness: in.SenderHarness,
			SenderCWD:     in.SenderCWD,
			RecipientID:   in.RecipientID,
			Title:         in.Title,
			Body:          in.Body,
			WantWake:      in.WantWake,
			CreatedAt:     nowUnix,
			ExpiresAt:     expiresUnix,
		}, nil
	}
	return Item{}, fmt.Errorf("ledger: failed to generate unique request id after 5 attempts: %w", lastErr)
}

// MarkQueued records the Antigravity mailbox path after peer.EnqueueAgy succeeds.
func (s *SQLiteStore) MarkQueued(ctx context.Context, itemID, mailboxPath string, now time.Time) error {
	if now.IsZero() {
		now = time.Now()
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("ledger: begin mark queued: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	res, err := tx.ExecContext(ctx, `UPDATE items SET mailbox_path = ? WHERE id = ?`, mailboxPath, itemID)
	if err != nil {
		return fmt.Errorf("ledger: mark queued %s: %w", itemID, err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		err = fmt.Errorf("ledger: mark queued %s: %w", itemID, ErrNotFound)
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE deliveries SET updated_at = ? WHERE item_id = ?`, now.UTC().Unix(), itemID)
	if err != nil {
		return fmt.Errorf("ledger: mark queued delivery %s: %w", itemID, err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("ledger: commit mark queued %s: %w", itemID, err)
	}
	return nil
}

// DeleteUnqueued removes a request whose peer.EnqueueAgy call failed cleanly (mailbox_path == ”).
func (s *SQLiteStore) DeleteUnqueued(ctx context.Context, itemID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM items WHERE id = ? AND mailbox_path = ''`, itemID)
	if err != nil {
		return fmt.Errorf("ledger: delete unqueued %s: %w", itemID, err)
	}
	return nil
}

// MarkWoken records that Antigravity's daemon accepted a wake for itemID.
func (s *SQLiteStore) MarkWoken(ctx context.Context, itemID, via string, now time.Time) error {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	res, err := s.db.ExecContext(ctx, `
		UPDATE deliveries
		SET woken_at = ?, woken_via = ?, updated_at = ?
		WHERE item_id = ?`, nowUnix, via, nowUnix, itemID)
	if err != nil {
		return fmt.Errorf("ledger: mark woken: %w", err)
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return fmt.Errorf("ledger: mark woken %s: %w", itemID, ErrNotFound)
	}
	return nil
}

// ReapDeadLetters transitions all expired open requests into `dead_letter`, increments
// expiry_count, records one dead_letter_notices row per expiry, and returns all owed Claude-sender
// notices (`dispatched_at = 0` and `sender_harness = 'claude'`) whose item is currently in
// `dead_letter`.
func (s *SQLiteStore) ReapDeadLetters(ctx context.Context, now time.Time) ([]DeadLetterNotice, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("ledger: begin reap dead letters: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	type expiredRow struct {
		itemID        string
		senderID      string
		senderHarness string
		recipientID   string
		expiryCount   int
	}
	rows, err := tx.QueryContext(ctx, `
		SELECT i.id, i.sender_id, i.sender_harness, i.recipient_id, d.expiry_count
		FROM items i
		JOIN deliveries d ON d.item_id = i.id
		WHERE d.state IN ('pending', 'acked', 'deferred')
		  AND i.expires_at > 0
		  AND i.expires_at < ?
		ORDER BY i.created_at ASC, i.id ASC`, nowUnix)
	if err != nil {
		return nil, fmt.Errorf("ledger: query expired requests: %w", err)
	}
	var expired []expiredRow
	for rows.Next() {
		var r expiredRow
		if scanErr := rows.Scan(&r.itemID, &r.senderID, &r.senderHarness, &r.recipientID, &r.expiryCount); scanErr != nil {
			rows.Close()
			err = scanErr
			return nil, err
		}
		expired = append(expired, r)
	}
	if err = rows.Close(); err != nil {
		return nil, err
	}
	if err = rows.Err(); err != nil {
		return nil, err
	}

	for _, r := range expired {
		nextSeq := r.expiryCount + 1
		if _, err = tx.ExecContext(ctx, `
			UPDATE deliveries
			SET state = 'dead_letter', expiry_count = ?, updated_at = ?
			WHERE item_id = ?`, nextSeq, nowUnix, r.itemID); err != nil {
			return nil, fmt.Errorf("ledger: mark dead_letter %s: %w", r.itemID, err)
		}
		dispatched := int64(0)
		if r.senderHarness == "shell" || r.senderID == "" || r.senderID == "shell" {
			dispatched = -1
		}
		if _, err = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO dead_letter_notices (item_id, expiry_seq, sender_id, sender_harness, recipient_id, expired_at, dispatched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			r.itemID, nextSeq, r.senderID, r.senderHarness, r.recipientID, nowUnix, dispatched); err != nil {
			return nil, fmt.Errorf("ledger: insert dead_letter_notice %s: %w", r.itemID, err)
		}
	}

	// Collect owed Claude-sender notices for the current expiry whose item is still dead_letter.
	nrows, err := tx.QueryContext(ctx, `
		SELECT n.id, n.item_id, n.expiry_seq, n.sender_id, n.sender_harness, n.recipient_id, d.state, n.expired_at, n.dispatched_at
		FROM dead_letter_notices n
		JOIN deliveries d ON d.item_id = n.item_id
		WHERE n.sender_harness = 'claude'
		  AND n.dispatched_at = 0
		  AND d.state = 'dead_letter'
		  AND n.expiry_seq = d.expiry_count
		ORDER BY n.id ASC`)
	if err != nil {
		return nil, fmt.Errorf("ledger: query owed claude notices: %w", err)
	}
	var owed []DeadLetterNotice
	for nrows.Next() {
		var n DeadLetterNotice
		var st string
		if scanErr := nrows.Scan(&n.ID, &n.ItemID, &n.ExpirySeq, &n.SenderID, &n.SenderHarness, &n.RecipientID, &st, &n.ExpiredAt, &n.DispatchedAt); scanErr != nil {
			nrows.Close()
			err = scanErr
			return nil, err
		}
		n.CurrentState = State(st)
		owed = append(owed, n)
	}
	if err = nrows.Close(); err != nil {
		return nil, err
	}
	if err = nrows.Err(); err != nil {
		return nil, err
	}
	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("ledger: commit reap dead letters: %w", err)
	}
	return owed, nil
}

// ClaimNoticeForSocketDispatch atomically claims a Claude dead-letter notice for socket dispatch
// ONLY if the item is still in state='dead_letter' at this exact instant and not yet dispatched.
// If another session claimed or closed the item between reap and dispatch, returns (false, nil).
func (s *SQLiteStore) ClaimNoticeForSocketDispatch(ctx context.Context, noticeID int64, now time.Time) (bool, error) {
	if now.IsZero() {
		now = time.Now()
	}
	res, err := s.db.ExecContext(ctx, `
		UPDATE dead_letter_notices
		SET dispatched_at = ?
		WHERE id = ?
		  AND dispatched_at = 0
		  AND EXISTS (
		      SELECT 1 FROM deliveries d
		      WHERE d.item_id = dead_letter_notices.item_id
		        AND d.state = 'dead_letter'
		        AND d.expiry_count = dead_letter_notices.expiry_seq
		  )`, now.UTC().Unix(), noticeID)
	if err != nil {
		return false, fmt.Errorf("ledger: claim notice %d: %w", noticeID, err)
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}

// MarkNoticeOffline marks a previously claimed socket notice as offline/undelivered (-1) so it
// is not retried.
func (s *SQLiteStore) MarkNoticeOffline(ctx context.Context, noticeID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE dead_letter_notices SET dispatched_at = -1 WHERE id = ?`, noticeID)
	if err != nil {
		return fmt.Errorf("ledger: mark notice offline %d: %w", noticeID, err)
	}
	return nil
}

// PruneClosed physically deletes ONLY explicitly closed requests (`done`, `declined`) older than
// ClosedRetention (30 days). Open and dead_letter requests are NEVER auto-deleted.
func (s *SQLiteStore) PruneClosed(ctx context.Context, now time.Time) (int64, error) {
	if now.IsZero() {
		now = time.Now()
	}
	cutoff := now.Add(-ClosedRetention).UTC().Unix()
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM items
		WHERE id IN (
			SELECT item_id FROM deliveries
			WHERE state IN ('done', 'declined')
			  AND updated_at < ?
		)`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("ledger: prune closed: %w", err)
	}
	n, _ := res.RowsAffected()
	return n, nil
}

// OpenSummaryForSession returns counts and up to 5 oldest non-expired open requests owned by
// sessionID for Antigravity's read-only PreInvocation(0) pointer.
func (s *SQLiteStore) OpenSummaryForSession(ctx context.Context, sessionID string, now time.Time) (OpenSummary, error) {
	if sessionID == "" {
		return OpenSummary{}, nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	var sum OpenSummary
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(SUM(CASE WHEN d.state = 'pending' THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN d.state = 'acked' THEN 1 ELSE 0 END), 0),
		       COALESCE(SUM(CASE WHEN d.state = 'deferred' THEN 1 ELSE 0 END), 0)
		FROM items i
		JOIN deliveries d ON d.item_id = i.id
		WHERE d.owner_session_id = ?
		  AND d.state IN ('pending', 'acked', 'deferred')
		  AND (i.expires_at = 0 OR i.expires_at >= ?)`, sessionID, nowUnix).
		Scan(&sum.Pending, &sum.Acked, &sum.Deferred)
	if err != nil {
		return OpenSummary{}, fmt.Errorf("ledger: open summary counts: %w", err)
	}
	if sum.Pending+sum.Acked+sum.Deferred == 0 {
		return sum, nil
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, d.state
		FROM items i
		JOIN deliveries d ON d.item_id = i.id
		WHERE d.owner_session_id = ?
		  AND d.state IN ('pending', 'acked', 'deferred')
		  AND (i.expires_at = 0 OR i.expires_at >= ?)
		ORDER BY i.created_at ASC, i.id ASC
		LIMIT 5`, sessionID, nowUnix)
	if err != nil {
		return OpenSummary{}, fmt.Errorf("ledger: open summary entries: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var e OpenEntry
		var st string
		if err := rows.Scan(&e.ID, &st); err != nil {
			return OpenSummary{}, err
		}
		e.State = State(st)
		sum.Entries = append(sum.Entries, e)
	}
	return sum, rows.Err()
}

// UnreadDeadLetterNotices returns all owed dead-letter notices for senderID (`dispatched_at = 0`,
// surviving later claim/done/decline) PLUS any un-reaped expired sends by senderID (so even when
// no sweep has run yet, the sender immediately sees expired sends on read).
func (s *SQLiteStore) UnreadDeadLetterNotices(ctx context.Context, senderID string, now time.Time) ([]DeadLetterNotice, error) {
	if senderID == "" {
		return nil, nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	var out []DeadLetterNotice
	seenItem := map[string]bool{}

	// 1. Materialized owed notices (survives claim/done/decline).
	rows, err := s.db.QueryContext(ctx, `
		SELECT n.id, n.item_id, n.expiry_seq, n.sender_id, n.sender_harness, n.recipient_id, d.state, n.expired_at, n.dispatched_at
		FROM dead_letter_notices n
		JOIN deliveries d ON d.item_id = n.item_id
		WHERE n.sender_id = ?
		  AND n.dispatched_at = 0
		ORDER BY n.id ASC`, senderID)
	if err != nil {
		return nil, fmt.Errorf("ledger: query unread dead_letter_notices: %w", err)
	}
	for rows.Next() {
		var n DeadLetterNotice
		var st string
		if scanErr := rows.Scan(&n.ID, &n.ItemID, &n.ExpirySeq, &n.SenderID, &n.SenderHarness, &n.RecipientID, &st, &n.ExpiredAt, &n.DispatchedAt); scanErr != nil {
			rows.Close()
			return nil, scanErr
		}
		n.CurrentState = State(st)
		out = append(out, n)
		seenItem[n.ItemID] = true
	}
	if err := rows.Close(); err != nil {
		return nil, err
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	// 2. Un-reaped expired open items sent by senderID (effective dead_letter before sweep).
	erows, err := s.db.QueryContext(ctx, `
		SELECT i.id, d.expiry_count + 1, i.sender_id, i.sender_harness, i.recipient_id, i.expires_at
		FROM items i
		JOIN deliveries d ON d.item_id = i.id
		WHERE i.sender_id = ?
		  AND d.state IN ('pending', 'acked', 'deferred')
		  AND i.expires_at > 0
		  AND i.expires_at < ?
		ORDER BY i.created_at ASC, i.id ASC`, senderID, nowUnix)
	if err != nil {
		return nil, fmt.Errorf("ledger: query effective dead_letter sends: %w", err)
	}
	defer erows.Close()
	for erows.Next() {
		var n DeadLetterNotice
		if err := erows.Scan(&n.ItemID, &n.ExpirySeq, &n.SenderID, &n.SenderHarness, &n.RecipientID, &n.ExpiredAt); err != nil {
			return nil, err
		}
		if seenItem[n.ItemID] {
			continue
		}
		n.CurrentState = StateDeadLetter
		out = append(out, n)
	}
	return out, erows.Err()
}

// ClearSenderNotices materializes any un-reaped expired sends for senderID and marks all owed
// dead_letter_notices for senderID as dispatched/cleared.
func (s *SQLiteStore) ClearSenderNotices(ctx context.Context, senderID string, now time.Time) (int64, error) {
	if senderID == "" {
		return 0, nil
	}
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, fmt.Errorf("ledger: begin clear sender notices: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	// Materialize any un-reaped expired items sent by senderID first.
	rows, err := tx.QueryContext(ctx, `
		SELECT i.id, i.sender_harness, i.recipient_id, d.expiry_count
		FROM items i
		JOIN deliveries d ON d.item_id = i.id
		WHERE i.sender_id = ?
		  AND d.state IN ('pending', 'acked', 'deferred')
		  AND i.expires_at > 0
		  AND i.expires_at < ?`, senderID, nowUnix)
	if err != nil {
		return 0, fmt.Errorf("ledger: query sender expired items: %w", err)
	}
	type exp struct {
		id, harness, recip string
		count              int
	}
	var exps []exp
	for rows.Next() {
		var e exp
		if scanErr := rows.Scan(&e.id, &e.harness, &e.recip, &e.count); scanErr != nil {
			rows.Close()
			err = scanErr
			return 0, err
		}
		exps = append(exps, e)
	}
	if err = rows.Close(); err != nil {
		return 0, err
	}
	if err = rows.Err(); err != nil {
		return 0, err
	}
	for _, e := range exps {
		nextSeq := e.count + 1
		if _, err = tx.ExecContext(ctx, `UPDATE deliveries SET state = 'dead_letter', expiry_count = ?, updated_at = ? WHERE item_id = ?`,
			nextSeq, nowUnix, e.id); err != nil {
			return 0, err
		}
		if _, err = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO dead_letter_notices (item_id, expiry_seq, sender_id, sender_harness, recipient_id, expired_at, dispatched_at)
			VALUES (?, ?, ?, ?, ?, ?, 0)`, e.id, nextSeq, senderID, e.harness, e.recip, nowUnix); err != nil {
			return 0, err
		}
	}

	res, err := tx.ExecContext(ctx, `
		UPDATE dead_letter_notices
		SET dispatched_at = ?
		WHERE sender_id = ? AND dispatched_at = 0`, nowUnix, senderID)
	if err != nil {
		return 0, fmt.Errorf("ledger: clear sender notices: %w", err)
	}
	cleared, _ := res.RowsAffected()
	if err = tx.Commit(); err != nil {
		return 0, fmt.Errorf("ledger: commit clear sender notices: %w", err)
	}
	return cleared, nil
}

// InboxList returns non-expired open requests (`pending`, `acked`, `deferred`) owned by sessionID
// (or across all sessions when allSessions is true).
func (s *SQLiteStore) InboxList(ctx context.Context, sessionID string, allSessions bool, now time.Time) ([]Record, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	var (
		rows *sql.Rows
		err  error
	)
	if allSessions {
		rows, err = s.db.QueryContext(ctx, selectRecordSQL+`
			WHERE d.state IN ('pending', 'acked', 'deferred')
			  AND (i.expires_at = 0 OR i.expires_at >= ?)
			ORDER BY i.created_at ASC, i.id ASC`, nowUnix)
	} else {
		rows, err = s.db.QueryContext(ctx, selectRecordSQL+`
			WHERE d.owner_session_id = ?
			  AND d.state IN ('pending', 'acked', 'deferred')
			  AND (i.expires_at = 0 OR i.expires_at >= ?)
			ORDER BY i.created_at ASC, i.id ASC`, sessionID, nowUnix)
	}
	if err != nil {
		return nil, fmt.Errorf("ledger: inbox list: %w", err)
	}
	defer rows.Close()
	return collectRecords(rows, nowUnix)
}

// SentList returns requests sent by senderID (or all senders), applying effective dead_letter on read.
func (s *SQLiteStore) SentList(ctx context.Context, senderID string, allSenders bool, now time.Time) ([]Record, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	var (
		rows *sql.Rows
		err  error
	)
	if allSenders {
		rows, err = s.db.QueryContext(ctx, selectRecordSQL+` ORDER BY i.created_at DESC, i.id ASC`)
	} else {
		rows, err = s.db.QueryContext(ctx, selectRecordSQL+` WHERE i.sender_id = ? ORDER BY i.created_at DESC, i.id ASC`, senderID)
	}
	if err != nil {
		return nil, fmt.Errorf("ledger: sent list: %w", err)
	}
	defer rows.Close()
	return collectRecords(rows, nowUnix)
}

// DeadLetterList returns all dead_letter requests (both materialized and effective un-reaped expired).
func (s *SQLiteStore) DeadLetterList(ctx context.Context, now time.Time) ([]Record, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	rows, err := s.db.QueryContext(ctx, selectRecordSQL+`
		WHERE d.state = 'dead_letter'
		   OR (d.state IN ('pending', 'acked', 'deferred') AND i.expires_at > 0 AND i.expires_at < ?)
		ORDER BY i.created_at ASC, i.id ASC`, nowUnix)
	if err != nil {
		return nil, fmt.Errorf("ledger: dead-letter list: %w", err)
	}
	defer rows.Close()
	return collectRecords(rows, nowUnix)
}

// GetItem returns the full Record matching idPrefix (exact or unique prefix), applying effective
// dead_letter on read.
func (s *SQLiteStore) GetItem(ctx context.Context, idPrefix string, now time.Time) (Record, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	rec, err := resolveRecordByPrefix(s.db, idPrefix)
	if err != nil {
		return Record{}, err
	}
	rec.Delivery.State = effectiveState(rec.Delivery.State, rec.Item.ExpiresAt, nowUnix)
	return rec, nil
}

// Claim transfers a dead_letter item (materialized or effective un-reaped expired) to callerID as
// `acked`, preserving immutable items.recipient_id and expiry_count, refreshing expires_at by 7d,
// and recording an owed dead_letter_notices row if the item had not yet been reaped.
func (s *SQLiteStore) Claim(ctx context.Context, idPrefix, callerID, callerHarness, note string, now time.Time) (Record, error) {
	if callerID == "" {
		return Record{}, errors.New("ledger: session id is required to claim a dead-letter item")
	}
	if callerHarness == "" {
		callerHarness = "shell"
	}
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	newExpires := now.Add(DefaultRequestTTL).UTC().Unix()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Record{}, fmt.Errorf("ledger: begin claim: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	rec, err := resolveRecordByPrefix(tx, idPrefix)
	if err != nil {
		return Record{}, err
	}
	eff := effectiveState(rec.Delivery.State, rec.Item.ExpiresAt, nowUnix)
	if eff != StateDeadLetter {
		err = fmt.Errorf("item %s is %s (owned by %s): %w", rec.Item.ID, rec.Delivery.State, rec.Delivery.OwnerSessionID, ErrNotDead)
		return Record{}, err
	}

	// If claiming an un-reaped expired item, record the owed dead-letter notice first so the
	// sender never loses its owed notice!
	expiryCount := rec.Delivery.ExpiryCount
	if rec.Delivery.State != StateDeadLetter {
		expiryCount++
		dispatched := int64(0)
		if rec.Item.SenderHarness == "shell" || rec.Item.SenderID == "" || rec.Item.SenderID == "shell" {
			dispatched = -1
		}
		if _, err = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO dead_letter_notices (item_id, expiry_seq, sender_id, sender_harness, recipient_id, expired_at, dispatched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			rec.Item.ID, expiryCount, rec.Item.SenderID, rec.Item.SenderHarness, rec.Item.RecipientID, nowUnix, dispatched); err != nil {
			return Record{}, fmt.Errorf("ledger: record notice on claim %s: %w", rec.Item.ID, err)
		}
	}

	newNote := rec.Delivery.Note
	if note != "" {
		newNote = note
	}
	if _, err = tx.ExecContext(ctx, `UPDATE items SET expires_at = ? WHERE id = ?`, newExpires, rec.Item.ID); err != nil {
		return Record{}, fmt.Errorf("ledger: refresh expiry on claim %s: %w", rec.Item.ID, err)
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE deliveries
		SET owner_session_id = ?, owner_harness = ?, state = 'acked', expiry_count = ?, actor_session_id = ?, updated_at = ?, note = ?
		WHERE item_id = ?`,
		callerID, callerHarness, expiryCount, callerID, nowUnix, newNote, rec.Item.ID); err != nil {
		return Record{}, fmt.Errorf("ledger: update delivery on claim %s: %w", rec.Item.ID, err)
	}
	if err = tx.Commit(); err != nil {
		return Record{}, fmt.Errorf("ledger: commit claim %s: %w", rec.Item.ID, err)
	}
	rec.Item.ExpiresAt = newExpires
	rec.Delivery.OwnerSessionID = callerID
	rec.Delivery.OwnerHarness = callerHarness
	rec.Delivery.State = StateAcked
	rec.Delivery.ExpiryCount = expiryCount
	rec.Delivery.ActorSessionID = callerID
	rec.Delivery.UpdatedAt = nowUnix
	rec.Delivery.Note = newNote
	return rec, nil
}

// SetState transitions a request to acked, deferred (restarting the 7-day deadline), done, or
// declined. Enforces owner identity for non-dead-letter items; allows any caller to done/decline
// a dead-letter item (recording an owed dead-letter notice first if un-reaped).
func (s *SQLiteStore) SetState(ctx context.Context, idPrefix, callerID string, target State, note string, now time.Time) (Record, error) {
	if callerID == "" {
		return Record{}, errors.New("ledger: session id is required to change delivery state")
	}
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Record{}, fmt.Errorf("ledger: begin set state: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	rec, err := resolveRecordByPrefix(tx, idPrefix)
	if err != nil {
		return Record{}, err
	}
	eff := effectiveState(rec.Delivery.State, rec.Item.ExpiresAt, nowUnix)

	switch target {
	case StateAcked, StateDeferred:
		if eff == StateDeadLetter {
			err = fmt.Errorf("item %s: %w", rec.Item.ID, ErrDeadLetter)
			return Record{}, err
		}
		if eff == StateDone || eff == StateDeclined {
			err = fmt.Errorf("item %s (%s): %w", rec.Item.ID, eff, ErrAlreadyClose)
			return Record{}, err
		}
		if rec.Delivery.OwnerSessionID != callerID {
			err = fmt.Errorf("item %s belongs to session %s, not %s (pass --session %s to override): %w",
				rec.Item.ID, rec.Delivery.OwnerSessionID, callerID, rec.Delivery.OwnerSessionID, ErrNotOwner)
			return Record{}, err
		}
	case StateDone, StateDeclined:
		if eff != StateDeadLetter && rec.Delivery.OwnerSessionID != callerID {
			err = fmt.Errorf("item %s belongs to session %s, not %s (pass --session %s to override): %w",
				rec.Item.ID, rec.Delivery.OwnerSessionID, callerID, rec.Delivery.OwnerSessionID, ErrNotOwner)
			return Record{}, err
		}
	default:
		err = fmt.Errorf("ledger: unsupported target state %q", target)
		return Record{}, err
	}

	expiryCount := rec.Delivery.ExpiryCount
	if eff == StateDeadLetter && rec.Delivery.State != StateDeadLetter {
		// Un-reaped expired item closed via done/decline: still record its owed dead-letter notice!
		expiryCount++
		dispatched := int64(0)
		if rec.Item.SenderHarness == "shell" || rec.Item.SenderID == "" || rec.Item.SenderID == "shell" {
			dispatched = -1
		}
		if _, err = tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO dead_letter_notices (item_id, expiry_seq, sender_id, sender_harness, recipient_id, expired_at, dispatched_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`,
			rec.Item.ID, expiryCount, rec.Item.SenderID, rec.Item.SenderHarness, rec.Item.RecipientID, nowUnix, dispatched); err != nil {
			return Record{}, fmt.Errorf("ledger: record notice on close %s: %w", rec.Item.ID, err)
		}
	}

	// Ruling: `defer` restarts the 7-day deadline from the moment of deferral.
	newExpires := rec.Item.ExpiresAt
	if target == StateDeferred {
		newExpires = now.Add(DefaultRequestTTL).UTC().Unix()
		if _, err = tx.ExecContext(ctx, `UPDATE items SET expires_at = ? WHERE id = ?`, newExpires, rec.Item.ID); err != nil {
			return Record{}, fmt.Errorf("ledger: restart deadline on defer %s: %w", rec.Item.ID, err)
		}
	}

	newNote := rec.Delivery.Note
	if note != "" {
		newNote = note
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE deliveries
		SET state = ?, expiry_count = ?, actor_session_id = ?, updated_at = ?, note = ?
		WHERE item_id = ?`,
		string(target), expiryCount, callerID, nowUnix, newNote, rec.Item.ID); err != nil {
		return Record{}, fmt.Errorf("ledger: update delivery %s: %w", rec.Item.ID, err)
	}
	if err = tx.Commit(); err != nil {
		return Record{}, fmt.Errorf("ledger: commit set state %s: %w", rec.Item.ID, err)
	}
	rec.Item.ExpiresAt = newExpires
	rec.Delivery.State = target
	rec.Delivery.ExpiryCount = expiryCount
	rec.Delivery.ActorSessionID = callerID
	rec.Delivery.UpdatedAt = nowUnix
	rec.Delivery.Note = newNote
	return rec, nil
}

// WaitingCounts aggregates non-expired open ledger requests per owner session for `telepathy agents`.
func (s *SQLiteStore) WaitingCounts(ctx context.Context, callerSessionID string, now time.Time) ([]WaitingSummary, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.owner_session_id,
		       d.owner_harness,
		       SUM(CASE WHEN d.state = 'pending' THEN 1 ELSE 0 END) AS pending_cnt,
		       COUNT(*) AS open_cnt,
		       MIN(i.created_at) AS oldest_created,
		       SUM(CASE WHEN ? != '' AND ? != 'shell' AND i.sender_id = ? THEN 1 ELSE 0 END) AS yours_cnt,
		       SUM(CASE WHEN i.sender_id = 'shell' OR i.sender_harness = 'shell' THEN 1 ELSE 0 END) AS from_shell_cnt
		FROM items i
		JOIN deliveries d ON d.item_id = i.id
		WHERE d.state IN ('pending', 'acked', 'deferred')
		  AND (i.expires_at = 0 OR i.expires_at >= ?)
		GROUP BY d.owner_session_id, d.owner_harness
		ORDER BY oldest_created ASC, d.owner_session_id ASC`,
		callerSessionID, callerSessionID, callerSessionID, nowUnix)
	if err != nil {
		return nil, fmt.Errorf("ledger: waiting counts: %w", err)
	}
	defer rows.Close()
	var out []WaitingSummary
	for rows.Next() {
		var w WaitingSummary
		if err := rows.Scan(&w.OwnerSessionID, &w.OwnerHarness, &w.Pending, &w.Open, &w.OldestCreatedAt, &w.Yours, &w.FromShell); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

const selectRecordSQL = `
	SELECT i.id, i.sender_id, i.sender_harness, i.sender_cwd, i.recipient_id,
	       i.title, i.body, i.want_wake, i.mailbox_path, i.created_at, i.expires_at,
	       d.item_id, d.owner_session_id, d.owner_harness, d.state, d.expiry_count,
	       d.woken_at, d.woken_via, d.actor_session_id, d.updated_at, d.note
	FROM items i
	JOIN deliveries d ON d.item_id = i.id
`

func resolveRecordByPrefix(q querier, idPrefix string) (Record, error) {
	prefix := strings.TrimSpace(idPrefix)
	if prefix == "" {
		return Record{}, fmt.Errorf("empty item id: %w", ErrNotFound)
	}
	rows, err := q.Query(selectRecordSQL+`
		WHERE i.id = ? OR i.id LIKE ? ESCAPE '\'
		ORDER BY i.id ASC
		LIMIT 3`, prefix, escapeLike(prefix)+"%")
	if err != nil {
		return Record{}, fmt.Errorf("ledger: lookup %q: %w", prefix, err)
	}
	defer rows.Close()
	var matches []Record
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return Record{}, err
		}
		if rec.Item.ID == prefix {
			return rec, nil
		}
		matches = append(matches, rec)
	}
	if err := rows.Err(); err != nil {
		return Record{}, err
	}
	switch len(matches) {
	case 0:
		return Record{}, fmt.Errorf("no ledger item matching %q: %w", prefix, ErrNotFound)
	case 1:
		return matches[0], nil
	default:
		return Record{}, fmt.Errorf("item prefix %q matches multiple items (%s, %s…): %w", prefix, matches[0].Item.ID, matches[1].Item.ID, ErrAmbiguous)
	}
}

func escapeLike(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

func collectRecords(rows *sql.Rows, nowUnix int64) ([]Record, error) {
	var out []Record
	for rows.Next() {
		rec, err := scanRecord(rows)
		if err != nil {
			return nil, err
		}
		rec.Delivery.State = effectiveState(rec.Delivery.State, rec.Item.ExpiresAt, nowUnix)
		out = append(out, rec)
	}
	return out, rows.Err()
}

type rowScanner interface {
	Scan(dest ...any) error
}

func scanRecord(r rowScanner) (Record, error) {
	var rec Record
	var wantWake int
	var stateStr string
	if err := r.Scan(
		&rec.Item.ID, &rec.Item.SenderID, &rec.Item.SenderHarness, &rec.Item.SenderCWD,
		&rec.Item.RecipientID, &rec.Item.Title, &rec.Item.Body, &wantWake, &rec.Item.MailboxPath,
		&rec.Item.CreatedAt, &rec.Item.ExpiresAt,
		&rec.Delivery.ItemID, &rec.Delivery.OwnerSessionID, &rec.Delivery.OwnerHarness,
		&stateStr, &rec.Delivery.ExpiryCount, &rec.Delivery.WokenAt, &rec.Delivery.WokenVia,
		&rec.Delivery.ActorSessionID, &rec.Delivery.UpdatedAt, &rec.Delivery.Note,
	); err != nil {
		return Record{}, err
	}
	rec.Item.WantWake = wantWake != 0
	rec.Delivery.State = State(stateStr)
	return rec, nil
}
