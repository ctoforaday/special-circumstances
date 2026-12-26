#!/usr/bin/env bash
# bench.sh: the host half of the bench. On x86_64 `sandbox` is models.sh's own.
#   fetch <inputs> lite|hf    pinned downloads; nothing is installed, imported or executed
#   sandbox                   gVisor and the base image (either architecture)
#   run <inputs> <out> <args> python <args> in the container, under gVisor with no network
set -euo pipefail
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
CONVERT=$ROOT/plugins/frank-exchange-of-views/native/feov-embed/convert
CORPUS=$ROOT/plugins/frank-exchange-of-views/tools/internal/tessocr/testdata/corpus
ARCH=$(uname -m)
IMAGE=docker.io/library/python@sha256:0f59c3b79279cf86522808185036a94dea807d1588f3c954763aeb2b380e15d6
LM=https://huggingface.co/mlboydaisuke/granite-docling-v2-500m-LiteRT-LM/resolve/333dea316864f556e7f31a402fc9c96a081495b3/granite-docling-v2-500m-VL_int8.litertlm
BASE=https://huggingface.co/ibm-granite/granite-docling-v2-500m/resolve/5c755096c2bda47ca448794fb842f758dd959a58
FIXTURES=https://raw.githubusercontent.com/john-rocky/hf-to-litertlm/743771549df59018053c516cce101e213c3daa9f/docling_v2_work/fixtures

die() { echo "bench.sh: $*" >&2; exit 1; }
get() { curl -fsSL --proto =https --retry 5 -o "$2" -w "$(basename "$2") served by %{urle.host}\n" "$1"; }

fetch() { # fetch <inputs> lite|hf
  local in=$1 kind=$2 f g tags pip
  mkdir -p "$in/wheels" "$in/bench" "$in/corpus" "$in/fixtures"
  tags=(--python-version 3.12 --implementation cp --abi cp312 --abi abi3 --abi none)
  for ((g = 41; g >= 5; g--)); do tags+=(--platform "manylinux_2_${g}_$ARCH"); done
  tags+=(--platform "manylinux2014_$ARCH")
  pip=(python3 -I -B -m pip --isolated --disable-pip-version-check download --require-hashes --only-binary=:all:
    --no-deps --progress-bar off -d "$in/wheels" "${tags[@]}")
  if [ "$kind" = lite ]; then
    "${pip[@]}" --index-url https://pypi.org/simple -r "$HERE/lite-$ARCH.lock"
    cp "$HERE/lite-$ARCH.lock" "$in/bench/pypi.lock"
    mkdir -p "$in/model"
    get "$LM" "$in/model/granite.litertlm"
    (cd "$in/model" && sha256sum --strict -c "$HERE/lm.sha256")
  else
    "${pip[@]}" --index-url https://pypi.org/simple -r "$HERE/hf.lock"
    "${pip[@]}" --index-url https://download.pytorch.org/whl/cpu -r "$HERE/torch.lock"
    cat "$HERE/hf.lock" "$HERE/torch.lock" > "$in/bench/pypi.lock"
    mkdir -p "$in/base"
    while read -r _ f; do get "$BASE/$f" "$in/base/$f"; done < "$HERE/base.sha256"
    (cd "$in/base" && sha256sum --strict -c "$HERE/base.sha256")
  fi
  while read -r _ f; do get "$FIXTURES/$f" "$in/fixtures/$f"; done < "$HERE/fixtures.sha256"
  (cd "$in/fixtures" && sha256sum --strict -c "$HERE/fixtures.sha256")
  for f in "$CORPUS"/*/; do
    f=$(basename "$f"); mkdir "$in/corpus/$f"
    cp "$CORPUS/$f/page.pdf.gz" "$CORPUS/$f/reading.linux-amd64.golden" "$in/corpus/$f/"
  done
  cp "$HERE"/*.py "$in/bench/"
}

sandbox() {
  if [ "$ARCH" = x86_64 ]; then bash "$CONVERT/models.sh" sandbox; return; fi
  local tmp; tmp=$(mktemp -d)
  curl -fsSL --proto =https --retry 5 -o "$tmp/gvisor.tar.zstd" \
    "https://storage.googleapis.com/gvisor/releases/release/20261207.4/$ARCH/gvisor.tar.zstd"
  (cd "$tmp" && sha512sum --strict -c "$HERE/gvisor-$ARCH.sha512")
  sudo tar --zstd -xf "$tmp/gvisor.tar.zstd" -C /usr/local/bin
  sudo /usr/local/bin/runsc install
  sudo systemctl reset-failed docker.service docker.socket
  sudo systemctl restart docker
  docker info --format '{{range $name, $_ := .Runtimes}}{{println $name}}{{end}}' | grep -qxF runsc || die "no runsc"
  docker pull --quiet "$IMAGE"
}

run() { # run <inputs> <out> <args...>
  local in=$1 out=$2 got rc=0; shift 2
  mkdir -p "$out"
  if ! docker ps --format '{{.Names}}' | grep -qxF bench; then
    docker run -d --name bench --runtime=runsc --network=none \
      --mount "type=bind,src=$in,dst=/inputs,readonly" --mount "type=bind,src=$out,dst=/out" "$IMAGE" sleep infinity
    got=$(docker inspect --format '{{.HostConfig.Runtime}} {{.HostConfig.NetworkMode}}' bench)
    [ "$got" = "runsc none" ] || die "the container runs under '$got'"
    docker exec bench python -I -B -c '
import socket
try: socket.create_connection(("1.1.1.1", 443), 10)
except OSError as e: print("no network inside:", e)
else: raise SystemExit("the container has a network")'
    docker exec bench python -I -B -m pip --isolated --disable-pip-version-check install --no-compile --quiet \
      --root-user-action ignore --no-index --find-links /inputs/wheels --require-hashes --no-deps \
      -r /inputs/bench/pypi.lock 2>&1 | relay
    docker exec bench python -I -B /inputs/bench/pages.py /tmp/pages 2>&1 | relay
  fi
  docker exec bench python -I -B "/inputs/bench/$1" "${@:2}" 2> "$out/stderr-$2.txt" | relay || rc=$?
  tail -n 40 "$out/stderr-$2.txt" | relay
  return $rc
}

relay() { # untrusted text to the log: printable ASCII, prefixed, cut short, no workflow commands
  local token; token=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
  echo "::stop-commands::$token"
  LC_ALL=C sed 's/[^[:print:]]//g; s/^/| /' | cut -c1-600
  printf '\n::%s::\n' "$token"
}

verb=$1; shift
"$verb" "$@"
