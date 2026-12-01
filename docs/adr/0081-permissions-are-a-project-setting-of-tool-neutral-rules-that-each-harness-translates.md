# Permissions are a Project setting of tool-neutral rules that each Harness translates

A Turn runs a Harness unattended, so what it may do without asking has to be settled before it starts. The Factory passed Claude Code its allowed tools in Claude's own syntax, and Copilot CLI spells its rules differently (`--allow-tool`, `--deny-tool`). [ADR 0078](0078-claude-codes-files-are-the-one-config-every-harness-reads-and-copilot-reaches-the-mcp-server-through-additional-mcp-config.md) made Claude Code's files the one config every Harness reads; that doesn't stretch to rules each Harness spells its own way. This refines it: a Project's **Permissions** are stored in Code Central as tool-neutral **Permission Rules**, and each Harness translates them into its own flags (Spec code-central-1357).

## Decision

- **A Project setting.** Permissions are two lists of Permission Rules, allow and deny, stored on the Project. They follow the run-settings rule of [ADR 0078](0078-factory-run-settings-live-in-project-options-and-are-read-each-poll.md): the Factory reads them each poll, and saving them wakes the Project's Factories.
- **The defaults apply when none are stored.** An unset Project reads as allow `write`, `read` and `shell(git:*)`, deny `shell(git push:*)`, and is flagged as the defaults. Going back to the defaults clears the stored value. Following [ADR 0076](0076-code-centrals-prompts-name-nothing-specific-to-one-codebase.md), the defaults name no codebase's tools.
- **Tool-neutral rules.** A rule is a kind, optionally with an argument: `write` and `read` take a path, `shell` a command or a prefix written `<prefix>:*`, `url` a domain and `mcp` a server or `server/tool`. The service refuses an unknown kind, an empty argument and a bracket out of place, naming the rule and the reason.
- **Paths are relative to the worktree.** `**` is a glob. An absolute path is refused, since a rule must mean the same in every worktree.
- **Every Harness applies them, Claude Code included,** by translating them into its own flags. The Factory never sees a Harness's syntax, as with Model Aliases ([ADR 0079](0079-a-harness-translates-model-aliases-so-the-models-settings-stay-shared.md)). Claude Code still reads `.claude/settings.json` on top of them.
- **The safe side.** A Harness may translate an allow more broadly than it is written, but never a deny more narrowly. A deny it can't express is left out and logged.
- **Deny beats bypass.** Under `--bypass-permissions` the deny list is still passed, so it wins wherever the Harness enforces it. The rule flags each Harness translates to are reserved in Harness Args.
- **Implicit allows are not stored.** What every Turn needs is allowed outside the lists: the Factory adds the Check Commands to each Turn's allow list, and each Harness allows the Code Central MCP server.
- **Editing is the human's.** `set_permissions` is human-only, over HTTP. The Factory's `allow_permission_rule` adds one rule on the human's answer to a denial Round. Neither is an MCP tool or a CLI command.

## Considered Options

- **A committed file**, such as `.claude/settings.json`. Rejected: Permissions don't vary per branch and don't need a pull request's review.
- **Rules only for Harnesses without auto mode.** Rejected: the same Project would allow different things under different Harnesses.
- **A CLI command to edit them.** Rejected: an agent can run the CLI, so it could grant itself access.

## Consequences

- A stored rule that no longer parses fails opening the store, naming where it is.
- Each Harness owns a translation from Permission Rules to its own flags, and maps a denied call back to a Permission Rule.
- A Harness added later needs both before it can run a Turn.
