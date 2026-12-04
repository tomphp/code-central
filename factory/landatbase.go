package factory

import (
	"context"

	"github.com/tomoram/code-central/api"
)

// Landing at a Base (Spec code-central-1301): both the Ticket and the
// Spec routes land work at a Repository's Base through baseLanding, which
// makes the merge the plan calls for, advances the Base and records the
// merge, then, for each Ticket, pushes the Base, holds the Ticket at the
// CI gate, reports the Push and makes the land call, in that order.

// baseLanding lands Tickets at a Base, remembering from poll to poll the
// merges made and not landed yet (in each Repository's baseState), the
// Push reports that failed and the CI gate lines already said.
type baseLanding struct {
	l *lander
	// saidOnCI is "<ticket>@<pushed commit>@<CI result>" of Tickets the
	// CI gate holds, already said.
	saidOnCI map[string]bool
	// unreported is, by "<ticket>@<Repository Name>", the commit a push
	// under Merge + Push left that Repository's remote base holding, whose
	// report as the Ticket's pushed commit there failed, to report next
	// poll.
	unreported map[string]string
}

func newBaseLanding(l *lander) *baseLanding {
	return &baseLanding{l: l, saidOnCI: map[string]bool{}, unreported: map[string]string{}}
}

// basePlan is how work lands at r's Base, as its route planned it: at
// old, a merge the Factory made into a Base the Project no longer names,
// or as reach says.
type basePlan struct {
	r     *repository
	old   *mergeOn
	reach reach
}

// baseMerge is what a route gives land for the merge it may make: its
// message, the name its warning names, the Ticket's or the Spec's, and
// merged, if set, called once the Base is advanced to it.
type baseMerge struct {
	message, name string
	merged        func(base, merge string)
}

// land lands tickets at the Base of pl's Repository as pl says, and
// reports whether landing can go on to the next Repository. Work merged
// on an old Base lands on it, at that merge; work already in the Base
// lands at the merge the Factory made there, if any, else at its head, as
// does work that joins by fast-forward. Anything else is merged with m's
// message, the Base advanced to the merge and each Ticket recorded as
// merged there, then each lands at it. A merge or advance that fails
// leaves the Tickets where they are, to be tried again next poll.
func (b *baseLanding) land(ctx context.Context, p api.ProjectView, pl basePlan, tickets []api.TicketView, m baseMerge) bool {
	l := b.l
	r, base, o := pl.r, l.repos.baseOf(pl.r), pl.reach
	switch {
	case pl.old != nil:
		return b.landEach(ctx, tickets, p, r, pl.old.base, pl.old.commit)
	case o.kind == reachThere:
		return b.landEach(ctx, tickets, p, r, base, b.mergedOnBase(r, tickets[0].ID, base, o.head))
	case o.join == joinFastForward:
		return b.landEach(ctx, tickets, p, r, base, o.head)
	}
	merge, err := r.git.CommitTree(o.tree, m.message, o.tip, o.head)
	if err != nil {
		l.printf("warning: %s: can't make the merge commit%s: %v", m.name, r.where(), err)
		return false
	}
	if b.checksMerge(p, r, o) && !b.mergeChecked(ctx, tickets, r, merge, m.name) {
		return false
	}
	if why := l.advanceBase(r, o.tip, merge); why != "" {
		for _, tk := range tickets {
			l.cantLandIn(ctx, tk, r, why)
		}
		return false
	}
	if m.merged != nil {
		m.merged(base, merge)
	}
	b.recordMerge(r, tickets, mergeOn{base, merge})
	return b.landEach(ctx, tickets, p, r, base, merge)
}

// landEach lands each of tickets in r at commit, which is in r's base,
// and reports whether landing can go on to the next Repository: every
// one's push and land call went through.
func (b *baseLanding) landEach(ctx context.Context, tickets []api.TicketView, p api.ProjectView, r *repository, base, commit string) bool {
	ok := true
	for _, tk := range tickets {
		ok = b.landTicket(ctx, tk, p, r, base, commit) && ok
	}
	return ok
}

// landTicket lands tk in r at commit, which is in r's base, and reports
// whether landing can go on to the next Repository: false when the push
// failed, which leaves tk where it is, commented, or the land call did.
// Under r's Merge with Push on, it first makes sure the remote's base
// holds commit. With CI Tracking on as well, the CI gate holds in each
// Repository CI Tracking watches: tk lands there only once its CI result
// there is passed, at the pushed commit that passed (ADR 0019, ADR 0034),
// so another Repository's red build doesn't hold it back, and the next
// Repository goes on once the push is made, as the gate holds only the
// land. A Repository Not watched lands once pushed, and a local-only one,
// with Push off, once merged.
func (b *baseLanding) landTicket(ctx context.Context, tk api.TicketView, p api.ProjectView, r *repository, base, commit string) bool {
	l := b.l
	policies := p.LandingPolicies()
	own := r.policy(policies)
	if !own.PushesBase() {
		return b.landAt(ctx, tk, r, commit)
	}
	v, _ := viewIn(tk, r)
	gated := own.CIGateHolds() && !v.CINotWatched
	if gated && b.pushedBase(r, v.PushedCommit, base, commit) {
		b.landOnCI(ctx, tk, r, v)
		return true
	}
	pushed, why := l.push(ctx, r, r.remote, base, commit, false)
	if why != "" {
		l.cantLandIn(ctx, tk, r, why)
		return false
	}
	if pushed {
		l.printf("%s: pushed %s to %s%s", tk.ID, base, r.remote, r.where())
	}
	if !gated {
		return b.landAt(ctx, tk, r, commit)
	}
	// CI runs on what the push left the remote's base holding. A push
	// made on an earlier poll whose report failed is reported as what it
	// pushed then, not as a later Ticket's push the remote's base holds
	// since. Its CI result is read on a later poll.
	key := tk.ID + "@" + r.name
	switch {
	case pushed:
		commit = l.remoteTip(r, r.remote, base, commit)
	case b.unreported[key] != "":
		commit = b.unreported[key]
	}
	if l.reportPushed(ctx, tk, policies, r, base, commit) {
		delete(b.unreported, key)
	} else {
		b.unreported[key] = commit
	}
	return true
}

// pushedBase reports whether pushed, a Ticket's pushed commit in r, is
// r's base on its Push remote holding commit: pushed and reported
// already, so what the remote's base holds now, maybe a later Ticket's
// push, mustn't replace it. A pushed commit of its branch, from Branch +
// Push, isn't one.
func (b *baseLanding) pushedBase(r *repository, pushed *api.PushedCommitView, base, commit string) bool {
	if pushed == nil {
		return false
	}
	return r.git.IsAncestor(commit, pushed.Commit) && r.git.IsAncestor(pushed.Commit, "refs/remotes/"+r.remote+"/"+base)
}

// landOnCI lands tk in r, where the CI gate holds it, once v, its Changed
// Repository there, has a passed CI result, at the pushed commit that
// passed, or once the human chose Land anyway on a failed one there, at
// its latest. Until then it stays where it is, with a line for each CI
// result it waits on.
func (b *baseLanding) landOnCI(ctx context.Context, tk api.TicketView, r *repository, v api.ChangedRepositoryView) {
	pushed := v.PushedCommit.Commit
	if v.CIResult == api.CIPassed {
		b.landAt(ctx, tk, r, v.CICommit)
		return
	}
	if (v.CIResult == api.CIFailed || v.CIResult == api.CICancelled) && v.LandAnyway {
		b.l.printf("%s: landing anyway at %s%s, as you chose, though its CI %s", tk.ID, short(pushed), r.where(), v.CIResult)
		b.landAt(ctx, tk, r, pushed)
		return
	}
	key := tk.ID + "@" + pushed + "@" + string(v.CIResult)
	if b.saidOnCI[key] {
		return
	}
	b.saidOnCI[key] = true
	if v.CIResult == api.CIFailed {
		b.l.printf("%s: CI failed at %s%s, so it stays %s", tk.ID, short(pushed), r.where(), tk.State)
		return
	}
	if v.CIResult == api.CICancelled {
		b.l.printf("%s: CI cancelled at %s%s, so it stays %s", tk.ID, short(pushed), r.where(), tk.State)
		return
	}
	b.l.printf("%s: waiting on CI at %s%s before it lands", tk.ID, short(pushed), r.where())
}

// landAt calls land with the commit that put tk's work into r's base,
// naming r unless it is the Home Repository, and prints the base it was
// merged into.
func (b *baseLanding) landAt(ctx context.Context, tk api.TicketView, r *repository, commit string) (landed bool) {
	l := b.l
	in := api.LandInput{Ticket: api.Ref(tk.ID), Commit: commit}
	if !r.home {
		in.Repository = r.name
	}
	if _, err := l.client.Land(ctx, l.project, in); err != nil {
		if ctx.Err() == nil {
			l.printf("%s: land: %v", tk.ID, err)
		}
		return false
	}
	base := l.repos.baseOf(r)
	if m, ok := b.forgetMerge(r, tk.ID); ok {
		base = m.base
	}
	l.printf("%s: landed on %s at %s%s", tk.ID, base, short(commit), r.where())
	return true
}
