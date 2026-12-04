// The phone's part in serve: the Tailnet State it follows, and the Web
// Push Sender beside the OS Notifier.

package app

import (
	"context"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core"
	"github.com/tomoram/code-central/core/phone"
	"github.com/tomoram/code-central/notify"
	"github.com/tomoram/code-central/tailnet"
	"github.com/tomoram/code-central/webpush"
)

// tellThePhone keeps the phone's Tailnet State in step with t's until
// ctx ends.
func tellThePhone(ctx context.Context, t *tailnet.Tailnet, p *phone.Phone) {
	for {
		s, changed := t.Watch()
		p.SetTailnet(api.TailnetView{On: s.On, Address: s.Address, Login: s.Login, Reason: string(s.Reason)})
		select {
		case <-ctx.Done():
			return
		case <-changed:
		}
	}
}

// notifications is where serve's Notifications go: to the laptop, by
// o.Notifier, and to the phone, by the Web Push Sender.
func notifications(ctx context.Context, c *core.Core, o Options) notify.Sender {
	return notify.FanOut(o.Notifier, webpush.Start(ctx, webpush.Config{Phone: c.Phone(), Log: o.Stderr}))
}
