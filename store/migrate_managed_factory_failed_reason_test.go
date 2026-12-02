package store_test

import (
	"path/filepath"
	"slices"
	"testing"

	"github.com/tomoram/code-central/store"
)

func TestTheRealChainMigratesAFormat63StoreAndKeepsItsFocusKindsOff(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 63\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"),
		"key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\nfocus_kinds_off:\n  - repository_missing\n  - to_merge\n")

	s := openFile(t, dir)
	s.View(func(r store.Reader) error {
		p, _ := r.Project("acme")
		if want := []string{"repository_missing", "to_merge"}; !slices.Equal(p.FocusKindsOff, want) {
			t.Errorf("focus_kinds_off after migrating = %v, want %v", p.FocusKindsOff, want)
		}
		return nil
	})
}
