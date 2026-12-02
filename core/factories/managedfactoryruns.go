package factories

import (
	"maps"
	"reflect"
	"slices"
	"sync"
	"time"

	"github.com/tomoram/code-central/store"
)

// The Managed Factory's status rows (Spec code-central-1368), read from the
// Store on each Factory Status tick like the Heartbeats, so every service
// sharing the Store shows the same status within one tick.

// managedFactoryRuns holds each Project's status row as last read.
type managedFactoryRuns struct {
	mu  sync.Mutex
	all map[string]store.ManagedFactoryRun
}

// ManagedFactoryRun is the Project key's status row as of the last tick,
// unless it has since expired.
func (c *Factories) ManagedFactoryRun(key string, now time.Time) (store.ManagedFactoryRun, bool) {
	rs := c.managedFactoryRuns
	rs.mu.Lock()
	defer rs.mu.Unlock()
	r, ok := rs.all[key]
	return r, ok && now.Before(r.Expires)
}

// RefreshManagedFactoryRuns reads the status rows now, as a Factory Status
// tick does, and returns the Projects whose row changed.
func (c *Factories) RefreshManagedFactoryRuns() []string {
	return c.refreshManagedFactoryRuns(c.f.Clock.Now())
}

// refreshManagedFactoryRuns prunes the expired status rows from the Store
// and reads the rest into memory, returning the Projects whose row
// changed. What it can't read is logged, and memory stands.
func (c *Factories) refreshManagedFactoryRuns(now time.Time) []string {
	services := c.f.Store.Services()
	if err := services.PruneManagedFactoryRuns(now); err != nil {
		c.f.Logf("cannot prune the Managed Factory status rows: %v", err)
	}
	rows, err := services.ManagedFactoryRuns()
	if err != nil {
		c.f.Logf("cannot read the Managed Factory status rows: %v", err)
		return nil
	}
	read := make(map[string]store.ManagedFactoryRun, len(rows))
	for _, r := range rows {
		read[r.Project] = r
	}
	rs := c.managedFactoryRuns
	rs.mu.Lock()
	defer rs.mu.Unlock()
	either := maps.Clone(rs.all)
	maps.Copy(either, read)
	var changed []string
	for _, key := range slices.Sorted(maps.Keys(either)) {
		if !sameRun(rs.all[key], read[key]) {
			changed = append(changed, key)
		}
	}
	rs.all = read
	return changed
}

// sameRun says whether a and b show the human the same status: they differ
// only in when they expire.
func sameRun(a, b store.ManagedFactoryRun) bool {
	a.Expires, b.Expires = time.Time{}, time.Time{}
	return reflect.DeepEqual(a, b)
}
