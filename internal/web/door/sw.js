// The rest is for the page behind a door. This small page itself is kept, so that it opens without a connection to the place
// it comes from. What the computer sends for the page goes through here, too: a browser loads scripts only from an address.
//
// Scripts from a computer could change what is kept. Should somebody have paired with a wrong one, that must not last longer
// than this pairing. So this file, which a browser always gets from the public place, knows the sums of the others.
const own = 'caio-door-' + 'VERSION', sums = { FILES: '' }, kept = Object.keys(sums)
const kinds = { html: 'text/html; charset=utf-8', css: 'text/css; charset=utf-8', js: 'text/javascript; charset=utf-8', png: 'image/png', webmanifest: 'application/manifest+json' }
const base = new URL('./', self.location)

self.addEventListener('install', e => e.waitUntil(caches.open(own).then(c => c.addAll(kept.map(f => new Request(f, { cache: 'reload' }))))))
self.addEventListener('activate', e => e.waitUntil(caches.keys().then(names => Promise.all(names.filter(n => n.startsWith('caio-door-') && n !== own).map(n => caches.delete(n))))))
self.addEventListener('message', e => {
  if (e.data?.claim) self.clients.claim()
  // After a new pairing, no page may go on that has scripts from before.
  if (e.data?.alone) e.waitUntil(self.clients.matchAll({ type: 'window' }).then(list => Promise.all(list.filter(c => c.id !== e.source.id).map(c => c.navigate(base.href).catch(() => {})))))
})

/** A file of the small page, as it was published. */
async function file(name, request) {
  const have = await (await caches.open(own)).match(name)
  if (have) {
    const body = await have.arrayBuffer(), sum = [...new Uint8Array(await crypto.subtle.digest('SHA-256', body))].map(b => b.toString(16).padStart(2, '0')).join('')
    if (sum === sums[name]) return new Response(body, { headers: { 'Content-Type': kinds[name.split('.').pop()] } })
  }
  return fetch(request)
}

/** Lets a page fetch something from the computer, because only pages have the connection. */
async function fromComputer(path, id) {
  const pages = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
  for (const page of pages.sort((a, b) => (b.id === id) - (a.id === id))) {
    const answer = await new Promise(done => {
      const { port1, port2 } = new MessageChannel()
      port1.onmessage = e => done(e.data)
      setTimeout(done, 60e3)
      page.postMessage({ want: path }, [port2])
    })
    if (answer) return new Response(answer.body, { status: answer.status, headers: answer.headers })
  }
  return Response.error()
}

/** A part of the page. Only the one place counts that a new pairing empties: others could still have something from before. */
async function part(request, path, id) {
  const cache = await caches.open('caio-app-' + path.split('/')[1]), have = await cache.match(request)
  if (have) return have
  const r = await fromComputer('/' + path, id)
  if (r.ok && r.headers.get('Cache-Control') !== 'no-store') await cache.put(request, r.clone())
  return r
}

self.addEventListener('fetch', e => {
  const url = new URL(e.request.url)
  if (e.request.method !== 'GET' || url.origin !== base.origin) return
  const path = url.pathname.startsWith(base.pathname) ? url.pathname.slice(base.pathname.length) : ''
  if (path.startsWith('v/')) e.respondWith(part(e.request, path, e.clientId))
  else if (url.pathname.startsWith('/api/')) e.respondWith(fromComputer(url.pathname + url.search, e.clientId))
  else if (url.pathname === base.pathname || kept.includes(path)) e.respondWith(file(path || 'index.html', e.request))
})
