# gray-area hooks — why each entry in `hooks.json` is wired the way it is

`hooks.json` holds the wiring; this file holds the reasons. They used to sit in the file itself as a
`_comment` key, and the client prints an "unknown key … ignored" warning for every such key at the
start of every session (#913), so the reasons live here. `scripts/validatejson` fails any key in a
plugin `hooks.json` that the hooks reference does not document.

## Every hook

Every command is wrapped in the bootstrap guard prosthetic-conscience established: a fresh
plugin-cache version ships from git WITHOUT binaries, and an unguarded hook crash-storms every tool
call in that window. The guard hands a missing binary to hooks/fetch-bin.sh, which installs the
plugin's binaries from its pinned release in the background (prosthetic-conscience's hooks/README.md
describes the fetcher).

## SessionStart

SessionStart records where the MAIN session's transcript is — SubagentStop only ever hands over a
SEAT's, so without this row a consumer has no non-guessing way to find the session's own trajectory
(plans/gray-area.md §11.2). The event is passed with -event rather than inferred from the payload:
the wiring already knows which hook it registered for.

SessionStart also REGISTERS the session in the catalogue before it closes out any other: a row for
it, reopened if closure had settled it, and the Remote Control cloud id copied from the client's own
session file (`~/.claude/sessions/<pid>.json`, the hook's parent). That file exists at SessionStart
and is gone by SessionEnd, and transcripts do not reliably carry the id, so this is the moment it
can be captured — and it is what telepathy's `agents --lost` offers as the reattach after a restart.
The session counts itself live for that closure pass, so it is never closed by its own start.

On Claude Code, `SessionStart` runs as two entries: a synchronous `-phase fast` hook (`ensure`,
the `kindSession` manifest row, and `Settle` for human-visible failure banners, touching neither
SQLite nor the transcript tree) and an `"async": true` `-phase sweep` hook (catalogue registration
including `bridge_session_id` from the parent client's session file, full transcript-tree closure
sweep, daily retention, dead-letter reaping, one-shot truthful dead-letter notice dispatch to
live Claude inbox sockets with offline retry or Antigravity native mailboxes, 30-day closed-item
pruning on `ledger.db` when it already exists with a 250 ms lock budget, and `Persist`).
Antigravity runs one synchronous `SessionStart` hook (empty `-phase`) combining both halves,
emitting no reminder pointer (so turn 1 never duplicates `PreInvocation`).

## PreInvocation (Antigravity)

Antigravity's `SessionStart` runs the SessionStart work above once, when a conversation is created.
`PreInvocation` fires before every model step and runs on a turn's first step (`invocationNum` 0)
only: it runs the hook binaries' version check (so a conversation resumed on a new language server,
or after a plugin update, heals a stale hook binary) and, for top-level conversations only
(`agent_id == ""`), reads `ledger.db` strictly read-only (`mode=ro`, `query_only=1`, `_defensive=1`,
250 ms busy timeout, fast-pathing absent files without creating them) to inject a bounded pointer
(`<= 5` IDs, ~100 tokens including wrapper, never bodies, titles, or notes) for this conversation's
open peer requests. (Sender dead-letter notices travel once via the sender's native mailbox or
Claude socket during sweeps and never repeat on every turn.) It cannot ride on `SessionStart`,
because `SessionStart` does not fire on resume or after compaction (observed, agy 1.5.0–1.6.4).
It writes no session row and emits nothing when no open requests exist for this conversation.

## Stop and SessionEnd

Stop and SessionEnd feed the CATALOGUE and write no manifest row: Stop is the turn boundary, where a
session's own transcript has just grown, and SessionEnd is the last chance to read it before the
session is gone. Their cost is the read of one file's tail, not a reprojection.

On Claude Code, `Stop` sets `"async": true`, keeping turn-end SQLite ingest and WAL lock waits off
the interactive turn-return path while still capturing `bridge_session_id` from the parent client's
live session file. `SessionStart` (human-visible failure banners and `kindSession` manifest row),
`SubagentStop` (single ~1 KB manifest append read immediately by `audit-seat-coverage`), and
`SessionEnd` (final turn commit inside the 1.5 s exit budget, catching any `claude -p` teardown
termination of an in-flight async `Stop`) stay synchronous.

Stop registers the session as SessionStart does, in the same open, before it ingests: a session
resumed after closure is reopened at its first turn end, and a session whose SessionStart waits for
a resumed client gets its cloud id at Stop. SessionEnd only ingests — the session file the
registration reads is already gone by then.

## What happens when the hook fails

Every event here exits 0 whatever happened — a broken store must never cost a session its turn — and
a hook's stderr at exit 0 reaches the client's debug log and nobody (measured: it appears in the
transcript only inside a `hook_success` record whose `content` is empty, and a live session asked
straight afterwards had not seen it). So each failure is also a field on a record,
`~/.local/state/special-circumstances/gray-area/failures.json`, keyed by the STAGE that failed and
the project it failed in, written by `internal/hookfailures` (generated from
`scripts/internal/hookfailures`, shared with the other plugins).

Synchronous `SessionStart` (`-phase fast` on Claude Code, combined `SessionStart` on Antigravity)
shows what is due as one top-level `systemMessage`, each stage at most once every 10 minutes.
`SessionStart -phase sweep`, `Stop`, `SubagentStop`, and `SessionEnd` record via `Persist` and stay
silent without stamping notification: Claude Code hides async `systemMessage` output from the user
interface, Antigravity's `Stop` contract carries no `systemMessage` field, and a subagent hook that
speaks can re-invoke its seat. An entry clears when its stage next works, and
one whose directory no longer exists is dropped once shown, so NO FILE means every stage last worked
wherever it can still run — the one reading that an absent record must never have is "nothing looked".
