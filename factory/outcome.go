package factory

import (
	"context"
	"fmt"
	"strings"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/harness"
)

// afterTurn acts on how a turn ended, and returns the State the Ticket
// was left in, as the Factory read it or moved it; "" when it read none.
// A turn the Factory stopped, or one that ended because the Factory is
// stopping, is left alone.
func (f *factory) afterTurn(ctx context.Context, t *turn, out harness.Outcome) domain.State {
	if ctx.Err() != nil || out.Kind == harness.Stopped || t.stopped.Load() {
		return ""
	}
	c := t.claim
	if out.Kind == harness.LoginFailed {
		f.stopFor(fmt.Sprintf("%s's login has expired or is missing (authentication_failed, on %s): log in with %s, then start the Factory again", f.harness.Name(), c.Ticket, f.harness.LoginCommand()))
		return ""
	}
	if out.Kind != harness.Outage {
		f.turnWentWell(t)
	}
	tk, err := f.client.GetTicket(ctx, f.project, api.Ref(c.Ticket))
	if err != nil {
		f.claimf(c, "%s: get_ticket: %v", c.Ticket, err)
		return ""
	}
	denials := denialsOf(f.runner.harness, out, t.dir)
	covered, uncovered := partition(denials)
	// The Claim may already be dropped by a poll that saw the finish, so
	// liveness here is read from the Ticket alone.
	ended, by := claimEnded(tk, c)
	if ended || tk.State != domain.InProgress {
		// The session ended its turn itself (finish, a Round, give_up):
		// its denials are for the human to see.
		if len(denials) > 0 {
			f.commentDenials(ctx, t, denials)
		}
		if by == "finish" && f.runner.detectsReview() {
			f.checkReview(ctx, t, tk, c.Reviewed || out.ReviewCalled)
		}
		if checksFinish(by, tk.State) {
			if _, failed := checkFinish(ctx, f.repos, f.client, f.project, tk); failed {
				return domain.Failed
			}
		}
		return tk.State
	}
	if !f.live(c.ClaimID) || stoppedNow(tk, c) {
		return tk.State
	}
	switch {
	case out.Kind == harness.Outage:
		f.cutOff(c, out.ErrorClass)
	case out.Kind == harness.ModelRejected:
		if f.reportRejectedModel(ctx, t, out.LastText) {
			return domain.Failed
		}
	case len(covered) > 0:
		if f.postDenials(ctx, t, covered, uncovered) {
			return domain.NeedsAnswer
		}
	default:
		if len(uncovered) > 0 {
			f.commentDenials(ctx, t, uncovered)
		}
		if f.reportStuck(ctx, t, out) {
			return domain.Failed
		}
	}
	return tk.State
}

// comment posts body on c's Ticket, logging a failure.
func (f *factory) comment(ctx context.Context, c claim, body string) {
	if _, err := f.client.Comment(ctx, f.project, api.CommentInput{Ticket: api.Ref(c.Ticket), Body: body}); err != nil {
		f.claimf(c, "%s: comment: %v", c.Ticket, err)
	}
}

// reportStuck files a Failure Report, as the holder, for a turn that
// exited on its own with its Claim still In Progress, and reports
// whether it did.
func (f *factory) reportStuck(ctx context.Context, t *turn, out harness.Outcome) bool {
	c := t.claim
	why := "The agent's last text:\n\n" + out.LastText
	if strings.TrimSpace(out.LastText) == "" {
		why = "The agent printed no text."
	}
	fix := fmt.Sprintf("Read the session (%s, in %s) to see why it stopped, fix the cause and send the Ticket back.", f.harness.ResumeCommand(c.SessionID, nil), t.dir)
	if !out.Ended && len(f.o.harnessArgs) > 0 {
		fix += fmt.Sprintf(" The turn started with the Harness Args %s: if %s rejected one, fix it and restart the Factory.", harness.JoinArgs(f.o.harnessArgs), f.harness.Name())
	}
	return f.reportFailure(ctx, c, &failure{api.ReportFailureInput{
		WhatBroke:       fmt.Sprintf("The turn exited with its Claim still In Progress: %s.", out.ExitDetail),
		Why:             why,
		WhatToFix:       fix,
		WhereWorkStands: f.whereWorkStands(t.dir),
	}})
}

// whereWorkStands names the worktree, its branch and its last commit.
func (f *factory) whereWorkStands(dir string) string {
	branch := "a detached HEAD"
	repo := f.repos.home.git
	if b, err := repo.CurrentBranch(dir); err == nil {
		branch = "branch " + b
	}
	id, subject, err := repo.LastCommit(dir)
	last := strings.TrimSpace(id + " " + subject)
	if err != nil {
		last = "unknown (" + err.Error() + ")"
	}
	return fmt.Sprintf("The worktree %s is on %s. Its last commit is %s.", dir, branch, last)
}
