// Sending each Notification to several Senders: the laptop and the
// phone.

package notify

import "errors"

// FanOut is a Sender that sends each Notification to every one of
// senders, so the laptop and the phone are both told.
func FanOut(senders ...Sender) Sender { return fanOut(senders) }

type fanOut []Sender

func (f fanOut) Send(n Notification) error {
	var errs []error
	for _, s := range f {
		errs = append(errs, s.Send(n))
	}
	return errors.Join(errs...)
}
