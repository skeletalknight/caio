"""A phone for the tests: the requests its page sends, the passkey of its owner, and the page itself in a browser."""

import base64
import email.message
import hashlib
import http.client
import http.server
import json
import os
import shutil
import ssl
import subprocess
import threading
import types
import uuid
from urllib.parse import quote

from world import free_port, until


def can_seal():
    """The scripts of the page run in Node.js, which has what they need since version 22."""
    node = shutil.which('node')
    return bool(node) and int(subprocess.run([node, '-p', 'process.versions.node.split(".")[0]'], capture_output=True, text=True).stdout or 0) >= 22


def also_sealed(test):
    """The test runs a second time with a phone that comes through a server which must not be able to read or do anything."""
    test.sealed = True
    return test


class Phone:
    """Uses the page for phones the way its script does."""

    def __new__(cls, w, *args, **web):
        return super().__new__(Sealed if cls is Phone and w.sealed else cls)

    def __init__(self, w, far='hub', port=0, **web):
        self.port = port or free_port()
        self.origin = web.get('url') or f'http://127.0.0.1:{self.port}'
        w.settings(far, web={'listen': f'127.0.0.1:{self.port}', **web})
        r = w.caio('phone', '--json', far=far)
        assert r.returncode == 0, r
        self.code, self.cookie = json.loads(r.stdout)['code'], None

    def another(self):
        """Somebody else with the same link, or another app on the same phone."""
        p = object.__new__(type(self))
        vars(p).update(vars(self))
        p.cookie = p.open = None
        return p

    def raw(self, method, path, body=None, headers=None):
        c = http.client.HTTPConnection('127.0.0.1', self.port, timeout=20)
        h = {'Cookie': self.cookie} if self.cookie else {}
        if method == 'POST':
            h.update({'Content-Type': 'application/json', 'Origin': self.origin})
        c.request(method, path, json.dumps(body) if body is not None else None, {**h, **(headers or {})})
        r = c.getresponse()
        return r.status, r.read().decode(), r

    def bytes(self, path):
        """Fetches something that is no text."""
        c = http.client.HTTPConnection('127.0.0.1', self.port, timeout=30)
        c.request('GET', path, headers={'Cookie': self.cookie})
        r = c.getresponse()
        return r.status, r.read(), r

    def pair(self):
        code, body, r = self.raw('POST', '/api/pair', {'code': self.code, 'name': 'test'})
        assert code == 200, body
        cookie = r.headers.get_all('Set-Cookie')[-1]
        assert 'HttpOnly' in cookie and 'SameSite=Strict' in cookie, cookie
        self.cookie = cookie.split(';')[0]
        return self

    def api(self, path, body=None, expect=200):
        code, text, _ = self.raw('POST' if body is not None else 'GET', path, body)
        assert code == expect, (path, code, text)
        return json.loads(text)

    def sessions(self):
        """What the page gets when it connects."""
        c = http.client.HTTPConnection('127.0.0.1', self.port, timeout=20)
        c.request('GET', '/api/events', headers={'Cookie': self.cookie})
        d = json.loads(c.getresponse().readline().split(b'data: ', 1)[-1] or '{}')
        c.close()
        return d

    def session(self, title, seconds=20):
        until(lambda: any(s['t'] == title for s in self.sessions().get('set', [])), f'{title} is not on the phone', seconds)
        return next(s for s in self.sessions()['set'] if s['t'] == title)

    def act(self, s, expect=200, once=None, **action):
        return self.api('/api/act', {'m': s['m'], 'once': once or str(uuid.uuid4()), 'action': {'host': s['h'], **action}}, expect)

    def screen(self, s):
        return self.api(f'/api/screen?text=1&m={quote(s["m"])}&host={quote(s["h"])}')

    def question(self, s, text):
        """The question that contains this text, once it is drawn."""
        q = {}
        until(lambda: q.update(self.screen(s).get('question') or {}) or text in json.dumps([q.get('text'), q.get('choices')], ensure_ascii=False), lambda: q)
        return q


class Plain(Phone):
    """One that uses the page which a machine provides for itself, whatever the test is about."""


class Sealed(Phone):
    """The same for a machine that phones reach only through a server, called "pass" here."""
    PAGE = 'https://caio.example'

    def __init__(self, w, far='hub', port=0, server='pass', **web):
        self.w, self.far, self.port = w, far, port or free_port()
        if not os.path.exists(f'{w.home}/{server}') and server == 'pass':
            w.add(server)
            w.settings(server, web={'relay': True, 'listen': f'127.0.0.1:{self.port}'})
        before = json.load(open(f'{w.at(far)}/.config/caio/config.json')).get('web') or {}
        w.settings(far, web={**before, 'lock': web.get('lock', 'off')})  # also times too short for the command line
        r = w.caio('phone', server, '--json', '--url', f'https://127.0.0.1:{self.port}', '--page', web.get('page', self.PAGE), far=far)
        assert r.returncode == 0, r
        self.invitation = json.loads(r.stdout)
        self.code, self.cookie, self.open = self.invitation['code'], None, None
        name = hashlib.sha256(b'caio name ' + base64.urlsafe_b64decode(self.invitation['key'])).digest()[:10].hex()
        self.address = f'ws://127.0.0.1:{self.port}/to/{name}'
        self.process = None
        self.connect(self.address)

    def connect(self, address, key=None):
        """Becomes another phone, or the same one on another way."""
        self.process = subprocess.Popen(['node', f'{os.path.dirname(os.path.abspath(__file__))}/sealed.mjs', address, key or self.invitation['key'], self.w.home + '/'], stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        self.count, self.answers, self.news = 0, {}, threading.Condition()

        def listen(process, answers, news):
            for line in process.stdout:
                with news:
                    r = json.loads(line)
                    answers[r['id']] = r
                    news.notify_all()
            with news:
                answers[None] = True
                news.notify_all()
        threading.Thread(target=listen, args=(self.process, self.answers, self.news), daemon=True).start()
        return self

    def another(self):
        return super().another().connect(self.address)

    def ask(self, **request):
        """Returns what the scripts of the page get, or what has gone wrong."""
        with self.news:
            self.count += 1
            at = self.count
        self.process.stdin.write(json.dumps({'id': at, **request}) + '\n')
        self.process.stdin.flush()
        with self.news:
            assert self.news.wait_for(lambda: at in self.answers or None in self.answers, 40), f'no answer to {request}'
            return self.answers.pop(at)

    def raw(self, method, path, body=None, headers=None):
        r = self.ask(path=path, method=method, open=self.open, **({'body': json.dumps(body)} if body is not None else {}), **({'first': True} if path == '/api/events' else {}))
        assert 'ok' in r, (path, r)
        r = r['ok']
        text = r['text'] if 'text' in r else base64.b64decode(r['body']).decode()
        return r['status'], text, r

    def bytes(self, path):
        r = self.ask(path=path, open=self.open)['ok']
        headers = email.message.Message()
        for name, value in r['headers'].items():
            headers[name] = value
        return r['status'], base64.b64decode(r['body']), types.SimpleNamespace(getheader=headers.get, headers=headers)

    def pair(self):
        code, body, _ = self.raw('POST', '/api/pair', {'code': self.code, 'name': 'test'})
        assert code == 200, body
        self.ask(renew=True)
        return self

    def sessions(self):
        return json.loads(self.raw('GET', '/api/events')[1].split('data: ', 1)[-1].split('\n')[0] or '{}')


class Site:
    """The public place that the small page comes from. It knows nothing of caio."""

    def __init__(self, w, cert):
        self.asked, self.files = [], f'{w.home}/site/caio'
        assert w.caio('page', self.files).returncode == 0
        site = self

        class Handler(http.server.SimpleHTTPRequestHandler):
            extensions_map = {**http.server.SimpleHTTPRequestHandler.extensions_map, '.webmanifest': 'application/manifest+json'}

            def log_message(self, *_):
                site.asked.append(self.path)
        self.context = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER)
        self.context.load_cert_chain(cert + '.crt', cert + '.key')
        self.handler, self.port = lambda *a: Handler(*a, directory=f'{w.home}/site'), 0
        self.again()
        self.address = f'https://page.example:{self.port}/caio'

    def again(self):
        """Comes back at the same address."""
        self.server = http.server.ThreadingHTTPServer(('127.0.0.1', self.port), self.handler)
        self.port = self.server.server_port
        self.server.socket = self.context.wrap_socket(self.server.socket, server_side=True)
        threading.Thread(target=self.server.serve_forever, daemon=True).start()

    def close(self):
        self.server.shutdown()
        self.server.server_close()


def certificate(w):
    """Files of a certificate that nobody has signed."""
    path = f'{w.home}/page'
    subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2', '-subj', '/CN=caio.example', '-keyout', path + '.key', '-out', path + '.crt'], check=True, stderr=subprocess.DEVNULL)
    return path


def opened_page(w, far='hub', before='', **web):
    """The page in a browser, paired and without a lock. The script before runs earlier than those of the page."""
    port, cert = free_port(), certificate(w)
    if not w.sealed:
        p = Phone(w, far, port=port, url=f'https://caio.example:{port}', cert=cert + '.crt', key=cert + '.key', **{'lock': 'off', **web})
        b = Browser(w, 'caio.example', port)
        b('before', before)
        b.link = f'{b.address}/#pair={p.code}'
        b('open', b.link)
        return b
    b = Browser(w, 'caio.example', port)
    b.site = Site(w, cert)
    b.link = invited(w, far, port, cert, b.site.address, **web)
    b('open', b.link)
    b.wait('才点配对')
    b('tap', '配对')
    return b


def invited(w, far, port, cert, page, **web):
    """Lets a machine be reached through "pass", and returns what the camera of the phone sees."""
    if not os.path.exists(f'{w.home}/pass'):
        w.add('pass')
        w.settings('pass', web={'relay': True, 'listen': f'127.0.0.1:{port}', 'cert': cert + '.crt', 'key': cert + '.key'})
    before = json.load(open(f'{w.at(far)}/.config/caio/config.json')).get('web') or {}
    w.settings(far, web={'lock': 'off', **before, **web})
    r = w.caio('phone', 'pass', '--url', f'https://caio.example:{port}', '--page', page, far=far)
    assert r.returncode == 0, r
    return next(line.strip() for line in r.stdout.split('\n') if '#pair=' in line)


class Passkey:
    """Answers like a phone that has recognised its owner."""

    def __init__(self, w):
        self.file, self.id = f'{w.home}/passkey-{os.urandom(4).hex()}', os.urandom(20)
        subprocess.run(['openssl', 'ecparam', '-name', 'prime256v1', '-genkey', '-noout', '-out', self.file], check=True, stderr=subprocess.DEVNULL)
        self.public = subprocess.run(['openssl', 'ec', '-in', self.file, '-pubout', '-outform', 'DER'], check=True, capture_output=True).stdout

    def answer(self, question, host='caio.example', flags=None, sign=None, id=None, **client):
        create = question['create']
        said = json.dumps({'type': 'webauthn.create' if create else 'webauthn.get', 'challenge': question['challenge'], 'origin': 'https://caio.example', 'crossOrigin': False, **client}).encode()
        auth = hashlib.sha256(host.encode()).digest() + bytes([(0x45 if create else 0x05) if flags is None else flags]) + bytes(4)
        text = lambda b: base64.urlsafe_b64encode(b).decode().rstrip('=')
        out = {'id': text(id or self.id), 'client': text(said)}
        if create:
            x, y = self.public[-64:-32], self.public[-32:]
            auth += bytes(16) + len(self.id).to_bytes(2, 'big') + self.id + b'\xa5\x01\x02\x03\x26\x20\x01\x21\x58\x20' + x + b'\x22\x58\x20' + y
            return {**out, 'auth': text(auth), 'key': text(self.public)}
        signed = subprocess.run(['openssl', 'dgst', '-sha256', '-sign', (sign or self).file], input=auth + hashlib.sha256(said).digest(), check=True, capture_output=True).stdout
        return {**out, 'auth': text(auth), 'signature': text(signed)}


class Browser:
    """The page in Chrome, with a finger and a face; see browser.mjs."""
    CHROME = next((c for c in ('/Applications/Google Chrome.app/Contents/MacOS/Google Chrome', shutil.which('google-chrome'), shutil.which('chromium')) if c and os.path.exists(c)), None)

    def __init__(self, w, name, port, profile='chrome'):
        self.process = subprocess.Popen(['node', os.path.join(os.path.dirname(os.path.abspath(__file__)), 'browser.mjs'), f'{w.home}/{profile}', name, str(port)],
                                        env={**os.environ, 'CHROME': self.CHROME}, stdin=subprocess.PIPE, stdout=subprocess.PIPE, text=True)
        self.address = json.loads(self.process.stdout.readline())['ok']

    def __call__(self, what, value=None):
        self.process.stdin.write(json.dumps([what, value]) + '\n')
        self.process.stdin.flush()
        r = json.loads(self.process.stdout.readline())
        assert 'error' not in r, r
        return r['ok']

    @staticmethod
    def module(name):
        """The expression for a module of the page: another address would load it a second time."""
        return f"import(window.door ? new URL('v/' + localStorage.version + '/{name}.js', document.baseURI) : document.querySelector('script[type=module]').src.replace('app.js', '{name}.js'))"

    def text(self):
        return self('js', "['app', 'entry'].map(id => document.getElementById(id)?.innerText || '').join('')")

    def enter(self, title):
        """Opens a session from the first page."""
        self('js', "[...document.querySelectorAll('.row')].find(r => r.textContent.includes(%s)).click()" % json.dumps(title))

    def leave(self):
        """Goes back to the first page."""
        self('press', '返回')
        until(lambda: self('js', "!!document.querySelector('.view.home')"), 'the list does not come back')

    def box(self, text=None):
        """What stands in the box for a message, after writing something into it."""
        if text is not None:
            self('js', "(() => { const box = document.querySelector('textarea'); box.value = %s; box.dispatchEvent(new Event('input')) })()" % json.dumps(text))
        return self('js', "document.querySelector('textarea')?.value")

    def wait(self, text, seconds=15):
        until(lambda: text in self.text(), lambda: f'no {text!r} on the page: {self.text()}', seconds)

    def close(self):
        self.process.stdin.close()
        self.process.wait(10)
