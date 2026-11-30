package store_test

import (
	"path/filepath"
	"testing"

	"github.com/tomoram/code-central/store"
)

func TestTheRealChainMigratesAFormat60StoreToTheParallelTurnsFormat(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "code-central")
	writeFile(t, filepath.Join(dir, "store.yaml"), "format: 60\n")
	writeFile(t, filepath.Join(dir, "projects/acme/project.yaml"), "key: acme\ndisplay_name: Acme\ncreated: 2026-01-02T03:04:05Z\nmode: committed\n")

	s := openFile(t, dir)
	s.View(func(r store.Reader) error {
		p, _ := r.Project("acme")
		if p.ParallelTurns != 0 || p.ParallelTurnsOrDefault() != 3 {
			t.Errorf("Parallel Turns = %d, default %d, want unset reading 3", p.ParallelTurns, p.ParallelTurnsOrDefault())
		}
		return nil
	})
}
