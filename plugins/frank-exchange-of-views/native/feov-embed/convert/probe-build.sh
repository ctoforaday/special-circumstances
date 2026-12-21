#!/usr/bin/env bash
# probe-build.sh <target> <work> <out>: probe.cpp, static, over LiteRT's tflite/ CMake build, for one release target.
#   linux-amd64, linux-arm64, darwin-arm64: cross-built on linux-x86_64 with the zig and cmake native/PINS.txt pins;
#     -static on Linux.
#   windows-amd64, windows-arm64: MSVC on the target's own runner, static CRT.
# Every source is a commit of SOURCES.txt, refused unless HEAD is that commit, and a configure that clones a repository
# or downloads without a hash is refused before anything compiles. Writes <out>/probe[.exe]. <work> and <out> are
# outside native/, whose files are the helpers' source digests.
set -euo pipefail
TARGET=$1
W=$(mkdir -p "$2" && cd "$2" && pwd); O=$(mkdir -p "$3" && cd "$3" && pwd)
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd); PINS=$HERE/../../PINS.txt
J=${JOBS:-$(nproc 2>/dev/null || echo 4)}
die() { echo "probe-build.sh: $*" >&2; exit 1; }
WIN=0 EXE=probe
case "$TARGET" in
  linux-amd64)   TRIPLE=x86_64-linux-musl;  SYSNAME=Linux;  PROC=x86_64  ;;
  linux-arm64)   TRIPLE=aarch64-linux-musl; SYSNAME=Linux;  PROC=aarch64 ;;
  darwin-arm64)  TRIPLE=aarch64-macos;      SYSNAME=Darwin; PROC=arm64   ;;
  windows-amd64) WIN=1 EXE=probe.exe VS_ARCH=x64 ;;
  windows-arm64) WIN=1 EXE=probe.exe VS_ARCH=ARM64 ;;
  *) die "unknown target $TARGET" ;;
esac
mp() { if [ $WIN = 1 ]; then cygpath -m "$1"; else echo "$1"; fi; }  # a path as CMake on this host reads it

# ---- Sources, by commit ---------------------------------------------------------------------------------------
fetch_git() { # fetch_git <name> <dir>: the pinned commit of <name>, verified
  local name=$1 dir=$2 url sha rec
  rec=$(awk -v n="$name" '$1 == "git" && $3 == n { print $2, $4 }' "$HERE/SOURCES.txt")
  [ -n "$rec" ] || die "SOURCES.txt pins no $name"
  sha=${rec% *}; url=${rec#* }
  case "$url" in *github.com/microsoft*) die "refusing a github.com/microsoft source: $url" ;; esac
  if [ ! -d "$dir/.git" ]; then
    mkdir -p "$dir"; git -C "$dir" init -q; git -C "$dir" remote add origin "$url"
  fi
  git -C "$dir" fetch -q --depth 1 origin "$sha" || git -C "$dir" fetch -q origin
  git -C "$dir" -c advice.detachedHead=false checkout -q "$sha"
  [ "$(git -C "$dir" rev-parse HEAD)" = "$sha" ] || die "$url: HEAD is not the pinned $sha"
  echo "source $name $url $sha"
}

check_fetches() { # check_fetches <cmake build dir>: native/build.sh's ort_check_fetches rule, for this build
  local dir=$1 n=0 s
  while IFS= read -r s; do
    n=$((n + 1))
    grep -qE '^ *file\("(SHA1|SHA224|SHA256|SHA384|SHA512|SHA3_224|SHA3_256|SHA3_384|SHA3_512)" ' "$s" ||
      die "the build downloads a dependency it does not hash-check: $s"
    grep -hoE 'https?://[^" ]+' "$s" | sort -u | sed 's/^/download /' | tee -a "$W/fetches.txt"
  done < <(find "$dir" -name 'download-*.cmake')
  if find "$dir" -name 'gitclone-*.cmake' | grep -q .; then
    die "the build clones a git repository, which no hash pins: $(find "$dir" -name 'gitclone-*.cmake' | tr '\n' ' ')"
  fi
  if [ -f "$W/fetches.txt" ] && grep -qi 'github.com/microsoft' "$W/fetches.txt"; then die "a fetch names github.com/microsoft"; fi
  echo "hash-checked downloads: $n; git clones: 0"
}

S=$W/src; mkdir -p "$S"
fetch_git litert "$S/litert"
fetch_git tensorflow "$S/tensorflow"
DEFS=(-DCMAKE_BUILD_TYPE=Release -DCMAKE_POLICY_VERSION_MINIMUM=3.5 -DTENSORFLOW_SOURCE_DIR="$(mp "$S/tensorflow")")
for d in abseil-cpp flatbuffers eigen farmhash fp16_headers gemmlowp ml_dtypes cpuinfo ruy xnnpack; do
  fetch_git "$d" "$S/$d"
  DEFS+=("-DFETCHCONTENT_SOURCE_DIR_$(echo "$d" | tr '[:lower:]' '[:upper:]')=$(mp "$S/$d")")
done
DEFS+=(-DTFLITE_ENABLE_XNNPACK=ON -DTFLITE_ENABLE_GPU=OFF -DTFLITE_ENABLE_NNAPI=OFF -DTFLITE_ENABLE_EXTERNAL_DELEGATE=OFF
  -DTFLITE_ENABLE_INSTALL=OFF -DTFLITE_ENABLE_BENCHMARK_MODEL=OFF -DXNNPACK_BUILD_TESTS=OFF -DXNNPACK_BUILD_BENCHMARKS=OFF)
if [ $WIN = 1 ]; then DEFS+=(-DTFLITE_ENABLE_MMAP=OFF -DABSL_MSVC_STATIC_RUNTIME=ON); fi
# MSVC on arm64 has no arm_fp16.h and rejects XNNPACK's bf16 NEON initializers; those kernels are fp16/bf16 only, and
# the int8 dynamic-range model runs f32 and qd8 kernels.
if [ "$TARGET" = windows-arm64 ]; then
  DEFS+=(-DXNNPACK_ENABLE_ARM_FP16_SCALAR=OFF -DXNNPACK_ENABLE_ARM_FP16_VECTOR=OFF -DXNNPACK_ENABLE_ARM_BF16=OFF)
fi

# ---- The probe project: the engine as a subdirectory, so CMake resolves its whole static link -----------------
P=$W/proj B=$W/b; mkdir -p "$P"
LINKOPTS=""
if [ $WIN = 0 ]; then
  case $SYSNAME in
    Linux)  LINKOPTS="-static -s -Wl,--gc-sections" ;;
    Darwin) LINKOPTS="-s -Xlinker -x -Wl,-dead_strip" ;;
  esac
fi
cat > "$P/CMakeLists.txt" <<EOS
cmake_minimum_required(VERSION 3.24)
project(probe C CXX)
add_subdirectory("$(mp "$S/litert/tflite")" engine EXCLUDE_FROM_ALL)
add_executable(probe "$(mp "$HERE/probe.cpp")")
target_compile_features(probe PRIVATE cxx_std_20)
target_link_libraries(probe PRIVATE tensorflow-lite)
separate_arguments(PROBE_LINKOPTS UNIX_COMMAND "$LINKOPTS")
target_link_options(probe PRIVATE \${PROBE_LINKOPTS})
if(PROBE_EXTRA_LINKOPTS)
  target_link_options(probe PRIVATE "SHELL:\${PROBE_EXTRA_LINKOPTS}")
endif()
EOS

if [ $WIN = 1 ]; then
  VSW="/c/Program Files (x86)/Microsoft Visual Studio/Installer/vswhere.exe"
  V=$("$VSW" -latest -products '*' -property installationVersion | tr -d '\r')
  case ${V%%.*} in 17) GEN="Visual Studio 17 2022" ;; 18) GEN="Visual Studio 18 2026" ;; *) die "Visual Studio $V unknown" ;; esac
  echo "Visual Studio $V; generator $GEN; arch $VS_ARCH; $(cmake --version | head -1)"
  cmake -S "$(mp "$P")" -B "$(mp "$B")" -G "$GEN" -A "$VS_ARCH" "${DEFS[@]}" \
    -DCMAKE_MSVC_RUNTIME_LIBRARY=MultiThreaded -DCMAKE_POLICY_DEFAULT_CMP0091=NEW
  check_fetches "$B"
  cmake --build "$(mp "$B")" --config Release --target probe -j "$J" -- -v:m
  cp "$B/Release/$EXE" "$O/$EXE"
else
  [ "$(uname -sm)" = "Linux x86_64" ] || die "the pinned zig and cmake are linux-x86_64"
  T=$W/tools; mkdir -p "$T" "$W/bin"
  tool() { # tool <prefix>: unpack the toolchain tarball native/PINS.txt pins under a name, sha256-checked
    local f h u rec; rec=$(awk -v p="$1" '$0 !~ /^#/ && index($2, p) == 1 { print $1, $2, $3 }' "$PINS")
    [ -n "$rec" ] || die "native/PINS.txt pins no $1"
    read -r h f u <<< "$rec"
    [ -f "$T/$f" ] || curl -fsSL --retry 5 -o "$T/$f" "$u"
    echo "$h  $T/$f" | sha256sum --strict -c - >&2
    mkdir -p "$T/$1"; tar -C "$T/$1" --strip-components=1 -xf "$T/$f"; echo "$T/$1"
  }
  ZIG=$(tool zig-)/zig; CMAKE=$(tool cmake-)/bin/cmake
  "$ZIG" version; "$CMAKE" --version | head -1
  export ZIG_GLOBAL_CACHE_DIR=$W/zig-cache ZIG_LOCAL_CACHE_DIR=$W/zig-cache
  # zig cc maps -march to a CPU name and rejects -march=armv8.2-a+dotprod and the like: the same request as zig CPU
  # features (native/build.sh's marchfix, with armv9).
  cat > "$W/bin/marchfix" <<'EOS'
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
    INC=$W/inc; mkdir -p "$INC/CoreFoundation"
    cat > "$INC/CoreFoundation/CFTimeZone.h" <<'EOS'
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
    mkdir -p "$W/Frameworks/CoreFoundation.framework"
    printf -- "--- !tapi-tbd\ntbd-version: 4\ntargets: [ arm64-macos ]\ninstall-name: '/System/Library/Frameworks/CoreFoundation.framework/Versions/A/CoreFoundation'\ncurrent-version: 1.0\nexports:\n  - targets: [ arm64-macos ]\n    symbols: [ _CFRelease, _CFStringGetCString, _CFStringGetLength, _CFStringGetMaximumSizeForEncoding, _CFTimeZoneCopyDefault, _CFTimeZoneGetName ]\n...\n" \
      > "$W/Frameworks/CoreFoundation.framework/CoreFoundation.tbd"
    # CMake's Darwin binutils lookup refuses to configure ASM (XNNPACK) without install_name_tool, which only
    # rewrites shared-library install names; nothing here is a shared library.
    printf '#!/bin/sh\necho "install_name_tool stub: $*" >&2; exit 1\n' > "$W/bin/install_name_tool"; chmod +x "$W/bin/install_name_tool"
    EXTRA+=("-DPROBE_EXTRA_LINKOPTS=-F$W/Frameworks -framework CoreFoundation" -DCMAKE_OSX_ARCHITECTURES=arm64
      -DCMAKE_INSTALL_NAME_TOOL="$W/bin/install_name_tool")
  fi
  for t in cc c++; do
    { printf '#!/bin/sh\n'; cat "$W/bin/marchfix"
      if [ -n "$INC" ]; then printf 'exec %q %s -target %s -isystem %q "$@"\n' "$ZIG" "$t" "$TRIPLE" "$INC"
      else printf 'exec %q %s -target %s "$@"\n' "$ZIG" "$t" "$TRIPLE"; fi
    } > "$W/bin/zig${t/c++/cxx}"
  done
  for t in ar ranlib; do printf '#!/bin/sh\nexec %q %s "$@"\n' "$ZIG" "$t" > "$W/bin/zig$t"; done
  chmod +x "$W"/bin/zig*
  CC=$W/bin/zigcc CXX=$W/bin/zigcxx AR=$W/bin/zigar RANLIB=$W/bin/zigranlib
  # CMAKE_SYSTEM_NAME makes every zig build a cross build, and tflite then wants a host flatc (TFLITE_HOST_TOOLS_DIR):
  # built here from the pinned flatbuffers with the runner's own compiler.
  "$CMAKE" -S "$S/flatbuffers" -B "$W/flatc" -DCMAKE_BUILD_TYPE=Release -DFLATBUFFERS_BUILD_TESTS=OFF \
    -DFLATBUFFERS_BUILD_FLATLIB=OFF -DFLATBUFFERS_BUILD_FLATHASH=OFF -DCMAKE_POLICY_VERSION_MINIMUM=3.5 > "$W/flatc.log" 2>&1 ||
    { tail -40 "$W/flatc.log"; die "host flatc configure failed"; }
  "$CMAKE" --build "$W/flatc" --target flatc -j "$J" >> "$W/flatc.log" 2>&1 || { tail -40 "$W/flatc.log"; die "host flatc build failed"; }
  "$W/flatc/flatc" --version
  EXTRA+=(-DTFLITE_HOST_TOOLS_DIR="$W/flatc")
  CF="-D_USE_MATH_DEFINES -ffunction-sections -fdata-sections"; CXXF=$CF
  if [ "$SYSNAME" = Linux ]; then
    CF="$CF -D_GNU_SOURCE"                            # XNNPACK calls clock_gettime under -std=c99, which musl hides
    CXXF="$CXXF -DFLATBUFFERS_LOCALE_INDEPENDENT=0"   # musl has no strtoll_l
  else
    CXXF="$CXXF -fno-cxx-modules"
  fi
  "$CMAKE" -S "$P" -B "$B" -G "Unix Makefiles" "${DEFS[@]}" "${EXTRA[@]}" \
    -DCMAKE_SYSTEM_NAME="$SYSNAME" -DCMAKE_SYSTEM_PROCESSOR="$PROC" \
    -DCMAKE_C_COMPILER="$CC" -DCMAKE_CXX_COMPILER="$CXX" -DCMAKE_ASM_COMPILER="$CC" \
    -DCMAKE_AR="$AR" -DCMAKE_RANLIB="$RANLIB" -DCMAKE_C_COMPILER_AR="$AR" -DCMAKE_CXX_COMPILER_AR="$AR" \
    -DCMAKE_C_COMPILER_RANLIB="$RANLIB" -DCMAKE_CXX_COMPILER_RANLIB="$RANLIB" \
    -DCMAKE_FIND_ROOT_PATH="$W/prefix" -DCMAKE_FIND_ROOT_PATH_MODE_PROGRAM=NEVER \
    -DCMAKE_FIND_ROOT_PATH_MODE_LIBRARY=ONLY -DCMAKE_FIND_ROOT_PATH_MODE_INCLUDE=ONLY \
    -DCMAKE_NO_SYSTEM_FROM_IMPORTED=ON -DCMAKE_C_FLAGS="$CF" -DCMAKE_CXX_FLAGS="$CXXF"
  check_fetches "$B"
  "$CMAKE" --build "$B" --target probe -j "$J" -- -k || die "build failed (make -k: every failing target is in the log)"
  cp "$B/$EXE" "$O/$EXE"
fi
ls -l "$O/$EXE"
