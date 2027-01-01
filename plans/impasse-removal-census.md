# Census for impasse-removal.md: every carrier and consumer of `k`, `kMax` and impasse

Every heading is searched and read on the tree of 7e8885846, which is main as the plan's branch
holds it: each search below was run there, and each count and line number is that tree's. No test,
build or generator is run for any heading, and nothing under `T/releasegate/` is run for heading
11. Heading 9 holds the searches for rulings 1 to 6 and 12 of `impasse-removal.md` §III.0, headings
10 to 12 the texts about the limit, the fuzz's tallies and the claims taken by reading, heading 13 the
searches for ruling 10, and heading 14 the searches for every text that says how a run ends, how
a gap reaches the bench, or what a party or the bench may do at a docketing. The archive figures
of headings 9 and 13 are from a read-only scan of the tarballs and of the stored records.

**Path prefixes**:
- `F/` = `plugins/frank-exchange-of-views/`
- `T/` = `F/tools/`
- `R/` = `T/internal/record/`
- `C/` = `T/internal/cli/`

Paths with no prefix are repo-root relative. "Survives" means the site does not need k, kMax or impasse.

**Verdicts.** In headings 1 to 8 each line ends with its verdict under the plan: **deleted**;
**changes** (edited for the plan, with the plan section that holds the edit where one does);
**survives** (needs none of `k`, `kMax` or impasse and is not edited); **regenerated** (a generated
mirror or a golden, rewritten by its generator and read); **fixture** (a test file that dockets a gap
by the deleted cause and moves to the shared helper of the plan's §III.4, but for the tests the
"subject" block of heading 5 names and the files heading 9 lists as restated by hand);
**rewritten** (a test whose subject changes, rewritten by hand). A sub-list takes the verdict of the
line above it.

## Findings that shape the plan
1. **There is one arithmetic read of both terms:** `R/remand.go:131`, `return stalled >= p.K || len(since) >= p.KMax`, in `impasseOf`. Everything else threads `Params` to it or reacts to its result.
2. **The one-remand limit exists only through impasse.** `countedRemands` counts a remand only if the gap was at impasse when ruled. Without impasse, a second remand is never refused, and proposal → remand can repeat until the sitting limit.
3. **The run-config decode is strict.** Deleting the Go fields makes any run directory whose config states `k` or `kMax` unreadable until it is migrated.
4. **Stored history holds the word `impasse`.** 13 archived runs have an impasse docketing. The enum value is deleted and no value is kept for history; the archived docketings are dropped by the translation and named (heading 7). Ruling 2 puts `epoch_limit` in the enum (heading 9).
5. **The sitting limit's logic reads neither term** (heading 8).
6. **87 test files use `DOCKETING_CAUSE_IMPASSE`, most as the generic "docket this gap" fixture.** That is the largest mechanical cost of deleting the enum value; the deletion fails each at compile, so none can be missed.
7. **The fuzz sweep's run time rests on k=1, kMax=2.**

---
## 1. K / KMax: declarations, reads, writes

**Declare and read**
- `R/params.go:10-12` docs; `:16` "A smoke run is KMax = 2" **Deleted** (§III.1).
- `R/params.go:18-19` fields `K` (`json:"k"`), `KMax` (`json:"kMax"`) **Deleted.**
- `R/params.go:25` `DefaultParams{K:2, KMax:6, MaxEpochs:12}`; `:27-34` comment **Changes:** `MaxEpochs` alone stays, with its default; the comment is restated.
- `R/params.go:35` `RunParams`; `:39-67` `paramsIn`; `:46` the `gapLimit` refusal text; `:57`, `:60` the reads and the below-1 refusals. (`:63` MaxEpochs STAYS.) **Changes:** the `k` and `kMax` reads, their refusals and `gapLimit` are deleted; `RunParams` and `paramsIn` stay for `MaxEpochs`.
- `R/runconfig.go:55-58` `RunConfig.K`, `.KMax` (`*int`); the strict decode is `DecodeRunConfig`, about `:152` **Deleted** (the two fields); the strict decode **survives** and then refuses either key (§V 2l).
- `R/writeview.go:47-48` `runFiles.params()` **Survives.**

**Arithmetic and the `p Params` threading that exists only to reach it**
- `R/remand.go:103-132` `impasseOf`; `:87` `countedRemands` **Deleted** (§III.2).
- `R/impasse.go:143` `Exchanges`; `:175` `exchangesOf`; `:200` `lensGoesFirst`; `:215` `auditSpent` **Changes:** `Exchanges` and `exchangesOf` lose the `Params` argument; `lensGoesFirst` is deleted; `auditSpent` gives way to the once-per-movement test (§III.2, grade movement).

**Callers that load params for impasse**
- `R/remand.go:185` (`requireRemandWithinLimit`) **Changes** (ruling 1: no terms are loaded).
- `R/positionheard.go:142` **Changes** (ruling 1).
- `R/lensturn.go:94` (`EarlyDockets`) **Deleted.**
- `R/viewjson.go:1220` (`workGapStatesOf`) **Changes:** it loads the terms for `MaxEpochs`, which the new fact of `routeOf` reads.
- `R/dispatch.go:258` → `foldPlan` → `:400`. This one also needs MaxEpochs, so it stays in reduced form. **Changes.**

**Callers that load params for MaxEpochs only (STAY)**
- `R/actjudge.go:62`, `R/dispatch.go:974` (`HeardInTime`), `R/verdict.go:134`, `R/viewjson.go:1608` **Survive.**

**Flags and setup**
- `T/internal/flags/names.go:296-298` (`K = "k"`, `KMax = "k-max"`); `:353` the setup flag list **Deleted.**
- `C/setup.go:30` vars; `:59-60` into Config; `:84` `--k` help ("default 2"); `:85` `--k-max` help ("default 6; a smoke run passes 2") **Deleted**; the `--max-epochs` line at `:86` **changes** (heading 10).
- `T/internal/setup/run.go:36-38` Config fields; `:293-299` defaults and overrides; `:311` writes K, KMax and MaxEpochs to run-config.json **Changes:** the two fields, their defaults and overrides are deleted; `MaxEpochs` is written alone.
- Setup has no validation for these two: a value ≤0 silently means the default. Only max-epochs is gated (`:133-136`). The `--max-epochs` gate **survives**; the two unvalidated flags are deleted.

**What `--smoke` sets**
- It is a research-skill flag, not a setup flag. `F/skills/research/SKILL.md:7` defines it as lanes 1, `--k-max 2`, the cheapest model on both tiers, laneFloorOverride. **Changes** (§III.1).
- `scripts/universe.sh:998` passes ` --k-max 2` on the agy path; `:1003` passes ` --smoke` on the Claude path. `:998` **changes**; `:1003` **survives**.
- `--k` is on `setup` but missing from the skill's argument hint. **Moot:** the flag is deleted.

**Comments naming the terms**
- `T/internal/capture/capture.go:2218`; `T/internal/capture/lanecoverage.go:23`; `R/remand.go:33`; `R/dispatch.go:355` **Change:** each comment is restated.

**Proto, events, SQL**
- No proto field, event or SQL column stores either value. **Survives:** nothing to change.
- The only carrier is an enum gloss: `R/recordpb/record.proto:2756` `DOCKETING_CAUSE_IMPASSE = 1 [(means) = "the gap's exchanges reached k stalled or k-max in all"]`. **Changes:** the value is deleted and `DOCKETING_CAUSE_EPOCH_LIMIT` is added (§III.2).
- It is mirrored in `R/recordpb/annotations_gen.go:400`, `R/recordpb/record.pb.go:9290` and `R/recordsql/testdata/schema.sql:474`. **Regenerated.**

**Plan fields and `why` strings**
- The plan stores `max_epochs`; k and kMax are not in it. **Survives.**
- `R/dispatch.go:46-58` `ExchangeCount{gap_id,count,unresolved}` and `exchangeCountOf`; `:90` `Plan.Exchanges`; `:908` the fill **Survive:** the engine's valve and the proposal gate read them.
- `R/dispatch.go:79` `Docket`; `:94` `ToDocket` **Survive**; the comments at `:74-79` and `:86-89` **change**.
- `R/impasse.go:104-113` `Counted()`: the only printer of "%d exchange(s) (%d stalled)" and its NOT MEASURED variants **Changes:** it prints "N exchange(s)" with no stalled count.
- `why` lines in `R/dispatch.go`:
  - `:586` "below its limits" **Changes.**
  - `:588` limits count from the bench's ruling **Changes.**
  - `:594` lens first **Changes:** the line is grade movement's deferral alone.
  - `:601` "at impasse … docketed for the bench" **Changes:** the limit's docketing (§III.2).
  - `:603` docketed again, to be closed **Deleted** with `routeRedocket`.
  - `:637` "at impasse … and remanded by the bench" **Changes.**
- `Counted()` is also used by `R/proposal.go:210-211`. The call **survives**; its text changes with `Counted()`.
- `R/dispatch.go:192-195` `impasseBasis` ("at impasse under the run's terms — the exchanges on %s reached their limit…"). This is STORED as `Docketing.basis`. **Changes:** replaced by the limit's basis.

---
## 2. Impasse-only code, and what survives

**Counting and state**
- `R/impasse.go:41` `Stalled`; `:42-44` `Impasse`; `:66-68` `lensFirst`; `:75-77` `remandSittings`. `Stalled`, `Impasse` and `lensFirst` are **deleted**; `remandSittings` **survives** and holds every remand sitting (ruling 1).
- `R/impasse.go:86-88` `amended`, with `amendEndPlaces` `:493-512`. **Survives:** the fold reads it for where a round starts after an amend that ended a docketing (`R/impasse.go:439`, `:467`). Its second use, restarting the count in `countedRemands` and `impasseOf`, is deleted with them.
- `R/impasse.go:92-99` `exchangeRound.moved`; `:179`, `:184-187`; `:192-210` `lensGoesFirst`; `:212-232` `auditSpent` `moved` is **deleted** if §V 3 finds no other reader; the `Impasse` and `lensFirst` assignments (`:184-187`) and `lensGoesFirst` are **deleted**; `auditSpent` **changes** to the once-per-movement test.
- `R/impasse.go:298`, `:304-397`, `:412-426` the `movement` map inside `exchangeFold`. It feeds only `Stalled`/`moved`, so it looks impasse-only once "stalled" is no longer printed. **Inferred by reading, not compiled** (heading 12, C4). **Deleted** if the build and the reader search of §V 3 find no other reader; kept, and stated in the pull request, if they find one.
- `R/remand.go:13-43` doctrine comment; `:85-95` `countedRemands`; `:97-132` `impasseOf` The comment **changes**; the two functions are **deleted**.

**The remand limit**
- `R/remand.go:173-210` `requireRemandWithinLimit`; `:212-214` `RemandLimitRule`; `:216-229` `remandPastLimit`; `:245-267` `remandStage`, `remandSpent`, `remandStageOf` (`:256` the word "spent") **Change** (ruling 1): all stay, restated; `spent` as §III.2 states it.
- `R/record.go:1365-1375` the second-remand refusal **Changes** (its comment).
- `R/positionheard.go:142-166` the same refusal on an upheld position naming gaps; comments `:28-29`, `:70-71` **Changes** (ruling 1).
- `R/viewjson.go:833-841`, `:988`, `:1002-1005`, `:1242`, `:1248`, `:1366` the remand stage and limit on work lists **Survive.**
- `R/sitting.go:560-576` the bench item suffix "a remand of X is refused…" **Changes:** restated.
- `C/motion/docketrule.go:29-30`, `:33`, `:46`; `C/motion/verbs.go:231`; `C/motion/command.go:171`; `C/seat/verbs.go:348` (help and manual text) **Change** (§III.3).

**Routing (`routeOf`)**
- `R/remand.go:334` `Impasse && remandOwed`; `:336` `lensFirst`; `:338` `!Impasse` → `routeDebate`, which becomes unconditional; `:341-344` `routeRedocket`, `routeDocket` **Changes** (§III.2, `routeOf`).
- Constants at `R/remand.go:280`, `:281`, `:283` `routeRedocket` (`:283`) is **deleted**; `routeLensFirst` (`:280`) and `routeDocket` (`:281`) **survive**, their comments restated.
- `R/dispatch.go:585-589` the `x.Remand` split; `:595-603`; `:637`; comments `:74-76`, `:86-89`, `:105-106` **Change.**
- `R/available.go:278` `next` ("If this exchange leaves the gap at impasse…"), used at `:288-296`; `:338-341`; `:346-349` ("below its limits") **Change:** the seats' work-list text (§III.3).

**Branches on cause == IMPASSE (the author's closing word)**
- `R/docketing.go:613-616` `closingTakesText`, the raiser's text road. The close-proposal road there STAYS. **Changes:** the impasse arm is deleted.
- `R/docketing.go:662-664` the author's `--as` word is admitted ONLY at impasse; comment `:632-633` **Changes:** admitted at `epoch_limit`.
- `R/benchanswer.go:203` textual side; `:231` `AuthorWord`; `:276`, `:285-289` `AnswerWord` (the author's word, else `not_a_defect`); comments `:41-47` **Change:** keyed on `epoch_limit`, with no text side there; the close-proposal arm of the text side (`:205-207`) holds in every sitting but the terminal and the assembly (ruling 12; heading 9).
- The author's closing word is keyed on the cause and **survives**, keyed on `epoch_limit` (ruling 4); what goes is the raiser's text road at a tool-written docketing. Its carriers, each of which **survives** with its impasse wording restated:
  - `R/recordpb/record.proto:1118-1124` (`Closing.closure_class`)
  - `R/enums.go:255-261`
  - `C/blue/closing.go:14-23`
  - `C/lens/closing.go:23`, `:49`
  - `Positions.AuthorWord`

**Audit**
- `R/lensturn.go:79-138` `EarlyDocket`/`EarlyDockets` counts only cause IMPASSE. It backs capture's `docket-order` check: `T/internal/capture/lensturn.go:32-50` (`DocketOrderAudit`), registered at `T/internal/capture/capture.go:2020`. **Deleted**, with the check's registration.
- `EarlyLensDispatches` and the `lens-turn` audit in the same files SURVIVE.

**Archive fallback**
- `R/archivedocket.go:13-30` `DocketingCauseAt` returns IMPASSE when the cause is not grade movement. `R/migrate/docketing.go:166-175` uses it. **Changes** (§III.5).

**Text and comments in other Go files**
- `R/record.go:1810` refusal text: "if it needs the bench, it is docketed at impasse" **Changes** (§III.3).
- `R/demand.go:141` the live-answer demand: "puts it before the bench at impasse" **Changes** (§III.3).
- `R/closingowed.go:16`; `R/passblockers.go:547`; `R/dispatchnext.go:116`; `R/motion.go:188`; `R/blueanswered.go:18`; `R/keptgrade.go:18`; `R/verdict.go:131`; `R/dispatch.go:997`, `:1256` **Change:** comments and `why` text restated.
- `R/gapacts.go:196` ("a gap its author never acts on still reaches impasse"), `:220` ("the bench found a gap that was not at impasse", of an archived run) **Change:** code comments, read by no seat; `:196` is restated with the fold, `:220` names what that run's bench found and is described without the word (the raiser had not read the author's fix).
- `R/recordsql/views.go:285`, `:290`, `:390` (`:390` is historical) **Change:** comments restated.
- `C/chair/dispatch.go:16`, `:22-23`, `:31`; `C/seat/closure.go:41`; `T/internal/report/layout.go:198` **Change** (§III.3).
- `T/internal/seatprobe/boards.go:504`, `:779-782`, `:842`, `:877` (staged impasse docketings); `T/internal/seatprobe/build.go:281` **Change:** the staged boards dock by a proposal or at the limit, and their `Why` and `Basis` text is restated (§III.3).
- `R/recordpb/record.proto:322`, `:528`, `:684`, `:2325`, `:2436` (gloss "gaps that reached impasse"), `:2722`, `:2730`, `:2744`, `:2748`, `:2891` **Change.**
- Mirrors: `annotations_gen.go:120, 202, 276, 391, 400`; `schema.sql:142, 175, 269, 298, 474, 1749, 1754, 1864` **Regenerated.**

**What else reads exchange counts, and SURVIVES**
- **Proposal gate** (at least one counted exchange before a proposal): `R/proposal.go:154`, `:180-211` `requireExchangedOn`, which calls `exchangeFold` with no terms. Also `R/viewjson.go:998`, `:1246` and `R/available.go:300-306`.
- **The engine's no-progress valve.** The plan `key` covers `Plan.Exchanges`, so advancing counts are progress.
  - `F/skills/research-protocol/scripts/debate.js:405, 413, 428, 433` (schema); `:820`, `:827-842`, `:978-979`, `:1107`
  - `debate.py:60-63` (schema); `debate.py:570` `outstanding_gaps = len(last_plan["exchanges"])`
- **Remand owed:** `R/remand.go:134-149` `latestRemandOwed`, `:151-163` `remandsOwedOf` (its doc says it is "the same under every k"); `R/passblockers.go:368-381`, `:796-830`, `:848`, `:1058`; plan `remand_owed`; `R/available.go:191-263` The doc comment of `remandsOwedOf` **changes**.
- **Whose turn it is:** `lensTurn`, `lensRead`, `answeredRemand`, `pending`, `subjectClosed` (`R/impasse.go:60-74`); `partiesOnRoute` (`R/remand.go:347-365`); `R/blueanswered.go:47-60`
- **`Unresolved`** (NOT MEASURED); `gapSittingsOf` (`R/impasse.go:234-280`), used by `R/lensturn.go:54`
- `ClosingDispositions` (`R/remand.go:231-243`), used by `R/proposal.go:107`
- `T/internal/seatprobe/build.go:504` `exchangeOn`, which stages the proposal gate
- **Concession code** is keyed on "not grade_movement", not on impasse: `R/docketing.go:274`, `R/author.go:188`

---
## 3. The other causes, and shared code that must stay

**Shared by all causes**
- `R/dispatch.go:430-545` `docket`, `awaitClosings`, `benchReady`, `docketFirst`; `:554-576` `routeBench` **Survive.**
- `R/dispatch.go:478-492` `toBench`. **Survives**, its comment restated: it is called for the limit's docketing and for grade movement, and its `cause != GRADE_MOVEMENT` closings branch stays live, because the limit's docketing owes both closings.
- `R/dispatchnext.go:116-135` the writer; `R/docketing.go:443-472` `requireDocketingShape`; `:474` `docketingPair` **Survive**; the writer's comment (`:116-119`) **changes**.
- `R/closingowed.go:217-303` closing duties; `R/benchgrade.go:80-149`; the Docketing table, its triggers and `standing_docketing`; `T/internal/report/motions.go:47` ("cause %s") **Survive**; the cause word `motions.go:47` prints changes with the enum.

**grade_movement**
- `routeGradeMovement`; `R/dispatch.go:606-608`; `R/benchanswer.go:133`, `:197`, `:247`; `R/docketing.go:274`, `:541`, `:616`; `R/author.go:188`; `R/record.go:1829`; `R/grademovement.go:103` **Survive.**
- **Entanglement:** its route tests `x.lensFirst || x.lensAudit` (`R/remand.go:325`), and `lensAudit` is computed through `auditSpent` → `impasseOf`. It must be redefined without impasse. **Changes** (§III.2, grade movement).

**proposal**
- `routeProposal`; `R/dispatch.go:499-526` `onProposal`; `R/docketing.go:348`, `:455`, `:478`; `R/benchanswer.go:205-207` (text side of a close proposal); the tail of `closingTakesText` **Survives.** The text side of a close proposal gains one test, for the sitting it is ruled in (ruling 12; heading 9).

---
## 4. Seat-facing text

**agentgen sources (`scripts/agentgen/src/`)**
- `lead-judge.md:44` second remand at impasse refused; `:46`; `:74-75` "one remand at impasse"; `:83` whole paragraph, naming `k` and `kMax`; `:89` "Impasse is a fact about THE PARTIES…"; `:93` "the run's terms — exchanges per gap, mints per lens" (the mints half is already stale) **Change** (§III.3).
- `red-chair.md:12` "below its limits", impasse. `:18` survives. `:12` **changes**, its closing sentence on `ceiling` with it (heading 10).
- `fragments/blue-researcher-body.md:22` at impasse, and the closing word. `:28-40` (the remand exchange) survives. `:22` **changes**.
- `fragments/lens-duties.md:9`. `:8` survives. `:9` **changes**.
- Generated copies: `F/agents/*.md` and `F/agents-claude/*.md`, 13 seats each. "impasse" hits per file: lead-judge 13, each red-lens-* 8, blue-frontier/researcher/synthesizer 6 each, red-chair 5, blue-lane 1. Every copy also carries the glossary line "k-max counts them". **Regenerated** (`agentgen`).

**Seat help (`C/seat/help/`)**
- `dispatch.md:15`, `:19`, `:21` (`:23` survives); `regrade.md:9`; `closing-blue.md:9`, `:11`; `closing-red.md:9`, `:11` **Change**, and `dispatch.md:17` and `:25` with them (§III.3).
- "puts it before the bench at impasse": `close.md:21`, `mint.md:23`, `reproduce.md:31`, `verify.md:28` (same words as `R/demand.go:141`) **Change.**
- Text about stalls, movement or spending an exchange: `retire.md:13`, `question-split.md:11`, `question-cover.md:17`, `record.md:13`, `amend.md:17`, `regrade.md:15` **Change.**
- Generated: `C/seat/help_gen.go:16, 41, 46, 51, 66, 91, 141, 151, 171` **Regenerated** (`cmdtreegen`).

**Terms**
- `T/internal/terms/terms.json:219-221` `exchange` ("…and k-max counts them"); `:951-952` "movement (an exchange's)" ("which is what impasse counts"); `:957-958` `docketing` ("at impasse"). No separate entry exists for impasse, stalled, k or k-max. **Changes** (§III.3).
- Generated: `T/internal/terms/definitions_gen.go:14`, `:52`; `F/docs/vocabulary.md:178`, `:555`, `:559` **Regenerated** (`vocabgen`, `vocabdoc`).

**Engine**
- `F/skills/research-protocol/scripts/debate.js:52-57` the maxRounds refusal names k-max (asserted by `debate.test.mjs:81`) **Changes.**
- Prompts: `:741` judge position; `:905`, `:908` chair; `:916` blue ("null turns count toward its impasse"); `:920` bench **Change.**
- Comments: `:15`, `:18`, `:40`, `:821`, `:824`, `:839-842`, `:931` **Change.**
- No engine logic reads the terms or passes the flags. `debate.py` has no such text beyond the plan schema. **Survives**; the generated regions of `debate.py` follow `enginegen`.

**Skills, READMEs, docs**
- `F/skills/research/SKILL.md:4` argument-hint `[--k-max N]`; `:7` explanation and smoke rationale ("a smoke must still reach an exchange and an impasse"); `:38`; `:44` **Change** (§III.1).
- `F/skills/research-protocol/references/run-directory.md:73-78` **Changes** (§III.3; `:71-72` is under heading 10).
- `F/README.md:7`, `:9`; `README.md:154`; `AGENTS.md:106` **Change** (§III.1).
- `docs/local-development.md:274`, `:283`, `:436-437` **Change** (§III.1).
- `F/docs/seat-command-triggers.md:112` (`:110-111` survive); `F/docs/propagation-and-anchoring.md:117-118`; `F/docs/record-flow.md:64-65` **Change** (§III.3).

**Current `plans/` (design records, not consumers)**
- "impasse" hits: `findings-fold.md` 40 (`:720` names K/KMax); `findings-fold-census.md` 38; `roundless.md` 21 (the design source: §III.B.2, `:317-345`, `:490-520`, `:587`); `compute-and-show.md` 11; `gap-class-enum.md` 7; `feov-lens-bar.md` 5. One each: `contradiction-is-a-gap.md`, `question-drives-research.md`, `sitting-ends-at-write.md`, `generated-seat-constitutions/generated_seat_constitutions_input.md`, and `README.md`, in its row for this plan. **Survive** unedited: design records.
- Commands and prose using `--k-max 2`: `git grep -nE -e '--k-max|k-max 2' -- plans ':!plans/impasse-removal.md' ':!plans/impasse-removal-census.md'` finds 7 lines in 6 files. The commands are at `avenue-becomes-inquiry.md:604`, `contradiction-is-a-gap.md:3231`, `gap-class-enum.md:1645` and `question-drives-research.md:606`, and the prose at `ocr-end-to-end-evidence.md:14`, `:39` and `one-item-per-dispatch.md:174`. `question-drives-research.md:606` **changes**; the other five files are not edited (plan ruling 16; §III.1). Each file's own status line: `question-drives-research.md:3` approved for building; `avenue-becomes-inquiry.md:3` proposed, awaiting approval; `contradiction-is-a-gap.md:57` approved 2026-11-01; `ocr-end-to-end-evidence.md:3` proposed; `one-item-per-dispatch.md:3`, `:40` proposed, a direction and not an implementation plan; `gap-class-enum.md` states none and implements a ruling of 2026-10-18 (`:5-6`). Whether each is built is not read here.

---
## 5. Tests, fuzz, goldens
Counts are case-insensitive "impasse" hits, one per matching line. Names omit `_test.go`.

**`R/`**
- concessiontwins 54, remand 54, dispatch 14, dispatchnext 14, docketing 14, amendrestart 8, docketingstands 7, m38heldout 9, motionguards 6, proposalanswers 5 **Fixture.**
- 4 each: author, lensturn, m37replay, rulingnews, sittingstop **Fixture.**
- 3 each: benchorders, blockerowner, docketingend, proposalhelpers, storedsitting **Fixture.**
- 2 each: benchremovalseat, closingowed, docketruling, planstore, tombstone, tombstonerule **Fixture.**
- 1 each: available, closureview, enums, epochreach, lensowes, lockedaxes, m38replay, passblockers, planexchanges, reachingretire, replay, sittingdeliveryrender, standingroadsonce **Fixture.**
- `R/testdata/seeded_sitting_delivery_answers.golden` 7; `R/recordsql`: gapstate 11, store 1, schema.sql 7 The golden and `schema.sql` are **regenerated**, each changed line read; `gapstate` and `store` are **fixture**.

**Tests whose subject is the terms or the remand limit (delete or rewrite)**
- `R/dispatch_test.go:228` TestImpasseFiresOnStallAndOnTheMonotoneBound; `:363` TestAtImpasseTheVerbDocketsTheGapAndReadiesItsPartiesForTheirClosings `:228` **deleted**; `:363` **rewritten** for the limit (§V 2b).
- `R/remand_test.go:220` TestAStalledRemandExchangeGoesBackToTheBench; `:253` …LeavesItBelowItsLimits; `:356` TestARemandPastTheLimitIsRefused; `:443` TestTheWorkListStatesTheRemandStageAsAField; `:471` TestARemandBeforeImpasseSpendsNothing; `:493` TestTwoMotionsRemandedInOneSittingAreOneRemand; `:589` TestAMovingRemandExchangeLeavesAKMaxImpasse `:220` and `:589` **deleted**; `:253` **rewritten** (after its remand's exchange a gap is in the debate); `:356` and `:471` **rewritten** to ruling 1; `:443` **rewritten** (§III.2, `spent`); `:493` **survives**, its fixture moved.
- `R/amendrestart_test.go:17` TestTheTermsCountFromTheAmendThatEndedADocketing **Rewritten:** the round after such an amend begins at it; the restart of the count goes.
- `R/lensturn_test.go:86` TestAGapBlueNeverAnswersReachesTheBenchWithoutTheLens **Rewritten:** such a gap is docketed in the epoch that holds blue out (§V 2c).
- `R/m37replay_test.go:38`, `:151`, `:177` TestARealDisputeReachesTheBenchWithinKMax, `:197` TestAnEditEveryEpochDoesNotHoldTheDocketOff, `:313` **Rewritten or deleted** with the archived rulings the translation drops (§III.4).
- `R/params_test.go:26-64`; `C/docketednoproposal_test.go:45` TestADocketedGapTakesNoProposalAtEveryKMax The `k` and `kMax` cases are **deleted**; `:45` is **rewritten** without the terms.

**`R/migrate/`**
- partbresidue 44 (`:252` TestEachArchivedDocketingStatesWhetherItsGapWasAtImpasse; table `wantImpasseAtRow` `:405-459`), docketingarchive 20, planids_internal 1 **Rewritten** for the translation (§III.4): `wantImpasseAtRow` is deleted, and `wantDocketings` becomes the dropped rows and the one that stays.

**`C/`**
- tombstone 31, earlierruling 26, dispatchfilesnomotion 25 (helpers `writeTerms` `:25-29`, `impasseBoard` `:49-78`), docketingduties 20, oneclosing 20, rulingfinal 17, spanbreak 14, docketednoproposal 13, gapstatement 11, gradesonlyend 10 **Fixture**; `writeTerms` and `impasseBoard` are rewritten on the shared helper.
- 9 each: benchcells, benchpositions, finalclosings. partyedges 7, amendrestates 6 **Fixture**; `finalclosings` is restated by hand (heading 9).
- 5 each: dispatch, migratetombstone, sectionpair **Fixture.**
- 4 each: concessionmatrix, docketorder, freeze, remandclosedsubject **Fixture.**
- 3 each: acceptguards, amendendsdocketing, benchapplicationruled, docketfirstreready, partyaccept, planafteranswer, proposalondocketed **Fixture.**
- 2 each: decidedpart, exitdockets, freezerows, frozenremedy, inquirykindclosing, proposalroads, retireaccept, rulingbars, sitsafter **Fixture**; `exitdockets` and `sitsafter` are restated by hand (heading 9).
- 1 each: amendfields, blueedit, democarriers, docketinghelpers, gapongapsits, hookworklist, positiondocketed, requiredmarker, rulingstale, rulingsubjects, statementlock **Fixture.**
- `C/setup_cli_test.go:148` passes `--k-max 3` **Changes:** the flag is refused (§V 2l).

**Other packages under `T/internal/`**
- capture: docketorder 11, lensturn 4 (`seedKMax1` `:131-139`), capture 1 (`:1170`), rulinggap 1 `docketorder` is **deleted** with its audit; `seedKMax1` **changes**; the rest are **fixture**.
- report: assemble_integration 3; assemble, motions, seatinput, showsthework 1 each **Fixture.**
- sittingwrite: envelope 2, next 1. view: view 2, leadgap 1. graph: graph 2, disposition 1. dashboard judiciary 2. **Fixture.**
- 1 each: consistency, scorecard remanded, verify **Fixture**; `scorecard remanded` is among the archive tests of §III.4.

**kMax/k-max hits (a separate search)**
- partbresidue 34, m37replay 17, docketednoproposal 12, remand 9, dispatchfilesnomotion 6 Each follows its file above.
- 4 each: dispatch, params, capture/lensturn, fuzz_test. rulingfinal 3 Each follows its file above.
- 2 each: capture/docketorder, acts_test, debate.test.mjs Each follows its file above.
- 1 each: capture, docketingduties, setup_cli, `C/tombstone`, amendrestart, `R/tombstone`, `T/internal/setup/runconfig_test.go:103`, positionheard Each follows its file above.
- `"k"` as a config key: `R/migrate/runconfig_internal_test.go:32-129`, `epochlimit_test.go:44`, `:72` **Change** with the translation and the strict decode.

**Tests asserting `Exchanges`/`Stalled` (affected if `Stalled` goes)**
- amendturn 19, dispatch 16, m37replay 15, sittingstop 14 The `Stalled` assertions are **deleted**; the `Exchanges` assertions **survive**.
- Up to 5 each: planexchanges, noturn, lensturn, amendedges, author, reportread, storedsitting, remand, partturn, reachingretire, turninputs, `C/remandclosedsubject`, `C/dispatch`, sittinghook/join, and fuzz failedblue, lensturn, proposal The same.

**Files calling DOCKETING_CAUSE_IMPASSE:** 87 test files (`git grep -l 'DOCKETING_CAUSE_IMPASSE' -- '*_test.go' | wc -l`). Largest: earlierruling 12, gapstatement 10, spanbreak 10, oneclosing 8, amendrestates 6, gapstate 5. **Fixture**, but for the tests named above.

**difftest goldens (`T/internal/difftest/testdata/`)**
- `manual_runs_every_help_page_live.golden`: impasse 18, k-max 5 (`:13, 731, 1592, 2104` glossary; `:2396-2397` setup flags) **Regenerated**, each changed line read.
- "exchange(s) (0 stalled) — below its limits": `a_repeated_act_names_its_answer.golden:75, 208`; `docket_ruling_requires_each_unconditional_field.golden:45, 228`; `ids_stay_distinct_across_rounds.golden:85, 148`; `projections_debate_changelog_citations.golden:63, 276`; `error_catalogue.golden` (2 lines, one at `:617`) **Regenerated**, each changed line read.
- "exchange(s) (N stalled" also appears in `seeded_sitting_delivery_answers.golden` (3 lines) **Regenerated**, each changed line read.

**Simulator (`F/tests/simulator/`)**
- `debate.test.mjs:81, 270, 415-418, 423, 459, 774, 1063, 1783`; `harness.mjs:90-91` **Change.**
- Prompt goldens blue-respond, judge, judge-position, red-chair (1 each) **Regenerated.**
- `testdata/m3-chair3-relays.json` and `o3-chair5-relays.json` are recorded real relays (6 "stalled" lines each). **Change:** their `why` strings are restated by hand (§III.4).

**Fuzz (`T/releasegate/fuzz/`)**
- "impasse": fuzz_test 22, gapongapseed 10, placeheld 8, proposalgates 8, partygatesplant 4; failedblue, lensturn, partydrive, partygatesstaged 3 each; authorproposal, benchretireturn, partygates, remandroute, sweeptally, termination 2 each; positionheard, proposal, scenariooracle, scriptedchair 1 each **Change** (heading 11).
- **Terms:** `acts_test.go:234-240` `fuzzRunConfig(lanes,k,kMax,maxEpochs)`. The sweep passes `(3,1,2,maxEpochs)` at `fuzz_test.go:8035-8054`. Its comment says kMax 6 blew the ten-minute budget on 29 of 40 runs. **Changes:** the two parameters go, and the bound moves to the sitting limit.
- Other callers: `converseoracle:60` (1,1,2); `failedblue:79` (1,1,6,12); `lifecycleseed:1660` (3,1,2,2); `partygatesstaged:87` (3,1,2,4) and `:143` (3,1,2,6); `staleretry:29` (1,1,2,10) **Change.**
- **Tallies keyed on the old cause, or driven at an impasse docketing** (heading 11 lists every tally of the sweep with its verdict):
  - `proposalgates_test.go:25` `docketing:impasse`; `:28-30` `answer:impasse:raiser|author|remand`; `:40`, `:248` `unstated_side_refused:impasse:raiser`; `:58` `gog:author_word`; `:236`
  - `partygates_test.go:96`, `:98` `conceded:raiser|author:impasse`
  - `partydrive_test.go:31`, `:35`, `:36` forced seeds
  - `remandroute_test.go:474-496` and `sweeptally_test.go:1307` second remand refused
- Oracles and drives: `lensturn_test.go:578-603` (docket order), `:486` (prints Impasse); `fuzz_test.go:695`, `:1626-1655` (`blueClosingWord`), `:3313`, `:5046`, `:6364`, `:7015-7022`, `:7153-7160`, `:7328`; `positionheard_test.go:347`, `:537`; `gapongapseed_test.go:348-360`; `failedblue_test.go:19-50`; `placeheld_test.go:247` `docketAtImpasse` **Change:** the docket-order oracle is keyed on the new cause (heading 11); `docketAtImpasse` and `blueClosingWord` follow the cause.
- The comment at `fuzz_test.go:6364` explains how the directive weights keep both VERIFIED and CEILING in the sweep under k=1, kMax=2. Those weights would need re-measuring. **Re-measured** (Phase 0).

---
## 6. Tooling outside FEOV's tools
- `scripts/universe.sh:87` comment (a run labelled smoke without `--k-max` is not one); `:996`, `:1001` die messages; `:998` `smoke_flag=" --k-max 2"`; `:1003` ` --smoke`; `:1019` passes `$*` through, so an operator's `--k-max` reaches the command **Change** (§III.1); `:1003` and `:1019` **survive**.
- `scripts/agentgen/main.go:47` comment; `scripts/agentgen/src/**` (heading 4) `main.go:46-49` **changes**: its comment says every bound the record holds counts epochs, exchanges or sittings, and no bound counts exchanges once the terms go.
- `docs/local-development.md:274`, `:283`, `:436-437`; `AGENTS.md:106`; `README.md:154` **Change** (§III.1).
- **No hits** in `.github/`, the other scripts Go tools, `plugins/gray-area`, `plugins/prosthetic-conscience`, `law`, `shared`, `projects`, `feov-memory`. `ideas/backlog.md:17` mentions `--smoke` only. **Survive.**

---
## 7. feov-migrate and archives

**Params**
- Archives hold them in `inputs/run-config.json` inside the tarball. Of 45 tarballs, 29 state both keys. All have k=2; kMax is 2 in 26 and 6 in three: `2026-11-10_auditing-constitutions-gap-audit`, `2026-12-15_report-doctree-doclang`, `2026-12-26_report-doclang-tree`. The older ones state neither. **Change:** the translation drops both keys (§III.5).
- `R/migrate/migrate.go:272-295` `runConfigDrops` is the precedent (`mintBudget`, `maxSittingCalls`, `convergenceFraction`, `hooks`, `allowModelSubstitution`). Add `k` and `kMax` there and bump `EventSchema` (now 89). `translateRunConfig` `:297-400` records each dropped key and value in the manifest. Its output must pass `DecodeRunConfig`, so a missed key refuses the run. **Changes.**

**Docketing causes**
- `R/migrate/docketing.go:14-40` Translations 3 and 4; `:122-175` `docketingCause` **Change** (§III.5).
- `R/migrate/replay.go:573-577` calls it for EVERY Docketing body, so causes are recomputed through `R/archivedocket.go:20-30` (grade_movement, else IMPASSE). **Changes.**
- **Read, not run** (heading 12, C10): a native PROPOSAL docketing would also be overwritten to IMPASSE. The comment there says no archive has one. Once live runs produce mostly proposal docketings this would matter, so check it. **Changes:** the fallback is deleted, and §V 7 holds the test on a staged native proposal docketing.

**If the enum value is deleted**
- `decode_gen.go:2730` (`wordOf[recordpb.DocketingCause]`) and `enumValue` in `R/migrate/valuerenames.go:40-45` refuse the word `impasse` once the enum holds no such value, and the three native rows (2026-12-09 great-wall-leo-visibility 1, 2026-12-17 great-wall-leo 2) hold it in sources from epoch 86 on. **Changes** (§III.5): the translation writes such a row as no event before it is decoded against the live enum, and `valueRenames` gains no entry, because no live cause stands for the word. `DocketingCauseAt` loses its fallback.

**What else replay passes through**
- Translation 4 writes archived bench words as {sided_with AUTHOR, disposition not_a_defect}. That is valid only because the impasse arm of `AnswerWord` (`R/benchanswer.go:285`) yields `not_a_defect`. The arm is keyed on `epoch_limit` (heading 9), which no archived docketing carries, so those rulings no longer validate: they are dropped with their docketings, as the plan's §III.5 states. **Changes.**
- `requireRemandWithinLimit` runs in validation, so replay passes through it too. **Survives:** under ruling 1 it refuses a second remand at replay, and no archive holds one (heading 9; §V 7).
- Stored plans: `R/migrate/planids.go` parses `why` lines (`planIDPhrases`, `remandDirectionPrefix`). Archived plan JSON holds `exchanges` and "at impasse" strings, and the plan `key` covers them. Changing Plan's fields needs a plan translation; precedents are `planverdict.go`, `plankinds.go` and `planparties.go` in `R/migrate/`. **Changes** (§III.5).
- Tests: `partbresidue_test.go`, `docketingarchive_test.go`, `everyarchive_test.go:48`, `runconfig_internal_test.go`; in `R/`: `m37replay`, `m38replay`, `m38heldout` **Change** (§III.4, the archive tests).

**Archived runs holding an impasse docketing: 13, with 33 impasse docketings** (plus 1 grade_movement, 34 in all) Each is **dropped** by the translation and named in its manifest (§III.5; plan ruling 8).
- Source: the `wantDocketings` table in `R/migrate/docketingarchive_test.go`, which asserts 34. Read from the table, and the count is the auditor's too; the test is not run for this census (heading 12, C11).
- By run: m28 2; m29 3; m30 1; 1565 5; m32 1; m35 6; mersenne-31 1; 2026-11-04 eiffel 2; 2026-11-11 eiffel 1; bundle-store m37 6; bundle-store m38 2; 2026-12-09 great-wall-leo-visibility 1; 2026-12-17 great-wall-leo 2
- Only the last two runs (3 rows) hold native Docketing rows. The rest are archived docket motions that migration turns into docketings.

---
## 8. Does the sitting limit depend on K, KMax or impasse?

**No logic dependency.** These read only MaxEpochs and the epoch:
- `R/dispatch.go:930-942` `isFinalEpoch`, `blueHeldOut`; `:962+` `HeardInTime`; `:1008` `epochLimitHeldTheBench` **Survive.**
- `R/actjudge.go:91` `closingsOnlyFor`; `R/sitsafter.go:28-67`; `R/engagement.go:160-182`; `R/verdict.go:131-150` **Survive.**

They share the `Params` type, `paramsIn` and `foldPlan`'s `params`. Keep `paramsIn`'s exception for MaxEpochs=0 (`R/params.go:41`). `Params` **changes** (it is reduced to `MaxEpochs`); the exception **survives**.

**Comments that become false:** `R/dispatch.go:105-106` ("so no open gap holds the run at a ceiling"), `R/dispatch.go:997`, `R/verdict.go:131`, `R/params.go:27-34` **Change:** each is restated.

---
## 9. The limit's docket, the remand bound and the smoke limit (rulings of 2026-12-31 and 2027-01-01)

Searches run from `T/` unless a path says otherwise. "Changes" means the site is edited for the rulings; "relied on" means the design rests on it as it stands.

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
- Tests: 121 hits of `DOCKETING_CAUSE_(GRADE_MOVEMENT|PROPOSAL)` in 60 test files, beside the 87 files of heading 5.

**Everything that reads the final sitting**
- Search, from the repository root: `git grep -lE 'final_sitting|FinalSitting|isFinalEpoch|EpochLimitReached|epoch_limit_reached|epochLimitHeldTheBench|closingsOnlyFor|closingsOnly|requireClosingsOnlySitting|HeardInTime|HeardAtTheExit|lensSitsAfter|partiesSitAfter|requireSitsAfter|OCCASION_TERMINAL|docketStandingProposals|closingsAtTheLimit|limitHeldTheHearing|benchBlockers|blueHeldOut|BlueHeldOut' -- . ':!plans' ':!run-archive'`
- Result: 26 non-test source files, 12 agent definitions in each of `F/agents/` and `F/agents-claude/`, 42 test files, 12 golden and simulator files.
- `R/dispatch.go:112-123` `FinalSitting`, `EpochLimitReached` and their `desc` text; `:359-360`; `:546-640` the routing loop; `:863-866` a docketing standing in the epoch that holds blue out readies blue for its closing alone, and the run is not at its limit there; `:867-877` the ending a sitting early; `:878-901` the final sitting's parties; `:912-922` a remand is owed work only where the plan readies a party for its exchange; `:930-957` `isFinalEpoch`, `blueHeldOut`, `blueHeldOutClause`, `remandWaitsOnHeldBlue`, `HeardAtTheExit`; `:965-988` `HeardInTime`; `:1008-1053` `epochLimitHeldTheBench`. Changes: the routing loop and the early ending; the `desc` text of `docket`; and the account of a remand whose exchange waits on held-out blue: the test that leaves such a remand off `remand_owed` whoever else the gap readies (`:612-616`), its two `why` arms (`:623-624`, its raiser readied on a change that names no gap; `:629-630`, nobody readied), the words of `remandWaitsOnHeldBlue` (`:947-948`) and the comment above the fill (`:912-915`). A material gap in the second arm's state waits on blue's act and takes `routeDocket`, which `routeOf` tests first, so that arm is reached by a gap that is not material alone. A gap in the first arm's state holds a turn of its raiser's: it keeps the arm whether or not it is material, and the final sitting's plan dockets it where it is material and still open (ruling 5). The rest is relied on.
- `R/remand.go:319-345` `routeOf`. Changes: it takes whether an exchange can still be had, which is false at the final sitting and, in the epoch that holds blue out, for a gap blue authors on which no turn of its raiser's stands (`lensTurn`; `partiesOnRoute`, `:355-365`).
- `R/viewjson.go:1220`, `:1613`; `R/available.go:50`, `:278-349`: the work lists read `routeOf`, `blueHeldOut` and `closingsOnlyFor`. Change with `routeOf`. The chair's three rows for a remanded gap in the epoch that holds blue out (`:323-329`, comment `:310-312`): the row for a gap blue has acted on stays; the row for a gap a change readies its raiser on (`:325-327`) is reached by a gap of either kind, ruling 5 leaving that state to the lens's turn; and the row for a gap nobody is readied on (`:328-329`) is reached by a gap that is not material alone, a material one having the row of a gap the dispatch dockets (`:340-341`) and, once docketed, the docketed gap's row (`:332-333`).
- `R/actjudge.go:50-80` `requireClosingsOnlySitting`; `:91-93` `closingsOnlyFor`. Relied on: a party's sitting at the final epoch admits a closing and nothing else, so no concession lands there. In the epoch that holds blue out only blue is held to its closings (`:71-76`): a lens's sitting there is ordinary, so a raiser's close of a docketed gap lands and ends the docketing.
- `R/sitsafter.go:28-45`, `:93-129` `requireSitsAfter`. Relied on for the remand: it is refused at the terminal and assembly sittings, and in a dispatched sitting whose next epoch is closings-only for a party. Its refusal of an applied statement of the raiser's stays and is reached in such a dispatched sitting alone once a close proposal has no text side at the terminal and the assembly sittings; the call that hands it the bench's text acts changes (ruling 12, below).
- `R/benchsitting.go:60-67` `docketFirst`; `:83-98` `benchHeld`; `:100-137` `benchConvened` (terminal and assembly: every standing docketing). Relied on. No bound on the docketings of one sitting exists.
- `R/sitting.go:548-584` the bench's items, from the gate's list; `:590-600` a closings-only sitting's items. Relied on; `:560-576` the remand suffix is restated.
- `R/record.go:309-313` and `R/docketing.go:335-362`: the exit's register dockets standing proposals. Relied on.
- `R/passblockers.go:33`, `:42-43` `material_gap`, `closing_owed`, `docketed`; `:1073-1100` `requireBenchMotionsRuled`. Relied on.
- `R/verdict.go:48-52`, `:129-150`. Relied on: CEILING however the bench rules. Comment `:129-131` changes.
- `R/retirement.go:342-374` ruling news: a ruling that leaves a material gap open is news to its lens. Relied on: a ruling for the raiser at the new cause is such a ruling and takes the arm for a ruling that sides with a party and holds no proposal (`:371-372`), which names it by the ruling's word; a ruling for the raiser on a close proposal at the exit takes the arm above it (`:369-370`), "the bench's ruling against the close"; no lens sits after the exit. The comment's list of such rulings (`:342-347`) gains both.
- `R/engagement.go:116-124`, `:160-165` the last epoch blue answers in. Relied on for the smoke's floor; read, not run (heading 12, C1).
- `R/positionheard.go:27-36`, `:142-166`. Changes: ruling 1's words.
- `C/chair/dispatch.go:68-71` prints "nobody is dispatched, and the run ends CEILING" for an empty plan at the limit. Unchanged: a plan that dockets is not empty (heading 10, U4).
- `C/motion/verbs.go:46-53` `finalSittingSays`; `C/motion/propose.go:117`, `:129`. Relied on: a proposal is refused at the final sitting.
- `C/seat/help/dispatch.md:17-25` and `help_gen.go:66`. Changes.
- `F/skills/research-protocol/scripts/debate.js:882-889` `owesClosing`, `closingsOnly`; `:907` the chair's line; `:964-971`, `:1058-1061` the closings at the limit; `:1091`, `:1108` the outcome; `:1129-1133` the terminal sitting. Changes: `:907`. The rest is relied on.
- `F/skills/research-protocol/scripts/debate.py:493-494` breaks on an empty plan; `:544-562` the bench's sittings and the assembly sitting; `:564-570` the outcome. It convenes no terminal sitting and sits the assembly once (`:557-562`). Read, not run: after the closings its chair sits again, the plan readies nobody, and the assembly rules what stands (heading 12, C7).
- `scripts/agentgen/src/red-chair.md:12`, `lead-judge.md:40-46`, `:83`; the generated definitions. Changes.
- `T/internal/seatprobe/production.go:67` a staged plan. Unchanged.
- Tests that already reach the final sitting: `C/finalclosings_test.go`, `C/epochlimitexit_test.go`, `C/exitdockets_test.go`, `R/sitsafter_test.go`, `R/epochlimit_test.go`, `R/m38heldout_test.go`; fuzz `forcedseeds_test.go:30` `limitSeed` (a limit of 2, `fuzz_test.go:6885`), `fuzz_test.go:8276`.
- The 54 test, golden and simulator files of the search above, with each file's hit count (file names as the search printed them; `fuzz` is `T/releasegate/fuzz/`):
  - 30 `R/testdata/seeded_sitting_delivery_answers.golden`; 27 `R/m38heldout_test.go`; 18 fuzz `proposalgates_test.go`; 17 `F/tests/simulator/debate.test.mjs`; 15 fuzz `fuzz_test.go`; 13 `C/epochlimitexit_test.go`; 9 `R/sitsafter_test.go`; 8 simulator `o3-chair5-relays.json`; 8 `C/finalclosings_test.go`; 7 fuzz `positionheard_test.go`; 7 `R/epochlimit_test.go`; 6 fuzz `partygates_test.go`; 5 `C/exitdockets_test.go`; 4 `R/withheldpass_test.go`; 4 simulator `m3-chair3-relays.json`.
  - 3 each: fuzz `spotcheckstamp_test.go`, `proposal_test.go`, `lensturn_test.go`, `converseoracle_test.go`; difftest `projections_debate_changelog_citations.golden`, `manual_runs_every_help_page_live.golden`; `capture/dispatchparity_test.go`; `devcmd/enginegen/py_test.go`; `R/planstore_test.go`; `R/dispatchnext_test.go`.
  - 2 each: `seatprobe/promptsize_test.go`; `docket_ruling_requires_each_unconditional_field.golden`; `dashboard/judiciary_test.go`; `cost/seatbinding_test.go`; simulator `m16-chair6-relay.json`, `harness.mjs`.
  - 1 each: fuzz `termination_test.go`, `remandroute_test.go`, `partygatesplant_test.go`, `partydrive_test.go`, `lifecycleseed_test.go`, `authorproposal_test.go`; `scorecard/remanded_test.go`; `report/archived_test.go`; `ids_stay_distinct_across_rounds.golden`; `a_repeated_act_names_its_answer.golden`; `debatejs/petition_test.go`; `integration/surface/fragmentdispatch_test.go`; `R/sittingstop_test.go`, `R/planexchanges_test.go`, `R/passblockers_test.go`, `R/passagreement_test.go`, `R/envelope_test.go`, `R/agentbinding_test.go`; `prompt-red-chair.golden`; `C/sitsafter_test.go`, `C/remandclosedsubject_test.go`, `C/dispatch_test.go`, `C/concessionmatrix_test.go`.
  - Restated by hand for the rulings, their subject being who sits and what is docketed at the limit: `R/epochlimit_test.go`, `R/m38heldout_test.go`, `R/sitsafter_test.go`, `C/epochlimitexit_test.go`, `C/finalclosings_test.go`, `C/exitdockets_test.go`, the simulator's limit cases and the first golden above. The list is by hit count and file name; the tests are read when they are restated, and each fails at compile or at `go test` until it is (the plan's §V 3). Three tests of `R/m38heldout_test.go` are read here, their subject being a remand whose exchange waits on held-out blue; the first two stage a material gap (`remandedAtImpasse`, `R/remand_test.go:97-107`, mints G1 `high`). `TestARemandWaitingOnBlueIsNotOwedInTheHeldOutEpoch` (`:308`) stages the state in which nobody is readied on the gap, which ruling 5 dockets in that epoch: it is rewritten to the docketing, with a case whose gap is not material that keeps today's assertions. `TestAChangeUnderNoGapsNameLeavesARemandWaitingOnBlueInTheHeldOutEpoch` (`:370`) stages the state in which a change readies the raiser, which ruling 5 leaves to the lens's turn: it keeps what it asserts of that epoch and gains the final sitting's plan, which dockets the gap. `TestAHeldOutPlanListsARemandWhoseAuthorIsALens` (`:422`) keeps its assertions. The fuzz's staged `TestAHeldOutPlanListsNoRemandThatWaitsOnBlue` (`partygatesstaged_test.go:141`) stages the second of those states, blue's cut readying the remanded gap's raiser, so its assertions stay whatever its gap's grades.

**Where a bench ruling on a gap is rendered** (rulings 4, 6 and 12: a ruling for the raiser at the limit, and one on a close proposal at the exit, leaves the gap open)
- Search, from `T/`: `git grep -nE 'DocketingsOf\(|RulingWord\(|DocketRulingGap\(|\.BenchClosure\b|docketWordSQL' -- ':!*_test.go' ':!*.golden'`
- Result: 30 lines in 18 files; 4 are in `T/internal/report/`. Each hit below was read at its lines; read, not run (heading 12, C5 and C6).
- `R/record.go:1746-1777` `RulingWord`, `rulingWord`: a docket ruling's word is its closing word, else "for " and the side it sided with (`:1766-1767`), else what it did with the moved grades. Relied on: a ruling for the raiser at the new cause, and one on a close proposal at the exit, holds `sided_with` and no closing word, so it reads "for raiser". `R/recordsql/views.go:503-504`, `:834-841` `docketWordSQL` spells the same for the motion view. Relied on.
- `R/benchanswer.go:82-87` `Stated`; `:279-296` `AnswerWord`. Relied on: with no text side, at the new cause and at a close proposal ruled in the terminal or the assembly sitting, the raiser's position is stated by the record, and a ruling for it is given no word.
- `T/internal/report/motions.go:18`, `:27-31`, `:45-64` `docketingRow` (judgments.md, Motions): a docketing that holds no proposal prints its id, gap, cause word, basis, and "ruled <word> by <seat>" with the opinion; "NOT RULED" while it stands; "ended unruled" with the act that ended it. Relied on: this is where a ruling for the raiser is read. A docketing that holds a proposal is answered on the proposal's row (`:24-34`, `:94-132`), which prints no cause and, under the head "docket" with the gap's id (`:135-156`), no act: a close proposal ruled for its raiser at the exit reads "ruled for raiser" there as a regrade proposal's does, and the two are told apart by what was asked, and on the board by the act its line prints (heading 13). No golden or test prints "ruled for raiser" today (`git grep -cE 'ruled for raiser|: for raiser' -- '*.golden' '*_test.go'` finds none). Goldens change with the cause's word.
- `T/internal/report/assemble.go:1128`, `:1211-1235` (debate.md, LEAD): each docket ruling of the bench's, by epoch, with the gap, the word, the principle, tension and review flag, and the opinion. Relied on.
- `T/internal/report/assemble.go:998-1000` `closureDetail` (docket.md, closure index): a gap the bench closed prints "closed by the bench's ruling" with the closing word and a pointer to debate.md. Relied on for a ruling for the author.
- `T/internal/report/assemble.go:847-865` (docket.md, open gaps): the open block prints the problem, location, grades, regrades, required fix, acceptance check, mint reason and readings, and no ruling. Changes: the block gains one line per bench ruling on the gap (plan ruling 10; heading 13 holds the block's readers).
- `T/internal/report/assemble.go:722-743` `riskMatrix` and `T/internal/report/basis.go:57-88` `basisTable` (report.md): one row per open gap, and at a CEILING or a halt one "Open material defect" row per open material gap, linking to the board. Neither reads a ruling. `T/internal/report/basis.go:11-23`: tool-written report text is the subject's. Unchanged: `report.md` names no ruling, and the basis table's row links to the board (plan ruling 10).
- `T/internal/report/layout.go:196-199` the Motions row; `:198` its path text names "at impasse" (also under heading 2). Changes. `:210-234` run.md's five sections: none holds a ruling. `T/internal/report/layoutview.go:194-200` `LayoutDescription` and `T/internal/cli/bench/assemble.go:15` render the layout into the bench's `assemble` help and the synthesizer's definition; the path text is in `T/internal/difftest/testdata/manual_runs_every_help_page_live.golden`.
- `R/recordpb/record.proto:2255-2256` the `means` of `SIDED_WITH_RAISER` and `SIDED_WITH_AUTHOR`; the raiser's says the bench applies its statement. `C/motion/docketrule.go:29-30` the `--for-raiser` and `--for-author` flag lines, which name impasse. Changes: wording, with the plan's §III.3.
- Readers outside the document set, each keyed on `Ruled()` or the ruling's word and on no closing word: `T/internal/dashboard/model.go:480-484` (a tally by word); `T/internal/scorecard/scorecard.go:330-338`; `T/internal/graph/graph.go:90-100`; `T/internal/verify/verify.go:326-330` (gaps with a disposition); `T/internal/capture/capture.go:1492`, `:1529-1534` (precedent rows); `T/internal/view/view.go:551`, `:659-666` (the seats' debate view), `:345-347` (a bench closure on the gap view); `C/motion/docketrule.go:118`, `C/motion/verbs.go:424` (the ruling's echo). Relied on. `R/gapacts.go:318-323`, `R/viewjson.go:1897`, `R/gapstates.go:118-127` and `R/replay.go:280-294` read a bench closure: a ruling for the author at the new cause is one, as a ruling at impasse is today, and a ruling for the raiser closes nothing.

**A close proposal ruled at the exit** (ruling 12: in the terminal and the assembly sittings a ruling for the raiser lands, applies nothing and leaves the gap open)
- Search X1, the positions and the two gates, from `T/`: `git grep -nE 'TextSide|positionsAt\(|\bPositionsOf\(|AnswerWord\(|movesGap\(|requireSitsAfter\(|benchOccasionNow\(' -- ':!*_test.go' ':!*.golden'`. 24 lines in 5 files; the same pattern over `'*_test.go'` finds 16 lines in 9 files, each a drive or a test reading the positions.
- Search X2, every carrier of the two refusals' words and of the tallies that count them, from `T/`: `git grep -nE 'no lens sits after this ruling|sides with a party by what it stated|bench_no_lens_after_refused|statement_applied_no_lens_after|side_stated_nothing|unstated_side_refused' -- .`. 24 lines in 9 files.
- Each hit was read at its lines; read, not run (heading 12, C22, C26 and C27).
- `R/benchanswer.go:157` `positionsAt`; `:201-211` the text side, the raiser's at impasse and against a close proposal on an open gap. **Changes:** the close-proposal arm holds where the bench's current sitting is neither the terminal nor the assembly one, asked of `benchOccasionNow` (`R/sitsafter.go:73-87`, whose one caller today is `rulingSittingAt`, `:57`) over the events `positionsAt` already reads. Its callers: `PositionsOf` (`:140-153`, the verb's read, `C/motion/docketrule.go:62`), `requireBenchAnswerApplied` (`:307`, validate's), and `raiserRulingSinceAt` (`R/docketing.go:752`), which reads where the raiser's statement stood and not the text side. Unchanged, each.
- `TextSide`'s four readers: `Stated` (`R/benchanswer.go:83`), `AnswerWord` (`:283`), validate's `wantText` (`:329`) and the verb's text arm (`C/motion/docketrule.go:187`); `:209` sets it. Unchanged, and relied on: with no text side `Stated` holds by the record, `AnswerWord` gives a ruling for the raiser no word (`:279-296`; its held-side arm is the author's), validate wants no text act of the bench's (`:324-334`, `:358`) and the verb writes none (`C/motion/docketrule.go:178-196`). No reader gains a predicate of its own. The comments at `R/benchanswer.go:41-43`, `:201`, `:275-278`, `:298-304` and `C/motion/docketrule.go:173-177` are restated.
- `R/sitsafter.go:93-129` `requireSitsAfter`; its refusal of an applied statement, `:110-112`. Stays, both arms. **Changes:** its one call (`R/benchanswer.go:350`) hands it the bench's text acts where the answer applies text (`wantText`), so a text act written beside a ruling for the raiser at the exit meets the refusal of a text the answer applies none of (`:358`) and not the one that tells the bench to answer for the author. That refusal is then reached in a docket sitting of the run's last two epochs alone.
- `R/benchanswer.go:312-316`, the refusal of a side that stated nothing. Unchanged: it is reached for a close proposal whose raiser's closing states no text in every sitting but the terminal and the assembly, where the raiser's position is stated by the record.
- `R/docketing.go:107-116` `Docketing.movesGap`, read by `R/inquirycheck.go:146`: a ruling moves its gap by a closing word, a remand, restored grades or the proposal's act applied. Relied on: the new ruling holds none of the four, so an inquiry's owner is not handed it as a change. `R/docketing.go:170-177` and its SQL twin `R/recordsql/gapstate.go:219-232` key the bench's application on a gap about a gap on the ruling's word `repaired`. Relied on: a ruling for the raiser at the exit writes no word, is no application, and ends nothing that stands on the gap the docketed gap is about.
- `R/tombstone.go:290-309` `rulingPlacement`: every docket ruling but a remand places the ruling tombstone. Relied on. `R/retirement.go:369-370`: ruling news names the ruling "the bench's ruling against the close"; no lens sits after the exit to be handed it. Relied on. `R/record.go:1763-1768`: the ruling's word is "for raiser". Relied on.
- `R/passblockers.go:555-564`, `:1073-1100`: a standing docketing or proposal holds a PASS and an outcome. Relied on: the ruling ends the docketing, and the gap it leaves open is an open material gap like any other at the outcome.
- `R/dispatch.go:499-526` `onProposal`: a proposal's window is its raiser's next sitting, and the plan after it dockets the proposal. Relied on for which sitting rules a close proposal: one filed in the last epoch blue acts in is docketed by the final sitting's plan and ruled in the terminal sitting, and one filed an epoch earlier is docketed by the plan of the epoch that holds blue out and ruled in a docket sitting (heading 12, C26).
- Tests that pin today's answers, from X2 and by reading: `C/sitsafter_test.go:33` `TestNoRaiserStatementLandsWhereNoLensSitsAfter` (the refusal's words at `:72`; its last case, `:88-116`, the text already standing at the terminal sitting) and `C/exitdockets_test.go:75-77` (a skipped case, the raiser's side with no closing of the raiser's). **Change** (the plan's §III.4). `C/gapongapsits_test.go:22` rules in a docket sitting of the epoch that holds blue out (a plan of epoch 5 under a limit of 6), and `C/benchcells_test.go:68` rules for the author. Unchanged.
- The fuzz (X2's other 18 lines): heading 11 holds the keys and the two oracles.

**The name `epoch_limit`, and the candidates it beat**
- Search, per pattern and path: `git grep -ciE '<pattern>' -- <path>`, with the pattern as the row writes it joined by `|` and a quoted phrase as its words; a cell is the sum of the per-file line counts and the number of files. The paths are `T/`, `F/skills/`, `F/agents/`, `scripts/agentgen/src/` and `T/internal/terms/terms.json` (no pattern has a hit in `terms.json`):

| Pattern | `T/` | skills | agents | agentgen src | What a hit means |
|---|---|---|---|---|---|
| `final_sitting`, `FinalSitting`, "final sitting" | 195 in 39 files | 12 in 2 | 26 in 12 | 0 | the chair sitting that opens the run's last epoch (`Plan.FinalSitting`), in every hit read; `R/dispatch.go:881` says "a final-sitting docketing" of any docketing standing at that plan. It names a sitting, not what docketed the gap, and is false of a row written in the epoch that holds blue out (plan ruling 5). Rejected as the cause; kept as the sitting's name |
| `epoch_limit`, `EpochLimit`, "epoch limit" | 294 in 72 | 27 in 4 | 6 in 2 | 2 in 2 | the term `maxEpochs`; `epoch_limit_reached` is the plan's "the limit leaves a readied party undispatched", true at the final sitting and a sitting early (`R/dispatch.go:873-876`). No enum value, column or event type is named `epoch_limit`; the one bare hit is a fuzz report field (`releasegate/fuzz/sweeptally_test.go:117`). The same term, extended: the cause says the epoch limit docketed the gap, as `grade_movement` and `proposal` name what docketed theirs. Chosen |
| `sitting_limit`, "sitting limit" | 17 in 5 | 0 | 0 | 0 | a retired event type, a per-sitting call bound (`record.proto:310-313`, `:818`; `R/migrate/entries.go:35-40`). Another sense, reserved |
| `_ceiling`, `CAUSE_CEILING` | 29 in 19 | 0 | 0 | 0 | the run's outcome and the plan's `ceiling`. A fact about the run, not a gap |
| "last sitting", `LastSitting` | 70 in 33 | 1 in 1 | 9 in 8 | 1 in 1 | a seat's own latest sitting ("since the lens's own last sitting"). Another sense |
| `at_exit`, `AtExit`, "exit docket" | 17 in 8 | 0 | 0 | 0 | the terminal bench sitting after the debate (`HeardAtTheExit`); the exit's own docketing of a proposal has cause `proposal` |

- `terminal` is the bench sitting's occasion (`OCCASION_TERMINAL`), the sitting that rules the docketing, not why the gap is docketed.

**Archives: where each run ended, and what stood open** (scan of each tarball's stored record and config; 45 tarballs, 39 with a `record.db`, 21 with stored plans)
- Every archive that states its terms states `maxEpochs` 12.
- 18 archives at `kMax` 2 store their plans. 9 reached sitting 12. 8 ended on a PASS, at sittings 2, 2, 7, 8, 9, 9, 10 and 12. One ended UNVERIFIED at sitting 7 and one holds no outcome (sitting 6).
- 8 archives' last plan says `epoch_limit_reached`. `material_gap` blockers on that plan: is-91-prime-1565 1; mersenne-31-prime-sum 1; 2026-11-04 eiffel 2; 2026-11-11 eiffel 2; 2026-12-09 great-wall-leo-visibility 4; 2026-12-17 great-wall-leo 5; bundle-store m37 1; bundle-store m38 3.
- Remands, from each stored record's own `remand` view: one remanded gap in each of m35, m37, m38, 2026-11-04 eiffel, 2026-11-11 eiffel and 2026-12-09 great-wall-leo-visibility; no gap with two remand rulings in any archive. The 10 oldest records hold no `remand` view and no `remanded` value in the tables searched.
- Limits: these are the records as stored, each under its own schema; the migrated records are read by the archive test of the plan's §V 7.

**What a smoke at `--k-max 2` reached that a low limit does not** (read from the routes; heading 2)
- A docket sitting the plan convenes mid-run (`OCCASION_DOCKET`).
- A ruling for the raiser that applies its text, and the lens's audit of it (`lensSitsAfter`).
- A remand, its owed exchange (`routeRemandOwed`, `remand_owed`) and the second remand's refusal.
- The author's concession on a tool-written docketing (the raiser's is reached only in the epoch that holds blue out, plan ruling 5), and any sitting after a ruling.
- At a low limit, the chair's PASS and a VERIFIED or QUALIFIED assembly.

---
## 10. Texts that say what a run that ended at its limit means

Under rulings 2 and 4 a run that ends at its limit ends over gaps the bench ruled. Each material gap open at a CEILING is one the bench upheld at its `epoch_limit` docketing, or one whose grade movement or regrade proposal the bench ruled (ruling 6), and a CEILING can stand over a board the bench closed whole. A text belongs here when it tells a seat or a reader what such a run means, or what the final sitting does. Each gets one decision: **restate**, with the meaning it must carry in the plan's §III.3 (the wording is the owner's), or **unchanged**, with the reason it stays true of both runs: the one whose open material gaps the bench upheld (run A) and the one whose every gap the bench closed (run B).

**Searches**, from the repository root:
- S1, the four phrases: `git grep -nE 'judged failure|travels OUT|nobody left to dispatch|dispatches nobody' -- . ':!plans' ':!run-archive'`. 42 lines in 29 files.
- S2, the sibling phrasings S1 misses: `git grep -nE 'nobody is dispatched|ends CEILING|end CEILING|ended at the CEILING|at its ceiling|at a ceiling|run is at its epoch limit|reached its epoch limit|epoch limit %d reached|TERMINAL EXIT|for re-audit|carried out of the run|not dispatched beyond' -- . ':!plans' ':!run-archive'`. 94 lines in 51 files.
- S3, every printer of the CEILING outcome: `git grep -nE 'RUN_OUTCOME_CEILING|meaningOf\(|verdictGloss|outcomeWord\(|CEILING-TERMINATED' -- . ':!plans' ':!run-archive' ':!*.pb.go'`. 70 lines.
- S4, the read behind the three: `git grep -niE 'ceiling' -- . ':!plans' ':!run-archive' ':!research' ':!*_test.go' ':!*.golden' ':!*.pb.go' ':!plugins/frank-exchange-of-views/agents' ':!plugins/frank-exchange-of-views/agents-claude' ':!*.mjs'`. 191 lines in 64 files, each read at its line. The hits in `T/internal/fetchcache/`, `R/roster.go`, `R/liveness.go`, `R/migrate/eraentries.go`, `C/seat/verbs.go`, `C/enumhelp/`, `F/docs/duty-docket-preregistration.md`, `F/docs/seat-surface-naming.md`, `ideas/`, `feov-memory/`, `scripts/universe.sh`, `scripts/universe-board.py`, `shared/`, `plugins/gray-area` and `plugins/prosthetic-conscience` use the word in another sense (a prompt-size, time or measurement ceiling, or the spelling of the outcome word) and say nothing of what the run means.

**Restate** (12 rows, 16 sites; the meaning of each is in the plan's §III.3 under the same number)

| # | Text | What it says | Why it does not hold |
|---|---|---|---|
| L1 | `R/recordpb/record.proto:352`, the `means` of `RUN_OUTCOME_CEILING`; its comment `:346-348` | "nobody left to dispatch and PASS not permitted; NOT a judged failure to verify — what stays open travels OUT of the run for re-audit" | Run A: the bench judged each open material gap and upheld it. Run B: nothing stays open |
| L2 | `R/enums.go:228`, the `Why` of the outcome's word | quotes L1's caveat | follows L1 |
| L3 | `T/internal/seatprobe/boards.go:724`, the staged board's `Because` for the outcome | restates L1's caveat | follows L1 |
| L4 | `F/skills/research-protocol/scripts/debate.js:1158`, the assembly prompt's CEILING clause | "a limit the run was set up with, NOT a judged failure to verify" | as L1 |
| L5 | `scripts/agentgen/src/lead-judge.md:131`, the bench's assembly duty | "On CEILING or UNVERIFIED, YOU MUST list the outstanding gaps with their dispositions and record the compromise rationale" | The judge lists nothing (plan ruling 17): the outstanding gaps are the record's and the tool prints them. The rationale stays, and at a CEILING it is about rulings the bench itself made at the limit, which the sentence does not say |
| L6 | `C/setup.go:86`, the `--max-epochs` help; `R/params.go:13-14`; `F/skills/research/SKILL.md:7` | "the sitting that opens the last epoch dispatches nobody, and a run with parties still ready there ends CEILING" | The final sitting dockets each open material gap and dispatches the closings owed |
| L7 | `C/seat/help/dispatch.md:25`, the empty-plan paragraph; `:17`, the remand sentence | at the limit the readied parties "are not dispatched beyond the closings they owe"; a remand whose exchange waits on blue leaves the gap open, holding the PASS | `:25` does not say the final sitting's plan dockets, and its early ending holds only where no material gap waits on blue (ruling 5). `:17` is true only of a gap that is not material once ruling 5 dockets the material one |
| L8 | `scripts/agentgen/src/red-chair.md:12`, its closing sentence | "`ceiling` means every open material gap is at its limit — remanded, given its one more exchange, still at impasse, and remanded again — or, with `epoch_limit_reached`, …" | The first arm is the deleted count; `ceiling` comes with `epoch_limit_reached` alone |
| L9 | `debate.js:907`, the chair's line at `final_sitting` | "ONLY THE CLOSINGS OWED ARE FILED AFTER YOU: decide on the board as it is" | It does not say the open material gaps are docketed there |
| L10 | `debate.js:1132`, the terminal sitting's prompt | rule each docketing "for one side of its pair, whose statement the record applies — a side that stated nothing cannot win" | At an `epoch_limit` docketing the raiser states no text and can win: a ruling for it applies nothing and leaves the gap open (ruling 4) |
| L11 | `F/skills/research-protocol/references/run-directory.md:71-72` | the run ends "when the run reaches its epoch limit with parties still ready (CEILING, the limit named as the reason)" | True of both runs, and the paragraph it opens (`:73-78`, heading 4) is restated whole: it gains what the limit dockets |
| L12 | `README.md:115` | "A run ends on a red PASS or on detected deadlock. The epoch limit is a spending limit" | Nothing detects a deadlock once impasse goes; a run ends on the PASS or at its limit, where the bench rules what is open |

Generated or pinned copies that follow a restated text: `R/recordpb/annotations_gen.go:139`, `R/recordsql/testdata/schema.sql:184`, `R/recordpb/record.pb.go:288`, `:9083` (L1); `T/internal/report/assemble.go:641`, which prints L1's `means` in `run.md` through `meaningOf` (`:661`), and `F/agents/lead-judge.md:665` with its `F/agents-claude/` twin, the outcome page's row; `T/internal/difftest/testdata/manual_runs_every_help_page_live.golden:511`, `:2399` and `error_catalogue.golden:119`; `error_catalogue.golden:116`, the refusal that prints L2; `C/seat/help_gen.go:66` and `F/agents/red-chair.md:13`, `:215` with their twins (L7, L8); `F/tests/simulator/testdata/prompt-judge-terminal.golden:7` (L10) and `prompt-red-chair.golden:39` (L9). Assertions that pin the old words and are rewritten first: `T/internal/report/assemble_test.go:99`, `T/internal/report/conductplacement_test.go:90`, `F/tests/simulator/debate.test.mjs:326`; the comment at `R/enums_test.go:162` names the old `means`.

**Unchanged** (13 rows, 25 sites)

| # | Text | Why it stays true of run A and of run B |
|---|---|---|
| U1 | `R/verdict.go:149`, the derivation's reason ("the parties ready at the chair's last sitting were not dispatched beyond the closings they owed and PASS is not permitted"), and `debate.js:1108`, the engine's | It says why the run stopped and names no gap: in both runs the final sitting dispatched the closings and nothing else, and no PASS stands. Pinned at `R/reopened_test.go:541`, `C/epochlimitexit_test.go:282`, `debate.test.mjs:344` |
| U2 | `R/dispatch.go:874`, `:895`, `:897`, the plan's `why` lines at the limit | Each counts the parties kept and not kept at that sitting; the docketing's own `why` line (`:601`, heading 1) carries the rest |
| U3 | `R/dispatch.go:117`, `:123`, the `desc` of `final_sitting` and `epoch_limit_reached` (`debate.js:420`, `debate.py:60` through `enginegen`) | Both describe who is dispatched, which the rulings leave as it is |
| U4 | `C/chair/dispatch.go:71`, "nobody is dispatched, and the run ends CEILING" | Printed only for an empty plan at the limit (`:68-70`): the final sitting with no closing owed, so with no open material gap to docket, or the ending a sitting early |
| U5 | `C/seat/help/outcome.md:7` ("the dispatch plan's ceiling (the run's epoch limit reached)"); `C/bench/outcome.go:134`; `T/internal/report/assemble.go:706` | Each names the limit as one of the three derivations and says nothing of the board |
| U6 | `scripts/agentgen/src/lead-judge.md:81` ("the run ends at its ceiling however you rule it"), `:128`; `debate.js:905`, its closing clause ("with ceiling the run is at its epoch limit") | The standing rule the plan applies (§III.0): the outcome at the limit does not turn on the rulings |
| U7 | `T/internal/report/layout.go:156` and `basis.go:54-80`, the basis table of `report.md` | "at a ceiling or a halt, each open material gap": one row per upheld gap in run A, "none" in run B. It names no ruling; its row links to the board, where the gap's block holds the ruling's line (plan ruling 10; heading 13) |
| U8 | `T/internal/terms/terms.json:640`, the `outcome` term; `R/recordpb/record.proto:354`, the `means` of `RUN_OUTCOME_UNVERIFIED` | Lists of the words; neither says what CEILING means |
| U9 | `F/skills/research/SKILL.md:44` ("at the epoch limit the record derives CEILING"); `docs/local-development.md:305` | True of both; the first line changes for `--k-max` (heading 4) |
| U10 | `README.md:180` | It describes the shipped run under `research/2026-08-23_research-loop-counterparts/`, whose `report.md:3` is that run's own output |
| U11 | `law/precedents.md:111-128`, `ceiling-names-the-stop-not-the-board` | Affirmed law, and it is run B's rule already: a run its limit stops is CEILING "whether the board is full or empty" |
| U12 | `law/precedents.md:130-147`, `open-at-a-ceiling-stop-is-not-carried` | Its scope "does not reach a gap the bench ruled"; a gap ruling 6 leaves unruled is "`open` and nothing more", as it holds |
| U13 | `T/internal/dashboard/render.go:270`, `:277` | "the ceiling" there is the epoch limit as the progress bar's length |

**The judge's list (plan ruling 17; L5).** Search J, from the repository root: `git grep -niE 'outstanding gap|outstanding_gaps|gaps_outstanding|compromise rationale|with their dispositions' -- . ':!plans' ':!run-archive' ':!research'`. 12 lines in 8 files, each read at its line.
- The duty, 3 lines: `scripts/agentgen/src/lead-judge.md:131` and its generated copies, `F/agents/lead-judge.md:150` and `F/agents-claude/lead-judge.md:150`. **Changes** (L5): the list goes and the rationale stays.
- The engine's return count, 9 lines, which is another thing: `debate.js:1169`, `:1198` (`gaps_outstanding`, the board's open count as the assembly envelope returned it); `debate.py:468`, `:570` (`outstanding_gaps`, the number of exchanges on the last plan); `F/skills/research/SKILL.md:53` (the lead relays the engine's envelope); `T/internal/debatejs/debatejs.go:575` (the simulator's read of it); `F/tests/simulator/debate.test.mjs:215`, `:312`, `:1867`. Unchanged: an integer the engine derives, which no seat writes.
- Where a list could be carried, each read, and none is: the assembly prompt (`debate.js:1156-1162`) asks for the outcome's reason, "the judgement, never a recap of the sitting", and names no list; `debate.py:558-561` names neither; `C/seat/help/outcome.md` and `assemble.md` name neither; the assembly envelope holds `open_gaps` and the record's read, and nothing else (`debate.js:1145-1153`); `T/integration/surface/envelopevocabulary_test.go:66-80` lists the facts the record holds and no envelope restates, the per-gap `dispositions` among them. No record field takes a list of gaps from the judge. The rationale has its field and keeps it: the outcome event's `prose`, which the flag `--reason` writes (`R/recordpb/record.proto:2869-2879`).
- No gate or test asserts the list: J finds the duty's words in no test and no golden, and the generated copies are gated by `agentgen -check`.
- What the tool prints of the outstanding gaps (heading 9, "Where a bench ruling on a gap is rendered"): every open gap in the risk matrix of `report.md` and on the board, at every outcome; an "Open material defect" row of the basis table per open material gap at a CEILING and at a halt, and none at UNVERIFIED (`T/internal/report/basis.go:78-81`).
- The wider read, `git grep -niE '\bcompromise\b|\boutstanding\b'` under the same paths: 106 lines in 47 files. The hand-written lines under `F/` and `scripts/agentgen/` were read: a seat's `outstanding` duties, a motion outstanding, the halt's "compromise safety", the plugin descriptions' "the final compromise", and the three lines of the duty. None is a second carrier of the list.

**Comments, restated with their code** where the rulings make them false: `R/dispatch.go:104-106` ("no open gap holds the run at a ceiling"), `:856-861` and `:878-880` ("the final sitting dispatches nobody"), `R/verdict.go:129-131`, `R/positionheard.go:35-36`, `R/impasse.go:122`, `T/internal/report/chart.go:9-10` (run B ends CEILING with no open board); and the test comments S1 finds: `R/epochlimit_test.go:17`, `R/m38heldout_test.go:18`, `:95`, `R/withheldpass_test.go:218`, `debate.test.mjs:1172`, and in `T/releasegate/fuzz/`: `fuzz_test.go:4459`, `:8272`, `:11880`, `lensturn_test.go:385`, `positionheard_test.go:148`, `remandroute_test.go:266`. The comments S2 and S4 find at `R/dispatch.go:680`, `:886`, `:928`, `:954`, `:962`, `R/passblockers.go:645`, `R/declarations.go:26`, `C/dashboard_serve.go:213`, `T/internal/report/assemble.go:639-640`, `:652-653`, `:1160`, `T/internal/report/site.go:218-219`, `debate.js:822-831`, `:959`, `:1083`, `:1125` say only that a run at its limit ends CEILING, and stay.

**S1's hits that are not about the limit**, which S1 still returns once the texts above are restated (the check of the plan's §V 9): `debate.test.mjs:127` (a failed chair sitting), `:1392` (an attestation); `T/internal/debatejs/debatejs.go:343`; `T/releasegate/fuzz/fuzz_test.go:11213` (the driver's fallback plan); `T/releasegate/fuzz/positionheard_test.go:122` (an overruled position); `R/m38heldout_test.go:107` (a failure message for a plan short of the limit); and three lines of shipped run output under `research/2026-08-23_*`.

---
## 11. The release fuzz's tallies: kept, re-keyed or deleted

Read on the tree of 7e8885846 in `T/releasegate/fuzz/`; nothing there is run for this census. A tally is **deleted** only where the product path it counts is removed, **re-keyed** where the path survives under the new cause, and **kept** otherwise. A kept tally the sweep stops reaching is given a drive; it is never deleted for being unreached. Which docketing each drive reaches today is read from the drives' helpers and from `partyMust` (`partydrive_test.go:29-41`), not from a run: Phase 0 lists what a sweep with the two terms out of reach leaves at zero, and the plan's §V 6 is the check on the tables.

**The tables.** The sweep gates five sets: `proposalGateKeys` (35 keys, `proposalgates_test.go:24-60`) with `proposalOracles` (`:62-67`); `partyGateKeys` (77 keys, `partygates_test.go:24-112`); `lifecycleTally.gates()` (`lifecycleseed_test.go:218`); `readingTally.gates()` (`readingdebt_test.go:154`); and the gates written inline in `judgeSweep` (`sweeptally_test.go:898-1617`, 94 failure lines). The forced seeds are one table (`forcedseeds_test.go:24-61`).

**Re-keyed: four keys renamed, one described anew, and one oracle**

| Tally | Becomes | What drives it |
|---|---|---|
| `docketing:impasse` | `docketing:epoch_limit` | every run that ends at its limit over an open material gap; forced on `limitSeed` |
| `answer:impasse:raiser`, `answer:impasse:author` | `answer:epoch_limit:raiser`, `answer:epoch_limit:author` | the terminal sitting's rulings on `limitSeed`, one for each side at least |
| `conceded:raiser:impasse` | `conceded:raiser:epoch_limit` | the raiser's close of a gap docketed in the epoch that holds blue out (ruling 5), on `limitSeed` |
| `gog:author_word` | the same key, its description naming the new cause | the author lens's word on a gap about its gap, left open to the limit's docketing on `gapOnGapSeed` |
| the docket-order oracle and its count `docketsAfterAudit` (`lensturn_test.go:574-612`, gated at `sweeptally_test.go:1349`) | keyed on `epoch_limit`, and scoped | The rule "a gap is docketed by the limit only after its lens has sat on blue's last act" holds of a gap blue authors whose raiser's sitting in the epoch that holds blue out was admitted: that epoch sits no blue, so the lens's sitting there follows blue's last act. It does not hold of a gap about a gap, whose author lens is held out of no epoch and may act there with no audit before the final sitting's docket, nor of a gap whose raiser's sitting in that epoch failed. The oracle tells the three apart by the record's fields (the gap's `about_kind`; the lens's sitting and whether it closed admitted), fails on the first alone, and counts the other two apart; `docketsAfterAudit` counts the first and stays gated above zero. A docketing written in the epoch that holds blue out is written only where no turn of its raiser's stands on the gap (ruling 5), so it never meets the oracle's failing condition, a turn come and not sat; the two kinds the rule does not cover are dockets of the final sitting |

`limitSeed` runs at a forced limit of 2 today (`forcedEpochLimit`, `fuzz_test.go:8283`). A limit of 3 is the smallest that reaches both dockets: a gap minted in epoch 1 is docketed in epoch 2, which holds blue out, and a gap minted in epoch 2 at the final sitting. Read from `isFinalEpoch` and `blueHeldOut` (`R/dispatch.go:930-942`), not run.

**Added: one key** (ruling 12). `bench_close_raiser_left_open`, in `partyGateKeys`, which holds 77 keys before and after, `conceded:author:impasse` leaving it (`proposalGateKeys` goes from 35 to 33): a ruling for the raiser on a close proposal, made in the terminal or the assembly sitting, that wrote no closing word and no bench act and left its gap open. The name is new: `git grep -nE 'bench_close_raiser|raiser_left_open'` over the tree finds nothing. The exit's drive (`ruleDocketAtExit`, `fuzz_test.go:11612`) answers from `record.PositionsOf` (`proposal_test.go:150-178`), so it names the raiser wherever `Stated` holds and reaches the new cell on a close proposal standing at the limit; `partyMust` ties the key to its seed.

**Deleted: 3 keys, each with the product path it counted**

| Tally | The path, and why it is gone |
|---|---|
| `answer:impasse:remand` | a remand of a tool-written docketing on a count. The bench rules an `epoch_limit` docketing at the exit alone, where a remand is refused (`R/sitsafter.go:93-129`); the refusal stays counted by `remand_no_parties_after_refused` |
| `unstated_side_refused:impasse:raiser` | an answer for a raiser whose closing stated no text. At the new cause the raiser's position is the gap as it stands, stated by the record (`R/benchanswer.go:82-87`), so no such refusal exists |
| `conceded:author:impasse` | the author's take of the raiser's statement at a tool-written docketing (`R/author.go:170-196`). No sitting admits it at the new cause: every sitting of the author's after an `epoch_limit` docketing is for closings alone (`R/actjudge.go:50-80`; blue's in the epoch that holds it out, either party's at the final sitting), and the take is an act. The cause refuses nothing here: the concession readers key on grade movement alone (`R/docketing.go:274`, `R/author.go:188`), and a gap's standing statement holds its mint's prescription (`R/statement.go:24-27`) |

**Kept, and driven today at an impasse docketing: the drive moves.** Each of these counts a path that needs a docketing whose raiser states text, wording or grades, or a remand the bench may rule twice. Once the impasse arm of `closingTakesText` goes (`R/docketing.go:613-615`), the docketing that takes a statement is the one holding the author's close proposal (`:619-628`). Each drive reaches its docketing today by stalling the gap under `k = 1, kMax = 2` until the dispatch dockets it (`gapongapseed_test.go:348-360`); it reaches it afterwards by the author's close proposal, which its raiser leaves untaken. The staged tests' helper `docketAtImpasse` (`placeheld_test.go:248`; called at `:383`, `:431`, `benchretireturn_test.go:55`, `partygatesstaged_test.go:33-34`) stages a proposal docketing in its place.
- On blue's gaps (`partyTextSeed`): `closing_no_text`, `concession:author:edit`, `author_accept:blue_edit:sentence`, `author_accept:blue_edit:section`, `author_accept:retire:anchor`, `conceded:author:blue_edit`, `conceded:author:retire`, `bench_no_lens_after_refused`; and `partyBrokenSeed`'s two, `ruling_refused_off_first` and `bench_ruling_broke_refused`, which need two docketings and a statement.
- On a gap about a gap (`gapOnGapSeed`, `gogGradesSeed`, `gogBenchSeed`, `gogRemandSeed`, `gogTwiceSeed`, `gogAmendEndSeed`), where the author lens files the close proposal (`motion:lens:close`): `gog:statement`, `concession:author:amend`, `author_accept:amend:gap`, `author_accept:regrade:gap`, `gap_on_gap_grades`, `gap_on_gap_wording`, `amend:accept`, `amend:bench`, `bench_gog:raiser`, `bench_gog:author`, `bench_gog:remand`, `docketings_ended_by_amend:bench`, `docketings_ended_by_amend:accept`, `conceded:author:amend`, `conceded:author:regrade`, `gap_lock_refused`, `overturn_refused:grades`, `overturn_refused:wording`.
- The second remand's refusal (`remandPastLimitRefused`, `remandroute_test.go:492-514`; gated at `sweeptally_test.go:1314`): driven by a remand of a proposal docketing and a second proposal on the same gap, where ruling 1 refuses the second remand.
- `blueClosingWord` (`fuzz_test.go:1639-1657`) and `fileGapOnGapClosing` (`gapongapseed_test.go:118-141`) choose the author's word by the cause and follow it to `epoch_limit`.

**Kept, reached with no impasse docketing** (the other 76 keys of the two tables). In `proposalGateKeys`: `docketing:proposal`, `docketing:grade_movement`, `answer:proposal:raiser|author|remand`, `answer:grade_movement:kept|restored`, `tombstone:placed:raiser|author|kept|restored` (a ruling at the new cause places one by the standing arm, `R/tombstone.go:290-309`), `unstated_side_refused:proposal:raiser`, `blue_closing_word_refused`, `estopped_refused:regrade|close`, `closings_only_refused`, `final_sitting_closings:red|blue`, `motion:blue:close|regrade`, `accept:proposal:regrade|close|concession`, `concession:raiser:close`, `gog:raised`. In `partyGateKeys`: `motion:lens:close|regrade`, `raiser_accept:gog:close|regrade`, the eight `turn:*` keys with `section_turns`, the nine `answers:*` keys, `bench:close:raiser|author|remand`, `bench:regrade:raiser|author|remand`, `bench_sitting:docket|held_out|terminal|assemble`, `remand_no_parties_after_refused`, `tombstone_ended:ruling|estoppel`, `estoppel_other_lens_admitted`, `gap_on_gap`, `amend:raiser`, `amend:answer`, `author_turns_after_amend`, `conceded:raiser:close|accept_close|accept_regrade`, `conceded:raiser:proposal`, `conceded:author:proposal`, `grade_movement_ended_by_close`, `blue_resat_on_late_gap`, `late_gap_next_epoch`, `raiser_act_refused_while_standing`, `amended_row_marked`, `one_gap_redirects_ruled`. The limit's docket adds reach to four of them: `final_sitting_closings:red|blue`, `bench_sitting:terminal` and `remand_no_parties_after_refused` are counted on every run that ends at its limit. Ruling 12 takes reach from two refusals, each counted afterwards in a docket sitting alone: `bench_no_lens_after_refused` (`proposal_test.go:284-289`), in a docket sitting of the run's last two epochs (`bench_sitting:held_out`), and `unstated_side_refused:proposal:raiser` (`proposal_test.go:241-252`; driven at `partydrive_test.go:964-966` and `fuzz_test.go:11461`), in any docket sitting; the exit's call (`fuzz_test.go:11623`) reaches it for no close proposal, the drive reading `Stated` true there. Which sitting each seed rules its close proposal in today is not read to the sitting; a gated key left at zero is a red sweep (the plan's §V 6).

**The party oracles.** `partyOracles` (17 keys, `partygates_test.go:115-133`, each a defect at any count) is kept. Two of its models take a ruling for the raiser as its statement applied, a regrade proposal's excepted (`forRaiser && !regradeProposal`, `:643-644`): the mark that the ruling ended what stood on the gap its gap is about (`applied`, `:645-647`) and `oracle:side_stated_nothing` (`:648-650`). Each excepts as well the two rulings whose raiser's position is the gap as it stands, the limit's (ruling 4) and a close proposal's at the exit (ruling 12), told by the docketing's cause and by the bench sitting's occasion with the proposal's act. Without the exception `oracle:side_stated_nothing` counts a ruling for the raiser at the limit as a defect where the gap holds no prescription (`:648`), and the mark reads each such ruling as an application. `oracle:statement_applied_no_lens_after` (`:661-665`) is unchanged, and is the invariant both rulings rest on. `TestThePartyOraclesCountAPlantedDefect` (`partygatesplant_test.go:185-203` holds the two oracles' planted streams) gains one stream for each excepted ruling, counted at zero.

**Kept whole.** `proposalOracles` (three keys, each a defect at any count); `lifecycleTally.gates()` and `readingTally.gates()`, whose counts are of anchors, retires, cuts and readings and name no docketing cause; and the inline gates of `judgeSweep` other than the two above (`:1314`, `:1349`). Of those, five read the limit or a remand and stay as they are: `:1012` (the forced run on `limitSeed` ends at its limit), `:1088` (closings filed, an envelope refused while one stood, a plan that kept the bench waiting), `:1305`, `:1311` and `:1320` (the remand's route, blocking item and work-list item). `:1349` keeps its four counts: `lensAlone` is reached by grade movement's deferral and by the epoch that holds blue out, `docketsAfterAudit` as the table above says. `:1450-1462` (every command path, flag and enum value driven) then requires `epoch_limit` driven and no longer lists `--k`, `--k-max` or `impasse`.

**The terms in the harness.** `fuzzRunConfig(lanes, k, kMax, maxEpochs)` (`acts_test.go:234`) loses two parameters; its callers are in heading 5. The sweep's bound, which `k = 1, kMax = 2` give today (`fuzz_test.go:8053`), becomes the sitting limit Phase 0 measures.

**Limits of this heading.** The 94 inline failure lines are read by their failure lines, not each to its counter. Which of the moved drives a close proposal reaches without a new forced step is not known until the drives are rewritten; the plan's §V 6 holds the pull request to the tables above whatever the drives need.

---
## 12. Claims read and not run, and the check that holds each

The sweep, over both files: `git grep -nE 'pinned in §V|§V names|§V [0-9]+|read, not run|not run|not compiled|not verified|Inferred|Apparent|not read|not from running' -- plans/impasse-removal.md plans/impasse-removal-census.md`. Every hit is a reference to a numbered item of the plan's §V, or one of the claims below. A claim is in this table when the plan or this census states it from reading and the design rests on it; each names the §V item that fails when the claim is false, or says why none holds it.

| # | Claim, and where it is made | Check |
|---|---|---|
| C1 | Under a limit of 3 no sitting of blue's admits an answer: the first plan readies no blue, the tool engages blue on a late gap only from a sitting blue already has (`R/engagement.go:13-37`, `:96-104`, `:117-124`, `:160-165`), and epoch 2 holds it out. Under 4 the order is mint, answer, audit, docket (plan ruling 3; heading 9) | §V 2k; Phase 0's runs at 3, 4 and 5 |
| C2 | A material gap that waits on blue's act is docketed by the plan of the epoch that holds blue out, both closings are readied there, and blue or a lens can owe closings in two epochs (plan ruling 5; `R/dispatch.go:863-901`). Such a gap is one blue authors on which no turn of its raiser's stands (`R/remand.go:355-365`). Ruling 5 is its two plans: a gap about a gap, and a gap on which a turn of its raiser's stands, are docketed at the final sitting alone; of the remanded gaps whose exchange waits on held-out blue, the one nobody is readied on (`R/dispatch.go:629-630`) is docketed in that epoch, and the one a change naming no gap readies its raiser on (`:623-624`) keeps its route and is docketed by the final sitting's plan | §V 2c |
| C3 | The paths a low-limit smoke does not reach stay reached: a docket sitting the plan convenes, an applied ruling for the raiser and its audit, a remand, its exchange and the second's refusal (plan ruling 3, R2) | §V 6, by the keys heading 11 keeps: `bench_sitting:docket`, `answer:proposal:raiser|author|remand`, `bench:close:*`, `bench:regrade:*`, the remand gates at `sweeptally_test.go:1305-1320`, and the forced VERIFIED run on `verifiedSeed`; §V 2i |
| C4 | The `movement` map and `exchangeRound.moved` feed only `Stalled` (heading 2) | §V 3: the build after `Stalled` goes, and the reader search there |
| C5 | Where a ruling for the raiser at the new cause is read: `judgments.md`, `debate.md`, and the three places every open gap has, of which the board's block holds the ruling's line (plan §III.2; headings 9 and 13) | §V 2g, §V 2o |
| C6 | The other readers of a ruling take this one as any: the dashboard, the scorecard, the graph, `verify`, capture's precedent rows, the seats' debate view, the ruling's echo (heading 9). `R/gapacts.go:320-324`, `R/viewjson.go:1897`, `R/gapstates.go:118-127` and `R/replay.go:280-294` read a bench closure, which a ruling for the raiser is not | §V 2n |
| C7 | `debate.py` at the limit: closings at the final sitting, a further chair sitting whose plan readies nobody, then every ruling in the one assembly sitting (`debate.py:477-494`, `:557-562`) | §V 2h for the record's side; §V 10 for the script's. Not held by any check: that a real assembly sitting rules every docketing in its one sitting (plan R12). Phase 0's turns-per-ruling figure for it goes to the owner at Phase 0's stop (plan ruling 11; §V 12) |
| C8 | A terminal sitting that ends short delays rulings and loses none, in `debate.js` (`debate.js:1176-1188`; `R/benchsitting.go:125-134`; plan R8) | §V 2h; §V 10 |
| C9 | No archived gap holds two remands, so ruling 1 refuses no archived ruling at replay (heading 9; plan §III.5, R10) | §V 7, on the migrated records |
| C10 | `DocketingCauseAt`'s fallback overwrites a native proposal docketing's cause (heading 7) | §V 7: a staged native proposal docketing migrates with its cause |
| C11 | 33 impasse docketings in 13 archives, read from `wantDocketings` (heading 7) | §V 7: the per-run table of dropped rows sums to it |
| C12 | An open material gap the bench upheld and one ruling 6 left unruled read alike in `report.md`, and apart on the board and in `judgments.md`: on the board by the cause on each one's ruling line and, where the cause is `proposal`, by the act the proposal proposed, a close for the upheld gap (ruling 12) and a regrade for the other (plan R11; ruling 10) | §V 2g, both kinds in one record; §V 2o; §V 8 |
| C13 | The strict decode refuses a config that states `k` or `kMax` once the fields go (finding 3; plan criterion 1) | §V 2l |
| C14 | A gap blue never acts on still advances its exchange count, so the engine's no-progress valve does not stop the run before the limit dockets the gap ("Behaviour changes", item 1; `R/impasse.go:14-24`) | §V 2m |
| C15 | A remanded material gap takes `routeRemandOwed` once the route is keyed on `latestRemandOwed`, and grade movement's deferral ends after one audit ("Behaviour changes", items 3 and 4) | §V 2i, §V 2j |
| C16 | `limitSeed` at a forced limit of 3 reaches both of the limit's dockets, and the docket-order oracle holds at the new cause of the docketings its rule covers (heading 11) | §V 6: the seed's run is short of a gated key and red; the oracle's three counts are read |
| C17 | Which docketing each fuzz drive reaches today (heading 11) | Phase 0's list of tallies left at zero; §V 6 |
| C18 | Each text heading 10 leaves unchanged is true of run A and of run B | §V 9, and §V 2e and 2g, which print the tool-written ones for both runs |
| C19 | The board's line prints for every kind of ruling the plan's ruling 10 names, from the ruling's row by the two reads `motions()` takes, and a block with the line in it still ends at its blank line for the readers that find it there (plan §III.2; heading 13) | §V 2o |
| C20 | Once the translation drops the impasse rulings, no migrated archive holds a bench ruling on a docketing or an upheld position that names a gap, and m29's G-6f6f47fb is open under a docketing that stands unruled (heading 13; plan §III.5) | §V 7: the count of ruling lines over every migrated archive's board is zero, and m29's block is read |
| C21 | Before the translation, `2026-10-27_is-91-prime-m35` migrates with its remand of G-91f0c8e6 and the gap open at the run's end (heading 13, from the stored record and `wantKept`) | §V 7: the one reading at the commit that adds the line |
| C22 | A close proposal's docketing ruled in the terminal or the assembly sitting has no text side once `positionsAt` tests the sitting, and the rest follows from code that stands: the raiser's position is stated by the record (`R/benchanswer.go:82-87`), a ruling for it is given no closing word (`:279-296`), validate wants no act of the bench's beside it (`:324-334`, `:358`), the verb writes none (`C/motion/docketrule.go:178-196`), and the gap stays open. A ruling for the author applies the close, and a remand is refused (`R/sitsafter.go:114-128`). Today such a docketing admits the answer for its author, but for a raiser's text the report already carries (plan ruling 12, L10, R13; heading 9) | §V 2p, whose first group is red on main; §V 2f; §V 8 counts the close proposals a live run ruled at the exit, by side |
| C26 | Ruling 12's cell reaches the close proposal filed in the last epoch blue acts in, and no earlier one: that proposal's window is its raiser's sitting in the epoch that holds blue out, the final sitting's plan dockets it, and the terminal sitting rules it. One filed an epoch earlier is docketed by the plan of the epoch that holds blue out and ruled in a docket sitting, where no lens sits after (`R/sitsafter.go:28-34`) and the answer is the author's as it is today (`R/dispatch.go:499-526`; plan §III.0, "Decided here"; R13) | §V 2p, its second group; §V 8 counts the close proposals ruled in a docket sitting of the last two epochs |
| C27 | The ruling adds no record shape and no reader's arm: it is the row a regrade proposal's ruling for the raiser is, and each reader takes it as that one. It moves nothing by `movesGap`, is no application on a gap about a gap (keyed on the word `repaired`, `R/docketing.go:170-177`), places the ruling tombstone, and is ruling news by the arm at `R/retirement.go:369-370` (heading 9) | §V 2p, by the ruling's row, the bench's acts and the gap's state; §V 2n, by each reader outside the document set |
| C23 | The author's take of the raiser's statement is not refused by the cause at an `epoch_limit` docketing and is admitted by no sitting after one (heading 11; plan §III.2, W3) | §V 2c |
| C24 | Each line heading 14 lists as unchanged holds at an `epoch_limit` docketing for the reason its letter gives | §V 9: the class check; §V 2c, 2d, 2f and 2p drive the acts the reasons rest on |
| C25 | Grade movement's deferral is spent by a sitting of the lens's that opens after the regrade, and not by the sitting that made it (plan §III.2) | §V 2j, in the order it names |

Not claims the design rests on, and held by no check of their own: the list of tests restated by hand (heading 9) is by hit count and file name, and each of those files fails at compile or at `go test` once the enum value goes (§V 3); `R/dispatchnext.go`, `R/closingowed.go` and `R/grademovement.go` are read in part (Limits). Whether each of the five other plan files that pass `--k-max 2` is built is not read (heading 4): plan ruling 16 edits none of them. At UNVERIFIED the basis table of `report.md` holds no row for an open material gap (heading 10, from `T/internal/report/basis.go:78-81`): the plan changes neither table, and ruling 17's sentence names no table.

---
## 13. The board's open-gap block and its line per bench ruling (plan ruling 10)

Searched and read on the tree of 7e8885846; nothing is run but the searches and a read-only scan of the stored records. Each consumer gets one line with its verdict: **changes**, or **unchanged** with the reason.

**Searches**
- B1, the renderer and its callers, from `T/`: `git grep -nE 'boardSection\('`. 6 lines in 5 files.
- B2, every tracked file that holds a rendered board, from the repository root: `git grep -lE 'Open gaps \(|Closure index \(' -- . ':!plans' ':!run-archive' ':!research'`. One file, `T/internal/report/assemble.go`: the two sub-headings the renderer prints are in no golden, fixture or document.
- B3, every test that reads the board or names `docket.md`, from `T/`: `git grep -lE 'FileDocket\b|docket\.md|boardSection\(|gapBlock(Of)?\(' -- '*_test.go'`. 20 files.
- B4a, the carriers of the board's description, from the repository root: `git grep -nE "the gaps on the record and the chair's spot-checks|the board red and the bench wrote" -- . ':!plans' ':!run-archive' ':!research'`. 8 lines.
- B4b, every other text or code line that names the document, from the repository root: `git grep -nE 'docket\.md|FileDocket\b' -- . ':!plans' ':!run-archive' ':!research' ':!*_test.go' ':!*.golden' ':!plugins/frank-exchange-of-views/agents' ':!plugins/frank-exchange-of-views/agents-claude'`. 18 lines. The same pattern over `F/agents` and `F/agents-claude` finds 26 files, each a generated copy of a line below.
- B5, what the report package reads of a ruling today, from `T/`: `git grep -nE 'DocketingsOf\(|MotionsOf\(|Work\.GapIDs|DocketRulingGap\(' -- internal/report ':!*_test.go'`. 6 lines.

**The renderer (B1)**
- `T/internal/report/assemble.go:840-908` `boardSection`; the open block is `:847-865`. **Changes:** one line per bench ruling on the gap, after the readings, joined by the block's hard break (plan §III.2).
- `T/internal/report/layout.go:191`, the board's row of the layout: the one caller outside tests. Unchanged: it passes the run and the family, which hold the rulings.
- `T/internal/report/assemble_test.go:933`, `:958`; `amendedrow_test.go:30`; `amendedwording_test.go:30`: each renders a board of gaps with no ruling and reads it by substring. Unchanged.

**What the line reads (B5)**
- `T/internal/report/motions.go:17-18`: `record.MotionsOf` and `record.DocketingsOf`, the two reads the Motions section takes. The line takes the same two: a ruled docketing by `Docketing.GapID`, and an upheld position by `Motion.Work.GapIDs` (`:121-122` prints those ids today).
- `R/docketing.go:27-45`, `:77-99`: `Docketing.ID`, `GapID`, `Cause`, `MotionID`, `RulingSeat`, `Ruled()`, `Standing()`, `Word()`. Relied on: every word of a docket ruling's line is one of these fields, or the act of the proposal the docketing holds.
- `R/motion.go:187-189` `Motion.Act`, "regrade" or "close" for a proposal and empty for every other motion; the line reads it from the `MotionsOf` read above, by `Docketing.MotionID`. Relied on: with ruling 12 a close proposal and a regrade proposal can each leave an open gap ruled for its raiser under the cause `proposal`, and the act is the field that tells them apart. Its comment names the impasse filing and is restated (heading 2).
- `R/motion.go:167-203`: `Motion.ID`, `Subject`, `Ruling`, `RulingBy`, `RulingSitting`, `Work`. Relied on, for a position's line.
- `R/retirement.go:342-374`: ruling news takes the gap's ruled docketings as the bench's rulings that leave a gap open (a remand, a proposal's ruling for either side, the moved grades kept or restored). Relied on as the statement of the set; the board's line takes it without that reader's test for a material gap.
- `T/internal/report/assemble.go:1128`, `:1211-1235` (debate.md, LEAD) prints docket rulings and no position ruling; `:1287` counts petitions. Unchanged; it is why the line points to `judgments.md`.
- `T/internal/report/assemble.go:998-1000` `closureDetail`: its pointer's words are reused. Unchanged.

**Readers of the block or of `docket.md` (B3, and the non-test readers)**
- `T/internal/cli/mintreason_test.go:87` `gapBlock` and `R/migrate/readingmints_test.go:433` `gapBlockOf`: a gap's block runs to the next blank line. Unchanged, and a constraint on the design: the line is inside the block, with no blank line before it. `T/internal/cli/readingsource_test.go` reads blocks through `gapBlock` for the `read for the sentence` line; unchanged.
- `T/internal/report/assemble_integration_test.go`: its two tests remand G1 (`:126-140`, `:472-483`) and assemble the set; the first reads `docket.md` (`:170`, `:225`) and lists what `report.md` never carries (`:216`). **Changes:** G1's block holds the remand's line, asserted there, and the line joins the never list.
- `T/internal/report/seatinput_test.go:152-161`: a remand of G1 in `assembleHostile`'s record (`:95`), whose every seat field is hostile text. Its board holds the line. Unchanged: the line prints ids, a seat id and enum words, and no text a seat wrote.
- `T/internal/report/showsthework_test.go:98-101`: a ruling for the author that closes its gap, read in the closure index. Unchanged: the closure index is not edited.
- `T/internal/report/assemble_test.go:691-699`: a remand in the record of `TestDebateTranscriptFromEvents`, which renders the transcript and no board. Unchanged.
- `R/migrate/readingmints_test.go:188-205`: `docket.md` of the migrated 2026-11-04 eiffel archive through event 845, read for the readings of two gaps. Unchanged: it reads each block by substring, for the `read for the sentence` line.
- `T/internal/capture/footnoteintegrity_test.go:114` and `capture.FootnoteIntegrity` (`T/internal/capture/capture.go:449`): footnote labels across the shipped documents. Unchanged: the line holds no footnote.
- `T/internal/cli/composedsection_test.go:158`, `subjectheading_test.go:163`, `wovennote_test.go:177`, `seattextnotes_test.go:63`: the refusal of text written under the board's heading, and a footnote on the board. Unchanged. `T/internal/report/basis_test.go:84-101`: the basis table's links to the board. Unchanged.
- `T/internal/report/md_test.go`, `site_test.go`, `sitehtml_test.go`, `sitejs_test.go`, `spotcheckreaders_test.go`: the site's rendering of hand-written fixture documents, and the spot-checks. Unchanged: `md_test.go:134` pins that a hard break renders as a line break, which the line relies on, and `linkIDs` (`T/internal/report/md.go:845`) links an id wherever the set anchors it.
- No seat reads `docket.md`: a seat reads the board through the record tool (`F/skills/research-protocol/references/run-directory.md:20-21`), and its own gap view is `T/internal/view/view.go`, which is not edited (plan §III.2).

**Carriers of the board's description (B4a, B4b)**
- `T/internal/report/layout.go:189-190`, the board's row: `From` and `Path`. **Changes** (plan §III.3). Regenerated copies: `C/seat/help_gen.go:16`; `F/agents/lead-judge.md:361-362`, `F/agents/blue-synthesizer.md:1112-1113` and their `F/agents-claude/` twins; and the golden `T/internal/difftest/testdata/manual_runs_every_help_page_live.golden:207-208`.
- `T/internal/report/docs.go:188`, the document's blurb, printed in the run's index (`:473`) and on the site's tab (`T/internal/report/site.go:101`, `site.html.tmpl:19`, `:28`). **Changes** (plan §III.3). No test or golden holds its words.
- `README.md:168`, "the board all three parties wrote". Unchanged: it names the writers.
- `F/README.md:9`: the list of the run's documents. Unchanged here; the line changes for `--k-max` (heading 4).
- `F/skills/research-protocol/references/run-directory.md:24`, "the board: every gap, why it was minted and how it closed, red's spot-checks". Unchanged: a one-line gloss that names no line of an open gap's block.
- `F/docs/citations-and-bibliography.md:224`, `C/seat/verbs.go:306` (in 26 agent definitions) and `R/standingreading.go:896`: the `read for the sentence` line. Unchanged.
- `T/internal/report/assemble.go:751`, `basis.go:21`, `:70`, `layout.go:156`, `:188`, `site.go:186`, `docs.go:51`, `:62`, `:182`, `:187`: the file's name, its place in the set, and `report.md`'s links to the board. Unchanged: `report.md` names no ruling.

**Goldens.** One changes: `manual_runs_every_help_page_live.golden:207-208`, with the layout's row. No golden renders a board (B2), so the line's own text is pinned by the test strings of the plan's §V 2o.

**Archives: which hold a bench ruling on a gap** (read-only scan of each stored record, 39 SQLite records: its `remand` view, its `docketing` and `motion_rule_docket` tables where it has them, `motion_rule.ruling_case`, `motion_rule_position_gap_ids`, and `gap.open`; and the event files of the six archives older than SQLite)
- Docket rulings that survive migration today are 16, by `wantKept` (`R/migrate/docketingarchive_test.go:207-218`): 10 for the author with `not_a_defect`, which close their gaps, and 6 remands. Each answers an impasse docketing, so the translation drops all 16 (plan ruling 8).
- The six remanded gaps, by each stored record's `remand` view and `gap.open` at the run's end: m35 G-91f0c8e6 is open; 2026-11-04 eiffel G-72aab1f2, 2026-11-11 eiffel G-6e7c400f, m37 G-deced912, m38 G-845422d8 and 2026-12-09 great-wall-leo-visibility G-d00c430e are closed.
- Upheld positions that name a gap: none, and no archive holds a position ruling of any word. 11 stored records hold `motion_rule_position_gap_ids`, each with no row; the other 28 predate the table. In the 38 records that hold `motion_rule.ruling_case` it reads `docket` (48 rows) or is empty (78 rows, each a ruling on a grade or an inquiry motion); the one older SQLite record, 2026-09-02 quadratic-formula, holds rulings on `direction`, `grade` and `petition` subjects; the six archives older than SQLite hold no ruling whose subject is a position and no `upheld`.
- The migration writes no position ruling and gives none a gap: `git grep -nE 'PositionHearing|PositionRuling|motion_rule_position' -- R/migrate ':!*_test.go'` returns three lines, each a field list of `remap.go` (`:173`, `:182`, `:191`), and `R/migrate/eraentries.go:182-215` translates a ruling on a grade or an inquiry motion to no event. So the migrated records hold none either: read from the stored records and the migration's code, not run.
- The one docketing the translation leaves, m29 G-6f6f47fb (grade movement), stands unruled at the run's end with its gap open (`R/migrate/docketingarchive_test.go:198-204`).
- So on the final head no archived board holds a ruling line, and before the translation one does: m35's, on G-91f0c8e6. The plan's §V 7 holds both, and the line on a real gap under a ruling the test drives.

**Limits of this heading.** The scan reads the records as stored, each under its own schema; no migration is run for it, and the migrated records are read by the plan's §V 7, whose count of ruling lines over every migrated board is the check that an archive holds no upheld position naming a gap. B3 finds a test by the file's name or the renderer's: a test that reads a board through another helper is not found by it, and fails at `go test` where it pins a block the line changes.

---
## 14. Every text on how a run ends, how a gap reaches the bench, and what a party or the bench may do at a docketing

The limit's docketing is a docketing no shipped text was written for: its raiser states no text, a ruling for the raiser leaves its gap open, and it is ruled where no remand is open and, but in the epoch that holds blue out, where no party can concede. A close proposal ruled in the terminal or the assembly sitting is a second such docketing (ruling 12): a ruling for the raiser there applies no text and leaves the gap open. A text belongs to this heading when it says how a run ends, how a gap reaches the bench, or what a party or the bench may do at a docketing. Each hit of the searches below gets one verdict: **restate**, with the row of the plan's §III.3 (or the entry of §III.2) that holds the meaning it must carry; **generated copy**, which follows its source; **unchanged**, with the letter of the reason it holds at an `epoch_limit` docketing and at a close proposal ruled at the exit; or **other sense**. Heading 10 holds the texts on what a run that ended at its limit means, and its rows L1 to L12 are named here where a search below finds them too.

**Searches.** From the repository root, case-insensitive, each hit read at its line with the lines around it:
```
F=plugins/frank-exchange-of-views; T=$F/tools
D1='deadlock'
D2="raiser's statement|whose statement|side's statement|stated nothing|cannot win|disposes of a docketed|conce(de|ssion)"
D3="reach(es|ed)? the bench|reach(es|ed) you (when|too)|before the bench|a gap before you|statements before you|back to (you|the bench)|to the bench|the record dockets|dockets? (it|the|them|every|each)|docketed (for|at|by|again)|(is|also) docketed"
D4="the bench (rules|applies|disposes|chooses|answers|sides|closes|may|decides|upholds|can only)|applies the (named )?side|answers? for a side|sid(e|es|ed) with|--for-raiser|--for-author|rul(e|es|ed|ing) for (the|its|a|one|you)\b|statement the record applies|record applies the side"
D5="run ends|ends the run|run ended|termination|until red passes|never counted|run's end"
TEXT="$F/skills scripts/agentgen/src $T/internal/cli/seat/help $T/internal/terms/terms.json $F/docs $F/README.md README.md docs AGENTS.md $T/internal/record/recordpb/record.proto :!$F/docs/vocabulary.md"
GO="$T :!$T/internal/cli/seat/help :!$T/internal/terms/terms.json :!$T/internal/record/recordpb/record.proto :!$T/internal/record/migrate :!*_test.go :!*_gen.go :!*.pb.go :!*.golden :!*.sql :!*.json :!*.txt"
git grep -niE "$D1" -- . ':!plans' ':!run-archive' ':!research'
for D in "$D2" "$D3" "$D4" "$D5" "$D2|$D3|$D4|$D5"; do git grep -niE "$D" -- $TEXT; git grep -niE "$D" -- $GO; done
```

| Search | What it finds | Seat and reader text (`TEXT`) | Shipped Go (`GO`) |
|---|---|---|---|
| D1 | the word `deadlock`, over the whole tree but `plans/`, `run-archive/` and `research/` | 53 lines in 33 files, both scopes and every other tracked file together | |
| D2 | a side's statement, what a side that stated nothing can do, a concession | 43 lines in 21 files | 150 in 40 |
| D3 | how a gap reaches the bench, and what the record dockets | 67 in 23 | 164 in 47 |
| D4 | what the bench does with a docketing: the side it names, what is applied | 66 in 29 | 157 in 52 |
| D5 | how a run ends | 55 in 13 | 83 in 35 |
| D2 to D5 together | the union, which is what is partitioned below | 183 in 40 | 513 in 105 |

**The scopes.** `TEXT` is every hand-written source a seat or a reader is handed: the skills and the engine's two scripts, the sources `agentgen` writes the agent definitions from, the help documents, the terms, the plugin's documents and README, the repository's README, `docs/` and `AGENTS.md`, and `record.proto`, whose `means` are printed to seats. `GO` is the tools module's shipped code: its refusals, work-list rows, `why` lines, flag help and comments. Left out of D2 to D5, each because it follows a source the scopes hold and is read when that source changes: the generated agent definitions (`F/agents/`, `F/agents-claude/`), `F/docs/vocabulary.md`, `*_gen.go` and `*.pb.go`; goldens, `*.sql`, `*.json` and `*.txt` fixtures; and tests, which fail or are read with the text they pin (the plan's §V 3, §V 5). `R/migrate/` is left out as the translations' own history, but for the one drop reason D1 finds. D1 runs over the whole tree because the word is rare and names the mechanism the plan deletes.

**The reasons a line is unchanged.** One letter per line; each reason is a fact of the design (the plan's §III.2) and is driven by a record test (heading 12, C24).
- (a) It says what a ruling that closes a gap does, or what a closing word is. A ruling for the author at the limit's docketing is such a ruling, and a ruling for the raiser there closes nothing and is not described by it.
- (b) It is conditioned on a text, a statement or a road that a closing states, or on the ruling that applied one. The raiser's closing at the limit's docketing states none, so the condition is not met there and the text says nothing false of it. At a close proposal ruled at the exit the raiser's closing may state text and a ruling for the raiser applies none (ruling 12): each line that says a ruling for the raiser applies the text its closing states is restated (W5, W6), and a line kept under this letter says what a party's act does to a standing statement, what the ruling that applied one wrote, or what a refusal says that is reached only where the answer applies text.
- (c) It names an act that concedes a docketing, or the mechanism that ends one with no ruling. No cause but grade movement keys those acts (`R/docketing.go:273-274`, `R/author.go:188`). At the limit's docketing the raiser's close lands in the epoch that holds blue out; every other sitting after the docketing admits closings alone and refuses the act by the sitting's rule (`R/actjudge.go:50-80`), as at any docketing standing at a final sitting today.
- (d) It is about, or keyed on, a proposal, grade movement, a petition or a position, and says nothing of any other docketing.
- (e) It says what a docketing is, who its pair are, which closings are owed, the docket's order or when the bench sits. Each holds at every cause but grade movement, and so at the new one.
- (f) It says how a run ends or is accounted for and names the PASS, the limit, a halt or UNVERIFIED, with no deadlock and no per-gap count; or the hit is a field or variable named `termination`.
- (g) It says what the bench reads.
- (h) It states one of the limit's own cells as the plan has it: the author's closing word, or a ruling for the side whose position is the gap as it stands, which a ruling for the raiser on a close proposal at the exit is too.
- (i) It is a refusal the design relies on as it stands (`requireSitsAfter`, whose refusal of an applied statement is reached in a docket sitting of the run's last two epochs alone once ruling 12 lands; the ruling tombstone).
- (j) The hit is a line of code that holds an identifier and makes no statement.
- (k) It is printed at a chair's sitting about a gap's route, and no chair sits after the exit's rulings (`R/inquirycheck.go:313`, `R/questionpart.go:439`).

**D1, `deadlock`: 53 lines.** 17 restated, 5 generated copies, 31 in another sense.
- Restate, 17: `README.md:115` (L12) and `:158` (W1); `F/README.md:7` (W1); `scripts/agentgen/src/lead-judge.md:89` (the plan's lead-judge entry); `C/bench/outcome.go:32`, `R/recordpb/record.proto:2887`, `:2888`, `:2890`, `R/migrate/eraentries.go:51`, `:53`, `F/tests/simulator/debate.test.mjs:320`, `:328`, `F/tests/simulator/harness.mjs:6`, and fuzz `fuzz_test.go:6851`, `:7156`, `:7234`, `:9032` (W8).
- Generated copy, 5: `F/agents/lead-judge.md:108`, `F/agents-claude/lead-judge.md:108`; `R/recordpb/record.pb.go:7733`, `:7734`, `:7736`.
- Other sense, 31. A lock, 11: `C/blue/edit.go:539`, `C/blue/planedit_splice_test.go:30`, `:36`, `C/blueedit_test.go:127`, `T/internal/fetchcache/httpfetcher_test.go:131`, `R/recordsql/concurrency_test.go:30`, `R/recordsql/store.go:467`, `:476`, `:499`, fuzz `fuzz_test.go:8071`, `plugins/gray-area/tools/internal/catalogue/open.go:303`. A lens's subject, "upgrade deadlocks", 3: `scripts/agentgen/src/red-lens-dark-side.md:14` and its two generated copies at `:16`. The retired run-level field and flag (`deadlocked`, `--ended deadlock`) and their history, 11: `C/bench/outcome.go:59`, `C/prosepair_test.go:25`, `C/prosesource_test.go:31`, `R/recordpb/keycensus_test.go:79`, `R/recordpb/record.pb.go:9005`, `R/recordpb/record.proto:2896`, `R/recordpb/testdata/payload-keys.txt:28`, fuzz `coverage_test.go:62`, `:64`, `delivery_test.go:90`, `fuzz_test.go:9752`. The gated pattern of the term `carry`, its document row and the phrase its test plants, 3: `T/internal/terms/terms.json:911`, `F/docs/vocabulary.md:537`, `T/integration/surface/vocabulary_prose_test.go:122`. Archived run prose, 1: `R/migrate/testdata/prose-rewrites.golden:760`. The ideas corpus, 2: `ideas/backlog.md:11`, `:16`.

**D2 to D5 over `TEXT`: 183 lines in 40 files.** 61 restated, 2 generated copies, 107 unchanged, 13 in another sense. By reason, the unchanged are (a) 10, (c) 12, (d) 22, (e) 24, (f) 36, (g) 1, (h) 2; no `TEXT` line stands on (b).
- `AGENTS.md`: unchanged `:51` (g).
- `README.md`: restate `:115`, `:158`; unchanged `:113` (d); `:159` (e); other sense `:7`.
- `docs/local-development.md`: unchanged `:299` (d); other sense `:133`.
- `F/README.md`: restate `:7`.
- `F/docs/citations-and-bibliography.md`: unchanged `:178` (a).
- `F/docs/record-flow.md`: unchanged `:57` (d).
- `F/docs/seat-command-triggers.md`: restate `:112`; unchanged `:67` (a); `:110`, `:111`, `:125` (d); `:46`, `:70`, `:90`, `:109` (e).
- `F/docs/seat-surface-naming.md`: other sense `:135`, `:405`.
- `F/docs/why-a-seat-stops.md`: other sense `:16`.
- `F/skills/adversarial-audit/SKILL.md`: generated copy `:44`.
- `F/skills/research-protocol/SKILL.md`: generated copy `:54`.
- `F/skills/research-protocol/references/run-directory.md`: restate `:71`, `:74`; unchanged `:80` (d); `:4`, `:79` (f).
- `F/skills/research-protocol/scripts/debate.js`: restate `:37`, `:53`, `:54`, `:883`, `:900`, `:908`, `:916`, `:920`, `:1132`, `:1158`; unchanged `:1127` (d); `:239`, `:346`, `:391`, `:411`, `:701` (e); `:3`, `:630`, `:813`, `:822`, `:959`, `:1103`, `:1109`, `:1112`, `:1113`, `:1117`, `:1125`, `:1139`, `:1141`, `:1156`, `:1186`, `:1191`, `:1197` (f); other sense `:44`.
- `F/skills/research-protocol/scripts/debate.py`: unchanged `:18`, `:19`, `:468`, `:568` (f).
- `F/skills/research/SKILL.md`: restate `:7`; unchanged `:3`, `:27`, `:53` (f).
- `C/seat/help/amend.md`: restate `:15`; unchanged `:13` (c).
- `C/seat/help/certify.md`: unchanged `:3` (f).
- `C/seat/help/cite.md`: restate `:13`.
- `C/seat/help/close.md`: restate `:15`, `:21`; unchanged `:19` (a); `:13` (c).
- `C/seat/help/closing-blue.md`: restate `:9`, `:11`; unchanged `:7`, `:13` (e).
- `C/seat/help/closing-red.md`: restate `:3`, `:9`, `:11`, `:13`, `:17`, `:19`; unchanged `:7`, `:21` (e); `:15` (h).
- `C/seat/help/compute.md`: restate `:17`.
- `C/seat/help/dispatch.md`: restate `:15`, `:17`, `:19`, `:21`, `:25`; unchanged `:27` (d); `:23` (e).
- `C/seat/help/edit.md`: restate `:58`; unchanged `:13`, `:14` (c).
- `C/seat/help/mint.md`: restate `:23`; unchanged `:15` (a); `:11` (e).
- `C/seat/help/outcome.md`: unchanged `:3` (f).
- `C/seat/help/position.md`: unchanged `:3`, `:7` (d).
- `C/seat/help/regrade.md`: restate `:17`; unchanged `:13` (c).
- `C/seat/help/reproduce.md`: restate `:31`; unchanged `:29` (a).
- `C/seat/help/retire.md`: restate `:23`; unchanged `:15` (c).
- `C/seat/help/verify.md`: restate `:28`; other sense `:37`.
- `R/recordpb/record.proto`: restate `:265`, `:322`, `:528`, `:1132`, `:2110`, `:2112`, `:2241`, `:2251`, `:2436`, `:2721`, `:2744`, `:2748`, `:2887`; unchanged `:2182`, `:2186` (a); `:1176`, `:1214`, `:1909` (c); `:278`, `:297`, `:382`, `:658`, `:660`, `:667`, `:2314` (d); `:2093`, `:2100`, `:2238`, `:2740`, `:2753` (e); `:354`, `:2866`, `:2873`, `:2878` (f); other sense `:89`, `:546`, `:576`, `:582`, `:1505`.
- `T/internal/terms/terms.json`: restate `:958`; unchanged `:883`, `:1143` (a); `:686` (c); `:941`, `:970` (d); `:323`, `:640` (f).
- `scripts/agentgen/src/fragments/blue-researcher-body.md`: restate `:22`; other sense `:43`.
- `scripts/agentgen/src/fragments/lens-audit-and-mint.md`: unchanged `:6` (a).
- `scripts/agentgen/src/fragments/lens-duties.md`: restate `:9`; unchanged `:5` (e).
- `scripts/agentgen/src/lead-judge.md`: restate `:44`, `:83`, `:131`; unchanged `:42` (c); `:87` (d); `:45` (e); `:81`, `:123` (f); `:114` (h).
- `scripts/agentgen/src/red-chair.md`: unchanged `:18` (c); `:15` (d).
- `scripts/agentgen/src/skills/adversarial-audit/SKILL.md`: restate `:24`.
- `scripts/agentgen/src/skills/research-protocol/SKILL.md`: unchanged `:52` (e).

The two generated copies are `agentgen`'s: `F/skills/adversarial-audit/SKILL.md:44` of the restated `scripts/agentgen/src/skills/adversarial-audit/SKILL.md:24`, and `F/skills/research-protocol/SKILL.md:54` of the unchanged `scripts/agentgen/src/skills/research-protocol/SKILL.md:52`.

**Where each restated `TEXT` line is restated.** 27 of the 61 hold a word the plan deletes (`impasse`, `k-max`, "its limits", `stalled`) and are in headings 2 and 4 by that word's search; their rows in the plan are the entries for their files, and L5 to L7, L11 and W5 and W6 name the ones a row of §III.3 holds. The other 34 hold no such word, and a search for the deleted words does not find them:
- L4 `debate.js:1158`; L5 `scripts/agentgen/src/lead-judge.md:131`; L7 `C/seat/help/dispatch.md:17`, `:25`; L10 `debate.js:1132`; L11 `run-directory.md:71`; L12 `README.md:115`.
- W1 `README.md:158`, `debate.js:37`. W2 `scripts/agentgen/src/skills/adversarial-audit/SKILL.md:24`, `debate.js:908`. W3 `debate.js:883`. W4 `debate.js:900`.
- W5 `R/recordpb/record.proto:265`, `:1132`; `C/seat/help/closing-red.md:3`, `:13`, `:17`, `:19`; `C/seat/help/cite.md:13`, `compute.md:17`, `edit.md:58`, `retire.md:23`.
- W6 `R/recordpb/record.proto:2110`, `:2112`, `:2241`, `:2251`.
- W7 `C/seat/help/amend.md:15`, `close.md:15`, `regrade.md:17`. W8 `R/recordpb/record.proto:2887`.
- The engine's `maxRounds` refusal, `debate.js:53`, `:54` (the plan's §III.3, "The engine"); the `Docketing` comment, `R/recordpb/record.proto:2721` (the plan's §III.2, the proto entry).

**D2 to D5 over `GO`: 513 lines in 105 files.** 111 restated, of which 44 hold a word the plan deletes; 351 unchanged; 51 in another sense. By reason, the unchanged are (a) 6, (b) 59, (c) 61, (d) 61, (e) 77, (f) 60, (h) 12, (i) 5, (j) 8, (k) 2. Paths as the prefixes above give them.
- `C/bench/command.go`: restate `:3`.
- `C/bench/outcome.go`: restate `:31`; unchanged `:106`, `:129`, `:130`, `:141` (f).
- `C/blue/cite.go`: other sense `:201`.
- `C/blue/closing.go`: restate, a deleted word on the line, `:14`, `:23`.
- `C/blue/edit.go`: unchanged `:60` (c).
- `C/blue/freeze.go`: unchanged `:90`, `:98` (b).
- `C/blue/retire.go`: unchanged `:47`, `:78` (b).
- `C/chair/dispatch.go`: restate `:25`; unchanged `:71`, `:75` (f).
- `C/dashboard.go`: unchanged `:32`, `:37`, `:87`, `:135` (f).
- `C/dashboard_serve.go`: unchanged `:35`, `:76`, `:84`, `:117`, `:218` (f).
- `C/lens/amend.go`: unchanged `:76` (b).
- `C/lens/close.go`: unchanged `:104`, `:132` (d).
- `C/lens/closing.go`: restate `:32`, `:33`, `:36`, `:41`, `:44`, `:51`, `:52`, `:53`; restate, a deleted word on the line, `:23`, `:49`.
- `C/lens/command.go`: restate `:7`.
- `C/lens/verify.go`: other sense `:266`.
- `C/motion/command.go`: restate, a deleted word on the line, `:171`; unchanged `:69` (d); `:3` (e); other sense `:66`, `:73`, `:116`, `:156`.
- `C/motion/docketrule.go`: restate `:17`, `:18`, `:20`, `:37`, `:41`, `:43`, `:52`, `:176`; restate, a deleted word on the line, `:29`, `:30`; unchanged `:201`, `:243`, `:250`, `:254` (b).
- `C/motion/propose.go`: unchanged `:20`, `:26`, `:99` (d).
- `C/motion/verbs.go`: unchanged `:53` (f); other sense `:221`.
- `C/refusallog.go`: unchanged `:42` (f).
- `C/root.go`: unchanged `:7` (e).
- `C/seat/acceptgap.go`: unchanged `:12`, `:17`, `:35` (b).
- `C/seat/closure.go`: restate, a deleted word on the line, `:41`.
- `C/seat/regrade.go`: unchanged `:94` (d); other sense `:19`.
- `C/seat/verbs.go`: restate `:215`, `:347`; restate, a deleted word on the line, `:348`; unchanged `:304`, `:313`, `:356`, `:714` (b); `:177`, `:291`, `:353`, `:1208` (e); `:303` (f); other sense `:204`, `:205`, `:289`.
- `R/actjudge.go`: unchanged `:141`, `:149` (b).
- `R/answerssubject.go`: unchanged `:364` (b).
- `R/archivedocket.go`: restate `:9`; restate, a deleted word on the line, `:17`.
- `R/author.go`: unchanged `:14`, `:116`, `:137` (b); `:132`, `:134`, `:148`, `:183` (c); `:190` (d).
- `R/available.go`: restate `:86`, `:312`, `:327`, `:329`, `:333`; restate, a deleted word on the line, `:278`, `:339`, `:341`, `:347`; unchanged `:335`, `:345` (d); `:222` (e).
- `R/benchanswer.go`: restate `:15`, `:16`, `:20`, `:21`, `:299`; restate, a deleted word on the line, `:41`; unchanged `:23`, `:314`, `:336`, `:369`, `:392`, `:405` (b); `:25`, `:29`, `:130` (e); `:300`, `:348`, `:564`, `:567` (h); other sense `:245`, `:395`.
- `R/benchgrade.go`: unchanged `:226`, `:246`, `:261`, `:275`, `:377` (b).
- `R/benchsitting.go`: unchanged `:81` (d); `:56`, `:58`, `:73` (e).
- `R/changesjson.go`: unchanged `:97` (b).
- `R/closingowed.go`: restate `:15`; restate, a deleted word on the line, `:16`; unchanged `:36`, `:39`, `:90`, `:188`, `:314` (c); `:11`, `:257` (e).
- `R/demand.go`: restate, a deleted word on the line, `:141`.
- `R/dispatch.go`: restate `:594`, `:879`, `:948`; restate, a deleted word on the line, `:74`, `:555`, `:595`, `:596`, `:601`, `:603`, `:604`, `:997`, `:1256`; unchanged `:556` (c); `:180`, `:183`, `:504`, `:505`, `:523`, `:591`, `:605`, `:608` (d); `:21`, `:79`, `:91`, `:92`, `:198`, `:211`, `:430`, `:434`, `:452`, `:538`, `:557`, `:806`, `:826`, `:993` (e); `:72`, `:115`, `:121`, `:229`, `:644`, `:654`, `:951`, `:954`, `:962`, `:984`, `:986` (f); other sense `:1438`, `:1519`.
- `R/dispatchnext.go`: restate `:119`; unchanged `:148` (e).
- `R/docketing.go`: restate `:474`, `:557`, `:693`, `:806`; restate, a deleted word on the line, `:16`, `:582`, `:663`; unchanged `:170`, `:677`, `:701`, `:746`, `:801` (b); `:47`, `:57`, `:124`, `:133`, `:141`, `:143`, `:175`, `:180`, `:184`, `:187`, `:194`, `:200`, `:211`, `:215`, `:219`, `:229`, `:269`, `:313` (c); `:101`, `:102`, `:544`, `:584` (d); `:25`, `:79`, `:448`, `:465`, `:469` (e); `:108`, `:553`, `:649` (h); other sense `:562`.
- `R/enumof.go`: other sense `:58`, `:59`, `:72`.
- `R/enums.go`: restate, a deleted word on the line, `:257`, `:261`; unchanged `:51` (a); other sense `:291`, `:314`.
- `R/estoppel.go`: unchanged `:167` (b); other sense `:39`, `:92`.
- `R/evidenceview.go`: unchanged `:367` (b).
- `R/freeze.go`: restate `:11`; unchanged `:21` (b).
- `R/gapacts.go`: restate `:225`.
- `R/gaplock.go`: restate `:11`, `:12`, `:38`.
- `R/grademovement.go`: unchanged `:14`, `:35`, `:36`, `:42`, `:43`, `:173`, `:250`, `:255` (d).
- `R/inquirycheck.go`: unchanged `:138` (h); `:313` (k).
- `R/lensturn.go`: restate, a deleted word on the line, `:91`.
- `R/migration/manifest.go`: unchanged `:141`, `:287` (e).
- `R/motion.go`: restate `:40`, `:41`; unchanged `:223`, `:388`, `:389` (d); `:529`, `:546` (e); `:393` (j).
- `R/onegapperclass.go`: unchanged `:295` (i).
- `R/outcomeclosed.go`: other sense `:21`.
- `R/params.go`: unchanged `:63` (f).
- `R/passblockers.go`: restate `:548`, `:564`, `:1111`; unchanged `:536`, `:543`, `:549` (c); `:510`, `:517`, `:518`, `:519`, `:586`, `:1075` (d); `:80`, `:525`, `:532`, `:534`, `:555`, `:557`, `:1109` (e).
- `R/planguard/driver.go`: other sense `:28`.
- `R/planguard/suite.go`: other sense `:46`.
- `R/positionheard.go`: restate `:36`; restate, a deleted word on the line, `:71`; unchanged `:16` (f); other sense `:63`, `:235`.
- `R/positionowed.go`: unchanged `:12` (d); `:10`, `:39` (e).
- `R/proposal.go`: unchanged `:329`, `:332`, `:348` (c); `:20`, `:113`, `:327`, `:328`, `:352`, `:358` (d); `:243`, `:247` (e); `:292` (i).
- `R/questionpart.go`: unchanged `:439` (k).
- `R/record.go`: restate `:1794`; restate, a deleted word on the line, `:1810`; unchanged `:1919` (b); `:1822`, `:1828`, `:1830`, `:1834`, `:1939` (c); `:307` (d); `:463`, `:1833`, `:1876`, `:1910`, `:1911` (e); `:1761`, `:1877` (h); other sense `:774`, `:836`, `:1698`.
- `R/recordpb/descriptions.go`: unchanged `:45` (e); other sense `:172`.
- `R/recordsql/gapstate.go`: unchanged `:144`, `:202`, `:205`, `:219`, `:220` (b); `:92`, `:113`, `:114`, `:122`, `:148`, `:156`, `:275`, `:342`, `:347`, `:372`, `:378` (c); `:100` (e); `:98`, `:118`, `:128`, `:157`, `:376`, `:385` (j).
- `R/recordsql/schema.go`: unchanged `:243` (c); other sense `:39`.
- `R/recordsql/views.go`: restate `:388`; restate, a deleted word on the line, `:390`; unchanged `:39`, `:384`, `:501`, `:835` (a).
- `R/recordtest/recordtest.go`: other sense `:277`.
- `R/remand.go`: restate `:32`, `:35`, `:37`, `:175`, `:208`, `:318`; restate, a deleted word on the line, `:34`, `:214`, `:281`, `:283`, `:315`; unchanged `:278`, `:291`, `:306` (d); `:289`, `:310` (e).
- `R/retirement.go`: restate `:343`.
- `R/roles.go`: other sense `:16`.
- `R/sitsafter.go`: unchanged `:13`, `:19` (b); `:91`, `:92` (h); `:111`, `:124`, `:127` (i).
- `R/sitting.go`: unchanged `:457`, `:483`, `:561`, `:573` (e); other sense `:282`.
- `R/statement.go`: unchanged `:33` (d); `:51` (j).
- `R/supersede.go`: unchanged `:87` (c).
- `R/verdict.go`: unchanged `:139`, `:152`, `:167` (f).
- `R/viewjson.go`: unchanged `:903` (a); `:1052`, `:1441`, `:1449` (b); `:1361` (c); `:1791` (f).
- `R/windowindex.go`: unchanged `:83`, `:193` (b).
- `T/devcmd/enginegen/vocabulary.go`: unchanged `:48`, `:114`, `:118`, `:123` (f).
- `T/internal/anchor/anchor.go`: unchanged `:77` (d); `:79` (e).
- `T/internal/anchortext/anchortext.go`: other sense `:380`.
- `T/internal/capture/capture.go`: unchanged `:158`, `:682`, `:687`, `:742` (f).
- `T/internal/capture/dispatchparity.go`: unchanged `:20` (f).
- `T/internal/dashboard/model.go`: unchanged `:478` (c); `:523` (f); other sense `:286`.
- `T/internal/dashboard/render.go`: unchanged `:458`, `:498` (e); `:270` (f); other sense `:373`.
- `T/internal/debatejs/debatejs.go`: unchanged `:242`, `:355`, `:396`, `:513` (f).
- `T/internal/fetchcache/backends.go`: other sense `:18`.
- `T/internal/fetchcache/fetchcache.go`: other sense `:581`.
- `T/internal/fetchcache/robots.go`: other sense `:64`.
- `T/internal/fetchcache/spanboundary.go`: other sense `:427`.
- `T/internal/flags/names.go`: unchanged `:496` (c); other sense `:167`, `:168`.
- `T/internal/flags/shapes.go`: unchanged `:249` (e).
- `T/internal/graph/graph.go`: unchanged `:87`, `:89` (c); `:70`, `:73` (e).
- `T/internal/report/assemble.go`: restate `:838`; unchanged `:607`, `:618`, `:625`, `:653`, `:654`, `:706`, `:1274` (f); other sense `:582`.
- `T/internal/report/docs.go`: unchanged `:192` (e).
- `T/internal/report/edits.go`: unchanged `:12` (b).
- `T/internal/report/layout.go`: restate, a deleted word on the line, `:198`; unchanged `:241` (b).
- `T/internal/report/motions.go`: unchanged `:74` (c); `:24`, `:35`, `:43`, `:59`, `:61` (e).
- `T/internal/report/site.go`: unchanged `:218` (f).
- `T/internal/scorecard/scorecard.go`: unchanged `:328` (c); other sense `:144`.
- `T/internal/seatprobe/boards.go`: restate `:374`, `:682`, `:724`, `:844`; restate, a deleted word on the line, `:504`, `:779`, `:842`; unchanged `:256`, `:386`, `:396`, `:717`, `:928` (d); `:869`, `:880` (e); other sense `:547`, `:696`, `:1010`.
- `T/internal/seatprobe/build.go`: unchanged `:204`, `:304`, `:342` (d).
- `T/internal/seatprobe/production.go`: unchanged `:41`, `:51` (f).
- `T/internal/seatprobe/seatprobe.go`: other sense `:61`.
- `T/internal/verify/verify.go`: unchanged `:325` (c).
- `T/internal/view/changes.go`: unchanged `:33`, `:182` (b).

**Where each restated `GO` line is restated.** The 44 that hold a deleted word are in headings 1, 2 and 4 by that word's search and are restated with the code there. The other 67:
- W2 `T/internal/seatprobe/boards.go:374`. W4 `C/bench/command.go:3`, `C/lens/command.go:7`, `R/record.go:1794`, `T/internal/report/assemble.go:838`, `T/internal/seatprobe/boards.go:682`.
- W5 `C/lens/closing.go:32`, `:33`, `:36`, `:41`, `:44`, `:51`, `:52`, `:53`; `C/seat/verbs.go:215`; `R/docketing.go:693`, `:806`.
- W6 `C/motion/docketrule.go:17`, `:18`, `:20`, `:37`, `:41`, `:43`, `:52`, `:176`; `R/benchanswer.go:15`, `:16`, `:20`, `:21`, `:299`; `R/docketing.go:557`; `R/freeze.go:11`; `R/motion.go:40`, `:41`; `R/passblockers.go:548`, `:564`, `:1111`.
- W7 `R/gaplock.go:11`, `:12`, `:38`. W8 `C/bench/outcome.go:31`. L3 `T/internal/seatprobe/boards.go:724`.
- The plan's §III.3, what a seat's work list and refusals say: `C/chair/dispatch.go:25`; `C/seat/verbs.go:347`; `R/available.go:86`, `:312`, `:327`, `:329`, `:333`; `R/gapacts.go:225`; `T/internal/seatprobe/boards.go:844`.
- The plan's §III.2: `R/dispatch.go:594` (a `why` line), `:948` (`remandWaitsOnHeldBlue`); `R/dispatchnext.go:119`; `R/remand.go:32`, `:35`, `:37`, `:175`, `:208`, `:318`; `R/retirement.go:343`.
- Heading 10's comments, restated with their code: `R/dispatch.go:879`, `R/positionheard.go:36`.
- A line of a comment whose deleted word is on the next line or the one before, restated with it: `R/archivedocket.go:9`, `R/closingowed.go:15`, `R/docketing.go:474`, `R/recordsql/views.go:388`.

**Neighbours found by reading, on no hit line.** `T/internal/seatprobe/production.go:43-46`, the comment that says gaps red returns again fill the contested docket (W2). `C/motion/docketrule.go:38-40`, `:42` and `:44` are lines of the one manual string `:37`, `:41` and `:43` are hits of (W6). `C/lens/closing.go:50`, the flag help that says a for-raiser ruling replaces the span, stands between the hits `:49` and `:51`, and `R/recordpb/record.proto:1133-1134` close the comment `:1132` opens (W5). `R/available.go:97-101`, the comment that says an open gap with a ruled docketing is exactly a remand, is the paragraph `:86` opens (the plan's §III.3, the remand item).

**Limits of this heading.** The class is bounded by the five patterns: a text that says one of the three things in none of their words is not found, and the neighbours above are the ones reading found. The `GO` partition was read by file, each hit with the lines around it, and gives a reason letter per line and no sentence per line. Tests, goldens and generated copies are outside D2 to D5 and follow their sources. Nothing is run: each reason rests on the code as read, and the plan's §V 9 re-runs the searches and matches every hit on the final head against these lists.

---
## Behaviour changes the plan must decide
Items 1, 2 and 7 are ruled (2026-12-31), and items 4, 5 and 8 with the rest of item 1 (2027-01-01); `impasse-removal.md` §III.0, and heading 9 here.
1. **Reaching the bench.** A material gap gets there only by an author's proposal or by grade movement. Otherwise it stays in `routeDebate` until the sitting limit. A gap blue ignores still advances its exchange count each epoch, so the no-progress valve should not fire on it. *Ruled: an open material gap is docketed (cause `epoch_limit`) by the first plan after which no exchange can be had on it: the final sitting's, and, for a gap that waits on blue's act, the plan of the epoch that holds blue out. A gap a docketing or a proposal already holds is not docketed a second time.*
2. **Second remands** lose their only bound (finding 2). `remand_stage: spent` becomes unreachable. *Ruled: every remand counts, so the bound and `spent` stay.*
3. **A remanded material gap** would never take `routeRemandOwed`, which needs `Impasse` or a gap that is not material. It would carry no `remand_owed` and no blocking item for blue. Today that is true only of remands ruled below impasse. Consider keying the route on `latestRemandOwed` for every gap.
4. **Grade movement could wait indefinitely on the lens.** `auditSpent` is what stops the lens-first deferral from repeating. *Ruled: the gap waits for one audit by its lens after the regrade that moved it, then is docketed (plan ruling 15).*
5. **The author's closing word** (`--as`) and the raiser's text road at impasse lose their use. Text answers remain only for close proposals. *Ruled: the author's word is keyed on the new cause; the raiser states no text there, and a ruling for the raiser writes nothing and leaves the gap open.*
6. **Fuzz run length** needs a new bound, probably `maxEpochs`.
7. **What `--smoke` means** once `--k-max 2` is gone, including the "must still reach an impasse" rationale. *Ruled: a low sitting limit.*
8. **A close proposal ruled at the exit** admits one answer, for its author, but for a raiser's text the report already carries, so the author closes a gap by proposing its close in the last epoch it acts in. *Ruled: in the terminal and the assembly sittings a ruling for the raiser lands, applies nothing and leaves the gap open (plan ruling 12).*

Items 1, 3 and 4 come from reading the routing code, not from running it; heading 12 names the check that holds each (C14, C15), and item 6 is Phase 0's.

---
## Surprises: same words, another sense; do not sweep
- **`K`/`k`:** `sweepPart.K`/`Of` in the fuzz (`sweeptally_test.go:48-108`, `bridgedrive_test.go:26`, `fuzz_test.go:3536`, `:10103-10231`, `sweeptally_merge_test.go`); the `k` CTE in `R/recordsql/gapstate.go:388`, `:492`; `"key":"k"` fixtures; loop variables; `K-` computation ids and `[^K<n>]` notes
- **`kMax…`:** C++ constants `kMaxIds`, `kMaxPayload`, `kMaxFields` (`F/native/**`); `kMaxInputHeight`, `kMaxGutterWidthAbsolute` (`plans/ocr-*`); vocab.txt and `*.traineddata`
- **"exchange":** the product name in every import path; the nativehelper IPC `exchange()`; "The exchange is TOOL-MEDIATED" (research-protocol skill); `blue-researcher-body.md:18`, `:42`; the propose→rule exchange (`R/motion.go`, `motionview.go`, `T/internal/report/motions.go:11`); `RULING_BINDS_BOTH`; `record.proto:532`, `:2272`; `estoppel.go:167`; `onegapperclass.go:295`; `proposal.go:292`; `seat-command-triggers.md:121`; `why-a-seat-stops.md:146`
- **"stalled"/"stall":** a stalled run (`universe-board.py:89`); a stalled plan (`debate.js:1084`); `stallAfter` and the ticker in `fuzz_test.go:7996-8141`; the `stall` move in `termination_test.go:36-156` (UNVERIFIED); seat-timing stalls (`R/seattiming.go:9`, `C/timing.go:16-28`, `views.go:204-206`); gray-area ledger. The pattern also matches "installed" and `ClassTally`, so use `\bstalled`.
- **`Unresolved`** on BlueSitting, PositionUnresolved, RunUnresolved and citations is not `GapExchanges.Unresolved`.
- **`lensAudit()`** at `T/internal/seatprobe/boards.go:518` is a board, not the exchange field.
- **Already stale:** "mints per lens" in `lead-judge.md:93` and `F/docs/propagation-and-anchoring.md:118`; `partbresidue_test.go`'s comment "15 of the 31", where the table has 34 rows.

---
## Searches to re-run
These are the census's reading searches: each is re-run at build and its hits read for a site the headings above omit. Most return hits that stay (`exchange`, `DOCKETING_CAUSE`, `routeOf`, `Params`, "run's terms", `remand_stage`, "one remand", `--smoke|max-epochs`, and `\bK\b` with `kMax`, which the native `kMaxIds` and the fuzz's `sweepPart.K` share). The searches that return nothing once the plan lands are listed apart, below.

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
From `plugins/frank-exchange-of-views/tools`, for heading 9's readers of a close proposal ruled at the exit (X1, X2):
```
git grep -nE 'TextSide|positionsAt\(|\bPositionsOf\(|AnswerWord\(|movesGap\(|requireSitsAfter\(|benchOccasionNow\(' -- ':!*_test.go' ':!*.golden'
git grep -nE 'no lens sits after this ruling|sides with a party by what it stated|bench_no_lens_after_refused|statement_applied_no_lens_after|side_stated_nothing|unstated_side_refused' -- .
```
From `plugins/frank-exchange-of-views/tools`, for heading 9's ruling renderers:
```
git grep -nE 'DocketingsOf\(|RulingWord\(|DocketRulingGap\(|\.BenchClosure\b|docketWordSQL' -- ':!*_test.go' ':!*.golden'
```
Archives, per tarball, to stdout: `tar xzOf <tarball> <dir>/inputs/run-config.json | grep -E '"(k|kMax|maxEpochs|eventSchema|mintBudget)"'`

From the repo root, for heading 10 (S1 to S4 are written out there); S1 returns the nine lines heading 10 lists as not about the limit, and S2 and S3 are read against its tables:
```
git grep -nE 'judged failure|travels OUT|nobody left to dispatch|dispatches nobody' -- . ':!plans' ':!run-archive'
git grep -niE 'outstanding gap|outstanding_gaps|gaps_outstanding|compromise rationale|with their dispositions' -- . ':!plans' ':!run-archive' ':!research'
```
The second is search J: once the plan lands it returns the engine's nine lines and the three lines of the duty, none of which has the judge list gaps.
For heading 11, the tables' diff against main, from `plugins/frank-exchange-of-views/tools/releasegate/fuzz`:
```
git diff main -- proposalgates_test.go partygates_test.go partydrive_test.go forcedseeds_test.go
```
For heading 12, over the two plan files:
```
git grep -nE 'pinned in §V|§V names|§V [0-9]+|read, not run|not run|not compiled|not verified|Inferred|Apparent|not read|not from running' -- plans/impasse-removal.md plans/impasse-removal-census.md
```

For heading 13 (B1, B3 and B5 from `plugins/frank-exchange-of-views/tools`; B2, B4a and B4b from the repo root). A golden or fixture B2 finds at build, other than the test of the plan's §V 2o, is a rendered board the heading omits.
```
git grep -nE 'boardSection\('
git grep -lE 'FileDocket\b|docket\.md|boardSection\(|gapBlock(Of)?\(' -- '*_test.go'
git grep -nE 'DocketingsOf\(|MotionsOf\(|Work\.GapIDs|DocketRulingGap\(' -- internal/report ':!*_test.go'
git grep -lE 'Open gaps \(|Closure index \(' -- . ':!plans' ':!run-archive' ':!research'
git grep -nE "the gaps on the record and the chair's spot-checks|the board red and the bench wrote" -- . ':!plans' ':!run-archive' ':!research'
git grep -nE 'docket\.md|FileDocket\b' -- . ':!plans' ':!run-archive' ':!research' ':!*_test.go' ':!*.golden' ':!plugins/frank-exchange-of-views/agents' ':!plugins/frank-exchange-of-views/agents-claude'
```

For heading 14, from the repo root: D1 to D5 over the scopes written out there. Every hit is matched against heading 14's lists, and a hit in no list is a text the heading omits (the plan's §V 9). Once the plan lands, no line D1 returns says a run ends on a deadlock or that one is detected per gap: each of the 17 restated lines either drops the word or keeps it as the name of the retired field and flag or in a test's own assertion that the word is absent.

**Searches that return nothing once the plan lands**, each from the repo root with `-- . ':!plans' ':!run-archive' ':!plugins/frank-exchange-of-views/tools/internal/record/migrate'` (counts are today's):
```
git grep -niE 'impasse'                                   # 221 files
git grep -nE -e '--k-max|--k\b'                           # 19 lines
git grep -nwE 'KMax|kMax'                                 # 71 lines in 25 files
git grep -nE 'k-max|k_max|kmax'                           # 84 lines
git grep -nE 'below its limits|at its limits'             # 59 lines
git grep -nE 'exchange\(s\) \([0-9N]+ stalled'            # 29 lines
git grep -nE 'EarlyDockets|DocketOrderAudit|EarlyDocket\b' # 24 lines
git grep -nE 'DOCKETING_CAUSE_IMPASSE|routeRedocket|impasseOf|countedRemands|lensGoesFirst|impasseBasis'  # 219 lines
```
`git grep -n 'docket-order'` under the same paths returns nine lines today and one once capture's audit goes: the fuzz oracle's label (`T/releasegate/fuzz/lensturn_test.go:603`). Of the other eight, three are the audit (`T/internal/capture/lensturn.go:39`, `:42`, `:48`), two its test's (`T/internal/capture/lensturn_test.go:87`, `:90`), one the comment on `EarlyDockets` (`R/lensturn.go:88`), and two are in `R/m38replay_test.go`: `:99` goes with that test's read of `EarlyDockets` (`:91-99`), and the clause of its comment at `:26` that names the audit goes with it. `R/m37replay_test.go:125` and `R/sittingdeliveryrender_test.go:332` read `EarlyDockets` too and lose the read; the search above finds each.

**Limits of this census**
- Line numbers come from grep and reading, not a compiler. Deleting the two `Params` fields and building will confirm heading 1.
- `R/dispatchnext.go`, `R/closingowed.go` and `R/grademovement.go` were read only in part.
- Some test names above are abbreviated with "…"; the line numbers locate them.
- Heading 10's class is bounded by reading: a text counts when it tells a seat or a reader what the run means. S4 is the widest search behind it, and a text that says so in none of S4's words is not found by it.
- Heading 11 reads the gate tables and the drives' helpers, and runs nothing; its own limits are stated there.
- Heading 14's class is bounded by its five patterns and by reading; its own limits are stated there.
