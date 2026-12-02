package core_test

import (
	"slices"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/coretest"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/store"
)

// The supervisor's side of the Managed Factory (Spec code-central-1368):
// what it reads to decide which to run, and what it reports.

func TestTheSupervisorReadsEachManagedFactoryWithWhetherItShouldRun(t *testing.T) {
	f := onLaptop(t)
	f.project(t, "beta")
	f.project(t, "gamma")
	f.setManagedFactory(t, laptopClone)
	if _, err := f.core.SetManagedFactory(human, "beta", api.SetManagedFactoryInput{Host: "desktop", Path: "/src/beta"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.core.DrainManagedFactory(human, "beta", api.ManagedFactoryInput{}); err != nil {
		t.Fatal(err)
	}

	got := f.core.ManagedFactories(ctx)

	if len(got) != 2 {
		t.Fatalf("got %d Managed Factories, want acme's and beta's: %+v", len(got), got)
	}
	acme, beta := got[0], got[1]
	if acme.Project != "acme" || !acme.ShouldRun || acme.Stop != nil || acme.Settings.Host != "laptop" || acme.Settings.Path != "/src/acme" {
		t.Errorf("acme = %+v, want on laptop at /src/acme, running, no Stop mark", acme)
	}
	if beta.Project != "beta" || beta.ShouldRun || beta.Stop == nil || beta.Stop.Kind != domain.StopDrain || beta.Settings.Host != "desktop" {
		t.Errorf("beta = %+v, want on desktop, not running, with a drain Stop mark", beta)
	}
}

func TestOneServiceHoldsAProjectsFactoryLeaseUntilItLapses(t *testing.T) {
	laptop, desktop := coretest.TwoServices(t, store.NewMemory())
	register(t, laptop, desktop)
	notices, stop := laptop.Core.Events().Subscribe()
	defer stop()

	if held, err := laptop.Core.HoldFactoryLease(ctx, "acme"); !held || err != nil {
		t.Fatalf("laptop holds the free Lease = %v, %v; want true, nil", held, err)
	}
	if held, _ := desktop.Core.HoldFactoryLease(ctx, "acme"); held {
		t.Error("desktop took the Lease laptop holds")
	}
	laptop.Clock.Advance(store.ServiceLife + time.Second)
	register(t, desktop)
	if held, _ := desktop.Core.HoldFactoryLease(ctx, "acme"); !held {
		t.Error("desktop didn't take the lapsed Lease")
	}
	if held, _ := laptop.Core.HoldFactoryLease(ctx, "acme"); held {
		t.Error("laptop still holds the Lease desktop took")
	}
	select {
	case e := <-notices:
		if e.Type != events.ProjectChanged || e.Project != "acme" {
			t.Errorf("notice = %+v, want acme changed", e)
		}
	default:
		t.Error("taking the Lease published no notice")
	}
}

func TestFailingTheManagedFactoryMarksItFailedAndCountsForNotify(t *testing.T) {
	f, _ := watching(t, laptopClone)

	f.core.FailManagedFactory(ctx, "acme", "the login expired")
	f.core.FailManagedFactory(ctx, "acme", ".mcp.json isn't committed on main")

	m := f.managedFactory(t)
	if m.Status != api.ManagedFactoryFailed || m.Failure == nil || m.Failure.Reason != ".mcp.json isn't committed on main" || m.ShouldRun {
		t.Errorf("Managed Factory = %+v, want Failed with the last reason", m)
	}
	want := []api.ManagedFactoryAttention{{Project: "acme", Failures: 2, LastFailure: ".mcp.json isn't committed on main"}}
	if got := f.core.ManagedFactoryAttention(ctx); !equalAttention(got, want) {
		t.Errorf("attention = %+v, want %+v", got, want)
	}
}

func TestTheSupervisorsStatusRowShowsStartingThenRestartingThenNothing(t *testing.T) {
	f, _ := watching(t, laptopClone)
	settings := laptopSettings()

	f.core.ReportManagedFactoryRun(ctx, "acme", api.ManagedFactoryRunReport{Started: settings})
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryStarting || m.ServiceHost != "laptop" {
		t.Errorf("after the start, status = %s on %q, want Starting on laptop", m.Status, m.ServiceHost)
	}

	next := f.clock.Now().Add(4 * time.Second)
	f.core.ReportManagedFactoryRun(ctx, "acme", api.ManagedFactoryRunReport{Started: settings, Restarts: 3, LastLine: "panic: broke", NextStart: next})
	m := f.managedFactory(t)
	if m.Status != api.ManagedFactoryRestarting || m.Restarting == nil || m.Restarting.Restarts != 3 || m.Restarting.LastLine != "panic: broke" || !m.Restarting.NextStart.Equal(next) {
		t.Errorf("after the crash, Managed Factory = %+v, want Restarting 3 times with the last line and the next start", m)
	}

	f.core.ClearManagedFactoryRun(ctx, "acme")
	if m := f.managedFactory(t); m.Status != api.ManagedFactoryStarting || m.ServiceHost != "" {
		t.Errorf("after the clear, status = %s on %q, want Starting with no row", m.Status, m.ServiceHost)
	}
}

func TestACrashStreakReachingTheCeilingCountsOnceForNotify(t *testing.T) {
	f, _ := watching(t, laptopClone)
	settings := laptopSettings()
	report := func(restarts int, ceiling bool, lastLine string) {
		f.core.ReportManagedFactoryRun(ctx, "acme", api.ManagedFactoryRunReport{Started: settings, Restarts: restarts, LastLine: lastLine, Ceiling: ceiling})
	}

	report(8, false, "panic: broke")
	report(9, true, "panic: broke again")
	report(10, true, "panic: broke once more")
	f.core.ClearManagedFactoryRun(ctx, "acme")
	report(0, false, "")
	report(9, true, "panic: broke after a reset")

	want := []api.ManagedFactoryAttention{{Project: "acme", Crashing: 2, LastCrash: "panic: broke after a reset"}}
	if got := f.core.ManagedFactoryAttention(ctx); !equalAttention(got, want) {
		t.Errorf("attention = %+v, want %+v", got, want)
	}
}

func TestOnlyTheRunningServiceClearsTheStatusRow(t *testing.T) {
	laptop, desktop := coretest.TwoServices(t, store.NewMemory())
	if _, err := laptop.Core.SetManagedFactory(human, "acme", laptopClone); err != nil {
		t.Fatal(err)
	}
	laptop.Core.ReportManagedFactoryRun(ctx, "acme", api.ManagedFactoryRunReport{Started: laptopSettings()})

	desktop.Core.ClearManagedFactoryRun(ctx, "acme")

	rows, err := laptop.Store.Services().ManagedFactoryRuns()
	if err != nil || len(rows) != 1 || rows[0].Service != "a" {
		t.Errorf("rows = %+v, %v; want laptop's row still there", rows, err)
	}
}

func equalAttention(got, want []api.ManagedFactoryAttention) bool { return slices.Equal(got, want) }

func register(t *testing.T, services ...coretest.Fixture) {
	t.Helper()
	for _, s := range services {
		if err := s.Core.Register(ctx); err != nil {
			t.Fatal(err)
		}
	}
}

// laptopSettings are laptopClone's settings as the Managed Factory keeps
// them.
func laptopSettings() domain.ManagedFactorySettings {
	s, _ := domain.ManagedFactorySettings{Host: "laptop", Path: "/src/acme"}.Defaulted()
	return s
}
