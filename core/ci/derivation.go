package ci

import (
	"slices"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

// Derivation is a Project's CI derived from its Facts: for each Ticket
// and each watched Repository it pushed in, the Repository's CI result
// and the commit it comes from, whether it is CI failed, CI cancelled or
// CI unavailable there, whether the CI gate holds it there waiting on a
// running result and its pending Re-run requests; the Ticket's own
// answers combine them. Each Ticket's answers are worked out the first
// time they are asked for and kept for the derivation's life, so a
// reader of one Ticket pays for that Ticket, and a reader of every Ticket
// pays once.
type Derivation struct {
	f       Facts
	runs    []domain.CIRun
	kept    bool
	tickets map[int]*TicketAnswers
	// byNumber and pushedBy index the Facts' Tickets, by number and by
	// the commits each pushed, built on first use.
	byNumber map[int]domain.Ticket
	pushedBy map[pushedKey][]domain.Ticket
	// autoFixes are the open auto fix Tickets, and coveredBy those
	// covering each CI failed item asked about (see coveringFixes).
	autoFixes     []domain.Ticket
	autoFixesRead bool
	coveredBy     map[pushedKey][]domain.Ticket
}

// pushedKey is a commit in a Repository, named by its Repository Name.
type pushedKey struct{ name, commit string }

// Derive is the CI derived from f.
func Derive(f Facts) *Derivation {
	return &Derivation{f: f, tickets: map[int]*TicketAnswers{}, coveredBy: map[pushedKey][]domain.Ticket{}}
}

// KeptRuns are the Project's CI Runs kept at Now.
func (d *Derivation) KeptRuns() []domain.CIRun {
	if !d.kept {
		d.runs, d.kept = Kept(slices.Clone(d.f.Runs), d.f.Now), true
	}
	return d.runs
}

// Response is the Project's response to commit in the Repository record
// names, zero when it has none.
func (d *Derivation) Response(record, commit string) domain.CIResponse {
	return ResponseOf(d.f.Project, record, commit)
}

// LandAnyway reports whether the human chose Land anyway for rc's latest
// pushed commit; false for a nil rc.
func (d *Derivation) LandAnyway(rc *RepositoryAnswers) bool {
	return rc != nil && !d.Response(rc.Record, rc.Latest.Commit).LandAnyway.IsZero()
}

// Ticket is t's answers, worked out on the first ask.
func (d *Derivation) Ticket(t domain.Ticket) *TicketAnswers {
	if a, ok := d.tickets[t.Number]; ok {
		return a
	}
	a := &TicketAnswers{}
	d.tickets[t.Number] = a
	pushed := PushedRepositories(d.key(), t)
	for _, r := range d.f.Repositories {
		if r.HasCIResults() && slices.Contains(pushed, r.Name) {
			a.Repositories = append(a.Repositories, d.repository(t, r))
		}
	}
	a.combine()
	return a
}

func (d *Derivation) key() string { return d.f.Project.Key }

// policyIn is the Landing Policy of the Repository name.
func (d *Derivation) policyIn(name string) domain.LandingPolicy {
	if r, ok := d.repositoryNamed(name); ok {
		return r.Policy
	}
	return d.f.Default
}

func (d *Derivation) repositoryNamed(name string) (Repository, bool) {
	i := slices.IndexFunc(d.f.Repositories, func(r Repository) bool { return r.Name == name })
	if i < 0 {
		return Repository{}, false
	}
	return d.f.Repositories[i], true
}

// repository is t's answers in the watched Repository r, where it pushed.
func (d *Derivation) repository(t domain.Ticket, r Repository) *RepositoryAnswers {
	rc := d.resultIn(t, r.Name)
	rc.Reruns = d.pendingReruns(rc.Record, rc.Latest.Commit, rc.Runs)
	// Work that has landed in the Repository stays landed: its CI no
	// longer waits on anything.
	if t.State != domain.Accepted || landedIn(t, r.Name) {
		return rc
	}
	d.unhandled(t, rc)
	if r.Policy.CIGateHolds() && rc.Result == api.CIRunning {
		rc.Waiting, rc.Unavailable = true, d.unavailable(r, rc)
	}
	rc.ItemReason, rc.ItemSince = itemReason(rc)
	return rc
}

// resultIn is t's answers in the watched Repository name, where it
// pushed, as far as its CI result: its pushed commits and their runs
// there, and its CI result and the commit it comes from.
func (d *Derivation) resultIn(t domain.Ticket, name string) *RepositoryAnswers {
	rc := &RepositoryAnswers{Name: name, Record: RecordName(d.key(), name), Pushed: PushedIn(d.key(), t, name)}
	rc.Latest = rc.Pushed[len(rc.Pushed)-1]
	rc.Runs = runsIn(d.KeptRuns(), rc.Record, rc.Pushed)
	rc.Commit, rc.Result = d.result(t, rc)
	return rc
}

// result is t's CI result in rc's Repository from its runs, and the
// commit it comes from: the newest of its result commits there that
// passed, if any has, otherwise its latest pushed commit there
// (code-central-430); no commit while it has no CI result. A latest
// pushed commit whose runs have all been pruned has no CI result: none is
// running.
func (d *Derivation) result(t domain.Ticket, rc *RepositoryAnswers) (commit string, result api.CIResult) {
	for _, pc := range d.ResultCommits(t, rc.Name, rc.Pushed) {
		if d.commitResult(rc.Record, pc.Commit, rc.Runs) == api.CIPassed {
			return pc.Commit, api.CIPassed
		}
	}
	latest := rc.Latest
	if d.f.Now.Sub(latest.Pushed) > Keep && !slices.ContainsFunc(rc.Runs, func(run domain.CIRun) bool { return run.Commit == latest.Commit }) {
		return "", ""
	}
	return latest.Commit, d.commitResult(rc.Record, latest.Commit, rc.Runs)
}

// unhandled marks rc, t's answers in one Repository, CI failed or CI
// cancelled when the human hasn't dealt with its latest pushed commit's
// result: chosen Land anyway, or, for a failure, opened a fix Ticket that
// is still open, or had Auto-fix open one that covers the commit's CI
// failed item.
func (d *Derivation) unhandled(t domain.Ticket, rc *RepositoryAnswers) {
	commit := rc.Latest.Commit
	if d.LandAnyway(rc) {
		return
	}
	var finished []domain.CIRun
	switch rc.Result {
	case api.CIFailed:
		if fix, ok := d.fixTicketOpen(rc.Record, commit); ok {
			rc.Fixing = &fix
			return
		}
		if fix, ok := d.covering(t, rc); ok {
			rc.Covering = &fix
			return
		}
		finished = FailedRuns(commit, rc.Runs)
		rc.Failure = &api.CIFailureSummary{Commit: commit, Workflows: []string{}}
		for _, run := range finished {
			rc.Failure.Workflows = append(rc.Failure.Workflows, run.Workflow)
		}
		slices.Sort(rc.Failure.Workflows)
		rc.Failure.Workflows = slices.Compact(rc.Failure.Workflows)
	case api.CICancelled:
		rc.Cancelled = true
		finished = RerunnableRuns(commit, rc.Runs)
	default:
		return
	}
	for _, run := range finished {
		if at := run.Finished; !at.IsZero() && (rc.Since.IsZero() || at.Before(rc.Since)) {
			rc.Since = at
		}
	}
	if rc.Since.IsZero() {
		rc.Since = rc.Latest.Pushed
	}
}

// unavailable is why rc, which the CI gate holds on a running result in
// r, is CI unavailable, or nil: it has gone UnavailableAfter since its
// push while the CI Watcher isn't Watching r, or with no runs reported
// for its latest pushed commit.
func (d *Derivation) unavailable(r Repository, rc *RepositoryAnswers) *api.CIUnavailableView {
	if d.f.Now.Sub(rc.Latest.Pushed) < UnavailableAfter {
		return nil
	}
	view := &api.CIUnavailableView{Commit: rc.Latest.Commit, Pushed: rc.Latest.Pushed}
	if !r.Watched {
		view.Cause, view.Message = api.CIWatcherNotWatching, r.Message
		return view
	}
	if slices.ContainsFunc(rc.Runs, func(run domain.CIRun) bool { return CountsFor(run, rc.Latest.Commit) }) {
		return nil
	}
	view.Cause = api.CINoRuns
	return view
}

// commitResult is the CI result of commit, in the Repository record
// names, from runs: running while a Re-run request waits on the CI
// Watcher, else its runs'.
func (d *Derivation) commitResult(record, commit string, runs []domain.CIRun) api.CIResult {
	if len(d.pendingReruns(record, commit, runs)) > 0 {
		return api.CIRunning
	}
	return ResultOf(commit, runs)
}

// pendingReruns are the Project's Re-run requests for commit, in the
// Repository record names, still waiting on the CI Watcher: those whose
// run has no later attempt in runs, until the request lapses. A request
// whose run has been pruned waits on nothing.
func (d *Derivation) pendingReruns(record, commit string, runs []domain.CIRun) []domain.CIRunAttempt {
	res := d.Response(record, commit)
	if d.f.Now.Sub(res.Rerun) >= RerunLapse {
		return nil
	}
	var out []domain.CIRunAttempt
	for _, a := range res.Reruns {
		kept, answered := false, false
		for _, run := range runs {
			if run.ID == a.ID && run.Commit == commit {
				kept = kept || run.Attempt == a.Attempt
				answered = answered || run.Attempt > a.Attempt
			}
		}
		if kept && !answered {
			out = append(out, a)
		}
	}
	return out
}

// runsIn are the Ticket-tracked runs, in the Repository record names, of
// pushed, whichever Ticket they were tracked against: Tickets sharing a
// pushed commit share its runs. Runs tracked against a CI Rule are left
// out.
func runsIn(runs []domain.CIRun, record string, pushed []domain.PushedCommit) []domain.CIRun {
	var mine []domain.CIRun
	for _, run := range runs {
		if run.Ticket != 0 && run.Repository == record && slices.ContainsFunc(pushed, func(p domain.PushedCommit) bool { return p.Commit == run.Commit }) {
			mine = append(mine, run)
		}
	}
	return mine
}

// landedIn reports whether t's work has landed in the Repository name
// while other Repositories still wait: a Partly landed Ticket's landed
// Repositories.
func landedIn(t domain.Ticket, name string) bool {
	return slices.ContainsFunc(t.Repositories, func(r domain.ChangedRepository) bool { return r.Name == name && r.Landed != nil })
}
