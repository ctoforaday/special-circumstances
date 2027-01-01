#!/usr/bin/env bash
# universe.sh — build a self-contained Claude Code environment from THIS checkout and run the
# research engine inside it, as one `claude -p` process.
#
# WHY THIS EXISTS, AND WHAT IT REPLACES.
#
# The engine was being exercised by a scratch harness that reimplemented the Workflow tool's
# globals over a pool of `claude -p` processes, one per seat. It measured a different system, and
# every difference cost a day:
#
#   - Seats spawned as TOP-LEVEL processes never fire SubagentStart/SubagentStop, so no sitting
#     span was ever written and `gray-area` capture had no transcript to bind.
#   - The harness pasted each seat's JSON schema into the prompt and then accepted any parseable
#     object. The real harness enforces it. An arm died twelve sittings in on a relayed plan
#     missing a field the tool always writes, and the defect was in the instrument.
#   - `parallel()` swallowed a rejected seat into null, which the engine reads as "this lens filed
#     nothing" — identical to a lens that audited and found nothing.
#
# A rig that is easier than the thing it stands for does not give a conservative reading. It runs a
# different experiment. This script removes the rig: the engine is invoked the way a user invokes
# it, and everything the plugins install — hooks, binaries, subagent dispatch — is really there.
#
# ISOLATED ENVIRONMENT.
#
# CLAUDE_CONFIG_DIR and CLAUDE_CODE_PLUGIN_CACHE_DIR point inside WORKDIR, so nothing touches
# ~/.claude. Other sessions on this box are unaffected, and the universe is deletable by removing
# $WORKDIR, $WORKDIR.marketplace and $WORKDIR.release.
#
# THE STAGED MARKETPLACE IS THE PLUGIN ROOT A SESSION LOADS. It is a `directory` marketplace
# source, and Claude Code runs a directory source's plugins IN PLACE: ${CLAUDE_PLUGIN_ROOT}, the
# skills' base directory, the agent definitions, hooks.json and libexec/ all resolve under
# $WORKDIR.marketplace/plugins/<name>. `claude plugin install` still copies each plugin into the
# versioned cache and names that copy in installed_plugins.json, but a session does not load it.
#
# The binaries and helpers come from a local release directory ($WORKDIR.release), built from this
# checkout, pointed to via SC_RELEASE_BASE_URL. fetch-bin.sh installs from it into the staged
# marketplace roots and verifies checksums against SHA256SUMS.
#
# Usage:
#   scripts/universe.sh build                     # make the universe from this checkout
#   scripts/universe.sh run "<topic>" [flags...]  # run /research inside it, one DETACHED claude
#                                                 # process, and follow its log. --no-follow returns
#                                                 # at once; killing the follower leaves the run running
#   scripts/universe.sh resume                    # restart a run whose process died with no outcome
#   scripts/universe.sh shell                     # interactive claude in the universe
#   scripts/universe.sh watch [secs]              # the BOARD, live, from the record (read-only), until
#                                                 # the process ends. Exit 3 means TRUNCATED
#   scripts/universe.sh doctor                    # what is installed, which binaries, what version
#
# Env:
#   WORKDIR   where the universe lives (default ~/sc-universes/universe); --dir sets it too. build,
#             run and shell refuse one whose project ($WORKDIR/src) has an instruction file at or
#             above it that the harness hands a session: under claude CLAUDE.md, CLAUDE.local.md,
#             .claude/CLAUDE.md and .claude/rules/ in any directory above; under --harness agy
#             AGENTS.md, GEMINI.md and an always-on rule of .agents/rules/, up to the root of the
#             repository the project is in. resume is not guarded: it continues a run whose seats
#             already sat in that project
#   BULK / JUDGMENT   default haiku/haiku — the engine's own --smoke tier
#   SEAT_OVERRIDES    optional space-separated `<seat-id>=<[harness:]model>` overrides
#   LANES     default 1
#   CONCURRENT_AGENTS  default 16 — the Workflow tool's per-run concurrent agent limit. The engine's
#             own default is min(16, cpu_cores - 2), which is 2 on a 4-core box and serialises the
#             seven-lens fan-out into four waves.
#   TOKEN_MIN_MINUTES  default 180 — the least lifetime the lent subscription access token must have
#             when run, resume or shell starts; a shorter one is renewed through the host login first.
#             Nothing in the universe can renew it, so a run longer than this can fail with a 401.
set -uo pipefail

REPO="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
HOST_HOME="$HOME"
HOST_XDG_CACHE_HOME="${XDG_CACHE_HOME:-$HOST_HOME/.cache}"
HOST_XDG_RUNTIME_DIR="${XDG_RUNTIME_DIR:-}"
HOST_XDG_CONFIG_HOME="${XDG_CONFIG_HOME:-$HOST_HOME/.config}"
HOST_XDG_DATA_HOME="${XDG_DATA_HOME:-$HOST_HOME/.local/share}"
HOST_XDG_STATE_HOME="${XDG_STATE_HOME:-}"
# THE DEFAULT HAS NO CLIENT CONFIGURATION DIRECTORY ABOVE IT BUT THE HOME DIRECTORY'S. A user's own
# instruction file is ~/.claude/CLAUDE.md, and a universe under ~/.claude/ has ~/.claude above its
# project, so every seat is handed that file (see refuse_instructions_above_project). A directory of
# its own keeps a universe's three paths ($WORKDIR, $WORKDIR.marketplace, $WORKDIR.release) together.
WORKDIR="${WORKDIR:-$HOST_HOME/sc-universes/universe}"
MARKETPLACE_NAME=special-circumstances
PLUGINS=(prosthetic-conscience frank-exchange-of-views sleeper-service gray-area)
HARNESS="${HARNESS:-claude}"
AGY_MODEL="${AGY_MODEL:-gemini-4-hydrogen-low}"
# SMOKE IS THE DEFAULT, AND IT HAS TO BE SAID RATHER THAN IMPLIED.
#
# A run that sets the tiers and the lane count to smoke values and leaves --k-max at the engine's
# default is LABELLED a smoke in every log line and is not one: two runs meant to be compared then
# differ in their terms, and their gap counts and epoch counts read as a result about the change
# under test.
#
# SMOKE=0 runs the development configuration, which is an order of magnitude more expensive and is
# a deliberate act; either way the mode is printed beside the tiers, so a log says which experiment
# it was.
SMOKE="${SMOKE:-1}"
BULK="${BULK:-}"
JUDGMENT="${JUDGMENT:-}"
SEAT_OVERRIDES="${SEAT_OVERRIDES:-}"
LANES="${LANES:-1}"
# THE WORKFLOW ENGINE'S CONCURRENCY IS min(16, cpu_cores - 2), AND THAT HEURISTIC IS WRONG FOR
# THIS WORKLOAD.
#
# Measured on two runs (universe-m7, universe-m8) on a 4-core box: peak concurrency 2, exactly
# min(16, 4-2), with 38 of 38 sitting starts firing within 0.1s of another sitting ENDING — a hard
# semaphore, not scheduling noise. Seven lenses are dispatched per epoch and run as four waves of
# two, so the epoch-1 lens phase took 542s where its longest single lens took 214s.
#
# cpu_cores - 2 is the right denominator for CPU-bound agents. A seat is INFERENCE-bound: it waits
# on the API and spends its own CPU only on the occasional feov-record spawn. Capping fan-out by
# core count prices idle waiting as if it were compute.
#
# 16 is the engine's own ceiling and the operator's call (gblock, 2026-09-24). The widest fan-out the
# debate has is seven lens sittings in one epoch, so 16 is headroom rather than a target: it stops
# the cap being the thing that decides, and leaves the lane count free to grow.
CONCURRENT_AGENTS="${CONCURRENT_AGENTS:-16}"
# bypassPermissions, AND BOTH ALTERNATIVES FAIL. `dontAsk` does not mean "proceed without asking" —
# it DENIES, so every Bash and Read a seat needs returns "Permission to use Bash has been denied
# because Claude Code is running in don't ask mode" and the run writes no record at all. `--bg`
# refuses bypassPermissions until its disclaimer is accepted interactively, which a universe's own
# config dir has never seen. So the run is a `-p`, and the process must be kept alive for the whole
# debate: the Workflow does NOT survive it. Print mode terminates background tasks on a ceiling,
# which killed a run mid-sitting, so `cmd_supervise` sets CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0 and
# says why; `launch_detached` keeps the process out of reach of whatever launched it, and says why.
PERMISSION_MODE="${PERMISSION_MODE:-bypassPermissions}"

FOLLOW=1

log()  { printf '[universe] %s\n' "$*"; }
die()  { printf '[universe] ERROR: %s\n' "$*" >&2; exit 1; }

# --dir MAKES THE UNIVERSE EXPLICIT. A default that is silently reused is how two experiments end
# up in one directory; naming it is cheap and the name is what every guard below is about.
FORCE=0
ARGS=()
while [ $# -gt 0 ]; do
  case "$1" in
    -d|--dir)      WORKDIR="${2:?--dir needs a path}"; shift 2 ;;
    --dir=*)       WORKDIR="${1#--dir=}"; shift ;;
    --harness)     HARNESS="${2:?--harness needs claude|agy}"; shift 2 ;;
    --harness=*)   HARNESS="${1#--harness=}"; shift ;;
    --force)       FORCE=1; shift ;;
    --no-follow)   FOLLOW=0; shift ;;
    *)             ARGS+=("$1"); shift ;;
  esac
done
set -- "${ARGS[@]+"${ARGS[@]}"}"

case "$HARNESS" in
  claude)
    BULK="${BULK:-haiku}"
    JUDGMENT="${JUDGMENT:-haiku}"
    ;;
  agy)
    BULK="${BULK:-antigravity:flash_lite}"
    JUDGMENT="${JUDGMENT:-antigravity:flash_lite}"
    ;;
  *) die "unsupported --harness '$HARNESS' (want claude or agy)" ;;
esac

WORKDIR="${WORKDIR%/}"
[[ "$WORKDIR" != /* ]] && WORKDIR="$PWD/$WORKDIR"

# WHAT SAYS WHETHER A RUN IS ALIVE, AND WHAT IT LAUNCHED. Written per launch; a resume repoints the
# pid file and the log, and leaves the origin stream where it is, because that is where the run's
# Workflow call was first made.
PID_FILE="$WORKDIR/run.pid"
CURRENT_LOG="$WORKDIR/run-current.log"
ORIGIN_STREAM="$WORKDIR/run-origin.jsonl"

# IS THE LAST LAUNCH STILL RUNNING: `running`, `dead`, or `unknown` when nothing recorded one. Silence
# cannot answer this: a seat thinking for ten minutes and a killed run write the same nothing.
#
# THE PID IS A SESSION ID, and the question is whether that SESSION has a live process, not whether
# that pid does. The supervisor can be SIGKILLed while claude goes on writing the record, which a
# `kill -0` on the supervisor would report as dead and `resume` would then answer with a second lead
# on one record. It also survives a reboot: a recycled pid is rarely a session leader, so a stale pid
# file reads as dead rather than as alive for as long as some unrelated process holds the number.
process_state() {
  local pid stat
  pid="$(cat "$PID_FILE" 2>/dev/null)"
  if [ -z "$pid" ]; then echo unknown; return; fi
  for stat in $(ps -o stat= -s "$pid" 2>/dev/null); do
    case "$stat" in
      Z*) ;;
      *) echo running; return ;;
    esac
  done
  echo dead
}

# The rc of the run's EXIT line in this log, or nothing when the log has none. The renderer's lines all
# carry a [time] prefix, so nothing else writes a line that starts this way.
exit_rc() {
  sed -n 's/^EXIT \([0-9][0-9]*\)$/\1/p' "$1" 2>/dev/null | tail -n 1
}

process_detail() {
  if [ ! -f "$PID_FILE" ]; then printf 'no pid file at %s' "$PID_FILE"; return; fi
  local rc exit_says="no EXIT line"
  rc="$(exit_rc "$CURRENT_LOG")"
  [ -z "$rc" ] || exit_says="EXIT $rc"
  printf 'pid %s, %s, log %s' "$(cat "$PID_FILE")" "$exit_says" "$CURRENT_LOG"
}

# THE IN-FLIGHT REPORT IS THE THING WORTH PROTECTING, and it is protected proactively rather than
# by a note. `setup` writes .claude/run-live.json and the run's own dashboard treats that marker as
# the signal to keep watching; while it is there, something claims this directory.
#
# Refusing is the DEFAULT because the two failures are not symmetric. Refusing a stale universe
# costs one `--force`. Rebuilding over a live one swaps the hook binaries a running engine spawns
# per tool call, and starting a second run in the same tree writes two debates into one record —
# and a half-overwritten report does not announce itself, it just reads wrong later.
#
# Staleness is REPORTED, never decided here. The engine derives it from the run's own cadence
# (3x the p90 gap between its events); a shell script inventing a rival threshold would be a second
# answer to a question the record already answers. So this prints how long the record has been
# quiet and lets the human rule.
guard_no_live_run() {
  local what="$1"
  local marker="$WORKDIR/src/.claude/run-live.json"
  if [ -f "$WORKDIR/shell.pid" ]; then
    local spid
    spid="$(cat "$WORKDIR/shell.pid" 2>/dev/null)"
    if [ -n "$spid" ] && kill -0 "$spid" 2>/dev/null; then
      printf '[universe] REFUSING to %s\n' "$what" >&2
      printf '  An interactive shell is alive in %s (pid %s)\n' "$WORKDIR" "$spid" >&2
      exit 3
    fi
  fi
  # A LIVE PROCESS IS NOT A QUESTION FOR --force, and it holds before `setup` has written the marker.
  # The marker can go stale and the human has to rule on it; a process in this universe's session is
  # measured, and proceeding would overwrite the pid file that is the only handle on it.
  if [ "$(process_state)" = running ]; then
    printf '[universe] REFUSING to %s\n' "$what" >&2
    printf '  A run process is alive in %s (%s)\n' "$WORKDIR" "$(process_detail)" >&2
    printf '  To end it:   pkill -s %s\n' "$(cat "$PID_FILE")" >&2
    printf '  For a separate experiment:   %s --dir <other> %s\n' "${BASH_SOURCE[0]}" "$what" >&2
    exit 3
  fi
  [ -f "$marker" ] || return 0

  # THE WAL IS WHAT MOVES, NOT THE DATABASE. SQLite in WAL mode appends to record.db-wal and
  # leaves record.db's mtime almost untouched, so a guard that stats the database reports a busy
  # run as long dead. Measured: a run writing events at 16:32:33 showed a record.db mtime of
  # 16:20:04 — twelve minutes of writes invisible — and this guard called it stale on that basis.
  # Every candidate is considered and the NEWEST wins, so the answer cannot depend on which file
  # the engine happened to touch last.
  local newest quiet=""
  newest="$(find "$WORKDIR/src/research" \( -name 'record.db' -o -name 'record.db-wal' -o -name 'record.db-shm' \) -printf '%T@ %p\n' 2>/dev/null | sort -rn | head -1)"
  if [ -n "$newest" ]; then
    local mtime; mtime="${newest%% *}"
    quiet="$(( ( $(date +%s) - ${mtime%.*} ) / 60 )) min since the record was last written"
  else
    quiet="no record written yet"
  fi

  if [ "$FORCE" = "1" ]; then
    log "WARNING: a run claims $WORKDIR ($quiet) — proceeding because --force was given"
    return 0
  fi
  printf '[universe] REFUSING to %s\n' "$what" >&2
  printf '  A run claims %s\n' "$WORKDIR" >&2
  printf '  marker: %s\n' "$marker" >&2
  printf '  %s\n' "$quiet" >&2
  printf '\n  A rebuild swaps the hook binaries a live engine spawns per tool call; a second run\n' >&2
  printf '  writes two debates into one record. Neither failure announces itself.\n\n' >&2
  printf '  If the run was TRUNCATED:          %s --dir %s resume\n' "${BASH_SOURCE[0]}" "$WORKDIR" >&2
  printf '  If the run is FINISHED or dead:   rm %s\n' "$marker" >&2
  printf '  For a separate experiment:        %s --dir <other> %s\n' "${BASH_SOURCE[0]}" "$what" >&2
  printf '  If you are certain:               add --force\n' >&2
  exit 3
}

# THE UNIVERSE'S PROJECT IS A CONSUMER'S: NO INSTRUCTION FILE AT OR ABOVE IT. A client hands a session
# the instruction files of its working directory and of directories above it, and a consumer's seat
# is handed none of the ones found on a developer's machine.
#
# WHICH FILES IS AN OBSERVATION, AND A LIVE TEST HOLDS IT: the `instruction-files-above-project` row
# of harnessAsymmetries in shared/hookcore. It writes every file named below, each with a word of its
# own, into a project and into each of the three directories above it, runs one turn under each
# client, and reads what the client records having handed the session: Claude Code, the transcript's
# `attachment` lines of type `instructions`; Antigravity, the rule paths in the conversation's
# database, checked against the words the model names. Observed on Claude Code 2.1.358 and agy 1.6.7.
#
# CLAUDE CODE hands, from the project and from EVERY directory above it: CLAUDE.md, CLAUDE.local.md,
# .claude/CLAUDE.md and every *.md under .claude/rules/, subdirectories included (22 of 22 files, the
# home directory's CLAUDE.md and CLAUDE.local.md among them). It hands no AGENTS.md, GEMINI.md or
# .agents/rules/ file (0 of 25), and, with CLAUDE_CONFIG_DIR naming another directory, nothing of
# the HOME DIRECTORY's own .claude/, neither its CLAUDE.md nor its rules/ (0 of 3), which is what
# lets a universe live under the home directory at all. The directories are those of the PHYSICAL
# path: through a symlink, a session is handed the file above the link's target and not the one
# above the link (1 of 1, in a session started by `shell`; the live test does not hold this one).
#
# ANTIGRAVITY hands, from the project and from each directory above it UP TO THE ROOT OF THE
# REPOSITORY THE PROJECT IS IN: AGENTS.md, GEMINI.md, and a *.md directly in .agents/rules/ whose
# frontmatter says `trigger: always_on` (9 of 9 files with a repository root two directories above
# the project, and nothing from the directory above that root). With no repository around the
# project it hands the project's own three and nothing from above (0 of 9). It hands no rule without
# that frontmatter line, none in a subdirectory of .agents/rules/, and none of Claude Code's files
# (0 of 28 in each session). So each harness is refused its own files and not the other's.
#
# NOT COVERED, NOT TESTED: the filesystem root; under Antigravity a rule with another `trigger:`, a
# repository whose .git is a file (a worktree's, taken here as a root like any other) and whether
# its walk follows the physical path; a seat of one harness in a run the other leads.
#
# A CHECKOUT OF THIS REPOSITORY IS THE SAME REFUSAL WITH ITS OWN WAY OUT, under either harness. From
# one, the files are CLAUDE.md, AGENTS.md and the always-on skills: about 50 KB at the head of every
# sitting (measured on a 43-seat run: about a sixth of each seat's opening context). The repository
# is recognised by its root commit, which a worktree and a full clone both hold; a shallow clone cut
# elsewhere is not recognised. A run ABOUT this repository puts the checkout BESIDE the project and
# names it in the topic: a seat reads it by path and is handed none of its instructions (measured: a
# Workflow seat whose project sits beside the checkout reads its files and receives no line of its
# CLAUDE.md or AGENTS.md).
#
# Called before anything is created, so a refused location is left as it was found: the project may
# not exist yet, and the walk starts from the path it will have.
#
# `resume` DOES NOT CALL IT. It continues a run whose seats already sat in that project: a refusal
# takes the file from none of them and leaves the run with no way to finish.
refuse_instructions_above_project() {
  local what="$1" src home dir ours top found=""
  src="$(python3 -c 'import os, sys; print(os.path.realpath(sys.argv[1]))' "$WORKDIR/src" 2>/dev/null)"
  home="$(python3 -c 'import os, sys; print(os.path.realpath(sys.argv[1]))' "$HOST_HOME" 2>/dev/null)"
  [[ "$src" == /* && "$home" == /* ]] || die "could not resolve $WORKDIR/src and $HOST_HOME to physical paths, so nothing says which instruction files a seat would be handed"

  dir="$src"
  until [ -d "$dir" ]; do dir="$(dirname "$dir")"; done
  ours="$(git -C "$REPO" rev-list --max-parents=0 HEAD 2>/dev/null | tail -n 1)"
  if [ -n "$ours" ] && git -C "$dir" cat-file -e "$ours^{commit}" 2>/dev/null; then
    printf '[universe] ERROR: %s is inside a checkout of this repository.\n' "$src" >&2
    printf '  Every seat would be handed its developer instructions (CLAUDE.md, AGENTS.md, the always-on\n' >&2
    printf '  skills), which no consumer has. The universe keeps a project of its own.\n' >&2
    printf '  For a run ABOUT this repository, put the checkout beside the project and name it in the topic:\n' >&2
    printf '    git -C %s worktree add --detach %s/subject <ref>\n' "$REPO" "$WORKDIR" >&2
    printf '    %s --dir %s run "<topic> The repository is checked out at ../subject."\n' "${BASH_SOURCE[0]}" "$WORKDIR" >&2
    exit 1
  fi

  if [ "$HARNESS" = "agy" ]; then
    # The walk ends at the root of the repository the project is in, and at the project itself when
    # it is in none.
    top="$src"
    dir="$src"
    while [ "$dir" != / ]; do
      if [ -e "$dir/.git" ]; then top="$dir"; break; fi
      dir="$(dirname "$dir")"
    done
    dir="$src"
    while [ -z "$found" ]; do
      if [ -e "$dir/AGENTS.md" ]; then
        found="$dir/AGENTS.md"
      elif [ -e "$dir/GEMINI.md" ]; then
        found="$dir/GEMINI.md"
      elif [ -d "$dir/.agents/rules" ]; then
        found="$(find "$dir/.agents/rules/" -maxdepth 1 -name '*.md' -exec grep -lE '^trigger:[[:space:]]*always_on[[:space:]]*$' {} + 2>/dev/null | head -n 1)"
      fi
      [ "$dir" != "$top" ] || break
      dir="$(dirname "$dir")"
    done
    [ -n "$found" ] || return 0
    printf '[universe] ERROR: %s is an instruction file at or above the project, %s.\n' "$found" "$src" >&2
    printf '  Antigravity hands a session the rule files of its working directory, and of each directory\n' >&2
    printf '  above it up to the root of the repository it is in: the run would be handed this file, which\n' >&2
    printf '  no consumer has.\n' >&2
    printf '  Pick a --dir with no instruction file above it:\n' >&2
    printf '    %s --harness agy --dir <other> %s\n' "${BASH_SOURCE[0]}" "$what" >&2
    exit 1
  fi

  dir="$src"
  while [ "$dir" != / ] && [ -z "$found" ]; do
    if [ -e "$dir/CLAUDE.md" ]; then
      found="$dir/CLAUDE.md"
    elif [ -e "$dir/CLAUDE.local.md" ]; then
      found="$dir/CLAUDE.local.md"
    elif [ "$dir" != "$home" ] && [ -e "$dir/.claude/CLAUDE.md" ]; then
      found="$dir/.claude/CLAUDE.md"
    elif [ "$dir" != "$home" ] && [ -d "$dir/.claude/rules" ]; then
      found="$(find "$dir/.claude/rules/" -name '*.md' -print -quit 2>/dev/null)"
    fi
    dir="$(dirname "$dir")"
  done
  [ -n "$found" ] || return 0
  printf '[universe] ERROR: %s is an instruction file at or above the project, %s.\n' "$found" "$src" >&2
  printf '  Claude Code hands the instruction files of its working directory, and of every directory above\n' >&2
  printf '  it, to the lead and to every seat: every seat would be handed this file, which no consumer has.\n' >&2
  printf '  Pick a --dir with no instruction file above it:\n' >&2
  printf '    %s --dir <other> %s\n' "${BASH_SOURCE[0]}" "$what" >&2
  exit 1
}

# THE ENVIRONMENT IS THE UNIVERSE. Everything below runs under these.
universe_env() {
  # The plan is stated by lend_access_token and by nothing else: one inherited from the caller would
  # speak for a login this launch did not lend from.
  unset FEOV_LENT_SUBSCRIPTION
  export SC_RELEASE_BASE_URL="file://$WORKDIR.release"
  # A runtime directory of its own, for both harnesses: Claude Code's inbox sockets live under
  # $XDG_RUNTIME_DIR, and so does the host's systemd user bus, which a universe must not reach.
  export XDG_RUNTIME_DIR="$WORKDIR/run"
  mkdir -p "$XDG_RUNTIME_DIR"
  chmod 700 "$XDG_RUNTIME_DIR"
  if [ "$HARNESS" = "agy" ]; then
    export HOME="$WORKDIR/home"
    export XDG_CONFIG_HOME="$WORKDIR/home/.config"
    export XDG_CACHE_HOME="$WORKDIR/home/.cache"
    export XDG_DATA_HOME="$WORKDIR/home/.local/share"
    mkdir -p "$HOME/.gemini/antigravity-cli" "$HOME/.gemini/config/plugins" "$XDG_CONFIG_HOME" "$XDG_CACHE_HOME" "$XDG_DATA_HOME"
    return
  fi
  export CLAUDE_CONFIG_DIR="$WORKDIR/config"
  export CLAUDE_CODE_PLUGIN_CACHE_DIR="$WORKDIR/plugins"
  mkdir -p "$CLAUDE_CONFIG_DIR" "$CLAUDE_CODE_PLUGIN_CACHE_DIR"
  # The host's configuration without the Antigravity daemon's token file (gray-area/) and the
  # systemd units: a checkout-built telepathy in the universe never wakes the host daemon's
  # conversations, while gh, git and the rest keep the host's configuration.
  export XDG_CONFIG_HOME="$WORKDIR/xdg-config"
  mkdir -p "$XDG_CONFIG_HOME"
  find "$XDG_CONFIG_HOME" -mindepth 1 -maxdepth 1 -type l -delete
  for entry in "$HOST_XDG_CONFIG_HOME"/* "$HOST_XDG_CONFIG_HOME"/.[!.]*; do
    [ -e "$entry" ] || continue
    case "${entry##*/}" in gray-area|systemd) continue ;; esac
    # Something the universe made there itself is kept: ln -s onto a directory would link inside it.
    { [ -e "$XDG_CONFIG_HOME/${entry##*/}" ] || [ -L "$XDG_CONFIG_HOME/${entry##*/}" ]; } && continue
    ln -s "$entry" "$XDG_CONFIG_HOME/${entry##*/}"
  done
  # No credential file in the universe, link or copy: one would be a refresh token it could rotate.
  rm -f "$CLAUDE_CONFIG_DIR/.credentials.json"
}

# PLUGINS AND SETTINGS ARE ISOLATED; THE SUBSCRIPTION IS LENT, NEVER SHARED.
#
# CLAUDE_CONFIG_DIR isolates the whole config, which is right for what this script is FOR — a
# universe must not install its plugins into ~/.claude or be affected by what is already there.
# But the credential lives in that directory too, so isolating it isolated the subscription as
# well, and `claude -p` inside the universe fell through to whatever else it could authenticate
# with: the console/API profile on this box, in a different organization, billed in CREDITS.
# Measured: ~$21 a run read as telemetry for months, and the 2026-09-20 smoke died with "Credit
# balance is too low" thirty-five minutes in.
#
# SO THE UNIVERSE GETS THE HOST'S ACCESS TOKEN, AND ONLY THAT, in CLAUDE_CODE_OAUTH_TOKEN. Never the
# refresh token. A process holding the refresh token can rotate it, and the box's Remote Control
# sessions all refresh from ~/.claude/.credentials.json. Measured three times (11-11, 11-13, 11-14):
# a universe that outlived the 8-hour access token refreshed it, the client saved the rotated grant
# by REPLACING the universe's symlink to the host file with a regular file, the host file was left
# holding a spent refresh token, and every Remote Control session failed its next refresh with "OAuth
# session expired and could not be refreshed" — on the phone, "needs to sign in again".
#
# An access token cannot rotate anything, and the client strips CLAUDE_CODE_OAUTH_TOKEN from a Bash
# tool's environment (measured: a seat's `env` shows no such variable), so a seat cannot print it
# into a stream that is archived.
#
# SO THE UNIVERSE TELLS SETUP WHAT THE TOKEN IS A TOKEN OF. `feov-record setup` runs in the lead's
# Bash tool, where it finds no credential file and no token, and on its own it reports a run that is
# not on a subscription. FEOV_LENT_SUBSCRIPTION reaches that shell as any ordinary variable does. It
# holds what the host's files say about the plan and nothing else: the subscription type and
# rate-limit tier from the credential file the token is read from, and the billing type from the
# account file, as one JSON object. Setup prints the plan as this variable's statement. It is set
# where a token is lent and nowhere else, and it never holds a token or a part of one.
#
# THE TOKEN MUST OUTLIVE THE RUN, because nothing in the universe can renew it. A token with less than
# TOKEN_MIN_MINUTES left is renewed first, through the HOST's login, so the new grant lands in the
# host file every session reads. The client renews only a token it believes is within 5 minutes of
# expiry and has no command to renew on demand, so the cached expiry is moved into the past and one
# host turn is run. A renewal REVOKES the old access token at once (measured), and a session holding
# it re-reads the host file on its next call; renewing only when the token is short keeps that to the
# runs that need it.
#
# AN ABSENT OR UNRENEWABLE CREDENTIAL IS LOUD. Falling back silently is the defect above.
TOKEN_MIN_MINUTES="${TOKEN_MIN_MINUTES:-180}"
HOST_CREDENTIALS="$HOME/.claude/.credentials.json"
HOST_ACCOUNT="$HOME/.claude.json"

# What the host's files say about the plan, as FEOV_LENT_SUBSCRIPTION states it: the keys the files
# name and no other. An account file that is absent or does not parse leaves the billing type out.
host_plan_facts() {
  python3 - "$HOST_CREDENTIALS" "$HOST_ACCOUNT" <<'EOF'
import json, sys
oauth = json.load(open(sys.argv[1]))["claudeAiOauth"]
facts = {"subscriptionType": oauth.get("subscriptionType"), "rateLimitTier": oauth.get("rateLimitTier")}
try:
    facts["billingType"] = json.load(open(sys.argv[2]))["oauthAccount"].get("billingType")
except (OSError, ValueError, KeyError, AttributeError, TypeError):
    pass
print(json.dumps({k: v for k, v in facts.items() if isinstance(v, str) and v}, sort_keys=True, separators=(",", ":")))
EOF
}

# Minutes the host's access token has left; empty when the file or the field is absent.
host_token_minutes() {
  python3 - "$HOST_CREDENTIALS" <<'EOF' 2>/dev/null
import json, sys, time
o = json.load(open(sys.argv[1]))["claudeAiOauth"]
if o.get("accessToken") and o.get("expiresAt"):
    print(int((o["expiresAt"] / 1000 - time.time()) // 60))
EOF
}

renew_host_token() {
  log "access token has $1 min left, under TOKEN_MIN_MINUTES=$TOKEN_MIN_MINUTES: renewing through the host login"
  python3 - "$HOST_CREDENTIALS" <<'EOF' || die "could not mark $HOST_CREDENTIALS for renewal"
import json, os, sys, time
p = sys.argv[1]
d = json.load(open(p))
d["claudeAiOauth"]["expiresAt"] = int((time.time() - 60) * 1000)
tmp = p + ".universe-renew"
fd = os.open(tmp, os.O_WRONLY | os.O_CREAT | os.O_TRUNC, 0o600)
with os.fdopen(fd, "w") as f:
    json.dump(d, f)
os.replace(tmp, p)
EOF
  ( unset CLAUDE_CONFIG_DIR CLAUDE_CODE_PLUGIN_CACHE_DIR CLAUDE_CODE_OAUTH_TOKEN SC_RELEASE_BASE_URL
    cd "$WORKDIR" && claude -p "Reply with the single word ok" --model haiku --max-turns 1 </dev/null ) >/dev/null 2>&1
}

# Called by every command that starts a claude which talks to the model: run, resume, shell.
lend_access_token() {
  [ -e "$HOST_CREDENTIALS" ] || die "no $HOST_CREDENTIALS — sign in with \`claude auth login\` first; without it a universe authenticates however it can, which on this box means API CREDITS"
  local left; left="$(host_token_minutes)"
  [ -n "$left" ] || die "$HOST_CREDENTIALS holds no claude.ai access token — sign in with \`claude auth login\`"
  if [ "$left" -lt "$TOKEN_MIN_MINUTES" ]; then
    renew_host_token "$left"
    left="$(host_token_minutes)"
    [ -n "$left" ] && [ "$left" -ge "$TOKEN_MIN_MINUTES" ] \
      || die "renewal left the access token with ${left:-no} minutes; check \`claude auth status\` before running"
  fi
  CLAUDE_CODE_OAUTH_TOKEN="$(python3 -c 'import json,sys; print(json.load(open(sys.argv[1]))["claudeAiOauth"]["accessToken"])' "$HOST_CREDENTIALS")"
  export CLAUDE_CODE_OAUTH_TOKEN
  log "subscription access token lent for $left min; the run must finish inside it"
  FEOV_LENT_SUBSCRIPTION="$(host_plan_facts)" || die "could not read the plan from $HOST_CREDENTIALS"
  export FEOV_LENT_SUBSCRIPTION
  log "plan stated to setup in FEOV_LENT_SUBSCRIPTION: $FEOV_LENT_SUBSCRIPTION"
}

# ANTIGRAVITY EQUIVALENT OF lend_access_token (#1890, #1947): never copy refresh_token into a
# universe. Delegates planning, cross-process locking, bounded wait/renewal, refresh_token
# stripping, and cancellation cleanup to the built $WORKDIR/bin/agylend (compiled by `build` from
# scripts/agylend over shared/testhome). Reads one compact JSON line from agylend over a process
# substitution pipe (`exec env` keeps getppid()==$$ for Linux PR_SET_PDEATHSIG, and `read` is a
# builtin so TERM/INT/HUP/KILL to pid or group all interrupt immediately without leaving a token).
AGY_TOKEN_MIN_MINUTES="${AGY_TOKEN_MIN_MINUTES:-15}"
lend_agy_access_token() {
  local host_tok="$HOST_HOME/.gemini/antigravity-cli/antigravity-oauth-token"
  local dst_tok="$HOME/.gemini/antigravity-cli/antigravity-oauth-token"
  [ -f "$host_tok" ] || die "no $host_tok — sign in with \`agy\` first"

  local bin="$WORKDIR/bin/agylend"
  [ -x "$bin" ] || die "missing $bin — run \`scripts/universe.sh --dir $WORKDIR --harness agy build\` first"

  local tool_env=()
  [ -z "$HOST_XDG_RUNTIME_DIR" ] && tool_env+=(-u XDG_RUNTIME_DIR)
  [ -z "$HOST_XDG_STATE_HOME" ] && tool_env+=(-u XDG_STATE_HOME)
  tool_env+=(
    HOME="$HOST_HOME"
    XDG_CONFIG_HOME="$HOST_XDG_CONFIG_HOME"
    XDG_CACHE_HOME="$HOST_XDG_CACHE_HOME"
    XDG_DATA_HOME="$HOST_XDG_DATA_HOME"
  )
  [ -n "$HOST_XDG_RUNTIME_DIR" ] && tool_env+=(XDG_RUNTIME_DIR="$HOST_XDG_RUNTIME_DIR")
  [ -n "$HOST_XDG_STATE_HOME" ] && tool_env+=(XDG_STATE_HOME="$HOST_XDG_STATE_HOME")

  local tok=""
  IFS= read -r tok < <(exec env "${tool_env[@]}" "$bin" \
    --host-home "$HOST_HOME" \
    --min-minutes "$AGY_TOKEN_MIN_MINUTES" \
    --model "$AGY_MODEL" \
    --parent-pid "$$") || die "failed to lend antigravity access token"
  [ -n "$tok" ] || die "agylend returned empty antigravity access token"
  mkdir -p "$(dirname "$dst_tok")" || die "could not create $(dirname "$dst_tok")"
  ( umask 077; printf '%s\n' "$tok" > "$dst_tok" ) || die "could not write $dst_tok"
}

# A SEAT'S IDENTITY AND RUN MUST NOT LEAK IN FROM THE PARENT. A shell that has FEOV_RUN set —
# which any session that has touched a run does — makes the tool refuse a run directory it was
# handed, and makes every test in this tree fail in a way that reads like a code defect. Measured:
# a full gate run failed a refusal assertion for exactly this reason and cost an afternoon.
clear_seat_env() {
  unset FEOV_RUN FEOV_AGENT_ID FEOV_AGENT_TYPE FEOV_HOOK_VERSION
  unset CLAUDE_PROJECT_DIR
}

cmd_build() {
  if [ "$HARNESS" = "agy" ]; then
    command -v agy >/dev/null || die "agy CLI not on PATH"
  else
    command -v claude >/dev/null || die "claude CLI not on PATH"
  fi
  refuse_instructions_above_project "build"
  guard_no_live_run "build"
  command -v go >/dev/null     || die "go not on PATH — the hook binaries cannot be built"
  universe_env; clear_seat_env

  log "isolated universe at $WORKDIR (harness=$HARNESS)"
  # THE BUILD RECORDS THE COMMIT IT BUILT, and builds only a commit: a smoke is bound to what it ran.
  [ -z "$(git -C "$REPO" status --porcelain 2>/dev/null)" ] || die "the checkout has uncommitted changes — a universe is built from a commit"
  rm -f "$WORKDIR/built-from"
  log "source: $REPO (this checkout, at $(git -C "$REPO" rev-parse --short HEAD 2>/dev/null || echo unknown))"

  # Delete any existing local release before staging, and write SC_RELEASE_BASE_URL to settings.json
  rm -rf "$WORKDIR.release"
  local settings=""
  if [ "$HARNESS" = "agy" ]; then
    local agy_cli_dir="$HOME/.gemini/antigravity-cli"
    [ -f "$HOST_HOME/.gemini/antigravity-cli/antigravity-oauth-token" ] \
      || die "no $HOST_HOME/.gemini/antigravity-cli/antigravity-oauth-token — sign in with \`agy\` first"
    # Never leave a credential copy in a built universe; cmd_run lends a refresh-stripped access token
    # and cmd_supervise deletes it on exit.
    rm -f "$agy_cli_dir/antigravity-oauth-token"
    for f in antigravity_state.pbtxt installation_id; do
      [ -f "$HOST_HOME/.gemini/antigravity-cli/$f" ] && cp "$HOST_HOME/.gemini/antigravity-cli/$f" "$agy_cli_dir/$f"
    done
    printf '{"toolPermission":"always-proceed"}\n' > "$agy_cli_dir/settings.json"
  else
    mkdir -p "$CLAUDE_CONFIG_DIR"
    settings="$CLAUDE_CONFIG_DIR/settings.json"
    python3 - "$settings" "$WORKDIR.release" <<'PY'
import json, os, sys
p, rel = sys.argv[1], sys.argv[2]
d = json.load(open(p)) if os.path.exists(p) else {}
d.setdefault("env", {})["SC_RELEASE_BASE_URL"] = f"file://{rel}"
os.makedirs(os.path.dirname(p), exist_ok=True)
json.dump(d, open(p, "w"), indent=2)
PY
  fi

  # A STAGED MANIFEST, BECAUSE THE REAL ONE PINS RELEASES.
  mkdir -p "$WORKDIR"
  local mkt="${WORKDIR}.marketplace"
  rm -rf "$mkt"
  mkdir -p "$mkt/.claude-plugin" "$mkt/plugins"

  for p in "${PLUGINS[@]}"; do
    [ -d "$REPO/plugins/$p" ] || continue
    # A bin/ in the checkout is refused, never staged: nothing reads one, the harness puts it on PATH,
    # and claude.ai and Cowork refuse a plugin that has one.
    [ -e "$REPO/plugins/$p/bin" ] && die "plugins/$p/bin exists; nothing reads it (binaries live in libexec/) — remove it and build again"
    cp -r "$REPO/plugins/$p" "$mkt/plugins/$p" || die "could not stage plugin $p"
    rm -rf "$mkt/plugins/$p/libexec" "$mkt/plugins/$p/.fetch"
  done
  python3 "$REPO/scripts/universe-manifest.py" \
    "$REPO/.claude-plugin/marketplace.json" "$mkt/.claude-plugin/marketplace.json" \
    || die "could not stage the local-path manifest"

  if [ "$HARNESS" = "agy" ]; then
    for p in "${PLUGINS[@]}"; do
      [ -d "$mkt/plugins/$p" ] || continue
      log "installing $p (agy)"
      ( cd "$WORKDIR" && agy plugin install "$mkt/plugins/$p" ) >/dev/null || die "agy plugin install failed: $p"
    done
  else
    if ( cd "$WORKDIR" && claude plugin marketplace list --json 2>/dev/null ) | grep -q "\"$MARKETPLACE_NAME\""; then
      log "marketplace known — refreshing it from this checkout"
      ( cd "$WORKDIR" && claude plugin marketplace remove "$MARKETPLACE_NAME" ) >/dev/null 2>&1
    fi
    ( cd "$WORKDIR" && claude plugin marketplace add "$mkt" ) || die "could not add marketplace from $mkt"

    for p in "${PLUGINS[@]}"; do
      [ -d "$mkt/plugins/$p" ] || continue
      log "installing $p"
      ( cd "$WORKDIR" && claude plugin install "$p@$MARKETPLACE_NAME" ) >/dev/null || log "WARNING: install failed: $p"
    done
  fi

  # Build the local release into $WORKDIR.release
  local rel="$WORKDIR.release"
  rm -rf "$rel"
  mkdir -p "$rel"

  local host_os host_arch ext=""
  host_os="$(go env GOOS)"
  host_arch="$(go env GOARCH)"
  [ "$host_os" = "windows" ] && ext=".exe"
  # Keep Go build/module cache and native helper cache under HOST_HOME so isolated HOME=agy builds reuse them.
  export GOCACHE="${GOCACHE:-$HOST_HOME/.cache/go-build}"
  export GOMODCACHE="${GOMODCACHE:-$HOST_HOME/go/pkg/mod}"

  if [ "$HARNESS" = "agy" ] || [ -d "$REPO/scripts/agylend" ]; then
    local agylend_dir="$WORKDIR/bin"
    local agylend_bin="$agylend_dir/agylend"
    local agylend_tmp="$agylend_bin.tmp.$$"
    mkdir -p "$agylend_dir" || die "could not create $agylend_dir for agylend build"
    if ! env -u GOOS -u GOARCH -u GOFLAGS -u GOWORK \
         HOME="$HOST_HOME" XDG_CACHE_HOME="$HOST_XDG_CACHE_HOME" \
         GOCACHE="$GOCACHE" GOMODCACHE="$GOMODCACHE" \
         go -C "$REPO/scripts" build -buildvcs=false -o "$agylend_tmp" ./agylend; then
      rm -f "$agylend_tmp"
      die "failed to build scripts/agylend"
    fi
    mv -f "$agylend_tmp" "$agylend_bin" || { rm -f "$agylend_tmp"; die "failed to install built scripts/agylend"; }
  fi

  local first_tools
  first_tools="$(find "$REPO/plugins" -maxdepth 2 -type d -name tools -print -quit 2>/dev/null)"
  [ -n "$first_tools" ] && { log "warming the Go module cache"; go build -C "$first_tools" ./... >/dev/null 2>&1; }

  for p in "${PLUGINS[@]}"; do
    local pj="$REPO/plugins/$p/plugin.json"
    [ -f "$pj" ] || pj="$REPO/plugins/$p/.claude-plugin/plugin.json"
    [ -f "$pj" ] || continue
    local nm ver
    nm=$(python3 -c "import json,sys;print(json.load(open(sys.argv[1]))['name'])" "$pj" 2>/dev/null) || continue
    ver=$(python3 -c "import json,sys;print(json.load(open(sys.argv[1]))['version'])" "$pj" 2>/dev/null) || continue
    [ -n "$nm" ] && [ -n "$ver" ] || continue

    local tag_dir="$rel/${nm}--v${ver}"
    mkdir -p "$tag_dir"

    # Go binaries
    local tools="$REPO/plugins/$p/tools"
    if [ -d "$tools/cmd" ]; then
      for cmd_dir in "$tools"/cmd/*/; do
        [ -d "$cmd_dir" ] || continue
        local name; name="$(basename "$cmd_dir")"
        local out_bin="$tag_dir/${name}_${host_os}_${host_arch}${ext}"
        if CGO_ENABLED=0 go build -C "$tools" -trimpath -ldflags "-s -w" -o "$out_bin" "./cmd/$name"; then
          :
        else
          log "WARNING: could not build $name"
        fi
      done
    fi

    # Native helpers
    local native_root="$REPO/plugins/$p/native"
    if [ -d "$native_root" ]; then
      for assets_file in "$native_root"/*/ASSETS; do
        [ -f "$assets_file" ] || continue
        local helper_dir; helper_dir="$(dirname "$assets_file")"
        local helper; helper="$(basename "$helper_dir")"
        local nd=()
        if command -v nativedigest >/dev/null 2>&1; then
          nd=(nativedigest)
        elif [ -d "$tools" ]; then
          nd=(go -C "$tools" run ./devcmd/nativedigest)
        fi
        local digest=""
        # -native names the tree build.sh compiles, so the key is that tree's digest whatever the
        # working directory, and whichever checkout a nativedigest on PATH was built in.
        [ "${#nd[@]}" -gt 0 ] && digest="$("${nd[@]}" -print "$helper" -native "$native_root" 2>/dev/null)"
        [ -n "$digest" ] || die "could not compute digest for $helper"

        local cache_dir="$HOST_XDG_CACHE_HOME/sc-universe/native/$helper/$digest"
        local helper_bin_name="${helper}_${host_os}_${host_arch}${ext}"
        # The files this helper puts in the release: its binary, and each file its ASSETS names, as
        # nativedigest -assets prints them (the one reader of ASSETS and PINS.txt); it refuses a line
        # that is not one file name, or a file with no pin.
        local wanted=("$helper_bin_name") asset_files asset_file
        asset_files="$("${nd[@]}" -assets "$helper" -native "$native_root")" \
          || die "$helper: nativedigest -assets $helper failed"
        while read -r asset_file; do
          [ -n "$asset_file" ] || continue
          wanted+=("$asset_file")
        done <<<"$asset_files"

        # An entry is reused only when its helper passes the handshake for the digest its key names:
        # files that merely exist under a key can be another digest's build, copied there.
        local f complete=1 verdict
        for f in "${wanted[@]}"; do [ -f "$cache_dir/$f" ] || complete=0; done
        if [ "$complete" = 1 ]; then
          if verdict="$("${nd[@]}" -verify "$helper" -dir "$cache_dir" -native "$native_root" 2>&1)"; then
            log "reusing cached helper $helper ($digest)"
          else
            log "discarding cached helper $helper ($digest), it fails its handshake: $verdict"
            rm -rf "$cache_dir"
            complete=0
          fi
        fi
        if [ "$complete" = 0 ]; then
          # native/build.sh fetches its own pinned zig and cmake; these are what it runs on the host.
          # On any host but linux-x86_64 it needs ZIG and CMAKE set, as it says itself.
          for tool in go curl tar xz sha256sum flock make python3 git c++; do
            command -v "$tool" >/dev/null 2>&1 || die "$helper: native/build.sh needs $tool on PATH"
          done
          local tmp_cache="${cache_dir}.tmp.$$"
          rm -rf "$tmp_cache"
          mkdir -p "$tmp_cache"
          "$native_root/build.sh" "$helper" "${host_os}-${host_arch}" "$tmp_cache" || die "building helper $helper failed"
          # build.sh fetches each asset from its pin (retried, sha256-checked) and stages it beside
          # the binary.
          for f in "${wanted[@]}"; do
            [ -f "$tmp_cache/$f" ] || die "native/build.sh wrote no $f"
          done
          # build.sh computes its own digest; a build for any other than the key's is never cached.
          verdict="$("${nd[@]}" -verify "$helper" -dir "$tmp_cache" -native "$native_root" 2>&1)" \
            || { rm -rf "$tmp_cache"; die "$helper: the helper native/build.sh built fails its handshake for $digest: $verdict"; }
          # Only a complete entry is renamed into place, so a killed or failed build leaves none.
          rm -rf "$cache_dir"
          mkdir -p "$(dirname "$cache_dir")"
          mv "$tmp_cache" "$cache_dir"
        fi
        for f in "${wanted[@]}"; do
          cp "$cache_dir/$f" "$tag_dir/$f" || die "could not copy $f into the local release"
        done
      done
    fi

    ( cd "$tag_dir" && ( sha256sum -- * 2>/dev/null || shasum -a 256 -- * ) > SHA256SUMS )
    [ -s "$tag_dir/SHA256SUMS" ] || die "empty SHA256SUMS in $tag_dir"
  done

  # Install from local release via fetch-bin.sh
  local active_plugins_dir="$mkt/plugins"
  [ "$HARNESS" = "agy" ] && active_plugins_dir="$HOME/.gemini/config/plugins"

  for p in "${PLUGINS[@]}"; do
    local staged_root="$active_plugins_dir/$p"
    [ -d "$staged_root" ] || continue
    [ -f "$staged_root/hooks/fetch-bin.sh" ] || continue

    rm -rf "${staged_root:?}/libexec" "${staged_root:?}/.fetch"
    mkdir -p "$staged_root/.fetch"
    if ! CLAUDE_PLUGIN_ROOT="$staged_root" PLUGIN_ROOT="$staged_root" sh "$staged_root/hooks/fetch-bin.sh" fetch </dev/null >>"$staged_root/.fetch/log" 2>&1; then
      local failed_cause=""
      [ -f "$staged_root/.fetch/failed" ] && failed_cause="$(cat "$staged_root/.fetch/failed")"
      [ -z "$failed_cause" ] && [ -f "$staged_root/.fetch/log" ] && failed_cause="$(cat "$staged_root/.fetch/log")"
      die "fetch failed for $p: $failed_cause"
    fi

    local pj="$staged_root/plugin.json"
    [ -f "$pj" ] || pj="$staged_root/.claude-plugin/plugin.json"
    local nm ver
    nm=$(python3 -c "import json,sys;print(json.load(open(sys.argv[1]))['name'])" "$pj" 2>/dev/null)
    ver=$(python3 -c "import json,sys;print(json.load(open(sys.argv[1]))['version'])" "$pj" 2>/dev/null)
    local tag_dir="$rel/${nm}--v${ver}"

    if [ -d "$staged_root/libexec" ]; then
      for bf in "$staged_root/libexec"/*; do
        [ -f "$bf" ] || continue
        local bname; bname="$(basename "$bf")"
        local stripped="${bname%"$ext"}"
        local candidate="$tag_dir/${stripped}_${host_os}_${host_arch}${ext}"
        if [ ! -f "$candidate" ]; then
          candidate="$tag_dir/$bname"
        fi
        if [ -f "$candidate" ]; then
          cmp -s "$bf" "$candidate" || die "$p: libexec/$bname does not match release asset $(basename "$candidate")"
        fi
      done
    fi
  done

  # Assert ensure is silent on every active plugin root
  for root in "$active_plugins_dir"/*/; do
    [ -f "$root/hooks/fetch-bin.sh" ] || continue
    local out
    out=$(CLAUDE_PLUGIN_ROOT="$root" PLUGIN_ROOT="$root" sh "$root/hooks/fetch-bin.sh" ensure SessionStart </dev/null 2>&1)
    if [ -n "$out" ]; then
      die "the self-heal still fires in $(basename "$root"): $out
A stamped root must make \`ensure\` a no-op. If it does not, this universe's binaries can be
replaced by the release's at any session start, and the run would be measuring the release."
    fi
  done
  log "self-heal checked: silent on every staged root"

  if [ "$HARNESS" != "agy" ]; then
    # Enable plugins in settings.json
    python3 - "$settings" "$WORKDIR.release" <<'PY'
import json, os, sys
p, rel = sys.argv[1], sys.argv[2]
d = json.load(open(p)) if os.path.exists(p) else {}
d.setdefault("env", {})["SC_RELEASE_BASE_URL"] = f"file://{rel}"
d.setdefault("enabledPlugins", {})
for name in ("prosthetic-conscience", "frank-exchange-of-views", "sleeper-service", "gray-area"):
    d["enabledPlugins"][f"{name}@special-circumstances"] = True
os.makedirs(os.path.dirname(p), exist_ok=True)
json.dump(d, open(p, "w"), indent=2)
print(f"[universe] enabled {len(d['enabledPlugins'])} plugin(s) in {p}")
PY

    python3 - "$settings" "$mkt" <<'PY' || die "the universe's marketplace path is not the one just staged"
import json, os, sys
settings, staged = sys.argv[1], sys.argv[2]
d = json.load(open(settings))
src = (d.get("extraKnownMarketplaces", {}).get("special-circumstances", {}).get("source") or {})
path = src.get("path")
if path != staged:
    print(f"[universe] settings.json names {path!r}, not the staged {staged!r}")
    raise SystemExit(1)
if not os.path.isdir(path):
    print(f"[universe] settings.json names {path!r}, which does not exist")
    raise SystemExit(1)
print(f"[universe] marketplace source resolves: {path}")
PY
  fi
  cmd_doctor
  log "the marketplace source lives at $mkt"
  log "the local release lives at $WORKDIR.release"
  log "removing the universe means removing ALL THREE paths: $WORKDIR, $mkt, $WORKDIR.release"
  printf '%s %s\n' "$(git -C "$REPO" rev-parse HEAD 2>/dev/null || echo unknown)" "$(date -u +%Y-%m-%dT%H:%M:%SZ)" > "$WORKDIR/built-from"
}

cmd_doctor() {
  universe_env; clear_seat_env
  local active_dir="${WORKDIR}.marketplace/plugins"
  [ "$HARNESS" = "agy" ] && active_dir="$HOME/.gemini/config/plugins"
  log "plugins ($HARNESS): $active_dir"
  for plugin_dir in "$active_dir"/*/; do
    [ -d "$plugin_dir" ] || continue
    local n; n=$(find "$plugin_dir/libexec" -maxdepth 1 -type f 2>/dev/null | wc -l)
    printf '  %-56s binaries=%s\n' "$(basename "$plugin_dir")" "$n"
  done
  local rec=("$active_dir/frank-exchange-of-views/libexec/feov-record"*)
  for r in "${rec[@]}"; do
    [ -x "$r" ] && log "feov-record: schema epoch $("$r" --schema 2>/dev/null), build $("$r" --version 2>/dev/null | awk '{print $NF}')"
  done
}

# A RUN IS DETACHED FROM WHATEVER LAUNCHED IT, because the launcher's lifetime is not the debate's.
#
# Measured on m37: `run` held `claude -p` in the foreground of an agent's Bash background task, and
# that task's 7200000 ms ceiling killed the debate in epoch 11 of 12, with three lens sittings open,
# no verdict and no outcome. Nothing warned of it, and no earlier smoke had run long enough to find it.
#
# So the debate gets its own session, with no stdin or stdout shared with the caller, and what the
# caller holds is at most a `tail` of the log. A group kill of the caller cannot reach it, and neither
# can a closed pipe.
#
# A SESSION IS NOT A CGROUP. Under a systemd user manager the launcher usually lives in a service's
# control group (a Remote Control server, for an agent), and stopping that service kills every process
# in the group, setsid or not. Measured 2026-12-09: the nightly client update restarted
# claude-rc@special-circumstances at 03:13 and its KillMode=control-group sent SIGTERM to a smoke
# forty minutes in, which ended EXIT 143 with two sittings open. So where the launcher's control group
# is under its user manager (user@UID.service), the run gets a transient scope of that manager's, and
# a stop of the launcher's unit cannot reach it. Anywhere else no user unit holds the launcher, and a
# user scope cannot take it either: a GitHub runner has a user manager, but its jobs run in
# system.slice, where the scope leaves the run in the launcher's group. A scope that did not take
# is said at launch, never assumed.
#
# THE SUPERVISOR WRITES ITS OWN PID. `setsid` forks when its caller leads a process group, so `$!` is
# not always the session; the session leader is the one process that can say for certain.
launch_detached() {
  local stamp="$1" mode="$2" session="${3:-}"
  command -v setsid >/dev/null || die "setsid not on PATH: a run cannot be detached from its launcher"
  local scope=() unit="universe-$stamp-$$"
  if command -v systemd-run >/dev/null && grep -q "/user@$(id -u)\.service/" /proc/self/cgroup 2>/dev/null; then
    scope=(systemd-run --user --scope --quiet --collect --unit="$unit")
  fi
  rm -f "$PID_FILE"
  ln -sfn "run-$stamp.log" "$CURRENT_LOG"
  ${scope[@]+"${scope[@]}"} setsid "${BASH:-bash}" "${BASH_SOURCE[0]}" --dir "$WORKDIR" --harness "$HARNESS" _supervise "$stamp" "$mode" "$session" \
    </dev/null >>"$WORKDIR/run-$stamp.log" 2>&1 &
  local tries=0
  until [ -s "$PID_FILE" ]; do
    tries=$((tries + 1))
    [ "$tries" -le 100 ] || die "the supervisor wrote no pid file in 10s: see $WORKDIR/run-$stamp.log"
    sleep 0.1
  done
  if [ "${#scope[@]}" -gt 0 ] && ! grep -q "/$unit\.scope\$" "/proc/$(cat "$PID_FILE")/cgroup" 2>/dev/null; then
    log "WARNING: the scope $unit did not take; the run is in its launcher's control group, and a stop of that unit kills it"
  fi
}

# The stamp names this launch's log, stream and prompt. It has to be unused: two launches in one
# second would append to one log, and the first one's EXIT line would then answer for the second.
new_stamp() {
  local stamp; stamp="$(date -u +%Y%m%dT%H%M%SZ)"
  while [ -e "$WORKDIR/run-$stamp.log" ]; do
    sleep 1
    stamp="$(date -u +%Y%m%dT%H%M%SZ)"
  done
  printf '%s' "$stamp"
}

# What `run` and `resume` tell the caller once the process is detached, and then the follow. Following
# is a view: the tail ending, for any reason, says nothing about the run until the state is read.
report_launch() {
  local stamp="$1" pid out="$WORKDIR/run-$1.log"
  pid="$(cat "$PID_FILE")"
  log "detached: session $pid. Killing this command leaves the run running"
  [ -r "/proc/$pid/cgroup" ] && log "cgroup: $(sed -n 's/^0:://p' "/proc/$pid/cgroup")"
  log "log:    $out"
  log "stream: $WORKDIR/stream-$stamp.jsonl"
  log "wait:   tail -n +1 -f --pid=$pid $out | grep -m1 '^EXIT '   (no line means it was killed)"
  log "board:  $0 --dir $WORKDIR watch"
  [ "$FOLLOW" = "1" ] || return 0

  tail -n +1 -f --pid="$pid" "$out" &
  local tail_pid=$!
  trap 'kill "$tail_pid" 2>/dev/null; log "follower stopped; the run goes on (session $pid)"; exit 143' TERM INT HUP
  wait "$tail_pid"
  trap - TERM INT HUP

  if [ "$(process_state)" = running ]; then
    log "follower stopped; the run goes on (session $pid)"
    return 0
  fi
  local rc; rc="$(exit_rc "$out")"
  if [ -z "$rc" ]; then
    log "the run's process is gone with no EXIT line: it was killed"
    return 1
  fi
  return "$rc"
}

cmd_run() {
  local topic="${1:-}"; shift || true
  [ -n "$topic" ] || die "usage: universe.sh run \"<topic>\" [extra /research flags]"
  refuse_instructions_above_project "run"
  universe_env; clear_seat_env

  guard_no_live_run "run"
  local src="$WORKDIR/src"
  mkdir -p "$src"
  local agy_tok="$WORKDIR/home/.gemini/antigravity-cli/antigravity-oauth-token"
  if [ "$HARNESS" = "agy" ]; then
    # Clean up the lent token if pre-launch validation or launch_detached fails; once launched,
    # cmd_supervise owns its own EXIT trap for the token.
    trap 'rm -f "$agy_tok"' EXIT
    lend_agy_access_token
  else
    lend_access_token
  fi

  local stamp; stamp="$(new_stamp)"
  local out="$WORKDIR/run-$stamp.log"

  # The header goes to the log only: the follow below prints the log from its first line.
  log "topic: $topic (harness=$HARNESS)" >> "$out"
  # --smoke SETS THE TIERS ITSELF, so asking for it alongside a different tier is two instructions
  # and one of them has to lose silently. Refused instead: the operator says which experiment they
  # meant. (Matching values are not a conflict — the defaults here ARE smoke's.)
  smoke_flag=""
  if [ "$SMOKE" = "1" ]; then
    if [ "$HARNESS" = "agy" ]; then
      if [ "$BULK" != "antigravity:flash_lite" ] || [ "$JUDGMENT" != "antigravity:flash_lite" ] || [ "$LANES" != "1" ] || [ -n "$SEAT_OVERRIDES" ]; then
        die "SMOKE=1 (agy) sets bulk=antigravity:flash_lite judgment=antigravity:flash_lite lanes=1 (and --k-max 2), but this run asks for bulk=$BULK judgment=$JUDGMENT lanes=$LANES overrides=$SEAT_OVERRIDES. Pass SMOKE=0 or drop the overrides."
      fi
      smoke_flag=" --k-max 2"
    else
      if [ "$BULK" != "haiku" ] || [ "$JUDGMENT" != "haiku" ] || [ "$LANES" != "1" ] || [ -n "$SEAT_OVERRIDES" ]; then
        die "SMOKE=1 sets bulk=haiku judgment=haiku lanes=1 (and --k-max 2), but this run asks for bulk=$BULK judgment=$JUDGMENT lanes=$LANES overrides=$SEAT_OVERRIDES. Pass SMOKE=0 for the development configuration, or drop the overrides."
      fi
      smoke_flag=" --smoke"
    fi
  fi
  seat_flags=""
  for s in $SEAT_OVERRIDES; do
    seat_flags="$seat_flags --seat $s"
  done
  {
    log "tiers: bulk=$BULK judgment=$JUDGMENT lanes=$LANES mode=$([ "$SMOKE" = "1" ] && echo smoke || echo development)${SEAT_OVERRIDES:+ overrides=\"$SEAT_OVERRIDES\"}"
    # PRINTED BESIDE THE TIERS because it changes the wall clock a run is compared on: two runs at
    # different concurrency are not the same experiment, and the engine's own default depends on the
    # BOX rather than on anything the run records.
    log "concurrency: $CONCURRENT_AGENTS agent(s) (engine default here would be $(( $(nproc) - 2 )) on $(nproc) cores)"
    log "cwd:   $src"
  } >> "$out"

  printf '%s' "/frank-exchange-of-views:research $topic --bulk $BULK --judgment $JUDGMENT$seat_flags --lanes $LANES$smoke_flag $*" \
    > "$WORKDIR/prompt-$stamp.txt"
  ln -sfn "stream-$stamp.jsonl" "$ORIGIN_STREAM"
  launch_detached "$stamp" run
  # Supervisor is live and now owns token cleanup on its EXIT trap.
  trap - EXIT
  report_launch "$stamp"
}

# THE SAME DEBATE, RESTARTED BY ITS OWN LEAD. A run with no outcome is resumable: the Workflow tool
# replays what it finished, so the lead's session is resumed and told to invoke it with
# resumeFromRunId and the SAME args. The args, the script, the session and the run id are read from
# the stream's first Workflow call and its result, so none of them is retyped by an operator.
#
# REFUSED UNLESS THE PROCESS IS MEASURED DEAD. A second lead on a live run writes two debates into
# one record, and an unknown process state is not evidence of a dead one.
cmd_resume() {
  [ "$HARNESS" != "agy" ] || die "resume is not supported for --harness agy (Antigravity run_workflow has no resumeFromRunId)"
  universe_env; clear_seat_env
  case "$(process_state)" in
    running)
      printf '[universe] REFUSING to resume: the run process is still alive (%s)\n' "$(process_detail)" >&2
      exit 3 ;;
    unknown)
      printf '[universe] REFUSING to resume: %s, so nothing says the process is dead\n' "$(process_detail)" >&2
      exit 3 ;;
  esac
  [ -f "$ORIGIN_STREAM" ] || { printf '[universe] REFUSING to resume: no stream at %s\n' "$ORIGIN_STREAM" >&2; exit 3; }
  lend_access_token

  local stamp; stamp="$(new_stamp)"
  local fields
  # The script refuses a stream with no Workflow call and a record with an outcome, and says which.
  fields="$(python3 "$REPO/scripts/universe-resume.py" "$ORIGIN_STREAM")" || exit 3
  local session prompt
  session="${fields%%$'\n'*}"
  prompt="${fields#*$'\n'}"
  printf '%s' "$prompt" > "$WORKDIR/prompt-$stamp.txt"

  log "resuming lead session $session" >> "$WORKDIR/run-$stamp.log"
  launch_detached "$stamp" resume "$session"
  report_launch "$stamp"
}

# THE DETACHED SIDE: one claude and its renderer, in the session launch_detached made. Internal; the
# environment is the launcher's, already the universe's. stdout and stderr are the run log.
#
# THIS FUNCTION ENDS IN `exit`, and that is load-bearing. Bash reads a script as it goes, and a run
# lasts hours while the checkout goes on being edited (see "The universe is a snapshot"). The
# functions were parsed at startup; returning to the case below would read whatever is now at that
# byte offset.
cmd_supervise() {
  local stamp="$1" mode="$2" session="${3:-}"
  if [ "$HARNESS" = "agy" ]; then
    trap 'rm -f "$WORKDIR/home/.gemini/antigravity-cli/antigravity-oauth-token"' EXIT
  fi
  local raw="$WORKDIR/stream-$stamp.jsonl" out="$WORKDIR/run-$stamp.log"
  local prompt; prompt="$(cat "$WORKDIR/prompt-$stamp.txt")"
  printf '%s\n' "$$" > "$PID_FILE.tmp"
  mv "$PID_FILE.tmp" "$PID_FILE"
  log "load at start: $(cut -d' ' -f1-3 /proc/loadavg)"
  cd "$WORKDIR/src" || { printf 'EXIT 1\n'; exit 1; }

  local resume_args=() render_args=()
  if [ "$mode" = resume ]; then
    resume_args=(--resume "$session")
    render_args=(--resumed)
  fi

  # THE DEBATE DOES NOT OUTLIVE THIS PROCESS, and believing it did cost a truncated run that read
  # as a finished one. `claude -p` waits a bounded time for background tasks and then TERMINATES
  # them: "Background tasks still running after 600s; terminating". A research run is tens of
  # minutes, so the workflow is killed mid-debate — measured on `is 91 prime`, which died with a
  # lens's `mint` as its last event and no `sitting_close` after it: nine sitting spans opened,
  # eight closed, no chair verdict, no outcome, three gaps left OPEN. Nothing in the stream says
  # "truncated"; the board just stops, which is the same shape as a run that is still thinking.
  #
  # An earlier measurement found the workflow alive nine minutes after exit and concluded it
  # survives. Nine minutes is 540s — INSIDE the ceiling. The measurement never reached the boundary
  # it was taken to have tested.
  #
  # 0 means wait indefinitely, which is what a run that is the whole point of the process needs.
  #
  # CLAUDE WRITES THE RAW STREAM TO A FILE, AND THE RENDERER TAILS THE FILE, so the view cannot harm
  # the capture. Measured on m37's resume: with claude piped into the renderer, the renderer exited on
  # the session's first `result` event and left the debate writing to a pipe with no reader. A seat's
  # tool that outlives a killed claude holds no pipe here either: the tail ends when claude does, so
  # the EXIT line does not wait on it.
  : > "$raw"
  if [ "$HARNESS" = "agy" ]; then
    agy -p "$prompt" --model "$AGY_MODEL" \
      --output-format stream-json --dangerously-skip-permissions --print-timeout 0 </dev/null >>"$raw" &
  else
    CLAUDE_CODE_PRINT_BG_WAIT_CEILING_MS=0 CLAUDE_CODE_DISABLE_ACCOUNT_DIALOG=1 CLAUDE_CODE_WORKFLOW_MAX_CONCURRENT_AGENTS="$CONCURRENT_AGENTS" \
      claude -p "${resume_args[@]+"${resume_args[@]}"}" "$prompt" \
        --output-format stream-json --verbose --permission-mode "$PERMISSION_MODE" </dev/null >>"$raw" &
  fi
  local claude_pid=$!
  # A signal to this process ends the run with its line written, rather than leaving claude behind
  # with nobody to report it. `wait` returns early on a trapped signal, hence the loop.
  trap 'kill -TERM "$claude_pid" 2>/dev/null' TERM HUP
  tail -n +1 -f --pid="$claude_pid" "$raw" | python3 "$REPO/scripts/universe-stream.py" "${render_args[@]+"${render_args[@]}"}" &
  local render_pid=$!

  wait "$claude_pid"
  local claude_rc=$?
  while kill -0 "$claude_pid" 2>/dev/null; do
    wait "$claude_pid"
    claude_rc=$?
  done
  wait "$render_pid"
  local render_rc=$?

  # WHAT THE KILLED CLAUDE LEFT BEHIND ENDS WITH IT. A seat's tool still running after its lead died
  # would go on writing to the record under a resume, and would read as a live run to process_state.
  trap '' TERM
  pkill -TERM -s "$$" 2>/dev/null
  if [ "$HARNESS" = "agy" ]; then
    rm -f "$WORKDIR/home/.gemini/antigravity-cli/antigravity-oauth-token"
  fi

  # BOTH ARMS, because they fail differently and the second one is the one that matters. claude's
  # status says the process produced an answer; the renderer's says the ENGINE RAN. A universe whose
  # plugins did not load exits 0 on the first and 2 on the second.
  local rc=$claude_rc
  [ "$claude_rc" -eq 0 ] && rc=$render_rc
  log "$HARNESS exit $claude_rc, renderer exit $render_rc — $out"
  log "load at end: $(cut -d' ' -f1-3 /proc/loadavg)"
  # THE LAST LINE, AND THE ONE AN OPERATOR WAITS ON. Absent, the supervisor itself was killed.
  printf 'EXIT %d\n' "$rc"
  exit "$rc"
}

# WHAT THE DEBATE ITSELF IS DOING, as against what the harness is doing. The stream shows the
# workflow's dispatch; this shows the board — which is the thing a human actually wants to know. Reads the
# record READ-ONLY so it can never disturb a live run.
#
# The process state is read BEFORE the board. An outcome is written before the process ends, so a
# process read as dead cannot be paired with a board read too early to hold its outcome.
#
# It stops when the process has ended, since the board can no longer move, and takes the board's
# status: 3 is TRUNCATED.
cmd_watch() {
  universe_env; clear_seat_env
  local every="${1:-15}" state rc
  while true; do
    state="$(process_state)"
    python3 "$REPO/scripts/universe-board.py" "$WORKDIR/src" --process "$state" --detail "$(process_detail)" \
      --resume "$0 --dir $WORKDIR resume"
    rc=$?
    [ "$state" = dead ] && return "$rc"
    sleep "$every"
  done
}

cmd_shell() {
  refuse_instructions_above_project "shell"
  universe_env; clear_seat_env
  guard_no_live_run "open a shell"
  local src="$WORKDIR/src"; mkdir -p "$src"
  if [ "$HARNESS" = "agy" ]; then
    local agy_tok="$WORKDIR/home/.gemini/antigravity-cli/antigravity-oauth-token"
    local cleanup_cmd
    printf -v cleanup_cmd 'rm -f %q %q' "$WORKDIR/shell.pid" "$agy_tok"
    # shellcheck disable=SC2064 # intentional: expand function-local paths at trap registration time
    trap "$cleanup_cmd" EXIT
    lend_agy_access_token
    printf '%s\n' "$$" > "$WORKDIR/shell.pid"
    ( cd "$src" && agy )
    return $?
  fi
  lend_access_token
  printf '%s\n' "$$" > "$WORKDIR/shell.pid"
  local cleanup_cmd
  printf -v cleanup_cmd 'rm -f %q' "$WORKDIR/shell.pid"
  # shellcheck disable=SC2064 # intentional: expand path at trap registration time
  trap "$cleanup_cmd" EXIT
  ( cd "$src" && exec claude )
}

case "${1:-}" in
  build)  shift; cmd_build "$@" ;;
  run)    shift; cmd_run "$@" ;;
  resume) shift; cmd_resume "$@" ;;
  _supervise) shift; cmd_supervise "$@" ;;
  shell)  shift; cmd_shell "$@" ;;
  watch)  shift; cmd_watch "$@" ;;
  doctor) shift; cmd_doctor "$@" ;;
  *) sed -n '/^# Usage:/,/^set -uo/{/^set -uo/d;p;}' "${BASH_SOURCE[0]}"; exit 2 ;;
esac
