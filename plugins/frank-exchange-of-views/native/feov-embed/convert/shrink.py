# shrink.py: gte-small as one LiteRT file that stores what its 8 signatures share once.
#   shrink.py sigs <hf> <out>       one file, one signature per length (L64..L512) over the same module, quantized with
#                                   dynamic_wi8_afp32: <out>/gte-small.sigs.tflite.
#   shrink.py merge <src> <dst>     that file with each shared buffer, table and string written once and no tensor names.
# Runs inside the conversion's container only (models.sh).
import hashlib
import os
import sys

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))  # -I leaves the script's directory off the path
import numpy as np

BUCKETS = list(range(64, 513, 64))
INPUTS, OUTPUTS = ['attention_mask', 'input_ids'], ['last_hidden_state']


def check_names(m, what):
    """Refuse a model whose signatures do not address their tensors by the names feov-embed looks up."""
    text = lambda s: s.decode() if isinstance(s, bytes) else s
    got = [(text(d.signatureKey), sorted(text(t.name) for t in d.inputs), sorted(text(t.name) for t in d.outputs))
           for d in (m.signatureDefs or [])]
    want = [(f'L{L}', INPUTS, OUTPUTS) for L in BUCKETS]
    if sorted(got) != sorted(want):
        raise SystemExit(f'shrink.py: {what}: signatures {got}, want {want}')


def buf_bytes(b):
    return b'' if b.data is None else np.asarray(b.data, dtype=np.uint8).tobytes()


def merge(src, dst):
    """Store what the 8 signatures share once. Three steps, none of which changes what any tensor holds:
    1. buffers with identical bytes: every tensor points at the first;
    2. a buffer whose bytes are a prefix of a longer buffer's (a shorter signature's [1,L,384] position and token-type
       constants are the first L rows of the 512 signature's): its tensors point at the longer buffer. The runtime
       reads only the bytes a tensor's shape needs (Subgraph::SetTensorParametersReadOnly: required_bytes <= bytes);
    3. flatbuffer tables and strings with identical content (each signature's copy of a weight's per-channel scales
       and zero points) are written once and referenced from every tensor that has them.
    Tensor names are dropped; signatures address their inputs and outputs through SignatureDef."""
    import flatbuffers
    from ai_edge_litert.tools import flatbuffer_utils as fu
    m = fu.read_model(src)
    check_names(m, src)
    keep = {md.buffer for md in (m.metadata or [])}
    for sg in m.subgraphs:
        for t in sg.tensors:
            if t.isVariable:
                keep.add(t.buffer)
    data = {i: buf_bytes(b) for i, b in enumerate(m.buffers) if i not in keep}
    first, remap = {}, {}
    for i, x in data.items():
        if not x:
            continue
        h = hashlib.sha256(x).digest()
        if h in first:
            remap[i] = first[h]
        else:
            first[h] = i
    exact = len(remap)
    live = sorted((i for i in first.values() if len(data[i]) >= 4096), key=lambda i: -len(data[i]))
    for k, i in enumerate(live):
        for j in live[:k]:
            if len(data[j]) > len(data[i]) and data[j].startswith(data[i]):
                remap[i] = j
                break
    for i, j in list(remap.items()):
        while j in remap:
            j = remap[j]
        remap[i] = j
    for sg in m.subgraphs:
        for t in sg.tensors:
            if t.buffer in remap:
                t.buffer = remap[t.buffer]
            t.name = None
    for i in remap:
        m.buffers[i].data = None
    sf = sys.modules[type(m).__module__]
    memo, pack_q, create_s = {}, sf.QuantizationParametersT.Pack, flatbuffers.Builder.CreateString

    def arr(x):
        return None if x is None else np.asarray(x).tobytes()

    def shared_q(self, builder):
        if self.details is not None:
            return pack_q(self, builder)
        key = (id(builder), arr(self.min), arr(self.max), arr(self.scale), arr(self.zeroPoint), self.quantizedDimension)
        if key not in memo:
            memo[key] = pack_q(self, builder)
        return memo[key]

    sf.QuantizationParametersT.Pack = shared_q
    strs = {}

    def shared_s(self, s, *a, **kw):  # Builder.CreateSharedString calls CreateString, so memoize here instead
        key = (id(self), s if isinstance(s, (str, bytes)) else bytes(s))
        if key not in strs:
            strs[key] = create_s(self, s, *a, **kw)
        return strs[key]

    flatbuffers.Builder.CreateString = shared_s
    try:
        fu.write_model(m, dst)
    finally:
        sf.QuantizationParametersT.Pack, flatbuffers.Builder.CreateString = pack_q, create_s
    check_names(fu.read_model(dst), dst)
    print(f'merge: {exact} identical and {len(remap) - exact} prefix buffers merged, {len(memo)} distinct '
          f'quantization tables: {os.path.getsize(src)} B to {os.path.getsize(dst)} B', flush=True)


def sigs(hf, out):
    import idsio
    import litert_torch
    import torch
    from ai_edge_quantizer import quantizer, recipe
    m = idsio.Wrap.make(hf)
    sample = lambda L: {'input_ids': torch.zeros((1, L), dtype=torch.int64),
                        'attention_mask': torch.ones((1, L), dtype=torch.int64)}
    conv = litert_torch.signature(f'L{BUCKETS[0]}', m, sample_kwargs=sample(BUCKETS[0]))
    for L in BUCKETS[1:]:
        conv = conv.signature(f'L{L}', m, sample_kwargs=sample(L))
    os.makedirs(out, exist_ok=True)
    f32, q8 = os.path.join(out, 'gte-small.f32.tflite'), os.path.join(out, 'gte-small.sigs.tflite')
    conv.convert().export(f32)
    print(f'sigs: float32, {len(BUCKETS)} signatures: {os.path.getsize(f32)} B', flush=True)
    q = quantizer.Quantizer(f32)
    q.load_quantization_recipe(recipe.dynamic_wi8_afp32())
    q.quantize().export_model(q8, overwrite=True)
    print(f'sigs: int8 dynamic range: {os.path.getsize(q8)} B', flush=True)


VERBS = {'sigs': sigs, 'merge': merge}
if len(sys.argv) != 4 or sys.argv[1] not in VERBS:
    raise SystemExit('usage: shrink.py sigs <hf> <out> | shrink.py merge <src> <dst>')
VERBS[sys.argv[1]](sys.argv[2], sys.argv[3])
