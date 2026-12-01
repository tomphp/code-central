package ci_test

import (
	"slices"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
)

// pushedInBoth is Ticket 2, Accepted, with aaa pushed in web at minute 1
// and then bbb in acme, the Home, at minute 2.
func pushedInBoth() domain.Ticket {
	return accepted(2, push("web", "aaa", 1), push("", "bbb", 2))
}

func names(a *ci.TicketAnswers) (out []string) {
	for _, rc := range a.Repositories {
		out = append(out, rc.Name)
	}
	return out
}

func TestATicketsRepositoriesAreTheWatchedOnesItPushedInInLandingOrder(t *testing.T) {
	notTracked := watched("web", gate)
	notTracked.Tracked = false
	cases := []struct {
		name  string
		repos []ci.Repository
		want  []string
	}{
		{name: "landing order, not push order", repos: []ci.Repository{watched("acme", gate), watched("web", gate)}, want: []string{"acme", "web"}},
		{name: "one it never pushed in", repos: []ci.Repository{watched("api", gate), watched("web", gate)}, want: []string{"web"}},
		{name: "one CI Tracking doesn't watch", repos: []ci.Repository{watched("acme", gate), notTracked}, want: []string{"acme"}},
		{name: "a Pull Request one without CI Tracking", repos: []ci.Repository{watched("acme", untracked), watched("web", gate)}, want: []string{"web"}},
		{name: "none watched", repos: []ci.Repository{notTracked}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			a := ci.Derive(facts(5, c.repos...)).Ticket(pushedInBoth())
			if got := names(a); !slices.Equal(got, c.want) {
				t.Fatalf("repositories %v, want %v", got, c.want)
			}
			if len(c.want) == 0 && a.Result != "" {
				t.Fatalf("result %q, want none", a.Result)
			}
		})
	}
}

func TestACombinedResultIsRunningThenFailedThenCancelledThenPassed(t *testing.T) {
	cases := []struct {
		web, home domain.CIConclusion
		want      api.CIResult
	}{
		{running, domain.CIFailure, api.CIRunning},
		{domain.CISuccess, running, api.CIRunning},
		{domain.CICancelled, domain.CIFailure, api.CIFailed},
		{domain.CISuccess, domain.CICancelled, api.CICancelled},
		{domain.CISuccess, domain.CISuccess, api.CIPassed},
	}
	for _, c := range cases {
		f := facts(5, watched("acme", branch), watched("web", branch))
		f.Runs = []domain.CIRun{in("web", run(1, "aaa", c.web, 3)), run(2, "bbb", c.home, 3)}
		if got := ci.Derive(f).Ticket(pushedInBoth()).Result; got != c.want {
			t.Fatalf("web %q, home %q: result %q, want %q", c.web, c.home, got, c.want)
		}
	}
}

func TestACombinedFailureIsSinceTheEarliestAndCancelledOnlyWithoutOne(t *testing.T) {
	cases := []struct {
		name              string
		web, home         domain.CIConclusion
		failed, cancelled bool
		since             int
	}{
		{name: "failed in both", web: domain.CIFailure, home: domain.CIFailure, failed: true, since: 3},
		{name: "cancelled in both", web: domain.CICancelled, home: domain.CICancelled, cancelled: true, since: 3},
		{name: "a later failure beats an earlier cancel", web: domain.CICancelled, home: domain.CIFailure, failed: true, since: 4},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := facts(5, watched("acme", gate), watched("web", gate))
			f.Runs = []domain.CIRun{in("web", run(1, "aaa", c.web, 3)), run(2, "bbb", c.home, 4)}
			a := ci.Derive(f).Ticket(pushedInBoth())
			if a.Failed != c.failed || a.Cancelled != c.cancelled || !a.Since.Equal(at(c.since)) {
				t.Fatalf("failed %v, cancelled %v, since %v; want %v, %v, %v", a.Failed, a.Cancelled, a.Since, c.failed, c.cancelled, at(c.since))
			}
		})
	}
}

func TestAPartlyLandedTicketWaitsAndFailsOnlyWhereItHasNotLanded(t *testing.T) {
	tk := pushedInBoth()
	tk.Repositories = []domain.ChangedRepository{{Name: "web", Landed: &domain.Landed{}}, {Name: "acme"}}
	f := facts(5, watched("acme", gate), watched("web", gate))
	f.Runs = []domain.CIRun{in("web", run(1, "aaa", domain.CIFailure, 3))}
	a := ci.Derive(f).Ticket(tk)
	if a.Result != api.CIRunning || a.Failed || !a.Waiting || a.In("web").Result != api.CIFailed || a.In("web").Waiting {
		t.Fatalf("result %q, failed %v, waiting %v; want running and waiting on acme alone, web's failure landed", a.Result, a.Failed, a.Waiting)
	}
}

func TestTheEarliestPushedCIUnavailableRepositoryIsTheTickets(t *testing.T) {
	f := facts(30, watched("acme", gate), watched("web", gate))
	a := ci.Derive(f).Ticket(pushedInBoth())
	if a.Unavailable == nil || a.Unavailable.Commit != "aaa" || a.Unavailable.Cause != api.CINoRuns {
		t.Fatalf("unavailable %+v, want web's aaa, pushed first, with no runs", a.Unavailable)
	}
}
