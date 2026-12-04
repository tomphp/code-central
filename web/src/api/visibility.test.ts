import { afterEach, describe, expect, it, vi } from "vitest";
import { createHttpApi } from "./http";

// The per-view streams (Transcript, Chat, Factory Log) hold no connection
// while the tab is hidden, so background tabs don't use up the browser's pool.

const encoder = new TextEncoder();

// A fetch whose streams stay open until aborted, recording each request.
function openStreams() {
  const requests: { url: string; lastId?: string; aborted: boolean }[] = [];
  const fetch = ((url: string, init: RequestInit) => {
    const req = { url, lastId: (init.headers as Record<string, string>)["Last-Event-ID"], aborted: false };
    requests.push(req);
    const body = new ReadableStream({
      start(c) {
        c.enqueue(encoder.encode(`event: line\nid: 7\ndata: {"n":7}\n\n`));
        init.signal?.addEventListener("abort", () => {
          req.aborted = true;
          c.error(new Error("aborted"));
        });
      },
    });
    return Promise.resolve(new Response(body, { status: 200 }));
  }) as unknown as typeof globalThis.fetch;
  return { requests, fetch };
}

function setVisibility(state: "visible" | "hidden") {
  Object.defineProperty(document, "visibilityState", { configurable: true, get: () => state });
  document.dispatchEvent(new Event("visibilitychange"));
}

// eslint-disable-next-line no-restricted-syntax -- lets the stub's stream and the follow loop run a turn
const settle = (ms = 0) => new Promise((r) => setTimeout(r, ms));

describe("per-view streams follow the tab's visibility", () => {
  afterEach(() => setVisibility("visible"));

  it("closes the stream while hidden and resumes from the last id when visible", async () => {
    const { requests, fetch } = openStreams();
    const lines: unknown[] = [];
    const api = createHttpApi({ fetch, retryMs: 5 });
    const stop = api.subscribeFactoryLog("acme", { onLine: (l) => lines.push(l) });
    await settle();
    expect(requests).toHaveLength(1);

    setVisibility("hidden");
    await settle(30); // several retryMs: a reconnect would have happened by now
    expect(requests[0]!.aborted).toBe(true);
    expect(requests).toHaveLength(1);

    setVisibility("visible");
    await settle();
    expect(requests).toHaveLength(2);
    expect(requests[1]!.lastId).toBe("7");
    stop();
  });

  it("holds one connection after the tab hides and shows again at once", async () => {
    const { requests, fetch } = openStreams();
    const stop = createHttpApi({ fetch, retryMs: 5 }).subscribeTranscript("acme", "acme-1", 1, { onEvent: vi.fn() });
    await settle();

    setVisibility("hidden");
    setVisibility("visible");
    await settle(30);
    expect(requests.filter((r) => !r.aborted)).toHaveLength(1);
    stop();
  });

  it("does not connect when subscribed while hidden, until visible", async () => {
    setVisibility("hidden");
    const { requests, fetch } = openStreams();
    const stop = createHttpApi({ fetch }).subscribeChat("acme", { onConversation: vi.fn() });
    await settle();
    expect(requests).toHaveLength(0);

    setVisibility("visible");
    await settle();
    expect(requests).toHaveLength(1);
    stop();
  });
});
