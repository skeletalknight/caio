// Draws a film at any moment: set(reel) once, then draw(seconds) for each frame. look(seconds) tells whether two frames are the same.
const WIDTH = 1040, HEIGHT = 650, SCALE = 1440 / WIDTH
const CELL = 8.43, LINE = 19, BAR = 28, PAD = 12 // of the terminal window
const $ = id => document.getElementById(id)
const ctx = $('window').getContext('2d')
let reel, place

const smooth = x => { x = Math.min(1, Math.max(0, x)); return x < 0.5 ? 4 * x ** 3 : 1 - (2 - 2 * x) ** 3 / 2 }
const spring = x => x >= 1 ? 1 : 1 - Math.exp(-6.5 * x) * Math.cos(7 * x) // arrives a little too far and comes back
const last = (list, t) => { let found; for (const e of list) { if (e[0] > t + 1e-6) break; found = e } return found }

function set(value) {
  reel = value
  const w = reel.columns * CELL + 2 * PAD, h = reel.rows * LINE + BAR + PAD
  place = { x: (WIDTH - w) / 2, y: 20, w, h }
  $('icon').src = reel.icon || ''
  if (reel.card) { document.querySelector('#card p').textContent = reel.card[0]; document.querySelector('#card small').textContent = reel.card[1]; logo() }
  return Promise.all([document.fonts.ready, ...Object.values(reel.images).map(src => { const i = new Image(); i.src = src; return i.decode() })]).then(() => true)
}

/** Where the camera looks: the middle of the picture and how close it is. Each move begins where the last one has got to. */
function camera(t) {
  let now = [WIDTH / 2, HEIGHT / 2, 1]
  const at = (from, move, t) => { const p = move[1] < 0.05 ? 1 : smooth((t - move[0]) / move[1]); return from.map((v, i) => i === 2 ? v * (move[4] / v) ** p : v + (move[i + 2] - v) * p) }
  reel.camera.forEach((move, i) => { if (move[0] <= t) now = at(now, move, Math.min(t, reel.camera[i + 1]?.[0] ?? t)) })
  return now
}

const boxes = { // lines as the directions they go in: up, right, down, left, with 2 for a thick one
  '─': [0, 1, 0, 1], '│': [1, 0, 1, 0], '┃': [2, 0, 2, 0], '━': [0, 2, 0, 2], '┌': [0, 1, 1, 0], '┐': [0, 0, 1, 1], '└': [1, 1, 0, 0], '┘': [1, 0, 0, 1], '├': [1, 1, 1, 0], '┤': [1, 0, 1, 1], '┬': [0, 1, 1, 1], '┴': [1, 1, 0, 1], '┼': [1, 1, 1, 1],
  '╭': [0, 1, 1, 0], '╮': [0, 0, 1, 1], '╰': [1, 1, 0, 0], '╯': [1, 0, 0, 1], '▔': [0, 1, 0, 1],
}
const blocks = { '█': [0, 0, 1, 1], '▀': [0, 0, 1, 0.5], '▄': [0, 0.5, 1, 0.5], '▌': [0, 0, 0.5, 1], '▐': [0.5, 0, 0.5, 1], '▎': [0, 0, 0.25, 1], '▏': [0, 0, 0.125, 1], '▍': [0, 0, 0.375, 1] }

function letters(x, y, text, style) {
  ctx.fillStyle = style.fg
  ctx.font = `${style.bold ? 'bold ' : ''}14px Menlo, "PingFang SC", "Apple Symbols", "Apple Braille"`
  ctx.globalAlpha = style.dim ? 0.6 : 1
  const plain = /^[\x20-\x7e]+$/
  if (plain.test(text)) { ctx.textAlign = 'left'; ctx.fillText(text, x, y + 13.6) } else {
    for (const ch of text) {
      const wide = /[\u1100-\u115f\u2e80-\u9fff\uac00-\ud7a3\uf900-\ufaff\ufe30-\ufe6f\uff00-\uff60\uffe0-\uffe6]/.test(ch), n = wide ? 2 : 1, room = n * CELL
      if (boxes[ch]) {
        const [u, r, d, l] = boxes[ch], cx = x + room / 2, cy = y + LINE / 2, thin = k => k === 2 ? 2 : 1
        if (u) ctx.fillRect(cx - thin(u) / 2, y, thin(u), LINE / 2 + 0.5)
        if (d) ctx.fillRect(cx - thin(d) / 2, cy, thin(d), LINE / 2)
        if (r) ctx.fillRect(cx, cy - thin(r) / 2, room / 2 + 0.1, thin(r))
        if (l) ctx.fillRect(x - 0.1, cy - thin(l) / 2, room / 2 + 0.2, thin(l))
      } else if (blocks[ch]) {
        const [bx, by, bw, bh] = blocks[ch]
        ctx.fillRect(x + bx * room, y + by * LINE, bw * room + 0.45, bh * LINE + 0.45)
      } else if (ch !== ' ' && ch !== '\u00a0') {
        ctx.textAlign = 'center'
        if (wide) ctx.font = ctx.font.replace('14px', '15.6px') // as large as its two cells
        ctx.fillText(ch, x + room / 2, y + (wide ? 14.2 : 13.6), room * 1.15)
        if (wide) ctx.font = ctx.font.replace('15.6px', '14px')
      }
      x += room
    }
  }
  if (style.line) ctx.fillRect(x, y + 16, text.length * CELL, 1)
  ctx.globalAlpha = 1
}

function terminal(t) {
  const { x, y, w, h } = place, open = last(reel.open, t), p = open ? smooth((t - open[0]) / 0.3) : 1
  const shown = open ? (open[1] ? p : 1 - p) : 1
  $('window').style.opacity = shown
  if (!shown) return
  ctx.save()
  ctx.translate(x + w / 2, y + h / 2), ctx.scale(0.94 + 0.06 * shown, 0.94 + 0.06 * shown), ctx.translate(-x - w / 2, -y - h / 2)
  ctx.beginPath(), ctx.roundRect(x, y, w, h, 11)
  ctx.shadowColor = '#0009', ctx.shadowBlur = 50 * ctx.getTransform().a, ctx.shadowOffsetY = 18 * ctx.getTransform().a
  ctx.fillStyle = reel.back, ctx.fill()
  ctx.shadowColor = 'transparent'
  ctx.strokeStyle = '#ffffff30', ctx.lineWidth = 1, ctx.stroke()
  ctx.clip()
  for (const [i, c] of ['#ff5f57', '#febc2e', '#28c840'].entries()) { ctx.beginPath(), ctx.arc(x + 20 + 19 * i, y + 15, 5.8, 0, 7), ctx.fillStyle = c, ctx.fill() }
  const show = last(reel.show, t)
  if (show) {
    const left = x + PAD, top = y + BAR, [, screen, cx, cy] = show
    reel.screens[screen].forEach((row, n) => {
      for (const [at, text, style] of reel.lines[row]) if (reel.styles[style].bg) {
        ctx.fillStyle = reel.styles[style].bg
        const size = reel.widths[text] ?? text.length
        ctx.fillRect(left + at * CELL, top + n * LINE, size * CELL + 0.45, LINE + 0.45)
      }
    })
    reel.screens[screen].forEach((row, n) => { for (const [at, text, style] of reel.lines[row]) if (text.trim()) letters(left + at * CELL, top + n * LINE, text, reel.styles[style]) })
    if (cx >= 0) ctx.fillStyle = '#e8eaf0', ctx.fillRect(left + cx * CELL, top + cy * LINE + 1, 2, LINE - 2)
    // A light leaves the rest in the dark.
    const light = last(reel.lights, t)
    if (light && t < light[0] + light[1]) {
      const k = Math.min(smooth((t - light[0]) / 0.18), light[6] ? 1 : smooth((light[0] + light[1] - t) / 0.18)), [, , lx, ly, lw, lh] = light
      ctx.beginPath(), ctx.rect(x, y, w, h), ctx.roundRect(left + lx * CELL - 5, top + ly * LINE - 3, lw * CELL + 10, lh * LINE + 6, 7)
      ctx.fillStyle = `rgba(8, 9, 12, ${0.66 * k})`, ctx.fill('evenodd')
      ctx.beginPath(), ctx.roundRect(left + lx * CELL - 5, top + ly * LINE - 3, lw * CELL + 10, lh * LINE + 6, 7), ctx.strokeStyle = `rgba(255, 255, 255, ${0.5 * k})`, ctx.lineWidth = 1.2, ctx.stroke()
    }
  }
  if (last(reel.phone, t)) ctx.fillStyle = `rgba(11, 13, 18, ${0.5 * smooth((t - reel.phone[0][0]) / 0.5)})`, ctx.fillRect(x, y, w, h) // the phone is what matters now
  ctx.restore()
}

function draw(t) {
  const [cx, cy, zoom] = camera(t)
  ctx.setTransform(1, 0, 0, 1, 0, 0), ctx.clearRect(0, 0, WIDTH * SCALE, HEIGHT * SCALE)
  ctx.setTransform(SCALE * zoom, 0, 0, SCALE * zoom, SCALE * (WIDTH / 2 - cx * zoom), SCALE * (HEIGHT / 2 - cy * zoom))
  terminal(t)
  // Close to it, the window would lie below the caption: it fades out there.
  const bottom = zoom > 1 ? Math.min(1, (zoom - 1) * 16) : 0
  if (bottom) {
    ctx.setTransform(SCALE, 0, 0, SCALE, 0, 0), ctx.globalCompositeOperation = 'destination-out'
    const g = ctx.createLinearGradient(0, HEIGHT - 84, 0, HEIGHT - 54)
    g.addColorStop(0, 'rgba(0,0,0,0)'), g.addColorStop(1, `rgba(0,0,0,${bottom})`), ctx.fillStyle = g, ctx.fillRect(0, HEIGHT - 84, WIDTH, 84)
    ctx.globalCompositeOperation = 'source-over'
  }
  const said = last(reel.captions, t)
  $('caption').textContent = said?.[1] || ''
  $('caption').style.opacity = said ? said[0] ? smooth((t - said[0]) / 0.22) : 1 : 0
  const key = last(reel.keys, t), since = key ? t - key[0] : 9
  $('keys').replaceChildren(...(key && since < key[2] ? key[1].map(k => Object.assign(document.createElement('kbd'), { textContent: k })) : []))
  $('keys').style.transform = `scale(${since < 0.14 ? 0.9 + 0.1 * smooth(since / 0.14) : 1})`
  $('keys').style.opacity = key ? smooth((key[2] - since) / 0.15) : 0
  const title = last(reel.titles, t), u = title ? t - title[0] : 99
  $('title').textContent = title?.[2] || ''
  $('title').style.opacity = title ? Math.min(smooth(u / 0.25), smooth((title[1] - u) / 0.2)) : 0
  phone(t)
  const card = reel.card && last(reel.cards, t), k = card ? smooth((t - card[0]) / 0.3) : 0
  $('card').style.opacity = card?.[1] ? k : card ? 1 - k : 0
  $('card').style.display = card && (card[1] || k < 1) ? '' : 'none'
}

function phone(t) {
  const move = last(reel.phone, t), el = $('phone')
  el.style.display = move ? '' : 'none'
  if (!move) return
  const i = reel.phone.indexOf(move), from = i ? reel.phone[i - 1].slice(2) : [move[2] * 0.94, WIDTH + 30, move[4] + 30], p = spring((t - move[0]) / move[1])
  const [scale, x, y] = from.map((v, n) => v + (move[n + 2] - v) * p)
  el.style.transform = `translate(${x}px, ${y}px) scale(${scale})`
  const at = last(reel.pages, t), n = reel.pages.indexOf(at), fade = smooth((t - at[0]) / 0.16)
  $('page').src = reel.images[(reel.pages[n - 1] || at)[1]], $('next').src = reel.images[at[1]], $('next').style.opacity = fade
  const note = last(reel.banners, t), b = note ? t - note[0] : 99, seen = note && b < note[1]
  $('banner').style.display = seen ? '' : 'none'
  if (seen) {
    $('banner').style.transform = `translateY(${-90 * (1 - Math.min(spring(b / 0.45), smooth((note[1] - b) / 0.2)))}px)`
    $('banner').querySelector('b').textContent = note[2], $('banner').querySelector('span > span').textContent = note[3]
  }
  const tap = last(reel.taps, t), f = tap ? t - tap[0] : 9
  $('finger').style.display = f < 0.42 ? '' : 'none'
  if (f < 0.42) Object.assign($('finger').style, { left: tap[1] + 'px', top: tap[2] + 'px', transform: `scale(${1.5 - 0.6 * smooth(f / 0.2)})`, opacity: f < 0.24 ? 1 : 1 - (f - 0.24) / 0.18 })
}

function logo() {
  const c = $('logo').getContext('2d'), from = [[215, 135, 95], [135, 215, 175], [135, 175, 255]]
  const pixels = reel.logo
  pixels.forEach((row, y) => [...row].forEach((on, x) => {
    if (on !== '#') return
    const k = x / 28 * 2, i = Math.min(1, Math.floor(k)), mix = from[i].map((v, n) => v + (from[i + 1][n] - v) * (k - i))
    c.fillStyle = `rgb(${mix.map(Math.round)})`, c.fillRect(x * 32, y * 32, 32, 32)
  }))
}

/** A name for what a moment looks like. Frames with the same name are drawn once. */
function look(t) {
  const since = (list, seconds) => { const e = last(list, t); return !e ? -1 : t - e[0] < seconds ? t.toFixed(3) : e[0] }
  const key = last(reel.keys, t), light = last(reel.lights, t), move = last(reel.phone, t), note = last(reel.banners, t), ends = (e, n) => !e ? -1 : t > e[0] + e[n] ? 'over' : t < e[0] + 0.5 || t > e[0] + e[n] - 0.25 ? t.toFixed(3) : e[0]
  return JSON.stringify([last(reel.show, t), camera(t).map(v => v.toFixed(4)), since(reel.captions, 0.22), ends(key, 2), ends(light, 1), ends(last(reel.titles, t), 1), since(reel.open, 0.3), !move ? -1 : t - move[0] < move[1] ? t.toFixed(3) : move[0], since(reel.pages, 0.16), ends(note, 1), since(reel.taps, 0.42), since(reel.cards, 0.3)])
}
