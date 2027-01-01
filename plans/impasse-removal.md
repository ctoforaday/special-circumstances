# The tool stops detecting impasse: `k` and `kMax` go, the sitting limit stays

**Status:** draft for review, 2027-01-01. Nothing is built. Six rulings settle the design (§III.0).
Every fork is ruled or decided and disclosed there. The plan goes to the auditor gate as it stands.

**Origin.** gblock, 2026-12-25, on the run terms: "The intent of the caps was to make sure we did
not get stuck in infinite loops and to prevent an infinite stream of trivial findings. Neither
appears to be a problem. Perhaps the caps are valueless complexity." Then, 2026-12-26: "Let's find
out what dropping all three does and whether it affects quality." The experiment and the gate study
that followed are the evidence in §I; this plan is the removal he asked to see planned. On
2026-12-31 he ruled the three forks the first draft left open, and on 2027-01-01 three decisions the
second draft left open or disclosed; §III.0 records the six rulings in this plan's words.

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
   refusal: the re-run searches at the foot of `impasse-removal-census.md` return only archive
   fixtures and `plans/`.
3. A material gap reaches the bench by a party's proposal, by grade movement or by the docket the
   epoch limit writes, and by no count. A run that ends at its limit ends CEILING, as it does today,
   and no material gap is open at the end of such a run without a bench ruling on a docketing of
   it. A gap the limit docketed ends closed for its author, closed by its raiser's own close in the
   epoch that holds blue out, or open and upheld; a gap that a grade-movement docketing or a
   proposal holds is ruled on that alone (ruling 6).
4. The bench remands a gap once: a second remand of a gap is refused whatever led to the first, and
   a remand at the exit is refused as it is today.
5. `--smoke` states a sitting limit and no per-gap term. A smoke run that ends at its limit over a
   material gap the limit dockets reaches that docketing, both parties' closings and a bench ruling,
   which lands for whichever side the bench names; one that passes before its limit reaches none of
   the three and is not a failure (§V 8).
6. The release fuzz passes all four parts and the tally on the final head, inside its present time
   budget, with every gate it keeps still reached.
7. Every archive in `run-archive/` migrates and replays; the residue (§III.5) is stated per run.
8. Net deletion by the counting rule in "Value case": one docketing cause replaces one, one route
   keeps its name under a new predicate, and no field, flag, table or route is added.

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
author is closed and gone from the risk matrix, and a gap the bench upheld keeps its row (§III.2,
"Where an upheld gap is read"). A gap another docketing or a proposal holds at the limit is the
exception (ruling 6). What it costs is in §IV R8, R9 and R11 and is measured in Phase 0.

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
- **Names.** The term this plan keeps is the **epoch limit** in the code and in every seat-facing
  text (`maxEpochs`, `--max-epochs`, `max_epochs`), and the chair sitting that opens the last epoch
  is the **final sitting** (`final_sitting` on the plan). "Sitting limit" in this document's title
  and prose is the same term in the origin's words; no seat-facing text gains it, because
  `sitting_limit` is a reserved, retired event type of another sense (`record.proto:310-313`,
  `:818`; `migrate/entries.go:35-40`).

### The limit today

Read at e53468b1c; paths under `tools/internal/record/` unless prefixed. This is what rulings 1 and
2 extend.

- **Two sittings are special.** The final sitting opens epoch `maxEpochs` (`isFinalEpoch`,
  `dispatch.go:926`). The sitting before it holds blue out, so a lens sits after every act of
  blue's (`blueHeldOut`, `:933`).
- **The final sitting's plan routes every gap as any plan does** (`dispatch.go:546-636`), then keeps
  only the parties that owe a closing on a docketed gap and sets `epoch_limit_reached` and `ceiling`
  when anybody was ready (`:883-897`). A gap at impasse there is docketed like any other and its
  parties sit for their closings alone (`:877-879`, "red gets its closing at a final-sitting
  docketing"). A material gap below its counts is not docketed: its parties are not dispatched and
  it stays open, a `material_gap` blocker on the last plan.
- **`closing_owed`** is the gate's blocker for a closing a party owes on a docketed gap
  (`passblockers.go:42`, `closingowed.go:13-19`); the plan relays it and the engine dispatches the
  owing seats, lenses in parallel and then blue, before it breaks for the limit (`debate.js:876`,
  `:958-965`, `:1052-1055`). Those sittings admit a closing and nothing else
  (`requireClosingsOnlySitting`, `actjudge.go:50-80`), and a motion other than a petition filed at
  the final sitting is refused (`HeardInTime`, `dispatch.go:958-981`), so a party cannot propose
  there.
- **The terminal bench sitting** fires on the last plan's `docketed` blockers and bench-ruled
  motions (`debate.js:1123-1127`). Its register dockets every standing proposal
  (`record.go:309-313`); it is convened on every standing docketing (`benchsitting.go:125-134`) and
  rules them in the order written, the docket's first before the next (`:60-98`).
- **Two answers are already refused there** (`requireSitsAfter`, `sitsafter.go:93-129`): a remand,
  because the gap's parties do not both sit afterwards, and a ruling for the raiser that applies its
  text, because no lens sits afterwards to audit it. The same rule binds a dispatched bench sitting
  that is too late for the sitting its answer needs: under a limit of N an applied text lands only
  where the bench rules by epoch N−2, and a remand of a gap blue authors by epoch N−3.
- **Outcomes** are derived (`verdict.go:48-52`, `:129-150`): HALTED, VERIFIED or QUALIFIED on the
  chair's PASS, and CEILING where the last plan says `epoch_limit_reached` or the terminal bench
  ruled what the limit left it (`epochLimitHeldTheBench`, `dispatch.go:1001-1046`): a run at its
  limit ends CEILING however the bench rules. UNVERIFIED is the one asserted word.
- **One ending is a sitting early** (`dispatch.go:863-873`): where held-out blue is the only party
  the board readies, nobody is dispatched and the run ends CEILING before its final sitting opens.
  A docketing that stands in that epoch changes it: blue is readied for its closing alone and the
  run is not at its limit there (`:859-862`). A lens's sitting in that epoch is an ordinary one
  (`actjudge.go:50-80` holds blue alone to its closings there).

## III. Proposed Changes

The consumer census is `impasse-removal-census.md`, with the searches that reproduce it. It was
taken by reading at e53468b1c and is re-run at build; three of its routing conclusions are marked
there as read, not run. Heading 9 is the census of what the limit's docket touches.

### III.0 Rulings (gblock, 2026-12-31 and 2027-01-01) and what they leave open

Rulings 1 to 3 are of 2026-12-31 and rulings 4 to 6 of 2027-01-01. The statements below are this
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
- The refusal's stated reason changes with the design: today it is that a second direction reaches
  no seat; with `routeRemandOwed` keyed on the latest remand it would reach one, and the reason is
  the rule's purpose, that the run does not cycle between the bench and the debate.

**Ruling 2: stuck gaps are docketed at the final sitting.** This was the option the first draft
recommended against. When the limit ends the debate, the tool dockets every open material gap that
no docketing or proposal already stands on (ruling 6); each party files its closing in the
closings-only sitting the limit already gives it, or a sitting earlier for a gap docketed in the
epoch that holds blue out (ruling 5); the terminal bench rules each docketing at the exit, in the
order written. The cause is a value of the existing enum, `epoch_limit`, replacing `impasse`: it
names what dockets the gap, as `grade_movement` and `proposal` do (census heading 9 holds the name
search and what each candidate already means).

- **What the bench may do there** follows from what exists. A remand at the exit is refused, and so
  is a ruling for the raiser that applies text (`requireSitsAfter`, unchanged): rulings 1 and 2 meet
  in a refusal that is already written, and no new one is added. What a ruling for each side writes
  at this cause is ruling 4.
- **A gap is docketed at the limit once.** A gap the bench ruled at its `epoch_limit` docketing is
  not docketed again; where the ruling leaves it open, it stays open and upheld.
- **The outcome is CEILING**, by the standing rule that a run at its limit ends CEILING however the
  bench rules ("Decided here and disclosed", below).
- **A run that ends before its limit** (a PASS, a halt, the no-progress valve, a seat stop) has no
  docketing of this cause.

**Ruling 3: a smoke run is a low sitting limit.** `--smoke` sets one lane, the cheapest model on
both tiers and `--max-epochs N`, and no per-gap term. N is measured in Phase 0 before anything is
removed.

- **The floor is structural.** Under a limit of N the last epoch blue answers in is N−2 and the last
  a lens audits in is N−1 (`isFinalEpoch`, `blueHeldOut`). At N = 2 blue never answers. At N = 3
  blue answers only if it sits in epoch 1 on gaps minted in that epoch (the engagement of
  `engagement.go:116-124`, `:160-165`; read, not run). At N = 4 the ordinary dispatch gives one
  exchange: mint in epoch 1, blue's answer in 2, the raiser's audit in 3, the docket in 4.
- **With ruling 2, every smoke that ends at its limit over a material gap the limit dockets
  reaches** that docketing, both closings, the closings-only sittings, the terminal bench sitting
  and a ruling, which lands for whichever side the bench names (ruling 4).
- **What `--k-max 2` exercised that a low limit does not:** a docket sitting convened mid-run by the
  plan; a ruling for the raiser that applies its text, and the lens's audit of it; a remand, its
  owed exchange and the refusal of a second (under a limit of 4 a remand lands only in a bench
  sitting of epoch 1, §II); any sitting after a ruling; and, at a low N, the chair's PASS and the
  VERIFIED or QUALIFIED assembly (archived smoke runs that passed did so at sittings 2 to 12,
  census heading 9). Those paths stay covered by the fuzz and the record tests, which force them
  (§IV R2).

**Ruling 4: at the limit's docketing both answers land, and the raiser's leaves the gap open.** The
raiser's position is the gap as it stands: its closing argues and states no text. A ruling for the
raiser writes no text, no closing word and no act on the gap. The gap stays open, and the ruling's
own row is the record that the bench upheld it; §III.2 says where a person reads it. A ruling for
the author closes the gap with the author's word, or `not_a_defect` where its closing states none.
Both always land, and a remand there is refused. This is the cell a regrade proposal's ruling for
the raiser has (`plans/findings-fold.md`, the positions table), and `requireSitsAfter` is unchanged.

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
only, and the terminal bench rules at the exit. Blue can owe closings in two epochs. Read from
`dispatch.go:859-897`, not run; pinned in §V 2.

- Not chosen: the final sitting's plan alone. Where every open gap waits on blue in the epoch that
  holds it out, the run ends a sitting early and those gaps would end open and unruled. None of the
  eight archived runs that ended at the limit ended that way (census heading 9).

**Ruling 6: a gap that another docketing or a proposal holds at the limit gets that ruling alone.**
One docketing stands on a gap at a time (`requireDocketingShape`, `docketing.go:455-469`,
unchanged). A gap that a grade-movement docketing or a proposal holds when the limit ends the debate
is not docketed a second time: the bench rules the grades or the proposal, and the gap can end open
with no ruling on whether it holds. No record shape is added.

- Not chosen: a second docketing of the gap in the same terminal sitting, which needs a new record
  shape. An open material gap in a run that ended at its limit is therefore not always one the bench
  upheld; `judgments.md` holds what held it and the ruling on that, a grade-movement docketing's
  row or the proposal's (`report/motions.go:24-34`).

**Decided here and disclosed.** None of these was put to the owner as a question, and each is
reversible in review. The owner was told that the first two are decided here, and on what ground.

- **The outcome is CEILING when every docketed gap is ruled.** This is the standing rule, applied
  (`epochLimitHeldTheBench`; ruled for positions 2026-10-30): no lens audits after the rulings and
  the chair, which owns the PASS, does not sit again. A pass-like outcome where the bench closed
  every gap needs a verdict no PASS backs.
- **The docket covers every open material gap, and no other.** This is the content of ruling 2,
  read literally, less the gaps of ruling 6. A gap that is not material holds no PASS and readies
  nobody (`routeNobody`, the only state the code has for a gap set aside); it stays as it is. A
  material gap raised in the last audit sitting is covered though no exchange was had on it: the
  bench rules on its mint and the two closings (§IV R9). By the measured share those gaps are about
  half the docket and half its cost; left out, they end open and unruled.
- The cause is named `epoch_limit`. `final_sitting` names a sitting, not what docketed the gap, and
  is false of a row written in the epoch that holds blue out (ruling 5); the other candidates, with
  what each already means, are in census heading 9. The prose here calls it the limit's docket.
- Grade movement's lens-first deferral is restated as "the lens has an audit still to come since the
  movement" (§III.2). At the final sitting no audit is to come, so the movement is docketed at once.
- An explicit `--max-epochs` beside `--smoke` is the operator's term and replaces the smoke's
  number, as an operator's `--k-max` reaches the command today (`scripts/universe.sh:913`).
- The author's closing word stays, keyed on the new cause; the raiser's text road at a tool-written
  docketing goes. Both follow from ruling 4.
- No renderer changes for a ruling that leaves a gap open. It is read in `judgments.md` and
  `debate.md`, found by the gap's id, as every such ruling is today (a remand, a regrade proposal's
  ruling, grade movement's keep and restore); §III.2, "Where an upheld gap is read", holds the
  lines. Not chosen: a line per bench ruling in the board's open-gap block of `docket.md`, which
  changes the board's goldens and is the cheap addition if a reader of the board should be led to
  the ruling; and the ruling's word in the basis table of `report.md`, which puts a fact of the
  debate into the report. The risk matrix is not a candidate: a row is the gap's own problem,
  grades and required fix (`report/layout.go:171-174`), and tool-written report text is the
  subject's (`report/basis.go:11-23`).

### III.1 The terms

- `[MODIFY] internal/record/params.go` — `Params` keeps `MaxEpochs` alone; `DefaultParams`, the
  `gapLimit` refusals for `k` and `kMax` and their doc go, with "A smoke run is KMax = 2". The
  `MaxEpochs` doc says what the final sitting does: it dockets the open material gaps and
  dispatches the closings owed.
- `[MODIFY] internal/record/runconfig.go` — `RunConfig.K`, `.KMax` deleted; the strict decode then
  refuses a config that states either.
- `[MODIFY] internal/flags/names.go`, `internal/cli/setup.go`, `internal/setup/run.go` — the two
  flags, their help lines and their defaults. `--max-epochs` keeps its refusal below 1.
- `[MODIFY] skills/research/SKILL.md` — the argument hint loses `[--k-max N]`; the `--max-epochs`
  sentence says what the final sitting does; the `--smoke` paragraph states `--max-epochs N` and
  what a smoke still reaches (ruling 3).
- `[MODIFY] scripts/universe.sh` — the agy path's ` --k-max 2` becomes ` --max-epochs N`; the two
  die messages and the comment at :77 name the limit.
- `[MODIFY] docs/local-development.md`, `README.md`, the plugin README, `AGENTS.md:88` — the lines
  that name `--k-max`.

### III.2 Impasse goes; the epoch limit takes its docketing

**The counts and their routes**

- `[DELETE]` in `internal/record/remand.go`: `impasseOf`, `countedRemands`, `routeRedocket`, the
  doctrine comment's impasse half.
- `[DELETE]` in `internal/record/impasse.go`: `Stalled`, `Impasse`, `lensFirst` as an impasse
  preference, `auditSpent`, the `movement` map and `exchangeRound.moved` if nothing else reads them
  once "stalled" is no longer printed (census: read, not compiled). `Exchanges` (the count), the
  turn fields and `gapSittingsOf` stay: the proposal gate and the engine's no-progress valve read
  them.
- `[MODIFY]` grade movement: `routeLensFirst` for a moved gap tests "its minter has an audit still
  to come since the movement" in place of `lensFirst || lensAudit`.
- `[DELETE] EarlyDocket`, `EarlyDockets` and capture's `docket-order` audit. `EarlyLensDispatches`
  and `lens-turn` stay.

**The limit's docketing (rulings 2, 4, 5 and 6)**

- `[MODIFY] recordpb/record.proto` — `DocketingCause`: `DOCKETING_CAUSE_IMPASSE` is deleted and
  `DOCKETING_CAUSE_EPOCH_LIMIT` takes a new number, meaning "the gap stood open and material where
  the epoch limit left no exchange to be had on it". The `Docketing` comment, the cause column's
  `why` and the CHECK's `why` name it. Generated mirrors follow (`protogen`, `vocabgen`); the enum
  table's rows change, so the epoch bumps.
- `[MODIFY] routeOf` (`remand.go:319-345`) — it takes one more fact, whether an exchange can still
  be had on the gap before the run ends (ruling 5: false at the final sitting, and for a gap waiting
  on blue's act in the epoch that holds blue out). The order is: a docketing stands → the bench; a
  proposal stands → its window (the exit's register dockets it); grade movement → its docketing;
  not material → nobody, or its remand's exchange; material and no exchange can be had, with no
  ruled `epoch_limit` docketing on it → `routeDocket`; a remand's exchange owed (keyed on
  `latestRemandOwed` for every gap, as the arm for a gap that is not material already is) →
  `routeRemandOwed`; otherwise `routeDebate`. The work lists read the same predicate
  (`viewjson.go`, `available.go`).
- `[MODIFY] internal/record/dispatch.go` — the `routeDocket` arm (`:600-601`) calls `toBench` with
  the new cause; its reason reads "open and material, and the run's epoch limit leaves no exchange
  to be had on it — docketed for the bench" and its basis replaces `impasseBasis`. `toBench` keeps
  its closings branch: every cause but grade movement owes both closings. The final sitting's
  block (`:874-897`) is unchanged: the closing parties sit, `epoch_limit_reached` and `ceiling` are
  set. The early ending (`:863-873`) fires only where no material gap waits on blue (ruling 5), and
  its comment is restated. `Counted()` prints "N exchange(s)" with no stalled count; the `why`
  lines at `:586-:603` and `:633` are restated; the comments at `:74-79`, `:104-106` and `:986-992`
  are restated for the cause.
- `[MODIFY] internal/record/dispatchnext.go` — the writer's comment (`:116-119`). The refold after
  the write (`:146-164`) already puts the new docketings and the closings they owe on the stored
  plan.
- `[MODIFY] internal/record/benchanswer.go` — at this cause the pair is raiser and author, as at
  every cause but grade movement (`:197-200`, unchanged). No side's statement is text (`:203` loses
  its impasse test; the close-proposal arm stays). `AuthorWord` and the author arm of `AnswerWord`
  are keyed on the new cause (`:231`, `:285`). With no text side at this cause the raiser's position
  is stated by the record itself (`Stated`, `:82-87`), and `AnswerWord` gives a ruling for it no
  closing word (`:279-296`). The positions row (rulings 4 and 5):

  | Cause | Raiser's position | Author's position | For the raiser | For the author | Remand | Concession |
  |---|---|---|---|---|---|---|
  | epoch limit | the gap as it stands | its word, else `not_a_defect` | writes no text, closing word or act on the gap; the gap stays open, and the ruling row says the bench upheld it. Always lands | the gap closes with the word. Always lands | refused: the parties do not both sit after | the raiser's close of the gap, where the row is written in the epoch that holds blue out (ruling 5); none at the final sitting or from blue, whose sittings there admit a closing and nothing else |

- **Where an upheld gap is read (ruling 4).** Read at ab6f21e3f, where the files cited here are as
  at e53468b1c; read, not run. Paths under `tools/internal/`.
  - *The mark is the ruling's own row.* A ruling for the raiser at this cause is a `MotionRule`
    naming the docketing, whose docket arm holds `sided_with` raiser, the principle, the tension and
    the review flag, with the opinion beside them. It holds no closing word, and no edit, regrade or
    amend of the bench's follows it. No field, column or table is added for it.
  - *`judgments.md`, under Motions.* A docketing that holds no proposal is a row of its own: its id,
    the gap, the cause's word and the basis, then "ruled for raiser" with the ruling seat and the
    opinion (`report/motions.go:27-31`, `:45-56`; the word is the side's,
    `record/record.go:1763-1768`). No golden or test prints that row today; §V 2 pins it. A
    docketing ended by its raiser's close in the epoch that holds blue out prints "ended unruled"
    and names the close (`report/motions.go:60-61`, `:71-72`).
  - *`debate.md`, under LEAD in the epoch the record holds the ruling in.* Each docket ruling of the
    bench's prints the gap, the same word, the principle, the tension and the review flag, then the
    opinion (`report/assemble.go:1209-1233`).
  - *The gap keeps the three places every open gap has, and none of them names a ruling:* its row
    in the risk matrix of `report.md` (`report/assemble.go:727-738`); at a CEILING an "Open material
    defect" row of the basis table there, which links to the board (`report/basis.go:66-81`); and
    its open block on the board in `docket.md` (`report/assemble.go:845-863`). `run.md` has no
    section that holds a ruling (`report/layout.go:210-234`).
  - *A gap ruled for its author* is closed, so it is in neither table of `report.md`; the board's
    closure index holds it with the bench's word and a pointer to `debate.md`
    (`report/assemble.go:996-998`).
  - *`report.md` is unchanged:* its tool-written text is the subject's (`report/basis.go:11-23`),
    and a ruling is the debate's. Neither the board nor the basis table points to the ruling
    (§III.0, decided and disclosed).
  - *Other readers of a ruling* take this one as they take any: the dashboard's tally, the
    scorecard, the graph and `verify`'s count of gaps with a disposition count by `Ruled()` and the
    ruling's word, and capture's precedent rows and the seats' debate view print that word (census
    heading 9 holds the search). Ruling news names it by the arm for a ruling that sides with a
    party (`record/retirement.go:371-372`); no lens sits after the exit to be handed it. The
    comment above that arm lists the rulings that leave a material gap open (`:342-347`) and gains
    this one; the code there is unchanged.
- `[MODIFY] internal/report/layout.go:198` — the Motions row's path text names the causes: "at
  impasse" becomes the limit's docketing. The layout's description is rendered into the bench's
  `assemble` help and the synthesizer's definition (`report/layoutview.go:194-200`,
  `cli/bench/assemble.go:15`), so the wording is §III.3's.
- `[MODIFY] internal/record/docketing.go` — `closingTakesText` loses its impasse arm
  (`:613-615`), so the raiser's closing at this cause argues and states no text; the author's `--as`
  is admitted at this cause (`:655-664`). `Closing.closure_class`, `--as` on blue's closing and
  `Positions.AuthorWord` stay.
- **Unchanged, and relied on:** `requireSitsAfter` (the remand and applied-text refusals),
  `requireClosingsOnlySitting`, `HeardInTime`, the closing duties (`closingowed.go`, keyed on "not
  grade movement"), the concession readers (`docketing.go:274`, `author.go:188`), `benchConvened`
  and the docket order, `requireBenchMotionsRuled`, `epochLimitHeldTheBench` and `verdictOf`.

**The remand bound (ruling 1)**

- `[MODIFY] internal/record/remand.go` — every remand sitting counts: `remandPastLimit` loses its
  `Impasse` test, `requireRemandWithinLimit` and `RemandLimitRule` are restated without the word and
  with the reason of ruling 1. `remandStage` keeps `owed` and `spent`; `spent` means the gap has had
  its remand and that remand's exchange.
- `[MODIFY] internal/record/positionheard.go:142-166` — the same refusal on an upheld position
  naming gaps, restated; comments at `:27-29`.
- `[MODIFY] internal/record/sitting.go:560-576` — the bench item's suffix "a remand of X is
  refused" stays and is restated; `viewjson.go` keeps the remand stage and limit on the work lists.
- `[MODIFY] internal/record/record.go:1365-1375` — the comment on the second-remand refusal.

Schema epoch bump: the cause enum's table rows.

### III.3 What seats are told

Sources, then the generators (`agentgen`, `cmdtreegen`, `vocabgen`, `enginegen`, `vocabdoc`). Each
paragraph is restated for the model that remains, not cut to a hole: a gap is before the bench
because a party put it there, because the open gaps' grades moved, or because it stood open and
material where the limit left no exchange to be had on it. **These are seat definitions: the
wording goes to gblock before it lands.**

- `scripts/agentgen/src/lead-judge.md` :44 (the answers, and one remand per gap), :46, :74-75 (a
  gap an upheld position sends back has had its one remand), :83 (the paragraph naming `k` and
  `kMax` becomes the limit's docketing: what reaches the bench when the limit ends the debate, that
  it answers for a side, and what each side's answer does), :89, :93 (the last already stale: it
  names mints per lens).
- `red-chair.md` :12 (who the dispatch readies, and that the limit dockets what is open and
  material); `fragments/blue-researcher-body.md` :22 (the closing word, at an `epoch_limit`
  docketing);
  `fragments/lens-duties.md` :9 (the raiser's closing there argues and states no text).
- Help documents: `dispatch.md` (:15-23), `regrade.md`, `closing-blue.md`, `closing-red.md`, the
  docket ruling's page and manual text (`cli/motion/docketrule.go`, `verbs.go`, `command.go`,
  `cli/seat/verbs.go:348`), and the "puts it before the bench at impasse" sentence shared by
  `close.md`, `mint.md`, `reproduce.md`, `verify.md` and `demand.go`; the sentences about stalls
  and spending an exchange in `retire.md`, `question-split.md`, `question-cover.md`, `record.md`,
  `amend.md`.
- The two sides' words where the bench reads them: the `means` of `SIDED_WITH_RAISER` and
  `SIDED_WITH_AUTHOR` (`record.proto:2255-2256`) and the `--for-raiser` and `--for-author` lines of
  the ruling's flag table (`cli/motion/docketrule.go:29-30`). The raiser's `means` says the bench
  applies its statement, which does not hold where its position is the gap as it stands: at this
  cause, and at a regrade proposal today. The report layout's Motions path text
  (`report/layout.go:198`) names the causes.
- `terms.json`: the `docketing` definition names the three causes that remain; `exchange` and
  `movement (an exchange's)` lose their impasse clauses. No term is added; "movement" is checked
  for a surviving reader before it goes.
- `debate.js`: the `maxRounds` refusal; the chair's line at `final_sitting` (:901) says the open
  material gaps are docketed there; the terminal bench's prompt (:1126) and the closings-only
  clause (:883) already say what holds; the judge, blue and bench prompt lines and the comments
  that name impasse. `debate.py` convenes no terminal sitting: after the closings its chair sits
  again, the plan readies nobody, and the assembly sitting, which is convened on every standing
  docketing, rules them (read, not run; pinned in §V 2).

### III.4 Tests, fuzz, goldens

- Tests whose subject is the terms are deleted; those on the counted remand are rewritten to
  ruling 1 (census heading 5 lists them by name).
- About 88 test files dock a gap with `DOCKETING_CAUSE_IMPASSE` as a fixture. They move to a
  proposal docketing through one shared helper; the helper is written first and the sweep is
  mechanical. A test that needs a tool-written docketing with both closings uses the final sitting.
- 53 test, golden and simulator files reach the limit as it is today (census heading 9 lists each
  with its hit count). Those whose subject is who sits and what is docketed there are restated by
  hand, never swept: `record/epochlimit_test.go`, `record/m38heldout_test.go`,
  `record/sitsafter_test.go`, `cli/epochlimitexit_test.go`, `cli/finalclosings_test.go`,
  `cli/exitdockets_test.go`, the simulator's limit cases (`tests/simulator/debate.test.mjs` and its
  relay fixtures) and the golden `record/testdata/seeded_sitting_delivery_answers.golden`. The
  rest are read for a changed `why` line or cause word.
- Fuzz: `fuzzRunConfig` loses two parameters; the sweep's time bound moves to the sitting limit.
  The tallies keyed on the old cause are re-keyed where the path survives (`docketing:…`,
  `answer:…:raiser|author`, `gog:author_word`, and `conceded:raiser:…`, which the epoch that holds
  blue out still reaches (ruling 5)) and deleted where it does not (`answer:impasse:remand`,
  `conceded:author:impasse`, `unstated_side_refused:impasse:raiser`). The
  second-remand gates (`remandroute_test.go:474-496`, `sweeptally_test.go:1307`) are driven by a
  proposal docketing. `limitSeed` (`forcedseeds_test.go:30`) already drives the exit at a limit of
  2; it gains the docket's gates. The directive weights that keep both VERIFIED and CEILING in the
  sweep are re-measured (Phase 0).
- Goldens regenerated at `-count=1` and every changed line read; each affected `--help` read before
  and after.

### III.5 Migration

- `[MODIFY] internal/record/migrate` — one translation at the new epoch:
  - `runConfigDrops` gains `k` and `kMax` (the manifest records each dropped key and value).
  - Archived impasse docketings: 33 in 13 archives (census heading 7 names the runs). The live
    record has no cause for them, and none is kept for history: a docketing written mid-run on a
    count is not one the limit wrote, so it does not take the new cause either. The translation
    drops each impasse docketing with the closings and the bench answer that hang on it, and the
    manifest names each one dropped. **Residue, stated:** in those 13 migrated records the gaps the
    bench ruled at impasse read as the debate left them before the docketing, and a migrated run's
    outcome can differ from the one it shipped with. The shipped reports in the archives are
    unchanged files and remain the record of what the run said.
  - Remands. Six archives hold one remanded gap each and none holds a gap remanded twice (each
    archive's stored `remand` view, read for this plan; census heading 9). A remand that answers a
    dropped docketing is dropped with it and named. Ruling 1 therefore refuses no archived ruling;
    the per-archive test below re-reads this on the migrated records.
  - Stored plans hold "at impasse" and "(N stalled)" `why` strings under the plan key; one plan
    translation, after the pattern of `planverdict.go`.
  - `DocketingCauseAt`'s fallback (anything not grade movement is impasse) is deleted; the census
    flags that it would overwrite a native proposal docketing, which is checked and fixed here.
- A test per translation on an archived run, per the repository rule; `everyarchive_test` passes.

### III.6 Phases

- **Phase 0, measurement, not merged.** Output: the sweep's new bound, the list of gates to delete,
  the smoke's N, and the cost of the docket.
  - *The fuzz.* A draft pull request that sets the sweep's `k` and `kMax` out of reach and reads
    CI's four fuzz parts and tally: run time per seed, which gates go unreached, and the
    VERIFIED/CEILING mix.
  - *The smoke's N.* From each archived smoke run that stores its plans: the sitting of blue's
    first answer, of the first re-audit, and of the PASS or the limit. Of the 18 that do, 9 reached
    sitting 12 and the 8 that passed did so at sittings 2 to 12 (census heading 9), so `--k-max 2`
    did not keep a smoke short. Then at most three universe smoke runs on main with the counts set
    out of reach, at `--max-epochs` 3, 4 and 5: N is the smallest at which the run has a blue
    answer, a raiser's audit of it and a material gap open at its final sitting, with each run's
    cost beside it.
  - *The docket's cost.* Per measured and archived run that ended at its limit: the material gaps
    open at its final plan (n), and the lenses that raised them (l). The docket adds l closing
    sittings in parallel, one for blue, or two where gaps are docketed in the epoch that holds
    blue out and again at the final sitting (ruling 5), and n rulings in one terminal sitting.
    From the 13 archives with impasse docketings: the wall clock of a closing and of a ruling,
    from the sittings' own spans. Stated at n = 1, 5 and 9, with whether nine rulings fit the
    bench's one sitting under its turn bound (`maxTurns`, `scripts/agentgen/main.go:103`).
- **Phase 1, the removal.** §III.1 to §III.5 in one pull request: the epoch bump, the translation
  and the live change cannot land apart under the no-compatibility rule. The fixture helper and the
  fuzz bound land first inside it as their own commits.
- Nothing here is independently shippable ahead of the rest except Phase 0's measurement.

## IV. Risk & Mitigation

| # | Risk | L × I × cost to mitigate | Mitigation |
|---|---|---|---|
| R1 | The fuzz sweep's run time and its VERIFIED/CEILING mix rest on `k=1, kMax=2`; without them runs go to the sitting limit, each docketing every open material gap there, and the sweep outgrows its budget or loses an outcome | high × high × medium | Phase 0 measures it in CI before any removal; the sweep's sitting limit is set from that measurement |
| R2 | The bench's mid-run paths are exercised less: a docket sitting the plan convenes, an applied ruling for the raiser and its audit, a remand and its exchange are reached only by a proposal or grade movement, and no smoke reaches them; a low-limit smoke seldom reaches a PASS | medium × medium × low | The fuzz's forced seeds (`verifiedSeed`, the proposal and remand gates) and the record tests keep each path reached; §V names the gates that must stay reached; development-configuration runs keep the shipped limit |
| R3 | A routing conclusion taken by reading is wrong (a remanded material gap; grade movement's deferral; blue's engagement in epoch 1 under a limit of 3) | medium × high × low | Each is pinned by a record test written before the deletion (§V 2), and the census is re-run at build |
| R4 | The 88-file fixture sweep changes what a test means, not only how it dockets | medium × medium × medium | One helper, reviewed alone; a test that asserted impasse-specific behaviour is in the named list and is rewritten by hand, never swept |
| R5 | A migrated archive no longer replays, or replays to a different outcome silently | medium × medium × medium | The manifest names every dropped docketing and remand; `everyarchive_test` and a per-run outcome table in the pull request state each change |
| R6 | A non-converging run now has only the sitting limit between it and unbounded spend | low × high × none | Unchanged from today in every measured run: the sitting limit is what ended all five; `setup` keeps refusing a limit below 1 and offers no "none" |
| R7 | Seat text loses a duty along with the vocabulary | medium × high × low | Each changed paragraph goes to gblock as before and after; each affected help page is read before and after |
| R8 | The docket's cost lands on every run that ends at its limit: up to nine rulings in one bench sitting, each with a four-part opinion, a closing sitting for each raising lens, and one for blue or two (ruling 5). No bound on the items of one bench sitting exists but the seat's turn bound; a sitting that ends short leaves docketings standing | high × medium × low | Phase 0 states the cost at 1, 5 and 9 gaps before anything is built. The assembly sitting is convened on every standing docketing and the outcome is refused while one stands (`benchsitting.go:125-134`, `requireBenchMotionsRuled`), so a short terminal sitting delays rulings and loses none; §V 2 pins it |
| R9 | The bench rules gaps on which no exchange was had (about half of the gate-holding gap-sittings were gaps raised in the last sitting), on a mint and two closings, and a ruling for the author closes in the shipped report a gap blue never answered in it | medium × medium × low | Ruling 4 lets the bench uphold such a gap, which leaves it open; each ruling carries its review flag, printed beside it in `debate.md` (`report/assemble.go:1224-1229`) |
| R10 | Ruling 1 refuses at replay a second remand an archive holds | low × medium × low | None found: no archived gap holds two remands (§III.5); the per-archive test re-reads it on the migrated records |
| R11 | A reader of `report.md` cannot tell an open material gap the bench upheld from one that ruling 6 leaves with no ruling on whether it holds: the two have the same rows there and on the board | medium × low × low | `judgments.md` holds, for each such gap, its docketing's row with the cause and the ruling, or the row of the proposal that held it (`report/motions.go:24-34`; §III.2); the board does not point there (§III.0, decided and disclosed); §V 8 reads both kinds off the live run |

## V. Verification Plan

Every Go command runs with the seat environment cleared: `unset $(env | grep -o '^FEOV_[A-Z_]*')`.

1. `go -C scripts run ./check` on the final tree: read the `N gate(s): P passed, F failed` line.
2. Record tests written BEFORE the deletion, red on main where they state the new rule:
   - a material gap with any number of unmoved exchanges routes to debate before the limit and is
     never docketed on a count;
   - at the final sitting every open material gap with no docketing or proposal on it is docketed
     with cause `epoch_limit`, its raiser and its author owe closings, and the plan keeps exactly
     those parties; a gap that is not material is not docketed; a moved gap is docketed for its
     grade movement and for nothing else;
   - in the epoch that holds blue out, a material gap that waits on blue's act is docketed, blue
     and the raiser's lens are readied for their closings, the raiser's close of the gap there
     ends the docketing, and the next plan is the final sitting's, with the bench left to the exit;
   - at the terminal sitting a ruling for the raiser lands, writes nothing and leaves the gap open
     with its ruling; a ruling for the author closes it with the author's word, or `not_a_defect`;
     a remand is refused by `requireSitsAfter`'s existing words;
   - a gap ruled at its `epoch_limit` docketing is not docketed again, and the outcome derives
     CEILING after the rulings;
   - a material gap that a grade-movement docketing or a proposal holds at the final sitting gets
     no `epoch_limit` docketing; the terminal sitting rules what holds it, and the outcome derives
     CEILING with the gap open (ruling 6);
   - the documents assembled from a record with one gap ruled for its raiser and one for its author
     at the limit: `judgments.md` prints each docketing's row with its ruling's word and opinion,
     `debate.md` prints each ruling with its review flag, the upheld gap keeps its rows in the risk
     matrix, the basis table and the board's open gaps, and the other is in the closure index with
     the author's word (a test in `internal/report`);
   - a terminal sitting that rules only the docket's first leaves the rest to the assembly sitting,
     and the outcome is refused until each is ruled;
   - a remanded material gap readies its author, then its raiser, and carries `remand_owed`; a
     second remand of it is refused where the first answered a proposal docketing below any count,
     and an upheld position naming it is refused; two remands in one sitting are one;
   - a moved gap's lens audits once before the grade movement dockets.
3. `go -C plugins/frank-exchange-of-views/tools test -count=1 ./...`.
4. The census's searches re-run from the repository root: no hit outside `run-archive/` fixtures,
   `plans/` and migrate's translation.
5. `go -C scripts run ./agentgen -check`, `cmdtreegen`, `vocabgen`, `enginegen` report nothing
   stale; every changed golden line read; each affected `--help` read before and after.
6. The release fuzz on the pull request's final head: four parts and the tally pass; the tally's
   kept gates are all reached, the docket's among them; compared against main's latest scheduled
   run, not a local one.
7. **Real data, archived.** Every archive in `run-archive/` through `feov-migrate` and replay
   (`go -C plugins/frank-exchange-of-views/tools test -count=1 -run TestEveryArchivedRunMigrates
   ./internal/record/migrate/`), with the per-run table of dropped docketings and remands and the
   outcome before and after. And one archived run that ended at its limit over open material gaps,
   `2026-12-17_great-wall-leo` (five `material_gap` blockers on its final stored plan, at epoch 12
   with `final_sitting` true): a test migrates it, cuts a copy of the migrated record after the
   opening of its last chair sitting, asks the dispatch for that sitting's plan and asserts one
   `epoch_limit` docketing for each material gap the cut record holds open with no docketing or
   proposal on it, both closings owed on each, and exactly the closing parties kept.
8. **Real data, live.** `scripts/universe.sh build`, then a grep of the staged marketplace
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
   - each material gap the run ends over with no `epoch_limit` docketing is one that a
     grade-movement docketing or a proposal held (ruling 6), and is counted.

   A run that passes before its limit proves the removal and not the docket: the docket's live
   check is then reported as not measured, and the run is repeated once. The run's cost and its
   count of closings and rulings are set beside Phase 0's estimate.
9. The auditor gate (`/prosthetic-conscience:plan-audit`) on this plan; its notes travel into the
   pull request.
