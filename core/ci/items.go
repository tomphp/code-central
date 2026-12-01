package ci

import (
	"cmp"
	"slices"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
)

// CI items (code-central-432): CI failed, CI cancelled and CI unavailable
// are each one Needs Me item per pushed commit, listing the Tickets
// whose latest pushed commit it is and that wait on it, across Specs.

// Item is one CI item: its reason, the Repository Name and commit, the
// Tickets it lists, since when it waits (the earliest of theirs), the
// detail of its reason and its CI result.
type Item struct {
	Reason      api.NeedsMeReason
	Repository  string
	Commit      string
	Tickets     []domain.Ticket
	Since       time.Time
	Failure     *api.CIFailureSummary
	Unavailable *api.CIUnavailableView
	Result      api.CIResult
}

// Items are the CI items listing some Tickets, and which list each.
type Items struct {
	// List is the items in order of their first listed Ticket.
	List []Item
	// listedBy are the indexes in List of the items listing each Ticket,
	// in landing order, by number.
	listedBy map[int][]int
}

// Of are the items listing t, one per Repository, in landing order.
func (is Items) Of(t domain.Ticket) []Item {
	var out []Item
	for _, i := range is.listedBy[t.Number] {
		out = append(out, is.List[i])
	}
	return out
}

// Items works out the CI items listing tickets, whose Needs Me reasons
// are CI items': one per Repository, pushed commit and reason, listing its
// Tickets accepted earliest first, waiting since the earliest of theirs.
// A Ticket is listed on an item for each Repository where it is CI
// failed, CI cancelled or CI unavailable.
func (d *Derivation) Items(tickets []domain.Ticket) Items {
	is := Items{listedBy: map[int][]int{}}
	byEntered := slices.Clone(tickets)
	slices.SortFunc(byEntered, func(a, b domain.Ticket) int {
		return cmp.Or(foundation.Entered(a).Compare(foundation.Entered(b)), cmp.Compare(a.Number, b.Number))
	})
	for _, t := range byEntered {
		for _, rc := range d.Ticket(t).Repositories {
			if rc.ItemReason == "" {
				continue
			}
			i := slices.IndexFunc(is.List, func(it Item) bool {
				return it.Repository == rc.Name && it.Commit == rc.Latest.Commit && it.Reason == rc.ItemReason
			})
			if i < 0 {
				// Only the detail of its reason is set: a running commit has
				// no failure, and a failed or cancelled one isn't unavailable.
				is.List = append(is.List, Item{Reason: rc.ItemReason, Repository: rc.Name, Commit: rc.Latest.Commit, Since: rc.ItemSince,
					Failure: rc.Failure, Unavailable: rc.Unavailable, Result: rc.Result})
				i = len(is.List) - 1
			}
			it := &is.List[i]
			it.Tickets = append(it.Tickets, t)
			if rc.ItemSince.Before(it.Since) {
				it.Since = rc.ItemSince
			}
			is.listedBy[t.Number] = append(is.listedBy[t.Number], i)
		}
	}
	return is
}

// itemReason is the reason of the CI item listing a Ticket in rc's
// Repository, and since when, or "" when none lists it there.
func itemReason(rc *RepositoryAnswers) (api.NeedsMeReason, time.Time) {
	switch {
	case rc.Failure != nil:
		return api.ReasonCIFailed, rc.Since
	case rc.Cancelled:
		return api.ReasonCICancelled, rc.Since
	case rc.Unavailable != nil:
		return api.ReasonCIUnavailable, rc.Unavailable.Pushed
	}
	return "", time.Time{}
}
