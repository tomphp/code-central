package ci

import (
	"slices"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

// The per-commit reads: which Tickets' CI results read a commit, and
// whether the CI Watcher watches a pushed commit.

// ResultCommits are the commits of pushed, t's pushed commits in the
// Repository name, that its CI result there reads, newest first: under
// the CI gate there those pushed since it last moved back to Ready, any
// of which passing passes it; otherwise, or when it has pushed none
// since, its latest. pushed must hold one.
func (d *Derivation) ResultCommits(t domain.Ticket, name string, pushed []domain.PushedCommit) []domain.PushedCommit {
	var out []domain.PushedCommit
	if d.policyIn(name).CIGateHolds() {
		for _, pc := range slices.Backward(pushed) {
			if !pc.Pushed.After(t.Head.BackToReady) {
				break
			}
			out = append(out, pc)
		}
	}
	if len(out) == 0 {
		out = []domain.PushedCommit{pushed[len(pushed)-1]}
	}
	return out
}

// Reads reports whether some Ticket's CI result reads commit in the
// Repository record names: whether it is one of that Ticket's result
// commits there.
func (d *Derivation) Reads(record, commit string) bool {
	return len(d.TicketsReading(record, commit)) > 0
}

// TicketsReading are the Tickets whose CI result reads commit in the
// Repository record names, in number order: those whose latest pushed
// commit there it is, and under the CI gate those that pushed it there
// since they last moved back to Ready.
func (d *Derivation) TicketsReading(record, commit string) []domain.Ticket {
	name := RecordRepository(d.key(), record)
	var out []domain.Ticket
	for _, t := range d.pushedCommit(name, commit) {
		pushed := PushedIn(d.key(), t, name)
		if slices.ContainsFunc(d.ResultCommits(t, name, pushed), func(pc domain.PushedCommit) bool { return pc.Commit == commit }) {
			out = append(out, t)
		}
	}
	return out
}

// Watched reports whether the CI Watcher watches pc, one of rc's pushed
// commits, from rc's runs: running, or newly pushed or asked to be
// re-run, and within WaitLimit of either.
func (d *Derivation) Watched(rc *RepositoryAnswers, pc domain.PushedCommit) bool {
	// A Re-run request starts the wait again.
	since := pc.Pushed
	if rerun := d.Response(rc.Record, pc.Commit).Rerun; rerun.After(since) {
		since = rerun
	}
	if d.f.Now.Sub(since) >= WaitLimit {
		return false
	}
	return d.commitResult(rc.Record, pc.Commit, rc.Runs) == api.CIRunning || d.f.Now.Sub(since) < NewlyPushed
}

// pushedCommit are the Tickets that pushed commit in the Repository name,
// in number order.
func (d *Derivation) pushedCommit(name, commit string) []domain.Ticket {
	if d.pushedBy == nil {
		d.pushedBy = map[pushedKey][]domain.Ticket{}
		for _, t := range d.f.Tickets {
			for _, pc := range t.PushedCommits {
				k := pushedKey{RecordRepository(d.key(), pc.Repository), pc.Commit}
				if ts := d.pushedBy[k]; len(ts) == 0 || ts[len(ts)-1].Number != t.Number {
					d.pushedBy[k] = append(ts, t)
				}
			}
		}
	}
	return d.pushedBy[pushedKey{name, commit}]
}

// ticketNumbered is the Facts' Ticket numbered n.
func (d *Derivation) ticketNumbered(n int) (domain.Ticket, bool) {
	if d.byNumber == nil {
		d.byNumber = map[int]domain.Ticket{}
		for _, t := range d.f.Tickets {
			d.byNumber[t.Number] = t
		}
	}
	t, ok := d.byNumber[n]
	return t, ok
}
