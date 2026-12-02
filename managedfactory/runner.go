// One Project's Managed Factory as the service runs it: started while it
// should run, sent the human's controls, restarted after a crash with the
// backoff, and Failed when it exits for the human.
package managedfactory

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/watchers"
)

// runner is one Project's Managed Factory, run and restarted after each
// crash until it stops, fails, or the service stops.
type runner struct {
	cfg      Supervision
	project  string
	settings domain.ManagedFactorySettings
	exits    chan<- struct{}
	// done closes once the runner has ended.
	done chan struct{}
	// changed wakes the runner to look at what follows.
	changed chan struct{}
	mu      sync.Mutex
	// want is whether the Managed Factory should run, and stop the
	// human's Stop mark, when set.
	want bool
	stop *domain.StopMark
	// renewing is whether the status row is due its renewal.
	renewing bool
}

// start runs m's Managed Factory, signalling exits once it has ended.
func (cfg Supervision) start(ctx context.Context, m api.SupervisedFactory, exits chan<- struct{}) *runner {
	r := &runner{cfg: cfg, project: m.Project, settings: m.Settings, exits: exits,
		done: make(chan struct{}), changed: make(chan struct{}, 1), want: true, stop: m.Stop}
	go r.run(ctx)
	return r
}

// update tells the runner whether its Managed Factory should run, and
// the Stop mark when the human set one.
func (r *runner) update(stop *domain.StopMark, want bool) {
	r.mu.Lock()
	r.want, r.stop = want, stop
	r.mu.Unlock()
	r.wake()
}

// renew has the runner write its status row again.
func (r *runner) renew() {
	r.mu.Lock()
	r.renewing = true
	r.mu.Unlock()
	r.wake()
}

// wake has run look at the runner's state again, once; a wake while one
// is pending is enough.
func (r *runner) wake() {
	select {
	case r.changed <- struct{}{}:
	default:
	}
}

// state is what the runner looks at when woken: whether its Managed
// Factory should run, the control to send if not, and whether the status
// row is due its renewal.
func (r *runner) state() (want bool, control string, renew bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	control = "drain"
	if r.stop != nil && r.stop.Kind == domain.StopForce {
		control = "stop"
	}
	renew, r.renewing = r.renewing, false
	return r.want, control, renew
}

// run runs the Managed Factory until it stops or fails, restarting it
// after each crash with the backoff, and clears its status row on the way
// out; ctx ending is the service stopping.
func (r *runner) run(ctx context.Context) {
	defer func() {
		select {
		case r.exits <- struct{}{}:
		default:
		}
	}()
	defer close(r.done)
	defer r.cfg.Projects.ClearManagedFactoryRun(ctx, r.project)
	var backoff watchers.Backoff
	restarts := 0
	for {
		started := r.cfg.Clock.Now()
		end := r.runOnce(ctx, api.ManagedFactoryRunReport{Started: r.settings, Restarts: restarts, Ceiling: backoff.AtCeiling()})
		switch end.kind {
		case failed:
			r.cfg.say(r.project, "the Managed Factory for %s failed: %s", r.project, end.reason)
			r.cfg.Projects.FailManagedFactory(ctx, r.project, end.reason)
			return
		case stopped:
			r.cfg.say(r.project, "stopped the Managed Factory for %s", r.project)
			return
		}
		var wait time.Duration
		wait, restarts = backoff.Crashed(r.cfg.Clock.Now().Sub(started))
		due := r.cfg.Clock.After(wait)
		r.cfg.say(r.project, "the Managed Factory for %s crashed; restarting it in %v (restart %d)", r.project, wait, restarts)
		row := api.ManagedFactoryRunReport{Started: r.settings, Restarts: restarts, LastLine: end.lastLine,
			NextStart: r.cfg.Clock.Now().Add(wait), Ceiling: backoff.AtCeiling()}
		if !r.await(ctx, due, row) {
			r.cfg.say(r.project, "cancelled the Managed Factory for %s's restart", r.project)
			return
		}
	}
}

// await waits for the restart to be due, keeping row renewed meanwhile,
// and reports whether to restart: not once the Managed Factory shouldn't
// run or the service is stopping.
func (r *runner) await(ctx context.Context, due <-chan time.Time, row api.ManagedFactoryRunReport) bool {
	r.cfg.Projects.ReportManagedFactoryRun(ctx, r.project, row)
	for {
		select {
		case <-ctx.Done():
			return false
		case <-due:
			return true
		case <-r.changed:
			want, _, renew := r.state()
			if !want {
				return false
			}
			if renew {
				r.cfg.Projects.ReportManagedFactoryRun(ctx, r.project, row)
			}
		}
	}
}

// endKind is how one run of the Managed Factory ended.
type endKind int

const (
	// crashed is any exit the service didn't ask for, exit 0 included.
	crashed endKind = iota
	// failed is an exit for the human: ExitHumanNeeded, or no start at
	// all.
	failed
	// stopped is an exit after a control was sent, or on the service
	// stopping.
	stopped
)

// ending is how one run ended, with the reason of a failure and the last
// line written to stderr.
type ending struct {
	kind     endKind
	reason   string
	lastLine string
}

// runOnce runs the Managed Factory once, with row as its status row, until
// it exits or the service stops, sending it a control once it shouldn't
// run.
func (r *runner) runOnce(ctx context.Context, row api.ManagedFactoryRunReport) ending {
	cmd := r.cfg.command(r.project, r.settings)
	out := r.cfg.output(r.project)
	cmd.Stdout, cmd.Stderr = &out.stdout, &out.stderr
	child, err := watchers.StartChild(cmd)
	if err != nil {
		return ending{kind: failed, reason: "cannot start the Factory: " + err.Error()}
	}
	r.cfg.say(r.project, "started the Managed Factory for %s (pid %d): %s", r.project, child.Pid(), commandLine(cmd))
	r.cfg.Projects.ReportManagedFactoryRun(ctx, r.project, row)
	sent := map[string]bool{}
	for {
		select {
		case <-child.Done():
			out.flush()
			r.cfg.say(r.project, "the Managed Factory for %s %s", r.project, exited(child))
			switch {
			case len(sent) > 0:
				return ending{kind: stopped}
			case child.ExitCode() == api.ExitHumanNeeded:
				return ending{kind: failed, reason: out.failure()}
			default:
				return ending{kind: crashed, lastLine: out.lastLine()}
			}
		case <-ctx.Done():
			r.control(child, "stop", sent)
			child.Stop(r.cfg.Clock)
			out.flush()
			r.cfg.say(r.project, "the Managed Factory for %s %s", r.project, exited(child))
			return ending{kind: stopped}
		case <-r.changed:
			want, control, renew := r.state()
			if renew {
				r.cfg.Projects.ReportManagedFactoryRun(ctx, r.project, row)
			}
			if !want {
				r.control(child, control, sent)
			}
		}
	}
}

// control sends control to the Managed Factory's stdin once; a drain
// after a stop is nothing more.
func (r *runner) control(child *watchers.Child, control string, sent map[string]bool) {
	if sent[control] || sent["stop"] {
		return
	}
	sent[control] = true
	if err := child.WriteLine(control); err != nil {
		r.cfg.say(r.project, "cannot send %s to the Managed Factory for %s: %v", control, r.project, err)
		return
	}
	r.cfg.say(r.project, "sent %s to the Managed Factory for %s", control, r.project)
}

// exited says how child exited.
func exited(child *watchers.Child) string {
	if code := child.ExitCode(); code >= 0 {
		return fmt.Sprintf("exited with code %d", code)
	}
	return "was killed"
}
