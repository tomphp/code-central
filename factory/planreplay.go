package factory

import "fmt"

// The planner's replay steps: a Ticket's work replayed onto its Spec
// Branch or the base under Rebase, making the commits and moving nothing.

// planReplay replays ticket's work in r, head, onto onto, the Spec Branch's
// tip, from its fork point (forkPoint), as replayFrom does.
func planReplay(r *repository, ticket, branch, head, onto string) (rp *replay, conflicts []string, why string, err error) {
	if why := cantReplay(r, branch, head, "its Spec Branch"); why != "" {
		return nil, nil, why, nil
	}
	fork, err := forkPoint(r, ticket, head, onto)
	if err != nil {
		return nil, nil, "", err
	}
	return replayFrom(r, branch, head, fork, onto, "its Spec Branch")
}

// planBaseReplay replays a Ticket's work in r, head, onto onto, the base's tip,
// with Land per Spec off: from head's merge base with onto, as
// replayFrom does.
func planBaseReplay(r *repository, branch, head, onto string) (rp *replay, conflicts []string, why string, err error) {
	if why := cantReplay(r, branch, head, "the base"); why != "" {
		return nil, nil, why, nil
	}
	fork, err := r.git.MergeBase(head, onto)
	if err != nil {
		return nil, nil, "", err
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
// moves nothing. It returns the files the first commit that doesn't apply
// cleanly conflicts in, or why it can't replay the work: uncommitted
// changes in the branch's worktree in the way of moving it.
func replayFrom(r *repository, branch, head, fork, onto, target string) (rp *replay, conflicts []string, why string, err error) {
	tip, conflicts, err := replayLine(r, head, fork, onto, false)
	if err != nil || len(conflicts) > 0 {
		return nil, conflicts, "", err
	}
	rp = &replay{branch: branch, head: head, tip: tip}
	list, err := r.git.Worktrees()
	if err != nil {
		return nil, nil, "", err
	}
	for _, w := range list {
		if w.Branch != branch {
			continue
		}
		status, err := r.git.Status(w.Path)
		if err != nil {
			return nil, nil, "", err
		}
		if status != "" {
			return nil, nil, fmt.Sprintf("uncommitted changes in %s, where %s is checked out, are in the way of moving it to its commits replayed onto %s:\n\n%s", w.Path, branch, target, status), nil
		}
		rp.worktree = w.Path
	}
	return rp, nil, "", nil
}
