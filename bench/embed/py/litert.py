# LiteRT arm (XNNPACK, the interpreter's default CPU delegate). litert-torch 0.10.0 cannot convert the
# dynamic sequence axis (its int64->int32 pass fails on the symbolic arange), so the model is converted at
# fixed lengths, one model per 64-token bucket up to 512. A text runs in the smallest bucket that holds it,
# padded with [PAD] and a zero attention mask; pooling covers the real tokens only. Padding costs compute
# the other arms do not pay. litert_int8 is ai-edge-quantizer's dynamic_wi8_afp32 recipe (int8 per-channel
# weights, activations quantized on the fly: a dynamic scheme).
# Usage: litert.py export <hf_model_dir> <out_dir>
#        litert.py run <out_dir> <litert_f32|litert_int8> <input.ids.jsonl> <output.bin> <threads>
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np
import idsio

BUCKETS = list(range(64, 513, 64))
F = {'litert_f32': 'gte-small.{}.tflite', 'litert_int8': 'gte-small.{}.dyn8.tflite'}

if sys.argv[1] == 'export':
    import torch, litert_torch
    from ai_edge_quantizer import quantizer, recipe
    hf, out = sys.argv[2], sys.argv[3]; os.makedirs(out, exist_ok=True)
    m = idsio.Wrap.make(hf)
    for L in BUCKETS:
        args = (torch.zeros((1, L), dtype=torch.int64), torch.ones((1, L), dtype=torch.int64))
        f32 = os.path.join(out, F['litert_f32'].format(L)); litert_torch.convert(m, args).export(f32)
        q = quantizer.Quantizer(f32); q.load_quantization_recipe(recipe.dynamic_wi8_afp32())
        q.quantize().export_model(os.path.join(out, F['litert_int8'].format(L)), overwrite=True)
    print('exported', {f: os.path.getsize(os.path.join(out, f)) for f in sorted(os.listdir(out))})
    sys.exit(0)

from ai_edge_litert.interpreter import Interpreter
md, arm, inp, outp, th = sys.argv[2], sys.argv[3], sys.argv[4], sys.argv[5], int(sys.argv[6])
R = {}
for L in BUCKETS:
    it = Interpreter(model_path=os.path.join(md, F[arm].format(L)), num_threads=th)
    sigs = it.get_signature_list(); name = next(iter(sigs)); runner = it.get_signature_runner(name)
    det = runner.get_input_details()
    R[L] = (it, runner, det, sorted(det), list(runner.get_output_details()))
print('signature', name, sigs[name], flush=True)


def hidden(x):
    n = len(x); L = next(b for b in BUCKETS if b >= n)
    _, runner, det, ins, outs = R[L]
    ids = np.zeros((1, L), np.int64); ids[0, :n] = x
    mask = np.zeros((1, L), np.int64); mask[0, :n] = 1
    feed = {k: v.astype(det[k]['dtype']) for k, v in zip(ins, (ids, mask))}
    return runner(**feed)[outs[0]][0][:n]


for L in BUCKETS:  # one call per bucket outside the timer, so no bucket's first allocation is timed
    hidden(np.full(L, 101, np.int64))
idsio.bench(f'{arm} litert buckets={BUCKETS}', idsio.load(inp), hidden, outp, th)
