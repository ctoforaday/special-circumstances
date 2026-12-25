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
    id             TEXT PRIMARY KEY,
    sender_id      TEXT NOT NULL,
    sender_harness TEXT NOT NULL,
    recipient_id   TEXT NOT NULL,
    title          TEXT NOT NULL DEFAULT '',
    body           TEXT NOT NULL,
    mailbox_path   TEXT NOT NULL DEFAULT '',
    created_at     INTEGER NOT NULL,
    expires_at     INTEGER NOT NULL DEFAULT 0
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
    actor_session_id TEXT NOT NULL DEFAULT '',
    updated_at       INTEGER NOT NULL,
    note             TEXT NOT NULL DEFAULT '',
    note_author      TEXT NOT NULL DEFAULT ''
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

const readQuery = "mode=ro&_pragma=query_only(1)&_defensive=1&_pragma=busy_timeout(250)"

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

// SQLiteStore is the SQLite-backed durable peer-request ledger (`ledger.db`).
type SQLiteStore struct {
	db   *sql.DB
	path string
}

// OpenRead opens an existing ledger.db strictly read-only (`mode=ro`, `query_only(1)`, `_defensive=1`).
// If path does not exist, it returns an error wrapping fs.ErrNotExist without creating the file.
// Note: SQLite WAL mode may still map/create a transient `-shm` index file alongside the DB when no
// writer currently holds it, while leaving `ledger.db` itself strictly read-only.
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

// materializeExpiredInTx transitions every open item whose expires_at < nowUnix into dead_letter,
// increments expiry_count, and inserts its unique (item_id, expiry_seq) dead_letter_notices row.
// Shared across ReapDeadLetters, Claim, and SetState so expiry materialization has a single home.
func materializeExpiredInTx(ctx context.Context, tx *sql.Tx, nowUnix int64) error {
	rows, err := tx.QueryContext(ctx, `
		SELECT i.id, i.sender_id, i.sender_harness, i.recipient_id, d.expiry_count
		FROM items i
		JOIN deliveries d ON d.item_id = i.id
		WHERE d.state IN ('pending', 'acked', 'deferred')
		  AND i.expires_at > 0
		  AND i.expires_at < ?
		ORDER BY i.created_at, i.id`, nowUnix)
	if err != nil {
		return fmt.Errorf("ledger: scanning expired items: %w", err)
	}
	type expRow struct {
		id, senderID, senderHarness, recipientID string
		expiryCount                              int
	}
	var expired []expRow
	for rows.Next() {
		var er expRow
		if err := rows.Scan(&er.id, &er.senderID, &er.senderHarness, &er.recipientID, &er.expiryCount); err != nil {
			rows.Close()
			return fmt.Errorf("ledger: scanning expired row: %w", err)
		}
		expired = append(expired, er)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()

	for _, er := range expired {
		seq := er.expiryCount + 1
		if _, err := tx.ExecContext(ctx, `
			UPDATE deliveries
			SET state = 'dead_letter', expiry_count = ?, updated_at = ?
			WHERE item_id = ?`, seq, nowUnix, er.id); err != nil {
			return fmt.Errorf("ledger: marking dead_letter %s: %w", er.id, err)
		}
		if _, err := tx.ExecContext(ctx, `
			INSERT OR IGNORE INTO dead_letter_notices (
				item_id, expiry_seq, sender_id, sender_harness, recipient_id, expired_at, dispatched_at
			) VALUES (?, ?, ?, ?, ?, ?, 0)`,
			er.id, seq, er.senderID, er.senderHarness, er.recipientID, nowUnix); err != nil {
			return fmt.Errorf("ledger: inserting dead-letter notice %s: %w", er.id, err)
		}
	}
	return nil
}

// RecordRequest inserts a new Antigravity peer request (`state = pending`, `mailbox_path = ""`,
// fixed 7-day expiry), retrying up to 5 times on primary-key collision.
func (s *SQLiteStore) RecordRequest(ctx context.Context, in RequestInput) (Item, error) {
	now := in.Now
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	expUnix := now.Add(DefaultRequestTTL).UTC().Unix()
	senderID := in.SenderID
	if senderID == "" {
		senderID = "shell"
	}
	senderHarness := in.SenderHarness
	if senderHarness == "" {
		senderHarness = "shell"
	}

	const maxAttempts = 5
	for attempt := 0; attempt < maxAttempts; attempt++ {
		id, err := NewItemID()
		if err != nil {
			return Item{}, err
		}
		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return Item{}, fmt.Errorf("ledger: begin record: %w", err)
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO items (
				id, sender_id, sender_harness, recipient_id, title, body, mailbox_path, created_at, expires_at
			) VALUES (?, ?, ?, ?, ?, ?, '', ?, ?)`,
			id, senderID, senderHarness, in.RecipientID, in.Title, in.Body, nowUnix, expUnix)
		if err != nil {
			_ = tx.Rollback()
			if isConstraint(err) && attempt+1 < maxAttempts {
				continue
			}
			return Item{}, fmt.Errorf("ledger: insert item: %w", err)
		}
		_, err = tx.ExecContext(ctx, `
			INSERT INTO deliveries (
				item_id, owner_session_id, owner_harness, state, expiry_count, actor_session_id, updated_at, note, note_author
			) VALUES (?, ?, 'antigravity', 'pending', 0, '', ?, '', '')`,
			id, in.RecipientID, nowUnix)
		if err != nil {
			_ = tx.Rollback()
			return Item{}, fmt.Errorf("ledger: insert delivery: %w", err)
		}
		if err := tx.Commit(); err != nil {
			return Item{}, fmt.Errorf("ledger: commit record: %w", err)
		}
		return Item{
			ID:            id,
			SenderID:      senderID,
			SenderHarness: senderHarness,
			RecipientID:   in.RecipientID,
			Title:         in.Title,
			Body:          in.Body,
			MailboxPath:   "",
			CreatedAt:     nowUnix,
			ExpiresAt:     expUnix,
		}, nil
	}
	return Item{}, errors.New("ledger: exhausted id collision retries")
}

// MarkQueued records the Antigravity mailbox file path once EnqueueAgy succeeds.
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
	if _, err = tx.ExecContext(ctx, `UPDATE items SET mailbox_path = ? WHERE id = ?`, mailboxPath, itemID); err != nil {
		return fmt.Errorf("ledger: mark queued %s: %w", itemID, err)
	}
	if _, err = tx.ExecContext(ctx, `UPDATE deliveries SET updated_at = ? WHERE item_id = ?`, now.UTC().Unix(), itemID); err != nil {
		return fmt.Errorf("ledger: update delivery timestamp %s: %w", itemID, err)
	}
	if err = tx.Commit(); err != nil {
		return fmt.Errorf("ledger: commit mark queued: %w", err)
	}
	return nil
}

// DeleteUnqueued removes an unqueued item (mailbox_path == ”) when EnqueueAgy fails.
func (s *SQLiteStore) DeleteUnqueued(ctx context.Context, itemID string) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM items WHERE id = ? AND mailbox_path = ''`, itemID)
	if err != nil {
		return fmt.Errorf("ledger: delete unqueued %s: %w", itemID, err)
	}
	return nil
}

// ReapDeadLetters transitions expired open items into dead_letter, records one dead_letter_notices
// row per expiry, and returns all currently owed (dispatched_at = 0) notices for BOTH harnesses
// joined with each item's current delivery state/owner/actor.
func (s *SQLiteStore) ReapDeadLetters(ctx context.Context, now time.Time) ([]DeadLetterNotice, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("ledger: begin reap: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if err = materializeExpiredInTx(ctx, tx, nowUnix); err != nil {
		return nil, err
	}

	owedRows, err := tx.QueryContext(ctx, `
		SELECT n.id, n.item_id, n.expiry_seq, n.sender_id, n.sender_harness, n.recipient_id,
		       d.state, d.owner_session_id, d.actor_session_id, n.expired_at, n.dispatched_at
		FROM dead_letter_notices n
		JOIN deliveries d ON d.item_id = n.item_id
		WHERE n.dispatched_at = 0
		ORDER BY n.expired_at, n.id`)
	if err != nil {
		return nil, fmt.Errorf("ledger: querying owed notices: %w", err)
	}
	var owed []DeadLetterNotice
	for owedRows.Next() {
		var n DeadLetterNotice
		var st string
		if err := owedRows.Scan(&n.ID, &n.ItemID, &n.ExpirySeq, &n.SenderID, &n.SenderHarness, &n.RecipientID,
			&st, &n.CurrentOwner, &n.CurrentActor, &n.ExpiredAt, &n.DispatchedAt); err != nil {
			owedRows.Close()
			return nil, fmt.Errorf("ledger: scanning owed notice: %w", err)
		}
		n.CurrentState = State(st)
		owed = append(owed, n)
	}
	if err := owedRows.Err(); err != nil {
		owedRows.Close()
		return nil, err
	}
	owedRows.Close()

	if err = tx.Commit(); err != nil {
		return nil, fmt.Errorf("ledger: commit reap: %w", err)
	}
	return owed, nil
}

// ClaimNoticeForDispatch atomically claims an owed notice (dispatched_at = 0 -> now) inside a
// write transaction and returns the notice joined with the exact current delivery state, owner,
// and actor so the caller always formats a truthful message. Concurrent dispatchers cannot claim
// the same notice twice.
func (s *SQLiteStore) ClaimNoticeForDispatch(ctx context.Context, noticeID int64, now time.Time) (DeadLetterNotice, bool, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return DeadLetterNotice{}, false, fmt.Errorf("ledger: begin claim notice: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()
	res, err := tx.ExecContext(ctx, `
		UPDATE dead_letter_notices
		SET dispatched_at = ?
		WHERE id = ? AND dispatched_at = 0`, nowUnix, noticeID)
	if err != nil {
		return DeadLetterNotice{}, false, fmt.Errorf("ledger: claiming notice %d: %w", noticeID, err)
	}
	nRows, err := res.RowsAffected()
	if err != nil {
		return DeadLetterNotice{}, false, err
	}
	if nRows == 0 {
		_ = tx.Rollback()
		return DeadLetterNotice{}, false, nil
	}
	var out DeadLetterNotice
	var st string
	err = tx.QueryRowContext(ctx, `
		SELECT n.id, n.item_id, n.expiry_seq, n.sender_id, n.sender_harness, n.recipient_id,
		       d.state, d.owner_session_id, d.actor_session_id, n.expired_at, n.dispatched_at
		FROM dead_letter_notices n
		JOIN deliveries d ON d.item_id = n.item_id
		WHERE n.id = ?`, noticeID).Scan(
		&out.ID, &out.ItemID, &out.ExpirySeq, &out.SenderID, &out.SenderHarness, &out.RecipientID,
		&st, &out.CurrentOwner, &out.CurrentActor, &out.ExpiredAt, &out.DispatchedAt)
	if err != nil {
		return DeadLetterNotice{}, false, fmt.Errorf("ledger: reading claimed notice %d: %w", noticeID, err)
	}
	out.CurrentState = State(st)
	if err = tx.Commit(); err != nil {
		return DeadLetterNotice{}, false, fmt.Errorf("ledger: commit claim notice: %w", err)
	}
	return out, true, nil
}

// ResetNoticeOwed returns a claimed notice back to dispatched_at = 0 when transport delivery fails
// so a later sweep retries it once the sender is reachable.
func (s *SQLiteStore) ResetNoticeOwed(ctx context.Context, noticeID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE dead_letter_notices SET dispatched_at = 0 WHERE id = ?`, noticeID)
	if err != nil {
		return fmt.Errorf("ledger: reset notice %d: %w", noticeID, err)
	}
	return nil
}

// MarkNoticeSkipped marks a notice from a non-addressable sender (such as a plain shell) as -1 so
// future sweeps do not inspect it repeatedly.
func (s *SQLiteStore) MarkNoticeSkipped(ctx context.Context, noticeID int64) error {
	_, err := s.db.ExecContext(ctx, `UPDATE dead_letter_notices SET dispatched_at = -1 WHERE id = ?`, noticeID)
	if err != nil {
		return fmt.Errorf("ledger: mark notice skipped %d: %w", noticeID, err)
	}
	return nil
}

// PruneClosed deletes ONLY explicitly closed (`done`/`declined`) items whose delivery was updated
// more than ClosedRetention (30 days) before now. Open and dead_letter items are NEVER pruned.
func (s *SQLiteStore) PruneClosed(ctx context.Context, now time.Time) (int64, error) {
	if now.IsZero() {
		now = time.Now()
	}
	cutoff := now.Add(-ClosedRetention).UTC().Unix()
	res, err := s.db.ExecContext(ctx, `
		DELETE FROM items
		WHERE id IN (
			SELECT item_id FROM deliveries
			WHERE state IN ('done', 'declined') AND updated_at < ?
		)`, cutoff)
	if err != nil {
		return 0, fmt.Errorf("ledger: prune closed: %w", err)
	}
	return res.RowsAffected()
}

// OpenSummaryForSession returns counts and up to 5 oldest non-expired open requests owned by
// sessionID. Strictly read-only (safe on OpenRead connections).
func (s *SQLiteStore) OpenSummaryForSession(ctx context.Context, sessionID string, now time.Time) (OpenSummary, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, d.state
		FROM deliveries d
		JOIN items i ON i.id = d.item_id
		WHERE d.owner_session_id = ?
		  AND d.state IN ('pending', 'acked', 'deferred')
		  AND (i.expires_at = 0 OR i.expires_at >= ?)
		ORDER BY i.created_at ASC, i.id ASC`, sessionID, nowUnix)
	if err != nil {
		return OpenSummary{}, fmt.Errorf("ledger: open summary: %w", err)
	}
	defer rows.Close()
	var sum OpenSummary
	for rows.Next() {
		var id, st string
		if err := rows.Scan(&id, &st); err != nil {
			return OpenSummary{}, err
		}
		state := State(st)
		switch state {
		case StatePending:
			sum.Pending++
		case StateAcked:
			sum.Acked++
		case StateDeferred:
			sum.Deferred++
		}
		if len(sum.Entries) < 5 {
			sum.Entries = append(sum.Entries, OpenEntry{ID: id, State: state})
		}
	}
	return sum, rows.Err()
}

const selectRecordCols = `
	SELECT i.id, i.sender_id, i.sender_harness, i.recipient_id,
	       i.title, i.body, i.mailbox_path, i.created_at, i.expires_at,
	       d.item_id, d.owner_session_id, d.owner_harness, d.state, d.expiry_count,
	       d.actor_session_id, d.updated_at, d.note, d.note_author
	FROM items i
	JOIN deliveries d ON d.item_id = i.id`

func scanRecord(scan func(dest ...any) error, nowUnix int64) (Record, error) {
	var rec Record
	var st string
	err := scan(
		&rec.Item.ID, &rec.Item.SenderID, &rec.Item.SenderHarness,
		&rec.Item.RecipientID, &rec.Item.Title, &rec.Item.Body, &rec.Item.MailboxPath,
		&rec.Item.CreatedAt, &rec.Item.ExpiresAt,
		&rec.Delivery.ItemID, &rec.Delivery.OwnerSessionID, &rec.Delivery.OwnerHarness,
		&st, &rec.Delivery.ExpiryCount, &rec.Delivery.ActorSessionID,
		&rec.Delivery.UpdatedAt, &rec.Delivery.Note, &rec.Delivery.NoteAuthor,
	)
	if err != nil {
		return Record{}, err
	}
	rec.Delivery.State = effectiveState(State(st), rec.Item.ExpiresAt, nowUnix)
	return rec, nil
}

// InboxList returns non-expired open requests for sessionID (or across all sessions if allSessions).
func (s *SQLiteStore) InboxList(ctx context.Context, sessionID string, allSessions bool, now time.Time) ([]Record, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	var rows *sql.Rows
	var err error
	if allSessions {
		rows, err = s.db.QueryContext(ctx, selectRecordCols+`
			WHERE d.state IN ('pending', 'acked', 'deferred')
			  AND (i.expires_at = 0 OR i.expires_at >= ?)
			ORDER BY i.created_at ASC, i.id ASC`, nowUnix)
	} else {
		rows, err = s.db.QueryContext(ctx, selectRecordCols+`
			WHERE d.owner_session_id = ?
			  AND d.state IN ('pending', 'acked', 'deferred')
			  AND (i.expires_at = 0 OR i.expires_at >= ?)
			ORDER BY i.created_at ASC, i.id ASC`, sessionID, nowUnix)
	}
	if err != nil {
		return nil, fmt.Errorf("ledger: inbox list: %w", err)
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		rec, err := scanRecord(rows.Scan, nowUnix)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// SentList returns requests sent by senderID (or all senders if allSenders), newest first.
func (s *SQLiteStore) SentList(ctx context.Context, senderID string, allSenders bool, now time.Time) ([]Record, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	var rows *sql.Rows
	var err error
	if allSenders {
		rows, err = s.db.QueryContext(ctx, selectRecordCols+` ORDER BY i.created_at DESC, i.id ASC`)
	} else {
		rows, err = s.db.QueryContext(ctx, selectRecordCols+` WHERE i.sender_id = ? ORDER BY i.created_at DESC, i.id ASC`, senderID)
	}
	if err != nil {
		return nil, fmt.Errorf("ledger: sent list: %w", err)
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		rec, err := scanRecord(rows.Scan, nowUnix)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

// DeadLetterList returns all requests currently in or effectively in dead_letter, oldest first.
func (s *SQLiteStore) DeadLetterList(ctx context.Context, now time.Time) ([]Record, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	rows, err := s.db.QueryContext(ctx, selectRecordCols+`
		WHERE d.state = 'dead_letter'
		   OR (d.state IN ('pending', 'acked', 'deferred') AND i.expires_at > 0 AND i.expires_at < ?)
		ORDER BY i.created_at ASC, i.id ASC`, nowUnix)
	if err != nil {
		return nil, fmt.Errorf("ledger: dead-letter list: %w", err)
	}
	defer rows.Close()
	var out []Record
	for rows.Next() {
		rec, err := scanRecord(rows.Scan, nowUnix)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	return out, rows.Err()
}

func resolveIDPrefix(ctx context.Context, q interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}, idPrefix string, nowUnix int64) (Record, error) {
	p := strings.TrimSpace(idPrefix)
	if p == "" {
		return Record{}, ErrNotFound
	}
	escaped := strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(p)
	rows, err := q.QueryContext(ctx, selectRecordCols+`
		WHERE i.id = ? OR i.id LIKE ? ESCAPE '\'
		ORDER BY i.id ASC LIMIT 10`, p, escaped+"%")
	if err != nil {
		return Record{}, fmt.Errorf("ledger: lookup %q: %w", p, err)
	}
	defer rows.Close()
	var matches []Record
	for rows.Next() {
		rec, err := scanRecord(rows.Scan, nowUnix)
		if err != nil {
			return Record{}, err
		}
		if rec.Item.ID == p {
			return rec, nil
		}
		matches = append(matches, rec)
	}
	if err := rows.Err(); err != nil {
		return Record{}, err
	}
	switch len(matches) {
	case 0:
		return Record{}, fmt.Errorf("%w: %q", ErrNotFound, p)
	case 1:
		return matches[0], nil
	default:
		ids := make([]string, len(matches))
		for i, m := range matches {
			ids[i] = m.Item.ID
		}
		return Record{}, fmt.Errorf("%w: %q matches %s", ErrAmbiguous, p, strings.Join(ids, ", "))
	}
}

// GetItem resolves an exact id or unique prefix, returning the record with effective state applied.
func (s *SQLiteStore) GetItem(ctx context.Context, idPrefix string, now time.Time) (Record, error) {
	if now.IsZero() {
		now = time.Now()
	}
	return resolveIDPrefix(ctx, s.db, idPrefix, now.UTC().Unix())
}

// Claim transfers a dead_letter item to newOwnerID as `acked`, refreshes expires_at = now + 7d,
// preserves immutable items.recipient_id, records realActorID as actor_session_id, and updates
// note + note_author only when note is non-empty.
func (s *SQLiteStore) Claim(ctx context.Context, idPrefix, newOwnerID, newOwnerHarness, realActorID, note string, now time.Time) (Record, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	newExpires := now.Add(DefaultRequestTTL).UTC().Unix()
	if newOwnerHarness == "" {
		newOwnerHarness = "shell"
	}
	if realActorID == "" {
		realActorID = newOwnerID
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Record{}, fmt.Errorf("ledger: begin claim: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if err = materializeExpiredInTx(ctx, tx, nowUnix); err != nil {
		return Record{}, err
	}

	rec, err := resolveIDPrefix(ctx, tx, idPrefix, nowUnix)
	if err != nil {
		return Record{}, err
	}
	if rec.Delivery.State != StateDeadLetter {
		err = fmt.Errorf("item %s is %s: %w", rec.Item.ID, rec.Delivery.State, ErrNotDead)
		return Record{}, err
	}

	nextNote := rec.Delivery.Note
	nextAuthor := rec.Delivery.NoteAuthor
	if strings.TrimSpace(note) != "" {
		nextNote = note
		nextAuthor = realActorID
	}

	if _, err = tx.ExecContext(ctx, `
		UPDATE items SET expires_at = ? WHERE id = ?`, newExpires, rec.Item.ID); err != nil {
		return Record{}, fmt.Errorf("ledger: refresh expiry on claim %s: %w", rec.Item.ID, err)
	}
	if _, err = tx.ExecContext(ctx, `
		UPDATE deliveries
		SET owner_session_id = ?, owner_harness = ?, state = 'acked',
		    actor_session_id = ?, updated_at = ?, note = ?, note_author = ?
		WHERE item_id = ?`,
		newOwnerID, newOwnerHarness, realActorID, nowUnix, nextNote, nextAuthor, rec.Item.ID); err != nil {
		return Record{}, fmt.Errorf("ledger: claim %s: %w", rec.Item.ID, err)
	}
	if err = tx.Commit(); err != nil {
		return Record{}, fmt.Errorf("ledger: commit claim: %w", err)
	}

	rec.Item.ExpiresAt = newExpires
	rec.Delivery.OwnerSessionID = newOwnerID
	rec.Delivery.OwnerHarness = newOwnerHarness
	rec.Delivery.State = StateAcked
	rec.Delivery.ActorSessionID = realActorID
	rec.Delivery.UpdatedAt = nowUnix
	rec.Delivery.Note = nextNote
	rec.Delivery.NoteAuthor = nextAuthor
	return rec, nil
}

// SetState transitions an item's delivery to acked, deferred, done, or declined.
//   - Closed items (done/declined) are NEVER re-closed or flipped (ErrAlreadyClose).
//   - ack/defer enforce expectedOwnerID == owner_session_id and refuse dead_letter items.
//   - defer restarts the 7-day expiry deadline from now.
//   - done/decline enforce expectedOwnerID on live items and allow any caller on dead_letter items.
//   - actor_session_id always records realActorID; note + note_author update together only when note != "".
func (s *SQLiteStore) SetState(ctx context.Context, idPrefix, expectedOwnerID, realActorID string, target State, note string, now time.Time) (Record, error) {
	if now.IsZero() {
		now = time.Now()
	}
	if target != StateAcked && target != StateDeferred && target != StateDone && target != StateDeclined {
		return Record{}, fmt.Errorf("ledger: invalid target state %q", target)
	}
	nowUnix := now.UTC().Unix()
	if realActorID == "" {
		realActorID = "shell"
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Record{}, fmt.Errorf("ledger: begin set state: %w", err)
	}
	defer func() {
		if err != nil {
			_ = tx.Rollback()
		}
	}()

	if err = materializeExpiredInTx(ctx, tx, nowUnix); err != nil {
		return Record{}, err
	}

	rec, err := resolveIDPrefix(ctx, tx, idPrefix, nowUnix)
	if err != nil {
		return Record{}, err
	}

	if rec.Delivery.State == StateDone || rec.Delivery.State == StateDeclined {
		err = fmt.Errorf("item %s is %s: %w", rec.Item.ID, rec.Delivery.State, ErrAlreadyClose)
		return Record{}, err
	}

	switch target {
	case StateAcked, StateDeferred:
		if rec.Delivery.State == StateDeadLetter {
			err = fmt.Errorf("item %s: %w", rec.Item.ID, ErrDeadLetter)
			return Record{}, err
		}
		if expectedOwnerID != rec.Delivery.OwnerSessionID {
			err = fmt.Errorf("item %s belongs to %s, not %s: %w",
				rec.Item.ID, rec.Delivery.OwnerSessionID, expectedOwnerID, ErrNotOwner)
			return Record{}, err
		}
	case StateDone, StateDeclined:
		if rec.Delivery.State != StateDeadLetter && expectedOwnerID != rec.Delivery.OwnerSessionID {
			err = fmt.Errorf("item %s belongs to %s, not %s: %w",
				rec.Item.ID, rec.Delivery.OwnerSessionID, expectedOwnerID, ErrNotOwner)
			return Record{}, err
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

	nextNote := rec.Delivery.Note
	nextAuthor := rec.Delivery.NoteAuthor
	if strings.TrimSpace(note) != "" {
		nextNote = note
		nextAuthor = realActorID
	}

	if _, err = tx.ExecContext(ctx, `
		UPDATE deliveries
		SET state = ?, actor_session_id = ?, updated_at = ?, note = ?, note_author = ?
		WHERE item_id = ?`,
		string(target), realActorID, nowUnix, nextNote, nextAuthor, rec.Item.ID); err != nil {
		return Record{}, fmt.Errorf("ledger: set state %s -> %s: %w", rec.Item.ID, target, err)
	}
	if err = tx.Commit(); err != nil {
		return Record{}, fmt.Errorf("ledger: commit set state: %w", err)
	}

	rec.Item.ExpiresAt = newExpires
	rec.Delivery.State = target
	rec.Delivery.ActorSessionID = realActorID
	rec.Delivery.UpdatedAt = nowUnix
	rec.Delivery.Note = nextNote
	rec.Delivery.NoteAuthor = nextAuthor
	return rec, nil
}

// WaitingCounts aggregates non-expired open requests per owner session for `telepathy agents`.
func (s *SQLiteStore) WaitingCounts(ctx context.Context, callerSessionID string, now time.Time) ([]WaitingSummary, error) {
	if now.IsZero() {
		now = time.Now()
	}
	nowUnix := now.UTC().Unix()
	rows, err := s.db.QueryContext(ctx, `
		SELECT d.owner_session_id, d.owner_harness,
		       SUM(CASE WHEN d.state = 'pending' THEN 1 ELSE 0 END) AS pending_n,
		       COUNT(*) AS open_n,
		       MIN(i.created_at) AS oldest_at,
		       SUM(CASE WHEN ? != '' AND i.sender_id = ? THEN 1 ELSE 0 END) AS yours_n,
		       SUM(CASE WHEN i.sender_harness = 'shell' THEN 1 ELSE 0 END) AS shell_n
		FROM deliveries d
		JOIN items i ON i.id = d.item_id
		WHERE d.state IN ('pending', 'acked', 'deferred')
		  AND (i.expires_at = 0 OR i.expires_at >= ?)
		GROUP BY d.owner_session_id, d.owner_harness
		ORDER BY oldest_at ASC, d.owner_session_id ASC`,
		callerSessionID, callerSessionID, nowUnix)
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
