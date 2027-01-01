# Census for impasse-removal.md: every carrier and consumer of `k`, `kMax` and impasse

Taken on main at e53468b1c by reading and searching; no test, build or generator was run for it.
Heading 9 was added on 2026-12-31 for the three rulings in `impasse-removal.md` §III.0; its searches
were run, and its archive figures come from a read-only scan of the tarballs. Its block on where a
ruling is rendered is of 2027-01-01, for rulings 4 to 6: searched and read at ab6f21e3f, where `T/`
is as at e53468b1c.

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
4. **Stored history holds the word `impasse`.** 13 archived runs have an impasse docketing. The enum value is deleted and no value is kept for history; the archived docketings are dropped by the translation and named (heading 7). Ruling 2 puts `epoch_limit` in the enum (heading 9).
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
- It is a research-skill flag, not a setup flag. `F/skills/research/SKILL.md:7` defines it as lanes 1, `--k-max 2`, the cheapest model on both tiers, laneFloorOverride.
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

**What else replay passes through**
- Translation 4 writes archived bench words as {sided_with AUTHOR, disposition not_a_defect}. That is valid only because the impasse arm of `AnswerWord` (`R/benchanswer.go:285`) yields `not_a_defect`. The arm is re-keyed to `final_sitting` (heading 9), which no archived docketing carries, so those rulings no longer validate: they are dropped with their docketings, as the plan's §III.5 states.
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
## 9. The limit's docket, the remand bound and the smoke limit (rulings of 2026-12-31 and 2027-01-01)

Searches run at e53468b1c from `T/` unless a path says otherwise. "Changes" means the site is edited for the rulings; "relied on" means the design rests on it as it stands.

**The cause's readers**
- Search: `git grep -nE 'DOCKETING_CAUSE|DocketingCause|\.Cause\b|GetCause\(\)|docketing_cause|\.cause\b' -- ':!*_test.go' ':!*.pb.go' ':!*_gen.go' ':!*.golden' ':!*.sql'`
- `R/recordpb/record.proto:2742`, `:2753-2758` the enum, the column's `why`, the message comment `:2721-2727` and the CHECK's `why` `:2730`. Changes: `impasse` out, `epoch_limit` in.
- `R/dispatch.go:201` `docketingEntry.cause`; `:481-492` `toBench`; `:601`, `:603` the two impasse writes; `:608` grade movement; `:522` proposal. Changes: `:601` writes the new cause; `:603` goes with `routeRedocket`.
- `R/dispatchnext.go:124` writes the row from the plan's entry. Relied on; its comment `:116-119` changes.
- `R/docketing.go:30`, `:254`, `:400`, `:415-416` the fold and the read by spelling. Relied on.
- `R/docketing.go:455-469` `requireDocketingShape`: a docketing holds a proposal exactly when its cause is `proposal`; one docketing stands per gap; a proposal in its window outranks any other cause. Relied on: an `epoch_limit` docketing is refused on a gap a docketing or a proposal stands on, so a gap held by a grade-movement docketing or a proposal at the limit gets that ruling alone.
- `R/docketing.go:613-616` `closingTakesText`. Changes: the impasse arm goes; no text is taken at the new cause.
- `R/docketing.go:662` the author's `--as`, admitted only at impasse. Changes: admitted at the new cause.
- `R/benchanswer.go:28`, `:176` `Positions.Cause`; `:197` the pair (every cause but grade movement). Relied on.
- `R/benchanswer.go:203` the text side at impasse. Changes: no text side at the new cause.
- `R/benchanswer.go:231` `AuthorWord`; `:285` the author arm of `AnswerWord`. Changes: keyed on the new cause.
- `R/benchanswer.go:133`, `:247`; `R/benchgrade.go:80`, `:105`, `:149`; `R/grademovement.go:103`; `R/record.go:1829`: keyed on grade movement. Unchanged.
- `R/closingowed.go:217`, `:240`, `:303`: both closings are owed at every cause but grade movement. Relied on.
- `R/docketing.go:274`, `R/author.go:188`: concessions, keyed on "not grade movement". Relied on.
- `R/docketing.go:478`, `:541`: the proposal a docketing holds; the freeze. Unchanged.
- `R/lensturn.go:123` `EarlyDockets`. Deleted (heading 2).
- `R/archivedocket.go:13-30` `DocketingCauseAt`; `R/migrate/docketing.go:167-173`. Changes (heading 7).
- `R/passblockers.go:557-569`, `:915`; `R/sitting.go:573`; `T/internal/report/motions.go:47`: print the cause's word. Relied on; goldens change.
- Tests: 121 hits of `DOCKETING_CAUSE_(GRADE_MOVEMENT|PROPOSAL)` in 60 test files, beside the 88 files of heading 5.

**Everything that reads the final sitting**
- Search, from the repository root: `git grep -lE 'final_sitting|FinalSitting|isFinalEpoch|EpochLimitReached|epoch_limit_reached|epochLimitHeldTheBench|closingsOnlyFor|closingsOnly|requireClosingsOnlySitting|HeardInTime|HeardAtTheExit|lensSitsAfter|partiesSitAfter|requireSitsAfter|OCCASION_TERMINAL|docketStandingProposals|closingsAtTheLimit|limitHeldTheHearing|benchBlockers|blueHeldOut|BlueHeldOut' -- . ':!plans' ':!run-archive'`
- Result: 26 non-test source files, 12 agent definitions in each of `F/agents/` and `F/agents-claude/`, 41 test files, 12 golden and simulator files.
- `R/dispatch.go:112-123` `FinalSitting`, `EpochLimitReached` and their `desc` text; `:359-360`; `:546-636` the routing loop; `:859-862` a docketing standing in the epoch that holds blue out readies blue for its closing alone, and the run is not at its limit there; `:863-873` the ending a sitting early; `:874-897` the final sitting's parties; `:908-918` a remand's exchange that cannot be had; `:926-950`; `:958-981` `HeardInTime`; `:1001-1046` `epochLimitHeldTheBench`. Changes: the routing loop and the early ending; the `desc` text of `docket`. The rest is relied on.
- `R/remand.go:319-345` `routeOf`. Changes: it takes whether an exchange can still be had.
- `R/viewjson.go:1220`, `:1613`; `R/available.go:50`, `:278-346`: the work lists read `routeOf`, `blueHeldOut` and `closingsOnlyFor`. Change with `routeOf`.
- `R/actjudge.go:50-80` `requireClosingsOnlySitting`; `:91-93` `closingsOnlyFor`. Relied on: a party's sitting at the final epoch admits a closing and nothing else, so no concession lands there. In the epoch that holds blue out only blue is held to its closings (`:71-76`): a lens's sitting there is ordinary, so a raiser's close of a docketed gap lands and ends the docketing.
- `R/sitsafter.go:28-45`, `:93-129` `requireSitsAfter`. Relied on: it refuses a remand and an applied statement of the raiser's at the terminal and assembly sittings, and in a dispatched sitting whose next epoch is closings-only.
- `R/benchsitting.go:60-67` `docketFirst`; `:83-98` `benchHeld`; `:100-137` `benchConvened` (terminal and assembly: every standing docketing). Relied on. No bound on the docketings of one sitting exists.
- `R/sitting.go:548-584` the bench's items, from the gate's list; `:590-600` a closings-only sitting's items. Relied on; `:560-576` the remand suffix is restated.
- `R/record.go:309-313` and `R/docketing.go:335-362`: the exit's register dockets standing proposals. Relied on.
- `R/passblockers.go:33`, `:42-43` `material_gap`, `closing_owed`, `docketed`; `:1073-1100` `requireBenchMotionsRuled`. Relied on.
- `R/verdict.go:48-52`, `:129-150`. Relied on: CEILING however the bench rules. Comment `:129-131` changes.
- `R/retirement.go:342-374` ruling news: a ruling that leaves a material gap open is news to its lens. Relied on: a ruling for the raiser at the new cause is such a ruling and takes the arm for a ruling that sides with a party and holds no proposal (`:371-372`), which names it by the ruling's word; no lens sits after the exit. The comment's list of such rulings (`:342-347`) gains this one.
- `R/engagement.go:116-124`, `:160-165` the last epoch blue answers in. Relied on for the smoke's floor; read, not run.
- `R/positionheard.go:27-36`, `:142-166`. Changes: ruling 1's words.
- `C/chair/dispatch.go:70` prints "nobody is dispatched, and the run ends CEILING" for an empty plan at the limit. Check its words against a plan that dockets.
- `C/motion/verbs.go:46-53` `finalSittingSays`; `C/motion/propose.go:117`, `:129`. Relied on: a proposal is refused at the final sitting.
- `C/seat/help/dispatch.md:17-25` and `help_gen.go:66`. Changes.
- `F/skills/research-protocol/scripts/debate.js:876-883` `owesClosing`, `closingsOnly`; `:901` the chair's line; `:958-965`, `:1052-1055` the closings at the limit; `:1085`, `:1102` the outcome; `:1123-1127` the terminal sitting. Changes: `:901`. The rest is relied on.
- `F/skills/research-protocol/scripts/debate.py:486-487` breaks on an empty plan; `:536-558` the bench's parties and the assembly sitting; `:560-564` the outcome. It convenes no terminal sitting. Read, not run: after the closings its chair sits again and the assembly rules what stands.
- `scripts/agentgen/src/red-chair.md:12`, `lead-judge.md:40-46`, `:83`; the generated definitions. Changes.
- `T/internal/seatprobe/production.go:64` a staged plan. Unchanged.
- Tests that already reach the final sitting: `C/finalclosings_test.go`, `C/epochlimitexit_test.go`, `C/exitdockets_test.go`, `R/sitsafter_test.go`, `R/epochlimit_test.go`, `R/m38heldout_test.go`; fuzz `forcedseeds_test.go:30` `limitSeed` (a limit of 2, `fuzz_test.go:6867`), `fuzz_test.go:8258`.
- The 53 test, golden and simulator files of the search above, with each file's hit count (file names as the search printed them; `fuzz` is `T/releasegate/fuzz/`):
  - 30 `R/testdata/seeded_sitting_delivery_answers.golden`; 21 `R/m38heldout_test.go`; 18 fuzz `proposalgates_test.go`; 17 `F/tests/simulator/debate.test.mjs`; 15 fuzz `fuzz_test.go`; 13 `C/epochlimitexit_test.go`; 9 `R/sitsafter_test.go`; 8 simulator `o3-chair5-relays.json`; 8 `C/finalclosings_test.go`; 7 fuzz `positionheard_test.go`; 7 `R/epochlimit_test.go`; 5 fuzz `partygates_test.go`; 5 `C/exitdockets_test.go`; 4 `R/withheldpass_test.go`; 4 simulator `m3-chair3-relays.json`.
  - 3 each: fuzz `spotcheckstamp_test.go`, `proposal_test.go`, `lensturn_test.go`, `converseoracle_test.go`; difftest `projections_debate_changelog_citations.golden`, `manual_runs_every_help_page_live.golden`; `capture/dispatchparity_test.go`; `devcmd/enginegen/py_test.go`; `R/planstore_test.go`; `R/dispatchnext_test.go`.
  - 2 each: `seatprobe/promptsize_test.go`; `docket_ruling_requires_each_unconditional_field.golden`; `dashboard/judiciary_test.go`; `cost/seatbinding_test.go`; simulator `m16-chair6-relay.json`, `harness.mjs`.
  - 1 each: fuzz `termination_test.go`, `remandroute_test.go`, `partygatesplant_test.go`, `lifecycleseed_test.go`, `authorproposal_test.go`; `scorecard/remanded_test.go`; `report/archived_test.go`; `ids_stay_distinct_across_rounds.golden`; `a_repeated_act_names_its_answer.golden`; `debatejs/petition_test.go`; `integration/surface/fragmentdispatch_test.go`; `R/sittingstop_test.go`, `R/planexchanges_test.go`, `R/passblockers_test.go`, `R/passagreement_test.go`, `R/envelope_test.go`, `R/agentbinding_test.go`; `prompt-red-chair.golden`; `C/sitsafter_test.go`, `C/remandclosedsubject_test.go`, `C/dispatch_test.go`, `C/concessionmatrix_test.go`.
  - Restated by hand for the rulings, their subject being who sits and what is docketed at the limit: `R/epochlimit_test.go`, `R/m38heldout_test.go`, `R/sitsafter_test.go`, `C/epochlimitexit_test.go`, `C/finalclosings_test.go`, `C/exitdockets_test.go`, the simulator's limit cases and the first golden above. The tests themselves were not read for this census; the list is by hit count and file name.

**Where a bench ruling on a gap is rendered** (rulings 4 and 6: a ruling for the raiser at the limit leaves the gap open)
- Search, from `T/`: `git grep -nE 'DocketingsOf\(|RulingWord\(|DocketRulingGap\(|\.BenchClosure\b|docketWordSQL' -- ':!*_test.go' ':!*.golden'`
- Result: 30 lines in 18 files; 4 are in `T/internal/report/`. Each hit below was read at its lines; read, not run.
- `R/record.go:1746-1777` `RulingWord`, `rulingWord`: a docket ruling's word is its closing word, else "for " and the side it sided with (`:1766-1767`), else what it did with the moved grades. Relied on: a ruling for the raiser at the new cause holds `sided_with` and no closing word, so it reads "for raiser". `R/recordsql/views.go:503-504`, `:834-841` `docketWordSQL` spells the same for the motion view. Relied on.
- `R/benchanswer.go:82-87` `Stated`; `:279-296` `AnswerWord`. Relied on: with no text side at the new cause the raiser's position is stated by the record, and a ruling for it is given no word.
- `T/internal/report/motions.go:18`, `:27-31`, `:45-64` `docketingRow` (judgments.md, Motions): a docketing that holds no proposal prints its id, gap, cause word, basis, and "ruled <word> by <seat>" with the opinion; "NOT RULED" while it stands; "ended unruled" with the act that ended it. Relied on: this is where a ruling for the raiser is read. A docketing that holds a proposal is answered on the proposal's row (`:24-34`, `:94-132`), which prints no cause. No golden or test prints "ruled for raiser" today (`git grep -cE 'ruled for raiser|: for raiser' -- '*.golden' '*_test.go'` finds none). Goldens change with the cause's word.
- `T/internal/report/assemble.go:1126`, `:1209-1233` (debate.md, LEAD): each docket ruling of the bench's, by epoch, with the gap, the word, the principle, tension and review flag, and the opinion. Relied on.
- `T/internal/report/assemble.go:996-998` `closureDetail` (docket.md, closure index): a gap the bench closed prints "closed by the bench's ruling" with the closing word and a pointer to debate.md. Relied on for a ruling for the author.
- `T/internal/report/assemble.go:845-863` (docket.md, open gaps): the open block prints the problem, location, grades, regrades, required fix, acceptance check, mint reason and readings, and no ruling. Unchanged under the plan's recommended answer; unchanged by this plan (§III.0: the line per bench ruling was not chosen).
- `T/internal/report/assemble.go:720-741` `riskMatrix` and `T/internal/report/basis.go:57-88` `basisTable` (report.md): one row per open gap, and at a CEILING or a halt one "Open material defect" row per open material gap, linking to the board. Neither reads a ruling. `T/internal/report/basis.go:11-23`: tool-written report text is the subject's. Unchanged; unchanged by this plan (§III.0: the ruling's word in the basis table was not chosen).
- `T/internal/report/layout.go:196-199` the Motions row; `:198` its path text names "at impasse" (also under heading 2). Changes. `:210-234` run.md's five sections: none holds a ruling. `T/internal/report/layoutview.go:194-200` `LayoutDescription` and `T/internal/cli/bench/assemble.go:15` render the layout into the bench's `assemble` help and the synthesizer's definition; the path text is in `T/internal/difftest/testdata/manual_runs_every_help_page_live.golden`.
- `R/recordpb/record.proto:2255-2256` the `means` of `SIDED_WITH_RAISER` and `SIDED_WITH_AUTHOR`; the raiser's says the bench applies its statement. `C/motion/docketrule.go:29-30` the `--for-raiser` and `--for-author` flag lines, which name impasse. Changes: wording, with the plan's §III.3.
- Readers outside the document set, each keyed on `Ruled()` or the ruling's word and on no closing word: `T/internal/dashboard/model.go:480-484` (a tally by word); `T/internal/scorecard/scorecard.go:330-338`; `T/internal/graph/graph.go:90-100`; `T/internal/verify/verify.go:326-330` (gaps with a disposition); `T/internal/capture/capture.go:1492`, `:1529-1534` (precedent rows); `T/internal/view/view.go:550`, `:658-665` (the seats' debate view), `:344-346` (a bench closure on the gap view); `C/motion/docketrule.go:118`, `C/motion/verbs.go:424` (the ruling's echo). Relied on. `R/gapacts.go:323`, `R/viewjson.go:1897`, `R/gapstates.go:125` and `R/replay.go:284-294` were not read past the search's line.

**The name `epoch_limit`, and the candidates it beat**
- Search, per pattern, case-insensitive hit counts in `T/`, `F/skills/`, `F/agents/`, `scripts/agentgen/src/` and `terms.json` (no pattern has a hit in `terms.json`):

| Pattern | `T/` | skills | agents | agentgen src | What a hit means |
|---|---|---|---|---|---|
| `final_sitting`, `FinalSitting`, "final sitting" | 194 in 39 files | 12 in 2 | 26 in 12 | 0 | the chair sitting that opens the run's last epoch (`Plan.FinalSitting`), in every hit read; `R/dispatch.go:877` says "a final-sitting docketing" of any docketing standing at that plan. It names a sitting, not what docketed the gap, and is false of a row written in the epoch that holds blue out (plan ruling 5). Rejected as the cause; kept as the sitting's name |
| `epoch_limit`, `EpochLimit`, "epoch limit" | 293 in 71 | 27 in 4 | 6 in 2 | 2 in 2 | the term `maxEpochs`; `epoch_limit_reached` is the plan's "the limit leaves a readied party undispatched", true at the final sitting and a sitting early (`R/dispatch.go:869-872`). No enum value, column or event type is named `epoch_limit`; the one bare hit is a fuzz report field (`releasegate/fuzz/sweeptally_test.go:117`). The same term, extended: the cause says the epoch limit docketed the gap, as `grade_movement` and `proposal` name what docketed theirs. Chosen |
| `sitting_limit`, "sitting limit" | 19 in 5 | 0 | 0 | 0 | a retired event type, a per-sitting call bound (`record.proto:310-313`, `:818`; `R/migrate/entries.go:35-40`). Another sense, reserved |
| `_ceiling`, `CAUSE_CEILING` | 33 in 21 | 0 | 0 | 0 | the run's outcome and the plan's `ceiling`. A fact about the run, not a gap |
| "last sitting", `LastSitting` | 80 in 40 | 1 in 1 | 9 in 8 | 1 in 1 | a seat's own latest sitting ("since the lens's own last sitting"). Another sense |
| `at_exit`, `AtExit`, "exit docket" | 16 in 7 | 0 | 0 | 0 | the terminal bench sitting after the debate (`HeardAtTheExit`); the exit's own docketing of a proposal has cause `proposal` |

- `terminal` is the bench sitting's occasion (`OCCASION_TERMINAL`), the sitting that rules the docketing, not why the gap is docketed.

**Archives: where each run ended, and what stood open** (scan of each tarball's stored record and config; 45 tarballs, 39 with a `record.db`, 21 with stored plans)
- Every archive that states its terms states `maxEpochs` 12.
- 18 archives at `kMax` 2 store their plans. 9 reached sitting 12. 8 ended on a PASS, at sittings 2, 2, 7, 8, 9, 9, 10 and 12. One ended UNVERIFIED at sitting 7 and one holds no outcome (sitting 6).
- 8 archives' last plan says `epoch_limit_reached`. `material_gap` blockers on that plan: is-91-prime-1565 1; mersenne-31-prime-sum 1; 2026-11-04 eiffel 2; 2026-11-11 eiffel 2; 2026-12-09 great-wall-leo-visibility 4; 2026-12-17 great-wall-leo 5; bundle-store m37 1; bundle-store m38 3.
- Remands, from each stored record's own `remand` view: one remanded gap in each of m35, m37, m38, 2026-11-04 eiffel, 2026-11-11 eiffel and 2026-12-09 great-wall-leo-visibility; no gap with two remand rulings in any archive. The 10 oldest records hold no `remand` view and no `remanded` value in the tables searched.
- Limits: these are the records as stored, each under its own schema; the migrated records are read by the per-archive test at build.

**What a smoke at `--k-max 2` reached that a low limit does not** (read from the routes; heading 2)
- A docket sitting the plan convenes mid-run (`OCCASION_DOCKET`).
- A ruling for the raiser that applies its text, and the lens's audit of it (`lensSitsAfter`).
- A remand, its owed exchange (`routeRemandOwed`, `remand_owed`) and the second remand's refusal.
- The author's concession on a tool-written docketing (the raiser's is reached only in the epoch that holds blue out, plan ruling 5), and any sitting after a ruling.
- At a low limit, the chair's PASS and a VERIFIED or QUALIFIED assembly.

---
## Behaviour changes the plan must decide
Items 1, 2 and 7 are ruled (2026-12-31), and item 5 with the rest of item 1 (2027-01-01); `impasse-removal.md` §III.0, and heading 9 here.
1. **Reaching the bench.** A material gap gets there only by an author's proposal or by grade movement. Otherwise it stays in `routeDebate` until the sitting limit. A gap blue ignores still advances its exchange count each epoch, so the no-progress valve should not fire on it. *Ruled: an open material gap is docketed (cause `epoch_limit`) by the first plan after which no exchange can be had on it: the final sitting's, and, for a gap that waits on blue's act, the plan of the epoch that holds blue out. A gap a docketing or a proposal already holds is not docketed a second time.*
2. **Second remands** lose their only bound (finding 2). `remand_stage: spent` becomes unreachable. *Ruled: every remand counts, so the bound and `spent` stay.*
3. **A remanded material gap** would never take `routeRemandOwed`, which needs `Impasse` or a gap that is not material. It would carry no `remand_owed` and no blocking item for blue. Today that is true only of remands ruled below impasse. Consider keying the route on `latestRemandOwed` for every gap.
4. **Grade movement could wait indefinitely on the lens.** `auditSpent` is what stops the lens-first deferral from repeating.
5. **The author's closing word** (`--as`) and the raiser's text road at impasse lose their use. Text answers remain only for close proposals. *Ruled: the author's word is keyed on the new cause; the raiser states no text there, and a ruling for the raiser writes nothing and leaves the gap open.*
6. **Fuzz run length** needs a new bound, probably `maxEpochs`.
7. **What `--smoke` means** once `--k-max 2` is gone, including the "must still reach an impasse" rationale. *Ruled: a low sitting limit.*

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
git grep -nE 'DOCKETING_CAUSE|DocketingCause|\.Cause\b|GetCause\(\)|docketing_cause|\.cause\b' -- ':!*_test.go' ':!*.pb.go' ':!*_gen.go' ':!*.golden' ':!*.sql'
```
From the repo root, for heading 9:
```
git grep -lE 'final_sitting|FinalSitting|isFinalEpoch|EpochLimitReached|epoch_limit_reached|epochLimitHeldTheBench|closingsOnlyFor|closingsOnly|requireClosingsOnlySitting|HeardInTime|HeardAtTheExit|lensSitsAfter|partiesSitAfter|requireSitsAfter|OCCASION_TERMINAL|docketStandingProposals|closingsAtTheLimit|limitHeldTheHearing|benchBlockers|blueHeldOut|BlueHeldOut' -- . ':!plans' ':!run-archive'
git grep -ciE 'final_sitting|FinalSitting|final sitting' -- plugins/frank-exchange-of-views scripts/agentgen/src
git grep -niE 'sitting_limit|SittingLimit|sitting limit' -- plugins/frank-exchange-of-views/tools
```
From `plugins/frank-exchange-of-views/tools`, for heading 9's ruling renderers:
```
git grep -nE 'DocketingsOf\(|RulingWord\(|DocketRulingGap\(|\.BenchClosure\b|docketWordSQL' -- ':!*_test.go' ':!*.golden'
```
Archives, per tarball, to stdout: `tar xzOf <tarball> <dir>/inputs/run-config.json | grep -E '"(k|kMax|maxEpochs|eventSchema|mintBudget)"'`

**Limits of this census**
- Line numbers come from grep and reading, not a compiler. Deleting the two `Params` fields and building will confirm heading 1.
- `R/dispatchnext.go`, `R/closingowed.go` and `R/grademovement.go` were read only in part.
- Some test names above are abbreviated with "…"; the line numbers locate them.
