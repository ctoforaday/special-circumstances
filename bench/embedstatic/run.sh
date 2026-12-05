#!/usr/bin/env bash
# run.sh <target> <builds dir> <models dir> <out dir>
# On the target's own runner: each engine's probe that built, one thread. CT2 runs its models; LiteRT runs every
# configuration in LITERT below (the 8-file baseline as the control, then the shrink variants). Fidelity: speed.ids
# (300 texts) once per model or configuration. Speed: len200.ids (100 real 200-word chunks), 3 rounds, interleaved
# across everything that runs. Writes <out>/*.f32 (vectors, scored against ref_gte.npy by tally.py on Linux),
# <out>/runs.tsv, <out>/<engine>-*.log, <out>/host.txt, <out>/imports-<engine>.txt. A probe or model that is missing,
# or a run that fails, is recorded, never fatal.
set -uo pipefail
TARGET=$1; B=$(cd "$2" && pwd); M=$(cd "$3" && pwd); O=$(mkdir -p "$4" && cd "$4" && pwd)
WIN=0; case "$TARGET" in windows-*) WIN=1 ;; esac
mp() { if [ $WIN = 1 ]; then cygpath -w "$1"; else echo "$1"; fi; }
{ uname -a; echo "ImageOS=${ImageOS:-} ImageVersion=${ImageVersion:-}"
  case "$TARGET" in
    linux-*) lscpu; grep -m1 -E '^(flags|Features)' /proc/cpuinfo | tr ' ' '\n' | grep -E '^(avx512|avx2|sve|asimd|i8mm|asimddp)' | sort -u | tr '\n' ' '; echo ;;
    darwin-*) sysctl -n machdep.cpu.brand_string hw.ncpu hw.optional.arm.FEAT_I8MM hw.optional.arm.FEAT_DotProd 2>&1; sw_vers ;;
    windows-*) powershell -NoProfile -Command "Get-CimInstance Win32_Processor | Select-Object Name,NumberOfCores,NumberOfLogicalProcessors | Format-List; (Get-CimInstance Win32_OperatingSystem).Caption" ;;
  esac; uptime 2>/dev/null; } > "$O/host.txt" 2>&1
cat "$O/host.txt"
printf 'engine\tmodel\tkind\tround\texit\tline\n' > "$O/runs.tsv"
bin() { local f; for f in "$B/build-$1-$TARGET/embprobe-$1" "$B/build-$1-$TARGET/embprobe-$1.exe"; do [ -f "$f" ] && { chmod +x "$f"; echo "$f"; return; }; done; }
# LiteRT configurations: <name> <mode> <model path under the models dir> <param> (probe.cpp's LiteRT modes).
# Measured in run 47549003013 and dropped here: c512, c128_512, c256_512 (fewer buckets), bfix_exact (the fixed 512
# file resized at run time: RESHAPE fails to prepare), b1_*/b2_exact (no model: conversion failed).
LITERT='base8 files litert 64,128,192,256,320,384,448,512
a_sigs sigs litert-sigs/gte-small.sigs.dyn8.tflite -
a_sigs_nonames sigs litert-sigs/gte-small.sigs-nonames.dyn8.tflite -
b3_exact resize litert-dyn/gte-small.b3.dyn8.tflite 1
b3_g64 resize litert-dyn/gte-small.b3.dyn8.tflite 64
b3v2_exact resize litert-dyn/gte-small.b3v2.dyn8.tflite 1
b2v2_exact resize litert-dyn/gte-small.b2v2.dyn8.tflite 1'
models() { case $1 in litert) echo "$LITERT" | cut -d' ' -f1 ;; ct2) echo ct2-int8 ct2-f32 ;; esac; }
spec() { echo "$LITERT" | awk -v n="$1" '$1 == n { print $2, $3, $4 }'; }  # mode, path, param of a LiteRT config
one() { # one <engine> <model> <kind> <round> <ids file>
  local e=$1 m=$2 k=$3 r=$4 ids=$5 x md pa path=$2 args=(); x=$(bin "$e")
  if [ -z "$x" ]; then printf '%s\t%s\t%s\t%s\tMISSING\t\n' "$e" "$m" "$k" "$r" >> "$O/runs.tsv"; return; fi
  if [ "$e" = litert ]; then
    read -r md path pa <<< "$(spec "$m")"
    args=("$md" "$pa")
    if [ ! -e "$M/$path" ]; then printf '%s\t%s\t%s\t%s\tNO-MODEL\t%s\n' "$e" "$m" "$k" "$r" "$path" | tee -a "$O/runs.tsv"; return; fi
  fi
  CT2_VERBOSE=1 "$x" "$(mp "$M/$path")" 1 "${args[@]}" < "$ids" > "$O/$k-$m-r$r.f32" 2> "$O/$e-$m-$k-r$r.log"; local rc=$?
  printf '%s\t%s\t%s\t%s\t%s\t%s\n' "$e" "$m" "$k" "$r" "$rc" "$(grep -E '^load=' "$O/$e-$m-$k-r$r.log" | tail -1)" | tee -a "$O/runs.tsv"
  [ $rc = 0 ] || tail -5 "$O/$e-$m-$k-r$r.log"
  [ "$k" = speed ] && rm -f "$O/$k-$m-r$r.f32"
}
for e in litert ct2; do
  x=$(bin "$e"); [ -n "$x" ] || continue
  case "$TARGET" in
    linux-*) { file "$x"; readelf -lW "$x" | grep -E 'INTERP|DYNAMIC' || echo "no INTERP or DYNAMIC program header"; } > "$O/imports-$e.txt" 2>&1 ;;
    darwin-*) otool -L "$x" > "$O/imports-$e.txt" 2>&1 ;;
    windows-*) cp "$B/build-$e-$TARGET/imports.txt" "$O/imports-$e.txt" 2>/dev/null ;;
  esac
done
for e in litert ct2; do [ -n "$(bin "$e")" ] || continue; for m in $(models $e); do one "$e" "$m" fid 1 "$M/ids/speed.ids"; done; done
for r in 1 2 3; do
  if [ -n "$(bin litert)" ]; then for m in $(models litert); do one litert "$m" speed "$r" "$M/ids/len200.ids"; done; fi
  [ -n "$(bin ct2)" ] && one ct2 ct2-int8 speed "$r" "$M/ids/len200.ids"
done
cat "$O/runs.tsv"
