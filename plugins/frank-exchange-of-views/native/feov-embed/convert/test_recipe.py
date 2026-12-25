#!/usr/bin/env python3
"""Every refusal of fence.py and tally.py, and what each accepts; what models.sh does before it trusts a directory or a
hash; and that no string of an untrusted model reaches the job log raw. Standard library only, and a C++ compiler for
probe.cpp's half: `python3 -I -B test_recipe.py`.

The two programs are loaded by path, because -I leaves this directory off sys.path, and run through their `main` with the
arguments the workflow gives. fence.py's two index addresses are set to a loopback server whose bodies the test builds,
so nothing here reaches the network. A refusal is asserted by its exit status, the entry, line or file it names, and
its own reason, so a crash does not read as a refusal.
"""
import array
import contextlib
import hashlib
import html
import http.server
import importlib.util
import io
import json
import math
import os
import re
import shutil
import socket
import subprocess
import sys
import tempfile
import threading
import unittest
from unittest import mock

HERE = os.path.dirname(os.path.abspath(__file__))
REFERENCE = os.path.join(HERE, '..', '..', '..', 'tools', 'internal', 'vecembed', 'testdata', 'ref_gte.npy')


def load(name):
    spec = importlib.util.spec_from_file_location(name, os.path.join(HERE, name + '.py'))
    module = importlib.util.module_from_spec(spec)
    spec.loader.exec_module(module)
    return module


fence, tally = load('fence'), load('tally')


def run(program, *argv):
    """(exit status, stdout, stderr) of a program's main."""
    out, err = io.StringIO(), io.StringIO()
    with contextlib.redirect_stdout(out), contextlib.redirect_stderr(err):
        status = program.main(list(argv))
    return status, out.getvalue(), err.getvalue()


# A string that runs as a workflow command wherever the runner looks for one, and forges a line of the log.
HOSTILE = 'L64\n::error::forged\r::warning::forged ##[error]forged \x1b\x7f\u2028\x85'


class Case(unittest.TestCase):
    def inert(self, text):
        """No line of text is one the runner acts on, and every character is printable ASCII."""
        for line in re.split('[\r\n]', text):
            self.assertFalse(line.lstrip().startswith('::'), line)
            self.assertNotIn('##[', line)
            self.assertTrue(all(' ' <= c <= '~' for c in line), ascii(line))

    def setUp(self):
        self.dir = tempfile.mkdtemp()
        self.addCleanup(shutil.rmtree, self.dir)

    def path(self, *parts):
        return os.path.join(self.dir, *parts)

    def write(self, name, data):
        with open(self.path(name), 'wb') as f:
            f.write(data)
        return self.path(name)

    def refuses(self, program, argv, *says):
        """The program exits 1, and one REFUSED line holds every string of says."""
        status, _, err = run(program, *argv)
        self.assertEqual(status, 1, err)
        refusals = [line for line in err.splitlines() if 'REFUSED' in line]
        self.assertTrue(any(all(s in line for s in says) for line in refusals), f'no refusal says {says}: {err}')
        return refusals


# ---- fence.py ------------------------------------------------------------------------------------------------------

BEFORE = '2026-11-15T23:59:59.999999Z'
JSON = 'application/vnd.pypi.simple.v1+json'


class Index(http.server.ThreadingHTTPServer):
    """Both indexes on loopback: self.pages maps a path to (status, content type, body[, the length it claims]), or to
    None for a server that accepts and never answers."""
    daemon_threads = True

    def __init__(self):
        super().__init__(('127.0.0.1', 0), Handler)
        self.pages, self.seen, self.hang = {}, [], threading.Event()


class Handler(http.server.BaseHTTPRequestHandler):
    def do_GET(self):
        self.server.seen.append(self.path)
        page = self.server.pages.get(self.path, (404, 'text/plain', b'absent'))
        if page is None:
            self.server.hang.wait(30)
            return
        status, kind, body, *claimed = page
        self.send_response(status)
        self.send_header('Content-Type', kind)
        self.send_header('Content-Length', str(*claimed or (len(body),)))
        self.end_headers()
        self.wfile.write(body)

    def log_message(self, *args):
        pass


class FenceCase(Case):
    """Two valid locks, a loopback index that dates each entry, and the wheels they lock."""

    def setUp(self):
        super().setUp()
        self.index = Index()
        thread = threading.Thread(target=self.index.serve_forever, kwargs={'poll_interval': 0.01}, daemon=True)
        thread.start()
        self.addCleanup(thread.join)
        self.addCleanup(self.index.server_close)
        self.addCleanup(self.index.shutdown)
        self.addCleanup(self.index.hang.set)
        base = f'http://127.0.0.1:{self.index.server_address[1]}'
        for name, value in (('PYPI', base + '/simple/'), ('TORCH_INDEX', base + '/whl/cpu/')):
            patch = mock.patch.object(fence, name, value)
            patch.start()
            self.addCleanup(patch.stop)

        self.wheels = {}  # file name: bytes
        self.pypi = [self.entry(s) for s in ('pip==26.3', 'Some.Thing_else==1.0+local', 'numpy==2.5.4')]
        self.torch = [self.entry(s) for s in fence.TORCH_LOCK]
        self.files = {}  # PEP 503 name: the files its index lists
        for spec, sha256 in self.pypi + self.torch:
            key = re.sub('[-_.]+', '-', spec.partition('==')[0]).lower()
            self.files[key] = [{'filename': f'{key}-0.1.tar.gz', 'hashes': {'sha256': 'f' * 64}, 'upload-time': None},
                               {'filename': f'{spec}.whl', 'hashes': {'sha256': sha256}, 'upload-time': BEFORE}]
        self.serve()

    def entry(self, spec):
        self.wheels[spec + '.whl'] = spec.encode()
        return spec, hashlib.sha256(spec.encode()).hexdigest()

    def serve(self):
        for key, files in self.files.items():
            if key == 'torch':
                rows = ''.join('<a href="{}"{}>{}</a><br>\n'.format(
                    html.escape(f'https://host.invalid/whl/{f["filename"]}#sha256={f["hashes"].get("sha256")}'),
                    f' data-upload-time="{f["upload-time"]}"' if f['upload-time'] else '', f['filename']) for f in files)
                page = (200, 'text/html', f'<!DOCTYPE html><html><body>{rows}</body></html>'.encode())
                self.index.pages['/whl/cpu/torch/'] = page
            else:
                body = json.dumps({'meta': {'api-version': '1.4'}, 'name': key, 'files': files}).encode()
                self.index.pages[f'/simple/{key}/'] = (200, JSON, body)

    @staticmethod
    def lines(entries):
        return b''.join(f'{spec} --hash=sha256:{sha256}\n'.encode() for spec, sha256 in entries)

    def locks(self, pypi=None, torch=None):
        return (self.write('requirements.lock', self.lines(self.pypi) if pypi is None else pypi),
                self.write('requirements-torch.lock', self.lines(self.torch) if torch is None else torch))

    def wheel_dir(self):
        os.mkdir(self.path('wheels'))
        for name, data in self.wheels.items():
            self.write(os.path.join('wheels', name), data)
        return self.path('wheels')


class FenceAccepts(FenceCase):
    def test_two_valid_locks(self):
        status, out, err = run(fence, *self.locks())
        self.assertEqual((status, err), (0, ''))
        for spec, _ in self.pypi + self.torch:
            self.assertIn(f'{BEFORE}  {spec}  ', out)
        self.assertIn('entries: 3 + 10; dated before 2026-11-16T00:00:00+00:00: 13', out)
        self.assertEqual(len(self.index.seen), 13)

    def test_the_wheels_of_the_locks(self):
        status, out, err = run(fence, '--wheels', self.wheel_dir(), *self.locks())
        self.assertEqual((status, err), (0, ''))
        self.assertIn('13 files, exactly the 13 locked', out)
        self.assertEqual(self.index.seen, [])

    def test_the_committed_locks_are_in_the_one_byte_form(self):
        pypi, torch = fence.read_locks(os.path.join(HERE, 'requirements.lock'), os.path.join(HERE, 'requirements-torch.lock'))
        self.assertEqual(len(torch), 10)
        self.assertIn('pip==26.3', [str(e) for e in pypi])


class FenceRefusesALookup(FenceCase):
    """Each case on PyPI's page of numpy and, where it applies, on the PyTorch index's page of torch."""
    PYPI, TORCH = ('numpy', '/simple/numpy/', 'numpy==2.5.4'), ('torch', '/whl/cpu/torch/', 'torch==2.14.1+cpu')

    def each(self, change, *says, on=(PYPI, TORCH)):
        for key, page, spec in on:
            with self.subTest(index=page):
                held = dict(self.index.pages), json.loads(json.dumps(self.files))
                change(key, page)
                self.index.seen.clear()
                refusals = self.refuses(fence, self.locks(), spec, page, *says)
                self.assertEqual(len(refusals), 1, refusals)
                self.assertEqual(len(self.index.seen), 13, 'one refused lookup stopped the others')
                self.index.pages, self.files = held

    def edit(self, **fields):
        def change(key, page):
            self.files[key][1].update(fields)
            self.serve()
        return change

    def page(self, *answer):
        return lambda key, page: self.index.pages.update({page: answer})

    def test_404(self):
        self.each(lambda key, page: self.index.pages.pop(page), 'answered 404')

    def test_a_redirect(self):
        self.each(self.page(302, 'text/html', b''), 'answered 302')

    def test_a_success_that_is_not_200(self):
        self.each(lambda key, page: self.index.pages.update({page: (203, *self.index.pages[page][1:])}), 'answered 203')

    def test_a_closed_port(self):
        with socket.socket() as s:
            s.bind(('127.0.0.1', 0))
            closed = f'http://127.0.0.1:{s.getsockname()[1]}/'
        for index, spec in (('PYPI', 'numpy==2.5.4'), ('TORCH_INDEX', 'torch==2.14.1+cpu')):
            with self.subTest(index=index), mock.patch.object(fence, index, closed):
                self.refuses(fence, self.locks(), spec, closed, 'the lookup failed', 'refused')

    def test_a_server_that_never_answers(self):
        with mock.patch.object(fence, 'TIMEOUT', 0.2):
            self.each(lambda key, page: self.index.pages.update({page: None}), 'timed out after 0.2 s')

    def test_a_body_cut_short(self):
        def change(key, page):
            self.index.pages[page] += (100000,)
        self.each(change, 'the lookup failed', 'IncompleteRead')

    def test_the_other_format(self):
        self.each(self.page(200, 'text/html', b'<a href="x">x</a>'), 'answered text/html, not ' + JSON, on=[self.PYPI])
        self.each(self.page(200, JSON, b'{"files": []}'), f'answered {JSON}, not text/html', on=[self.TORCH])

    def test_a_body_that_is_not_the_stated_format(self):
        for body in (b'<a href="x">x</a>', b'[]', b'{}', b'{"files": [{}]}', b'{"files": 3}'):
            with self.subTest(body=body):
                self.each(self.page(200, JSON, body), 'the body is not the simple index JSON', on=[self.PYPI])
        self.each(self.page(200, JSON, b'\xff'), 'the body is not UTF-8', on=[self.PYPI])
        self.each(self.page(200, 'text/html', b'\xff'), 'the body is not UTF-8', on=[self.TORCH])

    def test_an_empty_file_list(self):
        self.each(self.page(200, JSON, b'{"files": []}'), 'lists no file at all', on=[self.PYPI])
        self.each(self.page(200, 'text/html', b'{"files": []}'), 'lists no file at all', on=[self.TORCH])

    def test_a_pypi_file_without_a_sha256(self):
        def change(key, page):
            self.files[key][0]['hashes'] = {'md5': '0' * 32}
            self.serve()
        self.each(change, 'lists numpy-0.1.tar.gz without a sha256', on=[self.PYPI])

    def test_the_locked_sha256_absent(self):
        self.each(self.edit(hashes={'sha256': 'e' * 64}), 'lists no file with sha256')

    def test_the_locked_sha256_twice(self):
        def change(key, page):
            self.files[key].append(dict(self.files[key][1], filename='again.whl'))
            self.serve()
        self.each(change, '2 times')

    def test_no_upload_time(self):
        self.each(self.edit(**{'upload-time': None}), 'states no upload time for')

    def test_an_upload_time_that_does_not_parse(self):
        self.each(self.edit(**{'upload-time': 'last week'}), 'does not parse', 'last week')

    def test_an_upload_time_that_is_no_string(self):
        self.each(self.edit(**{'upload-time': 1763164800}), 'does not parse', on=[self.PYPI])

    def test_an_upload_time_without_a_zone(self):
        self.each(self.edit(**{'upload-time': '2026-01-01T00:00:00'}), 'has no zone')

    def test_an_upload_at_the_cutoff(self):
        self.each(self.edit(**{'upload-time': '2026-11-16T00:00:00Z'}), 'was uploaded 2026-11-16T00:00:00Z, not before')

    def test_an_upload_after_the_cutoff(self):
        self.each(self.edit(**{'upload-time': '2026-11-16T01:00:00+00:30'}), 'was uploaded 2026-11-16T01', 'not before')

    def test_every_string_of_an_index_is_printed_inert(self):
        for files, status in (({}, 0), ({'upload-time': None}, 1), ({'upload-time': '2027-01-01T00:00:00Z'}, 1)):
            for key, page, _ in (self.PYPI, self.TORCH):
                with self.subTest(index=page, files=files):
                    held = json.loads(json.dumps(self.files))
                    self.edit(filename=HOSTILE.replace('#', '&#35;') if key == 'torch' else HOSTILE, **files)(key, page)
                    got, out, err = run(fence, *self.locks())
                    self.assertEqual(got, status, err)
                    self.assertEqual((len(out.splitlines()), len(err.splitlines())), (14 - status, status))
                    self.inert(out + err)
                    self.files = held
        self.serve()
        self.index.pages['/simple/numpy/'] = (200, '##[error]x/y', b'')
        self.inert(run(fence, *self.locks())[2])

    def test_no_entry_at_all(self):
        with mock.patch.object(fence, 'read_locks', return_value=([], [])):
            self.refuses(fence, self.locks(), 'the entries and the dates differ in number')

    def test_every_refused_entry_is_named(self):
        for key, page, _ in (self.PYPI, self.TORCH):
            self.index.pages.pop(page)
        self.assertEqual(len(self.refuses(fence, self.locks(), '404')), 2)


class FenceRefusesALock(FenceCase):
    """Refused before any request."""

    def refuses_unasked(self, locks, *says):
        for argv in (locks, ('--wheels', self.dir, *locks)):
            self.refuses(fence, argv, *says)
        self.assertEqual(self.index.seen, [])

    def test_an_entry_that_is_not_the_torch_locks(self):
        locks = self.locks(torch=self.lines(self.torch + [self.entry('colorama==0.4.6')]))
        self.refuses_unasked(locks, 'requirements-torch.lock', 'colorama==0.4.6', 'is not one of the entries')

    def test_another_version_in_the_torch_lock(self):
        torch = [self.entry('sympy==1.15.0') if s.startswith('sympy==') else (s, h) for s, h in self.torch]
        self.refuses_unasked(self.locks(torch=self.lines(torch)), 'sympy==1.15.0', 'is not one of the entries')

    def test_an_entry_missing_from_the_torch_lock(self):
        torch = [e for e in self.torch if not e[0].startswith('mpmath==')]
        self.refuses_unasked(self.locks(torch=self.lines(torch)), 'requirements-torch.lock', 'mpmath==1.3.0 is missing')

    def test_a_torch_lock_entry_in_the_other_lock(self):
        torch = [e for e in self.torch if not e[0].startswith('Jinja2==')]
        locks = self.locks(self.lines(self.pypi + [self.entry('jinja2==3.1.6')]), self.lines(torch))
        self.refuses_unasked(locks, 'requirements.lock', 'jinja2==3.1.6 belongs to the torch lock')

    def test_a_name_twice_in_two_spellings(self):
        locks = self.locks(self.lines(self.pypi + [self.entry('some-thing.else==2.0')]))
        self.refuses_unasked(locks, 'some-thing.else==2.0 repeats Some.Thing_else==1.0+local')
        locks = self.locks(self.lines(self.pypi + [self.entry('typing-extensions==4.12.2')]))
        self.refuses_unasked(locks, 'typing_extensions==4.12.2 repeats typing-extensions==4.12.2')

    def test_the_byte_form(self):
        good, sha = self.lines(self.pypi), ' --hash=sha256:' + 'a' * 64
        last = len(self.pypi) + 1
        for what, text, line in (
                ('a second hash', f'a==1{sha}{sha}\n', last),
                ('a url', f'a @ https://host.invalid/a.whl{sha}\n', last),
                ('an included file', '-r other.txt\n', last),
                ('a second index', '--extra-index-url https://host.invalid/\n', last),
                ('an option shaped as an entry', f'--index-url==x{sha}\n', last),
                ('an environment marker', f'a==1 ; python_version > "3"{sha}\n', last),
                ('an extra', f'a[b]==1{sha}\n', last),
                ('no hash', 'a==1\n', last),
                ('an upper-case hash', f'a==1 --hash=sha256:{"A" * 64}\n', last),
                ('a short hash', f'a==1 --hash=sha256:{"a" * 63}\n', last),
                ('no version', f'a=={sha}\n', last),
                ('an arbitrary equality', f'a===1{sha}\n', last),
                ('a name ending in a dot', f'a.=={1}{sha}\n', last),
                ('two spaces', f'a==1 {sha}\n', last),
                ('a blank line', '\n', last),
                ('a comment', '# note\n', last),
                ('a comment ending in a backslash, before an entry', f'# note \\\na==1{sha}\n', last),
                ('a comment holding a form feed', f'# note\x0ca==1{sha}\n', last),
                ('a variable', f'a==${{V}}{sha}\n', last),
                ('a missing last LF', f'a==1{sha}', last)):
            with self.subTest(what):
                locks = self.locks(good + text.encode())
                self.refuses_unasked(locks, f'requirements.lock:{line}:', 'LF' if 'LF' in what else 'not `<name>==')
        for what, data in (('a coding line', b'# coding: utf-7\n' + good), ('a byte-order mark', b'\xef\xbb\xbf' + good),
                           ('CRLF line ends', good.replace(b'\n', b'\r\n')), ('a byte above ASCII', b'\xe9' + good)):
            with self.subTest(what):
                self.refuses_unasked(self.locks(data), 'requirements.lock:1:', 'not `<name>==')
        with self.subTest('the torch lock'):
            self.refuses_unasked(self.locks(torch=self.lines(self.torch) + b'\n'), 'requirements-torch.lock:11:')

    def test_an_empty_lock(self):
        self.refuses_unasked(self.locks(pypi=b''), 'requirements.lock', 'the lock is empty')
        self.refuses_unasked(self.locks(torch=b''), 'requirements-torch.lock', 'the lock is empty')


class FenceRefusesTheWheels(FenceCase):
    def refuses_wheels(self, *says):
        self.refuses(fence, ('--wheels', self.path('wheels'), *self.locks()), *says)

    def test_a_file_added(self):
        self.wheel_dir()
        self.write('wheels/extra.whl', b'extra')
        self.refuses_wheels('extra.whl', 'is in neither lock')

    def test_a_file_twice(self):
        self.wheel_dir()
        self.write('wheels/again.whl', b'pip==26.3')
        self.refuses_wheels('pip==26.3.whl', 'the same bytes as', 'again.whl')

    def test_a_file_removed(self):
        self.wheel_dir()
        os.remove(self.path('wheels', 'numpy==2.5.4.whl'))
        self.refuses_wheels('no file has the sha256 of numpy==2.5.4')

    def test_a_byte_changed(self):
        self.wheel_dir()
        self.write('wheels/numpy==2.5.4.whl', b'numpy==2.5.5')
        self.refuses_wheels('numpy==2.5.4.whl', 'is in neither lock')

    def test_a_symlink_to_the_wheel(self):
        self.wheel_dir()
        os.rename(self.path('wheels', 'numpy==2.5.4.whl'), self.path('numpy.whl'))
        os.symlink(self.path('numpy.whl'), self.path('wheels', 'numpy==2.5.4.whl'))
        self.refuses_wheels('numpy==2.5.4.whl', 'not a regular file')

    def test_a_subdirectory(self):
        self.wheel_dir()
        os.mkdir(self.path('wheels', 'sub'))
        self.refuses_wheels('sub', 'not a regular file')

    def test_no_directory(self):
        self.refuses_wheels('wheels', 'FileNotFoundError')


# ---- tally.py ------------------------------------------------------------------------------------------------------

class TallyCase(Case):
    def setUp(self):
        super().setUp()
        self.rows = array.array('f', tally.reference(REFERENCE))
        self.record = {'model_bytes': 1, 'verifying_load': True, 'no_outside_data': True, 'signatures': [
            {'key': f'L{L}', 'length': L, 'plan': {'nodes': 9, 'delegate_nodes': 1, 'outside': ['GATHER']}}
            for L in range(64, 513, 64)]}

    def leg(self):
        self.write('result.json', json.dumps(self.record).encode())
        self.vectors(self.rows.tobytes())
        return ('fidelity', REFERENCE, self.path('result.json'), self.path('vectors'))

    def vectors(self, data):
        return self.write('vectors', data)

    def turn(self, text, cosine):
        """Replace a text's vector with one at this cosine to the reference."""
        v = self.rows[text * tally.DIM:(text + 1) * tally.DIM]
        i, j = sorted(range(tally.DIM), key=lambda k: -abs(v[k]))[:2]
        u = [0.0] * tally.DIM  # a unit vector orthogonal to v
        n = math.hypot(v[i], v[j])
        u[i], u[j] = v[j] / n, -v[i] / n
        s = math.sqrt(1 - cosine * cosine)
        for k in range(tally.DIM):
            self.rows[text * tally.DIM + k] = cosine * v[k] + s * u[k]


class TallyAccepts(TallyCase):
    def test_the_reference_itself(self):
        status, out, err = run(tally, *self.leg())
        self.assertEqual((status, err), (0, ''))
        self.assertIn('mean 1.000000 (bar 0.999), min 1.000000 (bar 0.995)', out)
        self.assertEqual(out.count('outside it: "GATHER"'), 8)

    def test_the_ids_of_the_reference_texts(self):
        tokens = os.path.join(os.path.dirname(REFERENCE), 'hf_tokens_400.json')
        self.assertEqual(run(tally, 'ids', tokens, self.path('ids')), (0, '', ''))
        with open(self.path('ids'), encoding='ascii') as f:
            got = [[int(x) for x in line.split(' ')] for line in f]
        with open(tokens, encoding='utf-8') as f:
            self.assertEqual(got, json.load(f)['speed'])


class TallyRefuses(TallyCase):
    def test_a_signature_key_that_is_not_the_one_expected(self):
        for i, key in ((0, HOSTILE), (3, 'L257'), (3, 'L64'), (3, 'L256 '), (3, ['L256']), (3, None)):
            with self.subTest(key=key):
                self.record['signatures'][i]['key'] = key
                for line in self.refuses(tally, self.leg(), f'signature {i} is named ', f', want L{64 * (i + 1)}'):
                    self.inert(line)
                self.assertEqual(len(run(tally, *self.leg())[2].splitlines()), 1)
                self.record['signatures'][i]['key'] = f'L{64 * (i + 1)}'

    def test_every_other_string_of_the_record_is_printed_inert(self):
        self.record['signatures'][0] = {'key': 'L64', 'length': HOSTILE, 'plan': {
            'nodes': HOSTILE, 'delegate_nodes': HOSTILE, 'outside': [HOSTILE, 'GATHER']}}
        status, out, err = run(tally, *self.leg())
        self.assertEqual((status, err), (0, ''))
        self.assertEqual(len(out.splitlines()), 9)  # one per signature, and the fidelity
        self.inert(out)
        self.record['verifying_load'] = HOSTILE
        self.refuses(tally, self.leg(), 'verifying_load is ', 'did not pass')
        err = run(tally, *self.leg())[2]
        self.assertEqual(len(err.splitlines()), 1)
        self.inert(err)

    def test_no_record(self):
        argv = self.leg()
        os.remove(self.path('result.json'))
        self.refuses(tally, argv, 'result.json', 'No such file')

    def test_a_record_that_is_not_json(self):
        argv = self.leg()
        self.write('result.json', b'{"verifying_load": true')
        self.refuses(tally, argv, 'result.json', 'not JSON')
        self.write('result.json', b'[]')
        self.refuses(tally, argv, 'result.json', 'not a record')

    def test_seven_signatures_and_nine(self):
        nine = self.record['signatures'] + [self.record['signatures'][0]]
        for sigs, says in ((nine[:7], '7 signatures, want 8'), (nine, '9 signatures, want 8'), (None, 'no signatures')):
            self.record['signatures'] = sigs
            self.refuses(tally, self.leg(), 'result.json', says)

    def test_a_signature_without_a_plan(self):
        for plan in (None, {}, {'delegate_nodes': 1}, {'outside': []}):
            with self.subTest(plan=plan):
                self.record['signatures'][3]['plan'] = plan
                self.refuses(tally, self.leg(), 'signature 3 has no plan')
        del self.record['signatures'][3]['plan']
        self.refuses(tally, self.leg(), 'signature 3 has no plan')

    def test_the_probes_checks_false_and_absent(self):
        for field, what in (('verifying_load', 'the verifying load'), ('no_outside_data', 'the outside-data check')):
            for value in (False, None, 1, 'true'):
                with self.subTest(field=field, value=value):
                    self.record[field] = value
                    self.refuses(tally, self.leg(), f'{field} is {json.dumps(value)}', f'{what} did not pass')
            del self.record[field]
            self.refuses(tally, self.leg(), f'no {field}', f'{what} was not recorded')
            self.record[field] = True

    def test_no_vectors(self):
        argv = self.leg()
        os.remove(self.path('vectors'))
        self.refuses(tally, argv, 'vectors', 'No such file')

    def test_a_vectors_file_a_float_short_and_a_float_long(self):
        argv, data = self.leg(), self.rows.tobytes()
        self.vectors(data[:-4])
        self.refuses(tally, argv, 'vectors', '460796 bytes', '= 460800')
        self.vectors(data + bytes(4))
        self.refuses(tally, argv, 'vectors', '460804 bytes', '= 460800')

    def test_a_mean_under_its_bar(self):
        for i in range(tally.TEXTS):
            self.turn(i, 0.9985)
        self.refuses(tally, self.leg(), 'the mean cosine 0.998500 is under 0.999')

    def test_a_minimum_under_its_bar(self):
        self.turn(7, 0.994)
        self.refuses(tally, self.leg(), 'the minimum cosine 0.994000 is under 0.995')

    def test_a_vector_that_is_not_finite(self):
        for x in (math.nan, math.inf):
            with self.subTest(x=x):
                self.rows[5 * tally.DIM + 3] = x
                self.refuses(tally, self.leg(), 'text 5, dimension 3 is', str(x))

    def test_a_vector_of_zeros(self):
        self.rows[9 * tally.DIM:10 * tally.DIM] = array.array('f', bytes(tally.DIM * 4))
        self.refuses(tally, self.leg(), 'the cosine of text 9 is not finite')

    def test_another_reference(self):
        argv = self.leg()
        with open(REFERENCE, 'rb') as f:
            data = f.read()
        for bad, says in ((b'x' + data[1:], 'not a version 1 .npy file'), (data[:-4], '460796 bytes')):
            self.refuses(tally, ('fidelity', self.write('ref.npy', bad), *argv[2:]), 'ref.npy', says)

    def test_tokens_that_are_not_the_300_texts(self):
        for rows in ([[101, 102]] * 299, [[101, 102]] * 299 + [[]]):
            tokens = self.write('tokens.json', json.dumps({'speed': rows}).encode())
            self.refuses(tally, ('ids', tokens, self.path('ids')), 'tokens.json', 'does not hold 300 texts')

    def test_an_interpreter_below_3_10(self):
        argv = self.leg()
        with mock.patch.object(tally.sys, 'version_info', (3, 9, 18, 'final', 0)):
            self.refuses(tally, argv, 'Python 3.9 is below 3.10')


# ---- models.sh -----------------------------------------------------------------------------------------------------

# Docker as `collect` uses it: it records each call, $STUB/alive is the container, and $STUB/<verb>-fails breaks a verb.
DOCKER = """#!/bin/sh
echo "$*" >> "$STUB/calls"
[ ! -e "$STUB/$1-fails" ] || exit 1
case "$1" in
  ps) if [ -e "$STUB/alive" ]; then echo feov-embed-convert; fi; echo feov-embed-convert-2 ;;
  rm) rm -f "$STUB/alive" ;;
esac
"""


class ModelsCase(Case):
    def models(self, *argv):
        env = {**os.environ, 'STUB': self.dir, 'PATH': self.path('bin') + os.pathsep + os.environ['PATH']}
        return subprocess.run(['bash', os.path.join(HERE, 'models.sh'), *argv], env=env, capture_output=True, text=True)

    def stub(self, name, text):
        os.makedirs(self.path('bin'), exist_ok=True)
        os.chmod(self.write(os.path.join('bin', name), text.encode()), 0o755)


class Collect(ModelsCase):
    def setUp(self):
        super().setUp()
        self.stub('docker', DOCKER)
        with open(os.path.join(HERE, 'models.sh'), encoding='utf-8') as f:
            self.fixtures = re.search(r'^FIXTURES=\((.*?)\)', f.read(), re.S | re.M)[1].split()
        os.makedirs(self.path('out', 'refused'))
        os.makedirs(self.path('out', 'logs'))
        for name in ['gte-small.int8.tflite', 'logs/convert.txt'] + [f'refused/{f}.tflite' for f in self.fixtures]:
            self.write(os.path.join('out', name), b'x')

    def collect(self):
        return self.models('collect', self.path('out'), self.path('to'))

    def calls(self):
        with open(self.path('calls'), encoding='utf-8') as f:
            return [line.split()[0] for line in f]

    def test_the_container_is_removed_and_then_the_files_are_taken(self):
        self.write('alive', b'')
        got = self.collect()
        self.assertEqual(got.returncode, 0, got.stderr)
        self.assertEqual(self.calls(), ['ps', 'rm', 'ps'])
        self.assertTrue(os.path.isfile(self.path('to', 'model', 'gte-small.int8.tflite')))

    def test_no_container(self):
        got = self.collect()
        self.assertEqual((got.returncode, got.stderr), (0, ''))
        self.assertEqual(self.calls(), ['ps', 'ps'])

    def test_a_container_that_outlives_its_removal(self):
        self.write('alive', b'')
        self.write('rm-fails', b'')
        got = self.collect()
        self.assertEqual(got.returncode, 1)
        self.assertIn('the container feov-embed-convert still exists', got.stderr)
        self.assertFalse(os.path.exists(self.path('to')))

    def test_docker_that_cannot_say(self):
        self.write('ps-fails', b'')
        got = self.collect()
        self.assertEqual(got.returncode, 1)
        self.assertIn('docker cannot list its containers', got.stderr)
        self.assertFalse(os.path.exists(self.path('to')))

    def test_a_symlink(self):
        os.remove(self.path('out', 'gte-small.int8.tflite'))
        os.symlink(self.write('elsewhere', b'x'), self.path('out', 'gte-small.int8.tflite'))
        got = self.collect()
        self.assertEqual(got.returncode, 1)
        self.assertIn('gte-small.int8.tflite is not a regular file', got.stderr)


class Hashes(ModelsCase):
    def test_a_file(self):
        got = self.models('sha256', self.write('f', b'x'))
        self.assertEqual((got.returncode, got.stdout), (0, hashlib.sha256(b'x').hexdigest() + '\n'))

    def test_a_file_that_is_absent(self):
        got = self.models('sha256', self.path('none'))
        self.assertEqual((got.returncode, got.stdout), (1, ''))

    def test_a_sha256sum_that_fails_or_prints_no_sha256(self):
        for text in ('echo ' + 'a' * 64 + '; exit 1', 'exit 0', 'echo x', 'echo ' + 'A' * 64):
            with self.subTest(text=text):
                self.stub('sha256sum', f'#!/bin/sh\n{text}\n')
                got = self.models('sha256', self.write('f', b'x'))
                self.assertEqual((got.returncode, got.stdout), (1, ''))

    def test_two_that_are_the_same_and_two_that_differ(self):
        a, b = 'a' * 64, 'b' * 64
        for other, says in ((a, 'byte-identical'), (b, 'DIFFERENT')):
            got = self.models('same', a, other)
            self.assertEqual(got.returncode, 0, got.stderr)
            self.assertIn(says, got.stdout)

    def test_a_value_that_is_not_a_sha256(self):
        a = 'a' * 64
        for pair in (('', ''), (a, ''), ('', a), ('A' * 64, 'A' * 64), (a[1:], a[1:]), (a + 'a', a + 'a'),
                     (a + '\n', a + '\n'), ('x' * 64, 'x' * 64)):
            with self.subTest(pair=pair):
                got = self.models('same', *pair)
                self.assertEqual((got.returncode, got.stdout), (1, ''))
                self.assertIn('not two sha256', got.stderr)


class Show(ModelsCase):
    def test_untrusted_text_is_prefixed_between_the_stop_and_its_token(self):
        got = self.models('show', self.write('f', HOSTILE.encode() + b'\n  ::error::x\n::add-mask::y'))
        self.assertEqual(got.returncode, 0, got.stderr)
        lines = got.stdout.split('\n')
        token = re.fullmatch('::stop-commands::([0-9a-f]{32})', lines[0])[1]
        self.assertEqual(lines[-2:], [f'::{token}::', ''])
        for line in lines[1:-2]:
            self.assertTrue(line == '' or line.startswith('| '), line)
        self.assertIn('| ::add-mask::y', lines)
        self.assertNotIn('\r', got.stdout)


# ---- probe.cpp -----------------------------------------------------------------------------------------------------

# As much of LiteRT as probe.cpp and the helper's signatures.h name, for a model of one signature. The model file's first letter says what it does:
# E fails the verifying load through the error reporter, I has one input, P runs. The rest of it is the model's string.
ENGINE = r"""
#pragma once
#include <cstdarg>
#include <cstddef>
#include <cstdint>
#include <cstdio>
#include <map>
#include <memory>
#include <string>
#include <utility>
#include <vector>
enum TfLiteStatus { kTfLiteOk, kTfLiteError };
enum TfLiteType { kTfLiteFloat32 = 1, kTfLiteInt32 = 2, kTfLiteInt64 = 4 };
struct TfLiteIntArray { int size; int data[3]; };
struct TfLiteTensor {
  TfLiteType type;
  union { char* raw; float* f; int32_t* i32; int64_t* i64; } data;
  TfLiteIntArray* dims;
  size_t bytes;
};
struct TfLiteNode {};
struct TfLiteRegistration { const char* custom_name; int builtin_code; };
inline const char* TfLiteTypeGetName(TfLiteType) { return "TYPE"; }
namespace tflite {
enum BuiltinOperator {
  BuiltinOperator_FULLY_CONNECTED, BuiltinOperator_BATCH_MATMUL, BuiltinOperator_QUANTIZE, BuiltinOperator_DEQUANTIZE,
  BuiltinOperator_CUSTOM, BuiltinOperator_DELEGATE
};
inline const char* EnumNameBuiltinOperator(BuiltinOperator) { return "BUILTIN"; }
inline std::string text;
struct ErrorReporter {
  virtual ~ErrorReporter() = default;
  virtual int Report(const char* format, va_list args) = 0;
  int Say(const char* format, ...) {
    va_list args;
    va_start(args, format);
    const int n = Report(format, args);
    va_end(args);
    return n;
  }
};
template <class T> struct Vector : std::vector<T> { const T* Get(size_t i) const { return &(*this)[i]; } };
struct Buffer { int offset() const { return 0; } };
struct Operator { int large_custom_options_offset() const { return 0; } };
struct Tensor { int external_buffer() const { return 0; } };
struct SubGraph {
  const Vector<Operator>* operators() const { return nullptr; }
  const Vector<Tensor>* tensors() const { return nullptr; }
};
struct Model {
  Vector<SubGraph> graphs;
  Model() { graphs.resize(1); }
  const Vector<SubGraph>* subgraphs() const { return &graphs; }
  const Vector<Buffer>* buffers() const { return nullptr; }
};
struct FlatBufferModel {
  Model model;
  static std::unique_ptr<FlatBufferModel> VerifyAndBuildFromBuffer(const char* b, size_t n, void*, ErrorReporter* e) {
    text.assign(b, n);
    if (text[0] != 'E') return std::make_unique<FlatBufferModel>();
    e->Say("%s", text.c_str() + 1);
    return nullptr;
  }
  const Model* GetModel() const { return &model; }
};
inline std::vector<char> store(512 * 384 * 4);
inline TfLiteIntArray two{2, {1, 512}}, three{3, {1, 512, 384}};
inline TfLiteTensor in{kTfLiteInt32, {store.data()}, &two, 512 * 4}, out{kTfLiteFloat32, {store.data()}, &three, 512 * 384 * 4};
struct Subgraph {
  std::vector<int> plan{0};
  std::pair<TfLiteNode, TfLiteRegistration> node{{}, {text.c_str() + 1, BuiltinOperator_CUSTOM}};
  size_t tensors_size() const { return 2; }
  const TfLiteTensor* tensor(int i) const { return i ? &out : &in; }
  size_t nodes_size() const { return 1; }
  const std::vector<int>& execution_plan() const { return plan; }
  const std::pair<TfLiteNode, TfLiteRegistration>* node_and_registration(int) const { return &node; }
};
struct SignatureRunner {
  TfLiteStatus AllocateTensors() { return kTfLiteOk; }
  TfLiteStatus Invoke() { return kTfLiteOk; }
  TfLiteTensor* input_tensor(const char*) { return &in; }
  const TfLiteTensor* output_tensor(const char*) { return &out; }
};
struct Interpreter {
  std::string key = text.substr(1);
  Subgraph graph;
  SignatureRunner runner;
  std::map<std::string, uint32_t> ins{{"input_ids", 0}}, outs{{"last_hidden_state", 1}};
  Interpreter() { if (text[0] == 'P') ins["attention_mask"] = 0; }
  std::vector<const std::string*> signature_keys() const { return {&key}; }
  int GetSubgraphIndexFromSignature(const char*) const { return 0; }
  size_t subgraphs_size() const { return 1; }
  const Subgraph* subgraph(int) const { return &graph; }
  const std::map<std::string, uint32_t>& signature_inputs(const char*) const { return ins; }
  const std::map<std::string, uint32_t>& signature_outputs(const char*) const { return outs; }
  TfLiteStatus AllocateTensors() { return kTfLiteOk; }
  SignatureRunner* GetSignatureRunner(const char*) { return &runner; }
};
struct OpResolver {};
namespace ops::builtin { struct BuiltinOpResolver : OpResolver {}; }
struct InterpreterBuilder {
  InterpreterBuilder(const FlatBufferModel&, const OpResolver&) {}
  TfLiteStatus SetNumThreads(int) { return kTfLiteOk; }
  TfLiteStatus operator()(std::unique_ptr<Interpreter>* ip) { *ip = std::make_unique<Interpreter>(); return kTfLiteOk; }
};
}
"""


class Probe(Case):
    """probe.cpp itself, with the helper's signatures.h, compiled over ENGINE: what it prints of a model's strings."""

    @classmethod
    def setUpClass(cls):
        cls.built = tempfile.mkdtemp()
        cls.addClassCleanup(shutil.rmtree, cls.built)
        source = os.path.join(HERE, 'probe.cpp')
        headers = set()
        for name in (source, os.path.join(HERE, '..', 'signatures.h')):
            with open(name, encoding='utf-8') as f:
                headers.update(re.findall('#include "(tflite/.*)"', f.read()))
        with open(os.path.join(cls.built, 'engine.h'), 'w', encoding='utf-8') as f:
            f.write(ENGINE)
        for h in headers:
            os.makedirs(os.path.join(cls.built, os.path.dirname(h)), exist_ok=True)
            with open(os.path.join(cls.built, h), 'w', encoding='utf-8') as f:
                f.write('#include "engine.h"\n')
        cls.probe = os.path.join(cls.built, 'probe')
        subprocess.run(['c++', '-std=c++20', '-I', cls.built, '-o', cls.probe, source], check=True)

    def prints(self, kind, status):
        """stderr's lines, every one inert, with result.json inert too and holding the string whole."""
        model = self.write('model', (kind + HOSTILE).encode())
        got = subprocess.run([self.probe, model, self.path('result.json')], input=b'101 102\n', capture_output=True)
        err = got.stderr.decode('utf-8')
        self.assertEqual(got.returncode, status, err)
        self.inert(err)
        with open(self.path('result.json'), encoding='utf-8', newline='') as f:
            text = f.read()
        self.inert(text)
        self.record = json.loads(text)
        return err.splitlines()

    def test_the_engines_error_and_the_refusal_that_repeats_it(self):
        lines = self.prints('E', 1)
        self.assertEqual(len(lines), 2, lines)
        self.assertTrue(lines[0].startswith('tflite: "L64\\u000a::error::forged'), lines[0])
        self.assertTrue(lines[1].startswith('probe: "the verifying load refused the model: L64\\u000a'), lines[1])

    def test_a_refusal_naming_the_signature(self):
        lines = self.prints('I', 1)
        self.assertEqual(len(lines), 1, lines)
        self.assertIn('1 inputs, want 2', lines[0])

    def test_the_plan(self):
        lines = self.prints('P', 0)
        self.assertEqual(len(lines), 2, lines)  # the plan, and the model's size and times
        self.assertEqual(lines[0].count('L64\\u000a::error::forged'), 2, lines[0])  # the key and the op
        # quote() writes each byte of the model's string as one character.
        self.assertEqual(self.record['signatures'][0]['key'].encode('latin1').decode('utf-8'), HOSTILE)


if __name__ == '__main__':
    unittest.main(verbosity=2)
