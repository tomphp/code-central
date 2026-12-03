package factory_test

import (
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"

	"github.com/tomoram/code-central/factory/factorytest"
)

func TestABugStartsDiagnosingBugsInItsOwnWorktreeOnItsOwnBranch(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.LabelledTicket(domain.BugLabel, "Saving loses the title")
	h.Script(id, factorytest.Finish("Not reproduced: see the resolution comment."), factorytest.Result("success"))
	mainTip := h.Tip("main")

	h.Start()
	h.WantState(id, domain.InReview)

	c := h.Calls()[0]
	if want := "/diagnosing-bugs " + id; c.Prompt != want {
		t.Errorf("prompt %q, want %q", c.Prompt, want)
	}
	for _, want := range []string{
		"Ticket: " + id + "\nClaim: " + c.Claim + "\n",
		"The Factory has already claimed this Ticket for you: Claim " + c.Claim + " is yours",
		"in this Ticket's own worktree on branch " + id + ".",
		"Commit nothing while you investigate.",
		"Only after the human picks \"Fix it now\", commit the fix on this branch only, with no push and no PR.",
		"`finish` with `branch` and `commit` only when you have committed a fix, and with no branch otherwise.",
		"The Stage Guide for bug follows: what this Ticket must produce and how to finish it.\n\n" + guide(t, h, domain.BugLabel),
	} {
		if !strings.Contains(c.SystemPrompt, want) {
			t.Errorf("system prompt %q doesn't say %q", c.SystemPrompt, want)
		}
	}
	if strings.Contains(c.SystemPrompt, guide(t, h, api.ImplementationStage)) {
		t.Errorf("system prompt %q runs it as implementation", c.SystemPrompt)
	}
	if c.Dir != h.Worktree(id) {
		t.Errorf("claude ran in %s, want the worktree %s", c.Dir, h.Worktree(id))
	}
	if head := h.BranchIn(h.Worktree(id)); head != id {
		t.Errorf("the Bug's worktree is on %q, want branch %s", head, id)
	}
	if got := h.Tip(id); got != mainTip {
		t.Errorf("%s is at %s, want main's tip %s", id, got, mainTip)
	}
}

func TestABugsFixIsCommittedOnItsOwnBranchAndFinishedWithIt(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.LabelledTicket(domain.BugLabel, "Saving loses the title")
	h.Script(id,
		factorytest.WriteFile("save.go", "package save\n"),
		factorytest.Git("add", "save.go"),
		factorytest.Git("commit", "-q", "-m", "Keep the title on save"),
		factorytest.CLI("finish", "{{ticket}}", "--claim", "{{claim}}", "--summary", "Fixed it now.", "--branch", "{{ticket}}", "--commit", "{{head}}"),
		factorytest.Result("success"))
	mainTip := h.Tip("main")

	h.Start()
	h.WantState(id, domain.InReview)

	fix := h.Tip(id)
	if got := strings.Join(h.Parents(fix), " "); got != mainTip {
		t.Errorf("the fix %s was made on %s, want main's tip %s", fix, got, mainTip)
	}
	if tk := h.Ticket(id); tk.Branch != id || tk.Commit != fix {
		t.Errorf("the Bug finished with branch %q at %q, want %s at %s", tk.Branch, tk.Commit, id, fix)
	}
}

func TestABugsFixSentBackForAConflictIsClaimedWithAnInlinePrompt(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.LabelledTicket(domain.BugLabel, "Saving loses the title")
	h.Finished(id, id, h.CommitOn(id, "README", "theirs\n"))
	h.Accept(id)
	h.CommitOn("main", "README", "ours\n")

	h.Script(id, factorytest.Wait())
	h.Start()

	requireConflictClaim(t, callFor(t, h, id), "README")
}
