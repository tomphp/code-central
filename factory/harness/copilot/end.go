// How a Turn ended: the result copilot printed last, its exit, what it
// said on the way, and the neutral Outcome they make.

package copilot

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/tomoram/code-central/factory/harness"
)

// result is the line that ends a run.
type result struct {
	exitCode int
}

// end is how a Turn ended: how copilot exited, its result if it printed
// one, the agent's last text, the message of the last session.error the
// stream carried, what copilot wrote to standard error, the calls it
// denied and whether it ran a review.
type end struct {
	exit         harness.Exit
	result       *result
	lastText     string
	sessionError string
	stderr       string
	denials      []harness.Denial
	reviewCalled bool
}

// Error classes copilot's failures are named by, the ones the Factory
// reads of an Outcome (docs/research/copilot-cli.md, fact 6).
const (
	authFailed      = "authentication_failed"
	modelNotFound   = "model_not_found"
	connectionError = "connection_error"
)

var (
	loginErrors = regexp.MustCompile(`(?m)^Error: (No authentication information found|Authentication token found but could not be validated|Classic Personal Access Tokens)`)
	// modelError is a session.error's message for a model copilot can't
	// run: unknown, or one the account's policy disables.
	modelError  = regexp.MustCompile(`Model ".*" is not available`)
	effortError = regexp.MustCompile(`(?m)^(Error: Reasoning effort ".*" is not supported for model|error: invalid value .* for '--reasoning-effort)`)
	// outageErrors are the standard error of an unreachable API. An HTTP
	// 5xx is unconfirmed (fact 6), so it is no Outage here.
	outageErrors = regexp.MustCompile(`(?m)^(Error: Failed to load models|Copilot could not connect to the Copilot API)`)
	possibleVals = regexp.MustCompile(`\[possible values: ([^\]]+)\]`)
)

// outcome is the end as an Outcome, stopped when its Turn was.
func (e end) outcome(stopped bool) harness.Outcome {
	o := harness.Outcome{
		Kind:         harness.Failed,
		ExitSummary:  e.summary(", no result", ", result exit %d"),
		ExitDetail:   e.summary(", with no result", ", result exitCode %d"),
		Ended:        e.result != nil,
		LastText:     e.lastText,
		Denials:      e.denials,
		ReviewCalled: e.reviewCalled,
	}
	switch {
	case stopped:
		o.Kind = harness.Stopped
	case e.exit == harness.Exit{} && e.result != nil && e.result.exitCode == 0:
		o.Kind = harness.Done
	default:
		e.classify(&o)
	}
	return o
}

// classify sorts a Turn that didn't end well by what copilot said, first
// match winning: an expired or missing login, a rejected model or effort,
// then an Outage; anything else stays failed.
func (e end) classify(o *harness.Outcome) {
	switch {
	case loginErrors.MatchString(e.stderr):
		o.Kind, o.ErrorClass = harness.LoginFailed, authFailed
	case modelError.MatchString(e.sessionError):
		o.Kind, o.ErrorClass, o.LastText = harness.ModelRejected, modelNotFound, e.sessionError
	case effortError.MatchString(e.stderr):
		o.Kind, o.LastText = harness.EffortRejected, strings.TrimSpace(e.stderr[effortError.FindStringIndex(e.stderr)[0]:])
		if m := possibleVals.FindStringSubmatch(e.stderr); m != nil {
			o.Efforts = strings.Split(strings.ReplaceAll(m[1], " ", ""), ",")
		}
	case outageErrors.MatchString(e.stderr):
		o.Kind, o.ErrorClass = harness.Outage, connectionError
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

// maxStderr is how much of copilot's standard error a Turn keeps: its
// errors come first.
const maxStderr = 64 * 1024

// headWriter keeps the first limit bytes written to it.
type headWriter struct {
	limit int
	buf   strings.Builder
}

func (w *headWriter) Write(p []byte) (int, error) {
	if room := w.limit - w.buf.Len(); room > 0 {
		w.buf.Write(p[:min(len(p), room)])
	}
	return len(p), nil
}

func (w *headWriter) String() string { return w.buf.String() }
