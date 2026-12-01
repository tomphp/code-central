package server_test

import (
	"testing"

	"github.com/tomoram/code-central/api"
)

// Parallel Turns (Spec code-central-1319): set_parallel_turns is the
// human's, so HTTP only.
func init() {
	cases["set_parallel_turns"] = opCase{
		ok:    call{http: setParallelTurns(`{"parallel_turns":5}`)},
		check: acknowledgement("acme", "parallel_turns"),
		full: func(t *testing.T, out map[string]any) {
			if out["parallel_turns"] != float64(5) {
				t.Fatalf("parallel_turns = %v, want 5", out["parallel_turns"])
			}
		},
		bad:  call{http: setParallelTurns(`{"parallel_turns":21}`)},
		code: api.Invalid,
	}
}

func setParallelTurns(body string) httpCall {
	return httpCall{"POST", "/api/p/acme/set_parallel_turns", body}
}
