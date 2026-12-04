package ci_test

import (
	"time"

	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
)

// t0 is when every world starts; at is m minutes after it.
var t0 = time.Date(2026, 3, 2, 9, 0, 0, 0, time.UTC)

func at(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }

// The Landing Policies, each with CI Tracking on: the CI gate holds under
// gate alone.
var (
	gate        = domain.NewLandingPolicy(domain.LandingMerge, true, false, false, true, false)
	branch      = domain.NewLandingPolicy(domain.LandingBranch, true, false, false, true, false)
	pullRequest = domain.NewLandingPolicy(domain.LandingPullRequest, true, false, false, true, false)
	untracked   = domain.NewLandingPolicy(domain.LandingPullRequest, true, false, false, false, false)
)

// watched is the Repository name under policy, which CI Tracking and the
// CI Watcher both watch.
func watched(name string, policy domain.LandingPolicy) ci.Repository {
	return ci.Repository{Name: name, Policy: policy, Tracked: true, Watched: true}
}

// facts are acme's, at minute now, with repos, the Home Repository named
// acme among them.
func facts(now int, repos ...ci.Repository) ci.Facts {
	return ci.Facts{Project: domain.Project{Key: "acme"}, Now: at(now), Repositories: repos, Default: gate}
}

// accepted is Ticket n Accepted, with pushes.
func accepted(n int, pushes ...domain.PushedCommit) domain.Ticket {
	return domain.Ticket{Number: n, State: domain.Accepted, PushedCommits: pushes}
}

// push is commit pushed in the Repository repo, "" for the Home, at
// minute m.
func push(repo, commit string, m int) domain.PushedCommit {
	return domain.PushedCommit{Repository: repo, Commit: commit, Pushed: at(m)}
}

// run is attempt 1 of run id of ci.yml on commit in the Home Repository,
// tracked against acme-2, finished at minute m unless running.
func run(id int64, commit string, conclusion domain.CIConclusion, m int) domain.CIRun {
	r := domain.CIRun{ID: id, Attempt: 1, Workflow: "ci.yml", Commit: commit, Ticket: 2, Status: domain.CICompleted, Conclusion: conclusion, Started: at(m), Finished: at(m)}
	if conclusion == "" {
		r.Status, r.Finished = domain.CIInProgress, time.Time{}
	}
	return r
}

// in is r in the Repository repo.
func in(repo string, r domain.CIRun) domain.CIRun {
	r.Repository = repo
	return r
}

// attempt is r at attempt n.
func attempt(n int, r domain.CIRun) domain.CIRun {
	r.Attempt = n
	return r
}

// workflow is r of workflow w.
func workflow(w string, r domain.CIRun) domain.CIRun {
	r.Workflow = w
	return r
}

const running domain.CIConclusion = ""

// failing are runs failing each of commits, finished at minute 5.
func failing(commits ...string) []domain.CIRun {
	var runs []domain.CIRun
	for i, c := range commits {
		runs = append(runs, run(int64(i+1), c, domain.CIFailure, 5))
	}
	return runs
}
