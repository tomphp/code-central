package ci_test

import (
	"slices"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
)

// rerunAsked is the human's Re-run request for aaa's run 1, attempt 1,
// at minute m.
func rerunAsked(m int) []domain.CIResponse {
	return []domain.CIResponse{{Commit: "aaa", Rerun: at(m), Reruns: []domain.CIRunAttempt{{ID: 1, Attempt: 1}}}}
}

func TestAReRunRequestWaitsForTheRunsNewAttempt(t *testing.T) {
	failed := run(1, "aaa", domain.CIFailure, 2)
	steps := []struct {
		name    string
		now     int
		asked   bool
		runs    []domain.CIRun
		result  api.CIResult
		failed  bool
		pending int
	}{
		{name: "failed", now: 3, runs: []domain.CIRun{failed}, result: api.CIFailed, failed: true},
		{name: "Re-run requested", now: 4, asked: true, runs: []domain.CIRun{failed}, result: api.CIRunning, pending: 1},
		{name: "new attempt running", now: 5, asked: true, runs: []domain.CIRun{failed, attempt(2, run(1, "aaa", running, 5))}, result: api.CIRunning},
		{name: "new attempt passes", now: 6, asked: true, runs: []domain.CIRun{failed, attempt(2, run(1, "aaa", domain.CISuccess, 6))}, result: api.CIPassed},
		{name: "lapsed", now: 3 + int(ci.RerunLapse/time.Minute), asked: true, runs: []domain.CIRun{failed}, result: api.CIFailed, failed: true},
		{name: "its run pruned", now: 4, asked: true, runs: []domain.CIRun{run(2, "aaa", domain.CIFailure, 2)}, result: api.CIFailed, failed: true},
	}
	for _, s := range steps {
		t.Run(s.name, func(t *testing.T) {
			f := facts(s.now, watched("acme", gate))
			f.Runs = s.runs
			if s.asked {
				f.Project.CIResponses = rerunAsked(3)
			}
			a := ci.Derive(f).Ticket(accepted(2, push("", "aaa", 1)))
			rc := a.In("acme")
			if a.Result != s.result || a.Failed != s.failed || len(rc.Reruns) != s.pending || a.Waiting != (s.result == api.CIRunning) {
				t.Fatalf("result %q, failed %v, reruns %v, waiting %v; want %q, failed %v, %d pending", a.Result, a.Failed, rc.Reruns, a.Waiting, s.result, s.failed, s.pending)
			}
		})
	}
}

func TestTheCIWatcherWatchesAPushedCommitUntilItsWaitEnds(t *testing.T) {
	newly, limit := int(ci.NewlyPushed/time.Minute), int(ci.WaitLimit/time.Minute)
	cases := []struct {
		name  string
		now   int
		runs  []domain.CIRun
		asked bool
		want  bool
	}{
		{name: "newly pushed, no runs yet", now: newly - 1, want: true},
		{name: "past newly pushed, no runs", now: newly, want: true},
		{name: "running", now: limit - 1, runs: []domain.CIRun{run(1, "aaa", running, 2)}, want: true},
		{name: "past the wait limit while running", now: limit, runs: []domain.CIRun{run(1, "aaa", running, 2)}},
		{name: "finished, newly pushed", now: newly - 1, runs: []domain.CIRun{run(1, "aaa", domain.CISuccess, 2)}, want: true},
		{name: "finished, past newly pushed", now: newly, runs: []domain.CIRun{run(1, "aaa", domain.CISuccess, 2)}},
		{name: "a Re-run request starts the wait again", now: limit + 2, runs: []domain.CIRun{run(1, "aaa", domain.CIFailure, 2)}, asked: true, want: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := facts(c.now+1, watched("acme", gate))
			f.Runs = c.runs
			if c.asked {
				f.Project.CIResponses = rerunAsked(limit)
			}
			d := ci.Derive(f)
			pc := push("", "aaa", 1)
			if got := d.Watched(d.Ticket(accepted(2, pc)).In("acme"), pc); got != c.want {
				t.Fatalf("watched %v, want %v", got, c.want)
			}
		})
	}
}

func TestATicketTheGateHoldsIsCIUnavailableOnceItWaitedTooLong(t *testing.T) {
	after := int(ci.UnavailableAfter / time.Minute)
	cases := []struct {
		name    string
		now     int
		runs    []domain.CIRun
		watcher bool
		cause   api.CIUnavailableCause
	}{
		{name: "not yet", now: after - 1, watcher: true},
		{name: "no runs", now: after, watcher: true, cause: api.CINoRuns},
		{name: "a run reported", now: after, watcher: true, runs: []domain.CIRun{run(1, "aaa", running, 2)}},
		{name: "only an ignored run", now: after, watcher: true, runs: []domain.CIRun{ignored(run(1, "aaa", running, 2))}, cause: api.CINoRuns},
		{name: "the Watcher not watching", now: after, runs: []domain.CIRun{run(1, "aaa", running, 2)}, cause: api.CIWatcherNotWatching},
		{name: "the Watcher not watching, not yet", now: after - 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := watched("acme", gate)
			r.Watched = c.watcher
			if !c.watcher {
				r.Message = "gh can't read acme/web"
			}
			f := facts(c.now+1, r)
			f.Runs = c.runs
			a := ci.Derive(f).Ticket(accepted(2, push("", "aaa", 1)))
			if !a.Waiting {
				t.Fatal("not waiting, want the gate to hold it on its running result")
			}
			got := a.Unavailable
			if c.cause == "" {
				if got != nil {
					t.Fatalf("unavailable %+v, want nil", got)
				}
				return
			}
			want := api.CIUnavailableView{Commit: "aaa", Pushed: at(1), Cause: c.cause, Message: r.Message}
			if got == nil || *got != want {
				t.Fatalf("unavailable %+v, want %+v", got, want)
			}
		})
	}
}

func ignored(r domain.CIRun) domain.CIRun {
	r.Ignored = true
	return r
}

func TestRunsFinishedMoreThan30DaysAgoArePruned(t *testing.T) {
	keep := int(ci.Keep / time.Minute)
	f := facts(keep+3, watched("acme", gate))
	f.Runs = []domain.CIRun{run(1, "aaa", domain.CIFailure, 2), run(2, "bbb", domain.CISuccess, 3), run(3, "ccc", running, 1)}
	d := ci.Derive(f)
	ids := func() (out []int64) {
		for _, r := range d.KeptRuns() {
			out = append(out, r.ID)
		}
		return out
	}()
	if !slices.Equal(ids, []int64{2, 3}) {
		t.Fatalf("kept %v, want runs 2 and 3: run 1 finished more than 30 days ago", ids)
	}
	if a := d.Ticket(accepted(2, push("", "aaa", 1))); a.Result != "" || len(a.Repositories) != 1 || a.In("acme").Commit != "" {
		t.Fatalf("result %q, want none once a long-pushed commit's runs are all pruned", a.Result)
	}
	if a := d.Ticket(accepted(3, push("", "bbb", 1))); a.Result != api.CIPassed {
		t.Fatalf("result %q, want bbb's kept run's passed", a.Result)
	}
}
