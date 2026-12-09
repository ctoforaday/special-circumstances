# `feov-embed` moves from ONNX Runtime to LiteRT

> STATUS: draft for gblock, rewritten 2026-12-09. gblock approved writing this plan on 2026-12-05; no code moves
> until he approves it. The forks in §I.4 are open and are his; every other choice here is the lead's, reversible,
> and disclosed. The plan-audit gate runs after the forks are ruled (§V.8), not before.
> **What changed on 2026-12-09.** The version that passed plan-audit at `c040eb092` kept today's runtime shape: Go
> spawns a fresh `feov-embed` per command. gblock then ruled a different shape (§I.1, "Rulings"), and this rewrite
> carries it: a persistent helper that keeps the model loaded and serves `feov-record` over a local socket. Part A,
> the static five-target LiteRT build, its 16 pinned sources, the one-file 8-signature model and the census method
> are kept. F-b (eager or lazy allocation per spawned process) is gone with the per-call shape; L1–L7 are new.
> Line numbers are against `origin/main` at `a79da08cc` unless a line says otherwise. The files this plan cited at
> the previous base, `1ca13dc5d`, are unchanged since except `setup/run.go` (`helperPreflightDetail` moved from
> `:448-475` to `:449-476`), `hooks.yml` past line 1953 (+3), and `scripts/check/gates.go` (+2); those cites are
> updated. The bench branches are read at `bench/litert-shrink` `e477c87e4` (which carries `bench/embed-static`
> `26eadd54f`) and `bench/embed-engines-2`.
> This plan amends `plans/native-helpers.md` (approved 2026-11-06): it replaces that plan's Part 3 engine, F10's
> per-arch exports, L2, `feov-embed`'s share of F3, and, for `feov-embed` only, the child-process lifecycle of its
> §II (spawn per client, stdin EOF ends the helper). The frame wire format, provisioning, identity, the native jobs,
> and F1–F20 otherwise stand.

## I. Summary & Goals

### 1. Objective

`feov-embed` stops building ONNX Runtime and builds LiteRT (TensorFlow Lite's runtime with the XNNPACK delegate)
instead, from sources pinned by commit or sha256, none of them under `github.com/microsoft`. It loads one model file,
gte-small converted with dynamic-range int8 quantization into one `.tflite` holding 8 fixed-length signatures
(64, 128, …, 512 tokens), the same file on every target. With the engine replaced, CI builds `feov-embed` again, the
pause comes off, and a FEOV release can be tagged.

`feov-embed` also stops being a child of each command. It becomes a **persistent helper**: the same static
executable, started on first need by whichever `feov-record` needs it, keeps the model loaded, serves every
`feov-record` of the same user and install over a local socket, and exits after an idle period (§III.B.9–B.10).

**Rulings this plan carries (gblock, 2026-12-09):**
1. `feov-embed` is a persistent helper: one static LiteRT executable, started lazily, serving `feov-record` over a
   local socket (a Unix socket on Linux and macOS; Windows is fork L5), exiting after an idle period. `feov-record`
   stays CGO-off and static, musl and Alpine keep working, and a crash stays inside the helper.
2. The model's sha256 is computed once per helper process start, plus the install-time `SHA256SUMS` check
   (`fetch-bin.sh`, `scripts/fetchbingen/fetch-bin.sh:314-322`), never per request.
3. Rejected, and not offered again: loading LiteRT in process through purego (it made Linux binaries
   glibc-dynamic, `~/.claude/scratch/delayed-bind-probe`, and still paid about 185 ms of model load per search), a
   SQL or record daemon, and an MCP interface.
4. The engine and the model are delivered at install by `fetch-bin.sh` and `sc-doctor -fix`, consistent with draft
   plan #1994 moving binaries to `libexec/` (§II.6). With a static executable there is no separate library file:
   LiteRT is linked into `feov-embed`, and "the library" is that executable.

**Why now.** `github.com/microsoft/onnxruntime` has answered 404 since 2026-11-17. `feov-embed`'s only ONNX Runtime
source is `onnxruntime-1.31.1.tar.gz` from that repository (`native/feov-embed/PINS.txt:12`), so `native-build` cannot
fetch it. #1903 paused the helper (`.github/workflows/hooks.yml:36-42`, `NATIVE_HELPERS_PAUSED: feov-embed`), and a
release tag refuses while any helper is paused (`hooks.yml:39-40`: "A release tag still refuses while a helper is
listed: dist demands every helper"). The last FEOV release, `frank-exchange-of-views--v1.75.0` (2026-11-14), shipped
`feov-embed` and both ONNX exports as its own assets; no FEOV release has been possible since.

The op does not move. The frame op (`embed`, op 16), its arguments (int64 ids and an all-ones int64 mask per text,
exact length, at most 512 ids: `internal/vecembed/vecembed.go:16`, `:23`, and the request loop at
`vecembed.go:109-117`), its result (384 float32, mean-pooled, L2-normalized), the frame's bytes
(`nativehelper/frame.go:10-27`) and `ProtocolVersion` are unchanged. What changes:
- the engine, under `native/`, in the per-arch `ASSETS` machinery (fork K3), in `hooks.yml`'s native jobs, and in
  tests and text that name ONNX Runtime or the `.ort` exports;
- the transport and lifecycle: `nativehelper`'s client, which today spawns and owns one child per `Client`
  (`nativehelper/client.go:72-83`, `:454-492`), gains a socket client for `feov-embed`; the helper's main loop gains a
  socket server (§III.B.9–B.10).

### 2. Why not something else (the value case)

The naive alternatives, and what this plan beats each by:

| | Wait for Microsoft | Fork-hosted ONNX Runtime source (draft #1898) | CTranslate2 int8 (Ruy) | **LiteRT int8 (this plan)** |
|---|---|---|---|---|
| Unblocks a FEOV release | when, and if, the repository returns: unknown after 18 days | yes | yes | yes |
| Source provenance | Microsoft's | a third party's copy; the loong64 fork fails the pin (`~/.claude/scratch/onnxruntime-404/CHECKPOINT.copy.md`) | OpenNMT, Google (ruy), pinned | Google (LiteRT, TensorFlow, XNNPACK, …), pinned by commit |
| Fidelity, mean / min (S5 is ≥ 0.984 / ≥ 0.966) | 0.98443 / 0.9656 on x64: at the S5 line (`embed-bench2/RESULT.md`) | same | 0.99966 / 0.9979 | **0.99958 / 0.9964** worst target |
| S6, 5 chunks/s on one thread | met (7.1 EPYC 7763; 5.9 N2; 5.9 M1) | same | **fails on all three S6 targets**: 4.57, 4.53, 4.98 (`embed-static/RESULT.md`, Final) | met on the CPUs drawn: 27.21 Xeon 6975P-C, 7.80 Neoverse-N2, 9.11 M1 (8-file form); 14.90 EPYC 9V74, 7.79 N2, 8.57 M1 (the one-file form). **Not met on AVX2-only x64**: 4.83 on an EPYC 7763 (static build, windows-amd64) |
| Static on all five targets under main's unchanged `Check("feov-embed")` | yes | yes | yes | **yes**, 3.6–6.5 MB against the 8 MiB bound |
| Model bytes | 33,844,232 per arch, two exports | same | 34,309,153 | **36,159,384, one file for every arch** |

**What it costs:**
- **A new C++ dependency tree of 16 upstream sources**, against ONNX Runtime's one tarball plus Boost.MP11 and a Python
  wheel. Each is one more source that can vanish the way `onnxruntime` did (R4, fork K6).
  - 12 repositories pinned by commit: LiteRT, TensorFlow and 10 dependencies (`bench/embedstatic/PINS.txt` on
    `e477c87e4`, records at lines 5–6 and 10–19; line 22 is CTranslate2, not part of this build).
  - Up to 4 configure-time downloads that LiteRT's CMake makes itself, each hash-checked (§II.1): pthreadpool, FP16,
    OouraFFT and ARM_NEON_2_x86_SSE.
- A conversion toolchain from PyPI (torch, litert-torch, ai-edge-quantizer, transformers) for the model, during an open
  supply-chain incident (R3, fork K2). ONNX Runtime's exports needed the same class of toolchain once; this plan
  pins it by hash, not only by version.
- **A speed regression on x64 without AVX-512, below S6's bar.**
  - The static build, the form that ships, measured **4.83 chunks/s** on an EPYC 7763 (windows-amd64,
    `embed-static/RESULT.md`, grid, run 47494023929). ONNX Runtime's helper did 7.1 on that CPU
    (`plans/native-helpers.md` S6).
  - The 5.4–5.6 that `embed-bench2/RESULT.md` reports on an EPYC 7763, and on an EPYC 9V74 with AVX-512 hidden (debug
    run 47102259872), came from the PyPI wheel `ai-edge-litert` 2.3.0, not from the static build (that file's "Limit"
    note: "Every new arm ran from a Python wheel").
  - GitHub's x64 runners do draw AVX2-only parts, so `TestEmbedSpeedMeetsS6` on linux-amd64 is expected to be red
    whenever one is drawn (R1, fork K5). The static one-file model on linux-amd64 AVX2-only is unmeasured (U8).
- Peak RSS of the one-file model with all 8 signatures allocated: 257 MB linux-amd64, 258 MB linux-arm64, 303 MB
  darwin-arm64 (`litert-shrink/runs/47553435758/tally/summary.md`). The ONNX Runtime helper's RSS was never measured,
  so this is a figure, not a comparison. Under the persistent shape it is held by one process per user and install
  for as long as the helper lives, idle periods included (fork L3), instead of once per concurrent command.
- **A short query embeds slower.** LiteRT pads to the nearest signature, so a 32-token query costs 30.2 ms (the L64
  bucket) against ONNX Runtime's 12.7 ms at its exact length; at 512 tokens they are level, 306.6 against 314.2 ms
  (`~/.claude/scratch/feov-call-cost/RESULT.md`, table).

The value case is that the alternatives either do not unblock a release on a known date, rest on a copy of the
source whose provenance is the thing in question, or miss S6. LiteRT is the only measured engine that clears S5 on every
target, clears S6 on the CPUs each S6 target drew, and builds static on all five. It raises fidelity from the S5
floor to 0.9996. Its price is speed on AVX2-only x64, where it is under the bar (4.83 against 5.0) and about 0.68× of
ONNX Runtime. Whether that is acceptable is K5, which is gblock's.

**The runtime shape (ruled 2026-12-09; the numbers it was ruled on).** Source:
`~/.claude/scratch/feov-call-cost/RESULT.md`, 15 interleaved rounds on linux-amd64 with load1 3.1–8.0, re-summarised
from `harness/main.csv` with `harness/summarize.py` for this plan (the table it prints matches `RESULT.md`'s). The
installed FEOV 1.75.0 was measured (ONNX Runtime helper, epoch 74), not main.

| Phase (median, ms) | Measured, ONNX, per call | Projected, LiteRT, per call (the shape the old plan kept) | Projected, LiteRT, persistent, helper warm |
|---|---:|---:|---:|
| `feov-record` work (start, DB open, report, vector-cache read, ranking) | ≈ 32 (27.6 before the spawn + 4.1 after the helper exits, strace split) | ≈ 32 | ≈ 32 |
| Helper spawn to handshake | 376.2, of which ≈ 214 is the model's SHA-256 (**inferred** from a strace gap by source order, `main.cpp:187`; no timer wraps it), 141.9 session creation, 32.2 file read | ≈ 229 SHA-256 of 36.16 MB (214 scaled by size; an inference from an inference) + 185.0 load and allocate 8 signatures | 0: started earlier, by an earlier command |
| Socket connect + handshake | — | — | **unmeasured** (§V.10) |
| Query embed | 3.9 (strace) / 12.7 (direct, 32 tokens) | 30.2 | 30.2 |
| Helper exit | 13.2 | ≈ 31 (probe exit) | 0 |
| **Warm report search** | **424.8** (p90 606.9); the parts above sum to ≈ 425 with the strace embed | ≈ 507 (32 + 229 + 185 + 30 + 31) | **≈ 62 + the socket round trip** (32 + 30) |

- The 89% share is measured: spawn and handshake are 376.2 of 424.8 ms. Under the old plan's per-call shape a
  LiteRT search would have paid the hash, the load, the allocation and the exit every time, about 507 ms on the same
  accounting as the ONNX column.
- The persistent helper pays them once per helper start: the first search after an idle exit costs about 476 ms
  (the per-call figure without the exit) plus the wait for the socket (E4 holds that cold query to 1.5 s), and every later search in the
  idle window about 62 ms plus a round trip nobody has measured. That projection is the value case of the ruling;
  §V.10 measures it against the 424.8 ms baseline.
- A plain read (`count-claims`) is 16.1 ms, 11.7 of it Go process start, and does not touch the helper. A SQL daemon
  could save at most a few ms of it, which is why ruling 3 drops one.
- The fetch prewarm path (`fetchcache.go:867`, `pageread.go:536`, `readscanned.go:234`) was not timed.
- The figures the ruling was relayed with (16.4, 184, 308 ms) differ from the re-summarised medians (16.1, 185.0,
  306.6) by under 2%; this plan cites the latter.

**What the persistent shape costs** (each is a risk in §IV or a fork in §I.4):
- One single-threaded engine serves every concurrent `feov-record` of the user. Today N parallel seats run N helpers
  on N cores; under this shape their embeds queue (fork L4, R15).
- A process that outlives the command that started it: a lock, a socket file, a log, an idle timer, and a harness
  that may reap it (R14). If a harness kills it at the end of every tool call, every search is cold, about 476 ms plus the
  wait for the socket, which is the per-call figure: no gain, and no loss beyond that wait.
- On Windows a running `feov-embed.exe` cannot be replaced, so an in-place update waits for the idle exit (R18).

### 3. Success criteria

S1–S10 of `plans/native-helpers.md` stand. This plan holds `feov-embed` to them on the new engine, and adds:

- **E1.** No pinned source, download or toolchain fetch in `feov-embed`'s build names `github.com/microsoft`;
  `TestNoPinNamesMicrosoft` (new, `nativesrc`) reads every `PINS.txt` record under `native/` and fails on one.
- **E2.** `feov-embed` passes `staticproof`'s `Check("feov-embed")` on all five targets in `native-build`, with the
  per-artifact allowlist narrowed to what LiteRT imports (§III.B.6).
- **E3.** S5 on every target, measured in `native-run` on the helper and the one model the release publishes. The bar
  is fork K4.
- **E4.** S6 on linux-amd64, linux-arm64 and darwin-arm64 in `native-run`: 5 chunks/s on `len200.jsonl` and a cold
  query within 1.5 s (`vecembed/realhelper_test.go:28-33`). "Cold" now means no helper is running for the key
  (§III.B.9): the query pays spawn, hash, load, allocation of 8 signatures, the wait for the socket and one embed.
  It is **unmeasured** on the one-file model (R2).
- **E5.** Every signature the helper serves runs through the XNNPACK delegate. At startup, before it answers any
  handshake, the helper refuses a model that fails the check fork F-a picks: the exact measured plan, or every heavy op
  delegated (§III.B.2). It refuses by exiting non-zero with its reason as the **last line it writes to stderr**. The
  `feov-record` that spawned it holds that stderr until its own handshake is answered or the helper exits
  (§III.B.10), so Go reports `helper-crashed` on the handshake op carrying that stderr; any other client waiting on
  the socket reads the same reason from the lock record's `reason` field; and `setup`'s preflight line prints the reason: today
  `helperPreflightDetail` drops `Stderr` (`internal/setup/run.go:449-476`), and B.2.3 changes it. A builtin fallback
  returns plausible vectors slowly, and it must never pass silently.
- **E6.** `NATIVE_HELPERS_PAUSED` is empty or gone (fork K1), feov-embed's six tests are back in `NATIVE_RUN_MUST_PASS`,
  and the release job's `dist` step accepts a FEOV tag.
- **E7.** One model file, pinned by sha256 in `native/feov-embed/PINS.txt`; the conversion that produced it is
  recorded with every input pinned by hash (§III.A). The released file's sha256 equals the sha256 the probe legs
  hashed and ran (A.3).

The persistent helper adds (§III.B.9–B.10; each is a native-run test on all five targets and the servercore
container unless it says otherwise, and each name joins `NATIVE_RUN_MUST_PASS`, B.7):
- **E8. Reuse.** A second `feov-record` process, started after the first has exited, is served by the helper the
  first started: the lock record's pid and start time are unchanged, and it hashes the model once
  (`TestASecondCommandReusesTheHelper`).
- **E9. One helper per key.** Eight clients started together against no running helper are all served, and exactly
  one helper process holds the key's lock (`TestConcurrentFirstUsesStartOneHelper`).
- **E10. Idle exit.** With the idle period set short by the test, the helper exits after it with no connection open,
  removes its socket file, and the next call starts a new one (`TestAnIdleHelperExitsAndRestarts`).
- **E11. Stale state.** A socket file and lock record left by a helper killed with SIGKILL (TerminateProcess on
  Windows) do not fail the next call: the next start reclaims them (`TestAKilledHelperLeavesNothingThatFailsTheNext`).
- **E12. Containment and names.** A helper killed mid-request fails that request as `helper-crashed` with the
  helper's log and capture tail, never as an empty or partial result; `feov-record` stays up, and the next call
  starts a fresh helper (`TestAHelperCrashIsContainedAndNamed`). A socket the OS refuses (permission, a path over
  the platform's limit) is a named error naming the path and the OS's reason, never a silent fall back to a
  per-call child (§I.4, "Not offered"). The persistent helper's crash must not take `feov-record` down
  (ruling 1): it is another process, and the client sees only a closed connection.
- **E13. Warm latency.** Measured, not asserted: a warm `show report --search` against the 424.8 ms baseline, with
  the helper's pid proven unchanged across the rounds, and the socket round trip on its own (§V.10). The figures go
  to gblock.
- **E14. One process's memory.** With four clients embedding at once, one helper process exists and its peak RSS is
  that of one helper (§V.3).
### 4. Open forks for gblock

Each fork is a question with the lead's recommendation first. None is decided here. The option wording is the
agent's.

- **K1. The pause mechanism (`NATIVE_HELPERS_PAUSED`, #1903): delete it, or keep it as a general tool?**
  - **Recommended: delete it** in the PR that unpauses `feov-embed` (Part B). With the list empty, no configuration
    reaches #1903's code: the `native-scope` filter (`releaseassets.Unpaused`), the `Require` skip and their tests, all
    guarding an empty string. The release's `dist` check refusing a tag without every helper predates #1903 and stays.
    History holds the mechanism, and an upstream that vanishes again is answered the way #1903 answered this one.
  - Keep it, emptied: one variable to set the next time a pinned upstream disappears. R4 makes that likelier: 16
    sources instead of 3 downloads. Its tests keep running against a synthetic list.
- **K2. The conversion toolchain during the supply-chain incident: convert now with hash-pinned inputs and a
  quarantined runner, or wait?**
  - **The threat is code execution, not only a tampered model.** `pip install` and every `import` of torch,
    litert-torch, ai-edge-quantizer and transformers run third-party code on a runner of this repository. The worst
    case is that code reaching a token or secret that can write to the repository or create a release.
  - **Recommended: convert now, quarantined** (§III.A.1):
    - The recipe workflow's `permissions:` are `contents: read` and nothing else. It references no secret, and its
      jobs that install or import Python inputs upload only the model and its logs as an artifact.
    - The release is created by a separate job with `contents: write` that runs none of those inputs. It downloads
      the artifact, checks its sha256 against the value the conversion job printed, and runs `gh release create`.
    - Every Python input is pinned by sha256 (`pip install --require-hashes --only-binary=:all:` against a lock written
      from the bench run's `pip freeze`). The bench's `--uploaded-prior-to 2026-11-16T00:00:00Z` cutoff is kept as a
      second fence.
    - The Hugging Face files are checked against pinned sha256 values. `models.sh:31` today prints
      `model.safetensors`'s sha256 and checks nothing.
    - The model itself is data, and the helper never runs Python. A conversion that changes a weight shows in S5
      against `ref_gte.npy`, which was computed before the incident. A malformed flatbuffer aimed at the runtime's
      parser is refused by the helper's verifying load (§III.B.2), which §V.1 runs on the merged file.
  - Wait until the incident has a published scope. Releases stay blocked until then.
- **K3. The per-arch `ASSETS` grammar (L2), now that one file serves every arch: simplify it, or keep it?**
  - **Recommended: simplify.** `ASSETS` lines become `<installed name>` alone, with the installed name equal to the
    release asset name. `fetch-bin.sh`, `nativedigest`, `nativesrc`, `releaseassets` and `sc-doctor` lose the per-arch
    field and its tests. Nothing else uses the per-arch form (`feov-ocr`'s `ASSETS` is empty).
    - Cost: `fetch-bin.sh` is generated into three plugins' `hooks/`, so the change reaches every plugin's hook
      script. It re-arms the release-fuzz path filter (§V.5). It needs the live harness tests only if hookcore's
      Antigravity paths move, and they do not.
    - FEOV's own `fetch-bin.sh` ships in the same plugin version as its `ASSETS`, so the two always agree.
    - The other reader is cross-plugin: `sc-doctor` (prosthetic-conscience) reads FEOV's installed `ASSETS`. Version
      skew either way is residue:
      - **Old `sc-doctor`, new FEOV.** An installed older `sc-doctor` takes the line's `<GOARCH>=` field as the export
        (`doctor/main.go:142-150`). An arch-less line gives it an empty export, so it cannot name or fetch the model
        for `--fix`.
      - **New `sc-doctor`, installed FEOV 1.75.0.** The new reader takes `gte-small.int8.ort` as the release asset
        name. 1.75.0 publishes only `gte-small.int8.amd64.ort` and `gte-small.int8.arm.ort`, so `--fix` cannot fetch
        1.75.0's model until FEOV is updated. The new reader refuses a line with extra fields, naming it, and never
        guesses.
    - So the recommended option ships with a prosthetic-conscience release alongside the FEOV release that carries
      it. Releases are gblock's call. Fork F-c decides whether this waits on the unpause.
  - Keep the grammar and write `gte-small.int8.tflite amd64=gte-small.int8.tflite arm64=gte-small.int8.tflite`. Less
    churn now, no skew, and a per-arch mechanism with no per-arch user stays in nine readers.
- **K4. S5's bar: keep 0.984 / 0.966 (`vecembed/realhelper_test.go:29-30`), or raise it to the new engine's measured
  values?**
  - **Recommended: raise it to mean ≥ 0.999, min ≥ 0.995.** Measured: 0.99958 mean on every target, worst min 0.9964
    on windows-arm64. S5 was written as "the measured values" of the ONNX exports.
    - Kept at 0.984 / 0.966, it would pass a LiteRT build whose mean error (1 − mean) grew about 38× (0.00042 to
      0.016), and whose worst error (1 − min) grew about 9× (0.0036 to 0.034), before saying anything.
  - Keep 0.984 / 0.966: the retrieval-quality result that justified 8-bit (SciFact, NFCorpus, 2026-11-04) was measured
    at that fidelity, so anything above it is already good enough for search.
- **K5. S6 on x64 without AVX-512: one bar, or a bar per CPU class?**
  - **The facts:**
    - The static build, the form that ships, did **4.83** chunks/s on an EPYC 7763 (windows-amd64, run 47494023929).
      That is under 5.0; ONNX Runtime's helper did 7.1 there.
    - The 5.4–5.6 in `embed-bench2/RESULT.md` on AVX2-only x64 is the PyPI wheel's (ai-edge-litert 2.3.0), not the
      static build's.
    - GitHub's x64 pool serves EPYC 7763 parts. The static one-file model on linux-amd64 with AVX2 only is
      unmeasured (U8).
    - `TestEmbedSpeedMeetsS6` returns to `NATIVE_RUN_MUST_PASS` (B.7).
  - **Recommended: a bar per CPU class.** S6 stays 5.0 where AVX-512 is present (`cpu.X86.HasAVX512F`, already read by
    `cpuDesc`, `vecembed/cpu_test.go:75`). Where it is absent, the bar is set from §V.4's measurement of the static
    one-file model on linux-amd64 AVX2-only, at about 0.9× the measured figure. The regression is then a documented
    bar, and a release does not turn on which CPU the runner drew.
  - Keep 5.0 on every draw. Then **a must-pass red on linux-amd64 is expected whenever an AVX2-only CPU is drawn**,
    and that red blocks the release until a re-run draws an AVX-512 part. It states the truth about those users, but
    it makes the release gate a lottery over runner hardware.
  - A third choice belongs to gblock, not to this plan's author: a faster engine path on AVX2, such as more threads or
    a different quantization. That is a design change and would need new measurement.
- **K6. Upstream availability: mirror the 16 sources, or accept the risk?**
  - The 16 sources are the 12 commit-pinned repositories and up to 4 configure-time downloads (§II.1). Two of the
    downloads are already served by Google's `storage.googleapis.com/mirror.tensorflow.org` (OouraFFT,
    ARM_NEON_2_x86_SSE). pthreadpool and FP16 come from GitHub archive URLs.
  - **Recommended: accept now, mirror later if it recurs.** Every source is fetched by commit or checked by hash, so a
    mirror cannot substitute content. The risk is availability only, and a mirror is one more one-time release to
    maintain.
  - Mirror now: a one-time release on this repository holding a `git archive` tarball per pinned commit and a copy
    of each of the 4 downloads, each pinned by sha256 in `native/feov-embed/PINS.txt` in main's existing
    `<sha256> <file> <url>` grammar. The 4 downloads are redirected with `FETCHCONTENT_SOURCE_DIR_*` or a patched
    URL. The mirror covers all 16.
- **K7. Where the conversion recipe lives, and who runs it.** AGENTS.md: "Committed tooling is Go … never Node/`.mjs`".
  The converter is Python; litert-torch has no other front end.
  - **Recommended: the recipe stays off main, frozen at a tag.**
    - The model's one-time release (as F10) is tagged on a commit of a `model/gte-small-litert` branch that holds
      exactly the recipe: `models.sh`, `shrink.py`, `idsio.py`, the hash lock, and the quarantined workflow (K2).
    - The release notes name the commit, the run id and every input's sha256. main pins only the output's sha256 and
      URL.
    - The recipe is reviewable at the tag, never rebuilt by a release, and never in the helper's source digest.
  - Commit the recipe under `native/feov-embed/model/` with a Python exemption to the Go-only rule, run by a
    `workflow_dispatch` job on main. It then enters the source digest (`nativedigest` hashes `native/<helper>/**`), so
    a comment edit to the recipe re-keys every cached vector.
  - Re-convert in every FEOV release. This is only possible if two conversions are byte-identical, which is
    unmeasured (§III.A.2 measures it). If they are not, F10's reasoning holds for this model as it did for the ONNX
    exports. It would also put the Python inputs in the release job, which K2's quarantine forbids.
- **K8. The old model release `model-gte-small-v1`: delete it once a LiteRT FEOV release ships, or leave it?**
  - **Recommended: delete it then.** Nothing reads it once Part B lands: FEOV 1.75.0 carries its own copies of both
    exports, so no published release depends on it. A stale model release next to the new one invites a wrong pin.
    Deleting a release is irreversible and outward-facing, so it is listed as his.
  - Leave it: it costs nothing, and it is the provenance record of what 1.75.0 shipped.
- **F-a. The grain of the startup refusal (E5): the exact measured plan, or a property-level check?**
  - **Recommended: property-level.** Every heavy op (`FULLY_CONNECTED`, `BATCH_MATMUL`, the quantize and dequantize
    ops) sits inside the XNNPACK delegate's node, and no builtin node outside it is one of those. That is checked per
    signature and refused with the op's name.
    - It still catches the failure that matters: a builtin fallback for the matmuls.
    - It does not refuse a CPU where XNNPACK partitions the cheap ops differently. Residue: a light op left outside
      the delegate passes, which costs a little speed and is visible in S6.
  - Exact: exactly 1 XNNPACK node and 6 builtin nodes, as every bench run logged. It is simplest to state, but it
    hard-refuses vector search on any user CPU where XNNPACK makes a different partition. CI draws only the CPUs it
    draws, so such a CPU may never have been seen before a user hits it. The refusal is loud, but it takes away a
    feature that would have worked.
  - Under the persistent shape the check runs once per helper start, before the socket is bound, so its cost is
    paid once per idle window and its refusal reaches the `feov-record` that started the helper (E5).
- **Allocation is eager, and not a fork.** The old F-b asked whether each spawned process should allocate all 8
  signatures or only the ones it used, because every command paid the allocation. A persistent helper pays it once per
  start, and the eager shape is the measured one (185.0 ms, RSS 257–303 MB). It stays eager; E4's cold query
  measures the one cost it still adds.
- **L1. The helper's key: who shares one helper?**
  - The key names one helper: the user, the resolved path of the helper executable `Locate` found
    (`client.go:181-210`), the compiled source digest and asset sha256s, and `GOOS-GOARCH`. It is hashed to 16 hex
    digits, which name the socket, lock, log and capture files (§III.B.9).
  - **Recommended: per user and install, as above.** Every seat and every session of one user running one installed
    version shares one helper, which is what makes the memory one process (E14) and the warm path warm.
    - The path is in the key because a fake helper carries the real digest under the real name
      (`vecembedtest/fake.go:13-20`): keyed by digest alone, a test, or a universe's isolated install, would connect to
      the user's live real helper and pass against it. With the path, each install, each test directory and each
      universe has its own helper.
    - The arch is in the key because one model now serves every arch, so the handshake's asset sha256 no longer
      tells an amd64 helper from an arm64 one (Rosetta), and `ModelIDFor` keys vectors by target
      (`vecembed.go:75-77`).
  - Per session: one helper per Claude or Antigravity session. Memory multiplies by sessions, and the session id is
    not something `feov-record` can read reliably for every caller (hooks, setup, tests).
  - Per run directory: the socket in the run's directory. Seats of one run share; the lifetime is tied to the run.
    Run directories are deep, and macOS's socket path limit is 104 bytes (R17).
- **L2. Where the socket lives.**
  - **Recommended: a per-user runtime directory, created mode 0700, the files named by the key.**
    - Linux: `$XDG_RUNTIME_DIR/feov/` when it is set, otherwise `os.TempDir()/feov-<uid>/`.
    - macOS: `os.TempDir()/feov/` (`$TMPDIR` is per user under `/var/folders`, about 49 bytes, leaving the path under
      104).
    - Windows: `os.TempDir()\feov\` (per user).
    - The client refuses a directory it does not own or that others can write, naming it, rather than connecting
      through it. `NATIVE_HELPER_RUNTIME_DIR` overrides the directory for tests; like `NATIVE_HELPER_DIR`
      (`client.go:26-29`) it has no `FEOV_` prefix, so the agent sessions' environment sweep does not unset it.
  - Under the plugin root, beside the executable: one directory per install, but Claude's cache paths
    (`~/.claude/plugins/cache/special-circumstances/frank-exchange-of-views/<version>/libexec/`) leave little of
    macOS's 104 bytes, and an installed plugin root is not a place for per-user runtime state.
- **L3. The idle period.**
  - **Recommended: 10 minutes**, a Go constant passed to the helper on its command line by the client that starts it.
    A test passes a short one.
    - The cost of a wrong guess either way is bounded: too short, and the next search pays a cold start, about 0.5 s
      (E4); too long, and about 260–300 MB stay resident on an idle machine.
    - A debate's seats search intermittently within sittings; the gaps between one seat's calls were not measured.
  - 2 minutes: less idle memory, more cold starts inside a sitting.
  - 60 minutes: nearly always warm across a run; the memory is held through the lead's long pauses.
- **L4. Concurrency inside the helper.**
  - The helper today serves one request at a time on one thread (`SetIntraOpNumThreads(1)`, `main.cpp:211`;
    `frame.cpp:397-475`), and the per-request stderr capture repoints fd 1 and fd 2 process-wide
    (`frame.h:91-105`), so two requests cannot run at once in one process without losing each other's stderr.
  - **Recommended: one engine, requests served one at a time across connections, in arrival order.** A single
    thread polls the listening socket and every open connection and serves one whole request before reading the
    next, so a long-lived connection cannot starve the others (§III.B.9).
    - Memory stays one helper (E14). The capture keeps working unchanged.
    - Throughput under load drops: N seats embedding together share one core's worth of engine, where today they get
      N helpers. A queued request waits for the ones ahead; the largest request is bounded by a quarter of the
      deadline (`vecembed/realhelper_test.go:23-25`), and a 16-text batch of 200-word chunks takes about 3 s at S6's
      5 chunks/s. §V.3 measures queueing with four clients.
  - A pool of k engines: k × 257–303 MB, k requests at once, each with its own capture; more code in the helper.
  - One engine with XNNPACK threads (`SetNumThreads(k)`): faster single requests, one request at a time. Unmeasured
    for this model, and threads compete with the seats' own work.
- **L5. Windows transport: AF_UNIX sockets, or named pipes?** No Windows measurement exists for either, and this
  machine cannot take one.
  - **Recommended: AF_UNIX on Windows as on Linux and macOS**, proven by §V.11 on both Windows legs and the
    servercore container before Part B leaves draft; a failure there returns this fork to gblock with the error.
    - One code path in the helper (BSD sockets; Winsock's AF_UNIX is in Windows 10 1803 and Server 2019 and later)
      and one in Go: `net.Dial("unix", …)` and `net.Conn` deadlines. That Go's `net` supports `unix` on Windows is
      from knowledge, not observed here (U14).
    - Cost: `feov-embed.exe` imports `ws2_32.dll`, which `PELibAllowed` must admit for `feov-embed`
      (`scripts/internal/staticproof/staticproof.go:158-172`). The stale-socket cleanup is the same as on Unix.
  - Named pipes: no stale file, exclusivity from `FILE_FLAG_FIRST_PIPE_INSTANCE`, per-user default ACL, and only
    `kernel32.dll`. But a second code path on both sides: the helper's overlapped pipe server, and on the Go side,
    with CGO off, `golang.org/x/sys/windows` (already in `tools/go.mod:20`) driving `CreateFile` on `\\.\pipe\…`,
    whose deadline behaviour through `os.File` is unverified. The `go-winio` package that wraps it is Microsoft's.
- **L6. `feov-ocr`: adopt the persistent lifecycle now, or stay a child per command?**
  - `feov-ocr`'s start-up cost was never measured, and `tessocr` already keeps one client for the life of a process
    (`tessocr/client.go:46-58`), so a multi-page reading spawns once.
  - Where the socket server lives follows from this fork. `native/frame/**` is in every helper's digest
    (`nativesrc/nativesrc.go:65-67`), and `feov-ocr`'s digest is in every OCR golden's line 1 and every cached reading
    (`tessocr/tessocr.go:68-75`; `scripts/check/gates.go:336-337`).
  - **Recommended: `feov-ocr` stays a child per command for now.** The server is written once, as a transport over
    `frame`'s codec, and lives in `native/frame/`, because it is the frame protocol's and a second helper may take it;
    Part B already moves the OCR goldens once (K9), so putting it there costs no extra re-key now. §V.12 measures
    `feov-ocr`'s spawn-to-handshake on every target, and a follow-up proposes the switch if that cost is material.
    `nativehelper` then holds two transports behind one `Client`, chosen by a field on the helper's compiled pins,
    never by its name (§III.B.10).
  - Adopt now: one lifecycle for both helpers, one transport in `nativehelper`. It changes OCR's crash semantics
    (a page that crashes Tesseract fails every queued reader), holds Tesseract's memory across idle periods, and
    rests on no measurement.
  - Keep the server under `native/feov-embed/`: no OCR re-key from later server edits, but the frame protocol's
    transport lives in one helper's directory.
- **L7. A stuck helper: who kills it?** A client is not the helper's parent unless it started it, so it cannot reap
  it, and killing it fails every other client's queued request.
  - **Recommended: the helper kills itself.** A watchdog thread exits the helper, writing the reason as its last log
    line, when one request has executed for longer than `DefaultDeadline` (120 s, `client.go:37-39`) or the serving
    loop has not returned to its poll for that long. The client's own deadline stays 120 s, now counting the wait in
    the queue; when it passes, the client reports `helper-deadline` and closes its connection, and kills nothing.
    - It is exact about execution time, which only the helper can see, and it never kills on queue length.
    - `TestADeadlineKillsAndNames` (`client_test.go:154`) splits in two: the client's deadline names and closes; the
      helper's watchdog exits and names. `OpSelftestSleep` (`frame.go:63`) drives both.
  - The client kills by pid on its deadline: the pid comes from the lock record, valid only while the lock is held.
    It also kills a helper whose queue is merely long, failing every other seat's request.
  - Both: the watchdog, and a client kill only when the handshake itself goes unanswered for the deadline.
- **Not offered.** A per-call fallback when the socket cannot be used (permission, path length, a harness that
  forbids Unix sockets): it would make a broken persistent helper read as a slow search, and keep two lifecycles for
  one helper. Such a failure is a named error (E12); if a harness this suite supports forbids the socket, that is a
  finding for gblock with the measurement (R16), not a code path.
- **F-c. K3's grammar change: inside Part B, or its own PR after it?**
  - **Recommended: its own PR, after Part B.** Part B keeps the per-arch grammar, with both arches naming one file.
    The unpause and the FEOV release then wait on nothing cross-plugin. K3's simplification lands next, with its
    prosthetic-conscience release.
  - Bundled: one concept in one PR. But the FEOV release that unblocks everything then waits on a coordinated
    prosthetic-conscience release.
- **K9. Where `feov-embed`'s build lives: split it out of `native/build.sh`, or edit it in place?** Every helper's
  digest covers `native/build.sh` and `native/PINS.txt` (`nativesrc/nativesrc.go:65-67`), and `tessocr.Identity()` carries
  `feov-ocr@<digest[:12]>` (`internal/tessocr/tessocr.go:68-75`). So any edit to `build.sh` moves `feov-ocr`'s
  identity, line 1 of all 65 corpus goldens (13 pages × 5 targets), and every cached OCR reading
  (`scripts/check/gates.go:336-337` says the same). Part B edits `build.sh` once either way, to delete ONNX Runtime.
  Under L6's recommendation Part B also adds the socket server to `native/frame/`, which moves `feov-ocr`'s digest in
  the same PR, so the goldens still move once; every later edit to the server moves them again, which L6 accepts.
  - **Recommended: split.** Part B moves the LiteRT build into `native/feov-embed/build.sh`. `native/build.sh` keeps
    the shared toolchain and dispatch, and it sources the helper's script. `nativesrc.Inputs` is unchanged: the new file
    is under `native/feov-embed/**`. The OCR goldens move once, in Part B. A later change to the LiteRT build recipe (a flag, a
    workaround, a new target fix) then leaves OCR untouched. In place, every such edit to `build.sh` re-reads every
    cached page. A pin bump in `native/feov-embed/PINS.txt` touches only `feov-embed` either way.
  - Edit in place. That is less structure, but every future `feov-embed` build-recipe change re-keys OCR.
  - Either way, Part B's goldens refresh in two passes. `TestCorpusGoldens` is in `NATIVE_RUN_MUST_PASS`
    (`hooks.yml:404`), and the `ocr-corpus` job (`hooks.yml:581-620`, linux-amd64) runs the same goldens:
    1. The PR's first `native-run` and `ocr-corpus` are red on the goldens, by design.
    2. Commit line 1 of each golden from that run's `corpus-readings-<target>` artifacts (`hooks.yml:487-491`), after
       checking that each differs from main on line 1 only.
    3. Re-run: green.

## II. Technical Context

### 1. The engine

- **LiteRT v2.3.0** (`google-ai-edge/LiteRT` at `4352e261d3f1b3cda00345db5dbd75859d3bf0d3`), built from its `tflite/`
  CMake tree (target `tensorflow-lite`) against **TensorFlow** `a344c313f75bbe28d00abe63f5d49cd6f233b6d0` (tag
  v2.21.0-rc0). Each CMake `FetchContent` dependency is replaced by a commit-verified checkout through
  `FETCHCONTENT_SOURCE_DIR_<NAME>`:

  | Dependency | Commit |
  |---|---|
  | abseil-cpp | `5650e9cf…` |
  | flatbuffers | `18724097…` |
  | eigen | `ea13a98d…` |
  | farmhash | `0d859a81…` |
  | FP16 | `0a92994d…` |
  | gemmlowp | `16e8662c…` |
  | ml_dtypes | `00d98cd9…` |
  | cpuinfo | `8ce83db8…` |
  | ruy | `3286a34c…` |
  | XNNPACK | `d89ef666…` |

  Full commits are in `bench/embedstatic/PINS.txt` on `e477c87e4`, records at lines 5–6 and 10–19 (line 22, CTranslate2, is not part of this build).
- **Options** (bench `build.sh` on `e477c87e4`, `:87-92`):
  - `TFLITE_ENABLE_XNNPACK=ON`, with GPU, NNAPI, external delegate, install and benchmark off.
  - On Windows: `TFLITE_ENABLE_MMAP=OFF` and `ABSL_MSVC_STATIC_RUNTIME=ON`.
  - On windows-arm64: `XNNPACK_ENABLE_ARM_FP16_SCALAR/VECTOR=OFF` and `XNNPACK_ENABLE_ARM_BF16=OFF`, because MSVC has
    no `arm_fp16.h` and rejects the bf16 NEON initializers. The int8 dynamic-range model runs f32 and qd8 kernels only.
- **Toolchains: main's, unchanged.**
  - zig 0.17.0 and cmake 4.4.3 (`native/PINS.txt:1-3`) for linux-amd64, linux-arm64 and darwin-arm64, cross from
    ubuntu-24.04.
  - MSVC on the target's own Windows runner, `CMAKE_MSVC_RUNTIME_LIBRARY=MultiThreaded`.
- **Fixes the bench found necessary** (each with its failing run in the bench ledger):
  - Linux:
    - `-DFLATBUFFERS_LOCALE_INDEPENDENT=0`, because musl has no `strtoll_l` (run 47491885862).
    - `-D_GNU_SOURCE` for C, for XNNPACK's `clock_gettime` under `-std=c99` (run 47492394724).
  - darwin:
    - an `install_name_tool` stub for CMake's ASM configure (run 47494023929).
  - cross builds:
    - a host `flatc` built from the pinned flatbuffers (`TFLITE_HOST_TOOLS_DIR`).
    - the zig `-march`→`-mcpu` wrapper, which main already has as `marchfix` (`build.sh:552-560`).
  - all targets: `-ffunction-sections -fdata-sections`, with `--gc-sections` on ELF and `-dead_strip` on Mach-O.
- **Fetch policy.** The bench's `check_fetches` is main's `ort_check_fetches` rule (`build.sh:155-172`) applied to
  LiteRT's configure. It refuses every `download-*.cmake` without a hash check, every `gitclone-*.cmake`, and any
  `github.com/microsoft` URL. LiteRT's configure made these hash-checked downloads, and 0 clones:

  | Download | URL | linux-amd64 | windows-arm64 |
  |---|---|---|---|
  | pthreadpool (a 13th repository, not in the commit pins) | `github.com/google/pthreadpool/archive/15a6644ba1c45f1acc16ac1e883efc3e56c6bed2.zip` | yes | yes |
  | FP16 (the commit `fp16_headers` also pins) | `github.com/Maratyszcza/FP16/archive/0a92994d729ff76a58f692d3028ca1b64b145d91.zip` | yes | yes |
  | OouraFFT v1.0 | `storage.googleapis.com/mirror.tensorflow.org/github.com/petewarden/OouraFFT/archive/v1.0.tar.gz` | yes | yes |
  | ARM_NEON_2_x86_SSE | `storage.googleapis.com/mirror.tensorflow.org/github.com/intel/ARM_NEON_2_x86_SSE/archive/a15b489e1222b2087007546b4912e21293ea86ff.tar.gz` | yes | no (x86 only) |
  | count line | | "hash-checked downloads: 4; git clones: 0" | "hash-checked downloads: 3; git clones: 0" |

  The sources are the saved `fetches.txt` files:
  - linux-amd64: `~/.claude/scratch/embed-static/runs/47491885862/build-litert-linux-amd64/fetches.txt`, and the same
    list in run 47492992110.
  - windows-arm64: `~/.claude/scratch/embed-static/runs/47494023929/dl-windows-arm64/build-litert-windows-arm64/fetches.txt`.

  The linux-arm64, darwin-arm64 and windows-amd64 lists were not saved (U6). By the x86-only rule above, linux-arm64
  and darwin-arm64 are expected to match windows-arm64 (3 downloads), and windows-amd64 to match linux-amd64 (4).
  - Part B records every leg's list in `native-build`'s log.
  - Part B feeds these four to the LiteRT build through `FETCHCONTENT_SOURCE_DIR_*` or a pre-populated download
    directory, so the configure makes 0 downloads of its own, and pins each in `native/feov-embed/PINS.txt` as a
    `<sha256> <file> <url>` record **only if the build reads it from there**. A pin no build step reads is not added:
    it would be a hash nothing checks. If the configure cannot be fed (measured in Part B's first `native-build`,
    §V.6), no record is added, `check_fetches` and CMake's own hash check stay the guard, and the PR says so.

### 2. The model

- **Source.** `thenlper/gte-small` at Hugging Face revision `17e1f347d17fe144873b1201da91788898c639cd` (bench
  `models.sh:27`).
- **Conversion.** litert-torch 0.10.0 exports one module with 8 signatures, `L64` … `L512` (`shrink.py:139-145`).
  ai-edge-quantizer 0.10.1 applies `dynamic_wi8_afp32`: int8 per-channel weights, activations quantized at run time.
  The packages are pinned by version and by `--uploaded-prior-to 2026-11-16T00:00:00Z` (`models.sh:14`, `:34-35`), on
  torch 2.14.1 from the PyTorch CPU index.
- **Merge** (`shrink.py` `merge()`, `:51-127`). Three steps, none of which changes what a tensor holds:
  1. Identical buffers are stored once.
  2. Each shorter signature's position and token-type constants point into the 512 signature's buffer. There are 16
     float32 `[1,L,384]` constants in all, two per signature. The 14 of the 7 shorter signatures are each a byte
     prefix of the 512 copy and are merged into it. The runtime reads only `required_bytes <=
     bytes`.
  3. Identical quantization tables and strings are written once.

  Tensor names are dropped; signatures address their inputs and outputs through `SignatureDef`. The result is
  **36,159,384 B** (`a_sigs_nonames`). Its fidelity and XNNPACK plan are identical to the 8-file baseline, and its
  speed matches the baseline on the same runner (`litert-shrink/RESULT.md`, Final).
- **Measured on:** linux-amd64, linux-arm64 and darwin-arm64 only (run 47553435758). Windows last ran the unmerged
  50,892,744 B form, in run 47549003013 (U1).
- **Converted once, on linux-x86_64; the same file runs on every arch.** The ONNX exports differed per arch
  (`plans/native-helpers.md` L2). These do not.

### 3. What crosses the boundary: unchanged

- **Go owns length.** `Tokenizer.Encode` truncates to `maxLen` = `MaxIDs` = 512 (`vecembed/tokenize.go:161-174`,
  `vecembed.go:23`).
- **Go sends** int64 ids and an all-ones int64 mask of the exact length, with no padding (`vecembed.go:109-117`).
  The helper today builds a `{1, n}` tensor of that exact shape (`native/feov-embed/main.cpp:260`).
- **Signature choice and padding are therefore the helper's** (§III.B.2). Go has no notion of buckets, and adding
  one would put engine knowledge in the client.

### 4. Constraints carried from `plans/native-helpers.md`

- Tests refuse the network.
- `NATIVE_HELPER_DIR` names a prebuilt helper (§II.4 there).
- The thin-kernel rule (§I.1 there): bucket choice, padding and pooling are kernel mechanics of one op. No retrieval
  logic moves into C++.
- No schema change and no epoch bump. The cache key is `ModelIDFor(digest, goos, goarch)` =
  `"gte-small-int8@" + digest + "+target@" + goos-goarch` (`vecembed.go:75-77`). The digest covers
  `native/feov-embed/**`, including `PINS.txt` (`nativesrc.go:65-67`). Every `.vec` and `report_vecs.bin` written by
  the ONNX helper therefore misses on its header check (`hybridsearch/cache.go:146-176`) and is re-embedded once.
  That is a cost of one embedding pass per cached source, and no migration.

### 5. Today's lifecycle on main, and what a shared helper breaks in it

- **One child per `Client`.** `nativehelper.Client` spawns its helper on first use, re-spawns after a failed request,
  and serialises requests behind an in-process mutex whose wait the deadline does not count (`client.go:72-83`,
  `:229-273`, `:305-328`). `spawn` makes a temporary directory, two pipes and the child, and passes the capture path in
  the child's environment (`:454-492`). `Close` closes stdin and gives the helper `closeGrace` (2 s) to exit before
  killing it (`:330-341`, `:547-560`). The helper exits on stdin EOF (`frame.cpp:413-414`).
- **Who constructs one.** `vecembed.New` (`vecembed.go:48-59`, through `Default`, `:79-82`) is called at four sites,
  each with `defer emb.Close()`:
  - `cli/seat/reportsearch.go:60`, `show report --search`: the path the 424.8 ms was measured on;
  - `fetchcache/sourcevectors.go:128`, `prewarmSourceVectors`, reached from `fetchcache.go:867` and, through
    `prewarmReadingVectors` (`sourcevectors.go:137-141`), from `pageread.go:536` and `readscanned.go:234`;
  - `sourcevectors.go:153`, `SearchSourceHybrid`; `sourcevectors.go:196`, `SearchCrossSourcesHybrid`.

  `setup`'s preflight starts every helper this binary has pins for, beside the run's record binary, then closes it
  (`setup/run.go:409-425`). `nativehelper.Require` starts one for a real-helper test (`require.go:34-68`).
  `tessocr.getClient` keeps one `feov-ocr` client for the process's life (`tessocr/client.go:46-58`).
- **What a shared, long-lived helper breaks** (each is answered in §III.B.9–B.10):
  1. *The spawner owns stderr and the capture.* The child's stderr is a pipe into the spawning process
     (`client.go:475`), and the capture file lives in a temporary directory that process deletes (`:455`, `:544`).
     When the spawning `feov-record` exits, a shared helper's next stderr write hits a closed pipe, and its capture
     path is gone.
  2. *The capture is process-wide.* `Capture::begin` repoints fd 1 and fd 2 at one file for one request
     (`frame.h:91-105`), so one process can run one request at a time (fork L4).
  3. *The client truncates the capture* before each request (`client.go:368-373`); several clients sharing one
     helper would truncate each other's.
  4. *A crash is reaped by the parent.* `ErrCrashed` carries `Exit` and `Stderr` from `reap` (`:405-413`, `:498-514`),
     which only the helper's parent can call. A client that did not start the helper sees only a closed connection.
  5. *A deadline kills.* An overrun kills the child (`:394-397`). A shared helper's kill fails every other client's
     queued request, and a queued request's wait counts against its deadline, which today excludes only the in-process
     lock (`:72-73`; `TestTheDeadlineExcludesTheWaitForTheLock`, `client_test.go:418`).
  6. *The working directory.* The helper's third model candidate is the bare file name in its working directory
     (`main.cpp:168`); a long-lived helper would inherit a seat's run directory as that.
  7. *Fakes carry the real identity.* The test fake reports the real digest and asset sha256s
     (`vecembedtest/fake.go:13-20`), so a helper found by digest alone could be the user's live real one (L1).
  8. *The servercore leg has no Go* (`nativehelper/realhelper_test.go:8-10`), so lifecycle tests that must pass
     there drive the real helper, never a fake.

### 6. Delivery at install, and draft plan #1994

- `fetch-bin.sh` installs each helper named by `native/*/ASSETS` and each file its `ASSETS` lists, verifies every one
  against the release's `SHA256SUMS` before installing any, and installs all or none
  (`fetch`, `scripts/fetchbingen/fetch-bin.sh:215-336`). Its guards run it on the first hook event after an install or a
  version change; `sc-doctor -fix` does the same job (`plans/plugin-bin-folder.md` on `plan/plugin-bin-folder`
  `35e245678`, §II "`hooks/fetch-bin.sh` installs the release assets"). That is ruling 4's delivery at install:
  nothing is downloaded when a search first needs the helper.
- `feov-embed` is static (ruling 1): there is no separate library file to deliver, pin or load by path. The
  executable and the model are the two assets, as today.
- **#1994** (draft, ruled option B) moves every shipped binary from `bin/` to `libexec/` and runs each by path. Its
  census lists the native helpers among FEOV's carriers (its K8 row) and does not move their lookup:
  `Locate` looks beside the running executable (`client.go:181-210`), and the helper looks for its model beside
  itself (`main.cpp:166-167`), so both follow `feov-record` into `libexec/` without an edit. This plan adds no `bin/`
  literal. Ordering: Part B and #1994's L2 are independent. K3's grammar PR edits `fetch-bin.sh` and `sc-doctor`,
  which #1994's L2 also edits; whichever merges second rebases and regenerates the three copies.
- A running `feov-embed.exe` cannot be replaced on Windows (`fetch-bin.sh:266-267` says so for the install path). A
  persistent helper is running far more often than a per-call child (R18).

## III. Proposed Changes (the spec)

Two parts, shipped in order. Part A has no code on main. Part B is one PR, because the helper swap, the deletions and
the unpause are one concept: until all three land, CI builds nothing and a tag refuses.

### Part A: the model, published once (fork K7 decides where the recipe lives; the steps below assume its recommendation)

1. **[NEW, off main] Recipe branch `model/gte-small-litert`.**
   - It is cut from `bench/litert-shrink` `e477c87e4` and keeps only `models.sh` (its `sigs` path),
     `shrink.py` (`sigs` and `merge`), `idsio.py` and a `workflow_dispatch` workflow on ubuntu-24.04.
   - **The workflow's permissions (K2's quarantine).** The threat is code execution by a Python input on a runner of
     this repository.
     - Workflow level: `permissions: { contents: read }`.
     - Jobs that install or import any Python input (convert, probe): no secret referenced, no `id-token`, and
       `actions/checkout` with `persist-credentials: false`. Their only outputs are an uploaded artifact (the model, its
       sha256, the logs) and the sha256 printed in the log.
     - The probe legs on the five targets run the C++ probe against the artifact and import no Python input.
     - Nothing in these jobs can write to the repository or create a release.
   - It adds a hash lock for every Python input (K2): `requirements.lock` from the bench run's `freeze-venv-litert.txt`,
     installed with `pip install --require-hashes --only-binary=:all:`.
   - It adds a sha256 check of each of the nine Hugging Face files at the pinned revision. Today `models.sh:31` prints
     the safetensors sha and checks nothing.
   - The wrapper names the signature inputs `input_ids` and `attention_mask` and the output `last_hidden_state`. The
     helper looks them up by name and refuses a model without them (§III.B.2).
     - The bench's probe matched inputs by **sorted** name order (`probe.cpp:57`). That is a pattern standing in for a
       schema, and the helper does not inherit it.
     - This one change to the recipe is unmeasured. A2's fidelity run covers it.
2. **[MEASURE] A2, reproducibility and fidelity of the recipe as frozen.**
   - The workflow runs the conversion twice, on two runners, and compares the outputs' sha256 (U3).
   - It runs the bench probe on all five targets with the merged file:
     - fidelity against `ref_gte.npy`;
     - the per-signature execution plan;
     - `tflite::FlatBufferModel::VerifyAndBuildFromBuffer` on the merged file. It must accept it. The bench probe used
       `BuildFromFile`, which skips the verifier, so whether the merge's shared tables and prefix buffers pass the
       verifier is unmeasured (U9).
     - on Windows, the first run of the merged file (U1).
   - Byte-identical conversions reopen K7's third option. Different bytes confirm the one-time release.
3. **[NEW, outward-facing: run only after gblock approves the plan] Release `model-gte-small-litert-v1`.**
   - It is created with `gh release create --latest=false` on the recipe commit (F10's pattern) and holds one asset,
     `gte-small.int8.tflite`.
   - It is created by a separate `release` job, `needs:` the conversion and probe jobs, with `contents: write`. That
     job runs no Python input and installs nothing. It downloads the artifact, compares its sha256 with the value the
     conversion job printed **and with the sha256 each of the five probe legs printed for the file it loaded and
     ran**. Any difference refuses the release, naming the leg: the file published is the file A2 measured. Then it
     runs `gh release create`. The job is gated by a `workflow_dispatch` input that gblock's approval sets, and it can
     also be run by hand by him.
   - Its notes name the commit, the run id, the lock's sha256, the Hugging Face revision and each file's sha256, and
     the output's sha256.
   - Its tag matches no `*--v*` trigger.
   - It is never re-tagged. A new conversion is `-v2`.

### Part B: `feov-embed` on LiteRT (one PR)

```
plugins/frank-exchange-of-views/native/
  build.sh                     [MODIFY] delete every ONNX Runtime region (B.1); with K9, dispatch feov-embed to its own script
  feov-embed/build.sh          [NEW, if K9] the LiteRT build for the five targets (B.1)
  feov-embed/main.cpp          [MODIFY] LiteRT interpreter, signature per length, padding, delegate check (B.2);
                               the persistent entry point: lock, load once, serve the socket, idle exit (B.9)
  feov-embed/PINS.txt          [MODIFY] LiteRT sources and the one model (B.3)
  feov-embed/ASSETS            [MODIFY] one model (K3)
  feov-embed/ops.config        [DELETE] ONNX Runtime's reduced operator set; LiteRT registers the builtin resolver
  frame/frame.h, frame.cpp     [MODIFY] the socket server beside the stdio loop (B.9; L6 decides the directory)
  frame/fuzz_frame.cpp         [MODIFY] fuzzes the server's per-connection frame reader as well (B.9)
plugins/frank-exchange-of-views/tools/internal/nativehelper/
  client.go                    [MODIFY] the socket transport, start-or-connect, the key (B.10)
  socket_unix.go, socket_windows.go, lock_unix.go, lock_windows.go   [NEW] per-OS dial, detach and lock (B.10)
  errors.go                    [MODIFY] ErrCrashed without a parent's reap; the socket refusal's kind (B.10)
  testdata/fakehelper/main.go  [MODIFY] the same serve mode, for the Go-side lifecycle tests (B.8)
  digest_gen.go                [REGENERATE] feov-embed's digest and asset; feov-ocr's digest too (K9, L6)
  require.go                   [MODIFY] Require for a persistent helper stops it at cleanup; K1's EnvPaused goes
plugins/frank-exchange-of-views/tools/internal/vecembed/vecembed.go   [MODIFY] New uses the persistent client; Close's doc (B.10)
plugins/frank-exchange-of-views/tools/internal/setup/run.go           [MODIFY] preflight prints the refusal reason (B.2.3)
tools/internal/tessocr/testdata/corpus/*/reading.*.golden   [REGENERATE] line 1 only, all 65 (K9)
scripts/releaseassets/         [MODIFY] pause removal (K1); ASSETS grammar (K3)
scripts/internal/staticproof/  [MODIFY] feov-embed's PE allowlist (with ws2_32 under L5's recommendation) and size comment (B.6)
.github/workflows/hooks.yml    [MODIFY] unpause, MUST_PASS, native-build timeout (B.7)
```

The four `vecembed` construction sites (§II.5) are unchanged in code: each still constructs, embeds and defers
`Close`, and `Close` now ends that process's connection, not the helper.

#### B.1 Build

- **Deleted from `native/build.sh`:**

  | Lines | What goes |
  |---|---|
  | `:133-135` | `FLATBUFFERS_WHEEL` |
  | `:137-153` | `ORT_UNHASHED_DEPS` and `ort_mirror_unhashed` |
  | `:155-172` | `ort_check_fetches`; its rule moves into the LiteRT build as `check_fetches` |
  | `:174-301` | the Windows MSVC ONNX Runtime branch |
  | `:523-640` | the zig ONNX Runtime build, including `ort_patch`, the mlas patch, the darwin ONNX patches `:561-602`, and the static-library merge `:628-638` |
  | `:642-673` | the darwin `.tbd` stubs for libresolv and Security, if LiteRT's link does not need them (measure by link). The CoreFoundation shim stays: LiteRT's abseil cctz needs it. The bench carries the same `CFTimeZone.h` shim and a six-symbol `CoreFoundation.tbd` (bench `build.sh:185-218`), and its darwin binary imports CoreFoundation and libSystem (`embed-static/runs/47496648102/runlogs/run-darwin-arm64/run-darwin-arm64/imports-litert.txt`). It moves into the LiteRT build with main's shim at `:572-596` |
  | `:675-701` | `-lonnxruntime_static` in the compile and link |
  | `:57-58` | the comment naming ONNX Runtime's intermediates |

  The 16-hex work directory keeps its Windows path-length reason only if XNNPACK's paths need it; the first Windows
  build shows it.
- **Kept:**
  - the shared toolchain, `:303-379`
  - `fetch_pinned`, `fetch_assets` and `ship_assets`, `:79-131`
  - `marchfix`, which moves into the LiteRT build
  - the feov-ocr build, `:381-521`
  - the staticproof call, `:703-710`
- **The LiteRT build** (`native/feov-embed/build.sh` under K9) is the bench's `build.sh` `litert` path with its
  `probe` target replaced by `main.cpp` and `frame.cpp`:
  - Linux and darwin: zig cross on ubuntu-24.04, as today. `releaseassets.BuilderFor` (`releaseassets.go:168-180`)
    is unchanged.
  - Windows: MSVC on `windows-2025` and `windows-11-arm`, with the generator from `vswhere`. That is main's existing
    selection (`build.sh:179-188`), kept.
  - The bench's runs used MSVC 14.52.37025 on `windows-11-arm`.
- **Source fetch.** Each source is fetched by `git fetch --depth 1 origin <commit>` and verified with `git rev-parse
  HEAD`, refusing any `github.com/microsoft` URL. This is the bench's `checkout_sha`; `git` joins `universe.sh`'s
  tool list (`scripts/universe.sh:634-637`) and `docs/local-development.md:110`.
- **Measured build time per leg** (bench runs 47494023929 and 47496648102):

  | Target | Time |
  |---|---|
  | linux-amd64 | 9 min 38 s |
  | linux-arm64 | 9 min 44 s |
  | darwin-arm64 | 11 min 29 s |
  | windows-arm64 | 24 min 56 s |
  | windows-amd64 | 26 min 57 s |

  ONNX Runtime took 22–31 min on Windows (`plans/native-helpers.md` Part 0). `native-build` has no
  `timeout-minutes` today (`hooks.yml:311-386`), so the default is 360 min. Part B sets `timeout-minutes: 75`: about
  2.8× the slowest measured leg, which a wedged build cannot spend six hours past.

#### B.2 The helper (`native/feov-embed/main.cpp`)

The op-16 handler's argument checks (`:238-258`), SHA-256 of the model bytes (`:38-106`), pooling (`:313-332`) and
normalization (`:333-339`) are unchanged. The engine around them changes, and so does the entry point: `main` no
longer calls `serve(DIGEST, {model_sha}, handler)` (`:345`) on stdin; it runs the persistent entry point of B.9,
which does steps 1–3 once per process, then serves the same handler over the socket.

1. **Load, once per process.**
   - Read `gte-small.int8.tflite` (renamed in `:157-185`) from `NATIVE_HELPER_DIR` when set, else beside the
     executable. The third candidate, the bare file name in the working directory (`:168`), goes: a long-lived
     helper's working directory is whatever its starter's was (§II.5 item 6). The helper also `chdir`s to its runtime
     directory (B.9) so it holds no seat's directory open.
   - Hash it **once**, here (ruling 2). The handshake returns that value to every connection; no request re-reads or
     re-hashes the file. The install-time check is `fetch-bin.sh`'s `SHA256SUMS` comparison.
   - Build with `tflite::FlatBufferModel::VerifyAndBuildFromBuffer`: the flatbuffer verifier refuses a malformed file
     before the interpreter reads it.
   - Then `InterpreterBuilder(model, BuiltinOpResolver)`, `SetNumThreads(1)` (fork L4).
2. **Allocate through the interpreter, once, for every signature.** `Interpreter::AllocateTensors()` applies the
   default XNNPACK delegate to every subgraph; `SignatureRunner::AllocateTensors` does not (`probe.cpp:89-91`). Then
   take one `SignatureRunner` per signature.
   - Eager allocation is what was measured: 185.0 ms, RSS 257–303 MB. It is paid once per helper start (§I.4,
     "Allocation is eager").
   - Its share of E4's 1.5 s cold query is unmeasured (U2).
3. **At startup, before answering any handshake, refuse a model that is not the measured one: exit non-zero with
   the reason as the last line written to stderr, and to the log** (E5). Nothing is written after it, so the spawning
   client (B.10) and `setup` take the last non-empty line as the reason; a client queued on the socket reads it
   from the lock record's `reason` field (B.9 step 4). The socket is bound before the load (B.9 step 3), so a client that connected meanwhile waits
   in the backlog and then sees the connection close; no handshake is ever answered by a refusing helper. For each
   signature:
   - exactly two inputs, named `input_ids` and `attention_mask`, rank 2, shape `[1, L]`, type int32 or int64;
   - one output, `last_hidden_state`, float32 `[1, L, 384]`;
   - the signature lengths L, read from the input tensors' dims, never parsed from the key string, form a strictly
     increasing set whose largest is 512 = `MaxIDs`;
   - the execution-plan check fork F-a picks. Property-level: every `FULLY_CONNECTED`, `BATCH_MATMUL`, quantize and
     dequantize op is inside the XNNPACK delegate node. Exact: one XNNPACK node and 6 builtin nodes. The exact shape is
     what every bench run logged for all 8 lengths: on all five targets for the 8-file form (`embed-static/RESULT.md`, grid,
     "backend"), and on the three measured targets for the one-file form (`litert-shrink/RESULT.md`: "1 XNNPACK + 6
     builtin of 672 nodes").

   Go reports the exit as `helper-crashed` on the handshake op, carrying the exit status and the stderr tail. The
   client that spawned the helper is its parent and holds its stderr pipe until its own handshake is answered or
   the helper exits (B.10), so it reaps the process and returns `ErrCrashed` with `Exit`, `Stderr` and `Handshake` set, as
   `client.go:405-412` does today; the error latches for that process (`:254-270`). It never comes back as an empty or
   degraded result. Every later `feov-record` process that needs the helper starts it again and gets the same
   refusal: one failed start, about the load time, per process.

   **`setup`'s preflight must print the reason.** Today it does not. `helperPreflightDetail`
   (`internal/setup/run.go:449-476`) formats an `ErrCrashed` from `Helper`, `Path`, `Exit` and `Op`, then appends
   `Detail`. It drops `Stderr`, so the line reads `helper-crashed, feov-embed at <path>: exit status 1 during
   handshake`, and the refusal's reason is lost.
   - [MODIFY] For an error on the handshake op, append the stderr tail's last non-empty line to that line.
   - [NEW] Test in `internal/setup`: a fake helper (`nativehelper/testdata/fakehelper`) that writes a refusal reason
     to stderr and exits before the handshake. The preflight line must contain that reason. The test fails on main's
     `helperPreflightDetail`.
   - The fake helper learns the misbehaviour "write X to stderr, exit before the handshake" if it lacks it
     (`testdata/fakehelper/main.go`).
4. **Per text.**
   - n = the ids' length. Use the smallest signature with L ≥ n.
   - If n is greater than 512, return an op error naming n. The helper never truncates; Go already did.
   - Fill `input_ids[0:n]` with the ids and the rest with 0 ([PAD]). Fill `attention_mask[0:n]` with Go's mask and
     the rest with 0. Convert int64 to the tensor's type; an id outside int32 is an op error.
   - Invoke, then mean-pool the first n rows of the output over Go's mask and L2-normalize, as today.
   - Padding rows are never pooled. This is the padding rule `litert.py` and `probe.cpp:171-176` measured.

#### B.3 Pins (`native/feov-embed/PINS.txt`)

- **Delete:**
  - `:6-8` the flatbuffers wheel
  - `:9-11` Boost.MP11
  - `:12` `onnxruntime-1.31.1.tar.gz`
  - `:13-14` both `.ort` exports
- **Add:**
  - the 12 source commits;
  - the 4 configure-time downloads of §II.1 (pthreadpool, FP16, OouraFFT, ARM_NEON_2_x86_SSE), as `<sha256> <file>
    <url>` records, **only if the LiteRT build is fed from them** (§II.1); otherwise none of the four is added;
  - one record `<sha256> gte-small.int8.tflite https://github.com/ctoforaday/special-circumstances/releases/download/model-gte-small-litert-v1/gte-small.int8.tflite`.
- **One grammar.** main's readers parse `<sha256> <file> <url>`:
  - `nativesrc.readPins`, `nativesrc.go:129-149`
  - `releaseassets.ExportPins`, `dist.go:62-106`
  - `build.sh` `pin_field`, `:79-108`

  The bench's `<name> <url> <commit>` is a second record shape. Part B adds it as a second record kind in the same
  file, `git <commit> <name> <url>`, read by one new `nativesrc` function. `readPins` refuses a line that is neither
  shape, so a commit record can never be read as a sha256 download.
- `TestNoPinNamesMicrosoft` (E1) reads both kinds.

#### B.4 Assets (fork K3)

- **Under the recommended simplification**, `ASSETS` is `gte-small.int8.tflite`. The per-arch grammar goes from every
  reader:
  - `nativesrc.Assets`, `nativesrc.go:165-209`, which today refuses a line without an arch at `:181-183`
  - `nativedigest -assets -arch`, `nativedigest/main.go:59-78`
  - `AssetPin.SHA256 map[GOARCH]string` and the handshake lookup, `nativehelper/client.go:44-55`, `:292-297`
  - `releaseassets.ReadAssets`, `dist.go:29-60`
  - `fetch-bin.sh:291-302`, in `scripts/fetchbingen/fetch-bin.sh`, regenerated into the three plugin copies
  - `sc-doctor`, `doctor/main.go:45-64`, `:137-160`
  - the install-helpers action, `.github/actions/install-helpers/action.yml:36-66`
  - `scripts/universe.sh:598-655`
  - `fetch-bin-platforms`' fake helper line, `hooks.yml:1489`, `:1501`
- **Under the other option**, only `ASSETS` and `PINS.txt` change.
- **Fork F-c's recommendation** puts the simplification in its own PR after Part B. Part B then writes
  `gte-small.int8.tflite amd64=gte-small.int8.tflite arm64=gte-small.int8.tflite`, and the list above is that PR's.
- **The handshake contract's text** names the ASSETS order:
  - `native/frame/frame.h:12`: "then the sha256 of each extra asset it loaded, in its ASSETS order";
  - `nativehelper/frame.go:27`.

  It is unchanged under both options: one asset, one sha256.

#### B.5 Pause (fork K1)

Under the recommended deletion, every line #1903 added goes (`gh pr diff 1903`, 7 files):

| File | What goes |
|---|---|
| `hooks.yml:36-42` | the env block and its comment |
| `nativehelper/require.go` | `:9-11` `EnvPaused`, `:22-31` its doc bullet, `:44-49` the skip case |
| `nativehelper/client_test.go:547` (the `paused` field), `:556-557`, `:563`, `:570-572` | the two paused cases and their env filtering |
| `releaseassets/releaseassets.go:143-166` | `EnvPaused`, `Unpaused` |
| `releaseassets/main.go:76`, `:104-121` | the `pausedList` parameter and its print |
| `releaseassets/paused_test.go` | the whole file |
| `releaseassets/scope_test.go:87`, `:112`, `:117` | the extra argument |

Under "keep", only `hooks.yml:42` empties and its comment loses the ONNX Runtime sentence.

#### B.6 staticproof

- `PELibAllowed`'s `feov-embed` case (`staticproof.go:163-171`) admits advapi32, dbghelp and
  `api-ms-win-core-path-l1-1-0`, which are ONNX Runtime's.
- LiteRT on windows-arm64 imports KERNEL32 and ADVAPI32 only
  (`embed-static/runs/47496648102/runlogs/run-windows-arm64/run-windows-arm64/imports-litert.txt`). windows-amd64's
  imports were not saved (U4).
- Under L5's recommendation the helper's AF_UNIX server imports `ws2_32.dll`, which the case admits for
  `feov-embed` only; under named pipes it adds nothing beyond `kernel32.dll`.
- Part B narrows the case to exactly what both Windows legs' `dumpbin /dependents` show. `TestTheEmbedAllowlistIsItsOwn`
  (`allowlist_test.go:29-44`) follows the list, and the package doc (`staticproof.go:1-11`) follows it too. An admitted
  DLL that nothing imports is an allowance nobody checks.
- **The size bound stays 8 MiB** (`staticproof.go:29`).
  - The largest LiteRT binary measured is the bench **probe**, at 6,501,744 B on linux-amd64 (`embprobe-litert`, run
    47553435758), a ratio of 1.29.
  - The helper links the same engine with `frame.cpp` in place of the probe's I/O, so its size is expected to be
    close. It is unmeasured until `native-build` runs (§V.6).
  - The comment's figures (`:23-27`) become the helper's measured ones.
- **The Mach-O local-symbol figure** in `machOMaxLocalSyms`'s comment, "232 (feov-embed)" (`staticproof.go:77-79`), is
  re-measured on the darwin-arm64 helper. The bound (`:80`) changes only if the stripped helper exceeds it.

#### B.7 Workflow (`.github/workflows/hooks.yml`)

- **Pause:** `:36-42` per K1.
- **`NATIVE_RUN_MUST_PASS`** (`:397-412`) gets back the six names #1903 removed:
  - `TestEmbedWithBuiltHelper`
  - `TestTokenizerParity400`
  - `TestEmbedFidelityMeetsS5`
  - `TestEmbedSpeedMeetsS6`
  - `TestEveryEmbedOpFitsTheDeadline`
  - `TestEmbedLoadsTheExportForItsArch`, under its new name (B.8)

  and the new tests that run against the real helper (B.8), each of which can run in the servercore container
  because it drives the built `feov-embed`, not a Go-built fake:
  - `TestEveryRefusedModelNamesItsReason`, `TestTheDelegateKnobIsRefused` (E5)
  - `TestASecondCommandReusesTheHelper` (E8), `TestConcurrentFirstUsesStartOneHelper` (E9),
    `TestAnIdleHelperExitsAndRestarts` (E10), `TestAKilledHelperLeavesNothingThatFailsTheNext` (E11),
    `TestAHelperCrashIsContainedAndNamed` (E12), `TestAStuckRequestEndsTheHelper` (L7)

  `TestEveryMustPassNameIsATest` (`releaseassets/native_test.go:98-123`) guards the names. A real-helper test left
  off the list would be skipped by a missing helper and read as a pass.
- **`native-build`** (`:311-386`) gets `timeout-minutes: 75` (B.1). Its steps are unchanged.
- **`native-run`, `native-fuzz`, `release`:** unchanged in shape.
  - `native-run` sets `NATIVE_HELPER_RUNTIME_DIR` to a directory under `$RUNNER_TEMP` (short enough for macOS's
    104-byte socket path), so a leg's helpers are its own, and its last step stops any helper still running there.
  - `native-fuzz` runs the server's frame reader target (B.9) beside the codec's.
  - The release download merges every `native-*` artifact (`:2198-2204`). Every `feov-embed` leg ships the same
    model file, so the merge overwrites identical bytes.
  - `releaseassets -check` (`:2210`) then sha-checks it against the pin.

#### B.8 Tests and text

- **Tests that read the real tree:**
  - `TestEmbedLoadsTheExportForItsArch` (`vecembed/realhelper_test.go:47-65`) becomes
    `TestEmbedLoadsThePinnedModel`, reading `gte-small.int8.tflite`.
  - `TestMissingOrMismatchedHelperRefusesByName`'s expected text (`vecembed_test.go:298`) names
    `gte-small.int8.tflite`.
  - `TestEveryArm64TargetStagesThePinnedArmExport` (`nativedigest/main_test.go:131-147`) is deleted under K3's
    recommendation. Under keep, it asserts one export for both arches.
  - `TestInstallHelpersStagesEachExportUnderItsInstalledName` (`releaseassets/installhelpers_test.go:62-98`) follows
    the real `ASSETS`.
  - S5's constants (`realhelper_test.go:29-30`) follow K4.
- **New tests:**
  - `TestNoPinNamesMicrosoft` (E1).
  - `TestEveryRefusedModelNamesItsReason` (E5, in `internal/vecembed`, run by `native-run`). One fixture per property
    B.2.3 states, each breaking exactly that property. The helper must exit without answering a handshake, its last
    stderr line must name the property, and the client's `ErrCrashed` must carry that line:

    | Fixture | Property broken |
    |---|---|
    | `dup-length.tflite` | two signatures with the same L |
    | `max-not-512.tflite` | the largest L is 256 |
    | `wrong-input-name.tflite` | `input_ids` named `ids` |
    | `wrong-output-shape.tflite` | output `[1, L, 128]` |
    | `wrong-input-type.tflite` | float32 ids |

    - Where they live: `tools/internal/vecembed/testdata/refused/`, outside `native/`, so they are not in the
      helper's digest.
    - Each is a toy two-layer module of a few KB, produced by the recipe branch's tooling under K2's quarantine. A
      `README.md` beside them names the recipe commit and each file's sha256, and the test checks those values.
    - The test copies the built helper and one fixture, as `gte-small.int8.tflite`, into a temp directory and runs it
      there.
  - `TestTheDelegateKnobIsRefused`: the XNNPACK-plan refusal is exercised by an environment knob only a test sets,
    which disables the default delegate. Through `InterpreterBuilder`'s options, no `TfLiteXNNPackDelegate` is
    applied. The helper must refuse, naming the first op left outside the delegate (F-a).
  - **The lifecycle, against the real helper** (`internal/vecembed`, native-run, must-pass; each sets its own
    `NATIVE_HELPER_RUNTIME_DIR` and a short idle period, and stops its helper at cleanup):
    - `TestASecondCommandReusesTheHelper` (E8): the test re-executes its own binary as a child that embeds one text
      and exits, so the helper's spawner is a process that has ended (this runs in the servercore container, where the
      test binary is all there is); then the test embeds in its own process. The lock record's pid and start time are
      the same before and after, the helper's log shows one load, and the helper outlived its spawner.
    - `TestConcurrentFirstUsesStartOneHelper` (E9): eight goroutines, each its own client, embed at once against no
      running helper; all succeed; the log shows one load, and every other spawned process exited 0 without
      writing its ready byte (it lost the lock).
    - `TestAnIdleHelperExitsAndRestarts` (E10).
    - `TestAKilledHelperLeavesNothingThatFailsTheNext` (E11): kill the helper by the lock record's pid, then embed.
    - `TestAHelperCrashIsContainedAndNamed` (E12): kill it while a 16 × 512 request is executing; that request
      returns `helper-crashed` with the log tail, and the next embed succeeds on a new pid.
    - `TestAStuckRequestEndsTheHelper` (L7): `selftest-sleep` past a shortened watchdog; the helper exits with the
      watchdog's reason as its last log line, and the client reports it.
  - **The lifecycle, Go side** (`internal/nativehelper`, plain `go test`, the fake helper in serve mode; not on
    native-run's list because they build the fake):
    - the key: two fakes with one digest in two directories get two helpers (L1); a fake with another digest at a
      path that once served the key is refused as `helper-digest-mismatch`;
    - the runtime directory: one owned by another user, or writable by others, is refused by name (L2);
    - a socket path over the platform's limit is refused by name before anything is created (E12, R17);
    - the client's deadline names `helper-deadline` and kills nothing; a second client's request on the same helper
      still succeeds (L7);
    - a client that connects in the instant the helper closes its listener on idle exit (the fake holds a test-only
      pause between closing the listener and exiting) is served by the next round's new helper, not failed (B.9 step
      8, B.10 step 3);
    - a client queued on the socket while the helper refuses its model gets `helper-crashed` with the lock record's
      `reason` (B.10 step 3);
    - a queued request's wait counts against its deadline (replaces `TestTheDeadlineExcludesTheWaitForTheLock`,
      `client_test.go:418`, which states today's rule);
    - the spawner reports a start-up refusal with the helper's last stderr line (E5);
    - the spawn environment carries no `FEOV_` variable (B.10).
  - **Existing client tests that change meaning** (`nativehelper/client_test.go`): `TestACrashedRequestIsNotRetried`
    (`:69`), `TestAFailedHandshakeLatches` (`:93`), `TestCloseEndsAHelperOnStdinEOFOrKillsIt` (`:124`),
    `TestADeadlineKillsAndNames` (`:154`), `TestAProtocolErrorKillsAndNames` (`:181`),
    `TestACrashAfterAFloodKeepsTheHelpersLastWords` (`:233`), `TestARefusedHandshakeKillsTheHelper` (`:272`),
    `TestACrashBeforeTheCaptureCarriesOnlyItsOwnStderr` (`:310`) and `TestTheDeadlineExcludesTheWaitForTheLock`
    (`:418`) describe the child transport. Under L6's recommendation they keep testing it, as `feov-ocr`'s; each gets
    a socket-transport counterpart where the rule differs, listed above. Under "adopt now" they are rewritten for the
    socket transport and the child transport's code goes.
  - `nativehelper/realhelper_test.go`'s three tests run against `feov-ocr` (`:8-10`) and stay as they are under L6's
    recommendation.
  - `TestTheReleaseExpectsTheRealModel` (`scripts/releaseassets`): `ExportPins` and `ExpectedDist` on the checkout's
    real `native/` tree. A FEOV dist must expect exactly `gte-small.int8.tflite` for every target, pinned to
    `native/feov-embed/PINS.txt`'s sha256. Today's dist tests are fixture-only (`dist_test.go:152-216`).
  - The setup preflight test (B.2.3).
- **Fixture-only per-arch tests** follow K3:
  - `nativesrc_test.go:52-54`, `:183-201`
  - `dist_test.go:152-216`
  - `doctor/native_fix_test.go:21-40` and its six tests
  - `client_test.go:248-282`

  Under keep, they stay as generic reader tests.
- **Comments and docs:**
  - `vecembed.go:71-74`: the target stays in the id because XNNPACK's kernels differ per ISA, not because exports
    differ.
  - `vecembed.go:89`: `Close` "terminates the helper child process" becomes "ends this process's connection; the
    helper keeps serving until its idle period ends". `vecembed.go:40`, `:47`: "drives the feov-embed native helper
    executable" names the socket.
  - `nativehelper/client.go:1-7`, `:72-73`: the package and `Client` docs name both transports (L6).
  - `native/frame/frame.h:112-117`: `serve`'s doc names the socket server beside it.
  - `vecembed/cpu_test.go:14-16`: XNNPACK.
  - `scripts/installshape/release_test.go:6-9`: LiteRT.
  - `docs/c-stack.md:3`: add the LiteRT stack.
  - `docs/local-development.md:110`: name `feov-embed` and `git`.
  - `plans/README.md:28-29`: rows.
  - `plans/native-helpers.md`: a status line naming this plan as superseding Part 3's engine, F3's `feov-embed`
    extras, F10's two exports, L2, and `feov-embed`'s child-process lifecycle. Its body is not rewritten
    (`plans/README.md`: a plan is the record of what changed).
  - `docs/local-development.md`: how to find and stop a running helper (`NATIVE_HELPER_RUNTIME_DIR`, the lock
    record), beside its `NATIVE_HELPER_DIR` text.
  - `plans/vector-search.md` is shipped and stays as written.
- **Outside the tree:**
  - Close draft #1898 (the fork-hosted ONNX Runtime source), pointing at this plan.
  - The archived tarball in `~/.claude/scratch/onnxruntime-404/` stops being anything's input. Its note is folded and
    discarded once Part B merges.
  - `model-gte-small-v1`: K8.

#### B.9 The persistent helper (`native/feov-embed/main.cpp`, the server in `native/frame/` under L6)

The files of one helper are named by its key (L1) in the runtime directory (L2): `<key>.sock`, `<key>.lock`,
`<key>.log` and `<key>.capture`. The client starts it as `feov-embed --serve <key>.sock --idle <seconds> --deadline <seconds>`; without
`--serve` it refuses, naming how it is run. Under L6's recommendation `feov-ocr` keeps `frame::serve` on stdin
(`frame.cpp:397-475`), and the socket server is a second entry point in `frame`, sharing the codec, `Capture`, the
handshake and the handler type.

1. **Lock.** `chdir` to the runtime directory. Open `<key>.lock` and take an exclusive lock without waiting
   (`flock(LOCK_EX|LOCK_NB)`; on Windows `LockFileEx` with `LOCKFILE_FAIL_IMMEDIATELY` on a byte range far past the
   end of the file, because a Windows byte-range lock blocks other processes' reads of the range it covers, and
   clients read the record). The lock is the helper's lifetime: the OS releases it when the process dies, however it
   dies, so no stale lock survives a crash.
   - If another process holds it, a helper is serving or starting for this key: exit 0 at once, writing nothing.
2. **Record and log.** Write the lock record into `<key>.lock`, one JSON object read by `nativehelper` alone
   (B.10): `pid`, `started_at`, `exe`, `digest`, `state` and `reason`, with `state` `starting`. Open `<key>.log`,
   truncated at each start. Until step 5, every diagnostic line goes to both stderr (the spawner's pipe) and the log.
3. **Bind, then report ready.** Holding the lock, no live helper owns `<key>.sock`, so a file there is stale: unlink
   it, bind, `listen` with a backlog of 64, and on Unix `chmod 0600`. Write one byte to stdout and close stdout: that
   byte is the spawner's ready signal (B.10). Binding before the load means concurrent first users wait in the
   backlog instead of polling for the file.
4. **Load once** (B.2 steps 1–3): hash, verify, build, allocate, check. A refusal sets the record's `state` to
   `refused` and `reason` to the reason, writes the reason as the last line to stderr and to the log (B.2.3), unlinks
   the socket, and exits non-zero. Connections waiting in the backlog are closed unanswered; their clients read the
   record (B.10).
5. **Serving.** `dup2` the log onto fd 2, so the spawner's stderr pipe may close without harm, and set `state` to
   `serving`. A request's own stderr still goes to `<key>.capture` and back in the response's field 1, as today
   (`frame.h:91-105`); the client no longer names or truncates the capture (B.10).
6. **Serve, one request at a time across connections** (L4). One thread `poll`s (`WSAPoll` on Windows, L5) the
   listener and every open connection. It accepts new connections, and from a readable connection reads one whole
   frame and answers it before reading the next, taking connections in turn so a long-lived one cannot starve the
   rest. Per connection, as `serve` does per process today (`frame.cpp:419-429`):
   - the first request must be the handshake, and every request must be in `kVersion`;
   - the handshake's result is the digest and the model sha256 computed in step 4, never recomputed.

   What ends the process today ends only the connection: a protocol-version mismatch, a first request that is not the
   handshake, a malformed frame, a read error, or a frame that starts and then stalls past a per-connection read
   timeout of 10 s. Each is one line in the log. One bad client cannot take the helper away from the others.
7. **Watchdog** (L7). A second thread watches the serving loop. When one request has executed for longer than
   `--deadline` (the client passes `DefaultDeadline`; a test passes less), or the loop has not returned to `poll` for that long, it writes
   `feov-embed: watchdog: <op> ran <d>, over <deadline>; exiting` as the last log line and exits the process. Every
   connected client then sees its connection close (B.10).
8. **Idle exit.** When no accepted connection has been open for `--idle` seconds, or on SIGTERM (a console close
   event on Windows): set `state` to `exiting`, close the listener, unlink `<key>.sock`, exit 0; the OS releases the
   lock. Nothing is in flight, because no connection is open. A client that connected in the instant before the
   listener closed has its connection closed before its handshake is answered, reads `exiting` (or finds the lock
   free) and starts or connects again (B.10, step 3). The window between closing the listener and the lock's release
   is the time to unlink one file and exit, so the next round's spawn wins the lock.
9. SIGPIPE is ignored; a write to a closed connection fails that connection only.

The fuzz target `fuzz_frame.cpp` gains the server's per-connection reader, so a hostile byte stream on one connection
is fuzzed as the stdin reader is today.

#### B.10 The Go client (`internal/nativehelper`)

- **Which helpers persist is a field.** `native/feov-embed/LIFETIME` holds the one word `persistent`;
  `nativedigest` reads it into `Pins.Lifetime` in `digest_gen.go`, and `nativesrc` refuses any other content. A
  helper without the file is a child per client, as today. The file is under `native/feov-embed/**`, so it is in that
  helper's digest. No code tests a helper's name to choose a transport.
- **`New`, `NewBeside` and `Require`** return a client whose transport follows `Pins.Lifetime`. Callers do not
  change (§II.5).
- **`Start`** for a persistent helper:
  1. `Locate` as today (`client.go:181-210`): `helper-absent` when the executable is not there. The executable must
     exist even when a helper for the key is already running, so `setup`'s preflight still proves the install.
  2. Derive the key (L1) and the runtime directory (L2). Refuse a directory not owned by this user or writable by
     others, and a socket path over the platform's limit (108 bytes on Linux, 104 on macOS), before creating anything.
  3. **Start or connect**, at most three rounds within `DefaultDeadline`. A round: connect; if the socket file is
     absent or refuses, spawn (below) and wait for its ready byte or its exit:
     - ready byte: connect;
     - exit 0 with no byte: another helper holds the lock and binds within milliseconds of taking it; retry the
       connect for up to one second, then end the round;
     - exit non-zero before the byte: `helper-crashed` on the handshake op, with `Exit` and the stderr pipe's tail
       (the reason last, B.2.3), latched as today (`client.go:254-270`).

     Then handshake on the connection (step 4). If the connection closes before the handshake is answered:
     - this client spawned the helper: it is the parent, so it reaps it and returns `helper-crashed` on the handshake
       op with `Exit` and the stderr pipe's tail, the refusal's reason last (B.2.3), latched;
     - otherwise read the lock record: `state` `refused` returns `helper-crashed` on the handshake op with the
       record's `reason` as `Detail`, `Exit` "not observable: the helper is not this process's child", and the log's
       tail as `Stderr`, latched; `state` `exiting`, or the lock free, ends the round and the next one starts or
       connects (B.9 step 8).

     Three rounds without a handshake answered return `helper-crashed` naming each round's outcome.
  4. Handshake on the connection, checked as today (`:275-299`): digest, then each asset sha256.
- **Spawn.** `exec.Command(path, "--serve", sock, "--idle", idle, "--deadline", deadline)` with `Dir` the runtime directory, stdin the null
  device, stdout a pipe (the ready byte), stderr a bounded tail (`tail`, `:562-585`). On Unix `SysProcAttr.Setsid`;
  on Windows `DETACHED_PROCESS | CREATE_NEW_PROCESS_GROUP | CREATE_NO_WINDOW`. The environment is this process's
  minus every `FEOV_` variable (a seat's attribution variables, AGENTS.md "BEFORE running any FEOV test"), plus
  `NATIVE_HELPER_CAPTURE=<key>.capture`. The spawner keeps reading the stderr pipe until its own handshake is answered or
  the connection closes, then stops reading it, waits for
  the child in a goroutine so a long-lived process (a test binary) leaves no zombie, and never kills it on its own
  exit.
- **`Do`** writes the request and reads the response on the connection under `conn.SetDeadline(now + deadline)`.
  - The deadline counts the wait behind other clients' requests (L4, L7). On expiry: `helper-deadline`, naming the
    op and the elapsed time; the connection closes; nothing is killed. `Error.Error()`'s "over the deadline; killed"
    (`errors.go:69`) becomes per-transport text.
  - A closed or reset connection: `helper-crashed`. This client may not be the helper's parent, so it cannot reap it:
    `Exit` reads "not observable: the helper is not this process's child" rather than empty, and `Stderr` is the
    tail of `<key>.capture`, then of `<key>.log`, each bounded by `BoundStderr` (`frame.go:41-56`). The request is
    not retried; the next `Do` starts or connects again.
  - The capture truncation at `client.go:368-373` and `captureStale` do not apply: the helper truncates its capture
    at each request's start (`frame.cpp:336-355`), and clients never touch it.
  - An oversized request is refused before anything is written, as today (`:362-366`).
- **`Close`** closes this process's connection and returns nil; the helper keeps serving. **`Running`** reports an
  open connection.
- **`Stop`** (new, for tests, `Require`'s cleanup and native-run's last step): read the lock record; if the lock is
  still held (a non-blocking lock attempt fails), signal the recorded pid (SIGTERM; `TerminateProcess` on Windows),
  wait up to `closeGrace` for the lock to free, then kill. A pid is signalled only while its lock is held, so a
  recycled pid is never signalled. `KillProcessForTest` kills the same way, without the grace.
- **Errors.** The five kinds stay (`errors.go:10-23`). One is added, `ErrSocket`, `helper-socket`: the runtime
  directory or the socket could not be used (the OS's refusal, a path over the limit, a directory another user owns),
  naming the path and the reason. The names this plan coins were grepped across `plugins`, `scripts` and `shared` at
  `a79da08cc`: `helper-socket`, `ErrSocket`, `watchdog`, `NATIVE_HELPER_RUNTIME_DIR` and a `Stop` method have no hit;
  `LIFETIME`/`Lifetime` has no identifier hit, and its prose hits use the word in the same sense, a process's or a
  file's span. `LIFECYCLE` was rejected for the file because it names the anchor and inquiry lifecycles across FEOV
  (`record/inquiry.go:10`, `cli/anchorlifecycle_test.go:21`). `debate.js`, `agents/` and `skills/` sit under
  `plugins` and are covered. `IsAbsent` (`client.go:105-113`) counts it as "no helper came up".
- **`vecembed`** changes only its comments (B.8): `New` gets the persistent transport from the pins.
- **`setup`'s preflight** (`run.go:409-425`) starts the helper beside the run's record binary and closes its
  connection; the helper stays up for the run's first search, within L3's idle period.
- **The fake helper** (`testdata/fakehelper/main.go`) learns `--serve`: the same lock, record, ready byte, log,
  idle exit and watchdog, in Go, so the Go-side tests in B.8 run without the native build.

#### B.11 `feov-ocr` (fork L6)

- **Under the recommendation:** unchanged. It has no `LIFETIME` file, so its client is a child per process, and
  `tessocr/client.go:46-66` keeps one for the process's life. Its digest moves once, with the server's addition to
  `native/frame/`, and its 65 goldens' line 1 with it (K9).
- **Under "adopt now":** `native/feov-ocr/LIFETIME` holds `persistent`; `tessocr`'s `getClient`/`resetDefaultClient`
  (`client.go:46-66`) reduce to the shared client; `nativehelper/realhelper_test.go`'s stdin-EOF test
  (`:82-91`) is replaced by the B.8 lifecycle tests run against `feov-ocr`; and the child transport's code and its
  client tests go.

### Consumer census

Each command was re-run on 2026-12-09 from the repository root on this branch after `origin/main` (`a79da08cc`)
was merged into it, so every non-plan line is main's. The script is `~/.claude/scratch/litert-plan/census.sh`; its
output is `~/.claude/scratch/litert-plan/census-out-1209.txt`, and it follows verbatim **except the lines that name
this plan file**, which are dropped because they move with every edit of the plan. Every other line is unchanged from
the run at `1ca13dc5d`. Every listed site was read; the disposition of each is in §III.B.1–B.11.

```
$ git grep -n -i onnx -- . ":!run-archive" ":!plans/historical" | cut -d: -f1 | sort | uniq -c
      1 .github/workflows/hooks.yml
      3 plans/README.md
     15 plans/native-helpers.md
     15 plans/vector-search.md
     32 plugins/frank-exchange-of-views/native/build.sh
      3 plugins/frank-exchange-of-views/native/feov-embed/PINS.txt
      4 plugins/frank-exchange-of-views/native/feov-embed/main.cpp
      8 plugins/frank-exchange-of-views/native/feov-embed/ops.config
      1 plugins/frank-exchange-of-views/tools/internal/nativehelper/nativesrc/nativesrc_test.go
      1 plugins/frank-exchange-of-views/tools/internal/vecembed/cpu_test.go
      1 scripts/installshape/release_test.go
```

The `onnx` hits:

- DELETE: `build.sh` 32 (B.1), `feov-embed/PINS.txt` 3 (B.3), `ops.config` 8.
- MODIFY: `main.cpp` 4 (B.2); `nativesrc_test.go` 1, `cpu_test.go` 1 and `scripts/installshape/release_test.go:7`
  (B.8).
- `hooks.yml:38` follows K1.
- `plans/README.md`: MODIFY the two existing rows; the third hit is this plan's new row.
- UNCHANGED, as records: `plans/native-helpers.md` (a status line only) and `plans/vector-search.md`.

```
$ git grep -n -E "gte-small\.int8|model-gte-small|\.ort\b" -- . ":!run-archive" ":!plans/historical" | cut -d: -f1 | sort | uniq -c
      2 plans/README.md
     13 plans/native-helpers.md
     34 plans/vector-search.md
      1 plugins/frank-exchange-of-views/native/feov-embed/ASSETS
      2 plugins/frank-exchange-of-views/native/feov-embed/PINS.txt
      5 plugins/frank-exchange-of-views/native/feov-embed/main.cpp
      4 plugins/frank-exchange-of-views/tools/devcmd/nativedigest/main_test.go
      4 plugins/frank-exchange-of-views/tools/internal/nativehelper/client_test.go
      1 plugins/frank-exchange-of-views/tools/internal/nativehelper/digest_gen.go
      6 plugins/frank-exchange-of-views/tools/internal/nativehelper/nativesrc/nativesrc_test.go
      2 plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go
      1 plugins/frank-exchange-of-views/tools/internal/vecembed/vecembed_test.go
     15 plugins/prosthetic-conscience/tools/internal/doctor/native_fix_test.go
      8 scripts/releaseassets/dist_test.go
      5 scripts/releaseassets/installhelpers_test.go

$ git grep -n -E "NATIVE_HELPERS_PAUSED|EnvPaused|Unpaused|pausedList" -- scripts .github plugins | cut -d: -f1 | sort | uniq -c
      1 .github/workflows/hooks.yml
      2 plugins/frank-exchange-of-views/tools/internal/nativehelper/client_test.go
      5 plugins/frank-exchange-of-views/tools/internal/nativehelper/require.go
      6 scripts/releaseassets/main.go
      5 scripts/releaseassets/paused_test.go
      5 scripts/releaseassets/releaseassets.go

$ git grep -n "ops\.config" -- . ":!run-archive" ":!plans/historical"
plans/native-helpers.md:288:  feov-embed/…      (Part 3)                     [NEW] main.cpp, ops.config
plans/native-helpers.md:805:**The helper:** `native/feov-embed/` holds the ONNX Runtime reduced operator set (`ops.confi
plans/vector-search.md:8:3. **Thin C++ native helper executable (`feov-embed`)**: per `plans/native-helpers.md` Part 3, 
plans/vector-search.md:85:- **Location**: `plugins/frank-exchange-of-views/native/feov-embed/` holding `main.cpp`, `ops.
plans/vector-search.md:397:  - `ops.config` **[NEW]**: reduced operator configuration for `gte-small` int8 (`ortstatic/R
plugins/frank-exchange-of-views/native/build.sh:221:			--include_ops_by_config "$NATIVE_DIR/feov-embed/ops.config" \
plugins/frank-exchange-of-views/native/build.sh:619:			--include_ops_by_config "$NATIVE_DIR/feov-embed/ops.config" \

$ git grep -l "PINS\.txt" -- scripts .github "plugins/*/tools" "plugins/*/hooks" plugins/frank-exchange-of-views/native ":!*.md"
plugins/frank-exchange-of-views/native/build.sh
scripts/check/gates.go
scripts/releaseassets/dist.go
scripts/releaseassets/dist_test.go
scripts/universe.sh

$ git grep -l -E "native/\*/ASSETS|/ASSETS\b|\"ASSETS\"" -- scripts .github plugins ":!*.md"
.github/workflows/hooks.yml
plugins/frank-exchange-of-views/hooks/fetch-bin.sh
plugins/frank-exchange-of-views/native/build.sh
plugins/frank-exchange-of-views/tools/devcmd/nativedigest/main.go
plugins/frank-exchange-of-views/tools/devcmd/nativedigest/main_test.go
plugins/frank-exchange-of-views/tools/internal/nativehelper/nativesrc/nativesrc.go
plugins/frank-exchange-of-views/tools/internal/nativehelper/nativesrc/nativesrc_test.go
plugins/gray-area/hooks/fetch-bin.sh
plugins/prosthetic-conscience/hooks/fetch-bin.sh
plugins/prosthetic-conscience/tools/internal/doctor/fetchbin_contract_test.go
plugins/prosthetic-conscience/tools/internal/doctor/main.go
plugins/prosthetic-conscience/tools/internal/doctor/native_fix_test.go
scripts/fetchbingen/fetch-bin.sh
scripts/installshape/release_test.go
scripts/internal/staticproof/size_test.go
scripts/releaseassets/dist.go
scripts/releaseassets/dist_test.go
scripts/releaseassets/releaseassets.go
scripts/releaseassets/scope_test.go
scripts/universe.sh
scripts/universetest/local_release_test.go

$ git grep -n -E "\bModelID(For)?\(" -- plugins/frank-exchange-of-views/tools | cut -d: -f1 | sort | uniq -c
      4 plugins/frank-exchange-of-views/tools/internal/fetchcache/sourcevectors.go
      3 plugins/frank-exchange-of-views/tools/internal/fetchcache/sourcevectors_test.go
      3 plugins/frank-exchange-of-views/tools/internal/hybridsearch/cache_test.go
      5 plugins/frank-exchange-of-views/tools/internal/vecembed/vecembed.go
      4 plugins/frank-exchange-of-views/tools/internal/vecembed/vecembed_test.go
```

- **Model names.**
  - Real-model carriers, MODIFY (B.3, B.4, B.8):
    - `ASSETS:1`, `PINS.txt:13-14`, `main.cpp` (5), `digest_gen.go:8`;
    - `nativedigest/main_test.go:136-137`, `realhelper_test.go:56,62`, `vecembed_test.go:298`;
    - `installhelpers_test.go`, which reads the real `ASSETS`.
  - Generic per-arch fixtures, which follow K3:
    - `nativedigest/main_test.go:155-156`, `client_test.go:251,257,273,282`;
    - `nativesrc_test.go`, `dist_test.go`, `doctor/native_fix_test.go`.
  - The plan hits are records.
- **Pause.** All six files are B.5, and they are #1903's additions. `gh pr diff 1903` touches seven files; the seventh
  is `scope_test.go`, whose three `""` arguments carry no name the pattern matches (`scope_test.go:87,112,117`).
- **`ops.config`.** `build.sh:221` and `:619` go with their regions; the plan hits are records.
- **`PINS.txt` readers.** A second command was needed, because the first one's pathspec missed the tools trees:
  `git grep -l 'PINS\.txt' -- scripts .github plugins ':!*.md'` lists 11 files:
  - `build.sh`, `nativedigest/main_test.go`, `nativehelper/client.go`, `digest_gen.go`;
  - `nativesrc.go`, `nativesrc_test.go`, `tessocr/engine_test.go`;
  - `scripts/check/gates.go`, `releaseassets/dist.go`, `dist_test.go`, `scripts/universe.sh`.

  The grammar readers that learn the `git` record (B.3) are `nativesrc.go:129-149`, `dist.go:62-106` and
  `build.sh:79-108`. The rest name the file or read `feov-ocr`'s pins, and are UNCHANGED.
- **`ASSETS` readers.** The nine sites in B.4, plus tests and contract tests that follow K3:
  - `fetchbin_contract_test.go`, `installshape/release_test.go`, `staticproof/size_test.go`;
  - `scope_test.go`, `universetest/local_release_test.go`;
  - `releaseassets.go`'s `FindHelpers`, the helper predicate, which is UNCHANGED.
- **`ModelID`.** UNCHANGED: the digest re-keys every one. Only the comment at `vecembed.go:71-74` changes (B.8). The
  sites:
  - producer: `vecembed.go:75-77`;
  - users: `sourcevectors.go:88-118` and `:390-434`;
  - comparer: `hybridsearch/cache.go:146-176`.
- **Sites the greps above do not reach**, found by reading:
  - `.github/actions/install-helpers/action.yml:36-66`: reads `nativedigest -assets` output and not the string
    `ASSETS`. It follows K3.
  - `native/frame/frame.h:12` and `nativehelper/frame.go:27`: the handshake contract, "the sha256 of each extra asset
    it loaded, in its ASSETS order". UNCHANGED (one asset).
  - `scripts/staticproof/main.go:20`: the flag help names `feov-embed`. UNCHANGED.
  - `vecembed/vecembedtest/fake.go`: the fake embedder's spec; it carries the real digest and assets (L1). MODIFY:
    `UseFake` (used by three test files in `internal/cli` and `internal/fetchcache`) also points
    `NATIVE_HELPER_RUNTIME_DIR` at a fresh short directory and stops the fake's helper at cleanup, or every test
    would leave a fake helper running for the idle period.
  - `nativehelper/testdata/fakehelper/main.go`: the fake helper. MODIFY: `--serve` (B.10), and "write to stderr and
    exit before the handshake" if it lacks it (B.2.3's test).
  - `internal/setup/run.go:449-476`: `helperPreflightDetail` drops `Stderr`. MODIFY (B.2.3).
  - `scripts/internal/staticproof/staticproof.go:77-79`: the Mach-O figure "232 (feov-embed)". Re-measured (B.6).
- **OCR identity coupling** is not a grep: `nativesrc.go:65-67` with `tessocr.go:68-75`. Line 1 of the 65 goldens
  changes (K9; with L6's recommendation the server in `native/frame/` moves it in the same PR).
- The full census, one row per site with its line range, is `~/.claude/scratch/litert-plan/census.md`. It is a
  read-only sweep made for this plan, and its ranges were checked against the tree.

**The lifecycle census** (added 2026-12-09, run against `origin/main` at `a79da08cc`; the plan's own lines are not
in it because it reads `origin/main`):

```
$ git grep -n -E "vecembed\.(Default|New|NewWithClient)\(" origin/main -- plugins | cut -d: -f2 | sort | uniq -c
      1 plugins/frank-exchange-of-views/tools/internal/cli/seat/reportsearch.go
      3 plugins/frank-exchange-of-views/tools/internal/fetchcache/sourcevectors.go

$ git grep -n -E "nativehelper\.(New|NewBeside|Require)\(|vecembed\.NewWithClient" origin/main -- plugins scripts | cut -d: -f2 | sort | uniq -c
      1 plugins/frank-exchange-of-views/tools/internal/cli/ocrcite_real_test.go
      1 plugins/frank-exchange-of-views/tools/internal/fetchcache/blankreceipt_test.go
      1 plugins/frank-exchange-of-views/tools/internal/fetchcache/corpus_test.go
      1 plugins/frank-exchange-of-views/tools/internal/fetchcache/deadline_test.go
      1 plugins/frank-exchange-of-views/tools/internal/fetchcache/enginesuccess_test.go
      1 plugins/frank-exchange-of-views/tools/internal/seatprobe/fixture_test.go
      1 plugins/frank-exchange-of-views/tools/internal/seatprobe/releaselayout_test.go
      1 plugins/frank-exchange-of-views/tools/internal/seatprobe/separatedbuild_test.go
      1 plugins/frank-exchange-of-views/tools/internal/setup/run.go
      1 plugins/frank-exchange-of-views/tools/internal/tessocr/client.go
      1 plugins/frank-exchange-of-views/tools/internal/tessocr/diag_test.go
      1 plugins/frank-exchange-of-views/tools/internal/tessocr/diagcrash_test.go
      8 plugins/frank-exchange-of-views/tools/internal/tessocr/engine_test.go
      1 plugins/frank-exchange-of-views/tools/internal/tessocr/goldens_test.go
      1 plugins/frank-exchange-of-views/tools/internal/tessocr/textcells_test.go
      1 plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go
      1 plugins/frank-exchange-of-views/tools/internal/vecembed/vecembed.go
      1 plugins/frank-exchange-of-views/tools/internal/vecembed/vecembed_test.go

$ git grep -n -E "KillProcessForTest|\.Running\(\)|closeGrace|EnvCapture|NATIVE_HELPER_CAPTURE" origin/main -- plugins scripts | cut -d: -f2 | sort | uniq -c
      1 plugins/frank-exchange-of-views/native/frame/frame.cpp
      1 plugins/frank-exchange-of-views/native/frame/frame.h
     11 plugins/frank-exchange-of-views/tools/internal/nativehelper/client.go
      1 plugins/frank-exchange-of-views/tools/internal/nativehelper/client_test.go
      2 plugins/frank-exchange-of-views/tools/internal/nativehelper/realhelper_test.go
      2 plugins/frank-exchange-of-views/tools/internal/nativehelper/testdata/fakehelper/main.go
      1 plugins/frank-exchange-of-views/tools/internal/tessocr/client.go
      1 plugins/frank-exchange-of-views/tools/internal/tessocr/engine_test.go
```

- **Embedder constructors**, 4 sites: `reportsearch.go:60`, `sourcevectors.go:128,153,196`. UNCHANGED in code; each
  `defer emb.Close()` now ends a connection (B.10). The prewarm callers `fetchcache.go:867`, `pageread.go:536`,
  `readscanned.go:234` reach `sourcevectors.go:128` and are UNCHANGED.
- **Client constructors.** `vecembed.go:49` takes the persistent transport from `Pins.Lifetime` (B.10).
  `setup/run.go:410` likewise for `feov-embed` (B.10, preflight). `vecembed/realhelper_test.go` and
  `vecembed_test.go` set their own `NATIVE_HELPER_RUNTIME_DIR` and stop their helper (B.8). The `tessocr`, `cli`,
  `fetchcache` and `seatprobe` sites construct `feov-ocr` clients: UNCHANGED under L6's recommendation, MODIFY under
  "adopt now" (B.11).
- **Child-transport internals** (`closeGrace`, the capture variable, `Running`, `KillProcessForTest`): `client.go`
  keeps them for the child transport and adds the socket transport's (B.10); `frame.h`/`frame.cpp` keep the capture
  variable, which the spawner now sets to `<key>.capture`; `fakehelper/main.go` learns `--serve`;
  `nativehelper/realhelper_test.go` and the `tessocr` sites drive `feov-ocr` and are UNCHANGED under L6's
  recommendation.
- **Sites no grep above reaches**, found by reading:
  - `nativehelper/require.go:44-68`: `Require` starts the helper and closes it at cleanup; for a persistent helper it
    calls `Stop` at cleanup (B.10).
  - `scripts/universe.sh`: a universe's install path differs from the host's, so its helper has its own key (L1).
    UNCHANGED.
  - `releasegate/`: no reference to `NATIVE_HELPER` or `feov-embed` (`git grep -n 'NATIVE_HELPER\|feov-embed'
    origin/main -- plugins/frank-exchange-of-views/tools/releasegate` prints nothing), so the release fuzz runs no
    helper and starts none. UNCHANGED.
  - `.github/workflows/race-nightly.yml:88` sets `NATIVE_HELPER_DIR: "none"` (its reason at `:40`), so the race run
    starts no helper. UNCHANGED.
  - `.github/actions/install-helpers/action.yml` stages helpers; it starts none. UNCHANGED for the lifecycle.

## IV. Risk & Mitigation

L × I is likelihood × impact.

| # | Risk | L × I | Mitigation |
|---|---|---|---|
| R1 | **S6 goes red on linux-amd64 whenever the runner draws an AVX2-only CPU** (EPYC 7763), which GitHub's pool serves. The static build measured 4.83 there (windows-amd64), under 5.0; the 5.4–5.6 in bench2 was the PyPI wheel's. S6 is must-pass, so under K5's "keep 5.0" it blocks a release on a draw. Users on such CPUs get about 0.68× the ONNX helper's 7.1 | H × M | K5 (recommended: a bar per CPU class); §V.4 measures the static one-file model on linux-amd64 AVX2-only before Part B leaves draft; the drawn CPU is in every S6 log line (`cpuDesc`) |
| R2 | Cold start (spawn, hash, load, allocation of 8 signatures, the wait for the socket, one embed) exceeds E4's 1.5 s cold query. Projected about 0.5 s from the parts (§I.2); never measured whole | M × M | §V.3 measures it on the three S6 targets before Part B leaves draft; a miss goes to gblock with the split. Under the persistent shape it is paid once per idle window, not per call |
| R3 | **Code execution by a compromised PyPI or Hugging Face input** on a runner of this repository during the open incident: a stolen token, a forged release, or a tampered model | L × H | K2's quarantine (A.1): read-only `contents` token, no secrets, `persist-credentials: false` in every job that installs or imports Python; the release is created by a separate job that runs none of them and checks the artifact's sha256; hash lock and HF sha256; S5 against the pre-incident `ref_gte.npy`; the verifying flatbuffer load (B.2.1, §V.1) |
| R4 | One of 16 upstream sources disappears, as onnxruntime did: 12 commit-pinned repositories, plus pthreadpool, FP16, OouraFFT and ARM_NEON_2_x86_SSE fetched at configure (§II.1) | L × H | Fetch by commit or hash, so content cannot be swapped; K6's mirror covers all 16 if chosen, and two of them already come from Google's TensorFlow mirror; CI's helper cache (F11/F13) carries main between releases, but a tag reads no cache (F2) |
| R5 | The merged model was never run on Windows (U1) | M × M | A.2 runs it on all five before the release is created; native-run runs it again on every leg |
| R6 | Two conversions differ, so the model cannot be rebuilt and the one-time release is load-bearing | H × L | F10's pattern: sha256 pinned, tag matches no trigger, never re-tagged; a deleted release fails native-build's download loudly (as `plans/native-helpers.md` R12) |
| R7 | A builtin fallback (delegate not applied, or a new op XNNPACK refuses) runs silently slower with different numerics | M × M | E5's startup refusal at F-a's grain; the knob test (B.8) |
| R7a | The exact-plan check (F-a, exact) refuses vector search on a user CPU where XNNPACK partitions differently, one that CI never drew | L × M | F-a's recommended property-level check; the refusal names the op, and `setup` prints it (B.2.3) |
| R8 | darwin-arm64 speed jitter, with rounds as low as 5.91 (`a_sigs_nonames`) and 6.31, on virtual M1 runners | M × L | The median of the 100-chunk run is the S6 figure. A red there is re-run once on a quiet runner before it is believed (AGENTS.md: a red under load is unproven until reproduced) |
| R9 | Windows LiteRT legs (25–27 min) and the release's wait grow | M × L | `timeout-minutes: 75` (B.1); F13's cache on main pushes; F2's uncached tag build is about 27 min against ONNX Runtime's 22–31 |
| R10 | The `build.sh` edit re-keys every cached OCR reading and all 65 goldens' line 1 | H × L | K9 limits it to once; native-run regenerates and compares per target (`plans/native-helpers.md` R9) |
| R11 | `git` is absent from a universe host or a runner image | L × M | `universe.sh`'s tool check fails naming it (B.1); runners carry git |
| R12 | Memory held while idle. One helper holds 257–303 MB for its whole life, idle periods included (L3), and one per install and arch in use at once (L1): two plugin versions active in two sessions hold two. Today N concurrent commands held N × that, but only while they ran | M × L | L3's idle period bounds the hold; §V.3 measures one helper's RSS under four clients (E14) |
| R13 | The startup refusal's reason is lost in `setup`'s preflight line, so a refused model reads as an unexplained crash | H × L | B.2.3's `helperPreflightDetail` change and its test, which fails on main |
| R14 | **A harness reaps the helper at the end of each tool call** (the Bash tool's process group, a sandbox's PID namespace, a Workflow seat's teardown, Antigravity's runner), so every search is cold, about 0.5 s (§I.2), and the value case is lost silently: searches still pass | M × H | Unmeasured on any harness (U12). §V.9 probes Claude Code (sandboxed and not, Bash and a Workflow seat) and Antigravity before Part B leaves draft; E8's reuse test makes reuse observable in CI. A harness that reaps it goes to gblock with the measurement |
| R15 | **Throughput under parallel seats.** One single-threaded engine serves every concurrent command (L4), so N seats prewarming sources at once queue where today N helpers ran on N cores; a long queue can reach a client's 120 s deadline | M × M | §V.3 measures queueing with four clients; the largest request is bounded at a quarter of the deadline (`realhelper_test.go:23-25`); L4's pool or threads if it fails, ruled by gblock |
| R16 | **A harness forbids Unix sockets or the runtime directory** (Claude Code's sandbox restricts Unix-socket connections unless allowed; an Antigravity sandbox is unknown), so vector search fails with `helper-socket` there | M × M | E12 makes it a named error, never a silent fallback; §V.9 probes it; a refusal on a supported harness goes to gblock with the measurement (§I.4, "Not offered") |
| R17 | A socket path over the platform's limit (104 bytes on macOS, 108 on Linux): a long `$TMPDIR`, a test's `t.TempDir()`, or a runner's temp path | M × L | L2 keeps the path short; the client refuses an over-long path by name before creating anything (B.10); tests and native-run use short directories (B.7) |
| R18 | **Windows cannot replace a running `feov-embed.exe`.** An update in place (Antigravity installs every version at one root; `fetch-bin.sh` replaces files under it, `fetch-bin.sh:266-267`) fails while a helper is up; Claude's per-version cache directories avoid it, but removing an old version's directory fails until its helper exits | M × L | `fetch-bin.sh` installs all or none and retries on the next hook; the helper's idle exit (L3) frees the file within the idle period; `Stop` ends it at once by hand. Residue: an update on Windows Antigravity can wait up to the idle period. Unmeasured (U13) |
| R19 | Stale state: a socket file or lock record left by a killed helper, or a client connecting while the helper exits on idle | M × L | The OS releases the lock on death; the next holder unlinks the socket before binding (B.9 step 3); idle exit closes the listener and unlinks before the lock frees, and a client caught in that instant starts or connects again (B.9 step 8, B.10 step 3); E10, E11 and the Go-side idle-race test cover them |
| R20 | A stuck helper (a request that never returns, a wedged loop) holds every client of the key | L × M | The watchdog exits it (L7, B.9 step 7); clients' deadlines name `helper-deadline` without killing; `TestAStuckRequestEndsTheHelper` |
| R21 | A test, a universe or a fake talks to the user's live real helper because it carries the same digest | M × M | The key includes the resolved executable path (L1); the Go-side key test (B.8) |
| R22 | A seat's environment (`FEOV_RUN`, `FEOV_AGENT_ID`, …) lives on in a long-lived helper started from that seat | L × L | The spawn environment drops every `FEOV_` variable (B.10) and a test asserts it (B.8). The helper reads none of them |

## V. Verification Plan (the checklist)

Each check names what re-arms it.

1. **Part A, reproducibility and fidelity.**
   - Command: the recipe branch's workflow, `gh workflow run model-gte-small-litert.yml --ref model/gte-small-litert`.
   - Expected:
     - two conversions' sha256 compared and reported (U3);
     - the probe on all five targets reporting fidelity ≥ K4's bar;
     - 8 signatures, each passing F-a's check, with the plan logged;
     - `VerifyAndBuildFromBuffer` accepting the merged file (U9);
     - the first Windows run of the merged file (U1).
   - Also: the workflow file's `permissions:` block reads `contents: read` and nothing else.
     `grep -n 'secrets\.' model-gte-small-litert.yml` finds no hit in any job that runs Python. The `release` job
     installs nothing (K2).
   - Re-armed by: any change to the recipe, the lock, the workflow or the Hugging Face revision.
2. **Local gates.**
   - Command: `go -C scripts run ./check`, after `unset $(env | grep -o '^FEOV_[A-Z_]*')`.
   - Expected: 0 failures, read from the fail count, not the exit code.
   - Covered: `TestNativeDigestMatchesSources`, `nativedigest -check`, `TestNoPinNamesMicrosoft`, staticproof's
     tests, releaseassets' tests, `fetchbingen -check` if K3 changes `fetch-bin.sh`, and the Go-side lifecycle and
     preflight tests (B.8), which build the fake helper in serve mode.
   - After the run, `pgrep -f 'fakehelper.*--serve'` (or the runtime directory's lock records) finds nothing: the
     tests stopped every helper they started.
   - Re-armed by: any file in B's tree.
3. **Cold start, memory and queueing (U2, U11).**
   - Command: `TestEmbedSpeedMeetsS6` in native-run on the three S6 targets, with no helper running for the key, so
     the cold query pays spawn, hash, load, allocation, the wait for the socket and one embed.
   - Expected: cold query ≤ 1.5 s, logged with the target, the CPU and the split (spawn to ready byte, ready to
     handshake answered, the embed).
   - One helper's memory under load (E14, R12, R15): on linux-amd64, four clients embed `len200.jsonl` at once
     through one helper. Expected: one helper process for the key; its peak RSS (`/usr/bin/time -v` on the helper,
     or `VmHWM` from `/proc/<pid>/status`) in the 257–303 MB range one helper measured; each client's per-request
     wait logged. The figures go to gblock; a p95 wait over a quarter of the deadline returns L4 to him.
   - Measured before Part B leaves draft, by running native-run on the PR.
   - Re-armed by: `main.cpp`'s load and allocate path, the server loop (B.9), the client's start path (B.10), or the
     model.
4. **Every target, real helper, real model** (the driveable check on real data).
   - Job: `native-run` on the PR's head, all five legs plus the windows-amd64 servercore container (`hooks.yml:494-545`).
   - Expected: every `NATIVE_RUN_MUST_PASS` name passed, including the six restored ones. The step's must-pass check
     (`:451-485`, list read at `:466-468`) is the check.
   - The new real-helper tests (B.8, all on the must-pass list, B.7) pass on every leg and the servercore container:
     `TestEveryRefusedModelNamesItsReason`, `TestTheDelegateKnobIsRefused`, and the lifecycle tests for E8–E12 and
     L7. The setup preflight test and the Go-side lifecycle tests build the fake, so they run in §V.2, not here.
   - native-run's last step finds no helper still running under the leg's `NATIVE_HELPER_RUNTIME_DIR` after the
     tests' cleanups; one left running is a failure naming its key (a test that leaks a helper).
   - U8, the static one-file model on linux-amd64 with AVX2 only:
     - Read the drawn CPU from each linux-amd64 S6 log line (`cpuDesc` lacks `avx512f`).
     - Until one linux-amd64 leg has drawn such a part, re-run native-run on the PR's head.
     - Record that leg's chunks/s and cold query; they set K5's per-class bar.
     - Under K5's "keep 5.0", that leg's red is the expected outcome, and it goes to gblock as the finding.
   - What it proves: S5 on 300 real texts against `ref_gte.npy`; S6 on 100 real 200-word chunks; the deadline at
     16 × 512 ids; the handshake model sha equal to the pin.
   - Re-armed by: `native/**`, `internal/vecembed/**`, `internal/nativehelper/**`, `hooks.yml` (`releaseassets/native.go:74-87`).
5. **Release fuzz (AGENTS.md).**
   - The release sweeps run on a pull request that changes FEOV's `tools/`, `hooks/` or `debate.js`, or `hooks.yml`
     (`hooks.yml:1023-1026`). Part B changes `tools/internal/nativehelper/digest_gen.go` and `hooks.yml`, so the filter
     should see it (U5).
   - Expected: `release-fuzz-build`'s scope step prints "the release sweeps run for:" with those paths, and the four
     `release-fuzz` parts and `release-fuzz-tally` are green on the PR's final head.
   - A skipped fuzz step means the filter did not see the change; that goes to the human.
   - Not run locally.
   - Re-armed by: any push to the PR.
6. **Imports and fetches (U4, U6).**
   - Read `native-build`'s staticproof output and `dumpbin /dependents` on both Windows legs.
   - Expected: the PE list equals B.6's narrowed allowlist.
   - Read the LiteRT build's `fetches.txt` on every leg. Expected:
     - Ideally 0 configure downloads, because §II.1's four are pinned and fed in.
     - Otherwise exactly §II.1's list for that leg (4 on x86, 3 on arm64), every one hash-checked, with 0 clones and no
       `github.com/microsoft`.
   - Read the helper's stripped size on every leg against B.6's bound, and the darwin local-symbol count against
     `machOMaxLocalSyms`.
   - Re-armed by: LiteRT, XNNPACK or MSVC pin changes.
7. **OCR goldens (K9).**
   - Job: native-run's `corpus-readings-<target>` artifacts.
   - Expected: each of the 65 goldens differs from main on line 1 only.
   - The second pass of native-run and `ocr-corpus` is green.
   - Re-armed by: `native/build.sh`, `native/PINS.txt`.
8. **Plan gate.**
   - Command: `/prosthetic-conscience:plan-audit plans/feov-embed-litert.md`.
   - Runs again after gblock rules K1–K9, F-a, F-c and L1–L7.
9. **Does a helper outlive the command that started it, on each harness? (U12, R14, R16)** A probe, before Part B
   leaves draft, because the value case rests on it and no CI job can see it.
   - The probe is a scratch program, not shipped: a static Go binary that, when no helper answers on a Unix socket
     under the runtime directory L2 names, starts a copy of itself detached as B.10 specifies (new session, stdin
     from the null device, a ready byte on stdout) and exits; the copy serves its pid and uptime on the socket and
     exits after 10 minutes idle.
   - Run it twice, 30 s apart, as separate tool calls, on: Claude Code's Bash tool unsandboxed; the Bash tool with
     the sandbox enabled; a Workflow seat's Bash call; Antigravity's command tool. Both harnesses, on this machine, per
     gblock's 2026-11-22 rule that a claim about what a harness does or does not do is tested live on both.
   - Expected: the second call reports the first call's pid, on every harness. A harness that reaps the copy, or
     refuses the socket or the directory, is a finding for gblock with the transcript (R14, R16).
   - Re-armed by: a client release of either harness, or a change to B.10's detach.
10. **Warm latency against the baseline (E13, U15).**
    - Fixture: `run-archive/2026-11-12_is-91-prime-1838.tar.gz` (epoch 72), migrated twice in scratch: with FEOV
      1.75.0's `feov-migrate` for the baseline arm (as `feov-call-cost` did), and with Part B's own `feov-migrate` for
      the new arms, because Part B's binary refuses an epoch-74 record (`requireThisEpoch`). Each copy is read-only
      during the bench (events count and max id checked before and after).
    - Command: `~/.claude/scratch/feov-call-cost/harness/bench.py`'s arms on linux-amd64, interleaved in the same
      rounds: the installed 1.75.0 `search_warm` arm (the baseline, re-measured rather than read from the stored
      424.8), Part B's `feov-record` `search_warm` arm against a helper started before the first round, and a new arm
      that only connects, handshakes and closes (the socket round trip). 15 rounds, round 0 dropped, load1 recorded per
      sample and a sample void above 8, other tenants listed (AGENTS.md "Timing").
    - Expected: Part B's warm search median and p90 against the same rounds' 1.75.0 arm, the round trip's median and
      p90, and the
      helper's pid the same in every round (read from the lock record before and after). Projection: about 62 ms plus
      the round trip (§I.2); the figures go to gblock whatever they are.
    - Re-armed by: the server loop, the client's connect and handshake path, or `reportsearch.go`'s path.
11. **The Windows transport (L5, U14).**
    - Before Part B leaves draft: on `windows-2025`, `windows-11-arm` and the servercore container, a probe job on the
      PR's branch runs the built helper's server and a Go client over the transport L5 picks: bind, connect, a
      deadline that fires, a stale socket file reclaimed after `TerminateProcess`, the socket file unlinked while the
      listener is still open (B.9 step 8's order), a client reading the lock record while the helper holds its
      `LockFileEx` range (B.9 step 1), and the exe's imports (`dumpbin /dependents`).
    - Expected: each step passes on all three; the imports are `kernel32`, `advapi32` and, under AF_UNIX, `ws2_32`.
      A failure returns L5 to gblock with the error.
    - Then E8–E12 run there in native-run on every push.
    - Re-armed by: the Windows transport code on either side.
12. **`feov-ocr`'s start-up cost (L6).**
    - native-run logs, on every target, `feov-ocr`'s spawn-to-handshake time from `Require` in the existing tests.
    - Expected: a figure per target, recorded for L6's follow-up. No bar.
    - Re-armed by: `native/feov-ocr/**`, `native/frame/**`.
13. **Release.**
    - The first FEOV tag after Part B runs the release job's `releaseassets -check` with the model in `$DIST`. Per
      F12 there is no dry run.
    - The tag is gblock's call.

### Unverified at the time of writing (each is a check above)

- **U1.** The one-file 36,159,384 B model has run on linux-amd64, linux-arm64 and darwin-arm64 only. Windows ran the
  50.9 MB unmerged form. Covered by §V.1 and §V.4.
- **U2.** Cold start with 8 eagerly allocated signatures against the 1.5 s bar was never measured. Covered by §V.3.
- **U3.** Conversion reproducibility: only one export of each form exists. Covered by §V.1.
- **U4.** windows-amd64's LiteRT DLL imports were not captured. Covered by §V.6.
- **U5.** Whether the release-fuzz path filter sees Part B is read from `hooks.yml:1023-1026`, not observed. Covered by
  §V.5.
- **U6.** LiteRT's configure-download lists were saved for linux-amd64 and windows-arm64 only (§II.1). linux-arm64,
  darwin-arm64 and windows-amd64 are inferred, not read. Whether the build can be fed all four so that it fetches
  nothing is unmeasured. Covered by §V.6.
- **U7.** The recipe change to named signature inputs (A.1) is unmeasured. Covered by §V.1.
- **U8.** The static one-file model's speed on linux-amd64 with an AVX2-only CPU was never measured. The static 8-file
  build did 4.83 on windows-amd64 (EPYC 7763); the PyPI wheel did 5.4–5.6. Covered by §V.4 (K5).
- **U9.** `VerifyAndBuildFromBuffer` has never run on the merged file; the bench used `BuildFromFile`. Covered by §V.1.
- **U10.** The helper binary's size and darwin local-symbol count: only the bench probe was measured. Covered by §V.6.
- **U11.** One helper's peak RSS and per-request wait with four clients (E14, R15). Covered by §V.3.
- **U12.** Whether a detached helper survives the end of the tool call that started it, and whether the socket is
  allowed, on Claude Code (sandboxed and not, Bash and Workflow seats) and Antigravity. Nothing was probed. Covered
  by §V.9.
- **U13.** Whether `fetch-bin.sh`'s replacement of `feov-embed.exe` fails while the helper runs on Windows, and how
  Claude's removal of an old version directory behaves then. Inferred from `fetch-bin.sh:266-267`, not observed.
  Covered by §V.11's runners only in part; the update path itself is unmeasured.
- **U14.** AF_UNIX on Windows: Go's `net` support for `unix` there and Winsock's in the servercore image are from
  knowledge, not observed here. Covered by §V.11.
- **U15.** The socket round trip and the warm search under the persistent helper. Projected, never measured.
  Covered by §V.10.
- **U16.** The 214 ms share of today's spawn attributed to the model's SHA-256 is inferred from a strace gap by
  source order (`~/.claude/scratch/feov-call-cost/RESULT.md`); no timer wraps the hash. It sizes ruling 2's saving,
  which E4's split (§V.3) measures directly on LiteRT.
