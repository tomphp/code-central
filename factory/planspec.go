package factory

import "fmt"

// The Spec into Base landing route: a Spec's Spec Branch into its
// Repository's base, merged there under Land per Spec, or pushed for the
// Spec's pull request under Pull Request.

// specWork is a Spec's work in a Repository, as the Spec into Base route
// is handed it: branch, its Spec Branch; whether Rebase is in force
// there; and whether the Spec Branch is pushed for a pull request.
type specWork struct {
	branch              string
	rebase, pullRequest bool
}

// specBranchRebuild is a Spec Branch rebuilt onto the base under Rebase:
// from, its tip until it is moved to the rebuilt one, and each commit the
// rebuild rewrote, with the commit it made of it.
type specBranchRebuild struct {
	from      string
	rewritten map[string]string
}

// planSpecIntoBase is how w's Spec Branch reaches base in r. It is there
// already when the base holds the Spec Branch's tip. Under Rebase, a Spec
// Branch that doesn't descend from the base's tip is rebuilt onto it
// first (planSpecBranchRebuild), unless, under Pull Request, the remote
// holds its tip already: one pushed isn't rebuilt again as the base
// moves, so its CI doesn't rerun on each move. It then joins by a merge,
// unless that conflicts (ADR 0067).
func planSpecIntoBase(r *repository, base string, w specWork) (reach, error) {
	tip, err := r.git.Commit("refs/heads/" + w.branch)
	if err != nil {
		return cantReachYet(causeSpecBranchMissing, fmt.Sprintf("the Spec Branch, %s, isn't a branch.", w.branch)), nil
	}
	baseTip, err := r.git.Commit("refs/heads/" + base)
	if err != nil {
		return cantReachYet(causeTargetMissing, fmt.Sprintf("the base, %s, isn't a branch, so the Spec can't land.", base)), nil
	}
	if r.git.IsAncestor(tip, baseTip) {
		return reachedAlready(tip, false), nil
	}
	head := tip
	var rb *specBranchRebuild
	if w.rebase && !w.pushed(r, tip) && !r.git.IsAncestor(baseTip, tip) {
		made, files, why, err := planSpecBranchRebuild(r, baseTip, tip)
		switch {
		case err != nil:
			return reach{}, &planError{"rebase " + w.branch + " onto " + base, err}
		case len(files) > 0:
			return conflictsIn(baseTip, tip, files, attemptReplaying), nil
		case why != "":
			return cantReachYet(causeCantRebuild, why), nil
		}
		head, rb = made.tip, &specBranchRebuild{from: tip, rewritten: made.rewritten}
	}
	tree, files, err := r.git.MergeTree(baseTip, head)
	switch {
	case err != nil:
		return reach{}, &planError{"merge " + w.branch, err}
	case len(files) > 0:
		return conflictsIn(baseTip, head, files, attemptMerging), nil
	}
	o := readyByMerge(baseTip, head, tree, nil)
	o.rebuild = rb
	return o, nil
}

// pushed is whether w's Spec Branch, at tip, is under Pull Request and
// r's Push remote holds tip already.
func (w specWork) pushed(r *repository, tip string) bool {
	return w.pullRequest && r.git.IsAncestor(tip, "refs/remotes/"+r.remote+"/"+w.branch)
}

// planSpecBranchRebuild rebuilds a Spec Branch in r, at tip, onto the
// base's tip, onto (rebuildOnto): the non-merge commits on its
// first-parent line that onto doesn't reach are replayed, and each merge
// there, a `Merge <id>` made before Rebase was on, is remade as a merge
// of the new tip and the same second parent. It makes the commits and
// moves nothing. It returns the rebuilt tip and each old commit's rebuilt
// one, or the files the first commit that doesn't apply cleanly conflicts
// in, or why it can't rebuild it.
func planSpecBranchRebuild(r *repository, onto, tip string) (made rebuilt, conflicts []string, why string, err error) {
	line, err := r.git.FirstParents(tip, onto)
	if err != nil {
		return rebuilt{}, nil, "", err
	}
	// The Spec Branch's own merges are the Factory's, made into it.
	heads := map[string]bool{}
	for _, c := range line {
		parents, err := r.git.ParentsOf(c)
		if err != nil {
			return rebuilt{}, nil, "", err
		}
		if len(parents) == 2 {
			heads[parents[1]] = true
		}
	}
	return rebuildOnto(r, onto, tip, heads)
}
