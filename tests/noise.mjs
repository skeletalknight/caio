// Compares the page's side of the sealed connection with published test vectors, those of github.com/flynn/noise for
// Noise_IK_25519_AESGCM_SHA256. So its numbers are the right ones and not just those that the program expects. caio uses the
// same steps with another curve, for which both sides rely on what the browser and Go come with.
import assert from 'node:assert/strict'
import { begin, curves, long, newKeys } from '../internal/web/door/noise.js'

const { subtle } = crypto
const bytes = hex => Uint8Array.from(Buffer.from(hex, 'hex')), hex = b => Buffer.from(b).toString('hex')
const counting = from => hex(Uint8Array.from({ length: 32 }, (_, i) => from + i))

async function pair(secret) {
  const privateKey = await subtle.importKey('pkcs8', bytes('302e020100300506032b656e04220420' + secret), 'X25519', false, ['deriveBits'])
  const base = await subtle.importKey('raw', bytes('09' + '00'.repeat(31)), 'X25519', true, [])
  const publicKey = await subtle.importKey('raw', await subtle.deriveBits({ name: 'X25519', public: base }, privateKey, 256), 'X25519', true, [])
  return { privateKey, publicKey }
}

const said = ['79656c6c6f777375626d6172696e65', '7375626d6172696e6579656c6c6f77'] // yellowsubmarine, submarineyellow
const sealed = ['80a75e75c8e8d2e9c2a6c7bc6e550c4997d6d2b45429a530821c4aa5d36f27', 'b8475410da62a98493d33a1e669f8f56dd8f61d449b53bd375299c3435424a']
const start = '358072d6365880d1aeea329adf9121383851ed21a28e3b75e965d0d2cd16625419d6fab175300a577115c701c41ed681373f0432f81d3bf8676bd05216cd1919'
const vectors = [
  ['', start + 'ba2eaa418fdd8e09ae59d7cf57869de42789c3b9ca915c2cacf009f9d0e4436e', '64b101b1d0be5a8704bd078f9895001fc03e8e9f9522f188dd128d9846d4846623c019a124da3f096e964fe624cf65db'],
  ['6e6f74736563726574', start + 'e61b75ccef0c0cf0b216fcdf371d0859ab50373f8c7b70a239f8cc8318e6075b', '64b101b1d0be5a8704bd078f9895001fc03e8e9f9522f188dd128d9846d48466bb50a12b50b0b1b43fc6725181315302'],
]
const own = await pair(counting(0)), computer = await pair(counting(1)), fresh = await pair(counting(32))
const publicKey = new Uint8Array(await subtle.exportKey('raw', computer.publicKey))
for (const [prologue, hello, answer] of vectors) {
  const talk = await begin(own, publicKey, bytes(prologue), { fresh, curve: curves[25519] })
  assert.equal(hex(talk.hello), hello)
  const spoilt = bytes(answer)
  spoilt[40] ^= 1
  await assert.rejects((await begin(own, publicKey, bytes(prologue), { fresh, curve: curves[25519] })).answer(spoilt), 'a changed answer is accepted')
  const { out, in: back } = await talk.answer(bytes(answer))
  assert.equal(hex(await out.seal(bytes(said[0]))), sealed[0])
  assert.equal(hex(await back.open(bytes(sealed[1]))), said[1])
  await assert.rejects(back.open(bytes(sealed[1])), 'a repeated message is accepted')
}
await assert.rejects(subtle.exportKey('pkcs8', own.privateKey), 'the key of the phone can be read')
for (let n = 0; n < 200; n++) {
  const pair = await newKeys(), whole = new Uint8Array(await subtle.exportKey('raw', pair.publicKey))
  assert.equal(hex(long(Uint8Array.of(2 + (whole[64] & 1), ...whole.subarray(1, 33)))), hex(whole))
  await assert.rejects(subtle.exportKey('pkcs8', pair.privateKey))
}
console.log('ok')
