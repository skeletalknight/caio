// The page a phone sees that is not paired yet.
import { h, logo, t } from './base.js'
import { state } from './state.js'
import { api, begin, explain } from './server.js'
import { go, route } from './nav.js'
import { installed } from './settings.js'
import { vouch } from './lock.js'
import { run, sending } from './outbox.js'

export function pairing(code) {
  const say = h('p', null, code ? t('正在配对…', 'Pairing…') : t('在电脑上运行 caio phone，然后用相机扫描二维码。', 'Run “caio phone” on the computer and scan the code with the camera.'))
  const kind = /iPhone|iPad|Android|Mac|Windows|Linux/.exec(navigator.userAgent)?.[0] || 'phone'
  const pair = passkey => api('/api/pair', { code, name: installed() && /iPhone|iPad/.test(kind) ? t(`${kind}（主屏幕）`, `${kind} (home screen)`) : kind, ...passkey }).then(() => {
    const waiting = state.paired ? [] : sending.filter(e => !e.sent) // they have stopped
    state.paired = true
    history.replaceState(null, '', '/')
    route()
    begin()
    waiting.forEach(run)
  }, e => {
    // Safari has used up the code, and the app on the home screen does not have its cookie. But the passkey is the same for both.
    const asked = e.data?.again
    if (field) field.hidden = !!asked
    if (asked) offer(t('这部手机已经用这个链接配对过。确认是你本人，就能在这里登录，不用再扫码。', 'This phone has been paired with this link before. Show that it is you, and you need not scan another code.'), t('确认', 'Confirm'), () => vouch(asked).then(pair, () => failed(t('没有确认成功，请再试一次。', 'This did not work. Try again.'))))
    else if (passkey) failed(explain(e))
    else say.textContent = explain(e) + t('。请在电脑上重新运行 caio phone。', ' Run “caio phone” again on the computer.')
  })
  const button = h('button', { class: 'primary', hidden: true })
  const offer = (text, label, act) => {
    say.textContent = text
    button.textContent = label
    button.hidden = false
    button.onclick = () => { button.hidden = true; act() }
  }
  const failed = why => offer(why, t('重试', 'Try again'), () => pair())
  if (code) pair()
  // The camera opens Safari, and what is paired there does not count for the app on the home screen.
  const link = h('input', { type: 'text', placeholder: 'https://…/#pair=…', autocapitalize: 'off', autocorrect: 'off', spellcheck: 'false' })
  const field = installed() && h('div', { class: 'link', hidden: !!code }, h('p', null, t('也可以把 caio phone 显示的链接粘贴到这里：', 'Or paste the link that “caio phone” shows:')), h('div', { class: 'find' }, link),
    h('button', { class: 'primary', onclick: () => { const c = link.value.trim().split('#pair=').pop(); if (c) go('pair', c, true) } }, t('配对', 'Pair')))
  const add = !installed() && /iPhone|iPad/.test(navigator.userAgent) && h('p', { class: 'hint' }, t('配对后，用 Safari 的分享按钮“添加到主屏幕”，就能像应用一样打开，也能接收通知。', 'Afterwards use “Add to Home Screen” in the share menu of Safari. It then opens like an app and can notify you.'))
  return { el: h('main', { class: 'view blank' }, logo(), say, button, field, add), update() {}, end() {} }
}
