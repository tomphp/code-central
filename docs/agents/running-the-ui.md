# Running the UI to look at a change

The service on 7733 serves the UI embedded in its binary and is the human's (see `real-service.md`). `npm --prefix web run dev` serves the source on 5173 with hot reload and proxies `/api` to `CODE_CENTRAL_URL` (default 7733, so always set it).

## Data to look at

`make demo-store` (alias `make demo`; `PORT=` to change 7801; `ARGS=` passes flags on, e.g. `ARGS="-store <dir>"`) builds the binaries, starts `code-central serve` on a scratch store and seeds a `demo` Project through the HTTP API: a Requirement in each Stage, a Map, a Small Change, a Spec with Tickets in every State, a Long-lived Spec and a Ticket waiting on the human. A second run reuses the store (`/tmp/code-central-demo-store-<port>`, or `-store`). It prints the URL to open and the `CODE_CENTRAL_URL` for Vite, and stays in the foreground.

```
make demo-store PORT=7875                                          # run_in_background
CODE_CENTRAL_URL=http://127.0.0.1:7875 npm --prefix web run dev    # run_in_background
```

The store is keyed on the port, so pick a spare `PORT=` per session (your Ticket's number, say): worktrees running in parallel then don't collide on the store's lock.

To seed a scratch service of your own (`code-central serve --store <scratch> --port <spare>`) by hand, `curl` it as the human: a request without `X-Code-Central-Actor: human` is made as the agent, and the human's writes (such as adding a Repository) answer `action_not_allowed`. Operations live at `/api/p/<key>/<op>`:

```
curl -X POST http://127.0.0.1:<spare>/api/p/demo/add_repository \
  -H 'Content-Type: application/json' -H 'X-Code-Central-Actor: human' \
  -d '{"name":"web","local_path":"/abs/path/to/clone"}'
```

To change what it seeds, edit `internal/demostore/main.go`.

## Gotchas

- Start servers with the Bash tool's `run_in_background`, so TaskStop can end them. One started with `&` can't be stopped afterwards: the auto-mode classifier denies `pkill`.
- `make typecheck` (like any target that runs `npm ci`) reinstalls web dependencies and stales Vite's dependency cache. Restart a running dev server with `npx vite --force`.
- A port already in use is an error, not a service to reuse: pick another `PORT`.

## Screenshots without the Chrome tools

Look at a changed view at the width its Ticket targets with one command, from the worktree:

```
make screenshot VIEW='/?view=board&project=demo' VIEWPORT=phone OUT=/tmp/ui-1464.png PORT=7864
```

It ends with the line to Read:

```
phone http://127.0.0.1:7864/?view=board&project=demo -> /tmp/ui-1464.png
```

Then Read the PNG. It builds the binary with the UI from your working tree, starts the demo store (above) on a scratch `PORT` (default 7802, never 7733), screenshots, and stops the service. `VIEWPORT` is `phone` (390×844, touch, 2× scale; `WIDTH=320` in the environment narrows it) or `desktop` (1280×800, the default); `VIEW` is the path and query to open (default the demo Project's Board); `OUT` defaults to `/tmp/ui.png`. Pick a spare `PORT` per session, as for `make demo-store`. The script drives `web/node_modules/playwright-core` with the installed Chrome unless `PLAYWRIGHT_CHANNEL` says otherwise (`make e2e` installs Chromium for that).

To click around first, or to look at your own seed data, write your own Playwright script against a `make demo-store` service instead.
