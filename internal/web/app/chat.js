// One conversation.
import { age, fill, h, icon, markdown, named, t } from './base.js'
import { follow, look, machine, online, place, running, state, status, title } from './state.js'
import { act, api, explain, newOnce } from './server.js'
import { back, go } from './nav.js'
import { clis, confirmation, sheet, toast } from './pieces.js'
import { question } from './question.js'
import { attachments } from './attach.js'
import { card, listing, mentions } from './files.js'
import { microphone } from './voice.js'
import { draft, drop, run, saveDrafts, same, sending, store } from './outbox.js'

const chip = name => h('span', { class: 'chipped' }, icon('file'), name)

/** What the user has said, with files instead of their long paths. */
function said(text, files) {
  const out = []
  let at = 0
  for (const m of text.matchAll(/\[Image(?: #\d+)?\]\s?|\S*\/caio\/uploads\/[0-9a-f]+\/(\S+)\s?/g)) {
    const name = chip(m[1] || t('图片', 'Picture'))
    out.push(named(text.slice(at, m.index), files), m[1] && files?.link(m[0].trim(), name) || name)
    at = m.index + m[0].length
  }
  return [...out, named(text.slice(at), files)]
}

const atOnce = 6 // pictures below one answer

export function chat(key) {
  let s = state.sessions.get(key)
  const log = h('div', { class: 'log' }), end = h('div', { class: 'tail' }), scroll = h('div', { class: 'scroll' }, log, end)
  const name = h('b'), about = h('small'), jump = h('button', { class: 'round jump', 'aria-label': t('到最新', 'To the end'), onclick: () => bottom(true) }, icon('down'))
  const box = h('textarea', { rows: 1, placeholder: t('发消息', 'Message'), enterkeyhint: 'enter' })
  const send = h('button', { class: 'round send', 'aria-label': t('发送', 'Send') }, icon('send'))
  const stop = h('button', { class: 'round halt', 'aria-label': t('中断', 'Interrupt'), onclick: () => interrupt() }, icon('stop'))
  let mine = null // what is written here
  const files = attachments(() => mine, () => s, () => grow()), write = h('div', { class: 'write' }, files.button, box)
  const mic = microphone(box, write, () => ({ m: s?.m, hint: s ? title(s) : '', place: mine }))
  write.append(mic.button, stop, send)
  const foot = h('footer', null, h('div', { class: 'box' }, files.row, write)), asking = h('div', { class: 'asking' })
  let ask, before = '', after = '', loading = false, pinned = true, restored = false, over = false, emptied = 0, remains = null

  const grow = () => {
    box.style.height = 'auto'
    box.style.height = Math.min(box.scrollHeight, 150) + 'px'
    buttons()
    if (!mine || over) return
    mine.text = box.value
    saveDrafts()
  }
  const restore = () => { if (box.value !== mine.text) box.value = mine.text; files.show() }
  const buttons = () => {
    const something = !!box.value.trim() || files.any()
    // One place for two buttons: with nothing to send it stops the work.
    stop.hidden = something || s?.s !== 'working'
    send.hidden = !stop.hidden
    send.disabled = !something || !files.ready()
  }
  box.addEventListener('input', grow)
  const bottom = smooth => { pinned = true; scroll.scrollTo({ top: scroll.scrollHeight, behavior: smooth ? 'smooth' : 'instant' }); jump.classList.remove('on') }
  scroll.addEventListener('scroll', () => {
    pinned = scroll.scrollHeight - scroll.scrollTop - scroll.clientHeight < 80
    if (pinned) jump.classList.remove('on')
    if (scroll.scrollTop < 400) older()
  }, { passive: true })

  const growing = new ResizeObserver(() => pinned && bottom()) // pictures arrive later than the text
  growing.observe(log)

  // Entries become elements in order. Work between two answers is folded into one line.
  const builder = () => {
    let fold = null, last = 0
    const shown = new Map() // since the last message: what is mentioned again moves down, and is not there twice
    return e => {
      const out = [], at = Date.parse(e.time) || 0
      if (at && last && at - last > 3600e3) out.push(h('time', { class: 'gap' }, new Date(at).toLocaleString(undefined, { month: 'numeric', day: 'numeric', hour: '2-digit', minute: '2-digit' })))
      if (at) last = at
      if (e.kind === 'tool') {
        const step = h('li', null, h('b', null, e.tool), ' ', e.text)
        if (fold && !out.length) {
          fold.steps.append(step)
        } else {
          fold = { steps: h('ol'), sum: h('summary') }
          out.push(h('details', { class: 'work' }, fold.sum, fold.steps))
          fold.steps.append(step)
        }
        fold.sum.replaceChildren(icon('chevron'), h('span', null, t(`${fold.steps.children.length} 步`, `${fold.steps.children.length} steps`)), h('span', { class: 'latest' }, `${e.tool} ${e.text}`))
        return out
      }
      fold = null
      const files = mentions(e.files, s)
      if (e.kind === 'show') {
        const file = e.files?.[0] || { as: '' }
        shown.get(file.path)?.el.remove()
        const el = card(file, s, e.text)
        shown.set(file.path, { el, meant: true })
        out.push(el)
      } else if (e.kind === 'user') {
        shown.clear()
        out.push(h('div', { class: 'said' }, said(e.text, files)))
      } else {
        out.push(h('div', { class: 'reply' }, markdown(e.text, files)))
        const visible = new Map((e.files || []).filter(f => (f.kind === 'picture' || f.kind === 'pdf') && !shown.get(f.path)?.meant).map(f => [f.path, f]))
        const cards = [...visible.values()].slice(0, atOnce).map(f => {
          shown.get(f.path)?.el.remove()
          const el = card(f, s)
          shown.set(f.path, { el })
          return el
        })
        if (cards.length) out.push(h('div', { class: 'cards' + (cards.length > 1 ? ' many' : '') }, cards))
      }
      return out
    }
  }
  let add = builder()

  const waiting = () => s ? sending.filter(e => same(e.s, s)) : []
  const bubble = e => e.el = h('div', { class: 'said pending' }, (e.files || []).map(f => chip(f.name)), e.text, h('small', null, e.note || (e.sent ? t('已送达', 'Delivered') : t('等待发送…', 'Waiting…'))))
  const bare = text => text.replace(/\s+/g, '')
  // Files stand before the text, as the CLI has written them down.
  const matches = (w, text) => w.join || w.files?.length ? bare(text).endsWith(bare(w.text)) && (w.text || /\[Image|\/uploads\//.test(text)) : bare(w.text) === bare(text)
  const append = (entries, first) => {
    for (const e of entries) {
      if (e.kind === 'user') {
        // The first page also holds what was said before, perhaps in the same words.
        const found = waiting().find(w => (w.sent || w.tried && !first) && !(first && Date.parse(e.time) < w.at - 60e3) && matches(w, e.text))
        if (found) drop(found)
      }
      log.append(...add(e))
    }
    for (const w of waiting()) log.append(w.el || bubble(w)) // they come after everything that has been recorded
    if (entries.length) pinned ? bottom() : jump.classList.add('on')
  }
  const url = extra => `/api/timeline?m=${encodeURIComponent(s.m)}&cli=${s.c}&id=${encodeURIComponent(s.i)}${extra}`
  const older = async () => {
    if (!before || loading || !s?.i) return
    loading = true
    try {
      const d = await api(url('&before=' + encodeURIComponent(before)))
      if (over) return
      const height = scroll.scrollHeight, build = builder(), top = scroll.scrollTop
      log.prepend(...d.entries.flatMap(build))
      scroll.scrollTop = top + scroll.scrollHeight - height
      before = d.before || ''
      loading = false
      if (short()) older()
    } catch { loading = false /* the next scroll or round tries again */ }
  }
  // Much work is folded into one line. Then there is nothing to scroll, which would bring the rest.
  const short = () => before && !over && scroll.scrollHeight < scroll.clientHeight + 400
  let reading = false, current
  const newer = async () => {
    if (!s?.i || !online(s) || reading) return
    if (current && current !== s.i) { // /clear or /branch has begun another conversation
      log.replaceChildren()
      after = before = ''
      add = builder()
    }
    current = s.i
    reading = true
    try {
      const first = !after, d = await api(url(after ? '&after=' + encodeURIComponent(after) : ''))
      if (over) return
      if (d.reset) { log.replaceChildren(); add = builder() }
      if (!after || d.reset) before = d.before || ''
      after = d.after || ''
      log.classList.add('read')
      append(d.entries, first || d.reset)
      if (short()) older()
    } catch { /* the next round tries again */ }
    reading = false
  }

  const interrupt = async () => {
    if (Date.now() - emptied < 900) return // a second tap on the button that has just sent
    try { await act(s, { key: 'Escape' }) } catch (e) { toast(explain(e), true) }
  }
  const say = (text, files) => {
    const entry = { s, text, files, at: Date.now(), once: newOnce() }
    sending.push(entry)
    store()
    log.append(bubble(entry))
    bottom(true)
    run(entry)
  }
  send.addEventListener('pointerdown', e => e.preventDefault()) // keeps the keyboard open
  send.addEventListener('click', () => {
    const text = box.value.trim()
    if (!text && !files.any() || !files.ready()) return
    emptied = Date.now()
    box.value = ''
    say(text, files.take())
    files.show()
  })

  const menu = () => {
    const close = sheet([
      running(s) && h('button', { class: 'wide', onclick: () => { close(); go('t', s.k) } }, icon('screen'), t('终端画面', 'Terminal screen')),
      s.i && online(s) && !machine(s.m)?.watch && h('button', { class: 'wide', onclick: () => { close(); listing(s) } }, icon('file'), t('文件', 'Files')),
      running(s) && !machine(s.m)?.watch && h('button', { class: 'wide', onclick: async () => {
        close()
        if (await confirmation(t('关闭这个会话？对话会保留，电脑输入框里没发送的文字会丢失。', 'Close this session? The conversation stays, unsent text on the computer is lost.'), t('关闭会话', 'Close'), true)) {
          api('/api/stop', { m: s.m, host: s.h }).then(() => toast(t('已关闭，对话保留在历史中', 'Closed. The conversation stays in the history.')), e => toast(explain(e), true))
        }
      } }, icon('close'), t('关闭会话', 'Close session')),
      h('p', { class: 'facts' }, h('span', null, t('工具', 'Tool')), clis[s.c], h('span', null, t('机器', 'Machine')), machine(s.m)?.label || s.m, h('span', null, t('目录', 'Directory')), s.d || '—'),
      h('button', { class: 'wide', onclick: () => close() }, t('取消', 'Cancel'))])
  }

  const update = () => {
    const now = s && (follow(s) || (s.h && !state.sessions.has(s.k) && state.loaded ? { ...s, h: '', s: 'off' } : s)) || state.sessions.get(key)
    if (!now || !running(now) && (!now.i || state.loaded && machine(now.m) && !follow(now))) { // what has no record cannot be continued
      name.textContent = !state.loaded ? t('正在连接…', 'Connecting…') : now ? t('会话已经结束', 'The session has ended') : t('找不到这个会话', 'This session is gone')
      foot.hidden = true
      if (now) fill(about, [clis[now.c], place(now)].filter(Boolean).join(' · '))
      const text = mine?.text || ''
      if (!now || text === remains) return // drawn again, it could not be selected
      remains = text
      end.replaceChildren(h('p', { class: 'hint' }, t('它还没有内容，所以没有留下记录。', 'It had no messages yet, so nothing of it remains.')), ...(text ? [
        h('div', { class: 'said' }, text), h('button', { class: 'wide', onclick: () => navigator.clipboard.writeText(text).then(() => toast(t('已复制', 'Copied')), e => toast(explain(e), true)) }, t('复制没有发出的文字', 'Copy what was not sent'))] : []))
      return
    }
    look(now)
    remains = null
    const changed = !s || s.i !== now.i || s.u !== now.u || s.s !== now.s
    const other = mine && s.i !== now.i
    s = now
    if (other) { draft(s, mine); saveDrafts(); restore() }
    if (location.hash.startsWith('#s=') && location.hash !== '#s=' + encodeURIComponent(s.k) && s.k) history.replaceState(history.state, '', '#s=' + encodeURIComponent(s.k))
    name.textContent = title(s)
    const [kind, text] = status(s)
    fill(about, h('i', { class: 'mark ' + kind }), text ? text + (s.n && ['working', 'waiting', 'done'].includes(kind) ? ' · ' + age(s.n) : '') + ' · ' : '', clis[s.c], place(s) && ' · ' + place(s))
    const watch = machine(s.m)?.watch
    const asks = running(s) && online(s) && ['waiting', 'starting', 'unknown', 'exited'].includes(s.s)
    if (asks && !ask) {
      ask = question(s, { changed: () => { asking.classList.toggle('on', !!asking.querySelector('.choice, .hint') || s.s === 'waiting' || s.s === 'exited'); if (pinned) requestAnimationFrame(() => bottom()) } })
      asking.replaceChildren(ask.el)
    } else if (!asks && ask) {
      ask.end()
      ask = null
      asking.replaceChildren()
      asking.classList.remove('on')
    }
    foot.hidden = s.x && !running(s) || !online(s) || watch
    foot.classList.toggle('blocked', s.s === 'waiting')
    buttons()
    mic.update()
    box.placeholder = !running(s) ? t('发消息，继续这个会话', 'Continue with a message') : s.s === 'working' ? t('工作中，消息会排队', 'Working, messages are queued') : s.s === 'waiting' ? t('先回答上面的问题', 'Answer the question first') : t('发消息', 'Message')
    end.replaceChildren(...(status(s)[0] === 'working' && state.link === 'online' ? [h('div', { class: 'busy' }, h('i'), h('i'), h('i'))] : watch ? [h('p', { class: 'hint' }, t('这台机器只允许查看。', 'This machine only lets you watch.'))] : s.x && !running(s) ? [h('p', { class: 'hint' }, t('它在电脑的另一个终端里运行，这里只能看。', 'It runs in another terminal, so you can only watch.'))] : []))
    if (!restored) {
      restored = true
      mine = draft(s)
      box.value = mine.text
      mic.update() // something may still have to be recognised
      for (const e of waiting()) log.append(bubble(e))
      requestAnimationFrame(files.show) // it has no size before it is on the page
    }
    if (changed) newer()
  }

  const el = h('main', { class: 'view chat' }, h('header', null, h('button', { class: 'round', 'aria-label': t('返回', 'Back'), onclick: back }, icon('back')), h('div', { class: 'name' }, name, about), h('button', { class: 'round', 'aria-label': t('更多', 'More'), onclick: () => s && menu() }, icon('more'))), scroll, jump, asking, foot)
  update()
  newer()
  const timer = setInterval(() => { if (!document.hidden) { newer(); if (s) update() } }, 2500)
  return {
    el, update, resized: () => pinned && bottom(),
    shows: v => !!s && restored && same(s, v),
    draft: () => mine,
    drafted: () => { restore(); update() }, // a message has come back
    end: () => { over = true; mic.end(); files.end(); clearInterval(timer); growing.disconnect(); ask?.end() },
  }
}
