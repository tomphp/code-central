package core

import (
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// The Managed Factory's status (Spec code-central-1368): Stopped and Failed
// from the Project's record, Running and Restarting from the status row the
// service running it writes, as read on the Factory Status tick.

// setManagedFactoryStatus sets v's status, and what the status row of the
// Project key reports while it is live: the service's host, the settings
// it started with, its Heartbeat's Factory Status and its restarts.
func (c *Core) setManagedFactoryStatus(v *api.ManagedFactoryView, key string, m *domain.ManagedFactory) {
	run, live := c.factories.ManagedFactoryRun(key, c.now())
	if live {
		v.ServiceHost = run.ServiceHost
		v.Started = startedView(run.Started)
		v.RestartNeeded = !run.Started.StartsLike(m.ManagedFactorySettings)
		v.FactoryStatus = c.managedHeartbeat(key, run)
		if run.Restarting() {
			v.Restarting = &api.ManagedFactoryRestartingView{Restarts: run.Restarts, LastLine: run.LastLine, NextStart: run.NextStart}
		}
	}
	v.Status = c.managedFactoryStatus(m, v, run, live)
}

// managedFactoryStatus is where m stands: the Project's Failure and Stop
// mark first, then its live status row, then whether it should run and a
// service on its host can.
func (c *Core) managedFactoryStatus(m *domain.ManagedFactory, v *api.ManagedFactoryView, run store.ManagedFactoryRun, live bool) api.ManagedFactoryStatus {
	switch {
	case m.Failure != nil:
		return api.ManagedFactoryFailed
	case m.Stop != nil:
		return api.ManagedFactoryStopped
	case live && run.Service != c.foundation.Service().ID:
		return api.ManagedFactoryElsewhere
	case live && run.Restarting():
		return api.ManagedFactoryRestarting
	case live && v.FactoryStatus != "":
		return api.ManagedFactoryRunning
	case live:
		return api.ManagedFactoryStarting
	case !v.ShouldRun:
		return api.ManagedFactoryStopped
	}
	if _, ok := c.serviceOn(m.Host); !ok {
		return api.ManagedFactoryWaiting
	}
	return api.ManagedFactoryStarting
}

// managedHeartbeat is the Factory Status of the Managed Factory run's
// Heartbeat, or "" while it is Offline or has none.
func (c *Core) managedHeartbeat(key string, run store.ManagedFactoryRun) api.FactoryStatusName {
	for _, f := range c.factories.FactoryStatus(key, c.now()).Factories {
		if f.Managed && f.Host == run.ServiceHost && f.Status != api.FactoryOffline {
			return f.Status
		}
	}
	return ""
}

// managedFactoryFailedRows is p's Managed Factory failed row while its
// Managed Factory has a Failure.
func managedFactoryFailedRows(p domain.Project) []api.NeedsMeRow {
	m := p.ManagedFactory
	if m == nil || m.Failure == nil {
		return nil
	}
	return []api.NeedsMeRow{{Project: p.Key, Title: "Managed Factory failed", Reason: api.ReasonManagedFactoryFailed, Since: m.Failure.At,
		ManagedFactoryFailed: &api.ManagedFactoryFailedView{Reason: m.Failure.Reason, Host: m.Host, Action: "start_managed_factory"}}}
}

// startedView is the Path and options s starts a Factory with.
func startedView(s domain.ManagedFactorySettings) *api.ManagedFactoryStartedView {
	return &api.ManagedFactoryStartedView{Path: s.Path, Harness: string(s.Harness), Model: s.Model, Effort: s.Effort, BypassPermissions: s.BypassPermissions,
		NoChat: s.NoChat, PollSeconds: int(s.Poll / time.Second), Verbose: s.Verbose, HarnessArgs: orEmpty(s.HarnessArgs)}
}
