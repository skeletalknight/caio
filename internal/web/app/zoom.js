// Looking closer with two fingers or a double tap. The browser would enlarge the whole page, with its buttons.

const closest = 6

/** Lets inner, whose width fit() tells, grow inside of view, which scrolls. settled is called after each change. */
export function zoomable(view, inner, fit, settled = () => {}) {
  let zoom = 1, pinch = null, tap = null, rest
  const draw = () => { inner.style.width = Math.round(fit() * zoom) + 'px' }
  const middle = e => [...e.touches].reduce((a, p) => [a[0] + p.clientX / e.touches.length, a[1] + p.clientY / e.touches.length], [0, 0])
  const spread = e => Math.hypot(e.touches[0].clientX - e.touches[1].clientX, e.touches[0].clientY - e.touches[1].clientY)
  /** What is at a point of the screen stays there. */
  const to = (next, x, y) => {
    const before = inner.getBoundingClientRect(), part = [(x - before.left) / before.width, (y - before.top) / before.height]
    zoom = Math.min(closest, Math.max(1, next))
    draw()
    const now = inner.getBoundingClientRect()
    view.scrollLeft += now.left + part[0] * now.width - x
    view.scrollTop += now.top + part[1] * now.height - y
    clearTimeout(rest)
    rest = setTimeout(() => settled(zoom), 250)
  }
  view.addEventListener('touchstart', e => {
    if (e.touches.length === 2) pinch = { zoom, spread: spread(e) }
    tap = e.touches.length === 1 ? { ...tap, x: e.touches[0].clientX, y: e.touches[0].clientY, at: Date.now() } : null
  }, { passive: true })
  view.addEventListener('touchmove', e => {
    if (tap && Math.hypot(e.touches[0].clientX - tap.x, e.touches[0].clientY - tap.y) > 10) tap = null
    if (!pinch || e.touches.length !== 2) return
    e.preventDefault()
    to(pinch.zoom * spread(e) / pinch.spread, ...middle(e))
  }, { passive: false })
  view.addEventListener('touchend', e => {
    if (e.touches.length < 2) pinch = null
    if (!tap || e.touches.length) return
    const twice = tap.last && Date.now() - tap.last < 320
    if (twice) { e.preventDefault(); to(zoom > 1.05 ? 1 : 2.5, tap.x, tap.y) }
    tap = twice || Date.now() - tap.at > 250 ? null : { last: Date.now() }
  }, { passive: false })
  view.addEventListener('wheel', e => { // a trackpad says it this way
    if (!e.ctrlKey) return
    e.preventDefault()
    to(zoom * Math.exp(-e.deltaY / 100), e.clientX, e.clientY)
  }, { passive: false })
  new ResizeObserver(draw).observe(view)
  draw()
  return () => zoom
}
