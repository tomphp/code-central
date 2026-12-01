package server_test

import (
	"context"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/codecentraltest"
	"github.com/tomoram/code-central/core"
)

// The Managed Factory (Spec code-central-1368): the human's, so HTTP only.
func init() {
	cases["set_managed_factory"] = opCase{
		ok:    call{http: managedFactoryCall("set", `{"host":"laptop","path":"/src/acme","harness_args":["--verbose"]}`)},
		check: acknowledgement("acme", "managed_factory"),
		full: func(t *testing.T, out map[string]any) {
			m, _ := out["managed_factory"].(map[string]any)
			if m["path"] != "/src/acme" || m["auto_start"] != true || m["harness"] != "claude" || m["poll_seconds"] != float64(30) {
				t.Fatalf("managed_factory = %v, want /src/acme with Auto start on and the defaults", m)
			}
		},
		bad:  call{http: managedFactoryCall("set", `{"host":"laptop","path":"src/acme"}`)},
		code: api.Invalid,
	}
	cases["remove_managed_factory"] = opCase{
		setup: withManagedFactory,
		ok:    call{http: managedFactoryCall("remove", `{}`)},
		check: acknowledgement("acme", "managed_factory"),
		full: func(t *testing.T, out map[string]any) {
			if _, ok := out["managed_factory"]; ok {
				t.Fatalf("managed_factory = %v, want none", out["managed_factory"])
			}
		},
		bad:  call{http: httpCall{"POST", "/api/p/nope/remove_managed_factory", `{}`}},
		code: api.UnknownProject,
	}
	cases["start_managed_factory"] = markCase("start", "start", func(m map[string]any) bool {
		start, _ := m["start"].(map[string]any)
		return start["service"] == "a"
	})
	cases["drain_managed_factory"] = markCase("drain", "stop", stopKind("drain"))
	cases["force_stop_managed_factory"] = markCase("force_stop", "stop", stopKind("force_stop"))
}

func markCase(op, mark string, marked func(map[string]any) bool) opCase {
	return opCase{
		setup: withManagedFactory,
		ok:    call{http: managedFactoryCall(op, `{}`)},
		check: acknowledgement("acme", "managed_factory"),
		full: func(t *testing.T, out map[string]any) {
			if m, _ := out["managed_factory"].(map[string]any); !marked(m) {
				t.Fatalf("managed_factory = %v, want its %s mark", m, mark)
			}
		},
		bad:  call{http: httpCall{"POST", "/api/p/other/" + op + "_managed_factory", `{}`}},
		code: api.ActionNotAllowed,
	}
}

func stopKind(kind string) func(map[string]any) bool {
	return func(m map[string]any) bool {
		stop, _ := m["stop"].(map[string]any)
		return stop["kind"] == kind
	}
}

// withManagedFactory sets acme's Managed Factory up on laptop, the host of
// the server's own registered service, a.
func withManagedFactory(t *testing.T, srv *codecentraltest.Server) {
	t.Helper()
	human := api.WithActor(context.Background(), api.Human)
	srv.Core.SetService(core.Service{ID: "a", Host: "laptop"})
	must(t, func() error { return srv.Core.Register(human) })
	must(t, func() error {
		_, err := srv.Core.SetManagedFactory(human, "acme", api.SetManagedFactoryInput{Host: "laptop", Path: "/src/acme"})
		return err
	})
}

func managedFactoryCall(op, body string) httpCall {
	return httpCall{"POST", "/api/p/acme/" + op + "_managed_factory", body}
}
