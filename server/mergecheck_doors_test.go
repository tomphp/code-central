package server_test

import (
	"testing"

	"github.com/tomoram/code-central/api"
)

// The Merge Check (code-central-1469): set_merge_check is the human's, so
// HTTP only.
func init() {
	cases["set_merge_check"] = opCase{
		ok:    call{http: setMergeCheck(`{"on":true}`)},
		check: acknowledgement("acme", "merge_check"),
		full: func(t *testing.T, out map[string]any) {
			if out["merge_check"] != true {
				t.Fatalf("merge_check = %v, want true", out["merge_check"])
			}
		},
		bad:  call{http: setMergeCheck(`{"on":"yes"}`)},
		code: api.Invalid,
	}
}

func setMergeCheck(body string) httpCall {
	return httpCall{"POST", "/api/p/acme/set_merge_check", body}
}
