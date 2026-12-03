# Shared harness for the token-id arms. Each arm supplies hidden(ids) -> [S, D] float array for one
# sequence (attention mask all ones, no padding). Tokenization happens before the arm starts (tok.py),
# so the timer covers inference and mean pooling only. Timing excludes model load and a 3-text warm-up.
# Writes little-endian float32 L2-normalised mean-pooled vectors, one per input line.
import json, time
import numpy as np


def load(path):
    return [np.asarray(json.loads(l)['ids'], dtype=np.int64) for l in open(path, encoding='utf-8') if l.strip()]


def pool(h):
    v = np.asarray(h, dtype=np.float64).reshape(-1, np.shape(h)[-1]).mean(0)
    return (v / max(np.linalg.norm(v), 1e-12)).astype(np.float32)


def bench(label, ids, hidden, outp, threads):
    for x in ids[:3]:
        hidden(x)
    t = time.perf_counter()
    V = [pool(hidden(x)) for x in ids]
    d = time.perf_counter() - t
    np.stack(V).astype('<f4').tofile(outp)
    print(f"{label} threads={threads} n={len(ids)} secs={d:.2f} per_s={len(ids)/d:.2f} ms_each={d*1000/len(ids):.1f}", flush=True)


class Wrap:
    """torch module taking (input_ids, attention_mask) positionally, returning last_hidden_state."""

    @staticmethod
    def make(hf):
        import torch
        from transformers import AutoModel

        class W(torch.nn.Module):
            def __init__(s, m):
                super().__init__(); s.m = m

            def forward(s, input_ids, attention_mask):
                return s.m(input_ids=input_ids, attention_mask=attention_mask).last_hidden_state

        return W(AutoModel.from_pretrained(hf, dtype=torch.float32).eval()).eval()


# A fixed calibration/trace sentence that appears in neither speed.jsonl nor len200.jsonl.
TRACE_TEXT = ('The lighthouse keeper logged the tide tables every morning, noting how the fog rolled in from '
              'the eastern shoals and lifted again before noon.')
