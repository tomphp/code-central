package storetest

import (
	"reflect"
	"testing"
	"time"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// runManagedFactory checks a Project's Managed Factory setting, its marks
// included, reads back after it is written, and that removing it leaves
// none.
func runManagedFactory(t *testing.T, f Factory) {
	t.Run("a project's managed factory reads back with its marks after it is written", func(t *testing.T) {
		s := f.New(t)
		m := &domain.ManagedFactory{
			ManagedFactorySettings: domain.ManagedFactorySettings{Host: "laptop", Path: "/src/acme", AutoStart: true, Harness: domain.HarnessCopilot,
				Model: "gpt-5", Effort: "high", BypassPermissions: true, NoChat: true, Poll: 10 * time.Second, Verbose: true, HarnessArgs: []string{"--add-dir", "/tmp"}},
			Stop:    &domain.StopMark{Kind: domain.StopForce, At: t0},
			Failure: &domain.ManagedFactoryFailure{Reason: "copilot isn't installed", At: t0.Add(time.Minute)},
			Start:   &domain.StartMark{Service: "svc-1", At: t0.Add(2 * time.Minute)},
		}
		put(t, s, func(w store.Writer) error {
			return w.PutProject(domain.Project{Key: "acme", DisplayName: "acme", Created: t0, Mode: "committed", ManagedFactory: m})
		})
		check := func(s store.Store, want *domain.ManagedFactory) {
			read(t, s, func(r store.Reader) {
				p, _ := r.Project("acme")
				if !reflect.DeepEqual(p.ManagedFactory, want) {
					t.Errorf("Managed Factory = %+v, want %+v", p.ManagedFactory, want)
				}
			})
		}
		check(s, m)
		if f.Reopen != nil {
			s = f.Reopen(t, s)
			check(s, m)
		}
		put(t, s, func(w store.Writer) error {
			p, _ := w.Project("acme")
			p.ManagedFactory = nil
			return w.PutProject(p)
		})
		check(s, nil)
		if f.Reopen != nil {
			check(f.Reopen(t, s), nil)
		}
	})
}
