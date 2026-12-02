// The restart backoff the Watchers and the Managed Factories share: a
// crashed child is restarted after FirstBackoff, doubling after each crash
// to at most MaxBackoff, and back to FirstBackoff once one has run for
// ResetAfter.
package watchers

import (
	"time"

	"github.com/tomoram/code-central/api"
)

const (
	FirstBackoff = time.Second
	MaxBackoff   = 5 * time.Minute
	ResetAfter   = api.WatcherSteadyAfter
)

// Backoff is one supervised child's crash streak: how long to wait before
// each restart, and how many restarts the streak has had. The zero value
// is a child that hasn't crashed.
type Backoff struct {
	wait     time.Duration
	restarts int
}

// Crashed records a crash after a run of ran, and returns how long to
// wait before restarting and how many restarts the streak has had, this
// one included. A run of ResetAfter or more ends the streak first.
func (b *Backoff) Crashed(ran time.Duration) (wait time.Duration, restarts int) {
	if b.wait == 0 || ran >= ResetAfter {
		b.wait, b.restarts = FirstBackoff, 0
	} else {
		b.wait = min(2*b.wait, MaxBackoff)
	}
	b.restarts++
	return b.wait, b.restarts
}

// AtCeiling reports whether the streak's last wait was MaxBackoff.
func (b *Backoff) AtCeiling() bool { return b.wait == MaxBackoff }
