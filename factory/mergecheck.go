package factory

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/tomoram/code-central/api"
)

// The Merge Check (code-central-1469): before baseLanding advances a Base
// to a merge it made, it runs the Repository's Check Command on that
// merge's tree, in a throwaway worktree. A failure leaves the Base where
// it was and sends the Tickets back to Ready with the output.

// maxCheckOutputLines is how much of a failed check's output the send-back
// note keeps: its last lines, where a failure is usually reported.
const maxCheckOutputLines = 200

// checkCommand is r's effective Check Command, or "" for none.
func (r *repository) checkCommand() string {
	if c := r.check.Load(); c != nil {
		return *c
	}
	return ""
}

// checkOutcome is how a Check Command ended: passed, or failed with its
// output.
type checkOutcome struct {
	failed bool
	output string
}

// checkMerge runs command in a throwaway worktree of r at merge. An error
// is the check not running at all, as opposed to failing.
func (l *lander) checkMerge(ctx context.Context, r *repository, merge, command string) (checkOutcome, error) {
	scratch, err := os.MkdirTemp("", "code-central-merge-check-")
	if err != nil {
		return checkOutcome{}, err
	}
	dir := filepath.Join(scratch, "tree")
	defer func() {
		os.RemoveAll(scratch)
		r.git.PruneWorktrees()
	}()
	if err := r.git.AddDetachedWorktree(dir, merge); err != nil {
		return checkOutcome{}, err
	}
	return runCheck(ctx, dir, command)
}

// runCheck runs command through the shell in dir, without the Factory's
// service URL, so that a check never writes to the real service.
func runCheck(ctx context.Context, dir, command string) (checkOutcome, error) {
	shell, flag := "sh", "-c"
	if runtime.GOOS == "windows" {
		shell, flag = "cmd", "/C"
	}
	cmd := exec.CommandContext(ctx, shell, flag, command)
	cmd.Dir = dir
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "CODE_CENTRAL_URL=") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	out, err := cmd.CombinedOutput()
	var exit *exec.ExitError
	switch {
	case err == nil:
		return checkOutcome{output: string(out)}, nil
	case errors.As(err, &exit) && ctx.Err() == nil:
		return checkOutcome{failed: true, output: string(out)}, nil
	}
	return checkOutcome{}, err
}

// checksMerge reports whether the Merge Check runs before r's Base
// advances to the merge of o. A merge onto a base that hasn't moved since
// the work's branch was cut makes the tree the session already checked,
// so it isn't a real one.
func (b *baseLanding) checksMerge(p api.ProjectView, r *repository, o reach) bool {
	real := !r.git.IsAncestor(o.tip, o.head)
	return r.policy(p.LandingPolicies()).ChecksMerge(real, r.checkCommand() != "")
}

// mergeChecked runs the Check Command on merge, the tree tickets would
// land at in r, and reports whether the Base may advance to it. When the
// check fails, the Tickets go back to Ready with its output; when it
// can't run, they stay as they are to be tried again next poll.
func (b *baseLanding) mergeChecked(ctx context.Context, tickets []api.TicketView, r *repository, merge, name string) bool {
	l := b.l
	command := r.checkCommand()
	outcome, err := l.checkMerge(ctx, r, merge, command)
	switch {
	case err != nil:
		if ctx.Err() == nil {
			l.printf("warning: %s: can't run the Check Command on the merge%s: %v", name, r.where(), err)
		}
		return false
	case !outcome.failed:
		return true
	}
	base := l.repos.baseOf(r)
	note := fmt.Sprintf("The Factory couldn't land this: the Check Command `%s` fails on the merge of this branch into %s%s at %s, so it left %s where it was.\n\n```\n%s\n```\n\nMerge %s into the branch, fix what fails, run the Check Command, and finish again.",
		command, base, r.where(), short(merge), base, tailLines(outcome.output, maxCheckOutputLines), base)
	for _, tk := range tickets {
		if _, err := l.client.SendBack(ctx, l.project, api.SendBackInput{Ticket: api.Ref(tk.ID), Note: note}); err != nil {
			if ctx.Err() == nil {
				l.printf("%s: send_back: %v", tk.ID, err)
			}
			continue
		}
		l.printf("%s: the Check Command fails on the merge into %s at %s%s: sent back to Ready", tk.ID, base, short(merge), r.where())
	}
	return false
}

// tailLines is the last n lines of s, trimmed, saying how many it left
// out.
func tailLines(s string, n int) string {
	lines := strings.Split(strings.TrimSpace(s), "\n")
	if len(lines) <= n {
		return strings.Join(lines, "\n")
	}
	return fmt.Sprintf("... %d earlier lines left out\n%s", len(lines)-n, strings.Join(lines[len(lines)-n:], "\n"))
}
