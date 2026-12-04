package client

import (
	"context"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/ops"
)

// SetMergeCheck is the human's set_merge_check.
func (c *Client) SetMergeCheck(ctx context.Context, key string, in api.SetMergeCheckInput) (api.Written[api.ProjectView], error) {
	return written(ctx, c, ops.SetMergeCheck, key, in, in.Full)
}
