# `feov-embed` moves from ONNX Runtime to LiteRT

> STATUS: draft for gblock, rewritten 2026-12-10 as the engine swap only. gblock approved writing this plan on
> 2026-12-05; no code moves until he approves it. gblock ruled every fork K1–K11 and F-a–F-h on 2026-12-15 (K2, K4,
> K5 and K11 first, the rest later that day); the body follows each ruling. Every other choice here is the
> lead's, reversible, and disclosed. Audit round 8 raised three more decisions, X1 (the crafted-file path), X2
> (re-arming the probe build) and X3 (the torch-index entries' dates); gblock ruled them on 2026-12-17. The audits
> since raised four more, X4 (model data stored outside the file), X5 (torch's date), X6 (a committed test of the
> recipe's refusals) and X7 (`feov-record`'s cache save); gblock ruled them on 2026-12-19 (§I.4, end), and the body
> follows each. No fork is open. The plan-audit gate runs on this draft (§V.8).
> **Premise (2026-12-10).** `github.com/microsoft/onnxruntime` is public again, and the pinned
> `onnxruntime-1.31.1.tar.gz` matches its sha256 in `native/feov-embed/PINS.txt:12`. #2012 (merged 2026-12-10)
> empties `NATIVE_HELPERS_PAUSED` and returns `feov-embed`'s six tests to `NATIVE_RUN_MUST_PASS`, so FEOV builds and
> releases on ONNX Runtime without this plan: FEOV 1.76.0 (2026-12-15) and 1.77.0 (2026-12-17) are published
> with the ONNX Runtime `feov-embed` for all five targets and both `.ort` exports. gblock ruled on 2026-12-10 that the swap continues ("Continue it"). This
> plan does not unpause anything; Part B's base is a main that holds #2012.
> **Scope (gblock, 2026-12-10: split).** This plan swaps the engine and keeps today's runtime shape: Go spawns a
> fresh `feov-embed` per command, as on main. The persistent helper gblock ruled on 2026-12-09 is a separate, later
> plan, tracked in #2007; its design and its audit findings are there. The version of this plan at `c040eb092` (the
> same swap) passed plan-audit with notes; this revision applies those notes and the swap's findings from the audit
> of `eb64207ba`.
> Line numbers are against `origin/main` at `0837cd89f` unless a line says otherwise. `.github/workflows/hooks.yml`,
> `scripts/universe.sh` and `internal/setup/run.go` are read at `origin/main` `878ccf883`, which is merged into this
> branch (2026-12-19); every other file this plan cites is the same there as at `e092bb4b0`, except one comment line
> of `fetchcache.go` that moves nothing. `docs/local-development.md:110` and `nativedigest` (whose `-verify` verb,
> `devcmd/nativedigest/main.go:17-19`, `:52-53`, `:92-103`, `:153-205`, B.4 lists) are read at `e092bb4b0`.
> `fetch-bin.sh`, `doctor/main.go`, `native_fix_test.go`, `install-helpers/action.yml` and `scripts/check/gates.go`
> moved under #1994 (§II.5) and are re-read on Part B's base. The bench branches are read at `bench/litert-shrink`
> `e477c87e4` (which carries `bench/embed-static` `26eadd54f`) and `bench/embed-engines-2`.
> The event-schema epoch is 86 at `878ccf883` and in FEOV 1.77.0; this plan does not change it.
> This plan amends `plans/native-helpers.md` (approved 2026-11-06): it replaces that plan's Part 3 engine, F10's
> per-arch exports, L2, and `feov-embed`'s share of F3. Everything else there (the frame protocol, provisioning,
> identity, the per-call child lifecycle, the native jobs, F1–F20 otherwise) stands and is reused unchanged.

## I. Summary & Goals

### 1. Objective

`feov-embed` stops building ONNX Runtime and builds LiteRT (TensorFlow Lite's runtime with the XNNPACK delegate)
instead, from sources pinned by commit or sha256, none of them under `github.com/microsoft`. It loads one model file,
gte-small converted with dynamic-range int8 quantization into one `.tflite` holding 8 fixed-length signatures
(64, 128, …, 512 tokens), the same file on every target. With the engine replaced, no source `feov-embed`'s build
fetches is hosted under `github.com/microsoft`, and its embeddings sit closer to FP32 gte-small (mean cosine 0.99958
against `ref_gte.npy` on all five targets, against ONNX Runtime's 0.98443 on x64).

**Rulings this plan carries:**
1. **Split (gblock, 2026-12-10).** This plan is the engine swap on today's per-call transport: each command that
   embeds spawns `feov-embed`, handshakes, embeds and closes it, as on main. It accepts the projected warm-search
   regression that shape costs on LiteRT, about 507 ms against 424.8 ms today (§I.2).
2. **The model's integrity hash runs once per helper process (gblock, 2026-12-09).** Under the per-call shape a
   helper process lives for one command, so that is once per command, as today. The install-time `SHA256SUMS` check
   in `fetch-bin.sh` (`scripts/fetchbingen/fetch-bin.sh:314-322`) stays.
3. **The persistent helper** (lazy start, the model kept loaded, a local socket, idle exit; gblock, 2026-12-09) is
   not in this plan. It is #2007, which holds the measurements, gblock's rulings, the design at `eb64207ba` and that
   design's open audit gaps and forks.
4. **Continue (gblock, 2026-12-10: "Continue it").** The swap proceeds with ONNX Runtime's repository public again.
   The value case it rests on is §I.2: independence from `github.com/microsoft` and fidelity.
5. **K2, the conversion runs now, in two steps (gblock, 2026-12-15).** The inputs are downloaded as wheels and
   pinned files on a GitHub-hosted runner whose egress is blocked to an allowlist by StepSecurity Harden-Runner, and
   the conversion runs inside a gVisor (`runsc`) container with no network (§I.4 K2, §III.A.1).
6. **K4, S5's bar is raised to mean ≥ 0.999, min ≥ 0.995 (gblock, 2026-12-15).**
7. **K5, S6 has a bar per CPU class (gblock, 2026-12-15):** 5.0 chunks/s where `cpu.X86.HasAVX512F` holds and on
   arm64; on AVX2-only x64, about 0.9× the figure §V.4 measures there.
8. **K11, the release job's gate is a protected `model-release` environment whose required reviewer is gblock
   (gblock, 2026-12-15).** He creates it before any push carries the release job.
9. **The rest of §I.4, ruled by gblock on 2026-12-15:** K1 (the pause mechanism is deleted), F-d (the preflight's
   refusal reason, `native-build`'s 75-minute timeout and K1's deletion ship as one small PR before Part B: Part 0), K3 with
   F-c (`ASSETS` takes one installed name, in its own PR after Part B, #2010), K6 (mirror later, #2009), K7 (the
   conversion recipe lives on main under `native/feov-embed/convert/`, with a Python exemption in AGENTS.md scoped
   to it), K8 (`model-gte-small-v1` is deleted after the first LiteRT FEOV release, #2011), K9 (`feov-embed` gets its
   own `native/feov-embed/build.sh`), K10 (the LiteRT swap), F-a (a property-level delegate check), F-b (eager
   allocation of all 8 signatures; lazy only if §V.3 fails), F-e (the probe legs hard-fail, and the release job
   `needs:` them), F-f (Part B states the orphaned `.ort` residue; #2010 prunes), F-g (download and conversion are
   separate jobs with separate allowlists), F-h (gVisor's sha512 is committed only when the bucket's value and the
   GitHub release's `SHA512SUMS` agree), and `fence.py` is kept.
10. **X1–X3, ruled by gblock on 2026-12-17:** X1 (the crafted-model path is an accepted residue: the helper keeps
    LiteRT's full builtin op resolver, and K2 states the risk), X2 (a probe-only link break from `native/build.sh` or a
    `PINS.txt` surfaces at the next conversion), X3 (`fence.py` looks up torch's nine dependencies on PyPI by sha256 and
    applies the cutoff to them).
11. **X4–X7, ruled by gblock on 2026-12-19:** X4 (the helper refuses, before the interpreter is built, a model that
    stores data outside the flatbuffer; this narrows X1, which otherwise stands), X5 (`fence.py` checks torch's own
    upload date on the PyTorch index, so every locked file has a date check), X6 (a committed test drives every
    `fence.py` and `tally.py` refusal in the model workflow), X7 (`feov-record`'s cache save after it runs the model
    is an accepted residue).

**Why, with ONNX Runtime reachable.**
- **The dependency is Microsoft's to withdraw, and it was withdrawn once.** `github.com/microsoft/onnxruntime`
  answered 404 from 2026-11-17 until 2026-12-10, with no statement from Microsoft found
  (`~/.claude/scratch/litert-plan/CHECKPOINT.copy.md`, 12-10 update). For those 23 days `native-build` could not
  fetch `feov-embed`'s ONNX Runtime source (`native/feov-embed/PINS.txt:12`), #1903 paused the helper, and a release
  tag refused while it was paused (`.github/workflows/hooks.yml:39-40`). Two other Microsoft repositories of the ONNX
  tooling, Olive and onnxscript, still answered 404 on 2026-12-10 (same note).
- **ONNX Runtime's tarball is not the only Microsoft source.** ONNX Runtime 1.31.1's configure declares
  `github.com/microsoft/GSL` unconditionally (`cmake/external/onnxruntime_external_deps.cmake:420-432` in the pinned
  tarball; fetched unless `find_package` finds an installed Microsoft.GSL 4.0), and its `cmake/deps.txt` names five
  more `github.com/microsoft` archives (wil, mimalloc, onnxruntime-extensions, DirectX-Headers,
  cpp_client_telemetry). Which of those five main's configure fetches is not recorded: `ort_check_fetches` prints a
  count, not the list (`native/build.sh:155-172`). ONNX Runtime has its own answer: its configure
  substitutes `${onnxruntime_CMAKE_DEPS_MIRROR_DIR}/<url>` for every `https://` URL in `deps.txt` when that file
  exists (`cmake/external/onnxruntime_external_deps.cmake:24-31` in the pinned tarball), and main already feeds mp11
  through it (`native/build.sh:137-153`). So hosting the tarball and those archives on this repository (§I.2's second
  column) leaves no fetch from `github.com/microsoft`. What it does not change is who authors the code: every ONNX
  Runtime version bump or fix is still taken from Microsoft's repository, and the fidelity stays at main's S5 line (0.984 / 0.966).
- **Fidelity.** ONNX Runtime's int8 exports measure 0.98443 mean / 0.9656 min against `ref_gte.npy` on x64, at S5's
  line (`~/.claude/scratch/embed-bench2/RESULT.md`); LiteRT measures 0.99958 / 0.9964 on its worst target. Whether
  that gain moves retrieval quality is unmeasured: the SciFact and NFCorpus result that justified 8-bit was measured
  at the lower fidelity (K4).

The op does not move. The frame op (`embed`, op 16), its arguments (int64 ids and an all-ones int64 mask per
text, exact length, at most 512 ids: `internal/vecembed/vecembed.go:16`, `:23`, and the request loop at
`vecembed.go:109-117`), its result (384 float32, mean-pooled, L2-normalized), the frame's bytes, `ProtocolVersion` and
`nativehelper`'s child transport are unchanged. Everything that changes is under `native/`, in a new workflow for the
model (Part A), in `hooks.yml`'s native jobs, in `setup`'s preflight line (Part 0), in AGENTS.md's Go-only rule (the
recipe's exemption, K7), and in tests and text that name ONNX Runtime, the `.ort` exports or S5's and S6's bars. The
per-arch `ASSETS` machinery is simplified after Part B, in #2010 (K3).

### 2. Why not something else (the value case)

The naive alternatives, and what this plan beats each by:

| | Stay on ONNX Runtime (main after #2012) | ONNX Runtime, its pinned tarball hosted on this repository | CTranslate2 int8 (Ruy) | **LiteRT int8 (this plan)** |
|---|---|---|---|---|
| Fetches from `github.com/microsoft` | the tarball and GSL at least (§I.1) | none once mirrored: the tarball (sha-identical, `92ffbf8b…`, archived in `~/.claude/scratch/onnxruntime-404/`) and the six `deps.txt` archives through ONNX Runtime's mirror directory | none | **none** (E1 tests it) |
| Code authored by | Microsoft | Microsoft; a version bump or fix still comes from Microsoft's repository | OpenNMT, Google (ruy) | Google (LiteRT, TensorFlow, XNNPACK, …) |
| Work | none | a one-time release, `PINS.txt` records, and the six archives in the mirror directory | an engine swap | an engine swap (this plan) |
| Warm report search | 424.8 ms (measured) | same | not measured | ≈ 507 ms (projected, §I.2 below) |
| Fidelity, mean / min (S5 on main is ≥ 0.984 / ≥ 0.966; K4 raises it to ≥ 0.999 / ≥ 0.995) | 0.98443 / 0.9656 on x64: at the S5 line (`embed-bench2/RESULT.md`) | same | 0.99966 / 0.9979 | **0.99958 / 0.9964** worst target |
| S6 on one thread (5 chunks/s on main; per CPU class under K5) | met (7.1 EPYC 7763; 5.9 N2; 5.9 M1) | same | **fails on all three S6 targets**: 4.57, 4.53, 4.98 (`embed-static/RESULT.md`, Final) | met on the CPUs drawn: 27.21 Xeon 6975P-C, 7.80 Neoverse-N2, 9.11 M1 (8-file form); 14.90 EPYC 9V74, 7.79 N2, 8.57 M1 (the one-file form). **Not met on AVX2-only x64**: 4.83 on an EPYC 7763 (static build, windows-amd64) |
| Static on all five targets under main's unchanged `Check("feov-embed")` | yes | yes | yes | **yes**, 3.6–6.5 MB against the 8 MiB bound |
| Model bytes | 33,844,232 per arch, two exports | same | 34,309,153 | **36,159,384, one file for every arch** |

**What it costs:**
- **A new C++ dependency tree of 16 upstream sources**, against ONNX Runtime's tarball, Boost.MP11, a Python wheel and
  the hash-checked dependency downloads ONNX Runtime's configure makes (counted by `ort_check_fetches`, not listed).
  The trade is fewer Microsoft-hosted sources, not fewer sources: each of the 16 can vanish the way `onnxruntime`
  did, and K6's ruling mirrors them later, not now (R4, #2009).
  - 12 repositories pinned by commit: LiteRT, TensorFlow and 10 dependencies (`bench/embedstatic/PINS.txt` on
    `e477c87e4`, records at lines 5–6 and 10–19; line 22 is CTranslate2, not part of this build).
  - Up to 4 configure-time downloads that LiteRT's CMake makes itself, each hash-checked (§II.1): pthreadpool, FP16,
    OouraFFT and ARM_NEON_2_x86_SSE.
- A conversion toolchain from PyPI (torch, litert-torch, ai-edge-quantizer, transformers) for the model, during a PyPI
  supply-chain incident whose scope is not established here (R3, K2 ruled). ONNX Runtime's exports needed the same class of toolchain once;
  this plan pins it by hash, downloads it as wheels behind an egress allowlist, and runs it only inside a gVisor
  container with no network.
- **A speed regression on x64 without AVX-512, below S6's bar.**
  - The static build, the form that ships, measured **4.83 chunks/s** on an EPYC 7763 (windows-amd64,
    `embed-static/RESULT.md`, grid, run 47494023929). ONNX Runtime's helper did 7.1 on that CPU
    (`plans/native-helpers.md` S6).
  - The 5.4–5.6 that `embed-bench2/RESULT.md` reports on an EPYC 7763, and on an EPYC 9V74 with AVX-512 hidden (debug
    run 47102259872), came from the PyPI wheel `ai-edge-litert` 2.3.0, not from the static build (that file's "Limit"
    note: "Every new arm ran from a Python wheel").
  - GitHub's x64 runners do draw AVX2-only parts, so `TestEmbedSpeedMeetsS6` on linux-amd64 is expected to be red
    whenever one is drawn under a single 5.0 bar (R1); K5's ruled per-class bar answers it. The static one-file model on linux-amd64 AVX2-only is unmeasured (U8).
- Peak RSS of the one-file model with all 8 signatures allocated: 257 MB linux-amd64, 258 MB linux-arm64, 303 MB
  darwin-arm64 (`litert-shrink/runs/47553435758/tally/summary.md`). The ONNX Runtime helper's RSS was never measured,
  so this is a figure, not a comparison. Under the per-call shape it is held once per concurrent command (F-b, R12).
- **A short query embeds slower.** LiteRT pads to the nearest signature, so a 32-token query costs 30.2 ms (the L64
  bucket) against ONNX Runtime's 12.7 ms at its exact length; at 512 tokens they are level, 306.6 against 314.2 ms
  (`~/.claude/scratch/feov-call-cost/RESULT.md`, table).
- **A warm report search is projected about 19% slower: about 507 ms against 424.8 ms today.** gblock accepted this on
  2026-12-10 (ruling 1); #2007 is the plan that removes it. The table below is the evidence.

**The warm-search regression, and the numbers it was accepted on.** Source: `~/.claude/scratch/feov-call-cost/RESULT.md`,
15 interleaved rounds on linux-amd64 with load1 3.1–8.0, re-summarised from `harness/main.csv` with
`harness/summarize.py` (the table it prints matches `RESULT.md`'s). The installed FEOV 1.75.0 was measured (ONNX Runtime
helper, epoch 74), not main.

| Phase (median, ms) | Measured, ONNX Runtime, per call (today) | Projected, LiteRT, per call (this plan) |
|---|---:|---:|
| `feov-record` work (start, DB open, report, vector-cache read, ranking) | ≈ 32 (27.6 before the spawn + 4.1 after the helper exits, strace split) | ≈ 32 |
| Helper spawn to handshake | 376.2, of which ≈ 214 is the model's SHA-256 (**inferred** from a strace gap by source order, `main.cpp:187`; no timer wraps it), 141.9 session creation, 32.2 file read | ≈ 229 SHA-256 of 36.16 MB (214 scaled by size: an inference from an inference) + 185.0 load and allocate 8 signatures (measured, LiteRT probe) |
| Query embed | 3.9 (strace) / 12.7 (direct, 32 tokens) | 30.2 (L64 bucket) |
| Helper exit | 13.2 | ≈ 31 (probe exit) |
| **Warm report search** | **424.8** (p90 606.9); the parts above sum to ≈ 425 with the strace embed | **≈ 507** (32 + 229 + 185 + 30 + 31) |

- The 89% share is measured: spawn and handshake are 376.2 of 424.8 ms.
- 507 ms is a projection from probe arms, not a measured search (§V.9 measures it). It assumes eager allocation of all
  8 signatures, which F-b's ruling ships; allocating only the bucket a search needs (L64 for a query) was not
  measured, and F-b's ruling moves to it only if §V.3 fails.
- The hash is per process under both columns: "once per helper process" (ruling 2) is today's behaviour under
  per-call spawning, so this plan claims no saving from it.
- A plain read (`count-claims`) is 16.1 ms and does not touch the helper.
- The fetch prewarm path (`fetchcache.go:867`, `pageread.go:536`, `readscanned.go:234`) was not timed.

The value case is independence and fidelity, not urgency: FEOV releases on ONNX Runtime while this plan is open.
Staying on ONNX Runtime keeps at least two fetches from `github.com/microsoft`, one of which was withdrawn for 23
days. Hosting its tarball and its Microsoft archives here is the cheap rival: one release and a few pins, no fetch
from Microsoft, today's speed and warm search kept. Against it, the swap buys two things. First, independence of
authorship, not only of hosting: with ONNX Runtime every upgrade or security fix is taken from Microsoft's repository,
which was unreachable for 23 days; with LiteRT none is. Second, fidelity from main's S5 floor (0.98443 / 0.9656, the
min below S5's 0.966) to 0.9996, a gain whose effect on retrieval is unmeasured; K4 raises S5 to hold it. CTranslate2 also gives both and
misses S6 on all three S6 targets. LiteRT is the only measured engine that gives both, clears S5 on every target,
clears S6 on the CPUs each S6 target drew, and builds static on all five. gblock ruled on 2026-12-10 that the swap
continues (ruling 4) with ONNX Runtime public again; K10 set the hosted-tarball option beside that ruling, and
gblock ruled the swap.

Its price:
- speed on AVX2-only x64, under 5.0 (4.83) and about 0.68× of ONNX Runtime: K5 ruled a bar per CPU class;
- a warm search about 82 ms slower under the per-call shape, accepted by gblock (ruling 1);
- 16 upstream sources in place of ONNX Runtime's, none of them Microsoft's, mirrored later (K6, #2009);
- a one-time model conversion on a PyPI toolchain, run as K2 ruled (download behind an allowlist, convert in gVisor).

Because nothing waits on it, every fork below was ruled for the better design rather than the faster release.

### 3. Success criteria

S1–S10 of `plans/native-helpers.md` stand, except S5's values and S6's single bar, which K4 and K5 replace (E3,
E4). This plan holds `feov-embed` to them on the new engine, and adds:

- **E1.** No pinned source, download or toolchain fetch in `feov-embed`'s build names `github.com/microsoft`;
  `TestNoPinNamesMicrosoft` (new, `nativesrc`) reads every `PINS.txt` record under `native/` and fails on one.
- **E2.** `feov-embed` passes `staticproof`'s `Check("feov-embed")` on all five targets in `native-build`, with the
  per-artifact allowlist narrowed to what LiteRT imports (§III.B.6).
- **E3.** S5 on every target, measured in `native-run` on the helper and the one model the release publishes. The bar
  is K4's ruling: mean ≥ 0.999, min ≥ 0.995.
- **E4.** S6 on linux-amd64, linux-arm64 and darwin-arm64 in `native-run`: K5's per-class bar (5 chunks/s with AVX-512 and on arm64,
  about 0.9× §V.4's measurement on AVX2-only x64) on `len200.jsonl` and a cold
  query within 1.5 s (`vecembed/realhelper_test.go:28-33`). Under the per-call shape every query is cold: it pays
  spawn, the model's hash, load, allocation of 8 signatures and one embed. The cold query on the one-file model is
  **unmeasured** (R2).
- **E5.** Every signature the helper serves runs through the XNNPACK delegate. At startup the helper refuses a model
  that fails F-a's ruled property-level check: every heavy op inside the XNNPACK delegate (§III.B.2). It refuses by
  exiting non-zero before the handshake, with its reason as the **last line it writes to stderr**. Go reports
  `helper-crashed` carrying that stderr, and `setup`'s preflight line prints the reason: today `helperPreflightDetail`
  drops `Stderr` (`internal/setup/run.go:457-483`), and Part 0 changes it. A builtin fallback returns plausible
  vectors slowly, and it must never pass silently.
- **E6.** `NATIVE_RUN_MUST_PASS` holds feov-embed's six tests as #2012 restored them (one renamed, B.8) and
  the two new real-helper tests (B.7); the pause mechanism is gone (K1, Part 0); and the release job's
  `dist` step expects `gte-small.int8.tflite` for every target (`TestTheReleaseExpectsTheRealModel`, B.8).
- **E7.** One model file, pinned by sha256 in `native/feov-embed/PINS.txt`; the conversion that produced it is
  committed on main under `native/feov-embed/convert/` with every input pinned by hash (§III.A, K7). The released
  file's sha256 equals the sha256 the probe legs hashed and ran (A.3).
- **E8.** The warm-search cost of the swap is measured, not asserted: Part B's warm `show report --search` against
  FEOV 1.75.0's in the same interleaved rounds (§V.9). No bar; the figures go to gblock beside the 507 ms projection he
  accepted.

### 4. Forks for gblock

Every fork is RULED (gblock: K1–K11 and F-a–F-h on 2026-12-15, X1–X3 on 2026-12-17, X4–X7 on 2026-12-19); each
entry says so, and the plan's body follows the ruling with no branch on it. Each rejected option keeps one line in its entry, with its reason; its machinery is not in the body. The
option wording is the agent's.

- **K1. The pause mechanism (`NATIVE_HELPERS_PAUSED`, #1903), emptied by #2012. RULED (gblock, 2026-12-15):
  delete it, in Part 0 (F-d).**
  - After #2012 the list is empty, so no configuration reaches #1903's code: the `native-scope` filter
    (`releaseassets.Unpaused`), the `Require` skip and their tests, all guarding an empty string. The release's `dist`
    check refusing a tag without every helper predates #1903 and stays. History holds the mechanism, and an upstream
    that vanishes again is answered the way #1903 answered this one, or by #2009's mirror.
  - Rejected: keep it, emptied, as one variable to set the next time a pinned upstream disappears; it is code no
    configuration reaches, and K6's mirror (#2009) is the answer to a vanished source.
- **K2. The conversion toolchain during the supply-chain incident. RULED (gblock, 2026-12-15): convert now, in two
  steps — download behind an egress allowlist, convert inside gVisor with no network.**
  - **The threat is code execution, not only a tampered model.** `pip install` and every `import` of torch,
    litert-torch, ai-edge-quantizer and transformers run third-party code (a `.pth` file, an import-time hook). The
    worst case is that code reaching a token or secret that can write to the repository or create a release, or
    reaching the network to fetch a second stage or send anything out.
  - **The ruling, as §III.A.1 builds it:**
    1. **Download, on the GitHub-hosted runner, behind Harden-Runner.** StepSecurity Harden-Runner, at a release
       ≥ v2.16.0 (the release that closes the DNS-over-TCP and DNS-over-HTTPS egress bypasses,
       `devansh.bearblog.dev/harden-runner-bypass/`), pinned by full commit sha, runs first in the job with
       `egress-policy: block` and an allowlist of `pypi.org`, `files.pythonhosted.org`, `download.pytorch.org`,
       `huggingface.co` and the Hugging Face CDN hosts its downloads redirect to. Those CDN hosts are read from an
       `egress-policy: audit` run of the same step (A.0), not guessed. The PyTorch index links torch's wheel at
       `download-r2.pytorch.org` and six of its nine dependencies at `files.pythonhosted.org` (read 2026-12-17), so
       the first is expected on the audited list beside the ruled four. The step runs `pip download --require-hashes
       --only-binary=:all:` against the two hash locks, with the pip the runner image ships (pip 24.0 on `ubuntu-24.04`),
       never one of the run's downloaded inputs, and fetches the nine Hugging Face files with `curl`, each checked
       against its pinned sha256. Wheels only and no install, so no package code runs in this step.
    2. **Convert inside gVisor.** gVisor's archive at a pinned point release is fetched from its bucket and checked
       against a sha512 committed on main beside the recipe (`gvisor.sha512`, written as F-h rules); `runsc` and
       `containerd-shim-runsc-v1` are installed from it, `sudo runsc install` runs, Docker restarts, and the step refuses unless `docker info` lists `runsc`. It then runs `docker run --runtime=runsc
       --network=none` on a base image pinned by digest, with the `inputs` artifact, its wheels directory and its Hugging
       Face directory, mounted read-only and an output directory mounted writable. Inside, pip installs from the local directory only
       (`--no-index --find-links <the wheels directory> --require-hashes`): first pip 26.3, by the image's own pip against its
       `requirements.lock` line, so that wheel is hash-checked before it runs, then both locks in one command by pip 26.3; the
       conversion writes the model to the output directory. A malicious `.pth` or import hook then runs with no
       network, behind gVisor's syscall boundary.
  - **What stays from the quarantine.** The recipe workflow's `permissions:` are `contents: read` and nothing else; it
    references no secret; every job that downloads or converts checks out with `persist-credentials: false`. The
    release is created by a separate job with `contents: write` that runs no Python and installs nothing (A.3).
  - **The lock.** Every Python input is pinned by sha256 in a lock written from the bench run's `pip freeze`, as two
    files because `pip download` takes one index per call: `requirements.lock` for PyPI (pip 26.3 among them) and
    `requirements-torch.lock` for the PyTorch CPU index. The bench's freeze holds versions only, so the locks' hashes are what the indexes serve when the locks are written;
    that they are the bytes the bench ran is an inference that neither index replaced a file. The bench's
    2026-11-16T00:00:00Z cutoff (the bench's `--uploaded-prior-to`, `models.sh:14`) is kept as a second fence, applied
    by a program rather than by pip: the runner image's pip 24.0 has no `--uploaded-prior-to` (pip added it in 26.0),
    and installing a newer pip on the host would run a downloaded input there.
    - **The fence program, `fence.py`**, committed on main under `native/feov-embed/convert/` (K7), standard library
      only, run with `python3 -I -B`. It holds the torch-index set as a constant: exactly `torch==2.14.1+cpu` and its
      nine dependencies from `download.pytorch.org/whl/cpu` (`models.sh:21`), each as `name==version` from
      `litert-shrink/runs/47549003013/models-sigs/litert-sigs/freeze-venv-litert.txt`: filelock, fsspec, Jinja2,
      MarkupSafe, mpmath, networkx, setuptools, sympy and typing_extensions. Those ten are exactly
      `requirements-torch.lock`'s entries.
    - **Every entry is dated by the index that publishes its bytes, read as data.** One constant names the source:
      `torch` is looked up on the PyTorch index (X5), every other entry of either lock on PyPI (X3).
      - PyPI: `https://pypi.org/simple/<name>/` with `Accept: application/vnd.pypi.simple.v1+json`. It lists every
        file PyPI serves under that name with its sha256 and `upload-time`, and `fence.py` searches the whole list for
        the locked sha256.
      - The PyTorch index: `https://download.pytorch.org/whl/cpu/torch/`, an HTML page (it answers `text/html` to the
        JSON `Accept` header too, observed 2026-12-19), read with the standard library's `html.parser`. The entry's
        file is the one `<a>` whose `href` ends in `#sha256=<the locked sha256>`, and its date is that element's
        `data-upload-time`. The host is on K2's ruled allowlist.
    - **Nothing is unfenced: an entry passes only with a date before the cutoff.** Each of these is a refusal naming
      the entry, on either index:
      - a failed lookup: any status but 200 (404 included), a timeout or network error, a body that is not the
        format above, an empty file list, or a listed PyPI file without a sha256;
      - the locked sha256 is not in the list, or the PyTorch page carries it on more than one `<a>`;
      - the matched file has no upload time, or one that does not parse as a time with a zone;
      - it was uploaded at or after the cutoff.

      It looks every entry up before it exits, so one run names every refused file. `requirements.lock` holds
      `models.sh:22`'s ten litert packages, their PyPI dependencies and pip 26.3 (uploaded 2026-11-02T20:34:25Z).
    - **A lock has one byte form, and anything else refuses before any request, naming the first line that differs.**
      pip decodes a requirements file, splits it into lines, joins continuations, strips comments and expands variables
      before it parses an entry, and a second reader that copies those steps can disagree with it. So the locks hold
      nothing those steps act on: every line is `<name>==<version> --hash=sha256:<64 lowercase hex>` and one LF, with
      one space, the name in `[A-Za-z0-9._-]` with a letter or digit at each end (pip reads a line that starts with `-`
      as an option), the version in `[A-Za-z0-9.+!]`, and no comment, blank line,
      backslash, carriage return, byte-order mark or other byte anywhere. `fence.py` reads the file as bytes, splits on
      LF alone, parses each line, writes the entries back in that form, and refuses unless the result is the file, byte
      for byte. A second hash, a URL, an option, a marker, an extra and a `coding:` line all fail that comparison. What
      a lock is for is written in the recipe, not in the lock. (Observed 2026-12-17 on two entries: pip 24.0 and 26.3
      both download from this form, and both also fetch an entry on the line after a comment that ends in a backslash.)
    - **What pip then fetched is checked, so no reading of the lock has to be trusted.** After `pip download`,
      `fence.py --wheels <dir>` hashes every file in the download directory and refuses unless their sha256 values are
      exactly the locks' entries: an extra file, a missing one, a changed one or anything not a regular file is named.
      An entry that only pip saw is an extra file here. The container installs with `--no-index` from that directory
      alone, so it can install nothing else.
    - Names are compared normalised (PEP 503: `Jinja2` is `jinja2`, `typing_extensions` is `typing-extensions`), and a
      name that appears twice across the two locks refuses. The one hash is that of the wheel the container's
      interpreter and platform select.
    - **It also refuses, before any request, an entry in the wrong lock:** an entry of `requirements-torch.lock` that
      is not one of the ten, any of the ten missing from it, and any of the ten found in `requirements.lock`, each
      named.
    - **It ends with its counts:** the entries in each lock and the entries dated. It exits 0 only when the two
      are equal and not zero.
    - **What it finds today (read 2026-12-17 and 2026-12-19, by the same lookups).** PyPI serves the identical bytes
      of all nine dependencies, uploaded between 2023-03-07 (mpmath) and 2026-10-19 (filelock). The PyTorch index
      dates torch's cp312 x86_64 wheel, sha256 `5a636357…`, 2026-09-30T19:47:44Z. All ten are before the cutoff.
    - **What a date is worth, stated:** each is the publishing index's own statement about its file. The hash pin, not
      the date, decides which bytes are installed. If an index restates a file's date as later than the cutoff, or
      PyPI stops serving a dependency's bytes, the fence refuses and the finding goes to gblock.
    - **Every refusal above and below is driven by a committed test, `test_recipe.py` (X6),** which also drives
      `tally.py`'s (A.1). It is standard library only and runs in the model workflow whenever the recipe changes.
      `fence.py` takes no flag for its cutoff or its index addresses, so no command line weakens it; the test loads
      the file by path, sets those constants to its own loopback server, and calls the program's `main`.
    - **Where it runs.** When the locks are written, and in the download job, before `pip download` (its egress reaches
      `pypi.org` and `download.pytorch.org`); §V.1 reads that run. A locked file uploaded at or after the
      cutoff fails each of them.
  - **Known advisories in the locks (OSV, all 72 entries of the bench's freeze queried 2026-12-17): two packages.**
    Both stay at the measured versions, because no step of the recipe reaches the vulnerable code, and nothing from
    either ships in `feov-embed`.
    - `setuptools==78.1.0`: CVE-2025-47273 (GHSA-5rjg-fvgr-3xxf, high, fixed in 78.1.1) is a path traversal in
      `PackageIndex.download`, reached by `easy_install` or a `setup_requires` fetch from an index. The recipe installs
      wheels only, with `--no-index`, in a container with no network, and builds no sdist. Two later advisories
      concern sdist building on macOS (CVE-2026-59890, fixed in 83.0.0) and legacy wheel installs on Windows
      (GHSA-xmj3-9gf7-h52w, fixed in 84.1.0). The PyTorch index serves no setuptools above 78.1.0, so a bump would
      move the entry to `requirements.lock` and make the ten nine; torch asks only for `setuptools>=77.0.3`.
    - `filelock==4.2.4`: 30 advisories published 2026-12-04, about lock files shared with another user or process on
      one host. The container holds one job and no other user. No fix lies inside the cutoff: 29 are fixed in
      4.3.0 (uploaded 2026-11-22) and one in 4.2.12 (2026-11-18).
    - CI does not report these: qlty's `osv-scanner` plugin matches `requirements.txt`, `Pipfile.lock`, `poetry.lock`
      and `pdm.lock` for Python (its definition in `qltysh/qlty`, read 2026-12-17), not `requirements*.lock`, so the
      two locks turn no check red and get no scan. The names stay: a lock the plugin did read would be red on
      filelock with no fix inside the cutoff. §V.1 queries OSV when the locks are written.
  - **The Hugging Face files** are checked against pinned sha256 values. `models.sh:31` today prints
    `model.safetensors`'s sha256 and checks nothing.
  - **Third-party inputs of the defence itself.** Harden-Runner is a third-party action, pinned by commit sha;
    gVisor's release is a third-party archive, pinned by a sha512 committed on main (F-h: committed only when the
    bucket's `.sha512` and the GitHub release's `SHA512SUMS` agree; the workflow never reads either at run time); the
    base image is pinned by digest. Every third-party input's expected hash is a value committed on main, in `convert/` or in
    the workflow file, and the workflow compares the downloaded bytes with that value. Each is trusted to the extent of that pin. Harden-Runner's block runs on a runner where a step has
    `sudo`; it constrains the download step, which runs no package code, and nothing after it depends on it.
  - **No sandbox defends the output weights.** gVisor and the egress block stop a compromised input from reaching
    the network or the runner; neither can tell a tampered model from a true one. The model itself is data, and the
    helper never runs Python. A structurally malformed flatbuffer is refused by the helper's verifying load
    (§III.B.2), which §V.1 runs on the merged file. That load checks the flatbuffer schema only; what the interpreter's
    build adds, and what reaches the kernels regardless, is the crafted-file residue below. What
    defends the weights is what this plan has: pinned inputs and the fidelity check. A.2's second conversion is a
    reproducibility report, not a defence: a compromised input tampers both conversions alike, and the release job
    does not compare them.
  - **S5 is not a tamper control.** S5 is a mean and a minimum cosine over 300 fixed reference texts against
    `ref_gte.npy` (computed before the incident). It catches a conversion that degrades the model broadly. A
    targeted weight change that keeps those 300 texts within the bar (a backdoor keyed to other inputs) passes it,
    and so does every other check here: the lock, the egress block and gVisor constrain what runs and what it
    reaches, A.2's two conversions compare one recipe on the same inputs with itself, and the release's sha256
    checks (A.3, `PINS.txt`) prove only that the file shipped is the file converted.
  - **Residue, stated:** nothing in this plan detects a targeted change to the weights made by a compromised input
    during conversion. What constrains it is the inputs' provenance, as far as it is established: every Python wheel
    is pinned by sha256; every one, pip 26.3 and torch's own included, was uploaded before 2026-11-16 by its index's
    own date, as `fence.py` checks; and every Hugging Face file is pinned by sha256 at
    revision `17e1f347…` (A.1). Whether that
    cutoff precedes the incident's start, and when that revision was published, are not established here.
  - **Residue, accepted (X1, gblock, 2026-12-17; narrowed by X4): a crafted file is a code-execution path.** A compromised input with
    code execution inside the conversion container can write a well-formed flatbuffer crafted against the pinned
    runtime's kernels. Such a file could corrupt memory in `feov-embed` and run code with the privileges of whoever
    runs it. gVisor and the egress block end at the container; the file leaves it.
    - **What the pinned LiteRT (`4352e261`) checks, and where:**

      | Check | Covers | Does not cover |
      |---|---|---|
      | The verifying load (`VerifyAndBuildFromBuffer`, `tflite/converter/core/model_builder_base.h:198`) | the flatbuffer's structure: tables and vectors inside the file | any value's meaning |
      | The helper's outside-data check (X4, B.2.1), after that load and before the interpreter is built | every buffer, operator and tensor in the file: a model that places a buffer's data, an operator's custom options or a tensor's data outside the flatbuffer is refused | data inside the flatbuffer |
      | The interpreter's build, constant buffers (`tflite/core/interpreter_builder.cc:745-775`, `tflite/core/subgraph.cc:1949-1967`) | a tensor's buffer index exists; each ordinary constant is at least as large as its declared type and shape | string, resource, variant and sparse tensors, which the size check skips |
      | The interpreter's build, quantization (`ParseQuantization`, `interpreter_builder.cc:407-607`) | per-tensor and per-axis parameters: as many scales as zero points, the axis in range, as many scales as that axis is long; multi-axis parameters: tensor indexes in range, or -1 for absent zero points, axes in range, a block size that is not negative | the values; the axis checks on a tensor with no declared shape; blockwise parameters, copied as written |
      | The interpreter's build, nodes (`ParseNodes`, `interpreter_builder.cc:334-404`; `subgraph.cc:916-940`, `:1116-1130`) | a builtin op code is registered; each node input and output names an existing tensor or is -1, the mark for an absent optional one; inputs and outputs do not overlap, for a builtin op that carries options. A custom op that is not registered, a bad index and an overlap pass the build and are refused when their subgraph is allocated | a subgraph the helper does not allocate: it allocates the primary one and each signature's, and never invokes another itself, but `Interpreter::AllocateTensors` applies the default delegate to every subgraph before any is allocated; the overlap check on builtins without options and on custom ops; -1 where the op needs a tensor; op options and a node's intermediate tensors, taken as written |
      | The interpreter's build, signatures (`ParseSignatureDefs`, `interpreter_builder.cc:677-709`) | each signature has a name | its subgraph and tensor indexes, copied as written; the helper checks them before it uses them (B.2.3) |
      | The helper's structural checks and F-a's plan check (B.2.3) | the signatures' subgraph and tensor indexes, names, declared types and declared shapes; which ops run outside XNNPACK | anything else in the graph. They run after the build, whose op initialisers have already seen the file, and the plan check after every kernel's prepare step |
      | The helper's check of the tensors it touches (B.2.3, B.2.4), after allocation and after each invoke | before the helper writes an input or reads an output, the tensor has data and at least the bytes the helper touches | what a kernel reads or writes |

      Past these, for the memory the kernels themselves read and write, each kernel's own checks are what stands
      between a crafted value and memory, and this plan does not audit them.
    - **What passing `tflite::Verify` as `extra_verifier` would add, and this plan forgoes.** It requires each numeric
      constant's size to equal its tensor's, which the merge breaks (B.2.1), so the whole call is unavailable as the
      model is built. With that check go its others (`tflite/core/tools/verifier.cc`): the
      schema version and required sections, tensor contents, shapes and bounds, each operator's required fields, and the
      graph's consistency. It checks no op options.
    - **The surface is the full builtin op set.** The helper keeps `BuiltinOpResolver`, which registers every builtin
      kernel and five custom ones, so a crafted file can name any of them, not only the ops the model uses. ONNX
      Runtime's build on main is cut to the model's ops (`ops.config`), so on this point the swap widens what a
      crafted model reaches.
    - **Who is exposed.**
      - **The model, after its release: every install.** `feov-embed` loads it at each report or source search, each
        fetch's prewarm and `setup`'s preflight, unsandboxed, as the user; so do every universe build and every
        developer machine that runs the real helper.
      - **The model, before its release:** the five probe legs, whose egress is open.
      - **The model, in CI after Part B:** every `native-run` leg and its servercore container, and the
        `feov-record` job's two legs, which run the module's tests with `NATIVE_HELPER_DIR` set (`hooks.yml:879-927`),
        tag runs included.
      - **The refused-model fixtures** (`refused-fixtures-a`, and `truncated.tflite` cut from one): the same
        `native-run` and `feov-record` legs, the servercore container, and any machine that runs `vecembed`'s tests with
        `NATIVE_HELPER_DIR` set (B.8). No install loads them; they ship in the plugin as inert test data.
      - `logs-a` is read by a person and parsed by nothing.
      - **What a crafted file could change from those CI jobs.** They hold a `contents: read` token and no secret. Their
        own steps write after the helper has run: `native-run` uploads `corpus-readings-<target>`, from which K9 commits
        goldens; the probe legs upload `probe-sha-<target>`, which the release job compares; and on main's scheduled or
        dispatched runs `feov-record` saves the Go build and module caches (`hooks.yml:993-995`), which later runs that
        are not pushes, pull requests' among them, restore. gblock accepted that save as it stands (X7, 2026-12-19): a
        tag's build restores no Go cache. That list is of the workflow's steps. Nothing is claimed about what code running in such a job could
        write beyond them, to the Actions cache or to the run's artifacts. That includes a tag's run, whose `release`
        job waits for `native-run` and `feov-record` and then downloads the helpers: it holds the model to its pin, and
        the helper executables to their names and a staticness check (`releaseassets/dist.go`), as it does today. Holding
        those executables to a sha256 applies to main as it is and is #2052, outside this plan.
      - #2007's persistent helper would keep a process that parsed the model alive between commands; its plan restates
        this residue for that shape.
    - **What an exploit needs:** a compromised pinned input and a memory-safety defect in the pinned LiteRT that a
      file can reach. Nothing here would detect it. R16 grades it.
    - **Why it costs more to change later:** a different resolver or fixture source after `-v1` is published costs a
      `-v2` conversion, a new pin and one more re-embed of every cached vector. gblock accepted the residue knowing
      that; the model release does not wait on it.
  - **Unverified on this repository's runners** (U15): `runsc` installing and running under Docker on
    `ubuntu-24.04`, `--network=none` holding under it, and Harden-Runner's block on the download step. A.0 probes
    all three before the real conversion runs. gVisor on GitHub Actions has a precedent in GitHub's agentic
    workflows (`github.github.com/gh-aw/reference/agent-runtimes/`).
  - **Rejected, with the reason:**
    - Harden-Runner alone, with the network open during conversion: a hook in an installed package runs with the
      allowlisted hosts reachable, and PyPI and Hugging Face accept uploads.
    - Anthropic's `srt` on the runner: a process sandbox on the same kernel, weaker isolation than gVisor's user-space
      kernel, and no stronger egress story than `--network=none`.
    - Cloud Run sandboxes: credentials and infrastructure outside this repository for a one-time job.
    - Docker `sbx`: not established on GitHub-hosted runners, and the `runsc` runtime gives the same boundary through
      Docker already there.
- **K3. The per-arch `ASSETS` grammar (L2), now that one file serves every arch. RULED (gblock, 2026-12-15):
  simplify it, in its own PR after Part B (with F-c), tracked in #2010.**
  - `ASSETS` lines become `<installed name>` alone, with the installed name equal to the release asset name. Every
    reader in B.4's list loses the per-arch field and its tests. Nothing else uses the per-arch form (`feov-ocr`'s
    `ASSETS` is empty).
    - Cost: `fetch-bin.sh` is generated into three plugins' `hooks/`, so the change reaches every plugin's hook
      script. It re-arms the release-fuzz path filter. It needs the live harness tests only if hookcore's
      Antigravity paths move, and they do not.
    - FEOV's own `fetch-bin.sh` ships in the same plugin version as its `ASSETS`, so the two always agree.
    - The other reader is cross-plugin: `sc-doctor` (prosthetic-conscience) reads FEOV's installed `ASSETS`. Version
      skew either way is #2010's residue:
      - **Old `sc-doctor`, new FEOV.** An installed older `sc-doctor` takes the line's `<GOARCH>=` field as the export
        (`doctor/main.go:142-150`). An arch-less line gives it an empty export, so it cannot name or fetch the model
        for `--fix`.
      - **New `sc-doctor`, an installed FEOV on ONNX Runtime** (1.75.0 to 1.77.0, or one tagged before Part B). The new reader
        takes `gte-small.int8.ort` as the release asset name. Those releases publish only `gte-small.int8.amd64.ort`
        and `gte-small.int8.arm.ort`, so `--fix` cannot fetch their model until FEOV is updated. The new reader
        refuses a line with extra fields, naming it, and never guesses.
    - #2010 rewrites `native/feov-embed/ASSETS`, so it moves `feov-embed`'s digest once more: every cached vector is
      re-embedded a third time (after Part A and Part B), and `native-build` and `native-run` re-run.
    - So #2010 ships with a prosthetic-conscience release alongside the FEOV release that carries it. Releases are
      gblock's call.
  - Part B writes the per-arch line `gte-small.int8.tflite amd64=gte-small.int8.tflite arm64=gte-small.int8.tflite`
    (B.4): every reader parses it, so the engine concept is complete in that state, and #2010 finishes K3's.
  - Rejected: keep the per-arch grammar for good (a per-arch mechanism with no per-arch user stays in ten readers).
- **K4. S5's bar. RULED (gblock, 2026-12-15): raise it to mean ≥ 0.999, min ≥ 0.995.** Measured on LiteRT: 0.99958
  mean on every target, worst min 0.9964 on windows-arm64. S5 was written as "the measured values" of the ONNX
  exports (0.984 / 0.966, `vecembed/realhelper_test.go:29-30`).
  - What the raise changes in the tree (B.8): the constants at `vecembed/realhelper_test.go:29-30` become 0.999 and
    0.995; the bars' source comment at `:27`, "The S5 and S6 bars (plans/vector-search.md §I.4, G2 and G3)", names
    this plan's K4 as S5's source (and K5 as S6's); `TestEmbedFidelityMeetsS5`'s doc comment at `:67-68`, which states "mean cosine
    at least 0.984, min at least 0.966", states 0.999 and 0.995; and `vecembed/testdata/README.md:14`,
    which states the old bar as the one measured against these files, gains the new bar and this plan. The S5 log
    line (`:91`) and its two errors (`:93`, `:96`) print the bars with `%.3f`, which renders 0.999 and 0.995
    exactly, so they are unchanged.
    `plans/native-helpers.md:78` states S5's old values as that plan's criterion; its status line (B.8) names this
    plan's K4 as superseding them.
  - The margin: the worst measured min is 0.9964 against 0.995, and the mean 0.99958 against 0.999. A run under
    either bar is a finding, not a flake: S5 is deterministic on one target's helper and model.
  - Kept at 0.984 / 0.966 (the option not taken), it would have passed a LiteRT build whose mean error (1 − mean)
    grew about 38× (0.00042 to 0.016), and whose worst error (1 − min) grew about 9× (0.0036 to 0.034).
- **K5. S6 on x64 without AVX-512. RULED (gblock, 2026-12-15): a bar per CPU class.**
  - **The facts:**
    - The static build, the form that ships, did **4.83** chunks/s on an EPYC 7763 (windows-amd64, run 47494023929).
      That is under 5.0; ONNX Runtime's helper did 7.1 there.
    - The 5.4–5.6 in `embed-bench2/RESULT.md` on AVX2-only x64 is the PyPI wheel's (ai-edge-litert 2.3.0), not the
      static build's.
    - GitHub's x64 pool serves EPYC 7763 parts. The static one-file model on linux-amd64 with AVX2 only is
      unmeasured (U8).
    - `TestEmbedSpeedMeetsS6` returns to `NATIVE_RUN_MUST_PASS` (B.7).
  - **The ruling.** S6 stays 5.0 chunks/s on arm64 and on amd64 where `cpu.X86.HasAVX512F` holds (already read by
    `cpuDesc`, `vecembed/cpu_test.go:75`). Where it does not hold, the bar is about 0.9× §V.4's measurement of the
    static one-file model on a linux-amd64 AVX2-only draw, rounded down to one decimal. That number does not exist
    yet: §V.4 measures it, and Part B commits it with the run id that measured it. The regression is then a
    documented bar, and a release does not turn on which CPU the runner drew.
    - If §V.4 draws no AVX2-only part in its five runs, there is no figure to set the bar from; Part B does not
      leave draft, and gblock gets the drawn CPUs and windows-amd64's static 4.83.
    - **Set (gblock, 2026-12-23): 4.3.** §V.4 drew no AVX2-only linux-amd64 part in six runs (EPYC 9V74, Xeon
      6975P-C); the final head's run 51297378691 then drew an AVX2-only EPYC 7763, at 5.63, above the bar, so under
      the re-measure rule the bar stays (0.9 × 5.63 would be 5.0; moving it is gblock's ruling). The bar is 0.9 × 4.83, the static helper's rate on an AVX2-only EPYC 7763 (windows-amd64, run
      47494023929), rounded down to one decimal (`s6AVX2ChunksPerS`, `vecembed/realhelper_test.go`). The Part B
      helper on an AVX2-only EPYC 7B13 (linux-amd64, a development machine) measured 5.52–5.56 in three quiet runs;
      the bar's comment names all three.
    - Residue: `HasAVX512F` stands in for what XNNPACK's int8 kernels dispatch on (VNNI and similar). Every AVX-512
      CPU measured also had VNNI; an AVX512F part without VNNI would be held to 5.0 unmeasured. The S6 log line names
      the CPU, so such a red is diagnosable.
    - What it changes in the tree (B.8): `vecembed/realhelper_test.go`'s single `s6ChunksPerS = 5.0` (`:31`) becomes
      a function of the CPU class, keyed on `cpu.X86.HasAVX512F` on amd64 and 5.0 on arm64; its uses, the log line
      (`:124-125`, which then prints the class beside the bar) and the comparison (`:129-130`), read it; and
      `TestEmbedSpeedMeetsS6`'s doc comment (`:100-103`) states both bars and this plan. That is a logic change to a
      must-pass test, not a constant edit.
    - **The AVX2-only bar rests on one measurement.** `TestEmbedSpeedMeetsS6` embeds the 100 chunks once and divides
      (`vecembed/realhelper_test.go:111-123`), so the figure the bar comes from is one pass on one drawn machine. The
      only static AVX2-only figure that exists, 4.83, is one job as well (rounds 4.82, 4.83, 4.83 on one EPYC 7763,
      windows-amd64): it shows the spread within a machine, not between machines. A 10% margin is a guess at the
      second, so a slower machine of the same class can go red with nothing changed.
    - **Part B re-measures it on the runs it makes anyway.** After the bar is committed, native-run runs again (for
      it and for K9's goldens), and §V.4 reads the rate from every linux-amd64 leg of the PR that drew an AVX2-only
      part. A later figure under the bar resets the bar to 0.9× the lowest of them, with every run id named. The
      comment beside the bar states how many measurements it rests on and their run ids; if no second AVX2-only part
      is drawn, it says one. Once Part B merges, the bar moves only by gblock's ruling: a red is then a finding, read
      against the logged figures.
  - Not taken: 5.0 on every draw, under which a must-pass red on linux-amd64 is expected whenever an AVX2-only CPU
    is drawn; and a faster engine path on AVX2 (more threads, another quantization), a design change needing new
    measurement.
- **K6. Upstream availability of the 16 sources. RULED (gblock, 2026-12-15): accept now, mirror later, tracked in
  #2009.**
  - The 16 sources are the 12 commit-pinned repositories and up to 4 configure-time downloads (§II.1); FP16 is in
    both lists (a commit pin and an archive download), so they are 16 fetches of 15 distinct upstreams. Two of the
    downloads are already served by Google's `storage.googleapis.com/mirror.tensorflow.org` (OouraFFT,
    ARM_NEON_2_x86_SSE). pthreadpool and FP16 come from GitHub archive URLs.
  - Every source is fetched by commit or checked by hash, so a mirror cannot substitute content. The risk is
    availability only. #2009 names the 16 sources and the trigger (any one of them unreachable from `native-build`).
  - Rejected: mirror now (a one-time release of a `git archive` tarball per pinned commit and a copy of each
    download), one more release to maintain before any source has vanished.
- **K7. Where the conversion recipe lives. RULED (gblock, 2026-12-15): on main, under `native/feov-embed/convert/`,
  with an exemption to AGENTS.md's "Committed tooling is Go" rule scoped to the model-conversion recipe alone.**
  - The converter is Python; litert-torch has no other front end. The recipe's files on main (§III.A.1):
    `models.sh`, `shrink.py`, `idsio.py`, `fence.py`, `fixtures.py`, `requirements.lock`,
    `requirements-torch.lock`, `hf.sha256`, `gvisor.sha512`, the probe legs' `probe.cpp`, `probe-build.sh`,
    `SOURCES.txt` and `tally.py`, and `test_recipe.py` (X6); and the workflow
    `.github/workflows/model-gte-small-litert.yml`.
  - The AGENTS.md edit lands in the same PR as the recipe (Part A). It is a repository-instruction change, stated in
    present tense: the Python files of `plugins/frank-exchange-of-views/native/feov-embed/convert/` are the one
    exemption, because litert-torch has no other front end, and they run only in that recipe's workflow and the
    plan's verification of it.
  - **What the location costs, stated.** `nativesrc.Inputs` walks `native/<helper>/**` (`nativesrc.go:65-67`), so the
    recipe is in `feov-embed`'s source digest:
    - Part A's merge moves `feov-embed`'s digest while it is still on ONNX Runtime: `digest_gen.go` is regenerated
      in Part A, and every cached `.vec` and `report_vecs.bin` is re-embedded once then (§II.4's mechanism), and
      once more at Part B.
    - Every later edit to a recipe file, a comment included, re-keys every cached vector, and re-arms
      `native-build` and `native-run` (`native/` is in `releaseassets.DeriveNativeSet`'s trees, `native.go:74-87`).
    - An untracked file there moves the digest (`nativesrc.go:69-72`), so no step writes inside it: every Python
      call runs with `-I -B` (no `__pycache__`), and the recipe's work and output directories are outside
      `native/`.
    - The plugin's install carries `native/` (`scripts/installshape/stage_test.go:3`), so the recipe ships to every
      install as inert source, as `native/`'s C++ and `tools/`' Go do; nothing at install or run time executes it.
  - Rejected: the recipe off main on a frozen branch and tag (reviewable at the tag, never in the digest, but
    outside main's review and CI); and re-conversion in every FEOV release (needs byte-identical conversions,
    unmeasured, and puts the Python inputs in the release job, which K2's quarantine forbids).
- **K8. The old model release `model-gte-small-v1`. RULED (gblock, 2026-12-15): delete it once the first LiteRT FEOV
  release ships, tracked in #2011.**
  - Until Part B merges, main's build reads both exports from it (`native/feov-embed/PINS.txt:13-14`); after, nothing
    does. Every published FEOV release on ONNX Runtime carries its own copies of both exports as release assets
    (1.75.0, 1.76.0 and 1.77.0 all do, read 2026-12-19), so no published release depends on it. A stale model release next to the new one
    invites a wrong pin. Before the deletion, `gh release view <tag> --json assets` on every published FEOV release
    that runs ONNX Runtime must list both exports; a release that lacks one stops it. The deletion is irreversible and
    outward-facing; it waits on a later event, so #2011 holds it.
  - What it breaks: `feov-embed`'s native build on every commit before Part B (a bisect, a rebuild of an old tag, a
    universe build of an old checkout) fails its download. Recoverable: the exports are sha-identical to the copies
    in the FEOV releases, so the release can be re-created from them.
  - Rejected: leave it, as the provenance record of what the ONNX Runtime releases shipped.
- **F-a. The grain of the startup refusal (E5). RULED (gblock, 2026-12-15): property-level.**
  - Every heavy op (`FULLY_CONNECTED`, `BATCH_MATMUL`, the quantize and dequantize ops) sits inside the XNNPACK
    delegate's node, and no builtin node outside it is one of those. That is checked per signature and refused with
    the op's name. It catches the failure that matters: a builtin fallback for the matmuls.
  - Unmeasured: no saved bench log names the ops of the 6 builtin nodes ("1 XNNPACK + 6 builtin of 672 nodes" only).
    A.2's probe legs log them per signature and hard-fail on the check (F-e). If one of the 6 is a heavy op, the
    check refuses the real model on every leg, Part A stops, and the op list goes to gblock.
    Which ops they are is not known; a `DEQUANTIZE` feeding an embedding lookup is one possibility, not evidence.
  - Residue: a light op left outside the delegate passes, which costs a little speed and is visible in S6.
  - Rejected: the exact measured plan (1 XNNPACK node and 6 builtin nodes), which hard-refuses vector search on any
    user CPU where XNNPACK partitions differently, one CI may never draw.
- **F-b. Allocation of the 8 signatures. RULED (gblock, 2026-12-15): eager, all 8; lazy only if §V.3 fails.**
  - Eager is the measured shape: 185.0 ms to load and allocate all 8 (`feov-call-cost/RESULT.md`, LiteRT probe arm),
    peak RSS 257–303 MB per helper process. Under the per-call shape every command pays both, and the 507 ms
    projection of §I.2 assumes them.
  - `vecembed.Default()` spawns a helper per fetch prewarm (`fetchcache.go:867`, `pageread.go:536`,
    `readscanned.go:234`) and per search, so concurrent `feov-record` processes hold several at once (R12).
  - §V.3 fails when the cold query exceeds 1.5 s on an S6 target. §V.3 also measures RSS with 16 helpers at once and
    reports the total to gblock; no RSS bar is set here. On a failure, Part B does not leave draft, and lazy
    per-signature delegation (one interpreter per signature, or `ModifyGraphWithDelegate` per subgraph) returns to
    gblock as a design change with the numbers.
  - Rejected: lazy from the start (less memory and a faster cold start, but an unmeasured path, and an XNNPACK
    weight pack on the first use of each length inside a request's deadline).
- **F-c. Where K3's grammar change lands. RULED (gblock, 2026-12-15): its own PR, after Part B (#2010).**
  - Part B keeps the per-arch grammar, with both arches naming one file. K3's simplification is a second concept the
    swap makes possible, and the cross-plugin one: it regenerates `fetch-bin.sh` in three plugins and ships with a
    prosthetic-conscience release. Kept apart, Part B's review and any bisect of a native red stay inside FEOV, and
    the FEOV release that first ships LiteRT does not wait on a prosthetic-conscience release.
  - #2010 lists B.4's readers, `nativedigest -verify` (#2015) among them, and F-f's prune.
  - Rejected: both in Part B (one review, but Part B grows by ten readers and their tests and its FEOV release waits
    on a prosthetic-conscience release).
- **K9. Where `feov-embed`'s build lives. RULED (gblock, 2026-12-15): its own `native/feov-embed/build.sh`, sourced
  only inside `native/build.sh`'s `feov-embed` branch; `feov-ocr`'s build reads nothing under `native/feov-embed/`.**
  The recipe's probe build (Part A) reaches it through that same branch, with a probe flag (B.1), never by sourcing
  it directly.
  - Every helper's digest covers `native/build.sh` and `native/PINS.txt` (`nativesrc/nativesrc.go:65-67`), and
    `tessocr.Identity()` carries `feov-ocr@<digest[:12]>` (`internal/tessocr/tessocr.go:68-75`). So any edit to
    `build.sh` moves `feov-ocr`'s identity, line 1 of all 65 corpus goldens (13 pages × 5 targets), and every cached
    OCR reading (`scripts/check/gates.go:336-337` says the same). Part B edits `build.sh` once, to delete ONNX Runtime
    and dispatch to the new script; the OCR goldens move once, in Part B. A later change to the LiteRT build recipe
    then leaves OCR untouched, and a pin bump in `native/feov-embed/PINS.txt` touches only `feov-embed`.
  - `nativesrc.Inputs` is unchanged: the new file is under `native/feov-embed/**`.
  - Part B's goldens refresh in two passes. `TestCorpusGoldens` is in `NATIVE_RUN_MUST_PASS` (`hooks.yml:403`),
    and the `ocr-corpus` job (`hooks.yml:619-658`, linux-amd64) runs the same goldens:
    1. The PR's first `native-run` and `ocr-corpus` are red on the goldens, by design.
    2. Commit line 1 of each golden from that run's `corpus-readings-<target>` artifacts (`hooks.yml:492-496`), after
       checking that each differs from main on line 1 only.
    3. Re-run: green.
  - Rejected: edit `native/build.sh` in place (less structure, but every future `feov-embed` build-recipe change
    re-keys OCR).
- **K10. The value case. RULED (gblock, 2026-12-15): the LiteRT swap**, as ruled on 2026-12-10 ("Continue it",
  ruling 4). It removes Microsoft as the author of the engine, not only as its host, and raises fidelity from main's
  S5 floor to 0.9996. It costs K5's AVX2 speed, the ≈ 82 ms warm search (ruling 1), 16 new upstream sources (K6) and
  a conversion on a PyPI toolchain (K2).
  - Rejected: host ONNX Runtime 1.31.1's tarball and its six `deps.txt` archives on this repository (no fetch from
    Microsoft and today's speed, but the engine stays Microsoft's, and fidelity stays at main's S5 line).
- **K11. The approval gate on Part A's release job. RULED (gblock, 2026-12-15): a protected GitHub `environment`,
  `model-release`, whose required reviewer is gblock, on the `release` job only; gblock creates it before the release
  job is pushed.**
  - The job waits in the run until he approves it there; no session, agent bot included, can approve for him. It
    works under the `workflow_dispatch` trigger the release run uses (A.3). GitHub creates a named environment that
    does not exist with no protection rules, and the agent account cannot add a reviewer rule, so the order is
    load-bearing: gblock (an admin) creates `model-release` with himself as required reviewer, §V.1 reads its
    `protection_rules`, and only then is the commit adding the `release` job pushed to Part A's PR.
  - Residue, stated: the environment records his approval; it does not enforce it against a session with write
    access, which could push a workflow without the `environment:` line or run `gh release create` directly.
  - Rejected: a `workflow_dispatch` input set on his word (a convention, not a gate); no release job, with the
    release created by hand.
- **F-d. Three pieces that stand without the swap. RULED (gblock, 2026-12-15): one small PR before Part B, Part 0.**
  The three are the preflight's refusal reason (`setup`'s display of B.2.3's refusal, useful on ONNX Runtime today: any helper
  refusal is printed), `native-build`'s `timeout-minutes: 75`, and K1's pause deletion. Each stands on today's
  helper, and Part B's diff then holds only the engine concept. The preflight test drives the fake helper, so it
  needs no LiteRT; the 75 minutes are set from LiteRT's measured legs and ONNX Runtime's 21–40 min, so they suit
  both engines.
  - Rejected: keep them in Part B (one PR for every change the swap motivated, three small pieces larger).
- **F-e. What the probe legs do with K4's bar, F-a's check and the verifying load. RULED (gblock, 2026-12-15): hard
  fails, and the `release` job `needs:` the legs.**
  - The release run converts again (A.3), and R6 rates differing conversions High, so that run's file is new bytes;
    its probe legs are the only measurement standing behind the release before it exists. Part B's
    `TestEmbedFidelityMeetsS5` in `native-run` re-checks it only after the release is published, and a release tag
    is never re-tagged.
  - Each probe leg exits non-zero when its fidelity is under K4's bar, when any signature fails F-a's check, when
    `VerifyAndBuildFromBuffer` refuses the file, or when the probe's copy of any other startup refusal of B.2 fires. The `release` job `needs:` all five legs (A.3), so a failed leg
    blocks it without anyone reading a log. gblock's approval under K11 follows, on a run whose legs passed.
  - Rejected: report only, with gblock reading five logs before approving (the bar applied by a reader, not the job).
- **F-f. The orphaned `gte-small.int8.ort` after an in-place update. RULED (gblock, 2026-12-15): Part B states the
  residue; #2010 prunes.**
  - `fetch-bin.sh` installs each file an `ASSETS` line names into `libexec/` and never removes a file no line names
    (`scripts/fetchbingen/fetch-bin.sh:316-333` on `e092bb4b0`). Claude Code installs each plugin version into its
    own cache directory, so it leaves nothing behind. An in-place plugin directory (Antigravity's
    `~/.gemini/config/plugins/<plugin>/`) keeps the old model, about 33.8 MB, which nothing reads after Part B.
  - Where it sits today: FEOV 1.75.0 ships binaries in `bin/` (its cache holds `bin/gte-small.int8.ort`), and
    `sc-doctor -fix` removes a stray `bin/` that nothing reads (`doctor/straybin.go`, released in
    prosthetic-conscience 0.56.0; `plans/plugin-bin-folder.md` R6), so a 1.75.0 `.ort` goes with its `bin/`. The
    orphan is `libexec/gte-small.int8.ort`, left by a FEOV release that ships `libexec/` (#2000) on ONNX Runtime:
    1.76.0 and 1.77.0 are two, so the case is real for an in-place install that takes it.
  - #2010 already regenerates `fetch-bin.sh` into the three plugins and ships with a prosthetic-conscience release;
    it prunes `libexec/` files that no `ASSETS` line and no helper or binary names, with a test. Until then the
    residue is at most one 33.8 MB file per in-place install that took such a release (B.8 states it).
  - Rejected: prune in Part B (edits `fetch-bin.sh` and its three copies, which F-c keeps out of Part B); accept for
    good (the file stays until the plugin directory is reinstalled).
- **F-g. Egress allowlist scope. RULED (gblock, 2026-12-15): the download and the conversion are separate jobs with
  separate Harden-Runner allowlists.**
  - Harden-Runner's policy is per job, and the conversion's non-Python steps (gVisor's install, the image pull,
    GitHub's artifact hosts) need hosts K2's ruled list does not name; gVisor's bucket is `storage.googleapis.com`,
    which reaches every Google Cloud Storage bucket.
  - The download job's allowlist is the ruled four, the Hugging Face CDN and GitHub's checkout and artifact hosts; it
    hands the wheels and files to the convert jobs as the `inputs` artifact. The convert jobs' allowlist is gVisor's
    bucket, the image registry and GitHub's checkout and artifact hosts, with no Python index or Hugging Face host.
    While the downloaded inputs sit on a runner outside the container, its egress reaches no package index, and no
    step on it runs Python outside the container. A.1 builds this.
  - Rejected: one job-wide allowlist holding all of them (the package indexes reachable during the conversion).
- **F-h. Where the committed `gvisor.sha512` comes from. RULED (gblock, 2026-12-15): two origins that agree.**
  - The bucket serves the archive and its `.sha512` from one directory, so a value copied from there alone is trust
    on first use. gVisor's GitHub release for the same point release publishes `SHA512SUMS` (observed 2026-12-15 for
    `release-20261207.4`: its line for `gvisor-x86_64.tar.zstd` equals the bucket's
    `releases/release/20261207.4/x86_64/gvisor.tar.zstd.sha512`).
  - When the pin is written, the two values are compared, and `gvisor.sha512` is committed only when they agree. §V.1
    re-reads both for the pinned point release and compares them with the committed value. If they ever disagree, the
    pin is not written and the finding goes to gblock.
  - Rejected: trust on first use from the bucket alone.
- **X1. The crafted-file path (K2). RULED (gblock, 2026-12-17): accept the residue.** The helper keeps LiteRT's full
  builtin op resolver; K2 states the checks, their limits and who is exposed, and R16 grades it. The model release
  does not wait on it. X4 narrows it; the rest stands.
  - Rejected: a resolver that registers only the model's measured op set, with the refused fixtures built outside the
    container from the released model. It was the agent's recommendation; it narrows which kernels a crafted file
    reaches and reworks B.2.1 and the knob test.
- **X2. Re-arming the probe build (B.1). RULED (gblock, 2026-12-17): accept the residue.** An edit to
  `native/build.sh`, either `PINS.txt` or `native/feov-embed/build.sh` that breaks only the probe's link surfaces at
  the next conversion, whose probe legs fail; `native-build` covers the shared toolchain and the LiteRT library.
  - Rejected: those four files in the model workflow's `paths:`, so each such PR runs a download and two conversions.
- **X3. The dates of torch's dependencies (K2's fence). RULED (gblock, 2026-12-17): cross-check them on PyPI.**
  `fence.py` looks each of the nine up by sha256 and holds it to the cutoff; one PyPI does not serve, or a failed
  lookup, refuses (K2). Torch's own wheel is X5's.
  - Rejected: held by hash alone.
- **X4. Model data stored outside the flatbuffer. RULED (gblock, 2026-12-19): the helper refuses it, before the
  interpreter is built (B.2.1).**
  - The pinned model has no need of that form, and refusing it narrows X1.
  - The LiteRT schema has three places for it: a buffer's data (`Buffer.offset`), an operator's custom options
    (`Operator.large_custom_options_offset`) and a tensor's reference to an external file (`Tensor.external_buffer`).
    A file that sets any of them is refused. Each has its own fixture (B.8).
  - The released file is checked before the helper's refusal exists: the probe makes the same refusal on every leg
    (A.1, A.2), so a file of that form fails the legs and is never released. The bench's eight-signature file before
    the merge (50,892,744 B, run 47549003013) sets none of the three in its 308 buffers, 5,368 operators and 7,096
    tensors (read 2026-12-19). The merged form is not kept anywhere and is unread (U9).
  - Rejected: leave that form inside X1's residue.
- **X5. Torch's date (K2's fence). RULED (gblock, 2026-12-19): check it on the PyTorch index.** `fence.py` reads the
  index's `data-upload-time` for the locked wheel and holds it to the cutoff; a missing date or a failed lookup
  refuses (K2). With it, no locked file is without a date check.
  - Rejected: torch's wheel held by its hash alone.
- **X6. The recipe's refusals. RULED (gblock, 2026-12-19): a committed test drives every `fence.py` and `tally.py`
  refusal and runs in the model workflow whenever the recipe changes** (`convert/test_recipe.py`, A.1). It is the
  recipe's own file, inside K7's Python exemption.
  - Rejected: the refusals driven by hand from a list in §V.1.
- **X7. `feov-record`'s cache save (K2). RULED (gblock, 2026-12-19): accept it as it stands.** On main's scheduled and
  dispatched runs the job runs the model and the fixtures and then saves the Go caches that pull-request runs restore.
  A tag's build restores none. K2 and R16 state it.
  - Rejected: save the cache before the helper runs, or run the helper tests in a job that saves nothing.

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
  - **Found in Part B's first local build (2026-12-22):** the rule above matched only `gitclone-*.cmake`, and CMake 4.4
    names its clone scripts `<name>-gitclone.cmake`, so two clones went unseen in the bench and in Part A's probe
    builds: FXdiv, which pthreadpool's CMake clones from its default branch with no commit, and protobuf, which
    tflite's `profiling/proto` fetches at commit `90b73ac3…`. Part B's `check_fetches` matches both names and
    refuses any fetch at all, and feeds every one: FP16 from the `fp16_headers` commit, FXdiv and protobuf as two more
    `git` records (14 in all), and pthreadpool, OouraFFT, ARM_NEON_2_x86_SSE and (on arm64, found by the first linux-arm64 build) KleidiAI as `<sha256> <file> <url>` records at
    the sha256 their own CMake declarations check.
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
  The bench pinned the packages by version and by `--uploaded-prior-to 2026-11-16T00:00:00Z` (`models.sh:14`, `:22`,
  `:34-35`), on torch 2.14.1 from the PyTorch CPU index, which `models.sh:21` installs with its dependencies and no
  date fence. The recipe pins every file by sha256 and applies the same cutoff to every one of them with
  `fence.py` (K2).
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

### 5. Delivery at install, and plan #1994

- `fetch-bin.sh` installs each helper named by `native/*/ASSETS` and each file its `ASSETS` lists, verifies every one
  against the release's `SHA256SUMS` before installing any, and installs all or none
  (`scripts/fetchbingen/fetch-bin.sh:215-336`). `sc-doctor -fix` does the same job (`plans/plugin-bin-folder.md:70`,
  on main since `0837cd89f`). Nothing is downloaded when a search first needs the helper.
- `feov-embed` is static: LiteRT is linked into the executable, so the executable and the model are its two assets, as
  today.
- **#1994** (`plans/plugin-bin-folder.md`, merged as a plan in `0837cd89f`, option B ruled) moves every shipped binary
  from `bin/` to `libexec/` and runs each by path; its L1 merged as #1999 and its L2 (`bin/` to `libexec/`) as #2000,
  after this plan's base; the lines this plan cites in `fetch-bin.sh`, `doctor/main.go`, `native_fix_test.go`,
  `install-helpers/action.yml`, `hooks.yml` and `universe.sh` moved (at `878ccf883`, `universe.sh`'s
  native-helper block is `:564-635` and its tool check `:612`), and Part B and #2010 re-read them on their own base. Its census
  lists the native helpers among FEOV's carriers (its K8 row, `plugin-bin-folder.md:288`) and does not move their
  lookup: `Locate` looks beside the running executable (`client.go:181-210`), and the helper looks for its model
  beside itself (`main.cpp:166-167`), so both follow `feov-record` into `libexec/` without an edit. This plan adds no
  `bin/` literal. Part B and #1994's implementation are independent. K3's grammar PR edits `fetch-bin.sh` and
  `sc-doctor`, which #1994 also edits; whichever merges second rebases and regenerates the three copies.

## III. Proposed Changes (the spec)

Three parts, in this order, then #2010:
- **Part 0** (F-d) is one small PR of three pieces that stand on today's ONNX Runtime helper.
- **Part A** (K7) is one PR that puts the conversion recipe and its workflow on main, followed by one dispatched run of
  that workflow on main that publishes the model release. Part 0 and Part A do not depend on each other.
- **Part B** is one PR, because the helper, its build, its pins and its tests change engine together: a main with the
  helper on one engine and its build, pins or must-pass tests on the other builds nothing that passes. Its base is a
  main that holds #2012, Part 0 and Part A's PR, and it pins Part A's release.
- **#2010** (K3, F-c, F-f), after Part B: `ASSETS` takes one installed name, and `fetch-bin.sh` prunes what no line
  names. It is K3's concept, tracked there; its reader list is B.4's.

### Part 0: what stands without the swap (one PR, before Part B; F-d)

```
plugins/frank-exchange-of-views/tools/
  internal/setup/run.go                             [MODIFY] the preflight prints the refusal reason (0.1)
  internal/setup/helper_preflight_test.go           [MODIFY] the preflight reason test (0.1)
  internal/nativehelper/testdata/fakehelper/main.go [MODIFY] mode "refuse-at-start" (0.1)
  internal/nativehelper/require.go                  [MODIFY] EnvPaused, its doc bullet and its skip go (0.3)
  internal/nativehelper/client_test.go              [MODIFY] the two paused cases go (0.3)
scripts/releaseassets/releaseassets.go              [MODIFY] EnvPaused and Unpaused go (0.3)
scripts/releaseassets/main.go                       [MODIFY] the pausedList parameter and its print go (0.3)
scripts/releaseassets/paused_test.go                [DELETE] (0.3)
scripts/releaseassets/scope_test.go                 [MODIFY] the extra argument goes (0.3)
.github/workflows/hooks.yml                         [MODIFY] the pause block goes (0.3); native-build's timeout (0.2)
```

1. **`setup`'s preflight prints the helper's refusal reason** (mitigates R13, R7a). Today it does not. `helperPreflightDetail`
   (`internal/setup/run.go:457-483`) formats an `ErrCrashed` from `Helper`, `Path`, `Exit` and `Op`, then appends
   `Detail`. It drops `Stderr`, so the line reads `helper-crashed, feov-embed at <path>: exit status 1 during
   handshake`, and the reason is lost. On ONNX Runtime today any helper that dies before its handshake loses its
   reason the same way; under Part B it is E5's refusal.
   - [MODIFY] For an error on the handshake op, append the stderr tail's last non-empty line to that line.
   - [MODIFY] The fake helper (`nativehelper/testdata/fakehelper/main.go`) gains the mode `"refuse-at-start"`: write
     one reason line to the stderr pipe and exit 1 before reading the handshake. Its mode table (`:12-37`) names it.
     None of its modes does this today: `"crash-before-capture"` dies on `selftest-sleep`, after a good handshake.
   - [NEW] Test in `internal/setup/helper_preflight_test.go`, beside `TestSetupNamesAMismatchedHelper`: the fake helper
     in `"refuse-at-start"`; the preflight line must contain its reason line. The test fails on main's
     `helperPreflightDetail`.
2. **`native-build` gets `timeout-minutes: 75`** (mitigates R9; `hooks.yml:310-385`
   sets none, so the default is 360 min). 75 is about 2.8× the slowest LiteRT leg measured (26 min 57 s, B.1) and above ONNX Runtime's 21–40 min
   on Windows (`plans/native-helpers.md` Part 0), so it suits both engines, and a wedged build cannot spend six hours.
3. **The pause mechanism goes (K1).** #2012 emptied `NATIVE_HELPERS_PAUSED` and left #1903's code in place. Every
   line #1903 added goes (`gh pr diff 1903`, 7 files; lines against `0837cd89f` except `hooks.yml`, read at
   `878ccf883`):

   | File | What goes |
   |---|---|
   | `hooks.yml:36-41` | the env block and its comment |
   | `nativehelper/require.go` | `:9-11` `EnvPaused`, `:22-31` its doc bullet, `:44-49` the skip case |
   | `nativehelper/client_test.go:547` (the `paused` field), `:556-557`, `:563`, `:570-572` | the two paused cases and their env filtering |
   | `releaseassets/releaseassets.go:143-166` | `EnvPaused`, `Unpaused` |
   | `releaseassets/main.go:76`, `:104-121` | the `pausedList` parameter and its print |
   | `releaseassets/paused_test.go` | the whole file |
   | `releaseassets/scope_test.go:87`, `:112`, `:117` | the extra argument |

   No document names the mechanism outside `plans/` (`git grep -n -E 'NATIVE_HELPERS_PAUSED|EnvPaused|Unpaused|pausedList'
   -- docs README.md AGENTS.md 'plugins/*/README.md'` finds nothing at `878ccf883`); the plans that do are records.
   The release's `dist` check refusing a tag without every helper predates #1903 and stays.

Part 0 changes `hooks.yml` and FEOV's `tools/`, so it re-arms the release fuzz and CI's `actionlint` (§V.11).

### Part A: the model, published once (K2, K7, K11)

Part A's PR adds the recipe under `plugins/frank-exchange-of-views/native/feov-embed/convert/` (written `convert/`
below), its workflow, and AGENTS.md's exemption. The order is A.0, then A.1 and A.2 (the PR's workflow without its
`release` job), then the `release` job's commit (after gblock creates `model-release`), the PR's merge, and A.3 (one
dispatched run on main).

```
plugins/frank-exchange-of-views/native/feov-embed/convert/
  models.sh            [NEW] bench `bench/embedstatic/models.sh`, its `sigs` path only
  shrink.py            [NEW] bench `shrink.py`, `sigs` and `merge`; named signature inputs (A.1)
  idsio.py             [NEW] bench `bench/embed/py/idsio.py`
  fence.py             [NEW] the date fence (K2, X3, X5)
  test_recipe.py       [NEW] drives every fence.py and tally.py refusal, standard library and the runner's C++ compiler only (X6)
  fixtures.py          [NEW] B.8's refused-model fixtures, built with the conversion's own tooling
  requirements.lock    [NEW] the PyPI inputs by sha256, pip 26.3 among them; every entry dated on PyPI (K2)
  requirements-torch.lock [NEW] exactly the ten inputs from the PyTorch CPU index, by sha256; torch dated there, the nine on PyPI (K2)
  hf.sha256            [NEW] the nine Hugging Face files at revision `17e1f347…`
  gvisor.sha512        [NEW] the pinned gVisor point release's archive (F-h)
  probe.cpp            [NEW] bench `probe.cpp`, four edits: verifying load, the helper's startup refusals, inputs by name, a result record (A.1)
  probe-build.sh       [NEW] bench `build.sh`'s `litert` path, building `probe.cpp`, reading SOURCES.txt
  SOURCES.txt          [NEW] the 12 source commits as `git <commit> <name> <url>` records (B.3's record kind)
  tally.py             [NEW] bench `tally.py` cut to fidelity over the result record, no regex; writes the probe's ids
.github/workflows/model-gte-small-litert.yml  [NEW] recipe-test, download, convert-a/-b, the five probe legs, release (A.1, A.3)
AGENTS.md                                     [MODIFY] the recipe's exemption from "Committed tooling is Go" (K7)
plugins/frank-exchange-of-views/tools/internal/nativehelper/digest_gen.go  [REGENERATE] feov-embed's digest (K7)
scripts/check/gates.go                        [MODIFY] the workflow comment (`:58-73`) names the model workflow (A.1)
```

- **AGENTS.md** (`:35`, "Committed tooling is Go: …") gains, in present tense: "The model-conversion recipe in
  `plugins/frank-exchange-of-views/native/feov-embed/convert/` is exempt: its Python (`shrink.py`,
  `idsio.py`, `fence.py`, `fixtures.py`, `tally.py`, `test_recipe.py`) exists because litert-torch has no other front end, and runs only
  in that recipe's workflow, `model-gte-small-litert.yml`, and in the checks that verify the recipe." It does not claim to be the only Python in the tree
  (`scripts/universe-*.py` and `skills/research-protocol/scripts/debate.py` predate it); it scopes this exemption.
  `CLAUDE.md` imports AGENTS.md, so no other carrier changes.
- **The digest.** `convert/` is under `native/feov-embed/**`, so `digest_gen.go` is regenerated in this PR and every
  cached vector is re-embedded once when it merges (K7's stated cost). The PR re-arms `native-build`, `native-run`
  (on ONNX Runtime, unchanged but for the digest) and the release fuzz (`digest_gen.go` is under FEOV's `tools/`).
- **No copy of the reference data.** The probe legs read `ref_gte.npy` and the 300 texts' token ids from
  `plugins/frank-exchange-of-views/tools/internal/vecembed/testdata/` (`ref_gte.npy`; `hf_tokens_400.json`'s `speed`
  key, the ids `TestTokenizerParity400` holds Go's tokenizer to). `tally.py ids` writes them in the probe's input
  format, standard library only. The bench made its ids inside the conversion with `transformers`; this change is
  unmeasured until A.2 (U7).
- **One LiteRT build recipe after Part B.** Until Part B, the probe's LiteRT build is `probe-build.sh`, reading
  `SOURCES.txt` (named `.txt` so `.gitattributes`' `*.txt text eol=lf` keeps the Windows legs' shell reader free of
  `\r`). Part B moves the 12 records into `native/feov-embed/PINS.txt` and the build into
  `native/feov-embed/build.sh` (B.1, B.3), deletes `SOURCES.txt`, and makes `probe-build.sh` one call of
  `native/build.sh feov-embed --probe`, so one recipe and one pin list remain.

0. **[MEASURE, first] A.0, the sandbox probe (U15; mitigates R3).** The PR's first commit holds the workflow with A.0's jobs only,
   on `ubuntu-24.04`, running no conversion:
   - **Egress, audit.** Harden-Runner (pinned by commit sha, ≥ v2.16.0) with `egress-policy: audit`, then A.1's
     download job's steps as written, and Harden-Runner in audit mode in a job running the convert job's
     non-Python steps (gVisor's install and the image pull). Each egress report lists every host its job reached,
     with the step that reached it. The download job's becomes its allowlist: the ruled four, the Hugging Face CDN
     hosts the nine files redirect to, and GitHub's checkout and artifact hosts. The convert job's becomes its own:
     gVisor's bucket, the image registry and GitHub's checkout and artifact hosts (F-g). Every host beyond the ruled
     four and the Hugging Face CDN is named in the workflow beside the step that needs it, and none is reachable from
     inside the conversion container, which has no network.
   - **Egress, block.** The same steps under `egress-policy: block` with that allowlist succeed, and a `curl` to a
     host not on it (`https://example.com`) fails; in the convert job, that `curl` runs after `sudo runsc install`
     and the Docker restart, which rewrite the host's iptables. Harden-Runner's own telemetry host (moved in
     v2.16.1) is on both allowlists, read from the audit report.
   - **gVisor.** The pinned point release's bucket path (`releases/release/<yyyymmdd>.<n>/x86_64/`) serves two
     archives, `gvisor.tar.zstd` and `gvisor.tar.bz2`, each with a `.sha512` (observed 2026-12-15 at `20261207.4`
     and at the bare date path `20261207`). The workflow fetches `gvisor.tar.zstd` alone and checks it against the
     committed `gvisor.sha512`, never the bucket's file. The step asserts that the archive holds `runsc` and
     `containerd-shim-runsc-v1`; `runsc` is installed as A.1 installs it; `docker info` lists `runsc`; a container
     started with `--runtime=runsc --network=none` on the pinned base image prints gVisor's kernel banner from
     `dmesg`, and the host's `docker inspect --format '{{.HostConfig.Runtime}}'` reads `runsc`; inside it, resolving
     `pypi.org` fails and a TCP connect to `1.1.1.1:443` fails. The step exits non-zero if any of these does not hold.
   - **The convert job's egress, block.** The convert job's non-Python steps (gVisor's install, `sudo runsc install`
     and the Docker restart, the image pull, an artifact download) run under `egress-policy: block` with that job's
     allowlist and succeed, and a `curl` to a host not on it fails.
   - **The probe legs' interpreter.** On each of the five target runners, the Python the image ships under the
     name A.1's probe legs use prints its version, at least 3.10.
   - If any part fails, the conversion is not run, and the failure goes to gblock with the log: the ruling's
     mechanism did not hold on this repository's runners.
1. **[NEW, on main through Part A's PR] The recipe and its workflow (mitigates R3).**
   - The recipe is taken from `bench/litert-shrink` `e477c87e4`, keeping only what conversion and the probe legs read
     (the tree above). Its work and output directories are outside `native/`, and every Python call runs
     with `-I -B`, so nothing is written under `convert/` (K7).
   - **The pins it names.** gVisor by its point-release path, because a bare date path serves that date's latest
     point release; its archive's sha512 is committed as F-h rules. The base image is `python:3.12-slim` by digest
     (the bench's venvs ran Python 3.12 on `ubuntu-24.04`), and the download job's `--python-version 3.12
     --implementation cp --abi cp312 --platform manylinux_2_17_x86_64` (and the newer manylinux tags the image's
     glibc accepts) name that interpreter. Every `actions/download-artifact` in the workflow, in the convert jobs, the
     probe legs and the release job, is pinned by commit sha at a release ≥ v4.1.7.
   - The probe takes four edits: `VerifyAndBuildFromBuffer` in place of `BuildFromFile` (U9); the helper's startup
     refusals (B.2), so the file that is released has passed them on every target; input lookup by name
     in place of sorted order (`probe.cpp:57`); and a result record in place of stderr prose. The bench's probe logs
     its plan as text and `tally.py` recovers it by regex (`bench/embedstatic/tally.py:61`, `PLAN = re.compile(…)`),
     and its `fid()` returns an error dictionary rather than failing, so a leg that logged nothing would read as
     clean. The recipe's probe instead:
     - refuses data outside the flatbuffer, and a file with no subgraph, after the verifying load and before it builds
       the interpreter, and refuses a build that fails (B.2.1, X4);
     - runs B.2.3's structural checks before it takes a runner or reads a tensor, its index checks first. Every
       pointer an accessor can return as null (a signature runner, a subgraph, an input or output tensor, its dims) is
       checked before use: the pinned accessors return null for an unknown name or an index out of range;
     - checks after allocation that each input and output has data and the bytes it touches (B.2.3), and the output
       again after each invoke (B.2.4);
     - runs F-a's check itself, the same property the helper checks (B.2.3);
     - exits non-zero on any of these, naming the signature and the index, tensor or op, as it does when the
       verifying load refuses;
     - writes `result.json`: the outcome of the verifying load and of the outside-data check, and per signature its L, the delegate's node count and the
       op of every node outside it; then the vectors file, 300 × 384 float32.
     - `tally.py` reads `result.json` with `json` and refuses, naming what is missing, unless it holds exactly 8
       signatures, named `L64` to `L512` in order and each with a plan, the verifying load's and the outside-data check's success, and a vectors file of
       exactly 300 × 384 × 4 bytes;
       only then does it compute fidelity, and it exits 0 only when the mean and the min are both finite and at or
       above K4's bars. A missing or short result is a
       refusal, never a zero. The bench's regex parsing does not come to main (`convert/` ships, K7).
   - **The recipe's test (X6), job `recipe-test`, on `ubuntu-24.04`.** `python3 -I -B convert/test_recipe.py`, with the
     standard library's `unittest` and the runner image's `python3`, `bash` and `c++`; it installs nothing, references no secret and
     makes no request beyond its own loopback server. The download job `needs:` it, so nothing is downloaded,
     converted or released past a red one, and the workflow's `paths:` (`convert/**`) run it on every recipe change.
     - `-I` leaves the script's directory off `sys.path`, so the test loads `fence.py` and `tally.py` by path
       (`importlib.util.spec_from_file_location`) and calls each program's `main` with the arguments the workflow
       gives. It sets `fence.py`'s two index addresses to a loopback server that serves bodies the test builds, and
       writes locks, wheel directories and results into a temporary directory, nothing under `native/`.
     - **Every refusal K2 states for `fence.py`,** each in its own case that asserts the non-zero exit, the named
       entry, line or file, and the refusal's own reason, so a crash does not read as a refusal:
       - on PyPI and, where it applies, on the PyTorch page: 404; a closed port; a server that accepts and never answers (the timeout, a
         constant the test shortens); a body of the other format; an empty
         file list; a PyPI file without a sha256; the locked sha256 absent; the PyTorch page naming it twice; a
         matched file with no upload time; an upload time that does not parse; one that parses and has no zone; an
         upload at the cutoff and one after it;
       - the wrong lock: an eleventh entry in the torch lock, one of the ten missing from it, and one of the ten in
         `requirements.lock`; a name repeated across the locks, spelled two ways (PEP 503);
       - the byte form: a second `--hash`; a `name @ url` entry; `-r other.txt`; `--extra-index-url`;
         `--index-url==x` with a hash; an environment marker; a comment ending in a backslash before an entry; a
         comment holding a form feed; a first line `# coding: utf-7`; a byte-order mark; CRLF line ends; a missing last
         LF; an empty lock;
       - `--wheels`: a file added, one removed, one byte changed, a wheel replaced by a symlink to it, a subdirectory.
     - The byte-form and wrong-lock cases also assert that the server saw no request.
     - **Every refusal of `tally.py`:** no `result.json`; one that is not JSON; seven signatures and nine; a signature
       without a plan, and one not named as its place requires (`L64` to `L512`); the verifying load's success and the outside-data check's success each false and each absent;
       no vectors file; one a float short and one a float long; a mean under 0.999; a min under 0.995 with the
       mean above its bar; a NaN and an infinity in the vectors; and an interpreter below 3.10. Its reference is the committed `ref_gte.npy`.
     - **The accepting cases:** two valid locks exit 0 with a date for every entry and equal counts; their wheel
       directory exits 0; vectors equal to the reference exit 0.
     - **The untrusted strings:** `tally.py`, `fence.py` and `probe.cpp`, compiled over a stand-in for the engine, each
       print a string holding a newline and a workflow command as one inert line.
     - **`models.sh`:** `collect` over a stand-in `docker` removes the container first and refuses while it exists or
       Docker cannot say; a hash that fails or is not 64 hex digits, and two values that are not, are refused.
     - `fixtures.py`, `shrink.py` and the rest of `models.sh` are not driven by it: the convert jobs run them whole.
   - **Triggers.** `pull_request`, with `paths:` naming `convert/**` and the workflow file: the recipe's test, the download, the two
     conversions and the five probe legs. `workflow_dispatch`: the same jobs and the `release` job, whose `if:`
     admits only `workflow_dispatch` on `refs/heads/main`. A dispatch needs the file on the default branch, which
     Part A's merge provides; this repository already dispatches `hooks` and `race-nightly`.
   - **The release job enters the PR only after its gate exists (K11).** The PR's commits that run A.0, A.1 and A.2
     carry no `release` job. The commit adding it is pushed after gblock creates `model-release` with himself as
     required reviewer and §V.1 has read that rule. No run of the workflow can reach `contents: write` or `gh release
     create` before then, and no `pull_request` run reaches it after.
   - **Not a `check` gate.** `scripts/check/gates.go:58-73` holds that `hooks.yml` is the gate set's authority and
     `race-nightly.yml` the one other workflow holding a gate, and `parity_test.go:43` reads those two. The model
     workflow cannot run locally (gVisor, Harden-Runner, five runners, the network) and gates only PRs that touch
     `convert/`, read from the PR's checks (§V.1); `gates.go`'s comment gains that sentence beside `labels.yml`'s, so
     the inventory stays true, and `parity_test.go` is unchanged. `recipe-test` is that workflow's job, so
     `go -C scripts run ./check` does not run it.
   - **Permissions.** Workflow level: `permissions: { contents: read }`. No job but `release` widens it, and no job
     references a secret or requests `id-token`. Every `actions/checkout` sets `persist-credentials: false`. Every
     action is pinned by full commit sha.
   - **The download job (K2's ruling, step 1; F-g), on `ubuntu-24.04`.**
     1. Harden-Runner, first step, `egress-policy: block`, with A.0's allowlist for this job: the ruled four, the
        Hugging Face CDN hosts, and the GitHub hosts its checkout and artifact upload reach.
     2. `python3 -I -B convert/fence.py convert/requirements.lock convert/requirements-torch.lock` runs first, with the
        runner image's `python3`, and the job stops on its refusal (K2, X3, X5).
     3. Download, no install, with the pip the runner image ships (never a downloaded one): `pip download
        --require-hashes --only-binary=:all: --no-deps`, twice because one command cannot carry two indexes:
        `requirements.lock` from PyPI, and `requirements-torch.lock` from the PyTorch CPU index. Each call names the container's interpreter and platform (`--python-version`,
        `--implementation`, `--abi`, `--platform`, read from the base image), so the wheels selected are the ones the
        container installs; the container's `--no-index` install is the check. The locks are written from the bench
        run's `freeze-venv-litert.txt` with the sha256 of the one wheel each call selects, in K2's
        byte form. Both calls download into one empty directory, and `python3 -I -B convert/fence.py --wheels <dir>` with
        the two locks then refuses unless it holds exactly their files (K2). Then the nine Hugging Face files at revision
        `17e1f347…` with `curl`, each checked against its sha256 in `hf.sha256`; today `models.sh:31` prints the
        safetensors sha and checks nothing. No downloaded file is executed or imported in this job.
     4. Output: one artifact, `inputs`, holding the wheels and the Hugging Face files in two separate directories.
   - **The convert job (K2's ruling, step 2; F-g), on `ubuntu-24.04`, run twice as `convert-a` and `convert-b` (A.2).**
     1. Harden-Runner, first step, `egress-policy: block`, with A.0's allowlist for this job: gVisor's bucket host,
        the base image's registry hosts and GitHub's checkout and artifact hosts. No Python index and no Hugging Face
        host is on it.
     2. gVisor: `gvisor.tar.zstd` at the pinned point release from gVisor's bucket, checked against the committed
        `gvisor.sha512` (the bucket's own `.sha512` is not read); `runsc` and `containerd-shim-runsc-v1` from it;
        `sudo runsc install`; Docker restarted; the step refuses unless `docker info` lists `runsc`. The base image is
        pulled by digest.
     3. Convert: the `inputs` artifact downloaded into an empty directory, and the nine Hugging Face files re-checked
        there against `hf.sha256`; `docker run --runtime=runsc --network=none` on the base image, that directory and
        the checkout's `convert/` mounted read-only, one empty output directory mounted writable. Before the
        conversion, the step asserts from the host that `docker inspect` reads `runsc` and, from inside, that a
        resolve and a connect fail (§V.1). Inside: pip 26.3 installed by the image's pip with `--no-index
        --find-links <the wheels directory> --require-hashes` against its `requirements.lock` line, so its wheel is hash-checked
        before it runs; then both locks in one `pip install` by pip 26.3 the same way, because torch's dependencies
        and the PyPI group require each other's hashes; `shrink.py sigs` and `merge`; and the refused-model
        fixtures B.8 names, built by `fixtures.py` on the same tooling. Everything is written to the output directory
        and nowhere else.
     4. Outputs. The output directory is written by untrusted code, so the host reads only fixed names and refuses a
        symlink or any non-regular file among them before hashing or uploading. Three artifacts, each uploaded by a
        name carrying the job's letter: `model-a` (or `model-b`) holding exactly one file, `gte-small.int8.tflite`,
        copied alone into a fresh directory; `refused-fixtures-a` holding B.8's fixtures and their sha256 list;
        `logs-a`. upload-artifact v4 refuses two artifacts of one name in one run, hence the letter. The job's one
        output is the model's sha256, computed on the runner outside the container.
   - **The probe legs, on the five targets.** The probe is built with `probe-build.sh` (no Python) where the bench
     built it: linux and darwin targets by zig cross on `ubuntu-24.04`, Windows on its own runner
     (`embed-static.yml`'s `build` and `run` jobs); each leg downloads its probe and `model-a`, and runs the probe on
     the ids `tally.py ids` wrote. The `release` job's `needs:` names the build jobs and the run legs. Fidelity is computed by `tally.py`, standard library only
     (its header: "Standard library only, so it runs anywhere without an install"), run with `-I -B` by the Python
     the runner image ships, named per OS (`python3` on Linux and macOS, `python` on Windows); `tally.py` itself refuses an interpreter below 3.10, read from `sys.version_info`;
     A.0 runs that interpreter check on all five target runners. Nothing is installed, so no leg imports a
     third-party input. Each leg uploads one artifact, `probe-sha-<target>`,
     holding the sha256 of the file it loaded and ran, one line, and fails its job on the checks A.2 lists (F-e).
     Its last step runs `git status --porcelain --ignored -- plugins/frank-exchange-of-views/native/` and fails on any
     output, so a recipe step that wrote under `native/` (K7's digest) is red, not silent.
   - The wrapper names the signature inputs `input_ids` and `attention_mask` and the output `last_hidden_state`. The
     helper looks them up by name and refuses a model without them (§III.B.2).
     - The bench's probe matched inputs by **sorted** name order (`probe.cpp:57`). That is a pattern standing in for a
       schema, and the helper does not inherit it.
     - This change to the recipe and the ids' new source are unmeasured. A.2's fidelity run covers them (U7).
2. **[MEASURE] A.2, reproducibility and fidelity of the recipe as committed (mitigates R5, R6).**
   - `convert-a` and `convert-b` run on two runners on the same `inputs` artifact, and the workflow compares
     their models' sha256 (U3). The comparison step reports and never fails (R6 rates differing conversions High, and
     a difference must not block A.3); either answer goes to gblock, and the one-time release stands as K7 ruled.
   - The probe runs on all five targets with `convert-a`'s merged file:
     - fidelity against `ref_gte.npy`, against K4's bar (mean ≥ 0.999, min ≥ 0.995);
     - the per-signature execution plan, logged with the op of every builtin node, against F-a's property-level
       check;
     - `tflite::FlatBufferModel::VerifyAndBuildFromBuffer` on the merged file. It must accept it. The bench probe used
       `BuildFromFile`, which skips the verifier, so whether the merge's shared tables and prefix buffers pass the
       verifier is unmeasured (U9).
     - the outside-data check on the merged file (X4, U9). The helper's refusal of that form ships only because the
       released file passes here; if the merged file uses it, every leg fails, Part A stops, and it goes to gblock;
     - on Windows, the first run of the merged file (U1).
   - A leg whose fidelity is under the bar, whose plan fails F-a's check, whose verifying load refuses the file, or
     whose probe makes any other startup refusal fails its job (F-e).
3. **[NEW, outward-facing: run only after gblock approves the plan] Release `model-gte-small-litert-v1` (mitigates R3, R6).**
   - After Part A's PR merges, one `workflow_dispatch` of `model-gte-small-litert.yml` on main runs the download, both
     conversions, the five probe legs and the `release` job. The release is created with `gh release create
     --latest=false --target "$GITHUB_SHA"` on that main commit (F10's pattern) and holds exactly one asset,
     `gte-small.int8.tflite`.
   - It is created by the `release` job with `environment: model-release` (K11), `contents: write`, and `needs:`
     `convert-a`, `convert-b` and the probe-leg job (F-e). It runs no Python and installs nothing. A matrix job keeps
     one leg's output, so the five legs' values arrive as five artifacts, not as job outputs.
   - **What it reads, and how.**
     - The model: `actions/download-artifact`, pinned by commit sha at a release ≥ v4.1.7 (GHSA-cxww-7g56-2vh6,
       arbitrary file write on extraction; OSV names 4.1.3 as the fix and other trackers 4.1.7, so the later is the
       floor), downloads the artifact `model-a` by name into an
       empty directory. The job refuses unless that directory holds exactly one regular file, named
       `gte-small.int8.tflite`. It hashes that file; nothing from it is executed, sourced or interpolated into a
       script.
     - The probe legs' values: the five artifacts `probe-sha-<target>`, each downloaded by its exact name (no
       pattern). The job refuses unless all five targets' artifacts arrive, each holding one value.
     - The conversion's value: `convert-a`'s output.
     - Each value reaches its `run:` body through `env:` only, never as `${{ … }}` inside the script, and is refused
       unless it matches `^[0-9a-f]{64}$`.
   - **The check.** The job's own hash of the downloaded file must equal the conversion's value and each of the five
     legs' values. Any difference refuses the release, naming the leg: the file published is the file A.2 measured.
     Then it runs `gh release create`.
   - **Its notes**, each value from a source that ran no Python: the commit and run id (`$GITHUB_SHA`,
     `$GITHUB_RUN_ID`); both locks' sha256 and each pinned input's sha256, computed and read by the release job from
     its own checkout of `$GITHUB_SHA` (`convert/requirements.lock`, `convert/requirements-torch.lock`,
     `convert/hf.sha256`); the Hugging Face revision
     from that checkout; and the output's sha256 from the job's own hash of the file. No value from a job that ran
     Python enters the notes except through the equality above.
   - Its tag matches no `*--v*` trigger.
   - It is never re-tagged. A new conversion is `-v2`.
   - The workflow is on main, so CI's linters, `zizmor` among them, read it with every PR that touches it (§V.1).

### Part B: `feov-embed` on LiteRT (one PR)

Part B's base holds Part 0 and Part A's PR, and its `PINS.txt` names Part A's release.

```
plugins/frank-exchange-of-views/native/
  build.sh                     [MODIFY] delete every ONNX Runtime region; dispatch feov-embed to its own script (B.1, K9)
  feov-embed/build.sh          [NEW] the LiteRT build for the five targets, with the `git` record reader (B.1, B.3, K9)
  feov-embed/main.cpp          [MODIFY] LiteRT interpreter, signature per length, padding, delegate check (B.2)
  feov-embed/PINS.txt          [MODIFY] LiteRT sources and the one model; header names both record kinds (B.3)
  feov-embed/ASSETS            [MODIFY] one model, under both arch keys (B.4)
  feov-embed/ops.config        [DELETE] ONNX Runtime's reduced operator set; LiteRT registers every builtin op (X1)
  feov-embed/convert/SOURCES.txt   [DELETE] its 12 records move into feov-embed/PINS.txt (B.3)
  feov-embed/convert/probe-build.sh [MODIFY] one call of `native/build.sh feov-embed --probe probe.cpp` (B.1)
plugins/frank-exchange-of-views/tools/
  devcmd/nativedigest/verify_test.go               [MODIFY] the missing-export case names the model (B.8)
  devcmd/nativedigest/main_test.go                 [MODIFY] the arm64 export test reads the one model (B.8)
  internal/nativehelper/digest_gen.go              [REGENERATE] feov-embed's digest and asset; feov-ocr's digest (K9)
  internal/nativehelper/nativesrc/nativesrc.go     [MODIFY] the `git` record reader; readPins skips it, refuses neither shape (B.3)
  internal/nativehelper/nativesrc/nativesrc_test.go [MODIFY] TestNoPinNamesMicrosoft (E1); the onnx hit (B.8)
  internal/vecembed/realhelper_test.go             [MODIFY] S5/S6 bars, their logic and cites; the renamed test (K4, K5, B.8)
  internal/vecembed/refused_test.go                [NEW] TestEveryRefusedModelNamesItsReason, TestTheDelegateKnobIsRefused (B.8)
  internal/vecembed/testdata/refused/              [NEW] the refused-model fixtures and their README.md (B.8)
  internal/vecembed/testdata/README.md             [MODIFY] the S5 bar (K4)
  internal/vecembed/vecembed.go                    [MODIFY] the comment at :71-74 (B.8)
  internal/vecembed/vecembed_test.go               [MODIFY] the model name and export wording (B.8)
  internal/vecembed/cpu_test.go                    [MODIFY] the comment at :14-16 (B.8)
  internal/tessocr/testdata/corpus/*/reading.*.golden [REGENERATE] line 1 only, all 65 (K9)
scripts/releaseassets/         [MODIFY] dist.go's pin reader skips `git` records (B.3); TestTheReleaseExpectsTheRealModel and installhelpers_test.go (B.8)
scripts/internal/staticproof/  [MODIFY] feov-embed's PE allowlist and size comment (B.6)
scripts/installshape/release_test.go [MODIFY] the comment at :6-9 (B.8)
scripts/universe.sh            [MODIFY] `git` and `c++` join the tool check (B.1)
.github/workflows/hooks.yml    [MODIFY] NATIVE_RUN_MUST_PASS: one rename, two new tests (B.7)
docs/c-stack.md                [MODIFY] swept whole (B.8)
.gitattributes                 [MODIFY] `*.tflite binary`, for the refused-model fixtures (B.8)
docs/local-development.md      [MODIFY] :110, the helper and the tools (B.8)
plans/README.md                [MODIFY] rows (B.8)
plans/native-helpers.md        [MODIFY] a status line (B.8)
```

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
- **The LiteRT build** (`native/feov-embed/build.sh`, K9) is `convert/probe-build.sh`'s LiteRT library build (the
  bench's `build.sh` `litert` path, Part A) with its `probe` target replaced by `main.cpp` and `frame.cpp`, so main
  holds one LiteRT build recipe:
  - **The probe goes through the same entry.** The toolchain (zig, cmake, MSVC selection) is set up by
    `native/build.sh` (`:303-379`), not by the helper's script, so the probe cannot source `native/feov-embed/build.sh`
    alone. Part B gives `native/build.sh`'s `feov-embed` branch one flag, `--probe <file.cpp>`: the same toolchain,
    pins and LiteRT library build, linking the named source in place of `main.cpp` and `frame.cpp` and skipping the
    helper's staticproof and asset steps. `convert/probe-build.sh` becomes that call, and `convert/SOURCES.txt` goes.
    Part B changes `convert/**`, so its PR also runs the model workflow's probe legs on the new build (no release:
    `pull_request` runs carry none), and they must stay green.
  - **Residue, accepted (X2):** after Part B, the model workflow's `paths:` name only `convert/**` and the workflow file, so
    an edit to `native/build.sh`, `native/PINS.txt`, `native/feov-embed/build.sh` or `native/feov-embed/PINS.txt`
    that breaks only `--probe` merges green; `native-build` exercises the same toolchain and LiteRT library build
    for the helper, so what goes unseen is the probe's own link. The next conversion's probe legs fail loudly on it.
    gblock accepted this (X2, R15).
  - Linux and darwin: zig cross on ubuntu-24.04, as today. `releaseassets.BuilderFor` (`releaseassets.go:168-180`)
    is unchanged.
  - Windows: MSVC on `windows-2025` and `windows-11-arm`, with the generator from `vswhere`. That is main's existing
    selection (`build.sh:179-188`), kept.
  - The bench's runs used MSVC 14.52.37025 on `windows-11-arm`.
- **Source fetch (mitigates R4).** Each source is fetched by `git fetch --depth 1 origin <commit>`, reset to that
  commit's tree on every build and verified with `git rev-parse HEAD` and an empty `git status`, refusing any
  `github.com/microsoft` URL. This is the bench's `checkout_sha`, reading B.3's `git` records (B.3: `fetch_git`).
- **The engine's configure and build run offline.** `native/feov-embed/build.sh`'s `offline` runs every CMake call of
  the LiteRT build and the host `flatc` with `GIT_ALLOW_PROTOCOL=file` and every proxy variable pointed at a `.invalid`
  host, so a git clone or a `file(DOWNLOAD)` fails rather than reaching the network, and passes
  `-DFETCHCONTENT_FULLY_DISCONNECTED=ON`, so FetchContent fetches nothing. `check_fetches` stays as the second line,
  between configure and build. `native-build` also runs Harden-Runner, which blocks on the Linux and
  `windows-2025` legs (on `windows-11-arm` it installs no agent and blocks nothing), with
  `egress-policy: block` and an allowlist of the hosts the pins name and the job's own steps need (B.7). LiteRT's
  prebuilt libraries for other platforms live in Git LFS; `fetch_git` checks out with `GIT_LFS_SKIP_SMUDGE=1`, so
  their pointers stay and nothing is downloaded from LFS storage: the build reads none of them. Under the block,
  Windows' curl (schannel) cannot reach certificate revocation servers, so `fetch_pinned` passes it
  `--ssl-revoke-best-effort` there; every file is held to its pinned sha256 whatever TLS reports. `offline` sets each
  proxy variable once, upper-case, on Windows, where MSBuild fails on one name in two cases.
- **Host tools (mitigates R11).** `git` and `c++` join `universe.sh`'s tool check (`scripts/universe.sh:612`) and the
  tool list in `docs/local-development.md:110`. `c++` is the host compiler the cross builds' host `flatc` needs (the
  bench builds it with "the runner's own compiler", bench `build.sh:231-236`); without the check, a universe host
  lacking it dies later at "host flatc configure failed". `python3` stays: `universe.sh` uses it elsewhere.
- **`feov-ocr`'s build reads nothing under `native/feov-embed/`** (K9; mitigates R10). `native/build.sh` sources
  `native/feov-embed/build.sh` only inside its `feov-embed` branch, as it dispatches the two helpers today
  (`build.sh:381`, `:523`). `feov-ocr`'s digest does not cover `native/feov-embed/`
  (`nativesrc/nativesrc.go:65-67`), so a read from there would change the OCR binary without changing its identity
  or its cache key.
- **Measured build time per leg** (bench runs 47494023929 and 47496648102):

  | Target | Time |
  |---|---|
  | linux-amd64 | 9 min 38 s |
  | linux-arm64 | 9 min 44 s |
  | darwin-arm64 | 11 min 29 s |
  | windows-arm64 | 24 min 56 s |
  | windows-amd64 | 26 min 57 s |

  Part 0 set `native-build`'s `timeout-minutes: 75` (0.2), about 2.8× the slowest leg here.

#### B.2 The helper (`native/feov-embed/main.cpp`)

The frame protocol's framing, op 16, argument checks (`:238-258`), pooling (`:313-332`) and normalization
(`:333-339`) are unchanged. The engine around them changes, and so does how the helper finds and checks its model
(B.2.0, from the PR's review):

0. **The model is verified against its pin before it is parsed.** The client starts the helper with two arguments
   per `ASSETS` line, in that file's order: the installed file's path beside the helper, and the sha256 the client's
   binary pins for it on `runtime.GOARCH` (`nativehelper/client.go`, `assetArgs`). The helper's first checks, after
   claiming the frame descriptor and before any LiteRT call: exactly two arguments; the pin 64 lowercase hex; the file
   read whole; its SHA-256 (`native/feov-embed/sha256.h`, self-contained, held to Go's `crypto/sha256` on every
   padding case by `TestTheModelIsHashedAsSHA256`) equal to the pin. Each failure exits 1 with the usual
   `feov-embed: "<reason>"` last stderr line, and a mismatch names both sha256s. The helper searches for nothing: no
   `NATIVE_HELPER_DIR`, executable-directory or working-directory candidates. This is the one check of the model's
   bytes; the handshake carries the source digest alone (frame protocol version 2), and the client's former comparison
   of a handshake-reported asset sha256 is gone, since a helper whose digest matches has made this check already. An
   asset the binary pins nothing for on its arch is `helper-digest-mismatch` before anything is spawned.

1. **Load.**
   - Read the model at the path the client passes and hash it **once per helper process** (ruling 2), before the
     load (item 0). Under the per-call shape that is once per command; no request re-reads or re-hashes the file. The
     install-time check is `fetch-bin.sh`'s `SHA256SUMS` comparison.
   - Build with `tflite::FlatBufferModel::VerifyAndBuildFromBuffer` with no `extra_verifier`: the flatbuffer schema
     verifier refuses a structurally malformed file before the interpreter reads it. It checks no tensor sizes and no
     op semantics; the interpreter's build adds the checks K2's table lists. `tflite::Verify` is not passed as
     `extra_verifier`: its `bytes_required` equality check would
     refuse the merge's step 2, whose 14 shorter constants point into the 512 signature's larger buffer. Its other
     checks go with it; K2 lists them.
   - **Refuse data outside the flatbuffer (X4),** after that load and before any interpreter is built. The helper
     walks the loaded `tflite::Model` and refuses, with item 3's exit and last stderr line, a file in which:
     - any buffer has a non-zero `offset`;
     - any operator of any subgraph has a non-zero `large_custom_options_offset`;
     - any tensor of any subgraph has a non-zero `external_buffer`.

     The reason names the property, the index and, for an operator or a tensor, its subgraph. The pinned model has no
     need of that form (X4). The walk refuses a file with no subgraph, saying so; any other optional vector that is
     absent (the buffers, a subgraph's tensors or operators) counts as empty and goes on to the build.
   - Then `InterpreterBuilder(model, BuiltinOpResolver)`, the full builtin op set (X1), `SetNumThreads(1)`. When the environment variable
     `NATIVE_HELPER_TEST_NO_DELEGATE=1` is set (B.8's `TestTheDelegateKnobIsRefused` sets it; no name in the tree
     holds it today), the resolver is `BuiltinOpResolverWithoutDefaultDelegates`
     instead (`tflite/kernels/register.h:26-27` at the pinned LiteRT `4352e261`, an alias of the class in
     `tflite/core/kernels/register.h`), so no XNNPACK delegate is applied and item 3's plan check must refuse. The shipped binary honours it too; a user
     who sets it gets only that refusal, never a slower helper.
   - A build that returns anything but success, or leaves no interpreter, is refused like item 3's checks, with
     `interpreter build failed: <TFLite's message>` as the last stderr line.
2. **Allocate every signature, once** (R2, R12: measured in §V.3), after item 3's structural checks and before its plan check.
   `Interpreter::AllocateTensors()` runs first: it applies the default XNNPACK delegate to every subgraph
   and allocates only the primary subgraph. (`GetSignatureRunner` applies the default delegates too,
   `tflite/core/interpreter.cc:574-579`, so no runner is taken before item 3's structural checks.)
   Then the helper takes one `SignatureRunner` per signature and calls `AllocateTensors()` on each, so all 8 are
   allocated, the shape the bench measured.
   - Eager allocation is what was measured: 185.0 ms, RSS 257–303 MB, paid by every command (§I.2).
   - Its share of E4's 1.5 s cold query is unmeasured (U2). F-b ruled eager; §V.3 measures it, and lazy allocation
     returns to gblock only if §V.3 fails.
   - An allocation failure is refused like item 3's checks: exit non-zero before the handshake, with
     `allocation failed: <TFLite's status and message>` as the last stderr line. So is a signature whose runner comes
     back null, named in the reason. No test drives the null runner: item 3's structural checks have already found every
     signature, and no fixture reaches it.
3. **At startup, refuse a model that is not the measured one: exit non-zero before answering the handshake, with the
   reason as the last line written to stderr** (E5; mitigates R7, R7a). Nothing is written after it, so the client and `setup` take the
   last non-empty line as the reason; TFLite's delegate INFO line comes earlier, at allocation. The structural
   checks (every bullet above the allocated-size one) need only the signature metadata and the tensors' declared types and dims, which
   the interpreter holds once built, so they run **before** item 2's allocation: a refused model pays no
   allocation (about 185 ms and up to about 300 MB), and a fixture such as `rank3-input` is refused for its property
   by name, not by a TFLite message from inside allocation. The allocated-size check and the plan check need the
   allocated tensors and the applied delegate, so they run after allocation, in that order. The structural checks read the interpreter's `signature_keys()`, `signature_inputs()`,
   `signature_outputs()`, `GetSubgraphIndexFromSignature()` and `subgraph(i)->tensor(j)`, never a `SignatureRunner`.
   A model that breaks a structural property is therefore refused for that property even when its
   plan also differs. For each signature:
   - its subgraph index and each of its input and output tensor indexes are in range, checked before any of them is
     used, and refused naming the signature and the index;
   - exactly two inputs, named `input_ids` and `attention_mask`, rank 2, shape `[1, L]` with one L for both,
     type int32 or int64;
   - exactly one output, `last_hidden_state`, float32 `[1, L, 384]`;
   - the signature lengths L, read from the input tensors' dims, never parsed from the key string, form a strictly
     increasing set whose largest is 512 = `MaxIDs`;
   - after allocation and before the plan check: each input and output tensor has data, and at least the bytes the
     helper writes or reads there (L ids of the input's type; L × 384 float32). A kernel can resize its output when it
     prepares, so the declared shape the checks above read is not proof of the allocated size. B.8 drives both output
     refusals, its size and its missing data. No test drives the two on an input, its size and its missing data;
   - F-a's property-level plan check: every `FULLY_CONNECTED`, `BATCH_MATMUL`, quantize and dequantize op is inside
     the XNNPACK delegate node, and the refusal names the first such op left outside it. Every bench run logged one
     XNNPACK node and 6 builtin nodes for all 8 lengths: on all five targets for the 8-file form
     (`embed-static/RESULT.md`, grid, "backend"), and on the three measured targets for the one-file form
     (`litert-shrink/RESULT.md`: "1 XNNPACK + 6 builtin of 672 nodes"); which ops the 6 are is logged by A.2.

   Go reports the exit as `helper-crashed` on the handshake op, carrying the exit status and the stderr tail. The
   frame read that finds the stream ended reaps the process and returns `ErrCrashed` with `Exit` and `Stderr`
   (`nativehelper/client.go:405-412`; `errors.go:17-18`). It never comes back as an empty or degraded result.

   `setup`'s preflight prints that last line on the handshake op's error: Part 0 made it (0.1), so Part B changes
   nothing there.
4. **Per text.**
   - n = the ids' length. Use the smallest signature with L ≥ n.
   - If n is greater than 512, return an op error naming n. The helper never truncates; Go already did.
   - Fill `input_ids[0:n]` with the ids and the rest with 0 ([PAD]). Fill `attention_mask[0:n]` with Go's mask and
     the rest with 0. Convert int64 to the tensor's type; an id outside int32 is an op error.
   - Before the fill, each input tensor has data and at least L elements' bytes; after the invoke and before the
     pooling, the output is float32 and has data and at least n × 384 × 4 bytes. Otherwise return an op error naming
     the signature and the tensor. Item 3 has already refused a model that fails this at startup, so no fixture
     reaches this one, and no test drives it.
   - Invoke, then mean-pool the first n rows of the output over Go's mask and L2-normalize, as today.
   - Padding rows are never pooled. This is the padding rule `litert.py` and `probe.cpp:171-176` measured.

#### B.3 Pins (`native/feov-embed/PINS.txt`)

- **Delete:**
  - `:6-8` the flatbuffers wheel
  - `:9-11` Boost.MP11
  - `:12` `onnxruntime-1.31.1.tar.gz`
  - `:13-14` both `.ort` exports
- **Add:**
  - the 12 source commits, moved from Part A's `convert/SOURCES.txt`, which Part B deletes;
  - the 4 configure-time downloads of §II.1 (pthreadpool, FP16, OouraFFT, ARM_NEON_2_x86_SSE), as `<sha256> <file>
    <url>` records, **only if the LiteRT build is fed from them** (§II.1); otherwise none of the four is added;
  - one record `<sha256> gte-small.int8.tflite https://github.com/ctoforaday/special-circumstances/releases/download/model-gte-small-litert-v1/gte-small.int8.tflite`.
- **One grammar.** main's readers parse `<sha256> <file> <url>`:
  - `nativesrc.readPins`, `nativesrc.go:129-149`
  - `releaseassets.ExportPins`, `dist.go:62-106`
  - `native/pins.sh` `pin_record` (it was `build.sh`'s `pin_field`, `:79-108`), which `native/build.sh` sources

  The bench's `<name> <url> <commit>` is a second record shape. Part A wrote it as `git <commit> <name> <url>` in
  `convert/SOURCES.txt`, read only by `probe-build.sh`; Part B makes it a second record kind of `PINS.txt`, read by one
  new `nativesrc` function. `readPins` and `releaseassets.ExportPins`
  (`dist.go:86-89`) both refuse any record without exactly 3 fields today, so both learn to skip a `git` record and to
  refuse a line that is neither shape: a commit record can never be read as a sha256 download. `pin_record` matches
  on the file field and so never reads a `git` record; it refuses anything but exactly one record for the file, a
  sha256 that is not 64 lowercase hex, or a record of other than three fields, and `fetch_pinned` compares the file's
  sha256 with the record's directly, every time, a file already present included (`TestTheShellPinReadersReadTheRecords`,
  a duplicate record among its cases). `native/pins.sh` is a shared digest input beside `build.sh` and `PINS.txt`.
- **Two readers of the `git` kind, both refusing.** The Go reader in `nativesrc`, and the shell reader that drives
  the fetch: the bench's `fetch_git`/`checkout_sha` (bench `build.sh:34-41`) adapted to `git <commit> <name> <url>`,
  written in Part A's `probe-build.sh` and moved by Part B into `native/feov-embed/pins.sh` (beside `git_record`),
  which `native/feov-embed/build.sh` sources and the probe build with it (B.1). `fetch_git` resets every checkout to
  its commit on every build (`checkout -f`, `clean -ffdx`) and refuses one whose `git status --porcelain --ignored`
  is then not empty: tflite's `eigen.cmake` empties three of eigen's `CMakeLists.txt` at configure, so a reused
  checkout is never clean before it. `unpack_pinned` checks the archive's sha256 and unpacks it afresh every time
  (`TestTheEngineSourcesAreThePinsAtEveryBuild`). The shell reader refuses, naming the line, a `git` record without exactly
  four fields, a commit that is not 40 lowercase hex, or a URL under `github.com/microsoft`; `checkout_sha`'s
  `git rev-parse HEAD` comparison and Microsoft refusal stay as a second line.
- **Every prose statement of the `PINS.txt` grammar names both record kinds.** The statements (`git grep -n -E
  '<sha256> <|by sha256|# Format' -- ':!plans/' ':!run-archive'` at `e092bb4b0`):
  - `native/feov-embed/PINS.txt:2-3`, the header: names both kinds.
  - `nativesrc.go:129`, `readPins`' doc comment, and `:144`, its refusal text: name both kinds, the refusal saying a
    record is either shape.
  - `dist.go:63`, `ExportPins`' doc comment, and `:92`, its refusal text: the same.
  - `docs/c-stack.md:7`, "Pinned sources and toolchain (zig, cmake), each by sha256": names sources pinned by commit
    (`git` records) beside those pinned by sha256 (B.8).
  - UNCHANGED, because they describe their own records, not the grammar: `native/feov-ocr/PINS.txt:2-3` (a file of
    sha256 records only), `dist_test.go:193` (a fixture's comment line) and
    `plugins/frank-exchange-of-views/docs/citations-and-bibliography.md:114` (cached sources).
- `TestNoPinNamesMicrosoft` (E1) reads both kinds through `nativesrc`, and asserts it read exactly 12 `git` records
  from `native/feov-embed/PINS.txt` (the 12 source commits above), so a reader that returns nothing fails it rather
  than passing it.

#### B.4 Assets

- **Part B writes** `gte-small.int8.tflite amd64=gte-small.int8.tflite arm64=gte-small.int8.tflite`: one file under
  both arch keys, a valid per-arch line every reader parses today. `PINS.txt` pins that file (B.3).
- **#2010 (K3, F-c), after Part B,** simplifies the line to `gte-small.int8.tflite` and removes the per-arch grammar
  from every reader. Its reader list, which #2010's body carries:
  - `nativesrc.Assets`, `nativesrc.go:165-209`, which today refuses a line without an arch at `:181-183`
  - `nativedigest -assets -arch`, `nativedigest/main.go:69-91` at `e092bb4b0`
  - `nativedigest -verify` (#2015), `verifyBuild`'s `a.Export[runtime.GOARCH]`, `nativedigest/main.go:180-186` at
    `e092bb4b0`
  - `AssetPin.SHA256 map[GOARCH]string` and the handshake lookup, `nativehelper/client.go:44-55`, `:292-297`
  - `releaseassets.ReadAssets`, `dist.go:29-60`
  - `fetch-bin.sh:291-302`, in `scripts/fetchbingen/fetch-bin.sh`, regenerated into the three plugin copies
  - `sc-doctor`, `doctor/main.go:45-64`, `:137-160`
  - the install-helpers action, `.github/actions/install-helpers/action.yml:36-66`
  - `scripts/universe.sh:564-635` (its `-assets -arch` call, `:589-590`, and the `-verify` calls, `:601`, `:625`)
  - `fetch-bin-platforms`' fake helper line, `hooks.yml:1527`, `:1539`

  and the fixture-only per-arch tests B.8 lists, and F-f's prune of `libexec/` files no `ASSETS` line names.
- **The handshake contract's text** (`native/frame/frame.h:12`, `nativehelper/frame.go:27`) states the source digest
  alone, and `ProtocolVersion`/`kVersion` move to 2 (B.2.0): the asset sha256 is the helper's start check, against the
  pin the client starts it with, no longer a handshake field.
- **A universe build runs E5's refusal on the host.** Since #2015, `universe.sh` reuses a cached helper only when
  `nativedigest -verify` passes its handshake, and dies when a fresh build fails it (`:598-607`, `:624-626`). Under
  LiteRT that handshake runs B.2's load, structural checks, allocation and plan check, so a model the helper refuses
  fails the universe build, and `$verdict` carries the refusal's reason: `verifyBuild` wraps the client's
  `ErrCrashed`, whose `Error()` appends the helper's stderr (`nativehelper/errors.go:76-78`). Each reuse pays one
  spawn, hash, load and allocation, about 0.4 s (§I.2).

#### B.5 Pause

None in Part B: Part 0 deleted the mechanism (K1, 0.3).

#### B.6 staticproof

- `PELibAllowed`'s `feov-embed` case (`staticproof.go:163-171`) admits advapi32, dbghelp and
  `api-ms-win-core-path-l1-1-0`, which are ONNX Runtime's.
- LiteRT on windows-arm64 imports KERNEL32 and ADVAPI32 only
  (`embed-static/runs/47496648102/runlogs/run-windows-arm64/run-windows-arm64/imports-litert.txt`). windows-amd64's
  imports were not saved (U4).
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

Lines are at `878ccf883`.

- **`NATIVE_RUN_MUST_PASS`** (`:397-417`) holds, since #2012 (`:412-417`), the six names #1903 removed:
  - `TestEmbedWithBuiltHelper`
  - `TestTokenizerParity400`
  - `TestEmbedFidelityMeetsS5`
  - `TestEmbedSpeedMeetsS6`
  - `TestEveryEmbedOpFitsTheDeadline`
  - `TestEmbedLoadsTheExportForItsArch`

  Part B renames the last to `TestEmbedLoadsThePinnedModel` in the list (B.8), and adds the two new tests that run
  against the real helper (B.8, E5), each of which can run in the servercore container because it drives the built
  `feov-embed`, not a Go-built fake:
  - `TestEveryRefusedModelNamesItsReason`
  - `TestTheDelegateKnobIsRefused`
  - `TestAModelThatIsNotThePinIsNotParsed`, `TestTheModelIsHashedAsSHA256`, `TestTheHelperRefusesItsStartArguments`
    (B.2.0)

  `TestEveryMustPassNameIsATest` (`releaseassets/native_test.go:98-123`) guards the names. A real-helper test left
  off the list would be skipped by a missing helper and read as a pass.
- **`native-build`** (`:310-385`): Part 0 set its timeout (0.2). Part B adds Harden-Runner as its first step,
  `egress-policy: block` (enforced on every leg but `windows-11-arm`, which it does not support), with the allowlist the step's comment explains host by host (B.1).
- **`native-run`, `native-fuzz`, `release`:** unchanged in shape.
  - The release download merges every `native-*` artifact (`:2246-2252`). Every `feov-embed` leg ships the same
    model file, so the merge overwrites identical bytes.
  - `releaseassets -check` (`:2258`) then sha-checks it against the pin.

#### B.8 Tests and text

- **Tests that read the real tree:**
  - `TestEmbedLoadsTheExportForItsArch` (`vecembed/realhelper_test.go:47-65`) becomes
    `TestEmbedLoadsThePinnedModel`, reading `gte-small.int8.tflite`.
  - `TestMissingOrMismatchedHelperRefusesByName`'s expected text (`vecembed_test.go:298`) names
    `gte-small.int8.tflite`, and the per-arch "export" wording beside it (`vecembed_test.go:282`, `:286`: "the one
    gte-small export", "another gte-small export") and at `realhelper_test.go:54` names the one model.
  - `TestEveryArm64TargetStagesThePinnedArmExport` (`nativedigest/main_test.go:131-147`) asserts that the arm64
    key names `gte-small.int8.tflite`, the file amd64 names; #2010 deletes it with the per-arch grammar.
  - `TestInstallHelpersStagesEachExportUnderItsInstalledName` (`releaseassets/installhelpers_test.go:62-98`) follows
    the real `ASSETS`.
  - `TestVerifyRunsTheHandshake` (`nativedigest/verify_test.go`, #2015) stages the real `ASSETS`' exports; its
    "feov-embed without its export" case expects a refusal naming `.ort` (`:65`), which becomes `.tflite`. Its
    "loading another model" case's expected `sha256 (<GOARCH>)` text (`:64`) is unchanged in Part B, whose line
    keeps both arch keys; #2010 changes it.
  - **S5 and S6 in `vecembed/realhelper_test.go`** (the sweep is the census's last command):
    - S5 follows K4's ruling: the constants (`:29-30`) become 0.999 and 0.995; the bars' source comment (`:27`),
      which today cites "plans/vector-search.md §I.4, G2 and G3", also names this plan's K4 as S5's source and its K5
      as S6's; and
      `TestEmbedFidelityMeetsS5`'s doc comment (`:67-68`) states 0.999 and 0.995 instead of 0.984 and 0.966.
      `vecembed/testdata/README.md:14` gains the new bar and this plan beside the history it records.
    - S6 follows K5's ruling (mitigates R1), a logic change: `s6ChunksPerS` (`:31`) becomes a per-class bar keyed on
      `cpu.X86.HasAVX512F` (read today only by `cpuDesc`, `cpu_test.go:75`): 5.0 on arm64 and on amd64 with it, and
      on amd64 without it 4.3 (K5, set by gblock on 2026-12-23: 0.9× the static helper's 4.83 on an AVX2-only part,
      rounded down to one decimal), with a comment naming the measurement it rests on (K5). The log line (`:124-125`) prints the class beside the bar,
      and the comparison (`:129-130`) reads it. `TestEmbedSpeedMeetsS6`'s doc comment (`:100-103`) states both bars
      and this plan, and its "handshake with the model's hash and session" names LiteRT's interpreter. The same phrase
      in `TestEveryEmbedOpFitsTheDeadline`'s doc comment (`:138-139`, "the model's hash and the session included")
      names the interpreter's load and allocation. The sweep that finds both is the census's `session` command.
- **New tests:**
  - `TestNoPinNamesMicrosoft` (E1).
  - `TestEveryRefusedModelNamesItsReason` (E5, in `internal/vecembed`, run by `native-run`). One fixture per property
    B.2.1 to B.2.3 state, save the ones they name as undriven, each breaking exactly that property. The helper must exit without answering a handshake, its last
    stderr line must name the property, and the client's `ErrCrashed` must carry that line:

    | Fixture | Property broken |
    |---|---|
    | `dup-length.tflite` | two signatures with the same L |
    | `max-not-512.tflite` | the largest L is 256 |
    | `wrong-input-name.tflite` | `input_ids` named `ids` |
    | `wrong-output-shape.tflite` | output `[1, L, 128]` |
    | `wrong-input-type.tflite` | float32 ids |
    | `three-inputs.tflite` | a third input, `token_type_ids` |
    | `rank3-input.tflite` | `input_ids` shaped `[1, 1, L]` |
    | `wrong-output-name.tflite` | output named `hidden` |
    | `wrong-output-type.tflite` | output float16 |
    | `two-outputs.tflite` | a second output |
    | `batch-2.tflite` | `input_ids` shaped `[2, L]` |
    | `mask-length.tflite` | `attention_mask` shorter than `input_ids` |
    | `bad-signature-subgraph.tflite` | a signature's subgraph index past the model's subgraphs |
    | `bad-signature-input.tflite` | a signature's `input_ids` tensor index past the subgraph's tensors |
    | `bad-signature-output.tflite` | a signature's output tensor index past the subgraph's tensors |
    | `buffer-outside.tflite` | one buffer's `offset` set (B.2.1, X4) |
    | `custom-options-outside.tflite` | one operator's `large_custom_options_offset` set (B.2.1, X4) |
    | `external-buffer.tflite` | one tensor's `external_buffer` set (B.2.1, X4) |
    | `no-subgraph.tflite` | the model has no subgraph (B.2.1) |
    | `wrong-version.tflite` | the model's schema version is not the pinned runtime's: the interpreter's build fails (B.2.1) |
    | `unknown-custom-op.tflite` | one operator names a custom op nothing registers: allocation fails (B.2.2) |
    | `short-output.tflite` | output declared `[1, L, 384]`, allocated smaller by its kernel |
    | `unallocated-output.tflite` | output declared `[1, L, 384]`, with no data after allocation: it is the output of an op after a `RESHAPE` whose shape is computed from a model input |
    | `truncated.tflite` | a valid toy fixture cut short: the verifying load refuses it (B.2.1) |

    - Where they live: `tools/internal/vecembed/testdata/refused/`, outside `native/`, so they are not in the
      helper's digest. `.gitattributes` gains `*.tflite binary`, so no checkout rewrites their bytes.
    - Each but `no-subgraph.tflite` is a toy module of two or three layers and a few KB; all are produced by `convert/fixtures.py` in the convert job inside its
      gVisor container (A.1, K2) and uploaded as `refused-fixtures-a`; Part B commits A.3's run's `convert-a` set,
      the run that also made the released model; `truncated.tflite` is cut from one of them. A `README.md` beside
      them names the run that built them (its commit and run id), each file's sha256, and for `truncated.tflite` the
      fixture it was cut from and the byte count kept (`head -c`); the test checks those sha256 values. These files
      come from inside the conversion container and are parsed outside it, so they carry K2's crafted-file residue,
      accepted (X1); the README says so. A fixture that does not break exactly its property is fixed in `fixtures.py` by a PR, whose
      `pull_request` run builds the set without a release job; Part B commits that run's set, and the README names
      that run instead.
    - The three X4 fixtures are a valid toy with that one field set to a small valid value, and nothing else changed. They are refused before the interpreter is built.
    - The structural fixtures are refused before allocation (B.2.3), so each stderr line names its property, never a
      TFLite allocation message. `short-output.tflite` is refused after allocation and before the plan check: its last
      layer is 128 wide under a declared width of 384. `unallocated-output.tflite` is refused at the same step. That the
      pinned runtime allocates both, and that `fixtures.py`'s
      bindings can write each fixture here, is unmeasured until the convert job runs (U16).
    - The test copies the built helper and one fixture, as `gte-small.int8.tflite`, into a temp directory and sets
      `t.Setenv("NATIVE_HELPER_DIR", tempdir)`: `Locate` looks only there when it is set (`client.go:186-198`), the
      child inherits `os.Environ()` (`client.go:476`), and `main.cpp:160-164` tries `$NATIVE_HELPER_DIR/<model>`
      first, so the child loads the fixture and never the real model native-run's directory holds.
  - `TestTheDelegateKnobIsRefused`: the XNNPACK-plan refusal is exercised by `NATIVE_HELPER_TEST_NO_DELEGATE=1`
    (B.2.1), set by the test with `t.Setenv`.
    With it, the helper builds its interpreter with `BuiltinOpResolverWithoutDefaultDelegates` (B.2.1, verified at
    the pinned LiteRT commit), so no XNNPACK delegate is applied. The helper must refuse, naming the first op left
    outside the delegate (F-a).
  - `TestTheReleaseExpectsTheRealModel` (`scripts/releaseassets`): `ExportPins` and `ExpectedDist` on the checkout's
    real `native/` tree. A FEOV dist must expect exactly `gte-small.int8.tflite` for every target, pinned to
    `native/feov-embed/PINS.txt`'s sha256. Today's dist tests are fixture-only (`dist_test.go:152-216`).
- **Fixture-only per-arch tests** are unchanged in Part B and are #2010's (K3):
  - `nativesrc_test.go:52-54`, `:183-201`
  - `dist_test.go:152-216`
  - `doctor/native_fix_test.go:21-40` and its six tests
  - `client_test.go:248-282`
- **Comments and docs:**
  - `vecembed.go:71-74`: the target stays in the id because XNNPACK's kernels differ per ISA, not because exports
    differ.
  - `vecembed/cpu_test.go:14-16`: XNNPACK's kernels, not ONNX Runtime's.
  - `scripts/installshape/release_test.go:6-9`: LiteRT.
  - `docs/c-stack.md`, swept whole against Part B: `:3` adds the LiteRT stack;
    `:7`, "Pinned sources and toolchain (zig, cmake), each by sha256", states the grammar's two kinds, sources pinned
    by sha256 and sources pinned by commit (`git` records, B.3); the "Build
    for one target" row (`:8`) and the build paragraph (`:14`) name `native/feov-embed/build.sh` (K9);
    the Windows row (`:19`, `*-windows-gnu`) states that `feov-embed` builds with MSVC on the target's runner; `:32`
    (which `.tbd` stubs `native/build.sh` writes) follows B.1's deletions and K9's move of the CoreFoundation shim;
    `:42` ("each workaround in `native/build.sh`") names both scripts.
  - `docs/local-development.md:110` (at `e092bb4b0`): the helper list names `feov-embed` beside `feov-ocr`, and the
    tool list gains `git` and `c++` (B.1). `python3` stays in it: `feov-ocr`'s build runs it (`build.sh:481`) after B.1
    deletes the flatbuffers wheel and ONNX Runtime's `build.py` calls; "Each `ASSETS` export" stays true of Part B's
    per-arch line and of #2010's one-name line.
  - `plans/README.md:28-29`: rows.
  - `plans/native-helpers.md`: a status line naming this plan as superseding Part 3's engine, F3's `feov-embed`
    extras, F10's two exports, L2, S5's values (`:78`, by K4's ruling) and S6's single bar (`:82`, by K5's
    per-class bar). Its body is not rewritten (`plans/README.md`: a plan is the record of what
    changed).
  - `plans/vector-search.md` is shipped and stays as written.
- **Residue, stated (F-f):** an in-place plugin directory (Antigravity's `~/.gemini/config/plugins/<plugin>/`) that
  took a FEOV release shipping `libexec/` on ONNX Runtime keeps `libexec/gte-small.int8.ort`, about 33.8 MB, after
  updating to Part B's release; nothing reads it, and #2010's prune removes it.
- **Outside the tree:**
  - The archived tarball in `~/.claude/scratch/onnxruntime-404/` stops being anything's input. Its note is folded and
    discarded once Part B merges.
  - `model-gte-small-v1`: K8.

### Consumer census

Each command was re-run on 2026-12-19 from the repository root on this branch, which has `origin/main` at
`878ccf883` merged in, so every non-plan line is main's. The script is `~/.claude/scratch/litert-plan/census.sh`; its
output is `~/.claude/scratch/litert-plan/r10/census-878.txt`, identical to the earlier runs' at `e092bb4b0` and `189ba8da9`, and it
follows verbatim **except the lines that name this plan file**, which are dropped because they move with every edit of
the plan. Against the 2026-12-10 run
at `0837cd89f` (`census-out-1210.txt`), three lines differ: #2012 removed the `hooks.yml` hit from the `onnx` count,
#2015 added `nativedigest/verify_test.go` to the model-name and `ASSETS` lists, and `plans/native-helpers.md`'s
`ops.config` hit moved from `:805` to `:807`. Every listed site was read; the disposition of each is in §III.B.1–B.8.

```
$ git grep -n -i onnx -- . ":!run-archive" ":!plans/historical" | cut -d: -f1 | sort | uniq -c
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
      1 plugins/frank-exchange-of-views/tools/devcmd/nativedigest/verify_test.go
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
plans/native-helpers.md:807:**The helper:** `native/feov-embed/` holds the ONNX Runtime reduced operator set (`ops.confi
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
plugins/frank-exchange-of-views/tools/devcmd/nativedigest/verify_test.go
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
    - `nativedigest/main_test.go:136-137`, `nativedigest/verify_test.go:65`, `realhelper_test.go:56,62`,
      `vecembed_test.go:298`;
    - `installhelpers_test.go`, which reads the real `ASSETS`.
  - Generic per-arch fixtures, UNCHANGED in Part B and #2010's (K3):
    - `nativedigest/main_test.go:155-156`, `client_test.go:251,257,273,282`;
    - `nativesrc_test.go`, `dist_test.go`, `doctor/native_fix_test.go`.
  - The plan hits are records.
- **Pause.** All six files are Part 0's (0.3), and they are #1903's additions. `gh pr diff 1903` touches seven files; the seventh
  is `scope_test.go`, whose three `""` arguments carry no name the pattern matches (`scope_test.go:87,112,117`).
- **`ops.config`.** `build.sh:221` and `:619` go with their regions; the plan hits are records.
- **`PINS.txt` readers.** A second command was needed, because the first one's pathspec missed the tools trees:
  `git grep -l 'PINS\.txt' -- scripts .github plugins ':!*.md'` lists 12 files:
  - `build.sh`, `nativedigest/main_test.go`, `nativehelper/client.go`, `digest_gen.go`;
  - `nativesrc.go`, `nativesrc_test.go`, `tessocr/engine_test.go`;
  - `scripts/check/gates.go`, `releaseassets/dist.go`, `dist_test.go`, `scripts/universe.sh`;
  - `nativedigest/verify_test.go` (#2015; `:83` writes an empty `PINS.txt` fixture).

  The grammar readers that learn the `git` record (B.3) are `nativesrc.go:129-149`, `dist.go:62-106` and
  `build.sh:79-108`, and the new shell reader in `native/feov-embed/build.sh`. A fourth reader, `build.sh:369-373`
  (`stack_pin`, the `feov-ocr` tarball lookup), reads only `feov-ocr`'s pins by field 2, and is UNCHANGED. The rest name the file, read
  `feov-ocr`'s pins or write a fixture, and are UNCHANGED.
- **`ASSETS` readers.** The ten sites in B.4 (`nativedigest -verify` is #2015's, read through `nativesrc.Assets`,
  so the grep finds it only by its test), plus tests and contract tests; all are UNCHANGED in Part B, whose line
  every reader parses, and are #2010's (K3):
  - `fetchbin_contract_test.go`, `installshape/release_test.go`, `staticproof/size_test.go`;
  - `scope_test.go`, `universetest/local_release_test.go`, `nativedigest/verify_test.go` (`:86` writes an empty
    `feov-ocr` `ASSETS` fixture, UNCHANGED; its real-tree case is B.8's);
  - `releaseassets.go`'s `FindHelpers`, the helper predicate, which is UNCHANGED.
- **`ModelID`.** UNCHANGED: the digest re-keys every one. Only the comment at `vecembed.go:71-74` changes (B.8). The
  sites:
  - producer: `vecembed.go:75-77`;
  - users: `sourcevectors.go:88-118` and `:390-434`;
  - comparer: `hybridsearch/cache.go:146-176`.
- **Sites the greps above do not reach**, found by reading:
  - `.github/actions/install-helpers/action.yml:36-66`: reads `nativedigest -assets` output and not the string
    `ASSETS`. UNCHANGED in Part B; #2010's (K3).
  - `native/frame/frame.h:12` and `nativehelper/frame.go:27`: the handshake contract. MODIFY (B.2.0): the digest
    alone, protocol version 2.
  - `scripts/staticproof/main.go:20`: the flag help names `feov-embed`. UNCHANGED.
  - `vecembed/vecembedtest/fake.go`: the fake embedder; it reports a `ModelID` and no engine. UNCHANGED.
  - `nativehelper/testdata/fakehelper/main.go`: the fake helper, which has no mode that writes to stderr and exits
    before the handshake. MODIFY in Part 0 (0.1).
  - `internal/setup/run.go:457-483`: `helperPreflightDetail` drops `Stderr`. MODIFY in Part 0 (0.1).
  - `scripts/internal/staticproof/staticproof.go:77-79`: the Mach-O figure "232 (feov-embed)". Re-measured (B.6).
  - `fetchcache.go:867`, `pageread.go:536`, `readscanned.go:234`: the prewarm spawns (R12, F-b). UNCHANGED.
- **OCR identity coupling** is not a grep: `nativesrc.go:65-67` with `tessocr.go:68-75`. Line 1 of the 65 goldens
  changes (K9).
- The full census, one row per site with its line range, is `~/.claude/scratch/litert-plan/census.md`. It is a
  read-only sweep made for this plan, and its ranges were checked against the tree.

**Every prose or code statement of S5's and S6's values and their source in `vecembed`** (added 2026-12-10; lines
cut at 150 characters):

```
$ git grep -I -n -E "0\.984|0\.966|\bS5\b|\bS6\b|MeetsS[56]|vector-search\.md|s6ChunksPerS|s6ColdQuery|s5M|HasAVX512F|chunks a second|1\.5 s" -- plugins/frank-exchange-of-views/tools/internal/vecembed/ | cut -c1-150
plugins/frank-exchange-of-views/tools/internal/vecembed/cpu_test.go:15:// Runtime's kernels dispatch on, for the S5 and S6 lines: two runners of one i
plugins/frank-exchange-of-views/tools/internal/vecembed/cpu_test.go:75:		add("avx512f", cpu.X86.HasAVX512F)
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:27:// The S5 and S6 bars (plans/vector-search.md §I.4, G2 and G3).
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:29:	s5MeanCosine = 0.984
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:30:	s5MinCosine  = 0.966
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:31:	s6ChunksPerS = 5.0
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:32:	s6ColdQuery  = 1500 * time.Millisecond
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:35:// s6Targets are the targets S6 holds to its bars; the others report the
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:67:// TestEmbedFidelityMeetsS5: the helper's embeddings of the 300 referenc
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:68:// FP32 gte-small's (ref_gte.npy): mean cosine at least 0.984, min at le
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:69:func TestEmbedFidelityMeetsS5(t *testing.T) {
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:91:	t.Logf("S5 target=%s n=%d mean=%.6f min=%.6f min_text=%d bar_mean=%.3f 
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:92:	if mean < s5MeanCosine {
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:93:		t.Errorf("mean cosine %.6f, under %.3f", mean, s5MeanCosine)
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:95:	if lo < s5MinCosine {
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:96:		t.Errorf("min cosine %.6f (text %d), under %.3f", lo, at, s5MinCosine)
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:100:// TestEmbedSpeedMeetsS6: a cold query (spawn, handshake with the model
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:101:// embed) takes at most 1.5 s, and the 100 chunks of len200.jsonl embed
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:104:func TestEmbedSpeedMeetsS6(t *testing.T) {
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:124:	t.Logf("S6 target=%s chunks=%d secs=%.2f chunks_per_s=%.2f cold_query_
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:125:		target(), len(chunks), d.Seconds(), rate, cold.Milliseconds(), held, 
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:129:	if rate < s6ChunksPerS {
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:130:		t.Errorf("%.2f chunks/s, under %.1f", rate, s6ChunksPerS)
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:132:	if cold > s6ColdQuery {
plugins/frank-exchange-of-views/tools/internal/vecembed/realhelper_test.go:133:		t.Errorf("a cold query took %s, over %s", cold.Round(time.Millisecond
plugins/frank-exchange-of-views/tools/internal/vecembed/testdata/README.md:14:unchanged; plans/vector-search.md's S5 bar (mean ≥ 0.984, min ≥ 0.966) w
```

- MODIFY under K4 (B.8): `realhelper_test.go:27`, `:29-30`, `:67-68`; `testdata/README.md:14`.
- MODIFY under K5's ruling (B.8): `realhelper_test.go:31`, `:124-125`, `:129-130`, and the doc comment `:100-103`. `cpu_test.go:75` is read, not changed.
- MODIFY as text (B.8): `cpu_test.go:15` ("ONNX Runtime's kernels"); `realhelper_test.go:100` and `:139` ("session",
  ONNX Runtime's term for the loaded model), found by the command below.

```
$ git grep -n -i -E '\bsession\b|operator set|minimal build' -- plugins/frank-exchange-of-views/tools/internal/vecembed plugins/frank-exchange-of-views/tools/internal/nativehelper plugins/frank-exchange-of-views/native docs
```

  Its engine hits: `native/build.sh:282` and `:639` (ONNX Runtime's `core/session` headers; deleted with their regions,
  B.1), `main.cpp:4` (rewritten, B.2), `ops.config:1` (deleted), `realhelper_test.go:100` and `:139` (above). The rest
  are `docs/local-development.md`, `docs/setup-script.md` and `docs/commit-signing.md` on agent sessions, and
  `vecembed/vocab.txt:5220`, a token; UNCHANGED.
- UNCHANGED: `:32` and `:132-133` (the cold-query bar, 1.5 s, which this plan keeps), `:35` (`s6Targets`), `:69` and
  `:104` (the test names), `:91-96` (the S5 log line and comparisons read the constants).

## IV. Risk & Mitigation

Each risk is graded likelihood × impact × complexity to mitigate (L × I × C), each High, Medium or Low. C grades the
mitigation the row names, or, where the row accepts a residue, what removing it would take. Each step in §III that
mitigates a risk names its row.

| # | Risk | L × I × C | Mitigation |
|---|---|---|---|
| R1 | **S6 goes red on linux-amd64 whenever the runner draws an AVX2-only CPU** (EPYC 7763), which GitHub's pool serves. The static build measured 4.83 there (windows-amd64), under 5.0; the 5.4–5.6 in bench2 was the PyPI wheel's. S6 is must-pass, so a single 5.0 bar would block a release on a draw. Users on such CPUs get about 0.68× the ONNX helper's 7.1 | H × M × L | K5's ruling: a bar per CPU class, the AVX2-only one 4.3 (gblock, 2026-12-23), 0.9× the static helper's 4.83 on an AVX2-only EPYC 7763, set before any linux-amd64 leg drew an AVX2-only part; one then did (EPYC 7763, 5.63, run 51297378691), and an AVX2-only EPYC 7B13 measured 5.52–5.56. That bar rests on three measurements on two CPU models, so a slower machine of the class may still go red; the drawn CPU is in every S6 log line (`cpuDesc`) |
| R2 | Cold start with 8 eagerly allocated, XNNPACK-packed signatures exceeds the 1.5 s cold query. Under the per-call shape every query is cold; projected about 0.5 s from the parts (§I.2), never measured whole | M × M × M | §V.3 measures it before Part B leaves draft; F-b's ruling: eager ships, and lazy per-signature delegation returns to gblock only if §V.3 fails |
| R3 | **Code execution by a compromised PyPI or Hugging Face input** on a runner of this repository during the PyPI supply-chain incident, whose scope is not established here: a stolen token, a forged release, or a tampered model | L × H × H | K2's ruling (A.0, A.1): the inputs are downloaded as wheels, with no install, on a runner whose egress Harden-Runner blocks to an allowlist; the conversion runs inside a `runsc` container with `--network=none`, its inputs mounted read-only, so an input's code runs with no network behind gVisor's syscall boundary; read-only `contents` token, no secrets, `persist-credentials: false`; the release is created by a separate job that runs no Python and checks the file's sha256 against the conversion and every probe leg; Harden-Runner, `runsc` and the base image are themselves third-party inputs pinned by commit sha, sha512 and digest; the two hash locks and HF sha256 pin every input to the bytes the indexes serve when the locks are written (that these are the bench's bytes is an inference); `fence.py` holds every locked file to an upload before 2026-11-16, torch's own wheel by the PyTorch index's date and every other by PyPI's, and refuses on a failed lookup or a missing date (K2, X3, X5); a committed test drives its refusals and `tally.py`'s (X6); the verifying flatbuffer load refuses a structurally malformed file, and checks no tensor sizes or op semantics (B.2.1, §V.1). **Not mitigated:** a targeted weight change that keeps the 300 reference texts within S5's bar passes S5 and every check here. S5 measures broad fidelity, not integrity; that residue is stated in K2. A crafted file is R16 |
| R4 | One of 16 upstream sources disappears, as onnxruntime did: 12 commit-pinned repositories, plus pthreadpool, FP16, OouraFFT and ARM_NEON_2_x86_SSE fetched at configure (§II.1) | L × H × L | Fetch by commit or hash, so content cannot be swapped; K6's ruled mirror, later, covers all 16 (#2009), and two of them already come from Google's TensorFlow mirror; CI's helper cache (F11/F13) carries main between releases, but a tag reads no cache (F2) |
| R5 | The merged model was never run on Windows (U1) | M × M × L | A.2 runs it on all five before the release is created; native-run runs it again on every leg |
| R6 | Two conversions differ, so the model cannot be rebuilt and the one-time release is load-bearing | H × L × H | F10's pattern: sha256 pinned, tag matches no trigger, never re-tagged; a deleted release fails native-build's download loudly (as `plans/native-helpers.md` R12) |
| R7 | A builtin fallback (delegate not applied, or a new op XNNPACK refuses) runs silently slower with different numerics | M × M × L | E5's startup refusal at F-a's grain (or an allocation failure, refused with its reason, B.2.2); the knob test (B.8). Where the refusal surfaces: a search returns it (`reportsearch.go:60-63`; `SearchSourceHybrid` and `SearchCrossSourcesHybrid` return the error), `setup` prints it (0.1), and a universe build dies with it (B.4); the three prewarm sites swallow it, as they swallow any embedder error today (`fetchcache/sourcevectors.go:126-132`), so each prewarm pays a refused spawn quietly |
| R7a | XNNPACK leaves a heavy op outside its delegate on a user CPU CI never drew, so F-a's check refuses vector search there | L × M × M | F-a's ruled check is property-level, not the exact plan, so a different partition of the light ops passes; the refusal names the op, and `setup` prints it (0.1) |
| R8 | darwin-arm64 speed jitter, with rounds as low as 5.91 (`a_sigs_nonames`) and 6.31, on virtual M1 runners | M × L × L | S6's figure is one pass over the 100 chunks, with no median taken. A red there is re-run once on a quiet runner before it is believed (AGENTS.md: a red under load is unproven until reproduced) |
| R9 | Windows LiteRT legs (25–27 min) and the release's wait grow | M × L × L | `timeout-minutes: 75` (Part 0, 0.2); F13's cache on main pushes; F2's uncached tag build is about 27 min against ONNX Runtime's 21–40 (40: run 50080722180) |
| R10 | The `build.sh` edit re-keys every cached OCR reading and all 65 goldens' line 1 | H × L × L | K9 limits it to once; native-run regenerates and compares per target (`plans/native-helpers.md` R9) |
| R11 | `git` or a host C++ compiler (`c++`, for the host `flatc`) is absent from a universe host or a runner image | L × M × L | `universe.sh`'s tool check fails naming it (B.1); runners carry both |
| R12 | Memory × concurrency. Each helper holds 257–303 MB with 8 signatures allocated, and `vecembed.Default()` spawns one per fetch prewarm (`fetchcache.go:867`, `pageread.go:536`, `readscanned.go:234`) and per search. N concurrent `feov-record` processes (parallel seats) hold up to N × 303 MB. A helper that refuses its model (R7) frees its memory at exit but is spawned again by every prewarm, which swallows the refusal | M × M × M | §V.3 measures RSS with 16 helpers at once and reports the total to gblock before Part B leaves draft; F-b's ruling moves to lazy per-signature allocation only if §V.3 fails |
| R13 | The startup refusal's reason is lost in `setup`'s preflight line, so a refused model reads as an unexplained crash | H × L × L | Part 0's `helperPreflightDetail` change and its test, which fails on main (0.1) |
| R14 | **A warm report search is slower**: about 507 ms projected against 424.8 ms measured, because every search spawns the helper and pays the model's hash, load and allocation of 8 signatures, and the 32-token query pads to L64 (30.2 ms against 12.7) | H × L × H | Accepted by gblock on 2026-12-10 (ruling 1). §V.9 measures it against 1.75.0 in the same rounds and reports it; F-b's lazy allocation could narrow it; #2007's persistent helper removes it |
| R15 | After Part B, an edit to `native/build.sh`, `native/PINS.txt`, `native/feov-embed/build.sh` or `native/feov-embed/PINS.txt` breaks only the probe's `--probe` link, and no job sees it until the next conversion | L × L × L | `native-build` builds the same toolchain and LiteRT library for the helper; the next conversion's probe legs fail loudly. Accepted by gblock (X2, 2026-12-17) |
| R16 | **A crafted model or fixture runs code where it is parsed.** A compromised conversion input writes a well-formed file that passes the runtime's checks and reaches a defect in a pinned LiteRT kernel: on every install, as the user, through the model; on the probe legs, the `native-run` and `feov-record` legs, the servercore container and developer machines, through the model or the fixtures (K2) | L × H × H | **Accepted by gblock (X1, 2026-12-17), narrowed by X4: the helper refuses a model that stores data outside the flatbuffer.** What bounds the rest is R3's pins, date fence and sandbox on the inputs, the checks in K2's table, and a `contents: read` token without secrets on the CI jobs that parse the files; what code in those jobs could write to caches and artifacts, a tag run's included, is not bounded (K2). `feov-record`'s save of the Go caches after it runs the model, on main's scheduled and dispatched runs, is accepted as it stands (X7, 2026-12-19). The helper keeps the full builtin op set, so any builtin kernel is reachable. Removing it takes a resolver cut to the model's ops and fixtures built outside the container, and still leaves the model's own kernels exposed |

## V. Verification Plan (the checklist)

Each check names what re-arms it.

1. **Part A: the sandbox, reproducibility and fidelity.**
   - **A.0 first (U15, U14).** Command: Part A's PR opened with its first commit, A.0's workflow; `gh pr checks <PR>`
     names the run of `model-gte-small-litert.yml`, and `gh run view <id> --log` is read. Expected, each read from the
     log:
     - Harden-Runner's audit-mode egress report for each job, every host listed with the step that reached it; each
       list is written into A.1's workflow as that job's allowlist;
     - under `egress-policy: block`, each job's steps succeeding and `curl https://example.com` failing;
     - the pinned point release's bucket path listing `gvisor.tar.zstd`, `gvisor.tar.bz2` and their `.sha512` files,
       and the fetched `gvisor.tar.zstd` matching the committed `gvisor.sha512`;
     - `docker info` listing `runsc`; `docker inspect --format '{{.HostConfig.Runtime}}'` on the conversion
       container reading `runsc`; gVisor's banner in `dmesg` inside it;
     - inside the `--network=none` container, resolving `pypi.org` failing and a TCP connect to `1.1.1.1:443`
       failing; the step exits non-zero if either succeeds.
     - Any miss stops Part A and goes to gblock with the log.
   - **A.1 and A.2.** Command: the PR's push that replaces A.0's jobs with A.1's runs the workflow without its
     `release` job; the run is named and read as above. Expected:
     - in each convert job, the same runtime and no-network assertions as A.0, run on the conversion container
       itself (`docker inspect` reads `runsc`; a resolve and a connect from inside fail) before the conversion
       starts;
     - two conversions' sha256 compared and reported (U3);
     - the probe on all five targets reporting fidelity ≥ K4's bar (mean 0.999, min 0.995);
     - 8 signatures, each passing F-a's property-level check, with the plan and the 6 builtin nodes' ops logged;
     - `VerifyAndBuildFromBuffer` accepting the merged file (U9);
     - the outside-data check passing on the merged file on every leg, read from each `result.json` (X4, U9);
     - the refused-model fixtures built, with their sha256 list, in `refused-fixtures-a` (U16);
     - the first Windows run of the merged file (U1);
     - each probe leg's job green, and red on any of the checks above that the probe or `tally.py` makes (F-e).
   - **The recipe's refusals (X6).** Job: `recipe-test` on the PR. Expected, read from its log: every case A.1 lists
     named and passed, none skipped, and the count of cases run. Then, once before Part A leaves draft and on scratch
     copies under `~/.claude/scratch/`, delete each refusal of `fence.py` and `tally.py` in turn and run the test
     against the copy: each deletion turns at least one case red, and a refusal no case misses gains one.
   - **The fence on the real indexes (K2, X3, X5).** `python3 -I -B convert/fence.py convert/requirements.lock
     convert/requirements-torch.lock`, read from the download job's log. Expected: exit 0; every entry with its upload
     time and the index that stated it, torch's `5a636357…` at 2026-09-30T19:47:44Z from the PyTorch index and its
     nine dependencies from PyPI; counts equal to the entries of the two locks. Then `fence.py --wheels` on the job's
     download directory exits 0. Any refusal stops the PR and goes to gblock.
   - **Known advisories (K2), reported, not a gate.** When the locks are written, every `name==version` in both is
     queried on OSV (`POST https://api.osv.dev/v1/querybatch`, as `~/.claude/scratch/litert-plan/r9/osvq.py` does for
     the bench's freeze). Expected: hits on setuptools and filelock only, as K2 records. The PR body states the count
     queried and every hit; a new one is dispositioned there.
   - **gVisor's pin (F-h).** Command: for the pinned point release, `curl` the bucket's
     `releases/release/<point release>/x86_64/gvisor.tar.zstd.sha512`, and `gh release download release-<point release>
     --repo google/gvisor -p SHA512SUMS -O -`. Expected: the bucket's value, the `gvisor-x86_64.tar.zstd` line of
     `SHA512SUMS` and the committed `convert/gvisor.sha512` are one value. Any disagreement stops Part A and goes to
     gblock. (Observed for `20261207.4` on 2026-12-15: the first two agree.)
   - **Before the push that adds the `release` job (A.1, K11):**
     - `gh api repos/ctoforaday/special-circumstances/environments/model-release --jq '.protection_rules'` shows a
       `required_reviewers` rule naming gblock;
     - CI's `qlty` check on the PR, which runs the `zizmor` plugin (`.qlty/qlty.toml:77-78`), reports zero
       `template-injection` and zero `unpinned-uses` findings on `model-gte-small-litert.yml`, read from the PR's
       checks; no local `zizmor` is installed. A green `qlty` says nothing about the two locks: its `osv-scanner` does
       not match their names (K2).
   - Also, read from the workflow file: the `permissions:` block reads `contents: read` and nothing else;
     `grep -n 'secrets\.' model-gte-small-litert.yml` finds no hit in any job that runs Python; every `uses:` names a
     40-hex commit; `grep -n 'sha512' model-gte-small-litert.yml` shows gVisor's archive compared with the committed
     `gvisor.sha512` and no fetch of the bucket's `.sha512`; the `release` job's `if:` admits only
     `workflow_dispatch` on `refs/heads/main`; the download job `needs:` `recipe-test`; no host step calls a pip other than the image's, and none runs `pip
     install`; every Python call runs with `-I -B`. The `release` job installs nothing, `needs:` the convert jobs and
     the probe legs, downloads `model-a` with `actions/download-artifact` at a commit of a release ≥ v4.1.7, refuses a
     directory holding anything but the one file, refuses unless all five `probe-sha-<target>` artifacts arrive, and
     refuses when any value differs from its own hash (A.3).
   - **The PR's own CI.** `go -C scripts run ./check` (§V.2) with `digest_gen.go` regenerated; `native-build` and
     `native-run` green on ONNX Runtime with the new digest; the four `release-fuzz` parts and `release-fuzz-tally`
     green on the final head (the `digest_gen.go` change re-arms them); CI's `qlty` and `actionlint` on the new
     workflow and Python files read from the PR's checks, not a local run; each probe leg's last step (A.1) green,
     so no recipe step wrote under `native/`.
   - **A.3, the release run.** Command: after the merge, `gh workflow run model-gte-small-litert.yml --ref main`;
     the run is read as above, gblock approves its `release` job in `model-release`, and
     `gh release view model-gte-small-litert-v1 --json assets,targetCommitish` shows one asset,
     `gte-small.int8.tflite`, on the run's `$GITHUB_SHA`, whose sha256 equals the five legs' values in the log.
   - What it does not prove: the fidelity run measures how far the model is from FP32 gte-small on 300 texts; it is
     not evidence that no weight was tampered with (K2's residue). The sandbox assertions prove where the conversion
     ran, not what it produced.
   - Re-armed by: any change under `convert/` (the recipe, either lock, `fence.py`, `test_recipe.py`, `hf.sha256`, `gvisor.sha512`),
     the workflow, the Harden-Runner or base image pins, or the Hugging Face revision. Not re-armed, after Part B, by
     `native/build.sh`, `native/PINS.txt`, `native/feov-embed/build.sh` or `native/feov-embed/PINS.txt`, which the
     probe build reads (B.1's accepted residue, X2).
2. **Local gates.**
   - Command: `go -C scripts run ./check`, after `unset $(env | grep -o '^FEOV_[A-Z_]*')`.
   - Expected: 0 failures, read from the fail count, not the exit code.
   - Covered: `TestNativeDigestMatchesSources`, `nativedigest -check`, `TestNoPinNamesMicrosoft`, staticproof's
     tests, and releaseassets' tests including `TestTheReleaseExpectsTheRealModel`. `fetch-bin.sh` is unchanged in
     Part B (K3 is #2010's).
   - Re-armed by: any file in Part A's or Part B's tree.
3. **Cold start (U2).**
   - Command: `TestEmbedSpeedMeetsS6` in native-run on the three S6 targets. Under the per-call shape this cold query
     is what every search and every prewarm pays.
   - Expected: cold query ≤ 1.5 s, logged with the target and CPU.
   - The cold query is measured before Part B leaves draft, by running native-run on the PR. A failure goes to gblock
     with the figures (F-b).
   - RSS × concurrency (R12, F-b) is not a native-run step. 16 helpers peak at about 4.1–4.8 GB on a shared 15 GB
     machine that has had OOM kills, so it runs under a `systemd-run --user --scope -p MemoryMax=6G` scope, after
     reading `MemAvailable`. On this linux-amd64 machine, with the PR's linux-amd64
     `feov-embed` and the pinned model from its `native-build` artifact (`gh run download`), start 16 helpers at once,
     the engine's configured seat concurrency (`CONCURRENT_AGENTS`, `scripts/universe.sh:105`), each handshaking and
     embedding one query, and record each one's peak RSS (`/usr/bin/time -v`), with the box's load and tenants noted.
     The total goes to gblock before Part B leaves draft.
   - Re-armed by: `main.cpp`'s load and allocate path, or the model.
4. **Every target, real helper, real model** (the driveable check on real data).
   - Job: `native-run` on the PR's head, all five legs plus the windows-amd64 servercore container (`hooks.yml:532-583`).
   - Expected: every `NATIVE_RUN_MUST_PASS` name passed, including the six #2012 restored. The step's must-pass check
     (`:456-490`, list read at `:471-473`) is the check.
   - The new real-helper tests (B.8, both on the must-pass list, B.7) pass on every leg and the servercore container:
     `TestEveryRefusedModelNamesItsReason` and `TestTheDelegateKnobIsRefused`. The setup preflight test builds the
     fake, so it runs in §V.2, not here.
   - U8, the static one-file model on linux-amd64 with AVX2 only:
     - Read the drawn CPU from each linux-amd64 S6 log line (`cpuDesc` lacks `avx512f`).
     - Until one linux-amd64 leg has drawn such a part, re-run native-run on the PR's head, at most 5 runs. If none
       draws one, U8 stays unmeasured, K5's AVX2-only bar cannot be set, Part B does not leave draft, and that goes
       to gblock with the drawn CPUs and windows-amd64's static figure.
     - Record that leg's chunks/s and cold query. K5's AVX2-only bar is about 0.9× that chunks/s, rounded down to
       one decimal, committed with the run id; native-run is then re-run, and the leg passes under it.
     - Outcome: six runs drew EPYC 9V74 and Xeon 6975P-C, none AVX2-only; gblock set the bar at 4.3 (K5). The
       final head's run 51297378691 drew an AVX2-only EPYC 7763: 5.63 chunks/s, cold query 369 ms, above the bar.
     - Re-measure (K5): read the same line from every later native-run of the PR whose linux-amd64 leg drew an
       AVX2-only part. A rate under the bar resets it to 0.9× the lowest logged, rounded down to one decimal, with every
       run id; native-run is re-run. The bar's comment states the number of measurements and their run ids. The
       windows-amd64 leg's S6 line, reported and not held, is recorded beside them when it draws one.
   - What it proves: S5 on 300 real texts against `ref_gte.npy`; S6 on 100 real 200-word chunks; the deadline at
     16 × 512 ids; the helper refusing, before it parses it, a model that is not its pin
     (`TestAModelThatIsNotThePinIsNotParsed`), and its SHA-256 agreeing with Go's (`TestTheModelIsHashedAsSHA256`).
   - Re-armed by: `native/**`, `internal/vecembed/**`, `internal/nativehelper/**`, `hooks.yml` (`releaseassets/native.go:74-87`).
5. **Release fuzz (AGENTS.md).**
   - The release sweeps run on a pull request that changes FEOV's `tools/`, `hooks/` or `debate.js`, or `hooks.yml`
     (`hooks.yml:1061-1064`). Part B changes `tools/internal/nativehelper/digest_gen.go` and `hooks.yml`, so the filter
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
   - Runs on this draft with every fork ruled (2026-12-15, 2026-12-17 and 2026-12-19), and again on any revision before gblock approves it.
   - Re-armed by: any edit to this plan.
9. **Warm search against the baseline (E8, R14, U13).** The accepted regression, measured.
   - Fixture: `run-archive/2026-11-12_is-91-prime-1838.tar.gz` (epoch 72), migrated twice in scratch: with FEOV
     1.75.0's `feov-migrate` for the baseline arm (as `feov-call-cost` did), and with Part B's own `feov-migrate` for
     Part B's arm, because Part B's binary refuses a record at another epoch (`requireThisEpoch`; main's is 86 at `878ccf883`). Each copy is
     read-only during the bench (events count and max id checked before and after).
   - Command: after `unset $(env | grep -o '^FEOV_[A-Z_]*')`, `~/.claude/scratch/feov-call-cost/harness/bench.py`'s
     `search_warm` arm on linux-amd64 for both binaries, interleaved in the same rounds: FEOV 1.75.0's
     `feov-record`, `feov-embed` and `gte-small.int8.ort`, copied on 2026-12-15 from the install cache into
     `~/.claude/scratch/litert-plan/baseline-1.75.0/` (the nightly update can prune the cache; the baseline is
     re-measured rather than read from the stored 424.8), and Part B's `feov-record` with its LiteRT `feov-embed`. 15 rounds, round 0 dropped, load1
     recorded per sample and a sample void above 8, other tenants listed (AGENTS.md "Timing").
   - Expected: both arms' median and p90 from the same rounds, and Part B's helper spawn-to-handshake split (U12's
     method). No bar:
     the projection is about 507 against 424.8 ms (§I.2), and the figures go to gblock whatever they are.
   - Re-armed by: `main.cpp`'s load and allocate path, the model, or `reportsearch.go`'s path.
10. **Release.**
    - The first FEOV tag after Part B runs the release job's `releaseassets -check` with the model in `$DIST`. Per
      F12 there is no dry run.
    - The tag is gblock's call.
11. **Part 0 (F-d).**
    - Command: `go -C scripts run ./check` on Part 0's branch, after `unset $(env | grep -o '^FEOV_[A-Z_]*')`.
      Expected: 0 failures, read from the fail count. It runs the new preflight test, which builds the fake helper in
      `"refuse-at-start"`; that test fails on main's `helperPreflightDetail` (run once against it before the fix).
    - `git grep -n -E 'NATIVE_HELPERS_PAUSED|EnvPaused|Unpaused|pausedList' -- scripts .github plugins` finds nothing.
    - CI on the PR's final head: `native-build` green with `timeout-minutes: 75` in `hooks.yml`; `actionlint` (CI's,
      not a local `qlty`); the four `release-fuzz` parts and `release-fuzz-tally` green (Part 0 changes `hooks.yml`
      and FEOV's `tools/`).
    - Re-armed by: `internal/setup/run.go`, the fake helper, `hooks.yml`'s native jobs, `releaseassets`.

### Unverified at the time of writing (each is a check above)

- **U1.** The one-file 36,159,384 B model has run on linux-amd64, linux-arm64 and darwin-arm64 only. Windows ran the
  50.9 MB unmerged form. Covered by §V.1 and §V.4.
- **U2.** Cold start with 8 eagerly allocated signatures against the 1.5 s bar was never measured. Covered by §V.3.
- **U3.** Conversion reproducibility: only one export of each form exists. Covered by §V.1.
- **U4.** windows-amd64's LiteRT DLL imports were not captured. Covered by §V.6.
- **U5.** Whether the release-fuzz path filter sees Part B is read from `hooks.yml:1061-1064`, not observed. Covered by
  §V.5.
- **U6.** LiteRT's configure-download lists were saved for linux-amd64 and windows-arm64 only (§II.1). linux-arm64,
  darwin-arm64 and windows-amd64 are inferred, not read. Whether the build can be fed all four so that it fetches
  nothing is unmeasured. Covered by §V.6.
- **U7.** The recipe change to named signature inputs and the probe's ids read from `hf_tokens_400.json` (A.1) are
  unmeasured. Covered by §V.1.
- **U8.** The static one-file model's speed on linux-amd64 with an AVX2-only CPU was never measured. The static 8-file
  build did 4.83 on windows-amd64 (EPYC 7763); the PyPI wheel did 5.4–5.6. Covered by §V.4 (K5).
- **U9.** `VerifyAndBuildFromBuffer` has never run on the merged file; the bench used `BuildFromFile`. Nor has that file been
  read for data stored outside the flatbuffer: only the form before the merge has (X4). Covered by §V.1.
- **U10.** The helper binary's size and darwin local-symbol count: only the bench probe was measured. Covered by §V.6.
- **U11.** Peak RSS with several helpers at once (R12). Covered by §V.3.
- **U12.** The 214 ms share of today's spawn attributed to the model's SHA-256 is inferred from a strace gap by
  source order (`~/.claude/scratch/feov-call-cost/RESULT.md`); no timer wraps the hash. The 229 ms in §I.2's
  projection scales that inference by file size. §V.9 measures the total it feeds directly; its split is taken as
  `feov-call-cost` took it (a seccomp strace of 10 warm searches, attributed by source order), so the hash's own
  share stays an inference.
- **U13.** The warm search on LiteRT under the per-call shape is projected from probe arms (about 507 ms), never
  measured. Covered by §V.9.
- **U14.** That Part A's PR, which adds the workflow file, runs it on its own `pull_request` events, and that a
  `workflow_dispatch` of it on main runs after the merge, are GitHub's documented behaviour, not yet observed for this
  file. Covered by §V.1: A.0's run is the first, and A.3's dispatch the second.
- **U15.** K2's mechanism on this repository's runners: `runsc` installing and running under Docker on
  `ubuntu-24.04`, `--network=none` holding under it, and Harden-Runner's block holding on the download step with the
  Hugging Face CDN hosts unknown until audited. Covered by A.0 and §V.1.
- **U16.** Whether `fixtures.py`'s schema bindings can write every fixture of B.8's, and whether the pinned runtime
  allocates `short-output.tflite` and `unallocated-output.tflite` without an error. Covered by §V.1 (the convert job builds the set) and §V.4 (the helper refuses each by
  its property).
