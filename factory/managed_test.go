package factory_test

import (
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/factorytest"
)

// The Managed Factory's controls (Spec code-central-1368): the service
// writes drain or stop to its stdin, and closes stdin when it dies.

func TestADrainLineDrainsAManagedFactoryAsAFirstCtrlCDoes(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Nearly done")
	h.Script(id, factorytest.Wait(), factorytest.Finish("Done."), factorytest.Result("success"))
	later := h.ReadyTicket("Later")
	h.SetParallelTurns(1)
	r := h.Start("--managed")
	h.WantCalls(1)

	r.Control("drain")
	r.Settle()
	r.WantOutput("waiting on 1 running turn(s): " + id)
	wantFactory(t, h, api.FactoryDraining, "draining")

	h.Continue(id)
	if code := r.Exited(); code != 0 {
		t.Errorf("exit code %d, want 0", code)
	}
	h.WantState(id, domain.InReview)
	if s := h.Ticket(later).State; s != domain.Ready || len(h.Calls()) != 1 {
		t.Errorf("%s is %s after %d runs; a draining Factory claims nothing", later, s, len(h.Calls()))
	}
}

func TestAStopLineStopsAManagedFactoryKeepingItsClaims(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Long job")
	h.Script(id, factorytest.Wait())
	r := h.Start("--managed")
	h.WantCalls(1)

	r.Control("stop")
	killed(t, h, r, id)
	wantFactory(t, h, api.FactoryOffline, "stopped on the stop control")
}

func TestAStopLineAfterADrainStopsTheDrainingTurns(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Long job")
	h.Script(id, factorytest.Wait())
	r := h.Start("--managed")
	h.WantCalls(1)

	r.Control("drain")
	r.Settle()
	r.WantOutput("waiting on 1 running turn(s)")
	r.Control("stop")
	killed(t, h, r, id)
}

func TestAManagedFactoryStopsWhenItsStdinCloses(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Long job")
	h.Script(id, factorytest.Wait())
	r := h.Start("--managed")
	h.WantCalls(1)

	r.CloseStdin()
	killed(t, h, r, id)
	wantFactory(t, h, api.FactoryOffline, "stopped on stdin closing")
}

func TestAManagedFactoryStopsWhenItsStdinClosesWhileDraining(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	id := h.ReadyTicket("Long job")
	h.Script(id, factorytest.Wait())
	r := h.Start("--managed")
	h.WantCalls(1)

	r.Control("drain")
	r.Settle()
	r.WantOutput("waiting on 1 running turn(s)")
	r.CloseStdin()
	killed(t, h, r, id)
}

func TestAManagedFactoryIgnoresALineItDoesNotKnow(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	r := h.Start("--managed")

	r.Control("restart")
	r.Poll()
	r.WantOutput(`ignoring the control "restart": want drain or stop`)
	wantFactory(t, h, api.FactoryOnline, "turns running")
}

func TestAFactoryNotManagedIgnoresItsStdin(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	r := h.Start()

	r.WriteStdin("drain\nstop\n")
	r.CloseStdin()
	id := h.ReadyTicket("Still claimed")
	h.Script(id, factorytest.Finish("Done."), factorytest.Result("success"))
	r.Poll()
	h.WantState(id, domain.InReview)
	wantFactory(t, h, api.FactoryOnline, "turns running")

	r.Interrupt()
	if code := r.Exited(); code != 0 {
		t.Errorf("exit code %d, want 0: Ctrl-C still drains", code)
	}
}

func TestTheHelpExitsOKLeavingOutTheManagedFlag(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	code, _, stderr := h.Run("--help")
	if code != 0 {
		t.Errorf("exit code %d, want 0: asking for help isn't a refusal", code)
	}
	if !strings.Contains(stderr, "-harness") || strings.Contains(stderr, "managed") {
		t.Errorf("usage %q: want the flags but not --managed, which only the service passes", stderr)
	}
}

func TestAManagedFactorySaysSoOnItsHeartbeat(t *testing.T) {
	t.Parallel()
	for _, managed := range []bool{true, false} {
		h := factorytest.New(t, factorytest.FakeGit())
		var args []string
		if managed {
			args = append(args, "--managed")
		}
		h.Start(args...)
		if f := wantFactory(t, h, api.FactoryOnline, "turns running").Factories[0]; f.Managed != managed {
			t.Errorf("started with %q: Factory %+v, want managed %v", args, f, managed)
		}
	}
}
