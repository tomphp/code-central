package factory

import (
	"context"
	"errors"
	"slices"
	"sync/atomic"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/git"
)

// Landing at a Base from the plan (Spec code-central-1301): the cases of
// work already there, the merge commit with the caller's message and the
// Base advance, through the call both the Ticket and the Spec routes make.

// planAtBase plans id's work into the Home Repository's Base as the Ticket
// route does.
func (w *landWorld) planAtBase(id string) basePlan {
	w.t.Helper()
	pl, ok := w.l.planMerge(context.Background(), w.ticket(id), changedWork{r: w.l.repos.home}, false)
	if !ok {
		w.t.Fatalf("can't plan %s: %q", id, w.out)
	}
	return pl
}

// landByPlan lands id as pl says, with "Merge <id>" as the merge's
// message, and reports whether landing can go on.
func (w *landWorld) landByPlan(id string, pl basePlan) bool {
	w.t.Helper()
	return w.l.atBase.land(context.Background(), w.project(), pl, []api.TicketView{w.ticket(id)}, baseMerge{message: "Merge " + id, name: id})
}

// mergedNotPushed is an Accepted Ticket the Factory merged into main,
// under Merge + Push to origin, whose push failed, and the merge.
func (w *landWorld) mergedNotPushed() (id, merge string) {
	w.t.Helper()
	w.repo.addRemote("origin")
	w.setLanding(domain.LandingMerge, true, "origin")
	id, _ = w.accepted("Add a feature")
	w.repo.setRefusing("origin", true)
	if w.landByPlan(id, w.planAtBase(id)) {
		w.t.Fatalf("landing goes on, want it stopped by the failed push: %q", w.out)
	}
	w.repo.setRefusing("origin", false)
	return id, w.repo.tip("refs/heads/main")
}

// failingCommitTree is a repository whose merge commits fail while
// failing is set.
type failingCommitTree struct {
	git.Repo
	failing *atomic.Bool
}

func (r failingCommitTree) CommitTree(tree, msg string, parents ...string) (string, error) {
	if r.failing.Load() {
		return "", errors.New("out of disk")
	}
	return r.Repo.CommitTree(tree, msg, parents...)
}

func TestAtABaseWorkNotInItIsMergedWithTheCallersMessageAndLandsAtTheMerge(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, commit := w.accepted("Add a feature")
	base := w.repo.tip("refs/heads/main")

	if !w.landByPlan(id, w.planAtBase(id)) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	merge := w.repo.tip("refs/heads/main")
	w.landedAt(id, merge)
	if got := w.repo.messageOf(merge); got != "Merge "+id {
		t.Errorf("the merge's message is %q, want the caller's", got)
	}
	if !w.repo.IsAncestor(base, merge) || !w.repo.IsAncestor(commit, merge) {
		t.Errorf("main's tip %s doesn't hold both the base %s and the work %s", merge, base, commit)
	}
}

func TestAtABaseWorkMergedOnAnOldBaseLandsOnThatBase(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	release := w.repo.commitOn("release", "Cut a release")
	id, merge := w.mergedNotPushed()

	w.l.repos.setBase("release")
	if !w.landByPlan(id, w.planAtBase(id)) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	w.landedAt(id, merge)
	if w.lines(id+": landed on main at "+short(merge)) != 1 || w.repo.remoteTip("origin", "main") != merge {
		t.Errorf("want main pushed and the Ticket landed on it, got %q", w.out)
	}
	if got := w.repo.tip("refs/heads/release"); got != release {
		t.Errorf("release moved to %s: the work was merged again", got)
	}
}

func TestAtABaseWorkAlreadyInItLandsAtTheMergeRecordedThere(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, merge := w.mergedNotPushed()

	if !w.landByPlan(id, w.planAtBase(id)) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	w.landedAt(id, merge)
	if got := w.repo.tip("refs/heads/main"); got != merge {
		t.Errorf("main moved to %s, want it left at the merge %s", got, merge)
	}
}

func TestAtABaseWorkMergedByHandLandsAtItsHead(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, commit := w.accepted("Merged already")
	w.repo.mergeByHand(id)

	if !w.landByPlan(id, w.planAtBase(id)) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	w.landedAt(id, commit)
}

func TestAtABaseAMovedBaseStopsTheMergeWithACommentAndIsRetried(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, _ := w.accepted("Add a feature")
	pl := w.planAtBase(id)
	moved := w.repo.commitOn("main", "Pushed meanwhile")

	if w.landByPlan(id, pl) {
		t.Fatal("landing goes on, want it stopped by the moved base")
	}
	tk := w.ticket(id)
	if tk.State != domain.Accepted || commentsSaying(tk, cantLandYet, "main moved while the Factory was merging.") != 1 {
		t.Fatalf("%s is %s with comments %+v, want it left Accepted with the moved base commented", id, tk.State, tk.Comments)
	}
	if got := w.repo.tip("refs/heads/main"); got != moved {
		t.Fatalf("main is at %s, want it left where it moved to, %s", got, moved)
	}

	if !w.landByPlan(id, w.planAtBase(id)) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	w.landedAt(id, w.repo.tip("refs/heads/main"))
}

func TestAtABaseUncommittedChangesInTheWayStopTheMergeWithACommentAndAreRetried(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	id, _ := w.accepted("Add a feature")
	feature := w.repo.fileOf(id)
	w.repo.makeDirty(w.top, feature)
	base := w.repo.tip("refs/heads/main")

	if w.landByPlan(id, w.planAtBase(id)) {
		t.Fatal("landing goes on, want it stopped by the uncommitted changes")
	}
	tk := w.ticket(id)
	if tk.State != domain.Accepted || commentsSaying(tk, cantLandYet, "uncommitted changes in "+w.top, feature) != 1 {
		t.Fatalf("%s is %s with comments %+v, want it left Accepted with the changes in the way commented", id, tk.State, tk.Comments)
	}
	if got := w.repo.tip("refs/heads/main"); got != base {
		t.Fatalf("main moved to %s, want it left at %s", got, base)
	}

	w.repo.makeClean(w.top, feature)
	if !w.landByPlan(id, w.planAtBase(id)) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	w.landedAt(id, w.repo.tip("refs/heads/main"))
}

func TestAtABaseAFailedMergeCommitWarnsAndIsRetried(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	var failing atomic.Bool
	failing.Store(true)
	w.l.repos.home.git = failingCommitTree{Repo: w.repo, failing: &failing}
	id, _ := w.accepted("Add a feature")
	base := w.repo.tip("refs/heads/main")

	if w.landByPlan(id, w.planAtBase(id)) {
		t.Fatal("landing goes on, want it stopped by the failed merge commit")
	}
	if tk := w.ticket(id); tk.State != domain.Accepted || w.repo.tip("refs/heads/main") != base {
		t.Fatalf("%s is %s with main at %s, want it left Accepted with main at %s", id, tk.State, w.repo.tip("refs/heads/main"), base)
	}
	if w.lines("warning: "+id+": can't make the merge commit: out of disk") != 1 {
		t.Fatalf("want the failed merge commit warned of, got %q", w.out)
	}

	failing.Store(false)
	if !w.landByPlan(id, w.planAtBase(id)) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	w.landedAt(id, w.repo.tip("refs/heads/main"))
}

func TestAtABaseTicketsLandedTogetherAreEachCommentedThenEachLandedAtTheOneMerge(t *testing.T) {
	t.Parallel()
	w := newLandWorld(t)
	first, _ := w.accepted("Add a feature")
	second, _ := w.accepted("Add another")
	tickets := []api.TicketView{w.ticket(first), w.ticket(second)}
	var merged []string
	m := baseMerge{message: "Merge both", name: "acme-spec", merged: func(base, merge string) { merged = append(merged, base+"@"+merge) }}
	pl := w.planAtBase(first)
	w.repo.commitOn("main", "Pushed meanwhile")

	if w.l.atBase.land(context.Background(), w.project(), pl, tickets, m) {
		t.Fatal("landing goes on, want it stopped by the moved base")
	}
	for _, id := range []string{first, second} {
		if commentsSaying(w.ticket(id), cantLandYet, "main moved while the Factory was merging.") != 1 {
			t.Errorf("%s has comments %+v, want the moved base commented", id, w.ticket(id).Comments)
		}
	}
	if len(merged) != 0 {
		t.Fatalf("merged was called with %v before any merge was made", merged)
	}

	if !w.l.atBase.land(context.Background(), w.project(), w.planAtBase(first), tickets, m) {
		t.Fatalf("landing can't go on: %q", w.out)
	}
	merge := w.repo.tip("refs/heads/main")
	w.landedAt(first, merge)
	w.landedAt(second, merge)
	if !slices.Equal(merged, []string{"main@" + merge}) {
		t.Errorf("merged was called with %v, want once with main@%s", merged, merge)
	}
}
