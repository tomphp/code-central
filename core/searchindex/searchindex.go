// Package searchindex is the Search area: the Search Index of every
// Project's Specs and Tickets, the Indexer that keeps it in step with
// their writes, and the search operation (Spec code-central-1387). It
// imports neither core nor another area.
package searchindex

import (
	"context"
	"sync"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/search"
	"github.com/tomoram/code-central/store"
)

// BuildWait is how long a search made before the Search Index is built
// waits for it, on the injected clock, before failing with
// index_building.
const BuildWait = 5 * time.Second

// SearchIndex is the Search area. Build one with New, hand Changed every
// Change the Store delivers, then Build.
type SearchIndex struct {
	f     *foundation.Foundation
	index search.Index
	// building starts the start-up build once; built is closed once it
	// has put every record.
	building sync.Once
	built    chan struct{}
	// mu guards pending and draining; settled is signalled on it when
	// the build ends and when the worker stops.
	mu      sync.Mutex
	settled *sync.Cond
	// pending is each Project's records changed and not yet re-read.
	pending map[string]map[record]bool
	// draining says the worker that re-reads pending runs.
	draining bool
}

// New returns the Search area over f, empty until Build runs.
func New(f *foundation.Foundation) *SearchIndex {
	x := &SearchIndex{f: f, index: search.NewMemory(), built: make(chan struct{}), pending: map[string]map[record]bool{}}
	x.settled = sync.NewCond(&x.mu)
	return x
}

// Search is search: the Hits for in's query in Project key, waiting up to
// BuildWait for the start-up build.
func (x *SearchIndex) Search(ctx context.Context, key string, in api.SearchInput) (api.SearchResult, error) {
	if err := x.f.Store.View(func(r store.Reader) error {
		if _, ok := r.Project(key); !ok {
			return api.UnknownProjectError(key)
		}
		return nil
	}); err != nil {
		return api.SearchResult{}, err
	}
	filters, err := filtersOf(in)
	if err != nil {
		return api.SearchResult{}, err
	}
	if err := x.awaitBuild(ctx); err != nil {
		return api.SearchResult{}, err
	}
	hits := x.index.Search(key, search.Query{Text: in.Query, Limit: in.Limit}, filters)
	out := api.SearchResult{Hits: make([]api.SearchHit, len(hits))}
	for i, h := range hits {
		out.Hits[i] = hitView(h)
	}
	return out, nil
}

func (x *SearchIndex) awaitBuild(ctx context.Context) error {
	select {
	case <-x.built:
		return nil
	default:
	}
	select {
	case <-x.built:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-x.f.Clock.After(BuildWait):
		return api.IndexBuildingError()
	}
}

func filtersOf(in api.SearchInput) (search.Filters, error) {
	f := search.Filters{Kind: search.Kind(in.Kind), Labels: in.Labels, Finished: in.Finished}
	if in.Kind != "" && in.Kind != api.RecordSpec && in.Kind != api.RecordTicket {
		return f, api.InvalidField("kind", "a kind is spec or ticket, not %q", in.Kind)
	}
	if in.Limit < 0 {
		return f, api.InvalidField("limit", "the limit is at least 1, not %d", in.Limit)
	}
	for _, s := range in.State {
		if !s.Valid() {
			return f, api.InvalidField("state", "unknown State %q", s)
		}
		f.States = append(f.States, string(s))
	}
	return f, nil
}

func hitView(h search.Hit) api.SearchHit {
	v := api.SearchHit{
		Kind: api.RecordKind(h.Kind), ID: h.ID, Title: h.Title, State: domain.State(h.State), Finished: h.Finished,
		SpecID: h.SpecID, SpecTitle: h.SpecTitle, Exact: h.Exact, Field: h.Field,
		Snippet: make([]api.SnippetSegment, len(h.Snippet)),
	}
	for i, s := range h.Snippet {
		v.Snippet[i] = api.SnippetSegment{Text: s.Text, Match: s.Match}
	}
	return v
}
