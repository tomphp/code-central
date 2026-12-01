package core_test

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core"
	"github.com/tomoram/code-central/events"
)

var laptopClone = api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme"}

func (f fixture) managedFactory(t *testing.T) *api.ManagedFactoryView {
	t.Helper()
	return f.projectView(t, "acme").ManagedFactory
}

func (f fixture) setManagedFactory(t *testing.T, in api.SetManagedFactoryInput) {
	t.Helper()
	if _, err := f.core.SetManagedFactory(human, "acme", in); err != nil {
		t.Fatalf("set the Managed Factory: %v", err)
	}
}

// onLaptop is a fixture whose service, a, runs on laptop and is registered.
func onLaptop(t *testing.T) fixture {
	t.Helper()
	f := newFixture(t)
	f.core.SetService(core.Service{ID: "a", Host: "laptop"})
	if err := f.core.Register(ctx); err != nil {
		t.Fatal(err)
	}
	f.project(t, "acme")
	return f
}

// factoryOn reports a Factory for acme on host in state.
func (f fixture) factoryOn(t *testing.T, host string, state api.HeartbeatState) {
	t.Helper()
	if _, err := f.core.ReportHeartbeat(ctx, "acme", api.ReportHeartbeatInput{Factory: "acme-1", Host: host, State: state, IntervalSeconds: 10}); err != nil {
		t.Fatal(err)
	}
}

func TestSettingUpAManagedFactoryKeepsItsSettingsWithAutoStartOnAndTheDefaults(t *testing.T) {
	f := onLaptop(t)
	notices, stop := f.core.Events().Subscribe()
	defer stop()

	w, err := f.core.SetManagedFactory(human, "acme", api.SetManagedFactoryInput{Host: "desktop", Path: "/src/acme", Model: "opus", Effort: "high",
		BypassPermissions: true, NoChat: true, Verbose: true, HarnessArgs: []string{"--add-dir", "/tmp/a b"}})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(w.Changed, []string{"managed_factory"}) {
		t.Errorf("changed = %v, want managed_factory", w.Changed)
	}
	if got := <-notices; got != (events.Event{Type: events.ProjectChanged, Project: "acme"}) {
		t.Errorf("notice = %+v, want acme's project.changed", got)
	}
	m := f.managedFactory(t)
	if m == nil || m.Host != "desktop" || m.Path != "/src/acme" || !m.AutoStart || m.Harness != "claude" || m.PollSeconds != 30 ||
		m.Model != "opus" || m.Effort != "high" || !m.BypassPermissions || !m.NoChat || !m.Verbose || !slices.Equal(m.HarnessArgs, []string{"--add-dir", "/tmp/a b"}) || !m.ShouldRun {
		t.Fatalf("Managed Factory = %+v, want desktop's, Auto start on, claude every 30s, should run", m)
	}
}

func TestSettingTheManagedFactoryAgainReplacesItsSettingsKeepingAutoStartLeftOutAndItsMarks(t *testing.T) {
	f := onLaptop(t)
	off := false
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", AutoStart: &off, Model: "opus"})
	if _, err := f.core.DrainManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", Harness: "copilot", PollSeconds: 5})
	m := f.managedFactory(t)
	if m.AutoStart || m.Model != "" || m.Harness != "copilot" || m.PollSeconds != 5 || m.Stop == nil || m.Stop.Kind != "drain" {
		t.Fatalf("Managed Factory = %+v, want copilot every 5s, no model, Auto start still off and the Drain kept", m)
	}
}

func TestTurningAutoStartOnDoesNotClearAStopMark(t *testing.T) {
	f := onLaptop(t)
	off, on := false, true
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", AutoStart: &off})
	if _, err := f.core.ForceStopManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", AutoStart: &on})
	if m := f.managedFactory(t); m.Stop == nil || m.ShouldRun {
		t.Fatalf("Managed Factory = %+v, want the Stop mark kept and not to run", m)
	}
}

func TestSavingTheSameManagedFactorySettingsChangesNothing(t *testing.T) {
	f := onLaptop(t)
	f.setManagedFactory(t, laptopClone)
	w, err := f.core.SetManagedFactory(human, "acme", laptopClone)
	if err != nil || len(w.Changed) != 0 {
		t.Fatalf("%+v, %v, want nothing changed", w, err)
	}
}

func TestBadManagedFactorySettingsAreRefusedNamingTheField(t *testing.T) {
	f := onLaptop(t)
	for field, in := range map[string]api.SetManagedFactoryInput{
		"host":         {Path: "/src/acme"},
		"path":         {Host: "laptop", Path: "src/acme"},
		"harness":      {Host: "laptop", Path: "/src/acme", Harness: "codex"},
		"poll_seconds": {Host: "laptop", Path: "/src/acme", PollSeconds: 4},
		"effort":       {Host: "laptop", Path: "/src/acme", Effort: "huge"},
	} {
		_, err := f.core.SetManagedFactory(human, "acme", in)
		var e *api.Error
		if !errors.As(err, &e) || e.Code != api.Invalid || e.Field != field {
			t.Errorf("%s: %v, want invalid naming %s", field, err, field)
		}
	}
	if f.managedFactory(t) != nil {
		t.Fatal("a refused save set up the Managed Factory")
	}
}

func TestTheClonePathIsCheckedOnlyWhenTheSavingServiceIsOnTheNamedHost(t *testing.T) {
	f := onLaptop(t)
	var checked []string
	f.core.SetClonePathCheck(func(path, project string) error {
		checked = append(checked, path+" "+project)
		if path == "/src/other" {
			return errors.New("/src/other's committed .mcp.json names the Project other, not acme")
		}
		return nil
	})

	_, err := f.core.SetManagedFactory(human, "acme", api.SetManagedFactoryInput{Host: "laptop", Path: "/src/other"})
	var e *api.Error
	if !errors.As(err, &e) || e.Code != api.Invalid || e.Field != "path" || e.Message != "/src/other's committed .mcp.json names the Project other, not acme" {
		t.Fatalf("%v, want invalid path saying why", err)
	}
	f.setManagedFactory(t, laptopClone)
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "desktop", Path: "/src/other"})
	if !slices.Equal(checked, []string{"/src/other acme", "/src/acme acme"}) {
		t.Fatalf("checked %v, want only the two saves naming laptop", checked)
	}
	if m := f.managedFactory(t); m.Host != "desktop" || m.Path != "/src/other" {
		t.Fatalf("Managed Factory = %+v, want desktop's, saved unchecked", m)
	}
}

func TestRemovingTheManagedFactoryIsRefusedWhileItRunsOrDrains(t *testing.T) {
	for _, state := range []api.HeartbeatState{api.HeartbeatOnline, api.HeartbeatDraining} {
		f := onLaptop(t)
		f.setManagedFactory(t, laptopClone)
		f.factoryOn(t, "laptop", state)
		_, err := f.core.RemoveManagedFactory(human, "acme", api.ManagedFactoryInput{})
		wantRefused(t, err, "running")
		if f.managedFactory(t) == nil {
			t.Fatalf("%s: removed", state)
		}
	}
}

func TestRemovingTheManagedFactoryLeavesNone(t *testing.T) {
	f := onLaptop(t)
	f.setManagedFactory(t, laptopClone)
	f.factoryOn(t, "desktop", api.HeartbeatOnline)
	w, err := f.core.RemoveManagedFactory(human, "acme", api.ManagedFactoryInput{})
	if err != nil || !slices.Equal(w.Changed, []string{"managed_factory"}) {
		t.Fatalf("%+v, %v, want managed_factory changed", w, err)
	}
	if m := f.managedFactory(t); m != nil {
		t.Fatalf("Managed Factory = %+v, want none", m)
	}
}

func TestStartClearsTheStopMarkAndTheFailureAndNamesThisServiceOnTheHost(t *testing.T) {
	f := onLaptop(t)
	off := false
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", AutoStart: &off})
	if _, err := f.core.DrainManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	f.clock.Advance(10 * time.Second)
	if _, err := f.core.StartManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	m := f.managedFactory(t)
	if m.Stop != nil || m.Failure != nil || m.Start == nil || m.Start.Service != "a" || !m.Start.At.Equal(t0.Add(10*time.Second)) || !m.ShouldRun {
		t.Fatalf("Managed Factory = %+v, want only a Start mark naming a, and to run", m)
	}
}

func TestStartFromAnotherHostNamesALiveServiceOnTheManagedFactorysHost(t *testing.T) {
	laptop, desktop := laptopAndDesktop(t)
	off := false
	laptop.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", AutoStart: &off})
	if _, err := desktop.core.StartManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	if m := desktop.managedFactory(t); m.Start == nil || m.Start.Service != "a" {
		t.Fatalf("Managed Factory = %+v, want a Start mark naming the laptop's service", m)
	}
}

func TestStartIsRefusedWithNoLiveServiceOnTheHost(t *testing.T) {
	f := onLaptop(t)
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "desktop", Path: "/src/acme"})
	_, err := f.core.StartManagedFactory(human, "acme", api.ManagedFactoryInput{})
	wantRefused(t, err, "no service is running on desktop")
}

func TestAStartMarkLapsesWithItsService(t *testing.T) {
	f := onLaptop(t)
	off := false
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", AutoStart: &off})
	if _, err := f.core.StartManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	if err := f.core.Deregister(ctx); err != nil {
		t.Fatal(err)
	}
	if m := f.managedFactory(t); m.Start == nil || m.ShouldRun {
		t.Fatalf("Managed Factory = %+v, want the Start mark kept but lapsed", m)
	}
}

func TestStartIsRefusedWhileTheManagedFactoryRunsOrDrainsOrIsNotSetUp(t *testing.T) {
	f := onLaptop(t)
	_, err := f.core.StartManagedFactory(human, "acme", api.ManagedFactoryInput{})
	wantRefused(t, err, "no Managed Factory")
	for _, state := range []api.HeartbeatState{api.HeartbeatOnline, api.HeartbeatDraining} {
		f := onLaptop(t)
		f.setManagedFactory(t, laptopClone)
		f.factoryOn(t, "laptop", state)
		_, err := f.core.StartManagedFactory(human, "acme", api.ManagedFactoryInput{})
		wantRefused(t, err, "already running")
	}
}

func TestDrainAndForceStopSetTheStopMarkAndClearTheStartMarkWhetherOrNotItRuns(t *testing.T) {
	f := onLaptop(t)
	off := false
	f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", AutoStart: &off})
	if _, err := f.core.StartManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	f.factoryOn(t, "laptop", api.HeartbeatOnline)
	if _, err := f.core.DrainManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	if m := f.managedFactory(t); m.Stop == nil || m.Stop.Kind != "drain" || m.Start != nil || m.ShouldRun {
		t.Fatalf("after Drain %+v, want a Drain mark and no Start mark", m)
	}
	f.clock.Advance(time.Minute)
	if _, err := f.core.ForceStopManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}
	if m := f.managedFactory(t); m.Stop.Kind != "force_stop" || !m.Stop.At.Equal(t0.Add(time.Minute)) {
		t.Fatalf("after Force stop %+v, want the mark's kind changed to force_stop", m.Stop)
	}

	idle := onLaptop(t)
	idle.setManagedFactory(t, laptopClone)
	if _, err := idle.core.ForceStopManagedFactory(human, "acme", api.ManagedFactoryInput{}); err != nil {
		t.Fatalf("Force stop on a Managed Factory that isn't running: %v, want no error", err)
	}
	if m := idle.managedFactory(t); m.Stop == nil || m.Stop.Kind != "force_stop" {
		t.Fatalf("Managed Factory = %+v, want a Force stop mark", m)
	}
}

func TestDrainAndForceStopAreRefusedWithNoManagedFactory(t *testing.T) {
	f := onLaptop(t)
	_, err := f.core.DrainManagedFactory(human, "acme", api.ManagedFactoryInput{})
	wantRefused(t, err, "no Managed Factory")
	_, err = f.core.ForceStopManagedFactory(human, "acme", api.ManagedFactoryInput{})
	wantRefused(t, err, "no Managed Factory")
}

func TestArchivingStopsTheManagedFactoryWithoutAStopMarkAndUnarchivingStartsItWithAutoStart(t *testing.T) {
	f := onLaptop(t)
	f.setManagedFactory(t, laptopClone)
	if _, err := f.core.ArchiveProject(human, "acme"); err != nil {
		t.Fatal(err)
	}
	if m := f.managedFactory(t); m.ShouldRun || m.Stop != nil {
		t.Fatalf("archived: %+v, want not to run, with no Stop mark", m)
	}
	if _, err := f.core.UnarchiveProject(human, "acme"); err != nil {
		t.Fatal(err)
	}
	if m := f.managedFactory(t); !m.ShouldRun {
		t.Fatalf("unarchived: %+v, want to run again with Auto start on", m)
	}
}

func TestTheManagedFactoryOperationsAreTheHumans(t *testing.T) {
	f := onLaptop(t)
	f.setManagedFactory(t, laptopClone)
	for _, actor := range []api.Actor{api.Agent, api.Integration} {
		c := api.WithActor(ctx, actor)
		for name, op := range map[string]func() error{
			"set":    func() error { _, err := f.core.SetManagedFactory(c, "acme", laptopClone); return err },
			"remove": func() error { _, err := f.core.RemoveManagedFactory(c, "acme", api.ManagedFactoryInput{}); return err },
			"start":  func() error { _, err := f.core.StartManagedFactory(c, "acme", api.ManagedFactoryInput{}); return err },
			"drain":  func() error { _, err := f.core.DrainManagedFactory(c, "acme", api.ManagedFactoryInput{}); return err },
			"force stop": func() error {
				_, err := f.core.ForceStopManagedFactory(c, "acme", api.ManagedFactoryInput{})
				return err
			},
		} {
			var e *api.Error
			if err := op(); !errors.As(err, &e) || e.Code != api.ActionNotAllowed {
				t.Errorf("%s as %s: %v, want refused", name, actor, err)
			}
		}
	}
}

func TestAManagedFactoryReadsBackAfterAReload(t *testing.T) {
	f := reloaded(t, func(f fixture) {
		f.project(t, "acme")
		f.setManagedFactory(t, api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme", HarnessArgs: []string{"--x"}})
	})
	if m := f.managedFactory(t); m == nil || m.Path != "/src/acme" || !slices.Equal(m.HarnessArgs, []string{"--x"}) {
		t.Fatalf("Managed Factory = %+v, want it read back", m)
	}
}
