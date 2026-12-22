# shellcheck shell=bash
# pins.sh: git_record, the shell reader of native/feov-embed/PINS.txt's source records, `git <commit> <name> <url>`.
# native/feov-embed/build.sh sources it; nativesrc's TestTheShellReaderReadsTheGitRecords drives it. It needs
# EMBED_PINS, the PINS.txt it reads, and die.

git_record() { # git_record <name>: "<commit> <url>" of the one git record naming <name>; refuses a malformed record
	local line n=0 out="" f
	while IFS= read -r line; do
		line="${line%$'\r'}"
		read -r -a f <<<"$line"
		[ "${#f[@]}" -gt 0 ] && [ "${f[0]}" = git ] || continue
		[ "${#f[@]}" -eq 4 ] || die "$EMBED_PINS: a git record is git <commit> <name> <url>, got ${#f[@]} fields: $line"
		[[ "${f[1]}" =~ ^[0-9a-f]{40}$ ]] || die "$EMBED_PINS: ${f[2]}'s commit is not 40 lowercase hex: ${f[1]}"
		case "${f[3],,}" in *github.com/microsoft*) die "$EMBED_PINS: refusing a github.com/microsoft source: ${f[3]}" ;; esac
		[ "${f[2]}" = "$1" ] || continue
		n=$((n + 1))
		out="${f[1]} ${f[3]}"
	done <"$EMBED_PINS"
	[ "$n" = 1 ] || die "$EMBED_PINS holds $n git records for $1, want exactly one"
	echo "$out"
}
