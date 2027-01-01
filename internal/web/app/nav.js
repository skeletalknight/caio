// Which page is shown, and when it is drawn again.
import { t } from './base.js'
import { app, kept, state } from './state.js'
import { locked } from './lock.js'
import { closeSheet, toast, uncover } from './pieces.js'
import { again, wait } from './server.js'
import { busy } from './outbox.js'
import { home } from './home.js'
import { chat } from './chat.js'
import { screen } from './screen.js'
import { create } from './create.js'
import { settings } from './settings.js'
import { pairing } from './pairing.js'

export let view // what is on screen

export function go(name, key, replace) {
  const hash = '#' + name + (key === undefined ? '' : '=' + encodeURIComponent(key))
  if (replace) history.replaceState({ inside: true }, '', hash)
  else history.pushState({ inside: true }, '', hash)
  route()
}

export function back() {
  if (history.state?.inside) history.back()
  else go('', undefined, true)
}

/** Starts the page again if the program has a newer one, unless something would be lost by that. */
export function renew() {
  if (!state.newer || busy()) return false
  const last = kept.get('renewed')
  if (last.version === state.newer && Date.now() - last.at < 60e3) return false // something on the way still brings the old one
  kept.set('renewed', { version: state.newer, at: Date.now() })
  const begin = () => location.reload()
  window.door ? window.door.bring().then(begin, begin) : begin()
  return true
}

/** The user wants to be sure that this is the newest. */
export async function checkForNews(tell) {
  document.activeElement?.blur()
  await Promise.all([again(), wait(600)]) // it should be seen that something happens
  if (state.newer) toast(t('有新版本。等没发完的内容处理好，页面会自动更新', 'There is a new version. The page takes it once nothing is on its way any more.'))
  else if (tell && state.link === 'online') toast(t('已经是最新的', 'This is the newest.'))
}

export function route() {
  const [, name, key] = /^#(\w*)=?(.*)$/.exec(location.hash) || [null, '', '']
  let value = key
  try { value = decodeURIComponent(key) } catch { /* as it is */ }
  if (state.locked && view?.lock && name !== 'pair') return // where to go is seen when it is open
  const next = name === 'pair' && !window.door ? () => pairing(value) : !state.paired ? () => pairing() : state.locked ? locked : { s: () => chat(value), t: () => screen(value), new: create, settings }[name] || home
  if (renew()) return
  view?.end?.()
  closeSheet?.()
  uncover(true)
  view = next()
  app.querySelector('.view')?.remove()
  app.prepend(view.el)
}

// Several changes at once are drawn once, and none while a finger is down: a button that is replaced under it does nothing.
let due = false
export let finger = false
export function refresh() {
  if (due) return
  due = true
  const draw = () => {
    if (finger) return setTimeout(draw, 50)
    due = false
    view?.update?.()
  }
  requestAnimationFrame(draw)
}
let lifted
addEventListener('pointerdown', () => { clearTimeout(lifted); finger = true }, true)
for (const name of ['pointerup', 'pointercancel']) addEventListener(name, () => { lifted = setTimeout(() => { finger = false }, 120) }, true)
