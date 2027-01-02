"""The page for phones, mostly as its script uses it."""

import base64
import http.client
import http.server
import json
import os
import re
import shutil
import socket
import subprocess
import sys
import threading
import time
from urllib.parse import quote

from phone import Browser, Passkey, Phone, also_sealed, opened_page
from world import A, B, C, CAIO, NAMED, boxed, free_port, rows, share, stub, until


@also_sealed
def test_relay_phone_background(w):
    """Before the next message the phone, too, has the conversation once, with what was said in it, and opens no second one."""
    w.history(A, '关于枇杷的提问', far='hub', extra=NAMED)
    p = Phone(w).pair()
    s = p.session('1231-我的主题')
    request = lambda once: {'m': s['m'], 'once': once, 'cli': 'claude', 'id': A}
    opened = p.api('/api/open', request('1'))['host']
    until(lambda: any(v['state'] == 'idle' for v in w.ls('hub')), 'it does not start')
    w.tell(A, f'background {B} 后台的名字', far='hub')
    until(lambda: any(v.get('job') for v in w.ls('hub')), 'the background session is not found')
    time.sleep(2)
    assert p.api('/api/open', request('2'))['host'] == opened, rows(w, 'hub')
    until(lambda: [(v['i'], v['t'], v.get('h')) for v in p.sessions()['set']] == [(A, '1231-我的主题', opened)], p.sessions())
    assert [v['i'] for v in p.api('/api/search?q=' + quote('枇杷'))] == [A]
    assert '枇杷' in p.api(f'/api/timeline?m={quote(s["m"])}&cli=claude&id={A}')['entries'][0]['text']
    w.tell(B, 'say 接着说', far='hub')
    until(lambda: [(v['i'], v['t'], v.get('h')) for v in p.sessions()['set']] == [(B, '1231-我的主题', opened)], p.sessions(), 15)


@also_sealed
def test_relay_phone(w):
    """A phone that reaches only the server answers questions and sends messages on the laptop and behind it."""
    w.settings('mac', machines=['deep'], name='mac')
    boxed(w, 'mac')
    boxed(w, 'deep')
    w.history(B, 'Mac 上的', far='mac')
    w.history(C, '最里面的', far='deep')
    share(w)
    p = Phone(w).pair()
    for title, sid, far in (('Mac 上的', B, 'mac'), ('最里面的', C, 'deep')):
        s = p.session(title)
        s['h'] = p.api('/api/open', {'m': s['m'], 'once': '1' + far, 'cli': 'claude', 'id': sid})['host']
        until(lambda: p.screen(s).get('ready'), 'it does not start', 25)
        p.act(s, text='你好，\n请看一下 `a.py`')
        until(lambda: w.typed(sid, far=far).endswith('\r'), repr(w.typed(sid, far=far)))
        assert w.typed(sid, far=far) == '\x1b[200~你好，\r请看一下 `a.py`\x1b[201~\r', repr(w.typed(sid, far=far))
        w.tell(sid, 'tool Bash npm test', 'reply 好的，**完成**。\\n\\n- 一\\n- 二', far=far)
        at = f'm={quote(s["m"])}&cli=claude&id={sid}'
        d = p.api(f'/api/timeline?{at}')
        assert [(e['kind'], e.get('tool')) for e in d['entries']][-3:] == [('user', None), ('tool', 'Bash'), ('agent', None)], d
        w.tell(sid, 'reply 再补充一句', 'ask Bash command||rm -rf build||Do you want to proceed?;Yes;Yes, and do not ask again;No', far=far)
        new = p.api(f'/api/timeline?{at}&after={quote(d["after"])}')
        assert [e['text'] for e in new['entries']] == ['再补充一句'], new
        q = p.screen(s)['question']
        assert 'rm -rf build' in q['text'] and [c['text'] for c in q['choices']] == ['Yes', 'Yes, and do not ask again', 'No'], q
        assert p.act(s, 409, text='现在发消息')['error'] == 'the session asks a question, answer it first'
        p.act(s, choice=2, mark=q['mark'])
        assert open(f'{w.at(far)}/chosen-{sid}').read() == 'No\n'


@also_sealed
def test_relay_phone_while_it_works(w):
    """A message for a session that is busy is queued by the CLI. That is told at once, although its box shows a hint with the
    cursor on the first letter."""
    boxed(w, 'mac')
    w.history(B, '忙碌', far='mac')
    share(w)
    p = Phone(w).pair()
    s = p.session('忙碌')
    s['h'] = p.api('/api/open', {'m': s['m'], 'once': 'o', 'cli': 'claude', 'id': B})['host']
    until(lambda: p.screen(s).get('ready'), 'it does not start', 25)
    for text in ('第一条', '第二条'):
        assert not p.screen(s).get('draft'), p.screen(s)
        began = time.time()
        p.act(s, text=text)
        assert time.time() - began < 6, f'{text} took {time.time() - began:.1f} s'
    until(lambda: w.typed(B, far='mac').count('\r') == 2, repr(w.typed(B, far='mac')))


@also_sealed
def test_relay_phone_question_at_the_last_moment(w):
    """A question that opens between the text and the Enter of a message is not answered by that Enter. Several choices are
    ticked one by one and then handed in."""
    boxed(w, 'mac')
    w.history(B, '正在工作', far='mac')
    share(w)
    p = Phone(w).pair()
    s = p.session('正在工作')
    s['h'] = p.api('/api/open', {'m': s['m'], 'once': 'x', 'cli': 'claude', 'id': B})['host']
    until(lambda: p.screen(s).get('ready'), 'it does not start', 25)
    w.tell(B, 'trap Bash command||rm -rf ~/work;Yes;No', far='mac')
    assert p.act(s, 409, text='排队的消息')['error'] == 'the question has changed'
    time.sleep(0.5)
    assert not os.path.exists(f'{w.home}/mac/chosen-{B}'), 'the message has answered the question'
    # The whole command is shown, whatever it contains.
    script = 'Bash command||  rm -rf ~/work|  python3 - <<E|  def a():|      pass|||  ' + '─' * 30 + '|  def b():|      pass|  E||Do you want to proceed?'
    w.tell(B, f'ask {script};Yes;No', far='mac')
    q = p.question(s, 'pass')
    assert 'rm -rf ~/work' in q['text'] or q.get('cut'), q
    # What does not fit is not passed off as the whole, and a list in the question is no choice.
    w.tell(B, 'ask Bash command||  ' + '|  '.join(f'line {i}' for i in range(90)) + '||Do you want to proceed?;Yes;No', far='mac')
    q = p.question(s, 'line 89')
    assert q.get('cut') and [c['text'] for c in q['choices']] == ['Yes', 'No'], q
    w.tell(B, 'ask 发现三个问题：|1. 甲|2. 乙|3. 丙|怎么处理？;全部修;只修第一个', far='mac')
    q = p.question(s, '3. 丙')
    assert not q.get('cut') and [c['text'] for c in q['choices']] == ['全部修', '只修第一个'], q
    w.tell(B, 'ask 选平台;[ ] macOS;[ ] Linux;[ ] iOS;Submit', far='mac')
    for i in (0, 2):
        q = p.question(s, 'Linux')
        assert q['button'] == 'Submit' and len(q['choices']) == 3, q
        p.act(s, choice=i, mark=q['mark'])
    q = p.screen(s)['question']
    assert [c.get('on', False) for c in q['choices']] == [True, False, True], q
    p.act(s, submit=True, mark=q['mark'])
    assert open(f'{w.home}/mac/chosen-{B}').read() == '[✔] macOS [✔] iOS Submit\n'
    assert '排队的消息' in p.screen(s)['draft'], 'the message is lost'


@also_sealed
def test_relay_phone_commands_and_ways(w):
    """A command that opens a panel counts as sent. A machine is on the phone once, whatever way leads to it. A request from
    before the program started again is not carried out, because it may have been already."""
    boxed(w, 'deep')
    w.settings('hub', machines=['deep'], name='hub')
    w.settings('mac', machines=['deep'], name='mac')
    w.history(B, '两条路', far='deep')
    share(w)
    p = Phone(w).pair()
    until(lambda: p.session('两条路')['m'] == 'deep', lambda: p.session('两条路'), 30)  # at first it may be there through the other machine
    s = p.session('两条路')
    s['h'] = p.api('/api/open', {'m': s['m'], 'once': 'x', 'cli': 'claude', 'id': B})['host']
    until(lambda: p.screen(s).get('ready'), 'it does not start', 25)
    p.act(s, text='/status')
    assert w.typed(B, far='deep').count('/status') == 1, w.typed(B, far='deep')
    p.act(s, key='Escape')
    boot = p.sessions()['boot']
    p.act(s, once=f'{boot}.1', text='一次')
    p.act(s, once=f'{boot}.1', text='一次')
    assert p.act(s, 409, once='old.1', text='以前的')['error'] == 'the program has started again'
    assert w.typed(B, far='deep').count('一次') == 1 and '以前的' not in w.typed(B, far='deep'), w.typed(B, far='deep')
    text = open(f'{w.home}/bin/ssh').read()
    w.no_route('deep')
    with open(f'{w.home}/bin/ssh', 'w') as f:  # it is the server that cannot reach it
        f.write(text.replace('to=$1; shift\n', f'to=$1; shift\n[ "$HOME" = {w.home}/hub ] && [ $to = deep ] && {{ echo no route >&2; exit 255; }}\n'))
    w.cut_connection('deep')
    until(lambda: [v['m'] for v in p.sessions()['set'] if v['t'] == '两条路'] == ['mac>deep'], [v for v in p.sessions()['set']], 40)
    d = p.sessions()
    assert sorted(m['label'] for m in d['machines']) == ['deep', 'hub', 'mac'], d['machines']
    s = next(v for v in d['set'] if v['t'] == '两条路')
    p.act(s, text='走另一条路')
    until(lambda: '走另一条路' in w.typed(B, far='deep'), w.typed(B, far='deep'))


def test_relay_phone_address(w):
    """The page works behind a web server with its usual settings, ends for a phone that is removed, and tells apart a port that
    somebody else uses."""
    p = Phone(w, url='https://caio.example', lock='off')
    code = p.code
    front = {'Host': f'127.0.0.1:{p.port}', 'Origin': 'https://caio.example'}  # what nginx passes on without further settings
    status, body, r = p.raw('POST', '/api/pair', {'code': code, 'name': 'test'}, front)
    old, cookie = r.headers.get_all('Set-Cookie')
    assert status == 200 and 'Secure' in cookie and cookie.startswith('__Host-caio='), (status, body, cookie)
    assert old.startswith('caio=;') and 'Max-Age=0' in old, old
    p.cookie = cookie.split(';')[0]
    assert p.raw('POST', '/api/pair', {'code': code}, {**front, 'Origin': 'https://evil.example'})[0] == 403
    c = http.client.HTTPConnection('127.0.0.1', p.port, timeout=10)
    c.request('GET', '/api/events', headers={'Cookie': p.cookie})
    events = c.getresponse()
    assert b'"all":true' in events.readline()
    own = next(d['id'] for d in p.api('/api/settings')['devices'] if d.get('own'))
    assert p.raw('POST', '/api/unpair', {'id': own}, front)[0] == 200
    began = time.time()
    while events.readline():
        pass
    assert time.time() - began < 5, 'the open page still hears everything'
    assert w.caio('phone', '--off', far='hub').returncode == 0

    def listening():
        with socket.socket() as c:
            return c.connect_ex(('127.0.0.1', p.port)) == 0
    until(lambda: not listening(), 'it still listens')
    with socket.create_server(('127.0.0.1', p.port)):
        w.settings('hub', web={'listen': f'127.0.0.1:{p.port}'})
        r = w.caio('phone', '--json', far='hub')
        assert r.returncode and '"code"' not in r.stdout, r


@also_sealed
def test_relay_phone_while_updating(w):
    """A machine behind another one gets the program again, which takes long. The phone says so, and not that the one on the
    way is missing. The program is sent once, however many processes notice that it is needed."""
    w.settings('mac', machines=['deep'])
    w.history(A, '内层的', far='deep')
    share(w)
    p = Phone(w).pair()
    p.session('内层的')
    w.in_ssh(f'''case "$to $*" in deep*'cat >'*) echo x >> {w.home}/uploads; sleep 8;; esac; ''')
    shutil.rmtree(f'{w.home}/deep/.cache')
    window = subprocess.Popen([CAIO, 'agent'], env={**w.env, 'HOME': f'{w.home}/mac', 'TMUX_TMPDIR': f'{w.home}/mac/tmux'}, stdin=subprocess.PIPE, stdout=subprocess.DEVNULL)
    window.stdin.write(b'{"route":["deep"],"op":"agent"}\n')
    window.stdin.flush()
    w.cut_connection('deep')
    w.cut_connection('hub')
    state = lambda name: next(((m['online'], m.get('problem', '')) for m in p.sessions().get('machines', []) if m['label'] == name), None)
    until(lambda: state('mac') == (True, ''), 'the one on the way does not come back', 20)
    until(lambda: state('deep') == (False, 'connecting'), 'the phone does not hear that it takes long', 15)
    seen = set()
    until(lambda: seen.add(state('deep')) or state('deep') == (True, ''), 'it does not come back', 30)
    # The file is missing only here. An update has a name of its own, so nothing tries to start what is not there.
    assert {v for v in seen if not re.search('cannot execute|not found', v[1])} <= {(False, 'connecting'), (True, '')}, seen
    window.kill()
    assert open(f'{w.home}/uploads').read().count('x') == 1, 'the program was sent more than once'


@also_sealed
def test_relay_phone_late_answer(w):
    """An answer that arrives when the terminal shows another question by now is refused, and a repeated one counts once."""
    boxed(w, 'mac')
    w.history(B, '批准', far='mac')
    share(w)
    p = Phone(w).pair()
    s = p.session('批准')
    s['h'] = p.api('/api/open', {'m': s['m'], 'once': 'x', 'cli': 'claude', 'id': B})['host']
    until(lambda: p.screen(s).get('ready'), 'it does not start', 25)
    w.tell(B, 'ask ls;Yes;No', far='mac')
    q = dict(p.question(s, 'ls'))
    w.tell(B, 'ask rm -rf ~;Yes;No', far='mac')
    p.question(s, 'rm -rf')
    r = p.act(s, 409, choice=0, mark=q['mark'])
    assert r['error'] == 'the question has changed' and 'rm -rf' in r['screen']['question']['text'], r
    assert p.act(s, 409, key='Enter', mark=q['mark'])['error'] == 'the question has changed'
    assert not os.path.exists(f'{w.home}/mac/chosen-{B}'), 'something was chosen'
    q = p.screen(s)['question']
    for _ in range(3):  # the phone has lost the answer and asks again
        p.act(s, choice=1, mark=q['mark'], once='same')
    assert open(f'{w.home}/mac/chosen-{B}').read() == 'No\n'
    # What somebody has begun to type at the computer is not sent along without asking.
    name = s['h']
    env = {**w.env, 'TMUX_TMPDIR': f'{w.home}/mac/tmux'}
    subprocess.run(['tmux', '-L', 'r', 'send-keys', '-t', name, '-l', '写了一半'], env=env, check=True)
    r = p.act(s, 409, text='手机上的')
    assert r['error'] == 'there is unsent text in the prompt box' and r['screen']['draft'] == '写了一半', r
    # Neither are control characters, which could be keys.
    p.act(s, text='手机\x1b[A上的\x03', join=True)
    until(lambda: w.typed(B, far='mac').endswith('\x1b[200~手机[A上的\x1b[201~\r'), repr(w.typed(B, far='mac')))


def test_relay_phone_strangers(w):
    """Without pairing there is nothing to see, a code works once, and other web sites cannot send requests."""
    w.history(A, '秘密的标题', far='hub')
    p = Phone(w)
    for path in ('/api/events', '/api/settings', '/api/timeline?m=&cli=claude&id=' + A, '/api/screen?m=&host=x', '/api/search?q=aa', '/api/directories?m=&q=/'):
        code, body, _ = p.raw('GET', path)
        assert code == 401 and '秘密' not in body, (path, code, body)
    for path in ('/api/act', '/api/open', '/api/stop', '/api/push', '/api/unpair'):
        assert p.raw('POST', path, {})[0] == 401, path
    assert p.raw('POST', '/api/pair', {'code': 'wrong'})[0] == 403
    p.pair()
    p.session('秘密的标题')
    assert p.raw('POST', '/api/pair', {'code': p.code})[0] == 403, 'the code works twice'
    for headers in ({'Origin': 'https://evil.example'}, {'Content-Type': 'text/plain'}, {'Host': 'evil.example', 'Origin': 'http://evil.example'}):
        assert p.raw('POST', '/api/stop', {'m': '', 'host': 'x'}, headers)[0] in (403, 421), headers
    assert p.raw('GET', '/api/settings', headers={'Host': 'evil.example'})[0] == 421
    for path in ('/../config.json', '/app/../../devices.json', '/%2e%2e/%2e%2e/etc/passwd', '/devices.json'):
        assert p.raw('GET', path)[0] != 200, path
    stored = open(f'{w.home}/hub/.local/state/caio/web-r/devices.json').read()
    assert p.cookie.split('=')[1] not in stored, 'the token itself is stored'
    # An id is no place for options of the CLI.
    r = p.api('/api/open', {'m': '', 'once': 'y', 'cli': 'claude', 'id': '--dangerously-skip-permissions'}, 409)
    assert r['error'] == 'this conversation is gone', r
    # A device that has been removed is out at once.
    own = next(d['id'] for d in p.api('/api/settings')['devices'] if d.get('own'))
    p.api('/api/unpair', {'id': own})
    assert p.raw('GET', '/api/settings')[0] == 401


def test_relay_phone_lock(w):
    """A paired phone sees nothing until it has recognised its owner, again after a while without use, and every part of its
    answer is checked."""
    w.history(A, '锁住的标题', far='hub')
    p = Phone(w, url='https://caio.example', lock='4s').pair()
    paired = p.cookie
    everything = [('GET', '/api/events'), ('GET', '/api/settings'), ('GET', '/api/timeline?m=&cli=claude&id=' + A), ('GET', '/api/screen?m=&host=x'), ('GET', '/api/search?q=aa'), ('GET', '/api/directories?m=&q=/'),
                  *[('POST', '/api/' + v) for v in ('act', 'open', 'stop', 'push', 'unpair', 'used')]]

    def closed(cookie):
        for method, path in everything:
            status, body, _ = p.raw(method, path, {} if method == 'POST' else None, {'Cookie': cookie})
            assert status == 423 and '锁住' not in body, (path, status, body)
    closed(paired)
    assert p.api('/api/lock') == {'locked': True}
    ask = lambda: p.api('/api/challenge', {})

    def refused(answer, status=403):
        code, body, r = p.raw('POST', '/api/unlock', answer)
        assert code == status and not r.getheader('Set-Cookie'), (code, body)
    key, other = Passkey(w), Passkey(w)
    q = ask()
    assert q['create'] and q['rp'] == 'caio.example', q
    # The passkey is made on this page, by a phone that has looked at its owner.
    for wrong in ({'flags': 0x41}, {'flags': 0x44}, {'flags': 0x05}, {'host': 'evil.example'}, {'origin': 'https://evil.example'}, {'type': 'webauthn.get'}, {'crossOrigin': True}, {'id': b'another'}, {'id': other.id}, {'challenge': q['challenge']}):
        refused(key.answer(ask(), **wrong))
    refused({**key.answer(ask()), 'key': other.answer({**q, 'create': True})['key']})
    refused({**key.answer(ask()), 'key': ''})
    code, body, r = p.raw('POST', '/api/unlock', key.answer(ask()))
    assert code == 200, body
    cookie = r.getheader('Set-Cookie')
    assert cookie.startswith('__Host-caio-open=') and all(v in cookie for v in ('HttpOnly', 'Secure', 'SameSite=Strict', 'Path=/')), cookie
    first = paired + '; ' + cookie.split(';')[0]
    p.cookie = first
    p.session('锁住的标题')
    # The unlocked page is open, and not the device: its other cookie alone is still worth nothing.
    closed(paired)
    # From now on only this passkey counts.
    p.cookie = paired
    q = ask()
    assert not q['create'], q
    refused(other.answer({**q, 'create': True}))
    good = key.answer(ask())
    ask()
    refused(good)  # that question has been replaced
    for wrong in ({'flags': 0x01}, {'flags': 0x04}, {'host': 'evil.example'}, {'origin': 'https://evil.example'}, {'origin': 'http://caio.example'}, {'type': 'webauthn.create'}, {'crossOrigin': True}, {'sign': other}, {'id': other.id}, {'challenge': q['challenge']}):
        refused(key.answer(ask(), **wrong))
    good = key.answer(ask())
    assert p.raw('POST', '/api/unlock', good)[0] == 200
    refused(good, 409)  # an answer counts once
    p.cookie = first
    # A phone that is only connected locks, one that is used does not.
    c = http.client.HTTPConnection('127.0.0.1', p.port, timeout=20)
    c.request('GET', '/api/events', headers={'Cookie': first})
    events = c.getresponse()
    assert b'"idle":4' in events.readline()
    for _ in range(4):
        p.api('/api/used', {})
        time.sleep(1.5)
    assert p.api('/api/lock') == {'locked': False}
    rest, end = b'', time.time() + 20
    while line := events.readline():
        rest += line
        assert time.time() < end, 'it stays open'
    assert rest.strip().endswith(b'data: {"locked":true}'), rest
    closed(first)
    # Another phone cannot use the cookie or the passkey of this one.
    opened = p.raw('POST', '/api/unlock', key.answer(ask()))[2].getheader('Set-Cookie').split(';')[0]
    assert p.raw('GET', '/api/settings', headers={'Cookie': paired + '; ' + opened})[0] == 200
    stored = json.load(open(f'{w.home}/hub/.local/state/caio/web-r/devices.json'))
    assert len(stored) == 1 and stored[0]['key'], stored
    p.code = json.loads(w.caio('phone', '--json', far='hub').stdout)['code']
    p.pair()
    assert p.raw('GET', '/api/settings', headers={'Cookie': p.cookie + '; ' + opened})[0] == 423
    assert ask()['create']


@also_sealed
def test_relay_phone_second_login(w):
    """Safari and the app on the home screen keep their data apart. The second one comes in with the link that the first one has
    used and the passkey that belongs to it. The link alone is worth nothing."""
    w.history(A, '锁住的标题', far='hub')
    p, key, other = Phone(w, url='https://caio.example', lock='10m').pair(), Passkey(w), Passkey(w)

    def join(q, answer=None, code=None, expect=409):
        status, body, r = q.raw('POST', '/api/pair', {'code': code or p.code, 'name': 'home', **(answer or {})})
        assert status == expect, (status, body)
        return json.loads(body), r

    def enter(q, said, r):
        """Uses what has been given to an unlocked page."""
        if w.sealed:
            q.open = said['open']
        else:
            q.cookie = '; '.join([c.split(';')[0] for c in r.headers.get_all('Set-Cookie') if 'Max-Age=0' not in c] + ([q.cookie] if q.cookie else []))

    q = p.another()
    assert 'again' not in join(q, expect=403)[0], 'there is no passkey yet'
    status, body, r = p.raw('POST', '/api/unlock', key.answer(p.api('/api/challenge', {})))
    assert status == 200, body
    enter(p, json.loads(body), r)
    p.session('锁住的标题')
    for wrong in ('0' * 32, ''):
        assert 'again' not in join(q, code=wrong or 'x', expect=403)[0]
    ask = lambda q: {**join(q)[0]['again'], 'create': False}
    asked = ask(q)
    assert asked['rp'] == 'caio.example' and base64.urlsafe_b64decode(asked['cred'] + '==') == key.id, asked
    for wrong in ({'flags': 0x01}, {'flags': 0x04}, {'host': 'evil.example'}, {'origin': 'https://evil.example'}, {'type': 'webauthn.create'}, {'sign': other}, {'id': other.id}, {'challenge': asked['challenge']}):
        join(q, key.answer(ask(q), **wrong), expect=403)
    join(q, {**key.answer(ask(q)), 'signature': '*'}, expect=400)
    if w.sealed:  # the question is for the phone that has asked, whoever else has the link
        join(q.another(), key.answer(ask(q)), expect=409)
    assert q.raw('GET', '/api/lock')[0] == 401 and len(p.api('/api/settings')['devices']) == 1
    good = key.answer(ask(q))
    said, r = join(q, good, expect=200)
    if w.sealed:
        q.ask(renew=True)
    enter(q, said, r)
    q.session('锁住的标题')  # it need not be unlocked once more
    p.session('锁住的标题')
    join(p.another(), good, expect=409)  # an answer counts once
    stored = open(f'{w.home}/hub/.local/state/caio/web-r/devices.json').read()
    assert p.code not in stored and [d['name'] for d in json.loads(stored)] == ['test', 'home'], stored
    assert 'code' not in w.caio('phone', '--devices', '--json', far='hub').stdout
    # Both are on the same phone, so both are out when it is lost.
    w.caio('phone', '--remove', json.loads(stored)[0]['id'], far='hub')
    assert p.raw('GET', '/api/settings')[0] == q.raw('GET', '/api/settings')[0] == 401 if not w.sealed else not json.loads(w.caio('phone', '--devices', '--json', far='hub').stdout)
    assert 'again' not in join(p.another(), expect=403)[0]


@also_sealed
def test_relay_phone_home_screen(w):
    """The same on the page."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    w.history(B, '看图', far='hub')
    b = opened_page(w, lock='10m')
    shot = lambda name: os.environ.get('SHOTS') and b('shot', f'{os.environ["SHOTS"]}/{name}-{"sealed" if w.sealed else "own"}.png')
    devices = lambda: json.loads(w.caio('phone', '--devices', '--json', far='hub').stdout)
    try:
        b.wait('请先设置一次')
        b('tap', '设置')
        b.wait('看图')
        b('agent', 'Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X) AppleWebKit/605.1.15 Version/26.0 Mobile/15E148 Safari/604.1')
        b('before', "Object.defineProperty(Navigator.prototype, 'standalone', { get: () => true })")
        b('forget', b.link)
        b('open', b.link)
        b.wait('已经用这个链接配对过')
        shot('again')
        b('owner', False)
        b('tap', '确认')
        b.wait('没有确认成功')
        shot('again-failed')
        b('owner', True)
        b('tap', '重试')
        b.wait('已经用这个链接配对过')
        b('tap', '确认')
        b.wait('看图')
        assert '#pair' not in b('js', 'location.href') and [d['name'] for d in devices()][1:] == ['iPhone（主屏幕）'], devices()
        b('reload')
        b.wait('看图')
        # Without the passkey the user can enter a new link.
        w.caio('phone', '--remove', devices()[1]['id'], far='hub')
        assert devices() == []
        b('forget', b.link)
        b('open', b.link)
        b.wait('配对码不对或已过期')
        shot('used-up')
        assert b('js', "!!document.querySelector('input').offsetParent")
        assert not b('problems')
    finally:
        b.close()


def test_relay_phone_page(w):
    """The page itself: it is set up with the face, locks without use and leads back to where it was, and a second tap does not
    answer a question that has only just appeared."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    boxed(w, 'mac')
    w.history(B, '批准', far='mac')
    share(w)
    port, cert = free_port(), f'{w.home}/page'
    subprocess.run(['openssl', 'req', '-x509', '-newkey', 'rsa:2048', '-nodes', '-days', '2', '-subj', '/CN=caio.example', '-keyout', cert + '.key', '-out', cert + '.crt'], check=True, stderr=subprocess.DEVNULL)
    p = Phone(w, port=port, url=f'https://caio.example:{port}', cert=cert + '.crt', key=cert + '.key', lock='6s')
    b = Browser(w, 'caio.example', port)
    shot = lambda name: os.environ.get('SHOTS') and b('shot', f'{os.environ["SHOTS"]}/{name}.png')
    try:
        b('open', f'{b.address}/#pair={p.code}')
        b.wait('请先设置一次')
        shot('set-up')
        assert '批准' not in b.text()
        b('owner', False)
        b('tap', '设置')
        b.wait('没有设置成功')
        b('owner', True)
        b('tap', '设置')
        b.wait('批准')
        # Nobody uses it for a while.
        b('js', "location.hash = '#settings'")
        b.wait('已配对的设备')
        b.wait('caio 已锁定', 12)
        shot('locked')
        assert '已配对的设备' not in b.text()
        time.sleep(1)
        assert 'caio 已锁定' in b.text(), 'it asked for the face although nobody was there'
        # When somebody comes back, it asks by itself, once.
        b('owner', False)
        b('js', "window.asked = 0; const get = navigator.credentials.get.bind(navigator.credentials); navigator.credentials.get = o => { asked++; return get(o) }")
        b('js', "Object.defineProperty(document, 'hidden', { value: true, configurable: true }); document.dispatchEvent(new Event('visibilitychange')); delete document.hidden; document.dispatchEvent(new Event('visibilitychange'))")
        time.sleep(2)
        assert b('js', 'asked') == 1 and 'caio 已锁定' in b.text(), (b('js', 'asked'), b.text())
        b('tap', '解锁')
        b.wait('没有解锁')
        b('owner', True)
        b('tap', '解锁')
        b.wait('已配对的设备')
        time.sleep(7)
        b('reload')
        b.wait('已配对的设备')  # without a tap
        # Two questions in a row.
        w.settings('hub', web={'listen': f'127.0.0.1:{port}', 'url': b.address, 'cert': cert + '.crt', 'key': cert + '.key', 'lock': '1h'})
        time.sleep(4)
        b('js', "location.hash = ''")
        b('reload')
        b.wait('批准')
        b('js', "[...document.querySelectorAll('.row')].find(r => r.textContent.includes('批准')).click()")
        until(lambda: b('js', "!!document.querySelector('textarea')"), 'there is no box')
        b('js', "const box = document.querySelector('textarea'); box.value = '你好'; box.dispatchEvent(new Event('input')); document.querySelector('.send').click(); box.blur()")
        until(lambda: w.typed(B, far='mac').endswith('你好\x1b[201~\r'), 'the message does not arrive', 30)
        b.wait('你好')
        w.tell(B, 'ask first-command;Yes;No', far='mac')
        b.wait('first-command')
        time.sleep(1)
        shot('question')
        chosen = f'{w.home}/mac/chosen-{B}'
        b('tap', 'Yes')
        until(lambda: os.path.exists(chosen), 'it was not answered')
        w.tell(B, 'ask rm \u202egpj.exe;Yes;No', far='mac')
        until(lambda: 'gpj.exe' in b.text(), b.text())
        b('tap', 'Yes')
        shot('too-soon')
        time.sleep(1.5)
        assert open(chosen).read() == 'Yes\n', 'a tap has answered what nobody can have read'
        assert '⟨U+202E⟩' in b.text(), b.text()
        shot('hidden')
        b('tap', 'Yes')
        until(lambda: open(chosen).read() == 'Yes\nYes\n', 'the second one cannot be answered')
        assert not b('problems')
    finally:
        b.close()


def shot(b, name):
    if os.environ.get('SHOTS'):
        time.sleep(0.4)
        b('shot', f'{os.environ["SHOTS"]}/{name}.png')


@also_sealed
def test_relay_phone_voice_and_files(w):
    """What is said becomes text in the box on a machine of the user, also after a failure. Pictures and files arrive on the
    machine of the session before the message, which names them."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    boxed(w, 'mac')
    mac = w.at('mac')
    w.history(B, '看图', far='mac')
    share(w)
    b = opened_page(w)
    try:
        b.wait('看图')
        assert not b('press', '语音输入'), 'no machine can recognise speech yet'
        b('press', '设置')
        b.wait('手机键盘上的麦克风')
        shot(b, 'dictation')
        b.leave()
        # The first attempt fails. The sharing process notices the settings by itself.
        w.settings('mac', speech=f'sh {mac}/hear')
        with open(f'{mac}/hear', 'w') as f:
            f.write(f'[ -e {mac}/ready ] || {{ touch {mac}/ready; echo broken >&2; exit 1; }}\nwc -c < "$1" > {mac}/heard; echo "$CAIO_HINT" >> {mac}/heard; echo 看一下这张图,谢谢')
        until(lambda: b('press', '语音输入'), 'there is no microphone', 25)
        b.wait('0:01')
        shot(b, 'search-listening')
        b('press', '取消')
        until(lambda: not b('js', "document.querySelector('.voice')"), 'it goes on listening')
        b('js', "[...document.querySelectorAll('.row')].find(r => r.textContent.includes('看图')).click()")
        until(lambda: b('press', '语音输入'), 'there is no microphone', 10)
        b.wait('0:02')
        shot(b, 'listening')
        b('press', '完成')
        b.wait('语音识别没有成功')
        shot(b, 'failed')
        b('press', '完成')
        text = lambda: b('js', "document.querySelector('textarea').value")
        until(lambda: text() == '看一下这张图，谢谢', text)
        size, hint = open(f'{mac}/heard').read().split('\n')[:2]
        assert int(size) > 2000 and '看图' in hint, (size, hint)
        assert not [d for d in os.listdir(f'{mac}/.local/state/caio') if d.startswith('speech-')], 'what was said is kept'
        b.leave()
        b('press', '设置')
        b.wait('由你的 mac 识别')
        shot(b, 'dictation-by-computer')
        b.leave()
        b.enter('看图')
        until(lambda: text() == '看一下这张图，谢谢', text)
        # A picture is made smaller, a large file goes in pieces.
        b('js', """(async () => { const c = document.createElement('canvas'); c.width = 3000; c.height = 1500; const g = c.getContext('2d'); g.fillStyle = '#c60'; g.fillRect(0, 0, 3000, 1500); for (let i = 0; i < 60000; i++) { g.fillStyle = `rgb(${i % 255},${i * 7 % 255},${i * 13 % 255})`; g.fillRect(Math.random() * 3000, Math.random() * 1500, 9, 9) }
            const png = await new Promise(d => c.toBlob(d, 'image/png')), data = new DataTransfer()
            data.items.add(new File([png], '屏幕 快照.png', { type: 'image/png' })); data.items.add(new File([new Uint8Array(1100000).fill(65)], 'a b$(x).txt', { type: 'text/plain' }))
            const input = document.querySelector('.plus input'); input.files = data.files; input.dispatchEvent(new Event('change')) })()""")
        until(lambda: b('js', "document.querySelectorAll('.file.ready').length") == 2, 'the files do not arrive', 20)
        shot(b, 'files')
        b('press', '发送')
        until(lambda: '看一下这张图，谢谢' in w.typed(B, far='mac'), 'the message does not arrive', 30)
        found = [os.path.join(d, f) for d, _, files in os.walk(f'{mac}/.local/state/caio/uploads') for f in files]
        names = sorted(os.path.basename(f) for f in found)
        assert names == ['a-b--x-.txt', '屏幕-快照.jpg'], names
        assert [os.path.getsize(f) for f in found if f.endswith('.txt')] == [1100000]
        until(lambda: w.typed(B, far='mac').endswith('\r'), 'it is not sent')
        b.wait('a-b--x-.txt')
        until(lambda: b('js', "document.querySelectorAll('.said').length") == 2 and '已送达' not in b.text(), b.text, 20)
        assert '/uploads/' not in b.text() and '[Image' not in b.text(), b.text()
        shot(b, 'sent')
        # A tap that comes too late for sending must not stop the work.
        w.tell(B, 'busy', far='mac')
        until(lambda: b('js', "!document.querySelector('.halt').hidden"), 'it cannot be stopped')
        b('js', "const box = document.querySelector('textarea'); box.value = '再来'; box.dispatchEvent(new Event('input'))")
        assert b('js', "document.querySelector('.halt').hidden")
        b('press', '发送')
        assert b('press', '中断')
        time.sleep(1.2)
        assert '\x1b' not in w.typed(B, far='mac').split('再来')[-1].replace('\x1b[201~', ''), 'the second tap has stopped it'
        assert not b('problems')
    finally:
        b.close()


@also_sealed
def test_relay_phone_voice_on_its_own_computer(w):
    """The computer that provides the page can recognise speech as well. It has no name there, as the only one."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    hub = w.at('hub')
    boxed(w, 'hub')
    w.history(B, '看图', far='hub')
    w.settings('hub', speech=f'echo 说给这台电脑; wc -c < "$1" > {hub}/heard; true')
    b = opened_page(w)
    try:
        b.wait('看图')
        until(lambda: b('js', "!!document.querySelector('.find .mic:not([hidden])')"), 'there is no microphone in the list', 15)
        b.enter('看图')
        until(lambda: b('press', '语音输入'), 'there is no microphone', 10)
        b.wait('0:01')
        b('press', '完成')
        text = lambda: b('js', "document.querySelector('textarea').value")
        until(lambda: text() == '说给这台电脑', text, 15)
        assert int(open(f'{hub}/heard').read()) > 1000
        assert not b('problems')
    finally:
        b.close()


def test_relay_phone_pairing_while_it_connects(w):
    """An answer from before the pairing that arrives after it does not count."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    w.history(B, '看图', far='hub')
    b = opened_page(w, before="""{ const real = fetch; let paired; const then = new Promise(done => { paired = done }); window.early = 0
        window.fetch = async (path, o) => {
          const r = await real(path, o)
          if (path === '/api/pair') setTimeout(paired, 500)
          if (r.status === 401) { early++; await then }
          return r
        } }""")
    try:
        b.wait('看图')
        time.sleep(1)
        assert '看图' in b.text(), b.text()
        assert not b('js', 'early'), 'the page asks for news before it is paired'
        assert not b('problems')
    finally:
        b.close()


def test_relay_phone_interruptions(w):
    """Whatever comes between, nothing that was said, written or picked is lost, and the microphone does not stay on."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    boxed(w, 'mac')
    mac = w.at('mac')
    w.history(B, '看图', far='mac')
    w.settings('mac', speech=f'sh {mac}/hear')
    with open(f'{mac}/hear', 'w') as f:
        f.write('echo 说过的话')
    share(w)
    b = opened_page(w)
    text, enter, write, leave = b.box, lambda: b.enter('看图'), b.box, b.leave
    busy = lambda: b('js', b.module('outbox') + ".then(m => m.busy())")
    pick = lambda script: b('js', """(async () => { const data = new DataTransfer(), add = (parts, name, type) => data.items.add(new File(parts, name, { type }))
        %s; const input = document.querySelector('.plus input'); input.files = data.files; input.dispatchEvent(new Event('change')) })()""" % script)
    try:
        b.wait('看图')
        enter()
        until(lambda: b('js', "!!document.querySelector('.mic') && !document.querySelector('.mic').hidden"), 'there is no microphone', 25)
        # Two quick taps, and the page is left while the browser still asks for permission.
        b('js', """window.tracks = []; window.real = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices)
            navigator.mediaDevices.getUserMedia = async o => { const s = await real(o); tracks.push(...s.getTracks()); await new Promise(d => window.allow = d); return s }""")
        b('press', '语音输入'), b('press', '语音输入')
        until(lambda: b('js', 'tracks.length'), 'nobody listens')
        leave()
        b('js', 'allow(); navigator.mediaDevices.getUserMedia = async o => { const s = await real(o); tracks.push(...s.getTracks()); return s }')
        until(lambda: b('js', "tracks.every(t => t.readyState === 'ended')"), 'the microphone stays on')
        assert b('js', 'tracks.length') == 1 and not busy()
        # The page is left in the middle of a sentence.
        enter()
        write('写了一半')
        b('press', '语音输入')
        b.wait('0:01')
        assert busy()
        leave()
        assert b('js', "tracks.every(t => t.readyState === 'ended')")
        enter()
        until(lambda: text() == '写了一半说过的话', text)
        # A call ends the recording.
        write('')
        b('press', '语音输入')
        b.wait('0:01')
        b('js', "tracks.at(-1).stop()")
        until(lambda: text() == '说过的话', text)
        assert not busy()
        # Files go on arriving after the page was left and while the machine cannot be reached. What is transparent becomes white.
        b('js', """window.held = []; const send = fetch; window.fetch = (path, o) => path === '/api/upload' && window.cut ? Promise.resolve(new Response(JSON.stringify({ error: cut }), { status: 502 })) : send(path, o); window.cut = 'this machine is not connected'""")
        pick("""const c = document.createElement('canvas'); c.width = 1600; c.height = 1200; const g = c.getContext('2d'); for (let i = 0; i < 90000; i++) { g.fillStyle = `rgb(${i % 255},${i * 7 % 255},${i * 13 % 255})`; g.fillRect(400 + Math.random() * 1200, 300 + Math.random() * 900, 5, 5) }
            add([await new Promise(d => c.toBlob(d, 'image/png'))], 'a.png', 'image/png'); add(['b'], 'b.txt', 'text/plain'); add(['c'], 'c.txt', 'text/plain')""")
        until(lambda: b('js', "document.querySelectorAll('.file').length") == 3, 'not all are shown at once')
        assert b('js', "document.querySelector('.send').disabled") and busy()
        white = "(async () => { const p = document.querySelector('.file img'); if (!p) return ''; const c = document.createElement('canvas'); c.width = c.height = 1; c.getContext('2d').drawImage(p, 0, 0); return [...c.getContext('2d').getImageData(0, 0, 1, 1).data].join() })()"
        until(lambda: b('js', white) == '255,255,255,255', lambda: b('js', white))
        shot(b, 'waiting-files')
        leave()
        b('js', "window.cut = ''")
        until(lambda: not busy(), 'they are not sent')
        enter()
        until(lambda: b('js', "document.querySelectorAll('.file.ready').length") == 3 and text() == '说过的话', lambda: (text(), b.text()))
        b('js', "document.querySelectorAll('.file button')[1].click()")
        b('reload')
        until(lambda: b('js', "[...document.querySelectorAll('.file.ready .called')].map(e => e.textContent).join()") == 'a.jpg,c.txt' and text() == '说过的话', lambda: (text(), b.text()), 20)
        b('press', '发送')
        until(lambda: w.typed(B, far='mac').endswith('\r') and '说过的话' in w.typed(B, far='mac'), 'the message does not arrive', 30)
        assert '/c.txt' in w.typed(B, far='mac') and '/b.txt' not in w.typed(B, far='mac')
        until(lambda: '草稿' not in b.text() and text() == '' and not b('js', "document.querySelectorAll('.file').length"), b.text)
        assert not b('problems')
    finally:
        b.close()


def test_relay_phone_other_id(w):
    """A session gets another id with /clear, and a new one gets it late. What was written, said and picked for it stays with it,
    and a message that comes back finds its box."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    boxed(w, 'mac')
    mac = w.at('mac')
    w.history(A, '老对话', far='mac', age=9000)
    w.history(B, '看图', far='mac')
    w.settings('mac', speech='echo 说过的话; :')
    share(w)
    b = opened_page(w)
    sessions = lambda what: b('js', b.module('state') + ".then(m => [...m.state.sessions.values()].filter(s => s.h).map(s => %s))" % what)
    refuse = lambda why, ms: b('js', """window.real ||= fetch; window.fetch = (path, o) => path === '/api/act' && %s ? new Promise(d => setTimeout(() => d(new Response(JSON.stringify({ error: %s, screen: {} }), { status: 409 })), %d)) : real(path, o)""" % (json.dumps(bool(why)), json.dumps(why), ms))
    try:
        b.wait('看图')
        b.enter('老对话')
        b.box('老对话的草稿')
        b.leave()
        b.enter('看图')
        b.box('先开起来')
        b('press', '发送')
        until(lambda: w.typed(B, far='mac').endswith('\r'), 'it does not arrive', 30)
        w.tell(B, 'idle', far='mac')
        # The message comes back after /clear.
        refuse('the session did not take the text', 3000)
        b.box('重要的一段话')
        b('press', '发送')
        w.tell(B, 'clear ' + C, far='mac')
        until(lambda: C in sessions('s.i'), 'no other id', 15)
        until(lambda: b.box() == '重要的一段话', b.text)
        # Another conversation begins while its page is closed, and then the old one, which has a draft of its own.
        b.leave()
        w.tell(C, 'clear ' + B, far='mac')
        until(lambda: B in sessions('s.i'), 'no other id', 15)
        b('js', b.module('state') + ".then(m => { location.hash = '#s=' + encodeURIComponent([...m.state.sessions.values()].find(s => s.h).k) })")
        until(lambda: b.box() == '重要的一段话', b.box)
        w.tell(B, 'clear ' + A, far='mac')
        until(lambda: b.box() == '老对话的草稿\n重要的一段话', b.box, 15)
        b('reload')
        until(lambda: b.box() == '老对话的草稿\n重要的一段话', b.box, 15)
        # A new session, which takes a while to get its id. Something is said meanwhile, and the first message comes back.
        b.leave()
        os.makedirs(f'{mac}/other')
        for f in ('.slow', '.box'):
            open(f'{mac}/other/{f}', 'w').close()
        refuse('the message is in the prompt box, but was not sent', 5000)
        b('press', '新建')
        until(lambda: b('js', "!!document.querySelector('.view.new')"), 'no form')
        b('js', "[...document.querySelectorAll('.chip')].find(c => c.textContent === 'mac')?.click(); (() => { const i = document.querySelector('.view.new input'); i.value = '~/other'; i.dispatchEvent(new Event('input')) })()")
        until(lambda: b('js', "(() => { const r = [...document.querySelectorAll('.view.new .row')].find(r => r.textContent.includes('~/other')); r?.click(); return !!r })()"), b.text)
        until(lambda: b('js', "!!document.querySelector('.view.chat textarea') && !document.querySelector('footer').hidden"), b.text, 15)
        assert '' in sessions('s.i || ""'), 'it has its id already'
        b.box('第一句')
        b('press', '发送')
        until(lambda: b('press', '语音输入'), 'there is no microphone')
        until(lambda: '' not in sessions('s.i || ""'), 'it gets no id', 15)
        key = next(k for k, d in sessions('[s.k, s.d]') if d.endswith('other'))
        b.leave()
        b('js', 'location.hash = "#s=" + encodeURIComponent(%s)' % json.dumps(key))
        until(lambda: b.box() in ('第一句\n说过的话', '说过的话第一句', '第一句说过的话'), b.box, 20)
        # It ends before there is a conversation. What was not sent can still be copied.
        w.tell(next(i for i, d in sessions('[s.i, s.d]') if d.endswith('other')), 'exit', far='mac')
        b.wait('复制没有发出的文字')
        shot(b, 'not-sent')
        assert '第一句' in b.text(), b.text()
        assert not b('problems')
    finally:
        b.close()


def test_relay_phone_versions(w):
    """Scripts and styles have the version of the page in their address, because browsers do not always ask whether they have changed."""
    share(w)
    p = Phone(w).pair()
    code, index, r = p.raw('GET', '/')
    names = re.findall(r'(?:src|href)="([^"]+\.(?:js|css))"', index)
    version = names[0].split('/')[2]
    folder = os.path.join(os.path.dirname(os.path.dirname(os.path.abspath(__file__))), 'internal/web/app')
    assert r.getheader('Cache-Control') == 'no-cache' and p.sessions()['version'] == version, (code, version)
    assert {n.rsplit('/', 1)[0] for n in names} == {f'/v/{version}'}, names
    assert {n.rsplit('/', 1)[1] for n in names} == {n for n in os.listdir(folder) if n.endswith(('.js', '.css'))} - {'sw.js', 'paper.js'}, 'a file is not loaded at once'  # PDFs are rare, and what draws them is large
    get = lambda path: (lambda c, text, r: (c, r.getheader('Cache-Control')))(*p.raw('GET', path))
    assert all(get(n) == (200, 'max-age=31536000, immutable') for n in names), names
    assert get('/v/older/app.js') == (200, 'no-store'), 'what comes instead of an old file would be kept'
    assert get('/sw.js') == (200, 'no-cache') and get('/manifest.webmanifest') == (200, 'no-cache')
    assert [get(n)[0] for n in ('/index.html', '/v/', f'/v/{version}/', f'/v/{version}/none.js', '/none')] == [404] * 5
    assert p.raw('GET', '/sw.js', headers={'If-None-Match': f'"{version}"'})[0] == 304


@also_sealed
def test_relay_phone_look(w):
    """Light and dark follow the phone until something else is chosen, which stays."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    boxed(w, 'mac')
    w.history(B, '看图', far='mac')
    share(w)
    b = opened_page(w)
    look = lambda: b('js', "[getComputedStyle(document.body).backgroundColor, document.querySelector('meta[name=theme-color]').content, getComputedStyle(document.documentElement).colorScheme]")
    light, dark = ['rgb(246, 246, 244)', '#f6f6f4', 'light'], ['rgb(15, 16, 18)', '#0f1012', 'dark']
    chosen = lambda: b('js', "document.querySelector('.choose [aria-checked=true]').textContent")
    try:
        b.wait('看图')
        for system, colours in ('dark', dark), ('light', light):
            b('system', system)
            until(lambda: look() == colours, look)
        b('press', '设置')
        b.wait('caio ')
        shot(b, 'look-light')
        assert chosen() == '跟随系统', chosen()
        b('tap', '深色')
        until(lambda: look() == dark and chosen() == '深色', look)
        shot(b, 'look-dark')
        b('reload')
        b.wait('检查更新')
        assert look() == dark and chosen() == '深色', look()
        b('system', 'dark')
        b('tap', '浅色')
        until(lambda: look() == light, look)
        b('tap', '跟随系统')
        until(lambda: look() == dark, look)
        assert not b('problems')
    finally:
        b.close()


@also_sealed
def test_relay_phone_new_version(w):
    """The page starts again for a new version of caio, but not while something would be lost."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    boxed(w, 'mac')
    mac = w.at('mac')
    w.history(B, '看图', far='mac')
    w.settings('mac', speech=f'[ -e {mac}/ready ] || exit 1; echo 说过的话; :')
    share(w)
    b = opened_page(w)
    update = lambda: b('js', f"window.same = true; {b.module('state')}.then(m => {{ m.state.version = 'older' }}).then(() => {b.module('server')}).then(m => m.connect())")
    same = lambda: b('js', 'window.same === true')
    try:
        b.wait('看图')
        b.enter('看图')
        until(lambda: b('press', '语音输入'), 'there is no microphone', 25)
        b.wait('0:01')
        b('press', '完成')
        b.wait('语音识别没有成功')
        update()
        time.sleep(2)
        assert same(), 'the recording is gone'
        open(f'{mac}/ready', 'w').close()
        b('press', '完成')
        until(lambda: b.box() == '说过的话', b.box)
        b.leave()
        until(lambda: not same() and '看图' in b.text(), 'the new version does not come')
        b.enter('看图')
        until(lambda: b.box() == '说过的话', b.box)
        # A pull at the list asks for everything again, but only if it goes far enough, and brings a new version, too.
        b.leave()
        older = lambda: b('js', f"window.same = true; localStorage.removeItem('renewed'); {b.module('state')}.then(m => {{ m.state.version = 'older' }})")
        older()
        b('pull', 60)
        b('release')
        time.sleep(1.5)
        assert same(), 'a small movement is enough'
        b('pull', 200)
        shot(b, 'pulled')
        b('release')
        until(lambda: not same() and '看图' in b.text(), 'pulling does nothing')
        b('js', 'window.same = true')
        b('pull', 200)
        b('release')
        until(lambda: b('js', "!!document.querySelector('.pull.turning')"), 'it does not show that it works')
        until(lambda: not b('js', "document.querySelector('.pull.turning')"), 'it does not end')
        assert same() and '看图' in b.text(), 'it starts again without a new version'
        b('press', '设置')
        b.wait('检查更新')
        b('tap', '检查更新')
        b.wait('已经是最新的')
        # Something on the way that brings the old page again and again must not make it start all the time.
        older()
        b('tap', '检查更新')
        until(lambda: not same(), 'the new version does not come')
        b.wait('检查更新')
        b('js', f"window.same = true; {b.module('state')}.then(m => {{ m.state.version = 'older' }})")
        b('tap', '检查更新')
        b.wait('有新版本')
        assert same(), 'it starts again and again'
        assert not b('problems')
    finally:
        b.close()


@also_sealed
def test_relay_phone_watch_only(w):
    """A machine that only lets others watch offers nothing that it would refuse, and a path that was never sent is refused."""
    if not (Browser.CHROME and shutil.which('node')):
        return
    boxed(w, 'mac')
    w.history(B, '只能看', far='mac')
    w.settings('mac', speech='echo x')
    share(w, '--watch')
    b = opened_page(w)
    try:
        b.wait('只能看')
        assert not b('press', '语音输入'), 'speech would be refused'
        b.enter('只能看')
        b.wait('只允许查看')
        assert b('js', "document.querySelector('footer').hidden")
        # The question of a running session can be read, but its answers are no buttons.
        w.caio('new', 'claude', f'{w.at("mac")}/work', far='mac')
        until(lambda: [v for v in w.ls('mac') if v.get('host') and v.get('id')], 'it does not start', 20)
        sid = next(v['id'] for v in w.ls('mac') if v.get('host'))
        w.tell(sid, 'say 在跑的', 'ask Bash command|make all;Yes;No', far='mac')
        b.leave()
        b.wait('make all', 25)
        assert b('js', "[...document.querySelectorAll('.choice')].every(c => c.disabled)") and '请到电脑上回答' in b.text(), b.text()
        until(lambda: '在跑的' in b.text(), b.text, 10)
        shot(b, 'watch-only')
        b.enter('在跑的')
        b.wait('make all')
        assert b('js', "document.querySelector('footer').hidden")
        b('press', '更多')
        b.wait('终端画面')
        assert '关闭会话' not in b.text(), b.text()
        time.sleep(0.5)  # until it has slid in
        b('tap', '终端画面')
        until(lambda: b('js', "!!document.querySelector('.view.screen')"), 'the screen does not open')
        until(lambda: b('js', "document.querySelector('.keys').hidden"), 'it offers keys')
    finally:
        b.close()


def test_relay_phone_devices(w):
    """The terminal lists the phones and takes the access from one, also on the server and while its page is open."""
    p = Phone(w, url='https://caio.example', lock='1h').pair()
    lost, key = p.cookie, Passkey(w)
    code, _, r = p.raw('POST', '/api/unlock', key.answer(p.api('/api/challenge', {})))
    lost += '; ' + r.getheader('Set-Cookie').split(';')[0]
    p.code = json.loads(w.caio('phone', '--json', far='hub').stdout)['code']
    p.pair()
    r = w.caio('phone', 'hub', '--devices')
    lines = [line.split() for line in r.stdout.splitlines() if ' test ' in line]
    assert len(lines) == 2 and '已设置解锁' in lines[0] and '还没有设置解锁' in lines[1], r
    r = w.caio('phone', '--devices', '--json', far='hub')
    stored = json.load(open(f'{w.home}/hub/.local/state/caio/web-r/devices.json'))
    assert not any(v['hash'] in r.stdout or v.get('key', v['hash']) in r.stdout for v in stored), r.stdout
    c = http.client.HTTPConnection('127.0.0.1', p.port, timeout=20)
    c.request('GET', '/api/events', headers={'Cookie': lost})
    events = c.getresponse()
    assert b'"all":true' in events.readline()
    assert w.caio('phone', 'hub', '--remove', 'wrong').returncode
    r = w.caio('phone', 'hub', '--remove', lines[0][0])
    assert r.returncode == 0 and lines[0][0] not in r.stdout and lines[1][0] in r.stdout, r
    assert p.raw('GET', '/api/settings', headers={'Cookie': lost})[0] == 401
    began = time.time()
    events.read()
    assert time.time() - began < 12, 'the open page still hears everything'
    assert p.api('/api/lock') == {'locked': True}, 'the other one is gone, too'
    assert w.caio('phone', '--lock', '5', far='hub').returncode
    w.caio('phone', '--lock', 'off', far='hub')
    until(lambda: p.raw('GET', '/api/settings')[0] == 200, 'the lock is still there')


@also_sealed
def test_relay_phone_files(w):
    """Only files that were sent can be named in a message."""
    boxed(w, 'hub')
    w.history(A, '收文件', far='hub')
    p = Phone(w).pair()
    p.session('收文件')
    host = p.api('/api/open', {'m': '', 'once': 'x', 'cli': 'claude', 'id': A})['host']
    until(lambda: p.api(f'/api/screen?m=&host={quote(host)}').get('ready'), 'it is not ready', 20)
    piece = lambda name, data, at=0, id='0123456789abcdef', **more: p.api('/api/upload', {'m': '', 'id': id, 'name': name, 'at': at, 'data': base64.b64encode(data).decode()}, **more)
    path = piece('../../x\n\x1b[2J.txt', b'hello ')['path']
    long = piece('Attention Is All You Need - Vaswani et al - NeurIPS 2017 - camera ready version 3.pdf', b'x', id='fedcba9876543210')['path']
    assert re.fullmatch(re.escape(w.at('hub')) + r'/.local/state/caio/uploads/0123456789abcdef/[\w.-]+', path), path
    assert piece('../../x\n\x1b[2J.txt', b'world', 6)['path'] == path and open(path).read() == 'hello world'
    assert 'missing' in piece('y', b'z', 5, expect=409)['error']
    assert 'bad upload' in piece('y', b'z', id='../../..', expect=409)['error']
    act = lambda once, files, expect: p.api('/api/act', {'m': '', 'once': once, 'action': {'host': host, 'text': '看', 'files': files}}, expect)
    for i, bad in enumerate(('/etc/hosts', path + '\n', path + '/../../../list.json', os.path.dirname(path) + '/none', f'{w.at("hub")}/.local/state/caio/uploads/0123456789abcdef')):
        assert 'has not been sent' in act(f'bad{i}', [bad], 409)['error'], bad
    act('good', [path, long], 200)
    until(lambda: path in w.typed(A, far='hub'), lambda: repr(w.typed(A, far='hub')))


@also_sealed
def test_relay_phone_agy(w):
    """agy draws its questions in its own way, and keeps pictures above its prompt box, where they must not be overlooked."""
    stub(f'{w.at("hub")}/bin/agy', f'exec {sys.executable} {os.path.dirname(os.path.abspath(__file__))}/standin_agy.py "$@"')
    w.settings('hub', commands={'agy': f'{w.at("hub")}/bin/agy'})
    share(w)
    p = Phone(w).pair()
    work = w.at('hub') + '/work'
    until(lambda: any(m['online'] and m['name'] == '' for m in p.sessions().get('machines', [])), 'the machine is not there')
    s = {'m': '', 'h': p.api('/api/open', {'m': '', 'once': 'x', 'cli': 'agy', 'dir': work})['host']}
    q = p.question(s, 'Do you trust')
    assert q['text'].startswith('Accessing workspace:') and not q.get('cut') and q['choices'][0]['text'] == 'Yes, I trust this folder', q
    p.act(s, choice=0, mark=q['mark'])
    until(lambda: p.screen(s).get('ready'), lambda: p.screen(s))
    picture = lambda n: p.api('/api/upload', {'m': '', 'id': n * 16, 'name': '图.png', 'at': 0, 'data': 'eA=='})['path']
    found = lambda: next((v for v in p.sessions()['set'] if v.get('h') == s['h']), {})
    entries = lambda: [(e['kind'], e['text']) for e in p.api(f'/api/timeline?m=&cli=agy&id={found()["i"]}')['entries']] if found().get('i') else []
    p.act(s, text='两张图', files=[picture('a'), picture('b')])
    until(lambda: entries() == [('user', '[Image] [Image] 两张图'), ('agent', '收到')], entries)
    p.act(s, text='', files=[picture('a')])
    until(lambda: entries()[2:] == [('user', '[Image]'), ('agent', '收到')], entries)
    # One that somebody has put there on the computer does not go along unnoticed.
    subprocess.run(['tmux', '-u', '-L', 'r', 'set-buffer', picture('a') + ' ', ';', 'paste-buffer', '-p', '-t', f'={s["h"]}:'], env={**w.env, 'TMUX_TMPDIR': w.at('hub') + '/tmux'}, check=True)
    until(lambda: p.screen(s).get('draft') == '[📎 1]', lambda: p.screen(s))
    assert p.act(s, 409, text='别的')['error'] == 'there is unsent text in the prompt box'
    p.act(s, text='一起', join=True)
    until(lambda: entries()[4:] == [('user', '[Image] 一起'), ('agent', '收到')], entries)
    for name, choice in ('yes', 0), ('no', 3):
        p.act(s, text=f'touch {name}')
        q = p.question(s, f'touch {name}')
        until(lambda: found().get('s') == 'waiting', found)
        assert [c['text'] for c in q['choices']][::3] == ['Yes, run command', 'No, cancel'] and not q.get('cut'), q
        p.act(s, choice=choice, mark=q['mark'])
        until(lambda: found().get('s') == 'idle', found)
    assert os.path.exists(f'{work}/yes') and not os.path.exists(f'{work}/no')


def test_relay_phone_codex(w):
    """On a terminal that tells its colours, Codex draws its prompt box without rules, on a background of its own. Questions and
    the messages of the past have the same one."""
    stub(f'{w.at("hub")}/bin/codex', f'exec {sys.executable} {os.path.dirname(os.path.abspath(__file__))}/standin_codex.py "$@"')
    w.settings('hub', commands={'codex': f'{w.at("hub")}/bin/codex'})
    share(w)
    p = Phone(w).pair()
    until(lambda: any(m['online'] and m['name'] == '' for m in p.sessions().get('machines', [])), 'the machine is not there')
    for look in 'dark', 'light':
        work = f'{w.at("hub")}/work/{look}'
        os.makedirs(work)
        open(f'{work}/.{look}', 'w').close()
        heard = lambda: open(f'{work}/heard').read().split('\0')[:-1] if os.path.exists(f'{work}/heard') else []
        s = {'m': '', 'h': p.api('/api/open', {'m': '', 'once': look, 'cli': 'codex', 'dir': work})['host']}
        until(lambda: p.screen(s).get('ready') and not p.screen(s).get('draft'), lambda: p.screen(s))
        p.act(s, text='你好')
        p.act(s, text='两行\n› 第二行')
        assert heard() == ['你好', '两行\n› 第二行'], heard()
        subprocess.run(['tmux', '-u', '-L', 'r', 'set-buffer', '电脑上的', ';', 'paste-buffer', '-p', '-t', f'={s["h"]}:'], env={**w.env, 'TMUX_TMPDIR': w.at('hub') + '/tmux'}, check=True)
        until(lambda: p.screen(s).get('draft') == '电脑上的', lambda: p.screen(s))
        assert p.act(s, 409, text='别的')['error'] == 'there is unsent text in the prompt box'
        p.act(s, text='，一起', join=True)
        assert heard()[2:] == ['电脑上的，一起'], heard()
        for name, choice in ('yes', 0), ('no', 2):
            p.act(s, text=f'touch {name}')
            q = p.question(s, f'touch {name}')
            assert q['text'].startswith('Would you like to run') and not q.get('cut') and len(q['choices']) == 3, q
            assert p.act(s, 409, text='别的')['error'] == 'the session asks a question, answer it first'
            p.act(s, choice=choice, mark=q['mark'])
            until(lambda: p.screen(s).get('ready'), lambda: p.screen(s))
        assert os.path.exists(f'{work}/yes') and not os.path.exists(f'{work}/no') and len(heard()) == 5, heard()


@also_sealed
def test_relay_phone_hidden_characters(w):
    """What cannot be seen in a command is written out, and does not keep the question from being answered."""
    boxed(w, 'mac')
    w.history(B, '反转\u202e标题', far='mac')
    share(w)
    p = Phone(w).pair()
    s = p.session('反转标题')
    s['h'] = p.api('/api/open', {'m': s['m'], 'once': 'x', 'cli': 'claude', 'id': B})['host']
    until(lambda: p.screen(s).get('ready'), 'it does not start', 25)
    w.tell(B, 'ask rm \u202egpj.\u2066 a\u200bb \ufeff\u00ad👨\u200d👩 好;Ye\u200bs;No', far='mac')
    until(lambda: p.screen(s).get('question'), p.screen(s))
    q = p.screen(s)['question']
    assert 'rm ⟨U+202E⟩gpj.⟨U+2066⟩ a⟨U+200B⟩b ⟨U+FEFF⟩⟨U+00AD⟩👨\u200d👩 好' in q['text'] and q['choices'][0]['text'] == 'Ye⟨U+200B⟩s', q
    assert '\u202e' not in p.screen(s)['text']
    p.act(s, choice=0, mark=q['mark'])
    until(lambda: os.path.exists(f'{w.home}/mac/chosen-{B}'), 'nothing was chosen')


@also_sealed
def test_relay_phone_notifications(w):
    """A phone hears of a session that waits, but not if it is answered in time, and nobody on the way can read it."""
    boxed(w, 'mac')
    w.history(B, '绝密项目', far='mac')
    w.history(C, '马上回答', far='mac')
    share(w)
    p = Phone(w).pair()
    got = []

    class Service(http.server.BaseHTTPRequestHandler):
        def do_POST(self):
            got.append((self.path, dict(self.headers), self.rfile.read(int(self.headers['Content-Length']))))
            self.send_response(410 if self.path == '/gone' else 201)
            self.end_headers()

        def log_message(self, *_):
            pass

    service = http.server.HTTPServer(('127.0.0.1', 0), Service)
    threading.Thread(target=service.serve_forever, daemon=True).start()
    keys = {'p256dh': 'BCVxsr7N_eNgVRqvHtD0zTZsEc6-VV-JvLexhqUzORcxaOzi6-AYWXvTBHm4bjyPjs7Vd8pZGH6SRpkNtoIAiw4', 'auth': 'BTBZMqHH6r4Tts7J_aSIgg'}
    at = f'http://127.0.0.1:{service.server_port}'
    for bad in ({'endpoint': 'http://example.com/x', 'keys': keys}, {'endpoint': at, 'keys': {**keys, 'auth': 'x'}}):
        p.api('/api/push', {'subscription': bad}, 400)
    p.api('/api/push', {'subscription': {'endpoint': at + '/phone', 'keys': keys}})
    p.api('/api/push', {'test': True})
    assert len(got) == 1, got
    for title, sid in (('绝密项目', B), ('马上回答', C)):
        s = p.session(title)
        s['h'] = p.api('/api/open', {'m': s['m'], 'once': sid, 'cli': 'claude', 'id': sid})['host']
        until(lambda: p.screen(s).get('ready'), 'it does not start', 25)
    time.sleep(1.5)
    w.tell(B, 'ask ls;Yes;No', far='mac')
    w.tell(C, 'ask ls;Yes;No', far='mac')
    time.sleep(3)
    p.act(s, choice=0, mark=p.screen(s)['question']['mark'])
    until(lambda: len(got) > 1, 'no notification', 20)
    time.sleep(3)
    assert len(got) == 2, 'the answered one was announced, too'
    path, headers, body = got[1]
    assert path == '/phone' and headers['Content-Encoding'] == 'aes128gcm' and headers['Authorization'].startswith('vapid t='), headers
    assert '绝密'.encode() not in body, 'the text can be read on the way'
    # A service that no longer knows the phone is not asked again.
    p.api('/api/push', {'subscription': {'endpoint': at + '/gone', 'keys': keys}})
    w.tell(C, 'ask ls;Yes;No', far='mac')
    until(lambda: not any(d.get('push') for d in p.api('/api/settings')['devices']), 'it is still subscribed', 25)
