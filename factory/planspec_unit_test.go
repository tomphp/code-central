package factory

import (
	"cmp"
	"errors"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/factory/git"
)

// The Spec into Base landing route (planSpecIntoBase), on its own over a
// git.Fake repository: the reach it plans for the Spec Branch into the
// base, under Merge, under Rebase, and under Pull Request with Rebase.

type specIntoBaseRoute int

const (
	specByMerge specIntoBaseRoute = iota
	specByRebase
	specByPullRequest
)

func (p specIntoBaseRoute) String() string {
	return [...]string{"Merge", "Rebase", "Pull Request"}[p]
}

// specIntoBaseCase is one row: the Spec Branch and the base, set up on a
// repository whose main is the base and whose Push remote is origin, and
// the reach it should plan. A want with rebuilt set is the Spec Branch
// rebuilt onto the base's tip; its head and rebuild are the planner's.
type specIntoBaseCase struct {
	name    string
	route   specIntoBaseRoute
	base    string
	setup   func(r *testRepo) reach
	rebuilt bool
}

func TestTheSpecIntoBaseRoutePlansHowTheSpecBranchReachesTheBase(t *testing.T) {
	t.Parallel()
	var cases []specIntoBaseCase
	for _, route := range []specIntoBaseRoute{specByMerge, specByRebase, specByPullRequest} {
		cases = append(cases,
			specIntoBaseCase{name: "the base holds the Spec Branch", route: route, setup: func(r *testRepo) reach {
				tip := r.commitOn(specBranchName, "Spec work")
				r.mergeByHand(specBranchName)
				return reach{kind: reachThere, head: tip}
			}},
			specIntoBaseCase{name: "Spec Branch missing", route: route, setup: func(r *testRepo) reach {
				return reach{kind: reachCantYet, cause: causeSpecBranchMissing, reason: "the Spec Branch, spec/acme-9, isn't a branch."}
			}},
			specIntoBaseCase{name: "base not a branch", route: route, base: "trunk", setup: func(r *testRepo) reach {
				r.commitOn(specBranchName, "Spec work")
				return reach{kind: reachCantYet, cause: causeTargetMissing, reason: "the base, trunk, isn't a branch, so the Spec can't land."}
			}},
			specIntoBaseCase{name: "Spec Branch descending from the base", route: route, setup: func(r *testRepo) reach {
				tip := r.commitOn(specBranchName, "Spec work")
				return reach{kind: reachReady, tip: r.tip("refs/heads/main"), head: tip, join: joinMerge}
			}},
		)
	}
	cases = append(cases,
		specIntoBaseCase{name: "clean merge", setup: func(r *testRepo) reach {
			tip := r.commitOn(specBranchName, "Spec work")
			baseTip := r.commitOn("main", "Elsewhere")
			return reach{kind: reachReady, tip: baseTip, head: tip, join: joinMerge}
		}},
		specIntoBaseCase{name: "merge conflict", setup: func(r *testRepo) reach {
			tip := r.commitFileOn(specBranchName, "Spec work", "f.txt", "ours\n")
			baseTip := r.commitFileOn("main", "Elsewhere", "f.txt", "theirs\n")
			return reach{kind: reachConflicts, tip: baseTip, head: tip, files: []string{"f.txt"}, what: attemptMerging}
		}},
		specIntoBaseCase{name: "rebuild clean", route: specByRebase, rebuilt: true, setup: func(r *testRepo) reach {
			r.commitOn(specBranchName, "Spec work")
			return reach{kind: reachReady, tip: r.commitOn("main", "Elsewhere"), join: joinMerge}
		}},
		specIntoBaseCase{name: "rebuild conflict", route: specByRebase, setup: func(r *testRepo) reach {
			tip := r.commitFileOn(specBranchName, "Spec work", "f.txt", "ours\n")
			baseTip := r.commitFileOn("main", "Elsewhere", "f.txt", "theirs\n")
			return reach{kind: reachConflicts, tip: baseTip, head: tip, files: []string{"f.txt"}, what: attemptReplaying}
		}},
		specIntoBaseCase{name: "rebuild refused: more than two parents", route: specByRebase, setup: func(r *testRepo) reach {
			octopus := octopusOnSpecBranch(r)
			r.commitOn("main", "Elsewhere")
			return reach{kind: reachCantYet, cause: causeCantRebuild, reason: short(octopus) + " has 3 parents, so it can't be rebuilt safely"}
		}},
		specIntoBaseCase{name: "rebuilt before it is pushed", route: specByPullRequest, rebuilt: true, setup: func(r *testRepo) reach {
			r.commitOn(specBranchName, "Spec work")
			return reach{kind: reachReady, tip: r.commitOn("main", "Elsewhere"), join: joinMerge}
		}},
		specIntoBaseCase{name: "the remote holds the Spec Branch: not rebuilt again", route: specByPullRequest, setup: func(r *testRepo) reach {
			tip := r.commitOn(specBranchName, "Spec work")
			r.setRemoteBranch("origin", specBranchName, tip)
			baseTip := r.commitOn("main", "Elsewhere")
			return reach{kind: reachReady, tip: baseTip, head: tip, join: joinMerge}
		}},
	)
	for _, c := range cases {
		t.Run(c.route.String()+"/"+c.name, func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t, git.NewFake(t), filepath.Join(scratchDir(t), "repo"))
			r.addRemote("origin")
			want := c.setup(r)
			from := r.tip("refs/heads/" + specBranchName)
			w := specWork{branch: specBranchName, rebase: c.route != specByMerge, pullRequest: c.route == specByPullRequest}

			got, err := planSpecIntoBase(&repository{git: r, remote: "origin"}, cmp.Or(c.base, "main"), w)
			if err != nil {
				t.Fatal(err)
			}
			if c.rebuilt {
				checkRebuilt(t, r, from, &got)
				want.head = got.head
			}
			if got.kind == reachReady {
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

func TestAGitFailurePlanningASpecIntoTheBaseIsAnErrorNamingItsStep(t *testing.T) {
	t.Parallel()
	for route, step := range map[specIntoBaseRoute]string{
		specByMerge:  "merge spec/acme-9",
		specByRebase: "rebase spec/acme-9 onto main",
	} {
		t.Run(route.String(), func(t *testing.T) {
			t.Parallel()
			r := newTestRepo(t, git.NewFake(t), filepath.Join(scratchDir(t), "repo"))
			r.commitOn(specBranchName, "Spec work")
			r.commitOn("main", "Elsewhere")
			broken := failingGit{Repo: r, err: errors.New("git broke")}

			got, err := planSpecIntoBase(&repository{git: broken}, "main", specWork{branch: specBranchName, rebase: route == specByRebase})
			var pe *planError
			if !errors.As(err, &pe) || pe.step != step || !errors.Is(err, broken.err) {
				t.Fatalf("planned %+v with error %v, want a failure to %s", got, err, step)
			}
		})
	}
}

func TestPlanningASpecThatCantReachTheBaseHoldsItWithAWarningOrHandsItToThePlainPath(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		setup   func(w *landWorld) (line string)
		verdict specVerdict
	}{
		{name: "Spec Branch missing", verdict: specNotBranch, setup: func(w *landWorld) string { return "" }},
		{name: "base not a branch", verdict: specHeldBack, setup: func(w *landWorld) string {
			w.repo.commitOn(specBranchName, "Spec work")
			w.l.repos.setBase("trunk")
			return "warning: acme-9: the base, trunk, isn't a branch, so the Spec can't land"
		}},
		{name: "rebuild refused", verdict: specHeldBack, setup: func(w *landWorld) string {
			octopus := octopusOnSpecBranch(w.repo)
			w.repo.commitOn("main", "Elsewhere")
			return "warning: acme-9: can't rebase spec/acme-9 onto main: " + short(octopus) + " has 3 parents, so it can't be rebuilt safely"
		}},
		{name: "git failure", verdict: specHeldBack, setup: func(w *landWorld) string {
			w.repo.commitOn(specBranchName, "Spec work")
			w.l.repos.home.git = failingGit{Repo: w.repo, err: errors.New("git broke")}
			return "warning: acme-9: can't merge spec/acme-9: git broke"
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			w := newLandWorld(t)
			line := c.setup(w)
			spec := api.SpecRef{ID: "acme-9", Branch: specBranchName}

			got := w.l.planSpec(spec, w.l.repos.home, []api.TicketView{{ID: "acme-10"}}, true).verdict
			if got != c.verdict || strings.TrimSpace(w.out.String()) != line {
				t.Errorf("planned with verdict %v, printing %q; want %v, printing %q", got, w.out.String(), c.verdict, line)
			}
		})
	}
}

// octopusOnSpecBranch moves the Spec Branch to a merge of three parents,
// which no Factory merge makes, and returns it.
func octopusOnSpecBranch(r *testRepo) string {
	r.t.Helper()
	parents := []string{r.commitOn(specBranchName, "Spec work"), r.commitOn("other-1", "Other"), r.commitOn("other-2", "Another")}
	octopus := r.f.MakeCommit(r.dir, git.Change{Parents: parents, Message: "Octopus"})
	r.moveBranch(specBranchName, octopus)
	return octopus
}

// checkRebuilt checks got's rebuild moves the Spec Branch from from to
// got's head, made on got's tip with from's message, and clears it for
// comparing.
func checkRebuilt(t *testing.T, r *testRepo, from string, got *reach) {
	t.Helper()
	rb := got.rebuild
	if rb == nil || rb.from != from || rb.rewritten[from] != got.head || !r.IsAncestor(got.tip, got.head) || r.messageOf(got.head) != r.messageOf(from) {
		t.Errorf("rebuild %+v to %s, want %s rebuilt onto the base's tip %s", rb, got.head, from, got.tip)
	}
	got.rebuild = nil
}
