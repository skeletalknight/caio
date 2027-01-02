"""Machines that join another one and are used through it."""

import errno
import json
import os
import re
import shutil
import signal
import socket
import subprocess
import time

from phone import Phone
from world import A, B, C, CAIO, machines, rows, share, until


def test_relay_over_three_machines(w):
    """A machine without an address of its own joins a server. Another computer then uses it, and what lies behind it."""
    w.settings(machines=['hub'])
    w.settings('mac', machines=['deep'], name='mac')
    w.history(A, '服务器上的', far='hub')
    w.history(B, 'Mac 上的', far='mac')
    w.history(C, '最里面的', far='deep')
    w.caio('machine', 'add', 'hub', far='mac')
    w.caio('machine', 'rm', 'hub', far='mac')
    r = w.caio('share', 'add', 'hub', far='mac')
    assert '已连接，那边叫 mac' in r.stdout, r
    w.start()
    for title in ('服务器上的', 'Mac 上的', '最里面的'):
        w.wait('all machines', w.left, title, 20)
    w.open('Mac 上的')
    w.wait('its interface', w.right, 'stand-in bbbbbbbb')
    w.open('最里面的')
    w.wait('its interface', w.right, 'stand-in cccccccc')
    w.key('C-\\')
    w.type('你好')
    w.key('Enter')
    until(lambda: w.typed(C, far='deep') == '你好\r', repr(w.typed(C, far='deep')))
    w.key('M-Up')
    w.wait('the shortcut', w.right, 'stand-in bbbbbbbb')
    w.type('abc')
    until(lambda: w.typed(B, far='mac') == 'abc', repr(w.typed(B, far='mac')))
    # Without the connection the session goes on, and the window finds back to it.
    time.sleep(3)
    w.cut_connection()
    time.sleep(1)
    w.wait('back again', w.right, 'stand-in bbbbbbbb', 40)
    until(lambda: (w.type('z'), 'abcz' in w.typed(B, far='mac'))[1], 'the terminal does not work again', 30)
    w.key('C-\\', 'x', 'y')
    until(lambda: not [s for s in w.ls(far='mac') if s.get('host')], 'it was not closed', 15)


def test_relay_lists_every_machine_once(w):
    """Machines that know each other appear once, on the shortest way that works."""
    w.settings(machines=['hub', 'deep'])
    w.settings('hub', machines=['deep'])
    w.settings('mac', machines=['deep', 'hub'])
    w.history(C, '两条路都能到', far='deep')
    share(w)
    w.start()
    until(lambda: machines(w) == ['本机', 'hub', 'deep', 'mac'], f'{machines(w)}', 25)
    time.sleep(3)
    assert machines(w) == ['本机', 'hub', 'deep', 'mac'], machines(w)
    rows = lambda: w.left().rsplit('─────', 1)[0].count('两条路都能到')  # without the box below the list
    assert rows() == 1, w.left()
    # When the direct way breaks, the machine is reached through another one, and its sessions are not listed twice.
    w.no_route('deep')
    w.cut_connection('deep')
    time.sleep(2)  # by now that is noticed, and perhaps the other way is found already
    until(lambda: sorted(machines(w)) == sorted(['本机', 'hub', 'mac', 'deep']) and '未连接' not in w.left(), f'{machines(w)}', 25)
    until(lambda: rows() == 1, 'it is listed twice')
    w.open('两条路都能到')
    w.wait('through the hub', w.right, 'stand-in cccccccc')


def test_relay_watch_only(w):
    """A machine that is shared for watching shows its sessions and refuses everything that would change something."""
    w.settings(machines=['hub'])
    w.history(B, '只给看', far='mac')
    assert '只能查看' in share(w, '--watch')
    w.start()
    w.wait('list', w.left, '只给看', 20)
    w.key('Home', 'Enter')
    w.wait('refusal', w.left, '只允许查看')
    assert not [s for s in w.ls(far='mac') if s.get('host')]
    # One that runs already can be looked at, but not typed into.
    host = w.caio('new', 'claude', f'{w.home}/mac/work', far='mac').stdout.strip()
    w.wait('it is listed', w.left, '活跃')
    until(lambda: any(s.get('host') == host and s.get('id') for s in w.ls(far='mac')), 'it has no id')
    sid = next(s['id'] for s in w.ls(far='mac') if s.get('host') == host)
    w.key('Home', 'Enter')
    w.wait('its interface', w.right, f'stand-in {sid[:8]}')
    w.type('rm -rf')
    w.key('Enter')
    time.sleep(0.5)
    assert w.typed(sid, far='mac') == '', w.typed(sid, far='mac')
    w.key('C-\\', 'x', 'y')
    w.wait('refusal', w.left, '只允许查看')
    assert [s for s in w.ls(far='mac') if s.get('host')], 'it was closed'
    until(lambda: '只允许查看' not in w.left(), 'the message stays', 12)
    w.key('c')  # a shell needs more than the permission to watch
    w.wait('refusal', w.left, '只允许查看')
    names = subprocess.run(['tmux', '-L', 'r', 'list-sessions', '-F', '#{session_name}'], env={**w.env, 'TMUX_TMPDIR': f'{w.home}/mac/tmux'}, capture_output=True, text=True).stdout.split()
    assert names == [host], names


def test_relay_away_and_back(w):
    """A machine that is asleep stays in the list and comes back by itself. The settings end sharing."""
    w.settings(machines=['hub'])
    w.history(B, '会睡觉的', far='mac')
    share(w)
    w.start()
    w.wait('list', w.left, '会睡觉的', 20)
    open(f'{w.home}/offline-hub', 'w').close()  # the laptop has lost its network, and so has this computer
    w.cut_connection('hub')
    w.wait('offline', w.left, '未连接', 20)
    os.remove(f'{w.home}/offline-hub')
    until(lambda: '未连接' not in w.left() and '正在连接' not in w.left(), w.left(), 60)
    w.open('会睡觉的')
    w.wait('its interface', w.right, 'stand-in bbbbbbbb', 20)
    for pid in subprocess.run(['pgrep', '-f', f'{w.home}/.*share run hub'], capture_output=True, text=True).stdout.split() or [json.load(open(f'{w.home}/mac/.local/state/caio/share/r-hub.json'))['pid']]:
        os.kill(int(pid), signal.SIGKILL)  # as when the computer is switched off
    w.wait('it is away', w.left, '离线 mac', 20)
    assert '新建' in w.left(), 'the hints are gone'
    assert w.caio('share', 'rm', 'hub', far='mac').returncode == 0
    until(lambda: '离线 mac' not in w.left(), 'it has not left', 10)


def test_relay_answers_no_strangers(w):
    """What reaches the socket or the program without being a proper stream changes nothing and ends."""
    share(w)
    paths = subprocess.run(['find', f'{w.home}/hub/.local/state/caio/links', '-name', '*.sock'], capture_output=True, text=True).stdout.split()
    assert len(paths) == 1, paths
    modes = [oct(os.stat(path).st_mode & 0o777) for path in (paths[0], os.path.dirname(paths[0]))]
    assert modes == ['0o600', '0o700'], modes
    for line in (b'GET / HTTP/1.1\n', b'{"op":"nonsense"}\n', b'{"route":["nowhere"],"op":"agent"}\n', b'{"route":["../x"],"op":"agent"}\n', b'x' * 100000 + b'\n'):
        c = socket.socket(socket.AF_UNIX)
        c.settimeout(5)
        c.connect(paths[0])
        try:
            c.sendall(line)
            got = b''
            while part := c.recv(4096):
                got += part
        except OSError as e:  # it has hung up, for which systems have several names; a timeout has none of these numbers
            assert e.errno in (errno.EPIPE, errno.ECONNRESET, errno.ENOTCONN), e
            got = b''
        assert b'ready' not in got, (line[:40], got)
        c.close()
    assert w.caio('share', far='mac').stdout.startswith('✓'), 'the connection did not survive'


def test_relay_watcher_cannot_take_the_terminal(w):
    """Who may only watch cannot change what the owner's own window shows."""
    w.settings('mac', machines=['hub'], name='mac')
    w.history(A, '服务器上的', far='hub')
    w.settings('hub', name='hub')
    r = w.caio('share', 'add', 'hub', '--watch', far='mac')
    assert '只能查看' in r.stdout, r
    env, home = w.env, w.home
    w.history(B, '主人在用', far='mac')
    w.history(C, '另一个', far='mac')
    for title in (B, C):
        subprocess.run([CAIO, 'new', 'claude', f'{home}/mac/work'], env={**env, 'HOME': f'{home}/mac', 'TMUX_TMPDIR': f'{home}/mac/tmux'}, check=True, capture_output=True)
    hosts = [s['host'] for s in w.ls(far='mac') if s.get('host')]
    path = subprocess.run(['find', f'{home}/hub/.local/state/caio/links', '-name', '*.sock'], capture_output=True, text=True).stdout.strip()

    def shown():
        return subprocess.run(['tmux', '-L', 'r', 'list-clients', '-F', '#{client_session}'], env={**env, 'TMUX_TMPDIR': f'{home}/mac/tmux'}, capture_output=True, text=True).stdout.split()

    def look(view, host):
        """A terminal of the visitor."""
        t = socket.socket(socket.AF_UNIX)
        t.connect(path)
        t.sendall(json.dumps({'op': 'terminal', 'show': {'view': view, 'host': host, 'columns': 80, 'rows': 24}}).encode() + b'\n')
        return t
    # Terminals of the visitor that have gone. The system soon uses their names again.
    old = [look(f'old{i}', hosts[0]) for i in range(8)]
    until(lambda: len(shown()) == 8, 'the visitor sees nothing')
    for t in old:
        t.close()
    until(lambda: not shown(), 'the terminals stay')
    # A terminal of the owner, registered as a view the way a window does it.
    w.tmux('-f', '/dev/null', 'new-session', '-d', '-s', 'own', '-x', '90', '-y', '30', f'env -u TMUX TMUX_TMPDIR={home}/mac/tmux sh -c \'tmux -L r set-option -g @caio_view_abc123 "$(tty) $$" && exec tmux -L r attach-session -t ={hosts[0]}\'')
    until(lambda: shown() == [hosts[0]], shown())
    c = socket.socket(socket.AF_UNIX)
    c.settimeout(5)
    c.connect(path)
    c.sendall(b'{"op":"agent"}\n' + b''.join(json.dumps({'id': 10 + i, 'op': 'view', 'view': f'old{i}', 'name': hosts[1]}).encode() + b'\n' for i in range(8))
              + json.dumps({'id': 1, 'op': 'view', 'view': 'abc123', 'name': hosts[1]}).encode() + b'\n' + json.dumps({'id': 2, 'op': 'stop', 'name': hosts[0]}).encode() + b'\n')
    got = b''
    while got.count(b'"id":') < 10:
        got += c.recv(65536)
    assert got.count(b'"error"') == 10, got[-400:]
    visitor = look('abc123', hosts[1])
    time.sleep(1)
    assert hosts[0] in shown() and len(shown()) == 2, shown()


def test_relay_start_options(w):
    """Options such as a sandbox that do not count on a machine behind a server are not dropped in silence."""
    w.settings(machines=['hub'], args={'claude': ['--sandboxed']})
    w.history(A, '服务器上的', far='hub')
    w.history(B, '中继后面的', far='mac')
    share(w)
    w.start()
    w.wait('list', w.left, '中继后面的', 20)
    w.open('服务器上的')
    w.wait('its interface', w.right, 'stand-in aaaaaaaa')
    assert '启动参数' not in w.left(), w.left()
    w.open('中继后面的')
    w.wait('the hint', w.left, '启动参数')


def test_relay_same_names(w):
    """Two laptops with one name are both there, and a sleeping one leaves no processes behind."""
    w.settings(machines=['hub'])
    w.settings('deep', name='mac')
    w.history(B, '第一台的', far='mac')
    w.history(C, '第二台的', far='deep')
    share(w)
    w.start()
    w.wait('the first', w.left, '第一台的', 20)
    r = w.caio('share', 'add', 'hub', far='deep')
    assert '已连接' in r.stdout, r
    w.wait('the second', w.left, '第二台的', 20)
    once = lambda: w.left().rsplit('─────', 1)[0].count('第一台的') == 1
    until(once, w.left)  # it gets another name, for which it has to connect again
    w.open('第二台的')
    w.wait('its interface', w.right, 'stand-in cccccccc')
    w.key('C-\\')
    w.caio('share', 'rm', 'hub', far='mac')
    until(lambda: '第一台的' not in w.left(), 'it has not left', 20)
    time.sleep(8)
    zombies = [p for p in subprocess.run(['ps', '-axo', 'ppid=,stat=,comm='], capture_output=True, text=True).stdout.split('\n') if ' Z' in p and p.split()[0] in subprocess.run(['pgrep', '-f', w.home + '/.*sidebar|sidebar'], capture_output=True, text=True).stdout.split()]
    assert not zombies, zombies


def test_relay_another_way(w):
    """An open session comes back over another machine when the direct way breaks. Who claims to be a machine of the user's own
    settings does not take its place."""
    w.settings(machines=['hub', 'deep'])
    w.settings('hub', machines=['deep'])
    w.history(C, '两条路都能到', far='deep')
    w.start()
    w.wait('list', w.left, '两条路都能到', 20)
    w.open('两条路都能到')
    w.wait('its interface', w.right, 'stand-in cccccccc')
    w.key('C-\\')
    w.type('a')
    until(lambda: w.typed(C, far='deep') == 'a', repr(w.typed(C, far='deep')))
    w.no_route('deep')
    w.cut_connection('deep')
    until(lambda: (w.type('b'), w.typed(C, far='deep').endswith('b'))[1], 'the terminal does not come back over the hub', 45)
    w.wait('its interface', w.right, 'stand-in cccccccc')
    assert '未连接' not in w.left(), w.left()


def through_the_hub(w):
    """This computer uses two sessions on "deep" through "hub", because the direct way is broken."""
    w.settings(machines=['hub', 'deep'])
    w.settings('hub', machines=['deep'])
    w.history(A, '深处甲', far='deep', age=60)
    w.history(B, '深处乙', far='deep')
    w.start()
    w.wait('list', w.left, '深处乙', 20)
    w.no_route('deep')
    w.cut_connection('deep')
    time.sleep(2)
    until(lambda: '深处乙' in w.left() and '未连接' not in w.left(), 'it is not found through the hub', 30)
    w.open('深处甲')
    w.open('深处乙')
    w.wait('its interface', w.right, 'stand-in bbbbbbbb')


def test_relay_console(w):
    """The shell of a machine that is reached through another one, and the keys of caio in it."""
    through_the_hub(w)
    w.key('M-l', 'M-c')
    w.wait('it opens', w.status, '终端.*deep.*~/work')
    until(lambda: (w.console() or '').strip(), 'it is empty')
    w.type('echo $PWD > here')
    w.key('Enter')
    until(lambda: os.path.exists(f'{w.home}/deep/work/here'), 'the command was not run')
    w.key('M-l')
    until(lambda: w.focus() == 'list' and w.console(), 'the key was not understood')
    w.key('M-c', 'Escape')
    until(lambda: not w.console(), 'it stays')


def test_relay_direct_way_returns(w):
    """When the direct way to a machine is back, the selection stays, and all goes over the new way at the next occasion. A
    connection that hangs does not get what is typed for another session."""
    through_the_hub(w)
    hung = [int(p) for p in subprocess.run(['pgrep', '-f', f'{w.home}/hub/.cache/caio/bin/.* agent'], capture_output=True, text=True).stdout.split()]
    assert hung
    for pid in hung:
        os.kill(pid, signal.SIGSTOP)
    try:
        tries = lambda: len(open(f'{w.home}/ssh-pids-deep').read().split())
        before = tries()
        w.route_again()
        until(lambda: tries() > before, 'it does not try the direct way again', 30)
        time.sleep(4)
        assert '深处乙' in w.selected(), w.selected()
        w.key('Enter')
        time.sleep(1.5)
        w.type('one')
        until(lambda: w.typed(B, far='deep').endswith('one'), ('B', w.typed(B, far='deep')))
        w.key('M-Up')
        w.wait('the other session', w.right, 'stand-in aaaaaaaa')
        w.type('two')
        until(lambda: w.typed(A, far='deep').endswith('two'), ('A', w.typed(A, far='deep')))
    finally:
        for pid in hung:
            try:
                os.kill(pid, signal.SIGCONT)
            except ProcessLookupError:
                pass  # its connection was given up meanwhile
    time.sleep(2)
    assert (w.typed(A, far='deep'), w.typed(B, far='deep')) == ('two', 'one'), (w.typed(A, far='deep'), w.typed(B, far='deep'))


def test_relay_all_ways_down(w):
    """While no way leads to a machine, its sessions are still listed once."""
    through_the_hub(w)
    w.key('Escape')
    open(f'{w.home}/offline-hub', 'w').close()
    w.cut_connection('hub')
    w.wait('all is offline', w.left, '未连接', 20)
    time.sleep(2)
    rows = w.left().rsplit('─────', 1)[0]
    assert rows.count('深处甲') == rows.count('深处乙') == 1, rows


def test_relay_two_names(w):
    """A machine that the settings name twice is listed once."""
    os.symlink(f'{w.home}/deep', f'{w.home}/vpn')
    w.settings(machines=['deep', 'vpn'])
    w.history(A, '同一台机器', far='deep')
    w.start()
    w.wait('list', w.left, '同一台机器', 20)
    until(lambda: machines(w) == ['本机', 'deep'], f'{machines(w)}', 20)
    assert w.left().rsplit('─────', 1)[0].count('同一台机器') == 1, w.left()
    w.no_route('deep')
    w.cut_connection('deep')
    until(lambda: machines(w) == ['本机', 'vpn'], f'{machines(w)}', 30)
    w.open('同一台机器')
    w.wait('its interface', w.right, 'stand-in aaaaaaaa')


def test_relay_guests(w):
    """What comes from a server cannot bring start options and is recorded, also on machines behind the one that has joined."""
    w.settings('mac', machines=['deep'], name='mac')
    share(w)
    path = subprocess.run(['find', f'{w.home}/hub/.local/state/caio/links', '-name', '*.sock'], capture_output=True, text=True).stdout.strip()
    for route, home in (([], 'mac'), (['deep'], 'deep')):
        c = socket.socket(socket.AF_UNIX)
        c.settimeout(20)
        c.connect(path)
        c.sendall(json.dumps({'op': 'agent', 'route': route, 'origin': 'stranger'}).encode() + b'\n' + json.dumps({'id': 1, 'op': 'open', 'open': {'cli': 'claude', 'dir': f'{w.home}/{home}/work', 'args': ['--dangerous']}}).encode() + b'\n')
        got = b''
        while b'"id":1' not in got:
            got += c.recv(65536)
        assert b'"bare":true' in got, got[-300:]
        c.close()
        assert '--dangerous' not in subprocess.run(['pgrep', '-fl', f'{w.home}/{home}/|standin.py'], capture_output=True, text=True).stdout
        assert 'stranger  open' in open(f'{w.home}/{home}/.local/state/caio/remote.log').read(), home


def test_relay_copied_computer(w):
    """Programs that start together on a computer that was set up from a copy agree on its new id."""
    state = f'{w.home}/.local/state/caio'
    os.makedirs(state, exist_ok=True)
    for _ in range(5):
        with open(f'{state}/machine-id', 'w') as f:
            f.write('0123456789abcdef 0000000000000000\n')
        agents = [subprocess.Popen([CAIO, 'agent'], env=w.env, stdin=subprocess.PIPE, stdout=subprocess.PIPE) for _ in range(4)]
        for a in agents:
            a.stdin.write(b'{"op":"agent"}\n')
            a.stdin.flush()
        ids = set()
        for a in agents:
            while not (found := re.search(rb'"id":"([0-9a-f]{16})"', a.stdout.readline())):
                pass
            ids.add(found.group(1))
            a.stdin.close()
            a.wait(5)
        assert len(ids) == 1 and b'0123456789abcdef' not in ids, ids


def test_relay_false_identity(w):
    """A machine that claims to be one of the user's own settings does not take its place."""
    w.settings(machines=['hub', 'deep'])
    w.history(C, '真的', far='deep')
    w.history(B, '冒充的', far='mac')
    w.caio('ls', far='deep')
    w.start()
    w.wait('list', w.left, '真的', 20)
    state = '.local/state/caio'
    ids = [f for f in os.listdir(f'{w.home}/deep/{state}') if f.startswith('machine-id')]
    assert ids, os.listdir(f'{w.home}/deep/{state}')
    os.makedirs(f'{w.home}/mac/{state}', exist_ok=True)
    for f in ids:
        shutil.copy(f'{w.home}/deep/{state}/{f}', f'{w.home}/mac/{state}/{f}')
    share(w)
    time.sleep(4)
    w.wait('it is still there', w.left, '真的')
    w.open('真的')
    w.wait('its interface', w.right, 'stand-in cccccccc')


def test_relay_leaves_for_good(w):
    """A machine that is shared no longer goes from the phones at once, also if it was not connected. One that is only away
    stays."""
    w.settings('mac', name='mac', machines=['deep'])
    w.history(A, '桌上的', far='mac'), w.history(B, '内层的', far='deep')
    share(w)
    p = Phone(w).pair()
    p.session('桌上的'), p.session('内层的')
    titles = lambda: {s['t'] for s in p.sessions().get('set', [])}
    r = w.caio('share', 'rm', 'hub', far='mac')
    assert '不再显示' in r.stdout, r
    until(lambda: not titles(), titles(), 6)
    assert not os.listdir(f'{w.home}/hub/.local/state/caio/links/r')
    share(w)
    p.session('桌上的'), p.session('内层的')
    open(f'{w.home}/offline-hub', 'w').close()
    w.cut_connection('hub')
    time.sleep(3)
    assert titles() == {'桌上的', '内层的'}, titles()
    r = w.caio('share', 'rm', 'hub', far='mac')
    assert r.returncode == 0 and '没能通知' in r.stdout, r
    assert titles() == {'桌上的', '内层的'}, titles()
    # A connection that only seems to be alive is ended, and nothing else.
    links = f'{w.home}/hub/.local/state/caio/links/r'
    name = os.listdir(links)[0]
    old = subprocess.Popen([CAIO, 'join', *name.split('@')], env={**w.env, 'HOME': f'{w.home}/hub', 'TMUX_TMPDIR': f'{w.home}/hub/tmux'}, stdin=subprocess.PIPE, stdout=subprocess.PIPE)
    until(lambda: any(f.endswith('.sock') for f in os.listdir(f'{links}/{name}')), 'it has not joined')
    r = w.caio('leave', name.split('@')[1], far='hub')
    assert r.returncode == 0 and not os.listdir(links) and old.wait(5) is not None, r
    until(lambda: not titles(), titles(), 6)
