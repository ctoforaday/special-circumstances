"""hf.py <shard>: the released checkpoint through Transformers, float32, greedy, on this job's pages, both routes.

The card's flow reads a page on the route predict_fine_route picks, so its answer is one of the two outputs written
here and run.json says which. A generation whose last tokens repeat one cycle is cut, and says so (finish = loop)."""
import json, os, resource, sys, time
import torch, transformers
from PIL import Image
from transformers import AutoModelForImageTextToText, AutoProcessor, StoppingCriteria, StoppingCriteriaList

P, shard = '/tmp/pages', sys.argv[1]
meta = json.load(open(f'{P}/meta.json'))
torch.set_num_threads(os.cpu_count())
t = time.time()
proc = AutoProcessor.from_pretrained('/inputs/base', local_files_only=True)
model = AutoModelForImageTextToText.from_pretrained('/inputs/base', local_files_only=True, dtype=torch.float32).eval()
cpu = next((l.split(':', 1)[1].strip() for l in open('/proc/cpuinfo') if l.startswith('model name')), '?')
head = {'cpu': cpu, 'cores': os.cpu_count(), 'load_s': round(time.time() - t, 1), 'torch': torch.__version__,
        'transformers': transformers.__version__}
print(json.dumps(head), flush=True)


class Loop(StoppingCriteria):  # one cycle of at most 120 tokens, 1,500 tokens long and 12 times over
    def __init__(self, start): self.start, self.hit = start, False

    def __call__(self, ids, scores, **kw):
        n = ids.shape[1] - self.start
        if n >= 1500 and n % 50 == 0:
            tail = ids[0, -1500:]
            for k in range(1, 121):
                if torch.equal(tail[k:], tail[:-k]): self.hit = True; break
        return torch.full((ids.shape[0],), self.hit, dtype=torch.bool)


def read(img, fine):
    msg = [{'role': 'user', 'content': [{'type': 'image', 'image': img}, {'type': 'text', 'text': '<doclang>'}]}]
    return proc.apply_chat_template(msg, add_generation_prompt=True, tokenize=True, return_dict=True, return_tensors='pt',
                                    processor_kwargs={'fine_route': fine})


rows = []
order = sorted(meta, key=lambda p: (not p.startswith('corpus/'), p.split('/')[-1]))
with torch.inference_mode():
    for page in order:
        img = Image.open(f'{P}/{page}.png').convert('RGB')
        row, m = {'page': page}, meta[page]
        for route in ('coarse', 'fine'):
            t = time.time()
            inp = read(img, route == 'fine')
            tiles = int(inp['pixel_attention_mask'].reshape(-1, inp['pixel_attention_mask'].shape[-1]).any(-1).sum()) \
                if inp['pixel_attention_mask'].dim() > 2 else int(inp['pixel_attention_mask'].sum())
            if route == 'coarse':
                row.update(tiles=tiles, grid=m['cols'] * m['rows'],
                           router_fine=bool(model.model.predict_fine_route(inp['pixel_values'], inp['pixel_attention_mask'])[0]))
            if page.startswith('replay/') and (route == 'fine') != row['router_fine']: continue
            n, stop = inp['input_ids'].shape[1], Loop(inp['input_ids'].shape[1])
            ids = model.generate(**inp, do_sample=False, max_new_tokens=16384, stopping_criteria=StoppingCriteriaList([stop]))[0, n:].tolist()
            body = proc.decode(ids, skip_special_tokens=False)
            eos = proc.tokenizer.eos_token
            row[route] = dict(prompt=n, out=len(ids), wall_s=round(time.time() - t, 1),
                              finish='stop' if body.endswith(eos) else 'loop' if stop.hit else 'length')
            f = f'/out/{route}/{page}.txt'
            os.makedirs(os.path.dirname(f), exist_ok=True)
            open(f, 'w').write(body.removesuffix(eos))
        row['maxrss_kb'] = resource.getrusage(resource.RUSAGE_SELF).ru_maxrss
        rows.append(row)
        print(json.dumps(row), flush=True)
        json.dump({'head': head, 'rows': rows}, open(f'/out/run-{shard}.json', 'w'), indent=1)
