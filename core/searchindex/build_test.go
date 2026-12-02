package searchindex_test

import (
	"bytes"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/core/coretest"
	"github.com/tomoram/code-central/core/searchindex"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// heldStore holds the build: its Readers' Projects, which only the build
// lists, waits for release.
type heldStore struct {
	store.Store
	release chan struct{}
}

func (s heldStore) View(fn func(store.Reader) error) error {
	return s.Store.View(func(r store.Reader) error { return fn(heldReader{r, s.release}) })
}

type heldReader struct {
	store.Reader
	release chan struct{}
}

func (r heldReader) Projects() []domain.Project {
	<-r.release
	return r.Reader.Projects()
}

// held is a Fixture with Project acme and Spec acme-1 "Walrus", whose
// build waits until release is closed.
func held(t *testing.T) (f coretest.Fixture, release chan struct{}) {
	t.Helper()
	release = make(chan struct{})
	f = coretest.Unbuilt(heldStore{store.NewMemory(), release}, clock.NewFake(coretest.T0))
	f.Project(t, "acme")
	f.Spec(t, "acme", "Walrus")
	f.Core.SearchIndex().Build()
	return f, release
}

func TestASearchDuringTheBuildFailsAfterItsWait(t *testing.T) {
	f, release := held(t)
	defer close(release)
	n := f.Clock.Waiters()
	done := make(chan error, 1)
	go func() {
		_, err := f.Core.SearchIndex().Search(coretest.Ctx, "acme", api.SearchInput{Query: "walrus"})
		done <- err
	}()
	f.Clock.BlockUntil(n + 1)
	f.Clock.Advance(searchindex.BuildWait)
	coretest.WantCode(t, <-done, api.IndexBuilding, "")
}

func TestASearchDuringTheBuildAnswersOnceItEnds(t *testing.T) {
	f, release := held(t)
	n := f.Clock.Waiters()
	done := make(chan []api.SearchHit, 1)
	go func() {
		res, err := f.Core.SearchIndex().Search(coretest.Ctx, "acme", api.SearchInput{Query: "walrus"})
		if err != nil {
			t.Error(err)
		}
		done <- res.Hits
	}()
	f.Clock.BlockUntil(n + 1)
	close(release)
	if hits := <-done; len(hits) != 1 {
		t.Errorf("Hits = %+v, want acme-1", hits)
	}
}

func TestTheBuildLogsEachProjectAndTheTotal(t *testing.T) {
	f := coretest.Unbuilt(store.NewMemory(), clock.NewFake(coretest.T0))
	var log bytes.Buffer
	f.Core.SetLog(&log)
	f.Project(t, "acme")
	f.Spec(t, "acme", "Login")
	f.Ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: "Form"})
	f.Ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: "Reset"})
	f.Project(t, "empty")
	f.Core.SearchIndex().Build()
	f.Core.SearchIndex().Settle()
	want := strings.Join([]string{
		"code-central serve: search index: acme: 3 records (2 Tickets, 1 Spec) in 0ms",
		"code-central serve: search index: empty: 0 records (0 Tickets, 0 Specs) in 0ms",
		"code-central serve: search index: 3 records in 2 Projects in 0ms",
	}, "\n") + "\n"
	if log.String() != want {
		t.Errorf("log =\n%s\nwant\n%s", log.String(), want)
	}
}
