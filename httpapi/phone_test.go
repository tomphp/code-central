package httpapi_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"testing"
)

func TestEventsCarryPhoneChangedWithNoProjectOrID(t *testing.T) {
	mux, r := liveFeed(t)
	h := asHuman(mux)
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	b64 := base64.RawURLEncoding.EncodeToString
	body := fmt.Sprintf(`{"subscription":{"endpoint":"https://push.example/a","keys":{"p256dh":%q,"auth":%q}},"device":"iPhone"}`, b64(k.PublicKey().Bytes()), b64(make([]byte, 16)))
	if rec := do(h, "POST", "/api/set_push_subscription", body); rec.Code != 200 {
		t.Fatalf("set_push_subscription: %d %s", rec.Code, rec.Body)
	}
	if rec := do(h, "POST", "/api/clear_push_subscription", ""); rec.Code != 200 {
		t.Fatalf("clear_push_subscription: %d %s", rec.Code, rec.Body)
	}
	for range 2 {
		if name, data := nextEvent(t, r); name != "phone.changed" || data != `{}` {
			t.Fatalf("got %s %s, want phone.changed {}", name, data)
		}
	}
}
