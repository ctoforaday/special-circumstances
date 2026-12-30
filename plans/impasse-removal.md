# The tool stops detecting impasse: `k` and `kMax` go, the sitting limit stays

**Status:** draft for review, 2026-12-30. Nothing is built. Three design forks are open (§III.0) and
the plan does not go to the auditor gate until they are ruled.

**Origin.** gblock, 2026-12-25, on the run terms: "The intent of the caps was to make sure we did
not get stuck in infinite loops and to prevent an infinite stream of trivial findings. Neither
appears to be a problem. Perhaps the caps are valueless complexity." Then, 2026-12-26: "Let's find
out what dropping all three does and whether it affects quality." The experiment and the gate study
that followed are the evidence in §I; this plan is the removal he asked to see planned.

## I. Summary & Goals

### Objective

A run has three terms. `k` and `kMax` bound the exchanges on ONE gap: at `k` stalled exchanges, or
`kMax` exchanges in all, the tool declares the gap at **impasse** and dockets it for the bench.
`maxEpochs` bounds the chair's sittings in the whole run. This plan deletes `k`, `kMax` and impasse,
with everything that exists only to serve them, and keeps `maxEpochs`.

### What the measurements say

Six engine runs measured between 2026-12-26 and 2026-12-27 (one on Opus 5.6 at the shipped terms;
five on Haiku: two at the shipped terms, two with `k` and `kMax` at 1000 and 36 sittings, one with
only `kMax` lifted):

- **Impasse fired once in six runs**, in the run that kept `k`: one voice gap, docketed at sitting
  32 and closed by its own lens in the same sitting, with no ruling.
- **Lifting the two terms changed no outcome.** Every Haiku run ended at its sitting limit. The Opus
  run ended QUALIFIED at sitting 10 with no docketing of any cause.
- **What the two terms bound is rare.** Of 1,403 gate-holding gap-sittings in the five Haiku runs,
  39 (3%) were gaps carried four sittings or more, and 19 of those were one gap. The gate was held
  by gaps raised in the last sitting (51%) and gaps in their ordinary two-to-three sitting life (46%).
- **The loop that does occur is invisible to them.** Runs that do not converge close a gap and mint
  a new one on the repaired sentence. No per-gap count sees that; the sitting limit is the only term
  that ended any of the five.

The counter-evidence, stated because it bounds the claim: impasse fires routinely when `kMax` is 2.
Thirteen archived runs hold 33 impasse docketings, and none of the three archives run at `kMax` 6
is among them: at the smoke term impasse is what brings a gap to the bench at all. The claim is not that impasse never fires; it is
that at the shipped terms it decides nothing, and at the smoke terms it is the test harness's way of
reaching the bench, which §III.0 fork 3 has to replace.

### Success criteria

1. `feov-record setup` takes no `--k` and no `--k-max`; `run-config.json` holds neither key; a
   config that states either is refused by the strict decode.
2. The words `impasse`, `k-max` and `kMax` appear in no agent definition, help page, term, prompt or
   refusal: the re-run searches at the foot of `impasse-removal-census.md` return only archive
   fixtures and `plans/`.
3. A material gap reaches the bench by a party's act (a proposal, or grade movement) and by no
   count; a run with an open material gap at the sitting limit ends CEILING, as it does today.
4. The release fuzz passes all four parts and the tally on the final head, inside its present time
   budget, with every gate it keeps still reached.
5. Every archive in `run-archive/` migrates and replays; the residue (§III.5) is stated per run.
6. Net deletion: fewer mechanisms than before by the counting rule in §I "Value case"; no new field,
   flag, cause or route is added.

### Value case

What it deletes, beyond two flags (census headings 1 and 2):

- the two `Params` fields, the stall and movement bookkeeping that feeds only them, and `impasseOf`;
- two of the gap routes (`routeDocket`, `routeRedocket`) and the lens-first deferral's dependence on
  "would this audit bring the gap to its limits" (`lensGoesFirst`, `auditSpent`);
- the counted-remand rule and `remand_stage`, unless fork 1 keeps a flat limit;
- the docketing cause `impasse`, the author's closing word (`--as` on a closing, admitted only at
  impasse) and the raiser's text road at impasse;
- the `docket-order` capture audit, which counts only impasse docketings;
- about ten help paragraphs, three term definitions' clauses, the bench's and chair's constitution
  paragraphs on the run's terms, and the glossary line every seat carries.

It also makes four open issues moot, each a defect IN the mechanism: #994 (a blue proof does not
count as progress, so the gap impasses), #1016 (headless seats keep a one-epoch impasse lag), and
the exchange-counting halves of #1124 and #1462.

The naive version is to leave it: zero cost, and the mechanism keeps deciding nothing at the shipped
terms while four issues stay open against it and every seat reads its vocabulary. The cost of
removal is real and is mostly not in the product: the fuzz sweep's run time and several of its gates
rest on `k=1, kMax=2` (§IV R1), about 88 test files use an impasse docketing as their generic
fixture (§IV R4), and 13 archives hold the cause (§III.5).

## II. Technical Context

- Go 1.27, one module per plugin; FEOV's tools at `plugins/frank-exchange-of-views/tools`. The
  record is SQLite, events typed by `record.proto`; the schema epoch is 89 on main and every schema
  change bumps it.
- The engine is `skills/research-protocol/scripts/debate.js` (and `debate.py` for the second
  harness). Neither reads `k` or `kMax`; both read the plan's `exchanges` list for the no-progress
  valve.
- Change discipline that binds this plan: no compatibility paths and no history-only values in the
  live record; old records come forward only through `feov-migrate`, one translation per change with
  a test on an archived run; a concept that already has a name is extended, never given a rival.
- Seat-facing carriers are generated (agent definitions, help pages, term definitions, the engine's
  identity block); the sources change and the generators are re-run.
- The release fuzz runs only in CI, as four parts and a tally.

## III. Proposed Changes

The consumer census is `impasse-removal-census.md`, with the searches that reproduce it. It was
taken by reading at e53468b1c and is re-run at build; three of its routing conclusions are marked
there as read, not run.

### III.0 Forks for gblock (open)

**Fork 1: the bound on remands.** Today the bench may remand a gap once "at impasse"; a remand
ruled below impasse spends nothing (ruled 2026-10-25). Without impasse no remand is ever counted,
so a party could propose, be remanded, exchange and propose again until the sitting limit.

- (a) **One remand per gap, every remand counted** (recommended). The rule keeps its purpose, "the
  run cannot cycle between the bench and the debate", and loses its exception. The second time a gap
  is before the bench, the bench closes it or denies the proposal.
- (b) No limit: the sitting limit is the only bound. Deletes `remand_stage` and the refusal as well.

**Fork 2: nothing replaces the count.** Once impasse is gone, a material gap its parties never
settle stays in debate until the sitting limit and the run ends CEILING with it open. A party that
wants the bench uses the act it already has: blue's proposal on the gap, or a regrade that moves the
grade past the movement threshold.

- (a) **Parties only** (recommended): no new trigger. This is "a motion is a proposed act" applied
  to the last tool-detected road to the bench.
- (b) A final-sitting docket: at the sitting limit the tool dockets every open material gap for one
  ruling each. This is a new mechanism and the measurements give no case for it: all five Haiku runs
  ended at the limit with gaps open and an assembled report.

**Fork 3: what a smoke run is.** `--smoke` is one lane, Haiku on both tiers and `--k-max 2`, and its
stated purpose includes "a smoke must still reach an exchange and an impasse". Without `kMax` a
smoke needs another way to stay short and to reach the bench.

- (a) **`--smoke` sets a short sitting limit** (recommended; the number is measured in Phase 0 from
  the archived smoke runs' sitting counts) and stops promising a bench sitting. The bench's paths
  stay covered by the fuzz and the record tests, which force them.
- (b) `--smoke` also plants a proposal so every smoke reaches the bench. A test fixture inside the
  product's run path; not recommended.

Decided here and disclosed, since they follow from the forks and are reversible in review: the
author's closing word and the raiser's text road at impasse go with the cause; grade movement's
lens-first deferral is restated as "the lens has not yet audited since the movement" (§III.2).

### III.1 The terms

- `[MODIFY] internal/record/params.go` — `Params` keeps `MaxEpochs` alone; `DefaultParams`, the
  `gapLimit` refusals for `k` and `kMax` and their doc go.
- `[MODIFY] internal/record/runconfig.go` — `RunConfig.K`, `.KMax` deleted; the strict decode then
  refuses a config that states either.
- `[MODIFY] internal/flags/names.go`, `internal/cli/setup.go`, `internal/setup/run.go` — the two
  flags, their help lines and their defaults.
- `[MODIFY] skills/research/SKILL.md` — argument hint and the `--smoke` paragraph per fork 3;
  `scripts/universe.sh` — the agy path's ` --k-max 2`, the two die messages and the comment at :77.
- `[MODIFY] docs/local-development.md`, `README.md`, the plugin README, `AGENTS.md:88` — the lines
  that name `--k-max`.

### III.2 Impasse

- `[DELETE]` in `internal/record/remand.go`: `impasseOf`, `countedRemands` (or its impasse test, per
  fork 1), `routeDocket`, `routeRedocket`, the doctrine comment's impasse half.
- `[MODIFY] routeOf` — the material arm becomes: remand owed (keyed on `latestRemandOwed` for every
  gap, as the non-material arm already is) → `routeRemandOwed`; otherwise `routeDebate`.
- `[DELETE]` in `internal/record/impasse.go`: `Stalled`, `Impasse`, `lensFirst` as an impasse
  preference, `auditSpent`, the `movement` map and `exchangeRound.moved` if nothing else reads them
  once "stalled" is no longer printed (census: read, not compiled). `Exchanges` (the count), the
  turn fields and `gapSittingsOf` stay: the proposal gate and the engine's no-progress valve read them.
- `[MODIFY]` grade movement: `routeLensFirst` for a moved gap tests "its minter has an audit still
  to come since the movement" in place of `lensFirst || lensAudit`.
- `[MODIFY] internal/record/dispatch.go` — `toBench`'s closings branch for causes other than grade
  movement goes dead and is deleted; `Counted()` prints "N exchange(s)" with no stalled count; the
  `why` lines at :586-:603 and :633 and `impasseBasis` go.
- `[DELETE]` the docketing cause `impasse` in `record.proto` and its generated mirrors; the dispatch
  writer for it (`dispatchnext.go`).
- `[DELETE]` the author's closing word: `Closing.closure_class` for an author, `--as` on blue's
  closing, `Positions.AuthorWord`, the impasse arms of `closingTakesText` and `AnswerWord`.
- `[DELETE] EarlyDocket`, `EarlyDockets` and capture's `docket-order` audit. `EarlyLensDispatches`
  and `lens-turn` stay.
- `[MODIFY]` per fork 1: `requireRemandWithinLimit`, `remandStage`, the work-list fields and the
  bench item suffix either count every remand or go.
- Schema epoch bump: the cause enum's table rows and, if fork 1(b), the work-list columns.

### III.3 What seats are told

Sources, then the generators (`agentgen`, `cmdtreegen`, `vocabgen`, `enginegen`, `vocabdoc`):

- `scripts/agentgen/src/lead-judge.md` :44, :46, :74-75, :83, :89, :93 (the last already stale:
  it names mints per lens); `red-chair.md` :12; `fragments/blue-researcher-body.md` :22;
  `fragments/lens-duties.md` :9. Each paragraph is restated for the model that remains (a gap is
  before the bench because a party put it there), not cut to a hole. **These are seat definitions:
  the wording goes to gblock before it lands.**
- Help documents: `dispatch.md`, `regrade.md`, `closing-blue.md`, `closing-red.md`, and the
  "puts it before the bench at impasse" sentence shared by `close.md`, `mint.md`, `reproduce.md`,
  `verify.md` and `demand.go`; the sentences about stalls and spending an exchange in `retire.md`,
  `question-split.md`, `question-cover.md`, `record.md`, `amend.md`.
- `terms.json`: the `exchange`, `movement (an exchange's)` and `docketing` definitions lose their
  impasse clauses. No term is added; "movement" is checked for a surviving reader before it goes.
- `debate.js`: the `maxRounds` refusal and the judge, chair, blue and bench prompt lines; comments.

### III.4 Tests, fuzz, goldens

- Tests whose subject is the terms or the counted remand are deleted or rewritten to the surviving
  rule (census heading 5 lists them by name).
- About 88 test files dock a gap with `DOCKETING_CAUSE_IMPASSE` as a fixture. They move to a
  proposal docketing through one shared helper; the helper is written first and the sweep is
  mechanical.
- Fuzz: `fuzzRunConfig` loses two parameters; the sweep's time bound moves to the sitting limit;
  the tallies `docketing:impasse`, `answer:impasse:*`, `conceded:*:impasse`,
  `unstated_side_refused:impasse:raiser`, `gog:author_word` and the second-remand gates are deleted
  with what they measure, and the directive weights that keep both VERIFIED and CEILING in the sweep
  are re-measured (Phase 0).
- Goldens regenerated at `-count=1` and every changed line read; each affected `--help` read before
  and after.

### III.5 Migration

- `[MODIFY] internal/record/migrate` — one translation at the new epoch:
  - `runConfigDrops` gains `k` and `kMax` (the manifest records each dropped key and value).
  - Archived impasse docketings: 33 in 13 archives (census heading 7 names the runs). The live record
    has no cause for them. The translation drops each impasse docketing with the closings and the
    bench answer that hang on it, and the manifest names each one dropped. **Residue, stated:** in
    those 13 migrated records the gaps the bench ruled at impasse read as the debate left them
    before the docketing, and a migrated run's outcome can differ from the one it shipped with. The
    shipped reports in the archives are unchanged files and remain the record of what the run said.
  - Stored plans hold "at impasse" and "(N stalled)" `why` strings under the plan key; one plan
    translation, after the pattern of `planverdict.go`.
  - `DocketingCauseAt`'s fallback (anything not grade movement is impasse) is deleted; the census
    flags that it would overwrite a native proposal docketing, which is checked and fixed here.
- A test per translation on an archived run, per the repository rule; `everyarchive_test` passes.

### III.6 Phases

- **Phase 0, measurement, not merged.** A draft pull request that sets the sweep's `k` and `kMax`
  out of reach and reads CI's four fuzz parts and tally: run time per seed, which gates go
  unreached, and the VERIFIED/CEILING mix. In the same phase, the sitting counts of the archived
  smoke runs, for fork 3's number. Output: the sweep's new bound and the list of gates to delete.
- **Phase 1, the removal.** §III.1 to §III.5 in one pull request: the epoch bump, the translation
  and the live change cannot land apart under the no-compatibility rule. The fixture helper and the
  fuzz bound land first inside it as their own commits.
- Nothing here is independently shippable ahead of the rest except Phase 0's measurement.

## IV. Risk & Mitigation

| # | Risk | L × I × cost to mitigate | Mitigation |
|---|---|---|---|
| R1 | The fuzz sweep's run time and its VERIFIED/CEILING mix rest on `k=1, kMax=2`; without them runs go to the sitting limit and the sweep outgrows its budget or loses an outcome | high × high × medium | Phase 0 measures it in CI before any removal; the sweep's sitting limit is set from that measurement |
| R2 | The bench is exercised less in real runs: of six measured runs, one had a proposal docketing | medium × medium × low | The fuzz's forced seeds and the record tests keep every bench path reached; §V names the gates that must stay reached |
| R3 | A routing conclusion taken by reading is wrong (a remanded material gap; grade movement's deferral) | medium × high × low | Each is pinned by a record test written before the deletion (§V 2), and the census is re-run at build |
| R4 | The 88-file fixture sweep changes what a test means, not only how it dockets | medium × medium × medium | One helper, reviewed alone; a test that asserted impasse-specific behaviour is in the named list and is rewritten by hand, never swept |
| R5 | A migrated archive no longer replays, or replays to a different outcome silently | medium × medium × medium | The manifest names every dropped docketing; `everyarchive_test` and a per-run outcome table in the pull request state each change |
| R6 | A non-converging run now has only the sitting limit between it and unbounded spend | low × high × none | Unchanged from today in every measured run: the sitting limit is what ended all five; `setup` keeps refusing a limit below 1 and offers no "none" |
| R7 | Seat text loses a duty along with the vocabulary | medium × high × low | Each changed paragraph goes to gblock as before and after; each affected help page is read before and after |

## V. Verification Plan

1. `go -C scripts run ./check` on the final tree: read the `N gate(s): P passed, F failed` line.
2. Record tests written BEFORE the deletion, red on main where they state the new rule:
   a material gap with any number of unmoved exchanges routes to debate and is never docketed;
   a remanded material gap readies blue, then its lens, and carries `remand_owed`; a moved gap's
   lens audits once before the grade movement dockets; fork 1's rule at the write.
3. `go -C plugins/frank-exchange-of-views/tools test -count=1 ./...` with the seat environment cleared.
4. The census's searches re-run from the repository root: no hit outside `run-archive/` fixtures,
   `plans/` and migrate's translation.
5. `go -C scripts run ./agentgen -check`, `cmdtreegen`, `vocabgen`, `enginegen` report nothing
   stale; every changed golden line read; each affected `--help` read before and after.
6. The release fuzz on the pull request's final head: four parts and the tally pass; the tally's
   kept gates are all reached; compared against main's latest scheduled run, not a local one.
7. **Real data:** every archive in `run-archive/` through `feov-migrate` and replay
   (`everyarchive_test`), with the per-run table of dropped docketings and outcome before and after;
   and one engine run in a universe built from the branch (Haiku, the shipped sitting limit) that
   ends with an outcome, whose record holds no impasse cause and whose `run-config.json` holds
   neither key.
8. The auditor gate (`/prosthetic-conscience:plan-audit`) on this plan once §III.0 is ruled; its
   notes travel into the pull request.
