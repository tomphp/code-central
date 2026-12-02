package searchindex_test

import (
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/coretest"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/search"
)

var ctx, human = coretest.Ctx, coretest.Human

// only is the one Hit for query on acme, which must find exactly one.
func only(t *testing.T, f coretest.Fixture, query string) api.SearchHit {
	t.Helper()
	hits := f.Search(t, "acme", api.SearchInput{Query: query})
	if len(hits) != 1 {
		t.Fatalf("search %q found %d Hits, want 1: %+v", query, len(hits), hits)
	}
	return hits[0]
}

func wantHit(t *testing.T, h api.SearchHit, id, field string) {
	t.Helper()
	if h.ID != id || h.Field != field {
		t.Errorf("Hit %s in %s, want %s in %s", h.ID, h.Field, id, field)
	}
}

func TestEveryWrittenTextIsFoundInItsField(t *testing.T) {
	f := coretest.New(t)
	f.Project(t, "acme")
	if _, err := f.Core.CreateSpec(ctx, "acme", api.CreateSpecInput{Title: "Login", Body: "Passwords hashed with argon"}); err != nil {
		t.Fatal(err)
	}
	ticket := func(title string) api.TicketView {
		return f.Ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: title, Description: title + " described", State: domain.Ready})
	}
	commented, asked, failed, givenUp, finished := ticket("Commented"), ticket("Asked"), ticket("Failed"), ticket("Given up"), ticket("Finished")
	claim := func(v api.TicketView) string { return f.Claim(t, api.ClaimInput{Ticket: api.Ref(v.ID)}).ClaimID }

	if _, err := f.Core.Comment(ctx, "acme", api.CommentInput{Ticket: api.Ref(commented.ID), Body: "Seen a flamingo"}); err != nil {
		t.Fatal(err)
	}
	id := claim(asked)
	if _, err := f.Core.PostRound(ctx, "acme", api.PostRoundInput{Ticket: api.Ref(asked.ID), ClaimID: id, Questions: []api.QuestionInput{{Title: "Which pelican", Body: "Pick a heron", Recommended: "The stork"}}}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Core.Answer(human, "acme", api.AnswerInput{Ticket: api.Ref(asked.ID), Question: 1, Text: "An albatross"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Core.ReportFailure(ctx, "acme", api.ReportFailureInput{Ticket: api.Ref(failed.ID), ClaimID: claim(failed), WhatBroke: "The walrus", Why: "w", WhatToFix: "f", WhereWorkStands: "s"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Core.GiveUp(ctx, "acme", api.GiveUpInput{Ticket: api.Ref(givenUp.ID), ClaimID: claim(givenUp), Note: "A narwhal in the way"}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Core.Finish(ctx, "acme", api.FinishInput{Ticket: api.Ref(finished.ID), ClaimID: claim(finished), Summary: "Added the pangolin"}); err != nil {
		t.Fatal(err)
	}

	for query, want := range map[string]struct{ id, field string }{
		"argon":     {"acme-1", search.FieldBody},
		"Commented": {commented.ID, search.FieldTitle},
		"flamingo":  {commented.ID, search.FieldComment},
		"pelican":   {asked.ID, search.FieldRound},
		"heron":     {asked.ID, search.FieldRound},
		"stork":     {asked.ID, search.FieldRound},
		"albatross": {asked.ID, search.FieldRound},
		"walrus":    {failed.ID, search.FieldFailureReport},
		"narwhal":   {givenUp.ID, search.FieldComment},
		"pangolin":  {finished.ID, search.FieldComment},
	} {
		wantHit(t, only(t, f, query), want.id, want.field)
	}
	if hits := f.Search(t, "acme", api.SearchInput{Query: "described"}); len(hits) != 5 || hits[0].Field != search.FieldDescription {
		t.Errorf("every description is searched: %+v", hits)
	}
}

func TestATicketHitCarriesItsSpecAndState(t *testing.T) {
	f := coretest.New(t)
	f.Project(t, "acme")
	f.Spec(t, "acme", "Login")
	f.Ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: "Walrus form"})
	h := only(t, f, "walrus")
	if h.Kind != api.RecordTicket || h.State != domain.Draft || h.SpecID != "acme-1" || h.SpecTitle != "Login" || h.Finished {
		t.Errorf("Hit = %+v", h)
	}
	if len(h.Snippet) == 0 {
		t.Error("the Hit has no snippet")
	}
}

func TestEditingASpecRetitlesItsTickets(t *testing.T) {
	f := coretest.New(t)
	f.Project(t, "acme")
	f.Spec(t, "acme", "Login")
	f.Ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: "Walrus form"})
	title := "Sign in"
	if _, err := f.Core.EditSpec(ctx, "acme", api.EditSpecInput{Spec: "1", Title: &title}); err != nil {
		t.Fatal(err)
	}
	if h := only(t, f, "walrus"); h.SpecTitle != "Sign in" {
		t.Errorf("SpecTitle = %q, want the new title", h.SpecTitle)
	}
}

func TestASpecIsFinishedOnceItsTicketsAre(t *testing.T) {
	f := coretest.New(t)
	f.Project(t, "acme")
	f.Spec(t, "acme", "Walrus")
	if h := only(t, f, "walrus"); h.Finished {
		t.Error("a Spec with no Tickets is finished")
	}
	v := f.Ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: "Form"})
	if _, err := f.Core.Cancel(human, "acme", api.CancelInput{Ticket: api.Ref(v.ID), Reason: "not needed"}); err != nil {
		t.Fatal(err)
	}
	yes := true
	hits := f.Search(t, "acme", api.SearchInput{Query: "walrus", Finished: &yes})
	if len(hits) != 1 || hits[0].ID != "acme-1" {
		t.Errorf("finished Specs = %+v, want acme-1", hits)
	}
}

func TestFiltersNarrowTheHits(t *testing.T) {
	f := coretest.New(t)
	f.Project(t, "acme")
	f.Spec(t, "acme", "Walrus")
	f.Ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: "Walrus form", State: domain.Ready})
	for name, c := range map[string]struct {
		in   api.SearchInput
		want []string
	}{
		"kind":          {api.SearchInput{Kind: api.RecordSpec}, []string{"acme-1"}},
		"state":         {api.SearchInput{State: []domain.State{domain.Ready}}, []string{"acme-2"}},
		"state, not it": {api.SearchInput{State: []domain.State{domain.Draft}}, nil},
		"limit":         {api.SearchInput{Limit: 1}, []string{"acme-1"}},
	} {
		t.Run(name, func(t *testing.T) {
			c.in.Query = "walrus"
			var got []string
			for _, h := range f.Search(t, "acme", c.in) {
				got = append(got, h.ID)
			}
			if len(got) != len(c.want) || (len(got) > 0 && got[0] != c.want[0]) {
				t.Errorf("Hits = %v, want %v", got, c.want)
			}
		})
	}
}

func TestAnEmptyQueryFindsNothing(t *testing.T) {
	f := coretest.New(t)
	f.Project(t, "acme")
	f.Spec(t, "acme", "Walrus")
	if hits := f.Search(t, "acme", api.SearchInput{}); len(hits) != 0 {
		t.Errorf("Hits = %+v", hits)
	}
}

func TestABadInputIsRefused(t *testing.T) {
	f := coretest.New(t)
	f.Project(t, "acme")
	for field, in := range map[string]api.SearchInput{
		"kind":  {Query: "x", Kind: "bogus"},
		"state": {Query: "x", State: []domain.State{"Bogus"}},
		"limit": {Query: "x", Limit: -1},
	} {
		_, err := f.Core.SearchIndex().Search(ctx, "acme", in)
		coretest.WantCode(t, err, api.Invalid, field)
	}
	_, err := f.Core.SearchIndex().Search(ctx, "nope", api.SearchInput{Query: "x"})
	coretest.WantCode(t, err, api.UnknownProject, "")
}

func TestAFullIDFromAnotherProjectFindsThatRecord(t *testing.T) {
	f := coretest.New(t)
	f.Project(t, "acme")
	f.Project(t, "other")
	f.Spec(t, "other", "Walrus")
	h := only(t, f, "other-1")
	if h.ID != "other-1" || !h.Exact {
		t.Errorf("Hit = %+v, want other-1 exactly", h)
	}
}

func TestAnArchivedProjectIsSearched(t *testing.T) {
	f := coretest.New(t)
	f.Project(t, "acme")
	f.Spec(t, "acme", "Walrus")
	if _, err := f.Core.ArchiveProject(human, "acme"); err != nil {
		t.Fatal(err)
	}
	restarted := coretest.On(f.Store, f.Clock)
	wantHit(t, only(t, restarted, "walrus"), "acme-1", search.FieldTitle)
}
