// The Push record's writes: the VAPID keys, made once, and setting and
// clearing the Push Subscription.

package phone

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"net/url"
	"strings"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// EnsureKeys makes the Store's VAPID keys if it has none. serve calls it
// at start, so the keys are made once per Store and kept.
func (p *Phone) EnsureKeys() error {
	return p.f.Store.Update(func(w store.Writer) error {
		push := w.Push()
		if push.VAPID != (domain.VAPIDKeys{}) {
			return nil
		}
		k, err := ecdh.P256().GenerateKey(rand.Reader)
		if err != nil {
			return err
		}
		push.VAPID = domain.VAPIDKeys{Public: b64(k.PublicKey().Bytes()), Private: b64(k.Bytes())}
		return w.PutPush(push)
	})
}

// SetSubscription is set_push_subscription: in's Push Subscription
// replaces any there is, and the last failure, which was the old one's,
// goes.
func (p *Phone) SetSubscription(ctx context.Context, in api.SetPushSubscriptionInput) (api.PhoneView, error) {
	if err := foundation.HumanOnly(ctx, "set_push_subscription"); err != nil {
		return api.PhoneView{}, err
	}
	s, err := subscriptionOf(in)
	if err != nil {
		return api.PhoneView{}, err
	}
	s.Made = p.f.Now()
	p.setFailure(nil)
	if err := p.putSubscription(func(domain.PushSubscription) (domain.PushSubscription, bool) { return s, true }); err != nil {
		return api.PhoneView{}, err
	}
	return p.view()
}

// ClearSubscription is clear_push_subscription.
func (p *Phone) ClearSubscription(ctx context.Context, _ struct{}) (api.PhoneView, error) {
	if err := foundation.HumanOnly(ctx, "clear_push_subscription"); err != nil {
		return api.PhoneView{}, err
	}
	err := p.putSubscription(func(old domain.PushSubscription) (domain.PushSubscription, bool) {
		return domain.PushSubscription{}, old.Subscribed()
	})
	if err != nil {
		return api.PhoneView{}, err
	}
	return p.view()
}

// putSubscription writes the Push Subscription next gives for the one
// there is, when it says to write.
func (p *Phone) putSubscription(next func(domain.PushSubscription) (domain.PushSubscription, bool)) error {
	return p.f.Store.Update(func(w store.Writer) error {
		push := w.Push()
		s, write := next(push.Subscription)
		if !write {
			return nil
		}
		push.Subscription = s
		return w.PutPush(push)
	})
}

func subscriptionOf(in api.SetPushSubscriptionInput) (domain.PushSubscription, error) {
	b := in.Subscription
	if u, err := url.Parse(b.Endpoint); err != nil || u.Scheme != "https" || u.Host == "" {
		return domain.PushSubscription{}, api.InvalidField("subscription.endpoint", "a Push Subscription's endpoint is the push service's https URL, not %q", b.Endpoint)
	}
	if key, err := unb64(b.Keys.P256dh); err != nil || !onP256(key) {
		return domain.PushSubscription{}, api.InvalidField("subscription.keys.p256dh", "p256dh is the browser's P-256 public key in base64url")
	}
	if auth, err := unb64(b.Keys.Auth); err != nil || len(auth) != 16 {
		return domain.PushSubscription{}, api.InvalidField("subscription.keys.auth", "auth is the browser's 16-byte secret in base64url")
	}
	return domain.PushSubscription{Endpoint: b.Endpoint, P256dh: b.Keys.P256dh, Auth: b.Keys.Auth, Device: strings.TrimSpace(in.Device)}, nil
}

func onP256(key []byte) bool {
	_, err := ecdh.P256().NewPublicKey(key)
	return err == nil
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

// unb64 decodes base64url with or without its padding, as browsers send
// either.
func unb64(s string) ([]byte, error) {
	return base64.RawURLEncoding.DecodeString(strings.TrimRight(s, "="))
}
