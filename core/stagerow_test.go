package core_test

import (
	"maps"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

func TestATicketRowNamesItsStage(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	f.spec(t, "acme", "Dark mode") // acme-1
	for _, label := range []string{"stage:grilling", "stage:spec", "stage:tickets", "ui"} {
		f.ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: label, Labels: []string{label}}) // acme-2 to acme-5
	}
	want := map[string]domain.StageName{"acme-2": "grilling", "acme-3": "spec", "acme-4": "tickets", "acme-5": ""}

	sp, err := f.core.GetSpec(ctx, "acme", api.GetSpecInput{Spec: "1"})
	if err != nil {
		t.Fatal(err)
	}
	if got := stagesOf(sp.Tickets); !maps.Equal(got, want) {
		t.Fatalf("get_spec rows' stages %v, want %v", got, want)
	}
	rows, err := f.core.FindTickets(ctx, "acme", api.FindTicketsInput{})
	if err != nil {
		t.Fatal(err)
	}
	if got := stagesOf(rows); !maps.Equal(got, want) {
		t.Fatalf("find_tickets rows' stages %v, want %v", got, want)
	}
	for id, stage := range want {
		ui, err := f.core.GetTicket(ctx, "acme", api.GetTicketInput{Ticket: api.Ref(id), WithModelChoice: true})
		if err != nil {
			t.Fatal(err)
		}
		if ui.Stage != stage {
			t.Errorf("%s: the UI's get_ticket stage %q, want %q", id, ui.Stage, stage)
		}
		plain, err := f.core.GetTicket(ctx, "acme", api.GetTicketInput{Ticket: api.Ref(id)})
		if err != nil || plain.Stage != "" {
			t.Errorf("%s: the MCP read carries stage %q (%v)", id, plain.Stage, err)
		}
	}
}

func stagesOf(rows []api.TicketRow) map[string]domain.StageName {
	got := map[string]domain.StageName{}
	for _, row := range rows {
		got[row.ID] = row.Stage
	}
	return got
}
