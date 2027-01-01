# The tool stops detecting impasse: `k` and `kMax` go, the sitting limit stays

**Status:** draft for review, 2027-01-01. Nothing is built. Seventeen rulings settle the design
(§III.0). Phase 0 measures and ends in a stop: its figures go to the owner, and Phase 1 starts on
the owner's word (ruling 11). The auditor gate runs on this text before Phase 0 starts (§V 11).

**Origin.** gblock, 2026-12-25, on the run terms: "The intent of the caps was to make sure we did
not get stuck in infinite loops and to prevent an infinite stream of trivial findings. Neither
appears to be a problem. Perhaps the caps are valueless complexity." Then, 2026-12-26: "Let's find
out what dropping all three does and whether it affects quality." The experiment and the gate study
that followed are the evidence in §I; this plan is the removal he asked to see planned. He ruled
on its design on 2026-12-31 and 2027-01-01; §III.0 records the seventeen rulings in this plan's
words.

## I. Summary & Goals

### Objective

A run has three terms. `k` and `kMax` bound the exchanges on ONE gap: at `k` stalled exchanges, or
`kMax` exchanges in all, the tool declares the gap at **impasse** and dockets it for the bench.
`maxEpochs` bounds the chair's sittings in the whole run. This plan deletes `k`, `kMax` and impasse,
with everything that exists only to serve them, and keeps `maxEpochs`.

The term that stays takes over the one job the counts had. Where the limit leaves no exchange to be
had on an open material gap, the tool dockets it, each party files its closing, and the bench rules
it at the exit: for the author, which closes the gap, or for the raiser, which leaves it open and
upheld. The bench remands a gap once, whatever brought the gap before it. `--smoke` stays short by a
low sitting limit.

### What the measurements say

Six engine runs measured between 2026-12-26 and 2026-12-27 (one on a large model at the shipped
terms; five on the smoke model: two at the shipped terms, two with `k` and `kMax` at 1000 and 36
sittings, one with only `kMax` lifted):

- **Impasse fired once in six runs**, in the run that kept `k`: one voice gap, docketed at sitting
  32 and closed by its own lens in the same sitting, with no ruling.
- **Lifting the two terms changed no outcome.** Every smoke-model run ended at its sitting limit.
  The large-model run ended QUALIFIED at sitting 10 with no docketing of any cause.
- **What the two terms bound is rare.** Of 1,403 gate-holding gap-sittings in the five smoke-model
  runs, 39 (3%) were gaps carried four sittings or more, and 19 of those were one gap. The gate was
  held by gaps raised in the last sitting (51%) and gaps in their ordinary two-to-three sitting life
  (46%).
- **The loop that does occur is invisible to them.** Runs that do not converge close a gap and mint
  a new one on the repaired sentence. No per-gap count sees that; the sitting limit is the only term
  that ended any of the five.
- **A run that ends at the limit ends over gaps nobody ruled.** Each of the five ended with material
  gaps open. The final plans of the measured runs hold 1 to 9 of them (the experiment's figure,
  re-read in Phase 0); the final stored plans of the eight archived runs that ended at the limit
  hold 1 to 5 `material_gap` blockers (read from `run-archive/` for this plan, census heading 9).

The counter-evidence, stated because it bounds the claim: impasse fires routinely when `kMax` is 2.
Thirteen archived runs hold 33 impasse docketings, and none of the three archives run at `kMax` 6
is among them: at the smoke term impasse is what brings a gap to the bench at all. The claim is not
that impasse never fires; it is that at the shipped terms it decides nothing, and at the smoke terms
it is the test harness's way of reaching the bench, which the limit's docket and a low limit
replace (§III.0, rulings 2 and 3).

### Success criteria

1. `feov-record setup` takes no `--k` and no `--k-max`; `run-config.json` holds neither key; a
   config that states either is refused by the strict decode.
2. The words `impasse`, `k-max` and `kMax` appear in no agent definition, help page, term, prompt or
   refusal: the searches §V 4 lists as returning nothing return nothing outside `run-archive/`,
   `plans/` and migrate's translation.
3. A material gap reaches the bench by a party's proposal, by grade movement or by the docket the
   epoch limit writes, and by no count. A run that ends at its limit ends CEILING, as it does today,
   and no material gap is open at the end of such a run without a bench ruling on a docketing of
   it. A gap the limit docketed ends closed for its author, closed by its raiser's own close in the
   epoch that holds blue out, or open and upheld; a gap that a grade-movement docketing or a
   proposal holds is ruled on that alone (rulings 6 and 12).
4. The bench remands a gap once: a second remand of a gap is refused whatever led to the first, and
   a remand at the exit is refused as it is today.
5. `--smoke` states a sitting limit and no per-gap term. A smoke run that ends at its limit over a
   material gap the limit dockets reaches that docketing, both parties' closings and a bench ruling,
   which lands for whichever side the bench names; one that passes before its limit reaches none of
   the three and is not a failure (§V 8).
6. The release fuzz passes all four parts and the tally on the final head, inside its present time
   budget. Every tally census heading 11 keeps or re-keys is still gated and reached, and the gate
   tables lose the three keys it deletes and no other, and gain the one it adds (§V 6).
7. Every archive in `run-archive/` migrates and replays; the residue (§III.5) is stated per run.
8. Net deletion by the counting rule in "Value case": one docketing cause replaces one, one route
   keeps its name under a new predicate, and no field, flag, table or route is added. The board's
   line (ruling 10) is the one addition, and it is outside that count: a block of one renderer
   that reads rows the record holds, and its test. §V 13 is the count.
9. Every text that tells a seat or a reader what a run that ended at its limit means is restated, or
   is unchanged with the reason it stays true both of a run whose open material gaps the bench
   upheld and of one whose every gap the bench closed (census heading 10; §III.3; §V 9). Every text
   that says how a run ends, how a gap reaches the bench, or what a party or the bench may do at a
   docketing is restated, or is unchanged with the reason it holds at an `epoch_limit` docketing
   (census heading 14; §III.3; §V 9).
10. On the board in `docket.md`, an open gap's block holds one line for each ruling of the bench's
    on that gap, built from the ruling's own row, and a gap with no ruling holds none; `report.md`
    holds no such line (ruling 10; §III.2; §V 2o).

### Value case

What it deletes, beyond two flags (census headings 1 and 2):

- the two `Params` fields, the stall and movement bookkeeping that feeds only them, and `impasseOf`;
- one gap route (`routeRedocket`) and the lens-first deferral's dependence on "would this audit
  bring the gap to its limits" (`lensGoesFirst`, `auditSpent`);
- the remand rule's exception ("counted only where ruled at impasse", `countedRemands`): every
  remand counts, and the rule is one sentence;
- the raiser's text road at a tool-written docketing, which the bench applies only where a lens
  sits afterwards (ruling 4);
- the `docket-order` capture audit, which counts only impasse docketings;
- about ten help paragraphs, three term definitions' clauses, the bench's and chair's constitution
  paragraphs on the run's terms, and the glossary line every seat carries.

What it changes in place rather than deletes: the docketing cause `epoch_limit` takes the place of
`impasse` in the enum, the route `routeDocket` keeps its name and takes the limit as its predicate,
and the author's closing word is keyed on the new cause. The dispatch already dockets at the final
sitting, readies both closings there and has the terminal bench rule at the exit (§II, "The limit
today"); ruling 2 changes which gaps take that road, and adds no sitting, seat or occasion.

What ruling 2 buys: a run that ends at its limit carries the bench's written opinion on each
material gap the limit docketed, where today it lists them open with nobody's judgement of which
hold. The opinion is read in `judgments.md` and `debate.md`; in `report.md` a gap ruled for its
author is closed and gone from the risk matrix, and a gap the bench upheld keeps its row; on the
board in `docket.md` the upheld gap's block names the ruling (ruling 10; §III.2, "Where an upheld
gap is read"). A gap another docketing or a proposal holds at the limit is the exception (ruling
6). What it costs is in §IV R8, R9 and R11, is measured in Phase 0, and goes to the owner before
Phase 1 starts (ruling 11).

It also makes four open issues moot, each a defect IN the mechanism: #994 (a blue proof does not
count as progress, so the gap impasses), #1016 (headless seats keep a one-epoch impasse lag), and
the exchange-counting halves of #1124 and #1462.

The naive version is to leave it: zero cost, and the mechanism keeps deciding nothing at the shipped
terms while four issues stay open against it and every seat reads its vocabulary. The cost of
removal is real and is mostly not in the product: the fuzz sweep's run time and several of its gates
rest on `k=1, kMax=2` (§IV R1), 87 test files use an impasse docketing as their generic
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
- **Names.** The term this plan keeps is the **epoch limit** in the code and in every seat-facing
  text (`maxEpochs`, `--max-epochs`, `max_epochs`), and the chair sitting that opens the last epoch
  is the **final sitting** (`final_sitting` on the plan). "Sitting limit" in this document's title
  and prose is the same term in the origin's words; no seat-facing text gains it, because
  `sitting_limit` is a reserved, retired event type of another sense (`record.proto:310-313`,
  `:818`; `migrate/entries.go:35-40`).

### The limit today

Read on the tree of 7e8885846, which is main as this plan's branch holds it; paths under
`tools/internal/record/` unless prefixed. This is what rulings 1, 2 and 5 extend.

- **Two sittings are special.** The final sitting opens epoch `maxEpochs` (`isFinalEpoch`,
  `dispatch.go:930`). The sitting before it holds blue out, so a lens sits after every act of
  blue's (`blueHeldOut`, `:937`).
- **The final sitting's plan routes every gap as any plan does** (`dispatch.go:546-640`), then keeps
  only the parties that owe a closing on a docketed gap and sets `epoch_limit_reached` and `ceiling`
  when anybody was ready (`:887-901`). A gap at impasse there is docketed like any other and its
  parties sit for their closings alone (`:881-883`, "red gets its closing at a final-sitting
  docketing"). A material gap below its counts is not docketed: its parties are not dispatched and
  it stays open, a `material_gap` blocker on the last plan.
- **`closing_owed`** is the gate's blocker for a closing a party owes on a docketed gap
  (`passblockers.go:42`, `closingowed.go:13-19`); the plan relays it and the engine dispatches the
  owing seats, lenses in parallel and then blue, before it breaks for the limit (`debate.js:882`,
  `:964-971`, `:1058-1061`). Those sittings admit a closing and nothing else
  (`requireClosingsOnlySitting`, `actjudge.go:50-80`), and a motion other than a petition filed at
  the final sitting is refused (`HeardInTime`, `dispatch.go:965-988`), so a party cannot propose
  there.
- **The terminal bench sitting** fires on the last plan's `docketed` blockers and bench-ruled
  motions (`debate.js:1129-1133`). Its register dockets every standing proposal
  (`record.go:309-313`); it is convened on every standing docketing (`benchsitting.go:125-134`) and
  rules them in the order written, the docket's first before the next (`:60-98`).
- **Two answers are already refused there** (`requireSitsAfter`, `sitsafter.go:93-129`): a remand,
  because the gap's parties do not both sit afterwards, and a ruling for the raiser that applies its
  text, because no lens sits afterwards to audit it. The same rule binds a dispatched bench sitting
  that is too late for the sitting its answer needs: under a limit of N an applied text lands only
  where the bench rules by epoch N−2, and a remand of a gap blue authors by epoch N−3.
- **Outcomes** are derived (`verdict.go:48-52`, `:129-150`): HALTED, VERIFIED or QUALIFIED on the
  chair's PASS, and CEILING where the last plan says `epoch_limit_reached` or the terminal bench
  ruled what the limit left it (`epochLimitHeldTheBench`, `dispatch.go:1008-1053`): a run at its
  limit ends CEILING however the bench rules. UNVERIFIED is the one asserted word.
- **One ending is a sitting early** (`dispatch.go:867-877`): where held-out blue is the only party
  the board readies, nobody is dispatched and the run ends CEILING before its final sitting opens.
  A docketing that stands in that epoch changes it: blue is readied for its closing alone and the
  run is not at its limit there (`:863-866`). A lens's sitting in that epoch is an ordinary one
  (`actjudge.go:50-80` holds blue alone to its closings there).
- **A remand's exchange that waits on held-out blue is not had** (`dispatch.go:609-638`). In the
  epoch that holds blue out, a remanded gap whose one more exchange begins with blue's act is left
  off `remand_owed` (`:612-616`; the fill at `:912-922`), its `why` line says "that exchange cannot
  be had before the run ends" (`remandWaitsOnHeldBlue`, `:947-948`; the arms at `:623-624` and
  `:629-630`), and the gap stays open and holds the PASS. A change that names no gap can ready that
  gap's raiser in the same epoch: the lens sits its turn on the change, which answers no remand
  (`:623-624`). A remand whose author is a lens is listed as owed there, since no epoch holds a
  lens out. The chair's work list says each of the three in its own row (`available.go:323-329`).

## III. Proposed Changes

The consumer census is `impasse-removal-census.md`, with the searches that reproduce it. It is
taken by searching and reading the tree of 7e8885846 and is re-run at build. Each line of its
headings 1 to 8 carries its verdict under this plan (deleted, changes, survives, regenerated,
fixture, rewritten). Heading 9 is the census of what the limit's docket touches; heading 10 the
texts that say what a run that ended at its limit means; heading 11 every tally of the release
fuzz; heading 12 every claim taken by reading, with the §V check that fails when it is false;
heading 13 the board's open-gap block, its readers and the carriers of its description (ruling 10);
heading 14 the class sweep, every text that says how a run ends, how a gap reaches the bench, or
what a party or the bench may do at a docketing, each with its verdict.

### The tree

Files by directory, each with its tag and the section that holds the edit. `[MODIFY]` covers a
deletion inside a file that stays. A generated file is regenerated by the tool named, never edited.
The census holds the lines.

```
plugins/frank-exchange-of-views/
  requirements.json                                   [MODIFY]  the event-schema epoch (§III.2)
  README.md                                           [MODIFY]  §III.1
  skills/research/SKILL.md                            [MODIFY]  §III.1, §III.3 L6
  skills/adversarial-audit/SKILL.md                   generated (agentgen; §III.3 W2)
  skills/research-protocol/
    scripts/debate.js                                 [MODIFY]  §III.3; its generated regions by enginegen
    scripts/debate.py                                 [MODIFY]  §III.3; its generated regions by enginegen
    references/run-directory.md                       [MODIFY]  §III.3 L11
  docs/
    seat-command-triggers.md                          [MODIFY]  §III.3
    propagation-and-anchoring.md                      [MODIFY]  §III.3
    record-flow.md                                    [MODIFY]  §III.3
    vocabulary.md                                     generated (vocabdoc)
  agents/*.md, agents-claude/*.md                     generated (agentgen)
  tests/simulator/
    debate.test.mjs, harness.mjs                      [MODIFY]  §III.4
    testdata/*.golden                                 regenerated, each changed line read
    testdata/m3-chair3-relays.json, o3-chair5-relays.json  [MODIFY]  §III.4
  tools/internal/record/
    params.go, runconfig.go                           [MODIFY]  §III.1
    remand.go, impasse.go, dispatch.go, dispatchnext.go,
    docketing.go, benchanswer.go, positionheard.go,
    sitting.go, record.go, lensturn.go, retirement.go [MODIFY]  §III.2
    available.go, viewjson.go, gapacts.go, demand.go,
    verdict.go, enums.go, closingowed.go,
    passblockers.go, motion.go, blueanswered.go,
    keptgrade.go, gaplock.go, freeze.go               [MODIFY]  §III.2, §III.3 (text and comments)
    archivedocket.go                                  [MODIFY]  §III.5
    recordpb/record.proto                             [MODIFY]  §III.2, §III.3 L1
    recordpb/record.pb.go, recordpb/annotations_gen.go,
    recordsql/decode_gen.go                           generated (protogen, vocabgen)
    recordsql/views.go                                [MODIFY]  comments
    recordsql/testdata/schema.sql                     regenerated, each changed line read
    recordsql/testdata/schema.epoch.json              restamped (§III.2)
    migrate/migrate.go, migrate/docketing.go,
    migrate/replay.go                                 [MODIFY]  §III.5
    migrate/eraentries.go                             [MODIFY]  §III.3 W8 (a drop's reason)
    migrate/<the translation>.go and its test         [NEW]     §III.5
    *_test.go, migrate/*_test.go, testdata/*.golden   §III.4
  tools/internal/cli/
    setup.go                                          [MODIFY]  §III.1, §III.3 L6
    chair/dispatch.go, seat/closure.go, seat/verbs.go,
    motion/docketrule.go, motion/verbs.go,
    motion/command.go, blue/closing.go,
    lens/closing.go, lens/command.go,
    bench/command.go, bench/outcome.go                [MODIFY]  §III.3
    seat/help/*.md (the 16 pages §III.3 names)        [MODIFY]  §III.3
    seat/help_gen.go                                  generated (cmdtreegen)
    *_test.go                                         §III.4
  tools/internal/flags/names.go                       [MODIFY]  §III.1
  tools/internal/setup/run.go                         [MODIFY]  §III.1
  tools/internal/terms/terms.json                     [MODIFY]  §III.3
  tools/internal/terms/definitions_gen.go             generated (vocabgen)
  tools/internal/report/layout.go, chart.go           [MODIFY]  §III.2 (`:198`), a comment; §III.3
                                                                (the board's row, `layout.go:189-190`)
  tools/internal/report/assemble.go                   [MODIFY]  §III.2 (the board's line, ruling 10)
  tools/internal/report/docs.go                       [MODIFY]  §III.3 (the board's blurb, `:188`)
  tools/internal/capture/lensturn.go, capture.go,
    lanecoverage.go                                   [MODIFY]  §III.2 (the docket-order audit goes)
  tools/internal/capture/docketorder_test.go          [DELETE]  §III.4
  tools/internal/seatprobe/boards.go, build.go,
    production.go                                     [MODIFY]  §III.3 (production.go: a comment, W2)
  tools/internal/report/*_test.go,
    scorecard/remanded_test.go,
    capture/lensturn_test.go                          [MODIFY]  §III.4
  tools/internal/{consistency,dashboard,graph,
    sittingwrite,verify,view,record/recordsql}/
    *_test.go (fixture files among the 87)            [MODIFY]  §III.4
  tools/internal/difftest/testdata/*.golden           regenerated, each changed line read
  tools/releasegate/fuzz/*_test.go                    [MODIFY]  §III.4, census heading 11
  tools/devcmd/enginegen/py_test.go                   [MODIFY]  §III.4 (the limit scenario)
scripts/agentgen/src/lead-judge.md, red-chair.md,
  fragments/blue-researcher-body.md,
  fragments/lens-duties.md,
  skills/adversarial-audit/SKILL.md                   [MODIFY]  §III.3
scripts/agentgen/main.go                              [MODIFY]  §III.1 (a comment)
scripts/universe.sh                                   [MODIFY]  §III.1
docs/local-development.md, AGENTS.md                  [MODIFY]  §III.1
README.md                                             [MODIFY]  §III.1, §III.3 L12
plans/question-drives-research.md                     [MODIFY]  §III.1 (one command)
```

### III.0 Rulings (gblock, 2026-12-31 and 2027-01-01), and what is decided here

Rulings 1 to 3 are of 2026-12-31 and rulings 4 to 17 of 2027-01-01. The statements below are this
plan's wording of the option picked, not quotations.

**Ruling 1: one remand per gap, every remand counted.** The bench may send a gap back once. A
second remand of the gap is refused at the write, whatever docketed the gap either time and however
many exchanges it has had; the second time a gap is before the bench, the bench answers for a side.
This replaces the rule of 2026-10-25 under which a remand ruled below impasse spent nothing
(`remand.go:17-20`).

- Two remands ruled in one bench sitting are one hearing of the gap, as today (`remandSittingsOf`).
- A position the bench upholds naming gaps sends each back through the same `remand` view
  (`positionheard.go:27-29`, `:158-166`), so it is that gap's one remand and naming a gap already
  remanded is refused by the same rule.
- After its remand's exchange a gap is in the debate like any other. `routeRedocket` goes: nothing
  returns the gap to the bench on a count. It is before the bench again by a party's proposal, by
  grade movement, or by the limit's docket (ruling 2).
- The limit can leave a remand's exchange unhad: it begins with the author's act, and the epoch
  that holds blue out sits no blue (§II; `dispatch.go:612-616`). A material gap in that state is
  docketed by the limit (ruling 5: in that epoch where no turn of its raiser's stands on it, by
  the final sitting's plan where one does), and the bench answers it for a side at the exit,
  where a remand is refused by this ruling and by `requireSitsAfter` alike. A gap that is not
  material stays open and off `remand_owed`, as it does today.
- The refusal's stated reason changes with the design: today it is that a second direction reaches
  no seat; with `routeRemandOwed` keyed on the latest remand it would reach one, and the reason is
  the rule's purpose, that the run does not cycle between the bench and the debate.

**Ruling 2: stuck gaps are docketed at the final sitting.** When the limit ends the debate, the tool
dockets every open material gap that no docketing or proposal already stands on (rulings 6 and
14); each
party files its closing in the closings-only sitting the limit already gives it, or a sitting
earlier for a gap docketed in the epoch that holds blue out (ruling 5); the terminal bench rules
each docketing at the exit, in the order written. The cause is a value of the existing enum,
`epoch_limit`, replacing `impasse`: it names what dockets the gap, as `grade_movement` and
`proposal` do (census heading 9 holds the name search and what each candidate already means).

- **What the bench may do there** follows from what exists. A remand at the exit is refused
  (`requireSitsAfter`, whose remand arm is unchanged): rulings 1 and 2 meet in a refusal that is
  already written, and no new one is added. No ruling at the exit applies a raiser's text. What
  a ruling for each side writes at this cause is ruling 4, and at a close proposal's docketing
  ruling 12.
- **A gap is docketed at the limit once.** A gap the bench ruled at its `epoch_limit` docketing is
  not docketed again; where the ruling leaves it open, it stays open and upheld.
- **The outcome is CEILING**, by the standing rule that a run at its limit ends CEILING however the
  bench rules (ruling 13).
- **A run that ends before its limit** (a PASS, a halt, the no-progress valve, a seat stop) has no
  docketing of this cause.

**Ruling 3: a smoke run is a low sitting limit.** `--smoke` sets one lane, the cheapest model on
both tiers and `--max-epochs N`, and no per-gap term. N is measured in Phase 0 before anything is
removed.

- **The floor is structural.** Under a limit of N the last epoch blue answers in is N−2 and the last
  a lens audits in is N−1 (`isFinalEpoch`, `blueHeldOut`). At N = 2 blue never answers. At N = 3
  blue answers only where a plan of epoch 1 sits it, and the first plan of a run does not: no gap is
  open when that plan is asked, and the tool engages blue on a gap minted after its dispatch only
  from a sitting blue already has (`engagement.go:13-37`, `:96-104`, `:117-124`, `:160-165`). So by
  this reading a run at N = 3 has a mint, a docketing in epoch 2 (ruling 5), closings and a ruling,
  and no answer of blue's. At N = 4 the ordinary dispatch gives one exchange: mint in epoch 1,
  blue's answer in 2, the raiser's audit in 3, the docket in 4. Read, not run: §V 2k is the record
  test, and Phase 0's runs at 3, 4 and 5 measure it.
- **With ruling 2, every smoke that ends at its limit over a material gap the limit dockets
  reaches** that docketing, both closings, the closings-only sittings, the terminal bench sitting
  and a ruling, which lands for whichever side the bench names (ruling 4).
- **What `--k-max 2` exercised that a low limit does not:** a docket sitting convened mid-run by the
  plan; a ruling for the raiser that applies its text, and the lens's audit of it; a remand, its
  owed exchange and the refusal of a second (under a limit of 4 a remand lands only in a bench
  sitting of epoch 1, §II); any sitting after a ruling; and, at a low N, the chair's PASS and the
  VERIFIED or QUALIFIED assembly (archived smoke runs that passed did so at sittings 2 to 12,
  census heading 9). Those paths stay covered by the fuzz and the record tests, which force them
  (§IV R2): census heading 11 names the tally that counts each, and §V 6 is the check that none is
  lost.

**Ruling 4: at the limit's docketing both answers land, and the raiser's leaves the gap open.** The
raiser's position is the gap as it stands: its closing argues and states no text. A ruling for the
raiser writes no text, no closing word and no act on the gap. The gap stays open, and the ruling's
own row is the record that the bench upheld it; §III.2 says where a person reads it. A ruling for
the author closes the gap with the author's word, or `not_a_defect` where its closing states none.
Both always land, and a remand there is refused. This is the cell a regrade proposal's ruling for
the raiser has (`plans/findings-fold.md`, the positions table), and the remand's refusal is
`requireSitsAfter`'s as it stands.

- Not chosen: the impasse row as it stands, where a ruling for the raiser applies the raiser's
  text. The exit refuses that answer, so every gap the limit dockets would close for its author, the
  gaps blue never answered among them.
- Not chosen: the terminal bench applying the raiser's text. The shipped report would carry text no
  lens audited.

**Ruling 5: a gap is docketed by the first plan after which no exchange can be had on it.** That is
the final sitting's plan, and, for a material gap that waits on blue's act, the plan of the epoch
that holds blue out. A docketing written in that epoch readies both closings there: blue sits for
its closings alone, and the raiser's lens sits an ordinary sitting, where its close of the gap ends
the docketing as a concession. The run goes on to its final sitting, which keeps closing parties
only, and the terminal bench rules at the exit. Blue can owe closings in two epochs, and so can a
lens: its ordinary sitting in the epoch that holds blue out, then the final sitting. Read from
`dispatch.go:863-901`, not run; §V 2c is the record test.

- **The two plans are the whole rule, and "waits on blue's act" is its test.** A gap waits on
  blue's act where blue is the author of what it is about and, of its two parties, its route
  readies blue alone: no turn of its raiser's stands on it (`partiesOnRoute`,
  `remand.go:355-365`, whose lens half is `lensTurn`). A gap about a gap waits on a lens, which
  no epoch holds out: it is docketed by the final sitting's plan and by no earlier one, also
  where its author lens acts on it in the epoch that holds blue out and its raiser has no
  sitting left to audit that act.
- **A gap whose raiser has a turn in the epoch that holds blue out is not docketed there.** The
  lens sits that turn first, as it does before any docket (`remand.go:318`), and the final
  sitting's plan dockets the gap where it still stands open and material.
- **A remanded gap whose exchange waits on blue** in the epoch that holds blue out (§II) takes
  the same test. Where the plan readies nobody on it (`dispatch.go:629-630`) and it is material,
  it is docketed there. Where a change that names no gap readies its raiser in that epoch
  (`:623-624`), the lens sits its turn on the change, the remand stays off `remand_owed` with
  the line it has today, and the final sitting's plan dockets the gap where it is material. A
  gap that is not material is docketed by neither plan: it stays open and off `remand_owed`. A
  remand whose author is a lens stays listed as owed in that epoch.

- Not chosen: the final sitting's plan alone. Where every open gap waits on blue in the epoch that
  holds it out, the run ends a sitting early and those gaps would end open and unruled. None of the
  eight archived runs that ended at the limit ended that way (census heading 9).

**Ruling 6: a gap that another docketing or a proposal holds at the limit gets that ruling alone.**
One docketing stands on a gap at a time (`requireDocketingShape`, `docketing.go:455-469`,
unchanged). A gap that a grade-movement docketing or a proposal holds when the limit ends the debate
is not docketed a second time: the bench rules the grades or the proposal. No record shape is
added.

- **What each leaves.** Grade movement's keep or restore, and a regrade proposal's ruling for
  either side, leave the gap open, and no ruling says whether it holds. A close proposal held at
  the limit is ruled at the exit for a side (ruling 12): for its author the gap closes with the
  proposal's word, and for its raiser the gap stays open and upheld. A remand is refused there.
  §V 2f and §V 2p are the record tests.

- Not chosen: a second docketing of the gap in the same terminal sitting, which needs a new record
  shape. An open material gap in a run that ended at its limit is therefore not always one the bench
  upheld: it can be one whose moved grades or regrade proposal the bench ruled. The gap's block on
  the board names the ruling on what held it, by its cause and, for a proposal, the act proposed
  (ruling 10), and `judgments.md` holds that ruling's row with its opinion, a grade-movement
  docketing's row or the proposal's (`report/motions.go:24-34`).

**Ruling 7: the removal lands in one pull request.** Phase 1 lands whole: §III.1 to §III.5 in one
pull request, with one epoch bump, and no record in which both `impasse` and `epoch_limit` are live
causes (§III.6).

- Not chosen: the limit's docket (rulings 2, 4, 5 and 6) and ruling 1 first, then the removal with
  its 87-file fixture sweep, fuzz rework and archive translation. It costs a second epoch bump and
  an interim in which both causes are live.

**Ruling 8: archived impasse rulings are dropped, and the residue is stated.** The translation
drops the 33 impasse docketings, their rulings and the remands answering them from 13 archives. A
migrated run's outcome can differ from the one it shipped with, and one tool-written docketing is
left in the whole archive (§III.5).

- Not chosen: a translation that leaves each archived ruling's effect in the migrated record. It
  costs a translation per kind of ruling, and rows in the migrated record that no live rule writes.

**Ruling 9: the limit's rulings enter the cross-run stores as any ruling does.** Capture's
precedent rows (`law/`) and the scorecard's (`feov-memory/`) take a ruling at the new cause as they
take any, and no rule holds them out (§III.2, "Other readers"). A run that ends at its limit adds
up to nine, about half of them on a mint and two closings, and a ruling for the author carries
`not_a_defect` where blue's closing states no word.

- Not chosen: a rule that holds the limit's rulings out of both stores, which is a second class of
  ruling in capture and in the scorecard.

**Ruling 10: the board states each bench ruling on an open gap.** In `docket.md`, an open gap's
block holds one line for each ruling of the bench's on that gap, so a reader of the board tells a
gap the bench upheld from one nobody ruled on. The line is built from the fields of the ruling's
own row and of the row it names, in the words `judgments.md` prints for a ruling. A gap with no
ruling gains nothing, and `report.md` is untouched. §III.2, "The board's line per bench ruling",
holds the design, and census heading 13 the block's readers.

- It covers every ruling of the bench's whose row names an open gap: the limit's ruling for the
  raiser, a remand, a regrade proposal's ruling for either side, a close proposal's ruling for
  its raiser at the exit (ruling 12), grade movement's keep and restore, and an upheld position
  that names the gap.
- No field, column, table or event is added: the line reads what the ruling's row holds.
- Not chosen: the ruling's word in the basis table of `report.md`, which puts a fact of the debate
  into the report; tool-written report text is the subject's (`report/basis.go:11-23`). The risk
  matrix is no candidate either: a row is the gap's own problem, grades and required fix
  (`report/layout.go:171-174`).
- Not chosen: a board whose blocks name no ruling, where a gap the bench upheld and one nobody
  ruled on print alike and the ruling is found in `judgments.md` and `debate.md` by the gap's id.

**Ruling 11: Phase 0 ends in a stop.** Phase 0's figures go to the owner, and Phase 1 does not
start before the owner's word on them: the docket's cost at n = 1, 5 and 9 gaps; the turns a ruling
takes, read against the bench sitting's bound of 430 turns, with whether nine rulings fit
`debate.py`'s one assembly sitting; the fuzz's run time; and the smoke's N, which by ruling 3's
reading is at least 4. What `debate.py` does where nine rulings do not fit that sitting is decided
at the stop, on the figure (§IV R12); this plan designs no change to its sittings. A decision at the
stop that changes this plan is written into it, and the amended plan passes the auditor gate again
before Phase 1's first commit (§V 11). §III.6 holds the stop and §V 12 the check.

- Not chosen: Phase 1 proceeding on any measured cost of the docket, with the figures travelling in
  the pull request.

**Ruling 12: at the exit a ruling for the raiser on a close proposal lands, and leaves the gap
open.** In the run's final bench sitting, which is the terminal sitting or the assembly sitting,
the two that no plan follows, a ruling for the raiser at a docketing that holds a close proposal
writes no text, no closing word and no act on the gap. The gap stays open and upheld, and the
ruling's own row is the record of it. A ruling for the author applies the close with the
proposal's word, as in every sitting, and a remand there is refused, as it is today. This is
ruling 4's cell, built for the other docketing at which the exit rules whether a gap holds.

- **What it replaces.** Read on the tree of 7e8885846; read, not run, and §V 2p is the record
  test. The exit refuses a ruling for the raiser that would apply the raiser's text, because no
  lens sits afterwards to audit it (`requireSitsAfter`, `sitsafter.go:93-113`); it refuses one
  where the raiser's closing states no text (`benchanswer.go:82-87`, `:203-207`, `:312-316`);
  and it refuses a remand. The bench answers such a docketing for its author, so a close
  proposal blue files in the last epoch it acts in closes its gap whatever the bench finds.
- **The raiser's position there is the gap as it stands**, as it is against a regrade proposal
  in every sitting (`plans/findings-fold.md`, the positions table). The record states it, a
  ruling for it needs no text of the raiser's, and the text a raiser's closing states is applied
  by no ruling of those two sittings: no text reaches the report that no lens audits.
- **No record shape is added.** The ruling is the row a regrade proposal's ruling for the raiser
  is: `sided_with` raiser, no closing word and no act of the bench's (`Docketing.movesGap`,
  `docketing.go:107-116`). §III.2 holds the change, which is one test in `positionsAt`.
- **The outcome** of a run that ends at its limit over such a gap is CEILING (ruling 13), and
  the gap's line on the board names the ruling with its cause and the act proposed (ruling 10).
- Not chosen: the exit as it stands, where the record admits the answer for the author alone.
- Not chosen: the terminal bench applying the raiser's text, for the reason ruling 4 gives.

**Ruling 13: a run that ends at its limit ends CEILING, also where the bench closed every gap.**
The outcome is CEILING when every docketed gap is ruled, whatever the rulings leave on the board.
This is the standing rule, applied (`epochLimitHeldTheBench`; ruled for positions 2026-10-30): no
lens audits after the rulings and the chair, which owns the PASS, does not sit again.

- Not chosen: a pass-like outcome where the bench closed every gap, which needs a verdict no PASS
  backs.

**Ruling 14: the limit's docket covers every open material gap, the never-exchanged among them.**
This is ruling 2 read literally, less the gaps of ruling 6. A material gap raised in the last
audit sitting is covered though no exchange was had on it: the bench rules on its mint and the
two closings (§IV R9). By the measured share those gaps are about half the docket and half its
cost, and that cost is among the figures read at Phase 0's stop (ruling 11; §IV R8). A gap that
is not material is not docketed: it holds no PASS and readies nobody (`routeNobody`, the only
state the code has for a gap set aside), and it stays as it is.

- Not chosen: a docket of the exchanged gaps alone, under which the gaps raised in the last
  audit sitting end open and unruled.

**Ruling 15: a moved gap waits for one audit of its lens's after the regrade that moved it, then
is docketed.** Grade movement's lens-first deferral is stated without the counts: the gap waits
for one audit by its lens after the regrade that put the movement past its threshold, and for no
more. The audit is a sitting of the lens's on the gap that opens after that regrade; the sitting
that made the regrade opened before it and does not spend the wait. At the final sitting no
audit is to come, so the movement is docketed at once. §III.2 holds the predicate, and §V 2j
drives the order by name.

**Ruling 16: of the other plans that pass `--k-max 2`, one command changes and the rest are not
edited.** The verification command of `plans/question-drives-research.md` (`:606`) takes
`--max-epochs N` in whichever pull request lands second, that plan's or this one's. The other
plan files that pass the flag, in a command or in prose, stay as they are written: `setup`
refuses the flag by name for whoever runs one of their commands. §III.1 lists them, and census
heading 4 holds each file's own status line.

- Not chosen: the same edit in every plan that passes the flag.

**Ruling 17: at a CEILING or UNVERIFIED the judge records the rationale and lists nothing.** The
bench's assembly duty (`scripts/agentgen/src/lead-judge.md:131`) loses its list of the outstanding
gaps with their dispositions and keeps the compromise rationale. The outstanding gaps are the
record's, and the tool prints them: every open gap in the risk matrix of `report.md` and on the
board, at a CEILING each open material gap in the basis table of `report.md` as well
(`report/basis.go:57-81`), and each bench ruling on an open gap on its line of the board (ruling
10). At a CEILING the rationale is about the bench's rulings at the limit: why the run's end over
the gaps the bench upheld there, and over any that ruling 6 left, is the right read of the board.
§III.3 L5 holds the entry, and the sentence's wording goes to the owner as a before-and-after
pair (§V 9).

- **No field holds the list.** Read on the tree of 7e8885846; census heading 10 holds the search.
  The duty is one sentence of the bench's constitution and its two generated copies. No envelope
  and no record field takes a list of gaps from the judge: the assembly envelope holds the
  board's open count and the record's read, and nothing else (`debate.js:1145-1153`), and the
  per-gap rulings are the record's, in the test's own list of facts no envelope restates
  (`integration/surface/envelopevocabulary_test.go:66-80`). No prompt, help page, gate or test
  states the list or asserts it.
- Not chosen: the duty as it stands, under which a seat assembles by hand a list the record holds
  and the tool prints.

**Decided here and disclosed.** None of these was put to the owner as a question, and each is
reversible in review.

- **Ruling 12 is built for the two sittings no plan follows, and for no other.** A docket
  sitting that the plan of either of the run's last two epochs convenes is not the exit. No lens
  sits after it either (`lensSitsAfter`, `sitsafter.go:28-34`), and there the three refusals
  stand as they are: a close proposal ruled in such a sitting is answered for its author, but
  for a raiser's text the report already carries. Carrying the cell to those sittings meets
  ruling 2: a gap upheld there is open and material when the final sitting's plan is written,
  and that plan dockets it a second time on the same question.
- **Ruling 12 is read with no exception for a text the report already carries.** Today a ruling
  for the raiser whose stated text already stands applies nothing, lands in every sitting and
  closes the gap `repaired` (`sitsafter.go:88-92`). At the exit the raiser's position is the gap
  as it stands, so that ruling leaves the gap open as every ruling for the raiser there does;
  the answer that closes such a gap at the exit is the author's.
- **The board's line names the act a proposal proposed** (`Motion.Act`,
  `record/motion.go:187-189`). With ruling 12 a close proposal and a regrade proposal can each
  leave an open gap ruled for its raiser under the cause `proposal`, and the act is the field
  that tells the gap the bench upheld from the one whose grades it left.
- The cause is named `epoch_limit`. `final_sitting` names a sitting, not what docketed the gap, and
  is false of a row written in the epoch that holds blue out (ruling 5); the other candidates, with
  what each already means, are in census heading 9. The prose here calls it the limit's docket.
- An explicit `--max-epochs` beside `--smoke` is the operator's term and replaces the smoke's
  number, as an operator's `--k-max` reaches the command today (`scripts/universe.sh:1019`).
- The author's closing word stays, keyed on the new cause; the raiser's text road at a tool-written
  docketing goes. Both follow from ruling 4.
- The board's line covers an upheld position that names the gap, and points to `judgments.md`.
  Both follow from ruling 10 read literally: an upheld position is a ruling of the bench's that
  remands each gap it names, and `judgments.md` is the one document that holds the row of every
  kind of ruling with its opinion (§III.2, "The board's line per bench ruling").

### III.1 The terms

- `[MODIFY] internal/record/params.go` — `Params` keeps `MaxEpochs` alone; `DefaultParams`, the
  `gapLimit` refusals for `k` and `kMax` and their doc go, with "A smoke run is KMax = 2". The
  `MaxEpochs` doc says what the final sitting does (§III.3, L6).
- `[MODIFY] internal/record/runconfig.go` — `RunConfig.K`, `.KMax` deleted; the strict decode then
  refuses a config that states either (§V 2l).
- `[MODIFY] internal/flags/names.go`, `internal/cli/setup.go`, `internal/setup/run.go` — the two
  flags, their help lines and their defaults. `--max-epochs` keeps its refusal below 1.
- `[MODIFY] skills/research/SKILL.md` — the argument hint (`:4`) and the setup command (`:38`) lose
  `--k-max`; `:44` names `--max-epochs` alone; in `:7` the `--max-epochs` sentence says what the
  final sitting does (§III.3, L6) and the `--smoke` paragraph states `--max-epochs N` and what a
  smoke still reaches (ruling 3).
- `[MODIFY] scripts/universe.sh` — the agy path's ` --k-max 2` (`:998`) becomes ` --max-epochs N`;
  the two die messages (`:996`, `:1001`) and the comment at `:87` name the limit.
- `[MODIFY] docs/local-development.md` (`:274`, `:283`, `:436-437`), `README.md:154`, the plugin's
  `README.md` (`:7`, "the docket (gaps at impasse)"; `:9`, the argument list) and `AGENTS.md:106` —
  the lines that name `--k-max` or impasse. The clause of the plugin's `README.md:7` on how a run
  ends is §III.3's, under W1.
- `[MODIFY] scripts/agentgen/main.go:46-49` — the comment says every bound the record holds "counts
  epochs, exchanges or sittings"; no bound counts exchanges once the terms go.
- `[MODIFY] plans/question-drives-research.md:606` — that plan is approved for building and its
  verification command passes `--k-max 2`, which `setup` refuses after the removal. The command
  takes `--max-epochs N` in whichever lands second, that plan's pull request or this one's. The
  other plans whose commands or prose pass the flag
  (`avenue-becomes-inquiry.md:604`, `contradiction-is-a-gap.md:3231`,
  `gap-class-enum.md:1645`, `one-item-per-dispatch.md:174`, `ocr-end-to-end-evidence.md:14`, `:39`)
  are not edited (ruling 16; census heading 4 holds each file's own status line): whoever runs
  one of those commands after the removal drops the flag, which `setup` refuses by name.

### III.2 Impasse goes; the epoch limit takes its docketing

**The counts and their routes**

- `[DELETE]` in `internal/record/remand.go`: `impasseOf`, `countedRemands`, `routeRedocket`, the
  doctrine comment's impasse half.
- `[DELETE]` in `internal/record/impasse.go`: `Stalled`, `Impasse`, `lensFirst` as an impasse
  preference, `lensGoesFirst`, and the `movement` map with `exchangeRound.moved` if nothing else
  reads them once "stalled" is no longer printed (census heading 2: read, not compiled; §V 3 holds
  the build and the reader search that decide it). `Exchanges` (the count), the turn fields and
  `gapSittingsOf` stay: the proposal gate and the engine's no-progress valve read them. `amended`
  and `amendEndPlaces` stay: the fold reads them for where a round starts after an amend that ended
  a docketing (`impasse.go:439`, `:467`).
- `[MODIFY]` grade movement's deferral (`routeLensFirst` for a moved gap, `remand.go:325`;
  `auditSpent`, `impasse.go:212-232`). The test `lensFirst || lensAudit` becomes: the lens's turn
  on the gap stands (`lensTurn`), and no sitting of that lens engaged on the gap has opened since
  the regrade that put the unruled movement past its threshold. The sitting that makes the regrade
  opened before it and does not spend the deferral; the first sitting of the lens's on the gap
  that opens after the regrade does, so the plan after that audit dockets the movement. The order
  this is written for: the lens's regrade crosses the threshold in an epoch, blue answers the gap
  later in that epoch, the next plan readies the lens alone on the gap, and the plan after that
  audit dockets the movement. Where the minter's own regrade is what moved the
  grades, and blue has not acted since, the lens has no turn to wait for and the movement is
  docketed at once. A deferral resting on the turn alone never files (`impasse.go:192-199`); the
  place of the regrade is what bounds it, and the final sitting bounds whatever is left. Ruling
  15; §V 2j.
- `[DELETE] EarlyDocket`, `EarlyDockets` and capture's `docket-order` audit. `EarlyLensDispatches`
  and `lens-turn` stay.

**The limit's docketing (rulings 2, 4, 5 and 6)**

- `[MODIFY] recordpb/record.proto` — `DocketingCause`: `DOCKETING_CAUSE_IMPASSE` is deleted and
  `DOCKETING_CAUSE_EPOCH_LIMIT` takes a new number, meaning "the gap stood open and material where
  the epoch limit left no exchange to be had on it". Its `means` says as well when the row is
  written: by the plan of the final sitting, or, for a gap that waits on blue's act, by the plan
  of the epoch before the last, which does not say `epoch_limit_reached` (ruling 5). The wording
  is the owner's (§III.3). The `Docketing` comment, the cause column's
  `why` and the CHECK's `why` name it. Generated mirrors follow (`protogen`, `vocabgen`); the enum
  table's rows change, so the epoch bumps.
- `[MODIFY] routeOf` (`remand.go:319-345`) — it takes one more fact, whether an exchange can still
  be had on the gap before the run ends (ruling 5). It is false at the final sitting. In the
  epoch that holds blue out it is false for a gap that waits on blue's act: blue is the author
  of what the gap is about and no turn of the raiser's stands on it (`lensTurn`), so blue's is
  the one turn its route readies (`partiesOnRoute`, `remand.go:355-365`). The order is: a docketing
  stands → the bench; a
  proposal stands → its window (the exit's register dockets it); grade movement → its docketing;
  not material → nobody, or its remand's exchange; material and no exchange can be had, with no
  ruled `epoch_limit` docketing on it → `routeDocket`; a remand's exchange owed (keyed on
  `latestRemandOwed` for every gap, as the arm for a gap that is not material already is) →
  `routeRemandOwed`; otherwise `routeDebate`. The work lists read the same predicate
  (`viewjson.go`, `available.go`).
- `[MODIFY] internal/record/dispatch.go` — the `routeDocket` arm (`:600-601`) calls `toBench` with
  the new cause; its reason reads "open and material, and the run's epoch limit leaves no exchange
  to be had on it — docketed for the bench" and its basis replaces `impasseBasis`. `toBench` keeps
  its closings branch: every cause but grade movement owes both closings. The final sitting's block
  (`:878-901`) is unchanged: the closing parties sit, `epoch_limit_reached` and `ceiling` are set.
  The early ending (`:867-877`) fires only where no material gap waits on blue (ruling 5), and its
  comment is restated. A remand whose one more exchange waits on blue's act in the epoch that holds
  blue out is left off `remand_owed` there (`:612-616`), in the words of `remandWaitsOnHeldBlue`
  (`:947-948`; the arms at `:623-624` and `:629-630`) and of the comment above the fill
  (`:912-915`). A material gap in that state on which no turn of its raiser's stands (the arm
  at `:629-630`) takes `routeDocket`, which `routeOf` tests before `routeRemandOwed`: it is
  docketed there by ruling 5, and its `why` line is the docketing's. That arm is then reached by
  a gap that is not material alone. Where a change that names no gap readies the raiser
  (`:623-624`), the gap keeps `routeRemandOwed` whether or not it is material: the lens sits
  its turn on the change, the remand stays off `remand_owed`, and the final sitting's plan
  dockets the gap where it is material. The constant and the comment ("that exchange cannot be
  had before the run ends", "the gap stays open and holds the PASS") are restated to say that:
  the exchange is not had, a material gap is docketed by the limit, in that epoch or at the
  final sitting, and a gap that is not material stays open. A remand whose author is a lens is
  listed as owed there, as it is today. `Counted()` prints "N exchange(s)" with
  no stalled count; the `why` lines at `:586-:603` and `:637` are restated; the comments at
  `:74-79`, `:104-106` and `:993-999` are restated for the cause.
- `[MODIFY] internal/record/dispatchnext.go` — the writer's comment (`:116-119`). The refold after
  the write (`:146-164`) already puts the new docketings and the closings they owe on the stored
  plan.
- `[MODIFY] internal/record/benchanswer.go` — at this cause the pair is raiser and author, as at
  every cause but grade movement (`:197-200`, unchanged). No side's statement is text (`:203` loses
  its impasse test; the close-proposal arm stays, with the test ruling 12 gives it, below).
  `AuthorWord` and the author arm of `AnswerWord`
  are keyed on the new cause (`:231`, `:285`). With no text side at this cause the raiser's position
  is stated by the record itself (`Stated`, `:82-87`), and `AnswerWord` gives a ruling for it no
  closing word (`:279-296`). A ruling for either side places the ruling tombstone every docket
  ruling but a remand places (`tombstone.go:290-309`, unchanged). The positions rows (rulings 4,
  5 and 12):

  | Cause | Raiser's position | Author's position | For the raiser | For the author | Remand | Concession |
  |---|---|---|---|---|---|---|
  | epoch limit | the gap as it stands | its word, else `not_a_defect` | writes no text, closing word or act on the gap; the gap stays open, and the ruling row says the bench upheld it. Always lands | the gap closes with the word. Always lands | refused: the parties do not both sit after | the raiser's close of the gap, where the row is written in the epoch that holds blue out (ruling 5); none at the final sitting or from blue, whose sittings there admit a closing and nothing else |
  | a close proposal, ruled in the terminal or the assembly sitting | the gap as it stands | the close it proposed, with its word | writes no text, closing word or act on the gap; the gap stays open, and the ruling row says the bench upheld it against the close. Always lands | the gap closes with the proposal's word. Always lands | refused: the parties do not both sit after | none in the final epoch, whose sittings admit a closing and nothing else; none at the exit, where no party sits |
  | a close proposal, ruled in any other sitting (unchanged) | the text its closing states | the close it proposed, with its word | the text is applied and the gap closes `repaired`; refused where the closing states none, and where no lens sits after the ruling | the gap closes with the proposal's word | lands where both parties sit after | the raiser's accept of the proposal or close of the gap; the author's take of the raiser's text |

- `[MODIFY] internal/record/benchanswer.go`, `positionsAt` — **a close proposal at the exit
  (ruling 12).** Read on the tree of 7e8885846; read, not run, and §V 2p is the test. Census
  heading 9 holds the readers of the refusals and of the ruling. Paths under `tools/internal/`.
  - *The one test.* The text side's close-proposal arm (`record/benchanswer.go:203-211`) holds
    where the bench's current sitting is neither the terminal nor the assembly one
    (`benchOccasionNow`, `record/sitsafter.go:73-87`, asked of the events `positionsAt` already
    reads). In those two sittings a close proposal's docketing has no text side, and the cell
    follows from code that stands: the raiser's position is stated by the record (`Stated`,
    `:82-87`), a ruling for it is given no closing word (`AnswerWord`, `:279-296`, whose
    held-side arm is the author's), validate wants no act of the bench's beside it (`:324-334`,
    `:358`), and the ruling moves nothing (`Docketing.movesGap`, `record/docketing.go:107-116`).
  - *The cell, as one table*, for a ruling for the raiser at a close proposal's docketing on an
    open gap. The first two rows are today's and do not change; in the third, today's answers
    are a refusal, `repaired` and a refusal.

    | The bench's sitting | The closing states text the report does not carry | It states text the report carries | It states none |
    |---|---|---|---|
    | a docket sitting after which a lens sits | the text is applied; the gap closes `repaired` | nothing is applied; `repaired` | refused: a side wins by what it stated |
    | a docket sitting of the run's last two epochs | refused: no lens sits after | nothing is applied; `repaired` | refused: a side wins by what it stated |
    | the terminal or the assembly sitting | lands; nothing is applied; the gap stays open | the same | the same |

  - *Both writers read the one function.* The verb composes the ruling from `PositionsOf`
    (`cli/motion/docketrule.go:62`): its closing word from `AnswerWord` (`:109`) and its acts in
    `applyAnswer` (`:178-196`), whose text arm is keyed on `TextSide` (`:187`). Validate checks
    the bytes from `positionsAt` (`record/benchanswer.go:307`). With no text side each takes its
    arm for a ruling written alone, and neither gains a predicate of its own. `Positions` is
    read with the bench's sitting, as it is read with the report and the gap as they stand. Its
    third reader, `raiserRulingSinceAt` (`record/docketing.go:752`), reads where the statement
    stood and not the text side.
  - *On a gap about a gap* the test is the same one: the raiser's statement there is the wording
    and grades of the gap it is about (`requireGapStatementApplied`,
    `record/benchanswer.go:368-411`), and at the exit no amend or regrade of the bench's applies
    it. The ruling is then no application on that gap: the bench's application is keyed on the
    word `repaired` (`record/docketing.go:170-177`; its SQL twin,
    `record/recordsql/gapstate.go:219-232`), the ruling holds no word, and what stands on the
    gap it is about still stands.
  - *`requireSitsAfter`* (`record/sitsafter.go:93-129`) keeps both arms. Its applied-text arm is
    asked where the answer applies text: the call at `record/benchanswer.go:350` hands it the
    bench's text acts under `wantText`. At the exit a text act of the bench's beside a ruling for
    the raiser is then refused as a text the answer applies none of (`:358`), and the refusal
    that tells the bench to answer for the author (`record/sitsafter.go:110-112`) is reached in
    a docket sitting of the last two epochs alone, where that is the answer.
  - *Comments restated with the code:* `TextSide` (`record/benchanswer.go:41-43`), the text side
    (`:201`), `AnswerWord` (`:275-278`), `requireBenchAnswerApplied` (`:298-304`) and
    `applyAnswer` (`cli/motion/docketrule.go:173-177`).
  - *Readers of the ruling* take it as they take a regrade proposal's ruling for the raiser.
    Ruling news names it "the bench's ruling against the close" (`record/retirement.go:369-370`),
    and no lens sits after the exit to be handed it. The ruling tombstone is placed
    (`record/tombstone.go:290-309`). An inquiry's owner is not handed it as a change
    (`record/inquirycheck.go:146`, by `movesGap`). `judgments.md` prints it on the proposal's
    row as "ruled for raiser" (`report/motions.go:24-34`, `:109`), `debate.md` under LEAD, and
    the board in the gap's block (ruling 10). §V 2n reads it from each reader outside the
    document set.

- **Where an upheld gap is read (ruling 4).** Read on the tree of 7e8885846; read, not run, and
  §V 2g is the test that assembles these documents. Paths under `tools/internal/`.
  - *The mark is the ruling's own row.* A ruling for the raiser at this cause is a `MotionRule`
    naming the docketing, whose docket arm holds `sided_with` raiser, the principle, the tension and
    the review flag, with the opinion beside them. It holds no closing word, and no edit, regrade or
    amend of the bench's follows it. No field, column or table is added for it.
  - *`judgments.md`, under Motions.* A docketing that holds no proposal is a row of its own: its id,
    the gap, the cause's word and the basis, then "ruled for raiser" with the ruling seat and the
    opinion (`report/motions.go:27-31`, `:45-56`; the word is the side's,
    `record/record.go:1763-1768`). No golden or test prints that row today; §V 2g prints it. A
    docketing ended by its raiser's close in the epoch that holds blue out prints "ended unruled"
    and names the close (`report/motions.go:60-61`, `:71-72`).
  - *`debate.md`, under LEAD in the epoch the record holds the ruling in.* Each docket ruling of the
    bench's prints the gap, the same word, the principle, the tension and the review flag, then the
    opinion (`report/assemble.go:1211-1235`).
  - *The gap keeps the three places every open gap has:* its row in the risk matrix of `report.md`
    (`report/assemble.go:729-740`); at a CEILING an "Open material defect" row of the basis table
    there, which links to the board (`report/basis.go:66-81`); and its open block on the board in
    `docket.md` (`report/assemble.go:847-865`). The two in `report.md` name no ruling. The block on
    the board holds the ruling's line (ruling 10; the next entry). `run.md` has no section that
    holds a ruling (`report/layout.go:210-234`).
  - *A gap ruled for its author* is closed, so it is in neither table of `report.md`; the board's
    closure index holds it with the bench's word and a pointer to `debate.md`
    (`report/assemble.go:998-1000`).
  - *`report.md` is unchanged:* its tool-written text is the subject's (`report/basis.go:11-23`),
    and a ruling is the debate's. The basis table's row links to the board, as it does today, and
    names no ruling.
  - *Other readers of a ruling* take this one as they take any: the dashboard's tally, the
    scorecard, the graph and `verify`'s count of gaps with a disposition count by `Ruled()` and the
    ruling's word, and capture's precedent rows and the seats' debate view print that word (census
    heading 9 holds the search; §V 2n is the test). Capture's precedent rows and the scorecard's are
    the two stores that outlive the run (`capture/capture.go:1492-1534`,
    `scorecard/scorecard.go:330-338`): the limit's rulings reach them as any ruling does (ruling
    9). Ruling news names it by the arm for a ruling that sides with a party
    (`record/retirement.go:371-372`); no lens sits after the exit to be handed it. The comment above
    that arm lists the rulings that leave a material gap open (`:342-347`) and gains this one; the
    code there is unchanged.
- `[MODIFY] internal/report/assemble.go`, `boardSection` (`:840-908`) — **the board's line per
  bench ruling (ruling 10).** Read on the tree of 7e8885846; read, not run, and §V 2o is the
  test. Census heading 13 holds the renderer's one caller, every
  reader of the block and every carrier of its description. Paths under `tools/internal/`.
  - *Where.* In an open gap's block (`:847-865`), after the gap's readings: one line per ruling, in
    the order the record holds the rulings, each joined by the hard break the block's other lines
    take. The block stays one block with no blank line in it, which is how its readers find its end
    (`gapBlock`, `cli/mintreason_test.go:87`; `gapBlockOf`, `record/migrate/readingmints_test.go:433`).
  - *Which rulings.* Every ruling of the bench's whose row names the gap, by the two reads the
    Motions section takes (`report/motions.go:17-18`):
    - each ruled docketing of the gap (`record.DocketingsOf`, by `Docketing.GapID` and `Ruled()`).
      This is the set ruling news takes as the bench's rulings (`record/retirement.go:342-374`),
      without that reader's test for a material gap: the limit's ruling for the raiser; a remand; a
      regrade proposal's ruling for its raiser or for its author; a close proposal's ruling for
      its raiser at the exit (ruling 12), the one ruling on a close that leaves its gap open; and
      grade movement's keep and restore;
    - each upheld position whose ruling names the gap (`record.MotionsOf`, by
      `Motion.Work.GapIDs`), which sends the gap back through the same `remand` view as a docket
      remand (`record/positionheard.go:27-29`).
  - *What it states.* Every word is a field of the ruling's row or of the docketing it names. None
    is read from prose, and the line prints no text a seat wrote: the opinion, the basis and a
    remand's direction stay in `judgments.md`. The ids in the two examples are made up.
    - A docket ruling prints its word (`Docketing.Word()`: "for raiser", "for author", "remanded",
      "grades kept", "grades restored"), the ruling seat, the docketing's id and cause, the
      proposal's id and the act it proposed where the docketing holds one (`Motion.Act`,
      `record/motion.go:187-189`: `close` or `regrade`), and where the opinion is. The words are
      `docketingRow`'s (`report/motions.go:47`, `:53`) and the pointer is `closureDetail`'s
      (`report/assemble.go:999`). For the limit's ruling for the raiser, and for a close
      proposal's at the exit:

      `ruled for raiser by judge · docketing D-1a2b3c4d · cause epoch_limit — its opinion is in judgments.md`

      `ruled for raiser by judge · docketing D-2b3c4d5e · cause proposal · proposal M-6f7a8b9c to close — its opinion is in judgments.md`

      The cause, with a proposal's act, is what tells a gap the bench upheld from one ruling 6
      left. The upheld gap's line says "for raiser" with `epoch_limit`, or with `proposal` and the
      act `close` (ruling 12). The other's says `grade_movement`, or `proposal` and the act
      `regrade`: the thing the bench ruled.
    - An upheld position prints the position's id, its word and ruling seat, and the gaps its
      ruling names, in `motionRow`'s words (`report/motions.go:109`, `:122`):

      `position M-5e6f7a8b ruled upheld by judge #2 · work named: gaps G-0a1b2c3d, each sent back for one more exchange — its opinion is in judgments.md`
  - *The pointer is to `judgments.md`.* The row under the id the line names holds the opinion
    there: the docketing's own row, the proposal's row for a docketing that holds one
    (`report/motions.go:24-34`), the position's row. `debate.md` prints the docket rulings under
    LEAD, found by the gap's id, and no position ruling (`report/assemble.go:1211-1235`).
  - *What prints nothing.* A gap with no ruling. A docketing that stands unruled, or that an act
    ended unruled: `judgments.md` says "NOT RULED" and "ended unruled" of those. A minter's accept
    of a proposal, which is the minter's act. A ruling on a gap about this gap: its row names that
    other gap and it prints under that gap, and this gap's block shows what the ruling did to it by
    its amended note and regrade history (`amendedNote`, `regradeHistory`).
  - *A closed gap* is in the closure index, which is unchanged: a gap the bench closed prints its
    ruling there (`closureDetail`, `:998-1000`). The line reads the ruling's row and asks nothing of
    its word, so a ruling prints in an open block wherever the record holds its gap open.
  - *Nothing is inferred and nothing is added to the record.* A ruling's gap is a field: the
    docketing's `gap_id`, or the position ruling's `gap_ids`. A ruling whose row names no open gap
    prints nowhere on the board.
  - *Unchanged:* `report.md`; the closure index and the spot-checks; and the seats' own gap view
    (`view/view.go`), since a lens is handed a ruling as news (`record/retirement.go:342-374`).
- `[MODIFY] internal/report/layout.go:198` — the Motions row's path text names the causes: "at
  impasse" becomes the limit's docketing. The layout's description is rendered into the bench's
  `assemble` help and the synthesizer's definition (`report/layoutview.go:194-200`,
  `cli/bench/assemble.go:15`), so the wording is §III.3's.
- `[MODIFY] internal/record/docketing.go` — `closingTakesText` loses its impasse arm
  (`:613-615`), so the raiser's closing at this cause argues and states no text; the author's `--as`
  is admitted at this cause (`:655-664`). `Closing.closure_class`, `--as` on blue's closing and
  `Positions.AuthorWord` stay. The refusal of a raiser's closing that states a road, or says it
  states none, where the docketing takes neither (`:693`, `:806`) names the docketings it fires
  at, and gains this one (§III.3 W5).
- **Unchanged, and relied on:** `requireSitsAfter`'s refusal of a remand (its applied-text arm
  is ruling 12's entry, above), `requireClosingsOnlySitting`, `HeardInTime`, the closing duties
  (`closingowed.go`, keyed on "not grade movement"), the concession readers (`docketing.go:274`,
  `author.go:188`), `benchConvened` and the docket order, `requireBenchMotionsRuled`,
  `epochLimitHeldTheBench` and `verdictOf`.
  The concession readers key on no cause but grade movement, so the author's accept of the
  raiser's statement is not refused by this cause; no sitting of the author's after an
  `epoch_limit` docketing admits it, because each is for closings alone. The lock on a gap another
  lens's gap is about (`gaplock.go:16-42`) is code unchanged as well; its comment and its refusal's
  words are §III.3 W7.

**The remand bound (ruling 1)**

- `[MODIFY] internal/record/remand.go` — every remand sitting counts: `remandPastLimit` loses its
  `Impasse` test, `requireRemandWithinLimit` and `RemandLimitRule` are restated without the word and
  with the reason of ruling 1. `remandStage` keeps `owed` and `spent`. `spent` is reached when the
  gap's author has acted on it in an exchange since the remand's ruling, before the raiser's
  re-audit (`remand.go:259-267`, `latestRemandOwed`): it says the remand's direction has been
  answered, and from then a second remand is the only thing the stage refuses.
- `[MODIFY] internal/record/positionheard.go:142-166` — the same refusal on an upheld position
  naming gaps, restated; comments at `:27-29`.
- `[MODIFY] internal/record/sitting.go:560-576` — the bench item's suffix "a remand of X is
  refused" stays and is restated; `viewjson.go` keeps the remand stage and limit on the work lists.
- `[MODIFY] internal/record/record.go:1365-1375` — the comment on the second-remand refusal.

**Schema epoch bump.** The cause enum's table rows change, and the `means` of
`RUN_OUTCOME_CEILING` with them (§III.3, L1), so the epoch moves once: the number is stated in
`plugins/frank-exchange-of-views/requirements.json`, from which `go -C scripts run ./schemagen`
writes `record.EventSchema`; `recordsql/testdata/schema.epoch.json` is restamped with
`UPDATE_GOLDENS=1` after it; and `TestEveryDDLChangeBumpsTheEpoch` fails until both have moved.

### III.3 What seats and readers are told

Sources, then the generators (`agentgen`, `cmdtreegen`, `vocabgen`, `enginegen`, `vocabdoc`). Each
paragraph is restated for the model that remains, not cut to a hole. **Every entry below states the
MEANING its text must carry, not its words. Seat definitions, help pages and the `means` of an enum
value go to gblock as before-and-after pairs before they land (§V 9).**

**The model every restated text carries.** A gap is before the bench because a party put it there,
because the open gaps' grades moved, or because it stood open and material where the limit left no
exchange to be had on it. A run that ends at its limit ends CEILING. Each material gap open at that
end is one the bench upheld, at its `epoch_limit` docketing or against a close proposal at the exit
(ruling 12), or one whose grade movement or regrade proposal the bench ruled (ruling 6); a CEILING
can stand over a board the bench closed whole (ruling 13). Either way it is not a verification: no
lens audits after the rulings, and the chair records no PASS.

**Texts that say what a run that ended at its limit means.** Census heading 10 holds each with the
search that finds it; L and U are its row numbers.

- `[MODIFY]` **L1** `recordpb/record.proto:352`, the `means` of `RUN_OUTCOME_CEILING`, and its
  comment (`:346-348`). It carries: the run ended at its epoch limit with no PASS; the bench ruled
  every material gap the limit docketed; a material gap still open is one the bench upheld, or one
  whose grade movement or regrade proposal the bench ruled; and the outcome is not a verification
  whatever the board holds. It stops saying that what is open is unjudged and that it leaves the run
  for re-audit.
  `verdictGloss` prints it in `run.md` (`report/assemble.go:641`) and the `outcome` page lists it
  (`agents/lead-judge.md:665`); the mirrors regenerate (`protogen`, `vocabgen`, `agentgen`).
- `[MODIFY]` **L2** `record/enums.go:228` and **L3** `seatprobe/boards.go:724` quote L1's caveat as
  the reason the outcome word's spelling matters. Each quotes what L1 then carries.
- `[MODIFY]` **L4** `debate.js:1158`, the assembly prompt's CEILING clause. It carries: the run
  ended at the limit it was set up with, and what is open is as L1 says. It names no command.
- `[MODIFY]` **L5** `scripts/agentgen/src/lead-judge.md:131`, "On CEILING or UNVERIFIED, YOU MUST
  list the outstanding gaps with their dispositions and record the compromise rationale" (ruling
  17). The listing duty is removed and the rationale duty stays. It carries: on CEILING or
  UNVERIFIED the judge records the compromise rationale and lists no gap: the outstanding gaps are on the record and the tool prints them. At a CEILING
  the rationale is about the bench's own rulings at the limit: why the run's end over the gaps
  the bench upheld, at the limit's docketing or against a close proposal at the exit, with any
  that ruling 6 left, is the right read of the board. The rest of the bullet is unchanged: the
  outcome is the record's, the gate never soft-passes, and an UNVERIFIED stamp over an empty
  board is the one the judge does not write, with the rationale it records there.
  - *Where the tool prints them*, read on the tree of 7e8885846: every open gap is a row of the
    risk matrix of `report.md` (`report/assemble.go:722-743`) and a block of the board in
    `docket.md` (`:847-865`), at every outcome. The basis table of `report.md` adds a row per
    open material gap at a CEILING and at a halt, and none at UNVERIFIED
    (`report/basis.go:78-81`), so at UNVERIFIED the risk matrix and the board are where the
    outstanding material gaps are read. This plan changes neither table.
  - *Where the rationale is recorded*, read and not ruled: the sentence names no carrier. The
    assembly prompt asks for the outcome's reason as the judgement on the board
    (`debate.js:1158`), which is the outcome event's `prose`, written by `--reason`
    (`record.proto:2869-2879`). The restated sentence names no carrier either, and this plan
    adds none.
  - *Carriers* (census heading 10, search J): the sentence, and its generated copies at
    `agents/lead-judge.md:150` and `agents-claude/lead-judge.md:150`, which `agentgen` rewrites
    and `agentgen -check` gates. The assembly prompt asks for the outcome's reason as "the
    judgement, never a recap of the sitting" and names no list (`debate.js:1158`); `debate.py`'s
    assembly prompt names neither (`debate.py:558-561`); the outcome's and the assembly's help
    pages name neither. The engine's return counts (`gaps_outstanding`, `debate.js:1198`;
    `outstanding_gaps`, `debate.py:468`, `:570`) are integers the engine derives, not a list the
    judge writes, and are unchanged.
- `[MODIFY]` **L6** the `--max-epochs` help (`cli/setup.go:86`), the `MaxEpochs` doc
  (`record/params.go:13-14`) and `skills/research/SKILL.md:7`. Each carries: the final sitting
  dockets every open material gap nothing else holds and dispatches the closings owed and nothing
  else, the bench rules at the exit, and a run that reaches that sitting with a party still ready
  ends CEILING.
- `[MODIFY]` **L7** `cli/seat/help/dispatch.md`. `:25` carries: with `ceiling` the plan is the
  final sitting's, which dockets the open material gaps and keeps the closing parties, or the plan
  of the sitting before it where held-out blue is the only party readied and no material gap waits
  on it. `:17` carries: a remanded gap whose exchange waits on blue in the epoch that holds blue
  out is off `remand_owed` there, as the sentence says today. Where it is material the limit
  dockets it (ruling 5): in that epoch where nobody is readied on it, and at the final sitting
  where a change to what it is about readies its raiser in that epoch. Where it is not material
  it stays open.
- `[MODIFY]` **L8** `scripts/agentgen/src/red-chair.md:12`, its closing sentence. It carries:
  `ceiling` comes with `epoch_limit_reached` and for no other reason. The arm about a gap "at its
  limit" goes with the counts.
- `[MODIFY]` **L9** `debate.js:907`, the chair's line at `final_sitting`. It carries: the plan of
  that sitting dockets the open material gaps, and only closings are filed after the chair.
- `[MODIFY]` **L10** `debate.js:1132`, the terminal sitting's prompt. It carries: each docketing is
  ruled for a side, and nothing is remanded. At a docketing the limit wrote, and at one that
  holds a close proposal, a ruling for the raiser applies nothing and leaves the gap open and
  upheld; a ruling for the author closes the gap, with the author's word at the first and the
  proposal's at the second (rulings 4 and 12). At a regrade proposal and at grade movement the
  answers are those of every sitting. "A side that stated nothing cannot win" holds of no
  docketing ruled in this sitting: the raiser's position at each is the gap as it stands. The
  prompt offers the bench no answer the record refuses.
- `[MODIFY]` **L11** `skills/research-protocol/references/run-directory.md:71-72`, with the rest
  of its paragraph (`:73-78`, census heading 4). It carries: a run ends on the PASS or at its epoch
  limit; at the limit the open material gaps are docketed and ruled; a gap is remanded once; the
  run's one term is its chair sittings; and the engine's own stop on a plan unchanged for three
  sittings stays as written.
- `[MODIFY]` **L12** `README.md:115`. It carries: a run ends on the chair's PASS or at its epoch
  limit, where the bench rules what is open, and CEILING is not "verified". "Detected deadlock"
  names the per-gap mechanism this plan deletes. W1, below, holds the other texts that say a run
  ends on a deadlock.
- **Unchanged**, each true of a run whose open material gaps the bench upheld and of one whose
  every gap the bench closed, with the reason in census heading 10:
  - **U1** the derivation's reason (`record/verdict.go:149`) and the engine's (`debate.js:1108`),
    and **U2** the plan's `why` lines at the limit (`record/dispatch.go:874`, `:895`, `:897`): each
    says who was and was not dispatched, which is the same in both runs, and names no gap.
  - **U3** the `desc` of `final_sitting` and `epoch_limit_reached` (`record/dispatch.go:117`,
    `:123`), for the same reason.
  - **U4** the chair's printed line "nobody is dispatched, and the run ends CEILING"
    (`cli/chair/dispatch.go:71`): it prints for an empty plan alone, and a plan that dockets is not
    empty.
  - **U5** `cli/seat/help/outcome.md:7`, `cli/bench/outcome.go:134`, `report/assemble.go:706`: the
    limit as one of the three derivations.
  - **U6** "the run ends at its ceiling however you rule it" (`lead-judge.md:81`, `:128`;
    `debate.js:905`): the standing rule, which §III.0 applies.
  - **U7** the basis table of `report.md` (`report/layout.go:156`, `report/basis.go:54-80`): a row
    per open material gap in the first run and "none" in the second. It names no ruling; its row
    links to the board, where the gap's block holds the ruling's line (ruling 10).
  - **U8** to **U13**: the `outcome` term and the `means` of `RUN_OUTCOME_UNVERIFIED`;
    `skills/research/SKILL.md:44` and `docs/local-development.md:305`; `README.md:180`, which
    describes one shipped run's own report; the two affirmed precedents in `law/precedents.md`
    (`:111-128` is the second run's rule already, and `:130-147` does not reach a gap the bench
    ruled); and the dashboard's progress heading.

**The board's description (ruling 10).** Census heading 13 holds each carrier with the search that
finds it.

- `[MODIFY] report/layout.go:189-190`, the board's row of the report layout. The layout is rendered
  into the bench's `assemble` help and the synthesizer's definition (`report/layoutview.go:194-200`,
  `cli/bench/assemble.go:15`); the copies regenerate (`cmdtreegen`, `agentgen`).
  - `From`, "the gaps on the record and the chair's spot-checks". It carries: the gaps, the bench's
    rulings on the open ones, and the chair's spot-checks.
  - `Path`, "A lens's `mint` opens its rows, and the lens's `close` and `regrade` move them; the
    chair's `spot-check` adds a spot-check". It carries as well: a ruling of the bench's adds its
    line to the open gap it names. "No act writes it as text" stays true of the line.
- `[MODIFY] report/docs.go:188`, the board's blurb, which the run's index and the site's tab print
  (`report/docs.go:473`, `report/site.go:101`). It carries as well: for a gap still open, each
  ruling the bench made on it.
- **Unchanged:** `README.md:168` ("the board all three parties wrote") names the writers and no
  line of a block; `skills/research-protocol/references/run-directory.md:24` glosses the document
  in one line and names no line of an open gap's block; `docs/citations-and-bibliography.md:224`
  is about the `read for the sentence` line; and the two links from `report.md` to the board
  (`report/assemble.go:751`, `report/basis.go:70`) name no content of it.

**How a gap reaches the bench, and the one remand**

- `[MODIFY] scripts/agentgen/src/lead-judge.md` `:44` (the answers, and one remand per gap), `:46`,
  `:74-75` (a gap an upheld position sends back has had its one remand), `:83` (the paragraph
  naming `k` and `kMax` becomes the limit's docketing: what reaches the bench when the limit ends
  the debate, that it answers for a side, and what each side's answer does), `:89`, `:93` ("the
  run's terms — exchanges per gap, mints per lens" becomes the one term).
- `[MODIFY] red-chair.md:12` (who the dispatch readies, and that the limit dockets what is open and
  material); `fragments/blue-researcher-body.md:22` (the closing word, at an `epoch_limit`
  docketing); `fragments/lens-duties.md:9` (the raiser's closing there argues and states no text).
- `[MODIFY]` Help documents in `cli/seat/help/`: `dispatch.md` (`:15-23`), `regrade.md`,
  `closing-blue.md`, `closing-red.md`; the sentence "puts it before the bench at impasse" shared by
  `close.md`, `mint.md`, `reproduce.md`, `verify.md` and `record/demand.go:141`; and the sentences
  about stalls and spending an exchange in `retire.md`, `question-split.md`, `question-cover.md`,
  `record.md`, `amend.md`. The docket ruling's page and manual text (`cli/motion/docketrule.go`,
  `verbs.go`, `command.go`, `cli/seat/verbs.go:347-348`); what the ruling's page carries is W6,
  below.
- `[MODIFY]` What a seat's work list and refusals say, in the record package:
  - `record/available.go:278-349`, the remand item. It carries: after its remand's exchange a gap
    is in the debate like any other, and a second remand of it is refused. The lines for
    `routeRedocket` and for a gap "at its limits" go with the route and the counts. The chair's
    three rows for the epoch that holds blue out (`:323-329`), with the comment above them
    (`:310-312`): the row for a gap blue has acted on stays. The row for a gap whose raiser a
    change readies (`:327`) is reached by a material gap and by one that is not, and says of
    both that the exchange is not had there; of a material gap it says as well that the final
    sitting's plan dockets it. The row for a gap nobody is readied on (`:329`) is reached by a
    gap that is not material alone: a material gap in that state has the row of a gap the
    dispatch dockets (`routeDocket`, `:340-341`, restated for the limit), then the row of a
    docketed gap (`routeBench`, `:333`), which says the dispatch readies its parties for their
    closings. The
    comment above the docket affordance (`:83-106`) says an open gap with a ruled docketing is
    exactly a remand; it is restated: a gap the bench ruled for its raiser at the limit is open
    with a ruled docketing and is no remand, and no chair's list is built after that ruling.
  - `record/record.go:1810`, the refusal of another seat's act on a lens's gap. It carries: a gap
    that needs the bench reaches it by its author's proposal, by grade movement or by the limit's
    docket.
  - `cli/seat/closure.go:41`, the refusal of a close by a bench word. It carries the same three
    ways.
  - `cli/chair/dispatch.go:16-31`, the verb's doc: "each open material gap below its limits", and
    the paragraph that makes "docketed" and "at impasse" one fact. It carries: the verb writes a
    docketing where the limit leaves no exchange to be had on an open material gap, at grade
    movement, and for a proposal its raiser did not take.
  - `record/gapacts.go:196`, `:220`, comments: a gap its author never acts on is docketed by the
    limit, and the archived case at `:220` is described without the word.
- `[MODIFY] seatprobe/boards.go:374`, `:504-877` and `seatprobe/build.go:281` — the staged boards
  dock by a proposal or at the limit, and their `Why` and `Basis` text carries the three ways
  (`:374` and `:682` are W2 and W4, below).
- `[MODIFY]` The two sides' words where the bench reads them: the `means` of `SIDED_WITH_RAISER`
  and `SIDED_WITH_AUTHOR` (`record.proto:2255-2256`) and the `--for-raiser` and `--for-author` lines
  of the ruling's flag table (`cli/motion/docketrule.go:29-30`). The raiser's `means` says the
  bench applies its statement, which does not hold where its position is the gap as it stands: at
  this cause, and at a regrade proposal today. The report layout's Motions path text
  (`report/layout.go:198`) names the causes.
- `[MODIFY] terms/terms.json` — the `docketing` definition names the three causes that remain;
  `exchange` and `movement (an exchange's)` lose their impasse clauses. No term is added;
  "movement" goes only if §V 3's reader search finds its field unread.
- `[MODIFY]` Documents under `docs/` in the plugin, which hold none of the three words criterion 2
  tests:
  - `docs/propagation-and-anchoring.md:117-118`, "the run's terms terminate (exchanges per gap,
    mints per lens)". It carries: the run's one term, its chair sittings, ends it.
  - `docs/record-flow.md:64-66`, a regrade that keeps the grade "counts as an exchange that moved
    nothing". It carries: the regrade moves nothing on the board and its reason reaches blue and the
    bench; nothing counts it.
  - `docs/seat-command-triggers.md:112`, the docket ruling's row: "the tool applies the named
    side's statement … A side that stated nothing cannot win". It carries L10's meaning, and one
    remand per gap.

**Every other text on how a run ends, how a gap reaches the bench, and what a party or the bench
may do at a docketing.** Census heading 14 holds the five searches for these three subjects and
reads every hit: 183 lines in 40 files of seat and reader text, 513 lines in 105 files of shipped
Go, and 53 lines in 33 files for the word `deadlock`. Each hit is restated in this section or in
§III.2, is a generated copy that follows its source, holds at an `epoch_limit` docketing and at a
close proposal ruled at the exit for a reason heading 14 gives by letter, or uses its word in
another sense. The groups above hold most
of the restated lines; W1 to W8 hold the rest, and heading 14 names the row of every restated
line that holds none of the deleted words. A comment the searches find is restated with the code
it describes.

- `[MODIFY]` **W1** how a run ends: `README.md:158` ("Repeat until red passes or the run
  deadlocks"), the plugin `README.md:7` ("Termination is judged (red-PASS or deadlock/spinning),
  never counted") and the engine's comment `debate.js:37-43`, which names `k-max` among the run's
  terms. Each carries L12's meaning: a run ends on the chair's PASS or at its epoch limit, where
  the bench rules what is open and material; the engine's own stop on an unchanged plan ends
  UNVERIFIED; nothing detects a deadlock, per gap or per run; and the run's one term is its chair
  sittings.
- `[MODIFY]` **W2** how a contested gap reaches the bench:
  `scripts/agentgen/src/skills/adversarial-audit/SKILL.md:24` ("Contested gaps (raised, rebutted,
  re-raised) go to the bench's docket rather than grinding through more sittings"; `agentgen`
  writes the copy under `skills/`), the chair prompt's line at `debate.js:908` ("a gap's author
  proposes the act it wants … and otherwise the record dockets it for the bench"), the probe
  board's `Why` at `seatprobe/boards.go:374` ("A gap red re-raises is docket-bound") and the
  comment at `seatprobe/production.go:43-46`. Each
  carries: a gap reaches the bench by its author's proposal, by grade movement, or by the limit's
  docket; raising it again dockets nothing, and a contested gap stays in the debate until one of
  the three.
- `[MODIFY]` **W3** `debate.js:883`, `closingClause`, handed with every closing owed: "unless you
  concede it first, which ends the docketing with no ruling: the gap's raiser by closing it or
  accepting the proposal the docketing holds, its author by accepting the raiser's statement". It
  carries: a concession ends a docketing with no ruling where the seat's sitting admits the act.
  At a docketing the limit wrote, that is the raiser's close in the epoch that holds blue out and
  nothing else: every sitting of the author's after that docketing, and every sitting of the
  final epoch, admits closings alone (`record/actjudge.go:50-80`), and a concession is an act. The
  cause refuses no concession (`record/author.go:183-196` refuses at grade movement alone); the
  sitting does. The clause does not offer a seat an act its sitting refuses. The prompt goldens that
  carry the clause
  (`prompt-blue-respond.golden`, `prompt-red-lens-evidence.golden`) change and are read.
- `[MODIFY]` **W4** "the bench disposes of a docketed gap through its ruling": the lens prompt
  (`debate.js:900`, in the four lens prompt goldens), the comments at `cli/lens/command.go:7`,
  `record/record.go:1794`, `cli/bench/command.go:3` and `report/assemble.go:838`, and the probe
  board's `Why` at `seatprobe/boards.go:682`. It carries: a docketed gap is the bench's to rule,
  and no close of the minter's disposes of it there; the ruling closes the gap, or leaves it open
  — for the raiser at the limit's docketing, on a remand, and on a ruling about its grades.
- `[MODIFY]` **W5** what each party's closing states: the `means` of `EVENT_TYPE_CLOSING`
  (`record.proto:265`) and the comment on the raiser's statement on a gap about a gap
  (`record.proto:1132-1134`); `cli/seat/help/closing-red.md` (`:3`, `:9`, `:11`, `:13`, `:17`,
  `:19`) and `closing-blue.md` (`:9`, `:11`); `fragments/lens-duties.md:9` and
  `fragments/blue-researcher-body.md:22`; the verbs' comments and flag help
  (`cli/lens/closing.go:23-37`, `:41-53`; `cli/blue/closing.go:14-23`; `cli/seat/verbs.go:215`);
  the paragraph of blue's four pages that says a standing statement holds
  (`cli/seat/help/cite.md:13`, `compute.md:17`, `edit.md:58`, `retire.md:23`); and the two
  refusals of a statement where the question takes none (`record/docketing.go:693`, `:806`).
  Each carries the positions of §III.2: at the limit's docketing the raiser's closing argues and
  states no text, wording or grades, and one that states a road, or says it states none, is
  refused as at a regrade proposal; the author's closing may state its closing word; a raiser
  states text at a close proposal's docketing alone. That text is applied by a ruling for the
  raiser made where a lens sits after it, and by no ruling at the exit (ruling 12): the lines
  that say the text is "applied when the bench sides with" the raiser
  (`cli/lens/closing.go:41`, `:44`, `:50-52`; `closing-red.md:17`; blue's four pages) carry
  that condition, and the lines that say a closing with no text leaves the bench the author's
  side or a remand (`cli/lens/closing.go:53`, `closing-red.md:19`) carry as well the ruling for
  the raiser at the exit that leaves the gap open. A standing statement holds a party's act as
  it does today, whichever ruling follows. The refusals' list of questions that take no
  statement names the limit's docketing.
- `[MODIFY]` **W6** the bench's answer: the bench prompt (`debate.js:920`);
  `scripts/agentgen/src/lead-judge.md:44`, `:83`; the ruling's page, flag table and short line
  (`cli/motion/docketrule.go:17-52`) with the comment at `:176`; `docs/seat-command-triggers.md:112`;
  the `DocketRuling` and `sided_with` comments (`record.proto:2109-2113`, `:2241-2243`,
  `:2251-2252`) with the two `means` above; the comments at `record/benchanswer.go:15-22`, `:299`,
  `record/docketing.go:557`, `record/freeze.go:11`, `record/motion.go:40-41` and
  `record/passblockers.go:547-549`; and the two refusals that tell the bench how it answers
  (`record/passblockers.go:564`, `:1111`). Each carries: the bench answers a docketing by naming a
  side; the tool applies a statement where the side stated one; at the limit's docketing a ruling
  for the raiser writes the ruling and nothing else and the gap stays open, and a ruling for the
  author closes the gap with the author's word, or `not_a_defect`; at a close proposal's docketing
  ruled in the terminal or the assembly sitting a ruling for the raiser does the same and a
  ruling for the author applies the close (ruling 12). "A side wins only by what it stated"
  holds where a ruling applies text, at a close proposal's docketing ruled in any other sitting.
  "Every answer but one on a grade closes the gap" holds of no run: a ruling for the raiser
  leaves the gap open at the limit's docketing and, at the exit, at a close proposal's. The
  page's sentence that a ruling for the raiser of a gap about a gap ends what stands on the gap
  it is about (`cli/motion/docketrule.go:41`) holds of the ruling that applies the raiser's
  statement, whose word is `repaired`; the two rulings for the raiser that apply nothing end
  nothing there. The
  page's paragraph on who sits after (`cli/motion/docketrule.go:43`) carries: the raiser's
  statement is applied only where a lens sits after the ruling; in a docket sitting of the
  run's last two epochs an answer that would apply it is refused; in the terminal and the
  assembly sittings a ruling for the raiser on a close proposal applies nothing and leaves the
  gap open; and a remand is refused in each of those sittings. The refusal of an outcome over an
  unruled
  docket names the answers the exit admits, which a remand is not among
  (`record/sitsafter.go:93-113`).
- `[MODIFY]` **W7** the lock on a gap while a gap about it is docketed: `cli/seat/help/amend.md:15`,
  `close.md:15`, `regrade.md:17`, and the lock's comment and refusal (`record/gaplock.go:10-14`,
  `:37-39`). The lock and its refusal stand. The reason the texts give ("its wording and grades
  are what the bench rules on there") and the act they offer (the take of that gap's raiser's
  statement, which concedes) hold where the docketing takes a statement. Each carries as well: a
  gap about a gap is docketed by the limit at the final sitting, where its raiser's closing states
  none and every sitting admits closings alone, so the locked gap's minter concedes nothing there
  and its position is its closing.
- `[MODIFY]` **W8** `deadlock` as a fact about a gap: the comment at `cli/bench/outcome.go:31-32`
  ("a halt is on the record, and deadlock is per gap"), the comment over the outcome's retired
  fields (`record.proto:2887-2892`), the reason `migrate/eraentries.go:50-53` gives for a dropped
  field, and test text (`debate.test.mjs:320`, `:328`; `harness.mjs:6`; the fuzz's
  `fuzz_test.go:6851`, `:7153-7158`, `:7234`, `:9032`). `lead-judge.md:89` is in the group above.
  Each carries: how a run ended is the verdict's to say, from the board and the limit; nothing is
  detected per gap.
- **Unchanged**, with the reason census heading 14 gives each line by letter: 107 of the 183 text
  lines and 351 of the 513 code lines. The reasons are eleven. Most lines stand on four of them:
  the text is conditioned on a statement a closing states, and the raiser's closing at the limit's
  docketing states none; it names an act that concedes, which the sitting's rule and not the cause
  admits or refuses; it is about a proposal, grade movement, a petition or a position; or it says
  what a docketing is, who owes closings on it and in what order the bench rules, which holds at
  every cause but grade movement.

**The engine**

- `[MODIFY] debate.js` — the `maxRounds` refusal (`:52-57`), whose sentence on the run's terms
  names the one that stays; L4, L9, L10, W1, W3, W4 and W6 above; the judge, blue and
  bench prompt lines and the comments that name impasse (census heading 4). The closings-only
  clause (`:889`) already says what holds.
- `[MODIFY] debate.py` — its generated regions follow `enginegen`. Its `maxRounds` refusal
  (`:15-21`) names the PASS and the epoch limit and no per-gap term, and stays (census heading
  14). Its loop is not edited. At the limit it takes a path `debate.js` does not: it
  convenes no terminal sitting, so after the closings its chair sits again, that plan readies
  nobody, and the one assembly sitting, which the record convenes on every standing docketing
  (`record/benchsitting.go:125-134`), rules them all (`debate.py:477-494`, `:557-562`). The script
  hands the bench nothing about the rulings: the seat's work list does. Read, not run; §V 2h, §V 8
  and §V 10 are the checks. §IV R12 is what they leave open, and it is decided at Phase 0's stop
  (ruling 11).

### III.4 Tests, fuzz, goldens

Paths under `tools/internal/` unless prefixed.

- `[DELETE]` Tests whose subject is the terms; `[MODIFY]` those on the counted remand, rewritten to
  ruling 1 (census heading 5 lists both by name, with each one's verdict).
- `[MODIFY]` 87 test files dock a gap with `DOCKETING_CAUSE_IMPASSE` as a fixture (`git grep -l
  'DOCKETING_CAUSE_IMPASSE' -- '*_test.go'`). They move to a proposal docketing through one shared
  helper, `[NEW]` and written first. The sweep changes how a test reaches its docketing. It
  changes an assertion only where the test reads what the fixture itself wrote: a count of
  exchanges, a plan's `why` line, the docketing's cause or its pair. A proposal docketing needs an
  exchange on the gap first (`record/proposal.go:189`, `requireExchangedOn`) and holds a proposal,
  so those readings differ; an assertion on the test's own subject does not change (§V 3). A
  test that needs a tool-written docketing with both closings uses the final sitting.
- `[MODIFY]` 54 test, golden and simulator files reach the limit as it is today (census heading 9
  lists each with its hit count). Those whose subject is who sits and what is docketed there are
  restated by hand, never swept: `record/epochlimit_test.go`, `record/m38heldout_test.go`,
  `record/sitsafter_test.go`, `cli/epochlimitexit_test.go`, `cli/finalclosings_test.go`,
  `cli/exitdockets_test.go`, the simulator's limit cases (`tests/simulator/debate.test.mjs` and its
  relay fixtures) and the golden `record/testdata/seeded_sitting_delivery_answers.golden`. The
  rest are read for a changed `why` line or cause word.
- `[MODIFY]` Tests whose subject is an archived impasse ruling or remand, which the translation
  drops (§III.5). Each fails at `go test` until it is rewritten, and each is rewritten to what the
  migrated record holds:
  - `record/m37replay_test.go`: the five tests on m37's dockets and its remand (`:38`, `:151`,
    `:177`, `:197`, `:313`) lose their subject with the archived rulings; `:544`
    (`TestGradeMovementWaitsOnTheLensToo`) is rewritten to §III.2's deferral; `:256`
    (`TestAComputationOrAFateIsMovement`) goes with the movement bookkeeping if §V 3 finds it
    unread. The other eight read the lens's turn and the work lists and stay, on the migrated
    record. This split is by the tests' names; each is read when it is rewritten.
  - `record/m38replay_test.go`: its helper `remandedAbout` (`:180`) stages a gap "stalled to
    impasse under the default terms" and remanded; it stages the remand on a proposal docketing,
    and the three tests that use it (`:30`, `:147`, `:192`) keep their subject, the lens's turn.
  - `record/m38heldout_test.go`: its archive cases stay (who is held out and who is readied); the
    case that stages a board "at impasse" (`TestADocketInTheHeldOutEpochAwaitsBothClosings`,
    `:160`) is restated for the limit's docketing. Its two tests of a remand that waits on held-out
    blue stage a material gap. `TestARemandWaitingOnBlueIsNotOwedInTheHeldOutEpoch` (`:308`)
    stages the state in which nobody is readied on the gap, which ruling 5 dockets in that
    epoch: it is rewritten to assert the `epoch_limit` docketing, both closings owed and the
    chair's row of a gap the dispatch dockets, and it gains a case with the gap not material,
    which asserts what the test asserts of every gap today: off `remand_owed`, the line and the
    row saying the exchange cannot be had, the PASS held.
    `TestAChangeUnderNoGapsNameLeavesARemandWaitingOnBlueInTheHeldOutEpoch` (`:370`) stages the
    state in which a change readies the raiser, and keeps what it asserts of that epoch: the
    lens readied on the change, blue held out, no remand owed and nothing docketed. Its `why`
    line and its row are restated, and it gains the next plan, the final sitting's, which
    dockets the gap.
    `TestAHeldOutPlanListsARemandWhoseAuthorIsALens` (`:422`) keeps its subject and its
    assertions; its remand is staged on a proposal docketing.
  - `record/migrate/partbresidue_test.go`: `TestEachArchivedDocketingStatesWhetherItsGapWasAtImpasse`
    (`:254`) and its table `wantImpasseAtRow` are deleted; `TestArchivedRegradesUnderADocketingAreKept`
    (`:142`) is restated for the regrades that stay once their docketing is dropped.
  - `record/migrate/docketingarchive_test.go`: `wantDocketings` (`:94`) becomes, per run, the
    docketings dropped and the one that stays (m29's grade-movement row).
  - `scorecard/remanded_test.go` (`:36` stages an impasse docketing; `:65` reads the bench's card
    off it): restaged on a proposal docketing. `report/archived_test.go` (`benchConvenedOn`,
    `:45-47`, which seats the bench on an archived run's docketed gaps): restated for the gaps the
    migrated record still dockets.
- `[NEW]` The close proposal at the exit (ruling 12): the record test of §V 2p, written before
  `positionsAt` changes and red until it does. `[MODIFY]` the tests that pin today's answers
  there, each restated by hand and none swept:
  - `cli/sitsafter_test.go`, `TestNoRaiserStatementLandsWhereNoLensSitsAfter` (`:33`): its
    docketing holds a close proposal with the raiser's text stated. The rows for the docket
    sittings keep what they assert, the refusal in the last two epochs among them. The rows for
    the terminal sitting and the assembly assert the cell: `--for-raiser` lands, the record
    holds no bench edit and no closing word, and the gap is open. Its last case, the raiser's
    text already standing at the terminal sitting (`:88-116`), asserts the ruling alone and the
    gap open.
  - `cli/exitdockets_test.go`: the skipped case "red's side, with no red closing" (`:75-77`) is
    written: at the assembly a ruling for the raiser of a close proposal whose raiser filed no
    closing lands and leaves the gap open.
  - `cli/gapongapsits_test.go:22` rules in a docket sitting of the held-out epoch and keeps its
    refusal; it moves with the fixture sweep alone.
- `[NEW]` The board's line (ruling 10): `TestTheBoardStatesEachBenchRulingOnAnOpenGap` in
  `report/`, which is §V 2o, written before `boardSection` changes and red until it does.
  `[MODIFY]` the tests whose fixture holds a bench ruling on a gap that stays open and which read
  the board, by census heading 13: `report/assemble_integration_test.go` (`:126-140` remands G1 and
  `:170` reads `docket.md`; `:472-483` the same in its second test) gains the line in what it
  asserts of `docket.md` (`:225`) and in what `report.md` never carries (`:216`);
  `report/seatinput_test.go` (`:152-161`) renders a board with the line and gains no case, the
  line holding no seat's text. The other eighteen test files that read the board or name
  `docket.md` render no board with a bench ruling on an open gap, and are unchanged. Each reads a
  block by substring, so none pins a block whole today; §V 2o does, for a gap with no ruling.
- `[MODIFY]` Assertions that pin the words of a text §III.3 restates. Each is rewritten to the
  restated text before the text changes, and is red until it does: `report/assemble_test.go:99`
  (the gloss of a CEILING), `report/conductplacement_test.go:90`, and
  `tests/simulator/debate.test.mjs:326` (the assembly prompt's clause).
- `[MODIFY]` **Fuzz** (`tools/releasegate/fuzz/`). Census heading 11 names every tally of the sweep
  as kept, re-keyed or deleted, and this plan follows it row for row:
  - `fuzzRunConfig` loses two parameters; the sweep's time bound moves to the sitting limit Phase 0
    measures.
  - Re-keyed, the path surviving under the new cause: `docketing:epoch_limit`,
    `answer:epoch_limit:raiser`, `answer:epoch_limit:author` and `conceded:raiser:epoch_limit`;
    `gog:author_word`, which keeps its key and is described for the new cause; and the
    docket-order oracle with its count. The oracle's rule holds of an `epoch_limit` docketing of
    a gap blue authors whose raiser's sitting in the epoch that holds blue out was admitted: that
    lens has sat on blue's last act. It does not hold of a gap about a gap, whose author lens may
    act in that epoch with no audit before the final sitting's docket, nor of a gap whose raiser's
    sitting there failed. The oracle names which of the three a docketing is by the record's
    fields, fails on the first kind alone, and counts the other two apart (census heading 11).
    A docketing written in the epoch that holds blue out is written only where no turn of the
    raiser's stands on the gap (ruling 5), so the oracle's failing condition, a turn come and
    not sat, is not met by it; the two kinds the rule does not cover are dockets of the final
    sitting.
  - The staged test `TestAHeldOutPlanListsNoRemandThatWaitsOnBlue`
    (`partygatesstaged_test.go:141`) keeps its subject and its assertions: blue's cut readies
    its remanded gap's raiser in the epoch that holds blue out, the state ruling 5 leaves to the
    lens's turn, so that plan lists no remand for it and dockets nothing.
  - Kept whole: the gates written inline in `judgeSweep`, `lifecycleTally.gates()` and
    `readingTally.gates()`. None is removed (§V 6).
  - Deleted, each with its product path: `answer:impasse:remand`,
    `unstated_side_refused:impasse:raiser`, `conceded:author:impasse`. No other key leaves the
    tables.
  - Added, with ruling 12's cell: `bench_close_raiser_left_open`, in `partyGateKeys`, which
    counts a ruling for the raiser on a close proposal made in the terminal or the assembly
    sitting that wrote no closing word and no bench act and left its gap open. The exit's drive
    (`ruleDocketAtExit`, `fuzz_test.go:11612`) reaches it on a close proposal standing at the
    limit; it is tied to its seed by `partyMust`.
  - `bench_no_lens_after_refused` is kept. The verb reaches that refusal in a docket sitting of
    the last two epochs alone (`bench_sitting:held_out`), the exit applying no text, so its
    drive rules a close proposal's docketing there.
  - `unstated_side_refused:proposal:raiser` is kept and is counted in a docket sitting alone:
    at the exit a close proposal's raiser is stated by the record. The drives answer from
    `record.PositionsOf` (`proposal_test.go:150-178`, `partydrive_test.go:957-966`), so they
    follow the cell; which sitting each seed rules its close proposal in is not read to the
    sitting, and a gated key left at zero is a red sweep (§V 6).
  - Two of the seventeen party oracles (`partygates_test.go:115-133`) model a ruling for the
    raiser as its statement applied, a regrade proposal's excepted: `oracle:side_stated_nothing`
    (`:648-650`) and the mark that such a ruling ended what stood on the gap it is about
    (`:645-647`). Each excepts as well the two rulings whose raiser's position is the gap as it
    stands: the limit's (ruling 4) and a close proposal's at the exit (ruling 12).
    `TestThePartyOraclesCountAPlantedDefect` gains a planted stream for each, counted at zero.
    `oracle:statement_applied_no_lens_after` is unchanged and holds the invariant both rulings
    rest on.
  - Kept with a moved drive: the 28 keys that need a docketing whose raiser states text, wording or
    grades, and the second remand's refusal. Their drives reach the docketing by the author's close
    proposal, which the raiser leaves untaken, where today they stall the gap to impasse; the
    second remand is driven by two proposal docketings of one gap.
  - A tally is never deleted for being unreached. Where Phase 0 or the pull request's CI shows a
    kept key at zero, the key gets a forced step on its seed, tied to the seed by `partyMust`
    (`partydrive_test.go:29-41`) so that the seed's run is red when the key is short.
  - `limitSeed` (`forcedseeds_test.go:30`) drives the exit. Its forced limit becomes 3, the
    smallest that reaches both of the limit's dockets (census heading 11), and its run must count
    each of `docketing:epoch_limit`, `answer:epoch_limit:raiser`, `answer:epoch_limit:author`,
    `conceded:raiser:epoch_limit`, `final_sitting_closings:red`, `final_sitting_closings:blue`,
    `bench_sitting:terminal` and `remand_no_parties_after_refused`, by the same table.
  - `TestEveryProposalGateKeyIsOneItsCountersWrite` (`proposalgates_test.go:234`) lists the causes
    and the drives' keys and is edited with the tables; it fails on a key no counter writes.
  - The directive weights that keep both VERIFIED and CEILING in the sweep are re-measured
    (Phase 0).
- `[MODIFY] tools/devcmd/enginegen/py_test.go` — `TestDebatePyCompilesAndSimulatesWorkflowPrimitives`
  (`:15`) gains a scenario for the limit (§V 10): its scripted plans are a final sitting that keeps
  two closing parties, then an empty plan with `ceiling` true.
- `[DELETE] capture/docketorder_test.go`, with the audit it tests; `capture/lensturn_test.go`
  loses `seedKMax1` (`:131-139`) and its assertion that capture runs the audit (`:87-90`). Three
  tests in `record/` read `EarlyDockets` and lose the read with it: `m37replay_test.go:125`,
  `m38replay_test.go:91-99` with the clause of its comment at `:26` that names the audit, and
  `sittingdeliveryrender_test.go:332`.
- Goldens regenerated at `-count=1` and every changed line read; each affected `--help` read before
  and after. The simulator's prompt goldens (`tests/simulator/testdata/prompt-*.golden`) change
  with W3, W4, W6, L9 and L10: the blue, lens, chair and judge prompts. No golden holds a rendered
  board (census heading 13: the board's two sub-headings are
  in `report/assemble.go` and in no other tracked file outside `plans/`, `run-archive/` and
  `research/`), so ruling 10 changes one golden, by the board's row of the report layout:
  `difftest/testdata/manual_runs_every_help_page_live.golden:207-208`, with the generated copies
  `cli/seat/help_gen.go:16`, `agents/lead-judge.md:361-362`, `agents/blue-synthesizer.md:1112-1113`
  and their `agents-claude/` twins. The line itself is pinned by the strings of §V 2o.

### III.5 Migration

The translation drops each archived impasse ruling and states the residue (ruling 8).

- `[MODIFY] internal/record/migrate`, with one `[NEW]` translation at the new epoch and its test:
  - `runConfigDrops` gains `k` and `kMax` (the manifest records each dropped key and value).
  - **Archived impasse docketings: 33 in 13 archives** (census heading 7 names the runs). The live
    record has no cause for them, and none is kept for history: a docketing written mid-run on a
    count is not one the limit wrote, so it does not take the new cause either. The translation
    drops each impasse docketing, and the manifest names each one dropped.
  - **The word is refused before any rule runs.** Once the enum holds no `impasse`, the decoder
    (`recordsql/decode_gen.go:2730`) and `enumValue` (`migrate/valuerenames.go:40-45`) refuse the
    word in a source from epoch 86 on, and three native rows hold it (2026-12-09
    great-wall-leo-visibility, one; 2026-12-17 great-wall-leo, two). The translation therefore
    writes such a row as no event before the row is decoded against the live enum. `valueRenames`
    gains no entry: no live cause stands for the word.
  - **What hangs on a dropped docketing**, after the pattern of translations 3 and 4
    (`migrate/docketing.go:14-39`). The two closings and the bench's ruling go with it. Each of
    these goes where the live rules refuse it on the migrated record, and the manifest counts each
    kind beside `DocketResidue`: the acts the ruling applied (the raiser's text as an edit, a
    closing word, a regrade); a remand that answers the docketing; the bench's dispatch rows and its
    sitting for that docket occasion; a spot-check or an inquiry check that names a gap the dropped
    ruling closed; and a chair PASS, with the outcome recorded after it, that stood on a gap a
    dropped ruling closed. Replay judges every row it writes, so one of these left standing
    against the live rules fails `TestEveryArchivedRunMigrates` on its archive.
  - **Residue, stated:** in those 13 migrated records the gaps the bench ruled at impasse read as
    the debate left them before the docketing, and a migrated run's outcome can differ from the one
    it shipped with. Stored plans keep the `docket` entries, `blockers` and bench party they were
    stored with for a dropped docketing: those are not `why` strings, nothing reads them after
    migration, and no gate does. One tool-written docketing is left in the whole archive (m29's
    grade-movement row), and it stands unruled at its run's end
    (`migrate/docketingarchive_test.go:198-204`): no migrated archive holds a bench ruling on a
    docketing, so no archived board holds the line of ruling 10 (census heading 13; §V 7). The
    shipped reports in the archives are unchanged files and remain the record of what each run
    said.
  - **Remands.** Six archives hold one remanded gap each and none holds a gap remanded twice (each
    archive's stored `remand` view; census heading 9). A remand that answers a dropped docketing is
    dropped with it and named. Ruling 1 therefore refuses no archived ruling; §V 7 asserts it on
    the migrated records.
  - Stored plans hold "at impasse" and "(N stalled)" `why` strings under the plan key; one plan
    translation, after the pattern of `planverdict.go`.
  - `DocketingCauseAt`'s fallback (anything not grade movement is impasse, `archivedocket.go:13-30`)
    is deleted. Census heading 7 reads that it overwrites a native proposal docketing's cause;
    §V 7 holds the test, a staged native proposal docketing that migrates with its cause.
- A test per translation on an archived run, per the repository rule; `TestEveryArchivedRunMigrates`
  passes. The archive tests whose subject is dropped are in §III.4.

### III.6 Phases

- **Phase 0, measurement, not merged; it ends in a stop (ruling 11).** Output: the sweep's new
  bound; for each tally census heading 11 keeps, whether a sweep with the two terms out of reach
  still reaches it; the smoke's N; and the cost of the docket. Phase 0 decides no deletion: the
  three keys that go are named in §III.4 by the product path each counted.
  - *The fuzz.* A draft pull request that sets the sweep's `k` and `kMax` out of reach and reads
    CI's four fuzz parts and tally: run time per seed, which tallies read zero, and the
    VERIFIED/CEILING mix. A kept tally at zero gets the drive census heading 11 names for it.
    The draft runs main's code with the counts out of reach, so it holds no limit docket: its run
    time includes every sitting up to the limit and leaves out the closings and the rulings ruling
    2 adds at the exit, and its tallies are read for the keys that need no `epoch_limit`
    docketing. The figure bounds the sweep from below. The run time with the docket is measured
    on the pull request's final head (§V 6) and set beside it (§V 12).
  - *The smoke's N.* From each archived smoke run that stores its plans: the sitting of blue's
    first answer, of the first re-audit, and of the PASS or the limit. Of the 18 that do, 9 reached
    sitting 12 and the 8 that passed did so at sittings 2 to 12 (census heading 9), so `--k-max 2`
    did not keep a smoke short. Then at most three universe smoke runs on main with the counts set
    out of reach, each on the Claude subscription alone, which is confirmed before each launch, at
    `--max-epochs` 3, 4 and 5: N is the smallest at which the run has a blue
    answer, a raiser's audit of it and a material gap open at its final sitting, with each run's
    cost beside it. The run at 3 also measures §III.0's reading that blue does not answer there.
  - *The docket's cost.* Per measured and archived run that ended at its limit: the material gaps
    open at its final plan (n), and the lenses that raised them (l). The docket adds a closing
    sitting for each of the l lenses and one for blue, or two each where gaps are docketed in the
    epoch that holds blue out and again at the final sitting (ruling 5: the lens's sitting in that
    epoch is an ordinary one it may have had anyway), and n rulings in one terminal sitting. From
    the 13 archives with impasse docketings: the wall clock of a closing and of a ruling, from the
    sittings' own spans, and the turns a ruling takes. Stated at n = 1, 5 and 9, with whether nine
    rulings fit one bench sitting under its turn bound (`maxTurns`, 430,
    `scripts/agentgen/main.go:103`), read twice: for `debate.js`'s terminal sitting, which the
    assembly sitting follows, and for `debate.py`'s assembly sitting, which nothing follows (§IV
    R12).
  - *What the figures decide, and who decides.* Phase 0 ends in a stop (ruling 11). Its figures go
    to the owner as one table, and Phase 1 does not start before the owner's word on it:
    - the docket's cost at n = 1, 5 and 9 gaps: closing sittings, rulings, and the wall clock of
      each;
    - the turns a ruling takes, read against the bench sitting's bound of 430 turns twice, for
      `debate.js`'s terminal sitting and for `debate.py`'s one assembly sitting, with whether nine
      rulings fit each;
    - the fuzz's run time per seed, the VERIFIED/CEILING mix and the kept tallies left at zero;
    - the smoke's N, with each measured run's cost. By ruling 3's reading N is at least 4; the
      forced limit of 3 on the fuzz's `limitSeed` (§III.4) is that seed's and not the smoke's.

    The plan holds a rule for N and for the sweep's bound, which the figures fill in. It holds none
    for the docket's cost and none for `debate.py`: whether the cost is carried as measured, and
    what `debate.py` does where nine rulings do not fit its one sitting, are decided at the stop,
    on the figures (§IV R8, R12). A decision there that changes this plan is written into it, and
    the amended plan passes the auditor gate again before Phase 1's first commit (§V 11). §V 12
    is the check.
- **Phase 1, the removal, after the owner's word on Phase 0.** §III.1 to §III.5 land in one pull
  request (ruling 7), with one epoch bump and no record in which both `impasse` and `epoch_limit`
  are live causes. The fixture helper, the board's line (ruling 10) and the fuzz bound land first
  inside the pull request as their own commits. The line's commit carries every case of §V 2o
  but two: the `epoch_limit` one, which lands with the cause, and the close proposal ruled for
  its raiser at the exit, which lands with ruling 12's test in `positionsAt`.
- Nothing here is independently shippable ahead of the rest except Phase 0's measurement.

## IV. Risk & Mitigation

| # | Risk | L × I × cost to mitigate | Mitigation |
|---|---|---|---|
| R1 | The fuzz sweep's run time and its VERIFIED/CEILING mix rest on `k=1, kMax=2`; without them runs go to the sitting limit, each docketing every open material gap there, and the sweep outgrows its budget or loses an outcome | high × high × medium | Phase 0 measures it in CI before any removal; the sweep's sitting limit is set from that measurement |
| R2 | The bench's mid-run paths are exercised less: a docket sitting the plan convenes, an applied ruling for the raiser and its audit, a remand and its exchange are reached only by a proposal or grade movement, and no smoke reaches them; a low-limit smoke seldom reaches a PASS. A kept tally whose drive is rewritten can go unreached and be dropped to make CI green | medium × medium × low | Census heading 11 names every tally as kept, re-keyed or deleted, and a key leaves the tables only with its product path. §V 6 holds the pull request to that: the tables' diff against main removes the three named keys, no other key and no gate of the sweep's other tables, each kept key is gated and reached on the final head, and a seed's run short of a key `partyMust` ties to it is red. Development-configuration runs keep the shipped limit |
| R3 | A routing conclusion taken by reading is wrong | medium × high × low | Each is a record test written before the deletion: a remanded material gap (§V 2i), grade movement's deferral (§V 2j), blue under a limit of 3 and of 4 (§V 2k), the docketing in the epoch that holds blue out (§V 2c), the no-progress valve on a gap blue ignores (§V 2m). Census heading 12 lists every claim taken by reading with its check, and the census is re-run at build |
| R4 | The 87-file fixture sweep changes what a test means, not only how it dockets | medium × medium × medium | One helper, reviewed alone; the sweep's commit changes docketing calls, and an assertion only where it reads what the fixture itself wrote (an exchange count, a `why` line, the cause or the pair), each of which §V 3 reads off its diff; a test that asserted impasse-specific behaviour is in the named list and is rewritten by hand, never swept |
| R5 | A migrated archive no longer replays, or replays to a different outcome silently | medium × medium × medium | The manifest names every dropped docketing and remand and counts each kind of dependent; `TestEveryArchivedRunMigrates` and a per-run outcome table in the pull request state each change (§V 7) |
| R6 | A non-converging run now has only the sitting limit between it and unbounded spend | low × high × none | Unchanged from today in every measured run: the sitting limit is what ended all five; `setup` keeps refusing a limit below 1 and offers no "none" |
| R7 | Seat text loses a duty along with the vocabulary, or a text about the limit is left saying what no longer holds | medium × high × low | Each changed paragraph goes to gblock as before and after; each affected help page is read before and after; §V 9 is the check on the limit's texts, restated and unchanged |
| R8 | The docket's cost lands on every run that ends at its limit: up to nine rulings in one bench sitting, each with a four-part opinion, and a closing sitting or two for each raising lens and for blue (ruling 5). No bound on the items of one bench sitting exists but the seat's turn bound of 430; a sitting that ends short leaves docketings standing | high × medium × low | Phase 0 states the cost at 1, 5 and 9 gaps before anything is built, and the figures go to the owner, on whose word Phase 1 starts (ruling 11; §V 12): whether the cost is carried as measured is decided at that stop. In `debate.js` the assembly sitting follows the terminal one, is convened on every standing docketing (`benchsitting.go:125-134`), and is sat again while no outcome is on the record, which `requireBenchMotionsRuled` refuses while a docketing stands (`debate.js:1174-1188`): a short terminal sitting delays rulings across up to three more sittings and loses none, and past three in a row the engine stops with an error and the run has no outcome. §V 2h is the check on the record and §V 10 in the simulator. `debate.py` is R12 |
| R9 | The bench rules gaps on which no exchange was had (about half of the gate-holding gap-sittings were gaps raised in the last sitting), on a mint and two closings, and a ruling for the author closes in the shipped report a gap blue never answered in it | medium × medium × low | Ruling 4 lets the bench uphold such a gap, which leaves it open; each ruling carries its review flag, printed beside it in `debate.md` (`report/assemble.go:1226-1231`; §V 2g asserts the flag is printed) |
| R10 | Ruling 1 refuses at replay a second remand an archive holds | low × medium × low | None found: no archived gap holds two remands in the records as stored (§III.5). §V 7 asserts it on each migrated record, and `TestEveryArchivedRunMigrates` fails on a refused ruling |
| R11 | A reader of `report.md` cannot tell an open material gap the bench upheld from one that ruling 6 leaves with no ruling on whether it holds: the two have the same rows there, and `report.md` carries the subject alone | medium × low × low | The basis table's row for each links to the board, where the gap's block holds one line per bench ruling on it (ruling 10; §III.2): the upheld gap's line says "for raiser" with `epoch_limit`, or with `proposal` and the act `close`, and the other's says `grade_movement`, or `proposal` and the act `regrade`. `judgments.md` holds the row each line names, with the opinion (`report/motions.go:24-34`). §V 2o pins the line for each kind of ruling and for a gap with none; §V 2g assembles both kinds of gap from one record and asserts each line and each row; §V 8 reads both kinds off the live run |
| R12 | `debate.py`, the second harness's engine, convenes no terminal sitting and sits the assembly once with no second sitting (`debate.py:557-562`). Under ruling 2 every run it ends at its limit puts every ruling into that one sitting, and under Antigravity a run with a lens ends at its limit or UNVERIFIED (`docs/local-development.md:304-305`). A sitting that ends short leaves docketings standing, the outcome refused, and the run with no outcome and no assembled documents | medium × high × medium | §V 2h shows the record convenes the assembly sitting, with no terminal sitting before it, on every standing docketing; §V 10 runs the script through the limit on scripted plans; §V 8 runs it live under Antigravity where the box has the sign-in. Not covered by any check: that a seat rules nine docketings inside that one sitting. Phase 0's turns-per-ruling figure is read against the bound of 430 for it and goes to the owner at Phase 0's stop, where what `debate.py` does about it is decided on the figure (ruling 11; §V 12). A terminal sitting or a second assembly sitting in `debate.py` is new engine design, and this plan designs neither |
| R13 | Ruling 12 reaches the terminal and the assembly sittings and no other. A close proposal the plan of the epoch that holds blue out dockets with both closings in is ruled in that epoch's docket sitting, where the record admits the answer for its author alone, but for a raiser's text the report already carries: a close proposal blue files one epoch before the last it acts in still closes its gap. And at the exit a ruling for the raiser leaves open a gap whose stated text the report already carries, which that ruling closes `repaired` today. Both are read, not run | medium × medium × low | Both are stated under "Decided here and disclosed" (§III.0) and in the positions rows and the cell's table (§III.2); L10 and W6 tell the bench which answers each sitting admits, so no prompt offers one the record refuses. §V 2p drives the three kinds of sitting against the three states of the raiser's closing; §V 8 counts the gaps a live run's close proposals left, by the sitting that ruled each |

## V. Verification Plan

Every Go command runs with the seat environment cleared: `unset $(env | grep -o '^FEOV_[A-Z_]*')`.
Items are numbered, and item 2's tests lettered, so that a reference elsewhere in this plan or in
the census names one check. Census heading 12 lists every claim taken by reading with the item
that fails when the claim is false.

1. `go -C scripts run ./check` on the final tree: read the `N gate(s): P passed, F failed` line.
2. Record tests written BEFORE the deletion, red on main where they state the new rule. Each
   drives the record through the dispatch and the seats' verbs, as a run does. They live in
   `internal/record` unless a package is named.
   - **2a.** A material gap with any number of unmoved exchanges routes to debate before the limit
     and is never docketed on a count.
   - **2b.** At the final sitting every open material gap with no docketing or proposal on it is
     docketed with cause `epoch_limit`, its raiser and its author owe closings, and the plan keeps
     exactly those parties; a gap that is not material is not docketed; a moved gap is docketed for
     its grade movement and for nothing else.
   - **2c.** In the epoch that holds blue out, a material gap that waits on blue's act is docketed.
     Blue is readied for its closings alone and the raiser's lens for an ordinary sitting; the
     raiser's close of the gap there ends the docketing; the bench is not convened there; and the
     next plan is the final sitting's. With a second gap docketed at that final sitting, blue and
     the lens each owe a closing in both epochs. The ending a sitting early fires only where no
     material gap waits on blue. A remanded gap whose exchange waits on blue, and on which the plan
     readies nobody, is docketed there where it is material, and stays open and off
     `remand_owed` where it is not. The test asserts
     ruling 5 as its two plans and nothing wider:
     - a gap about a gap, whose author is a lens, is not docketed in that epoch; it is docketed at
       the final sitting, also where its author lens has acted on it in that epoch and no audit of
       that act follows;
     - a remanded material gap blue has not acted on, whose raiser a change naming no gap readies
       in that epoch, is not docketed there: the plan readies the lens on the change, lists no
       remand as owed and dockets nothing, and the next plan, the final sitting's, dockets the
       gap;
     - a gap blue authors on which its raiser's turn stands in that epoch, blue having answered
       it in the epoch before, is not docketed there and is docketed at the final sitting;
     - a remand whose author is a lens is listed as owed in that epoch and its parties are readied;
     - no sitting of the author's after an `epoch_limit` docketing admits its take of the raiser's
       statement: blue's is refused by the sitting's rule in that epoch, and either party's at the
       final sitting.
   - **2d.** At the terminal sitting a ruling for the raiser at an `epoch_limit` docketing lands,
     writes no text, closing word or act on the gap, leaves it open with its ruling, and places the
     ruling tombstone; a ruling for the author closes the gap with the author's word, or
     `not_a_defect` where its closing states none; a remand is refused by `requireSitsAfter`'s
     existing words.
   - **2e.** A gap ruled at its `epoch_limit` docketing is not docketed again. The outcome derives
     CEILING after the rulings in both runs: the one where an upheld gap stays open and the one
     where the bench closes every gap, each with the derivation's reason as it stands today
     (`verdict.go:149`).
   - **2f.** A material gap that a grade-movement docketing or a proposal holds at the final
     sitting gets no `epoch_limit` docketing; the terminal sitting rules what holds it (ruling 6).
     Where that is grade movement or a regrade proposal, each answer leaves the gap open and the
     outcome derives CEILING over it. Where it is a close proposal, the terminal sitting rules it
     for a side and refuses a remand, and the outcome derives CEILING after either answer; the
     cell itself is 2p's.
   - **2g.** In `internal/report`: the documents assembled from one record that ends at its limit
     with a gap ruled for its raiser, a gap ruled for its author and a gap a regrade proposal held
     (ruling 6). `judgments.md` prints each docketing's row with its cause, its ruling's word and the
     opinion, and the proposal's row for the third; `debate.md` prints each ruling with its review
     flag; the upheld gap and the third keep their rows in the risk matrix, the basis table and the
     board's open gaps; on the board the upheld gap's block holds the line of its `epoch_limit`
     ruling and the third's the line of the proposal's ruling (ruling 10), and `report.md` holds
     neither line; a fourth gap, whose close proposal the terminal sitting ruled for its raiser
     (ruling 12), is open in the same three places, `judgments.md` prints "ruled for raiser" on
     its proposal's row, and its block holds the line naming the proposal and the act `close`;
     the gap ruled for its author is in the closure index with the author's word; and
     `run.md` prints the restated meaning of CEILING (§III.3, L1). A second record, in which the
     bench closes every gap, prints the same meaning and "none" for the open material defects.
   - **2h.** A terminal sitting that rules only the docket's first leaves the rest standing; the
     assembly sitting is convened on each and the outcome is refused until each is ruled. The same
     with no terminal sitting at all, which is `debate.py`'s path: after the closings the chair's
     next plan readies nobody and says `ceiling`, and the assembly sitting alone is convened on
     every standing `epoch_limit` docketing and rules them in the order written.
   - **2i.** A remanded material gap readies its author, then its raiser, and carries
     `remand_owed`; its `remand_stage` reads `owed` until the author acts on it and `spent` from
     that act, before the raiser's re-audit; a second remand of it is refused where the first
     answered a proposal docketing below any count, and an upheld position naming it is refused;
     two remands in one sitting are one.
   - **2j.** A moved gap's lens audits once after the regrade that moved it, and the next plan
     dockets the movement; where the minter's own regrade moved the grades and blue has not acted
     since, the movement is docketed by the next plan with no audit between; at the final sitting
     it is docketed at once. The order the deferral is for is driven by name: a lens's regrade
     crosses the movement in epoch e; blue answers the gap later in e; the plan of e+1 readies
     that lens, and no other party, on the gap and dockets nothing; the lens's sitting in e+1 is
     the audit; and the plan of e+2 dockets the movement. The sitting that made the regrade is not
     the audit: a plan written after it and before the lens sits again dockets nothing.
   - **2k.** Under a limit of 3, on a board whose first gaps are minted in epoch 1: no plan readies
     blue for an answer and no engagement sits it, epoch 2's plan dockets each material gap (ruling
     5), and the run holds no answer of blue's. Under a limit of 4 the same board has blue's answer
     in epoch 2, the raiser's audit in 3 and the docketing in 4.
   - **2l.** `DecodeRunConfig` refuses a config that states `k` and one that states `kMax`; in
     `internal/cli`, `setup` refuses `--k` and `--k-max` and writes a config with neither key.
   - **2m.** Over a material gap blue sits on and never acts on, each epoch's plan states one more
     exchange than the last, so no two plans in a row share a key and the engine's no-progress
     stop does not end the run before the limit dockets the gap.
   - **2n.** One staged record holding a ruling for the raiser at an `epoch_limit` docketing and
     one made in the terminal sitting at a close proposal's docketing (ruling 12), each read
     by each reader outside the document set, in its own package (`dashboard`, `scorecard`,
     `graph`, `verify`, `capture`, `view`): each counts it once as ruled, by the word "for raiser",
     with no closing word, and none reads it as a bench closure. Capture's precedent row and the
     scorecard's row are asserted present (ruling 9).
   - **2o.** In `internal/report`, `TestTheBoardStatesEachBenchRulingOnAnOpenGap`: the board
     (`boardSection`) rendered from records driven through the dispatch and the seats' verbs, which
     between them hold an open gap for each case of ruling 10. Each block is asserted whole, as one
     exact string.
     - One line each, built from the ruling's row: a gap ruled for its raiser at its `epoch_limit`
       docketing; a gap remanded at a proposal docketing; a gap whose regrade proposal the bench
       ruled for its author, and one it ruled for the raiser; a gap whose close proposal the bench
       ruled for the raiser in the terminal sitting (ruling 12); a moved gap whose grades the
       bench kept, and one it restored; and a gap an upheld position names. Each line holds the
       ruling's word, the ruling seat, the docketing's id and cause and, where the docketing
       holds a proposal, the proposal's id and the act it proposed; the
       position's line holds the position's id and the gaps its ruling names.
     - Two lines, in the record's order, for a gap remanded and later ruled for its raiser at the
       limit.
     - No line, and a block equal byte for byte to the one the board prints for it today: a gap
       with no docketing; a gap under a docketing that stands unruled; and a gap whose docketing an
       act ended unruled while the gap stays open (an amend of the gap, and its raiser's accept of
       the proposal the docketing holds).
     - Every block is one block: it holds no blank line, so `gapBlock`'s read of it ends where the
       block does.
     - Every id a line names is the id of a row of `judgments.md` assembled from the same record,
       and that row holds the same word.
     - `report.md` assembled from the same records holds none of the lines.
     - The call is what is tested: with the line's call taken out of `boardSection` the test is
       red, which is run once by hand before the change is called done.
   - **2p.** In `internal/cli`, `TestAtTheExitACloseProposalIsRuledForEitherSide`: a close
     proposal's docketing on an open gap blue authors, ruled through the bench's verb in each of
     three kinds of sitting and with each of three closings of the raiser's, nine cases, every
     one asserted by the ruling's row, the bench's acts on the record and the gap's state.
     - In the terminal sitting and in the assembly sitting, with a closing that states text the
       report does not carry, one that states text the report carries, and none filed: the
       ruling for the raiser lands, its row holds `sided_with` raiser and no closing word, the
       record holds no edit, retire, amend or regrade of the bench's, the gap is open, the
       ruling tombstone is placed, and the outcome that follows derives CEILING under a limit.
       The ruling for the author lands and closes the gap with the proposal's word. A remand is
       refused in `requireSitsAfter`'s words.
     - In a docket sitting of the epoch that holds blue out and of the final epoch, the three
       answers are today's: refused for want of a lens after, `repaired` with nothing applied,
       refused for a side that stated nothing.
     - In a docket sitting after which a lens sits, the three answers are today's: the text
       applied and the gap `repaired`, `repaired` with nothing applied, refused.
     - On a gap about a gap, the terminal sitting's ruling for the raiser writes no amend and no
       regrade of the gap it is about and leaves both gaps as they stand; a docketing that
       stands on the gap it is about still stands after the ruling, and is ruled next.
     - A ruling for the raiser written beside a bench edit in the terminal sitting is refused as
       a text the answer applies none of.
     - The test is red on main in its first group: the first and third closings are refused
       there, and the second closes the gap `repaired`.
     - The call is what is tested: with the sitting's test taken out of `positionsAt` the first
       group is red, which is run once by hand before the change is called done.
3. `go -C plugins/frank-exchange-of-views/tools test -count=1 ./...`, read by its fail count.
   - Deleting `DOCKETING_CAUSE_IMPASSE` fails each of the 87 fixture files at compile, so none is
     missed. The fixture sweep is its own commit, and its diff is read: it changes docketing
     calls, and each assertion line it changes reads what the fixture wrote (an exchange count, a
     plan's `why` line, the docketing's cause or pair) and is listed in the commit's message with
     the reason. A changed assertion on a test's own subject is in a file §III.4 names, or the
     sweep is wrong there.
   - After `Stalled` goes, the build and `git grep -nE '\.moved\b|\bmovement\b' --
     plugins/frank-exchange-of-views/tools/internal/record ':!*_test.go'` decide the `movement` map
     and `exchangeRound.moved`: deleted where no reader is left, kept and named in the pull request
     where one is.
   - The tests an edit of these surfaces meets: `TestVocabularyProse`
     (`tools/integration/surface/vocabulary_prose_test.go:47`), `TestNoPromptGrowsItsCommandCatalogue`
     (`tools/integration/surface/promptverbs_test.go:701`), `TestTheSeatPromptsNameNoVerb`
     (`internal/seatprobe/promptnaming_test.go:40`), `TestNoSeatPromptGrowsPastItsCeiling`
     (`internal/seatprobe/promptsize_test.go:155`), `TestEveryDDLChangeBumpsTheEpoch`
     (`internal/record/recordsql/schemaepoch_test.go:40`),
     `TestTheWorkListStatesTheRemandStageAsAField` (`internal/record/remand_test.go:443`), and the
     fuzz package's table tests, which plain `go test` runs: `TestForcedSeedsAreOneTable`
     (`releasegate/fuzz/forcedseeds_test.go:73`), `TestEveryProposalGateKeyIsOneItsCountersWrite`
     (`proposalgates_test.go:234`) and `TestThePartyOraclesCountAPlantedDefect`
     (`partygatesplant_test.go:89`).
4. The census's searches, re-run from the repository root.
   - **These return nothing** outside `run-archive/`, `plans/` and
     `tools/internal/record/migrate` (the census lists each with today's count): `impasse`, in any
     case; `--k-max` and `--k`; the words `KMax` and `kMax`; `k-max`, `k_max` and `kmax`; "below
     its limits" and "at its limits"; `exchange(s) (N stalled`; `EarlyDockets`, `DocketOrderAudit`
     and `EarlyDocket`; and `DOCKETING_CAUSE_IMPASSE`, `routeRedocket`, `impasseOf`,
     `countedRemands`, `lensGoesFirst`, `impasseBasis`.
   - **These return hits that stay**, and each hit is read for a site the census omits:
     `exchange`, `DOCKETING_CAUSE`, `routeOf`, `Params`, "run's terms", `remand_stage`, "one
     remand", `--smoke|max-epochs`, and `\bK\b` with `kMax` as a prefix (the native `kMaxIds`, the
     fuzz's `sweepPart.K`). `docket-order` returns the fuzz oracle's label alone.
5. The generators report nothing stale: `go -C scripts run ./schemagen -check`, `./protogen
   -check`, `./agentgen -check` and `./vocabdoc -check`; and `go -C
   plugins/frank-exchange-of-views/tools run ./devcmd/enginegen -check`, `./devcmd/vocabgen -check`
   and `./devcmd/cmdtreegen -check`. Every changed golden line is read, and each affected `--help`
   is read before and after.
6. The release fuzz on the pull request's final head, which is the only place it runs: the four
   `release-fuzz` parts and `release-fuzz-tally` pass, compared against main's latest scheduled
   run and never a local one.
   - The tables against census heading 11, by `git diff main` in `tools/releasegate/fuzz`. In
     `proposalgates_test.go`, `partygates_test.go`, `partydrive_test.go` and `forcedseeds_test.go`
     the diff removes `answer:impasse:remand`, `unstated_side_refused:impasse:raiser` and
     `conceded:author:impasse`, renames the four keys that name the cause, changes the description
     of `gog:author_word`, adds `bench_close_raiser_left_open` (ruling 12), and removes and adds
     no other key. `partyOracles` keeps its seventeen keys. In `sweeptally_test.go`,
     `lifecycleseed_test.go` and `readingdebt_test.go` it removes no gate: `judgeSweep` holds no
     fewer failure lines than the 94 it holds on the tree of 7e8885846 (`sweeptally_test.go:898-1617`),
     `lifecycleTally.gates()` and `readingTally.gates()` lose no entry, and each failure line the
     diff changes is read beside the line that replaces it. A key or a gate the diff removes beyond
     the three named fails this check whatever CI says.
   - Every kept and re-keyed key is gated and reached: the tally passes with each in its table,
     and the run on `limitSeed` counts each key §III.4 ties to it.
   - The docket-order oracle reports no `epoch_limit` docketing of a gap blue authors written
     before its raiser sat on blue's last act, where that lens's sitting in the epoch that holds
     blue out was admitted; its count of such docketings is above zero; and it prints, apart, its
     counts of the docketings its rule does not cover (a gap about a gap; a raiser whose sitting
     there failed), each found by the record's fields. Those two are dockets of the final
     sitting: a docketing written in the epoch that holds blue out is on a gap no turn of whose
     raiser's stands, and the oracle reports none of those as early.
   - The sweep's run time on this head, per part, is read beside Phase 0's figure, which holds no
     limit docket (§III.6).
7. **Real data, archived.** Every archive in `run-archive/` through `feov-migrate` and replay
   (`go -C plugins/frank-exchange-of-views/tools test -count=1 -run TestEveryArchivedRunMigrates
   ./internal/record/migrate/`), with the per-run table of dropped docketings, the dependents
   dropped with each, and the outcome before and after.
   - The dropped impasse docketings sum to 33 in 13 archives, and one tool-written docketing is
     left.
   - No migrated record holds a gap with two remand rulings, and replay refuses no ruling under
     ruling 1.
   - A staged source holding a native proposal docketing migrates with cause `proposal`.
   - The three native rows that hold the word `impasse` (one in 2026-12-09
     great-wall-leo-visibility, two in 2026-12-17 great-wall-leo) migrate to no event, and the
     manifest names them.
   - One archived run that ended at its limit over open material gaps, `2026-12-17_great-wall-leo`
     (five `material_gap` blockers on its final stored plan, at epoch 12 with `final_sitting`
     true): a test migrates it, cuts a copy of the migrated record after the opening of its last
     chair sitting, asks the dispatch for that sitting's plan and asserts one `epoch_limit`
     docketing for each material gap the cut record holds open with no docketing or proposal on
     it, both closings owed on each, and exactly the closing parties kept.
   - The board's line on a real gap (ruling 10). No migrated archive holds a bench ruling on a
     docketing (§III.5), so the ruling here is the test's and the gaps are the archive's. The test
     above goes on from its cut: both parties file their closings on each docketing, the bench
     opens its terminal sitting and rules the docket's first for its raiser and the next for its
     author, through the verbs, and the board is rendered from that record. The block of the gap
     ruled for its raiser holds one line, with "for raiser", the ruling seat, that docketing's id
     and `epoch_limit`; the gap ruled for its author is in the closure index with the author's
     word; each gap whose docketing still stands holds no line; and each of those blocks is, but
     for the line, the block the board renders from the cut record before any ruling. The test
     prints the upheld gap's block, and it is read.
   - The board of every migrated archive holds no ruling line: the count over all of them is
     zero. That of `2026-10-18_is-91-prime-m29` renders gap G-6f6f47fb open, under the one
     docketing the archive keeps, which stands unruled, with no line.
   - An archived ruling on an archived gap, read once. The commit that adds the line precedes
     the translation (§III.6), and at that commit `2026-10-27_is-91-prime-m35` migrates with its
     remand of G-91f0c8e6, the one archived gap a bench ruling left open at its run's end (census
     heading 13). Its board is rendered there and the gap's block read: one line, "remanded", the
     ruling seat, the docketing's id and the cause the record holds at that commit, `impasse`. The
     reading is pasted into the pull request; the translation then drops that ruling, and the
     bullet above holds on the final head.
8. **Real data, live.** Every universe launch here runs on the Claude subscription alone, which
   is confirmed before each launch. `scripts/universe.sh build`, then a grep of the staged marketplace
   (`$WORKDIR.marketplace/plugins/frank-exchange-of-views`) for the new cause's `means` text, then
   `scripts/universe.sh run "<topic>"` at the smoke defaults, on the topic of the archived
   `2026-12-17_great-wall-leo` run, which ended at its limit over five material gaps. The run ends
   with an outcome; its `run-config.json` holds neither `k` nor `kMax`; its record holds no impasse
   cause; and, where it ended CEILING:
   - its record holds one `epoch_limit` docketing for each material gap that stood open, with no
     docketing or proposal on it, where the limit left no exchange to be had on it;
   - each such docketing holds both closings and a ruling, or ended on its raiser's close in the
     epoch that holds blue out;
   - `judgments.md` lists each docketing under Motions with its ruling's word and opinion, or as
     ended unruled by that close, and none "NOT RULED";
   - each gap ruled for its raiser is open in the risk matrix of `report.md`, and each ruled for its
     author is in the board's closure index with the author's word;
   - in `docket.md`, the block of each gap ruled for its raiser holds the line of that ruling,
     naming the docketing `judgments.md` lists and `epoch_limit`, and the line is read on one such
     gap; each other open gap's block holds one line per bench ruling the record holds on it, and
     none where the record holds none; `report.md` holds no such line (ruling 10);
   - each material gap the run ends over with no `epoch_limit` docketing is one that a
     grade-movement docketing or a regrade proposal held (ruling 6), and is counted; each gap a
     close proposal held at the limit was ruled for a side, and is counted apart by the sitting
     that ruled it: closed with the proposal's word, or open with that ruling's line on the
     board, which names the proposal and the act `close` (ruling 12);
   - `run.md` prints the restated meaning of CEILING.

   A run that passes before its limit proves the removal and not the docket: the docket's live
   check is then reported as not measured, and the run is repeated once. The run's cost and its
   count of closings and rulings are set beside Phase 0's estimate.

   The same run under the second harness, `scripts/universe.sh --harness agy`, where the box holds
   an Antigravity sign-in: the run reaches its limit, its chair sits once more to a plan that
   readies nobody, its one assembly sitting rules every `epoch_limit` docketing, and its record
   holds an outcome. Where the harness cannot be run, this half is reported as not measured and
   §IV R12 stands as written.
9. **The texts about the limit, and every text of the class** (census headings 10 and 14;
   §III.3).
   - The three assertions that pin the old words (`report/assemble_test.go:99`,
     `report/conductplacement_test.go:90`, `tests/simulator/debate.test.mjs:326`) are rewritten to
     the restated text first and are red until L1 and L4 change.
   - Heading 10's first search, `git grep -nE 'judged failure|travels OUT|nobody left to
     dispatch|dispatches nobody' -- . ':!plans' ':!run-archive'`, returns the nine lines heading 10
     lists as not about the limit and no other. A restated text does not reuse one of the four
     phrases; a tenth line is a text left saying the old thing.
   - Its second and third searches are re-run and each hit is matched against heading 10: a
     restated text (L1 to L12) is read in its new form, an unchanged one (U1 to U13) is the text
     the table names, and a hit in neither list is given a decision before the pull request
     merges.
   - The class (census heading 14). Its five searches are re-run from the repository root over
     the scopes it states, and each hit is matched against its lists by the text of the line. A
     line heading 14 lists as restated is read in its new form against the meaning of its row
     (L1 to L12, W1 to W8, or the entry §III.2 or §III.3 names for it). A line it lists as
     unchanged is the line it quotes the reason for. A hit in no list fails the check: it is
     restated, or listed with its reason, before the pull request merges. Each line heading 14
     lists as restated is compared with its text on the tree of 7e8885846: a line that reads the
     same on the final head was not restated, and fails the check. The search for `deadlock` is
     read line by line: no line it returns says that a run ends on a deadlock, that one is
     detected, or that deadlock is a fact about a gap, and a line that keeps the word names the
     retired field and flag (`ended: deadlock`, `deadlocked`), a test's own assertion that the
     word is absent, or one of the 31 other senses. The counts of each search on the final head
     are pasted into the pull request beside heading 14's.
   - Golden read, line by line: the simulator's prompt goldens that carry W3, W4 and W6
     (`prompt-blue-respond.golden`, the four `prompt-red-lens-*.golden`, `prompt-judge.golden`);
     the outcome page's CEILING row and the `--max-epochs` line in
     `difftest/testdata/manual_runs_every_help_page_live.golden`, the dispatch page's paragraphs
     there, the board's row of the report layout on the `assemble` page there (`:207-208`, ruling
     10) with its copies in the bench's and the synthesizer's definitions, `error_catalogue.golden`,
     and the simulator's `prompt-judge-terminal.golden` and `prompt-red-chair.golden`.
   - The unchanged tool-written texts are printed for both runs by 2e and 2g: the derivation's
     reason, the plan's `why` lines and the basis table read true of the run the bench upheld gaps
     in and of the run it closed whole.
   - The listing duty (ruling 17): census heading 10's search J, re-run on the final head,
     returns the engine's two return counts with their readers and no line that has the judge
     list gaps; `agentgen -check` passes, and the bench's definition is read at the changed
     bullet in `agents/` and in `agents-claude/`.
   - gblock has the before-and-after pair of each of L1 to L12 and W1 to W8, and of each
     paragraph of §III.3, before the text lands.
10. **The engines at the limit.**
    - `debate.js`, in the simulator (`node --test
      plugins/frank-exchange-of-views/tests/simulator/debate.test.mjs`, a gate of `check`): a
      final-sitting plan that dockets two gaps and keeps their closing parties; the terminal
      sitting's prompt carries L10; a terminal sitting that leaves one docketing standing is
      followed by an assembly sitting that is sat again until the record holds an outcome.
    - `debate.py`: `go -C plugins/frank-exchange-of-views/tools test -count=1 -run
      TestDebatePyCompilesAndSimulatesWorkflowPrimitives ./devcmd/enginegen/` with the limit
      scenario of §III.4. It asserts the script sits both closing parties, sits the chair again,
      stops on the empty plan, sits the assembly once and returns CEILING. The test skips where
      `python3` is absent, and a skip is reported as not measured.
11. The auditor gate (`/prosthetic-conscience:plan-audit`) on this plan as it states the seventeen
    rulings of §III.0: it passes before Phase 0 starts, and its notes travel into the pull request.
    A plan amended at Phase 0's stop (ruling 11) passes the gate again, on the amended text,
    before Phase 1's first commit; the pull request names both passes.
12. **Phase 0's stop (ruling 11).** Phase 1's pull request opens with two things, and a pull
    request without both is not put up for review:
    - Phase 0's table as it went to the owner: the docket's cost at n = 1, 5 and 9; the turns a
      ruling takes against the bound of 430, for `debate.js`'s terminal sitting and for
      `debate.py`'s one assembly sitting, with whether nine rulings fit each; the fuzz's run time
      per seed, its VERIFIED/CEILING mix and the kept tallies left at zero; and the smoke's N with
      each measured run's cost;
    - the owner's word on that table, with its date, and what it decides for `debate.py` (§IV
      R12). Where that decision changes this plan, the plan states it before the first commit of
      Phase 1, and this item names the commit.

    The figures are set beside what the pull request's own runs measure: the run time of the four
    fuzz parts of §V 6, and the cost and the count of closings and rulings of §V 8's run.
13. **Fewer mechanisms, none added (criterion 8).** Counted on the pull request's final head
    against main, each count pasted into the pull request:
    - `DocketingCause` holds four values, the unspecified one among them, on both sides: `grep
      -cE '^\s+DOCKETING_CAUSE_[A-Z_]+ = [0-9]+'
      plugins/frank-exchange-of-views/tools/internal/record/recordpb/record.proto` prints 4.
    - The routes are one fewer: `grep -cE '^\s+route[A-Z][A-Za-z]* '
      plugins/frank-exchange-of-views/tools/internal/record/remand.go` prints 9 on main and 8 on
      the head.
    - `Params` and `RunConfig` hold two fields fewer, and `setup` two flags fewer (`--k`,
      `--k-max`), read off `git diff main` in `record/params.go`, `record/runconfig.go`,
      `flags/names.go` and `cli/setup.go`.
    - `git diff main -- '*/recordpb/record.proto'` adds no message and no field, and no enum
      value but the one cause's; `git diff main -- '*/recordsql/schema.go'` adds no table and no
      column.
    - Each deletion the Value case names is one of §V 4's searches that return nothing
      (`impasseOf`, `countedRemands`, `lensGoesFirst`, `routeRedocket`, `EarlyDockets`,
      `DocketOrderAudit`).
    - The board's line (ruling 10) is the one addition the rulings make and is outside the count:
      a block of `boardSection` and its test (§V 2o).
