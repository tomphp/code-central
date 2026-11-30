package core

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// Auto-accept (Spec code-central-536, ADR 0037): the human lets finished
// work of chosen kinds skip In Review. The Project's setting is one
// switch per Auto-accept kind, which only the human sets, over HTTP.

// autoAcceptView is p's Auto-accept setting with every kind present.
func autoAcceptView(p domain.Project) api.AutoAcceptView {
	v := api.AutoAcceptView{}
	for _, k := range domain.AutoAcceptKinds {
		v[k] = p.AutoAccepts(k)
	}
	return v
}

// SetAutoAccept is the human's set_auto_accept: turns the Project's
// Auto-accept setting on or off per kind. It applies to finishes from
// now on, accepting nothing already In Review. Like the Project's other
// settings it adds no Move, Edit or Comment.
func (c *Core) SetAutoAccept(ctx context.Context, key string, in api.SetAutoAcceptInput) (api.Written[api.ProjectView], error) {
	if err := foundation.HumanOnly(ctx, "set_auto_accept"); err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	var unknown []string
	for k := range in.Kinds {
		if !k.Valid() {
			unknown = append(unknown, string(k))
		}
	}
	if len(unknown) > 0 {
		sort.Strings(unknown)
		return api.Written[api.ProjectView]{}, api.InvalidField("kinds", "unknown Auto-accept kind %s; the kinds are %s", strings.Join(unknown, ", "), joinKinds())
	}
	var before, after api.ProjectView
	err := c.store.Update(func(w store.Writer) error {
		if err := foundation.Writable(w, key); err != nil {
			return err
		}
		p, _ := w.Project(key)
		before = c.projectView(p)
		was := slices.Clone(p.AutoAccept)
		for k, on := range in.Kinds {
			p.SetAutoAccept(k, on)
		}
		after = c.projectView(p)
		if slices.Equal(p.AutoAccept, was) {
			return nil
		}
		return w.PutProject(p)
	})
	if err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	return acknowledgeProject(before, after, in.Full, c.now())
}

// autoAcceptKind is t's Auto-accept kind, worked out from what it
// carries: its Stage, the Spec merge mark, or Implementation results for
// every other Ticket. A Prototype, a Wayfinder-type Ticket and a Map's
// Ticket have none. sp is t's Spec.
func autoAcceptKind(sp domain.Spec, t domain.Ticket) (domain.AutoAcceptKind, bool) {
	if slices.ContainsFunc(t.Labels, isWayfinderType) || isMap(sp.Labels) {
		return "", false
	}
	switch domain.StageOf(t.Labels) {
	case "grilling":
		return domain.AutoAcceptGrilling, true
	case "spec":
		return domain.AutoAcceptSpec, true
	case "tickets":
		return domain.AutoAcceptTickets, true
	}
	if t.SpecMergeTicket {
		return domain.AutoAcceptMerge, true
	}
	return domain.AutoAcceptImplementation, true
}

// autoAcceptOffered reports whether the UI offers t's Auto-accept switch:
// t has an Auto-accept kind and is not Accepted, Done or Cancelled.
func autoAcceptOffered(sp domain.Spec, t domain.Ticket) bool {
	_, ok := autoAcceptKind(sp, t)
	return ok && !slices.Contains([]domain.State{domain.Accepted, domain.Done, domain.Cancelled}, t.State)
}

// autoAcceptable is t's Auto-accept kind when an auto-accept cause would
// accept t now: t is In Review, has an Auto-accept kind, and is not a
// spec Stage still waiting for its Spec recommendation. A finish's
// auto-accept, the auto-accept Label's sweep and the counts the UI
// confirms before it all go by it.
func autoAcceptable(sp domain.Spec, t domain.Ticket) (domain.AutoAcceptKind, bool) {
	kind, ok := autoAcceptKind(sp, t)
	if !ok || t.State != domain.InReview || kind == domain.AutoAcceptSpec && t.Recommendation == "" {
		return "", false
	}
	return kind, true
}

// autoAcceptSweep counts the tickets of sp turning on an auto-accept
// Label that covers them would accept now.
func autoAcceptSweep(sp domain.Spec, tickets []domain.Ticket) int {
	n := 0
	for _, t := range tickets {
		if _, ok := autoAcceptable(sp, t); ok {
			n++
		}
	}
	return n
}

// autoAcceptCause is why t is auto-accept eligible in Project p, with sp
// its Spec: the first cause that applies (the Label on t, the Label on
// sp, then p's setting for t's kind), or false when none does or t isn't
// autoAcceptable.
func autoAcceptCause(p domain.Project, sp domain.Spec, t domain.Ticket) (domain.AutoAcceptCause, bool) {
	kind, ok := autoAcceptable(sp, t)
	switch {
	case !ok:
		return "", false
	case slices.Contains(t.Labels, domain.AutoAcceptLabel):
		return domain.CauseTicketLabel, true
	case slices.Contains(sp.Labels, domain.AutoAcceptLabel):
		return domain.CauseSpecLabel, true
	case p.AutoAccepts(kind):
		return domain.CauseProject, true
	}
	return "", false
}

// autoAccept ends finish's write: when t, now In Review, is auto-accept
// eligible it carries out the human's accept in the same write, else it
// writes t as it is.
func (c *Core) autoAccept(ctx context.Context, w store.Writer, key string, t domain.Ticket, now time.Time) error {
	p, _ := w.Project(key)
	sp, _ := w.Spec(key, t.Spec)
	if cause, ok := autoAcceptCause(p, sp, t); ok {
		im, accepted, err := c.acceptOnBehalf(ctx, w, key, t, cause, now)
		if err != nil {
			return err
		}
		if accepted {
			return putRecords(w, key, im)
		}
	}
	return w.PutTicket(key, t, whole...)
}

// acceptOnBehalf is the human's accept of t, In Review and auto-accept
// eligible for cause, as the records it rewrites and creates, t among
// them; it writes nothing itself. A spec Stage recommending implement is
// implemented, any other Ticket (a spec Stage recommending split too) is
// accepted. The accepting Move's Actor is human, with the cause.
// accepted is false, with no records, when implement isn't allowed just
// now, so the spec Stage stays In Review for the human.
func (c *Core) acceptOnBehalf(ctx context.Context, r store.Reader, key string, t domain.Ticket, cause domain.AutoAcceptCause, now time.Time) (im store.Import, accepted bool, err error) {
	human := api.WithActor(ctx, api.Human)
	if t.Recommendation == domain.RecommendImplement {
		done, err := c.implementStep(human, r, key, &t, cause, now)
		var e *api.Error
		if errors.As(err, &e) && e.Code == api.ActionNotAllowed {
			return store.Import{}, false, nil
		}
		if err != nil {
			return store.Import{}, false, err
		}
		return done.records(t), true, nil
	}
	if err := acceptStep(human, &t, key, cause, now); err != nil {
		return store.Import{}, false, err
	}
	t.Updated = now
	return store.Import{Rewritten: []domain.Ticket{t}}, true, nil
}

// sweepAutoAccept is the write that gives a Spec or a Ticket the
// auto-accept Label, given target, that record alone, already labelled:
// every Ticket the Label now covers that is In Review and eligible is
// accepted on the human's behalf in the same write.
func (c *Core) sweepAutoAccept(ctx context.Context, r store.Reader, key string, target store.Import, now time.Time) (store.Import, error) {
	p, _ := r.Project(key)
	var sp domain.Spec
	var covered []domain.Ticket
	im := target
	if len(target.RewrittenSpecs) == 1 {
		sp = target.RewrittenSpecs[0]
		// An accepted Ticket is rewritten whole.
		covered = r.FindTickets(key, store.TicketFilter{Spec: []int{sp.Number}, States: []domain.State{domain.InReview}, Parts: whole})
	} else {
		// The labelled Ticket is written once, accepted or as it is.
		covered, im = target.Rewritten, store.Import{}
		sp, _ = r.Spec(key, covered[0].Spec)
	}
	for _, t := range covered {
		cause, ok := autoAcceptCause(p, sp, t)
		if !ok {
			continue
		}
		done, accepted, err := c.acceptOnBehalf(ctx, r, key, t, cause, now)
		if err != nil {
			return store.Import{}, err
		}
		if accepted {
			im.Tickets = append(im.Tickets, done.Tickets...)
			im.Rewritten = append(im.Rewritten, done.Rewritten...)
		}
	}
	if len(im.RewrittenSpecs) == 0 && len(im.Rewritten) == 0 {
		return target, nil
	}
	return im, nil
}

// putRecords makes im the update's one write: a lone rewritten Spec or
// Ticket by its own put, and anything more as one Import.
func putRecords(w store.Writer, key string, im store.Import) error {
	if len(im.Specs) == 0 && len(im.Tickets) == 0 {
		switch {
		case len(im.RewrittenSpecs) == 1 && len(im.Rewritten) == 0:
			return w.PutSpec(key, im.RewrittenSpecs[0])
		case len(im.RewrittenSpecs) == 0 && len(im.Rewritten) == 1:
			// An Import's Tickets are whole, so this write is too.
			return w.PutTicket(key, im.Rewritten[0], whole...)
		}
	}
	return w.PutImport(key, im)
}

// joinKinds lists the Auto-accept kinds for an error message.
func joinKinds() string {
	names := make([]string, 0, len(domain.AutoAcceptKinds))
	for _, k := range domain.AutoAcceptKinds {
		names = append(names, fmt.Sprintf("%q", k))
	}
	return strings.Join(names, ", ")
}
