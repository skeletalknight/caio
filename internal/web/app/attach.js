// Pictures and files for a session. They are sent to its machine at once, and the message then names where they are.
import { h, icon, plain64, t } from './base.js'
import { follow, state } from './state.js'
import { api, explain, passing, unique, wait } from './server.js'
import { forget, saveDrafts, working } from './outbox.js'
import { toast } from './pieces.js'

const piece = 480 << 10 // web servers in front often let only a megabyte through, and base64 adds a third
const largest = 50 << 20, sharp = 2400 // pixels of the longer side; the models see no more
const patience = 3 * 60e3

/** Cameras make pictures far larger than a model can use. */
async function prepare(file) {
  if (!/^image\/(jpeg|png|webp|heic|heif)$/.test(file.type)) return { file, name: file.name }
  const picture = await createImageBitmap(file, { imageOrientation: 'from-image' }).catch(() => null)
  if (!picture) return { file, name: file.name }
  const draw = (size, quality) => {
    const scale = Math.min(1, size / Math.max(picture.width, picture.height)), canvas = document.createElement('canvas'), c = canvas.getContext('2d')
    canvas.width = Math.max(1, Math.round(picture.width * scale))
    canvas.height = Math.max(1, Math.round(picture.height * scale))
    c.fillStyle = '#fff' // a JPEG shows black where a picture is transparent
    c.fillRect(0, 0, canvas.width, canvas.height)
    c.drawImage(picture, 0, 0, canvas.width, canvas.height)
    return quality ? new Promise(done => canvas.toBlob(done, 'image/jpeg', quality)) : canvas.toDataURL('image/jpeg', 0.7)
  }
  const small = file.size < 700e3 && /png|jpeg|webp/.test(file.type) ? file : await draw(sharp, 0.9) || file
  const name = small === file ? file.name : file.name.replace(/\.\w+$/, '') + '.jpg'
  const look = draw(160)
  picture.close()
  return { file: small, name, look }
}

/** Sends a file in pieces. The same piece can be sent twice, so a bad connection only costs time. */
async function send(f, s) {
  const id = unique()
  let at = 0, path, spent = 0
  do {
    const data = plain64(await f.file.slice(at, at + piece).arrayBuffer())
    for (;;) {
      if (f.gone) return
      const began = Date.now()
      try {
        ({ path } = await api('/api/upload', { m: (follow(s) || s).m, id, name: f.name, at, data }, { timeout: 110e3 }))
        break
      } catch (e) {
        if (!passing(e) || !state.paired) throw e
        if (!state.locked && !document.hidden) spent += Math.min(Date.now() - began, 20e3) + 1500 // more only passes while the phone sleeps
        if (spent > patience) throw e
        await wait(1500)
      }
    }
    spent = 0
    at += piece
    f.progress(Math.min(1, at / Math.max(1, f.file.size)))
  } while (at < f.file.size)
  f.path = path
}

let current = null // the row on the screen

/** The button that picks files, and the row that shows them. draft() is what they belong to, session() where they go. */
export function attachments(draft, session, changed) {
  const row = h('div', { class: 'files', hidden: true })
  const input = h('input', { type: 'file', multiple: true, hidden: true, onchange: () => { add([...input.files]); input.value = '' } })
  const button = h('button', { class: 'round plus', 'aria-label': t('图片和文件', 'Pictures and files'), onclick: () => input.click() }, icon('clip'), input)
  const own = current = { show() {
    const files = draft()?.files || []
    row.hidden = !files.length
    row.replaceChildren(...files.map(f => f.el || card(f)))
    changed()
  } }

  const card = f => {
    const bar = h('i'), face = h('span', { class: 'face' }, f.look ? h('img', { src: f.look, alt: '' }) : icon('file'))
    const drop = e => { e.stopPropagation(); f.gone = true; forget(f); working.delete(f); saveDrafts(); current?.show() }
    f.el = h('div', { class: 'file' + (f.path ? ' ready' : ''), onclick: () => f.failed && f.again() }, face, h('span', { class: 'called' }, f.name), h('button', { 'aria-label': t('移除', 'Remove'), onclick: drop }, icon('close')), bar)
    f.progress = v => { bar.style.transform = `scaleX(${v})`; f.el.classList.toggle('ready', v >= 1) }
    f.show = look => face.replaceChildren(h('img', { src: look, alt: '' }))
    return f.el
  }

  async function add(sources) {
    const files = draft().files, s = session()
    const added = sources.map(source => ({ name: source.name || 'file', source })) // all at once, so nothing is sent without the last ones
    files.push(...added)
    own.show()
    for (const f of added) await bring(f, s)
  }

  async function bring(f, s) {
    if (f.gone) return
    working.set(f, Date.now())
    f.failed = false
    f.el.classList.remove('failed')
    f.progress(0.03)
    try {
      if (!f.file) {
        const { file, name, look } = await prepare(f.source)
        if (look) f.show(f.look = look)
        if (file.size > largest) throw Object.assign(new Error('the file is larger than 50 MB'), { data: {} })
        Object.assign(f, { file, name })
      }
      await send(f, s)
      delete f.file
      delete f.source
      working.delete(f)
      saveDrafts()
    } catch (e) {
      if (!f.gone) {
        toast(`${f.name}: ${explain(e)}`, true)
        if (passing(e)) { // it stays, and a tap sends it again
          f.failed = true
          f.again = () => bring(f, s)
          f.el.classList.add('failed')
          f.progress(0)
        } else {
          f.gone = true
          forget(f)
          working.delete(f)
        }
      }
    }
    current?.show()
  }

  return {
    button, row, add, show: own.show,
    ready: () => (draft()?.files || []).every(f => f.path),
    any: () => !!draft()?.files.length,
    /** Hands the files over to a message. */
    take: () => draft().files.splice(0).map(f => ({ path: f.path, name: f.name })),
    end() { if (current === own) current = null },
  }
}
