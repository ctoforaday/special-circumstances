#!/usr/bin/env bash
# build.sh <litert|ct2> <target> <work> <out> <main checkout>
#
# Builds a static embedding probe (probe.cpp) over one engine for one feov-embed release target, under the toolchain
# rules plugins/frank-exchange-of-views/native/build.sh applies to feov-embed on main:
#   linux-amd64/arm64, darwin-arm64: zig (x86_64-linux-musl, aarch64-linux-musl, aarch64-macos) and cmake, both pinned
#     in main's native/PINS.txt, on a linux-x86_64 host; -static on Linux; stripped (-s; -Xlinker -x on Mach-O).
#   windows-amd64/arm64: MSVC on the target's own runner, static CRT (CMAKE_MSVC_RUNTIME_LIBRARY MultiThreaded).
# Every source is fetched by commit (PINS.txt) and refused unless HEAD is the pin. As in main's ort_check_fetches, a
# configure that clones a git repository or downloads without a hash is refused before anything compiles.
# Then main's staticproof Check("feov-embed") runs on the binary, unchanged. Writes into <out>: probe binary
# (embprobe-<engine>[.exe]), sources.txt, fetches.txt, staticproof.txt, imports.txt, size.txt.
set -euo pipefail
ENG=$1 TARGET=$2
W=$(mkdir -p "$3" && cd "$3" && pwd); O=$(mkdir -p "$4" && cd "$4" && pwd); MAIN=$(cd "$5" && pwd)
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
J=${JOBS:-$(nproc 2>/dev/null || echo 4)}
die() { echo "embedstatic/build.sh: $*" >&2; exit 1; }
WIN=0
case "$TARGET" in
  linux-amd64)   TRIPLE=x86_64-linux-musl;  SYSNAME=Linux;  PROC=x86_64  ;;
  linux-arm64)   TRIPLE=aarch64-linux-musl; SYSNAME=Linux;  PROC=aarch64 ;;
  darwin-arm64)  TRIPLE=aarch64-macos;      SYSNAME=Darwin; PROC=arm64   ;;
  windows-amd64) WIN=1; VS_ARCH=x64 ;;
  windows-arm64) WIN=1; VS_ARCH=ARM64 ;;
  *) die "unknown target $TARGET" ;;
esac
case "$ENG" in litert|ct2) ;; *) die "unknown engine $ENG" ;; esac
EXE=embprobe-$ENG; [ $WIN = 1 ] && EXE=$EXE.exe
mp() { if [ $WIN = 1 ]; then cygpath -m "$1"; else echo "$1"; fi; }  # a path as CMake on this host reads it

# ---- Sources, by commit ---------------------------------------------------------------------------------------
: > "$O/sources.txt"
fetch_git() { # fetch_git <name> <dir>: the pinned commit of <name>, verified
  local name=$1 dir=$2 url sha rec
  rec=$(awk -v n="$name" '$0 !~ /^#/ && $1 == n { print $2, $3 }' "$HERE/PINS.txt")
  [ -n "$rec" ] || die "PINS.txt pins no $name"
  url=${rec% *}; sha=${rec#* }
  checkout_sha "$dir" "$url" "$sha"
  echo "$name $url $sha" >> "$O/sources.txt"
}
checkout_sha() { # checkout_sha <dir> <url> <sha>
  local dir=$1 url=$2 sha=$3
  case "$url" in *github.com/microsoft*) die "refusing a github.com/microsoft source: $url" ;; esac
  if [ ! -d "$dir/.git" ]; then
    mkdir -p "$dir"; git -C "$dir" init -q; git -C "$dir" remote add origin "$url"
  fi
  git -C "$dir" fetch -q --depth 1 origin "$sha" 2>/dev/null || git -C "$dir" fetch -q origin
  git -C "$dir" -c advice.detachedHead=false checkout -q "$sha"
  [ "$(git -C "$dir" rev-parse HEAD)" = "$sha" ] || die "$url: HEAD is not the pinned $sha"
}
submodule_pinned() { # submodule_pinned <repo dir> <path> <url>: the commit the parent's tree records for <path>
  local sha; sha=$(git -C "$1" ls-tree HEAD "$2" | awk '$2 == "commit" { print $3 }')
  [ -n "$sha" ] || die "$1 records no submodule commit at $2"
  rm -rf "$1/$2"; checkout_sha "$1/$2" "$3" "$sha"
  echo "$(basename "$1")/$2 $3 $sha" >> "$O/sources.txt"
}

check_fetches() { # check_fetches <cmake build dir>: main's ort_check_fetches rule, for this build
  local dir=$1 n=0 s
  : > "$O/fetches.txt"
  while IFS= read -r s; do
    n=$((n + 1)); echo "download $s" >> "$O/fetches.txt"
    grep -qE '^ *file\("(SHA1|SHA224|SHA256|SHA384|SHA512|SHA3_224|SHA3_256|SHA3_384|SHA3_512)" ' "$s" ||
      die "the build downloads a dependency it does not hash-check: $s"
    grep -hoE 'https?://[^" ]+' "$s" | sort -u | sed 's/^/  url /' >> "$O/fetches.txt" || true
  done < <(find "$dir" -name 'download-*.cmake')
  if find "$dir" -name 'gitclone-*.cmake' | grep -q .; then
    find "$dir" -name 'gitclone-*.cmake' >> "$O/fetches.txt"
    die "the build clones a git repository, which no hash pins: $(find "$dir" -name 'gitclone-*.cmake' | tr '\n' ' ')"
  fi
  if grep -qi 'github.com/microsoft' "$O/fetches.txt" "$O/sources.txt"; then die "a fetch names github.com/microsoft"; fi
  echo "hash-checked downloads: $n; git clones: 0" | tee -a "$O/fetches.txt"
}

S=$W/src; mkdir -p "$S"
DEFS=(-DCMAKE_BUILD_TYPE=Release -DCMAKE_POLICY_VERSION_MINIMUM=3.5)
if [ "$ENG" = litert ]; then
  fetch_git litert "$S/litert"
  fetch_git tensorflow "$S/tensorflow"
  DEFS+=(-DTENSORFLOW_SOURCE_DIR="$(mp "$S/tensorflow")")
  for d in abseil-cpp flatbuffers eigen farmhash fp16_headers gemmlowp ml_dtypes cpuinfo ruy xnnpack; do
    fetch_git "$d" "$S/$d"
    DEFS+=("-DFETCHCONTENT_SOURCE_DIR_$(echo "$d" | tr '[:lower:]' '[:upper:]')=$(mp "$S/$d")")
  done
  ENGINE_DIR=$S/litert/tflite; ENGINE_TARGET=tensorflow-lite; ENGINE_DEF=ENGINE_LITERT
  DEFS+=(-DTFLITE_ENABLE_XNNPACK=ON -DTFLITE_ENABLE_GPU=OFF -DTFLITE_ENABLE_NNAPI=OFF -DTFLITE_ENABLE_EXTERNAL_DELEGATE=OFF
    -DTFLITE_ENABLE_INSTALL=OFF -DTFLITE_ENABLE_BENCHMARK_MODEL=OFF -DXNNPACK_BUILD_TESTS=OFF -DXNNPACK_BUILD_BENCHMARKS=OFF)
  [ $WIN = 1 ] && DEFS+=(-DTFLITE_ENABLE_MMAP=OFF -DABSL_MSVC_STATIC_RUNTIME=ON)
  # MSVC on arm64 has no arm_fp16.h and rejects XNNPACK's bf16 NEON initializers (run 47494023929); those kernels
  # are fp16/bf16 only, and the int8 dynamic-range model runs f32 and qd8 kernels.
  [ "$TARGET" = windows-arm64 ] && DEFS+=(-DXNNPACK_ENABLE_ARM_FP16_SCALAR=OFF -DXNNPACK_ENABLE_ARM_FP16_VECTOR=OFF -DXNNPACK_ENABLE_ARM_BF16=OFF)
else
  fetch_git ctranslate2 "$S/ct2"
  submodule_pinned "$S/ct2" third_party/ruy https://github.com/google/ruy.git
  submodule_pinned "$S/ct2" third_party/spdlog https://github.com/gabime/spdlog.git
  submodule_pinned "$S/ct2" third_party/cpu_features https://github.com/google/cpu_features.git
  if [ "$TARGET" = windows-arm64 ]; then
    # ruy's recorded cpuinfo (082deffc) has no Windows-on-Arm sources, so cpuinfo_isa is never defined and the link
    # fails (run 47496648102: LNK2019 cpuinfo_isa in ruy::CpuInfo::NeonDotprod). The cpuinfo LiteRT pins (8ce83db,
    # which built and ran on windows-arm64 in run 47496648102) takes its place on this target only.
    rm -rf "$S/ct2/third_party/ruy/third_party/cpuinfo"
    fetch_git cpuinfo "$S/ct2/third_party/ruy/third_party/cpuinfo"
  else
    submodule_pinned "$S/ct2/third_party/ruy" third_party/cpuinfo https://github.com/pytorch/cpuinfo.git
  fi
  ENGINE_DIR=$S/ct2; ENGINE_TARGET=ctranslate2; ENGINE_DEF=ENGINE_CT2
  # Ruy is CTranslate2's only static GEMM backend on every target (int8 and float32): no MKL, no oneDNN, no OpenMP.
  DEFS+=(-DBUILD_SHARED_LIBS=OFF -DWITH_MKL=OFF -DWITH_DNNL=OFF -DWITH_OPENBLAS=OFF -DWITH_ACCELERATE=OFF -DWITH_RUY=ON
    -DOPENMP_RUNTIME=NONE -DBUILD_CLI=OFF -DBUILD_TESTS=OFF -DENABLE_CPU_DISPATCH=ON)
fi
cat "$O/sources.txt"

# ---- The probe project: the engine as a subdirectory, so CMake resolves its whole static link -----------------
P=$W/proj; mkdir -p "$P"
LINKOPTS=""
if [ $WIN = 0 ]; then
  case $SYSNAME in
    Linux)  LINKOPTS="-static -s -Wl,--gc-sections" ;;
    Darwin) LINKOPTS="-s -Xlinker -x -Wl,-dead_strip" ;;
  esac
fi
cat > "$P/CMakeLists.txt" <<EOS
cmake_minimum_required(VERSION 3.24)
project(embprobe C CXX)
add_subdirectory("$(mp "$ENGINE_DIR")" engine EXCLUDE_FROM_ALL)
add_executable(probe "$(mp "$HERE/probe.cpp")")
set_target_properties(probe PROPERTIES OUTPUT_NAME "embprobe-$ENG")
target_compile_features(probe PRIVATE cxx_std_20)
target_compile_definitions(probe PRIVATE $ENGINE_DEF)
target_link_libraries(probe PRIVATE $ENGINE_TARGET)
separate_arguments(EMBPROBE_LINKOPTS UNIX_COMMAND "$LINKOPTS")
target_link_options(probe PRIVATE \${EMBPROBE_LINKOPTS})
if(EMBPROBE_EXTRA_LINKOPTS)
  target_link_options(probe PRIVATE "SHELL:\${EMBPROBE_EXTRA_LINKOPTS}")
endif()
EOS
B=$W/b

if [ $WIN = 1 ]; then
  VSW="/c/Program Files (x86)/Microsoft Visual Studio/Installer/vswhere.exe"
  V=$("$VSW" -latest -products '*' -property installationVersion | tr -d '\r')
  VSDIR=$("$VSW" -latest -products '*' -property installationPath | tr -d '\r')
  case ${V%%.*} in 17) GEN="Visual Studio 17 2022" ;; 18) GEN="Visual Studio 18 2026" ;; *) die "Visual Studio $V unknown" ;; esac
  echo "Visual Studio $V at $VSDIR; generator $GEN; arch $VS_ARCH; $(cmake --version | head -1)"
  cmake -S "$(mp "$P")" -B "$(mp "$B")" -G "$GEN" -A "$VS_ARCH" "${DEFS[@]}" \
    -DCMAKE_MSVC_RUNTIME_LIBRARY=MultiThreaded -DCMAKE_POLICY_DEFAULT_CMP0091=NEW
  check_fetches "$B"
  cmake --build "$(mp "$B")" --config Release --target probe -j "$J" -- -v:m
  cp "$B/Release/$EXE" "$O/$EXE"
  find "$VSDIR/VC/Tools/MSVC" -iname dumpbin.exe > "$W/dumpbin-all.txt" || true
  DUMPBIN=$(grep -i "/Host${VS_ARCH,,}/${VS_ARCH,,}/" "$W/dumpbin-all.txt" | sort -V | tail -1 || true)
  [ -n "$DUMPBIN" ] || DUMPBIN=$(sort -V "$W/dumpbin-all.txt" | tail -1)
  # dumpbin options are spelled -opt: Git Bash rewrites a lone /word argument into a path.
  { echo "== $DUMPBIN"; "$DUMPBIN" -nologo -dependents "$O/$EXE"; "$DUMPBIN" -nologo -imports "$O/$EXE"; } > "$O/imports.txt" 2>&1 || true
else
  [ "$(uname -sm)" = "Linux x86_64" ] || die "the pinned zig and cmake are linux-x86_64"
  T=$W/tools; mkdir -p "$T"
  tool() { # tool <file>: unpack a toolchain tarball pinned in main's native/PINS.txt, sha256-checked
    local f=$1 h u rec; rec=$(awk -v f="$f" '$0 !~ /^#/ && $2 == f { print $1, $3 }' "$MAIN/plugins/frank-exchange-of-views/native/PINS.txt")
    [ -n "$rec" ] || die "main's native/PINS.txt pins no $f"
    h=${rec% *}; u=${rec#* }
    [ -f "$T/$f" ] || curl -fsSL --retry 5 -o "$T/$f" "$u"
    echo "$h  $T/$f" | sha256sum -c - >&2
    mkdir -p "$T/${f%.tar.*}"; tar -C "$T/${f%.tar.*}" --strip-components=1 -xf "$T/$f"; echo "$T/${f%.tar.*}"
  }
  ZIG="$(tool "$(awk '$0 !~ /^#/ && $2 ~ /^zig-/ { print $2 }' "$MAIN/plugins/frank-exchange-of-views/native/PINS.txt")")/zig"
  CMAKE="$(tool "$(awk '$0 !~ /^#/ && $2 ~ /^cmake-/ { print $2 }' "$MAIN/plugins/frank-exchange-of-views/native/PINS.txt")")/bin/cmake"
  "$ZIG" version; "$CMAKE" --version | head -1
  export ZIG_GLOBAL_CACHE_DIR=$W/zig-cache ZIG_LOCAL_CACHE_DIR=$W/zig-cache
  # zig cc maps -march to a CPU name and rejects -march=armv8.2-a+dotprod and the like (main's native/build.sh
  # marchfix, for ONNX Runtime and KleidiAI); the same request as zig CPU features, extended here to armv9.
  mkdir -p "$W/bin"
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
    # As main does for ONNX Runtime's abseil: cctz asks CoreFoundation for the local zone name on __APPLE__; zig has
    # no macOS SDK, so the six declarations it uses come from a shim header and a .tbd, and the link resolves them
    # against CoreFoundation (inside the darwin allowlist).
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
    # rewrites shared-library install names; nothing here is a shared library (run 47494023929).
    printf '#!/bin/sh\necho "install_name_tool stub: $*" >&2; exit 1\n' > "$W/bin/install_name_tool"; chmod +x "$W/bin/install_name_tool"
    EXTRA+=("-DEMBPROBE_EXTRA_LINKOPTS=-F$W/Frameworks -framework CoreFoundation" -DCMAKE_OSX_ARCHITECTURES=arm64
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
  if [ "$ENG" = litert ]; then
    # CMAKE_SYSTEM_NAME makes every zig build a cross build, and tflite then wants a host flatc
    # (TFLITE_HOST_TOOLS_DIR): built here from the pinned flatbuffers checkout with the runner's own compiler.
    "$CMAKE" -S "$S/flatbuffers" -B "$W/flatc" -DCMAKE_BUILD_TYPE=Release -DFLATBUFFERS_BUILD_TESTS=OFF \
      -DFLATBUFFERS_BUILD_FLATLIB=OFF -DFLATBUFFERS_BUILD_FLATHASH=OFF -DCMAKE_POLICY_VERSION_MINIMUM=3.5 > "$W/flatc.log" 2>&1 ||
      { tail -40 "$W/flatc.log"; die "host flatc configure failed"; }
    "$CMAKE" --build "$W/flatc" --target flatc -j "$J" >> "$W/flatc.log" 2>&1 || { tail -40 "$W/flatc.log"; die "host flatc build failed"; }
    "$W/flatc/flatc" --version
    EXTRA+=(-DTFLITE_HOST_TOOLS_DIR="$W/flatc")
  fi
  CXXF="-D_USE_MATH_DEFINES -ffunction-sections -fdata-sections"; [ "$SYSNAME" = Darwin ] && CXXF="$CXXF -fno-cxx-modules"
  # musl declares _XOPEN_VERSION 700, so flatbuffers' util.h picks its locale-independent strtoll_l path, which
  # musl lacks (run 47491885862): the plain strtoll path instead.
  [ "$SYSNAME" = Linux ] && CXXF="$CXXF -DFLATBUFFERS_LOCALE_INDEPENDENT=0"
  CF="-D_USE_MATH_DEFINES -ffunction-sections -fdata-sections"
  # XNNPACK's runtime.c calls clock_gettime under -std=c99/c11, where musl declares it only with a feature-test
  # macro (run 47492394724); glibc builds get the same declarations by default.
  [ "$SYSNAME" = Linux ] && CF="$CF -D_GNU_SOURCE"
  # spdlog (CTranslate2) calls fstat64/struct stat64, which musl declares only under _LARGEFILE64_SOURCE
  # (run 47496648102). Added for ct2 only, so the LiteRT builds already measured keep their flags.
  [ "$SYSNAME" = Linux ] && [ "$ENG" = ct2 ] && { CF="$CF -D_LARGEFILE64_SOURCE"; CXXF="$CXXF -D_LARGEFILE64_SOURCE"; }
  "$CMAKE" -S "$P" -B "$B" -G "Unix Makefiles" "${DEFS[@]}" "${EXTRA[@]}" \
    -DCMAKE_SYSTEM_NAME="$SYSNAME" -DCMAKE_SYSTEM_PROCESSOR="$PROC" \
    -DCMAKE_C_COMPILER="$CC" -DCMAKE_CXX_COMPILER="$CXX" -DCMAKE_ASM_COMPILER="$CC" \
    -DCMAKE_AR="$AR" -DCMAKE_RANLIB="$RANLIB" -DCMAKE_C_COMPILER_AR="$AR" -DCMAKE_CXX_COMPILER_AR="$AR" \
    -DCMAKE_C_COMPILER_RANLIB="$RANLIB" -DCMAKE_CXX_COMPILER_RANLIB="$RANLIB" \
    -DCMAKE_FIND_ROOT_PATH="$W/prefix" -DCMAKE_FIND_ROOT_PATH_MODE_PROGRAM=NEVER \
    -DCMAKE_FIND_ROOT_PATH_MODE_LIBRARY=ONLY -DCMAKE_FIND_ROOT_PATH_MODE_INCLUDE=ONLY \
    -DCMAKE_NO_SYSTEM_FROM_IMPORTED=ON \
    -DCMAKE_C_FLAGS="$CF" -DCMAKE_CXX_FLAGS="$CXXF"
  check_fetches "$B"
  "$CMAKE" --build "$B" --target probe -j "$J" -- -k || die "build failed (make -k: every failing target is in the log)"
  cp "$B/$EXE" "$O/$EXE"
  { file "$O/$EXE"; if [ "$SYSNAME" = Linux ]; then readelf -lW "$O/$EXE" | grep -iE 'INTERP|DYNAMIC' || echo "no INTERP or DYNAMIC program header"; readelf -dW "$O/$EXE" || true
    else llvm-objdump --macho --dylibs-used "$O/$EXE" 2>&1 || llvm-objdump-18 --macho --dylibs-used "$O/$EXE" 2>&1 || true; fi; } > "$O/imports.txt" 2>&1
fi

wc -c < "$O/$EXE" | tr -d ' ' > "$O/size.txt"
echo "binary $EXE $(cat "$O/size.txt") bytes"
cat "$O/imports.txt"
# main's staticproof Check("feov-embed"), unchanged: size bound, staticness, strip.
set +e
go -C "$MAIN/scripts" run ./staticproof -artifact feov-embed "$(mp "$O/$EXE")" > "$O/staticproof.txt" 2>&1
echo "staticproof exit=$?" >> "$O/staticproof.txt"
set -e
cat "$O/staticproof.txt"
