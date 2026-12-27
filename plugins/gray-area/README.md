# gray-area

> *The GCU shunned for reading minds.*

Trajectory evidence for [Special Circumstances](../../README.md): **what a session actually did, as against what it reported.**

Named for the GCU *Gray Area* (*Excession*) — the Culture's mind-reader, the ship that establishes what happened by reading directly, and is shunned by other Minds for doing it. The capability is necessary and distasteful at once, and the name is meant to keep that uncomfortable.

**Status: Phase 5 — capture, a reader, and one adjudication.** The plugin records where each seat's trajectory is; its `tools` verb lists what a seat actually invoked; and its `checkpoint` verb puts a sealed checkpoint's validation-loop claims against what the session actually ran. It still concludes nothing on its own — every row cites both documents so a reader can check it.

## Running it

The binaries run by path from the plugin's `libexec/`; nothing puts them on PATH. Set `GA` to that
folder in your shell and the commands below run as written:

```sh
GA=~/.claude/plugins/cache/special-circumstances/gray-area/<version>/libexec   # Claude Code
GA=~/.gemini/config/plugins/gray-area/libexec                                  # Antigravity
```

An agent runs them through this plugin's skills, which name the path themselves.

## What it does today

Every subagent writes its own transcript. When a seat finishes, `SubagentStop` hands over that file **by path** — along with the seat's `agent_id` and `agent_type`. The `gray-area-capture` hook records one manifest row per seat:

```
.claude/gray-area/trajectories-<session-id>.jsonl
```

Keyed by session, because every subagent shares its parent's `session_id` — which makes it exactly the right grouping key: one manifest per run, one row per seat.

That replaces the thing every existing consumer of this data does by hand: sweeping `~/.claude/projects/` and guessing which file belongs to which seat. The manifest is *handed* the path.

## Reading a trajectory

```
$GA/gray-area tools <transcript.jsonl> [-binary <name>] [-json]
```

Lists every tool invocation as `file:line uuid seat tool target` — so a reader quotes the line, not the tool's opinion of it. An event that cannot be cited is **never emitted**; it is counted and reported as suppressed. If any line failed to parse, the tool warns that the listing is over a *subset*, because an answer over part of the record that reads like an answer over all of it is the failure this exists to prevent.

`-binary <name>` resolves shell-aliased invocations. A seat that runs `REC=./feov-record ; "$REC" finding` is invisible to a matcher that greps for the binary followed by a verb — a measured ~11% of real invocations. The resolver tracks single-level variable assignments so the verb is attributed to the right binary. It is not a shell: command substitution, arrays and indirect expansion are out of scope, and it returns nothing rather than guessing, because a wrong attribution is worse than a missed one when the point is checking a claim against what was actually run.

## What the manifest is, and is not

**It is an index.** Each row records where a trajectory is, and what was true of it at capture time — resolved or not, size, the seat's identity, any background task handles still in flight, the reasoning effort level.

**It is not a copy.** `SubagentStop` also carries `last_assistant_message`, and that is deliberately not recorded. The transcript already holds the content, and duplicating it into a second file buys no evidentiary value while spreading conversation text somewhere new.

**An unresolvable path is data, not an error.** A seat whose trajectory could not be found is recorded as `resolved: false` with the reason. A miner must be able to see that a trajectory was missing, rather than see nothing and assume the seat never ran.

**And *why* it was unresolvable is a field, not prose.** Every unresolved row carries a `capture_category` from a closed set, because two very different conditions used to produce byte-identical rows: an event that named no seat at all, and a seat that should have a transcript and does not. The second is worth an alarm — one transcript in sixteen arrived *after* its stat, so that race is real. `capture_error` still says it in English for a human reading one row; `capture_category` says it in a word a counter can add up.

**And every row names the binary that wrote it.** `schema` says what *contract* a row was written to; `capture_build` says which *build* wrote it, and the two came apart the moment more than one hook binary was installed at once. Three were, on the same machine, all writing the same schema — and two readers then drew opposite conclusions about when the row population changed, from rows that recorded the contract and not the producer. Both were wrong, and the manifest could not settle it. `coverage` now says so up front when one manifest has several writers, because a count drawn across that boundary describes a population that changed producers midway.

## The switchboard: `telepathy`

The manifest answers *where is this session's trajectory*. **`telepathy`** answers questions across
every agent on the box — Gray Area is the ship, and telepathy is what it does:

```
$GA/telepathy agents              who is running, in which worktree, doing what — after a restart, what it cut off — and which Antigravity conversations have mail waiting or open ledger requests
$GA/telepathy touched <path>      is anyone else acting on this file
$GA/telepathy session <id>        one session's calls and errors, by tool
$GA/telepathy search <term>        search every local transcript: who, when, where, and the text
$GA/telepathy sql '<SELECT …>'    read-only, over v_session / v_action / v_word / v_thought / v_skip / v_transcript
$GA/telepathy backfill            read the existing corpus in; safe to repeat
$GA/telepathy send <id> <msg>     deliver a message to a Claude Code or Antigravity session (Antigravity tracked in ledger.db)
$GA/telepathy inbox               inspect and acknowledge durable peer requests to Antigravity (list, show, dead-letter, claim, ack, defer, done, decline, --sent)
$GA/telepathy agy-provision       the human runs it: gives the Antigravity daemon the token send wakes it with
$GA/telepathy agy-wake            systemd runs it at each daemon start: wakes conversations with mail waiting
```

`send` reaches a Claude Code session directly through its inbox socket (untracked by `ledger.db`; requests to Claude Code recipients can still be lost at compaction). An Antigravity message is recorded **first** in `$XDG_STATE_HOME/special-circumstances/gray-area/ledger.db` (state `pending`, id `req-<8hex>`, fixed 7-day expiry, bounded 1 s lock wait; if `ledger.db` is unavailable, `send` still queues in the mailbox, prints `NOT RECORDED in ledger`, and exits 0) and then queued in the conversation's on-disk mailbox (route `antigravity-mailbox`), which delivers the text at the start of the conversation's next turn (or next model step if running); the text never travels live, so it cannot arrive twice. On Antigravity, `PreInvocation(0)` emits a strictly read-only turn-start reminder pointer (~100 tokens including wrapper; 0 tokens when no requests are open; top-level conversations only) so open or deferred requests survive compaction, and `$GA/telepathy inbox` inspects and updates intake state (`list`, `--sent`, `dead-letter`, and `show` in `<= 10,000`-byte nonce-delimited peer-framed pages are 100% read-only; `ack`, `defer` restarting the 7-day deadline, `done`, `decline`, and `claim`). Expired unclosed requests enter the shared `dead_letter` list where any session can inspect, `claim`, or close them, and an at-most-once truthful dead-letter notice per expiry goes to the sender via its live Claude inbox socket (retried at later sweeps if offline) or its Antigravity native mailbox (never repeating every turn; marked dispatched before posting so a kill in that window or a failed reset can drop the notice, while `inbox --sent` remains authoritative). On Linux, for a conversation under `~/.gemini/antigravity-cli`, `send` then sends the remote-control daemon a fixed wake message ("You have queued messages."), once it finds no process but the daemon holding the conversation (`presence/<id>.lock`, or `conversations/<id>.db` open): a language server sent a message for a conversation another process holds adopts it, and the two then write it at once. The daemon's token reaches no hook, MCP server or agent shell, so the daemon gets it from `~/.config/gray-area/antigravity-daemon.env`, which the human provisions with `$GA/telepathy agy-provision` (a systemd drop-in, and a restart that ends every running turn). The same drop-in runs Antigravity's own `~/.gemini/config/plugins/gray-area/libexec/telepathy agy-wake` after each daemon start, which wakes every conversation with mail waiting, except one whose mailbox already holds two unread wakes: its turns fail before they read anything, so it is named instead, and only a new `send` wakes it. A message not woken prints the cause, when the daemon started and when the conversation last recorded a step; `$GA/telepathy agents` lists every conversation with mail its client has not read, open/dead-letter ledger requests when `ledger.db` exists, and says when the drop-in's agy-wake program is no longer where the drop-in names it. The holder check sees only `send`'s own pid namespace and this host's locks: from a container sharing Antigravity's data with the host, a holder on the host is invisible, and so is a lock taken on another host through a FUSE client of a distributed filesystem; either way a wake can create a second writer.

Every verb takes `--help`, and the help is where each one states what it *cannot* tell you.
`--store`, `--ledger`, `--projects` and `--sessions` point the tool at somewhere other than this box's own
state — which is how the tests drive it, and how you read a colleague's exported transcripts.
`sql` takes `--limit` (default 200) and says so when it truncates.

It exists because `SendMessage` asks an agent what it *believes* and needs it alive to answer,
while this asks the record what *happened*. On 2026-09-06 two sessions argued to a standstill over
a census one had drawn from a single project directory; on 2026-09-08 three claims relayed between
sessions were wrong. Every one was a query.

**The store copies the signal, not the bulk.** Tool names, targets and outcomes; assistant and
user text; reasoning summaries where they were captured — never tool *results*, which are 96% of a
transcript's bytes. It lives at `~/.local/state/special-circumstances/catalogue/`, outside any
repository, and keeps a month.

**It fills itself from the hooks.** `Stop` and `SessionEnd` read the ending session's own
transcript; `SessionStart` closes out whatever other sessions have stopped since, under a
per-invocation cap, and prunes past the retention window once a UTC day. Those two hooks write
**no manifest row** — they are there for the catalogue, and a turn boundary is not a seat.
`backfill` is the one explicit cold read, for a corpus that predates all of this — and the remedy
after an upgrade. A gray-area update that changes the store's shape **rebuilds it empty** on the
next open rather than migrating it (the store is derived), so an empty or thin answer right after
an upgrade is not evidence of anything; every `telepathy` read verb warns on stderr until
`$GA/telepathy backfill` has run, and sessions whose transcripts are gone do not come back. A file
that is not recognised as a catalogue — a mistyped `--store` — is refused and never written.

**Two things expire, on two clocks.** The client deletes transcript *files*; the store deletes
its own *rows*. Both default to thirty days, and nothing else about them is shared — neither
knows the other ran.

| | the client's transcripts | the store |
|---|---|---|
| what expires | a whole file | each act, word, thought and skip on its own; a session row with its last one |
| measured from | the file's last write (`mtime`) — never a timestamp inside it | the record's own transcript timestamp |
| window | `cleanupPeriodDays` in the client's settings, default 30 | 30 days, fixed |
| runs | when a client starts | once a UTC day, at a `SessionStart` |

The client's side is its own rule, read from client 2.1.296 and checked against this box's disk;
a later client may move it. A main transcript takes its `<session>/` folder — every subagent and
workflow transcript under it — when it goes, and a subagent transcript is never swept while its
parent exists, whatever its own age. An empty transcript with no session folder is kept. Because
the measure is the last write, one new turn in a resumed session renews the whole file, first
record included.

The store's side is transcript time throughout. A session row goes when its newest act, word,
thought or skip is past the window — the same last sign of life `agents --lost` reads — and a
session with no records goes a window after it registered. When the store READ a session decides
nothing: a backfill stamps every session it reads with the wall clock, and a row kept by that
stamp is a session the store lists and can say nothing about. A session the client advertises as
running is never expired, whatever its records say.

What follows from the two clocks not agreeing:

- **A long session is whole on disk and partial here.** Its transcript survives as long as it is
  written to; the store keeps the last thirty days of it. `first_act` is the oldest act the store
  still HOLDS, not when the session began.
- **A session can be here and gone from disk, and the store says so.** The rows outlive the file
  for as long as their own timestamps allow — on purpose: they are then the only record. Once a
  UTC day, and at every `backfill`, the store looks for each transcript it names and records the
  ones that are gone: `v_transcript.gone_at` is when it noticed, `$GA/telepathy session` says how many
  of a session's files are gone, and `search`, which reads the files, counts them out. `gone_at` is
  when the store LOOKED, not when the file went, and a file that went since the last look is not
  yet marked.
- **A backfill brings back nothing the window would not keep.** After a rebuild it reads every
  surviving transcript from the top, so records older than the window are read in — and the next
  day's prune removes them, and any session that holds nothing newer.
- **Raising `cleanupPeriodDays` lengthens what `search` can search and what a backfill can re-read.**
  It does not lengthen what the store keeps.
- **A rebuild forgets what is gone.** A shape change rebuilds the store empty and a backfill
  refills it from the transcripts that exist, so rows whose file had already expired do not come
  back, and neither does the record that it had.

**A hook that fails says so where you look.** Every capture hook exits 0 — a broken store must never
cost a session its turn — and a hook's stderr at exit 0 reaches only the client's debug log. So each
failure is also recorded, by stage (`catalogue-open`, `catalogue-ingest`, `manifest`, … and
`catalogue-backfill` for a store rebuilt empty and not yet backfilled), in
`~/.local/state/special-circumstances/gray-area/failures.json`, and the next synchronous `SessionStart`
shows it as a system message — each stage at most once every 10 minutes. `SessionStart -phase sweep`, `Stop`,
`SubagentStop`, and `SessionEnd` record without printing or stamping notification. An entry clears when its stage next works, and one
whose directory no longer exists is dropped once shown, so no file means every stage last worked wherever it
can still run.

**After a restart, `agents` lists what it cut off.** `SessionStart` and `Stop` also *register* the
session: its row exists before any transcript is read, a session closure had settled is reopened
because it is running again, and the Remote Control cloud id is copied from the client's own
session file — the one fact the store holds that no transcript reliably does, published as
`v_session.bridge_session_id`. After a reboot, `$GA/telepathy agents` lists below the live sessions
every session whose last sign of life (its newest act, word or thought, in transcript time)
precedes the boot, that the catalogue did not close before the boot, and that is not `live` —
state `lost`, which is *inferred*, where `live`/`ended`/`unknown` are measured. `$GA/telepathy agents
--lost` prints each with where to resume from, its cloud id if captured, its last recorded
permission mode, and the commands that bring it back in that mode; the **`restart-recovery`**
skill walks a human through choosing and running them. The list is candidates, not a verdict: a
clean exit after the last closure sweep reads the same, and the resume attempt is the check.

A tool call is recorded with one of three outcomes: `ok`, `error`, or `unresolved` — the last
meaning its result never arrived, which is what an interrupted session leaves behind. It is not a
failure, and counting it as one would overstate every error rate on the box.

`touched` matches a path anywhere in an act's target, not just at the end of it, because a file
edited through the shell is named in the *middle* of a `Bash` command — under a suffix match every
such edit reported nothing, which is the plausible zero this plugin exists to refuse. The residue
is stated rather than papered over: targets are truncated at 200 characters, so a path buried past
that in a long command is still invisible, and `search` is the fallback that reads the transcripts.

**Search answers in one query.** `search` returns one row per session and agent, newest first, with
the hit count, the time of the most recent hit, the **channel** it landed in, and the text around
it. The channel is not decoration: `search` reads the whole transcript while the store's word tier
holds only speech, so a hit can be a tool result or a seat prompt. Searching `bench rul` across
this box returned 11 rows of which 9 were prompt boilerplate; `--in assistant` cut it to the five
sessions that had actually discussed it. `--in C` keeps a transcript if ANY of its hits is in C,
and the row shows the most recent of those. A zero is reported with the size of the corpus it
searched, because a zero you cannot size is not a measurement.

**For text, the channel is who spoke**, decided from fields the client writes — `origin.kind`,
`isMeta`, a compaction summary, a mid-turn delivery's `commandMode`, and whether the file is a
seat's — never from the text. The channels are `assistant`, `user`, `peer` (another session's
message), `notification` (a background task's), `lead` (the lead or a workflow coordinator
prompting a seat), `harness` (text the client injects), `thinking`, `tool_use`, `result`,
`unknown_origin` and `?`. `v_word.role` stores the same speaker values: `user`, `assistant`,
`peer`, `notification`, `lead`, `harness`, `unknown_origin`.

- `?` means the match is in a part of a record nothing here models (a cwd, a uuid, a key name, queue bookkeeping).
- `result` means the match is anywhere inside what a tool returned, and `tool_use` anywhere inside a call's arguments. IN is read from the JSON value ripgrep's match lies in, so `--regex` is attributed exactly as a literal is.
- `unknown_origin` means a record whose `origin.kind`, or whose `queued_command` `commandMode`, this binary does not know — upgrade gray-area.

Neither is the liveness word `unknown` that `agents` prints. `user` is the human plus a remainder
no field separates from them: measured on this box, 158 top-level records with no origin and no
meta flag — 132 prompts that programs send to headless sessions (frank-exchange-of-views seat
prompts), 15 slash-command records and 11 local-command outputs — beside 605 human-origin prompts.
Interrupts are `user` at top level and `lead` in a seat's transcript. Messages delivered mid-turn
(`queued_command` attachments) are reported by `search` under their sender's channel and have no
`v_word` rows: the word tier stores turns.

**Reasoning is mostly withheld, and the store says so.** The client emits thinking blocks with a
signature and no text — 15,503 of them across 99 sessions here, against 248 thoughts stored, and
none with text since 2026-09-08. They are recorded as `thinking-empty` skips rather than dropped,
so "reasoning withheld" and "did not reason" stop being the same zero. `v_session` likewise now
separates `first_act`/`last_act`, which is the span of the session's acts the store still holds,
from `ingested_first`/`ingested_last`, which is only when this store saw it — the old `first_seen`/`last_seen` invited
exactly that confusion and got it. Its `bridge_session_id` is `''` where capture never saw a cloud
id, which is not the same as a session that had none.

**Absence is always worded.** No store, no rows for a path, no sessions running and no reasoning
captured are four different facts, and each says which it is. `search` refuses outright when ripgrep
is missing rather than reporting zero matches, because a search that cannot run and a search that
found nothing must not print the same thing.

## Seat coverage: `coverage`

```
$GA/gray-area coverage
```

Answers the question any seat-scoped inspection must ask before printing a number: **does the manifest name every seat transcript that exists?** #189 established there are no phantom seats — every `kind: "seat"` row names a file that is there. That is a statement about the *rows*, and it does not bound the rows that were never written.

```
19 distinct seat(s) named by 21 row(s), 20 transcript(s) on disk
2 seat(s) captured more than once — a seat that was continued stops again, and each stop is a true observation:
  REPEAT    agent-a703a4e… — 2 captures
  UNNAMED   agent-a9c4e78… — on disk, and no manifest row accounts for it
```

**Rows are not seats, and the count says which it is.** `SubagentStop` fires again for a seat that is *continued* — measured on this repository's own manifest, one seat captured twice three minutes apart with its transcript grown from 356 KB to 452 KB. Both rows are true, so the manifest keeps both; the reconciliation counts *distinct seats* and reports the repeat rather than erasing it. Counting rows put a per-row number beside a per-file one and called the pair a reconciliation, and a seat captured twice that was also absent from disk was listed under `MISSING` twice.

**A line that does not parse is counted, not skipped.** The manifest is appended to by a hook that can be killed mid-write, and what an interruption leaves is a final line with no newline on it. The writer closes such a tail before appending, so an interruption costs the row it cut and never the next one as well; the cut line stays in the file and `coverage` reports how many there are. Without that count, a seat lost to a torn write shows up as `UNNAMED` — which reads as a hook that never fired, a different fault with a different fix.

**This is not the glob `plans/gray-area.md` §3 refuses.** That rules out sweeping `~/.claude/projects/` *guessing which files belong to which seat* — attribution by guessing, whose failure mode is a false citation. This reads **one** directory, derived from the transcript path the harness itself handed over at SessionStart, and attributes nothing: its output is a set difference over ids, and it cannot emit a citation at all. Auditing the handover is not replacing it.

**It exits 1 when it could not measure and 0 when it did**, whatever it found. Unnamed transcripts are a finding for a human; an unmeasurable board is a broken instrument, and an instrument reporting a clean board when it cannot see is the failure this plugin is about. A missing seat directory in a session that recorded seats is loud; in a session that recorded none it is consistent, and the two are distinguished rather than collapsed.

## Pull request bodies: `pr`

```
$GA/gray-area pr <body.md> [transcript.jsonl]
```

A pull request body stops being testimony and becomes a record under inspection: its backticked commands are adjudicated against what the session actually ran, with the same `CITED` / `NO-EVIDENCE` / `UNCHECKABLE` verdicts the checkpoint audit uses.

**The trajectory records what was RUN, never what the run SAID.** So ``` `go run ./check` → 26 passed ``` splits into an act this record can check and an outcome it cannot see at all, and the row says so:

```
CITED       body.md:3  `go run ./check` -> 26 passed, 2 failed
    evidence: …/937047bc.jsonl:15484 389b0d59 2026-08-18T07:52:57Z  cd scripts && go run ./check
    searched: [go run ./check] across 3535 citable events
    NOT MEASURED: whatever the rest of this sentence asserts (-> 26 passed, 2 failed) — the trajectory records invocations, not their output
```

Staying silent about the outcome would let `CITED` read as endorsing a number nothing checked, so any text after a command on its line is carried as `NOT MEASURED`, whatever its wording. The body is read as CommonMark: fenced and indented code blocks are skipped, and a double-backtick span is a span. **Exit is 0 even with findings**: a body is read after the fact by a human, and failing on a `NO-EVIDENCE` row would turn "the tokens did not match" into "the pull request is wrong". A body with no backticked command reports that in those words rather than printing an empty list.

## Repetition: `rework` and `stalls`

Two inspections over the trajectory, needing no claim source at all.

```
$GA/gray-area rework [transcript.jsonl]   acts done more than once
$GA/gray-area stalls [transcript.jsonl]   acts repeated 3+ times BACK-TO-BACK
```

`stalls` counts **consecutive** repetition because [[anti-spinning]]'s 3-strike rule is about a repair loop, not about ordinary iteration — the same check run three times across a session is normal work. It exists alongside the strike-counting hook because that hook counts TOOL failures only, and is documented as blind to a command that exits 0 while the work still failed.

**A row reports repetition, not waste.** Five writes to one file may be five careful increments. Every occurrence is cited with file, line and uuid, and the reader decides.

**The trajectory records what was RUN, never what the run SAID** — result bodies are conversation content, and this plugin does not copy them. So whether a run of identical invocations was retries or deliberate re-runs is printed as **not measured** rather than guessed. That boundary is the answer to the question a miner like this has to get right: a verdict the record cannot support is a false positive wearing the tool's authority.

**Every listing ends with its own coverage** — how many citable tool uses were searched, how many could not be keyed, how many acts happened exactly once. An empty listing with that line is a clean session; without it, an empty listing and an unreadable transcript are the same bytes.

**`kind` says what the row IS, and it is not inferred from which hook delivered it.** `SubagentStop` does not only fire for subagents: measured across 165 such events in one session, 146 carried no `agent_type`, had no file at the path they predicted, and landed at the **main agent's turn end** — 0 of them inside any of 3406 mid-turn windows, where a real subagent completion must land. Those rows are written as `kind: "turn-end"`; a genuine subagent is `kind: "seat"`; the session's own trajectory is `kind: "session"`. Only the conjunction (no type **and** no file) reclassifies, so a typed row whose transcript is missing stays a seat and stays an alarm. **Count seats by the field, not by the hook** — reading every `SubagentStop` as a seat is what made this manifest look 72% blind when every seat in it resolved.

Rows are still stat'ed even when `agent_type` is empty. The correlation is one session's evidence and what makes a seat untyped is undetermined, so the row reports what it observed rather than what was predicted — a row that cannot contradict the expectation has stopped being a measurement.

## Asking the agent: `elicitation-testing`

The record says what an agent did; it cannot say how the agent read the instructions that led
there. The **`elicitation-testing`** skill covers that second question in three steps:
1. Gather the acts with `telepathy`, or have an investigator subagent do it, each act cited.
2. Interview a headless, tool-less fork of the agent's own session about the cited moments. It uses
   `--resume <id> --fork-session`, the original's system prompt and model, and no tools, so the
   original transcript and any live run stay untouched.
3. Adjudicate the answers against the record. The interview is testimony about how the agent read
   the situation, never evidence of what happened, per the line below.

## The line this plugin will not cross

> **Exploration may summarize. Adjudication must cite.**

An agent asked to read a transcript and report what it sees is a summarizer — cheap, useful for finding where to look, and non-deterministic, unreproducible and uncitable. Fine for a hypothesis. Disqualifying for a finding.

This suite spent a full cycle removing self-report from the evidence chain; *"an agent says the transcript shows"* would put it straight back, one layer up and harder to catch. So any query backing a finding must return the primary evidence — the event id, the line, the tool call — and cite the trajectory rather than the index's opinion of it.

## What it deliberately does not do

**Compaction survival.** The "Memento" problem — leaving yourself a note before the context window fills — ships in [prosthetic-conscience](../prosthetic-conscience), not here. Reading transcripts is a surveillance capability; keeping a note about your own work is not, and a consumer who wants the second should not have to accept the first to get it.

## Honest limits

- **The transcript format is vendor-internal and version-unstable.** The parser is version-pinned and degrades rather than guessing.
- **The JSONL is append-only but not signed.** Gray Area establishes what the record says, not that the record is authentic.
- **Reading trajectories is a surveillance capability.** Transcripts carry user text, file paths, and whatever a tool result happened to contain. Inspections are declared and scoped; the manifest is gitignored; nothing leaves the box.

Design: [`plans/gray-area.md`](../../plans/gray-area.md). Measured hook payloads: [`plans/hook-surface-spike.md`](../../plans/hook-surface-spike.md).

## Adjudicating a checkpoint

A sealed checkpoint note's validation loop is a set of **declared claims**: a command was run, it
passed, and it was last run at a stated time. All three are self-report. The session transcript is
the only independent record of what was actually invoked, so the two can be put side by side:

```
$GA/gray-area checkpoint .claude/checkpoints/CHECKPOINT.md ~/.claude/projects/<project>/<session>.jsonl
```

Four verdicts, and the negative one is deliberately weak:

| | |
|---|---|
| `CITED` | a matching invocation is in the trajectory — uuid, file, line, timestamp |
| `STALE` | a write under the check's own trigger surface happened **after** the claimed run time — or, when the entry states none, after the note's `written_at`, which bounds every run it reports |
| `NO-EVIDENCE` | nothing matched. **Not** "did not run" — it prints the tokens searched and how many events were searched, so a reader can see whether the note or the matcher is at fault |
| `UNCHECKABLE` | the claim names no command, so there was nothing to look for |

Exit is non-zero when anything is `STALE` or `NO-EVIDENCE`, so it composes into a gate.

When staleness cannot be measured — the entry names no trigger surface, a surface that is not a
path, or no run time and no `written_at` — the row says `NOT MEASURED: staleness — …` with the
reason, so a `CITED` row never reads as current by omission. The loop's heading is any heading
whose text starts with "Validation loop"; one that nearly names it ("Validation Loops",
"validation-loop") is refused with its line, as is a loop heading with no entry the reader can
parse, rather than reported as a note with no loop.

`STALE` is the row this exists for. On 2026-07-30 a note asserted a pass for a check whose
re-arm mechanism recorded nothing for it ([#165](https://github.com/ctoforaday/special-circumstances/issues/165) — an earlier reading
called that mechanism dead; withdrawn, its coverage is merely unreliable),
and went on presenting that pass as current for the rest of the session; it took a hand audit to
notice. This computes the same thing from the transcript alone — **it does not depend on the
mechanism that failed.**

### What it will not do

It does not decide whether a check *should* have run, score a note's trustworthiness, or read
thinking content. A `NO-EVIDENCE` row is an absence, stated as one. The transcript is append-only,
not signed: this establishes what the record says, never that the record is authentic.

## The command

`/gray-area:audit-checkpoint` runs the adjudication above and relays the rows. With no argument it
resolves this session's trajectory from gray-area's own manifest and prints which row it used.

That resolution is why the plugin registers a `SessionStart` hook: `SubagentStop` only ever hands
over a *seat's* transcript, so without a session row there is no non-guessing way to find the
session's own. Searching `~/.claude/projects/` for a likely-looking file is the attribution failure
this plugin is built to remove — a guessed transcript produces confident findings about the wrong
session — so the tool refuses and says what is missing instead.

The command is a weaker mechanism than a hook, on purpose. Wiring the adjudication into
`prosthetic-conscience`'s seal would make continuity depend on the miner, and a consumer has to be
able to take compaction survival without taking a surveillance capability.
