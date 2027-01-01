// The phone's view of all sessions. The server pushes changes of the list; conversations and screens are fetched while
// they are looked at.
import { zh } from './base.js'
import { app } from './state.js'
import { begin, line } from './server.js'
import { route } from './nav.js'
import { run, sending } from './outbox.js'
import { uncover } from './pieces.js'
import { fitScreen } from './viewport.js'

addEventListener('popstate', () => uncover() || route())
addEventListener('hashchange', () => { if (/^#(pair|s)=/.test(location.hash) && !history.state?.inside) route() })
navigator.serviceWorker?.addEventListener('message', e => { if (e.data?.open) { location.hash = e.data.open; route() } })

if ('serviceWorker' in navigator && window.isSecureContext && !window.door) navigator.serviceWorker.register('sw.js').catch(() => {})
document.documentElement.lang = zh ? 'zh' : 'en'
app.append(line)
fitScreen()
route()
if (!location.hash.startsWith('#pair=')) begin()
sending.slice().forEach(run) // what was left when the page ended
