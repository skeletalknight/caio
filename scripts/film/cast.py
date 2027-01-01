"""The sessions in the films: a small shop, its API, a thesis, and a server that trains models. All of it is made up."""

import json
import os
import re
import sys
import time

import records
from film import ROOT

sys.path.insert(0, ROOT + '/tests')
from phone import Browser  # noqa: E402
from world import CAIO, World, stub, until  # noqa: E402

HERE = os.path.dirname(os.path.abspath(__file__))
ID = '{:08x}-0000-4000-8000-000000000000'.format
L = lambda zh, en: {'zh': zh, 'en': en}

# name: CLI, directory, age in seconds, title, what was said
SESSIONS = {
    'login': ('claude', 'code/shop', 400, L('修复登录页在 Safari 下的闪烁', 'Fix the login page flicker'), [
        ['user', L('登录页在 Safari 里会闪一下，找出原因并修好', 'The login page flickers in Safari. Find out why and fix it')],
        ['tool', 'Read', 'src/Login.css', L('读了 64 行', 'Read 64 lines')],
        ['say', L('Safari 在 `backdrop-filter` 变化时会重绘整层，所以闪一下。改成只对 `opacity` 做动画。', 'Safari repaints the whole layer when `backdrop-filter` changes. I animate only `opacity` instead.')],
        ['edit', 'src/Login.css', [' .card {', '-  transition: backdrop-filter .3s;', '+  transition: opacity .3s;', '+  will-change: opacity;', ' }']]]),
    'paging': ('codex', 'code/api', 500, L('给导出接口加分页', 'Add paging to the export API'), [
        ['user', L('给 /export 加上分页，默认每页 100 条', 'Add paging to /export, 100 rows a page by default')],
        ['say', L('先看现有的查询，再加 `page` 和 `size` 两个参数。', 'I look at the query first, then add `page` and `size`.')],
        ['edit', 'src/export.ts', ['-const rows = await db.orders.all()', '+const rows = await db.orders', '+  .orderBy("created_at")', '+  .limit(size).offset((page - 1) * size)']],
        ['tool', 'Ran', 'npm test -- export', L('18 项通过', '18 passed')]]),
    'plot': ('agy', 'Documents/thesis', 900, L('画消融实验的对比图', 'Plot the ablation study'), [
        ['user', L('用 results.csv 画消融实验的对比图', 'Plot the ablation study from results.csv')],
        ['tool', 'Explored', 'results.csv', ''],
        ['tool', 'Ran', 'python3 plot.py', '']]),
    'memory': ('claude', 'train', 700, L('训练脚本显存溢出', 'Training runs out of memory'), [
        ['user', L('训练到第 3 轮就显存溢出，查一下', 'Training runs out of memory in epoch 3')],
        ['tool', 'Read', 'train.py', L('读了 212 行', 'Read 212 lines')],
        ['say', L('验证时没有关掉梯度，计算图一直留在显存里。加上 `torch.no_grad()` 就好。', 'Validation keeps its gradients, so every graph stays in memory. It needs `torch.no_grad()`.')],
        ['edit', 'train.py', [' for batch in valid:', '-    loss = model(batch)', '+    with torch.no_grad():', '+        loss = model(batch)']]]),
    'cent': ('codex', 'code/shop', 3 * 86400, L('购物车合计偶尔差一分钱', 'Cart total is off by a cent'), [
        ['user', L('购物车的合计偶尔会差一分钱', 'The total of the cart is sometimes off by a cent')],
        ['say', L('是浮点误差：`0.1 + 0.2` 不等于 `0.3`。金额改成按分保存。', 'A rounding error: `0.1 + 0.2` is not `0.3`. I store cents now.')],
        ['edit', 'src/cart.ts', ['-const total = sum(items.map(i => i.price * i.count))', '+const total = sum(items.map(i => i.cents * i.count)) / 100']],
        ['tool', 'Ran', 'npm test -- cart', L('24 项通过', '24 passed')]]),
    'excel': ('claude', 'code/api', 5 * 86400, L('导出的表格数字不对', 'Numbers differ in the export'), [
        ['user', L('导出的表格里，小数和网页上的不一样', 'The decimals in the export differ from the page')],
        ['say', L('两边的舍入规则不同，导出时浮点数又多算了一次。', 'The export did its own rounding, a second time.')]]),
    'rates': ('agy', 'train', 8 * 86400, L('比较三种学习率', 'Compare three learning rates'), [
        ['user', L('比较 1e-3、3e-4、1e-4 三种学习率', 'Compare the learning rates 1e-3, 3e-4 and 1e-4')],
        ['say', L('3e-4 最稳。1e-3 在半精度浮点下第 2 轮就发散了。', '3e-4 is the best. 1e-3 diverges from rounding in epoch 2.')]]),
    'react': ('claude', 'code/shop', 2 * 86400, L('升级到 React 20', 'Upgrade to React 20'), []),
    'webp': ('agy', 'code/shop', 4 * 86400, L('首页图片换成 WebP', 'Convert the home page to WebP'), []),
    'perm': ('codex', 'code/api', 6 * 86400, L('重构权限检查', 'Refactor the permission checks'), []),
    'clean': ('codex', 'train', 86400, L('把数据清洗改成并行', 'Clean the data in parallel'), []),
    'refs': ('agy', 'Documents/thesis', 3 * 86400, L('检查参考文献格式', 'Check the references'), []),
    'three': ('claude', 'Documents/thesis', 7 * 86400, L('第三章开头改得更短', 'A shorter start for chapter 3'), []),
    'clip': ('claude', 'scratch', 90000, L('ffmpeg 怎么截一段视频', 'Cut a video with ffmpeg'), []),
    'zip': ('codex', 'scratch', 2 * 86400, L('tar 和 zip 有什么区别', 'tar or zip?'), []),
    'dns': ('agy', 'scratch', 8 * 86400, L('DNS 缓存怎么清', 'How to clear the DNS cache'), []),
}
SERVER = {'memory', 'rates', 'clean'}


def told(value, language):
    """The same thing in one language."""
    if isinstance(value, dict):
        return told(value[language], language) if set(value) == {'zh', 'en'} else {k: told(v, language) for k, v in value.items()}
    return [told(v, language) for v in value] if isinstance(value, (list, tuple)) else value


class Cast(World):
    """A laptop, and a server called gpu."""

    def __init__(self, name, language, columns=114, rows=28, machines=('gpu',)):
        # As long as /Users/yourname, which takes its place in the pictures.
        super().__init__(name, others=('gpu',), config={'language': language}, width=columns, home=f'/private/tmp/{name[0]}{language[0]}')
        stub(f'{self.home}/bin/caio', f'exec {CAIO} "$@"')
        self.language, self.rows, self.ids = language, rows, {}
        for far in (False, 'gpu'):
            home = self.at(far)
            self.settings(far, language=language, commands={c: f'{home}/bin/{c}' for c in records.CLIS}, **({} if far else {'name': 'laptop', 'machines': list(machines)}))
            for cli in records.CLIS:
                stub(f'{home}/bin/{cli}', f'exec {sys.executable} {HERE}/actor.py {cli} "$@"')
            for d in ('film', '.codex', '.gemini/antigravity-cli', '.claude/sessions'):
                os.makedirs(f'{home}/{d}', exist_ok=True)
        for n, (name, (cli, where, age, title, blocks)) in enumerate(SESSIONS.items(), 1):
            self.ids[name] = sid = ID(0x1a2b3c00 + n)
            home = self.at(self.machine(name))
            cwd = f'{home}/{where}'
            os.makedirs(cwd + ('/.git' if where not in ('scratch', 'Documents/thesis') else ''), exist_ok=True)
            title, blocks = self.told(title), self.told(blocks) or [['user', self.told(title)], ['say', self.told(L('好了。', 'Done.'))]]
            records.write(home, cli, sid, cwd, blocks, age)
            records.enter(home, cli, sid, cwd, title, age)
            self.script(name, title=title, blocks=blocks, head=False)
            if cli == 'claude':
                os.utime(records.path(home, cli, sid, cwd), (os.stat(home).st_mtime - age,) * 2)

    def told(self, value):
        return told(value, self.language)

    def machine(self, name):
        return 'gpu' if name in SERVER else False

    def title(self, name):
        return self.told(SESSIONS[name][3])

    def script(self, name, **more):
        """What the actor of a session knows, and what it will answer."""
        file = f'{self.at(self.machine(name))}/film/{self.ids.get(name, name)}.json'
        part = json.load(open(file)) if os.path.exists(file) else {'language': self.language}
        with open(file, 'w') as f:
            json.dump({**part, **self.told(more)}, f, ensure_ascii=False)

    def cue(self, name, *steps, sid=None):
        """Lets a session go on."""
        self.tell_json(f'{self.at(self.machine(name))}/ctl/{sid or self.ids[name]}', self.told(steps))

    @staticmethod
    def tell_json(path, steps):
        with open(path + '.new', 'w') as f:
            json.dump(steps, f, ensure_ascii=False)
        os.rename(path + '.new', path)
        until(lambda: not os.path.exists(path), f'{path} was not carried out')

    def begin(self, *running):
        """Opens the window with these sessions in it, and opens it again: it greets with its name then."""
        self.start(colours='fg=#d4d7de,bg=#16181d')
        self.resize(self.width, self.rows)
        until(lambda: '@gpu' in self.left(), 'the server does not appear', 25)
        for name in running:
            self.enter(name)
        if running:
            self.leave()
            self.again()
            self.key('Home')

    def leave(self):
        """Closes the window. The sessions go on."""
        if self.focus() != 'list':
            self.key('M-l')
        self.key('q')
        until(lambda: 'caio-ended' in '\n'.join(self.screen()), 'the window does not close')

    def again(self):
        self.tmux('send-keys', '-t', '=t:', f'clear; {CAIO}; echo caio-ended', 'Enter')
        self.ready()

    def ready(self):
        until(lambda: '@gpu' in self.left() and not re.search('正在|Connecting|Reading', self.left()), 'the window does not open again', 25)

    def enter(self, name):
        """Opens a session the quick way, before the film begins."""
        self.key('M-/')
        self.type(self.title(name))
        self.key('Enter')
        until(lambda: self.title(name)[:8] in self.status(), f'{name} was not opened', 20)

    def chart(self):
        """The picture that agy has made."""
        t = self.told({'head': L('去掉一个部分，准确率下降多少', 'Accuracy lost without one part'), 'unit': L('百分点 · 示例数据', 'percentage points · example data'), 'rows': [[L('对比损失', 'Contrastive loss'), 4.1], [L('数据增强', 'Augmentation'), 2.6], [L('学习率预热', 'Warm-up'), 0.7]]})
        bars = ''.join(f'<text x="196" y="{150 + 84 * i}" text-anchor="end" fill="#3a3c42">{name}</text><path d="M212 {126 + 84 * i} h{90 * n - 5} a5 5 0 0 1 5 5 v26 a5 5 0 0 1 -5 5 h-{90 * n - 5} z" fill="#2a78d6"/><text x="{224 + 90 * n}" y="{151 + 84 * i}" fill="#1b1c1f" font-weight="600">{n}</text>' for i, (name, n) in enumerate(t['rows']))
        with open(f'{self.home}/chart.html', 'w') as f:
            f.write(f'<!doctype html><meta charset="utf-8"><body style="margin:0;background:#fff"><svg width="700" height="380" font-family="-apple-system, PingFang SC, sans-serif" font-size="21"><text x="30" y="48" font-size="25" font-weight="600" fill="#1b1c1f">{t["head"]}</text><text x="30" y="80" font-size="17" fill="#6b6d74">{t["unit"]}</text><path d="M211 112 v236" stroke="#c9cad0" stroke-width="2"/>{bars}</svg>')
        b = Browser(self, 'chart.example', 1, 'chart')
        b('size', [700, 380])
        b('open', f'file://{self.home}/chart.html')
        time.sleep(0.4)
        os.makedirs(f'{self.home}/Documents/thesis/figures', exist_ok=True)
        b('shot', f'{self.home}/Documents/thesis/figures/ablation.png')
        b.close()
