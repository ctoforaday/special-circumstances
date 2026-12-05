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
- A new C++ dependency tree of 13 pinned repositories (`bench/embedstatic/PINS.txt` on `e477c87e4`), against ONNX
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
- **E5.** Every signature the helper serves runs through the XNNPACK delegate: at startup the helper refuses, as a
  named handshake error, a model in which any signature's execution plan is not the measured one delegate node plus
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
  - Keep it, emptied: one variable to set the next time a pinned upstream disappears (R4 makes that likelier: 13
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
  - Keep the grammar and write `gte-small.int8.tflite amd64=gte-small.int8.tflite arm64=gte-small.int8.tflite`. Less
    churn now, and a per-arch mechanism with no per-arch user stays in five readers.
- **K4. S5's bar: keep 0.984 / 0.966, or raise it to the new engine's measured values?**
  - **Recommended: raise it to mean ≥ 0.999, min ≥ 0.995** (measured: 0.99958 mean on every target, worst min 0.9964 on
    windows-arm64). S5 was written as "the measured values" of the ONNX exports; kept at 0.984 it would pass a
    LiteRT build that lost 15 times its current error before saying anything.
  - Keep 0.984 / 0.966: the retrieval-quality result that justified 8-bit (SciFact, NFCorpus, 2026-11-04) was measured
    at that fidelity, so anything above it is already good enough for search.
- **K5. S6 on x64 without AVX-512: accept the margin, or move the bar's targets?**
  - **Recommended: accept**, and record the drawn CPU in the S6 log line as today (`cpuDesc()`,
    `vecembed/cpu_test.go:14-18`). LiteRT clears 5.0 there by 8–12% (5.4–5.6), and GitHub's linux-amd64 runners drew
    AVX-512 parts in every LiteRT run (Xeon 6975P-C, EPYC 9V74 with AVX-512 exposed). A red S6 on an AVX2-only draw is
    then a real finding about users on such CPUs, which the ONNX helper served at 7.1.
  - Hold S6 per CPU class (a lower bar where AVX-512 is absent), which turns the regression into a documented bar.
- **K6. Upstream availability: mirror the 13 pinned sources, or accept the risk?**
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
