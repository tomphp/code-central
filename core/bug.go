package core

import (
	"context"
	"slices"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// Bugs (Spec code-central-1397). A Bug is a Ticket labelled bug, on the
// Project's Bugs Spec, a Long-lived Spec: its agent investigates the
// human's report to a Verdict, then fixes it or plans a fix.

// The Bug Tags: verdict is a Bug's Verdict, and bug names the Bug a
// Requirement planning its bigger fix came from.
const (
	VerdictTag = "verdict"
	BugTag     = "bug"
)

// verdicts are the values a verdict Tag may take.
var verdicts = []string{"confirmed", "not-reproduced", "not-a-bug"}

// SubmitBug is submit_bug(text, draft?). It writes, as human whoever
// calls, a Ready (or with draft, Draft) Ticket labelled bug, titled with
// the text's first line, with the text as its description, on the Bugs
// Spec.
func (c *Core) SubmitBug(_ context.Context, key string, in api.SubmitBugInput) (api.Written[api.TicketView], error) {
	title := titleLine(in.Text)
	if title == "" {
		return api.Written[api.TicketView]{}, api.InvalidField("text", "a Bug needs text; its first line becomes the Ticket's title")
	}
	spec, err := c.projectSpecNumber(key, bugsSpec)
	if err != nil {
		return api.Written[api.TicketView]{}, err
	}
	var v api.Written[api.TicketView]
	err = c.store.Update(func(w store.Writer) error {
		if err := foundation.Writable(w, key); err != nil {
			return err
		}
		now := c.now()
		t := domain.Ticket{
			Number: w.NextNumber(key), Title: title, State: submitState(in.Draft), Spec: spec,
			Labels: []string{domain.BugLabel}, Created: now, Updated: now, Description: in.Text,
			Moves: submitMoves(in.Draft, now, "submit_bug"),
		}
		if err := whole.put(w, key, &t); err != nil {
			return err
		}
		v, err = acknowledgeCreate(c.ticketView(w, key, domain.Ticket{}), c.ticketView(w, key, t), in.Full)
		return err
	})
	return v, err
}

// checkBugTags checks the Bug Tags in tags, set on a Ticket or, with
// onSpec, a Spec: a verdict goes only on a Ticket and is one of the
// verdicts, and a bug Tag is a Ticket ID of the Project.
func checkBugTags(key string, tags map[string]string, onSpec bool) error {
	if v, ok := tags[VerdictTag]; ok {
		if onSpec {
			return api.InvalidField("tags", "%q is a Bug's Verdict; it goes on a Ticket, not a Spec", VerdictTag)
		}
		if !slices.Contains(verdicts, v) {
			return api.InvalidField("tags", "%q is not a Verdict; a %q Tag is confirmed, not-reproduced or not-a-bug", v, VerdictTag)
		}
	}
	if id, ok := tags[BugTag]; ok {
		if _, err := api.RefNumber(api.Ref(id), key, "tags"); err != nil {
			return api.InvalidField("tags", "a %q Tag names a Bug by its Ticket ID, %s-<n> or <n>, not %q", BugTag, key, id)
		}
	}
	return nil
}

// bugsSpecBody is the Bugs Spec's body.
const bugsSpecBody = "This Spec holds the Bugs the human opens with Bug in + New. " +
	"Each is investigated to a Verdict, then fixed or planned; " +
	"the Tickets for the remediation actions the human picks open here too.\n"
