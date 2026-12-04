// A stand-in browser for Push Notifications: a PushWindow with a fake
// PushManager behind a fake service worker, and the Notification
// permission prompt's answer.
import type { BrowserPushSubscription } from "../api/types";
import type { PushManagerHandle, PushSubscriptionHandle, PushWindow } from "./push";

// PUSH_SUBSCRIPTION is a browser's PushSubscription.toJSON(): p256dh is
// P-256's base point, a key the service takes.
export const PUSH_SUBSCRIPTION: BrowserPushSubscription = {
  endpoint: "https://push.example/send/1",
  keys: { p256dh: "BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU", auth: "BwcHBwcHBwcHBwcHBwcHBw" },
};

// IPHONE and IPAD are Safari's user agents on each; an iPad's says Mac.
export const IPHONE = "Mozilla/5.0 (iPhone; CPU iPhone OS 18_4 like Mac OS X) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.4 Mobile/15E148 Safari/604.1";
export const IPAD = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/605.1.15 (KHTML, like Gecko) Version/18.4 Safari/605.1.15";

// FakePushBrowser is a browser that can push, opened from the Home Screen.
export class FakePushBrowser implements PushWindow {
  readonly navigator: PushWindow["navigator"];
  readonly PushManager = class {};
  readonly Notification = { requestPermission: async () => (this.permission = this.prompt) };
  // permission is the Notification permission; prompt is what the human answers when asked.
  permission: NotificationPermission = "default";
  prompt: NotificationPermission = "granted";
  // subscription is this browser's Push Subscription, and key the VAPID public key it was made with.
  subscription?: PushSubscriptionHandle;
  key?: Uint8Array;
  private made = 0;

  constructor(userAgent = IPHONE, maxTouchPoints = 5) {
    const manager: PushManagerHandle = {
      getSubscription: async () => this.subscription ?? null,
      subscribe: async ({ applicationServerKey }) => {
        if (this.permission !== "granted") throw new DOMException("permission denied", "NotAllowedError");
        if (this.subscription) throw new DOMException("already subscribed", "InvalidStateError");
        this.key = applicationServerKey;
        return (this.subscription = this.handle(`${PUSH_SUBSCRIPTION.endpoint.replace(/\d+$/, "")}${++this.made}`));
      },
    };
    this.navigator = { userAgent, maxTouchPoints, standalone: true, serviceWorker: { ready: Promise.resolve({ pushManager: manager }) } };
  }

  private handle(endpoint: string): PushSubscriptionHandle {
    const s: PushSubscriptionHandle = {
      endpoint,
      toJSON: () => ({ ...PUSH_SUBSCRIPTION, endpoint, expirationTime: null }),
      unsubscribe: async () => {
        if (this.subscription === s) this.subscription = undefined;
        return true;
      },
    };
    return s;
  }
}

// notInstalled is iOS Safari before Code Central is on the Home Screen:
// no Push API, and navigator.standalone false.
export function notInstalled(): PushWindow {
  return { navigator: { userAgent: IPHONE, standalone: false } };
}

// noPushAPI is a browser with no service workers or Push API.
export function noPushAPI(): PushWindow {
  return { navigator: { userAgent: "Mozilla/5.0 (X11; Linux x86_64) Firefox/140.0" } };
}
