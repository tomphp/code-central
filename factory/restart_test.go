package factory_test

import (
	"context"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"

	"github.com/tomoram/code-central/factory/factorytest"
)

func TestARestartReconcilesEachSavedClaimAgainstCodeCentral(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	cutOff := h.ReadyTicket("Cut off")
	answered := h.ReadyTicket("Answered while down")
	waiting := h.ReadyTicket("Still waiting")
	finished := h.ReadyTicket("Finished while down")
	cancelled := h.ReadyTicket("Cancelled while down")
	for _, id := range []string{cutOff, finished, cancelled} {
		h.Script(id, factorytest.Wait())
	}
	for _, id := range []string{answered, waiting} {
		h.Script(id, factorytest.PostRound("Which colour?"), factorytest.Result("success"))
	}
	h.SetParallelTurns(5)
	r := h.Start()
	h.WantState(answered, domain.NeedsAnswer)
	h.WantState(waiting, domain.NeedsAnswer)
	h.WantCalls(5)
	r.Signal(os.Interrupt)
	r.Signal(os.Interrupt)
	r.Exited()
	first := map[string]factorytest.Call{}
	for _, c := range h.Calls() {
		first[c.Ticket] = c
	}

	// While the Factory is down: one Round is answered, one Ticket is
	// finished by its session, one is Cancelled, and someone else claims
	// a Ticket.
	h.Answer(answered, "Blue")
	ctx := context.Background()
	if _, err := h.Server.Client.Finish(ctx, h.Project, api.FinishInput{Ticket: api.Ref(finished), ClaimID: first[finished].Claim, Summary: "Done."}); err != nil {
		t.Fatal(err)
	}
	if _, err := h.Human().Cancel(ctx, h.Project, api.CancelInput{Ticket: api.Ref(cancelled)}); err != nil {
		t.Fatal(err)
	}
	notOurs := h.ReadyTicket("Someone else's")
	if _, err := h.Server.Client.Claim(ctx, h.Project, api.ClaimInput{Ticket: api.Ref(notOurs)}); err != nil {
		t.Fatal(err)
	}
	h.Script(answered, factorytest.Finish("Painted it blue."), factorytest.Result("success"))
	h.Script(cutOff, factorytest.Finish("Done."), factorytest.Result("success"))
	hold := h.HoldSession(first[cutOff].Session)

	// Parallel Turns 1: the Answered resume takes the one slot first.
	h.SetParallelTurns(1)
	r = h.Start()
	h.WantState(answered, domain.InReview)
	if got := stateTickets(t, h); !slices.Contains(got, cutOff) || !slices.Contains(got, waiting) || slices.Contains(got, finished) || slices.Contains(got, cancelled) {
		t.Errorf("state file holds %q; want %s and %s kept, %s and %s dropped", got, cutOff, waiting, finished, cancelled)
	}
	c := lastCall(h, answered)
	if s, _ := c.Flag("--resume"); s != first[answered].Session || !strings.Contains(c.Prompt, "Blue") {
		t.Errorf("%s resumed with %q; want its session resumed with the answers", answered, c.Args)
	}
	if c.SystemPrompt == "" || c.SystemPrompt != first[answered].SystemPrompt {
		t.Errorf("%s resumed with system prompt %q; want its first turn's, from the state file, %q", answered, c.SystemPrompt, first[answered].SystemPrompt)
	}
	if n := len(callsFor(h, cutOff)); n != 1 {
		t.Fatalf("%s ran again before the Answered resume ended", cutOff)
	}

	// The cut-off session waits a poll while another process holds it.
	r.WantOutput(answered + " turn ended")
	r.Poll()
	r.WantOutput("session " + first[cutOff].Session + " is held by pid")
	hold()
	r.Poll()
	h.WantState(cutOff, domain.InReview)
	c = lastCall(h, cutOff)
	if s, _ := c.Flag("--resume"); s != first[cutOff].Session || c.Claim != first[cutOff].Claim || !strings.Contains(c.Prompt, "Your last turn was cut off; carry on.") {
		t.Errorf("%s resumed with %q; want its session resumed as cut off under its Claim", cutOff, c.Args)
	}
	if c.SystemPrompt == "" || c.SystemPrompt != first[cutOff].SystemPrompt {
		t.Errorf("%s resumed with system prompt %q; want its first turn's, from the state file, %q", cutOff, c.SystemPrompt, first[cutOff].SystemPrompt)
	}

	if s := h.Ticket(waiting).State; s != domain.NeedsAnswer || len(callsFor(h, waiting)) != 1 {
		t.Errorf("%s is %s after %d runs; want it left waiting on its Round", waiting, s, len(callsFor(h, waiting)))
	}
	if n := len(callsFor(h, finished)) + len(callsFor(h, cancelled)) + len(callsFor(h, notOurs)); n != 2 {
		t.Errorf("claude ran %d times for the finished, Cancelled and someone else's Tickets; want only their first runs", n)
	}
	if tk := h.Ticket(notOurs); tk.State != domain.InProgress || len(tk.Claims) != 1 {
		t.Errorf("%s is %s with %d Claims; a Claim not in the state file is never adopted", notOurs, tk.State, len(tk.Claims))
	}
}

// lastCall is the newest run of the fake claude for ticket.
func lastCall(h *factorytest.Rig, ticket string) factorytest.Call {
	calls := callsFor(h, ticket)
	if len(calls) == 0 {
		return factorytest.Call{}
	}
	return calls[len(calls)-1]
}

func TestALostStateFileLosesItsClaimsButNotTheFactory(t *testing.T) {
	t.Parallel()
	h := factorytest.New(t, factorytest.FakeGit())
	held := h.ReadyTicket("Held")
	h.Script(held, factorytest.Wait())
	r := h.Start()
	h.WantCalls(1)
	r.Signal(os.Interrupt)
	r.Signal(os.Interrupt)
	r.Exited()
	if err := os.Remove(h.StateFile()); err != nil {
		t.Fatal(err)
	}

	// Read the state file while the turn runs: its ending wakes a poll
	// that drops the Claim.
	next := h.ReadyTicket("Next")
	h.Script(next, factorytest.Wait(), factorytest.Finish("Done."), factorytest.Result("success"))
	r = h.Start()
	if n := len(callsFor(h, next)); n != 1 {
		t.Fatalf("%s ran %d times, want its turn running", next, n)
	}
	if n := len(callsFor(h, held)); n != 1 {
		t.Errorf("%s ran %d times; with the state file lost its Claim is never adopted", held, n)
	}
	if got := stateTickets(t, h); !slices.Equal(got, []string{next}) {
		t.Errorf("state file holds %q, want only the new Claim on %s", got, next)
	}
	h.Continue(next)
	r.Settle()
	h.WantState(next, domain.InReview)
}
