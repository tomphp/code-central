package ci

import (
	"slices"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

// TicketAnswers are one Ticket's CI answers: one per watched Repository
// it pushed in, and what they come to.
type TicketAnswers struct {
	// Repositories are its answers in each watched Repository it pushed
	// in, in landing order; none for a Ticket with no CI result.
	Repositories []*RepositoryAnswers
	// Result is its combined CI result: running while any Repository's
	// is, else failed, else cancelled, else passed; "" while none has
	// one.
	Result api.CIResult
	// Failed is set while it is CI failed in some Repository, Cancelled
	// while it is CI cancelled in one and failed in none, each Since the
	// earliest of those Repositories'.
	Failed    bool
	Cancelled bool
	Since     time.Time
	// Waiting says the CI gate holds it on a running result in some
	// Repository; Unavailable is the earliest pushed of those that are CI
	// unavailable.
	Waiting     bool
	Unavailable *api.CIUnavailableView
}

// RepositoryAnswers are one Ticket's CI answers in one watched
// Repository.
type RepositoryAnswers struct {
	// Name is the Repository Name, the Project Key for the Home
	// Repository; Record is the name as records keep it, "" for the Home.
	Name, Record string
	// Pushed are the commits the Ticket pushed there, oldest first, and
	// Latest the last of them.
	Pushed []domain.PushedCommit
	Latest domain.PushedCommit
	// Runs are the Ticket-tracked runs of every commit it pushed there.
	Runs []domain.CIRun
	// Commit is the pushed commit its Result comes from, "" while it has
	// no result.
	Commit string
	Result api.CIResult
	// Failure is set while it is CI failed, Cancelled while it is CI
	// cancelled, each Since its first failed or cancelled run finished.
	Failure   *api.CIFailureSummary
	Cancelled bool
	Since     time.Time
	// Waiting says the CI gate holds it on a running result; Unavailable
	// is why it is CI unavailable, once it has also waited too long.
	Waiting     bool
	Unavailable *api.CIUnavailableView
	// Reruns are the Re-run requests for its latest pushed commit still
	// waiting on the CI Watcher.
	Reruns []domain.CIRunAttempt
	// Fixing is the open fix Ticket the failure of its latest pushed
	// commit waits on, and Covering the open auto fix Ticket covering
	// that commit's CI failed item; either leaves it out of Needs Me.
	Fixing, Covering *domain.Ticket
	// ItemReason is the reason of the CI item listing it here, if any,
	// and ItemSince since when that item waits on it.
	ItemReason api.NeedsMeReason
	ItemSince  time.Time
}

// combine works a's own answers out from its Repositories'.
func (a *TicketAnswers) combine() {
	has := map[api.CIResult]bool{}
	for _, rc := range a.Repositories {
		has[rc.Result] = true
		a.Waiting = a.Waiting || rc.Waiting
		if u := rc.Unavailable; u != nil && (a.Unavailable == nil || u.Pushed.Before(a.Unavailable.Pushed)) {
			a.Unavailable = u
		}
	}
	for _, r := range []api.CIResult{api.CIRunning, api.CIFailed, api.CICancelled, api.CIPassed} {
		if has[r] {
			a.Result = r
			break
		}
	}
	for _, rc := range a.Repositories {
		if rc.Failure != nil && (!a.Failed || rc.Since.Before(a.Since)) {
			a.Failed, a.Since = true, rc.Since
		}
	}
	if a.Failed {
		return
	}
	for _, rc := range a.Repositories {
		if rc.Cancelled && (!a.Cancelled || rc.Since.Before(a.Since)) {
			a.Cancelled, a.Since = true, rc.Since
		}
	}
}

// In is a's answers in the Repository name, nil when it has no CI result
// there.
func (a *TicketAnswers) In(name string) *RepositoryAnswers {
	for _, rc := range a.Repositories {
		if rc.Name == name {
			return rc
		}
	}
	return nil
}

// RunsLatestFirst are rc's runs, its latest pushed commit's first, then
// each older one's.
func (rc *RepositoryAnswers) RunsLatestFirst() []domain.CIRun {
	out := slices.Clone(rc.Runs)
	order := func(commit string) int {
		return len(rc.Pushed) - 1 - slices.IndexFunc(rc.Pushed, func(p domain.PushedCommit) bool { return p.Commit == commit })
	}
	slices.SortStableFunc(out, func(x, y domain.CIRun) int { return order(x.Commit) - order(y.Commit) })
	return out
}
