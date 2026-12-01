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

// setManagedFactoryStatus sets v's status from m and the status row of the
// Project key.
func (c *Core) setManagedFactoryStatus(v *api.ManagedFactoryView, key string, m *domain.ManagedFactory) {
	run, running := c.factories.ManagedFactoryRun(key, c.now())
	if running {
		v.ServiceHost = run.ServiceHost
		v.Started = startedView(run.Started)
		v.RestartNeeded = !run.Started.StartsLike(m.ManagedFactorySettings)
	}
	switch {
	case m.Failure != nil:
		v.Status = api.ManagedFactoryFailed
	case running && run.Service != c.foundation.Service().ID:
		v.Status = api.ManagedFactoryElsewhere
	case running && run.Restarting():
		v.Status = api.ManagedFactoryRestarting
		v.Restarting = &api.ManagedFactoryRestartingView{Restarts: run.Restarts, LastLine: run.LastLine, NextStart: run.NextStart}
	case running:
		v.Status = api.ManagedFactoryStarting
		if status, ok := c.managedHeartbeat(key, run); ok {
			v.Status, v.FactoryStatus = api.ManagedFactoryRunning, status
		}
	case !v.ShouldRun:
		v.Status = api.ManagedFactoryStopped
	default:
		v.Status = api.ManagedFactoryStarting
		if _, ok := c.serviceOn(m.Host); !ok {
			v.Status = api.ManagedFactoryWaiting
		}
	}
}

// managedHeartbeat is the Factory Status of the Managed Factory run's
// Heartbeat, unless it is Offline or has none.
func (c *Core) managedHeartbeat(key string, run store.ManagedFactoryRun) (api.FactoryStatusName, bool) {
	for _, f := range c.factories.FactoryStatus(key, c.now()).Factories {
		if f.Managed && f.Host == run.ServiceHost && f.Status != api.FactoryOffline {
			return f.Status, true
		}
	}
	return "", false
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

func startedView(s domain.ManagedFactorySettings) *api.ManagedFactoryStartedView {
	return &api.ManagedFactoryStartedView{Path: s.Path, Harness: string(s.Harness), Model: s.Model, Effort: s.Effort, BypassPermissions: s.BypassPermissions,
		NoChat: s.NoChat, PollSeconds: int(s.Poll / time.Second), Verbose: s.Verbose, HarnessArgs: orEmpty(s.HarnessArgs)}
}
