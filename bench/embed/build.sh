#!/usr/bin/env bash
# Builds every arm on the runner. Usage: build.sh <bench/embed dir> <work dir>
# Third-party code and model weights are fetched into <work>, never into the checkout.
# The baselines (gte-go assembly, ONNX Runtime f32/int8 and their export) are required: a failure stops the job.
# Each engine listed in <bench/embed>/engines builds in its own step; a failed engine is logged to
# <work>/build-<engine>.log and recorded in <work>/build-status.tsv, and its arms then report NO-RESULT.
# Every PyPI install is pinned and also limited to files uploaded before PYPI_CUTOFF.
set -euo pipefail
S=$(cd "$1" && pwd); W=$2; mkdir -p "$W"/{src,bin,models,ids}; W=$(cd "$W" && pwd)
PYPI_CUTOFF=2026-11-16T00:00:00Z
TORCH_INDEX=https://download.pytorch.org/whl/cpu
RUST=1.100.1
HF=$W/models/gte-small
step() { echo "::group::$*"; }
end() { echo "::endgroup::"; }
size() { du -sbL "$@" 2>/dev/null | awk '{s+=$1} END {print s+0}'; }
note_size() { printf '%s\t%s\t%s\t%s\n' "$1" "$2" "$3" "$4" >> "$W/sizes.tsv"; }  # arm model_bytes runtime_bytes what
: > "$W/sizes.tsv"; printf 'engine\tstatus\n' > "$W/build-status.tsv"

mkvenv() { # dir torch_version|- pip args...
  local d=$1 tv=$2; shift 2
  python3 -m venv "$d"
  "$d/bin/python" -m pip install -q pip==26.3
  [ "$tv" = - ] || "$d/bin/python" -m pip install -q "torch==$tv" --index-url "$TORCH_INDEX"
  "$d/bin/python" -m pip install -q --uploaded-prior-to "$PYPI_CUTOFF" "$@"
  "$d/bin/python" -m pip freeze > "$W/freeze-$(basename "$d").txt"
}
sitepkg() { "$1/bin/python" -c 'import sysconfig; print(sysconfig.get_paths()["purelib"])'; }

step "python venv (baseline)"
mkvenv "$W/venv" 2.15.0 transformers==5.22.1 tokenizers==0.23.3 safetensors==0.8.0 huggingface_hub==2.4.0 \
  onnxruntime==1.31.1 onnx==1.23.2 onnxscript==0.7.2 numpy==2.5.4 protobuf==7.36.2
PY=$W/venv/bin/python
grep -iE '^(torch|transformers|onnxruntime|onnx|numpy|safetensors|tokenizers)==' "$W/freeze-venv.txt"
end

step "fetch thenlper/gte-small"
REV=17e1f347d17fe144873b1201da91788898c639cd; mkdir -p "$HF/1_Pooling"
for f in config.json model.safetensors vocab.txt tokenizer.json tokenizer_config.json special_tokens_map.json modules.json sentence_bert_config.json 1_Pooling/config.json; do
  curl -fsSL --retry 5 -o "$HF/$f" "https://huggingface.co/thenlper/gte-small/resolve/$REV/$f"
done
ls -la "$HF"
end

step "gte-go model + assembly probe"
"$PY" -I "$S/gte-go/convert_model.py" "$HF" "$W/models/gte-small.gtemodel"
(cd "$S/probe-go" && GOFLAGS=-mod=mod CGO_ENABLED=0 go build -o "$W/bin/gtego_asm" .)
go version -m "$W/bin/gtego_asm" | grep -E 'CGO_ENABLED|GOARCH|GOAMD64|GOARM64' | tr '\n' ' '; echo
note_size gtego_asm "$(size "$W/models/gte-small.gtemodel")" "$(size "$W/bin/gtego_asm")" "static Go binary"
end

step "ONNX export (torch.onnx) + ONNX Runtime dynamic int8"
"$PY" -I "$S/ort/ort.py" "$HF" "$W/models" export
ORTPKG=$(sitepkg "$W/venv")/onnxruntime
for a in ort_f32 ort_f32_ids; do note_size $a "$(size "$W/models/gte-small.onnx")" "$(size "$ORTPKG")" "onnxruntime python package"; done
for a in ort_int8 ort_int8_ids; do note_size $a "$(size "$W/models/gte-small.int8.onnx")" "$(size "$ORTPKG")" "onnxruntime python package"; done
end

step "tokenize inputs (outside every timer)"
for f in len200 speed; do "$PY" -I "$S/py/tok.py" "$HF" "$S/data/$f.jsonl" "$W/ids/$f.ids.jsonl"; done
end

rust() {
  command -v rustup >/dev/null || { curl -fsSL https://sh.rustup.rs | sh -s -- -y --profile minimal --default-toolchain none; }
  export PATH=$HOME/.cargo/bin:$PATH
  rustup toolchain install "$RUST" --profile minimal "$@"
}
cargo_build() { # extra cargo args...
  local lock=(--locked); [ -f "$S/tract/Cargo.lock" ] || lock=()
  CARGO_TARGET_DIR=$W/cargo-target cargo +"$RUST" build --release --manifest-path "$S/tract/Cargo.toml" "${lock[@]}" "$@"
  cp "$S/tract/Cargo.lock" "$W/Cargo.lock"
}

build_tract() {
  rust
  cargo_build
  cp "$W/cargo-target/release/embtract" "$W/bin/embtract"
  for a in tract_f32; do note_size $a "$(size "$W/models/gte-small.onnx")" "$(size "$W/bin/embtract")" "Rust binary, glibc dynamic"; done
  for a in tract_int8; do note_size $a "$(size "$W/models/gte-small.int8.onnx")" "$(size "$W/bin/embtract")" "Rust binary, glibc dynamic"; done
  ldd "$W/bin/embtract" || true
}

build_tract_wasm() {
  rust --target wasm32-wasip1
  RUSTFLAGS="-C target-feature=+simd128" cargo_build --target wasm32-wasip1
  cp "$W/cargo-target/wasm32-wasip1/release/embtract.wasm" "$W/bin/embtract.wasm"
  (cd "$S/wasmhost" && CGO_ENABLED=0 go build -o "$W/bin/wasmhost" .)
  for a in tract_wasm_f32; do note_size $a "$(size "$W/models/gte-small.onnx")" "$(size "$W/bin/embtract.wasm" "$W/bin/wasmhost")" "wasm module + Go wazero host"; done
  for a in tract_wasm_int8; do note_size $a "$(size "$W/models/gte-small.int8.onnx")" "$(size "$W/bin/embtract.wasm" "$W/bin/wasmhost")" "wasm module + Go wazero host"; done
}

build_ct2() {
  "$PY" -m pip install -q --uploaded-prior-to "$PYPI_CUTOFF" ctranslate2==4.9.0 pyyaml==6.0.3
  "$PY" -m pip freeze > "$W/freeze-venv.txt"
  "$PY" -I "$S/py/ct2.py" export "$HF" "$W/models/ct2"
  local sp; sp=$(sitepkg "$W/venv")
  for a in ct2_f32 ct2_int8; do note_size $a "$(size "$W/models/ct2")" "$(size "$sp/ctranslate2" "$sp/ctranslate2.libs")" "ctranslate2 python package"; done
}

build_litert() {
  mkvenv "$W/venv-litert" 2.14.1 transformers==5.22.1 tokenizers==0.23.3 safetensors==0.8.0 huggingface_hub==2.4.0 \
    litert-torch==0.10.0 ai-edge-litert==2.3.0 ai-edge-quantizer==0.10.1 litert-converter==0.5.0 torchao==0.18.0 numpy==2.5.4
  "$W/venv-litert/bin/python" -I "$S/py/litert.py" export "$HF" "$W/models/litert"
  local sp; sp=$(sitepkg "$W/venv-litert")
  note_size litert_f32 "$(size "$W/models/litert/gte-small.512.tflite")" "$(size "$sp/ai_edge_litert")" "ai-edge-litert python package; model is one of 8 length buckets"
  note_size litert_int8 "$(size "$W/models/litert/gte-small.512.dyn8.tflite")" "$(size "$sp/ai_edge_litert")" "ai-edge-litert python package; model is one of 8 length buckets"
}

build_executorch() {
  mkvenv "$W/venv-et" 2.15.0 executorch==1.6.0 torchao==0.18.0 transformers==5.22.1 tokenizers==0.23.3 \
    safetensors==0.8.0 huggingface_hub==2.4.0 numpy==2.5.4
  "$W/venv-et/bin/python" -I "$S/py/et.py" export "$HF" "$W/models/et"
  local sp; sp=$(sitepkg "$W/venv-et")
  note_size et_xnn_f32 "$(size "$W/models/et/gte-small.xnn.pte")" "$(size "$sp/executorch")" "executorch python package"
  note_size et_xnn_int8 "$(size "$W/models/et/gte-small.xnn.dyn8.pte")" "$(size "$sp/executorch")" "executorch python package"
}

build_iree() {
  mkvenv "$W/venv-iree" - iree-base-compiler==3.13.0 iree-base-runtime==3.13.0 onnx==1.23.2 numpy==2.5.4
  local B=$W/venv-iree/bin M=$W/models/iree; mkdir -p "$M"
  "$B/iree-import-onnx" "$W/models/gte-small.onnx" -o "$M/gte-small.mlir"
  local C=(--iree-hal-target-device=local --iree-hal-local-target-device-backends=llvm-cpu)
  "$B/iree-compile" "$M/gte-small.mlir" "${C[@]}" --iree-llvmcpu-target-cpu=host -o "$M/host.vmfb"
  "$B/iree-compile" "$M/gte-small.mlir" "${C[@]}" --iree-llvmcpu-target-cpu=generic -o "$M/generic.vmfb"
  rm -f "$M/gte-small.mlir"
  local sp; sp=$(sitepkg "$W/venv-iree")
  note_size iree_host_f32 "$(size "$M/host.vmfb")" "$(size "$sp/iree/_runtime_libs")" "iree runtime libs"
  note_size iree_generic_f32 "$(size "$M/generic.vmfb")" "$(size "$sp/iree/_runtime_libs")" "iree runtime libs"
}

for e in $(grep -vE '^\s*(#|$)' "$S/engines"); do
  step "engine $e"
  t0=$(date +%s)
  # errexit is ignored inside a tested command, so the subshell runs untested with the caller's -e off.
  set +e; ( set -euo pipefail; "build_$e" ) > "$W/build-$e.log" 2>&1; rc=$?; set -e
  if [ $rc = 0 ]; then st=ok; else st="FAILED($rc)"; tail -40 "$W/build-$e.log"; fi
  printf '%s\t%s\t%ss\n' "$e" "$st" "$(( $(date +%s) - t0 ))" | tee -a "$W/build-status.tsv"
  end
done
cat "$W/build-status.tsv" "$W/sizes.tsv"
echo BUILD-OK
