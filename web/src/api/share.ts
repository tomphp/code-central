// Sharing the change feed between a browser's tabs (code-central-1413). A
// browser opens at most six connections to one host over HTTP/1.1, for all
// its tabs, and a feed holds one for as long as it's followed: with a feed
// per tab, six tabs leave none for the refetch a notice asks for. So one
// tab, the holder of a Web Lock, follows the feed and passes each notice to
// the others over a BroadcastChannel; when it goes another takes over.
import type { EventHandlers } from "./api";
import type { ChangeEvent } from "./types";

export interface Tabs {
  locks: Pick<LockManager, "request">;
  channel(name: string): Channel;
}

interface Channel {
  postMessage(m: Message): void;
  onmessage: ((e: MessageEvent<Message>) => void) | null;
  close(): void;
}

type Message = { type: "event"; event: ChangeEvent } | { type: "open"; to?: string } | { type: "hello"; from: string };

// browserTabs is this browser's Tabs, or undefined where it can't share.
export function browserTabs(): Tabs | undefined {
  if (typeof BroadcastChannel === "undefined" || !globalThis.navigator?.locks) return undefined;
  return { locks: navigator.locks, channel: (name) => new BroadcastChannel(name) };
}

// shareFeed follows the feed named name through whichever tab holds it,
// calling h as follow would. A tab hears onOpen when the holder's feed is
// live, and again, as a reconnect, whenever the holder reconnects or
// changes, since notices may have been missed.
export function shareFeed(tabs: Tabs, name: string, follow: (h: EventHandlers) => () => void, h: EventHandlers): () => void {
  const me = Math.random().toString(36).slice(2);
  const ch = tabs.channel(name);
  const quit = new AbortController();
  let opened = false;
  let live = false;
  const announce = () => {
    h.onOpen?.({ reconnect: opened });
    opened = true;
  };

  ch.onmessage = ({ data }) => {
    if (data.type === "event") h.onEvent(data.event);
    else if (data.type === "open" && (!data.to || data.to === me)) announce();
    else if (data.type === "hello" && live) ch.postMessage({ type: "open", to: data.from });
  };
  const hold = () =>
    new Promise<void>((release) => {
      const stop = follow({
        onEvent: (event) => {
          h.onEvent(event);
          ch.postMessage({ type: "event", event });
        },
        onOpen: () => {
          live = true;
          announce();
          ch.postMessage({ type: "open" });
        },
      });
      quit.signal.addEventListener("abort", () => {
        stop();
        release();
      });
    });
  tabs.locks.request(name, { signal: quit.signal }, hold).catch(() => {
    // Stopped while waiting for the feed.
  });
  ch.postMessage({ type: "hello", from: me });

  return () => {
    quit.abort();
    ch.close();
  };
}
