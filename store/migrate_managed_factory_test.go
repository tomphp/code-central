package store_test

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

func TestTheRealChainMigratesAFormat62StoreToTheManagedFactoryFormat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 62\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"), "key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\n")

	s := openFile(t, dir)
	s.View(func(r store.Reader) error {
		if p, _ := r.Project("acme"); p.ManagedFactory != nil {
			t.Errorf("Managed Factory = %+v, want none", p.ManagedFactory)
		}
		return nil
	})
}

func TestAStoredManagedFactoryReadsWithItsDefaults(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 63\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"), "key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\nmanaged_factory:\n  host: laptop\n  path: /src/acme\n")

	s := openFile(t, dir)
	s.View(func(r store.Reader) error {
		p, _ := r.Project("acme")
		if m := p.ManagedFactory; m == nil || m.Harness != domain.HarnessClaude || m.Poll != 30*time.Second || m.AutoStart {
			t.Errorf("Managed Factory = %+v, want claude polling every 30s with Auto start off", m)
		}
		return nil
	})
}

func TestAStoredManagedFactoryItRefusesFailsTheLoadNamingTheField(t *testing.T) {
	for field, yaml := range map[string]string{
		"managed_factory.harness":   "  host: laptop\n  path: /src/acme\n  harness: codex\n",
		"managed_factory.stop.kind": "  host: laptop\n  path: /src/acme\n  stop: {kind: pause, at: 2026-01-02T03:04:05Z}\n",
	} {
		dir := filepath.Join(t.TempDir(), "code-central")
		writeFile(t, filepath.Join(dir, "store.yaml"), "format: 63\n")
		writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"), "key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\nmanaged_factory:\n"+yaml)

		if _, err := store.Open(dir); err == nil || !strings.Contains(err.Error(), field) {
			t.Errorf("%v, want refused naming %s", err, field)
		}
	}
}
