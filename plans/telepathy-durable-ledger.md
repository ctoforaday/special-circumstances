# Plan: Telepathy Durable Request Ledger for Antigravity Recipients (Shape B — Phase 1)

Closes: **#1856** (`delivery is not intake; requests lost at compaction`, with the explicitly stated residue that requests to Claude Code recipients remain untracked under Claude's native socket/`SendMessage` delivery).

**Explicitly out of scope (separate follow-up plan):** **#1899** (`telepathy broadcast`, pull-first host-wide notices) remains open.

**Release boundary:** Merging PR 1 updates `main`; installed consumers receive the new binaries and hooks at the next `gray-area` release boundary (version bump + tag is `gblock`'s call per `AGENTS.md`).

---

## I. Summary & Goals

### Problem & Value Case (`#1856`)

Today `telepathy send` to an Antigravity conversation writes a message file into `.system_generated/messages/` and reports `QUEUED`, conflating **transport** with **intake**:

1. **Silent compaction loss (#1856):** Both recorded losses in `#1856` (on `#1767` — `0eea6188` on 2026-11-06 and `31aafaf1` on 2026-11-13) were deferred or competing handoffs to **Antigravity recipients** that vanished across compaction while the sender believed they were delivered. Antigravity's mailbox clears a message's `undelivered/` marker when the client delivers it, leaving no durable record of whether the conversation accepted, deferred, or finished the request — and Antigravity (`agy 1.6.4`) has no compaction hook (`PreCompact`/`PostCompact`), so nothing reminds the conversation after compaction.
   - **How both `#1856` losses go with this built:**
     1. Sender runs `telepathy send <agy-id> <msg>` → `ledger.db` records `req-<8hex>` (`state=pending`, 7-day expiry) **first**, then `peer.EnqueueAgy` writes the framed body (carrying `[telepathy:req-<8hex>]` and the `inbox ack|defer|done|decline` commands) into Antigravity's native mailbox, and `peer.SendWake` wakes the conversation if idle.
     2. The mailbox delivers the body immediately (at next turn start if idle, or at the very next model step if running mid-turn — zero regression on today's delivery).
     3. The recipient records `telepathy inbox defer <id> --note "..."` (`state=deferred`, restarting the 7-day deadline from the moment of deferral) or `ack` / `done` / `decline`.
     4. Compaction wipes the conversation's context (or the request sat `pending` across compaction).
     5. On the next turn start, Antigravity's read-only `PreInvocation(0)` hook emits a bounded pointer (`[telepathy] ... (req-<8hex> deferred) — run <telepathy> inbox ...`), recovering the handoff immediately. The recipient can re-read the full body anytime via `telepathy inbox show <id>` in `<= 10,000`-byte UTF-8-safe pages.
     6. If the conversation was archived or abandoned and the request expires unclosed, it transitions to `dead_letter`, the sender receives an at-most-once truthful dead-letter notice per expiry (via its live Claude inbox socket, retried at later sweeps if offline, or its Antigravity native mailbox — never repeating every turn), and anyone inspecting `telepathy inbox dead-letter` or `telepathy agents` can inspect, `claim`, or close it.

### Scope & Stated Residues

- **Tracked:** Direct peer requests sent to **Antigravity recipients** via `telepathy send <agy-id> <msg>`.
- **Native Antigravity mailbox kept as carrier:** `peer.EnqueueAgy`, `peer.RouteAgyMailbox`, `peer.ScanMailboxes`, `telepathy agy-wake`, and `telepathy agents`'s `'waiting for Antigravity'` mailbox section keep their exact current behavior. Native Antigravity agent/task mail, pre-upgrade mailbox mail, mid-turn delivery, and old-sender mail all continue working unchanged.
- **Untracked Claude recipients (stated residue):** Requests to **Claude Code recipients** keep today's exact behavior — `SendMessage` for Claude-to-Claude (`SKILL.md` unchanged for Claude-to-Claude) and direct `peer.SendClaude` over `~/.claude/sessions/<pid>.json` `messagingSocketPath` from Antigravity/shell, under Claude's native `accept`/`hold`/`refuse`/bypass controls. A request to a Claude Code session is not tracked in `ledger.db` and can still be lost at compaction.
- **Version skew (stated residue):**
  - Old sender → new recipient: mailbox body still arrives and wakes normally, but is untracked in `ledger.db`.
  - New sender → old recipient: mailbox body still arrives and wakes normally; only the post-compaction reminder pointer is missing until the recipient updates at the release boundary.
- **Open-request reminder cost (stated trade-off):** While an Antigravity conversation has open requests in `ledger.db`, `PreInvocation(0)` appends one bounded pointer line (~230 bytes plus Antigravity's ~245-byte system-message wrapper ≈ **~100 tokens per turn**) until closed with `done`/`decline` or expired (0 tokens when no requests are open).
- **No idempotency key (stated residue):** Manually retrying `telepathy send` creates a second request row.

### Settled Rulings (`gblock`) vs Author Design Details

**`gblock`'s rulings** (conversation `31aafaf1` 2026-12-19 & 2026-12-23; Claude session `857f70c2` 2026-12-25, relayed — paraphrased, not verbatim quotes):
- **Architecture:** Shape B — brokerless SQLite ledger + read-only turn-start reminder hooks (zero new daemon process; concrete `*ledger.SQLiteStore`).
- **Scope:** Track requests to **Antigravity recipients only**; leave Claude recipients unchanged and untracked under Claude's native controls, stating the Claude compaction residue.
- **Carrier:** **Keep the native Antigravity mailbox** (`EnqueueAgy`, `ScanMailboxes`, `agy-wake`, and `agents`'s mailbox listing keep their current behavior, including mid-turn delivery and native agy mail). `ledger.db` records each request and its state, the post-compaction reminder pointer, and the dead-letter list.
- **`defer` deadline:** `telepathy inbox defer` restarts the 7-day expiry deadline from the moment of deferral.
- **Dead-letter queue & notice:** Open requests past expiry move to a shared claimable `dead_letter` list (never silently deleted) where anyone who inspects it (`telepathy inbox dead-letter` / `telepathy agents`) can inspect, `claim`, or close them. Dead-letter notice goes to the **sender only**, **one per expiry**; if the sender is gone, the item waits in `dead_letter`. **No pointer to other sessions.**
- **Compaction reminder & negative tripwire:** Option A — emit the open-request pointer on turn starts while requests remain open (0 tokens when none open; confirmed `agy 1.6.4` lacks compaction hooks, guarded by `shared/hookcore`'s `post-compact-cannot-inject` negative tripwire).
- **Approval & review:** Approved to build without further plan-audit rounds, carrying all Round 4 gaps as required tests (a–i below) and requiring an independent code review by Claude session `857f70c2` before merge.

**Author design choices (concrete parameters implementing the rulings above):**
- Dedicated `ledger.db` at `$XDG_STATE_HOME/special-circumstances/gray-area/ledger.db` (beside `failures.json`, sibling to `catalogue/catalogue.db`) so catalogue rebuilds (`telepathy backfill`) never wipe open requests.
- **Two-write ordering (`RecordRequest` first → `EnqueueAgy` second) with fail-open carrier fallback:** `RecordRequest` (bounded 1 s busy wait) inserts `state='pending', mailbox_path=''`; then `peer.EnqueueAgy` writes the mailbox file; on `EnqueueAgy` success `MarkQueued` records `mailbox_path`; on `EnqueueAgy` error `DeleteUnqueued` removes the ledger row and `send` exits 1 loudly. If `ledger.db` itself cannot be opened or written (newer schema, corrupt, unwritable, or locked >1 s), `send` still queues the message in Antigravity's native mailbox, prints `NOT RECORDED in ledger: <cause>`, and exits 0. If a crash kills `send` between `RecordRequest` and `EnqueueAgy`, `mailbox_path == ''` surfaces as `unconfirmed` in `inbox --sent` and `DELIVERY: unconfirmed` in `inbox show`.
- **Dedicated `dead_letter_notices` table keyed by `(item_id, expiry_seq)` with one shared dispatcher (`ledger.DispatchDeadLetterNotices`):** guarantees each expiry produces an at-most-once owed notice (claimed atomically with `dispatched_at = now` before transport posting, so concurrent sweeps cannot double-send; a kill between marking and posting, or a failed `ResetNoticeOwed` after transport error, can drop the notice, while `inbox --sent` always remains authoritative) with wording truthful to current delivery state (`expired unclosed`, `since been claimed by <id>`, or `since been marked <state> by <id>`), recording `items.expires_at` (never sweep time), delivered over live Claude inbox sockets (kept owed and retried at later sweeps if offline or on transport failure) or the Antigravity sender's native mailbox (never repeating every turn on `PreInvocation`), and cleanly produces a second notice on expire → claim → expire again.
- **Whole-output `<= 10,000`-byte rune-boundary-safe pagination & framing in `inbox`:** `inbox list`, `inbox --sent`, `inbox dead-letter`, and `inbox show <id>` are 100% read-only (never move state), cap the **entire** stdout output at `<= 10,000` bytes (strictly below Antigravity's measured `10,233`-byte foreground command truncation cliff), strip control characters (`unicode.IsControl` covering C0/DEL/C1 incl. ESC and U+009B, plus zero-width space U+200B and Unicode bidi overrides/isolates) and bound session IDs, titles, and notes, preserve `note_author` separately from `actor_session_id`, wrap `show` body slices in a per-render random boundary nonce (`[boundary=<16hex>]`), and split body slices cleanly (even on arbitrary non-UTF-8 runs) so consecutive pages concatenate byte-for-byte to exact `body`.
- **Lazy clock & SessionStart sweep:** `ReapDeadLetters` + `DispatchDeadLetterNotices` + `PruneClosed` (deleting only explicitly closed `done`/`declined` items older than 30 days) run in `SessionStart` sweeps (250 ms hook busy budget; never inside `send`), while every read query computes effective `dead_letter` on read.
- **PreInvocation(0)-only open-request pointer emission:** emit the Antigravity open-request pointer ONLY in `PreInvocation` (`invocationNum == 0`, `req.AgentID == ""`, top-level conversations only), NOT in `SessionStart`, and never repeat dead-letter notices on `PreInvocation`.

### Success Criteria

1. **Claude recipients untouched:** `telepathy send <claude-id> <msg>` keeps exact `peer.SendClaude` delivery, writes zero rows to `ledger.db`, and leaves `SKILL.md`'s Claude-to-Claude `SendMessage` rule unchanged.
2. **Antigravity mailbox + durable ledger:** `telepathy send <agy-id> <msg>` writes `ledger.db` first (`req-<8hex>`, fixed 7-day expiry, bounded 1 s lock wait, retrying up to 5 times on PK collision; on ledger failure still queues in mailbox, prints `NOT RECORDED in ledger`, and exits 0), writes Antigravity's native mailbox via `peer.EnqueueAgy` (carrying `[telepathy:<id>]` + `inbox` verbs; cleaning up ledger row and exiting 1 if `EnqueueAgy` fails), warns loudly on cross-`HOME` mismatch, and rings `peer.SendWake` (`peer.WakeContent`), exiting `0` once queued even if wake fails. Native agy mail, pre-upgrade mail, and old-sender mail continue to wake via `agy-wake` and list in `agents` unchanged.
3. **100% read-only `PreInvocation(0)` reminder pointer:** `gray-area-capture` on Antigravity `PreInvocation(0)` (`req.AgentID == "" && req.SessionID != ""`, top-level conversations only) fast-paths absent `ledger.db` (never creates), opens strictly `OpenRead` (250 ms busy timeout), runs bounded indexed queries (zero transcript I/O), and emits ONLY bounded pointer lines (`<= 5` IDs, `< 400` bytes, ~100 tokens incl. agy wrapper, never bodies/titles/notes) for THIS conversation's own open requests — never repeating dead-letter notices and no duplicate pointer from `SessionStart`.
4. **Honest 100% read-only `inbox` queries & `<= 10,000`-byte framed `show`/lists:** `inbox list`, `inbox --sent`, `inbox dead-letter`, and `inbox show <id>` NEVER mutate request state or create `ledger.db`. `inbox show <id>` and all list views bound the **entire** stdout output at `<= 10,000` bytes for any session IDs, title, note, and body (valid UTF-8 or raw bytes), use a per-render random boundary nonce on `BEGIN`/`END PEER BODY`, preserve `note_author` separately from `actor_session_id`, and display `mailbox_path == ''` as `unconfirmed`.
5. **Explicit intake, `defer` deadline restart, & unified one-shot truthful dead-letter notices:** `inbox defer` restarts `expires_at = now + 7d`. `claim` preserves immutable `items.recipient_id`, updates `deliveries.owner_session_id`, refreshes `expires_at = now + 7d`, and preserves `(note, note_author)` when `--note` is empty. Closed items (`done`/`declined`) refuse flipping (`ErrAlreadyClose`); agent sessions cannot spoof `--session`. Each expiry creates one `dead_letter_notices` row `(item_id, expiry_seq)` delivered once via the shared `ledger.DispatchDeadLetterNotices` with wording truthful to current state (Claude live socket retried while offline; Antigravity native mailbox), and produces a second notice on expire → claim → expire again. `PruneClosed` deletes only closed (`done`/`declined`) items >30d.
6. **Required Tests (a–i) & verification:** All 9 required tests (including live `HOOKCORE_LIVE=1` Antigravity `/compact` recovery and mid-turn delivery), `-race`, Windows cross-compile, `scripts/check`, `~/.qlty/bin/qlty`, CI, and independent Claude peer review by `857f70c2` pass.

---

## II. Technical Context

- **Language & Modules:** Go `1.27.1` in `plugins/gray-area/tools` (`modernc.org/sqlite`, `github.com/spf13/cobra`, `github.com/ctoforaday/special-circumstances/shared v0.1.1`) and `shared/hookcore` (test updates only — zero `shared` production API changes).
- **Store Path, Open Safety, Non-Mutating Reads & Test Isolation (`internal/ledger`):**
  - Default path: `GRAY_AREA_LEDGER` if set, else `$XDG_STATE_HOME/special-circumstances/gray-area/ledger.db` (fallback `~/.local/state/special-circumstances/gray-area/ledger.db`), overridable via persistent `--ledger` flag on `telepathy` (display `DefValue`: `$XDG_STATE_HOME/special-circumstances/gray-area/ledger.db`).
  - Directory mode `0700`, database file mode `0600` (POSIX; guarded by `runtime.GOOS != "windows"`).
  - **Future schema-upgrade policy:** `ledger.db` is authoritative durable state. Future `user_version` bumps migrate in place inside `BEGIN IMMEDIATE`; older binaries refuse `user_version > 1` loudly without touching the file.
  - **Non-mutating read path (`OpenRead`):** Antigravity `PreInvocation(0)`, `agents`, `inbox list`, `inbox --sent`, `inbox show`, and `inbox dead-letter` FIRST `os.Stat(path)` — if absent, return immediately without creating `ledger.db` — and use `OpenRead(path)` (`file:` URI with `?mode=ro&_pragma=query_only(1)&_defensive=1&_pragma=busy_timeout(250)`). Note: SQLite WAL mode may still map/create a transient `-shm` file alongside the DB when no writer holds it, while leaving `ledger.db` itself strictly read-only.
  - **Safe read-write open contract (`Open`, concrete `*ledger.SQLiteStore`):**
    1. All SQLite DSNs use `file:` URIs (`uriFor` with `filepath.Abs` + `net/url` escaping + Windows drive-letter leading slash).
    2. Existing non-empty file is preclassified read-only inside one read transaction (`classifySnapshot`, preventing torn reads under concurrent initialization): checks `PRAGMA user_version > 1` FIRST (refuses as newer-version, not foreign), then requires exact table set `{dead_letter_notices, deliveries, items}` at `v == 1` (refusing extra/missing tables as foreign) and 0 tables at `v == 0`.
    3. Read-write open uses `_txlock=immediate&_pragma=busy_timeout(<ms>)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=foreign_keys(1)` (`10s` CLI default `DefaultBusyTimeout`, `1s` `SendBusyTimeout` for `send`, `250ms` `HookBusyTimeout` for sweep hooks), wrapped in bounded jittered `SQLITE_BUSY` retry.
    4. Inside `BEGIN IMMEDIATE`, re-verifies `user_version` and table set, applies schema v1 DDL if empty, and stamps `PRAGMA user_version = 1` atomically.
  - **Host-state test isolation:** `telecli.Env.Ledger` populated by `Defaults()`; `telecli` refuses an empty `Env.Ledger` rather than falling back to host state. `telecli/main_test.go`, `telecli/golden_test.go`, `cmd/telepathy/main_test.go`, `cmd/telepathy/live_agy_wake_test.go`, `cmd/gray-area-capture/hook_test.go` (`TestMain` unsets `GRAY_AREA_LEDGER`), `cmd/gray-area-capture/preinvocation_test.go`, and `shared/hookcore/live_shipped_plugins_test.go` all isolate `XDG_STATE_HOME` / `GRAY_AREA_LEDGER` / `Env.Ledger`, pinned by host-isolation tests.
- **Schema (`ledger.db`, `user_version = 1`, 3 tables):**
  ```sql
  CREATE TABLE items (
      id             TEXT PRIMARY KEY,          -- "req-<8hex>"
      sender_id      TEXT NOT NULL,             -- session/conversation id or "shell"
      sender_harness TEXT NOT NULL,             -- "claude", "antigravity", or "shell"
      recipient_id   TEXT NOT NULL,             -- IMMUTABLE original Antigravity conversation id
      title          TEXT NOT NULL DEFAULT '',
      body           TEXT NOT NULL,
      mailbox_path   TEXT NOT NULL DEFAULT '',  -- set by MarkQueued after EnqueueAgy succeeds; '' surfaces as `unconfirmed`
      created_at     INTEGER NOT NULL,          -- unix seconds UTC
      expires_at     INTEGER NOT NULL DEFAULT 0 -- fixed 7-day open-request dead-letter deadline; restarted on defer/claim
  );
  CREATE INDEX idx_items_sender  ON items(sender_id, created_at);
  CREATE INDEX idx_items_expires ON items(expires_at);

  CREATE TABLE deliveries (
      item_id          TEXT PRIMARY KEY REFERENCES items(id) ON DELETE CASCADE,
      owner_session_id TEXT NOT NULL,              -- starts as items.recipient_id; updated by `claim` (preserving items.recipient_id)
      owner_harness    TEXT NOT NULL,              -- starts as "antigravity"; updated by `claim` (inferred on plain-shell `--session`)
      state            TEXT NOT NULL CHECK (state IN ('pending', 'acked', 'deferred', 'done', 'declined', 'dead_letter')),
      expiry_count     INTEGER NOT NULL DEFAULT 0, -- incremented on each transition into dead_letter
      actor_session_id TEXT NOT NULL DEFAULT '',   -- real session that last acted, or "shell"
      updated_at       INTEGER NOT NULL,
      note             TEXT NOT NULL DEFAULT '',
      note_author      TEXT NOT NULL DEFAULT ''    -- author of current note; preserved when a later transition passes empty --note
  );
  CREATE INDEX idx_deliveries_owner_state ON deliveries(owner_session_id, state);
  CREATE INDEX idx_deliveries_state       ON deliveries(state, updated_at);

  CREATE TABLE dead_letter_notices (
      id             INTEGER PRIMARY KEY AUTOINCREMENT,
      item_id        TEXT NOT NULL REFERENCES items(id) ON DELETE CASCADE,
      expiry_seq     INTEGER NOT NULL,              -- matches deliveries.expiry_count for this expiry (1, 2, ...)
      sender_id      TEXT NOT NULL,
      sender_harness TEXT NOT NULL,
      recipient_id   TEXT NOT NULL,                 -- immutable original recipient
      expired_at     INTEGER NOT NULL,              -- items.expires_at (never sweep time)
      dispatched_at  INTEGER NOT NULL DEFAULT 0,    -- 0 = owed; >0 = dispatched; -1 = shell sender (no notice target)
      UNIQUE(item_id, expiry_seq)
  );
  CREATE INDEX idx_dln_owed ON dead_letter_notices(dispatched_at);
  ```
- **Exact Dead-Letter Notice & Reap Semantics (Required Test c):**
  1. `materializeExpiredInTx` (shared across `ReapDeadLetters`, `Claim`, and `SetState`) runs inside `BEGIN IMMEDIATE`: finds every item with `deliveries.state IN ('pending','acked','deferred') AND items.expires_at > 0 AND items.expires_at < now`, updates `deliveries SET state = 'dead_letter', expiry_count = expiry_count + 1, updated_at = now`, and inserts `dead_letter_notices(item_id, expiry_count, sender_id, sender_harness, recipient_id, items.expires_at, 0)`. `ReapDeadLetters(now)` then returns all owed (`dispatched_at = 0`) notices joined with current delivery state.
  2. **Single shared dispatcher (`ledger.DispatchDeadLetterNotices`):** used by `gray-area-capture` sweeps and `inbox claim|done|decline`:
     - `shell` senders: atomically claimed and marked `dispatched_at = -1` (no interactive notice target; inspectable via `inbox --sent --all`).
     - `claude` senders: checks `catalogue.ReadSessionFiles` + `catalogue.Of(...) == catalogue.Live`. If offline, leaves `dispatched_at = 0` so a later sweep retries once live. If live, calls `ClaimNoticeForDispatch(noticeID, now)` — which atomically sets `dispatched_at = now WHERE id = ? AND dispatched_at = 0` AND re-reads the delivery's current `state`, `owner_session_id`, and `actor_session_id` inside the same transaction — formats one truthful notice with `FormatNoticeMessage` (sanitizing/bounding IDs, no reply command), and posts to the Claude inbox socket. On transport failure, calls `ResetNoticeOwed` so a later sweep retries.
     - `antigravity` senders: resolves the sender's conversation directory under `BrainDirs`. If absent, leaves `dispatched_at = 0` for retry. If present, claims via `ClaimNoticeForDispatch`, formats the truthful notice, and posts it once into the sender's native mailbox via `peer.EnqueueAgy` (never repeating on `PreInvocation`). On transport failure, calls `ResetNoticeOwed`.
     - **At-most-once delivery guarantee:** because `dispatched_at = now` is committed before transport posting, concurrent sweeps never double-deliver. A process kill between marking and posting, or a failed `ResetNoticeOwed` after transport error, can drop the notice; `inbox --sent` always remains the authoritative record.
  3. **Survives later `claim`/`done`/`decline` with truthful wording:** whether an item is claimed/closed BEFORE the first sweep or BETWEEN `ReapDeadLetters` and `DispatchDeadLetterNotices`, `ClaimNoticeForDispatch` reads current delivery state inside its transaction so the notice says `"expired at <items.expires_at> and has since been claimed by <owner>"` or `"has since been marked <state> by <actor>"`, never `"expired unclosed"`.
  4. **Expire → claim → expire again:** `Claim` leaves `expiry_count` at `1` (never resets it) and refreshes `expires_at = now + 7d`. When the claimed item expires a second time, `expiry_count` increments to `2` and inserts `(item_id, expiry_seq = 2, dispatched_at = 0)`, producing a second notice.
  5. **Effective `dead_letter` on read:** Every read query (`OpenSummaryForSession`, `InboxList`, `SentList`, `DeadLetterList`, `GetItem`, `WaitingCounts`) treats open rows with `expires_at > 0 AND expires_at < now` as effectively `dead_letter` even before `ReapDeadLetters` runs.
- **Exact Hook Behavior (`gray-area-capture` — zero new hook events in either manifest):**
  - **Antigravity `PreInvocation` (`hookcore.IsTurnStartPreInvocation(req.Raw) && req.AgentID == "" && req.SessionID != ""`):**
    - Fast-path `os.Stat(ledgerPath)` — if absent, return empty (never create).
    - Strictly `OpenRead` (`mode=ro`, `busy_timeout(250)`, zero writes, zero transcript I/O, bounded indexed queries).
    - Queries ONLY THIS conversation's own non-expired open requests (`pending`/`acked`/`deferred`). Never emits pointers for dead-letter notices or other sessions' items.
    - Emits one bounded pointer line via `hookcore.Response.AdditionalContext` (keeping `ensure`/`hookfailures` in `Say`; capped at 5 IDs + `(+N more)`, `< 400` bytes / ~100 tokens incl. agy wrapper, never bodies/titles/notes):
      - `[telepathy] <P> pending, <O> open peer request(s) (<up to 5 id(state)>[ +N more]) — run <telepathy> inbox to list, inbox show <id> to read, inbox ack|defer|done|decline <id>`
  - **Antigravity `SessionStart` (`phase == ""` runs `sweep()` at `main.go:641`, Required Test i):**
    - Does NOT emit the reminder pointer (avoiding duplicate turn-1 pointers alongside `PreInvocation(0)`).
    - Inside `sweep()`: runs `reapLedgerSweep(now, r)` ONLY if `ledger.db` already exists (`os.Stat` fast-path — never creates `ledger.db`), opening with `HookBusyTimeout` (`250ms`), running `ReapDeadLetters` + `DispatchDeadLetterNotices` + `PruneClosed(now)` (deletes only `done`/`declined` items older than 30 days).
  - **Claude `SessionStart -phase sweep`:** runs the exact same `reapLedgerSweep(now, r)` (never creates `ledger.db` when absent).
  - **Fail-open:** hook ledger errors record `stageLedger` in `hookfailures` and ALWAYS exit `0`.
- **Whole-Output `<= 10,000`-Byte UTF-8-Safe `inbox show <id>` & Bounded Lists (Required Test d):**
  - `inbox list`, `inbox --sent`, `inbox dead-letter`, and `inbox show <id>` are 100% `OpenRead` (never mutate state).
  - List views cap output at `<= 9,500` bytes with `--offset` pagination and label every note with its author (`by <short-author>: <sanitized note>`).
  - Every `inbox show <id>` page carries explicit peer framing:
    - Top banner: `[telepathy — peer request <id> from <sender_id> (<sender_harness>), NOT your user]`
    - Metadata (`STATE`, optional `DELIVERY: unconfirmed`, `FROM`, `ORIGINAL-RECIPIENT`, optional `OWNER`, `CREATED`, `EXPIRES`, optional `LAST-ACTOR`)
    - `PEER-TITLE (from <sender_label>): <sanitized bounded title>` (`<= 256` bytes)
    - `PEER-NOTE (from <note_author>): <sanitized bounded note>` (`<= 256` bytes; preserves original `note_author`)
    - `--- BEGIN PEER BODY [boundary=<16hex>] (from <sender_label>, bytes <start>-<end> of <total>, raw verbatim) ---` (per-render `crypto/rand` 64-bit boundary nonce)
    - Verbatim `ledger.SliceUTF8` slice of `body` (splits cleanly on valid UTF-8 rune boundaries AND always advances on arbitrary invalid non-UTF-8 byte runs so consecutive slices concatenate byte-for-byte back to exact `body`)
    - `--- END PEER BODY [boundary=<16hex>] (from <sender_label>) ---`
    - When `end < len(body)`: `[next page: <selfPath> inbox show <id> --offset <end>]`
  - Computes exact remaining byte budget `bodyBudget = 10000 - len(header) - len(worstBegin) - len(endBanner) - len(worstFooter)` so **the entire stdout output is strictly `<= 10,000` bytes for ANY session IDs, title, note, and body.**
  - Sanitization strips control characters via `unicode.IsControl` (C0 incl. ESC, DEL, C1 incl. U+009B) plus U+200B and Unicode bidi overrides/isolates, with zero regexes in shipped sanitization code.

---

## III. Proposed Changes

### Directory Tree

```text
AGENTS.md                                             [MODIFY] add ledger hook reminders & inbox to HOOKCORE_LIVE=1 trigger list; note durable ledger for Antigravity recipients
README.md                                             [MODIFY] update agents, send rows; add inbox; document peer-request store for Antigravity recipients (wording compliant with FEOV vocabulary gate)
plugins/gray-area/
├── .claude-plugin/
│   └── hooks.json                                    [MODIFY — description only] note sweep ledger reaping; ZERO new Claude hook events
├── hooks.json                                        [UNCHANGED] already runs SessionStart & PreInvocation
├── hooks/
│   └── README.md                                     [MODIFY] document Antigravity PreInvocation(0) read-only reminder pointer & SessionStart sweep ledger reaping
├── requirements.json                                 [MODIFY] update gray-area-capture purpose to include ledger reminders and dead-letter reaping
├── README.md                                         [MODIFY] document ledger verbs (send for Antigravity, inbox list/show/dead-letter/claim/ack/defer/done/decline/--sent, at-most-once dead-letter notices)
├── skills/telepathy/
│   └── SKILL.md                                      [MODIFY] keep Claude-to-Claude SendMessage rule unchanged; update §2 & send contract for Antigravity mailbox+ledger, inbox/dead-letter/claim, fail-open NOT RECORDED, unconfirmed, at-most-once notices, Claude untracked compaction residue & old-sender skew; fix broken SQL WHERE state = 'live'
└── tools/
    ├── cmd/gray-area-capture/
    │   ├── main.go                                   [MODIFY] wire Antigravity PreInvocation(0) read-only pointer (AdditionalContext) & sweep() reapLedgerSweep (absent-DB fast-path); gate PreInvocation on req.AgentID == ""
    │   ├── report.go                                 [MODIFY] add stageLedger hookfailures.Stage constant
    │   ├── ledger.go                                 [NEW]    OpenRead fast-path (250ms), bounded open-request pointer formatter (<=5 IDs, never body/title/note, no repeating dead-letter pointers), sweep ReapDeadLetters + DispatchDeadLetterNotices + PruneClosed
    │   ├── ledger_test.go                            [NEW]    unit tests: Antigravity PreInvocation(0) pointer & 5-ID cap, no repeating PreInvocation dead-letter pointer, subagent AgentID guard, Antigravity SessionStart empty-phase sweep() (Required Test i), absent-DB zero-create, fail-open on locked/corrupt DB, sweep ReapDeadLetters + Claude socket & Antigravity mailbox notice dispatch
    │   ├── hook_test.go                              [MODIFY] unset GRAY_AREA_LEDGER in TestMain
    │   └── preinvocation_test.go                     [MODIFY] isolate GRAY_AREA_LEDGER in existing PreInvocation tests
    ├── cmd/telepathy/
    │   ├── live_agy_wake_test.go                     [MODIFY] isolate Env.Ledger / XDG_STATE_HOME; keep all 5 existing subtests intact (incl. native agy mail, Required Test h); add live subtests DeferSurvivesCompaction (/compact -> CHECKPOINT -> post-CHECKPOINT hook reminder, Required Test a) and MidTurnReachesNextStep (Required Test b)
    │   └── main_test.go                              [MODIFY] isolate XDG_STATE_HOME/GRAY_AREA_LEDGER; update help/exit assertions
    └── internal/
        ├── ledger/
        │   ├── store.go                              [NEW]    concrete types, 6-state enum (pending/acked/deferred/done/declined/dead_letter), timeouts (DefaultBusyTimeout/SendBusyTimeout/HookBusyTimeout), crypto/rand ID generator, DefaultPath, SliceUTF8 (valid UTF-8 + non-UTF-8 safe)
        │   ├── sqlite.go                             [NEW]    concrete *SQLiteStore: OpenRead (mode=ro, 250ms), safe Open (classifySnapshot, user_version > 1 check before exact {dead_letter_notices,deliveries,items} check, BEGIN IMMEDIATE DDL+stamp, jittered BUSY retry), idx_items_sender/idx_items_expires/idx_deliveries_*/idx_dln_owed, MarkQueued/DeleteUnqueued, materializeExpiredInTx (records items.expires_at), ReapDeadLetters, ClaimNoticeForDispatch, ResetNoticeOwed, MarkNoticeSkipped, PruneClosed (30d closed only), Claim (preserves immutable recipient_id & note_author, refreshes 7d deadline), SetState (refuses closed flips with ErrAlreadyClose, enforces owner, restarts 7d on defer)
        │   ├── dispatch.go                           [NEW]    single shared DispatchDeadLetterNotices (Claude live socket + offline/failure retry, Antigravity native mailbox + absent-dir/failure retry, at-most-once claim before post, truthful FormatNoticeMessage with cleanID)
        │   └── sqlite_test.go                        [NEW]    unit, -race concurrency, absent-DB no-create, OpenRead write refusal, foreign-DB / extra-table / future-version refusal, schema index check, Required Test c (exact items.expires_at, offline/transport/absent-dir retry, claim before sweep, claim between reap & dispatch, 8-way concurrent dispatch = 1 notice, expire->claim->expire = 2nd notice, hostile ID sanitization), Required Test e (defer restarts 7d deadline), 30d closed-only prune (dead letter aged >30d kept), note_author preservation, closed done/declined flip refusal, ownership & shell-without-session guards, SliceUTF8 valid & raw 0x80 tests
        ├── peer/                                     [UNCHANGED] native mailbox carrier (EnqueueAgy, RouteAgyMailbox, ScanMailboxes, SendWake, SendClaude) stays intact
        └── telecli/
            ├── root.go                               [MODIFY] add --ledger persistent flag (portable DefValue, refuse empty Env.Ledger) & injectable EnqueueAgy/liveness hooks on Env; register inbox
            ├── root_test.go                          [MODIFY] update TestEveryVerbIsDocumented, TestTheSharedFlagsArePersistent ("ledger"), TestTheDefaultShownIsNotTheDefaultUsed; add ledger host-isolation test
            ├── main_test.go                          [MODIFY] isolate XDG_STATE_HOME and GRAY_AREA_LEDGER in TestMain
            ├── send.go                               [MODIFY] Claude target unchanged (zero ledger rows, Required Test f); Antigravity target writes ledger.db first (1s busy timeout; fail-open to mailbox with NOT RECORDED + cause + exit 0 on ledger fault) -> EnqueueAgy (DeleteUnqueued on failure reporting both errors if cleanup fails, MarkQueued on success, Required Test g) -> WakeContent, cross-HOME warning
            ├── inbox.go                              [NEW]    telepathy inbox [list|show|dead-letter|claim|ack|defer|done|decline] [--session|--all|--sent|--offset|--note] (100% read-only list/--sent/show/dead-letter; <=10,000-byte whole-output UTF-8/non-UTF-8-safe show with per-render random boundary nonce & sender labels [Required Test d]; unicode.IsControl sanitization; inferSessionHarness on plain-shell claim --session; defer restarts 7d [Required Test e]; claim preserves immutable recipient_id & note_author; real actor attribution & blocked agent --session spoofing)
            ├── agywake.go                            [UNCHANGED] wakes Antigravity daemon conversations with unread mailbox mail (native + telepathy + pre-upgrade, Required Test h)
            ├── agents.go                             [MODIFY] keep existing 'waiting for Antigravity' mailbox section intact (Required Test h); add OpenRead ledger open/dead-letter summary section below it
            ├── send_test.go, send_queued_test.go,
            │   agy_test.go, agents_waiting_test.go,
            │   golden_test.go, testdata/golden/*.golden [MODIFY] isolate Env.Ledger; update goldens (all 10 help-*.golden incl. help-agy-provision.golden; agents*.golden; send-queued-*.golden); add help-inbox.golden
            └── ledger_cli_test.go                    [NEW]    end-to-end CLI tests covering Required Tests c, d (<=10,000-byte whole output against literal 10000 with 4KB hostile IDs, C1/U+200B/bidi, huge title/note, multibyte UTF-8 + 20KB 0x80 bodies rejoining byte-for-byte, varying boundary nonces, exact sender labels on title & BEGIN/END banners, bounded lists), e (defer 7d restart), f (Claude send untouched & zero ledger rows), g (normal send pending not unconfirmed, ledger failures fail-open with specific NOT RECORDED cause, EnqueueAgy cleanup & double-failure reporting, real SIGKILL -> unconfirmed), h (native agy mail + pre-upgrade mail + old-sender mail still wake & list), ownership/claim/closed-flip/shell-no-session/unknown-flag guards, and cross-HOME warning
shared/hookcore/
├── asymmetry_table_test.go                           [MODIFY] add gray-area-capture/ledger.go to post-compact-cannot-inject RelyingOn (negative tripwire); note ledger tracking on peer-inbox-socket-vs-mailbox-delivery
└── live_shipped_plugins_test.go                      [MODIFY] isolate XDG_STATE_HOME/GRAY_AREA_LEDGER in TestLiveShippedClaudePlugins
docs/
└── local-development.md                              [MODIFY] update line 299 for new live compaction & mid-turn subtests in TestLiveAntigravityMailboxWake
```

### Consumer Census

Command re-run against clean `origin/main` (`8b5828494`):
```sh
git grep -n "EnqueueAgy\|RouteAgyMailbox\|ScanMailboxes\|telepathy.*send\|agy-wake\|gray-area-capture" -- README.md plugins/ scripts/ shared/ docs/ AGENTS.md
```

| Consumer | File | Action |
|---|---|---|
| Root README | `README.md` | **MODIFY** — update `agents`, `send` rows, add `inbox`, document peer-request store for Antigravity recipients |
| `AGENTS.md` | `AGENTS.md` | **MODIFY** — add ledger reminders & `inbox` to `HOOKCORE_LIVE=1` trigger list; update peer messaging note |
| `internal/peer` | `plugins/gray-area/tools/internal/peer/{agy.go,agy_lock_unix.go,peer.go,mailbox_test.go,peer_test.go}` | **UNCHANGED** — native Antigravity mailbox remains carrier; `EnqueueAgy`, `RouteAgyMailbox`, and `ScanMailboxes` keep exact current behavior |
| `telepathy agy-wake` & `agy-provision` | `plugins/gray-area/tools/internal/telecli/{agywake.go,agy_test.go,agyprovision.go,wakeoff_test.go}` | **UNCHANGED** (behavior; `help-agy-*.golden` gains persistent `--ledger` flag) — native/pre-upgrade/old-sender/new mailbox mail all wake unchanged |
| `telepathy send` & tests | `plugins/gray-area/tools/internal/telecli/{send.go,send_test.go,send_queued_test.go,selfpath_test.go,golden_test.go}`, `testdata/golden/help-send.golden`, `send-queued-*.golden` | **MODIFY** — Claude target unchanged; Antigravity target writes `ledger.db` first (1s busy wait; fail-open to mailbox with `NOT RECORDED` + cause on ledger fault) -> `EnqueueAgy` (cleanup on error) -> `SendWake`, cross-`HOME` warning, update goldens |
| `telepathy root` & test isolation | `plugins/gray-area/tools/internal/telecli/{root.go,root_test.go,main_test.go}`, `cmd/telepathy/main_test.go`, `testdata/golden/help-*.golden` (all 10 incl. `help-agy-provision.golden`) | **MODIFY** — add `--ledger` (portable `DefValue`), isolate `XDG_STATE_HOME`/`GRAY_AREA_LEDGER`, register `inbox`, update `TestEveryVerbIsDocumented`, `TestTheSharedFlagsArePersistent`, `TestTheDefaultShownIsNotTheDefaultUsed` |
| `telepathy agents` | `plugins/gray-area/tools/internal/telecli/{agents.go,agents_waiting_test.go}`, `testdata/golden/agents*.golden`, `help-agents.golden` | **MODIFY** — keep existing mailbox waiting section intact; append `OpenRead` ledger open/dead-letter section |
| `gray-area-capture` & tests | `plugins/gray-area/tools/cmd/gray-area-capture/{main.go,report.go,hook_test.go,preinvocation_test.go}` | **MODIFY** — wire Antigravity `PreInvocation(0)` read-only reminder pointer & `sweep()` reap/dispatch/prune (both Claude `sweep` and Antigravity `SessionStart`), `stageLedger`, unset `GRAY_AREA_LEDGER` in `hook_test.go` |
| Hook manifests, README & requirements | `plugins/gray-area/.claude-plugin/hooks.json` (description only; zero new events), `plugins/gray-area/hooks/README.md`, `plugins/gray-area/requirements.json` | **MODIFY** — update description/docs for ledger reminders & sweep reaping |
| Antigravity root `hooks.json` | `plugins/gray-area/hooks.json` | **UNCHANGED** — already invokes `gray-area-capture` on `SessionStart` & `PreInvocation` |
| Live & integration tests | `plugins/gray-area/tools/cmd/telepathy/live_agy_wake_test.go`, `shared/hookcore/{asymmetry_table_test.go,live_shipped_plugins_test.go}` | **MODIFY** — isolate ledger paths, add live compaction & mid-turn subtests (Required Tests a & b), add `ledger.go` to `post-compact-cannot-inject` RelyingOn |
| Skills & docs | `plugins/gray-area/skills/telepathy/SKILL.md` (keep Claude-to-Claude `SendMessage`; update §2 & send/inbox/dead-letter; state fail-open, `unconfirmed`, at-most-once notices, Claude compaction & old-sender skew residues; fix SQL), `plugins/gray-area/README.md`, `docs/local-development.md` | **MODIFY** — document new verbs and mailbox+ledger model (commit carries `Rule-Class:` and `Sibling-Sweep:` trailers for `SKILL.md`) |
| `scripts/fetchbingen`, `scripts/validatejson` | `scripts/fetchbingen/`, `scripts/validatejson/` | **UNCHANGED** — zero hook manifest event schema changes |
| Non-mailbox census hits (infrastructure/fixtures) | `cmd/gray-area-capture/{catalogue.go,failures_test.go,main_test.go}`, `internal/catalogue/liveness.go`, `internal/claims/coverage.go`, `plugins/prosthetic-conscience/tools/internal/{checkpointrestore/main.go,doctor/straybin*.go,sessionstart/main*.go}`, `shared/agydaemon/agydaemon*.go`, `shared/hookcore/{dual_target_integration_test.go,live_asymmetry_test.go,live_asymmetry_crosscompat_test.go,live_system_install_test.go,testdata/agy-1.5.0/*.json}`, `shared/progpath/progpath_test.go`, `shared/testhome/testhome.go` | **UNCHANGED** — matched by census tokens in unrelated binary/hook/daemon checks |

---

## IV. Risk & Mitigation

| Risk | L × I × C | Mitigation |
|---|---|---|
| **R1. Two-write split or ledger outage blocking mailbox delivery** | Med × High × Low | Write `ledger.db` FIRST (`mailbox_path=""`, bounded 1 s busy wait), then `peer.EnqueueAgy`, then `MarkQueued`. On ledger failure (newer schema, corrupt, unwritable, or locked >1 s), `send` fails open to the native mailbox, prints `NOT RECORDED in ledger: <cause>`, and exits `0`. On `EnqueueAgy` error, `DeleteUnqueued` cleans up and `send` exits `1` loudly (reporting both errors if cleanup also fails). A kill between `RecordRequest` and `EnqueueAgy` (or a failed `MarkQueued`) leaves `mailbox_path == ""`, surfaced as `unconfirmed` in `inbox --sent` and `DELIVERY: unconfirmed` in `inbox show`. Pinned by Required Test g. |
| **R2. Dead-letter notice erased, misdated, duplicated, or falsely worded on race** | Med × High × Low | Dedicated `dead_letter_notices` table keyed by `(item_id, expiry_seq)` recording `items.expires_at` (never sweep time), dispatched through one shared `DispatchDeadLetterNotices`. `ClaimNoticeForDispatch` atomically claims (`dispatched_at = now`) and reads current delivery state inside the same transaction so concurrent sweeps never double-deliver and items claimed/closed before or between reap and dispatch produce truthful `"since been claimed/marked ..."` wording. Offline Claude senders, unreachable Antigravity dirs, and transport failures stay owed for later sweep retries. At-most-once kill window between mark and post is documented; `inbox --sent` remains authoritative. Pinned by Required Test c. |
| **R3. `inbox show` or list views exceeding Antigravity's measured `10,233`-byte output cliff, splitting UTF-8 runes, or allowing peer framing forgery** | Med × High × Low | Whole stdout output of `show` (`<= 10,000` bytes) and lists (`<= 9,500` bytes) is strictly bounded for ANY session IDs, title, note, and body (valid UTF-8 or raw invalid bytes); `SliceUTF8` never stalls and pages rejoin byte-for-byte; `unicode.IsControl` + U+200B + bidi stripping sanitizes all metadata/IDs; `show` wraps body slices in a per-render `crypto/rand` `[boundary=<16hex>]` nonce with exact sender labels on title and `BEGIN`/`END` banners; `note_author` is stored separately from `actor_session_id`; read verbs are 100% `OpenRead`. Pinned by Required Test d. |
| **R4. Antigravity subagents stealing parent pointers or duplicate turn-1 pointers** | High × High × Low | Gate reminder pointer strictly on `PreInvocation` (`invocationNum == 0 && req.AgentID == "" && req.SessionID != ""`); `SessionStart` never emits a pointer; Antigravity `SessionStart` empty-phase `sweep()` covered by Required Test i. |
| **R5. Foreign DB corruption, silent DB creation on read, torn open reads, or WAL `SQLITE_BUSY`** | Med × High × Low | `PreInvocation(0)`, `agents`, and all read-only `inbox` paths fast-path absent `ledger.db` (no create) and use `OpenRead` (`mode=ro`, `query_only(1)`, `_defensive=1`, `250ms` busy timeout); `classifySnapshot` reads `user_version` + `sqlite_master` in one read transaction; `Open` checks `user_version > 1` before exact `{dead_letter_notices,deliveries,items}` check, initializes inside `BEGIN IMMEDIATE`, and retries `SQLITE_BUSY` with jittered backoff; hooks record `stageLedger` and always exit `0`. |
| **R6. Cross-`HOME` (`universe.sh`) ledger split or host-state test leakage** | Med × High × Low | `send` warns loudly when `ledger.db` lies outside recipient's home without shared `GRAY_AREA_LEDGER`; refuse empty `Env.Ledger`; isolate `XDG_STATE_HOME` / `GRAY_AREA_LEDGER` / `Env.Ledger` across all tests and live rigs. |
| **R7. Claude untracked compaction residue & version skew** | Med × Med × Low | Explicitly stated in §I, `SKILL.md`, and CLI help; Claude recipients remain 100% untouched (`SendClaude` / `SendMessage`). |
| **R8. Windows path/URI/permission regressions** | Med × Med × Low | `file:` URI escaping via `uriFor`, POSIX mode assertions guarded by `runtime.GOOS != "windows"`, per-package Windows cross-compile in §V.2. |

---

## V. Verification Plan

### 1. Required Tests (a–i, each verified to fail when its guarded code is broken)
- **a (Live `HOOKCORE_LIVE=1`):** `TestLiveAntigravityMailboxWake/DeferSurvivesCompaction` — send request to Antigravity, `defer` it, force a real compaction via `/compact` over `stream-json` (assert `CHECKPOINT` present in transcript), run next turn and assert a hook-injected `PreInvocation(0)` reminder with `req-<id>` appears strictly AFTER the `CHECKPOINT` step in the transcript.
- **b (Live `HOOKCORE_LIVE=1`):** `TestLiveAntigravityMailboxWake/MidTurnReachesNextStep` — send request mid-turn while Antigravity is running a tool call; assert the mailbox body reaches the model at the next step as today.
- **c (Unit):** `TestDispatchDeadLetterNoticesLifecycleRacesAndOfflineRetry`, `TestDispatchRetriesOnTransportFailureAndMissingAgyDir` (`internal/ledger/sqlite_test.go`), and `TestDeadLetterNoticeLifecycleAndRacesCLI` (`internal/telecli/ledger_cli_test.go`) — exact `items.expires_at` timestamp; at-most-once per expiry (8-way concurrent dispatch sends 1); offline Claude, transport failures, and missing Antigravity dir stay owed and retry; claim/close before sweep OR claim landing between reap and dispatch delivers truthful `"since been claimed/marked ..."` wording; expire → claim → expire again produces a second notice; hostile IDs sanitized and bounded.
- **d (Unit):** `TestInboxShowOutputCapUTF8AndFraming` (`internal/telecli/ledger_cli_test.go`) — with 4 KB hostile IDs (C0/C1/U+200B/bidi), huge `title`/`note`, multibyte UTF-8 `body`, and raw 20 KB `0x80` `body`, whole stdout output is `<= 10,000` bytes (asserted against literal `10000`) on every page; consecutive pages rejoin byte-for-byte; per-render `[boundary=<16hex>]` nonces differ across two renders; exact sender labels appear on `PEER-TITLE` and `BEGIN`/`END PEER BODY`; `note_author` preserved across empty-note claim/close; 160-item lists stay `<= 10,000` bytes with author-labelled notes; `show` is 100% read-only.
- **e (Unit):** `TestDeferRestartsSevenDayDeadline` (`internal/ledger/sqlite_test.go`) and `TestInboxDeferRestartsSevenDayDeadlineCLI` (`internal/telecli/ledger_cli_test.go`) — `defer` at `t0 + 5d` moves `expires_at` to `t0 + 5d + 7d`.
- **f (Unit):** `TestSendToClaudeUnchangedWritesNoLedgerRow` (`internal/telecli/ledger_cli_test.go`) — sending to a Claude recipient delivers via inbox socket identically to `main` and creates no `ledger.db` / writes zero rows.
- **g (Unit):** `TestSendTwoWriteFailureAndKillBoundaries` (`internal/telecli/ledger_cli_test.go`) — normal send marks queued (`pending`, not `unconfirmed`); ledger failures (v2 schema, corrupt, unwritable dir, read-only write failure, write lock bounded ~1 s) fail open to mailbox with `NOT RECORDED in ledger: <cause>` and exit `0`; `EnqueueAgy` failure cleans up via `DeleteUnqueued` and exits `1` (reporting both errors if cleanup also fails); real `SIGKILL` between `RecordRequest` and `EnqueueAgy` surfaces as `unconfirmed`.
- **h (Unit + Live):** `TestNativePreUpgradeAndOldSenderMailStillWakeAndList` (`internal/telecli/ledger_cli_test.go`) and `TestLiveAntigravityMailboxWake/WakeOnlyRealMail` — native agy mail, pre-upgrade mailbox mail, and old-sender mail still wake via `agy-wake` and list in `agents`.
- **i (Unit):** `TestAgySessionStartEmptyPhaseRunsSweep` (`cmd/gray-area-capture/ledger_test.go`) — Antigravity `SessionStart` with empty `-phase ""` runs `sweep()` cleanly (fast-paths absent `ledger.db`, reaps expired items and dispatches notices when present, and emits no duplicate reminder pointer).

### 2. Automated Unit, Concurrency, Golden & Gate Checks
```sh
unset $(env | grep -o '^FEOV_[A-Z_]*') || true
go -C plugins/gray-area/tools test -race -count=1 ./...
go -C shared test -race -count=1 ./...
for pkg in ./internal/ledger ./internal/peer ./internal/telecli ./cmd/gray-area-capture ./cmd/telepathy; do
  GOOS=windows GOARCH=amd64 go -C plugins/gray-area/tools test -c -o /dev/null "$pkg"
done
go -C scripts run ./check
~/.qlty/bin/qlty check --no-formatters --output-format json $(git diff --name-only --diff-filter=AM origin/main -- '*.go')
```

### 3. Driveable Checks on Real Harnesses (`HOOKCORE_LIVE=1`)
```sh
unset $(env | grep -o '^FEOV_[A-Z_]*') || true
HOOKCORE_LIVE=1 go -C plugins/gray-area/tools test -v -count=1 -timeout 15m -run '^TestLiveAntigravityMailboxWake$' ./cmd/telepathy/
HOOKCORE_LIVE=1 go -C shared test -v -count=1 -run '^TestLiveShippedClaudePlugins$' ./hookcore/
HOOKCORE_LIVE=1 go -C shared test -v -count=1 -run '^TestLiveAsymmetries/(post-compact-cannot-inject|peer-inbox-socket-vs-mailbox-delivery)$' ./hookcore/
```

### 4. Peer Verification & CI Gate
1. **CI gate:** all required PR checks green (`0 failing`) on PR #2078's final pushed head.
2. **Independent post-implementation code review:** send PR #2078's final green head to Claude session `857f70c2` over `telepathy` once CI is green; do NOT merge before `857f70c2` signs off and `gblock` approves merge.
