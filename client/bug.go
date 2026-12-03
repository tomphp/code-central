package client

import (
	"context"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/ops"
)

// SubmitBug is submit_bug.
func (c *Client) SubmitBug(ctx context.Context, key string, in api.SubmitBugInput) (api.Written[api.TicketView], error) {
	return written(ctx, c, ops.SubmitBug, key, in, in.Full)
}
