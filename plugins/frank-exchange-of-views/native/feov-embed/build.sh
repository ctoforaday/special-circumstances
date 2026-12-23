# shellcheck shell=bash
# feov-embed/build.sh: feov-embed over LiteRT's tflite/ CMake build (target tensorflow-lite) with the XNNPACK delegate,
# static, for one release target. native/build.sh sources it inside its feov-embed branch and nowhere else, after it
# has read the target and the pins and, on every target but Windows, set up the pinned zig and cmake:
#   linux-amd64, linux-arm64, darwin-arm64: cross-built on linux-x86_64 with zig; -static on Linux.
#   windows-amd64, windows-arm64: MSVC on the target's own runner, static CRT, the generator from vswhere.
# With PROBE set (native/build.sh's --probe <file.cpp>), it links that source in place of main.cpp and frame.cpp
# into <outdir>/probe[.exe], and skips the helper's assets and staticproof: the model workflow's probe legs build so.
#
# Every source is a record of feov-embed/PINS.txt: a `git <commit> <name> <url>` checked out at that commit, its tree
# exactly the commit's, or an archive checked against its sha256 and unpacked afresh. The engine's configure and build
# then run offline (offline below), so a fetch its CMake would make fails instead of reaching the network; and a
# configure that left a fetch script behind is refused before anything compiles (check_fetches).

EMBED_PINS="$NATIVE_DIR/feov-embed/PINS.txt"
mp() { if [ "$OS" = windows ]; then cygpath -m "$1"; else echo "$1"; fi; } # a path as CMake on this host reads it

# ---- Sources, by commit ---------------------------------------------------------------------------------------
# git_record, the shell reader of PINS.txt's git records (nativesrc.GitPins is the Go one), and fetch_git and
# unpack_pinned, which fetch by them.
# shellcheck disable=SC1091 # sourced by path; it is checked on its own
. "$NATIVE_DIR/feov-embed/pins.sh"

# offline <command...>: the command with no way to fetch. git refuses every transport but a local path; curl, which
# CMake's file(DOWNLOAD) and ExternalProject's downloads go through, is pointed at a proxy whose name does not
# resolve (.invalid), so no request leaves the machine. With FETCHCONTENT_FULLY_DISCONNECTED (DEFS), FetchContent
# fetches nothing either: a dependency PINS.txt does not feed has no source, and the configure fails.
# On Windows a variable's name is case-insensitive, and MSBuild fails (CMake then finds no compiler) when one name
# arrives in two cases, so there each is set once, upper-case, and its lower-case twin removed.
NOWHERE=http://feov-embed-offline.invalid:9
offline() {
	if [ "$OS" = windows ]; then
		env -u http_proxy -u https_proxy -u all_proxy -u no_proxy GIT_ALLOW_PROTOCOL=file HTTP_PROXY="$NOWHERE" \
			HTTPS_PROXY="$NOWHERE" ALL_PROXY="$NOWHERE" NO_PROXY= "$@"
	else
		env GIT_ALLOW_PROTOCOL=file http_proxy="$NOWHERE" https_proxy="$NOWHERE" HTTP_PROXY="$NOWHERE" \
			HTTPS_PROXY="$NOWHERE" all_proxy="$NOWHERE" ALL_PROXY="$NOWHERE" no_proxy= NO_PROXY= "$@"
	fi
}

check_fetches() { # check_fetches <cmake build dir>: refuses any fetch the configure made itself
	# The second line behind offline: every source the engine's configure would fetch is fed to it from PINS.txt
	# below, and the configure runs offline, so it fetches nothing. Run between configure and build: nothing is
	# compiled or linked until the build, which this refusal stops. CMake writes a script for each fetch it makes:
	# download-<name>.cmake for a URL, and <name>-gitclone.cmake (or gitclone-<name>.cmake) for a repository.
	local dir="$1" s found=""
	while IFS= read -r s; do
		found="$found $s"
		grep -hoE 'https?://[^" ]+|GIT_REPOSITORY[^)]*|clone[^)]*https?://[^" ]+' "$s" | grep -v cmake.org/licensing | sort -u | sed 's/^/  /' || true
	done < <(find "$dir" \( -name 'download-*.cmake' -o -name '*gitclone*.cmake' -o -name '*hgclone*.cmake' \))
	[ -z "$found" ] || die "the LiteRT configure fetched a source PINS.txt does not feed it:$found"
	echo "native/build.sh: the LiteRT configure fetched nothing; every source is fed from $EMBED_PINS"
}

if [ -z "$PROBE" ]; then fetch_assets; fi

# shellcheck disable=SC2034 # pins.sh's unpack_pinned reads it
CM="${CMAKE:-cmake}" # MSVC builds take the runner's cmake; every other build the pinned one native/build.sh unpacked
S="$WORK/src/git"
A="$WORK/src/archives"
mkdir -p "$S" "$A"
fetch_git litert "$S/litert"
fetch_git tensorflow "$S/tensorflow"
DEFS=(-DCMAKE_BUILD_TYPE=Release -DCMAKE_POLICY_VERSION_MINIMUM=3.5 -DTENSORFLOW_SOURCE_DIR="$(mp "$S/tensorflow")"
	-DFETCHCONTENT_FULLY_DISCONNECTED=ON)
# The repositories tflite's CMake fetches with FetchContent, each in place of that fetch.
for d in abseil-cpp flatbuffers eigen farmhash fp16_headers gemmlowp ml_dtypes cpuinfo ruy xnnpack protobuf; do
	fetch_git "$d" "$S/$d"
	DEFS+=("-DFETCHCONTENT_SOURCE_DIR_$(echo "$d" | tr '[:lower:]' '[:upper:]')=$(mp "$S/$d")")
done
# What the configure would otherwise download or clone through ExternalProject and FetchContent: FP16 (the commit
# fp16_headers pins), FXdiv (cloned by pthreadpool's CMake), pthreadpool (XNNPACK's), OouraFFT, on x86
# ARM_NEON_2_x86_SSE, and on arm64 KleidiAI (XNNPACK's, where it builds its Arm i8mm kernels).
fetch_git fxdiv "$S/fxdiv"
unpack_pinned pthreadpool-15a6644ba1c45f1acc16ac1e883efc3e56c6bed2.zip "$A/pthreadpool"
unpack_pinned OouraFFT-v1.0.tar.gz "$A/fft2d"
DEFS+=(-DFP16_SOURCE_DIR="$(mp "$S/fp16_headers")" -DFXDIV_SOURCE_DIR="$(mp "$S/fxdiv")"
	-DPTHREADPOOL_SOURCE_DIR="$(mp "$A/pthreadpool")" -DFETCHCONTENT_SOURCE_DIR_FFT2D="$(mp "$A/fft2d")")
if [ "$ARCH" = amd64 ]; then
	unpack_pinned ARM_NEON_2_x86_SSE-a15b489e1222b2087007546b4912e21293ea86ff.tar.gz "$A/neon2sse"
	DEFS+=(-DFETCHCONTENT_SOURCE_DIR_NEON2SSE="$(mp "$A/neon2sse")")
else
	unpack_pinned kleidiai-4bc7bd457930de119f8b826ecfdebfbd9c08cf8c.zip "$A/kleidiai"
	DEFS+=(-DKLEIDIAI_SOURCE_DIR="$(mp "$A/kleidiai")")
fi
DEFS+=(-DTFLITE_ENABLE_XNNPACK=ON -DTFLITE_ENABLE_GPU=OFF -DTFLITE_ENABLE_NNAPI=OFF -DTFLITE_ENABLE_EXTERNAL_DELEGATE=OFF
	-DTFLITE_ENABLE_INSTALL=OFF -DTFLITE_ENABLE_BENCHMARK_MODEL=OFF -DXNNPACK_BUILD_TESTS=OFF -DXNNPACK_BUILD_BENCHMARKS=OFF)
if [ "$OS" = windows ]; then DEFS+=(-DTFLITE_ENABLE_MMAP=OFF -DABSL_MSVC_STATIC_RUNTIME=ON); fi
# MSVC on arm64 has no arm_fp16.h and rejects XNNPACK's bf16 NEON initializers; those kernels are fp16/bf16 only, and
# the int8 dynamic-range model runs f32 and qd8 kernels.
if [ "$TARGET" = windows-arm64 ]; then
	DEFS+=(-DXNNPACK_ENABLE_ARM_FP16_SCALAR=OFF -DXNNPACK_ENABLE_ARM_FP16_VECTOR=OFF -DXNNPACK_ENABLE_ARM_BF16=OFF)
fi

# ---- The project: the engine as a subdirectory, so CMake resolves its whole static link ------------------------
P="$WORK/proj"
B="$WORK/b"
mkdir -p "$P"
if [ -n "$PROBE" ]; then
	EXE_NAME=probe
	EXE_SOURCES="\"$(mp "$PROBE")\""
else
	EXE_NAME=feov-embed
	EXE_SOURCES="\"$(mp "$NATIVE_DIR/feov-embed/main.cpp")\" \"$(mp "$NATIVE_DIR/frame/frame.cpp")\""
fi
LINKOPTS=""
case "$SYSNAME" in
Linux) LINKOPTS="-static -s -Wl,--gc-sections" ;;
Darwin) LINKOPTS="-s -Xlinker -x -Wl,-dead_strip" ;;
esac
cat >"$P/CMakeLists.txt" <<EOS
cmake_minimum_required(VERSION 3.24)
project(feovembed C CXX)
add_subdirectory("$(mp "$S/litert/tflite")" engine EXCLUDE_FROM_ALL)
add_executable($EXE_NAME $EXE_SOURCES)
target_compile_features($EXE_NAME PRIVATE cxx_std_20)
target_compile_definitions($EXE_NAME PRIVATE FEOV_HELPER_DIGEST=\"${DIGEST:-}\")
target_link_libraries($EXE_NAME PRIVATE tensorflow-lite)
if(MSVC)
  target_compile_options($EXE_NAME PRIVATE /Brepro)
  target_link_options($EXE_NAME PRIVATE /Brepro)
endif()
separate_arguments(EXE_LINKOPTS UNIX_COMMAND "$LINKOPTS")
target_link_options($EXE_NAME PRIVATE \${EXE_LINKOPTS})
if(EXE_EXTRA_LINKOPTS)
  target_link_options($EXE_NAME PRIVATE "SHELL:\${EXE_EXTRA_LINKOPTS}")
endif()
EOS

if [ -n "$PROBE" ]; then OUT_NAME="probe$EXT"; else OUT_NAME="${HELPER}_${OS}_${ARCH}${EXT}"; fi

if [ "$OS" = windows ]; then
	VSW="/c/Program Files (x86)/Microsoft Visual Studio/Installer/vswhere.exe"
	[ -f "$VSW" ] || die "vswhere.exe not found at $VSW"
	V=$("$VSW" -latest -products '*' -property installationVersion | tr -d '\r')
	case ${V%%.*} in
	17) GEN="Visual Studio 17 2022" ;;
	18) GEN="Visual Studio 18 2026" ;;
	*) die "Visual Studio version $V unknown" ;;
	esac
	case "$ARCH" in
	amd64) VS_ARCH="x64" ;;
	arm64) VS_ARCH="ARM64" ;;
	*) die "unsupported Windows architecture $ARCH" ;;
	esac
	echo "native/build.sh: Visual Studio $V; generator $GEN; arch $VS_ARCH; $(cmake --version | head -1)"
	offline cmake -S "$(mp "$P")" -B "$(mp "$B")" -G "$GEN" -A "$VS_ARCH" "${DEFS[@]}" \
		-DCMAKE_MSVC_RUNTIME_LIBRARY=MultiThreaded -DCMAKE_POLICY_DEFAULT_CMP0091=NEW
	check_fetches "$B"
	offline cmake --build "$(mp "$B")" --config Release --target "$EXE_NAME" -j "$J" -- -v:m
	cp "$B/Release/$EXE_NAME.exe" "$OUTDIR/$OUT_NAME"
	# What the executable imports, printed before staticproof judges it, so a refused import is named in the log. The
	# option is spelled -dependents: Git Bash rewrites a leading-slash argument into a Windows path.
	DUMPBIN="$("$VSW" -latest -products '*' -find '**/Hostx64/x64/dumpbin.exe' | head -n 1 | tr -d '\r')"
	if [ -n "$DUMPBIN" ] && [ -f "$DUMPBIN" ]; then
		"$DUMPBIN" -dependents "$(cygpath -w "$OUTDIR/$OUT_NAME")"
	else
		echo "native/build.sh: no dumpbin.exe under Visual Studio $V; the imports are not printed"
	fi
else
	# zig cc maps -march to a CPU name and rejects -march=armv8.2-a+dotprod and the like: the same request as zig CPU
	# features, where fp16 is "fullfp16".
	cat >"$WORK/bin/marchfix" <<'EOS'
for a; do shift; case $a in
  -march=armv8-a*) r=$(printf '%s' "${a#-march=armv8-a}" | sed 's/+fp16/+fullfp16/g'); set -- "$@" "-mcpu=generic$r" ;;
  -march=armv8.[0-9]-a*) v=${a#-march=armv8.}; n=${v%%-a*}; r=$(printf '%s' "${v#*-a}" | sed 's/+fp16/+fullfp16/g'); set -- "$@" "-mcpu=generic+v8_${n}a$r" ;;
  -march=armv9-a*) r=$(printf '%s' "${a#-march=armv9-a}" | sed 's/+fp16/+fullfp16/g'); set -- "$@" "-mcpu=generic+v9a$r" ;;
  -march=armv9.[0-9]-a*) v=${a#-march=armv9.}; n=${v%%-a*}; r=$(printf '%s' "${v#*-a}" | sed 's/+fp16/+fullfp16/g'); set -- "$@" "-mcpu=generic+v9_${n}a$r" ;;
  *) set -- "$@" "$a" ;; esac; done
EOS
	INC=""
	EXTRA=()
	if [ "$SYSNAME" = Darwin ]; then
		# abseil's cctz asks CoreFoundation for the local zone name on __APPLE__. zig has no macOS SDK, so the six
		# declarations it uses come from a shim header and a .tbd, and the link resolves them against CoreFoundation.
		INC="$WORK/inc"
		mkdir -p "$INC/CoreFoundation"
		cat >"$INC/CoreFoundation/CFTimeZone.h" <<'EOS'
#pragma once
#include <stdint.h>
#ifdef __cplusplus
extern "C" {
#endif
typedef const struct __CFTimeZone *CFTimeZoneRef;
typedef const struct __CFString *CFStringRef;
typedef const void *CFTypeRef;
typedef long CFIndex;
typedef uint32_t CFStringEncoding;
typedef unsigned char Boolean;
enum { kCFStringEncodingUTF8 = 0x08000100 };
CFTimeZoneRef CFTimeZoneCopyDefault(void);
CFStringRef CFTimeZoneGetName(CFTimeZoneRef tz);
CFIndex CFStringGetLength(CFStringRef theString);
CFIndex CFStringGetMaximumSizeForEncoding(CFIndex length, CFStringEncoding encoding);
Boolean CFStringGetCString(CFStringRef theString, char *buffer, CFIndex bufferSize, CFStringEncoding encoding);
void CFRelease(CFTypeRef cf);
#ifdef __cplusplus
}
#endif
EOS
		mkdir -p "$WORK/Frameworks/CoreFoundation.framework"
		printf -- "--- !tapi-tbd\ntbd-version: 4\ntargets: [ arm64-macos ]\ninstall-name: '/System/Library/Frameworks/CoreFoundation.framework/Versions/A/CoreFoundation'\ncurrent-version: 1.0\nexports:\n  - targets: [ arm64-macos ]\n    symbols: [ _CFRelease, _CFStringGetCString, _CFStringGetLength, _CFStringGetMaximumSizeForEncoding, _CFTimeZoneCopyDefault, _CFTimeZoneGetName ]\n...\n" \
			>"$WORK/Frameworks/CoreFoundation.framework/CoreFoundation.tbd"
		# CMake's Darwin binutils lookup refuses to configure ASM (XNNPACK) without install_name_tool, which only
		# rewrites shared-library install names; nothing here is a shared library.
		printf '#!/bin/sh\necho "install_name_tool stub: $*" >&2; exit 1\n' >"$WORK/bin/install_name_tool"
		chmod +x "$WORK/bin/install_name_tool"
		EXTRA+=("-DEXE_EXTRA_LINKOPTS=-F$WORK/Frameworks -framework CoreFoundation" -DCMAKE_OSX_ARCHITECTURES=arm64
			-DCMAKE_INSTALL_NAME_TOOL="$WORK/bin/install_name_tool")
	fi
	for t in cc c++; do
		{
			printf '#!/bin/sh\n'
			cat "$WORK/bin/marchfix"
			if [ -n "$INC" ]; then printf 'exec %q %s -target %s -isystem %q "$@"\n' "$ZIG" "$t" "$TRIPLE" "$INC"
			else printf 'exec %q %s -target %s "$@"\n' "$ZIG" "$t" "$TRIPLE"; fi
		} >"$WORK/bin/lite${t/c++/cxx}"
		chmod +x "$WORK/bin/lite${t/c++/cxx}"
	done
	export ZIG_GLOBAL_CACHE_DIR="$WORK/zig-cache" ZIG_LOCAL_CACHE_DIR="$WORK/zig-cache"
	# CMAKE_SYSTEM_NAME makes every zig build a cross build, and tflite then wants a host flatc (TFLITE_HOST_TOOLS_DIR):
	# built here from the pinned flatbuffers with the host's own compiler, c++.
	if [ ! -x "$WORK/flatc/flatc" ]; then
		offline "$CMAKE" -S "$S/flatbuffers" -B "$WORK/flatc" -DCMAKE_BUILD_TYPE=Release -DFLATBUFFERS_BUILD_TESTS=OFF \
			-DFLATBUFFERS_BUILD_FLATLIB=OFF -DFLATBUFFERS_BUILD_FLATHASH=OFF -DCMAKE_POLICY_VERSION_MINIMUM=3.5 \
			-DCMAKE_CXX_COMPILER=c++ >"$WORK/flatc.log" 2>&1 ||
			{ tail -40 "$WORK/flatc.log"; die "host flatc configure failed"; }
		offline "$CMAKE" --build "$WORK/flatc" --target flatc -j "$J" >>"$WORK/flatc.log" 2>&1 ||
			{ tail -40 "$WORK/flatc.log"; die "host flatc build failed"; }
	fi
	"$WORK/flatc/flatc" --version
	EXTRA+=(-DTFLITE_HOST_TOOLS_DIR="$WORK/flatc")
	CF="-D_USE_MATH_DEFINES -ffunction-sections -fdata-sections"
	CXXF="$CF"
	if [ "$SYSNAME" = Linux ]; then
		CF="$CF -D_GNU_SOURCE"                          # XNNPACK calls clock_gettime under -std=c99, which musl hides
		CXXF="$CXXF -DFLATBUFFERS_LOCALE_INDEPENDENT=0" # musl has no strtoll_l
	else
		CXXF="$CXXF -fno-cxx-modules"
	fi
	offline "$CMAKE" -S "$P" -B "$B" -G "Unix Makefiles" "${DEFS[@]}" "${EXTRA[@]}" \
		-DCMAKE_SYSTEM_NAME="$SYSNAME" -DCMAKE_SYSTEM_PROCESSOR="$PROC" \
		-DCMAKE_C_COMPILER="$WORK/bin/litecc" -DCMAKE_CXX_COMPILER="$WORK/bin/litecxx" -DCMAKE_ASM_COMPILER="$WORK/bin/litecc" \
		-DCMAKE_AR="$AR" -DCMAKE_RANLIB="$RANLIB" -DCMAKE_C_COMPILER_AR="$AR" -DCMAKE_CXX_COMPILER_AR="$AR" \
		-DCMAKE_C_COMPILER_RANLIB="$RANLIB" -DCMAKE_CXX_COMPILER_RANLIB="$RANLIB" \
		-DCMAKE_FIND_ROOT_PATH="$PREFIX" -DCMAKE_FIND_ROOT_PATH_MODE_PROGRAM=NEVER \
		-DCMAKE_FIND_ROOT_PATH_MODE_LIBRARY=ONLY -DCMAKE_FIND_ROOT_PATH_MODE_INCLUDE=ONLY \
		-DCMAKE_NO_SYSTEM_FROM_IMPORTED=ON -DCMAKE_C_FLAGS="$CF" -DCMAKE_CXX_FLAGS="$CXXF"
	check_fetches "$B"
	offline "$CMAKE" --build "$B" --target "$EXE_NAME" -j "$J" -- -k || die "build failed (make -k: every failing target is in the log)"
	cp "$B/$EXE_NAME" "$OUTDIR/$OUT_NAME"
	if [ -z "$PROBE" ]; then
		go -C "$REPO_ROOT/scripts" run ./staticproof -artifact "$HELPER" "$OUTDIR/$OUT_NAME"
	fi
fi

if [ -z "$PROBE" ]; then ship_assets; fi
ls -l "$OUTDIR/$OUT_NAME"
echo "native/build.sh: $OUTDIR/$OUT_NAME ready"
