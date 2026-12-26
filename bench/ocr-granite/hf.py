"""hf.py <run-name> <route: coarse|fine|squash> <pages> : the released checkpoint through Transformers, float32, greedy."""
import hashlib, json, os, resource, sys, time
import torch, transformers
from PIL import Image
from transformers import AutoModelForImageTextToText, AutoProcessor

name, route, which = sys.argv[1:4]
P = '/tmp/pages'
meta = json.load(open(f'{P}/meta.json'))
pages = {'corpus': [k for k in meta if not k.startswith('fixture') and not k.endswith(('.h1', '.h2'))],
         'fixtures': [k for k in meta if k.startswith('fixture')]}.get(which) or which.split(',')
torch.set_num_threads(os.cpu_count())
t = time.time()
proc = AutoProcessor.from_pretrained('/inputs/base', local_files_only=True)
model = AutoModelForImageTextToText.from_pretrained('/inputs/base', local_files_only=True, dtype=torch.float32).eval()
out = f'/out/{name}'
os.makedirs(out)
cpu = next((l.split(':', 1)[1].strip() for l in open('/proc/cpuinfo') if l.startswith('model name')), '?')
head = {'run': name, 'route': route, 'cpu': cpu, 'cores': os.cpu_count(), 'load_s': round(time.time() - t, 1),
        'torch': torch.__version__, 'transformers': transformers.__version__}
print(json.dumps(head), flush=True)
rows = []
with torch.inference_mode():
    for page in pages:
        t = time.time()
        img = Image.open(f'{P}/{page}.tiles/squash.png' if route == 'squash' else f'{P}/{page}.png').convert('RGB')
        msg = [{'role': 'user', 'content': [{'type': 'image', 'image': img}, {'type': 'text', 'text': '<doclang>'}]}]
        inp = proc.apply_chat_template(msg, add_generation_prompt=True, tokenize=True, return_dict=True,
                                       return_tensors='pt', processor_kwargs={'fine_route': route == 'fine'})
        row = {'page': page, 'tiles': int(inp['pixel_attention_mask'].sum()), 'prompt': inp['input_ids'].shape[1],
               'image_tokens': int((inp['input_ids'] == model.config.image_token_id).sum())}
        try:
            row['router_fine'] = bool(model.model.predict_fine_route(inp['pixel_values'], inp['pixel_attention_mask'])[0])
        except Exception as e:
            row['router_error'] = repr(e)[:200]
        ids = model.generate(**inp, do_sample=False, max_new_tokens=6000)[0, row['prompt']:].tolist()
        body = proc.decode(ids, skip_special_tokens=False)
        eos = proc.tokenizer.eos_token
        row.update(finish='stop' if body.endswith(eos) else 'length', out=len(ids), wall_s=round(time.time() - t, 1),
                   maxrss_kb=resource.getrusage(resource.RUSAGE_SELF).ru_maxrss)
        body = body.removesuffix(eos)
        row['sha'] = hashlib.sha256(body.encode()).hexdigest()[:16]
        open(f'{out}/{page}.txt', 'w').write(body)
        json.dump(ids, open(f'{out}/{page}.ids.json', 'w'))
        rows.append(row)
        print(json.dumps(row), flush=True)
        json.dump({'head': head, 'rows': rows}, open(f'{out}/run.json', 'w'), indent=1)
