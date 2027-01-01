// Files of a conversation: links to them, pictures in it, and the view that shows one.
import { age, fill, h, icon, markdown, t } from './base.js'
import { follow, place } from './state.js'
import { api, explain, send } from './server.js'
import { overlay, toast } from './pieces.js'
import { zoomable } from './zoom.js'

const base = path => path.split('/').pop()
const size = n => n < 1e3 ? n + ' B' : n < 1e6 ? Math.round(n / 1e3) + ' KB' : (n / 1e6).toFixed(n < 1e7 ? 1 : 0) + ' MB'
const kind = f => (base(f.path).match(/\.(\w+)$/)?.[1] || '').toUpperCase()
const address = (f, s, small) => `/api/file?m=${encodeURIComponent((follow(s) || s).m)}&path=${encodeURIComponent(f.path)}&key=${f.key}&v=${f.time}${small ? '&small=' + small : ''}`

/** What markdown needs to turn the names of files into links. */
export function mentions(files, s) {
  if (!files?.length) return null
  const known = new Map(files.map(f => [f.as, f]))
  const words = [...known.keys()].sort((a, b) => b.length - a.length).map(w => w.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'))
  return {
    words: new RegExp('(?<![\\w./-])(' + words.join('|') + ')(?![\\w])', 'g'),
    link: (as, ...label) => known.has(as) && h('button', { class: 'mention', onclick: () => open(known.get(as), s) }, label.length ? label : as),
  }
}

const row = (f, s, ...about) => {
  const face = h('span', { class: 'face' }, icon('file'))
  if (f.kind === 'picture') {
    const img = h('img', { alt: '', loading: 'lazy', onload: () => face.replaceChildren(img) })
    img.src = address(f, s, 96)
    face.append(img)
  }
  return h('button', { class: 'row of-file', onclick: () => open(f, s) }, face, h('span', { class: 'main' }, h('b', null, base(f.path)), h('small', null, h('span', null, [kind(f), size(f.size), ...about].filter(Boolean).join(' · ')))))
}

/** Pictures as they are, and other files as a row. */
export function card(f, s, caption) {
  if (!f.key) return h('p', { class: 'hint' }, t('文件已经不在了：', 'This file is gone: ') + base(f.as || ''))
  const el = h('figure', { class: 'shown' })
  const plain = () => fill(el, h('div', { class: 'rows' }, row(f, s)), caption && h('figcaption', null, caption))
  if (f.kind !== 'picture') return plain(), el
  const img = h('img', { alt: caption || base(f.path), loading: 'lazy', onerror: plain })
  if (f.w && f.h) { // its place is kept free, or the page would jump
    img.style.aspectRatio = f.w + '/' + f.h
    img.style.width = `min(100%, ${f.w}px, ${(46 * f.w / f.h).toFixed(1)}vh)`
  }
  img.src = address(f, s, 1000)
  fill(el, h('button', { class: 'shot', onclick: () => open(f, s) }, img), h('figcaption', null, caption || base(f.path)))
  return el
}

/** Fetches a file and tells how far it is. */
async function load(f, s, progress, signal) {
  const r = await send(address(f, s), { signal, stream: true }).catch(e => { throw Object.assign(new Error(e.message), { silent: true }) })
  if (!r.ok) {
    const { error } = await r.json().catch(() => ({}))
    throw Object.assign(new Error(error || r.statusText), error ? { data: {} } : { silent: true })
  }
  const all = Number(r.headers.get('Content-Length')) || f.size, parts = [], from = r.body.getReader()
  for (let have = 0; ;) {
    const { done, value } = await from.read().catch(() => { throw Object.assign(new Error(''), { silent: true }) })
    if (done) {
      if (have < all) throw Object.assign(new Error(''), { silent: true })
      return new Blob(parts, { type: r.headers.get('Content-Type') })
    }
    parts.push(value)
    progress((have += value.length) / all)
  }
}

/** Gives a file to another app, or saves it where there is no such thing. */
async function pass(f, blob) {
  const file = new File([blob], base(f.path), { type: blob.type })
  if (navigator.canShare?.({ files: [file] })) return navigator.share({ files: [file] }).catch(e => { if (e.name !== 'AbortError') toast(e.message, true) })
  const url = URL.createObjectURL(blob), a = h('a', { href: url, download: file.name })
  a.click()
  setTimeout(() => URL.revokeObjectURL(url), 60e3)
}

function picture(blob, f, s, body) {
  const url = URL.createObjectURL(blob), img = h('img', { alt: base(f.path) })
  const box = h('div', { class: 'zoomed still' }, img)
  img.onload = () => {
    fill(body, box)
    zoomable(box, img, () => Math.min(box.clientWidth, box.clientHeight * img.naturalWidth / img.naturalHeight))
  }
  img.onerror = () => other(blob, f, s, body, t('这种图片在这里显示不了。', 'This picture cannot be shown here.'))
  img.src = url
  return () => URL.revokeObjectURL(url)
}

async function text(blob, f, s, body) {
  const source = await blob.text()
  fill(body, h('div', { class: 'scroll paper' }, /\.(md|markdown)$/i.test(f.path) ? h('div', { class: 'reply' }, markdown(source)) : h('pre', null, source)))
}

function other(blob, f, s, body, why) {
  fill(body, h('div', { class: 'blank' }, icon('file'), h('p', null, h('b', null, base(f.path)), h('br'), [kind(f), size(f.size)].join(' · ')), why && h('p', null, why),
    h('button', { class: 'primary', onclick: () => pass(f, blob) }, t('用其他应用打开或保存', 'Open with another app, or save'))))
}

const views = { picture, text, pdf: async (...a) => (await import('./paper.js')).paper(...a) }

/** Shows one file over the page. */
export function open(f, s) {
  const gone = new AbortController(), bar = h('i'), body = h('div', { class: 'body' })
  const share = h('button', { class: 'round', 'aria-label': t('分享', 'Share'), disabled: true }, icon('share'))
  let end
  const el = h('div', { class: 'over file-view', role: 'dialog', 'aria-label': base(f.path) },
    h('header', null, h('button', { class: 'round', 'aria-label': t('关闭', 'Close'), onclick: () => history.back() }, icon('close')), h('div', { class: 'name' }, h('b', null, base(f.path)), h('small', null, [size(f.size), age(f.time)].join(' · '))), share), h('div', { class: 'bar' }, bar), body)
  overlay(el, () => { gone.abort(); end?.() })
  const begin = async () => {
    fill(body, h('div', { class: 'blank' }, h('span', { class: 'spin' })))
    try {
      const blob = await load(f, s, v => { bar.style.transform = `scaleX(${v})` }, gone.signal)
      share.disabled = false
      share.onclick = () => pass(f, blob)
      try {
        end = await (views[f.kind] || other)(blob, f, s, body)
      } catch (e) {
        console.error(e)
        other(blob, f, s, body, t('这里显示不了它。', 'It cannot be shown here.'))
      }
      if (gone.signal.aborted) end?.()
    } catch (e) {
      if (gone.signal.aborted) return
      fill(body, h('div', { class: 'blank' }, h('p', null, explain(e)), h('button', { class: 'primary', onclick: begin }, t('重试', 'Try again'))))
    }
    bar.style.transform = ''
  }
  begin()
}

/** Lists the files of a whole conversation. */
export function listing(s) {
  const list = h('div', { class: 'scroll' }, h('div', { class: 'blank' }, h('span', { class: 'spin' })))
  overlay(h('div', { class: 'over', role: 'dialog', 'aria-label': t('文件', 'Files') },
    h('header', null, h('button', { class: 'round', 'aria-label': t('关闭', 'Close'), onclick: () => history.back() }, icon('close')), h('div', { class: 'name' }, h('b', null, t('文件', 'Files')), h('small', null, t('这个会话写过、提到过的', 'Written or mentioned in this session')))), list))
  const begin = async () => {
    try {
      const files = await api(`/api/files?m=${encodeURIComponent((follow(s) || s).m)}&cli=${s.c}&id=${encodeURIComponent(s.i)}`)
      const where = f => { const dir = f.path.slice(0, -base(f.path).length - 1); return place(s) && dir.endsWith('/' + base(s.d || '')) ? '' : base(dir) }
      fill(list, files.length ? h('section', null, h('div', { class: 'rows' }, files.map(f => row(f, s, age(f.time), where(f))))) : h('p', { class: 'empty' }, t('还没有图片、PDF 或文档。源代码不列在这里。', 'No pictures, PDFs or documents yet. Source code is not listed here.')))
    } catch (e) {
      fill(list, h('p', { class: 'empty' }, explain(e)), h('button', { class: 'wide quiet', onclick: begin }, t('重试', 'Try again')))
    }
  }
  begin()
}
