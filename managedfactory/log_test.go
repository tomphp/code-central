package managedfactory_test

import (
	"fmt"
	"slices"
	"testing"

	"github.com/tomoram/code-central/managedfactory"
)

// The Factory Log keeps the last LogLines lines of each Project, oldest
// first, and nothing of a Project it hasn't seen.
func TestTheFactoryLogKeepsTheLastLinesOfEachProject(t *testing.T) {
	t.Parallel()
	log := managedfactory.NewLog()
	for i := range managedfactory.LogLines + 2 {
		log.Append("acme", fmt.Sprint("acme ", i))
	}
	log.Append("beta", "beta 0")
	acme := log.Lines("acme")
	if len(acme) != managedfactory.LogLines || acme[0] != "acme 2" || acme[len(acme)-1] != fmt.Sprint("acme ", managedfactory.LogLines+1) {
		t.Fatalf("%d lines from %q to %q", len(acme), acme[0], acme[len(acme)-1])
	}
	if got := log.Lines("beta"); !slices.Equal(got, []string{"beta 0"}) {
		t.Fatalf("beta's lines %q", got)
	}
	if got := log.Lines("gamma"); len(got) != 0 {
		t.Fatalf("gamma's lines %q", got)
	}
}
