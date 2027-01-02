#!/usr/bin/env python3
"""End-to-end test of caio with the real CLIs.

It drives caio in a simulated terminal, itself a tmux server, and checks what appears on screen. Everything runs on
separate tmux sockets and in a temporary state, cache and configuration directory, so a caio in daily use is not touched.
The real session history is read, never written. No message is sent to a model.

    tests/real.py                     test on this machine
    tests/real.py --machine my-server also test with a remote machine
    tests/real.py --cli claude codex  leave out the others

Whoever starts a CLI with another command, as set in ~/.config/caio/config.json, gets the same here: the plain one could log in
with another account.
"""

import argparse
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
import time

from world import CAIO, Terminal, cut


def main():
    p = argparse.ArgumentParser()
    p.add_argument('--machine', help='SSH destination to include')
    p.add_argument('--cli', nargs='+', default=['claude', 'codex', 'agy'], help='CLIs to test')
    p.add_argument('--keep', action='store_true', help='leave everything running for a look')
    a = p.parse_args()

    tmp = os.path.realpath(tempfile.mkdtemp(prefix='caio-e2e-', dir='/tmp'))  # socket paths must be short
    env = {k: v for k, v in os.environ.items() if not re.match(r'TMUX|CLAUDE|VSCODE|TERM_PROGRAM', k)}
    env.update(CAIO_SOCKET=f'caio-e2e-{os.getpid()}', XDG_STATE_HOME=f'{tmp}/state', XDG_CACHE_HOME=f'{tmp}/cache', XDG_CONFIG_HOME=f'{tmp}/config', TMUX_TMPDIR=tmp, TERM='xterm-256color', LANG='zh_CN.UTF-8')
    # Everything tmux, a shell or a date format could trip over. The part in parentheses would create a file.
    name = '项 #a##b %d #(touch x);'
    project = f'{tmp}/{name}'
    os.makedirs(project)
    os.makedirs(f'{tmp}/config/caio')

    own = os.path.expanduser('~/.config/caio/config.json')
    commands = json.load(open(own)).get('commands', {}) if os.path.exists(own) else {}

    def configure(machines):
        with open(f'{tmp}/config/caio/config.json', 'w') as f:
            json.dump({'language': 'zh', 'machines': machines, 'commands': commands}, f)

    # The shortcuts step through every session caio can show, and on a remote machine that includes the ones people work
    # in. So the machine joins only for the last part, which opens nothing but its own session.
    configure([])
    t = Terminal(env)
    host, ui = env['CAIO_SOCKET'], env['CAIO_SOCKET'] + '-ui'
    passed = []

    def ok(name):
        passed.append(name)
        print('ok  ', name, flush=True)

    def sessions():
        return [s for s in json.loads(subprocess.run([CAIO, 'ls', '--json'], capture_output=True, text=True, env=env, check=True).stdout)['sessions'] if s.get('host')]

    try:
        began = time.time()
        t.start()
        t.wait('start', t.left, r'[▾▸] |还没有会话')
        t.wait('start', t.right, '打开选中的会话')
        ok(f'the window opens ({time.time() - began:.1f} s) and lists the history')

        # New sessions of every installed CLI in a directory with an awkward name.
        installed = [c for c in a.cli if subprocess.run([os.environ.get('SHELL', 'sh'), '-lic', f'command -v {commands.get(c, c)}'], capture_output=True, stdin=subprocess.DEVNULL, start_new_session=True).returncode == 0]
        assert installed, 'none of the CLIs is installed'
        for c in installed:
            subprocess.run([CAIO, 'new', c, project], check=True, env=env, capture_output=True)
        t.wait('new sessions', t.left, '活跃')
        t.wait('new sessions', lambda: str(t.left().count(name)), str(len(installed)))
        paths = t.tmux('list-panes', '-a', '-F', '#{pane_current_path}', sock=host).split('\n')
        assert paths == [project] * len(installed), f'the sessions run in {paths}'
        ok(f'sessions of {", ".join(installed)} start in a directory called {name!r}')

        t.key('Home', 'Enter')
        t.wait('open', t.status, installed[0])
        seen = [t.status().split()[-3] if len(t.status().split()) > 2 else '']
        for c in installed[1:]:
            began = time.time()
            t.key('M-Down', pause=0)
            t.wait('next session', t.status, rf'\b{c}\b', 5)
            seen.append(c)
        t.key('M-Down')
        t.wait('next session wraps around', t.status, rf'\b{installed[0]}\b', 5)
        ok(f'the shortcut steps through them from inside a CLI ({(time.time() - began) * 1000:.0f} ms for the last step)')

        t.wait('trust question', t.right, r'(?i)trust', 40)
        ok('the question whether to trust the directory is left to the user')

        t.key('M-h')
        t.wait('hide the list', lambda: cut(t.screen()[0], 0, 6) + cut(t.screen()[1], 0, 6), r'^(?!.*caio)')
        t.key('M-h')
        t.wait('show the list', t.left, 'caio')
        ok('the list hides and comes back')

        # Rename with Chinese text and check that the cursor, where input methods draw, follows it.
        named = next((s for s in json.loads(subprocess.run([CAIO, 'ls', '--json'], capture_output=True, text=True, env=env).stdout)['sessions'] if s['state'] == 'off' and s.get('title')), None)
        if named:
            t.key('/')  # the focus is in the list since it has come back
            t.type(named['id'])
            t.wait('search by id', t.left, re.escape(cut(named['title'], 0, 8).strip()))
            t.key('Tab', 'r', 'C-u')
            t.type('验收：测试名')
            assert t.tmux('display', '-p', '-t', '=t:', '#{cursor_x}') == str(1 + 7 + 12), 'the cursor is not behind the typed text'
            t.key('Enter')
            t.wait('rename', t.left, '验收：测试名')
            t.key('Escape', 'Escape')  # the look at it, then the search
            assert json.load(open(f'{tmp}/state/caio/names.json')), 'the name was not stored'
            ok('a session can be renamed, and the cursor is exact behind Chinese text')

        # Close one from the list. The others and their processes stay when the window goes away.
        t.key('Home')  # the renamed one can be far down
        t.wait('back to the full list', t.left, '活跃')
        t.key('Home', 'x')
        t.wait('close', t.left, 'y 确定')
        t.key('y')
        t.wait('close', t.left, '已关闭')
        t.wait('close', lambda: str(len(sessions())), f'^{len(installed) - 1}$')
        ok('a session closes from the list')
        before = {s['host'] for s in sessions()}
        t.tmux('kill-server', sock=ui)
        time.sleep(0.5)
        assert {s['host'] for s in sessions()} == before, 'a session ended together with the window'
        ok('sessions keep running after the window is gone')

        if a.machine:
            configure([a.machine])
        t.tmux('send-keys', '-t', '=t:', f'clear; {CAIO}', 'Enter')
        t.wait('second window', t.left, '活跃|[▾▸] ')
        if a.machine:
            t.wait('remote machine', lambda: t.left().split('\n')[-2], '^(?!.*(正在连接|未连接))', 60)
            time.sleep(6)  # until it has told which CLIs are installed there
            t.key('n', 'BTab')
            t.type('/tmp')
            time.sleep(1.5)
            t.key('Enter')
            t.wait('remote session', t.status, re.escape(a.machine) + ':/tmp', 40)
            ok(f'a session starts on {a.machine}')
            t.key('C-\\', 'x')
            t.wait('close the remote session', t.left, 'y 确定')
            t.key('y')
            t.wait('close the remote session', t.left, '已关闭', 20)
            ok(f'and closes there')
        leaked = [f for d in (tmp, project, os.path.expanduser('~')) for f in os.listdir(d) if f == 'x']
        assert not leaked, 'the name of the directory was run as a command'
        ok('its name was never run as a command')
        t.key('q')
        t.wait('quit', lambda: '\n'.join(t.screen()), r'\$|%|#')
        print(f'\n{len(passed)} checks passed')
    finally:
        if a.keep:
            print(f'left running: tmux -L {t.sock} attach; files in {tmp}')
        else:
            for sock in (t.sock, ui, host):
                t.tmux('kill-server', sock=sock, check=False)
            if a.machine:  # there, too, the server stays without sessions
                subprocess.run(['ssh', '-o', 'BatchMode=yes', a.machine, f'tmux -L {host} kill-server; rm -f ~/.local/state/caio/{host}*'], capture_output=True)
            time.sleep(0.5)
            shutil.rmtree(tmp, ignore_errors=True)


if __name__ == '__main__':
    try:
        main()
    except AssertionError as e:
        sys.exit(f'FAILED  {e}')
