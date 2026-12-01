package factory

import (
	"bytes"
	"cmp"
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

// denialsOf is the calls out's turn, run in the worktree dir, had denied,
// with the Permission Rules that allow them: one for each rule, and one
// for each distinct call no rule covers. None for a Harness with no
// denial list.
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
		k := r.String()
		if !ok {
			k = "\x00" + call.text()
		}
		if !seen[k] {
			seen[k] = true
			calls = append(calls, call)
		}
	}
	return calls
}

// postDenials posts a Round asking the human about the Permission Rule of
// each call t's turn had denied that one covers, having commented on the
// calls none covers, and saves it so the answers can be read. It reports
// whether it posted the Round.
func (f *factory) postDenials(ctx context.Context, t *turn, calls []deniedCall) bool {
	c := t.claim
	covered := slices.DeleteFunc(slices.Clone(calls), func(d deniedCall) bool { return !d.covered })
	if len(covered) < len(calls) {
		f.commentDenials(ctx, t, slices.DeleteFunc(slices.Clone(calls), deniedCall.isCovered))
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
	body += ":\n" + denialList(calls)
	if _, err := f.client.Comment(ctx, f.project, api.CommentInput{Ticket: api.Ref(c.Ticket), Body: body}); err != nil {
		f.claimf(c, "%s: comment: %v", c.Ticket, err)
	}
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

// takeDenialAnswers reads the answers to c's Round about denied calls,
// if res is that Round: a Permission Rule allowed joins the Claim's
// allowed rules and is saved, and one allowed for the Project joins its
// Permissions too. It returns the Claim as it now is and a note for the
// agent on what was decided; res isn't that Round, it changes nothing.
func (f *factory) takeDenialAnswers(ctx context.Context, c claim, res api.PickUpAnswersResult) (claim, string) {
	if c.Denials == nil || c.Denials.Round != res.Round.Number {
		return c, ""
	}
	var allowed []string
	var b strings.Builder
	b.WriteString("This Round was code-central-factory asking the human about calls that were denied you. What they decided:\n")
	for i, q := range res.Round.Questions {
		if i >= len(c.Denials.Rules) {
			break
		}
		def := c.Denials.Rules[i]
		answer := strings.TrimSpace(q.Answer)
		rest, allow := cutWord(answer, "allow")
		rest, project := cutForProject(rest)
		switch {
		case q.Status != domain.QuestionAnswered:
			fmt.Fprintf(&b, "\n- `%s`: not allowed (no answer).", def)
		case allow:
			r, err := domain.ParsePermissionRule(cmp.Or(rest, def))
			if err != nil {
				fmt.Fprintf(&b, "\n- `%s`: not allowed: %v.", def, err)
				break
			}
			allowed = append(allowed, r.String())
			scope := "for the rest of this Claim"
			if project {
				scope = f.allowForProject(ctx, c, r)
			}
			if rest == "" {
				fmt.Fprintf(&b, "\n- `%s`: allowed %s. Try it again.", def, scope)
			} else {
				fmt.Fprintf(&b, "\n- `%s`: allowed as `%s`, %s.", def, r, scope)
			}
		default:
			if why, deny := cutWord(answer, "deny"); deny {
				fmt.Fprintf(&b, "\n- `%s`: denied: %s. Don't try it again; find another way or explain in a Round.", def, cmp.Or(why, "no reason given"))
			} else {
				fmt.Fprintf(&b, "\n- `%s`: not allowed; the human said: %s", def, q.Answer)
			}
		}
	}
	err := f.updateClaim(c.ClaimID, func(held *claim) {
		for _, p := range allowed {
			if !slices.Contains(held.Allowed, p) {
				held.Allowed = append(held.Allowed, p)
			}
		}
		held.Denials = nil
		c = *held
		c.Allowed = slices.Clone(held.Allowed)
	})
	if err != nil {
		f.claimf(c, "%s: can't write the state file: %v", c.Ticket, err)
	}
	return c, b.String()
}

// allowForProject adds r to the Project's allow list and says for how
// long it is allowed: for the rest of c alone when the Project couldn't
// take it, which a comment on the Ticket tells the human.
func (f *factory) allowForProject(ctx context.Context, c claim, r domain.PermissionRule) string {
	_, err := f.client.AllowPermissionRule(ctx, f.project, api.AllowPermissionRuleInput{Rule: r.String()})
	if err == nil {
		return "for every Claim in this Project"
	}
	f.claimf(c, "%s: allow_permission_rule %s: %v", c.Ticket, r, err)
	body := fmt.Sprintf("code-central-factory: the human allowed `%s` for every Claim in this Project, but it couldn't be added to the Project's Permissions (%v). It is allowed for the rest of this Claim only: to allow it from now on, add it to the allow list in Project Options → Permissions.", r, err)
	if _, err := f.client.Comment(ctx, f.project, api.CommentInput{Ticket: api.Ref(c.Ticket), Body: body}); err != nil {
		f.claimf(c, "%s: comment: %v", c.Ticket, err)
	}
	return "for the rest of this Claim (it couldn't be added to the Project)"
}

// cutWord is s after its first word, if that is word in any case.
func cutWord(s, word string) (string, bool) {
	first, rest, _ := strings.Cut(s, " ")
	if !strings.EqualFold(first, word) {
		return s, false
	}
	return strings.TrimSpace(rest), true
}

// cutForProject is s after a leading "for project", in any case.
func cutForProject(s string) (string, bool) {
	if rest, ok := cutWord(s, "for"); ok {
		if rest, ok := cutWord(rest, "project"); ok {
			return rest, true
		}
	}
	return s, false
}

func shorten(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n-1]) + "…"
	}
	return s
}
