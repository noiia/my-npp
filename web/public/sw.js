const SHELL = 'shell-v1';
const DATA = 'data-v2';

self.addEventListener('install', (event) => {
  event.waitUntil((async () => {
    const cache = await caches.open(SHELL);
    const page = await fetch('/', { cache: 'reload' });
    const html = await page.clone().text();
    await cache.put('/', page);
    await cache.addAll([...html.matchAll(/(?:src|href)="(\/assets\/[^"]+)"/g)].map((m) => m[1]));
    await self.skipWaiting();
  })());
});

self.addEventListener('activate', (event) => event.waitUntil((async () => {
  await Promise.all((await caches.keys()).filter((k) => k !== SHELL && k !== DATA).map((k) => caches.delete(k)));
  await self.clients.claim();
})()));

// Network first, falling back to the last copy, so editions stay readable offline.
async function fresh(request, cacheName, fallback) {
  const cache = await caches.open(cacheName);
  try {
    const response = await fetch(request);
    if (response.ok) await cache.put(fallback ?? request, response.clone());
    else if (response.status === 404) await cache.delete(fallback ?? request);
    // Signed out or session expired: drop everything private kept for offline reading.
    else if (response.status === 401) await caches.delete(DATA);
    return response;
  } catch (error) {
    const saved = await cache.match(fallback ?? request);
    if (saved) return saved;
    throw error;
  }
}

async function cached(request) {
  const cache = await caches.open(SHELL);
  const saved = await cache.match(request);
  if (saved) return saved;
  const response = await fetch(request);
  if (response.ok) await cache.put(request, response.clone());
  return response;
}

self.addEventListener('fetch', (event) => {
  const { request } = event;
  const url = new URL(request.url);
  if (request.method !== 'GET' || url.origin !== location.origin || url.pathname.startsWith('/api/publish/')) return;
  if (request.mode === 'navigate') event.respondWith(fresh(request, SHELL, '/'));
  else if (url.pathname.startsWith('/assets/')) event.respondWith(cached(request));
  else if (/^\/api\/(me$|editions|subjects)/.test(url.pathname)) event.respondWith(fresh(request, DATA));
});

self.addEventListener('push', (event) => {
  const data = event.data?.json() ?? {};
  event.waitUntil(self.registration.showNotification(data.title ?? 'Morning Edition', {
    body: data.body, icon: '/icon-192.png', badge: '/badge.png', data: { url: data.url ?? '/' }, tag: data.url,
  }));
});

self.addEventListener('notificationclick', (event) => {
  event.notification.close();
  const url = event.notification.data?.url ?? '/';
  event.waitUntil((async () => {
    const [open] = await clients.matchAll({ type: 'window', includeUncontrolled: true });
    if (!open) return clients.openWindow(url);
    await open.focus();
    open.postMessage({ type: 'open', url });
  })());
});
