package factory

import (
	"errors"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/tomoram/code-central/factory/git"
)

// The Ticket into Spec Branch landing route (planTicketIntoSpecBranch),
// on its own over a git.Fake repository: the reach it plans for the work
// it is handed into the Spec Branch, under Merge, under Rebase, and for a
// Spec merge Ticket under Rebase.

const specBranchName = "spec/acme-9"

type specRoute int

const (
	byMerge specRoute = iota
	byRebase
	bySpecMerge
)

func (p specRoute) String() string {
	return [...]string{"Merge", "Rebase", "Spec merge"}[p]
}

// specPlanCase is one row: its work and the Spec Branch's tip, set up on
// a repository whose main is the base, and the reach it should plan. A
// want with no head on a reachReady is one the planner makes by a replay.
type specPlanCase struct {
	name  string
	route specRoute
	setup func(r *testRepo) (specBranchWork, string, reach)
}

func TestTheTicketIntoSpecBranchRoutePlansHowWorkReachesTheSpecBranch(t *testing.T) {
	t.Parallel()
	var cases []specPlanCase
	for _, route := range []specRoute{byMerge, byRebase, bySpecMerge} {
		cases = append(cases,
			specPlanCase{name: "the Spec Branch holds the head", route: route, setup: func(r *testRepo) (specBranchWork, string, reach) {
				head := r.commitOn("acme-1", "Work")
				r.setBranch(specBranchName, head)
				return workOn(head), head, reach{kind: reachThere, head: head}
			}},
			specPlanCase{name: "replayed and reported", route: route, setup: func(r *testRepo) (specBranchWork, string, reach) {
				head := r.commitOn("acme-1", "Work")
				tip := r.commitOn(specBranchName, "Rewritten since")
				w := workOn(head)
				w.replayed, w.reported = true, true
				return w, tip, reach{kind: reachThere, head: head}
			}},
			specPlanCase{name: "landed commit holds the head", route: route, setup: func(r *testRepo) (specBranchWork, string, reach) {
				head := r.commitOn("acme-1", "Work")
				w := workOn(head)
				w.landed = r.mergeByHand("acme-1")
				return w, r.commitOn(specBranchName, "Elsewhere"), reach{kind: reachThere, head: head, landed: true}
			}},
		)
	}
	cases = append(cases,
		specPlanCase{name: "clean merge", setup: func(r *testRepo) (specBranchWork, string, reach) {
			head := r.commitOn("acme-1", "Work")
			tip := r.commitOn(specBranchName, "Elsewhere")
			return workOn(head), tip, reach{kind: reachReady, tip: tip, head: head, join: joinMerge}
		}},
		specPlanCase{name: "merge conflict", setup: func(r *testRepo) (specBranchWork, string, reach) {
			head := r.commitFileOn("acme-1", "Work", "f.txt", "ours\n")
			tip := r.commitFileOn(specBranchName, "Elsewhere", "f.txt", "theirs\n")
			return workOn(head), tip, reach{kind: reachConflicts, tip: tip, head: head, files: []string{"f.txt"}, what: attemptMerging}
		}},
		specPlanCase{name: "replay clean", route: byRebase, setup: func(r *testRepo) (specBranchWork, string, reach) {
			head := r.commitOn("acme-1", "Work")
			tip := r.commitOn(specBranchName, "Elsewhere")
			return workOn(head), tip, reach{kind: reachReady, tip: tip, join: joinFastForward}
		}},
		specPlanCase{name: "replay conflict", route: byRebase, setup: func(r *testRepo) (specBranchWork, string, reach) {
			head := r.commitFileOn("acme-1", "Work", "f.txt", "ours\n")
			tip := r.commitFileOn(specBranchName, "Elsewhere", "f.txt", "theirs\n")
			return workOn(head), tip, reach{kind: reachConflicts, tip: tip, head: head, files: []string{"f.txt"}, what: attemptReplaying}
		}},
		specPlanCase{name: "can't replay: no branch", route: byRebase, setup: func(r *testRepo) (specBranchWork, string, reach) {
			w := workOn(r.commitOn("acme-1", "Work"))
			w.branch = ""
			return w, r.commitOn(specBranchName, "Elsewhere"), reach{kind: reachCantYet, cause: causeCantReplay, reason: "it has no branch to move to its work replayed onto its Spec Branch, as Rebase does."}
		}},
		specPlanCase{name: "replacement at the fork point", route: bySpecMerge, setup: func(r *testRepo) (specBranchWork, string, reach) {
			fork := forkedSpecBranch(r)
			head := r.commitOn("acme-1", "Rebased onto the base")
			return workOn(head), fork, reach{kind: reachReady, tip: fork, head: head, join: joinFastForward, replacement: &specBranchReplacement{fork: fork, tip: fork, next: head}}
		}},
		specPlanCase{name: "replacement with later commits replayed", route: bySpecMerge, setup: func(r *testRepo) (specBranchWork, string, reach) {
			fork := forkedSpecBranch(r)
			head := r.commitOn("acme-1", "Rebased onto the base")
			tip := r.commitOn(specBranchName, "Merged meanwhile")
			return workOn(head), tip, reach{kind: reachReady, tip: tip, join: joinFastForward, replacement: &specBranchReplacement{fork: fork, tip: tip}}
		}},
		specPlanCase{name: "replacement conflict", route: bySpecMerge, setup: func(r *testRepo) (specBranchWork, string, reach) {
			fork := forkedSpecBranch(r)
			head := r.commitFileOn("acme-1", "Rebased onto the base", "f.txt", "ours\n")
			tip := r.commitFileOn(specBranchName, "Merged meanwhile", "f.txt", "theirs\n")
			return workOn(head), tip, reach{kind: reachConflicts, tip: tip, head: head, files: []string{"f.txt"}, what: attemptReplacing, fork: fork}
		}},
		specPlanCase{name: "replacement with no fork ref", route: bySpecMerge, setup: func(r *testRepo) (specBranchWork, string, reach) {
			tip := r.commitOn(specBranchName, "Spec work")
			head := r.commitOn("acme-1", "Rebased onto the base")
			return workOn(head), tip, reach{kind: reachCantYet, cause: causeCantReplay, reason: "the Factory doesn't know where its branch forked from spec/acme-9 (its fork point isn't recorded, or spec/acme-9 no longer holds it), so it can't tell which of spec/acme-9's commits to replay onto the branch. Move spec/acme-9 to the branch by hand, with any commits spec/acme-9 gained since the branch was cut rebased onto it first, and the Factory carries on."}
		}},
	)
	for _, c := range cases {
		t.Run(c.route.String()+"/"+c.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t, git.NewFake(t), filepath.Join(scratchDir(t), "repo"))
			w, tip, want := c.setup(r)
			w.rebase, w.specMerge = c.route != byMerge, c.route == bySpecMerge
			got, err := planTicketIntoSpecBranch(&repository{git: r}, specBranchName, tip, w)
			if err != nil {
				t.Fatal(err)
			}
			if want.kind == reachReady && want.head == "" {
				checkMadeOnTip(t, r, w, &got)
				want.head = got.head
				if want.replacement != nil {
					want.replacement.next = got.head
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

func TestAGitFailurePlanningIntoTheSpecBranchIsAnErrorNamingItsStep(t *testing.T) {
	t.Parallel()
	for route, step := range map[specRoute]string{
		byMerge:     "merge",
		byRebase:    "replay",
		bySpecMerge: "replay spec/acme-9 onto its rebased result",
	} {
		t.Run(route.String(), func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t, git.NewFake(t), filepath.Join(scratchDir(t), "repo"))
			forkedSpecBranch(r)
			head := r.commitOn("acme-1", "Work")
			tip := r.commitOn(specBranchName, "Merged meanwhile")
			broken := failingGit{Repo: r, err: errors.New("git broke")}
			w := workOn(head)
			w.rebase, w.specMerge = route != byMerge, route == bySpecMerge

			got, err := planTicketIntoSpecBranch(&repository{git: broken}, specBranchName, tip, w)
			var pe *planError
			if !errors.As(err, &pe) || pe.step != step || !errors.Is(err, broken.err) {
				t.Fatalf("planned %+v with error %v, want a failure to %s", got, err, step)
			}
		})
	}
}

// workOn is acme-1's work at head, on its branch.
func workOn(head string) specBranchWork {
	return specBranchWork{ticketWork: ticketWork{head: head, branch: "acme-1"}, ticket: "acme-1"}
}

// forkedSpecBranch makes the Spec Branch one commit on from main and
// records it as acme-1's fork point, as when its branch was cut, and
// returns it.
func forkedSpecBranch(r *testRepo) string {
	r.t.Helper()
	fork := r.commitOn(specBranchName, "Spec work")
	if err := setForkPoint(&repository{git: r}, "acme-1", fork); err != nil {
		r.t.Fatal(err)
	}
	return fork
}

// checkMadeOnTip checks got's head is made on got's tip, by a replay
// moving w's branch there or by a replacement whose head holds w's, and
// clears the replay for comparing.
func checkMadeOnTip(t *testing.T, r *testRepo, w specBranchWork, got *reach) {
	t.Helper()
	if got.replacement != nil {
		if !r.IsAncestor(w.head, got.head) || r.messageOf(got.head) != "Merged meanwhile" {
			t.Errorf("replaced by %s, want the Spec Branch's later commit replayed onto %s", got.head, w.head)
		}
		return
	}
	checkReplayed(t, r, w.ticketWork, got)
}
