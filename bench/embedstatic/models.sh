#!/usr/bin/env bash
# models.sh <bench/embed dir> <work> <out> [base|sigs|dyn|all]: the models and token ids every cell runs, made once on
# linux-x86_64. base (the default): token ids and LiteRT's 8 fixed-length files with their buffer census; all: base and
# CTranslate2; sigs and dyn: the single-file LiteRT forms of shrink.py, into <out>/litert-sigs and <out>/litert-dyn.
# Pins as bench/embed/build.sh (embed-bench-2): gte-small at its Hugging Face revision; litert-torch and
# ai-edge-quantizer's dynamic_wi8_afp32 for LiteRT (8 fixed-length buckets); ctranslate2 4.9.0's converter.
# Writes <out>/litert/gte-small.<L>.dyn8.tflite, <out>/ct2-f32 (the bench's model: f32 on disk, int8 at load),
# <out>/ct2-int8 (int8 on disk: the shippable form), <out>/ids/{speed,len200}.ids, <out>/freeze-*.txt.
# LiteRT is exported before CTranslate2, and a CTranslate2 failure is recorded without removing LiteRT's models.
set -euo pipefail
S=$(cd "$1" && pwd); W=$(mkdir -p "$2" && cd "$2" && pwd); O=$(mkdir -p "$3" && cd "$3" && pwd); WHAT=${4:-base}
HERE=$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)
case "$WHAT" in sigs|dyn) O=$O/litert-$WHAT; mkdir -p "$O" ;; base|all) ;; *) echo "unknown $WHAT" >&2; exit 2 ;; esac
PYPI_CUTOFF=2026-11-16T00:00:00Z
TORCH_INDEX=https://download.pytorch.org/whl/cpu
HF=$W/gte-small
mkvenv() { # dir torch_version|- pip args...
  local d=$1 tv=$2; shift 2
  python3 -m venv "$d"
  "$d/bin/python" -m pip install -q pip==26.3
  [ "$tv" = - ] || "$d/bin/python" -m pip install -q "torch==$tv" --index-url "$TORCH_INDEX"
  "$d/bin/python" -m pip install -q --uploaded-prior-to "$PYPI_CUTOFF" "$@"
  "$d/bin/python" -m pip freeze > "$O/freeze-$(basename "$d").txt"
}

echo "::group::fetch thenlper/gte-small"
REV=17e1f347d17fe144873b1201da91788898c639cd; mkdir -p "$HF/1_Pooling"
for f in config.json model.safetensors vocab.txt tokenizer.json tokenizer_config.json special_tokens_map.json modules.json sentence_bert_config.json 1_Pooling/config.json; do
  curl -fsSL --retry 5 -o "$HF/$f" "https://huggingface.co/thenlper/gte-small/resolve/$REV/$f"
done
sha256sum "$HF/model.safetensors" | tee "$O/gte-small.sha256"
echo "::endgroup::"

LITERT_PKGS=(transformers==5.22.1 tokenizers==0.23.3 safetensors==0.8.0 huggingface_hub==2.4.0 \
  litert-torch==0.10.0 ai-edge-litert==2.3.0 ai-edge-quantizer==0.10.1 litert-converter==0.5.0 torchao==0.18.0 numpy==2.5.4)
if [ "$WHAT" = sigs ] || [ "$WHAT" = dyn ]; then
  echo "::group::litert $WHAT (shrink.py)"
  mkvenv "$W/venv-litert" 2.14.1 "${LITERT_PKGS[@]}"
  "$W/venv-litert/bin/python" -I "$HERE/shrink.py" "$WHAT" "$HF" "$O"
  ls -la "$O"
  echo "::endgroup::"
  (cd "$O" && find . -type f ! -name '*.txt' -exec sha256sum {} + | sort -k2) > "$O/MANIFEST.sha256"
  exit 0
fi

echo "::group::tokenize (Hugging Face tokenizer, 512-token truncation, as the bench)"
mkvenv "$W/venv" 2.15.0 transformers==5.22.1 tokenizers==0.23.3 safetensors==0.8.0 huggingface_hub==2.4.0 numpy==2.5.4
PY=$W/venv/bin/python
mkdir -p "$O/ids"
for f in len200 speed; do
  "$PY" -I "$S/py/tok.py" "$HF" "$S/data/$f.jsonl" "$W/$f.ids.jsonl"
  "$PY" -I -c 'import json,sys; o=open(sys.argv[2],"w"); [o.write(" ".join(map(str,json.loads(l)["ids"]))+"\n") for l in open(sys.argv[1]) if l.strip()]' "$W/$f.ids.jsonl" "$O/ids/$f.ids"
  wc -l "$O/ids/$f.ids"
done
echo "::endgroup::"

echo "::group::litert export (8 buckets, dynamic_wi8_afp32)"
mkvenv "$W/venv-litert" 2.14.1 "${LITERT_PKGS[@]}"
"$W/venv-litert/bin/python" -I "$S/py/litert.py" export "$HF" "$W/litert"
mkdir -p "$O/litert"; cp "$W"/litert/*.dyn8.tflite "$O/litert/"
ls -la "$O/litert"
{ "$W/venv-litert/bin/python" -I "$HERE/shrink.py" census "$O/litert" || echo "census exit=$?"; } 2>&1 | tee "$O/litert/census.txt"
echo "::endgroup::"

if [ "$WHAT" = all ]; then
echo "::group::ct2 convert"
set +e
( set -euo pipefail
  "$PY" -m pip install -q --uploaded-prior-to "$PYPI_CUTOFF" ctranslate2==4.9.0 pyyaml==6.0.3
  "$PY" -m pip freeze > "$O/freeze-venv.txt"
  "$PY" -I "$S/py/ct2.py" export "$HF" "$O/ct2-f32"
  "$W/venv/bin/ct2-transformers-converter" --model "$HF" --output_dir "$O/ct2-int8" --quantization int8 --force
  ls -la "$O/ct2-f32" "$O/ct2-int8" ); rc=$?
set -e
echo "ct2 export exit=$rc" | tee "$O/ct2-export.txt"
echo "::endgroup::"
fi
(cd "$O" && find . -type f ! -name '*.txt' -exec sha256sum {} + | sort -k2) > "$O/MANIFEST.sha256"
