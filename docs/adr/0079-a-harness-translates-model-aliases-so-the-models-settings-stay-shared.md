# A Harness translates Model Aliases, so the Models settings stay shared

[ADR 0024](0024-code-central-works-out-a-turns-model-and-effort-as-plain-strings-the-factory-turns-them-into-flags.md) made a Turn's model and effort plain strings, which the Factory turns into flags. A Project's Models rows and the `model` Tags hold Claude Code's aliases: `opus`, `sonnet`, `haiku`. Chat defaults to one of them too. Copilot CLI doesn't know those aliases. It wants its own Claude model IDs (`claude-opus-5.5`, `claude-sonnet-5.5`, `claude-haiku-5.5`), and it has no command that lists them (`docs/research/copilot-cli.md`, fact 13).

## Decision

- **A Harness translates Model Aliases.** A Model Alias is a short, tool-neutral model name such as `opus`, `sonnet` or `haiku`. Each Harness turns it into its own tool's model ID as it builds the Turn's argv.
- **Claude Code needs no table.** Its Harness passes the alias through, since `claude` accepts it.
- **Copilot's table is in code.** The Copilot Harness holds a table from `opus`, `sonnet` and `haiku` to Copilot's IDs. Any other value passes through unchanged, so a Copilot model ID set in a row or a Tag reaches `copilot` as written.
- **Discover reports the table.** The Copilot Harness's `Discover` reports the table's aliases and the fixed effort levels (`low` to `max`, which match Claude Code's), and warns that it can't discover more.
- **Effort levels pass through.** Copilot's `--reasoning-effort` accepts the same names.

## Considered Options

- **Models rows keyed by Harness**, so each Project holds a set of rows per tool. Rejected: the human would set every kind of work once per tool and keep the sets in step. A Ticket's `model` Tag would also have to name a tool. The rows say how much model a kind of work needs, and that doesn't change with the tool.
- **Asking Copilot for its catalogue at start.** Rejected: there is no command for it. Its catalogue appears only in a debug log, which is no interface to rely on.

## Consequences

- The table is kept current by hand when Copilot's model IDs change, and the guide documents it. A stale entry fails its Turn as a rejected model, with the Failure Report naming where the model was set.
- Copilot reports a model the account's policy disables exactly as it reports an unknown one. So the Failure Report can't tell the human which it was.
