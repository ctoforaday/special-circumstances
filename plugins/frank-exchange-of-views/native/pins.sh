# shellcheck shell=bash
# pins.sh: the shell readers of the download records PINS.txt files hold, `<sha256> <file> <url>`, and the fetch that
# checks a file against its record. native/build.sh sources it; nativesrc's TestTheShellPinReadersReadTheRecords
# drives it. It needs die, sha256sum, and curl (or gh, for a GitHub release asset) to download.

pin_record() { # pin_record <file> <manifest>: "<sha256> <url>" of the one record of <file>; refuses none, several, or a bad sha256
	local line n=0 out="" f
	while IFS= read -r line; do
		line="${line%$'\r'}"
		read -r -a f <<<"$line"
		[ "${#f[@]}" -gt 0 ] && [ "${f[0]:0:1}" != "#" ] && [ "${#f[@]}" -ge 2 ] && [ "${f[1]}" = "$1" ] || continue
		[ "${#f[@]}" -eq 3 ] || die "$2: a download record is <sha256> <file> <url>, got ${#f[@]} fields: $line"
		[[ "${f[0]}" =~ ^[0-9a-f]{64}$ ]] || die "$2: $1's sha256 is not 64 lowercase hex: ${f[0]}"
		n=$((n + 1))
		out="${f[0]} ${f[2]}"
	done <"$2"
	[ "$n" = 1 ] || die "$2 holds $n records for $1, want exactly one"
	echo "$out"
}

fetch_pinned() { # fetch_pinned <file> <manifest> <destdir>: <destdir>/<file>, downloaded when absent, its sha256 checked every time
	local file="$1" manifest="$2" dest="$3/$1" rec sha url got
	rec="$(pin_record "$file" "$manifest")"
	sha="${rec% *}"
	url="${rec#* }"
	if [ ! -f "$dest" ]; then
		echo "fetching $file"
		local fetched=0
		if command -v gh >/dev/null 2>&1 && [[ "$url" =~ github\.com/([^/]+)/([^/]+)/releases/download/([^/]+)/(.+) ]]; then
			local owner="${BASH_REMATCH[1]}"
			local repo="${BASH_REMATCH[2]}"
			local tag="${BASH_REMATCH[3]}"
			local asset="${BASH_REMATCH[4]}"
			if gh release download "$tag" -R "$owner/$repo" -p "$asset" -D "$3" 2>/dev/null && [ -f "$dest" ]; then
				fetched=1
			fi
		fi
		if [ "$fetched" -eq 0 ]; then
			# Windows' curl (schannel) refuses a certificate whose revocation it cannot check, and an egress block
			# leaves the revocation servers unreachable. The file is held to its pinned sha256 below whatever TLS
			# says, so there it accepts a revocation check that cannot be made.
			local tls=()
			case "$(uname -s)" in MINGW* | MSYS* | CYGWIN*) tls=(--ssl-revoke-best-effort) ;; esac
			curl -fsSL "${tls[@]}" --retry 5 --retry-all-errors --connect-timeout 20 --max-time 600 -o "$dest.part" "$url" ||
				die "downloading $file from $url failed"
			mv "$dest.part" "$dest"
		fi
	fi
	got="$(sha256sum "$dest")"
	got="${got%% *}"
	got="${got#\\}"
	[ "$got" = "$sha" ] || die "$file has sha256 $got; $manifest pins $sha"
}
