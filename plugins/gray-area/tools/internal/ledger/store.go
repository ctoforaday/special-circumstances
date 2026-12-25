// Package ledger is gray-area's durable peer-request ledger (ledger.db) for Antigravity recipients.
//
// Antigravity's native mailbox (.system_generated/messages/) carries the message text itself;
// ledger.db records each request, its explicit intake state (pending -> acked/deferred/done/declined
// or dead_letter), the post-compaction reminder pointer data, and owed sender dead-letter notices.
//
// Contract (Design by Contract):
//
//   - Read-only callers and PreInvocation hooks MUST NOT create ledger.db when absent and MUST use
//     OpenRead (`mode=ro`, `query_only(1)`, `_defensive=1`) when no mutation is required.
//   - Open MUST refuse foreign SQLite databases and newer schema versions before taking any
//     write lock or altering journal_mode, classifying user_version and sqlite_master inside one
//     read-only snapshot transaction.
//   - Every expiry produces exactly one dead_letter_notices row keyed by (item_id, expiry_seq),
//     delivered once per expiry via the shared dispatcher with wording truthful to current state.
package ledger

import (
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

	// DefaultRequestTTL is the fixed expiry window for requests (7 days), restarted on defer/claim.
	DefaultRequestTTL = 7 * 24 * time.Hour

	// ClosedRetention is how long explicitly closed (done/declined) requests remain before PruneClosed.
	ClosedRetention = 30 * 24 * time.Hour

	// DefaultBusyTimeout is the CLI write open/busy budget for inbox mutations.
	DefaultBusyTimeout = 10 * time.Second

	// SendBusyTimeout bounds how long `telepathy send` waits for a write lock before falling back
	// to unrecorded mailbox delivery so a locked ledger never blocks sending.
	SendBusyTimeout = 1 * time.Second

	// HookBusyTimeout bounds how long hooks wait on SQLite locks so hooks never stall a turn.
	HookBusyTimeout = 250 * time.Millisecond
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

// Sentinel errors returned by SQLiteStore methods so callers map CLI exit codes and wording cleanly.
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
	RecipientID   string // immutable original Antigravity conversation id
	Title         string
	Body          string
	MailboxPath   string // populated by MarkQueued after EnqueueAgy succeeds; empty means unconfirmed
	CreatedAt     int64
	ExpiresAt     int64 // fixed 7d deadline, restarted on defer/claim
}

// Delivery is the intake state of one Item in `deliveries`.
type Delivery struct {
	ItemID         string
	OwnerSessionID string // starts as items.recipient_id; updated by Claim
	OwnerHarness   string // starts as "antigravity"; updated by Claim
	State          State
	ExpiryCount    int
	ActorSessionID string
	UpdatedAt      int64
	Note           string
	NoteAuthor     string // real actor who wrote Note; preserved when a later transition has empty note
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
	CurrentState  State  // joined from deliveries at claim/read time
	CurrentOwner  string
	CurrentActor  string
	ExpiredAt     int64
	DispatchedAt  int64
}

// RequestInput describes a direct peer request to an Antigravity conversation.
type RequestInput struct {
	SenderID      string
	SenderHarness string
	RecipientID   string
	Title         string
	Body          string
	Now           time.Time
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

// SliceUTF8 returns a prefix of s[offset:] of at most maxBytes bytes that avoids splitting valid
// UTF-8 runes, plus the next byte offset. Calling SliceUTF8 repeatedly from offset 0 until
// nextOffset == len(s) always terminates (even on arbitrary non-UTF-8 byte runs) and concatenates
// byte-for-byte back to s.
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
	// If offset lands inside a valid multi-byte UTF-8 rune, step back to its start (at most 3 bytes).
	// Never walk back across stray or invalid continuation bytes.
	for back := 1; back < utf8.UTFMax && offset-back >= 0; back++ {
		if utf8.RuneStart(s[offset-back]) {
			r, size := utf8.DecodeRuneInString(s[offset-back:])
			if r != utf8.RuneError && offset-back+size > offset {
				offset -= back
			}
			break
		}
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
				// Always advance at least one rune/byte so pagination never stalls.
				end = size
			}
			break
		}
		end += size
	}
	return rem[:end], offset + end
}
