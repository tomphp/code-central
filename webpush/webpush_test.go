package webpush_test

import (
	"context"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/clock"
	"github.com/tomoram/code-central/core"
	"github.com/tomoram/code-central/core/phone"
	"github.com/tomoram/code-central/ids"
	"github.com/tomoram/code-central/notify"
	"github.com/tomoram/code-central/store"
	"github.com/tomoram/code-central/webpush"
)

const address = "laptop.tail1234.ts.net"

var human = api.WithActor(context.Background(), api.Human)

var round = notify.Notification{
	Title: "acme-2 has a new Round", Body: "Task A", URL: "http://localhost:7733/?view=inbox&ticket=acme-2",
	Tag: "acme-2", Path: "/?view=focus&ticket=acme-2",
}

type fixture struct {
	t       *testing.T
	phone   *phone.Phone
	service *pushService
	browser browser
	sender  notify.Sender
	log     *lockedLog
}

// newFixture starts a Sender with the tailnet on, subscribed to a push
// service that answers with answers.
func newFixture(t *testing.T, timeout time.Duration, answers ...int) *fixture {
	t.Helper()
	c := core.New(store.NewMemory(), clock.NewFake(time.Date(2026, 11, 7, 9, 30, 0, 0, time.UTC)), &ids.Sequence{})
	if err := c.Phone().EnsureKeys(); err != nil {
		t.Fatal(err)
	}
	f := &fixture{t: t, phone: c.Phone(), service: newPushService(t, answers...), log: &lockedLog{}}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	f.sender = webpush.Start(ctx, webpush.Config{Phone: f.phone, HTTPClient: f.service.Client(), Timeout: timeout, Log: f.log})
	f.tailnet(true)
	f.subscribe()
	return f
}

func (f *fixture) tailnet(on bool) {
	if on {
		f.phone.SetTailnet(api.TailnetView{On: true, Address: address, Login: "tom@example.com"})
	} else {
		f.phone.SetTailnet(api.TailnetView{Reason: "tailscaled isn't running"})
	}
}

func (f *fixture) subscribe() {
	f.t.Helper()
	f.browser = newBrowser(f.t)
	if _, err := f.phone.SetSubscription(human, api.SetPushSubscriptionInput{Subscription: f.browser.subscription(f.service.URL + "/push/phone")}); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) send(n notify.Notification) {
	f.t.Helper()
	if err := f.sender.Send(n); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) received() request {
	f.t.Helper()
	select {
	case r := <-f.service.got:
		return r
	case <-time.After(5 * time.Second):
		f.t.Fatal("the push service got nothing")
		return request{}
	}
}

func (f *fixture) view() api.PhoneView {
	f.t.Helper()
	v, err := f.phone.Get(human)
	if err != nil {
		f.t.Fatal(err)
	}
	return v
}

// eventually waits for the phone's view to satisfy ok.
func (f *fixture) eventually(what string, ok func(api.PhoneView) bool) api.PhoneView {
	f.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if v := f.view(); ok(v) {
			return v
		}
	}
	f.t.Fatalf("never %s: %+v", what, f.view())
	return api.PhoneView{}
}

func (f *fixture) waitToLog(what string) {
	f.t.Helper()
	for deadline := time.Now().Add(5 * time.Second); time.Now().Before(deadline); time.Sleep(5 * time.Millisecond) {
		if strings.Contains(f.log.String(), what) {
			return
		}
	}
	f.t.Fatalf("never logged %q:\n%s", what, f.log)
}

func TestAPushIsADeclarativeMessageThatATapOpensOnTheTailnetAddress(t *testing.T) {
	f := newFixture(t, 0)
	f.send(round)
	r := f.received()

	want := map[string]any{"web_push": 8030.0, "notification": map[string]any{
		"title": "acme-2 has a new Round", "body": "Task A", "tag": "acme-2", "silent": false,
		"navigate": "https://" + address + "/?view=focus&ticket=acme-2",
	}}
	if got := f.browser.decrypt(t, r.body); !reflect.DeepEqual(got, want) {
		t.Fatalf("message = %v\nwant %v", got, want)
	}
	for name, want := range map[string]string{"Topic": "acme-2", "Urgency": "high", "TTL": "86400", "Content-Encoding": "aes128gcm"} {
		if got := r.header.Get(name); got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	claims := vapid(t, r.header, f.view().VAPIDPublicKey)
	if claims["aud"] != f.service.URL || claims["sub"] != "https://"+address {
		t.Fatalf("VAPID claims = %v, want aud %s and sub https://%s", claims, f.service.URL, address)
	}
}

func TestATagThatCantBeATopicIsSentWithoutOne(t *testing.T) {
	f := newFixture(t, 0)
	n := round
	n.Tag = "acme-2 " + strings.Repeat("x", 32)
	f.send(n)
	if got := f.received().header.Get("Topic"); got != "" {
		t.Fatalf("Topic = %q, want none", got)
	}
}

func TestAFailureIsKeptUntilAPushIsDelivered(t *testing.T) {
	f := newFixture(t, 0, 500)
	f.send(round)
	v := f.eventually("failed", func(v api.PhoneView) bool { return v.LastFailure != nil })
	if v.LastFailure.Status != 500 || !v.Push.On {
		t.Fatalf("after a 500: %+v, want the failure recorded and the Push Subscription kept", v)
	}

	f.send(round)
	f.eventually("delivered", func(v api.PhoneView) bool { return v.LastFailure == nil })
}

func TestAGoneSubscriptionIsClearedAsExpired(t *testing.T) {
	for _, status := range []int{404, 410} {
		f := newFixture(t, 0, status)
		f.send(round)
		v := f.eventually("cleared", func(v api.PhoneView) bool { return !v.Push.On })
		if v.LastFailure == nil || *v.LastFailure != (api.PushFailureView{When: v.LastFailure.When, Status: status, Error: phone.Expired}) {
			t.Fatalf("after a %d: last failure %+v, want %q", status, v.LastFailure, phone.Expired)
		}
	}
}

func TestAPushServiceThatDoesntAnswerIsAFailure(t *testing.T) {
	f := newFixture(t, 50*time.Millisecond, 0)
	f.send(round)
	v := f.eventually("failed", func(v api.PhoneView) bool { return v.LastFailure != nil })
	if v.LastFailure.Status != 0 || !strings.Contains(v.LastFailure.Error, "didn't answer") || !v.Push.On {
		t.Fatalf("after a timeout: %+v, want the failure recorded and the Push Subscription kept", v)
	}
}

func TestNothingIsSentWhileTheTailnetIsOffOrThereIsNoSubscription(t *testing.T) {
	f := newFixture(t, 0)
	f.tailnet(false)
	f.send(notify.Notification{Title: "off"})
	f.send(notify.Notification{Title: "still off"})
	f.waitToLog("the Tailnet State is off")
	f.tailnet(true)
	if _, err := f.phone.ClearSubscription(human, struct{}{}); err != nil {
		t.Fatal(err)
	}
	f.send(notify.Notification{Title: "unsubscribed"})
	f.waitToLog("there is no Push Subscription")
	f.subscribe()
	f.send(round)

	if got := f.browser.decrypt(t, f.received().body)["notification"].(map[string]any)["title"]; got != round.Title {
		t.Fatalf("the first push is %q, want %q", got, round.Title)
	}
	for _, why := range []string{"the Tailnet State is off: tailscaled isn't running", "there is no Push Subscription"} {
		if n := strings.Count(f.log.String(), why); n != 1 {
			t.Errorf("logged %q %d times, want once in:\n%s", why, n, f.log)
		}
	}
}

func TestSendDoesntWaitForThePushService(t *testing.T) {
	f := newFixture(t, time.Hour, 0)
	sent := make(chan error)
	go func() {
		var err error
		for range 32 {
			err = f.sender.Send(round)
		}
		sent <- err
	}()
	select {
	case err := <-sent:
		if err == nil {
			t.Fatal("a full queue took another Notification")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Send waited for the push service")
	}
}
