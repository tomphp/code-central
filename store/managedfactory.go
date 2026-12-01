package store

import (
	"fmt"
	"time"

	"github.com/tomoram/code-central/domain"
)

// managedFactoryFile is a Project's Managed Factory setting with its marks,
// each mark left out while it isn't set.
type managedFactoryFile struct {
	Host              string           `yaml:"host"`
	Path              string           `yaml:"path"`
	AutoStart         bool             `yaml:"auto_start,omitempty"`
	Harness           string           `yaml:"harness"`
	Model             string           `yaml:"model,omitempty"`
	Effort            string           `yaml:"effort,omitempty"`
	BypassPermissions bool             `yaml:"bypass_permissions,omitempty"`
	NoChat            bool             `yaml:"no_chat,omitempty"`
	PollSeconds       int              `yaml:"poll_seconds"`
	Verbose           bool             `yaml:"verbose,omitempty"`
	HarnessArgs       []string         `yaml:"harness_args,omitempty"`
	Stop              *stopMarkFile    `yaml:"stop,omitempty"`
	Failure           *failureMarkFile `yaml:"failure,omitempty"`
	Start             *startMarkFile   `yaml:"start,omitempty"`
}

type stopMarkFile struct {
	Kind string `yaml:"kind"`
	At   string `yaml:"at"`
}

type failureMarkFile struct {
	Reason string `yaml:"reason"`
	At     string `yaml:"at"`
}

type startMarkFile struct {
	Service string `yaml:"service"`
	At      string `yaml:"at"`
}

func encodeManagedFactory(m *domain.ManagedFactory) *managedFactoryFile {
	if m == nil {
		return nil
	}
	f := &managedFactoryFile{Host: m.Host, Path: m.Path, AutoStart: m.AutoStart, Harness: string(m.Harness), Model: m.Model, Effort: m.Effort,
		BypassPermissions: m.BypassPermissions, NoChat: m.NoChat, PollSeconds: int(m.Poll / time.Second), Verbose: m.Verbose, HarnessArgs: m.HarnessArgs}
	if s := m.Stop; s != nil {
		f.Stop = &stopMarkFile{Kind: string(s.Kind), At: formatTime(s.At)}
	}
	if fl := m.Failure; fl != nil {
		f.Failure = &failureMarkFile{Reason: fl.Reason, At: formatTime(fl.At)}
	}
	if s := m.Start; s != nil {
		f.Start = &startMarkFile{Service: s.Service, At: formatTime(s.At)}
	}
	return f
}

// settings are f's settings as they are saved, unchecked.
func (f *managedFactoryFile) settings() domain.ManagedFactorySettings {
	return domain.ManagedFactorySettings{Host: f.Host, Path: f.Path, AutoStart: f.AutoStart, Harness: domain.Harness(f.Harness), Model: f.Model, Effort: f.Effort,
		BypassPermissions: f.BypassPermissions, NoChat: f.NoChat, Poll: time.Duration(f.PollSeconds) * time.Second, Verbose: f.Verbose, HarnessArgs: f.HarnessArgs}
}

// decodeManagedFactory reads a saved Managed Factory, failing at the first
// field it refuses, which it names.
func decodeManagedFactory(f *managedFactoryFile) (*domain.ManagedFactory, string, error) {
	if f == nil {
		return nil, "", nil
	}
	s, bad := f.settings().Defaulted()
	if bad != nil {
		return nil, "." + bad.Field, bad
	}
	m := &domain.ManagedFactory{ManagedFactorySettings: s}
	if st := f.Stop; st != nil {
		kind := domain.StopKind(st.Kind)
		if kind != domain.StopDrain && kind != domain.StopForce {
			return nil, ".stop.kind", fmt.Errorf("unknown Stop mark kind %q", st.Kind)
		}
		at, err := parseTime(st.At)
		if err != nil {
			return nil, ".stop.at", err
		}
		m.Stop = &domain.StopMark{Kind: kind, At: at}
	}
	if fl := f.Failure; fl != nil {
		at, err := parseTime(fl.At)
		if err != nil {
			return nil, ".failure.at", err
		}
		m.Failure = &domain.ManagedFactoryFailure{Reason: fl.Reason, At: at}
	}
	if st := f.Start; st != nil {
		at, err := parseTime(st.At)
		if err != nil {
			return nil, ".start.at", err
		}
		m.Start = &domain.StartMark{Service: st.Service, At: at}
	}
	return m, "", nil
}
