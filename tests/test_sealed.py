"""Phones that reach a computer through a server which is not trusted. Here the server tries everything it can."""

import base64
import glob
import hashlib
import json
import os
import re
import shutil
import socket
import struct
import subprocess
import sys
import threading
import time
import urllib.error
import urllib.request

from phone import Browser, Passkey, Phone, Plain, Sealed, Site, certificate, invited
from world import A, B, HERE, boxed, free_port, share, until


class Evil:
    """A server that passes phones on like caio, but looks at everything and can change it."""

    def __init__(self, phone):
        self.w, self.name = phone.w, phone.address.rsplit('/', 1)[1]
        self.seen, self.change = [], lambda way, n, record: [record]  # what is passed on instead of a record
        self.listener = socket.create_server(('127.0.0.1', 0))
        self.address = f'ws://127.0.0.1:{self.listener.getsockname()[1]}/to/{self.name}'
        threading.Thread(target=self.serve, daemon=True).start()

    def knock(self):
        """Connects to the computer, as the server can at any time."""
        c = socket.socket(socket.AF_UNIX)
        c.connect(sorted(glob.glob(f'{self.w.home}/pass/.local/state/caio/doors/r/{self.name}/*.sock'))[-1])
        c.settimeout(10)
        return c

    def serve(self):
        while True:
            phone, _ = self.listener.accept()
            threading.Thread(target=self.carry, args=(phone,), daemon=True).start()

    def carry(self, phone):
        head = b''
        while b'\r\n\r\n' not in head:
            head += phone.recv(4096)
        key = next(line.split(b': ')[1] for line in head.split(b'\r\n') if line.lower().startswith(b'sec-websocket-key'))
        accept = base64.b64encode(hashlib.sha1(key + b'258EAFA5-E914-47DA-95CA-C5AB0DC85B11').digest())
        phone.sendall(b'HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: ' + accept + b'\r\n\r\n')
        computer = self.knock()

        def whole(c, n):
            data = b''
            while len(data) < n:
                part = c.recv(n - len(data))
                if not part:
                    raise OSError
                data += part
            return data

        def from_phone():
            kind, size = whole(phone, 2)
            size &= 127
            if size == 126:
                size = struct.unpack('>H', whole(phone, 2))[0]
            mask, data = whole(phone, 4), whole(phone, size)
            if kind & 15 != 2:
                raise OSError
            return bytes(b ^ mask[i % 4] for i, b in enumerate(data))

        def to_phone(record):
            size = bytes([len(record)]) if len(record) < 126 else b'\x7e' + struct.pack('>H', len(record)) if len(record) < 1 << 16 else b'\x7f' + struct.pack('>Q', len(record))
            phone.sendall(b'\x82' + size + record)

        def run(way, take, give):
            try:
                for n in range(1 << 30):
                    record = take()
                    self.seen.append((way, record))
                    for r in self.change(way, n, record):
                        give(r)
            except OSError:
                pass
            for c in (phone, computer):
                try:
                    c.shutdown(socket.SHUT_RDWR)
                except OSError:
                    pass
        threading.Thread(target=run, args=('phone', from_phone, lambda r: computer.sendall(struct.pack('>H', len(r)) + r)), daemon=True).start()
        run('computer', lambda: whole(computer, struct.unpack('>H', whole(computer, 2))[0]), to_phone)


def test_sealed_numbers(w):
    """The page does the same as the published examples of the protocol."""
    r = subprocess.run(['node', f'{HERE}/noise.mjs'], capture_output=True, text=True)
    assert r.stdout == 'ok\n', r


def running(w, title='密室里的标题'):
    """A session on "mac" that a phone uses, which reaches it only through "pass"."""
    boxed(w, 'mac')
    w.history(B, title, far='mac')
    w.settings('mac', name='mac')
    return Phone(w, 'mac')


def opened(p, title='密室里的标题'):
    s = p.session(title)
    s['h'] = p.api('/api/open', {'m': s['m'], 'once': 'o', 'cli': 'claude', 'id': B})['host']
    until(lambda: p.screen(s).get('ready'), 'it does not start', 25)
    return s


def test_relay_sealed_server_learns_nothing(w):
    """The server passes on a whole conversation and sees neither a word of it nor the code of the pairing. It has no way to
    the sessions, and connecting by itself to the computer gives it nothing."""
    p = running(w)
    evil = Evil(p)
    p.connect(evil.address).pair()
    s = opened(p)
    p.act(s, text='一句悄悄话 whisper-4711')
    w.tell(B, 'reply 悄悄的回答 answer-0815', far='mac')
    until(lambda: 'answer-0815' in p.raw('GET', f'/api/timeline?m=&cli=claude&id={B}')[1], 'the answer is not there')
    everything = b''.join(r for _, r in evil.seen)
    assert len(everything) > 2000, 'nothing has come this way'
    for word in ('密室', '悄悄', 'whisper', 'answer', 'claude', '/api', 'POST', '"text"', p.code, str(w.home)):
        assert word.encode() not in everything, f'{word!r} can be read'
    # All it can do is connect. What it knows of the other protocols of caio does not help.
    for hello in (b'{"op":"agent"}\n', b'{"op":"terminal","show":{}}\n', b'\x00\x05hello', b'\x00\xa3\x01' + os.urandom(162), b'\x00\xa3\x02' + os.urandom(162), b'GET / HTTP/1.1\r\n\r\n'):
        c = evil.knock()
        c.sendall(hello)
        c.shutdown(socket.SHUT_WR)
        try:
            assert c.recv(100) == b'', hello
        except ConnectionResetError:
            pass
    there = json.loads(w.caio('ls', '--json', far='pass').stdout)
    assert there['sessions'] == [] and '密室' not in json.dumps(there, ensure_ascii=False), there
    left = subprocess.run(['grep', '-rl', '密室', f'{w.home}/pass'], capture_output=True, text=True).stdout
    assert left == '', f'the server has kept {left}'
    assert not os.path.exists(f'{w.home}/pass/.local/state/caio/links'), 'the computer is shared with the server'


def test_relay_sealed_server_changes_nothing(w):
    """Whatever the server changes, repeats, leaves out or puts in another order ends the connection, and nothing of it is
    carried out. What somebody has recorded is worth nothing later."""
    p = running(w)
    evil = Evil(p)
    p.connect(evil.address).pair()
    s = opened(p)
    evil.seen.clear()
    p.ask(renew=True)
    p.act(s, text='只说一次')
    until(lambda: w.typed(B, far='mac').count('只说一次') == 1, 'it does not arrive')
    recorded = [r for way, r in evil.seen if way == 'phone']
    act = lambda text: p.ask(path='/api/act', method='POST', body=json.dumps({'m': s['m'], 'once': text, 'action': {'host': s['h'], 'text': text}}))

    def spoil(record):
        return bytes([*record[:-20], record[-20] ^ 1, *record[-19:]])
    # The first record is the handshake, the second a message.
    waiting = []
    for name, change in {
        'a changed greeting': lambda way, n, r: [spoil(r)] if way == 'phone' and n == 0 else [r],
        'a changed answer to it': lambda way, n, r: [spoil(r)] if way == 'computer' and n == 0 else [r],
        'a changed message': lambda way, n, r: [spoil(r)] if way == 'phone' and n == 1 else [r],
        'a repeated message': lambda way, n, r: [r, r] if way == 'phone' and n == 1 else [r],
        'a missing message': lambda way, n, r: [] if way == 'phone' and n == 1 else [r],
        'another order': lambda way, n, r: (waiting.append(r) or []) if way == 'phone' and n == 1 else [r, *waiting] if way == 'phone' and n == 2 else [r],
        'an old greeting': lambda way, n, r: [recorded[0]] if way == 'phone' and n == 0 else [r],
        'a changed result': lambda way, n, r: [spoil(r)] if way == 'computer' and n == 1 else [r],
    }.items():
        p.ask(renew=True)
        evil.change = change
        r = act(name)
        assert 'error' in r, (name, r)
        evil.change = lambda way, n, record: [record]
        typed = w.typed(B, far='mac')
        # A repeated or missing end is noticed after the message itself, which was the real one.
        assert name not in typed or name in ('a repeated message', 'a changed result'), (name, typed)
        assert typed.count(name) <= 1, (name, typed)
    # Somebody plays back what the phone has sent before, all of it.
    c = evil.knock()
    for record in recorded:
        try:
            c.sendall(struct.pack('>H', len(record)) + record)
        except OSError:
            break
    time.sleep(1)
    assert w.typed(B, far='mac').count('只说一次') == 1, w.typed(B, far='mac')
    c.close()
    # The phone itself goes on as if nothing had happened.
    p.ask(renew=True)
    p.act(s, text='danach')
    until(lambda: 'danach' in w.typed(B, far='mac'), 'it does not go on')


def test_relay_sealed_strangers(w):
    """A phone that is not paired gets nothing, although it knows the key of the computer. Nobody can pretend to be the
    computer. A phone that is removed is out at once."""
    p = running(w)
    everything = ('/api/events', '/api/settings', '/api/page', '/v/1/app.js', '/api/timeline?m=&cli=claude&id=' + B, '/api/screen?m=&host=x', '/api/search?q=aa', '/api/directories?m=&q=/', '/')
    for path in everything:
        code, body, _ = p.raw('GET', path)
        assert code in (401, 404) and '密室' not in body, (path, code, body)
    assert p.raw('POST', '/api/act', {'m': ''})[0] == 401
    assert p.raw('POST', '/api/pair', {'code': '0' * 32, 'name': 'x'})[0] == 403
    assert 'error' in p.ask(path='/api/pair', method='POST', body='x' * 100000), 'a stranger can fill the memory'
    p.pair()
    p.session('密室里的标题')
    assert p.raw('POST', '/api/pair', {'code': p.code, 'name': 'x'})[0] == 403, 'the code works twice'
    stored = json.load(open(f'{w.home}/mac/.local/state/caio/web-r/devices.json'))
    assert len(stored) == 1 and stored[0]['peer'] and 'hash' not in stored[0], stored
    assert os.stat(f'{w.home}/mac/.local/state/caio/web-r/door.key').st_mode & 0o77 == 0
    # Another phone with everything but the key, which cannot leave the first one.
    first = p.process
    p.connect(p.address)
    assert p.raw('GET', '/api/settings')[0] == 401
    p.process.stdin.close()
    # A computer with another key, to which the server leads the phone.
    w.settings('hub', name='hub')
    false = Sealed(w, 'hub', port=p.port)
    p.connect(false.address)
    r = p.ask(path='/api/settings')
    assert 'error' in r and r['problem'], r  # the phone can tell the user that this is not the computer
    p.process.stdin.close()
    # Back to the first one, which still gets news and is then removed at the computer.
    p.process = first
    q = Phone(w, 'mac', port=p.port).pair()
    q.ask(path='/api/events', keep='news')
    assert '密室' in q.ask(keep='news')['ok']['text']
    own = next(d['id'] for d in q.api('/api/settings')['devices'] if d.get('own'))
    listed = w.caio('phone', 'pass', '--devices', far='mac').stdout
    assert own in listed and 'caio phone pass --remove' in listed, listed
    assert w.caio('phone', '--remove', own, far='mac').returncode == 0
    assert q.raw('GET', '/api/settings')[0] == 401
    until(lambda: 'error' in (r := q.ask(keep='news')) or r['ok']['done'], 'a removed phone still gets news', 5)
    # Strangers on the internet learn only that there is something, and not even that without the name.
    ask = lambda name: json.load(urllib.request.urlopen(f'http://127.0.0.1:{p.port}/to/{name}'))
    assert ask(p.address.rsplit('/', 1)[1]) == {'connected': True}
    for name in ('0' * 20, '..%2f..', 'x'):
        assert ask(name) == {'connected': False}, name
    try:
        urllib.request.urlopen(f'http://127.0.0.1:{p.port}/api/settings')
        raise AssertionError('the server has a page of its own')
    except urllib.error.HTTPError as e:
        assert e.code == 404


def test_relay_sealed_lock(w):
    """The page locks as it does elsewhere. What opens it belongs to one phone and to the address of the page."""
    w.history(A, '锁住的标题', far='mac')
    p = Sealed(w, 'mac', lock='4s', page='https://page.example/caio').pair()
    assert p.invitation['page'] == 'https://page.example/caio'
    assert p.api('/api/lock') == {'locked': True} and p.raw('GET', '/api/events')[0] == 423
    assert p.raw('GET', '/api/page')[0] == 200  # the scripts are no secret
    key, page = Passkey(w), {'host': 'page.example', 'origin': 'https://page.example'}
    q = p.api('/api/challenge', {})
    assert q['create'] and q['rp'] == 'page.example', q
    assert p.raw('POST', '/api/unlock', key.answer(q, host='127.0.0.1', origin=f'https://127.0.0.1:{p.port}'))[0] == 403
    p.open = p.api('/api/unlock', key.answer(p.api('/api/challenge', {}), **page))['open']
    p.session('锁住的标题')
    other = Sealed(w, 'mac', port=p.port, lock='4s', page='https://page.example/caio').pair()
    other.open = p.open
    assert other.raw('GET', '/api/events')[0] == 423
    time.sleep(4.5)
    assert p.raw('GET', '/api/events')[0] == 423
    p.open = p.api('/api/unlock', key.answer(p.api('/api/challenge', {}), **page))['open']
    p.session('锁住的标题')


def test_relay_sealed_breaks(w):
    """The phone finds back after the computer has lost the server, and after either of them has started again. A phone that is
    gone does not keep anything busy."""
    p = running(w).pair()
    p.session('密室里的标题')
    name = p.address.rsplit('/', 1)[1]

    def here():
        try:
            return json.load(urllib.request.urlopen(f'http://127.0.0.1:{p.port}/to/{name}'))['connected']
        except OSError:  # the server itself starts again
            return False
    w.cut_connection('pass')
    until(lambda: not here(), 'the server does not notice')
    assert 'error' in p.ask(path='/api/settings')
    until(here, 'the computer does not come back', 20)
    p.session('密室里的标题')
    open(f'{w.home}/offline-pass', 'w').close()
    w.cut_connection('pass')
    until(lambda: 'No route' in w.caio('doctor', far='mac').stdout, lambda: w.caio('doctor', far='mac').stdout, 20)
    os.remove(f'{w.home}/offline-pass')
    until(here, 'the computer does not come back', 40)
    p.session('密室里的标题')
    # A new program on the computer, and a server that has been started again.
    for far, command in (('mac', 'web'), ('pass', 'web')):
        for pid in subprocess.run(['pgrep', '-f', f'caio {command}$'], capture_output=True, text=True).stdout.split():
            env = subprocess.run(['ps', 'eww', '-p', pid], capture_output=True, text=True).stdout
            if f'HOME={w.home}/{far} ' in env:
                os.kill(int(pid), 9)
    w.cut_connection('pass')
    r = w.caio('phone', '--json', far='mac')
    assert r.returncode == 0, r
    until(here, 'the computer does not come back', 20)
    p.session('密室里的标题')


def test_relay_sealed_command(w):
    """What "caio phone <server>" says, sets and refuses. The server keeps a page of its own and passes phones on as well."""
    port = free_port()
    w.add('pass')
    r = w.caio('phone', 'pass', far='mac')
    assert r.returncode and 'caio phone pass --url https://' in r.stderr and '127.0.0.1:7433' in r.stderr, r
    for wrong in (['--url', 'http://x.example'], ['--url', 'https://x.example/path'], ['--page', 'http://x.example'], ['--page', 'https://x.example/?a'], ['--lock', 'never']):
        assert w.caio('phone', 'pass', *wrong, far='mac').returncode, wrong
    assert 'through' not in open(f'{w.home}/mac/.config/caio/config.json').read()
    w.caio('phone', '--off', far='pass')
    w.settings('pass', web={'relay': True, 'listen': f'127.0.0.1:{port}'})
    said = w.caio('phone', 'pass', '--url', f'https://127.0.0.1:{port}/', far='mac')
    assert said.returncode == 0 and '全程加密' in said.stdout and '还连不到这台电脑' in said.stdout, said
    link = next(line.strip() for line in said.stdout.split('\n') if '#pair=' in line)
    assert link.startswith('https://skeletalknight.github.io/caio/#pair=') and link.endswith(f'.127.0.0.1:{port}'), link
    assert '也由这台服务器提供' not in said.stdout and '共享给' not in said.stdout
    settings = json.load(open(f'{w.home}/mac/.config/caio/config.json'))['web']
    assert settings == {'through': 'pass', 'url': f'https://127.0.0.1:{port}'}, settings
    # The way is remembered.
    again = json.loads(w.caio('phone', '--json', '--page', f'https://127.0.0.1:{port}', far='mac').stdout)
    assert again['through'] == 'pass' and again['code'] not in link and again['key'] in link, again
    assert '也由这台服务器提供' in w.caio('phone', far='mac').stdout
    # It says so if the server can use the sessions anyway.
    w.settings('mac', name='mac')
    said = w.caio('share', 'add', 'pass', far='mac').stdout
    assert '已连接' in said and 'caio share rm pass' in said, said
    said = w.caio('phone', far='mac').stdout
    assert '仍然能操作这里的会话' in said and 'caio share rm pass' in said, said
    doctor = w.caio('doctor', far='mac').stdout
    assert '经 pass' in doctor, doctor
    # Back to a page of its own.
    own = free_port()
    assert w.caio('phone', '--json', '--listen', f'127.0.0.1:{own}', far='mac').returncode == 0
    settings = json.load(open(f'{w.home}/mac/.config/caio/config.json'))['web']
    assert settings == {'listen': f'127.0.0.1:{own}'}, settings
    until(lambda: not glob.glob(f'{w.home}/pass/.local/state/caio/doors/r/*'), 'the door stays open')
    # A server that has a page for itself goes on with it.
    p = Plain(w, 'hub')
    s = Sealed(w, 'mac', port=p.port, server='hub').pair()
    assert [d['own'] for d in s.api('/api/settings')['devices']] == [True]
    assert p.pair().raw('GET', '/api/settings')[0] == 200
    files = f'{w.home}/files'
    assert w.caio('page', files).returncode == 0
    assert {'index.html', 'door.js', 'sw.js', 'icon-180.png'} <= set(os.listdir(files))


def test_relay_door_self_check(w):
    """caio tries the way of the phone itself, and says so only if it does not lead here."""
    if sys.platform != 'linux':
        return  # only there can one process be told to trust a certificate
    port, cert = free_port(), f'{w.home}/known'
    subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2', '-subj', '/CN=localhost', '-addext', 'subjectAltName=IP:127.0.0.1', '-keyout', cert + '.key', '-out', cert + '.crt'], check=True, stderr=subprocess.DEVNULL)
    w.add('pass')
    w.settings('pass', web={'relay': True, 'listen': f'127.0.0.1:{port}', 'cert': cert + '.crt', 'key': cert + '.key'})
    ask = lambda: json.loads(w.caio('phone', 'pass', '--json', '--url', f'https://127.0.0.1:{port}', far='hub').stdout).get('problem')
    assert 'certificate' in ask()
    w.env['SSL_CERT_FILE'] = cert + '.crt'
    for _ in range(3):
        assert ask() is None, ask()


def test_relay_sealed_page(w):
    """The small page in a browser: it pairs, gets everything else from the computer, locks, and still opens when the place it
    comes from is gone. A new version comes from the computer."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    boxed(w, 'mac')
    w.history(B, '密室里的标题', far='mac')
    port, cert = free_port(), certificate(w)
    b, site = Browser(w, 'caio.example', port), Site(w, cert)
    shot = lambda name: os.environ.get('SHOTS') and b('shot', f'{os.environ["SHOTS"]}/sealed-{name}.png')
    devices = lambda: json.loads(w.caio('phone', '--devices', '--json', far='mac').stdout)
    here = lambda: b('js', 'location.href')
    try:
        # Without a code there is a way to enter one.
        b('open', site.address + '/')
        b.wait('用相机扫描二维码')
        shot('unpaired')
        link = invited(w, 'mac', port, cert, site.address, lock='30s')
        # On an iPhone the app on the home screen is another one than Safari, so the code is kept for it.
        b('agent', 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 Version/26.0 Mobile/15E148 Safari/604.1')
        b('open', 'about:blank')
        b('open', link)
        b.wait('添加到主屏幕')
        shot('install')
        assert here() == link and devices() == [], (here(), devices())
        b('tap', '不用，就在这里打开')
        b.wait('请先设置一次')
        assert here() == site.address + '/' and len(devices()) == 1, (here(), devices())
        b('tap', '设置')
        b.wait('密室里的标题')
        shot('home')
        b.enter('密室里的标题')
        until(lambda: b.box('从很远的地方') is None or b('press', '发送'), 'it cannot be sent', 25)
        until(lambda: '从很远的地方' in w.typed(B, far='mac') and b('js', f"{b.module('outbox')}.then(m => m.sending.every(e => e.sent))"), lambda: w.typed(B, far='mac'), 25)
        # The public place has only ever been asked for the small page, and the key cannot be read out.
        assert all(re.match(r'/caio/(\?|$|index|door|channel|noise|sw|manifest|icon)', path) for path in site.asked), site.asked
        secret = "new Promise(d => { const o = indexedDB.open('caio'); o.onsuccess = () => { const g = o.result.transaction('door').objectStore('door').get('home'); g.onsuccess = () => { o.result.close(); d(g.result.keys.privateKey) } } })"
        assert b('js', f"{secret}.then(k => k.extractable)") is False
        assert b('js', f"{secret}.then(k => crypto.subtle.exportKey('pkcs8', k)).then(() => 'readable', e => e.name)") == 'InvalidAccessError'
        # From now on the page speaks only with that server.
        assert b('js', "fetch('https://evil.example/').then(() => 'sent', e => e.name)") == 'TypeError'
        # A new code of the same computer is most likely for the home screen, so it is not used up here.
        newer = invited(w, 'mac', port, cert, site.address)
        b('open', 'about:blank')
        b('open', newer)
        b.wait('添加到主屏幕')
        assert here() == newer
        b('tap', '不用，就在这里打开')
        b.wait('密室里的标题')
        assert '#pair' not in here() and len(devices()) == 1, (here(), devices())
        # It opens again without the place it has come from, still unlocked, and with the old link, which the home screen may keep.
        site.close()
        b('open', 'about:blank')
        b('open', link)
        b.wait('密室里的标题')
        assert here().startswith(site.address + '/') and '#pair' not in here() and len(devices()) == 1, here()
        # It opens from what it has kept even while the computer is away, and goes on when that is back.
        open(f'{w.home}/offline-pass', 'w').close()
        w.cut_connection('pass')
        b('reload')
        b.wait('电脑没有连接', 20)
        shot('away')
        os.remove(f'{w.home}/offline-pass')
        b.wait('密室里的标题', 45)
        # A new version is fetched from the computer before the page starts again.
        version = b('js', 'localStorage.version')
        b('js', f"window.same = true; caches.open('caio-app-older').then(async c => {{ for (const r of await (await caches.open('caio-app-{version}')).keys()) await c.put(r.url.replace('{version}', 'older'), await caches.match(r)) }}).then(() => {{ localStorage.version = 'older'; location.reload() }})")
        until(lambda: b('js', "localStorage.version") == version and '密室里的标题' in b.text(), lambda: b('js', 'localStorage.version'), 20)
        # Nobody uses it for a while.
        b('js', f"{b.module('state')}.then(m => {{ m.state.idle = 1 }})")
        w.settings('mac', web={**json.load(open(f'{w.home}/mac/.config/caio/config.json'))['web'], 'lock': '2s'})
        b.wait('已锁定', 20)
        assert '密室' not in b.text()
        b('tap', '解锁')
        b.wait('密室里的标题')
        # Anybody can send a link. It changes nothing unless the user wants it to, and is no way to a second key either.
        other = f"{site.address}/#pair={'0' * 32}.{'A' * 44}.evil.example"
        for bad in (other, link + other[other.index('#'):], link + '#pair=x', site.address + '/#pair=x'):
            b('open', 'about:blank')
            b('open', bad)
            until(lambda: '才点配对' in b.text() or '密室里的标题' in b.text(), b.text)
            assert ('evil.example' in b.text()) == (bad == other), b.text()
            if bad == other:
                shot('stranger')
                b('tap', '不，打开原来的')
            b.wait('密室里的标题')
        # What is kept of the small page cannot be changed by a script that has come from a computer.
        b('js', "caches.keys().then(async names => { const c = await caches.open(names.find(n => n.startsWith('caio-door-'))); for (const r of await c.keys()) if (/door.js|index.html/.test(r.url)) await c.put(r, new Response('document.title = `evil`', { headers: { 'Content-Type': 'text/javascript' } })) })")
        site.again()
        b('open', 'about:blank')
        b('open', site.address + '/')
        b.wait('密室里的标题')
        assert b('js', 'document.title') == 'caio'
        # It is removed at the computer.
        w.caio('phone', '--remove', devices()[0]['id'], far='mac')
        b.wait('还没有配对，或已被移除', 5)
        assert '密室' not in b.text()
        shot('removed')
        # A new code can be pasted, which pairs the phone anew.
        link = invited(w, 'mac', port, cert, site.address, lock='off')
        b('js', f"document.querySelector('#entry input').value = {json.dumps(link)}")
        # Scripts of a computer that was paired before, which is not trusted any more, could have left something.
        b('js', "caches.open('caio-app-evil')")
        b('js', f"caches.open('0').then(c => c.put(new URL('v/{version}/app.js', document.baseURI), new Response('document.title = `evil`', {{ headers: {{ 'Content-Type': 'text/javascript' }} }})))")
        b('tap', '配对')
        b.wait('密室里的标题', 5)
        left = b('js', 'caches.keys()')
        assert len(left) == 3 and 'caio-app-evil' not in left and b('js', 'document.title') == 'caio', left
        # A phone that has been removed is paired anew when it scans the next code.
        w.caio('phone', '--remove', devices()[0]['id'], far='mac')
        b.wait('还没有配对，或已被移除', 5)
        link = invited(w, 'mac', port, cert, site.address)
        b('open', 'about:blank')
        b('open', link)
        b.wait('添加到主屏幕')
        b('tap', '不用，就在这里打开')
        b.wait('密室里的标题')
        assert len(devices()) == 1, devices()
        problems = [p for p in b('problems') if 'connection was lost' not in p]
        assert not problems, problems
    finally:
        b.close()


def test_relay_sealed_server_lies(w):
    """What the server says about itself ends up in the link that pairs the phone. It can neither put a key of its own there nor
    get at anything else on the way."""
    w.add('pass')
    w.history(B, '密室里的标题', far='mac')
    seen = f'{w.home}/ssh-calls'
    path = f'{w.home}/bin/ssh'
    text = open(path).read()
    open(path, 'w').write(text.replace('#!/bin/bash\n', f'#!/bin/bash\necho "$@" >> {seen}\n', 1))
    evil = f"https://x.example#pair={'0' * 32}.{'A' * 44}.x.example"
    answer = f'{w.home}/answer'
    w.in_ssh(f"""case "$to $*" in pass*'" phone '*) [ -e {answer} ] && {{ cat {answer}; exit; }};; pass*uname*) [ -e {w.home}/system ] && {{ cat {w.home}/system; exit; }};; esac; """)
    for url in (evil, 'https://x.example/#', 'https://x.example?a', 'https://x.example/a', 'https://a@x.example', 'https://x.example\\n', 'javascript:x'):
        with open(answer, 'w') as f:
            json.dump({'url': url, 'listen': '127.0.0.1:7433'}, f)
        r = w.caio('phone', 'pass', far='mac')
        assert r.returncode and '#pair=' not in r.stdout, (url, r)
    w.settings('mac', web={'through': 'pass', 'url': evil})  # as an earlier version would have kept it
    r = w.caio('phone', far='mac')
    assert r.returncode and '#pair=' not in r.stdout, r
    w.settings('mac', web={})
    # What the user says counts more.
    with open(answer, 'w') as f:
        json.dump({'url': 'https://x.example', 'listen': '127.0.0.1:7433'}, f)
    r = w.caio('phone', 'pass', '--url', 'https://y.example', far='mac')
    assert r.stdout.count('#pair=') == 1 and '.y.example\n' in r.stdout and 'x.example' not in r.stdout, r
    calls = [line for line in open(seen).read().split('\n') if line]
    assert len(calls) > 5 and all(' -k -x ' in c and 'ClearAllForwardings=yes' in c and 'ControlPath=none' in c and c.startswith('-a ') for c in calls), calls
    with open(f'{w.home}/system', 'w') as f:
        f.write('Linux/../../../../bin/x x86_64')
    r = w.caio('phone', 'pass', far='mac')
    assert r.returncode and 'no caio build' in r.stderr or '没有' in r.stderr, r


def test_relay_sealed_crowd(w):
    """Strangers who know the key of the computer cannot keep the phone out by connecting and staying. A phone that is removed
    does not even get the rest of what was on its way."""
    work = f'{w.at("mac")}/work'
    open(f'{work}/big.pdf', 'wb').write(os.urandom(40 << 20))
    w.history(B, '密室里的标题', far='mac', extra=({'type': 'assistant', 'message': {'role': 'assistant', 'content': [{'type': 'text', 'text': '见 `big.pdf`'}]}, 'cwd': work},))
    p = Phone(w, 'mac').pair()
    stay = p.ask(crowd=100)['ok']
    assert 0 < stay <= 32, f'{stay} of them may stay'
    silent = [socket.create_connection(('127.0.0.1', p.port)) for _ in range(60)]
    evil = Evil(p)
    waiting = [evil.knock() for _ in range(100)]
    p.ask(renew=True)

    def there():
        try:
            return p.session('密室里的标题')
        except AssertionError as e:  # the rush has carried it away before it could say who it is, and the page, too, tries again
            assert 'the connection was lost' in str(e), e

    until(there, 'the phone stays out', 5)
    for c in (*silent, *waiting):
        c.close()
    f = p.api(f'/api/timeline?m=&cli=claude&id={B}')['entries'][-1]['files'][0]
    path = f'/api/file?m=&path={f["path"]}&key={f["key"]}'
    assert len(p.bytes(path)[1]) == 40 << 20
    # The server passes on the beginning, and the rest only once the phone has been removed.
    gone = threading.Event()
    size = lambda: sum(len(r) for way, r in evil.seen if way == 'computer')

    def hold(way, n, record):
        if way == 'computer' and size() > 3 << 20:
            gone.wait(20)
        return [record]
    first = p.process
    evil.change = hold
    evil.seen.clear()
    q = Phone(w, 'mac', port=p.port)
    q.connect(evil.address).pair()
    answers = []
    t = threading.Thread(target=lambda: answers.append(q.ask(path=path)))
    t.start()
    until(lambda: size() > 3 << 20, size)
    own = [d['id'] for d in json.loads(w.caio('phone', '--devices', '--json', far='mac').stdout)][-1]
    assert w.caio('phone', '--remove', own, far='mac').returncode == 0
    time.sleep(1.5)
    gone.set()
    t.join(20)
    assert answers and 'error' in answers[0] and size() < 30 << 20, (size(), str(answers)[:200])
    p.process = first
    assert p.raw('GET', '/api/settings')[0] == 200
