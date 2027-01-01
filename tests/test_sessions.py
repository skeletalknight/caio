"""Starting, ending and following sessions. Most of these once went to the wrong session or lost something."""

import json
import os
import re
import shutil
import subprocess
import time

from world import A, B, C, CAIO, NAMED, Terminal, rows, stub, until


def test_script_below_a_session(w):
    """A "claude -p" that the agent starts does not take over the row of its session."""
    w.history(A, '主会话')
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    w.tell(A, 'wait', 'script 6')
    until(lambda: len(os.listdir(f'{w.home}/.claude/sessions')) == 2, 'the script did not start')
    time.sleep(1.5)
    rows = w.ls()
    assert [(s['id'], s['state'], bool(s.get('host'))) for s in rows] == [(A, 'waiting', True)], rows
    assert '主会话' in w.left() and '在其他终端' not in w.left()


def test_script_resumes_a_known_conversation(w):
    """A conversation that a script has open is not opened a second time."""
    w.history(A, '被脚本占用')
    p = subprocess.Popen([f'{w.home}/bin/claude', '-p', '--resume', A, '20'], env=w.env, cwd=f'{w.home}/work', stdout=subprocess.DEVNULL)
    try:
        until(lambda: any(s.get('elsewhere') for s in w.ls()), 'it is not shown as running')
        w.start()
        w.key('Home', 'Enter')
        w.wait('refusal', w.left, '另一个终端里运行')
        assert not [s for s in w.ls() if s.get('host')]
    finally:
        p.kill()


def test_selection_follows_the_opened_session(w):
    """After opening a session from the history, x is about that session and asks first."""
    w.history(A, '第一个', age=100)
    w.history(B, '第二个', age=200)
    w.history(C, '第三个', age=300)
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    w.wait('list', w.left, '活跃')
    w.key('C-\\')
    w.key('End')
    until(lambda: '第三个' in w.selected(), 'End does not select the last row')
    w.key('Enter')
    w.wait('open', w.right, 'stand-in cccccccc')
    time.sleep(1.5)
    w.key('C-\\')
    until(lambda: '第三个' in w.selected(), f'{w.selected()!r} is selected')
    w.key('x')
    w.wait('question', w.left, 'y 确定')
    w.key('n')
    time.sleep(0.3)
    assert len([s for s in w.ls() if s.get('host')]) == 2
    w.key('x', 'y')
    until(lambda: [s['id'] for s in w.ls() if s.get('host')] == [A], 'the wrong session was closed')


def test_typing_while_a_session_starts(w):
    """What is typed into the search field stays there when a slow session is ready."""
    w.history(A, '慢慢启动')
    w.start()
    lock = w.hold()
    w.key('Home', 'Enter', '/')
    w.type('dep')
    lock.close()
    w.wait('it is shown beside', w.right, 'stand-in aaaaaaaa')
    w.type('loy')
    w.wait('search field', w.left, r'/ deploy')
    time.sleep(0.5)
    assert w.typed(A) == '', w.typed(A)


def test_name_before_the_first_message(w):
    """A name given to an empty session stays when Claude Code makes up a title."""
    open(f'{w.home}/work/.slow', 'w').close()
    w.start()
    w.caio('new', 'claude', f'{w.home}/work')
    w.wait('new session', w.left, '新会话')
    assert not w.ls()[0].get('id'), 'it is not starting any more'
    w.key('Home', 'r')
    w.type('1231-我的主题')
    w.key('Enter')
    w.wait('rename', w.left, '1231-我的主题')
    until(lambda: w.ls()[0].get('id'), 'it has no id')
    w.tell(w.ls()[0]['id'], 'say 你好，请帮我看一下', 'title 自动生成的标题')
    time.sleep(6.5)  # the history is read again every 5 s
    assert '1231-我的主题' in w.left() and '自动生成' not in w.left(), w.left()


def test_typing_after_scrolling_back(w):
    """Keys reach the CLI although the user has scrolled back."""
    w.history(A, '滚动')
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    w.tell(A, 'print line')
    w.wait('output', w.right, 'line 199')
    for _ in range(4):
        w.type('\x1b[<64;80;10M')
    w.wait('scrolled back', w.right, 'line 150')
    assert 'line 199' not in w.right()
    w.type('\x1b[<65;80;10M')  # further scrolling and a click are not keys
    w.type('\x1b[<0;80;10M\x1b[<0;80;10m')
    assert 'line 199' not in w.right(), 'a click ended scrolling'
    w.type('\x1b[O\x1b[I')  # neither is the change to another window and back, nor a look at the list
    w.key('C-\\', 'C-\\')
    time.sleep(0.5)
    assert 'line 199' not in w.right(), 'a change of the focus ended scrolling'
    w.type('你好 abc')
    w.wait('back at the end', w.right, '你好 abc')
    w.key('Enter')
    until(lambda: w.typed(A) == '你好 abc\r', repr(w.typed(A)))
    for _ in range(4):
        w.type('\x1b[<64;80;10M')
    time.sleep(0.3)
    w.type('\x1b[O')
    time.sleep(0.5)
    w.type('\x1b[Iinserted')  # by a tool that returns the focus and types at once
    until(lambda: w.typed(A).endswith('inserted'), repr(w.typed(A)))


def test_suspending(w):
    """Ctrl+Z does not end the session. The CLI would suspend itself, and no shell is there to continue it."""
    w.history(A, '不能挂起')
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    w.type('before ')
    w.key('C-z')
    w.type('after')
    until(lambda: w.typed(A).endswith('after'), repr(w.typed(A)))
    assert re.fullmatch('before (\x1f|\x1b\\[95;5u)after', w.typed(A)), repr(w.typed(A))  # Ctrl+_ undoes typing
    w.tell(A, 'print line')
    w.wait('output', w.right, 'line 199')
    for _ in range(4):
        w.type('\x1b[<64;80;10M')
    w.wait('scrolled back', w.right, 'line 150')
    w.key('C-z')
    w.wait('back at the end', w.right, 'line 199')
    time.sleep(0.5)
    assert '\x1a' not in w.typed(A) and w.ls()[0]['state'] != 'exited', w.ls()
    # A session that an older version has started gets this with the next window.
    keys = lambda: w.tmux('list-keys', '-T', 'root', sock='r')
    w.tmux('unbind', '-n', 'C-z', sock='r')
    assert 'C-z' not in keys()
    w.tmux('new-session', '-d', '-s', 't2', '-x', '150', '-y', '42', f'unset TMUX; {CAIO}')
    until(lambda: 'C-z' in keys(), 'the running session keeps the old settings')


def test_closing_the_last_session(w):
    """No error and no "interrupted" session remain after the only session was closed."""
    w.history(A, '唯一的会话')
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    time.sleep(1.2)
    w.key('C-\\', 'x', 'y')
    w.wait('closed', w.right, '会话已结束')
    until(lambda: not re.search('list-panes|已关闭', w.left()), w.left())
    w.wait('help line', w.left, 'n 新建')
    w.tmux('kill-server', sock='r')
    time.sleep(1.5)
    assert '中断' not in w.left(), w.left()


def test_new_after_a_crash(w):
    """Starting a session right after a crash does not erase the list of interrupted ones."""
    w.history(A, '中断的会话')
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    time.sleep(1.2)
    w.tmux('kill-server', sock='r-ui')
    w.tmux('kill-server', sock='r')
    w.caio('new', 'claude', f'{w.home}/work')
    assert [s['id'] for s in w.ls() if s.get('lost')] == [A], w.ls()


def test_reopening_after_a_crash(w):
    """R brings back every session that was open when the tmux server died."""
    w.history(A, '第一个')
    w.history(B, '第二个', age=7200)
    w.start()
    for name in ('第一个', '第二个'):
        w.key('/')
        w.type(name)
        w.key('Enter')
        until(lambda: name in w.status(), f'{name} was not opened')
        time.sleep(1.3)
        w.key('C-\\')
    w.tmux('kill-server', sock='r')
    w.wait('list of interrupted sessions', w.left, '上次中断')
    time.sleep(0.5)
    w.key('R')
    w.wait('reopened', w.left, '已恢复 2 个会话')
    until(lambda: sorted(s['id'] for s in w.ls() if s.get('host')) == [A, B] and '上次中断' not in w.left(), 'not all of them are back')


def test_failing_cli(w):
    """The message of a CLI that fails at once can be read, and Enter in the list starts it again."""
    os.makedirs(f'{w.home}/bad')
    open(f'{w.home}/bad/.fail', 'w').close()
    w.history(A, '启动失败', cwd=f'{w.home}/bad')
    w.start()
    w.key('Home', 'Enter')
    w.wait('message', w.right, 'the stand-in fails here')
    w.wait('marker', w.left, 'x 启动失败')
    w.key('C-\\')
    os.remove(f'{w.home}/bad/.fail')
    w.key('Enter')
    w.wait('started again', w.right, 'stand-in aaaaaaaa')


def slow_tmux(w, command, before=':', after=':'):
    """Makes one command of tmux slow, as on a busy computer."""
    stub(f'{w.home}/bin/tmux', f"""case "$*" in *"{command}"*) {before}; out=$({shutil.which("tmux")} "$@"); s=$?; {after}; printf '%s\\n' "$out"; exit $s;; esac
exec {shutil.which("tmux")} "$@\"""")


def test_started_again_on_a_busy_computer(w):
    """That the old session has ended can be noticed after the new one is shown. It was then taken for the end of the new one."""
    os.makedirs(f'{w.home}/bad')
    open(f'{w.home}/bad/.fail', 'w').close()
    w.history(A, '启动失败', cwd=f'{w.home}/bad')
    w.start()
    w.key('Home', 'Enter')
    w.wait('message', w.right, 'the stand-in fails here')
    w.wait('marker', w.left, 'x 启动失败')
    w.key('C-\\')
    os.remove(f'{w.home}/bad/.fail')
    slow_tmux(w, ' list-panes -s ', after='sleep 0.7')
    w.key('Enter')
    w.wait('started again', w.right, 'stand-in aaaaaaaa')
    time.sleep(2)
    assert 'stand-in aaaaaaaa' in w.right(), 'the new session has been replaced'


def test_switching_as_a_session_ends(w):
    """A session that ends while another one is about to take its place does not keep that one away."""
    w.history(A, '要结束的')
    w.history(B, '要换到的', age=7200)
    w.start()
    w.open('要换到的')
    w.open('要结束的')
    until(lambda: len([s for s in w.ls() if s.get('host')]) == 2, 'not both are open')
    time.sleep(1.5)
    ending = next(s['host'] for s in w.ls() if s['id'] == A)
    slow_tmux(w, ' list-clients -F ', before='sleep 0.7')
    w.key('M-Down')
    w.tmux('kill-session', '-t', f'={ending}', sock='r')
    w.wait('the other one', w.right, 'stand-in bbbbbbbb')
    time.sleep(2)
    assert 'stand-in bbbbbbbb' in w.right(), 'it has been replaced'


def test_ended_at_once(w):
    """A CLI that ends before it has ever been in the list can be started again right away."""
    w.history(A, '开不起来')
    w.start()
    real = open(f'{w.home}/bin/claude').read()
    for _ in range(4):  # the list looks once a second, so this does not always happen in between
        stub(f'{w.home}/bin/claude', 'sleep 0.1')
        w.key('Home', 'Enter')
        w.wait('closed', w.right, '会话已结束')
        with open(f'{w.home}/bin/claude', 'w') as f:
            f.write(real)
        w.key('M-l', 'Enter', pause=0.05)
        w.wait('started again', w.right, 'stand-in aaaaaaaa')
        w.tmux('kill-session', '-t', f'={next(s["host"] for s in w.ls() if s.get("host"))}', sock='r')
        w.wait('closed again', w.right, '会话已结束')
        w.key('M-l')
        w.wait('in the history', w.left, '▾ work')


def test_no_terminal_for_a_moment(w):
    """macOS now and then refuses to start a program in a terminal, which is no reason to bother the user."""
    w.history(A, '要打开的')
    w.start()
    stub(f'{w.home}/bin/tmux', f"""for v in new-session attach-session; do case "$*" in *"$v"*) [ -e {w.home}/refused-$v ] || {{ touch {w.home}/refused-$v; echo "respawn pane failed: fork failed: Device not configured" >&2; exit 1; }};; esac; done
exec {shutil.which("tmux")} "$@\"""")
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    assert all(os.path.exists(f'{w.home}/refused-{v}') for v in ('new-session', 'attach-session'))


def test_missing_directory(w):
    """A conversation whose directory is gone opens in the nearest one that exists, and the user is told."""
    w.history(A, '目录没了', cwd=f'{w.home}/work/gone/deeper')
    w.start()
    w.key('Home', 'Enter')
    w.wait('notice', w.left, '没有找到原来的目录')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    until(lambda: w.ls()[0]['dir'] == f'{w.home}/work', 'the list names another directory than the one it runs in')
    assert w.tmux('list-panes', '-a', '-F', '#{pane_current_path}', sock='r') == f'{w.home}/work'


def test_moved_to_the_background(w):
    """Of a conversation that went on in the background only the newer half is listed."""
    w.history(B, '搬到后台', age=50)
    w.history(A, '搬到后台', age=100, extra=[{'type': 'continued-in', 'sessionId': A, 'continuedInSessionId': B}])
    w.history(C, '又回来了', age=100, extra=[{'type': 'continued-in', 'sessionId': C, 'continuedInSessionId': B}, {'type': 'user', 'message': {'content': '接着说'}}])
    assert sorted(s['id'] for s in w.ls()) == [B, C], w.ls()


def test_background_before_the_next_message(w):
    """The left arrow moves a conversation to the background, where it has another id but no transcript before the next message.
    All the time it is one row with its name in its place, and what Claude Code keeps in reserve is none."""
    w.history(A, '原来的提问', extra=NAMED)
    w.history(C, '后开的会话', age=100)
    w.start()
    w.open('1231-我的主题')
    w.open('后开的会话')
    w.tell(A, f'background {B} 后台的名字')

    def in_place(sid):
        until(lambda: any(s.get('job') for s in w.ls()), 'the background session is not found')
        for _ in range(25):  # caio reads the history every few seconds
            named = [line.split()[1] for line in w.left().split('\n') if re.match(r'[▌ ]*\S (1231-|后开|后台|新会话|自动|接着)', line)]
            assert named == ['1231-我的主题', '后开的会话'], w.left()
            time.sleep(0.2)
        assert sorted(rows(w)) == sorted([(sid, '1231-我的主题', True, B[:8]), (C, '后开的会话', True, None)]), rows(w)
    in_place(A)
    w.tell(B, 'title 自动标题')  # this alone makes a transcript, but not one that can be opened
    in_place(A)
    assert not any(s.get('unseen') for s in w.ls()), 'the move counts as news'
    w.tell(B, 'say 接着说')
    until(lambda: any(s['id'] == B for s in w.ls()), rows(w))
    in_place(B)
    w.tell(B, 'exit')
    until(lambda: sorted(rows(w)) == [(B, '1231-我的主题', True, None), (C, '后开的会话', True, None)], rows(w))


def test_background_ends_without_a_message(w):
    """Then the conversation is where it was, and can be opened."""
    w.history(A, '原来的提问', extra=NAMED)
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    w.tell(A, f'background {B} 后台的名字')
    until(lambda: rows(w) == [(A, '1231-我的主题', True, B[:8])], rows(w))
    w.tell(B, 'title 自动标题', 'exit')
    until(lambda: rows(w) == [(A, '1231-我的主题', True, None)], rows(w))
    w.tmux('kill-session', '-t', w.ls()[0]['host'], sock='r')
    until(lambda: rows(w) == [(A, '1231-我的主题', False, None)], rows(w))
    w.wait('closed', w.right, '会话已结束')
    w.wait('in the history', w.left, '▾ work')
    w.key('M-l', 'Home', 'Enter')
    w.wait('open again', w.right, 'stand-in aaaaaaaa')
    w.tell(A, 'say 回来了')  # which leaves nothing of the move
    until(lambda: rows(w) == [(A, '1231-我的主题', True, None)], rows(w))


def test_background_session_without_a_terminal(w):
    """What was moved to the background in another terminal opens there and not from its old transcript, also if the list did not
    know of it yet."""
    w.history(A, '原来的提问', extra=NAMED)
    w.start()
    opening = w.hold()
    w.key('Home', 'Enter')
    w.tmux('new-session', '-d', '-s', 'other', '-c', f'{w.home}/work', f'{w.home}/bin/claude --resume {A}', sock='r-other')
    try:
        until(lambda: any(s.get('elsewhere') for s in w.ls()), 'it is not shown')
        w.tell(A, f'background {B} 后台的名字')
        until(lambda: rows(w) == [(A, '1231-我的主题', False, B[:8])], rows(w))
    finally:
        w.tmux('kill-server', sock='r-other', check=False)
    time.sleep(0.5)
    assert rows(w) == [(A, '1231-我的主题', False, B[:8])], rows(w)
    opening.close()
    w.wait('open', w.right, 'attached bbbbbbbb')
    assert rows(w) == [(A, '1231-我的主题', True, B[:8])], rows(w)
    w.tell(B, 'say 接着说')
    until(lambda: rows(w) == [(B, '1231-我的主题', True, B[:8])], rows(w))


def test_background_session_in_own_tmux(w):
    """It can still be shown there. Without the old transcript it has the name that Claude Code gives it."""
    w.history(A, '原来的提问', extra=NAMED)
    w.tmux('-f', '/dev/null', 'new-session', '-d', '-s', 'mine', '-c', f'{w.home}/work', f'{w.home}/bin/claude --resume {A}', sock='default')
    try:
        until(lambda: any(s.get('pane') for s in w.ls()), 'it is not found')
        w.tell(A, f'background {B} 后台的名字')
        found = lambda: [(s['id'], s['title'], s.get('job'), bool(s.get('pane'))) for s in w.ls()]
        until(lambda: found() == [(A, '1231-我的主题', B[:8], True)], found())
        w.tell(B, 'say 接着说')
        until(lambda: found() == [(B, '1231-我的主题', B[:8], True)], found())
    finally:
        w.tmux('kill-server', sock='default', check=False)
    shutil.rmtree(f'{w.home}/.claude/projects')
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'attached bbbbbbbb')
    assert rows(w) == [(B, '后台的名字', True, B[:8])], rows(w)


def test_opening_what_has_just_moved(w):
    """A client that does not know of the move yet gets the conversation that goes on."""
    w.history(A, '原来的提问')
    w.start()
    with w.hold():
        w.key('Home', 'Enter')
        w.history(B, '原来的提问')
        w.history(A, '原来的提问', extra=[{'type': 'continued-in', 'sessionId': A, 'continuedInSessionId': B}])
    w.wait('open', w.right, 'stand-in bbbbbbbb')


def test_handover_text(w):
    """A handover contains what was typed while Claude worked, and not the summaries it wrote for itself."""
    queued = {'type': 'attachment', 'attachment': {'type': 'queued_command', 'commandMode': 'prompt', 'origin': {'kind': 'human'}, 'prompt': '停，不要动 X'}}
    summary = {'type': 'user', 'isCompactSummary': True, 'message': {'content': 'This session is being continued from a previous conversation'}}
    w.history(A, '原来的要求', extra=[queued, summary])
    open(f'{w.home}/work/.trust', 'w').close()
    open(f'{w.home}/work/.menu', 'w').close()
    w.start()
    w.key('Home', 't', '1')
    w.wait('trust question', w.right, 'Do you trust')
    time.sleep(1.5)
    w.key('Enter')
    w.wait('menu', w.right, 'Update available')
    time.sleep(1.5)
    w.key('Enter')
    w.wait('request in the prompt box', w.right, '接手其中的任务')
    doc = open(re.search(r'\S+/handover/\S+\.md', w.typed(next(s['id'] for s in w.ls() if s.get('host')))).group()).read()
    assert '原来的要求' in doc and '停，不要动 X' in doc and 'being continued' not in doc, doc


def test_waiting_elsewhere(w):
    """The shortcut names a session that waits in another terminal instead of denying that there is one."""
    w.history(A, '别处等待')
    w.tmux('new-session', '-d', '-s', 'other', '-c', f'{w.home}/work', f'{w.home}/bin/claude --resume {A}', sock='r-other')
    try:
        until(lambda: any(s.get('elsewhere') for s in w.ls()), 'it is not shown')
        w.tell(A, 'wait')
        w.start()
        w.wait('count', w.left, '1 等你')
        w.key('M-w')
        w.wait('answer', w.left, '在另一个终端里等你')
    finally:
        w.tmux('kill-server', sock='r-other', check=False)


def test_own_tmux(w):
    """Showing a session from the user's own tmux leaves the active pane there alone, and detaching is not its end."""
    w.history(A, '自己的窗格')
    w.tmux('-f', '/dev/null', 'new-session', '-d', '-s', 'mine', '-c', f'{w.home}/work', '-x', '100', '-y', '30', 'cat', sock='default')
    w.tmux('split-window', '-d', '-t', 'mine', '-c', f'{w.home}/work', f'{w.home}/bin/claude --resume {A}', sock='default')
    try:
        until(lambda: any(s.get('pane') for s in w.ls()), 'it is not found')
        w.start()
        w.key('Home', 'Enter')
        w.wait('shown', w.right, 'stand-in aaaaaaaa')
        w.type('to claude')
        until(lambda: w.typed(A) == 'to claude', repr(w.typed(A)))
        old = re.search(r'3\.[3-7]', subprocess.run(['tmux', '-V'], capture_output=True, text=True).stdout)
        assert not old or w.tmux('display', '-p', '-t', 'mine:', '#{pane_index}', sock='default') == '0', 'the active pane has changed'
        w.tmux('rename-session', '-t', 'mine', 'renamed', sock='default')
        w.tell(A, 'clear ' + B)  # what is on screen now has another id
        until(lambda: any(s['id'] == B and s.get('pane') for s in w.ls()), 'the new conversation is not found', 10)
        time.sleep(2)
        w.key('C-b', 'd')
        w.wait('detached', w.right, '已从你的 tmux 会话脱离', 5)
    finally:
        w.tmux('kill-server', sock='default', check=False)


def test_custom_status_line_of_agy(w):
    """The user's own status line command still runs, with the same input."""
    os.makedirs(f'{w.home}/.gemini/antigravity-cli')
    with open(f'{w.home}/.gemini/antigravity-cli/settings.json', 'w') as f:
        json.dump({'statusLine': {'type': 'command', 'command': "sed 's/.*id\":\"\\([^\"]*\\).*/mine \\1/'"}}, f)
    r = subprocess.run([CAIO, 'report', 'agy-x'], input='{"conversation_id":"42","agent_state":"idle"}', capture_output=True, text=True, env=w.env)
    assert r.stdout.strip() == 'mine 42', r
    assert json.load(open(f'{w.home}/.local/state/caio/agy/agy-x.json'))['conversation_id'] == '42'
    # Switched off it must not switch off the reports.
    with open(f'{w.home}/.gemini/antigravity-cli/settings.json', 'w') as f:
        json.dump({'statusLine': {'type': 'command', 'command': 'echo mine', 'enabled': False}}, f)
    stub(f'{w.home}/bin/agy', f'for a in "$@"; do last=$a; done; echo "$last" > {w.home}/agy-settings; sleep 5')
    w.caio('new', 'agy', f'{w.home}/work')
    until(lambda: os.path.exists(f'{w.home}/agy-settings') and os.path.getsize(f'{w.home}/agy-settings'), 'agy was not started')
    line = json.load(open(f'{w.home}/agy-settings'))['statusLine']
    assert line['enabled'] and ' report ' in line['command'], line
    r = subprocess.run([CAIO, 'report', 'agy-x'], input='{"conversation_id":"42"}', capture_output=True, text=True, env=w.env)
    assert r.stdout == '', r


def test_agy_before_the_first_message(w):
    """agy is ready without a conversation id, but not while it asks whether to trust the directory."""
    stub(f'{w.home}/bin/agy', 'sleep 30')
    w.caio('new', 'agy', f'{w.home}/work')
    host = w.ls()[0]['host']
    for reported, shown in (('initializing', 'starting'), ('idle', 'idle')):
        subprocess.run([CAIO, 'report', host], input=json.dumps({'conversation_id': '', 'agent_state': reported}), text=True, env=w.env, capture_output=True)
        assert w.ls()[0]['state'] == shown, w.ls()


def test_click_on_a_slow_session(w):
    """A session that is slow to start gets the focus after a click, but not once the user has gone back to another one."""
    w.history(A, '第一个')
    w.history(B, '第二个', age=7200)
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    w.wait('list', w.left, '活跃')
    row = lambda title: next(i for i, line in enumerate(w.left().split('\n')) if title in line) + 1
    lock = w.hold()
    w.click(8, row('第二个'))
    time.sleep(1.2)
    lock.close()
    w.wait('open', w.right, 'stand-in bbbbbbbb')
    time.sleep(1.2)
    w.type('hello')
    until(lambda: w.typed(B) == 'hello', f'typed {w.typed(B)!r}, the focus is on the {w.focus()}')
    w.key('C-\\')
    until(lambda: '第二个' in w.selected(), f'{w.selected()!r} is selected')

    w.history(C, '第三个', age=7300)
    w.wait('third one', w.left, '第三个')
    lock = w.hold()
    w.click(8, row('第三个'))
    time.sleep(0.5)
    w.click(80, 10)
    w.type(' ab')
    lock.close()
    for c in 'cdefgh':
        w.key(c)
    until(lambda: w.typed(B) == 'hello abcdefgh', repr(w.typed(B)))
    assert w.typed(C) == '', w.typed(C)


def test_keys_while_a_session_starts(w):
    """The selection stays on the session that was opened, whatever is pressed in between."""
    for i, sid in enumerate((A, B, C)):
        w.history(sid, '第' + '一二三'[i] + '个', age=100 + i)
    w.start()
    w.wait('the list', w.left, '第三个')
    lock = w.hold()
    w.key('End', 'Enter', '?', 'Escape')
    lock.close()
    w.wait('shown', w.right, 'stand-in cccccccc')
    time.sleep(1.5)
    assert '第三个' in w.selected(), w.selected()


def test_typing_when_a_session_ends(w):
    """The rest of a sentence does not run as commands when the session ends by itself."""
    w.history(A, '甲')
    w.history(B, '乙', age=7200)
    w.start()
    w.open('乙')
    w.open('甲')
    w.key('C-\\')
    w.tell(A, 'exit')
    for c in 'please look for the bug':
        w.key('Space' if c == ' ' else c, pause=0.08)
    w.key('Enter')
    time.sleep(1.5)
    assert [s['id'] for s in w.ls() if s.get('host')] == [B] and len(w.ls()) == 2, w.ls()
    assert w.typed(A) == w.typed(B) == '' and not os.path.exists(f'{w.home}/code-calls'), (w.typed(A), w.typed(B))
    w.key('?')
    w.wait('after a pause the keys work', w.left, '随处可用')


def test_taken_over_by_another_terminal(w):
    """A session that another terminal takes over has not ended."""
    w.history(A, '被接管')
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')
    w.tmux('new-session', '-d', '-s', 'second', f"unset TMUX; tmux -L r attach -d -t '={w.ls()[0]['host']}'")
    w.wait('explanation', w.right, '另一个终端接管')


def test_codex_after_going_back(w):
    """Search and handover follow a Codex conversation over all its files, without the messages that were taken back."""
    with open(f'{w.home}/.config/caio/config.json', 'w') as f:
        json.dump({'language': 'zh', 'commands': {'claude': f'{w.home}/bin/claude', 'codex': '/missing/codex', 'agy': '/missing/agy'}}, f)
    w.codex_history(A, '改过的会话', ['最初的苹果', '撤回的香蕉'])
    w.codex_history(A, '改过的会话', ['改写的樱桃'], file_id=B, start=2, base=(A, 2))
    w.codex_history(C, '分叉的会话', ['分叉的葡萄'], start=4, base=(B, 4))
    w.start()
    w.wait('list', w.left, '分叉的会话')
    for word, title in (('苹果', '改过的会话'), ('樱桃', '改过的会话'), ('葡萄', '分叉的会话')):
        w.key('/')
        w.type(word)
        w.wait(f'hit for {word}', w.left, '对话内容中提到')
        until(lambda: title in w.selected(), f'{w.selected()!r} is selected for {word}')
        w.key('Escape')
    w.key('/')
    w.type('香蕉')
    w.wait('no hit for what was taken back', w.left, '没有匹配')
    w.key('Escape', '/')
    w.type('分叉的会话')
    w.key('Tab')
    w.wait('preview', w.right, '继续这个会话')
    w.key('t')
    w.wait('question', w.left, '交给：')
    w.key('1')
    w.wait('request in the prompt box', w.right, '接手其中的任务', 25)
    doc = open(re.search(r'\S+/handover/\S+\.md', w.typed(next(s['id'] for s in w.ls() if s.get('host')))).group()).read()
    assert re.findall('苹果|香蕉|樱桃|葡萄', doc) == ['苹果', '樱桃', '葡萄'], doc


def test_only_one_cli(w):
    """The CLI that the form shows as chosen is the one that starts, and a handover offers no other."""
    with open(f'{w.home}/.config/caio/config.json', 'w') as f:
        json.dump({'language': 'zh', 'commands': {'claude': '/missing/claude', 'agy': '/missing/agy', 'codex': f'{w.home}/bin/claude'}}, f)
    w.start()
    time.sleep(2)
    w.key('n')
    w.type(f'{w.home}/work')
    w.wait('directory', w.left, r' ~/work *\n')
    w.key('Enter')
    w.wait('it starts', w.right, 'stand-in')
    until(lambda: [s['cli'] for s in w.ls() if s.get('host')] == ['codex'], w.ls())


def test_reopening_without_the_directory(w):
    """R does not start a session in another directory, for example while a disk is not mounted."""
    os.makedirs(f'{w.home}/disk/proj')
    w.history(A, '外接盘', cwd=f'{w.home}/disk/proj')
    w.start()
    w.open('外接盘')
    w.tmux('kill-server', sock='r')
    os.rename(f'{w.home}/disk/proj', f'{w.home}/disk/away')
    w.wait('interrupted', w.left, '上次中断')
    time.sleep(1)
    w.key('R')
    w.wait('refusal', w.words, '不存在')
    assert [(s['id'], bool(s.get('lost'))) for s in w.ls()] == [(A, True)], w.ls()


def test_fork_from_the_search(w):
    """After a fork the list is about the fork, also when a search would hide it."""
    w.history(A, 'alpha 主题')
    w.start()
    w.key('/')
    w.type('alpha')
    w.key('Tab', 'f')
    w.wait('open', w.right, 'stand-in')
    w.wait('its origin', w.left, '分叉：alpha 主题')
    time.sleep(0.5)
    w.key('C-\\')
    time.sleep(0.3)
    w.key('r', 'C-u')
    w.type('副本')
    w.key('Enter')
    w.wait('rename', w.left, '副本')
    assert 'alpha 主题' in w.left(), w.left()
    fork = next(s['id'] for s in w.ls() if s.get('host'))
    w.key('r', 'C-u', 'Enter')
    w.wait('its origin', w.left, '分叉：alpha 主题')
    w.tell(fork, 'clear ' + B)
    w.wait('nothing is left of it', w.left, '新会话')


def test_csh(w):
    """A csh as the login shell starts the CLI, too."""
    if not os.path.exists('/bin/tcsh'):
        return
    w.env['SHELL'] = '/bin/tcsh'
    w.history(A, '在 tcsh 里')
    w.start()
    w.key('Home', 'Enter')
    w.wait('open', w.right, 'stand-in aaaaaaaa')


def test_name_after_a_move_to_the_background(w):
    """The name goes along when Claude Code continues a conversation under another id."""
    w.history(A, '原始提问')
    w.start()
    w.key('Home', 'r', 'C-u')
    w.type('1231-我的主题')
    w.key('Enter')
    w.wait('rename', w.left, '1231-我的主题')
    w.history(B, '原始提问', age=5, extra=[{'type': 'ai-title', 'aiTitle': '自动标题'}])
    w.history(A, '原始提问', extra=[{'type': 'continued-in', 'sessionId': A, 'continuedInSessionId': B}])
    until(lambda: [(s['id'], s['title']) for s in w.ls()] == [(B, '1231-我的主题')], w.ls(), 10)


def test_english_handover(w):
    """The request and the document are in the language of the interface, and a missing directory is no obstacle."""
    with open(f'{w.home}/.config/caio/config.json', 'w') as f:
        json.dump({'language': 'en', 'commands': {'claude': f'{w.home}/bin/claude'}}, f)
    w.history(A, 'the request', cwd=f'{w.home}/work/gone')
    Terminal.start(w)
    w.wait('list', w.left, 'the request')
    w.key('Home', 't', '1')
    w.wait('request', w.right, 'Please read')
    w.wait('notice', w.left, 'directory was not found')
    doc = open(re.search(r'\S+/handover/\S+\.md', w.typed(next(s['id'] for s in w.ls() if s.get('host')))).group()).read()
    assert '### Request 1' in doc and not re.search('[\u4e00-\u9fff]', doc), doc


def test_failed_session_and_focus(w):
    """Before 3.6 tmux crashed, and all sessions with it, when the focus came to a program that had ended and had asked for
    focus events."""
    os.makedirs(f'{w.home}/bad')
    w.history(A, '好好的')
    w.history(B, '会出错', cwd=f'{w.home}/bad')
    w.start()
    w.open('好好的')
    w.open('会出错')
    w.tell(B, 'focus', 'exit 3')
    w.wait('it is marked', w.left, 'x 会出错')
    for keys in (['M-Up'], ['M-Down'], ['M-l'], ['M-l'], ['M-Up'], ['M-2']):
        w.key(*keys, pause=0.4)
        w.type('\x1b[O')
        w.type('\x1b[I')
    states = {s['id']: s['state'] for s in w.ls() if s.get('host')}
    assert states.get(A) == 'idle' and states.get(B) == 'exited', states
    w.key('M-2')
    w.wait('its last screen', w.right, 'stand-in bbbbbbbb')
