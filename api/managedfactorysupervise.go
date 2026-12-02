// What the service's supervision of the Managed Factories reads from the
// core and reports to it (Spec code-central-1368).
package api

import (
	"time"

	"github.com/tomoram/code-central/domain"
)

// ExitHumanNeeded is the exit code of a Factory that refused to start or
// stopped for something only the human can fix, as an expired login:
// EX_CONFIG, apart from Go's 2 for a panic and 1 for a fatal log, so the
// service marks its Managed Factory Failed instead of restarting it (ADR
// 0083).
const ExitHumanNeeded = 78

// SupervisedFactory is one Project's Managed Factory as the service's
// supervisor reads it.
type SupervisedFactory struct {
	Project  string
	Settings domain.ManagedFactorySettings
	// ShouldRun is whether the supervisor should run it now.
	ShouldRun bool
	// Stop is the human's Stop mark, when set: it names the control to
	// send a running one.
	Stop *domain.StopMark
}

// ManagedFactoryRunReport is the supervisor's status row for a Managed
// Factory it runs or is about to restart.
type ManagedFactoryRunReport struct {
	// Started are the settings it started with.
	Started domain.ManagedFactorySettings
	// Restarts counts the crashes in this streak, each followed by a
	// restart.
	Restarts int
	// LastLine is the last line it wrote to stderr before crashing.
	LastLine string
	// NextStart is when the service restarts it, and zero while it runs.
	NextStart time.Time
	// Ceiling is whether the crash streak has reached the longest wait,
	// through the runs that follow until a steady one ends the streak.
	Ceiling bool
}

// ManagedFactoryAttention is what notify counts of a Project's Managed
// Factory.
type ManagedFactoryAttention struct {
	Project string
	// Failures counts the times it went Failed, and LastFailure is the
	// latest reason: notify sends one Notification for each.
	Failures    int
	LastFailure string
	// Crashing counts the crash streaks that reached the longest wait, and
	// LastCrash is the latest's last line: notify sends one Notification
	// for each.
	Crashing  int
	LastCrash string
}
