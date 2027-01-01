// Shows notifications. Safari shows the declarative ones by itself; this is for other browsers. Nothing is cached: without
// a connection there is nothing to use.
self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', e => e.waitUntil(self.clients.claim()))
self.addEventListener('push', e => {
  const n = (e.data ? e.data.json() : {}).notification || {}
  e.waitUntil(self.registration.showNotification(n.title || 'caio', { body: n.body, tag: n.tag, icon: 'icon-192.png', data: n.navigate }))
})
self.addEventListener('notificationclick', e => {
  e.notification.close()
  const url = e.notification.data || '/'
  e.waitUntil(self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then(list => {
    const open = list[0]
    if (!open) return self.clients.openWindow(url)
    open.postMessage({ open: new URL(url, self.location).hash })
    return open.focus()
  }))
})
