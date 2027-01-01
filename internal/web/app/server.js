// The connection to the program: requests, and the stream of news.
import { h, t } from './base.js'
import { state } from './state.js'
import { lock } from './lock.js'
import { refresh, renew, route } from './nav.js'

const { door } = window // there is one if the computer is reached through a server that is not trusted, see ../door

/** Like fetch, for what the program has. Behind a door it goes over the sealed connection. */
export const send = door ? door.fetch : (path, options) => fetch(path, options)

const problems = {
  'the question has changed': t('屏幕上的问题已经变了，请看最新的内容再选', 'The question has changed. Look at it again.'),
  'the session asks a question, answer it first': t('会话正在提问，请先回答', 'The session asks a question. Answer it first.'),
  'the session did not take the text': t('会话没有接收文字，可以看看终端画面', 'The session did not take the text. Look at its screen.'),
  'the message is in the prompt box, but was not sent': t('消息已填进输入框，但没能发出，可以看看终端画面', 'The message is in the prompt box, but was not sent.'),
  'the session is no longer running': t('会话已经结束', 'The session has ended.'),
  'the session is open in another terminal': t('它正在电脑的另一个终端里运行', 'It is running in another terminal.'),
  'connecting': t('正在连接，可能在更新那边的 caio', 'Connecting, perhaps sending the new version of caio'),
  'this machine is not connected': t('这台机器没有连接', 'This machine is not connected.'),
  'this machine only lets you watch': t('这台机器只允许查看', 'This machine only lets you watch.'),
  'the pairing code is wrong or has expired': t('配对码不对或已过期', 'The pairing code is wrong or has expired.'),
  'the choice could not be reached': t('没能选中这一项，可以看看终端画面', 'The choice could not be reached. Look at the screen.'),
  'there is unsent text in the prompt box': t('电脑上的输入框里还有没发出的文字', 'There is unsent text in the prompt box.'),
  'this conversation is gone': t('这个会话已经不在了', 'This conversation is gone.'),
  'the program has started again': t('caio 刚刚重新启动，不确定这次操作有没有执行。请看最新的状态', 'caio has just started again, so this may have been carried out. Look at the present state.'),
  'the message is empty': t('消息是空的', 'The message is empty.'),
  'the machine does not answer': t('这台机器没有响应', 'The machine does not answer.'),
  'the device no longer accepts notifications': t('这台设备不再接收通知，请重新开启', 'This device no longer accepts notifications. Turn them on again.'),
  'the request does not come from this page, check the address in caio phone --url': t('打开的地址和 caio phone --url 设置的不一致', 'The address differs from the one in caio phone --url.'),
  'unknown host name, set it with caio phone --url': t('这个域名还没有用 caio phone --url 设置', 'This name has not been set with caio phone --url.'),
  'the passkey was not accepted': t('验证没有通过，请再试一次', 'This was not accepted. Try again.'),
  'this took too long, try again': t('等得太久了，请再试一次', 'This took too long. Try again.'),
  'locked': t('页面已锁定', 'The page is locked.'),
  'this machine does not recognise speech': t('没有能识别语音的机器在线', 'No machine that recognises speech is connected.'),
  'recognising speech took too long': t('识别用时太久，请说短一些', 'This took too long. Say less at a time.'),
  'nothing was recorded': t('没有录到声音', 'Nothing was recorded.'),
  'the file is larger than 50 MB': t('文件超过 50 MB', 'The file is larger than 50 MB.'),
  'this file has not been sent': t('文件已经不在那台机器上，请重新添加', 'The file is no longer on that machine. Add it again.'),
  'this file is gone': t('文件已经不在了', 'This file is gone.'),
  'this file was not offered': t('文件已经移动或被替换，请重新打开这个会话', 'The file has been moved or replaced. Open the session again.'),
  'this device has not allowed notifications': t('这台设备还没有允许通知', 'This device has not allowed notifications.'),
}
/** Whether there was no answer at all. Then nobody knows if the request has arrived. */
export const lost = e => !!e.silent
/** Whether it may work a little later. */
export const passing = e => lost(e) || /^(connecting|locked)$| is not connected$| was lost$| does not answer$/.test(e.message)
export const explain = e => problems[e.message] || (/^the command that recognises speech has failed/.test(e.message) ? t('电脑上的语音识别没有成功', 'Speech recognition on the computer has failed') : '') || (/ is not connected$/.test(e.message) ? t('要经过的机器没有连接', 'A machine on the way is not connected') : /^unknown request/.test(e.message) ? t('那台机器上的 caio 版本太旧，请先更新', 'The caio on that machine is too old. Update it first.') : lost(e) ? t('网络不通，请重试', 'No connection. Try again.') : e.message)

export const unique = () => [...crypto.getRandomValues(new Uint8Array(16))].map(b => b.toString(16).padStart(2, '0')).join('')
export const wait = ms => new Promise(done => setTimeout(done, ms))

export async function api(path, body, options = {}) {
  const r = await send(path, {
    ...(body ? { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify(body) } : {}),
    signal: AbortSignal.timeout(options.timeout || 45000),
  }).catch(e => { throw Object.assign(new Error(e.message), { silent: true }) })
  const data = await r.json().catch(() => null)
  if (path !== '/api/pair') refused(r.status)
  if (!r.ok || !data) throw Object.assign(new Error(data?.error || r.statusText), data?.error ? { data } : { silent: true }) // or a web server in front has answered
  return data
}

function refused(status) {
  if (status === 401) {
    state.paired = false
    door ? door.unpaired() : route()
    linked()
  }
  if (status === 423) lock()
}

// The program remembers these ids to carry out nothing twice, but not longer than it runs. So they begin with what tells
// one run from the next.
export const newOnce = () => state.boot + '.' + unique()

/** Sends a request that must count once, again if the connection breaks before the answer. */
export async function change(path, body, once = newOnce()) {
  for (let n = 0; ; n++) {
    try {
      return await api(path, { ...body, once })
    } catch (e) {
      if (e.data || n === 2) throw e
      await wait(800 * (n + 1))
    }
  }
}

export const act = async (s, action) => (await change('/api/act', { m: s.m, action: { host: s.h, ...action } })).screen

/** Connects, unless the page has to be unlocked first. */
export async function begin() {
  await api('/api/lock').then(d => { if (d.locked) lock() }, () => {})
  if (state.paired && !state.locked) connect()
}

let stream, arrived = () => {}
export let heard = 0 // when the program was heard last
export function connect() {
  stream?.abort()
  if (door && Date.now() - door.heard() > 3000) door.renew() // the connection can look alive although it is not
  heard = Date.now()
  const mine = stream = new AbortController()
  listen(mine.signal).catch(() => {}).then(() => {
    if (mine.signal.aborted) return
    state.link = 'connecting'
    linked()
    refresh()
    door?.missing().then(what => { if (state.link !== 'online') { state.missing = what; linked(); refresh() } })
    setTimeout(() => { if (mine === stream && !mine.signal.aborted && state.paired && !state.locked) connect() }, 2000)
  })
}

/** Takes in the news until the connection ends. */
async function listen(signal) {
  const r = await send('/api/events', { signal, stream: true })
  if (!r.ok) return refused(r.status)
  const from = r.body.getReader(), words = new TextDecoder()
  for (let rest = ''; ;) {
    const { done, value } = await from.read()
    if (done || signal.aborted) return
    const lines = (rest + words.decode(value, { stream: true })).split('\n')
    rest = lines.pop()
    for (const line of lines) if (line.startsWith('data: ')) news(JSON.parse(line.slice(6)))
  }
}

function news(d) {
  heard = Date.now()
  state.link = 'online'
  state.missing = ''
  if (d.locked) return lock()
  if (d.all) {
    state.idle = d.idle
    state.sessions.clear()
    state.newer = state.version && state.version !== d.version ? d.version : ''
    if (renew()) return
    state.boot = d.boot
    state.loaded = true
    arrived()
  }
  if (d.machines) state.machines = d.machines
  for (const m of d.machines || []) if (m.id) state.ids[m.name] = m.id
  for (const s of d.set || []) state.sessions.set(s.k, s)
  for (const k of d.delete || []) state.sessions.delete(k)
  const back = !line.hidden
  linked()
  if (back || d.all || d.machines || d.set || d.delete) refresh() // the others only say that the connection is alive
}

/** Connects again, and waits until everything has arrived, or for a while. */
export const again = () => new Promise(done => {
  arrived = done
  setTimeout(done, 8000)
  connect()
})

export const line = h('div', { class: 'offline', role: 'status' }) // shown over every page while there is no connection

// iOS cuts connections in the background, and they can look alive afterwards.
export const linked = () => {
  line.hidden = state.link === 'online' || !state.paired || !state.loaded
  about.textContent = trouble() || t('没有连接，正在重试…', 'No connection, trying again…')
}
/** What is known about a connection that does not come about. */
export const trouble = () => ({ computer: t('电脑没有连接，正在重试…', 'The computer is not connected, trying again…'), server: t('连不上服务器，正在重试…', 'The server cannot be reached, trying again…') })[state.missing]
const about = h('span')
line.append(h('span', { class: 'spin' }), about)
line.hidden = true
setInterval(() => {
  if (!state.paired || state.locked || document.hidden || Date.now() - heard < 25000) return
  state.link = 'connecting'
  linked()
  connect()
}, 3000)

export const disconnect = () => stream?.abort()
