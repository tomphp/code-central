package factory

import "fmt"

// The planner's replay steps: a Ticket's work replayed onto its Spec
// Branch or the base under Rebase, or a Spec Branch's later commits onto
// a Spec merge Ticket's head, making the commits and moving nothing. Each
// is a reach: ready, by fast-forward to the replayed tip, conflicting, or
// unable to yet.

// planReplay replays ticket's work in r, head, onto onto, the Spec Branch's
// tip, from its fork point (forkPoint), as replayFrom does.
func planReplay(r *repository, ticket, branch, head, onto string) (reach, error) {
	if why := cantReplay(r, branch, head, "its Spec Branch"); why != "" {
		return cantReachYet(causeCantReplay, why), nil
	}
	fork, err := forkPoint(r, ticket, head, onto)
	if err != nil {
		return reach{}, err
	}
	return replayFrom(r, branch, head, fork, onto, "its Spec Branch")
}

// planBaseReplay replays a Ticket's work in r, head, onto onto, the base's tip,
// with Land per Spec off: from head's merge base with onto, as
// replayFrom does.
func planBaseReplay(r *repository, branch, head, onto string) (reach, error) {
	if why := cantReplay(r, branch, head, "the base"); why != "" {
		return cantReachYet(causeCantReplay, why), nil
	}
	fork, err := r.git.MergeBase(head, onto)
	if err != nil {
		return reach{}, err
	}
	return replayFrom(r, branch, head, fork, onto, "the base")
}

// cantReplay says why a Ticket's work in r, head, can't be replayed onto
// target, named for the note, and its branch moved there: it has no
// branch, or its branch has moved on from head. "" when it can.
func cantReplay(r *repository, branch, head, target string) string {
	if branch == "" {
		return fmt.Sprintf("it has no branch to move to its work replayed onto %s, as Rebase does.", target)
	}
	if tip, err := r.git.Commit("refs/heads/" + branch); err != nil || tip != head {
		return fmt.Sprintf("its branch %s isn't at its finish commit %s, so which work to replay onto %s is unclear. Send it back to finish again at the branch's head.", branch, short(head), target)
	}
	return ""
}

// replayFrom replays a Ticket's work in r, head, from fork onto onto, the
// tip of target, named for the note: the non-merge commits on head's
// first-parent line after fork (replayLine). It makes the commits and
// moves nothing. It is ready by fast-forward to the replayed tip, or
// conflicts in the files the first commit that doesn't apply cleanly
// conflicts in, or can't yet: uncommitted changes in the branch's
// worktree are in the way of moving it.
func replayFrom(r *repository, branch, head, fork, onto, target string) (reach, error) {
	tip, conflicts, err := replayLine(r, head, fork, onto, false)
	if err != nil {
		return reach{}, err
	}
	if len(conflicts) > 0 {
		return conflictsIn(onto, head, conflicts, attemptReplaying), nil
	}
	rp := &replay{branch: branch, head: head, tip: tip}
	list, err := r.git.Worktrees()
	if err != nil {
		return reach{}, err
	}
	for _, w := range list {
		if w.Branch != branch {
			continue
		}
		status, err := r.git.Status(w.Path)
		if err != nil {
			return reach{}, err
		}
		if status != "" {
			return cantReachYet(causeCantReplay, fmt.Sprintf("uncommitted changes in %s, where %s is checked out, are in the way of moving it to its commits replayed onto %s:\n\n%s", w.Path, branch, target, status)), nil
		}
		rp.worktree = w.Path
	}
	return readyByFastForward(onto, tip, rp), nil
}

// specBranchReplacement is a Spec Branch's move to a Spec merge Ticket's
// rebased result under Rebase: from tip, its tip now, to next, the
// Ticket's head with the commits the Spec Branch gained after fork, the
// Ticket's fork point, replayed onto it. next doesn't descend from tip.
type specBranchReplacement struct {
	fork, tip, next string
}

// planSpecBranchReplacement works out replacing the Spec Branch branch in
// r, at tip, with a Spec merge Ticket's head under Rebase: the Ticket's
// branch was cut from the Spec Branch, at its fork point, and its agent
// rebased it onto the base, so head doesn't descend from the Spec Branch.
// When the Spec Branch is still at the fork point, head is the new tip.
// When it has gone on since, because other Tickets were accepted
// meanwhile, their commits after the fork point are replayed onto head
// first, each `Merge <id>` remade (replayLine), so none is lost or
// duplicated. It makes the commits and moves nothing. It is ready by the
// replacement, or conflicts in the files the first commit that doesn't
// apply cleanly conflicts in, with the replacement's fork point, or can't
// yet: without a fork ref the Spec Branch holds, it can't tell which of
// the Spec Branch's commits the branch lacks, and replaying from head's
// merge base with it would replay the whole Spec Branch.
func planSpecBranchReplacement(r *repository, ticket, branch, head, tip string) (reach, error) {
	fork, err := r.git.Commit(forkRef(ticket))
	if err != nil || !r.git.IsAncestor(fork, tip) {
		return cantReachYet(causeCantReplay, fmt.Sprintf("the Factory doesn't know where its branch forked from %s (its fork point isn't recorded, or %s no longer holds it), so it can't tell which of %s's commits to replay onto the branch. Move %s to the branch by hand, with any commits %s gained since the branch was cut rebased onto it first, and the Factory carries on.", branch, branch, branch, branch, branch)), nil
	}
	rp := &specBranchReplacement{fork: fork, tip: tip, next: head}
	if fork == tip {
		return readyByReplacing(rp), nil
	}
	next, conflicts, err := replayLine(r, tip, fork, head, true)
	if err != nil {
		return reach{}, err
	}
	if len(conflicts) > 0 {
		return replacingConflictsIn(tip, head, fork, conflicts), nil
	}
	rp.next = next
	return readyByReplacing(rp), nil
}
