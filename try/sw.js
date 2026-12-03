// The relay for universaladmin.dev/try. The admin runs in an iframe at
// /try/app/ and asks its server for pages and data, as it always does; here
// there is no server, so this worker hands each request to the /try/ page,
// where the program runs (built for the browser), and returns its answer.
// The app's static files (app/assets/) come from the site as usual.

self.addEventListener('install', () => self.skipWaiting())
self.addEventListener('activate', (event) => event.waitUntil(self.clients.claim()))

const scope = new URL(self.registration.scope).pathname // /try/
const app = scope + 'app/'

self.addEventListener('fetch', (event) => {
  const url = new URL(event.request.url)
  if (url.origin !== self.location.origin || !url.pathname.startsWith(app)) return
  if (url.pathname.startsWith(app + 'assets/')) return
  event.respondWith(relay(event.request, url))
})

async function relay(request, url) {
  const page = (await self.clients.matchAll({ type: 'window' })).find((c) => new URL(c.url).pathname === scope)
  if (!page) {
    return new Response('The admin runs inside universaladmin.dev/try: open that page to start it again.', { status: 503, headers: { 'Content-Type': 'text/plain; charset=utf-8' } })
  }
  const headers = {}
  request.headers.forEach((v, k) => { headers[k] = v })
  const body = request.method === 'GET' || request.method === 'HEAD' ? null : new Uint8Array(await request.arrayBuffer())
  // The program sees the path a proxy at a sub-path would send: without /try/app.
  const path = '/' + url.pathname.slice(app.length) + url.search
  const answer = await new Promise((resolve) => {
    const channel = new MessageChannel()
    channel.port1.onmessage = (m) => resolve(m.data)
    page.postMessage({ type: 'ua-request', method: request.method, path, headers, body }, [channel.port2])
  })
  // The program forbids framing (X-Frame-Options), which guards it on a
  // server; here the frame is the point, and the page is our own.
  const headers2 = Object.fromEntries(Object.entries(answer.headers).filter(([k]) => k.toLowerCase() !== 'x-frame-options'))
  const empty = [101, 204, 205, 304].includes(answer.status)
  return new Response(empty ? null : answer.body, { status: answer.status, headers: headers2 })
}
