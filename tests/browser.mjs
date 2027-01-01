// Lets the tests use the page in a real browser: it reads one command per line and answers each with one line of JSON.
//   node tests/browser.mjs <directory for the profile> <host name> <port>
// All names that end with "example" lead to this computer. The browser has a virtual authenticator, which recognises its owner until told otherwise.
import { spawn } from 'node:child_process'
import { createInterface } from 'node:readline'
import { writeFileSync } from 'node:fs'

const [dir, name, port] = process.argv.slice(2)
const chrome = spawn(process.env.CHROME, ['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${dir}`, '--host-resolver-rules=MAP *.example 127.0.0.1',
  '--ignore-certificate-errors', '--use-fake-device-for-media-stream', '--use-fake-ui-for-media-stream', '--autoplay-policy=no-user-gesture-required', '--no-first-run', '--no-proxy-server', '--disable-background-networking', '--disable-component-update', '--disable-sync', 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] })
process.on('exit', () => chrome.kill())
const address = await new Promise(done => createInterface({ input: chrome.stderr }).on('line', l => { const m = /listening on (ws:\S+)/.exec(l); if (m) done(m[1]) }))
const socket = new WebSocket(address)
await new Promise(done => { socket.onopen = done })
let count = 0, session
const waiting = new Map(), problems = []
socket.onmessage = e => {
  const m = JSON.parse(e.data)
  if (m.id) { const [done, failed] = waiting.get(m.id); m.error ? failed(new Error(m.error.message)) : done(m.result) }
  else if (m.method === 'Runtime.exceptionThrown') problems.push(m.params.exceptionDetails.exception?.description || m.params.exceptionDetails.text)
}
const call = (method, params = {}) => new Promise((done, failed) => { waiting.set(++count, [done, failed]); socket.send(JSON.stringify({ id: count, method, params, sessionId: session })) })
const { targetId } = await call('Target.createTarget', { url: 'about:blank' })
session = (await call('Target.attachToTarget', { targetId, flatten: true })).sessionId
for (const domain of ['Page', 'Runtime', 'Network']) await call(domain + '.enable')
await call('Emulation.setDeviceMetricsOverride', { width: 390, height: 844, deviceScaleFactor: 2, mobile: true })
await call('Emulation.setTouchEmulationEnabled', { enabled: true })
await call('Emulation.setFocusEmulationEnabled', { enabled: true })
await call('WebAuthn.enable')
const { authenticatorId } = await call('WebAuthn.addVirtualAuthenticator', { options: { protocol: 'ctap2', transport: 'internal', hasResidentKey: true, hasUserVerification: true, isUserVerified: true } })

// The option of Chrome for the language has no effect on every system.
const become = userAgent => call('Network.setUserAgentOverride', { userAgent, acceptLanguage: process.env.PAGE_LANGUAGE || 'zh-CN' })
await become((await call('Runtime.evaluate', { expression: 'navigator.userAgent' })).result.value)

const media = { 'prefers-reduced-motion': 'no-preference' } // some computers have it set
const prefer = more => call('Emulation.setEmulatedMedia', { features: Object.entries(Object.assign(media, more)).map(([name, value]) => ({ name, value })) })
await prefer({})

const evaluate = async js => {
  const r = await call('Runtime.evaluate', { expression: js, awaitPromise: true, returnByValue: true })
  if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
  return r.result.value
}
const commands = {
  open: url => call('Page.navigate', { url }),
  reload: () => call('Page.reload'),
  /** Runs a script in every page before its own ones. */
  before: source => call('Page.addScriptToEvaluateOnNewDocument', { source }),
  js: evaluate,
  /** Forgets all that a site has kept, except the passkeys: what another app on the same phone starts with. */
  async forget(site) {
    await call('Page.navigate', { url: 'about:blank' })
    await call('Storage.clearDataForOrigin', { origin: new URL(site).origin, storageTypes: 'all' })
  },
  /** Taps the button with this text, where a finger would. */
  async tap(text) {
    // Nobody taps what is still sliding in, or lies under something else.
    const where = () => evaluate(`(() => { const el = [...document.querySelectorAll('button')].find(b => b.textContent.trim() === ${JSON.stringify(text)}); if (!el) return null; el.scrollIntoView({ block: 'nearest' }); const r = el.getBoundingClientRect(), x = r.x + r.width / 2, y = r.y + r.height / 2; return { x, y, there: el.contains(document.elementFromPoint(x, y)) } })()`)
    let at = await where()
    for (let n = 0, before; at && n < 100 && !(at.there && at.x === before?.x && at.y === before?.y); n++) {
      before = at
      await new Promise(done => setTimeout(done, 50))
      at = await where()
    }
    if (!at) return false
    await call('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x: at.x, y: at.y }] })
    await call('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    return true
  },
  /** Pulls the list down by so many pixels. */
  async pull(far) {
    const at = y => [{ x: 200, y: 260 + y }]
    await call('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: at(0) })
    for (let y = 10; y <= far; y += 10) await call('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: at(y) })
    await new Promise(done => setTimeout(done, 100))
  },
  /** Spreads two fingers, from a distance to another. */
  async pinch([from, to]) {
    const at = d => [{ x: 195 - d / 2, y: 400, id: 1 }, { x: 195 + d / 2, y: 400, id: 2 }]
    await call('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: at(from) })
    for (let n = 1; n <= 10; n++) await call('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: at(from + (to - from) * n / 10) })
    await call('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
  },
  release: () => call('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] }),
  size: ([width, height, deviceScaleFactor = 1, mobile = false]) => call('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor, mobile }),
  /** The colours the phone is set to: light or dark. */
  system: colours => prefer({ 'prefers-color-scheme': colours }),
  /** Whether it is set to move less: reduce or no-preference. */
  motion: wish => prefer({ 'prefers-reduced-motion': wish }),
  /** Says which phone it is. */
  agent: become,
  owner: there => call('WebAuthn.setUserVerified', { authenticatorId, isUserVerified: there }),
  /** Taps the button with this label. */
  async press(label) {
    const at = await evaluate(`(() => { const el = [...document.querySelectorAll('button')].find(b => b.getAttribute('aria-label') === ${JSON.stringify(label)} && b.offsetParent); if (!el) return null; const r = el.getBoundingClientRect(); return { x: r.x + r.width / 2, y: r.y + r.height / 2 } })()`)
    if (!at) return false
    await call('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [at] })
    await call('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
    return true
  },
  shot: async file => writeFileSync(file, Buffer.from((await call('Page.captureScreenshot')).data, 'base64')),
  problems: () => problems.splice(0),
}
console.log(JSON.stringify({ ok: `https://${name}:${port}` }))
for await (const line of createInterface({ input: process.stdin })) {
  const [what, value] = JSON.parse(line)
  try { console.log(JSON.stringify({ ok: await commands[what](value) ?? null })) } catch (e) { console.log(JSON.stringify({ error: e.message })) }
}
process.exit()
