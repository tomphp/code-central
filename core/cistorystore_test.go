package core_test

import (
	"testing"

	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/core/coretest"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// fixWatchingStore is a Store that runs then once, after the next Update
// that writes a Ticket marked by Auto-fix, so a story can change an item
// between its Fix Ticket's write and its response's.
type fixWatchingStore struct {
	store.Store
	then func()
}

func (s *fixWatchingStore) Update(fn func(store.Writer) error) error {
	var w fixWatchingWriter
	err := s.Store.Update(func(inner store.Writer) error {
		w = fixWatchingWriter{Writer: inner}
		return fn(&w)
	})
	if then := s.then; err == nil && w.wroteFix && then != nil {
		s.then = nil
		then()
	}
	return err
}

// fixWatchingWriter is a Writer that notes whether its Update wrote a
// Ticket marked by Auto-fix.
type fixWatchingWriter struct {
	store.Writer
	wroteFix bool
}

func (w *fixWatchingWriter) PutTicket(project string, t domain.Ticket, parts ...store.Part) error {
	w.wroteFix = w.wroteFix || t.AutoFix != nil
	return w.Writer.PutTicket(project, t, parts...)
}

// fixWatchingFixture is a fixture over an empty fixWatchingStore.
func fixWatchingFixture() fixture {
	return fixtureOf(coretest.On(&fixWatchingStore{Store: store.NewMemory()}, clock.NewFake(coretest.T0)))
}

// afterFixTicket runs then once, as soon as the next Auto-fix Fix Ticket
// is written, before it is recorded on its commit's response.
func afterFixTicket(then func(*testing.T, fixture)) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) {
		f.store.(*fixWatchingStore).then = func() { then(t, f) }
	}
}

// storedFixTicket stores a Ready Fix Ticket on Spec spec carrying mark,
// straight into the store, as a crash between its write and its
// response's leaves it.
func storedFixTicket(spec int, title string, mark domain.AutoFixMark) func(*testing.T, fixture) {
	return func(t *testing.T, f fixture) {
		err := f.store.Update(func(w store.Writer) error {
			return w.PutTicket("acme", domain.Ticket{Number: w.NextNumber("acme"), Title: title, State: domain.Ready, Spec: spec,
				Created: f.clock.Now(), Updated: f.clock.Now(), AutoFix: &mark})
		})
		if err != nil {
			t.Fatal(err)
		}
	}
}
