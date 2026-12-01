package core

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// The Managed Factory (Spec code-central-1368): the human's settings for
// the Factory a service runs for the Project, and the Start, Drain and
// Force stop marks that steer it. Each is a Store write, so it works from
// any service sharing the Store; saving one publishes project.changed,
// which wakes the supervisor.

// SetClonePathCheck makes c check a Managed Factory's clone when one is
// saved on this service's host. Call it before serving; without it,
// nothing is checked.
func (c *Core) SetClonePathCheck(check api.ClonePathCheck) { c.clonePathCheck = check }

// SetManagedFactory is the human's set_managed_factory: the settings
// whole, keeping the marks. It never restarts a running Managed Factory;
// the settings apply at its next start.
func (c *Core) SetManagedFactory(ctx context.Context, key string, in api.SetManagedFactoryInput) (api.Written[api.ProjectView], error) {
	if err := foundation.HumanOnly(ctx, "set_managed_factory"); err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	s, err := domain.ManagedFactorySettings{Host: in.Host, Path: in.Path, Harness: domain.Harness(in.Harness), Model: in.Model, Effort: in.Effort,
		BypassPermissions: in.BypassPermissions, NoChat: in.NoChat, Poll: time.Duration(in.PollSeconds) * time.Second, Verbose: in.Verbose, HarnessArgs: in.HarnessArgs}.Defaulted()
	if bad := (*domain.ManagedFactoryError)(nil); errors.As(err, &bad) {
		return api.Written[api.ProjectView]{}, &api.Error{Code: api.Invalid, Field: bad.Field, Message: bad.Message, Fix: bad.Fix}
	}
	if err := c.checkClonePath(s, key); err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	return c.writeManagedFactory(key, in.Full, func(r store.Reader, m *domain.ManagedFactory) (*domain.ManagedFactory, error) {
		if s.Effort != "" {
			if err := foundation.CheckEffort(r, key, "effort", s.Effort); err != nil {
				return nil, err
			}
		}
		var next domain.ManagedFactory
		if m != nil {
			next = *m
		}
		s.AutoStart = m == nil || m.AutoStart
		if in.AutoStart != nil {
			s.AutoStart = *in.AutoStart
		}
		next.ManagedFactorySettings = s
		return &next, nil
	})
}

// RemoveManagedFactory is the human's remove_managed_factory, refused
// while the Managed Factory is running or draining.
func (c *Core) RemoveManagedFactory(ctx context.Context, key string, in api.ManagedFactoryInput) (api.Written[api.ProjectView], error) {
	if err := foundation.HumanOnly(ctx, "remove_managed_factory"); err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	return c.writeManagedFactory(key, in.Full, func(_ store.Reader, m *domain.ManagedFactory) (*domain.ManagedFactory, error) {
		if m != nil && c.managedFactoryRuns(key, m) {
			return nil, &api.Error{Code: api.ActionNotAllowed, Message: "the Managed Factory is running", Fix: "drain or force stop it, then remove it once it has stopped"}
		}
		return nil, nil
	})
}

// StartManagedFactory is the human's start_managed_factory: it clears the
// Stop mark and the Failure and sets the Start mark, naming this service
// when it is on the Managed Factory's host, else a live one there. It is
// refused while the Managed Factory is running or draining.
func (c *Core) StartManagedFactory(ctx context.Context, key string, in api.ManagedFactoryInput) (api.Written[api.ProjectView], error) {
	if err := foundation.HumanOnly(ctx, "start_managed_factory"); err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	return c.writeManagedFactory(key, in.Full, func(_ store.Reader, m *domain.ManagedFactory) (*domain.ManagedFactory, error) {
		if m == nil {
			return nil, notSetUp()
		}
		if c.managedFactoryRuns(key, m) {
			return nil, &api.Error{Code: api.ActionNotAllowed, Message: "the Managed Factory is already running", Fix: "drain or force stop it first to start it afresh"}
		}
		service, ok := c.serviceOn(m.Host)
		if !ok {
			return nil, &api.Error{Code: api.ActionNotAllowed, Message: "no service is running on " + m.Host + " to start the Managed Factory",
				Fix: "start code-central on " + m.Host + ", or change the Managed Factory's host"}
		}
		started := m.Started(service, c.now())
		return &started, nil
	})
}

// DrainManagedFactory is the human's drain_managed_factory: it sets the
// Stop mark, so the Managed Factory finishes its Turns and exits, or
// doesn't start.
func (c *Core) DrainManagedFactory(ctx context.Context, key string, in api.ManagedFactoryInput) (api.Written[api.ProjectView], error) {
	return c.stopManagedFactory(ctx, "drain_managed_factory", key, domain.StopDrain, in.Full)
}

// ForceStopManagedFactory is the human's force_stop_managed_factory: it
// sets the Stop mark, so the Managed Factory ends its Turns at once, or
// doesn't start. After a Drain it changes the mark's kind.
func (c *Core) ForceStopManagedFactory(ctx context.Context, key string, in api.ManagedFactoryInput) (api.Written[api.ProjectView], error) {
	return c.stopManagedFactory(ctx, "force_stop_managed_factory", key, domain.StopForce, in.Full)
}

func (c *Core) stopManagedFactory(ctx context.Context, op, key string, kind domain.StopKind, full bool) (api.Written[api.ProjectView], error) {
	if err := foundation.HumanOnly(ctx, op); err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	return c.writeManagedFactory(key, full, func(_ store.Reader, m *domain.ManagedFactory) (*domain.ManagedFactory, error) {
		if m == nil {
			return nil, notSetUp()
		}
		stopped := m.Stopped(kind, c.now())
		return &stopped, nil
	})
}

func notSetUp() error {
	return &api.Error{Code: api.ActionNotAllowed, Message: "the Project has no Managed Factory", Fix: "set up the Managed Factory first"}
}

// writeManagedFactory writes the Managed Factory change makes of the
// Project's, or nothing when it makes none.
func (c *Core) writeManagedFactory(key string, full bool, change func(store.Reader, *domain.ManagedFactory) (*domain.ManagedFactory, error)) (api.Written[api.ProjectView], error) {
	var before, after api.ProjectView
	err := c.store.Update(func(w store.Writer) error {
		if err := foundation.Writable(w, key); err != nil {
			return err
		}
		p, _ := w.Project(key)
		before = c.projectView(p)
		m, err := change(w, p.ManagedFactory)
		if err != nil {
			return err
		}
		p.ManagedFactory = m
		if after = c.projectView(p); sameManagedFactory(before.ManagedFactory, after.ManagedFactory) {
			return nil
		}
		return w.PutProject(p)
	})
	if err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	return acknowledgeProject(before, after, full, c.now())
}

// checkClonePath runs the clone check on s's path when this service is on
// s's host; a clone on another host is the Factory's to refuse.
func (c *Core) checkClonePath(s domain.ManagedFactorySettings, key string) error {
	if c.clonePathCheck == nil || c.foundation.Service().Host != s.Host {
		return nil
	}
	if err := c.clonePathCheck(s.Path, key); err != nil {
		return &api.Error{Code: api.Invalid, Field: "path", Message: err.Error(),
			Fix: "give the path of a clone of this Project with its .mcp.json committed"}
	}
	return nil
}

// managedFactoryRuns reports whether a Factory on m's host is running or
// draining for the Project, from its Heartbeat.
func (c *Core) managedFactoryRuns(key string, m *domain.ManagedFactory) bool {
	return slices.ContainsFunc(c.factories.FactoryStatus(key, c.clock.Now()).Factories, func(f api.FactoryView) bool {
		return f.Host == m.Host && f.Status != api.FactoryOffline
	})
}

// serviceOn is this service when it is on host, else a live service there.
func (c *Core) serviceOn(host string) (string, bool) {
	if self := c.foundation.Service(); self.ID != "" && self.Host == host {
		return self.ID, true
	}
	regs, _ := c.store.Services().Registrations(c.now())
	for _, r := range regs {
		if r.Host == host {
			return r.ID, true
		}
	}
	return "", false
}

// liveService reports whether the service id's Registration is live.
func (c *Core) liveService(id string) bool {
	regs, _ := c.store.Services().Registrations(c.now())
	return slices.ContainsFunc(regs, func(r store.Registration) bool { return r.ID == id })
}

func (c *Core) managedFactoryView(p domain.Project) *api.ManagedFactoryView {
	m := p.ManagedFactory
	if m == nil {
		return nil
	}
	v := &api.ManagedFactoryView{Host: m.Host, Path: m.Path, AutoStart: m.AutoStart, Harness: string(m.Harness), Model: m.Model, Effort: m.Effort,
		BypassPermissions: m.BypassPermissions, NoChat: m.NoChat, PollSeconds: int(m.Poll / time.Second), Verbose: m.Verbose,
		HarnessArgs: orEmpty(m.HarnessArgs), ShouldRun: m.ShouldRun(!p.Archived.IsZero(), c.liveService)}
	if s := m.Stop; s != nil {
		v.Stop = &api.StopMarkView{Kind: string(s.Kind), At: s.At}
	}
	if f := m.Failure; f != nil {
		v.Failure = &api.ManagedFactoryFailureView{Reason: f.Reason, At: f.At}
	}
	if s := m.Start; s != nil {
		v.Start = &api.StartMarkView{Service: s.Service, At: s.At}
	}
	return v
}

func sameManagedFactory(a, b *api.ManagedFactoryView) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Host == b.Host && a.Path == b.Path && a.AutoStart == b.AutoStart && a.Harness == b.Harness && a.Model == b.Model && a.Effort == b.Effort &&
		a.BypassPermissions == b.BypassPermissions && a.NoChat == b.NoChat && a.PollSeconds == b.PollSeconds && a.Verbose == b.Verbose &&
		slices.Equal(a.HarnessArgs, b.HarnessArgs) && samePtr(a.Stop, b.Stop) && samePtr(a.Failure, b.Failure) && samePtr(a.Start, b.Start)
}

func samePtr[T comparable](a, b *T) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}
