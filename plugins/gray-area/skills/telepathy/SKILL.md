---
name: telepathy
description: Before asking a peer agent what happened, or assuming nobody else is working on a file, query the host-wide trajectory catalogue — it answers from what agents DID rather than from what they remember.
disable-slash-command: true
user-invocable: false
---

# telepathy

`SendMessage` asks an agent what it **believes**, and needs it alive and willing. The catalogue
asks the record what **happened**.

- BEFORE messaging a peer to ask what it did, what it found, or whether something is done, YOU
  MUST query the catalogue first. A peer's answer is a self-report composed from a context window
  that may have been compacted; the catalogue is the acts themselves.
- BEFORE editing a file you did not create, YOU MUST run the `touched <path>` verb. Two agents
  editing one file is the cheapest coordination failure to prevent and the most expensive to
  discover at merge.
- BEFORE relaying a claim you did not verify — "the peer says X merged", "that was fixed in #N" —
  YOU MUST check it. A relayed claim is refutable from the record in one query.
- AFTER reading a zero from any verb, YOU MUST read WHICH zero it is. Every absence here is
  worded: *no store* names the path, *no rows for a path* is a statement about the catalogue and
  not the file, *no sessions advertised* means nothing is running. They are different facts and
  the tool says which.

## The verbs

No `telepathy` is on PATH, on either harness: every command runs it by its path, with the root
chosen in the same command —

```sh
R="${CLAUDE_PLUGIN_ROOT}"; [ -n "$R" ] || R="$HOME/.gemini/config/plugins/gray-area"; "$R/libexec/telepathy" agents
```

A shell variable does not outlive its command, so every command below needs that `R=`
assignment in front of it; the lines below leave it out.

```
"$R/libexec/telepathy" agents                 who is running, in which worktree, doing what — after a restart, what it cut off — and which Antigravity conversations have mail waiting or open ledger requests
"$R/libexec/telepathy" agents --lost          after a restart: each session it cut off, with the commands that bring it back
"$R/libexec/telepathy" session <id>           one session's shape: calls and errors by tool (short id is enough)
"$R/libexec/telepathy" touched <path>         who read, edited, or executed commands on a path, and when
"$R/libexec/telepathy" search <term>          who worked on a PR, branch, issue, or term (ripgrep across transcripts)
"$R/libexec/telepathy" sql '<SELECT …>'       anything else
"$R/libexec/telepathy" backfill               read the existing corpus into the store (explicit, safe to repeat)
"$R/libexec/telepathy" send <id> <message>    deliver a message to a Claude Code or Antigravity session ("-" reads stdin)
"$R/libexec/telepathy" inbox                  list open durable peer requests in ledger.db (--sent for outgoing; subcommands: list, show, dead-letter, claim, ack, defer, done, decline)
"$R/libexec/telepathy" agy-provision          the human runs it: gives the Antigravity daemon the token send wakes it with
"$R/libexec/telepathy" agy-wake               systemd runs it at each daemon start: wakes conversations with mail waiting
```

`send` is the verb that crosses harnesses; `inbox` inspects and updates durable Antigravity requests
in `ledger.db`.

- BEFORE messaging another Claude Code session from a Claude Code session, YOU MUST use
  `SendMessage`, which carries a reply address and the sender's identity. `send` is for when either
  side is Antigravity.
- AFTER a `send`, YOU MUST read the route and the line under it. `claude-socket` means it reached
  the session's inbox, where a session that bypasses permission prompts holds it for its human;
  requests to Claude Code recipients are NOT tracked in `ledger.db` and can still be lost at
  compaction. `antigravity-mailbox` means recorded FIRST in `ledger.db` (`req-<8hex>`, fixed 7d
  expiry) and QUEUED in the conversation's mailbox, always, for every Antigravity message: the
  conversation reads the mailbox body at the start of its next turn (or next model step if running),
  and `PreInvocation(0)` emits a bounded turn-start reminder pointer across compactions for
  top-level conversations (not subagents or `run_workflow` children) until closed. If `ledger.db`
  cannot be opened or written (locked >1s, newer schema, corrupt, or unwritable), `send` still
  queues the message in the mailbox, prints `NOT RECORDED in ledger` with the cause, and exits 0.
  `woken` under it means the daemon was sent a wake that starts that turn now; `not woken` gives
  the cause, when the daemon started and when the conversation last recorded a step, so do not wait
  on a reply. Delivery is not acting: for Antigravity recipients, check intake state with
  `inbox --sent` (a send whose mailbox write may or may not have completed — interrupted before
  mailbox confirmation or `MarkQueued` failed — shows as `unconfirmed`).
- AFTER receiving a tracked peer request (`[telepathy:req-<8hex>]`) in an Antigravity conversation,
  YOU MUST record intake explicitly with `inbox ack <id>`, `inbox defer <id> --note "..."` (restarts
  the 7-day expiry deadline from now so it survives compaction), `inbox done <id>`, or
  `inbox decline <id>`. `inbox list`, `inbox --sent`, `inbox dead-letter`, and `inbox show <id>`
  (<= 10,000 bytes per nonce-delimited page, peer-framed) are strictly read-only and never change
  state. Closed items cannot be flipped. Unclosed requests past expiry move to the shared
  `dead_letter` list, and an at-most-once truthful dead-letter notice per expiry goes to the sender
  (over its live Claude inbox socket, retried at later sweeps if offline, or via its Antigravity
  native mailbox — never repeating every turn; marked dispatched before posting so a kill in that
  window or a failed reset after transport failure can drop the notice, while `inbox --sent` always
  remains authoritative) where any session can inspect (`inbox dead-letter`), take
  ownership (`inbox claim <id>`), or close them (`inbox done|decline <id>`). Note: messages sent
  from an older binary without ledger support still arrive in the mailbox and wake normally, but
  are untracked in `ledger.db`.
- BEFORE waiting on a queued message, YOU MUST check the `agents` verb's "waiting for Antigravity"
  and "open in ledger" sections: mailbox mail stays listed until the client reads it, and ledger
  requests stay listed until closed or expired. An `agy-wake is OFF` line below it means no daemon
  start wakes anyone: the daemon's drop-in runs a program that is not there, or is not executable.
  Tell the human the remedy the line names. `agy-wake not measured` means it could not look, which
  is not a box that wakes.
- A wake needs Linux, a conversation under `~/.gemini/antigravity-cli`, the daemon's token file
  (`~/.config/gray-area/antigravity-daemon.env`; none is read under another `$XDG_CONFIG_HOME`), a running daemon, its HTTP port, and no
  process but the daemon holding the conversation (`presence/<id>.lock`, or `conversations/<id>.db`
  open): a language server sent a message for a conversation another process holds adopts it, and
  the two then write it at once. A conversation held elsewhere gets no wake; its holder's next turn
  reads the mailbox. The holder check sees only `send`'s own pid namespace and this host's locks:
  from a container that shares Antigravity's data with the host, a holder on the host is invisible,
  and so is a lock taken on another host through a FUSE client of a distributed filesystem; either
  way a wake can create a second writer.
- BEFORE running the `agy-provision` verb, or acting on a `no daemon token file` cause, YOU MUST
  have the human's agreement: the verb writes files outside the repository and rotates the token,
  and the restart it prints ends every turn running on the daemon and wakes every daemon
  conversation with mail waiting. Otherwise tell the human the cause and leave it there.

`search` answers in one query: one row per session and agent, **newest first**, with the hit count,
the time of the most recent hit, the channel it landed in, and the text around it. `--in C` keeps
a transcript if ANY of its hits is in channel C, showing the most recent of those — `--in assistant`
is what agents *said*, `--in user` what the human said; `--paths` adds the transcript path for
citation.

- AFTER a `search`, YOU MUST read the **IN** column before quoting anything. `search` searches the
  whole transcript, so a hit may be a tool result, a file path, or prompt boilerplate, and those
  can crowd out the rows you want. For text, IN is who spoke, read from the record's
  fields and never its text: `user` (the human), `peer` (another session's message),
  `notification` (a background task's), `lead` (the lead or a workflow coordinator prompting a
  seat), `harness` (text the client injects), `assistant`. Quoting a `peer` or `result` row back to
  a session as the human's words is the mistake this column exists to prevent.
  - `result` means the match is anywhere inside what a tool returned; `tool_use` anywhere inside a call's arguments.
  - `?` means the match is in a part of a record nothing here models (a cwd, a uuid, a key name, queue bookkeeping).
  - `unknown_origin` means a record whose `origin.kind`, or whose `queued_command` `commandMode`, this binary does not know — upgrade gray-area.

  Neither is the liveness word `unknown` that `agents` prints.
- BEFORE reading `user` as the human, YOU MUST remember its remainder: no field separates the
  human from prompts that programs send to headless sessions (frank-exchange-of-views seat
  prompts), slash-command records and local-command output, so `user` holds those too — in `search`
  and in `v_word.role`, which stores the same speaker values (`user`, `assistant`, `peer`,
  `notification`, `lead`, `harness`, `unknown_origin`). Interrupts are `user` at top level and
  `lead` in a seat's transcript. Mid-turn deliveries (`queued_command`) appear in `search` and have
  no `v_word` rows.
- `search` takes a **literal** by default; pass `--regex` for a pattern. IN is read from where ripgrep
  matched, so IN, SNIPPET and `--in` mean the same for a pattern as for a literal. Use it for word boundaries —
  searching `roving` rather than `\broving\b` returns every occurrence of "p*roving*".
  A substring match is the default failure mode of every search here,
  including `touched` and `sql`'s `LIKE`.

Every verb takes `--help`, and each one's help states what that verb cannot tell you. `sql` takes
`--limit` (default 200) and prints a line when it truncates, so a capped result is never mistaken
for a complete one.

`sql` is read-only and the views are the published contract: **`v_session`, `v_action`, `v_word`,
`v_thought`, `v_skip`, `v_transcript`**. Write your own query rather than asking for a verb — the questions worth
asking are not knowable in advance, which is why the surface is SQL and not a menu. `sql --help`
prints the columns of each view, generated from the schema rather than retyped beside it.

```sh
# which agents failed most, across the whole box
"$R/libexec/telepathy" sql "SELECT session_id, count(*) n FROM v_action WHERE outcome='error' GROUP BY 1 ORDER BY 2 DESC"

# what did that agent actually do in the last hour
"$R/libexec/telepathy" sql "SELECT tool, target FROM v_action WHERE session_id LIKE '5627%' AND ts > strftime('%s','now','-1 hour')"
```

## What it cannot tell you

- **Claude session app titles are not in the record; Antigravity titles are display-only.**
  For Claude Code sessions, the name the app shows is held by the cloud and never written to the
  transcript, so `search <title>` cannot return the titled session — only sessions that printed a
  session list, or wrote the name down. For Antigravity conversations, `agents`, `session`, and
  `send` read the current title from `~/.gemini/antigravity-cli/annotations/<id>.pbtxt` at display
  time and print it beside the id (display only: ids remain the sole address). BEFORE acting on a
  session the human names, YOU MUST find it by something that was SAID in it, and YOU MUST NOT take a
  name→id mapping from another session's `assistant` row: that is its claim, and a reattach to the
  wrong id connects cleanly and says nothing.
- **`unknown` liveness is not `ended`.** Liveness is exact on Linux only, and a session from
  another pid namespace is not ours to judge. YOU MUST NOT read `unknown` as "gone".
- **`lost` is inferred, not measured.** `agents` lists, below the advertised sessions, each session
  whose last sign of life precedes the boot and that nothing shows ending — candidates, among which
  a clean exit after the last closure sweep reads the same. `--lost` prints each with its recovery
  commands. BEFORE resuming any of them, YOU MUST follow the `restart-recovery` skill: it lets a
  running Remote Control server bring its own sessions back first, and resumes only what the human
  chooses.
- **A session's final turn may be missing** when its transcript lagged the last hook and no
  closure pass read it. Known residue, deliberately not engineered around.
- **Reasoning is mostly WITHHELD, and `v_skip` is where that fact lives.** The client emits
  thinking blocks carrying a signature and no text, and they outnumber the thoughts actually
  stored by orders of magnitude. Those blocks are recorded as `thinking-empty` skips rather than
  dropped, so the two states are distinguishable. YOU MUST check `v_skip` before reading
  an empty `v_thought` as evidence an agent did not reason — for most sessions on this box it is
  evidence of nothing but the client's settings.
- **A session that predates capture contributes nothing** until `backfill` has read it. Absence of
  rows is not absence of work.
- **The store keeps a month, by each record's own time, and the client expires transcript FILES on
  a clock of its own** (`cleanupPeriodDays`, measured from a file's last write). A session older
  than a month reads from its oldest KEPT act, not its first. A session can be in the store and
  gone from disk: `v_transcript.gone_at` records when the store noticed, `session` says how many
  of a session's files are gone, and `search` cannot search them. The store looks once a UTC day and
  at every `backfill`, so BEFORE reading a NULL `gone_at` as "the transcript is there", YOU MUST
  check the path — a file that went since the last look is not yet marked.
- **An upgrade can rebuild the store EMPTY.** When a gray-area update changes the store's shape,
  the next open rebuilds it rather than migrating it, and it holds only what the hooks have read
  since. Every read verb then prints `telepathy: the store was rebuilt at … and has not been
  backfilled since` on stderr. AFTER seeing that warning, YOU MUST NOT read an empty or thin result
  as evidence — run the `backfill` verb (it clears the warning) and ask again. A backfill re-reads
  only the transcripts still on disk, so a session the client has already cleaned up stays absent.
  A rebuild also drops every closure marker and every captured cloud id: until the next boot,
  `agents --lost` can list sessions that ended cleanly, and a session's reattach command returns
  only once a hook has recorded its cloud id again.
- **`touched` sees a path only where the record NAMES it.** For `Read`/`Edit`/`Write` that is the
  `file_path`, and the answer is exact. For `Bash` it is the command string, truncated at 200
  characters — so an edit made by a long shell command, or a heredoc that names the file past that
  point, does not appear. AFTER a `touched` that returns nothing on a file you expect contention
  on, YOU MUST fall back to the `search <basename>` verb, which reads the transcripts themselves.
- **`unresolved` is not `error`.** A tool call whose result never arrived — an interrupted session
  — is recorded as `unresolved`. YOU MUST NOT fold it into a failure count; doing so overstates
  every error rate on the box, and the sessions it overstates are exactly the ones that were cut
  short rather than the ones that went wrong.

- AFTER the catalogue has told you WHAT an agent did, and the open question is WHY — a rule it read and
  did not apply, a command it ran twice — YOU SHOULD interview a tool-less fork of its session with the
  [[elicitation-testing]] skill. The catalogue supplies the cited acts that the interview asks about.

## Cross-harness session identification and peer messaging

Both Anthropic Claude Code and Google Antigravity run on this host in Remote Control (`rc`) mode.
When coordinating across harnesses:

### 1. Identifying the peer session

Do NOT jump to raw SQL. Reach for the dedicated fast verbs first:

- **By PR, branch, or issue**:
  ```bash
  "$R/libexec/telepathy" search "1024"                      # PR or issue number across all transcripts
  "$R/libexec/telepathy" search "fix/branch-name"           # branch name
  "$R/libexec/telepathy" search "telepathy" --in assistant  # filter to what agents said
  ```
  `search` runs ripgrep across raw JSON transcripts in ~50ms, matching user prompts, tool arguments (e.g. `gh pr checkout`, `git checkout -b`), and assistant speech, returning session ID, agent, timestamp, channel, and snippet.

- **By file or path**:
  ```bash
  "$R/libexec/telepathy" touched path/to/file.go          # who read, edited, or ran commands on this path
  "$R/libexec/telepathy" search file.go                   # fallback if touched missed a shell-truncated act
  ```

- **By live harness state**:
  ```bash
  "$R/libexec/telepathy" agents                           # live sessions, worktrees, recent tool acts, and Antigravity mail still waiting
  ```
  - **Claude RC sessions**: `cwd` is under `.claude/worktrees/bridge-cse_*` and `bridge_session_id` is set. Each live Claude session file under `~/.claude/sessions/<pid>.json` defines its active Unix domain socket under `messagingSocketPath`.
  - **Antigravity sessions**: `project_dir` is under `~/.gemini/antigravity-cli/brain/<conv_id>`. (Note: the installed plugin cache holds released binaries, so cross-harness indexing requires the dual-engine trajectory build).

- **Only for custom aggregations across published views**:
  ```bash
  "$R/libexec/telepathy" sql "SELECT session_id, cwd FROM v_session WHERE closed_at IS NULL;"
  ```
  *(Never query raw internal tables like `session`; use the published `v_*` views.)*

### 2. Messaging a peer session

Use the `send <session-id> <message>` verb in both directions (from Claude Code to Claude Code,
keep using `SendMessage`). It finds the session by id or prefix, picks the route — a Claude Code
session's inbox socket (untracked by `ledger.db`), or an Antigravity conversation's durable ledger
record (`ledger.db`, `req-<8hex>`) plus native mailbox and optional daemon wake — prefixes your own
session id so the recipient can reply, and prints which route carried it. On Antigravity, use
`inbox` (`list`, `show`, `ack`, `defer`, `done`, `decline`, `dead-letter`, `claim`, `--sent`) to
inspect and track intake across compactions (see `## The verbs` above for what each promises).

### 3. Model & project hygiene rules
- **Cheapest model only**: when you start an `agy` or `claude` process for any other reason, specify `--model gemini-4-hydrogen-low` for `agy` (prevents quota exhaustion on pro models) and `--model haiku` for `claude`.
- **Zero project-list pollution**: Never pass `--new-project` or `--remote-agent` in `agy`, and never pass `--cloud` in `claude`.

## The rule this exists to serve

Exploration may summarize; **adjudication must cite**. The catalogue is a citing surface: every
row names the session, the agent and the act it came from. Use it to find leads and to settle
questions of fact about what ran — and where a claim needs evidence, cite the act, not the
summary of it.
