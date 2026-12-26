"""DocLang to the Markdown olmOCR-bench reads: page headers and footers left out, tables as HTML with their spans,
formulas between dollar signs. It reads tags one by one, so text holding a bare '<' costs that text and not the page."""
import html, re

BLOCK = {'text', 'heading', 'list', 'ldiv', 'table', 'index', 'picture', 'caption', 'footnote', 'code', 'page_header',
         'page_footer', 'field_item', 'field_region', 'thread', 'doclang', 'group'}
CELL = {'fcel', 'ecel', 'ched', 'rhed', 'srow', 'lcel', 'ucel', 'xcel', 'corn'}
KNOWN = BLOCK | CELL | {'nl', 'location', 'layer', 'label', 'formula', 'content', 'italic', 'bold', 'underline', 'strikethrough',
        'superscript', 'subscript', 'handwriting', 'marker', 'rtl', 'key', 'value', 'checkbox', 'hint', 'b', 'i', 'unknown'}
TOKEN = re.compile(r'<!\[CDATA\[(.*?)(?:\]\]>|\Z)|<(/?)([a-z_]+)((?:\s+[a-z_]+="[^"]*")*)\s*(/?)>|([^<]+|<)', re.S)


def tokens(s):
    for m in TOKEN.finditer(s):
        if m[1] is not None: yield 'text', m[1], ''
        elif m[3] in KNOWN: yield ('close' if m[2] else 'empty' if m[5] else 'open'), m[3], m[4]
        elif m[3]: yield 'text', m[0], ''
        else: yield 'text', html.unescape(m[6]), ''


def grid(rows):  # rows of [kind, text] to HTML, spans from lcel, ucel and xcel
    out, width = ['<table>'], max(map(len, rows), default=0)
    kind = lambda r, c: rows[r][c][0] if r < len(rows) and c < len(rows[r]) else None
    for r, row in enumerate(rows):
        out.append('<tr>')
        for c, (k, t) in enumerate(row):
            if (k == 'lcel' and c) or (k == 'ucel' and r) or (k == 'xcel' and c and r):
                continue
            cs = rs = 1
            while kind(r, c + cs) == 'lcel': cs += 1
            while kind(r + rs, c) == 'ucel': rs += 1
            tag = 'th' if k in ('ched', 'rhed', 'srow', 'corn') else 'td'
            span = (f' colspan="{cs}"' if cs > 1 else '') + (f' rowspan="{rs}"' if rs > 1 else '')
            out.append(f'<{tag}{span}>{html.escape(" ".join(t.split()), quote=False)}</{tag}>')
        out.append('</tr>')
    return '\n' + ''.join(out + ['</table>']) + '\n'


def convert(s, furniture=False):
    """Markdown. With furniture, page headers and footers stay in (the whole-page text)."""
    out, stack, form = [], [], None       # stack of [tag, pieces, furniture?]
    table = None                          # rows being read
    put = lambda t: (table[-1][-1].__setitem__(1, table[-1][-1][1] + t) if table and table[-1] and not capt else
                     (stack[-1][1] if stack else out).append(t))
    capt = 0
    for kind, v, attr in tokens(s):
        if kind == 'text':
            if form is not None: form += v
            else: put(v)
        elif v == 'formula':
            if kind == 'open': form = ''
            elif kind == 'close' and form is not None:
                t, form = form.strip(), None
                inline = table is not None or (stack and stack[-1][0] not in ('doclang', 'group'))
                put(f'${t}$' if inline else f'\n\n$${t}$$\n\n')
        elif form is not None: continue
        elif v == 'layer':
            if 'furniture' in attr or 'background' in attr:
                if stack: stack[-1][2] = True
        elif v in ('table', 'index'):
            if kind == 'open': stack.append([v, [], False]); table = [[]]
            elif kind == 'close' and table is not None:
                rows = [r for r in table if r]; table = None
                pieces = stack.pop()[1] if stack else []
                (stack[-1][1] if stack else out).append('\n\n' + ''.join(pieces) + grid(rows) + '\n')
        elif v in CELL and table is not None: table[-1].append([v, ''])
        elif v == 'nl' and table is not None: table.append([])
        elif v == 'caption' and table is not None:
            if kind == 'open': capt += 1
            elif capt: capt -= 1; stack[-1][1].append('\n')
        elif v in BLOCK:
            if kind == 'open': stack.append([v, [], v in ('page_header', 'page_footer')])
            elif kind == 'close':
                while stack and stack[-1][0] != v and any(x[0] == v for x in stack):
                    t = stack.pop(); stack[-1][1].extend(t[1])
                if stack and stack[-1][0] == v:
                    _, pieces, furn = stack.pop()
                    if furniture or not furn:
                        pre = {'heading': '# ', 'caption': '', 'code': '```\n'}.get(v, '')
                        (stack[-1][1] if stack else out).append(f'\n\n{pre}' + ''.join(pieces).strip() + ('\n```' if v == 'code' else '') + '\n\n')
            elif v == 'ldiv': put('\n')
        elif v == 'ldiv': put('\n')
        elif v == 'marker' and kind == 'close': put(' ')
        elif v in ('key', 'value') and kind == 'close': put(' ')
    if form: put(form)
    if table is not None and stack:       # cut off inside a table
        rows = [r for r in table if r]; table = None; put(grid(rows))
    while stack:
        t = stack.pop(); (stack[-1][1] if stack else out).append(''.join(t[1]))
    return re.sub(r'\n{3,}', '\n\n', ''.join(out)).strip() + '\n'
