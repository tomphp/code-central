package factory

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/factory/harness"
)

// deniedCall is a call a turn had denied, with the Permission Rule that
// allows it; covered is false for a call no Permission Rule kind covers.
type deniedCall struct {
	harness.Denial
	rule    domain.PermissionRule
	covered bool
}

func (d deniedCall) isCovered() bool { return d.covered }

// text is the call as the Harness made it.
func (d deniedCall) text() string { return d.Tool + " " + denialInput(d.Denial) }

// denialInput is the call's input re-encoded with sorted keys, so the
// same call reads the same however it was printed.
func denialInput(d harness.Denial) string {
	var v any
	if json.Unmarshal(d.Input, &v) != nil {
		return string(d.Input)
	}
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return strings.TrimSpace(b.String())
}

// denialsOf is the distinct calls out's turn, run in the worktree dir,
// had denied, with the Permission Rules that allow them. None for a
// Harness with no denial list.
func denialsOf(h harness.Harness, out harness.Outcome, dir string) []deniedCall {
	rules := h.Denials()
	if rules == nil {
		return nil
	}
	seen := map[string]bool{}
	var calls []deniedCall
	for _, d := range out.Denials {
		r, ok := rules.Rule(d, dir)
		call := deniedCall{d, r, ok}
		if !seen[call.text()] {
			seen[call.text()] = true
			calls = append(calls, call)
		}
	}
	return calls
}

// partition splits calls into those a Permission Rule covers and those
// none does.
func partition(calls []deniedCall) (covered, uncovered []deniedCall) {
	for _, d := range calls {
		if d.covered {
			covered = append(covered, d)
		} else {
			uncovered = append(uncovered, d)
		}
	}
	return covered, uncovered
}

// postDenials posts a Round asking the human about the Permission Rule of
// each covered call t's turn had denied, having commented on the
// uncovered ones, and saves it so the answers can be read. It reports
// whether it posted the Round.
func (f *factory) postDenials(ctx context.Context, t *turn, covered, uncovered []deniedCall) bool {
	c := t.claim
	if len(uncovered) > 0 {
		f.commentDenials(ctx, t, uncovered)
	}
	var qs []api.QuestionInput
	var rules []string
	for _, d := range covered {
		r := d.rule.String()
		rules = append(rules, r)
		qs = append(qs, api.QuestionInput{
			Title: "Allow " + shorten(r, 100) + "?",
			Body: fmt.Sprintf("%s denied this call, so the agent's turn stopped:\n\n```\n%s\n```\n\n"+
				"The Permission Rule that allows it is `%s`. Answer one of:\n\n"+
				"- `allow`: allow `%s` for the rest of this Claim\n"+
				"- `allow <rule>`: allow another Permission Rule for the rest of this Claim, such as `shell(npm:*)`\n"+
				"- `allow for project`: allow `%s` from now on, for every Claim in this Project\n"+
				"- `allow for project <rule>`: allow another Permission Rule for every Claim in this Project\n"+
				"- `deny <why>`: don't allow it, and tell the agent why\n",
				f.harness.DisplayName(), d.text(), r, r, r),
		})
	}
	res, err := f.client.PostRound(ctx, f.project, api.PostRoundInput{Ticket: api.Ref(c.Ticket), ClaimID: c.ClaimID, SessionID: c.SessionID, Questions: qs})
	if err != nil {
		f.claimf(c, "%s: post_round: %v", c.Ticket, err)
		return false
	}
	if err := f.updateClaim(c.ClaimID, func(c *claim) { c.Denials = &denialRound{Round: res.Round, Rules: rules} }); err != nil {
		f.claimf(c, "%s: can't write the state file: %v", c.Ticket, err)
	}
	f.claimf(c, "%s: the turn stopped on %d denied call(s): posted Round %d", c.Ticket, len(covered), res.Round)
	return true
}

// commentDenials lists on the Ticket the calls t's turn had denied, for a
// turn that ended its own way or that no Round can allow.
func (f *factory) commentDenials(ctx context.Context, t *turn, calls []deniedCall) {
	c := t.claim
	body := fmt.Sprintf("code-central-factory: %s denied these calls during the last turn (session %s)", f.harness.DisplayName(), c.SessionID)
	if slices.ContainsFunc(calls, deniedCall.isCovered) {
		body += ". To allow them from now on, add their Permission Rules to the allow list in Project Options → Permissions"
	}
	f.comment(ctx, c, body+":\n"+denialList(calls))
}

// denialList is the denied calls' Permission Rules, a Markdown list item
// each, every one on a line of its own.
func denialList(calls []deniedCall) string {
	var b strings.Builder
	for _, d := range calls {
		if d.covered {
			fmt.Fprintf(&b, "\n- `%s`", d.rule)
		} else {
			fmt.Fprintf(&b, "\n- `%s`: no Permission Rule covers it", d.text())
		}
	}
	return b.String()
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
