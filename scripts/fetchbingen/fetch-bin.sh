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
#   sh fetch-bin.sh fetch          download, verify and install every missing binary, all or none,
#                                  then prune
#   sh fetch-bin.sh prune          remove from a complete install's libexec/ each file this release
#                                  does not install, as sc-doctor -fix asks for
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
	if [ "${1:-}" = prune ]; then
		printf 'fetch-bin.sh: removing nothing from a source tree, whose libexec/ holds its developer'"'"'s builds (%s)\n' "$ROOT" >&2
	else
		printf 'fetch-bin.sh: refusing to fetch release binaries into source tree (%s)\n' "$ROOT" >&2
	fi
	exit 0
fi

STATE=
[ -n "$ROOT" ] && STATE="$ROOT/.fetch"
BASE_URL=${SC_RELEASE_BASE_URL:-https://github.com/ctoforaday/special-circumstances/releases/download}
# An ASSETS line read from a CRLF checkout ends in a carriage return, which is no part of the name.
CR=$(printf '\r')
NL='
'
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

# own_lock records this process as the holder of the lock it has taken, and cleans up at exit.
own_lock() {
	# The lock records its holder, so a later hook can tell a slow fetch from a dead one, and so
	# this fetch removes only a lock it still owns.
	printf '%s\n' "$$" >"$STATE/lock/pid" 2>/dev/null || {
		echo "fetch-bin: lost $STATE/lock before it could record its holder" >&2
		exit 1
	}
	TMP="$STATE/tmp.$$"
	trap 'rm -rf "$TMP"; [ "$(cat "$STATE/lock/pid" 2>/dev/null)" = "$$" ] && rm -rf "$STATE/lock"' EXIT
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

# release_files sets FILES to what this plugin's release installs in libexec/, one per line:
# `1 <name>` for an executable, by its name without .exe, and `0 <file>` for a file an ASSETS line
# names, whose release asset has the same name. The executables are the directories under tools/cmd,
# the list the release job builds and the doctor checks, and the helpers, native/*/ holding an
# ASSETS file. A list it cannot read whole is a failure with the cause in WHY, never a shorter list.
release_files() {
	FILES=
	WHY=
	for d in "$ROOT"/tools/cmd/*/; do
		[ -d "$d" ] || continue
		d=${d%/}
		FILES="${FILES}1 ${d##*/}$NL"
	done
	for a in "$ROOT"/native/*/ASSETS; do
		[ -e "$a" ] || [ -L "$a" ] || continue
		if [ ! -f "$a" ] || [ ! -r "$a" ]; then
			WHY="cannot read $a"
			return 1
		fi
		h=${a%/ASSETS}
		FILES="${FILES}1 ${h##*/}$NL"
		while read -r file rest || [ -n "$file" ]; do
			file=${file%"$CR"} rest=${rest%"$CR"}
			case "$file" in
			'' | \#*) continue ;;
			*/* | *\\* | . | ..) bad=1 ;;
			*) bad=$rest ;;
			esac
			if [ -n "$bad" ]; then
				WHY="$a: $file${rest:+ $rest} is not one file name, which is what a line holds"
				return 1
			fi
			FILES="${FILES}0 $file$NL"
		done <"$a"
	done
	return 0
}

# installed <1|0> <name> succeeds when a FILES entry is in libexec/.
installed() {
	if [ "$1" = 1 ]; then
		[ -x "$ROOT/libexec/$2$ext" ]
	else
		[ -f "$ROOT/libexec/$2" ]
	fi
}

# up_to_date succeeds when every file of the release is installed AND came from this plugin's own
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
	release_files || return 1
	while read -r is_exec n; do
		[ -n "$n" ] || continue
		installed "$is_exec" "$n" || return 1
	done <<EOF
$FILES
EOF
	return 0
}

# note prints one line of what this script did, stamped with the time.
note() {
	printf '%s fetch-bin: %s\n' "$(date -u +%Y-%m-%dT%H:%M:%SZ)" "$1"
}

# named succeeds when a list like FILES holds the entry.
named() { # named <list> <entry>
	case "$NL$1" in
	*"$NL$2$NL"*) return 0 ;;
	esac
	return 1
}

# lower folds case, for file systems that match names without it.
lower() {
	printf '%s' "$1" | tr '[:upper:]' '[:lower:]'
}

# kept succeeds when a file of this name stays in libexec/: every name in FILES, an executable with
# and without .exe whatever the platform (a Windows `go build -o` writes the name it is given), each
# of those followed by ~, where the Go toolchain moves a Windows executable that is running, and any
# spelling of them that differs in case alone, which such a file system may keep from the file it
# replaced. A name spelled as FILES spells it stays whatever tr answers, and when the case cannot be
# folded, every file stays.
kept() {
	k=${1%\~}
	if named "$FILES" "0 $k" || named "$FILES" "1 ${k%.exe}"; then
		return 0
	fi
	k=$(lower "$k")
	folded=$(lower "$FILES")
	if [ -z "$k" ] || [ -z "$folded" ]; then
		return 0
	fi
	named "$folded$NL" "0 $k" || named "$folded$NL" "1 ${k%.exe}"
}

# prune removes from libexec/ the files this release does not install, which an earlier release left
# in a plugin directory updated in place. It removes only a regular file directly in this plugin's
# own libexec/ whose name kept refuses: never a symlink, a directory or anything under one, or a
# name starting with a dot. It removes nothing, and says why, unless FILES is whole, names a command,
# and is every file of the release .fetch/installed names, each installed. fetch gives it the
# release's SHA256SUMS too: a file published for this platform that FILES does not name means the
# plugin directory is not whole. A file that cannot be removed is reported and left.
#
# Its caller holds the lock.
prune() { # prune [<SHA256SUMS>]
	lib="$ROOT/libexec"
	keep="removed nothing from $lib:"
	if ! release_files; then
		note "$keep $WHY"
		return 0
	fi
	commands=0
	for d in "$ROOT"/tools/cmd/*/; do
		[ -d "$d" ] && commands=1 && break
	done
	if [ "$commands" = 0 ]; then
		note "$keep no command is listed under $ROOT/tools/cmd"
		return 0
	fi
	for p in "$ROOT"/native/*/PINS.txt; do
		if [ -e "$p" ] && [ ! -e "${p%/PINS.txt}/ASSETS" ]; then
			note "$keep ${p%/PINS.txt} has no ASSETS file"
			return 0
		fi
	done
	if ! up_to_date; then
		note "$keep it does not hold a complete install of $(tag_of)"
		return 0
	fi
	if [ -L "$lib" ] || [ ! -d "$lib" ]; then
		note "$keep it is not a directory of this plugin's own"
		return 0
	fi
	if [ -n "${1:-}" ]; then
		while read -r _ a _; do
			a=${a#\*}
			case "$a" in
			'') continue ;;
			*"_${os}_${arch}${ext}") entry="1 ${a%"_${os}_${arch}${ext}"}" ;;
			*_linux_* | *_darwin_* | *_windows_*) continue ;;
			*) entry="0 $a" ;;
			esac
			if ! named "$FILES" "$entry"; then
				note "$keep the release publishes $a, which nothing under $ROOT names"
				return 0
			fi
		done <"$1"
	fi
	for f in "$lib"/*; do
		if [ -L "$f" ] || [ ! -f "$f" ] || kept "${f##*/}"; then
			continue
		fi
		if rm -f -- "$f" 2>/dev/null && [ ! -e "$f" ]; then
			note "removed $f, which $(tag_of) does not install"
		else
			note "could not remove $f, which $(tag_of) does not install"
		fi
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
	note "FAILED: $1"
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
	own_lock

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

	release_files || fail "$WHY"
	# An asset already installed FROM THIS TAG is left alone: a running .exe cannot be replaced
	# on Windows, and refetching what is already correct is waste. When the stamp names another
	# release, or none, every binary is fetched: a stale one is as wrong as a missing one, and
	# that is the whole reason `ensure` exists.
	stale=1
	[ "$(cat "$STATE/installed" 2>/dev/null)" = "$tag" ] && stale=0
	mkdir -p "$TMP" || fail "cannot create $TMP"
	missing=
	while read -r is_exec n; do
		[ -n "$n" ] || continue
		if [ "$stale" = 0 ] && installed "$is_exec" "$n"; then
			continue
		fi
		missing="$missing $n"
		if [ "$is_exec" = 1 ]; then
			printf '1 %s %s %s\n' "${n}_${os}_${arch}${ext}" "$n$ext" "$n" >>"$TMP/tasks"
		else
			printf '0 %s %s %s\n' "$n" "$n" "$n" >>"$TMP/tasks"
		fi
	done <<EOF
$FILES
EOF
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
	note "installed$missing from $tag"
	prune "$TMP/SHA256SUMS"
}

# prune_only is `prune` on its own: it takes the lock, so no fetch is installing while it looks.
prune_only() {
	if [ -z "$ROOT" ] || [ ! -d "$STATE" ]; then
		note "removed nothing from $ROOT/libexec: no fetch or doctor has installed a release there"
		return 0
	fi
	if ! take_lock; then
		note "removed nothing from $ROOT/libexec: another fetch holds $STATE/lock"
		return 0
	fi
	own_lock
	prune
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
prune)
	prune_only
	exit 0
	;;
*)
	echo "usage: sh fetch-bin.sh hook <Event> | sh fetch-bin.sh ensure <Event> | sh fetch-bin.sh fetch | sh fetch-bin.sh prune" >&2
	exit 2
	;;
esac
