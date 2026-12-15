# shellcheck shell=sh
# fetch-bin.sh installs this plugin's hook binaries from the plugin's own GitHub release.
#
# A plugin install copies text, never binaries, so every new cache version starts with no
# libexec/. Each hook's guard runs this script when its binary is missing:
#
#   sh fetch-bin.sh hook <Event>   start a background fetch unless one is running, and tell the
#                                  human when <Event> is one whose message Claude Code displays
#   sh fetch-bin.sh ensure <Event> the same, but only when the installed binaries are NOT this
#                                  plugin's version — silent and free when they are
#   sh fetch-bin.sh fetch          download, verify and install every missing binary, all or none
#
# The release is the tag <name>--v<version>, both read from .claude-plugin/plugin.json — never
# "latest", which is whichever plugin tagged most recently. Every file is checked against the
# release's SHA256SUMS before it is made executable. State lives in ${CLAUDE_PLUGIN_ROOT}/.fetch/,
# never in libexec/, so nothing that lists libexec/ mistakes it for a binary; .fetch/installed holds the
# TAG a successful install came from, and is what `ensure` compares against plugin.json.
#
# `hook` always exits 0 and never waits on the network: a guard must not fail or slow a tool call.

ROOT=${CLAUDE_PLUGIN_ROOT:-${PLUGIN_ROOT:-$(CDPATH= cd -- "$(dirname -- "$0")/.." && pwd)}}
SELF=$0

# A DEVELOPMENT CHECKOUT IS NEVER HEALED: its libexec/ holds what `go build` made from the tree, and a
# release fetched over it would run hooks the tree does not contain. A checkout is plugins/<name>/
# under a repository root holding both the marketplace manifest and scripts/. tools/go.mod marks
# nothing: every installed plugin carries it. An installed root's ../../ is the marketplace's cache
# directory, and a universe's staged marketplace has the manifest but no scripts/, so neither is a
# checkout here.
if [ -f "$ROOT/../../.claude-plugin/marketplace.json" ] && [ -d "$ROOT/../../scripts" ]; then
	printf 'fetch-bin.sh: refusing to fetch release binaries into source tree (%s)\n' "$ROOT" >&2
	exit 0
fi

STATE=
[ -n "$ROOT" ] && STATE="$ROOT/.fetch"
BASE_URL=${SC_RELEASE_BASE_URL:-https://github.com/ctoforaday/special-circumstances/releases/download}
# An ASSETS line read from a CRLF checkout ends in a carriage return; fetch strips it, so the last
# arch field names the release asset, not the asset plus \r. up_to_date reads only the first field.
CR=$(printf '\r')
EVENT=
DISPLAYING=0

IS_ANTIGRAVITY=0
if [ ! -t 0 ]; then
	RAW_SNIFF=$(head -n 20 2>/dev/null || true)
	case "$RAW_SNIFF" in
	*conversationId* | *workspacePaths* | *toolCall* | *artifactDirectoryPath* | *stepIdx* | *invocationNum*)
		IS_ANTIGRAVITY=1
		;;
	esac
fi

# field prints a top-level string field of plugin.json, or nothing. Top level is the two-space
# indent: author.name sits deeper and must not answer for name.
field() {
	if [ -n "$ROOT" ] && [ -f "$ROOT/.claude-plugin/plugin.json" ]; then
		sed -n "s/^  \"$1\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\".*/\1/p" "$ROOT/.claude-plugin/plugin.json" | head -n 1
	elif [ -n "$ROOT" ] && [ -f "$ROOT/.antigravity-plugin/plugin.json" ]; then
		sed -n "s/^  \"$1\"[[:space:]]*:[[:space:]]*\"\([^\"]*\)\".*/\1/p" "$ROOT/.antigravity-plugin/plugin.json" | head -n 1
	fi
}

# clean makes text safe inside a JSON string: it drops double quotes and backslashes (octal 042,
# 134) and turns line breaks and tabs into spaces.
clean() {
	tr -d '\042\134' | tr '\n\r\t' '   '
}

# older_than <path> <minutes> succeeds when path exists and was modified more than minutes ago.
older_than() {
	[ -e "$1" ] && [ -n "$(find "$1" -maxdepth 0 -mmin +"$2" 2>/dev/null)" ]
}

# speak <kind> <message> is the one speaking rule: only a displaying event speaks, and each kind
# of message at most once per 10 minutes across every event. Kinds are throttled apart so an
# "installing" message cannot hide the failure that follows it. A non-displaying event never
# prints to stdout.
speak() {
	[ "$DISPLAYING" = 1 ] || return 0
	if [ -n "$STATE" ] && [ -d "$STATE" ]; then
		mark="$STATE/notified.$1"
		if [ -e "$mark" ] && ! older_than "$mark" 10; then
			return 0
		fi
		: >"$mark" 2>/dev/null
	fi
	m=$(printf '%s' "$2" | clean)
	if [ "$IS_ANTIGRAVITY" = 1 ]; then
		if [ "$EVENT" = SessionStart ] || [ "$EVENT" = PreInvocation ]; then
			printf '{"injectSteps":[{"systemMessage":{"systemMessage":"%s"}}]}\n' "$m"
		elif [ "$EVENT" = PreToolUse ]; then
			printf '{"decision":"allow"}\n'
		elif [ "$EVENT" = PostToolUse ]; then
			printf '{}\n'
		fi
		return 0
	fi
	if [ "$EVENT" = SessionStart ]; then
		printf '{"systemMessage":"%s","hookSpecificOutput":{"hookEventName":"SessionStart","additionalContext":"%s"}}\n' "$m" "$m"
	else
		printf '{"systemMessage":"%s"}\n' "$m"
	fi
}

# holder_alive succeeds when the lock names a process that is still running.
holder_alive() {
	pid=$(cat "$STATE/lock/pid" 2>/dev/null)
	[ -n "$pid" ] && kill -0 "$pid" 2>/dev/null
}

# take_lock succeeds when this process now holds the lock. A lock whose holder is running is held
# however old it is: a slow download must not be joined by a second one. A lock whose recorded
# holder has gone, or that recorded none within 10 minutes, belongs to a fetch that died.
take_lock() {
	mkdir "$STATE/lock" 2>/dev/null && return 0
	holder_alive && return 1
	if [ -f "$STATE/lock/pid" ] || older_than "$STATE/lock" 10; then
		rm -rf "$STATE/lock"
		mkdir "$STATE/lock" 2>/dev/null && return 0
	fi
	return 1
}

# start_fetch runs `fetch` detached, with every stream off the hook's, so the hook returns now.
start_fetch() {
	if command -v nohup >/dev/null 2>&1; then
		SC_FETCH_LOCKED=1 nohup sh "$SELF" fetch </dev/null >>"$STATE/log" 2>&1 &
	else
		(SC_FETCH_LOCKED=1 sh "$SELF" fetch </dev/null >>"$STATE/log" 2>&1 &)
	fi
}

# tag_of prints this plugin's release tag, or nothing when plugin.json cannot answer.
tag_of() {
	n=$(field name)
	v=$(field version)
	[ -n "$n" ] && [ -n "$v" ] && printf '%s--v%s' "$n" "$v"
}

# up_to_date succeeds when every tools/cmd binary is installed AND came from this plugin's own
# release.
#
# THE STAMP IS THE TAG, NEVER A COMMIT. sc-doctor's staleness compares a binary's build stamp with
# the install record's gitCommitSha — whatever main was when the plugin was copied — so it reports
# stale on a current box whenever main moves after a tag without touching tools/. A tag compared
# against plugin.json cannot drift that way, and `ensure` would refetch every session if it could.
#
# A matching stamp does not excuse a missing binary: deleted or un-executable must still heal, or a
# corrupt install stays broken for as long as the stamp says it is fine.
up_to_date() {
	want=$(tag_of)
	[ -n "$want" ] || return 1
	[ "$(cat "$STATE/installed" 2>/dev/null)" = "$want" ] || return 1
	ext=
	case "$(uname -s 2>/dev/null)" in MINGW* | MSYS* | CYGWIN*) ext=.exe ;; esac
	for d in "$ROOT"/tools/cmd/*/; do
		[ -d "$d" ] || continue
		[ -x "$ROOT/libexec/$(basename "$d")$ext" ] || return 1
	done
	for a in "$ROOT"/native/*/ASSETS; do
		[ -f "$a" ] || continue
		h=$(basename "$(dirname "$a")")
		[ -x "$ROOT/libexec/$h$ext" ] || return 1
		while read -r file rest || [ -n "$file" ]; do
			[ -n "$file" ] || continue
			case "$file" in \#*) continue ;; esac
			[ -f "$ROOT/libexec/$file" ] || return 1
		done <"$a"
	done
	return 0
}

hook() {
	EVENT=${1:-}
	case "$EVENT" in
	SessionStart | PreToolUse | PostToolUse | PostToolUseFailure | Stop | PreInvocation) DISPLAYING=1 ;;
	esac
	name=$(field name)
	version=$(field version)
	manual="run /prosthetic-conscience:doctor --fix"
	# Created before anything can speak, so every message below is throttled. Where it cannot be
	# created the message goes out unthrottled: a root nothing can write to is a state to see.
	if [ -n "$STATE" ] && ! mkdir -p "$STATE" 2>/dev/null; then
		m="${name:-a plugin} ${version}: hook binaries missing, and $STATE cannot be created, so they cannot install themselves. To install them, $manual."
		printf '%s\n' "$m" >&2
		speak failed "$m"
		return 0
	fi
	if [ -z "$name" ] || [ -z "$version" ]; then
		m="${name:-a plugin}: hook binaries missing, and its plugin.json gives no name or version to fetch them by. To install them, $manual."
		printf '%s\n' "$m" >&2
		speak failed "$m"
		return 0
	fi
	if [ -f "$STATE/failed" ] && ! older_than "$STATE/failed" 5; then
		speak failed "$name $version: installing its hook binaries failed ($(head -n 1 "$STATE/failed")). It retries in a few minutes; to install them now, $manual."
		return 0
	fi
	if take_lock; then
		start_fetch
	fi
	speak installing "$name $version: installing its hook binaries in the background; its hooks start working when that finishes."
	return 0
}

# fail records the cause where `hook` and the doctor read it, then exits; the EXIT trap removes
# the temp directory and the lock.
fail() {
	printf '%s\n' "$1" | clean >"$STATE/failed.tmp" && mv -f "$STATE/failed.tmp" "$STATE/failed"
	printf '%s fetch-bin: FAILED: %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1"
	exit 1
}

fetch() {
	[ -n "$ROOT" ] || {
		echo "fetch-bin: CLAUDE_PLUGIN_ROOT is not set" >&2
		exit 2
	}
	mkdir -p "$STATE" || exit 1
	if [ "${SC_FETCH_LOCKED:-}" != 1 ]; then
		take_lock || {
			echo "fetch-bin: another fetch holds $STATE/lock" >&2
			exit 1
		}
	fi
	# The lock records its holder, so a later hook can tell a slow fetch from a dead one, and so
	# this fetch removes only a lock it still owns.
	printf '%s\n' "$$" >"$STATE/lock/pid" 2>/dev/null || {
		echo "fetch-bin: lost $STATE/lock before it could record its holder" >&2
		exit 1
	}
	TMP="$STATE/tmp.$$"
	trap 'rm -rf "$TMP"; [ "$(cat "$STATE/lock/pid" 2>/dev/null)" = "$$" ] && rm -rf "$STATE/lock"' EXIT

	name=$(field name)
	version=$(field version)
	[ -n "$name" ] && [ -n "$version" ] || fail "plugin.json gives no name or version"
	command -v curl >/dev/null 2>&1 || fail "curl not found"
	if command -v sha256sum >/dev/null 2>&1; then
		sum="sha256sum"
	elif command -v shasum >/dev/null 2>&1; then
		sum="shasum -a 256"
	else
		fail "neither sha256sum nor shasum found"
	fi
	s=$(uname -s 2>/dev/null)
	m=$(uname -m 2>/dev/null)
	case "$s" in
	Linux) os=linux ;;
	Darwin) os=darwin ;;
	MINGW* | MSYS* | CYGWIN*) os=windows ;;
	*) fail "unsupported platform $s/$m" ;;
	esac
	case "$m" in
	x86_64 | amd64) arch=amd64 ;;
	arm64 | aarch64) arch=arm64 ;;
	*) fail "unsupported platform $s/$m" ;;
	esac
	ext=
	[ "$os" = windows ] && ext=.exe
	tag="$name--v$version"

	# The binaries are the directories under tools/cmd — the list the release job builds and the
	# doctor checks — plus helpers under native/*/ASSETS and extra files in those ASSETS files.
	# An asset already installed FROM THIS TAG is left alone: a running .exe cannot be replaced
	# on Windows, and refetching what is already correct is waste. When the stamp names another
	# release, or none, every binary is fetched: a stale one is as wrong as a missing one, and
	# that is the whole reason `ensure` exists.
	stale=1
	[ "$(cat "$STATE/installed" 2>/dev/null)" = "$tag" ] && stale=0
	mkdir -p "$TMP" || fail "cannot create $TMP"
	missing=
	for d in "$ROOT"/tools/cmd/*/; do
		[ -d "$d" ] || continue
		n=$(basename "$d")
		if [ "$stale" = 1 ] || [ ! -x "$ROOT/libexec/$n$ext" ]; then
			missing="$missing $n"
			printf '1 %s %s %s\n' "${n}_${os}_${arch}${ext}" "$n$ext" "$n" >>"$TMP/tasks"
		fi
	done
	for a in "$ROOT"/native/*/ASSETS; do
		[ -f "$a" ] || continue
		h=$(basename "$(dirname "$a")")
		if [ "$stale" = 1 ] || [ ! -x "$ROOT/libexec/$h$ext" ]; then
			missing="$missing $h"
			printf '1 %s %s %s\n' "${h}_${os}_${arch}${ext}" "$h$ext" "$h" >>"$TMP/tasks"
		fi
		while read -r file rest || [ -n "$file" ]; do
			file=${file%"$CR"} rest=${rest%"$CR"}
			[ -n "$file" ] || continue
			case "$file" in \#*) continue ;; esac
			arch_asset=
			for pair in $rest; do
				case "$pair" in
				${arch}=*)
					arch_asset="${pair#"${arch}="}"
					break
					;;
				esac
			done
			[ -n "$arch_asset" ] || fail "$file has no asset for $arch"
			if [ "$stale" = 1 ] || [ ! -f "$ROOT/libexec/$file" ]; then
				missing="$missing $file"
				printf '0 %s %s %s\n' "$arch_asset" "$file" "$file" >>"$TMP/tasks"
			fi
		done <"$a"
	done
	if [ -z "$missing" ]; then
		rm -f "$STATE/failed"
		return 0
	fi

	curl -fsSL --retry 2 --connect-timeout 20 --max-time 600 -o "$TMP/SHA256SUMS" "$BASE_URL/$tag/SHA256SUMS" ||
		fail "release $tag has no SHA256SUMS yet, or the network is unreachable"
	# Verify every asset before installing any, so libexec/ never holds part of a failed fetch.
	while read -r is_exec a dest name; do
		want=$(awk -v a="$a" '$2 == a || $2 == "*" a { print $1; exit }' "$TMP/SHA256SUMS")
		[ -n "$want" ] || fail "release $tag has no $a"
		curl -fsSL --retry 2 --connect-timeout 20 --max-time 600 -o "$TMP/$a" "$BASE_URL/$tag/$a" || fail "downloading $a from release $tag failed"
		got=$($sum "$TMP/$a" | awk '{ print $1 }')
		[ "$got" = "$want" ] || fail "checksum mismatch for $a from release $tag"
	done <"$TMP/tasks"
	mkdir -p "$ROOT/libexec" || fail "cannot create $ROOT/libexec"
	while read -r is_exec a dest name; do
		if [ "$is_exec" = 1 ]; then
			chmod 0755 "$TMP/$a" || fail "cannot install $name into $ROOT/libexec"
		fi
		if ! mv -f "$TMP/$a" "$ROOT/libexec/$dest"; then
			fail "cannot install $name into $ROOT/libexec"
		fi
	done <"$TMP/tasks"
	rm -f "$STATE/failed"
	printf '%s\n' "$tag" >"$STATE/installed"
	printf '%s fetch-bin: installed%s from %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$missing" "$tag"
}

case "${1:-}" in
hook)
	shift
	hook "$@"
	exit 0
	;;
ensure)
	# The version question, asked once per session instead of on every tool call: a stale binary is
	# as broken as a missing one, and a current one must cost nothing — no lock, no message, no
	# process spawned.
	shift
	up_to_date && exit 0
	hook "$@"
	exit 0
	;;
fetch)
	fetch
	exit 0
	;;
*)
	echo "usage: sh fetch-bin.sh hook <Event> | sh fetch-bin.sh ensure <Event> | sh fetch-bin.sh fetch" >&2
	exit 2
	;;
esac
