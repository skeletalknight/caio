// The on-screen keyboard covers the page instead of resizing it. The app takes the part that stays visible.
import { app } from './state.js'
import { view } from './nav.js'

const port = window.visualViewport
const tallest = new Map() // what is visible without a keyboard, by width
let last = ''

export function fitScreen() {
  if (port?.scale > 1.01) return // the user looks closer at something
  const height = port ? port.height : innerHeight, top = port?.offsetTop || 0
  last = height + ' ' + top
  tallest.set(innerWidth, Math.max(height, tallest.get(innerWidth) || 0))
  app.style.height = height + 'px'
  app.style.transform = top ? `translateY(${top}px)` : ''
  // Safari has made innerHeight smaller together with the visible part, too, so the two alone do not tell.
  app.classList.toggle('keyboard', Math.max(innerHeight, tallest.get(innerWidth)) - height > 120)
  view?.resized?.()
}
port?.addEventListener('resize', fitScreen)
port?.addEventListener('scroll', fitScreen)
addEventListener('resize', fitScreen)
// Keyboards change their height while they are open, for example to offer words, and Safari does not always tell.
setInterval(() => { if (!document.hidden && port && last !== port.height + ' ' + port.offsetTop) fitScreen() }, 250)
