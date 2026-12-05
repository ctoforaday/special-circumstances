# tally.py <ref_gte.npy> <artifacts dir> <models dir> <out dir>
# One row per (model, target), where a model is a CT2 model or a LiteRT configuration of run.sh: staticproof, binary
# size, model bytes (the files the probe loaded, by their size on disk), fidelity (cosine vs ref_gte.npy on
# speed.jsonl), one-thread speed (len200, each round and the median of 3), peak RSS, and for LiteRT the execution plan
# of every (unit, length) that ran in any of its processes: XNNPACK must be in every one, and a plan whose split
# differs from the 8-file baseline's is flagged. A cell with no build, no run, or a failed run says so, with the
# probe's error; nothing is skipped silently. Standard library only, so it runs anywhere without an install.
import array, ast, glob, json, math, os, re, statistics, struct, sys

ref, A, M, O = sys.argv[1:5]
os.makedirs(O, exist_ok=True)


def load_npy(p):
    b = open(p, 'rb').read()
    if b[:6] != b'\x93NUMPY':
        raise ValueError(f'{p}: not a .npy file')
    hl, off = (struct.unpack('<H', b[8:10])[0], 10) if b[6] == 1 else (struct.unpack('<I', b[8:12])[0], 12)
    h = ast.literal_eval(b[off:off + hl].decode('latin1'))
    if h['fortran_order'] or h['descr'] not in ('<f4', '<f8') or len(h['shape']) != 2:
        raise ValueError(f'{p}: unsupported header {h}')
    a = array.array('f' if h['descr'] == '<f4' else 'd'); a.frombytes(b[off + hl:])
    n, d = h['shape']
    return [unit(a[i * d:(i + 1) * d]) for i in range(n)], d


def unit(v):
    v = [float(x) for x in v]
    s = math.sqrt(sum(x * x for x in v))
    return [x / max(s, 1e-12) for x in v]


R, DIM = load_npy(ref)
TGT = ['linux-amd64', 'linux-arm64', 'darwin-arm64', 'windows-amd64', 'windows-arm64']


def read(p):
    try:
        return open(p, encoding='utf-8', errors='replace').read()
    except OSError:
        return None


def fid(path):
    try:
        g = array.array('f'); g.frombytes(open(path, 'rb').read())
    except FileNotFoundError:
        return {'error': 'no output'}
    except (OSError, ValueError) as e:
        return {'error': str(e)}
    if sys.byteorder != 'little':
        g.byteswap()
    if len(g) != len(R) * DIM:
        return {'error': f'size {len(g)} != {len(R) * DIM}'}
    c = sorted(sum(a * b for a, b in zip(R[i], unit(g[i * DIM:(i + 1) * DIM]))) for i in range(len(R)))
    k = 0.05 * (len(c) - 1); lo = math.floor(k)
    p05 = c[lo] + (c[min(lo + 1, len(c) - 1)] - c[lo]) * (k - lo)  # numpy's default (linear) percentile
    return {'mean': sum(c) / len(c), 'p05': p05, 'min': c[0]}


PLAN = re.compile(r'litert plan unit=(\S+) len=(\d+) execution_plan=(\d+) of nodes=(\d+):([^\n]*)')


def plan_split(rest):
    ops = dict((n, int(c)) for n, c in re.findall(r' (\S+) x(\d+)', rest))
    return ops.get('TfLiteXNNPackDelegate', 0), sum(c for n, c in ops.items() if n.startswith('builtin:'))


rows = []
for t in TGT:
    rd = os.path.join(A, f'run-{t}')
    tsv = read(os.path.join(rd, 'runs.tsv')) or ''
    recs = [l.split('\t') for l in tsv.splitlines()[1:]]
    seen = []
    for f in recs:
        if len(f) >= 5 and (f[0], f[1]) not in seen:
            seen.append((f[0], f[1]))
    host = (read(os.path.join(rd, 'host.txt')) or '').strip()
    m = re.search(r'Model name:\s*(.+)', host) or re.search(r'Name\s*:\s*(.+)', host) or re.search(r'Apple [^\n]+', host)
    cpu = (m.group(1) if m and m.groups() else (m.group(0) if m else '')).strip()
    for e, model in seen:
        bd = os.path.join(A, f'build-{e}-{t}')
        sp = read(os.path.join(bd, 'staticproof.txt')) or ''
        r = {'engine': e, 'model': model, 'target': t, 'cpu': cpu,
             'static': 'PASS' if 'exit=0' in sp else ('NO-RESULT' if not sp else 'FAIL'),
             'binary_bytes': int(read(os.path.join(bd, 'size.txt')) or 0) or None}
        mine = [f for f in recs if f[0] == e and f[1] == model]
        r['exits'] = sorted({f'{f[2]}:{f[4]}' for f in mine})
        logs = {p: read(p) or '' for p in sorted(glob.glob(os.path.join(rd, f'{e}-{model}-*-r*.log')))}
        allog = ''.join(logs.values())
        r['errors'] = sorted({x for x in re.findall(r'(?m)^(?:probe: |ERROR: )[^\n]*', allog)})[:6]
        r['no_model'] = next((f[5] for f in mine if f[4] == 'NO-MODEL'), None)
        files = dict(re.findall(r'litert model file=(\S+) bytes=(\d+)', allog))
        r['model_files'] = {k: int(v) for k, v in files.items()}
        r['model_bytes'] = sum(r['model_files'].values()) if files else None
        r['fidelity'] = fid(os.path.join(rd, f'fid-{model}-r1.f32')) if any(f[2] == 'fid' and f[4] == '0' for f in mine) else {'error': 'fid run failed or missing'}
        rounds = []
        for f in mine:
            if f[2] == 'speed':
                mm = re.search(r'per_s=([0-9.]+)', f[5] if len(f) > 5 else '')
                rounds.append(float(mm.group(1)) if mm and f[4] == '0' else f'exit={f[4]}')
        r['speed_rounds'] = rounds
        nums = [x for x in rounds if isinstance(x, float)]
        r['speed_median'] = statistics.median(nums) if len(nums) == 3 else None
        rss = [int(x) for x in re.findall(r'maxrss_kb=(-?\d+)', allog)]
        r['maxrss_mb'] = round(max(rss) / 1024, 1) if rss and max(rss) > 0 else None
        if e == 'litert':
            plans = {}
            for u, L, ep, nn, rest in PLAN.findall(allog):
                plans[(u, int(L))] = (int(ep), int(nn), plan_split(rest), rest.strip())
            r['plan_lengths'] = len(plans)
            splits = {}
            for (u, L), (ep, nn, sp_, rest) in plans.items():
                splits.setdefault(f'{sp_[0]} XNNPACK + {sp_[1]} builtin of {nn} nodes', []).append(L)
            r['plan_splits'] = {k: (len(v), min(v), max(v)) for k, v in splits.items()}
            r['xnnpack_every_length'] = bool(plans) and all(s[0] >= 1 for _, _, s, _ in plans.values())
            r['plan_examples'] = sorted({rest for _, _, _, rest in plans.values()})[:4]
            rz = re.findall(r'litert resizes=(\d+)', allog)
            r['resizes_per_process'] = sorted({int(x) for x in rz})
            r['units'] = sorted(set(re.findall(r'litert unit (key=\S+ subgraph=\d+ len=\d+ shape_signature=\[[^]]*\])', allog)))
        rows.append(r)

# The 8-file baseline's split is the reference; any other split for a LiteRT row is flagged.
for r in rows:
    if r['engine'] != 'litert':
        continue
    base = next((b for b in rows if b['target'] == r['target'] and b['model'] == 'base8'), None)
    if base and base.get('plan_splits') and r.get('plan_splits'):
        bs = {k.split(' of ')[0] for k in base['plan_splits']}
        r['plan_matches_base8'] = all(k.split(' of ')[0] in bs for k in r['plan_splits'])

json.dump(rows, open(os.path.join(O, 'summary.json'), 'w'), indent=1)


def f3(d):
    if 'error' in d:
        return 'ERR ' + d['error']
    return f"{d['mean']:.5f} / {d['min']:.4f}"


L = ['| model | target | model B | fidelity mean / min | 1-thread chunks/s (median; rounds) | XNNPACK every length (lengths; split) | matches base8 split | peak RSS MB | cpu | error |',
     '|---|---|---|---|---|---|---|---|---|---|']
for r in rows:
    sp = f"{r['speed_median']:.2f} ({', '.join(str(x) for x in r['speed_rounds'])})" if r['speed_median'] else ('NO-RESULT ' + str(r['speed_rounds']))
    xn = (f"{r['xnnpack_every_length']} ({r['plan_lengths']}; " + '; '.join(f'{k}: {n} lengths {a}..{b}' for k, (n, a, b) in r['plan_splits'].items()) + ')') if r['engine'] == 'litert' else '-'
    err = r['no_model'] and f"no model {r['no_model']}" or '<br>'.join(r['errors'])
    L.append(f"| {r['engine']} {r['model']} | {r['target']} | {r['model_bytes'] or '-'} | {f3(r['fidelity'])} | {sp} | {xn} | {r.get('plan_matches_base8', '-')} | {r['maxrss_mb'] or '-'} | {r['cpu']} | {err} |")
L.append('')
for r in rows:
    if r['engine'] == 'litert':
        L.append(f"- {r['model']} {r['target']}: static {r['static']}, binary {r['binary_bytes']}; files {r['model_files']}; units {r['units'][:9]}; resizes/process {r['resizes_per_process']}; exits {r['exits']}")
L.append('')
for p in sorted(glob.glob(os.path.join(M, '*', 'sizes.txt')) + glob.glob(os.path.join(M, '*', 'census.txt'))):
    L.append(f'### {os.path.relpath(p, M)}')
    L += ['    ' + x for x in (read(p) or '').splitlines()[-40:]]
open(os.path.join(O, 'summary.md'), 'w').write('\n'.join(L) + '\n')
print('\n'.join(L))

# The 8-file baseline must be measured on every target that ran: without the control nothing else compares.
lost = [r['target'] for r in rows if r['model'] == 'base8' and ('error' in r['fidelity'] or r['speed_median'] is None)]
if lost:
    print('base8 not measured on: ' + ', '.join(lost))
    sys.exit(1)
