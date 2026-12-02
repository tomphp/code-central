package searchindex_test

import (
	"sync/atomic"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/core/coretest"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/search"
	"github.com/tomoram/code-central/store"
)

func TestANewProjectsRecordsAreSearchableFromItsFirstWrite(t *testing.T) {
	f, s := shared(t)
	s.other(t, func(w store.Writer) error { return w.PutProject(domain.Project{Key: "zoo", DisplayName: "Zoo"}) })
	s.other(t, func(w store.Writer) error { return w.PutSpec("zoo", domain.Spec{Number: 1, Title: "Walrus"}) })
	s.deliver(store.Change{Project: "zoo", Type: events.ProjectChanged})
	hits := f.Search(t, "zoo", api.SearchInput{Query: "walrus"})
	if len(hits) != 1 {
		t.Fatalf("Hits = %+v, want zoo-1", hits)
	}
	wantHit(t, hits[0], "zoo-1", search.FieldTitle)
}

func TestAnImportsRecordsAreSearchableOnceItLands(t *testing.T) {
	f := coretest.New(t)
	f.Project(t, "acme")
	f.Core.SearchIndex().Settle()
	payload := api.ImportPayload{
		Specs:   []api.ImportSpec{{Source: ".scratch/zoo/", Title: "Zoo"}},
		Tickets: []api.ImportTicket{{Source: ".scratch/zoo/issues/01-walrus.md", Spec: ".scratch/zoo/", Title: "Feed the walrus"}},
	}
	if _, err := f.Core.Import(ctx, "acme", api.ImportInput{Payload: payload}); err != nil {
		t.Fatal(err)
	}
	wantHit(t, only(t, f, "walrus"), "acme-2", search.FieldTitle)
	wantHit(t, only(t, f, "zoo"), "acme-1", search.FieldTitle)
}

// retitleBehindTheBack retitles Ticket acme-2 as the other service, whose
// notice is missed.
func retitleBehindTheBack(t *testing.T, s *sharedStore, title string) {
	t.Helper()
	s.other(t, func(w store.Writer) error {
		ticket, _ := w.Ticket("acme", 2)
		ticket.Title = title
		return w.PutTicket("acme", ticket)
	})
}

func TestAMissedNoticesProjectChangeReindexesTheProject(t *testing.T) {
	f, s := shared(t)
	retitleBehindTheBack(t, s, "Walrus form")
	s.deliver(store.Change{Project: "acme", Type: events.ProjectChanged, Wakes: true})
	wantHit(t, only(t, f, "walrus"), "acme-2", search.FieldTitle)
}

func TestAProjectChangePublishedToTheBusReindexesNothing(t *testing.T) {
	f, s := shared(t)
	retitleBehindTheBack(t, s, "Walrus form")
	f.Core.Events().Publish(events.Event{Type: events.ProjectChanged, Project: "acme"})
	if h := f.Search(t, "acme", api.SearchInput{Query: "walrus"}); len(h) != 0 {
		t.Errorf("Hits = %+v, want none", h)
	}
}

// heldReindex is a sharedStore whose whole-Project reads, once hold is
// set, each say so on reached and wait for hold to close before the
// Indexer puts what they read.
type heldReindex struct {
	*sharedStore
	hold, reached chan struct{}
	reads         atomic.Int32
}

func (s *heldReindex) View(fn func(store.Reader) error) error {
	r := &specLister{}
	err := s.sharedStore.View(func(inner store.Reader) error {
		r.Reader = inner
		return fn(r)
	})
	if r.listed && s.hold != nil {
		s.reads.Add(1)
		s.reached <- struct{}{}
		<-s.hold
	}
	return err
}

type specLister struct {
	store.Reader
	listed bool
}

func (r *specLister) FindSpecs(key string, filter store.SpecFilter) []domain.Spec {
	r.listed = true
	return r.Reader.FindSpecs(key, filter)
}

func TestProjectReindexesAreCoalescedAndSearchAnswersMeanwhile(t *testing.T) {
	s := &heldReindex{sharedStore: &sharedStore{Store: store.NewMemory()}}
	f := coretest.On(s, clock.NewFake(coretest.T0))
	f.Project(t, "acme")
	f.Spec(t, "acme", "Login")
	f.Ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: "Form"})
	f.Core.SearchIndex().Settle()
	s.hold, s.reached = make(chan struct{}), make(chan struct{}, 1)

	retitleBehindTheBack(t, s.sharedStore, "Walrus form")
	missed := store.Change{Project: "acme", Type: events.ProjectChanged}
	s.deliver(missed)
	<-s.reached
	for range 5 {
		s.deliver(missed)
	}
	res, err := f.Core.SearchIndex().Search(ctx, "acme", api.SearchInput{Query: "form"})
	if err != nil || len(res.Hits) != 1 || res.Hits[0].Title != "Form" {
		t.Errorf("search during the re-index = %+v, %v; want acme-2 as it stood", res.Hits, err)
	}
	close(s.hold)
	f.Core.SearchIndex().Settle()

	if n := s.reads.Load(); n != 2 {
		t.Errorf("re-indexed acme %d times, want 2: the running one and the rest coalesced", n)
	}
	wantHit(t, only(t, f, "walrus"), "acme-2", search.FieldTitle)
}
