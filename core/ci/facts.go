package ci

import (
	"slices"
	"time"

	"github.com/tomoram/code-central/domain"
)

// Facts are what a Project's CI is derived from, as one read has them:
// plain values core gathers once, so the derivation reads neither the
// store nor the clock.
type Facts struct {
	// Project is the Project, for its Key and its CI responses.
	Project domain.Project
	Now     time.Time
	// Runs are the Project's CI Runs as stored, those due to be pruned at
	// Now included: the derivation reads only those it keeps.
	Runs []domain.CIRun
	// Tickets are the Project's Tickets' heads, in number order, or those
	// of them a read needs.
	Tickets []domain.Ticket
	// Repositories are the Project's Repositories, in landing order, and
	// Default the Landing Policy of a Repository no longer listed.
	Repositories []Repository
	Default      domain.LandingPolicy
}

// Repository is the CI facts of one of the Project's Repositories.
type Repository struct {
	Name   string
	Policy domain.LandingPolicy
	// Tracked says CI Tracking watches it: its CI entry isn't Not
	// watched.
	Tracked bool
	// Watched says the CI Watcher watches it now; Message is what the
	// Watcher says while it doesn't.
	Watched bool
	Message string
	// LocalOnly says it has no Clone URL, so nothing is pushed there.
	LocalOnly bool
}

// HasCIResults reports whether a Ticket pushing to r has a CI result
// there: under Pull Request without CI Tracking a push is recorded for
// its pull request alone.
func (r Repository) HasCIResults() bool { return r.Tracked && r.Policy.TracksCIResults() }

// ResponseOf is p's response to commit in the Repository record names,
// zero when it has none.
func ResponseOf(p domain.Project, record, commit string) domain.CIResponse {
	if i := slices.IndexFunc(p.CIResponses, func(r domain.CIResponse) bool { return r.Repository == record && r.Commit == commit }); i >= 0 {
		return p.CIResponses[i]
	}
	return domain.CIResponse{Repository: record, Commit: commit}
}

// Respond applies change to p's response to commit in the Repository
// record names, adding one when p has none, on a copy of the list.
func Respond(p *domain.Project, record, commit string, change func(*domain.CIResponse)) {
	rs := slices.Clone(p.CIResponses)
	i := slices.IndexFunc(rs, func(r domain.CIResponse) bool { return r.Repository == record && r.Commit == commit })
	if i < 0 {
		rs = append(rs, domain.CIResponse{Repository: record, Commit: commit})
		i = len(rs) - 1
	}
	change(&rs[i])
	p.CIResponses = rs
}
