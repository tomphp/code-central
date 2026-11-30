# A Claim's session belongs to the Harness that started it, and another Harness treats it as lost

A Factory runs one Harness, chosen when it starts ([ADR 0077](0077-the-factory-runs-one-harness-chosen-when-it-starts-behind-an-interface.md)). It keeps each Claim's session ID in its state file and resumes that session after a Round or a restart. Restarted with another `--harness`, it would hand Copilot CLI a Claude Code session ID, or the other way round. The tools' sessions are separate stores in separate formats, so neither can resume the other's.

## Decision

- **The state file records the Harness.** Each claim in it records the Harness (`Name()`) that started its session. An empty value reads as `claude`, so state files written before this change stay valid.
- **A session from another Harness is lost.** On a start or a resume, a Claim whose recorded Harness isn't the Factory's has lost its session. Its next Turn starts a new session under the current Harness, with the Claim's first-Turn briefing. The Turn records the new session through `set_session`, with a new Resume Command, and the state file records the current Harness.
- **Chat follows the same rule.** A Conversation whose session another Harness started starts afresh.

## Considered Options

- **Block the Factory until the old Harness returns.** Rejected: a Claim would wait on a restart that may never come, while the Factory that holds it sits idle.
- **Strand the Claim**, leaving it to the human to give up or cancel. Rejected: the work would stop for no reason the human can act on, and the Claim already holds everything a new session needs to carry on.

## Consequences

- Switching Harness costs each held Claim its session's history, but not its work. The branch, the Ticket's comments and the Rounds' answers are all kept, and the new session gets the first-Turn briefing.
- The Resume Command on the Claim always names the Harness that holds the session now.
- Nothing translates a session from one tool to another. A Harness that could resume another's session would still be treated as having lost it.
