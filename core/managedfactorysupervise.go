// The supervisor's side of the Managed Factories (Spec code-central-1368):
// what the service's supervision reads to decide which to run, and what it
// reports: the Factory Lease it holds, the status row of each it runs, and
// the Failures and crash streaks notify counts.
package core

import (
	"context"
	"maps"
	"slices"
	"sync"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/store"
)

// supervisedFactories is what the supervision reported, in memory only.
type supervisedFactories struct {
	mu sync.Mutex
	// leases are the Factory Leases by Project, as last known.
	leases map[string]store.Lease
	// attention is what notify counts, by Project.
	attention map[string]api.ManagedFactoryAttention
	// ceiling is whether each Project's crash streak has reached the
	// longest wait, so a streak counts once.
	ceiling map[string]bool
}

func newSupervisedFactories() *supervisedFactories {
	return &supervisedFactories{leases: map[string]store.Lease{}, attention: map[string]api.ManagedFactoryAttention{}, ceiling: map[string]bool{}}
}

// ManagedFactories is every Project's Managed Factory, with whether the
// supervisor should run it now, in Project order.
func (c *Core) ManagedFactories(context.Context) []api.SupervisedFactory {
	out := []api.SupervisedFactory{}
	c.store.View(func(r store.Reader) error {
		for _, p := range r.Projects() {
			if m := p.ManagedFactory; m != nil {
				out = append(out, api.SupervisedFactory{Project: p.Key, Settings: m.ManagedFactorySettings,
					ShouldRun: m.ShouldRun(!p.Archived.IsZero(), c.liveService), Stop: m.Stop})
			}
		}
		return nil
	})
	return out
}

// HoldFactoryLease renews the Project key's Factory Lease for this service,
// or takes it when it is free, and reports whether this service holds it,
// so its supervisor runs key's Managed Factory. A change in who holds it
// publishes a notice. When the Store can't be reached the Lease is held,
// as last known, until it lapses, and the error is for the log.
func (c *Core) HoldFactoryLease(_ context.Context, key string) (bool, error) {
	now := c.now()
	self := c.foundation.Service()
	l, err := c.store.Services().HoldFactoryLease(key, self.ID, self.Host, now)
	if err != nil {
		l, ok := c.supervised.lease(key)
		return ok && l.Holder == self.ID && !l.Lapsed(now), err
	}
	if c.supervised.hold(l, now) {
		c.events.Publish(events.Event{Type: events.ProjectChanged, Project: key})
	}
	return l.Holder == self.ID, nil
}

// FailManagedFactory is the supervisor's report that key's Managed Factory
// exited for the human, or couldn't start, with reason: it goes Failed,
// which ends its Start mark and stops it running until the human starts
// it, and notify sends one Notification.
func (c *Core) FailManagedFactory(_ context.Context, key, reason string) {
	now := c.now()
	went := false
	_, err := c.writeManagedFactory(key, false, func(_ store.Reader, m *domain.ManagedFactory) (*domain.ManagedFactory, error) {
		if m == nil {
			return nil, nil
		}
		failed := m.Failed(reason, now)
		went = true
		return &failed, nil
	})
	if err != nil {
		c.foundation.Logf("cannot mark %s's Managed Factory Failed: %v", key, err)
	}
	if !went {
		return
	}
	c.supervised.failed(key, reason)
	c.events.Publish(events.Event{Type: events.ProjectChanged, Project: key})
}

// ReportManagedFactoryRun writes key's status row as this service's, run
// has it: Starting or Running until it crashes, then Restarting until its
// next start. A crash streak that reaches the longest wait counts once
// for notify. The row shows at once, not on the next Factory Status tick.
func (c *Core) ReportManagedFactoryRun(ctx context.Context, key string, run api.ManagedFactoryRunReport) {
	now := c.now()
	self := c.foundation.Service()
	row := store.ManagedFactoryRun{Project: key, Service: self.ID, ServiceHost: self.Host, Started: run.Started, Restarts: run.Restarts,
		LastLine: run.LastLine, NextStart: run.NextStart, Expires: now.Add(store.ServiceLife)}
	if err := c.store.Services().PutManagedFactoryRun(row); err != nil {
		c.foundation.Logf("cannot write %s's Managed Factory status row: %v", key, err)
	}
	c.supervised.crashing(key, run)
	c.RefreshManagedFactoryRuns(ctx)
}

// ClearManagedFactoryRun deletes key's status row, once this service has
// stopped its Managed Factory or it failed; another service's row stands.
func (c *Core) ClearManagedFactoryRun(ctx context.Context, key string) {
	if err := c.store.Services().DeleteManagedFactoryRun(key, c.foundation.Service().ID); err != nil {
		c.foundation.Logf("cannot delete %s's Managed Factory status row: %v", key, err)
	}
	c.supervised.cleared(key)
	c.RefreshManagedFactoryRuns(ctx)
}

// RefreshManagedFactoryRuns rereads the status rows, as the Factory Status
// tick does, publishing a notice for each Project whose row changed: for a
// row this service wrote, or one another service on the Store did.
func (c *Core) RefreshManagedFactoryRuns(context.Context) {
	for _, key := range c.factories.RefreshManagedFactoryRuns(c.now()) {
		c.events.Publish(events.Event{Type: events.ProjectChanged, Project: key})
	}
}

// ManagedFactoryAttention is what notify counts of every Managed Factory
// the supervisor has reported on, by Project.
func (c *Core) ManagedFactoryAttention(context.Context) []api.ManagedFactoryAttention {
	s := c.supervised
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]api.ManagedFactoryAttention, 0, len(s.attention))
	for _, key := range slices.Sorted(maps.Keys(s.attention)) {
		out = append(out, s.attention[key])
	}
	return out
}

// hold records l as the Project's Factory Lease and reports whether who
// holds it changed, or it had lapsed.
func (s *supervisedFactories) hold(l store.Lease, now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	was, known := s.leases[l.Project]
	s.leases[l.Project] = l
	return !known || was.Holder != l.Holder || was.Host != l.Host || was.Lapsed(now)
}

// lease is the Project key's Factory Lease as last known.
func (s *supervisedFactories) lease(key string) (store.Lease, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	l, ok := s.leases[key]
	return l, ok
}

// failed counts one more Failure for key, with its reason, for notify.
func (s *supervisedFactories) failed(key, reason string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	a := s.attention[key]
	a.Project, a.Failures, a.LastFailure = key, a.Failures+1, reason
	s.attention[key] = a
}

// crashing counts key's crash streak once it reaches the longest wait.
func (s *supervisedFactories) crashing(key string, run api.ManagedFactoryRunReport) {
	s.mu.Lock()
	defer s.mu.Unlock()
	was := s.ceiling[key]
	s.ceiling[key] = run.Ceiling
	if run.Ceiling && !was {
		a := s.attention[key]
		a.Project, a.Crashing, a.LastCrash = key, a.Crashing+1, run.LastLine
		s.attention[key] = a
	}
}

// cleared forgets key's crash streak, once its row is gone, so the next
// streak to reach the longest wait counts again.
func (s *supervisedFactories) cleared(key string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.ceiling, key)
}
