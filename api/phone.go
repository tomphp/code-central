// The phone operations' wire types: Get Phone, and setting the Push
// Subscription.

package api

import "time"

// PhoneView is what Get Phone shows: whether the phone can reach the
// service, whether it is subscribed to Push Notifications, and why the
// last one failed, if it did.
type PhoneView struct {
	Tailnet TailnetView          `json:"tailnet"`
	Push    PushSubscriptionView `json:"push"`
	// LastFailure is the last Push Notification that failed, nil when the
	// last one was delivered or none has been sent.
	LastFailure *PushFailureView `json:"last_failure,omitempty"`
	// VAPIDPublicKey is the applicationServerKey the browser subscribes
	// with, base64url without padding.
	VAPIDPublicKey string `json:"vapid_public_key"`
}

// TailnetView is the Tailnet State: on with the Tailnet Address and
// Login, or off with the reason.
type TailnetView struct {
	On      bool   `json:"on"`
	Address string `json:"address,omitempty"`
	Login   string `json:"login,omitempty"`
	Reason  string `json:"reason,omitempty"`
	// URL is https://<Tailnet Address>, the one the phone opens.
	URL string `json:"url,omitempty"`
}

// PushSubscriptionView is the Push Subscription's state: none, or on with
// the device it was made on and when.
type PushSubscriptionView struct {
	On     bool       `json:"on"`
	Device string     `json:"device,omitempty"`
	Made   *time.Time `json:"made,omitempty"`
	// Endpoint is the push service's URL, which tells the browser whether
	// the subscription is its own.
	Endpoint string `json:"endpoint,omitempty"`
}

// PushFailureView is when a Push Notification failed and why: the push
// service's status, or the error when there was no response.
type PushFailureView struct {
	When   time.Time `json:"when"`
	Status int       `json:"status,omitempty"`
	Error  string    `json:"error"`
}

// SetPushSubscriptionInput is the browser's PushSubscription, as its
// toJSON gives it, and a label for the device it was made on.
type SetPushSubscriptionInput struct {
	Subscription BrowserPushSubscription `json:"subscription"`
	Device       string                  `json:"device"`
}

// BrowserPushSubscription is PushSubscription.toJSON().
type BrowserPushSubscription struct {
	Endpoint       string                      `json:"endpoint"`
	ExpirationTime *float64                    `json:"expirationTime,omitempty"`
	Keys           BrowserPushSubscriptionKeys `json:"keys"`
}

// BrowserPushSubscriptionKeys are the browser's keys: p256dh, its P-256
// public key, and auth, the shared secret, each base64url.
type BrowserPushSubscriptionKeys struct {
	P256dh string `json:"p256dh"`
	Auth   string `json:"auth"`
}
