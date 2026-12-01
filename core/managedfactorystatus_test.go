package core_test

import (
	"slices"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// The Managed Factory's status (Spec code-central-1368): derived from the
// Project's record and the status row the service running it writes, which
// every service reads on its Factory Status tick.

// watching is onLaptop's fixture with the Managed Factory set up on
// laptop, and the tick of its Factory Status watch.
func watching(t *testing.T, in api.SetManagedFactoryInput) (fixture, func() []string) {
	t.Helper()
	f := onLaptop(t)
	tick := f.shared().WatchFactories(t)
	f.setManagedFactory(t, in)
	return f, tick
}

// runs writes acme's status row as service id on host would, settled as
// started with the Managed Factory's current settings unless started says
// otherwise.
func (f fixture) runs(t *testing.T, id, host string, edit func(*store.ManagedFactoryRun)) {
	t.Helper()
	var settings domain.ManagedFactorySettings
	f.store.View(func(r store.Reader) error {
		p, _ := r.Project("acme")
		settings = p.ManagedFactory.ManagedFactorySettings
		return nil
	})
	run := store.ManagedFactoryRun{Project: "acme", Service: id, ServiceHost: host, Started: settings, Expires: f.clock.Now().Add(time.Hour)}
	if edit != nil {
		edit(&run)
	}
	if err := f.store.Services().PutManagedFactoryRun(run); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) managedFactoryFails(t *testing.T, reason string) {
	t.Helper()
	err := f.store.Update(func(w store.Writer) error {
		p, _ := w.Project("acme")
		failed := p.ManagedFactory.Failed(reason, f.clock.Now())
		p.ManagedFactory = &failed
		return w.PutProject(p)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func (f fixture) managedBeat(t *testing.T, host string, state api.HeartbeatState) {
	t.Helper()
	if _, err := f.core.ReportHeartbeat(ctx, "acme", api.ReportHeartbeatInput{Factory: "acme-1", Host: host, State: state, IntervalSeconds: 10, Managed: true}); err != nil {
		t.Fatal(err)
	}
}

func TestAProjectWithNoManagedFactoryLeavesItOut(t *testing.T) {
	if m := onLaptop(t).managedFactory(t); m != nil {
		t.Fatalf("Managed Factory = %+v, want left out: Not set up", m)
	}
}

func TestAManagedFactoryTheHumanDrainedIsStoppedWithTheKindAndTime(t *testing.T) {
	f, tick := watching(t, laptopClone)
	if _, err := f.core.DrainManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	tick()
	m := f.managedFactory(t)
	if m.Status != api.ManagedFactoryStopped || m.Stop == nil || m.Stop.Kind != "drain" || !m.Stop.At.Equal(f.clock.Now()) {
		t.Fatalf("Managed Factory = %+v, want stopped by a Drain now", m)
	}
}

func TestAManagedFactoryWithAutoStartOffAndNoStartIsStopped(t *testing.T) {
	off := false
	f, _ := watching(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", AutoStart: &off})
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryStopped || m.Stop != nil {
		t.Fatalf("Managed Factory = %+v, want stopped with no Stop mark", m)
	}
}

func TestAManagedFactoryThatShouldRunOnALiveServicesHostIsStarting(t *testing.T) {
	f, _ := watching(t, laptopClone)
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryStarting {
		t.Fatalf("Managed Factory = %+v, want starting", m)
	}
}

func TestAManagedFactoryWithNoLiveServiceOnItsHostIsWaiting(t *testing.T) {
	f, _ := watching(t, api.SetManagedFactoryInput{Host: "desktop", Path: "/src/acme"})
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryWaiting {
		t.Fatalf("Managed Factory = %+v, want waiting", m)
	}
}

func TestAManagedFactoryStartedButNotYetBeatingIsStartingOnItsService(t *testing.T) {
	f, tick := watching(t, laptopClone)
	f.runs(t, "a", "laptop", nil)
	tick()
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryStarting || m.ServiceHost != "laptop" {
		t.Fatalf("Managed Factory = %+v, want starting on laptop", m)
	}
}

func TestARunningManagedFactoryCarriesItsHeartbeatsFactoryStatus(t *testing.T) {
	for _, state := range []api.HeartbeatState{api.HeartbeatOnline, api.HeartbeatDraining} {
		f, tick := watching(t, laptopClone)
		f.runs(t, "a", "laptop", nil)
		f.managedBeat(t, "laptop", state)
		tick()
		if m := f.managedFactory(t); m.Status != api.ManagedFactoryRunning || string(m.FactoryStatus) != string(state) {
			t.Errorf("Managed Factory = %+v, want running %s", m, state)
		}
	}
}

func TestADrainingManagedFactoryTheHumanDrainedIsStoppedWhileItsRowIsLive(t *testing.T) {
	f, tick := watching(t, laptopClone)
	f.runs(t, "a", "laptop", nil)
	f.managedBeat(t, "laptop", api.HeartbeatDraining)
	if _, err := f.core.DrainManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	tick()
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryStopped || m.FactoryStatus != api.FactoryDraining || m.ServiceHost != "laptop" {
		t.Fatalf("Managed Factory = %+v, want stopped, still draining on laptop", m)
	}
}

func TestAHandStartedFactoryDoesNotMakeTheManagedFactoryRunning(t *testing.T) {
	f, tick := watching(t, laptopClone)
	f.runs(t, "a", "laptop", nil)
	f.factoryOn(t, "laptop", api.HeartbeatOnline)
	tick()
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryStarting {
		t.Fatalf("Managed Factory = %+v, want still starting", m)
	}
}

func TestACrashedManagedFactoryIsRestartingWithItsRestartsLastLineAndNextStart(t *testing.T) {
	f, tick := watching(t, laptopClone)
	next := f.clock.Now().Add(4 * time.Second)
	f.runs(t, "a", "laptop", func(r *store.ManagedFactoryRun) { r.Restarts, r.LastLine, r.NextStart = 3, "panic: boom", next })
	tick()
	m := f.managedFactory(t)
	if m.Status != api.ManagedFactoryRestarting || m.Restarting == nil || m.Restarting.Restarts != 3 || m.Restarting.LastLine != "panic: boom" || !m.Restarting.NextStart.Equal(next) {
		t.Fatalf("Managed Factory = %+v, want restarting for the 3rd time, next at %s", m, next)
	}
}

func TestAFailedManagedFactoryIsFailedWithItsReason(t *testing.T) {
	f, tick := watching(t, laptopClone)
	f.managedFactoryFails(t, "a Factory is already running")
	tick()
	m := f.managedFactory(t)
	if m.Status != api.ManagedFactoryFailed || m.Failure == nil || m.Failure.Reason != "a Factory is already running" {
		t.Fatalf("Managed Factory = %+v, want failed with its reason", m)
	}
}

func TestAManagedFactoryAServiceOnAnotherHostRunsIsElsewhereNamingItsHost(t *testing.T) {
	f, tick := watching(t, api.SetManagedFactoryInput{Host: "desktop", Path: "/src/acme"})
	f.runs(t, "b", "desktop", nil)
	tick()
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryElsewhere || m.ServiceHost != "desktop" {
		t.Fatalf("Managed Factory = %+v, want elsewhere, on desktop", m)
	}
}

func TestTheStatusRowShowsOnlyOnTheFactoryStatusTick(t *testing.T) {
	f, tick := watching(t, laptopClone)
	f.runs(t, "a", "laptop", func(r *store.ManagedFactoryRun) { r.NextStart = f.clock.Now().Add(time.Second) })
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryStarting {
		t.Fatalf("before the tick the Managed Factory is %s, want starting", m.Status)
	}
	if got := tick(); !slices.Equal(got, []string{"acme"}) {
		t.Fatalf("the tick reported %v, want acme", got)
	}
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryRestarting {
		t.Fatalf("after the tick the Managed Factory is %s, want restarting", m.Status)
	}
	if got := tick(); len(got) != 0 {
		t.Fatalf("a steady status row's tick reported %v", got)
	}
}

func TestARunningManagedFactoryReportsWhatItStartedWithAndWhetherARestartIsNeeded(t *testing.T) {
	f, tick := watching(t, laptopClone)
	f.runs(t, "a", "laptop", nil)
	tick()
	if m := f.managedFactory(t); m.RestartNeeded || m.Started == nil || m.Started.Path != "/src/acme" || m.Started.Harness != "claude" || m.Started.PollSeconds != 30 {
		t.Fatalf("Managed Factory = %+v, want started on its settings, no restart needed", m)
	}

	off := false
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", AutoStart: &off})
	if m := f.managedFactory(t); m.RestartNeeded {
		t.Fatalf("Auto start changed: Managed Factory = %+v, want no restart needed", m)
	}
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", Model: "opus", HarnessArgs: []string{"--x"}})
	m := f.managedFactory(t)
	if !m.RestartNeeded || m.Started.Model != "" || len(m.Started.HarnessArgs) != 0 {
		t.Fatalf("options changed: Managed Factory = %+v, want a restart needed, started with no model", m)
	}
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/other"})
	if m := f.managedFactory(t); !m.RestartNeeded {
		t.Fatalf("Path changed: Managed Factory = %+v, want a restart needed", m)
	}
}

func TestAFailedManagedFactoryNeedsMeOncePerProjectWithItsReasonHostAndStart(t *testing.T) {
	f, _ := watching(t, laptopClone)
	f.managedFactoryFails(t, "refusing to start: .mcp.json isn't committed")

	v, err := f.core.NeedsMe(human)
	if err != nil {
		t.Fatal(err)
	}
	if v.Count != 1 || v.Counts["acme"] != 1 || len(v.Groups) != 1 || len(v.Groups[0].Tickets) != 1 {
		t.Fatalf("Needs Me = %+v, want one item for acme", v)
	}
	row := v.Groups[0].Tickets[0]
	want := api.ManagedFactoryFailedView{Reason: "refusing to start: .mcp.json isn't committed", Host: "laptop", Action: "start_managed_factory"}
	if row.Reason != api.ReasonManagedFactoryFailed || row.ID != "" || row.Project != "acme" || !row.Since.Equal(f.clock.Now()) ||
		row.ManagedFactoryFailed == nil || *row.ManagedFactoryFailed != want {
		t.Fatalf("row = %+v, want acme's Managed Factory failed with %+v", row, want)
	}

	if _, err := f.core.StartManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	if v, _ := f.core.NeedsMe(human); v.Count != 0 {
		t.Fatalf("after Start Needs Me = %+v, want nothing", v)
	}
}
