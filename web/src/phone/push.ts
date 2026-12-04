// Push Notifications in this browser (Spec code-central-1446): what it
// needs before it can receive them, and subscribing it with the service's
// VAPID public key. The browser is reached through a PushWindow, which the
// real window is, so tests stand in a fake PushManager and service worker.
import type { BrowserPushSubscription } from "../api/types";

// PushSubscriptionHandle and PushManagerHandle are the parts of the
// browser's PushSubscription and PushManager that Push uses.
export interface PushSubscriptionHandle {
  readonly endpoint: string;
  toJSON(): unknown;
  unsubscribe(): Promise<boolean>;
}

export interface PushManagerHandle {
  getSubscription(): Promise<PushSubscriptionHandle | null>;
  subscribe(options: { userVisibleOnly: boolean; applicationServerKey: Uint8Array<ArrayBuffer> }): Promise<PushSubscriptionHandle>;
}

// PushWindow is the part of window that Push Notifications use.
export interface PushWindow {
  navigator: {
    userAgent: string;
    maxTouchPoints?: number;
    // standalone is iOS's alone: true when opened from the Home Screen.
    standalone?: boolean;
    serviceWorker?: { ready: Promise<{ pushManager: PushManagerHandle }> };
  };
  PushManager?: unknown;
  Notification?: { requestPermission(): Promise<NotificationPermission> };
}

// Push is Push Notifications in one browser.
export interface Push {
  // need is what the browser needs before it can push; none when it can.
  need?: string;
  // device is the label the Push Subscription is kept under.
  device: string;
  // endpoint is this browser's Push Subscription's, none without one.
  endpoint(): Promise<string | undefined>;
  // subscribe asks for permission, then subscribes with the VAPID public
  // key, in place of any Push Subscription this browser had.
  subscribe(vapidPublicKey: string): Promise<BrowserPushSubscription>;
  unsubscribe(): Promise<void>;
}

// What a browser is told when it can't push, or may not.
export const NEED_HOME_SCREEN =
  "To get Push Notifications on this iPhone or iPad, add Code Central to the Home Screen (Share, then Add to Home Screen) and open it from there.";
export const NEED_PUSH_API = "This browser can't get Push Notifications: it needs service workers and the Push API, over HTTPS.";
export const PERMISSION_REFUSED = "Notifications are blocked for Code Central. Allow them in the device's Settings, then turn them on again.";

// pushOf is Push Notifications in the browser w.
export function pushOf(w: PushWindow): Push {
  const sw = w.navigator.serviceWorker;
  const manager = () => sw!.ready.then((r) => r.pushManager);
  const need = needOf(w);
  return {
    need,
    device: deviceOf(w.navigator),
    endpoint: async () => (need ? undefined : (await (await manager()).getSubscription())?.endpoint),
    subscribe: async (key) => {
      // Asked first, inside the tap, as iOS wants.
      const asked = w.Notification!.requestPermission();
      if ((await asked) !== "granted") throw new Error(PERMISSION_REFUSED);
      const m = await manager();
      await (await m.getSubscription())?.unsubscribe();
      const s = await m.subscribe({ userVisibleOnly: true, applicationServerKey: fromBase64url(key) });
      return s.toJSON() as BrowserPushSubscription;
    },
    unsubscribe: async () => {
      await (await (await manager()).getSubscription())?.unsubscribe();
    },
  };
}

// needOf is what w lacks to push. iOS gives the Push API to Home Screen
// apps alone, and only iOS has navigator.standalone.
function needOf(w: PushWindow): string | undefined {
  if (w.navigator.serviceWorker && w.PushManager && w.Notification) return undefined;
  return w.navigator.standalone === false ? NEED_HOME_SCREEN : NEED_PUSH_API;
}

// deviceOf names the device a browser runs on. An iPad's Safari says it
// is a Mac, which has no touch screen.
function deviceOf({ userAgent, maxTouchPoints = 0 }: PushWindow["navigator"]): string {
  if (/Macintosh/.test(userAgent) && maxTouchPoints > 1) return "iPad";
  for (const [pattern, device] of DEVICES) if (pattern.test(userAgent)) return device;
  return "a browser";
}

const DEVICES: [RegExp, string][] = [
  [/iPhone/, "iPhone"],
  [/iPad/, "iPad"],
  [/Android/, "Android"],
  [/Macintosh/, "Mac"],
  [/Windows/, "Windows"],
  [/Linux/, "Linux"],
];

function fromBase64url(s: string): Uint8Array<ArrayBuffer> {
  const b = atob(s.replace(/-/g, "+").replace(/_/g, "/"));
  return Uint8Array.from(b, (c) => c.charCodeAt(0));
}
