// The Factory Lease of each Project (Spec code-central-1368): held,
// renewed and lapsed as the Watcher Lease is, but only a service whose
// Registration names the Managed Factory's Host may take it, and its
// holder keeps renewing it while that Host changes under it.

package storetest

import (
	"testing"
	"time"

	"github.com/tomoram/code-central/store"
)

// holdFactoryLease is id holding project's Factory Lease at now, for a
// Managed Factory on host, as the Lease then is.
func holdFactoryLease(t *testing.T, s store.Store, project, id, host string, now time.Time) store.Lease {
	t.Helper()
	l, err := s.Services().HoldFactoryLease(project, id, host, now)
	if err != nil {
		t.Fatalf("%s holding %s's factory lease: %v", id, project, err)
	}
	return l
}

func runFactoryLease(t *testing.T, f Factory) {
	life := store.ServiceLife

	t.Run("a factory lease is held until it lapses, then another service on its host takes it", func(t *testing.T) {
		s := f.New(t)
		register(t, s, registration("a", "laptop", t0))
		register(t, s, registration("b", "laptop", t0))
		wantLease(t, holdFactoryLease(t, s, "acme", "a", "laptop", t0), "acme", "a", "laptop", t0.Add(life))
		wantLease(t, holdFactoryLease(t, s, "acme", "b", "laptop", t0.Add(store.ServiceRenewal)), "acme", "a", "laptop", t0.Add(life))
		renewed := t0.Add(2 * store.ServiceRenewal)
		wantLease(t, holdFactoryLease(t, s, "acme", "a", "laptop", renewed), "acme", "a", "laptop", renewed.Add(life))
		wantLease(t, holdFactoryLease(t, s, "acme", "b", "laptop", renewed.Add(life-time.Nanosecond)), "acme", "a", "laptop", renewed.Add(life))
		taken := renewed.Add(life)
		wantLease(t, holdFactoryLease(t, s, "acme", "b", "laptop", taken), "acme", "b", "laptop", taken.Add(life))
		wantLease(t, holdFactoryLease(t, s, "acme", "a", "laptop", taken.Add(time.Second)), "acme", "b", "laptop", taken.Add(life))
	})

	t.Run("a service on another host never takes the factory lease", func(t *testing.T) {
		s := f.New(t)
		register(t, s, registration("a", "laptop", t0))
		register(t, s, registration("d", "desktop", t0))
		wantLease(t, holdFactoryLease(t, s, "acme", "d", "laptop", t0), "acme", "", "", time.Time{})
		holdFactoryLease(t, s, "acme", "a", "laptop", t0)
		lapsed := t0.Add(life)
		wantLease(t, holdFactoryLease(t, s, "acme", "d", "laptop", lapsed), "acme", "a", "laptop", t0.Add(life))
	})

	t.Run("an unregistered service never takes the factory lease", func(t *testing.T) {
		s := f.New(t)
		wantLease(t, holdFactoryLease(t, s, "acme", "a", "laptop", t0), "acme", "", "", time.Time{})
	})

	t.Run("the holder keeps renewing its factory lease after the host changes, until it lets it lapse", func(t *testing.T) {
		s := f.New(t)
		register(t, s, registration("a", "laptop", t0))
		register(t, s, registration("d", "desktop", t0))
		holdFactoryLease(t, s, "acme", "a", "laptop", t0)
		renewed := t0.Add(store.ServiceRenewal)
		wantLease(t, holdFactoryLease(t, s, "acme", "a", "desktop", renewed), "acme", "a", "laptop", renewed.Add(life))
		wantLease(t, holdFactoryLease(t, s, "acme", "d", "desktop", renewed.Add(time.Second)), "acme", "a", "laptop", renewed.Add(life))
		taken := renewed.Add(life)
		wantLease(t, holdFactoryLease(t, s, "acme", "d", "desktop", taken), "acme", "d", "desktop", taken.Add(life))
	})

	t.Run("the factory lease and the watcher lease are apart", func(t *testing.T) {
		s := f.New(t)
		register(t, s, registration("a", "laptop", t0))
		register(t, s, registration("b", "laptop", t0))
		holdLease(t, s, "acme", "a", t0)
		wantLease(t, holdFactoryLease(t, s, "acme", "b", "laptop", t0), "acme", "b", "laptop", t0.Add(life))
		wantLease(t, holdFactoryLease(t, s, "other", "a", "laptop", t0), "other", "a", "laptop", t0.Add(life))
	})

	t.Run("a deregistered service lets go of its factory leases at once", func(t *testing.T) {
		s := f.New(t)
		register(t, s, registration("a", "laptop", t0))
		register(t, s, registration("b", "laptop", t0))
		holdFactoryLease(t, s, "acme", "a", "laptop", t0)
		if err := s.Services().Deregister("a"); err != nil {
			t.Fatal(err)
		}
		at := t0.Add(time.Second)
		wantLease(t, holdFactoryLease(t, s, "acme", "b", "laptop", at), "acme", "b", "laptop", at.Add(life))
	})

	if f.Second == nil && f.Reopen != nil {
		t.Run("reopened, a store one service holds alone forgets the factory leases before", func(t *testing.T) {
			s := f.New(t)
			register(t, s, registration("a", "laptop", t0))
			holdFactoryLease(t, s, "acme", "a", "laptop", t0)
			s = f.Reopen(t, s)
			register(t, s, registration("b", "laptop", t0))
			wantLease(t, holdFactoryLease(t, s, "acme", "b", "laptop", t0), "acme", "b", "laptop", t0.Add(life))
		})
	}

	if f.Second != nil {
		t.Run("a second service on the host sees the first's factory lease", func(t *testing.T) {
			a := f.New(t)
			b := f.Second(t, a)
			register(t, a, registration("a", "laptop", t0))
			register(t, b, registration("b", "laptop", t0))
			holdFactoryLease(t, a, "acme", "a", "laptop", t0)
			wantLease(t, holdFactoryLease(t, b, "acme", "b", "laptop", t0.Add(time.Second)), "acme", "a", "laptop", t0.Add(life))
		})
	}
}
