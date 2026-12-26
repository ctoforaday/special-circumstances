"""lite.py <shard>: the LiteRT file on this job's pages, the model's own tile grid in one prompt, greedy."""
import json, os, resource, sys, time
import litert_lm
from importlib.metadata import version

shard, P, threads = sys.argv[1], '/tmp/pages', os.cpu_count()
meta = json.load(open(f'{P}/meta.json'))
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


def status(key):
    for line in open('/proc/self/status'):
        if line.startswith(key): return int(line.split()[1])


def cpuinfo(*keys):
    return next((l.split(':', 1)[1].strip() for l in open('/proc/cpuinfo') if l.startswith(keys)), '')


t = time.time()
CPU = litert_lm.Backend.CPU
engine = litert_lm.Engine('/inputs/model/granite.litertlm', backend=CPU(thread_count=threads),
                          vision_backend=CPU(thread_count=threads), max_num_images=64, cache_dir=':nocache', enable_benchmark=True)
head = {'threads': threads, 'load_s': round(time.time() - t, 2), 'cpu': cpuinfo('model name'), 'version': version('litert-lm-api'),
        'rss_after_load_kb': status('VmRSS')}
print(json.dumps(head), flush=True)
rows = []
for page in sorted(meta, key=lambda p: (not p.startswith('corpus/'), p.split('/')[-1])):
    if page.startswith('replay/'): continue
    m, t, row = meta[page], time.time(), {'page': page}
    f = f'/out/lite/{page}.txt'
    os.makedirs(os.path.dirname(f), exist_ok=True)
    try:
        with engine.create_conversation(chat_template=TEMPLATE, max_output_tokens=4096,
                                        sampler_config=litert_lm.SamplerConfig(top_k=1, top_p=1.0, temperature=1.0, seed=0)) as conv:
            reply = conv.send_message({'role': 'user', 'content': native(f'{P}/{page}.tiles', m['cols'], m['rows'])})
            body = reply.to_json().get('content') or ''
            if not isinstance(body, str): body = ''.join(p.get('text', '') for p in body)
            b = conv.get_benchmark_info()
            row.update(finish=str(getattr(reply, 'finish_reason', None)), prompt=b.last_prefill_token_count, out=b.last_decode_token_count)
            open(f, 'w').write(body)
    except Exception as e:
        row.update(finish='error', error=repr(e)[:400])
        open(f, 'w').write('')
    row.update(wall_s=round(time.time() - t, 2), maxrss_kb=resource.getrusage(resource.RUSAGE_SELF).ru_maxrss)
    rows.append(row)
    print(json.dumps(row), flush=True)
    json.dump({'head': head, 'rows': rows}, open(f'/out/run-{shard}.json', 'w'), indent=1)
