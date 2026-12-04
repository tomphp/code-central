package tailnet_test

import (
	"bytes"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/tomoram/code-central/tailnet"
)

var errNotRunning = errors.New("tailscaled is not running")

// fake is tailscaled as the module sees it: its status and Serve config,
// and a bus that stop drops and start lets the module reconnect to.
type fake struct {
	mu      sync.Mutex
	running bool
	status  tailnet.Status
	serve   tailnet.ServeConfig
	bus     *fakeBus
	recheck chan time.Time
}

func newFake() *fake { return &fake{running: true, recheck: make(chan time.Time)} }

func (f *fake) set(s tailnet.Status, sc tailnet.ServeConfig) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.serve = s, sc
}

func (f *fake) stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = false
	if f.bus != nil {
		close(f.bus.dropped)
		f.bus = nil
	}
}

func (f *fake) start() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = true
}

// notify sends one notification on the bus, once the module reads it.
func (f *fake) notify() {
	f.mu.Lock()
	b := f.bus
	f.mu.Unlock()
	b.notes <- struct{}{}
}

func (f *fake) Status(context.Context) (tailnet.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.running {
		return tailnet.Status{}, errNotRunning
	}
	return f.status, nil
}

func (f *fake) ServeConfig(context.Context) (tailnet.ServeConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.running {
		return tailnet.ServeConfig{}, errNotRunning
	}
	return f.serve, nil
}

func (f *fake) WatchBus(ctx context.Context) (tailnet.Bus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.running {
		return nil, errNotRunning
	}
	f.bus = &fakeBus{ctx: ctx, notes: make(chan struct{}), dropped: make(chan struct{}), closed: make(chan struct{})}
	return f.bus, nil
}

type fakeBus struct {
	ctx       context.Context
	notes     chan struct{}
	dropped   chan struct{}
	closed    chan struct{}
	closeOnce sync.Once
}

func (b *fakeBus) Next() error {
	select {
	case <-b.notes:
		return nil
	case <-b.dropped:
		return errNotRunning
	case <-b.closed:
		return errors.New("closed")
	case <-b.ctx.Done():
		return b.ctx.Err()
	}
}

func (b *fakeBus) Close() error {
	b.closeOnce.Do(func() { close(b.closed) })
	return nil
}

type lockedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *lockedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *lockedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
