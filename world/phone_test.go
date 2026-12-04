package world_test

import (
	"encoding/json"
	"testing"

	"github.com/tomoram/code-central/api"
)

const pushSubscription = `{"device":"iPhone","subscription":{"endpoint":"https://push.example/1","keys":{"p256dh":"BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU","auth":"BwcHBwcHBwcHBwcHBwcHBw"}}}`

func TestAFailedPushIsThePhonesLastFailure(t *testing.T) {
	w := newWorld(t)
	ok(t, w, "", "POST", "/api/set_push_subscription", pushSubscription)

	w.FailPush(503, "Service Unavailable")

	var p api.PhoneView
	if err := json.Unmarshal([]byte(ok(t, w, "", "GET", "/api/phone", "")), &p); err != nil {
		t.Fatal(err)
	}
	if f := p.LastFailure; f == nil || f.Status != 503 || f.Error != "Service Unavailable" || !p.Push.On {
		t.Fatalf("phone after a failed push: %+v", p)
	}
}
