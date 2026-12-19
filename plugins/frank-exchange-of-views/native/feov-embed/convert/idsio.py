"""The module the conversion exports: gte-small's last hidden state, with its inputs and its output named."""


class Wrap:
    """torch module taking input_ids and attention_mask by keyword, returning {'last_hidden_state': …}. litert-torch
    names a signature's inputs after its sample_kwargs and its output after the returned dict's key."""

    @staticmethod
    def make(hf):
        import torch
        from transformers import AutoModel

        class W(torch.nn.Module):
            def __init__(s, m):
                super().__init__(); s.m = m

            def forward(s, input_ids, attention_mask):
                h = s.m(input_ids=input_ids, attention_mask=attention_mask).last_hidden_state
                return {'last_hidden_state': h}

        return W(AutoModel.from_pretrained(hf, dtype=torch.float32).eval()).eval()
