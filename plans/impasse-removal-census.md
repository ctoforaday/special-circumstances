# Census for impasse-removal.md: every carrier and consumer of `k`, `kMax` and impasse

Taken on main at e53468b1c by reading and searching; no test, build or generator was run for it.

**Path prefixes**:
- `F/` = `plugins/frank-exchange-of-views/`
- `T/` = `F/tools/`
- `R/` = `T/internal/record/`
- `C/` = `T/internal/cli/`

Paths with no prefix are repo-root relative. "Survives" means the site does not need k, kMax or impasse.

## Findings that shape the plan
1. **There is one arithmetic read of both terms:** `R/remand.go:131`, `return stalled >= p.K || len(since) >= p.KMax`, in `impasseOf`. Everything else threads `Params` to it or reacts to its result.
2. **The one-remand limit exists only through impasse.** `countedRemands` counts a remand only if the gap was at impasse when ruled. Without impasse, a second remand is never refused, and proposal → remand can repeat until the sitting limit.
3. **The run-config decode is strict.** Deleting the Go fields makes any run directory whose config states `k` or `kMax` unreadable until it is migrated.
4. **Stored history holds the word `impasse`.** 13 archived runs have an impasse docketing. The plan must choose between deleting the enum value and keeping it for history only (heading 7).
5. **The sitting limit's logic reads neither term** (heading 8).
6. **About 88 test files use `DOCKETING_CAUSE_IMPASSE` as the generic "docket this gap" fixture.** That is the largest mechanical cost if the enum value goes.
7. **The fuzz sweep's run time rests on k=1, kMax=2.**

---
## 1. K / KMax: declarations, reads, writes

**Declare and read**
- `R/params.go:10-12` docs; `:16` "A smoke run is KMax = 2"
- `R/params.go:18-19` fields `K` (`json:"k"`), `KMax` (`json:"kMax"`)
- `R/params.go:25` `DefaultParams{K:2, KMax:6, MaxEpochs:12}`; `:27-34` comment
- `R/params.go:35` `RunParams`; `:39-67` `paramsIn`; `:46` the `gapLimit` refusal text; `:57`, `:60` the reads and the below-1 refusals. (`:63` MaxEpochs STAYS.)
- `R/runconfig.go:53-56` `RunConfig.K`, `.KMax` (`*int`); the strict decode is `DecodeRunConfig`, about `:150`
- `R/writeview.go:47-48` `runFiles.params()`

**Arithmetic and the `p Params` threading that exists only to reach it**
- `R/remand.go:103-132` `impasseOf`; `:87` `countedRemands`
- `R/impasse.go:143` `Exchanges`; `:175` `exchangesOf`; `:200` `lensGoesFirst`; `:215` `auditSpent`

**Callers that load params for impasse**
- `R/remand.go:185` (`requireRemandWithinLimit`)
- `R/positionheard.go:142`
- `R/lensturn.go:94` (`EarlyDockets`)
- `R/viewjson.go:1220` (`workGapStatesOf`)
- `R/dispatch.go:258` → `foldPlan` → `:400`. This one also needs MaxEpochs, so it stays in reduced form.

**Callers that load params for MaxEpochs only (STAY)**
- `R/actjudge.go:62`, `R/dispatch.go:967` (`HeardInTime`), `R/verdict.go:134`, `R/viewjson.go:1608`

**Flags and setup**
- `T/internal/flags/names.go:296-298` (`K = "k"`, `KMax = "k-max"`); `:353` the setup flag list
- `C/setup.go:30` vars; `:59-60` into Config; `:84` `--k` help ("default 2"); `:85` `--k-max` help ("default 6; a smoke run passes 2")
- `T/internal/setup/run.go:36-38` Config fields; `:288-294` defaults and overrides; `:306` writes K, KMax and MaxEpochs to run-config.json
- Setup has no validation for these two: a value ≤0 silently means the default. Only max-epochs is gated (`:128-131`).

**What `--smoke` sets**
- It is a research-skill flag, not a setup flag. `F/skills/research/SKILL.md:7` defines it as lanes 1, `--k-max 2`, haiku on both tiers, laneFloorOverride.
- `scripts/universe.sh:892` passes ` --k-max 2` on the agy path; `:897` passes ` --smoke` on the Claude path.
- `--k` is on `setup` but missing from the skill's argument hint.

**Comments naming the terms**
- `T/internal/capture/capture.go:2218`; `T/internal/capture/lanecoverage.go:23`; `R/remand.go:33`; `R/dispatch.go:355`

**Proto, events, SQL**
- No proto field, event or SQL column stores either value.
- The only carrier is an enum gloss: `R/recordpb/record.proto:2756` `DOCKETING_CAUSE_IMPASSE = 1 [(means) = "the gap's exchanges reached k stalled or k-max in all"]`.
- It is mirrored in `R/recordpb/annotations_gen.go:400`, `R/recordpb/record.pb.go:9290` and `R/recordsql/testdata/schema.sql:474`.

**Plan fields and `why` strings**
- The plan stores `max_epochs`; k and kMax are not in it.
- `R/dispatch.go:46-58` `ExchangeCount{gap_id,count,unresolved}` and `exchangeCountOf`; `:90` `Plan.Exchanges`; `:904` the fill
- `R/dispatch.go:79` `Docket`; `:94` `ToDocket`
- `R/impasse.go:104-113` `Counted()`: the only printer of "%d exchange(s) (%d stalled)" and its NOT MEASURED variants
- `why` lines in `R/dispatch.go`:
  - `:586` "below its limits"
  - `:588` limits count from the bench's ruling
  - `:594` lens first
  - `:601` "at impasse … docketed for the bench"
  - `:603` docketed again, to be closed
  - `:633` "at impasse … and remanded by the bench"
- `Counted()` is also used by `R/proposal.go:210-211`.
- `R/dispatch.go:192-195` `impasseBasis` ("at impasse under the run's terms — the exchanges on %s reached their limit…"). This is STORED as `Docketing.basis`.

---
## 2. Impasse-only code, and what survives

**Counting and state**
- `R/impasse.go:41` `Stalled`; `:42-44` `Impasse`; `:66-68` `lensFirst`; `:75-77` `remandSittings`
- `R/impasse.go:86-88` `amended`, with `amendEndPlaces` `:493-512` (restarts the count)
- `R/impasse.go:92-99` `exchangeRound.moved`; `:179`, `:184-187`; `:192-210` `lensGoesFirst`; `:212-232` `auditSpent`
- `R/impasse.go:298`, `:304-397`, `:412-426` the `movement` map inside `exchangeFold`. It feeds only `Stalled`/`moved`, so it looks impasse-only once "stalled" is no longer printed. **Inferred by reading, not compiled.**
- `R/remand.go:13-43` doctrine comment; `:85-95` `countedRemands`; `:97-132` `impasseOf`

**The remand limit**
- `R/remand.go:173-210` `requireRemandWithinLimit`; `:212-214` `RemandLimitRule`; `:216-229` `remandPastLimit`; `:245-267` `remandStage`, `remandSpent`, `remandStageOf` (`:256` the word "spent")
- `R/record.go:1365-1375` the second-remand refusal
- `R/positionheard.go:142-166` the same refusal on an upheld position naming gaps; comments `:28-29`, `:70-71`
- `R/viewjson.go:833-841`, `:988`, `:1002-1005`, `:1242`, `:1248`, `:1366` the remand stage and limit on work lists
- `R/sitting.go:560-576` the bench item suffix "a remand of X is refused…"
- `C/motion/docketrule.go:29-30`, `:33`, `:46`; `C/motion/verbs.go:231`; `C/motion/command.go:171`; `C/seat/verbs.go:348` (help and manual text)

**Routing (`routeOf`)**
- `R/remand.go:334` `Impasse && remandOwed`; `:336` `lensFirst`; `:338` `!Impasse` → `routeDebate`, which becomes unconditional; `:341-344` `routeRedocket`, `routeDocket`
- Constants at `R/remand.go:280`, `:281`, `:283`
- `R/dispatch.go:585-589` the `x.Remand` split; `:595-603`; `:633`; comments `:74-76`, `:86-89`, `:105-106`
- `R/available.go:278` `next` ("If this exchange leaves the gap at impasse…"), used at `:288-296`; `:335-338`; `:343-346` ("below its limits")

**Branches on cause == IMPASSE (the author's closing word)**
- `R/docketing.go:613-616` `closingTakesText`, the raiser's text road. The close-proposal road there STAYS.
- `R/docketing.go:662-664` the author's `--as` word is admitted ONLY at impasse; comment `:632-633`
- `R/benchanswer.go:203` textual side; `:231` `AuthorWord`; `:276`, `:285-289` `AnswerWord` (the author's word, else `not_a_defect`); comments `:41-47`
- So the author's closing word is wholly impasse-only. Its carriers:
  - `R/recordpb/record.proto:1118-1124` (`Closing.closure_class`)
  - `R/enums.go:255-261`
  - `C/blue/closing.go:14-23`
  - `C/lens/closing.go:23`, `:49`
  - `Positions.AuthorWord`

**Audit**
- `R/lensturn.go:79-138` `EarlyDocket`/`EarlyDockets` counts only cause IMPASSE. It backs capture's `docket-order` check: `T/internal/capture/lensturn.go:32-50` (`DocketOrderAudit`), registered at `T/internal/capture/capture.go:2020`.
- `EarlyLensDispatches` and the `lens-turn` audit in the same files SURVIVE.

**Archive fallback**
- `R/archivedocket.go:13-30` `DocketingCauseAt` returns IMPASSE when the cause is not grade movement. `R/migrate/docketing.go:166-175` uses it.

**Text and comments in other Go files**
- `R/record.go:1810` refusal text: "if it needs the bench, it is docketed at impasse"
- `R/demand.go:141` the live-answer demand: "puts it before the bench at impasse"
- `R/closingowed.go:16`; `R/passblockers.go:547`; `R/dispatchnext.go:116`; `R/motion.go:188`; `R/blueanswered.go:18`; `R/keptgrade.go:18`; `R/verdict.go:131`; `R/dispatch.go:990`, `:1249`
- `R/gapacts.go:196` ("a gap its author never acts on still reaches impasse"), `:220` ("or the exchange limits docket it")
- `R/recordsql/views.go:285`, `:290`, `:390` (`:390` is historical)
- `C/chair/dispatch.go:16`, `:22-23`, `:31`; `C/seat/closure.go:41`; `T/internal/report/layout.go:198`
- `T/internal/seatprobe/boards.go:504`, `:779-782`, `:842`, `:877` (staged impasse docketings); `T/internal/seatprobe/build.go:281`
- `R/recordpb/record.proto:322`, `:528`, `:684`, `:2325`, `:2436` (gloss "gaps that reached impasse"), `:2722`, `:2730`, `:2744`, `:2748`, `:2891`
- Mirrors: `annotations_gen.go:120, 202, 276, 391, 400`; `schema.sql:142, 175, 269, 298, 474, 1749, 1754, 1864`

**What else reads exchange counts, and SURVIVES**
- **Proposal gate** (at least one counted exchange before a proposal): `R/proposal.go:154`, `:180-211` `requireExchangedOn`, which calls `exchangeFold` with no terms. Also `R/viewjson.go:998`, `:1246` and `R/available.go:300-306`.
- **The engine's no-progress valve.** The plan `key` covers `Plan.Exchanges`, so advancing counts are progress.
  - `F/skills/research-protocol/scripts/debate.js:399, 407, 422, 427` (schema); `:814`, `:821-836`, `:972-973`, `:1101`
  - `debate.py:63-66` (schema); `debate.py:566` `outstanding_gaps = len(last_plan["exchanges"])`
- **Remand owed:** `R/remand.go:134-149` `latestRemandOwed`, `:151-163` `remandsOwedOf` (its doc says it is "the same under every k"); `R/passblockers.go:368-381`, `:796-830`, `:848`, `:1058`; plan `remand_owed`; `R/available.go:191-263`
- **Whose turn it is:** `lensTurn`, `lensRead`, `answeredRemand`, `pending`, `subjectClosed` (`R/impasse.go:60-74`); `partiesOnRoute` (`R/remand.go:347-365`); `R/blueanswered.go:47-60`
- **`Unresolved`** (NOT MEASURED); `gapSittingsOf` (`R/impasse.go:234-280`), used by `R/lensturn.go:54`
- `ClosingDispositions` (`R/remand.go:231-243`), used by `R/proposal.go:107`
- `T/internal/seatprobe/build.go:504` `exchangeOn`, which stages the proposal gate
- **Concession code** is keyed on "not grade_movement", not on impasse: `R/docketing.go:274`, `R/author.go:188`

---
## 3. The other causes, and shared code that must stay

**Shared by all causes**
- `R/dispatch.go:430-545` `docket`, `awaitClosings`, `benchReady`, `docketFirst`; `:554-576` `routeBench`
- `R/dispatch.go:478-492` `toBench`. After removal its only caller is grade movement, so its `cause != GRADE_MOVEMENT` closings branch goes dead.
- `R/dispatchnext.go:116-135` the writer; `R/docketing.go:443-472` `requireDocketingShape`; `:474` `docketingPair`
- `R/closingowed.go:217-303` closing duties; `R/benchgrade.go:80-149`; the Docketing table, its triggers and `standing_docketing`; `T/internal/report/motions.go:47` ("cause %s")

**grade_movement**
- `routeGradeMovement`; `R/dispatch.go:606-608`; `R/benchanswer.go:133`, `:197`, `:247`; `R/docketing.go:274`, `:541`, `:616`; `R/author.go:188`; `R/record.go:1829`; `R/grademovement.go:103`
- **Entanglement:** its route tests `x.lensFirst || x.lensAudit` (`R/remand.go:325`), and `lensAudit` is computed through `auditSpent` → `impasseOf`. It must be redefined without impasse.

**proposal**
- `routeProposal`; `R/dispatch.go:499-526` `onProposal`; `R/docketing.go:348`, `:455`, `:478`; `R/benchanswer.go:205-207` (text side of a close proposal); the tail of `closingTakesText`

---
## 4. Seat-facing text

**agentgen sources (`scripts/agentgen/src/`)**
- `lead-judge.md:44` second remand at impasse refused; `:46`; `:74-75` "one remand at impasse"; `:83` whole paragraph, naming `k` and `kMax`; `:89` "Impasse is a fact about THE PARTIES…"; `:93` "the run's terms — exchanges per gap, mints per lens" (the mints half is already stale)
- `red-chair.md:12` "below its limits", impasse. `:18` survives.
- `fragments/blue-researcher-body.md:22` at impasse, and the closing word. `:28-40` (the remand exchange) survives.
- `fragments/lens-duties.md:9`. `:8` survives.
- Generated copies: `F/agents/*.md` and `F/agents-claude/*.md`, 13 seats each. "impasse" hits per file: lead-judge 13, each red-lens-* 8, blue-frontier/researcher/synthesizer 6 each, red-chair 5, blue-lane 1. Every copy also carries the glossary line "k-max counts them".

**Seat help (`C/seat/help/`)**
- `dispatch.md:15`, `:19`, `:21` (`:23` survives); `regrade.md:9`; `closing-blue.md:9`, `:11`; `closing-red.md:9`, `:11`
- "puts it before the bench at impasse": `close.md:21`, `mint.md:23`, `reproduce.md:31`, `verify.md:28` (same words as `R/demand.go:141`)
- Text about stalls, movement or spending an exchange: `retire.md:13`, `question-split.md:11`, `question-cover.md:17`, `record.md:13`, `amend.md:17`, `regrade.md:15`
- Generated: `C/seat/help_gen.go:16, 41, 46, 51, 66, 91, 141, 151, 171`

**Terms**
- `T/internal/terms/terms.json:219-221` `exchange` ("…and k-max counts them"); `:951-952` "movement (an exchange's)" ("which is what impasse counts"); `:957-958` `docketing` ("at impasse"). No separate entry exists for impasse, stalled, k or k-max.
- Generated: `T/internal/terms/definitions_gen.go:14`, `:52`; `F/docs/vocabulary.md:178`, `:555`, `:559`

**Engine**
- `F/skills/research-protocol/scripts/debate.js:50-57` the maxRounds refusal names k-max (asserted by `debate.test.mjs:56`)
- Prompts: `:735` judge position; `:899`, `:902` chair; `:910` blue ("null turns count toward its impasse"); `:914` bench
- Comments: `:15`, `:18`, `:40`, `:815`, `:818`, `:833-836`, `:925`
- No engine logic reads the terms or passes the flags. `debate.py` has no such text beyond the plan schema.

**Skills, READMEs, docs**
- `F/skills/research/SKILL.md:4` argument-hint `[--k-max N]`; `:7` explanation and smoke rationale ("a smoke must still reach an exchange and an impasse"); `:22`; `:28`
- `F/skills/research-protocol/references/run-directory.md:72-77`
- `F/README.md:7`, `:9`; `README.md:154`; `AGENTS.md:88`
- `docs/local-development.md:254`, `:263`, `:414-415`
- `F/docs/seat-command-triggers.md:112` (`:110-111` survive); `F/docs/propagation-and-anchoring.md:117-118`; `F/docs/record-flow.md:64-65`

**Current `plans/` (design records, not consumers)**
- "impasse" hits: `findings-fold.md` 40 (`:720` names K/KMax); `findings-fold-census.md` 38; `roundless.md` 21 (the design source: §III.B.2, `:317-345`, `:490-520`, `:587`); `compute-and-show.md` 11; `gap-class-enum.md` 7; `feov-lens-bar.md` 5. One each: `contradiction-is-a-gap.md`, `question-drives-research.md`, `sitting-ends-at-write.md`, `generated-seat-constitutions/generated_seat_constitutions_input.md`.
- Commands using `--k-max 2`: `avenue-becomes-inquiry.md:604`, `contradiction-is-a-gap.md:3231`, `gap-class-enum.md:1645`, `question-drives-research.md:493`, `ocr-end-to-end-evidence.md:14`, `:39`, `one-item-per-dispatch.md:174`

---
## 5. Tests, fuzz, goldens
Counts are case-insensitive "impasse" hits, one per matching line. Names omit `_test.go`.

**`R/`**
- concessiontwins 54, remand 54, dispatch 14, dispatchnext 14, docketing 14, amendrestart 8, docketingstands 7, m38heldout 7, motionguards 6, proposalanswers 5
- 4 each: author, lensturn, m37replay, rulingnews, sittingstop
- 3 each: benchorders, blockerowner, docketingend, proposalhelpers, storedsitting
- 2 each: benchremovalseat, closingowed, docketruling, planstore, tombstone, tombstonerule
- 1 each: available, closureview, enums, epochreach, lensowes, lockedaxes, m38replay, passblockers, planexchanges, reachingretire, replay, sittingdeliveryrender, standingroadsonce
- `R/testdata/seeded_sitting_delivery_answers.golden` 7; `R/recordsql`: gapstate 11, store 1, schema.sql 7

**Tests whose subject is the terms or the remand limit (delete or rewrite)**
- `R/dispatch_test.go:228` TestImpasseFiresOnStallAndOnTheMonotoneBound; `:363` TestAtImpasseTheVerbDocketsTheGapAndReadiesItsPartiesForTheirClosings
- `R/remand_test.go:220` TestAStalledRemandExchangeGoesBackToTheBench; `:253` …LeavesItBelowItsLimits; `:356` TestARemandPastTheLimitIsRefused; `:443` TestTheWorkListStatesTheRemandStageAsAField; `:471` TestARemandBeforeImpasseSpendsNothing; `:493` TestTwoMotionsRemandedInOneSittingAreOneRemand; `:589` TestAMovingRemandExchangeLeavesAKMaxImpasse
- `R/amendrestart_test.go:17` TestTheTermsCountFromTheAmendThatEndedADocketing
- `R/lensturn_test.go:86` TestAGapBlueNeverAnswersReachesTheBenchWithoutTheLens
- `R/m37replay_test.go:38`, `:151`, `:177` TestARealDisputeReachesTheBenchWithinKMax, `:197` TestAnEditEveryEpochDoesNotHoldTheDocketOff, `:313`
- `R/params_test.go:26-64`; `C/docketednoproposal_test.go:45` TestADocketedGapTakesNoProposalAtEveryKMax

**`R/migrate/`**
- partbresidue 44 (`:252` TestEachArchivedDocketingStatesWhetherItsGapWasAtImpasse; table `wantImpasseAtRow` `:405-459`), docketingarchive 20, planids_internal 1

**`C/`**
- tombstone 31, earlierruling 26, dispatchfilesnomotion 25 (helpers `writeTerms` `:25-29`, `impasseBoard` `:49-78`), docketingduties 20, oneclosing 20, rulingfinal 17, spanbreak 14, docketednoproposal 13, gapstatement 11, gradesonlyend 10
- 9 each: benchcells, benchpositions, finalclosings. partyedges 7, amendrestates 6
- 5 each: dispatch, migratetombstone, sectionpair
- 4 each: concessionmatrix, docketorder, freeze, remandclosedsubject
- 3 each: acceptguards, amendendsdocketing, benchapplicationruled, docketfirstreready, partyaccept, planafteranswer, proposalondocketed
- 2 each: decidedpart, exitdockets, freezerows, frozenremedy, inquirykindclosing, proposalroads, retireaccept, rulingbars, sitsafter
- 1 each: amendfields, blueedit, democarriers, docketinghelpers, gapongapsits, hookworklist, positiondocketed, requiredmarker, rulingstale, rulingsubjects, statementlock
- `C/setup_cli_test.go:148` passes `--k-max 3`

**Other packages under `T/internal/`**
- capture: docketorder 11, lensturn 4 (`seedKMax1` `:131-139`), capture 1 (`:1170`), rulinggap 1
- report: assemble_integration 3; assemble, motions, seatinput, showsthework 1 each
- sittingwrite: envelope 2, next 1. view: view 2, leadgap 1. graph: graph 2, disposition 1. dashboard judiciary 2.
- 1 each: consistency, scorecard remanded, verify

**kMax/k-max hits (a separate search)**
- partbresidue 34, m37replay 17, docketednoproposal 12, remand 9, dispatchfilesnomotion 6
- 4 each: dispatch, params, capture/lensturn, fuzz_test. rulingfinal 3
- 2 each: capture/docketorder, acts_test, debate.test.mjs
- 1 each: capture, docketingduties, setup_cli, `C/tombstone`, amendrestart, `R/tombstone`, `T/internal/setup/runconfig_test.go:87`, positionheard
- `"k"` as a config key: `R/migrate/runconfig_internal_test.go:32-129`, `epochlimit_test.go:44`, `:72`

**Tests asserting `Exchanges`/`Stalled` (affected if `Stalled` goes)**
- amendturn 19, dispatch 16, m37replay 15, sittingstop 14
- Up to 5 each: planexchanges, noturn, lensturn, amendedges, author, reportread, storedsitting, remand, partturn, reachingretire, turninputs, `C/remandclosedsubject`, `C/dispatch`, sittinghook/join, and fuzz failedblue, lensturn, proposal

**Files calling DOCKETING_CAUSE_IMPASSE:** about 88. Largest: earlierruling 12, gapstatement 10, spanbreak 10, oneclosing 8, amendrestates 6, gapstate 5.

**difftest goldens (`T/internal/difftest/testdata/`)**
- `manual_runs_every_help_page_live.golden`: impasse 18, k-max 5 (`:13, 731, 1592, 2104` glossary; `:2396-2397` setup flags)
- "exchange(s) (0 stalled) — below its limits": `a_repeated_act_names_its_answer.golden:75, 208`; `docket_ruling_requires_each_unconditional_field.golden:45, 228`; `ids_stay_distinct_across_rounds.golden:85, 148`; `projections_debate_changelog_citations.golden:63, 276`; `error_catalogue.golden` (2 lines, one at `:617`)
- "exchange(s) (N stalled" also appears in `seeded_sitting_delivery_answers.golden` (3 lines)

**Simulator (`F/tests/simulator/`)**
- `debate.test.mjs:56, 245, 390-393, 398, 434, 749, 1038, 1758`; `harness.mjs:90-91`
- Prompt goldens blue-respond, judge, judge-position, red-chair (1 each)
- `testdata/m3-chair3-relays.json` and `o3-chair5-relays.json` are recorded real relays (6 "stalled" lines each).

**Fuzz (`T/releasegate/fuzz/`)**
- "impasse": fuzz_test 22, gapongapseed 10, placeheld 8, proposalgates 8, partygatesplant 4; failedblue, lensturn, partydrive 3 each; authorproposal, benchretireturn, partygates, partygatesstaged, remandroute, sweeptally, termination 2 each; positionheard, proposal, scenariooracle, scriptedchair 1 each
- **Terms:** `acts_test.go:231-236` `fuzzRunConfig(lanes,k,kMax,maxEpochs)`. The sweep passes `(3,1,2,maxEpochs)` at `fuzz_test.go:8017-8036`. Its comment says kMax 6 blew the ten-minute budget on 29 of 40 runs.
- Other callers: `converseoracle:60` (1,1,2); `failedblue:79` (1,1,6,12); `lifecycleseed:1660` (3,1,2,2); `partygatesstaged:85` (3,1,2,4); `staleretry:29` (1,1,2,10)
- **Tallies the gate requires to be reached, which would become unreachable and fail:**
  - `proposalgates_test.go:25` `docketing:impasse`; `:28-30` `answer:impasse:raiser|author|remand`; `:40`, `:248` `unstated_side_refused:impasse:raiser`; `:58` `gog:author_word`; `:236`
  - `partygates_test.go:96`, `:98` `conceded:raiser|author:impasse`
  - `partydrive_test.go:30`, `:34`, `:35` forced seeds
  - `remandroute_test.go:474-496` and `sweeptally_test.go:1307` second remand refused
- Oracles and drives: `lensturn_test.go:578-603` (docket order), `:486` (prints Impasse); `fuzz_test.go:680`, `:1609-1638` (`blueClosingWord`), `:3295`, `:5028`, `:6346`, `:6997-7004`, `:7135-7142`, `:7310`; `positionheard_test.go:347`, `:537`; `gapongapseed_test.go:348-360`; `failedblue_test.go:19-50`; `placeheld_test.go:247` `docketAtImpasse`
- The comment at `fuzz_test.go:6346` explains how the directive weights keep both VERIFIED and CEILING in the sweep under k=1, kMax=2. Those weights would need re-measuring.

---
## 6. Tooling outside FEOV's tools
- `scripts/universe.sh:77` comment (a run labelled smoke without `--k-max` is not one); `:890`, `:895` die messages; `:892` `smoke_flag=" --k-max 2"`; `:897` ` --smoke`; `:913` passes `$*` through, so an operator's `--k-max` reaches the command
- `scripts/agentgen/main.go:47` comment; `scripts/agentgen/src/**` (heading 4)
- `docs/local-development.md:254`, `:263`, `:414-415`; `AGENTS.md:88`; `README.md:154`
- **No hits** in `.github/`, the other scripts Go tools, `plugins/gray-area`, `plugins/prosthetic-conscience`, `law`, `shared`, `projects`, `feov-memory`. `ideas/backlog.md:17` mentions `--smoke` only.

---
## 7. feov-migrate and archives

**Params**
- Archives hold them in `inputs/run-config.json` inside the tarball. Of 45 tarballs, 29 state both keys. All have k=2; kMax is 2 in 26 and 6 in three: `2026-11-10_auditing-constitutions-gap-audit`, `2026-12-15_report-doctree-doclang`, `2026-12-26_report-doclang-tree`. The older ones state neither.
- `R/migrate/migrate.go:272-295` `runConfigDrops` is the precedent (`mintBudget`, `maxSittingCalls`, `convergenceFraction`, `hooks`, `allowModelSubstitution`). Add `k` and `kMax` there and bump `EventSchema` (now 89). `translateRunConfig` `:297-400` records each dropped key and value in the manifest. Its output must pass `DecodeRunConfig`, so a missed key refuses the run.

**Docketing causes**
- `R/migrate/docketing.go:14-40` Translations 3 and 4; `:122-175` `docketingCause`
- `R/migrate/replay.go:573-577` calls it for EVERY Docketing body, so causes are recomputed through `R/archivedocket.go:20-30` (grade_movement, else IMPASSE).
- **Apparent, not verified:** a native PROPOSAL docketing would also be overwritten to IMPASSE. The comment there says no archive has one. Once live runs produce mostly proposal docketings this would matter, so check it.

**If the enum value is deleted**
- `decode_gen.go:2730` and `enumValue` in `R/migrate/valuerenames.go` refuse the word `impasse` in sources from epoch 86 on. That needs a value rename or drop, plus a new fallback in `DocketingCauseAt`.

**If the enum value is kept for history**
- Only the live writer goes. The enum gloss, the `AnswerWord` arm and the replay path stay.

**Either way**
- Translation 4 writes archived bench words as {sided_with AUTHOR, disposition not_a_defect}. That is valid only because the impasse arm of `AnswerWord` (`R/benchanswer.go:285`) yields `not_a_defect`. Dropping the arm should break replay of those rulings at `requireBenchAnswerApplied`.
- `requireRemandWithinLimit` runs in validation, so replay passes through it too.
- Stored plans: `R/migrate/planids.go` parses `why` lines (`planIDPhrases`, `remandDirectionPrefix`). Archived plan JSON holds `exchanges` and "at impasse" strings, and the plan `key` covers them. Changing Plan's fields needs a plan translation; precedents are `planverdict.go`, `plankinds.go` and `planparties.go` in `R/migrate/`.
- Tests: `partbresidue_test.go`, `docketingarchive_test.go`, `everyarchive_test.go:48`, `runconfig_internal_test.go`; in `R/`: `m37replay`, `m38replay`, `m38heldout`

**Archived runs holding an impasse docketing: 13, with 33 impasse docketings** (plus 1 grade_movement, 34 in all)
- Source: the `wantDocketings` table in `R/migrate/docketingarchive_test.go`, which asserts 34. Read from the table; the test was not run for this census.
- By run: m28 2; m29 3; m30 1; 1565 5; m32 1; m35 6; mersenne-31 1; 2026-11-04 eiffel 2; 2026-11-11 eiffel 1; bundle-store m37 6; bundle-store m38 2; 2026-12-09 great-wall-leo-visibility 1; 2026-12-17 great-wall-leo 2
- Only the last two runs (3 rows) hold native Docketing rows. The rest are archived docket motions that migration turns into docketings.

---
## 8. Does the sitting limit depend on K, KMax or impasse?

**No logic dependency.** These read only MaxEpochs and the epoch:
- `R/dispatch.go:926-938` `isFinalEpoch`, `blueHeldOut`; `:955+` `HeardInTime`; `:1001` `epochLimitHeldTheBench`
- `R/actjudge.go:91` `closingsOnlyFor`; `R/sitsafter.go:28-67`; `R/engagement.go:160-182`; `R/verdict.go:131-150`

They share the `Params` type, `paramsIn` and `foldPlan`'s `params`. Keep `paramsIn`'s exception for MaxEpochs=0 (`R/params.go:41`).

**Comments that become false:** `R/dispatch.go:105-106` ("so no open gap holds the run at a ceiling"), `R/dispatch.go:990`, `R/verdict.go:131`, `R/params.go:27-34`

---
## Behaviour changes the plan must decide
1. **Reaching the bench.** A material gap gets there only by an author's proposal or by grade movement. Otherwise it stays in `routeDebate` until the sitting limit. A gap blue ignores still advances its exchange count each epoch, so the no-progress valve should not fire on it.
2. **Second remands** lose their only bound (finding 2). `remand_stage: spent` becomes unreachable.
3. **A remanded material gap** would never take `routeRemandOwed`, which needs `Impasse` or a gap that is not material. It would carry no `remand_owed` and no blocking item for blue. Today that is true only of remands ruled below impasse. Consider keying the route on `latestRemandOwed` for every gap.
4. **Grade movement could wait indefinitely on the lens.** `auditSpent` is what stops the lens-first deferral from repeating.
5. **The author's closing word** (`--as`) and the raiser's text road at impasse lose their use. Text answers remain only for close proposals.
6. **Fuzz run length** needs a new bound, probably `maxEpochs`.
7. **What `--smoke` means** once `--k-max 2` is gone, including the "must still reach an impasse" rationale.

Items 1, 3 and 4 come from reading the routing code, not from running it.

---
## Surprises: same words, another sense; do not sweep
- **`K`/`k`:** `sweepPart.K`/`Of` in the fuzz (`sweeptally_test.go:48-108`, `bridgedrive_test.go:26`, `fuzz_test.go:3518`, `:10085-10213`, `sweeptally_merge_test.go`); the `k` CTE in `R/recordsql/gapstate.go:388`, `:492`; `"key":"k"` fixtures; loop variables; `K-` computation ids and `[^K<n>]` notes
- **`kMax…`:** C++ constants `kMaxIds`, `kMaxPayload`, `kMaxFields` (`F/native/**`); `kMaxInputHeight`, `kMaxGutterWidthAbsolute` (`plans/ocr-*`); vocab.txt and `*.traineddata`
- **"exchange":** the product name in every import path; the nativehelper IPC `exchange()`; "The exchange is TOOL-MEDIATED" (research-protocol skill); `blue-researcher-body.md:18`, `:42`; the propose→rule exchange (`R/motion.go`, `motionview.go`, `T/internal/report/motions.go:11`); `RULING_BINDS_BOTH`; `record.proto:532`, `:2272`; `estoppel.go:167`; `onegapperclass.go:295`; `proposal.go:292`; `seat-command-triggers.md:121`; `why-a-seat-stops.md:146`
- **"stalled"/"stall":** a stalled run (`universe-board.py:89`); a stalled plan (`debate.js:1078`); `stallAfter` and the ticker in `fuzz_test.go:7978-8123`; the `stall` move in `termination_test.go:36-156` (UNVERIFIED); seat-timing stalls (`R/seattiming.go:9`, `C/timing.go:16-28`, `views.go:204-206`); gray-area ledger. The pattern also matches "installed" and `ClassTally`, so use `\bstalled`.
- **`Unresolved`** on BlueSitting, PositionUnresolved, RunUnresolved and citations is not `GapExchanges.Unresolved`.
- **`lensAudit()`** at `T/internal/seatprobe/boards.go:518` is a board, not the exchange field.
- **Already stale:** "mints per lens" in `lead-judge.md:93` and `F/docs/propagation-and-anchoring.md:118`; `partbresidue_test.go`'s comment "15 of the 31", where the table has 34 rows.

---
## Searches to re-run
From the repo root:
```
git grep -ciE 'impasse'
git grep -cE '\bK\b|KMax|kMax|k-max|k_max|kmax'
git grep -nE -- '--smoke|k-max|kMax|KMax|max-epochs|maxEpochs' -- ':!plugins/frank-exchange-of-views/tools' ':!plans/historical'
git grep -nE "below its limits|at its limits|its limits|run's terms|run's TERMS|remand limit|second remand|one remand|remand past the limit|REMAND PAST THE LIMIT|remand_stage"
git grep -niE '\bimpasse' -- scripts .github docs AGENTS.md CLAUDE.md MEMORY.md README.md law shared projects ideas feov-memory plugins/gray-area plugins/prosthetic-conscience research run-archive
git grep -nwiE 'exchange|exchanges|exchanged' | sed 's/frank-exchange-of-views//g' | grep -iw 'exchange[sd]*'
git grep -nE 'exchange\(s\) \([0-9]+ stalled' -- plugins
```
From `plugins/frank-exchange-of-views/tools`:
```
git grep -niE 'impasse' -- '*.go' '*.proto' '*.sql' '*.json' ':!*_test.go'
git grep -nwE 'KMax|kMax|k-max|kmax|k_max|KMAX|RunParams|DefaultParams|paramsIn|Params|\.params\(\)'
git grep -nE '"k"|rc\.K\b|\.K\b|\bK:|--k\b' -- '*.go' '*.md' '*.golden'
git grep -nE 'DOCKETING_CAUSE|DocketingCause|\.Cause\b|GetCause\(\)|docketing_cause'
git grep -nwE 'GapExchanges|exchangesOf|exchangeFold|Counted|impasseOf|auditSpent|lensGoesFirst|remandPastLimit|routeOf|route[A-Z]\w*' -- ':!*_test.go'
git grep -nE '\b[sS]talled\b'
git grep -nE 'EarlyDockets|DocketOrderAudit|docket-order|EarlyDocket\b'
git grep -nE 'fuzzRunConfig\(|limitSeed|forcedEpochLimit|kMax|k-max' -- releasegate/fuzz
```
Archives, per tarball, to stdout: `tar xzOf <tarball> <dir>/inputs/run-config.json | grep -E '"(k|kMax|maxEpochs|eventSchema|mintBudget)"'`

**Limits of this census**
- Line numbers come from grep and reading, not a compiler. Deleting the two `Params` fields and building will confirm heading 1.
- `R/dispatchnext.go`, `R/closingowed.go` and `R/grademovement.go` were read only in part.
- Some test names above are abbreviated with "…"; the line numbers locate them.
