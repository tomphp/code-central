package core

import (
	"fmt"
	"slices"
	"strings"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
)

// Why an Accepted Ticket hasn't landed in each of its Changed
// Repositories (Spec code-central-848, ADR 0049): a Repository whose base
// is missing or diverged waits for it, and otherwise the Factory says why
// in a comment naming the Repository (api.CantLandComment), once per reason.
// Accepted but not landed names the Repositories that have landed and
// those that haven't with these reasons, and the Ticket's Repositories
// section shows them, while the Project has several Repositories.

// notLandedReason is why t, p's, hasn't landed in the Repository name:
// its base is missing or diverged; else what its work there waits on,
// from d, p's CI (waitingIn); else the first line of what the Factory
// last commented about it since t moved to its State; "" when there's
// none of these.
func (c *Core) notLandedReason(p domain.Project, t domain.Ticket, name string, d *ci.Derivation) string {
	if why := c.brokenBase(p, name); why != "" {
		return why
	}
	if why := waitingIn(p, t, name, d); why != "" {
		return why
	}
	lead, since := api.CantLandLead+name+" yet: ", foundation.Entered(t)
	for i := len(t.Comments) - 1; i >= 0 && !t.Comments[i].Time.Before(since); i-- {
		if why, ok := strings.CutPrefix(t.Comments[i].Body, lead); ok && t.Comments[i].Actor != string(api.Human) {
			return strings.TrimSuffix(firstLine(why), ":")
		}
	}
	return ""
}

// waitingIn is what t's work in the Repository name, p's, waits on to
// land there: under Pull Request, its open pull request there to merge;
// under the CI gate there, once pushed there since t moved to its State,
// its CI result there, from d, to pass. It is "" when it waits on
// neither, as in a Repository Not watched or a local-only one.
func waitingIn(p domain.Project, t domain.Ticket, name string, d *ci.Derivation) string {
	policy := landingPolicyIn(p, name)
	if pr := pullRequestIn(p.Key, t, name); policy.LandsByPullRequest() && pr != nil && pr.State == domain.PROpen {
		return fmt.Sprintf("its pull request %d is open", pr.Number)
	}
	rc := d.Ticket(t).In(name)
	if !policy.CIGateHolds() || rc == nil || rc.Latest.Pushed.Before(foundation.Entered(t)) {
		return ""
	}
	switch rc.Result {
	case api.CIPassed:
		return ""
	case api.CIFailed, api.CICancelled:
		return fmt.Sprintf("CI %s at %s", rc.Result, shortCommit(rc.Commit))
	}
	commit := rc.Commit
	if commit == "" {
		commit = rc.Latest.Commit
	}
	return "waiting on CI at " + shortCommit(commit)
}

// waitsOnCIAlone reports whether the CI gate holds t, p's, on a running
// CI result, from a, in each of its Changed Repositories it hasn't landed
// in: then its landing waits on CI alone. One stuck in a Repository
// meanwhile, as on a refused push, waits on more than CI.
func waitsOnCIAlone(p domain.Project, t domain.Ticket, a *ci.TicketAnswers) bool {
	if !a.Waiting {
		return false
	}
	return !slices.ContainsFunc(changedRepositories(p.Key, t), func(r domain.ChangedRepository) bool {
		rc := a.In(r.Name)
		return r.Landed == nil && (rc == nil || !rc.Waiting)
	})
}

// notLandedView is t's NotLandedView, t being p's and Accepted but not
// landed, with d p's CI; nil while p has the Home Repository alone, or t
// has no Changed Repositories.
func (c *Core) notLandedView(p domain.Project, t domain.Ticket, d *ci.Derivation) *api.NotLandedView {
	rs := changedRepositories(p.Key, t)
	if !severalRepositories(p) || len(rs) == 0 {
		return nil
	}
	rs = slices.Clone(rs)
	inLandingOrder(p, rs, repositoryName)
	v := &api.NotLandedView{Landed: []string{}, NotLanded: []api.NotLandedRepositoryView{}}
	for _, r := range rs {
		if r.Landed != nil {
			v.Landed = append(v.Landed, r.Name)
		} else {
			v.NotLanded = append(v.NotLanded, api.NotLandedRepositoryView{Name: r.Name, Reason: c.notLandedReason(p, t, r.Name, d)})
		}
	}
	return v
}
