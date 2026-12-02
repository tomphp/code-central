package server_test

import (
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/codecentraltest"
)

// Search (Spec code-central-1387) through every door.
func init() {
	cases["search"] = opCase{
		setup: settledIndex,
		ok: call{
			mcp:  map[string]any{"query": "login form"},
			http: httpCall{"GET", "/api/p/acme/search?query=login+form", ""},
			cli:  []string{"login", "form"},
		},
		check: func(t *testing.T, out map[string]any) {
			t.Helper()
			hits, _ := out["hits"].([]any)
			if len(hits) == 0 {
				t.Fatalf("no hits in %v", out)
			}
			field("id", "acme-2")(t, hits[0].(map[string]any))
		},
		cliText: func(t *testing.T, out string) {
			t.Helper()
			const want = "acme-2  Draft  Login form  (title)\n    Login form\n"
			if len(out) < len(want) || out[:len(want)] != want {
				t.Fatalf("printed\n%s\nwant it to start\n%s", out, want)
			}
		},
		bad: call{
			mcp:  map[string]any{"query": "login", "kind": "bogus"},
			http: httpCall{"GET", "/api/p/acme/search?query=login&kind=bogus", ""},
			cli:  []string{"login", "--kind", "bogus"},
		},
		code: api.Invalid,
	}
}

// settledIndex waits until the Search Index holds the seeded records.
func settledIndex(t *testing.T, srv *codecentraltest.Server) {
	srv.Core.SearchIndex().Settle()
}
