package core

import (
	"context"

	"github.com/tomoram/code-central/managedfactory"
)

// FactoryLog is the Factory Log the service's supervision writes and
// FollowFactoryLog reads.
func (c *Core) FactoryLog() *managedfactory.Log { return c.factoryLog }

// A FactoryLogFeed follows a Project's Factory Log. When another service
// holds the Project's Factory Lease its Log is there: Host names that
// service's host, and the feed never wakes.
type FactoryLogFeed struct {
	*managedfactory.LogFeed
	host string
}

// Host is the host of the service whose Log it is when that is another
// one; empty for this service's.
func (f *FactoryLogFeed) Host() string { return f.host }

// FollowFactoryLog starts a feed of Project key's Factory Log after line
// number after (0 for all held). An unknown Project is unknown_project.
func (c *Core) FollowFactoryLog(ctx context.Context, key string, after int) (*FactoryLogFeed, error) {
	if _, err := c.GetProject(ctx, key); err != nil {
		return nil, err
	}
	if host := c.factoryLogHost(key); host != "" {
		return &FactoryLogFeed{LogFeed: managedfactory.NewLog().Follow(key, 0), host: host}, nil
	}
	return &FactoryLogFeed{LogFeed: c.factoryLog.Follow(key, after)}, nil
}

// factoryLogHost is the host of the service running key's Managed Factory
// when that is another one, by its status row, which every service reads
// on its tick: empty when this service runs it, or none does.
func (c *Core) factoryLogHost(key string) string {
	run, live := c.factories.ManagedFactoryRun(key, c.now())
	if !live || run.Service == c.foundation.Service().ID {
		return ""
	}
	return run.ServiceHost
}
