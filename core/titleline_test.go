package core_test

import (
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// The Title line (Spec code-central-1480): a title made from free text is
// its first line, clipped to 80 characters at a sentence or a word.

const rest = "\n\nThe rest of the text.\n"

var (
	words15     = strings.Repeat("abcd ", 15)
	longLine    = strings.Repeat("word ", 30) + "end"
	longClipped = strings.Repeat("word ", 15) + "word…"
)

func TestATitleIsTheTextsTitleLine(t *testing.T) {
	cases := []struct{ name, line, want string }{
		{"a short line", "Add a dark mode", "Add a dark mode"},
		{"a line of exactly 80 characters", "Fix the footer. " + strings.Repeat("x", 64), "Fix the footer. " + strings.Repeat("x", 64)},
		{"a short first sentence ending in a full stop", "Fix the footer. " + longLine, "Fix the footer"},
		{"a full stop after a space", "Fix the footer . " + longLine, "Fix the footer"},
		{"a short first sentence ending in a question mark", "Why is the footer wrong? " + longLine, "Why is the footer wrong?"},
		{"a short first sentence ending in an exclamation mark", "The footer is broken! " + longLine, "The footer is broken!"},
		{"a first sentence ending exactly at character 80", words15 + "abcd. More after it.", words15 + "abcd"},
		{"a first sentence of 81 characters", words15 + "abcde. More after it.", strings.TrimSpace(words15) + "…"},
		{"a long line whose 80th character is whitespace", longLine, longClipped},
		{"a full stop not followed by whitespace", "Version 1.2 " + longLine, "Version 1.2 " + strings.Repeat("word ", 12) + "word…"},
		{"a long single word", strings.Repeat("x", 100), strings.Repeat("x", 79) + "…"},
		{"a heading-marked first line", "\n## Dark mode  ", "Dark mode"},
		{"80 multi-byte characters", strings.Repeat("é", 80), strings.Repeat("é", 80)},
		{"81 multi-byte characters", strings.Repeat("é", 81), strings.Repeat("é", 79) + "…"},
		{"multi-byte words across the boundary", strings.Repeat("日本語 ", 25), strings.Repeat("日本語 ", 19) + "日本語…"},
		{"a cut landing after a comma", strings.Repeat("abcd ", 14) + "abcde, fghijklmnop more", strings.Repeat("abcd ", 14) + "abcde…"},
		{"a cut landing after a colon and spaces", strings.Repeat("abcd ", 14) + "abc:   fghijklmnop more", strings.Repeat("abcd ", 14) + "abc…"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := newFixture(t)
			f.project(t, "acme")
			text := c.line + rest
			res, err := f.core.SubmitRequirement(ctx, "acme", api.SubmitRequirementInput{Text: text, Full: true})
			if err != nil {
				t.Fatalf("submit_requirement: %v", err)
			}
			if sp := res.Spec.Record; sp.Title != c.want || sp.Body != text {
				t.Fatalf("title %q, want %q; body %q", sp.Title, c.want, sp.Body)
			}
			for i, stage := range []string{"Grilling", "Spec", "Tickets"} {
				if got := res.Stages[i].Record.Title; got != stage+": "+c.want {
					t.Fatalf("Stage Ticket %d's title %q", i, got)
				}
			}
		})
	}
}

func TestASmallChangesTitleIsItsTitleLine(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	tk := submitSmallChange(t, f, longLine+rest).Record
	if tk.Title != longClipped || tk.Description != longLine+rest {
		t.Fatalf("Small Change %q, %q", tk.Title, tk.Description)
	}
}

func TestANewTicketsTitleIsItsTitleLine(t *testing.T) {
	f := newFixture(t)
	f.plainSpec(t, domain.Done)
	tk := f.newTicket(t, api.NewTicketInput{Spec: "acme-1", Text: longLine + rest, Full: true}).Record
	if tk.Title != longClipped || tk.Description != longLine+rest {
		t.Fatalf("New Ticket %q, %q", tk.Title, tk.Description)
	}
}

func TestAMapsTitleIsItsTitleLine(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	res, err := f.core.SubmitMap(ctx, "acme", api.SubmitMapInput{Text: longLine + rest, Full: true})
	if err != nil {
		t.Fatalf("submit_map: %v", err)
	}
	if sp := res.Spec.Record; sp.Title != longClipped || !strings.HasPrefix(sp.Body, longLine+rest) {
		t.Fatalf("Map %q, %q", sp.Title, sp.Body)
	}
	if got := res.Charting.Record.Title; got != "Charting: "+longClipped {
		t.Fatalf("Charting Ticket %q", got)
	}
}

func TestAPrototypesTitleIsItsTitleLine(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	f.spec(t, "acme", "Dark mode")
	res, err := f.core.SubmitPrototype(ctx, "acme", api.SubmitPrototypeInput{Spec: "acme-1", Text: longLine + rest, Full: true})
	if err != nil {
		t.Fatalf("submit_prototype: %v", err)
	}
	if tk := res.Record; tk.Title != "Prototype: "+longClipped || tk.Description != longLine+rest {
		t.Fatalf("Prototype %q, %q", tk.Title, tk.Description)
	}
}

func TestToRequirementClipsTheIssuesTitleForTheSpecOnly(t *testing.T) {
	f := newFixture(t)
	f.linked(t)
	f.incomingIssue(t, 1, 2)
	if err := f.store.Update(func(w store.Writer) error {
		tk, _ := w.Ticket("acme", 2)
		tk.Title = longLine
		return w.PutTicket("acme", tk)
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := f.core.ToRequirement(human, "acme", api.ToRequirementInput{Ticket: "acme-2"}); err != nil {
		t.Fatalf("to_requirement: %v", err)
	}
	sp := f.specRead(t, "3")
	if sp.Title != longClipped || !strings.HasPrefix(*sp.Body, "# "+longLine+"\n") {
		t.Fatalf("Requirement %q, %q", sp.Title, *sp.Body)
	}
	if got := f.get(t, "4").Title; got != "Grilling: "+longClipped {
		t.Fatalf("grilling Stage Ticket %q", got)
	}
	if got := f.get(t, "2").Title; got != longLine {
		t.Fatalf("the Incoming Issue's title %q, want it whole", got)
	}
}

func TestTitlesGivenDirectlyAreKeptWhole(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	f.spec(t, "acme", "Dark mode")
	title := longLine
	if tk := f.ticket(t, "acme", api.CreateTicketInput{Spec: "acme-1", Title: title}); tk.Title != longLine {
		t.Fatalf("create_ticket %q", tk.Title)
	}
	tk, err := record(f.core.EditTicket(ctx, "acme", api.EditTicketInput{Ticket: "acme-2", Title: &title, Full: true}))
	if err != nil || tk.Title != longLine {
		t.Fatalf("edit_ticket %q, %v", tk.Title, err)
	}
	sp, err := f.core.EditSpec(ctx, "acme", api.EditSpecInput{Spec: "acme-1", Title: &title, Full: true})
	if err != nil || sp.Record.Title != longLine {
		t.Fatalf("edit_spec %+v, %v", sp.Record, err)
	}
}
