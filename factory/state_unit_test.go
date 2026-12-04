package factory

import (
	"path/filepath"
	"testing"
	"time"
)

func TestALockHeldBrieflyIsTakenWithinTheWait(t *testing.T) {
	path := filepath.Join(t.TempDir(), "acme.json")
	holder, err := (&stateFile{path: path}).lock("acme", 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := (&stateFile{path: path}).lock("acme", 0); err == nil {
		t.Fatal("took a lock another holds, with no wait")
	}

	go func() {
		time.Sleep(50 * time.Millisecond)
		holder.Close()
	}()
	lf, err := (&stateFile{path: path}).lock("acme", 5*time.Second)
	if err != nil {
		t.Fatalf("lock released within the wait: %v", err)
	}
	lf.Close()
}
