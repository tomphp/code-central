package server_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/codecentraltest"
	"github.com/tomoram/code-central/core/coretest"
	"github.com/tomoram/code-central/core/searchindex"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

func TestASearchBeforeTheIndexIsBuiltIsUnavailable(t *testing.T) {
	release := make(chan struct{})
	defer close(release)
	srv := codecentraltest.NewServer(t, codecentraltest.WithStore(func(s store.Store) store.Store {
		return coretest.HeldBuild(s, release)
	}))
	if _, err := srv.Client.CreateProject(context.Background(), api.CreateProjectInput{Key: "acme", DisplayName: "Acme"}); err != nil {
		t.Fatal(err)
	}
	n := srv.Clock.Waiters()
	type answer struct {
		status int
		body   []byte
	}
	done := make(chan answer, 1)
	go func() {
		status, body := httpDo(t, srv, httpCall{"GET", "/api/p/acme/search?query=login", ""})
		done <- answer{status, body}
	}()
	srv.Clock.BlockUntil(n + 1)
	srv.Clock.Advance(searchindex.BuildWait)
	got := <-done
	if got.status != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503: %s", got.status, got.body)
	}
	if e := errorJSON(t, got.body, api.IndexBuilding); e.Message != "The Search Index is still building; try again in a moment." {
		t.Fatalf("message %q", e.Message)
	}
}

func TestEverySearchFilterCrossesHTTP(t *testing.T) {
	ctx := context.Background()
	srv := newServer(t)
	for _, id := range []api.Ref{"acme-2", "acme-3"} {
		if _, err := srv.Client.AddLabels(ctx, "acme", api.LabelsInput{Target: id, Labels: []string{"ui"}}); err != nil {
			t.Fatal(err)
		}
	}
	settledIndex(t, srv)
	open := false
	got, err := srv.Client.Search(ctx, "acme", api.SearchInput{
		Query: "login", Kind: api.RecordTicket, State: []domain.State{domain.Draft, domain.Ready},
		Labels: []string{"ui"}, Finished: &open, Limit: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Hits) != 1 || got.Hits[0].Kind != api.RecordTicket {
		t.Fatalf("hits %+v, want one Ticket", got.Hits)
	}
}

func TestASearchLimitMustBeAWholeNumber(t *testing.T) {
	srv := newServer(t)
	if e := httpRejected(t, srv, httpCall{"GET", "/api/p/acme/search?query=login&limit=many", ""}, api.Invalid); e.Field != "limit" {
		t.Fatalf("field %q, want limit", e.Field)
	}
}
