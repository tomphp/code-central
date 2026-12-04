// What the Web Push Sender asks of the phone area: where to send, and
// what to record of the push service's answer.

package phone

import (
	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// Target is where the Web Push Sender sends a Push Notification now: the
// Push record, whose Push Subscription it sends to and VAPID keys it
// signs with, and the Tailnet Address a tap opens. Or why there is none.
func (p *Phone) Target() (push domain.Push, address, why string) {
	p.mu.Lock()
	tailnet := p.tailnet
	p.mu.Unlock()
	if !tailnet.On {
		if tailnet.Reason == "" {
			return domain.Push{}, "", "the Tailnet State is off"
		}
		return domain.Push{}, "", "the Tailnet State is off: " + tailnet.Reason
	}
	if err := p.f.Store.View(func(r store.Reader) error {
		push = r.Push()
		return nil
	}); err != nil {
		return domain.Push{}, "", "the Push record can't be read: " + err.Error()
	}
	if !push.Subscription.Subscribed() {
		return domain.Push{}, "", "there is no Push Subscription"
	}
	return push, tailnet.Address, ""
}

// Delivered records that the push service took a Push Notification for
// endpoint, which clears the last failure.
func (p *Phone) Delivered(endpoint string) {
	if p.current(endpoint) && p.setFailure(nil) {
		p.announce()
	}
}

// Failed records that a Push Notification for endpoint failed, with the
// push service's status, 0 when there was no response, and why. The Push
// Subscription is kept.
func (p *Phone) Failed(endpoint string, status int, why string) {
	if p.current(endpoint) && p.setFailure(&api.PushFailureView{When: p.f.Now(), Status: status, Error: why}) {
		p.announce()
	}
}

// Expired clears the Push Subscription at endpoint, which the push
// service said with status is gone, and records it as the last failure.
func (p *Phone) Expired(endpoint string, status int) {
	if !p.current(endpoint) {
		return
	}
	p.setFailure(&api.PushFailureView{When: p.f.Now(), Status: status, Error: Expired})
	err := p.putSubscription(func(old domain.PushSubscription) (domain.PushSubscription, bool) {
		return domain.PushSubscription{}, old.Endpoint == endpoint
	})
	if err != nil {
		p.f.Logf("push: clearing the expired Push Subscription failed: %v", err)
		p.announce()
	}
}

// current reports whether endpoint is the Push Subscription's: a result
// for one since replaced changes nothing.
func (p *Phone) current(endpoint string) bool {
	var s domain.PushSubscription
	_ = p.f.Store.View(func(r store.Reader) error {
		s = r.Push().Subscription
		return nil
	})
	return s.Subscribed() && s.Endpoint == endpoint
}

// setFailure sets the last failure, reporting whether it changed.
func (p *Phone) setFailure(f *api.PushFailureView) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.failure == nil && f == nil || p.failure != nil && f != nil && *p.failure == *f {
		return false
	}
	p.failure = f
	return true
}
