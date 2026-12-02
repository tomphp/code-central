// The service's supervision of the Managed Factories, as a test runs it.

package factorytest

import (
	"context"
	"strings"
	"time"

	"github.com/tomoram/code-central/codecentraltest"
	"github.com/tomoram/code-central/managedfactory"
	"github.com/tomoram/code-central/watchers"
)

// Supervising is the service's supervision of srv's Managed Factories,
// each run as a fake the harness installed, until the test ends or Stop.
type Supervising struct {
	h      *Harness
	srv    *codecentraltest.Server
	cancel context.CancelFunc
	// Log is the service's log.
	Log *codecentraltest.SyncBuffer
	// Logs is the Factory Log.
	Logs *managedfactory.Log
	// Done closes once every Managed Factory has stopped.
	Done chan struct{}
}

// Supervise starts supervising srv's Managed Factories as cfg has it,
// with srv's Core, Clock and URL, the fakes' environment and a log of its
// own where cfg leaves them unset.
func (h *Harness) Supervise(srv *codecentraltest.Server, cfg managedfactory.Supervision) *Supervising {
	h.t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	s := &Supervising{h: h, srv: srv, cancel: cancel, Log: &codecentraltest.SyncBuffer{}, Logs: managedfactory.NewLog(), Done: make(chan struct{})}
	if cfg.Projects == nil {
		cfg.Projects = srv.Core
	}
	if cfg.Clock == nil {
		cfg.Clock = srv.Clock
	}
	if cfg.Environ == nil {
		cfg.Environ = append(h.Environ(), "CODE_CENTRAL_URL="+srv.URL)
	}
	cfg.Log, cfg.Logs = s.Log, s.Logs
	go func() {
		defer close(s.Done)
		managedfactory.Supervise(ctx, cfg)
	}()
	h.t.Cleanup(s.Stop)
	return s
}

// stopTimeout bounds Stop's wait for every Managed Factory to exit, and
// stopStep is how much of the stop limit passes on srv's clock each
// stopPace of real time: a fake that exits on stop gets half a second to.
const (
	stopTimeout = time.Minute
	stopStep    = watchers.StopLimit / 10
	stopPace    = 50 * time.Millisecond
)

// Stop stops the supervision and returns once every Managed Factory has
// stopped. It keeps moving srv's clock towards the stop limit meanwhile,
// so one that doesn't exit when its stdin closes is killed.
func (s *Supervising) Stop() {
	s.cancel()
	timeout := time.After(stopTimeout)
	for {
		select {
		case <-s.Done:
			return
		case <-timeout:
			s.h.t.Fatalf("the supervision didn't stop; the service's log:\n%s", s.Log)
		case <-time.After(stopPace):
			s.srv.Clock.Advance(stopStep)
		}
	}
}

// Logged waits for the service's log to say line n times.
func (s *Supervising) Logged(line string, n int) {
	s.h.t.Helper()
	codecentraltest.Eventually(s.h.t, func() bool { return strings.Count(s.Log.String(), line) >= n },
		"the service's log said %q fewer than %d times:\n%s", line, n, s.Log)
}
