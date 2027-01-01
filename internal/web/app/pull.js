// Pulling a list down asks for everything again, as in every other app. The page keeps itself up to date, but an app on the
// home screen has no button to make sure.
import { h } from './base.js'
import { checkForNews } from './nav.js'

const enough = 130 // px of the finger

export function pullable(list) {
  const sign = h('div', { class: 'pull', 'aria-hidden': 'true' }, h('span', { class: 'spin' }))
  let from = null, far = 0, busy = false
  const show = part => {
    far = part
    sign.style.transform = part ? `translate(-50%, ${part * 58}px) rotate(${part * 300}deg)` : ''
    sign.classList.toggle('on', part === 1)
  }
  const touch = e => e.touches[0]
  list.addEventListener('touchstart', e => { from = !busy && list.scrollTop <= 0 && e.touches.length === 1 ? { x: touch(e).clientX, y: touch(e).clientY } : null }, { passive: true })
  list.addEventListener('touchmove', e => {
    if (!from) return
    const x = touch(e).clientX - from.x, y = touch(e).clientY - from.y
    if (list.scrollTop > 0 || Math.abs(x) > Math.abs(y) && far === 0 || e.touches.length > 1) { from = null; return show(0) }
    sign.classList.add('held')
    show(Math.min(1, Math.max(0, y - 12) / enough))
  }, { passive: true })
  const lifted = async e => {
    if (!from) return
    from = null
    sign.classList.remove('held')
    if (far < 1 || e.type === 'touchcancel') return show(0)
    busy = true
    sign.classList.add('turning')
    await checkForNews()
    sign.classList.remove('turning')
    busy = false
    show(0)
  }
  list.addEventListener('touchend', lifted)
  list.addEventListener('touchcancel', lifted)
  return sign
}
