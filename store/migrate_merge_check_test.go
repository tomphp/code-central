package store_test

import (
	"path/filepath"
	"testing"

	"github.com/tomoram/code-central/store"
)

func TestTheRealChainMigratesAFormat67StoreToTheMergeCheckFormat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 67\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"), "key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\n")

	s := openFile(t, dir)
	s.View(func(r store.Reader) error {
		p, _ := r.Project("acme")
		if p.MergeCheck {
			t.Error("Merge Check is on, want off until the human turns it on")
		}
		return nil
	})
}
