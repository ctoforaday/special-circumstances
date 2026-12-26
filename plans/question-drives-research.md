# The question drives the research

**Status:** proposal, 2026-12-26, written against `ce78d377b` (event schema 89). The three decisions in §III.10 were picked by gblock on 2026-12-26. No decision is open.

**The model, confirmed by gblock 2026-12-26** (typed: "Yes, that's the model"):

1. The human's question is split into its parts first.
2. Every hypothesis belongs to a part, so the parts drive the research.
3. Red audits what became of each hypothesis, and whether the hypotheses under a part really cover it.
4. Everything lands in one of three places: covered here (the hypothesis held or was refuted), future research, or alternatives considered.
5. A part found later can still be added, marked late, with the reason.

What gblock typed on 2026-12-25: "The intention is for those questions to be accurately represented and audited - so that everything ends up in one of those three buckets; future research, alternative considered, or the set of subjects this document covers. We start with these areas of research and it drives out research; in theory these are the hypotheses. So they should matter. And they shouldn't be entirely post facto and should be tightly coupled with the question the human asked to be researched..."

Words used here: a **part** is one piece of the human's question (`S-` id, `question split`). A **hypothesis** is an inquiry (`Q-` id): a question to look into, with a guess at its answer. A hypothesis's **fate** is what became of it.

Paths: `F/` = `plugins/frank-exchange-of-views/`, `T/` = `F/tools/internal/`, `R/` = `T/record/`.

## I. Summary & Goals

**The problem.** The record holds two lists that never meet. Parts say what was asked; hypotheses say what was researched. Nothing links them, so nobody can ask "which hypotheses answer part 2?" Blue then writes a separate verdict on each part by hand (`question cover`), and red argues about that verdict.

What the archives show. Only four runs have parts at all, so this is a small sample:

| Run | Parts written after hypotheses? | Parts added late | Hand-written verdicts (answering a gap) | Gaps about parts |
|---|---|---|---|---|
| 12-09 great wall | yes (first hypothesis at event 4, first part at 9) | 6 of 11 | 43 (31) | 14 |
| 12-15 doctree | yes (4, 9) | 0 of 10 | 11 (none recorded) | 1 |
| 12-17 great wall | yes (4, 8) | 0 of 3 | 21 (17) | 10 |
| 12-25 p247 auditing | yes (4, 9) | 3 of 8 | 42 (34) | 15 |

- None of those 40 gaps was about the split as a whole. The route exists and no lens has used it.
The p247 record is `~/.claude/scratch/universe-p247/src/research/2026-12-25_auditing-constitutions-gaps/records/record.db`. It is not in `run-archive/`. Archive it before building, since the figures below rest on it.

- In p247, `report.md` says "its sources could not be obtained" three times, twice for the same limit.

**The change.** A hypothesis names its part. The tool works out how far each part is answered from the fates under it. `question cover` and everything that supports it goes.

**Success criteria**

1. On a new run, no hypothesis exists without a part, and every part's event comes before every hypothesis under it. The write path refuses anything else.
2. `question cover`, its enum and its three columns are gone from the tree (the §III.9 search returns no live hit).
3. Each unanswered piece is explained once in `report.md`.
4. "Answered in part" is printed without any seat recording it.
5. The three archives above migrate with zero refusals and no invented link.
6. A smoke run on a multi-part question ends with at least one part "answered in part", its missing piece under Future research directions, and zero hand-written verdicts (p247: 42).

**Value case.** The naive version adds a part id to hypotheses and keeps `question cover`. It leaves two accounts of one fact, one by hand, and the arguments about whether they agree. This plan removes one verb, one enum, three columns and one duty from two seats. It adds one column (`part_id` on a hypothesis), one blocker kind and one use of an existing check. The cost is a wide edit: about 250 files name one of the two concepts (§III.9), most of them tests and generated text.

## II. Technical Context

- Go 1.27, SQLite (modernc), protobuf-generated tables. Views are in `R/recordsql/views.go`. The engine is `F/skills/research-protocol/scripts/debate.js`, with `debate.py` for Antigravity.
- Event schema: main is 89. Each PR that changes a table or a view takes the next free number when it is built.
- Rules that bind the design: hooks and the engine do the tool work, and a seat reads its input and answers; derived facts live in views, with no stored copy; the tool never invents what a seat states; `feov-migrate` is the only upgrader and what it drops is stated; report text speaks only of the subject; a field needs a place in the report or a use between seats.
- **Lands first: `feov/deliver-standing`**, which hands lenses and blue-respond their work at dispatch. Overlap: the lens and blue-respond prompts in `debate.js` (`lensPrompt` 882-895, `bluePrompt` 902-905), `T/sittingwrite/worklist.go` 56-98, `delivery.go`, `next.go` and `T/hookcmd`. That branch had no commits past `ce78d377b` when this was written, so the overlap comes from its brief, not its diff. Re-read it before building. If it gives blue-respond its own agent configuration, `blue-researcher` seats only the frontier, and the hook can then name the frontier at dispatch.
- It covers rows 1 and 2 of `lookup-sort/REPORT.md` only. Row 4, handing the logic lens the part and its hypotheses, belongs to this plan.

## III. Proposed Changes

### 1. The link

`[MODIFY]` `Inquiry` gains `part_id`. `inquiry propose` takes `--part S-…`.

- **Exactly one part, required on a proposal, refused on a fate.** A deferred hypothesis under two parts would print one limit twice. A question that serves two parts is two hypotheses.
- **Parts and hypotheses stay two kinds of record.** A part is what the human asked, and nobody confirms or refutes it. A hypothesis is a guess with an outcome. Merging them would need a second set of fates for parts.
- **A lane's hypothesis** follows the same rule: it names one of the parts the lane was handed.
- **Filed under the wrong part:** decline it with that reason and propose it again. There is no re-file act.
- **Where the refusal lives.** "A proposal names a part" goes in `judgeAct` (`R/actjudge.go`), which only live writes run. "The part it names exists" goes in `validate`, which every writer runs. If the first went in `validate`, migrate would drop every archived hypothesis and everything hanging from it.

### 2. What a fate means

No new fate and no new field. The meanings get sharper, because the tool now reads them.

| Fate | Means | Part of the question answered? | Section |
|---|---|---|---|
| confirmed, refuted | it ran and gave an answer | yes | Research areas |
| proposed, underway | not finished | not yet | Research areas |
| deferred | the question needs it; not tried to an answer | no | Future research directions |
| abandoned | the question needs it; tried, and no answer came | no | Future research directions `[MODIFY]`, today Alternatives considered |
| declined | weighed and set aside; **the question does not need it** | does not count | Alternatives considered |

"Its sources could not be obtained" survives as blue's own reason on an abandoned or deferred hypothesis: which source, what was tried. It prints once, on that row. The stock sentence at the top of the report goes.

The `out_of_scope` gap is answered by declining, not by deferring.

Why `declined` has to carry "not needed": 7 of the 13 archived VERIFIED runs hold a deferred or abandoned hypothesis, mostly side questions, such as whether any other convention makes 91 prime. Counting those as missing would call "Is 91 prime?" partly answered. This is **decision 1**.

### 3. How far a part is answered

`[MODIFY]` The view `question_part_state` works this out. Nothing is stored.

| Hypotheses under the part | `answer` | The reader sees |
|---|---|---|
| at least one confirmed or refuted; every other one declined | `answered` | answered |
| at least one confirmed or refuted; at least one deferred, abandoned or unfinished | `in_part` | answered in part |
| none confirmed or refuted (all deferred, all abandoned, all declined, or any mix) | `not_answered` | not answered here |
| no hypothesis at all | NULL | §III.7 |
| would be `answered`, but an open material gap is about the part | `in_part` | answered in part |

The last row matters only when a run stops at its ceiling: a PASS cannot stand over an open material gap.

**One broad hypothesis is a trap.** If a hypothesis just repeats its part and one source is missing, it ends deferred and the part reads "not answered", although most of it was. Three things prevent that:

- The frontier writes one hypothesis for each thing in a part that could come out differently, at least one per part. This replaces "3-5 hypotheses".
- When a broad one is only partly reached, blue proposes narrower ones, for the piece that was answered and the piece that is missing. It then declines the broad one as asked piece by piece.
- The logic lens's existing check of a fate catches a "deferred" over something the report answers.

`[DELETE]` `question cover`; the `PartCoverage` enum; the columns `coverage` and `supersedes_coverage`; `partCoveragesAtSQL` and `PartCoveragesAt`; the synthesizer's coverage duty. `reason` stays on `QuestionPart` with one use (§III.5).

`question cover` did five other jobs. Each needs a new home:

| Job today | New home |
|---|---|
| answers a gap about a part (`R/answerssubject.go` 60-95) | a proposal under that part, or a new fate under it, naming the gap. `requireInquiryAnswers` (25-66) refuses `answers` on a proposal today; it admits a gap about the proposal's own part |
| gives the gap's raiser its turn (`R/gapacts.go` 100-180) | a proposal or a changed fate acts on the gaps about its part |
| makes the part's check owed again (view, `check_stands`) | `moved_seq`, below |
| ends a bench ruling's bar on the part (`R/tombstone.go` 168) | the same proposal or fate |
| shows in the change views (`R/changesjson.go` 220-229, `T/view/changes.go`) | the hypothesis row, with its part |

`moved_seq` is a new view column: the latest event that changed what a part's answer rests on. That is a new hypothesis under the part, or a fate whose word differs from the one before it. The view compares neighbouring rows itself, because `supersedes_status` stores the marker `1` and not the earlier word. It needs an index on `inquiry (inquiry_id, event_id)` and one on `inquiry (part_id, event_id)`; `planguard` decides.

**Why the word and not any fate record.** Blue re-records the same fate often: 39 fate records for 6 hypotheses in p247. With my hand assignment of those hypotheses to parts (§III.7), "any fate record" makes the logic lens owe 22 part checks. "The word changed" makes it 5, one per part. A changed reason still re-opens the hypothesis's own check, as it does now.

### 4. Red's audit

**Does the set cover the part?** `question check --id S-` stays with one narrower question: taken together, do these hypotheses cover what the part asks? It does not judge the fates again; `inquiry check` does that.

- It is owed when the part has a hypothesis, none is unfinished, no open material gap is about the part, and no check is later than `moved_seq` and the latest gap about the part.
- **Its item carries the part's text and each hypothesis's id, question and fate**, so the lens looks nothing up. Reasons are left out: the lens gets them with each fate. On p247 one part's item is under 2,000 characters, and the delivery limit is 9,000. If a list would pass the limit, whole hypotheses are left off the end and the item says how many and their ids. It never cuts silently.
- **Every hypothesis is answered but the part is not.** The lens mints `coverage_misstated` about the part, naming the missing piece. The class keeps its name and its meaning is reworded. Blue answers by proposing the missing piece as a hypothesis naming that gap, then researches it or defers it with the reason. The part becomes "answered in part" by itself.
- Kept rather than made gap-only, because "nobody looked" and "looked and it was fine" would then read the same.

**Is the split the human's question?** `question check --whole` `[NEW flag]`: do the parts, taken together, ask what the human asked, with nothing dropped, added or bent?

- The logic lens owns it. Its item lists every part's text. The human's question is already word for word in the lens's prompt.
- It is a new blocker kind, `unchecked_split`, and holds the PASS until the check stands. A new part, or a gap about the question as a whole, makes it owed again.
- Stored as a `QuestionPartCheck` with no `part_id`. The verb needs exactly one of `--id` and `--whole`, so a forgotten `--id` is refused and never read as a check of the split.
- A dropped piece: a gap about the question with no part named, answered by `question split --answers G-`, as today. This is **decision 3**.
- Limit accepted: no act rewrites or removes a part. A badly worded part stays, its hypotheses are declined, and a better part is added late.

### 5. Order, and late arrivals

**Order is enforced by the write itself.** A proposal must name a part that exists, so the split has to come first. The frontier's prompt says the same thing in the same order.

**The frontier must not end early.** Today it returns no envelope, `debate.js` 763-769 ignores a failure, and nothing holds it to its own list. If it wrote no parts, every lane's proposal would be refused.

- `WorkArrivesAsItems` (`R/envelope.go` 186) becomes true for the frontier, and it returns the empty envelope, as it already does in `debate.py` 433. The hook then holds its sitting while the question has no part, or while a part has no hypothesis.
- If the sitting still fails, the engine sits it again, up to `NO_PROGRESS_EPOCHS`, then stops before paying for lanes, as it does for the synthesis (794-799).
- I read the five callers of `WorkArrivesAsItems` but did not trace the whole gate. Build this first, with a test that a frontier with no split cannot finish.

**Late is worked out, not stored.** A part is late when any seat but the frontier split it. A hypothesis is late when it was proposed by the synthesizer or blue-respond; a lane's is part of the opening research. The seat is already on every event.

**A late one states why.** It names the gap it answers, or gives a `reason`. Both messages already have that field. A proposal that is not late refuses a reason. The report's reader of `reason` must take it from fates only, or the lateness note would print as a finding: a test covers that.

**What keeps late from becoming normal:**

- a hypothesis cannot come before its part;
- a late one costs a stated reason;
- the lens sees the late mark and the reason in its item, and can object;
- blue is told a missing piece is a new *hypothesis* under the existing part, never a new part. All three late parts in p247 narrow a part that already existed;
- `run.md` shows the late ones, so a run's count is visible.

There is no cap: a useful late hypothesis stays possible.

**Blockers.** `question_unsplit`, `open_inquiry`, `unchecked_inquiry` and `unchecked_part` stay. `open_part` keeps its name and now means "a part with no hypothesis"; both senses are "blue has recorded nothing about this part". Its owner is blue-respond; the frontier and the synthesizer also owe it in their own sittings. `unchecked_split` is new. No archived plan of the four holds an `open_part` row, so migrate's plan-kind table needs no entry.

### 6. Lanes

- **Dealt by part.** Lane *i* takes part *i*, then every part a full round further on, wrapping to the first part when there are fewer parts than lanes. Today it takes "hypothesis *i*+1". The engine cannot read the record, so the prompt states the rule.
- **Handed over, not looked up.** The hook gives every lane the numbered parts, each with its hypotheses and ids, at dispatch. It need not know which lane is sitting: the text is the same for all. The line "Read the frontier hypotheses from the RECORD" (`debate.js` 774) goes. p247's come to about 4,600 characters, inside the 9,000 limit.

### 7. What the reader sees

`report.md` opens with the parts, in order, always all of them. The top says how far each is answered, and Future research says what is missing and why. This replaces the sentences composed under ruling J (2026-11-11). It is **decision 2**.

Rows in the three sections are ordered by part and start with the part's number. The sections themselves stay: they are the three buckets.

Example. **The record holds no link, so I assigned p247's hypotheses to its first five parts by hand, for illustration only.** Its three late parts are left out. The part texts are shortened here; the report prints them whole. On the fates as recorded, the top would read:

> **Coverage**
> 1. *Which duties do the IIA, GAO, ISA and PCAOB audit standards impose?* — not answered here
> 2. *Which of those duties do COPE, red-team frameworks, AI debate and Constitutional AI state?* — not answered here
> 3. *Which gaps exist in the red and lead-judge definitions?* — answered
> 4. *Which gaps exist in the blue definitions and the audit skill?* — not answered here
> 5. *Which improvements pay for their complexity?* — not answered here

**This understates parts 4 and 5.** The run recorded both as covered, and the report does discuss them. No confirmed or refuted hypothesis says so, because the model was not in force: the one under each was deferred. Under the model, the logic lens finds that the hypotheses do not cover what the part asks, mints the gap, and blue records the answered piece as a hypothesis of its own.

Part 1 shows the broad-hypothesis trap: its one hypothesis copies the part and was deferred, although the report quotes GAO and IIA rules. With the rule in §III.3, blue would hold one hypothesis per standard, and the same facts would print as:

> 1. *Which duties do the IIA, GAO, ISA and PCAOB audit standards impose?* — answered in part
>
> **Future research directions**
> - **Part 1. Question:** Which independence rules does the IESBA Code add to the ISA duty to comply with ethical requirements? **Fate:** abandoned. **Why:** *(blue's reason: which text, and what was tried)*

The IESBA limit now appears once.

- **Links:** none from the top list. Heading anchors differ between renderers.
- **A part with no hypothesis** prints "not taken up here". This can happen only at a ceiling or a halt.
- **An archived record**, where no hypothesis names a part, prints no Coverage list and no part numbers. `run.md` says in words that the record links no hypothesis to a part, so a missing list is never mistaken for a clean one.
- **`run.md`'s table** gains the late mark, its reason, and the hypotheses with their fates. None of that goes in `report.md`.
- The certification line drops its count of parts by coverage (`T/report/assemble.go` 1320-1356). The table beside it says the same, and keeping the count would need a second, point-in-time copy of the rule in §III.3.
- Part text now prints in every report. The voice lens is not handed it, since no act can rewrite it. Advice at the time of writing stays, and the `question split` help says the text always prints.

### 8. PASS, outcome, plan

- **PASS** needs what it needs now, plus the split check. A part answered in part does not hold it.
- **VERIFIED** when every part is `answered`. **QUALIFIED** when any is `in_part` or `not_answered`; the reason names each part and its state (`notCoveredWhy`, `R/verdict.go` 183). A record with no link at all derives VERIFIED, as archives do today.
- **Expect more QUALIFIED on multi-part questions.** A piece blue called "covered" with a caveat now shows. That is the purpose.
- **Plan and lens standing.** The logic lens is ready while a part or the split is unchecked, through the same dispatch rows (`R/dispatch.go` 705-740). One extra judgement at the opening, and one per batch of late parts: 1 more on p247, 3 more on 12-09.
- `StandingClauses` gains `unchecked_split` and rewords `open_part`. `enginegen` writes both engine copies, `debate.js` and `debate.py`.

### 9. Consumer census

The searches, run from the repo root at `ce78d377b`:

```bash
P='PartCoverage|PART_COVERAGE|supersedes_coverage|SupersedesCoverage|OpenPart|open_part|QuestionPart|question_part|question part|partCovered|not_obtained|coverage_misstated|question (cover|split|check)'
I='recordpb\.Inquiry\{|"propose"|inquiry propose|InquiryStatus|INQUIRY_STATUS|InquirySections|InquirySectionOf|InquiriesOf|inquiry_state|inquiryFated|WorkArrivesAsItems'
git grep -lE "$P" -- . ':!plans' ':!run-archive' ':!research'   # 159 files
git grep -lE "$I" -- . ':!plans' ':!run-archive' ':!research'   # 168 files, 94 of them not in the first list
```

**Places that would fail silently if missed.** Everything else fails a compile, a golden or a `-check` gate.

| Site | What a miss looks like |
|---|---|
| `R/verdict.go` 183 `notCoveredWhy` | every PASS reads VERIFIED |
| `T/report/coverage.go` 20-75, `basis.go` 38-52 `coverageLines` | no Coverage list, no error |
| `R/gapacts.go` 100-180 `fateActsOf` | the raiser is never readied on blue's answer; the run stalls to its ceiling |
| `R/tombstone.go` 157, 168 | a bench bar on a part never ends |
| `R/changesjson.go` 220-229, `T/view/changes.go` | the lens is not shown the change |
| `T/reportheading/reportheading.go` 111-140 | abandoned rows stay under Alternatives |
| `R/inquiry.go` (`InquiriesOf`) and `T/report/assemble.go` 752-830 | a lateness reason prints as a finding |
| `T/scorecard/scorecard.go` 233-279 | a proposal's reason counts as a fate's |
| `debate.py` 427-465 | the Antigravity frontier and lane prompts never mention parts; today they mention neither |
| `debate.js` 195 `INQUIRY_SECTIONS`, 763-792, 1150 | hand-written prose, checked only by the simulator's goldens |
| `F/skills/research-protocol/references/report_template.md` 37 | describes only deferred rows as future research; no gate reads it |
| `F/docs/seat-command-triggers.md` 57-58, 85-88, 102-103 | hand-kept table |
| fuzz `lensturnpart_test.go`, and `fuzz_test.go` 865 `forceQualified` | the QUALIFIED path is no longer driven, and nothing says so |

**First search: 159 files.** All change except the ones marked *(no change)*.

- **Schema, `R/recordpb/`:** `record.proto` 318-320 (event meanings), 359 (QUALIFIED), 494-502 (`out_of_scope`, `coverage_misstated`), 617-625 (enum, deleted), 627-643 (fate meanings), 1698-1742 (part, check), 1744-1776 (inquiry); `correspondence_test.go`. Generated: `annotations_gen.go`, `body_gen.go`, `record.pb.go`.
- **SQL, `R/recordsql/`:** `views.go` 546-595; `schema.go` 253-255, 304-307; `testdata/schema.sql`, `schema.epoch.json`. Generated: `decode_gen.go`.
- **Record rules, `R/`:** `questionpart.go` (whole file), `record.go` 1540-1586 and 2002-2007, `answerssubject.go` 25-95, `passblockers.go` 49-51, 692-755, 840, 1042, `dispatch.go` 288-289, 315, 705-740, `sitting.go` 124, 367-371, 523-528, `verdict.go` 81-196, `viewjson.go` 1038, 1110, `gapacts.go`, `changesjson.go` 37, 195, 220-229, `tombstone.go` 157-168, 229, `blueanswered.go` 135, 261, `closingowed.go` 350, `itemkind.go` 91, `about.go` 22, 85, `enums.go` 247-249, `impasse.go` 372, `available.go`, `retirement.go`, `onegapperclass.go` *(no change)*, `required_gen.go` (generated), `recordtest/recordtest.go` 387-401.
- **Record tests, `R/`:** blueanswered, dispatch, gapacts, partturn, passblockers, questionpart, tombstonerule, turninputs `_test.go`; `planguard/planguard_test.go`; `testdata/` plans and seeded_sitting_delivery_answers goldens.
- **Migrate:** `migrate/remap.go` 174-205, `migrate/replay.go` 446-462, `migration/manifest.go` 135; `qualifiedarchive_test.go`, `questionpartcheckarchive_test.go`.
- **Commands, `T/cli/`:** `blue/question.go`, `lens/question.go`, `lens/mint.go`, `seat/seat.go` 1099, 1143, `seat/selector.go`, `seat/verbs.go` 318; `seat/help/` question-cover (deleted), question-split, question-check, certify, dispatch, mint; `seat/help_gen.go` (generated); `T/flags/names.go`, `shapes.go` 59, 219-222; `T/anchor/anchor.go` *(no change: the `S-` prefix)*.
- **Command tests, `T/cli/`:** actrows, anchorlifecycle, answersauthor, answersnamed, blueanswered, checksubject, inquirykindclosing, partyedges, questioncheck, questiongap, referencechecks, requiredmarker, rulingsubjects.
- **Report, `T/report/`:** `coverage.go`, `basis.go` 38-52, 94, `assemble.go` 640, 752-830, 1110, 1320-1356, `layout.go` 113, 150-154, 178-182, 195, 220-224, 238, `docs.go` 54, 137, 148, 170-194, 525; assemble_integration, basis, coveragetable tests; `T/view/view.go` 750, `T/view/changes.go`.
- **Terms:** `T/terms/terms.json` 1074-1105, `definitions_gen.go`, `F/docs/vocabulary.md` (both generated).
- **Probe, `T/seatprobe/`:** `boards.go` 77-91, 139, 184, 264, 336, 941, 967, `build.go` 646, 685, `seatprobe.go` 161-169, build and surfacecoverage tests.
- **Engine, `F/skills/research-protocol/scripts/`:** `debate.js` 188-228, 378, 394, 415, 763-792, 855, 882-905, 1150; `debate.py` 60, 63, 427-465. Simulator `F/tests/simulator/`: `debate.test.mjs`, goldens prompt-assemble, blue-lane-1, blue-lane-3, blue-synthesize, frontier.
- **Seats, `scripts/agentgen/src/`:** `blue-researcher.md` 40-46, 70-85, `blue-synthesizer.md` 41-55, `lead-judge.md` 45, `red-lens-logic.md` 17, 20. Generated from them: 12 files in `F/agents/` and 12 in `F/agents-claude/`.
- **Difftest goldens, `T/difftest/testdata/`:** a_repeated_act_names_its_answer, docket_ruling_requires_each_unconditional_field, error_catalogue, full_round_integration, gap_class_enum, help_contracts, ids_stay_distinct_across_rounds, manual_runs_every_help_page_live, multi_nonce_terminal_event_wins, projections_debate_changelog_citations, role_boundaries_and_help_contracts.
- **Release fuzz, `F/tools/releasegate/fuzz/`:** exchangeunmeasured, fuzz (461-465, 729, 865, 983, 5096-5137, 6369, 6480-6503, 6840, 7456, 7735, 8482, 9528, 9671, 9726-9730), gapsubject, graphemit, lensturn, lensturnpart, partcheckenvelope, partydrive, partygates, partygatesplant, placeheld, proposal, questionparts, scenariooracle, scenariooraclefires, sweeptally.
- **Docs:** `F/docs/seat-command-triggers.md`. `AGENTS.md` *(no change: line 61 matches by accident, on "the question coverage cannot answer")*.

**Second search: the 94 files not already listed.**

- **Change:** `R/inquiry.go`, `inquirycheck.go`, `envelope.go` 186, `sittinganswers.go` 226-245, `composedsource.go` 54-95 (reads `InquiriesOf`), `refs.go`, `enumof.go`, `replay.go` *(compile only)*; `T/cli/blue/inquiry.go`, `T/cli/lens/close.go`, `T/cli/surface.go`, `T/cli/seat/help/propose.md`, `record.md`; `T/reportheading/reportheading.go`; `T/scorecard/scorecard.go`; `T/sittingwrite/worklist.go`, `next.go`; `T/flags/prose.go`; `R/testdata/shapes.golden`.
- **Migrate:** `admission.go` 26-75: an archived frontier sitting closed with no admission, and once the frontier is gated it would read as failed (`failedSittingsAt`, `R/sittinganswers.go` 228). Give it one at its close, by the rule `admissionBefore` already applies to older archives, with the same stated residue: finished and failed look alike; `valuerenames.go` *(no change)*; admission, inquiryfate, inquirymethod, remaplists tests.
- **Tests that propose a hypothesis live now need a part first.** One helper in `recordtest` does both, and callers move to it. 77 test files propose somewhere; some are in the first list.
  - `T/cli/`: adversarial, answers, changesfates, cli, composedsection, counterparty, factfields, heldoutacts, helpcontract, idhandles, inquiry, inquiryvoice, integration, manual, mintabout, onegapperclass, outcomeclosed, proposeretry, refusallog, refusalteaches, seatprobe_fixture, seattextnotes, selectorcensus, stategraph, verbs, viewnaming.
  - `R/`: areachange, available, composedsource, enumvalue, fateanswer, idnamespace, inquiry, lanesdisagree, m37replay, m38heldout, m38replay, planstore, plansweep, queries_parity, replay, rulingnews, storedsitting, writelookups_parity; `recordsql/viewfamilies`.
  - `T/`: consistency, diagnostics (manual, seen), difftest/fuzz, hookgate/inject, report (assemble, seatinput, showsthework, storedsitting), scorecard/inquiryzero, seatprobe/fidelity, sittingwrite/envelope, view (inquiry, view); `F/tools/integration/surface/promptverbs`.
  - `F/tools/releasegate/fuzz/`: areachange, composedsource, fateturnseed, inquiryoracle, inquiryunseat, lanesdisagree, parts, readingdebtseed.
- **Docs:** `F/docs/seat-surface-naming.md`.

**Outside both searches:** `blue-lane.md` 3, 9, 43-49, `red-lens-voice.md` 15 and the fragments `blue-search.md`, `lens-audit-and-mint.md` 5, 19 in `scripts/agentgen/src/`; `report_template.md` 37; `F/requirements.json` (the epoch). `T/consistency/consistency.go` 273 and `T/dashboard` read fates only and do not change. A search of `T/capture` found no reader of coverage.

### 10. Decisions picked by gblock, 2026-12-26

Option A was picked for each. The other options are kept as the record of what was weighed.

**Decision 1. What counts as future research?**

- **A. Only what the question still needs, whether tried or not (picked).** A side idea is declined and prints under Alternatives considered. *Reader:* Future research lists exactly what this report did not answer. *Seat:* blue asks one thing before deferring: does the question need this? *Cost:* an interesting but unneeded idea is filed as an alternative.
- **B. Anything worth doing later.** *Reader:* a longer list that mixes holes with ideas. *Seat:* somebody must also say which is which, so one more field and one more thing for red to judge.
- **C. Leave the meanings alone and count every deferred or abandoned one as missing.** *Cost:* 7 of the 13 archived VERIFIED runs would have read QUALIFIED, "Is 91 prime?" among them.

**Decision 2. What stands at the top of the report?** This replaces gblock's 2026-11-11 ruling that the tool states each cause there.

- **A. Every part, numbered, with answered / answered in part / not answered here (picked).** *Reader:* the shape of the answer at once, with what is missing one section away. *Cost:* the reason is not at the top, and a fully answered report still opens with the list.
- **B. The same, with the missing pieces named.** *Reader:* no scrolling. *Cost:* each limit is stated twice.
- **C. Only the parts not fully answered.** *Reader:* shorter. *Cost:* the reader cannot tell what the other parts were.

**Decision 3. Does red check the split itself, every run?**

- **A. Yes (picked).** One more judgement by the logic lens at the opening, and one after each batch of late parts. *Reader:* the parts listed at the top are known to be the question asked. *Why:* red can object to the split today, and none of the 40 gaps about parts did.
- **B. No, only by raising a gap.** *Cost:* silence could mean "fine" or "nobody looked", and everything now hangs from the split.

**Decided here, reversible:** one part per hypothesis; no re-file act; lateness from the seat, not a field; the part check re-owed only when a fate's word changes; `open_part` and `coverage_misstated` keep their names; the frontier's sitting is held to its list; lanes dealt by part; the certification's part counts dropped. Each reason is given where it appears above. Two more:

- **`reason` is reused for lateness**, not a new field: it always says why the act was made. Its readers must skip a proposal's: `InquiriesOf`, so the report rows, the scorecard and the voice lens's list (`R/composedsource.go` 54-70) stay as they are. `fateActsOf` must act on a proposal by its part, not by its reason.
- **Part text prints at the top with no voice audit**, because no act could answer the finding. The split check still judges it against the human's question. If parts read badly in the smoke, the fix is an act that rewrites one, not an audit with no remedy.

**Rejected**

| Option | Why not |
|---|---|
| one kind for parts and hypotheses | a part has no outcome, so it would need its own fates |
| a hypothesis under several parts | prints one limit several times |
| keep `question cover` beside the link | two accounts of one fact |
| a `partly answered` value with a "what is missing" text | a new record for what a deferred hypothesis already says |
| the lens states whole or partial on its check | an extra word to keep in step with the fates |
| drop the part check | "not looked at" and "fine" read the same |
| delete `abandoned`, use `deferred` for both | loses "tried and failed", which stops a later run repeating it |
| migrate guesses links, or files everything under one made-up part | invents what no seat stated |
| a stored `late` flag | the event's seat already says it |
| a cap on late hypotheses | blocks the useful ones |

### 11. Migration

One translation in `R/migrate/replay.go`, following the `ReasonlessPartChecks` pattern: written as no event, listed in the manifest.

- **Kept:** every split, every hypothesis (with no part), every fate, every gap, every outcome as it was stamped.
- **Dropped and listed:** each `question cover` record (42 in p247, 43, 11 and 21 in the others) and each part check. A check judged a verdict that no longer exists. A pin naming a dropped event names the record before it.
- **Never done:** linking a hypothesis to a part.

What is lost, stated:

- An archived report prints no Coverage list. The three "not answered here" sentences on p247 are gone from a re-render; its three late parts still show in `run.md`.
- Gaps about parts keep their closes but lose blue's recorded answer: 31, 17 and 34 in the three runs that recorded one.
- No outcome flips. Of the four, only 12-15 holds a PASS; all ten of its parts were covered, and it derives VERIFIED before and after. The other three ended at their ceiling.
- Re-rendered, abandoned hypotheses move to Future research directions.

**Not established:** whether dropping those answers makes a later act in the 12-09 or 12-17 archive refuse. 12-09 has 13 closes of question gaps and one docketing on one. If one refuses, `lostacts.go` is the existing route for listing a dependent loss.

### 12. Two pull requests

| PR | Whole concept | Value and cost |
|---|---|---|
| **A. What the question still needs is future research** | `abandoned` moves section; the meanings of deferred, abandoned and declined; the `out_of_scope` answer; `INQUIRY_SECTIONS`, help, terms, template | all ten abandoned hypotheses I read, in the Eiffel and great wall runs, were real unanswered questions printed as "alternatives". Small, no table change. Rests on decision 1 |
| **B. The parts drive the research** | everything else | large. It cannot be cut further: without the derived answer the outcome is wrong, and without the link there is nothing to derive from |

In PR B build in this order: frontier gate; link, view and verdict; answers, turns and tombstones; items and delivery; report; prompts and constitutions; migrate; fuzz and simulator.

## IV. Risk & Mitigation

| # | Risk | L × I × cost to fix | Mitigation |
|---|---|---|---|
| 1 | Blue writes one broad hypothesis per part, so parts read "not answered" when mostly answered | high × high × low | §III.3 rules; the lens's fate check; the smoke measures it |
| 2 | A side idea is deferred, turning a good answer QUALIFIED | medium × medium × low | decision 1; the fate's own help text; the fate check |
| 3 | A silent site in §III.9 is missed | medium × high × medium | each row of that table gets a test that fails when the site is reverted |
| 4 | The frontier gate wedges the opening sitting | low × high × low | built first, with its own test; the engine re-sits, then stops with a named reason |
| 5 | Archived acts refuse after covers are dropped | medium × medium × medium | the every-archive test; `lostacts.go` |
| 6 | The logic lens slows down | medium × low × low | 5 part checks on p247 under this rule (its five original parts, linked by hand; proposing missing pieces would add some), against 10 recorded over eight parts; items carry the text |
| 7 | Conflict with `feov/deliver-standing` | high × low × low | it lands first; re-read `debate.js` and `sittingwrite` before starting |
| 8 | The fuzz stops reaching QUALIFIED and stays green | medium × high × low | the drive leaves one hypothesis deferred; `sweeptally` requires at least one run of each part state |

No step needs elevated rights, touches a live run or deletes data. Archives are read-only inputs.

## V. Verification Plan

Before any Go call:

```bash
for v in $(env | grep -o '^FEOV_[A-Z_]*'); do unset $v; done; export GOTOOLCHAIN=local
```

1. **Regenerate**, then read every changed line. Re-armed by proto, help, terms, agent source or roster edits.
   ```bash
   go -C scripts run ./protogen && go -C scripts run ./schemagen
   for t in vocabgen cmdtreegen enginegen; do go -C plugins/frank-exchange-of-views/tools run ./devcmd/$t; done
   go -C scripts run ./agentgen && go -C scripts run ./vocabdoc
   go -C scripts run ./golden -review
   ```
2. **New tests, written first.** Each fails before its change:
   - a proposal with no part is refused live and admitted in replay; a proposal naming an unknown part is refused in both;
   - one row per line of the §III.3 table, and the verdict each gives;
   - re-recording the same fate keeps the part check; a changed word, a new hypothesis or a gap reopens it;
   - a proposal and a fate each answer a gap about their part, ready its raiser and end its tombstone;
   - `question check` with neither or both of `--id` and `--whole` is refused; a new part reopens the split check;
   - a late proposal with no gap and no reason is refused; its reason never appears in `report.md`;
   - an oversized part item names every hypothesis it leaves off;
   - a frontier with no split, or with a part that has no hypothesis, cannot finish;
   - each limit appears once in `report.md`; a record with no links prints no Coverage list and says so in `run.md`.
3. **Simulator:** `node --test plugins/frank-exchange-of-views/tests/simulator/*.test.mjs` → `fail 0`. Re-armed by `debate.js` or a prompt.
4. **All local gates:** `go -C scripts run ./check` → `0 failed`; read the count. Re-armed by any edit.
5. **Protocol trailers, after committing:** `go -C scripts run ./rulesweep -base origin/main` → OK.
6. **Release fuzz: CI only, never locally.** The four `release-fuzz` parts and `release-fuzz-tally` are green on the PR's final head, not skipped.
7. **Real archives:** `go -C plugins/frank-exchange-of-views/tools test -count=1 ./internal/record/migrate/` → zero refusals over every archive. A new test on 12-09, 12-15 and 12-17 asserts that the manifest lists 43, 11 and 21 dropped covers, that no hypothesis has a part, and that each stamped outcome is unchanged. Then open the re-rendered `report.md` and `run.md` of 12-09 and read them.
8. **Real run, the driveable check.** The p247 question, chosen because part of its sources could not be reached:
   ```bash
   export WORKDIR=~/.claude/scratch/universe-parts SMOKE=0 BULK=haiku JUDGMENT=haiku LANES=2
   git worktree add --detach "$WORKDIR/subject" origin/main
   scripts/universe.sh build
   scripts/universe.sh run "<p247's question, from its inputs/run-config.json> The repository is checked out at ../subject." --k-max 2
   ```
   These are smoke's own models and limit with two lanes instead of one, because one lane never exercises the dealing of parts; `universe.sh` refuses two lanes under `SMOKE=1`. Before trusting it, search the installed copy for a phrase from this change. Then, on the record opened read-only:

   | Look for | Expect | p247 |
   |---|---|---|
   | hypotheses with no part | 0 | all 6 |
   | first part's event before the first hypothesis | yes | no |
   | parts `in_part` | at least 1 | could not be said |
   | hand-written verdicts | 0 | 42 |
   | parts reading `not_answered` that `report.md` answers | 0, by reading each one | parts 4 and 5, on the hand assignment |
   | late parts | fewer than 3, each with a reason | 3 |
   | gaps about parts | fewer than 15 | 15 |
   | one limit stated twice in `report.md` | no | yes |
   | a standing check of the split | yes | none existed |

   A smoke is smaller than p247 and may use a cheaper model, so the two count rows are a sign, not a proof. If the smoke leaves no part `in_part`, criterion 6 is not shown: run it again on a question with a source known to be unreachable.
9. **Elicit** the frontier and the logic lens after the smoke if either misread its duty (`/gray-area:elicitation-testing`).
10. **Auditor gate**, before building: `/prosthetic-conscience:plan-audit plans/question-drives-research.md`, to a second consecutive PASS.
