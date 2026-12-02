package managedfactory_test

import (
	"slices"
	"testing"
	"time"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/managedfactory"
)

// The command line is --managed, each set option as its flag, then -- and
// the Harness Args.
func TestTheCommandLineHasEachSetOptionThenTheHarnessArgs(t *testing.T) {
	t.Parallel()
	all := domain.ManagedFactorySettings{Harness: "codex", Model: "opus", Effort: "high", BypassPermissions: true, NoChat: true,
		Poll: 45 * time.Second, Verbose: true, HarnessArgs: []string{"--allow", "git push"}}
	want := []string{"--managed", "--harness", "codex", "--model", "opus", "--effort", "high", "--bypass-permissions", "--no-chat",
		"--poll", "45s", "--verbose", "--", "--allow", "git push"}
	if got := managedfactory.Args(all); !slices.Equal(got, want) {
		t.Fatalf("args %q, want %q", got, want)
	}
	if got := managedfactory.Args(domain.ManagedFactorySettings{}); !slices.Equal(got, []string{"--managed"}) {
		t.Fatalf("args of no options %q", got)
	}
}
