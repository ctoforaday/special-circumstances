#!/usr/bin/env bash
# bench.sh: the host half of the bench.
#   fetch <inputs> hf|lite|score <job>   pinned downloads; nothing is installed, imported or executed
#   sandbox                              gVisor and the base image
#   run <inputs> <out> hf|lite|score <job>   in a container under gVisor with no network
set -euo pipefail
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
ROOT=$(cd "$HERE/../.." && pwd)
CONVERT=$ROOT/plugins/frank-exchange-of-views/native/feov-embed/convert
CORPUS=$ROOT/plugins/frank-exchange-of-views/tools/internal/tessocr/testdata/corpus
PYTHON=docker.io/library/python@sha256:0f59c3b79279cf86522808185036a94dea807d1588f3c954763aeb2b380e15d6
PLAYWRIGHT=mcr.microsoft.com/playwright/python@sha256:59cd210e49bfff2705f50a78ee85563b73f2e2f8875808533c69a3f8d83063f1
LM=https://huggingface.co/mlboydaisuke/granite-docling-v2-500m-LiteRT-LM/resolve/333dea316864f556e7f31a402fc9c96a081495b3/granite-docling-v2-500m-VL_int8.litertlm
BASE=https://huggingface.co/ibm-granite/granite-docling-v2-500m/resolve/5c755096c2bda47ca448794fb842f758dd959a58
DATA=https://huggingface.co/datasets/allenai/olmOCR-bench/resolve/54a96a6fb6a2bd3b297e59869491db4d3625b711/bench_data
OLM=https://raw.githubusercontent.com/allenai/olmocr/f7cfe4c22098b154c76b6ec950d1c0a464eecf8d/olmocr
SPACE=https://docling-project-benchmark-explorer-public.hf.space/data/olmocr_bench
REF=ref/9812ef5235429a26
RUN=runs/20261126-114232-EBHNQy-olmocr_bench-granitedocling-500m-20261123
RAW_SHA=210694e01dc380ab6031668ce4a6564534e892af2f25df9bd1a77cbe573b6962  # of the sha256sum listing of all 1,403 files
REF_SHA=718bb6fe5174fe8f6a37285e3b82b59f633b5b87cfe37c7852ef178ce0f3c920

die() { echo "bench.sh: $*" >&2; exit 1; }
get() { curl -fsSL --proto =https --retry 5 -o "$2" "$1"; }

# many <base url> <dir>: every path on stdin, four at a time.
many() {
  local base=$1 dir=$2 p cfg; cfg=$(mktemp)
  while read -r p; do printf 'url = "%s/%s"\noutput = "%s/%s"\n' "$base" "$(python3 -I -c 'import sys, urllib.parse as u; print(u.quote(sys.argv[1]))' "$p")" "$dir" "$p"; done > "$cfg"
  curl -fsSL --proto =https --retry 8 --retry-all-errors --create-dirs -Z --parallel-max 4 -K "$cfg"
}

fetch() { # fetch <inputs> <kind> <job>
  local in=$1 kind=$2 job=$3 g tags pip k f
  mkdir -p "$in"/{wheels,bench,pdf,replay,corpus}
  cp "$HERE"/*.py "$HERE/sample.sha256" "$in/bench/"
  tags=(--python-version 3.12 --implementation cp --abi cp312 --abi abi3 --abi none)
  for ((g = 39; g >= 5; g--)); do tags+=(--platform "manylinux_2_${g}_x86_64"); done
  tags+=(--platform manylinux2014_x86_64 --platform manylinux1_x86_64)
  pip=(python3 -I -B -m pip --isolated --disable-pip-version-check download --require-hashes --only-binary=:all:
    --no-deps --progress-bar off -d "$in/wheels" "${tags[@]}")
  case $kind in
    lite)
      "${pip[@]}" --index-url https://pypi.org/simple -r "$HERE/lite-x86_64.lock"
      cp "$HERE/lite-x86_64.lock" "$in/bench/pypi.lock"
      mkdir -p "$in/model"; get "$LM" "$in/model/granite.litertlm"
      (cd "$in/model" && sha256sum --strict -c "$HERE/lm.sha256") ;;
    hf)
      "${pip[@]}" --index-url https://pypi.org/simple -r "$HERE/hf.lock"
      "${pip[@]}" --index-url https://download.pytorch.org/whl/cpu -r "$HERE/torch.lock"
      cat "$HERE/hf.lock" "$HERE/torch.lock" > "$in/bench/pypi.lock"
      mkdir -p "$in/base"
      while read -r _ f; do get "$BASE/$f" "$in/base/$f"; done < "$HERE/base.sha256"
      (cd "$in/base" && sha256sum --strict -c "$HERE/base.sha256") ;;
    score)
      "${pip[@]}" --index-url https://pypi.org/simple -r "$HERE/score.lock"
      cp "$HERE/score.lock" "$in/bench/pypi.lock"
      mkdir -p "$in/tests" "$in/olm/olmocr/bench/katex" "$in/ibm/raw" "$in/ibm/ref"
      while read -r _ f; do get "$DATA/$f" "$in/tests/$f"; done < "$HERE/tests.sha256"
      (cd "$in/tests" && sha256sum --quiet --strict -c "$HERE/tests.sha256")
      while read -r _ f; do get "$OLM/$f" "$in/olm/olmocr/$f"; done < "$HERE/olmocr.sha256"
      (cd "$in/olm/olmocr" && sha256sum --strict -c "$HERE/olmocr.sha256")
      touch "$in/olm/olmocr/__init__.py" "$in/olm/olmocr/bench/__init__.py"
      sed 's/\.txt$/.raw.txt/' "$HERE/ibm-pages.txt" > "$in/ibm.list"
      many "$SPACE/$RUN" "$in/ibm/raw" < "$in/ibm.list"; many "$SPACE/$REF" "$in/ibm/ref" < "$in/ibm.list"
      for k in raw ref; do
        (cd "$in/ibm/$k" && for f in *.raw.txt; do mv "$f" "${f%.raw.txt}.txt"; done
          LC_ALL=C ls | LC_ALL=C sort | tr '\n' '\0' | xargs -0 sha256sum > "$in/$k.list")
      done
      [ "$(sha256sum < "$in/raw.list" | cut -d' ' -f1)" = "$RAW_SHA" ] || die "IBM's output is not the pinned one"
      [ "$(sha256sum < "$in/ref.list" | cut -d' ' -f1)" = "$REF_SHA" ] || die "IBM's reference is not the pinned one"
      return ;;
  esac
  if [ "${job#*-}" = corpus ]; then
    for f in "$CORPUS"/*/; do mkdir -p "$in/corpus/$(basename "$f")"; cp "$f/page.pdf.gz" "$in/corpus/$(basename "$f")/"; done
    return
  fi
  pdfs "$in" "$job"
  awk -v j="$job" '$1 == j && $3 == "replay" { sub(/\.pdf$/, "", $2); sub("/", "__", $2); print $2 "__page-0001.dclx" }' "$HERE/shards.txt" > "$in/replay.list"
  if [ "$kind" = hf ] && [ -s "$in/replay.list" ]; then
    many "$SPACE/$REF" "$in/replay" < "$in/replay.list"
    (cd "$in/replay" && grep -F -f "$in/replay.list" "$HERE/replay.sha256" | sha256sum --strict -c)
  fi
}

pdfs() { # pdfs <inputs> <job or all>: the job's PDFs
  local in=$1 job=$2
  mkdir -p "$in/pdf"
  if [ "$job" = all ]; then awk '{ print $2 }' "$HERE/sample.sha256"; else awk -v j="$job" '$1 == j { print $2 }' "$HERE/shards.txt"; fi > "$in/pdf.list"
  [ -s "$in/pdf.list" ] || die "no pages for $job"
  many "$DATA/pdfs" "$in/pdf" < "$in/pdf.list"
  (cd "$in/pdf" && grep -F -w -f "$in/pdf.list" "$HERE/sample.sha256" | sha256sum --quiet --strict -c)
}

sandbox() { bash "$CONVERT/models.sh" sandbox; }

run() { # run <inputs> <out> <kind> <job>
  local in=$1 out=$2 kind=$3 job=$4 image=$PYTHON got rc=0 extra=()
  mkdir -p "$out"
  if [ "$kind" = score ]; then image=$PLAYWRIGHT; extra=(--break-system-packages); fi
  docker run -d --name bench --runtime=runsc --network=none \
    --mount "type=bind,src=$in,dst=/inputs,readonly" --mount "type=bind,src=$out,dst=/out" "$image" sleep infinity
  got=$(docker inspect --format '{{.HostConfig.Runtime}} {{.HostConfig.NetworkMode}}' bench)
  [ "$got" = "runsc none" ] || die "the container runs under '$got'"
  docker exec bench python3 -I -B -c '
import socket
try: socket.create_connection(("1.1.1.1", 443), 10)
except OSError as e: print("no network inside:", e)
else: raise SystemExit("the container has a network")'
  docker exec bench python3 -I -B -m pip --isolated --disable-pip-version-check install --no-compile --quiet \
    --root-user-action ignore "${extra[@]}" --no-index --find-links /inputs/wheels --require-hashes --no-deps \
    -r /inputs/bench/pypi.lock 2>&1 | relay
  if [ "$kind" != score ]; then docker exec bench python3 -I -B /inputs/bench/pages.py /tmp/pages 2>&1 | relay; fi
  docker exec bench python3 -I -B "/inputs/bench/$kind.py" "$job" 2> "$out/stderr-$job.txt" | relay || rc=$?
  tail -n 30 "$out/stderr-$job.txt" | relay
  [ -f "$out/meta.json" ] && mv "$out/meta.json" "$out/meta-$job.json"
  docker rm -f bench > /dev/null
  return $rc
}

relay() { # untrusted text to the log: printable ASCII, prefixed, cut short, no workflow commands
  local token; token=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
  echo "::stop-commands::$token"
  LC_ALL=C sed 's/[^[:print:]]//g; s/^/| /' | cut -c1-400
  printf '\n::%s::\n' "$token"
}

verb=$1; shift
"$verb" "$@"
