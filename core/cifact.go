package core

import (
	"context"
	"slices"

	"github.com/tomoram/code-central/store"
)

// A CI fact is one change to a Project's CI: a Pushed commit, a CI Runs
// report or a CI response (Spec code-central-1307). Recording one is one
// write: the record change, then a change notice to each Ticket whose
// view it changed without writing its record, then, for the kinds that
// can make an item Auto-fix ready, the Auto-fix sweep. It is a write,
// unlike ci.Facts, which is what a CI view reads.
type ciFact[R any] interface {
	// write makes the fact's checks and record change in w, returning its
	// result and the Tickets to tell. A Ticket the write puts gets its
	// notice from the notifying Store, so it isn't one of them.
	write(c *Core, w store.Writer, key string) (R, []int, error)
	sweeps() bool
}

// recordCIFact records f in the Project key: its write in one store
// update, then one ticket.changed per Ticket to tell, in ascending Ticket
// number, then the sweep when f sweeps. On a refusal it tells nobody.
func recordCIFact[R any](ctx context.Context, c *Core, key string, f ciFact[R]) (R, error) {
	var result R
	var tell []int
	err := c.store.Update(func(w store.Writer) error {
		var err error
		result, tell, err = f.write(c, w, key)
		return err
	})
	if err != nil {
		var none R
		return none, err
	}
	slices.Sort(tell)
	for _, n := range slices.Compact(tell) {
		c.foundation.PublishTicketChanged(key, n)
	}
	if f.sweeps() {
		if err := c.triggerAutoFixSweep(ctx, key); err != nil {
			var none R
			return none, err
		}
	}
	return result, nil
}

// triggerAutoFixSweep is the Auto-fix sweep for key, for what changes an
// Auto-fix item without recording a CI fact: Cancel handing a fix Ticket's
// failure back, and SetAutoFix acting on the items already waiting.
func (c *Core) triggerAutoFixSweep(ctx context.Context, key string) error {
	return c.sweepAutoFix(ctx, key)
}
