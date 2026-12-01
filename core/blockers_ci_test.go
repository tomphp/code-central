package core_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/store"
)

// A Blocker that is Accepted and waiting on CI blocks until it lands,
// whatever its CI result (ADR 0019), so the Blocker rule reads no CI Runs.

// gatedBlocker puts acme under Merge + Push with CI Tracking on, and makes
// Ticket n Accepted with commit abc123 pushed now.
func (f fixture) gatedBlocker(t *testing.T, n int) {
	t.Helper()
	err := f.store.Update(func(w store.Writer) error {
		p, _ := w.Project("acme")
		p.Landing = domain.Landing{Method: domain.LandingMerge, Push: true, Remote: "origin"}
		p.CI = trackingOn("acme/web")
		return w.PutProject(p)
	})
	if err != nil {
		t.Fatal(err)
	}
	err = f.store.Update(func(w store.Writer) error {
		tk, _ := w.Ticket("acme", n)
		tk.State = domain.Accepted
		tk.PushedCommits = []domain.PushedCommit{{Commit: "abc123", Pushed: f.clock.Now()}}
		return w.PutTicket("acme", tk)
	})
	if err != nil {
		t.Fatal(err)
	}
}

// noticesOf are the change notices sent while do runs.
func (f fixture) noticesOf(t *testing.T, do func()) map[events.Event]bool {
	t.Helper()
	got := map[events.Event]bool{}
	for _, e := range f.noticesSent(t, do) {
		got[e] = true
	}
	return got
}

// noticesSent are the change notices sent while do runs, in order. The
// Bus publishes synchronously, so they are all buffered when do returns.
func (f fixture) noticesSent(t *testing.T, do func()) []events.Event {
	t.Helper()
	notices, stop := f.core.Events().Subscribe()
	defer stop()
	do()
	var sent []events.Event
	for len(notices) > 0 {
		sent = append(sent, <-notices)
	}
	return sent
}

// reportRun reports, as the CI Watcher, a run of ci.yml on abc123
// tracked against ticket.
func (f fixture) reportRun(t *testing.T, ticket string, status domain.CIRunStatus, conclusion domain.CIConclusion) {
	t.Helper()
	started := f.clock.Now()
	run := api.CIRunView{ID: 1, Attempt: 1, Workflow: "ci.yml", Name: "CI", Branch: "main", Commit: "abc123",
		Status: status, Conclusion: conclusion, Started: &started, URL: "https://github.com/acme/web/actions/runs/1", Ticket: ticket}
	if status == domain.CICompleted {
		run.Finished = &started
	}
	if _, err := f.core.ReportCIRuns(ctx, "acme", api.ReportCIRunsInput{Runs: []api.CIRunView{run}}); err != nil {
		t.Fatal(err)
	}
}

func TestATicketBlockedByAnAcceptedTicketStaysBlockedWhateverItsCIResult(t *testing.T) {
	f := newFixture(t)
	f.work(t, domain.Ready, domain.Ready) // acme-2, acme-3
	f.addBlocker(t, "acme-2", "acme-3")
	f.gatedBlocker(t, 3)
	for _, c := range []struct {
		status     domain.CIRunStatus
		conclusion domain.CIConclusion
	}{{domain.CIInProgress, ""}, {domain.CICompleted, domain.CISuccess}, {domain.CICompleted, domain.CIFailure}} {
		f.reportRun(t, "acme-3", c.status, c.conclusion)
		if v := f.get(t, "acme-2"); !v.Blocked || v.Claimable {
			t.Fatalf("blocked %v claimable %v, want acme-3 blocking with its run %s %s", v.Blocked, v.Claimable, c.status, c.conclusion)
		}
	}
	_, err := f.core.Claim(ctx, "acme", api.ClaimInput{Ticket: "acme-2"})
	var e *api.Error
	if !errors.As(err, &e) || e.Code != api.ActionNotAllowed || !strings.Contains(e.Message, "acme-3 (Accepted)") {
		t.Fatalf("claim: %v, want it refused naming acme-3 (Accepted)", err)
	}
}

func TestACIRunReportSendsNoNoticeToDependantsOfTheTicket(t *testing.T) {
	f := newFixture(t)
	f.work(t, domain.Ready, domain.Ready) // acme-2, acme-3
	f.addBlocker(t, "acme-2", "acme-3")
	f.gatedBlocker(t, 3)

	got := f.noticesOf(t, func() { f.reportRun(t, "acme-3", domain.CICompleted, domain.CISuccess) })
	if !got[events.Event{Type: events.TicketChanged, Project: "acme", ID: "acme-3"}] {
		t.Fatalf("notices %v, want ticket.changed for acme-3", got)
	}
	if got[events.Event{Type: events.TicketChanged, Project: "acme", ID: "acme-2"}] {
		t.Fatalf("notices %v, want none for acme-2, whose Blocker's CI result it doesn't show", got)
	}
}
