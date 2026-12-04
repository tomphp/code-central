package world_test

import (
	"encoding/json"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/phone"
)

const pushSubscription = `{"device":"iPhone","subscription":{"endpoint":"https://push.example/1","keys":{"p256dh":"BGsX0fLhLEJH-Lzm5WOkQPJ3A32BLeszoPShOUXYmMKWT-NC4v4af5uO5-tKfA-eFivOM1drMV7Oy7ZAaDe_UfU","auth":"BwcHBwcHBwcHBwcHBwcHBw"}}}`

func TestTheTailnetStateIsThePhonesTailnet(t *testing.T) {
	w := newWorld(t)

	w.SetTailnet(api.TailnetView{On: true, Address: "laptop.tail1234.ts.net", Login: "me@example.com"})

	var p api.PhoneView
	if err := json.Unmarshal([]byte(ok(t, w, "", "GET", "/api/phone", "")), &p); err != nil {
		t.Fatal(err)
	}
	if got := p.Tailnet; !got.On || got.URL != "https://laptop.tail1234.ts.net" || got.Login != "me@example.com" {
		t.Fatalf("tailnet: %+v", got)
	}
}

func TestAGonePushSubscriptionIsClearedAndTheLastFailureSaysSo(t *testing.T) {
	w := newWorld(t)
	ok(t, w, "", "POST", "/api/set_push_subscription", pushSubscription)

	w.FailPush(410, "Gone")

	var p api.PhoneView
	if err := json.Unmarshal([]byte(ok(t, w, "", "GET", "/api/phone", "")), &p); err != nil {
		t.Fatal(err)
	}
	if f := p.LastFailure; f == nil || f.Status != 410 || f.Error != phone.Expired || p.Push.On {
		t.Fatalf("phone after a gone push subscription: %+v", p)
	}
}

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
