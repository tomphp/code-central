package client

import (
	"context"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/ops"
)

// SetPermissions is the human's set_permissions.
func (c *Client) SetPermissions(ctx context.Context, key string, in api.SetPermissionsInput) (api.Written[api.ProjectView], error) {
	return written(ctx, c, ops.SetPermissions, key, in, in.Full)
}

// AllowPermissionRule is the Factory's allow_permission_rule.
func (c *Client) AllowPermissionRule(ctx context.Context, key string, in api.AllowPermissionRuleInput) (api.Written[api.ProjectView], error) {
	return written(ctx, c, ops.AllowPermissionRule, key, in, in.Full)
}
