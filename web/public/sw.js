// Code Central's service worker (Spec code-central-1446). It keeps one
// page, offline.html, for a navigation that fails, and caches nothing
// else: no data, no API response, no write. It shows a Push Notification
// where the browser has no Declarative Web Push, and a tap on one opens
// the app at the Notification's path.
const CACHE = "code-central-offline-1";
const OFFLINE = "/offline.html";

self.addEventListener("install", (event) => {
  event.waitUntil(
    caches
      .open(CACHE)
      .then((cache) => cache.add(OFFLINE))
      .then(() => self.skipWaiting()),
  );
});

self.addEventListener("activate", (event) => {
  event.waitUntil(
    caches
      .keys()
      .then((keys) => Promise.all(keys.filter((k) => k !== CACHE).map((k) => caches.delete(k))))
      .then(() => self.clients.claim()),
  );
});

// UNREACHABLE are tailscale serve's answers when Code Central isn't.
const UNREACHABLE = [502, 503, 504];

self.addEventListener("fetch", (event) => {
  if (event.request.mode !== "navigate") return;
  const offline = () => caches.match(OFFLINE);
  event.respondWith(
    fetch(event.request).then((response) => (UNREACHABLE.includes(response.status) ? offline() : response), offline),
  );
});

// A push must show a Notification, so one the payload lacks is a plain one.
const PLAIN = { title: "Code Central", body: "Something needs you.", navigate: "/?view=focus" };

// The payload is Declarative Web Push's: {web_push: 8030, notification}.
self.addEventListener("push", (event) => {
  const n = notificationOf(event.data);
  event.waitUntil(
    self.registration.showNotification(n.title, { body: n.body, tag: n.tag, silent: n.silent, data: { navigate: n.navigate } }),
  );
});

function notificationOf(data) {
  try {
    return data.json().notification ?? PLAIN;
  } catch {
    return PLAIN;
  }
}

self.addEventListener("notificationclick", (event) => {
  event.notification.close();
  const url = new URL(event.notification.data?.navigate ?? "/", self.location.origin).href;
  event.waitUntil(openApp(url));
});

// openApp brings an open window of the app to url, or opens one there.
async function openApp(url) {
  const [open] = await self.clients.matchAll({ type: "window", includeUncontrolled: true });
  if (!open) return self.clients.openWindow(url);
  await open.focus();
  return open.navigate(url).catch(() => self.clients.openWindow(url));
}
