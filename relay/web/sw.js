// Service Worker of the relay bootstrap. It intercepts the fetches of the app (the page,
// its assets, the previews) and answers them from the pod through the tunnel: the
// bootstrap page owns the PeerConnection, so each request is forwarded to it as an
// "http:<n>" channel and streamed back here as a Response. Only the bootstrap page and the
// Service Worker come from the relay; everything else is the user's own pod.
const pending = new Map()
// Which preview each client belongs to: a page opened under /__preview/<id>/ keeps fetching
// its assets there, even with an absolute path.
const owners = new Map()
// Which bootstrap window owns which pod, as the page declared it: {pod, key, keys, version}. A page that
// picked its pod itself (no #pod= in the link) has nothing in its URL to be recognised by, and a
// page of a pod reached through a gateway is served by the window that opened that gateway.
const ownPods = new Map()
// The assets a pod says are immutable are kept here: a reload of the page answers them from this
// origin instead of carrying a megabyte of JavaScript through the DataChannel (#71). Two pods of
// the account never share an entry. Two caches per pod (#209):
// - webide-assets:<id>, the assets whose name carries the hash of their content
//   (/assets/<name>-<hash>.<ext>): kept across builds and releases, since their URL is their
//   content, so a new release only carries the chunks it changed. Bounded by BUDGET, the least
//   recently used dropped first.
// - webide-page:<id>:<build>, the page of the pod and anything else it says is immutable: kept for
//   one build, dropped when the pod declares another one.
// The /api calls and the previews always go through the tunnel: a cached asset never stands for a
// live connection. ':' appears in neither a pod id nor a key.
const ASSETS = 'webide-assets:'
const PAGES = 'webide-page:'
const CACHE_MAX = 8 * 1024 * 1024 // a phone keeps the app, not the 26 MB speech runtime
let BUDGET = 40 * 1024 * 1024 // per pod; a test sets it lower (message assets-budget)
const MAX_AGE = 30 * 24 * 3600 * 1000
const DAY = 24 * 3600 * 1000
// The Cache API stores no date of its own: a page cache carries a marker of when it was made, an
// asset cache an index of its entries, {seen, urls: {url: [size, last use]}}.
const CREATED = '/_relay/assets-created'
const INDEX = '/_relay/assets-index'
const versions = new Map() // what each pod was last declared as, to drop its older page cache

const appFiles = new Set(['/manifest.webmanifest', '/icon.svg', '/icon-192.png', '/icon-512.png'])

// The shell of the relay: the bootstrap page, its scripts and the installable app. It is kept here,
// so a reload pays the connection only, not the page (#73). The relay writes into SHELL a hash of
// these files: a deploy that changes one of them changes this script, so the browser installs a
// new Service Worker, which fetches the new shell while the old one keeps answering.
const SHELL = '__SHELL__'
const SHELL_CACHE = 'webide-shell:'
const shellFiles = ['/', '/_relay/bootstrap.js', '/_relay/bootstrap.css', '/_relay/routes.js', '/_relay/identity.js', '/_relay/bip39.txt', ...appFiles]
const inShell = new Set(shellFiles)

const pageCache = (id, version) => PAGES + id + ':' + (version ?? '')
// Only a name hashed by Vite, or a file of an external plugin under its version (#208), is kept
// across builds: anything else could change under its URL.
const hashed = (url) => /\/assets\/[^/]+-[A-Za-z0-9_-]{8}\.[a-z0-9]+$|\/_plugins\/[^/]+\/[^/]+\/(index\.js|i18n\.json)$/.test(new URL(url).pathname)

// The codings this Service Worker decodes, with the DecompressionStream format of each: a Response
// built here is never decoded by the browser, so the pod compresses an asset for the tunnel only
// when the fetch says the sender decodes it (x-webide-decode, #207). gzip wherever the stream
// exists, brotli where the browser has it too.
const decoders = (() => {
  const d = {}
  for (const [coding, format] of [['br', 'brotli'], ['gzip', 'gzip']]) {
    try {
      new DecompressionStream(format)
      d[coding] = format
    } catch {}
  }
  return d
})()

// What a load carried is told to the page that served it (#204): the bootstrap page counts the
// bytes it streams through the tunnel itself, and the Service Worker reports here what it answered
// from a cache of this origin (the shell, the assets of the pod already carried). Counting never
// blocks a fetch, and a window that never asks loses nothing.
async function tellClient(clientId, bytes) {
  if (!bytes) return
  try {
    const all = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
    all.find((c) => c.id === clientId)?.postMessage({ kind: 'cached', bytes })
  } catch {}
}

// The first Service Worker of this browser takes over at once. A newer one waits while a page runs
// on the old shell: the page offers to reload (bootstrap.js), and only then is it told to skip —
// a reload cuts the tunnels of the page, the user chooses when.
self.addEventListener('install', (e) =>
  e.waitUntil(
    (async () => {
      const c = await caches.open(SHELL_CACHE + SHELL)
      const fresh = (p) => new Request(p, { cache: 'reload' })
      // The page and its scripts or nothing: a half shell must not replace a whole one. The
      // installable app is kept when the relay has it (a relay without a front end has not).
      await c.addAll(shellFiles.filter((p) => !appFiles.has(p)).map(fresh))
      await Promise.all([...appFiles].map((p) => c.add(fresh(p)).catch(() => {})))
      if (!self.registration.active) await self.skipWaiting()
    })(),
  ),
)
self.addEventListener('activate', (e) => e.waitUntil(Promise.all([self.clients.claim(), dropOldCaches()])))

// The shell, from the cache of this Service Worker; the network when it is not there (a cache
// the browser evicted).
async function shell(req, path, clientId) {
  try {
    const hit = await (await caches.open(SHELL_CACHE + SHELL)).match(path)
    if (hit) {
      void tellClient(clientId, Number(hit.headers.get('content-length')) || 0)
      return hit
    }
  } catch {}
  return fetch(req)
}

// A pod that never came back must not leave its assets on the disk of a phone. The caches of a
// Service Worker before #209 (webide-assets:<id>:<version>) are dropped: their assets come back
// once into the cache of the pod.
async function dropOldCaches() {
  for (const name of await caches.keys()) {
    if (name.startsWith(SHELL_CACHE) && name !== SHELL_CACHE + SHELL) await caches.delete(name)
    const assets = name.startsWith(ASSETS)
    if (!assets && !name.startsWith(PAGES)) continue
    try {
      if (assets && name.slice(ASSETS.length).includes(':')) {
        await caches.delete(name)
        continue
      }
      const r = await (await caches.open(name)).match(assets ? INDEX : CREATED)
      const at = r ? (assets ? (await r.json()).seen : Number(await r.text())) : 0
      if (!at || Date.now() - at > MAX_AGE) await caches.delete(name)
    } catch {}
  }
}

// The pod declared a new build: the page of the old one is never asked again. Its assets stay:
// those the new build kept are answered from here.
async function dropOldVersions(id, version) {
  const keep = pageCache(id, version)
  for (const name of await caches.keys()) {
    if (name.startsWith(PAGES + id + ':') && name !== keep) await caches.delete(name)
  }
}

// The index of the asset cache of a pod is read and written by one change at a time: a load
// stores tens of assets at once.
const indexing = new Map()
function withIndex(id, change) {
  const next = (indexing.get(id) ?? Promise.resolve())
    .then(async () => {
      const c = await caches.open(ASSETS + id)
      const r = await c.match(INDEX)
      const index = r ? await r.json() : { seen: 0, urls: {} }
      if (await change(c, index)) await c.put(INDEX, new Response(JSON.stringify(index)))
    })
    .catch(() => {})
  indexing.set(id, next)
  return next
}

// Stores an asset, then drops the least recently used ones while the cache is over BUDGET. An entry
// the index missed (a Service Worker stopped between two writes) counts as never used.
function storeAsset(id, url, response, size) {
  return withIndex(id, async (c, index) => {
    await c.put(url, response)
    const now = Date.now()
    index.seen = now
    index.urls[url] = [size, now]
    const keys = new Set()
    for (const k of await c.keys()) {
      if (new URL(k.url).pathname === INDEX) continue
      keys.add(k.url)
      if (!index.urls[k.url]) index.urls[k.url] = [Number((await c.match(k))?.headers.get('content-length')) || 0, 0]
    }
    for (const u of Object.keys(index.urls)) if (!keys.has(u)) delete index.urls[u]
    let total = Object.values(index.urls).reduce((n, [s]) => n + s, 0)
    for (const [u, [s]] of Object.entries(index.urls).sort((a, b) => a[1][1] - b[1][1])) {
      if (total <= BUDGET) break
      await c.delete(u)
      delete index.urls[u]
      total -= s
    }
    return true
  })
}

// A hit tells its use to the index once a day at most: the order of the drops needs no more.
function usedAsset(id, url) {
  return withIndex(id, async (c, index) => {
    const e = index.urls[url]
    const now = Date.now()
    if (!e || now - e[1] < DAY) return false
    e[1] = now
    index.seen = now
    return true
  })
}

async function bootstrap(key) {
  const all = await self.clients.matchAll({ type: 'window' })
  // The window that shows that pod wins; else one that declared it can reach it (its page moved
  // to another pod, or the pod rides the gateway this window opened); else any bootstrap window.
  const owned = all.filter((c) => ownPods.has(c.id))
  return (
    owned.find((c) => ownPods.get(c.id).key === key) ||
    owned.find((c) => (ownPods.get(c.id).keys ?? []).includes(key)) ||
    owned[0] ||
    all.find((c) => c.url.includes('pod=')) ||
    null
  )
}

self.addEventListener('message', (e) => {
  if (e.data?.kind === 'skip') void self.skipWaiting()
  if (e.data?.kind === 'assets-budget' && e.data.bytes > 0) BUDGET = e.data.bytes
  if (e.data?.kind === 'own' && e.source) {
    // The build of the pod's front end names its cache when the pod told it (#73): a development
    // rebuild keeps its version, never its build. Else the version, as before.
    const build = e.data.build ?? ''
    const version = build || (e.data.version ?? '')
    ownPods.set(e.source.id, { pod: e.data.pod || '', key: e.data.key || '', keys: e.data.keys ?? [], version, build })
    const id = e.data.key || e.data.pod || e.source.id
    const prev = versions.get(id)
    versions.set(id, version)
    if (prev !== undefined && prev !== version) void dropOldVersions(id, version)
  }
})

// Which pod the assets of a window belong to: the key in the URL of the request when there is one
// (/pod/<key>/ of the relay origin), else the pod the window declared, else the pod in its link
// (the token mode, where the page has no prefix to be recognised by).
function owner(win, key) {
  const own = ownPods.get(win.id) ?? {}
  if (key || own.key) return { id: key || own.key, version: own.version ?? '', build: own.build ?? '' }
  const m = /[#&]pod=([^&]+)/.exec(win.url ?? '')
  const pod = own.pod || (m ? decodeURIComponent(m[1]) : '')
  return { id: pod || win.id, version: own.version ?? '', build: own.build ?? '' }
}

self.addEventListener('fetch', (event) => {
  const req = event.request
  const url = new URL(req.url)
  // The bootstrap page and the Service Worker itself come from the relay: the tunnel is not
  // open yet when the bootstrap page is loaded, so answering it from the pod would hang.
  // The manifest and the icons of the installable app come from the relay as well. The shell is
  // answered from the cache of this Service Worker (#73), the rest of /_relay is the network.
  const path = url.pathname === '/index.html' ? '/' : url.pathname
  if (url.origin === self.location.origin && req.method === 'GET' && inShell.has(path)) return event.respondWith(shell(req, path, event.clientId))
  if (url.pathname.startsWith('/_relay') || url.pathname === '/sw.js' || url.pathname === '/') return
  event.respondWith(handle(req, url, event.clientId))
})

async function handle(req, url, clientId) {
  // A page of another pod lives under /pod/<key>/ of this origin: the same origin for every pod
  // of the account, so the installed app never shows the bar of an outside site.
  let key = ''
  let path = url.pathname
  if (path.startsWith('/pod/')) {
    key = path.split('/')[2] ?? ''
    path = path.slice(('/pod/' + key).length) || '/'
  }
  // A page of a pod opened on its own (a new tab, a link Claude Code gave): the app only runs in
  // the frame of the bootstrap page, which opens that path there. A preview runs on its own.
  if (key && req.mode === 'navigate' && req.destination === 'document' && !path.startsWith('/__preview/')) {
    return Response.redirect(self.location.origin + '/#open=' + encodeURIComponent(url.pathname + url.search), 302)
  }
  const win = await bootstrap(key)
  if (!win) return new Response('The bootstrap page is not open.', { status: 503 })

  let preview = ''
  if (path.startsWith('/__preview/')) {
    preview = path.split('/')[2]
    path = path.slice(('/__preview/' + preview).length) || '/'
    if (clientId) owners.set(clientId, preview)
  } else if (clientId) {
    preview = owners.get(clientId) ?? ''
  }

  // An asset of this pod already carried through the tunnel once: answer it from here, without
  // waking the tunnel nor the pod. Only a plain GET of a pod page, and only the cache of the pod
  // that owns this window — two pods of the account never share an entry. The page of the pod is
  // there too, under the URL it was answered for, once the pod named the build it belongs to.
  const own = owner(win, key)
  if (own.id && !preview && req.method === 'GET' && !req.headers.has('range')) {
    try {
      for (const name of hashed(req.url) ? [ASSETS + own.id, pageCache(own.id, own.version)] : [pageCache(own.id, own.version)]) {
        const hit = await (await caches.open(name)).match(req)
        if (!hit) continue
        if (name.startsWith(ASSETS)) void usedAsset(own.id, req.url)
        // Told to the bootstrap page that serves this window: it adds it to what the load carried
        // from the cache (#204).
        try {
          win.postMessage({ kind: 'cached', bytes: Number(hit.headers.get('content-length')) || 0 })
        } catch {}
        return hit
      }
    } catch {}
  }

  const id = 'http:' + (pending.size + 1)
  const chan = new MessageChannel()
  const body = req.method === 'GET' || req.method === 'HEAD' ? null : await req.text()
  const headers = {}
  req.headers.forEach((v, k) => (headers[k] = v))
  if (Object.keys(decoders).length) {
    headers['accept-encoding'] = Object.keys(decoders).join(', ')
    headers['x-webide-decode'] = '1'
  }
  pending.set(id, chan)

  // The answer of the pod: the head as JSON, then the body as raw chunks, closed by an
  // empty one. The handler must be installed before the first message can arrive, so the
  // head and the chunks already received are buffered here.
  const got = []
  const head = new Promise((resolve) => {
    chan.port1.onmessage = (e) => {
      if (!e.data) {
        resolve(null)
        return
      }
      got.push(e.data)
      if (got.length === 1) resolve(e.data.head)
    }
  })
  win.postMessage(
    { kind: 'http', id, key, base: key ? '/pod/' + key : '', url: path + url.search, preview, method: req.method, headers, body, port: chan.port2 },
    [chan.port2],
  )

  const h = await Promise.race([head, new Promise((r) => setTimeout(() => r(null), 60000))])
  if (!h) return new Response('The pod did not answer.', { status: 504 })

  const out = new Headers(h.headers || {})
  out.set('access-control-allow-origin', '*')
  // A compressed answer is decoded on its way to the page: its length is the one of the encoded bytes.
  const format = decoders[(out.get('content-encoding') ?? '').toLowerCase()]
  if (format) {
    out.delete('content-encoding')
    out.delete('content-length')
  }
  // A redirect of the pod (/open sends the frame to the project page) is one the browser follows.
  const to = out.get('location')
  if (to && [301, 302, 303, 307, 308].includes(h.status)) {
    chan.port1.close()
    pending.delete(id)
    return Response.redirect(new URL(to, url).href, h.status)
  }

  // Keep a copy of what the pod says is immutable, for the next reload of the page, and of its
  // page when it names the build this window declared: the same build serves the same page for
  // the same URL. The copy is dropped as soon as it goes over the cap: a big file is streamed,
  // never stored. The copy is the decoded body, with its own length (what a hit reports, #204).
  const page = own.build && header(h.headers, 'x-webide-build') === own.build
  let keep = own.id && !preview && req.method === 'GET' && h.status === 200 && (immutable(h.headers) || page) ? [] : null
  let kept = 0
  const collect = (b) => {
    if (!keep) return
    if (kept + b.length > CACHE_MAX) {
      keep = null
      return
    }
    keep.push(b)
    kept += b.length
  }
  const store = () => {
    const parts = keep
    keep = null
    if (!parts) return
    const saved = new Headers(out)
    saved.set('content-length', String(kept))
    saved.delete('vary')
    const size = kept
    void roomFor(size).then((room) => {
      if (!room) return
      const response = new Response(join(parts), { status: h.status, headers: saved })
      if (hashed(req.url) && immutable(h.headers)) return storeAsset(own.id, req.url, response, size)
      return caches.open(pageCache(own.id, own.version)).then(async (c) => {
        if (!(await c.match(CREATED))) await c.put(CREATED, new Response(String(Date.now())))
        await c.put(req.url, response)
      })
    }).catch(() => {})
  }

  const raw = new ReadableStream({
    start(controller) {
      for (const m of got.slice(1)) controller.enqueue(bytes(m))
      chan.port1.onmessage = (e) => {
        if (!e.data) {
          controller.close()
          pending.delete(id)
          return
        }
        controller.enqueue(bytes(e.data))
      }
    },
    cancel() {
      pending.delete(id)
      chan.port1.close()
    },
  })
  const decoded = (format ? raw.pipeThrough(new DecompressionStream(format)) : raw).pipeThrough(
    new TransformStream({
      transform(b, controller) {
        controller.enqueue(b)
        collect(b)
      },
      flush: store,
    }),
  )
  return new Response(decoded, { status: h.status || 200, headers: out })
}

// A browser low on space keeps what it has: a copy is only written with room for four of it.
async function roomFor(size) {
  try {
    const { quota, usage } = await navigator.storage.estimate()
    return !quota || quota - (usage ?? 0) > size * 4
  } catch {
    return true
  }
}

// The pod names its headers in their canonical form (Go), so cache-control is looked for
// whatever the case: only an asset the pod says never changes is kept.
function immutable(headers) {
  return /immutable/i.test(header(headers, 'cache-control'))
}

function header(headers, name) {
  for (const k of Object.keys(headers ?? {})) if (k.toLowerCase() === name) return String(headers[k])
  return ''
}

function join(parts) {
  const out = new Uint8Array(parts.reduce((n, p) => n + p.length, 0))
  let at = 0
  for (const p of parts) {
    out.set(p, at)
    at += p.length
  }
  return out
}

function bytes(d) {
  return d instanceof Uint8Array ? d : new TextEncoder().encode(String(d))
}

// Push notifications: the pod encrypts the payload for this browser (RFC 8291), the relay only
// forwards the ciphertext, and the browser hands the decrypted JSON here: {title, body, url,
// tag}. The bootstrap link carries an opaque notification ID for the pod to resolve.
self.addEventListener('push', (e) => {
  let d = {}
  try {
    d = e.data ? e.data.json() : {}
  } catch {}
  e.waitUntil(self.registration.showNotification(d.title || 'Web IDE', {
    body: d.body || '', tag: d.tag || undefined, icon: '/icon-192.png', data: { url: d.url || '/' },
  }))
})

// A click opens the conversation or the ticket: in the bootstrap window of that pod when one is
// open (it moves its app there), else in a new window.
self.addEventListener('notificationclick', (e) => {
  e.notification.close()
  const done = openFrom(e.notification.data?.url || '/')
  try {
    e.waitUntil(done)
  } catch {} // a click dispatched by the tests has no waitUntil
})

async function openFrom(link) {
  const u = new URL(link, self.location.origin)
  if (u.origin !== self.location.origin || u.pathname !== '/') return
  const params = new URLSearchParams(u.hash.slice(1))
  const pod = params.get('pod')
  const all = await self.clients.matchAll({ type: 'window', includeUncontrolled: true })
  const win = pod && all.find((c) => new URLSearchParams(new URL(c.url).hash.slice(1)).get('pod') === pod)
  if (win) {
    win.postMessage({ kind: 'open', url: params.get('open') || '/app' })
    try {
      await win.focus()
    } catch {} // focus needs the click of the user
    return
  }
  await self.clients.openWindow(u.href)
}
