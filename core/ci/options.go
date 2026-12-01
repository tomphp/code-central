package ci

import (
	"fmt"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

// Option is one failure option's value for a Ticket in a Repository:
// whether its CI item there offers it, the Refusal saying why not when it
// doesn't, and whether it is Chosen, its response already recorded for
// the Ticket's latest pushed commit there.
type Option struct {
	Offered bool
	Refusal string
	Chosen  bool
}

// Options are a Ticket's failure options in one Repository.
type Options map[api.CIFailureOption]Option

// optionOrder is the order the views list the offered options in.
var optionOrder = []api.CIFailureOption{api.OptionRerunCI, api.OptionLandAnyway, api.OptionSendBack, api.OptionNewFixTicket}

// Offered are the options offered, in the order the views list them.
func (os Options) Offered() []api.CIFailureOption {
	out := []api.CIFailureOption{}
	for _, op := range optionOrder {
		if os[op].Offered {
			out = append(out, op)
		}
	}
	return out
}

// Options are t's failure options in the Repository name, given item,
// the CI item listing t there, nil when none does, and landsWithSpec,
// whether t's work there lands with its Spec's.
//
// A CI unavailable item offers none. Otherwise Re-run failed jobs is
// offered under every Landing Method; Land anyway under Merge + Push
// only, since under Branch and Pull Request the human's merge decides,
// and a local-only Repository lands once merged; Send back to fix only
// while the item lists t alone and its work there doesn't land with its
// Spec's; and New fix Ticket for a failure, since a cancelled run has
// nothing to fix forward. Land anyway is Chosen once recorded, Re-run
// failed jobs while its requests wait on the CI Watcher, and New fix
// Ticket never. Send back to fix has no Refusal: send_back refuses by its
// own rules.
func (d *Derivation) Options(t domain.Ticket, name string, item *Item, landsWithSpec bool) Options {
	rc := d.Ticket(t).In(name)
	id := domain.DisplayID(d.key(), t.Number)
	choosing := item != nil && item.Reason != api.ReasonCIUnavailable
	return Options{
		api.OptionRerunCI: offer(choosing, rc != nil && len(rc.Reruns) > 0,
			byState(t, id, "has failed jobs to re-run", id+" has no failed or cancelled CI result to re-run")),
		api.OptionLandAnyway: offer(choosing && d.policyIn(name).OffersLandAnyway(), d.LandAnyway(rc),
			byState(t, id, "lands anyway", d.landAnywayRefusal(id, name, rc))),
		api.OptionSendBack: {Offered: choosing && len(item.Tickets) == 1 && !landsWithSpec},
		api.OptionNewFixTicket: offer(choosing && item.Reason == api.ReasonCIFailed, false,
			byState(t, id, "gets a fix Ticket", id+" has no failed CI result waiting on you to fix")),
	}
}

// offer is an option, its Refusal kept only while it isn't offered.
func offer(offered, chosen bool, refusal string) Option {
	if offered {
		refusal = ""
	}
	return Option{Offered: offered, Refusal: refusal, Chosen: chosen}
}

// byState is why t, shown as id, isn't offered an option: that it isn't
// Accepted, since only an Accepted Ticket whose CI failed does what the
// option does, or otherwise.
func byState(t domain.Ticket, id, does, otherwise string) string {
	if t.State != domain.Accepted {
		return fmt.Sprintf("%s is %s: only an Accepted Ticket whose CI failed %s", id, t.State, does)
	}
	return otherwise
}

// landAnywayRefusal is why the Accepted Ticket shown as id, with answers
// rc in the Repository name, isn't offered Land anyway there.
func (d *Derivation) landAnywayRefusal(id, name string, rc *RepositoryAnswers) string {
	if rc == nil || rc.Failure == nil && !rc.Cancelled {
		where := ""
		if rc != nil {
			where = d.inRepository(name)
		}
		return fmt.Sprintf("%s has no failed or cancelled CI result%s to land anyway", id, where)
	}
	switch policy := d.policyIn(name); {
	case policy.OffersLandAnyway():
	case policy.LandsByPullRequest():
		return fmt.Sprintf("%s lands by Pull Request%s, so your merge on the Code Host decides whether it lands, whatever its CI result", id, d.inRepository(name))
	case policy.LandsOnHumanMerge():
		return fmt.Sprintf("%s lands by Branch%s, so your merge decides whether it lands, whatever its CI result", id, d.inRepository(name))
	case d.localOnly(name):
		return fmt.Sprintf("%s lands in %s once merged, whatever its CI result: %s is local-only, with no Clone URL, so nothing is pushed there", id, name, name)
	default:
		return fmt.Sprintf("%s lands%s once merged, whatever its CI result: it lands by Merge without Push there", id, d.inRepository(name))
	}
	// Unreached: under a Repository's Merge + Push an Accepted Ticket
	// whose CI failed or was cancelled there is on a CI item, which offers
	// Land anyway.
	return fmt.Sprintf("%s's CI item doesn't offer Land anyway", id)
}

// inRepository is " in <name>" while the Project has more than one
// Repository, for a message about the Repository name; "" otherwise.
func (d *Derivation) inRepository(name string) string {
	if len(d.f.Repositories) > 1 {
		return " in " + name
	}
	return ""
}

// localOnly reports whether the Repository name is local-only.
func (d *Derivation) localOnly(name string) bool {
	r, ok := d.repositoryNamed(name)
	return ok && r.LocalOnly
}
