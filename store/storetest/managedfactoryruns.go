// The status row of each running or restarting Managed Factory (Spec
// code-central-1368), beside the Heartbeats on a Store's Services side, so
// every service sharing the Store reads the same status.

package storetest

import (
	"reflect"
	"testing"
	"time"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// startedWith are the settings a Managed Factory on laptop started with.
func startedWith() domain.ManagedFactorySettings {
	return domain.ManagedFactorySettings{Host: "laptop", Path: "/src/acme", AutoStart: true, Harness: domain.HarnessCopilot,
		Model: "opus", Effort: "high", BypassPermissions: true, NoChat: true, Poll: 45 * time.Second, Verbose: true,
		HarnessArgs: []string{"--add-dir", "/tmp/a b"}}
}

// managedFactoryRun is project's Managed Factory's status row, run by
// service a on laptop and running, expiring at expires.
func managedFactoryRun(project string, expires time.Time) store.ManagedFactoryRun {
	return store.ManagedFactoryRun{Project: project, Service: "a", ServiceHost: "laptop", Started: startedWith(),
		LastLine: "claimed acme-12", Expires: expires}
}

func putManagedFactoryRun(t *testing.T, s store.Store, r store.ManagedFactoryRun) {
	t.Helper()
	if err := s.Services().PutManagedFactoryRun(r); err != nil {
		t.Fatalf("put %s's managed factory run: %v", r.Project, err)
	}
}

// managedFactoryRuns is every status row s holds, in order.
func managedFactoryRuns(t *testing.T, s store.Store) []store.ManagedFactoryRun {
	t.Helper()
	rs, err := s.Services().ManagedFactoryRuns()
	if err != nil {
		t.Fatalf("managed factory runs: %v", err)
	}
	return rs
}

// wantManagedFactoryRuns fails t unless s holds the rows want, in order.
func wantManagedFactoryRuns(t *testing.T, s store.Store, want ...store.ManagedFactoryRun) {
	t.Helper()
	got := managedFactoryRuns(t, s)
	if len(got) != len(want) {
		t.Fatalf("managed factory runs = %+v, want %+v", got, want)
	}
	for i := range want {
		if !sameManagedFactoryRun(got[i], want[i]) {
			t.Fatalf("managed factory run %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func sameManagedFactoryRun(a, b store.ManagedFactoryRun) bool {
	return a.Project == b.Project && a.Service == b.Service && a.ServiceHost == b.ServiceHost &&
		reflect.DeepEqual(a.Started, b.Started) && a.Restarts == b.Restarts && a.LastLine == b.LastLine &&
		a.NextStart.Equal(b.NextStart) && a.Expires.Equal(b.Expires)
}

func runManagedFactoryRuns(t *testing.T, f Factory) {
	day := 24 * time.Hour

	t.Run("a managed factory's status row reads back whole, and the next replaces it", func(t *testing.T) {
		s := f.New(t)
		wantManagedFactoryRuns(t, s)
		running := managedFactoryRun("acme", t0.Add(day))
		putManagedFactoryRun(t, s, running)
		wantManagedFactoryRuns(t, s, running)
		if running := managedFactoryRuns(t, s)[0]; running.Restarting() {
			t.Fatalf("a run with no next start is restarting: %+v", running)
		}

		restarting := managedFactoryRun("acme", t0.Add(2*day))
		restarting.Restarts, restarting.LastLine, restarting.NextStart = 3, "panic: boom", t0.Add(time.Minute)
		restarting.Started.HarnessArgs = nil
		putManagedFactoryRun(t, s, restarting)
		wantManagedFactoryRuns(t, s, restarting)
		if got := managedFactoryRuns(t, s)[0]; !got.Restarting() {
			t.Fatalf("a run with a next start isn't restarting: %+v", got)
		}
	})

	t.Run("managed factory status rows are one per project, in project order", func(t *testing.T) {
		s := f.New(t)
		other, acme := managedFactoryRun("other", t0), managedFactoryRun("acme", t0)
		putManagedFactoryRun(t, s, other)
		putManagedFactoryRun(t, s, acme)
		wantManagedFactoryRuns(t, s, acme, other)
	})

	t.Run("a managed factory's status row is deleted only by the service running it", func(t *testing.T) {
		s := f.New(t)
		acme, other := managedFactoryRun("acme", t0), managedFactoryRun("other", t0)
		putManagedFactoryRun(t, s, acme)
		putManagedFactoryRun(t, s, other)
		if err := s.Services().DeleteManagedFactoryRun("acme", "b"); err != nil {
			t.Fatalf("delete as another service: %v", err)
		}
		wantManagedFactoryRuns(t, s, acme, other)
		if err := s.Services().DeleteManagedFactoryRun("acme", "a"); err != nil {
			t.Fatalf("delete: %v", err)
		}
		wantManagedFactoryRuns(t, s, other)
	})

	t.Run("pruning managed factory status rows deletes those whose expiry has passed", func(t *testing.T) {
		s := f.New(t)
		early, late := managedFactoryRun("acme", t0), managedFactoryRun("other", t0.Add(time.Nanosecond))
		putManagedFactoryRun(t, s, early)
		putManagedFactoryRun(t, s, late)
		for range 2 {
			if err := s.Services().PruneManagedFactoryRuns(t0); err != nil {
				t.Fatalf("prune: %v", err)
			}
			wantManagedFactoryRuns(t, s, late)
		}
	})

	t.Run("a managed factory's status row is the store's own copy", func(t *testing.T) {
		s := f.New(t)
		r := managedFactoryRun("acme", t0)
		putManagedFactoryRun(t, s, r)
		r.Started.HarnessArgs[0] = "changed"
		managedFactoryRuns(t, s)[0].Started.HarnessArgs[0] = "changed"
		wantManagedFactoryRuns(t, s, managedFactoryRun("acme", t0))
	})

	if f.Second == nil && f.Reopen != nil {
		t.Run("reopened, a store one service holds alone forgets the managed factory status rows before", func(t *testing.T) {
			s := f.New(t)
			putManagedFactoryRun(t, s, managedFactoryRun("acme", t0.Add(day)))
			s = f.Reopen(t, s)
			wantManagedFactoryRuns(t, s)
		})
	}

	if f.Second != nil {
		t.Run("a second service reads the first's managed factory status row", func(t *testing.T) {
			a := f.New(t)
			b := f.Second(t, a)
			r := managedFactoryRun("acme", t0.Add(day))
			putManagedFactoryRun(t, a, r)
			wantManagedFactoryRuns(t, b, r)
		})
	}
}
