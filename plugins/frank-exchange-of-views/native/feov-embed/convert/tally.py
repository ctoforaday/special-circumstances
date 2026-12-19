#!/usr/bin/env python3
"""What a probe leg measures of the model. Standard library only; run with `-I -B` by the Python the runner ships.

    tally.py ids <hf_tokens_400.json> <ids>                   the 300 reference texts' token ids, one text per line,
                                                              as probe.cpp reads them
    tally.py fidelity <ref_gte.npy> <result.json> <vectors>   cosine of each vector against FP32 gte-small's

`fidelity` exits 0 only when the probe's record is whole, its signatures are named L64 to L512, its verifying load and its outside-data check passed, the
vectors file is exactly the reference's size, and the mean and the minimum are finite and at or above the bars. A
missing or short result is a refusal, never a zero.
"""
import array
import ast
import json
import math
import struct
import sys

TEXTS, DIM = 300, 384
KEYS = [f'L{n}' for n in range(64, 513, 64)]  # shrink.py's signatures, in the probe's order: by length
MEAN_BAR, MIN_BAR = 0.999, 0.995  # plans/feov-embed-litert.md, K4


class Refusal(Exception):
    pass


def read(path):
    try:
        with open(path, 'rb') as f:
            return f.read()
    except OSError as e:
        raise Refusal(f'{path}: {e.strerror}')


def quote(value):
    """A value of the record as one line of printable ASCII: its JSON, with no `#`. The record repeats strings the
    untrusted model holds, and the runner acts on a log line that starts with `::` or holds `##[` anywhere."""
    return json.dumps(value).replace('#', '\\u0023').replace('\x7f', '\\u007f')


def floats(data):
    a = array.array('f')
    a.frombytes(data)
    if sys.byteorder != 'little':
        a.byteswap()
    return a


def reference(path):
    """The rows of a little-endian float32 (TEXTS, DIM) .npy file."""
    b = read(path)
    if b[:8] != b'\x93NUMPY\x01\x00':
        raise Refusal(f'{path}: not a version 1 .npy file')
    end = 10 + struct.unpack('<H', b[8:10])[0]
    h = ast.literal_eval(b[10:end].decode('latin1'))
    if h != {'descr': '<f4', 'fortran_order': False, 'shape': (TEXTS, DIM)} or len(b) - end != TEXTS * DIM * 4:
        raise Refusal(f'{path}: not {TEXTS} x {DIM} little-endian float32: {h}, {len(b) - end} bytes')
    return floats(b[end:])


def check_record(path):
    """The probe's record, refused unless it states all the probe checks; its plans are printed."""
    try:
        r = json.loads(read(path))
    except ValueError as e:
        raise Refusal(f'{path}: not JSON: {e}')
    if not isinstance(r, dict):
        raise Refusal(f'{path}: not a record')
    for field, what in (('verifying_load', 'the verifying load'), ('no_outside_data', 'the outside-data check')):
        if field not in r:
            raise Refusal(f'{path}: no {field}: {what} was not recorded')
        if r[field] is not True:
            raise Refusal(f'{path}: {field} is {quote(r[field])}: {what} did not pass')
    sigs = r.get('signatures')
    if not isinstance(sigs, list) or len(sigs) != len(KEYS):
        raise Refusal(f'{path}: {len(sigs) if isinstance(sigs, list) else "no"} signatures, want {len(KEYS)}')
    for i, s in enumerate(sigs):
        plan = s.get('plan') if isinstance(s, dict) else None
        if not isinstance(plan, dict) or not isinstance(plan.get('outside'), list) or 'delegate_nodes' not in plan:
            raise Refusal(f'{path}: signature {i} has no plan')
        if s.get('key') != KEYS[i]:
            raise Refusal(f'{path}: signature {i} is named {quote(s.get("key"))}, want {KEYS[i]}')
        print(f'signature {KEYS[i]} length {quote(s.get("length"))}: {quote(plan["delegate_nodes"])} XNNPACK node(s) of '
              f'{quote(plan.get("nodes"))} nodes; outside it: {" ".join(map(quote, plan["outside"])) or "none"}')


def cosine(a, b):
    ab = sum(x * y for x, y in zip(a, b))
    n = math.sqrt(sum(x * x for x in a)) * math.sqrt(sum(y * y for y in b))
    return ab / n if n else math.nan


def fidelity(ref_path, result_path, vectors_path):
    ref = reference(ref_path)
    check_record(result_path)
    data = read(vectors_path)
    if len(data) != TEXTS * DIM * 4:
        raise Refusal(f'{vectors_path}: {len(data)} bytes, want {TEXTS} x {DIM} x 4 = {TEXTS * DIM * 4}')
    got = floats(data)
    for i, x in enumerate(got):
        if not math.isfinite(x):
            raise Refusal(f'{vectors_path}: text {i // DIM}, dimension {i % DIM} is {x}')
    c = [cosine(ref[i:i + DIM], got[i:i + DIM]) for i in range(0, TEXTS * DIM, DIM)]
    if not all(map(math.isfinite, c)):
        raise Refusal(f'{vectors_path}: the cosine of text {[math.isfinite(x) for x in c].index(False)} is not finite')
    mean, low = math.fsum(c) / TEXTS, min(c)
    print(f'fidelity against {ref_path}: mean {mean:.6f} (bar {MEAN_BAR}), min {low:.6f} (bar {MIN_BAR}), '
          f'text {c.index(low)}', flush=True)
    if not mean >= MEAN_BAR:
        raise Refusal(f'the mean cosine {mean:.6f} is under {MEAN_BAR}')
    if not low >= MIN_BAR:
        raise Refusal(f'the minimum cosine {low:.6f} is under {MIN_BAR}')


def ids(tokens_path, out_path):
    rows = json.loads(read(tokens_path))['speed']
    if len(rows) != TEXTS or not all(rows):
        raise Refusal(f'{tokens_path}: `speed` does not hold {TEXTS} texts')
    with open(out_path, 'w', encoding='ascii', newline='\n') as f:
        f.writelines(' '.join(map(str, r)) + '\n' for r in rows)


def main(argv):
    try:
        if tuple(sys.version_info[:2]) < (3, 10):
            raise Refusal(f'Python {sys.version_info[0]}.{sys.version_info[1]} is below 3.10')
        if len(argv) == 3 and argv[0] == 'ids':
            ids(*argv[1:])
        elif len(argv) == 4 and argv[0] == 'fidelity':
            fidelity(*argv[1:])
        else:
            print(__doc__, file=sys.stderr)
            return 2
    except Refusal as r:
        print(f'tally.py: REFUSED {r}', file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main(sys.argv[1:]))
