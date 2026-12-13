/* kwatch dashboard: the service worker. It shows the notifications
   kwatch pushes (push_run.go), with or without a kwatch tab open, and
   opens the issue in a new tab when one is clicked. A new version takes over at
   once (skipWaiting, clients.claim): nobody has to subscribe again. Every notification stays until
   it is closed: on some computers (macOS among them) a notification
   that leaves on its own is never shown. It caches nothing and handles
   no requests: every page and file comes from kwatch. */
"use strict";

/* ICON is the kwatch logo beside each notification (a bitmap: not
   every system draws SVG there); the server fills in its address. */
var ICON = "{{asset:icon-192.png}}";

self.addEventListener("install", function () { self.skipWaiting(); });
self.addEventListener("activate", function (e) {
  e.waitUntil(self.clients.claim());
});

/* safeURL keeps a link inside the dashboard. */
function safeURL(u) {
  return typeof u === "string" && u.charAt(0) === "/" &&
    u.charAt(1) !== "/" && u.charAt(1) !== "\\" ? u : "/";
}

/* badge puts the urgent count on the installed app's icon; 0 clears
   it. Browsers without it ignore it. */
function badge(n) {
  var nav = self.navigator;
  if (typeof n !== "number" || !nav.setAppBadge) return Promise.resolve();
  return (n > 0 ? nav.setAppBadge(n) : nav.clearAppBadge()).catch(function () {});
}

self.addEventListener("push", function (e) {
  var m = {};
  try { m = (e.data && e.data.json()) || {}; } catch (err) { m = {}; }
  var tag = typeof m.tag === "string" && m.tag ? m.tag : "kwatch";
  e.waitUntil(badge(m.badge).then(function () {
    return self.registration.showNotification(
      typeof m.title === "string" && m.title ? m.title : "kwatch", {
        body: typeof m.body === "string" ? m.body : "",
        tag: tag, renotify: true, requireInteraction: true, icon: ICON,
        data: { url: safeURL(m.url) }
      });
  }));
});

/* The browser renewed the subscription (some do now and then): hand
   the new one to kwatch, which keeps this browser's settings. Without
   a sign-in it fails, and the next sign-in subscribes again. */
self.addEventListener("pushsubscriptionchange", function (e) {
  var old = e.oldSubscription;
  var key = old && old.options && old.options.applicationServerKey;
  e.waitUntil(Promise.resolve(e.newSubscription || (key &&
    self.registration.pushManager.subscribe({ userVisibleOnly: true,
      applicationServerKey: key }))).then(function (sub) {
    if (!sub) return null;
    return fetch("/api/push", { method: "POST",
      credentials: "same-origin",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ subscription: sub.toJSON(),
        replaces: old ? old.endpoint : "" }) });
  }).catch(function () { /* the next sign-in subscribes again */ }));
});

/* address: the notification's page as a full address inside the
   dashboard: the worker's scope (the dashboard's root, so a dashboard
   served under a path prefix keeps it) plus the page. */
function address(n) {
  var path = safeURL(n && n.data && n.data.url);
  return new URL(path.slice(1), self.registration.scope).href;
}

/* A click opens the page of the notification (the issue; the Overview
   for the test one) in a new tab. Only opening a tab is sure to bring
   the browser forward: focusing a kwatch tab already open picks the
   tab but can leave the browser behind another app (macOS), while the
   browser still reports the tab as focused, so the click seemed to do
   nothing. */
self.addEventListener("notificationclick", function (e) {
  e.notification.close();
  e.waitUntil(self.clients.openWindow(address(e.notification)));
});
