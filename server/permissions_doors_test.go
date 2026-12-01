package server_test

import (
	"testing"

	"github.com/tomoram/code-central/api"
)

// Permissions (Spec code-central-1357): set_permissions is the human's
// and allow_permission_rule the Factory's, so both are HTTP only. Neither
// is an MCP tool or a CLI command, or an agent could grant itself access.
func init() {
	cases["set_permissions"] = opCase{
		ok:    call{http: setPermissions(`{"allow":["write(src/**)"],"deny":["shell(git push:*)"]}`)},
		check: acknowledgement("acme", "permissions"),
		full: func(t *testing.T, out map[string]any) {
			assertPermissionsOut(t, out, []any{"write(src/**)"}, false)
		},
		bad:  call{http: setPermissions(`{"allow":["write(/etc)"]}`)},
		code: api.Invalid,
	}
	cases["allow_permission_rule"] = opCase{
		ok:    call{http: allowPermissionRule(`{"rule":"url(go.dev)"}`)},
		check: acknowledgement("acme", "permissions"),
		full: func(t *testing.T, out map[string]any) {
			assertPermissionsOut(t, out, []any{"write", "read", "shell(git:*)", "url(go.dev)"}, false)
		},
		bad:  call{http: allowPermissionRule(`{"rule":"edit"}`)},
		code: api.Invalid,
	}
}

func assertPermissionsOut(t *testing.T, out map[string]any, allow []any, defaults bool) {
	t.Helper()
	p, _ := out["permissions"].(map[string]any)
	got, _ := p["allow"].([]any)
	if len(got) != len(allow) || p["defaults"] != defaults {
		t.Fatalf("permissions = %v, want allow %v, defaults %v", p, allow, defaults)
	}
	for i := range allow {
		if got[i] != allow[i] {
			t.Fatalf("permissions = %v, want allow %v", p, allow)
		}
	}
}

func setPermissions(body string) httpCall {
	return httpCall{"POST", "/api/p/acme/set_permissions", body}
}

func allowPermissionRule(body string) httpCall {
	return httpCall{"POST", "/api/p/acme/allow_permission_rule", body}
}
