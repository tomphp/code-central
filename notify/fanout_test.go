package notify_test

import (
	"errors"
	"testing"

	"github.com/tomoram/code-central/notify"
)

type failingSender struct{ err error }

func (s failingSender) Send(notify.Notification) error { return s.err }

func TestAFanOutSendsToEverySenderAndJoinsTheirErrors(t *testing.T) {
	laptop, phone := make(fakeSender, 1), make(fakeSender, 1)
	broken := errors.New("osascript is missing")
	n := notify.Notification{Title: "acme-2 has a new Round", Tag: "acme-2"}

	err := notify.FanOut(failingSender{broken}, laptop, phone).Send(n)

	if !errors.Is(err, broken) {
		t.Fatalf("err = %v, want %v", err, broken)
	}
	for name, s := range map[string]fakeSender{"laptop": laptop, "phone": phone} {
		if got := <-s; got != n {
			t.Fatalf("%s got %+v, want %+v", name, got, n)
		}
	}
}
