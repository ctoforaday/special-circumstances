# shellcheck shell=bash
# pins.sh: git_record, the shell reader of native/feov-embed/PINS.txt's source records, `git <commit> <name> <url>`,
# and the two fetches by those records: fetch_git, a repository at its pinned commit, and unpack_pinned, a pinned
# archive unpacked. native/feov-embed/build.sh sources it; nativesrc's TestTheShellReaderReadsTheGitRecords and
# TestTheEngineSourcesAreThePinsAtEveryBuild drive it. It needs EMBED_PINS, the PINS.txt it reads, and die;
# unpack_pinned also needs native/pins.sh's fetch_pinned, WORK, CM (a cmake) and mp.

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

fetch_git() { # fetch_git <name> <dir>: the pinned commit of <name> in <dir>, its tree exactly that commit's
	local name="$1" dir="$2" rec sha url dirt
	rec="$(git_record "$name")"
	sha="${rec% *}"
	url="${rec#* }"
	if [ ! -d "$dir/.git" ]; then
		mkdir -p "$dir"
		git -C "$dir" init -q
		git -C "$dir" config core.longpaths true # TensorFlow's and protobuf's trees run past 260 characters on Windows
		git -C "$dir" remote add origin "$url"
	fi
	if [ "$(git -C "$dir" rev-parse -q --verify HEAD 2>/dev/null)" != "$sha" ]; then
		git -C "$dir" fetch -q --depth 1 origin "$sha" || git -C "$dir" fetch -q origin
	fi
	# Every build, a reused checkout included: the commit's tree and nothing else. tflite's eigen.cmake empties three
	# of eigen's CMakeLists.txt at configure, so a reused eigen checkout is never clean before this. LiteRT keeps
	# prebuilt libraries for other platforms in Git LFS; the build reads none of them, so their pointers stay
	# (GIT_LFS_SKIP_SMUDGE) and nothing is downloaded from LFS storage.
	GIT_LFS_SKIP_SMUDGE=1 git -C "$dir" -c advice.detachedHead=false checkout -q -f "$sha"
	git -C "$dir" clean -q -ffdx
	[ "$(git -C "$dir" rev-parse HEAD)" = "$sha" ] || die "$url: HEAD is not the pinned $sha"
	dirt="$(GIT_LFS_SKIP_SMUDGE=1 git -C "$dir" status --porcelain --untracked-files=all --ignored)"
	[ -z "$dirt" ] || die "$dir: the checkout of $name differs from $sha: $(printf '%s' "$dirt" | head -n 5 | tr '\n' ' ')"
	echo "source $name $url $sha"
}

unpack_pinned() { # unpack_pinned <file> <dir>: the archive <file> of PINS.txt, its sha256 checked, unpacked afresh as <dir>
	local file="$1" dir="$2" t="$2.part" top
	fetch_pinned "$file" "$EMBED_PINS" "$WORK/src"
	rm -rf "$t" "$dir"
	mkdir -p "$t"
	(cd "$t" && "$CM" -E tar xf "$(mp "$WORK/src/$file")") || die "unpacking $file failed"
	top="$(find "$t" -mindepth 1 -maxdepth 1)"
	[ -d "$top" ] && [ "$(printf '%s\n' "$top" | wc -l)" = 1 ] || die "$file does not unpack to one directory"
	mv "$top" "$dir"
	rm -rf "$t"
}
