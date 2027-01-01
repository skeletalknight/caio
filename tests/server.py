#!/usr/bin/env python3
"""Tests sharing over a real server: this computer plays the laptop that joins it, a machine behind that laptop, and the
computer and the phone that use both through the server.

The CLIs are stand-ins, and on the server everything happens in a home directory of its own below /tmp, which is removed
afterwards. So real sessions are neither read nor shown.

    tests/server.py my-server
"""

import os
import signal
import subprocess
import sys
import time
from urllib.parse import quote

from phone import Sealed
from world import B, C, World, free_port, until


class Relay(World):
    def __init__(self, server):
        super().__init__('relay', others=('mac', 'deep'))
        self.server, self.there = server, f'/tmp/caio-relay-{os.getpid()}'
        path = f'{self.home}/bin/ssh'
        text = open(path).read()
        # What goes to the server really goes there, but to another home directory.
        text = text.replace('to=$1; shift\n', f'''to=$1
if [ "$to" = {server} ]; then
  n=$(( $# - 1 )); options=("${{all[@]:0:${{#all[@]}}-$#}}")
  exec /usr/bin/ssh "${{options[@]}}" {server} "mkdir -p {self.there}; export HOME={self.there} XDG_STATE_HOME= XDG_CONFIG_HOME= XDG_CACHE_HOME= TMUX_TMPDIR={self.there}; ${{*:2}}"
fi
shift
''').replace('#!/bin/bash\n', '#!/bin/bash\nall=("$@")\n')
        with open(path, 'w') as f:
            f.write(text)

    def on_server(self, script):
        return subprocess.run(['/usr/bin/ssh', '-o', 'BatchMode=yes', self.server, script], capture_output=True, text=True).stdout.strip()

    def close(self):
        super().close()
        assert self.there.startswith('/tmp/caio-relay-')
        self.on_server(f'TMUX_TMPDIR={self.there} tmux -L r kill-server 2>/dev/null; sleep 1; rm -rf {self.there}')


class FarPhone(Sealed):
    """A phone that reaches the laptop through the server, which only passes it on. What a web server would do there, ssh does."""

    def __init__(self, w):
        there, port = 20000 + os.getpid() % 20000, free_port()
        w.on_server(f"mkdir -p {w.there}/.config/caio; echo '{{\"web\": {{\"relay\": true, \"listen\": \"127.0.0.1:{there}\"}}}}' > {w.there}/.config/caio/config.json")
        self.tunnel = subprocess.Popen(['/usr/bin/ssh', '-N', '-o', 'BatchMode=yes', '-L', f'{port}:127.0.0.1:{there}', w.server])
        super().__init__(w, 'mac', port=port, server=w.server)


def phone(w):
    """Answers and sends from the phone."""
    began = time.time()
    p = FarPhone(w)
    print(f'ok   the laptop opens a door on the server ({time.time() - began:.1f} s)')
    try:
        p.pair()
        times = []
        for _ in range(9):
            t = time.time()
            p.ask(renew=True)
            p.api('/api/lock')
            times.append(time.time() - t)
        print(f'ok   connecting anew and asking something takes {sorted(times)[4] * 1000:.0f} ms')
        entries = p.api(f'/api/timeline?m=&cli=claude&id={F}')['entries']
        p.big = entries[-1]['files'][0]
        for title, sid, far in (('手机上打开的', D, 'mac'), ('手机上打开的更里面的', E, 'deep')):
            s = p.session(title, 30)
            s['h'] = p.api('/api/open', {'m': s['m'], 'once': sid, 'cli': 'claude', 'id': sid})['host']
            until(lambda: p.screen(s).get('ready'), 'it does not start', 20)
            t = time.time()
            p.act(s, text='你好，手机')
            sent = time.time() - t
            until(lambda: w.typed(sid, far=far) == '\x1b[200~你好，手机\x1b[201~\r', repr(w.typed(sid, far=far)))
            w.tell(sid, 'ask Bash command||make deploy;Yes;No', far=far)
            until(lambda: p.screen(s).get('question'), 'no question')
            t = time.time()
            p.act(s, choice=1, mark=p.screen(s)['question']['mark'])
            print(f'ok   the phone sends to {far} in {sent:.1f} s and answers in {time.time() - t:.1f} s')
            assert open(f'{w.at(far)}/chosen-{sid}').read() == 'No\n'
        print(f'ok   the phone has done all that over the server ({time.time() - began:.1f} s)')
        t = time.time()
        size = len(p.bytes(f'/api/file?m=&path={quote(p.big["path"])}&key={p.big["key"]}')[1])
        print(f'ok   a file of {size / 1e6:.0f} MB arrives in {time.time() - t:.1f} s')
    finally:
        p.tunnel.terminate()


D, E, F = (c * 8 + '-0000-4000-8000-000000000000' for c in 'def')


def main():
    if len(sys.argv) != 2:
        sys.exit(__doc__)
    server = sys.argv[1]
    w = Relay(server)

    def step(name, since):
        print(f'ok   {name} ({time.time() - since:.1f} s)', flush=True)

    try:
        w.settings(machines=[server])
        w.settings('mac', machines=['deep'], name='mac')
        w.history(B, 'Mac 上的', far='mac')
        w.history(C, '最里面的', far='deep')
        for sid, title, far in ((D, '手机上打开的', 'mac'), (E, '手机上打开的更里面的', 'deep')):
            os.makedirs(f'{w.at(far)}/box')
            open(f'{w.at(far)}/box/.box', 'w').close()
            w.history(sid, title, cwd=f'{w.at(far)}/box', far=far)
        with open(f'{w.at("mac")}/work/big.pdf', 'wb') as f:
            f.write(os.urandom(5 << 20))
        w.history(F, '一个文件', far='mac', extra=({'type': 'assistant', 'message': {'role': 'assistant', 'content': [{'type': 'text', 'text': '见 `big.pdf`'}]}, 'cwd': f'{w.at("mac")}/work'},))
        t = time.time()
        r = w.caio('share', 'add', server, far='mac')
        assert '已连接，那边叫 mac' in r.stdout, r
        step('the laptop joins the server, which receives the program first', t)
        t = time.time()
        w.start()
        for title in ('Mac 上的', '最里面的'):
            w.wait('the list', w.left, title, 40)
        step('another computer sees the laptop and the machine behind it', t)
        for title, sid, far in (('Mac 上的', B, 'mac'), ('最里面的', C, 'deep')):
            t = time.time()
            w.open(title)
            w.wait('its interface', w.right, f'stand-in {sid[:8]}', 30)
            step(f'a session opens on {far}', t)
            w.key('C-\\')
            times = []
            for letter in '中文abcdefgh':
                before = w.typed(sid, far=far)
                t = time.time()
                w.tmux('send-keys', '-t', '=t:', '-l', letter)
                until(lambda: w.typed(sid, far=far) == before + letter, 'a key got lost', 10)
                until(lambda: letter in w.right(), 'nothing appears', 10)
                times.append(time.time() - t)
            print(f'ok   typing on {far} and seeing it takes {sorted(times)[len(times) // 2] * 1000:.0f} ms, at most {max(times) * 1000:.0f}')
            w.key('C-\\')
        t = time.time()
        w.key('C-\\', 'M-Up')
        w.wait('the other one', w.right, f'stand-in {B[:8]}', 20)
        step('the shortcut changes to the session on the laptop', t)
        time.sleep(3)
        t = time.time()
        w.cut_real()
        time.sleep(1)
        until(lambda: (w.type('z'), 'z' in w.typed(B, far='mac'))[1], 'it does not work again', 60)
        step('after the connections break, everything comes back by itself', t)
        assert w.on_server(f'find {w.there}/.local/state/caio/links -name "*.sock" -perm 600 | wc -l') >= '1'
        assert w.on_server('ss -ltnp 2>/dev/null | grep -c caio') == '0', 'something listens on a port'
        print('ok   nothing listens on a network port of the server')
        phone(w)
        assert w.on_server('ss -ltnp 2>/dev/null | grep caio | grep -vc 127.0.0.1') == '0', 'the page listens to the world'
    except AssertionError as e:
        print('\n'.join(w.screen()))
        sys.exit(f'FAILED  {e}')
    finally:
        w.close()


def cut_real(self):
    """Ends the ssh programs that belong to this test."""
    for pid in subprocess.run(['pgrep', '-f', f'export HOME={self.there} '], capture_output=True, text=True).stdout.split():
        if int(pid) != os.getpid():
            os.kill(int(pid), signal.SIGKILL)


Relay.cut_real = cut_real

if __name__ == '__main__':
    main()
