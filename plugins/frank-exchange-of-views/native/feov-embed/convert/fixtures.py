# fixtures.py <out>: the models feov-embed refuses, one per property it checks, each breaking that property alone.
# Runs inside the conversion's container only (models.sh), on the conversion's own LiteRT.
#
# The valid toy has two signatures, L64 and L512, over one shared weight:
#   input_ids, attention_mask int32 [1, L]  ->  ids * sum(mask)  ->  [1, L, 1]  ->  FULLY_CONNECTED  ->  [1, L, 384]
# Every fixture is that toy with one thing changed, described by broken() before it is written. The four whose property
# only the runtime can show (the interpreter's build, allocation) are loaded by it here. Each fixture is attempted, so
# one run names every defect; any defect exits 1.
import os
import sys
import tempfile
import traceback

import numpy as np
from ai_edge_litert.tools import flatbuffer_utils as fu

S = fu.schema_fb
T, OP = S.TensorType, S.BuiltinOperator
IDS, MASK, OUT, DIM = 'input_ids', 'attention_mask', 'last_hidden_state', 384


class Toy:
    """One model under construction: op codes and buffers are shared by its subgraphs."""

    def __init__(self):
        self.m = S.ModelT()
        self.m.version = 3
        self.m.operatorCodes, self.m.subgraphs, self.m.signatureDefs = [], [], []
        self.m.buffers = [S.BufferT()]  # buffer 0 is the empty one every computed tensor names
        self.constants = {}

    def constant(self, array):
        key = array.tobytes()
        if key not in self.constants:
            b = S.BufferT()
            b.data = np.frombuffer(key, dtype=np.uint8)
            self.m.buffers.append(b)
            self.constants[key] = len(self.m.buffers) - 1
        return self.constants[key]

    def code(self, builtin, custom=None):
        for i, c in enumerate(self.m.operatorCodes):
            if c.builtinCode == builtin and c.customCode == custom:
                return i
        c = S.OperatorCodeT()
        c.builtinCode, c.deprecatedBuiltinCode, c.customCode, c.version = builtin, min(builtin, 127), custom, 1
        self.m.operatorCodes.append(c)
        return len(self.m.operatorCodes) - 1


class Graph:
    """One subgraph and the signature over it."""

    def __init__(self, toy, key):
        self.toy, self.g, self.d = toy, S.SubGraphT(), S.SignatureDefT()
        self.g.tensors, self.g.operators, self.g.inputs, self.g.outputs = [], [], [], []
        self.d.signatureKey, self.d.subgraphIndex = key, len(toy.m.subgraphs)
        self.d.inputs, self.d.outputs = [], []
        toy.m.subgraphs.append(self.g)
        toy.m.signatureDefs.append(self.d)

    def tensor(self, kind, shape, constant=None):
        t = S.TensorT()
        t.type, t.shape, t.hasRank = kind, list(shape), True
        t.buffer = 0 if constant is None else self.toy.constant(constant)
        self.g.tensors.append(t)
        return len(self.g.tensors) - 1

    def ints(self, *values):
        return self.tensor(T.INT32, [len(values)], np.array(values, dtype='<i4'))

    def op(self, builtin, inputs, kind, shape, options=None, custom=None):
        o = S.OperatorT()
        o.opcodeIndex, o.inputs, o.outputs = self.toy.code(builtin, custom), list(inputs), [self.tensor(kind, shape)]
        if options is not None:
            o.builtinOptionsType = getattr(S.BuiltinOptions, type(options).__name__[:-1])
            o.builtinOptions = options
        self.g.operators.append(o)
        return o.outputs[0]

    def named(self, name, tensor, output=False):
        m = S.TensorMapT()
        m.name, m.tensorIndex = name, tensor
        (self.d.outputs if output else self.d.inputs).append(m)
        (self.g.outputs if output else self.g.inputs).append(tensor)
        return tensor


def build(lengths=(64, 512), keys=None, width=DIM, declared=None, ids_shape=lambda L: [1, L], ids_type=T.INT32,
          mask_shape=lambda L: [1, L], names=(IDS, MASK, OUT), third=False, extra_output=False, half=False,
          custom=False, late_shape=False):
    toy = Toy()
    for i, L in enumerate(lengths):
        g = Graph(toy, keys[i] if keys else f'L{L}')
        ids = g.named(names[0], g.tensor(ids_type, ids_shape(L)))
        mask = g.named(names[1], g.tensor(T.INT32, mask_shape(L)))
        if third:
            g.named('token_type_ids', g.tensor(T.INT32, [1, L]))
        keep = S.ReducerOptionsT()
        keep.keepDims = True
        x = ids if ids_type == T.FLOAT32 else g.op(OP.CAST, [ids], T.FLOAT32, ids_shape(L), S.CastOptionsT())
        total = g.op(OP.SUM, [mask, g.ints(1)], T.INT32, [1, 1], keep)
        x = g.op(OP.MUL, [x, g.op(OP.CAST, [total], T.FLOAT32, [1, 1], S.CastOptionsT())], T.FLOAT32, ids_shape(L),
                 S.MulOptionsT())
        depth = int(np.prod(ids_shape(L))) // L
        x = column = g.op(OP.RESHAPE, [x, g.ints(1, L, depth)], T.FLOAT32, [1, L, depth])
        dense = S.FullyConnectedOptionsT()
        dense.keepNumDims = True
        weight = np.linspace(-1, 1, width * depth, dtype='<f4')
        x = g.op(OP.FULLY_CONNECTED, [x, g.tensor(T.FLOAT32, [width, depth], weight), -1], T.FLOAT32,
                 [1, L, declared or width], dense)
        if custom:
            x = g.op(OP.CUSTOM, [x], T.FLOAT32, [1, L, width], custom='feov_unregistered')
        if late_shape:
            # [sum(mask)] * [0, 0, 0] + [1, L, 384]: a shape nothing knows before an invoke. The output comes from an op
            # after the RESHAPE, so nothing can fold the RESHAPE's own output into a tensor of known size.
            flat = g.op(OP.RESHAPE, [total, g.ints(1)], T.INT32, [1])
            zeros = g.op(OP.MUL, [flat, g.ints(0, 0, 0)], T.INT32, [3], S.MulOptionsT())
            shape = g.op(OP.ADD, [zeros, g.ints(1, L, width)], T.INT32, [3], S.AddOptionsT())
            x = g.op(OP.TANH, [g.op(OP.RESHAPE, [x, shape], T.FLOAT32, [1, L, width])], T.FLOAT32, [1, L, width])
        if half:
            x = g.op(OP.CAST, [x], T.FLOAT16, [1, L, width], S.CastOptionsT())
        g.named(names[2], x, output=True)
        if extra_output:
            g.named('column', column, output=True)
    return toy.m


def changed(change):
    m = build()
    change(m)
    return m


def broken(m):
    """The properties a model breaks, of those its file states: every one the helper reads before allocation."""
    bad, lengths = set(), []
    if not m.subgraphs:
        return {'no subgraph'}
    if any(b.offset for b in m.buffers):
        bad.add('buffer outside')
    if any(o.largeCustomOptionsOffset for g in m.subgraphs for o in g.operators):
        bad.add('custom options outside')
    if any(t.externalBuffer for g in m.subgraphs for t in g.tensors):
        bad.add('tensor outside')
    if m.version != 3:
        bad.add('version')
    text = lambda s: s.decode() if isinstance(s, bytes) else s
    for d in m.signatureDefs:
        if d.subgraphIndex >= len(m.subgraphs):
            bad.add('subgraph index')
            continue
        tensors = m.subgraphs[d.subgraphIndex].tensors
        ins, outs = ({text(t.name): t.tensorIndex for t in io} for io in (d.inputs, d.outputs))
        bad |= {what for io, what in ((ins, 'input index'), (outs, 'output index'))
                if any(i >= len(tensors) for i in io.values())}
        at = lambda i: tensors[i] if i is not None and i < len(tensors) else None
        if len(ins) != 2:
            bad.add('input count')
        if not {IDS, MASK} <= set(ins):
            bad.add('input name')
        if len(outs) != 1:
            bad.add('output count')
        if OUT not in outs:
            bad.add('output name')
        # The length is the output's where it can be read, so one wrong input shape is one broken property.
        out = at(outs.get(OUT, next(iter(outs.values()))))
        L = out.shape[1] if out else at(ins[IDS]).shape[-1]
        lengths.append(L)
        if out and (out.type != T.FLOAT32):
            bad.add('output type')
        if out and list(out.shape) != [1, L, DIM]:
            bad.add('output shape')
        for name in (IDS, MASK):
            t = at(ins.get(name))
            if t and t.type != T.INT32:
                bad.add('input type')
            if t and len(t.shape) != 2:
                bad.add('input rank')
            elif t and t.shape[0] != 1:
                bad.add('batch')
            elif t and t.shape[1] != L:
                bad.add('input length')
    if len(set(lengths)) != len(lengths):
        bad.add('duplicate length')
    if lengths and max(lengths) != 512:
        bad.add('largest length')
    return bad


def set_field(items, field, value):
    setattr(items, field, value)


# name: (the model, what broken() says of it, what the runtime says of it: None where the helper refuses before it)
FIXTURES = {
    'dup-length': (lambda: build((512, 512), ('L512', 'L512b')), 'duplicate length', None),
    'max-not-512': (lambda: build((64, 256)), 'largest length', None),
    'wrong-input-name': (lambda: build(names=('ids', MASK, OUT)), 'input name', None),
    'wrong-output-shape': (lambda: build(width=128), 'output shape', None),
    'wrong-input-type': (lambda: build(ids_type=T.FLOAT32), 'input type', None),
    'three-inputs': (lambda: build(third=True), 'input count', None),
    'rank3-input': (lambda: build(ids_shape=lambda L: [1, 1, L]), 'input rank', None),
    'wrong-output-name': (lambda: build(names=(IDS, MASK, 'hidden')), 'output name', None),
    'wrong-output-type': (lambda: build(half=True), 'output type', None),
    'two-outputs': (lambda: build(extra_output=True), 'output count', None),
    'batch-2': (lambda: build(ids_shape=lambda L: [2, L]), 'batch', None),
    'mask-length': (lambda: build(mask_shape=lambda L: [1, L // 2]), 'input length', None),
    # L64's, so that the largest length still reads 512
    'bad-signature-subgraph': (lambda: changed(lambda m: set_field(m.signatureDefs[0], 'subgraphIndex', 7)),
                               'subgraph index', None),
    'bad-signature-input': (lambda: changed(lambda m: set_field(m.signatureDefs[1].inputs[0], 'tensorIndex', 999)),
                            'input index', None),
    'bad-signature-output': (lambda: changed(lambda m: set_field(m.signatureDefs[1].outputs[0], 'tensorIndex', 999)),
                             'output index', None),
    'buffer-outside': (lambda: changed(lambda m: set_field(m.buffers[-1], 'offset', 16)), 'buffer outside', None),
    'custom-options-outside': (
        lambda: changed(lambda m: set_field(m.subgraphs[0].operators[0], 'largeCustomOptionsOffset', 16)),
        'custom options outside', None),
    'external-buffer': (lambda: changed(lambda m: set_field(m.subgraphs[0].tensors[-1], 'externalBuffer', 1)),
                        'tensor outside', None),
    'no-subgraph': (lambda: changed(lambda m: (set_field(m, 'subgraphs', []), set_field(m, 'signatureDefs', []))),
                    'no subgraph', None),
    'wrong-version': (lambda: changed(lambda m: set_field(m, 'version', 4)), 'version', 'build fails'),
    'unknown-custom-op': (lambda: build(custom=True), None, 'allocation fails'),
    'short-output': (lambda: build(width=128, declared=DIM), None, 'output [1, 64, 128]'),
    'unallocated-output': (lambda: build(late_shape=True), None, 'output without data'),
}


def runtime(path):
    """What the runtime makes of a model's primary subgraph, up to allocation."""
    from ai_edge_litert.interpreter import Interpreter
    try:
        ip = Interpreter(model_path=path, num_threads=1)
    except (RuntimeError, ValueError) as e:
        return 'build fails', e
    try:
        ip.allocate_tensors()
    except RuntimeError as e:
        return 'allocation fails', e
    out = ip.get_output_details()[0]
    try:
        ip.get_tensor(out['index'])
    except ValueError as e:
        return 'output without data', e
    return f'output {[int(x) for x in out["shape"]]}', None


def check(name, model, want_broken, want_runtime, out):
    path = os.path.join(out, name + '.tflite')
    with open(path, 'wb') as f:
        f.write(fu.convert_object_to_bytearray(model))
    with open(path, 'rb') as f:
        read = S.ModelT.InitFromObj(S.Model.GetRootAs(bytearray(f.read()), 0))
    got = broken(read)
    if got != ({want_broken} if want_broken else set()):
        raise AssertionError(f'breaks {sorted(got)}, want {want_broken or "nothing the file states"}')
    said = ''
    if want_runtime:
        got, why = runtime(path)
        if got != want_runtime:
            raise AssertionError(f'the runtime says {got!r} ({why}), want {want_runtime!r}')
        said = f'; the runtime: {got} ({why})'
    print(f'fixture {name}: {os.path.getsize(path)} B, breaks {want_broken or "nothing the file states"}{said}', flush=True)


def main(out):
    failed = []
    os.makedirs(out, exist_ok=True)
    with tempfile.TemporaryDirectory() as tmp:  # the toy itself loads, allocates and is not one of the fixtures
        cases = [('valid-toy', build, None, f'output [1, 64, {DIM}]', tmp)]
        cases += [(name, *spec, out) for name, spec in FIXTURES.items()]
        for name, make, want_broken, want_runtime, where in cases:
            try:
                check(name, make(), want_broken, want_runtime, where)
            except Exception as e:
                traceback.print_exc()
                failed.append(f'{name}: {type(e).__name__}: {e}')
    for f in failed:
        print(f'fixtures.py: FAILED {f}', file=sys.stderr)
    return 1 if failed else 0


if len(sys.argv) != 2:
    raise SystemExit('usage: fixtures.py <out>')
sys.exit(main(sys.argv[1]))
