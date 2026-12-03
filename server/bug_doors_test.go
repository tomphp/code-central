package server_test

import (
	"testing"

	"github.com/tomoram/code-central/api"
)

// Reporting a Bug (code-central-1401). The Project's Bugs Spec is acme-4,
// so the Bug is acme-5.
func init() {
	cases["submit_bug"] = opCase{
		ok: call{
			mcp:  map[string]any{"text": "Login fails\n\nAfter a password reset."},
			http: httpCall{"POST", "/api/p/acme/submit_bug", `{"text":"Login fails\n\nAfter a password reset."}`},
			cli:  []string{"--text", "Login fails\n\nAfter a password reset."},
		},
		check: ticketAcknowledgement("acme-5", "Ready", "title", "state", "spec", "labels", "description", "moves", "claimable"),
		full: func(t *testing.T, out map[string]any) {
			field("id", "acme-5")(t, out)
			field("title", "Login fails")(t, out)
			field("state", "Ready")(t, out)
			sp, _ := out["spec"].(map[string]any)
			field("id", "acme-4")(t, sp)
			field("title", "Bugs")(t, sp)
			field("description", "Login fails\n\nAfter a password reset.")(t, out)
			labels("bug")(t, out)
		},
		bad: call{
			mcp:  map[string]any{"text": "  "},
			http: httpCall{"POST", "/api/p/acme/submit_bug", `{"text":"  "}`},
			cli:  []string{"--text", "  "},
		},
		code: api.Invalid,
	}
}
