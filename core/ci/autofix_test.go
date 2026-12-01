package ci_test

import (
	"testing"

	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
)

// autoFix is auto fix Ticket n, in state, opened for commit in the Home
// Repository and covering covers.
func autoFix(n int, state domain.State, commit string, covers ...int) domain.Ticket {
	return domain.Ticket{Number: n, State: state, AutoFix: &domain.AutoFixMark{Attempt: 1, Commit: commit, Covers: covers}}
}

// failing are runs failing each of commits, finished at minute 5.
func failing(commits ...string) []domain.CIRun {
	var runs []domain.CIRun
	for i, c := range commits {
		runs = append(runs, run(int64(i+1), c, domain.CIFailure, 5))
	}
	return runs
}

// carried is Ticket n Accepted, having pushed aaa, the commit auto fix
// Ticket 9 was opened for, and then bbb, carrying aaa's failure.
func carried(n int) domain.Ticket {
	return accepted(n, push("", "aaa", 1), push("", "bbb", 2))
}

func TestAnOpenAutoFixTicketCoversALaterCommitCarryingTheFailureItWasOpenedFor(t *testing.T) {
	inWeb := autoFix(9, domain.InProgress, "aaa", 2)
	inWeb.AutoFix.Repository = "web"
	listedFix := accepted(9, push("", "ccc", 3))
	listedFix.AutoFix = &domain.AutoFixMark{Attempt: 1, Commit: "aaa", Covers: []int{2}}
	cases := []struct {
		name    string
		asked   domain.Ticket
		tickets []domain.Ticket
		runs    []domain.CIRun
		want    int
	}{
		{name: "a later commit carrying it", asked: carried(2), tickets: []domain.Ticket{carried(2), autoFix(9, domain.InProgress, "aaa", 2)}, runs: failing("aaa", "bbb"), want: 9},
		{name: "a Ready fix Ticket", asked: carried(2), tickets: []domain.Ticket{carried(2), autoFix(9, domain.Ready, "aaa", 2)}, runs: failing("aaa", "bbb"), want: 9},
		{name: "a Cancelled fix Ticket", asked: carried(2), tickets: []domain.Ticket{carried(2), autoFix(9, domain.Cancelled, "aaa", 2)}, runs: failing("aaa", "bbb")},
		{name: "a Done fix Ticket", asked: carried(2), tickets: []domain.Ticket{carried(2), autoFix(9, domain.Done, "aaa", 2)}, runs: failing("aaa", "bbb")},
		{name: "a Ticket it doesn't cover", asked: carried(2), tickets: []domain.Ticket{carried(2), autoFix(9, domain.InProgress, "aaa", 3)}, runs: failing("aaa", "bbb")},
		{name: "the commit it was opened for", asked: accepted(2, push("", "aaa", 1)), tickets: []domain.Ticket{accepted(2, push("", "aaa", 1)), autoFix(9, domain.InProgress, "aaa", 2)}, runs: failing("aaa")},
		{name: "opened in another Repository", asked: carried(2), tickets: []domain.Ticket{carried(2), inWeb}, runs: failing("aaa", "bbb")},
		{
			name:    "a commit listing the fix Ticket itself",
			asked:   accepted(2, push("", "aaa", 1), push("", "ccc", 3)),
			tickets: []domain.Ticket{accepted(2, push("", "aaa", 1), push("", "ccc", 3)), listedFix},
			runs:    failing("aaa", "ccc"),
		},
		{
			name:    "the covered Ticket's pushes as the facts have them, not as asked",
			asked:   carried(2),
			tickets: []domain.Ticket{accepted(2, push("", "aaa", 1)), autoFix(9, domain.InProgress, "aaa", 2)},
			runs:    failing("aaa", "bbb"),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := facts(10, watched("acme", gate))
			f.Tickets, f.Runs = c.tickets, c.runs
			a := ci.Derive(f).Ticket(c.asked)
			rc := a.In("acme")
			if got := coveringNumber(rc); got != c.want {
				t.Fatalf("covered by %d, want %d", got, c.want)
			}
			if a.Failed != (c.want == 0) {
				t.Fatalf("failed %v, want failed only while nothing covers it", a.Failed)
			}
		})
	}
}

func coveringNumber(rc *ci.RepositoryAnswers) int {
	if rc.Covering == nil {
		return 0
	}
	return rc.Covering.Number
}

func TestWhereChainsMeetOnACommitEachTicketIsCoveredByTheFixTicketCoveringIt(t *testing.T) {
	two := accepted(2, push("", "aaa", 1), push("", "ddd", 4))
	three := accepted(3, push("", "ccc", 2), push("", "ddd", 4))
	four := accepted(4, push("", "ddd", 4))
	f := facts(10, watched("acme", gate))
	f.Tickets = []domain.Ticket{two, three, four, autoFix(9, domain.InProgress, "aaa", 2), autoFix(10, domain.InProgress, "ccc", 3)}
	f.Runs = failing("aaa", "ccc", "ddd")
	d := ci.Derive(f)
	for _, c := range []struct {
		ticket domain.Ticket
		want   int
	}{{two, 9}, {three, 10}, {four, 9}} {
		if got := coveringNumber(d.Ticket(c.ticket).In("acme")); got != c.want {
			t.Errorf("Ticket %d covered by %d, want %d", c.ticket.Number, got, c.want)
		}
	}
}
