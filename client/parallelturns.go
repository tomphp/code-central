package client

import (
	"context"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/ops"
)

// SetParallelTurns is the human's set_parallel_turns.
func (c *Client) SetParallelTurns(ctx context.Context, key string, in api.SetParallelTurnsInput) (api.Written[api.ProjectView], error) {
	return written(ctx, c, ops.SetParallelTurns, key, in, in.Full)
}
