#!/usr/bin/env bash
# Runs every arm. Usage: run.sh <bench/embed dir> <work dir> <results dir>
# Phase 1: 3 interleaved rounds, every arm at ONE thread, on len200.jsonl.
# Phase 2: once at 4 threads/workers on len200.jsonl.
# Phase 3: fidelity of every arm on speed.jsonl against ref_gte.npy (embedded at 4 threads; threads do not change the math).
# The legacy arms (gtego_asm, ort_f32, ort_int8) read text and tokenize inside their timer, as on Nov 4.
# Every *_ids arm and every engine arm reads the token ids build.sh produced (py/tok.py), so its timer
# covers inference and pooling only. An arm is killed after ARM_TIMEOUT seconds.
# A failed arm is recorded with its exit status and output; the script never stops on one.
set -uo pipefail
S=$(cd "$1" && pwd); W=$(cd "$2" && pwd); R=$3; mkdir -p "$R/out" "$R/runs"; R=$(cd "$R" && pwd)
HF=$W/models/gte-small; PY=$W/venv/bin/python; M=$W/models; ARM_TIMEOUT=1500
GM=$M/gte-small.gtemodel; F32=$M/gte-small.onnx; I8=$M/gte-small.int8.onnx
export OMP_NUM_THREADS=1 MKL_NUM_THREADS=1

{
  echo "== lscpu"; lscpu
  echo "== nproc"; nproc
  echo "== cpuinfo flags (avx512*, sve*, asimd*)"
  grep -m1 -E '^(flags|Features)' /proc/cpuinfo | tr ' ' '\n' | grep -E '^(avx512|sve|asimd)' | sort -u | tr '\n' ' '; echo
  echo "== model name"; grep -m1 -E '^model name' /proc/cpuinfo || echo "(none; see lscpu Model name)"
  echo "== uptime"; uptime
  echo "== build status"; cat "$W/build-status.tsv"
} > "$R/host.txt" 2>&1
cat "$R/host.txt"

ARMS="gtego_asm ort_f32 ort_int8 ort_f32_ids ort_int8_ids"
for e in $(grep -vE '^\s*(#|$)' "$S/engines"); do
  case $e in
    tract) ARMS+=" tract_f32 tract_int8" ;;
    tract_wasm) ARMS+=" tract_wasm_f32 tract_wasm_int8" ;;
    ct2) ARMS+=" ct2_f32 ct2_int8" ;;
    litert) ARMS+=" litert_f32 litert_int8" ;;
    executorch) ARMS+=" et_xnn_f32 et_xnn_int8" ;;
    iree) ARMS+=" iree_host_f32 iree_generic_f32" ;;
  esac
done
echo "arms: $ARMS"

cmd() { # arm threads input-stem output
  local a=$1 t=$2 i=$W/ids/$3.ids.jsonl o=$4
  case $a in
    gtego_*) echo env GOMAXPROCS=$t "$W/bin/$a" "$GM" "$S/data/$3.jsonl" "$o" "$t" ;;
    ort_f32|ort_int8) echo "$PY" -I "$S/ort/ort.py" "$HF" "$M" run $a "$t" "$S/data/$3.jsonl" "$o" ;;
    ort_*_ids) echo "$PY" -I "$S/py/ortids.py" "$M" $a "$i" "$o" "$t" ;;
    tract_f32) echo "$W/bin/embtract" "$F32" "$i" "$o" "$t" ;;
    tract_int8) echo "$W/bin/embtract" "$I8" "$i" "$o" "$t" ;;
    tract_wasm_f32) echo "$W/bin/wasmhost" "$W/bin/embtract.wasm" "$F32" "$i" "$o" "$t" ;;
    tract_wasm_int8) echo "$W/bin/wasmhost" "$W/bin/embtract.wasm" "$I8" "$i" "$o" "$t" ;;
    # CTranslate2 runs its intra-op threads through OpenMP, which the exported OMP_NUM_THREADS=1 would cap.
    ct2_*) echo env OMP_NUM_THREADS=$t "$PY" -I "$S/py/ct2.py" run "$M/ct2" $a "$i" "$o" "$t" ;;
    litert_*) echo "$W/venv-litert/bin/python" -I "$S/py/litert.py" run "$M/litert" $a "$i" "$o" "$t" ;;
    et_*) echo "$W/venv-et/bin/python" -I "$S/py/et.py" run "$M/et" $a "$i" "$o" "$t" ;;
    iree_*) echo "$W/venv-iree/bin/python" -I "$S/py/ireearm.py" run "$M/iree" $a "$i" "$o" "$t" ;;
  esac
}

# An arm whose first one-thread round takes longer than SLOW_S seconds skips its other speed rounds
# (exit 125, SKIPPED), so one slow kernel path cannot push the job past its time limit; its fidelity still runs.
SLOW_S=300; SLOW=" "
run() { # phase round arm threads input-stem output
  local ph=$1 r=$2 a=$3 t=$4 i=$5 o=$6 log="$R/runs/$1-r$2-$3-t$4.log" u0 st line t0 dt
  u0=$(cut -d' ' -f1-3 /proc/loadavg)
  if [ "$ph" != fid ] && [[ $SLOW == *" $a "* ]]; then
    printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$ph" "$r" "$a" "$t" 125 "$u0" "SKIPPED: t1 round 1 took over ${SLOW_S}s" | tee -a "$R/runs.tsv"
    return
  fi
  t0=$(date +%s)
  timeout $ARM_TIMEOUT $(cmd "$a" "$t" "$i" "$o") > "$log" 2>&1; st=$?
  dt=$(( $(date +%s) - t0 ))
  [ "$ph$r" = t11 ] && [ $dt -gt $SLOW_S ] && SLOW+="$a "
  line=$(grep -E 'per_s=' "$log" | tail -1)
  [ -n "$line" ] || line="NO-RESULT: $(tail -3 "$log" | tr '\n' ' ')"
  printf '%s\t%s\t%s\t%s\t%s\t%s\t%s\n' "$ph" "$r" "$a" "$t" "$st" "$u0" "$line wall=${dt}s" | tee -a "$R/runs.tsv"
}

printf 'phase\tround\tarm\tthreads\texit\tload_before\tresult\n' > "$R/runs.tsv"
for r in 1 2 3; do for a in $ARMS; do run t1 $r $a 1 len200 "$R/out/$a.len200.t1.bin"; done; done
for a in $ARMS; do run t4 1 $a 4 len200 "$R/out/$a.len200.t4.bin"; done
for a in $ARMS; do run fid 1 $a 4 speed "$R/out/$a.speed.bin"; done

FA=(); for a in $ARMS; do FA+=("$a=$R/out/$a.speed.bin"); done
"$PY" -I "$S/fid.py" "$S/data/ref_gte.npy" "$R" "${FA[@]}" 2>&1 | tee "$R/fidelity.txt"
cp "$W/sizes.tsv" "$W/build-status.tsv" "$R/"
cp "$W"/freeze-*.txt "$R/" 2>/dev/null
cp "$W/Cargo.lock" "$R/" 2>/dev/null
"$PY" -I "$S/summarize.py" "$R" 2>&1 | tee "$R/summary.md"
rm -f "$R"/out/*.len200.t*.bin
echo "== uptime end"; uptime | tee -a "$R/host.txt"
