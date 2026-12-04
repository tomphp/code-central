// The Push record: the VAPID keys and the one Push Subscription.

package domain

import (
	"errors"
	"time"
)

// Push is the Store's Push record: the service's VAPID key pair and the
// one Push Subscription it sends Push Notifications to. Like the Options
// it belongs to no Project.
type Push struct {
	VAPID        VAPIDKeys
	Subscription PushSubscription
}

// VAPIDKeys identify the service to push services: the P-256 key pair,
// each in base64url without padding. The private key never leaves the
// service.
type VAPIDKeys struct {
	Public  string
	Private string
}

// PushSubscription is where the installed PWA receives Push
// Notifications: the push service's endpoint and the browser's keys, with
// the device's label and when it was made. The zero value is none.
type PushSubscription struct {
	Endpoint string
	P256dh   string
	Auth     string
	Device   string
	Made     time.Time
}

// Subscribed reports whether there is a Push Subscription.
func (s PushSubscription) Subscribed() bool { return s.Endpoint != "" }

// Equal reports whether p and q are the same record, the made times
// compared as instants.
func (p Push) Equal(q Push) bool {
	ps, qs := p.Subscription, q.Subscription
	ps.Made, qs.Made = time.Time{}, time.Time{}
	return p.VAPID == q.VAPID && ps == qs && p.Subscription.Made.Equal(q.Subscription.Made)
}

// Check refuses a Push record that is half written: VAPID keys need both
// halves, and a Push Subscription its endpoint and both keys.
func (p Push) Check() error {
	if (p.VAPID.Public == "") != (p.VAPID.Private == "") {
		return errors.New("the VAPID keys need both their public and private halves")
	}
	s := p.Subscription
	if s == (PushSubscription{}) {
		return nil
	}
	if s.Endpoint == "" || s.P256dh == "" || s.Auth == "" {
		return errors.New("a Push Subscription needs its endpoint, p256dh and auth")
	}
	return nil
}
