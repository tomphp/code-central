package core

import (
	"context"
	"fmt"
	"maps"
	"path"
	"reflect"
	"slices"
	"strings"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// Tracking a pushed Ticket's CI (Spec code-central-247): the Factory
// reports each pushed commit on its Ticket with report_pushed_commit, the
// CI Watcher reports the runs GitHub started for it with report_ci_runs,
// and Code Central works the Ticket's CI result out on read.
// ciRunView is r, a run of p's, as reads return it.
func ciRunView(p domain.Project, r domain.CIRun) api.CIRunView {
	key := p.Key
	v := api.CIRunView{Repository: r.Repository, ID: r.ID, Attempt: r.Attempt, Workflow: r.Workflow, Name: r.Name, Branch: r.Branch, Commit: r.Commit,
		Status: r.Status, Conclusion: r.Conclusion, URL: r.URL, Jobs: []api.CIJobView{}, Ignored: r.Ignored, Provider: runProvider(p, r)}
	if !r.Started.IsZero() {
		at := r.Started
		v.Started = &at
	}
	if !r.Finished.IsZero() {
		at := r.Finished
		v.Finished = &at
	}
	for _, j := range r.Jobs {
		v.Jobs = append(v.Jobs, api.CIJobView{Name: j.Name, Conclusion: j.Conclusion, URL: j.URL})
	}
	if r.Ticket != 0 {
		v.Ticket = domain.DisplayID(key, r.Ticket)
	}
	if r.Rule != 0 {
		v.Rule = domain.DisplayID(key, r.Rule)
	}
	return v
}

// runProvider is the CI Provider of the Repository r is a run in, as its
// CI Watcher watches it: empty for a Repository p no longer has.
func runProvider(p domain.Project, r domain.CIRun) domain.CIProvider {
	name := r.Repository
	if name == "" {
		name = p.Key
	}
	if e, ok := ciEntryOf(p, name); ok {
		return providerOrDefault(e.Provider)
	}
	return ""
}

// ReportPushedCommit is the Factory's report_pushed_commit: the commit it
// pushed in a Repository for an Accepted Ticket (or an In Review one,
// merged by hand), recorded with when. It is recorded only while CI
// Tracking and Push are on, so turning CI Tracking on tracks only pushes
// from then on; with either off, nothing changes; under Pull Request,
// which implies Push, it is recorded whether or not CI Tracking is on. It
// is never recorded in a local-only Repository, whose Landing Policy has
// Push off. A newer pushed commit in the Repository replaces the old one
// as the one the Repository's CI result comes from.
func (c *Core) ReportPushedCommit(ctx context.Context, key string, in api.ReportPushedCommitInput) (api.Written[api.TicketView], error) {
	commit := strings.TrimSpace(in.Commit)
	if commit == "" {
		return api.Written[api.TicketView]{}, api.InvalidField("commit", "report_pushed_commit needs the commit the Factory pushed")
	}
	return recordCIFact(ctx, c, key, pushedCommitFact{in: in, commit: commit})
}

// pushedCommitFact is a Pushed commit as a CI fact. It tells every other
// Ticket whose latest pushed commit in the Repository is the same one:
// their CI item lists one more (code-central-432). It sweeps whether it
// recorded anything or not: Tickets riding onto a later commit can make
// its item Auto-fix ready.
type pushedCommitFact struct {
	in     api.ReportPushedCommitInput
	commit string
}

func (pushedCommitFact) sweeps() bool { return true }

func (f pushedCommitFact) write(c *Core, w store.Writer, key string) (api.Written[api.TicketView], []int, error) {
	var sharing []int
	v, err := c.updateTicketWith(w, key, "report_pushed_commit", f.in.Ticket, f.in.Full, func(r store.Reader, t *domain.Ticket) (bool, error) {
		if t.State != domain.Accepted && t.State != domain.InReview {
			return false, &api.Error{Code: api.ActionNotAllowed, Message: fmt.Sprintf("%s is %s: only an Accepted or In Review Ticket is pushed", domain.DisplayID(key, t.Number), t.State)}
		}
		p, _ := r.Project(key)
		name, err := repositoryOf(p, "repository", f.in.Repository)
		if err != nil {
			return false, err
		}
		if !landingPolicyIn(p, name).RecordsPushedCommit() {
			return false, nil
		}
		if pc, ok := ci.LatestPushedTo(key, *t, name); ok && pc.Commit == f.commit {
			return false, nil
		}
		t.PushedCommits = append(t.PushedCommits, domain.PushedCommit{Repository: ci.RecordName(key, name), Commit: f.commit, Branch: strings.TrimSpace(f.in.Branch), Pushed: c.now()})
		for _, o := range r.FindTickets(key, pushedCommit(key, name, f.commit)) {
			if pushed := ci.PushedIn(key, o, name); o.Number != t.Number && len(pushed) > 0 && pushed[len(pushed)-1].Commit == f.commit {
				sharing = append(sharing, o.Number)
			}
		}
		return true, nil
	})
	return v, sharing, err
}

// repositoryOf is the Repository Name given names in p, field: the Home
// Repository's when given is empty; refused when it names none of p's
// Repositories.
func repositoryOf(p domain.Project, field, given string) (string, error) {
	given = strings.TrimSpace(given)
	if given == "" {
		return p.Key, nil
	}
	if !slices.Contains(repositoryNames(p.RepositoryList()), given) {
		return "", notARepository(p, field, given)
	}
	return given, nil
}

// notARepository refuses name, on field, as naming none of p's
// Repositories, which it lists.
func notARepository(p domain.Project, field, name string) error {
	return api.InvalidField(field, "%q is not one of this Project's Repositories, which are %s", name, strings.Join(repositoryNames(p.RepositoryList()), ", "))
}

// ReportCIRuns is the CI Watcher's report_ci_runs: it upserts each run,
// keyed by its Repository, run ID and attempt, marking runs of Ignored workflows
// ignored, and prunes the runs finished more than Keep ago. It needs
// CI Tracking on. Every Ticket whose runs changed gets a change notice,
// as the Project gets ci.changed, so the UI updates live.
func (c *Core) ReportCIRuns(ctx context.Context, key string, in api.ReportCIRunsInput) (api.Written[api.CIRunsView], error) {
	return recordCIFact(ctx, c, key, ciRunsFact{in: in})
}

// ciRunsFact is a CI Runs report as a CI fact. For each run written it
// tells the Ticket the run is tracked against, every Ticket whose CI result
// reads its commit, and the Ticket the replaced attempt was tracked against;
// a run reported unchanged, or pruning alone, tells nobody. It sweeps
// whether it wrote anything or not: a failed result can make its commit's
// item Auto-fix ready.
type ciRunsFact struct {
	in api.ReportCIRunsInput
}

func (ciRunsFact) sweeps() bool { return true }

func (f ciRunsFact) write(c *Core, w store.Writer, key string) (api.Written[api.CIRunsView], []int, error) {
	if err := foundation.Writable(w, key); err != nil {
		return api.Written[api.CIRunsView]{}, nil, err
	}
	p, _ := w.Project(key)
	if !landingPolicies(p).RunsCIWatcher() {
		return api.Written[api.CIRunsView]{}, nil, &api.Error{Code: api.ActionNotAllowed, Message: "CI Tracking is off on " + key + ", so it tracks no CI Runs"}
	}
	reported := api.CIRunsView{Runs: []api.CIRunView{}}
	var tell []int
	stored := w.CIRuns(key)
	kept := ci.Kept(slices.Clone(stored), c.now())
	runs := slices.Clone(kept)
	pruned := len(kept) < len(stored)
	var written []domain.CIRun
	for i, v := range f.in.Runs {
		run, err := c.ciRunOf(w, p, v, fmt.Sprintf("runs[%d]", i))
		if err != nil {
			return api.Written[api.CIRunsView]{}, nil, err
		}
		at := slices.IndexFunc(runs, func(r domain.CIRun) bool {
			return r.Repository == run.Repository && r.ID == run.ID && r.Attempt == run.Attempt
		})
		switch {
		case at < 0:
			runs = append(runs, run)
		case reflect.DeepEqual(runs[at], run):
			reported.Runs = append(reported.Runs, ciRunView(p, run))
			continue
		default:
			if runs[at].Ticket != 0 {
				tell = append(tell, runs[at].Ticket)
			}
			runs[at] = run
		}
		written = append(written, run)
		reported.Runs = append(reported.Runs, ciRunView(p, run))
	}
	tell = append(tell, ticketsToTellOf(c.ciOf(w, p, ticketsPushing(w, key, written)), written)...)
	if len(written) > 0 || pruned {
		if err := w.PutCIRuns(key, runs); err != nil {
			return api.Written[api.CIRunsView]{}, nil, err
		}
	}
	if f.in.Full {
		return api.Written[api.CIRunsView]{Record: &reported}, tell, nil
	}
	ack := api.Acknowledgement{ID: key, Updated: c.now(), Changed: []string{}}
	if len(written) > 0 {
		ack.Changed = []string{"runs"}
	}
	return api.Written[api.CIRunsView]{Acknowledgement: ack}, tell, nil
}

// ticketsToTellOf are the Tickets a write of runs changes the view of: the
// Ticket each is tracked against and those whose CI result reads its commit.
// A run tracked against a Ticket that has since pushed another still marks
// that Ticket.
func ticketsToTellOf(d *ci.Derivation, runs []domain.CIRun) []int {
	var read []int
	for _, run := range runs {
		if run.Ticket == 0 {
			continue
		}
		read = append(read, run.Ticket)
		for _, t := range d.TicketsReading(run.Repository, run.Commit) {
			read = append(read, t.Number)
		}
	}
	return read
}

// ticketsPushing are the Tickets that pushed the commit of one of runs
// tracked against a Ticket, each once, in number order: all a read of
// which Tickets read those runs needs.
func ticketsPushing(r store.Reader, key string, runs []domain.CIRun) []domain.Ticket {
	byNumber := map[int]domain.Ticket{}
	for _, run := range runs {
		if run.Ticket == 0 {
			continue
		}
		for _, t := range r.FindTickets(key, pushedCommit(key, ci.RecordRepository(key, run.Repository), run.Commit)) {
			byNumber[t.Number] = t
		}
	}
	return slices.SortedFunc(maps.Values(byNumber), func(a, b domain.Ticket) int { return a.Number - b.Number })
}

// ciRunOf is the run v reports in p, checked, as stored: for one of p's
// Repositories, tracked against an existing Ticket or Spec, and ignored
// when its workflow is.
func (c *Core) ciRunOf(r store.Reader, p domain.Project, v api.CIRunView, field string) (domain.CIRun, error) {
	key, pci := p.Key, p.CI
	run := domain.CIRun{ID: v.ID, Attempt: v.Attempt, Workflow: strings.TrimSpace(v.Workflow), Name: v.Name, Branch: v.Branch,
		Commit: strings.TrimSpace(v.Commit), Status: v.Status, Conclusion: v.Conclusion, URL: v.URL}
	name, err := repositoryOf(p, field+".repository", v.Repository)
	if err != nil {
		return run, err
	}
	run.Repository = ci.RecordName(key, name)
	switch {
	case run.ID <= 0:
		return run, api.InvalidField(field+".id", "a CI Run needs its CI Provider's run ID")
	case run.Attempt <= 0:
		return run, api.InvalidField(field+".attempt", "a CI Run's attempt counts from 1, not %d", run.Attempt)
	case run.Workflow == "" || path.Base(run.Workflow) != run.Workflow:
		return run, api.InvalidField(field+".workflow", "%q isn't a workflow file's base name, such as ci.yml", run.Workflow)
	case run.Commit == "":
		return run, api.InvalidField(field+".commit", "a CI Run needs the commit it ran on")
	case !run.Status.Valid():
		return run, api.InvalidField(field+".status", "%q isn't a CI Run status (%s)", run.Status, joinNames(domain.CIRunStatuses))
	case !run.Conclusion.Valid():
		return run, api.InvalidField(field+".conclusion", "%q isn't a CI conclusion (%s)", run.Conclusion, joinNames(domain.CIConclusions))
	case (run.Status == domain.CICompleted) != (run.Conclusion != ""):
		return run, api.InvalidField(field+".conclusion", "a completed CI Run has a conclusion, and an unfinished one has none")
	}
	if v.Started != nil {
		run.Started = v.Started.UTC()
	}
	if v.Finished != nil {
		run.Finished = v.Finished.UTC()
	}
	for j, job := range v.Jobs {
		if !job.Conclusion.Valid() {
			return run, api.InvalidField(fmt.Sprintf("%s.jobs[%d].conclusion", field, j), "%q isn't a CI conclusion (%s)", job.Conclusion, joinNames(domain.CIConclusions))
		}
		run.Jobs = append(run.Jobs, domain.CIJob{Name: job.Name, Conclusion: job.Conclusion, URL: job.URL})
	}
	switch {
	case (v.Ticket == "") == (v.Rule == ""):
		return run, api.InvalidField(field+".ticket", "a CI Run is tracked against one Ticket or one CI Rule")
	case v.Ticket != "":
		t, err := foundation.ResolveTicket(r, key, "report_ci_runs", field+".ticket", api.Ref(v.Ticket))
		if err != nil {
			return run, err
		}
		run.Ticket = t.Number
	default:
		n, err := api.RefNumber(api.Ref(v.Rule), key, field+".rule")
		if err != nil {
			return run, err
		}
		if _, ok := r.Spec(key, n); !ok {
			return run, api.NotFoundError("there is no CI Rule on Spec %s", domain.DisplayID(key, n))
		}
		run.Rule = n
	}
	run.Ignored = slices.Contains(pci.IgnoredWorkflows, run.Workflow)
	return run, nil
}

// joinNames is a closed set of values, for a message.
func joinNames[T ~string](vs []T) string {
	var out []string
	for _, v := range vs {
		out = append(out, string(v))
	}
	return strings.Join(out, ", ")
}

// ciWaiting is the pushed commits in the Repository name the CI Watcher
// watches, once per commit, oldest push first: each Ticket's latest
// pushed commit there and, under the CI gate, every other it pushed there
// since it last moved back to Ready, whose CI result is still running, or
// that was pushed, or asked to be re-run, in the last ci.NewlyPushed. A
// Cancelled Ticket's are left out, as is one pushed, or last asked to be
// re-run, more than ci.WaitLimit ago.
func ciWaiting(d *ci.Derivation, key string, tickets []domain.Ticket, name string) []api.CIWaitingCommit {
	out := []api.CIWaitingCommit{}
	for _, t := range tickets {
		if t.State == domain.Cancelled {
			continue
		}
		rc := d.Ticket(t).In(name)
		if rc == nil {
			continue
		}
		for _, pc := range d.ResultCommits(t, name, rc.Pushed) {
			if !d.Watched(rc, pc) {
				continue
			}
			w := api.CIWaitingCommit{Ticket: domain.DisplayID(key, t.Number), Commit: pc.Commit, Pushed: pc.Pushed}
			if pr := pullRequestIn(key, t, name); pr != nil {
				w.PullRequest = pr.Number
			}
			out = append(out, w)
		}
	}
	slices.SortStableFunc(out, func(a, b api.CIWaitingCommit) int { return a.Pushed.Compare(b.Pushed) })
	seen := map[string]bool{}
	return slices.DeleteFunc(out, func(w api.CIWaitingCommit) bool {
		dup := seen[w.Commit]
		seen[w.Commit] = true
		return dup
	})
}
