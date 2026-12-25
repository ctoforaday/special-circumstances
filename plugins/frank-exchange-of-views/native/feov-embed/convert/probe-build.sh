#!/usr/bin/env bash
# probe-build.sh <target> <work> <out>: probe.cpp, static, over LiteRT's tflite/ CMake build, for one release target,
# into <out>/probe[.exe]. It is feov-embed's own build (native/build.sh, which sources native/feov-embed/build.sh) with
# probe.cpp linked in place of the helper: the same toolchain, the same pins in native/feov-embed/PINS.txt and the same
# LiteRT library. <work> and <out> are outside native/, whose files are the helpers' source digests.
set -euo pipefail
[ $# -eq 3 ] || { echo "usage: probe-build.sh <target> <work> <out>" >&2; exit 2; }
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
exec bash "$HERE/../../build.sh" feov-embed --probe "$HERE/probe.cpp" "$1" "$3" "$2"
