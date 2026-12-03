# ONNX Runtime on token ids: the same graphs as ort.py, timed like the other id arms.
# Usage: ortids.py <models_dir> <ort_f32_ids|ort_int8_ids> <input.ids.jsonl> <output.bin> <threads>
import os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import numpy as np
import idsio
import onnxruntime as ort

md, arm, inp, outp, th = sys.argv[1], sys.argv[2], sys.argv[3], sys.argv[4], int(sys.argv[5])
path = os.path.join(md, {'ort_f32_ids': 'gte-small.onnx', 'ort_int8_ids': 'gte-small.int8.onnx'}[arm])
so = ort.SessionOptions(); so.intra_op_num_threads = th; so.inter_op_num_threads = 1
so.execution_mode = ort.ExecutionMode.ORT_SEQUENTIAL; so.graph_optimization_level = ort.GraphOptimizationLevel.ORT_ENABLE_ALL
s = ort.InferenceSession(path, so, providers=['CPUExecutionProvider'])


def hidden(x):
    return s.run(None, {'input_ids': x[None], 'attention_mask': np.ones((1, len(x)), np.int64)})[0][0]


idsio.bench(f'{arm} ort={ort.__version__}', idsio.load(inp), hidden, outp, th)
