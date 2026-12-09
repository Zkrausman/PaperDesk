// Generated from this source plus the build's exact static asset list.
// Never intercept API, photo, import, workspace or write requests.
const CACHE_PREFIX = "paperdesk-next-static-";
const CACHE_NAME = CACHE_PREFIX + "__PAPERDESK_VERSION__";
const STATIC_FILES = __PAPERDESK_ASSETS__;
const STATIC_SET = new Set(STATIC_FILES);
const OFFLINE = "/studio-next/offline.html";
self.addEventListener("install",event=>{
  event.waitUntil(caches.open(CACHE_NAME).then(cache=>cache.addAll(STATIC_FILES)));
});
self.addEventListener("activate",event=>{
  event.waitUntil(caches.keys().then(names=>Promise.all(names.filter(n=>n.startsWith(CACHE_PREFIX)&&n!==CACHE_NAME).map(n=>caches.delete(n)))));
});
self.addEventListener("fetch",event=>{
  const request=event.request;
  if(request.method!=="GET")return;
  const url=new URL(request.url);
  if(url.origin!==self.location.origin||url.search!=="")return;
  if(request.mode==="navigate"&&url.pathname==="/studio-next/"){
    // The live HTML carries a fresh server nonce; never persist that
    // response. Only the standalone, private-data-free reconnect shell.
    event.respondWith(fetch(request).catch(async()=>{
      const cache=await caches.open(CACHE_NAME);
      return (await cache.match(OFFLINE))||new Response("PaperDesk host unavailable. Reconnect and reload.",{status:503,headers:{"Content-Type":"text/plain; charset=utf-8"}});
    }));
    return;
  }
  if(!STATIC_SET.has(url.pathname))return;
  // Exact generated allowlist; no runtime cache writes.
  event.respondWith(caches.open(CACHE_NAME).then(async cache=>(await cache.match(url.pathname))||fetch(request)));
});
