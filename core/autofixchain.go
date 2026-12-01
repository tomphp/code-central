package core

import (
	"slices"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
)

// Auto-fix chains its attempts (Spec code-central-1022, ADR 0066): an
// open auto fix Ticket covers the Tickets its CI failed item listed, so
// a later commit carrying them waits on it out of Needs Me, until the
// fix Ticket's own push has a CI result and its item lists it, which is
// the next attempt.

// ciAutoFix is what Auto-fix does about t's CI failure in the Repository
// name, nil when it does nothing.
func (e *evaluation) ciAutoFix(t domain.Ticket, name string) *api.CIAutoFixView {
	rc := e.projectCI().Ticket(t).In(name)
	switch {
	case rc == nil:
		return nil
	case rc.Fixing != nil && rc.Fixing.AutoFix != nil:
		return &api.CIAutoFixView{Fixing: &api.AutoFixFixingView{FixTicket: domain.DisplayID(e.p.Key, rc.Fixing.Number), Attempt: rc.Fixing.AutoFix.Attempt, Limit: e.p.CI.AutoFix.AttemptLimit()}}
	case rc.Covering != nil:
		return &api.CIAutoFixView{Covering: &api.AutoFixCoveringView{FixTicket: domain.DisplayID(e.p.Key, rc.Covering.Number), Commit: rc.Covering.AutoFix.Commit}}
	}
	if it, ok := e.itemIn(t, name); ok {
		if stopped := e.autoFixStoppedLine(it); stopped != nil {
			return &api.CIAutoFixView{Stopped: stopped}
		}
	}
	return nil
}

// autoFixStoppedLine is it's "Auto-fix stopped" line while Auto-fix has
// stopped at the limit on it, nil otherwise: each attempt, found by
// following the chain back from the highest auto fix Ticket it lists.
func (e *evaluation) autoFixStoppedLine(it ci.Item) *api.AutoFixStoppedView {
	plan, status := e.planAutoFix(it)
	if status != autoFixStopped {
		return nil
	}
	v := &api.AutoFixStoppedView{Attempts: []string{}}
	// A chain is never longer than its highest attempt.
	for n := plan.mark.Previous; n != 0 && len(v.Attempts) < plan.mark.Attempt; {
		v.Attempts = append(v.Attempts, domain.DisplayID(e.p.Key, n))
		fix, ok := e.r.Ticket(e.p.Key, n)
		if !ok || fix.AutoFix == nil {
			break
		}
		n = fix.AutoFix.Previous
	}
	slices.Reverse(v.Attempts)
	return v
}
