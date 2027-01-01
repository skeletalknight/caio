// Unsent text and messages on their way.
import { t } from './base.js'
import { follow, kept, running, state } from './state.js'
import { api, change, explain, lost, newOnce, unique, wait } from './server.js'
import { view } from './nav.js'
import { confirmation, toast } from './pieces.js'

// What has been written, said and attached, but not sent. It belongs to the session and not to the page that shows it, so files
// go on arriving while the user looks at something else. A session is known by the id of its conversation and by the place where
// it runs: a new one gets its id late, and /clear gives it another one. keys is what stands below the screen of the terminal.
const saved = kept.get('drafts')
const drafts = (saved.list || Object.entries(saved).map(([key, text]) => ({ id: key, at: key, text }))).map(d => ({ files: [], keys: { text: '' }, ...d }))

/** The draft for a session. All that turn out to be for it are joined, in own if that is given. */
export function draft(s, own) {
  const all = drafts.filter(d => d === own || s.i && d.id === s.i || running(s) && d.at === s.k)
  const d = own || all.shift() || { text: '', files: [], keys: { text: '' } }
  for (const v of all) {
    if (v === d) continue
    d.text = [v.text, d.text].filter(Boolean).join('\n')
    d.files.push(...v.files)
    d.sound ||= v.sound
    d.keys.text ||= v.keys.text
    d.keys.sound ||= v.keys.sound
    drafts.splice(drafts.indexOf(v), 1)
  }
  if (drafts.includes(d)) drafts.splice(drafts.indexOf(d), 1)
  drafts.push(d) // the last ones are kept
  d.id = s.i || ''
  if (running(s)) d.at = s.k
  return d
}

/** Takes a file out of its draft. */
export function forget(f) {
  for (const d of drafts) if (d.files.includes(f)) d.files.splice(d.files.indexOf(f), 1)
}

export function saveDrafts() {
  const list = drafts.map(d => ({ id: d.id, at: d.at, text: d.text, files: d.files.filter(f => f.path).map(({ path, name }) => ({ path, name })), keys: { text: d.keys.text } }))
  kept.set('drafts', { list: list.filter(d => d.text || d.files.length || d.keys.text).slice(-20) })
}

export const working = new Map() // recordings and files that are not where they should be yet, and since when: a new page would lose them

// Messages on their way. They outlive the conversation on the screen and even the page, because iOS ends it when it likes,
// and a closed session takes a while to open. Each has an id with which the server carries it out only once, so without an
// answer it is simply sent again.
const patience = 5 * 60e3
export const sending = (kept.get('sending').list || []).map(e => ({ ...e, note: '' }))
export const busy = () => sending.some(e => !e.sent) || !!document.querySelector('textarea:focus, input:focus') || [...working.values()].some(at => Date.now() - at < 30 * 60e3)
export const store = () => kept.set('sending', { list: sending.filter(e => !e.sent).map(({ el, note, ...e }) => e) })
export const same = (a, b) => a.k === b.k || !!a.i && a.i === b.i && a.c === b.c
const lanes = new Map() // one message after the other in each session, or they could overtake

export function drop(entry) {
  const i = sending.indexOf(entry)
  if (i >= 0) sending.splice(i, 1)
  entry.el?.remove()
  store()
}

export function run(entry) {
  entry.lane ||= sending.find(e => e !== entry && same(e.s, entry.s))?.lane || unique()
  lanes.set(entry.lane, (lanes.get(entry.lane) || Promise.resolve()).then(() => deliver(entry)).catch(e => giveBack(entry, explain(e))))
}

async function deliver(entry) {
  const tell = note => { entry.note = note; if (entry.el) entry.el.lastChild.textContent = note }
  const uncertain = t('连接中断，不确定消息有没有送达。请先看对话，再决定是否重发', 'The connection broke, so the message may have arrived. Look before you send it again.')
  for (let n = 0; sending.includes(entry) && state.paired;) { // it is no longer there if it was given back together with an earlier one
    if (!state.loaded) { await wait(300); continue }
    if (entry.tried && !entry.once.startsWith(state.boot + '.')) return giveBack(entry, uncertain)
    if (Date.now() - entry.at > patience) return giveBack(entry, entry.tried ? uncertain : t('消息没有及时送出，已放回输入框', 'The message could not be sent in time. It is back in the box.'))
    try {
      const s = follow(entry.s)
      if (s) entry.s = s
      else throw Object.assign(new Error('the session is no longer running'), { data: {} })
      const target = running(s) ? s.h : (tell(t('正在打开会话…', 'Opening the session…')), await awaken(entry))
      tell(t('发送中…', 'Sending…'))
      entry.tried = true
      store()
      await change('/api/act', { m: entry.s.m, action: { host: target, text: entry.text, files: entry.files?.map(f => f.path), join: entry.join } }, entry.once)
      entry.sent = Date.now()
      store()
      tell(entry.s.s === 'working' ? t('已送达，在排队', 'Delivered, in the queue') : t('已送达', 'Delivered'))
      // The CLIs do not record commands as messages, so they do not turn up in the conversation.
      setTimeout(() => drop(entry), /^\/[\w:-]+(\s|$)/.test(entry.text) ? 4000 : 2 * patience)
      return
    } catch (e) {
      if (e.message === 'locked') continue // it was not carried out, and goes on once the page is open again
      if (lost(e)) {
        tell(t('没有连接，会自动重试…', 'No connection, trying again…'))
        await wait(Math.min(1000 * ++n, 5000))
        continue
      }
      const other = e.message === 'there is unsent text in the prompt box' && view.shows?.(entry.s) && (e.data.screen?.draft || '…')
      if (other && await confirmation(t(`电脑上的输入框里有没发送的文字：“${other}”。你的消息会接在它后面一起发送。`, `The prompt box contains unsent text: “${other}”. Your message will be appended to it.`), t('一起发送', 'Send together'))) {
        Object.assign(entry, { join: true, once: newOnce(), tried: false, at: Date.now() })
        store()
        continue
      }
      return giveBack(entry, other ? '' : / was lost$| does not answer$|^the program has started again$/.test(e.message) ? uncertain : explain(e))
    }
  }
}

/** Opens a session that is not running and waits for its prompt box. */
async function awaken({ s, once }) {
  const refuse = text => { throw Object.assign(new Error(text), { data: {} }) }
  if (!s.i) refuse('the session is no longer running')
  const { host } = await change('/api/open', { m: s.m, cli: s.c, id: s.i }, once + '-open')
  for (let n = 0; n < 60; n++) {
    const now = await api(`/api/screen?m=${encodeURIComponent(s.m)}&host=${encodeURIComponent(host)}`).catch(() => null)
    if (now?.question) refuse('the session asks a question, answer it first')
    if (now?.ready) return host
    await wait(500)
  }
  refuse('the session did not take the text')
}

/** Puts a message back into the box, with those after it, which were written in the belief that it has arrived. */
function giveBack(entry, why) {
  const at = sending.indexOf(entry)
  if (at < 0) return
  const rest = sending.filter((e, i) => i >= at && !e.sent && e.lane === entry.lane), text = rest.map(e => e.text).filter(Boolean).join('\n'), files = rest.flatMap(e => e.files || [])
  entry.s = follow(entry.s) || entry.s // it may have another id by now
  const open = view.shows?.(entry.s), d = draft(entry.s, open ? view.draft() : undefined)
  d.text = [text, d.text].filter(Boolean).join('\n')
  d.files.unshift(...files)
  saveDrafts() // first, or it would exist nowhere for a moment
  if (open) view.drafted()
  rest.forEach(drop)
  if (why) toast(why, true)
}
