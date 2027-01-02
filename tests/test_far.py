"""A machine behind ssh, and what happens when the connection breaks."""

import os
import re
import shutil
import signal
import subprocess
import time

from world import A, B, C, CAIO, stub, until


def test_far_console(w):
    """For a session on another machine the shell runs there."""
    w.history(A, '远处的', far=True)
    w.history(B, '近处的', cwd=f'{w.home}/work')
    w.start()
    w.wait('connected', w.left, '远处的')
    w.open('近处的')
    w.open('远处的')
    w.key('M-l', 'M-c')
    w.wait('it opens', w.status, '终端.*far:~/work')
    until(lambda: (w.console() or '').strip(), 'it is empty')
    w.type('echo $PWD > here')
    w.key('Enter')
    until(lambda: os.path.exists(f'{w.far}/work/here'), 'the command was not run')
    assert open(f'{w.far}/work/here').read().strip().endswith('/far/work')
    w.key('M-e')
    w.wait('it cannot be opened here', w.left, '在另一台机器上')
    assert not os.path.exists(f'{w.home}/open-calls')
    w.key('Escape')
    until(lambda: not w.console(), 'the key does not hide it')
    w.key('M-c')
    until(lambda: (w.console() or '').strip() and w.focus() == 'console', 'it does not come back')
    w.type('clear; echo far-$((1))')
    w.key('Enter')
    until(lambda: 'far-1' in w.console(), w.console)
    w.key('M-Down')
    w.wait('the one on this machine', w.status, '近处的')
    until(lambda: not w.console(), 'it stays below a session on another machine')
    w.key('M-Down')
    until(lambda: 'far-1' in (w.console() or '') and w.focus() == 'view', lambda: (w.panes(), w.console()))
    w.key('M-c')
    until(lambda: w.focus() == 'console', 'the key does not lead to it')
    time.sleep(2.2)
    w.cut_connection()
    until(lambda: not w.console(), 'it stays without a connection')
    w.wait('it says so', w.left, '终端的连接断开了')


def far_session(w, sid, text):
    w.history(sid, text, far=True)


def test_far_connection_drops_while_typing(w):
    """The rest of a sentence does not become commands, and the session comes back without taking anything else over."""
    w.history(B, '本机会话')
    far_session(w, A, '远程会话')
    w.start()
    w.wait('connected', w.left, '远程会话')
    w.key('/')
    w.type('远程')
    w.key('Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa', 20)
    time.sleep(1.5)
    w.type('please ')
    until(lambda: w.typed(A, far=True) == 'please ', w.typed(A, far=True))
    open(f'{w.home}/offline', 'w').close()
    w.cut_connection()
    time.sleep(0.6)
    w.type('just fix the bug in the next box')
    w.wait('explanation', w.right, '连接已断开', 10)
    assert not [s for s in w.ls() if s.get('host')], 'a session was opened by the text'
    assert len([s for s in w.ls(far=True)]) == 1, 'a session was forked by the text'
    w.key('C-\\')
    os.remove(f'{w.home}/offline')
    w.wait('it comes back', w.right, 'stand-in aaaaaaaa', 20)
    w.key('j', 'j')
    time.sleep(0.5)
    assert w.typed(A, far=True) == 'please ', 'keys for the list went to the CLI: ' + w.typed(A, far=True)


def test_far_what_ssh_leaves_behind(w):
    """What ssh has started to get to the machine can outlive it with its output still open. The break is noticed all the same."""
    far_session(w, A, '远程会话')
    w.in_ssh('case "$*" in *" agent"*) sleep 40 </dev/null >/dev/null & esac\n')
    w.start()
    w.wait('connected', w.left, '远程会话')
    tries = lambda: len(open(f'{w.home}/ssh-pids').read().split())
    time.sleep(1)
    before = tries()
    w.cut_connection()
    until(lambda: tries() > before, 'it does not connect again', 12)


def test_far_machine_stalls(w):
    """A machine that does not answer holds nothing up here."""
    w.history(B, '本机甲')
    w.history(C, '本机乙')
    far_session(w, A, '远程会话')
    w.start()
    w.wait('connected', w.left, '远程会话')
    for name in ('本机甲', '本机乙', '远程会话'):
        w.open(name)
    w.caio('new', 'claude', f'{w.far}/work', far=True)
    w.wait('second far session', w.left, '新会话')
    agents = w.agents()
    for pid in agents:
        os.kill(pid, signal.SIGSTOP)
    try:
        for name, sid in (('新会话', None), ('本机甲', B), ('本机乙', C), ('远程会话', None)):
            w.key('M-Down')
            until(lambda: name in w.status(), f'the shortcut does not reach {name}', 3)
            if sid:
                w.wait('the right side follows', w.right, 'stand-in ' + sid[:8], 3)
    finally:
        for pid in agents:
            os.kill(pid, signal.SIGCONT)


def test_far_greeting_and_cut_upload(w):
    """A greeting in the start-up files does no harm, and a program that was cut off during the upload is replaced."""
    w.caio('machine', 'rm', 'far')
    w.in_ssh('echo "Welcome to the lab"; printf "\\033[6 q"; ')
    r = w.caio('machine', 'add', 'far')
    assert r.returncode == 0, r.stderr
    real = os.path.realpath(f'{w.far}/.cache/caio/bin/caio')
    os.truncate(real, 1000)
    w.caio('machine', 'rm', 'far')
    r = w.caio('machine', 'add', 'far')
    assert r.returncode == 0 and os.path.getsize(real) == os.path.getsize(CAIO), r.stderr
    far_session(w, A, '远程会话')
    w.start()
    w.wait('the list arrives', w.left, '远程会话')


def test_far_attach_fails(w):
    """The reason stays on screen, and it is not tried again and again."""
    far_session(w, A, '远程会话')
    w.in_ssh(f'echo x >> {w.home}/calls; case "$*" in *" -t "*) sleep 3.2; echo "missing or unsuitable terminal" >&2; exit 1;; esac\n', 'while :;')
    w.start()
    w.wait('connected', w.left, '远程会话')
    w.key('Home', 'Enter')
    w.wait('reason', w.right, 'unsuitable terminal', 20)
    w.wait('message', w.left, '无法显示这个会话', 10)
    n = len(open(f'{w.home}/calls').read())
    time.sleep(5)
    assert len(open(f'{w.home}/calls').read()) == n and 'unsuitable terminal' in w.right()


def test_far_handover_and_lost_connection(w):
    """The request arrives although the connection dropped while the new CLI was still asking something."""
    far_session(w, A, '原来的要求')
    open(f'{w.far}/work/.trust', 'w').close()
    w.start()
    w.wait('connected', w.left, '原来的要求')
    w.key('Home', 't', '1')
    w.wait('trust question', w.right, 'Do you trust', 20)
    time.sleep(1)
    w.cut_connection()
    time.sleep(1)
    w.wait('it comes back', w.right, 'Do you trust', 20)
    time.sleep(1.5)
    w.key('Enter')
    w.wait('request in the prompt box', w.right, '接手其中的任务')


def test_far_shortcut_past_an_unreachable_machine(w):
    """The shortcut does not get stuck on a session that cannot be shown, and nothing there seems to be working."""
    w.history(B, '本机甲')
    far_session(w, A, '远程壹')
    w.start()
    w.wait('connected', w.left, '远程壹')
    w.open('远程壹')
    w.tell(A, 'busy', far=True)
    w.wait('working', w.left, '1 工作中')
    w.open('本机甲')
    open(f'{w.home}/offline', 'w').close()
    w.cut_connection()
    w.wait('offline', w.left, '未连接')
    assert '工作中' not in w.left(), w.left()
    seen = []
    for _ in range(4):
        w.key('M-Up', pause=1)
        seen.append('本机甲' in w.status())
    assert seen.count(True) == 2, seen


def test_far_session_lost_during_an_outage(w):
    """The promise that a session comes back is withdrawn when it did not survive."""
    far_session(w, A, '远程会话')
    w.start()
    w.wait('connected', w.left, '远程会话')
    w.open('远程会话')
    open(f'{w.home}/offline', 'w').close()
    w.cut_connection()
    w.wait('explanation', w.right, '连接已断开', 10)
    subprocess.run(['tmux', '-L', 'r', 'kill-server'], env={**w.env, 'TMUX_TMPDIR': f'{w.far}/tmux'}, capture_output=True)
    os.remove(f'{w.home}/offline')
    w.wait('explanation', w.right, '会话已结束', 25)


def test_far_late_answer(w):
    """An answer that comes late does not change what a newer terminal shows."""
    w.history(B, '本机甲')
    far_session(w, A, '远程壹')
    far_session(w, C, '远程贰')
    w.start()
    w.wait('connected', w.left, '远程贰')
    for name in ('远程壹', '远程贰', '本机甲', '远程壹'):
        w.open(name)
    agents = w.agents()
    for pid in agents:
        os.kill(pid, signal.SIGSTOP)
    w.key('M-Down', 'M-Down', 'M-Down', pause=0.4)
    time.sleep(1.5)
    for pid in agents:
        os.kill(pid, signal.SIGCONT)
    time.sleep(2.5)
    sid = {'远程壹': A, '远程贰': C, '本机甲': B}[re.search('远程.|本机甲', w.status()).group()]
    assert f'stand-in {sid[:8]}' in w.right(), w.status()


def test_far_full_disk(w):
    """A failed upload leaves nothing behind and says why."""
    w.caio('machine', 'rm', 'far')
    stub(f'{w.home}/bin/cat', 'head -c 5000; echo "cat: stdout: No space left on device" >&2; exit 1')
    r = w.caio('machine', 'add', 'far')
    assert r.returncode and 'No space left' in r.stderr, r
    assert os.listdir(f'{w.far}/.cache/caio/bin') == []


def test_far_old_tmux(w):
    """A tmux of the system that is too old does not hide a newer one of the user."""
    w.caio('machine', 'rm', 'far')
    os.makedirs(f'{w.far}/.local/bin')
    os.symlink(shutil.which('tmux'), f'{w.far}/.local/bin/tmux')
    stub(f'{w.home}/old/tmux', 'echo "tmux 3.2a"')
    w.in_ssh(f'export PATH={w.home}/old:$PATH; ')
    r = w.caio('machine', 'add', 'far')
    assert r.returncode == 0, r.stderr
    os.remove(f'{w.far}/.local/bin/tmux')
    w.caio('machine', 'rm', 'far')
    if not os.path.exists('/opt/homebrew/bin/tmux') and not os.path.exists('/usr/local/bin/tmux'):
        assert 'tmux 3.3' in w.caio('machine', 'add', 'far').stderr


def test_far_preview(w):
    """A conversation on another machine can be looked at, too."""
    far_session(w, A, '远处说的')
    w.start()
    w.wait('listed', w.left, '远处说的')
    w.key('Home', 'Space')
    w.wait('preview', w.right, r'▌ 远处说的')
    assert not [s for s in w.ls(far=True) if s.get('host')]


def test_far_late_preview(w):
    """What was said arrives late, when the user has gone on to something else. That stays where it is."""
    w.history(A, '这里的')
    w.history(B, '远处的', far=True, age=7000)
    w.start()
    w.wait('list', w.left, '远处的')
    w.open('这里的')
    w.key('/')
    w.type('远处的')
    w.wait('found', w.left, '远处的 +1')
    agents = w.agents()
    try:
        for pid in agents:
            os.kill(pid, signal.SIGSTOP)
        w.key('Tab')
        time.sleep(0.5)
        w.key('Escape', 'Escape', 'M-l')
        until(lambda: w.focus() == 'view', w.focus)
        w.type('先')
    finally:
        for pid in agents:
            os.kill(pid, signal.SIGCONT)
    time.sleep(1.5)
    w.type('后')
    until(lambda: w.typed(A) == '先后', lambda: repr(w.typed(A)))
    assert 'stand-in aaaaaaaa' in w.right(), w.right()


def test_far_first_hit(w):
    """The newest hit is selected, whichever machine answers first."""
    w.history('1' * 8 + '-0000-4000-8000-000000000000', '那边的', far=True, age=900, extra=[{'type': 'user', 'message': {'content': '用 PyTorch 训练'}}])
    w.history('2' * 8 + '-0000-4000-8000-000000000000', '这边的', age=100, extra=[{'type': 'user', 'message': {'content': '用 PyTorch 训练'}}])
    for i in range(300):  # which takes this computer a little longer
        w.history(f'{i:08d}-0000-4000-8000-00000000000a', f'别的 {i}', age=5000 + i)
    w.start()
    w.wait('the other machine', w.left, '@far')
    for query in ('pytorch', '训练', 'PyTorch 训练'):
        w.key('/')
        w.type(query)
        w.wait('a hit', w.left, '[这那]边的')
        began = time.time()
        w.wait('both hits', w.left, '(?s)这边的.*那边的')
        if time.time() - began < 0.25:  # later somebody can have seen it, so it stays; a slow computer can need that long
            time.sleep(0.4)
            assert '这边的' in w.selected(), f'{w.selected()!r} is selected'
        w.key('Escape')
