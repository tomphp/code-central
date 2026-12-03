import { describe, expect, it, vi } from "vitest";
import type { EventHandlers } from "./api";
import { shareFeed, type Tabs } from "./share";
import type { ChangeEvent } from "./types";

// A browser's tabs: one lock queue, and channels that reach every other
// open channel of the same name.
function browser(): Tabs {
  const waiting: { grant(): Promise<void> }[] = [];
  let held = false;
  const next = () => {
    if (held) return;
    const w = waiting.shift();
    if (!w) return;
    held = true;
    w.grant().finally(() => {
      held = false;
      next();
    });
  };
  const open = new Set<{ name: string; onmessage: ((e: MessageEvent) => void) | null }>();
  return {
    locks: {
      request: ((_name: string, opts: LockOptions, cb: () => Promise<void>) =>
        new Promise<void>((resolve, reject) => {
          const w = { grant: () => cb().then(resolve, reject) };
          opts.signal?.addEventListener("abort", () => {
            const i = waiting.indexOf(w);
            if (i < 0) return;
            waiting.splice(i, 1);
            reject(new DOMException("aborted", "AbortError"));
          });
          waiting.push(w);
          queueMicrotask(next);
        })) as LockManager["request"],
    },
    channel(name) {
      const ch = {
        name,
        onmessage: null as ((e: MessageEvent) => void) | null,
        postMessage(data: unknown) {
          for (const other of open) if (other !== ch && other.name === name) queueMicrotask(() => other.onmessage?.({ data } as MessageEvent));
        },
        close: () => open.delete(ch),
      };
      open.add(ch);
      return ch;
    },
  };
}

// The service's feed: how many follow it, and a way to send them a notice
// or open their feed.
function feed() {
  const followers = new Set<EventHandlers>();
  return {
    followers,
    follow: (h: EventHandlers) => {
      followers.add(h);
      return () => followers.delete(h);
    },
    open: () => followers.forEach((h) => h.onOpen?.({ reconnect: false })),
    send: (e: ChangeEvent) => followers.forEach((h) => h.onEvent(e)),
  };
}

function tab(b: Tabs, f: ReturnType<typeof feed>) {
  const h = { onEvent: vi.fn(), onOpen: vi.fn() };
  return { h, stop: shareFeed(b, "events", f.follow, h) };
}

const notice = { type: "project.changed", project: "acme" } as unknown as ChangeEvent;
// settle runs the microtasks the fake locks and channels deliver on.
async function settle() {
  for (let i = 0; i < 20; i++) await Promise.resolve();
}

describe("shareFeed", () => {
  it("follows the feed once for all tabs and passes every notice to each", async () => {
    const b = browser();
    const f = feed();
    const tabs = [tab(b, f), tab(b, f), tab(b, f)];
    await settle();
    f.open();
    f.send(notice);
    await settle();

    expect(f.followers.size).toBe(1);
    for (const t of tabs) {
      expect(t.h.onEvent).toHaveBeenCalledWith(notice);
      expect(t.h.onOpen).toHaveBeenCalledWith({ reconnect: false });
    }
  });

  it("tells a tab opened after the feed is live that it is live", async () => {
    const b = browser();
    const f = feed();
    tab(b, f);
    await settle();
    f.open();
    const late = tab(b, f);
    const other = tab(b, f);
    await settle();

    expect(late.h.onOpen).toHaveBeenCalledExactlyOnceWith({ reconnect: false });
    expect(other.h.onOpen).toHaveBeenCalledExactlyOnceWith({ reconnect: false });
  });

  it("hands the feed to another tab when its tab closes, and the rest refetch", async () => {
    const b = browser();
    const f = feed();
    const first = tab(b, f);
    const [second, third] = [tab(b, f), tab(b, f)];
    await settle();
    f.open();
    await settle();

    first.stop();
    await settle();
    expect(f.followers.size).toBe(1);
    f.open();
    f.send(notice);
    await settle();

    expect(first.h.onEvent).not.toHaveBeenCalled();
    for (const t of [second, third]) {
      expect(t.h.onOpen).toHaveBeenLastCalledWith({ reconnect: true });
      expect(t.h.onEvent).toHaveBeenCalledWith(notice);
    }
  });

  it("stops waiting for the feed when a tab that never held it closes", async () => {
    const b = browser();
    const f = feed();
    const first = tab(b, f);
    tab(b, f).stop();
    await settle();
    first.stop();
    await settle();

    expect(f.followers.size).toBe(0);
  });
});
