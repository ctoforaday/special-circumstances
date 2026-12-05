# tally.py <ref_gte.npy> <artifacts dir> <models dir> <out dir>
# One row per (engine, target): staticproof, binary size, model size, fidelity (cosine vs ref_gte.npy on speed.jsonl,
# per model), one-thread speed (len200, each round and the median of 3), and the CT2 GEMM backend / ISA the probe logged.
# A cell with no build, no run, or a mis-sized output says so; nothing is skipped silently.
# Standard library only (the .npy reader and the cosine are a few lines), so it runs anywhere without an install.
import ast, array, glob, json, math, os, re, statistics, struct, sys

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
ENG = {'litert': ['litert'], 'ct2': ['ct2-int8', 'ct2-f32']}
TGT = ['linux-amd64', 'linux-arm64', 'darwin-arm64', 'windows-amd64', 'windows-arm64']


def dsize(p):
    if os.path.isfile(p):
        return os.path.getsize(p)
    return sum(os.path.getsize(os.path.join(d, f)) for d, _, fs in os.walk(p) for f in fs) if os.path.isdir(p) else None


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


rows = []
for e, models in ENG.items():
    for t in TGT:
        bd, rd = os.path.join(A, f'build-{e}-{t}'), os.path.join(A, f'run-{t}')
        r = {'engine': e, 'target': t, 'built': os.path.isdir(bd) and bool(glob.glob(os.path.join(bd, 'embprobe-*')))}
        sp = read(os.path.join(bd, 'staticproof.txt'))
        r['staticproof'] = (sp or '').strip()
        # Check() stops at its first failure: the size bound comes before staticness, then the strip check.
        if not sp:
            r['static'] = 'NO-RESULT'
        elif 'exit=0' in sp:
            r['static'] = 'PASS'
        elif 'over its bound' in sp:
            r['static'] = 'FAIL (size bound; staticness not reached)'
        elif re.search(r'interpreter|dynamic section|imports beyond|non-OS libraries', sp):
            r['static'] = 'FAIL (imports)'
        elif 'without stripping' in sp:
            r['static'] = 'FAIL (strip)'
        else:
            r['static'] = 'FAIL (other)'
        r['binary_bytes'] = int(read(os.path.join(bd, 'size.txt')) or 0) or None
        r['model_bytes'] = {m: dsize(os.path.join(M, m)) for m in models}
        if e == 'litert':
            r['model_bytes']['litert (512 bucket)'] = dsize(os.path.join(M, 'litert', 'gte-small.512.dyn8.tflite'))
        r['fidelity'] = {m: fid(os.path.join(rd, f'fid-{m}-r1.f32')) for m in models}
        tsv = read(os.path.join(rd, 'runs.tsv')) or ''
        sp_rounds = []
        for line in tsv.splitlines()[1:]:
            f = line.split('\t')
            if len(f) >= 6 and f[0] == e and f[2] == 'speed':
                m = re.search(r'per_s=([0-9.]+)', f[5])
                sp_rounds.append(float(m.group(1)) if m and f[4] == '0' else f'exit={f[4]}')
        r['speed_rounds'] = sp_rounds
        nums = [x for x in sp_rounds if isinstance(x, float)]
        r['speed_median'] = statistics.median(nums) if len(nums) == 3 else None
        logs = ''.join(read(p) or '' for p in sorted(glob.glob(os.path.join(rd, f'{e}-*-fid-r1.log'))))
        if e == 'litert':
            plan = re.findall(r'litert L=(\d+) execution_plan=([^\n]*)', logs)
            ev = [f'L={L} plan={p}' for L, p in plan]
            if not any('XNNPack' in p or 'XNNPACK' in p for _, p in plan):
                ev.append('XNNPACK not observed in the execution plan')
            r['backend_log'] = ev
        else:
            bk = sorted(set(re.findall(r'[^\n]*(?:backend|ISA|CPU:)[^\n]*', logs)))
            r['backend_log'] = [re.sub(r'^\[[^]]*\] \[[^]]*\] \[[^]]*\] \[[^]]*\] ', '', x) for x in bk][:6] or ['backend not logged']
        r['host'] = (read(os.path.join(rd, 'host.txt')) or '').strip()
        m = re.search(r'Model name:\s*(.+)', r['host']) or re.search(r'Name\s*:\s*(.+)', r['host']) or re.search(r'Apple [^\n]+', r['host'])
        r['cpu'] = (m.group(1) if m and m.groups() else (m.group(0) if m else '')).strip()
        rows.append(r)

json.dump(rows, open(os.path.join(O, 'summary.json'), 'w'), indent=1)


def f3(d):
    if not d:
        return 'NO-RESULT'
    if 'error' in d:
        return 'ERR ' + d['error']
    return f"{d['mean']:.5f} / {d['min']:.4f}"


L = ['| engine | target | static | binary B | fidelity mean / min | 1-thread chunks/s (median; rounds) | cpu | backend log |',
     '|---|---|---|---|---|---|---|---|']
for r in rows:
    fd = '; '.join(f'{m}: {f3(v)}' for m, v in r['fidelity'].items())
    sp = f"{r['speed_median']:.2f} ({', '.join(str(x) for x in r['speed_rounds'])})" if r['speed_median'] else ('NO-RESULT ' + str(r['speed_rounds']))
    L.append(f"| {r['engine']} | {r['target']} | {r['static']} | {r['binary_bytes'] or '-'} | {fd} | {sp} | {r['cpu']} | {'<br>'.join(r['backend_log'])} |")
L.append('')
for r in rows:
    L.append(f"- {r['engine']} {r['target']}: model bytes {r['model_bytes']}; staticproof: {' | '.join(r['staticproof'].splitlines()[-2:]) if r['staticproof'] else 'none'}")
open(os.path.join(O, 'summary.md'), 'w').write('\n'.join(L) + '\n')
print('\n'.join(L))

# A cell whose probe built but has no measurement fails the job: a green tally must mean every built probe ran.
lost = [f"{r['engine']} {r['target']}" for r in rows
        if r['built'] and (any('error' in v for v in r['fidelity'].values()) or r['speed_median'] is None)]
if lost:
    print('built but not measured: ' + ', '.join(lost))
    sys.exit(1)
