package factory

import "fmt"

// The planner answers one question for every landing route: how does
// this work reach this branch in this Repository? Each route is a
// function of its own, plan<Route>, over a repository, its Base name and
// the route's plain inputs, returning a reach, or an error for a git
// failure, which the caller prints as a warning and retries next poll.
// It reads the target's tip, checks whether the work is in it already,
// replays the work under Rebase, and runs MergeTree; it moves no ref and
// calls no Code Central, so callers only turn a reach into action.

// reach is how work reaches a branch, as a landing route plans it: its
// kind, and the fields that kind uses.
type reach struct {
	kind reachKind
	// head is the work: once replayed, its replayed tip. On reachConflicts
	// it is what conflicted: the work as finished when replaying it did.
	head string
	// tip is the target's tip it was planned against.
	tip string
	// landed is, on reachThere, whether the work's landed commit holds
	// head, so it has landed already, rather than the target holding it.
	landed bool
	// replay, replacement and rebuild are, on reachReady, the rewrite to
	// make before the join: the Ticket's branch moved to its work replayed
	// onto tip; for a Spec merge Ticket, the Spec Branch moved from tip to
	// head, its rebased result; or, for a Spec into Base, the Spec Branch
	// moved to head, itself rebuilt onto the base's tip.
	replay      *replay
	replacement *specBranchReplacement
	rebuild     *specBranchRebuild
	join        join
	// tree is the tree MergeTree made, on a reachReady by joinMerge.
	tree string
	// files and what are what conflicted, on reachConflicts, and fork the
	// fork point replacing replayed the target's commits from.
	files []string
	what  attempt
	fork  string
	// cause and reason are why it can't land yet, on reachCantYet, in the
	// wording comments use.
	cause  cause
	reason string
}

type reachKind int

const (
	// reachThere is work the target holds already.
	reachThere reachKind = iota + 1
	// reachReady is work that can reach the target, after any rewrite,
	// by its join.
	reachReady
	// reachConflicts is work that conflicts with the target.
	reachConflicts
	// reachCantYet is work that can't reach the target yet.
	reachCantYet
)

// join is how ready work joins the target.
type join int

const (
	// joinMerge is a merge of head into tip, making tree.
	joinMerge join = iota
	// joinFastForward is a move of the target to head, which descends
	// from tip, or is it, or, by a replacement, is the target rebased.
	joinFastForward
)

// attempt is what the Factory tried that conflicted.
type attempt int

const (
	attemptMerging attempt = iota
	attemptReplaying
	// attemptReplacing is replaying the Spec Branch's commits since a Spec
	// merge Ticket's fork point onto its head.
	attemptReplacing
)

// cause is why work can't reach the target yet, for each route to keep
// its own handling.
type cause int

const (
	// causeTargetMissing is a target that isn't a branch.
	causeTargetMissing cause = iota + 1
	// causeCantReplay is work that can't be replayed: it has no branch,
	// its branch has moved on, uncommitted changes are in the way, or, to
	// replace a Spec Branch, its fork point isn't recorded.
	causeCantReplay
	// causeSpecBranchMissing is a Spec into Base whose Spec Branch isn't a
	// branch.
	causeSpecBranchMissing
	// causeCantRebuild is a Spec Branch that can't be rebuilt onto the
	// base: it holds a merge the Factory didn't make, or one with more than
	// two parents.
	causeCantRebuild
)

func reachedAlready(head string, landed bool) reach {
	return reach{kind: reachThere, head: head, landed: landed}
}

func readyByMerge(tip, head, tree string, rp *replay) reach {
	return reach{kind: reachReady, tip: tip, head: head, tree: tree, replay: rp, join: joinMerge}
}

func readyByFastForward(tip, head string, rp *replay) reach {
	return reach{kind: reachReady, tip: tip, head: head, replay: rp, join: joinFastForward}
}

func readyByReplacing(rp *specBranchReplacement) reach {
	return reach{kind: reachReady, tip: rp.tip, head: rp.next, replacement: rp, join: joinFastForward}
}

func conflictsIn(tip, head string, files []string, what attempt) reach {
	return reach{kind: reachConflicts, tip: tip, head: head, files: files, what: what}
}

func replacingConflictsIn(tip, head, fork string, files []string) reach {
	return reach{kind: reachConflicts, tip: tip, head: head, files: files, what: attemptReplacing, fork: fork}
}

func cantReachYet(c cause, reason string) reach {
	return reach{kind: reachCantYet, cause: c, reason: reason}
}

// planError is a git failure in a planning step: replay, merge, or
// replay a Spec Branch onto its rebased result, as the warning line names
// it.
type planError struct {
	step string
	err  error
}

func (e *planError) Error() string { return fmt.Sprintf("can't %s: %v", e.step, e.err) }

func (e *planError) Unwrap() error { return e.err }
