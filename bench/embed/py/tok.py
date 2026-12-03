# Tokenizes a .jsonl of {"text": ...} into {"ids": [...]} lines with the model's Hugging Face tokenizer,
# truncated at 512 tokens exactly as ort.py does. Usage: tok.py <hf_model_dir> <input.jsonl> <output.ids.jsonl>
import sys, json
from transformers import AutoTokenizer

hf, inp, outp = sys.argv[1:4]
tk = AutoTokenizer.from_pretrained(hf)
n = 0
with open(outp, 'w', encoding='utf-8') as o:
    for l in open(inp, encoding='utf-8'):
        if l.strip():
            ids = tk(json.loads(l)['text'], truncation=True, max_length=512)['input_ids']
            o.write(json.dumps({'ids': ids}) + '\n'); n += 1
print('tokenized', inp, n)
