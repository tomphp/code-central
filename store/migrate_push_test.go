package store_test

import (
	"path/filepath"
	"testing"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// Format 67 (code-central-1451) added the global Push record. The real
// chain migrates a format-66 store, which has none, copying every file
// unchanged; it reads as no Push record, and one round-trips.
func TestTheRealChainMigratesAFormat66StoreToThePushFormat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 66\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"),
		"key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\n")
	before := snapshot(t, dir)

	s := openFile(t, dir)
	if m := s.Migrated(); m == nil || m.From != 66 || m.To != store.Format {
		t.Fatalf("migrated = %+v, want a migration from format 66", m)
	}
	after := snapshot(t, dir)
	for rel, content := range before {
		if rel != "store.yaml" && after[rel] != content {
			t.Errorf("%s changed:\n%s", rel, after[rel])
		}
	}
	s.View(func(r store.Reader) error {
		if p := r.Push(); p != (domain.Push{}) {
			t.Errorf("push after migrating = %+v, want none", p)
		}
		return nil
	})
	keys := domain.Push{VAPID: domain.VAPIDKeys{Public: "BPub", Private: "priv"}}
	if err := s.Update(func(w store.Writer) error { return w.PutPush(keys) }); err != nil {
		t.Fatal(err)
	}
	s.View(func(r store.Reader) error {
		if p := r.Push(); p != keys {
			t.Errorf("push after writing = %+v, want the keys", p)
		}
		return nil
	})
}
