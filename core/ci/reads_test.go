package ci_test

import (
	"slices"
	"testing"

	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
)

func numbers(ts []domain.Ticket) (out []int) {
	for _, t := range ts {
		out = append(out, t.Number)
	}
	return out
}

// Ticket 2 pushed aaa then bbb, Ticket 3 aaa, both in acme, the Home.
func sharingAaa(policy domain.LandingPolicy) ci.Facts {
	f := facts(5, watched("acme", policy))
	f.Tickets = []domain.Ticket{accepted(2, push("", "aaa", 1), push("", "bbb", 2)), accepted(3, push("", "aaa", 1))}
	return f
}

func TestTheTicketsReadingACommit(t *testing.T) {
	cases := []struct {
		name   string
		facts  ci.Facts
		record string
		commit string
		want   []int
	}{
		{name: "under the gate, every commit pushed since Ready", facts: sharingAaa(gate), commit: "aaa", want: []int{2, 3}},
		{name: "outside the gate, the latest alone", facts: sharingAaa(branch), commit: "aaa", want: []int{3}},
		{name: "a commit nobody pushed", facts: sharingAaa(gate), commit: "ccc"},
		{name: "named by the Project Key", facts: sharingAaa(gate), record: "acme", commit: "bbb", want: []int{2}},
		{name: "an unlisted Repository falls back to the Default Landing's", facts: func() ci.Facts {
			f := sharingAaa(branch)
			f.Tickets = append(f.Tickets, accepted(4, push("api", "ddd", 1), push("api", "eee", 2)))
			return f
		}(), record: "api", commit: "ddd", want: []int{4}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			d := ci.Derive(c.facts)
			got := numbers(d.TicketsReading(c.record, c.commit))
			if !slices.Equal(got, c.want) || d.Reads(c.record, c.commit) != (len(c.want) > 0) {
				t.Fatalf("reading %v, want %v", got, c.want)
			}
		})
	}
}

func TestAResponseToASharedCommitAnswersEveryTicketOnIt(t *testing.T) {
	f := sharingAaa(branch)
	f.Runs = []domain.CIRun{run(1, "aaa", domain.CIFailure, 2)}
	f.Project.CIResponses = rerunAsked(3)
	d := ci.Derive(f)
	if rc := d.Ticket(f.Tickets[1]).In("acme"); len(rc.Reruns) != 1 {
		t.Fatalf("reruns %v, want Ticket 3's on aaa", rc.Reruns)
	}
}

func TestAFailureWaitsOnTheFixTicketOpenedForItWhileItIsOpen(t *testing.T) {
	for _, c := range []struct {
		state  domain.State
		fixing bool
	}{{domain.InProgress, true}, {domain.Done, false}, {domain.Cancelled, false}} {
		f := facts(5, watched("acme", gate))
		f.Runs = []domain.CIRun{run(1, "aaa", domain.CIFailure, 2)}
		f.Project.CIResponses = []domain.CIResponse{{Commit: "aaa", FixTicket: 9}}
		f.Tickets = []domain.Ticket{{Number: 9, State: c.state}}
		a := ci.Derive(f).Ticket(accepted(2, push("", "aaa", 1)))
		if (a.In("acme").Fixing != nil) != c.fixing || a.Failed == c.fixing {
			t.Fatalf("fix Ticket %s: fixing %v, failed %v; want fixing %v", c.state, a.In("acme").Fixing, a.Failed, c.fixing)
		}
	}
}
