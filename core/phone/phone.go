// Package phone is the Phone area (Spec code-central-1446): the Tailnet
// State as the service last saw it, the one Push Subscription and the
// VAPID keys kept in the Store's Push record, and the last Push
// Notification's failure. Get Phone and the Push Subscription's
// operations are the human's, over HTTP only; the Web Push Sender reads
// its Target here and reports each send's result back. Every change is
// announced as phone.changed. It imports neither core nor another area.
package phone

import (
	"context"
	"sync"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/events"
	"github.com/tomoram/code-central/store"
)

// Expired is the last failure's error once the push service has said the
// Push Subscription is gone.
const Expired = "expired: turn it on again on the phone"

// Phone is the Phone area. Build one with New.
type Phone struct {
	f *foundation.Foundation
	// mu guards tailnet and failure, which live in memory only.
	mu      sync.Mutex
	tailnet api.TailnetView
	failure *api.PushFailureView
}

// New returns the Phone area over f, with the Tailnet State off until
// SetTailnet says otherwise.
func New(f *foundation.Foundation) *Phone { return &Phone{f: f} }

// Get is get_phone.
func (p *Phone) Get(ctx context.Context) (api.PhoneView, error) {
	if err := foundation.HumanOnly(ctx, "get_phone"); err != nil {
		return api.PhoneView{}, err
	}
	return p.view()
}

// SetTailnet records the Tailnet State, announcing it when it changed.
func (p *Phone) SetTailnet(v api.TailnetView) {
	v.URL = ""
	if v.On {
		v.URL = "https://" + v.Address
	}
	p.mu.Lock()
	changed := p.tailnet != v
	p.tailnet = v
	p.mu.Unlock()
	if changed {
		p.announce()
	}
}

func (p *Phone) view() (api.PhoneView, error) {
	var push domain.Push
	err := p.f.Store.View(func(r store.Reader) error {
		push = r.Push()
		return nil
	})
	if err != nil {
		return api.PhoneView{}, err
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	v := api.PhoneView{Tailnet: p.tailnet, VAPIDPublicKey: push.VAPID.Public}
	if p.failure != nil {
		failure := *p.failure
		v.LastFailure = &failure
	}
	if s := push.Subscription; s.Subscribed() {
		made := s.Made
		v.Push = api.PushSubscriptionView{On: true, Device: s.Device, Made: &made, Endpoint: s.Endpoint}
	}
	return v, nil
}

func (p *Phone) announce() { p.f.Events.Publish(events.Event{Type: events.PhoneChanged}) }
