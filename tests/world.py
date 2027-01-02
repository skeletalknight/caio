"""Where the tests take place: a simulated terminal, itself a tmux server, and home directories of their own.

The CLI is a stand-in (standin.py) and so is ssh, which runs its commands on this machine with another home directory. So
nothing here touches real sessions, a network or a model, and rare situations can be brought about at will.
"""

import fcntl
import json
import os
import re
import shutil
import signal
import socket
import sqlite3
import subprocess
import sys
import tempfile
import time
import unicodedata

HERE = os.path.dirname(os.path.abspath(__file__))
CAIO = os.path.join(os.path.dirname(HERE), 'dist', 'caio')
LIST = 36  # columns of the list


class Terminal:
    """A terminal of 150x42 that caio runs in."""

    def __init__(self, env):
        self.env = env
        self.sock = env['CAIO_SOCKET'] + '-term'

    def tmux(self, *args, sock=None, check=True):
        r = subprocess.run(['tmux', '-u', '-L', sock or self.sock, *args], capture_output=True, text=True, env=self.env)
        if check and r.returncode:
            raise RuntimeError(f'tmux {args}: {r.stderr.strip()}')
        return r.stdout.rstrip('\n')

    def start(self, command=CAIO, colours='fg=#d0d0d0,bg=#101010'):
        self.tmux('-f', '/dev/null', 'new-session', '-d', '-s', 't', '-x', '150', '-y', '42', 'sh')
        self.tmux('set', '-g', 'extended-keys', 'on')
        self.tmux('set', '-g', 'default-terminal', 'tmux-256color')
        # A real terminal answers questions about its colours. Without an answer tmux delays the Escape key.
        self.tmux('set', '-g', 'window-style', colours)
        self.tmux('send-keys', '-t', '=t:', f'cd; unset TMUX; clear; {command}; echo caio-ended', 'Enter')

    def screen(self):
        return self.tmux('capture-pane', '-p', '-t', '=t:').split('\n')

    def left(self):
        return '\n'.join(cut(line, 0, LIST) for line in self.screen())

    def words(self):
        """The list without its line breaks, for messages that are longer than a line."""
        return ''.join(line.strip() for line in self.left().split('\n'))

    def right(self):
        return '\n'.join(cut(line, LIST + 1, 200) for line in self.screen()[:-1])

    def status(self):
        lines = self.screen()
        return lines[-1] if lines else ''

    def key(self, *keys, pause=0.12):
        for k in keys:
            self.tmux('send-keys', '-t', '=t:', k)
            time.sleep(pause)

    def type(self, text):
        self.tmux('send-keys', '-t', '=t:', '-l', re.sub(';$', r'\;', text))  # at the end it would separate commands
        time.sleep(0.2)

    def wait(self, what, where, pattern, seconds=15):
        end = time.time() + seconds
        while time.time() < end:
            if re.search(pattern, where()):
                return
            time.sleep(0.05)
        print('\n'.join(self.screen()))
        raise AssertionError(f'{what}: {pattern!r} did not appear within {seconds} s')


def cut(line, start, end):
    """Columns start to end of a line, counting wide characters twice."""
    out, at = '', 0
    for ch in line:
        if start <= at < end:
            out += ch
        at += 2 if unicodedata.east_asian_width(ch) in 'WF' else 0 if unicodedata.combining(ch) else 1
    return out


def stub(path, script):
    """Creates a small shell program."""
    os.makedirs(os.path.dirname(path), exist_ok=True)
    with open(path, 'w') as f:
        f.write('#!/bin/sh\n' + script + '\n')
    os.chmod(path, 0o755)


def slow_tmux(w, command, before=':', after=':'):
    """Makes one command of tmux slow, as on a busy computer."""
    stub(f'{w.home}/bin/tmux', f"""case "$*" in *"{command}"*) {before}; out=$({shutil.which("tmux")} "$@"); s=$?; {after}; printf '%s\\n' "$out"; exit $s;; esac
exec {shutil.which("tmux")} "$@\"""")


class World(Terminal):
    """A home directory of its own, with a terminal and optionally a second machine."""

    def __init__(self, name, machine=False, config=None, width=150, others=(), sealed=False, home=None):
        if home:
            os.mkdir(home)  # which fails if there is one
        self.said = {}  # what was to be read below the list, and when last
        self.home = home or os.path.realpath(tempfile.mkdtemp(prefix='caio-r-', dir='/tmp'))
        self.far = self.home + '/far'  # the home directory of the other machine
        self.others = []  # and of further ones
        self.sealed = sealed  # phones come through a server that is not trusted, see phone.py
        self.furnish(self.home, {**(config or {}), **({'machines': ['far']} if machine else {})})
        self.furnish(self.far, config)
        for o in others:
            self.add(o, config)
        # Options come first, then the destination and one command.
        with open(f'{self.home}/bin/ssh', 'w') as f:
            f.write(f'''#!/bin/bash
while :; do case "$1" in -o|-e) shift 2;; -*) shift;; *) break;; esac; done
to=$1; shift
[ -e {self.home}/offline ] || [ -e {self.home}/offline-$to ] && {{ echo "ssh: connect to host $to port 22: No route to host" >&2; exit 255; }}
cd {self.home}/$to; echo $$ >> {self.home}/ssh-pids; echo $$ >> {self.home}/ssh-pids-$to
exec env HOME={self.home}/$to TMUX_TMPDIR={self.home}/$to/tmux bash -c "$*"
''')
        os.chmod(f'{self.home}/bin/ssh', 0o755)
        keep = {k: v for k, v in os.environ.items() if k in ('USER', 'LOGNAME', 'LANG')}
        super().__init__({**keep, 'HOME': self.home, 'PATH': f'{self.home}/bin:' + os.environ['PATH'], 'SHELL': '/bin/bash', 'TERM': 'xterm-256color', 'LANG': 'zh_CN.UTF-8',
                          'CAIO_SOCKET': 'r', 'TMUX_TMPDIR': f'{self.home}/tmux', 'BASH_SILENCE_DEPRECATION_WARNING': '1'})
        self.width = width

    @staticmethod
    def furnish(home, config):
        """Makes a home directory with what a machine needs."""
        for d in ('ctl', 'bin', '.claude/sessions', '.claude/projects', '.config/caio', 'tmux', 'work'):
            os.makedirs(f'{home}/{d}')
        with open(f'{home}/bin/claude', 'w') as f:
            f.write(f'#!/bin/sh\nexec {sys.executable} {HERE}/standin.py "$@"\n')
        os.chmod(f'{home}/bin/claude', 0o755)
        stub(f'{home}/bin/code', f'echo "$@" >> {home}/code-calls')  # the list opens directories in the editor
        stub(f'{home}/bin/pbcopy', f'echo "$LC_ALL" > {home}/clipboard-locale; cat > {home}/clipboard')  # the clipboard of this computer is not for tests
        for program in ('open', 'xdg-open'):  # and in the file manager
            stub(f'{home}/bin/{program}', f'echo "$@" >> {home}/open-calls')
        with open(f'{home}/.config/caio/config.json', 'w') as f:
            json.dump({'language': 'zh', 'commands': {'claude': f'{home}/bin/claude'}, **(config or {})}, f)

    def add(self, name, config=None):
        """Adds another machine, which ssh reaches under this name."""
        self.others.append(f'{self.home}/{name}')
        self.furnish(f'{self.home}/{name}', config)

    def start(self, command=CAIO, colours='fg=#d0d0d0,bg=#101010'):
        super().start(command, colours)
        if self.width != 150:
            self.resize(self.width)
        self.wait('window', self.right, '打开选中的会话|open the selected session|stand-in')
        if self.width == 150:  # keys find nothing to act on before the list is there
            # Without sessions here it waits for the other machines, which is slow while many tests connect to theirs.
            until(lambda: ' caio ' in self.left() and not re.search('正在读取会话|Reading sessions', self.left()), 'the list is not read', 25)

    def wait(self, what, where, pattern, seconds=15):
        until(lambda: re.search(pattern, where()), f'{what}: {pattern!r} did not appear within {seconds} s', seconds)

    def screen(self):
        lines = super().screen()
        for line in lines[-8:-1]:  # where notices are, which are gone when a test gives up
            if text := cut(line, 0, LIST).strip():
                self.said.pop(text, None)
                self.said[text] = time.time()
        return lines

    def resize(self, columns, rows=42):
        self.tmux('resize-window', '-t', '=t:', '-x', str(columns), '-y', str(rows))

    def at(self, far):
        """The home directory of a machine: far is True or the name of another one."""
        return self.far if far is True else f'{self.home}/{far}' if far else self.home

    def caio(self, *args, far=False):
        home = self.at(far)
        return subprocess.run([CAIO, *args], capture_output=True, text=True, env={**self.env, 'HOME': home, 'TMUX_TMPDIR': f'{home}/tmux'})

    def ls(self, far=False):
        return json.loads(self.caio('ls', '--json', far=far).stdout)['sessions']

    def settings(self, far=False, **changes):
        path = f'{self.at(far)}/.config/caio/config.json'
        settings = {**json.load(open(path)), **changes}
        with open(path, 'w') as f:
            json.dump(settings, f)

    def by_time(self):
        """Arranges the history by day, as the key s does."""
        os.makedirs(f'{self.home}/.local/state/caio', exist_ok=True)
        with open(f'{self.home}/.local/state/caio/list.json', 'w') as f:
            json.dump({'by_time': True}, f)

    def history(self, sid, text, cwd=None, age=3600, far=False, extra=()):
        """Records a conversation that is not running."""
        home = self.at(far)
        cwd = cwd or f'{home}/work'
        folder = ''.join(c if c.isascii() and c.isalnum() else '-' for c in cwd)
        os.makedirs(f'{home}/.claude/projects/{folder}', exist_ok=True)
        path = f'{home}/.claude/projects/{folder}/{sid}.jsonl'
        when = time.strftime('%Y-%m-%dT%H:%M:%S.000Z', time.gmtime(time.time() - age))
        with open(path, 'w') as f:
            for line in ({'type': 'user', 'message': {'role': 'user', 'content': text}, 'cwd': cwd}, *extra):
                f.write(json.dumps({'timestamp': when, **line}, ensure_ascii=False, separators=(',', ':')) + '\n')
        return sid

    def codex_history(self, sid, title, said, file_id=None, start=0, base=None, cwd='work', age=100):
        """Records a conversation of Codex. Going back to an earlier message adds a file with an id of its own, which names
        the file it continues and the line up to which that one still counts."""
        day = f'{self.home}/.codex/sessions/2026/10/14'
        os.makedirs(day, exist_ok=True)
        path = f'{day}/rollout-2026-10-14T22-4{start}-00-{sid}{"_" + file_id if file_id else ""}.jsonl'
        meta = {'id': sid, **({'history_base': {'thread_id': base[0], 'end_ordinal_exclusive': base[1], 'end_byte_offset': 1}} if base else {})}
        lines = [{'type': 'session_meta', 'payload': meta}] + [{'type': 'response_item', 'payload': {'type': 'message', 'role': 'user', 'content': [{'type': 'input_text', 'text': t}]}} for t in said]
        with open(path, 'w') as f:
            for i, line in enumerate(lines):
                f.write(json.dumps({'ordinal': start + i, **line}, ensure_ascii=False, separators=(',', ':')) + '\n')
        with sqlite3.connect(f'{self.home}/.codex/state_5.sqlite') as db:
            db.execute('CREATE TABLE IF NOT EXISTS threads (id TEXT PRIMARY KEY, rollout_path TEXT, updated_at INTEGER, source TEXT, cwd TEXT, title TEXT, first_user_message TEXT, archived INTEGER)')
            db.execute('INSERT OR REPLACE INTO threads VALUES (?, ?, ?, ?, ?, ?, ?, 0)', (sid, path, int(time.time()) - age, 'cli', f'{self.home}/{cwd}', title, title))
        db.close()

    def tell(self, sid, *commands, far=False):
        """Lets the stand-in of a session do something, and waits until it has."""
        path = f'{self.at(far)}/ctl/{sid}'
        with open(path + '.new', 'w') as f:
            f.write('\n'.join(commands))
        os.rename(path + '.new', path)
        until(lambda: not os.path.exists(path), f'{commands} was not carried out')

    def typed(self, sid, far=False):
        path = f'{self.at(far)}/typed-{sid}'
        return open(path, 'rb').read().decode() if os.path.exists(path) else ''

    def selected(self):
        """The title of the selected row, which is the one with the blue background."""
        for line in self.tmux('capture-pane', '-p', '-e', '-t', '=t:').split('\n'):
            line = re.split('[│┃]', line)[0]
            if re.search(r'48;5;(24|153)(?!\d)', line):
                return re.sub(r'\x1b\[[0-9;:]*m', '', line).strip('▌ ')
        return ''

    def panes(self):
        """The parts of the window: list, view and console, each with the size, whether it has the focus, and its place."""
        out = {}
        for line in self.tmux('list-panes', '-a', '-F', '#{pane_id} #{@caio_list} #{@caio_view} #{window_index} #{pane_active} #{pane_width} #{pane_height} #{pane_left} #{pane_top}', sock='r-ui').split('\n'):
            pane, of_list, of_view, window, active, *size = line.split()
            out[{of_list: 'list', of_view: 'view'}.get(pane, 'console')] = {'id': pane, 'shown': window == '0', 'focus': window == '0' and active == '1', **dict(zip(('width', 'height', 'left', 'top'), map(int, size)))}
        return out

    def list_width(self):
        return self.panes()['list']['width']

    def focus(self):
        """Which part has the focus."""
        return next(name for name, p in self.panes().items() if p['focus'])

    def console(self):
        """What the console shows, or nothing if it is closed."""
        pane = self.panes().get('console')
        return pane and self.tmux('capture-pane', '-p', '-t', pane['id'], sock='r-ui', check=False) + '\n'

    def open(self, title):
        """Opens a session through the search and returns to the list."""
        self.key('/')
        self.type(title)
        self.key('Enter')
        until(lambda: title in self.status(), f'{title} was not opened', 20)
        time.sleep(1.3)
        self.key('M-l')

    def hold(self):
        """Keeps sessions from starting until the result is closed."""
        lock = open(f'{self.home}/.local/state/caio/open.lock', 'w')
        fcntl.flock(lock, fcntl.LOCK_EX)
        return lock

    def click(self, x, y):
        self.type(f'\x1b[<0;{x};{y}M\x1b[<0;{x};{y}m')

    def no_route(self, far):
        """From now on this computer cannot reach a machine directly, but others still can."""
        text = open(f'{self.home}/bin/ssh').read()
        with open(f'{self.home}/bin/ssh.new', 'w') as f:
            f.write(text.replace('to=$1; shift\n', f'to=$1; shift\n[ "$HOME" = {self.home} ] && [ $to = {far} ] && {{ echo no route >&2; exit 255; }}\n'))
        os.chmod(f'{self.home}/bin/ssh.new', 0o755)
        os.rename(f'{self.home}/bin/ssh', f'{self.home}/bin/ssh.old')
        os.rename(f'{self.home}/bin/ssh.new', f'{self.home}/bin/ssh')

    def route_again(self):
        os.rename(f'{self.home}/bin/ssh.old', f'{self.home}/bin/ssh')

    def in_ssh(self, script, where='exec env'):
        """Lets the stand-in for ssh do something before it runs the command."""
        text = open(f'{self.home}/bin/ssh').read()
        open(f'{self.home}/bin/ssh', 'w').write(text.replace(where, script + where))

    def agents(self):
        """The process ids of caio on the other machine."""
        found = subprocess.run(['pgrep', '-f', f'{self.far}/.cache/caio/bin/.* agent'], capture_output=True, text=True).stdout.split()
        assert found, 'the agent was not found'
        return [int(pid) for pid in found]

    def cut_connection(self, to=''):
        for pid in open(f'{self.home}/ssh-pids{"-" + to if to else ""}').read().split():
            try:
                os.kill(int(pid), signal.SIGKILL)
            except ProcessLookupError:
                pass

    def place(self, text, where=None):
        """Column and line of a text on the screen, for a click on it."""
        for y, line in enumerate(self.screen()):
            if text in line and (where is None or re.search(where, line)):
                return sum(2 if unicodedata.east_asian_width(c) in 'WF' else 1 for c in line[:line.index(text)]) + 2, y + 1
        raise AssertionError(f'{text!r} is not on the screen')

    def click_on(self, text, where=None):
        self.click(*self.place(text, where))
        time.sleep(0.3)

    def paste(self, text):
        self.type('\x1b[200~' + text + '\x1b[201~')

    def close(self):
        for sock in ('r-term', 'r-ui', 'r'):
            self.tmux('kill-server', sock=sock, check=False)
        for home in (self.far, *self.others):
            subprocess.run(['tmux', '-L', 'r', 'kill-server'], env={**self.env, 'TMUX_TMPDIR': f'{home}/tmux'}, capture_output=True)
        left = lambda: subprocess.run(['pgrep', '-f', self.home + '/'], capture_output=True, text=True).stdout.split()
        for pid in left():
            try:
                os.kill(int(pid), signal.SIGTERM)  # what runs in the background, such as sharing
            except ProcessLookupError:
                pass  # it has just ended by itself
        end = time.time() + 3
        while left() and time.time() < end:  # some save something at the end, which would bring the directory back
            time.sleep(0.05)
        shutil.rmtree(self.home, ignore_errors=True)


def until(f, what, seconds=8):
    end = time.time() + seconds
    while time.time() < end:
        if f():
            return
        time.sleep(0.05)
    raise AssertionError(what() if callable(what) else what)


A, B, C = (c * 8 + '-0000-4000-8000-000000000000' for c in 'abc')


NAMED = [{'type': 'custom-title', 'customTitle': '1231-我的主题'}]


def rows(w, far=False):
    return [(s['id'], s.get('title'), bool(s.get('host')), s.get('job')) for s in w.ls(far)]


def share(w, *options):
    """Lets "mac" join "hub"."""
    w.settings('mac', name='mac')
    r = w.caio('share', 'add', 'hub', *options, far='mac')
    assert '已连接，那边叫 mac' in r.stdout, r
    return r.stdout


def machines(w):
    """The machines the form for a new session offers."""
    w.key('n')
    time.sleep(0.3)
    line = w.left().split('\n')[3]
    w.key('Escape')
    return line.split()


def free_port():
    with socket.socket() as c:
        c.bind(('127.0.0.1', 0))
        return c.getsockname()[1]


def boxed(w, far):
    """Lets the stand-ins of a machine look like the real CLIs."""
    open(f'{w.at(far)}/work/.box', 'w').close()
