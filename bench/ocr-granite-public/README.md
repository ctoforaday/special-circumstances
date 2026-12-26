# bench/ocr-granite-public

A measurement bench on its own branch, never merged. It asks whether our setup of Granite Docling V2 500M reproduces the
quality IBM publishes, on olmOCR-bench (allenai, ODC-BY 1.0; "intended for research and educational use" under AI2's
Responsible Use Guidelines), and how FEOV v1.78.0's own reading of the same pages compares. No page and no output is
committed: the pages are downloaded, each against a pinned sha256, and the outputs are workflow artifacts.

## Fixed before any output on these pages was scored

- **Sample**, 250 of 1,403 pages: every old scan (98), and per collection the first n PDFs in the order of
  `sha256("ocr-granite-public:" + path)`: tables 45, long tiny text 30, multi-column 30, headers and footers 20, arXiv
  math 15, old scans with math 12. `sample.sha256` is the list.
- **Old-scan labels** (`oldscan-labels.txt`), by eye from the page images alone: 64 handwritten, 30 typed or printed, 4 mixed.
- **Converter** (`conv.py`): one, the same for IBM's published output, IBM's reference and every model arm. Page headers
  and footers are left out and tables are HTML with spans.
- **Tests**: olmOCR-bench's own code at a pinned commit, unchanged, baseline tests included.
- **Arms**: the original on its 64-token route and on its 256-token route, 144 DPI, float32, greedy, 16,384 tokens at most;
  IBM's flow is whichever of the two its router picks. The LiteRT file with the model's own tile grid. FEOV's
  `ReadScanned`. `feov-letter` is FEOV on pages whose PDF box is one point a pixel, drawn at 11 inches.
- **Control**: 48 pages (`replay`) read from the image IBM's own run read, against IBM's verbatim output for that page.
