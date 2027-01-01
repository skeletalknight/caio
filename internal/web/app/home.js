// The first page: what waits for the user, and all sessions.
import { age, fill, h, icon, logo, t } from './base.js'
import { fresh, machine, online, place, running, state, status, title, waits } from './state.js'
import { api, trouble } from './server.js'
import { go } from './nav.js'
import { clis, mark, tag } from './pieces.js'
import { question } from './question.js'
import { fold, folders, settle, showAll } from './folders.js'
import { microphone } from './voice.js'
import { used } from './lock.js'
import { pullable } from './pull.js'

let place0 = { query: '', top: 0, hits: null } // where the list was left

export function home() {
  const list = h('div', { class: 'scroll' }), bar = h('div', { class: 'banner' })
  const input = h('input', { type: 'search', placeholder: t('搜索会话和对话内容', 'Search sessions and messages'), autocapitalize: 'off', autocorrect: 'off', enterkeyhint: 'search' })
  const cards = new Map()
  const find = h('div', { class: 'find' }, icon('search'), input), mic = microphone(input, find)
  find.append(mic.button)
  let { hits } = place0, timer, failed = false
  input.value = place0.query
  const lookUp = async () => {
    const q = input.value.trim()
    if (q.length < 2) return
    const found = await api('/api/search?q=' + encodeURIComponent(q)).catch(() => null)
    if (input.value.trim() !== q) return
    failed = !found
    hits = found && new Map(found.map(v => [`${v.m}/${v.c}/${v.i}`, v.text]))
    update()
  }
  if (!hits) lookUp() // the list was left before the answer came
  input.addEventListener('input', () => {
    hits = null
    failed = false
    clearTimeout(timer)
    timer = setTimeout(lookUp, 500)
    update()
  })

  const row = (s, note) => h('button', { class: 'row', onclick: () => go('s', s.k) }, (running(s) || s.x) && mark(s),
    h('span', { class: 'main' }, h('b', { class: fresh(s) ? 'new' : null }, title(s)),
      h('small', null, tag(s), h('span', null, note || (running(s) ? [status(s)[1], place(s)].filter(Boolean).join(' · ') : place(s))))),
    h('time', null, age(s.s === 'working' || s.s === 'waiting' ? s.n || s.u : s.u)))

  const urgent = h('section', { hidden: true }, h('h2', { class: 'urgent' }, t('等你处理', 'Needs you'))), rest = h('div')
  list.append(urgent, rest)
  const update = () => {
    mic.update()
    if (Date.now() - used > 60e3) settle()
    const all = [...state.sessions.values()], words = input.value.trim().toLowerCase().split(/\s+/).filter(Boolean)
    const out = []
    const group = (name, items) => { if (items.length) out.push(h('section', null, h('h2', null, name), h('div', { class: 'rows' }, items))) }
    bar.replaceChildren(...(state.link !== 'online' ? []
      : state.machines.filter(m => !m.online).map(m => h('span', { class: 'off' }, m.problem && m.problem !== 'connecting' ? t(`${m.label} 未连接`, `${m.label} offline`) : t(`正在连接 ${m.label}…`, `Connecting to ${m.label}…`)))))
    if (words.length) {
      const text = s => [title(s), s.d, clis[s.c], machine(s.m)?.label].join('\n').toLowerCase()
      const found = all.filter(s => words.every(w => text(s).includes(w))).sort((a, b) => b.u - a.u)
      const names = new Set(found.map(s => s.k))
      const said = hits ? all.filter(s => !names.has(s.k) && hits.has(`${s.m}/${s.c}/${s.i}`)).sort((a, b) => b.u - a.u) : []
      group(t('标题和目录', 'Titles and directories'), found.slice(0, 60).map(s => row(s)))
      group(t('对话内容', 'Messages'), said.slice(0, 60).map(s => row(s, hits.get(`${s.m}/${s.c}/${s.i}`))))
      urgent.hidden = true
      if (!found.length && !said.length) out.push(h('p', { class: 'empty' }, failed ? t('搜索对话内容失败，请重试', 'The search in messages failed. Try again.') : hits || words.join('').length < 2 ? t('没有找到', 'Nothing found') : t('正在搜索对话内容…', 'Searching messages…')))
      rest.replaceChildren(...out)
      return
    }
    const waiting = all.filter(s => waits(s) && online(s)).sort((a, b) => a.n - b.n)
    for (const [k, c] of cards) if (!waiting.some(s => s.k === k)) { c.ask.end(); c.el.remove(); cards.delete(k) }
    for (const s of waiting) {
      if (!cards.has(s.k)) {
        const ask = question(s), top = h('button', { class: 'row', onclick: () => go('s', s.k) })
        cards.set(s.k, { ask, top, el: h('article', { class: 'card' }, top, ask.el) })
      }
      const c = cards.get(s.k), text = [title(s), place(s), age(s.n), status(s)[0]].join()
      if (c.text !== text) fill(c.top, mark(s), h('span', { class: 'main' }, h('b', null, title(s)), h('small', null, tag(s), h('span', null, place(s)))), h('time', null, age(s.n)))
      c.text = text
      if (c.el.parentNode !== urgent) urgent.append(c.el) // moving it would lose how far a long command has been scrolled
    }
    urgent.hidden = !waiting.length
    const open = all.filter(s => running(s) && !(waits(s) && online(s))).sort((a, b) => a.o - b.o)
    group(t('活跃', 'Active'), open.filter(s => !s.q).map(s => row(s)))
    group(t('闲置，仍在运行', 'Idle, still running'), open.filter(s => s.q).map(s => row(s)))
    group(t('在电脑的其他终端里', 'In other terminals'), all.filter(s => !running(s) && s.x).sort((a, b) => b.u - a.u).map(s => row(s, [status(s)[1], place(s)].filter(Boolean).join(' · '))))
    // Folders one below the other share a card as long as they are closed.
    let closed = null
    const past = all.filter(s => !running(s) && !s.x).sort((a, b) => b.u - a.u)
    for (const f of folders(past)) {
      const toggle = () => { fold(f.id, !f.open); update() }
      const head = [icon('chevron'), h('b', null, f.name), f.where && h('small', null, f.where), h('span', { class: 'count' }, String(f.count))]
      if (!f.open) {
        if (!closed) out.push(h('section', { class: 'closed' }, closed = h('div', { class: 'rows' })))
        closed.append(h('button', { class: 'folder', 'aria-expanded': 'false', onclick: toggle }, head.filter(Boolean)))
        continue
      }
      closed = null
      const rows = f.shown.map(s => row(s, s.d === f.path ? ' ' : s.d?.startsWith(f.path + '/') ? s.d.slice(f.path.length + 1) : s.d || ' '))
      if (!f.whole && f.count) rows.push(h('button', { class: 'rest', onclick: () => { showAll(f.id); update() } }, t(`还有 ${f.count - f.shown.length} 个`, `${f.count - f.shown.length} more`)))
      out.push(h('section', { class: 'open' }, h('button', { class: 'folder', 'aria-expanded': 'true', onclick: toggle }, head.filter(Boolean)), rows.length && h('div', { class: 'rows' }, rows)))
    }
    if (!all.length) {
      out.push(h('div', { class: 'blank' }, logo(), h('p', null, state.loaded ? t('还没有会话', 'No sessions yet') : trouble() || t('正在连接…', 'Connecting…')), state.loaded && h('button', { class: 'primary', onclick: () => go('new') }, t('新建会话', 'New session'))))
    }
    rest.replaceChildren(...out)
  }
  const el = h('main', { class: 'view home' },
    h('header', null, logo(), h('span', { class: 'grow' }), h('button', { class: 'round', 'aria-label': t('设置', 'Settings'), onclick: () => go('settings') }, icon('gear')), h('button', { class: 'round', 'aria-label': t('新建', 'New'), onclick: () => go('new') }, icon('plus'))),
    find, bar, h('div', { class: 'pulled' }, pullable(list), list))
  update()
  const tick = setInterval(update, 30000)
  requestAnimationFrame(() => { list.scrollTop = place0.top })
  return { el, update, end: () => { clearInterval(tick); cards.forEach(c => c.ask.end()); mic.end(); settle(); place0 = { query: input.value, hits, top: list.scrollTop } } }
}
