// The Store contract for the Push record.

package storetest

import (
	"testing"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// runPush checks the Push record: the VAPID keys and the one Push
// Subscription, which like the Options belong to no Project.
func runPush(t *testing.T, f Factory) {
	t.Run("a store with no Push record reads as no keys and no subscription", func(t *testing.T) {
		s := f.New(t)
		read(t, s, func(r store.Reader) {
			if got := r.Push(); got != (domain.Push{}) {
				t.Fatalf("push = %+v, want none", got)
			}
		})
	})

	t.Run("the Push record reads back after it is written, with no Project", func(t *testing.T) {
		s := f.New(t)
		want := domain.Push{
			VAPID: domain.VAPIDKeys{Public: "BPub", Private: "priv"},
			Subscription: domain.PushSubscription{Endpoint: "https://push.example/abc", P256dh: "BKey", Auth: "secret",
				Device: "Pixel", Made: t0},
		}
		put(t, s, func(w store.Writer) error { return w.PutPush(want) })
		check := func(s store.Store) {
			read(t, s, func(r store.Reader) {
				if got := r.Push(); !got.Equal(want) {
					t.Fatalf("push = %+v, want %+v", got, want)
				}
				if n := len(r.Projects()); n != 0 {
					t.Fatalf("writing the Push record made %d Projects", n)
				}
			})
		}
		check(s)
		if f.Reopen != nil {
			check(f.Reopen(t, s))
		}
	})

	t.Run("clearing the subscription keeps the keys", func(t *testing.T) {
		s := f.New(t)
		keys := domain.VAPIDKeys{Public: "BPub", Private: "priv"}
		put(t, s, func(w store.Writer) error {
			return w.PutPush(domain.Push{VAPID: keys, Subscription: domain.PushSubscription{Endpoint: "https://e", P256dh: "k", Auth: "a", Made: t0}})
		})
		put(t, s, func(w store.Writer) error { return w.PutPush(domain.Push{VAPID: keys}) })
		check := func(s store.Store) {
			read(t, s, func(r store.Reader) {
				if got := r.Push(); got != (domain.Push{VAPID: keys}) {
					t.Fatalf("push = %+v, want the keys alone", got)
				}
			})
		}
		check(s)
		if f.Reopen != nil {
			check(f.Reopen(t, s))
		}
	})

	t.Run("a Push write is the update's one write", func(t *testing.T) {
		s := f.New(t)
		err := s.Update(func(w store.Writer) error {
			if err := w.PutPush(domain.Push{VAPID: domain.VAPIDKeys{Public: "p", Private: "q"}}); err != nil {
				return err
			}
			return w.PutProject(domain.Project{Key: "acme", DisplayName: "acme", Created: t0, Mode: "committed"})
		})
		if err == nil {
			t.Fatal("a second write after a Push write was allowed")
		}
	})

	t.Run("a half-written Push record is refused and changes nothing", func(t *testing.T) {
		s := f.New(t)
		for _, p := range []domain.Push{
			{VAPID: domain.VAPIDKeys{Public: "p"}},
			{Subscription: domain.PushSubscription{Endpoint: "https://e", Auth: "a"}},
		} {
			if err := s.Update(func(w store.Writer) error { return w.PutPush(p) }); err == nil {
				t.Fatalf("%+v was written", p)
			}
		}
		read(t, s, func(r store.Reader) {
			if got := r.Push(); got != (domain.Push{}) {
				t.Fatalf("push = %+v after a refused write", got)
			}
		})
	})
}
