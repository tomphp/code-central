package searchindex_test

import (
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/core/coretest"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/search"
	"github.com/tomoram/code-central/store"
)

// sharedStore is a Store shared with another service, over the in-memory
// fake: the test writes as that service straight to the fake, then
// delivers its Change.
type sharedStore struct {
	store.Store
	deliver func(store.Change)
}

func (s *sharedStore) Changes(deliver func(store.Change)) { s.deliver = deliver }

// other writes as the other service.
func (s *sharedStore) other(t *testing.T, write func(store.Writer) error) {
	t.Helper()
	if err := s.Store.Update(write); err != nil {
		t.Fatal(err)
	}
}

func shared(t *testing.T) (coretest.Fixture, *sharedStore) {
	t.Helper()
	s := &sharedStore{Store: store.NewMemory()}
	f := coretest.On(s, clock.NewFake(coretest.T0))
	f.Project(t, "acme")
	f.Spec(t, "acme", "Login")
	f.Ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: "Form"})
	f.Core.SearchIndex().Settle()
	return f, s
}

func TestAnotherServicesTicketChangeIsIndexed(t *testing.T) {
	f, s := shared(t)
	s.other(t, func(w store.Writer) error {
		ticket, _ := w.Ticket("acme", 2)
		ticket.Title = "Walrus form"
		return w.PutTicket("acme", ticket)
	})
	s.deliver(store.Change{Project: "acme", Type: events.TicketChanged, ID: "acme-2"})
	wantHit(t, only(t, f, "walrus"), "acme-2", search.FieldTitle)
}

func TestAnotherServicesSpecChangeIsIndexed(t *testing.T) {
	f, s := shared(t)
	s.other(t, func(w store.Writer) error {
		spec, _ := w.Spec("acme", 1)
		spec.Title = "Walrus"
		return w.PutSpec("acme", spec)
	})
	s.deliver(store.Change{Project: "acme", Type: events.SpecChanged, ID: "acme-1"})
	wantHit(t, only(t, f, "walrus"), "acme-1", search.FieldTitle)
	if h := only(t, f, "form"); h.SpecTitle != "Walrus" {
		t.Errorf("the Spec's Ticket kept its old Spec title: %+v", h)
	}
}

func TestOtherChangesAreIgnored(t *testing.T) {
	f, s := shared(t)
	s.other(t, func(w store.Writer) error {
		ticket, _ := w.Ticket("acme", 2)
		ticket.State = domain.Ready
		return w.PutTicket("acme", ticket)
	})
	for _, typ := range []string{events.OptionsChanged, events.CIChanged, events.ChatChanged} {
		s.deliver(store.Change{Project: "acme", Type: typ, ID: "acme-2"})
	}
	if h := f.Search(t, "acme", api.SearchInput{Query: "form"}); len(h) != 1 || h[0].State != domain.Draft {
		t.Errorf("Hits = %+v, want acme-2 still Draft", h)
	}
}
