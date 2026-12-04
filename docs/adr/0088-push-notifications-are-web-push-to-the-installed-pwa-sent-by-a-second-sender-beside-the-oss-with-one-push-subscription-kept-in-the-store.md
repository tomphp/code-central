# Push Notifications are Web Push to the installed PWA, sent by a second Sender beside the OS's, with one Push Subscription kept in the Store

`notify` turns events into Notifications (the reasons, the Window, once per Claim, once per commit) and hands each one to a `Sender`, which until now showed it on the laptop. When the human is away from the laptop with only their phone, which reaches the service over the tailnet (ADR 0087), those Notifications go unseen.

## Decision

Every Notification also goes to the phone as a **Push Notification**: Web Push to Code Central installed as a PWA on the phone's home screen.

- **One fixed channel.** There is no channel picker. The phone gets the same events, with the same title and body, as the laptop does. Both devices always get them: there is no away detection and no quiet hours, and nothing clears a Notification on one device when the other is read. There is no badge.
- **A second Sender beside the OS's.** `serve` gives `notify` a fan-out of the OS Sender and the **Web Push Sender** through the existing `Sender` seam, so `notify`'s rules apply once to both. `--no-notify`, or local Notifications not on, silences both. The Web Push Sender lives in its own `webpush` package outside `core`, using `webpush-go`, and reads the phone area only through a small interface.
- **Declarative Web Push.** The payload is a Declarative Web Push message (`web_push: 8030`): title, body, `navigate` (the absolute `https://<Tailnet Address>` URL of the Notification's in-app path), `tag` and `silent: false`. The phone shows it without running the service worker. The service worker reads the same JSON to show it on a browser without Declarative Web Push.
- **The tag rule.** A Notification's **Tag** is the Ticket's ID for an event about one Ticket, the Project's key for a Watcher error or a Managed Factory event, and `code-central` for a summary, the startup summary included. A newer Notification with the same Tag replaces the older one on the phone. The Tag is also the Web Push `Topic`, so the push service replaces an undelivered message about the same thing. A Topic may hold only up to 32 base64url characters, so a Tag that can't be one is sent without a Topic. A Ticket's tap opens `/?view=focus&ticket=<id>`, and a Project's or a summary's opens `/?view=focus`. The OS Sender's URL is unchanged.
- **Sent only when the phone can open it.** The Sender sends only while there is a Push Subscription and the Tailnet State is on. Otherwise it drops the Notification and logs why, once per change of why.
- **Fire and forget.** `Send` doesn't wait. It queues the Notification for one background goroutine, which posts it with `Urgency: high`, a TTL of 24 hours and a 10-second timeout, and never retries. A full queue drops the Notification.
- **The push service's answer is kept.** A 2xx clears the last failure. A 404 or 410 means the Push Subscription has gone: it is cleared, and the last failure says it expired. Any other answer, or none, is the last failure, and the Push Subscription is kept. Each change is announced as `phone.changed`.
- **The Push record in the Store.** A global Store record beside Options holds the VAPID key pair and the one Push Subscription (its endpoint, keys, device label and when it was made). The service makes the VAPID keys when it starts on a Store without them, and keeps them. The private key never leaves the service. Setting a Push Subscription replaces the one before. Because the record is in the Store, `--store <scratch>` isolates it, and a test or demo service never sends to the human's phone.

## Considered Options

- **ntfy, Pushover or a messaging bot (Telegram, Slack).** Rejected: each is another account or app to set up, and it sends Ticket titles through a third party. A tap would open that app, not Code Central.
- **A channel picker.** Rejected: one human with one phone needs one channel. A picker would add settings and code paths for nobody.
- **Away detection, or quiet hours.** Rejected: guessing whether the human is at the laptop gets it wrong both ways, and the phone's own Focus modes already silence it when they choose.
- **Silent pushes to clear a Notification read on the other device, and a badge count.** Rejected: iOS requires every push to show a Notification, so a silent push would show one. A badge would need its own count and updates.
- **Keeping the subscription outside the Store** (a file in the state directory, or the browser's storage). Rejected: a scratch `--store` would share the human's subscription and push to their phone from a test or demo.

## Consequences

Push Notifications work only with the PWA installed on the phone's home screen (iOS 16.4 or later, and 18.4 or later for Declarative Web Push) and the Tailnet State on. One phone at a time: subscribing on another device replaces the first. Several services sharing a Postgres Store would each send to the one Push Subscription, which is accepted because the feature is for one laptop. A Notification sent while the phone can't be reached waits at the push service for up to 24 hours. A failure in the push service shows in Get Phone, but it is not retried, so that Notification reaches only the laptop.
