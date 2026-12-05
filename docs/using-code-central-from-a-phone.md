# Using Code Central from a phone

Answer a Round, accept work or read Focus Mode from your iPhone, and get a Push Notification when something needs you. The phone reaches the service over your [Tailscale](https://tailscale.com) tailnet, through `tailscale serve`. Nothing is exposed to the internet, and Code Central still has no authentication of its own: the tailnet is the gate.

You set this up once.

## What you need

- Code Central running as [a service](running-as-a-service.md), or `code-central serve`, on the laptop.
- Tailscale on the laptop and on the phone, logged in as the same user.
- iOS 16.4 or later on the phone, to install the app and turn Push on. iOS 18.4 or later for Declarative Web Push, which shows each Notification without any code of Code Central's running on the phone.

## 1. Turn on HTTPS Certificates

Push needs HTTPS. In the Tailscale admin console, open **DNS** and turn on **HTTPS Certificates**.

> **Note:** Tailscale issues the certificates through Let's Encrypt, and every certificate is published in the public Certificate Transparency logs, machine name included. Your laptop's `<machine>.<tailnet>.ts.net` name becomes publicly visible. Rename the machine first if the name says more than you want to share.

## 2. Let your user run `tailscale serve` (Linux only)

On Linux, `tailscale serve` needs root unless you make yourself the operator. Once:

```sh
sudo tailscale set --operator=$USER
```

## 3. Proxy HTTPS to the service

Code Central never runs or changes `tailscale serve`: the setup is yours. Point it at the service's port (7733 unless you [changed it](running-as-a-service.md#changing-the-port)):

```sh
tailscale serve --bg 7733
```

It proxies `https://<machine>.<tailnet>.ts.net` to `127.0.0.1:7733` and keeps doing so across restarts. `tailscale serve status` shows it, and `tailscale serve reset` takes it away.

## 4. Check that Code Central follows it

`serve` prints a Tailnet line on start, and again whenever it changes:

```
Tailnet: https://laptop.tail1234.ts.net for zoe@example.com
```

When the phone can't reach the service yet, the line says why:

```
Tailnet: off (no Serve config proxies HTTPS to this port)
```

The other reasons are `Tailscale is not installed or not running`, `logged out of Tailscale` and `this machine is a tagged node`. Under `service install` the line is in the [service log](running-as-a-service.md#the-service-log). The same state shows in **Options**, in the **Tailnet** block of the **Phone** section, and follows `tailscaled` live, so fixing the cause turns it on within moments.

Code Central admits requests for the Tailnet Address only from the Tailscale login that owns this machine (`zoe@example.com` above). Anyone else on the tailnet is refused.

## 5. Open it on the phone

With the Tailnet line on, the **Tailnet** block in Options on the laptop shows the address and a QR code. Scan it with the phone's camera and open the link in **Safari**: installing and turning on Push work only from the Home Screen app that Safari adds.

The Inbox tab in the bottom bar opens the list you last picked in the Inbox's Lists strip (Needs Me, All Tickets, a State or Specs), so coming back from Focus Mode or the Board lands where you left off. A link that names its own list, such as a notification's Ticket, opens what it names and doesn't change that.

## 6. Add it to the Home Screen

In Safari, tap **Share**, then **Add to Home Screen**. Open Code Central from the new icon: it opens on Focus Mode without Safari's address bar.

If the laptop is asleep or off the tailnet, the app shows `Code Central can't be reached. Is the laptop awake and on the tailnet?` with **Retry**.

## 7. Turn on Push

In the installed app, open **Options**, find **Phone** and tap **Turn on for this device**. iOS asks to allow notifications: allow them. The line under **Push notifications** reads `On for this device, turned on just now.`; on the laptop it reads `On for another device, iPhone, …`.

From then on, each Notification Code Central sends (a Round to answer, work to accept) also goes to the phone, lock screen included. A second one for the same Ticket replaces the first. Tapping one opens the app on that Ticket.

**Turn off** stops Push: the line reads `Off: no device gets Push Notifications.` If you denied notifications in iOS, the button says to allow them in Settings. When the push service refuses a Notification, the Phone section shows the failure.

## Recommended: an `autogroup:self` grant

By default every device on your tailnet may reach every other. Narrow it so that your devices reach only each other, and nobody else's reaches the laptop. In the admin console's **Access controls**, replace the default grant with:

```json
"grants": [
  {
    "src": ["autogroup:member"],
    "dst": ["autogroup:self"],
    "ip":  ["*"]
  }
]
```

## What isn't supported

- **Tailscale Funnel.** It puts the service on the public internet, with no authentication. Never run `tailscale funnel` for Code Central.
- **`--bind` to the tailnet.** `serve --bind` refuses a Tailscale address. Use `tailscale serve`, and never `--bind`, for the phone.
- **A tagged laptop.** The Tailnet Login is the owner of the machine's node, and a tagged node has none, so the Tailnet line reads `off (this machine is a tagged node)`.
- **Several phones.** There is one Push subscription: turning Push on from a second device replaces the first.
