// Package ledger is gray-area's durable peer-request ledger (ledger.db) for Antigravity recipients.
//
// Antigravity's native mailbox (.system_generated/messages/) carries the message text itself;
// ledger.db records each request, its explicit intake state (pending -> acked/deferred/done/declined
// or dead_letter), the post-compaction reminder pointer data, and owed sender dead-letter notices.
//
// Contract (Design by Contract):
//
//   - Read-only callers and PreInvocation hooks MUST NOT create ledger.db when absent and MUST use
//     OpenRead (`mode=ro`) when no mutation is required.
//   - Open MUST refuse foreign SQLite databases and newer schema versions before taking any
//     write lock or altering journal_mode.
//   - Every expiry produces exactly one dead_letter_notices row keyed by (item_id, expiry_seq),
//     surviving later claim/done/decline and preventing false live-socket notices on raced claims.
package ledger

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	// SchemaVersion is the SQLite PRAGMA user_version stamped by this package.
	SchemaVersion = 1

	// EnvLedger overrides the ledger database path for both `telepathy` and `gray-area-capture`.
	EnvLedger = "GRAY_AREA_LEDGER"

	// DisplayDefaultPath is the portable help default shown on `--ledger` (never expanded to a
	// machine-specific home directory).
	DisplayDefaultPath = "$XDG_STATE_HOME/special-circumstances/gray-area/ledger.db"

	// DefaultRequestTTL is the default expiry window for requests (7 days), restarted on defer/claim.
	DefaultRequestTTL = 7 * 24 * time.Hour

	// ClosedRetention is how long explicitly closed (done/declined) requests remain before PruneClosed.
	ClosedRetention = 30 * 24 * time.Hour

	// DefaultBusyTimeout is the CLI write open/busy budget.
	DefaultBusyTimeout = 10 * time.Second

	// HookBusyTimeout is the shorter hook write open/busy budget.
	HookBusyTimeout = 2 * time.Second

	// WokenViaAgyDaemon records that Antigravity's remote-control daemon accepted a wake.
	WokenViaAgyDaemon = "antigravity-daemon"
)

// State is a delivery's explicit intake lifecycle state.
type State string

const (
	StatePending    State = "pending"
	StateAcked      State = "acked"
	StateDeferred   State = "deferred"
	StateDone       State = "done"
	StateDeclined   State = "declined"
	StateDeadLetter State = "dead_letter"
)

// Sentinel errors returned by Store methods so callers map CLI exit codes and wording cleanly.
var (
	ErrNotFound     = errors.New("ledger item not found")
	ErrAmbiguous    = errors.New("ledger item prefix is ambiguous")
	ErrNotOwner     = errors.New("delivery belongs to another session")
	ErrNotDead      = errors.New("item is not in dead-letter")
	ErrDeadLetter   = errors.New("item is in dead-letter; run claim first")
	ErrAlreadyClose = errors.New("item is already closed")
)

// Item is one durable peer request to an Antigravity conversation stored in `items`.
type Item struct {
	ID            string
	SenderID      string
	SenderHarness string
	SenderCWD     string
	RecipientID   string // immutable original Antigravity conversation id
	Title         string
	Body          string
	WantWake      bool
	MailboxPath   string // populated by MarkQueued after EnqueueAgy succeeds
	CreatedAt     int64
	ExpiresAt     int64 // 0 = no expiry; default 7d, restarted on defer/claim
}

// Delivery is the intake state of one Item in `deliveries`.
type Delivery struct {
	ItemID         string
	OwnerSessionID string // starts as items.recipient_id; updated by Claim
	OwnerHarness   string // starts as "antigravity"; updated by Claim
	State          State
	ExpiryCount    int
	WokenAt        int64
	WokenVia       string
	ActorSessionID string
	UpdatedAt      int64
	Note           string
}

// Record pairs an Item with its Delivery (with effective dead_letter applied on read).
type Record struct {
	Item     Item
	Delivery Delivery
}

// DeadLetterNotice is one owed dead-letter notification to the original sender.
type DeadLetterNotice struct {
	ID            int64
	ItemID        string
	ExpirySeq     int
	SenderID      string
	SenderHarness string
	RecipientID   string // immutable original recipient
	CurrentState  State  // joined from deliveries (may have been claimed/closed since expiry)
	ExpiredAt     int64
	DispatchedAt  int64
}

// RequestInput describes a direct peer request to an Antigravity conversation.
type RequestInput struct {
	SenderID      string
	SenderHarness string
	SenderCWD     string
	RecipientID   string
	Title         string
	Body          string
	WantWake      bool
	Now           time.Time
	ExpiresAt     time.Time // zero means no expiry
}

// OpenEntry is one compact (ID, State) pair for hook reminder pointers.
type OpenEntry struct {
	ID    string
	State State
}

// OpenSummary summarizes one session's non-expired open requests for PreInvocation(0).
type OpenSummary struct {
	Pending  int
	Acked    int
	Deferred int
	Entries  []OpenEntry // up to 5 oldest open items
}

// WaitingSummary summarizes non-expired open ledger requests per owner session for `telepathy agents`.
type WaitingSummary struct {
	OwnerSessionID  string
	OwnerHarness    string
	Pending         int
	Open            int
	OldestCreatedAt int64
	Yours           int
	FromShell       int
}

// Store is the persistence boundary behind Shape B's brokerless SQLite ledger.
type Store interface {
	RecordRequest(ctx context.Context, in RequestInput) (Item, error)
	MarkQueued(ctx context.Context, itemID, mailboxPath string, now time.Time) error
	DeleteUnqueued(ctx context.Context, itemID string) error
	MarkWoken(ctx context.Context, itemID, via string, now time.Time) error
	ReapDeadLetters(ctx context.Context, now time.Time) ([]DeadLetterNotice, error)
	ClaimNoticeForSocketDispatch(ctx context.Context, noticeID int64, now time.Time) (bool, error)
	MarkNoticeOffline(ctx context.Context, noticeID int64) error
	PruneClosed(ctx context.Context, now time.Time) (int64, error)
	OpenSummaryForSession(ctx context.Context, sessionID string, now time.Time) (OpenSummary, error)
	UnreadDeadLetterNotices(ctx context.Context, senderID string, now time.Time) ([]DeadLetterNotice, error)
	ClearSenderNotices(ctx context.Context, senderID string, now time.Time) (int64, error)
	InboxList(ctx context.Context, sessionID string, allSessions bool, now time.Time) ([]Record, error)
	SentList(ctx context.Context, senderID string, allSenders bool, now time.Time) ([]Record, error)
	DeadLetterList(ctx context.Context, now time.Time) ([]Record, error)
	GetItem(ctx context.Context, idPrefix string, now time.Time) (Record, error)
	Claim(ctx context.Context, idPrefix, callerID, callerHarness, note string, now time.Time) (Record, error)
	SetState(ctx context.Context, idPrefix, callerID string, state State, note string, now time.Time) (Record, error)
	WaitingCounts(ctx context.Context, callerSessionID string, now time.Time) ([]WaitingSummary, error)
	Close() error
}

// DefaultPath resolves the default ledger.db path: GRAY_AREA_LEDGER if set, else
// $XDG_STATE_HOME/special-circumstances/gray-area/ledger.db, else
// ~/.local/state/special-circumstances/gray-area/ledger.db.
func DefaultPath() (string, error) {
	if p := strings.TrimSpace(os.Getenv(EnvLedger)); p != "" {
		return p, nil
	}
	if x := strings.TrimSpace(os.Getenv("XDG_STATE_HOME")); x != "" {
		return filepath.Join(x, "special-circumstances", "gray-area", "ledger.db"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("ledger: no home directory: %w", err)
	}
	return filepath.Join(home, ".local", "state", "special-circumstances", "gray-area", "ledger.db"), nil
}

// NewItemID returns a random 4-byte hex request ID ("req-<8hex>").
func NewItemID() (string, error) {
	var b [4]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("ledger: generating id: %w", err)
	}
	return "req-" + hex.EncodeToString(b[:]), nil
}

// SliceUTF8 returns a prefix of s[offset:] of at most maxBytes bytes that ends on a valid UTF-8
// rune boundary, plus the next byte offset. Calling SliceUTF8 repeatedly from offset 0 until
// nextOffset == len(s) splits s cleanly on rune boundaries and concatenates byte-for-byte back to s.
func SliceUTF8(s string, offset, maxBytes int) (chunk string, nextOffset int) {
	if offset < 0 {
		offset = 0
	}
	if offset >= len(s) {
		return "", len(s)
	}
	if maxBytes <= 0 {
		return "", offset
	}
	// Ensure offset is at a rune start if a caller passed a mid-rune offset.
	for offset > 0 && !utf8.RuneStart(s[offset]) {
		offset--
	}
	rem := s[offset:]
	if len(rem) <= maxBytes {
		return rem, len(s)
	}
	end := 0
	for end < len(rem) {
		_, size := utf8.DecodeRuneInString(rem[end:])
		if end+size > maxBytes {
			if end == 0 {
				// Always advance at least one rune so pagination never stalls.
				end = size
			}
			break
		}
		end += size
	}
	return rem[:end], offset + end
}
