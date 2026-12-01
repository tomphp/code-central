package core

import (
	"context"
	"errors"
	"slices"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// Permissions (Spec code-central-1357): the Permission Rules every Turn
// of the Project's Factories runs under. The human sets them whole; the
// Factory adds one allow rule at a time on the human's say-so in a denial
// Round. Like the Project's other settings neither adds a Move, Edit or
// Comment.

// SetPermissions is the human's set_permissions: both lists whole, or
// use_defaults to clear the saved ones.
func (c *Core) SetPermissions(ctx context.Context, key string, in api.SetPermissionsInput) (api.Written[api.ProjectView], error) {
	if err := foundation.HumanOnly(ctx, "set_permissions"); err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	var saved *domain.Permissions
	if in.UseDefaults {
		if len(in.Allow) > 0 || len(in.Deny) > 0 {
			return api.Written[api.ProjectView]{}, api.InvalidField("use_defaults", "use_defaults clears the saved Permissions, so give no rules with it")
		}
	} else {
		p, err := domain.ParsePermissions(in.Allow, in.Deny)
		var bad *domain.PermissionRuleError
		if errors.As(err, &bad) {
			return api.Written[api.ProjectView]{}, api.InvalidField(bad.List, "%s", bad.Error())
		}
		saved = &p
	}
	return c.writePermissions(key, in.Full, func(domain.Project) *domain.Permissions { return saved })
}

// AllowPermissionRule is the Factory's allow_permission_rule: rule joins
// the end of the Project's allow list, the defaults' when none are saved.
// A rule already allowed changes nothing.
func (c *Core) AllowPermissionRule(_ context.Context, key string, in api.AllowPermissionRuleInput) (api.Written[api.ProjectView], error) {
	rule, err := domain.ParsePermissionRule(in.Rule)
	if err != nil {
		return api.Written[api.ProjectView]{}, api.InvalidField("rule", "%s", err.Error())
	}
	return c.writePermissions(key, in.Full, func(p domain.Project) *domain.Permissions {
		applying := p.PermissionsOrDefault()
		if slices.Contains(applying.Allow, rule) {
			return p.Permissions
		}
		allowing := applying.Allowing(rule)
		return &allowing
	})
}

// writePermissions saves the Permissions next gives for the Project,
// writing nothing when they are the ones saved.
func (c *Core) writePermissions(key string, full bool, next func(domain.Project) *domain.Permissions) (api.Written[api.ProjectView], error) {
	var before, after api.ProjectView
	err := c.store.Update(func(w store.Writer) error {
		if err := foundation.Writable(w, key); err != nil {
			return err
		}
		p, _ := w.Project(key)
		before = c.projectView(p)
		saved := next(p)
		if samePermissions(p.Permissions, saved) {
			after = before
			return nil
		}
		p.Permissions = saved
		after = c.projectView(p)
		return w.PutProject(p)
	})
	if err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	return acknowledgeProject(before, after, full, c.now())
}

func samePermissions(a, b *domain.Permissions) bool {
	if a == nil || b == nil {
		return a == b
	}
	return a.Equal(*b)
}

func permissionsView(p domain.Project) api.PermissionsView {
	applying := p.PermissionsOrDefault()
	return api.PermissionsView{Allow: domain.RuleTexts(applying.Allow), Deny: domain.RuleTexts(applying.Deny), Defaults: p.Permissions == nil}
}
