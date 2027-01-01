// The way from a phone to the user's computer. This small page comes from a public place. It makes the sealed connection,
// gets the page itself through it, and starts that. So the page is always the one of the caio on the computer, and no
// server on the way can change it.
import { Channel } from './channel.js'
import { hash, join, long, newKeys } from './noise.js'

const zh = /^zh/i.test(navigator.language || 'zh')
const t = (chinese, english) => zh ? chinese : english
const own = navigator.standalone || matchMedia('(display-mode: standalone)').matches // opened from the home screen
const apple = /iPhone|iPad/.test(navigator.userAgent) || /Mac/.test(navigator.userAgent) && navigator.maxTouchPoints > 1
const box = document.getElementById('entry')

function el(tag, props, ...children) {
  const e = Object.assign(document.createElement(tag), props)
  e.append(...children.filter(Boolean))
  return e
}
function show(...children) {
  box.replaceChildren(el('img', { src: 'icon-192.png', alt: 'caio' }), ...children.filter(Boolean))
  box.hidden = false
}
const say = text => el('p', {}, text)
const spin = () => el('span', { className: 'spin' })
const button = (text, onclick, className = 'primary') => el('button', { className, onclick }, text)

// What belongs to the pairing: the address of the server, the public key of the computer, and the keys of this phone.
const store = (mode, act) => new Promise((done, failed) => {
  const open = indexedDB.open('caio', 1)
  open.onupgradeneeded = () => open.result.createObjectStore('door')
  open.onerror = () => failed(open.error)
  open.onsuccess = () => {
    const work = open.result.transaction('door', mode), asked = act(work.objectStore('door'))
    work.oncomplete = () => { open.result.close(); done(asked.result) }
    work.onabort = work.onerror = () => { open.result.close(); failed(work.error) }
  }
})
const load = () => store('readonly', s => s.get('home'))
const save = home => store('readwrite', s => s.put(home, 'home'))

const bytes = text => Uint8Array.from(atob(text.replace(/-/g, '+').replace(/_/g, '/')), c => c.charCodeAt(0))
const same = (a, b) => a.length === b.length && a.every((v, i) => v === b[i])

/** Reads what "caio phone" has put into the link: a code that works once, the key of the computer, and the server. Anything
 *  more than that is suspicious. */
async function read(link) {
  const [, code, key, host] = /^(?:https:\/\/[^#\s]+)?#pair=([0-9a-f]{32})\.([\w-]{44})\.([\w.:[\]-]+)$/.exec(link.trim()) || []
  if (!code) return null
  const short = bytes(key)
  const name = [...(await hash(join(new TextEncoder().encode('caio name '), short))).subarray(0, 10)].map(b => b.toString(16).padStart(2, '0')).join('')
  return { code, computer: long(short), address: `wss://${host}/to/${name}` }
}

let home, channel
const kept = { get: name => { try { return localStorage.getItem(name) } catch { return null } }, set: (name, value) => { try { localStorage.setItem(name, value) } catch { /* it can be forbidden */ } } }

// At most so many requests at the same time, as browsers do it. News wait for a long time and do not count.
let free = 10
const queue = []
async function turn(path, options) {
  if (path.startsWith('/api/events')) return channel.fetch(path, options)
  if (free) free--
  else await new Promise(done => queue.push(done))
  try {
    const r = await channel.fetch(path, options)
    return new Response(await r.blob(), { status: r.status, headers: r.headers })
  } finally {
    queue.length ? queue.shift()() : free++
  }
}

/** Like fetch, for what the computer has. */
const ask = (path, options = {}) => (options.stream ? channel.fetch : turn).call(channel, path, { ...options, open: kept.get('open') || undefined })

// The service worker has no connection of its own.
navigator.serviceWorker?.addEventListener('message', async e => {
  if (!e.data?.want || !channel) return
  const port = e.ports[0]
  try {
    const r = await ask(e.data.want), body = await r.arrayBuffer()
    port.postMessage({ status: r.status, headers: [...r.headers], body }, [body])
  } catch { port.postMessage(null) }
})

/** Waits until requests of this page go through the service worker. */
async function worker() {
  if (!navigator.serviceWorker) throw new Error(t('这个浏览器窗口不能保存网页。请不要用无痕模式，或换用 Safari、Chrome。', 'This browser window cannot keep a page. Leave private browsing, or use Safari or Chrome.'))
  const changed = new Promise(done => navigator.serviceWorker.addEventListener('controllerchange', done, { once: true }))
  await navigator.serviceWorker.register('sw.js', { updateViaCache: 'none' })
  const { active } = await navigator.serviceWorker.ready
  if (navigator.serviceWorker.controller) return
  active.postMessage({ claim: true })
  await changed
}

const at = (version, name) => new URL(`v/${version}/${name}`, document.baseURI).href

/** Gets the page that belongs to the caio on the computer, and keeps it. */
async function bring() {
  const r = await ask('/api/page')
  const d = await r.json()
  if (!r.ok) throw Object.assign(new Error(d.error), { status: r.status })
  const cache = await caches.open('caio-app-' + d.version)
  await Promise.all(Object.entries(d.files).map(([name, text]) => cache.put(at(d.version, name), new Response(text, { headers: { 'Content-Type': name.endsWith('.css') ? 'text/css; charset=utf-8' : 'text/javascript; charset=utf-8' } }))))
  const before = kept.get('version')
  kept.set('version', d.version)
  for (const name of await caches.keys()) if (name.startsWith('caio-app-') && name !== 'caio-app-' + d.version && name !== 'caio-app-' + before) await caches.delete(name)
  return d.version
}

async function start() {
  // From now on this page speaks with no other server.
  const { host } = new URL(home.address)
  document.head.append(el('meta', { httpEquiv: 'Content-Security-Policy', content: `connect-src 'self' https://${host} wss://${host}` }))
  const slow = setTimeout(() => show(spin(), say(t('正在连接你的电脑…', 'Connecting to your computer…'))), 300)
  try {
    await worker()
    let version = kept.get('version')
    if (!version || !await caches.open('caio-app-' + version).then(c => c.match(at(version, 'app.js')))) version = await bring()
    window.door = Object.freeze({ fetch: ask, renew: () => channel.renew(), heard: () => channel.heard, missing, bring, unpaired, opened: secret => kept.set('open', secret) })
    const style = el('link', { rel: 'stylesheet', href: at(version, 'style.css') })
    const styled = new Promise((done, failed) => { style.onload = done; style.onerror = () => failed(new TypeError('no style')) })
    document.head.append(el('script', { src: at(version, 'first.js') }), style)
    await styled
    await import(at(version, 'app.js'))
    clearTimeout(slow)
    box.remove()
  } catch (e) {
    clearTimeout(slow)
    console.error(e)
    if (e.status === 401) return unpaired()
    show(say(await reason(e)), button(t('重试', 'Try again'), () => location.reload()))
  }
}

/** What is missing for a connection, as far as it can be found out: the server, or the computer behind it. */
async function missing() {
  const there = await fetch(home.address.replace(/^wss/, 'https'), { signal: AbortSignal.timeout(8000) }).then(r => r.json()).catch(() => null)
  return !there ? 'server' : there.connected ? '' : 'computer'
}

async function reason(e) {
  if (!(e instanceof TypeError)) return e.message
  const what = await missing()
  if (what === 'server') return t('连不上服务器，请检查网络。', 'The server cannot be reached. Check the network.')
  if (what === 'computer') return t('电脑没有连接。请确认它开着、能上网，并运行一次 caio。', 'The computer is not connected. Check that it is on and online, and run caio there once.')
  return channel.link?.problem ? t('没能确认对面是你的电脑。请重试；还是不行，就在电脑上重新运行 caio phone，再扫一次码。', 'It could not be confirmed that this is your computer. Try again. If that does not help, run “caio phone” there again and scan the new code.') : t('连接断了，请重试。', 'The connection was lost. Try again.')
}

const paste = () => {
  const link = el('input', { type: 'text', placeholder: 'https://…/#pair=…', autocapitalize: 'off', spellcheck: false })
  link.setAttribute('autocorrect', 'off')
  return [el('small', {}, t('也可以把 caio phone 显示的链接粘贴到这里：', 'Or paste the link that “caio phone” shows:')), link, button(t('配对', 'Pair'), async () => {
    const invited = await read(link.value)
    invited ? pair(invited) : link.focus()
  })]
}

let out = false
function unpaired() {
  if (out) return // what was still on its way says the same, and somebody may be pasting a link already
  out = true
  document.getElementById('app').replaceChildren(el('i')) // not empty, which would mean that something has not arrived
  document.body.append(box)
  show(say(t('这台手机还没有配对，或已被移除。在电脑上运行 caio phone，然后用相机扫描二维码。', 'This phone is not paired, or not any more. Run “caio phone” on the computer and scan the code with the camera.')), ...paste())
}

async function pair(invited) {
  show(spin(), say(t('正在配对…', 'Pairing…')))
  const { code, computer, address } = invited
  try {
    await worker() // before the code is used up, in case this browser cannot keep the page
    home = { address, computer, code, keys: await newKeys() }
    channel = new Channel(home)
    const r = await channel.fetch('/api/pair', { method: 'POST', body: JSON.stringify({ code, name: /iPhone|iPad|Android|Mac|Windows|Linux/.exec(navigator.userAgent)?.[0] || 'phone' }) })
    if (!r.ok) {
      const { error } = await r.json()
      throw new Error(/wrong or has expired/.test(error) ? t('配对码不对或已过期。请在电脑上重新运行 caio phone。', 'The code is wrong or has expired. Run “caio phone” again on the computer.') : error)
    }
    // Nothing from an earlier pairing stays: its scripts could have been anybody's.
    try { localStorage.clear() } catch { /* it can be forbidden */ }
    for (const name of await caches.keys()) if (name.startsWith('caio-app-')) await caches.delete(name)
    await save(home)
    navigator.serviceWorker.controller?.postMessage({ alone: true })
    navigator.storage?.persist?.()
    history.replaceState(null, '', './')
    channel.renew() // the next connection is the one of a phone that is known
  } catch (e) {
    console.error(e)
    return show(say(e.name === 'NotSupportedError' ? t('这个浏览器太旧，请先更新系统。', 'This browser is too old. Update the system first.') : await reason(e)), button(t('重试', 'Try again'), () => pair(invited)))
  }
  window.door ? location.reload() : start() // the page cannot be started a second time
}

/** A link can come from anybody, and whoever is at its other end decides what this page does from then on. */
function sure(invited) {
  const { host } = new URL(invited.address)
  show(say(home ? t('这台手机已经配对过了。要改为和下面这个地址后面的电脑配对吗？', 'This phone is paired already. Pair it with the computer behind this address instead?') : t('要和这个地址后面的电脑配对吗？', 'Pair this phone with the computer behind this address?')),
    el('b', {}, host),
    say(t('只有你刚刚在自己的电脑上运行过 caio phone，才点配对。', 'Do so only if you have just run “caio phone” on your own computer.')),
    button(t('配对', 'Pair'), () => pair(invited)), home && button(t('不，打开原来的', 'No, open the one I have'), () => { history.replaceState(null, '', './'); location.reload() }, ''))
}

/** On an iPhone the app on the home screen keeps its own pairing, so the code is saved for it. */
function install(invited) {
  const step = (...parts) => el('li', {}, ...parts)
  const copy = button(t('复制链接，粘贴进去', 'copy the link and paste it there'), () => navigator.clipboard.writeText(location.href).then(() => { copy.textContent = t('已复制', 'Copied') }, () => {}), 'inline')
  show(say(t('再做两步，就能像应用一样使用，也能收到通知：', 'Two more steps, and caio opens like an app and can notify you:')),
    el('ol', {}, step(t('点 Safari 的分享按钮，选“添加到主屏幕”', 'Tap the share button of Safari and choose “Add to Home Screen”')), step(t('10 分钟内从主屏幕打开 caio，它会自动配对', 'Open caio from the home screen within 10 minutes. It pairs by itself'))),
    button(t('不用，就在这里打开', 'No, open it here'), () => pair(invited), ''),
    el('small', {}, t('如果它没有自动配对：', 'If it does not pair by itself: '), copy))
}

async function main() {
  if (window.top !== window) return // nobody may show this page inside of another one
  const invited = location.hash.startsWith('#pair=') ? await read(location.hash) : null
  if (!invited && location.hash.startsWith('#pair=')) history.replaceState(null, '', './')
  home = await load().catch(() => null)
  if (invited && !(home && home.code === invited.code && same(home.computer, invited.computer))) {
    if (apple && !own && !home) return install(invited)
    // The app on the home screen of an iPhone opens only what the user has put there with the steps above.
    return navigator.standalone && !home ? pair(invited) : sure(invited)
  }
  if (!home) return show(say(t('在电脑上运行 caio phone，然后用相机扫描二维码。', 'Run “caio phone” on the computer and scan the code with the camera.')), ...paste())
  if (invited) history.replaceState(null, '', './') // the home screen opens the address it was made with
  channel = new Channel(home)
  start()
}
main()
addEventListener('hashchange', () => { if (location.hash.startsWith('#pair=')) location.reload() })
