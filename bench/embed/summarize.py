# Summarises runs.tsv + fidelity.json + sizes.tsv into a Markdown table and summary.json.
# Usage: summarize.py <results_dir>
import sys, os, re, json, statistics

# The int8 scheme of each quantized arm. f32 arms have none.
SCHEME = {
    'ort_int8': 'dynamic: ORT quantize_dynamic QInt8 weights',
    'ort_int8_ids': 'dynamic: ORT quantize_dynamic QInt8 weights',
    'tract_int8': 'dynamic: the ORT quantize_dynamic graph',
    'tract_wasm_int8': 'dynamic: the ORT quantize_dynamic graph',
    'ct2_int8': 'dynamic: compute_type=int8',
    'litert_int8': 'dynamic: ai-edge-quantizer dynamic_wi8_afp32',
    'et_xnn_int8': 'dynamic: XNNPACKQuantizer per-channel is_dynamic',
}
INPUT = {'gtego_asm': 'text', 'ort_f32': 'text', 'ort_int8': 'text'}

R = sys.argv[1]
rows = [l.rstrip('\n').split('\t') for l in open(os.path.join(R, 'runs.tsv'))][1:]
fid = json.load(open(os.path.join(R, 'fidelity.json')))['vs_ref']
host = open(os.path.join(R, 'host.txt')).read()
sizes = {}
if os.path.exists(os.path.join(R, 'sizes.tsv')):
    for l in open(os.path.join(R, 'sizes.tsv')):
        p = l.rstrip('\n').split('\t')
        if len(p) == 4:
            sizes[p[0]] = (int(p[1]), int(p[2]), p[3])
m = re.search(r'Model name:\s*(.+)', host)
cpu = m.group(1).strip() if m else 'unknown'
flags = re.search(r'== cpuinfo flags.*\n(.*)\n', host)
arms, out = [], {}
for ph, rnd, arm, th, st, load, res in rows:
    if arm not in arms:
        arms.append(arm)
    p = re.search(r'per_s=([0-9.]+)', res)
    v = float(p.group(1)) if (p and st == '0') else None
    out.setdefault(arm, {}).setdefault(ph, []).append({'round': int(rnd), 'exit': int(st), 'per_s': v, 'load': load, 'raw': res})
print(f"cpu: {cpu}\n\nflags: {flags.group(1).strip() if flags else ''}\n")
print('| arm | input | 1-thread median | rounds | 4-thread | fidelity mean | p05 | min | int8 scheme | model MB | runtime MB | exits |')
print('|---|---|---|---|---|---|---|---|---|---|---|---|')
summ = {'cpu': cpu, 'arms': {}}
for a in arms:
    t1 = [x['per_s'] for x in out[a].get('t1', [])]
    good = [x for x in t1 if x is not None]
    med = statistics.median(good) if good else None  # fewer than 3 rounds is marked in the table
    t4 = [x['per_s'] for x in out[a].get('t4', [])]
    f = fid.get(a, {})
    exits = [x['exit'] for ph in out[a].values() for x in ph]
    fmt = lambda v: 'NO-RESULT' if v is None else f'{v:.2f}'
    sz = sizes.get(a)
    mb = lambda b: f'{b / 1e6:.1f}'
    medtxt = fmt(med) + (f' ({len(good)} of 3 rounds)' if med is not None and len(good) < 3 else '')
    print(f"| {a} | {INPUT.get(a, 'ids')} | {medtxt} | {' / '.join(fmt(x) for x in t1)} | {fmt(t4[0] if t4 else None)} | "
          f"{f.get('mean', float('nan')):.5f} | {f.get('p05', float('nan')):.5f} | {f.get('min', float('nan')):.5f} | "
          f"{SCHEME.get(a, '')} | {mb(sz[0]) if sz else ''} | {mb(sz[1]) if sz else ''} | {exits} |")
    summ['arms'][a] = {'t1': t1, 't1_median': med, 't4': t4, 'fidelity': f, 'exits': exits,
                       'scheme': SCHEME.get(a), 'size': sz, 'first_fail': next((x['raw'] for ph in out[a].values() for x in ph if x['per_s'] is None), None)}
json.dump(summ, open(os.path.join(R, 'summary.json'), 'w'), indent=1)
