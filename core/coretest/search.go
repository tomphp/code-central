package coretest

import (
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// HeldBuild is s with the Search Index's build held until release is
// closed: a View that lists the Projects, as only the build does, waits
// once it has let go of the Store, so writes go on meanwhile.
func HeldBuild(s store.Store, release <-chan struct{}) store.Store {
	return heldStore{s, release}
}

type heldStore struct {
	store.Store
	release <-chan struct{}
}

func (s heldStore) View(fn func(store.Reader) error) error {
	r := &listingReader{}
	err := s.Store.View(func(inner store.Reader) error {
		r.Reader = inner
		return fn(r)
	})
	if r.listed {
		<-s.release
	}
	return err
}

type listingReader struct {
	store.Reader
	listed bool
}

func (r *listingReader) Projects() []domain.Project {
	r.listed = true
	return r.Reader.Projects()
}

// Search is search on key for in, once every write so far is in the
// Search Index.
func (f Fixture) Search(t *testing.T, key string, in api.SearchInput) []api.SearchHit {
	t.Helper()
	f.Core.SearchIndex().Settle()
	res, err := f.Core.SearchIndex().Search(Ctx, key, in)
	if err != nil {
		t.Fatalf("search %q: %v", in.Query, err)
	}
	return res.Hits
}
