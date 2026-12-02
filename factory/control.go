// The Factory's stops: a drain or a force stop, by a signal or, for a
// Managed Factory, by a control line on stdin (ADR 0083).

package factory

import (
	"bufio"
	"context"
	"io"
	"os"
	"strings"

	"github.com/tomoram/code-central/api"
)

// watchSignals turns the stop signals into a drain or a force stop. The
// first Ctrl-C drains; a second Ctrl-C, SIGTERM or SIGHUP force-stops.
func (f *factory) watchSignals(ctx context.Context, s *stint) {
	defer s.stop()
	for {
		s.rest(SignalWait)
		select {
		case <-ctx.Done():
			return
		case sig := <-f.e.Signals:
			s.busy("taking the signal ", sig.String())
			if sig == os.Interrupt && !f.draining() {
				f.startDraining("Ctrl-C again")
				continue
			}
			f.forceStop(sig.String())
			return
		}
	}
}

// readControls turns the lines on a Managed Factory's stdin into a drain
// or a force stop: drain drains, and stop, or stdin closing, force-stops.
func (f *factory) readControls(ctx context.Context, stdin io.Reader, s *stint) {
	defer s.stop()
	lines := bufio.NewScanner(stdin)
	for {
		s.rest(ControlWait)
		if !lines.Scan() {
			s.busy("taking the end of stdin")
			if ctx.Err() == nil {
				f.forceStop("stdin closing")
			}
			return
		}
		control := strings.TrimSpace(lines.Text())
		s.busy("taking the control ", control)
		switch control {
		case "":
		case "drain":
			f.startDraining("Force stop")
		case "stop":
			f.forceStop("the stop control")
			return
		default:
			f.printf("ignoring the control %q: want drain or stop", control)
		}
	}
}

// startDraining drains the Factory, unless it is draining already:
// nothing more is claimed, resumed or landed, and it exits once its
// running turns end. stopSooner says how to stop the turns instead.
func (f *factory) startDraining(stopSooner string) {
	first := false
	f.drainOnce.Do(func() {
		first = true
		f.printf("draining: no more claiming, resuming or landing; %s to stop the running turns (Claims are kept)", stopSooner)
		f.drainWork.give(f.work.busy("starting to drain"))
		close(f.drainCh)
	})
	if first {
		f.heartbeat(api.HeartbeatDraining, f.drainNote())
	}
}

// forceStop stops the running turns and exits, keeping every Claim. by
// names what stopped it: a signal, the stop control or stdin closing.
func (f *factory) forceStop(by string) {
	f.stopMu.Lock()
	if f.stoppedBy == "" {
		f.stoppedBy = by
	}
	f.stopMu.Unlock()
	f.printf("stopping on %s: stopping the running turns (Claims are kept)", by)
	f.halt()
}

// draining reports whether a drain has come.
func (f *factory) draining() bool {
	select {
	case <-f.drainCh:
		return true
	default:
		return false
	}
}
