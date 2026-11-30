package core

import (
	"context"
	"slices"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// The CI Watcher's own operations (Spec code-central-247): get_ci_watch,
// the one read it polls, and report_ci_watcher_status. It writes as an
// ordinary agent client; there is no CI Watcher Actor. Its status is
// kept with every kind of Watcher's, in watcher.go.

// ciReruns is every Re-run request in the Repository name waiting at now,
// by Ticket, then run, once per run: Tickets sharing a pushed commit
// share its request, so the CI Watcher asks for each run once
// (code-central-432). A Cancelled Ticket's are left out.
func ciReruns(d *ci.Derivation, key string, tickets []domain.Ticket, name string) []api.CIRerun {
	out := []api.CIRerun{}
	for _, t := range tickets {
		if t.State == domain.Cancelled {
			continue
		}
		rc := d.Ticket(t).In(name)
		if rc == nil {
			continue
		}
		commit := rc.Latest.Commit
		for _, a := range rc.Reruns {
			if slices.ContainsFunc(out, func(x api.CIRerun) bool { return x.Commit == commit && x.ID == a.ID && x.Attempt == a.Attempt }) {
				continue
			}
			out = append(out, api.CIRerun{Ticket: domain.DisplayID(key, t.Number), Commit: commit, ID: a.ID, Attempt: a.Attempt, Requested: d.Response(rc.Record, commit).Rerun})
		}
	}
	return out
}

// GetCIWatch is the CI Watcher's get_ci_watch. With CI Tracking off,
// nothing waits and nothing is re-run.
func (c *Core) GetCIWatch(_ context.Context, key string) (api.CIWatch, error) {
	var out api.CIWatch
	err := c.store.View(func(r store.Reader) error {
		p, ok := r.Project(key)
		if !ok {
			return api.UnknownProjectError(key)
		}
		v := ciView(p, api.WatcherView{})
		home, _ := ciEntryOf(p, key)
		out = api.CIWatch{Project: key, Tracking: v.Tracking, NotWatched: home.NotWatched, Provider: providerOrDefault(home.Provider), Repository: home.Repository, ProjectURL: home.ProjectURL, PATEnv: v.PATEnv,
			IgnoredWorkflows: v.IgnoredWorkflows, Rules: []api.CIWatchRule{}, GHPath: r.Options().GHPath,
			Waiting: []api.CIWaitingCommit{}, Reruns: []api.CIRerun{}, Repositories: []api.CIWatchRepository{}, Pushed: []api.CITicketCommit{}, Landed: []api.CITicketCommit{}}
		last := ciRulesLastRuns(r.CIRuns(key))
		for i, rule := range v.Rules {
			w := api.CIWatchRule{CIRuleView: rule}
			if at, ok := last[p.CI.Rules[i].Spec]; ok {
				w.LastRun = &at
			}
			out.Rules = append(out.Rules, w)
		}
		runs := landingPolicies(p).RunsCIWatcher()
		var derived *ci.Derivation
		var tickets []domain.Ticket
		if runs {
			tickets = allTickets(r, p)
			derived = c.ciOf(r, p, tickets)
			out.Waiting, out.Reruns = ciWaiting(derived, key, tickets, key), ciReruns(derived, key, tickets, key)
			out.Pushed, out.Landed = ciTicketCommits(r, key)
		}
		for _, t := range ciTargets(p) {
			if t.name == key {
				continue
			}
			w := api.CIWatchRepository{Name: t.name, Provider: t.provider, Repository: t.repository, ProjectURL: t.projectURL,
				Waiting: []api.CIWaitingCommit{}, Reruns: []api.CIRerun{}}
			if runs {
				w.Waiting, w.Reruns = ciWaiting(derived, key, tickets, t.name), ciReruns(derived, key, tickets, t.name)
			}
			out.Repositories = append(out.Repositories, w)
		}
		return nil
	})
	return out, err
}

// ciRulesLastRuns is when the latest finished run tracked against each
// CI Rule finished, by the number of the rule's Spec.
func ciRulesLastRuns(runs []domain.CIRun) map[int]time.Time {
	last := map[int]time.Time{}
	for _, run := range runs {
		if run.Rule != 0 && run.Finished.After(last[run.Rule]) {
			last[run.Rule] = run.Finished
		}
	}
	return last
}

// ciTicketCommits is every commit pushed for a Ticket, and every commit a
// Ticket landed at, each in its Repository, in Ticket order.
func ciTicketCommits(r store.Reader, key string) (pushed, landed []api.CITicketCommit) {
	pushed, landed = []api.CITicketCommit{}, []api.CITicketCommit{}
	for _, tc := range r.TicketCommits(key) {
		row := api.CITicketCommit{Ticket: domain.DisplayID(key, tc.Ticket), Spec: domain.DisplayID(key, tc.Spec), Repository: tc.Repository, Commit: tc.Commit}
		if tc.Kind == store.CommitLanded {
			landed = append(landed, row)
		} else {
			pushed = append(pushed, row)
		}
	}
	return pushed, landed
}

// ReportCIWatcherStatus is report_ci_watcher_status: the CI Watcher
// reports its status on every poll.
func (c *Core) ReportCIWatcherStatus(_ context.Context, key string, in api.ReportWatcherStatusInput) (api.Written[api.ProjectView], error) {
	return c.reportWatcherStatus(api.WatcherCI, key, in)
}
