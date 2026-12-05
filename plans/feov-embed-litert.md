# `feov-embed` moves from ONNX Runtime to LiteRT

> STATUS: draft for gblock, 2026-12-05. gblock approved writing this plan on 2026-12-05; no code moves until he
> approves it. The forks in §I.4 are open and are his; every other choice here is the lead's, reversible, and
> disclosed. The plan-audit gate runs after the forks are ruled (§V.8), not before.
> Line numbers are against `origin/main` at `1ca13dc5d` unless a line says otherwise. The bench branches are read at
> `bench/litert-shrink` `e477c87e4` (which carries `bench/embed-static` `26eadd54f`) and `bench/embed-engines-2`.
> This plan amends `plans/native-helpers.md` (approved 2026-11-06): it replaces that plan's Part 3 engine, F10's
> per-arch exports, L2, and `feov-embed`'s share of F3. Everything else there (the frame protocol, provisioning,
> identity, the native jobs, F1–F20 otherwise) stands and is reused unchanged.

## I. Summary & Goals

### 1. Objective

`feov-embed` stops building ONNX Runtime and builds LiteRT (TensorFlow Lite's runtime with the XNNPACK delegate)
instead, from sources pinned by commit or sha256, none of them under `github.com/microsoft`. It loads one model file,
gte-small converted with dynamic-range int8 quantization into one `.tflite` holding 8 fixed-length signatures
(64, 128, …, 512 tokens), the same file on every target. With the engine replaced, CI builds `feov-embed` again, the
pause comes off, and a FEOV release can be tagged.

**Why now.** `github.com/microsoft/onnxruntime` has answered 404 since 2026-11-17. `feov-embed`'s only ONNX Runtime
source is `onnxruntime-1.31.1.tar.gz` from that repository (`native/feov-embed/PINS.txt:12`), so `native-build` cannot
fetch it. #1903 paused the helper (`.github/workflows/hooks.yml:36-42`, `NATIVE_HELPERS_PAUSED: feov-embed`), and a
release tag refuses while any helper is paused (`hooks.yml:39-40`: "A release tag still refuses while a helper is
listed: dist demands every helper"). The last FEOV release, `frank-exchange-of-views--v1.75.0` (2026-11-14), shipped
`feov-embed` and both ONNX exports as its own assets; no FEOV release has been possible since.

The Go side does not move. The frame op (`embed`, op 16), its arguments (int64 ids and an all-ones int64 mask per
text, exact length, at most 512 ids: `internal/vecembed/vecembed.go:16`, `:23`, and the request loop at
`vecembed.go:109-117`) and its result (384 float32, mean-pooled, L2-normalized) are unchanged. Everything that
changes is under `native/`, in the per-arch `ASSETS` machinery (fork K3), in `hooks.yml`'s native jobs, and in tests and
text that name ONNX Runtime or the `.ort` exports.

### 2. Why not something else (the value case)

The naive alternatives, and what this plan beats each by:

| | Wait for Microsoft | Fork-hosted ONNX Runtime source (draft #1898) | CTranslate2 int8 (Ruy) | **LiteRT int8 (this plan)** |
|---|---|---|---|---|
| Unblocks a FEOV release | when, and if, the repository returns: unknown after 18 days | yes | yes | yes |
| Source provenance | Microsoft's | a third party's copy; the loong64 fork fails the pin (`~/.claude/scratch/onnxruntime-404/CHECKPOINT.copy.md`) | OpenNMT, Google (ruy), pinned | Google (LiteRT, TensorFlow, XNNPACK, …), pinned by commit |
| Fidelity, mean / min (S5 is ≥ 0.984 / ≥ 0.966) | 0.98443 / 0.9656 on x64: at the S5 line (`embed-bench2/RESULT.md`) | same | 0.99966 / 0.9979 | **0.99958 / 0.9964** worst target |
| S6, 5 chunks/s on one thread | met (7.1 EPYC 7763; 5.9 N2; 5.9 M1) | same | **fails on all three S6 targets**: 4.57, 4.53, 4.98 (`embed-static/RESULT.md`, Final) | met: 27.21 Xeon 6975P-C, 7.80 Neoverse-N2, 9.11 M1 (8-file form); 14.90 EPYC 9V74, 7.79 N2, 8.57 M1 (the one-file form) |
| Static on all five targets under main's unchanged `Check("feov-embed")` | yes | yes | yes | **yes**, 3.6–6.5 MB against the 8 MiB bound |
| Model bytes | 33,844,232 per arch, two exports | same | 34,309,153 | **36,159,384, one file for every arch** |

**What it costs:**
- A new C++ dependency tree of 12 pinned repositories (LiteRT, TensorFlow and 10 dependencies: `bench/embedstatic/PINS.txt` on `e477c87e4`, records at lines 5–6 and 10–19; line 22 is CTranslate2, not part of this build), against ONNX
  Runtime's one tarball plus Boost.MP11 and a Python wheel. Each is one more repository that can vanish the way
  `onnxruntime` did (R4, fork K6).
- A conversion toolchain from PyPI (torch, litert-torch, ai-edge-quantizer, transformers) for the model, during an open
  supply-chain incident (R3, fork K2). ONNX Runtime's exports needed the same class of toolchain once; this plan
  pins it by hash, not only by version.
- **A speed regression on x64 without AVX-512.** LiteRT's int8 path does 5.4–5.6 chunks/s on an EPYC 7763 and on an
  EPYC 9V74 with AVX-512 hidden (`embed-bench2/RESULT.md`, debug run 47102259872), where ONNX Runtime did 7.1
  (`plans/native-helpers.md` S6). windows-amd64 on an EPYC 7763 measured 4.83 (`embed-static/RESULT.md`); it is not an
  S6 target. S6 still holds on that class, by 8–12% (R1, fork K5).
- Peak RSS of the one-file model with all 8 signatures allocated: 257 MB linux-amd64, 258 MB linux-arm64, 303 MB
  darwin-arm64 (`litert-shrink/runs/47553435758/tally/summary.md`). The ONNX Runtime helper's RSS was never measured,
  so this is a figure, not a comparison.

The value case is that the alternatives either do not unblock a release on a known date, rest on a copy of the
source whose provenance is the thing in question, or miss S6. LiteRT is the only measured engine that clears S5 and
S6 on every S6 target and builds static on all five, and it raises fidelity from the S5 floor to 0.9996.

### 3. Success criteria

S1–S10 of `plans/native-helpers.md` stand. This plan holds `feov-embed` to them on the new engine, and adds:

- **E1.** No pinned source, download or toolchain fetch in `feov-embed`'s build names `github.com/microsoft`;
  `TestNoPinNamesMicrosoft` (new, `nativesrc`) reads every `PINS.txt` record under `native/` and fails on one.
- **E2.** `feov-embed` passes `staticproof`'s `Check("feov-embed")` on all five targets in `native-build`, with the
  per-artifact allowlist narrowed to what LiteRT imports (§III.B.6).
- **E3.** S5 on every target, measured in `native-run` on the helper and the one model the release publishes. The bar
  is fork K4.
- **E4.** S6 on linux-amd64, linux-arm64 and darwin-arm64 in `native-run`: 5 chunks/s on `len200.jsonl` and a cold
  query within 1.5 s (`vecembed/realhelper_test.go:28-33`). The cold query on the one-file model is **unmeasured**
  (R2).
- **E5.** Every signature the helper serves runs through the XNNPACK delegate: at startup the helper refuses, by
  exiting with its reason on stderr before the handshake (Go reports `helper-crashed` with that stderr), a model in which any signature's execution plan is not the measured one delegate node plus
  builtin remainder (§III.B.2). A builtin fallback returns plausible vectors slowly; it must never pass silently.
- **E6.** `NATIVE_HELPERS_PAUSED` is empty or gone (fork K1), feov-embed's six tests are back in `NATIVE_RUN_MUST_PASS`,
  and the release job's `dist` step accepts a FEOV tag.
- **E7.** One model file, pinned by sha256 in `native/feov-embed/PINS.txt`; the conversion that produced it is
  recorded with every input pinned by hash (§III.A).
### 4. Open forks for gblock

Each fork is a question with the lead's recommendation first. None is decided here. The option wording is the
agent's.

- **K1. The pause mechanism (`NATIVE_HELPERS_PAUSED`, #1903): delete it, or keep it as a general tool?**
  - **Recommended: delete it** in the PR that unpauses `feov-embed` (Part B). With the list empty it is code that no
    configuration reaches: a `native-scope` filter, a `Require` skip, a `dist` refusal and their tests, all guarding an
    empty string. History holds it; an upstream that vanishes again is answered the way #1903 answered this one.
  - Keep it, emptied: one variable to set the next time a pinned upstream disappears (R4 makes that likelier: 12
    repositories instead of 3 downloads). Its tests keep running against a synthetic list.
- **K2. The conversion toolchain during the supply-chain incident: convert now with hash-pinned PyPI inputs, or wait?**
  - **Recommended: convert now**, every Python input pinned by sha256 (`pip install --require-hashes` against a lock
    written from the bench run's `pip freeze`), with the bench's `--uploaded-prior-to 2026-11-16T00:00:00Z` cutoff kept
    as a second fence, and the Hugging Face files checked against pinned sha256 values (`models.sh` today prints
    `model.safetensors`'s sha256 and checks nothing). The model is data: the helper never runs Python, and a tampered
    conversion that changes a weight shows in S5 against `ref_gte.npy`, which was computed before the incident. What
    S5 cannot see is a malformed flatbuffer aimed at the runtime's parser, which the helper's verifying load (§III.B.2)
    refuses.
  - Wait until the incident has a published scope. Releases stay blocked until then.
- **K3. The per-arch `ASSETS` grammar (L2), now that one file serves every arch: simplify it, or keep it?**
  - **Recommended: simplify.** `ASSETS` lines become `<installed name>` alone (installed name = release asset name),
    and `fetch-bin.sh`, `nativedigest`, `nativesrc`, `releaseassets` and `sc-doctor` lose the per-arch field and its
    tests. Nothing else uses the per-arch form (`feov-ocr`'s `ASSETS` is empty). Cost: `fetch-bin.sh` is generated into
    three plugins' `hooks/`, so the change reaches every plugin's hook script, re-arms the release fuzz path filter
    (§V.5), and needs the live harness tests only if hookcore's Antigravity paths move (they do not).
    - FEOV's own `fetch-bin.sh` ships in the same plugin version as its `ASSETS`, so the two always agree. The other
      reader is cross-plugin: `sc-doctor` (prosthetic-conscience) reads FEOV's installed `ASSETS`.
    - An installed older `sc-doctor` takes the line's `<GOARCH>=` field as the export (`doctor/main.go:142-150`), so an
      arch-less line gives it an empty export. It then cannot name or fetch the model for `--fix`.
    - The recommended option therefore needs a prosthetic-conscience release alongside the FEOV release that carries
      it; releases are gblock's call.
  - Keep the grammar and write `gte-small.int8.tflite amd64=gte-small.int8.tflite arm64=gte-small.int8.tflite`. Less
    churn now, and a per-arch mechanism with no per-arch user stays in five readers.
- **K4. S5's bar: keep 0.984 / 0.966, or raise it to the new engine's measured values?**
  - **Recommended: raise it to mean ≥ 0.999, min ≥ 0.995** (measured: 0.99958 mean on every target, worst min 0.9964 on
    windows-arm64). S5 was written as "the measured values" of the ONNX exports; kept at 0.984 it would pass a
    LiteRT build that lost 15 times its current error before saying anything.
  - Keep 0.984 / 0.966: the retrieval-quality result that justified 8-bit (SciFact, NFCorpus, 2026-11-04) was measured
    at that fidelity, so anything above it is already good enough for search.
- **K5. S6 on x64 without AVX-512: keep one bar, or hold S6 per CPU class?** GitHub's x64 runners do hand out
  AVX2-only parts. bench2's debug run 47102259872 drew an EPYC 7763 and an EPYC 9V74 with AVX-512 not exposed, and
  measured LiteRT int8 (8-file form) at 5.4–5.6 there. embed-static's windows-amd64 leg drew an EPYC 7763 and measured
  4.83. The one-file model has never run on that class (U8). `TestEmbedSpeedMeetsS6` returns to
  `NATIVE_RUN_MUST_PASS` (B.7), so on linux-amd64 an 8–12% margin over 5.0 on a CPU class the runner pool does serve
  is a release-blocking red whenever noise or the one-file form costs more than that margin.
  - **Recommended: keep 5.0 on every draw, and log the drawn CPU** (`cpuDesc()`, `vecembed/cpu_test.go:14-18`). A red
    on an AVX2-only draw is a true statement that users on such CPUs get under 5/s; the ONNX helper served them 7.1.
    It goes to gblock as a finding, not to a re-run. §V.4 measures the one-file model on such a draw before Part B
    leaves draft, by re-running native-run until linux-amd64 draws one, or on the windows-amd64 leg, which drew one
    in the bench.
  - Hold S6 per CPU class: 5.0 where AVX-512 is present, and a lower measured bar (about 4.5) where it is absent. This
    makes the regression a documented bar instead of a possible red.
- **K6. Upstream availability: mirror the 12 pinned sources, or accept the risk?**
  - **Recommended: accept now, mirror later if it recurs.** The sources are fetched by commit, so a mirror cannot
    substitute content; the risk is availability only, and a mirror is one more one-time release to maintain.
  - Mirror now: a one-time release on this repository holding a `git archive` tarball per pinned commit, each pinned
    by sha256 in `native/feov-embed/PINS.txt` in main's existing `<sha256> <file> <url>` grammar.
- **K7. Where the conversion recipe lives, and who runs it.** AGENTS.md: "Committed tooling is Go … never Node/`.mjs`";
  the converter is Python (litert-torch has no other front end).
  - **Recommended: the recipe stays off main, frozen at a tag.** The model's one-time release (as F10) is tagged on a
    commit of a `model/gte-small-litert` branch that holds exactly the recipe (`models.sh`, `shrink.py`, `idsio.py`,
    the hash lock, a `workflow_dispatch` workflow); the release notes name the commit, the run id and every input's
    sha256. main pins only the output's sha256 and URL. The recipe is reviewable at the tag, never rebuilt by a
    release, and never in the helper's source digest.
  - Commit the recipe under `native/feov-embed/model/` with a Python exemption to the Go-only rule, run by a
    `workflow_dispatch` job on main. It then enters the source digest (`nativedigest` hashes `native/<helper>/**`),
    so a comment edit to the recipe re-keys every cached vector.
  - Re-convert in every FEOV release. Only possible if two conversions are byte-identical, which is unmeasured
    (§III.A.2 measures it); if they are not, F10's reasoning holds for this model as it did for the ONNX exports.
- **K8. The old model release `model-gte-small-v1`: delete it once a LiteRT FEOV release ships, or leave it?**
  - **Recommended: delete it then.** Nothing reads it once Part B lands (FEOV 1.75.0 carries its own copies of both
    exports, so no published release depends on it), and a stale model release next to the new one invites a wrong
    pin. Deleting a release is irreversible and outward-facing, so it is listed as his.
  - Leave it: it costs nothing, and it is the provenance record of what 1.75.0 shipped.
- **K9. Where `feov-embed`'s build lives: split it out of `native/build.sh`, or edit it in place?** Every helper's
  digest covers `native/build.sh` and `native/PINS.txt` (`nativesrc/nativesrc.go:65-67`), and `tessocr.Identity()` carries
  `feov-ocr@<digest[:12]>` (`internal/tessocr/tessocr.go:68-75`). So any edit to `build.sh` moves `feov-ocr`'s
  identity, line 1 of all 65 corpus goldens (13 pages × 5 targets), and every cached OCR reading
  (`scripts/check/gates.go:335` says the same). Part B edits `build.sh` once either way, to delete ONNX Runtime.
  - **Recommended: split.** Part B moves the LiteRT build into `native/feov-embed/build.sh`. `native/build.sh` keeps
    the shared toolchain and dispatch, and it sources the helper's script. `nativesrc.Inputs` is unchanged: the new file
    is under `native/feov-embed/**`. The OCR goldens move once, in Part B. A later change to the LiteRT build recipe (a flag, a
    workaround, a new target fix) then leaves OCR untouched. In place, every such edit to `build.sh` re-reads every
    cached page. A pin bump in `native/feov-embed/PINS.txt` touches only `feov-embed` either way.
  - Edit in place. That is less structure, but every future `feov-embed` build-recipe change re-keys OCR.
  - Either way, Part B's goldens refresh in two passes, because `TestCorpusGoldens` is in `NATIVE_RUN_MUST_PASS`
    (`hooks.yml:404`):
    1. The PR's first `native-run` is red on `TestCorpusGoldens`, by design.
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
  `github.com/microsoft` URL. LiteRT's configure made 3–4 hash-checked downloads per target and 0 clones. The URLs
  of those downloads are not in the saved run summaries (§V.6, U6).

### 2. The model

- **Source.** `thenlper/gte-small` at Hugging Face revision `17e1f347d17fe144873b1201da91788898c639cd` (bench
  `models.sh:27`).
- **Conversion.** litert-torch 0.10.0 exports one module with 8 signatures, `L64` … `L512` (`shrink.py:139-145`).
  ai-edge-quantizer 0.10.1 applies `dynamic_wi8_afp32`: int8 per-channel weights, activations quantized at run time.
  The packages are pinned by version and by `--uploaded-prior-to 2026-11-16T00:00:00Z` (`models.sh:14`, `:34-35`), on
  torch 2.14.1 from the PyTorch CPU index.
- **Merge** (`shrink.py` `merge()`, `:51-127`). Three steps, none of which changes what a tensor holds:
  1. Identical buffers are stored once.
  2. Each shorter signature's position and token-type constants point into the 512 signature's buffer. These are 16
     float32 `[1,L,384]` constants, each a byte prefix of the 512 copy. The runtime reads only `required_bytes <=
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

## III. Proposed Changes (the spec)

Two parts, shipped in order. Part A has no code on main. Part B is one PR, because the helper swap, the deletions and
the unpause are one concept: until all three land, CI builds nothing and a tag refuses.

### Part A: the model, published once (fork K7 decides where the recipe lives; the steps below assume its recommendation)

1. **[NEW, off main] Recipe branch `model/gte-small-litert`.**
   - It is cut from `bench/litert-shrink` `e477c87e4` and keeps only `models.sh` (its `sigs` path),
     `shrink.py` (`sigs` and `merge`), `idsio.py` and a `workflow_dispatch` workflow on ubuntu-24.04.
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
   - It runs the bench probe on all five targets with the merged file: fidelity against `ref_gte.npy`, the
     per-signature execution plan, and on Windows the first run of the merged file (U1).
   - Byte-identical conversions reopen K7's third option. Different bytes confirm the one-time release.
3. **[NEW, outward-facing: run only after gblock approves the plan] Release `model-gte-small-litert-v1`.**
   - It is created with `gh release create --latest=false` on the recipe commit (F10's pattern) and holds one asset,
     `gte-small.int8.tflite`.
   - Its notes name the commit, the run id, the lock's sha256, the Hugging Face revision and each file's sha256, and
     the output's sha256.
   - Its tag matches no `*--v*` trigger.
   - It is never re-tagged. A new conversion is `-v2`.

### Part B: `feov-embed` on LiteRT (one PR)

```
plugins/frank-exchange-of-views/native/
  build.sh                     [MODIFY] delete every ONNX Runtime region (B.1); with K9, dispatch feov-embed to its own script
  feov-embed/build.sh          [NEW, if K9] the LiteRT build for the five targets (B.1)
  feov-embed/main.cpp          [MODIFY] LiteRT interpreter, signature per length, padding, delegate check (B.2)
  feov-embed/PINS.txt          [MODIFY] LiteRT sources and the one model (B.3)
  feov-embed/ASSETS            [MODIFY] one model (K3)
  feov-embed/ops.config        [DELETE] ONNX Runtime's reduced operator set; LiteRT registers the builtin resolver
plugins/frank-exchange-of-views/tools/internal/nativehelper/
  digest_gen.go                [REGENERATE] feov-embed's digest and asset; feov-ocr's digest too (K9)
  require.go                   [MODIFY if K1 = delete] EnvPaused and its skip go
tools/internal/tessocr/testdata/corpus/*/reading.*.golden   [REGENERATE] line 1 only, all 65 (K9)
scripts/releaseassets/         [MODIFY] pause removal (K1); ASSETS grammar (K3)
scripts/internal/staticproof/  [MODIFY] feov-embed's PE allowlist and size comment (B.6)
.github/workflows/hooks.yml    [MODIFY] unpause, MUST_PASS, native-build timeout (B.7)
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

The frame protocol, op 16, argument checks (`:238-258`), SHA-256 of the model bytes (`:38-106`), pooling (`:313-332`),
normalization (`:333-339`) and `serve(DIGEST, {model_sha}, handler)` (`:345`) are unchanged. The engine around them
changes:

1. **Load.**
   - Read `gte-small.int8.tflite` (renamed in `:157-185`) and hash it, as today.
   - Build with `tflite::FlatBufferModel::VerifyAndBuildFromBuffer`: the flatbuffer verifier refuses a malformed file
     before the interpreter reads it.
   - Then `InterpreterBuilder(model, BuiltinOpResolver)`, `SetNumThreads(1)`.
2. **Allocate through the interpreter, once, for every signature.** `Interpreter::AllocateTensors()` applies the
   default XNNPACK delegate to every subgraph; `SignatureRunner::AllocateTensors` does not (`probe.cpp:89-91`). Then
   take one `SignatureRunner` per signature.
   - Eager allocation is what was measured: RSS 257–303 MB.
   - Its startup cost against S6's 1.5 s cold query is unmeasured (U2). If the cold query fails, the fallback is
     lazy per-signature delegation, which is a design change: back to gblock with numbers.
3. **At startup, refuse a model that is not the measured one: write the reason to stderr and exit non-zero before
   answering the handshake** (E5). For each signature:
   - exactly two inputs, named `input_ids` and `attention_mask`, rank 2, shape `[1, L]`, type int32 or int64;
   - one output, `last_hidden_state`, float32 `[1, L, 384]`;
   - the signature lengths L, read from the input tensors' dims, never parsed from the key string, form a strictly
     increasing set whose largest is 512 = `MaxIDs`;
   - the subgraph's execution plan holds exactly one XNNPACK delegate node and 6 builtin nodes. This is what every
     bench run logged for all 8 lengths: on all five targets for the 8-file form (`embed-static/RESULT.md`, grid,
     "backend"), and on the three measured targets for the one-file form (`litert-shrink/RESULT.md`: "1 XNNPACK + 6
     builtin of 672 nodes").

   Go reports the exit as `helper-crashed` on the handshake op, carrying the exit status and the stderr tail. The
   frame read that finds the stream ended reaps the process and returns `ErrCrashed` with `Exit` and `Stderr`
   (`nativehelper/client.go:405-412`; `errors.go:17-18`). The reason reaches the caller by name. It never comes back
   as an empty or degraded result.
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
- Part B narrows the case to exactly what both Windows legs' `dumpbin /dependents` show. `TestTheEmbedAllowlistIsItsOwn`
  (`allowlist_test.go:29-44`) follows the list, and the package doc (`staticproof.go:1-11`) follows it too. An admitted
  DLL that nothing imports is an allowance nobody checks.
- The size bound stays 8 MiB (`staticproof.go:29`). The largest LiteRT build measured is 6,501,744 B on
  linux-amd64, a ratio of 1.29. The comment's figures (`:23-27`) become LiteRT's.

#### B.7 Workflow (`.github/workflows/hooks.yml`)

- **Pause:** `:36-42` per K1.
- **`NATIVE_RUN_MUST_PASS`** (`:397-412`) gets back the six names #1903 removed:
  - `TestEmbedWithBuiltHelper`
  - `TestTokenizerParity400`
  - `TestEmbedFidelityMeetsS5`
  - `TestEmbedSpeedMeetsS6`
  - `TestEveryEmbedOpFitsTheDeadline`
  - `TestEmbedLoadsTheExportForItsArch`, under its new name (B.8)

  `TestEveryMustPassNameIsATest` (`releaseassets/native_test.go:98-123`) guards the names.
- **`native-build`** (`:311-386`) gets `timeout-minutes: 75` (B.1). Its steps are unchanged.
- **`native-run`, `native-fuzz`, `release`:** unchanged in shape.
  - The release download merges every `native-*` artifact (`:2195-2201`). Every `feov-embed` leg ships the same
    model file, so the merge overwrites identical bytes.
  - `releaseassets -check` (`:2207`) then sha-checks it against the pin.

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
  - Helper-start refusals (E5): a model with a signature missing `attention_mask`, and one with an out-of-order
    length. Each must exit before the handshake with its reason on stderr. They run in `native-run` against fixtures
    built by the recipe branch's tooling and committed as testdata: two small `.tflite` files of a toy module, sha
    pinned.
  - The XNNPACK-plan refusal is exercised by an environment knob only a test sets, which disables the default
    delegate (`TfLiteXNNPackDelegate` off). The helper must refuse.
- **Fixture-only per-arch tests** follow K3:
  - `nativesrc_test.go:52-54`, `:183-201`
  - `dist_test.go:152-216`
  - `doctor/native_fix_test.go:21-40` and its six tests
  - `client_test.go:248-282`

  Under keep, they stay as generic reader tests.
- **Comments and docs:**
  - `vecembed.go:71-74`: the target stays in the id because XNNPACK's kernels differ per ISA, not because exports
    differ.
  - `vecembed/cpu_test.go:14-16`: XNNPACK.
  - `scripts/installshape/release_test.go:6-9`: LiteRT.
  - `docs/c-stack.md:3`: add the LiteRT stack.
  - `docs/local-development.md:110`: name `feov-embed` and `git`.
  - `plans/README.md:28-29`: rows.
  - `plans/native-helpers.md`: a status line naming this plan as superseding Part 3's engine, F3's `feov-embed`
    extras, F10's two exports and L2. Its body is not rewritten (`plans/README.md`: a plan is the record of what
    changed).
  - `plans/vector-search.md` is shipped and stays as written.
- **Outside the tree:**
  - Close draft #1898 (the fork-hosted ONNX Runtime source), pointing at this plan.
  - The archived tarball in `~/.claude/scratch/onnxruntime-404/` stops being anything's input. Its note is folded and
    discarded once Part B merges.
  - `model-gte-small-v1`: K8.

### Consumer census

Each command was run from the repository root on this branch (`plan/feov-embed-litert`, based on `1ca13dc5d`), so the
plan's own lines appear and are excluded from the dispositions. The script is
`~/.claude/scratch/litert-plan/census.sh`, and its output follows verbatim. Every listed site was read; the
disposition of each is in §III.B.1–B.8.

```
$ git grep -n -i onnx -- . ":!run-archive" ":!plans/historical" | cut -d: -f1 | sort | uniq -c
      1 .github/workflows/hooks.yml
      3 plans/README.md
     35 plans/feov-embed-litert.md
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
     15 plans/feov-embed-litert.md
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
plans/feov-embed-litert.md:292:  feov-embed/ops.config        [DELETE] ONNX Runtime's reduced operator set; LiteRT regis
plans/feov-embed-litert.md:519:| ONNX text | `git grep -n -i 'onnx' -- . ':!run-archive' ':!plans/historical'` | 83 line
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
- **OCR identity coupling** is not a grep: `nativesrc.go:65-67` with `tessocr.go:68-75`. Line 1 of the 65 goldens
  changes (K9).
- The full census, one row per site with its line range, is `~/.claude/scratch/litert-plan/census.md`. It is a
  read-only sweep made for this plan, and its ranges were checked against the tree.

## IV. Risk & Mitigation

L × I is likelihood × impact.

| # | Risk | L × I | Mitigation |
|---|---|---|---|
| R1 | S6 goes red on an AVX2-only x64 draw, which GitHub's pool does serve (EPYC 7763), where LiteRT's 8-file form did 5.4–5.6 against 5.0 and the one-file form is unmeasured (U8). It blocks a release, because S6 is must-pass. Users on such CPUs get about 0.75× the ONNX helper's speed | H × M | K5 decides keep-one-bar or per-class; §V.4 measures the one-file form on such a draw before Part B leaves draft; the drawn CPU is in every S6 log line (`cpuDesc`) |
| R2 | Cold start with 8 eagerly allocated, XNNPACK-packed signatures exceeds the 1.5 s cold query | M × M | §V.3 measures it before Part B merges; lazy per-signature delegation is the named fallback, ruled by gblock (B.2.2) |
| R3 | A tampered PyPI or Hugging Face input alters the model during the open incident | L × H | Hash lock and HF sha256 (K2, A.1); S5 against the pre-incident `ref_gte.npy` on every target; the verifying flatbuffer load (B.2.1) |
| R4 | One of 12 upstream repositories disappears, as onnxruntime did | L × H | Fetch by commit, so content cannot be swapped; K6 (mirror) as the response; CI's helper cache (F11/F13) carries main between releases, but a tag reads no cache (F2) |
| R5 | The merged model was never run on Windows (U1) | M × M | A.2 runs it on all five before the release is created; native-run runs it again on every leg |
| R6 | Two conversions differ, so the model cannot be rebuilt and the one-time release is load-bearing | H × L | F10's pattern: sha256 pinned, tag matches no trigger, never re-tagged; a deleted release fails native-build's download loudly (as `plans/native-helpers.md` R12) |
| R7 | A builtin fallback (delegate not applied, or a new op XNNPACK refuses) runs silently slower with different numerics | M × M | E5 startup refusal on the exact plan shape; the knob test (B.8) |
| R8 | darwin-arm64 speed jitter, with rounds as low as 5.91 (`a_sigs_nonames`) and 6.31, on virtual M1 runners | M × L | The median of the 100-chunk run is the S6 figure. A red there is re-run once on a quiet runner before it is believed (AGENTS.md: a red under load is unproven until reproduced) |
| R9 | Windows LiteRT legs (25–27 min) and the release's wait grow | M × L | `timeout-minutes: 75` (B.1); F13's cache on main pushes; F2's uncached tag build is about 27 min against ONNX Runtime's 22–31 |
| R10 | The `build.sh` edit re-keys every cached OCR reading and all 65 goldens' line 1 | H × L | K9 limits it to once; native-run regenerates and compares per target (`plans/native-helpers.md` R9) |
| R11 | `git` is absent from a universe host or a runner image | L × M | `universe.sh`'s tool check fails naming it (B.1); runners carry git |

## V. Verification Plan (the checklist)

Each check names what re-arms it.

1. **Part A, reproducibility and fidelity.**
   - Command: the recipe branch's workflow, `gh workflow run model-gte-small-litert.yml --ref model/gte-small-litert`.
   - Expected:
     - two conversions' sha256 compared and reported (U3);
     - the probe on all five targets reporting fidelity ≥ K4's bar;
     - 8 signatures, each with 1 XNNPACK + 6 builtin;
     - the first Windows run of the merged file (U1).
   - Re-armed by: any change to the recipe, the lock or the Hugging Face revision.
2. **Local gates.**
   - Command: `go -C scripts run ./check`, after `unset $(env | grep -o '^FEOV_[A-Z_]*')`.
   - Expected: 0 failures, read from the fail count, not the exit code.
   - Covered: `TestNativeDigestMatchesSources`, `nativedigest -check`, `TestNoPinNamesMicrosoft`, staticproof's
     tests, releaseassets' tests, and `fetchbingen -check` if K3 changes `fetch-bin.sh`.
   - Re-armed by: any file in B's tree.
3. **Cold start (U2).**
   - Command: `TestEmbedSpeedMeetsS6` in native-run on the three S6 targets.
   - Expected: cold query ≤ 1.5 s, logged with the target and CPU.
   - Measured before Part B leaves draft, by running native-run on the PR. A failure goes to gblock with the figures
     (B.2.2).
   - Re-armed by: `main.cpp`'s load and allocate path, or the model.
4. **Every target, real helper, real model** (the driveable check on real data).
   - Job: `native-run` on the PR's head, all five legs plus the windows-amd64 servercore container (`hooks.yml:494-545`).
   - Expected: every `NATIVE_RUN_MUST_PASS` name passed, including the six restored ones. The step's must-pass check
     (`:451-485`, list read at `:466-468`) is the check.
   - U8: read the drawn CPU from each S6 log line. Until one x64 leg has drawn an AVX2-only part, re-run
     native-run; windows-amd64 drew an EPYC 7763 in the bench. The figure goes to gblock for K5.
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
   - Read the LiteRT build's `fetches.txt` on every leg. Expected: every download hash-checked, its URL listed in the
     PR body, 0 clones, no `github.com/microsoft`.
   - Re-armed by: LiteRT, XNNPACK or MSVC pin changes.
7. **OCR goldens (K9).**
   - Job: native-run's `corpus-readings-<target>` artifacts.
   - Expected: each of the 65 goldens differs from main on line 1 only.
   - Re-armed by: `native/build.sh`, `native/PINS.txt`.
8. **Plan gate.**
   - Command: `/prosthetic-conscience:plan-audit plans/feov-embed-litert.md`.
   - Runs after gblock rules K1–K9. Not run on this draft.
9. **Release.**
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
- **U6.** The URLs of LiteRT's 3–4 hash-checked configure downloads were not saved. Covered by §V.6.
- **U7.** The recipe change to named signature inputs (A.1) is unmeasured. Covered by §V.1.
- **U8.** The one-file model's speed on an AVX2-only x64 CPU (EPYC 7763, or 9V74 without AVX-512) was never
  measured. The 8-file form did 5.4–5.6 there. Covered by §V.4 (K5).
