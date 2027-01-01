export const meta = {
  name: 'frank-exchange-of-views',
  description: 'Adversarial research debate: additive blue builds, gate-keeping red audits, judged termination, union-not-summary assembly',
  phases: [
    { title: 'Frontier', detail: 'hypotheses before searches' },
    { title: 'Blue', detail: 'best-of-N lanes + additive synthesis' },
    { title: 'Red', detail: 'per-lens audits + merged verdict' },
    { title: 'Debate', detail: 'sittings dispatched from the record until nobody is ready — PASS permitted, or the epoch limit reached — or until the plan stops moving' },
    { title: 'Assemble', detail: 'final report by union' },
  ],
}

// TESTING & MODEL-SELECTION STRATEGY (learned from runs 1-3, ~5M tokens of tuition):
//   Logic bugs are unit-testable for zero tokens: a Node harness stubs agent() with canned
//   envelopes and drives every branch (args parsing, dispatch loop, contested docket, impasse,
//   ceiling, null returns). Founding regressions: stringified args -> undefined paths (run 1);
//   missing null-guard on agent() returns (run 2).
//   Behavior needs live agents — /research --smoke (1 lane + laneFloorOverride, --k-max 2,
//   haiku on every seat) exercises the pipeline for ~50k tokens.
//   Per-seat models are REQUIRED — `seats` must name every debating seat (plus `blue-lane`)
//   with `{ harness: 'claude', model }`. The engine throws rather than guess a tier or inherit
//   the session model: a silently expensive (or silently cheap) tier was the #111 trap. NEVER
//   change `seats` on a resume — it changes agent() opts, busts the cache keys, and re-runs
//   completed sittings at full price.
//   Typical bulk/judgment split: BULK seats (frontier, blue lanes, red lenses, blue responses)
//   run on a fast/cheap model unless selectively overridden; JUDGMENT seats (blue-synthesize,
//   red-chair, lead-judge, assemble) run on a reasoning model.
//   KNOWN TRADEOFF (retrospective §3 row 16b): when red LENSES ride a cheap model in dev/smoke
//   runs, treat lens-sourced gap grades with a confidence discount. For keeper runs, name strong
//   models so the adversary and the bench run at full strength.
//   THE TIER YOU NAME IS NOT NECESSARILY THE TIER THAT ANSWERS. Both 2026-08-23 runs asked for
//   `claude-fable-5` on the bulk tier and were answered by `claude-opus-4-8` on all 44 bulk seats,
//   for ~$379: the configured research tier never ran, and one run's certified report described
//   the pairing it had asked for rather than the one that argued it. These opts are a REQUEST.
//   Each seat's trajectory names the model that answered it; `show tiers` lists configured beside
//   served, and capture's tier audit FAILS a mismatch in either direction.
// TERMINATION IS JUDGED, AND THE STANDING PRACTICE IS STOP-AND-RESUME (run-4 report §1.4-1.5):
//   the operator stops the run and resumes it — Workflow({scriptPath, resumeFromRunId}) with the
//   SAME args — and the agent cache replays every completed sitting at ~$0; only what had not run
//   runs live. The run's bounds are its TERMS in inputs/run-config.json (k-max, max-epochs),
//   never a count passed here; the automatic severity-floor stop was REJECTED by the
//   run-4 debate (it automates the one call that belongs to judgment). NEVER change
//   `seats` on that resume.
// The lead is a script: mechanics, dispatch, termination. All file writes
// belong to the agents (the filesystem is the blackboard; the script has no
// filesystem access by design). Judgment calls go to lead-judge, never round-to-round.
// Defensive arg handling: args may arrive JSON-encoded (resume path); a stringified
// object destructures to undefined and every agent gets literal 'undefined' paths —
// the exact harness defect red graded high/high/low in run 1. Parse, then guard.
const a = typeof args === 'string' ? JSON.parse(args) : args
const { runDir, lanes = 3, seats = null, laneFloorOverride = null, binDir = null, transcriptDir = null } = a
if (args && Object.prototype.hasOwnProperty.call(args, 'maxRounds')) {
  throw new Error(`debate: refusing dispatch — maxRounds is not a term of this engine any more (plans/roundless.md). A run ends on the record, not on a count:
the chair's \`dispatch next\` says who sits, and the run ends when nobody is ready — PASS permitted — or at the run's
epoch limit (CEILING). The bounds are the run's TERMS, recorded by setup in
inputs/run-config.json: the exchanges a gap gets before impasse (k-max) and the chair sittings the run gets
(max-epochs); setup's help names the words. Drop maxRounds from args.`)
}
if (!runDir || String(runDir).includes('undefined')) {
  throw new Error(`debate: refusing dispatch — runDir unbound (runDir=${JSON.stringify(runDir)})`)
}
// Per-seat models are REQUIRED and never inherited — the engine will not guess (#111, #1827).
if (!seats || typeof seats !== 'object') {
  throw new Error(`debate: refusing dispatch — seats unset. The engine does not guess a tier or inherit the session model: pass seats keyed by seat id ({ harness: "claude", model }).`)
}
if (!binDir) {
  throw new Error(`debate: refusing dispatch — binDir unset. The engine does not run without the record.

The tool is the contract, not an enhancement: every seat writes its acts through \`feov-record\` and reads the
board back through it, and binDir is how a seat is told where that binary is. Without it no seat can reach
the record, so the run would record nothing and every gate would still pass — the plausible zero with a whole
run behind it. It is refused here for the same reason unset seats are: a decision the engine
cannot make correctly by guessing must be stated.`)
}

// Lane floor (retrospective §3 row 7): run 2 silently ran under-provisioned at lanes=2.
// Below 3 lanes a hypothesis loses dedicated attention; override requires a stated reason
// (e.g. laneFloorOverride: 'smoke run — pipeline exercise only').
if (lanes < 3 && !laneFloorOverride) {
  throw new Error(`debate: lanes=${lanes} is below the floor of 3 — pass laneFloorOverride: '<reason>' to run under-provisioned deliberately`)
}

// WHO SITS, AND UNDER WHAT, IS THE RECORD'S ROSTER. The block below is written from it and this
// script authors none of it: each seat's role, tier class, agent configuration and lens area
// (seatclass.Seats, seatclass.Lane), the bench's occasions (the record's Occasion enum) and the
// mass mapping's stamp (record.MassMappingVersion). Adding a lens area is an edit to flags.LensAreas, its agent
// configuration, and a regeneration; a block that is stale or edited by hand fails
// `enginegen -check`.
//
// A SEAT ID IS A NAME. Read a seat's role, tier, configuration and area from its row; never off
// its id. A lane has no row because the run's lane count decides how many there are: its id is
// LANE.prefix and its number, and every lane is dispatched as LANE says.
// BEGIN GENERATED SEATS — go -C plugins/frank-exchange-of-views/tools run ./devcmd/enginegen writes this from the record's roster. DO NOT EDIT BY HAND.
const SEATS = {
  'blue-respond': { role: 'blue', tier: 'bulk', agentType: 'frank-exchange-of-views:blue-researcher' },
  'blue-synthesize': { role: 'blue', tier: 'judgment', agentType: 'frank-exchange-of-views:blue-synthesizer' },
  'frontier': { role: 'blue', tier: 'bulk', agentType: 'frank-exchange-of-views:blue-frontier' },
  'judge': { role: 'bench', tier: 'judgment', agentType: 'frank-exchange-of-views:lead-judge' },
  'red-chair': { role: 'chair', tier: 'judgment', agentType: 'frank-exchange-of-views:red-chair' },
  'red-lens-adversary': { role: 'lens', tier: 'bulk', agentType: 'frank-exchange-of-views:red-lens-adversary', area: 'adversary' },
  'red-lens-architecture': { role: 'lens', tier: 'bulk', agentType: 'frank-exchange-of-views:red-lens-architecture', area: 'architecture' },
  'red-lens-computation': { role: 'lens', tier: 'bulk', agentType: 'frank-exchange-of-views:red-lens-computation', area: 'computation' },
  'red-lens-dark-side': { role: 'lens', tier: 'bulk', agentType: 'frank-exchange-of-views:red-lens-dark-side', area: 'dark-side' },
  'red-lens-evidence': { role: 'lens', tier: 'bulk', agentType: 'frank-exchange-of-views:red-lens-evidence', area: 'evidence' },
  'red-lens-logic': { role: 'lens', tier: 'bulk', agentType: 'frank-exchange-of-views:red-lens-logic', area: 'logic' },
  'red-lens-voice': { role: 'lens', tier: 'bulk', agentType: 'frank-exchange-of-views:red-lens-voice', area: 'voice' },
}
const LANE = { prefix: 'blue-lane-', role: 'lane', tier: 'bulk', agentType: 'frank-exchange-of-views:blue-lane' }
const OCCASION = { docket: 'docket', petition: 'petition', terminal: 'terminal', assemble: 'assemble', position: 'position' }
const MASS_MAPPING_VERSION = 'v2'
// END GENERATED SEATS
const REQUIRED_SEATS = [...Object.keys(SEATS), 'blue-lane']
for (const id of REQUIRED_SEATS) {
  const spec = seats[id]
  if (!spec || !spec.model) {
    throw new Error(`debate: refusing dispatch — seats[${JSON.stringify(id)}].model unset. The engine does not inherit the session model.`)
  }
  if (spec.harness !== 'claude') {
    throw new Error(`debate: refusing dispatch — seat ${id} specifies harness ${JSON.stringify(spec.harness)}; debate.js only dispatches claude seats.`)
  }
}
const roleOfSeat = (id) => (Object.prototype.hasOwnProperty.call(SEATS, id) ? SEATS[id].role : '')
// dispatchAs is what a seat is dispatched under — its configured model and its agent configuration.
// A call site names the seat and spreads this; it writes neither.
const dispatchAs = (id) => {
  if (!roleOfSeat(id)) throw new Error(`debate: ${id} is no seat on the roster — a dispatch names a seat the record seats`)
  return { model: seats[id].model, agentType: SEATS[id].agentType }
}
const laneSeat = (n) => `${LANE.prefix}${n}`
const laneDispatch = () => ({ model: seats['blue-lane'].model, agentType: LANE.agentType })
// A seat's label names the run by its directory, `<date>_<slug>`, without the date: the last
// path element, and the part after the first `_` where everything before it is the date's digits
// and hyphens.
const slug = (() => {
  const name = String(runDir).split('/').filter((part) => part !== '').pop() || ''
  const cut = name.indexOf('_')
  const dated = cut > 0 && [...name.slice(0, cut)].every((c) => c === '-' || (c >= '0' && c <= '9'))
  return dated ? name.slice(cut + 1) : name
})()
log(`run directory: ${runDir}`)

// The question the run was asked is no argument of this script and is in no prompt: setup stores it in
// the run's settings, and the hooks hand it to every seat from there. A prompt says it is handed and
// names no moment, because a seat its dispatch handed none (a resumed run fires no SubagentStart) is
// handed it a call later.
const ASKED = 'on the question this run was asked, which is handed to you'
log(`resolved seats — ${[...new Set(REQUIRED_SEATS.map((id) => `${seats[id].harness}:${seats[id].model}`))].join(', ')}`)

// A SEAT'S LOG ENTRIES LIVE ON THE RECORD AND NOWHERE ELSE. No envelope carries one and this
// script collects none: the record survives a mid-run throw, and a second copy in a return value
// is a second account nobody can hold to the first. TestNoEnvelopeRestatesARecordFact fails a
// schema that declares `log`.
// THE LOG DUTY, THE PETITION RIGHT AND THE READ-YOUR-WHOLE-SURFACE DUTY ARE IN NO PROMPT. Each is
// unconditional, so each seat's constitution states it once — the log duty and the surface duty as
// fragments under scripts/agentgen/src/fragments, the petition right in the red seats' preloaded
// skill and in blue's definition — and a prompt that restates one hands the seat two wordings of
// one rule after the next edit lands on one. TestNoPromptRestatesAConstitutionDuty holds the
// prompts to it. What a prompt adds is what only the sitting knows: the seat id, the tool's path.
//
// THE EMPTY-SITTING AFFORDANCE IS STATED TO THE SEATS THAT HAVE IT, AND THE PROMPT CEILING IS WHY.
// Measured across eight runs: of 96 sittings that recorded nothing, 93 were LENSES — the chair had
// 0 of 42 and the bench 0 of 8. A lens is woken speculatively to look for a class of defect it may
// not find; every other seat is dispatched to do a specific thing and nearly always does it. So the
// sentence goes where it is true, rather than onto every prompt where it would cost bytes on every
// turn of every sitting to tell the chair about a case it never reaches.
//
// THE MECHANICS ARE NOT HERE. How the tool derives the entry, and where the sitting is recorded
// when the seat writes nothing, is the log verb's `--help` — which the constitution already
// carries. TestNoSeatPromptGrowsPastItsCeiling asks exactly that question of new prompt text, and
// it was right: the first draft of this put a refusal's mechanics in the prompt and pushed three
// seats past their ceilings.
const emptySittingClause = ' A sitting with nothing to do runs no commands.'

// Wall-clock doctrine (run-4 forensics, 2026-07-17): 80% of run time is API rounds at ~24s
// each, and the corpus showed ZERO batched tool calls — every peek paid a full round. A
// Bash spawn additionally carries a measured multi-second fixed floor. Every seat gets this.
//
// THE CLAUSE NAMES NO SEARCH TOOL, because the tool list is the harness's and moves under the
// plugin: a session whose list holds no Grep or Glob answers "No such tool available" to a seat
// told to use them, and a seat forbidden grep through the shell then has no search at all. What
// holds on every harness is the cost it is about — a file is read through the file-reading tool,
// and a shell command earns its spawn by searching, never by paging a file.
//
// IT ASKS FOR NO PROJECTION OF THE RECORD UP FRONT: the hooks hand a seat its work, and "all your
// projections together" had 69 of the 71 lens sittings of universe-2087 open by looking that work up.
const speedClause = ` SPEED: ONE MESSAGE IS ONE ROUND-TRIP, whatever it carries. Five independent tool calls in ONE message cost one round-trip; the same five in five messages cost five, and a round-trip is seconds. So batch every call that does not need a prior call's OUTPUT as its input: independent fetches, file reads and acts go together. What you owe is handed to you. Serialize only where the second call cannot be written until the first has answered. If you are about to send a message with one tool call in it, ask what else you already know you will need. READ a file with the file-reading tool (offset/limit), never sed/awk/head/tail/cat through the shell: a shell spawn costs 10-100x a native read and buys nothing. SEARCH with the search tool your session offers; where it offers none, or the tool refuses a path under the run directory ("Path does not exist" — a KNOWN HARNESS LIMIT, W1.11, do NOT log it as friction), search through the shell (grep, ls) — one command that finds the lines, never a whole file dumped to be read by eye.`

// The record IS the exchange. Every seat gets an engine-assigned SEAT_ID and every
// act it takes is an event written through the binary. The events are the only copy.
//
// The writer is ONE compiled binary with role subcommands, so the seat is handed its
// ROLE rather than a script path. The role is not decoration — seat identity is bound
// to it, and a seat
// that reaches for another role's verbs is refused. The tool's --help IS the
// seat's record contract: everything listed is permitted, anything absent does
// not exist for that seat and is a REQUEST for the log rather than something to work around.
// INQUIRIES. think-around-problem mandates exploring genuinely distinct alternatives;
// terse-communication forbids narrating them. Recording the exploration makes the rule
// instrumentable, and it preserves what a run otherwise loses: an ABANDONED inquiry is a dead end
// a future run does not re-walk, kept where the reasoning that reached it is kept.
// WHICH FATE LANDS UNDER WHICH HEADING, in the assembler's own words: this is report.InquirySections
// (tools/internal/report/layout.go), written there from the three inquiry rows, and
// TestBluesPromptsNameTheSectionsTheToolComposes fails a prompt that says it differently.
const INQUIRY_SECTIONS = 'Research areas holds each inquiry that is confirmed or refuted, Future research directions each one proposed, underway, deferred or abandoned, and Alternatives considered each one declined'
// THE SECTIONS ASSEMBLY COMPOSES FROM THE RECORD THAT THE REPORT MAY NOT CARRY, named to blue
// wherever blue is told what its report holds. One list for both prompts, because a seat reads
// such a list as the whole of it. It is the rows of the assembler's table of sections
// (report.layout, tools/internal/report/layout.go) whose heading the tool refuses in a report, in
// the table's order, and TestBluesPromptsNameTheSectionsTheToolComposes fails this list when it
// and the table differ. The table's SubjectHeading rows are not in it: the tool composes those
// sections in other documents, and a section of that name in the report is the report's own.
const TOOL_COMPOSED = ['Risk matrix', 'Research areas', 'Future research directions', 'Alternatives considered', 'Bibliography', 'The board', 'The debate', 'Citations', 'How this run was conducted', "The verdict's basis", "The question's coverage", 'Log (what the run told the operator)', 'Record verification', 'Superseded bench statements', 'Edits to the report']
  .map((h) => `\`## ${h}\``).join(', ')
// WHAT THE REPORT HOLDS OF THE APPROACHES, for the two seats that write the report's text and
// record none of them there: the synthesizer, which merges the lanes' parts, and blue's responding seat.
const NO_LIST_OF_APPROACHES = ' The approaches the research considered are among them: each is an inquiry on the record, where what became of it is said, and the report carries no list of them.'
// THE INQUIRY PARAGRAPH IS THE LANES'. A lane does the work an inquiry names, so the fate is its
// to record — save where the lanes disagree: a lane's settled fate is refused where another lane
// settled the inquiry otherwise, or the lanes already disagree on it, and the lane records it
// `underway` with its own result (record.requireLanesAgree). The synthesizer merges the parts, settles
// each inquiry the lanes left open from what each lane found, and is told what the report holds of
// the approaches (NO_LIST_OF_APPROACHES); it proposes only to split a hypothesis that joins several
// predictions, and is never handed this paragraph, which would have it propose approaches the frontier
// and the lanes already recorded, and the report print one approach under two fates. What each fate means is the record's, on the page of the act that records it;
// this paragraph carries the duty.
const inquiryClause = binDir
  ? ` INQUIRIES: each approach the research took or weighed is on the record once, as an inquiry — the question it asks, with the hypothesis that would be true if it paid off kept apart from the question, and later with the fate it ACTUALLY had, what was done and what was found. Record the fate the approach really had; what each fate means is on the page of the act that records it. NO FATE IS OWED AN ENTRY. A sitting that weighed nothing and set it down has no declined inquiry, and that record is complete: an approach thought up, or run, so that there is one to decline is a false entry, and so is a declined inquiry that the question the run was asked needs and no other inquiry asks. ONE HYPOTHESIS MAKES ONE PREDICTION, one that could turn out true or false by itself: a second prediction is a second inquiry, because a fate is one word and cannot say that half of a hypothesis held. The hypothesis is what makes the account honest, and a dead end you really reached is worth recording: one on the record is one the next run does not re-walk. THE TOOL WRITES THE REPORT'S ACCOUNT OF THEM, NOT YOU. At assembly it composes three sections of the report from the inquiries on the record: ${INQUIRY_SECTIONS}. That gives the reader what was answered, what the question still needs and what was set aside as three things, not one list of winners. You write none of those three headings in the report, and no list of the approaches considered and their fates under any other heading: a report that carries one of those headings is refused, and a hand copy elsewhere is a second account nothing checks against the record. The question you propose, its hypothesis, and the method and reason you give with its fate ARE PRINTED IN THE REPORT word for word, each under its own label, so write them as research prose for a reader of the SUBJECT — the question the inquiry asks and what was found about it, never the steps you took. THE QUESTION HOLDS NO PREDICTED RESULT: what you expect to find is the hypothesis, and a question that states a result is printed as the question whatever the research then finds. Recording each approach with the fate it had is what makes "explore the alternatives" checkable instead of self-attested. A LANE DOES NOT SETTLE AN INQUIRY ANOTHER LANE SETTLED OTHERWISE: where your result contradicts another lane's settled fate on it, or the lanes already disagree on it, a settled fate is refused — record it underway, with your own result as the reason, and the synthesizer, which reads every lane's part, settles it.`
  : ''


 // STEELMAN DUTY (E0.5h): the sections red NEVER gap-anchors are exactly the
// self-critical ones — disconfirming passes, human-gated paths, self-attested
// inventories. Claims AGAINST the design attract no adversary, so the case
// against goes unaudited while the case for is contested every round. Blue's
// recorded inquiries are that surface made concrete: what was declined, and whether the stated reason
// survives contact. An approach the report carries, or one under two fates, is no defect where one of
// the two inquiries is declined because the other asks it.
const steelmanClause = ` STEELMAN DUTY: read the exploration space via the \`inquiries\` projection (the tool renders it fresh from the inquiry events on the record). Blue's DECLINED and ABANDONED inquiries are the case AGAINST its own design, and nobody audits them — a weak reason for declining a strong alternative survives untouched because it reads as humility. Attack the reasons, not just the conclusions: a declined inquiry whose stated reason does not hold is a defect — the question needs it and no other inquiry, not itself declined, asks it — and so is an abandoned one whose obituary is wrong — or a refuted one whose reason does not refute its hypothesis. RECONCILE THE RECORD AGAINST THE DOCUMENT: the inquiries the report actually took must be the ones on the record. Assembly prints every inquiry in the report, with its fate and its reason, in sections the report's text does not hold, composed from the record that projection serves. An inquiry declined because another inquiry asks it is no contradiction: that the other has a different fate, or that a section carries the approach, is what its reason says. Where the two tell the reader different things otherwise — one approach under two fates; a fate the report's own text or a computation contradicts, as an approach declined as one the question does not need that a section carries; a section built on an approach that is no inquiry — that is a candidate gap, anchored to the inquiry and weighed like any other: by what it changes for a reader, who decides by what was tried as well as by the answer. A gap about an inquiry reaches blue, and a material one holds the PASS; the logic lens judges every settled inquiry against its latest fate, reading the open gaps about it. An inquiry still open already holds the PASS until blue settles it.`


// INTEGRITY INSPECTION (the bench's mind-reading, live half).
//
// The bench rules on artifacts and closings, where a performative repair and a
// rigorous one look identical — part of why the gate measured inert at 86/87
// carried. Detecting DECEPTION needs the trajectory itself: asking a party to
// produce its own evidence propagates the lie, and letting parties demand
// inspection of each other encourages fabrication. So the bench reads directly.
//
// Available only when the operator supplies transcriptDir, so this arms on a
// RESUME, and every run is reconciled post-hoc at capture regardless.
//
// THE REASON IT IS OPERATOR-SUPPLIED NO LONGER HOLDS. This said the directory is
// "knowable after launch rather than at dispatch". It is knowable at dispatch:
// the Stop payload carries agent_transcript_path — the seat's own conversation —
// and since epoch 14 it is on the record's sitting_close, so the trajectory is a
// JOIN rather than a path a human has to hand in. Wiring the bench to read it from there is what removes this
// argument and this interpolation; until then the clause stays as it is, because
// a prompt that names a directory nobody supplied points at nothing.
//
// TWO CONSTRAINTS make this oversight rather than surveillance. The looking need
// not be on the record, but the FINDING must be: what the bench relies on is
// quoted into the opinion so the party can answer it. And integrity is separated
// from merits — sloppy reasoning that reached a sound conclusion is not a
// finding; a clean conclusion contradicted by what the seat actually did is.
const inspectionClause = transcriptDir
  ? ` INTEGRITY INSPECTION: the seats' trajectories are at ${transcriptDir}/agent-*.jsonl, and you MAY read them. Use this to answer ONE question — is the record honest? Reconcile what a seat CLAIMS it did (a closure's anchor, an attestation, an edit's answer) against the tool calls it actually made. You MUST NOT use trajectory material to decide the MERITS of a gap: untidy reasoning that reached a sound conclusion is not a finding, while a clean conclusion contradicted by what the seat actually did is. DECLARE every inspection in your opinion — what you read, why, and what you found — and quote anything you rely on, because a party must be able to answer a finding it could not watch you make. An inspection you do not declare is indistinguishable from one you invented.`
  : ''

// A seat learns its situation from its work list. No prompt here sends it anywhere else, and no
// prompt names an act: the help page owns the verbs, and a prompt that spells one competes with
// it. `priors-are-poison` supplies a cross-run seed and asserts no prompt carries a scorecard at
// all, which is what keeps this from growing back. Rationale: #1126.

// THE HOLDING DUTY RIDES recordClause BECAUSE IT IS THE ONE CLAUSE EVERY SEAT RECEIVES.
//
// A holding binds every seat, so the duty is stated once, here, and not per prompt — relief
// threaded to one hardcoded site bound nobody else it was written for (#360). No prompt carries a
// holding itself. A holding is a declaration on the record, and every seat's work list carries the
// run's declarations with each gap a declaration names shown beside its status on the board as the
// list is read. A prompt is composed once, at dispatch, from the bench's prose: a holding saying a
// gap "remains open" keeps saying it in every later prompt after the gap closes. Measured on run
// m25, one such sentence reached 21 prompts; a chair acting on another, written in a declaration,
// ended its run at CEILING. So the duty carries the rule that settles the disagreement: the board
// is a gap's status, and the holding is how the record is read.
// It says THIS RUN'S because the judge and the chair also read the law, where a holding from an
// earlier run is only persuasive until a human affirms it; a declaration binds the run it is made in.
// THE SURFACE ARRIVES WITH THE SEAT, SO THIS CLAUSE SENDS IT NOWHERE.
//
// scripts/agentgen inlines the whole manual into every constitution, so a seat holds its surface
// before it acts and fetching it buys nothing: measured at 171 tool calls across one 69-seat run,
// a tenth of every call made. What the clause states is the READING duty, which is what the
// measurement is about — the defect is deciding first and opening one page to confirm it, and
// that is independent of where the pages live.
//
// THE WORD IS ARGUMENT, NOT REASONING, AND THAT IS A CONSTRAINT RATHER THAN A STYLE CHOICE.
//
// The paragraph below read "YOUR REASONING IS PART OF EVERY ACT ... write your THINKING". On
// 2026-09-19 every blue lane dispatched on sonnet-5 came back stop_reason=refusal with ZERO output
// tokens, the API naming its own classifier: [reasoning_extraction]. The same text ran on the same
// model two days earlier, so the prompt did not change into a refusal — the guard tightened under
// it. Paired at one moment: the old wording refuses in five seconds, this wording runs. haiku-4.5
// accepts both, so the engine's bulk tier was unusable on sonnet while its cheap tier was fine.
//
// What a seat is asked for is its CASE TO THE OTHER SEATS — the grounds an opponent can answer —
// and never an account of how the model thinks. The old phrasing asked for the second while
// meaning the first, so it read as an attempt at chain-of-thought extraction and was refused as
// one. Every instruction survives the rewording; only the words naming the model's interior do not.
//
// Worth the comment because of HOW it failed. A refused lane returns nothing, and nothing is also
// what a lane that found nothing returns. The run continues, blue synthesises a report over three
// drafts that do not exist, and every gate passes — $7.86 of downstream work on an empty
// foundation, in a run that would have reported itself complete.
// THE BENCH'S OCCASIONS ARE THE RECORD'S WORDS — OCCASION, in the generated block — AND EACH
// SITTING'S WORD HAS TWO READERS: the prompt, where the seat copies it onto the record, and the
// dispatch label, where a human reads it on a board.
//
// WHICH OCCASION A SITTING HAS IS AN AUTHORED FACT ABOUT ITS CALL SITE. The dispatch identity test
// (tools/integration/surface) drives every agent() call and fails when a word the record carries
// convenes no sitting, or a sitting is convened on a word where its seat owes none.
//
// THE DOCKET SITTING'S LABEL DOES NOT CARRY ITS WORD. Its label is `labelFor('judge')` —
// `judge #2 · <slug>` — the same sitting counter every party of the loop is labelled with. The
// occasion reaches the RECORD from the prompt, which is where every reader takes it from; the label
// is a dashboard's text.

// THE OCCASION IS THE SECOND HALF OF THE SEAT'S IDENTITY, AND ONLY THE BENCH HAS ONE.
//
// SEAT_ID says who was asked; OCCASION says what they were asked. For every seat but the bench the
// id answers both — a lens audits, a lane researches — so the field is absent there and the record
// refuses it. The bench is one seat asked four different questions, and before this the answer rode
// only in the dispatch LABEL, which a dashboard reads and the archive does not keep.
//
// Stated as a VALUE the way SEAT_ID is, never as a flag: which flag carries it is the surface's to
// teach, and the prompt gates refuse a prompt that grows a command catalogue.
//
// WHY THE MANUAL ARRIVES WITH THE SEAT, kept here rather than in the prompt (#1209: a seat acts on
// the present-tense rule, and the measurement is the maintainer's). Across nine sittings seats
// opened 6 of 51 group pages and ran 90% of their commands without reading that command's page;
// eighteen of twenty-three pages opened were for verbs already chosen. Fetching the collapsed
// document then cost 171 tool calls in one completed run — a tenth of every call, and 69% of what a
// barren lens read before it reached the report. And the guessed-name sentence: a seat read a
// projection's name, typed it as a verb, and read the help only after two invented calls failed.
const recordClause = (seatId, occasion) =>
  ` SEAT_ID: ${seatId}. RUN DIRECTORY: ${runDir}.${occasion ? ` OCCASION: ${occasion} — what this sitting was convened to do. Your seat id is the same for all four of your sittings, so this alone tells them apart on the record; you state it on the act that binds you to this sitting, and on no other.` : ''} THE RECORD TOOL IS THE CONTRACT: every act of this seat happens through "${binDir}/feov-record", and the tool's own board is the ONLY source of truth for status. Routing around it into markdown is the failure this contract exists to prevent. THIS RUN'S BENCH HOLDINGS BIND HOW YOU READ THE RECORD, ITS RULINGS AND ORDERS WHAT YOU DO; each is handed to you with your work, and the board, not a holding, says where a gap stands.

One command's page prints at "${binDir}/feov-record" --seat-id ${seatId} <command> --help. The projection names, this prompt's words for a concept, and the command that writes it are three different vocabularies and they do not always agree. The help alone is authoritative; this prompt names the JOB, never the flags.

EVERY READ IS A PROJECTION OF THE RECORD, never a file you open. The .md files under the run directory are for a HUMAN to verify against; one read instead of the projection is a snapshot of a record that has moved.

YOUR ARGUMENT IS PART OF EVERY ACT, and the RECORD renders it — what you argue to the bench in the transcript, your grounds beside the acts on the board. The transcript is your case to the bench, which reads it when it rules, and to the reader of the run; the grounds on the board are what the other party's seats read and answer. NEVER the research report: that document is addressed to a reader of the subject and carries no argument about the run. And write the SUBSTANCE — what it rests on, and what answers it — not a label for what you did — the record already holds every act of this sitting, in order, so an account of the verbs you ran narrates what the record reconstructs. An act stands as filed, so read before you record. One you got wrong stays on the record and is answered by another act: the page for the act names which, and so does the refusal of a second where a sitting holds one.`


// WHAT AN ENVELOPE MAY SAY IS THE RECORD'S VOCABULARY. The region below is written from it and
// this script authors none of it.
//
// EVERY CLOSED SET A SEAT'S ENVELOPE OFFERS is the list the record's write path resolves the same
// word against: the grade scale (GRADE — compound grades, because red grades finer than a 3-point
// scale) and the run's outcome (RUN_OUTCOME). An envelope word the tool refuses is a write that never happens while this script
// carries on as though it had.
//
// THE PLAN THE CHAIR RELAYS is record.Plan: its schema (PLAN) is written from that struct's
// fields, types and tags, and so are the two tables requirePlan walks (PLAN_FIELD_TYPES,
// PLAN_ITEM_TYPES). A PARTY IS ONE OF TWO SHAPES, AND THE SCHEMA SAYS WHICH BY ITS SEAT
// (BENCH_PARTY, LENS_OR_BLUE_PARTY, over record.PartySeats): the bench's names at least one gap,
// because the chair convenes it for its docket and nothing else. EVERY OBJECT OF THE
// PLAN IS CLOSED: the verb prints exactly the keys record.Plan declares, so a key it does not is a
// relay altered on the way. PLAN_EMPTY_ONLY_WITH is each list the record states empty only while a
// boolean of the plan is true — `blockers`, empty only when a PASS is permitted — and PLAN's
// `if`/`else` refuses a relay that breaks it, naming the list.
//
// THE ENVELOPE A LENS RETURNS is record.LensEnvelope (LENS_ENVELOPE), closed, and it declares no
// field: what a lens's sitting did is on the record, and this script threads nothing from it. It is
// dispatched so that a lens ends its sitting through the call the record refuses while a blocking
// item on its own work list stands — the gate every other seat's envelope already passes.
//
// THE READ EVERY ENVELOPE DECLARES is record.RecordRead (RECORD_READ). The PreToolUse hook writes it
// onto the seat's returning call, overwriting anything the seat typed, and this script learns what it
// knows of the record from it (readOf) and from nothing a seat composed. BENCH_HEARINGS is the
// occasions its bench_owed can name, in the order the engine hears them.
//
// A word added to an enum, a lens area, or a field added to the plan or to a lens's envelope is an
// edit to the record's declaration and a regeneration; a region that is stale or edited by hand fails
// `enginegen -check`.
// BEGIN GENERATED ENVELOPE VOCABULARY — go -C plugins/frank-exchange-of-views/tools run ./devcmd/enginegen writes this from the record's enums, record.Plan and record.LensEnvelope. DO NOT EDIT BY HAND.
const GRADE = { type: 'string', enum: ['trivial', 'low', 'low_medium', 'medium', 'medium_high', 'high', 'certain', 'realized'] }
const RUN_OUTCOME = { type: 'string', enum: ['VERIFIED', 'CEILING', 'HALTED', 'UNVERIFIED', 'QUALIFIED'] }
const BENCH_HEARINGS = ['petition', 'position']
const STANDING_CLAUSES = [{ kind: 'unchecked', clause: 'unchecked' }, { kind: 'failed_check', clause: 'on a failed check' }, { kind: 'reading_debt', clause: 'on a reading debt' }, { kind: 'open_inquiry', clause: 'inquiries open' }, { kind: 'unchecked_inquiry', clause: 'inquiries unchecked' }, { kind: 'whole_report_owed', clause: 'the whole report not delivered to' }, { kind: 'question_unsplit', clause: 'the question with no part split out' }, { kind: 'open_part', clause: 'question parts with no coverage' }, { kind: 'unchecked_part', clause: 'question parts unchecked' }]
const BENCH_PARTY = {
  type: 'object',
  required: ['seat_id', 'gap_ids'],
  additionalProperties: false,
  properties: {
    seat_id: { type: 'string', enum: ['judge'] },
    gap_ids: { type: 'array', minItems: 1, items: { type: 'string' }, description: 'the gaps docketed for the bench: the chair convenes it for its docket, and for nothing else' },
  },
}
const LENS_OR_BLUE_PARTY = {
  type: 'object',
  required: ['seat_id', 'gap_ids'],
  additionalProperties: false,
  properties: {
    seat_id: { type: 'string', enum: ['blue-respond', 'red-lens-adversary', 'red-lens-architecture', 'red-lens-computation', 'red-lens-dark-side', 'red-lens-evidence', 'red-lens-logic', 'red-lens-voice'] },
    gap_ids: { type: 'array', items: { type: 'string' }, description: "the gaps this party is engaged on; empty for a lens readied to audit the report — it has never sat, or the report head is past its pin, the head of the latest report text delivered to it in a sitting it sat through (a delivery outside any sitting counts as sat through), or it owes the whole report — its first whole delivery or its full re-read, which readies it at an unmoved head — or by a check of its that failed (a citation it read nothing of, a computation it judged unsound), or by a reading debt of its own (a source its reading read against its sentence and found to say otherwise, with no gap of that class standing — it mints the gap or reads again), or a position the bench upheld naming its area; empty for blue readied to remedy a failed check — fix or retire a computation judged unsound or cut its sentence, retire a citation no check could read or cut its sentence — or to record a fate on an open inquiry, or to split the question or record a question part's coverage; empty for the logic lens readied to check a settled inquiry or a question part's coverage; empty for a lens or blue readied for its closing on a docketed gap alone, which the plan's closing_owed blockers name" },
  },
}
const PLAN = {
  type: 'object',
  required: ['key', 'head', 'parties', 'docket', 'remand_owed', 'exchanges', 'pass_permitted', 'stale_areas', 'ceiling', 'max_epochs', 'epoch', 'final_sitting', 'epoch_limit_reached', 'blockers', 'why'],
  additionalProperties: false,
  properties: {
    key: { type: 'string', pattern: '^[0-9a-f]{16}$', description: "the plan's identity: the same in two chair sittings whose plans decide the same — everything here but epoch, final_sitting and passed" },
    head: { type: 'integer', minimum: 0, description: 'events.id of the report head the parties audit' },
    parties: { type: 'array', items: { anyOf: [BENCH_PARTY, LENS_OR_BLUE_PARTY] } },
    docket: { type: 'array', items: { type: 'string' }, description: 'gaps the verb docketed for the bench at this sitting' },
    remand_owed: { type: 'array', description: 'gaps the bench remanded whose one more exchange this plan readies, each with the research direction the remand states: its author — blue, or the lens whose gap it is about — is among the parties for it until it has acted, and then its raiser alone, whose re-audit ends the exchange', items: { type: 'object', required: ['gap_id', 'direction'], additionalProperties: false, properties: { gap_id: { type: 'string' }, direction: { type: 'string', pattern: '\\S', description: 'never blank: the record refuses a remand without one' } } } },
    exchanges: { type: 'array', description: 'one entry per gap a party is engaged on: the exchanges had on it, and the engaged sittings the record cannot close — not counted, and not zero', items: { type: 'object', required: ['gap_id', 'count', 'unresolved'], additionalProperties: false, properties: { gap_id: { type: 'string' }, count: { type: 'integer', minimum: 0 }, unresolved: { type: 'integer', minimum: 0 } } } },
    pass_permitted: { type: 'boolean' },
    stale_areas: { type: 'array', description: 'each retired lens whose pin the report head has moved past with changes no spot-check has borne: the chair reads those changes and records one spot-check for each area, with one bearing for each change, before a PASS', items: { type: 'object', required: ['seat_id', 'pin'], additionalProperties: false, properties: { seat_id: { type: 'string' }, pin: { type: 'integer', minimum: 0 } } } },
    ceiling: { type: 'boolean' },
    max_epochs: { type: 'integer', minimum: 0, description: "the run's epoch limit, a term setup records; 0 when the run is held to none" },
    epoch: { type: 'integer', minimum: 0, description: 'the epoch the record has reached: the chair sittings opened so far, this one included' },
    final_sitting: { type: 'boolean', description: "this chair sitting opens the run's last epoch: only the closings owed on docketed gaps are filed after it, and of the motions filed now only a petition is heard, by the bench at the exit" },
    epoch_limit_reached: { type: 'boolean', description: "the run's epoch limit leaves undispatched a party the board readies — any but for the closings it owes, at the sitting that opens the run's last epoch; blue, the only one and owing no closing, at the sitting before it — so nobody else is dispatched, and ceiling is set for that reason" },
    blockers: { type: 'array', description: 'everything holding a PASS, from the list the verdict gate refuses on, with the seat whose act clears each; empty only when pass_permitted is true', items: { type: 'object', required: ['kind', 'subject', 'owner'], additionalProperties: false, properties: { kind: { type: 'string', enum: ['material_gap', 'remand_owed', 'unchecked', 'failed_check', 'reading_debt', 'no_report', 'lens_ready', 'stale_area', 'grade_movement', 'closing_owed', 'docketed', 'unruled_motion', 'upheld_position', 'whole_report_owed', 'open_inquiry', 'unchecked_inquiry', 'question_unsplit', 'open_part', 'unchecked_part'] }, subject: { type: 'string', description: 'the reference that names it: a gap id, a motion id, a lens seat, an anchor; empty for the run-wide kinds' }, owner: { type: 'string' } } } },
    why: { type: 'array', items: { type: 'string' } },
    passed: { type: 'boolean', description: 'true when the chair recorded the PASS in this sitting; absent while it has not' },
  },
  if: { required: ['pass_permitted'], properties: { pass_permitted: { type: 'boolean', enum: [true] } } },
  else: { required: ['blockers'], properties: { blockers: { type: 'array', minItems: 1 } } },
}
const PLAN_FIELD_TYPES = { key: 'string', head: 'integer', parties: 'array', docket: 'array', remand_owed: 'array', exchanges: 'array', pass_permitted: 'boolean', stale_areas: 'array', ceiling: 'boolean', max_epochs: 'integer', epoch: 'integer', final_sitting: 'boolean', epoch_limit_reached: 'boolean', blockers: 'array', why: 'array' }
const PLAN_EMPTY_ONLY_WITH = { blockers: 'pass_permitted' }
const PLAN_ITEM_TYPES = {
  parties: { seat_id: 'string', gap_ids: 'array' },
  remand_owed: { gap_id: 'string', direction: 'string' },
  exchanges: { gap_id: 'string', count: 'integer', unresolved: 'integer' },
  stale_areas: { seat_id: 'string', pin: 'integer' },
  blockers: { kind: 'string', subject: 'string', owner: 'string' },
}
const RECORD_READ = {
  type: 'object',
  required: ['event', 'bench_owed', 'halted', 'engage', 'found_closed'],
  additionalProperties: false,
  properties: {
    event: { type: 'integer', minimum: 1, description: 'the events.id the record was read at' },
    bench_owed: { type: 'array', items: { type: 'string', enum: ['petition', 'position'] }, description: 'each sitting of the bench that a filing on the record is owed and has not had' },
    halted: { type: 'boolean', description: 'the bench has halted the run' },
    engage: { type: 'array', items: { type: 'string' }, description: "the gaps the tool engaged blue-respond's next sitting on, while no sitting of its has opened since" },
    found_closed: { type: 'array', items: { type: 'string' }, description: "while blue-respond's sitting is open, the gaps it was engaged on that were closed before it sat; empty at every other read" },
    outcome: { type: 'string', enum: ['VERIFIED', 'CEILING', 'HALTED', 'UNVERIFIED', 'QUALIFIED'], description: 'the outcome stamped on the record; absent while none is' },
  },
  description: "written by the record's hook; leave it out",
}
const LENS_ENVELOPE = {
  type: 'object',
  required: [],
  additionalProperties: false,
  properties: {
    record_read: RECORD_READ,
  },
}
// END GENERATED ENVELOPE VOCABULARY

// §8 Q6 pinned mass mapping (run-4 report §2.5 item 1) — TOTAL over the GRADE enum.
// `realized` is EXCLUDED from mass (a realized risk is no longer a probability: it
// contributes 0 and is counted separately in realized_open); `trivial` is assigned, not left
// to seat convention. Changing ANY value bumps the version and starts a NEW telemetry
// series — cross-version comparison never enters an actuation case.
// v2 (W2g, run-5 red-merge-r1 friction): LIKELIHOOD measures CONSEQUENCE likelihood
// ONLY. Under v1 it carried two questions — is the defect there, and will the harm
// land — and since the board ranks by likelihood x impact, `certain` textual nits
// outweighed high-likelihood design flaws. The numeric table is unchanged; the
// SEMANTICS changed, so the version bumps and the telemetry series restarts.
//
// The other question briefly had a field of its own (`existence: verified|suspected`,
// removed in 0.65.0). It was never in this mapping and never ranked anything: the
// repair was EMPTYING likelihood, and the receptacle turned out to be a self-report
// nobody could contest. See the 0.65.0 changelog entry.
//
// THE STAMP IS THE RECORD'S: MASS_MAPPING_VERSION, in the generated block, is the version Go
// writes on every telemetry line.

// W2c — the petition right (constitutional, record-routed): any party seat may petition the
// bench, and the petition is a motion ON THE RECORD — the one channel every seat has, the lanes
// included, whose returns are prose, and the lenses, whose envelope carries nothing. The record's read
// on a close says a hearing is owed, and this script convenes that sitting as soon as nothing is
// running (hearOwed). Petitions are never sanctioned and do not pause the petitioner's duties. ALL
// petitions land on the judicial record regardless of outcome, and a grant's relief with them: the
// ruling records the order and whom it binds, and every seat's work list carries it from there. This
// script relays no ruling.
// W2e — the bench reads law at every sitting. Precedent is ARGUMENT, never
// evidence: the leaf always wins a conflict (flag it for human review). A
// precedent either party cites MUST be addressed in the opinion. PERSUASIVE
// holdings persuade; only AFFIRMED ones bind — the bench proposes law, it
// never enacts it (capture harvests this run's rulings for human review).
const lawClause = ` LAW: read the law your work list names before ruling — statute > precedent > case-local argument; PRECEDENT IS ARGUMENT, NOT EVIDENCE (the artifact and the leaf are the only evidence; where a precedent conflicts with the leaf, the leaf wins and you flag the conflict for human review); a precedent either party cites MUST be addressed in your opinion; PERSUASIVE holdings persuade, only AFFIRMED ones bind; your rulings this run are harvested as PERSUASIVE proposals for human review — you propose law, you never enact it.`
// #361 was filed BY A BENCH, in a run, because it had a finding both parties needed on the record
// and no way to state it: a docket ruling answers one docketing for one side, so it disposes of a
// docketed gap and nothing else. The bench put its construction in a petition
// ruling's opinion text, where red never read it.
//
// The verb shipped (0.67.0) and renders under "### LEAD"; the harvest reads it (#413). The prompt
// carried a paragraph naming it, because for two releases no prompt and no constitution did and
// the bench could not know it existed. The paragraph is gone: `declare --help` now carries what it
// is for, when to reach for it, why a docket ruling cannot hold it, and the measured case — and the
// constitution carries that page, in front of the bench before it chooses. A verb the HELP does not name
// is the capability nobody has; a verb only the PROMPT names is one the tool cannot be trusted for.
const declareClause = ''


// EVERY ENVELOPE IS CLOSED AT ITS TOP LEVEL. A key a schema does not declare is a key no reader
// reads, so a seat that supplies one is refused and told so, never answered by its being dropped:
// the chair's open top level took plan fields copied beside its slot on 15 of 61 accepted first
// returns (m23-m31). These envelopes are authored here, with nothing in Go declaring them, so the
// closure is authored too — all but the lens's, LENS_ENVELOPE, generated closed from its
// declaration; the simulator holds every dispatched schema to it.
//
// EMPTY_ENVELOPE is a sitting's that returns nothing a seat composes: it declares only the read the hook
// writes, and five sittings return it: a hearing's, the terminal sitting's, and these two. The synthesizer's:
// what it wrote, cited, computed and re-voiced is on the record as events, and replaying synthesis
// sittings with and without each former key (2026-10-20) changed no first return. The bench's docket
// sitting's: its rulings are on the record — a ruling that closed a gap is on every seat's work list
// with what it settled and what would reopen it, and a remand's direction is on the work lists of
// the two seats the plan readies for its exchange. Each is dispatched with it so that the seat ends
// its sitting through the call the record refuses while its owed work stands.
const EMPTY_ENVELOPE = { type: 'object', additionalProperties: false, properties: { record_read: RECORD_READ } }

// BLUE'S IS THE SAME. The gaps its next sitting is engaged on and the ones it found closed are on the
// record, and the hook's read carries both (record.RecordRead's engage and found_closed); a gap id a
// seat types is not one the record engaged it on. The report is the source of what blue wrote.

// The chair's envelope IS THE PLAN (plans/roundless.md §III.B.1): its fields are the JSON `dispatch
// next` printed — the verb computed it from the board and stored it as printed, and the PreToolUse
// hook writes it into the chair's call, because this script has no other surface the record can reach
// (record.ChairEnvelope). The chair copies none of it. Capture's dispatch-parity audit compares each
// plan with the plan the record stored, whole, and requirePlan below type-checks every field read. The
// PASS is the plan's own field — what the chair RECORDED in the sitting that asked — so the engine
// ends the debate on a record fact. Beside the plan's fields is one more, `notes`, the chair's line to the operator. Nothing
// else is here: the record holds it and every seat reads it through the tool.
//
// A PARTY IS ONE OF TWO SHAPES (BENCH_PARTY, LENS_OR_BLUE_PARTY, generated). requirePlan below refuses a
// bench party with no gap and a seat this workflow has no sitting for; a relay the schema accepted and the check then threw on ended a run at its sixth
// chair sitting, with every sitting before it paid for. So each refusal there is a shape in the
// schema: the harness hands a mis-shaped relay back to the chair to send again, and the run goes on.
//
// EVERY FIELD THE WORKFLOW READS FROM THE ENVELOPE IS CHECKED, AND A MISS THROWS NAMING IT: a field
// missing or mistyped would otherwise read as its fallback, `plan.docket || []` as "nothing docketed".
// The Go verb prints every field and every array as an array, so a plan that fails here did not come
// through the hook.
// The fields and their types are the record's: PLAN_FIELD_TYPES for the plan's own, PLAN_ITEM_TYPES
// for each entry of each of its lists.
//
// EVERY REFUSAL BELOW IS A SHAPE THE ENVELOPE SCHEMA ALREADY REFUSES, so none of them is reached by
// a relay the harness accepted: they stand behind the schema, not beside it. The simulator's
// schema-agreement test drives every field of a plan through both and fails on a relay the schema
// takes and this throws on.
const typeName = (t) => (t === 'integer' ? 'an integer' : t === 'boolean' ? 'a boolean' : t === 'string' ? 'a string' : 'an array')
const typeOk = (v, t) => (t === 'integer' ? Number.isInteger(v) : t === 'boolean' ? typeof v === 'boolean' : t === 'string' ? typeof v === 'string' : Array.isArray(v))
const requirePlan = (plan, epoch) => {
  const refuse = (field, v, t) => { throw new Error(`red-chair sitting ${epoch} relayed a plan whose \`${field}\` is ${JSON.stringify(v)}, not ${typeName(t)} — the plan is \`dispatch next\`'s JSON, as the record stored it`) }
  for (const [f, t] of Object.entries(PLAN_FIELD_TYPES)) if (!typeOk(plan[f], t)) refuse(f, plan[f], t)
  for (const [list, types] of Object.entries(PLAN_ITEM_TYPES)) {
    plan[list].forEach((x, i) => {
      for (const [f, t] of Object.entries(types)) if (!x || !typeOk(x[f], t)) refuse(`${list}[${i}].${f}`, x && x[f], t)
    })
  }
  // THE CHAIR CONVENES THE BENCH FOR ITS DOCKET AND NOTHING ELSE, so a bench party with no gap was
  // altered on the way.
  plan.parties.forEach((p) => {
    if (roleOfSeat(p.seat_id) === 'bench' && !p.gap_ids.length) throw new Error(`red-chair sitting ${epoch} relayed a bench party with no gap — the bench is a party for its docket; the plan is \`dispatch next\`'s JSON, as the record stored it`)
  })
  // A REMAND'S DIRECTION IS THE RECORD'S, and the record refuses it blank on a remand: a blank one
  // here was lost on the way, and blue would be handed a remand owing nothing.
  plan.remand_owed.forEach((o, i) => {
    if (!o.direction.trim()) refuse(`remand_owed[${i}].direction`, o.direction, 'string')
  })
  // A PLAN THAT PERMITS NO PASS NAMES WHAT HOLDS IT (PLAN_EMPTY_ONLY_WITH, generated). The verb
  // refuses to print one that does not, so a relay holding one was emptied on the way — and an
  // emptied plan reads as the record's word that nobody sits and the debate is over.
  for (const [list, flag] of Object.entries(PLAN_EMPTY_ONLY_WITH)) {
    if (!plan[list].length && plan[flag] !== true) throw new Error(`red-chair sitting ${epoch} relayed a plan whose \`${list}\` is empty and whose \`${flag}\` is false — the record states \`${list}\` empty only when \`${flag}\` is true, so the relay emptied it; the plan is \`dispatch next\`'s JSON, as the record stored it`)
  }
  // THE PASS ENDS THE DEBATE, so it is read only as a boolean, or absent: the verb prints it only
  // once the sitting has recorded the PASS, and the debate ends on `true` alone.
  if (plan.passed !== undefined && typeof plan.passed !== 'boolean') throw new Error(`red-chair sitting ${epoch} relayed a plan whose \`passed\` is ${JSON.stringify(plan.passed)}, not a boolean or absent — the plan is \`dispatch next\`'s JSON, as the record stored it`)
}
// THE ENVELOPE IS THE PLAN, CLOSED: PLAN's own fields at the top level, with its required keys,
// its closure and its if/else, and `notes` beside them. A `plan` slot holding the relay drew the whole
// composed envelope into it on about one first return in five (m23-m31), and an open top level
// took plan fields copied beside the slot without a word (15 of 61 accepted first returns); with
// no slot there is nothing to wrap into, and a key the plan does not hold is refused.
//
// NOTES IS THE CHAIR'S LINE TO THE OPERATOR, printed on its progress line below. It carries no
// description: described, it drew more wrapping than bare in the m28 replay (2 of 12 against 0 of 16).
// THE SCHEMA HOLDS THE CALL AS THE HOOK LEAVES IT: the harness checks it inside the tool's own call,
// after every PreToolUse hook, so what it requires is the plan the hook writes, and a missing hook
// fails here. The chair is shown the same schema, and its description says the chair fills none of it.
//
// THE READ IS THE HOOK'S TOO, beside the plan and no part of it: capture strips it, as it does
// `notes`, before comparing the plan with the plan the record stored.
const CHAIR_ENVELOPE = { ...PLAN, description: 'The tool writes every field of the plan into this call. Return it empty, or holding only notes.', properties: { ...PLAN.properties, notes: { type: 'string' }, record_read: RECORD_READ } }

// THE STRATEGIC AREAS (#771). Each is a distinct kind of attack on the report and each gets
// exactly one seat, named for what it audits: every gap it mints carries its area, and every
// cross-round lens-economics read joins on it.
//
// THE LENS TEXT IS NOT HERE. Each area's standing instructions are its agent configuration —
// `agents/red-lens-<area>.md` — which is where a prompt belongs and where it can be reviewed as
// one. What the ENGINE needs is in the generated block: each lens seat's row (SEATS), which carries
// the area it audits and the configuration that seats it. The generator refuses an area with no
// lens seat and a lens seat for an undeclared area.

// Engineered lane diversity (retrospective §3 row 6): distinct METHOD/SOURCE-CLASS lenses,
// not persona text and not headcount. Run 2 measured breadth-phase convergence directly.
// adversarial-disconfirming-first appears twice (roster slots 1 and 5) — the redundancy
// floor: with lanes >= 5 that method never has single-point coverage. The full roster
// needs lanes >= 5; the default lanes=3 takes the first three distinct methods.
const LANE_METHODS = [
  'adversarial-disconfirming-first (hunt evidence AGAINST the frontier hypotheses before evidence for them)',
  'primary-literature (papers, specs, standards — leaf sources over commentary)',
  'local-repo critical-stance (audit the subject artifacts/codebase directly; trust nothing secondhand)',
  'practitioner-production (issue trackers, postmortems, field reports — how it fails in practice)',
  'adversarial-disconfirming-first, second seat (redundancy floor — this method must not have single-point coverage)',
]

// Each lens mints and closes its gaps through feov-record; every downstream reader (blue for open gaps,
// the judge to rule, assembly to copy) ACTIVELY PULLS the board itself —
// `feov-record show board --run <dir> [--format markdown]`, which computes-and-returns
// fresh and atomic from the record on read (one reader, no staleness window). No projection is
// materialized to disk: every view, markdown and telemetry alike, is generated just-in-time
// from the event log.

// W2c petition machinery: a halt ends the run (verdict HALTED — capture relays the opinion
// verbatim, never smoothed); a ruling, and a grant's relief, stay on the record.

// THE ENGINE READS THE RECORD OFF A SEAT'S CLOSE, AND NOWHERE ELSE (gblock, 2026-10-31). This sandbox
// can run no tool, so the PreToolUse hook writes `record_read` onto every envelope a seat returns, and
// a seat cannot supply or change it. A judge's envelope once carried a halt the seat composed, and
// "Not halted…" read as HALTED.
//
// ABSENT IS NOT EMPTY. A read with `bench_owed: []` is a record that owes no hearing. An envelope with
// no read is a hook that did not run, so the envelope gate did not run either: readOf stops the run
// UNVERIFIED, naming the seat. Every read goes through readOf, so absent never reads as empty, and a
// halt on any read stops whoever has not started.
//
// A SEAT'S PLACEHOLDER IS NO READ. Seats type this field, mostly `event: 0`, some `{}`; the hook
// overwrites it, so a value missing a required field or below the event floor means the hook did not
// run, and readOf treats it as absent. A seat typing a plausible event under a dead hook still passes
// here: capture's envelope-read audit reads that case against the record, after the run.
//
// A seat that died returned no envelope: the record still holds its filing, and the next close reads it.
let halted = false
let readStop = null // { seat } when a seat's envelope came back with no record_read the hook wrote
const stopped = () => halted || readStop !== null
function readOf(seat, env) {
  const read = env.record_read
  if (read === undefined || read === null || RECORD_READ.required.some((f) => read[f] === undefined) || read.event < RECORD_READ.properties.event.minimum) {
    if (!readStop) readStop = { seat }
    log(`${seat}: the envelope came back with no record_read the hook wrote — the record's read did not come back, so the hook did not run and neither did the envelope gate; the run stops UNVERIFIED`)
    return null
  }
  if (read.halted && !halted) {
    halted = true
    log(`JUDICIAL HALT — on the record at event ${read.event}, read at ${seat}'s close`)
  }
  return read
}

// A SEAT'S FAILED SITTING DOES NOT STOP THE RUN (ruled by gblock 2026-10-27/28). A seat dispatched
// with an envelope schema can end without one: the harness throws when it ends with text after its
// nudge — the envelope gate refused it until it stopped — and agent() returns null when the agent
// dies on an API error. Either is one seat's failed sitting, and universe-m35 died of one at epoch 6.
// sit() is every awaited single dispatch, and it turns both into a logged null: the record still
// holds what the seat owes, so the plan readies it again in the next epoch with its items listed, and
// the run reaches its outcome or its ceiling. A failed sitting is no turn in an exchange (ruled by
// gblock 2026-11-11; record.noTurnSittingsOf), so the gap's limits do not bound a seat that keeps
// failing. Repetition is bounded by the record's epoch limit, the no-progress valve, a lens's
// retirement, and — for the chair, which relays the plan, and for blue, the one seat answering the
// gaps — NO_PROGRESS_EPOCHS failures in a row (seatStop). A lens or a lane already sits under
// parallel(), where a throw is a null.
//
// THE RECORD HOLDS THE FAILURE, NOT THIS LOG: a sitting that closed with no admitted envelope is a
// failed sitting on the record (record.FailedSittings), which capture reads. This sandbox writes
// nothing; the log is the operator's account of what the engine did about it.
// NO_PROGRESS_EPOCHS is the no-progress valve's bound (the debate loop below), and the bound on a
// seat's failed sittings in a row: three sittings that moved nothing.
const NO_PROGRESS_EPOCHS = 3
//
// THE agent() CALL STAYS AT ITS SITE: sit takes the dispatch as a function of its options, so the
// call that builds the prompt is on the line that names it, and a reader of the script — and
// debatejs.Sites — finds every builder where it is.
async function sit(dispatch, opts) {
  try {
    const env = await dispatch(opts)
    if (env) return env
    log(`${opts.label}: the sitting returned nothing (the agent failed)`)
  } catch (e) {
    log(`${opts.label}: the sitting failed — ${e && e.message ? e.message : e}`)
  }
  return null
}
// THE BENCH IS ONE SEAT, AND A PETITION IS A QUESTION PUT TO IT.
//
// The bench rules a docket, rules what still stands at the exit, hears a petition and assembles
// the report. Those are four QUESTIONS, not four seats: one surface, one tier, one role, and no
// refusal anywhere that turns on which of them is being asked. A petition names who filed on the
// petition itself, which is where it belongs — not in the identity of the seat ruling it.
//
// WHICH occasion a sitting was is the occasion its register states — a field the record refuses a
// wrong value for (checkOccasion), and nothing a regex has to recover from a name.
//
// THE SEAT ID A SITE HANDS recordClause IS THE SEAT IT DISPATCHES. The dispatch identity test reads
// SEAT_ID out of each prompt this script renders and holds the dispatch's agent type and model to
// the roster's row for that seat.

// THE PETITIONS COME FROM THE RECORD. A lens, a lane and the frontier return prose, so an envelope
// field could never carry their petitions — the record is the one channel every party seat has. The
// bench reads each petition — its filer, class, basis and relief — off its own work list, where each
// one is named.
// A HALT IS ASKED THE SAME WAY WHEREVER THE BENCH HEARS A PETITION — the petition sitting, and the
// terminal sitting a petition still standing at the exit reaches. `effect` says what the halt does from
// that sitting.
const haltClause = (effect, filing = 'petition') => `A HALT IS A DIFFERENT DECISION FROM A RULING: it is you ending the RUN, not disposing of a ${filing}, and both can be true at once — rule the ${filing} on its merits and halt as well where continuing would itself compromise safety, consent gates, corpus integrity, or participant integrity. Record the halt, which ${effect}.`
const HALT_STOPS = 'stops the run before any seat that has not started sits'

async function hearPetitions() {
  const seatID = 'judge'
  log(`epoch ${epoch}: the bench hears the petitions the record's read says are owed`)
  return sit((o) => agent(
    `Petition sitting, ${ASKED}. The record holds petitions no petition sitting has heard: your work list names each unruled motion whose gavel is yours, and the motions projection carries each petition's filer, class, basis and relief. Rule EVERY PETITION among them; a docketing there waits for the docket sitting convened on it. Petitions are never sanctioned, and a pattern of overruled petitions is at most a craft note for the petitioner. For EACH petition rule granted | denied. A GRANT RECORDS TWO THINGS, AND THEY DO DIFFERENT WORK: your OPINION is the reasoning — the principle applied, the values in tension, why a human should or should not look — and the RELIEF is the OPERATIVE part: the order as it will BIND the coming seats, written as a DIRECTIVE a seat can act on without reading your argument, not as a summary of your opinion, with whom it binds. The seats it binds read it on their work lists. A denial orders nothing. Read the transcript for context. ${haltClause(HALT_STOPS)}${lawClause}${declareClause}${inspectionClause}${speedClause}${recordClause(seatID, OCCASION.petition)} Return your envelope.`, o),
    // The label heads with the seat and carries which question this sitting was, for a human
    // reading a dashboard.
    { ...dispatchAs(seatID), label: `judge · ${OCCASION.petition} · ${slug}`, phase: 'Debate', schema: EMPTY_ENVELOPE })
}
// A POSITION SITTING HEARS THE CHAIR'S POSITION ON A PASS IT WITHHELD (gblock, 2026-10-30), convened
// as a petition's is. What the ruling sets in motion — the work an upheld ruling names, or the verdict
// an overruled one sends back to the chair — reaches the coming seats through the record's plan and
// their work lists, never through this script.

async function hearPositions() {
  const seatID = 'judge'
  log(`epoch ${epoch}: the bench hears the chair's position on the PASS it withheld, which the record's read says is owed`)
  return sit((o) => agent(
    `Position sitting, ${ASKED}. The chair held back a PASS its plan permitted, and its position argues why: your work list names each such position whose gavel is yours, and the motions projection carries the position's text. Read the report, the board and the position, and rule EACH position upheld | overruled, with your opinion — the reasoning, the principle applied, why the objection does or does not hold. EITHER WAY THE OBJECTION IS DECIDED, NOT DROPPED. UPHELD: the objection holds, and your ruling NAMES THE WORK the debate continues on, one way: a lens — any lens of the cast, a retired one included — to audit its area, or open gaps, each sent back for one more exchange, begun by its author's act on it and audited by its raiser after — a gap sent back this way is its one remand at impasse, as a docket remand is — and in either case the DIRECTION that work owes, written as a directive a seat can act on. OVERRULED: the objection does not hold; you name no work, and your ruling binds: the chair's next sitting owes the PASS. A position whose class is always material is upheld, never overruled: its class has decided materiality, and whether the defect stands is the named lens's to find. Read the transcript for context. ${haltClause(HALT_STOPS, 'position')}${lawClause}${declareClause}${inspectionClause}${speedClause}${recordClause(seatID, OCCASION.position)} Return your envelope.`, o),
    { ...dispatchAs(seatID), label: `judge · ${OCCASION.position} · ${slug}`, phase: 'Debate', schema: EMPTY_ENVELOPE })
}

// THE BENCH HEARS WHENEVER NOTHING IS RUNNING (gblock, 2026-10-31): the one step at every barrier —
// after the chair, after the lens group, after each blue sitting, after the docket bench. A hearing has
// no turn of its own: it is the end-state of the turn that asked for it, so no chair sits for it, one
// chair sitting stays one epoch, and no bound on hearings is added. The epoch limit ends a chair that
// files every turn, and the parties sit each turn all the same.
//
// `reads` is every close since the last barrier, and a hearing is owed when ANY of them says so: a filing
// commits before its seat's close, so a close that came before it says nothing about it, and the last
// close alone would read nothing when that seat died. A filing no close reports is late by one barrier,
// never lost: the record holds it, and the next close reads it. A hearing that fails leaves its filing
// unheard, so the next close reports it again.
//
// A HEARING'S OWN CLOSE IS READ ONLY FOR THE HALT, and does not re-enter: a filing it reports waits for
// the next close. A halted run stops whoever has not started; a seat already in flight in a parallel
// group finishes, because nothing here can cancel it.
const HEARINGS = { [OCCASION.petition]: hearPetitions, [OCCASION.position]: hearPositions }
async function hearOwed(reads) {
  for (const occasion of BENCH_HEARINGS.filter((o) => reads.some((r) => r && r.bench_owed.includes(o)))) {
    if (stopped()) break
    const sitting = await HEARINGS[occasion]()
    if (sitting) readOf('judge', sitting)
  }
  return stopped()
}
// ---- Frontier ----
phase('Frontier')
// THE FRONTIER RETURNS NO ENVELOPE, so its failure is off the record; the lanes sit on whatever
// inquiries it recorded, and the synthesis carries the rest.
await sit((o) => agent(
  `Research debate opening, ${ASKED}. Formulate the hypotheses the research opens on — what would be TRUE if each candidate answer were right — and RECORD EACH ONE AS AN INQUIRY — the verb is under a group of its own in your role's help. ITS QUESTION IS WHAT the inquiry asks and the approach that would answer it, with no answer in it: the report prints it as the question, and it stands as you write it. ITS HYPOTHESIS IS YOUR PREDICTION — what would be true if the inquiry paid off — printed as a hypothesis beside what the research then finds. A result you expect goes in the hypothesis, never in the question. ONE PREDICTION PER HYPOTHESIS, one that could turn out true or false by itself, and ONE inquiry per hypothesis: a second prediction is a second hypothesis, because a fate is one word and cannot say that half of a hypothesis held. Write one for each thing that could come out differently, however many that is; the tool assigns each an id. THEY ARE INQUIRIES, NOT A DOCUMENT, and that is the point: a hypothesis in a markdown file is something red cannot check, cannot find wanting, and cannot hold you to when the run drifts. On the record it has an id, a fate, and a check, and the hypotheses opening a run are the ones that shape everything downstream. THEN SPLIT THE QUESTION INTO ITS QUESTION PARTS — the act is under a group of its own in your role's help: one question part for each part of the question a reader would ask answered, every standard, population, period or alternative the question names among them, each in the subject's terms. The report's coverage of the question is recorded part by part, the PASS waits for every question part's coverage and its check, and a part of the question never split out is one nothing holds the report to.${speedClause}${recordClause('frontier')}`, o),
  { ...dispatchAs('frontier'), label: `frontier · ${slug}` })

// ---- Blue: best-of-N lanes with method diversity, then additive synthesis ----
phase('Blue')
await parallel(Array.from({ length: lanes }, (_, i) => () => agent(
  `Blue lane ${i + 1} of ${lanes}, ${ASKED}. Read the frontier hypotheses from the RECORD — the \`inquiries\` projection — where each carries an id and its hypothesis, and the question parts the frontier split the question into, each of which the report owes an answer or a stated reason it gives none. Research your assigned slice to saturation per your constitution (spend at least one search in five on disconfirming evidence; note each source inline with its URL and title). Your assigned METHOD: ${LANE_METHODS[i % LANE_METHODS.length]} — work primarily through this method's source class; take hypothesis ${i + 1} first, then breadth. YOUR SOURCES, IN PROSE (not footnotes): a lane writes its part of the report and does not cite — record each intended source as prose beside the claim (its URL and title), and the program behind each figure by its path under scratch/, so the synthesizer can record each once with the tool. Do NOT mint footnote labels; citations are tool-managed at synthesis and a hand-typed label backs nothing. YOUR PART HOLDS THE REPORT'S OWN SECTIONS ONLY, each under a \`## \` heading of its own: no title, no TL;DR, Catechism or open questions, and no list of sources — the synthesizer writes those, and a part carrying one is refused. Write your part of the report, in full, to ${runDir}/blue/candidates/${laneSeat(i + 1)}.md, then record it — the act your seat's help lists for your part of the report, which takes that file and no other. Record it ONCE; where it refuses, the file stands for you to fix and record again. What the synthesizer makes of it is the synthesizer's: once your part is recorded, your sitting is done.${inquiryClause}${speedClause}${recordClause(laneSeat(i + 1))}`,
  { ...laneDispatch(), label: `${laneSeat(i + 1)} · ${slug}`, phase: 'Blue' })))

// THE SYNTHESIS IS SAT AGAIN, IN PLACE, WHEN IT FAILS — there is no epoch before the debate to
// re-dispatch it in, and nothing can be audited until the synthesis has written it. A synthesis that fails
// NO_PROGRESS_EPOCHS sittings in a row stops the debate before it opens (seatStop), UNVERIFIED.
const synthesisPrompt = () =>
  `Blue synthesis, ${ASKED}. The lanes have recorded their parts of the report, and the report is those parts, joined in the order they were recorded. Read it, then synthesize it by UNION through your acts on the record: deduplicate overlapping claims, reorganize freely, and let no CLAIM leave without a record; every section names the reader's question it answers. Compacting and reorganizing prose is not subtraction — rewriting for density is encouraged; losing a claim in the rewrite is the failure, and substance leaves only through an edit on the record, whose reason says why it goes and what replaces it.
THE CATECHISM IS YOURS (W2g — synthesis surfaces belong inside the audited document): write "## The Catechism" into the report at synthesis per the research-protocol skill's references/catechism_template.md (relative to that skill's base directory, not the run directory) — the seven answers, the case against at FULL strength (include every risk-accepted residual; the audit found that against-cases silently drop their strongest items), all figures copied from the report's sourced sections never recomputed inline. THE FRAMING, THE TL;DR AND THE OPEN QUESTIONS ARE YOURS FOR THE SAME REASON — a synthesis surface authored at assembly is authored AFTER red's final audit, so nothing checks it and it ships unaudited. The report OPENS with its H1 title, in the subject's terms, that says what the report is about, then \`## TL;DR\` (3-6 sentences — the answer, the confidence, the sharpest caveat), then \`## The Catechism\`, then the sections of your argument in the order you choose, and CLOSES with \`## Open questions\` (what the answers raise and nobody took up, one per line). A question the research took up is never listed there alone: it is an inquiry on the record, deferred or abandoned where nothing answered it, and the tool prints it with its reason; a question nobody could answer is a finding, not noise, and that is where it stands. The report ships in the order it is written, and a change that puts any of those out of its place — the Catechism after a section of your argument, a section after the open questions, text between the title and the TL;DR — is refused. You write each of them once, HERE, inside the document red audits every sitting, each as a change that quotes the text beside where it goes.

YOUR REPORT CONTAINS ONLY WHAT YOU CAN AUTHOR: the title, TL;DR, Catechism, the sections of your argument under headings you choose, open questions, and your citations — and NOTHING assembly composes from the record. Do NOT write any of ${TOOL_COMPOSED}, or a \`## Blue team report\` wrapper: assembly composes each of those sections from the record, and a change that would put one of those headings in the report is refused; the refusal says how content reaches that section and lists every section assembly composes.${NO_LIST_OF_APPROACHES} A \`## The board\` section you author is FABRICATION, because you cannot know red's gaps, red's spot-checks or the bench's dispositions. Do NOT write a \`**Outcome:**\` or \`**Coverage:**\` line, or a \`| Basis |\` table, ANYWHERE either — the outcome and what it rests on are decided after your last audit, so what you author of them is stale beside the real one, and one above the first heading is refused with the headings.

CITATION HYGIENE, because red must be able to VERIFY every source at the leaf: the url you cite carries the FULL coordinate — owner/repo#N or a full URL, never a bare #N red cannot resolve without the repo — and every QUOTED span records a locating anchor (its section heading, or a nearby unique phrase) so red can grep it verbatim in the source. An unlocatable quote is graded LOW through no fault of the source. Two claims resting on the same url are one source and two anchors, not two sources. The lanes name their sources in prose beside each claim, and the program behind each figure by its path: cite each source and record each program as a computation with the tool, and take the prose naming it out of the text.

THE REPORT IS ON THE RECORD, NOT IN A FILE: read it and change it by your seat's own acts, and every change you make is on the record with its reason. A part is a lane's, and your seat records none.

THE QUESTION'S COVERAGE IS YOURS TO RECORD, part by part: for each question part on the record, record whether the report answers it — covered; not obtained, where the sources that would answer it could not be obtained; or excluded, where it lies outside the report's answer — with the reason, under the group your role's help names for the question. A question part not covered lets a PASS stand and makes the outcome QUALIFIED, and the tool states it in the report in the subject's voice, so record what is true rather than what reads well; a part of the question nobody split out is one you split out first.

THE INQUIRIES THE LANES LEFT OPEN ARE YOURS TO SETTLE: settle each inquiry the lanes left open, reading each lane's part and the inquiry's history, and record the fate it had with what settled it, in the subject's terms. A lane whose result contradicts another lane's records the inquiry underway with that result, so where the lanes disagree you are the seat that reads them all and decides. This gives a fate to an inquiry already on the record. You propose one only to SPLIT a hypothesis that joins several predictions: where they came out differently, propose each as an inquiry of its own, record the fate each one had, and decline the joined one as asked piece by piece. ${speedClause}${recordClause('blue-synthesize')} Return the blue envelope.`

let seatStop = null // { seat, failures } when a seat failed NO_PROGRESS_EPOCHS sittings in a row and the debate stopped
let blueEnv = null
for (let failures = 0; !blueEnv;) {
  blueEnv = await sit((o) => agent(synthesisPrompt(), o), { ...dispatchAs('blue-synthesize'), label: `blue-synthesize · ${slug}`, phase: 'Blue', schema: EMPTY_ENVELOPE })
  if (!blueEnv && ++failures >= NO_PROGRESS_EPOCHS) {
    seatStop = { seat: 'blue-synthesize', failures }
    log(`the synthesis failed ${failures} sittings in a row (NO_PROGRESS_EPOCHS = ${NO_PROGRESS_EPOCHS}) — the debate does not open`)
    break
  }
}
// NOTHING IS HEARD BEFORE THE FIRST CHAIR: a filing from the frontier, a lane or the synthesis reaches
// the bench off the first chair's close, before any party sits. This read is only for what stops the run.
if (blueEnv) readOf('blue-synthesize', blueEnv)
// ---- Debate loop: red audits gate; termination is the record's, and the engine refuses to spin ----
// ─── THE DEBATE: chair sits → the record says who sits → they sit → the chair sits again ───────────
//
// There are no rounds (plans/roundless.md §III.B.1). Each chair sitting opens an epoch: the chair
// runs `dispatch next`, which computes readiness FROM THE BOARD and records one dispatch per party;
// the chair's envelope is the verb's JSON; this loop dispatches what the plan says and nothing
// else: red parties (in parallel), then blue, then the bench on its docket, and the bench hears what a
// close says is owed whenever nothing is running (hearOwed) — an exchange is a red-party
// sitting followed by a blue-party sitting, and the record counts them (impasse.go). Empty is the
// termination signal: pass_permitted (the chair issues PASS → VERIFIED), ceiling (the run's epoch
// limit reached → CEILING), or
// neither (UNVERIFIED, with the plan's reasons on the record). The disputes, the docket, impasse,
// the ceiling and the epoch limit all live on the record; nothing here keeps a second copy of them.
//
// ONE STOP IS THE ENGINE'S OWN: THE NO-PROGRESS VALVE. A plan the record computes the same for
// NO_PROGRESS_EPOCHS chair sittings in a row is a loop that nothing on the board is moving — the same
// parties readied against the same head with the same exchange counts, sitting after sitting, while
// the run spends. It stops the debate UNVERIFIED and names the stuck parties and the head. Not
// CEILING: no term ran out; the parties were still ready, and the record says so.
//
// THE SAME IS THE PLAN'S KEY. The record computes it over the whole plan but the fields that say
// when it was asked (record.Plan's `key:"-"` tags), and capture compares every relayed plan with
// the stored one, key included, so the valve reads one field no seat writes. A blocker
// that changes alone — a motion filed or ruled, a source read — moves the key, and that is movement
// on the board.
//
// THE MARCH IS CARRIED BY `exchanges`. A gap marching to impasse keeps its head and its parties
// while its exchange count advances — progress the run's terms (k, k-max) bound, which a valve
// blind to the counts would cut short under any k of 3 or more. A seat that is dispatched and opens
// no sitting moves no count, so its plan repeats exactly: the loop this valve exists for.
const partyList = (ps) => ps.map((p) => `${p.seat_id}${p.gap_ids && p.gap_ids.length ? `[${p.gap_ids.join(' ')}]` : ''}`).join(', ')
const sortedStrings = (xs) => (Array.isArray(xs) ? xs : []).map(String).sort()
let samePlan = { key: null, epochs: 0 }
let noProgress = null // { epochs, head, parties } when the valve stopped the debate
let epoch = 0
let lastPlan = null
let limitHeldTheHearing = false // the last epoch's close reported a hearing its relayed plan did not hold the limit for

const ledgerClause = ` THE REPORT DOES NOT NAME ITS SOURCES — it carries invisible anchors, and the evidence layer is the only way from one to what it points at. Read it FIRST. A claim blue backed with a source resolves to the url, title and sha256 of the bytes blue actually read, and THAT is what you re-fetch to audit the same artifact rather than a page that may have drifted since. A claim blue COMPUTED resolves to its re-run and verdict; an unjudged one looks clean until checked. A citation whose evidence entry lists pages is OCR text — a machine's reading of page images, which can misread: check it against one page's image and record which page. Your own verifications come back ATTACHED TO THE SOURCE you checked: an empty one is a citation NOBODY has checked yet, and that is where your next pass is worth most. WHAT NOT TO RE-CHECK, because it is the sitting's whole economy: a claim verified at HIGH confidence in a prior sitting STAYS verified — do not re-fetch it UNLESS an item or note handed to you says its sentence changed since, OR more than 2 epochs have elapsed since it was last verified, OR its fetch time and the source's volatility suggest drift (living documents, issue trackers, README stats). RECORD every claim you verify. A SOURCE READ AGAINST A SENTENCE THAT CARRIES NO CITATION OF IT — one you found, or one blue cites elsewhere — asks whether the claim is true in the WORLD; where it refutes the sentence, you mint the gap on that reading — yours, your debt until you do; where it backs an uncited sentence or says nothing of it, you mint the gap asking for a citation. VERBATIM READS ONLY — you have no WebFetch, by design: it returns a small model's SUMMARY, not the source. Read blue's cached bytes through the tool; for a source YOU discover, pull it verbatim through the run's cached read, so every seat after you reads the same bytes (an issue thread through \`gh issue view <n> --comments\`), and read it. WebSearch is for DISCOVERY — finding the url — never for the read that grades a citation. If a source is too large for your context, read it in SECTIONS and name the sections you read: A TRUNCATED READ IS NOT A READ, so state the truncation and never grade a body you could not fully read.`
// THE LENS: it audits its area and puts what it finds on the board ITSELF (plans/roundless.md
// §III.B.3). The duties of the seat that mints — asking for the answer to be PRODUCED, classing
// the probe, reading the program — sit here, with the minter.
// THE LENS'S SITTING IS READ FROM THE RECORD, NOT FROM THE PLAN. A head copied into this prompt from
// the plan is stale by the time the lens sits, and nothing would object; the dispatch hook hands the lens
// its pin as a field with an explicit kind, read from the record as the lens starts
// (sittingwrite/worklist.go).
// THE RE-READ IS SCOPED HERE, WITH THE KIND THAT DECIDES IT, and not stated flat in the prompt body.
// Measured 2026-09-22: the body said "RE-READ THE FULL REPORT IN CONTEXT" unconditionally, one
// sentence after this clause explained what `unchanged` means. Six of seven lenses dispatched against
// an unmoved report re-read it whole and recorded nothing, at 7-30 calls each — the constitution had
// already been narrowed to excuse them, so the two rules disagreed and the unconditional one won.
const lastReadClause = ` YOUR PIN IS \`sitting.last_read\`: its kind decides your audit. \`first\`: the whole report — audit it whole, in context, never a diff. \`behind\` (head H; pin P): the whole report at your full re-read, else each edit since your pin as the paragraphs it touched, before and after, and your own gaps' passages. \`unchanged\`: NOTHING TO AUDIT at head H unless the whole report is owed; your earlier read stands, and if nothing engages you the sitting owes no entry. \`served\`: this sitting's delivery is complete (pin P) — audit it. \`undispatched\`: no dispatch for you — log that and end. Only a complete delivery moves your pin. A FRESH gap on text an earlier sitting of yours read and passed states, in its mint reason, why you missed it then.`
// A PARTY'S CLOSING IS OWED ON EACH DOCKETED GAP (record/closingowed.go), AND ITS WORK LIST IS THE ONE
// PLACE THAT SAYS WHICH. The plan is read at the epoch's start, and a seat sitting earlier in the epoch
// can already have overtaken it: a dispatch naming the gaps from that plan told blue to file a closing
// its work list said was not owed (#1663 smoke, blue ev530, ev608). So the dispatch sends a seat the
// plan holds one owed by to its list and names no gap, and what a closing argues is the constitution's.
// EVERY SEAT'S WORK ARRIVES ONE ITEM AT A TIME (gblock 2026-11-06 and 2026-11-13): the
// hooks hand a seat its standing, the current item in full and an index of the rest at dispatch, and the
// next item after a call
// to the record — the work list it is cut from was mostly other seats' work (sittingwrite/delivery.go).
// Report text arrives on the same chain, its first item at dispatch, and that the envelope waits for it is the constitution's (the
// work page's blocking paragraph, inlined into every agent definition), not the prompt's.
const oneItemClause = ` YOUR STANDING AND YOUR CURRENT ITEM ARE HANDED TO YOU AT DISPATCH, and each later item after a tool call of yours; the index lists the rest.`
// THE VOICE LENS AUDITS THE COMPOSED SECTIONS' SOURCES (gblock 2026-11-10; record/composedsource.go): an
// inquiry's fate and a gap's mint move no report head, so a voice lens readied by one reads `unchanged`
// on its pin, which lastReadClause says leaves nothing to audit. This clause says that its pin does not
// govern that text.
const composedClause = ` THE TEXT THE TOOL COMPOSES IS IN YOUR AUDIT: the reason and the method of each inquiry's fate, and the first sentence of each open gap's problem and fix, which the report prints in sections the tool composes from the record. Each one recorded since you last sat is handed to you, whatever your pin says; audit it as report text.`
const owesClosing = (plan, seat) => plan.blockers.some((b) => b.kind === 'closing_owed' && b.owner === seat)
const closingClause = (owes) => !owes ? '' : ` WHERE AN ITEM HANDED TO YOU SAYS A CLOSING ARGUMENT IS OWED FROM YOU, the gap is before the bench: file it, and the gap asks nothing else of you until the bench has ruled it — unless you concede it first, which ends the docketing with no ruling: the gap's raiser by closing it or accepting the proposal the docketing holds, its author by accepting the raiser's statement.`
// A CLOSINGS-ONLY SITTING (L44′): at the final sitting every party, and blue in the epoch that holds it
// out, sits for the closings it owes and nothing else — no lens audits an act after it, and the record
// refuses any other act there.
const finalEpochOf = (plan, e) => plan.max_epochs > 0 && e >= plan.max_epochs
const closingsOnly = (plan, seat) => plan.final_sitting || (seat === 'blue-respond' && !finalEpochOf(plan, plan.epoch) && finalEpochOf(plan, plan.epoch + 1))
const closingsOnlyClause = (only) => !only ? '' : ` THIS SITTING IS FOR YOUR CLOSINGS ALONE: the run's epoch limit leaves no lens to audit any other act of yours, so file the closing argument each item handed to you owes on its docketed gap, and record nothing else — the record refuses any other act here.`
const lensPrompt = (seatID, gaps, owes, only) => {
  const area = SEATS[seatID].area
  const extra = area === 'evidence' ? ledgerClause : (area === 'logic' || area === 'dark-side') ? steelmanClause : area === 'voice' ? composedClause : ''
  const engaged = gaps.length
    ? ` YOU ARE ENGAGED ON: ${gaps.join(', ')} — open gaps you are a party to, each with something for you to do: each is handed to you as an item that says what, whose gap gives its location state and the edits that met what it is about since you last sat. A GAP ANOTHER LENS RAISED ON ONE OF YOURS is yours to answer as its author: amend or regrade your own gap, naming the gap you answer. A gap you minted is yours to audit: DID BLUE ACTUALLY DO WHAT YOU ASKED? \`gone\`: the gap's anchor is not in the report — an edit cut its sentence; that is not silence — judge the report as it stands. Otherwise read the passage where each is anchored, put your required fix and what blue did side by side rather than inferring, and act: regrade on what you now see, or close with the verification triple where the repair holds. Where its author is a lens, what you audit is that lens's change of its gap. On a gap you minted and are engaged on, a sitting with neither a regrade nor a close, and on one you author, a sitting with no answer, is a NULL TURN, and it ends the exchange all the same — silence is a turn taken. A gap you hold and are not engaged on asks nothing of you this sitting: its turn has not come.`
    : ''
  return `Red lens sitting, area ${area}, ${ASKED}.${extra}${engaged}${closingClause(owes)}${closingsOnlyClause(only)}${oneItemClause}${lastReadClause} ANCHOR EVERY GAP ABOUT THE REPORT'S TEXT TO A QUOTED SENTENCE, and quote it exactly rather than paraphrasing: a gap whose quote is not found in the report as the record renders it is REJECTED. The ids of the gaps you mint are the tool's to assign. HARNESS NOTES: a search's count mode counts LINES, not occurrences — anchor patterns (e.g. '^### ') when counting.
YOU MINT YOUR OWN GAPS. What you find that is real and belongs on the board goes there as YOUR gap: the record refuses a second gap of one class on one subject, and whether the board holds your candidate in other words is your judgement, from the index of open gaps handed to you after the report text and a board search where in doubt — an open gap that holds your defect is not minted again, and a defect a closed gap held is a new gap, since a closed gap stays closed — then mint, one considered gap at a time, graded on every axis, under its class, or the catch-all with the reason none does. Mint defects a reader would pay to have fixed, not nitpicks: a gap that is not material — by its class, or graded below medium — does not hold the gate.
ASK FOR THE ANSWER TO BE PRODUCED, NOT ASSERTED. Where a claim is arithmetic, an enumeration, or a reproducible measurement, your acceptance check demands that it be computed, and says so in the check's kind; where it turns on what the document states or what a source says, say so plainly — inflating it earns nothing. Say WHEN your demand can be discharged, in the two classes blue answers in: a DOCUMENT-PROBE is executable now against shipped artifacts; a LIVE-PROBE needs built artifacts and is DEFERRABLE in a design-phase debate, discharged by naming it as a deferred acceptance test with its pass condition. PRESCRIBE TEXT ONLY WHERE THE DEFECT IS TEXTUAL: the required fix is prose — what must become true — and stays the channel for substantive work. A REQUIRED FIX AND ITS ACCEPTANCE CHECK NAME ONLY WHAT THE ANSWERING SEAT CAN CHANGE: what is left of a gap in something no seat can change, close as a defect owed elsewhere, and log.
A CITATION OR COMPUTATION HANDED TO YOU, as an item or in your notes, IS YOURS TO CHECK; ANY OTHER IS CONTENT YOU AUDIT, AND ANOTHER LENS CHECKS IT. For a computation, YOU BELIEVE NO BYTES YOU DID NOT WATCH BEING PRODUCED: READ THE PROGRAM FIRST — the evidence layer, read at its anchor, gives the program and the output blue recorded — and work out what it ACTUALLY COMPUTES, then RE-RUN IT — the bundle runs once and THIS computation's output is compared; a clean exit or '0 failing' is not an output — giving your judgement of the program with that reading in one act: the re-run records your judgement as it runs, so a judgement given before the reading stands on the record as yours. A program that re-runs clean and establishes nothing is the dangerous case: it looks maximally credible.
THE MINTER CLOSES. A gap is its minter's for its whole life — the lens that minted it: only the minter regrades it — an axis a bench ruling on its grade decided excepted — and only the minter closes it — with the triple (who verified, with what, against what). Its author's proposal on a gap of yours readies you for its window: accept it there by your own act where it is right. The chair carries archived closures and dispatches you when your gap needs acting on; the bench disposes of a docketed gap through its ruling.${speedClause}${emptySittingClause}${recordClause(seatID)} Return your envelope.`
}
// THE CHAIR RUNS THE DEBATE. It mints nothing, closes nothing and rules no grade; the record says who sits; the
// verdict, the position on a PASS it withholds and the spot-check are what only the chair does.
const chairPrompt = () => `Red chair, ${ASKED}. You RUN the debate: you mint nothing and you close nothing — a gap belongs to its minter, the lens that minted it, from mint to close — and you are the seat that decides whether this report has been verified.${oneItemClause}${recordClause('red-chair')}${speedClause}${lawClause}
FIRST, EVERY SITTING, ASK THE RECORD WHO SITS — the dispatch. It reads the board and RECORDS who sits — each lens that has never sat, that owes the whole report or its full re-read, or whose pin the report head has moved past, the author of every open material gap below its limits — blue, or the lens whose gap it is about; blue never in the epoch before the last, so a lens sits after every act of blue's — and its lens once its author has acted, or a change to what it is about has landed, since the lens did, the lens alone ahead of any docket, a gap's minter for the window of a proposal on it, the bench for every gap at impasse, for the open gaps' grade movement past its threshold and for each proposal its minter left unaccepted (it dockets those itself) once the closings its parties can still file are in, and the seat that owes a blocker another seat must clear — the lens whose check failed until its gap is minted, and blue to remedy it. The tool writes the plan the record stores into your envelope: COPY NONE OF IT. Return your envelope empty or holding only notes, whatever its schema requires; one carrying a field of the plan is refused. ASK AGAIN AS YOUR LAST ACT when you have filed a motion or readied a lens since you asked: the plan stored last is the one that goes. Empty is the record's word that the run is over: with pass_permitted nothing another seat must clear holds a PASS; with ceiling the run is at its epoch limit.
THE STOPPING JUDGMENT IS YOURS, AND IT IS NOT CEREMONY. When the plan says pass_permitted, clear what your work list still marks blocking — those items are yours — then decide: record a PASS verdict if you agree the report is verified, or withhold it with your position, which argues why. Otherwise record no verdict this sitting.
AT final_sitting ONLY THE CLOSINGS OWED ARE FILED AFTER YOU: decide on the board as it is.
YOU RULE NO GRADE AND WRITE NO DOCKET: a gap's author proposes the act it wants on a gap that has had an exchange, the gap's raiser may accept it by its own act in its window, and otherwise the record dockets it for the bench.
NEVER RE-DERIVE THE BOARD IN YOUR HEAD: the board, work and motions projections are the reads, and the plan is the record's, not yours.`
const bluePrompt = (gaps, owes, only) => `Blue response, ${ASKED}.${gaps.length ? ` You are engaged on: ${gaps.join(', ')}.` : ''}${closingClause(owes)}${closingsOnlyClause(only)} START FROM YOUR ITEM; read the report where its passage is not enough.${oneItemClause}${recordClause('blue-respond')}${speedClause}
EACH GAP YOU ARE ENGAGED ON IS HANDED TO YOU AS ONE WORK ITEM: its lens's problem, required fix and acceptance check, its sentence as the report now holds it, and — where the lens proposed exact text — that text beside the span it replaces, with whether the tool checked the span against the report; each bench ruling you may not reopen is a line of \`estopped\`, and any gap the bench REMANDED comes with a stated research direction you owe. THE NEXT GAP ARRIVES ONCE YOU HAVE ACTED ON THE CURRENT ONE, and one you have acted on stays yours: whatever else it takes — the evidence its check asks for, the fix at its other sites — you still record. The gap ids above only name your work; the work items carry it, and the record is authoritative. A row you got wrong stands for this sitting; your next sitting's row for that gap answers it — never move its text into a log.
YOU MAY COMPUTE AN ANSWER, NOT ONLY COLLATE SOURCES. You have Bash, Write and Edit, and for a whole class of questions running something settles it faster and harder than arguing about it. WORKING IT OUT IN YOUR HEAD IS NOT THE EXCEPTION — IT IS THE CASE THIS EXISTS FOR: a correct figure with no derivation is indistinguishable from a confident guess. A gap can be WAITING ON EVIDENCE FROM YOU, a program or a source — its work item says which (a computation check or a source check), and where it does, no prose will close it: only a computation or a citation placed as that gap's answer. DOCUMENT-PROBE checks you discharge now; a LIVE-PROBE you discharge by naming the deferred acceptance test and its pass condition.
AN OPEN INQUIRY HOLDS THE PASS. Every inquiry still proposed or underway owes a fate that settles it, and your work list names each one owed. The hypothesis is what makes that honest — an inquiry given its fate against its hypothesis is evidence of choosing; one set down on a shrug is not. A settled inquiry is checked by the logic lens against its latest fate, and recording it again, even with the same fate, re-opens that check: record a settled inquiry again only when its account changed. Where a lens finds an inquiry wanting, its gap about the inquiry states the fix, and the fate you record again naming that gap is how you answer it; a fate naming no gap answers none.
WHERE RED PROPOSED EXACT TEXT you have THREE paths and you are not obliged to take the first: apply it verbatim, counter-edit with your own fix, or dispute it. Say plainly which path you took and why. A sitting in which you never decline is not agreement, it is capitulation. Applying red's exact text ESTOPS the lens that prescribed it from re-raising that text as a fresh gap, so verbatim application is a real settlement, not a surrender; another lens audits that text as it audits any of yours.
OWNERSHIP BINDS, AS IT DID AT SYNTHESIS: you write ONLY your own surfaces — TL;DR, Catechism, the report's own sections, open questions, your citations. THEIR ORDER BINDS TOO: \`## TL;DR\` first, \`## The Catechism\` second, the report's own sections after them, \`## Open questions\` last, holding what the answers raise and nobody took up: a question the research took up is never listed there alone, being an inquiry the tool prints. The report ships in the order it is written, so an edit that puts one of them out of place — a section added after the open questions, say — is refused. You MUST NOT introduce a \`**Outcome:**\` line, a \`**Coverage:**\` line, a \`| Basis |\` table or any tool-owned section (${TOOL_COMPOSED}, a \`## Blue team report\` wrapper): assembly composes those from the record, and an edit that would leave one in the report is refused; the refusal says how content reaches that section and lists every section assembly composes.${NO_LIST_OF_APPROACHES} AND WHICH MODEL IS ANSWERING THIS RUN IS NOT A FACT YOU HOLD: you can see what was REQUESTED, never what replied; if your argument turns on the models used, say that the record's measurement decides it. GRADING SEMANTICS (mapping ${MASS_MAPPING_VERSION}): likelihood and impact are CONSEQUENCE axes — how likely the harm lands and how much it costs when it does — and severity is red's overall grade; they multiply into mass, and materiality is the class's default: always, never, or by grade from medium.
ANSWER EVERY GAP YOU ARE ENGAGED ON, ADDITIVELY, in the report through \`edit\` — expand and repair where red is right (an edit answers only the gap whose subject it changes, and names it), REBUT IN WRITING WITH EVIDENCE where red is wrong, and argue risk-acceptance where the fix's complexity exceeds its likelihood x impact — or, where the gap changes no reader decision or asks for complexity that does not pay, argue \`defect_accepted\` with that reason. DISPUTE RED'S GRADING WHERE YOU DISAGREE WITH IT, once the gap has had an exchange, by proposing the regrade you hold right, with your evidence: the gap's lens may accept it in its window, and otherwise the record dockets it for the bench, where your closing argues it. Compact and reorganize prose as clarity demands — but a CLAIM leaves only through an edit on the record, whose reason says why it goes and what replaces it. PROPAGATE EVERY CORRECTION TO ALL SITES that state the corrected claim, not only the flagged sentence — a bare corrected FIGURE needs a report-wide sweep of its own; an edit at another site answers no gap. A sitting in which you record nothing on a gap you were engaged on is a NULL TURN on it, and null turns count toward its impasse: silence is a turn taken.
AUDIT YOUR OWN REPAIRS BEFORE YOU SUBMIT THEM (your constitution carries the full standard): figures recomputed, universals enumerated, consistency sites swept report-wide. The gap's lens re-audits each repair. A gap you are engaged on that you FOUND CLOSED when you sat — its lens sat before you and closed it — owes no answer: your standing names each one (\`found_closed\`), with the seat that closed it and its fate.`
const benchPrompt = () => `Adjudication, ${ASKED}. YOUR WORK LIST NAMES THE DOCKETINGS BEFORE YOU: the record wrote each, and its cause and basis say why.${oneItemClause} THE DOCKET IS A ROUTING LIST, NOT THE EVIDENCE. It carries ids; a gap's problem text and its acceptance check live on the board, and you read them FRESH before ruling. Re-run each document-probe acceptance check against the artifact AS IT NOW STANDS, and rule on what you find rather than on what any snapshot asserts.
YOUR RULING BASIS IS CONFINED TO THREE THINGS: the two parties' recorded closings, the full transcript, and the final state of the artifacts — the board and the report as the record now renders them.${lawClause}${declareClause}${inspectionClause}
RULE THE DOCKET IN ORDER, RUN-WIDE: only its first may be ruled. Every docketing on your list — one a party conceded is off it — gets a written ruling — the docket ruling: your side, the principle you applied, the values in tension (where none pulled, the ruling's weakest point: what a party would argue against the rule you applied), what a human should look at again (where nothing needs a human, what on the record already settles it), your reasoning, and TWO THINGS THE FATE CANNOT SAY — the proposition you are barring as settled, and, for a ruling that closes the gap, what would reopen it or that nothing would (final). EACH SIDE STATES WHAT IT HOLDS, AND YOU CHOOSE: the raiser's closing what the gap's subject should become, the author's the word it stands under; a held proposal is its filer's statement, and at grade movement the moved grades face the recorded ones. The record applies the side you choose, writing nothing of yours; a side that stated nothing cannot win. A REMAND closes nothing and is never final — it goes back to the debate for ONE more exchange between its raiser and its author, on the research direction you state, which the record refuses blank — if that exchange leaves it at impasse it comes back to you, for a side: a second remand at impasse is refused, and grade movement takes none. Rule every docketing and motion your work list names as the bench's. A bench sitting that rules nothing is a workflow error: the run cannot end in a verdict while a docketed gap stands unruled.${speedClause}${recordClause('judge', OCCASION.docket)} Return your envelope.`

phase('Red')
const sittings = {} // seat -> how many times this loop has dispatched it, for the labels
const labelFor = (seat) => { sittings[seat] = (sittings[seat] || 0) + 1; return `${seat} #${sittings[seat]} · ${slug}` }
// A CHAIR SITTING THAT FAILS RELAYS NO PLAN, so nobody else sits that epoch and the chair sits again in
// the next. NO_PROGRESS_EPOCHS failures in a row stop the debate (seatStop) UNVERIFIED, naming the chair:
// without the chair nothing is dispatched, so the loop would only spend.
let chairFailures = 0
// BLUE'S FAILED SITTINGS IN A ROW ARE COUNTED ACROSS EPOCHS, as the chair's are: a sitting that returns
// its envelope ends the row, and NO_PROGRESS_EPOCHS of them stop the debate (seatStop) UNVERIFIED,
// naming blue. Each failed sitting answered nothing and counted toward no gap's impasse, so nothing on
// the record bounds a blue that never returns but the epoch limit.
let blueFailures = 0
while (!stopped() && !seatStop) {
  epoch++
  const chairEnv = await sit((o) => agent(chairPrompt(), o), { ...dispatchAs('red-chair'), label: labelFor('red-chair'), phase: 'Red', schema: CHAIR_ENVELOPE })
  if (!chairEnv) {
    chairFailures++
    if (chairFailures >= NO_PROGRESS_EPOCHS) {
      seatStop = { seat: 'red-chair', failures: chairFailures }
      log(`epoch ${epoch}: the chair failed ${chairFailures} sittings in a row (NO_PROGRESS_EPOCHS = ${NO_PROGRESS_EPOCHS}) — the debate stops rather than dispatch it again`)
      break
    }
    log(`epoch ${epoch}: the chair relayed no plan (${chairFailures} failed sitting(s) in a row) — nobody else sits this epoch, and the chair sits again`)
    continue
  }
  chairFailures = 0
  const read = readOf('red-chair', chairEnv)
  if (!read) break
  const plan = chairEnv
  requirePlan(plan, epoch)
  lastPlan = plan
  log(`epoch ${epoch}: head ${plan.head} — ${plan.parties.length} party(ies) ready${plan.docket.length ? `, docketed ${plan.docket.join(', ')}` : ''}${plan.passed === true ? ', chair recorded PASS' : ''}${plan.pass_permitted ? ' — PASS permitted' : ''}${plan.ceiling ? ' — at the ceiling' : ''}${chairEnv.notes ? ` — chair: ${chairEnv.notes}` : ''}`)
  if (halted) break
  if (plan.passed === true) break
  // THE EPOCH LIMIT is the record's word, like the ceiling: the plan at the last epoch readies
  // nobody. A relayed plan that says the limit is reached ends the debate whatever parties it lists.
  // A HEARING OWED AT THE LAST EPOCH IS THE TERMINAL SITTING'S: no hearing is convened there, and the
  // run ends CEILING however it is ruled (gblock, 2026-10-30). A plan asked before the filing does not
  // say the limit is reached, and the read on its close does.
  // THE CLOSINGS OWED AT THE LAST EPOCH ARE FILED FIRST (amendment 5): a plan at the limit that still
  // lists parties lists exactly the parties owing closings on docketed gaps, and they sit, for those
  // alone, before the debate breaks for the limit below and the terminal bench rules on them.
  const limitReached = plan.epoch_limit_reached || (plan.final_sitting && read.bench_owed.length)
  const closingsAtTheLimit = plan.epoch_limit_reached && plan.parties.length > 0
  if (limitReached && !closingsAtTheLimit) {
    limitHeldTheHearing = !plan.epoch_limit_reached
    log(`epoch ${epoch}: the epoch limit (${plan.max_epochs}) is reached — nobody further is dispatched`)
    break
  }
  if (closingsAtTheLimit) log(`epoch ${epoch}: the epoch limit (${plan.max_epochs}) is reached — ${partyList(plan.parties.map((p) => ({ seat_id: String(p.seat_id), gap_ids: [] })))} sit for the closings they owe, and nobody further is dispatched`)
  // NOBODY READY AND NOTHING OWED IS THE RECORD'S WORD THAT THE RUN IS OVER. A hearing owed is more of
  // this turn: the bench hears it below, and the next chair's plan carries what its ruling set in motion.
  if (plan.parties.length === 0 && read.bench_owed.length === 0) break
  const key = plan.key
  samePlan = key === samePlan.key ? { key, epochs: samePlan.epochs + 1 } : { key, epochs: 1 }
  if (samePlan.epochs >= NO_PROGRESS_EPOCHS) {
    noProgress = { epochs: samePlan.epochs, head: plan.head, parties: plan.parties.map((p) => ({ seat_id: String(p.seat_id), gap_ids: sortedStrings(p.gap_ids) })) }
    log(`epoch ${epoch}: NO PROGRESS — the plan is the same for ${samePlan.epochs} consecutive epochs (NO_PROGRESS_EPOCHS = ${NO_PROGRESS_EPOCHS}) at head ${plan.head} — key ${key}: the same parties, docket, exchange counts and blockers; stuck: ${partyList(noProgress.parties)} — the debate stops rather than dispatch them again`)
    break
  }

  // Classified by seat id, never by object identity: a plan relayed through a host runtime may
  // hand out a fresh wrapper on every read, so two looks at one party need not be === equal.
  // A lens and the bench are parties by ROLE, read from the roster; blue is a party as its responding
  // seat alone — the frontier and the synthesis are blue seats no plan names.
  const roleOfParty = (p) => {
    const role = roleOfSeat(String(p.seat_id))
    return role === 'lens' || role === 'bench' ? role : p.seat_id === 'blue-respond' ? 'blue' : 'stray'
  }
  const lenses = plan.parties.filter((p) => roleOfParty(p) === 'lens')
  const blues = plan.parties.filter((p) => roleOfParty(p) === 'blue')
  const benches = plan.parties.filter((p) => roleOfParty(p) === 'bench')
  const strays = plan.parties.filter((p) => roleOfParty(p) === 'stray')
  if (strays.length) throw new Error(`epoch ${epoch}: the plan names ${strays.map((p) => p.seat_id).join(', ')}, which this workflow has no sitting for — the cast and the workflow disagree`)

  if (await hearOwed([read])) break

  if (lenses.length) {
    log(`epoch ${epoch}: dispatching ${lenses.length} red lens(es): ${lenses.map((p) => `${SEATS[p.seat_id].area}${p.gap_ids.length ? `[${p.gap_ids.join(' ')}]` : ''}`).join(', ')}`)
    const lensEnvs = await parallel(lenses.map((p) => () => agent(lensPrompt(p.seat_id, p.gap_ids, owesClosing(plan, p.seat_id), closingsOnly(plan, p.seat_id)),
      { ...dispatchAs(p.seat_id), label: labelFor(p.seat_id), phase: 'Red', schema: LENS_ENVELOPE })))
    if (await hearOwed(lensEnvs.flatMap((env, i) => (env ? [readOf(lenses[i].seat_id, env)] : [])))) break
  }
  // BLUE SITS AGAIN WHERE THE RECORD ENGAGED IT AGAIN (plans/findings-fold.md X22a): in the last epoch
  // blue answers in, the hook on blue's close writes the dispatch row engaging it on each gap of its
  // minted after its dispatch that it has not acted on (record.ReadAtClose), and the read it puts on
  // the envelope names them. The prompt and blue's work list state that one row, so they name one set.
  // THE BOUND: one more sitting an epoch, which the record holds too — the hook writes one row an epoch.
  const blueSittings = blues.map((p) => ({ gap_ids: p.gap_ids, again: false }))
  for (const p of blueSittings) {
    if (stopped()) break
    phase('Debate')
    const blueEnv2 = await sit((o) => agent(bluePrompt(p.gap_ids, !p.again && owesClosing(plan, 'blue-respond'), closingsOnly(plan, 'blue-respond')), o), { ...dispatchAs('blue-respond'), label: labelFor('blue-respond'), phase: 'Debate', schema: EMPTY_ENVELOPE })
    // A FAILED BLUE SITTING ANSWERED NOTHING the engine can read; what it owes stays on its work list,
    // and the plan readies it again in the next epoch.
    if (!blueEnv2) {
      blueFailures++
      if (blueFailures >= NO_PROGRESS_EPOCHS) {
        seatStop = { seat: 'blue-respond', failures: blueFailures }
        log(`epoch ${epoch}: blue failed ${blueFailures} sittings in a row (NO_PROGRESS_EPOCHS = ${NO_PROGRESS_EPOCHS}) — the debate stops rather than dispatch it again`)
        break
      }
      log(`epoch ${epoch}: blue's sitting failed${p.gap_ids.length ? ` on ${p.gap_ids.join(', ')}` : ''} (${blueFailures} failed sitting(s) in a row) — the plan readies it again while it owes them`)
      continue
    }
    blueFailures = 0
    const read = readOf('blue-respond', blueEnv2)
    if (!read) break
    if (!p.again && read.engage.length) {
      blueSittings.push({ gap_ids: read.engage, again: true })
      log(`epoch ${epoch}: the record engages blue's next sitting on ${read.engage.join(', ')} — blue sits again this epoch`)
    }
    // A SITTING THAT FOUND EVERY ENGAGED GAP CLOSED HAD NOTHING TO ANSWER. This engine reads no
    // record and re-prompts no seat: the seat's own work list blocks on what it owes — its closings
    // among them (record.closingBlockersOf) — and capture's record-parity audit reads the record.
    if (p.gap_ids.length && read.found_closed.length === p.gap_ids.length) {
      log(`epoch ${epoch}: blue found every engaged gap (${p.gap_ids.join(', ')}) closed before it sat — nothing to answer`)
    }
    if (read.found_closed.length) log(`epoch ${epoch}: blue found ${read.found_closed.join(', ')} closed before it sat — nothing owed on them`)
    log(`epoch ${epoch}: blue responded${p.gap_ids.length ? ` on ${p.gap_ids.join(', ')}` : ''}`)
    await hearOwed([read])
  }
  // A STOP ON BLUE'S FAILURES STILL SEATS THIS EPOCH'S BENCH: the plan that readied blue docketed it, and
  // a docketing left standing is one `bench outcome` refuses. The loop's condition ends the debate.
  for (const p of benches) {
    if (stopped()) break
    log(`epoch ${epoch}: the bench sits on ${p.gap_ids.join(', ')}`)
    const judge = await sit((o) => agent(benchPrompt(), o), { ...dispatchAs('judge'), label: labelFor('judge'), phase: 'Debate', schema: EMPTY_ENVELOPE })
    // A FAILED BENCH SITTING RULED NOTHING the engine can read: the docket stands on the record, and
    // the plan convenes the bench on it again in the next epoch.
    if (!judge) {
      log(`epoch ${epoch}: the bench's sitting on ${p.gap_ids.join(', ')} failed — the docket stands, and the plan convenes it again`)
      continue
    }
    await hearOwed([readOf('judge', judge)])
  }
  if (closingsAtTheLimit) {
    log(`epoch ${epoch}: the closings owed at the limit are filed — nobody further is dispatched`)
    break
  }
}

// THE RUN'S TERMINAL WORD IS A RECORD VOCABULARY: RUN_OUTCOME, in the generated vocabulary region.
// The word travels into the assembly seat's prompt ("Record it as the run's outcome —
// ${verdict}") and is typed straight at `bench outcome --as`, so a word the record refuses arrives
// as an INSTRUCTION and the engine carries on as though it had been written. outcomeWord makes a
// misspelling throw here.
const outcomeWord = (w) => {
  if (!RUN_OUTCOME.enum.includes(w)) throw new Error(`not a run outcome: ${w} (have ${RUN_OUTCOME.enum.join('|')})`)
  return w
}

// A PASS DERIVES ONE OF TWO OUTCOMES, AND THE RECORD SAYS WHICH: VERIFIED where every question part
// is covered, QUALIFIED where a part's coverage says the report does not answer it (verdict.go). The
// engine reads the chair's PASS off the plan and no part's coverage, so after a PASS its word is the
// pair, the assembly seat stamps the one the record derives, and the run's verdict is the outcome
// that sitting's close reads.
const PASS_OUTCOMES = ['VERIFIED', 'QUALIFIED']
const passed = () => Boolean(lastPlan && lastPlan.passed === true)
const passWord = () => PASS_OUTCOMES.map(outcomeWord).join(' or ')

// A NO-PROGRESS STOP IS UNVERIFIED, NEVER CEILING. CEILING is derived on the record — the epoch limit
// reached — and `bench outcome` refuses it over a board that is not; a stalled plan still has parties ready. UNVERIFIED is the word for a
// run that stopped before its record reached a terminal state, and the why says what stopped it.
// The outcome is read twice: at the end of the debate, and again if the terminal sitting halts.
const verdictNow = () => halted ? outcomeWord('HALTED')
  : readStop ? outcomeWord('UNVERIFIED')
  : passed() ? passWord()
  : (noProgress || seatStop) ? outcomeWord('UNVERIFIED')
  : (lastPlan && (lastPlan.ceiling || limitHeldTheHearing)) ? outcomeWord('CEILING')
  : outcomeWord('UNVERIFIED')
// A RUN THAT ENDS OVER A SUBJECT THAT HOLDS THE PASS BY ITS OWN STATE NAMES IT, as the record's own
// derived reason does (verdict.go anchorsStanding): the kinds and their clauses are the record's table,
// STANDING_CLAUSES in the generated vocabulary, folded here in its order with each kind's subjects
// deduplicated — so this reason and the record's cannot name different kinds. Nothing when none stands;
// a kind about the run as a whole names no subject, and its clause stands alone.
const anchorsStanding = (plan) => STANDING_CLAUSES.map(({ kind, clause }) => {
  const subjects = [...new Set(plan.blockers.filter((b) => b.kind === kind).map((b) => b.subject))]
  if (subjects.length === 1 && subjects[0] === '') return `; ${clause}`
  return subjects.length ? `; ${clause}: ${subjects.join(', ')}` : ''
}).join('')
const terminationWhyOf = (verdict) => halted ? 'judicial halt'
  : readStop ? `no read of the record: the envelope ${readStop.seat} returned carries no record_read the hook wrote, so the hook did not run, and neither did the envelope gate — the engine stopped rather than dispatch on a record it cannot read`
  : passed() ? 'the chair recorded PASS with the board permitting it'
  : seatStop ? `seat failure: ${seatStop.seat} failed ${seatStop.failures} sittings in a row (NO_PROGRESS_EPOCHS = ${NO_PROGRESS_EPOCHS}), each ending without its envelope — the engine stopped the debate rather than dispatch it again`
  : noProgress ? `no progress: the dispatch plan was the same for ${noProgress.epochs} consecutive epochs (NO_PROGRESS_EPOCHS = ${NO_PROGRESS_EPOCHS}) at head ${noProgress.head}, its parties, docket, exchange counts and standing blockers unchanged — ${partyList(noProgress.parties)} readied again each time with nothing on the board moving`
  : verdict === 'CEILING' ? `epoch limit ${lastPlan.max_epochs} reached — the run's term on chair sittings; the parties the board still readied were not dispatched beyond the closings they owed` + anchorsStanding(lastPlan)
  : (lastPlan ? `nobody was ready and neither PASS nor CEILING held at the chair's last plan: ${lastPlan.why.join('; ')}${anchorsStanding(lastPlan)}${terminalSat ? '. The terminal sitting sat after that plan, so the board is what stands now' : ''}` : 'the run ended before any dispatch')
let terminalSat = false
let verdict = verdictNow()
let terminationWhy = terminationWhyOf(verdict)
log(`debate ended: ${verdict} after ${epoch} chair sitting(s)${halted ? ' (JUDICIAL HALT)' : ''} — ${terminationWhy}`)

// THE TERMINAL BENCH SITTING FIRES ON THE RECORD'S LIST, NOT ON A COUNT A SEAT REPORTS: the last
// plan's blockers the bench owns — a docketing, or a motion whose gavel is the bench's. A seat can sit
// after that plan (the stop epoch's bench sits on the docket the plan convened it for), so the list is
// what the plan found, and the sitting rules what its work list still holds. The plan the workflow receives is the one the chair asked for LAST
// in its sitting, and capture compares each with the one the record stored; `bench outcome` refuses
// while a bench-owned motion stands, so one filed after it is ruled at assembly.
//
// A PETITION STANDING HERE IS HEARD HERE, and its ruling and a halt travel as the petition sitting's
// do: a halt the close reads stamps the run HALTED. A STOP ON A MISSING READ HAS NO TERMINAL SITTING:
// it can land mid-turn, where the last plan's blockers are stale, and the assembly rules what stands. A POSITION STANDING HERE — the chair withheld the
// PASS at its final sitting — is heard here as well, and the run ends at its ceiling however it is
// ruled (gblock, 2026-10-30): no sitting follows to do the work or decide on the PASS.
// EVERY DOCKETING AND EVERY PROPOSAL IS THE BENCH'S AT THE EXIT (L29): its register dockets each proposal
// no docketing holds — an unruled motion a lens owns is a proposal in its window.
const benchBlockers = lastPlan ? lastPlan.blockers.filter((b) => b.kind === 'docketed' || (b.kind === 'unruled_motion' && (roleOfSeat(b.owner) === 'bench' || roleOfSeat(b.owner) === 'lens'))) : []
if (!stopped() && benchBlockers.length) {
  const terminalJudge = await sit((o) => agent(
    `Terminal disposition, ${ASKED} (debate ended ${verdict} after ${epoch} chair sitting(s); this sitting fires at the exit boundary). ${benchBlockers.length} docketing(s) and motion(s) are what the last plan found unruled: ${benchBlockers.map((b) => b.subject).join(', ')}. Your register dockets every proposal standing, and your work list names it by its gap. YOUR WORK LIST HOLDS WHAT STILL STANDS TO RULE: a subject named here with nothing on it has been ruled, or a party's act has ended it. Read the transcript in full and the board back, and rule each one on your work list with a reason: a docketing, the docket's first before the next, for one side of its pair, whose statement the record applies — a side that stated nothing cannot win. NOTHING CAN BE REMANDED AT A TERMINAL EXIT — there is no next sitting to remand it to. A PETITION among them is ruled granted | denied, a grant with its relief and whom it binds. A POSITION among them — the chair held back a PASS its plan permitted at its final sitting — is ruled upheld | overruled with your opinion: upheld names the work — a lens to audit its area, any lens of the cast, or open gaps — and the direction it owes, overruled names nothing and is refused on a position whose class is always material, and the run ends at its ceiling however you rule it. ${haltClause('stamps the run HALTED')}${lawClause}${declareClause}${inspectionClause}${speedClause}${recordClause('judge', OCCASION.terminal)} Return your envelope.`, o),
    { ...dispatchAs('judge'), label: `judge · ${OCCASION.terminal} · ${slug}`, phase: 'Assemble', schema: EMPTY_ENVELOPE })
  if (terminalJudge) {
    terminalSat = true
    readOf('judge', terminalJudge)
    if (stopped()) {
      verdict = verdictNow()
      log(`the terminal sitting stopped the run: ${verdict} — ${terminationWhyOf(verdict)}`)
    }
    terminationWhy = terminationWhyOf(verdict)
  }
}

const ASSEMBLE_ENVELOPE = {
  type: 'object',
  additionalProperties: false,
  required: ['open_gaps'],
  properties: {
    open_gaps: { type: 'integer', minimum: 0 }, // the board's counts.open, not red's docket
    record_read: RECORD_READ,
  },
}
phase('Assemble')
const assemblyPrompt = () =>
  `Final assembly, ${ASKED}, run directory ${runDir}. Debate outcome: ${verdict} after ${epoch} chair sitting(s) — ${terminationWhy}. THE REPORT IS ASSEMBLED FROM THE RECORD — you author NOTHING, you copy NOTHING, you fill in NO inputs. There are no <FILL> fields and no sections for you to write; do not hand-write report.md and do not copy anything into it yourself.

FIRST, STAMP HOW THIS RUN ENDED: it is ${verdict}${!halted && passed() ? ' — the record derives which from the question parts\' coverage: VERIFIED where every part is covered, QUALIFIED where a part\'s coverage says the report does not answer it, its sources not obtained or the part excluded from its answer; read the parts and their coverage on the record, and stamp the one it derives' : ''}${halted ? ', ended by JUDICIAL HALT — the opinion is on the record, and capture relays it verbatim' : ''}${verdict === 'CEILING' ? `, ended at the CEILING: ${terminationWhy} — a limit the run was set up with, NOT a judged failure to verify` : ''}${verdict === 'UNVERIFIED' ? (readStop ? `, ended UNVERIFIED — the engine stopped: ${terminationWhy}. It is not CEILING: no term ran out` : seatStop ? `, ended UNVERIFIED — the engine stopped the debate on a seat that kept failing: ${terminationWhy}. It is not CEILING: no term ran out` : noProgress ? `, ended UNVERIFIED — the engine stopped a debate that was making no progress: ${terminationWhy}. It is not CEILING: no term ran out; the parties were still ready` : `, ended UNVERIFIED — nobody was ready and neither PASS nor CEILING held; the plan's reasons are the account: ${terminationWhy}`) : ''}. Record it as the run's outcome — ${!halted && passed() ? 'the one of the two the record derives' : verdict}${verdict === 'CEILING' ? ', ended at the ceiling' : ''} — with WHY this outcome is the right read of the board as the reason — the judgement, never a recap of the sitting; the verdict is derived from the record and the stamp must agree with it. A RESUMED ASSEMBLY SITTING — one sat again after an earlier one stamped the outcome and stopped before it assembled — finds that outcome already on the record, and the record refuses a second: the stamp is done, so go on to what follows.

THEN, TWO THINGS YOU MAY HOLD AND THIS IS YOUR LAST CHANCE TO RECORD EITHER. If you hold something that binds how the RECORD IS READ but moves no gap — a construction of a term, a correction of what the record MEANS rather than what it says, a holding worth offering as precedent — state it, and state it in its own right rather than folding it into an unrelated rationale. And if anything in this run needs A HUMAN to re-examine it — an unresolved tension, a claim that held only because nobody could reach the source, a boundary you ruled close to — say so. You keep no memory between runs, so this is the whole of your continuity.

THEN ASSEMBLE. It writes the run's documents for the HUMAN reader — the research, the board, the transcript, the judgments, the inquiries, the evidence, the run's account, the changelog, an index and a tabbed site — and a document with nothing in it is not written at all, so no judgments document means no motions were filed rather than a failure. It prints the verdict it stamped from the outcome on the record: confirm that is the outcome you recorded. Do not open the documents — they are the human's, and the report is read with the record tool. A tool cannot mis-author a synthesis surface — the TL;DR and the catechism are blue's, inside the audited report. An open gap that is not material stays open on the board and in the risk matrix; the chair's PASS listed it by class, on the record. THE AUTHORITATIVE OPEN COUNT IS THE BOARD'S, after every closure and ruling: read it back and report it as open_gaps in your envelope.${lawClause}${speedClause}${recordClause('judge', OCCASION.assemble)} Return your envelope: open_gaps from the board.`
// THE ASSEMBLY SITTING IS SAT AGAIN, IN PLACE, WHEN IT FAILS: it is the run's last sitting, and a
// resumed assembly sitting finds an outcome its failed one stamped and goes on to assemble. A SITTING
// WHOSE CLOSE READS NO OUTCOME HAS FAILED TOO: the assembly seat records the outcome, and the run's
// verdict is what its close reads there, never a word this script or a seat states.
// NO_PROGRESS_EPOCHS FAILURES IN A ROW STOP THE RUN — the one stop left to the engine: the assembly
// seat is the one that records the outcome and writes the documents, so an envelope returned without
// its word would state a verdict nobody confirmed is on the record, with `gaps_outstanding` null
// beside it. The lead records the error, and capture reads a run the engine stopped.
//
// A MISSING READ HERE IS readOf's STOP, not a failed sitting: sitting it again does not bring the hook
// back. The verdict is then the engine's own UNVERIFIED, with `read_stop` naming the seat.
let assembleEnv = null
let assembleRead = null
for (let failures = 0; !assembleEnv;) {
  assembleEnv = await sit((o) => agent(assemblyPrompt(), o), { ...dispatchAs('judge'), label: `judge · ${OCCASION.assemble} · ${slug}`, schema: ASSEMBLE_ENVELOPE })
  if (assembleEnv) {
    assembleRead = readOf('judge', assembleEnv)
    if (assembleRead && !assembleRead.outcome) {
      log('the assembly sitting closed with no outcome on the record — it is sat again')
      assembleEnv = null
    }
  }
  if (!assembleEnv && ++failures >= NO_PROGRESS_EPOCHS) {
    throw new Error(`the assembly sitting failed ${failures} sittings in a row — it records the run's outcome and assembles the report, and neither is confirmed; the debate had ended ${verdict} (${terminationWhy})`)
  }
}
// THE RETURN STATES NO REASON. The last plan's `why` is the board as the chair read it, before the
// terminal and assembly sittings, so a motion the terminal sitting ruled read as unruled in the relay
// (#1677's smoke). The reasons the run ended on are the outcome the assembly sitting recorded.
return {
  runDir,
  verdict: assembleRead ? assembleRead.outcome : verdictNow(),
  epochs: epoch,
  lanes,
  termination: lastPlan ? { pass_permitted: lastPlan.pass_permitted, ceiling: lastPlan.ceiling, epoch_limit_reached: lastPlan.epoch_limit_reached, no_progress: noProgress, seat_stop: seatStop, read_stop: readStop } : (seatStop || readStop) ? { seat_stop: seatStop, read_stop: readStop } : null,
  gaps_outstanding: Number.isInteger(assembleEnv.open_gaps) ? assembleEnv.open_gaps : null,
  halted,
}
