const CACHE_NAME = 'smlt-shell-v16'
const SHELL_URL = '/'
const SHELL_ICONS = ['/manifest.webmanifest', '/favicon2.ico', '/icon.svg']

async function cacheShell(cache, response) {
  if (!response.ok) throw new Error('Could not download the SMLT shell')
  const html = await response.clone().text()
  const assets = new Set()
  for (const match of html.matchAll(/(?:src|href)=["'](\/assets\/[\w./-]+\.(?:js|css))["']/g)) {
    assets.add(match[1])
  }
  if (![...assets].some(path => path.endsWith('.js'))) {
    throw new Error('The SMLT shell is missing its application script')
  }

  const missing = []
  for (const path of assets) {
    if (!await cache.match(path)) missing.push(path)
  }
  if (missing.length) await cache.addAll(missing)
  await cache.put(SHELL_URL, response)
}

self.addEventListener('install', event => {
  event.waitUntil((async () => {
    const cache = await caches.open(CACHE_NAME)
    await cache.addAll(SHELL_ICONS)
    await cacheShell(cache, await fetch(SHELL_URL, {cache: 'reload'}))
    await self.skipWaiting()
  })())
})

self.addEventListener('activate', event => {
  event.waitUntil((async () => {
    const keys = await caches.keys()
    await Promise.all(keys
      .filter(key => key.startsWith('smlt-shell-') && key !== CACHE_NAME)
      .map(key => caches.delete(key)))
    await self.clients.claim()
  })())
})

self.addEventListener('fetch', event => {
  const request = event.request
  const url = new URL(request.url)
  if (request.method !== 'GET' || url.origin !== self.location.origin || url.pathname.startsWith('/api/')) return

  if (request.mode === 'navigate') {
    const network = fetch(request)
    if (url.pathname === SHELL_URL && !url.search) {
      event.waitUntil(network.then(response => {
        if (!response.ok) return
        const shell = response.clone()
        return caches.open(CACHE_NAME).then(cache => cacheShell(cache, shell))
      }).catch(() => {}))
    }
    event.respondWith(network.catch(async () => {
      const cache = await caches.open(CACHE_NAME)
      return await cache.match(SHELL_URL) || Response.error()
    }))
    return
  }

  event.respondWith((async () => {
    const cache = await caches.open(CACHE_NAME)
    const cached = await cache.match(request)
    if (cached) return cached
    const response = await fetch(request)
    if (response.ok && url.pathname.startsWith('/assets/')) {
      await cache.put(request, response.clone()).catch(() => {})
    }
    return response
  })())
})
