package core

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/store"
)

// The human's own operations beside Needs Me (ticket 32): moving a
// Ticket by hand, renaming a Project and listing every Project.

// Move is the human's move(to_state): a Ticket goes to any State but its
// own, Needs Answer and Failed. Leaving a Claim State ends the Claim;
// leaving Needs Answer also dismisses its open Questions.
func (c *Core) Move(ctx context.Context, key string, in api.MoveInput) (api.Written[api.TicketView], error) {
	return c.updateTicket(key, "move", in.Ticket, in.Full, func(t *domain.Ticket) (bool, error) {
		to := in.ToState
		switch {
		case !to.Valid():
			return false, api.InvalidField("to_state", "unknown State %q", to)
		case slices.Contains(moveRow().Except, to):
			return false, api.InvalidField("to_state", "%s is entered only by posting a Round or a Failure Report", to)
		case to == t.State:
			return false, api.InvalidField("to_state", "%s is already %s", domain.DisplayID(key, t.Number), to)
		}
		return true, transitionTo(ctx, t, key, "move", "", to, c.now())
	})
}

func moveRow() Action {
	return Workflow[slices.IndexFunc(Workflow, func(a Action) bool { return a.Name == "move" })]
}

// moveTargets is every State a Ticket in from may be moved to, in State
// order: the move row's States but its Except and from.
func moveTargets(from domain.State) []domain.State {
	row := moveRow()
	var targets []domain.State
	for _, s := range domain.States {
		if s != from && !slices.Contains(row.Except, s) {
			targets = append(targets, s)
		}
	}
	return targets
}

// RenameProject is the human's rename_project: it changes the display
// name only. The key, and every ID built from it, never changes.
func (c *Core) RenameProject(ctx context.Context, key string, in api.RenameProjectInput) (api.ProjectView, error) {
	if a := api.ActorOf(ctx); a != api.Human {
		return api.ProjectView{}, &api.Error{Code: api.ActionNotAllowed, Message: fmt.Sprintf(
			"rename_project is a human action; this request is made as %s", a)}
	}
	name := strings.TrimSpace(in.DisplayName)
	if name == "" {
		return api.ProjectView{}, api.InvalidField("display_name", "a Project needs a display name")
	}
	var v api.ProjectView
	err := c.store.Update(func(w store.Writer) error {
		if err := foundation.Writable(w, key); err != nil {
			return err
		}
		p, _ := w.Project(key)
		if p.DisplayName == name {
			v = c.projectView(p)
			return nil
		}
		p.DisplayName = name
		v = c.projectView(p)
		return w.PutProject(p)
	})
	return v, err
}

// SetLandingMethod is the human's set_landing_method: how the Project's
// accepted work lands. Code Central never sees git, so whether the remote
// exists is the Factory's check.
func (c *Core) SetLandingMethod(ctx context.Context, key string, in api.SetLandingMethodInput) (api.ProjectView, error) {
	if err := foundation.HumanOnly(ctx, "set_landing_method"); err != nil {
		return api.ProjectView{}, err
	}
	if !in.Method.Valid() {
		return api.ProjectView{}, api.InvalidField("method", "Landing Method %q is not %q, %q or %q", in.Method, domain.LandingMerge, domain.LandingBranch, domain.LandingPullRequest)
	}
	// Push is implied under Pull Request, so the flag is ignored and not stored.
	l := domain.Landing{Method: in.Method, Push: in.Push, Remote: strings.TrimSpace(in.Remote)}.Normalized()
	if l.Remote == "" {
		if l.Push {
			return api.ProjectView{}, api.InvalidField("remote", "Push needs a git remote to push to, such as %q", domain.DefaultLandingRemote)
		}
		l.Remote = domain.DefaultLandingRemote
	}
	patEnv := strings.TrimSpace(in.PATEnv)
	if patEnv != "" && !patEnvPattern.MatchString(patEnv) {
		return api.ProjectView{}, api.InvalidField("pat_env", "%q is not an environment variable's name, such as %s", patEnv, domain.DefaultPATEnv)
	}
	if in.Base != nil {
		if err := checkBranchName(strings.TrimSpace(*in.Base)); err != nil {
			return api.ProjectView{}, api.InvalidField("base", "%s", err)
		}
	}
	withLanding := func(p domain.Project) domain.Project {
		p.Landing.Method, p.Landing.Push = l.Method, l.Push
		if patEnv != "" {
			p.Landing.PATEnv = patEnv
		}
		return p
	}
	if err := c.checkPullRequest(ctx, key, withLanding); err != nil {
		return api.ProjectView{}, err
	}
	var v api.ProjectView
	var accepted, left []int
	var resetWatcher bool
	err := c.store.Update(func(w store.Writer) error {
		accepted, left, resetWatcher = nil, nil, false
		if err := foundation.Writable(w, key); err != nil {
			return err
		}
		p, _ := w.Project(key)
		l.LandPerSpec = p.Landing.LandPerSpec
		l.Rebase = p.Landing.Rebase
		l.PATEnv = p.Landing.PATEnv
		l.Base = p.Landing.Base
		if in.Base != nil {
			l.Base = strings.TrimSpace(*in.Base)
		}
		if patEnv != "" {
			l.PATEnv = patEnv
		}
		if in.LandPerSpec != nil {
			l.LandPerSpec = *in.LandPerSpec
		}
		if in.Rebase != nil {
			l.Rebase = *in.Rebase
		}
		nextP := p
		nextP.Landing = l
		was, next := landingPolicies(p), landingPolicies(nextP)
		// A local-only Home has no Push remote to check: refused below
		// when it comes under Pull Request, and flagged when already there.
		if next.In(key).LandsByPullRequest() && !localOnlyIn(p, key) {
			if err := checkPullRequestHost(p.CI.PushRemoteURL); err != nil {
				return err
			}
		}
		// Only bringing a local-only Repository under Pull Request is
		// refused.
		if err := refuseLocalOnlyFollowers(p, nextP); err != nil {
			return err
		}
		if p.Landing == l {
			v = c.projectView(p)
			return nil
		}
		acceptedTickets := w.FindTickets(key, store.TicketFilter{States: []domain.State{domain.Accepted}})
		if p.Landing.Method != l.Method {
			for _, t := range acceptedTickets {
				accepted = append(accepted, t.Number)
			}
		}
		if was.RunsPullRequestWatcher() && !next.RunsPullRequestWatcher() {
			// What the Pull Request Watcher said was about the old method.
			resetWatcher = true
			for _, t := range acceptedTickets {
				if slices.ContainsFunc(t.PullRequests, pullRequestOpen) {
					left = append(left, t.Number)
				}
			}
		}
		p.Landing = l
		v = c.projectView(p)
		return w.PutProject(p)
	})
	if err != nil {
		return v, err
	}
	if resetWatcher {
		c.watchers.reset(watcherKey{api.WatcherPullRequests, key})
	}
	// The pull requests stay on the host, so each Ticket says to close its own.
	for _, n := range left {
		if err := c.store.Update(func(w store.Writer) error {
			h := held{store.Comments}
			t, ok := w.Ticket(key, n, h...)
			var links []string
			for _, pr := range t.PullRequests {
				if pullRequestOpen(pr) {
					links = append(links, pr.Link)
				}
			}
			if !ok || len(links) == 0 {
				return nil
			}
			body := fmt.Sprintf("The Landing Method is no longer Pull Request, so its pull request %s is left open on the host. Close it there when you no longer want it.", links[0])
			if len(links) > 1 {
				body = fmt.Sprintf("The Landing Method is no longer Pull Request, so its pull requests %s are left open on their hosts. Close them there when you no longer want them.", strings.Join(links, ", "))
			}
			addComment(&t, api.Human, c.now(), 0, body)
			t.Updated = c.now()
			return h.put(w, key, &t)
		}); err != nil {
			return v, err
		}
	}
	if err := c.store.View(func(r store.Reader) error {
		p, _ := r.Project(key)
		v.Landing.OpenPullRequests = openPullRequests(r, p)
		return nil
	}); err != nil {
		return v, err
	}
	// The method decides an Accepted Ticket's Needs Me reason (To merge,
	// or Accepted but not landed), so each one changed without a write.
	for _, n := range append(accepted, left...) {
		c.events.Publish(events.Event{Type: events.TicketChanged, Project: key, ID: domain.DisplayID(key, n)})
	}
	return v, nil
}

// ListProjects is list_projects: every Project, archived ones too, by key.
func (c *Core) ListProjects(context.Context) ([]api.ProjectRow, error) {
	out := []api.ProjectRow{}
	err := c.store.View(func(r store.Reader) error {
		for _, p := range r.Projects() {
			row := api.ProjectRow{ProjectView: c.projectView(p)}
			row.Landing.OpenPullRequests = openPullRequests(r, p)
			fillChangedBy(r, &row.ProjectView)
			e := c.evaluate(r, p)
			row.NeedsMe = len(e.projectRows())
			for _, t := range e.tickets() {
				if reason, _ := e.reason(t); reason != "" {
					row.NeedsMe++
				}
			}
			for state, n := range r.StateCounts(p.Key) {
				if !finished(state) {
					row.Unfinished += n
				}
			}
			out = append(out, row)
		}
		return nil
	})
	return out, err
}
