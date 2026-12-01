// A Turn run straight through the Harness or the Turn runner, without the
// Factory's loop: the rig builds it for a Script's id and records the
// lines it gets.

package factorytest

import (
	"fmt"
	"slices"
	"sync"
	"testing"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/harness"
)

// Turn is a Turn of id, whose Script the fake Harness runs, in the rig's
// repo, its lines recorded in lines.
func (h *Rig) Turn(id string, lines *Lines) harness.Turn {
	return harness.Turn{
		Dir:     h.Repo,
		Session: "11111111-2222-4333-8444-555555555555",
		Prompt:  "Do the work.\n\nTicket: " + id + "\n",
		Linef:   lines.Linef,
	}
}

// Permissions are the Permissions with the allow and deny rules written
// as the human writes them.
func Permissions(t testing.TB, allow, deny []string) domain.Permissions {
	t.Helper()
	p, err := domain.ParsePermissions(allow, deny)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// Lines records the lines a Turn gives its line function, safe for the
// Turn's goroutines.
type Lines struct {
	mu    sync.Mutex
	lines []string
}

// Linef records one line.
func (l *Lines) Linef(format string, args ...any) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.lines = append(l.lines, fmt.Sprintf(format, args...))
}

// Got is the lines recorded so far.
func (l *Lines) Got() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.Clone(l.lines)
}
