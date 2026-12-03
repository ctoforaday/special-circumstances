# LiteRT arm (XNNPACK, the interpreter's default CPU delegate). The model is converted with litert-torch
# with a dynamic sequence axis; litert_int8 is ai-edge-quantizer's dynamic_wi8_afp32 recipe (int8
# per-channel weights, activations quantized on the fly: a dynamic scheme).
# Usage: litert.py export <hf_model_dir> <out_dir>
#        litert.py run <out_dir> <litert_f32|litert_int8> <input.ids.jsonl> <output.bin> <threads>
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np
import idsio

F = {'litert_f32': 'gte-small.tflite', 'litert_int8': 'gte-small.dyn8.tflite'}

if sys.argv[1] == 'export':
    import torch, litert_torch
    from transformers import AutoTokenizer
    hf, out = sys.argv[2], sys.argv[3]; os.makedirs(out, exist_ok=True)
    tk = AutoTokenizer.from_pretrained(hf)
    e = tk([idsio.TRACE_TEXT], return_tensors='pt')
    args = (e['input_ids'].to(torch.int64), e['attention_mask'].to(torch.int64))
    S = torch.export.Dim('s', min=2, max=512)
    em = litert_torch.convert(idsio.Wrap.make(hf), args, dynamic_shapes=({1: S}, {1: S}))
    f32 = os.path.join(out, F['litert_f32']); em.export(f32)
    from ai_edge_quantizer import quantizer, recipe
    q = quantizer.Quantizer(f32); q.load_quantization_recipe(recipe.dynamic_wi8_afp32())
    q.quantize().export_model(os.path.join(out, F['litert_int8']), overwrite=True)
    print('exported', {f: os.path.getsize(os.path.join(out, f)) for f in os.listdir(out)})
    sys.exit(0)

from ai_edge_litert.interpreter import Interpreter
md, arm, inp, outp, th = sys.argv[2], sys.argv[3], sys.argv[4], sys.argv[5], int(sys.argv[6])
it = Interpreter(model_path=os.path.join(md, F[arm]), num_threads=th)
sigs = it.get_signature_list(); name = next(iter(sigs)); runner = it.get_signature_runner(name)
det = runner.get_input_details(); ins = sorted(det); outs = list(runner.get_output_details())
print('signature', name, sigs[name], flush=True)


def hidden(x):
    feed = {k: v.astype(det[k]['dtype']) for k, v in zip(ins, (x[None], np.ones((1, len(x)), np.int64)))}
    return runner(**feed)[outs[0]][0]


idsio.bench(f'{arm} litert', idsio.load(inp), hidden, outp, th)
