package core

import (
	"slices"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// ciOf is p's CI derived at now from tickets, its Tickets' heads as r
// stores them, or those of them the read needs, with its CI Runs, read only while some Repository has CI
// results, and what its CI Watcher watches. Each read builds its own and
// never keeps it past the store read.
func (c *Core) ciOf(r store.Reader, p domain.Project, tickets []domain.Ticket) *ci.Derivation {
	now := c.now()
	policies := landingPolicies(p)
	watcher := c.watchers.view(watcherKey{api.WatcherCI, p.Key}, now)
	f := ci.Facts{Project: p, Now: now, Tickets: tickets, Default: policies.Default()}
	for _, repo := range repositoriesView(p) {
		f.Repositories = append(f.Repositories, ci.Repository{Name: repo.Name, Policy: policies.In(repo.Name), Tracked: watchesCI(p, repo.Name),
			Watched: watcherWatches(watcher, repo.Name), Message: watcherMessageFor(watcher, repo.Name), LocalOnly: repo.LocalOnly})
	}
	if slices.ContainsFunc(f.Repositories, ci.Repository.HasCIResults) {
		f.Runs = r.CIRuns(p.Key)
	}
	return ci.Derive(f)
}

// allTickets are p's Tickets' heads as r stores them, in number order.
func allTickets(r store.Reader, p domain.Project) []domain.Ticket {
	return r.FindTickets(p.Key, store.TicketFilter{})
}

// ticketCIView is t's CI as its view shows it, from a, its answers in p
// whose Key is key: its latest pushed commit in the Home Repository, its
// combined CI result, the commit the Home Repository's comes from, and
// its runs in each Repository, latest pushed commit's first.
func ticketCIView(key string, a *ci.TicketAnswers) (*api.PushedCommitView, api.CIResult, string, []api.CIRunView) {
	if len(a.Repositories) == 0 {
		return nil, "", "", nil
	}
	var runs []api.CIRunView
	for _, rc := range a.Repositories {
		for _, run := range rc.RunsLatestFirst() {
			runs = append(runs, ciRunView(key, run))
		}
	}
	var pushed *api.PushedCommitView
	var commit string
	if home := a.In(key); home != nil {
		pushed, commit = &api.PushedCommitView{Commit: home.Latest.Commit, Pushed: home.Latest.Pushed}, home.Commit
	}
	return pushed, a.Result, commit, runs
}
