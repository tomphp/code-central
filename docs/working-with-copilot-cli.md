# Working with Copilot CLI

Code Central's Factory runs its Turns with one **Harness**, the coding-agent CLI it starts for each Claim and Chat Message. [Claude Code](working-with-claude-code.md) is the default; `code-central-factory --harness copilot` runs GitHub Copilot CLI instead. This guide shows how to set Copilot up, what differs from Claude Code, and what Copilot doesn't give Code Central. The facts are those [confirmed against Copilot CLI 1.0.117](research/copilot-cli.md) under `copilot -p`, and the output shown is copied from real runs. Another Copilot version may differ.

## Setting up

1. **Install Copilot CLI and sign in.** Check that `copilot` runs, then sign in with `/login` in `copilot`, or set `COPILOT_GITHUB_TOKEN` to a fine-grained token. A classic `ghp_` token is refused by Copilot itself.

2. **Install the `mattpocock-skills` plugin for Copilot.** It is per user, as it is for Claude Code, and is never written into the repository:

   ```console
   $ copilot plugin install mattpocock/skills
   Plugin "mattpocock-skills" installed successfully. Installed 27 skills.

   Warning: Direct plugin installs (repos, URLs, local paths) are deprecated. Only plugin@marketplace installs will be supported in a future release.
   ```

   Copilot 1.0.117 couldn't add the `claude-plugins-official` marketplace (`Invalid marketplace.json`), so the repository is the source. Each Stage then runs the same skills as under Claude Code: see [Setting up a Project](setting-up-a-project.md#a-brand-new-repository).

3. **Set the Project up as usual.** `code-central init` writes Claude Code's files, and Copilot reads them: there are no Copilot-only files. See [`.mcp.json`](#the-mcpjson-warning) for the one file it doesn't use directly. Run `init` again in a Project set up before Copilot was supported, so the hook's matcher covers Copilot's tool names.

4. **Start the Factory with `--harness copilot`:**

   ```console
   $ code-central-factory --harness copilot
   warning: copilot can't list its models or effort levels, so only the aliases opus, sonnet and haiku and the effort levels low to max are offered
   harness: copilot
   base: main
   ```

   Everything after `--` is Harness Args: `copilot` flags passed to every start and resume. The Factory refuses the ones it sets itself, such as `--model` (use the Factory's):

   ```console
   $ code-central-factory --harness copilot -- --model=opus
   code-central-factory: refusing to start: --model=opus can't be a Harness Arg: use the Factory's --model
   ```

   Unlike `claude`, `copilot` isn't asked about the Harness Args at the start, so a typo such as `-- --chrom` starts the Factory and is reported when the first Turn runs. A Project can run one Factory on each Harness. A session belongs to the Harness that started it: a Claim or Chat started under the other one starts a new session, and the Resume Command shown is the running Harness's.

## What differs from Claude Code

| Area | Claude Code | Copilot CLI 1.0.117 |
| --- | --- | --- |
| Where Code Central reaches the agent | `.mcp.json`, with `${CODE_CENTRAL_URL}` expanded | `--additional-mcp-config`, passed on every Turn: Copilot expands no variable in `.mcp.json`'s URL. Tools are named `code-central-<tool>`, not `mcp__code-central__<tool>` |
| Hooks | `.claude/settings.json` | The same file, run with `GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS=true`, which the Factory sets. One `code-central hook` command answers both tools |
| Skills | `/skill <ticket>` | The same prompt: Copilot has the model call its `skill` tool |
| System prompt | `--append-system-prompt` | Written to `.github/instructions/<name>.instructions.md` under `COPILOT_CUSTOM_INSTRUCTIONS_DIRS`, the only layout Copilot follows |
| Models and effort | Discovered from `claude --help` | Can't be listed: only the [Model Aliases](#model-aliases) and efforts `low` to `max` are offered |
| Denials | From the permission denials in its result | From a `tool.execution_complete` with `error.code: "denied"`, with the [Permission Rule](#permissions) to allow |
| Review detection | The code-review skill or subagent | A `skill` call, or a `task` call with `agent_type: "code-review"` |
| Plan Limits | The Limits popup | Not reported: the popup never shows them |
| Stop | SIGINT | SIGINT too: Copilot stops within a second, exits 130 and can be resumed |
| Resume | `--resume` | `--resume=<id>` under `-p`, keeping the session ID |

## What 1.0.117 does and doesn't do

Every fact in the [research](research/copilot-cli.md) is **Confirmed** or **Refuted** for 1.0.117. Where it doesn't match Claude Code, or the plan, it is a gap:

| Gap | Fact (research number) | What the Harness does |
| --- | --- | --- |
| `.mcp.json` unusable | Skipped in an untrusted folder, and invalid in a trusted one: no `${CODE_CENTRAL_URL}` expansion (8) | Adds the server with `--additional-mcp-config` |
| Different tool names | `code-central-claim` for `mcp__code-central__claim` (8) | The PreToolUse matcher `init` writes has both |
| No token counts in the stream | `result.usage` has durations only (5) | Reads them from `--usage-output-file` |
| `modifiedArgs` not needed | **Refuted**: Claude's `updatedInput` works (9) | One hook reply for both tools |
| Hook environment carries Claude's session | An inherited `CLAUDE_CODE_SESSION_ID` reaches hooks (10) | Drops it from every Turn; the hook prefers stdin's `session_id` |
| Repo hooks need a switch | Run only with `GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS=true` (11) | Sets it |
| Instructions only from one layout | `AGENTS.md` and `.github/copilot-instructions.md` aren't followed (12) | Writes `.github/instructions/*.instructions.md` |
| No list of models | The catalogue is only in `--log-level all` (13) | Fixed [Model Aliases](#model-aliases) |
| A disabled model looks unknown | Policy-disabled and mistyped models give the same `session.error` (6) | Reports the rejection; it can't say which |
| HTTP 5xx unconfirmed | Only an unreachable API was produced (6) | Treats an outage by its exit code and standard error |
| Session ID only in the stream | **Confirmed**: `result.sessionId` is the `--session-id` UUID (1) | Reads the session from `result` |
| A denial is a completed call | **Confirmed**: `tool.execution_complete` with `error.code: "denied"`, and Copilot exits 0 (2) | Matches it to its start for the tool and the Permission Rule |
| Review is a `task` or `skill` call | **Confirmed**: `task` with `agent_type: "code-review"`, or `skill` (4) | Counts either as the review |
| SIGINT honoured | **Confirmed**: `abort`, `result.exitCode` 130, exit 130 (7) | The Factory's first stop step is SIGINT |
| Resume keeps the session | **Confirmed**: `--resume=<id>` under `-p`; a reused `--session-id` also resumes (14) | Resumes with `--resume=<id>` |
| Slash commands not expanded | The model gets the raw text (3) | The prompt is `/skill <ticket>` and the model calls `skill` |

## Permissions

A Project's Permissions are two lists of tool-neutral **Permission Rules**, set in Project Options: see [Running the Factory](running-the-factory.md#permissions) for editing them and for the denial Round. Each Harness translates the rules into its own flags on every Turn, so the same lists apply under both.

| Rule | Allows or denies | Claude Code | Copilot CLI |
| --- | --- | --- | --- |
| `write`, `write(src/**)` | Creating and editing files | `Edit`, `Write`, or `Edit(src/**)`, `Write(src/**)` | `write`, `write(src/**)` |
| `read`, `read(docs/**)` | Reading files | `Read`, `Read(docs/**)` | `read`, `read(docs/**)` |
| `shell(git status)` | Exactly that command | `Bash(git status)` | `shell(git status)`, see below |
| `shell(git:*)` | Any command starting `git` | `Bash(git:*)` | `shell(git:*)` |
| `url(x.com)` | Fetching from a domain | `WebFetch(domain:x.com)` | `url(x.com)` and `url(http://x.com)` |
| `mcp(server/tool)`, `mcp(server)` | An MCP server's tool, or all of its tools | `mcp__server__tool`, `mcp__server` | `server(tool)`, `server` |

Paths are relative to the Turn's working directory, the Home Repository's worktree. An absolute path is refused. The defaults, which apply until you save Permissions, are allow `write`, `read` and `shell(git:*)` and deny `shell(git push:*)`. The Project's Check Commands and Code Central's MCP server are always allowed, outside the lists.

A Harness may allow **more** than an allow rule says, never **less** than a deny rule says. A deny rule it can't express exactly is left out, and the Factory prints that once each time the Permissions change.

**Claude Code** expresses every rule, and still reads `.claude/settings.json` on top of the flags.

**Copilot CLI** (checked with `copilot help permissions` on 1.0.117) names most commands by their first word only, so:

- It names `git`, `gh`, `npm`, `pnpm`, `yarn`, `cargo`, `go`, `pip`, `mvn`, `gradle` and `dotnet` by their first subcommand too. `shell(git push)` covers `git push` with any arguments, so the default deny `shell(git push:*)` **is** enforced on Copilot, as `--deny-tool shell(git push)`.
- Any other command is named by its first word. An allow rule such as `shell(make test)` is passed as `shell(make)`, so it allows every `make` command. A deny rule such as `shell(make clean)` can't be narrowed to `make clean` and, rather than block all of `make`, is **left out and not enforced**. If such a deny matters, don't rely on it under Copilot.
- It matches a path by its trailing components, so a `write(src/**)` or `read(...)` allow can reach files elsewhere with the same ending.

Under `--bypass-permissions` (`--allow-all` on Copilot) the deny list is still passed. Copilot documents that deny rules win over every allow, `--allow-all` included. Claude Code's permission-modes documentation says deny rules block in every mode, `bypassPermissions` included, so the deny list is enforced there as well; Code Central relies on that documentation and has not run a live check of its own. The Factory doesn't emulate a deny rule either Harness doesn't enforce.

The flags the rules become, `--allowedTools` and `--disallowedTools` under Claude Code and `--allow-tool` and `--deny-tool` under Copilot, can't be Harness Args: the Factory refuses them, pointing at Permissions in Project Options.

## Model Aliases

The aliases shown by the Factory's Discover, and offered in the model pickers, are translated to Copilot's model IDs; anything else is passed to `--model` as typed:

| Alias | Copilot model ID |
| --- | --- |
| `opus` | `claude-opus-5.5` |
| `sonnet` | `claude-sonnet-5.5` (Copilot's default) |
| `haiku` | `claude-haiku-5.5` |

A model your account's policy disables fails the Turn as an unknown model does. Set a model in the Project's Models rows once, and it applies under whichever Harness runs the Ticket.

## `copilot-mcp`

`code-central copilot-mcp` prints the config the Factory passes to Copilot, so a session you start by hand reaches the same Project:

```console
$ cd ~/src/acme-shop
$ code-central copilot-mcp
{"mcpServers":{"code-central":{"type":"http","url":"http://localhost:7733/p/acme-shop/mcp"}}}
$ copilot --additional-mcp-config "$(code-central copilot-mcp)"
```

It honours `CODE_CENTRAL_URL`, so it also points a sandboxed Copilot at the host: see `code-central help sandboxes`. Pass `--project <key>` to name a Project outside its repository. The Resume Command the UI shows for a Copilot Claim includes it.

## The `.mcp.json` warning

In a folder Copilot doesn't trust, it prints a warning as it starts, and a `session.warning` event says the same:

```text
Skipped repository hooks (repository settings) and workspace MCP servers (.mcp.json) because the folder … is not trusted
```

It is harmless. The Factory's Turns run the repository's hooks with the switch above and reach Code Central through `--additional-mcp-config`, so nothing is lost. Don't trust the folder to silence it: Copilot would then read `.mcp.json`, find its `${CODE_CENTRAL_URL:-…}` URL invalid, and skip the server with `Skipping invalid MCP server "code-central": url: Invalid url`.

## What Copilot doesn't report

- **Tokens per response.** The stream has no token counts. The Factory reads them from `--usage-output-file` when the Turn ends, and posts one figure per agent and model, not one per model response, so [Usage](running-as-a-service.md#usage)'s Context Size, which is the peak of a session's responses, is a Turn's total rather than a response's. A code-review subagent counts as `review`, any other agent as `subagent`.
- **Reasoning tokens.** Copilot reports them, but Usage keeps uncached input, cache read, cache write and output only.
- **Cost.** Copilot counts premium requests and AIU; Usage shows neither.
- **Plan Limits.** None, so the Limits popup stays empty.
- **After a failed Turn.** A Turn that ends before Copilot writes the file posts no tokens, rather than zero.

## Claude Code only

- **Retros' session logs.** A Retro reads the logs Claude Code keeps of its sessions, from where Claude Code keeps them. It doesn't read Copilot's, so it covers Claude Code's sessions only.
- **The [Context Report](context-report.md).** It reads Claude Code's session logs on your machine, whichever Harness the Factory runs.

For the same Requirement taken through every Stage by hand, see [Working with Claude Code](working-with-claude-code.md); [Running the Factory](running-the-factory.md) covers the Factory's flags.
