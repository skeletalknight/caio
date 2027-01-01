// Requests to the user's computer over a sealed connection, which a server passes on without being able to read it. What
// the page asks for looks like fetch. The other end is internal/seal/http.go.
import { begin, join } from './noise.js'

const REQUEST = 1, CONTENT = 2, PACKED = 3, HEAD = 4, END = 5, BROKEN = 6
const VERSION = 1, PIECE = 60000
const text = new TextEncoder(), words = new TextDecoder()

const unpack = bytes => new Response(new Blob([bytes]).stream().pipeThrough(new DecompressionStream('deflate-raw'))).arrayBuffer().then(b => new Uint8Array(b))
const gone = () => new TypeError('the connection was lost')

/** One connection, from the handshake to its end. */
class Link {
  constructor({ address, computer, keys }, patience) {
    this.heard = Date.now()
    this.count = 0
    this.asked = new Map()
    this.sending = Promise.resolve() // messages leave in the order of their numbers
    this.ready = new Promise((done, failed) => {
      const socket = this.socket = new WebSocket(address)
      socket.binaryType = 'arraybuffer'
      let shaken, reading = Promise.resolve()
      const late = setTimeout(() => this.end(), patience)
      this.end = () => {
        if (this.over) return
        this.over = true
        clearTimeout(late)
        socket.close()
        failed(gone())
        for (const a of this.asked.values()) a.fail(gone())
        this.asked.clear()
      }
      const guarded = f => f.catch(e => { this.problem ||= e; this.end() })
      socket.onopen = () => guarded((async () => {
        shaken = await begin(keys, computer, text.encode('caio 1'))
        socket.send(join(Uint8Array.of(VERSION), shaken.hello))
      })())
      socket.onmessage = ({ data }) => {
        this.heard = Date.now()
        reading = guarded(reading.then(async () => {
          if (this.over) return
          if (this.ciphers) return this.take(await this.ciphers.in.open(new Uint8Array(data)))
          this.ciphers = await shaken.answer(new Uint8Array(data))
          clearTimeout(late)
          done()
        }))
      }
      socket.onclose = socket.onerror = () => reading.then(() => { // what has arrived before still counts
        if (shaken && !this.ciphers) this.problem ||= new Error('the computer did not accept the key') // or it is another one
        this.end()
      })
    })
    this.ready.catch(() => {})
  }

  send(kind, id, rest) {
    if (this.over) return
    const message = new Uint8Array(5 + rest.length)
    message[0] = kind
    new DataView(message.buffer).setUint32(1, id)
    message.set(rest, 5)
    const sealed = this.ciphers.out.seal(message)
    this.sending = this.sending.then(async () => { const s = await sealed; if (!this.over) this.socket.send(s) }).catch(this.end)
  }

  async take(message) {
    const kind = message[0], asked = this.asked.get(new DataView(message.buffer, message.byteOffset).getUint32(1)), rest = message.subarray(5)
    if (!asked) return // nobody waits for it any more
    if (kind === HEAD) asked.head(JSON.parse(words.decode(rest)))
    else if (kind === CONTENT) asked.piece(rest)
    else if (kind === PACKED) asked.piece(await unpack(rest))
    else if (kind === END) asked.end()
  }

  ask(path, { method = 'GET', body, signal, open } = {}) {
    return new Promise((done, failed) => {
      const id = ++this.count
      let to, answered
      const forget = () => { this.asked.delete(id); signal?.removeEventListener('abort', stop); if (this.old && !this.asked.size) this.end() }
      const stop = () => { this.send(BROKEN, id, new Uint8Array(0)); fail(signal?.reason || gone()) }
      const fail = e => { forget(); answered ? to.error(e) : failed(e) }
      const content = new ReadableStream({ start(c) { to = c }, cancel: () => { if (this.asked.has(id)) { this.send(BROKEN, id, new Uint8Array(0)); forget() } } })
      this.asked.set(id, {
        fail,
        head: ({ status, headers }) => { answered = true; done(new Response([204, 304].includes(status) ? null : content, { status, headers })) },
        piece: bytes => to.enqueue(bytes),
        end: () => { forget(); answered ? to.close() : failed(gone()) },
      })
      if (signal?.aborted) return stop()
      signal?.addEventListener('abort', stop)
      if (body) for (let bytes = text.encode(body), at = 0; at < bytes.length; at += PIECE) this.send(CONTENT, id, bytes.subarray(at, at + PIECE))
      this.send(REQUEST, id, text.encode(JSON.stringify({ method, path, open })))
    })
  }
}

/** The way to one computer. It connects when it is needed. */
export class Channel {
  /** home: the address of the server that passes the connection on, the public key of the computer, and the keys of this phone */
  constructor(home, patience = 15000) {
    this.home = home
    this.patience = patience
  }

  async fetch(path, options) {
    const link = this.link && !this.link.over ? this.link : this.link = new Link(this.home, this.patience)
    await link.ready
    return link.ask(path, options)
  }

  /** Uses a new connection from now on. What is still on its way on the old one may arrive. */
  renew() {
    const old = this.link
    this.link = null
    if (!old || old.over) return
    old.old = true
    if (!old.asked.size) old.end()
  }

  /** When something has arrived last, or 0 without a connection. */
  get heard() { return this.link && !this.link.over ? this.link.heard : 0 }
}
