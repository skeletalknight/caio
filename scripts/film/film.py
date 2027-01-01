"""Records caio in a made-up home directory, step by step, as a reel that stage.js draws.

A film has its own time. hold() shows what is on the screen now for so many seconds; whatever takes longer in between, such as a
connection, is not in the film.
"""

import base64
import json
import os
import re
import subprocess
import sys
import time
import unicodedata

ROOT = os.path.dirname(os.path.dirname(os.path.dirname(os.path.abspath(__file__))))
sys.path.insert(0, ROOT + '/tests')
from phone import Browser  # noqa: E402

FORE, BACK = '#d4d7de', '#16181d'
ANSI = ['#1c1e24', '#e0636b', '#7fc98a', '#e3c069', '#4f8ef7', '#c07be0', '#52b9c9', '#c3c7d0', '#717887', '#f07f86', '#98dba1', '#f2d58a', '#7db0ff', '#d79bf0', '#7fd3df', '#ffffff']
CELL, LINE, BAR, PAD, WIDTH, HEIGHT = 8.43, 19, 28, 12, 1040, 650  # as in stage.js


def colour(n):
    if n < 16:
        return ANSI[n]
    if n < 232:
        return '#%02x%02x%02x' % tuple(0 if v == 0 else 55 + 40 * v for v in ((n - 16) // 36, (n - 16) // 6 % 6, (n - 16) % 6))
    return '#%02x%02x%02x' % ((8 + 10 * (n - 232),) * 3)


def cells(c):
    return 2 if unicodedata.east_asian_width(c) in 'WF' else 0 if unicodedata.combining(c) else 1


class Film:
    def __init__(self, world, columns=114, rows=28):
        self.world, self.columns, self.rows, self.now, self.saved = world, columns, rows, 0.0, {}
        self.reel = {'columns': columns, 'rows': rows, 'back': BACK, 'images': {}, 'lines': [], 'styles': [], 'screens': [], 'widths': {}, **{k: [] for k in ('show', 'camera', 'captions', 'keys', 'lights', 'open', 'phone', 'pages', 'banners', 'taps', 'cards', 'titles')}}

    def number(self, kind, value):
        """The place of a value in a list without repetitions."""
        known = self.saved.setdefault(kind, {})
        key = json.dumps(value)
        if key not in known:
            known[key] = len(self.reel[kind])
            self.reel[kind].append(value)
        return known[key]

    def line(self, text, style):
        """Divides a line into runs of the same style. The style goes on in the next line."""
        out, x = [], 0

        def put(c):
            front, back = style.get('fg', FORE), style.get('bg')
            if style.get(7):
                front, back = back or BACK, front
            look = self.number('styles', {'fg': front, **({'bg': back} if back else {}), **({'bold': 1} if style.get(1) else {}), **({'dim': 1} if style.get(2) else {}), **({'line': 1} if style.get(4) else {})})
            if out and out[-1][2] == look:
                out[-1][1] += c
            else:
                out.append([x, c, look])
        for m in re.finditer(r'\x1b\[([0-9;:]*)m|\x1b\]8;[^\x1b\x07]*(?:\x1b\\|\x07)|\x1b[()]B|\x0f|(.)', text):
            if m.group(2):
                put(m.group(2))
                x += cells(m.group(2))
            elif m.group(1) is not None:
                p, i = [int(v or 0) for v in re.split('[;:]', m.group(1))], 0
                while i < len(p):
                    n = p[i]
                    if n == 0:
                        style.clear()
                    elif n in (1, 2, 4, 7):
                        style[n] = True
                    elif n == 22:
                        style.pop(1, 0), style.pop(2, 0)
                    elif n in (24, 27):
                        style.pop(n - 20, 0)
                    elif n in (38, 48):
                        rgb = p[i + 1] == 2
                        style['fg' if n == 38 else 'bg'] = '#%02x%02x%02x' % tuple(p[i + 2:i + 5]) if rgb else colour(p[i + 2])
                        i += 4 if rgb else 2
                    elif n in (39, 49):
                        style.pop('fg' if n == 39 else 'bg', 0)
                    elif 30 <= n <= 37 or 90 <= n <= 97:
                        style['fg'] = ANSI[n - 30 if n < 40 else n - 82]
                    i += 1
        for _, run, _ in out:
            size = sum(map(cells, run))
            if size != len(run):
                self.reel['widths'][run] = size
        return out

    def hold(self, seconds):
        """Shows what is on the screen now."""
        text, style = self.world.tmux('capture-pane', '-e', '-p', '-N', '-t', '=t:').replace(self.world.home, '/Users/yourname'), {}
        rows = [self.number('lines', self.line(line, style)) for line in text.split('\n')]
        rows += [self.number('lines', [])] * (self.rows - len(rows))
        x, y, on = self.world.tmux('display', '-p', '-t', '=t:', '#{cursor_x} #{cursor_y} #{cursor_flag}').split()
        self.show = [self.number('screens', rows), int(x) if on == '1' else -1, int(y)]
        if not self.reel['show'] or self.reel['show'][-1][1:] != self.show:
            self.reel['show'].append([round(self.now, 3), *self.show])
        self.go(seconds)

    def go(self, seconds):
        """Lets the film go on with the picture it has."""
        self.now += seconds

    def say(self, text):
        self.reel['captions'].append([round(self.now, 3), text])

    def keys(self, *names, seconds=0.9):
        """Shows which keys are pressed."""
        self.reel['keys'].append([round(self.now, 3), names, seconds])

    def press(self, tmux_key, *names, after=0.0, seconds=0.9):
        self.keys(*names, seconds=seconds)
        self.go(after)
        self.world.key(tmux_key)

    def type(self, text, each=0.07, step=1):
        for i in range(0, len(text), step):
            self.world.tmux('send-keys', '-t', '=t:', '-l', text[i:i + step])
            time.sleep(0.12)
            self.hold(each)

    def point(self, column, row):
        """Where a cell lies in the picture."""
        w, h = self.columns * CELL + 2 * PAD, self.rows * LINE + BAR + PAD
        return (WIDTH - w) / 2 + PAD + column * CELL, 20 + BAR + row * LINE

    def near(self, column, row, zoom, seconds=0.65, place=(0.5, 0.45)):
        """Moves the camera, so that a cell gets to this place in the picture."""
        x, y = self.point(column, row)
        self.reel['camera'].append([round(self.now, 3), seconds, x + (0.5 - place[0]) * WIDTH / zoom, y + (0.5 - place[1]) * HEIGHT / zoom, zoom])

    def far(self, seconds=0.55):
        self.reel['camera'].append([round(self.now, 3), seconds, WIDTH / 2, HEIGHT / 2, 1])

    def find(self, text, where=(0, 999), nth=0):
        """The cell where a text begins, looking at columns from and to."""
        hits = []
        for y, line in enumerate(self.world.screen()):
            for m in re.finditer(re.escape(text), line):
                x = sum(map(cells, line[:m.start()]))
                if where[0] <= x < where[1]:
                    hits.append((x, y))
        assert hits, f'{text!r} is not on the screen:\n' + '\n'.join(self.world.screen())
        return hits[nth]

    def light(self, seconds, x, y, w, h, follows=False):
        """Leaves the rest in the dark. follows: another one has just been there."""
        self.reel['lights'].append([round(self.now, 3), seconds, x, y, w, h, follows])

    def window(self, there):
        self.reel['open'].append([round(self.now, 3), there])

    def title(self, text, seconds):
        """Shows some words in the middle, while there is no window."""
        self.reel['titles'].append([round(self.now, 3), seconds, text])

    def card(self, there):
        self.reel['cards'].append([round(self.now, 3), there])

    def aside(self, seconds=0.7):
        """Makes room for the phone on the right side."""
        self.reel['camera'].append([round(self.now, 3), seconds, WIDTH / 2 + 60, HEIGHT / 2, 0.96])

    def phone(self, seconds, scale, x, y=0):
        """Moves the phone: its upper left corner, and its size."""
        self.reel['phone'].append([round(self.now, 3), seconds, scale, x, y])

    def page(self, browser):
        """Shows what is on the phone now."""
        path = f'{self.world.home}/page{len(self.reel["images"])}.png'
        browser('shot', path)
        with open(path, 'rb') as f:
            picture = base64.b64encode(f.read()).decode()
        name = str(len(self.reel['images']))
        self.reel['images'][name] = 'data:image/png;base64,' + picture
        self.reel['pages'].append([round(self.now, 3), name])

    def banner(self, seconds, title, text):
        self.reel['banners'].append([round(self.now, 3), seconds, title, text])

    def tap(self, browser, expression):
        """Shows a finger on an element of the page, given as JavaScript."""
        x, y = browser('js', f'(() => {{ const r = ({expression}).getBoundingClientRect(); return [r.x + r.width / 2, r.y + r.height / 2] }})()')
        self.reel['taps'].append([round(self.now, 3), x * 268 / 390, 34 + y * 268 / 390])

    def save(self, result, still=0.0, quality=46, card=None):
        logo = re.findall(r'^\t"([.#]{29})",$', open(f'{ROOT}/internal/ui/logo.go').read(), re.M)
        with open(f'{ROOT}/internal/web/app/icon-180.png', 'rb') as f:
            icon = 'data:image/png;base64,' + base64.b64encode(f.read()).decode()
        reel = f'{self.world.home}/reel.json'
        with open(reel, 'w') as f:
            json.dump({**self.reel, 'length': round(self.now, 3), 'logo': logo, 'icon': icon, 'card': card}, f, ensure_ascii=False)
        if os.environ.get('REELS'):  # to draw it again without recording it again
            os.makedirs(os.environ['REELS'], exist_ok=True)
            with open(reel) as f, open(f'{os.environ["REELS"]}/{os.path.basename(result)}.json', 'w') as g:
                g.write(f.read())
        subprocess.run(['node', f'{ROOT}/scripts/film/render.mjs', reel, result, str(still), str(quality)], check=True, env={**os.environ, 'CHROME': Browser.CHROME})
