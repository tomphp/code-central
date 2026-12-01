package core_test

import (
	"reflect"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/store"
)

// A CI story (Spec code-central-1307) is a Project set up once, then
// steps through core's public CI operations. Each step asserts the CI
// results it names, the Tickets it told, in the order they were told,
// and the Fix Ticket it opened.
type ciStory struct {
	name string
	// autoFix is Auto-fix's limit; 0 leaves Auto-fix off.
	autoFix int
	steps   []ciStep
}

type ciStep struct {
	name string
	do   func(t *testing.T, f fixture)
	// told are the Tickets the step sent ticket.changed for, in order.
	told    []string
	results map[string]api.CIResult
	opened  *openedFix
}

// openedFix is a Fix Ticket a step opened, or recorded, for the CI
// failure of failed. Its comment on failed is Auto-fix's, as the
// integration Actor, when it is marked, and the human's when not.
type openedFix struct {
	id, spec, title string
	mark            *api.AutoFixMarkView
	failed, comment string
}

// firstFix is the Fix Ticket Auto-fix opens for the first failure of
// acme-5's commit abc123.
func firstFix() *openedFix {
	return &openedFix{id: "acme-10", spec: "acme-9", title: "Fix the CI failure of acme-5: First", failed: "acme-5",
		mark:    &api.AutoFixMarkView{Attempt: 1, Commit: "abc123", Covers: []string{"acme-5"}},
		comment: "New fix Ticket: acme-10 fixes this CI failure forward; acme-5 stays Accepted and lands when a later commit passes CI."}
}

// ciStoryWorld is trackedWorld, over a fixWatchingStore, with acme-5 and
// acme-6 (on Spec acme-1) and acme-8 (on Spec acme-7) Accepted a minute
// apart, in that order, and nothing pushed.
func ciStoryWorld(t *testing.T) fixture {
	t.Helper()
	f := trackedWorldOn(t, fixWatchingFixture())
	for _, n := range []int{5, 6, 8} {
		f.moveTo(t, n, domain.Accepted)
		f.clock.Advance(time.Minute)
	}
	return f
}

func (s ciStory) run(t *testing.T) {
	t.Helper()
	f := ciStoryWorld(t)
	if s.autoFix > 0 {
		f.autoFixOn(t, s.autoFix)
	}
	for _, step := range s.steps {
		if got := f.ticketsTold(t, func() { step.do(t, f) }); !reflect.DeepEqual(got, step.told) {
			t.Fatalf("%s: told %v, want %v", step.name, got, step.told)
		}
		for id, want := range step.results {
			if got := f.getTicket(t, id).CIResult; got != want {
				t.Errorf("%s: %s CI result %q, want %q", step.name, id, got, want)
			}
		}
		if step.opened != nil {
			f.wantOpened(t, step.name, *step.opened)
		}
	}
}

// ticketsTold are the Tickets do sent ticket.changed for, in the order
// it sent them.
func (f fixture) ticketsTold(t *testing.T, do func()) []string {
	t.Helper()
	var told []string
	for _, e := range f.noticesSent(t, do) {
		if e.Type == events.TicketChanged {
			told = append(told, e.ID)
		}
	}
	return told
}

func (f fixture) wantOpened(t *testing.T, step string, want openedFix) {
	t.Helper()
	fix := f.getTicket(t, want.id)
	if fix.State != domain.Ready || fix.Spec.ID != want.spec || fix.Title != want.title || !reflect.DeepEqual(fix.AutoFix, want.mark) {
		t.Errorf("%s: %s is %s %q on %q marked %+v, want Ready %q on %q marked %+v", step, want.id, fix.State, fix.Title, fix.Spec.ID, fix.AutoFix, want.title, want.spec, want.mark)
	}
	by := api.Human
	if want.mark != nil {
		by = api.Integration
	}
	comments := f.getTicket(t, want.failed).Comments
	if len(comments) == 0 || comments[len(comments)-1].Body != want.comment || comments[len(comments)-1].Actor != string(by) {
		t.Errorf("%s: %s comments %+v, want the last %q by %s", step, want.failed, comments, want.comment, by)
	}
}

func push(ticket, commit string) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) { f.pushed(t, ticket, commit) }
}

func moveTo(n int, state domain.State) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) { f.moveTo(t, n, state) }
}

func landing(l domain.Landing) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) { f.landing(t, l) }
}

// pushRefused pushes commit for ticket, which only an Accepted or In
// Review Ticket may report.
func pushRefused(ticket, commit string) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) {
		_, err := f.core.ReportPushedCommit(ctx, "acme", api.ReportPushedCommitInput{Ticket: api.Ref(ticket), Commit: commit})
		notAllowed(t, err)
	}
}

// ciRunOn reports run id on commit, tracked against ticket, as status
// and conclusion.
func ciRunOn(id int64, commit, ticket string, status domain.CIRunStatus, conclusion domain.CIConclusion) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) { f.ciRun(t, id, "ci.yml", commit, ticket, status, conclusion) }
}

// storedFailedRun stores run id failed on commit, tracked against Ticket
// ticket, straight into the store: reporting it would sweep, and the
// story needs a failure no sweep has seen yet.
func storedFailedRun(id int64, commit string, ticket int) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) {
		at := f.clock.Now()
		err := f.store.Update(func(w store.Writer) error {
			return w.PutCIRuns("acme", append(w.CIRuns("acme"), domain.CIRun{ID: id, Attempt: 1, Workflow: "ci.yml", Name: "ci.yml",
				Branch: "main", Commit: commit, Status: domain.CICompleted, Conclusion: domain.CIFailure, Started: at, Finished: at,
				URL: "https://github.com/acme/web/actions/runs/1", Ticket: ticket}))
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}

func cancel(ticket string) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) {
		if _, err := f.core.Cancel(human, "acme", api.CancelInput{Ticket: api.Ref(ticket)}); err != nil {
			t.Fatal(err)
		}
	}
}

func autoFixOn(limit int) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) { f.autoFixOn(t, limit) }
}

func landAnyway(ticket string) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) {
		if _, err := f.core.LandAnyway(human, "acme", api.CIResponseInput{Ticket: api.Ref(ticket)}); err != nil {
			t.Fatal(err)
		}
	}
}

func rerun(ticket string) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) {
		if _, err := f.core.RerunCI(human, "acme", api.CIResponseInput{Ticket: api.Ref(ticket)}); err != nil {
			t.Fatal(err)
		}
	}
}

func newFixTicket(ticket string) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) {
		if _, err := f.core.NewFixTicket(human, "acme", api.NewFixTicketInput{Ticket: api.Ref(ticket), Note: "ci.yml failed"}); err != nil {
			t.Fatal(err)
		}
	}
}

// newFixTicketRefused asks for a second fix Ticket for a commit that has one.
func newFixTicketRefused(ticket string) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) {
		_, err := f.core.NewFixTicket(human, "acme", api.NewFixTicketInput{Ticket: api.Ref(ticket), Note: "again"})
		notAllowed(t, err)
	}
}

// ciTracking turns CI Tracking on or off, leaving Push on.
func ciTracking(on bool) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) {
		err := f.store.Update(func(w store.Writer) error {
			p, _ := w.Project("acme")
			p.CI.Tracking = on
			return w.PutProject(p)
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
