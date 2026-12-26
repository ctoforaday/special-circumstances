# Native helpers are shared between commands: `feov-embed` first

> STATUS: **P7 is open (§I.4): whether `feov-ocr` is shared at all, once its pages are read in parallel.** Every other
> fork is ruled by gblock (#2007, 2026-12-25): that it is built, P1 (commands wait their turn on one
> helper), P2 (an unused one stays 10 minutes), P6 (both residues accepted as stated), P3(a), P4(a), P5(a) and the
> number of cores (§I.5). Every other choice is the author's, reversible, and disclosed in §I.5. Parts, in
> order: A (`feov-embed` on Linux and macOS), B (`feov-ocr`), C (Windows). Part A is built. Part B is specified, in two
> steps: B1 (parallel pages, which P7 does not touch) and B2 (the shared `feov-ocr`). B and C are not started.
> **Base.** Line numbers and censuses are against main at `8b5828494`, which holds #2068 (LiteRT) and #2075;
> Part B's are against `fe608c43d`, which holds Part A.
> **What it replaces.** The lifecycle half of `eb64207ba:plans/feov-embed-litert.md` (§I.4 L1–L7, §II.5–II.6,
> §III.B.9–B.11, §V 9–12) and the lifecycle gaps its audit found (#2007). It amends `plans/native-helpers.md` §II: a
> shared helper does not end on stdin EOF.
> **Measurements** are from a working prototype on this machine (linux-amd64, 16 CPUs on 8 cores), with #2068's LiteRT
> libraries and the released model, 2026-12-25: `~/.claude/scratch/persistent-2007/RESULTS.md`, prototype in `q/`.
> macOS and Windows are unmeasured everywhere below. Part B's are from a prototype on the same machine, 2026-12-26:
> `~/.claude/scratch/persistent-2007/partB/RESULTS.md`.
> **Audit.** Round 1 FAIL, four gaps (a shared start-failure file, unbounded or undefined client outcomes, the command
> served by a frozen helper, P3's facts), closed. Round 2 FAIL, three gaps (a helper that lost its name reported as a
> failed start, a holder that could not tell it had lost its name, P3's costs), all closed. Round 3 PASS at
> `277deed02`. Round 4, on the ruled plan, PASS at `3e41a28ab`.
> Both rounds' non-blocking notes are folded in. What round 4 added is not in the prototype: the second descriptor of
> §II.3's rule 3 and the 100 ms wait there, and a freeze that extends only the bound it fell in. Part A's tests hold
> each. The design it replaces (a helper per busy command) was audited three times.
> Part B: round 1 FAIL, three gaps (one worker never replaced, a second wait after a freeze, a missed comment), closed.
> Round 2 FAIL, one gap in B2 (two processes on one capture file), closed in the text and not audited again. B1 has no
> open gap.

## I. Summary & Goals

### 1. Objective

Every `feov-record` command that embeds text starts its own `feov-embed`, waits about 0.4 s for it to hash and load a
36 MB model, uses it once and ends it. After this plan the first command starts one helper, and every command that
comes later, from any seat or session of this user, waits its turn on it.

gblock's rulings it carries (#2007): one static LiteRT executable, started lazily, that keeps the model loaded, serves
`feov-record` over a local socket and exits after an idle period; `feov-record` stays CGO-off and static; a crash
stays inside the helper; the model's sha256 is computed once per helper start. In-process loading, a SQL or record
daemon and an MCP interface are rejected. gblock (2026-12-25): the same mechanism will serve OCR and decision models,
so it lives in the shared layer (`native/frame`, `internal/nativehelper`) and nothing in it is about embedding.

**The design.**

1. A command connects to a socket whose name is a hash of everything the helper is started from.
2. If nobody listens there, it takes an operating-system lock on a file beside the socket, starts listening, and
   starts the helper, handing it **the listening socket and the lock**. It lets go of both; the helper holds them
   until it dies.
3. The helper loads the model, then takes connections one at a time. **The socket's own backlog is the queue**, from
   the moment the socket exists: commands that arrive during the load are already waiting in it.
4. A connection carries one request. A command with many texts connects once per text, so a search waits for one text
   of each command ahead of it and never for a whole document.
5. The helper's answer to the handshake is the start of the command's turn. Waiting ends there and being served
   begins.

The lock and the socket belong to the helper's process, so a helper that dies, however it dies, frees both at once.
There is no process id, no state record, no log and no signal between processes.

### 2. The value case

| `show report --search`, median ms | #2068, a helper per command | This plan |
|---|---:|---:|
| Helper already running | 485–515 | **34** |
| No helper running | 485–515 | 389–419 |
| Another command embedding a long document | 485–515 (its own helper) | 42 |
| 15 other commands embedding long documents | not measured | 430; 1,300 with 4 CPUs; 2,504 with all 16 CPUs busy with other work |
| 16 searches at once, none running: time for all / memory | 1,108–1,958 / 16 helpers, about 4 GB | 524–577 / **1 helper, 251–264 MB** |
| 16 searches at once, one running: time for all | the same | 162–192 |
| One search, every CPU busy with other work | 891 | 136 |

**The speed has two causes, and the plan needs both.** Sharing removes the start. The rest comes from letting the one
helper use several CPU cores for a text (§I.5), which returns the same bytes. One shared helper on one core would be
worse than today:

| Texts embedded per second, by commands embedding at once | 1 | 4 | 16 |
|---|---:|---:|---:|
| Today: a one-core helper each | 6 | 23 | **45** |
| One shared helper, one core | 5 | 6 | 6 |
| One shared helper, up to 8 cores (this plan) | 36 | 36 | 35–38 |

**Where it is slower than today:**

- 16 commands all embedding long documents together: 13.6–14.2 s against 11.3 s for the same work. With 4 CPUs, 4 such
  commands take 11.3 s against 10.6 s.
- On a machine with 2 or 3 CPUs the helper gets one core, so several commands embedding long documents at once take up
  to two or three times as long as today (computed, not measured). Single commands do not.
- On a machine or harness that kills the helper when the command that started it ends: 16 searches at once take about
  6 s against 1.1–2.0 s, because they go through one helper after another. A single search is as fast as today.
- A helper that the system freezes (with the session that started it, say) holds the waiting commands of every session
  up once, for 17 s, before one of them replaces it. **The one command it was serving fails** with `helper-deadline`
  after 15 s. Today a helper freezes only with its own command.

**What a run saves.** In 12 past smoke runs, 21–68 Bash calls per run fetched a source or searched. At 0.45–0.48 s
each that is at most 10–33 s of a run of 22–149 minutes; a fetch that embeds nothing starts no helper, so the true
figure is lower. Embedding a source is about six times faster (a 200-text document: about 36 s before, about 6 s
after). How many texts those runs embedded was not recorded, so no total is claimed.

**OCR.** Keeping `feov-ocr` loaded saves almost nothing: it starts in 14 ms, and a page takes 1.8 s (median of 24).
Reading four pages at once makes a scan 3.8 times as fast (24 pages: 53.5 s to 14.1 s; 78 pages: 203 s to 54 s), and it
needs no sharing: a command can start four children (§III Part B1). What sharing adds is one limit on processes for the
whole machine, and with it slower answers when several commands read scans at once (P7). The archived runs record 477 citations with a text origin, over 26 runs, and
none is from OCR; a page read and never cited is not recorded, so real OCR use is **not measured**, only that no
archived citation rests on it.

**Decision models.** Unknown. No model, size, call rate or latency need is written down anywhere in this repository.
For a helper that starts in S seconds and is called N times within its idle limit, sharing saves about S × (N − 1).

### 3. Success criteria

E1 to E10 name their tests in §III.A.6; E11 and E12 name theirs. Tests marked *Go* run in every `go test`; the others run the real helper and the
released model in `native-run` on linux-amd64, linux-arm64 and darwin-arm64.

- **E1. One helper per name at every moment**, a burst of 16 commands with none running included. The exceptions are
  those §II.3's memory bound lists.
- **E2. Identity.** The first command after the helper or model file changes is answered by a helper started from the
  files now on disk, or refused by it with the reason.
- **E3. Every state ends.** Each bound in §II.3 is tested. The exceptions are two states of B2 that need a stop aimed at
  one process (§B2.2): they end when it runs again.
- **E4. Nobody fails for another's request.** A helper killed while loading or serving costs the commands using it a
  restart, and all of them answer. The one exception is a freeze: the command being served then fails (§I.2).
- **E5. Own words only.** An error's `Stderr` is what the helper wrote during that command's own request, or while
  starting.
- **E6. A search waits for texts, not documents**: with 15 commands embedding, at most one text of each is ahead of
  it.
- **E7. No test leaves a helper or touches the user's directory.**
- **E8. Latency.** Before Part A leaves draft, on the release-form files on linux-amd64: a search with a helper
  running is under 100 ms, where a helper per command takes about 500 in the same rounds (§V.4).
- **E9. The bytes do not depend on the number of cores**, on each of the three targets.
- **E10. No answer is lost where a helper cannot be shared** (§II.4).
- **E11 (B1). A scan's pages are read four at a time, with the bytes of a serial read.** The 24-page scan takes at most
  17 s on 16 CPUs, where main takes 53.5 (§V.10, §V.11).
- **E12 (B2). A process of the helper that ends, hangs or is stopped costs at most the request it was serving**, and four
  are at work again after it (§B2.4).

### 4. The forks: P7 is open, the rest are ruled by gblock

- **P3. An update or a rebuild leaves the old helper running beside the new one. For how long? RULED (2026-12-25): (a).** Under every option
  new commands never reach the old one, because the name changes with the files (§II.2). The question is about the
  commands and sessions of the old build that go on.
  - Facts: Claude Code installs each version in its own directory, so the old helper's files stay as they were and it
    cannot see that it was replaced; sessions started before the update go on using it, rightly, and if they lose it
    they start it again from their own files. Antigravity updates and local rebuilds overwrite the files in place. A
    helper could notice that; and an old command that loses its helper there finds only the new build, whose digest it
    does not accept, and fails.
  - **(a) Its ordinary 10 minutes after the last use, whatever happened to its files.** No code. Cost:
    for up to 10 minutes after the last old command, two helpers are loaded (about 500 MB).
  - (b) One minute, once it sees that its own executable was overwritten. Cost: one more rule in its timer, which does
    nothing for Claude Code; (a)'s cost there.
  - (c) The installer ends it at once, by deleting the directory of §II.2. Cost: every shared helper of the user ends
    with it, and each command then using one restarts it, about 0.4 s. After an update in place, a command of the old
    build that is in the middle of a document fails.
- **P4. Which environment variables does the shared helper receive? RULED (2026-12-25): (a).** One command starts it and commands of other
  seats, sessions and projects use it, for as long as it lives. A shell can hold tokens, and a process's environment
  can be read by the same user.
  - Facts: `feov-embed`'s own code reads only `NATIVE_HELPER_*` variables. Its libraries look up time-zone and trace
    variables. The prototype ran on one variable, the one that carries its settings.
  - **(a) Only what the client sets for it.** `NATIVE_HELPER_SERVE`, plus `SystemRoot`, `TEMP` and `TMP`
    on Windows. Cost: a library that one day needs another variable fails until it is added in code.
  - (b) Everything except `FEOV_*`. Cost: the first command's tokens stay in a process that serves everybody, and a
    variable that changes behaviour in one shell changes it for all.
  - (c) Everything, as today. Cost: (b)'s, and the first seat's identity variables too.
- **P5. Windows: when, and how does an update replace a running helper? RULED (2026-12-25): (a).** No Windows machine is available to this
  work, and nothing about sockets, handing them over, detaching or job objects there has been observed.
  - Facts:
    - Go cannot pass open files to a child on Windows the way it does elsewhere (`exec.Cmd.ExtraFiles` is documented
      as unsupported there); there is a lower-level way, untried. An ordinary Windows file lock is not shared with a
      child, so the lock would be a file opened with no sharing. Both are hypotheses until run.
    - Windows refuses to overwrite a running program. `fetch-bin.sh` installs files one at a time
      (`fetchbingen/fetch-bin.sh:459-466`), commands before helpers, so a failure on a running `feov-embed.exe` leaves
      the new `feov-record.exe` beside the old helper, and vector search refuses with `helper-digest-mismatch` until a
      retry, five minutes later at the earliest (`:359`), succeeds. Claude Code installs each version in its own
      directory and is not affected; Antigravity updates in place.
  - **(a) Linux and macOS first; Windows keeps a helper per command until Part C, whose first step is to observe it.
    There, `fetch-bin.sh` moves a running program aside to `<name>~` and installs beside it.** #2075's
    prune already keeps `<name>~`. Cost: Windows waits, with today's speed and memory; one leftover file until the
    next install.
  - (b) All at once. Cost: Linux and macOS wait for Windows runners, and a wrong guess about Windows blocks both.
  - (c) Never on Windows. Cost: searches there stay at about 0.5 s and a burst at a helper per command.

- **P7. Is `feov-ocr` shared at all? OPEN.** gblock ruled that sharing is generic and that OCR will use it. The
  measurements show that the parallel reading #1715 asks for does not need it, so this asks again, for OCR alone.
  - Facts (tables in §III Part B): one document is as fast either way. Two and four documents at once on 16 CPUs take
    25 and 50 s shared, 15 and 22 s with children of their own; on 4 CPUs the two are equal. Sharing holds 400–830 MB
    where the commands' own children hold 700–1,750 MB. A start costs 14 ms, so nothing is gained by staying loaded.
    No archived citation rests on OCR, so how often two commands read scans at once is not known.
  - (a) B1, then B2: every command's pages go to one helper that reads four at a time. Cost: a fork, a process pool and
    its supervision in `native/frame` (about 140 lines of C++ and 50 of Go in the prototype, and 15 tests), several
    documents take turns, and every cached vector is made once more, because `feov-embed` links the same frame code.
  - **(b) B1 alone, for now; recommended.** Each command has up to four children of its own, on every target, Windows
    included. Cost: nothing limits the machine as a whole. 16 commands reading scans at the same moment would start 64
    processes and hold about 12 GB (computed), where today's 16 hold about 3 GB for documents of 24 pages. On 4 CPUs
    each would run at a sixteenth of its speed: an ordinary page's longest op, 3.7 s, would take about 60 s, and the
    largest page, 24 s an op, would pass its 120 s and fail, where with today's 16 it takes about 96 s. B2's
    specification stays here, and it is built when a run shows commands reading scans at the same time.
  - (c) B1, and a limit across commands: each child beyond a command's first needs one of a fixed number of lock files.
    Cost: about 40 lines of Go and a second kind of lock; how pages are shared out when the slots are taken is
    unmeasured.

**Ruled on 2026-12-25.** P1: commands wait their turn on one helper. P2: 10 minutes idle. P6: both residues accepted, stated in
§II.5. Declined under P1: each command starting its own when the helper is busy; the same with a cap.

### 5. Decided here, and what would reverse each

- **Up to 8 cores per text** (ruled by gblock, 2026-12-25): `min(8, GOMAXPROCS/2)`, at least 1. A text of 400 tokens takes 243, 126, 65 and 39 ms on
  1, 2, 4 and 8 cores, and the total CPU time is nearly flat (0.27–0.31 s). With every CPU already busy with other
  work, 8 is no slower than 1 (287 against 330 ms). 150 texts gave the same bytes at each of 1 to 8 cores. Half of the
  CPUs leaves room for the rest of the machine. Reversed by: E9 failing on a target, which then gets 1. It is not in
  the helper's name or the vector cache's key, because it does not change a byte.
- **One text per request.** With 16, 4 and 1 texts in a request, a search beside one long document takes 435, 129 and
  42 ms, and beside 15 of them 6,388, 1,641 and 430 ms. Forty-eight texts take the same time in all three. `BatchSize`
  goes.
- **A turn lasts at most 15 s for `feov-embed`.** The largest text takes 0.29 s on one quiet core here. Loading has
  the same bound; it takes 0.35 s. A helper's own ops declare their bound; `feov-ocr` keeps 120 s, and §B2.2 says what that changes.
- **One process per model, not one for all.** One process would save about 12 MB (what a fresh `feov-ocr` holds). It
  would put a page of 1.8–4.2 s in front of every search, let a crash in one library end the others, and give all
  models one source digest: a change to any would re-read every scan and re-embed every text. The digests are what the
  caches are keyed by.
- **Idle time is declared per helper.** `feov-embed` has gblock's 10 minutes. `feov-ocr` gets 10 seconds in Part B2,
  since a start costs it 14 ms and it holds about 200 MB per process. So at rest only `feov-embed`'s 251 MB stays,
  and it is gone after 10 minutes. The total grows by one model at a time, as each is declared; there is no cap.
- **AF_UNIX path sockets in `os.UserCacheDir()/feov/helpers`**, 0700. `$XDG_RUNTIME_DIR` and `$TMPDIR` differ between
  a harness's shells, and `/tmp` lets another user take the name first.
- **An off switch.** With any `NATIVE_HELPER_*` variable set, a command uses today's private helper, so
  `NATIVE_HELPER_SHARE=off` turns sharing off with no code of its own.

## II. Technical Context

### 1. What exists

- `nativehelper.Client` (`client.go`): `Locate` (`:180`), `start` (`:234`), `assetArgs` (`:281`), `handshake`
  (`:293`), `Do` (`:317`), `Close` (`:344`), `exchange` (`:374`), `spawn` (`:466`), `reap` (`:510`), `readTail`. All
  of it stays, as the **private child**: what a command uses where helpers are not shared (§II.4).
- `native/frame/frame.cpp`: `claim` (`:204`), `read_frame` (`:249`), `write_frame` (`:271`), `Capture` (`:300`),
  `serve` (`:397`). `native/feov-embed/main.cpp` hashes, checks the pin, loads, serves (`:69-142`) on one thread
  (`signatures.h:140`).
- Go 1.27, CGO off, no new module. C++20, no new library.
- No schema change and no epoch bump. Every cached vector is re-embedded once, because `ModelIDFor` carries the
  helper's digest. `feov-ocr` links the same frame code, so its digest moves too, and what is cached under it is made
  once more. The frame format and `kVersion` do not change.

### 2. The name, and the two files

`<user cache>/feov/helpers/<16 hex>` with the endings below. The hex is a truncated sha256 over: the helper's name;
the host name; the target; the compiled digest and asset sha256s; the resolved path, size and modification time of the
executable and of each asset. Two installs, a universe, a rebuild and another host on the same network home never
share a name, and a file replaced on disk is a new name, so **the first command after a correction reaches a new
helper**.

| File | What it is | Without it |
|---|---|---|
| `.sock` | the socket: rendezvous and queue | no sharing |
| `.lock` | locked (`flock`) by whoever holds the name: the starting command, then its helper. Never written. The helper sets its modification time each time it begins a command's turn | without the lock, 16 commands start 16 helpers. Without the time, a waiting command cannot tell a long queue from a frozen helper. **Whoever holds it compares the file it holds with the file at the path**: if they differ, the name has been given to another |

The name is computed once per command. The files hold nothing else, and those of an old build stay behind as empty
files. No command ever judges a helper by what another command's helper left: why a start failed is known to the
command that started it, from its own child's exit and stderr, and to nobody else.

**What stays from `eb64207ba`, and what goes.** Stay: a name per user, install, digest and target; the 0700 directory;
the lock, now held by the helper itself and never read for content; the idle exit; the watchdog thread. Go, each
because nothing breaks without it: the lock record (process id, state, reason), since the kernel frees the lock and
the socket when the holder dies; the published `ready`, `refused` and `exiting` states, since a waiter is already in
the queue and sees its connection close; the shared queue in the helper, since the backlog is one; per-key log and
capture files, since each command passes its own open file; stopping by recorded process id, since removing the socket
ends a helper; the `helper-socket` error, since §II.4 answers; the `LIFETIME` file.

### 3. Every state, who ends it, and what the waiting commands do

The helper has one timer thread, started before the hash and the load. Every 0.5 s it exits the process when: a load
or a turn has run past its bound (15 s for `feov-embed`, plus 1 s so that the command's own deadline comes first); it
is idle and has answered no op for 10 minutes; or the lock it was given is not the file at `.lock`'s path. The bounds
count only the time the process was running: a gap over one second between two looks extends the bound that was
running when the gap began, and no bound set after it: a turn that begins as a frozen process thaws gets its 15 s and
not the frozen time as well. It compares the
lock before it loads as well. It looks at the clock before it looks at the disk. A handshake alone, a refused op, a
closed connection or a silent one never extends the idle time. A turn runs from the handshake's answer to the op's
answer.

| State of the helper | Ended by | Bound | The command being served | Commands waiting |
|---|---|---|---|---|
| None; the starter died before starting it | the kernel frees lock and socket | at once | — | the first to take the lock starts one |
| Starting, healthy | — | about 0.35 s | — | wait in the queue |
| Starting, hung | its timer, which first writes why | 16 s | — | its starter reports it; the others reconnect, and after 40 s without a turn report too |
| Starting, refuses its model or crashes | itself | at once | — | its starter reports it (a crash by signal: at the second); the others reconnect and start their own, each then knowing its own reason |
| Answers another source digest | itself, after the first handshake | at once | reports `helper-digest-mismatch` | the next starts it again and reports the same |
| Idle | its timer | 10 min | — | — |
| Serving | — | one turn | is answered | wait in the queue |
| Serving, hung | its timer | 16 s | reports `helper-deadline` at 15 s | reconnect; the first starts a new one |
| Dies while serving | the kernel | at once | sends once more | reconnect |
| A client connects and says nothing | the helper drops it | 5 s | — | wait; four such in a row look frozen, and are replaced |
| Files replaced | its timer, as idle | 10 min after its last use | is answered | new commands use a new name |
| Directory or lock file deleted, or replaced by another command | its timer | 0.5 s | is lost, sends once more | reconnect at once; a new one is started |
| Socket file alone deleted | as frozen | 17 s | is answered | find no listener and a held lock; then as frozen |
| Frozen (stopped, a frozen cgroup, a stalled disk) | a waiting command removes the socket and the lock file; the old helper exits when it runs again | 17 s without a turn | reports `helper-deadline` at 15 s | the first starts a new one, the others move to it at once |
| Frozen, nobody waiting | itself: when it runs again it goes on, or leaves if its idle time has passed | — | is answered, if it was frozen with it | a later command waits 17 s, then as above |

The served command cannot tell a frozen helper from a text that takes for ever, so it does not repeat either.

**The rules of a waiting command.** They are the whole of the client's logic, for one request; every counter and clock
starts again with the next request. "Progress" is a change in `.lock`: the command looks at it four times a second and
notes on its own clock when it changed. It compares no file time with any clock, so a stepped system clock does no
harm. A gap between two looks counts for at most half a second, so a command that was itself suspended does not blame
the helper for its own absence. Sending never holds up looking: a request larger than the socket's buffer is written
beside it.

1. *No listener:* try the lock. Taken, and still the file at the path: remove the old socket, listen, start the
   helper. Otherwise: try again in 3 ms. A command whose own helper has ended applies rule 3 to it before it starts
   another.
2. *Queue full* (over the system's limit: 4,096 on Linux, 128 on macOS, where it reads as "no listener" with the lock
   held): try again.
3. *Connection closed before the turn:* if it is this command's own helper that ended (its exit is waited for up to
   100 ms), before it had loaded, and while the lock it was given was still the file at the path (the command keeps
   a second descriptor of that file until this child's end is judged, so its inode number cannot be reused; it comes
   from an `open` of its own, checked to be the locked file, because a `dup` would keep the lock held), the start
   failed: report `helper-crashed` with its exit and stderr, at once if it exited, at the second time if a signal
   ended it (an outside kill during a load is no reason to fail). In every other case it is another command's crash,
   or a helper that left because the name was taken from it: wait 25 ms, so that a command whose request was lost
   starts first, and reconnect.
4. *Closed during the turn:* send once more. Report `helper-crashed`, with this command's own capture, when it is lost
   again on a helper this command started, or a third time on any. A helper that another command started can die for
   that command's reasons (§II.6); one's own cannot.
5. *17 s without progress:* the helper is not running, since its own timer would have ended it. Remove `.sock` and
   `.lock` and start again. The commands that waited reach this at about the same moment, so the removal is one step
   under a lock on the directory, and only while `.lock` is still the file this command was watching: a late one
   would otherwise take the name from the replacement. The 17 s, not the 40, start again when a connection of its own is closed, since that
   helper has gone, and when it starts a helper itself. *`.lock` is gone or is another file:* another command has just
   done that; reconnect at once.
6. *40 s without any command's turn beginning:* report `helper-deadline`, "no helper has begun a command's turn". A
   new `.lock` file is not a turn, even one that reuses the old one's inode number. This bounds every retry above,
   because the retries themselves are not progress.
   While turns go on there is no limit on waiting; one would fail the last of a long queue.
7. *Its turn:* 15 s, then `helper-deadline`.

The 17 and 40 s follow from the declared turn bound of 15 s: 2 s more, and twice that plus 6.

**What can go wrong on the command's own side** is never read as the helper's end:

| Where | Result |
|---|---|
| Its capture file cannot be made; the directory, lock, socket or child cannot be made; connecting or passing the descriptor is refused for any reason but a closed or absent listener | not shareable here: a private child (§II.4), whose own errors are today's |
| Sending is cut off because the helper has gone | rule 3 or 4 |
| An answer that breaks the frame format, or whose version, id, op, status or field count is wrong | `helper-protocol`, at once, by the same checks as the private child (`client.go:374`) |
| Another source digest in the handshake | `helper-digest-mismatch`, at once |
| The request is over the frame's bounds | `ErrRequestTooLarge`, before connecting |

**The memory bound.** One helper per name: 251 MB resident, 264 MB at its highest. More than one is loaded only: while
an old build is still in use after an update, and for 10 minutes after (P3); while a frozen one is still frozen; for
up to 0.5 s after its lock file is deleted or replaced; where two different installs are in use; and where sharing is
impossible (§II.4).

**One bad request.** A text that crashes the helper crashes it twice, usually, and at most three times. Measured with
six commands embedding beside it: the bad one failed after 0.66 s with its own stderr; the six answered. With one
every 1.2 s, 12 commands searching without pause were answered 365 times, 0 failures, median 1.1 s.

### 4. Where a helper cannot be shared

A command uses a private child, exactly as today, when no shared helper is possible **for it**: Windows until Part C;
the socket path is over the system's limit (107 bytes on Linux, 103 on macOS); the cache directory cannot be made or
written; the sandbox or the system refuses sockets or the lock; a path holds a newline; or a `NATIVE_HELPER_*`
variable is set (developers, tests, the off switch). A busy, slow or failing helper is never one of these. `setup`
prints which it is: `available`, or `available; not shared: <why>`. The command then keeps its private child to its
end. Measured: a path over the limit 435 ms and an unwritable directory 438 ms, both answered. The private child is
existing code that tests, developer tools and the off switch need anyway; it is not a bridge to something else.

### 5. Who can reach it (P6, accepted)

- **Another local user** cannot: the directory is 0700 and set so at each start. Root is out of scope. Unmeasured:
  this machine has no second account.
- **A crafted model file.** The helper hashes the model's bytes and compares them with the sha256 compiled into
  `feov-record` before anything parses them, so a file swapped on disk is refused. A model that was crafted before it
  was published and pinned remains a risk. Such code would have the user's own rights, as with a helper per command.
  What sharing adds is reach: it sees the token ids of the texts of every later command of this user, in every
  project, and can return false vectors for them. The time limits bind a helper that runs its own code; code that has
  taken it over can ignore them.
- **Another process of the same user**, one a harness has sandboxed but let write the cache included, can take the
  name and return false vectors, or never answer. Callers keep vectors in the run's vector cache, so a false one
  outlives it. A silent impostor costs a command 17 s, or its answer after 40 s if it comes back. It could already
  replace the helper's file or edit the cached vectors, unless its sandbox stops that.
- A command passes the file its stderr goes to as an open descriptor, never as a path, so nothing a client sends names
  a file for the helper to open.

### 6. Does a helper outlive its command? (measured with this start path)

| Where the first command ran | Survives the call | Survives the client |
|---|---|---|
| Claude Code Bash, in a subagent under Remote Control | yes | — |
| `claude -p`, two Bash calls | yes (389 ms, then 35, same process) | yes (36 ms) |
| Antigravity 1.6.4, `agy -p`, two command calls | yes (389 ms, then 33) | yes (37 ms) |
| A systemd service that ends (measured with a stand-in process) | — | no: its cgroup is killed |

- The helper keeps what the command that started it had: its cgroup (its memory counts there, it is frozen with it,
  and it ends with it), its sandbox, its priority, its limits and the CPUs it may use. A helper started by a command
  confined to one CPU serves everybody at one core's speed until it leaves. Accepted: the answers are the same, and 10
  idle minutes end it. Reversed by: a harness that is found to confine its commands.
- **Where the harness ends it with the call, answers are not lost.** Simulated by killing the helper whenever the
  command that started it ended: one search 390–424 ms; 16 at once 4.7–6.4 s over 41 rounds, 0 failures.
- A container's helper ends with the container. One whose first process does not collect its children keeps one dead
  process entry per helper that has left.
- Unmeasured: a home directory on a network file system, Claude Code's sandbox (`bwrap` and `socat` are not installed
  here), `agy --sandbox`, the agy daemon, a Workflow seat, containers, macOS and Windows. §V.5 says which are checked
  and when.

### 7. OCR and later models: what the shared layer allows

A helper is shared by one row in a table (name, idle time, turn bound, cores, and from Part B2 workers) and one call in its `main`. The layer
knows nothing else about it.

**`feov-ocr`, measured** (v1.78.0's binary; 24 IEEE page scans at up to 432 kB): start and handshake 14 ms; a page is
4 ops and 1.8 s, 4.2 s at most; the longest op 3.7 s. A fresh process holds 12 MB, 186 MB after 24 pages, and more
the more pages it has read: 570 MB after 78. So it is replaced after a number of pages (§B1.2, §B2.1). A second pass, and a fresh process, give the same bytes.

- **Nothing in the helper assumes one process per command.** Its engine already reads page after page. Its stderr
  capture is per process and per request, which is right as long as a process answers one request at a time.
- **One request at a time per process is wrong for OCR, and the answer is more processes on the same socket.**
  Processes that hold the same listening socket each take the next waiting request. The capture and the blame rules
  stay as they are, and a crash loses one page. One helper forks them and is alone in watching them (§B2.1). Verified with `feov-embed` on one core
  each: 1, 2, 4 and 8 processes answer 4.1, 8.1, 15.7 and 30.1 requests a second, killing one of four leaves the
  others serving, and the lock is free when the last one leaves. Several requests inside one process would need
  tesseract's and leptonica's process-wide stderr taken apart (#1715) and would lose every page in progress to one
  crash. `feov-embed` does not need it: its one process uses the cores itself.
- **What must change on the Go side** is what parallel reading needs with or without sharing: §B1.

**Choices here that a later model could collide with.** None is a promise that they fit:

| Choice | A model it does not fit |
|---|---|
| One request, one answer, each a frame of at most 64 MB | output that must stream |
| No state between requests; every request can be sent again | a conversation or a cache kept across requests |
| First come, first served | urgent requests that must pass others |
| One turn bound and one idle time per helper | ops from milliseconds to minutes in one helper |
| Assets hashed whole at every start, and read into memory | a model of several GB: tens of seconds and that much memory per start |
| More processes hold more copies | several requests at once over one large model |
| CPU cores alone are shared out | a GPU |

## III. Proposed Changes (the spec)

```text
plugins/frank-exchange-of-views/
  native/frame/frame.h, frame.cpp                [MODIFY] share(), the shared serving loop, the timer
  native/feov-embed/main.cpp, signatures.h       [MODIFY] one call; the interpreter's core count
  native/feov-embed/convert/probe.cpp            [MODIFY] passes one core
  tools/cmd/feov-record/main.go                  [MODIFY] one call
  tools/internal/nativehelper/shared.go          [NEW] the table, the name, §II.3's rules
  tools/internal/nativehelper/start_unix.go      [NEW] lock, listen, start, passing a descriptor
  tools/internal/nativehelper/start_windows.go   [NEW] "not shared on Windows"
  tools/internal/nativehelper/client.go          [MODIFY] Do and Start choose shared or private
  tools/internal/nativehelper/errors.go          [MODIFY] comments and one printed word (A.7)
  tools/internal/nativehelper/sharetest/         [NEW] a test's helper directory and its leak check
  tools/internal/vecembed/vecembed.go            [MODIFY] one text per request
  tools/internal/setup/run.go                    [MODIFY] the preflight line
  tools/internal/testbuild/testbuild.go          [MODIFY] the sandbox holds the user cache too
  tools/internal/{nativehelper,vecembed,seatprobe}/  [NEW, MODIFY] tests
.github/workflows/hooks.yml                      [MODIFY] must-pass names
plugins/frank-exchange-of-views/README.md        [MODIFY] the helper that stays, and the off switch
docs/local-development.md                        [MODIFY] see, turn off and end a shared helper
```

### Part A: `feov-embed` on Linux and macOS (one PR; about 480 lines of product code in the prototype, and its tests)

#### A.1 `native/frame`: the shared helper

- `bool feov::frame::share(std::string* err)`: called by a helper right after `claim`, before it reads or opens
  anything. `NATIVE_HELPER_SERVE` unset: it returns true and the helper is a private child, as today. Set, the value
  is two lines: `<idle ms> <turn ms> <cores> <digest>`, and the lock's path; malformed, it
  returns false with the reason. The listening socket is descriptor 3 and the locked file 4. It closes every other
  descriptor above 2 but the frame's (a shell's lock or pipe must not outlive the call; measured with a `flock` on 9),
  ignores `SIGPIPE`, exits if descriptor 4 is not the file at the lock's path (`fstat` against `stat`), and starts the
  timer (§II.3), which repeats that comparison. The socket headers, `recvmsg` and `<thread>` are inside `#ifndef
  _WIN32`, since `feov-ocr` and the fuzz target link the same file on Windows. On Windows it returns false when the
  variable is set.
- `int feov::frame::cores()`: the granted number, 1 for a private child.
- `serve`: for a shared helper, write the line `ready` to stderr, point 1 and 2 at the null device, and for ever:
  accept; give the connection 5 s per read and write; read the handshake with `recvmsg`, taking the capture's
  descriptor beside it; answer it with the source digest; set `.lock`'s time; exit if the digest is not the one in
  `NATIVE_HELPER_SERVE`; read one request; run it under `Capture` over that descriptor; answer; close. An op answered
  `ok` moves the idle time. A connection that breaks any step is closed and costs only itself. Without a descriptor
  the helper uses its own temporary file. The last line `ready` in a child's stderr is how its starter knows that it
  had loaded.
- The timer, before it ends a load that ran too long, writes `the start ran past <n> ms` to stderr.
- `answer`: the switch over ops is taken out of today's `serve` and used by both loops.
- The deadline, the idle flag and the last-answer time are atomics; the loop writes them and the timer reads them.

#### A.2 `feov-embed`

- `frame::share` after `claim`. `signatures.h` takes the core count as a parameter: `main.cpp` passes
  `frame::cores()`, and `convert/probe.cpp`, which links without `frame.cpp`, passes 1. The model check, the refusals
  and the arguments do not change: a refusal still writes its reason and exits 1, and the reason lands in its
  starter's file.


#### A.3 The Go client

- `nativehelper.ShareHelpers()` turns sharing on for the process. **`cmd/feov-record/main.go` is its only product
  caller**, so no test binary and no developer tool shares.
- The table in `shared.go`: `"feov-embed": {Idle: 10 * time.Minute, Turn: 15 * time.Second, Cores: min(8, max(1,
  GOMAXPROCS/2))}`. A helper with no row uses a private child.
- `Do` on a shared helper runs §II.3's rules, one connection per request. It writes the handshake, with its capture
  file (a temporary file already unlinked, made before it connects) as an `SCM_RIGHTS` descriptor, and the request at
  once, without waiting for the handshake's answer. `exchange`'s frame checks move into one function that both paths
  call, and the digest is checked before the result is believed.
- An error of a failed start carries what a private child's does: the exit status in `Exit`, the stderr, and
  `Handshake` set, which `IsAbsent` and `setup`'s line read. One of a lost turn says `ended` in `Exit`, since only the
  starter learns the status.
- A shared client latches what a private one does: a failed start of its own child and a digest mismatch are returned
  again by every later call of that process. A lost turn, a deadline and rule 6's are not latched.
- `Start` on a shared helper is a turn with a handshake and no request.
- `Close` does nothing to a shared helper. `Running` reports whether a turn has succeeded.
- `start_unix.go`: create the directory 0700; open and `flock` `.lock` without waiting (`EWOULDBLOCK` is "held"; any
  other error is §II.4); compare it with the file at the path; open the path a second
  time and check that it is the locked file (rule 3); remove `.sock`; listen, without unlinking on close;
  start the helper in a new session, working directory `/`, stdin and stdout null, stderr an unlinked temporary file
  this command keeps open, descriptors 3 and 4, environment P4(a); close its own copies. A goroutine waits for the
  child, so a long-lived caller leaves no zombie and knows when its own helper died.
- `flock` and `SCM_RIGHTS` do not compile on Windows, so both are in `start_unix.go`; `shared.go` calls them through
  functions that `start_windows.go` answers with "not shared on Windows".
- Every error of making the directory, the lock, the socket or the start is §II.4: the command goes on with a private
  child, whose own errors are today's.

#### A.4 `vecembed`

`BatchSize` goes; `Embed` sends one text per request. `TestEveryEmbedOpFitsTheDeadline` sends one text of `MaxIDs` and
holds it, and the start, to a quarter of the 15 s turn.

#### A.5 `setup`

After a helper answers: `available`, or `available; not shared: <why>` when the client had sharing on and could not
(§II.4).

#### A.6 Tests

**E7, three layers.** (1) `TestOnlyFeovRecordShares` parses every Go file of the module and requires exactly two calls
of `ShareHelpers`: `cmd/feov-record`'s and `sharetest`'s; any other number fails. (2) A built `feov-record` in a test
runs under `testbuild.Main`'s temporary `HOME`. `testbuild.sandboxHome` moves `HOME` (`USERPROFILE`) alone today,
while `os.UserCacheDir` reads `XDG_CACHE_HOME` first on Linux and `LocalAppData` on Windows, so it also points those
at the sandbox home's own default (`.cache`, `AppData\Local`), after `testhome.New` has pinned `GOCACHE` and
`GOMODCACHE`; `TestTheSandboxHoldsTheUserCache` sets both to a sentinel and requires it untouched. (3) A test that
shares calls `sharetest.Home(t, limits)`, the one way to turn sharing on in a test. It makes a short directory (a
macOS `t.TempDir()` is over the socket limit), points `HOME` and `XDG_CACHE_HOME` at it, unsets every
`NATIVE_HELPER_*`, and sets the limits a test needs. Its cleanup renames `feov/helpers` and takes each `.lock` in it
within 5 s, failing by name: a lock that can be taken is a helper that is gone. A helper whose lock is no longer in
the directory is not seen that way, so in a sharing test the client also lists every child it starts, and the cleanup
kills each of them and waits, 5 s at most, for its end: a stopped helper's own timer cannot run. It fails when it saw
no `.lock`, unless the test says none may appear, so a check that
would match nothing is red.

In `native-run` (`NATIVE_RUN_MUST_PASS_LINUX` gains a sibling `NATIVE_RUN_MUST_PASS_UNIX`, applied on both systems).
The tests are in files that do not compile on Windows until Part C. Each finds the built helper with `Require`, copies
it and its model beside a stand-in executable, and calls `sharetest.Home`. In `vecembed` unless the table says
otherwise. A test signals only a client's own child, or a process the test itself started
(`TestAFreezeIsNotAHang`'s starter, with that starter's child).

| Test | Holds |
|---|---|
| `TestASecondCommandReusesTheHelper` (`seatprobe`; a release layout and a built `feov-record`) | E1, E2. After the first search the model's bytes are changed under the same size and time: the second still answers, which only the loaded helper can do. Then the time changes: the search is refused with both sha256s. Then the right bytes return: it answers |
| `TestSixteenColdStartsMakeOne` | E1: 16 clients at once; one start is counted (the clients report starts), and all answer |
| `TestAReplacedHelperFinishesItsCommand` | E2, P3: the executable is replaced between two requests of one client: both are answered by the old process, and a new client starts another |
| `TestAFailedStartIsReported` | E3, E5: a refused model with 16 clients waiting: all report the reason and an exit status; no `.lock` is held |
| `TestAHungStartEnds` | E3: a start whose model is a FIFO nobody writes, 8 clients waiting: its starter reports what the timer wrote, and all have reported within the 40 s rule's (shortened) time |
| `TestAStuckTurnEnds`, `TestAnIdleHelperEnds` | E3, with short limits |
| `TestALostNameEndsAStart` | E1, E3, E4: during a load held past the timer's first look (a FIFO fed late), the directory is deleted, and in a second case the helper is stopped, displaced and continued: each time the starter answers and one listed child is left |
| `TestAFreezeIsNotAHang` | §II.3: helper and starter are both stopped during a held load for longer than the bound, then continued: the same helper answers. The starter is the test binary run again as a process of its own, which prints its child's id, so that the test can stop both; the test kills both in its cleanup, since the in-process list does not hold that child |
| `TestAThawGivesNoExtraTurn` | §II.3: an idle helper is stopped for longer than the bound and continued with a request that hangs (`selftest-sleep`): the turn ends at its own bound, not at the bound plus the frozen time |
| `TestARecreatedLockIsNotAFailedStart` | §II.3, rule 3: the starter's helper has ended after its name was taken, and `.lock` has been deleted and created again before the starter looks (a hook holds the look): the starter answers from another helper and reports no failed start. Run in the user's cache filesystem; ext4 reused the number in 200 of 200 tries without the second descriptor, and in none with it |
| `TestANameTakenBeforeTheFirstLook` | E1: the files are replaced between listening and starting the child, and in a second case between taking the lock and listening (two hooks in `start_unix.go` the test sets): all clients answer and one listed child is left |
| `TestAnotherBuildLeaves` | E2, E3: a client with another compiled digest reports `helper-digest-mismatch`, and its child has ended |
| `TestOnlyAnAnswerKeepsAHelper` | §II.3: handshakes, refused embeds and a silent connection, each repeated, do not carry it past the idle limit |
| `TestALongQueueIsNotFrozen` | §II.3: a queue three times longer than the bound displaces nobody |
| `TestAFrozenHelperIsReplaced` | §II.3: the test stops the child it started while it serves one client, 16 waiting: the served one reports `helper-deadline`, the 16 answer after one start, and are not held a second time. Continued while its replacement loads, the old one leaves and nobody counts that as a failed start |
| `TestAHelperKilledWhileLoading`, `TestAHelperKilledWhileServing` | E4, with 16 clients waiting |
| `TestTheStarterTakesItsHelperWithIt` | §II.6: each client's own child is killed when it closes; 16 clients all answer |
| `TestABadRequestFailsAlone` | E4, E5: one client's request ends the helper each time (`selftest-sleep`, and the test kills its own child during it); six others answer |
| `TestASearchWaitsForTexts` | E6: 15 clients embedding 50 texts each: requests answered between a search's arrival and its turn are at most 15, counted by the test, not timed |
| `TestAStreamOfBadRequests` | E4: 10 clients whose request ends the helper, one after another, beside 8 that embed: all of the 8 answer, though a new start is under way each time an old helper's queue closes |
| `TestCoresDoNotChangeTheBytes` | E9: `testdata`'s texts at each of 1 to 8 cores |
| `TestNothingInheritedIsHeld` | a client started with an extra inheritable pipe: the pipe reads EOF when it ends |

*Go*, with a listener and a lock held by the test, speaking `frame.go`'s codec: `TestTheWaitingRules` (the seven rules
of §II.3: among them a queue closed while another command's start is under way; a helper that closes every connection
before its handshake, which must end at rule 6 and not loop; `.lock` replaced under a waiting client, in one case
by a file with the same inode number; a request larger
than the socket's buffer and a listener that never reads; a client whose clock jumps; a child that has ended before
its starter connects), `TestTheCommandsOwnFailures` (every row of §II.3's second table),
`TestTheNameMovesWithEachInput`, `TestWhereAHelperCannotBeShared` (E10: each row of §II.4 ends in a private child that
answers, and in `setup`'s words), `TestTheHelperEnvironment` (a caller with `FEOV_RUN` and a token starts a child that
has neither), `TestTheUsersDirectoryIsPrivate`.

#### A.7 Text

Every comment and printed string that says who owns, ends or retries a helper becomes true of both kinds:
`client.go:1-14`, `:46`, `:77`, `:226` (`Start`), `:314` (`Do`), `:342` (`Close`), `:354` (`Running`); `errors.go`'s
`ErrCrashed`, `ErrDeadline`, `ErrRequestTooLarge`, `Error.Stderr` and `Error.Handshake` comments, and the printed
"over the deadline; killed" ("ended");
`frame.h:12-15`, `:83`, `:90`, `:111`; `main.cpp:1-6`; `signatures.h:136`; `vecembed.go:89`, `:95`;
`vecembed/testdata/README.md`'s one-thread sentence, which stays true of S6. `docs/local-development.md` gains how to
see, turn off (`NATIVE_HELPER_SHARE=off`; any value does, `on` too) and end a shared helper (delete `feov/helpers` in
the user cache), that a rebuild over a live install must rename the helper into place because Linux refuses to
overwrite a running program (`native/feov-embed/build.sh:251` copies, and
`native/build.sh:345` for `feov-ocr`), and that macOS and Windows are unmeasured until §V.
`plugins/frank-exchange-of-views/README.md`, which ships, gains one paragraph: a helper of about 250 MB stays loaded
for 10 minutes after the last search, and `NATIVE_HELPER_SHARE=off` turns that off. Also `plans/native-helpers.md`'s
status note, and `plans/README.md`'s row.

### Part B: `feov-ocr`, and a document's pages read in parallel (two PRs, B1 then B2; B1 closes #1715)

Line numbers and the census are against main at `fe608c43d`, which holds Part A. Measured on this machine with a
prototype of both steps (`~/.claude/scratch/persistent-2007/partB/`, results in its `RESULTS.md`): 24 and 78 page
scans of IEEE 1012, from one PDF, through `ReadScanned`.

**The two steps are separate because the speed does not come from sharing.** A page is read in parallel when a command
has several children, and `feov-ocr` starts in 14 ms, so a command can start its own. **B1** does that on every
target, in Go alone. **B2** gives those same requests to one shared helper that serves four at a time; what it adds is
one limit for the whole machine. Whether B2 is built is P7 (§I.4).

| 24 pages, seconds from opening the PDF to the record | 1 at once | 2 | 3 | 4 | 6 | 8 |
|---|---:|---:|---:|---:|---:|---:|
| 16 CPUs (8 cores) | 53.5 | 27.5 | 19.4 | 15.2 | 11.5 | 10.0 |
| 4 CPUs, 4 cores | 53.7 | 27.5 | — | 15.1 | — | — |
| 4 CPUs, 2 cores | 53.5 | 28.4 | — | 21.6 | — | — |
| 2 CPUs, 2 cores | 53.5 | 27.5 | — | 27.6 | — | — |
| 2 CPUs, 1 core | 53.7 | 41.2 | — | 41.4 | — | — |

Two rounds, within 0.2 s of each other, with a shared helper. §B1.3's render ahead, added after this table, takes 4 at
once from 15.2 to 14.1 s, and private children are as fast (14.1 s; 27.5 s for two on 2 CPUs). Every arm wrote the
same bytes: the text, and the 76 page files (readings, engine logs, word boxes). Rendering a page takes 0.24 s on the
one PDFium instance, against 2.0 s of reading, so beyond 8 at once rendering is the limit. 78 pages take 203 s one at
a time and 54 s four at a time.

| Several documents at once | A shared helper, 4 at a time (B2) | 4 private children each (B1) |
|---|---:|---:|
| 1 document of 24 pages, 16 CPUs | 14.1 s | 14.1 s |
| 2 documents of 24 pages, 16 CPUs | 25–26 s, 580 MB | **15–16 s**, 890 MB |
| 4 documents, 16 CPUs | 50 s, 830 MB | **22–23 s**, 1,750 MB |
| 2 documents, 4 CPUs | 28 s, 400 MB | 28 s, 700 MB |
| 4 documents, 4 CPUs | 55 s, 480 MB | 55 s, 1,370 MB |
| 1 document of 78 pages (today: 203 s, 570 MB) | 54 s, 680 MB | 54 s, 760 MB |
| 1 page, while another command reads 78 pages | 2.5–3.4 s | 2.4 s |

The memory is the largest sum of `Pss` over the helpers' processes; the rows of 2 and 4 documents were measured before
§B2.1's replacement of workers, which can only lower the shared column. Every document of a row ends within 6 % of the
others in it, so neither form favours one command.

B1 is complete alone, and B2 needs no change to B1's page loop.

### Part B1: pages in parallel, with private children (Go only, all five targets)

```text
plugins/frank-exchange-of-views/tools/
  internal/tessocr/client.go                     [MODIFY] an engine has its own client and its own diagnostics; AtOnce
  internal/tessocr/page.go                       [MODIFY] ReadPage; four calls become methods
  internal/fetchcache/pageread.go                [MODIFY] the pool of engines; readPages, used by both loops
  internal/fetchcache/readscanned.go             [MODIFY] renderAndReadPages calls it
  internal/cli/ocr.go                            [MODIFY] one phrase of `ocr read --help`
  tests in tessocr, fetchcache and cli           [NEW, MODIFY] §B1.5
.github/workflows/hooks.yml                      [MODIFY] must-pass names; one comment
```

#### B1.1 `tessocr`: one engine reads one page at a time

- `New` makes the engine's own `nativehelper.Client`. The package's one client (`getClient`, `resetDefaultClient`,
  `defaultClient`) goes. A `Client` answers one request at a time and stays so: several requests in flight are several
  clients, which is what makes private children parallel with no change to `nativehelper`.
- `DetectGrid`, `InkFraction`, `GridLines` and `RepairedRules` become methods of `Engine`. They are functions on the
  package's client today.
- The diagnostics collector is a buffer in the `Engine`. Each op appends its response's stderr to it, and `ReadPage`
  empties it first and puts it in the result. The package variable, its mutex, `recordDiag` and `captureDiagnostics`
  go. An engine is used by one goroutine at a time, so a page's log holds that page's lines alone, in the order of its
  ops.
- `tessocr.AtOnce()` is `min(4, GOMAXPROCS)`: how many pages a command reads at once.

#### B1.2 `fetchcache`: the pool that replaces the mutex

`PageEngine` gains `AtOnce() int`: how many `ReadPage` calls may run at once. `TessocrPageEngine` has that many
places; `ReadPage` waits for one, takes the engine that was put back last, or makes one when none is free, and puts it
back. A child is started only when a page needs it, so a one-page document starts one, and pages read one after
another use one. The test fakes return 1 and keep their meaning: the nth call is page n.

`PageEngine` gains `Close()` too, and `readPages` calls it at its end: it closes the engines that are free. The
children then end with the document, not with the command, and leave no temporary directory (`client.go:508` makes one
for each, and today nothing closes the page engine). An engine asked for after that is made again.

**An engine is closed after 25 pages and its place gets a new one.** What a process holds grows with the pages it has
read, by about 4 MB each: 24 pages leave it at 190 MB, and today's one child holds 570 MB after 78. A new child costs
14 ms, so 25 pages keep each at about 200 MB whatever the length of the document. The readings are the same.

#### B1.3 `fetchcache`: one loop for both readers

`readPages(run, sha, n, page)` in `pageread.go` replaces the loops of `renderAndReadPages` and `ReadRenderedPages`.
`page` returns one page's image and resolution: it renders it for a fetch and reads the file for `ocr read`.

1. The calling goroutine makes the images, in page order, one at a time. PDFium has one instance and it stays on this
   goroutine.
2. It makes the next image, then waits for a free place, then starts a goroutine that runs `readPageStep` for the
   page. Making the image before waiting saves 7 % (15.2 to 14.1 s).
3. At most `AtOnce` images are being read and one more is ready. The largest of the 24 is 432 kB. One raster exists at
   a time (#671).
4. `readPageStep` does not change: evidence, then text, then receipt, for its own page. Pages finish in any order;
   nothing reads one page's files for another's.
5. When all have ended, results are put together in page order: render hashes, page rows, text. The assembled text and
   the record are written last, as today.

**When a page fails.** No further page is started. Those being read are finished and keep their text and receipt,
which the next attempt uses. The error returned is that of the lowest page that failed. It is the error the serial
loop would return: pages start in order, so every page below a failed one has been started and is waited for. A page
that cannot be rendered is such a failure too. No record and no assembled text are written.

**Cancellation.** No caller has a context that can end: `feov-record` runs on the background context, and an interrupt
ends the process. So `readPages` takes none. An interrupted command leaves the receipts written so far; its private
children see stdin close and leave after the op they are in.

**A crash.** A panic in a page's goroutine ends the command with its trace, as today (`SetCrashOutput`, #1598). A
crash of a child fails its page as above, with that child's stderr.

#### B1.4 Where a private child is used

Always, in B1. In B2: Windows, `NATIVE_HELPER_*` set, and every case of §II.4. **There a command has up to `AtOnce`
children**, not one: the pool gives this without any code, and one child would need a rule of its own to withhold it.
Each ends with the document (§B1.2).

#### B1.5 Tests

*Go*, with a fake engine whose `AtOnce` is 4 and which knows a page by its image's bytes:

| Test | Holds |
|---|---|
| `TestPagesAreReadAtOnce` | 12 pages, on both readers: a call waits until 4 are in progress, so the test ends only if they are; more than 4 at any time fails it; at most one image beyond those is made |
| `TestPagesComeBackInPageOrder` | later pages finish first: the record's rows and render hashes and the assembled text are in page order, and equal those of the same document read with `AtOnce` 1 |
| `TestAFailingPageKeepsTheOthers` | page 4 fails, then page 2, while 3 is read: the error names page 2, page 3 has a text and a receipt, page 5 is not read, no record and no assembled text exist, and a second attempt reads only what has no receipt |
| `TestAnEngineIsReplacedAfterItsPages` | (with a stand-in helper) 60 pages one after another: three children, all of them ended when `Close` returns, and no temporary directory left |
| `TestTheErrorIsTheLowestPages` | a page that fails to render while a lower one is being read and then fails: the lower page's error is returned |

In `native-run`, on every target:

| Test | Holds |
|---|---|
| `TestDiagnosticsStayWithTheirPage` (`tessocr`) | two engines read `gridcrop.png` and a page with another log at once, 5 times each: every result's `Diagnostics` is what that page gives alone |
| `TestCorpusGoldens` | unchanged in its text. Its pages run in parallel already and now reach 4 children, so the 65 goldens hold byte identity under parallel reading. The comment that names the mutex changes |
| `TestReadPageCapturesDiagnosticsAndEvidence` | unchanged but for its comment |

Every test of the four former functions calls them on an engine (`engine_test.go`, `engine_stub_test.go`,
`deadline_test.go`). `identity_test.go` and `stubbuild_test.go` lose `resetDefaultClient` and `getClient`; the first
makes its control's client with `New`. `TestARecoveredPanicLeavesStderrRestored` goes with the collector it holds. The
fake engines (`fakeEngine`, `collapsingEngine`, `stubCLIEngine`) gain `AtOnce` and a `Close` that does nothing. `go
test -race` runs on `fetchcache` and `tessocr` before the PR opens.

#### B1.6 Text

- `pageread.go:50-66` (the engine, its mutex); `readscanned.go:25-37`, `:61` and `:126-150`, which say one page is held
  at a time; `corpus_test.go:73-76`; `.github/workflows/hooks.yml:725-727`, which tells a reader that the engine
  serializes every read; the status note of `plans/native-helpers.md`, whose `:218`, `:340` and `:1212` say one engine
  behind a mutex.
- `cli/ocr.go:245`, "one page at a time from that page's own resolution", becomes "each page at its own resolution" and
  moves one line of `difftest`'s `manual` golden.
- The identity of the engine moves, because it hashes the package's source, so every golden changes on line 1 and an
  open run reads its scans once more.

### Part B2: `feov-ocr` on the shared layer (Linux and macOS; if P7 is ruled (a))

```text
native/frame/frame.h, frame.cpp                  [MODIFY] a helper with several processes; the timer; the load's bound
native/feov-ocr/main.cpp                         [MODIFY] claim and share before the engine is made
native/feov-ocr/shim.h, shim.cpp                 [MODIFY] tessocr_diag_begin and tessocr_diag_end, which nothing calls, go
tools/internal/nativehelper/shared.go            [MODIFY] the row; Workers; rule 5's bound; a served command sees a freeze
tools/internal/nativehelper/start_unix.go        [MODIFY] one more number in NATIVE_HELPER_SERVE
tools/internal/tessocr/                          [MODIFY] AtOnce reads the row; the tests of a shared pool
tools/internal/{fetchcache,setup}/               [NEW, MODIFY] tests
.github/workflows/hooks.yml, docs, README        [MODIFY] must-pass names; text
```

#### B2.1 One helper, several processes

**The starter starts one child, exactly as Part A does.** The child loads the engine once, writes `ready`, and forks
its workers. The first process is the helper; it answers nothing itself. Each worker accepts connections from the same
socket and serves them one at a time with Part A's loop, so the capture, the frame and the blame rules hold in each.
Workers that wait in `accept` are given connections in the order they arrive.

- The table gains `Workers`: how many processes the helper forks to answer requests. **0 means it forks none and
  answers itself**: `feov-embed`, which so has the process it has today. `feov-ocr` has at least 1, so on a machine
  with one CPU, too, a worker answers and is replaced, and no process of `feov-ocr` answers more than 100 requests.
  `NATIVE_HELPER_SERVE`'s first line becomes `<idle ms> <turn ms> <cores> <workers> <digest>`.
- `turns` (one place per worker, and one for the helper's own load or, with no workers, its turns) and `answered` are
  in memory the helper shares with its workers (`mmap`, anonymous, shared). **The timer reads every place.** It is the
  one thing that decides anything:

  | It sees | It does |
  |---|---|
  | a worker's turn past the bound | kills that worker |
  | a worker that has ended | empties its place and forks another, within 0.5 s |
  | no turn in any place, and no op answered for the idle time | kills the workers and leaves |
  | the lock file is no longer its own | the same |
  | its load past 16 s, or past the turn's bound when that is less | writes why, and leaves |

- A worker has one duty beside serving: a thread that looks every 0.5 s whether its parent is still the helper, and
  leaves if not. A killed helper so takes its workers with it, and the lock is free when the last has gone.
- The timer is a thread during the load, as in Part A. With workers, that thread is woken, ended and joined before the
  first fork (it does not sleep its half second out: a start stays 14 ms), and the helper's only thread does the
  looking from then on, so every fork is made by a process with one thread.
- **A worker leaves after 100 requests**, between two connections, and the helper forks another: the memory rule of
  §B1.2, which matters more here, because a helper can outlive many documents. Without it four workers held 840,
  1,140, 1,490 and 1,810 MB after one, two, three and four documents of 78 pages; with it, 410 to 480 MB, and 680 MB
  at most, at the same speed and with the same bytes. `feov-embed`, which has no workers, does not do this.
- **The helper signals only a process it has forked and not yet collected.** One thread forks, collects and signals,
  so a process id is never one that was given to another. A place with no worker, one whose fork failed included, is
  never signalled: a `kill` with 0 or −1 reaches a whole group or every process of the user.
- The load's bound is its own constant, 16 s, no longer the turn's. For `feov-embed` it is the same number.

**Why one parent and not four children of the command**, which is less native code. Four children with one lock cannot
be refilled: while one lives the lock is held, so no command can start another, and each ends on its own idle time.
Measured, four that serve 4 requests at once:

| | Four children | One helper with four workers |
|---|---|---|
| One is killed, then a steady stream of requests | 3 at once for as long as the stream lasts | 4 again within 0.5 s |
| One request each 1.6 s, with an idle time of 4 s | 2 left, and 2 is what the next long document gets | 4 |
| A failed start | four exits and one shared stderr to judge | Part A's: one exit, one stderr |

So the questions of a failed start keep Part A's answers: one child, one exit status, one `ready` line, one stderr
file and one second descriptor of the lock file. A worker that cannot start is a worker that has ended, and is forked
again at the next look.

#### B2.2 What changes in §II.3

Everything there holds with "the helper" read as the first process, and these are the only differences:

| State of one worker | Ended by | Bound | The command being served | Commands waiting |
|---|---|---|---|---|
| Dies while serving | the kernel; replaced by the helper | 0.5 s | sends once more, three times at most | served by the others |
| Its turn hangs, or it alone is stopped | the helper | 121 s, then replaced | reports `helper-deadline` at 120 s | served by the others, at three quarters of the speed |
| Dies or is stopped while idle | replaced; a stopped one is ended with the helper | 0.5 s; the idle time | — | served by the others |
| Is stopped between taking a connection and beginning its turn | the helper, when it leaves | none while others take turns | waits as in a queue | served by the others |

"The others" are none when `Workers` is 1: a hung turn then holds the waiting commands for the 121 s. The last row is
a stop aimed at one process within microseconds; accepted.

Two states of the processes together:

| State | What happens |
|---|---|
| The helper alone is stopped; its workers run | They go on answering (64 of 64, measured). Nothing ends a hung turn, an idle pool or a displaced one until it runs again; if a turn hangs meanwhile, or `.lock` is replaced, the commands move as rules 5 and 6 say. Accepted: it needs a stop aimed at one process |
| The helper is killed; a worker is stopped | The worker still holds the lock and the socket: the next command waits rule 5's 17 s once |

- **A turn of 120 s cannot also say when a helper is frozen.** Part A's formulas give a waiting command 122 s before
  it replaces a frozen helper and 250 s before it gives up, and the default limit of a Bash call in Claude Code is 120
  s. The turn cannot be shorter: the largest page takes 21 s on the linux-arm64 runner, and
  `TestEveryOpFitsTheDeadline` holds each op to a quarter of the 120. So **the timer sets `.lock`'s time at every look
  while a turn runs**, beside the start of each turn. The time then says "the helper is running and has work". A long
  turn so counts as progress in rule 6 too. Rule 5 becomes 17 s and rule 6 40 s for every helper: `min(turn, 15 s) + 2
  s`, and twice that plus 6. `feov-embed`'s numbers do not change.
- **Rule 7 gains one clause: a command that is being served and sees rule 5's condition, or sees `.lock` replaced, has
  lost its turn.** On rule 5's condition it goes straight to rule 5's removal: the 17 s it has just waited are not
  waited again, whether or not anyone else is waiting. On a replaced `.lock` it reconnects at once. The third such
  loss of one request is reported as `helper-deadline`, "the helper stopped or was
  replaced during this request 3 times"; it is no crash and does not count in rule 4. Rule 5's condition matters for
  `feov-ocr` alone: `feov-embed`'s 15 s come first, so its freeze still fails the one command being served (E4). A
  replaced `.lock` is the same for both.
- **A try that is given up while its helper may still live leaves its capture file to that helper: the next try gets a new
  one.** This is so after a loss under rule 7's clause and after rule 5's removal, where the old helper may hold the
  waiting connection. The open file is shared with its offset, so an old process that runs again would cut or mix the
  new one's lines. After rules 3 and 4 the connection has closed and the file is used again, as in Part A.
- Rule 4 does not change. The helper that a command started does not end when a worker does, so a request that ends
  its worker each time is reported at the third loss: `helper-crashed`, with this command's own capture. The detail
  says "a process of the helper ended during this request 3 times".
- `helper-digest-mismatch`: the worker that answers it leaves with status 1, and so the helper must leave too, or it
  would serve another build's name until it is idle. The helper compares its own digest with the one it was given
  before it forks, and exits after the first command has been told, as in Part A: with a wrong digest it forks nothing
  and serves alone.

Measured with four workers and requests of 0.3 to 2 s:

| What was done | Result |
|---|---|
| One worker killed in its turn, 8 commands | 48 of 48 answered, 2.8 s at most |
| The helper killed; all five killed | 48 of 48; 48 of 48 |
| One worker stopped while idle | 48 of 48, 3 at once |
| One worker stopped in its turn, bound 5 s | 111 of 112; the served one reports `helper-deadline`; 4 at once again after it |
| All stopped (a frozen cgroup), 4 being served and 4 waiting, bound 120 s | 24 of 24, 23.6 s at most |
| All stopped while idle, then 8 commands | 8 of 8, 17.6 s |
| A request of 20 s with 8 commands waiting | nobody takes the helper for frozen |

#### B2.3 `feov-ocr`, the client and the row

- `main.cpp` calls `claim`, then `share`, then makes the engine. Today `claim` runs inside `serve`, after the engine
  has read its data. A refusal writes its reason and exits 1.
- The row: `"feov-ocr": {Idle: 10 * time.Second, Turn: DefaultDeadline, Cores: 1, Workers: min(4, GOMAXPROCS)}`, and
  `"feov-embed"` gets `Workers: 0`. `tessocr.AtOnce` returns the row's `Workers`, through `nativehelper.AtOnce(name)`,
  so the pages a command has in progress and the requests a helper takes are one number. A command that starts the
  helper under a smaller CPU limit sets a smaller helper for all, as §II.6 accepts for cores.
- `Close`, the latches and `Start` do not change. Each of a command's engines is a client of its own; the first to
  find no listener starts the helper, and the lock makes it one.
- **Two documents at once.** Each command has four requests in the queue at most, so they take turns, and each gets
  half. A one-page document behind a long one waits for at most four requests.
- **Memory.** A helper that has loaded holds 12 MB, which the workers share. Four workers hold 680 MB at most (§B2.1),
  and ten seconds after the last page nothing.
- `setup` starts the helper for a moment and prints `feov-ocr: available`, or why it is not shared.

#### B2.4 Tests

In files that do not compile on Windows. `selftest-sleep` answers with the id of the process that slept, so that a
test can signal a worker; it signals only a worker of a helper its own client started. In `nativehelper`'s tests with
the real `feov-ocr`, and in `NATIVE_RUN_MUST_PASS_UNIX`, unless the table says otherwise:

| Test | Holds |
|---|---|
| `TestFourRequestsAreServedAtOnce` | four `selftest-sleep`s sent together answer with four ids; eight answer with the same four |
| `TestAWorkerThatEndsIsReplaced` | one is killed in its turn: its command answers, and four sent together a second later get four ids, one of them new |
| `TestAPoolDoesNotShrink` | one request at a time, spaced so that each worker alone would pass its idle time: four together still get four ids, and the helper leaves its idle time after the last |
| `TestAStoppedWorkerIsEnded` | one is stopped in its turn: the others go on answering, its command reports `helper-deadline`, and it has ended when four ids answer again |
| `TestAWorkerLeavesAfterItsRequests` | 450 short requests, four at a time: more than four ids answered, none of them more than 100 times, no request is lost, one start. The same with `Workers: 1`, one at a time |
| `TestAHungTurnEndsItsWorkerAlone` | the helper's first worker hangs past the bound: the helper is still the client's child, and the seven others' requests are answered. It fails when the helper takes the first worker's place for its own |
| `TestAKilledHelperTakesItsWorkers` | after a kill of the helper with four workers idle, and with four in a turn: the lock can be taken within 5 s |
| `TestAnIdleHelperTakesItsWorkers` | the same after an idle exit with one worker stopped |
| `TestALongTurnIsNotAFreeze` | a request of 20 s with others waiting, bound 120 s: one start |
| `TestAFrozenHelperLosesNoPage` | helper and workers are stopped in four turns, bound 120 s: every command answers from one replacement, in less than 25 s, once with four others waiting and once with none. The old helper is continued while the replacement serves: each answer's stderr is its own, whole. The same after `.lock` is replaced in a turn |
| `TestARequestThatEndsItsWorkerFailsAlone` | the worker is killed at each try: `helper-crashed` after three, with that request's own stderr; six others answer |
| `TestAnotherBuildLeaves` (`feov-ocr` too) | a helper with workers and another digest is reported and has ended |
| `TestTheSharedCorpus` (`fetchcache`) | the corpus read in parallel through one shared helper gives the target's goldens, from one start |
| `TestTheWaitingRules`, `TestTheHelpersSettings` (*Go*) | two cases more (a time that moves during a turn; a time that stops during it); the new number in the settings |
| `TestReleaseLayoutFindsItsHelper` (`seatprobe`) | unchanged, but it runs a built `feov-record` without `NATIVE_HELPER_DIR`, which now shares `feov-ocr`: it calls `sharetest.Home` |
| `TestSetupSaysWhyAHelperIsNotShared` | `feov-ocr`'s line now says why, too |

Part A's tests run as they are for `feov-embed`: with no workers nothing of theirs moves.

#### B2.5 Text

`frame.h:16-24`, `:87-108`, `:142-155` (a helper with workers; the settings); `shared.go:20-30` (one connection at a
time), its table and `frozenAfter`'s comments; `feov-ocr/main.cpp:1-6` ("until stdin EOF");
`docs/local-development.md:359-380`, where `feov-ocr` joins `feov-embed`, `pgrep -ax feov-ocr` shows up to five
processes, and the lock's time is also set while a turn runs; `plugins/frank-exchange-of-views/README.md:13`, one
sentence: while a scanned document is read, and for 10 s after, up to four processes of about 200 MB each. `kVersion`
does not change: the frames are the same.

#### B, decided here, and what would reverse each

- **Four at once, fewer on fewer CPUs** (`min(4, GOMAXPROCS)`). On 2 CPUs two is as fast as four and holds half the
  memory; on 4 CPUs four is 1.3 times (2 cores) to 1.8 times (4 cores) as fast as two. Eight would read the 24 pages
  in 10.0 s and not 15.2, for twice the memory. Half of the CPUs, as `feov-embed` has, would leave a 2-CPU machine at
  today's speed. Reversed by: a machine where OCR at this width is found to disturb other work.
- **A helper that forks, and not one that starts itself again.** A fork takes the loaded engine with it and needs no
  path to a file that an update may have replaced. Reversed by: macOS refusing it (first commit of B2, §V.12). There
  `feov-ocr` then has private children, as on Windows, and nothing else changes.
- **Idle 10 s.** A start costs 14 ms, so the time only has to cover the pauses inside one document.
- **Several requests inside one process stay rejected** (§II.7): the libraries write to the process's own stderr, and
  one crash would lose every page in progress.
- **Part C is not extended.** Windows has no `fork`, and with B1 its pages are read in parallel already.

#### Part B's census

```bash
R=fe608c43d; F=plugins/frank-exchange-of-views
git grep -nE '\b(DetectGrid|InkFraction|GridLines|RepairedRules)\(' $R -- $F/tools                                  # B-C1
git grep -nE 'getClient|resetDefaultClient|recordDiag|captureDiagnostics|diagAccum|tessocr_diag_' $R -- $F           # B-C2
git grep -nE 'ReadPage\(|TessocrPageEngine|readPageStep|renderAndReadPages|ReadRenderedPages\(' $R -- $F/tools       # B-C3
git grep -niE 'one page at a time|serializes every read|one mutex|engine is serialized' $R -- $F docs scripts .github # B-C4
git grep -nE 'NATIVE_HELPER_SERVE|serveEnv|frozenAfter|giveUpAfter|sharedHelpers|SharedTurn' $R -- $F docs scripts   # B-C5
git grep -nE 'feov-ocr: available|"feov-ocr"' $R -- $F/tools                                                         # B-C6
```

- **B-C1, the four functions that become methods:** 24 hits; `client.go`, `page.go` and the three test files of §B1.5.
- **B-C2, the package's client and collector:** 35 hits in 8 files. All go but `shim.{h,cpp}`'s 6, which are B2's.
- **B-C3, readers of pages:** 71 hits. `pageread.go` and `readscanned.go` change. `cli/ocr.go:282` and the tests that
  call `ReadRenderedPages` do not: its signature stays. The fakes are §B1.5's. The rest call `Engine.ReadPage`, which
  stays.
- **B-C4, text that says one at a time:** 7 hits: §B1.6's, and `shim.cpp:114`, which is B2's.
- **B-C5, the settings and bounds:** 36 hits. B2 changes `frame.{h,cpp}`, `shared.go`, `start_unix.go` and
  `shared_test.go`. `errors.go` and `vecembed/realhelper_test.go` do not change.
- **B-C6, who names the helper:** the tests that find it with `Require` set `NATIVE_HELPER_DIR`, which turns sharing
  off. Two do not: `seatprobe/releaselayout_test.go` and `setup/helper_shared_test.go`, both in §B2.4.
- **New names** (`readPages`, `AtOnce`, `Workers`): 0 hits as identifiers in the Go tree and `native/`.
- **What the digests move.** B1: `feov-ocr`'s does not; the engine identity does. B2: both helpers'.

### Part C: Windows (its own PR; P5)

1. **Observe first**, on both Windows targets and in the servercore container, before any other code: a socket and a
   file opened without sharing are handed to a child through `SysProcAttr.AdditionalInheritedHandles`; both are free
   when the child dies; the child outlives its command; the command's stderr file reaches the helper, which has no
   descriptor passing there (a duplicated handle, or a name inside the directory). If the handover fails, the helper
   takes the lock and listens for itself, and the starter waits until something listens. If AF_UNIX fails, it goes to
   gblock as P5(c).
2. The Windows half of A.1, and `ws2_32.dll` in `staticproof`'s `PELibAllowed`.
3. `fetch-bin.sh`'s install loop: on Windows, when replacing a file fails, move it to `<name>~` and install; then
   `fetchbingen`, and prosthetic-conscience's doctor, which installs the same files.
4. **Job objects.** A harness whose job ends its processes with the call ends the helper too. §II.6 says what that
   costs. It needs one run of §V.5 on a Windows machine.

### Consumer census

Run at the repository root; re-run each before implementing. A hit not named below is a gap.

```bash
R=8b5828494; F=plugins/frank-exchange-of-views
git grep -nE '\b(nativehelper|vecembed)\.(New|NewBeside|NewWithClient|Default|Require)\(' $R -- $F/tools ':!*_test.go' # C1
git grep -nE '(\bserve|Capture|read_frame|write_frame|claim)\(' $R -- $F/native ':!*.py'                              # C2
git grep -nEi 'stdin EOF|until stdin ends|child process|exits on stdin|closeGrace|captureStale' $R -- $F docs         # C3
git grep -lE 'NATIVE_HELPER_|nativehelper\.EnvDir|EnvCapture|EnvSelftestStdout' $R -- ':!plans'                       # C4
git grep -lE 'testbuild\.Binary\(' $R -- $F/tools                                                                    # C5
git grep -nE 'os\.UserCacheDir' $R -- $F/tools ':!*_test.go'                                                         # C6
git ls-tree -r --name-only $R -- $F/tools/internal/tessocr/testdata/corpus | grep 'reading\..*\.golden$'             # C7
git grep -nE 'BatchSize|SetNumThreads|one.thread|one intra-op' $R -- $F docs .github scripts                         # C8
git grep -niE 'shared helper|ShareHelpers|NATIVE_HELPER_S(ERVE|HARE)|sharetest' $R -- plugins scripts shared docs     # C9
```

Part B has its own census, at its end.

- **C1, who constructs a client.** 8 hits.
  - `vecembed/vecembed.go:49`, reached from `cli/seat/reportsearch.go:60` and `fetchcache/sourcevectors.go:128`,
    `:153`, `:196`: no edit; each `defer`s `Close`, which now leaves a shared helper alone.
  - `setup/run.go:410`: A.5. It calls `NewBeside(recordBin)`, so it warms the helper the run will use.
  - `tessocr/client.go:50`: no edit until Part B; no row in the table.
  - `devcmd/nativedigest/main.go:185`: no edit; it does not share.
- **C2, the frame loop's callers.** 16 hits in `frame.{h,cpp}` and the two `main.cpp`. `feov-ocr/main.cpp:322` does
  not change. `fuzz_frame.cpp` calls `decode` alone and does not change.
- **C3, text and code that say EOF ends a helper.** 28 hits. Change: those A.7 names. EOF wording is not the whole
  class, so A.7's list was read from the files. Unchanged and still true: `feov-ocr/main.cpp:5`; every hit in
  `client_test.go`, `realhelper_test.go`, `engine_test.go:144` and `diagcrash_test.go:12`, whose clients do not share;
  `record/migrate/publish_test.go:594`, another subject.
- **C4, readers of the variables.** 35 files. `client.go`, `frame.{h,cpp}` and `hooks.yml` change. The rest set or
  read `NATIVE_HELPER_DIR` or a test knob, which turns sharing off, and do not change.
- **C5, tests that give a helper to a built `feov-record`.** 21 files, one of them `testbuild` itself; those that also
  name a helper: `cli/helperfetch_test.go` (sets `NATIVE_HELPER_DIR`), `seatprobe/releaselayout_test.go` and
  `separatedbuild_test.go` (`feov-ocr` only), `setup/helper_preflight_test.go` (runs `setup.Run` in process, where
  nothing shares). Every package that calls it routes `TestMain` through `testbuild.Main`
  (`TestEveryPackageThatBuildsCleansUp`). None changes; `testbuild.go`'s `sandboxHome` does (A.6).
- **C6, the user cache directory's readers.** `fetchcache/pace.go:151`, `record/recordroot.go:250`, and a comment. The
  mirror purge walks `feov/run-mirror` alone (`setup/run.go:349`), so it never sees `feov/helpers`.
- **C7, what the digests move.** `feov-embed`'s and `feov-ocr`'s in `digest_gen.go`, the second because `native/frame`
  is among its sources; 65 goldens, line 1 only.
- **C8, batches and threads.** `vecembed.go`, `vecembed_test.go:327-374` and `realhelper_test.go`'s largest-request
  case change (A.4); `signatures.h` changes and `convert/probe.cpp` passes 1 (A.2). `TestEmbedSpeedMeetsS6` keeps its
  one-thread bar, since a test's client has a private child. `convert/test_recipe.py` and `testdata/README.md` stay as
  they are.
- **C9, new names.** 0 hits: the names are free.

## IV. Risk & Mitigation

L × I is likelihood × impact; the last column is the cost to mitigate.

| # | Risk | L × I | Mitigation | Cost |
|---|---|---|---|---|
| R1 | Every command depends on one process: a defect in the queue stops all searches of a user | L × H | the client's rules are the seven of §II.3, with a test each; the first version of rule 5 made 16 commands displace each other's helpers for 52 s, and a measurement found it; the off switch; E4 | S |
| R2 | A shared helper gives a wrong answer: old files, another build | L × H | the name; the digest at every turn; E2 | S |
| R3 | A harness ends the helper with each call | M × M | answers are kept (§II.6); a burst is slower than today; §V.5 finds which harnesses do | S |
| R4 | More cores change the bytes on arm64 or Apple's | L × M | E9 on each target before the draft is lifted; a target that fails gets one core, and a burst of long documents there is then slower than today (§I.2) | S |
| R5 | 8 cores for a text disturb other work on the machine | M × L | half of the CPUs at most; the CPU time per text is the same | — |
| R6 | A helper frozen with its cgroup holds other sessions up for 17 s and fails the one command it was serving | L × M | rule 5; stated in §I.2 | — |
| R7 | Two commands remove a frozen helper's files at once, and the second removes the first one's new socket | L × L | a command that sees `.lock` replaced does not remove it; if both do, the one without the name leaves within 0.5 s, because it compares the lock it holds, and its commands reconnect. Residue: a starter stopped exactly between that comparison and removing the socket leaves a held lock without a listener, which rule 5 clears in 17 s; measured, 5 rounds of 16: one start each | — |
| R8 | Handing over a listening socket, `flock` across `exec`, or socket timeouts behave otherwise on macOS | M × M | the first commit of Part A runs them there alone (§V.3) | S |
| R11 | During an in-place update a new `feov-record` can meet a helper built before this plan, which cannot be shared: it reads EOF and exits 0, and the command says `helper-crashed … exit status 0` instead of `helper-digest-mismatch` | M × L | it lasts until the helper file is installed too, as today's refusal does; stated | — |
| R9 | A request that crashes only a shared helper is hidden by its one repeat | L × L | the repeat's failure is reported in full. Residue: a crash that never repeats is not reported | — |
| R10 | The accepted code-execution residue reaches more texts (P6) | L × H | the pin check before parsing; P4(a) | — |

| R12 | Four processes for every command that reads a scan take the machine's CPUs and memory (B1) | L × M | at most the number of CPUs; an engine is replaced after 25 pages; P7 | — |
| R13 | A page's log, text or receipt lands on another page | L × H | an engine belongs to one page at a time; results are placed by page number; `TestPagesComeBackInPageOrder`, `TestDiagnosticsStayWithTheirPage`, the 65 goldens | S |
| R14 | `fork`, shared memory or waking from `accept` behaves otherwise on macOS (B2) | M × M | the first commit of B2 runs them there alone (§V.12); if they fail, `feov-ocr` has private children there | S |
| R15 | The helper ends a process that is not its worker (B2) | L × H | only unreaped children are signalled, by the thread that reaps; a place without one is never signalled (§B2.1) | — |
| R16 | Four of the largest pages at once hold much more memory: 3.8 GB, 1.15 GB each (10288×14690 pixels, measured; the longest op stays at 24 s), beside up to five page images in `feov-record`, 38 MB for the corpus's largest | L × M | a document of such pages is not known; today one holds 1.15 GB. Reversed by: one that is found, and then a page over a size takes all the places | — |

## V. Verification Plan (the checklist)

1. **Local gates.** `unset $(env | grep -o '^FEOV_[A-Z_]*')`, then `go -C scripts run ./check`: 0 failures by the fail
   count. Re-armed by: any file of Part A.
2. **The states, on this machine, before the PR opens.** Build with `native/build.sh feov-embed linux-amd64`, then run
   A.6's `native-run` tests with `NATIVE_HELPER_DIR=<dir>` on `./internal/nativehelper ./internal/vecembed
   ./internal/seatprobe`, at `-count=5`. Afterwards `pgrep -x feov-embed` lists only helpers under an installed
   plugin's path. Re-armed by: `native/frame/**`, `native/feov-embed/**`, `nativehelper/*.go`.
3. **Every target.** `native-run` on the PR's head: A.6's names pass on linux-amd64, linux-arm64 and darwin-arm64;
   both Windows legs and servercore stay green on their present names. **macOS is first observed here:** open the
   draft with A.1, A.2, `shared.go`, `start_unix.go`, `sharetest`, the `hooks.yml` names, `TestAnIdleHelperEnds`,
   `TestSixteenColdStartsMakeOne`,
   `TestABadRequestFailsAlone`, `TestAFrozenHelperIsReplaced` and `TestCoresDoNotChangeTheBytes` alone, and read that
   leg before writing the rest. Re-armed by: `native/**`, `nativehelper/**`, `vecembed/**`, `hooks.yml`.
4. **Real data, the driveable check.** `persistent-2007/q/b1.py` and `b2.py`, which drive `feov-record` alone, with
   Part A's release-form binaries against #2068's, and `b3.py` and `b5.py` (long documents) with a throwaway
   `embedmany` built in a scratch copy of the branch, on the archived run
   `run-archive/2026-11-12_is-91-prime-1838.tar.gz`, migrated as #2068's check 9 did; samples over load 8 are void
   except where a script makes the load. Expected: E8; stdout identical in every arm; the figures of §I.2 within a
   fifth; 0 failures in every burst. The failure cases are A.6's tests, not scripts. Re-armed by: `shared.go`,
   `start_unix.go`, the serving loop, the table.
5. **Survival.** `persistent-2007/q/surv.sh` with Part A's own binaries: two tool calls, the second reporting the
   first's process.
   - In Claude Code and `agy -p` on this machine (done with the prototype, §II.6), and a Workflow seat in one
     `--smoke` universe run (`docs/local-development.md`): its second and later searches' elapsed time, from the
     transcript. Read `setup`'s line first: a long `$WORKDIR` can put the socket over the limit.
   - Claude Code's sandbox: on a machine with `bwrap` and `socat`. macOS and Windows: one run by whoever has one,
     before the claim is made for that system.
   - Re-armed by: a new version of either client, or a change to `start_unix.go`.
6. **OCR goldens.** Each of the 65 differs from main on line 1 only; the second pass of `native-run` and `ocr-corpus`
   is green. Re-armed by: `native/frame/**`.
7. **The model's workflow.** `signatures.h` and `convert/probe.cpp` are inputs of `model-gte-small-litert.yml`, so it
   runs on the PR: green, with the released model's sha256 unchanged. Re-armed by: either file.
8. **Release fuzz.** The four parts and the tally on the PR's final head, never locally. Re-armed by: any push.
9. **Part C's first step** before any other Windows code. Re-armed by: the Windows runner images.
10. **B1, before its PR leaves draft.** Check 1; `go test -race -count=5` on `./internal/fetchcache ./internal/tessocr`;
   the 65 goldens differ from main on line 1 only, on every target; both readers give the 24-page document's record,
   text and evidence files byte for byte as main does, `engine` identity aside. Re-armed by: `fetchcache/**`,
   `tessocr/**`.
11. **B1's speed and memory**, with the branch's own binaries, samples over load 8 void: the 24-page scan within E11 on 16 CPUs, and on 4 and
   2 within a fifth of Part B's first table; and the 78-page scan's highest memory (under 1 GB). The
   scans are `d24.pdf` and `d78.pdf` in the scratch directory of Part B. Re-armed by: `AtOnce`, the pool, `native/feov-ocr/**`.
12. **B2, if P7 is (a).** First commit, a draft with `frame.{h,cpp}`, `main.cpp`, the row, `TestFourRequestsAreServedAtOnce`,
   `TestAWorkerThatEndsIsReplaced`, `TestAKilledHelperTakesItsWorkers` and `TestAFrozenHelperLosesNoPage`: read darwin-arm64's leg
   before the rest. Then checks 1 to 3 for both helpers (`pgrep -x feov-ocr` too), 6, 8, §B2.2's table repeated, and
   the 78-page scan four times over one helper: the memory after each is within a fifth of the first. Re-armed by:
   `native/frame/**`, `native/feov-ocr/**`, `nativehelper/*.go`.
13. **Plan gate.** `/prosthetic-conscience:plan-audit plans/feov-embed-persistent.md`, again on any change to
   the design.

**Unverified when written:** everything §II.6 lists; a second local user (§II.5); the bytes across cores on arm64
(E9); the speed on 2 or 3 CPUs (§I.2, computed); Part B on macOS, Windows and arm64; Part A's tests against B2's frame,
since the prototype rebuilt `feov-ocr` alone; a pool of one worker; the number of texts a run embeds and its real OCR use (§I.2). Each is
a check above or a residue stated where it matters.
