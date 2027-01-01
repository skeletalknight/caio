// Draws the frames of a film in Chrome and makes an animated AVIF and a still picture of them.
// WebKit decodes an animated AVIF from the last whole frame on, for each frame it shows. With few whole ones it gets slower and
// slower. So a picture that stands still is a single frame that lasts, and every sixth frame is a whole one. On an M4 a frame
// takes 30 ms then, and there are 50.
//   node scripts/film/render.mjs <reel.json> <result without extension> [second of the still picture] [quality]
import { spawn, spawnSync } from 'node:child_process'
import { cpSync, mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { cpus, tmpdir } from 'node:os'
import { join } from 'node:path'
import { createInterface } from 'node:readline'
import { pathToFileURL } from 'node:url'

const [file, result, still = '0', quality = '46'] = process.argv.slice(2), RATE = 20, WHOLE = 6
const text = readFileSync(file, 'utf8'), length = JSON.parse(text).length
const dir = mkdtempSync(join(tmpdir(), 'caio-film-'))
const chrome = spawn(process.env.CHROME, ['--headless=new', '--remote-debugging-port=0', `--user-data-dir=${dir}/chrome`, '--no-first-run', '--disable-background-networking', '--disable-component-update', '--disable-sync', '--force-color-profile=srgb', '--allow-file-access-from-files', 'about:blank'], { stdio: ['ignore', 'ignore', 'pipe'] })
const gone = new Promise(done => chrome.on('exit', done))
const address = await new Promise(done => createInterface({ input: chrome.stderr }).on('line', l => { const m = /listening on (ws:\S+)/.exec(l); if (m) done(m[1]) }))
const socket = new WebSocket(address)
await new Promise(done => { socket.onopen = done })
let count = 0
const waiting = new Map()
socket.onmessage = e => { const m = JSON.parse(e.data), w = waiting.get(m.id); if (w) { waiting.delete(m.id); m.error ? w[1](new Error(m.error.message)) : w[0](m.result) } }
const call = (method, params, sessionId) => new Promise((done, failed) => {
  waiting.set(++count, [done, failed]), setTimeout(() => failed(new Error(method + ' takes too long')), 60000).unref()
  socket.send(JSON.stringify({ id: count, method, params, sessionId }))
})

async function open() {
  const { targetId } = await call('Target.createTarget', { url: 'about:blank', newWindow: true })
  const { sessionId } = await call('Target.attachToTarget', { targetId, flatten: true })
  await call('Page.enable', {}, sessionId)
  await call('Emulation.setDeviceMetricsOverride', { width: 1040, height: 650, deviceScaleFactor: 1440 / 1040, mobile: false }, sessionId)
  await call('Page.navigate', { url: pathToFileURL(new URL('stage.html', import.meta.url).pathname).href }, sessionId)
  const evaluate = async expression => {
    const r = await call('Runtime.evaluate', { expression, awaitPromise: true, returnByValue: true }, sessionId)
    if (r.exceptionDetails) throw new Error(r.exceptionDetails.exception?.description || r.exceptionDetails.text)
    return r.result.value
  }
  while (!await evaluate('document.readyState === "complete" && typeof set === "function"')) await new Promise(done => setTimeout(done, 30))
  await evaluate(`set(${text})`)
  return { evaluate, shot: async (t, path) => {
    await evaluate(`draw(${t}); Promise.all([...document.images].filter(i => i.src).map(i => i.decode().catch(() => 0))).then(() => 1)`)
    writeFileSync(path, Buffer.from((await call('Page.captureScreenshot', { optimizeForSpeed: true }, sessionId)).data, 'base64'))
  } }
}

try {
  const pages = await Promise.all(Array.from({ length: Math.max(2, Math.min(4, cpus().length >> 1)) }, open))
  const total = Math.round(length * RATE), name = n => join(dir, String(n).padStart(5, '0') + '.png')
  const looks = await pages[0].evaluate(`Array.from({ length: ${total} }, (_, n) => look(n / ${RATE}))`)
  const frames = looks.map((l, n) => n).filter(n => looks[n] !== looks[n - 1]), todo = [...frames]
  await Promise.all(pages.map(async page => { for (let n; (n = todo.shift()) !== undefined;) await page.shot(n / RATE, name(n)) }))
  await pages[0].shot(Number(still), join(dir, 'still.png'))
  const ffmpeg = (...args) => { const r = spawnSync('ffmpeg', ['-v', 'error', '-y', ...args], { encoding: 'utf8' }); if (r.status) throw new Error(r.stderr) }
  // The last frame comes twice, because the length of the very last one gets lost.
  const last = frames.length - 1, lasts = (n, i) => i < last ? frames[i + 1] - n : total - n - 1
  writeFileSync(join(dir, 'list'), ['ffconcat version 1.0', ...frames.flatMap((n, i) => [`file '${name(n)}'`, `duration ${lasts(n, i) / RATE}`]), `file '${name(frames[last])}'`, `duration ${1 / RATE}`].join('\n'))
  ffmpeg('-f', 'concat', '-safe', '0', '-i', join(dir, 'list'), '-fps_mode', 'vfr', '-enc_time_base', `1:${RATE * 5}`, '-vf', 'scale=out_color_matrix=bt709:out_range=tv,format=yuv420p10le', '-c:v', 'libsvtav1', '-preset', process.env.DRAFT ? '9' : '5', '-crf', quality, '-g', String(WHOLE),
    '-svtav1-params', 'tune=0:scm=1:fast-decode=2', '-color_primaries', 'bt709', '-color_trc', 'iec61966-2-1', '-colorspace', 'bt709', '-loop', '0', result + '.avif')
  ffmpeg('-i', join(dir, 'still.png'), '-q:v', '4', result + '.jpg')
  if (process.env.FRAMES) { rmSync(process.env.FRAMES, { recursive: true, force: true }); cpSync(dir, process.env.FRAMES, { recursive: true, filter: f => !f.includes('chrome') }) }
  console.log(`${result}.avif: ${length.toFixed(1)} s, ${frames.length} frames`)
} finally {
  chrome.kill()
  await gone // or it writes into its directory again
  rmSync(dir, { recursive: true, force: true, maxRetries: 5 })
}
process.exit() // the connection to Chrome would keep this open
