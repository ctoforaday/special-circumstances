# shrink.py: LiteRT gte-small in fewer bytes than the 8 fixed-length files (bench/embed/py/litert.py), for the
# litert-shrink measurement. Every conversion runs in CI (models.sh); the probe measures what each file does.
#   shrink.py census <dir>          content-hash census of the weight buffers of gte-small.<L>.dyn8.tflite: the bytes
#                                   one copy of the shared weights needs, the floor for variant A.
#   shrink.py sigs <hf> <out>       A: one file, one signature per bucket (L64..L512) over the same module, quantized
#                                   with dynamic_wi8_afp32 as the 8 files are, then merge(): sigs keeps tensor
#                                   names, sigs-nonames drops them.
#   shrink.py dyn <hf> <out>        B: one file with a dynamic sequence axis (torch.export Dim). b3: positions from
#                                   the cumulative sum of the mask, token types as ids*0, an additive mask built in
#                                   the wrapper (no arange, no full_like), converted by litert-torch's default path
#                                   (b3) and its V2 path (b3v2); b2v2: the 8-file wrapper through the V2 path.
#                                   Run 47549003013: b1 (cumsum of ones_like) failed lowering full_like with a
#                                   dynamic dim; b2 (8-file wrapper, enable_x64) failed in _convert_i64_to_i32's
#                                   rewrite_arange on a symbolic end.
# Each form is recorded with its exception and does not stop the others. Sizes go to stdout and <out>/sizes.txt.
import hashlib, os, sys, traceback
sys.path.insert(0, os.path.join(os.path.dirname(os.path.abspath(__file__)), '..', 'embed', 'py'))
import numpy as np

BUCKETS = list(range(64, 513, 64))


def log(out, msg):
    print(msg, flush=True)
    with open(os.path.join(out, 'sizes.txt'), 'a') as f:
        f.write(msg + '\n')


def buf_bytes(b):
    return b'' if b.data is None else np.asarray(b.data, dtype=np.uint8).tobytes()


def census(d):
    from ai_edge_litert.tools import flatbuffer_utils as fu
    seen, total_files, total_bufs = {}, 0, 0
    for L in BUCKETS:
        p = os.path.join(d, f'gte-small.{L}.dyn8.tflite')
        m = fu.read_model(p)
        total_files += os.path.getsize(p)
        fb = 0
        for b in m.buffers:
            x = buf_bytes(b)
            if x:
                fb += len(x); seen.setdefault(hashlib.sha256(x).digest(), len(x))
        total_bufs += fb
        print(f'census {os.path.basename(p)} file={os.path.getsize(p)} buffers={len(m.buffers)} buffer_bytes={fb}')
    print(f'census 8 files: file_bytes={total_files} buffer_bytes={total_bufs} unique_buffers={len(seen)} '
          f'unique_buffer_bytes={sum(seen.values())}')


def merge(src, dst, strip_names=False):
    """Store what the 8 signatures share once. Three steps, none of which changes what any tensor holds:
    1. buffers with identical bytes: every tensor points at the first;
    2. a buffer whose bytes are a prefix of a longer buffer's (a shorter signature's [1,L,384] position and token-type
       constants are the first L rows of the 512 signature's): its tensors point at the longer buffer. The runtime
       reads only the bytes a tensor's shape needs (Subgraph::SetTensorParametersReadOnly: required_bytes <= bytes);
    3. flatbuffer tables and strings with identical content (each signature's copy of a weight's per-channel scales
       and zero points, and tensor names) are written once and referenced from every tensor that has them.
    strip_names also drops tensor names; signatures address their inputs and outputs through SignatureDef."""
    import flatbuffers
    from ai_edge_litert.tools import flatbuffer_utils as fu
    m = fu.read_model(src)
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
            if strip_names:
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
    return exact, len(remap) - exact, len(memo)


def quantize(f32, q8):
    from ai_edge_quantizer import quantizer, recipe
    q = quantizer.Quantizer(f32); q.load_quantization_recipe(recipe.dynamic_wi8_afp32())
    q.quantize().export_model(q8, overwrite=True)


def args(L):
    import torch
    return (torch.zeros((1, L), dtype=torch.int64), torch.ones((1, L), dtype=torch.int64))


def sigs(hf, out):
    import litert_torch, idsio
    m = idsio.Wrap.make(hf)
    conv = litert_torch.signature(f'L{BUCKETS[0]}', m, args(BUCKETS[0]))
    for L in BUCKETS[1:]:
        conv = conv.signature(f'L{L}', m, args(L))
    f32 = os.path.join(out, 'gte-small.sigs.tflite'); conv.convert().export(f32)
    log(out, f'A f32 multi-signature bytes={os.path.getsize(f32)}')
    raw = os.path.join(out, 'gte-small.sigs.raw.dyn8.tflite'); quantize(f32, raw)
    log(out, f'A int8 multi-signature (quantizer output) bytes={os.path.getsize(raw)}')
    for name, strip in (('sigs', False), ('sigs-nonames', True)):
        try:
            fin = os.path.join(out, f'gte-small.{name}.dyn8.tflite')
            ex, pre, nq = merge(raw, fin, strip)
            log(out, f'A {name}: {ex} identical and {pre} prefix buffers merged, {nq} distinct quantization tables, '
                     f'tensor names {"dropped" if strip else "kept (shared strings)"}: bytes={os.path.getsize(fin)}')
        except Exception as e:
            log(out, f'A {name} FAILED: {type(e).__name__}: {str(e)[:2000]}')
            traceback.print_exc()
    os.remove(f32); os.remove(raw)


def dyn(hf, out):
    import torch, litert_torch, idsio
    m = idsio.Wrap.make(hf)
    seq = torch.export.Dim('seq', min=2, max=512)
    ds = ({1: seq}, {1: seq})

    class B3(torch.nn.Module):
        def __init__(s, w):
            super().__init__(); s.b = w.m

        def forward(s, input_ids, attention_mask):
            # Real tokens come first, so the mask's cumulative sum is their position; padded positions repeat the
            # last one and are masked out of attention and pooling.
            pos = torch.clamp(torch.cumsum(attention_mask, 1) - 1, min=0)
            h = s.b.embeddings(input_ids=input_ids, token_type_ids=input_ids * 0, position_ids=pos)
            ext = (1.0 - attention_mask[:, None, None, :].to(torch.float32)) * torch.finfo(torch.float32).min
            return s.b.encoder(h, attention_mask=ext).last_hidden_state

    b3 = B3(m).eval()
    with torch.no_grad():  # the rewritten wrapper must compute what the 8-file wrapper computes
        for L in (37, 128):
            a = (torch.randint(1000, 20000, (1, L)), torch.ones((1, L), dtype=torch.int64))
            d = (m(*a) - b3(*a)).abs().max().item()
            log(out, f'B b3 torch max |b3 - wrapper| at L={L}: {d:.3g}')
    forms = [('b3', b3, {}), ('b3v2', b3, {'use_v2': True}), ('b2v2', m, {'use_v2': True})]
    for name, mod, kw in forms:
        try:
            f32 = os.path.join(out, f'gte-small.{name}.tflite')
            litert_torch.convert(mod, args(128), dynamic_shapes=ds, **kw).export(f32)
            log(out, f'B {name} f32 dynamic bytes={os.path.getsize(f32)}')
            q8 = os.path.join(out, f'gte-small.{name}.dyn8.tflite'); quantize(f32, q8)
            log(out, f'B {name} int8 dynamic bytes={os.path.getsize(q8)}')
            os.remove(f32)
            from ai_edge_litert.interpreter import Interpreter
            it = Interpreter(model_path=q8, num_threads=1)
            for k, v in it.get_signature_list().items():
                det = it.get_signature_runner(k).get_input_details()
                log(out, f'B {name} signature {k}: ' + '; '.join(f"{n} {d['dtype'].__name__} shape_signature={list(d['shape_signature'])}" for n, d in sorted(det.items())))
        except Exception as e:
            log(out, f'B {name} FAILED: {type(e).__name__}: {str(e)[:2000]}')
            traceback.print_exc()


cmd = sys.argv[1]
if cmd == 'census':
    census(sys.argv[2])
else:
    hf, out = sys.argv[2], sys.argv[3]; os.makedirs(out, exist_ok=True)
    {'sigs': sigs, 'dyn': dyn}[cmd](hf, out)
