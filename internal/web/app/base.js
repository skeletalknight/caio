// Small helpers without any knowledge of caio.

export const zh = /^zh/i.test(navigator.language || 'zh')
export const t = (chinese, english) => zh ? chinese : english

/** Creates an element. Properties that begin with "on" are listeners, "class" and "data" are what they say. */
export function h(tag, props, ...children) {
  const el = document.createElement(tag)
  for (const [k, v] of Object.entries(props || {})) {
    if (v === undefined || v === null || v === false) continue
    if (k === 'class') el.className = v
    else if (k === 'data') Object.assign(el.dataset, v)
    else if (k.startsWith('on')) el.addEventListener(k.slice(2), v)
    else if (k in el && typeof v !== 'string') el[k] = v
    else el.setAttribute(k, v === true ? '' : v)
  }
  el.append(...children.flat(3).filter(c => c !== undefined && c !== null && c !== false && c !== ''))
  return el
}

/** Replaces the content of an element. What is false or undefined is left out. */
export const fill = (el, ...children) => el.replaceChildren(...children.flat(3).filter(c => c !== undefined && c !== null && c !== false && c !== ''))

const shapes = {
  back: 'M15 5l-7 7 7 7',
  plus: 'M12 5v14M5 12h14',
  gear: 'M4 7h10M18 7h2M4 17h2M10 17h10M14 4.5v5M6 14.5v5',
  send: 'M12 19V6M6 11.5L12 5.5l6 6',
  stop: 'M8 8h8v8H8z',
  more: 'M5 12h.01M12 12h.01M19 12h.01',
  search: 'M11 18a7 7 0 100-14 7 7 0 000 14zM20 20l-4-4',
  screen: 'M4 5h16v14H4zM8 10l3 2.5L8 15M13 15h4',
  close: 'M6 6l12 12M18 6L6 18',
  chevron: 'M9 6l6 6-6 6',
  down: 'M12 5v13M6 12.5l6 6 6-6',
  mic: 'M12 3.5a3 3 0 013 3V11a3 3 0 01-6 0V6.5a3 3 0 013-3zM6 11a6 6 0 0012 0M12 17v3.5',
  check: 'M5 12.5l4.5 4.5L19 7.5',
  clip: 'M19 11.5l-7.2 7.2a4.6 4.6 0 01-6.5-6.5l7.6-7.6a3.1 3.1 0 014.4 4.4l-7.5 7.5a1.5 1.5 0 01-2.2-2.2l6.7-6.6',
  file: 'M7 3.5h7l4 4v13H7zM13.5 3.5V8H18',
  share: 'M12 15V4M8 7.5l4-4 4 4M7.5 11H5.5v9.5h13V11h-2',
}

export function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg')
  svg.setAttribute('viewBox', '0 0 24 24')
  svg.setAttribute('aria-hidden', 'true')
  const path = document.createElementNS('http://www.w3.org/2000/svg', 'path')
  path.setAttribute('d', shapes[name])
  svg.append(path)
  return svg
}

// The way binary data travels in JSON.
export const bytes = text => Uint8Array.from(atob(text.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0))
/** The same in the usual alphabet, for data of any size. */
export const plain64 = data => {
  const b = new Uint8Array(data)
  let s = ''
  for (let i = 0; i < b.length; i += 32768) s += String.fromCharCode(...b.subarray(i, i + 32768))
  return btoa(s)
}
export const base64 = data => btoa(String.fromCharCode(...new Uint8Array(data))).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')

const pixels = ['..................##.........', '.............................', '.#####....######..##...#####.', '##...##..##...##..##..##...##', '##.......##...##..##..##...##', '##.......##...##..##..##...##', '##...##..##...##..##..##...##', '.#####....######..##...#####.']

/** The name of the program, as the terminal shows it. */
export function logo() {
  const ns = 'http://www.w3.org/2000/svg'
  const svg = document.createElementNS(ns, 'svg')
  svg.setAttribute('viewBox', '0 0 29 8')
  svg.setAttribute('class', 'logo')
  svg.setAttribute('role', 'img')
  svg.setAttribute('aria-label', 'caio')
  const stops = [[215, 135, 95], [135, 215, 175], [135, 175, 255]]
  pixels.forEach((row, y) => [...row].forEach((c, x) => {
    if (c !== '#') return
    const at = x / 28 * 2, i = Math.min(1, Math.floor(at))
    const color = stops[i].map((v, n) => Math.round(v + (stops[i + 1][n] - v) * (at - i)))
    const r = document.createElementNS(ns, 'rect')
    for (const [k, v] of Object.entries({ x, y, width: 1.03, height: 1.03, fill: `rgb(${color})` })) r.setAttribute(k, v)
    svg.append(r)
  }))
  return svg
}

export function age(ms) {
  if (!ms) return ''
  const s = (Date.now() - ms) / 1000
  if (s < 60) return t('刚刚', 'now')
  if (s < 3600) return Math.floor(s / 60) + t(' 分', 'm')
  if (s < 86400) return Math.floor(s / 3600) + t(' 时', 'h')
  if (s < 86400 * 100) return Math.floor(s / 86400) + t(' 天', 'd')
  return new Date(ms).toLocaleDateString(zh ? 'zh-CN' : 'en', { year: '2-digit', month: '2-digit' })
}

export function day(ms) {
  const midnight = new Date()
  midnight.setHours(0, 0, 0, 0)
  const d = (midnight - ms) / 86400e3
  return d <= 0 ? t('今天', 'Today') : d <= 1 ? t('昨天', 'Yesterday') : d <= 7 ? t('7 天内', 'Last 7 days') : d <= 30 ? t('30 天内', 'Last 30 days') : t('更早', 'Earlier')
}

const inline = /(`+)(.+?)\1|\*\*(.+?)\*\*|\[([^\]]+)\]\((https?:[^)\s]+)\)|!?\[([^\]]*)\]\(<?([^()<>\n]+)>?\)|(https?:\/\/[^\s<>()（）「」，。；、：！？“”‘’《》【】"]*[^\s<>()（）「」，。；、：！？“”‘’《》【】".,;:!?'*])/g

/** Turns the names of files that are known into links; see mentions in files.js. */
export const named = (text, files) => files ? text.split(files.words).map((part, i) => i % 2 ? files.link(part) : part) : [text]

function spans(text, files) {
  const out = []
  let at = 0
  for (const m of text.matchAll(inline)) {
    out.push(named(text.slice(at, m.index), files))
    at = m.index + m[0].length
    if (m[2] !== undefined) out.push(files?.link(m[2].trim(), h('code', null, m[2].trim())) || h('code', null, m[2].trim()))
    else if (m[3] !== undefined) out.push(h('strong', null, spans(m[3], files)))
    else if (m[7] !== undefined) out.push(files?.link(m[7], m[6] || m[7]) || (/[/.#]/.test(m[7]) && m[6] || m[0])) // the phone cannot open other files, so their path says nothing
    else out.push(h('a', { href: m[5] || m[8], target: '_blank', rel: 'noopener noreferrer' }, m[4] || m[8]))
  }
  out.push(named(text.slice(at), files))
  return out
}

/** Turns the Markdown agents write into elements. Everything ends up as text, so nothing in it can become active. */
export function markdown(source, files) {
  const lines = source.replace(/\r/g, '').split('\n'), out = document.createDocumentFragment()
  const cells = line => line.trim().replace(/^\||\|$/g, '').split(/(?<!\\)\|/).map(c => c.trim().replace(/\\\|/g, '|'))
  let i = 0
  const starts = line => /^\s*(```|~~~|#{1,6} |[-*+] |\d+[.)] |> ?|\|)/.test(line) || /^\s*([-*_])(\s*\1){2,}\s*$/.test(line)
  while (i < lines.length) {
    const line = lines[i]
    let m
    if (!line.trim()) { i++; continue }
    if ((m = line.match(/^\s*(```+|~~~+)\s*(\S*)/))) {
      const code = []
      for (i++; i < lines.length && !lines[i].trim().startsWith(m[1]); i++) code.push(lines[i])
      i++
      out.append(h('pre', null, h('code', null, code.join('\n'))))
    } else if ((m = line.match(/^\s*(#{1,6}) (.*)/))) {
      out.append(h('h' + Math.min(6, m[1].length + 2), null, spans(m[2].replace(/\s#+$/, ''), files)))
      i++
    } else if (/^\s*([-*_])(\s*\1){2,}\s*$/.test(line)) {
      out.append(h('hr'))
      i++
    } else if (/^\s*\|/.test(line) && /^\s*\|?[\s:|-]+\|[\s:|-]*$/.test(lines[i + 1] || '') && lines[i + 1].includes('-')) {
      const head = cells(line), body = []
      for (i += 2; i < lines.length && /^\s*\|/.test(lines[i]); i++) body.push(cells(lines[i]))
      out.append(h('div', { class: 'table' }, h('table', null, h('thead', null, h('tr', null, head.map(c => h('th', null, spans(c, files))))),
        h('tbody', null, body.map(r => h('tr', null, r.map(c => h('td', null, spans(c, files)))))))))
    } else if (/^\s*> ?/.test(line)) {
      const quote = []
      for (; i < lines.length && /^\s*> ?/.test(lines[i]); i++) quote.push(lines[i].replace(/^\s*> ?/, ''))
      out.append(h('blockquote', null, markdown(quote.join('\n'), files)))
    } else if ((m = line.match(/^(\s*)([-*+]|\d+[.)]) /))) {
      const ordered = /\d/.test(m[2]), list = h(ordered ? 'ol' : 'ul', ordered ? { start: parseInt(m[2]) } : null)
      const base = m[1].length
      while (i < lines.length) {
        const item = lines[i].match(/^(\s*)([-*+]|\d+[.)]) (.*)/)
        if (!item || item[1].length > base + 1 || item[1].length < base) break
        const rest = []
        const inner = item[1].length + item[2].length + 1
        for (i++; i < lines.length; i++) {
          if (!lines[i].trim() ? !/^\s{2,}\S/.test(lines.slice(i + 1).find(l => l.trim()) || '') : !/^\s{2,}/.test(lines[i]) || lines[i].search(/\S/) <= base) break
          rest.push(lines[i].slice(Math.min(inner, lines[i].search(/\S|$/))))
        }
        const task = item[3].match(/^\[([ xX])\] (.*)/)
        list.append(h('li', task ? { class: 'task' } : null, task ? [h('span', { class: 'box' }, task[1] === ' ' ? '☐' : '☑'), spans(task[2], files)] : spans(item[3], files), rest.some(r => r.trim()) ? markdown(rest.join('\n'), files) : null))
        while (i < lines.length && !lines[i].trim() && /^\s*([-*+]|\d+[.)]) /.test(lines[i + 1] || '')) i++
      }
      out.append(list)
    } else {
      const text = [line]
      for (i++; i < lines.length && lines[i].trim() && !starts(lines[i]); i++) text.push(lines[i])
      out.append(h('p', null, text.flatMap((l, n) => n ? [h('br'), spans(l.trim(), files)] : [spans(l.trim(), files)])))
    }
  }
  return out
}

const basic = ['#5c6370', '#e06c75', '#98c379', '#d19a66', '#61afef', '#c678dd', '#56b6c2', '#c8ccd4', '#7f848e', '#ff7b86', '#b5e08d', '#e5c07b', '#7ec0ff', '#de9bf0', '#7fd5de', '#ffffff']
const level = [0, 95, 135, 175, 215, 255]
const indexed = n => n < 16 ? basic[n] : n < 232 ? `rgb(${level[Math.floor((n - 16) / 36)]},${level[Math.floor((n - 16) / 6) % 6]},${level[(n - 16) % 6]})` : `rgb(${8 + (n - 232) * 10},${8 + (n - 232) * 10},${8 + (n - 232) * 10})`

/** Shows terminal text with its colours. */
export function terminal(text) {
  const out = document.createDocumentFragment()
  let s = {}
  // eslint-disable-next-line no-control-regex
  for (const part of text.split(/(\x1b\[[0-9;:]*m|\x1b\][^\x07\x1b]*(?:\x07|\x1b\\)|\x1b\[[0-9;?]*[A-Za-z])/)) {
    if (!part.startsWith('\x1b')) {
      if (!part) continue
      const el = document.createElement('span')
      el.textContent = part
      let [fg, bg] = [s.fg, s.bg]
      if (s.reverse) [fg, bg] = [bg || 'var(--term-bg)', fg || 'var(--term-fg)']
      if (fg) el.style.color = fg
      if (bg) el.style.background = bg
      if (s.bold) el.style.fontWeight = '600'
      if (s.dim) el.style.opacity = '.55'
      out.append(el)
      continue
    }
    if (!/^\x1b\[[0-9;:]*m$/.test(part)) continue
    const p = part.slice(2, -1).split(/[;:]/).map(Number)
    for (let i = 0; i < p.length; i++) {
      const n = p[i]
      if (n === 0) s = {}
      else if (n === 1) s.bold = true
      else if (n === 2) s.dim = true
      else if (n === 22) s.bold = s.dim = false
      else if (n === 7) s.reverse = true
      else if (n === 27) s.reverse = false
      else if (n === 38 || n === 48) {
        const color = p[i + 1] === 5 ? indexed(p[i + 2]) : `rgb(${p[i + 2]},${p[i + 3]},${p[i + 4]})`
        i += p[i + 1] === 5 ? 2 : 4
        s[n === 38 ? 'fg' : 'bg'] = color
      } else if (n >= 30 && n < 38) s.fg = basic[n - 30]
      else if (n >= 90 && n < 98) s.fg = basic[n - 82]
      else if (n >= 40 && n < 48) s.bg = basic[n - 40]
      else if (n === 39) s.fg = undefined
      else if (n === 49) s.bg = undefined
    }
  }
  return out
}
