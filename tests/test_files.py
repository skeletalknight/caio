"""Files of a conversation on the phone: what is offered, what cannot be fetched, and how it looks."""

import json
import os
import shutil
import struct
import time
import zlib
from urllib.parse import quote

from phone import Browser, Phone, also_sealed, opened_page
from test_phone import shot
from world import A, B, share, stub, until


def png(path, width, height, colour=(200, 80, 40), noise=False):
    os.makedirs(os.path.dirname(path), exist_ok=True)
    rows = b''.join(b'\0' + (os.urandom(3 * width) if noise else bytes(colour) * (width // 2) + b'\xff\xff\xff' * (width - width // 2)) for _ in range(height))
    piece = lambda kind, data: struct.pack('>I', len(data)) + kind + data + struct.pack('>I', zlib.crc32(kind + data))
    with open(path, 'wb') as f:
        f.write(b'\x89PNG\r\n\x1a\n' + piece(b'IHDR', struct.pack('>IIBBBBB', width, height, 8, 2, 0, 0, 0)) + piece(b'IDAT', zlib.compress(rows, 1)) + piece(b'IEND', b''))


def pdf(path, pages):
    """A PDF with one line of text on each page. Chinese is in a font that the file does not bring along."""
    objects = [b'<</Type/Catalog/Pages 2 0 R>>', b'', b'<</Type/Font/Subtype/Type1/BaseFont/Helvetica>>',
               b'<</Type/Font/Subtype/Type0/BaseFont/STSong-Light/Encoding/UniGB-UCS2-H/DescendantFonts[5 0 R]>>',
               b'<</Type/Font/Subtype/CIDFontType0/BaseFont/STSong-Light/CIDSystemInfo<</Registry(Adobe)/Ordering(GB1)/Supplement 4>>/FontDescriptor 6 0 R/DW 1000>>',
               b'<</Type/FontDescriptor/FontName/STSong-Light/Flags 6/FontBBox[-25 -254 1000 880]/ItalicAngle 0/Ascent 880/Descent -120/CapHeight 880/StemV 93>>']
    kids = []
    for text in pages:
        said = ('/F1 48 Tf (%s) Tj' % text if text.isascii() else '/F2 48 Tf <%s> Tj' % text.encode('utf-16-be').hex()).encode()
        stream = b'BT 60 700 Td ' + said + b' ET 0.1 0.4 0.8 rg 60 300 300 200 re f'
        objects += [b'<</Length %d>>stream\n%s\nendstream' % (len(stream), stream), b'<</Type/Page/Parent 2 0 R/MediaBox[0 0 595 842]/Contents %d 0 R/Resources<</Font<</F1 3 0 R/F2 4 0 R>>>>>>' % (len(objects) + 1)]
        kids.append(b'%d 0 R' % len(objects))
    objects[1] = b'<</Type/Pages/Count %d/Kids[%s]>>' % (len(kids), b' '.join(kids))
    out, at = b'%PDF-1.4\n', []
    for n, body in enumerate(objects, 1):
        at.append(len(out))
        out += b'%d 0 obj%s\nendobj\n' % (n, body)
    table = len(out)
    out += b'xref\n0 %d\n0000000000 65535 f \n' % (len(objects) + 1) + b''.join(b'%010d 00000 n \n' % a for a in at) + b'trailer<</Size %d/Root 1 0 R>>\nstartxref\n%d\n%%%%EOF' % (len(objects) + 1, table)
    with open(path, 'wb') as f:
        f.write(out)


def says(text, dir):
    return {'type': 'assistant', 'cwd': dir, 'message': {'role': 'assistant', 'content': [{'type': 'text', 'text': text}]}}


def calls(name, dir, **input):
    return {'type': 'assistant', 'cwd': dir, 'message': {'role': 'assistant', 'content': [{'type': 'tool_use', 'name': name, 'input': input}]}}


@also_sealed
def test_relay_phone_files_offered(w):
    """A phone can fetch the files a conversation is about, and nothing else."""
    mac = w.at('mac')
    work = f'{mac}/work'
    png(f'{work}/chart.png', 1600, 800, noise=True)
    png(f'{work}/out/图 一.png', 20, 10)
    pdf(f'{work}/年度报告.pdf', ['one'])
    os.makedirs(f'{work}/docs')
    for name in ('docs/guide.md', 'notes.txt', 'main.go', '.env.txt', 'page.html'):
        open(f'{work}/{name}', 'w').write('# 标题\n')
    upload = f'{mac}/.local/state/caio/uploads/0123456789abcdef/photo.png'
    png(upload, 30, 30)
    w.history(B, f'{upload} 看这个，再看 https://example.com/chart.png', far='mac', extra=(
        calls('Write', work, file_path=f'{work}/notes.txt', content='x'),
        says('图在 `chart.png`，[链接](out/图%20一.png)，源代码是 `main.go` 和 [这里](main.go:3)，`missing.png` 没有，`.env.txt` 也不给。', work),
        says('已生成年度报告.pdf，见 docs/guide.md:1 和 ./page.html。', work),
        calls('mcp__caio__show_file', f'{mac}/elsewhere', path='chart.png', caption='季度对比'),
        calls('mcp__caio__show_file', work, path=f'{work}/gone.png')))
    share(w)
    p = Phone(w).pair()
    s = p.session(next(v['t'] for v in _wait(p)['set'] if v['i'] == B))
    about = f'm={quote(s["m"])}&cli=claude&id={B}'
    entries = p.api('/api/timeline?' + about)['entries']
    offered = [[f['as'] for f in e.get('files', [])] for e in entries]
    assert offered == [[upload], [], ['chart.png', 'out/图%20一.png'], ['年度报告.pdf', 'docs/guide.md', './page.html'], ['chart.png'], [f'{work}/gone.png']], offered
    chart = entries[2]['files'][0]
    assert (chart['kind'], chart['w'], chart['h'], chart['path']) == ('picture', 1600, 800, f'{work}/chart.png'), chart
    assert entries[4]['kind'] == 'show' and entries[4]['text'] == '季度对比' and entries[4]['files'][0]['key'] == chart['key'], entries[4]
    assert not entries[5]['files'][0].get('key'), entries[5]

    def fetch(f, **more):
        return p.bytes('/api/file?' + '&'.join(f'{k}={quote(str(v))}' for k, v in {'m': s['m'], 'path': f['path'], 'key': f['key'], **more}.items()))

    status, raw, r = fetch(chart)
    assert status == 200 and raw == open(chart['path'], 'rb').read() and len(raw) > 3 << 20, (status, len(raw))
    assert r.headers['Content-Type'] == 'image/png' and (w.sealed or 'sandbox' in r.headers['Content-Security-Policy']) and r.headers['Cache-Control'] == 'no-store'
    status, raw, r = fetch(chart, small=400)
    assert status == 200 and raw[:3] == b'\xff\xd8\xff' and len(raw) < 200e3 and r.headers['Content-Type'] == 'image/jpeg', (status, len(raw))
    html = next(f for f in entries[3]['files'] if f['kind'] == 'document')
    assert fetch(html)[2].headers['Content-Type'] == 'application/octet-stream'
    # Only what was offered, as long as it is the same.
    for path in (f'{work}/main.go', '/etc/hosts', f'{work}/../work/chart.png', f'{work}/.env.txt'):
        assert fetch({**chart, 'path': path})[0] == 409, path
    assert fetch({**chart, 'key': chart['key'][:-1] + ('0' if chart['key'][-1] != '0' else '1')})[0] == 409
    os.remove(f'{work}/docs/guide.md')
    guide = next(f for f in entries[3]['files'] if f['as'] == 'docs/guide.md')
    assert 'gone' in fetch(guide)[1].decode()
    os.symlink('/etc/hosts', f'{work}/docs/guide.md')
    assert fetch(guide)[0] == 409
    # The list has everything once, the last first, also what was written without a word.
    names = [os.path.basename(f['path']) for f in p.api('/api/files?' + about)]
    assert names == ['chart.png', 'page.html', '年度报告.pdf', '图 一.png', 'notes.txt', 'photo.png'], names
    log = open(f'{mac}/.local/state/caio/remote.log').read()
    assert 'file' in log and 'chart.png' in log, log


@also_sealed
def test_relay_phone_files_when_watching(w):
    """Who may only watch gets no files."""
    mac = w.at('mac')
    png(f'{mac}/work/chart.png', 40, 20)
    w.history(B, '看图', far='mac', extra=(says('图在 `chart.png`', f'{mac}/work'),))
    share(w, '--watch')
    p = Phone(w).pair()
    s = p.session('看图')
    entries = p.api(f'/api/timeline?m={quote(s["m"])}&cli=claude&id={B}')['entries']
    assert [e.get('files') for e in entries] == [None, None], entries
    assert 'only lets you watch' in p.api(f'/api/files?m={quote(s["m"])}&cli=claude&id={B}', expect=409)['error']


@also_sealed
def test_relay_phone_files_on_the_page(w):
    """Names become links, pictures are there at once, and each kind of file opens over the page, which stays as it is."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    mac = w.at('mac')
    work = f'{mac}/work'
    png(f'{work}/chart.png', 1200, 800)
    png(f'{work}/tall.png', 400, 1600, (40, 120, 200))
    pdf(f'{work}/报告.pdf', ['First page', '第二页的中文', 'Third page'])
    with open(f'{work}/说明.md', 'w') as f:
        f.write('# 一份说明\n\n有 **重点**，也有<script>alert(1)</script>。\n')
    w.history(B, '画两张图', far='mac', extra=(
        *(says(f'第 {n} 段\n\n' + '很长的回答。' * 60, work) for n in range(4)),
        calls('mcp__caio__show_file', work, path=f'{work}/chart.png', caption='季度对比'),
        says('好了：`chart.png` 和 `tall.png`，报告在 [报告](报告.pdf)，说明见 说明.md，代码在 [main.go](main.go:3)。', work)))
    share(w)
    b = opened_page(w)
    count = lambda what: b('js', f'document.querySelectorAll({json.dumps(what)}).length')
    try:
        b.wait('画两张图')
        b.enter('画两张图')
        b.wait('季度对比')
        until(lambda: b('js', "[...document.querySelectorAll('.shot img')].map(i => i.naturalWidth)") == [1000, 250], 'the pictures do not arrive')
        assert count('.mention') == 4 and count('.cards .of-file') == 1 and '[main.go]' not in b.text(), b.text()
        rest = lambda: b('js', "(() => { const s = document.querySelector('.chat .scroll'); return s.scrollHeight - s.scrollTop - s.clientHeight })()")
        until(lambda: rest() < 2, lambda: f'{rest()} pixels are hidden below')
        shot(b, 'files-chat')
        at = b('js', "document.querySelector('.chat .scroll').scrollTop")
        b('js', "document.querySelector('.shot').click()")
        until(lambda: b('js', "document.querySelector('.still img')?.naturalWidth") == 1200, 'the picture does not open')
        wide = lambda: b('js', "document.querySelector('.still img').getBoundingClientRect().width")
        assert abs(wide() - 390) < 2, wide()
        shot(b, 'files-picture')
        b('motion', 'reduce' if w.sealed else 'no-preference')
        b('pinch', [80, 240])
        until(lambda: wide() > 1000, wide)
        place = lambda: b('js', "(() => { const r = document.querySelector('.still img').getBoundingClientRect(), v = document.querySelector('.still'); return { middle: (195 - r.left) / r.width, left: r.left, width: r.width, scrolled: v.scrollLeft, all: v.scrollWidth, seen: v.clientWidth, window: innerWidth } })()")
        until(lambda: abs(place()['middle'] - 0.5) < 0.03, place)
        b('press', '关闭')
        until(lambda: count('.over') == 0, 'it does not close')
        assert b('js', "document.querySelector('.chat .scroll').scrollTop") == at and '画两张图' in b.text()
        b('js', "[...document.querySelectorAll('.mention')].find(m => m.textContent === '报告').click()")
        b.wait('1 / 3 页')
        until(lambda: count('.page canvas') >= 2, 'the pages are not drawn')
        ink = "(() => { const c = document.querySelectorAll('.page canvas')[%d], d = c.getContext('2d').getImageData(0, 0, c.width, c.height / 4).data; let n = 0; for (let i = 0; i < d.length; i += 4) if (d[i] < 128) n++; return n })()"
        until(lambda: b('js', ink % 0) > 500 and b('js', ink % 1) > 500, lambda: f"{b('js', ink % 0)}, {b('js', ink % 1)} dark pixels")
        shot(b, 'files-pdf')
        b('js', "document.querySelector('.zoomed').scrollTo(0, 400)")
        b.wait('2 / 3 页')
        shot(b, 'files-pdf-2')
        b('js', 'history.back()')
        until(lambda: count('.over') == 0, 'the back gesture does not close it')
        b('js', "[...document.querySelectorAll('.mention')].find(m => m.textContent === '说明.md').click()")
        b.wait('一份说明')
        assert count('.paper h3') == 1 and count('.paper script') == 0 and '<script>' in b.text()
        b('press', '关闭')
        until(lambda: count('.over') == 0, 'it does not close')
        # The list opens files as well, and closes one after the other.
        b('press', '更多')
        time.sleep(0.5)  # the sheet moves
        assert b('tap', '文件')
        until(lambda: count('.over .of-file') == 4, 'the list is not there')
        shot(b, 'files-list')
        b('js', "[...document.querySelectorAll('.over .of-file')].find(r => r.textContent.includes('tall')).click()")
        until(lambda: count('.still img') == 1, 'it does not open')
        b('press', '关闭')
        until(lambda: count('.over') == 1 and count('.over .of-file'), lambda: f"{count('.over')} lie over the page with {count('.over .of-file')} files")
        b('js', 'history.back()')
        until(lambda: count('.over') == 0, 'it does not close')
        os.remove(f'{work}/tall.png')
        b('js', "[...document.querySelectorAll('.mention')].find(m => m.textContent === 'tall.png').click()")
        b.wait('文件已经不在了')
        problems = b('problems')
        assert not problems, problems
    finally:
        b.close()


def test_tool_for_files(w):
    """Only sessions somebody can see on a phone get the tool, only for themselves, and not if the user does not want it."""
    stub(f'{w.home}/bin/claude', f'for a in "$@"; do echo "$a"; done > {w.home}/asked; sleep 30')
    stub(f'{w.home}/bin/codex', f'for a in "$@"; do echo "$a"; done > {w.home}/asked; sleep 30')
    w.settings(commands={'claude': f'{w.home}/bin/claude', 'codex': f'{w.home}/bin/codex'})

    def started(cli):
        if os.path.exists(f'{w.home}/asked'):
            os.remove(f'{w.home}/asked')
        assert w.caio('new', cli, f'{w.home}/work').returncode == 0
        time.sleep(0.5)
        until(lambda: os.path.exists(f'{w.home}/asked'), f'{cli} does not start')
        return open(f'{w.home}/asked').read().split('\n')[:-1]

    assert not [a for a in started('claude') + started('codex') if 'caio' in a]
    w.settings(share={'nowhere': 'full'})
    asked = started('claude')
    servers = json.loads(next(a for a in asked if a.startswith('--mcp-config=')).split('=', 1)[1])['mcpServers']
    assert servers['caio']['args'] == ['mcp'] and os.access(servers['caio']['command'], os.X_OK), servers
    assert '--allowedTools=mcp__caio__show_file' in asked
    assert [a for a in started('codex') if a.startswith('mcp_servers.caio={command="/') and 'args=["mcp"]' in a]
    w.settings(show_files=False)
    assert not [a for a in started('claude') + started('codex') if 'caio' in a]


def _wait(p):
    until(lambda: any(v['i'] == B for v in p.sessions().get('set', [])), 'the session is not on the phone', 20)
    return p.sessions()
