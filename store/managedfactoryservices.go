package store

import (
	"cmp"
	"maps"
	"slices"
	"time"

	"github.com/tomoram/code-central/domain"
)

// The Managed Factory's side of the Services (Spec code-central-1368): the
// Factory Lease that lets one service on its Host run it, and the status
// row the service running it writes while it runs or waits to restart, so
// every service sharing the Store reads the same status. Stopped and Failed
// are on the Project's own record.

// ManagedFactoryRun is a running or restarting Managed Factory's status row.
type ManagedFactoryRun struct {
	Project string
	// Service and ServiceHost are the ID and host of the service running
	// it.
	Service, ServiceHost string
	// Started are the settings it last started with, its options and Path
	// among them, to tell when they differ from the Project's.
	Started domain.ManagedFactorySettings
	// Restarts is how many times it has restarted after a crash.
	Restarts int
	// LastLine is the last line it wrote.
	LastLine string
	// NextStart is when its next start is due while it waits to restart
	// after a crash, and zero while it runs.
	NextStart time.Time
	// Expires is when PruneManagedFactoryRuns deletes it.
	Expires time.Time
}

// Restarting is whether r crashed and waits for its next start.
func (r ManagedFactoryRun) Restarting() bool { return !r.NextStart.IsZero() }

// withOwnArgs is r with a Harness Args slice no caller's aliases.
func (r ManagedFactoryRun) withOwnArgs() ManagedFactoryRun {
	r.Started.HarnessArgs = slices.Clone(r.Started.HarnessArgs)
	return r
}

func byRunProject(a, b ManagedFactoryRun) int { return cmp.Compare(a.Project, b.Project) }

func (m *memoryServices) HoldFactoryLease(project, id, host string, now time.Time) (Lease, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	l, ok := m.factoryLeases[project]
	onHost := m.registrations[id].Host == host && host != ""
	if l.Holder == id || (onHost && (!ok || l.Lapsed(now))) {
		l = Lease{Project: project, Holder: id, Expires: now.Add(ServiceLife)}
		m.factoryLeases[project] = l
	}
	l.Project = project
	l.Host = m.registrations[l.Holder].Host
	return l, nil
}

func (m *memoryServices) PutManagedFactoryRun(r ManagedFactoryRun) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.runs[r.Project] = r.withOwnArgs()
	return nil
}

func (m *memoryServices) ManagedFactoryRuns() ([]ManagedFactoryRun, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := make([]ManagedFactoryRun, 0, len(m.runs))
	for _, r := range m.runs {
		out = append(out, r.withOwnArgs())
	}
	slices.SortFunc(out, byRunProject)
	return out, nil
}

func (m *memoryServices) DeleteManagedFactoryRun(project, service string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.runs[project].Service == service {
		delete(m.runs, project)
	}
	return nil
}

func (m *memoryServices) PruneManagedFactoryRuns(now time.Time) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	maps.DeleteFunc(m.runs, func(_ string, r ManagedFactoryRun) bool { return !now.Before(r.Expires) })
	return nil
}
