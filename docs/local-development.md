# Local development — running the engine against a checkout

The gates tell you a change compiles and that its goldens moved. They do not tell you the research
engine still runs. For that the plugins have to be **installed** — content copied into a plugin
root, hook binaries built there, seats dispatched as real subagents — and then driven the way a
user drives them.

This is how to do that without inventing a harness.

## The rule that this page exists to enforce

**Exercise the engine through `claude`, not through a harness that stands in for it.**

A scratch harness that reimplements the Workflow tool over a pool of `claude -p` processes looks
equivalent and is not. Measured, each of these cost a day:

- **Seats spawned as top-level processes never fire `SubagentStart`/`SubagentStop`.** No sitting
  span is written, and `gray-area` capture has no transcript to bind.
- **A harness that pastes each seat's JSON schema into the prompt and then accepts any parseable
  object is not enforcing it.** The real harness enforces it. An arm died twelve sittings in on a
  relayed plan missing a field the tool always writes; the defect was in the instrument.
- **`parallel()` swallowing a rejected seat into `null`** hands the engine the same value a lens
  that audited and found nothing returns. A wave where seats died reads as a wave that passed.

A rig that is easier than the thing it stands for does not give a conservative reading. It runs a
different experiment.

## `scripts/universe.sh`

```sh
scripts/universe.sh build            # build an ISOLATED environment from this checkout
scripts/universe.sh run "<topic>"    # one DETACHED `claude -p`, invoking /research as a user would, and follow its log
scripts/universe.sh run --no-follow "<topic>"   # the same, and return at once
scripts/universe.sh resume           # restart a run whose process died with no outcome
scripts/universe.sh watch [secs]     # the BOARD, read-only from the record, until the process ends
scripts/universe.sh shell            # interactive claude inside the universe
scripts/universe.sh doctor           # what is installed, binaries per plugin, schema epoch
```

`build` is isolated: `CLAUDE_CONFIG_DIR` and `CLAUDE_CODE_PLUGIN_CACHE_DIR` point inside
`WORKDIR` (default `~/sc-universes/universe`), so nothing touches `~/.claude` and other sessions
on the box are unaffected. Under either harness `XDG_RUNTIME_DIR` is `$WORKDIR/run`, so Claude
Code's inbox sockets (`cc-socks/`) are under `$WORKDIR/run`, and the user's systemd bus is out of
reach: `systemctl --user` fails inside the universe, and telepathy finds the remote-control daemon
by scanning `/proc`, which finds the HOST's daemon. The daemon's token file is out of reach too:
under `agy`, `XDG_CONFIG_HOME` is the universe home's; under `claude` it is `$WORKDIR/xdg-config`,
one symlink per entry of the host's `~/.config` except `gray-area` and `systemd`, so gh, git and the
rest keep the host's configuration. A universe `send` to a host conversation therefore queues to its
mailbox and is never woken.

Authentication is the exception, and it is lent rather than shared: `run`, `resume` and `shell` pass
the host login's current access token in `CLAUDE_CODE_OAUTH_TOKEN`, and the universe holds no
credential file. It never holds the refresh token, because a universe that renewed it left the host's
Remote Control sessions with a spent one ("needs to sign in again"). A token with less than
`TOKEN_MIN_MINUTES` (default 180) left is renewed through the host login before the run starts, which
revokes the old access token; sessions holding it re-read the host file on their next call.

`setup` runs in the lead's Bash tool, which is handed neither a credential file nor the token, so the
command that lends the token also states the plan it is a token of, in `FEOV_LENT_SUBSCRIPTION`: the
subscription type and rate-limit tier from the host's credential file and the billing type from its
account file, as one JSON object, and never a token. `setup` prints that as a statement and records
the three facts in `inputs/run-config.json` beside the reason it read no credential:

```
run-setup: billing to stripe_subscription (max), as FEOV_LENT_SUBSCRIPTION states; <config directory> holds no credential file to read
```

A credential file `setup` can read outranks the variable, and a config directory with neither still
prints `THIS RUN IS NOT ON A SUBSCRIPTION`. Under `--harness agy` no Claude token is lent and nothing
is stated, so `setup` prints that warning there.

Tearing one down is **three** paths, not one: `$WORKDIR`, `$WORKDIR.marketplace`, and
`$WORKDIR.release`. The staged marketplace is a copy of the checkout's `plugins/` beside the universe,
and it is the plugin root a universe session loads (below). `$WORKDIR.release` is the local release
directory that `fetch-bin.sh` installs from. `build` prints all three paths when it finishes.

### The manifest has to be restaged, and the reason is not obvious

`.claude-plugin/marketplace.json` pins three of the four plugins to a **release tag**, via a
`git-subdir` source against the GitHub URL. That is right for consumers and wrong here: pointing
`claude plugin marketplace add` at the checkout still resolves content by the pinned ref, so
`install` fetches the **published** plugin and the working tree is never consulted.

Measured the first time this was run: the universe came up reporting four plugins installed and
twenty binaries built, carrying released prompts, with none of the checkout's changes in it — and
every sign of success.

`universe.sh` therefore stages its own manifest whose every source is `./plugins/<name>`, over a
symlink into the checkout (`scripts/universe-manifest.py`). Same four plugins, same names; only the
content resolves differently.

The path that manifest is staged at is recorded in the universe's `settings.json` and re-read at
**every session start**, not just at install. Staged in a temp directory and cleaned up after the
build, it left a config naming a directory that no longer existed: cache fully populated, every
binary present, `doctor` clean — and the plugins silently not loading. What that looks like from
outside is a lead that receives `/frank-exchange-of-views:research <question>` as ordinary prose,
because the command does not exist in that session, and **answers the topic**: one turn, five
cents, `DONE success`. `build` now asserts that the recorded path exists and is the one it staged.

**After any `build`, prove the universe carries your change** rather than trusting the summary —
and prove it in the staged marketplace, because that is the tree a universe session runs:

```sh
M=~/sc-universes/universe.marketplace/plugins
grep -c '<a phrase from your change>' $M/frank-exchange-of-views/skills/research-protocol/scripts/debate.js
```

### A directory marketplace runs its plugins in place

The universe's marketplace is a `directory` source, and Claude Code loads a directory source's
plugins from that directory: `${CLAUDE_PLUGIN_ROOT}`, each skill's base directory, the agent
definitions, `hooks.json` and `libexec/` all resolve under `$WORKDIR.marketplace/plugins/<name>`. The
stream's `init` event names it — every entry of `plugins[].path` is a staged-marketplace path.
`claude plugin install` still copies each plugin into the versioned cache
(`$WORKDIR/plugins/cache/…`) and names that copy in `installed_plugins.json`, but a session does not
load from it: a run's stream and transcripts reference the cache nowhere.

So a check that reads the cache proves what was installed, not what runs. Grep the staged
marketplace for a prompt, skill or constitution change; for a binary, `cmp` the staged copy against
the local release copy (`$WORKDIR.release/...`), or ask the staged one directly (`$M/frank-exchange-of-views/libexec/feov-record --schema`).

### Binaries are built in the checkout into the local release

`build` builds each plugin's Go binaries from the checkout's `tools/` with `CGO_ENABLED=0 go build -trimpath -ldflags "-s -w"` into the local release (`$WORKDIR.release`), so `--version` carries the commit. `build` also compiles `scripts/agylend` (`-buildvcs=false`) into `$WORKDIR/bin/agylend`, which `run` and `shell` under `--harness agy` invoke to lend a refresh-stripped Antigravity access token over a pipe (dying naming `universe.sh ... build` if the binary is missing). Every `build` also builds each native helper a plugin carries under `native/` (`feov-ocr` and `feov-embed`) into the same release, or reuses it from the helper cache (`${XDG_CACHE_HOME:-~/.cache}/sc-universe/native/<helper>/<digest>/`), keyed by the helper's source digest (`nativedigest -print`), so only a change to a helper's inputs rebuilds it. An entry is reused only when its helper passes the handshake the runtime runs for that digest (`nativedigest -verify`); one that fails it, such as another digest's build copied under the key, is discarded and rebuilt, and a fresh build that fails it dies before it is cached. A cache miss runs `native/build.sh`, which fetches the `zig` and `cmake` that `native/PINS.txt` pins (on a linux-x86_64 host; elsewhere set `ZIG` and `CMAKE`) and runs `go`, `curl`, `tar`, `xz`, `sha256sum`, `flock`, `make`, `python3`, `git` and `c++` from `PATH`; `build` checks those first and, when one is absent, exits non-zero naming it. Each file a helper's `ASSETS` names, one name per line, is downloaded from its `PINS.txt` record and checked against its sha256, and a file with no record fails the build. It never skips a helper: a release without one fails the fetch. `fetch-bin.sh fetch` then installs each binary, helper, and model asset from the local release into the staged marketplace's `libexec/`.

## Seeing what is happening

`--output-format json` returns one object when the process exits. For a run of tens of minutes that
means no output at all until it ends, so a working run and a wedged run look identical. Two views,
answering different questions:

**The harness view** — `universe.sh run` has claude write `--output-format stream-json --verbose` to
`stream-<stamp>.jsonl`, and tails that file through `scripts/universe-stream.py` into
`run-<stamp>.log`, which prints the workflow's dispatch and the session's tool errors as they happen.
The view cannot harm the capture: the renderer reads a file claude writes, so nothing about it can
stop claude or the raw stream. The seats sit inside the Workflow, so none of their calls is in this
stream; what they record is `watch`'s to show:

```
[   41s] WORKFLOW DISPATCHED — the debate runs from here
[  341s]   ERROR   refused: --quote is required
[  902s] RESULT  success  turns=42  $1.23
```

A `RESULT` line ends a turn, not the run, and there can be several. A resumed session's first one
comes from a queued notification with `turns=0`, before the lead has read its prompt. Only `EXIT` says
the run ended.

**The debate does not outlive the `claude -p` process.** Print mode waits a bounded time for
background tasks and then terminates them — `Background tasks still running after 600s;
terminating` — and a research run is tens of minutes, so the workflow is killed mid-debate. Measured
on `is 91 prime`: last event a lens's `mint` with no `sitting_close` after it, nine sitting spans
opened and eight closed, no chair verdict, no outcome, three gaps left open. An earlier measurement
found the workflow alive nine minutes after exit and concluded it survives; nine minutes is 540s,
*inside* the ceiling, so it never reached the boundary it was taken to have tested. `universe.sh`
sets `CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0` to wait indefinitely.

**A run outlasts the tool that launched it.** A debate can run for hours, longer than a launcher's
own ceiling: m37 was started as an agent's Bash background task, which was killed at its 7200000 ms
limit in epoch 11 of 12 and took the debate with it. So `run` detaches the debate into its own session
(`setsid`, sharing no stdin or stdout with the caller) and what the caller holds is only a `tail` of
the log. Killing it, or its whole process group, leaves the run running. `run` and `resume` print the
paths; they are `$WORKDIR/run.pid`, `$WORKDIR/run-<stamp>.log` (with `run-current.log` pointing at the
latest) and `$WORKDIR/stream-<stamp>.jsonl`.

**To wait for a run, wait for its `EXIT` line.** The log's last line is `EXIT <rc>`, written when
claude has ended, whichever way it ended. It is the only thing in the log that means the run is over.
No line at all means the supervisor itself was killed, so a wait has to stop on that too, which a
`tail` bound to the pid does:

```sh
W=~/sc-universes/universe
tail -n +1 -f --pid="$(cat $W/run.pid)" $W/run-current.log | grep -m1 '^EXIT '
```

**`watch` reads the pid file, not the silence.** A truncated run and a running one look the same on
the board, because it just stops. `watch` therefore checks whether the session named by `run.pid` has
a live process and prints that beside the board. Once the process is gone, `watch` prints a last board
and stops: `process: ended` with an outcome on the record, or `!! TRUNCATED` with none, which is exit
status 3. The board's sitting arithmetic tells you what the kill interrupted: every sitting the
harness opens it also closes, so `opens > closes` means a seat was cut off.

**`resume` restarts a truncated run.** It resumes the lead's session with `claude -p --resume`, in the
universe's environment, and tells it to invoke the Workflow tool with `resumeFromRunId` and the SAME
args. The session, script, args and run id are read from the first Workflow call in the run's first
stream (`run-origin.jsonl`) and that call's result, so nothing is retyped. It gets its own log and
stream, and is waited on and watched the same way.

`resume` refuses, with exit status 3, while the process is alive, when no pid file says it is dead,
when the record already has an outcome or cannot be read, and when the stream holds no Workflow call.
A process alive in the universe also makes `build` and `run` refuse, and `--force` does not override
that. A session that holds only a stuck leftover is ended with the `pkill -s` the refusal prints.

**A run that dispatched no `Workflow` fails, and says so.** The engine cannot research anything
without one, so its absence is decidable from the stream — and `claude -p` exits 0 for it, because
the assistant did produce an answer. `EXIT` carries the renderer's status when claude's is clean, so
"the plugins did not load" cannot arrive as a success with a quiet `0 dispatch(es)` line above it. A
resume is held to the same bar: a resumed lead that dispatches no `Workflow` did not restart the
debate, and says that instead of blaming the plugins.

**The debate view** — `universe.sh watch` reads the record (SQLite `mode=ro`, so it cannot take a
write lock on a live run) and prints the board: seats and their sitting counts, gaps minted and
closed, the chair's verdict. It calls out **hook-written sitting spans** specifically, because that
count is zero by construction under a top-level-process harness and non-zero here — it is the
one-glance evidence that subagent dispatch is real.

The engine also ships its own instruments: `<plugin root>/libexec/feov-record dashboard <runDir> <transcriptDir> --watch`
renders board-mass trend, live seats with a completion ETA, cost-so-far and the run's scorecards to
`dashboard.html` every 15s, and `--serve <port>` hosts it over HTTPS behind a per-run secret URL.

## The universe is a snapshot, so you can keep working

`build` COPIES the checkout's plugins into the staged marketplace (`cp -r`), and the install copies
them again into the cache. Neither is a link back to the working tree.

So once `build` has run you can keep editing, committing, rebasing and pushing the checkout while a
run is in flight, and the running engine is unaffected. It is holding a frozen copy. Re-run `build`
when you want the new code, and the next `run` picks it up.

It isolates the other way too: the run's project is `$WORKDIR/src`, so its `.claude/run-live.json`,
its pins and its push freeze sit there, away from the tree you develop in.

**The project is a consumer's: no instruction file at or above it.** A client hands a session the
instruction files of its working directory and of directories above it, and a consumer's seat is
handed none of the ones on a developer's machine. `build`, `run` and `shell` refuse a `$WORKDIR/src`
with one at or above it, name the file, and create nothing. Which files depends on the harness: each
set is what that client hands a one-turn session, and
`TestLiveAsymmetries/instruction-files-above-project` holds both.

- **Claude Code**: `CLAUDE.md`, `CLAUDE.local.md`, `.claude/CLAUDE.md` and any `.md` under
  `.claude/rules/`, in the project and in every directory above it (by its physical path). The home
  directory's own `.claude/` is the one exception: with `CLAUDE_CONFIG_DIR` naming the universe's
  directory, a session is handed neither its `CLAUDE.md` nor its `rules/`. So a universe under
  `~/.claude/`, which includes `~/.claude/scratch/`, is refused wherever the user has a
  `~/.claude/CLAUDE.md`: it sits above the project as a plain `CLAUDE.md`.
- **Antigravity** (`--harness agy`): `AGENTS.md`, `GEMINI.md` and any `.md` directly in
  `.agents/rules/` whose frontmatter says `trigger: always_on`, in the project and in each directory
  above it up to the root of the repository the project is in. A project in no repository is handed
  its own and nothing from above.

Neither client hands a session the other's files, so each refusal covers its own. `resume` is not
guarded: it continues a run whose seats already sat in that project, and a refusal takes the file
from none of them.

From a checkout of this repository the files are `CLAUDE.md`, `AGENTS.md` and the always-on skills,
about 50 KB at the head of every sitting, and the refusal says what to do instead. For a run *about*
this repository, put the checkout beside the project and name it in the topic; a seat reads it by path
and is handed none of its instructions:

```sh
git worktree add --detach ~/sc-universes/universe/subject origin/main
scripts/universe.sh run "<topic> The repository is checked out at ../subject."
```

Hooks are universe-local: `${CLAUDE_PLUGIN_ROOT}` resolves to *this* universe's staged marketplace,
and the `hooks.json` there points at that root's own `libexec/`. Nothing reaches outside `$WORKDIR`,
`$WORKDIR.marketplace`, and `$WORKDIR.release`.

**The exception is narrower than it first looks: `build` mutates the universe IN PLACE.** It
re-stages the marketplace and reinstalls over the same version directory, and hooks spawn fresh
from the plugin root on every tool call — so rebuilding under a live run swaps its binaries
mid-sitting. Editing the checkout is
always safe; reinstalling over a running engine is not. `universe.sh build` now REFUSES when a run
is in flight in that `WORKDIR` rather than leaving it to this paragraph; use a second `WORKDIR` for
a second universe.

A rebuild propagates: it re-copies the staged marketplace from the checkout, rebuilds the local
release, and reinstalls into the staged roots. There is no stale-universe trap.

### Run the plugin commands from outside the checkout

`universe.sh` runs every `claude plugin …` call with cwd set to `$WORKDIR`, and that is load-bearing.
Run from inside the repo, `claude plugin marketplace remove` resolved the PROJECT's
`.claude/settings.json` — a **tracked** file — and stripped its `extraKnownMarketplaces` and
`enabledPlugins`. A tool built to leave the tree alone silently edited committed state, and it
showed up only as an unexplained entry in `git status`.

## Smoke runs

A smoke exercises the pipeline. It is not a small keeper, and the difference is an order of
magnitude:

| | smoke | development |
|---|---|---|
| lanes | 1 (+ `laneFloorOverride`) | 3 |
| bulk tier | `haiku` | `sonnet` |
| judgment tier | `haiku` | `sonnet` |
| terms | `--k-max 2` | default (6) |

`--judgment` is set EXPLICITLY, and that is the point of the mode. Before both tiers were
required, omitting it let the judgment seats inherit the session model — measured at 68% of one
run's wall clock, 92 of 136 minutes across seven serial seats — so a "smoke" was two-thirds full
strength and no faster to iterate on than a keeper.

```sh
BULK=haiku JUDGMENT=haiku LANES=1 \
  scripts/universe.sh run "<topic>" --k-max 2
```

Measured for scale on one elementary topic: the development configuration cost **$42.96** and 99.5
minutes; a haiku smoke of the same topic reached four epochs, minted and audited gaps, and cost
**$7.01** for 18 sittings.

### Reading a smoke's result

- **A refused seat and a barren seat return the same nothing.** A seat whose request is declined
  produces zero output tokens; a lens that audited and found nothing also files nothing. The engine
  continues either way — it will synthesise a report over lane drafts that do not exist and pass
  every gate. Check seat exit codes and output-token counts, not just that the run finished.
- **A `report_voice` gap is `always` material** (ruled by gblock 2026-11-05: the report is subject
  prose only), so an open voice gap holds the PASS whatever its grade. Narration added in a retired
  voice lens's area reaches the board when the chair's spot-check bears the change `re_ready`, which
  readies that lens to mint it, or through the chair's position naming the class, which the bench may
  not overrule; read a VERIFIED stamp over narration as a defect in that route.
- **Report text reaches a seat only from the delivery writer**, one item at dispatch and one after each tool call, whichever tool, and
  the tool records each delivery as a `report_read` when its last item is handed. A delivery that
  cannot advance ends that seat's turn: its sitting closes failed, and the reason is a (TOOL, DEFECT)
  entry in `run.md`'s Log section. Under Antigravity report text is not yet delivered, so a run with
  a lens there cannot PASS and ends CEILING or UNVERIFIED.
- Archive the run before the container is reclaimed. `research/` is gitignored, so `run-archive/`
  is the only part that outlives it — records and computations only, gzipped; the fetched-source cache is
  re-fetchable and about 100× larger.

## Live harness tests (`HOOKCORE_LIVE=1`)

The gates never start a real client. These tests do, so they are the only check that the hook
contract still holds against the Claude Code and Antigravity versions on this box. CI has no
credentials for either, so it skips them; a run here is the check.

| Test | Module | What it holds |
|---|---|---|
| `TestLiveAntigravityEventContract` | `shared/hookcore` | agy's SessionStart fires once per new conversation and not on resume; PreInvocation fires every model step, `invocationNum` from 0 each turn; an injected ephemeral message is acted on; hooks never receive the language server's address or token, the agent's shell does |
| `TestLiveAntigravityMailboxWake` (`ChosenTokenIsHonoured`, `SendWakesIdle`, `SendHeldElsewhere`, `WakeOnlyRealMail`, `SessionRowOnce`, `DeferSurvivesCompaction`, `MidTurnReachesNextStep`) | `plugins/gray-area/tools` (`./cmd/telepathy`) | a language server started with `ANTIGRAVITY_SERVER_CSRF_TOKEN` takes that token and refuses another; `send` queues a message and its wake makes an idle conversation answer it; a conversation another server holds gets no wake and no second holder; `agy-wake` wakes only for real mail; gray-area's hooks, built from the checkout, write one session row per conversation and none on resume; a deferred ledger request survives real `/compact` (`CHECKPOINT`) via `PreInvocation(0)` reminder; a mid-turn send reaches the model at the next step |
| `TestLiveAntigravityContract`, `TestLiveClaudeContract`, `TestLiveShipped*` | `shared/hookcore` | the PreToolUse block and rewrite and the shipped plugins under each client |
| `TestLiveAsymmetries/instruction-files-above-project` | `shared/hookcore` | which instruction files each client hands a session from the project and the directories above it, which is the set `universe.sh` refuses under that harness; three one-turn sessions. Run it after an upgrade of either client and after a change to that refusal |

```sh
unset $(env | grep -o '^FEOV_[A-Z_]*')
HOOKCORE_LIVE=1 go -C shared/hookcore test -count=1 -run 'TestLiveShippedAntigravity|TestLiveAntigravity' .
HOOKCORE_LIVE=1 go -C plugins/gray-area/tools test -count=1 -run TestLiveAntigravityMailboxWake ./cmd/telepathy
HOOKCORE_LIVE=1 go -C shared/hookcore test -count=1 -v -run 'TestLiveAsymmetries/instruction-files-above-project' .
```

Each live test runs in a throwaway home created with `shared/testhome.NewLiveHome` and
`LiveEnv`/`LiveClaudeEnv`, holding only a short-lived access token (Claude via
`CLAUDE_CODE_OAUTH_TOKEN`, Antigravity via a minimal refresh-stripped token file, never copying
refresh tokens into temp homes, `#1890`). Both hosts must be signed in (`claude auth login` and
`agy`) with at least 15 minutes remaining on their access tokens (`DefaultClaudeMinTokenLifetime`
and `DefaultAgyMinTokenLifetime` = `agy`'s 5-minute refresh cliff + 10-minute test budget);
`StageAgyAccessToken` auto-renews under a cross-process lock via one host turn when `<= 4m55s` remain,
waits down to `4m55s` before renewing when within 90 seconds (`(4m55s, 6m25s]`), and fails fast with
`ErrAgyTokenWaitTooLong` in `(6m25s, 15m)` without running a futile host turn (manual renewal with
`agy -p ok --model gemini-4-hydrogen-low` in your real HOME refreshes only when `< 5m` remain; renew
Claude with `claude auth login` or `claude -p "Reply with the single word ok" --model haiku --max-turns 1`
in your real HOME). Under `HOOKCORE_LIVE=1`, missing binaries and missing or unrenewable
credentials fail closed rather than skipping. Run them on `gemini-4-hydrogen-low`, a few turns at a
time. Run them after a change to hookcore's Antigravity paths, to a plugin's root `hooks.json`, to
`gray-area-capture` ledger reminders, or to `telepathy send`/`inbox`/`agy-provision`/`agy-wake`, and after an agy upgrade. A model-driven assertion can miss on one run,
so a single red is a reason to read the test's log before it is a verdict.

## Environment that will bite you

**Clear the seat identity before anything.** A shell that has touched a run has `FEOV_RUN` set, and
it is inherited by everything — including `go test`. The tool then refuses a run directory it was
handed, and the failure reads exactly like a code defect. Measured: a full gate run failed a refusal
assertion for this reason and the diagnosis cost an afternoon.

```sh
env -u FEOV_RUN -u FEOV_AGENT_ID -u FEOV_AGENT_TYPE -u FEOV_HOOK_VERSION …
```

`universe.sh` does this itself. Do it by hand for `go -C scripts run ./check` and for any
`feov-record` call against an archived run.

**A run's members are its lead session's agents.** `setup` records the session it runs in
(`CLAUDE_CODE_SESSION_ID`) on the run's `.claude/run-live.json` row as the run's lead session. While
that row is live — the run's directory exists and its outcome is not yet recorded — the
SubagentStart/Stop, PreToolUse, PostToolUse and PostToolUseFailure hooks attribute a call to the run only when the
payload's `session_id` is the run's lead session; every subagent, the Workflow tool's seats included,
carries its dispatching session's id. A dev session in the same checkout or a worktree nested under
it is not attributed and gets no `FEOV_RUN`. Between the outcome and the capture the run's lead session's
`lead-judge` subagents are still attributed (the bench's assembly sitting), and once capture has run
nothing is. A payload with no `session_id`, or one of this plugin's agents dispatched by a session
that leads no live run there, is attributed to nothing and recorded on the hooks' failure record
(stage `run-membership`). A run resumed in a NEW session, once the run's lead session has ended, is
attributed only after the new session runs
`<plugin root>/libexec/feov-record take-over <runDir> --from-session <the run's lead session> --seat-id operator`; the
take-over names the session it replaces and cannot see whether that session is still running, so it
is for a resume only. `setup` refuses a second live run in one project, whatever session leads it —
two runs share the project's run directories and the memory capture writes — a re-setup of a run
another session leads, and a run whose outcome is recorded and that was not captured; it prunes the
rows of runs that were captured or whose directory is gone. Run a second engine from its own
checkout.

**OCR runs in the `feov-ocr` helper, not in `feov-record`.** A checkout build has no helper beside it,
so every OCR call refuses loudly with `helper-absent`, naming the path it looked in — never an empty
reading — and `setup` prints one line per helper saying which is unavailable. `native/build.sh feov-ocr
<target>` builds the helper with the pinned zig toolchain, and `NATIVE_HELPER_DIR` points `feov-record`
at the built helper.
[`c-stack.md`](c-stack.md) covers helper builds and why zig is used.

**`feov-embed` is shared between commands on Linux and macOS.** `feov-record` starts one when none runs for the files
it finds beside itself, and that one answers every later command of the user until it has been idle for 10 minutes
(`internal/nativehelper/shared.go`). No test and no developer tool shares: only `cmd/feov-record` turns it on, and a
test that needs it goes through `sharetest.Home`.

- **See it:** `pgrep -ax feov-embed`. Each has a `<name>.sock` and a `<name>.lock` in `feov/helpers` under the user
  cache (`${XDG_CACHE_HOME:-~/.cache}` on Linux, `~/Library/Caches` on macOS); the lock's time is when the last
  command's turn began. `setup` prints `feov-embed: available`, or `available; not shared: <why>`.
- **Turn it off:** `NATIVE_HELPER_SHARE=off`. Any variable whose name starts with `NATIVE_HELPER_` does the same, with
  any value, `on` too: a command with one set has a private child that ends with it. `NATIVE_HELPER_DIR` is one, so a
  command pointed at a built helper never shares it.
- **End it:** delete `feov/helpers`. Every shared helper of yours leaves within a second, one that is answering too,
  and the command it was answering asks another.
- **Rebuild over a live install:** Linux refuses to overwrite a program that is running, and `native/build.sh` and
  `native/feov-embed/build.sh` copy onto their output. Build elsewhere and rename the file into place. The next
  command starts a helper from the new file; the old one goes after its 10 minutes.
- **What is measured where:** the helper's states run on every `native-run` target but Windows. Whether a helper
  outlives the tool call that started it is measured on Linux alone, in Claude Code and Antigravity.

**The box is shared.** Other sessions run their own gates here. Check `uptime` before timing
anything: a load average of 30 on four cores makes `go test` hit its 600s timeout and look like a
hang. Gates are void if the tree changes or the branch switches under them, and two gates writing
one output file interleave into nonsense.

## Reading a gate or a CI result

- `go -C scripts run ./check` is every CI gate that can run locally, at `-count=1`. **Read the fail
  count, not the exit code**: `cmd | tail` reports `tail`'s status, and a wrapped
  `gh pr checks --watch` exits 0 even when a check is red. PR #967 was merged with a red `qlty`
  for exactly that reason.
- `check` skips `qlty`, and a local `qlty` does not run `actionlint` — so a workflow edit needs CI's
  `qlty` before any green claim.
- A red under load, or with a dirty environment, is **unproven** rather than real. Reproduce it on a
  quiet box with a cleared environment before believing it.

## Cost discipline

Spend scales with **context size × number of turns**, not with output. Each turn of a long session
re-reads the whole context from cache. Measured over one week: dev sessions and their subagents read
6,004M cached tokens against the smoke runs' 408M.

- Prefer short, fresh sessions per workstream, handing off through a checkpoint file.
- Batch work into fewer, larger turns. **Wait for a background job's notification instead of
  polling it** — peeking is one of the most expensive habits available.
- Delegate bulk reading to a subagent that returns conclusions and pointers, not dumps.
- Do not resume a subagent across a long gap: subagent cache writes are 5-minute TTL (the 1-hour TTL
  is the main session's only), so a resume re-writes the whole grown transcript. Hand a fresh agent
  the artifacts instead.
- A smoke run is meant to be cheap. The engine's own `--smoke` is one lane, `haiku` on **both**
  tiers, `--k-max 2`. Running it at the development configuration — three lanes,
  `sonnet` on both tiers — costs roughly an order of magnitude more and is not a smoke.
