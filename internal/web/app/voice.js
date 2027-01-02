// Dictation. The page only records; a machine of the user turns the sound into text, which goes into the field to be read
// before anything is sent.
import { h, icon, plain64, t } from './base.js'
import { machine, state } from './state.js'
import { api, explain, passing, wait } from './server.js'
import { working } from './outbox.js'
import { toast } from './pieces.js'

const longest = 120 // seconds
const bars = 28

/** The machine that listens: the one the text is for if it can, or else any. The computer of the page has an empty name. */
const listener = m => machine(m)?.online && machine(m).speech ? m : state.machines.find(v => v.online && v.speech)?.name
const possible = () => !!(navigator.mediaDevices?.getUserMedia && window.MediaRecorder)

const search = {}

/** The button that lets the user speak into a field. While it listens, a bar with the sound takes the place of the row. about
 * tells which machine the text is for (m), words that are likely (hint), and where the sound waits until it is text (place),
 * because the page can be left or locked meanwhile. */
export function microphone(field, row, about = () => ({ place: search })) {
  const button = h('button', { class: 'round mic', 'aria-label': t('语音输入', 'Dictate'), onpointerdown: e => e.preventDefault(), onclick: () => listen() }, icon('mic'))
  let end = null, gone = false // end stops what is going on, which lasts from the tap until the text is there
  const update = () => {
    button.hidden = !possible() || listener(about().m) === undefined
    if (!end && !gone && about().place?.sound) recognise(panel(), about().place)
  }

  /** The bar with its two buttons. */
  function panel() {
    const note = h('span', { class: 'note' }), done = h('button', { class: 'round send', 'aria-label': t('完成', 'Done') }, icon('check'))
    const cancel = h('button', { class: 'round', 'aria-label': t('取消', 'Cancel') }, icon('close')), middle = h('span', { class: 'heard' })
    const el = h('div', { class: 'voice', role: 'status' }, cancel, middle, note, done)
    row.classList.add('voicing')
    row.append(el)
    return { el, middle, note, done, cancel, close() { el.remove(); row.classList.remove('voicing'); end = null } }
  }

  async function listen() {
    const { place } = about()
    if (end || gone || !place) return
    let left = false, sound
    end = () => { left = true; end = null }
    try {
      sound = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true } })
    } catch (e) {
      if (left) return
      end = null
      return toast(e.name === 'NotAllowedError' ? t('没有麦克风权限。可以在系统设置里为浏览器打开', 'The microphone is not allowed. You can change that in the system settings.') : t('没有可用的麦克风', 'There is no microphone.'), true)
    }
    if (left) return sound.getTracks().forEach(v => v.stop()) // the page has been left while the browser asked
    record(sound, place)
  }

  function record(sound, place) {
    const kind = ['audio/mp4', 'audio/webm;codecs=opus', 'audio/webm'].find(k => MediaRecorder.isTypeSupported(k))
    const recorder = new MediaRecorder(sound, { ...(kind ? { mimeType: kind } : {}), audioBitsPerSecond: 32000 }), pieces = []
    const levels = Array.from({ length: bars }, () => h('i')), time = h('time', null, '0:00'), bar = panel()
    let wanted = true // however it ends, be it by a call, unless the user cancels
    bar.middle.append(h('span', { class: 'wave', 'aria-hidden': 'true' }, levels), time)
    const stop = () => { if (recorder.state !== 'inactive') recorder.stop() }
    const away = () => { if (document.hidden) stop() }
    addEventListener('visibilitychange', away)
    bar.done.onclick = stop
    bar.cancel.onclick = () => { wanted = false; stop() }
    end = stop
    working.set(place, Date.now())
    recorder.ondataavailable = e => { if (e.data.size) pieces.push(e.data) }
    recorder.onstop = () => {
      sound.getTracks().forEach(v => v.stop())
      context?.close().catch(() => {})
      clearInterval(tick)
      removeEventListener('visibilitychange', away)
      if (!wanted || !pieces.length) return working.delete(place), bar.close()
      place.sound = new Blob(pieces)
      gone ? bar.close() : recognise(bar, place)
    }
    // The height of the bars follows the voice, so it can be seen that something is heard.
    const Context = window.AudioContext || window.webkitAudioContext
    const context = Context && new Context(), listenIn = context?.createAnalyser()
    let heights = Array(bars).fill(0)
    if (listenIn) {
      listenIn.fftSize = 1024
      context.createMediaStreamSource(sound).connect(listenIn)
    }
    const began = Date.now()
    const tick = setInterval(() => {
      const passed = Math.floor((Date.now() - began) / 1000)
      time.textContent = `${Math.floor(passed / 60)}:${String(passed % 60).padStart(2, '0')}`
      if (passed >= longest) return stop()
      if (!listenIn) return
      const data = new Uint8Array(listenIn.fftSize)
      listenIn.getByteTimeDomainData(data)
      const loud = Math.sqrt(data.reduce((a, v) => a + (v - 128) ** 2, 0) / data.length) / 128
      heights = [...heights.slice(1), Math.min(1, loud * 5)]
      levels.forEach((el, i) => { el.style.transform = `scaleY(${0.12 + 0.88 * heights[i]})` })
    }, 70)
    recorder.start(1000)
  }

  /** Fetches the text. What was said is kept until it is there, so a bad connection costs nothing. */
  async function recognise(bar, place) {
    let left = false, spent = 0
    const over = () => { place.sound = null; working.delete(place); end() }
    end = () => { left = true; bar.close() }
    bar.cancel.onclick = over
    bar.done.onclick = () => recognise(bar, place) // tries again
    bar.done.disabled = true
    bar.el.classList.add('thinking')
    bar.el.classList.remove('failed')
    bar.note.textContent = t('正在识别…', 'Listening to it…')
    while (!left) {
      const began = Date.now()
      try {
        while (!state.loaded && !left) await wait(300) // right after unlocking no machine is known
        const m = listener(about().m)
        if (m === undefined) throw Object.assign(new Error('this machine does not recognise speech'), { data: {} })
        const audio = plain64(await place.sound.arrayBuffer())
        const { text } = await api('/api/speech', { m, audio, hint: about().hint, lang: navigator.language }, { timeout: 110e3 })
        if (left) return
        over()
        return text ? insert(text) : toast(t('没有听到说话', 'Nothing was heard.'))
      } catch (e) {
        if (left) return
        spent += Math.min(Date.now() - began, 20e3) + 1500
        if (passing(e) && spent < 30e3) { await wait(1500); continue }
        bar.el.classList.add('failed')
        bar.el.classList.remove('thinking')
        bar.note.textContent = explain(e)
        bar.done.disabled = false
        return
      }
    }
  }

  /** Puts the text where the cursor is. */
  function insert(text) {
    const at = field.selectionStart ?? field.value.length, to = field.selectionEnd ?? at
    const before = field.value.slice(0, at), after = field.value.slice(to)
    const gap = /[\w.,!?]$/.test(before) && /^\w/.test(text) ? ' ' : ''
    field.value = before + gap + text + after
    field.setSelectionRange?.(before.length + gap.length + text.length, before.length + gap.length + text.length)
    field.dispatchEvent(new Event('input', { bubbles: true }))
  }

  update()
  return { button, update, end: () => { gone = true; end?.() } }
}
