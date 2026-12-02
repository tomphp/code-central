package core

import (
	"errors"
	"time"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/store"
)

// ManagedFactoryRun is what the service running a Managed Factory reports
// of it: its crash restarts, the last line it wrote, and while it waits to
// restart, when it next starts.
type ManagedFactoryRun struct {
	Restarts  int
	LastLine  string
	NextStart time.Time
}

// ReportManagedFactoryRun writes the Project key's Managed Factory status
// row as the service id on host running it does, started with the Managed
// Factory's settings as they are now, and reads it as a Factory Status tick
// does.
func (c *Core) ReportManagedFactoryRun(key, id, host string, run ManagedFactoryRun) error {
	var started domain.ManagedFactorySettings
	c.store.View(func(r store.Reader) error {
		if p, ok := r.Project(key); ok && p.ManagedFactory != nil {
			started = p.ManagedFactory.ManagedFactorySettings
		}
		return nil
	})
	err := c.store.Services().PutManagedFactoryRun(store.ManagedFactoryRun{Project: key, Service: id, ServiceHost: host, Started: started,
		Restarts: run.Restarts, LastLine: run.LastLine, NextStart: run.NextStart, Expires: c.now().Add(store.ServiceLife)})
	if err != nil {
		return err
	}
	for _, p := range c.factories.RefreshManagedFactoryRuns() {
		c.events.Publish(events.Event{Type: events.ProjectChanged, Project: p})
	}
	return nil
}

// FailManagedFactory gives up on the Project key's Managed Factory for
// reason, as the supervisor does for something only the human can fix.
func (c *Core) FailManagedFactory(key, reason string) error {
	err := c.store.Update(func(w store.Writer) error {
		p, ok := w.Project(key)
		if !ok || p.ManagedFactory == nil {
			return errors.New(key + " has no Managed Factory")
		}
		failed := p.ManagedFactory.Failed(reason, c.now())
		p.ManagedFactory = &failed
		return w.PutProject(p)
	})
	if err != nil {
		return err
	}
	c.events.Publish(events.Event{Type: events.ProjectChanged, Project: key})
	return nil
}
