// Package tailnettest has a fake tailscaled for the tests of the tailnet
// module and of the service that follows it.
package tailnettest

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/tomoram/code-central/tailnet"
)

// ErrNotRunning is what a stopped Fake answers with.
var ErrNotRunning = errors.New("tailscaled is not running")

// Fake is tailscaled as the tailnet module sees it: its status and Serve
// config, and a bus that Stop drops and Start lets the module reconnect
// to. Recheck is the channel to give the module as its Config.Recheck.
type Fake struct {
	Recheck chan time.Time

	mu      sync.Mutex
	running bool
	status  tailnet.Status
	serve   tailnet.ServeConfig
	bus     *bus
}

// New is a running Fake with no node status and no Serve config.
func New() *Fake { return &Fake{running: true, Recheck: make(chan time.Time)} }

// Served is a running node at address, owned by login, whose Serve config
// proxies HTTPS on address to target.
func Served(address, login, target string) (tailnet.Status, tailnet.ServeConfig) {
	return tailnet.Status{BackendState: "Running", DNSName: address + ".", OwnerLogin: login},
		ServeTo(address, target)
}

// ServeTo is a Serve config proxying HTTPS on host's port 443 to target.
func ServeTo(host, target string) tailnet.ServeConfig {
	return tailnet.ServeConfig{
		HTTPS: map[uint16]bool{443: true},
		Web:   map[string]map[string]string{host + ":443": {"/": target}},
	}
}

// Set is what tailscaled reports from now on.
func (f *Fake) Set(s tailnet.Status, sc tailnet.ServeConfig) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status, f.serve = s, sc
}

// Stop stops tailscaled, dropping its bus.
func (f *Fake) Stop() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = false
	if f.bus != nil {
		close(f.bus.dropped)
		f.bus = nil
	}
}

// Start starts tailscaled again.
func (f *Fake) Start() {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = true
}

// Notify sends one notification on the bus, once the module reads it.
func (f *Fake) Notify() {
	f.mu.Lock()
	b := f.bus
	f.mu.Unlock()
	b.notes <- struct{}{}
}

func (f *Fake) Status(context.Context) (tailnet.Status, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.running {
		return tailnet.Status{}, ErrNotRunning
	}
	return f.status, nil
}

func (f *Fake) ServeConfig(context.Context) (tailnet.ServeConfig, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.running {
		return tailnet.ServeConfig{}, ErrNotRunning
	}
	return f.serve, nil
}

func (f *Fake) WatchBus(ctx context.Context) (tailnet.Bus, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if !f.running {
		return nil, ErrNotRunning
	}
	f.bus = &bus{ctx: ctx, notes: make(chan struct{}), dropped: make(chan struct{}), closed: make(chan struct{})}
	return f.bus, nil
}

type bus struct {
	ctx       context.Context
	notes     chan struct{}
	dropped   chan struct{}
	closed    chan struct{}
	closeOnce sync.Once
}

func (b *bus) Next() error {
	select {
	case <-b.notes:
		return nil
	case <-b.dropped:
		return ErrNotRunning
	case <-b.closed:
		return errors.New("closed")
	case <-b.ctx.Done():
		return b.ctx.Err()
	}
}

func (b *bus) Close() error {
	b.closeOnce.Do(func() { close(b.closed) })
	return nil
}
