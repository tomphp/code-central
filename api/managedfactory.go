package api

import "time"

// ManagedFactoryView is a Project's Managed Factory setting with its marks,
// as the Project view carries it once the human has set it up.
type ManagedFactoryView struct {
	Host              string   `json:"host"`
	Path              string   `json:"path"`
	AutoStart         bool     `json:"auto_start"`
	Harness           string   `json:"harness"`
	Model             string   `json:"model"`
	Effort            string   `json:"effort"`
	BypassPermissions bool     `json:"bypass_permissions"`
	NoChat            bool     `json:"no_chat"`
	PollSeconds       int      `json:"poll_seconds"`
	Verbose           bool     `json:"verbose"`
	HarnessArgs       []string `json:"harness_args"`
	// ShouldRun is whether the supervisor should run it: the Project
	// isn't archived, there is no Stop mark and no Failure, and Auto
	// start is on or the Start mark names a live service.
	ShouldRun bool `json:"should_run"`
	// Stop is the human's Drain or Force stop, while it holds.
	Stop *StopMarkView `json:"stop,omitempty"`
	// Failure is why the supervisor couldn't keep it running, until the
	// next Start.
	Failure *ManagedFactoryFailureView `json:"failure,omitempty"`
	// Start is the human's Start, naming the service that is to run it,
	// until a Stop or a Failure.
	Start *StartMarkView `json:"start,omitempty"`
	// Status is where it stands, as every service sharing the Store reads
	// it on the Factory Status tick.
	Status ManagedFactoryStatus `json:"status"`
	// FactoryStatus is its Heartbeat's online or draining while it is
	// running.
	FactoryStatus FactoryStatusName `json:"factory_status,omitempty"`
	// ServiceHost is the host of the service running it, while one does.
	ServiceHost string `json:"service_host,omitempty"`
	// Restarting is its crash restarts while it waits for its next start.
	Restarting *ManagedFactoryRestartingView `json:"restarting,omitempty"`
	// Started are the Path and options it started with, while a service
	// runs it.
	Started *ManagedFactoryStartedView `json:"started,omitempty"`
	// RestartNeeded is whether Started differs from the settings, so they
	// take effect only once it restarts.
	RestartNeeded bool `json:"restart_needed"`
}

// ManagedFactoryStatus is where a Managed Factory stands. A Project with no
// Managed Factory set up has none.
type ManagedFactoryStatus string

const (
	// ManagedFactoryStopped is stopped by the human, or not to run by
	// itself and not started.
	ManagedFactoryStopped ManagedFactoryStatus = "stopped"
	// ManagedFactoryStarting is to run, or started, with no Heartbeat yet.
	ManagedFactoryStarting ManagedFactoryStatus = "starting"
	// ManagedFactoryRunning is running, with its Heartbeat's status.
	ManagedFactoryRunning ManagedFactoryStatus = "running"
	// ManagedFactoryRestarting crashed and waits for its next start.
	ManagedFactoryRestarting ManagedFactoryStatus = "restarting"
	// ManagedFactoryFailed stopped for something only the human can fix.
	ManagedFactoryFailed ManagedFactoryStatus = "failed"
	// ManagedFactoryWaiting is to run, with no live service on its host.
	ManagedFactoryWaiting ManagedFactoryStatus = "waiting"
	// ManagedFactoryElsewhere is run by a service on another host.
	ManagedFactoryElsewhere ManagedFactoryStatus = "elsewhere"
)

// ManagedFactoryStatuses are the Managed Factory statuses.
func ManagedFactoryStatuses() []ManagedFactoryStatus {
	return []ManagedFactoryStatus{ManagedFactoryStopped, ManagedFactoryStarting, ManagedFactoryRunning, ManagedFactoryRestarting,
		ManagedFactoryFailed, ManagedFactoryWaiting, ManagedFactoryElsewhere}
}

// ManagedFactoryFailedView is a Managed Factory failed item's detail: the
// Failure's reason, the host it runs on, and the action that starts it.
type ManagedFactoryFailedView struct {
	Reason string `json:"reason"`
	Host   string `json:"host"`
	Action string `json:"action"`
}

// ManagedFactoryRestartingView is a crashed Managed Factory's restarts: how
// many, the last line it wrote, and when it next starts.
type ManagedFactoryRestartingView struct {
	Restarts  int       `json:"restarts"`
	LastLine  string    `json:"last_line"`
	NextStart time.Time `json:"next_start"`
}

// ManagedFactoryStartedView is the Path and options a Managed Factory
// started with.
type ManagedFactoryStartedView struct {
	Path              string   `json:"path"`
	Harness           string   `json:"harness"`
	Model             string   `json:"model"`
	Effort            string   `json:"effort"`
	BypassPermissions bool     `json:"bypass_permissions"`
	NoChat            bool     `json:"no_chat"`
	PollSeconds       int      `json:"poll_seconds"`
	Verbose           bool     `json:"verbose"`
	HarnessArgs       []string `json:"harness_args"`
}

// StopMarkView is the Stop mark: drain or force_stop, and when.
type StopMarkView struct {
	Kind string    `json:"kind"`
	At   time.Time `json:"at"`
}

// ManagedFactoryFailureView is the Failure: the reason, and when.
type ManagedFactoryFailureView struct {
	Reason string    `json:"reason"`
	At     time.Time `json:"at"`
}

// StartMarkView is the Start mark: the service that is to run the
// Managed Factory, and when the human started it.
type StartMarkView struct {
	Service string    `json:"service"`
	At      time.Time `json:"at"`
}

// SetManagedFactoryInput is the human's set_managed_factory: the Managed
// Factory's settings whole. Its marks are kept.
type SetManagedFactoryInput struct {
	Host string `json:"host" required:"true" desc:"The host whose service runs the Factory, as its Service Registration names it."`
	Path string `json:"path" required:"true" desc:"The absolute path of the Home Repository's clone on the host."`
	// AutoStart left out is on when the Managed Factory is first set up,
	// and as it was otherwise.
	AutoStart         *bool    `json:"auto_start,omitempty" desc:"Whether the service starts it by itself; on when first set up."`
	Harness           string   `json:"harness,omitempty" desc:"The Harness: claude (the default) or copilot." enum:"claude,copilot"`
	Model             string   `json:"model,omitempty" desc:"The Factory's --model, if any."`
	Effort            string   `json:"effort,omitempty" desc:"The Factory's --effort, if any."`
	BypassPermissions bool     `json:"bypass_permissions,omitempty" desc:"The Factory's --bypass-permissions."`
	NoChat            bool     `json:"no_chat,omitempty" desc:"The Factory's --no-chat."`
	PollSeconds       int      `json:"poll_seconds,omitempty" desc:"The Factory's --poll in seconds: at least 5, 30 when left out."`
	Verbose           bool     `json:"verbose,omitempty" desc:"The Factory's --verbose."`
	HarnessArgs       []string `json:"harness_args,omitempty" desc:"The arguments passed through to the Harness, one per element."`
	// Full asks for the Project in place of the Acknowledgement.
	Full bool `json:"full,omitempty"`
}

// ManagedFactoryInput is the human's remove_managed_factory,
// start_managed_factory, drain_managed_factory and
// force_stop_managed_factory, which take nothing else.
type ManagedFactoryInput struct {
	// Full asks for the Project in place of the Acknowledgement.
	Full bool `json:"full,omitempty"`
}

// ClonePathCheck checks, on the host that saves a Managed Factory, that
// path is a git clone whose committed .mcp.json names project. Its error
// says why not.
type ClonePathCheck func(path, project string) error
