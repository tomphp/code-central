# The phone reaches the service through `tailscale serve`, and the Guard admits the Tailnet Address only for the Tailnet Login

The service listens on loopback only, and the Guard admits a request only when its Host is local (or the one `--bind` address), which stops DNS rebinding and cross-site requests. The human wants to answer Questions and accept work from their phone, away from the laptop, without exposing the service to the network or the internet, and without a second credential to manage.

## Decision

The phone reaches the service over the human's tailnet, through `tailscale serve`, which terminates HTTPS on the **Tailnet Address** and proxies to the service's loopback port. The service gets no new listener.

A `tailnet` module, outside `core`, follows `tailscaled` and offers the **Tailnet State**. The Tailnet Address is this node's DNS name, and the **Tailnet Login** is its owner's login. Both come from `tailscaled`, with no flag or setting to override them. A tagged node has no owner, so its State is off. Only the module's adapter, `tailnet/tailscaled`, imports `tailscale.com`, so neither `core` nor the WASM Core links it.

The Guard reads the Tailnet State live, and its rules, in order, are:

1. A request carrying `Tailscale-Funnel-Request` came from the public internet through Funnel and is refused.
2. A local Host, or the `--bind` address, is admitted as before, with the same Origin rule. There is one exception: a request that came through `tailscale serve` is refused. `serve` keeps the client's Host, so without this a tailnet peer could send `Host: localhost` and pass as loopback. A request has come through `serve` when it carries `Tailscale-User-Login`, or when its `X-Forwarded-For` names an address in Tailscale's ranges (`100.64.0.0/10`, `fd7a:115c:a1e0::/48`), as a tagged peer's does.
3. The Tailnet Address is admitted only while the State is on, and only when `Tailscale-User-Login` is exactly the Tailnet Login. The comparison is case-insensitive for the Host and allows a port. A present Origin must be `https://<Tailnet Address>`.
4. Anything else gets 403, saying which rule refused it.

The service trusts `Tailscale-User-Login` on the Tailnet Address. `tailscale serve` strips the header from what the client sends and sets it only for a user-owned peer. Loopback stays trusted as before, and the one rule covers the UI, the HTTP API and MCP. `--bind` refuses Tailscale's ranges, so it cannot be used to reach the service from the tailnet some other way. There is no token, passkey or pairing step.

## Considered Options

- **A token or passkey on top of the tailnet.** Rejected: the tailnet already authenticates the device and its login, and a second credential adds setup and something to leak, for no added assurance.
- **A list of admitted logins.** Rejected: Code Central has one human, and the node's owner is that human. A list would need managing and would invite sharing.
- **Admitting any `*.ts.net` Host.** Rejected: it would admit other machines' names, and names that no longer belong to this node. Only the exact current Tailnet Address is admitted.
- **`--bind` to the tailnet IP.** Rejected: plain HTTP on the tailnet, with no identity header to check, so any device on the tailnet could reach the service. `--bind` stays for one Docker-bridge IP.
- **A flag or setting to override the address or login.** Rejected: one more thing to get wrong, and a way to admit someone other than the node's owner.
- **Public tunnels (ngrok, Cloudflare Tunnel) and Funnel.** Rejected: they put the service on the internet, where the Guard would be the only defence.

## Consequences

The phone works only while the State is on: Tailscale is running, logged in on a user-owned node, and `tailscale serve` proxies HTTPS to the service's port. Every other case is off, with a reason the service logs on each change. The service still starts and serves loopback when Tailscale is absent. A request through `tailscale serve` that names a local Host is refused. The Vite dev proxy and other local tools send no Tailscale headers, so they are unaffected.
