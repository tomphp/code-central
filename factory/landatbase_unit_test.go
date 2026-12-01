package factory

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/client"
	"github.com/tomoram/code-central/domain"
)

// The sequencing of landing a Ticket at a pushed Base (Spec
// code-central-1301), through the call both the Ticket and the Spec
// routes make for each Ticket once its work is in the Base: the Push, the
// CI gate, the Push report and the land call, in that order.

// landAtBase lands id at commit, which is in main of the Repository name,
// as both routes do, and reports whether landing can go on. Each
// Repository takes its Push remote from the Project, as syncing does.
func (w *landWorld) landAtBase(id, name, commit string) bool {
	w.t.Helper()
	ctx := context.Background()
	p, ok := w.l.landing(ctx)
	if !ok {
		w.t.Fatal("the landing step can't read the Project")
	}
	for _, v := range p.Repositories {
		if r := w.l.repos.named(v.Name); r != nil {
			r.listedAs(v)
		}
	}
	return w.l.atBase.landTicket(ctx, w.ticket(id), p, w.l.repos.named(name), "main", commit)
}

// trackCI turns CI Tracking on as the human.
func (w *landWorld) trackCI() {
	w.t.Helper()
	if _, err := w.human.SetCITracking(context.Background(), "acme", api.SetCITrackingInput{Tracking: true, Repository: "acme/web"}); err != nil {
		w.t.Fatal(err)
	}
}

// ciPassed reports, as the CI Watcher, a run of ci.yml on main that passed
// at commit, tracked against id.
func (w *landWorld) ciPassed(id, commit string) {
	w.t.Helper()
	run := api.CIRunView{ID: 1, Attempt: 1, Workflow: "ci.yml", Name: "CI", Branch: "main", Commit: commit,
		Status: domain.CICompleted, Conclusion: domain.CISuccess, URL: "https://github.com/acme/web/actions/runs/1", Jobs: []api.CIJobView{}, Ticket: id}
	if _, err := w.srv.Client.ReportCIRuns(context.Background(), "acme", api.ReportCIRunsInput{Runs: []api.CIRunView{run}}); err != nil {
		w.t.Fatal(err)
	}
}

// refusePushReportsOf has Code Central refuse id's Push reports while the
// returned flag is set, which it is to begin with.
func (w *landWorld) refusePushReportsOf(id string) *atomic.Bool {
	w.t.Helper()
	var refusing atomic.Bool
	refusing.Store(true)
	target, err := url.Parse(w.srv.URL)
	if err != nil {
		w.t.Fatal(err)
	}
	rp := httputil.NewSingleHostReverseProxy(target)
	proxy := httptest.NewServer(http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		if refusing.Load() && strings.HasSuffix(r.URL.Path, "/"+id+"/report_pushed_commit") {
			http.Error(rw, "down", http.StatusServiceUnavailable)
			return
		}
		rp.ServeHTTP(rw, r)
	}))
	w.t.Cleanup(proxy.Close)
	w.l.client = client.New(proxy.URL)
	return &refusing
}

// mergedAndPushing is an Accepted Ticket merged by hand into main, under
// Merge + Push to origin, and the merge.
func (w *landWorld) mergedAndPushing() (id, merge string) {
	w.t.Helper()
	w.repo.addRemote("origin")
	w.setLanding(domain.LandingMerge, true, "origin")
	id, _ = w.accepted("Add a feature")
	return id, w.repo.mergeByHand(id)
}

// landedAt fails unless id is Done, landed at commit.
func (w *landWorld) landedAt(id, commit string) {
	w.t.Helper()
	tk := w.ticket(id)
	if m := lastMove(tk); tk.State != domain.Done || m.Commit != commit {
		w.t.Fatalf("%s is %s with move %+v, want it landed at %s", id, tk.State, m, commit)
	}
}

func TestAtABaseWithPushOffATicketLandsAtTheCommit(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	w.setLanding(domain.LandingMerge, false, "")
	id, _ := w.accepted("Add a feature")
	merge := w.repo.mergeByHand(id)

	if !w.landAtBase(id, "acme", merge) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	w.landedAt(id, merge)
	if got := w.lines(id + ": landed on main at " + short(merge)); got != 1 || w.lines("pushed") != 0 {
		t.Errorf("want one landed line and no push, got %q", w.out)
	}
}

func TestAtABaseWithPushOnATicketIsPushedThenLands(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, merge := w.mergedAndPushing()

	if !w.landAtBase(id, "acme", merge) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	w.landedAt(id, merge)
	if got := w.repo.remoteTip("origin", "main"); got != merge {
		t.Errorf("the remote's main is at %q, want %s", got, merge)
	}
	want := id + ": pushed main to origin\n" + id + ": landed on main at " + short(merge) + "\n"
	if got := w.out.String(); !strings.Contains(got, want) {
		t.Errorf("want it pushed, then landed, got %q", got)
	}
}

func TestAtABaseUnderTheCIGateATicketIsPushedAndReportedButNotLanded(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, merge := w.mergedAndPushing()
	w.trackCI()

	if !w.landAtBase(id, "acme", merge) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	tk := w.ticket(id)
	if tk.State != domain.Accepted || tk.PushedCommit == nil || tk.PushedCommit.Commit != merge {
		t.Fatalf("%s is %s with pushed commit %+v, want it Accepted with %s pushed", id, tk.State, tk.PushedCommit, merge)
	}
	if w.repo.remoteTip("origin", "main") != merge || w.lines(id+": CI tracks main at "+short(merge)) != 1 || w.lines("landed") != 0 {
		t.Errorf("want main pushed and reported, not landed, got %q", w.out)
	}
}

func TestAtABaseATicketAlreadyPushedAndReportedWaitsOnTheCIGate(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, merge := w.mergedAndPushing()
	w.trackCI()
	w.landAtBase(id, "acme", merge)

	for range 2 {
		if !w.landAtBase(id, "acme", merge) {
			t.Fatalf("landing can't go on: %q", w.out)
		}
	}
	if s := w.ticket(id).State; s != domain.Accepted {
		t.Fatalf("%s is %s, want it held Accepted by the CI gate", id, s)
	}
	if w.repo.pushes.Load() != 1 || w.lines("CI tracks") != 1 || w.lines(id+": waiting on CI at "+short(merge)+" before it lands") != 1 {
		t.Errorf("pushed %d times; want one push, one report and one waiting line, got %q", w.repo.pushes.Load(), w.out)
	}
}

func TestAtABaseATicketLandsAtThePushedCommitThatPassed(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, merge := w.mergedAndPushing()
	w.trackCI()
	w.landAtBase(id, "acme", merge)

	w.ciPassed(id, merge)
	if !w.landAtBase(id, "acme", w.ticket(id).Commit) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	w.landedAt(id, merge)
}

func TestAtABaseAFailedPushLeavesTheTicketAndStopsLanding(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, merge := w.mergedAndPushing()
	w.repo.setRefusing("origin", true)

	if w.landAtBase(id, "acme", merge) {
		t.Fatal("landing goes on, want it stopped by the failed push")
	}
	tk := w.ticket(id)
	if tk.State != domain.Accepted || commentsSaying(tk, cantLandYet, "couldn't push main to origin") != 1 {
		t.Fatalf("%s is %s with comments %+v, want it left Accepted with the failed push commented", id, tk.State, tk.Comments)
	}
	if w.lines("landed") != 0 {
		t.Errorf("want nothing landed, got %q", w.out)
	}
}

func TestAtABaseAFailedPushReportIsReportedAsThatCommitNextTime(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, merge := w.mergedAndPushing()
	w.trackCI()
	refusing := w.refusePushReportsOf(id)

	if !w.landAtBase(id, "acme", merge) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	if tk := w.ticket(id); tk.PushedCommit != nil {
		t.Fatalf("%s has pushed commit %+v, want its report refused", id, tk.PushedCommit)
	}
	later := w.repo.commitOn("elsewhere", "Pushed from elsewhere")
	w.repo.setRemoteBranch("origin", "main", later)

	refusing.Store(false)
	// Its work is in the Base now, so the next poll lands it at its own head.
	w.landAtBase(id, "acme", w.ticket(id).Commit)
	if tk := w.ticket(id); tk.State != domain.Accepted || tk.PushedCommit == nil || tk.PushedCommit.Commit != merge {
		t.Fatalf("%s is %s with pushed commit %+v, want it Accepted with %s, what it pushed, not the remote's later %s", id, tk.State, tk.PushedCommit, merge, later)
	}
}

func TestAtABaseARepositoryNotWatchedLandsOncePushed(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	w.repo.addRemote("origin")
	apiRepo := w.withAPI()
	apiRepo.addRemote("origin")
	w.setLanding(domain.LandingMerge, true, "origin")
	w.trackCI()
	if _, err := w.human.SetRepositoryCI(context.Background(), "acme", api.SetRepositoryCIInput{Name: "api", RepositoryCI: api.RepositoryCI{NotWatched: true}}); err != nil {
		t.Fatal(err)
	}
	id, _ := w.acceptedInTwo(apiRepo, "Add a feature")
	merge := apiRepo.mergeByHand(id)

	if !w.landAtBase(id, "api", merge) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	if got := apiRepo.remoteTip("origin", "main"); got != merge {
		t.Errorf("api's remote main is at %q, want %s", got, merge)
	}
	if v, _ := viewIn(w.ticket(id), w.l.repos.named("api")); v.Landed == nil || v.Landed.Commit != merge || v.PushedCommit != nil {
		t.Errorf("api is %+v, want it landed at %s with no pushed commit for CI", v, merge)
	}
}
