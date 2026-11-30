package factory

import (
	"cmp"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tomoram/code-central/factory/git"
)

// The Ticket into Base landing route (planTicketIntoBase), on its own
// over a git.Fake repository: the reach it plans for the work it is
// handed, under Merge and under Rebase.

// planCase is one row: its work, set up on a repository whose main is
// the base, and the reach it should plan. A want with replayed set is
// work replayed onto the base's tip; its head is the replay's tip, which
// the planner makes, unless the want names it.
type planCase struct {
	name     string
	rebase   bool
	base     string
	setup    func(r *testRepo) (ticketWork, reach)
	replayed bool
}

func TestTheTicketIntoBaseRoutePlansHowWorkReachesTheBase(t *testing.T) {
	t.Parallel()
	var cases []planCase
	for _, rebase := range []bool{false, true} {
		cases = append(cases,
			planCase{name: "already landed", rebase: rebase, setup: func(r *testRepo) (ticketWork, reach) {
				head := r.commitOn("acme-1", "Work")
				landed := r.mergeByHand("acme-1")
				return ticketWork{head: head, landed: landed, branch: "acme-1"}, reach{kind: reachThere, head: head, landed: true}
			}},
			planCase{name: "head in base", rebase: rebase, setup: func(r *testRepo) (ticketWork, reach) {
				head := r.commitOn("acme-1", "Work")
				r.mergeByHand("acme-1")
				return ticketWork{head: head, branch: "acme-1"}, reach{kind: reachThere, head: head}
			}},
			planCase{name: "base not a branch", rebase: rebase, base: "trunk", setup: func(r *testRepo) (ticketWork, reach) {
				head := r.commitOn("acme-1", "Work")
				return ticketWork{head: head, branch: "acme-1"}, reach{kind: reachCantYet, cause: causeTargetMissing, reason: "the base, trunk, isn't a branch, so the Factory can't move it."}
			}},
			planCase{name: "head descending from the base", rebase: rebase, setup: func(r *testRepo) (ticketWork, reach) {
				head := r.commitOn("acme-1", "Work")
				return ticketWork{head: head, branch: "acme-1"}, reach{kind: reachReady, tip: r.tip("refs/heads/main"), head: head, join: joinMerge}
			}},
		)
	}
	cases = append(cases,
		planCase{name: "clean merge", setup: func(r *testRepo) (ticketWork, reach) {
			head := r.commitOn("acme-1", "Work")
			tip := r.commitOn("main", "Elsewhere")
			return ticketWork{head: head, branch: "acme-1"}, reach{kind: reachReady, tip: tip, head: head, join: joinMerge}
		}},
		planCase{name: "merge conflict", setup: func(r *testRepo) (ticketWork, reach) {
			head := r.commitFileOn("acme-1", "Work", "f.txt", "ours\n")
			tip := r.commitFileOn("main", "Elsewhere", "f.txt", "theirs\n")
			return ticketWork{head: head, branch: "acme-1"}, reach{kind: reachConflicts, tip: tip, head: head, files: []string{"f.txt"}, what: attemptMerging}
		}},
		planCase{name: "replay clean", rebase: true, replayed: true, setup: func(r *testRepo) (ticketWork, reach) {
			head := r.commitOn("acme-1", "Work")
			tip := r.commitOn("main", "Elsewhere")
			return ticketWork{head: head, branch: "acme-1"}, reach{kind: reachReady, tip: tip, join: joinMerge}
		}},
		planCase{name: "replay dropping every commit", rebase: true, replayed: true, setup: func(r *testRepo) (ticketWork, reach) {
			head := r.commitFileOn("acme-1", "Work", "f.txt", "same\n")
			tip := r.commitFileOn("main", "The same", "f.txt", "same\n")
			return ticketWork{head: head, branch: "acme-1"}, reach{kind: reachReady, tip: tip, head: tip, join: joinFastForward}
		}},
		planCase{name: "replay conflict", rebase: true, setup: func(r *testRepo) (ticketWork, reach) {
			head := r.commitFileOn("acme-1", "Work", "f.txt", "ours\n")
			tip := r.commitFileOn("main", "Elsewhere", "f.txt", "theirs\n")
			return ticketWork{head: head, branch: "acme-1"}, reach{kind: reachConflicts, tip: tip, head: head, files: []string{"f.txt"}, what: attemptReplaying}
		}},
		planCase{name: "can't replay: no branch", rebase: true, setup: func(r *testRepo) (ticketWork, reach) {
			head := r.commitOn("acme-1", "Work")
			r.commitOn("main", "Elsewhere")
			return ticketWork{head: head}, reach{kind: reachCantYet, cause: causeCantReplay, reason: "it has no branch to move to its work replayed onto the base, as Rebase does."}
		}},
		planCase{name: "can't replay: branch moved on", rebase: true, setup: func(r *testRepo) (ticketWork, reach) {
			head := r.commitOn("acme-1", "Work")
			r.commitOn("acme-1", "More work")
			r.commitOn("main", "Elsewhere")
			return ticketWork{head: head, branch: "acme-1"}, reach{kind: reachCantYet, cause: causeCantReplay, reason: "its branch acme-1 isn't at its finish commit " + short(head) + ", so which work to replay onto the base is unclear. Send it back to finish again at the branch's head."}
		}},
	)
	for _, c := range cases {
		t.Run(policyName(c.rebase)+"/"+c.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t, git.NewFake(t), filepath.Join(scratchDir(t), "repo"))
			w, want := c.setup(r)
			w.rebase = c.rebase
			got, err := planTicketIntoBase(&repository{git: r}, cmp.Or(c.base, "main"), w)
			if err != nil {
				t.Fatal(err)
			}
			if c.replayed {
				checkReplayed(t, r, w, &got)
				if want.head == "" {
					want.head = got.head
				}
			}
			if got.kind == reachReady && got.join == joinMerge {
				if got.tree == "" {
					t.Errorf("a merge with no tree: %+v", got)
				}
				got.tree = ""
			}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("planned %+v\nwant    %+v", got, want)
			}
		})
	}
}

func TestReplayingWorkCheckedOutWithUncommittedChangesCantReachTheBaseYet(t *testing.T) {
	t.Parallel()
	r := newTestRepo(t, git.NewFake(t), filepath.Join(scratchDir(t), "repo"))
	wt := filepath.Join(scratchDir(t), "acme-1")
	r.addWorktree(wt, "acme-1")
	head := r.commitOn("acme-1", "Work")
	r.commitOn("main", "Elsewhere")
	r.makeDirty(wt, "notes.txt")

	got, err := planTicketIntoBase(&repository{git: r}, "main", ticketWork{head: head, branch: "acme-1", rebase: true})
	if err != nil {
		t.Fatal(err)
	}
	if got.kind != reachCantYet || got.cause != causeCantReplay || !strings.HasPrefix(got.reason, "uncommitted changes in "+wt+", where acme-1 is checked out") {
		t.Errorf("planned %+v, want can't replay for the uncommitted changes in %s", got, wt)
	}
}

func TestAGitFailureWhilePlanningIsAnErrorNamingItsStep(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		step   string
		rebase bool
	}{{"merge", false}, {"replay", true}} {
		t.Run(c.step, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t, git.NewFake(t), filepath.Join(scratchDir(t), "repo"))
			head := r.commitOn("acme-1", "Work")
			r.commitOn("main", "Elsewhere")
			broken := failingGit{Repo: r, err: errors.New("git broke")}

			got, err := planTicketIntoBase(&repository{git: broken}, "main", ticketWork{head: head, branch: "acme-1", rebase: c.rebase})
			var pe *planError
			if !errors.As(err, &pe) || pe.step != c.step || !errors.Is(err, broken.err) {
				t.Fatalf("planned %+v with error %v, want a failure to %s", got, err, c.step)
			}
		})
	}
}

// failingGit is a repository whose merges and replays fail.
type failingGit struct {
	git.Repo
	err error
}

func (g failingGit) MergeTree(string, string) (string, []string, error)  { return "", nil, g.err }
func (g failingGit) ReplayTree(string, string) (string, []string, error) { return "", nil, g.err }

// checkReplayed checks got's replay moves w's branch from its head to
// got's head, made on got's tip, and clears it for comparing.
func checkReplayed(t *testing.T, r *testRepo, w ticketWork, got *reach) {
	t.Helper()
	rp := got.replay
	if rp == nil || rp.branch != w.branch || rp.head != w.head || rp.tip != got.head || !r.IsAncestor(got.tip, rp.tip) {
		t.Errorf("replay %+v, want %s moved from %s to the head %s, on the base's tip %s", rp, w.branch, w.head, got.head, got.tip)
	}
	got.replay = nil
}

func policyName(rebase bool) string {
	if rebase {
		return "Rebase"
	}
	return "Merge"
}
