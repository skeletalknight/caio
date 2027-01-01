// What a session shows in its terminal, with the keys a phone lacks.
import { h, icon, t, terminal } from './base.js'
import { follow, kept, machine, state, title } from './state.js'
import { act, api, explain } from './server.js'
import { back } from './nav.js'
import { toast } from './pieces.js'
import { microphone } from './voice.js'
import { glance, topicOf } from './question.js'
import { draft, saveDrafts } from './outbox.js'

export function screen(key) {
  let s = state.sessions.get(key), mark = '', topic = '', ready = 0, over = false, fit = kept.get('screen').fit, text = '', mine = null
  const pre = h('pre', { class: 'term' }), scroll = h('div', { class: 'scroll both' }, pre), name = h('b')
  const words = h('input', { type: 'text', placeholder: t('输入文字，填进终端', 'Text for the terminal'), autocapitalize: 'off', autocorrect: 'off' })
  const size = () => {
    pre.style.fontSize = ''
    if (!fit) return
    pre.style.fontSize = Math.max(4, scroll.clientWidth / pre.scrollWidth * parseFloat(getComputedStyle(pre).fontSize) * 0.99) + 'px'
  }
  const show = v => {
    mark = v.question?.mark || ''
    if (topicOf(v.question) !== topic) ready = Date.now() + glance
    topic = topicOf(v.question)
    if (v.text === undefined || v.text === text) return
    const first = !text
    text = v.text
    pre.replaceChildren(terminal(text.replace(/\n+$/, '')))
    size()
    if (first) scroll.scrollTop = scroll.scrollHeight
  }
  const read = () => api(`/api/screen?text=1&m=${encodeURIComponent(s.m)}&host=${encodeURIComponent(s.h)}`).then(show)
  const press = async action => {
    if (topic && Date.now() < ready && ['Enter', 'Space'].includes(action.key)) return toast(t('问题刚刚变了，请看一眼再按', 'The question has just changed. Look at it first.'), true)
    const done = await act(s, { mark, ...action }).then(() => true, e => toast(explain(e), true))
    read().catch(() => {})
    return done
  }
  const loop = async () => {
    if (over) return
    s = s && follow(s) || state.sessions.get(key)
    if (s && mine?.id !== (s.i || '')) {
      mine = draft(s, mine || undefined)
      words.value ||= mine.keys.text
    }
    foot.hidden = !!machine(s?.m)?.watch
    mic.update()
    if (s?.h && !document.hidden) { name.textContent = title(s); await read().catch(() => {}) }
    setTimeout(loop, 1200)
  }
  const key1 = (label, k, wide) => h('button', { class: wide ? 'w' : null, onclick: () => press({ key: k }) }, label)
  const enter = h('button', { onclick: () => type() }, t('填入', 'Type'))
  const keep = () => { if (mine) { mine.keys.text = words.value; saveDrafts() } }
  words.addEventListener('input', keep)
  const type = async () => {
    const text = words.value
    if (!text || enter.disabled) return
    enter.disabled = true
    if (await press({ type: text }) && words.value === text) { words.value = ''; keep() }
    enter.disabled = false
  }
  words.addEventListener('keydown', e => { if (e.key === 'Enter' && !e.isComposing && e.keyCode !== 229) type() })
  const row = h('div', { class: 'line' }, words), mic = microphone(words, row, () => ({ m: s?.m, hint: s ? title(s) : '', place: mine?.keys }))
  row.append(mic.button, enter)
  const foot = h('footer', { class: 'keys' }, row,
    h('div', { class: 'pad' }, key1('Esc', 'Escape'), key1('Tab', 'Tab'), key1('⇧Tab', 'BTab'), key1('⌫', 'BSpace'), key1(t('空格', 'Space'), 'Space'), key1('←', 'Left'), key1('↑', 'Up'), key1('↓', 'Down'), key1('→', 'Right'), key1(t('回车', 'Enter'), 'Enter')))
  const el = h('main', { class: 'view screen' },
    h('header', null, h('button', { class: 'round', 'aria-label': t('返回', 'Back'), onclick: back }, icon('back')), h('div', { class: 'name' }, name, h('small', null, t('终端画面', 'Terminal screen'))),
      h('button', { class: 'text', onclick: () => { fit = !fit; kept.set('screen', { fit }); size() } }, t('缩放', 'Zoom'))),
    scroll, foot)
  loop()
  return { el, resized: size, end: () => { over = true; mic.end() } }
}
