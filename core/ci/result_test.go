package ci_test

import (
	"slices"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
)

// A Ticket's CI result under the CI gate (code-central-430): passed if any
// of its pushed commits since it last moved back to Ready passed, else its
// latest pushed commit's.
func TestTheCIResultAndTheCommitItComesFrom(t *testing.T) {
	cases := []struct {
		name       string
		policy     domain.LandingPolicy
		backTo     int
		pushes     []domain.PushedCommit
		runs       []domain.CIRun
		result     api.CIResult
		commit     string
		waitingOn  bool
		failedWith []string
	}{
		{name: "a later commit still running", policy: gate,
			pushes: []domain.PushedCommit{push("", "aaa", 1), push("", "bbb", 2)},
			runs:   []domain.CIRun{run(1, "aaa", domain.CIFailure, 1)},
			result: api.CIRunning, commit: "bbb", waitingOn: true},
		{name: "a later commit that passed", policy: gate,
			pushes: []domain.PushedCommit{push("", "aaa", 1), push("", "bbb", 2)},
			runs:   []domain.CIRun{run(1, "aaa", domain.CIFailure, 1), run(2, "bbb", domain.CISuccess, 3)},
			result: api.CIPassed, commit: "bbb"},
		{name: "an earlier commit passing after a later one failed", policy: gate,
			pushes: []domain.PushedCommit{push("", "aaa", 1), push("", "bbb", 2)},
			runs:   []domain.CIRun{run(1, "aaa", domain.CISuccess, 4), run(2, "bbb", domain.CIFailure, 3)},
			result: api.CIPassed, commit: "aaa"},
		{name: "the later commit failing while the earlier runs", policy: gate,
			pushes: []domain.PushedCommit{push("", "aaa", 1), push("", "bbb", 2)},
			runs:   []domain.CIRun{run(1, "aaa", running, 1), run(2, "bbb", domain.CIFailure, 3)},
			result: api.CIFailed, commit: "bbb", failedWith: []string{"ci.yml"}},
		{name: "a commit pushed before the last send-back never counts", policy: gate, backTo: 2,
			pushes: []domain.PushedCommit{push("", "aaa", 1), push("", "bbb", 3)},
			runs:   []domain.CIRun{attempt(2, run(1, "aaa", domain.CISuccess, 4)), run(2, "bbb", domain.CIFailure, 3)},
			result: api.CIFailed, commit: "bbb", failedWith: []string{"ci.yml"}},
		{name: "a passing run on a commit whose other workflow failed", policy: gate,
			pushes: []domain.PushedCommit{push("", "aaa", 1), push("", "bbb", 2)},
			runs: []domain.CIRun{run(1, "aaa", domain.CISuccess, 1), workflow("lint.yml", run(2, "aaa", domain.CIFailure, 1)),
				run(3, "bbb", domain.CISuccess, 3), workflow("lint.yml", run(4, "bbb", domain.CIFailure, 3))},
			result: api.CIFailed, commit: "bbb", failedWith: []string{"lint.yml"}},
		{name: "a passing run on a commit whose other workflow runs", policy: gate,
			pushes: []domain.PushedCommit{push("", "aaa", 1), push("", "bbb", 2)},
			runs: []domain.CIRun{run(1, "aaa", domain.CISuccess, 1), workflow("lint.yml", run(2, "aaa", running, 1)),
				run(3, "bbb", domain.CISuccess, 3), workflow("lint.yml", run(4, "bbb", running, 3))},
			result: api.CIRunning, commit: "bbb", waitingOn: true},
		{name: "outside the gate, Branch reads the latest", policy: branch,
			pushes: []domain.PushedCommit{push("", "aaa", 1), push("", "bbb", 2)},
			runs:   []domain.CIRun{run(1, "aaa", domain.CISuccess, 4), run(2, "bbb", domain.CIFailure, 3)},
			result: api.CIFailed, commit: "bbb", failedWith: []string{"ci.yml"}},
		{name: "outside the gate, Pull Request reads the latest", policy: pullRequest,
			pushes: []domain.PushedCommit{push("", "aaa", 1), push("", "bbb", 2)},
			runs:   []domain.CIRun{run(1, "aaa", domain.CISuccess, 4), run(2, "bbb", domain.CIFailure, 3)},
			result: api.CIFailed, commit: "bbb", failedWith: []string{"ci.yml"}},
		{name: "outside the gate nothing waits", policy: branch,
			pushes: []domain.PushedCommit{push("", "aaa", 1)},
			result: api.CIRunning, commit: "aaa"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := facts(5, watched("acme", c.policy))
			f.Runs = c.runs
			tk := accepted(2, c.pushes...)
			tk.Head.BackToReady = at(c.backTo)
			a := ci.Derive(f).Ticket(tk)
			rc := a.In("acme")
			if a.Result != c.result || rc.Commit != c.commit || a.Waiting != c.waitingOn {
				t.Fatalf("result %q from %q, waiting %v; want %q from %q, waiting %v", a.Result, rc.Commit, a.Waiting, c.result, c.commit, c.waitingOn)
			}
			if got := failedWith(rc); !slices.Equal(got, c.failedWith) {
				t.Fatalf("failed with %v, want %v", got, c.failedWith)
			}
		})
	}
}

func failedWith(rc *ci.RepositoryAnswers) []string {
	if rc.Failure == nil {
		return nil
	}
	return rc.Failure.Workflows
}

func TestFailedAndCancelledAreEachSinceTheirFirstRunFinished(t *testing.T) {
	for _, c := range []struct {
		conclusion domain.CIConclusion
		failed     bool
	}{{domain.CIFailure, true}, {domain.CICancelled, false}} {
		f := facts(10, watched("acme", gate))
		f.Runs = []domain.CIRun{run(1, "aaa", c.conclusion, 4), workflow("lint.yml", run(2, "aaa", c.conclusion, 3))}
		a := ci.Derive(f).Ticket(accepted(2, push("", "aaa", 1)))
		if a.Failed != c.failed || a.Cancelled == c.failed || !a.Since.Equal(at(3)) {
			t.Fatalf("%s: failed %v, cancelled %v, since %v; want since %v", c.conclusion, a.Failed, a.Cancelled, a.Since, at(3))
		}
	}
}

func TestOnlyAnAcceptedTicketNotLandedThereWaitsOrFails(t *testing.T) {
	landed := accepted(2, push("", "aaa", 1))
	landed.Repositories = []domain.ChangedRepository{{Name: "acme", Landed: &domain.Landed{}}}
	inProgress := accepted(2, push("", "aaa", 1))
	inProgress.State = domain.InProgress
	for name, tk := range map[string]domain.Ticket{"landed there": landed, "In Progress": inProgress} {
		f := facts(5, watched("acme", gate))
		f.Runs = []domain.CIRun{run(1, "aaa", domain.CIFailure, 2)}
		a := ci.Derive(f).Ticket(tk)
		if a.Result != api.CIFailed || a.Failed || a.Waiting {
			t.Fatalf("%s: result %q, failed %v, waiting %v; want failed, but neither CI failed nor waiting", name, a.Result, a.Failed, a.Waiting)
		}
	}
}

func TestAChosenLandAnywayLeavesTheFailureHandled(t *testing.T) {
	f := facts(5, watched("acme", gate))
	f.Runs = []domain.CIRun{run(1, "aaa", domain.CIFailure, 2)}
	f.Project.CIResponses = []domain.CIResponse{{Commit: "aaa", LandAnyway: at(3)}}
	d := ci.Derive(f)
	a := d.Ticket(accepted(2, push("", "aaa", 1)))
	if a.Result != api.CIFailed || a.Failed || !d.LandAnyway(a.In("acme")) {
		t.Fatalf("result %q, failed %v; want failed, handled by Land anyway", a.Result, a.Failed)
	}
}
