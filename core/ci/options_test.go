package ci_test

import (
	"reflect"
	"slices"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/ci"
	"github.com/tomoram/code-central/domain"
)

var (
	mergeOnly = domain.NewLandingPolicy(domain.LandingMerge, false, false, false, true, false)
	localOnly = ci.Repository{Name: "web", Policy: mergeOnly, Tracked: true, Watched: true, LocalOnly: true}
)

// offered is an option offered, chosen or not.
func offered(chosen bool) ci.Option { return ci.Option{Offered: true, Chosen: chosen} }

// refused is an option not offered, for refusal.
func refused(refusal string) ci.Option { return ci.Option{Refusal: refusal} }

// options are the four options, in the order the views list them.
func options(rerun, landAnyway, sendBack, newFix ci.Option) ci.Options {
	return ci.Options{api.OptionRerunCI: rerun, api.OptionLandAnyway: landAnyway, api.OptionSendBack: sendBack, api.OptionNewFixTicket: newFix}
}

const (
	noRerun   = "acme-2 has no failed or cancelled CI result to re-run"
	noLand    = "acme-2 has no failed or cancelled CI result to land anyway"
	noFix     = "acme-2 has no failed CI result waiting on you to fix"
	notListed = "acme-2's CI item doesn't offer Land anyway"
)

func TestEachCIOptionIsOfferedRefusedAndChosenByOneValue(t *testing.T) {
	t.Parallel()
	home := push("", "aaa", 1)
	cancelled := []domain.CIRun{run(1, "aaa", domain.CICancelled, 5)}
	cases := []struct {
		name      string
		repos     []ci.Repository
		in        string
		runs      []domain.CIRun
		now       int
		responses []domain.CIResponse
		ticket    domain.Ticket
		// others are Accepted Tickets beside ticket, sharing its commit.
		others        []domain.Ticket
		landsWithSpec bool
		// unlisted leaves ticket off its CI item, as the evaluation's
		// precedence does for a reason before CI's.
		unlisted bool
		want     ci.Options
	}{
		{
			name: "failed, listed alone under Merge + Push: every option",
			runs: failing("aaa"), ticket: accepted(2, home),
			want: options(offered(false), offered(false), offered(false), offered(false)),
		},
		{
			name: "failed, listed with another: no Send back to fix",
			runs: failing("aaa"), ticket: accepted(2, home), others: []domain.Ticket{accepted(3, home)},
			want: options(offered(false), offered(false), ci.Option{}, offered(false)),
		},
		{
			name: "failed, its work landing with its Spec's: no Send back to fix",
			runs: failing("aaa"), ticket: accepted(2, home), landsWithSpec: true,
			want: options(offered(false), offered(false), ci.Option{}, offered(false)),
		},
		{
			name: "cancelled: nothing to fix forward",
			runs: cancelled, ticket: accepted(2, home),
			want: options(offered(false), offered(false), offered(false), refused(noFix)),
		},
		{
			name:  "CI unavailable offers none",
			repos: []ci.Repository{{Name: "acme", Policy: gate, Tracked: true}}, now: 20,
			runs: []domain.CIRun{run(1, "aaa", running, 2)}, ticket: accepted(2, home),
			want: options(refused(noRerun), refused(noLand), ci.Option{}, refused(noFix)),
		},
		{
			name:   "no CI result",
			ticket: accepted(2),
			want:   options(refused(noRerun), refused(noLand), ci.Option{}, refused(noFix)),
		},
		{
			name:   "passed in one of several Repositories",
			repos:  []ci.Repository{watched("acme", gate), watched("web", gate)},
			in:     "web",
			runs:   []domain.CIRun{in("web", run(1, "aaa", domain.CISuccess, 5))},
			ticket: accepted(2, push("web", "aaa", 1)),
			want: options(refused(noRerun), refused("acme-2 has no failed or cancelled CI result in web to land anyway"),
				ci.Option{}, refused(noFix)),
		},
		{
			name: "Ready", runs: failing("aaa"), ticket: domain.Ticket{Number: 2, State: domain.Ready, PushedCommits: []domain.PushedCommit{home}},
			want: options(refused("acme-2 is Ready: only an Accepted Ticket whose CI failed has failed jobs to re-run"),
				refused("acme-2 is Ready: only an Accepted Ticket whose CI failed lands anyway"), ci.Option{},
				refused("acme-2 is Ready: only an Accepted Ticket whose CI failed gets a fix Ticket")),
		},
		{
			name: "Done", runs: failing("aaa"), ticket: domain.Ticket{Number: 2, State: domain.Done, PushedCommits: []domain.PushedCommit{home}},
			want: options(refused("acme-2 is Done: only an Accepted Ticket whose CI failed has failed jobs to re-run"),
				refused("acme-2 is Done: only an Accepted Ticket whose CI failed lands anyway"), ci.Option{},
				refused("acme-2 is Done: only an Accepted Ticket whose CI failed gets a fix Ticket")),
		},
		{
			name:  "under Pull Request",
			repos: []ci.Repository{watched("acme", pullRequest)}, runs: failing("aaa"), ticket: accepted(2, home),
			want: options(offered(false), refused("acme-2 lands by Pull Request, so your merge on the Code Host decides whether it lands, whatever its CI result"),
				offered(false), offered(false)),
		},
		{
			name:  "under Pull Request in one of several Repositories",
			repos: []ci.Repository{watched("acme", gate), watched("web", pullRequest)}, in: "web",
			runs: []domain.CIRun{in("web", run(1, "aaa", domain.CIFailure, 5))}, ticket: accepted(2, push("web", "aaa", 1)),
			want: options(offered(false), refused("acme-2 lands by Pull Request in web, so your merge on the Code Host decides whether it lands, whatever its CI result"),
				offered(false), offered(false)),
		},
		{
			name:  "under Branch",
			repos: []ci.Repository{watched("acme", branch)}, runs: failing("aaa"), ticket: accepted(2, home),
			want: options(offered(false), refused("acme-2 lands by Branch, so your merge decides whether it lands, whatever its CI result"),
				offered(false), offered(false)),
		},
		{
			name:  "local-only",
			repos: []ci.Repository{watched("acme", gate), localOnly}, in: "web",
			runs: []domain.CIRun{in("web", run(1, "aaa", domain.CIFailure, 5))}, ticket: accepted(2, push("web", "aaa", 1)),
			want: options(offered(false), refused("acme-2 lands in web once merged, whatever its CI result: web is local-only, with no Clone URL, so nothing is pushed there"),
				offered(false), offered(false)),
		},
		{
			name:  "under Merge without Push",
			repos: []ci.Repository{watched("acme", mergeOnly)}, runs: failing("aaa"), ticket: accepted(2, home),
			want: options(offered(false), refused("acme-2 lands once merged, whatever its CI result: it lands by Merge without Push there"),
				offered(false), offered(false)),
		},
		{
			name: "failed but on no CI item", runs: failing("aaa"), ticket: accepted(2, home), unlisted: true,
			want: options(refused(noRerun), refused(notListed), ci.Option{}, refused(noFix)),
		},
		{
			name: "Land anyway chosen", runs: failing("aaa"), ticket: accepted(2, home),
			responses: []domain.CIResponse{{Commit: "aaa", LandAnyway: at(6)}},
			want:      options(refused(noRerun), ci.Option{Refusal: noLand, Chosen: true}, ci.Option{}, refused(noFix)),
		},
		{
			name: "Land anyway chosen on a Done Ticket", runs: failing("aaa"),
			ticket:    domain.Ticket{Number: 2, State: domain.Done, PushedCommits: []domain.PushedCommit{home}},
			responses: []domain.CIResponse{{Commit: "aaa", LandAnyway: at(6)}},
			want: options(refused("acme-2 is Done: only an Accepted Ticket whose CI failed has failed jobs to re-run"),
				ci.Option{Refusal: "acme-2 is Done: only an Accepted Ticket whose CI failed lands anyway", Chosen: true}, ci.Option{},
				refused("acme-2 is Done: only an Accepted Ticket whose CI failed gets a fix Ticket")),
		},
		{
			name: "Re-run failed jobs chosen while it waits", runs: []domain.CIRun{run(1, "aaa", domain.CIFailure, 2)}, ticket: accepted(2, home),
			responses: rerunAsked(3),
			want:      options(ci.Option{Refusal: noRerun, Chosen: true}, refused(noLand), ci.Option{}, refused(noFix)),
		},
		{
			name: "a fix Ticket open", runs: failing("aaa"), ticket: accepted(2, home),
			responses: []domain.CIResponse{{Commit: "aaa", FixTicket: 9}}, others: []domain.Ticket{{Number: 9, State: domain.Ready}},
			want: options(refused(noRerun), refused(noLand), ci.Option{}, refused(noFix)),
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			repos := c.repos
			if repos == nil {
				repos = []ci.Repository{watched("acme", gate)}
			}
			f := facts(max(c.now, 6), repos...)
			f.Runs, f.Project.CIResponses = c.runs, c.responses
			f.Tickets = append([]domain.Ticket{c.ticket}, c.others...)
			d := ci.Derive(f)
			name := c.in
			if name == "" {
				name = "acme"
			}
			got := d.Options(c.ticket, name, itemListing(d, f.Tickets, c.ticket, name, c.unlisted), c.landsWithSpec)
			if !reflect.DeepEqual(got, c.want) {
				t.Fatalf("options\n%+v\nwant\n%+v", got, c.want)
			}
		})
	}
}

// itemListing is the CI item listing t in the Repository name among
// tickets', nil when none does or t is unlisted.
func itemListing(d *ci.Derivation, tickets []domain.Ticket, t domain.Ticket, name string, unlisted bool) *ci.Item {
	if unlisted {
		return nil
	}
	items := d.Items(tickets).Of(t)
	if i := slices.IndexFunc(items, func(it ci.Item) bool { return it.Repository == name }); i >= 0 {
		return &items[i]
	}
	return nil
}

func TestTheOfferedOptionsAreListedInTheViewsOrder(t *testing.T) {
	t.Parallel()
	os := options(offered(false), ci.Option{}, offered(false), offered(true))
	if got, want := os.Offered(), []api.CIFailureOption{api.OptionRerunCI, api.OptionSendBack, api.OptionNewFixTicket}; !slices.Equal(got, want) {
		t.Fatalf("offered %v, want %v", got, want)
	}
	if got := options(ci.Option{}, ci.Option{}, ci.Option{}, ci.Option{}).Offered(); got == nil || len(got) != 0 {
		t.Fatalf("none offered is %#v, want an empty list", got)
	}
}
