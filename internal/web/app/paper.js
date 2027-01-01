// Shows a PDF. Safari shows only the first page of one inside of a page, so pdf.js draws them.
import { h, t } from './base.js'
import { getDocument, GlobalWorkerOptions } from './pdf/pdf.min.mjs'
import { zoomable } from './zoom.js'

GlobalWorkerOptions.workerSrc = new URL('./pdf/pdf.worker.min.mjs', import.meta.url).href
const most = 12e6 // pixels of a page; phones give a page only so much memory for them

export async function paper(blob, f, s, body) {
  const work = getDocument({ data: new Uint8Array(await blob.arrayBuffer()), cMapUrl: new URL('./pdf/cmaps/', import.meta.url).href, cMapPacked: true, isEvalSupported: false, enableXfa: false })
  work.onPassword = () => work.destroy() // whoever opens it with another app is asked there
  const doc = await work.promise, first = await doc.getPage(1)
  const column = h('div', { class: 'pages' }), count = h('div', { class: 'count' }), box = h('div', { class: 'zoomed' }, column)
  const shape = first.getViewport({ scale: 1 }), pages = []
  const draw = async p => {
    const page = await doc.getPage(p.n), plain = page.getViewport({ scale: 1 })
    p.el.style.aspectRatio = plain.width + '/' + plain.height
    const scale = Math.min(p.el.clientWidth / plain.width * Math.min(devicePixelRatio || 1, 3), Math.sqrt(most / plain.width / plain.height))
    if (!p.near || !scale || Math.abs(scale - p.scale) < 0.01) return
    p.scale = scale
    p.task?.cancel()
    const canvas = h('canvas'), viewport = page.getViewport({ scale })
    canvas.width = viewport.width
    canvas.height = viewport.height
    p.task = page.render({ canvas, viewport })
    await p.task.promise.then(() => p.near ? p.el.replaceChildren(canvas) : clear(p), () => {})
  }
  const clear = p => { p.task?.cancel(); p.scale = 0; for (const c of p.el.querySelectorAll('canvas')) c.width = c.height = 0; p.el.replaceChildren() }
  const near = new IntersectionObserver(list => {
    for (const e of list) {
      const p = pages[e.target.dataset.n - 1]
      p.near = e.isIntersecting
      p.near ? draw(p) : clear(p)
    }
  }, { root: box, rootMargin: '100% 50%' })
  for (let n = 1; n <= doc.numPages; n++) {
    const p = { n, scale: 0, el: h('div', { class: 'page', data: { n } }) }
    p.el.style.aspectRatio = shape.width + '/' + shape.height
    pages.push(p)
    column.append(p.el)
  }
  body.replaceChildren(box, count)
  for (const p of pages) near.observe(p.el)
  zoomable(box, column, () => Math.min(box.clientWidth, 900), () => pages.filter(p => p.near).forEach(draw))
  let still
  const tell = () => {
    count.classList.add('on')
    clearTimeout(still)
    still = setTimeout(() => count.classList.remove('on'), 1500)
    const middle = box.getBoundingClientRect().top + box.clientHeight / 2
    const now = pages.findLast(p => p.el.getBoundingClientRect().top <= middle) || pages[0]
    count.textContent = t(`${now.n} / ${pages.length} 页`, `${now.n} / ${pages.length}`)
  }
  box.addEventListener('scroll', tell, { passive: true })
  tell()
  return () => { clearTimeout(still); near.disconnect(); pages.forEach(clear); work.destroy() }
}
