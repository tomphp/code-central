package server_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"testing"

	"github.com/tomoram/code-central/api"
)

// The phone (Spec code-central-1446): the human's, so HTTP only.
func init() {
	cases["get_phone"] = opCase{
		ok:    call{http: httpCall{"GET", "/api/phone", ""}},
		check: pushField("on", false),
		bad:   call{http: httpCall{"GET", "/api/phone?colour=red", ""}},
		code:  api.Invalid,
	}
	cases["set_push_subscription"] = opCase{
		ok:    call{http: httpCall{"POST", "/api/set_push_subscription", pushSubscriptionBody("https://push.example/a", "iPhone")}},
		check: pushField("device", "iPhone"),
		bad:   call{http: httpCall{"POST", "/api/set_push_subscription", `{"subscription":{"endpoint":"http://push.example/a"}}`}},
		code:  api.Invalid,
	}
	cases["clear_push_subscription"] = opCase{
		ok:    call{http: httpCall{"POST", "/api/clear_push_subscription", ""}},
		check: pushField("on", false),
		bad:   call{http: httpCall{"POST", "/api/clear_push_subscription", `{"device":"iPhone"}`}},
		code:  api.Invalid,
	}
}

// pushSubscriptionBody is set_push_subscription's body for the browser's
// PushSubscription at endpoint, as its toJSON gives it.
func pushSubscriptionBody(endpoint, device string) string {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		panic(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	return fmt.Sprintf(`{"subscription":{"endpoint":%q,"expirationTime":null,"keys":{"p256dh":%q,"auth":%q}},"device":%q}`,
		endpoint, b64(k.PublicKey().Bytes()), b64(make([]byte, 16)), device)
}

func TestSettingAPushSubscriptionReplacesTheOldOne(t *testing.T) {
	srv := newServer(t)
	httpOK(t, srv, httpCall{"POST", "/api/set_push_subscription", pushSubscriptionBody("https://push.example/old", "old phone")})
	httpOK(t, srv, httpCall{"POST", "/api/set_push_subscription", pushSubscriptionBody("https://push.example/new", "iPhone")})
	out := httpOK(t, srv, httpCall{"GET", "/api/phone", ""})
	pushField("endpoint", "https://push.example/new")(t, out)
	pushField("device", "iPhone")(t, out)

	httpOK(t, srv, httpCall{"POST", "/api/clear_push_subscription", ""})
	pushField("on", false)(t, httpOK(t, srv, httpCall{"GET", "/api/phone", ""}))
}

// pushField checks the Push Subscription's field name in Get Phone's
// view.
func pushField(name string, want any) func(*testing.T, map[string]any) {
	return func(t *testing.T, out map[string]any) {
		t.Helper()
		push, _ := out["push"].(map[string]any)
		if push[name] != want {
			t.Fatalf("push.%s = %v, want %v in %v", name, push[name], want, out)
		}
	}
}
