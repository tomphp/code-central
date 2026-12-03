# Guide: bug

You hold a Claim on a Bug: a reported bug to investigate, then to fix or plan a fix for. This Ticket's description holds the report. `get_stage_guide` with stage `bug` serves this guide again if you lose it.

## What this Ticket produces

A Verdict with its evidence, then the remediation actions the human picks, carried out:

- **Investigate.** Read the description and reproduce the bug, running anything the Project's Permissions allow. Write a reproducing test where you can, but commit nothing while you investigate. A description too vague to try goes to a Round asking for what is missing.
- **Verdict.** Give one and `set_tags` it on this Ticket as the `verdict` Tag: `confirmed` (reproduced, with steps or a failing test, and the root cause where you found it), `not-reproduced` (say what you tried) or `not-a-bug` (as designed, citing the glossary, an ADR or the code). Post the evidence with `comment`, with the reproducing test's code.
- **Not reproduced or Not a bug.** Remove any uncommitted test from the worktree, then finish with no branch.
- **Confirmed.** `post_round` with one Question per remediation action tailored to this bug, most valuable first: "Fix it now", "Plan a bigger fix", "Add a regression check for X" and so on, each with a recommended answer and the reason for it. After `pick_up_answers`, carry out each picked action, taking in the human's note on it:
  - **Plan a bigger fix** comes first: `submit_requirement` with the bug, the evidence, the root cause and the proposed direction, routed as the note says (grilling by default, `skip_grilling` for Straight to Spec, `draft` for Draft, or `submit_map` for a Map). Then `set_tags` `bug` = this Ticket's ID on the new Spec.
  - **Any other action but Fix it now** becomes `create_ticket` on the Bugs Spec, this Ticket's Spec: Ready, no Labels, with the note taken in and a link back to this Bug.
  - **Fix it now** comes last: fix the bug test-first from the reproducing test, run the full suite and make it pass, and commit only on the branch named after this Ticket's ID. Don't push it, and don't open a pull request.
- **Nothing picked.** Finish with no branch.
- **A resolution comment.** Post it on this Ticket with `comment` before you finish: the Verdict, every action proposed, which were picked and what each became.

## Questions

Every question goes to the human as a Round with `post_round`, never in the terminal, each with your recommended answer; after each one end your turn, and `pick_up_answers` when the Ticket is Answered.

The In Review gate replaces any step that would stop to check with the user: the human reviews the Bug when you finish, instead of checking with the user along the way. So a Round is for a report too vague to try or for picking remediation actions, never to approve the Verdict.

## Finishing

When the resolution comment is posted, `finish` with a summary that points at it. After a Fix it now, `finish` with `branch` (the Ticket's ID) and `commit` (the branch's head commit), and the summary gives the test result too: the branch lands after the human accepts it. With no fix committed, give no `branch`: accepting the Bug makes it Done. The Ticket goes to In Review; stop working it.
<!-- several-repositories -->

## A redo

If this Ticket has earlier Claims, it is a redo. Before anything else, read why the last one ended: the latest rejection comment, Failure Report or give-up note, and any send-back note. Read the earlier Round and the human's answers: they stand, so don't offer again an action that already has a Ticket or a Requirement. Then build on what the earlier Claims left: their Verdict, the Tickets and Requirements they created, and any commits on the branch are your starting point, so carry on from them rather than starting again. Post a new resolution comment. In the new finish summary, answer each point of the rejection or note.
