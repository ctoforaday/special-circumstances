"""pages.py <out>: draw this job's pages with PDFium and cut the 512x512 tiles the LiteRT arm reads.

<collection>/<name>       the benchmark PDF at 144 DPI
replay/<collection>/<name> the page image IBM's own run read, from its benchmark explorer
corpus/<slug>[@cw]        our corpus page at 144 DPI"""
import glob, gzip, json, os, sys, zipfile
import pypdfium2 as pdfium
import pypdfium2.raw as raw
from PIL import Image

OUT, SIDE = sys.argv[1], 512


def best_grid(w, h, limit):  # transformers 5.23.0 get_optimal_tiled_canvas
    side = min(limit, 16)
    grids = sorted(((a, b) for a in range(1, side + 1) for b in range(1, side + 1) if a * b <= limit), key=lambda g: g[0] * g[1])
    best, diff = (1, 1), float('inf')
    for g in grids:
        d = abs(w / h - g[0] / g[1])
        if d < diff: best, diff = g, d
        elif d == diff and w * h > 0.5 * SIDE * SIDE * g[0] * g[1]: best = g
    return best


def budget(w, h):  # get_tile_budget with this checkpoint's processor_config.json
    if not 1.2 < w / h <= 2.5: return 32
    return 54 if best_grid(w, h, 32)[0] * SIDE / w < 0.75 else 32


def add(name, im, **facts):
    f = f'{OUT}/{name}'
    os.makedirs(os.path.dirname(f), exist_ok=True)
    im.save(f + '.png')
    cols, rows = best_grid(*im.size, budget(*im.size))
    meta[name] = dict(px=im.size, cols=cols, rows=rows, **facts)
    if os.path.isdir('/inputs/model'):
        os.makedirs(f + '.tiles')
        big = im.resize((cols * SIDE, rows * SIDE), Image.BICUBIC)
        for r in range(rows):
            for c in range(cols):
                big.crop((c * SIDE, r * SIDE, (c + 1) * SIDE, (r + 1) * SIDE)).save(f'{f}.tiles/r{r + 1:02}c{c + 1:02}.png')
        im.resize((SIDE, SIDE), Image.BICUBIC).save(f'{f}.tiles/squash.png')
    print(name, meta[name], flush=True)


def draw(page):
    return page.render(scale=2).to_pil().convert('RGB')


meta = {}
for f in sorted(glob.glob('/inputs/pdf/*/*.pdf')):
    page = pdfium.PdfDocument(f)[0]
    kinds = [o.type for o in page.get_objects()]
    add(f[len('/inputs/pdf/'):-4], draw(page), pt=page.get_size(), text_chars=page.get_textpage().count_chars(),
        images=kinds.count(raw.FPDF_PAGEOBJ_IMAGE), text_objects=kinds.count(raw.FPDF_PAGEOBJ_TEXT))
for f in sorted(glob.glob('/inputs/replay/*.dclx')):
    c, n = os.path.basename(f).rsplit('__page-0001', 1)[0].split('__', 1)
    add(f'replay/{c}/{n}', Image.open(zipfile.ZipFile(f).open('pages/1.png')).convert('RGB'))
for f in sorted(glob.glob('/inputs/corpus/*/page.pdf.gz')):
    slug, im = f.split('/')[-2], draw(pdfium.PdfDocument(gzip.open(f).read())[0])
    add('corpus/' + slug, im)
    if slug == 'usgs-landscape-table': add(f'corpus/{slug}@cw', im.transpose(Image.ROTATE_270))
json.dump(meta, open(f'{OUT}/meta.json', 'w'))
json.dump(meta, open('/out/meta.json', 'w'))
