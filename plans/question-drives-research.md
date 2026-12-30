# The question drives the research

**Status:** approved for building by gblock 2026-12-26 (picked: "Build it, all four"), written against `ce78d377b` (event schema 89). The three decisions in §III.10 were picked by gblock on 2026-12-26. No decision is open. Two consecutive plan audits passed, at `f495353d8` and `b4f1350ad`. **Amended 2026-12-30** with three related issues, #2026, #2039 and #2038 (§III.13 to §III.15), as gblock picked on 2026-12-26: "Yes, both" for the first two, "Drop only the Risk matrix" for the third. The amended plan passed two audits in a row, at `eb2c9ee82` and `13a11ca83`; only notes changed since. The amendment is written against `e53468b1c` (event schema 89), where `feov/deliver-standing` is merged (#2087).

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

What the archives show. Only five runs have parts at all, so this is a small sample. The last row landed after this plan was first written:

| Run | Parts written after hypotheses? | Parts added late | Hand-written verdicts (answering a gap) | Gaps about parts |
|---|---|---|---|---|
| 12-09 great wall | yes (first hypothesis at event 4, first part at 9) | 6 of 11 | 43 (31) | 14 |
| 12-15 doctree | yes (4, 9) | 0 of 10 | 11 (none recorded) | 1 |
| 12-17 great wall | yes (4, 8) | 0 of 3 | 21 (17) | 10 |
| 12-25 p247 auditing | yes (4, 9) | 3 of 8 | 42 (34) | 15 |
| 12-26 doclang tree | yes (4, 9) | 0 of 19 | 21 (not counted) | 2 |

- None of the 40 gaps in the first four rows was about the split as a whole. The route exists and no lens has used it.
The p247 record is `~/.claude/scratch/universe-p247/src/research/2026-12-25_auditing-constitutions-gaps/records/record.db`. It is not in `run-archive/`. Archive it before building, since the figures below rest on it.

- In p247, `report.md` says "its sources could not be obtained" three times, twice for the same limit.

**The change.** A hypothesis names its part. The tool works out how far each part is answered from the fates under it. `question cover` and everything that supports it goes.

**Success criteria**

1. On a new run, no hypothesis exists without a part, and every part's event comes before every hypothesis under it. The write path refuses anything else.
2. `question cover`, its enum and its two columns are gone from the tree (the §III.9 search returns no live hit).
3. Each unanswered piece is explained once in `report.md`.
4. "Answered in part" is printed without any seat recording it.
5. The four archives above (12-09, 12-15, 12-17, 12-26) migrate with zero refusals and no invented link.
6. A smoke run on a multi-part question ends with at least one part that is "answered in part" because one hypothesis was answered and another was deferred or abandoned, with no open material gap about the part, and that missing piece printed under Future research directions.
7. In that run no part check or split check is left owed by a lens that has sat since and is not readied again.
8. In that run the stored question equals what the operator typed, byte for byte once the flags are taken off, and every seat's dispatch carries it (§III.13).
9. In that run no hypothesis reads `refuted` with a reason saying that part of it held (§III.14).
10. `report.md` prints no Risk matrix when no gap is open (§III.15).

**Value case.** The naive version adds a part id to hypotheses and keeps `question cover`. It leaves two accounts of one fact, one by hand, and the arguments about whether they agree. This plan removes one verb, one enum, two columns and one duty from two seats. It adds one column (`part_id` on a hypothesis), one blocker kind and one use of an existing check. The cost is a wide edit: about 250 files name one of the two concepts (§III.9), most of them tests and generated text.

## II. Technical Context

- Go 1.27, SQLite (modernc), protobuf-generated tables. Views are in `R/recordsql/views.go`. The engine is `F/skills/research-protocol/scripts/debate.js`, with `debate.py` for Antigravity.
- Event schema: main is 89. Each PR that changes a table or a view takes the next free number when it is built.
- Rules that bind the design: hooks and the engine do the tool work, and a seat reads its input and answers; derived facts live in views, with no stored copy; the tool never invents what a seat states; `feov-migrate` is the only upgrader and what it drops is stated; report text speaks only of the subject; a field needs a place in the report or a use between seats.
- **Landed: `feov/deliver-standing` (#2087, 2026-12-26)**, which hands lenses and blue-respond their work at dispatch. Overlap: the lens and blue-respond prompts in `debate.js` (`lensPrompt` 882-895, `bluePrompt` 902-905), `T/sittingwrite/worklist.go` 56-98, `delivery.go`, `next.go` and `T/hookcmd`. It gives the frontier an agent type of its own (`blue-frontier.md`, `fragments/blue-researcher-body.md`), and **this plan depends on that**: `AgentEnvelope` refuses nothing for an agent bound to no seat, so while one agent type covers two blue seats, a frontier that never registered could finish with no parts and nothing would refuse it. Re-run the §III.9 searches before building: the `blue-researcher.md` rows moved.
- It covers rows 1 and 2 of `lookup-sort/REPORT.md` only. Row 4, handing the logic lens the part and its hypotheses, belongs to this plan.

## III. Proposed Changes

### 1. The link

`[MODIFY]` `Inquiry` gains `part_id`. `inquiry propose` takes `--part S-…`.

- **Exactly one part, required on a proposal, refused on a fate.** A deferred hypothesis under two parts would print one limit twice. A question that serves two parts is two hypotheses.
- **Parts and hypotheses stay two kinds of record.** A part is what the human asked, and nobody confirms or refutes it. A hypothesis is a guess with an outcome. Merging them would need a second set of fates for parts.
- **New flags on `inquiry propose`.** It has neither `--reason` nor `--answers` today. `--reason` is for a late one (§III.5). `--answers` is mounted for every blue seat but a lane, as on `inquiry record`.
- **A lane's hypothesis** follows the same rule: it names one of the parts the lane was handed.
- **Filed under the wrong part:** decline it with that reason and propose it again under the right one. There is no re-file act. The report then prints the question twice, once under each fate, which is accepted.
- **The retry match reads the part.** `ExistingProposalByText` (`R/replay.go` 405) matches seat, question and hypothesis, so today the re-proposal above, or one question asked under two parts, would return the first id, write nothing and exit 0. `part_id` joins the match. An identical retry still returns the first id, and now reports that hypothesis's current fate, where today it always says `proposed`.
- **Where the refusal lives.** A proposal is a record with no `supersedes_status`, never one whose word is `proposed`, since `inquiry record --as proposed` is a legal fate. "A proposal names a part" goes in `judgeAct` (`R/actjudge.go`), which only live writes run. "The part it names exists" goes in `validate`, which every writer runs. If the first went in `validate`, migrate would drop every archived hypothesis and everything hanging from it.

### 2. What a fate means

No new fate and no new field. The meanings get sharper, because the tool now reads them.

| Fate | Means | Part of the question answered? | Section |
|---|---|---|---|
| confirmed, refuted | it ran and gave an answer | yes | Research areas |
| proposed, underway | the question needs it; not finished | not yet | Future research directions `[MODIFY]`, today Research areas |
| deferred | the question needs it; not tried to an answer | no | Future research directions |
| abandoned | the question needs it; tried, and no answer came | no | Future research directions `[MODIFY]`, today Alternatives considered |
| declined | set aside, for one of two reasons the seat states: **the question does not need it**, or **another hypothesis on the record now asks it**, which the reason names in the subject's words | does not count | Alternatives considered |

"Its sources could not be obtained" survives as blue's own reason on an abandoned or deferred hypothesis: which source, what was tried. It prints once, on that row. The stock sentence at the top of the report goes.

So each section means one thing: Research areas is what was answered, Future research directions is what the question still needs, and Alternatives considered is what it does not need or asks elsewhere. That is the model's point 4. An unfinished hypothesis is on the final report only when a run ends without a PASS, since an open one holds the PASS; its row prints its fate, which is its reason. This replaces the rule in `reportheading.go` that `proposed` is a research area; the reason given there, that a recorded hypothesis must reach the reader, still holds. `Ran` narrows to confirmed and refuted, so only an answered row is labelled "Found" and every other row "Why" (`T/report/assemble.go` 798). The three empty-section sentences in `T/report/layout.go` are reworded to match (§III.15).

**`declined` no longer means "never ran".** Today its meaning says "you considered it and did NOT run it", and its help says "only for one you never ran". Both go, because a wrong part is often found after its hypotheses were answered, and a broad one is declined after it was partly tried. The second reason in the table is there for three uses this plan relies on: filed under the wrong part, too broad, or under a bent part. The limit that replaces the old one: **a hypothesis the question needs is never declined unless another hypothesis, not itself declined, asks it**, whatever came of it. The logic lens judges that with each fate, as it judges fates now. `LanesDisagree` keeps its behaviour: two lanes with different settled fates still disagree. Every text that teaches the old meaning is listed in §III.9, "What seats are told".

If moving a hypothesis leaves its old part with nothing but declined ones, that part reads `set_aside`. Where the question does need that part, blue proposes under it as well. If blue does not, the split check is owed again and the lens objects (§III.4, last row).

The `out_of_scope` gap is answered by declining, not by deferring.

Why `declined` has to carry "not needed": 7 of the 13 archived VERIFIED runs hold a deferred or abandoned hypothesis, mostly side questions, such as whether any other convention makes 91 prime. Counting those as missing would call "Is 91 prime?" partly answered. This is **decision 1**.

### 3. How far a part is answered

`[MODIFY]` The view `question_part_state` works this out. Nothing is stored.

Read the first row that matches. "Open gap" is an open material gap about the part.

| Hypotheses under the part | Open gap? | `answer` | The reader sees | Where the reason prints |
|---|---|---|---|---|
| none | either | NULL | not taken up here | nowhere else; only when a run ends without a PASS |
| all declined | no | `set_aside` | set aside | Alternatives considered: each one's reason |
| all declined | yes | `not_answered` | not answered here | the Risk matrix: the open gap |
| none confirmed or refuted, at least one deferred, abandoned or unfinished | either | `not_answered` | not answered here | Future research directions |
| some confirmed or refuted, at least one deferred, abandoned or unfinished | either | `in_part` | answered in part | Future research directions |
| some confirmed or refuted, every other one declined | yes | `in_part` | answered in part | the Risk matrix: the open gap |
| some confirmed or refuted, every other one declined | no | `answered` | answered | no reason needed |

An open gap matters only when a run ends without a PASS, since a PASS cannot stand over one. `report.md`'s Risk matrix prints every open gap with its problem and its fix, whatever the outcome (`riskMatrix`, `T/report/assemble.go`), and it is left out only when no gap is open (§III.15), so nothing new is written for those rows. The outcome table is not that place: it leaves material gaps out of a run that ended UNVERIFIED.

**Set aside: a part the human did not ask for.** When every hypothesis under a part is declined, nothing on the record says the question needs that part. So the act that removes a wrong part is the act blue already has, and no new one is built. A part set aside does not count toward the outcome. It stays on the list, so the reader can see it and blue cannot use it to hide a hard part: red judges it in the split check (§III.4).

**One broad hypothesis is a trap.** If a hypothesis just repeats its part and one source is missing, it ends deferred and the part reads "not answered", although most of it was. Three things prevent that:

- The frontier writes one hypothesis for each thing in a part that could come out differently, at least one per part. This replaces "3-5 hypotheses". §III.14 states the rule for every seat that proposes.
- When a broad one is only partly reached, blue proposes narrower ones, for the piece that was answered and the piece that is missing. It then declines the broad one as asked piece by piece.
- The logic lens's existing check of a fate catches a "deferred" over something the report answers.

`[DELETE]` `question cover`; the `PartCoverage` enum; the columns `coverage` and `supersedes_coverage`; `partCoveragesAtSQL` and `PartCoveragesAt`; the synthesizer's coverage duty. `reason` stays on `QuestionPart` with one use (§III.5).

`question cover` did five other jobs. Each needs a new home:

| Job today | New home |
|---|---|
| answers a gap about a part (`R/answerssubject.go` 60-95) | a proposal under that part, or a new fate under it, naming the gap. `requireInquiryAnswers` (25-66) refuses `answers` on a proposal today; it admits a gap about the proposal's own part |
| gives the gap's raiser its turn (`R/gapacts.go` 100-180) | a proposal or a changed fate acts on the gaps about its part. "Changed" keeps its meaning there: the word, the reason or the method. Only `moved_seq` reads the word alone |
| makes the part's check owed again (view, `check_stands`) | `moved_seq`, below |
| ends a bench ruling's bar on the part (`R/tombstone.go` 168) | the same proposal or fate |
| shows in the change views (`R/changesjson.go` 220-229, `T/view/changes.go`) | the hypothesis row, with its part |

`moved_seq` is a new view column: the latest event that changed what a part's answer rests on. That is a new hypothesis under the part, or a fate whose word differs from the one before it. It decides whether a check still stands; what readies the lens is wider (§III.4, "Who is woken"). The view compares neighbouring rows itself, because `supersedes_status` stores the marker `1` and not the earlier word. It needs an index on `inquiry (inquiry_id, event_id)` and one on `inquiry (part_id, event_id)`; `planguard` decides.

**Why the word and not any fate record.** Blue re-records the same fate often: 39 fate records for 6 hypotheses in p247. With my hand assignment of those hypotheses to parts (§III.7), "any fate record" makes the logic lens owe 22 part checks. "The word changed" makes it 5, one per part. A changed reason still re-opens the hypothesis's own check, as it does now.

### 4. Red's audit

**Does the set cover the part?** `question check --id S-` stays with one narrower question: do the hypotheses that are not declined, taken together, cover what the part asks? A declined one counts as absent, as it does in §III.3. So blue cannot confirm an easy hypothesis, decline the hard one and have the part pass as covered. It does not judge the fates again; `inquiry check` does that.

- It is owed when the part has a hypothesis that is not declined, none is unfinished, no open material gap is about the part, and no check is later than `moved_seq` and the latest gap about the part.
- **Its item carries the part's text and each hypothesis's id, question and fate**, so the lens looks nothing up. Declined ones are listed apart, marked as not counting. Reasons are left out: the lens gets them with each fate. On p247 one part's item is under 2,000 characters, and the delivery limit is 9,000. A list over the limit follows the rule in §III.6.
- **Every hypothesis is answered but the part is not.** The lens mints `coverage_misstated` about the part, naming the missing piece. The class keeps its name and its meaning is reworded. Blue answers by proposing the missing piece as a hypothesis naming that gap, then researches it or defers it with the reason. The part becomes "answered in part" by itself.
- Kept rather than made gap-only, because "nobody looked" and "looked and it was fine" would then read the same.

**Is the split the human's question?** `question check --whole` `[NEW flag]`: do the parts that are not set aside, taken together, ask what the human asked, with nothing dropped, added or bent? And is each part set aside rightly so?

- The logic lens owns it. Its item lists every part's text, and for each part set aside, blue's reasons for declining what was under it. The human's question reaches the lens word for word through its own delivery (§III.13).
- It is a new blocker kind, `unchecked_split`, and holds the PASS until the check stands. A new part, a part becoming set aside, or a gap about the question as a whole makes it owed again. For the second, the view takes the latest `moved_seq` among the parts now set aside.
- Stored as a `QuestionPartCheck` with no `part_id`. The verb needs exactly one of `--id` and `--whole`, so a forgotten `--id` is refused and never read as a check of the split.
- **Every defect it can find has an answer that lets the check stand:**

| Defect | The lens mints | Blue answers | Then |
|---|---|---|---|
| a piece was dropped | `coverage_misstated`, about the question with no part named | `question split --answers G-`, as today, then hypotheses under the new part | the raiser closes; the split check is owed and can stand |
| a part was added that nobody asked for | `out_of_scope`, about that part | declines each hypothesis under it, naming the gap | the part is set aside; as above |
| a part bends the question | `coverage_misstated`, about that part, saying what the human asked instead | splits out the right part with that as its reason, re-proposes under it what still holds, and declines the old ones, the last naming the gap | the bent part is set aside; as above |
| a part was wrongly set aside | `coverage_misstated`, about that part | records a new fate on a declined hypothesis, or proposes a different one under it, naming the gap. Proposing the same text again is a retry and records nothing | the part counts again |

  `out_of_scope` widens from "an inquiry" to "an inquiry or a question part". While any open material gap is about the question or about any part, the split check waits: it is refused, it is no blocker and it blocks nobody's sitting. These are the same gaps that wake it. As for a part check, it is listed, and can be recorded, only when the sitting opened after the events it judges: the last split, the last set-aside, and the latest gap minted about the question as a whole. A close, a regrade or a ruling is not one of them, so logic can close its own gap and check the split in one sitting. And a gap minted by another lens mid-sitting never holds logic on a check the record would refuse. The gap itself holds the PASS meanwhile. No narrower rule is possible: nothing on the record says whether a gap is about a part's place in the question or about how it is covered.
- **What is accepted:** a part with no hypothesis has nothing to decline, so blue proposes one and declines it. A changed reason under the same fate reopens that hypothesis's own check and not the split's; the same lens owns both. A bent part costs its hypotheses twice, once under each part. When a set-aside part comes back, only its own part check is owed again, not the split check: the lens that would object is the one that asked for it back, or blue has added research, not removed it.
- This is **decision 3**.

**Who is woken.** Dispatch skips an owner that has sat since the event that made its check owed. For a part that event is only its latest verdict or gap today, so a check can be owed with nobody to do it:

1. another lens has a material gap about the part, and logic's check is refused while it is open;
2. logic sits and finishes; the gap is then closed or ruled;
3. the check is owed, but its cause is older than logic's sitting, so logic is not readied and the run ends UNVERIFIED.

Hypotheses avoid this already: `inquiryJudgementsOf` counts every event that moves a gap. Parts and the split do the same. For a part, `placed` is the latest of `moved_seq` and any mint, regrade, close or bench ruling of a gap about it. For the split, it is the latest of the last split, the last set-aside, and any such event on a gap about the question or about any part. The fold is one function shared with inquiries, not a third copy.

### 5. Order, and late arrivals

**Order is enforced by the write itself.** A proposal must name a part that exists, so the split has to come first. The frontier's prompt says the same thing in the same order.

**The frontier must not end early.** Today it returns no envelope, `debate.js` 763-769 ignores a failure, and nothing holds it to its own list. If it wrote no parts, every lane's proposal would be refused.

- It returns the empty envelope, as it already does in `debate.py` 433, and `blueQuestionItemsOf` gives it a blocking item while the question has no part and one for each part with no hypothesis (today it returns none once any part exists). `EnvelopeRefusal` reads blocking items alone, so the hook then holds the sitting. This is how the synthesizer is held today.
- `WorkArrivesAsItems` stays false for the frontier, as it is for the synthesizer. **Accepted:** a frontier sitting that fails is seen by the engine and not listed as failed on the record. In return, migrate needs no made-up admission for archived frontier sittings.
- If the sitting still fails, the engine sits it again, up to `NO_PROGRESS_EPOCHS`, then stops before paying for lanes, as it does for the synthesis (794-799).
- **A second sitting never splits twice.** A failed frontier is not re-sat today, so this is new. `question split` has no retry match and nothing removes a part, so an identical split text from the same seat returns the first id, as a proposal does, and the hook hands a re-sat frontier the parts and hypotheses already recorded, with the lanes' delivery and by the same two routes (§III.6).
- **Both engines.** `debate.py` sits the frontier once and goes on when it returns nothing. It gets the same re-sit and stop: in neither engine is a lane dispatched while the record has no part. The smoke runs only on Claude, so tests cover this.
- Build this first, with tests that a frontier with no split, one with a part that has no hypothesis, and one that never registers cannot finish.

**Late is worked out, not stored.** A part is late when any seat but the frontier split it. A hypothesis is late when it was proposed by the synthesizer or blue-respond; a lane's is part of the opening research. The seat is already on every event.

**A late one states why.** It names the gap it answers, or gives a `reason`. Both messages already have that field. `question split` gains `--reason`, and the refusal of a reason on a split (`requireQuestionPart`) goes. The refusal goes in `judgeAct`, which only live writes run: archived late parts hold neither (6 on 12-09, 3 on p247), and in `validate` it would make migrate drop them. A proposal that is not late refuses a reason. The report's reader of `reason` must take it from fates only, or the lateness note would print as a finding: a test covers that.

**What keeps late from becoming normal:**

- a hypothesis cannot come before its part;
- a late one costs a stated reason;
- the lens sees the late mark and the reason in its item, and can object;
- blue is told a missing piece is a new *hypothesis* under the existing part, never a new part. All three late parts in p247 narrow a part that already existed;
- `run.md` shows the late ones, so a run's count is visible.

There is no cap: a useful late hypothesis stays possible.

**Blockers.** `question_unsplit`, `open_inquiry`, `unchecked_inquiry` and `unchecked_part` stay. `open_part` keeps its name and now means "a part with no hypothesis"; both senses are "blue has recorded nothing about this part". Its owner is blue-respond; the frontier and the synthesizer also owe it in their own sittings. `unchecked_split` is new. No archived plan of 12-09, 12-15, 12-17 or p247 holds an `open_part` row, and 12-26's is checked by the every-archive test, so migrate's plan-kind table needs no entry.

### 6. Lanes

- **Dealt by part.** Lane *i* takes part *i*, then every part a full round further on, wrapping to the first part when there are fewer parts than lanes. Today it takes "hypothesis *i*+1". The engine cannot read the record, so the prompt states the rule.
- **Handed over, not looked up.** The line "Read the frontier hypotheses from the RECORD" (`debate.js` 774) goes. p247's come to about 4,600 characters, inside the 9,000 limit, but this plan asks for more hypotheses than p247 had. The hook gives every lane the numbered parts, each with its hypotheses and ids, at dispatch. It need not know which lane is sitting: the text is the same for all. **A lane its dispatch handed nothing** (a resumed run, a failed hook) gets the list by §III.13's first-call route, with a mark of its own: the question on one call, this list on the next. `WriteNextItem` hands a lane nothing today, before or after it registers, so without this a resumed lane would be told to take part *i* and hold no parts. The frontier's list of what is already recorded (§III.5) travels the same way.
- **At dispatch the list has an entry of its own**, a third on `SubagentStart`: `feov-subagentstart -deliver opening`, run by the same rules as the question's (§III.13). It answers a lane and the frontier, and prints nothing for any other seat. A re-sat frontier is owed three texts, its question, this list and its work item, and any two of them can pass one hook's cap, where the harness delivers neither. The limit in `scripts/fetchbingen` becomes three in PR B. If the entry is there already for another seat's opening text, this list joins it.
- **No hook response carries more than one of these texts, on any route**, so fitting each to `DeliveryBudget` fits the response. The first-call route hands them in this order, one a call: the question, the opening list, the work.
- **A frontier's first sitting has nothing recorded yet.** Its mark is set at dispatch all the same, so its own first part is not handed back to it as already recorded. A resumed first sitting has no mark and may be handed that part once, which is harmless.
- **On Antigravity** the one `-phase open -engine antigravity` call prints the opening list as well, between the question and the work, and sets its mark. No hook cap applies there.
- **Over the limit, never cut silently.** This holds for all three new deliveries: the lanes' list, the part item and the split item. A delivery over the harness's cap is not delivered at all, so each is fitted so that the whole response that carries it stays within `DeliveryBudget`: the item sits beside a preamble, a standing and an index. `fitted()` (`T/sittingwrite/delivery.go`) cannot shorten a single item that has no gap today, so the cuts below go inside it. Every part's id and text stays. What gives way first is each hypothesis's prediction, or in the split item the reasons for setting aside; then whole hypotheses, from the end. The text names every id it left out and says the seat's own surface holds them. Only then does a seat look something up.

### 7. What the reader sees

`report.md` opens with the parts, in order, always all of them. The top says how far each is answered. What is missing and why prints once, in the place the §III.3 table names: under Future research directions in every finished run. This replaces the sentences composed under ruling J (2026-11-11). It is **decision 2**.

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
- **A part with no hypothesis** prints "not taken up here". This can happen only when a run ends without a PASS.
- **An archived record**, where no hypothesis names a part, prints no Coverage list and no part numbers. `run.md` says in words that the record links no hypothesis to a part, so a missing list is never mistaken for a clean one.
- **`run.md`'s table** gains the late mark, its reason, and the hypotheses with their fates. None of that goes in `report.md`.
- The certification line drops its count of parts by coverage (`T/report/assemble.go` 1320-1356). The table beside it says the same, and keeping the count would need a second, point-in-time copy of the rule in §III.3.
- Part text now prints in every report. The voice lens is not handed it, since no act can rewrite it. Advice at the time of writing stays, and the `question split` help says the text always prints.

### 8. PASS, outcome, plan

- **PASS** needs what it needs now, plus the split check. A part answered in part does not hold it.
- **VERIFIED** when every part not set aside is `answered`, and at least one is. **QUALIFIED** otherwise: when any is `in_part` or `not_answered`, or when every part was set aside; the reason names each part and its state (`notCoveredWhy`, `R/verdict.go` 183). A record with no link at all derives VERIFIED, as archives do today.
- **Expect more QUALIFIED on multi-part questions.** A piece blue called "covered" with a caveat now shows. That is the purpose.
- **Plan and lens standing.** The logic lens is ready while a part or the split is unchecked, through the same dispatch rows (`R/dispatch.go` 705-740). One extra judgement at the opening, and one per batch of late parts: 1 more on p247, 3 more on 12-09.
- **Judged states of a part**, as the wire prints them: `open` (no hypothesis), `wanting` (an open material gap), `unfinished` `[NEW]` (a hypothesis is still proposed or underway; that hypothesis's own `open_inquiry` holds the PASS), `set_aside` `[NEW]` (judged by the split check), `unchecked` and `sound`. `wanting` wins, as now.
- `QuestionPartCheck.part_id` is required in the schema today. It becomes optional, and `validate` requires exactly one of a part or the whole.
- `StandingClauses` gains `unchecked_split` and rewords `open_part`. `enginegen` writes both engine copies, `debate.js` and `debate.py`.

### 9. Consumer census

The searches, run from the repo root at `ce78d377b`. At `e53468b1c` they find 162, 170 and 81 files; the new ones are `blue-frontier.md` and `fragments/blue-researcher-body.md`, where the text cited below as `blue-researcher.md` 40-46 and 70-85 now lives. PR A also drops the words "frontier hypotheses", by which `T/seatclass` knows the frontier's prompt, so the new head gets a row of its own and the old one stays for archived transcripts:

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
| `R/replay.go` 405 `ExistingProposalByText` | a hypothesis under a second part is not written, and blue is told it was |
| `R/passblockers.go`, `R/dispatch.go` 705-740 (`placed`) | a check is owed and nobody is readied; the run ends UNVERIFIED |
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

- **Change:** `R/inquiry.go`, `inquirycheck.go`, `envelope.go` 186, `sittinganswers.go` 226-245, `composedsource.go` 54-95 (reads `InquiriesOf`), `refs.go`, `enumof.go` *(compile only)*, `replay.go` 405-418; `T/cli/blue/inquiry.go`, `T/cli/lens/close.go`, `T/cli/surface.go`, `T/cli/seat/help/propose.md`, `record.md`; `T/reportheading/reportheading.go`; `T/scorecard/scorecard.go`; `T/sittingwrite/worklist.go`, `next.go`; `T/flags/prose.go`; `R/testdata/shapes.golden`.
- **Migrate:** `admission.go` and `valuerenames.go` *(no change: `WorkArrivesAsItems` keeps its answer)*; admission, inquiryfate, inquirymethod, remaplists tests.
- **Tests that propose a hypothesis live now need a part first.** One helper in `recordtest` does both, and callers move to it. 77 test files propose somewhere; some are in the first list.
  - `T/cli/`: adversarial, answers, changesfates, cli, composedsection, counterparty, factfields, heldoutacts, helpcontract, idhandles, inquiry, inquiryvoice, integration, manual, mintabout, onegapperclass, outcomeclosed, proposeretry, refusallog, refusalteaches, seatprobe_fixture, seattextnotes, selectorcensus, stategraph, verbs, viewnaming.
  - `R/`: areachange, available, composedsource, enumvalue, fateanswer, idnamespace, inquiry, lanesdisagree, m37replay, m38heldout, m38replay, planstore, plansweep, queries_parity, replay, rulingnews, storedsitting, writelookups_parity; `recordsql/viewfamilies`.
  - `T/`: consistency, diagnostics (manual, seen), difftest/fuzz, hookgate/inject, report (assemble, seatinput, showsthework, storedsitting), scorecard/inquiryzero, seatprobe/fidelity, sittingwrite/envelope, view (inquiry, view); `F/tools/integration/surface/promptverbs`.
  - `F/tools/releasegate/fuzz/`: areachange, composedsource, fateturnseed, inquiryoracle, inquiryunseat, lanesdisagree, parts, readingdebtseed.
- **Docs:** `F/docs/seat-surface-naming.md`.

**Third search, the section names (PR A's surface): 79 files, 21 of them in neither list above.**

```bash
git grep -lE 'Alternatives considered|Future research directions|Research areas' -- . ':!plans' ':!run-archive' ':!research'
```

- **Change by hand:** `report_template.md`, `scripts/agentgen/src/red-lens-voice.md` 15. **Read, comment only:** `T/cli/blue/voice.go` 15.
- **Tests that name a section:** `T/cli/` benchcells, rulingbars, sectionpair; `T/report/noloss`; `R/migrate/order`; `T/sittingwrite/composeddelivery`.
- **Goldens, regenerated and read:** simulator prompt-blue-respond; difftest an_amended_gap_is_marked_on_its_row, bench_petitions_and_halt, carried_from_renders_as_carried, close_validation_and_archive, hostile_prose_via_file, mint_idempotency_on_crash_retry, mint_validation, missing_required_flags, multi_nonce_mtime_fallback, register_pointer_and_seq, regrade_history_is_recoverable.
- **PR A also changes**, from the lists above: `recordsql/testdata/schema.sql` (the fates' meanings are rows in it; no table changes, so no epoch bump), the comments in `reportheading.go` 76-116, `debate.js` 207-216, `record.proto` 634-640 and `assemble.go` (the end of `inquiries`), `reportheading.go`, `R/gapacts.go` (`fateActsOf` maps a fate to its section), `R/composedsource.go`, `R/answerssubject.go` 45-60, `record.proto` (fate meanings, `out_of_scope`), `T/report/layout.go`, `assemble.go`, `T/cli/blue/inquiry.go`, `debate.js` 195, every row marked A in the next table, and the generated copies.
- **Read:** `F/README.md` 156 and `F/skills/research-protocol/references/run-directory.md` 34, which describe the report set without these names.

**What seats are told: the sentences that teach the old model.** They are prose, so they compile and their goldens stay green if nobody edits them. Found with:

```bash
git grep -nEi 'declined|declining|deferring|took it up|never ran|never run|did not run|proposes? none|coverage of (the|a) part|part.s coverage|\bcoverage\b|was not run' -- plugins/frank-exchange-of-views scripts/agentgen/src ':!plugins/frank-exchange-of-views/agents' ':!plugins/frank-exchange-of-views/agents-claude' ':!*_test.go' ':!*.golden' ':!*_gen.go' ':!*.pb.go' ':!*/testdata/*'
```

The Open questions rule has its own search, across line breaks, since the pattern above finds none of its sites:

```bash
git grep -lziE 'open[[:space:]]+questions?' -- scripts/agentgen/src plugins/frank-exchange-of-views/skills plugins/frank-exchange-of-views/tools/internal ':!*_test.go' ':!*_gen.go' ':!*/testdata/*'
```

Every sentence it finds that says what the section holds states one rule: what the answers raise and nobody took up.

After this change, no sentence a seat reads may tie `declined` to "not run" or "not taken up", offer deferring as the answer to `out_of_scope`, forbid a proposal this plan asks for, or name recording a coverage as an act.

| PR | Site | Says today | Becomes |
|---|---|---|---|
| A | `record.proto` 633-642, the fates | declined: "did NOT run it"; refuted: "what it found CONTRADICTED the hypothesis" | the §III.2 table; refuted: its one prediction failed (§III.14) |
| A | `record.proto` 492-494, `out_of_scope` | "declined or deferred with why" | declined, with why |
| A | `R/inquirycheck.go` 256, the synthesizer's item | "declined where nothing took it up" | deferred where the question needs it and nothing took it up; declined where it does not, or where another asks it |
| A | `R/inquirycheck.go` 240, `R/passblockers.go` 651, 659 | "declined or deferred with why" | the same test, in the same words |
| A | `R/record.go` 1564, the refusal of a fate with no reason | "why it was not run, or what stopped it" | asks for one of the two reasons to decline, or what stopped it |
| A | `T/cli/seat/help/record.md` 9, 23 | "`declined` only for one you never ran"; out of scope "by declining or deferring" | §III.2 |
| A | `T/cli/seat/help/check.md` 7, 9 | "by declining or deferring it with why" | declining only; adds the limit as something to judge |
| A | `T/cli/blue/inquiry.go` 34, 179; `R/inquiry.go` 23, 129; `T/reportheading/reportheading.go` 90 | "considered, never run" | §III.2 |
| A | `debate.js` 218 `inquiryClause` | a declined inquiry whose reason reports a result is a false entry | it is false only where the question needs it and nothing else asks it |
| A | `debate.js` 226-228 `steelmanClause` | "an approach printed as declined that a section carries" is a defect, and so is "one approach under two fates" | each a defect only where no other hypothesis asks it; a hypothesis declined as asked by another is neither |
| A | `debate.js` 195; `T/report/layout.go` 178-182 | which fates each section holds | §III.2 |
| A | `scripts/agentgen/src/red-lens-logic.md` 17; `F/docs/seat-command-triggers.md` 126 | the fate duty; "declining or deferring" | §III.2 |
| A | the same `red-lens-logic.md` 17; `T/cli/seat/help/check.md` 7, 9 | a clause that failed leaves a `confirmed` fate wanting; nothing says what fate it should have | the fix is to split the hypothesis, not to refute it (§III.14) |
| A | `T/cli/seat/help/propose.md`; `T/cli/blue/inquiry.go` 121, the `--hypothesis` flag's help; `debate.js` 768, 774 and `debate.py` 427-441, the frontier and lane prompts | one inquiry per hypothesis; nothing says one prediction per hypothesis | §III.14 |
| A | `T/cli/seat/help/mint.md` 33 | a fix about a hypothesis is made only by recording its fate again | blue may also propose the pieces and decline the joined one |
| A | `T/cli/seat/help/record.md` 9 | `refuted` "where what it found contradicted it", any clause | refuted where its one prediction failed; one holding several is split (§III.14) |
| A | on Open questions: `debate.js` 782 (synthesis) and 909 (blue-respond, which names the section and says nothing of what it holds); `debate.py` 454; `report_template.md` 35; `scripts/agentgen/src/skills/research-protocol/SKILL.md` 83-84, "Its open questions are what this run left open", which wraps over two lines | what the debate could not resolve, or what the run left open | a question the research took up is never listed there alone: it is a deferred or abandoned hypothesis (§III.15) |
| A | `debate.js` 792; `scripts/agentgen/src/blue-synthesizer.md` 53 | "it proposes none" | it proposes only to split a hypothesis that joins several predictions (§III.14) |
| B | the same two | the row above | it may also propose for a part with no hypothesis or a missing piece, with the reason |
| A | `scripts/agentgen/src/fragments/blue-search.md` 1 | "formulate 3–5 frontier hypotheses" | one prediction each, no number; PR B adds "under a part" |
| B | `debate.js` 768, 790 (907 only names the `Coverage` heading the tool owns, which stays); `blue-synthesizer.md` 41-42; `blue-researcher.md` 41-46, 79-81 | record each part's coverage | gone; hypotheses under each part |
| B | `debate.js` 394 and `R/dispatch.go` 21 (one text, generated), 737-738; `R/passblockers.go` 704-747; `R/sitting.go` 367-368 | a part with no coverage recorded | a part with no hypothesis |
| B | `R/answerssubject.go` 175; `T/cli/seat/verbs.go` 353; `lead-judge.md` 45; `R/record.go` 2007 | "a coverage of the part" as the act that answers | a proposal or a fate under the part |
| B | `record.proto` 1297, `ABOUT_KIND_QUESTION` | an objection to the part's coverage, class `coverage_misstated` | an objection to how the part is covered, or to its place in the question; admits `out_of_scope` |
| B | `record.proto` 319, 500; `question-check.md`, `question-split.md`; `T/cli/blue/question.go` 24-76, `T/cli/lens/question.go` 27; `T/seatprobe/boards.go` 264 | coverage as a recorded word | §III.3 and §III.4 |
| B | `T/cli/seat/help/mint.md` | 11 and 21: "the question part's next coverage" and "a fate, a part or its coverage" as the acts that answer; nothing about a part's wording | a proposal or a changed fate under the part; and a part's wording is not a voice subject, since no act rewrites it |
| B | `R/tombstone.go` 80, 483; `T/terms/terms.json` 976, the tombstone term | a bench bar ends with "the question part's next coverage" | it ends with the next proposal or fate under the part, changed or not, as a bar on a hypothesis does today |

**The table is the known list; the search is the test.** Each PR's author re-runs the search on the final tree, reads every hit in text a seat or a reader sees, and lists in the PR body each hit that stays and why. Line numbers here will have moved.

The Go sites that name the fates share one constant, so the item, the gate and the help pages cannot drift from each other. The enum meaning cannot use it, so a test compares what each shows (§V.2).

**Outside all of these searches:** `blue-lane.md` 3, 9, 43-49, `red-lens-voice.md` 15 and the fragments `blue-search.md`, `lens-audit-and-mint.md` 5, 19 in `scripts/agentgen/src/`; `report_template.md` 37; `F/requirements.json` (the epoch). `T/consistency/consistency.go` 273 and `T/dashboard` read fates only and do not change. A search of `T/capture` found no reader of coverage.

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

**Decided here, reversible:** one part per hypothesis; no re-file act; lateness from the seat, not a field; the part check re-owed only when a fate's word changes; `open_part` and `coverage_misstated` keep their names; the frontier's sitting is held to its list, by blocking items alone; a part whose hypotheses are all declined is set aside, with no act of its own; unfinished hypotheses print under Future research directions; lanes dealt by part; the certification's part counts dropped. Each reason is given where it appears above. Two more:

- **`reason` is reused for lateness**, not a new field: it always says why the act was made. Its readers must skip a proposal's: `InquiriesOf`, so the report rows, the scorecard and the voice lens's list (`R/composedsource.go` 54-70) stay as they are. `fateActsOf` must act on a proposal by its part, not by its reason.
- **Part text prints at the top with no voice audit**, because the only remedy, setting it aside and splitting again, is too heavy for wording. The split check still judges it against the human's question. If parts read badly in the smoke, the fix is an act that rewrites one.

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
| an act that removes or rewrites a part | declining what is under it already says the question does not need it |
| hide a part once set aside | blue could make a hard part disappear with no trace for the reader |
| a stored `late` flag | the event's seat already says it |
| a cap on late hypotheses | blocks the useful ones |

### 11. Migration

One translation in `R/migrate/replay.go`, following the `ReasonlessPartChecks` pattern: written as no event, listed in the manifest.

- **Kept:** every split, every hypothesis (with no part), every fate, every gap, every outcome as it was stamped.
- **Dropped and listed:** each `question cover` record (42 in p247; 43, 11, 21 and 21 in 12-09, 12-15, 12-17 and 12-26) and each part check. A check judged a verdict that no longer exists. A pin naming a dropped event names the record before it.
- **Never done:** linking a hypothesis to a part.

What is lost, stated:

- An archived report prints no Coverage list. The three "not answered here" sentences on p247 are gone from a re-render; its three late parts still show in `run.md`.
- Gaps about parts keep their closes but lose blue's recorded answer: 31, 17 and 34 in the three runs that recorded one.
- **No stamped outcome changes, and the stamp is what every reader is given**: `TerminalVerdict` (`R/liveness.go` 266) derives a word only where the bench recorded none. Two of the five records in the §I table hold a PASS. 12-15 derives VERIFIED before and after.
- **12-26 is accepted residue.** It is stamped QUALIFIED because one part was `not_obtained`. With its covers dropped and no hypothesis linked, deriving it again would say VERIFIED. Nothing shows that word: its report keeps the stamp, the bench's own reason, which says in full what could not be had, and the stored basis naming the part. Guessing links to save the derived word is refused above. The other three ended at their ceiling.
- Re-rendered, abandoned and unfinished hypotheses move to Future research directions. `fateActsOf` reads a fate's section, so which archived gaps such a fate acted on can change: m20, 07d, m29, mersenne and the 11-04 Eiffel run hold gaps about one of the two sections. The every-archive test covers it, in PR A.

**Not established:** whether dropping those answers makes a later act in the 12-09 or 12-17 archive refuse. 12-09 has 13 closes of question gaps. Docketings on gaps about a part: one on 12-09, two on 12-17, two on p247; 12-26 has two gaps about a part and its docketings are not counted. If one refuses, `lostacts.go` is the existing route for listing a dependent loss.

### 12. Three pull requests, in this order

| PR | Whole concept | Value and cost |
|---|---|---|
| **Q. The question has one carrier** (§III.13) | the lead stores the operator's words once; the hook hands them to every seat; the engine's own copy goes | small, no table change. First, because decision 3's split check compares the parts with this text |
| **A. What the question still needs is future research** | `abandoned`, `proposed` and `underway` move section; the meanings of deferred, abandoned and declined; the `out_of_scope` answer; `INQUIRY_SECTIONS`, help, terms, template; one prediction per hypothesis (§III.14); the empty sections and the Risk matrix (§III.15) | all ten abandoned hypotheses I read, in the Eiffel and great wall runs, were real unanswered questions printed as "alternatives". Small, no table change. Rests on decision 1 |
| **B. The parts drive the research** | everything else | large. It cannot be cut further: without the derived answer the outcome is wrong, and without the link there is nothing to derive from |

**PR A's tests** are the ones in §V.2 on what `declined` means, plus: abandoned, proposed and underway print under Future research directions, labelled "Why"; and the every-archive test, since `requireInquiryAnswers` runs in migrate too and reads the section a fate prints under. PR A's text says "another hypothesis asks it" and nothing about parts, since no hypothesis has one yet.

In PR B build in this order: frontier gate; link, view and verdict; answers, turns and tombstones; items and delivery; report; prompts and constitutions; migrate; fuzz and simulator.

### 13. The operator's question has one carrier (#2026)

**The defect.** The lead types the question twice by hand: into `setup --topic`, and into the Workflow's `topic` argument, which `debate.js` puts in every prompt. In the 2026-12-15 doctree run the first copy lost four phrases and the second was the text `see inputs/run-config.json`, in all 43 dispatches. In p247 the lead added a sentence of its own about staged files. The split check of §III.4 would then compare the parts with something the human did not write.

**The change**

- **One stored copy: `topic` in `inputs/run-config.json`**, where setup already writes it and the record already reads it strictly (`ReadRunConfig`). No event, no new key, no epoch bump, nothing to migrate.
- **The hook hands it to every seat at dispatch**, lanes included: today's prompts give it to every seat, so nobody loses it. It is a second entry on `SubagentStart`, because each hook on that event has the 10,000-character cap to itself. Tested 2026-12-30 on client 2.1.358: two entries, and then three, of over 8,800 characters each reached one subagent whole. So it takes nothing from the seat's work list, where a 4,770-character question would take half.
  - **The second entry runs the same binary with an argument**, `feov-subagentstart -deliver question`, as gray-area's `-phase fast` does. The writer gets a phase that opens no sitting, prints the question and marks it handed to that agent, so a dispatch still writes one `sitting_open`. Its failures have a stage of their own, a missing writer and a panic included, so a work list delivered well cannot clear a question that failed, nor the reverse. The entries now end together on every dispatch and share one `failures.json`, which `shared/hookfailures` guards inside one process only: PR Q checks that its merge survives two writers, and fixes it if not. It gives nothing to an agent that is not a seat of the run (below). A missing binary goes to `fetch-bin.sh` as for every entry.
  - **`scripts/fetchbingen` refuses a second synchronous hook on an event today** (`guardProblems`, 237-249), to keep two blocking processes from answering one event. `SubagentStart` gets a stated limit of two, three from PR B (§III.6), with the reason beside it: the cap is per hook, so two deliveries cannot be folded into one. Every other event keeps one. Its test (`main_test.go` 156) gains both cases.
- **A seat its dispatch handed no question gets it after its first tool call.** A run resumed after a stop fires no `SubagentStart` (#1111), and a dispatch hook can fail. The mark above is a small file of its own per agent, beside the delivery files, so it cannot race the work list's. `nextItem` (`T/hookcmd/post.go`) already runs after every call of every seat: where the agent has no mark, that call hands the question alone and marks it, and the work, or the report text, starts on the next call. So the two never share one cap. This step does not wait for the seat's id, so a lane that has not registered is covered. It is how a resumed seat gets its work list today (`WriteNextItem`, `T/sittingwrite/next.go`), and no seat has to look anything up. 
  - **A failed question never holds the work for more than one call.** A call that says the question could not be read sets the mark too, so the work starts on the next call. Where the mark cannot be created, the call hands the work and not the question, and the failure is reported to the operator: without a mark a second call looks like the first, and the question would repeat for ever.
  - **Only a seat of the run is handed it, or marked**, on both routes: an agent whose type is on the run's roster, lanes included, or one the record binds to a seat. Belonging to the lead's session is not enough. The operator may go on working in that session, and its Explore or general-purpose agents would each be handed the question; today they get nothing only because both deliveries look up the seat first.
  - **A text that was never handed is never marked.** At dispatch the writer prints first and marks second. On the first-call route the exclusive create comes first, so a write that then fails removes the mark.
  - **Two calls returning together** share the mark by creating it exclusively: one hands the question and the other goes on to the work.
  - **At dispatch on Claude, `-phase open` never prints the question**; the second entry does. The `-engine antigravity` flag, which only `debate.py` passes there, tells them apart.
- **On Antigravity** no hook fires at dispatch. `debate.py` already runs the sitting writer and puts what it returns in the prompt, so the writer returns the question ahead of the work and sets the same mark, which keeps the first call from handing it twice. One function renders it for both.
- **`debate.js` and `debate.py` take no `topic`.** Their prompts say "the question this run was asked, which is handed to you", and name no moment, since a resumed seat gets it one call later. The progress line prints the run directory. The seat probe and `SKILL.md` step 3 drop the argument.
- **The lead stops editing it.** `SKILL.md` no longer lists the topic among the lead's judgement calls. It says: the operator's words, whole, with the flags taken off and nothing else changed. Its command template captures them in a quoted heredoc, as the verb's help does: in the double quotes it shows today, the shell would run a backtick or a `$` in the question. `--topic`'s help says the same, and setup refuses a run without one, where today it stores "(topic not stated)".
- **Staged files are listed, not written into the question.** The one honest reason p247's lead had to add words was to say where files were staged. The delivery lists the top-level entries of `inputs/` beyond the files setup, capture and `feov-migrate` write, named by the constants that write them and never by a second list (most are string literals today, so PR Q makes them constants the writer can import), one line each, a directory with its count of files, 20 lines at most and the number left out stated. The list comes after the question and gives way first, so it never costs a character of a question that fits.
- **Over the budget** the delivery holds the start of the question, says in a field how many characters were left out, and names the seat's own `question` view. That view holds the question whole and the list of staged files above the parts, in both its forms: the printed page and `--json`, whose `QuestionJSON` (`R/questionpart.go` 452) holds only `parts` today. The longest archived question is 4,770 characters.
- **Unreadable is said, never blank**: a run whose settings are missing, cannot be read or hold no question (`ReadRunConfig` answers nil and no error for a missing file) gives each seat the reason, as an unreadable work list does today.
- **The title is the synthesizer's.** The H1 is no longer the topic with a suffix. It is a title in the subject's terms that says what the report is about. `heading()` (`T/report/assemble.go` 496) still cuts a title over 80 characters for display, and prints the whole of it beneath. That line is labelled `**Question:**` today, which would call blue's title the operator's question. It becomes `**Full title:**` (`layout.go` 123, 143, 161-164), and the row's heading and the comments at `layout.go` 554 and `basis.go` 11 follow.
- **`run.md` prints the question whole**, above the table of parts, so a reader can compare the two. It prints for a record with no parts too, and as a block quote with its markup escaped, so a `## ` line in it adds no heading. A run whose settings are missing or unreadable still assembles, with the reason in the question's place. An archived run stored as "(topic not stated)" prints those words: accepted. `report.md` does not: from PR B it opens with the parts, which red has checked against it. Between PR Q and PR B it shows neither, which PR Q's body says, and no release is cut between the two.

**Not proved by any gate: that the lead's copy equals what the operator typed.** Setup sees only the copy. A hook that captured the operator's message would not settle it, since a question may be agreed over several messages. §V.9 compares the two. If the lead still rewrites, setup compares its copy with the lead's own transcript and warns.

**Sites**, found with `git grep -nE '\btopic\b|\bTopic\b' -- plugins scripts docs README.md` (the generated agents, the goldens and unrelated senses of the word left out):

| Site | Change |
|---|---|
| `debate.js` 51, 59-60, 140, 721, 735, 768-781, the H1 rule in the synthesis prompt, 890, 898, 904, 912, 1126, 1150 | no `topic` |
| `debate.py` 23, 30-32, 413-415, 428, 441, 453, 476, 510, 527, 544, 555 | the same |
| `T/seatclass/seatclass.go` 42-53 | **silent if missed:** three rows recognise a seat by "Red chair, topic", "Blue response, topic" and "Adjudication, topic". The new prompt heads get rows of their own; these stay for archived transcripts. `heads_bind_test.go` reads only `debate.js`'s goldens, so `debate.py`'s heads get their own case |
| `F/.claude-plugin/hooks.json`, `T/hookcmd`, `T/sittinghook`, `T/sittingwrite` | the new entry and its text |
| `T/debatejs/debatejs.go` 221, 458; `T/seatprobe/production.go` 126 | the probe writes the question to its run's settings |
| `T/setup/run.go` 28, 76-81, 305; `T/cli/setup.go` 77; `T/flags/names.go` 289 | refuse a run with no question; help text |
| `F/skills/research/SKILL.md` steps 1 to 3 | above |
| `T/cli/seat/verbs.go` 318, `T/view/view.go` `questionMD`, `T/report/docs.go`, `layout.go` (the coverage row of `run.md`) | the question above the parts |
| `T/cost/cost.go` 240, `T/dashboard/model.go` and `render.go`, `T/record/runconfig.go`, `scripts/universe.sh` | *(no change: each reads or passes the one copy)*; the comment in `cost.go` is reworded |
| `scripts/agentgen/src/blue-frontier.md`, `blue-lane.md`, `blue-researcher.md`, `blue-synthesizer.md`, line 3 of each | "the invoker feeds the topic" becomes the prompt's own words, the question handed to the seat, with no moment named. The generated agents follow |
| `T/hookcmd/post.go` `nextItem`, `T/sittingwrite/next.go`, `T/cli/subagenthooks_test.go` and `anytooldelivery_test.go` 70 (`shippedHookCommand` assumes one command an event) | the first-call route; the second entry, and in PR B the third |
| `F/hooks/README.md` 154; `T/cli/seat/verbs.go` 300 and 338-339 (`workPage`) | "a lane is handed nothing here", and "the frontier and the synthesizer are handed nothing while their queue is empty": every seat is handed the question. PR B changes them again for §III.6 |
| `R/questionpart.go` 452-464; `T/view/view.go` 748 `questionMD` | the question and the staged files in `QuestionJSON`; the printed page returns early with no part today, and the question prints above that return |
| `T/sittingwrite/delivery.go` 64-66, `F/hooks/README.md` 134-154 | report text arrives "the first after your first call": one call later for a seat handed the question on that call |
| `scripts/universetest/universe_test.go` 66, 714; the comments at `T/report/assemble.go` 470-487 and `docs.go` 410 | a stub that passes `topic`; the title described as the question; the comments on one hook per event at `T/hookcmd/hookcmd.go` 89-94, `post.go` 60-80, `F/tools/cmd/feov-subagentstart/main.go` and `shared/hookfailures/failures.go` 312 |
| `scripts/fetchbingen/main.go` 237-249, its success line in `runIn`, and its test | the limit on `SubagentStart`: two in PR Q, three in PR B |
| `T/report/docs_test.go`, `assemble_cite_test.go` 311, `layoutview_test.go` | assert `**Question:**` on a long title |
| `F/tools/devcmd/seatprobe/main.go` 502-521 | the probe loads no plugin hooks, so it renders the same delivery into the prompt with the shared function |
| Simulator goldens for every prompt, `heads_bind_test.go`, dashboard and setup tests, `devcmd/enginegen/py_test.go`, `integration/surface/`, `releasegate/fuzz/` | the tests that pass or expect a topic. `hooks.json` changes, so the PR's fuzz runs the hook invocation test |

### 14. One prediction per hypothesis (#2039)

**The defect.** In the doctree run 9 of 13 hypotheses read "refuted", and each of the nine reasons says part of it held. Every one of the nine joined several predictions, and a fate has only `confirmed` and `refuted` for one that ran.

**The change is text; no new fate.**

- **At the proposal:** a hypothesis makes one prediction that could turn out true or false by itself. A second prediction is a second hypothesis. This stands on the proposal's help page and in the prompts of the frontier and the lanes. The synthesizer and blue-respond read the same page when they propose. The synthesizer is forbidden to propose today, so PR A lifts that for a split, in its prompt and its constitution.
- **At the fate:** where one that joins several predictions has run and they came out differently, blue proposes each as its own hypothesis, records each fate, and declines the joined one as asked piece by piece, which §III.2 already allows. Where this answers a gap about the joined hypothesis, the declining fate names the gap; the new proposals cannot, since a proposal answers a gap about its own part, so from PR B they carry a reason instead. The proposal page says so. `refuted` then means its one prediction failed.
- **At the check:** the logic lens still judges every clause. Where one failed and another held, its gap asks for the split, never for the word `refuted`.
- **No tool check for a joined hypothesis.** It would be a pattern over prose.
- **An untested clause is not a contradiction.** It becomes a hypothesis of its own: deferred where the question needs it, declined where it does not.

A new fate such as `mixed` was weighed. It keeps joined hypotheses, and under §III.3 the tool could not say which half of the part was answered.

### 15. Sections with nothing in them (#2038)

The two inquiry sections keep a heading and a sentence when empty; the Risk matrix does not print when empty. Picked by gblock 2026-12-26. Each sentence must be true of what the tool reads, which is hypotheses and never the body's prose:

| Section, when it holds no row | Says today | Will say |
|---|---|---|
| Research areas | No approach was put forward or pursued. | No question is listed separately here. |
| Future research directions | No approach was kept for later research. | No question taken up here was kept for later research. |
| Alternatives considered | No approach was weighed and set aside. | No question taken up here was set aside. |
| Risk matrix | a header, a row "(no open gaps)" and a footer | nothing: no heading, no table. Its layout row (`T/report/layout.go` 171-174), which two seats' definitions print, says so |

- **Each says only that its own list is empty, never that the work is complete.** A part can read "not answered here" because of an open gap while Future research directions is empty, and an archived report can answer its question with no hypothesis on the record. The sentences are true in both, so a record with no hypothesis needs no wording of its own. "Taken up here" keeps them true beside a full Open questions section, which holds only what nobody took up, and beside a body that weighs options.
- **"Approach" becomes "question"** because the doctree report did set approaches aside, in its own text. Its sentence was false for a reader and true for the tool.
- **`## Open questions` and Future research directions no longer compete.** The doctree report listed seven unanswered questions in the first and said "none" in the second. The rule: a question the research took up lives on the record, as a deferred or abandoned hypothesis, and prints under Future research directions. Open questions holds what the answers raise and nobody took up. The synthesizer is told so, and the logic lens's existing check of the parts catches a needed question left only there.
- **The Risk matrix's name stays refused as a heading in blue's text**, empty or not, so blue cannot fill the gap with a matrix of its own (`TOOL_COMPOSED`, `debate.js` 203; `T/report/layout.go`).
- **Silent if missed:** anything that finds a section by its heading. The documents' tables of contents, the composed-section reader (`T/report/layout.go`), `R/composedsource.go`, the fuzz, which requires the heading (`releasegate/fuzz/fuzz_test.go` 8730) and selects it by name (8761), `TestRiskMatrixFromBoard` (`T/report/assemble_test.go` 78) and a gap minted about it (`T/cli/mintabout_test.go` 37, 59) each get a case with no open gap.

## IV. Risk & Mitigation

| # | Risk | L × I × cost to fix | Mitigation |
|---|---|---|---|
| 1 | Blue writes one broad hypothesis per part, so parts read "not answered" when mostly answered | high × high × low | §III.3 rules; the lens's fate check; the smoke measures it |
| 2 | A side idea is deferred, turning a good answer QUALIFIED | medium × medium × low | decision 1; the fate's own help text; the fate check |
| 3 | A silent site in §III.9 is missed | medium × high × medium | each row of that table gets a test that fails when the site is reverted |
| 4 | The frontier gate wedges the opening sitting | low × high × low | built first, with its own test; the engine re-sits, then stops with a named reason |
| 5 | Archived acts refuse after covers are dropped | medium × medium × medium | the every-archive test; `lostacts.go` |
| 6 | The logic lens slows down | medium × low × low | 5 part checks on p247 under this rule (its five original parts, linked by hand; proposing missing pieces would add some), against 10 recorded over eight parts; items carry the text |
| 7 | The line numbers and rows here predate #2087 | high × low × low | re-read `debate.js` and `sittingwrite`, and re-run the §III.9 searches, before starting |
| 8 | The fuzz stops reaching QUALIFIED and stays green | medium × high × low | the drive leaves one hypothesis deferred; `sweeptally` requires at least one run of each part state |
| 9 | Blue sets a hard part aside, or declines the hard hypothesis under one, to reach VERIFIED | low × high × low | the part check counts a declined hypothesis as absent; the split check is owed again and lists it with blue's reasons; the report still shows it |
| 10 | The lead still rewrites the question | medium × high × low | `SKILL.md` says what may change; staged files are listed by the tool; the smoke compares the bytes; the next step is named in §III.13 |
| 11 | The question's hook entry fails, or a resumed seat fires none, and the seat sits without it | medium × high × low | the seat's first call hands it (§III.13); tests for a resumed seat and lane; a test runs the installed `hooks.json` entry |
| 12 | One prediction each makes many more hypotheses, and each needs a check | medium × medium × low | the smoke counts them against p247's 6 and reads the logic lens's time |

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
   - one row per line of the §III.3 table: the answer, the verdict, and that the reason prints in the place the table names;
   - a frontier sat again after recording three parts adds none it already holds; with no part on the record, neither engine dispatches a lane;
   - a fate with the same word, a new reason and no named gap still gives the raiser its turn; `inquiry record --as proposed` needs no part and keeps its reason;
   - each row of the §III.4 defect table, from mint through blue's answer and the close to a standing split check and an outcome. The logic lens's envelope is admitted right after its mint, and also when another lens mints about the question while logic is sitting. The added and bent rows start from a hypothesis already confirmed;
   - the text of the `declined` meaning, the synthesizer's item, the gate message, `record` and `check` pages each states both reasons to decline and the limit, asserted on what the seat is shown;
   - a hypothesis moved to another part, and a broad one replaced by narrower ones, are each declined, checked and pass;
   - a part with one confirmed and one declined hypothesis: its item marks the declined one as not counting;
   - the same question under two parts is two hypotheses; decline and re-propose under another part writes a new one; an identical retry writes nothing and reports the current fate;
   - another lens's gap closed, regraded or ruled by the bench after logic sat readies logic, for a part and for the split;
   - migrate admits a late part with neither a gap nor a reason;
   - re-recording the same fate keeps the part check; a changed word, a new hypothesis or a gap reopens it;
   - a proposal and a fate each answer a gap about their part, ready its raiser and end its tombstone;
   - `question check` with neither or both of `--id` and `--whole` is refused; a new part reopens the split check;
   - a late proposal with no gap and no reason is refused; its reason never appears in `report.md`;
   - oversized, each of the lanes' list, the part item and the split item keeps the whole `additionalContext` within `DeliveryBudget` and names every id it leaves off;
   - a frontier with no split, or with a part that has no hypothesis, or that never registers, cannot finish;
   - PR Q: every seat class, lanes included, is handed the stored question byte for byte on both engines; a question over the budget is cut, says so, and is whole in the `question` view; unreadable settings say so; no prompt of either engine holds the question; setup refuses an empty one; every prompt head of both engines still resolves to its seat; one dispatch through the installed `hooks.json` writes one `sitting_open` and gives two contexts; a failed question delivery is reported while the work list succeeds, and the reverse, and a panic in either; a writer that fails before or after its mark leaves the question to be handed on the next call; two entries failing at once are both on the failure record; a seat with no `SubagentStart` is handed the question whole on its first call and its work on the second, for a seat its configuration names, a lane, and a lens whose queue opens with report text; a seat handed it at dispatch is not handed it again; settings that are missing, malformed or hold no question say so on the first call and the second call hands the work, and where the mark cannot be created the first call hands the work; an agent of another configuration in the lead session of a live run is handed nothing at dispatch and nothing after a call; two calls at once hand the question once; the question appears once in a dispatch; a question with a backtick, a `$` and a `## ` line is stored and printed as typed; a 4,770-character question beside a tree of 300 staged files arrives whole, with the list cut and counted; the `question` view holds question and list in both forms; a title over 80 characters is never labelled the question;
   - PR A: with no open gap `report.md` has no Risk matrix, and with one it has; each empty-section sentence, read beside a full `## Open questions` and a body that weighs options, and beside the Coverage list once PR B adds it, for every §III.3 row that leaves a section empty, and with no hypothesis at all; the rendered synthesizer prompt and constitution both allow a split and neither says it proposes none; the proposal page, the fate page, the check page and both engines' prompts state one prediction per hypothesis, asserted on what the seat is shown;
   - PR B: a lane with no `SubagentStart`, before and after it registers, and a re-sat frontier with none, are each handed the parts and hypotheses with their ids, once, on the call after the question; a re-sat frontier dispatched through the installed `hooks.json`, with an oversized list and an open part, gets three responses, each whole one within `DeliveryBudget`, with every part id among them; a frontier's first sitting is never handed its own first part back; a frontier with no `SubagentStart` that never registers still stops the run before a lane; on Antigravity the open call prints question, list and work in that order and the first call repeats none;
   - each limit appears once in `report.md`; a record with no links prints no Coverage list and says so in `run.md`.
3. **Simulator:** `node --test plugins/frank-exchange-of-views/tests/simulator/*.test.mjs` → `fail 0`. Re-armed by `debate.js` or a prompt.
4. **All local gates:** `go -C scripts run ./check` → `0 failed`; read the count. Re-armed by any edit.
5. **Seat-facing text:** the "What seats are told" search (§III.9) on the final tree, every remaining hit read and accounted for in the PR body. Re-armed by any edit to a prompt, help page, item, refusal or enum meaning.
6. **Protocol trailers, after committing:** `go -C scripts run ./rulesweep -base origin/main` → OK.
7. **Release fuzz: CI only, never locally.** The four `release-fuzz` parts and `release-fuzz-tally` are green on the PR's final head, not skipped.
8. **Real archives:** `go -C plugins/frank-exchange-of-views/tools test -count=1 ./internal/record/migrate/` → zero refusals over every archive. A new test on 12-09, 12-15, 12-17 and 12-26 asserts that the manifest lists 43, 11, 21 and 21 dropped covers, that no hypothesis has a part, that each stamped outcome is unchanged and is what `TerminalVerdict` answers, and that 12-26's `report.md` and `run.md` still say QUALIFIED with the bench's reason. Then open the re-rendered `report.md` and `run.md` of 12-09 and read them.
9. **Real run, the driveable check.** The p247 question, chosen because part of its sources could not be reached:
   ```bash
   export WORKDIR=~/.claude/scratch/universe-parts SMOKE=0 BULK=haiku JUDGMENT=haiku LANES=2
   git worktree add --detach "$WORKDIR/subject" origin/main
   scripts/universe.sh build
   scripts/universe.sh run "<p247's question, from its prompt-*.txt, followed by: The repository is checked out at ../subject.>" --k-max 2
   ```
   These are smoke's own models and limit with two lanes instead of one, because one lane never exercises the dealing of parts; `universe.sh` refuses two lanes under `SMOKE=1`. Before trusting it, search the installed copy for a phrase from this change. Then, on the record opened read-only:

   | Look for | Expect | p247 |
   |---|---|---|
   | hypotheses with no part | 0 | all 6 |
   | first part's event before the first hypothesis | yes | no |
   | parts `in_part` with one hypothesis confirmed or refuted, one deferred or abandoned, and no open material gap about the part | at least 1, its missing row under Future research directions | could not be said |
   | parts not `answered` whose reason is missing from the place §III.3 names | 0 | parts 1, 2, 4 and 5 could not be read this way |
   | `open_part`, `unchecked_part` or `unchecked_split` in the last stored plan, whose owner has sat since and is not ready | 0 | not measured |
   | parts set aside | each read: was it really not asked? | could not be said |
   | parts reading `not_answered` that `report.md` answers | 0, by reading each one | parts 4 and 5, on the hand assignment |
   | late parts | fewer than 3, each with a reason | 3 |
   | gaps about parts | fewer than 15 | 15 |
   | one limit stated twice in `report.md` | no | yes |
   | a standing check of the split | yes | none existed |
   | `run-config.json`'s `topic` against the universe's `prompt-*.txt`, flags off | identical | the lead added a sentence |
   | seats whose transcript holds the question whole at dispatch | all | all, through the engine's copy |
   | lanes whose transcript holds the opening list whole at dispatch | both | not handed |
   | hypotheses, and refuted ones whose reason says part held | read each; the second is 0 | 6; not counted |
   | the report's title | names the subject, is not the question | the question |

   A smoke is smaller than p247 and may use a cheaper model, so the two count rows are a sign, not a proof. If the smoke leaves no such part, criterion 6 is not shown: run it again on a question with a source known to be unreachable.
10. **Elicit** the frontier and the logic lens after the smoke if either misread its duty (`/gray-area:elicitation-testing`).
11. **Auditor gate**, before building: `/prosthetic-conscience:plan-audit plans/question-drives-research.md`, to a second consecutive PASS.
