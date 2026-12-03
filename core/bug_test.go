package core_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

const brokenLogin = "Login fails after a password reset\n\nThe form says \"wrong password\" with the new one.\n"

func submitBug(t *testing.T, f fixture, text string) *api.TicketView {
	t.Helper()
	res, err := f.core.SubmitBug(ctx, "acme", api.SubmitBugInput{Text: text, Full: true})
	if err != nil {
		t.Fatalf("submit_bug: %v", err)
	}
	return res.Record
}

func TestTheFirstBugCreatesALongLivedBugsSpecAndAReadyBugOnIt(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	tk := submitBug(t, f, brokenLogin)
	if tk.ID != "acme-2" || tk.Title != "Login fails after a password reset" || tk.Description != brokenLogin ||
		tk.State != domain.Ready || tk.Spec.ID != "acme-1" || !slices.Equal(tk.Labels, []string{domain.BugLabel}) || !tk.Claimable {
		t.Fatalf("Bug %+v", tk)
	}
	if len(tk.Moves) != 1 || tk.Moves[0].Actor != "human" || tk.Moves[0].To != domain.Ready || tk.Moves[0].Via != "submit_bug" {
		t.Fatalf("moves %+v", tk.Moves)
	}
	sp, err := f.core.GetSpec(ctx, "acme", api.GetSpecInput{Spec: "acme-1"})
	if err != nil {
		t.Fatal(err)
	}
	if sp.Title != "Bugs" || !slices.Equal(sp.Labels, []string{domain.LongLivedLabel}) || sp.Body == nil || !strings.Contains(*sp.Body, "Bugs the human opens") {
		t.Fatalf("Spec %+v", sp)
	}
}

func TestASecondBugReusesTheBugsSpecEvenAfterItIsRetitled(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	submitBug(t, f, brokenLogin)
	if _, err := f.core.EditSpec(ctx, "acme", api.EditSpecInput{Spec: "acme-1", Title: ptr("Defects")}); err != nil {
		t.Fatal(err)
	}
	if tk := submitBug(t, f, "The badge is the wrong colour"); tk.Spec.ID != "acme-1" || tk.ID != "acme-3" {
		t.Fatalf("second Bug %+v", tk)
	}
	if specs, err := f.core.FindSpecs(ctx, "acme", api.FindSpecsInput{}); err != nil || len(specs) != 1 {
		t.Fatalf("specs %+v, %v", specs, err)
	}
}

func TestABugIsNotOnTheSmallChangesSpec(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	small := submitSmallChange(t, f, fixTypo).Record
	if bug := submitBug(t, f, brokenLogin); bug.Spec.ID == small.Spec.ID {
		t.Fatalf("the Bug is on %s, the Small Changes Spec", bug.Spec.ID)
	}
}

func TestADraftBugIsADraftTicketWithNoMoves(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	res, err := f.core.SubmitBug(ctx, "acme", api.SubmitBugInput{Text: brokenLogin, Draft: true, Full: true})
	if err != nil {
		t.Fatal(err)
	}
	if tk := res.Record; tk.State != domain.Draft || tk.Claimable || len(tk.Moves) != 0 {
		t.Fatalf("Draft Bug %+v", tk)
	}
}

func TestABugWithNoTextIsInvalid(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	_, err := f.core.SubmitBug(ctx, "acme", api.SubmitBugInput{Text: " \n "})
	wantCode(t, err, api.Invalid, "text")
}

func TestTheBugLabelIsATicketTypeLabel(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	f.spec(t, "acme", "Login") // acme-1

	_, err := f.core.AddLabels(ctx, "acme", api.LabelsInput{Target: "acme-1", Labels: []string{domain.BugLabel}})
	wantCode(t, err, api.Invalid, "labels")
	for _, other := range []string{"prototype", "retro", "stage:spec", "wayfinder:task"} {
		_, err := f.core.CreateTicket(ctx, "acme", api.CreateTicketInput{Spec: "1", Title: "Two", Labels: []string{domain.BugLabel, other}})
		wantCode(t, err, api.Invalid, "labels")
	}
	tk := f.ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: "One", Labels: []string{"ui", domain.BugLabel}})
	_, err = f.core.AddLabels(ctx, "acme", api.LabelsInput{Target: api.Ref(tk.ID), Labels: []string{"retro"}})
	wantCode(t, err, api.Invalid, "labels")
}

func TestAVerdictTagTakesOneOfTheThreeVerdictsOnATicket(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	bug := submitBug(t, f, brokenLogin)
	for _, v := range []string{"confirmed", "not-reproduced", "not-a-bug"} {
		got, err := f.core.SetTags(ctx, "acme", api.SetTagsInput{Target: api.Ref(bug.ID), Tags: map[string]string{"verdict": v}})
		if err != nil || got.Tags["verdict"] != v {
			t.Errorf("verdict %s: %+v, %v", v, got.Tags, err)
		}
	}
	_, err := f.core.SetTags(ctx, "acme", api.SetTagsInput{Target: api.Ref(bug.ID), Tags: map[string]string{"verdict": "maybe"}})
	wantCode(t, err, api.Invalid, "tags")
	_, err = f.core.SetTags(ctx, "acme", api.SetTagsInput{Target: api.Ref(bug.Spec.ID), Tags: map[string]string{"verdict": "confirmed"}})
	wantCode(t, err, api.Invalid, "tags")
}

func TestCreateTicketChecksTheBugTagsAsSetTagsDoes(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	f.spec(t, "acme", "Login") // acme-1
	for _, tags := range []map[string]string{{"verdict": "maybe"}, {"bug": "the login one"}} {
		_, err := f.core.CreateTicket(ctx, "acme", api.CreateTicketInput{Spec: "1", Title: "Fix it", Tags: tags})
		wantCode(t, err, api.Invalid, "tags")
	}
	f.ticket(t, "acme", api.CreateTicketInput{Spec: "1", Title: "Fix it", Tags: map[string]string{"verdict": "confirmed", "bug": "acme-1"}})
}

func TestABugTagNamesABugTicketByItsID(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	bug := submitBug(t, f, brokenLogin)
	f.spec(t, "acme", "Rework the login") // acme-3
	for _, id := range []string{bug.ID, "2"} {
		if _, err := f.core.SetTags(ctx, "acme", api.SetTagsInput{Target: "acme-3", Tags: map[string]string{"bug": id}}); err != nil {
			t.Errorf("bug Tag %s: %v", id, err)
		}
	}
	for _, id := range []string{"the login one", "other-2"} {
		_, err := f.core.SetTags(ctx, "acme", api.SetTagsInput{Target: "acme-3", Tags: map[string]string{"bug": id}})
		wantCode(t, err, api.Invalid, "tags")
	}
}

func TestABugFinishedWithABranchIsAcceptedAndNotSpecLanded(t *testing.T) {
	f := landWorld(t, true)
	tk := submitBug(t, f, brokenLogin)
	if f.getTicket(t, tk.ID).SpecLanded {
		t.Error("a Bug is Spec-landed")
	}
	claim := f.claim(t, api.ClaimInput{Ticket: api.Ref(tk.ID)})
	if _, err := f.core.Finish(ctx, "acme", api.FinishInput{Ticket: api.Ref(tk.ID), ClaimID: claim.ClaimID, Summary: "Fixed.", Branch: tk.ID, Commit: "abc123"}); err != nil {
		t.Fatal(err)
	}
	if v, err := record(f.core.Accept(human, "acme", api.TicketInput{Ticket: api.Ref(tk.ID), Full: true})); err != nil || v.State != domain.Accepted || v.SpecLanded {
		t.Fatalf("accepted Bug %+v, %v", v, err)
	}
}

func TestABugFinishedWithoutABranchIsDoneOnAccept(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	tk := submitBug(t, f, brokenLogin)
	claim := f.claim(t, api.ClaimInput{Ticket: api.Ref(tk.ID)})
	if _, err := f.core.Finish(ctx, "acme", api.FinishInput{Ticket: api.Ref(tk.ID), ClaimID: claim.ClaimID, Summary: "Not reproduced."}); err != nil {
		t.Fatal(err)
	}
	if v, err := record(f.core.Accept(human, "acme", api.TicketInput{Ticket: api.Ref(tk.ID), Full: true})); err != nil || v.State != domain.Done {
		t.Fatalf("accepted Bug %+v, %v", v, err)
	}
}

func TestNeedsMeMarksABugForItsBadge(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	bug := submitBug(t, f, brokenLogin)
	small := submitSmallChange(t, f, fixTypo).Record
	f.setState(t, 2, domain.InReview)
	f.setState(t, 4, domain.InReview)
	v, err := f.core.NeedsMe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]api.NeedsMeRow{}
	for _, g := range v.Groups {
		for _, row := range g.Tickets {
			got[row.ID] = row
		}
	}
	if !got[bug.ID].Bug || got[bug.ID].Retro {
		t.Errorf("a Bug's row: %+v", got[bug.ID])
	}
	if got[small.ID].Bug {
		t.Errorf("a Small Change's row: %+v", got[small.ID])
	}
}

func TestTheVerdictTagReachesTheNeedsMeRowAndTheFindTicketsRow(t *testing.T) {
	f := newFixture(t)
	f.project(t, "acme")
	bug := submitBug(t, f, brokenLogin)
	if _, err := f.core.SetTags(ctx, "acme", api.SetTagsInput{Target: api.Ref(bug.ID), Tags: map[string]string{"verdict": "confirmed"}}); err != nil {
		t.Fatal(err)
	}
	f.setState(t, 2, domain.InReview)
	v, err := f.core.NeedsMe(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if row := v.Groups[0].Tickets[0]; row.ID != bug.ID || row.Verdict != "confirmed" {
		t.Errorf("Needs Me row %+v", row)
	}
	rows, err := f.core.FindTickets(ctx, "acme", api.FindTicketsInput{})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.ID == bug.ID && r.Verdict != "confirmed" {
			t.Errorf("find_tickets row %+v", r)
		}
	}
}
