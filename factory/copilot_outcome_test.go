package factory_test

import (
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory"
	"github.com/tomoram/code-central/factory/factorytest"
)

const (
	copilotNoAuth      = "Error: No authentication information found."
	copilotNoModels    = "Error: Failed to load models"
	copilotUnreachable = "Copilot could not connect to the Copilot API to retrieve the list of available models."
	copilotBadEffort   = `Error: Reasoning effort "xhigh" is not supported for model "gpt-5-mini".`
	copilotNoModel     = `Execution failed: Model "no-such-model" is not available.`
)

func failedCopilotRun(steps ...factorytest.Step) []factorytest.Step {
	return append(steps, factorytest.CopilotResult(1), factorytest.Exit(1))
}

func TestACopilotTurnThatFailsBecomesAFailureReport(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Too big")
	h.Script(id, failedCopilotRun(factorytest.CopilotSay("I ran out of road."))...)
	h.Start("--harness", "copilot")

	wantFailureReport(t, h, id, []string{"exit 1"}, nil)
}

func TestACopilotOutagePausesClaimingAndKeepsTheClaim(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	h.Backoff = time.Minute
	cut := h.ReadyTicket("Cut off")
	h.Script(cut, failedCopilotRun(factorytest.CopilotStderr(copilotNoModels), factorytest.CopilotStderr(copilotUnreachable))...)
	r := h.Start("--harness", "copilot")
	r.WantOutput(cut + " turn ended")

	next := h.ReadyTicket("Next")
	r.Poll()

	if s := h.Ticket(next).State; s != domain.Ready || len(h.Calls()) != 1 {
		t.Errorf("%s is %s after %d runs; want nothing claimed during an outage", next, s, len(h.Calls()))
	}
	if tk := h.Ticket(cut); tk.State != domain.InProgress || len(tk.FailureReports) != 0 {
		t.Errorf("%s is %s with %d Failure Reports; a cut-off turn is never failed", cut, tk.State, len(tk.FailureReports))
	}
	r.WantOutput("waiting on connection_error")
}

func TestACopilotLoginFailureStopsTheFactoryAndKeepsTheClaim(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Logged out")
	h.Script(id, failedCopilotRun(factorytest.CopilotStderr(copilotNoAuth))...)
	r := h.Start("--harness", "copilot")

	if code := r.Exited(); code != factory.ExitHumanNeeded {
		t.Errorf("exit code %d; want the human-needed %d", code, factory.ExitHumanNeeded)
	}
	for _, want := range []string{"authentication_failed", "log in", "COPILOT_GITHUB_TOKEN"} {
		if !strings.Contains(r.Stderr(), want) {
			t.Errorf("stderr %q: want it to say %q", r.Stderr(), want)
		}
	}
	if strings.Contains(r.Stderr(), "claude /login") {
		t.Errorf("stderr %q: it names claude's login for a copilot Factory", r.Stderr())
	}
	if tk := h.Ticket(id); tk.State != domain.InProgress || len(tk.FailureReports) != 0 {
		t.Errorf("%s is %s with %d Failure Reports; want its Claim kept", id, tk.State, len(tk.FailureReports))
	}
}

func TestAModelCopilotRejectsFailsTheClaimNamingWhereItWasSet(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Rejected")
	setTags(t, h, id, map[string]string{"model": "no-such-model"})
	h.Script(id, failedCopilotRun(factorytest.CopilotSessionError("query", copilotNoModel))...)
	r := h.Start("--harness", "copilot")

	wantFailureReport(t, h, id, []string{"copilot rejected the model `no-such-model`", "the Ticket's `model` Tag", "model_not_found"}, []string{"Tag"})

	if why := h.Ticket(id).FailureReports[0].Why; !strings.Contains(why, copilotNoModel) {
		t.Errorf("why %q: want copilot's own words", why)
	}
	h.ReadyTicket("Next")
	r.Poll()
	if strings.Contains(r.Stdout(), "paused") {
		t.Errorf("output %q: a rejected model is no outage", r.Stdout())
	}
}

func TestAnEffortCopilotRejectsFailsTheClaimNamingWhereItWasSet(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Too lazy")
	setTags(t, h, id, map[string]string{"effort": "xhigh"})
	h.Script(id, failedCopilotRun(factorytest.CopilotStderr(copilotBadEffort))...)
	h.Start("--harness", "copilot")

	wantFailureReport(t, h, id, []string{"copilot rejected the effort `xhigh`", "the Ticket's `effort` Tag"}, []string{"Tag"})

	if why := h.Ticket(id).FailureReports[0].Why; !strings.Contains(why, copilotBadEffort) {
		t.Errorf("why %q: want copilot's own words", why)
	}
}

func TestACopilotTurnsTokensArePostedAsUsageAndTheFactoryShowsNoPlanLimits(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Work")
	h.Script(id,
		factorytest.CopilotUsageFile(map[string]map[string]factorytest.CopilotTokens{
			"main":        {"claude-sonnet-5.5": {Input: 6, CacheRead: 100, CacheWrite: 20, Output: 30}},
			"code-review": {"claude-sonnet-5.5": {Input: 4, Output: 8}},
		}),
		factorytest.Finish("Done."), factorytest.CopilotResult(0))
	r := h.Start("--harness", "copilot")
	h.WantState(id, domain.InReview)
	session := h.Ticket(id).Claims[0].SessionID

	u := wantUsage(t, h, r, 2)

	wantUsageSessions(t, u, session, []usageSession{
		{Ticket: id, Kind: "implementation", Claim: 1, Peak: 126, Responses: 1, Models: []string{"claude-sonnet-5.5"}},
		{Ticket: id, Agent: "code-review", Kind: "review", Claim: 1, Peak: 4, Responses: 1, Models: []string{"claude-sonnet-5.5"}},
	})
	if pl := planLimits(t, h, r); pl != nil {
		t.Errorf("Plan Limits %+v while the Factory runs copilot, want none", pl)
	}
}
