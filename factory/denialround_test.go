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

// denyAndAnswer starts the Factory, runs id's first Turn to a Round on
// denials, scripts the resume to finish, and gives each Question its
// answer.
func denyAndAnswer(t *testing.T, h *factorytest.Rig, id string, denials []factorytest.Denial, answers ...string) *factorytest.Running {
	t.Helper()
	h.Script(id, factorytest.ResultDenied(denials...))
	r := h.Start()
	tk := h.WantState(id, domain.NeedsAnswer)
	r.WantOutput(id + " turn ended")
	// The resume waits so the state file is read while its Claim is held:
	// the turn's ending wakes a poll that drops it.
	h.Script(id, factorytest.Wait(), factorytest.Finish("Done."), factorytest.Result("success"))
	for i, answer := range answers {
		q := tk.Rounds[0].Questions[i]
		if _, err := h.Human().Answer(context.Background(), h.Project, api.AnswerInput{Ticket: api.Ref(id), Question: q.Number, Text: answer}); err != nil {
			t.Fatal(err)
		}
	}
	r.Poll()
	return r
}

func projectAllows(t *testing.T, h *factorytest.Rig) []string {
	t.Helper()
	p, err := h.Human().GetProject(context.Background(), h.Project)
	if err != nil {
		t.Fatal(err)
	}
	return p.Permissions.Allow
}

func commentSaying(tk api.TicketView, text string) string {
	for _, c := range tk.Comments {
		if strings.Contains(c.Body, text) {
			return c.Body
		}
	}
	return ""
}

func TestARuleAllowedForTheProjectJoinsItsPermissionsAndTheNextClaimsTurns(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Needs npm")
	r := denyAndAnswer(t, h, id,
		[]factorytest.Denial{factorytest.Denied("npm install"), factorytest.Denied("curl https://example.com")},
		"allow for project", "Allow For Project shell(curl:*)")

	resume := h.WantCalls(2)[1]
	wantToolFlags(t, resume, defaultAllowedTools+",Bash(npm install),Bash(curl:*)", "Bash(git push:*)")
	if got := stateAllowed(t, h, resume.Claim); !slices.Equal(got, []string{"shell(npm install)", "shell(curl:*)"}) {
		t.Errorf("the state file allows %q for the Claim", got)
	}
	if !strings.Contains(resume.Prompt, "for every Claim in this Project") {
		t.Errorf("prompt %q: want it to say the rules were allowed for the Project", resume.Prompt)
	}
	if got := projectAllows(t, h); !slices.Equal(got, []string{"write", "read", "shell(git:*)", "shell(npm install)", "shell(curl:*)"}) {
		t.Errorf("the Project allows %q", got)
	}
	h.Continue(id)
	r.Settle()
	h.WantState(id, domain.InReview)

	other := h.ReadyTicket("Other work")
	r.Poll()
	h.WantState(other, domain.InReview)
	wantToolFlags(t, callsFor(h, other)[0], defaultAllowedTools+",Bash(npm install),Bash(curl:*)", "Bash(git push:*)")
}

func TestAnAnswerRuleThatDoesntParseIsntAllowed(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Needs npm")
	r := denyAndAnswer(t, h, id,
		[]factorytest.Denial{factorytest.Denied("npm install"), factorytest.Denied("curl https://example.com")},
		"allow shell(npm", "allow for project bogus(x)")

	resume := h.WantCalls(2)[1]
	wantToolFlags(t, resume, defaultAllowedTools, "Bash(git push:*)")
	if got := stateAllowed(t, h, resume.Claim); len(got) != 0 {
		t.Errorf("the state file allows %q for the Claim", got)
	}
	if strings.Count(resume.Prompt, "not allowed") != 2 {
		t.Errorf("prompt %q: want both rules not allowed", resume.Prompt)
	}
	if got := projectAllows(t, h); len(got) != 3 {
		t.Errorf("the Project allows %q", got)
	}
	h.Continue(id)
	r.Settle()
}

func TestARuleTheProjectCantTakeIsStillAllowedForTheClaimAndSaysSo(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Needs npm")
	h.SetFailing("/allow_permission_rule")
	r := denyAndAnswer(t, h, id, []factorytest.Denial{factorytest.Denied("npm install")}, "allow for project")

	resume := h.WantCalls(2)[1]
	wantToolFlags(t, resume, defaultAllowedTools+",Bash(npm install)", "Bash(git push:*)")
	if got := stateAllowed(t, h, resume.Claim); !slices.Equal(got, []string{"shell(npm install)"}) {
		t.Errorf("the state file allows %q for the Claim", got)
	}
	if got := projectAllows(t, h); slices.Contains(got, "shell(npm install)") {
		t.Errorf("the Project allows %q", got)
	}
	h.Continue(id)
	r.Settle()
	tk := h.WantState(id, domain.InReview)
	if body := commentSaying(tk, "shell(npm install)"); !strings.Contains(body, "Project Options") {
		t.Errorf("comments %+v: want one saying the rule wasn't added to the Project", tk.Comments)
	}
}

func globDenied() factorytest.Denial {
	return factorytest.Denial{Tool: "Glob", ID: "toolu_glob", Input: map[string]any{"pattern": "**/*.go"}}
}

func TestATurnStoppedOnlyByCallsNoRuleCoversIsStuckAndListsThem(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Needs glob")
	h.Script(id, factorytest.ResultDenied(globDenied()))
	r := h.Start()

	tk := h.WantState(id, domain.Failed)
	r.WantOutput(id + " turn ended")
	if len(tk.Rounds) != 0 {
		t.Errorf("a call no rule covers got a Round: %+v", tk.Rounds)
	}
	if body := commentSaying(tk, "Glob"); !strings.Contains(body, "no Permission Rule covers") {
		t.Errorf("comments %+v: want one listing the call no rule covers", tk.Comments)
	}
}

func TestARoundOnDenialsAsksOnlyAboutTheCallsARuleCovers(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Needs glob and npm")
	h.Script(id, factorytest.ResultDenied(globDenied(), factorytest.Denied("npm install")))
	r := h.Start()

	tk := h.WantState(id, domain.NeedsAnswer)
	r.WantOutput(id + " turn ended")
	if qs := tk.Rounds[0].Questions; len(qs) != 1 || !strings.Contains(qs[0].Title, "shell(npm install)") {
		t.Errorf("Questions %+v: want one, on the npm call", qs)
	}
	if body := commentSaying(tk, "Glob"); !strings.Contains(body, "no Permission Rule covers") {
		t.Errorf("comments %+v: want one listing the call no rule covers", tk.Comments)
	}
}
