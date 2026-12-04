# Running Code Central as a service

Agents can only reach Code Central while `code-central serve` is running. The usual setup is a login item.

## Install

Download the archive for your OS and CPU from [GitHub Releases](https://github.com/tomphp/code-central/releases), with the release's `checksums.txt`. Each archive holds both binaries, `code-central` and `code-central-factory` (`.exe` on Windows), and is named `code-central_<tag>_<os>_<arch>`: `.tar.gz` for `linux` and `darwin`, `.zip` for `windows`, on `amd64` or `arm64`. Verify it, unpack it and put both binaries on your PATH:

```sh
sha256sum --ignore-missing -c checksums.txt     # older macOS: shasum -a 256 --ignore-missing -c checksums.txt
tar -xzf code-central_v1.1.0_darwin_arm64.tar.gz
mv code-central code-central-factory ~/bin/   # anywhere on PATH
code-central service install                  # [--store <dir>] [--bind <ip>]
```

On Windows, check the `.zip` with `Get-FileHash` against its line in `checksums.txt`, unpack it with Explorer or `Expand-Archive`, and move both `.exe` files into a folder on your PATH.

The binaries aren't signed:

- **macOS:** Gatekeeper stops a binary that came from a browser download. Clear the quarantine flag once: `xattr -d com.apple.quarantine ~/bin/code-central ~/bin/code-central-factory`. An archive fetched with `curl` has no flag to clear.
- **Windows:** SmartScreen may warn about an unrecognised app the first time you run it. Choose **More info**, then **Run anyway**.

### Building from source

With Go and Node installed, in a clone of the repository:

```sh
make build
cp bin/code-central bin/code-central-factory ~/bin/   # or symlink them; anywhere on PATH
code-central service install
```

`make build` also turns on the repository's `commit-msg` hook in that clone, which refuses commits until cocogitto (`cog`) is on PATH; its message says how to install it.

### What `service install` does

- **macOS:** writes the launchd agent `~/Library/LaunchAgents/com.github.tomoram.code-central.plist` and loads it. Logs go to `~/Library/Logs/code-central.log`.
- **Linux:** writes the systemd user unit `~/.config/systemd/user/code-central.service` (or under `$XDG_CONFIG_HOME`), enables it and starts it. Logs: `journalctl --user -u code-central`.
- **Windows:** writes the scheduled task `~\.local\state\code-central\code-central-task.xml`, registers it for your account as the task `Code Central` (no admin rights needed) and starts it. The task runs `serve --log`, which appends to `~\.local\state\code-central\code-central.log`. See [ADR 0011](adr/0011-service-install-on-windows-is-a-per-user-scheduled-task-not-a-windows-service.md) for why it isn't a Windows Service. It also writes the Start-menu shortcut `Code Central.lnk` (under `%APPDATA%\Microsoft\Windows\Start Menu\Programs`), which makes Notifications show as "Code Central", with their own entry in Settings > Notifications. Without it, as when you run `serve` by hand, they still appear, shown as Windows PowerShell.

The service starts at login and restarts after a crash. The unit records the binary's absolute path as you invoked it, without resolving symlinks, so a symlinked install keeps working when the target is replaced. It also records the store folder, resolved when you install, unless a `store:` block in your settings names the store (see [Choosing the store](#choosing-the-store)).

`service install` is safe to run again: it rewrites the unit (and on Windows the shortcut) and restarts the service. Run it again whenever you want to change `--store` or `--bind`.

## Upgrading

Download, verify and unpack the new release's archive as in [Install](#install), replace both binaries on your PATH, then restart the service:

```sh
mv code-central code-central-factory ~/bin/
code-central service restart
```

Building from source instead: `make build && cp bin/code-central bin/code-central-factory ~/bin/`, then `code-central service restart`. The release notes on each GitHub Release list its features, fixes and breaking changes.

`service restart` restarts the installed service. The service never watches for its binary being replaced, so the restart is what picks up the new version. A restart loses nothing: Claims, Rounds and all other state live in the store, the service finishes in-flight writes before it stops (on Windows `/End` terminates it instead, which loses nothing either, because every write is flushed before it is acknowledged), and `code-central wait` retries until the service is back. Keep restarts short, because Claude Code marks an MCP server failed after about 31 seconds.

Until you restart, a newer hook or CLI may send a field the old service doesn't know, and the call fails with `invalid JSON: json: unknown field "<name>"`. Since the service learned to name the versions (see [Versions](#versions)), that error names both and says to run `code-central service restart`. A service from before that change doesn't know `client_version` itself, so a new hook's first `claim` or `set_session` that it changes fails once on `unknown field "client_version"` with no hint. Restarting the service fixes it.

### The store is migrated at startup

`store.yaml` records the store's `format`. When a new binary finds an older one, `serve` migrates the store before it binds the port. There is no separate `migrate` command, so a login item never crash-loops after an upgrade. Startup runs in this order:

1. Roll forward any Import that was interrupted.
2. Migrate the format: every file is run through the chained steps (1→2→3…) into a staging folder next to the store (`.code-central.migrating`). Only once the whole staged store is on disk is the old store renamed to `code-central.format-<n>.bak`, where `<n>` is the format it had, and the staging folder renamed into place. Serve prints `migrated the store from format <n> to <m>` with the backup's path on stderr (the service log).
3. Load and strictly validate every file.
4. Bind the port.

If a step fails, the original store is untouched, the staging folder is deleted, and the service refuses to start, naming the step and the file. A store with a newer `format` than the binary knows is refused by name (`unknown format`), so an older binary never misreads it. A 10,000-Ticket store migrates and loads in well under the 10 seconds the end-to-end suite allows on Linux and macOS. On Windows it takes about 25 seconds, so the nightly scale workflow allows a minute there for now.

On Windows, a migration doesn't wait for each staged file to reach the disk, because flushing 10,000 files one by one takes minutes. If the power fails or Windows crashes within a few seconds of a migration, some of the migrated files may not have been written, and the service then refuses to start, naming a file that fails to load. Your data is still in `code-central.format-<n>.bak`: restore it as in [Downgrading](#downgrading), but keep the new binary, so the next start migrates again. Only the migration takes this risk; every other write reaches the disk before the service acknowledges it.

The service keeps one backup per format it has migrated from and never deletes them. If a backup for that format already exists (say you downgraded and upgraded again), the migration stops and names it: move it aside and restart. Delete old backups yourself once you're happy with the new version.

A Postgres Store, which several services may share, migrates in one transaction, keeps no backup of its own, and migrates only while no other service is running on it: see [A Postgres Store](#a-postgres-store).

### Downgrading

Downgrading is manual and loses every write made since the upgrade:

```sh
launchctl bootout gui/$(id -u)/com.github.tomoram.code-central   # macOS; Linux: systemctl --user stop code-central; Windows: schtasks /End /TN "Code Central"
cd ~/.local/share                      # or wherever your store lives (CODE_CENTRAL_STORE, --store)
mv code-central code-central.upgraded  # keep it until you're sure
mv code-central.format-<n>.bak code-central
cp <old release>/code-central ~/bin/   # the binary that understands format <n>
code-central service install           # rewrites the unit and starts the old version
```

The old binary refuses the upgraded store (`unknown format`), so you can't run it against the wrong one by mistake.

### When to run `init` again

Files written by an older `init` keep working: the `.mcp.json` URL, the port, the MCP server name and the hook commands (`code-central hook session-id`, `code-central ping`) never change within v1 (the hook's matcher does: running `init` again drops `post_round` from it, and until then the hook does nothing for `post_round`; it also adds Copilot CLI's names for `claim` and `set_session`, and until then the hook doesn't run under Copilot), and the generated `docs/agents/` files name operations only, which v1 changes additively. Nothing detects stale files, so run `code-central init` again in a repository when:

- the release notes mention new or changed teaching files, hooks or `docs/agents/` content, or
- you want the generated files' header comment to record the current version.

Running it again rewrites the files it generated without asking, and asks before replacing any file you've changed.

## The service log

The service writes its log to stderr, or appends it to the file `serve --log` names; [What `service install` does](#what-service-install-does) says where each OS keeps it. Besides startup and migration messages, it holds one line for each MCP tool call an agent makes:

```text
code-central serve: mcp get_ticket project=acme id=acme-2 bytes=1534
code-central serve: mcp create_spec project=acme id=acme-4 bytes=96
code-central serve: mcp find_tickets project=acme bytes=2210
code-central serve: mcp get_ticket project=acme id=acme-99 bytes=71 error=not_found
```

- `mcp <operation>` is the tool called, and `project` the Project its URL names.
- `id` is the Ticket or Spec the call names (a bare number is shown as `<key>-<n>`), or else the one it returns, such as the Spec `create_spec` made or the Ticket `claim` gave. It is left out when there is neither.
- `bytes` is the length of the text the agent is given, so the context the call loads into the agent.
- `error=<code>` ends the line of a call the service rejected; `bytes` is then the error's size.

When the service starts it builds its Search Index in the background and logs one line for each Project and a total, which is the build time to watch:

```text
code-central serve: search index: acme: 3 records (2 Tickets, 1 Spec) in 0ms
code-central serve: search index: 3 records in 1 Project in 0ms
```

A `code-central search` made before the build ends waits up to 5 seconds, then says the Search Index is still building.

Calls to the HTTP API, from the CLI and the UI, are not logged. [Usage](#usage) adds these calls up per operation in the UI. To add up what one session's Code Central calls load, filter the log by time or `project`; the [Context Report](context-report.md) measures everything else an agent loads, from Claude Code's session logs.

## Versions

A release's binary is stamped with its tag, such as `v1.1.0`, and `make build` stamps `git describe --tags --always --dirty`, such as `v1.1.0-3-g0cf9d18-dirty`. `code-central --version` prints it, and the service sends it in the `X-Code-Central-Version` response header.

A client sends its own version in the `X-Code-Central-Client-Version` request header. The CLI sends it on every request, and any HTTP client may. MCP calls can't carry a header from the CLI, so an MCP client sends it as a top-level `client_version` field instead, which every operation accepts without listing it and which wins over the header. When the service rejects a request for an unknown field, the error says whether the versions are the likely cause:

- the client's version differs from the service's: ``invalid JSON: json: unknown field "working_dir": the caller is version v1.9 and the service is v1.8; run `code-central service restart` ``
- the client sent no version: ``invalid JSON: json: unknown field "x" (the service is v1.8; if your client is newer, run `code-central service restart`) ``
- the versions are equal: the field is just unknown, and the message says no more.

Versions are compared for equality only. Other errors (a wrong type, trailing data) never get the hint.

A CLI of a different version keeps working but warns on stderr. When both versions are clean tags, the warning names the older side: "run `code-central service restart`" when the service is older (you replaced the binary but didn't restart), or "this CLI is older than the service" (for example a stale copy inside a sandbox).

## Changing the port

The port is 7733, and every repository's `.mcp.json` says `${CODE_CENTRAL_URL:-http://localhost:7733}`. If something else really needs 7733, the service refuses to start and names the conflict. To move Code Central without touching any committed file:

1. Set the port in the local settings file, `~/.config/code-central/settings.yaml` (or `$XDG_CONFIG_HOME/code-central/settings.yaml`):

   ```yaml
   port: 7744
   ```

2. Point agents and the CLI at it, for example in your shell profile: `export CODE_CENTRAL_URL=http://localhost:7744`. Claude Code expands `${CODE_CENTRAL_URL}` in `.mcp.json`; Copilot CLI doesn't, so the Factory gives it the URL another way ([Working with Copilot CLI](working-with-copilot-cli.md#copilot-mcp)).
3. `code-central service restart`.

Unknown keys or a bad value in `settings.yaml` stop the service and name the file.

## Choosing the store

The service keeps its records in one **Store**, of one **Store Kind**. The default is **Files**: YAML and Markdown files under `~/.local/share/code-central` (or `$XDG_DATA_HOME/code-central`), which you can read, grep and, with the service stopped, edit by hand. The other Kinds keep the same records as document rows in a database: **SQLite**, one database file on this machine's disk, and **Postgres**, a database several services may share. Choose one with a `store:` block in the same `settings.yaml` as the port:

```yaml
store:
  kind: sqlite                                   # files (the default), sqlite or postgres
  path: /home/me/.local/share/code-central/code-central.db   # optional: code-central.db in the data folder
```

Then `code-central service restart` (or `service install` again). A new Store starts empty: to take your records with you, use [Store Move](#moving-to-another-store) instead of writing the block by hand. The service's startup line names what it opened, such as `(store: sqlite at /home/me/.local/share/code-central/code-central.db)`, and the log does too.

- `kind` is `files`, `sqlite` or `postgres`. Anything else stops the service: `settings.yaml: field store.kind: must be files, sqlite or postgres, not "mysql"`.
- `path` is the File Store's folder or the SQLite database file. Left out, it is the data folder, or `code-central.db` in it. A Postgres Store has none: giving it one stops the service, naming `store.path`.
- `url_env` names the environment variable a Postgres Store reads its URL from; `CODE_CENTRAL_DATABASE_URL` when left out. The other Kinds refuse it, naming `store.url_env`.
- No `store:` block means Files in the data folder, exactly as before.
- `--store <dir>` and `CODE_CENTRAL_STORE` still mean a File Store at that folder, and override the block, so an existing unit or script runs as it did. `service install --store <dir>` writes `--store` into the unit; without it, and with a `store:` block, the unit names no store and the service reads the block at startup.

A SQLite Store is one file plus its write-ahead log (`code-central.db-wal`), and the service holds an exclusive lock file beside it (`code-central.db.lock`) while it runs, so a second service refuses to open it, naming the file. **Don't put it on a network share** (NFS, SMB, a synced folder): SQLite's locking doesn't hold there and the database can be corrupted. A store with a newer format than the binary knows is refused by name (`unknown format`), as a File Store is.

A SQLite Store at an older format is migrated at startup by the same chained steps as a File Store (see [The store is migrated at startup](#the-store-is-migrated-at-startup)). The database is written out as a File Store's files into a staging folder beside it (`.code-central.db.staging`), so the disk needs room for about three copies of the store while it runs. The steps run over those files, and the result is loaded into a new database beside the old one (`.code-central.db.migrating`). Only then is the old database copied to `code-central.db.format-<n>.bak` (by SQLite's `VACUUM INTO`) and the new one renamed over it. Serve prints the same `migrated the store from format <n> to <m>` line with the backup's path. If anything fails before the swap, the new file and the backup are deleted, the database is untouched, and the service refuses to start, naming what failed. As with a File Store, an existing backup for that format stops the migration until you move it aside. To downgrade, stop the service and put `code-central.db.format-<n>.bak` back as `code-central.db`, deleting any `code-central.db-wal` and `code-central.db-shm` beside it first.

### A Postgres Store

A **Postgres Store** keeps the records in a Postgres database, and several services, on several machines, may open it at once: it takes no lock, and the database orders their writes, and each Project's Watchers run on one of them. A change one service commits reaches the others over Postgres's `LISTEN` and `NOTIFY`, so a write on one machine ends a `wait`, wakes the Factory and refreshes the UI on the rest. Give the service a database of its own, empty, and put its URL, with the user and password, in the environment of the service, never in `settings.yaml`:

```yaml
store:
  kind: postgres
  url_env: CODE_CENTRAL_DATABASE_URL             # optional: the variable holding the URL; this is the default
```

```sh
export CODE_CENTRAL_DATABASE_URL='postgres://code_central:s3cret@db.example.com:5432/code_central?sslmode=require'
```

Set it for the service's own session as [Giving the service an environment variable](#giving-the-service-an-environment-variable) shows: `service install` copies no variable into the unit, so a hand-edited `Environment=` line is lost at the next install. The URL is anything the [pgx](https://github.com/jackc/pgx) driver reads: a `postgres://` URL, or `host=… dbname=… user=… password=…`. Without the variable the service stops: `code-central serve: the postgres store needs its URL in CODE_CENTRAL_DATABASE_URL, which is not set`. The service creates the tables on first start, and refuses a database at a newer format by name, as the other Kinds do: an older binary started on a Store a newer one has migrated stops with `unknown format <n> (this code-central understands format <m>)`.

The startup line and the log show the store as its host, port and database, never the user or password: `(store: postgres at db.example.com:5432/code_central)`.

When two services change the same record at the same moment, the database lets one through and the other tries again, up to five times, before it answers the caller with a `conflict` error, `another service changed this at the same moment, so nothing was written; try again`: an agent or the UI runs the command again and it goes through.

Each running service registers itself in the Store, with its host and version, renews that every 10 seconds, and deletes it as it stops; one that dies without stopping drops out 30 seconds after it last renewed. A Project's Watchers run on one service at a time: the one holding the Project's **Watcher Lease**, which it renews every 10 seconds and loses 30 seconds after it last did. The others take a lapsed Lease on their next renewal, and a stopping service lets go of its Leases at once, so the Watchers move to another running service within about 10 seconds. The Project's Watcher status names the host they run on. On a service that doesn't hold the Lease it reads `Runs on desktop, whose service holds this Project's Watchers; its status shows there`: open the UI on that host to see whether they can reach GitHub or Azure DevOps. With no service running to take it, it reads `Waiting for a service to take the Watchers`. Each service runs the Watchers with its own `gh` login and environment, so give every host that may hold a Lease what its Watchers need (see [Finding `gh`](#finding-gh) and [Giving the service an environment variable](#giving-the-service-an-environment-variable)). The hosts' clocks must agree to within a few seconds, as NTP keeps them.

**What the services share.** Factory Status, with the Plan Limits, Base and clone reports, and Silent Claims are shared: a Factory reporting to one service shows Online on all of them, and a Claim pinging one is not flagged Silent on the others. Each service reads them every 10 seconds, so a Factory going Offline shows within that. Transcripts and Chat are not: they stay on the **Reporting Service**, the one the Factory sends its Heartbeats and Session Events to. Another service names its host in place of a blank Transcript (`This Transcript is on desktop`), and says where Chat runs instead of offering it. Every service sharing a Store must run a version with this change: one without it never reads or writes the shared Heartbeats, so its Factories show Offline on the others, and the others' on it.

**Backups.** Back the database up with Postgres's own tools: `pg_dump`, or your provider's backups and point-in-time recovery. A Postgres Migration keeps no backup of its own, unlike the File and SQLite Stores: it runs as one transaction and relies on those, so a backup, or a point in time, is at one format or the other, never between.

**Upgrading.** A service at a newer version than the Store's format migrates it at startup, in one transaction, and prints `code-central serve: migrated the store from format <n> to <m>, in one transaction`. It does so only with no other service registered on the Store, since one would go on writing the old format: otherwise it stops, naming each one, `cannot migrate db.example.com:5432/code_central from format <n> to <m> while another service is registered on it: desktop (v1.4.0); stop it and start this one again, or wait 30s for one that stopped without saying so (the store is untouched)`. So to upgrade, stop every service on the Store, start one at the new version, and then upgrade and start the others. A service at the old version that had dropped out, cut off from the database for 30 seconds or more, and comes back after the Migration stops writing at once and exits at its next renewal: `code-central serve: db.example.com:5432/code_central: another service migrated the store to format <m>, and this code-central writes format <n>; it stops writing it: upgrade it and start it again`. If the Migration fails, the transaction rolls back, the Store stays at its old format, and the service stops, naming what failed.

### Moving to another Store

**Store Move** copies every record of the Store the service opens, with its History, the Options, the CI Runs and the Usage, into a new, empty Store of any Kind, and points `settings.yaml` at it. It works offline, opening both Stores itself, so stop the service first, as for [Downgrading](#downgrading):

```sh
launchctl bootout gui/$(id -u)/com.github.tomoram.code-central   # macOS; Linux: systemctl --user stop code-central; Windows: schtasks /End /TN "Code Central"
```

Then:

```sh
code-central store move --to sqlite                       # code-central.db in the data folder
code-central store move --to sqlite:/srv/cc/central.db    # or a path of your own
code-central store move --to files:/srv/cc/store          # back to files, in a new folder
code-central store move --to postgres                     # the URL in CODE_CENTRAL_DATABASE_URL
code-central store move --to postgres --url-env MY_DB     # or in MY_DB
```

```
Moved files at /home/me/.local/share/code-central into sqlite at /home/me/.local/share/code-central/code-central.db:
  acme: 12 Specs, 140 Tickets, 35 CI Runs, 41 Usage days
  and the Options
/home/me/.config/code-central/settings.yaml now names sqlite at /home/me/.local/share/code-central/code-central.db, which the next serve opens.
The source, files at /home/me/.local/share/code-central, is untouched: keep it as a backup, or delete it once the new Store serves you.
```

Then start the service again with `code-central service install`; its startup line names the new Store.

- The source is always the Store `serve` would open: the one `--store <dir>`, `CODE_CENTRAL_STORE` or the `store:` block names. While a service has it open, the move refuses: `files at /home/me/.local/share/code-central is locked by a running code-central serve: stop the service and move again`. A Postgres source isn't locked, so the move refuses while any service is registered on it, before copying and again after, naming each one: `postgres at db.example.com:5432/code_central: a service is running on it: desktop (v1.4.0); stop it and move again, or wait 30s for one that stopped without saying so`.
- The target must be empty: a Store holding any Project, any Usage, or Options other than the defaults, is refused (`sqlite at … isn't empty`), so two Stores are never merged.
- After copying, the move counts each Project's Specs, Tickets, CI Runs and Usage days, and the Options, in both Stores, and stops on any difference, naming it. If the copy stops or the counts differ, `settings.yaml` and the source are left as they were, and the target holds part of the copy: delete it (the folder, the database file, or the Postgres database's tables) before moving again.
- Only the `store:` block of `settings.yaml` is rewritten; your other settings, and their comments, stay. A Postgres target is written as its `url_env`, never its URL, so set the same variable in the service's environment too.
- The source is never changed, so it is your backup. If the source came from `--store` or `CODE_CENTRAL_STORE`, they still win over the block: the move says so, so drop them, and run `service install` without `--store`.
- A Usage line that no read can parse isn't moved.

## Options

Preferences you change while Code Central runs are **Options**, not settings. Set them in the UI: click **Options** in the **Admin** section of the Inbox's left pane. Each choice saves the moment you make it, every open browser follows it at once, and **Back to the Inbox** returns you to where you were.

There are four Options so far: *Focus Mode, when nothing needs you*, **Focus Pop-up**, **Show Limits popup** and **gh path**, which [Finding `gh`](#finding-gh) describes.

*Focus Mode, when nothing needs you* is **Activity Dashboard** (the default) or **All clear**.

Focus Mode shows the dashboard whenever nothing needs you, unless you choose **All clear**: a calm All clear message and nothing else. Until the Options are read, or when they can't be, it shows All clear. The dashboard has a blue block with the number of Ready Tickets and an amber block with the number of In Progress Tickets, and below them a list of the In Progress Tickets. Each entry shows the Ticket's ID (a Short ID such as `#123` while one Project is in scope, which a click copies in full) and title, its Project (unless Focus Mode is filtered to one), the Requirement and Stage for a Stage Ticket, and its Session's latest event, such as `Read: core/core.go · 2m ago`. Click an entry to open its Ticket in the Inbox. When a Project in scope that isn't Archived has CI Tracking on, a third, teal block, **CI Running**, counts the CI Runs still going (queued or in progress) that count towards a Ticket's CI result: each at its latest attempt, on its Ticket's latest pushed commit (or, under Merge + Push, any it pushed since it was last sent back), and not of an Ignored workflow. It leaves out what the CI view still shows, CI Rules' runs, ignored runs and runs on a Ticket's earlier pushes that no longer count, so its number can be lower than the CI view's runs still going. With nothing running it reads 0. Click it to open the CI view on Focus Mode's Project, or All Projects, with **Back to Focus Mode**. Below the In Progress list, a **CI Running** list shows those runs, newest started first, or "No CI Runs running" when there are none. Each entry shows the workflow's name, the Ticket's ID (a Short ID in one Project), its Project (unless Focus Mode is filtered to one), the branch, the short commit, and whether it is queued or running and for how long, such as `acme-4 · abc1234 · running 3m 0s`. Click an entry to open its Ticket in the Inbox, as an In Progress entry does, or its **View on GitHub** link to open the run on GitHub. If the CI Runs can't be read, the block stays and the error shows in the list's place until the next change reads them again. Without CI Tracking in scope there is no third block. The counts cover only the Project Focus Mode is filtered to (the Sole Project, when there is one and none is named), and leave out Archived Projects. They include blocked Ready Tickets and Stage Tickets, so they can be higher than the Inbox's State counts, which leave out the Stage Tickets folded under each State view. The dashboard follows the live feed. A block pulses when its number changes, and an entry pulses each time its Ticket changes, a new Session event included, at most about every 5 seconds for a busy Session; an entry that joins the list pulses once. A CI Running entry pulses when its run's status or attempt changes, a re-run's next attempt staying the same entry. With your system set to reduce motion, the pulse is a brief brightness flash instead. The dashboard gives way to a Focus Item as soon as something needs you. The "You skipped N" screen is unchanged.

**Focus Pop-up** (labelled "Pop up Focus Items on other views") is **Off** (the default) or **On**. Off, Needs Me waits for you in Focus Mode or a Board card. On, the **Focus popup** opens by itself over the Inbox, the Board, the Activity Dashboard, the CI view and Usage when the view loads with Focus Items waiting in its Project (or, with none chosen, the Sole Project if there is one, else All Projects), and again when a new one arrives. It never opens by itself over Focus Mode, Options or Project Options. It shows the Focus Items one at a time, as Focus Mode does, with **Skip** and how many are left. A Focus Item's title links to its Ticket in the Inbox (a Stage Ticket in its Requirement), and leaving that way counts as closing the popup. It closes by itself once none is left or only skipped ones are. Close it with ×, Escape or a click outside it, and it stays closed for the Focus Items waiting then, on every view, until a new Focus Item arrives (a new Question, a Ticket waiting for a new reason, a new CI item, Base diverged, Base missing or Repository missing) or you reload the page. It leaves the address alone, so Back and reloading behave as before. It never interrupts you: while another popup or dialog is open, or a text field has the cursor, it waits, and opens as soon as both clear.

The dashboard is also in a view of its own, whatever you choose here and whatever needs you: click **Activity**, the first link in the **View** section of the Inbox's left pane, above **Board**. It opens on the Inbox's Project, or All Projects, with a **Projects** picker (with one active Project, the Sole Project, it opens on that Project and the picker doesn't offer All Projects) to change that and **Back to the Inbox** to return to where you were. It shows the same blocks and lists as above, and an entry still opens its Ticket in the Inbox.

**Show Limits popup** is **On** (the default) or **Off**. On, the **Limits popup** shows the selected Project's Plan Limits; Off hides it. It applies at once in every open tab.

Scripts can read and set Options over the HTTP API, sending `X-Code-Central-Actor: human` to change them: `GET /api/options`, and `POST /api/set_options` with a body such as `{"focus_clear": "all_clear"}`, `{"focus_popup": "on"}`, `{"limits_popup": "off"}` or `{"gh_path": "/opt/tools/gh"}`.

The service keeps Options in its store, in `options.yaml` beside `store.yaml`, so they survive a restart and a cleared browser. There is no file until you first change one, and no MCP tool or CLI command changes them. `settings.yaml` is still the place for what the service needs at startup, such as the port.

## Finding `gh`

CI Tracking (see [Watching CI](setting-up-a-project.md#watching-ci)) reaches GitHub through `gh`, the GitHub CLI, and its own login: Code Central stores no GitHub token. The service itself never calls GitHub. It runs its own executable as the CI Watcher, a hidden `code-central ci-watcher` subcommand, which finds and runs `gh`. Before CI Tracking turns on, the service runs the CI Watcher once in a check mode. The check finds `gh`, runs `gh auth status`, and reads the repository. It runs again when you change the repository while CI Tracking is on. Turning CI Tracking off runs no check.

The CI Watcher finds `gh`:

1. at the **gh path** Option, if it is set;
2. else on the service's `PATH`;
3. else in the usual install places: `/opt/homebrew/bin`, `/usr/local/bin`, `/home/linuxbrew/.linuxbrew/bin` and `%ProgramFiles%\GitHub CLI`.

The install places matter because a service gets a shorter `PATH` than your shell. launchd, for example, starts the service with only the system folders on its `PATH`, so a Homebrew `gh` is found in its install place instead.

Set **gh path** when `gh` is somewhere else. It is on the Options page, below the Focus Mode Option: type the path to `gh`, or to the folder it is in, and click **Save**. It must be an absolute path, such as `/opt/tools/gh` or `C:\Tools\gh.exe`. Empty the field and save to go back to looking on `PATH` and in the install places. When gh path is set, the CI Watcher looks nowhere else.

`gh` runs as the user the service runs as, so log in as that user with `gh auth login`. When the check fails, the CI section of Project Options refuses to turn CI Tracking on. It shows what is wrong, then how to fix it:

| What is wrong | What the CI section says | Its fix |
|---|---|---|
| `gh` isn't found | gh, the GitHub CLI, isn't on the service's PATH or in /opt/homebrew/bin, /usr/local/bin, /home/linuxbrew/.linuxbrew/bin. | Install gh, the GitHub CLI (https://cli.github.com), or set the gh path Option to where it is. |
| gh path names no `gh` | The gh path Option is /opt/tools/gh, but gh isn't there. | Set the gh path Option to where gh is, or clear it to find gh on the service's PATH. |
| `gh` isn't logged in | gh isn't logged in to GitHub: You are not logged into any GitHub hosts. To log in, run: gh auth login | Run `gh auth login` as the user the service runs as. |
| The repository can't be read | gh can't read the repository acme/acme-api: gh: Not Found (HTTP 404) | Check the repository is the owner/name GitHub shows, and that the account gh is logged in as can see it. |

## The Managed Factory

The service can run a Project's Factory for you: it starts `code-central-factory` on its host, restarts it when it crashes and stops it with the service. You set it up in the Project's Options; see [Managed Factory](running-the-factory.md#managed-factory). Only the service on the Managed Factory's **Host** runs it, and in a Shared Store one service at a time does. The Factory runs as the user the service runs as, with the service's environment and `PATH`.

## Finding `claude` and `copilot`

The Managed Factory runs the Harness's CLI, `claude` for Claude Code or `copilot` for Copilot CLI, which it finds on the service's `PATH`. A service gets a shorter `PATH` than your shell: launchd, for example, starts it with only the system folders, so a `claude` in `~/.local/bin`, `/opt/homebrew/bin` or an npm folder isn't found, and the Managed Factory goes Failed. Fix it one way:

- put the CLI somewhere on the service's `PATH`, such as `/usr/local/bin`; or
- give the service a `PATH` that has it, as in [Giving the service an environment variable](#giving-the-service-an-environment-variable) (on macOS, `launchctl setenv PATH "$HOME/.local/bin:/opt/homebrew/bin:/usr/bin:/bin"`), then `code-central service restart`.

The CLI also needs its login, and the Factory uses the service's user's: log in as that user, with `/login` in `claude` or `copilot login`. An expired login stops the Factory with exit code 78, so the Managed Factory is Failed until you log in again and **Start** it.

## Giving the service an environment variable

The Azure Pipelines CI Provider reads its PAT from an environment variable (`ADO_PAT` unless the Project's **PAT environment variable** names another); see [Azure Pipelines](setting-up-a-project.md#azure-pipelines). The Pull Request Watcher for Azure Repos reads its PAT the same way, from the **PAT variable** (`ADO_PAT` by default), and that PAT needs **Code: Read & write**; one variable can serve both if its token has both scopes (Build: Read & execute and Code: Read & write). The service and its CI Watcher don't see your shell's variables, and `service install` copies none, so the PAT never lands in the unit. Set the variable for the service's own session, then restart it:

- **macOS**: `launchctl setenv ADO_PAT <PAT>`. launchd forgets it at logout or reboot, so run it again then.
- **Linux**: `systemctl --user set-environment ADO_PAT=<PAT>`, which lasts until the user manager restarts. To keep it, put `ADO_PAT=<PAT>` in a file under `~/.config/environment.d/`, such as `~/.config/environment.d/code-central.conf`, which takes effect at your next login.
- **Windows**: set `ADO_PAT` as a user environment variable (**Edit environment variables for your account**, or `setx ADO_PAT <PAT>`), then sign out and in so the scheduled task starts with it.

Then `code-central service restart`. Turning CI Tracking, or Pull Request on Azure Repos, on with the variable unset or empty is refused, naming the variable and the way for your OS. The Watchers read the variable on every check, but the service has to be started with it.

## The CI Watcher

For each Project with CI Tracking on, the service runs a **CI Watcher**: a second `code-central` process, the hidden `code-central ci-watcher --project <key>` subcommand, started through the service's own executable, so it is always the same version and needs nothing else installed. It watches that Project's CI through `gh`, or Azure DevOps' API for Azure Pipelines, and reports what it sees to the service over the HTTP API. You never start it yourself. See [ADR 0018](adr/0018-the-service-starts-and-supervises-a-ci-watcher-per-project.md) for why it is a process of its own.

- **It starts** with the service, for every Project with CI Tracking on, and when you turn CI Tracking on.
- **It stops** when you turn CI Tracking off, when you archive the Project, and when the service stops.
- **It is restarted** if it crashes: after 1 second, then 2, 4 and so on, up to 5 minutes between tries, and back to 1 second once it has run for 10 minutes. While it crashes, the CI section of Project Options says **The CI Watcher crashed, restarted N times**, with the last line it wrote, and you get one Notification.
- **It backs off** when GitHub rate-limits it, or Azure DevOps throttles it: it makes no calls until the reset time GitHub gives, or, with none, waits twice as long each time, up to 10 minutes. The CI section shows it still Watching, rate-limited until then, and you get no Notification.
- **It leaves nothing behind.** Its stdin is a pipe from the service, and it exits when that pipe closes. So it ends with the service however the service ends: `code-central service restart`, Ctrl-C, a stopped Windows scheduled task, which doesn't end the service's children itself, or the service being killed.

It writes to [the service log](#the-service-log), beside a line for each start, stop and crash:

```text
code-central serve: started the CI Watcher for acme (pid 41022)
code-central serve: the CI Watcher for acme crashed; restarting it in 1s
code-central serve: stopped the CI Watcher for acme
```

### The Issue Watcher

For each Project with [GitHub Issues](setting-up-a-project.md#linking-github-issues) on, the service runs an **Issue Watcher** the same way: the hidden `code-central issue-watcher --project <key>` subcommand, which reaches GitHub through `gh` and writes to the service over the HTTP API as the `integration` Actor. It starts, stops, restarts, backs off and leaves nothing behind just as the CI Watcher does, with GitHub Issues in place of CI Tracking, and shows its status in the GitHub Issues section of Project Options. It runs whether or not the Factory does. Its lines in the service log name it:

```text
code-central serve: started the Issue Watcher for acme (pid 41023)
code-central serve: stopped the Issue Watcher for acme
```

### The Pull Request Watcher

For each Project with any Repository under **Pull Request**, by its Own Landing or the Default Landing, the service runs a **Pull Request Watcher** the same way: the hidden `code-central pull-request-watcher --project <key>` subcommand. On GitHub it reaches the host through `gh`, with the login of the user the service runs as, and writes to the service over the HTTP API. In each Repository under Pull Request, and in no other, it opens a ready-for-review pull request into that Repository's base for each branch the Factory has pushed that has none open or merged (adopting an open one from the branch first, so it never opens a duplicate), and reports each pull request's number, link, state (open, conflicting, closed or merged) and merge commit. It keeps polling a closed pull request, so one you reopen is seen. It polls every 2 minutes, and every 30 seconds while pushed work has no pull request yet; when GitHub rate-limits it, it waits until the reset time GitHub gives and still shows Watching. It starts, stops, restarts, backs off and leaves nothing behind just as the CI Watcher does (it is the third kind of Watcher, beside the CI Watcher and the Issue Watcher), runs whether or not a Factory does, and shows its status in the Landing Method section of Project Options. The account `gh` is logged in as needs write access to the repository; turning Pull Request on runs the Watcher once in its check mode, which never opens a pull request, and refuses with the reason and fix when `gh` is missing, logged out or lacks write access. Going into an error sends one Notification. Its lines in the service log name it:

```text
code-central serve: started the Pull Request Watcher for acme (pid 41024)
code-central serve: stopped the Pull Request Watcher for acme
```

On Azure Repos the Watcher uses the REST API with a PAT it reads from the service's environment by the **PAT variable** (`ADO_PAT` by default), as the CI Watcher does for Azure Pipelines. The PAT needs the **Code: Read & write** scope, and may be the same variable as Azure Pipelines' if that token has both scopes; each check only checks its own scope. Azure Repos' `active`, `abandoned` and `completed` statuses and its merge status map to open, conflicting, closed and merged, and the merge commit is the one Azure Repos reports. Turning Pull Request on checks that the variable is set and not empty, that the repository can be read, and that the PAT can contribute to pull requests (it asks Azure Repos for a pull request from a branch that doesn't exist, which it refuses, so none is created), and refuses with the reason and fix when one of them fails.

### The Work Item Watcher

For each Project with Azure Boards on, the service runs a **Work Item Watcher** the same way: the hidden `code-central work-item-watcher --project <key>` subcommand, which reaches Azure DevOps over its REST API with the PAT in the Azure Boards **PAT variable** (the CI settings' variable, `ADO_PAT` by default, unless Azure Boards names its own), and writes to the service over the HTTP API as the `integration` Actor. The PAT needs the **Work Items: Read & write** scope. Every 2 minutes it runs the Saved query or WIQL filter, brings in each work item it matches as an Incoming Issue on the Azure Boards Spec, linked as `org#id`, keeps each Incoming Issue's title and body following its work item, and marks one that leaves the results out of scope, or deleted when Azure DevOps can no longer find it. It also writes progress back to the work item: each due comment goes to its Discussion as Markdown, once (before posting it checks the work item's comments for the comment's hidden marker, so a crash never doubles one), and the work item carries one `code-central:` tag for where its work stands, replacing any other `code-central:` tag and leaving its other tags alone. It sets a work item's State only as the Project's Work Item States say (blank by default, so none; each set once, only the furthest when several are due, and only for work reached after it was set), reports a State Azure DevOps refuses as an error in its status while retrying each poll, and leaves the State of a Won't fix work item to you, since Won't fix only comments and tags. A PAT that can't write is an error that names the scope it needs. A query matching more than 1,000 work items is an error that changes nothing until you narrow it. When Azure DevOps throttles it, it waits as long as Azure DevOps says and still shows Watching. It starts, stops, restarts, backs off and leaves nothing behind just as the CI Watcher does, runs whether or not the Factory does, and shows its status in the Azure Boards section of Project Options; going into an error sends one Notification. Its lines in the service log name it:

```text
code-central serve: started the Work Item Watcher for acme (pid 41025)
code-central serve: stopped the Work Item Watcher for acme
```

## The Board

The **Board** shows the Tickets as cards in one column per State, in workflow order: Draft, Ready, In Progress, Needs Answer, Answered, Failed, In Review, Accepted, Done and Cancelled. Open it with **Board**, the second link in the **View** section of the Inbox's left pane, after **Activity** and before **Needs Me**. The link's count is the Tickets in the columns the Board will open with. With Done and Cancelled hidden, as they are until you show them, that is the **All Tickets** count. The Board opens on the Inbox's Project, or All Projects, with the Inbox's grouping. With one active Project (the Sole Project) and none named in the address, it opens on that Project, the address gains no `project=`, and the picker doesn't offer All Projects. The header holds a **Projects** picker, the **Ticket | Spec** grouping toggle, **Columns ▾**, **+ New ▾** and **Back to the Inbox**, which returns you to the Inbox as you left it. Submitting from **+ New ▾** keeps you on the Board, as it was, with a brief "Requirement added", "Map added" or "Small Change added" note under the header for about 4 seconds; nothing opens, so find the new item as its card (if its column is shown) or in the Inbox.

Each column head shows its State, its count and a bar in the State's colour, and stays at the top as you scroll down. An empty column reads "No Tickets". The columns share the window's width, and the Board scrolls sideways when they don't fit. **Columns ▾** has a checkbox for each State. While any column is hidden, the button shows how many of the 10 show, such as `Columns · 8/10 ▾`. Your choice goes in the address (`/?view=board&project=acme&hide=Done%2CCancelled`; an empty `hide=` shows every column) and is kept per browser, so the Board opens with it next time. An address that names hidden columns wins over the browser's choice.

**Columns ▾** also has a **Needs Me** checkbox, between In Progress and Needs Answer, off until you tick it. The **Needs Me column** then sits right after In Progress, with the needs-you dot before its name, and holds the card of every Ticket that needs you (a Ticket listed in a CI item too, but not Base diverged, Base missing or Repository missing), in Needs Me's order, in place of its State's column and whatever State columns are hidden. Its cards add their State chip and reason, such as "Questions" or "CI failed". An empty column reads "Nothing needs you". Your choice goes in the address as `needs=1` or `needs=0` and is kept per browser; the address wins, and the `· N/10` count only counts State columns. Under By Spec each lane has a Needs Me cell. The **Ticket | Spec** toggle is the same one the Inbox's lists use, and picking either in one place carries to the other.

A card shows the Ticket's ID, its kind (a Stage, `Prototype` or a Map node type), its CI badge (**CI running**, **CI passed**, **CI failed** or **CI cancelled**, when the Ticket has a CI result and isn't Done), **⛔ Blocked** when it has open Blockers, and the needs-you dot. Under them come its title, up to 3 lines, and its Spec's kind and name. A card that needs you has a left border in its reason's colour. Each column is newest first by creation, as **All Tickets** is. The Board follows the live feed: a Ticket that changes State moves to its new column, and a card glows twice when its Ticket changes. The Board takes no action itself, and has no dragging. Click a card to open its popup over the Board. A card that needs you opens its **Focus popup**: the Ticket's Focus Items one at a time, as Focus Mode shows them (a Round's open Questions one by one, then whatever the Ticket needs next), or the CI item that lists it, whose options act on every Ticket listed. It has no Skip, no count of what's left, and no **+ New ▾**. The Focus Item's title links to its Ticket in the Inbox: a click closes the popup and shows the Ticket, and Cmd-click (or middle-click) opens it in a new tab (a CI item's title is plain text). It closes by itself once the Ticket needs nothing more from you, whoever dealt with it. Any other card opens its Ticket popup: the Ticket's pane as the Inbox shows it, actions included, following the live feed. A Focus popup stays one for as long as it's open, and so does a Ticket popup. The address keeps the open popup as `popup=<id>`, so reloading reopens it (as a Focus popup if the Ticket needs you then) and Cmd-click (or middle-click) opens it in a new tab. ×, Escape, a click outside it or the browser's Back closes it, leaving the Board as you left it. With **Focus Pop-up** on, a card still opens its own popup, and the automatic Focus popup waits for it to close. It then stays closed for the Focus Items the card's Focus popup showed, opening only for others.

Pick **Spec** on the toggle and the columns split into lanes, one for each Spec that has a Ticket in a shown column, newest Spec first. Each lane is headed by its Lane header, one line across the Board with the Spec's headline and how many Tickets the lane shows, which stays at the left while the columns scroll sideways; click it, anywhere but its chevron, to open the Spec in a popup over the Board (the address gains `popup=` with the Spec's ID, so Back closes it, and Cmd-click opens it in a new tab). The popup shows the Spec as the Inbox does, actions included; choosing one of its Tickets, or a link to another Spec, switches the popup, and closing it leaves the Board as it was. The cards in a lane leave off their Spec line. The chevron on a Lane header folds its lane to the header, which then shows a count under each column; which lanes are folded is not kept, so a reload unfolds them all. A column head's count is still the total across lanes.

## Stopping a Claim

On a Ticket a Factory holds, **Stop** (after a confirmation) stops its session and keeps the Claim. The Ticket shows in Needs Me as **Stopped**, and its panel offers **Resume**, a copyable resume command and **Release…**. Its History records each Stop and Resume. See [Stop and Resume](running-the-factory.md#stop-and-resume).

## Usage

**Usage** shows what agents have consumed: the tokens they used each day, how full their sessions' context got, and the Code Central calls they made, in one Project or in all of them, over the last 7, 30 or 90 days. Open it with **Usage** in the **Admin** section of the Inbox's left pane. It opens on **All Projects** (or, with one active Project, the Sole Project, which the address doesn't name) and **Last 7 days**; the **Projects** picker lists every Project, Archived ones marked `(Archived)`, and the **Range** picker offers 7, 30 and 90 days. Both stay in the header and apply to every tab but Storage, which hides the Range and reads its own figures. Usage loads when you open it and when you change the Project or range; it doesn't follow the live feed. A day is a day in the service's local time, and "the last 7 days" is today and the 6 days before it.

Usage shows its parts in four tabs, in this order: **Token usage**, **Context Size**, **Code Central calls** and **Storage**. It opens on Token usage. Click a tab, or move between them with the arrow keys, Home and End; switching keeps the Project and range and doesn't read Usage again. The open tab goes in the address with the Project and range (`/?view=usage&project=acme&days=30&tab=calls`, `tab=context` for Context Size, `tab=storage` for Storage, `tab` left out for Token usage), so a reload or a bookmark keeps them, the browser's Back goes back through the tabs you switched between, and **Back to the Inbox** returns you to where you were. A tab with nothing to show says so.

**Token usage** draws one bar per day of the range, oldest first, including days with none, stacked by input, cache write, cache read and output tokens. The **Kind** picker narrows the bars to one kind of session, or shows **All kinds**, without reading Usage again. Point at a bar, or tab to it, to see that day's exact figures and their total. It counts tokens only and never shows a price, since a subscription has none per token.

**Context Size** is how many tokens a session's model read for one response (input, cache write and cache read), which is how full its context window was; a session's peak is the largest of its responses'. The Context Size tab holds two tables. The **Context Size by kind** table gives each kind of session (grilling, spec, tickets, implementation, review, subagent, then any other by name) its number of sessions, its average peak and its largest peak. Below it, **Recent sessions** lists the newest 50, newest first: each one's Ticket, which opens that Ticket in the Inbox, its Project, Claim, session ID, kind, model, start, peak Context Size and number of model responses. The model is the raw model ID Claude Code reported, or each one in order of first use, separated by commas, when the session used more than one; it shows `—` when unknown. A session is its session ID plus its subagent, so each review or other subagent is a session of its own, and a session resumed under a later Claim stays one session, shown under its latest Claim. Token counts have thousands separators, with the exact figure on hover. Only sessions whose token usage is posted to the service are counted, so sessions you run by hand aren't.

Click a session's ID in **Recent sessions**, a main session's or a Subagent's, to open its **Session popup** over the Context Size tab: its Context Size response by response as a line chart, headed by the session's ID (and the Subagent's name), its number of responses and its peak. The chart reads every day Usage keeps, whatever the range, and hovering or focusing a point shows that response's time, Context Size and four token counts; a session with no responses in those days says so. A Subagent's popup links to its parent session, which switches the popup to the parent's chart. The open session goes in the address too (`/?view=usage&tab=context&session_project=acme&session=<id>&agent=<id>`, `agent` left out for a main session), so a reload or a bookmark reopens it, over the Context Size tab whatever `tab` says, even when the rest of Usage can't be read. ×, Escape or a click outside the popup closes it, leaving Usage on the Context Size tab with the same Project, range and Subagents expanded, and so does the browser's Back when the popup was the last thing you opened.

The **Code Central calls** table has one row per MCP operation: its calls, the total and average size of the requests (the arguments' JSON) and of the responses (the text the agent was given, as `bytes=` in [the service log](#the-service-log)), and how many the service rejected. Sizes are in B, KB and MB, with the exact figure on hover. Click a column's header to sort by it, and again to reverse it. Only agents' MCP calls are counted, rejected ones included: not calls to a Project that doesn't exist, and never the HTTP API's, so neither the UI nor the Factory adds to it.

**Storage** shows where the service keeps its records and what it holds, as they are now; it keeps no history. The **Store** table gives its Kind (Files, SQLite or Postgres), its location (the store folder, the SQLite database file, or a Postgres Store's host, port and database, never its user or password) and its size, Usage included. **Projects' records** counts each Project's Specs, Tickets (in every State) and days of Usage, narrowed to the picked Project. **Memory** is this service's: its resident size where the operating system gives it (Linux and Windows), and the Go heap its objects occupy. **Services** lists each service registered on the Store, with its host, version and when it last renewed its Registration. Memory and Services always show whole, whichever Project is picked. Storage reads them each time you open the tab, not when you change the Project; it is `GET /api/storage` (`?project=<key>` for one Project's counts) in the HTTP API.

The token usage comes from a Factory, which posts each model response to `POST /api/usage` with `{"session_id": "...", "responses": [...]}`. Each response has its `time`, its `agent` (left out for the main session), its `kind`, its `model` (optional; left out when unknown) and its `input_tokens`, `cache_write_tokens`, `cache_read_tokens` and `output_tokens`. The service files them under the newest Claim with that session ID, which gives the Project, Ticket and Claim, and drops them when there is none. The post counts as a ping, and it always answers `204`, even for an unknown session or a body it can't read.

The service records each call and each response as one line of JSON in `projects/<key>/usage/<YYYY-MM-DD>.jsonl` in its store, one file per Project per local day, which you can read or grep by hand:

```json
{"type":"mcp_call","time":"2026-11-09T14:01:43Z","op":"get_ticket","id":"acme-2","request_bytes":12,"response_bytes":1534}
{"type":"model_response","time":"2026-11-09T14:01:50Z","ticket":"acme-2","claim":1,"session_id":"68888598-50ac-4366-b89d-06e9cdf7a179","kind":"implementation","model":"claude-opus-4-7","input_tokens":4,"cache_write_tokens":1830,"cache_read_tokens":41022,"output_tokens":312}
```

A record that can't be written, or a line that can't be read, is noted in the service log and skipped; it never fails an agent's call or a read. Usage keeps 90 days: the service deletes each file whose day is more than 90 days before today when it starts, and again with the first record of each new day, logging any file it can't delete ([ADR 0016](adr/0016-usage-records-are-append-only-json-lines-files-per-project-per-day-kept-90-days.md)).

Scripts can read it over the HTTP API: `GET /api/usage?project=<key>&days=<7|30|90>`. Leave out `project` for all Projects, Archived ones included; `days` defaults to 7. An unknown Project is `not_found`, and any other `days` is `invalid`. The answer's `operations` are the calls table's rows, `kinds` the Context Size by kind, `sessions` the recent sessions, each with its `models` in order of first use (empty when none is known), and `days` a row for every local day in the range, oldest first, each with its `day` (`YYYY-MM-DD`) and its `kinds`: each kind of session with any usage that day, with its four token counts. `GET /api/usage/session?project=<key>&session=<id>&agent=<id>` reads one session's responses, oldest first, over the 90 days kept: each one's `time`, `context_size` and four token counts. Leave out `agent` for a main session. An unknown Project is `not_found`, and an unknown session has no `responses`.

## Reaching it from Docker: `--bind`

By default the service listens only on `127.0.0.1` and `::1`. Docker Desktop and Docker Sandboxes (`sbx policy allow network localhost:7733`) reach that through `host.docker.internal` or their proxy. Plain Linux Docker can't, so `--bind <ip>` adds one more address, such as the Docker bridge IP:

```sh
code-central service install --bind 172.17.0.1
```

`--bind` adds that address to the listeners and to the `Host` allowlist. It takes one specific IP address, never `0.0.0.0` or `::`.

> For your phone, don't use `--bind`: `serve` refuses a Tailscale address. See [Using Code Central from a phone](using-code-central-from-a-phone.md).

> **Warning:** never bind a LAN address. Code Central has no authentication, and anything that can reach a bound address can act as the human: answer Questions, accept work and rename Projects. Use only an address that nothing outside this machine can reach, such as a Docker bridge.
