# ExecuTorch arm, XNNPACK delegate. torch.export with a dynamic sequence axis, lowered to XNNPACK.
# et_xnn_int8 uses the XNNPACK quantizer's symmetric per-channel config with is_dynamic=True (int8
# weights, activations quantized on the fly: a dynamic scheme, no calibration set).
# Usage: et.py export <hf_model_dir> <out_dir>
#        et.py run <out_dir> <et_xnn_f32|et_xnn_int8> <input.ids.jsonl> <output.bin> <threads>
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np
import torch
import idsio

F = {'et_xnn_f32': 'gte-small.xnn.pte', 'et_xnn_int8': 'gte-small.xnn.dyn8.pte'}

if sys.argv[1] == 'export':
    from transformers import AutoTokenizer
    from torch.export import export, Dim
    from executorch.exir import to_edge_transform_and_lower
    from executorch.backends.xnnpack.partition.xnnpack_partitioner import XnnpackPartitioner
    hf, out = sys.argv[2], sys.argv[3]; os.makedirs(out, exist_ok=True)
    tk = AutoTokenizer.from_pretrained(hf)
    e = tk([idsio.TRACE_TEXT], return_tensors='pt')
    args = (e['input_ids'].to(torch.int64), e['attention_mask'].to(torch.int64))
    S = Dim('s', min=2, max=512); dyn = ({1: S}, {1: S})
    m = idsio.Wrap.make(hf)

    def lower(ep, name):
        prog = to_edge_transform_and_lower(ep, partitioner=[XnnpackPartitioner()]).to_executorch()
        with open(os.path.join(out, name), 'wb') as f:
            f.write(prog.buffer)

    with torch.no_grad():
        lower(export(m, args, dynamic_shapes=dyn), F['et_xnn_f32'])
        try:
            from executorch.backends.xnnpack.quantizer.xnnpack_quantizer import XNNPACKQuantizer, get_symmetric_quantization_config
        except ImportError:
            from torch.ao.quantization.quantizer.xnnpack_quantizer import XNNPACKQuantizer, get_symmetric_quantization_config
        try:
            from torchao.quantization.pt2e.quantize_pt2e import prepare_pt2e, convert_pt2e
        except ImportError:
            from torch.ao.quantization.quantize_pt2e import prepare_pt2e, convert_pt2e
        q = XNNPACKQuantizer().set_global(get_symmetric_quantization_config(is_per_channel=True, is_dynamic=True))
        gm = export(m, args, dynamic_shapes=dyn).module()
        p = prepare_pt2e(gm, q); p(*args)
        lower(export(convert_pt2e(p), args, dynamic_shapes=dyn), F['et_xnn_int8'])
    print('exported', {f: os.path.getsize(os.path.join(out, f)) for f in os.listdir(out)})
    sys.exit(0)

from executorch.runtime import Runtime
md, arm, inp, outp, th = sys.argv[2], sys.argv[3], sys.argv[4], sys.argv[5], int(sys.argv[6])
tp = 'uncontrolled'
try:
    from executorch.extension.pybindings import portable_lib as pl
    if hasattr(pl, '_unsafe_reset_threadpool'):
        pl._unsafe_reset_threadpool(th); tp = 'reset'
    if hasattr(pl, '_get_threadpool_size'):
        tp += f':{pl._get_threadpool_size()}'
except Exception as ex:  # noqa: BLE001
    tp = f'error:{ex}'
meth = Runtime.get().load_program(os.path.join(md, F[arm])).load_method('forward')


def hidden(x):
    return meth.execute([torch.from_numpy(x[None]), torch.ones((1, len(x)), dtype=torch.int64)])[0].numpy()[0]


idsio.bench(f'{arm} executorch threadpool={tp}', idsio.load(inp), hidden, outp, th)
