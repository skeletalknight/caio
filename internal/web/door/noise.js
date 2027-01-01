// The sealed connection to the user's computer: the Noise protocol framework (noiseprotocol.org), here
// Noise_IK_P256_AESGCM_SHA256, with the cryptography of the browser. The other end is internal/seal/seal.go.
const { subtle } = crypto
const text = new TextEncoder()
const none = new Uint8Array(0)

export const join = (...parts) => {
  const all = new Uint8Array(parts.reduce((n, p) => n + p.length, 0))
  let at = 0
  for (const p of parts) { all.set(p, at); at += p.length }
  return all
}
export const hash = async bytes => new Uint8Array(await subtle.digest('SHA-256', bytes))

async function mac(key, bytes) {
  return new Uint8Array(await subtle.sign('HMAC', await subtle.importKey('raw', key, { name: 'HMAC', hash: 'SHA-256' }, false, ['sign']), bytes))
}

/** Two new keys from the one so far and something that only both sides know. */
async function derive(key, secret) {
  const first = await mac(key, secret), one = await mac(first, Uint8Array.of(1))
  return [one, await mac(first, join(one, Uint8Array.of(2)))]
}

// Safari (18, for one) cannot store keys for X25519, which would be more usual. That one is for the tests: there are
// published numbers for it.
export const curves = { P256: { name: 'ECDH', namedCurve: 'P-256', size: 65 }, 25519: { name: 'X25519', size: 32 } }

/** The key of this phone. It cannot be read out, not even by this page. */
export const newKeys = (curve = curves.P256) => subtle.generateKey(curve, false, ['deriveBits'])
const publicOf = async pair => new Uint8Array(await subtle.exportKey('raw', pair.publicKey))

/** The long form of a public key that has come in 33 bytes: one of the two points of the curve with this x. */
export function long(short) {
  const p = 2n ** 256n - 2n ** 224n + 2n ** 192n + 2n ** 96n - 1n, b = 0x5ac635d8aa3a93e7b3ebbd55769886bc651d06b0cc53b0f63bce3c3e27d2604bn
  const hex = [...short.subarray(1)].map(v => v.toString(16).padStart(2, '0')).join(''), x = BigInt('0x' + hex)
  let y = 1n
  for (let base = (x ** 3n - 3n * x + b) % p, e = (p + 1n) / 4n; e; e >>= 1n, base = base * base % p) if (e & 1n) y = y * base % p
  if (y < 0n) y += p
  if (Number(y & 1n) !== (short[0] & 1)) y = p - y
  return join(Uint8Array.of(4), short.subarray(1), Uint8Array.from(y.toString(16).padStart(64, '0').match(/../g), v => parseInt(v, 16)))
}

/** One direction. Every message has a number, so one that is missing, repeated or changed is not accepted. */
class Cipher {
  static async with(key) {
    const c = new Cipher()
    c.key = await subtle.importKey('raw', key, 'AES-GCM', false, ['encrypt', 'decrypt'])
    c.count = 0
    return c
  }
  next(about) {
    const nonce = new Uint8Array(12)
    new DataView(nonce.buffer).setBigUint64(4, BigInt(this.count++))
    return { name: 'AES-GCM', iv: nonce, additionalData: about }
  }
  // The number is taken before anything is waited for: several messages can be on their way through here at the same time.
  seal(bytes, about = none) { return subtle.encrypt(this.next(about), this.key, bytes).then(b => new Uint8Array(b)) }
  open(bytes, about = none) { return subtle.decrypt(this.next(about), this.key, bytes).then(b => new Uint8Array(b)) }
}

/**
 * Begins a connection to the computer with this public key. Returns what has to be sent, and what reads the answer and
 * then returns the ciphers for both directions.
 */
export async function begin(own, computer, prologue, { fresh, curve = curves.P256 } = {}) {
  const theirs = bytes => subtle.importKey('raw', bytes, curve, true, [])
  const shared = async (pair, key) => new Uint8Array(await subtle.deriveBits({ name: curve.name, public: key }, pair.privateKey, 256))
  const name = text.encode(`Noise_IK_${curve.namedCurve ? 'P256' : '25519'}_AESGCM_SHA256`)
  let h = join(name, new Uint8Array(32 - name.length)), chain = h, cipher
  const mixHash = async bytes => { h = await hash(join(h, bytes)) }
  const mixKey = async secret => {
    const [next, key] = await derive(chain, secret)
    chain = next
    cipher = await Cipher.with(key)
  }
  const seal = async bytes => { const sealed = await cipher.seal(bytes, h); await mixHash(sealed); return sealed }
  const open = async sealed => { const bytes = await cipher.open(sealed, h); await mixHash(sealed); return bytes }

  const remote = await theirs(computer)
  fresh ||= await newKeys(curve)
  const freshPublic = await publicOf(fresh)
  await mixHash(prologue)
  await mixHash(computer)
  await mixHash(freshPublic)
  await mixKey(await shared(fresh, remote))
  const me = await seal(await publicOf(own))
  await mixKey(await shared(own, remote))
  const hello = join(freshPublic, me, await seal(none))
  return {
    hello,
    async answer(bytes) {
      if (bytes.length !== curve.size + 16) throw new Error('this is no answer')
      const e = bytes.subarray(0, curve.size), other = await theirs(e)
      await mixHash(e)
      await mixKey(await shared(fresh, other))
      await mixKey(await shared(own, other))
      await open(bytes.subarray(curve.size))
      const [out, back] = await derive(chain, none)
      return { out: await Cipher.with(out), in: await Cipher.with(back) }
    },
  }
}
