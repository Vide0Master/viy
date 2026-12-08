// Shows what the server pushes about an event someone follows here.
self.addEventListener('push', (e) => {
  const m = e.data.json()
  e.waitUntil(self.registration.showNotification(m.title, { body: m.body, icon: m.icon, tag: m.tag, renotify: true }))
})

self.addEventListener('notificationclick', (e) => {
  e.notification.close()
  e.waitUntil(self.clients.openWindow('/'))
})
