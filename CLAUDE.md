## Agent skills

### Issue tracker

Specs and Tickets live in Code Central: see `docs/agents/issue-tracker.md`.

### Triage labels

Uses the five default labels: `needs-triage`, `needs-info`, `ready-for-agent`, `ready-for-human`, `wontfix`. See `docs/agents/triage-labels.md`.

### Domain docs

Single-context: one `GLOSSARY.md` and `docs/adr/` at the repo root. See `docs/agents/domain.md`.

### The real service

Never run `serve`, `init`, `service install/uninstall`, `pkill`, a restart or a `curl` write against the service on 7733, or point `CODE_CENTRAL_URL` at it from a test or a demo: it is the human's, and the MCP server in `.mcp.json` is for tracker work only. For a running copy use `code-central serve --store <scratch> --port <spare>`. See `docs/agents/real-service.md`.

## Finding your way

Adding or changing an operation, or a store file, or renaming or moving Go code across files or packages: see `docs/agents/recipes.md`.

To run the UI and look at a change: see `docs/agents/running-the-ui.md`.

To learn a Go API, read `go doc ./<pkg> <Name>` before the source.

## Editing

Edit every file with the Edit tool, even in auto mode: a hook refuses `sed -i`, `perl -i` and script replaces on one file. Read (`offset` and `limit`) then Edit; for a change in several places, make several Edit calls in one message. For a merge conflict, `git checkout --ours/--theirs <file>` then Edit.

## Checks

Run `make test` and `make e2e` bare, never piped: a hook refuses a pipe. Their output is already trimmed, the exit status is the result, and on a failure they print the log's path last, so read that file rather than rerunning. Run `make test` once at the end.

While working, use `make typecheck`, `make vitest-related F=<source>`, `make lint F=<file>`, `make vitest F=<file>` and `make e2e F=web/src/e2e/<file>`; a hook refuses a bare `make vitest` and `go test ./...`. After changing a Go wire type, a doc comment on one, or an operation's route, Audience or input type, run `make wiretypes`, then `make test`.

What each command does, the other targets (`make vitest-stress`, `make test-verbose`, `make ci-failures RUN=<id>`), how the tests and CI are organised, and where to put a new test: see `docs/testing.md`.

## Context report

To measure what agents load into context, compare the sessions since a change against the baseline: `make context-report ARGS="-baseline internal/contextreport/baseline.json -since <RFC 3339 time>"`. `docs/context-report.md` explains the figures.

## Docs

The guides in `docs/` and the README show real commands and output. When a change affects what they show (`init`, the CLI, the Factory, the UI or the Stages' skills), update them in the same change, unless the Ticket or its Spec gives the docs to another Ticket: then leave them to that Ticket.

## Commits

Commit messages are [Conventional Commits](https://www.conventionalcommits.org/), as `cog.toml` defines them, and the type sets the next release (ADR 0014): `feat` bumps the minor version, `fix` and `perf` the patch, and `!` or a `BREAKING CHANGE:` footer the major; `docs`, `test`, `refactor`, `build`, `ci`, `chore`, `style` and `revert` release nothing. For example, `feat(factory): push the base after merging (code-central-177)`.

## When Making UI Changes

Look at the changed view at the width the Ticket targets with `make screenshot VIEWPORT=phone` (or `desktop`) and Read the PNG, then make sure e2e tests still pass. See `docs/agents/running-the-ui.md`.
