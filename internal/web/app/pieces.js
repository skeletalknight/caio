// Small parts that several pages show.
import { h, t } from './base.js'
import { app, status } from './state.js'

export function toast(text, bad) {
  document.querySelector('.toast')?.remove()
  const el = h('div', { class: 'toast' + (bad ? ' bad' : ''), role: 'status' }, text)
  app.append(el)
  setTimeout(() => el.remove(), 2500 + text.length * 60)
}

export let closeSheet = null

export function sheet(content, closed) {
  const close = () => {
    if (closeSheet === close) closeSheet = null
    back.classList.remove('open')
    setTimeout(() => back.remove(), 250)
    closed?.()
  }
  closeSheet?.()
  closeSheet = close
  const back = h('div', { class: 'sheet-back', onclick: e => { if (e.target === back) close() } }, h('div', { class: 'sheet', role: 'dialog' }, h('i', { class: 'grip' }), ...content.filter(Boolean)))
  app.append(back)
  requestAnimationFrame(() => back.classList.add('open'))
  return close
}

const over = [] // what lies over the page, the last one on top

/** Lays something over the whole page. The back gesture takes it away, as it would a page. */
export function overlay(el, closed) {
  over.push({ el, closed })
  history.pushState({ inside: true }, '')
  app.append(el)
}

/** Takes away the top, or all. Tells whether there was anything. */
export function uncover(all) {
  const some = over.splice(all ? 0 : -1)
  for (const o of some) { o.el.remove(); o.closed?.() }
  return some.length > 0
}

export function confirmation(text, yes, danger) {
  return new Promise(done => {
    const close = sheet([h('p', { class: 'ask' }, text),
      h('button', { class: 'wide ' + (danger ? 'danger' : 'primary'), onclick: () => { done(true); close() } }, yes),
      h('button', { class: 'wide', onclick: () => close() }, t('取消', 'Cancel'))], () => done(false)) // also if it is dismissed in another way
  })
}

export const clis = { claude: 'Claude', codex: 'Codex', agy: 'agy' }
export const tag = s => h('span', { class: 'cli ' + s.c }, clis[s.c])
export const mark = s => h('i', { class: 'mark ' + status(s)[0] })
