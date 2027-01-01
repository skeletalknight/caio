"""What the list shows, and searching in it."""

import os
import re
import time

from world import A, B, C, LIST, rows, until


def test_empty_line_above_a_heading(w):
    """A click on it folds nothing, and one on the heading folds what is below it and nothing else."""
    w.history(A, '今天的', age=1)
    w.history(B, '以前的', age=86400 * 3)
    w.by_time()
    w.start()
    w.wait('list', w.left, '7 天内')
    y = next(i for i, line in enumerate(w.left().split('\n')) if '7 天内' in line)
    w.click(5, y)
    time.sleep(0.4)
    assert '以前的' in w.left(), w.left()
    w.click(5, y + 1)
    w.wait('folded', w.left, r'▸ 7 天内 +1')
    assert '今天的' in w.left() and '以前的' not in w.left(), w.left()
    w.key('Z')
    w.wait('unfolded', w.left, '以前的')
    w.key('Z')
    w.wait('all folded', w.left, r'▸ 今天 +1')


def test_search_and_ids(w):
    """A number finds the session with this number in its title, not any whose hidden id contains it."""
    for i in range(1, 10):
        w.history(f'{i}7{i}7{i}7{i}7-7777-4777-8777-77777777777{i}', f'实验 {i}', age=100 + i)
    w.start()
    w.wait('list', w.left, '实验 3')
    w.open('实验 2')
    w.key('/')
    w.type('实验 7')
    time.sleep(0.3)
    assert '实验 7' in w.selected() and 'cl 实验' in w.left() and w.left().count('实验 2') == 1, w.left()  # in the status line
    w.key('Escape', '/')
    w.type('57575757')
    w.wait('the beginning of an id', w.left, '实验 5')


def test_search_in_messages(w):
    """Words are found however they are capitalised, and the first hit is selected."""
    for i in range(12):
        w.history(f'{i:08d}-0000-4000-8000-000000000000', f'会话 {i:02d}', age=100 + i)
    for i in (3, 7):
        w.history(f'{i:08d}-0000-4000-8000-000000000000', f'会话 {i:02d}', age=100 + i, extra=[{'type': 'user', 'message': {'content': '这里要用 PyTorch 训练'}}])
    w.start()
    w.wait('list', w.left, '还有 9 个')
    w.key('End')
    for query in ('pytorch', 'PyTorch', 'PYTORCH 训练'):
        w.key('/')
        w.type(query)
        w.wait(f'hits for {query}', w.left, '对话内容中提到')
        until(lambda: '会话 03' in w.selected() and '会话 07' in w.left(), f'{w.selected()!r} is selected')
        w.key('Escape')
    w.key('/')
    w.tmux('send-keys', '-t', '=t:', '-l', '哪里都没有')
    w.wait('the search goes on', w.left, '(?s)/ 哪里都没有.*(正在搜索对话内容|没有匹配)')
    assert '没有匹配' not in w.left(), 'it gives up before it has searched'
    w.wait('the end of the search', w.left, '没有匹配的会话')


def test_history_by_directory(w):
    """A session is listed under the folder it is about, which nobody has to set up."""
    day, n = 86400, iter(range(100))

    def add(where, title, age, base=None):
        path = f'{base or w.home}/{where}'.rstrip('/')
        os.makedirs(path, exist_ok=True)
        return w.history(f'{next(n):08d}-0000-4000-8000-000000000000', title, cwd=path, age=age)
    for d in ('code/one', 'code/two'):
        os.makedirs(f'{w.home}/{d}/.git')
    drive = f'{w.home}/Library/CloudStorage/Drive'
    os.makedirs(f'{drive}/课程')
    os.symlink('Library/CloudStorage/Drive', f'{w.home}/drive')
    add('code/one/src', '甲一', 2 * day), add('code/two', '乙一', 3 * day)
    for i in range(6):
        add(f'课程/第{i}章', f'课程{i}', 4 * day + i * 60, drive)
    add('drive/课程', '走链接的', 4 * day + 900)
    add('研究/a', '研究一', 5 * day), add('研究/b', '研究二', 5 * day + 60)
    add('论文', '论文一', 6 * day)
    add('', '随便问问', 60), add('scratch', '又问一句', 120)
    add('旧事', '旧事一', 90 * day), add('更旧', '更旧一', 95 * day)
    w.start()
    w.wait('list', w.left, '更早的目录')
    rows = [' '.join(re.split('[│┃]', line)[0].strip('▌').split()) for line in w.left().split('\n')]
    rows = [r for r in rows[2:] if r][:16]
    assert rows == ['▾ one 1', 'cl 甲一 2天', '▾ two 1', 'cl 乙一 3天', '▾ 课程 7', 'cl 课程0 4天', 'cl 课程1 4天', 'cl 课程2 4天', '还有 4 个',
                    '▾ 研究 2', 'cl 研究一 5天', 'cl 研究二 5天', '▸ 论文 1', '▸ 临时 2', '▸ 更早的目录 2', '─' * LIST], '\n'.join(rows)
    w.key('Home', 'Down', 'Down', 'Down', 'Down', 'Down')
    until(lambda: '还有 4 个' in w.selected(), w.selected)
    w.key('Left')  # it belongs to the directory, which folds
    until(lambda: '▸ 课程' in w.selected(), w.selected)
    w.key('Right')
    w.wait('unfolded', w.left, '还有 4 个')
    w.key('Home', 'Down', 'Down', 'Down', 'Down', 'Down')
    until(lambda: '还有 4 个' in w.selected(), w.selected)
    w.key('Enter')
    w.wait('all of them', w.left, '走链接的')
    assert '课程3' in w.selected(), w.selected()
    w.key('z')
    w.wait('folded', w.left, '▸ 课程')
    w.key('Enter')
    w.wait('a few again', w.left, '还有 4 个')
    # Something is used elsewhere while the user is busy here. The order follows later.
    w.key('Down')
    add('论文', '论文二', 1)
    w.wait('it is counted', w.left, '▸ 论文 +2', 20)
    assert w.left().index('论文') > w.left().index('▾ one')
    w.key('Home', 'Enter')
    until(lambda: w.focus() == 'view', 'it was not opened', 15)
    until(lambda: '论文二' in w.left() and w.left().index('▾ 论文') < w.left().index('课程'), 'the order does not follow', 10)
    w.key('M-l', 's')
    w.wait('by day', w.left, r'(?s)今天.*随便问问.*7 天内')
    w.key('s')
    w.wait('by directory', w.left, '▾ 论文')


def test_two_folders_of_one_name(w):
    """Folders with the same name are told apart, and sessions outside the home directory have a place, too."""
    for i, d in enumerate(('code/x/api', 'code/y/api')):
        os.makedirs(f'{w.home}/{d}/.git')
        w.history(f'{i:08d}-0000-4000-8000-000000000000', f'接口{i}', cwd=f'{w.home}/{d}')
    w.start()
    w.wait('names', w.left, r'(?s)api · [xy] .*api · [xy] ')


def test_quick_question(w):
    """A question that belongs to no directory gets one, which is created when it is needed."""
    w.history(A, '在家目录里问的', cwd=w.home)
    w.start()
    w.key('Home', 'n')
    w.wait('choices', w.left, r'临时 +~/scratch')
    assert '当前' not in w.left()
    w.key('Enter')
    until(lambda: any(s['dir'] == f'{w.home}/scratch' and s.get('host') for s in w.ls()), w.ls(), 15)
    assert all(s['project'] == 'scratch' for s in w.ls())
    w.key('M-l')
    w.history(B, '做着的事', age=5)
    w.wait('listed', w.left, '做着的事', 20)
    w.key('/')
    w.type('做着的事')
    w.key('Tab', 'n')
    w.wait('choices', w.left, r'(?s)当前 +~/work.*临时 +~/scratch')


def test_quick_questions_behind_a_link(w):
    """The directory for them can be chosen, and has one name only although a link leads to it."""
    os.makedirs(f'{w.home}/disk')
    os.symlink('disk', f'{w.home}/place')
    w.settings(scratch='~/place/daily/scratch')
    assert w.caio('new', 'claude', f'{w.home}/place/daily/scratch').returncode == 0
    until(lambda: [s['project'] for s in w.ls() if s.get('id')] == ['scratch'], w.ls())
    w.tell(w.ls()[0]['id'], 'say 问一句', 'exit')
    until(lambda: not any(s.get('host') for s in w.ls()), 'it does not end', 20)
    w.history(A, '别的事')
    w.start()
    w.wait('listed', w.left, r'▸ 临时 +1')
    w.key('n')
    w.wait('choices', w.left, r'临时 +~/disk/daily/scratch')
    assert w.left().count('daily/scratch') == 1, w.left()


def test_idle_sessions(w):
    """The shortcuts step only through sessions in use. The others stand below them, and come back when they are used."""
    for sid, name in ((A, '在用的'), (B, '放了两天的'), (C, '也在用的')):
        w.history(sid, name, age=2 * 86400)
    w.start()
    for name in ('在用的', '放了两天的', '也在用的'):
        w.open(name)
    long_ago = str(int(time.time() - 2 * 86400) * 1000)
    host = next(s['host'] for s in w.ls() if s['id'] == B)
    w.tmux('set-option', '-t', f'={host}:', '@caio_opened', long_ago, sock='r')
    w.wait('idle', w.left, r'(?s)活跃.*在用的.*也在用的.*闲置.*放了两天的')
    for name in ('在用的', '也在用的', '在用的'):
        w.key('M-Down')
        w.wait('next', w.status, re.escape(name))
        assert '放了两天的' not in w.status()
        time.sleep(0.3)
    w.tell(B, 'wait')
    w.wait('it needs the user', w.left, r'(?s)放了两天的.*也在用的')
    assert '闲置' not in w.left(), w.left()
    w.key('M-w')
    w.wait('it is shown', w.status, '放了两天的')


def test_fold_with_the_keyboard(w):
    """The heading of a folded group stays selected, so the same key brings its sessions back."""
    w.history(A, '今天的', age=60)
    w.history(B, '前几天的一', age=3 * 86400)
    w.history(C, '前几天的二', age=4 * 86400)
    w.by_time()
    w.start()
    w.wait('list', w.left, '前几天的二')
    w.key('End', 'z')
    w.wait('folded', w.left, r'▸ 7 天内 +2')
    assert w.selected().startswith('▸ 7 天内'), w.selected()
    w.key('x', 'r', 'f', 't')  # there is no session these could act on
    w.key('z')
    w.wait('unfolded', w.left, '前几天的二')
    assert '前几天的一' in w.selected(), w.selected()
    w.key('z')
    until(lambda: w.selected().startswith('▸ 7 天内'), w.selected)
    w.key('k')
    until(lambda: '今天的' in w.selected(), w.selected)
    w.key('j')
    until(lambda: w.selected().startswith('▸ 7 天内'), w.selected)
    w.key('Enter')
    w.wait('unfolded with Enter', w.left, '前几天的二')
    w.key('Z')
    w.wait('all folded', w.left, r'▸ 今天 +1')
    assert w.selected().startswith('▸ 7 天内'), w.selected()
    assert w.ls() and not any(s.get('host') for s in w.ls()), 'a session was opened'


def test_folded_sessions(w):
    """What is opened or found is selected, also in a group that was folded; folding in search results does nothing."""
    w.history(A, '第一个')
    w.history(B, '第二个', age=7200)
    w.history(C, '第三个', age=7300)
    w.start()
    w.open('第一个')
    w.key('Home', 'z')
    w.wait('folded', w.left, r'▸ 活跃 +1')
    w.open('第二个')
    until(lambda: '第二个' in w.selected(), f'{w.selected()!r} is selected')
    w.key('/')
    w.type('第一')
    w.key('Tab', 'z', 'Escape')
    time.sleep(0.3)
    assert '▸' not in w.left(), w.left()
    # A shortcut withdraws the question to whom to hand over, and a rename says whom it is about.
    w.key('t', 'M-Down', '1')
    time.sleep(1.5)
    assert len([s for s in w.ls() if s.get('host')]) == 2, w.ls()
    w.key('M-l', 'Home', 'r')  # the digit has gone to the session with that number
    w.wait('whose name', w.left, '给“第一个”改名')


def test_long_history(w):
    """The list scrolls to a session that was opened from far down, and a session that ended by itself stays selected."""
    for i in range(80):
        w.history(f'{i:08d}-0000-4000-8000-000000000000', f'会话 {i:02d}', age=100 + i)
    w.start()
    w.wait('list', w.left, '会话 00')
    w.open('会话 70')
    until(lambda: '会话 70' in w.selected(), f'{w.selected()!r} is selected')
    w.tell('00000070-0000-4000-8000-000000000000', 'exit')
    w.wait('it ends', w.right, '会话已结束')
    time.sleep(1.5)
    until(lambda: '会话 70' in w.selected(), f'{w.selected()!r} is selected')
    w.key('Enter')
    w.wait('it goes on', w.right, 'stand-in 00000070')


def test_order(w):
    """Open sessions stand in the order in which they were opened, also after a crash."""
    for i, sid in enumerate((A, B, C)):
        w.history(sid, '第' + '一二三'[i] + '个', age=100 + i)
    w.start()
    names = lambda: re.findall('第.个', w.left().split('活跃')[-1].split('claude ~/work\n  ')[0])[:3]
    for name in ('第三个', '第一个', '第二个'):
        w.open(name)
    until(lambda: names() == ['第三个', '第一个', '第二个'], names())
    w.tmux('kill-server', sock='r')
    w.wait('interrupted', w.left, '上次中断')
    time.sleep(0.5)
    w.key('R')
    w.wait('reopened', w.left, '已恢复 3 个会话', 10)
    until(lambda: names() == ['第三个', '第一个', '第二个'], names())
