package core_test

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

// The Auto-accept switches as Go's views give them to the UI (Spec
// code-central-1298): whether a Ticket's switch is offered, and how many
// Tickets turning a Ticket's or a Spec's auto-accept Label on would accept.

// uiTicket reads ref as the UI's Ticket panel does.
func (f fixture) uiTicket(t *testing.T, ref api.Ref) api.TicketView {
	t.Helper()
	v, err := f.core.GetTicket(ctx, "acme", api.GetTicketInput{Ticket: ref, Parts: api.TicketParts(), WithModelChoice: true})
	if err != nil {
		t.Fatalf("get_ticket %s: %v", ref, err)
	}
	return v
}

// uiSpec reads ref as the UI's Spec pane does.
func (f fixture) uiSpec(t *testing.T, ref api.Ref) api.SpecDetail {
	t.Helper()
	v, err := f.core.GetSpec(ctx, "acme", api.GetSpecInput{Spec: ref})
	if err != nil {
		t.Fatalf("get_spec %s: %v", ref, err)
	}
	return v
}

// sweeps adds the auto-accept Label to target and counts the Tickets of
// spec it moved out of In Review.
func (f fixture) sweeps(t *testing.T, spec, target api.Ref) int {
	t.Helper()
	inReview := func() []string {
		var ids []string
		for _, r := range f.uiSpec(t, spec).Tickets {
			if r.State == domain.InReview {
				ids = append(ids, r.ID)
			}
		}
		return ids
	}
	before := inReview()
	f.addLabels(t, target, domain.AutoAcceptLabel)
	after := inReview()
	return len(slices.DeleteFunc(before, func(id string) bool { return slices.Contains(after, id) }))
}

func TestTheSwitchIsOfferedOnATicketWithAnAutoAcceptKindUntilItIsAcceptedDoneOrCancelled(t *testing.T) {
	f := specMergeWorld(t) // acme-1 with an implementation Ticket, acme-2
	for _, stage := range []string{"grilling", "spec", "tickets"} {
		f.ticket(t, "acme", api.CreateTicketInput{Spec: "acme-1", Title: stage, Labels: []string{domain.StagePrefix + stage}}) // acme-3 to acme-5
	}
	f.ticket(t, "acme", api.CreateTicketInput{Spec: "acme-1", Title: "Try", Labels: []string{domain.PrototypeLabel}}) // acme-6
	f.ticket(t, "acme", api.CreateTicketInput{Spec: "acme-1", Title: "Chart", Labels: []string{"wayfinder:chart"}})   // acme-7
	merge := api.Ref(f.openSpecMerge(t, "README").Ticket)
	m, err := f.core.SubmitMap(ctx, "acme", api.SubmitMapInput{Text: "# Offline mode\n\nbody\n"})
	if err != nil {
		t.Fatalf("submit_map: %v", err)
	}
	mapTicket := api.Ref(f.ticket(t, "acme", api.CreateTicketInput{Spec: api.Ref(m.Spec.ID), Title: "In the map"}).ID)

	withKind := map[api.Ref]bool{"acme-2": true, "acme-3": true, "acme-4": true, "acme-5": true, merge: true, "acme-6": false, "acme-7": false, mapTicket: false}
	ended := []domain.State{domain.Accepted, domain.Done, domain.Cancelled}
	for ref, kind := range withKind {
		n, _ := strconv.Atoi(strings.TrimPrefix(string(ref), "acme-"))
		for _, s := range domain.States {
			f.setState(t, n, s)
			want := kind && !slices.Contains(ended, s)
			if got := f.uiTicket(t, ref).AutoAcceptOffered; got != want {
				t.Errorf("%s %s: auto_accept_offered = %v, want %v", ref, s, got, want)
			}
		}
	}
}

func TestATicketsSweepCountsItWhenTurningOnItsLabelWouldAcceptItNow(t *testing.T) {
	cases := []struct {
		name  string
		world func(t *testing.T) fixture
		spec  api.Ref
		ref   api.Ref
		want  int
	}{
		{"an implementation Ticket In Review", func(t *testing.T) fixture {
			f := newFixture(t)
			f.work(t, domain.Ready)
			f.finishWork(t, "acme-2")
			return f
		}, "acme-1", "acme-2", 1},
		{"an implementation Ticket Ready", func(t *testing.T) fixture {
			f := newFixture(t)
			f.work(t, domain.Ready)
			return f
		}, "acme-1", "acme-2", 0},
		{"a Prototype In Review", func(t *testing.T) fixture {
			f := newFixture(t)
			f.work(t)
			f.ticket(t, "acme", api.CreateTicketInput{Spec: "acme-1", Title: "Try", State: domain.Ready, Labels: []string{domain.PrototypeLabel}})
			f.finishTicket(t, "acme-2")
			return f
		}, "acme-1", "acme-2", 0},
		{"a Wayfinder-type Ticket In Review", func(t *testing.T) fixture {
			f := newFixture(t)
			f.work(t)
			f.ticket(t, "acme", api.CreateTicketInput{Spec: "acme-1", Title: "Research", State: domain.Ready, Labels: []string{"wayfinder:research"}})
			f.finishTicket(t, "acme-2")
			return f
		}, "acme-1", "acme-2", 0},
		{"a Spec merge Ticket In Review", func(t *testing.T) fixture {
			f := specMergeWorld(t)
			f.finishTicket(t, api.Ref(f.openSpecMerge(t, "README").Ticket))
			return f
		}, "acme-1", "acme-3", 1},
		{"a grilling Stage In Review", func(t *testing.T) fixture {
			f := newFixture(t)
			f.requirement(t)
			f.finishTicket(t, "acme-3")
			return f
		}, "acme-2", "acme-3", 1},
		{"a Map's Ticket In Review", func(t *testing.T) fixture {
			f := newFixture(t)
			f.mapWith(t, api.CreateTicketInput{Title: "Untyped", State: domain.Ready})
			f.finishTicket(t, "acme-3")
			return f
		}, "acme-1", "acme-3", 0},
		{"a spec Stage In Review with its Spec recommendation", func(t *testing.T) fixture {
			f := newFixture(t)
			f.requirement(t)
			f.finishSpecStage(t, domain.RecommendSplit)
			return f
		}, "acme-2", "acme-4", 1},
		{"a spec Stage In Review without a Spec recommendation", func(t *testing.T) fixture {
			f := newFixture(t)
			f.specInReview(t)
			return f
		}, "acme-2", "acme-4", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := c.world(t)
			if got := f.uiTicket(t, c.ref).AutoAcceptSweep; got != c.want {
				t.Fatalf("auto_accept_sweep = %d, want %d", got, c.want)
			}
			if got := f.sweeps(t, c.spec, c.ref); got != c.want {
				t.Fatalf("the sweep accepted %d, want %d", got, c.want)
			}
		})
	}
}

func TestASpecsSweepCountsExactlyTheTicketsTurningOnItsLabelWouldAccept(t *testing.T) {
	cases := []struct {
		name  string
		world func(t *testing.T) fixture
		spec  api.Ref
		want  int
	}{
		{"implementation Tickets In Review beside a Prototype, one In Progress and one Ready", func(t *testing.T) fixture {
			f := newFixture(t)
			f.work(t, domain.Ready, domain.Ready, domain.Ready, domain.Ready)
			f.finishTicket(t, "acme-2")
			f.finishTicket(t, "acme-3")
			f.ticket(t, "acme", api.CreateTicketInput{Spec: "acme-1", Title: "Try", State: domain.Ready, Labels: []string{domain.PrototypeLabel}})
			f.finishTicket(t, "acme-6")
			f.claim(t, api.ClaimInput{Ticket: "acme-4"})
			return f
		}, "acme-1", 2},
		{"a Requirement with its spec Stage In Review recommending implement", func(t *testing.T) fixture {
			f := newFixture(t)
			f.requirement(t)
			f.finishSpecStage(t, domain.RecommendImplement)
			return f
		}, "acme-2", 1},
		{"a Requirement with its spec Stage In Review without a Spec recommendation", func(t *testing.T) fixture {
			f := newFixture(t)
			f.specInReview(t)
			return f
		}, "acme-2", 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := c.world(t)
			if got := f.uiSpec(t, c.spec).AutoAcceptSweep; got != c.want {
				t.Fatalf("auto_accept_sweep = %d, want %d", got, c.want)
			}
			if got := f.sweeps(t, c.spec, c.spec); got != c.want {
				t.Fatalf("the sweep accepted %d, want %d", got, c.want)
			}
		})
	}
}

func TestAnAgentsGetTicketLeavesTheSwitchFieldsOut(t *testing.T) {
	f := newFixture(t)
	f.work(t, domain.Ready)
	f.finishWork(t, "acme-2")
	if ui := f.uiTicket(t, "acme-2"); !ui.AutoAcceptOffered || ui.AutoAcceptSweep != 1 {
		t.Fatalf("the UI's read: offered %v, sweep %d", ui.AutoAcceptOffered, ui.AutoAcceptSweep)
	}
	for _, in := range []api.GetTicketInput{{Ticket: "acme-2"}, whole("acme-2")} {
		v, err := f.core.GetTicket(ctx, "acme", in)
		if err != nil {
			t.Fatal(err)
		}
		if v.AutoAcceptOffered || v.AutoAcceptSweep != 0 {
			t.Errorf("an agent's get_ticket %v carries offered %v, sweep %d", in.Parts, v.AutoAcceptOffered, v.AutoAcceptSweep)
		}
	}
}
