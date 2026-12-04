package notify_test

import (
	"context"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"

	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/core"
	"github.com/tomoram/code-central/ids"
	"github.com/tomoram/code-central/notify"
	"github.com/tomoram/code-central/store"
)

var t0 = time.Date(2026, 11, 7, 9, 30, 0, 0, time.UTC)

var ctx = context.Background()

const base = "http://localhost:7733"

// fakeSender records every Notification on a channel.
type fakeSender chan notify.Notification

func (s fakeSender) Send(n notify.Notification) error {
	s <- n
	return nil
}

type fixture struct {
	t     *testing.T
	core  *core.Core
	clock *clock.Fake
	sent  fakeSender
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	clk := clock.NewFake(t0)
	return &fixture{t: t, core: core.New(store.NewMemory(), clk, &ids.Sequence{}), clock: clk, sent: make(fakeSender, 16)}
}

// start runs notify until the test ends. Its timers are the Silent tick
// and, while events are gathered, the window.
func (f *fixture) start() {
	f.t.Helper()
	c, cancel := context.WithCancel(ctx)
	f.t.Cleanup(cancel)
	notify.Start(c, notify.Config{Source: f.core, Clock: f.clock, Sender: f.sent, BaseURL: base})
}

// project creates Project key with Spec <key>-1 and n Ready Tickets
// <key>-2 onwards.
func (f *fixture) project(key string, n int) {
	f.t.Helper()
	must(f.t)(f.core.CreateProject(ctx, api.CreateProjectInput{Key: key}))
	must(f.t)(f.core.CreateSpec(ctx, key, api.CreateSpecInput{Title: "Login", Body: "body\n"}))
	for i := range n {
		must(f.t)(f.core.CreateTicket(ctx, key, api.CreateTicketInput{Spec: "1", Title: "Task " + string(rune('A'+i)), State: domain.Ready}))
	}
}

// managedFactory sets up project's Managed Factory, so it has one to go
// Failed.
func (f *fixture) managedFactory(project string) {
	f.t.Helper()
	human := api.WithActor(ctx, api.Human)
	must(f.t)(f.core.SetManagedFactory(human, project, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/" + project}))
}

// claim claims ticket in project and returns the Claim ID.
func (f *fixture) claim(project, ticket string) string {
	f.t.Helper()
	res := must(f.t)(f.core.Claim(ctx, project, api.ClaimInput{Ticket: api.Ref(ticket), SessionID: "s-" + ticket}))
	return res.(api.ClaimResult).ClaimID
}

func (f *fixture) round(project, ticket string) {
	f.t.Helper()
	claim := f.claim(project, ticket)
	must(f.t)(f.core.PostRound(ctx, project, api.PostRoundInput{Ticket: api.Ref(ticket), ClaimID: claim,
		Questions: []api.QuestionInput{{Title: "Which?", Body: "A or B?"}}}))
}

func (f *fixture) failure(project, ticket string) {
	f.t.Helper()
	claim := f.claim(project, ticket)
	must(f.t)(f.core.ReportFailure(ctx, project, api.ReportFailureInput{Ticket: api.Ref(ticket), ClaimID: claim,
		WhatBroke: "tests", Why: "flaky", WhatToFix: "fix", WhereWorkStands: "branch"}))
}

// accepted finishes ticket in project on its own branch and accepts it.
func (f *fixture) accepted(project, ticket string) {
	f.t.Helper()
	claim := f.claim(project, ticket)
	must(f.t)(f.core.Finish(ctx, project, api.FinishInput{Ticket: api.Ref(ticket), ClaimID: claim, Summary: "done", Branch: project + "-" + ticket, Commit: "abc"}))
	must(f.t)(f.core.Accept(api.WithActor(ctx, api.Human), project, api.TicketInput{Ticket: api.Ref(ticket)}))
}

// closeWindow waits for notify to be holding events (Silent tick plus
// window timer) and moves the clock past the window.
func (f *fixture) closeWindow() {
	f.t.Helper()
	f.clock.BlockUntil(2)
	f.clock.Advance(notify.Window)
}

func (f *fixture) want(n notify.Notification) {
	f.t.Helper()
	select {
	case got := <-f.sent:
		if got != n {
			f.t.Fatalf("sent %+v\nwant %+v", got, n)
		}
	case <-time.After(5 * time.Second):
		f.t.Fatalf("nothing sent; want %+v", n)
	}
}

func (f *fixture) wantNothing() {
	f.t.Helper()
	select {
	case got := <-f.sent:
		f.t.Fatalf("unexpected Notification %+v", got)
	default:
	}
}

// must fails the test on a non-nil error from a call's last result.
func must(t *testing.T) func(any, error) any {
	return func(v any, err error) any {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return v
	}
}

func TestANewRoundSendsOneNotificationNamingTheTicketAfterTheWindow(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 1)
	f.start()
	f.round("acme", "2")
	f.closeWindow()
	f.want(notify.Notification{
		Title: "acme-2 has a new Round", Body: "Task A",
		URL: base + "/?view=inbox&ticket=acme-2", Tag: "acme-2", Path: "/?view=focus&ticket=acme-2",
	})
}

func TestANewFailureReportSendsOneNotification(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 1)
	f.start()
	f.failure("acme", "2")
	f.closeWindow()
	f.want(notify.Notification{
		Title: "acme-2 has a new Failure Report", Body: "Task A",
		URL: base + "/?view=inbox&ticket=acme-2", Tag: "acme-2", Path: "/?view=focus&ticket=acme-2",
	})
}

func TestABurstSendsOneSummary(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.project("beta", 2)
	f.start()
	f.round("acme", "2")
	f.round("acme", "3")
	f.round("beta", "2")
	f.failure("beta", "3")
	f.closeWindow()
	f.want(notify.Notification{
		Title: "Code Central", Body: "3 new Rounds, 1 failure across 2 Projects",
		URL: base + "/?view=inbox", Tag: "code-central", Path: "/?view=focus",
	})
}

func TestASummaryInOneProjectNamesIt(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.start()
	f.round("acme", "2")
	f.failure("acme", "3")
	f.closeWindow()
	f.want(notify.Notification{Title: "Code Central", Body: "1 new Round, 1 failure in acme", URL: base + "/?view=inbox", Tag: "code-central", Path: "/?view=focus"})
}

// The next window holds only what happened after the last one closed.
func TestEachWindowStartsEmpty(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.start()
	f.round("acme", "2")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-2 has a new Round", Body: "Task A", URL: base + "/?view=inbox&ticket=acme-2", Tag: "acme-2", Path: "/?view=focus&ticket=acme-2"})
	f.round("acme", "3")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-3 has a new Round", Body: "Task B", URL: base + "/?view=inbox&ticket=acme-3", Tag: "acme-3", Path: "/?view=focus&ticket=acme-3"})
}

// In Review and Answered count toward Needs Me but no agent is waiting,
// so they gather nothing: the window that follows holds only the Round.
func TestInReviewAndAnsweredNeverNotify(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 3)
	f.start()
	claim := f.claim("acme", "2")
	must(t)(f.core.Finish(ctx, "acme", api.FinishInput{Ticket: "2", ClaimID: claim, Summary: "done"}))
	f.round("acme", "3")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-3 has a new Round", Body: "Task B", URL: base + "/?view=inbox&ticket=acme-3", Tag: "acme-3", Path: "/?view=focus&ticket=acme-3"})

	must(t)(f.core.Answer(api.WithActor(ctx, api.Human), "acme", api.AnswerInput{Ticket: "3", Question: 1, Text: "A"}))
	f.round("acme", "4")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-4 has a new Round", Body: "Task C", URL: base + "/?view=inbox&ticket=acme-4", Tag: "acme-4", Path: "/?view=focus&ticket=acme-4"})
}

func TestAcceptedButNotLandedNeverNotifies(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.start()
	f.accepted("acme", "2")
	f.clock.BlockUntil(1)
	f.clock.Advance(core.NotLandedAfter + notify.Tick)
	f.clock.BlockUntil(1)
	f.clock.Advance(notify.Tick)
	f.round("acme", "3")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-3 has a new Round", Body: "Task B", URL: base + "/?view=inbox&ticket=acme-3", Tag: "acme-3", Path: "/?view=focus&ticket=acme-3"})
}

func TestToMergeNeverNotifies(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	must(t)(f.core.SetLandingMethod(api.WithActor(ctx, api.Human), "acme", api.SetLandingMethodInput{Method: domain.LandingBranch}))
	f.start()
	f.accepted("acme", "2")
	f.clock.BlockUntil(1)
	f.clock.Advance(notify.Tick)
	f.round("acme", "3")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-3 has a new Round", Body: "Task B", URL: base + "/?view=inbox&ticket=acme-3", Tag: "acme-3", Path: "/?view=focus&ticket=acme-3"})
}

func TestAClaimTurningSilentNotifiesOncePerCrossing(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.start()
	f.claim("acme", "2")
	f.clock.BlockUntil(1) // the Silent tick
	f.clock.Advance(core.SilentAfter)
	f.closeWindow()
	silent := notify.Notification{Title: "acme-2 has a Silent Claim", Body: "Task A", URL: base + "/?view=inbox&ticket=acme-2", Tag: "acme-2", Path: "/?view=focus&ticket=acme-2"}
	f.want(silent)

	// Still Silent on later ticks: nothing more.
	for range 3 {
		f.clock.BlockUntil(1)
		f.clock.Advance(notify.Tick)
	}
	f.round("acme", "3")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-3 has a new Round", Body: "Task B", URL: base + "/?view=inbox&ticket=acme-3", Tag: "acme-3", Path: "/?view=focus&ticket=acme-3"})

	// A ping ends the silence; crossing the mark again notifies again.
	f.core.Factories().Ping(ctx, "s-2")
	f.clock.BlockUntil(1)
	f.clock.Advance(notify.Tick)
	f.clock.BlockUntil(1)
	f.clock.Advance(core.SilentAfter)
	f.closeWindow()
	f.want(silent)
}

// tickActive moves the clock on by one tick of d, then pings ticket's
// session so its Claim stays active.
func (f *fixture) tickActive(ticket string, d time.Duration) {
	f.t.Helper()
	f.clock.BlockUntil(1)
	f.clock.Advance(d)
	f.core.Factories().Ping(ctx, "s-"+ticket)
}

func TestAClaimTurningLongNotifiesOncePerClaim(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.start()
	f.claim("acme", "2")
	for range 3 {
		f.tickActive("2", 20*time.Minute)
	}
	f.tickActive("2", time.Minute) // past core.LongAfter without a move
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-2 has a Long Claim", Body: "Task A", URL: base + "/?view=inbox&ticket=acme-2", Tag: "acme-2", Path: "/?view=focus&ticket=acme-2"})

	// Still Long on later ticks, then Silent, then Long again: the Silent
	// crossing notifies, the Claim never notifies as Long again.
	for range 3 {
		f.tickActive("2", notify.Tick)
	}
	f.clock.BlockUntil(1)
	f.clock.Advance(core.SilentAfter)
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-2 has a Silent Claim", Body: "Task A", URL: base + "/?view=inbox&ticket=acme-2", Tag: "acme-2", Path: "/?view=focus&ticket=acme-2"})
	f.tickActive("2", notify.Tick)
	f.tickActive("2", notify.Tick)
	f.round("acme", "3")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-3 has a new Round", Body: "Task B", URL: base + "/?view=inbox&ticket=acme-3", Tag: "acme-3", Path: "/?view=focus&ticket=acme-3"})
}

func TestStartupSendsOneSummaryWhenNeedsMeIsNotEmpty(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 3)
	f.project("beta", 1)
	f.round("acme", "2")
	f.failure("acme", "3")
	f.claim("beta", "2")
	f.clock.Advance(core.SilentAfter) // beta-2 is already Silent at startup
	f.start()
	f.want(notify.Notification{Title: "Code Central", Body: "3 Tickets need you across 2 Projects", URL: base + "/?view=inbox", Tag: "code-central", Path: "/?view=focus"})

	// beta-2 went into the summary, so it never notifies on its own.
	f.clock.BlockUntil(1)
	f.clock.Advance(notify.Tick)
	f.round("acme", "4")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-4 has a new Round", Body: "Task C", URL: base + "/?view=inbox&ticket=acme-4", Tag: "acme-4", Path: "/?view=focus&ticket=acme-4"})
}

func TestStartupSendsNothingWhenNeedsMeIsEmpty(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 1)
	f.start()
	f.wantNothing()
}

func TestStartupSummaryForOneTicket(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 1)
	f.round("acme", "2")
	f.start()
	f.want(notify.Notification{Title: "Code Central", Body: "1 Ticket needs you in acme", URL: base + "/?view=inbox", Tag: "code-central", Path: "/?view=focus"})
}

// ciWatcher reports the status of key's CI Watcher, turning CI Tracking
// on first if it is off.
func (f *fixture) ciWatcher(key string, state api.WatcherState, message string) {
	f.t.Helper()
	p := must(f.t)(f.core.GetProject(ctx, key)).(api.ProjectView)
	if !p.CI.Tracking {
		must(f.t)(f.core.SetCITracking(api.WithActor(ctx, api.Human), key, api.SetCITrackingInput{Tracking: true, Repository: "acme/web"}))
	}
	must(f.t)(f.core.ReportCIWatcherStatus(ctx, key, api.ReportWatcherStatusInput{State: state, Message: message, Fix: "Run gh auth login."}))
}

func TestACIWatcherGoingIntoAnErrorNotifiesOnceNotOncePerPoll(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 1)
	f.start()
	f.ciWatcher("acme", api.WatcherWatching, "")
	f.ciWatcher("acme", api.WatcherError, "gh isn't logged in")
	f.ciWatcher("acme", api.WatcherError, "gh isn't logged in")
	f.closeWindow()
	inError := notify.Notification{Title: "acme's CI Watcher is in error", Body: "gh isn't logged in", URL: base + "/?view=project-options&project=acme", Tag: "acme", Path: "/?view=focus"}
	f.want(inError)

	// Another error while in error is no new one; nor is it when the tick
	// looks again.
	f.ciWatcher("acme", api.WatcherError, "gh can't read acme/web")
	f.clock.Advance(notify.Tick)
	f.round("acme", "2")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-2 has a new Round", Body: "Task A", URL: base + "/?view=inbox&ticket=acme-2", Tag: "acme-2", Path: "/?view=focus&ticket=acme-2"})

	// Back to Watching, then into an error again: one more.
	f.ciWatcher("acme", api.WatcherWatching, "")
	f.ciWatcher("acme", api.WatcherError, "gh isn't logged in")
	f.closeWindow()
	f.want(inError)
	f.wantNothing()
}

// Turning CI Tracking off and on again forgets the status, but an error
// after it still notifies.
func TestACIWatcherErrorAfterCITrackingIsTurnedBackOnNotifies(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 0)
	f.start()
	f.ciWatcher("acme", api.WatcherError, "gh isn't logged in")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme's CI Watcher is in error", Body: "gh isn't logged in", URL: base + "/?view=project-options&project=acme", Tag: "acme", Path: "/?view=focus"})
	must(t)(f.core.SetCITracking(api.WithActor(ctx, api.Human), "acme", api.SetCITrackingInput{Tracking: false, Repository: "acme/web"}))
	f.ciWatcher("acme", api.WatcherError, "gh isn't logged in")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme's CI Watcher is in error", Body: "gh isn't logged in", URL: base + "/?view=project-options&project=acme", Tag: "acme", Path: "/?view=focus"})
}

// An error that clears before notify looks still notifies, with its own
// message: the tick catches it when its notice was missed.
func TestACIWatcherErrorThatClearedBeforeNotifyLookedStillNotifies(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 0)
	f.ciWatcher("acme", api.WatcherWatching, "")
	f.start()
	f.ciWatcher("acme", api.WatcherError, "gh isn't logged in")
	f.ciWatcher("acme", api.WatcherWatching, "")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme's CI Watcher is in error", Body: "gh isn't logged in", URL: base + "/?view=project-options&project=acme", Tag: "acme", Path: "/?view=focus"})
	f.wantNothing()
}

// issueWatcher reports the status of key's Issue Watcher, as the
// integration Actor, turning GitHub Issues on first if it is off.
func (f *fixture) issueWatcher(key string, in api.ReportWatcherStatusInput) {
	f.t.Helper()
	p := must(f.t)(f.core.GetProject(ctx, key)).(api.ProjectView)
	if !p.GitHubIssues.On {
		must(f.t)(f.core.SetGitHubIssues(api.WithActor(ctx, api.Human), key, api.SetGitHubIssuesInput{On: true, Repositories: []string{"acme/web"}}))
	}
	must(f.t)(f.core.ReportIssueWatcherStatus(api.WithActor(ctx, api.Integration), key, in))
}

// The Issue Watcher's errors notify as the CI Watcher's do, once each
// time it goes into one, named as the Issue Watcher's; being
// rate-limited is Watching, so it sends none.
func TestAnIssueWatcherGoingIntoAnErrorNotifiesOnceAndARateLimitNever(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 0)
	f.start()
	f.issueWatcher("acme", api.ReportWatcherStatusInput{State: api.WatcherWatching})
	f.issueWatcher("acme", api.ReportWatcherStatusInput{State: api.WatcherWatching, RateLimitedUntil: t0.Add(time.Hour)})
	inError := api.ReportWatcherStatusInput{State: api.WatcherError, Problem: api.ProblemNoTriage, Message: "gh can't triage acme/web", Fix: "Give it triage."}
	f.issueWatcher("acme", inError)
	f.issueWatcher("acme", inError)
	f.closeWindow()
	f.want(notify.Notification{Title: "acme's Issue Watcher is in error", Body: "gh can't triage acme/web", URL: base + "/?view=project-options&project=acme", Tag: "acme", Path: "/?view=focus"})
	f.wantNothing()
}

// pushed turns CI Tracking and Merge + Push on for project and reports
// commit as ticket's pushed commit; ticket must be Accepted.
func (f *fixture) pushed(project, ticket, commit string) {
	f.t.Helper()
	human := api.WithActor(ctx, api.Human)
	if p := must(f.t)(f.core.GetProject(ctx, project)).(api.ProjectView); !p.CI.Tracking {
		must(f.t)(f.core.SetCITracking(human, project, api.SetCITrackingInput{Tracking: true, Repository: "acme/web"}))
		must(f.t)(f.core.SetLandingMethod(human, project, api.SetLandingMethodInput{Method: domain.LandingMerge, Push: true, Remote: "origin"}))
	}
	must(f.t)(f.core.ReportPushedCommit(ctx, project, api.ReportPushedCommitInput{Ticket: api.Ref(ticket), Commit: commit}))
}

// ciRun reports one run of ci.yml on commit, tracked against ticket, as
// the CI Watcher.
func (f *fixture) ciRun(project, ticket, commit string, id int64, status domain.CIRunStatus, conclusion domain.CIConclusion) {
	f.t.Helper()
	must(f.t)(f.core.ReportCIRuns(ctx, project, api.ReportCIRunsInput{Runs: []api.CIRunView{{ID: id, Attempt: 1, Workflow: "ci.yml",
		Commit: commit, Status: status, Conclusion: conclusion, Ticket: project + "-" + ticket}}}))
}

func TestATicketGoingToCIFailedNotifiesOnce(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.accepted("acme", "2")
	f.pushed("acme", "2", "abc123")
	f.start()
	f.ciRun("acme", "2", "abc123", 1, domain.CIInProgress, "")
	f.ciRun("acme", "2", "abc123", 1, domain.CICompleted, domain.CIFailure)
	// Another failed run on the same commit is the same CI failed.
	f.ciRun("acme", "2", "abc123", 2, domain.CICompleted, domain.CIFailure)
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-2's CI failed", Body: "Task A", URL: base + "/?view=inbox&ticket=acme-2", Tag: "acme-2", Path: "/?view=focus&ticket=acme-2"})

	// Nor does the tick's look say it again.
	f.clock.Advance(notify.Tick)
	f.round("acme", "3")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-3 has a new Round", Body: "Task B", URL: base + "/?view=inbox&ticket=acme-3", Tag: "acme-3", Path: "/?view=focus&ticket=acme-3"})
	f.wantNothing()
}

// A Ticket already CI failed at startup goes into the startup summary
// rather than notifying on its own.
func TestATicketAlreadyCIFailedAtStartupIsInTheStartupSummary(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.accepted("acme", "2")
	f.pushed("acme", "2", "abc123")
	f.ciRun("acme", "2", "abc123", 1, domain.CICompleted, domain.CIFailure)
	f.start()
	f.want(notify.Notification{Title: "Code Central", Body: "1 Ticket needs you in acme", URL: base + "/?view=inbox", Tag: "code-central", Path: "/?view=focus"})
	f.clock.BlockUntil(1)
	f.clock.Advance(notify.Tick)
	f.round("acme", "3")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-3 has a new Round", Body: "Task B", URL: base + "/?view=inbox&ticket=acme-3", Tag: "acme-3", Path: "/?view=focus&ticket=acme-3"})
	f.wantNothing()
}

// A cancelled CI run is an ordinary Needs Me reason: no CI-failed alert,
// only the startup summary counts it.
func TestATicketGoingToCICancelledSendsNoCIFailedAlert(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.accepted("acme", "2")
	f.pushed("acme", "2", "abc123")
	f.start()
	f.ciRun("acme", "2", "abc123", 1, domain.CICompleted, domain.CICancelled)
	f.round("acme", "3")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-3 has a new Round", Body: "Task B", URL: base + "/?view=inbox&ticket=acme-3", Tag: "acme-3", Path: "/?view=focus&ticket=acme-3"})
	f.wantNothing()
}

func TestATicketAlreadyCICancelledAtStartupIsInTheStartupSummary(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.accepted("acme", "2")
	f.pushed("acme", "2", "abc123")
	f.ciRun("acme", "2", "abc123", 1, domain.CICompleted, domain.CICancelled)
	f.start()
	f.want(notify.Notification{Title: "Code Central", Body: "1 Ticket needs you in acme", URL: base + "/?view=inbox", Tag: "code-central", Path: "/?view=focus"})
}

// Tickets waiting on one pushed commit share its CI failed item
// (code-central-432), so its failure notifies once, not once per Ticket.
func TestTicketsSharingAPushedCommitNotifyItsCIFailureOnce(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 2)
	f.accepted("acme", "2")
	f.accepted("acme", "3")
	f.pushed("acme", "2", "abc123")
	f.pushed("acme", "3", "abc123")
	f.start()
	f.ciRun("acme", "2", "abc123", 1, domain.CICompleted, domain.CIFailure)
	f.closeWindow()
	f.want(notify.Notification{Title: "acme-2's CI failed", Body: "Task A", URL: base + "/?view=inbox&ticket=acme-2", Tag: "acme-2", Path: "/?view=focus&ticket=acme-2"})
	f.wantNothing()
}

func TestAManagedFactoryGoingFailedNotifiesOnceWithTheReason(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 1)
	f.managedFactory("acme")
	f.start()
	f.core.FailManagedFactory(ctx, "acme", "the login expired")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme's Managed Factory failed", Body: "the login expired", URL: base + "/?view=project-options&project=acme", Tag: "acme", Path: "/?view=focus"})

	// The tick looking again finds nothing new; the next failure is one
	// more.
	f.clock.Advance(notify.Tick)
	f.core.FailManagedFactory(ctx, "acme", ".mcp.json isn't committed on main")
	f.closeWindow()
	f.want(notify.Notification{Title: "acme's Managed Factory failed", Body: ".mcp.json isn't committed on main", URL: base + "/?view=project-options&project=acme", Tag: "acme", Path: "/?view=focus"})
	f.wantNothing()
}

func TestAManagedFactoryCrashStreakReachingTheLongestWaitNotifiesOnceNotOncePerCrash(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 1)
	f.start()
	f.core.ReportManagedFactoryRun(ctx, "acme", api.ManagedFactoryRunReport{Restarts: 9, LastLine: "panic: boom"})
	f.core.ReportManagedFactoryRun(ctx, "acme", api.ManagedFactoryRunReport{Restarts: 10, LastLine: "panic: boom", Ceiling: true})
	f.core.ReportManagedFactoryRun(ctx, "acme", api.ManagedFactoryRunReport{Restarts: 11, LastLine: "panic: boom again", Ceiling: true})
	f.closeWindow()
	f.want(notify.Notification{Title: "acme's Managed Factory keeps crashing", Body: "panic: boom", URL: base + "/?view=project-options&project=acme", Tag: "acme", Path: "/?view=focus"})
	f.wantNothing()
}

func TestManagedFactoryEventsCountInASummary(t *testing.T) {
	f := newFixture(t)
	f.project("acme", 1)
	f.project("beta", 1)
	f.managedFactory("acme")
	f.start()
	f.core.FailManagedFactory(ctx, "acme", "the login expired")
	f.core.ReportManagedFactoryRun(ctx, "beta", api.ManagedFactoryRunReport{Restarts: 10, LastLine: "panic: boom", Ceiling: true})
	f.closeWindow()
	f.want(notify.Notification{Title: "Code Central", Body: "1 Managed Factory failure, 1 crashing Managed Factory across 2 Projects", URL: base + "/?view=inbox", Tag: "code-central", Path: "/?view=focus"})
}
