"""lite.py <run-name> <mode> <threads> <pages> [cache dir] : one engine, one conversation a page, greedy.

mode: stock (the file's own template), squash, pad (one tile), native (the model's own tile grid in one prompt),
crops (every tile its own prompt). pages: all, corpus, fixtures or a comma list."""
import hashlib, json, os, resource, sys, time
import litert_lm
from importlib.metadata import version

name, mode, threads, which = sys.argv[1], sys.argv[2], int(sys.argv[3]), sys.argv[4]
P = '/tmp/pages'
meta = json.load(open(f'{P}/meta.json'))
pages = {'all': list(meta), 'corpus': [k for k in meta if not k.startswith('fixture') and not k.endswith(('.h1', '.h2'))],
         'fixtures': [k for k in meta if k.startswith('fixture')], 'halves': [k for k in meta if k.endswith(('.h1', '.h2'))]}.get(which) or which.split(',')
FAKE = '<fake_token_around_image>'
# The file's own template, with the image slot's tags moved into the message so a page can hold several tiles.
TEMPLATE = ("{%- for message in messages -%}{{- '<|start_of_role|>' + message['role'] + '<|end_of_role|>' -}}"
            "{%- if message['content'] is string -%}{{- message['content'] -}}{%- else -%}"
            "{%- for part in message['content'] -%}{%- if part['type'] == 'text' -%}{{- part['text'] -}}"
            "{%- elif part['type'] == 'image' -%}{{- '<image_soft_token>' -}}{%- endif -%}{%- endfor -%}{%- endif -%}"
            "{{- '<|end_of_text|>\n' -}}{%- endfor -%}{%- if add_generation_prompt -%}"
            "{{- '<|start_of_role|>assistant<|end_of_role|>' -}}{%- endif -%}")


def text(t): return {'type': 'text', 'text': t}
def image(p): return {'type': 'image', 'path': p}
def one(path): return [text(FAKE + '<row_1_col_1>'), image(path), text('\n<doclang>')]


def native(d, cols, rows):  # GraniteDoclingProcessor.replace_image_token
    if cols * rows == 1:
        return one(f'{d}/r01c01.png')
    parts, lead = [], ''
    for r in range(1, rows + 1):
        for c in range(1, cols + 1):
            parts += [text(f'{lead}{FAKE}<row_{r}_col_{c}>'), image(f'{d}/r{r:02}c{c:02}.png')]
            lead = ''
        lead = '\n'
    return parts + [text(f'\n\n{FAKE}<global-img>'), image(f'{d}/squash.png'), text(f'{FAKE}<doclang>')]


def jobs(page):
    m, d = meta[page], f'{P}/{page}.tiles'
    if mode == 'native': yield page, native(d, m['cols'], m['rows']), TEMPLATE
    elif mode in ('squash', 'pad'): yield page, one(f'{d}/{mode}.png'), TEMPLATE
    elif mode == 'stock': yield page, [image(f'{d}/squash.png'), text('<doclang>')], None
    elif mode == 'crops':
        for r in range(1, m['rows'] + 1):
            for c in range(1, m['cols'] + 1):
                yield f'{page}.r{r:02}c{c:02}', one(f'{d}/r{r:02}c{c:02}.png'), TEMPLATE
    else: raise SystemExit(mode)


def status(key):
    for line in open('/proc/self/status'):
        if line.startswith(key): return int(line.split()[1])


def cpuinfo(*keys):
    return next((l.split(':', 1)[1].strip() for l in open('/proc/cpuinfo') if l.startswith(keys)), '')


out = f'/out/{name}'
os.makedirs(out)
if len(sys.argv) > 5:
    os.makedirs(sys.argv[5], exist_ok=True)
t = time.time()
CPU = litert_lm.Backend.CPU
engine = litert_lm.Engine('/inputs/model/granite.litertlm', backend=CPU(thread_count=threads),
                          vision_backend=CPU(thread_count=threads), max_num_images=64,
                          cache_dir=sys.argv[5] if len(sys.argv) > 5 else ':nocache', enable_benchmark=True)
head = {'run': name, 'mode': mode, 'threads': threads, 'load_s': round(time.time() - t, 2),
        'cpu': cpuinfo('model name', 'CPU part'), 'cores': os.cpu_count(), 'version': version('litert-lm-api'),
        'isa': [f for f in cpuinfo('flags', 'Features').split() if f.startswith(('avx', 'amx', 'asimddp', 'i8mm', 'sve'))],
        'rss_after_load_kb': status('VmRSS')}
print(json.dumps(head), flush=True)
rows = []
for page in pages:
    for job, content, template in jobs(page):
        t, c = time.time(), time.process_time()
        row = {'page': job}
        try:
            with engine.create_conversation(chat_template=template, max_output_tokens=4096,
                                            sampler_config=litert_lm.SamplerConfig(top_k=1, top_p=1.0, temperature=1.0, seed=0)) as conv:
                reply = conv.send_message({'role': 'user', 'content': content})
                raw = reply.to_json()
                body = raw.get('content') or ''
                if not isinstance(body, str):
                    body = ''.join(p.get('text', '') for p in body)
                b = conv.get_benchmark_info()
                row.update(finish=str(getattr(reply, 'finish_reason', None)), chars=len(body), prompt=b.last_prefill_token_count,
                           out=b.last_decode_token_count, ttft=round(b.time_to_first_token_in_second, 2),
                           prefill_tps=round(b.last_prefill_tokens_per_second, 1),
                           decode_tps=round(b.last_decode_tokens_per_second, 2),
                           sha=hashlib.sha256(body.encode()).hexdigest()[:16])
                open(f'{out}/{job}.txt', 'w').write(body)
        except Exception as e:
            row.update(error=repr(e)[:400])
        row.update(wall_s=round(time.time() - t, 2), cpu_s=round(time.process_time() - c, 1), rss_kb=status('VmRSS'),
                   maxrss_kb=resource.getrusage(resource.RUSAGE_SELF).ru_maxrss)
        rows.append(row)
        print(json.dumps(row), flush=True)
        json.dump({'head': head, 'rows': rows}, open(f'{out}/run.json', 'w'), indent=1)
