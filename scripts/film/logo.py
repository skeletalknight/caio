"""Draws the name of the program as an SVG, in the pixels of internal/ui/logo.go. As when caio opens, a light runs over the
letters and the dot of the i falls into place. The name is there from the first moment, because some programs show no more."""

import math
import re

from film import ROOT

# The same colours as in internal/ui/style.go, for dark and for light surroundings.
COLOURS = {'dark': [(0xd7, 0x87, 0x5f), (0x87, 0xd7, 0xaf), (0x87, 0xaf, 0xff)], 'light': [(0xc0, 0x68, 0x40), (0x3a, 0xa0, 0x70), (0x4a, 0x72, 0xd0)]}
WIDE, HIGH, SKY = 29, 8, 3  # pixels of the name, and empty ones above, through which the dot falls


def pixels():
    return re.findall(r'^\t"([.#]{29})",$', open(f'{ROOT}/internal/ui/logo.go').read(), re.M)


def colour(x, stops):
    at = x / (WIDE - 1) * 2
    i = min(1, int(at))
    return tuple(round(a + (b - a) * (at - i)) for a, b in zip(stops[i], stops[i + 1]))


def draw(path, theme, size=10):
    rows, stops, flash = pixels(), COLOURS[theme], (255, 255, 255) if theme == 'dark' else (24, 26, 32)
    columns, styles = [], []
    for x in range(WIDE):
        runs = [m for m in re.finditer('#+', ''.join(row[x] for row in rows)) if m.start() or m.end() > 1]
        bars = ''.join(f'<rect x="{x * size}" y="{(SKY + m.start()) * size}" width="{size + .5}" height="{len(m.group()) * size}"/>' for m in runs)
        if bars:
            r, g, b = colour(x, stops)
            columns.append(f'<g fill="#{r:02x}{g:02x}{b:02x}" style="--d:{400 + x * 18}ms">{bars}</g>')
    dot = [x for x in range(WIDE) if rows[0][x] == '#']
    drop = ''.join(f'<rect x="{x * size}" y="{SKY * size}" width="{size + .5}" height="{size}" fill="#{"%02x%02x%02x" % colour(x, stops)}"/>' for x in dot)
    white = 'rgb(%d %d %d)' % flash
    with open(path, 'w') as f:
        f.write(f'''<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 {WIDE * size} {(HIGH + SKY) * size}" width="{WIDE * size}" height="{(HIGH + SKY) * size}" role="img" aria-label="caio">
<style>
g g {{ animation: light .5s ease-out var(--d) }}
.dot {{ animation: hop .9s .75s }}
@keyframes light {{ 35% {{ fill: {white} }} }}
@keyframes hop {{ 0%, 50%, 74%, 100% {{ transform: none }} 0% {{ animation-timing-function: cubic-bezier(.2, .7, .5, 1) }} 26% {{ transform: translateY(-{SKY * size - 4}px); animation-timing-function: cubic-bezier(.5, 0, .9, .6) }} 50% {{ animation-timing-function: ease-out }} 62% {{ transform: translateY(-{size // 2}px); animation-timing-function: ease-in }} }}
@media (prefers-reduced-motion: reduce) {{ g g, .dot {{ animation: none }} }}
</style>
<g shape-rendering="crispEdges">{''.join(columns)}</g>
<g class="dot" shape-rendering="crispEdges">{drop}</g>
</svg>
''')
