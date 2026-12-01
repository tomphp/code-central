package core_test

import (
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

func TestCIStories(t *testing.T) {
	for _, s := range []ciStory{
		{name: "a push, then its run running and passing", steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}, results: map[string]api.CIResult{"acme-5": api.CIRunning}},
			{name: "running", do: ciRunOn(1, "abc123", "acme-5", domain.CIInProgress, ""), told: []string{"acme-5"}, results: map[string]api.CIResult{"acme-5": api.CIRunning}},
			{name: "passes", do: ciRunOn(1, "abc123", "acme-5", domain.CICompleted, domain.CISuccess), told: []string{"acme-5"}, results: map[string]api.CIResult{"acme-5": api.CIPassed}},
		}},
		{name: "a failed run, then Land anyway", steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "fails", do: ciRunOn(1, "abc123", "acme-5", domain.CICompleted, domain.CIFailure), told: []string{"acme-5"}, results: map[string]api.CIResult{"acme-5": api.CIFailed}},
			{name: "land anyway", do: landAnyway("acme-5"), told: []string{"acme-5"}},
		}},
		{name: "a second push of a commit tells the Ticket that pushed it first", steps: []ciStep{
			{name: "first", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "second", do: push("acme-8", "abc123"), told: []string{"acme-8", "acme-5"},
				results: map[string]api.CIResult{"acme-5": api.CIRunning, "acme-8": api.CIRunning}},
		}},
		{name: "a push tells the Tickets sharing its commit in ascending order", steps: []ciStep{
			{name: "acme-8", do: push("acme-8", "abc123"), told: []string{"acme-8"}},
			{name: "acme-5", do: push("acme-5", "abc123"), told: []string{"acme-5", "acme-8"}},
			{name: "acme-6", do: push("acme-6", "abc123"), told: []string{"acme-6", "acme-5", "acme-8"}},
		}},
		{name: "a duplicate push tells nobody", steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "shared", do: push("acme-8", "abc123"), told: []string{"acme-8", "acme-5"}},
			{name: "again", do: push("acme-8", "abc123")},
		}},
		{name: "a push with CI Tracking off tells nobody", steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "tracking off", do: ciTracking(false)},
			{name: "shared", do: push("acme-8", "abc123")},
		}},
		{name: "a push with Push off tells nobody", steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "push off", do: landing(domain.Landing{Method: domain.LandingMerge, Remote: "origin"})},
			{name: "shared", do: push("acme-8", "abc123")},
		}},
		{name: "a refused push tells nobody", steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "ready", do: moveTo(6, domain.Ready)},
			{name: "refused", do: pushRefused("acme-6", "abc123")},
		}},
		{name: "a duplicate push still sweeps Auto-fix", autoFix: 3, steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "fails unswept", do: storedFailedRun(1, "abc123", 5)},
			{name: "again", do: push("acme-5", "abc123"), told: []string{"acme-10", "acme-5", "acme-5"},
				opened: &openedFix{id: "acme-10", spec: "acme-9", title: "Fix the CI failure of acme-5: First", failed: "acme-5",
					mark:    &api.AutoFixMarkView{Attempt: 1, Commit: "abc123", Covers: []string{"acme-5"}},
					comment: "New fix Ticket: acme-10 fixes this CI failure forward; acme-5 stays Accepted and lands when a later commit passes CI."}},
		}},
		{name: "a Ticket riding onto a failed commit makes its item Auto-fix ready", autoFix: 3, steps: []ciStep{
			{name: "in review", do: moveTo(6, domain.InReview)},
			{name: "push", do: push("acme-6", "abc123"), told: []string{"acme-6"}},
			{name: "fails", do: ciRunOn(1, "abc123", "acme-6", domain.CICompleted, domain.CIFailure), told: []string{"acme-6"}},
			{name: "rides", do: push("acme-5", "abc123"), told: []string{"acme-5", "acme-6", "acme-10", "acme-5", "acme-5"},
				results: map[string]api.CIResult{"acme-5": api.CIFailed},
				opened: &openedFix{id: "acme-10", spec: "acme-9", title: "Fix the CI failure of acme-5: First", failed: "acme-5",
					mark:    &api.AutoFixMarkView{Attempt: 1, Commit: "abc123", Covers: []string{"acme-5"}},
					comment: "New fix Ticket: acme-10 fixes this CI failure forward; acme-5 stays Accepted and lands when a later commit passes CI."}},
		}},
		{name: "a run reported unchanged tells nobody", steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "fails", do: ciRunOn(1, "abc123", "acme-5", domain.CICompleted, domain.CIFailure), told: []string{"acme-5"}},
			{name: "again", do: ciRunOn(1, "abc123", "acme-5", domain.CICompleted, domain.CIFailure)},
		}},
		{name: "a run moved to another commit tells the Ticket it was tracked against", steps: []ciStep{
			{name: "push acme-5", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "push acme-6", do: push("acme-6", "def456"), told: []string{"acme-6"}},
			{name: "running", do: ciRunOn(1, "abc123", "acme-5", domain.CIInProgress, ""), told: []string{"acme-5"}},
			{name: "moved", do: ciRunOn(1, "def456", "acme-6", domain.CIInProgress, ""), told: []string{"acme-5", "acme-6"}},
		}},
		{name: "a run on a commit read by several Tickets tells each in ascending order", steps: []ciStep{
			{name: "acme-8", do: push("acme-8", "abc123"), told: []string{"acme-8"}},
			{name: "acme-6", do: push("acme-6", "abc123"), told: []string{"acme-6", "acme-8"}},
			{name: "acme-5", do: push("acme-5", "abc123"), told: []string{"acme-5", "acme-6", "acme-8"}},
			{name: "passes", do: ciRunOn(1, "abc123", "acme-6", domain.CICompleted, domain.CISuccess), told: []string{"acme-5", "acme-6", "acme-8"},
				results: map[string]api.CIResult{"acme-5": api.CIPassed, "acme-6": api.CIPassed, "acme-8": api.CIPassed}},
		}},
		{name: "with Auto-fix on a failed run opens one Fix Ticket and the limit stops the next", autoFix: 1, steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "fails", do: ciRunOn(1, "abc123", "acme-5", domain.CICompleted, domain.CIFailure), told: []string{"acme-5", "acme-10", "acme-5", "acme-5"},
				opened: &openedFix{id: "acme-10", spec: "acme-9", title: "Fix the CI failure of acme-5: First", failed: "acme-5",
					mark:    &api.AutoFixMarkView{Attempt: 1, Commit: "abc123", Covers: []string{"acme-5"}},
					comment: "New fix Ticket: acme-10 fixes this CI failure forward; acme-5 stays Accepted and lands when a later commit passes CI."}},
			{name: "fix accepted", do: moveTo(10, domain.Accepted)},
			{name: "fix pushed", do: push("acme-10", "def456"), told: []string{"acme-10"}},
			{name: "fix fails", do: ciRunOn(2, "def456", "acme-10", domain.CICompleted, domain.CIFailure), told: []string{"acme-10"}},
			{name: "no second fix", do: func(t *testing.T, f fixture) { f.noTicket(t, "acme-11") }},
		}},
	} {
		t.Run(s.name, s.run)
	}
}
