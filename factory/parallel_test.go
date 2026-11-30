package factory_test

import (
	"github.com/tomoram/code-central/domain"
	"testing"

	"github.com/tomoram/code-central/factory/factorytest"
)

// callsFor is the claude runs for ticket, oldest first.
func callsFor(h *factorytest.Rig, ticket string) []factorytest.Call {
	var out []factorytest.Call
	for _, c := range h.Calls() {
		if c.Ticket == ticket {
			out = append(out, c)
		}
	}
	return out
}

func TestParallelCapsTheTurnsRunningAtOnce(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	a, b, c := h.ReadyTicket("A"), h.ReadyTicket("B"), h.ReadyTicket("C")
	for _, id := range []string{a, b, c} {
		h.Script(id, factorytest.Wait(), factorytest.Finish("Done."), factorytest.Result("success"))
	}

	h.SetParallelTurns(2)
	r := h.Start()
	h.WantCalls(2)
	r.Poll()
	if s := h.Ticket(c).State; s != domain.Ready || len(h.Calls()) != 2 {
		t.Fatalf("with two turns running, %s is %s and claude ran %d times; want it left Ready", c, s, len(h.Calls()))
	}

	h.Continue(a)
	r.Settle()
	h.WantState(a, domain.InReview)
	r.WantOutput(a + " turn ended")
	r.Poll()
	if n := len(callsFor(h, c)); n != 1 {
		t.Errorf("claude ran %d times for %s, want once: the freed slot is filled", n, c)
	}
}

func TestAClaimParkedInNeedsAnswerDoesNotTakeASlot(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	a, b := h.ReadyTicket("A"), h.ReadyTicket("B")
	h.Script(a, factorytest.PostRound("Which colour?"), factorytest.Result("success"))
	h.Script(b, factorytest.Wait())

	h.SetParallelTurns(1)
	r := h.Start()
	h.WantState(a, domain.NeedsAnswer)
	r.WantOutput(a + " turn ended")
	r.Poll()
	if n := len(callsFor(h, b)); n != 1 {
		t.Errorf("claude ran %d times for %s, want once: the parked claim takes no slot", n, b)
	}
}

func TestWithNoParallelTurnsSetThreeTurnsRunAndAFourthWaits(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	ids := []string{h.ReadyTicket("A"), h.ReadyTicket("B"), h.ReadyTicket("C"), h.ReadyTicket("D")}
	for _, id := range ids {
		h.Script(id, factorytest.Wait())
	}

	r := h.Start()
	h.WantCalls(3)
	r.Poll()
	if s := h.Ticket(ids[3]).State; s != domain.Ready || len(h.Calls()) != 3 {
		t.Errorf("with three turns running, %s is %s and claude ran %d times; want it left Ready", ids[3], s, len(h.Calls()))
	}
}

func TestRaisingParallelTurnsStartsMoreTurnsOnTheWake(t *testing.T) {
	t.Parallel()
	h := wakingRig(t)
	ids := []string{h.ReadyTicket("A"), h.ReadyTicket("B"), h.ReadyTicket("C")}
	for _, id := range ids {
		h.Script(id, factorytest.Wait())
	}
	h.SetParallelTurns(1)
	r := h.Start()
	h.WantCalls(1)

	h.SetParallelTurns(3)
	r.Settle()
	h.WantCalls(3)
}

func TestLoweringParallelTurnsStopsNoTurnAndStartsNoneUntilUnderTheLimit(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	asked := h.ReadyTicket("Asks")
	h.Script(asked, factorytest.PostRound("Which colour?"), factorytest.Result("success"))
	a, b, c, next := h.ReadyTicket("A"), h.ReadyTicket("B"), h.ReadyTicket("C"), h.ReadyTicket("Next")
	for _, id := range []string{a, b, c, next} {
		h.Script(id, factorytest.Wait(), factorytest.Finish("Done."), factorytest.Result("success"))
	}
	r := h.Start()
	h.WantState(asked, domain.NeedsAnswer)
	r.WantOutput(asked + " turn ended")
	r.PollUntil("three turns running", func() bool { return len(h.Calls()) == 4 })

	h.SetParallelTurns(1)
	h.Script(asked, factorytest.Wait())
	h.Answer(asked, "Blue")
	startsNothing := func(when string) {
		t.Helper()
		r.Poll()
		if n := len(h.Calls()); n != 4 {
			t.Fatalf("%s, claude ran %d times; want no turn started", when, n)
		}
	}
	startsNothing("lowered to 1 with three turns running")
	for _, id := range []string{a, b, c} {
		if s := h.Ticket(id).State; s != domain.InProgress {
			t.Errorf("%s is %s after lowering Parallel Turns; want its turn left running", id, s)
		}
	}
	for _, id := range []string{a, b} {
		h.Continue(id)
		r.Settle()
		h.WantState(id, domain.InReview)
		startsNothing(id + " ended with no slot under the limit")
	}

	h.Continue(c)
	r.Settle()
	h.WantState(c, domain.InReview)
	r.Poll()
	if n := len(callsFor(h, asked)); n != 2 {
		t.Errorf("claude ran %d times for %s, want twice: the answered Claim resumes in the one slot", n, asked)
	}
	if s := h.Ticket(next).State; s != domain.Ready {
		t.Errorf("%s is %s; want it left Ready, as the one slot is taken", next, s)
	}
}

func TestAFailedProjectReadKeepsTheLastParallelTurns(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	ids := []string{h.ReadyTicket("A"), h.ReadyTicket("B"), h.ReadyTicket("C"), h.ReadyTicket("D")}
	for _, id := range ids {
		h.Script(id, factorytest.Wait(), factorytest.Finish("Done."), factorytest.Result("success"))
	}
	h.SetParallelTurns(2)
	r := h.Start()
	h.WantCalls(2)

	h.SetFailing("/api/projects/" + h.Project)
	h.Continue(ids[0])
	r.Settle()
	h.WantState(ids[0], domain.InReview)
	r.Poll()
	r.Poll()
	r.WantOutput("can't read the Project's Landing Method")
	if n := len(h.Calls()); n != 3 {
		t.Errorf("claude ran %d times with the Project unreadable, want 3: the freed slot filled up to the last Parallel Turns read, 2", n)
	}
}
