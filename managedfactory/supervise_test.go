package managedfactory_test

import (
	"context"
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/codecentraltest"
	"github.com/tomoram/code-central/core"
	"github.com/tomoram/code-central/managedfactory"
	"github.com/tomoram/code-central/managedfactory/factorytest"
	"github.com/tomoram/code-central/store"
	"github.com/tomoram/code-central/watchers"
)

func TestMain(m *testing.M) { factorytest.Main(m) }

var (
	human = api.WithActor(context.Background(), api.Human)
	ctx   = context.Background()
)

// supervising is a real Code Central whose service runs on laptop, and
// the service's supervision of its Managed Factories, each run as a fake
// code-central-factory.
type supervising struct {
	t   *testing.T
	h   *factorytest.Harness
	srv *codecentraltest.Server
	// Supervising is the supervision, once started.
	*factorytest.Supervising
}

func newSupervising(t *testing.T) *supervising {
	t.Helper()
	s := &supervising{t: t, h: factorytest.New(t), srv: codecentraltest.NewServer(t)}
	s.srv.Core.SetService(core.Service{ID: "svc-a", Host: "laptop"})
	if err := s.srv.Core.Register(ctx); err != nil {
		t.Fatal(err)
	}
	return s
}

// managed creates the Project key with a Managed Factory on laptop, in a
// clone of the test's, with in's options.
func (s *supervising) managed(key string, in api.SetManagedFactoryInput) string {
	s.t.Helper()
	if _, err := s.srv.Core.CreateProject(human, api.CreateProjectInput{Key: key}); err != nil {
		s.t.Fatal(err)
	}
	in.Host, in.Path = "laptop", s.t.TempDir()
	if _, err := s.srv.Core.SetManagedFactory(human, key, in); err != nil {
		s.t.Fatal(err)
	}
	return in.Path
}

// start starts supervising, with the fake as variant.
func (s *supervising) start(variant string) {
	s.t.Helper()
	s.Supervising = s.h.Supervise(s.srv, managedfactory.Supervision{Program: s.h.Program(variant), Host: "laptop"})
}

// status waits for key's Managed Factory to be status, and returns it.
func (s *supervising) status(key string, status api.ManagedFactoryStatus) *api.ManagedFactoryView {
	s.t.Helper()
	var got *api.ManagedFactoryView
	codecentraltest.Eventually(s.t, func() bool {
		p, err := s.srv.Client.GetProject(ctx, key)
		if err != nil {
			s.t.Fatal(err)
		}
		got = p.ManagedFactory
		return got.Status == status
	}, "%s's Managed Factory %+v, want %s", key, got, status)
	return got
}

// stopped waits for key's Managed Factory to be Stopped with its status
// row cleared.
func (s *supervising) stopped(key string) {
	s.t.Helper()
	s.Logged("stopped the Managed Factory for "+key, 1)
	codecentraltest.Eventually(s.t, func() bool {
		m := s.status(key, api.ManagedFactoryStopped)
		return m.ServiceHost == "" && m.Started == nil
	}, "%s's status row wasn't cleared", key)
}

// runs waits for the fake to have started n times, and no more.
func (s *supervising) runs(n int) {
	s.t.Helper()
	codecentraltest.Eventually(s.t, func() bool { return s.h.Runs() >= n }, "the fake started %d times, want %d", s.h.Runs(), n)
	if got := s.h.Runs(); got != n {
		s.t.Fatalf("the fake started %d times, want %d", got, n)
	}
}

// restarting waits for the service to say it restarts key in wait, as
// restart n, and checks the status it shows.
func (s *supervising) restarting(key string, wait time.Duration, n int) {
	s.t.Helper()
	s.Logged("the Managed Factory for "+key+" crashed; restarting it in "+wait.String()+" (restart ", 1)
	m := s.status(key, api.ManagedFactoryRestarting)
	if m.Restarting.Restarts != n || m.Restarting.LastLine != "panic: the Factory broke on purpose" {
		s.t.Fatalf("restarting %+v, want restart %d with the last line on stderr", m.Restarting, n)
	}
}

func (s *supervising) drain(key string) {
	s.t.Helper()
	if _, err := s.srv.Core.DrainManagedFactory(human, key, api.ManagedFactoryInput{}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *supervising) forceStop(key string) {
	s.t.Helper()
	if _, err := s.srv.Core.ForceStopManagedFactory(human, key, api.ManagedFactoryInput{}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *supervising) startFactory(key string) {
	s.t.Helper()
	if _, err := s.srv.Core.StartManagedFactory(human, key, api.ManagedFactoryInput{}); err != nil {
		s.t.Fatal(err)
	}
}

func (s *supervising) attention() []api.ManagedFactoryAttention {
	return s.srv.Core.ManagedFactoryAttention(ctx)
}

func off() *bool { v := false; return &v }
func on() *bool  { v := true; return &v }

func TestTheServiceRunsCodeCentralFactoryInTheCloneWithItselfNamed(t *testing.T) {
	s := newSupervising(t)
	path := s.managed("acme", api.SetManagedFactoryInput{Model: "opus", NoChat: true, HarnessArgs: []string{"--allow", "Bash(go:*)"}})
	s.start(factorytest.Echo)

	s.Logged("started the Managed Factory for acme (pid ", 1)
	s.Logged("acme: args: --managed --harness claude --model opus --no-chat --poll 30s -- --allow Bash(go:*)", 1)
	s.Logged("acme: project: acme", 1)
	s.Logged("acme: url: "+s.srv.URL, 1)
	clone, _ := filepath.EvalSymlinks(path)
	s.Logged("acme: cwd: "+clone, 1)
	if m := s.status("acme", api.ManagedFactoryStarting); m.ServiceHost != "laptop" {
		t.Fatalf("Managed Factory %+v, want run on laptop", m)
	}
	lines := strings.Join(s.Logs.Lines("acme"), "\n")
	if !strings.Contains(lines, "\nproject: acme\n") || !strings.HasPrefix(lines, "code-central serve: started the Managed Factory for acme (pid ") {
		t.Fatalf("the Factory Log has the Factory's lines as they are, after the service's:\n%s", lines)
	}
}

func TestAutoStartOnOrAStartRunsAStoppedManagedFactory(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{AutoStart: off()})
	s.start(factorytest.Echo)
	s.status("acme", api.ManagedFactoryStopped)
	if s.h.Runs() != 0 {
		t.Fatal("the Managed Factory ran with Auto start off")
	}

	if _, err := s.srv.Core.SetManagedFactory(human, "acme", api.SetManagedFactoryInput{Host: "laptop", Path: t.TempDir(), AutoStart: on()}); err != nil {
		t.Fatal(err)
	}
	s.Logged("started the Managed Factory for acme", 1)
	s.status("acme", api.ManagedFactoryStarting)

	s.drain("acme")
	s.Logged("sent drain to the Managed Factory for acme", 1)
	s.Logged("acme: control: drain", 1)
	s.stopped("acme")
	s.runs(1)

	s.startFactory("acme")
	s.Logged("started the Managed Factory for acme", 2)
	s.status("acme", api.ManagedFactoryStarting)
}

func TestACrashedManagedFactoryRestartsWithABackoffThatResetsAfterASteadyRun(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.start(factorytest.Crashing)

	s.Logged("acme: panic: the Factory broke on purpose", 1)
	s.restarting("acme", time.Second, 1)
	s.srv.Clock.Advance(time.Second)
	s.runs(2)
	s.restarting("acme", 2*time.Second, 2)
	s.srv.Clock.Advance(2 * time.Second)
	s.runs(3)
	s.restarting("acme", 4*time.Second, 3)

	s.h.HoldCrashes()
	s.srv.Clock.Advance(4 * time.Second)
	s.runs(4)
	s.Logged("started the Managed Factory for acme", 4)
	s.srv.Clock.Advance(watchers.ResetAfter)
	s.h.ReleaseCrashes()
	s.Logged("restarting it in 1s (restart 1)", 2)
}

func TestAnExitWithCodeZeroIsACrash(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.start(factorytest.Quitting)
	s.Logged("acme: done", 1)
	s.Logged("the Managed Factory for acme exited with code 0", 1)
	s.Logged("the Managed Factory for acme crashed; restarting it in 1s (restart 1)", 1)
}

func TestAKillFromOutsideIsACrash(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.start(factorytest.Stubborn)
	s.Logged("started the Managed Factory for acme (pid ", 1)

	pid, err := strconv.Atoi(startedPid.FindStringSubmatch(s.Log.String())[1])
	if err != nil {
		t.Fatal(err)
	}
	process, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := process.Kill(); err != nil {
		t.Fatal(err)
	}

	s.Logged("the Managed Factory for acme "+killedOutcome, 1)
	s.Logged("the Managed Factory for acme crashed; restarting it in 1s (restart 1)", 1)
}

// Windows ends a killed process with exit code 1, which it can't tell from
// the process choosing it.
var killedOutcome = func() string {
	if runtime.GOOS == "windows" {
		return "exited with code 1"
	}
	return "was killed"
}()

var startedPid = regexp.MustCompile(`started the Managed Factory for acme \(pid (\d+)\)`)

func TestACrashStreakReachingTheLongestWaitCountsOnceForNotify(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.start(factorytest.Crashing)

	restarts := 0
	for wait := watchers.FirstBackoff; wait < watchers.MaxBackoff; wait *= 2 {
		restarts++
		s.restarting("acme", wait, restarts)
		s.srv.Clock.Advance(wait)
	}
	s.restarting("acme", watchers.MaxBackoff, restarts+1)
	s.srv.Clock.Advance(watchers.MaxBackoff)
	s.restarting("acme", watchers.MaxBackoff, restarts+2)

	want := []api.ManagedFactoryAttention{{Project: "acme", Crashing: 1, LastCrash: "panic: the Factory broke on purpose"}}
	if got := s.attention(); len(got) != 1 || got[0] != want[0] {
		t.Fatalf("attention %+v, want %+v", got, want)
	}
}

func TestAManagedFactoryThatExitsForTheHumanGoesFailedAndIsntRestarted(t *testing.T) {
	for variant, reason := range map[string]string{factorytest.Refusing: factorytest.Refusal, factorytest.Expired: factorytest.Expiry} {
		t.Run(variant, func(t *testing.T) {
			s := newSupervising(t)
			s.managed("acme", api.SetManagedFactoryInput{})
			s.start(variant)

			s.Logged("the Managed Factory for acme failed: "+reason, 1)
			m := s.status("acme", api.ManagedFactoryFailed)
			if m.Failure == nil || m.Failure.Reason != reason || m.ShouldRun {
				t.Fatalf("Managed Factory %+v, want Failed with %q", m, reason)
			}
			s.srv.Clock.Advance(time.Minute)
			s.runs(1)
			codecentraltest.Eventually(t, func() bool {
				got := s.attention()
				return len(got) == 1 && got[0].Failures == 1 && got[0].LastFailure == reason
			}, "attention %+v, want one failure with %q", s.attention(), reason)

			s.startFactory("acme")
			s.Logged("the Managed Factory for acme failed: "+reason, 2)
			s.runs(2)
		})
	}
}

func TestAMissingCodeCentralFactoryMakesTheManagedFactoryFailedNamingWhereItLooked(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.start(factorytest.Missing)
	s.Logged("the Managed Factory for acme failed: cannot start the Factory: ", 1)
	m := s.status("acme", api.ManagedFactoryFailed)
	if m.Failure == nil || !strings.Contains(m.Failure.Reason, s.h.Program(factorytest.Missing)) {
		t.Fatalf("Managed Factory %+v, want Failed naming %s", m, s.h.Program(factorytest.Missing))
	}
}

func TestAForceStopWritesStopToAFactoryThatDrains(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.start(factorytest.Lingering)
	s.Logged("started the Managed Factory for acme", 1)

	s.drain("acme")
	s.Logged("acme: control: drain", 1)
	s.forceStop("acme")
	s.Logged("sent stop to the Managed Factory for acme", 1)
	s.Logged("acme: control: stop", 1)
	s.Logged("the Managed Factory for acme exited with code 0", 1)
	s.stopped("acme")
}

func TestAStopMarkCancelsAWaitingRestart(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.start(factorytest.Crashing)
	s.restarting("acme", time.Second, 1)

	s.drain("acme")
	s.Logged("cancelled the Managed Factory for acme's restart", 1)
	s.srv.Clock.Advance(time.Second)
	s.status("acme", api.ManagedFactoryStopped)
	s.runs(1)
}

func TestArchivingAProjectDrainsItsManagedFactoryAndUnarchivingStartsIt(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.start(factorytest.Echo)
	s.Logged("started the Managed Factory for acme", 1)

	if _, err := s.srv.Core.ArchiveProject(human, "acme"); err != nil {
		t.Fatal(err)
	}
	s.Logged("sent drain to the Managed Factory for acme", 1)
	s.Logged("stopped the Managed Factory for acme", 1)
	s.runs(1)

	if _, err := s.srv.Core.UnarchiveProject(human, "acme"); err != nil {
		t.Fatal(err)
	}
	s.Logged("started the Managed Factory for acme", 2)
}

func TestAStartLapsesWithTheServiceThatTookIt(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{AutoStart: off()})
	s.startFactory("acme")
	tick := make(chan time.Time)
	s.Supervising = s.h.Supervise(s.srv, managedfactory.Supervision{Program: s.h.Program(factorytest.Echo), Host: "laptop", Tick: tick})
	s.Logged("started the Managed Factory for acme", 1)

	s.srv.Clock.Advance(store.ServiceLife + time.Second)
	tick <- time.Time{}
	s.Logged("sent drain to the Managed Factory for acme", 1)
	s.Logged("stopped the Managed Factory for acme", 1)
}

// sharing is a second service on shared, host's, with a supervision
// driven by its Lease tick alone.
func sharing(t *testing.T, h *factorytest.Harness, shared store.Store, id, host string) (*codecentraltest.Server, *factorytest.Supervising, chan time.Time) {
	t.Helper()
	srv := codecentraltest.NewServer(t, codecentraltest.WithStore(func(store.Store) store.Store { return shared }))
	srv.Core.SetService(core.Service{ID: id, Host: host})
	if err := srv.Core.Register(ctx); err != nil {
		t.Fatal(err)
	}
	tick := make(chan time.Time)
	s := h.Supervise(srv, managedfactory.Supervision{Program: h.Program(factorytest.Echo), Host: host, LeaseTick: tick})
	return srv, s, tick
}

func TestOneServiceOnTheHostRunsAProjectsManagedFactoryWhileItHoldsTheLease(t *testing.T) {
	h := factorytest.New(t)
	shared := store.NewMemory()
	srvA, a, tickA := sharing(t, h, shared, "svc-a", "laptop")
	if _, err := srvA.Core.CreateProject(human, api.CreateProjectInput{Key: "acme"}); err != nil {
		t.Fatal(err)
	}
	if _, err := srvA.Core.SetManagedFactory(human, "acme", api.SetManagedFactoryInput{Host: "laptop", Path: t.TempDir()}); err != nil {
		t.Fatal(err)
	}
	a.Logged("acme: args:", 1)

	srvB, b, tickB := sharing(t, h, shared, "svc-b", "laptop")
	tickB <- time.Time{}
	tickB <- time.Time{}
	_, c, tickC := sharing(t, h, shared, "svc-c", "desktop")
	tickC <- time.Time{}
	tickC <- time.Time{}
	if strings.Contains(b.Log.String(), "started") || strings.Contains(c.Log.String(), "started") || h.Runs() != 1 {
		t.Fatalf("another service started acme's Managed Factory too:\n%s\n%s", b.Log, c.Log)
	}

	srvB.Clock.Advance(store.ServiceLife + time.Second)
	if err := srvB.Core.Register(ctx); err != nil {
		t.Fatal(err)
	}
	tickB <- time.Time{}
	b.Logged("started the Managed Factory for acme", 1)
	tickA <- time.Time{}
	a.Logged("sent drain to the Managed Factory for acme", 1)
	a.Logged("stopped the Managed Factory for acme", 1)
	if strings.Contains(c.Log.String(), "started") {
		t.Fatalf("the service on desktop started acme's Managed Factory:\n%s", c.Log)
	}
}

func TestStoppingTheServiceWritesStopToEveryManagedFactoryThenClosesStdin(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.managed("beta", api.SetManagedFactoryInput{})
	s.start(factorytest.Lingering)
	s.Logged("acme: args:", 1)
	s.Logged("beta: args:", 1)

	s.Stop()
	for _, key := range []string{"acme", "beta"} {
		s.Logged("sent stop to the Managed Factory for "+key, 1)
		s.Logged(key+": control: stop", 1)
		s.Logged("the Managed Factory for "+key+" exited with code 0", 1)
		s.Logged("stopped the Managed Factory for "+key, 1)
	}
	if rows, err := s.srv.Store.Services().ManagedFactoryRuns(); err != nil || len(rows) != 0 {
		t.Fatalf("status rows after the stop: %+v, %v", rows, err)
	}
}

func TestStoppingTheServiceKillsAManagedFactoryThatIgnoresItsStdin(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.start(factorytest.Stubborn)
	s.Logged("started the Managed Factory for acme", 1)

	s.Stop()
	s.Logged("sent stop to the Managed Factory for acme", 1)
	s.Logged("the Managed Factory for acme "+killedOutcome, 1)
	s.Logged("stopped the Managed Factory for acme", 1)
}

func TestTheFactoryLogKeepsTheLastThousandLinesAndTheServiceLogThemAll(t *testing.T) {
	s := newSupervising(t)
	s.managed("acme", api.SetManagedFactoryInput{})
	s.start(factorytest.Chatty)
	last := "line " + strconv.Itoa(factorytest.ChattyLines)
	s.Logged("acme: "+last, 1)

	lines := s.Logs.Lines("acme")
	first := "line " + strconv.Itoa(factorytest.ChattyLines-managedfactory.LogLines+1)
	if len(lines) != managedfactory.LogLines || lines[0] != first || lines[len(lines)-1] != last {
		t.Fatalf("%d lines from %q to %q, want %d from %q to %q", len(lines), lines[0], lines[len(lines)-1], managedfactory.LogLines, first, last)
	}
	if !strings.Contains(s.Log.String(), "\nacme: line 1\n") {
		t.Fatal("the service's log lost the first line")
	}

	s.Stop()
	lines = s.Logs.Lines("acme")
	if got := lines[len(lines)-1]; got != "code-central serve: stopped the Managed Factory for acme" {
		t.Fatalf("the Factory Log ends with %q, want the stop", got)
	}
}
