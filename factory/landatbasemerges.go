package factory

import "github.com/tomoram/code-central/api"

// The merges baseLanding made and hasn't landed yet: kept by Repository
// in its baseState's mergedOn, and written, read and cleared only here.

// mergeOn is the base the Factory merged a Ticket into, and the merge
// commit it made there.
type mergeOn struct{ base, commit string }

// recordMerge records each of tickets as merged in r as m says.
func (b *baseLanding) recordMerge(r *repository, tickets []api.TicketView, m mergeOn) {
	s := b.l.stateOf(r)
	if s.mergedOn == nil {
		s.mergedOn = map[string]mergeOn{}
	}
	for _, tk := range tickets {
		s.mergedOn[tk.ID] = m
	}
}

// forgetMerge is the merge made for the Ticket in r, which has landed
// there, forgotten.
func (b *baseLanding) forgetMerge(r *repository, id string) (mergeOn, bool) {
	s := b.l.stateOf(r)
	m, ok := s.mergedOn[id]
	delete(s.mergedOn, id)
	return m, ok
}

// mergedOnOldBase is the merge the Factory made for the Ticket into a
// base of r's the Project no longer names, when that base still holds it.
// The Factory keeps it only in memory: a Ticket merged before a restart is
// merged again into the base the Project names then.
func (b *baseLanding) mergedOnOldBase(r *repository, id string) (mergeOn, bool) {
	m, ok := b.l.stateOf(r).mergedOn[id]
	if !ok || m.base == b.l.repos.baseOf(r) || !r.git.IsAncestor(m.commit, "refs/heads/"+m.base) {
		return mergeOn{}, false
	}
	return m, true
}

// mergedOnBase is the merge the Factory made for the Ticket into base in
// r, or, when it made none there, head.
func (b *baseLanding) mergedOnBase(r *repository, id, base, head string) string {
	if m, ok := b.l.stateOf(r).mergedOn[id]; ok && m.base == base {
		return m.commit
	}
	return head
}

// followRewrite moves the merges made in r to the commits rewritten made
// of them, as r's base's history was rebuilt.
func (b *baseLanding) followRewrite(r *repository, rewritten map[string]string) {
	s := b.l.stateOf(r)
	for id, m := range s.mergedOn {
		if made, ok := rewritten[m.commit]; ok {
			s.mergedOn[id] = mergeOn{m.base, made}
		}
	}
}
