# Claude Code's files are the one config every Harness reads, and Copilot reaches the MCP server through `--additional-mcp-config`

[ADR 0077](0077-the-factory-runs-one-harness-chosen-when-it-starts-behind-an-interface.md) put the Harness behind an interface. It left Code Central's Claude-specific concepts as they were "until a second Harness exists". Copilot CLI is that second Harness (Spec code-central-1266). `init` writes Claude Code's files: `.mcp.json`, the hooks in `.claude/settings.json`, `.claude/skills` and `CLAUDE.md`. Copilot 1.0.117 reads most of them, but not all. It skips `.mcp.json` in a folder it doesn't trust. When the folder is trusted, it rejects the file's `${CODE_CENTRAL_URL:-…}` URL, because it expands no environment variables in a `url` (`docs/research/copilot-cli.md`, fact 8). This refines ADR 0077 and settles that consequence for the config a Harness reads.

## Decision

- **One shared config.** Claude Code's files, as `init` writes them, are the config every Harness reads. There are no per-tool files: no `.github/mcp.json`, no `.github/hooks`, no `AGENTS.md`. Nothing is migrated.
- **`.mcp.json` is unchanged.** It keeps `${CODE_CENTRAL_URL:-…}`, so pointing a sandbox at a scratch service with `CODE_CENTRAL_URL` still works under Claude Code.
- **Copilot reaches the MCP server through `--additional-mcp-config`.** On every Turn the Copilot Harness passes a config holding the `code-central` server at the URL the Factory's client uses. That needs neither folder trust nor env expansion. `code-central copilot-mcp` prints the same config for a hand-run.
- **The server keeps the name `code-central`.** The added server doesn't replace the workspace one. The workspace server never loads, because it is skipped when the folder isn't trusted and invalid when it is, so the two never clash.
- **Copilot's tool names: `code-central-<tool>`.** Under Copilot the tools are called `code-central-claim` and `code-central-set_session`, where Claude Code has `mcp__code-central__claim`. A hook matcher is a regular expression over the whole tool name, so the PreToolUse matcher `init` writes in `.claude/settings.json` gains `code-central-claim|code-central-set_session` alongside Claude's names, in the same file. `code-central hook session-id` recognises both forms. The PostToolUse ping's `*` already matches both.
- **One hook command for both tools.** `code-central hook session-id` and `code-central ping` take no flag saying which tool runs them. Copilot's PascalCase hook events send Claude Code's stdin fields (`session_id`, `cwd`, `tool_name`, `tool_input`). They also accept Claude Code's `hookSpecificOutput.updatedInput` (facts 9 and 10). So the hook replies in each caller's shape by replying in Claude Code's, and the session ID comes from stdin. [ADR 0076](0076-the-session-id-hook-changes-a-calls-input-only-to-add-what-is-missing.md) holds under both tools.
- **Repo hooks run under `-p`.** The Copilot Harness sets `GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS=true` on every Turn, so the hooks in `.claude/settings.json` run in a folder that isn't trusted.
- **The skills plugin is installed per user.** Copilot reads `.claude/skills` and the plugins in `~/.copilot/installed-plugins`. The Stages' skills plugin is installed once per user for each tool, as it is for Claude Code, and never written into the repository.

## Considered Options

- **Per-tool files** (`.github/mcp.json`, `.github/hooks/*.json`, `.github/copilot-instructions.md`), written by `init`. Rejected for two reasons. Every hook, server and instruction would be kept twice and would drift. And `.github/mcp.json` doesn't help while `.mcp.json` names the same server.
- **A literal URL in `.mcp.json`.** Rejected: it would break the `CODE_CENTRAL_URL` override, which keeps sandboxes and tests off the human's service.
- **Trusting the folder** (`trustedFolders`, `COPILOT_ALLOW_ALL`). Rejected: the trusted `.mcp.json` URL is still invalid, and `COPILOT_ALLOW_ALL` approves every tool.
- **Giving the added server its own name.** Rejected: there is no clash to avoid, and a second name would mean a second set of tool names to match.

## Consequences

- `init` changes in one respect: the PreToolUse matcher it writes. An existing Project gets the wider matcher by running `init` again, which replaces Code Central's own hooks and keeps every other hook. Until it does, a Copilot Turn's `claim` reaches the service without the hook's `session_id` and `working_dir`.
- The Copilot Harness drops `CLAUDE_CODE_SESSION_ID` from a Turn's environment, since Copilot passes an inherited one through to its hooks. The hook prefers stdin's `session_id` over that variable.
- `MCPConfig()` stays `.mcp.json` for both Harnesses, so the Factory's MCP check is unchanged.
- A Harness that can't read Claude Code's files, or can't take an MCP server on its command line, needs its own decision. This one doesn't stretch to it.
