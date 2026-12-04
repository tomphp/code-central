// The service worker, public/sw.js, run against a stand-in worker scope:
// what it caches, what it answers a navigation with, the Push
// Notification it shows and where a tap on one goes.
import { readFileSync } from "node:fs";
import { join } from "node:path";
import { describe, expect, it } from "vitest";

const SOURCE = readFileSync(join(process.cwd(), "public/sw.js"), "utf8");
const ORIGIN = "https://laptop.tailnet.ts.net";
// TICKET is a Notification's navigate: the absolute URL of its in-app path (ADR 0088).
const TICKET = `${ORIGIN}/?ticket=cc-12`;

type Handler = (event: FakeEvent) => void;

interface FakeEvent {
  request?: { mode: string; url: string };
  data?: { json(): unknown };
  notification?: { data?: { navigate?: string }; close(): void };
  waitUntil(p: Promise<unknown>): void;
  respondWith(p: Promise<unknown>): void;
}

interface FakeWindow {
  url: string;
  focused: boolean;
  focus(): Promise<void>;
  navigate(url: string): Promise<void>;
}

// worker runs sw.js with network answering fetches, and returns its scope.
function worker(network: (url: string) => Promise<string | { status: number }> =(url) => Promise.resolve(`page ${url}`)) {
  const handlers = new Map<string, Handler>();
  const cached = new Map<string, unknown>();
  const shown: { title: string; options: unknown }[] = [];
  const windows: FakeWindow[] = [];
  const opened: string[] = [];
  const caches = {
    open: async () => ({ add: async (url: string) => void cached.set(url, await network(url)) }),
    keys: async () => [...cached.keys()].map(() => "code-central-offline-1"),
    delete: async () => true,
    match: async (url: string) => cached.get(url),
  };
  const self = {
    location: { origin: ORIGIN },
    addEventListener: (type: string, h: Handler) => handlers.set(type, h),
    skipWaiting: async () => undefined,
    registration: { showNotification: async (title: string, options: unknown) => void shown.push({ title, options }) },
    clients: {
      claim: async () => undefined,
      matchAll: async () => windows,
      openWindow: async (url: string) => void opened.push(url),
    },
  };
  new Function("self", "caches", "fetch", SOURCE)(self, caches, (r: { url: string }) => network(r.url));

  // dispatch fires one event and waits for what it waited on or answered with.
  const dispatch = async (type: string, init: Partial<FakeEvent> = {}) => {
    let waited: Promise<unknown> = Promise.resolve();
    let answer: Promise<unknown> | undefined;
    handlers.get(type)!({ waitUntil: (p) => (waited = p), respondWith: (p) => (answer = p), ...init });
    await waited;
    return answer && (await answer);
  };
  const openWindow = (url: string) => {
    const w: FakeWindow = { url, focused: false, focus: async () => void (w.focused = true), navigate: async (to) => void (w.url = to) };
    windows.push(w);
    return w;
  };
  return { dispatch, cached, shown, opened, openWindow };
}

const navigation = (url: string) => ({ request: { mode: "navigate", url } });

describe("the service worker", () => {
  it("keeps the offline page on install, and nothing else", async () => {
    const sw = worker();
    await sw.dispatch("install");
    expect([...sw.cached.keys()]).toEqual(["/offline.html"]);
  });

  it("answers a navigation from the network, caching nothing", async () => {
    const sw = worker();
    await sw.dispatch("install");
    expect(await sw.dispatch("fetch", navigation(`${ORIGIN}/?view=focus`))).toBe(`page ${ORIGIN}/?view=focus`);
    expect([...sw.cached.keys()]).toEqual(["/offline.html"]);
  });

  it("answers a navigation that fails with the offline page", async () => {
    let up = true;
    const sw = worker((url) => (up ? Promise.resolve(`page ${url}`) : Promise.reject(new TypeError("Load failed"))));
    await sw.dispatch("install");
    up = false;
    expect(await sw.dispatch("fetch", navigation(`${ORIGIN}/?view=focus`))).toBe("page /offline.html");
  });

  it.each([502, 503, 504])("answers a navigation that tailscale serve can't pass on, %i, with the offline page", async (status) => {
    let up = true;
    const sw = worker((url) => Promise.resolve(up ? `page ${url}` : { status }));
    await sw.dispatch("install");
    up = false;
    expect(await sw.dispatch("fetch", navigation(`${ORIGIN}/?view=focus`))).toBe("page /offline.html");
  });

  it("leaves API calls and other requests to the browser", async () => {
    const sw = worker();
    expect(await sw.dispatch("fetch", { request: { mode: "cors", url: `${ORIGIN}/api/operations/inbox` } })).toBeUndefined();
  });

  it("shows a pushed Notification with its tag, from the Declarative Web Push payload", async () => {
    const sw = worker();
    const notification = { title: "#12 needs you", body: "A Round", navigate: TICKET, tag: "cc-12", silent: false };
    await sw.dispatch("push", { data: { json: () => ({ web_push: 8030, notification }) } });
    expect(sw.shown).toEqual([
      { title: "#12 needs you", options: { body: "A Round", tag: "cc-12", silent: false, data: { navigate: TICKET } } },
    ]);
  });

  it.each([
    ["no payload", undefined],
    ["a payload that isn't JSON", { json: () => JSON.parse("Something needs you") }],
    ["a payload with no Notification", { json: () => ({}) }],
  ])("shows a plain Notification for %s, as a push must show one", async (_, data) => {
    const sw = worker();
    await sw.dispatch("push", { data });
    expect(sw.shown).toEqual([{ title: "Code Central", options: expect.objectContaining({ data: { navigate: "/?view=focus" } }) }]);
  });

  it("brings an open window of the app to the tapped Notification's path", async () => {
    const sw = worker();
    const w = sw.openWindow(`${ORIGIN}/?view=board`);
    let closed = false;
    await sw.dispatch("notificationclick", { notification: { data: { navigate: TICKET }, close: () => void (closed = true) } });
    expect(closed).toBe(true);
    expect(w).toMatchObject({ focused: true, url: TICKET });
    expect(sw.opened).toEqual([]);
  });

  it("opens the app at the tapped Notification's path when no window is open", async () => {
    const sw = worker();
    await sw.dispatch("notificationclick", { notification: { data: { navigate: TICKET }, close: () => undefined } });
    expect(sw.opened).toEqual([TICKET]);
  });

  it("opens the app's start when the Notification has no path", async () => {
    const sw = worker();
    await sw.dispatch("notificationclick", { notification: { close: () => undefined } });
    expect(sw.opened).toEqual([`${ORIGIN}/`]);
  });
});
