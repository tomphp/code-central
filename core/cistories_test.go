package core_test

import (
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

// sharedFailure is acme-5 and acme-8 pushing one commit, whose run fails:
// the CI item lists both.
func sharedFailure() []ciStep {
	return []ciStep{
		{name: "push 5", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
		{name: "push 8", do: push("acme-8", "abc123"), told: []string{"acme-8", "acme-5"}},
		{name: "fails", do: ciRunOn(1, "abc123", "acme-5", domain.CICompleted, domain.CIFailure), told: []string{"acme-5", "acme-8"}},
	}
}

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
		{name: "Land anyway tells every listed Ticket, and nobody when already chosen", steps: append(sharedFailure(),
			ciStep{name: "land anyway", do: landAnyway("acme-8"), told: []string{"acme-5", "acme-8"}},
			ciStep{name: "again", do: landAnyway("acme-5")},
		)},
		{name: "Re-run failed jobs tells every listed Ticket, and nobody when already requested", steps: append(sharedFailure(),
			ciStep{name: "re-run", do: rerun("acme-8"), told: []string{"acme-5", "acme-8"},
				results: map[string]api.CIResult{"acme-5": api.CIRunning, "acme-8": api.CIRunning}},
			ciStep{name: "again", do: rerun("acme-5")},
		)},
		{name: "New fix Ticket tells every listed Ticket, and nobody when one is recorded", steps: append(sharedFailure(),
			ciStep{name: "new fix Ticket", do: newFixTicket("acme-8"), told: []string{"acme-10", "acme-5", "acme-8", "acme-8"},
				results: map[string]api.CIResult{"acme-5": api.CIFailed, "acme-8": api.CIFailed},
				opened: &openedFix{id: "acme-10", spec: "acme-9", title: "Fix the CI failure of acme-8: Third", failed: "acme-8",
					comment: "New fix Ticket: acme-10 fixes this CI failure forward; acme-8 stays Accepted and lands when a later commit passes CI."}},
			ciStep{name: "again", do: newFixTicketRefused("acme-5")},
		)},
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
			{name: "again", do: push("acme-5", "abc123"), told: []string{"acme-10", "acme-5", "acme-5"}, opened: firstFix()},
		}},
		{name: "a Ticket riding onto a failed commit makes its item Auto-fix ready", autoFix: 3, steps: []ciStep{
			{name: "in review", do: moveTo(6, domain.InReview)},
			{name: "push", do: push("acme-6", "abc123"), told: []string{"acme-6"}},
			{name: "fails", do: ciRunOn(1, "abc123", "acme-6", domain.CICompleted, domain.CIFailure), told: []string{"acme-6"}},
			{name: "rides", do: push("acme-5", "abc123"), told: []string{"acme-5", "acme-6", "acme-10", "acme-5", "acme-5"},
				results: map[string]api.CIResult{"acme-5": api.CIFailed}, opened: firstFix()},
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
			{name: "fails", do: ciRunOn(1, "abc123", "acme-5", domain.CICompleted, domain.CIFailure), told: []string{"acme-5", "acme-10", "acme-5", "acme-5"}, opened: firstFix()},
			{name: "fix accepted", do: moveTo(10, domain.Accepted)},
			{name: "fix pushed", do: push("acme-10", "def456"), told: []string{"acme-10"}},
			{name: "fix fails", do: ciRunOn(2, "def456", "acme-10", domain.CICompleted, domain.CIFailure), told: []string{"acme-10"}},
			{name: "no second fix", do: func(t *testing.T, f fixture) { f.noTicket(t, "acme-11") }},
		}},
		{name: "cancelling an auto Fix Ticket hands its failure back and opens no new one", autoFix: 3, steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "fails unswept", do: storedFailedRun(1, "abc123", 5)},
			{name: "opens a fix", do: push("acme-5", "abc123"), told: []string{"acme-10", "acme-5", "acme-5"}},
			{name: "cancel", do: cancel("acme-10"), told: []string{"acme-10"}, results: map[string]api.CIResult{"acme-5": api.CIFailed}},
		}},
		{name: "turning Auto-fix on opens a Fix Ticket for an item already waiting", steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "fails", do: ciRunOn(1, "abc123", "acme-5", domain.CICompleted, domain.CIFailure), told: []string{"acme-5"}},
			{name: "on", do: autoFixOn(3), told: []string{"acme-10", "acme-5", "acme-5"}, opened: firstFix()},
		}},
		{name: "New fix Ticket creates the CI Fixes Spec on first use, then the Fix Ticket, its response and the comment", steps: []ciStep{
			{name: "push 5", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "5 fails", do: ciRunOn(1, "abc123", "acme-5", domain.CICompleted, domain.CIFailure), told: []string{"acme-5"}},
			{name: "first fix", do: newFixTicket("acme-5"), told: []string{"acme-10", "acme-5", "acme-5"},
				opened: &openedFix{id: "acme-10", spec: "acme-9", title: "Fix the CI failure of acme-5: First", failed: "acme-5",
					comment: "New fix Ticket: acme-10 fixes this CI failure forward; acme-5 stays Accepted and lands when a later commit passes CI."}},
			{name: "push 8", do: push("acme-8", "def456"), told: []string{"acme-8"}},
			{name: "8 fails", do: ciRunOn(2, "def456", "acme-8", domain.CICompleted, domain.CIFailure), told: []string{"acme-8"}},
			{name: "second fix", do: newFixTicket("acme-8"), told: []string{"acme-11", "acme-8", "acme-8"},
				opened: &openedFix{id: "acme-11", spec: "acme-9", title: "Fix the CI failure of acme-8: Third", failed: "acme-8",
					comment: "New fix Ticket: acme-11 fixes this CI failure forward; acme-8 stays Accepted and lands when a later commit passes CI."}},
		}},
		{name: "a Fix Ticket marked for a commit but never recorded is recorded on the next sweep, and no second one is opened", autoFix: 3, steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "fails unswept", do: storedFailedRun(1, "abc123", 5)},
			{name: "crash", do: storedFixTicket(1, "Fix the CI failure of acme-5: First", domain.AutoFixMark{Attempt: 1, Commit: "abc123", Covers: []int{5}})},
			{name: "sweeps", do: push("acme-5", "abc123"), told: []string{"acme-5", "acme-5"},
				results: map[string]api.CIResult{"acme-5": api.CIFailed},
				opened: &openedFix{id: "acme-9", spec: "acme-1", title: "Fix the CI failure of acme-5: First", failed: "acme-5",
					mark:    &api.AutoFixMarkView{Attempt: 1, Commit: "abc123", Covers: []string{"acme-5"}},
					comment: "New fix Ticket: acme-9 fixes this CI failure forward; acme-5 stays Accepted and lands when a later commit passes CI."}},
		}},
		{name: "a Fix Ticket never recorded is recorded past the Auto-fix limit", autoFix: 1, steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "fails unswept", do: storedFailedRun(1, "abc123", 5)},
			{name: "attempt 1", do: push("acme-5", "abc123"), told: []string{"acme-10", "acme-5", "acme-5"}},
			{name: "fix accepted", do: moveTo(10, domain.Accepted)},
			{name: "fix pushes", do: push("acme-10", "def456"), told: []string{"acme-10"}},
			{name: "fix fails unswept", do: storedFailedRun(2, "def456", 10)},
			{name: "crash", do: storedFixTicket(9, "Fix the CI failure of acme-10", domain.AutoFixMark{Attempt: 2, Commit: "def456", Covers: []int{10}, Previous: 10})},
			{name: "sweeps", do: push("acme-10", "def456"), told: []string{"acme-10", "acme-10"},
				opened: &openedFix{id: "acme-11", spec: "acme-9", title: "Fix the CI failure of acme-10", failed: "acme-10",
					mark:    &api.AutoFixMarkView{Attempt: 2, Commit: "def456", Covers: []string{"acme-10"}, Previous: "acme-10"},
					comment: "New fix Ticket: acme-11 fixes this CI failure forward; acme-10 stays Accepted and lands when a later commit passes CI."}},
		}},
		{name: "a Fix Ticket whose response is refused under the sweep is recorded by a later sweep", autoFix: 3, steps: []ciStep{
			{name: "push", do: push("acme-5", "abc123"), told: []string{"acme-5"}},
			{name: "fails unswept", do: storedFailedRun(1, "abc123", 5)},
			{name: "sent back once its fix is written", do: afterFixTicket(moveTo(5, domain.InReview))},
			{name: "refused", do: push("acme-5", "abc123"), told: []string{"acme-10"}},
			{name: "accepted again", do: moveTo(5, domain.Accepted)},
			{name: "sweeps", do: push("acme-5", "abc123"), told: []string{"acme-5", "acme-5"},
				results: map[string]api.CIResult{"acme-5": api.CIFailed}, opened: firstFix()},
		}},
	} {
		t.Run(s.name, s.run)
	}
}
