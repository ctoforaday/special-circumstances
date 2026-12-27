"""score.py: olmOCR-bench's own tests, unchanged, over IBM's published output and reference and over every arm.

/inputs/ibm/{raw,ref}  DocLang of all 1,403 pages, from IBM's benchmark explorer
/inputs/arms/<arm>/<collection>/<name>.txt   DocLang, or Markdown for the feov arms
Writes /out/scores.json: candidate -> test id -> [passed, why], and /out/tests.json."""
import glob, json, os, sys, time
from concurrent.futures import ThreadPoolExecutor
sys.path[:0] = ['/inputs/olm', '/inputs/bench']
from olmocr.bench.tests import BaselineTest, load_tests
import conv

tests, home = [], {}
for f in sorted(glob.glob('/inputs/tests/*.jsonl')):
    t0 = time.time()
    for t in load_tests(f):
        tests.append(t)
        home[t.id] = os.path.basename(f)[:-6]
    print(f, len(tests), 'tests so far', round(time.time() - t0), 's', flush=True)
for pdf in sorted({t.pdf for t in tests}):   # as benchmark.py does
    if not any(t.type == 'baseline' and t.pdf == pdf for t in tests):
        tests.append(BaselineTest(id=f'{pdf}_baseline', pdf=pdf, page=1, type='baseline'))
        home[tests[-1].id] = 'baseline'
tests.sort(key=lambda t: t.type == 'math')

cands = {}
for k in ('raw', 'ref'):
    cands['ibm-' + k] = {'/'.join(os.path.basename(f)[:-len('__page-0001.txt')].split('__', 1)): f for f in glob.glob(f'/inputs/ibm/{k}/*.txt')}
for arm in sorted(glob.glob('/inputs/arms/*')):
    if os.path.isdir(arm):
        for f in glob.glob(arm + '/**/*.txt', recursive=True):
            p = f[len(arm) + 1:-4]
            if p.startswith('corpus/') or p.count('/') not in (1, 2): continue
            a = os.path.basename(arm) if not p.startswith('replay/') else 'replay'
            cands.setdefault(a, {})[p.removeprefix('replay/')] = f
if 'coarse' in cands:   # the readings: IBM's published output on the same pages only
    sample = {l.split()[1][:-4] for l in open('/inputs/bench/sample.sha256')}
    for k in ('ibm-raw', 'ibm-ref'): cands[k] = {p: f for p, f in cands[k].items() if p in sample}
json.dump({t.id: [t.pdf, t.type, home[t.id], {k: v for k, v in vars(t).items() if k in
          ('text', 'before', 'after', 'cell', 'up', 'down', 'left', 'right', 'top_heading', 'left_heading', 'math', 'max_diffs')}]
          for t in tests}, open('/out/tests.json', 'w'))
out = {}
for name, files in sorted(cands.items(), key=lambda c: c[0].startswith('ibm')):
    t0, md = time.time(), {}
    for p, f in files.items():
        s = open(f, encoding='utf-8', errors='replace').read()
        md[p] = s if name.startswith('feov') else conv.convert(s)

    def one(t):
        try:
            ok, why = t.run(md[t.pdf[:-4]])
        except Exception as e:
            ok, why = False, 'ERROR ' + repr(e)
        return t.id, [bool(ok), str(why)[:300]]
    todo = [t for t in tests if t.pdf[:-4] in md]
    with ThreadPoolExecutor(8) as ex: out[name] = dict(ex.map(one, todo))
    json.dump(out, open('/out/scores.json', 'w'))
    by = {}
    for i, (ok, _) in out[name].items(): by.setdefault(home[i], []).append(ok)
    print(name, len(files), 'pages', round(time.time() - t0), 's',
          {k: f'{sum(v)}/{len(v)}' for k, v in sorted(by.items())}, flush=True)
