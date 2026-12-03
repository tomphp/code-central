# A Bug investigates and may fix in one Ticket, and lands only when it fixes

A Retro and a Prototype never land, while an implementation Ticket always does. A **Bug** (`submit_bug`, **+ New ▾**) is neither: it first investigates a reported bug and reaches a Verdict, and only when the Verdict is Confirmed and the human picks "Fix it now" does it produce code. Like a Small Change it opens one Ready Ticket on a Long-lived Spec of its own, the **Bugs Spec**, created on first use and found by the number the Project stores ([ADR 0035](0035-a-small-change-opens-one-ready-ticket-on-a-long-lived-small-changes-spec.md)). The Ticket carries the reserved `bug` Label, which chooses the `bug` Stage Guide.

## Decision

The Bug carries on as its own fix, in the same Claim and session, when the human picks "Fix it now" from the Round of Remediation actions. It works in the Ticket's own worktree on the branch named after the Ticket, commits nothing while it investigates, and commits the fix test-first from its reproducing test. Whether it lands then depends only on how it finishes: with a branch, the Ticket goes to Accepted and lands on its own, outside Land per Spec because the Bugs Spec is Long-lived; with no branch, which is every other outcome, accepting it makes it Done. No operation changes: finish, accept and land already decide by whether the finish names a branch.

## Considered Options

- **A separate fix Ticket.** Rejected: the fix would start in a new session without the investigation's context, the reproduction, the root cause and the human's notes on the Round, and the agent would have to rediscover them or be handed them in a description.
- **A Bug that always lands.** Rejected: a Not reproduced or Not a bug Verdict has nothing to land.

## Consequences

A Bug that finishes without a branch leaves a local branch at the base's tip and a clean worktree, which the existing sweep removes once the Bug is Done. Other picked actions become Ready Tickets on the Bugs Spec, and "Plan a bigger fix" submits a Requirement tagged back to the Bug with a `bug` Tag.
