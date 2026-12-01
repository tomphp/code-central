package core

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// Land per Spec (code-central-371): under Merge with the option on, an
// implementation Ticket of a Spec other than a Long-lived one is merged
// into its Spec Branch when accepted, and the Spec lands once all its
// Tickets are accepted. Core works out which Tickets this covers, in one
// place, and when a Spec is ready; the Factory does the git.

// specLanded is whether t is a Spec-landed Ticket in Project p: any of
// p's Repositories is under Merge or Pull Request with Land per Spec on,
// t is an implementation Ticket (not a Stage, Map, Prototype or Retro
// Ticket), and its Spec is neither a Map nor Long-lived (it doesn't carry
// the long-lived Label). A Long-lived Spec's Tickets land Ticket by
// Ticket.
func specLanded(r store.Reader, p domain.Project, t domain.Ticket) bool {
	if !landingPolicies(p).LandPerSpecInForce() {
		return false
	}
	if domain.StageOf(t.Labels) != "" || isMap(t.Labels) || slices.Contains(t.Labels, domain.PrototypeLabel) || slices.Contains(t.Labels, domain.RetroLabel) {
		return false
	}
	spec, ok := r.Spec(p.Key, t.Spec)
	return ok && !isMap(spec.Labels) && !slices.Contains(spec.Labels, domain.LongLivedLabel)
}

// landsWithSpecIn is whether t's work in the Repository name lands with
// its Spec's, so a commit pushed for it there is the Spec's: t is
// Spec-landed and Land per Spec is in force there. Under Branch it has no
// effect, and t's own branch is pushed there (Spec code-central-890).
func landsWithSpecIn(r store.Reader, p domain.Project, t domain.Ticket, name string) bool {
	return specLanded(r, p, t) && landingPolicyIn(p, name).LandPerSpecInForce()
}

// specMergeCounts is whether t has a Spec merge that counts: one after
// t's last move back to Ready, the way a pushed commit counts.
func specMergeCounts(t domain.Ticket) bool {
	return t.SpecMerge != nil && t.SpecMerge.Merged.After(backToReady(t))
}

// waitingForSpec is whether t is Spec-landed and Accepted but not yet in
// the base: it waits for its Spec to land, and the Factory has pushed
// nothing for it. Once its Spec is merged into the base and pushed under
// CI Tracking, it has a pushed commit and waits on CI instead. With
// several Changed Repositories it waits while one it hasn't landed in has
// nothing pushed for it, as when the Spec's merge there is still to make
// (Spec code-central-848). It waits only on its Changed Repositories
// where Land per Spec is in force: under Branch it lands once the human
// merges it (Spec code-central-890).
func waitingForSpec(r store.Reader, p domain.Project, t domain.Ticket) bool {
	if t.State != domain.Accepted || !specLanded(r, p, t) {
		return false
	}
	ps := ticketLandingPolicies(p, t)
	rs := changedRepositories(p.Key, t)
	if slices.ContainsFunc(rs, func(cr domain.ChangedRepository) bool { return cr.Landed == nil && ps.In(cr.Name).LandsByPullRequest() }) {
		// The Spec Branch is pushed and waits on its pull request there.
		return true
	}
	if len(rs) < 2 {
		return ps.LandPerSpecInForce() && (len(t.PushedCommits) == 0 || !ci.LatestPushed(t).Pushed.After(backToReady(t)))
	}
	return slices.ContainsFunc(rs, func(cr domain.ChangedRepository) bool {
		pc, ok := ci.LatestPushedTo(p.Key, t, cr.Name)
		return cr.Landed == nil && ps.In(cr.Name).LandPerSpecInForce() && (!ok || !pc.Pushed.After(backToReady(t)))
	})
}

// landPerSpecView is the Land per Spec status of Spec s with these
// Tickets, or nil when the option doesn't apply: it isn't in force, or s is
// a Long-lived Spec.
func landPerSpecView(r store.Reader, key string, s domain.Spec, tickets []domain.Ticket) *api.LandPerSpecView {
	p, _ := r.Project(key)
	if !landingPolicies(p).LandPerSpecInForce() || slices.Contains(s.Labels, domain.LongLivedLabel) {
		return nil
	}
	v := &api.LandPerSpecView{Waiting: []string{}}
	ready, merged := true, false
	for _, t := range tickets {
		if domain.StageOf(t.Labels) == "tickets" {
			ready = ready && finished(t.State)
			continue
		}
		if domain.StageOf(t.Labels) != "" {
			continue
		}
		switch t.State {
		case domain.Done, domain.Cancelled:
		case domain.Accepted:
			if waitingForSpec(r, p, t) {
				v.Waiting = append(v.Waiting, domain.DisplayID(key, t.Number))
				merged = merged || specMergeCounts(t)
			}
		default:
			ready = false
		}
	}
	v.Ready = ready && merged
	v.Pushed = specBranchPushedIn(key, domain.SpecBranch(domain.DisplayID(key, s.Number), s.Tags), tickets)
	return v
}

// specBranchPushedIn is the Repositories, by Repository Name and each
// once, where one of tickets has a pushed commit reported on branch,
// their Spec's Spec Branch.
func specBranchPushedIn(key, branch string, tickets []domain.Ticket) []string {
	var names []string
	for _, t := range tickets {
		for _, pc := range t.PushedCommits {
			if pc.Branch != branch {
				continue
			}
			if name := ci.RecordRepository(key, pc.Repository); !slices.Contains(names, name) {
				names = append(names, name)
			}
		}
	}
	return names
}

// ReportSpecMerge is the Factory's report_spec_merge: the Spec Branch
// commit it merged an Accepted Spec-landed Ticket's work into, recorded
// with when and the Repository it is in. With several Repositories the
// Factory reports it once the work is in the Spec Branch of every one of
// the Ticket's Changed Repositories, naming the first. Reporting the same
// commit again changes nothing; a newer one replaces it.
func (c *Core) ReportSpecMerge(_ context.Context, key string, in api.ReportSpecMergeInput) (api.Written[api.TicketView], error) {
	commit := strings.TrimSpace(in.Commit)
	if commit == "" {
		return api.Written[api.TicketView]{}, api.InvalidField("commit", "report_spec_merge needs the Spec Branch commit the Factory merged into")
	}
	return c.updateTicketIn(key, "report_spec_merge", in.Ticket, in.Full, func(r store.Reader, t *domain.Ticket) (bool, error) {
		p, _ := r.Project(key)
		if t.State != domain.Accepted || !specLanded(r, p, *t) {
			return false, &api.Error{Code: api.ActionNotAllowed, Message: fmt.Sprintf("%s is %s: only an Accepted Spec-landed Ticket is merged into its Spec Branch", domain.DisplayID(key, t.Number), t.State)}
		}
		name, err := repositoryOf(p, "repository", in.Repository)
		if err != nil {
			return false, err
		}
		if t.SpecMerge != nil && t.SpecMerge.Commit == commit && ci.RecordRepository(key, t.SpecMerge.Repository) == name && specMergeCounts(*t) {
			return false, nil
		}
		t.SpecMerge = &domain.SpecMerge{Repository: ci.RecordName(key, name), Commit: commit, Merged: c.now()}
		return true, nil
	})
}

// specWork is the Tickets waiting on t's Spec's one pull request under
// Pull Request, the lead (accepted earliest) first: the Accepted
// Spec-landed Tickets of t's Spec. It is nil when t isn't one of them.
func specWork(r store.Reader, key string, t domain.Ticket) []domain.Ticket {
	p, _ := r.Project(key)
	if !inSpecWork(r, p, t) {
		return nil
	}
	return specWorkOf(r, p, r.FindTickets(key, store.TicketFilter{Spec: []int{t.Spec}, States: []domain.State{domain.Accepted}}), t.Spec)
}

// inSpecWork reports whether t waits on its Spec's one pull request in
// Project p: one of its Changed Repositories is under Pull Request, and t
// is Accepted and Spec-landed.
func inSpecWork(r store.Reader, p domain.Project, t domain.Ticket) bool {
	return t.State == domain.Accepted && ticketLandingPolicies(p, t).Any(domain.LandingPolicy.LandsByPullRequest) && specLanded(r, p, t)
}

// specWorkOf is the work of Spec spec among tickets, Project p's: the
// Tickets waiting on its one pull request, the lead first.
func specWorkOf(r store.Reader, p domain.Project, tickets []domain.Ticket, spec int) []domain.Ticket {
	var group []domain.Ticket
	for _, o := range tickets {
		if o.Spec == spec && inSpecWork(r, p, o) {
			group = append(group, o)
		}
	}
	slices.SortFunc(group, func(a, b domain.Ticket) int {
		if c := foundation.Entered(a).Compare(foundation.Entered(b)); c != 0 {
			return c
		}
		return a.Number - b.Number
	})
	return group
}

// specPullRequestLead is whether t is the lead of its Spec's work under
// Pull Request and has its Spec Branch pushed, so that its To merge or
// Pull request closed item stands for the Spec; and whether t is a
// Spec-waiting Ticket at all, which carries no item of its own.
func specPullRequestLead(r store.Reader, key string, t domain.Ticket) (lead, waiting bool) {
	return leadOf(specWork(r, key, t), t)
}

// leadOf is specPullRequestLead for t from g, the work of t's Spec.
func leadOf(g []domain.Ticket, t domain.Ticket) (lead, waiting bool) {
	if len(g) == 0 {
		return false, false
	}
	pushed := len(t.PushedCommits) > 0 && ci.LatestPushed(t).Pushed.After(backToReady(t))
	return g[0].Number == t.Number && pushed, true
}

// takesSpecFixTicket is whether new_fix_ticket on t opens a fix Ticket on
// its Spec: t is its Spec's pull-request lead, and no CI item offers it
// failure options, which decide instead.
func (e *evaluation) takesSpecFixTicket(t domain.Ticket) bool {
	lead, _ := e.evaluated().specPullRequestLead(t)
	return lead && len(e.ciFailureOptions(t)) == 0
}

// newSpecFixTicket is new_fix_ticket on a Spec's lead Ticket while its
// pull request is To merge or Pull request closed: it opens a Ready
// Ticket on the Spec, whose accept merges into the Spec Branch and is
// pushed to the same pull request, or to a new one if the old is closed.
// Nothing lands and no Ticket is accepted. handled is false when t isn't
// such a lead, and the CI failure path decides instead.
func (c *Core) newSpecFixTicket(ctx context.Context, key string, in api.NewFixTicketInput) (v api.Written[api.TicketView], handled bool, err error) {
	var lead domain.Ticket
	var closed bool
	err = c.store.View(func(r store.Reader) error {
		t, err := foundation.ResolveTicket(r, key, "new_fix_ticket", "ticket", in.Ticket)
		if err != nil {
			return nil // the CI failure path reports what is wrong
		}
		p, _ := r.Project(key)
		if !c.evaluate(r, p).takesSpecFixTicket(t) {
			return nil
		}
		lead, handled = t, true
		closed = anyPullRequest(t, domain.PRClosed)
		return nil
	})
	if err != nil || !handled {
		return api.Written[api.TicketView]{}, false, err
	}
	if strings.TrimSpace(in.Note) == "" {
		return api.Written[api.TicketView]{}, true, api.InvalidField("note", "a fix Ticket needs a note saying what to fix, such as the reviewers' requested changes")
	}
	what := "its pull request's requested changes"
	if closed {
		what = "its closed pull request"
	}
	err = c.store.Update(func(w store.Writer) error {
		if err := foundation.Writable(w, key); err != nil {
			return err
		}
		now := c.now()
		f := domain.Ticket{
			Number: w.NextNumber(key), Title: fmt.Sprintf("Fix %s: %s", domain.DisplayID(key, lead.Spec), lead.Title), State: domain.Ready, Spec: lead.Spec,
			Created: now, Updated: now,
			Description: fmt.Sprintf("Fix %s on the Spec Branch: its work waits on one pull request, and accepting this pushes the Spec Branch again.\n\n%s", what, in.Note),
		}
		if err := whole.put(w, key, &f); err != nil {
			return err
		}
		v, err = acknowledgeCreate(c.ticketView(w, key, domain.Ticket{}), c.ticketView(w, key, f), in.Full)
		return err
	})
	if err != nil {
		return api.Written[api.TicketView]{}, true, err
	}
	_, err = c.updateTicketIn(key, "new_fix_ticket", in.Ticket, true, func(_ store.Reader, t *domain.Ticket) (bool, error) {
		addComment(t, api.ActorOf(ctx), c.now(), 0, fmt.Sprintf("New fix Ticket: a fix Ticket on %s takes %s; this Spec still waits on its pull request.", domain.DisplayID(key, lead.Spec), what))
		return true, nil
	})
	return v, true, err
}
