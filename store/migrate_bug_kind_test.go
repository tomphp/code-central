package store_test

import (
	"path/filepath"
	"testing"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// Format 66 (code-central-1402) added bug to the kinds of work a Models
// row may name. The real chain migrates a format-65 store, copying every
// file unchanged, and a bug row round-trips.
func TestTheRealChainMigratesAFormat65StoreToTheBugKindFormat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 65\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"),
		"key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\n")
	before := snapshot(t, dir)

	s := openFile(t, dir)
	if m := s.Migrated(); m == nil || m.From != 65 || m.To != store.Format {
		t.Fatalf("migrated = %+v, want a migration from format 65", m)
	}
	after := snapshot(t, dir)
	for rel, content := range before {
		if rel != "store.yaml" && after[rel] != content {
			t.Errorf("%s changed:\n%s", rel, after[rel])
		}
	}
	bug := domain.KindModels{Kind: domain.BugLabel, ModelRow: domain.ModelRow{Model: "opus"}}
	err := s.Update(func(w store.Writer) error {
		p, _ := w.Project("acme")
		p.Models.Kinds = []domain.KindModels{bug}
		return w.PutProject(p)
	})
	if err != nil {
		t.Fatal(err)
	}
	s.View(func(r store.Reader) error {
		if p, _ := r.Project("acme"); len(p.Models.Kinds) != 1 || p.Models.Kinds[0] != bug {
			t.Errorf("Models kinds after writing = %+v, want the bug row", p.Models.Kinds)
		}
		return nil
	})
}
