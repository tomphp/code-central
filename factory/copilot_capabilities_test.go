package factory_test

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/factorytest"
)

// copilotDenied scripts a call copilot denied: id calling tool, a JSON
// object of arguments.
func copilotDenied(id, tool, arguments string) []factorytest.Step {
	return []factorytest.Step{factorytest.CopilotToolCall(id, tool, arguments), factorytest.CopilotDenied(id)}
}

func TestACopilotTurnThatEndsWithDeniedCallsGetsARoundAskingForEachAllowToolRule(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Needs npm")
	steps := copilotDenied("c1", "bash", `{"command":"npm install"}`)
	steps = append(steps, factorytest.CopilotMCPToolCall("c2", "github", "create_issue", `{"title":"Broken"}`), factorytest.CopilotDenied("c2"))
	steps = append(steps, copilotDenied("c3", "bash", `{"command":"npm install"}`)...)
	h.Script(id, append(steps, factorytest.CopilotSay("I couldn't install."), factorytest.CopilotResult(0))...)
	r := h.Start("--harness", "copilot")

	tk := h.WantState(id, domain.NeedsAnswer)
	r.WantOutput(id + " turn ended")
	if len(tk.Rounds) != 1 {
		t.Fatalf("%d Rounds, want 1", len(tk.Rounds))
	}
	qs := tk.Rounds[0].Questions
	if len(qs) != 2 {
		t.Fatalf("%d Questions, want one per distinct denied call: %+v", len(qs), qs)
	}
	for i, rule := range []string{"shell(npm:*)", "mcp(github)"} {
		q := qs[i]
		if !strings.Contains(q.Title, rule) || !strings.Contains(q.Body, "allow `"+rule+"`") || !strings.Contains(q.Body, "Copilot CLI denied this call") {
			t.Errorf("Question %d = %q / %q; want it to offer the rule %s", i+1, q.Title, q.Body, rule)
		}
	}
	if len(tk.FailureReports) != 0 {
		t.Errorf("a turn stopped by denials isn't a failure: %+v", tk.FailureReports)
	}
}

func TestWhatTheHumanAllowsUnderCopilotIsPassedWithAllowToolOnResume(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Needs npm")
	steps := append(copilotDenied("c1", "bash", `{"command":"npm install"}`), copilotDenied("c2", "bash", `{"command":"curl https://example.com"}`)...)
	h.Script(id, append(steps, factorytest.CopilotResult(0))...)
	r := h.Start("--harness", "copilot")
	tk := h.WantState(id, domain.NeedsAnswer)
	r.WantOutput(id + " turn ended")

	// The resume waits so the state file is read while its Claim is held:
	// the turn's ending wakes a poll that drops it.
	h.Script(id, factorytest.Wait(), factorytest.Finish("Installed."), factorytest.CopilotResult(0))
	for i, answer := range []string{"allow", "allow shell(curl)"} {
		q := tk.Rounds[0].Questions[i]
		if _, err := h.Human().Answer(context.Background(), h.Project, api.AnswerInput{Ticket: api.Ref(id), Question: q.Number, Text: answer}); err != nil {
			t.Fatal(err)
		}
	}
	r.Poll()

	resume := h.WantCalls(2)[1]
	if got := resume.Values("--allow-tool"); !slices.Equal(got, []string{"code-central", "write", "read", "shell(git:*)", "shell(npm:*)", "shell(curl)"}) {
		t.Errorf("--allow-tool %q, want Code Central's tools, the Project's, the allowed call and the allowed rule", got)
	}
	if got := stateAllowed(t, h, resume.Claim); !slices.Equal(got, []string{"shell(npm:*)", "shell(curl)"}) {
		t.Errorf("the state file allows %q for the Claim", got)
	}
	h.Continue(id)
	r.Settle()
	h.WantState(id, domain.InReview)
}

func TestDeniedCallsOnACopilotTurnThatFinishedAreListedInAComment(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Mostly done")
	steps := append(copilotDenied("c1", "bash", `{"command":"golangci-lint run"}`), copilotDenied("c2", "bash", `{"command":"golangci-lint run"}`)...)
	h.Script(id, append(steps, factorytest.Finish("Done, but I couldn't run the linter."), factorytest.CopilotResult(0))...)
	r := h.Start("--harness", "copilot")
	tk := h.WantState(id, domain.InReview)
	r.WantOutput(id + " turn ended")

	var body string
	for _, c := range tk.Comments {
		if strings.Contains(c.Body, "denied") {
			body = c.Body
		}
	}
	if strings.Count(body, "`shell(golangci-lint:*)`") != 1 {
		t.Errorf("comment %q: want the denied call listed once", body)
	}
	if len(tk.Rounds) != 0 {
		t.Errorf("a finished turn's denials got a Round: %+v", tk.Rounds)
	}
}

func TestACopilotTurnWithAFailedCallButNoDenialIsStuckNotARound(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Tests fail")
	h.Script(id,
		factorytest.CopilotToolCall("c1", "bash", `{"command":"npm test"}`),
		factorytest.CopilotToolResult("c1", "1 failing", false),
		factorytest.CopilotResult(0))
	r := h.Start("--harness", "copilot")

	tk := h.WantState(id, domain.Failed)
	r.WantOutput(id + " turn ended")
	if len(tk.Rounds) != 0 {
		t.Errorf("a failed call got a Round: %+v", tk.Rounds)
	}
}

func TestACopilotImplementationFinishWithCodeChangesAndNoCodeReviewGetsAComment(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t)
	id := h.ReadyTicket("No review")
	h.Script(id, append(commitFile("main.go"), finishWithBranch("Done."), factorytest.CopilotResult(0))...)
	h.Start("--harness", "copilot")
	tk := h.WantState(id, domain.InReview)
	if !reviewSkippedComment(tk) {
		t.Errorf("no comment says the review was skipped: %+v", tk.Comments)
	}
}

func TestACopilotImplementationFinishThatRanCodeReviewGetsNoComment(t *testing.T) {
	t.Parallel()
	for name, call := range map[string]factorytest.Step{
		"the code-review agent": factorytest.CopilotToolCall("c1", "task", `{"name":"review","agent_type":"code-review","prompt":"Review the diff","mode":"sync"}`),
		"the code-review skill": factorytest.CopilotToolCall("c1", "skill", `{"skill":"code-review"}`),
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			h := factorytest.New(t)
			id := h.ReadyTicket("Reviewed")
			ran := factorytest.CopilotToolResult("c1", "No findings.", true)
			h.Script(id, append(commitFile("main.go"), call, ran, finishWithBranch("Done."), factorytest.CopilotResult(0))...)
			h.Start("--harness", "copilot")
			tk := h.WantState(id, domain.InReview)
			if reviewSkippedComment(tk) {
				t.Errorf("a reviewed finish got a comment: %+v", tk.Comments)
			}
		})
	}
}
