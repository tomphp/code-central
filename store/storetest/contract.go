// Package storetest holds the contract suite every store.Store
// implementation must pass. Run it from each implementation's tests with
// a factory that returns a fresh, empty store.
package storetest

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// Factory returns a fresh, empty store. Reopen, when non-nil, closes the
// given store and opens it again from wherever it persists, so the suite
// can check that writes survive a restart.
type Factory struct {
	New    func(t *testing.T) store.Store
	Reopen func(t *testing.T, s store.Store) store.Store
	// BreakUsage, when non-nil, makes every later append to the Project's
	// Usage in s fail, as a full disk would, leaving other Projects'
	// appends alone. A Kind with no way to fail leaves it nil and the
	// failing-append case is skipped.
	BreakUsage func(t *testing.T, s store.Store, project string)
	// Second, when non-nil, opens another handle on the Store s holds, as
	// a second service sharing it would, closed when t ends. A Kind one
	// service holds alone leaves it nil, and the Shared Store cases (two
	// services' Updates at the same moment) are skipped.
	Second func(t *testing.T, s store.Store) store.Store
}

var t0 = time.Date(2026, 11, 7, 9, 30, 0, 0, time.UTC)

// Run runs the contract suite.
func Run(t *testing.T, f Factory) {
	t.Run("a project reads back after it is written", func(t *testing.T) {
		s := f.New(t)
		put(t, s, func(w store.Writer) error {
			return w.PutProject(domain.Project{Key: "acme", DisplayName: "Acme", Created: t0, Mode: "committed"})
		})
		read(t, s, func(r store.Reader) {
			p, ok := r.Project("acme")
			if !ok {
				t.Fatal("project not found")
			}
			if p.DisplayName != "Acme" || !p.Created.Equal(t0) || p.Mode != "committed" {
				t.Fatalf("got %+v", p)
			}
			if _, ok := r.Project("other"); ok {
				t.Fatal("unknown project found")
			}
			if got := len(r.Projects()); got != 1 {
				t.Fatalf("Projects() has %d entries, want 1", got)
			}
		})
	})

	t.Run("an archived project keeps its archived time", func(t *testing.T) {
		s := f.New(t)
		at := t0.Add(time.Hour)
		put(t, s, func(w store.Writer) error {
			return w.PutProject(domain.Project{Key: "acme", DisplayName: "Acme", Created: t0, Mode: "committed", Archived: at})
		})
		check := func(s store.Store) {
			read(t, s, func(r store.Reader) {
				if p, _ := r.Project("acme"); !p.Archived.Equal(at) {
					t.Fatalf("archived = %v, want %v", p.Archived, at)
				}
			})
		}
		check(s)
		if f.Reopen != nil {
			s = f.Reopen(t, s)
			check(s)
		}
		put(t, s, func(w store.Writer) error {
			return w.PutProject(domain.Project{Key: "acme", DisplayName: "Acme", Created: t0, Mode: "committed"})
		})
		read(t, s, func(r store.Reader) {
			if p, _ := r.Project("acme"); !p.Archived.IsZero() {
				t.Fatalf("archived = %v after unarchiving", p.Archived)
			}
		})
	})

	t.Run("specs and tickets read back after they are written", func(t *testing.T) {
		s := f.New(t)
		seedProject(t, s)
		spec := domain.Spec{Number: 1, Title: "Login", Labels: []string{"auth"}, Tags: map[string]string{"area": "web"}, Created: t0, Updated: t0, Body: "# Login\n\nUsers log in.\n"}
		ticket := domain.Ticket{Number: 2, Title: "Form", State: domain.Ready, Spec: 1, Labels: []string{"ui"}, Created: t0, Updated: t0.Add(time.Minute), Description: "Build the form.\n"}
		put(t, s, func(w store.Writer) error { return w.PutSpec("acme", spec) })
		put(t, s, func(w store.Writer) error { return w.PutTicket("acme", ticket) })
		check := func(s store.Store) {
			read(t, s, func(r store.Reader) {
				gs, ok := r.Spec("acme", 1)
				if !ok || gs.Title != "Login" || gs.Body != spec.Body || gs.Labels[0] != "auth" || gs.Tags["area"] != "web" || !gs.Created.Equal(t0) {
					t.Fatalf("spec: got %+v", gs)
				}
				gt, ok := r.Ticket("acme", 2)
				if !ok || gt.Title != "Form" || gt.State != domain.Ready || gt.Spec != 1 || gt.Description != ticket.Description || !gt.Updated.Equal(ticket.Updated) || gt.Labels[0] != "ui" {
					t.Fatalf("ticket: got %+v", gt)
				}
				if len(r.FindSpecs("acme", store.SpecFilter{})) != 1 || len(r.FindTickets("acme", store.TicketFilter{})) != 1 {
					t.Fatal("wrong list lengths")
				}
				if _, ok := r.Ticket("acme", 1); ok {
					t.Fatal("spec number found as a ticket")
				}
			})
		}
		check(s)
		if f.Reopen != nil {
			check(f.Reopen(t, s))
		}
	})

	t.Run("a ticket's claims, failure reports, comments and moves read back after they are written", func(t *testing.T) {
		s := f.New(t)
		seedProject(t, s)
		tk := domain.Ticket{
			Number: 1, Title: "T", State: domain.InReview, Spec: 1, Created: t0, Updated: t0,
			Claims: []domain.Claim{
				{Number: 1, ID: "ABC", SessionID: "sess-1", Started: t0, Ended: t0.Add(time.Hour), EndedBy: "finish"},
				{Number: 2, ID: "DEF", Started: t0.Add(2 * time.Hour)},
			},
			FailureReports: []domain.FailureReport{{Number: 1, Claim: 1, SessionID: "sess-1", Actor: "agent", Time: t0.Add(time.Hour),
				WhatBroke: "Broke.\n", Why: "Why.\n", WhatToFix: "Fix.\n", WhereWorkStands: "Pushed.\n"}},
			Comments: []domain.Comment{{Number: 1, Actor: "agent", Time: t0.Add(time.Hour), Claim: 1, Body: "Did it.\n"}},
			Moves:    []domain.Move{{From: domain.Ready, To: domain.InProgress, Actor: "agent", Time: t0, Claim: 1}},
		}
		put(t, s, func(w store.Writer) error { return w.PutTicket("acme", tk, store.History...) })
		check := func(s store.Store) {
			read(t, s, func(r store.Reader) {
				got, _ := r.Ticket("acme", 1, store.History...)
				if len(got.Claims) != 2 || !reflect.DeepEqual(got.Claims, tk.Claims) {
					t.Fatalf("claims: got %+v", got.Claims)
				}
				if len(got.FailureReports) != 1 || got.FailureReports[0] != tk.FailureReports[0] {
					t.Fatalf("failure reports: got %+v", got.FailureReports)
				}
				if len(got.Comments) != 1 || got.Comments[0] != tk.Comments[0] {
					t.Fatalf("comments: got %+v", got.Comments)
				}
				if len(got.Moves) != 1 || got.Moves[0] != tk.Moves[0] {
					t.Fatalf("moves: got %+v", got.Moves)
				}
			})
		}
		check(s)
		if f.Reopen != nil {
			check(f.Reopen(t, s))
		}
	})

	t.Run("a ticket's rounds read back after they are written, and reads are copies", func(t *testing.T) {
		s := f.New(t)
		seedProject(t, s)
		tk := domain.Ticket{
			Number: 1, Title: "T", State: domain.NeedsAnswer, Spec: 1, Created: t0, Updated: t0,
			Rounds: []domain.Round{{Number: 1, Claim: 1, SessionID: "sess-1", Posted: t0, Questions: []domain.Question{
				{Number: 1, Title: "Which DB?", Body: "Postgres or SQLite?\n", Recommended: "SQLite\n", Status: domain.QuestionAnswered, Answer: "SQLite\n", Closed: t0.Add(time.Minute)},
				{Number: 2, Title: "Name?", Body: "What name?", Status: domain.QuestionOpen},
				{Number: 3, Title: "Skip?", Body: "Skip it?", Status: domain.QuestionDismissed, Closed: t0.Add(time.Hour)},
			}}},
		}
		put(t, s, func(w store.Writer) error { return w.PutTicket("acme", tk, store.Rounds) })
		check := func(s store.Store) {
			read(t, s, func(r store.Reader) {
				got, _ := r.Ticket("acme", 1, store.Rounds)
				if len(got.Rounds) != 1 {
					t.Fatalf("rounds: got %+v", got.Rounds)
				}
				g, w := got.Rounds[0], tk.Rounds[0]
				if g.Number != w.Number || g.Claim != w.Claim || g.SessionID != w.SessionID || !g.Posted.Equal(w.Posted) || !slices.Equal(g.Questions, w.Questions) {
					t.Fatalf("round: got %+v, want %+v", g, w)
				}
				got.Rounds[0].Questions[1].Status = domain.QuestionAnswered
			})
			read(t, s, func(r store.Reader) {
				if again, _ := r.Ticket("acme", 1, store.Rounds); again.Rounds[0].Questions[1].Status != domain.QuestionOpen {
					t.Fatal("changing a read Ticket's Questions changed the store")
				}
			})
		}
		check(s)
		if f.Reopen != nil {
			check(f.Reopen(t, s))
		}
	})

	t.Run("comments and edits read back after they are written", func(t *testing.T) {
		s := f.New(t)
		seedProject(t, s)
		spec := domain.Spec{Number: 1, Title: "Login v2", Created: t0, Updated: t0, Body: "New body.\n",
			Edits: []domain.Edit{{Number: 1, Actor: "agent", Time: t0, Previous: map[string]string{"title": "Login", "body": "# Old\n\nOld body.\n"}}}}
		ticket := domain.Ticket{Number: 2, Title: "Form", State: domain.Draft, Spec: 1, Created: t0, Updated: t0,
			Comments: []domain.Comment{{Number: 1, Actor: "human", Time: t0, Body: "Looks good.\nShip it.\n"}},
			Edits:    []domain.Edit{{Number: 1, Actor: "agent", Time: t0, Previous: map[string]string{"description": ""}}}}
		put(t, s, func(w store.Writer) error { return w.PutSpec("acme", spec) })
		put(t, s, func(w store.Writer) error { return w.PutTicket("acme", ticket, store.Comments, store.Edits) })
		check := func(s store.Store) {
			read(t, s, func(r store.Reader) {
				gs, _ := r.Spec("acme", 1)
				if gs.Body != spec.Body || len(gs.Edits) != 1 || gs.Edits[0].Previous["body"] != "# Old\n\nOld body.\n" ||
					gs.Edits[0].Previous["title"] != "Login" || gs.Edits[0].Actor != "agent" || !gs.Edits[0].Time.Equal(t0) {
					t.Fatalf("spec: got %+v", gs)
				}
				gt, _ := r.Ticket("acme", 2, store.Comments, store.Edits)
				if len(gt.Comments) != 1 || gt.Comments[0] != ticket.Comments[0] {
					t.Fatalf("comments: got %+v", gt.Comments)
				}
				prev, ok := gt.Edits[0].Previous["description"]
				if len(gt.Edits) != 1 || gt.Edits[0].Number != 1 || !ok || prev != "" {
					t.Fatalf("edits: got %+v", gt.Edits)
				}
			})
		}
		check(s)
		if f.Reopen != nil {
			check(f.Reopen(t, s))
		}
	})

	t.Run("a ticket write replaces the previous version", func(t *testing.T) {
		s := f.New(t)
		seedProject(t, s)
		tk := domain.Ticket{Number: 1, Title: "One", State: domain.Draft, Spec: 1, Created: t0, Updated: t0}
		put(t, s, func(w store.Writer) error { return w.PutTicket("acme", tk) })
		tk.Title = "Two"
		put(t, s, func(w store.Writer) error { return w.PutTicket("acme", tk) })
		read(t, s, func(r store.Reader) {
			if got, _ := r.Ticket("acme", 1); got.Title != "Two" {
				t.Fatalf("title %q", got.Title)
			}
		})
	})

	t.Run("records read back are copies", func(t *testing.T) {
		s := f.New(t)
		seedProject(t, s)
		put(t, s, func(w store.Writer) error {
			return w.PutTicket("acme", domain.Ticket{Number: 1, Title: "T", State: domain.Draft, Spec: 1, Labels: []string{"a"}, Created: t0, Updated: t0})
		})
		read(t, s, func(r store.Reader) {
			got, _ := r.Ticket("acme", 1)
			got.Labels[0] = "changed"
		})
		read(t, s, func(r store.Reader) {
			if got, _ := r.Ticket("acme", 1); got.Labels[0] != "a" {
				t.Fatal("mutating a read changed the store")
			}
		})
	})

	t.Run("the ID counter is the highest number in the project plus one", func(t *testing.T) {
		s := f.New(t)
		seedProject(t, s)
		read(t, s, func(r store.Reader) {
			if n := r.NextNumber("acme"); n != 1 {
				t.Fatalf("empty project: NextNumber = %d, want 1", n)
			}
		})
		put(t, s, func(w store.Writer) error {
			return w.PutSpec("acme", domain.Spec{Number: 4, Title: "S", Created: t0, Updated: t0})
		})
		put(t, s, func(w store.Writer) error {
			return w.PutTicket("acme", domain.Ticket{Number: 2, Title: "T", State: domain.Draft, Spec: 4, Created: t0, Updated: t0})
		})
		check := func(s store.Store) {
			read(t, s, func(r store.Reader) {
				if n := r.NextNumber("acme"); n != 5 {
					t.Fatalf("NextNumber = %d, want 5", n)
				}
			})
		}
		check(s)
		if f.Reopen != nil {
			check(f.Reopen(t, s))
		}
	})

	t.Run("an update writes at most one record", func(t *testing.T) {
		s := f.New(t)
		seedProject(t, s)
		err := s.Update(func(w store.Writer) error {
			if err := w.PutSpec("acme", domain.Spec{Number: 1, Title: "S", Created: t0, Updated: t0}); err != nil {
				return err
			}
			return w.PutSpec("acme", domain.Spec{Number: 2, Title: "S", Created: t0, Updated: t0})
		})
		if err == nil {
			t.Fatal("second write in one update was allowed")
		}
	})

	t.Run("a failed update changes nothing", func(t *testing.T) {
		s := f.New(t)
		seedProject(t, s)
		err := s.Update(func(w store.Writer) error {
			return w.PutTicket("nope", domain.Ticket{Number: 1, Title: "T", State: domain.Draft, Spec: 1, Created: t0, Updated: t0})
		})
		if err == nil {
			t.Fatal("write to an unknown project succeeded")
		}
	})

	runHistory(t, f)
	runQueries(t, f)
	runClaimBySession(t, f)
	runTicketCommits(t, f)
	runRecords(t, f)
	runReplacements(t, f)
	runImport(t, f)
	runLinks(t, f)
	runOptions(t, f)
	runPush(t, f)
	runLanding(t, f)
	runCI(t, f)
	runGitHubIssues(t, f)
	runAzureBoards(t, f)
	runCheckCommand(t, f)
	runManagedFactory(t, f)
	runAwaitingTriage(t, f)
	runCIRuns(t, f)
	runUsage(t, f)
	runMove(t, f)
	runServices(t, f)
	runFactoryLease(t, f)
	runRuntime(t, f)
	runManagedFactoryRuns(t, f)
	runStorage(t, f)
	runConcurrency(t, f)
	runChanges(t, f)
}

func seedProject(t *testing.T, s store.Store) {
	t.Helper()
	put(t, s, func(w store.Writer) error {
		return w.PutProject(domain.Project{Key: "acme", DisplayName: "acme", Created: t0, Mode: "committed"})
	})
}

func put(t *testing.T, s store.Store, fn func(store.Writer) error) {
	t.Helper()
	if err := s.Update(fn); err != nil {
		t.Fatalf("update: %v", err)
	}
}

func read(t *testing.T, s store.Store, fn func(store.Reader)) {
	t.Helper()
	if err := s.View(func(r store.Reader) error { fn(r); return nil }); err != nil {
		t.Fatalf("view: %v", err)
	}
}
