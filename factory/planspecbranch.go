package factory

// The Ticket into Spec Branch landing route: an Accepted Spec-landed
// Ticket's work into its Spec Branch, which the Spec lands later.

// specBranchWork is a Ticket's work in a Repository, as the Ticket into
// Spec Branch route is handed it: its ticketWork; ticket, its ID, whose
// fork point a replay starts from; replayed, whether head is its work as
// the Factory replayed it; reported, whether its merge into the Spec
// Branch is reported already; and specMerge, whether it is a Spec merge
// Ticket.
type specBranchWork struct {
	ticketWork
	ticket                        string
	replayed, reported, specMerge bool
}

// planTicketIntoSpecBranch is how w reaches the Spec Branch branch in r,
// at tip. It is there already when its landed commit holds head, or the
// Spec Branch does, or it is replayed work whose merge is reported: a
// rewrite of the Spec Branch can leave that off, and it is never replayed
// twice. Under Rebase the work is replayed onto tip, which then
// fast-forwards to it (planReplay); a Spec merge Ticket's work, the Spec
// Branch rebased onto the base, replaces it instead, with what the Spec
// Branch gained since its fork point replayed onto it first
// (planSpecBranchReplacement). Anything else joins by a merge, unless that
// conflicts (ADR 0067).
func planTicketIntoSpecBranch(r *repository, branch, tip string, w specBranchWork) (reach, error) {
	if w.hasLanded(r) {
		return reachedAlready(w.head, true), nil
	}
	if r.git.IsAncestor(w.head, tip) || w.replayed && w.reported {
		return reachedAlready(w.head, false), nil
	}
	switch {
	case w.rebase && w.specMerge:
		return planSpecBranchReplacedBy(r, branch, tip, w)
	case w.rebase:
		return planSpecBranchReplay(r, tip, w)
	}
	tree, files, err := r.git.MergeTree(tip, w.head)
	switch {
	case err != nil:
		return reach{}, &planError{"merge", err}
	case len(files) > 0:
		return conflictsIn(tip, w.head, files, attemptMerging), nil
	}
	return readyByMerge(tip, w.head, tree, nil), nil
}

// planSpecBranchReplay is w replayed onto the Spec Branch's tip, which
// fast-forwards to it.
func planSpecBranchReplay(r *repository, tip string, w specBranchWork) (reach, error) {
	rp, files, why, err := planReplay(r, w.ticket, w.branch, w.head, tip)
	switch {
	case err != nil:
		return reach{}, &planError{"replay", err}
	case why != "":
		return cantReachYet(causeCantReplay, why), nil
	case len(files) > 0:
		return conflictsIn(tip, w.head, files, attemptReplaying), nil
	}
	return readyByFastForward(tip, rp.tip, rp), nil
}

// planSpecBranchReplacedBy is the Spec Branch branch, at tip, replaced by
// a Spec merge Ticket's work, w.
func planSpecBranchReplacedBy(r *repository, branch, tip string, w specBranchWork) (reach, error) {
	rp, files, why, err := planSpecBranchReplacement(r, w.ticket, branch, w.head, tip)
	switch {
	case err != nil:
		return reach{}, &planError{"replay " + branch + " onto its rebased result", err}
	case why != "":
		return cantReachYet(causeCantReplay, why), nil
	case len(files) > 0:
		return replacingConflictsIn(tip, w.head, rp.fork, files), nil
	}
	return readyByReplacing(rp), nil
}
