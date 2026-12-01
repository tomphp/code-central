package ci

import (
	"slices"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

// The fix Tickets a CI failure waits on (Spec code-central-1022, ADR
// 0066): the one the human or Auto-fix opened for the failed commit, or
// an open auto fix Ticket covering it, as a later commit carrying the
// failure it was opened for.

// fixTicketOpen is the fix Ticket the human, or Auto-fix, opened for the
// failure of commit, in the Repository record names, while it is neither
// Done nor Cancelled.
func (d *Derivation) fixTicketOpen(record, commit string) (domain.Ticket, bool) {
	n := d.Response(record, commit).FixTicket
	if n == 0 {
		return domain.Ticket{}, false
	}
	fix, ok := d.ticketNumbered(n)
	return fix, ok && !finished(fix.State)
}

// covering is the open auto fix Ticket covering t's CI failed item of
// rc's latest pushed commit, if one does: the commit carries the failure
// it was opened for, and the item doesn't list the fix Ticket itself.
// Where chains meet on one commit, t's answer is the one whose mark
// covers t, else the first in number order.
func (d *Derivation) covering(t domain.Ticket, rc *RepositoryAnswers) (domain.Ticket, bool) {
	fixes := d.coveringFixes(pushedKey{rc.Name, rc.Latest.Commit})
	if len(fixes) == 0 {
		return domain.Ticket{}, false
	}
	if i := slices.IndexFunc(fixes, func(fix domain.Ticket) bool { return slices.Contains(fix.AutoFix.Covers, t.Number) }); i >= 0 {
		return fixes[i], true
	}
	return fixes[0], true
}

// coveringFixes are the open auto fix Tickets covering k's CI failed
// item, in number order, worked out once per item.
func (d *Derivation) coveringFixes(k pushedKey) []domain.Ticket {
	if fixes, ok := d.coveredBy[k]; ok {
		return fixes
	}
	fixes := []domain.Ticket{}
	for _, fix := range d.openAutoFixes() {
		if d.CarriesFailureOf(fix, k.name, k.commit) && !d.listedOn(fix, k) {
			fixes = append(fixes, fix)
		}
	}
	d.coveredBy[k] = fixes
	return fixes
}

// CarriesFailureOf reports whether commit, in the Repository name,
// carries the failure the auto fix Ticket fix was opened for: a Ticket it
// covers pushed that commit there after the commit it was opened for.
// That Ticket may since have ridden on to a still later commit: the
// Factory reports the Tickets riding onto a commit one at a time, and the
// commit they leave still carries their work.
func (d *Derivation) CarriesFailureOf(fix domain.Ticket, name, commit string) bool {
	m := fix.AutoFix
	if m == nil || m.Repository != RecordName(d.key(), name) {
		return false
	}
	return slices.ContainsFunc(m.Covers, func(n int) bool {
		t, ok := d.ticketNumbered(n)
		if !ok {
			return false
		}
		pushed := PushedIn(d.key(), t, name)
		i := slices.IndexFunc(pushed, func(pc domain.PushedCommit) bool { return pc.Commit == m.Commit })
		return i >= 0 && slices.ContainsFunc(pushed[i+1:], func(pc domain.PushedCommit) bool { return pc.Commit == commit })
	})
}

// listedOn reports whether t is listed on k's CI failed item: it is
// Accepted and not landed in k's Repository, and its CI result there is
// failed, from k's commit, its latest pushed commit there. Only its CI
// result is worked out, not whether the failure is handled, which would
// ask again whose fix Ticket covers what.
func (d *Derivation) listedOn(t domain.Ticket, k pushedKey) bool {
	pushed := PushedIn(d.key(), t, k.name)
	if t.State != domain.Accepted || landedIn(t, k.name) || len(pushed) == 0 || pushed[len(pushed)-1].Commit != k.commit {
		return false
	}
	return d.resultIn(t, k.name).Result == api.CIFailed
}

// openAutoFixes are the Project's auto fix Tickets that are neither Done
// nor Cancelled, in number order.
func (d *Derivation) openAutoFixes() []domain.Ticket {
	if !d.autoFixesRead {
		d.autoFixesRead = true
		for _, t := range d.f.Tickets {
			if t.AutoFix != nil && !finished(t.State) {
				d.autoFixes = append(d.autoFixes, t)
			}
		}
	}
	return d.autoFixes
}

func finished(s domain.State) bool { return s == domain.Done || s == domain.Cancelled }
