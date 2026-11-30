// How a Turn ended: the result copilot printed last, its exit, and the
// neutral Outcome they make.

package copilot

import (
	"fmt"

	"github.com/tomoram/code-central/factory/harness"
)

// result is the line that ends a run.
type result struct {
	exitCode int
}

// end is how a Turn ended: how copilot exited, its result if it printed
// one, and the agent's last text.
type end struct {
	exit     harness.Exit
	result   *result
	lastText string
}

// outcome is the end as an Outcome, stopped when its Turn was: done when
// copilot exited 0 with a result of exit code 0, else failed.
func (e end) outcome(stopped bool) harness.Outcome {
	kind := harness.Failed
	switch {
	case stopped:
		kind = harness.Stopped
	case e.exit == harness.Exit{} && e.result != nil && e.result.exitCode == 0:
		kind = harness.Done
	}
	return harness.Outcome{
		Kind:        kind,
		ExitSummary: e.summary(", no result", ", result exit %d"),
		ExitDetail:  e.summary(", with no result", ", result exitCode %d"),
		Ended:       e.result != nil,
		LastText:    e.lastText,
	}
}

// summary is how copilot's process ended, the signal or its exit code,
// then noResult, or the result's exit code as withResult formats it.
func (e end) summary(noResult, withResult string) string {
	s := fmt.Sprintf("exit %d", e.exit.Code)
	if e.exit.Signal != "" {
		s = e.exit.Signal
	}
	if e.result == nil {
		return s + noResult
	}
	return s + fmt.Sprintf(withResult, e.result.exitCode)
}
