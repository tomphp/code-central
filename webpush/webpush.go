// Package webpush is the Web Push Sender: the notify Sender that sends
// each Notification to the phone as a Declarative Web Push message, to
// the one Push Subscription while the Tailnet State is on, and tells the
// phone area how the push service answered.
package webpush

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"

	webpushgo "github.com/SherClockHolmes/webpush-go"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/notify"
)

// Phone is where the Sender sends and what it tells; the phone area is
// one.
type Phone interface {
	Target() (push domain.Push, address, why string)
	Delivered(endpoint string)
	Failed(endpoint string, status int, why string)
	Expired(endpoint string, status int)
}

// Config wires the Sender.
type Config struct {
	Phone Phone
	// HTTPClient reaches the push services; nil is http.DefaultClient.
	HTTPClient *http.Client
	// Timeout bounds each request; zero is DefaultTimeout.
	Timeout time.Duration
	// Log gets why a Notification wasn't sent; nil discards it.
	Log io.Writer
}

// DefaultTimeout bounds a request to the push service. A Notification
// that misses it is lost, not retried.
const DefaultTimeout = 10 * time.Second

// TTL is how long the push service keeps a Notification for a phone
// that is off.
const TTL = 24 * time.Hour

// queued is how many Notifications wait for the push service before
// Send refuses more.
const queued = 16

// Start sends Notifications until ctx ends. Its Send never waits for the
// push service.
func Start(ctx context.Context, cfg Config) notify.Sender {
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = http.DefaultClient
	}
	if cfg.Timeout == 0 {
		cfg.Timeout = DefaultTimeout
	}
	if cfg.Log == nil {
		cfg.Log = io.Discard
	}
	s := &sender{cfg: cfg, queue: make(chan notify.Notification, queued)}
	go s.run(ctx)
	return s
}

// sender queues Notifications for one goroutine that posts them to the
// push service in turn.
type sender struct {
	cfg   Config
	queue chan notify.Notification
	// dropping is why the last Notification wasn't sent, so each new
	// reason is logged once.
	dropping string
}

func (s *sender) Send(n notify.Notification) error {
	select {
	case s.queue <- n:
		return nil
	default:
		return errors.New("push: too many Notifications are waiting for the push service; this one is dropped")
	}
}

func (s *sender) run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case n := <-s.queue:
			s.deliver(ctx, n)
		}
	}
}

// deliver posts n to the Push Subscription the phone has now, and tells
// the phone how the push service answered.
func (s *sender) deliver(ctx context.Context, n notify.Notification) {
	push, address, why := s.cfg.Phone.Target()
	if why != s.dropping && why != "" {
		fmt.Fprintf(s.cfg.Log, "push: not sending Notifications: %s\n", why)
	}
	if s.dropping = why; why != "" {
		return
	}
	endpoint := push.Subscription.Endpoint
	status, err := s.post(ctx, n, push, address)
	switch {
	case err != nil:
		fmt.Fprintf(s.cfg.Log, "push: %v\n", err)
		s.cfg.Phone.Failed(endpoint, status, err.Error())
	case status == http.StatusNotFound || status == http.StatusGone:
		fmt.Fprintf(s.cfg.Log, "push: the push service says the Push Subscription has expired (%d)\n", status)
		s.cfg.Phone.Expired(endpoint, status)
	default:
		s.cfg.Phone.Delivered(endpoint)
	}
}

// post sends n to push's Push Subscription, returning the push service's
// status, 0 when it didn't answer, and an error unless it took n or said
// the Push Subscription is gone.
func (s *sender) post(ctx context.Context, n notify.Notification, push domain.Push, address string) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, s.cfg.Timeout)
	defer cancel()
	sub := push.Subscription
	resp, err := webpushgo.SendNotificationWithContext(ctx, message(n, address),
		&webpushgo.Subscription{Endpoint: sub.Endpoint, Keys: webpushgo.Keys{P256dh: sub.P256dh, Auth: sub.Auth}},
		&webpushgo.Options{
			HTTPClient: s.cfg.HTTPClient, Subscriber: "https://" + address,
			Topic: topic(n.Tag), TTL: int(TTL / time.Second), Urgency: webpushgo.UrgencyHigh,
			VAPIDPublicKey: push.VAPID.Public, VAPIDPrivateKey: push.VAPID.Private,
		})
	if err != nil {
		return 0, fmt.Errorf("the push service didn't answer: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode/100 == 2 || resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
		return resp.StatusCode, nil
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 200))
	return resp.StatusCode, fmt.Errorf("the push service refused the Notification: %s %s", resp.Status, strings.TrimSpace(string(body)))
}

// declarativeWebPush is the web_push value that marks a Declarative Web
// Push message: RFC 8030's number.
const declarativeWebPush = 8030

// declarative is a Declarative Web Push message, which the phone shows
// without the service worker.
type declarative struct {
	WebPush      int          `json:"web_push"`
	Notification notification `json:"notification"`
}

type notification struct {
	Title    string `json:"title"`
	Body     string `json:"body"`
	Navigate string `json:"navigate"`
	Tag      string `json:"tag"`
	Silent   bool   `json:"silent"`
}

// message is n as a Declarative Web Push message whose tap opens n's
// Path on the Tailnet Address.
func message(n notify.Notification, address string) []byte {
	b, _ := json.Marshal(declarative{WebPush: declarativeWebPush, Notification: notification{
		Title: n.Title, Body: n.Body, Navigate: "https://" + address + n.Path, Tag: n.Tag,
	}})
	return b
}

// topicSafe is what a Topic header may hold (RFC 8030 section 5.4).
var topicSafe = regexp.MustCompile(`^[A-Za-z0-9_-]{1,32}$`)

// topic is the Topic header for tag, so a waiting Notification about the
// same thing is replaced; none when tag can't be one.
func topic(tag string) string {
	if topicSafe.MatchString(tag) {
		return tag
	}
	return ""
}
