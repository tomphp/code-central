# Stage Guide: implementation

You hold a Claim on an implementation Ticket. Its description holds the acceptance criteria, and its Spec holds the decisions behind them. If it doesn't quote them, `get_spec` with `parts: ["outline"]` lists headings with sizes: fetch only the `sections` you need, never the whole Spec. Read files in ranges. `get_stage_guide` with stage `implementation` re-serves this.

## What this Ticket produces

Working, tested code that meets the acceptance criteria, committed on a branch named after the Ticket's ID (for example `acme-12`). The branch is cut from the base or, under Land per Spec, from its Spec's branch, and it lands in the base after the human accepts it: at once under Merge, or together with the rest of its Spec once the whole Spec is accepted.

- Work test-first at the seams the Spec's Testing Decisions name.
<!-- subagent-exploration -->
- Run the full suite and make it pass.
- Then run the `mattpocock-skills:code-review` skill on the branch's diff since its cut point, `git merge-base HEAD <Spec Branch>` under Land per Spec (the base lacks sibling Tickets; Spec and Standards; the Standards reviewer reads `CODING_STANDARDS.md`, which points at `GLOSSARY.md` and the ADRs), and fix what you find. Reading the diff yourself isn't it. Reviewers return only short findings (file, line, fix). Don't `finish` without it, unless the change is docs-only.
- Commit only on the branch named after the Ticket's ID. Don't push it, and don't open a pull request: the branch lands in the base after the human accepts it.

If the latest comment is a merge conflict, merge the base into the branch first and resolve it (rebase if it says so), then run the full suite again before anything else. The comment names the base commit and the conflicting files.

## Questions

Every question goes to the human as a Round with `post_round`, never in the terminal, each with your recommended answer; after each one end your turn, and `pick_up_answers` when the Ticket is Answered.

The In Review gate replaces any step that would stop to check with the user: the human reviews the work when you finish, instead of checking with the user along the way. So a Round is for a real open question only, such as a decision the Spec doesn't make.

## Finishing

`finish` with `branch` (the Ticket's ID) and `commit` (the branch's head commit). The summary gives the branch and commit, the acceptance criteria met, the test result, the `mattpocock-skills:code-review` outcome (what its Standards and Spec reviews each found and what you fixed, or why you skipped it, as for a docs-only change) and what to check. The Ticket goes to In Review; stop working it.
<!-- several-repositories -->

## A redo

If this Ticket has earlier Claims, it is a redo. Before anything else, read why the last one ended: the latest rejection comment, Failure Report or give-up note, and any send-back note. Then build on what the earlier Claims left: their commits on the branch are your starting point, so carry on from them rather than starting again. In the new finish summary, answer each point of the rejection or note.
