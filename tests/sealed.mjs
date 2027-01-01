// A phone for the tests that reaches its computer through a server it does not trust. It uses the scripts of the page for
// that, and reads one request per line and answers each with one line of JSON.
//   node tests/sealed.mjs <address> <public key of the computer>
import { createInterface } from 'node:readline'
import { Channel } from '../internal/web/door/channel.js'
import { long, newKeys } from '../internal/web/door/noise.js'

const [address, key] = process.argv.slice(2)
const phone = { address, computer: long(Uint8Array.from(Buffer.from(key, 'base64url'))), keys: await newKeys() }
let channel = new Channel(phone, 8000)
const streams = new Map()

async function carry({ path, method = 'GET', body, open, first, keep, renew, crowd }) {
  if (renew) return channel.renew() || {}
  if (crowd) { // others, who say something and then stay
    const all = Array.from({ length: crowd }, () => new Channel(phone, 25000))
    await Promise.all(all.map(async c => { c.home = { ...phone, keys: await newKeys() }; await c.fetch('/api/settings').catch(() => {}) }))
    await new Promise(done => setTimeout(done, 500))
    return all.filter(c => c.heard).length
  }
  if (keep && streams.has(keep)) { // the next piece of an answer that is still coming
    const { done, value } = await streams.get(keep).read()
    return { done, text: done ? '' : Buffer.from(value).toString() }
  }
  const stop = new AbortController(), r = await channel.fetch(path, { method, body, open, signal: stop.signal })
  const about = { status: r.status, headers: Object.fromEntries(r.headers) }
  if (keep) return streams.set(keep, r.body.getReader()), about
  if (!first) return { ...about, body: Buffer.from(await r.arrayBuffer()).toString('base64') }
  let text = ''
  const words = new TextDecoder()
  for await (const piece of r.body) if ((text += words.decode(piece, { stream: true })).includes('\n')) break
  return { ...about, text }
}
for await (const line of createInterface({ input: process.stdin })) {
  const asked = JSON.parse(line)
  carry(asked).then(ok => ({ ok: ok ?? null }), e => ({ error: e.message || String(e), problem: channel.link?.problem?.name })).then(r => console.log(JSON.stringify({ id: asked.id, ...r })))
}
process.exit()
