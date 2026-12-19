#!/usr/bin/env bash
# models.sh: gte-small to LiteRT, one file with 8 fixed-length signatures, int8 dynamic range. The steps of
# .github/workflows/model-gte-small-litert.yml that touch the conversion's inputs.
#
#   fetch <inputs>            on the host: the Python wheels of the two locks into <inputs>/wheels and the Hugging Face
#                             files of hf.sha256 into <inputs>/gte-small. Wheels only, and nothing is installed, imported
#                             or executed.
#   sandbox                   on the host: gVisor as a Docker runtime, and the base image.
#   blocked                   on the host: refused when a host no allowlist names answers, by name or by address:
#                             the job's egress policy holds.
#   start <inputs> <out>      on the host: the conversion's container, under gVisor with no network, <inputs> and this
#                             directory read-only and <out> writable; refused unless both properties are observed.
#   convert <inputs> <out>    on the host: start, then `inside` in that container, then <out> is the container's to
#                             write and nobody's to trust (collect).
#   collect <out> <dir>       on the host: remove the container, refused while it still exists, then the fixed output
#                             names of <out>, regular files only, into <dir>.
#   show <file>               on the host: a file holding untrusted text, printed as `relay` prints it.
#   sha256 <file>             on the host: the file's sha256, refused unless it is 64 lowercase hex digits.
#   same <a> <b>              on the host: whether two sha256 are the same, refused unless both are one.
#   inside                    in the container: install from /inputs/wheels, convert, build the refused-model fixtures.
#
# The conversion runs third-party Python, so it runs where it can reach nothing: the inputs are pinned and fetched
# first, and the container has no network. Nothing here writes under this directory, which feov-embed's source digest
# covers.
set -euo pipefail
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)

HF_REPO=thenlper/gte-small
HF_REV=17e1f347d17fe144873b1201da91788898c639cd
TORCH_INDEX=https://download.pytorch.org/whl/cpu
# The base image, python:3.12-slim: the interpreter and the glibc the wheels are chosen for.
IMAGE=docker.io/library/python@sha256:0f59c3b79279cf86522808185036a94dea807d1588f3c954763aeb2b380e15d6
IMAGE_GLIBC_MINOR=41
# A point release: a bare date path serves that date's latest point release.
GVISOR=20261207.4
GVISOR_URL=https://storage.googleapis.com/gvisor/releases/release/$GVISOR/x86_64/gvisor.tar.zstd
CONTAINER=feov-embed-convert

# What `collect` takes from the container's output, and nothing else.
MODEL=gte-small.int8.tflite
LOGS=(convert.txt freeze.txt)
FIXTURES=(dup-length max-not-512 wrong-input-name wrong-output-shape wrong-input-type three-inputs rank3-input
  wrong-output-name wrong-output-type two-outputs batch-2 mask-length bad-signature-subgraph bad-signature-input
  bad-signature-output buffer-outside custom-options-outside external-buffer no-subgraph wrong-version
  unknown-custom-op short-output unallocated-output)

die() { echo "models.sh: $*" >&2; exit 1; }

# relay: untrusted text from stdin to the job log. Each line is prefixed and cut to printable ASCII, so none passes for
# the job's own, and no workflow command in it runs: the runner also acts on `##[` in the middle of a line.
relay() {
  local token
  token=$(od -An -N16 -tx1 /dev/urandom | tr -d ' \n')
  echo "::stop-commands::$token"
  LC_ALL=C sed 's/[^[:print:]]//g; s/^/| /'
  printf '\n::%s::\n' "$token"
}

show() { relay < "$1"; }

is_sha256() { local LC_ALL=C; [[ $1 =~ ^[0-9a-f]{64}$ ]]; }

sha256() { # macOS ships shasum, and Git for Windows sha256sum
  local tool=(sha256sum) sum
  command -v sha256sum > /dev/null || tool=(shasum -a 256)
  sum=$("${tool[@]}" < "$1") || die "hashing $1 failed"
  sum=${sum%% *}
  is_sha256 "$sum" || die "$1 has no sha256"
  echo "$sum"
}

same() {
  if ! is_sha256 "$1" || ! is_sha256 "$2"; then die "not two sha256: '$1' and '$2'"; fi
  if [ "$1" = "$2" ]; then echo "the two conversions are byte-identical: $1"
  else echo "the two conversions are DIFFERENT: convert-a $1, convert-b $2"; fi
}

exists() { # the conversion's container, running or not; refused when Docker cannot say
  local names
  names=$(docker ps --all --format '{{.Names}}') || die "docker cannot list its containers"
  grep -qxF "$CONTAINER" <<< "$names"
}

remove() {
  if exists; then docker rm -f "$CONTAINER" > /dev/null || true; fi
  if exists; then die "the container $CONTAINER still exists"; fi
}

hf_check() { (cd "$1" && sha256sum --strict -c "$HERE/hf.sha256"); }

fetch() { # fetch <inputs>
  local in=$1 g f
  if [ -e "$in" ] && [ -n "$(ls -A "$in")" ]; then die "$in is not empty"; fi
  mkdir -p "$in/wheels" "$in/gte-small"
  # The container's interpreter and every platform tag its glibc accepts: pip matches --platform literally.
  local tags=(--python-version 3.12 --implementation cp --abi cp312)
  for ((g = IMAGE_GLIBC_MINOR; g >= 5; g--)); do tags+=(--platform "manylinux_2_${g}_x86_64"); done
  for g in manylinux2014 manylinux2010 manylinux1; do tags+=(--platform "${g}_x86_64"); done
  # The runner image's own pip, never a downloaded one, and one call per index. --isolated ignores the environment
  # and the user's configuration, so no other index is read.
  local pip=(python3 -I -B -m pip --isolated --disable-pip-version-check download --require-hashes
    --only-binary=:all: --no-deps --progress-bar off -d "$in/wheels" "${tags[@]}")
  "${pip[@]}" --index-url https://pypi.org/simple -r "$HERE/requirements.lock" 2>&1 | relay
  "${pip[@]}" --index-url "$TORCH_INDEX" -r "$HERE/requirements-torch.lock" 2>&1 | relay
  python3 -I -B "$HERE/fence.py" --wheels "$in/wheels" "$HERE/requirements.lock" "$HERE/requirements-torch.lock"
  while read -r _ f; do
    mkdir -p "$in/gte-small/$(dirname "$f")"
    curl -fsSL --proto =https --retry 5 -o "$in/gte-small/$f" -w "$f served by %{urle.host}\n" \
      "https://huggingface.co/$HF_REPO/resolve/$HF_REV/$f"
  done < "$HERE/hf.sha256"
  hf_check "$in/gte-small"
}

sandbox() {
  local tmp want
  tmp=$(mktemp -d)
  curl -fsSL --proto =https --retry 5 -o "$tmp/gvisor.tar.zstd" "$GVISOR_URL"
  (cd "$tmp" && sha512sum --strict -c "$HERE/gvisor.sha512")
  tar --zstd -tf "$tmp/gvisor.tar.zstd" > "$tmp/list"
  for want in runsc containerd-shim-runsc-v1; do
    grep -qxF "$want" "$tmp/list" || die "$GVISOR_URL holds no $want"
  done
  # runsc runs the binaries of gvisor-bin/, which it looks for beside itself.
  sudo tar --zstd -xf "$tmp/gvisor.tar.zstd" -C /usr/local/bin
  rm -rf "$tmp"
  sudo /usr/local/bin/runsc install
  # Harden-Runner's agent restarts Docker as its job starts, and systemd refuses a unit restarted too often: the count
  # starts over here.
  sudo systemctl reset-failed docker.service docker.socket
  sudo systemctl restart docker || { sudo journalctl --no-pager -n 40 -u docker.service; die "Docker did not restart"; }
  docker info --format '{{range $name, $_ := .Runtimes}}{{println $name}}{{end}}' | tee /dev/stderr | grep -qxF runsc ||
    die "docker info lists no runsc runtime"
  docker pull --quiet "$IMAGE"
}

blocked() {
  local url
  for url in https://example.com/ https://1.1.1.1/; do
    if curl -sS -o /dev/null --max-time 20 "$url"; then die "$url answers: egress is not blocked"; fi
  done
  echo "neither example.com nor 1.1.1.1 answers"
}

start() { # start <inputs> <out>
  local in out
  in=$(cd "$1" && pwd); out=$(cd "$2" && pwd)
  [ -z "$(ls -A "$out")" ] || die "$out is not empty"
  docker run -d --name "$CONTAINER" --runtime=runsc --network=none \
    --mount "type=bind,src=$in,dst=/inputs,readonly" --mount "type=bind,src=$HERE,dst=/convert,readonly" \
    --mount "type=bind,src=$out,dst=/out" "$IMAGE" sleep infinity
  # Asserted on the container the conversion runs in, before anything from the inputs runs there.
  local got
  got=$(docker inspect --format '{{.HostConfig.Runtime}} {{.HostConfig.NetworkMode}}' "$CONTAINER")
  echo "docker inspect: $got"
  [ "$got" = "runsc none" ] || die "the container runs under '$got', not runsc with no network"
  # The kernel it runs on is gVisor's. runsc applies Docker's seccomp profile, which denies reading the kernel log, so a
  # second container, holding nothing but that capability, prints gVisor's log and states the kernel the two share.
  local host witness kernel
  host=$(cat /proc/version)
  witness=$(docker run --rm --runtime=runsc --network=none --cap-add=SYSLOG "$IMAGE" sh -c 'dmesg && cat /proc/version')
  kernel=$(docker exec "$CONTAINER" cat /proc/version)
  printf 'witness:\n%s\nthe container runs on: %s\nthe host runs on: %s\n' "$witness" "$kernel" "$host" | relay
  grep -q 'Starting gVisor' <<< "$witness" || die "a container under runsc does not print gVisor's kernel log"
  if [ "$kernel" != "$(tail -1 <<< "$witness")" ] || [ "$kernel" = "$host" ]; then die "the container is not on gVisor's kernel"; fi
  docker exec "$CONTAINER" python -I -B -c '
import socket, sys
open_ = 0
for what, act in (("resolving pypi.org", lambda: socket.getaddrinfo("pypi.org", 443)),
                  ("connecting to 1.1.1.1:443", lambda: socket.create_connection(("1.1.1.1", 443), 10))):
    try:
        act()
    except OSError as e:
        print(what, "from inside fails:", repr(e))
    else:
        print(what, "from inside SUCCEEDS"); open_ = 1
for d in ("/inputs", "/convert"):
    try:
        open(d + "/w", "w")
    except OSError as e:
        print("writing", d, "from inside fails:", repr(e))
    else:
        print("writing", d, "from inside SUCCEEDS"); open_ = 1
sys.exit(open_)' 2>&1 | relay || die "the container is not isolated"
}

convert() { # convert <inputs> <out>
  hf_check "$1/gte-small"
  start "$1" "$2"
  local rc=0
  docker exec "$CONTAINER" bash /convert/models.sh inside 2>&1 | relay || rc=$?
  remove
  [ $rc = 0 ] || die "the conversion exited $rc"
}

collect() { # collect <out> <dir>: model/, refused/ and logs/, each as one artifact
  local out=$1 dir=$2 f d
  remove  # first: convert can be cut off with the container alive, which could change <out> between a check and a read
  for d in "$out" "$out/refused" "$out/logs"; do
    if [ -L "$d" ] || [ ! -d "$d" ]; then die "$d is not a directory"; fi
  done
  take() { # take <from> <to>
    if [ -L "$1" ] || [ ! -f "$1" ]; then die "$1 is not a regular file"; fi
    install -D -m 0644 "$1" "$2"
  }
  # The logs first: a conversion that failed still reports.
  for f in "${LOGS[@]}"; do [ ! -e "$out/logs/$f" ] || take "$out/logs/$f" "$dir/logs/$f"; done
  take "$out/$MODEL" "$dir/model/$MODEL"
  for f in "${FIXTURES[@]}"; do take "$out/refused/$f.tflite" "$dir/refused/$f.tflite"; done
  (cd "$dir/refused" && sha256sum -- *.tflite | tee SHA256SUMS)
}

inside() {
  local pip=(python -I -B -m pip --isolated --disable-pip-version-check install --no-compile --root-user-action ignore
    --no-index --find-links /inputs/wheels --require-hashes)
  mkdir -p /out/refused /out/logs /tmp/work
  exec > >(tee /out/logs/convert.txt) 2>&1
  # pip first, by the image's own pip, so the new one is hash-checked before it runs; then both locks at once, because
  # torch's dependencies and the PyPI group require each other's hashes.
  grep '^pip==' /convert/requirements.lock > /tmp/pip.lock
  "${pip[@]}" -r /tmp/pip.lock
  "${pip[@]}" -r /convert/requirements.lock -r /convert/requirements-torch.lock
  python -I -B -m pip --isolated freeze --all > /out/logs/freeze.txt
  python -I -B /convert/shrink.py sigs /inputs/gte-small /tmp/work
  python -I -B /convert/shrink.py merge /tmp/work/gte-small.sigs.tflite "/out/$MODEL"
  python -I -B /convert/fixtures.py /out/refused
  ls -l /out /out/refused
}

verb=${1:-}; shift || true
case "$verb:$#" in
  fetch:1 | sandbox:0 | blocked:0 | start:2 | convert:2 | collect:2 | inside:0 | show:1 | sha256:1 | same:2) "$verb" "$@" ;;
  *) sed -n '2,/^set /p' "${BASH_SOURCE[0]}" | grep '^#' >&2; exit 2 ;;
esac
