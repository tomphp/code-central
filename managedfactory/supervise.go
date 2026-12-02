// Package managedfactory is the service's supervision of the Managed
// Factories (Spec code-central-1368), alongside the Watchers' (watchers):
// it runs code-central-factory for each Project whose Managed Factory is
// on this host and should run, restarts one that crashes with the
// Watchers' backoff, marks one that exits for the human Failed, sends a
// Stop mark's control, stops them all when the service stops, and keeps
// the Factory Log.
package managedfactory

import (
	"context"
	"fmt"
	"io"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/events"
)

// Projects is what the supervision reads and reports on Code Central;
// *core.Core is one.
type Projects interface {
	// ManagedFactories is every Project's Managed Factory, with whether
	// it should run now.
	ManagedFactories(ctx context.Context) []api.SupervisedFactory
	// HoldFactoryLease renews project's Factory Lease for this service,
	// or takes it if it is free, and reports whether this service holds
	// it; an error is for the log.
	HoldFactoryLease(ctx context.Context, project string) (bool, error)
	// FailManagedFactory marks project's Managed Factory Failed with
	// reason: it exited for the human, or couldn't start.
	FailManagedFactory(ctx context.Context, project, reason string)
	// ReportManagedFactoryRun writes project's status row, as this
	// service's.
	ReportManagedFactoryRun(ctx context.Context, project string, run api.ManagedFactoryRunReport)
	// ClearManagedFactoryRun deletes project's status row once its Managed
	// Factory has stopped or failed.
	ClearManagedFactoryRun(ctx context.Context, project string)
	// Events carries project.changed, on which the Managed Factories are
	// started and stopped.
	Events() *events.Bus
}

// Supervision wires the service's supervision of the Managed Factories.
type Supervision struct {
	Projects Projects
	// Program is code-central-factory, beside the service's own
	// executable.
	Program string
	// Host is this service's host: it runs the Managed Factories set to
	// run there.
	Host string
	// Environ is the Factories' environment: the service's, with
	// CODE_CENTRAL_URL naming the service.
	Environ []string
	Clock   clock.Clock
	// Tick, when set, checks which Managed Factories should run on each
	// tick too, in case a project.changed was missed.
	Tick <-chan time.Time
	// LeaseTick, when set, runs a Project's Managed Factory only while
	// this service holds its Factory Lease, renewed on each tick, every
	// store.ServiceRenewal, when the status rows are renewed too. Unset,
	// every Managed Factory on Host runs here.
	LeaseTick <-chan time.Time
	// Log is the service's log: it receives each start, control, exit
	// and restart, and what the Factories write, prefixed with their
	// Project.
	Log io.Writer
	// Logs is the Factory Log; nil keeps one the supervision alone reads.
	Logs *Log
}

// Supervise runs the Managed Factory of each Project that should run on
// Host, starting and stopping them as that changes, until ctx ends; then
// it stops every one and returns once they have exited.
func Supervise(ctx context.Context, cfg Supervision) {
	if cfg.Logs == nil {
		cfg.Logs = NewLog()
	}
	notices, stop := cfg.Projects.Events().Subscribe()
	defer stop()
	running := map[string]*runner{}
	// held is whether this service holds each Project's Factory Lease, as
	// renewed since the last LeaseTick.
	held := map[string]bool{}
	// exits wakes the loop when a Managed Factory has stopped or failed.
	exits := make(chan struct{}, 1)
	defer func() {
		for _, r := range running {
			<-r.done
		}
	}()
	for {
		for key, r := range running {
			select {
			case <-r.done:
				delete(running, key)
			default:
			}
		}
		seen := map[string]bool{}
		for _, m := range cfg.Projects.ManagedFactories(ctx) {
			seen[m.Project] = true
			want := m.ShouldRun && m.Settings.Host == cfg.Host && cfg.holds(ctx, held, m.Project)
			if r := running[m.Project]; r != nil {
				r.update(m.Stop, want)
			} else if want {
				running[m.Project] = cfg.start(ctx, m, exits)
			}
		}
		for key, r := range running {
			if !seen[key] {
				r.update(nil, false)
			}
		}
	wait:
		for {
			select {
			case <-ctx.Done():
				return
			case <-cfg.Tick:
				break wait
			case <-cfg.LeaseTick:
				clear(held)
				for _, r := range running {
					r.renew()
				}
				break wait
			case <-exits:
				break wait
			case e := <-notices:
				if e.Type == events.ProjectChanged {
					break wait
				}
			}
		}
	}
}

// holds reports whether this service holds project's Factory Lease, or
// runs every Managed Factory on Host, with no LeaseTick: the Lease is
// renewed once between ticks, and held records it.
func (cfg Supervision) holds(ctx context.Context, held map[string]bool, project string) bool {
	if cfg.LeaseTick == nil {
		return true
	}
	h, ok := held[project]
	if !ok {
		var err error
		if h, err = cfg.Projects.HoldFactoryLease(ctx, project); err != nil {
			cfg.say(project, "cannot renew %s's Factory Lease: %v", project, err)
		}
		held[project] = h
	}
	return h
}

// say logs one of the service's own lines about project's Managed
// Factory, to the Factory Log and the service's log alike.
func (cfg Supervision) say(project, format string, args ...any) {
	line := "code-central serve: " + fmt.Sprintf(format, args...)
	cfg.Logs.Append(project, line)
	if cfg.Log != nil {
		fmt.Fprintln(cfg.Log, line)
	}
}

// wrote logs a line project's Managed Factory wrote: as it is to the
// Factory Log, and prefixed with the Project to the service's log.
func (cfg Supervision) wrote(project, line string) {
	cfg.Logs.Append(project, line)
	if cfg.Log != nil {
		fmt.Fprintf(cfg.Log, "%s: %s\n", project, line)
	}
}
