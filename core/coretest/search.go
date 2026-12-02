package coretest

import (
	"testing"

	"github.com/tomoram/code-central/api"
)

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
