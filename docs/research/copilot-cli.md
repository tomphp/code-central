# Copilot CLI 1.0.117 under `-p`: confirmed behaviour

Ticket code-central-1281, for Spec code-central-1266. Run on 2026-11-30.

## Question

Before the Copilot Harness relies on anything, which of the facts the Spec
names does `copilot -p --output-format json` actually show? The earlier
reading of Copilot's docs ([harnesses.md](harnesses.md#copilot-cli), v1.0.116)
left these to a run.

## Method

Every fact comes from running GitHub Copilot CLI **1.0.117** (Homebrew cask,
macOS) by hand against a scratch Code Central (`serve --store <scratch>
--port 7799`) and a scratch repository made by `init`, never the real
service. The model was Copilot's default, `claude-sonnet-5.5` at effort
`medium`, unless a fact says otherwise. Each fact is **Confirmed** or
**Refuted** for 1.0.117, and names its fixture in
[`copilot-cli/`](copilot-cli/).

The fixtures are the captured streams. Home and scratch paths are
rewritten to `/Users/me` and `/tmp/scratch`. Strings over 400 characters
are trimmed, and so are arrays over 12 items. The `assistant.message_delta`,
`assistant.tool_call_delta` and `session.background_tasks_changed` events
are dropped. A `.stderr` file beside a stream is that run's standard error.
Later Tickets can feed these to the fake `copilot`.

## Summary

| # | Fact | Answer | Fixture |
|---|---|---|---|
| 1 | `result` names the session | Confirmed: `result.sessionId` is the `--session-id` UUID | any `.jsonl` |
| 2 | A denied call is in the stream | Confirmed: `tool.execution_complete` with `error.code: "denied"` | `denied.jsonl` |
| 3 | `/<skill> <ticket>` runs a skill under `-p` | Confirmed: the model calls the `skill` tool | `skill.jsonl` |
| 4 | The code-review subagent shows in the stream | Confirmed: a `task` call with `agent_type: "code-review"` and `subagent.*` events | `code-review-subagent.jsonl` |
| 5 | Token usage | No tokens in the stream; `--usage-output-file` has them | `usage-output-file.json` |
| 6 | Error shapes | Login, unknown model, effort and outage each confirmed, except an HTTP 5xx | `login-*`, `unknown-model`, `effort-*`, `outage` |
| 7 | SIGINT | Confirmed: stops at once, `abort` event, `result` exitCode 130, exit 130 | `sigint.jsonl` |
| 8 | `--additional-mcp-config` replaces the workspace server | Confirmed, though not by replacing it: the workspace server never loads; tools are named `code-central-<tool>` | `claim-with-hook.jsonl` |
| 9 | Copilot needs `modifiedArgs` | Refuted: Claude's `hookSpecificOutput.updatedInput` works too | `hook-pre-tool-use-reply.json` |
| 10 | Hook stdin payload | Confirmed: Claude's field names for PascalCase events | `hook-*.json` |
| 11 | `GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS=true` runs repo hooks | Confirmed | `claim-with-hook.jsonl` |
| 12 | `COPILOT_CUSTOM_INSTRUCTIONS_DIRS` delivers the instructions | Confirmed for `.github/instructions/*.instructions.md` only | none |
| 13 | Model IDs for the aliases | `opus` → `claude-opus-5.5`, `sonnet` → `claude-sonnet-5.5`, `haiku` → `claude-haiku-5.5` | none |
| 14 | Resume under `-p` | Confirmed: `--resume=<id>` keeps the session ID | `resume.jsonl` |

## 1. The event schema, and `result` names the session

**Confirmed.** Each line is one JSON object:
`{type, data, id, timestamp, parentId, ephemeral?}`. The stream opens with
`session.start` (`data.sessionId`, `data.copilotVersion`, `data.context.cwd`)
and ends with a `result` line. That line has no `data`. Its fields are at
the top level:

```json
{"type":"result","timestamp":"…","sessionId":"9836e2b3-…","exitCode":0,
 "usage":{"premiumRequests":1,"totalApiDurationMs":1159,"sessionDurationMs":5174,
          "codeChanges":{"linesAdded":0,"linesRemoved":0,"filesModified":[]}}}
```

`sessionId` equals the UUID passed with `--session-id`, and `session.start`
carries the same ID. A failed run still writes `result`, with `exitCode` 1
and the process exiting 1, except where fact 6 says the stream is empty.

The events the Harness needs:

- `assistant.message`: `content`, `model`, and `toolRequests[]` with
  `toolCallId`, `name` and `arguments`, plus `mcpServerName` and
  `mcpToolName` for an MCP tool.
- `tool.execution_start`: `toolCallId`, `toolName` and `arguments`. An MCP
  tool also has `mcpServerName`, `mcpConfigSource` (`"user"` for an added
  server) and `mcpToolName`.
- `tool.execution_complete`: `toolCallId`, `success`, `result.content`, and
  `error{message, code}` on a failure.
- `session.error`: `errorType` and `message`.
- `session.model_change`: `newModel` and `reasoningEffort`.
- `session.warning`: `warningType` and `message`.
- `abort`: `reason`.
- `assistant.idle`: `aborted`.
- `assistant.turn_start` and `assistant.turn_end`, both with `turnId`.

Other events appear too: `session.mcp_servers_loaded`,
`session.tools_updated`, `session.usage_checkpoint`, `instruction.update`,
`user.message`, and `model.call_start`, `model.call_finished` and
`model.call_final_result`. The Harness can ignore them.

## 2. A denied call

**Confirmed.** With no `--allow-tool` for it, a call is refused, not asked
about. The refused call gets a `tool.execution_start`, then:

```json
{"type":"tool.execution_complete","data":{"toolCallId":"toolu_…","success":false,
 "error":{"message":"Permission denied because no interactive user response was available. …","code":"denied"}}}
```

That covers both a `bash` call and an MCP call (`code-central-get_ticket`).
The run carries on, and Copilot exits 0. A Denial is a
`tool.execution_complete` whose `error.code` is `"denied"`, matched to its
`tool.execution_start` by `toolCallId` for the tool name and arguments. Its
rule is the `--allow-tool` syntax: `shell(touch:*)` for a shell command,
`code-central` for a server's tools.

## 3. `/<skill> <ticket>` under `-p`

**Confirmed.** `-p "/greet scratch-6"`, with
`.claude/skills/greet/SKILL.md` in the repository, ran the skill. Copilot
doesn't expand the slash command itself. The model gets the raw text and
calls the `skill` tool with `{"skill":"greet"}`, and its reply used the
argument (`HELLO-SKILL scratch-6`). Copilot loads `.claude/skills` even when
the folder isn't trusted. It also lists the skills of plugins installed per
user under `~/.copilot/installed-plugins`.

## 4. The code-review subagent in the stream

**Confirmed.** Asked to use its code-review agent, the model called the
`task` tool with
`{"agent_type":"code-review","name":…,"prompt":…,"mode":"sync"}`. The stream
then shows these, each carrying the `task` call's `toolCallId`:

- `subagent.started` (`agentName: "code-review"`, `agentType: "code-review"`);
- `subagent.selected` and `subagent.configured`;
- `subagent.completed` (`totalToolCalls`, `totalTokens`, `durationMs`).

The subagent's own tool calls appear as ordinary `tool.execution_*` events.
A skill named `code-review` would show as a `skill` call, as in fact 3. So
review detection can match either `task` with `agent_type: "code-review"`
or `skill` with `skill: "code-review"`.

## 5. Token usage

**The stream has no token counts.** `result.usage` holds only
`premiumRequests`, durations and `codeChanges`. `session.usage_checkpoint`
holds `totalNanoAiu` and `totalPremiumRequests`.

`--usage-output-file <file>` writes the tokens when the run ends
(`usage-output-file.json`). The top level holds `totalPremiumRequestCost`,
`totalNanoAiu`, `totalApiDurationMs` and `tokenDetails` (`input`,
`cache_read`, `cache_write` and `output`, each a `tokenCount`). Below that:

- `modelMetrics.<model>.usage` holds `inputTokens`, `outputTokens`,
  `cacheReadTokens`, `cacheWriteTokens` and `reasoningTokens`.
- `agentMetrics` splits the same figures by agent: `main`, `code-review`
  and so on.

`usage.inputTokens` includes the cache tokens: 107784 = 12 uncached + 72952
read + 34820 written. So Usage's uncached input is `tokenDetails.input`, or
`inputTokens - cacheReadTokens - cacheWriteTokens`.

## 6. Error shapes

Each failure exits 1. Where the stream has a `result`, its `exitCode` is 1
and `premiumRequests` is 0.

- **Login failure (confirmed).** With no token and no `gh`, standard error
  starts `Error: No authentication information found.` A fine-grained
  token that GitHub rejects starts
  `Error: Authentication token found but could not be validated.` followed
  by `(401) … Bad credentials`. Both streams are a single `result` line
  (`login-missing.jsonl`, `login-bad-token.jsonl`). A classic `ghp_` token
  gives `Error: Classic Personal Access Tokens (ghp_) are not supported by
  Copilot.` and an empty stream.
- **Login fallback.** With an empty `COPILOT_HOME` and no token, Copilot
  still logs in through `gh auth token`. Only with no `gh` on `PATH` did it
  fail.
- **Unknown model (confirmed).** The stream has
  `session.error{errorType:"query", message:"Execution failed: Model \"no-such-model\" is not available."}`,
  then `result`. Standard error adds nothing. A real model the account's
  policy disables (`claude-opus-5.5`, `claude-fable-5.1` here) gives the
  identical error, so the Harness can't tell the two apart.
- **Unknown effort (confirmed).** `--reasoning-effort bogus` is a flag
  parse error on standard error,
  `error: invalid value 'bogus' for '--reasoning-effort <level>'`, with the
  possible values listed and an empty stream.
- **Effort the model doesn't support (confirmed).** For example `none` on
  Sonnet: standard error has
  `Error: Reasoning effort "none" is not supported for model "claude-sonnet-5.5".`,
  and the stream has a `session.model_change` and a `result`.
- **Outage (partly confirmed).** With the API unreachable, standard error
  has `Error: Failed to load models`, then the request error and
  `Copilot could not connect to the Copilot API …`. The stream ends with
  `result`. An HTTP 5xx couldn't be produced, so its shape is unconfirmed.

So the Outcome's kind comes from the exit code and `result.exitCode`, then
from `session.error` (a model rejection) or standard error (`Error:` lines
for login, effort and connection).

## 7. SIGINT

**Confirmed.** SIGINT to the `copilot` process during a running `sleep 90`
tool call stopped it within a second. It wrote `abort{reason:"user_initiated"}`,
`assistant.turn_end`, `assistant.idle{aborted:true}` and
`result{exitCode:130}`, then exited 130. The `sleep` child was gone, and the
interrupted call got no `tool.execution_complete`. The Factory's first stop
step, SIGINT, is one Copilot honours. The session can be resumed afterwards
(fact 14).

## 8. MCP: `--additional-mcp-config` and tool names

**Confirmed, though not by replacing the workspace server.** The workspace
`code-central` server never loads, so the added server never clashes with
it:

- **Folder not trusted.** Copilot skips `.mcp.json`. Standard error and a
  `session.warning` say: "Skipped repository hooks (repository settings)
  and workspace MCP servers (.mcp.json) because the folder … is not
  trusted".
- **Folder trusted** (`GITHUB_COPILOT_PROMPT_MODE_WORKSPACE_MCP=true`).
  Copilot reads `.mcp.json`, but `${CODE_CENTRAL_URL:-…}` isn't expanded,
  and nor is a plain `${CODE_CENTRAL_URL}`. Both give
  `Skipping invalid MCP server "code-central": url: Invalid url`.

The server added with `--additional-mcp-config @<file>` connects under the
name `code-central`, and its tools work. That held whether the workspace
copy was skipped or invalid.

**Tool names.** Copilot names an MCP tool `<server>-<tool>`:
`code-central-claim`, `code-central-get_ticket`. Claude Code names it
`mcp__code-central__claim`. So the PreToolUse matcher `init` writes
(`mcp__code-central__claim|mcp__code-central__set_session`) never fires
under Copilot. `code-central hook session-id` also ignores the call,
because `completesInput` looks for the `__claim` and `__set_session`
suffixes. A hook matcher is a regular expression over the whole tool name,
so `code-central-claim|code-central-set_session` matched, as did `*` for
the PostToolUse ping.

**Deferred tools.** MCP tools are deferred behind `tool_search_tool`. In
every run the model searched for them unprompted (for example
`{"pattern":"code-central-(get_ticket|claim)"}`), then called them.
`--allow-tool code-central` allows all of the server's tools.

## 9. Hook output: `updatedInput` or `modifiedArgs`

**Refuted: Copilot doesn't need `modifiedArgs`.** A PreToolUse hook on
`code-central-claim` returned Claude's shape:

```json
{"hookSpecificOutput":{"hookEventName":"PreToolUse","updatedInput":{"ticket":"scratch-3","session_id":"…","working_dir":"…"}}}
```

The claim recorded that `session_id` and `working_dir`. `{"modifiedArgs":…}`
worked as well, and so did the camelCase `preToolUse` event with
`modifiedArgs`. In each case `tool.execution_start` still shows the
original arguments; the service got the changed ones. One output shape
does for both tools.

## 10. Hook stdin

**Confirmed.** For the PascalCase events (`PreToolUse`, `PostToolUse`)
Copilot sends Claude Code's field names (`hook-pre-tool-use.json`):

```json
{"hook_event_name":"PreToolUse","session_id":"aaf9a21e-…","timestamp":"2026-11-30T20:57:12.444Z",
 "cwd":"/tmp/scratch/repo","tool_use_id":"toolu_…","tool_name":"code-central-claim","tool_input":{"ticket":"scratch-2"}}
```

- `PostToolUse` adds `tool_result{result_type, text_result_for_llm}`.
- `session_id` is the Copilot session, the same as `result.sessionId`.
- The camelCase events send `sessionId`, `timestamp` (a number of ms),
  `cwd`, `toolCallId`, `toolName` and `toolArgs`
  (`hook-pre-tool-use-camel.json`).

The hook's environment has `COPILOT_CLI=1`, `COPILOT_HOOK_DEPTH`,
`COPILOT_PROJECT_DIR`, `CLAUDE_PROJECT_DIR` and
`COPILOT_CLI_BINARY_VERSION=1.0.117`, along with everything the `copilot`
process inherited. Copilot doesn't set `CLAUDE_CODE_SESSION_ID`, but an
inherited one passes straight through. A Copilot Turn started from inside a
Claude Code session would hand its hooks the wrong session. So the Harness
must drop `CLAUDE_CODE_SESSION_ID` from the Turn's environment, and the
hook must prefer stdin's `session_id`.

## 11. Repo hooks under `-p`

**Confirmed.** With `GITHUB_COPILOT_PROMPT_MODE_REPO_HOOKS=true`, the hooks
in `.claude/settings.json` run in a folder that isn't trusted. The warning
then names only the workspace MCP servers. Without the variable, the
warning names both and no hook runs.

## 12. `COPILOT_CUSTOM_INSTRUCTIONS_DIRS`

**Confirmed for one layout.** For a folder named in the variable:

| File in the folder | Loaded? | Followed by the model? |
|---|---|---|
| `.github/instructions/<name>.instructions.md` | Yes (`copilot instruction list` shows it as `[external]`) | Yes |
| `AGENTS.md` | Listed only as a "Nested AGENTS.md" | No |
| `.github/copilot-instructions.md` | No | No |

The Harness writes the SystemPrompt to
`<dir>/.github/instructions/<name>.instructions.md`.

## 13. Model IDs for the aliases

**Confirmed from Copilot's model catalogue.** `--log-level all` logs the
catalogue it fetches from the Copilot API. Copilot has no command that
lists models.

| Alias | Copilot model ID | On this account |
|---|---|---|
| `opus` | `claude-opus-5.5` | disabled by policy |
| `sonnet` | `claude-sonnet-5.5` (Copilot's default) | ran |
| `haiku` | `claude-haiku-5.5` | ran, and reported `claude-haiku-5.5` |

The Claude 5.x models accept effort `low`, `medium`, `high`, `xhigh` and
`max`. The flag also accepts `none` and `minimal`. The effort flag is
`--reasoning-effort`, and `--effort` is accepted as an alias. Other IDs in
the catalogue: `claude-sonnet-5` and `claude-haiku-4.5` (no effort levels)
are enabled; `claude-opus-5`, `claude-fable-5`, `claude-fable-5.1` and
`claude-fable-5.2` are disabled here. A disabled model fails as an unknown
one does (fact 6).

## 14. Resume

**Confirmed.** `--resume=<id>` under `-p` continued the SIGINT-stopped
session. The stream opens with `session.resume{eventCount}` instead of
`session.start`, `result.sessionId` is unchanged, and the model remembered
the earlier request. `--session-id` with an ID that already exists also
resumes, with no error. A start doesn't fail if its UUID was used before.
