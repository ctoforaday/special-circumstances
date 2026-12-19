#!/usr/bin/env python3
"""The date fence on the conversion's Python inputs. Standard library only; run with `python3 -I -B`.

    fence.py <requirements.lock> <requirements-torch.lock>
    fence.py --wheels <dir> <requirements.lock> <requirements-torch.lock>

The first form reads both locks and looks every entry up, by its locked sha256, on the index that publishes its bytes.
An entry passes only with an upload time before CUTOFF, so a failed lookup or a missing date is a refusal. The second
form hashes every file of a download directory and refuses unless the files are exactly the locks' entries.

A lock has one byte form: `<name>==<version> --hash=sha256:<64 lowercase hex>` and one LF per entry, and no other byte.
pip joins continuations, strips comments and expands variables before it parses an entry, and a second reader that
copies those steps can disagree with it, so a lock holds nothing those steps act on.

There is no flag for the cutoff or the index addresses: no command line weakens the fence. test_recipe.py loads this
file by path and sets them to its own loopback server.
"""
import datetime
import hashlib
import html.parser
import http.client
import json
import os
import sys
import urllib.error
import urllib.request

CUTOFF = datetime.datetime(2026, 11, 16, tzinfo=datetime.timezone.utc)
PYPI = 'https://pypi.org/simple/'
TORCH_INDEX = 'https://download.pytorch.org/whl/cpu/'
TIMEOUT = 60  # seconds, on connecting and on each read

# What requirements-torch.lock holds, and nothing else does: torch and what `pip install torch` takes from the
# PyTorch CPU index with it.
TORCH_LOCK = ('torch==2.14.1+cpu', 'filelock==4.2.4', 'fsspec==2026.9.0', 'Jinja2==3.1.6', 'MarkupSafe==3.0.3',
              'mpmath==1.3.0', 'networkx==3.7', 'setuptools==78.1.0', 'sympy==1.14.0', 'typing_extensions==4.12.2')
# The entries the PyTorch index dates. PyPI serves the identical bytes of every other one, and dates it.
DATED_BY_TORCH_INDEX = ('torch',)

ALNUM = frozenset('ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789')
NAME = ALNUM | frozenset('._-')
VERSION = ALNUM | frozenset('.+!')
HEX = frozenset('0123456789abcdef')


class Refusal(Exception):
    pass


def shown(text):
    """The text with every character but printable ASCII, and every `#`, written \\uXXXX. An index's own strings reach
    the log, and the runner acts on a line that starts with `::` or holds `##[` anywhere."""
    return ''.join(c if ' ' <= c <= '~' and c != '#' else f'\\u{ord(c):04x}' for c in text)


class Entry:
    def __init__(self, name, version, sha256):
        self.name, self.version, self.sha256 = name, version, sha256
        self.key = normalise(name)

    def __str__(self):
        return f'{self.name}=={self.version}'

    def line(self):
        return f'{self} --hash=sha256:{self.sha256}\n'.encode('ascii')


def normalise(name):
    """PEP 503: case folded, and each run of `-`, `_` and `.` one hyphen."""
    return '-'.join(p for p in name.lower().replace('_', '-').replace('.', '-').split('-') if p)


def parse_line(raw):
    """The entry a lock line states, or None when the line is not in the one byte form."""
    try:
        text = raw.decode('ascii')
    except UnicodeDecodeError:
        return None
    head, _, sha256 = text.partition(' --hash=sha256:')
    name, _, version = head.partition('==')
    if not name or not set(name) <= NAME or name[0] not in ALNUM or name[-1] not in ALNUM:
        return None
    if not version or not set(version) <= VERSION or len(sha256) != 64 or not set(sha256) <= HEX:
        return None
    return Entry(name, version, sha256)


def read_lock(path):
    with open(path, 'rb') as f:
        data = f.read()
    if not data:
        raise Refusal(f'{path}: the lock is empty')
    entries, written = [], b''
    for n, raw in enumerate(data.split(b'\n')[:-1], 1):
        e = parse_line(raw)
        if e is None or e.line() != raw + b'\n':
            raise Refusal(f'{path}:{n}: not `<name>==<version> --hash=sha256:<64 hex>`: {raw!r}')
        entries.append(e)
        written += e.line()
    if written != data:
        raise Refusal(f'{path}:{len(entries) + 1}: the last line does not end in LF')
    return entries


def read_locks(pypi_path, torch_path):
    """Both locks' entries, with every entry in the lock it belongs to and no name twice."""
    pypi, torch = read_lock(pypi_path), read_lock(torch_path)
    wrong, seen = [], {}
    want = {normalise(s.partition('==')[0]): s for s in TORCH_LOCK}
    for path, entries in ((pypi_path, pypi), (torch_path, torch)):
        for e in entries:
            if e.key in seen:
                wrong.append(f'{path}: {e} repeats {seen[e.key]}')
            seen.setdefault(e.key, f'{e} of {path}')
    for e in torch:
        if e.key not in want or want[e.key].partition('==')[2] != e.version:
            wrong.append(f'{torch_path}: {e} is not one of the entries the torch lock holds')
    for e in pypi:
        if e.key in want:
            wrong.append(f'{pypi_path}: {e} belongs to the torch lock')
    for key, spec in want.items():
        if key not in {e.key for e in torch}:
            wrong.append(f'{torch_path}: {spec} is missing')
    if wrong:
        raise Refusal('\n'.join(wrong))
    return pypi, torch


class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self, *args):
        return None  # so a redirect is a status other than 200


def fetch(url, accept, content_type):
    """The body of a 200 answer of one content type; anything else is a refusal."""
    request = urllib.request.Request(url, headers={'Accept': accept, 'User-Agent': 'python-urllib'})
    try:
        with urllib.request.build_opener(NoRedirect).open(request, timeout=TIMEOUT) as r:
            if r.status != 200:
                raise Refusal(f'{url} answered {r.status}')
            if r.headers.get_content_type() != content_type:
                raise Refusal(f'{url} answered {r.headers.get_content_type()}, not {content_type}')
            return r.read().decode('utf-8')
    except urllib.error.HTTPError as e:
        raise Refusal(f'{url} answered {e.code}')
    except UnicodeDecodeError:
        raise Refusal(f'{url}: the body is not UTF-8')
    except TimeoutError:
        raise Refusal(f'{url}: timed out after {TIMEOUT} s')
    except (OSError, http.client.HTTPException) as e:  # URLError is an OSError
        raise Refusal(f'{url}: the lookup failed: {e!r}')


def pypi_files(key):
    """(file name, sha256, upload time) of every file PyPI serves under a name."""
    url = f'{PYPI}{key}/'
    kind = 'application/vnd.pypi.simple.v1+json'
    body = fetch(url, kind, kind)
    try:
        files = json.loads(body)['files']
        rows = [(f['filename'], f['hashes'].get('sha256'), f.get('upload-time')) for f in files]
    except (ValueError, KeyError, TypeError, AttributeError) as e:
        raise Refusal(f'{url}: the body is not the simple index JSON: {e!r}')
    for name, sha256, _ in rows:
        if not sha256:
            raise Refusal(f'{url} lists {shown(str(name))} without a sha256')
    return url, rows


class Anchors(html.parser.HTMLParser):
    def __init__(self):
        super().__init__()
        self.rows = []

    def handle_starttag(self, tag, attrs):
        if tag != 'a':
            return
        a = dict(attrs)
        name, _, sha256 = (a.get('href') or '').partition('#sha256=')
        self.rows.append((name.rpartition('/')[2], sha256, a.get('data-upload-time')))


def torch_index_files(key):
    """The same of the PyTorch index, whose page is HTML: each <a> is a file, its sha256 in the link's fragment."""
    url = f'{TORCH_INDEX}{key}/'
    page = Anchors()
    page.feed(fetch(url, 'text/html', 'text/html'))
    page.close()
    return url, page.rows


def date(entry):
    """When the index that publishes an entry's bytes says it took them; a Refusal when it does not say."""
    on_torch = entry.key in DATED_BY_TORCH_INDEX
    url, rows = (torch_index_files if on_torch else pypi_files)(entry.key)
    if not rows:
        raise Refusal(f'{url} lists no file at all')
    mine = [r for r in rows if r[1] == entry.sha256]
    if not mine:
        raise Refusal(f'{url} lists no file with sha256 {entry.sha256}')
    if len(mine) > 1:
        raise Refusal(f'{url} lists sha256 {entry.sha256} {len(mine)} times')
    name, _, stamp = mine[0]
    name = shown(str(name))
    if not stamp:
        raise Refusal(f'{url} states no upload time for {name}')
    try:
        when = datetime.datetime.fromisoformat(stamp)
    except (TypeError, ValueError):
        raise Refusal(f'{url}: the upload time of {name} does not parse: {stamp!r}')
    if when.tzinfo is None:
        raise Refusal(f'{url}: the upload time of {name} has no zone: {stamp!r}')
    if when >= CUTOFF:
        raise Refusal(f'{url}: {name} was uploaded {shown(stamp)}, not before {CUTOFF.isoformat()}')
    return shown(stamp), name, url


def check_dates(pypi, torch):
    refused, dated = [], 0
    for e in pypi + torch:  # every one, so one run names every refused entry
        try:
            stamp, name, url = date(e)
        except Refusal as r:
            refused.append(f'{e}: {r}')
            continue
        dated += 1
        print(f'{stamp}  {e}  {name}  {url}')
    print(f'entries: {len(pypi)} + {len(torch)}; dated before {CUTOFF.isoformat()}: {dated}', flush=True)
    if refused:
        raise Refusal('\n'.join(refused))
    if dated != len(pypi) + len(torch) or not dated:
        raise Refusal('the entries and the dates differ in number')


def check_wheels(directory, entries):
    wrong, held = [], {}
    want = {e.sha256: e for e in entries}
    try:
        files = sorted(os.scandir(directory), key=lambda f: f.name)
    except OSError as e:
        raise Refusal(f'{directory}: {e!r}')
    for f in files:
        if not f.is_file(follow_symlinks=False):
            wrong.append(f'{f.path}: not a regular file')
            continue
        with open(f.path, 'rb') as b:
            sha256 = hashlib.file_digest(b, 'sha256').hexdigest()
        if sha256 not in want:
            wrong.append(f'{f.path}: sha256 {sha256} is in neither lock')
        elif sha256 in held:
            wrong.append(f'{f.path}: the same bytes as {held[sha256]}')
        else:
            held[sha256] = f.path
    wrong += [f'{directory}: no file has the sha256 of {e}' for s, e in want.items() if s not in held]
    if wrong:
        raise Refusal('\n'.join(wrong))
    print(f'{directory}: {len(held)} files, exactly the {len(entries)} locked', flush=True)


def main(argv):
    wheels = None
    if len(argv) == 4 and argv[0] == '--wheels':
        wheels, argv = argv[1], argv[2:]
    if len(argv) != 2 or argv[0].startswith('-'):
        print(__doc__, file=sys.stderr)
        return 2
    try:
        pypi, torch = read_locks(*argv)
        if wheels is None:
            check_dates(pypi, torch)
        else:
            check_wheels(wheels, pypi + torch)
    except Refusal as r:
        for line in str(r).splitlines():
            print(f'fence.py: REFUSED {shown(line)}', file=sys.stderr)
        return 1
    return 0


if __name__ == '__main__':
    sys.exit(main(sys.argv[1:]))
