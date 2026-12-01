package ci_test

import (
	"fmt"
	"reflect"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
)

// enteredAt is t having entered its State at minute m.
func enteredAt(m int, t domain.Ticket) domain.Ticket {
	t.Head.Entered = at(m)
	return t
}

// unfinished is r with no finish reported.
func unfinished(r domain.CIRun) domain.CIRun {
	r.Finished = time.Time{}
	return r
}

// item is an Item as a test reads it: its reason, Name@commit, the
// numbers of the Tickets it lists and the minute it waits since.
type item struct {
	reason  api.NeedsMeReason
	at      string
	tickets []int
	since   int
}

func items(list []ci.Item) []item {
	var out []item
	for _, it := range list {
		got := item{reason: it.Reason, at: it.Repository + "@" + it.Commit, since: int(it.Since.Sub(t0).Minutes())}
		for _, t := range it.Tickets {
			got.tickets = append(got.tickets, t.Number)
		}
		out = append(out, got)
	}
	return out
}

func TestCIItemsAreOnePerRepositoryCommitAndReason(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name  string
		repos []ci.Repository
		runs  []domain.CIRun
		now   int
		// responses are the Project's, none by default.
		responses []domain.CIResponse
		tickets   []domain.Ticket
		want      []item
	}{
		{
			name:    "Tickets sharing a commit, earliest accepted first",
			runs:    failing("aaa"),
			tickets: []domain.Ticket{enteredAt(3, accepted(2, push("", "aaa", 4))), enteredAt(1, accepted(3, push("", "aaa", 4)))},
			want:    []item{{api.ReasonCIFailed, "acme@aaa", []int{3, 2}, 5}},
		},
		{
			name:    "accepted together, in number order",
			runs:    failing("aaa"),
			tickets: []domain.Ticket{enteredAt(1, accepted(3, push("", "aaa", 4))), enteredAt(1, accepted(2, push("", "aaa", 4)))},
			want:    []item{{api.ReasonCIFailed, "acme@aaa", []int{2, 3}, 5}},
		},
		{
			name:    "two commits, in order of their first Ticket",
			runs:    failing("aaa", "bbb"),
			tickets: []domain.Ticket{enteredAt(2, accepted(2, push("", "aaa", 4))), enteredAt(1, accepted(3, push("", "bbb", 4))), enteredAt(3, accepted(4, push("", "aaa", 4)))},
			want:    []item{{api.ReasonCIFailed, "acme@bbb", []int{3}, 5}, {api.ReasonCIFailed, "acme@aaa", []int{2, 4}, 5}},
		},
		{
			name:    "a failure no run says when it finished, since the earliest push",
			runs:    []domain.CIRun{unfinished(run(1, "aaa", domain.CIFailure, 5))},
			tickets: []domain.Ticket{enteredAt(1, accepted(2, push("", "aaa", 4))), enteredAt(2, accepted(3, push("", "aaa", 2)))},
			want:    []item{{api.ReasonCIFailed, "acme@aaa", []int{2, 3}, 2}},
		},
		{
			name:    "a cancelled commit",
			runs:    []domain.CIRun{run(1, "aaa", domain.CICancelled, 6)},
			tickets: []domain.Ticket{accepted(2, push("", "aaa", 4))},
			want:    []item{{api.ReasonCICancelled, "acme@aaa", []int{2}, 6}},
		},
		{
			name:    "an unavailable commit, since the earliest push",
			repos:   []ci.Repository{{Name: "acme", Policy: gate, Tracked: true}},
			now:     30,
			tickets: []domain.Ticket{enteredAt(1, accepted(2, push("", "aaa", 4))), enteredAt(2, accepted(3, push("", "aaa", 2)))},
			want:    []item{{api.ReasonCIUnavailable, "acme@aaa", []int{2, 3}, 2}},
		},
		{
			name:    "a Ticket failing in two Repositories, listed in each",
			repos:   []ci.Repository{watched("acme", gate), watched("web", gate)},
			runs:    []domain.CIRun{in("web", run(1, "aaa", domain.CIFailure, 5)), run(2, "aaa", domain.CIFailure, 6)},
			tickets: []domain.Ticket{accepted(2, push("web", "aaa", 1), push("", "aaa", 2))},
			want:    []item{{api.ReasonCIFailed, "acme@aaa", []int{2}, 6}, {api.ReasonCIFailed, "web@aaa", []int{2}, 5}},
		},
		{
			name:    "a later commit passing",
			runs:    append(failing("aaa"), run(2, "bbb", domain.CISuccess, 6)),
			tickets: []domain.Ticket{accepted(2, push("", "aaa", 1), push("", "bbb", 2))},
		},
		{
			name:      "an earlier commit's Land anyway",
			runs:      failing("aaa", "bbb"),
			responses: []domain.CIResponse{{Commit: "aaa", LandAnyway: at(7)}},
			tickets:   []domain.Ticket{accepted(2, push("", "aaa", 1), push("", "bbb", 2))},
			want:      []item{{api.ReasonCIFailed, "acme@bbb", []int{2}, 5}},
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repos := c.repos
			if repos == nil {
				repos = []ci.Repository{watched("acme", gate)}
			}
			f := facts(max(c.now, 10), repos...)
			f.Runs, f.Tickets, f.Project.CIResponses = c.runs, c.tickets, c.responses
			got := items(ci.Derive(f).Items(c.tickets).List)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("items %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestAnItemCarriesItsReasonsDetailAndResult(t *testing.T) {
	t.Parallel()
	f := facts(10, watched("acme", gate))
	f.Runs = []domain.CIRun{workflow("lint.yml", run(1, "aaa", domain.CIFailure, 5)), run(2, "aaa", domain.CIFailure, 5)}
	it := ci.Derive(f).Items([]domain.Ticket{accepted(2, push("", "aaa", 1))}).List[0]
	want := &api.CIFailureSummary{Commit: "aaa", Workflows: []string{"ci.yml", "lint.yml"}}
	if !reflect.DeepEqual(it.Failure, want) || it.Unavailable != nil || it.Result != api.CIFailed {
		t.Fatalf("item failure %+v, unavailable %+v, result %q; want %+v, none, failed", it.Failure, it.Unavailable, it.Result, want)
	}
}

func TestATicketsItemsAreOnePerRepositoryInLandingOrder(t *testing.T) {
	t.Parallel()
	f := facts(10, watched("acme", gate), watched("web", gate))
	f.Runs = []domain.CIRun{in("web", run(1, "aaa", domain.CIFailure, 5)), run(2, "bbb", domain.CICancelled, 6)}
	asked, other := accepted(2, push("web", "aaa", 1), push("", "bbb", 2)), accepted(3, push("", "ccc", 2))
	is := ci.Derive(f).Items([]domain.Ticket{other, asked})
	var got []string
	for _, it := range is.Of(asked) {
		got = append(got, fmt.Sprintf("%s %s@%s", it.Reason, it.Repository, it.Commit))
	}
	if want := []string{"ci_cancelled acme@bbb", "ci_failed web@aaa"}; !reflect.DeepEqual(got, want) {
		t.Fatalf("items %v, want %v", got, want)
	}
	if len(is.Of(other)) != 0 {
		t.Fatalf("Ticket 3's items %+v, want none", is.Of(other))
	}
}
