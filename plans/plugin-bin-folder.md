# The plugin binary folder: move binaries out of `bin/` and run every one by path (#1992)

> STATUS: ruled 2026-12-05 — gblock ruled option B (§I.3). Not started. The auditor gate runs on this
> amended plan before L2. Line numbers are against `origin/main` at `888c01fbf` unless a line says
> otherwise. Every census command in §III.0 runs from the repository root of a checkout at that commit.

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

### I.3 The decision (ruled 2026-12-05: option B)

gblock ruled option B on 2026-12-05. The plugins must be installable through claude.ai and Cowork, so the
binaries leave `bin/` and every caller runs them by path, on both harnesses. There is no compatibility
path: no alias folder, no second lookup of `bin/`, no symlink, no bare-name fallback.

| | Option | Status |
|---|---|---|
| **B** | Move the binaries to `libexec/` (§III.B, Name) and run every one by path on both harnesses | **Chosen** |
| A | Keep `bin/`; `pluginparity` accepts exactly the one `bin` warning | Rejected: claude.ai and Cowork refuse any plugin with files in `bin/` (I.2.2, I.2.3), and installing there is a goal |
| C | Ship no `bin/`, create it at runtime | Rejected: it passes the validator only because the validator keys on files (II.5), against the published "has this directory" wording; and a `bin/` absent at enable time is not injected (`f3d819375`) |

### I.4 Success criteria

- `claude plugin validate --strict plugins/<p>` exits 0 for all four plugins on Claude Code ≥ 2.1.336.
- `go -C scripts test -count=1 -run TestClaudeLoadsMarketplaceAndAllFourPlugins ./pluginparity/` passes on Claude Code ≥ 2.1.336, locally and on the next scheduled `hooks` run.
- `clients.json` pins a client ≥ 2.1.336, so a pull request sees what the nightly sees.
- Zero tracked or generated references to `<plugin>/bin` remain outside `plans/`, `research/` and live-probe fixtures, by the census commands in §III.0 and §V.
- Zero bare-name instructions to run a shipped binary remain in shipped skills, runtime text or shipped docs, by the same commands.
- The live tests in §V pass on both harnesses, including the three probe rows.

### I.5 Value case

- B makes the plugins installable through claude.ai and Cowork, which the ruling sets as a goal.
- It also turns an ambient resolution, where PATH decides which binary runs (`scripts/universe.sh:425-443` records a seat's bare call reaching a host-cache binary of another epoch), into a path handed to the caller. A stray bare `feov-record` then fails loudly instead of reaching whichever copy is on PATH.
- Installable is not the same as working there: whether claude.ai or Cowork runs a plugin's hooks, and whether `fetch-bin.sh` can reach the release assets from there, is unmeasured (Q7).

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

The three probe rows are paired live tests in `shared/hookcore/asymmetry_table_test.go`, run on Claude Code
2.1.337 and agy 1.5.25 (PR #1996). Each installs its probe plugin through the harness's own install
command: a local directory marketplace on Claude Code, which runs the plugin in place from its source
directory, and `agy plugin install` on Antigravity, which copies it to `~/.gemini/config/plugins/<p>`.
A Claude install from a git marketplace into the versioned cache, the shipped route, is not exercised:
that substitution there yields the cache path rests on the published docs (I.2.4) and on the in-place
measurement, and §V 12 checks it on a real install.

| Fact | Claude Code | Antigravity (agy) | Status |
|---|---|---|---|
| Plugin `bin/` on the agent shell's PATH | Yes: `<root>/bin/probe-a` resolves by bare name | Yes: `~/.gemini/config/plugins/<p>/bin` is a PATH entry of run_command | **Measured**, row `plugin-bin-on-path` |
| `scripts/` or `libexec/` on PATH | No | No | **Measured**, same row |
| Root tokens substituted in a skill body | `${CLAUDE_PLUGIN_ROOT}` → plugin root; `${CLAUDE_PLUGIN_DATA}` → `~/.claude/plugins/data/<p>-<marketplace>`; `${CLAUDE_SKILL_DIR}` → `<root>/skills/<skill>`. `${PLUGIN_ROOT}`, `${PLUGIN_DATA}`, `${extensionPath}` stay literal | None of the six. The model opens `~/.gemini/config/plugins/<p>/skills/<skill>/SKILL.md` with a tool call, so it reads the raw file; `"${CLAUDE_PLUGIN_ROOT}/scripts/probe.sh"` expands to `/scripts/probe.sh` and does not run | **Measured**, row `skill-body-root-substitution` |
| Root tokens in an agent body, and in a skill preloaded through `skills:` | Agent body: `${CLAUDE_PLUGIN_ROOT}` and `${CLAUDE_PLUGIN_DATA}` (`${CLAUDE_SKILL_DIR}` literal). Preloaded skill: all three | None in an agent body run by `agy -p --agent`, nor in the skill `skills:` names. In both runs the agent read that skill by `cat`-ing its SKILL.md install path (observed, not asserted) | **Measured**, row `agent-body-root-substitution` |
| Plugin variables in the Bash tool's environment | No (I.2.4) | No `PLUGIN_ROOT` in run_command (row `plugin-root-inheritance-precedence`) | Published / repo row |
| Hook processes get the root | `CLAUDE_PLUGIN_ROOT` | `PLUGIN_ROOT`, and cwd = plugin dir (row `hook-plugin-root-env`) | Repo rows, live-tested |
| Install location | `~/.claude/plugins/cache/<marketplace>/<p>/<version>/`, a fresh directory per version. A directory marketplace runs its plugin in place from the source directory (observed in the rows) | `~/.gemini/config/plugins/<p>/`, written by `agy plugin install` (observed in the rows) | |
| `bin/` injected at enable time or at session start | `f3d819375` says enable time; unproven | — | Q3; moot under B |

### II.3 Which callers the substitution reaches

| Caller class | Reached? | Census rows |
|---|---|---|
| Hand-authored skill bodies on Claude | **Yes** (measured) | PF rows (10) and the bare-only gray-area skills (37 lines) |
| Agent definition bodies on Claude (`agents/`, `agents-claude/`) | **Yes** for the root and data tokens (measured). No agent body calls a binary: the 820 `feov-record` lines are the inlined manual (R), usage text rendered from the binary's own basename | §III.0 S2 |
| Skills preloaded into a subagent through `skills:` on Claude | **Yes** (measured) | — |
| Skill `description:` frontmatter (`restart-recovery/SKILL.md:3`, `telepathy/SKILL.md:3`) | Not measured. Moot: under B a description names the act, never a command (B4) | — |
| FEOV seats dispatched by `debate.js` / `debate.py` | Not needed. The seat prompt carries `"${binDir}/feov-record"` (`debate.js:332,334`; `debate.py:114-115,172`), and setup prints `binDir` | D rows (6) |
| Runtime text a binary prints (refusals, hook `systemMessage`, help, the `telepathy send` reply line delivered into another session) | **No.** Nothing substitutes program output | 28 B rows (S5) + 14 B rows (S4) |
| Antigravity skill and agent bodies | **No** (measured) | Every PF row runs its bare leg on agy today |
| Repository instructions (`AGENTS.md:72`, imported by `CLAUDE.md`) | **No.** These are not plugin content | 1 row |
| Human-terminal docs (READMEs) | **No.** A human's shell never had a plugin's `bin/` on PATH | 23 + 13 rows |

### II.4 Open questions

Answered by the probe rows (II.2):

- **Q1. Does agy's PATH exposure key on the folder name `bin`?** Yes, on both harnesses: `bin/` resolves, `scripts/` and `libexec/` do not. Under B no shipped binary is on PATH anywhere, so every bare-name caller on both harnesses moves to a path.
- **Q2. Does agy substitute any root token in a skill body?** No. None of `${CLAUDE_PLUGIN_ROOT}`, `${CLAUDE_PLUGIN_DATA}`, `${CLAUDE_SKILL_DIR}`, `${PLUGIN_ROOT}`, `${PLUGIN_DATA}`, `${extensionPath}`. B's agy leg names the install root literally (§III.B, The path on each harness).
- **Q4. Does Claude substitute `${CLAUDE_PLUGIN_ROOT}` in an agent body and in a preloaded skill?** Yes to both. Frontmatter was not measured and B makes it moot.

Moot under B:

- **Q3** (enable-time vs session-start injection of `bin/`) mattered only to C.
- **Q5** (a machine-readable `claude plugin validate`) mattered only to A's one-warning excuse. Under B the validator must exit 0, which needs no parsing.
- **Q6** (re-inspection of a plugin after install) mattered only to C's runtime `bin/`. Under B, `fetch-bin.sh` creates `libexec/`, which the refusal does not name.

Still open:

- **Q7. Does a plugin installed through claude.ai or Cowork run its hooks, and can `fetch-bin.sh` reach the GitHub release assets from there?** The ruling's goal is that the plugins install there. Whether they then work there (skills that call binaries need the hooks to have fetched them) is not published and was not measured. It does not block B; it decides whether B alone makes the plugins useful on those surfaces.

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

### III.0 Consumer census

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

### III.0b Independent part: sleeper-service's `bin/.gitkeep` (L0)

**[DELETE] `plugins/sleeper-service/bin/.gitkeep`.**

- sleeper-service ships no binaries. Its `bin/` puts an empty directory on PATH and fails `--strict` for nothing.
- `fetchbingen`'s `.gitkeep` rule (`main.go:115`) runs only over plugins with a `tools/cmd` directory (`targets`, `main.go:143`), so nothing else changes.
- Census (run): `git grep -n 'sleeper-service' -- scripts .github plugins/sleeper-service ':!*.md' | grep -iE 'bin|gitkeep'` returns nothing. `git grep -n gitkeep -- ':!plans' ':!research' ':!run-archive'`: every reader is scoped to plugins with `tools/cmd` (`fetchbingen` `targets`; `installshape` `p.hasBinaries()`, `contract_test.go:299,309`) or is a test fixture.
- This part ships alone, first (L0).

### III.B The design: `libexec/`, run by path everywhere

#### Name

**`libexec/`.**

- The published advice (I.2.3) gives `scripts/` as an example ("such as `scripts/`"), not a requirement. The validator accepts `libexec/` (II.5). Row `plugin-bin-on-path` shows the two names behave the same on both harnesses: neither is on PATH.
- `scripts/` already means two things here, and both would collide:
  - The repository's dev tooling, which never ships (AGENTS.md). `repotree.Root` (`plugins/frank-exchange-of-views/tools/internal/repotree/repotree.go:45`) finds the repository root as the first directory up that holds both `plugins/` and `scripts/`. A plugin root has no `plugins/`, so it would not mis-resolve, but the word would carry both meanings in the one function's world.
  - FEOV's `skills/research-protocol/scripts/` (`debate.js`, `debate.py`). A git pathspec `*` crosses `/`, so `git ls-files 'plugins/*/scripts/*'` already returns those two files (run while amending this plan, against `origin/main` at `73afed4fb`). A census, gate or attribute rule written for top-level binaries under that name would sweep the debate engine in with them.
- Census, at `73afed4fb`: `git ls-tree -r --name-only origin/main | grep -E '^plugins/[^/]+/(scripts|libexec)/'` and `git grep -n libexec origin/main -- ':!run-archive'` both return nothing.
- `libexec` conventionally names programs that other programs run by path, which is what these become.
- It sits at the same depth as `bin/`, so the grandparent rule (§II.1) holds unchanged.

#### The path on each harness

A skill line that runs a binary picks its root by HARNESS, never by existence:

```sh
R="${CLAUDE_PLUGIN_ROOT}"; [ -n "$R" ] || R="$HOME/.gemini/config/plugins/<p>"; "$R/libexec/<name>" …
```

- On Claude the token arrives substituted (`skill-body-root-substitution`), so `R` is the plugin root and the agy literal is never read.
- On agy the token arrives literally, and the shell expands it to empty: in row `skill-body-root-substitution` the agy model ran `"${CLAUDE_PLUGIN_ROOT}/scripts/probe.sh"` as written and the script did not run. The fixed install root applies; `agy plugin install` writes exactly there (II.2).
- The line selects on whether the harness substituted the token, which on every measured route is the same as which harness loaded the skill. Not choosing by `[ -x ]` stops a box with both harnesses from running the other harness's copy when one copy is missing (R3). One route breaks the equivalence: a Claude session that reads a SKILL.md raw (a Read or `cat` of the file instead of loading the skill) sees the token unsubstituted and takes the agy root (R3, residual).
- Rejected spellings:
  - `${PLUGIN_ROOT}`: agy does not substitute it, and run_command does not set it.
  - A path relative to the SKILL.md the agy model opened: it depends on the model computing a path, and nothing refuses a wrong one.
  - A bare-name leg: it is the compatibility path the ruling forbids, and nothing would resolve it (row `plugin-bin-on-path`).

`doctor/SKILL.md:9` already ends its chain at that agy root.

**For approval with this plan.** The earlier draft reserved B's agy leg for a separate ruling if agy
substituted nothing, and it substitutes nothing. This two-root line, with the agy install root spelled
literally, is the design proposed for that ruling; approving the amended plan approves it.

#### Landing order

Each unit links to the risks it mitigates (§IV).

**L0. Independent, lands first.**

- III.0b: delete `plugins/sleeper-service/bin/.gitkeep`. sleeper-service is sourced from `main` by the marketplace (`./plugins/sleeper-service`), so this reaches consumers on merge with no release.
- B0, done: the three probe rows (PR #1996) answer Q1, Q2 and Q4 (R1, R2).

**L1. Runtime text by path, before the move (B5, part of B6).** This is correct under `bin/` as well: a binary that prints its own executable's path, or a sibling's beside it, names the right file in either layout. Landing it first shrinks L2.

- Every B row in S4 and S5 prints the path of the binary to run:
  - its own `os.Executable()` for self-references (telepathy's read verbs, `setup/run.go`);
  - the sibling beside its own executable for cross-references (`gray-area-capture` → `telepathy`; FEOV refusals → `feov-migrate`; `runlive/infer.go` → `feov-record`).
- One helper per module does this, so tests inject a fixed path and goldens stay stable (R9).
- **`telecli/send.go:144,147`** prints the sender's executable path in the reply line. It is the same host, so the path runs on either harness.
- R rows stay basenames by design (`cli/root.go:50-55`). `record/recordroot.go:63-65` becomes true as written.
- `telepathy agents` (which already reports agy mail state) reports a drop-in whose `ExecStartPost` path does not exist, and names `telepathy agy-provision` by its path (R5).

**L2. The move, one pull request (B1–B4, the rest of B6, B7–B9, the client pin).** The hooks.json command shape, the folder `fetch-bin.sh` and `sc-doctor` install into, the skills' paths, the CI guard and the tests must name the same folder at every commit. A boundary inside L2 leaves `main` with hooks that point at a folder nothing installs into.

- **B1. The layout.**
  - [DELETE] the three remaining `plugins/*/bin/.gitkeep`.
  - [MODIFY] `.gitignore:39-49` → `plugins/*/libexec/`, with the reason: run by path; claude.ai and Cowork refuse a plugin with files in `bin/`. No `.gitkeep`: `fetch-bin.sh` creates the folder, and nothing needs it at enable time.
  - [MODIFY] `fetchbingen/main.go:113-116`: delete the `.gitkeep` rule.
  - The other `.gitkeep` readers go with it (`git grep -n gitkeep -- ':!plans' ':!research' ':!run-archive'`): `doctor/main.go:624` (comment), `doctor/{dance,fetchbin_contract,run}_test.go`, `installshape/contract_test.go:475`, `stage_test.go:38`, `dual_target_integration_test.go:178`, `live_system_install_test.go:102`, and the `fetch-bin.sh:5` header.
- **B2. The installers.**
  - [MODIFY] `scripts/fetchbingen/fetch-bin.sh` (10 lines), then regenerate the 3 copies.
  - [MODIFY] `doctor/main.go:351,783,865,868`. Rename the concept `EMPTY-BIN WINDOW` (`:609-635`, `builtfrom.go:5`; grep `empty[- ]bin`) to the new folder's name.
  - [MODIFY] `sc-doctor` reports a stray `bin/` under one of this suite's plugin roots (the marketplace manifest names it) and removes it under `-fix` (R6): never through a symlink, and never one holding the program the daemon's drop-in runs, whose remedy it prints (R5). The drop-in's location and format move to `shared/agydaemon`, read by telepathy and the doctor alike.
  - [MODIFY] `fetchbingen/main.go:199,292` (guard detectors).
- **B3. The hook commands.**
  - [MODIFY] the 32 hooks.json lines (K1): `${CLAUDE_PLUGIN_ROOT}/libexec/<name>` and `"$R/libexec/<name>"`.
  - [MODIFY] the CI guard `hooks.yml:2028`. Its case pattern `*'${CLAUDE_PLUGIN_ROOT}/bin/'*` is **silent after a rename** (R4): no command matches, so the stderr-warning check is skipped. It must match the new form AND fail when zero commands matched.
  - [MODIFY] `hooks.yml:1489-1533` (the fixture plugin).
- **B4. Skills, on both harnesses.** Each PF row and each bare-only skill line runs the binary through the harness-chosen root above.
  - FEOV `research/SKILL.md:22,36,41,47,58`
  - gray-area `audit-*` (4), `audit-checkpoint:27` (bootstrap target)
  - `elicitation-testing:24-27`
  - `restart-recovery:11,22,27,45,60,89`
  - `telepathy/SKILL.md` (26 lines; the root is set once at the top and used below)
  - prosthetic-conscience `doctor/SKILL.md:8,9,10`
  - Frontmatter `description:` lines (`restart-recovery:3`, `telepathy:3`) name the act, not a command.
- **B6. gray-area agy (rest).** [MODIFY] `telecli/root.go:103` → `…/gray-area/libexec/telepathy`; help `agyprovision.go:41`; regenerate `help-agy-provision.golden`.
- **B7. Dev tooling.**
  - `scripts/universe.sh:513,671,687,688,697,760,763`. `hermetic_path :424-458` is kept: host caches at pre-move versions still put a plugin `bin/` on PATH until L3 and L4 reach them, and it keeps a third-party host plugin's `bin/` off the universe's PATH as well. L4 holds the re-decision.
  - `scripts/bootstrap-plugins.sh:91,94,100`.
  - `scripts/installshape` (`stage_test.go:38` and the contract's (i) and (iv) wording).
  - [MODIFY] `scripts/installshape/clients.json`: `claude.version` → a client ≥ 2.1.336. It lands here, not earlier: before `bin/` is empty, the pinned client fails `pluginparity` on every pull request.
- **B8. Docs.**
  - Shipped READMEs: S8 B rows, and K9 prose. Human-terminal rows name the install path per harness.
  - `requirements.json` comments (K9).
  - `AGENTS.md:72,74`: dev agents reach telepathy through the `gray-area:telepathy` skill, whose body Claude substitutes, because a repository instruction cannot name a versioned cache path.
  - `README.md:71,129-137`, `docs/local-development.md:98,106,193,210,338`, `docs/setup-script.md:43,45,178`.
- **B9. Tests.**
  - The ★ rows of K11 and K12.
  - `dual_target_integration_test.go:164-180` `assertCleanPluginsBin` reads `plugins/*/bin`. After the move that glob matches nothing and the check **passes silently** (R4). It must read `libexec` and fail when the pattern matches no directory.
  - Live-probe fixtures (126 lines, and the three new rows) keep their own folders: they are probe plugins, not ours.

**L3. The release (B10), the human's call.** One release of prosthetic-conscience, frank-exchange-of-views and gray-area together, from one commit:

- L3 follows L2's merge promptly. Until it lands, the README's clone install, `docs/setup-script.md` and `scripts/bootstrap-plugins.sh` run `main`'s `libexec/` text against pre-move released binaries: the released `sc-doctor` looks in `bin/`, reports every binary missing, and `-fix` downloads into a stray `bin/`; the released telepathy's agy path is `bin/telepathy`. The hooks still run.

- The release PR changes each plugin's `version` in `plugin.json` and its `ref` in `.claude-plugin/marketplace.json` (`go -C scripts run ./marketplacegen`), and nothing else. ANNOTATED tags `<plugin>--v<version>` go on its merge commit.
- Why all three move: the marketplace pins each to its release tag, so a consumer gets `libexec/` hooks only with a tag. A plugin whose hooks.json says `libexec/` must download binaries built from the same commit, and the folder `sc-doctor`/`fetch-bin.sh` install into is part of the binary/text contract (R8). claude.ai and Cowork installability arrives at the tag, not at L2's merge.
- sleeper-service is never tagged; L0 already shipped its change.
- The open release PR #1982 (prosthetic-conscience 0.56.0, frank-exchange-of-views 1.76.0) carries no part of this change: it lands before L2 or is superseded by L3, the human's call.

**L4. Installed machines, after the release (operator steps, not code).**

- agy: run the new `sc-doctor -fix` (or `/plugin update` first, then `-fix`) so the reinstall lands `libexec/`. Remove a stray `bin/` an old `-fix` left (R6).
- agy: re-run `telepathy agy-provision` by its new path, so the systemd drop-in names `libexec/telepathy` (R5).
- Claude: nothing. The new version's cache directory has no `libexec/` until its first hook runs `fetch-bin.sh` (R7).
- After L4 reaches every install, decide whether `hermetic_path` (`scripts/universe.sh`) is still needed. L2 kept it because host caches at pre-move versions keep a plugin `bin/` on PATH until then; whether it should stay for third-party host plugins' `bin/` alone is the decision.

Contracts changed, with their consumer census:

- **The hooks.json command shape.** Readers: the K1 checker, the five tests in §III.0, and the CI guard. Re-run: `git grep -nE 'PLUGIN_ROOT\}/bin|\$R/bin' -- '*.go' '*.yml' '*.json' '*.sh'` must return nothing.
- **The `AgyTelepathy` path.** Readers: `agyprovision.go:79,84`, `root.go:130` (`wakeVerbMissing`), the golden, `live_agy_wake_test.go`.
- **The install folder.** Readers: K2, K3, K4, the doctor tests, `installshape`.

### III.C Rejected alternatives

- **A, keep `bin/`:** claude.ai and Cowork refuse a plugin with files in `bin/` (I.2.2, I.2.3), and the ruling makes installing there a goal.
- **C, create `bin/` at runtime:** passes the validator only because it keys on files (II.5), against the published "has this directory", and a `bin/` absent at enable time is not injected (`f3d819375`).

## IV. Risk & Mitigation

Graded likelihood × impact × cost to mitigate.

| Id | Risk | Grade | Mitigation (unit) |
|---|---|---|---|
| R1 | No binary is on PATH on either harness after B (row `plugin-bin-on-path`), and agy substitutes no root token (row `skill-body-root-substitution`). A skill line left bare fails with "command not found" on both | high × high × low | L2 B4: every line runs by the harness-chosen root; §V 6 censuses it, §V 10 and 11 run it live |
| R2 | A harness fact cited here changes in a later client | med × med × low | The three rows run with the live suite. The Claude and agy pins in `clients.json` move only with a live run |
| R3 | On a box with both harnesses, a skill line runs the other harness's copy (another version): by an existence-probing fallback, or, residually, when a Claude session reads a SKILL.md raw and the unsubstituted token sends it to the agy root | med × med × low | B4 selects on substitution, never on `[ -x ]`. Residual: the raw-read route is not prevented; on a Claude-only box it fails loudly (no agy root), and on a two-harness box it runs agy's installed copy |
| R4 | A check keyed on the old literal passes silently after the rename: `hooks.yml:2028`'s case pattern, `assertCleanPluginsBin` reading an empty `plugins/*/bin` | high × med × low | B3, B9: each check fails on zero matches |
| R5 | **The agy systemd drop-in** holds `~/.gemini/config/plugins/gray-area/bin/telepathy` behind `ExecStartPost=-`, written by `telepathy agy-provision`. After the release agy-wake is silently off until a human re-runs it | high × med × low | L1: `telepathy agents` reports a dangling ExecStartPost path and names the remedy; L4 re-runs it; the release notes name it |
| R6 | **The first `sc-doctor -fix` after the release, on agy.** The OLD binary (with `bin` compiled in, `doctor/main.go:918-951`) reinstalls the new plugin, probes `<root>/bin`, finds nothing, and downloads into a stray `bin/` (`:769`). The new hooks never read it, and it would trip claude.ai's check if the directory were ever uploaded | med × low × low | L2 B2: the new `sc-doctor` reports and removes a stray `bin/`; L4: `/plugin update` first, or `-fix` twice |
| R7 | **Claude's installed caches.** The new version gets a fresh cache dir with no `libexec/`; its hooks' guards fall to `fetch-bin.sh hook <Event>` and fetch, the documented empty-root path (`plans/hook-binary-self-heal.md`). A pre-rename doctor prints a false "EMPTY-BIN WINDOW" for the new dir (`doctor/main.go:635`) | high × low × none | B2's rename; the window heals on the first hook. Old version dirs are untouched |
| R8 | A release whose `hooks.json` says `libexec/`, with binaries or a `fetch-bin.sh` from a tree that still says `bin/`, mis-installs | low × high × low | L2 is one PR; L3 releases the three plugins from one commit; `versionguard` and the `marketplacegen` gate; release fuzz green on L2's head |
| R9 | Runtime-text goldens (19 files) churn and hide a semantic loss | med × low × low | L1's injected path; AGENTS.md's read-every-changed-golden-line rule |
| R10 | claude.ai or Cowork installs the plugins but does not run their hooks, or cannot reach the release assets, so skills that call binaries fail there (Q7) | unknown × med × med | Not mitigated by this plan. It is stated in the release notes, and measuring it on claude.ai and Cowork is the human's call |
| R11 | An agy run_command inherits a `CLAUDE_PLUGIN_ROOT` from its parent (agy launched from inside a Claude hook process), and B4's line takes the Claude root on agy | low × med × low | No shipped binary starts an agy turn: `git grep -nE '"agy"' -- 'plugins/*/tools/**/*.go' 'shared/**/*.go' ':!*_test.go'` finds only `agy agents` (FEOV `setup/run.go:661`) and `agy plugin install` (`doctor/agy_install.go`). Claude's Bash tool carries no plugin variables (I.2.4). Re-run that grep at L2 |

## V. Verification Plan

Before any test: `unset $(env | grep -o '^FEOV_[A-Z_]*')`, and set `GOTOOLCHAIN=local`.

1. The probe rows: `HOOKCORE_LIVE=1 go -C shared/hookcore test -count=1 -v -run 'TestLiveAsymmetries/(plugin-bin-on-path|skill-body-root-substitution|agent-body-root-substitution)$' .` → both halves PASS. Re-armed by the Claude or agy client version, and by `live_asymmetry_pluginroot_test.go`. Last run: PASS on Claude Code 2.1.337 and agy 1.5.25 (PR #1996).
2. `claude plugin validate --strict plugins/sleeper-service; echo $?` → `0` after L0. Re-armed by any file under `plugins/sleeper-service/`.
3. `go -C scripts test -count=1 -run TestClaudeLoadsMarketplaceAndAllFourPlugins ./pluginparity/` → `ok` on Claude Code ≥ 2.1.336 after L2. Re-armed by the validator client version, `clients.json`, and any plugin tree.
4. `go -C scripts run ./check` → zero failures (read the FAIL count, not the exit code). Re-armed by any tracked change.
5. On each PR's final head: CI `scripts` green on the new pin. After L2 merges, the next scheduled `hooks` run (`gh run list --workflow hooks.yml --event schedule --limit 1`) green in its `scripts` job.
6. The census re-run gives zero dependents:

   ```sh
   git grep -nE 'PLUGIN_ROOT\}/bin|\$R/bin|config/plugins/[^/ ]+/bin|"bin", ' -- ':!plans' ':!research' ':!run-archive'
   ```

   It must return nothing except non-plugin `bin` and probe fixtures (reviewed line by line). Census 1's S1, S4, S5 and S8 commands then show no B or PF row. Re-armed by any skill, Go string or doc edit.
7. `for p in prosthetic-conscience frank-exchange-of-views gray-area sleeper-service; do claude plugin validate --strict plugins/$p; echo "$p $?"; done` → all `0`. Re-armed by any plugin tree.
8. Generated carriers: `go -C scripts run ./fetchbingen -check`, `go -C scripts run ./agentgen -check` → clean. Then `UPDATE_GOLDENS=1 go test -count=1` for gray-area telecli and FEOV difftest, and read every changed line. Re-armed by L1 and L2.
9. **The release fuzz** on L2's final head: the four `release-fuzz` parts and `release-fuzz-tally` green. L2 changes hook command shapes, so a skipped fuzz step means the path filter missed the change. Not run locally.
10. **Live harness tests** (AGENTS.md: required after changing a plugin's root `hooks.json` or `telepathy agy-provision`/`agy-wake`):

    ```sh
    HOOKCORE_LIVE=1 go -C shared/hookcore test -count=1 -run 'TestLiveShippedAntigravity|TestLiveAntigravity' .
    HOOKCORE_LIVE=1 go -C shared/hookcore test -count=1 -run 'TestLiveClaudeContract|TestLiveShippedClaude' .
    HOOKCORE_LIVE=1 go -C plugins/gray-area/tools test -count=1 -run TestLiveAntigravityMailboxWake ./cmd/telepathy
    ```

    `TestLiveSystemInstall*` and the FEOV `livecli` cross-client test carry the shipped layout (K12). Re-armed by L2.
11. **Driveable check on real data:**
    - `scripts/universe.sh build`, then prove the universe carries the change: `grep -rn 'libexec' "$WORKDIR.marketplace/plugins/gray-area/.claude-plugin/hooks.json"` must hit, and `ls "$WORKDIR.marketplace/plugins/"*/bin` must find nothing.
    - Then one `--smoke` run: the seats' `feov-record` calls land, `gray-area-capture` captures, and `telepathy search <run id>` (run by its libexec path) finds the run.
12. **After L3, on this box (L4):**
    - agy: `sc-doctor -fix`, then `ls ~/.gemini/config/plugins/gray-area/` shows `libexec/` and no `bin/`; `telepathy agy-provision` re-run; `systemctl --user cat <daemon>` shows the libexec path; `telepathy agents` reports no dangling drop-in.
    - Claude, the shipped git-marketplace route the probes did not exercise: `/plugin update`, then a fresh session runs `/gray-area:audit-checkpoint`. Its transcript's Bash call names `~/.claude/plugins/cache/special-circumstances/gray-area/<new version>/libexec/gray-area`, and the call succeeds.

**Auditor gate:** `/prosthetic-conscience:plan-audit plans/plugin-bin-folder.md` before L2. The census commands above are what the auditor re-runs.
