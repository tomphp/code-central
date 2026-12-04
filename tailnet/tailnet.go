// Package tailnet owns everything about Tailscale: it follows tailscaled
// and offers the Tailnet State, which says whether the phone can reach
// the service through `tailscale serve` and, if so, at which Tailnet
// Address and for which Tailnet Login. Only its adapter, package
// tailscaled, imports tailscale.com, and core never imports either.
package tailnet

import (
	"context"
	"fmt"
	"io"
	"sync"
	"time"
)

// Config is what Start follows tailscaled with.
type Config struct {
	Client Client
	// Port is the service's loopback port, which the Serve config must
	// proxy to.
	Port int
	// Log gets the State's line on each change; nil discards it.
	Log io.Writer
	// Recheck ticks to look again, as the bus says nothing when the
	// Serve config changes.
	Recheck <-chan time.Time
	// Backoff is how long to wait before the failures'th retry to reach
	// tailscaled; nil for DefaultBackoff.
	Backoff func(failures int) time.Duration
}

// Tailnet is the module once started: its current State, kept in step
// with tailscaled until Start's context ends.
type Tailnet struct {
	cfg     Config
	mu      sync.Mutex
	state   State
	changed chan struct{}
}

// Start follows tailscaled until ctx ends. Its State is the zero State
// until the first look.
func Start(ctx context.Context, cfg Config) *Tailnet {
	if cfg.Log == nil {
		cfg.Log = io.Discard
	}
	if cfg.Backoff == nil {
		cfg.Backoff = DefaultBackoff
	}
	t := &Tailnet{cfg: cfg, changed: make(chan struct{})}
	go t.run(ctx)
	return t
}

// DefaultBackoff doubles from a second up to half a minute.
func DefaultBackoff(failures int) time.Duration {
	return min(time.Second<<min(failures-1, 5), 30*time.Second)
}

// State is the current Tailnet State.
func (t *Tailnet) State() State {
	s, _ := t.Watch()
	return s
}

// Watch is the current Tailnet State and a channel closed when it next
// changes.
func (t *Tailnet) Watch() (State, <-chan struct{}) {
	t.mu.Lock()
	defer t.mu.Unlock()
	return t.state, t.changed
}

// set makes s the State, notifying and logging only a change.
func (t *Tailnet) set(s State) {
	t.mu.Lock()
	defer t.mu.Unlock()
	if s == t.state {
		return
	}
	t.state = s
	close(t.changed)
	t.changed = make(chan struct{})
	fmt.Fprintln(t.cfg.Log, s)
}

// run reconnects to the bus whenever it drops, backing off further each
// time it drops before saying anything.
func (t *Tailnet) run(ctx context.Context) {
	failures := 0
	for {
		if t.watch(ctx) {
			failures = 0
		}
		if ctx.Err() != nil {
			return
		}
		t.set(State{Reason: NotRunning})
		failures++
		select {
		case <-ctx.Done():
			return
		case <-time.After(t.cfg.Backoff(failures)):
		}
	}
}

// watch follows one connection to the bus and says whether the bus said
// anything before it dropped.
func (t *Tailnet) watch(ctx context.Context) bool {
	bus, err := t.cfg.Client.WatchBus(ctx)
	if err != nil {
		return false
	}
	defer bus.Close()
	return t.follow(ctx, bus)
}

// follow looks again at each notification and each recheck, until the
// bus drops or ctx ends, and says whether it heard a notification.
func (t *Tailnet) follow(ctx context.Context, bus Bus) (heard bool) {
	done := make(chan struct{})
	defer close(done)
	notes := make(chan error)
	go func() {
		for {
			err := bus.Next()
			select {
			case notes <- err:
			case <-done:
				return
			}
			if err != nil {
				return
			}
		}
	}()
	for {
		t.set(stateOf(ctx, t.cfg.Client, t.cfg.Port))
		select {
		case <-ctx.Done():
			return heard
		case err := <-notes:
			if err != nil {
				return heard
			}
			heard = true
		case <-t.cfg.Recheck:
		}
	}
}
