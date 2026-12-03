# CTranslate2 encoder arm. The f32 model is converted once; ct2_int8 loads it with compute_type=int8
# (int8 weights quantized at load, activations quantized on the fly: a dynamic scheme).
# Usage: ct2.py export <hf_model_dir> <out_dir>
#        ct2.py run <out_dir> <ct2_f32|ct2_int8> <input.ids.jsonl> <output.bin> <threads>
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np
import ctranslate2

if sys.argv[1] == 'export':
    hf, out = sys.argv[2], sys.argv[3]
    ctranslate2.converters.TransformersConverter(hf).convert(out, force=True)
    print('exported', sorted(os.listdir(out)))
    sys.exit(0)

import idsio
md, arm, inp, outp, th = sys.argv[2], sys.argv[3], sys.argv[4], sys.argv[5], int(sys.argv[6])
ct = {'ct2_f32': 'float32', 'ct2_int8': 'int8'}[arm]
enc = ctranslate2.Encoder(md, device='cpu', compute_type=ct, intra_threads=th, inter_threads=1)


def hidden(x):
    return np.array(enc.forward_batch([x.tolist()]).last_hidden_state)[0]


idsio.bench(f'{arm} ct2={ctranslate2.__version__} compute_type={ct}', idsio.load(inp), hidden, outp, th)
