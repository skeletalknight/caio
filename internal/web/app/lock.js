// The page opens only for the owner of the phone.
import { base64, bytes, h, logo, t } from './base.js'
import { state } from './state.js'
import { api, connect, disconnect, explain, heard, linked } from './server.js'
import { route } from './nav.js'

// The program decides whether the page is locked, see lock.go. It has to know that somebody is there, because the page also
// asks for news by itself.
export let used = Date.now()
let appeared = used, told = 0
for (const name of ['pointerdown', 'keydown', 'input']) {
  addEventListener(name, () => {
    used = Date.now()
    if (!state.idle || state.locked || used - told < Math.min(20e3, state.idle * 300)) return
    told = used
    api('/api/used', {}).catch(() => { told = 0 })
  }, true)
}

for (const [target, name] of [[document, 'visibilitychange'], [window, 'pageshow'], [window, 'online']]) {
  target.addEventListener(name, () => {
    if (document.hidden) return
    appeared = Date.now()
    if (state.locked) return
    if (state.idle && Date.now() - used > state.idle * 1e3) return lock() // before the program says so
    if (state.paired && Date.now() - heard > 4000) connect()
  })
}

export function lock() {
  if (state.locked || !state.paired) return
  disconnect()
  Object.assign(state, { locked: true, loaded: false, machines: [] })
  state.sessions.clear()
  document.querySelector('.toast')?.remove()
  route()
  linked()
}

const face = /iPhone|iPad/.test(navigator.userAgent) ? t('面容 ID', 'Face ID') : t('指纹、面容或锁屏密码', 'your finger, face or screen lock')

/** Asks the phone who is holding it. The first time it makes the passkey for that. */
export async function vouch(c) {
  if (!window.PublicKeyCredential) throw new Error(t('这个浏览器不能解锁。请更新系统，或换用 Safari、Chrome', 'This browser cannot unlock the page. Update the system, or use Safari or Chrome.'))
  if (c.rp !== location.hostname) throw new Error(t(`请从 https://${c.rp} 打开`, `Open the page at https://${c.rp}`))
  const options = { challenge: bytes(c.challenge), timeout: 60000 }, signal = AbortSignal.timeout(65000) // it may never ask
  if (c.create) {
    const { rawId, response } = await navigator.credentials.create({ signal, publicKey: { ...options, rp: { id: c.rp, name: 'caio' }, user: { id: bytes(c.user), name: 'caio ' + c.name, displayName: 'caio ' + c.name },
      pubKeyCredParams: [{ type: 'public-key', alg: -7 }], authenticatorSelection: { authenticatorAttachment: 'platform', residentKey: 'preferred', userVerification: 'required' } } })
    return { id: base64(rawId), client: base64(response.clientDataJSON), auth: base64(response.getAuthenticatorData()), key: base64(response.getPublicKey()) }
  }
  const { rawId, response } = await navigator.credentials.get({ signal, publicKey: { ...options, rpId: c.rp, userVerification: 'required', allowCredentials: [{ type: 'public-key', id: bytes(c.cred), transports: ['internal'] }] } })
  return { id: base64(rawId), client: base64(response.clientDataJSON), auth: base64(response.authenticatorData), signature: base64(response.signature) }
}

export function locked() {
  const about = h('p'), note = h('p', { class: 'hint', role: 'status' }), button = h('button', { class: 'primary', disabled: true, onclick: () => open(true) }, t('解锁', 'Unlock'))
  let asked, at = 0, running = false, over = false
  let tried = Date.now() - appeared > 5000 // it was locked because nobody has been there
  // The question is fetched before it is needed: browsers want the phone to be asked right after the tap.
  const prepare = async () => {
    try {
      asked = await api('/api/challenge', {})
      at = Date.now()
      about.textContent = asked.create ? t(`为了安全，打开 caio 需要${face}。请先设置一次。`, `To keep others out, caio opens with ${face}. Set this up once.`) : t('caio 已锁定', 'caio is locked')
      button.textContent = asked.create ? t('设置', 'Set up') : t('解锁', 'Unlock')
    } catch (e) {
      asked = null
      if (e.message === 'there is no lock') return opened()
      note.textContent = explain(e)
    }
    button.disabled = false
  }
  const open = async byHand => {
    if (running || over) return
    running = true
    note.textContent = ''
    try {
      if (!asked || Date.now() - at > 90e3) await prepare()
      if (asked) {
        const { open } = await api('/api/unlock', await vouch(asked))
        if (open) window.door.opened(open)
        return opened()
      }
    } catch (e) {
      // The phone does not tell whether the user has cancelled or something is missing.
      const silent = ['NotAllowedError', 'AbortError', 'TimeoutError', 'InvalidStateError'].includes(e.name)
      if (byHand || !silent) note.textContent = !silent ? explain(e) : asked.create ? t('没有设置成功。请确认手机设了锁屏密码，并在系统设置里打开了 iCloud 钥匙串，再试一次。', 'This did not work. Check that the phone has a passcode and that iCloud Keychain is on, then try again.') : t('没有解锁，请再试一次', 'Not unlocked. Try again.')
    }
    running = false
    button.disabled = true
    await prepare()
  }
  const opened = () => {
    if (over) return
    used = told = Date.now()
    state.locked = false
    connect()
    route()
  }
  // Once without a tap whenever the page appears, but not again after the user has cancelled.
  const auto = () => {
    if (document.hidden) { if (!running) tried = false; return }
    if (tried || !asked || asked.create || !document.hasFocus()) return
    tried = true
    open(false)
  }
  addEventListener('focus', auto)
  document.addEventListener('visibilitychange', auto)
  prepare().then(auto)
  return { el: h('main', { class: 'view blank' }, logo(), about, button, note), lock: true, end: () => { over = true; removeEventListener('focus', auto); document.removeEventListener('visibilitychange', auto) } }
}
