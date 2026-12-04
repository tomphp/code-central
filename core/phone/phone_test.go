package phone_test

import (
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/core/coretest"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/store"
)

// browser is what a browser's PushSubscription.toJSON() gives for
// endpoint, with real keys.
func browser(t *testing.T, endpoint string) api.BrowserPushSubscription {
	t.Helper()
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	auth := make([]byte, 16)
	rand.Read(auth)
	b64 := base64.RawURLEncoding.EncodeToString
	return api.BrowserPushSubscription{Endpoint: endpoint, Keys: api.BrowserPushSubscriptionKeys{P256dh: b64(k.PublicKey().Bytes()), Auth: b64(auth)}}
}

func subscribe(t *testing.T, f coretest.Fixture, endpoint, device string) api.PhoneView {
	t.Helper()
	v, err := f.Core.Phone().SetSubscription(coretest.Human, api.SetPushSubscriptionInput{Subscription: browser(t, endpoint), Device: device})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func get(t *testing.T, f coretest.Fixture) api.PhoneView {
	t.Helper()
	v, err := f.Core.Phone().Get(coretest.Human)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestTheVAPIDKeysAreMadeOnceAndKeptAcrossARestart(t *testing.T) {
	dir := t.TempDir()
	key := func() string {
		s, err := store.Open(dir)
		if err != nil {
			t.Fatal(err)
		}
		defer s.Close()
		f := coretest.On(s, clock.NewFake(coretest.T0))
		if err := f.Core.Phone().EnsureKeys(); err != nil {
			t.Fatal(err)
		}
		return get(t, f).VAPIDPublicKey
	}
	first := key()
	point, err := base64.RawURLEncoding.DecodeString(first)
	if err != nil || len(point) != 65 {
		t.Fatalf("the VAPID public key is %q, want an uncompressed P-256 point in base64url", first)
	}
	if again := key(); again != first {
		t.Errorf("after a restart the VAPID public key is %q, want %q", again, first)
	}
}

func TestEachStoreHasItsOwnKeysAndSubscription(t *testing.T) {
	a, b := coretest.New(t), coretest.New(t)
	for _, f := range []coretest.Fixture{a, b} {
		if err := f.Core.Phone().EnsureKeys(); err != nil {
			t.Fatal(err)
		}
	}
	subscribe(t, a, "https://push.example/a", "iPhone")
	if get(t, a).VAPIDPublicKey == get(t, b).VAPIDPublicKey {
		t.Error("two Stores share their VAPID keys")
	}
	if get(t, b).Push.On {
		t.Error("a Store sees another Store's Push Subscription")
	}
}

func TestSettingASubscriptionReplacesTheOldOne(t *testing.T) {
	f := coretest.New(t)
	subscribe(t, f, "https://push.example/old", "old phone")
	f.Clock.Advance(time.Hour)
	v := subscribe(t, f, "https://push.example/new", "iPhone")
	made := coretest.T0.Add(time.Hour)
	want := api.PushSubscriptionView{On: true, Device: "iPhone", Made: &made, Endpoint: "https://push.example/new"}
	if got := v.Push; got.On != want.On || got.Device != want.Device || !got.Made.Equal(made) || got.Endpoint != want.Endpoint {
		t.Errorf("Push = %+v, want %+v", got, want)
	}
	if got := get(t, f).Push.Endpoint; got != want.Endpoint {
		t.Errorf("Get Phone's endpoint = %q, want %q", got, want.Endpoint)
	}
}

func TestClearingTheSubscriptionKeepsTheKeys(t *testing.T) {
	f := coretest.New(t)
	if err := f.Core.Phone().EnsureKeys(); err != nil {
		t.Fatal(err)
	}
	key := get(t, f).VAPIDPublicKey
	subscribe(t, f, "https://push.example/a", "iPhone")
	v, err := f.Core.Phone().ClearSubscription(coretest.Human, struct{}{})
	if err != nil {
		t.Fatal(err)
	}
	if v.Push.On || v.Push.Endpoint != "" {
		t.Errorf("after Clear, Push = %+v, want off", v.Push)
	}
	if v.VAPIDPublicKey != key {
		t.Errorf("Clear changed the VAPID public key")
	}
}

func TestABadSubscriptionIsRefused(t *testing.T) {
	f := coretest.New(t)
	good := browser(t, "https://push.example/a")
	for _, c := range []struct {
		name  string
		edit  func(*api.BrowserPushSubscription)
		field string
	}{
		{"no endpoint", func(s *api.BrowserPushSubscription) { s.Endpoint = "" }, "subscription.endpoint"},
		{"a plain http endpoint", func(s *api.BrowserPushSubscription) { s.Endpoint = "http://push.example/a" }, "subscription.endpoint"},
		{"a p256dh that is no P-256 key", func(s *api.BrowserPushSubscription) { s.Keys.P256dh = "AAAA" }, "subscription.keys.p256dh"},
		{"an auth that is not 16 bytes", func(s *api.BrowserPushSubscription) { s.Keys.Auth = "AAAA" }, "subscription.keys.auth"},
	} {
		t.Run(c.name, func(t *testing.T) {
			s := good
			c.edit(&s)
			_, err := f.Core.Phone().SetSubscription(coretest.Human, api.SetPushSubscriptionInput{Subscription: s})
			coretest.WantCode(t, err, api.Invalid, c.field)
		})
	}
}

func TestThePhoneIsTheHumansAlone(t *testing.T) {
	f := coretest.New(t)
	p := f.Core.Phone()
	_, getErr := p.Get(coretest.Ctx)
	_, setErr := p.SetSubscription(coretest.Ctx, api.SetPushSubscriptionInput{Subscription: browser(t, "https://push.example/a")})
	_, clearErr := p.ClearSubscription(coretest.Ctx, struct{}{})
	for _, err := range []error{getErr, setErr, clearErr} {
		coretest.WantCode(t, err, api.ActionNotAllowed, "")
	}
}

func TestGetPhoneShowsTheTailnetState(t *testing.T) {
	f := coretest.New(t)
	if got := get(t, f).Tailnet; got.On {
		t.Errorf("before any Tailnet State, Tailnet = %+v, want off", got)
	}
	f.Core.Phone().SetTailnet(api.TailnetView{On: true, Address: "laptop.tail1.ts.net", Login: "tom@example.com"})
	want := api.TailnetView{On: true, Address: "laptop.tail1.ts.net", Login: "tom@example.com", URL: "https://laptop.tail1.ts.net"}
	if got := get(t, f).Tailnet; got != want {
		t.Errorf("Tailnet = %+v, want %+v", got, want)
	}
	f.Core.Phone().SetTailnet(api.TailnetView{Reason: "logged out of Tailscale"})
	if got := get(t, f).Tailnet; got != (api.TailnetView{Reason: "logged out of Tailscale"}) {
		t.Errorf("Tailnet = %+v, want off with its reason", got)
	}
}

func notices(t *testing.T, f coretest.Fixture) <-chan events.Event {
	t.Helper()
	ch, stop := f.Core.Events().Subscribe()
	t.Cleanup(stop)
	return ch
}

func wantPhoneChanged(t *testing.T, ch <-chan events.Event) {
	t.Helper()
	select {
	case e := <-ch:
		if e != (events.Event{Type: events.PhoneChanged}) {
			t.Fatalf("notice = %+v, want phone.changed", e)
		}
	default:
		t.Fatal("no phone.changed notice")
	}
}

func TestEveryChangeIsAnnouncedOnce(t *testing.T) {
	f := coretest.New(t)
	ch := notices(t, f)
	p := f.Core.Phone()
	on := api.TailnetView{On: true, Address: "laptop.tail1.ts.net", Login: "tom@example.com"}

	p.SetTailnet(on)
	wantPhoneChanged(t, ch)
	p.SetTailnet(on)
	coretest.NoNotice(t, ch)

	subscribe(t, f, "https://push.example/a", "iPhone")
	wantPhoneChanged(t, ch)
	p.Failed("https://push.example/a", 500, "500 Internal Server Error")
	wantPhoneChanged(t, ch)
	p.Delivered("https://push.example/a")
	wantPhoneChanged(t, ch)
	p.Delivered("https://push.example/a")
	coretest.NoNotice(t, ch)

	if _, err := p.ClearSubscription(coretest.Human, struct{}{}); err != nil {
		t.Fatal(err)
	}
	wantPhoneChanged(t, ch)
}

func TestAFailureIsShownUntilADelivery(t *testing.T) {
	f := coretest.New(t)
	subscribe(t, f, "https://push.example/a", "iPhone")
	f.Core.Phone().Failed("https://push.example/a", 500, "500 Internal Server Error")
	want := api.PushFailureView{When: coretest.T0, Status: 500, Error: "500 Internal Server Error"}
	if got := get(t, f).LastFailure; got == nil || *got != want {
		t.Errorf("LastFailure = %+v, want %+v", got, want)
	}
	if !get(t, f).Push.On {
		t.Error("a failure cleared the Push Subscription")
	}
	f.Core.Phone().Delivered("https://push.example/a")
	if got := get(t, f).LastFailure; got != nil {
		t.Errorf("after a delivery LastFailure = %+v, want none", got)
	}
}

func TestANewSubscriptionClearsTheLastFailure(t *testing.T) {
	f := coretest.New(t)
	subscribe(t, f, "https://push.example/a", "iPhone")
	f.Core.Phone().Expired("https://push.example/a", 410)
	subscribe(t, f, "https://push.example/b", "iPhone")
	if got := get(t, f).LastFailure; got != nil {
		t.Errorf("LastFailure = %+v, want none", got)
	}
}

func TestAnExpiredSubscriptionIsCleared(t *testing.T) {
	f := coretest.New(t)
	subscribe(t, f, "https://push.example/a", "iPhone")
	f.Core.Phone().Expired("https://push.example/a", 410)
	v := get(t, f)
	if v.Push.On {
		t.Error("an expired Push Subscription is kept")
	}
	want := api.PushFailureView{When: coretest.T0, Status: 410, Error: "expired: turn it on again on the phone"}
	if v.LastFailure == nil || *v.LastFailure != want {
		t.Errorf("LastFailure = %+v, want %+v", v.LastFailure, want)
	}
}

func TestAnOldSubscriptionsResultChangesNothing(t *testing.T) {
	f := coretest.New(t)
	subscribe(t, f, "https://push.example/old", "old phone")
	subscribe(t, f, "https://push.example/new", "iPhone")
	p := f.Core.Phone()
	p.Expired("https://push.example/old", 410)
	p.Failed("https://push.example/old", 500, "500 Internal Server Error")
	v := get(t, f)
	if !v.Push.On || v.LastFailure != nil {
		t.Errorf("after the old subscription's results, Push = %+v and LastFailure = %+v, want the new one kept and no failure", v.Push, v.LastFailure)
	}
}

func TestTheTargetIsTheSubscriptionWhileTheTailnetIsOn(t *testing.T) {
	f := coretest.New(t)
	p := f.Core.Phone()
	if err := p.EnsureKeys(); err != nil {
		t.Fatal(err)
	}
	if _, _, why := p.Target(); why != "the Tailnet State is off" {
		t.Errorf("with the tailnet off, why = %q", why)
	}
	p.SetTailnet(api.TailnetView{Reason: "logged out of Tailscale"})
	if _, _, why := p.Target(); why != "the Tailnet State is off: logged out of Tailscale" {
		t.Errorf("with the tailnet off, why = %q", why)
	}
	p.SetTailnet(api.TailnetView{On: true, Address: "laptop.tail1.ts.net", Login: "tom@example.com"})
	if _, _, why := p.Target(); why != "there is no Push Subscription" {
		t.Errorf("with no subscription, why = %q", why)
	}
	subscribe(t, f, "https://push.example/a", "iPhone")
	push, address, why := p.Target()
	if why != "" {
		t.Fatalf("why = %q, want a Target", why)
	}
	if address != "laptop.tail1.ts.net" || push.Subscription.Endpoint != "https://push.example/a" || push.VAPID.Private == "" {
		t.Errorf("Target = %+v at %q", push, address)
	}
}
