# The plugin binary folder: keep `bin/` or run every binary by path (#1992)

> STATUS: proposed 2026-12-05, not started. One fork for the human (§I.3) before the auditor gate.
> Line numbers are against `origin/main` at `888c01fbf`. Every census command in §III.0 runs from the
> repository root of a checkout at that commit.

## I. Summary & Goals

### I.1 The problem

`claude plugin validate --strict` fails all four plugins on Claude Code 2.1.336 and later with one warning:

> bin: claude.ai refuses a plugin with files in its bin/ folder, though Claude Code loads it. To publish there, move the files to another folder and run them by path.

Each `plugins/<p>/bin/` tracks only `.gitkeep`, and that file is enough to trigger the warning.
`scripts/pluginparity`'s `TestClaudeLoadsMarketplaceAndAllFourPlugins` (`harness_load_test.go:343`) runs that
validator with `--strict` and fails as a result:

- locally, on 2.1.337;
- on the scheduled `hooks` run of 2026-12-04 (run 47307001197, job `scripts`, `claude 2.1.336 (Claude Code), agy 1.5.24`).

Pull requests stay green only because they run the client version pinned in `scripts/installshape/clients.json`
(`2.1.329`).

### I.2 Published facts (sources fetched 2026-12-05)

1. The changelog entry for 2.1.336 (<https://raw.githubusercontent.com/anthropics/claude-code/v2.1.337/CHANGELOG.md>) reads: "Added a `claude plugin validate` warning for a plugin with files in its `bin/` folder, which claude.ai refuses; `--strict` now fails on such a plugin".
2. The plugins reference layout table (<https://code.claude.com/docs/en/plugins-reference.md>) describes `bin/` this way: "Files here are on the Bash tool's `PATH` while the plugin is enabled, so Claude runs them as bare commands. claude.ai and Cowork don't install a plugin that has this directory, including one you distribute through claude.ai organization settings". Claude Code keeps `bin/` on PATH, and nothing published deprecates it.
3. The org-sync page (<https://claude.com/docs/plugins/org-sync.md>), under "Keep executables out of the top-level bin directory", says claude.ai rejects such a plugin whether it arrives by marketplace sync or by direct upload ("Plugin contains a top-level bin/ directory"). It gives this advice: "Keep executables in another directory, such as `scripts/`, and reference them as `${CLAUDE_PLUGIN_ROOT}/scripts/<name>` from your skills, hooks, or MCP server configs."
4. The plugins reference (<https://code.claude.com/docs/en/plugins-reference.md>, plugin variables) says the variables "aren't present in the environment of commands Claude runs through the Bash tool… In skill, command, and agent content, write the `${...}` reference in the Markdown body instead, and Claude Code substitutes the path inline when it loads the content." This is the published replacement for a bare-name call. §II.3 sets out which of our callers it reaches.
5. No published source gives a reason for the refusal, and this plan does not supply one. The refusal applies to installs on claude.ai and Cowork only. Claude Code still loads `bin/`.
6. The changelog says the validator's README install-line advice "never changes the exit code, even with `--strict`".

### I.3 The decision (fork for the human)

| | Option | One-line cost | What it buys |
|---|---|---|---|
| **A** | Keep `bin/`. `pluginparity` accepts exactly the one `bin` warning. | 1 test function, the client pin, and the sleeper-service `.gitkeep` | Nothing new; the gate goes green again |
| **B** | Move binaries to `libexec/` and run every one by path on both harnesses | ~100 folder-name lines, 116 bare-name (B) rows and 10 path-first rows, a new Antigravity resolution leg resting on an unverified harness fact, and a one-time heal on installed machines | claude.ai and Cowork can install the plugins. A seat's stray bare `feov-record` fails loudly instead of reaching whichever copy is on PATH. |
| **C** | Untrack `bin/.gitkeep`, ship no `bin/`, and keep installing into `bin/` at runtime | 4 files plus the `fetchbingen` rule | Passes the validator, against the published advice (I.2.3); loses the enable-time PATH injection that the `.gitkeep` exists for (`f3d819375`). **Rejected** (§III.C). |

**Recommendation: A, unless the human rules that installing through claude.ai or Cowork is a goal, in which case B.**

Claude Code keeps `bin/` fully supported (I.2.2), and nothing in this repository targets claude.ai or Cowork
distribution. B's cost is concentrated in gray-area's `telepathy` and in Antigravity, where it would replace the
bare-name leg every path-first skill runs today with a path that depends on two harness facts nobody has measured
(§II.4 Q1, Q2).

If B is chosen, its first task is the live Antigravity probe (§III.B task B0), before any edit.

### I.4 Success criteria

- **Every option:**
  - `go -C scripts test -count=1 -run TestClaudeLoadsMarketplaceAndAllFourPlugins ./pluginparity/` passes on Claude Code ≥ 2.1.336, locally and on the next scheduled `hooks` run.
  - `clients.json` pins a client ≥ 2.1.336, so a pull request sees what the nightly sees.
- **A:**
  - The test fails if the validator prints any warning other than the one `bin` warning.
  - It also fails if that warning's text changes. Section §III.A explains why that miss is loud.
- **B:**
  - Zero tracked or generated references to `<plugin>/bin` remain outside `plans/` and `research/`, by the census commands in §III.0.
  - Zero bare-name instructions to run a shipped binary remain in shipped skills, runtime text or shipped docs, by the same commands.
  - `claude plugin validate --strict plugins/<p>` exits 0 for all four plugins.
  - The live tests in §V pass on both harnesses.

### I.5 Value case

- **A** beats doing nothing because the gate is red on the nightly and on every current client. It beats dropping `--strict` because `--strict` is what fails any OTHER new warning.
- **B** beats A only if claude.ai or Cowork distribution matters. It also turns an ambient resolution, where PATH decides which binary runs (`scripts/universe.sh:425-443` records a seat's bare call reaching a host-cache binary of another epoch), into a path handed to the caller. That second gain is real but small, because outside a universe the PATH entry is the enabled version's own `bin/`.

## II. Technical Context

### II.1 Layout today

- The binaries are Go, one per directory under `plugins/<p>/tools/cmd/`:
  - `prosthetic-conscience` has 11 (`sc-*`).
  - `frank-exchange-of-views` has 8 (`feov-*`).
  - `gray-area` has 3 (`gray-area`, `gray-area-capture`, `telepathy`).
  - `sleeper-service` ships none, yet tracks `bin/.gitkeep`.
- `hooks/fetch-bin.sh` installs the release assets into `<root>/bin/`. It is generated from `scripts/fetchbingen/fetch-bin.sh`, and `sc-doctor -fix` does the same job.
- The release job names asset files only (`.github/workflows/hooks.yml:2192`, `${DIST}/${name}_${os}_${arch}${ext}`) and never names the folder.
- The plugin root is derived, as the grandparent of the executable, by:
  - `shared/pluginroot/pluginroot.go:32`
  - `shared/hookcore/hookcore.go:280`
  - `doctor/main.go:897`
  - `setup/setup.go:271,292`

  That rule holds for `libexec/<name>` at the same depth and breaks for anything deeper.

### II.2 Harness facts

| Fact | Claude Code | Antigravity (agy) | Status |
|---|---|---|---|
| Plugin `bin/` on the agent shell's PATH | Yes. In this session `$PATH` holds `~/.claude/plugins/cache/special-circumstances/{prosthetic-conscience/0.55.0,frank-exchange-of-views/1.75.0,sleeper-service/0.1.0,gray-area/0.23.0}/bin` (`printf '%s\n' "$PATH" \| tr : '\n' \| grep plugins/cache`) | Claimed for agy 1.3.2 ("exposed `<plugin>/bin/` on agent PATH", `plans/antigravity-hooks-empirical-proof.md:595`) | Claude **observed**. agy **not observed** (agy was not run for this plan). |
| A folder other than `bin/` on PATH | Not by the docs (I.2.2 names only `bin/`) | Unknown | Open (Q1) |
| `${CLAUDE_PLUGIN_ROOT}` substituted in skill/agent/command Markdown | Yes, by the docs (I.2.4). The repo also cites a disassembly (`plans/antigravity-hooks-empirical-proof.md:572-577`) | Not substituted. The run_command shell has no `PLUGIN_ROOT` (asymmetry row `plugin-root-inheritance-precedence`, `shared/hookcore/asymmetry_table_test.go:402`) | Claude published. agy: repo row. Whether agy substitutes ANY token in a skill body is open (Q2). |
| Plugin variables in the Bash tool's environment | No (I.2.4) | No `PLUGIN_ROOT` in run_command (same row) | Published / repo row |
| Hook processes get the root | `CLAUDE_PLUGIN_ROOT` | `PLUGIN_ROOT`, and cwd = plugin dir (`hook-plugin-root-env` row, `:53`) | Repo rows, live-tested |
| Install location | `~/.claude/plugins/cache/special-circumstances/<p>/<version>/`, a fresh directory per version | `~/.gemini/config/plugins/<p>/`, unversioned, replaced whole on reinstall per `plans/dual-target-claude-antigravity.md:511` (not re-verified) | |
| Is `bin/` injected only at enable time, or at each session start? | `f3d819375` says enable time. That was not proven then and has not been proven since | — | Open (Q3); matters only to option C |

### II.3 Which callers the published substitution (I.2.4) reaches

| Caller class | Reached? | Census rows |
|---|---|---|
| Hand-authored skill bodies on Claude | **Yes** | PF rows (10) and the bare-only gray-area skills (37 lines) |
| Agent definition bodies on Claude (`agents/`, `agents-claude/`) | **Yes**, but no agent body calls a binary. The 820 `feov-record` lines are the inlined manual (R): usage text rendered from the binary's own basename | §III.0 S2 |
| Skill `description:` frontmatter (`restart-recovery/SKILL.md:3`, `telepathy/SKILL.md:3`) | **Unknown.** The docs name the "Markdown body". | Q4 |
| Skills preloaded into a subagent through `skills:` | **Unknown** (probably the same loader) | Q4 |
| FEOV seats dispatched by `debate.js` / `debate.py` | Not needed. The seat prompt carries `"${binDir}/feov-record"` (`debate.js:332,334`; `debate.py:114-115,172`), and setup prints `binDir` | D rows (6) |
| Runtime text a binary prints (refusals, hook `systemMessage`, help, the `telepathy send` reply line delivered into another session) | **No.** Nothing substitutes program output | 28 B rows (S5) + 14 B rows (S4) |
| Antigravity skill bodies | **No** (II.2) | Every PF row runs its bare leg on agy |
| Repository instructions (`AGENTS.md:72`, imported by `CLAUDE.md`) | **No.** These are not plugin content | 1 row |
| Human-terminal docs (READMEs) | **No.** A human's shell never had Claude's plugin `bin/` on PATH in the first place, so these rows already depend on something other than the injection | 23 + 13 rows |

### II.4 Open questions (none can be settled without running agy or a Claude session, which this plan did not do)

- **Q1. Does agy's PATH exposure key on the folder name `bin`?** If it does, B takes every binary off agy's PATH, and every PF row's bare leg (the main path on agy) stops resolving.
- **Q2. Does agy substitute any root token in a skill body?** If it substitutes none, B's agy leg has to name the install root `$HOME/.gemini/config/plugins/<p>` literally (§III.B).
- **Q3. Is Claude's `bin/` injection fixed at enable time, or recomputed at session start?** Only option C depends on the answer.
- **Q4. Does Claude substitute `${CLAUDE_PLUGIN_ROOT}` in skill frontmatter, and in a skill preloaded into a subagent?**
- **Q5. Does `claude plugin validate` have a machine-readable output?** The constraint on this plan forbade running any form of `claude` except `validate --strict <dir>`, so `--help` was not read. Option A's test would read a structured field if one exists (§III.A).
- **Q6. Does claude.ai or Cowork re-inspect a plugin after install?** A `bin/` created at runtime (option C) would only be caught by such a re-inspection. Nothing published says.

### II.5 Validator measurements (2026-12-05, Claude Code 2.1.337)

Scratch copies under `~/.claude/scratch/plugin-bin-plan/probe/`:

```sh
for p in prosthetic-conscience frank-exchange-of-views gray-area sleeper-service; do
  claude plugin validate --strict plugins/$p; echo "exit=$?"; done          # main: exit 1 each, one `bin` warning
rsync -a --exclude=/bin --exclude=tools plugins/<p>/ <scratch>/<p>/ && claude plugin validate --strict <scratch>/<p>
rsync -a --exclude=/bin plugins/gray-area/ <scratch>/ga-withtools/ && claude plugin validate --strict <scratch>/ga-withtools   # tools/ kept
claude plugin validate --strict .     # the marketplace root: exit 0 on main (it validates the manifest, not plugin dirs)
```

| Tree | `--strict` exit | Notes |
|---|---|---|
| each plugin on main | 1 | one warning (`bin`). The validator also prints ICON_MISSING as a "plugin directory warning" and the README install line as "Advice (does not change the verdict)" |
| each plugin without `bin/` | **0** | ICON_MISSING and README advice still printed. The validator states "These plugin directory checks do not change the result below." **`--strict` does not count them.** |
| sleeper-service with an EMPTY `bin/` | 0 | The validator keys on files. The docs (I.2.2, I.2.3) say "has this directory" / "contains a top-level bin/ directory", which is broader. |
| gray-area with `libexec/telepathy` (shell script), no `bin/` | 0 | |
| gray-area without `bin/`, `tools/` kept | 0 | |
| the marketplace root (`.`) on main | 0 | the `bin` warning is per plugin directory only |

Every run also prints "Hosts not declared: list what these parts reach under `network.hosts`". This line is information, not a warning: it appears in the exit-0 runs.

## III. Proposed Changes

### III.0 Consumer census (shared by every option)

Two censuses. Both were run against `888c01fbf`; the commands are re-runnable from the repository root.

**N** is the set of shipped binary names, one per `plugins/*/tools/cmd/*`:

```sh
N=$(ls plugins/*/tools/cmd/ | grep -v : | grep -v '^$' | sort -u | paste -sd'|')
# feov-migrate|feov-posttooluse|feov-posttoolusefailure|feov-pretooluse|feov-record|feov-sitting-write|
# feov-subagentstart|feov-subagentstop|gray-area|gray-area-capture|sc-doctor|sc-filechanged-rearm|
# sc-postcompact-observe|sc-posttooluse|sc-precompact|sc-pretooluse|sc-sessionend|sc-sessionstart|sc-stop|
# sc-strike-counter|sc-subagentstop|telepathy
RE="(^|[^/A-Za-z0-9_.-])($N)([^A-Za-z0-9_-]|\$)"
```

`gray-area` is also a plugin name, so each hit was read for what it MEANS.

Codes:

| Code | Meaning |
|---|---|
| P | full path |
| PF | path first, bare-name fallback |
| B | bare name an agent or human is told to run |
| D | path handed in by the dispatcher |
| R | usage text rendered from the binary's own basename |
| M | prose mention |
| X | Go exec or LookPath by bare name |

#### Census 1: who relies on a shipped binary being on PATH

| Surface | Command | P | PF | B | D | R | M | X |
|---|---|---|---|---|---|---|---|---|
| S1 hand-authored skills | `git grep -nE "$RE" -- 'plugins/*/skills/**' ':!plugins/frank-exchange-of-views/skills/adversarial-audit/SKILL.md' ':!plugins/frank-exchange-of-views/skills/research-protocol/SKILL.md'` | 2 | 10 | 38 | — | — | 9 | — |
| S2 generated agents and skills | `git grep -nE "$RE" -- 'plugins/*/agents/**' 'plugins/*/agents-claude/**' 'plugins/frank-exchange-of-views/skills/adversarial-audit/SKILL.md' 'plugins/frank-exchange-of-views/skills/research-protocol/SKILL.md'`; sources `-- 'scripts/agentgen/src/**'` → 0 | — | — | — | — | 820 | — | — |
| S3 debate.js / debate.py | `git grep -nE "$RE\|binDir\|bin_dir" -- '**/debate.js' '**/debate.py'` | — | — | — | 6 | — | 3 | — |
| S4 help (Go; seat help `.md` = 0) | `git grep -nE "$RE" -- 'plugins/frank-exchange-of-views/tools/internal/cli/seat/help/*.md'` → 0; Go help in S5's output | 1 | — | 14 | — | 20 | — | — |
| S5 Go runtime strings | `git grep -nE "$RE" -- '*.go' ':!*_test.go' ':!**/testdata/**'` (451 lines; 207 comment-only lines excluded) | — | — | 28 | — | — | 175 | — |
| S6 Go exec / LookPath | `git grep -nE 'exec\.LookPath\|exec\.Command(Context)?\(' -- '*.go' ':!*_test.go'` | 6 | — | — | — | — | — | 1 |
| S7 hooks.json, hooks/*.sh | `git grep -nE 'PLUGIN_ROOT\}/bin/\|\$R/bin/' -- 'plugins/*/hooks.json' 'plugins/*/.claude-plugin/hooks.json'` | 32 | — | — | — | — | 3 | — |
| S8 shipped docs | `git grep -nE "$RE" -- 'plugins/*/README.md' 'plugins/*/hooks/README.md' 'plugins/*/docs/**'` | — | — | 23 | — | — | 47 | — |
| S9 repo-level | `git grep -nE "$RE" -- README.md AGENTS.md CLAUDE.md 'docs/**' scripts/universe.sh '.github/workflows/*' '.githooks/*'` | 3 | — | 13 | — | — | 70 | — |

Census 1 by plugin. Each line has one code, with precedence PF > P/D > B > X > R > M.

| Plugin | P | PF | B | D | R | M | X |
|---|---|---|---|---|---|---|---|
| prosthetic-conscience | 16 | 1 | 1 | 0 | 2 | 46 | 0 |
| frank-exchange-of-views | 14 | 5 | 11 | 6 | 825 | 70 | 1 |
| gray-area | 10 | 4 | 90 | 0 | 13 | 103 | 0 |
| sleeper-service | 0 | 0 | 0 | 0 | 0 | 0 | 0 |
| repo-level (not shipped) | 4 | 0 | 14 | 0 | 0 | 88 | 0 |

The PF rows (10), from `git grep -nE '\[ -x "\$B" \] \|\| B=' -- 'plugins/*/skills/**'`:

- FEOV `skills/research/SKILL.md:22,36,41,47,58`
- gray-area `audit-checkpoint:11`, `audit-pr-body:11`, `audit-repetition:10`, `audit-seat-coverage:8`
- prosthetic-conscience `doctor/SKILL.md:8`. This one is triple: `${CLAUDE_PLUGIN_ROOT}/bin` → `${PLUGIN_ROOT}/bin` → bare.

On Claude the substituted path wins. **On agy `${CLAUDE_PLUGIN_ROOT}` expands empty, so every PF row runs its bare leg.** That leg is agy's main path, not a fallback.

The B rows, the PATH-dependent callers. Each was read at its declaration.

- **Shipped skills, bare only, 37 lines** (`git grep -cE '(^|[^/A-Za-z0-9_.-])(telepathy|gray-area) (agents|session|touched|search|sql|backfill|send|agy-provision|agy-wake|tools)\b|`telepathy`' -- plugins/gray-area/skills/{telepathy,restart-recovery,elicitation-testing}/SKILL.md` → 26, 7, 4):
  - `gray-area/skills/telepathy/SKILL.md:3` (frontmatter), `:16, 29-38, 52, 64, 111, 114, 157, 166, 187-189, 195, 196, 201, 208, 214`
  - `restart-recovery/SKILL.md:3` (frontmatter), `:11, 22, 27, 45, 60, 89`
  - `elicitation-testing/SKILL.md:24-27`. Line 27 runs `gray-area tools` bare, while the sibling audit skills use PF for the same binary.
  - `prosthetic-conscience/skills/doctor/SKILL.md:10` runs `sc-doctor -fix` bare, two lines after the PF alias.
- **Runtime text printed by a binary (no substitution reaches it):**
  - gray-area:
    - `gray-area-capture/catalogue.go:48` and `catalogue/open.go:318`: a hook `systemMessage` tells the agent to run `telepathy backfill`.
    - The telepathy read verbs: `catalogue/open.go:550,571,578`, `telecli/agents.go:224,296,311`, `search.go:27,144,162,167`, `store.go:34`, `touched.go:36`.
    - **`telecli/send.go:144,147`**: the "reply with: telepathy send <id>" line is DELIVERED INTO THE RECIPIENT SESSION, on either harness.
    - `send.go:321`, and `agyprovision.go:76`, a comment written into the systemd drop-in.
  - FEOV:
    - `recordsql/read.go:253,427` and `record/store.go:90`: the `feov-migrate --from … --to …` remedy.
    - `runlive/infer.go:189,201`: `feov-record capture` / `take-over`, reaching the agent through the hook message (`hookcmd.go:254/283`).
    - `setup/run.go:183,193,549`.
    - `report/docs.go:477`: written into the run's README.
  - Repo gate: `scripts/pluginparity/main.go:475`.
- **Help (runtime text):**
  - `telecli/root.go:222-227`
  - `send.go:64,88,89`
  - `sql.go:53,54`
  - `search.go:97`
  - `session.go:22,23`
- **Shipped docs:**
  - FEOV `README.md:13` and `docs/finding-markers.md:107`
  - gray-area `README.md:9,26,51-59,71,74,103,165,168,230,253,274,275,328`
- **Repo-level:**
  - `AGENTS.md:72` (dev agents, no substitution)
  - `README.md:71,129-137`
  - `docs/local-development.md:193,338`
- **X (one row):** `setup/run.go:224` → `setup.go:388`. `recordBin := "feov-record"` is used only if `--bin-dir` is unset AND `os.Executable()` fails. No other Go code execs or LookPaths a shipped binary by bare name. Every other exec goes by path:
  - `sittinghook/sitting.go:378-386` (the writer beside the executable)
  - `cli/manual.go:677`
  - `telecli/root.go:103`

R rows (845) do not move with the folder:

- the inlined manuals in 24 generated agent files (`scripts/agentgen/main.go:262-271` builds `feov-record` to a file NAMED `feov-record` on purpose)
- cobra `Usage:` lines
- `cli/root.go:50-55` (`InvokedAs`, "the BASENAME, not the full path")

They do teach `feov-record <cmd>` as a runnable form. Seats get the path from `binDir`, and `record/recordroot.go:63-65` tells them a bare call is "the wrong handle".

#### Census 2: who knows the folder is named `bin`

Commands:

```sh
git grep -nE '"bin"|/bin/|bin/|\bbin\b' -- ':!run-archive'                    # 1787 lines, filtered by reading
git grep -nE 'PLUGIN_ROOT[}]?/bin|\$R/bin|config/plugins' -- ':!run-archive'   # 159
git grep -nE 'Join\([^)]*"bin"' -- 'plugins/*/tools/**/*.go' 'shared/**/*.go' ':!*_test.go'
git grep -nE 'ExecStart|AgyTelepathy' -- plugins/gray-area
git ls-files '*.gitkeep'; grep -n bin .gitignore .gitattributes .qlty/qlty.toml
git grep -nE '"bin"|bin/|PLUGIN_ROOT\}/bin|\$R/bin' -- '*_test.go' '*.golden' '*.mjs' | grep -vE '/usr/bin|/bin/sh|#!/bin|/bin/bash|go/bin'
```

Not dependents (looked at, counted): `/usr/bin`, `/bin/sh`, `~/.local/bin`, `$GOPATH/bin`, a universe's `$WORKDIR/bin`, `-bin` flags, `binDir` variables that hold whatever directory they are given, and test temp dirs.

| Kind | Non-test literal sites (edit) | Generated (regenerate) | Derived, no change | Tests ★ must / optional |
|---|---|---|---|---|
| K1 hooks.json command shapes, both harnesses (hand-authored; no generator) | 32 command lines in 6 files (FEOV `.claude-plugin/hooks.json:10,20,30,50,60`, root `hooks.json:8,13,21,31,38`; gray-area `.claude-plugin:9,19,29,39`, root `:5,10,15`; prosthetic-conscience `.claude-plugin:10,21,31,41,51,61,71,81,91,101`, root `:5,10,18,28,35`) + checker literals `scripts/fetchbingen/main.go:199,292` | 0 | — | → K11 |
| K2 fetch-bin.sh | source `scripts/fetchbingen/fetch-bin.sh:159,164,168,277,285,303,324,327,329,330`; `.gitkeep` rule `fetchbingen/main.go:113-116` | 3 copies `plugins/*/hooks/fetch-bin.sh` (`go -C scripts run ./fetchbingen`) | `ROOT=` derivation | → K11 |
| K3 sc-doctor | `doctor/main.go:351` (`binPath`), `:783`, `:865`, `:868`; concept name `EMPTY-BIN WINDOW` `:609-610,635` | — | `resolveRoot :897`, the six `binPath` callers | → K11 |
| K4 scripts | `scripts/universe.sh:513,671,687,688,697,760,763` (and `hermetic_path :424-458`, which strips plugin `bin` dirs from PATH); `scripts/bootstrap-plugins.sh:91,94,100` | — | — | → K11 |
| K5 CI | `.github/workflows/hooks.yml:1489,1513,1523,1529,1532,1533,2028` | — | the release job (asset names only) | — |
| K6 shared | comment `pluginroot.go:19` | — | `pluginroot.Resolve`, `hookcore.PluginRoot`, `hookfailures.Ensure` | → K11 |
| K7 gray-area telecli | `telecli/root.go:103` (`AgyTelepathy = ~/.gemini/config/plugins/gray-area/bin/telepathy`, a literal); help `agyprovision.go:41` | `testdata/golden/help-agy-provision.golden` | `agyprovision.go:79` writes `ExecStartPost=-<AgyTelepathy> agy-wake …` from that literal into `~/.config/systemd/user/<daemon>.d/telepathy.conf` | ★ live `live_agy_wake_test.go:226` |
| K8 FEOV Go | refusal prose "installed in its bin/" `recordsql/read.go:253,427`, `record/store.go:91` | — | setup `binDir`, `writerPath`, native helpers, self-exe, debate `binDir` | — |
| K9 skills and docs spelling `…/bin` | skills: FEOV `research/SKILL.md:22,36,41,47,58`; gray-area `audit-checkpoint:11,27`, `audit-pr-body:11`, `audit-repetition:10`, `audit-seat-coverage:8`; prosthetic-conscience `doctor/SKILL.md:8,9,10`; `requirements.json` FEOV `:2`, gray-area `:29`, prosthetic-conscience `:67`; FEOV `README.md:13`; `AGENTS.md:74`; `docs/local-development.md:98,106,210`; `docs/setup-script.md:43,45,178` | — | — | — |
| K10 layout | `plugins/*/bin/.gitkeep` ×4; `.gitignore:48-49` (+ its comment `:39-47`) | — | — | — |
| K11 tests (non-live) | — | — | — | ★ 169 / 9. Asserting the layout: `fetchbingen/main_test.go`; prosthetic-conscience `hookinvocation/invocation_test.go:36,39` (regex), `projectroot_test.go`; FEOV `integration/surface/hookgraph_test.go:236,264`, `releasegate/fuzz/hookinvocation_test.go:268,270` (release fuzz only), `internal/cli/{subagenthooks,anytooldelivery,setup_cli}_test.go`; doctor tests (77 lines); `scripts/installshape/{contract,stage,release}_test.go` (`TestInstallShapeContract` (i) and (iv)); `scripts/universetest/local_release_test.go`; `shared/hookcore/dual_target_integration_test.go:128,164-180` |
| K12 live tests | — | — | — | ★ 20 shipped-layout lines (`live_system_install_test.go`, `live_shipped_plugins_test.go`, FEOV `livecli/crossclient_cli_test.go:224,237,266`, gray-area `live_agy_wake_test.go:226`) / 126 probe-plugin fixture lines in 7 files |
| K13 plans, research | 125 lines in 26 plans + 38 in 16 research files: historical, not edited (`plans/README.md`) | | | |

Every reader of the hooks.json command shapes is accounted for:

- `scripts/fetchbingen`
- prosthetic-conscience `hookinvocation`
- FEOV `releasegate/fuzz/hookinvocation_test.go`
- FEOV `hookgraph_test.go`
- the CI guard gate `hooks.yml:2028`

The FEOV `hookprovenance`/`binariesIn` reader named in older plans no longer exists (`git ls-files | grep -i hookprovenance` → nothing).

Totals: **~100 non-test lines that name the folder** (34 K1, 12+4 K2, 4 K3, 10 K4, 7 K5, 1 K7, 3 K8 prose, 16 code lines in skills plus requirements.json in K9, and the layout files). In addition: **42 generated lines**, **178 test lines** and **146 live-test lines**.

### III.0b Independent part: sleeper-service's `bin/.gitkeep` (every option)

**[DELETE] `plugins/sleeper-service/bin/.gitkeep`.**

- sleeper-service ships no binaries. Its `bin/` puts an empty directory on PATH and fails `--strict` for nothing.
- `fetchbingen`'s `.gitkeep` rule (`main.go:115`) runs only over plugins with a `tools/cmd` directory (`targets`, `main.go:143`), so nothing else changes.
- Census (run): `git grep -n 'sleeper-service' -- scripts .github plugins/sleeper-service ':!*.md' | grep -iE 'bin|gitkeep'` returns nothing. `git grep -n gitkeep -- ':!plans' ':!research' ':!run-archive'`: every reader is scoped to plugins with `tools/cmd` (`fetchbingen` `targets`; `installshape` `p.hasBinaries()`, `contract_test.go:299,309`) or is a test fixture.
- This part ships alone, first, whatever the fork.

### III.A Option A: keep `bin/` and accept exactly one warning

| Tag | File | Change |
|---|---|---|
| [MODIFY] | `scripts/pluginparity/harness_load_test.go:349-353` | Each `validate --strict` call goes through one helper. It passes on exit 0. On exit 1 it passes only when the validator printed exactly one warning, and that warning is the `bin:` claude.ai line, for a plugin whose binaries are listed in `fetchbingen`'s plugin set. Any other warning fails, and so does a second warning or a changed wording, naming the text it could not account for. The miss is loud by construction: an unrecognised result is never excused. If Q5 finds a structured output, the helper reads that field instead of the prose line. The marketplace-level `validate --strict <repo>` call goes through the same helper. |
| [MODIFY] | `scripts/installshape/clients.json` | `claude.version` → the current client (≥ 2.1.336), so a pull request sees the warning the nightly sees. The install-shape contract runs on the new pin. |
| [MODIFY] | `.gitignore:39-47`, `plugins/*/bin/.gitkeep` text, `fetchbingen/main.go:113-114` | Add one present-tense sentence: claude.ai and Cowork do not install a plugin with `bin/`, and this repository ships through Claude Code and Antigravity. |
| [MODIFY] | `plans/tool-resolution.md` | No edit. It is a historical plan. Its `:43` "NOT observed here" is contradicted by §II.2, and the PR body says so. |

Consumer census (run): `git grep -nE 'plugin.{0,6}validate' -- scripts .github docs plugins ':!*.md'`. Claude strict callers: `harness_load_test.go:349` (the marketplace root; exits 0 on main, measured; routed through the helper anyway so a future root warning is judged the same way), `:352` (per plugin; changed), `:412` (`runMustFail` on a deliberately broken copy; unaffected). `:466` and `:536` are `agy plugin validate --strict --json` (no `bin` warning; unaffected). The rest are comments.

A carries nothing else. The B rows stay correct under A because Claude's PATH injection is what they rely on, and that injection is observed.

### III.B Option B: `libexec/`, run by path everywhere

**Name.**

- `git grep -n libexec -- ':!run-archive'` returns nothing, so the name is unused.
- The published example `scripts/` already means something else here twice: the repo's dev tooling (AGENTS.md: "Nothing in it ships"), and FEOV's `skills/research-protocol/scripts/`.
- `libexec/` sits at the same depth as `bin/`, so the grandparent rule (§II.1) holds without change.

**No compatibility path.** No alias folder, no second lookup of `bin/`, no symlink. The PF pattern's bare leg is removed, not kept beside a path.

Tasks, in order. Each links to the risk it mitigates (§IV).

- **B0. Live probe first (R1, R2).** Extend the asymmetry table with two rows and their paired live tests, both harnesses:
  - `plugin-bin-on-path`: does a probe plugin's `bin/x` resolve by bare name in the agent shell, and does `libexec/x`? (Q1)
  - `skill-body-root-substitution`: does agy substitute any root token in a skill body? (Q2, and Q4 for Claude frontmatter and preloaded skills)

  The table lives in `shared/hookcore/asymmetry_table_test.go`, and every row needs `RelyingOn` paths. **If agy substitutes nothing, the human rules on B's agy leg (below) before B1.**
- **B1. The layout.**
  - [DELETE] `plugins/*/bin/.gitkeep` ×4.
  - [MODIFY] `.gitignore:39-49` → `plugins/*/libexec/`, with the reason (run by path; claude.ai refuses `bin/`). No `.gitkeep`: nothing needs the folder to exist at enable time, because `fetch-bin.sh` creates it.
  - [MODIFY] `fetchbingen/main.go:113-116`: delete the `.gitkeep` rule. Its reason is gone.
  - The other `.gitkeep` readers go with it: `doctor/main.go:624` (comment), `doctor/{dance,fetchbin_contract,run}_test.go`, `installshape/contract_test.go:475`, `stage_test.go:38`, `dual_target_integration_test.go:178`, `live_system_install_test.go:102`, and the `fetch-bin.sh:5` header (`git grep -n gitkeep -- ':!plans' ':!research' ':!run-archive'`).
- **B2. The installers.**
  - [MODIFY] `scripts/fetchbingen/fetch-bin.sh` (10 lines), then regenerate the 3 copies.
  - [MODIFY] `doctor/main.go:351,783,865,868`, and rename the concept `EMPTY-BIN WINDOW` (`:609-635`, `builtfrom.go:5`; grep `empty[- ]bin`).
  - [MODIFY] `fetchbingen/main.go:199,292` (guard detectors).
- **B3. The hook commands.**
  - [MODIFY] the 32 hooks.json lines (K1): `${CLAUDE_PLUGIN_ROOT}/libexec/<name>` and `"$R/libexec/<name>"`.
  - [MODIFY] the CI guard `hooks.yml:2028`. It matches `'${CLAUDE_PLUGIN_ROOT}/bin/'` and is **silent after a rename** (R4), so it must match the new form AND fail if zero commands matched.
  - [MODIFY] `hooks.yml:1489-1533` (the fixture plugin).
- **B4. Skills (on both harnesses).**
  - Each PF row and each bare-only skill line runs the binary through one root chosen by HARNESS, not by existence. This is not a fallback, because the shell evaluates the unsubstituted token to empty only on agy:

    ```sh
    R="${CLAUDE_PLUGIN_ROOT}"; [ -n "$R" ] || R="$HOME/.gemini/config/plugins/<p>"; "$R/libexec/<name>" …
    ```

    `doctor/SKILL.md:9` already ends its chain at that agy root. On Claude the token is substituted (I.2.4). On agy it expands empty and the agy root applies.
  - The no-existence-probe shape stops a box with both harnesses from running the OTHER harness's copy when one is missing (R3). Whether this two-root line is acceptable, or B waits for an agy substitution, is the fork B0 decides.
  - Rows:
    - FEOV `research/SKILL.md:22,36,41,47,58`
    - gray-area `audit-*` (4), `audit-checkpoint:27` (bootstrap target)
    - `elicitation-testing:24-27`
    - `restart-recovery:11,22,27,45,60,89`
    - `telepathy/SKILL.md` (26 lines, one alias defined once at the top and used below)
    - prosthetic-conscience `doctor/SKILL.md:8,9,10`
  - Frontmatter `description:` lines (`restart-recovery:3`, `telepathy:3`) name the act, not a command (Q4).
- **B5. Runtime text.**
  - Every B row in S4 and S5 prints the path of the binary to run:
    - its own `os.Executable()` for self-references (telepathy's read verbs, `setup/run.go`);
    - the sibling beside its own executable for cross-references (`gray-area-capture` → `telepathy`; FEOV refusals → `feov-migrate`; `runlive/infer.go` → `feov-record`).
  - This goes through one helper per module, so tests inject a fixed path and the goldens stay stable.
  - **`telecli/send.go:144,147`** prints the sender's own executable path in the reply line. It is the same host, so the path runs on either harness.
  - Refusal prose "installed in its bin/" (`read.go:253,427`, `store.go:91`) → `libexec/`.
  - R rows stay basenames by design (`cli/root.go:50-55`).
  - `record/recordroot.go:63-65` becomes true as written.
- **B6. gray-area agy.**
  - [MODIFY] `telecli/root.go:103` → `…/gray-area/libexec/telepathy`; help `agyprovision.go:41`; regenerate `help-agy-provision.golden`.
  - The drop-in's `ExecStartPost=-` prefix makes a missing path silent (R5). So `telepathy agents` (which already reports agy mail state) reports a drop-in whose ExecStartPost path does not exist, and names `telepathy agy-provision` by its path.
- **B7. Dev tooling.**
  - `scripts/universe.sh:513,671,687,688,697,760,763`. `hermetic_path :424-458` no longer has plugin dirs to strip, and its block is deleted with a one-line reason in the commit.
  - `scripts/bootstrap-plugins.sh:91,94,100`.
  - `scripts/installshape` (`stage_test.go:38` and the contract's (i) and (iv) wording).
- **B8. Docs.**
  - Shipped READMEs: S8 B rows, and K9 prose.
  - `requirements.json` comments (K9).
  - `AGENTS.md:72,74`: dev agents reach telepathy through the `gray-area:telepathy` skill, whose body is substituted, because a repository instruction cannot name a versioned cache path.
  - `README.md:71,129-137`, `docs/local-development.md:98,106,193,210,338`, `docs/setup-script.md:43,45,178`.
  - Human-terminal rows name the install path per harness.
- **B9. Tests.**
  - The ★ rows of K11 and K12.
  - `dual_target_integration_test.go:164-180` `assertCleanPluginsBin` reads `plugins/*/bin`, which would return empty and **pass silently** after a rename (R4). It must read `libexec` and fail when the pattern matches no directory.
  - Live-probe fixtures (126 lines) keep their own folder. They are a probe plugin, not ours.
- **B10. Release.**
  - One release of all three binary-carrying plugins together, as the human's call. B changes hook command shapes, so the release fuzz on the PR head is required (§V).

Contracts changed, with their consumer census:

- **The hooks.json command shape.** Readers: the K1 checker, the five tests above, and the CI guard. Re-run: `git grep -nE 'PLUGIN_ROOT\}/bin|\$R/bin' -- '*.go' '*.yml' '*.json' '*.sh'` must return nothing.
- **The `AgyTelepathy` path.** Readers: `agyprovision.go:79,84`, `root.go:130` (`wakeVerbMissing`), the golden, `live_agy_wake_test.go`.
- **The install folder.** Readers: K2, K3, K4, the doctor tests, `installshape`.

### III.C Option C: ship no `bin/`, keep installing into it (rejected)

What C would change:

- Delete the four `.gitkeep` files and the `fetchbingen` rule.
- `fetch-bin.sh` creates `bin/` at the first hook.

Why it is rejected:

- It passes the validator because the validator keys on files (II.5), not because the plugin follows the published advice (I.2.3).
- The docs' wording ("has this directory") is broader than the validator's check. Whether claude.ai or Cowork notices a `bin/` created at runtime is unknown (Q6).
- It brings back the defect `f3d819375` fixed: a `bin/` absent at enable time is not injected (Q3).

## IV. Risk & Mitigation

Graded likelihood × impact × cost to mitigate.

| Id | Risk | Grade | Mitigation (task) |
|---|---|---|---|
| R1 | B takes every binary off agy's PATH and agy has no substitution, so every agy skill call fails with "command not found" | high × high × med | B0 probes it first; B4's harness-chosen root names agy's fixed install path |
| R2 | A harness fact this plan cites from the repo's own record (agy 1.3.2 PATH exposure; Claude frontmatter substitution) is wrong | med × med × low | B0's live rows; the AGENTS.md rule "test negative harness assumptions" on both harnesses |
| R3 | On a box with both harnesses, an existence-probing fallback runs the other harness's copy (another version) | med × med × low | B4 chooses the root by harness, never by `[ -x ]` |
| R4 | A check keyed on the old literal passes silently after the rename (`hooks.yml:2028` case pattern; `assertCleanPluginsBin` reading an empty `plugins/*/bin`) | high × med × low | B3, B9: each check fails on zero matches |
| R5 | **The agy systemd drop-in** holds `~/.gemini/config/plugins/gray-area/bin/telepathy` behind `ExecStartPost=-`. After B, agy-wake is silently off until a human re-runs `telepathy agy-provision` | high × med × low | B6: `telepathy agents` reports a dangling ExecStartPost path and names the remedy; the release notes name the re-run |
| R6 | **Hook self-heal across the boundary on agy.** The OLD `sc-doctor -fix` (with `bin` compiled in, `doctor/main.go:918-951`) reinstalls the new plugin, probes `<root>/bin`, finds nothing, and downloads into a stray `bin/` (`:769`). The new hooks never read that `bin/`, and it would trip claude.ai's check if the dir were ever uploaded. | med × low × low | Release notes: the first `-fix` after the release is run twice, or `/plugin update` first. `sc-doctor` (new) reports a stray `bin/` under an agy plugin root and removes it under `-fix` |
| R7 | **Claude's installed caches.** The new version gets a fresh cache dir (II.2) with no `libexec/`, and its hooks' guards fall to `fetch-bin.sh hook <Event>` and fetch, exactly the documented empty-root path (`plans/hook-binary-self-heal.md`). A pre-rename doctor prints a false "EMPTY-BIN WINDOW" for the new dir (`doctor/main.go:635`). | high × low × none | None beyond B2's rename; the window heals on first hook. Old version dirs are untouched. |
| R8 | **The release job** names assets only, so nothing breaks there. But a release whose `hooks.json` says `libexec/` with binaries built from a tree that still says `bin/` would mis-install | low × high × low | B10: one release of the three plugins from one commit; `versionguard` plus the `marketplacegen` gate; release fuzz green on the PR head |
| R9 | Runtime-text goldens (19 files) churn and hide a semantic loss | med × low × low | B5's injected path; AGENTS.md's read-every-changed-golden-line rule |
| R10 | A: the excused warning hides a second, new `bin` problem | low × low × low | III.A: exactly one warning, exact text; anything else fails |
| R11 | A: claude.ai or Cowork distribution is wanted later and the cost of B has grown | low × med × — | This census and its commands are the starting point; re-run them |

## V. Verification Plan

Before any FEOV test: `unset $(env | grep -o '^FEOV_[A-Z_]*')`, and set `GOTOOLCHAIN=local`.

**Every option:**

1. `claude plugin validate --strict plugins/sleeper-service; echo $?` → `0` after III.0b. Re-armed by any file under `plugins/sleeper-service/`.
2. `go -C scripts test -count=1 -run TestClaudeLoadsMarketplaceAndAllFourPlugins ./pluginparity/` → `ok` on Claude Code ≥ 2.1.336. Re-armed by the validator client version, `clients.json`, and any plugin tree.
3. `go -C scripts run ./check` → zero failures (read the FAIL count, not the exit code). Re-armed by any tracked change.
4. On the PR's final head: CI `scripts` green on the new pin. After merge, the next scheduled `hooks` run (`gh run list --workflow hooks.yml --event schedule --limit 1`) green in its `scripts` job.

**A only:**

5. A deliberately broken scratch plugin (`~/.claude/scratch/plugin-bin-plan/probe/`, a skill missing its `name:`) passed through the helper → the test fails, naming that warning. A `bin/` warning with altered text (a fake validator on PATH in a scratch HOME printing a different line) → fails. This shows the excuse is exactly one line.

**B only:**

6. B0: `HOOKCORE_LIVE=1 go -C shared/hookcore test -count=1 -run 'TestLiveAsymmetries/(plugin-bin-on-path|skill-body-root-substitution)' .` (subtest naming read from `TestLiveAsymmetries`, `asymmetry_table_test.go:519`, at task time) and `go -C shared/hookcore test -count=1 -run TestAsymmetryTableIntegrity .`. It records both answers before B1.
7. The census re-run gives zero dependents:

   ```sh
   git grep -nE 'PLUGIN_ROOT\}/bin|\$R/bin|config/plugins/[^/ ]+/bin|"bin", ' -- ':!plans' ':!research' ':!run-archive'
   ```

   It must return nothing except non-plugin `bin` (reviewed line by line). Census 1's S1, S4, S5 and S8 commands then show no B or PF row.
8. `for p in prosthetic-conscience frank-exchange-of-views gray-area sleeper-service; do claude plugin validate --strict plugins/$p; echo "$p $?"; done` → all `0`.
9. Generated carriers: `go -C scripts run ./fetchbingen -check`, `go -C scripts run ./agentgen -check` → clean. Then `UPDATE_GOLDENS=1 go test -count=1` for gray-area telecli and FEOV difftest, and read every changed line.
10. **The release fuzz** on the PR's final head: the four `release-fuzz` parts and `release-fuzz-tally` green. B changes hook command shapes, so a skipped fuzz step means the path filter missed the change. Not run locally.
11. **Live harness tests** (AGENTS.md: required after changing a plugin's root `hooks.json` or `telepathy agy-provision`/`agy-wake`; run by the implementer, not by this plan):

    ```sh
    unset $(env | grep -o '^FEOV_[A-Z_]*')
    HOOKCORE_LIVE=1 go -C shared/hookcore test -count=1 -run 'TestLiveShippedAntigravity|TestLiveAntigravity' .
    HOOKCORE_LIVE=1 go -C shared/hookcore test -count=1 -run 'TestLiveClaudeContract|TestLiveShippedClaude' .
    HOOKCORE_LIVE=1 go -C plugins/gray-area/tools test -count=1 -run TestLiveAntigravityMailboxWake ./cmd/telepathy
    ```

    `TestLiveSystemInstall*` and the FEOV `livecli` cross-client test carry the shipped layout (K12).
12. **Driveable check on real data:**
    - `scripts/universe.sh build`, then prove the universe carries the change. `grep -rn 'libexec' "$WORKDIR.marketplace/plugins/gray-area/.claude-plugin/hooks.json"` must hit, and `ls "$WORKDIR.marketplace/plugins/"*/bin` must find nothing.
    - Then one `--smoke` run: the seats' `feov-record` calls land, `gray-area-capture` captures, and `telepathy search <run id>` (run by its libexec path) finds the run.
    - On this box's real agy install after the release: `sc-doctor -fix`, then `ls ~/.gemini/config/plugins/gray-area/` shows `libexec/` and no `bin/`; `telepathy agy-provision` re-run; `systemctl --user cat <daemon>` shows the libexec path.

**Auditor gate:** `/prosthetic-conscience:plan-audit plans/plugin-bin-folder.md` on the option the human picks. The census commands above are what the auditor re-runs.
