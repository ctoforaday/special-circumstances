# `feov-embed` stays loaded between commands

> STATUS: draft for gblock, 2026-12-25 (#2007). No code moves until he approves it. The forks P1–P6 in §I.4 are open
> and are his; the text below is written to their recommendations. Every other choice is the author's, reversible, and
> disclosed.
> **Audit.** Three rounds, each FAIL (6, 3 and 2 blocking gaps). Every gap is fixed in this text; the fixes to
> round 3's have not been audited.
> **Base.** Line numbers and censuses are against `9a74780c7`, the head of #2075 (`ASSETS` as one name per line,
> `AssetPin.SHA256` as a string, `fetch-bin.sh`'s prune), which holds main at `2402e0a54`. #2075 merges first.
> **What it replaces.** The lifecycle half of `eb64207ba:plans/feov-embed-litert.md` (§I.4 L1–L7, §II.5–II.6,
> §III.B.9–B.11, §V 9–12) and the five lifecycle gaps its audit found (#2007). §II.4 says which of its mechanisms stay.
> It amends `plans/native-helpers.md` §II for `feov-embed` only: stdin EOF no longer ends that helper.
> **Measurements** are from a working prototype of this design on this machine (linux-amd64, 16 CPUs), built on
> #2068's LiteRT libraries and the released model, 2026-12-25: `~/.claude/scratch/persistent-2007/RESULTS.md` holds
> the figures, the scripts and the prototype. macOS and Windows are unmeasured everywhere below.

## I. Summary & Goals

### 1. Objective

Every `feov-record` command that embeds text starts `feov-embed`, waits about 0.4 s while it hashes and loads its
36 MB model, uses it once and ends it. This plan keeps the loaded helper for the next command.

gblock's rulings it carries (2026-12-09, #2007): one static LiteRT executable, started lazily, that keeps the model
loaded, serves `feov-record` over a local socket and exits after an idle period; `feov-record` stays CGO-off and
static; a crash stays inside the helper; the model's sha256 is computed once per helper process start. In-process
loading, a SQL or record daemon and an MCP interface are rejected.

**The design in one paragraph.** A command starts its helper exactly as today: a child on pipes that it owns, times,
reaps and can kill. The one change is what a healthy helper does when that command finishes with it. Instead of
exiting on stdin EOF, it leaves the command's session, publishes a socket whose name is a hash of everything it was
started from, and **lingers**: it serves one connection at a time and exits after an idle period. The next command
tries that socket first. If a helper answers at once, it uses it; in every other case it starts its own, as today.

A lingering helper is therefore a spare, never a dependency. A helper that is broken, busy, stale, frozen or gone
costs a later command time, and never an answer: a command takes nothing but a successful answer from it (§III.A.3).

### 2. The value case

| Warm `show report --search`, 15 interleaved rounds, load1 2.9–3.6 | median ms | p90 |
|---|---:|---:|
| #2068 as merged: a helper per command | 509.2 | 520.9 |
| Prototype, no helper lingering (cold) | 429.5 | 448.1 |
| Prototype, a helper lingering | **56.1** | 58.8 |
| Prototype, a helper lingering but busy with another command's long request (5 runs, separate) | 548 | — |
| Connect, handshake and close alone | 0.1 | 0.2 |

- The printed result is byte-identical in the cold and warm arms (one sha256 of stdout).
- A cold command is about 80 ms faster than today, because it no longer waits for the helper to tear down.
- 16 searches at once: 1,200–1,285 ms for all of them today; 838–869 ms with one helper lingering.
- **The one case slower than today** is a busy helper: about 40 ms, the 0.1 s a command waits less the teardown saved.
- **What a run saves is seconds, not minutes.** In the transcripts of 12 smoke runs, 21–68 Bash calls per run
  fetched a source or searched. At 0.45 s each that is at most 9–31 s of a run that took 22–149 minutes; a fetch
  that embeds nothing starts no helper, so the true figure is lower. The gain is latency at each search and fetch.

**Against the alternatives:**

| | Helper per command (today) | One shared server (`eb64207ba`, its gaps fixed) | **Linger (this plan)** |
|---|---|---|---|
| Warm search | 509 ms | about 56 ms | 56 ms |
| A helper that cannot serve | dies with its command | needs a lock, a record of state, and a party to end it | is never published; it dies with its command, as today |
| 16 commands at once, none lingering | 16 helpers, about 4 GB | 1 helper, 15 wait | 16 helpers, about 4 GB, and 1 lingers |
| A long embed in progress | others start their own | others queue behind it | others start their own after 0.1 s |
| Whose stderr is a crash's | the command's own child | must be attributed | the command's own child |
| New product code (estimate) | none | not prototyped; the lock, record, states and queue of §II.4 on top of the right-hand column | about 250 lines of C++ and Go |

### 3. Success criteria

Each names its test in §III.A.5; each runs the real helper and the released model on linux-amd64, linux-arm64 and
darwin-arm64 in `native-run` unless marked *Go*, which runs in every `go test` with no native build.

- **E1. Reuse.** A second `feov-record` process answers from the first one's helper.
- **E2. Identity.** The first command after the helper or model file changes is answered by a helper started from the
  files now on disk; a helper that refuses its model or fails its handshake is never published.
- **E3. Every state ends.** Each bound the helper's own timer holds (§II.3) is tested.
- **E4. Containment.** A helper killed during a request costs that command one cold start, and the command answers.
- **E5. (*Go*) Own words only.** An error a command reports, and its `Stderr`, come from the helper that command
  started, for its own request. The exception is a false answer from an impostor on the socket (§II.5).
- **E6. No signal leaves a process's own children.** No code reads a pid from a file or a socket (§II.4).
- **E7. No test leaves a helper or touches the user's directory** (§III.A.5's three layers).
- **E8. Warm latency** is measured on the built release files before Part A leaves draft (§V.4): the bar is a warm
  search under 100 ms on linux-amd64 where today's arm in the same rounds is about 509.
- **E9. One lingers.** 16 commands started together with none lingering leave one helper within 2 s.

### 4. Open forks for gblock

- **P1. When the kept helper is busy, or none is running yet, does a command start its own or wait?** This decides the
  shape of the whole design.
  - Facts: one helper holds about 251 MB. Today 16 simultaneous commands hold about 4 GB for a second. A search holds
    a helper for about 40 ms; embedding a long source holds it for as long as that takes, at about 5.5 chunks a second
    (a 200-chunk source is about 36 s).
  - **(a) Start its own, after waiting at most 0.1 s. Recommended.** The peak is today's. One helper lingers
    afterwards. A search that meets a busy helper takes 548 ms against today's 509. No lock, no queue, no shared
    failure: a kept helper that misbehaves costs one cold start. Cost: memory at a burst is not reduced, and a kept
    helper that never works would show only as slower commands, so `setup` prints whether a loaded helper answered
    (§III.A.4) and CI tests that it does.
  - (b) Wait in a queue on one server. Memory is one helper always. Cost: a search waits behind another seat's long
    embed; a lock and a state record return, with the audit gaps they carried; one bad request fails every waiter.
  - (c) (a), with a cap on simultaneous helpers. Cost: the lock of (b) for a burst nobody has reported as a problem.
- **P2. How long does an unused helper stay?** It holds about 251 MB and uses no measurable CPU (0 ticks in 20 s).
  - Facts, from the gaps between those calls in the same 12 runs (§I.2): the share of calls that would have found a
    helper still there is 44–91% at 2 minutes, 71–93% at 5, 88–100% at 10 and 100% at 30.
  - **(a) 10 minutes. Recommended.** (b) 5 minutes: 7–29% of a run's calls are cold, against 0–12% at 10. (c) 30
    minutes: the memory stays for half an hour after the last call, to save those 0–12%.
  - Under each, a user turns it off by setting `NATIVE_HELPER_LINGER=off` (§III.A.3).
- **P3. A running helper whose files have been replaced (an update, a rebuild).** Under every option new commands
  never reach it: its name no longer matches (§II.2). The question is only how long it keeps its memory.
  - **(a) It leaves by itself within about a second. Recommended.** Its half-second check, which it needs anyway
    (§II.3), also looks at its own executable whenever no command is connected. A command using it at that moment
    finishes first, as one does today. Cost: one more condition in the timer.
  - (b) It leaves at the idle limit. One line less; up to 10 minutes of 251 MB, and on Windows a locked file.
  - (c) The installer stops it. Cost: `fetch-bin.sh` and `sc-doctor`, which every plugin shares, learn where FEOV
    keeps its sockets.
- **P4. Which environment variables does a helper receive?** It outlives the command that started it, so what it
  receives stays in memory, readable by the same user, until it exits. A seat's shell can hold tokens.
  - Facts: `feov-embed`'s own code reads three `NATIVE_HELPER_*` variables. Its libraries look up only time-zone and
    trace variables. The prototype ran with an empty environment. `feov-ocr` does not linger and keeps today's.
  - **(a) None but the ones the client sets for it. Recommended.** `NATIVE_HELPER_LINGER` and `NATIVE_HELPER_CAPTURE`,
    plus `SystemRoot`, `TEMP` and `TMP` on Windows. Cost: a future library that needs another variable fails until it
    is added here.
  - (b) Everything except `FEOV_*`. Cost: tokens stay in a process for the idle period, and commands from shells that
    differ in any variable either share a helper built from the first one's or, with the variables in the name, each
    get their own 251 MB.
  - (c) Everything, as today. Cost: (b)'s, and the first seat's identity variables too.
- **P5. Windows: when, and how does an update replace a running helper?** No Windows machine is available to this
  work, and nothing about sockets, detaching or job objects there has been observed.
  - Facts: Windows refuses to overwrite a running program. `fetch-bin.sh` installs files one at a time
    (`fetchbingen/fetch-bin.sh:459-466`), commands before helpers, so a failure on a running `feov-embed.exe` leaves
    the new `feov-record.exe` beside the old helper, and vector search refuses with `helper-digest-mismatch` until a
    retry, five minutes later at the earliest (`:359`), succeeds. A helper that lingers makes that far more likely.
    Claude Code installs each version in its own directory and is not affected; Antigravity updates in place.
  - **(a) Linux and macOS first (Part A); Windows keeps today's helper per command until Part B, whose first step is
    to observe it. In Part B, `fetch-bin.sh` moves a running program aside to `<name>~` and installs beside it.
    Recommended.** #2075's prune already keeps `<name>~`, the old helper leaves within a second under P3(a), and the
    next install overwrites the leftover. Cost: Windows waits; one leftover file until then.
  - (b) All at once, and an update on Windows waits for the idle limit. Cost: Part A waits on Windows; after an
    in-place update vector search can refuse for 10–15 minutes.
  - (c) Never on Windows. Cost: searches there stay at about 0.5 s.
- **P6. X1 again: a crafted model file is a residual risk, and the helper now outlives the command.** gblock
  accepted it for a helper that ends with its command (2026-12-17, `plans/feov-embed-litert.md` X1).
  - What the pin check closes: the helper hashes the model's bytes and compares them with the sha256 compiled into
    `feov-record` before anything parses them, and parses those same bytes (`main.cpp:75-89`). A model swapped on
    disk is refused, and a lingering helper never reads the file again.
  - What it leaves: a model that was crafted before it was published and pinned. That was so before; such code has the
    user's own rights and could already outlive its command. What is new is reach: with no further effort it sees the
    token ids of later commands' texts and can return false vectors for them. The idle limit and the removal of the
    directory end a helper that runs its own code; code that has taken the helper over can ignore both. Under P4(a) it
    holds none of the caller's variables.
  - A second, smaller residue belongs with it: another process of the same user, such as a command a harness has
    sandboxed but let write the user's cache, can answer in the helper's place and give false vectors, which callers
    then keep in the run's vector cache (§II.5).
  - **(a) Accept both, stated. Recommended.** The model's route in is unchanged: the published model.
  - (b) Confine the helper once it has loaded (a system-call filter on Linux, a sandbox profile on macOS). Cost: a
    mechanism per platform, none for Windows, each able to break a kernel the CI machines never draw.
  - (c) Do not linger. Cost: this plan.

### 5. Decided here, and what would reverse each

- **AF_UNIX path sockets**, one code path on Linux and macOS, and on Windows if Part B's first step passes.
- **The socket's directory is `os.UserCacheDir()/feov/helpers`**, made 0700. `feov` there already holds the run
  mirrors and the fuzz lock. `$XDG_RUNTIME_DIR` and `$TMPDIR` differ between a harness's shells, and `/tmp` lets
  another user take the name first; the user's cache does neither. On macOS it is about 50 bytes plus the user name.
- **`feov-ocr` does not linger**, and nothing about it changes but its digest. It has no measured start cost to save.
- **The code that lingers lives in `native/frame/`.** It is the frame loop over another descriptor; under
  `native/feov-embed/` it would be a second copy of that loop. Cost, once: `feov-ocr`'s digest moves, so the 65 corpus
  goldens' first line changes and cached OCR readings are read again.
- **A connection is given 0.1 s to answer its handshake**, which takes 0.1 ms when the helper is free. Measured, for a
  wait of 500, 250, 100 and 50 ms: a search that meets a busy helper takes 938, 693, 548 and 498 ms, and 16 searches
  at once on one helper take about 536, 785, 857 and 955 ms. 0.1 s keeps the worst case near today's.
- **A lingering helper keeps no log.** A crash there is followed by the command's own helper, whose stderr is whole.

## II. Technical Context

### 1. What exists

- `nativehelper.Client` (`client.go`): `Locate` (`:180`), `start` (`:234`), `assetArgs` (`:281`), `handshake`
  (`:293`), `Do` (`:317`), `Close` (`:344`), `exchange` (`:374`), `spawn` (`:466`), `reap` (`:510`), `close` (`:559`).
- `native/frame/frame.cpp`: `claim` (`:204`), `read_frame` (`:249`), `write_frame` (`:271`), `Capture` (`:300`),
  `serve` (`:397`). `native/feov-embed/main.cpp` hashes, checks the pin, loads, serves (`:69-142`).
- Go 1.27, CGO off, no new module. C++20, no new library; the helper gains one thread.
- No schema change, no epoch bump, no protocol change (`kVersion` stays 2). Every cached vector is re-embedded once,
  because `ModelIDFor` carries the helper's digest.

### 2. The name

The socket is `<user cache>/feov/helpers/<16 hex>.sock`. The hex is a sha256, truncated, over: the resolved path, size
and modification time of the executable and of each asset; the compiled digest and asset sha256s; the target; the
helper's name. The environment is not in it, because under P4(a) every lingering helper gets the same one.

- Two installs, a universe, a rebuild and a fake never share a name.
- A killed helper leaves its empty socket file, or its `.<pid>` file if it died while publishing. The next helper of
  that name replaces the first; the second, and one from an old build, stay as residue.
- A file replaced on disk is a new name, so **the first command after a correction cannot reach the old helper**. A
  command from another `feov-record` build over the same files carries other pins and so another name.
- A path the system refuses (over 107 bytes on Linux, 103 on macOS) is never dialled and never bound (A.1 step 1);
  commands there start their own, and `setup` says so.

### 3. Every state of a helper, and who ends it

| State | Can it serve correctly? | Who ends it | Bound |
|---|---|---|---|
| Starting: hash, load, allocate | not yet | its command, which owns it; if the command is gone, its own timer | 120 s; 122 s |
| Refused its model, or answered another digest | no | itself on refusal; its command kills it on a bad handshake. Neither is ever published | at once |
| Serving its own command | yes | the command: EOF, deadline, or its exit | as today |
| Answered another digest, and its command died before refusing it | no: every command refuses its handshake and starts its own | its own timer; a handshake does not extend it (A.1) | idle limit |
| Its command was killed | — | killed with the command's process group; or, if only the command died, stdin EOF: it exits before a handshake, lingers after one; with a request running, the write of its answer fails and it exits | at once; within the request's bound |
| Publishing while a socket under the name accepts, or has a full queue | — | itself: it exits | at once |
| Publishing at a path too long for a socket | unreachable | itself: it exits before binding | at once |
| Lingering | yes, for its name | its own timer | idle limit |
| Lingering, one request that never returns | no | its own timer; its command starts its own at its deadline | 122 s |
| Lingering, but it refuses or fails what it is asked | no: each such command starts its own | its own timer; only a successful answer extends it | idle limit |
| Lingering, a client connected and silent | yes | its own timer, as idle time; meanwhile other commands start their own | idle limit |
| Its socket is not the one at its path (displaced, or the directory deleted) | unreachable | itself | 1 s |
| Its executable changed on disk (P3a) while its own command uses it | yes, for that command | the command, as today; once published, itself | 1 s after publishing |
| Its executable changed on disk (P3a), a client connected | yes, for that client | itself | 1 s after the connection closes; its deadline at the latest |
| Its executable changed on disk (P3a), lingering with no client | unreachable by name | itself | 1 s |
| Only its model file changed | unreachable by name | its own timer | idle limit |
| Stopped, swapped out, or its disk does not answer (a stalled network home) | no | nobody until it runs again, then its own timer. **Residue:** each command meanwhile costs 0.1 s more than a cold start; one already past its handshake waits out its 120 s deadline first | none |

The timer is one thread in the helper that wakes every 0.5 s. It exits the process when the deadline has passed and,
**once the helper is published and not before**, when the socket at its path is not its own, or when **no client is
connected** and its executable has changed. So an update never takes a helper from a command that is using it, its own
or a borrowed one: that command's own start would find the new build, whose digest it does not accept. Until it
publishes, only its deadline, its own refusal, EOF or its command ends a helper. It looks at the deadline before it
looks at the disk. The deadline is always finite except while a living command holds the helper's stdin:

| Moment | Deadline |
|---|---|
| Process start | now + 122 s |
| Waiting for its command's next request | none; the command's EOF ends the wait |
| A request arrives, a handshake included | now + 122 s |
| stdin EOF: publishing | now + 122 s |
| Published | the idle limit: now + 10 min |
| A request other than a handshake answered `ok`, once published | the idle limit moves: now + 10 min |
| A handshake, a refusal, a failure or a closed connection, once published | back to the idle limit already set |

Measured: a load that blocks for ever ends at 2.5 s for a 2 s bound; a stuck request at 2.2 s; a renamed directory in
under 0.5 s. With a 4 s idle limit and a 2 s request bound, a helper published after a handshake alone ended at 4.4 s,
and so did one sent a handshake, or a refused embed, every 0.4 s.

### 4. What stays from `eb64207ba`, and what goes

| Its mechanism | Here | What breaks without it |
|---|---|---|
| Name per user, install, digest and target (L1) | stays, and gains size and time | a fake or an old install answers |
| A per-user 0700 directory (L2) | stays, moved to the user cache | another user could connect |
| Idle exit (L3), new session, null stdio | stays | the helper never leaves, or dies with its command |
| Watchdog thread (L7) | stays, and carries every bound | a hung helper is never ended |
| Lock file | **goes** | nothing: two helpers that publish together leave one, because the loser's socket is no longer at its path. 16 cold starts, 8 rounds: 1 left each time |
| Lock record: pid, state, reason | **goes** | nothing reads it: a refusal is an exit its own command sees |
| Ready byte, spawn rounds, `refused` and `exiting` states | **goes** | nothing waits for a helper another command is starting |
| Per-key log and capture files | **goes** | no error quotes a lingering helper |
| `Stop` by recorded pid | **goes** | a helper is ended by removing its socket, so no signal can reach the wrong process |
| Shared request queue across connections (L4) | **goes** under P1(a) | — |
| `helper-socket` error, `LIFETIME` file, fake helper in serve mode | **goes** | the socket is never the only way to an answer |

### 5. Who can reach the socket

- **Another local user:** the directory is 0700 and set so on each use (`os.Chmod`, which fails unless this user owns
  it); then no helper is offered a socket. Root is out of scope. Unmeasured: this machine has no second account to
  test with.
- **A file, symlink or directory planted at the name:** only this user could plant it. A connect fails and the command
  starts its own; the new helper publishes by renaming its socket over a file or a symlink (the link is replaced, its
  target untouched), and over a directory it fails and exits. All three measured.
- **Another process of the same user**, including one a harness has sandboxed but let reach the cache directory: it
  can connect and embed text, or bind the name and return false vectors, or an answer of the wrong shape, which
  `vecembed` reports as the command's error. It could already replace the helper or edit the cached vectors unless its
  sandbox stops that. Residue, stated: a sandboxed command that can write the user cache can mislead a search ranking
  outside the sandbox. Malformed bytes end that connection only (measured).

### 6. Does a helper outlive the command? (measured on this machine)

| Where the command ran | Survives the call | Survives the client |
|---|---|---|
| Claude Code Bash, in a subagent under Remote Control | yes, watched for 11 minutes | — |
| `claude -p`, two Bash calls | yes | yes |
| Antigravity 1.6.4, `agy -p`, two command calls | yes | yes |
| A systemd service that ends | — | no: the service's cgroup is killed |

- It stays in the cgroup of whatever started it, so its 251 MB counts there and it ends when that service stops.
- **Where a harness kills descendants, the cost is known.** Every command is cold: about 430 ms, less than today. If a
  call that ends kills a helper another call is using, that other call starts its own and answers (measured: SIGKILL
  during a borrowed request, correct answer).
- A container's helper ends with the container. If its first process does not reap, one dead entry stays per idle exit.
- Unmeasured: Claude Code's sandbox (`bwrap` and `socat` are not installed here), `agy --sandbox`, the agy daemon, a
  Workflow seat, containers, macOS and Windows. §V.5 says which are checked and when.

## III. Proposed Changes (the spec)

```text
plugins/frank-exchange-of-views/
  native/frame/frame.h, frame.cpp                [MODIFY] linger(); serve() over a connection
  native/feov-embed/main.cpp                     [MODIFY] one call
  tools/cmd/feov-record/main.go                  [MODIFY] one call
  tools/internal/nativehelper/client.go          [MODIFY] try the socket, then spawn; Close detaches
  tools/internal/nativehelper/linger.go          [NEW] the name, the directory, the offer
  tools/internal/nativehelper/lingertest/        [NEW] a test's socket directory and its leak check
  tools/internal/setup/run.go                    [MODIFY] the preflight line
  tools/internal/testbuild/testbuild.go          [MODIFY] the sandbox holds the user cache too
  tools/internal/{nativehelper/errors.go,vecembed/vecembed.go}  [MODIFY] comments (A.6)
  tools/internal/{nativehelper,vecembed,seatprobe}/  [NEW] linger tests
.github/workflows/hooks.yml                      [MODIFY] must-pass names
scripts/fetchbingen/fetch-bin.sh and its copies  [MODIFY, Part B only]
docs/local-development.md                        [MODIFY] see, turn off and end a lingering helper
```

### Part A: Linux and macOS (one PR, about 250 lines and its tests)

#### A.1 `frame`: a helper that lingers

- `bool feov::frame::linger()`: called by a helper that can linger, straight after `claim` and before it opens
  anything. It reads `NATIVE_HELPER_LINGER`, whose value is `<idle ms> <busy ms> <executable> <socket path>` separated
  by newlines; unset, it does nothing and returns false. Set but malformed, the helper refuses to start, naming the
  variable. Set, it closes every descriptor above 2 but the frame's, so nothing the command's shell or harness left
  open (a lock, a pipe) is held past the command; measured: a `flock` the shell held on descriptor 9 is free when the
  command returns. When it cannot list its descriptors it returns false. It then records the executable's device,
  inode and modification time, sets the deadline to `busy` from now and starts the timer thread (§II.3). On Windows,
  until Part B, set is a refusal.
- `serve` splits in two: `answer(in, out)`, today's loop from the first `read_frame` to EOF, over two descriptors; and
  `serve`, which runs `answer` on the spawner's pipes with the deadline cleared between requests. When it returns 0,
  the handshake was answered and `linger()` was taken, `serve` publishes and then runs `answer` on each accepted
  connection in turn. Otherwise it returns, as today.
- **Publish**, in this order. Any step that fails ends the process at once with status 0, as EOF does today; nothing is
  published before everything that can fail has succeeded:
  1. if the path does not fit the system's socket address, exit. Connect to it without blocking; if something accepts,
     or its queue is full, exit. A command's `Close` waits for this helper (A.3), so nothing here may wait on another
     one;
  2. `setsid`, ignore `SIGPIPE`, `chdir("/")`, `umask(077)`, open the null device, and reopen the capture as an
     anonymous temporary file;
  3. bind `.<pid>` in the same directory, a name shorter than the final one, listen with a backlog of 64, `stat` it,
     and rename it onto the path. Binding first and renaming means the path never names a socket that does not listen,
     and the helper knows which inode is its own. A rename that fails removes `.<pid>`;
  4. point descriptors 0, 1 and 2 at the null device and **close the frame descriptor last**: its EOF tells the spawner
     the helper has let go.
- Per connection: `greeted` starts false, so a first request that is not the handshake, another protocol version, a
  malformed frame or a failed write ends the connection and never the process. The deadline follows
  §II.3's table, so a bare connect, `setup`'s look, a refused handshake and a failed request never keep a helper.
- The deadline, the published flag and the socket's identity are shared by the serving loop and the timer, and are
  atomics.
- When the timer ends the process it removes the socket only if it is still its own.

#### A.2 The two helpers

- `feov-embed`: `frame::linger()` directly after `claim`, before the arguments are checked, so the timer covers the
  hash and the load. Its arguments do not change.
- `feov-ocr`: no edit, and it is never offered lingering.

#### A.3 The Go client

- `nativehelper.LetHelpersLinger(idle)` sets the idle limit (P2) for the process; on Windows it does nothing until
  Part B. **`cmd/feov-record/main.go` is its only product caller.** Without it, as in every test binary and dev tool,
  a client neither connects nor offers.
- The offer is made to `feov-embed` alone, the one helper that calls `linger()`: a table in `linger.go`, held true by
  E1.
- No offer is made when a path in it holds a newline, which the variable could not carry.
- The offer is off when any `NATIVE_HELPER_*` variable is set in the environment. `NATIVE_HELPER_DIR` names a
  developer's or a test's helper, and the others change what a helper does. So `NATIVE_HELPER_LINGER=off` is the off
  switch, with no code of its own.
- `start`, after `assetArgs`: compute the name; connect; handshake, 0.1 s for both. On success the `process`
  holds a connection instead of a child. On any failure close it and spawn, with `NATIVE_HELPER_LINGER` in the child's
  environment.
- `Do`: **from a borrowed helper only an `ok` answer is taken.** A closed connection, a malformed frame, an op's refusal
  and a deadline all drop the connection, spawn this command's own helper and send the request once more there. That
  second outcome is the command's, whatever it is. Repeating is safe: every op is a function of its request. Cost: a
  request the op rightly refuses pays one cold start, and a helper frozen mid-request 120 s.
- `Close`: a borrowed connection closes. An own helper that was offered lingering has its stdin closed; `Close` waits
  up to `closeGrace` for EOF on the frame pipe, kills the child if it does not come, removes the temporary directory
  and returns. The goroutine that waits for the child stays, so a long-lived caller leaves no zombie.
- `spawn` passes the environment of P4(a) to a child it offers lingering. To every other, `feov-ocr` and the tests'
  fakes included, it passes today's without `NATIVE_HELPER_LINGER`, so a helper reads that variable only from an
  offer. `KillProcessForTest` stays for a client's own child.
- `Lingers() bool` (for `setup`): connect to the name; true when something answers the handshake.

#### A.4 `setup`

After `client.Close()`, by what is observed: `available, and stays loaded for later commands` when `Lingers()` is
true; `available; no loaded helper answered` with the connect error when an offer was made and nothing answers;
`available`, as now, when no offer was made, as for `feov-ocr`.

#### A.5 Tests

**The three layers of E7.** (1) A test binary cannot linger: only `main` turns it on. `TestOnlyFeovRecordLingers`
parses every Go file of the module and requires exactly two calls of `LetHelpersLinger`: `cmd/feov-record`'s and
`lingertest`'s. Finding any other number, none included, is a failure. (2) A built `feov-record` in a test runs under
`testbuild.Main`'s temporary `HOME`. `testbuild.sandboxHome` moves `HOME` (`USERPROFILE` on Windows) alone today,
while `os.UserCacheDir` reads `XDG_CACHE_HOME` first on Linux and `LocalAppData` on Windows, so it also points those
two at the sandbox home's own default (`.cache`, `AppData\Local`), which leaves every path a test prints today where
it is, set after `testhome.New` has pinned `GOCACHE` and `GOMODCACHE` and undone with it;
`TestTheSandboxHoldsTheUserCache` sets both to a sentinel and requires it untouched. `NATIVE_HELPER_DIR` turns the
offer off besides. (3) A test that lingers calls `lingertest.Home(t, idle)`, the one way to turn it on in a test. It
makes a short directory (a macOS `t.TempDir()` is over the socket limit), points `HOME` and `XDG_CACHE_HOME` at it, so
a client in the test and a built binary use the same path, unsets every `NATIVE_HELPER_*`, and turns lingering on. Its
cleanup is the leak check: it renames `feov/helpers`, then connects to every socket in it until each is refused,
failing by name after 5 s. It also fails when no socket was seen at the path during the test (the helper removes its
own when it leaves, so `Home` watches from the start), unless the test says none may appear, so a check that would
match nothing is red. It uses no process name and no signal.

In `native-run` (real helper; Linux and macOS; `NATIVE_RUN_MUST_PASS_LINUX` gains a sibling
`NATIVE_RUN_MUST_PASS_UNIX`, applied on both). Each finds the built helper with `Require`, copies it and its model
beside a stand-in executable, then calls `lingertest.Home`. They live in `vecembed`, whose test binary `native-run`
already runs, unless the table says otherwise:

| Test | Holds |
|---|---|
| `TestASecondCommandReusesTheHelper` (`seatprobe`; a release layout and a built `feov-record`, as `TestReleaseLayoutFindsItsHelper`) | E1, E2. After the first search the model's bytes are changed under the same size and time: the second search still answers, which only the loaded helper can do. It is tried up to five times, since a loaded runner can miss the 0.1 s wait. Then the time changes: the search refuses, naming both sha256s. Then the right bytes return: it answers |
| `TestAReplacedHelperIsNotReached` | E2, P3: replaced by rename; the next command is served by a new process and the old one is gone in 2 s |
| `TestARefusedHelperIsNeverPublished` | E2: a refused model; no socket appears |
| `TestAHungStartEnds` | E3: the test starts the helper itself with a 2 s limit in `NATIVE_HELPER_LINGER`; the model path is a FIFO nobody writes, stdin is closed |
| `TestAStuckRequestEnds`, `TestAnIdleHelperEnds`, `TestADisplacedHelperEnds` | E3, started the same way with short limits |
| `TestOnlyASuccessfulAnswerKeepsAHelper` | §II.3's table, idle limit 6 s over a request bound of 3 s: published after a handshake alone; then handshakes, refused embeds and a silent open connection, each repeated: gone between 6 and 8 s, never sooner or later |
| `TestPublishingWaitsForNobody` | §II.3: EOF against a listener whose queue is full and which never accepts: the command's `Close` returns in under 1 s, half of `closeGrace`. On Linux the helper is gone and the listener's socket is still at the path; macOS refuses such a connect, so there it publishes instead |
| `TestAPathTooLongIsNeverPublished` | §II.2: a directory whose final socket path is over the limit while `.<pid>` in it is not: no file appears and the helper is gone at once |
| `TestAnUpdateSparesTheOwnHelper` | §II.3: the executable is replaced by rename during a request, held open for longer than two timer ticks, of the command's own helper: it answers `ok`, and the helper is gone 2 s after publishing. Again with a borrowed helper and two requests on one connection, the file replaced between them by one of another digest: both answer `ok`, from the same process, which is gone 2 s after the connection closes |
| `TestNothingInheritedIsHeld` | a command started with an extra inheritable pipe: the pipe reads EOF when the command returns, while its helper lingers |
| `TestAHelperKilledMidRequestCostsOneColdStart` | E4: the test kills the child it started itself |
| `TestABusyHelperIsNotWaitedFor` | P1(a): a second client has its own helper after the 0.1 s wait |
| `TestSixteenColdStartsLeaveOne` | E9 |
| `TestVectorsDoNotDependOnWhoAsked` | the same text gives the same bytes from an own and a borrowed helper, after other texts |

*Go*, with a listener in the test speaking `frame.go`'s codec, so no fake helper learns to linger. An own child in
these tests is offered lingering, so it is the fake built under the name `feov-embed`; it inherits none of the
`FAKEHELPER_*` variables, and what a test needs to know of it comes back in an answer or on its stderr:
`TestABorrowedFailureIsNeverReported` (E5: the borrowed side answers a wrong digest, garbage, an op's refusal,
silence, or closes mid-request; each is retried on the own helper; the own helper then crashes; `Stderr` is the own
helper's alone), `TestTheNameMovesWithEachInput`, `TestAnOverrideTurnsLingeringOff` (`NATIVE_HELPER_LINGER=off`
included: the child starts and answers without it), `TestTheHelperEnvironment` (a caller with `FEOV_RUN` and a token
set starts a child that has neither), `TestTheUsersDirectoryIsPrivate` (0700 even when it existed with more).

#### A.6 Text

Every comment and printed string that says who owns, ends or retries a helper becomes true of an own and a borrowed
one: `client.go:1-14`, `:46`, `:77`, `:226` (`Start`), `:314` (`Do`), `:342` (`Close`), `:354` (`Running`);
`errors.go`'s `ErrCrashed` and `ErrDeadline` comments, and the printed "over the deadline; killed", which stays true
because a borrowed helper's deadline is never reported; `frame.h:12-15`, `:83` (`read_frame`), `:90` (`Capture`),
`:111` (`serve`); `main.cpp:1-6`; `vecembed.go:89`. `docs/local-development.md` gains how to see, turn off and end a
lingering helper (delete `feov/helpers` in the user cache), that a rebuild over a live install must rename the helper
into place because Linux refuses to overwrite a running program (`native/build.sh:345` copies), and that systems other
than Linux are unmeasured until §V.5 is done there. Also `plans/native-helpers.md`'s status note, and
`plans/README.md`'s row.

### Part B: Windows (its own PR, after Part A; P5)

1. **Observe first.** A `native-run` test on both Windows targets and in the servercore container, before any other
   code: the helper binds an AF_UNIX path socket under `%LocalAppData%`, renames it, and is reached from Go; a helper
   started without a console window and in its own process group outlives its command; the file identity used for the
   timer is stable; a running `.exe` can be renamed. A failure goes to gblock as P5(c) with the error.
2. The Windows half of A.1 (Winsock on the accepted handle, `ws2_32.dll` in `staticproof`'s `PELibAllowed` for
   `feov-embed`) and the refusal in A.1 goes.
3. `fetch-bin.sh`'s install loop: on Windows, when replacing a file fails, move it to `<name>~` and install; then
   `fetchbingen`, and prosthetic-conscience's doctor, which installs the same files.
4. **Job objects.** A harness that puts commands in a job that kills on close ends the helper with the call. No
   machine here can show it. It needs one run of §V.5 on a Windows box; without one the state is accepted and printed
   by `setup`: every command cold.

### Consumer census

Run at the repository root; re-run each before implementing. A hit not named below is a gap.

```bash
R=9a74780c7; F=plugins/frank-exchange-of-views
git grep -nE '\b(nativehelper|vecembed)\.(New|NewBeside|NewWithClient|Default|Require)\(' $R -- $F/tools ':!*_test.go' # C1
git grep -nE '(\bserve|Capture|read_frame|write_frame|claim)\(' $R -- $F/native ':!*.py'                              # C2
git grep -nEi 'stdin EOF|until stdin ends|child process|exits on stdin|closeGrace|captureStale' $R -- $F docs         # C3
git grep -lE 'NATIVE_HELPER_|nativehelper\.EnvDir|EnvCapture|EnvSelftestStdout' $R -- ':!plans'                       # C4
git grep -lE 'testbuild\.Binary\(' $R -- $F/tools                                                                    # C5
git grep -nE 'os\.UserCacheDir' $R -- $F/tools ':!*_test.go'                                                         # C6
git ls-tree -r --name-only $R -- $F/tools/internal/tessocr/testdata/corpus | grep -c 'reading\..*\.golden$'          # C7
git grep -niE 'linger' $R -- plugins scripts shared                                                                  # C9
```

- **C1, who constructs a client.** 8 hits.
  - `vecembed/vecembed.go:49`, reached from `cli/seat/reportsearch.go:60` and `fetchcache/sourcevectors.go:128`,
    `:153`, `:196`: no edit; each `defer`s `Close`, which now detaches.
  - `setup/run.go:410`: A.4. `tessocr/client.go:50`: no edit; it is never offered lingering.
  - `devcmd/nativedigest/main.go:185`: no edit; not `feov-record`, and it sets `NATIVE_HELPER_DIR`.
- **C2, the frame loop's callers.** 16 hits in `frame.{h,cpp}` and the two `main.cpp`. `frame.{h,cpp}` and
  `feov-embed/main.cpp` change; `feov-ocr/main.cpp:322` does not. `fuzz_frame.cpp` calls `decode` alone and does not
  change.
- **C3, text and code that say EOF ends a helper.** 28 hits. Change: those A.6 names. EOF wording is not the whole
  class, so A.6's list was read from the files, not from this search. Unchanged and still true: `feov-ocr/main.cpp:5`;
  every hit in `client_test.go`, `realhelper_test.go`, `engine_test.go:144` and `diagcrash_test.go:12`, whose clients
  do not linger; `record/migrate/publish_test.go:594`, another subject.
- **C4, readers of the variables.** 35 files. `client.go`, `frame.{h,cpp}` and `hooks.yml` change. The rest set or read
  `NATIVE_HELPER_DIR` or a test knob, which turns the offer off, and do not change.
- **C5, tests that give a helper to a built `feov-record`.** 21 files, one of them `testbuild` itself; of them, those
  that also name a helper: `cli/helperfetch_test.go` (sets `NATIVE_HELPER_DIR`), `seatprobe/releaselayout_test.go` and
  `separatedbuild_test.go` (`feov-ocr` only), `setup/helper_preflight_test.go` (runs `setup.Run` in process, where
  nothing lingers; the binary it builds is only asked its version). Every package that calls it routes `TestMain`
  through `testbuild.Main` (`TestEveryPackageThatBuildsCleansUp`). None changes; `testbuild.go`'s `sandboxHome` does
  (A.5), which moves the user cache for all of them.
- **C6, the user cache directory's readers.** `fetchcache/pace.go:151`, `record/recordroot.go:250`, and a comment. The
  mirror purge walks `feov/run-mirror` alone (`setup/run.go:349`), so it never sees `feov/helpers`.
- **C7, what the digests move.** `feov-embed`'s and `feov-ocr`'s in `digest_gen.go`; 65 `reading.*.golden` files under
  `tessocr/testdata/corpus/`, line 1 only.
- **C8, the start arguments.** Unchanged, so `assetArgs`, `TestTheHelperRefusesItsStartArguments` and
  `convert/probe.cpp` do not change.
- **C9, new names.** 14 hits, none an identifier or a concept of this kind (tokenizer vocabulary, `rulerFiling*`, one
  comment on a zombie process). `warm` was rejected as the name: it means a resumed chair session in
  `record/dispatch.go`.

## IV. Risk & Mitigation

L × I is likelihood × impact; the last column is the cost to mitigate.

| # | Risk | L × I | Mitigation | Cost |
|---|---|---|---|---|
| R1 | A platform or harness kills the helper, and the gain is lost without a sound | M × L | `setup` prints whether a loaded helper answered; E1 in CI; §V.5; a command with nothing lingering is no slower than today | S |
| R2 | A lingering helper gives a wrong answer: old files, another build, another user | L × H | the name (§II.2), the handshake's digest on every connection, the 0700 directory; E2 | S |
| R3 | A helper stays for ever | L × M | one timer covers every state (§II.3); E3; the frozen process is a stated residue | S |
| R4 | A burst still holds about 4 GB | M × M | as today; P1 | — |
| R5 | A sent-twice request hides a crash that happens only in lingering helpers | L × M | `setup` and E1 use the lingering path; the second attempt reports its own failure in full. Residue: a crash that never repeats is not reported | S |
| R6 | Two hosts share one home directory over a network: each displaces the other's socket | L × L | both stay correct and cold | — |
| R7 | The rename of a bound socket, `setsid` or the file identity behaves otherwise on macOS | M × L | `native-run` on darwin-arm64 before Part A leaves draft (§V.3); publishing that fails is today's behaviour | S |
| R8 | The code-execution residue lasts longer (P6) | L × H | the pin check before parsing; P4(a); P6 | — |
| R9 | The timer's thread races the serving loop: it exits as a connection arrives | L × L | that command starts its own | — |
| R10 | An update of a Windows install with a helper running | — | nothing lingers there until Part B; P5 | M |

## V. Verification Plan (the checklist)

1. **Local gates.** `unset $(env | grep -o '^FEOV_[A-Z_]*')`, then `go -C scripts run ./check`: 0 failures by the fail
   count. Includes the *Go* tests of A.5, `nativedigest -check`, and `git grep -niE linger -- plugins scripts shared`
   read for a second meaning. Re-armed by: any file of Part A.
2. **The states, on this machine, before the PR opens.** Build with `native/build.sh feov-embed linux-amd64`, then
   `NATIVE_HELPER_DIR=<dir> go test -count=1 -run '<the native-run table of A.5>' ./internal/nativehelper
   ./internal/vecembed ./internal/seatprobe`. Afterwards `lingertest`'s check has passed in each test and `pgrep -x
   feov-embed` lists only helpers under an installed plugin's path. Re-armed by: `native/frame/**`,
   `native/feov-embed/main.cpp`, `nativehelper/*.go`.
3. **Every target.** `native-run` on the PR's head: the A.5 names pass on linux-amd64, linux-arm64 and darwin-arm64;
   both Windows legs and servercore stay green on their present names. **macOS is first observed here:** open the PR
   as a draft with A.1 and `TestAnIdleHelperEnds`, `TestADisplacedHelperEnds` alone, and read that leg before writing
   A.3. Re-armed by: `native/**`, `nativehelper/**`, `vecembed/**`, `hooks.yml`.
4. **Real data, the driveable check.** `persistent-2007/bench.py` on the archived run
   `run-archive/2026-11-12_is-91-prime-1838.tar.gz`, migrated as #2068's check 9 did, with Part A's released-form
   binaries against #2068's: 15 interleaved rounds, round 0 dropped, samples over load 8 void, the helper's process
   the same across warm rounds, stdout identical in every arm. Expected: E8. Then `states.py` and `wait.py`: the
   16-at-once figures, one helper left, and a search against a busy helper, whose bar is today's arm plus 100 ms.
   Re-armed by: the client's connect path, `answer`, the timer, `reportsearch.go`.
5. **Survival.** `persistent-2007/probe/linger.py`, two tool calls apart, the second reporting the first's process.
   - Done on this machine: §II.6's table. Repeat with Part A's own binaries, two searches each, in Claude Code and
     `agy -p`, and add a Workflow seat in one `--smoke` universe run (`docs/local-development.md`): read the elapsed
     time of its second and later searches from the transcript.
   - Claude Code's sandbox: on a machine with `bwrap` and `socat`. macOS and Windows: one run by whoever has one,
     before the claim is made for that system. Until then `docs/local-development.md` says so (A.6). In a universe,
     read `setup`'s line first: a long `$WORKDIR` can put the socket over the limit, which is not the harness.
   - Re-armed by: a new version of either client, or a change to publish step 2.
6. **OCR goldens.** Each of the 65 differs from main on line 1 only; the second pass of `native-run` and `ocr-corpus` is
   green. Re-armed by: `native/frame/**`.
7. **Release fuzz.** The four parts and the tally on the PR's final head, never locally. Re-armed by: any push.
8. **Part B's first step** (Windows, III.B.1) before any other Windows code. Re-armed by: the Windows runner images.
9. **Plan gate.** `/prosthetic-conscience:plan-audit plans/feov-embed-persistent.md`, again after gblock rules P1–P6.

**Unverified when written:** everything §II.6 lists; a second local user (§II.5); the share of fetches that embed
(§I.2). Each is a check above or a residue stated where it matters.
