"""The parts of the window: focus, shortcuts, mouse, the form for a new session and the shell."""

import glob
import json
import os
import re
import shutil
import signal
import sys
import time

from world import A, B, C, CAIO, LIST, Terminal, cut, rows, slow_tmux, stub, until


def test_width_of_the_list(w):
    """The list keeps its width when the terminal changes, and remembers a dragged border."""
    w.start()
    for columns in (200, 90, 220, 150):
        w.resize(columns)
        until(lambda: w.list_width() == LIST, f'{w.list_width()} columns in a terminal of {columns}')
    w.key('M-h')
    w.resize(180)
    time.sleep(0.3)
    w.key('M-h')
    until(lambda: w.list_width() == LIST, f'{w.list_width()} columns after hiding')
    for button, x, end in ((0, LIST + 1, 'M'), (32, 45, 'M'), (32, 51, 'M'), (0, 51, 'm')):  # press, drag, release
        w.type(f'\x1b[<{button};{x};10{end}')
    until(lambda: w.list_width() == 50, f'{w.list_width()} columns after dragging')
    until(lambda: json.load(open(f'{w.home}/.local/state/caio/list.json')).get('width') == 50 if os.path.exists(f'{w.home}/.local/state/caio/list.json') else False, 'the width was not stored')
    w.resize(140)
    time.sleep(1.2)
    assert w.list_width() == 50, w.list_width()


def test_keys_on_the_welcome_screen(w):
    """The keys named on the welcome screen work there."""
    w.start()
    w.history(A, '第一个')
    time.sleep(6)
    w.key('C-\\')
    time.sleep(0.2)
    w.key('?')
    w.wait('help', w.left, '随处可用')
    w.key('Escape', 'C-\\')
    time.sleep(1.2)
    w.key('Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    w.type('hello')
    until(lambda: w.typed(A) == 'hello', f'typed {w.typed(A)!r}, the focus is on the {w.focus()}')


def test_help_on_a_small_terminal(w):
    """The whole help can be read in 15 lines."""
    w.start()
    w.resize(150, 15)
    time.sleep(0.5)
    w.key('?')
    w.wait('help', w.left, '翻看')
    assert '标记' not in w.left()
    w.key('NPage', 'NPage', 'NPage')
    w.wait('end of the help', w.left, '标记')
    w.key('q')
    w.wait('list', w.left, 'caio')


def test_directory_completion(w):
    """Right goes into directories below the home directory, and a typed directory can be used itself."""
    for d in ('code/alpha', 'code/beta'):
        os.makedirs(f'{w.home}/{d}')
    w.start()
    w.key('n')
    w.type('~/code')
    w.wait('suggestion', w.left, r' ~/code *\n')
    w.key('Right')
    w.wait('its directories', w.left, '~/code/alpha')
    w.key('Right')
    w.wait('the first one of them', w.left, '› ~/code/alpha/')
    w.key('C-w', 'C-w')
    w.wait('back', w.left, '› ~/code/ ')
    w.key('Enter')
    until(lambda: [s['dir'] for s in w.ls() if s.get('host')] == [f'{w.home}/code'], w.ls())


def test_settings(w):
    """Editing the machines keeps everything else in a settings file that is a link, and a wrong key is named."""
    path, real = f'{w.home}/.config/caio/config.json', f'{w.home}/dotfiles.json'
    with open(real, 'w') as f:
        json.dump({'machines': ['a', 'b'], 'width': 200, 'future': {'x': 1}}, f)
    os.remove(path)
    os.symlink(real, path)
    assert w.caio('machine', 'rm', 'a').returncode == 0
    assert os.path.islink(path) and json.load(open(real)) == {'machines': ['b'], 'width': 200, 'future': {'x': 1}}
    for key, good in (('cmd+down', False), ('M-S-Down', True), ('C-\\', True), ('f5', True), ('^x', True)):
        with open(real, 'w') as f:
            json.dump({'keys': {'next': key}}, f)
        r = w.caio('ls')
        assert (r.returncode == 0) == good and (good or 'config.json' in r.stderr), (key, r.stderr)


def test_mistyped_directory(w):
    """The form comes back with what was typed."""
    w.start()
    w.key('n')
    w.type('~/wrok')
    w.key('Enter')
    w.wait('reason', w.left, '不存在')
    w.wait('form', w.left, '› ~/wrok')
    w.key('BSpace', 'BSpace', 'BSpace')
    w.type('ork')
    w.wait('directory', w.left, r' ~/work *\n')
    w.key('Enter')
    w.wait('it starts', w.right, 'stand-in')


def test_typed_directory(w):
    """A directory that is typed in full is used, whatever else begins like it."""
    for d in ('code/Lab-old', 'code/lab/x', 'code/lab-new'):
        os.makedirs(f'{w.home}/{d}')
    w.start()
    w.key('n')
    w.type('~/code/lab')
    w.wait('suggestion', w.left, r' ~/code/lab *\n')
    w.key('Right')
    w.wait('into it', w.left, '› ~/code/lab/ ')
    w.key('BSpace', 'Enter')
    until(lambda: [s['dir'] for s in w.ls()] == [f'{w.home}/code/lab'], w.ls())


def test_question_and_shortcut(w):
    """Going to another session withdraws the question whether to close the first, and the shortcut finds a waiting one."""
    w.history(A, '第一个')
    w.history(B, '第二个', age=7200)
    w.start()
    w.open('第二个')
    w.open('第一个')
    w.key('x')
    w.wait('question', w.left, '关闭“第一个”')
    w.key('M-Down')
    w.wait('next one', w.status, '第二个')
    w.key('y')
    time.sleep(1.5)
    assert len([s for s in w.ls() if s.get('host')]) == 2 and '确定' not in w.left(), w.left()
    w.tell(B, 'wait')
    w.wait('count', w.left, '1 等你')
    assert w.focus() == 'list'
    w.key('M-w')
    until(lambda: w.focus() == 'view', 'the shortcut did not go to the shown session')


def test_one_modifier(w):
    """Alt with a letter does from inside a session what the letter does in the list."""
    w.history(A, '第一个')
    w.history(B, '第二个', age=7200)
    w.start()
    w.open('第二个')
    w.open('第一个')
    for hide in ('h', 'Left', 'M-h'):
        w.key(hide)
        until(lambda: w.focus() == 'view' and w.list_width() == LIST and '第二个' not in w.left(), f'{hide} does not hide the list')
        w.key('M-l')
        w.wait('it is back', w.left, '第二个')
        until(lambda: w.focus() == 'list', 'the focus is not in the list')
    until(lambda: w.status().startswith(' 列表 ') and w.status().rstrip().endswith('会话'), 'the line below does not name the list')
    assert w.selected()
    w.key('M-l')
    until(lambda: w.focus() == 'view', 'the focus is not in the session')
    until(lambda: w.status().startswith(' 会话 ') and w.status().rstrip().endswith('列表') and not w.selected(), 'it does not show that the session has the focus')
    w.key('M-h', 'M-h')
    w.wait('it is back', w.left, '第二个')
    until(lambda: w.focus() == 'list', 'the list has come back without the focus')
    w.key('M-l')
    until(lambda: w.focus() == 'view', 'the focus is not in the session')
    w.key('M-n')
    w.wait('form', w.left, '新建会话')
    assert w.focus() == 'list'
    w.key('Escape')
    until(lambda: w.focus() == 'view', 'Esc does not return to the session')
    w.key('M-l', 'M-n')
    w.wait('form', w.left, '新建会话')
    w.key('Escape')
    time.sleep(0.4)
    assert w.focus() == 'list'
    w.tell(B, 'wait')
    w.wait('count', w.left, '1 等你')
    w.key('w')
    w.wait('the waiting one', w.status, '第二个')
    assert w.typed(A) == w.typed(B) == '', (w.typed(A), w.typed(B))


def test_switcher(w):
    """While the list is hidden, a small window shows where the shortcuts go. It does not take what is typed meanwhile."""
    ids = {'第一个': A, '第二个': B, '第三个': C}
    for name, sid in ids.items():
        w.history(sid, name, cwd=f'{w.home}/work')
    w.start()
    for name in ids:
        w.open(name)
    small = lambda: [cut(line, 0, 46) for line in w.screen() if line[:1] in '╭│╰' and line[:1]]
    marked = lambda: [re.sub(r'\x1b\[[0-9;:]*m', '', line) for line in w.tmux('capture-pane', '-p', '-e', '-t', '=t:').split('\n') if re.search(r'48;5;24(?!\d)', line) and '│' in line[:40]]
    w.key('M-Down')
    w.wait('next', w.status, '第一个')
    w.key('C-Up')
    w.wait('previous', w.status, '第三个')
    w.key('C-Down')
    w.wait('next', w.status, '第一个')
    time.sleep(0.4)
    assert not small(), 'it covers the list'
    w.key('M-h')
    until(lambda: w.focus() == 'view' and '第二个' not in w.left(), 'the list is not hidden')
    w.key('M-Down')
    until(lambda: len(small()) == 5 and all(any(n in line for line in small()) for n in ids), 'the small window does not show')
    until(lambda: len(marked()) == 1 and '第二个' in marked()[0], 'it does not mark the session')
    w.key('C-Down')  # what VS Code sends for Alt+Down
    until(lambda: any('第三个' in line for line in marked()), 'it does not follow')
    w.type('你好 abc')  # at once, as from an input method
    until(lambda: not small(), 'it stays although something is typed', 1)
    until(lambda: w.typed(C) == '你好 abc', repr(w.typed(C)))
    w.key('M-Up', 'Enter')
    until(lambda: w.typed(B) == '\r', repr(w.typed(B)))
    w.key('M-Up')
    until(lambda: small(), 'the small window does not show')
    until(lambda: not small(), 'it does not go away', 3)
    w.key('M-Up', 'M-l')
    until(lambda: w.focus() == 'list' and '第二个' in w.left() and not small(), 'the list does not come back')
    assert w.typed(A) == '', repr(w.typed(A))


def test_console(w):
    """A shell of its own in the directory of the session, which goes on while it is hidden."""
    os.makedirs(f'{w.home}/code/one'), os.makedirs(f'{w.home}/code/two')
    w.history(A, '第一个', cwd=f'{w.home}/code/one'), w.history(B, '第二个', cwd=f'{w.home}/code/two')
    w.start()
    w.open('第二个')
    w.open('第一个')
    w.key('M-l')
    w.key('M-c')
    until(lambda: (w.console() or '').strip() and w.focus() == 'console', 'it does not open')
    w.wait('it says where it is', w.status, '终端.*~/code/one.*收起')
    w.type('basename $PWD; x=kept; sleep 1 && echo d''one > here')
    w.key('Enter')
    until(lambda: re.search(r'\n *one *(\n|$)', w.console()), w.console)
    w.key('M-c')
    until(lambda: not w.console(), 'the key does not hide it')
    until(lambda: os.path.exists(f'{w.home}/code/one/here'), 'it stopped when it was hidden')
    assert w.typed(A) == '' and w.focus() == 'view' and len([s for s in w.ls() if s.get('host')]) == 2, (w.typed(A), w.ls())
    w.key('M-c')
    until(lambda: (w.console() or '').strip(), 'it does not come back')
    w.type('echo =$x=')
    w.key('Enter')
    until(lambda: '=kept=' in w.console(), w.console)
    w.type('sleep 50')
    w.key('Enter')
    time.sleep(0.4)
    w.key('C-z')  # here is a shell that can continue it
    until(lambda: 'Stopped' in w.console(), w.console)
    w.type('kill %1; clear')
    w.key('Enter')
    # It goes when the user goes to a session in another directory, and the key then asks for the one of that.
    w.key('M-Down')
    w.wait('next', w.status, '第二个')
    until(lambda: not w.console() and w.focus() == 'view', w.panes)
    w.key('M-c')
    w.wait('the other directory', w.status, '终端.*~/code/two')
    until(lambda: (w.console() or '').strip(), 'there is nothing in it')
    w.type('false; exit')
    w.key('Enter')
    until(lambda: not w.console(), 'it stays after exit')
    w.key('M-c')
    until(lambda: (w.console() or '').strip(), 'there is no new one')
    w.key('M-l')
    until(lambda: w.focus() == 'list', 'the focus is not in the list')
    assert w.console(), 'it is gone'
    w.key('c')
    until(lambda: w.focus() == 'console', 'the key of the list does not lead to it')
    w.key('M-w')
    until(lambda: w.focus() == 'view', 'the keys of caio do not work in it')
    w.key('M-c', 'M-c')
    until(lambda: not w.console() and w.panes()['view']['height'] == 41, w.panes)
    assert w.typed(A) == w.typed(B) == '', (w.typed(A), w.typed(B))


def test_console_goes_with_the_session(w):
    """Each directory has the console that was opened there, the focus stays in the session, and closing it folds the console."""
    for sid, name, place in ((C, '第三个', 'one'), (B, '第二个', 'two'), (A, '第一个', 'one')):
        os.makedirs(f'{w.home}/code/{place}', exist_ok=True)
        w.history(sid, name, cwd=f'{w.home}/code/{place}')
    w.start()
    for name in ('第二个', '第三个', '第一个'):
        w.open(name)
    order = ['第一个', '第二个', '第三个']  # in which the keys go through them, and then from the start

    def go(key, name):
        w.key(key)
        w.wait(f'{key} to {name}', w.status, name)

    shows = lambda text: until(lambda: text in (w.console() or '') and w.focus() == 'view', lambda: (text, w.panes(), w.console()))
    none = lambda: until(lambda: not w.console() and w.focus() == 'view' and w.panes()['view']['height'] == 41, w.panes)
    w.key('M-l', 'M-c')
    until(lambda: (w.console() or '').strip() and w.focus() == 'console', 'it does not open')
    w.type('clear; echo in-$((1))-place')
    w.key('Enter')
    until(lambda: 'in-1-place' in w.console(), w.console)
    steps = [('M-Down', order[1]), ('M-Down', order[2])]
    go(*steps[0])
    none()
    go(*steps[1])  # in the directory of the first one
    shows('in-1-place')
    w.type('给会话的')
    until(lambda: w.typed(C) == '给会话的', repr(w.typed(C)))
    pane = w.panes()['console']['id']
    go('M-Down', order[0])
    time.sleep(0.5)
    shows('in-1-place')
    assert w.panes()['console']['id'] == pane, 'it was opened again for the same directory'
    go('M-Down', order[1])
    none()
    w.key('M-c')
    until(lambda: (w.console() or '').strip() and w.focus() == 'console', 'it does not open')
    w.type('clear; echo in-$((2))-place')
    w.key('Enter')
    until(lambda: 'in-2-place' in w.console(), w.console)
    # From one to the other, also while the list is hidden, and faster than the shells can follow.
    w.key('M-Up')
    shows('in-1-place')
    w.key('M-h')
    until(lambda: w.panes()['view']['width'] == 150, w.panes)
    w.key('M-Down')
    shows('in-2-place')
    w.key('M-Down', 'M-Down', 'M-Down', 'M-Up', 'M-Up')
    w.wait('the last of them', w.status, order[2])
    shows('in-1-place')
    time.sleep(1)
    shows('in-1-place')
    # Hidden by the user it stays hidden, and the other one does not.
    w.key('M-c')
    until(lambda: w.focus() == 'console', 'the key does not lead to it')
    w.key('M-c')
    none()
    w.key('M-Up')
    shows('in-2-place')
    w.key('M-Down')
    w.wait('back', w.status, order[2])
    none()
    w.key('M-h')
    until(lambda: w.focus() == 'list' and w.list_width() == LIST, w.panes)
    # It goes with the session that is closed, and what it shows is still there.
    w.key('M-l', 'M-Up')
    shows('in-2-place')
    w.key('M-l', 'x', 'y')
    w.wait('closed', w.right, '会话已结束')
    until(lambda: not w.console() and w.panes()['view']['height'] == 41, w.panes)
    w.open(order[1])
    time.sleep(0.5)
    assert not w.console(), 'it comes back without being asked for'
    w.key('M-l', 'M-c')
    until(lambda: 'in-2-place' in (w.console() or '') and w.focus() == 'console', w.console)
    # Who is typing in it when the session ends goes on.
    w.tell(B, 'exit')
    w.wait('ended', w.right, '会话已结束')
    w.type('echo still-$((3))')
    w.key('Enter')
    until(lambda: 'still-3' in (w.console() or '') and w.focus() == 'console', w.console)


def test_console_cannot_follow(w):
    """If the console of the other directory does not open, the one of this directory does not stay in its place."""
    for sid, name, place in ((B, '第二个', 'two'), (A, '第一个', 'one')):
        os.makedirs(f'{w.home}/code/{place}')
        w.history(sid, name, cwd=f'{w.home}/code/{place}')
    w.start()
    shells = lambda: set(re.findall('console-.*', w.tmux('list-sessions', '-F', '#{session_name}', sock='r')))
    for name in ('第二个', '第一个'):
        w.open(name)
        before = shells()
        w.key('M-l', 'M-c')
        until(lambda: (w.console() or '').strip() and w.focus() == 'console' and len(shells()) > len(before), 'it does not open')
        w.type(f'clear; echo {name}-$((1))')
        w.key('Enter')
        until(lambda: f'{name}-1' in w.console(), w.console)
        if name == '第二个':
            gone = (shells() - before).pop()
            w.key('M-l')
            until(lambda: w.focus() == 'list', 'the list does not get the focus')
    w.tmux('kill-session', '-t', f'={gone}', sock='r')
    slow_tmux(w, ' -s console-', after='s=1')
    w.key('M-Down')
    w.wait('the other one', w.status, '第二个')
    until(lambda: not w.console() and w.focus() == 'view', lambda: (w.panes(), w.console()))
    w.wait('it says so', w.left, 'tmux')
    os.remove(f'{w.home}/bin/tmux')
    w.key('M-Down')
    until(lambda: '第一个-1' in (w.console() or '') and w.focus() == 'view', lambda: (w.panes(), w.console()))
    w.key('M-Down')
    until(lambda: not w.console(), w.console)


def test_console_mouse(w):
    """A click goes to the session and back, text in the console can be copied, and its height is the user's."""
    w.history(A, '第一个', cwd=f'{w.home}/work')
    w.start()
    w.tmux('set', '-s', 'set-clipboard', 'on')  # the terminal takes what is copied
    w.open('第一个')
    w.key('M-l', 'M-c')
    until(lambda: (w.console() or '').strip() and w.focus() == 'console', 'it does not open')
    p = w.panes()
    assert p['view']['height'] >= 20 and p['console']['top'] > p['view']['height'] and p['console']['left'] == p['view']['left'], p
    w.click(p['view']['left'] + 20, 5)
    until(lambda: w.focus() == 'view', 'a click does not lead to the session')
    w.type('给会话的')
    until(lambda: '给会话的' in w.typed(A), repr(w.typed(A)))
    w.click(p['console']['left'] + 20, p['console']['top'] + 5)
    until(lambda: w.focus() == 'console', 'a click does not lead back')
    w.type('clear; echo copy-$((40+2))-me')
    w.key('Enter')
    until(lambda: 'copy-42-me' in w.console(), w.console)
    at = p['console']['top'] + 1 + next(i for i, line in enumerate(w.console().split('\n')) if line.startswith('copy-42-me'))
    x = p['console']['left'] + 1
    w.type(f'\x1b[<0;{x};{at}M')
    w.type(f'\x1b[<32;{x + 4};{at}M\x1b[<32;{x + 10};{at}M')
    w.type(f'\x1b[<0;{x + 10};{at}m')
    until(lambda: w.tmux('show-buffer', check=False) == 'copy-42-me', lambda: repr(w.tmux('show-buffer', check=False)))
    w.type('echo typing-goes-on')
    w.key('Enter')
    until(lambda: '\ntyping-goes-on' in w.console(), w.console)
    # The border is dragged, and the height is the same the next time.
    line, x = p['console']['top'], p['console']['left'] + 30
    w.type(f'\x1b[<0;{x};{line}M')
    w.type(f'\x1b[<32;{x};{line - 3}M\x1b[<32;{x};{line - 6}M')
    w.type(f'\x1b[<0;{x};{line - 6}m')
    rows = p['console']['height'] + 6
    until(lambda: w.panes()['console']['height'] == rows, w.panes)
    time.sleep(0.5)
    w.key('M-c')
    until(lambda: not w.console(), 'it stays')
    w.key('M-c')
    until(lambda: w.panes().get('console', {}).get('height') == rows, w.panes)


def test_console_without_the_list(w):
    """Hiding the list leaves the console open, and each can come and go without the other."""
    for sid, name in ((A, '第一个'), (B, '第二个')):
        w.history(sid, name, cwd=f'{w.home}/work')
    w.start()
    w.open('第二个')
    w.open('第一个')
    w.key('M-l', 'M-c')
    until(lambda: (w.console() or '').strip() and w.focus() == 'console', 'it does not open')
    w.type('y=still')
    hidden = lambda: not w.panes()['list']['shown'] and w.panes()['view']['width'] == 150 and ' caio ' not in w.left()
    w.key('M-h')
    until(hidden, w.panes)
    assert w.focus() == 'console' and w.panes()['console']['width'] == 150, w.panes()
    w.type('_here; echo =$y=')
    w.key('Enter')
    until(lambda: '=still_here=' in w.console(), w.console)
    # Switching shows the small window, and what is typed goes to the session.
    w.key('M-Down')
    w.wait('next', w.status, '第二个')
    w.type('你好')
    until(lambda: w.typed(B) == '你好', repr(w.typed(B)))
    assert w.console() and hidden(), w.panes()
    # The terminal changes its size meanwhile, and the list fails.
    w.resize(150, 36)
    time.sleep(0.3)
    pid = w.tmux('display', '-p', '-t', w.panes()['list']['id'], '#{pane_pid}', sock='r-ui')
    os.kill(int(pid), signal.SIGKILL)
    until(lambda: w.tmux('display', '-p', '-t', w.panes()['list']['id'], '#{pane_pid}', sock='r-ui') != pid, 'the list does not start again')
    time.sleep(1)
    w.key('M-h')
    until(lambda: w.focus() == 'list' and w.list_width() == LIST and '第一个' in w.left(), lambda: (w.panes(), w.left()))
    p = w.panes()
    assert p['list']['height'] == 35 and p['view']['width'] == p['console']['width'] == 113, p
    w.key('h')
    until(lambda: hidden() and w.focus() == 'view', w.panes)
    # Closed, the list stays hidden. Opened again, it does not bring the list back.
    w.key('M-c', 'M-c')
    until(lambda: not w.console() and w.panes()['view']['height'] == 35 and w.focus() == 'view' and ' caio ' not in w.left(), lambda: (w.panes(), w.left()))
    w.key('M-c')
    until(lambda: (w.console() or '').strip() and hidden(), w.panes)
    w.key('M-l')
    until(lambda: w.focus() == 'list' and w.list_width() == LIST and w.console(), w.panes)
    w.key('M-l')
    until(lambda: w.focus() == 'view', w.panes)
    w.key('M-c', 'M-h', 'M-n')
    until(lambda: w.focus() == 'list' and '新建' in w.left(), w.left)
    w.key('Escape', 'M-c', 'M-h')
    until(lambda: hidden() and w.focus() == 'console', w.panes)
    w.type('exit')
    w.key('Enter')
    until(lambda: not w.console() and w.panes()['view']['width'] == 150 and w.focus() == 'view', w.panes)
    w.key('M-h')
    until(lambda: w.focus() == 'list' and w.list_width() == LIST, w.panes)
    assert w.typed(A) == '' and w.typed(B) == '你好', (w.typed(A), w.typed(B))


def test_console_escape(w):
    """Esc hides the console at the prompt. A program in it gets the key, and so does the shell if the user wants that."""
    w.history(A, '第一个', cwd=f'{w.home}/work')
    w.start()
    w.open('第一个')
    w.key('M-l', 'M-c')
    until(lambda: (w.console() or '').strip() and w.focus() == 'console', 'it does not open')
    w.type('z=there; cat -v')
    w.key('Enter')
    time.sleep(0.5)
    w.key('Escape', 'Enter')
    until(lambda: '^[' in (w.console() or ''), w.console)
    w.key('C-c')
    time.sleep(0.3)
    w.key('Escape')
    until(lambda: not w.console() and w.focus() == 'view', 'it stays')
    w.key('M-c')
    until(lambda: (w.console() or '').strip(), 'it does not come back')
    w.type('echo =$z=')
    w.key('Enter')
    until(lambda: '=there=' in w.console(), w.console)
    w.key('M-l', 'Escape')  # elsewhere the key means what it always did
    until(lambda: w.focus() == 'view', w.panes)
    w.key('Escape')
    until(lambda: w.typed(A) == '\x1b', repr(w.typed(A)))
    assert w.console()
    w.key('q', 'M-l', 'q')
    w.wait('closed', lambda: '\n'.join(w.screen()), 'caio-ended')
    w.settings(keep_escape=True)
    w.type(f'clear; {CAIO}')
    w.key('Enter')
    w.wait('window', w.left, '第一个')
    w.open('第一个')
    w.key('M-l', 'M-c')
    until(lambda: (w.console() or '').strip() and w.focus() == 'console', 'it does not open')
    w.key('Escape')
    time.sleep(1)
    assert w.console(), 'the shell does not get the key'


def test_two_windows(w):
    """The keys and the console of one window leave another one alone."""
    w.history(A, '第一个', cwd=f'{w.home}/work'), w.history(B, '第二个', cwd=f'{w.home}/work')
    w.start()
    w.open('第一个')
    first = w.tmux('list-sessions', '-F', '#{session_name}', sock='r-ui')
    try:
        w.tmux('-f', '/dev/null', 'new-session', '-d', '-s', 'other', '-x', '150', '-y', '42', f'env -u TMUX {CAIO}', sock='r-term2')
        until(lambda: '第二个' in w.tmux('capture-pane', '-p', '-t', 'other', sock='r-term2'), 'the other window does not open')

        def window(own):
            lines = w.tmux('list-panes', '-a', '-F', '#{session_name} #{pane_active} #{window_zoomed_flag} #{pane_width}x#{pane_height}', sock='r-ui').split('\n')
            return [line.split(' ', 1)[1] for line in lines if (line.split()[0] == first) == own]
        before = window(False)
        w.key('M-c')
        until(lambda: len(window(True)) == 3, lambda: window(True))
        w.key('M-h', 'M-l', 'M-l', 'M-c', 'M-c', 'M-h')
        until(lambda: [p.split()[:2] for p in window(True)] == [['0', '1'], ['1', '1']], lambda: window(True))
        assert window(False) == before, (before, window(False))
    finally:
        w.tmux('kill-server', sock='r-term2', check=False)


def test_file_manager(w):
    """The directory of the session opens, from inside it, from the list and from the shell."""
    os.makedirs(f'{w.home}/code/有 空格'), os.makedirs(f'{w.home}/code/two')
    w.history(A, '第一个', cwd=f'{w.home}/code/有 空格'), w.history(B, '第二个', cwd=f'{w.home}/code/two', age=7200)
    w.start()
    w.open('第一个')
    calls = lambda: open(f'{w.home}/open-calls').read().splitlines() if os.path.exists(f'{w.home}/open-calls') else []
    w.key('M-l', 'M-e')
    until(lambda: calls() == [f'{w.home}/code/有 空格'], calls)
    w.key('M-l', 'End', 'e')
    until(lambda: calls()[1:] == [f'{w.home}/code/two'], calls)
    w.key('c')
    until(lambda: w.console(), 'the shell does not open')
    w.key('M-e')
    until(lambda: calls()[2:] == [f'{w.home}/code/two'] and w.console(), calls)
    assert w.typed(A) == '', w.typed(A)


def test_file_manager_at_once(w):
    """The directory of a shell that has just opened is known, also on a slow computer."""
    os.makedirs(f'{w.home}/code')
    w.history(A, '第一个', cwd=f'{w.home}/code')
    w.start()
    slow_tmux(w, 'list-panes -s', before='sleep 1')
    w.key('End', 'c')
    until(lambda: w.console(), 'the shell does not open')
    w.key('M-e')
    until(lambda: os.path.exists(f'{w.home}/open-calls'), 'nothing opens')
    assert open(f'{w.home}/open-calls').read() == f'{w.home}/code\n', open(f'{w.home}/open-calls').read()


def test_file_manager_of_windows(w):
    """In WSL the directory opens in the Explorer, which always ends with an error and knows no path of Linux."""
    os.makedirs(f'{w.home}/code/有 空格')
    w.history(A, '第一个', cwd=f'{w.home}/code/有 空格')
    stub(f'{w.home}/bin/explorer.exe', f'echo "$@" in "$PWD" >> {w.home}/explorer-calls; exit 1')
    w.env['WSL_DISTRO_NAME'] = 'Ubuntu'
    w.start()
    w.key('End', 'e')
    until(lambda: os.path.exists(f'{w.home}/explorer-calls'), 'the Explorer does not open')
    assert open(f'{w.home}/explorer-calls').read() == f'. in {w.home}/code/有 空格\n', open(f'{w.home}/explorer-calls').read()
    w.wait('no error', w.words, '已在文件管理器中打开')
    assert not os.path.exists(f'{w.home}/open-calls')


def test_keys_during_the_opening(w):
    """Nobody has to wait for the animation: keys count while it runs."""
    w.history(A, '第一个')
    Terminal.start(w)
    w.wait('list', w.left, '第一个')
    w.key('Enter', pause=0)
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    w.wait('listed', w.left, '活跃')
    w.key('C-\\', 'x', 'y')
    w.wait('ended', w.right, '会话已结束')


def test_border_at_the_edge(w):
    """The list cannot be dragged away, and a width set later in the settings counts."""
    w.start()
    drag = lambda *columns: [w.type(f'\x1b[<{b};{x};10{e}') for b, x, e in ((0, columns[0], 'M'), *((32, x, 'M') for x in columns[1:]), (0, columns[-1], 'm'))]
    drag(LIST + 1, 20, 4)
    until(lambda: w.list_width() == 24, f'{w.list_width()} columns')
    drag(25, 40, 51)
    until(lambda: w.list_width() == 50, f'{w.list_width()} columns')
    path = f'{w.home}/.config/caio/config.json'
    for setting, expected in ((36, 50), (30, 30)):
        settings = json.load(open(path))
        json.dump({**settings, 'width': setting}, open(path, 'w'))
        w.key('q')
        time.sleep(0.5)
        w.type(CAIO)
        w.key('Enter')
        w.wait('window', w.right, '打开选中的会话')
        until(lambda: w.list_width() == expected, f'{w.list_width()} columns with {setting} in the settings')


def test_list_of_two_windows(w):
    """What one window remembers does not erase what the other does."""
    w.history(A, '今天的', age=1)
    w.start()
    w.tmux('new-session', '-d', '-s', 't2', '-x', '150', '-y', '42', f'unset TMUX; {CAIO}')
    until(lambda: '今天的' in w.tmux('capture-pane', '-p', '-t', '=t2:'), 'no second window')
    time.sleep(2)  # while a window opens, tmux can lose track of a drag in another one
    path = f'{w.home}/.local/state/caio/list.json'
    for button, x, end in ((0, LIST + 1, 'M'), (32, 45, 'M'), (32, 51, 'M'), (0, 51, 'm')):
        w.type(f'\x1b[<{button};{x};10{end}')
    until(lambda: os.path.exists(path), 'the width was not stored')
    w.tmux('send-keys', '-t', '=t2:', 'z')
    until(lambda: json.load(open(path)).get('folded'), 'nothing was folded')
    assert json.load(open(path)).get('width') == 50, open(path).read()


def test_narrow_status_line(w):
    """Who waits is visible also when title and path are long."""
    long = f'{w.home}/work/' + 'a-long-directory-name/' * 3
    os.makedirs(long)
    w.history(A, '一个相当长的会话标题用来占满状态栏', cwd=long.rstrip('/'))
    w.history(B, '等待', age=7200)
    w.start()
    w.open('等待')
    w.open('一个相当长')
    w.tell(B, 'wait')
    w.key('M-h')
    w.resize(80)
    w.wait('count', w.status, r'1 个在等你.*列表')


def test_light_terminal(w):
    """The colours fit the background of the terminal, or the settings."""
    w.history(A, '浅色')
    w.start(colours='fg=#333333,bg=#ffffff')
    w.wait('list', w.left, '浅色')
    drawn = lambda: w.tmux('capture-pane', '-p', '-e', '-t', '=t:')
    until(lambda: '48;5;153m' in drawn() and '48;5;254' in drawn(), 'the colours are for a dark terminal')
    until(lambda: not re.search(r'38;5;255(?!\d)', drawn()), 'something is as bright as the background')  # after the opening
    # A terminal that changes with the time of day.
    w.tmux('set', '@caio_light', '', sock='r-ui')
    until(lambda: '48;5;24m' in drawn() and '48;5;235' in drawn(), 'it does not change with the terminal')
    w.key('q')
    w.wait('closed', lambda: '\n'.join(w.screen()), 'caio-ended')
    w.settings(theme='light')
    w.tmux('send-keys', '-t', '=t:', CAIO, 'Enter')
    until(lambda: '48;5;153m' in drawn(), 'the setting has no effect')


def test_clicks(w):
    """What names a key or a choice can be clicked instead."""
    w.history(A, '第一个')
    w.history(B, '第二个', age=9000)
    stub(f'{w.home}/bin/codex', 'sleep 99')
    w.start()
    w.click_on('新建', '搜索')
    w.wait('form', w.left, '新建会话')
    w.click_on('codex')
    until(lambda: re.search(r'\x1b\[[0-9;]*38;5;115[0-9;]*m codex', w.tmux('capture-pane', '-p', '-e', '-t', '=t:')), 'codex was not chosen')
    w.click_on('claude')
    w.click_on('~/work')
    w.wait('it starts', w.right, 'stand-in')
    until(lambda: len([s for s in w.ls() if s.get('host')]) == 1, w.ls)
    w.wait('listed', w.left, '新会话')
    w.click_on('新会话')
    w.key('M-l')
    w.click_on('关闭', '改名')
    w.wait('question', w.left, 'y 确定')
    w.click_on('取消', '确定')
    until(lambda: 'y 确定' not in w.left(), 'the question stays')
    assert [s for s in w.ls() if s.get('host')]
    w.click_on('关闭', '改名')
    w.click_on('确定', '取消')
    until(lambda: not [s for s in w.ls() if s.get('host')], 'it was not closed')
    w.wait('footer', w.left, '帮助')  # once the notice has been read
    w.click_on('帮助', '搜索')
    w.wait('help', w.left, '随处可用')
    w.click(5, 5)
    until(lambda: '随处可用' not in w.left(), 'a click does not close the help')
    # Who waits: at the top of the list, and below while that is hidden.
    w.open('第一个')
    w.open('第二个')
    w.tell(A, 'wait')
    w.wait('counted', w.left, '1 等你')
    assert '在等你' not in w.status(), w.status()
    w.click_on('1 等你')
    w.wait('it is shown', w.right, 'stand-in aaaaaaaa')
    w.key('M-Down', 'M-h')
    w.wait('the other one', w.status, '第二个')
    w.wait('counted below', w.status, '1 个在等你')
    w.click_on('1 个在等你')
    w.wait('it is shown', w.status, '第一个')
    time.sleep(1.7)  # the small window
    w.click_on('会话', '第一个')
    until(lambda: w.focus() == 'list' and '第一个' in w.left(), 'the list does not come back')


def test_copied(w):
    """What is selected with the mouse is in the clipboard, whatever the terminal allows, and the user is told."""
    w.history(A, '复制')
    w.start()
    w.key('Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    for button, x, end in ((0, LIST + 2, 'M'), (32, LIST + 6, 'M'), (32, LIST + 10, 'M'), (0, LIST + 10, 'm')):
        w.type(f'\x1b[<{button};{x};1{end}')
    w.wait('told', w.status, '已复制')
    if sys.platform == 'darwin':
        until(lambda: os.path.exists(f'{w.home}/clipboard') and open(f'{w.home}/clipboard').read() == 'stand-in', 'it is not in the clipboard')
        assert 'UTF-8' in open(f'{w.home}/clipboard-locale').read()  # without it pbcopy drops Chinese
    until(lambda: '已复制' not in w.status(), 'it stays')
    assert '复制' in w.status() and '列表' in w.status(), w.status()
    # The same while a second window is the one that was used last.
    w.tmux('new-session', '-d', '-s', 't2', '-x', '150', '-y', '42', f'unset TMUX; {CAIO}')
    until(lambda: '复制' in w.tmux('capture-pane', '-p', '-t', '=t2:'), 'no second window')
    time.sleep(1.5)
    for button, x, end in ((0, LIST + 2, 'M'), (32, LIST + 6, 'M'), (32, LIST + 10, 'M'), (0, LIST + 10, 'm')):
        w.type(f'\x1b[<{button};{x};1{end}')
    w.wait('told', w.status, '已复制')
    w.tmux('send-keys', '-t', '=t2:', 'j')
    until(lambda: '已复制' not in w.status(), 'it stays')


def test_numbers(w):
    """Alt with a digit goes to the session with this number, which the list shows. In the list the digit does it."""
    for sid, name in ((A, '甲'), (B, '乙'), (C, '丙')):
        w.history(sid, name)
    w.start()
    for name in '甲乙丙':
        w.open(name)
    w.wait('numbers', w.left, r'(?s)甲.*1 claude.*乙.*2 claude.*丙.*3 claude')
    w.key('1')
    w.wait('first', w.right, 'stand-in aaaaaaaa')
    assert w.focus() == 'view'
    w.key('M-3')
    w.wait('third', w.right, 'stand-in cccccccc')
    w.key('M-c')
    w.wait('shell', lambda: w.console() or '', r'\$')
    w.key('M-2')
    w.wait('second', w.right, 'stand-in bbbbbbbb')
    assert w.focus() == 'view'
    w.key('M-9')
    w.type('x')
    until(lambda: w.typed(B) == 'x', repr(w.typed(B)))
    # In the small window, too, which shows the numbers.
    w.key('M-h', 'M-Down', 'M-1')
    w.wait('first', lambda: '\n'.join(w.screen()), 'stand-in aaaaaaaa')
    w.type('y;')
    until(lambda: w.typed(A) == 'y;', lambda: repr(w.typed(A)))
    assert w.typed(C) == '', repr(w.typed(C))


def test_own_keys(w):
    """A key the user has chosen wins over what caio does with it otherwise."""
    w.settings(keys={'new': 'M-1', 'console': 'M-n'})
    w.history(A, '甲')
    w.start()
    w.open('甲')
    w.key('Enter', 'M-1')
    w.wait('form', w.left, '新建会话')
    w.key('Escape', 'M-n')
    w.wait('shell', lambda: w.console() or '', r'\$')
    w.key('M-n', 'M-h', 'M-Down', 'M-n')  # from the small window, too
    until(lambda: w.console(), 'the small window takes the key for another one')


def test_search_from_a_session(w):
    """It can be started anywhere, and Esc brings everything back as it was."""
    for i, (sid, name) in enumerate(((A, '甲的事'), (B, '乙的事'), (C, '丙的事'))):
        w.history(sid, name, age=100 * i)
    w.start()
    w.open('乙的事')
    w.key('End')
    until(lambda: '丙的事' in w.selected(), w.selected)
    w.key('/')
    w.type('甲的')
    w.wait('found', w.left, r'/ 甲的 +1 ')
    w.wait('its own keys', w.left, '回车 打开')
    w.key('Escape')
    until(lambda: '丙的事' in w.selected(), w.selected)
    w.key('Escape')
    until(lambda: w.focus() == 'view', w.focus)
    w.key('M-/')
    w.type('没有的')
    w.wait('nothing', w.left, '没有匹配')
    w.key('Escape')
    until(lambda: w.focus() == 'view', 'Esc does not lead back to the session')
    w.type('接着')
    until(lambda: w.typed(B) == '接着', repr(w.typed(B)))


def test_chinese_input(w):
    """An input method writes the marks of the keys in its own way. A text in Chinese and a pasted one are for the session."""
    w.history(A, '输入法')
    w.start()
    w.type('？')
    w.wait('help', w.left, '随处可用')
    w.key('Escape')
    w.type('你好')
    w.wait('explained', w.left, '打开一个会话再输入')
    w.type('／')
    w.type('输入')
    w.key('Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    w.key('M-l')
    w.type('你好吗')
    until(lambda: w.typed(A).replace('\x1b[200~', '').replace('\x1b[201~', '') == '你好吗' and w.focus() == 'view', lambda: repr(w.typed(A)))
    w.key('M-l')
    w.paste('fix it')
    until(lambda: 'fix it' in w.typed(A) and w.focus() == 'view', lambda: repr(w.typed(A)))
    # An input method that knows both languages writes them at once.
    for text in ('fix这个bug', 'x y', 'quit now', 'just do it', 'kill 掉它', 'kk ok'):
        w.key('M-l')
        w.type(text)
        until(lambda: text in w.typed(A) and w.focus() == 'view', lambda: repr(w.typed(A)))
    assert [bool(s.get('host')) for s in w.ls()] == [True], 'a letter was taken for a command'
    w.key('M-l')
    w.type('/输入')  # over a slow connection the keys arrive together
    w.wait('search', w.left, r'/ 输入 +1 ')
    w.key('Escape')
    w.type('fix\rthis now')
    until(lambda: w.typed(A).replace('\x1b[200~', '').replace('\x1b[201~', '').endswith('fix\rthis now'), lambda: repr(w.typed(A)))


def test_left_arrow(w):
    """It folds the directory first, as in every list with folders, and then hides the list."""
    w.history(A, '开着的')
    w.history(B, '历史一', age=9000)
    w.history(C, '历史二', age=9900)
    w.start()
    w.open('开着的')
    w.key('End')
    until(lambda: '历史二' in w.selected(), w.selected)
    w.key('Left')
    until(lambda: '▸ work' in w.selected(), w.selected)
    w.key('Right')
    until(lambda: '历史一' in w.selected(), w.selected)
    w.key('Left', 'Left')
    until(lambda: '历史' not in w.left() and w.focus() == 'view', 'the list is not hidden')


def test_opening_again(w):
    """u takes back the last closing."""
    w.history(A, '误关的')
    w.start()
    w.open('误关的')
    w.key('x', 'y')
    w.wait('said', w.left, '按 u')
    until(lambda: not [s for s in w.ls() if s.get('host')], 'it was not closed')
    w.key('u')
    until(lambda: [s['id'] for s in w.ls() if s.get('host')] == [A], 'it does not come back')
    w.key('M-l', 'x', 'y')
    w.wait('said', w.left, '按 u')
    w.click_on('按 u')  # as soon as it can be read, while the CLI may still be ending
    until(lambda: [s['id'] for s in w.ls() if s.get('host')] == [A], 'a click does not do it')
    w.key('M-l')
    w.key('u')
    w.wait('nothing left', w.left, '没有')


def test_where_it_was_started(w):
    """The first new session is for the directory in which caio was started, or for the one that is named."""
    os.makedirs(f'{w.home}/code/here')
    os.makedirs(f'{w.home}/code/there')
    w.history(A, '别处的')
    w.start(f'cd code/here; {CAIO}')
    w.key('n')
    w.wait('choices', w.left, r'当前 +~/code/here')
    w.key('Escape', 'q')
    w.wait('closed', lambda: '\n'.join(w.screen()), 'caio-ended')
    w.tmux('send-keys', '-t', '=t:', f'{CAIO} ../there', 'Enter')
    w.wait('form', w.left, r'(?s)新建会话.*当前 +~/code/there')
    w.key('Enter')
    until(lambda: [s['dir'] for s in w.ls() if s.get('host')] == [f'{w.home}/code/there'], w.ls)
    until(lambda: 'stand-in' in w.right() and w.focus() == 'view', 'it is not shown')
    w.key('M-l', 'q')
    w.wait('closed', lambda: '\n'.join(w.screen()), 'caio-ended')
    w.tmux('send-keys', '-t', '=t:', f'clear; {CAIO} ~', 'Enter')  # the home directory, because it was named
    w.wait('form', w.left, r'(?s)新建会话.*▸? *当前 +~ ')


def test_new_directory(w):
    """A directory that does not exist yet can be made on purpose, and a folder can be dropped on the form."""
    os.makedirs(f'{w.home}/a b')
    open(f'{w.home}/a b/file.txt', 'w').close()
    w.start()
    w.key('n')
    w.type('~/work/neu')
    w.wait('offer', w.left, '创建 +~/work/neu')
    w.key('Enter')
    w.wait('not by accident', w.left, '不存在。要新建它')
    w.key('Down', 'Enter')
    until(lambda: [s['dir'] for s in w.ls() if s.get('host')] == [f'{w.home}/work/neu'], w.ls)
    w.key('M-n')
    w.paste(f"'{w.home}/a b/file.txt' ")
    w.wait('its folder', w.left, r'~/a b')
    w.key('Enter')
    until(lambda: f'{w.home}/a b' in [s['dir'] for s in w.ls() if s.get('host')], w.ls)


def test_typing_right_after_switching(w):
    """A machine needs time to show another session. What is typed meanwhile goes to that one, and not to the one before."""
    real = shutil.which('tmux')
    stub(f'{w.home}/bin/tmux', f"""case "$*" in *switch-client*) [ -e {w.home}/slow ] && sleep $(cat {w.home}/slow);; esac
exec {real} "$@\"""")
    ids = {'第一个': A, '第二个': B, '第三个': C}
    for name, sid in ids.items():
        w.history(sid, name, cwd=f'{w.home}/work')
    w.start()
    for name in ids:
        w.open(name)
    w.key('M-l')
    slow = lambda seconds: print(seconds, file=open(f'{w.home}/slow', 'w'), flush=True)
    slow(1)
    got = {sid: '' for sid in ids.values()}

    def arrives(sid, text, what):
        got[sid] += text
        until(lambda: w.typed(sid) == got[sid], lambda: f'{what}: {[(n, w.typed(i)) for n, i in ids.items()]}')
        assert {i: w.typed(i) for i in got} == got, what

    w.key('M-Down', pause=0)
    w.type('一 a')
    w.key('Enter')
    arrives(A, '一 a\r', 'beside the list')
    w.key('M-Down', 'M-Down', pause=0)
    w.paste('贴')
    arrives(C, '贴', 'a text that is pasted after two steps')
    w.key('M-1', pause=0)
    w.type('b')
    arrives(A, 'b', 'by number')
    w.key('M-l')
    w.key('j', 'Enter', pause=0.05)
    w.type('c')
    arrives(B, 'c', 'from the list')
    # While the list is hidden, a small window takes the keys.
    w.key('M-h')
    until(lambda: w.panes()['view']['width'] == 150, 'the list is not hidden')
    w.key('M-Down', pause=0)
    w.type('二 d')
    w.key('Enter')
    arrives(C, '二 d\r', 'without the list')
    w.key('M-Up', pause=0.5)
    w.key('M-Up', pause=0)
    w.type('e')
    arrives(A, 'e', 'after two steps in the small window')
    time.sleep(1.5)
    w.key('M-Down', pause=0.5)
    w.key('M-3', pause=0)
    w.type('f')
    arrives(C, 'f', 'by number in the small window')
    # A machine that does not answer does not take the keyboard along.
    w.key('M-h', 'M-l')
    time.sleep(1.5)
    assert w.focus() == 'view'
    slow(6)
    w.key('M-Down', pause=0)
    w.type('g')
    time.sleep(1)
    assert w.typed(C) == got[C], 'it does not wait'
    w.wait('it says so', w.status, '正在切换到', 3)
    arrives(C, 'g', 'although the machine does not answer')


def test_switching_while_the_small_window_closes(w):
    """The small window goes away as soon as something is typed. A shortcut and letters at any moment around that are neither
    lost nor misled. On a computer that has far too much to do, tmux can lose one of some hundred letters (D92), but hardly
    twice in a row."""
    ids = {'第一个': A, '第二个': B, '第三个': C}
    for name, sid in ids.items():
        w.history(sid, name, cwd=f'{w.home}/work')
    w.start()
    for name in ids:
        w.open(name)
    w.key('M-h')
    until(lambda: w.panes()['view']['width'] == 150, 'the list is not hidden')
    order, at = list(ids.values()), 2
    for last in (False, True):
        want, before = {sid: '' for sid in order}, {sid: len(w.typed(sid)) for sid in order}
        for i in range(60):
            at = (at + 1) % 3
            w.key('M-Down', pause=0)
            w.key(letter := chr(ord('a') + i % 26), pause=0.06 + i % 30 * 0.007)
            want[order[at]] += letter
        got = lambda: {sid: w.typed(sid)[before[sid]:] for sid in order}
        try:
            return until(lambda: got() == want, lambda: f'{got()} instead of {want}', 30)
        except AssertionError:
            if last or any(len(got()[sid]) > len(want[sid]) for sid in order):  # something that went to another session
                raise


def test_new_while_a_session_appears(w):
    """Who asks for a new session, or searches, just before another one appears gets the focus, and not the other session."""
    real = shutil.which('tmux')
    stub(f'{w.home}/bin/tmux', f"""case "$*" in *'select-pane -Z -t'*) [ -e {w.home}/slow ] && {{ rm {w.home}/slow; touch {w.home}/now; sleep 1; }};; esac
exec {real} "$@\"""")
    w.history(A, '甲')
    w.start()
    for key, shown in (('M-n', '新建会话'), ('M-/', 'Tab 预览')):
        open(f'{w.home}/slow', 'w').close()
        w.key('n')
        w.type('~/work')
        w.wait('offered', w.left, '~/work')
        w.key('Enter')
        until(lambda: os.path.exists(f'{w.home}/now'), 'it does not start', 20)
        os.remove(f'{w.home}/now')
        w.key(key)
        w.wait('asked', w.left, shown)
        time.sleep(1.2)
        assert w.focus() == 'list', 'the focus is taken away'
        w.type('xyz')
        w.wait('typed', w.left, 'xyz')
        assert not [f for f in os.listdir(w.home) if f.startswith('typed-')], 'it went to the session'
        w.key('Escape')
        time.sleep(0.3)
        if w.focus() == 'view':
            w.key('M-l')


def test_coming_back(w):
    """The next window begins where the last one ended. Closing says that the sessions go on, and none opens inside another."""
    for i, (sid, name) in enumerate(((A, '甲'), (B, '乙'), (C, '丙'))):
        w.history(sid, name, age=100 * i)
    w.start()
    w.open('甲')
    w.open('乙')
    w.key('M-c')
    w.wait('shell', lambda: w.console() or '', r'\$')
    w.type(CAIO)
    w.key('Enter')
    w.wait('refused', lambda: w.console() or '', '已经是 caio 了')
    rows = w.panes()['console']['height']
    top = w.panes()['console']['top']
    for button, y, end in ((0, top, 'M'), (32, top - 2, 'M'), (32, top - 4, 'M'), (0, top - 4, 'm')):
        w.type(f'\x1b[<{button};100;{y}{end}')
    until(lambda: w.panes()['console']['height'] == rows + 4, w.panes)
    w.key('M-l', 'q')
    w.wait('farewell', lambda: '\n'.join(w.screen()), '2 个会话仍在后台运行')
    assert '[exited]' not in '\n'.join(w.screen())
    w.tmux('send-keys', '-t', '=t:', f'clear; {CAIO}', 'Enter')
    w.wait('list', w.left, '活跃')
    until(lambda: '乙' in w.selected(), w.selected)
    w.key('Enter', 'M-c')
    until(lambda: w.panes().get('console', {}).get('height') == rows + 4, w.panes)


def test_nothing_installed(w):
    """Without any of the CLIs the form says so."""
    w.settings(commands={'claude': 'no-such-claude', 'codex': 'no-such-codex', 'agy': 'no-such-agy'})
    w.start()
    w.key('n')
    w.wait('explanation', w.left, '没有安装 claude', 25)
    w.key('Enter')
    w.wait('reason', w.left, '这台机器上没有安装')
    w.key('Escape', 'Escape')
    # A click starts what the form shows, too.
    w.settings(commands={'claude': 'no-such-claude', 'codex': f'{w.home}/bin/claude', 'agy': 'no-such-agy'})
    w.key('q')
    w.wait('closed', lambda: '\n'.join(w.screen()), 'caio-ended')
    w.tmux('send-keys', '-t', '=t:', f'clear; {CAIO}', 'Enter')
    w.wait('list', w.left, 'n 新建')
    time.sleep(1.5)  # until it knows what is installed
    w.key('n')
    w.wait('form', w.left, 'codex')
    w.click_on('~/scratch')
    until(lambda: [s['cli'] for s in w.ls() if s.get('host')] == ['codex'], w.ls)


def test_option_key(w):
    """In a terminal that keeps the Option key for itself the list says so, until a shortcut arrives."""
    if sys.platform != 'darwin':
        return
    w.start(f'TERM_PROGRAM=vscode {CAIO}')
    w.wait('hint', w.left, 'Option')
    w.key('M-Down')  # arrows work without it
    time.sleep(0.5)
    assert 'Option' in w.left(), w.left()
    w.key('M-n', 'Escape')
    until(lambda: 'Option' not in w.left(), 'the hint stays')
    w.key('q')
    w.wait('closed', lambda: '\n'.join(w.screen()), 'caio-ended')
    w.tmux('send-keys', '-t', '=t:', f'clear; TERM_PROGRAM=vscode {CAIO}', 'Enter')
    w.wait('footer', w.left, 'n 新建')
    assert 'Option' not in w.left()


TALK = [{'type': 'assistant', 'message': {'role': 'assistant', 'content': [{'type': 'text', 'text': '## 原因\n\n因为**缓存**没有更新。'}, {'type': 'tool_use', 'name': 'Bash', 'input': {'command': 'make test'}}]}},
        {'type': 'user', 'message': {'role': 'user', 'content': '那就清掉它'}},
        {'type': 'assistant', 'message': {'role': 'assistant', 'content': [{'type': 'text', 'text': '已经清掉了 \x1b[31m红色\x1b[0m。'}]}}]


def test_preview(w):
    """Space shows what was said without starting anything, follows the selection, and gives the place back."""
    w.history(A, '开着的')
    w.history(B, '为什么慢', age=7000, extra=TALK)
    w.history(C, '很长的', age=8000, extra=[{'type': 'user', 'message': {'role': 'user', 'content': f'第 {i} 句'}} for i in range(130)])
    w.start()
    w.open('开着的')
    w.key('Down')
    until(lambda: '为什么慢' in w.selected(), w.selected)
    w.key('Space')
    w.wait('preview', w.right, r'(?s)为什么慢.*原因.*因为缓存没有更新.*1 步 +Bash make test.*▌ 那就清掉它.*已经清掉了 红色')
    assert len([s for s in w.ls() if s.get('host')]) == 1 and w.focus() == 'list'
    w.key('Down')
    w.wait('the next one', w.right, '第 129 句')
    assert '第 0 句' not in w.right()
    for _ in range(3):
        w.type('\x1b[<64;80;10M')
    until(lambda: '第 129 句' not in w.right(), 'the wheel does not scroll')
    w.click(80, 10)
    w.key('Home')
    w.wait('all of it is read', w.right, '第 0 句')
    w.key('Escape')
    w.wait('the session again', w.right, 'stand-in aaaaaaaa')
    assert w.focus() == 'list'
    # From the search, at the place that was found.
    w.key('/')
    w.type('第 3 句')
    w.wait('found in the messages', w.left, '对话内容中提到')
    w.key('Tab')
    w.wait('the place', w.right, r'第 3 句')
    w.key('M-l', 'Enter')
    w.wait('it goes on', w.right, 'stand-in cccccccc')
    until(lambda: w.focus() == 'view', w.focus)
    assert '第 3 句' not in w.left(), 'the search is not over'
    kept = lambda: [f for f in os.listdir(f'{w.home}/.local/state/caio') if 'preview' in f]
    assert not kept(), 'the text stays on the disk'
    # A conversation that cannot be read leaves everything as it is.
    w.key('M-l', 'Home')
    until(lambda: w.selected(), 'nothing is selected')
    w.open('开着的')
    os.chmod(glob.glob(f'{w.home}/.claude/projects/*/{B}.jsonl')[0], 0)
    w.key('/')
    w.type('为什么慢')
    w.key('Tab')
    time.sleep(1)
    w.key('Escape', 'Escape')
    w.wait('the session is still there', w.right, 'stand-in aaaaaaaa')
    os.chmod(glob.glob(f'{w.home}/.claude/projects/*/{B}.jsonl')[0], 0o600)
    # The terminal is closed while the text is shown.
    w.open('开着的')
    w.key('/')
    w.type('为什么慢')
    w.key('Tab')
    w.wait('preview', w.right, '因为缓存没有更新')
    assert kept()
    w.tmux('kill-server')
    until(lambda: not kept(), kept)
