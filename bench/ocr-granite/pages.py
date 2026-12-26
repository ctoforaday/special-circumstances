"""Render every corpus page with PDFium at the DPI production read it at, and make the 512x512 tiles both engines read."""
import gzip, json, os, re, sys
import pypdfium2 as pdfium
from PIL import Image

OUT = sys.argv[1]
SIDE = 512


def grids(limit):
    side = min(limit, 16)
    return sorted(((w, h) for w in range(1, side + 1) for h in range(1, side + 1) if w * h <= limit),
                  key=lambda g: g[0] * g[1])


def best_grid(w, h, limit):  # transformers 5.23.0 get_optimal_tiled_canvas
    best, diff = (1, 1), float('inf')
    for g in grids(limit):
        d = abs(w / h - g[0] / g[1])
        if d < diff:
            best, diff = g, d
        elif d == diff and w * h > 0.5 * SIDE * SIDE * g[0] * g[1]:
            best = g
    return best


def budget(w, h):  # get_tile_budget with this checkpoint's processor_config.json
    if not 1.2 < w / h <= 2.5:
        return 32
    return 54 if best_grid(w, h, 32)[0] * SIDE / w < 0.75 else 32


def tiles(img, d):
    cols, rows = best_grid(*img.size, budget(*img.size))
    os.makedirs(d)
    big = img.resize((cols * SIDE, rows * SIDE), Image.BICUBIC)
    for r in range(rows):
        for c in range(cols):
            big.crop((c * SIDE, r * SIDE, (c + 1) * SIDE, (r + 1) * SIDE)).save(f'{d}/r{r + 1:02}c{c + 1:02}.png')
    img.resize((SIDE, SIDE), Image.BICUBIC).save(f'{d}/squash.png')
    s = max(img.size)
    pad = Image.new('RGB', (s, s), 'white')
    pad.paste(img, ((s - img.width) // 2, (s - img.height) // 2))
    pad.resize((SIDE, SIDE), Image.BICUBIC).save(f'{d}/pad.png')
    return cols, rows


meta = {}
os.makedirs(OUT)
views = {}
for slug in sorted(os.listdir('/inputs/corpus')):
    d = f'/inputs/corpus/{slug}'
    m = re.search(r'rendered at ([\d.]+) DPI .*?, (\d+)x(\d+) px', open(f'{d}/reading.linux-amd64.golden').readline())
    page = pdfium.PdfDocument(gzip.open(f'{d}/page.pdf.gz').read())[0]
    img = page.render(scale=float(m[1]) / 72).to_pil().convert('RGB')
    meta[slug] = {'golden_px': [int(m[2]), int(m[3])]}
    views[slug] = img
    if slug == 'usgs-landscape-table':
        views[slug + '@cw'] = img.transpose(Image.ROTATE_270)
        views[slug + '@ccw'] = img.transpose(Image.ROTATE_90)
for f in sorted(os.listdir('/inputs/fixtures')):
    views['fixture-' + f[:-4]] = Image.open(f'/inputs/fixtures/{f}').convert('RGB')
for name, im in views.items():
    im.save(f'{OUT}/{name}.png')
    cols, rows = tiles(im, f'{OUT}/{name}.tiles')
    meta.setdefault(name, {}).update(px=im.size, cols=cols, rows=rows)
    print(name, meta[name], flush=True)
json.dump(meta, open(f'{OUT}/meta.json', 'w'))
