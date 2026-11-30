# The CI area derives CI from plain facts and never reads the store

The CI result, the pushed-commit helpers and the CI Run timings were spread through `core`, each reading what it needed from the store.

## Context

A CI option has to carry its own refusal (Spec code-central-1295), which means working CI out in one place that can be tested without a store.

## Decision

The `ci` package under `core` derives CI from a value of plain facts: the Project's CI settings, the Ticket's pushed commits and the CI Runs, all read by the caller. It imports only `domain`, `api` and `foundation`; the import guard fails if it imports `store`, `core` or another area. The precedence chain that picks among options stays in `core`, which reads the store and hands the facts over. An option value carries its own refusal, so `core` asks the option instead of re-deriving why it is unavailable. `core` keeps `CIUnavailableAfter` as the area's value.

## Alternatives considered

- **A narrow reader interface** the area calls to read what it needs. It keeps the store behind the area's calls, so every test still needs a fake and the area can read more later without anyone noticing.
- **Putting it in `foundation`.** The foundation is shared by every area; CI is one area's concern and `foundation` should not grow its model.

## Consequences

- The area's helpers are pure and tested with plain values.
- Callers in `core` gather the facts first, then call the area.
