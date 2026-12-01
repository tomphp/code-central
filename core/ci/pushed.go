// Package ci derives a Project's CI from plain facts, and never reads the
// store (ADR 0078).
package ci

import (
	"slices"

	"github.com/tomoram/code-central/domain"
)

// RecordRepository is the Repository Name a record names, home for one
// naming none, as one written before Repositories existed.
func RecordRepository(home, name string) string {
	if name == "" {
		return home
	}
	return name
}

// RecordName is the Repository Name name as records keep it: "" for the
// Home Repository, named key. RecordRepository is its inverse.
func RecordName(key, name string) string {
	if name == key {
		return ""
	}
	return name
}

// LatestPushed is t's latest pushed commit in any Repository; t must have
// one.
func LatestPushed(t domain.Ticket) domain.PushedCommit {
	return t.PushedCommits[len(t.PushedCommits)-1]
}

// LatestPushedTo is t's latest pushed commit in the Repository name, of
// a Project whose Home Repository is home; ok is false when none was
// pushed there.
func LatestPushedTo(home string, t domain.Ticket, name string) (domain.PushedCommit, bool) {
	for i := len(t.PushedCommits) - 1; i >= 0; i-- {
		if pc := t.PushedCommits[i]; RecordRepository(home, pc.Repository) == name {
			return pc, true
		}
	}
	return domain.PushedCommit{}, false
}

// PushedRepositories is the Repositories t has pushed commits in, in
// the order of their first push.
func PushedRepositories(home string, t domain.Ticket) []string {
	var names []string
	for _, pc := range t.PushedCommits {
		if name := RecordRepository(home, pc.Repository); !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// PushedIn are the commits t pushed in the Repository name, oldest first.
func PushedIn(key string, t domain.Ticket, name string) []domain.PushedCommit {
	var out []domain.PushedCommit
	for _, pc := range t.PushedCommits {
		if RecordRepository(key, pc.Repository) == name {
			out = append(out, pc)
		}
	}
	return out
}
