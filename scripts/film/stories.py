"""What happens in the films in the README. The plan for them is in docs/ai/2701012120-readme-and-films.md.

    scripts/film/stories.py <film> <zh or en> <result without extension>
"""

import json
import os
import sys
import time

from cast import ID, L, Cast
from film import ROOT, Film

sys.path.insert(0, ROOT + '/tests')
from phone import opened_page  # noqa: E402
from world import until  # noqa: E402

PAGE = [390, 809, 2, True]  # of the phone in stage.html, below the line with the time
LANGUAGES = {'zh': 'zh-CN', 'en': 'en-US'}
RETURN = L('回车', 'Enter')

BUSY = {'login': L('在 WebKit 里测试…（24 秒）', 'Testing in WebKit… (24s)'), 'paging': 'Working', 'plot': 'Generating', 'memory': L('重新训练…（第 2 轮）', 'Training again… (epoch 2)')}
PLOTTED = {'state': 'idle', 'add': [['say', L('图画好了：`figures/ablation.png`\n- 去掉对比损失，准确率下降 **4.1** 个百分点\n- 去掉数据增强，下降 **2.6** 个百分点',
                                             'Here it is: `figures/ablation.png`\n- Without the contrastive loss, accuracy drops by **4.1** points\n- Without augmentation, by **2.6** points')]]}
MIGRATE = ['npm run db:migrate', L('给 orders.created_at 建索引', 'Adds an index on orders.created_at')]
MIGRATED = [{'add': [['tool', 'Ran', 'npm run db:migrate', L('1 个迁移已执行', '1 migration applied')]], 'state': 'busy', 'doing': 'Working'},
            {'wait': 0.9, 'add': [['say', L('分页加好了。导出 10 万条订单，从 8.2 秒降到 **0.3 秒**。', 'Paging is in. Exporting 100,000 orders went from 8.2 s to **0.3 s**.')]], 'state': 'idle'}]
RESUME = ['python train.py --resume ckpt-2.pt', L('从第 2 轮的存档继续训练', 'Goes on from the checkpoint of epoch 2')]
RESUMED = [{'add': [['tool', 'Bash', 'python train.py --resume ckpt-2.pt', L('第 3 轮 · 显存 9.8 / 24 GB', 'epoch 3 · 9.8 of 24 GB')]], 'state': 'busy', 'doing': L('训练中…（第 3 轮）', 'Training… (epoch 3)')}]
LIMIT = {'state': 'idle', 'add': [['note', L('额度用完了 · 15:00 恢复', 'You’ve hit your session limit · resets 3pm')]]}
TAKEN = L('修复登录页的闪烁（接手）', 'Login flicker (taken over)')
TAKE_OVER = [{'wait': 0.6, 'add': [['say', L('交接文档看完了：原因已经找到，`Login.css` 也改好了，只差在 WebKit 里跑测试。我接着跑。', 'I have read it: the cause is found and `Login.css` is changed. Only the test in WebKit is missing, so I run it.')]], 'state': 'busy'},
             {'wait': 1.6, 'add': [['tool', 'Ran', 'npx playwright test --project=webkit', L('12 项通过', '12 passed')], ['say', L('全部通过，不再闪烁。', 'All pass. It does not flicker any more.')]], 'state': 'idle'}]
COUPONS = [{'wait': 0.5, 'add': [['tool', 'Ran', 'npm test -- coupon', L('9 项通过', '9 passed')]], 'state': 'busy', 'doing': 'Working'},
           {'wait': 1, 'add': [['say', L('优惠券也有同样的问题，已经一起改成按分计算。', 'Coupons had the same problem. They count in cents now, too.')]], 'state': 'idle'}]


class Story:
    """A film in one language, with what the scenes share."""

    def __init__(self, name, language, **size):
        os.environ['PAGE_LANGUAGE'] = LANGUAGES[language]
        self.language, self.zh = language, language == 'zh'
        self.w = Cast(name, language, **size)
        self.f, self.t, self.page = Film(self.w, self.w.width, self.w.rows), self.w.told, None

    def __enter__(self):
        return self

    def __exit__(self, *_):
        if self.page:
            self.page.close()
        self.w.close()

    def see(self, text, where=None, seconds=20):
        """Waits until a text is on the screen."""
        text = self.t(text)
        until(lambda: text in (where or (lambda: '\n'.join(self.w.screen())))(), lambda: f'no {text!r} on the screen:\n' + '\n'.join(self.w.screen()), seconds)
        time.sleep(0.25)

    def shown(self, name):
        self.see(self.w.title(name)[:8], self.w.status)

    def row(self, name):
        title = self.w.title(name)
        return next(y for y, line in enumerate(self.w.left().split('\n')) if title[:6] in line)

    def say(self, zh, en):
        self.f.say(zh if self.zh else en)

    def press(self, key, *names, seconds=0.7):
        self.f.press(key, *(self.t(n) for n in names), seconds=seconds)

    def settle(self, name):
        """Waits until a session that has just been opened is drawn."""
        self.shown(name)
        time.sleep(0.8)  # it gets its size a moment later

    def type(self, zh, en, each=(0.13, 0.055)):
        self.f.type(zh if self.zh else en, each[not self.zh], 1)

    def busy(self, *names):
        for n in names:
            self.w.cue(n, {'state': 'busy', 'doing': BUSY[n]})

    def open_phone(self):
        """The page of a phone that is paired with the laptop."""
        self.page = opened_page(self.w, False)
        self.page('size', PAGE)
        self.page.wait('shop', 25)

    def press_page(self, text):
        """The expression for a button or row with a text."""
        return f"[...document.querySelectorAll('button, .row')].filter(b => b.offsetParent).find(b => b.textContent.includes({json.dumps(text)}))"


def hero(result, language):
    with Story('hero', language) as s:
        w, f, t = s.w, s.f, s.t
        w.chart()
        w.script('cent', replies=[COUPONS])
        w.script('new-codex', id=ID(0x1a2b3d01), title=TAKEN, doing='Working', replies=[TAKE_OVER])
        w.begin('login', 'paging', 'plot', 'memory')
        s.open_phone()
        s.busy('login', 'paging', 'memory', 'plot')
        time.sleep(0.6)
        w.cue('plot', PLOTTED)
        time.sleep(3)

        # What it is, and everything in one list
        s.say('三家 CLI，一个窗口', 'Three CLIs, one window')
        f.hold(1.2)
        f.near(17, 7, 1.95, 0.8, (0.335, 0.47))
        f.hold(0.85)
        s.say('每个目录、每台机器的会话，都在一个列表里', 'Every session, from every directory and machine')
        for i, n in enumerate(('login', 'paging', 'plot', 'memory')):
            f.light(0.75 if i == 3 else 0.9, 0, s.row(n), 36, 2, i > 0)
            f.hold(0.42 if i < 3 else 0.75)

        # One key changes the session, and it is the real interface
        f.far()
        s.say('一个键切换，右边就是官方 CLI 本身', 'One key to switch. The right side is the real CLI')
        f.hold(0.2)
        s.press('Enter', RETURN, seconds=0.5)
        s.see('WebKit', w.right)
        f.hold(0.75)
        for n in ('paging', 'plot', 'memory'):
            s.press('M-Down', '⌥', '↓', seconds=0.55)
            s.shown(n)
            f.hold(0.7)

        # Who waits
        w.cue('paging', {'ask': MIGRATE, 'then': MIGRATED})
        until(lambda: '!' in w.left(), 'it does not wait')
        time.sleep(0.4)
        s.say('谁在等你，一眼看到', 'See at once which one needs you')
        f.near(17, 4, 1.95, 0.5, (0.335, 0.42))
        f.hold(0.4)
        f.light(0.9, 0, s.row('paging'), 36, 2)
        f.hold(0.85)
        s.say('一个键过去，批准，继续', 'One key takes you there')
        s.press('M-w', '⌥', 'W')
        s.see('npm run db:migrate', w.right)
        f.near(72, 18, 1.5, 0.6, (0.5, 0.5))
        f.hold(1.15)
        s.press('Enter', RETURN, seconds=0.5)
        s.see(MIGRATED[0]['add'][0][3])
        f.hold(0.4)
        s.see('0.3')
        f.hold(1.0)

        # Find an old one by what was said
        s.say('只记得聊过什么？搜全部对话', 'Only remember a word? Search every conversation')
        s.press('M-/', '⌥', '/')
        time.sleep(0.4)
        f.near(17, 5, 1.95, 0.6, (0.335, 0.4))
        f.hold(0.55)
        s.type('浮点', 'rounding', (0.1, 0.055))
        s.see(w.title('cent')[:5], w.left)
        time.sleep(1.2)
        f.hold(1.0)
        s.press('Tab', 'Tab', seconds=0.6)
        s.see('0.1 + 0.2', w.right)
        f.near(48.5, 6, 1.25, 0.6, (0.5, 0.34))
        f.hold(1.3)
        s.say('回车接着聊，不用先 cd 回去', 'Press Enter and carry on. No cd needed')
        s.press('Enter', RETURN, seconds=0.5)
        s.settle('cent')
        f.far()
        f.hold(0.65)
        s.type('优惠券那边也查一下', 'Check the coupons, too', (0.055, 0.035))
        w.key('Enter')
        time.sleep(0.2)
        f.hold(0.3)
        s.see('coupon', w.right)
        f.hold(0.3)
        s.see(L('按分计算', 'in cents now'), w.right)
        f.hold(0.8)

        # Hand over
        w.cue('login', LIMIT)
        w.key('M-1')
        s.shown('login')
        time.sleep(1)
        s.say('额度用完了？交给另一家接着做', 'Out of quota? Let another one take over')
        f.near(72, f.find(t(L('额度用完了', 'You’ve hit')))[1], 1.55, 0.55, (0.5, 0.6))
        f.hold(1.1)
        w.key('M-l')
        time.sleep(0.3)
        f.near(17, 23, 1.95, 0.6, (0.335, 0.5))
        f.hold(0.55)
        s.press('t', 'T', seconds=0.55)
        time.sleep(0.3)
        f.hold(0.8)
        s.press('2', '2', seconds=0.55)
        s.see('handover/', w.right)
        f.far()
        f.hold(1.0)
        s.press('Enter', RETURN, seconds=0.5)
        time.sleep(0.15)
        f.hold(0.3)
        s.see('Login.css', w.right)
        f.hold(0.6)
        s.see('playwright', w.right)
        s.see(t(TAKEN)[:6], w.left)
        f.hold(0.9)

        # Away from the desk
        s.press('M-4', '⌥', '4', seconds=0.5)
        s.shown('memory')
        f.hold(0.3)
        w.cue('memory', {'ask': RESUME, 'then': RESUMED})
        s.see('ckpt-2', w.right)
        s.say('离开电脑，用手机批准', 'Away from your desk? Approve on your phone')
        s.page.wait('ckpt-2')
        time.sleep(0.8)
        f.aside()
        f.phone(0.8, 1.38, 610, 24)
        f.page(s.page)
        f.hold(0.35)
        f.banner(1.0, w.title('memory'), t(L('等你批准', 'Needs your approval')))
        f.hold(1.6)
        f.tap(s.page, s.press_page('Yes'))
        f.go(0.3)
        s.page('tap', 'Yes')
        s.see(L('第 3 轮', 'epoch 3'), w.right)
        until(lambda: 'ckpt-2' not in s.page.text(), 'the question stays')
        time.sleep(0.8)
        f.page(s.page)
        f.hold(0.75)
        s.say('AI 做的图，也在手机上看', 'See the charts it made, too')
        f.tap(s.page, s.press_page(w.title('plot')))
        f.go(0.3)
        s.page.enter(w.title('plot'))
        until(lambda: s.page('js', "[...document.querySelectorAll('.view img')].some(i => i.complete && i.naturalWidth > 300)"), lambda: 'no picture: ' + s.page.text(), 20)
        time.sleep(1)
        f.page(s.page)
        f.hold(1.9)
        f.card(True)
        f.go(1.5)
        f.save(result, 0.5, card=['CLI Agents in One', 'Claude Code · Codex · Antigravity CLI'])


def find(result, language):
    """A session is found by a word that was said in it, looked at, and continued."""
    with Story('find', language) as s:
        w, f, t = s.w, s.f, s.t
        w.script('cent', replies=[COUPONS])
        w.begin('login', 'paging', 'plot')
        s.busy('login')
        w.key('Enter')
        s.settle('login')
        time.sleep(1)
        s.say('不记得标题，只记得聊过“浮点”', 'You forgot the title, but not the word: rounding')
        f.hold(0.5)
        s.press('M-/', '⌥', '/')
        time.sleep(0.4)
        f.near(17, 5, 1.95, 0.6, (0.335, 0.4))
        f.hold(0.5)
        s.type('浮点', 'rounding', (0.16, 0.07))
        s.see(w.title('cent')[:5], w.left)
        time.sleep(1.2)
        f.hold(1.3)
        s.say('先看一眼，不用启动 CLI', 'Look first, without starting the CLI')
        s.press('Tab', 'Tab')
        s.see('0.1 + 0.2', w.right)
        f.near(48.5, 6, 1.25, 0.6, (0.5, 0.34))
        f.hold(1.2)
        for name, key, names in (('excel', 'Down', '↓'), ('rates', 'Down', '↓'), ('excel', 'Up', '↑'), ('cent', 'Up', '↑')):
            s.press(key, names, seconds=0.5)
            s.see(w.title(name)[:5], lambda: w.right().split('\n')[0])
            f.hold(0.75 if key == 'Down' else 0.22)
        f.go(0.35)
        s.say('回车接着聊，目录自动对好', 'Press Enter and carry on, in its own directory')
        s.press('Enter', RETURN)
        s.settle('cent')
        f.far()
        f.hold(0.7)
        s.type('优惠券那边也查一下', 'Check the coupons, too', (0.07, 0.04))
        w.key('Enter')
        time.sleep(0.2)
        f.hold(0.4)
        s.see('coupon', w.right)
        f.hold(0.4)
        s.see(L('按分计算', 'in cents now'), w.right)
        f.hold(1.6)
        f.save(result, 2.4)


def switch(result, language):
    """Without the list, the shortcuts still change the session, and a small window tells between which."""
    with Story('switch', language) as s:
        w, f = s.w, s.f
        w.begin('login', 'paging', 'plot', 'memory')
        s.busy('login', 'paging', 'memory', 'plot')
        time.sleep(0.5)
        w.cue('plot', PLOTTED)
        w.key('Enter')
        s.settle('login')
        time.sleep(2)
        s.say('收起列表，专心看一个', 'Hide the list and focus on one session')
        f.hold(0.8)
        s.press('M-h', '⌥', 'H')
        time.sleep(0.8)
        f.hold(1.0)
        s.say('切换时，左上角会提示有哪些', 'A small window shows where you are while you switch')
        f.near(39, 7, 1.55, 0.6, (0.5, 0.42))
        for n in ('paging', 'plot', 'memory'):
            s.press('M-Down', '⌥', '↓', seconds=0.6)
            s.shown(n)
            time.sleep(0.5)
            f.hold(0.95)
        time.sleep(1.6)
        f.far()
        f.hold(0.5)
        w.cue('paging', {'ask': MIGRATE, 'then': MIGRATED})
        s.see(L('1 个在等你', '1 waiting'), w.status)
        time.sleep(0.4)
        s.say('有人等你，底部会提示', 'The last line tells you who is waiting')
        x, y = f.find(s.t(L('1 个在等你', '1 waiting')))
        f.near(82, 21, 1.35, 0.55, (0.57, 0.6))
        f.hold(0.5)
        f.light(1.1, x, y, 10, 1)
        f.hold(1.1)
        s.say('一个键过去，批准，继续', 'One key takes you there')
        s.press('M-w', '⌥', 'W')
        s.see('npm run db:migrate')
        f.near(40, 18, 1.5, 0.55)
        f.hold(1.2)
        s.press('Enter', RETURN, seconds=0.5)
        s.see(MIGRATED[0]['add'][0][3])
        f.hold(0.4)
        s.see('0.3')
        f.hold(1.5)
        f.save(result, 3.0)


def takeover(result, language):
    """A session of Codex is handed over to Claude."""
    with Story('takeover', language) as s:
        w, f, t = s.w, s.f, s.t
        w.script('new-claude', id=ID(0x1a2b3d02), title=L('导出接口分页（接手）', 'Paging (taken over)'), doing=L('读交接文档…', 'Reading the handover…'), replies=[[
            {'wait': 0.5, 'add': [['tool', 'Read', 'src/export.ts', L('读了 48 行', 'Read 48 lines')]], 'state': 'busy'},
            {'wait': 1.0, 'add': [['say', L('分页和测试都写好了，还差 `created_at` 的索引。我来建。', 'Paging and its tests are done. The index on `created_at` is missing, so I add it.')]], 'state': 'busy', 'doing': L('建索引…', 'Adding the index…')},
            {'wait': 1.6, 'add': [['tool', 'Bash', 'npm run db:migrate', L('1 个迁移已执行', '1 migration applied')], ['say', L('完成。导出 10 万条订单，从 8.2 秒降到 **0.3 秒**。', 'Done. Exporting 100,000 orders went from 8.2 s to **0.3 s**.')]], 'state': 'idle'}]])
        w.begin('login', 'paging', 'plot')
        s.busy('login')
        w.key('M-2')
        s.settle('paging')
        w.cue('paging', {'state': 'idle', 'add': [['say', L('**额度用完了**，15:00 恢复。', '**You’ve hit your usage limit.** Try again at 3pm.')]]})
        time.sleep(1.5)
        s.say('Codex 的额度用完了，活还没干完', 'Codex is out of quota, halfway through the job')
        f.hold(0.3)
        f.near(72, f.find(t(L('额度用完了', 'You’ve hit')))[1], 1.55, 0.6, (0.5, 0.6))
        f.hold(1.5)
        s.say('按 t，选另一家', 'Press t and pick another CLI')
        w.key('M-l')
        time.sleep(0.3)
        f.near(17, 23, 1.95, 0.6, (0.335, 0.5))
        f.hold(0.6)
        s.press('t', 'T')
        time.sleep(0.3)
        f.hold(1.0)
        s.press('1', '1')
        s.see('handover/', w.right)
        time.sleep(0.5)
        s.say('要求、改过的文件、最后的回复，都写在交接文档里', 'It gets your requests, the changed files and the last answer')
        f.near(74, 5, 1.45, 0.6, (0.53, 0.4))
        f.hold(1.5)
        s.press('Enter', RETURN)
        time.sleep(0.15)
        f.hold(0.4)
        s.see('export.ts', w.right)
        f.hold(0.5)
        s.see('created_at', w.right)
        f.hold(1.0)
        s.see('0.3', w.right)
        s.see(t(L('导出接口分页', 'Paging (')), w.left)
        s.say('接着干完', 'And the job gets done')
        f.far()
        f.hold(1.9)
        f.save(result, 7.0)


def machines(result, language):
    """A server joins, and its session goes on while the window is closed."""
    with Story('machines', language, machines=()) as s:
        w, f, t = s.w, s.f, s.t
        prompt = lambda: [line.strip() for line in w.screen() if line.strip()][-1:] == ['~ ❯']
        w.tmux('-f', '/dev/null', 'new-session', '-d', '-s', 't', '-x', str(w.width), '-y', str(w.rows), 'sh')
        w.tmux('set', '-g', 'extended-keys', 'on')
        w.tmux('set', '-g', 'default-terminal', 'tmux-256color')
        w.tmux('set', '-g', 'window-style', 'fg=#d4d7de,bg=#16181d')
        with open(f'{w.home}/.prompt', 'w') as file:
            file.write(r"PS1='\[\e[38;5;81m\]~\[\e[0m\] \[\e[1m\]❯\[\e[0m\] '")
        w.tmux('send-keys', '-t', '=t:', 'cd; unset TMUX; . ./.prompt; clear', 'Enter')
        until(prompt, lambda: repr(w.screen()))
        w.script('memory', replies=[])
        s.say('加一台服务器，那边只要有 tmux', 'Add a server. All it needs is tmux')
        f.near(30, 5, 1.6, 0.01, (0.4, 0.38))
        f.hold(0.4)
        f.type('caio machine add gpu', 0.045)
        f.hold(0.25)
        w.key('Enter')
        until(prompt, 'the server was not added', 40)
        f.hold(1.3)
        f.type('caio', 0.07)
        w.key('Enter')
        w.ready()
        time.sleep(1.5)
        f.far()
        s.say('它的会话就在同一个列表里', 'Its sessions are in the same list')
        f.hold(0.7)
        y = next(y for y, line in enumerate(w.left().split('\n')) if 'train @gpu' in line)
        f.near(17, y, 1.95, 0.6, (0.335, 0.45))
        f.hold(0.5)
        f.light(1.0, 0, y, 36, 4)
        f.hold(1.0)
        w.enter('memory')
        s.settle('memory')
        w.cue('memory', {'state': 'busy', 'doing': L('训练中…（第 3 轮，共 10 轮）', 'Training… (epoch 3 of 10)')})
        time.sleep(1)
        f.near(72, 13, 1.45, 0.6, (0.5, 0.6))
        f.hold(1.3)
        s.say('关窗口、断网、合上电脑，任务照跑', 'Close the window, lose the network: it keeps running')
        f.far(0.4)
        f.go(0.45)
        f.window(False)
        f.go(0.15)
        f.title(t(L('三小时后', 'Three hours later')), 1.0)
        f.go(0.95)
        w.cue('memory', {'state': 'idle', 'add': [['tool', 'Bash', 'python train.py --resume ckpt-2.pt', L('10 轮全部完成 · 显存 9.8 / 24 GB', '10 epochs done · 9.8 of 24 GB')], ['say', L('训练完成，准确率 **91.4%**，没有再溢出。', 'Training is done. Accuracy is **91.4%**, and it never ran out of memory.')]]})
        time.sleep(1.5)
        f.window(True)
        s.say('回来时，已经做完了', 'Come back, and it is done')
        f.hold(0.5)
        f.near(72, 15, 1.45, 0.6, (0.5, 0.55))
        f.hold(1.9)
        f.save(result, 6.0)


def phone(result, language):
    """What a phone is for: to approve, to look at a picture, and to answer."""
    with Story('phone', language) as s:
        w, f, t = s.w, s.f, s.t
        w.chart()
        w.script('plot', replies=[[{'wait': 0.3, 'state': 'busy', 'doing': 'Generating'}]])
        w.begin('login', 'paging', 'plot', 'memory')
        s.open_phone()
        s.busy('login', 'memory', 'plot')
        w.cue('plot', PLOTTED)
        w.key('M-2')
        s.settle('paging')
        w.cue('paging', {'ask': MIGRATE, 'then': MIGRATED})
        s.page.wait('db:migrate')
        time.sleep(1.5)
        shown = lambda: s.page('js', "[...document.querySelectorAll('.view img')].some(i => i.complete && i.naturalWidth > 300)")
        s.say('有会话等你，手机会提醒', 'Your phone tells you when a session needs you')
        f.aside(0.01)
        f.phone(0.01, 1.38, 610, 24)
        f.page(s.page)
        f.hold(0.25)
        f.banner(1.3, w.title('paging'), t(L('等你批准', 'Needs your approval')))
        f.hold(1.9)
        f.tap(s.page, s.press_page('Yes'))
        f.go(0.3)
        s.page('tap', s.page('js', s.press_page('Yes') + '.textContent.trim()'))
        s.see('0.3', w.right)
        until(lambda: 'db:migrate' not in s.page.text(), 'the question stays')
        time.sleep(0.8)
        f.page(s.page)
        f.hold(0.9)
        s.say('AI 做的图、PDF 和文档，直接打开', 'Open the charts, PDFs and documents it made')
        f.tap(s.page, s.press_page(w.title('plot')))
        f.go(0.3)
        s.page.enter(w.title('plot'))
        until(shown, 'no picture', 20)
        time.sleep(1)
        f.page(s.page)
        f.hold(1.5)
        s.say('打字、说话、发图片都行', 'Reply by typing, by voice, or with a picture')
        f.phone(0.6, 1.38, 610, -208)  # where the box for a message is
        f.go(0.5)
        text = t(L('换成深色背景，字再大一点', 'Use a dark background and larger letters'))
        step = 1 if s.zh else 4
        for i in range(step, len(text) + step, step):
            s.page.box(text[:i])
            time.sleep(0.05)
            f.page(s.page)
            f.go(0.07)
        f.go(0.35)
        f.tap(s.page, "document.querySelector('.send')")
        f.go(0.25)
        s.page('js', "document.querySelector('.send').click()")
        until(lambda: not s.page.box(), 'it is not sent', 20)
        time.sleep(1.2)
        f.page(s.page)
        f.hold(1.9)
        f.save(result, 1.5)


if __name__ == '__main__':
    globals()[sys.argv[1]](sys.argv[3], sys.argv[2])
