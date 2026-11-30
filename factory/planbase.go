package factory

import "fmt"

// The Ticket into Base landing route: a Ticket's work into its
// Repository's base, with Land per Spec off.

// ticketWork is a Ticket's work in a Repository, as its landing route is
// handed it: head, the commit of its work there (workIn); landed, the
// commit it landed at there, if it has; branch, its branch there; and
// whether Rebase is in force there.
type ticketWork struct {
	head, landed, branch string
	rebase               bool
}

// hasLanded is whether w's landed commit in r holds its work.
func (w ticketWork) hasLanded(r *repository) bool {
	return w.landed != "" && r.git.IsAncestor(w.head, w.landed)
}

// planTicketIntoBase is how w reaches base in r. It is there already when
// its landed commit holds head, or the base does. Under Rebase, work that
// doesn't descend from the base's tip is replayed onto it first
// (planBaseReplay), and work that can't be replayed can't land yet rather
// than being merged; a replay that drops every commit as already in the
// base joins it by fast-forward, at its tip. Anything else joins by a
// merge, unless that conflicts (ADR 0067).
func planTicketIntoBase(r *repository, base string, w ticketWork) (reach, error) {
	if w.hasLanded(r) {
		return reachedAlready(w.head, true), nil
	}
	tip, err := r.git.Commit("refs/heads/" + base)
	if err != nil {
		return cantReachYet(causeTargetMissing, fmt.Sprintf("the base, %s, isn't a branch, so the Factory can't move it.", base)), nil
	}
	if r.git.IsAncestor(w.head, tip) {
		return reachedAlready(w.head, false), nil
	}
	head := w.head
	var rp *replay
	if w.rebase && !r.git.IsAncestor(tip, w.head) {
		var files []string
		var why string
		rp, files, why, err = planBaseReplay(r, w.branch, w.head, tip)
		switch {
		case err != nil:
			return reach{}, &planError{"replay", err}
		case why != "":
			return cantReachYet(causeCantReplay, why), nil
		case len(files) > 0:
			return conflictsIn(tip, w.head, files, attemptReplaying), nil
		case rp.tip == tip:
			return readyByFastForward(tip, tip, rp), nil
		}
		head = rp.tip
	}
	tree, files, err := r.git.MergeTree(tip, head)
	switch {
	case err != nil:
		return reach{}, &planError{"merge", err}
	case len(files) > 0:
		return conflictsIn(tip, head, files, attemptMerging), nil
	}
	return readyByMerge(tip, head, tree, rp), nil
}
