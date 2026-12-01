package domain

import (
	"fmt"
	"slices"
	"strings"
	"time"
)

// The Managed Factory (Spec code-central-1368): a Project setting naming the
// host and clone a service runs the Project's Factory in, with the marks the
// human's Start, Drain and Force stop and the supervisor's Failures leave on
// it.

// Harness is the agent tool a Factory runs its Turns in.
type Harness string

const (
	HarnessClaude  Harness = "claude"
	HarnessCopilot Harness = "copilot"
)

// Harnesses are the Harnesses a Managed Factory can run.
var Harnesses = []Harness{HarnessClaude, HarnessCopilot}

const (
	// MinManagedFactoryPoll is the shortest poll a Managed Factory takes.
	MinManagedFactoryPoll = 5 * time.Second
	// DefaultManagedFactoryPoll is the poll of a Managed Factory not given one.
	DefaultManagedFactoryPoll = 30 * time.Second
)

// ManagedFactorySettings are what the human sets of a Managed Factory: where
// it runs, whether it starts by itself, and the Factory's options.
type ManagedFactorySettings struct {
	Host              string
	Path              string
	AutoStart         bool
	Harness           Harness
	Model             string
	Effort            string
	BypassPermissions bool
	NoChat            bool
	Poll              time.Duration
	Verbose           bool
	HarnessArgs       []string
}

// ManagedFactoryError refuses a Managed Factory setting, naming its field.
type ManagedFactoryError struct {
	Field, Message, Fix string
}

func (e *ManagedFactoryError) Error() string { return e.Message }

// Defaulted is s with the Harness and poll it leaves out defaulted, or a
// ManagedFactoryError for a missing host or path, an unknown Harness or a
// poll under the minimum.
func (s ManagedFactorySettings) Defaulted() (ManagedFactorySettings, *ManagedFactoryError) {
	if s.Harness == "" {
		s.Harness = HarnessClaude
	}
	if s.Poll == 0 {
		s.Poll = DefaultManagedFactoryPoll
	}
	switch {
	case s.Host == "":
		return s, &ManagedFactoryError{Field: "host", Message: "the Managed Factory has no host", Fix: "name the host whose service runs it"}
	case !isAbsoluteClonePath(s.Path):
		return s, &ManagedFactoryError{Field: "path", Message: fmt.Sprintf("the Managed Factory's path %q isn't absolute", s.Path), Fix: "give the absolute path of the Home Repository's clone on the host"}
	case !slices.Contains(Harnesses, s.Harness):
		return s, &ManagedFactoryError{Field: "harness", Message: fmt.Sprintf("the Harness %q isn't one a Managed Factory runs", s.Harness), Fix: "give claude or copilot"}
	case s.Poll < MinManagedFactoryPoll:
		return s, &ManagedFactoryError{Field: "poll_seconds", Message: fmt.Sprintf("a poll of %s is under the minimum", s.Poll), Fix: fmt.Sprintf("give a poll of at least %s", MinManagedFactoryPoll)}
	}
	return s, nil
}

// StartsLike reports whether s and o start the same Factory: the same Path
// and options, whatever their Host and Auto start.
func (s ManagedFactorySettings) StartsLike(o ManagedFactorySettings) bool {
	return slices.Equal(s.HarnessArgs, o.HarnessArgs) && s.Path == o.Path && s.Harness == o.Harness && s.Model == o.Model &&
		s.Effort == o.Effort && s.BypassPermissions == o.BypassPermissions && s.NoChat == o.NoChat && s.Poll == o.Poll && s.Verbose == o.Verbose
}

// isAbsoluteClonePath reports whether p is absolute on the host's own
// system, which needn't be this one's: rooted, or under a drive letter.
func isAbsoluteClonePath(p string) bool {
	return strings.HasPrefix(p, "/") || (len(p) >= 3 && isASCIILetter(p[0]) && p[1] == ':' && (p[2] == '/' || p[2] == '\\'))
}

// StopKind is how the human stopped a Managed Factory.
type StopKind string

const (
	// StopDrain lets the Factory's Claims finish first.
	StopDrain StopKind = "drain"
	// StopForce ends them at once.
	StopForce StopKind = "force_stop"
)

// StopMark records that the human stopped the Managed Factory, and how.
type StopMark struct {
	Kind StopKind
	At   time.Time
}

// ManagedFactoryFailure records why the supervisor couldn't keep the
// Managed Factory running.
type ManagedFactoryFailure struct {
	Reason string
	At     time.Time
}

// StartMark records that the human started the Managed Factory, naming the
// service that is to run it.
type StartMark struct {
	Service string
	At      time.Time
}

// ManagedFactory is a Project's Managed Factory setting with its marks.
type ManagedFactory struct {
	ManagedFactorySettings
	Stop    *StopMark
	Failure *ManagedFactoryFailure
	Start   *StartMark
}

// Started is m started by the human on service: no Stop mark, no Failure.
func (m ManagedFactory) Started(service string, at time.Time) ManagedFactory {
	m.Stop, m.Failure = nil, nil
	m.Start = &StartMark{Service: service, At: at}
	return m
}

// Stopped is m stopped by the human. A Force stop after a Drain changes the
// mark's kind; a Drain after a Force stop, or after a Drain, keeps the mark.
func (m ManagedFactory) Stopped(kind StopKind, at time.Time) ManagedFactory {
	m.Start = nil
	if m.Stop == nil || (kind == StopForce && m.Stop.Kind == StopDrain) {
		m.Stop = &StopMark{Kind: kind, At: at}
	}
	return m
}

// Failed is m with the supervisor's Failure, which ends any Start mark.
func (m ManagedFactory) Failed(reason string, at time.Time) ManagedFactory {
	m.Start = nil
	m.Failure = &ManagedFactoryFailure{Reason: reason, At: at}
	return m
}

// ShouldRun is whether the supervisor should run m: its Project isn't
// archived, it has no Stop mark and no Failure, and Auto start is on or its
// Start mark names a service whose Registration is live.
func (m ManagedFactory) ShouldRun(archived bool, live func(service string) bool) bool {
	if archived || m.Stop != nil || m.Failure != nil {
		return false
	}
	return m.AutoStart || (m.Start != nil && live(m.Start.Service))
}
