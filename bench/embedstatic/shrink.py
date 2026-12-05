# shrink.py: LiteRT gte-small in fewer bytes than the 8 fixed-length files (bench/embed/py/litert.py), for the
# litert-shrink measurement. Every conversion runs in CI (models.sh); the probe measures what each file does.
#   shrink.py census <dir>          content-hash census of the weight buffers of gte-small.<L>.dyn8.tflite: the bytes
#                                   one copy of the shared weights needs, the floor for variant A.
#   shrink.py sigs <hf> <out>       A: one file, one signature per bucket (L64..L512) over the same module, quantized
#                                   with dynamic_wi8_afp32 as the 8 files are, then identical buffers merged.
#   shrink.py dyn <hf> <out>        B: one file with a dynamic sequence axis (torch.export Dim), two forms:
#                                   b1 positions and token types derived from the input and an additive mask built
#                                   in the wrapper (no arange), b2 the 8-file wrapper with enable_x64.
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


def dedup(src, dst):
    """Point every tensor at the first buffer with identical bytes and empty the rest. Each tensor keeps its own
    type, shape and quantization, so sharing identical constant bytes does not change what any tensor holds."""
    from ai_edge_litert.tools import flatbuffer_utils as fu
    m = fu.read_model(src)
    keep = {md.buffer for md in (m.metadata or [])}
    for sg in m.subgraphs:
        for t in sg.tensors:
            if t.isVariable:
                keep.add(t.buffer)
    first, remap = {}, {}
    for i, b in enumerate(m.buffers):
        x = buf_bytes(b)
        if not x or i in keep:
            continue
        h = hashlib.sha256(x).digest()
        if h in first:
            remap[i] = first[h]
        else:
            first[h] = i
    for sg in m.subgraphs:
        for t in sg.tensors:
            if t.buffer in remap:
                t.buffer = remap[t.buffer]
    for i in remap:
        m.buffers[i].data = None
    fu.write_model(m, dst)
    return len(remap)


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
    fin = os.path.join(out, 'gte-small.sigs.dyn8.tflite'); n = dedup(raw, fin)
    log(out, f'A int8 multi-signature after merging identical buffers ({n} merged) bytes={os.path.getsize(fin)}')
    os.remove(f32); os.remove(raw)


def dyn(hf, out):
    import torch, litert_torch, idsio
    m = idsio.Wrap.make(hf)
    seq = torch.export.Dim('seq', min=2, max=512)
    ds = ({1: seq}, {1: seq})

    class B1(torch.nn.Module):
        def __init__(s, w):
            super().__init__(); s.b = w.m

        def forward(s, input_ids, attention_mask):
            pos = torch.cumsum(torch.ones_like(input_ids), 1) - 1
            h = s.b.embeddings(input_ids=input_ids, token_type_ids=torch.zeros_like(input_ids), position_ids=pos)
            ext = (1.0 - attention_mask[:, None, None, :].to(torch.float32)) * torch.finfo(torch.float32).min
            return s.b.encoder(h, attention_mask=ext).last_hidden_state

    b1 = B1(m).eval()
    with torch.no_grad():  # the rewritten wrapper must compute what the 8-file wrapper computes
        for L in (37, 128):
            a = (torch.randint(1000, 20000, (1, L)), torch.ones((1, L), dtype=torch.int64))
            d = (m(*a) - b1(*a)).abs().max().item()
            log(out, f'B b1 torch max |b1 - wrapper| at L={L}: {d:.3g}')
    forms = [('b1', b1, {}), ('b2', m, {'enable_x64': True})]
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
