// Service worker: lets the PWA install and open offline.
// Static files are network first: the browser always gets the latest file,
// and the cached copy is only used offline. HTML pages are never cached.
// Change VERSION when you add or remove a file in SHELL.

const VERSION = "negociant-v6";

const SHELL = [
  "/offline.html",
  "/styles/style.css",
  "/styles/abstracts/_color.css",
  "/styles/abstracts/_typography.css",
  "/styles/abstracts/_size.css",
  "/styles/base/_reset.css",
  "/styles/base/_typography.css",
  "/styles/layout/_page.css",
  "/styles/components/_nav.css",
  "/styles/components/_button.css",
  "/styles/components/_pill.css",
  "/styles/components/_queue.css",
  "/styles/components/_usage.css",
  "/styles/components/_form.css",
  "/styles/components/_capture.css",
  "/styles/components/_job.css",
  "/styles/components/_library.css",
  "/styles/components/_table.css",
  "/styles/components/_tasting.css",
  "/styles/components/_empty.css",
  "/styles/components/_toast.css",
  "/scripts/htmx.min.js",
  "/scripts/app.js",
  "/images/icon.svg",
  "/images/icon-192.png",
];

self.addEventListener("install", (event) => {
  event.waitUntil(caches.open(VERSION).then((cache) => cache.addAll(SHELL)));
  self.skipWaiting();
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches.keys().then((keys) =>
      Promise.all(keys.filter((key) => key !== VERSION).map((key) => caches.delete(key)))
    )
  );
  self.clients.claim();
});

self.addEventListener("fetch", (event) => {
  const request = event.request;
  if (request.method !== "GET") return;

  const url = new URL(request.url);
  if (url.origin !== self.location.origin) return;

  // Pages: network first, offline page when the network fails.
  if (request.mode === "navigate") {
    event.respondWith(fetch(request).catch(() => caches.match("/offline.html")));
    return;
  }

  // Static shell files: network first, update the cache, cache when offline.
  if (SHELL.includes(url.pathname)) {
    event.respondWith(
      fetch(request)
        .then((response) => {
          if (response.ok) {
            const copy = response.clone();
            caches.open(VERSION).then((cache) => cache.put(request, copy));
          }
          return response;
        })
        .catch(() => caches.match(request))
    );
  }
});
