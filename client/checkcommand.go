package client

import (
	"context"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/ops"
)

// SetCheckCommand is the human's set_check_command.
func (c *Client) SetCheckCommand(ctx context.Context, key string, in api.SetCheckCommandInput) (api.Written[api.ProjectView], error) {
	return written(ctx, c, ops.SetCheckCommand, key, in, in.Full)
}
