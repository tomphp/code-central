package domain_test

import (
	"testing"
	"time"

	"github.com/tomoram/code-central/domain"
)

var (
	t1 = time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	t2 = t1.Add(time.Minute)
)

func autoStarting(on bool) domain.ManagedFactory {
	return domain.ManagedFactory{ManagedFactorySettings: domain.ManagedFactorySettings{Host: "laptop", Path: "/src/acme", AutoStart: on}}
}

func live(ids ...string) func(string) bool {
	return func(id string) bool {
		for _, l := range ids {
			if l == id {
				return true
			}
		}
		return false
	}
}

func TestAManagedFactoryShouldRunWithAutoStartOrALiveStartMark(t *testing.T) {
	for name, c := range map[string]struct {
		m        domain.ManagedFactory
		archived bool
		live     func(string) bool
		want     bool
	}{
		"auto start on":                                {m: autoStarting(true), want: true},
		"auto start off":                               {m: autoStarting(false)},
		"auto start off with a live Start mark":        {m: autoStarting(false).Started("a", t1), live: live("a"), want: true},
		"auto start off with a lapsed Start mark":      {m: autoStarting(false).Started("a", t1), live: live("b")},
		"auto start on, archived":                      {m: autoStarting(true), archived: true},
		"a live Start mark, archived":                  {m: autoStarting(false).Started("a", t1), archived: true, live: live("a")},
		"auto start on with a Stop mark":               {m: autoStarting(true).Stopped(domain.StopDrain, t1)},
		"auto start on with a Failure":                 {m: autoStarting(true).Failed("no claude", t1)},
		"started after a Stop":                         {m: autoStarting(false).Stopped(domain.StopForce, t1).Started("a", t2), live: live("a"), want: true},
		"started after a Failure, auto start on":       {m: autoStarting(true).Failed("no claude", t1).Started("a", t2), live: live("a"), want: true},
		"started, then stopped, though the service is": {m: autoStarting(false).Started("a", t1).Stopped(domain.StopDrain, t2), live: live("a")},
	} {
		t.Run(name, func(t *testing.T) {
			if c.live == nil {
				c.live = live()
			}
			if got := c.m.ShouldRun(c.archived, c.live); got != c.want {
				t.Fatalf("ShouldRun = %v, want %v", got, c.want)
			}
		})
	}
}

func TestStartClearsTheStopMarkAndTheFailureAndSetsTheStartMark(t *testing.T) {
	m := autoStarting(false).Stopped(domain.StopDrain, t1).Failed("no claude", t1).Started("a", t2)
	if m.Stop != nil || m.Failure != nil || m.Start == nil || *m.Start != (domain.StartMark{Service: "a", At: t2}) {
		t.Fatalf("after Start %+v, want only a Start mark naming a at t2", m)
	}
}

func TestAStopOrAFailureClearsTheStartMark(t *testing.T) {
	if m := autoStarting(false).Started("a", t1).Stopped(domain.StopForce, t2); m.Start != nil || *m.Stop != (domain.StopMark{Kind: domain.StopForce, At: t2}) {
		t.Fatalf("after Force stop %+v, want a Force stop mark at t2 and no Start mark", m)
	}
	if m := autoStarting(false).Started("a", t1).Failed("no claude", t2); m.Start != nil || *m.Failure != (domain.ManagedFactoryFailure{Reason: "no claude", At: t2}) {
		t.Fatalf("after a Failure %+v, want the Failure at t2 and no Start mark", m)
	}
}

func TestAForceStopAfterADrainChangesTheStopMarksKindAndADrainAfterAForceStopKeepsIt(t *testing.T) {
	m := autoStarting(true).Stopped(domain.StopDrain, t1).Stopped(domain.StopForce, t2)
	if *m.Stop != (domain.StopMark{Kind: domain.StopForce, At: t2}) {
		t.Fatalf("Drain then Force stop: %+v, want Force stop at t2", *m.Stop)
	}
	m = m.Stopped(domain.StopDrain, t2.Add(time.Minute))
	if *m.Stop != (domain.StopMark{Kind: domain.StopForce, At: t2}) {
		t.Fatalf("Force stop then Drain: %+v, want Force stop kept at t2", *m.Stop)
	}
	m = autoStarting(true).Stopped(domain.StopDrain, t1).Stopped(domain.StopDrain, t2)
	if *m.Stop != (domain.StopMark{Kind: domain.StopDrain, At: t1}) {
		t.Fatalf("Drain twice: %+v, want the first Drain kept", *m.Stop)
	}
}

func TestManagedFactorySettingsDefaultTheHarnessAndPollAndRefuseBadOnes(t *testing.T) {
	s, err := domain.ManagedFactorySettings{Host: "laptop", Path: "/src/acme"}.Defaulted()
	if err != nil || s.Harness != domain.HarnessClaude || s.Poll != 30*time.Second {
		t.Fatalf("Defaulted = %+v, %v, want claude and 30s", s, err)
	}
	for _, c := range []struct {
		field string
		bad   domain.ManagedFactorySettings
	}{
		{"host", domain.ManagedFactorySettings{Path: "/src/acme"}},
		{"path", domain.ManagedFactorySettings{Host: "laptop"}},
		{"path", domain.ManagedFactorySettings{Host: "laptop", Path: "src/acme"}},
		{"harness", domain.ManagedFactorySettings{Host: "laptop", Path: "/src/acme", Harness: "codex"}},
		{"poll_seconds", domain.ManagedFactorySettings{Host: "laptop", Path: "/src/acme", Poll: 4 * time.Second}},
	} {
		_, err := c.bad.Defaulted()
		e, ok := err.(*domain.ManagedFactoryError)
		if !ok || e.Field != c.field {
			t.Errorf("%+v: %v, want refused on %s", c.bad, err, c.field)
		}
	}
}

func TestAManagedFactoryPathIsAbsoluteOnAnyHost(t *testing.T) {
	for _, path := range []string{"/src/acme", `C:\src\acme`, "D:/src/acme"} {
		if _, err := (domain.ManagedFactorySettings{Host: "laptop", Path: path}).Defaulted(); err != nil {
			t.Errorf("%s: %v, want accepted", path, err)
		}
	}
}
