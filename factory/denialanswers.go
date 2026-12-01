package factory

import (
	"cmp"
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/domain"
)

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
		r, note := f.takeDenialAnswer(ctx, c, c.Denials.Rules[i], q)
		if r != "" {
			allowed = append(allowed, r)
		}
		b.WriteString("\n- " + note)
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

// takeDenialAnswer reads q's answer about the denied call whose
// Permission Rule is def. It returns the rule it allows, "" for none, and
// a note for the agent on what was decided.
func (f *factory) takeDenialAnswer(ctx context.Context, c claim, def string, q api.QuestionView) (string, string) {
	answer := strings.TrimSpace(q.Answer)
	rest, allow := cutWord(answer, "allow")
	rest, project := cutForProject(rest)
	switch {
	case q.Status != domain.QuestionAnswered:
		return "", fmt.Sprintf("`%s`: not allowed (no answer).", def)
	case allow:
		r, err := domain.ParsePermissionRule(cmp.Or(rest, def))
		if err != nil {
			return "", fmt.Sprintf("`%s`: not allowed: %v.", def, err)
		}
		scope := "for the rest of this Claim"
		if project {
			scope = f.allowForProject(ctx, c, r)
		}
		if rest == "" {
			return r.String(), fmt.Sprintf("`%s`: allowed %s. Try it again.", def, scope)
		}
		return r.String(), fmt.Sprintf("`%s`: allowed as `%s`, %s.", def, r, scope)
	}
	if why, deny := cutWord(answer, "deny"); deny {
		return "", fmt.Sprintf("`%s`: denied: %s. Don't try it again; find another way or explain in a Round.", def, cmp.Or(why, "no reason given"))
	}
	return "", fmt.Sprintf("`%s`: not allowed; the human said: %s", def, q.Answer)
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
	f.comment(ctx, c, fmt.Sprintf("code-central-factory: the human allowed `%s` for every Claim in this Project, but it couldn't be added to the Project's Permissions (%v). It is allowed for the rest of this Claim only: to allow it from now on, add it to the allow list in Project Options → Permissions.", r, err))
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
