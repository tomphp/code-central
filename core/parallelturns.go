package core

import (
	"context"
	"fmt"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/domain"
	"github.com/tomoram/code-central/store"
)

// SetParallelTurns is the human's set_parallel_turns: the most Claim Turns
// each of the Project's Factories runs at once. Like the Project's other
// settings it adds no Move, Edit or Comment.
func (c *Core) SetParallelTurns(ctx context.Context, key string, in api.SetParallelTurnsInput) (api.Written[api.ProjectView], error) {
	if err := foundation.HumanOnly(ctx, "set_parallel_turns"); err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	if in.ParallelTurns < domain.MinParallelTurns || in.ParallelTurns > domain.MaxParallelTurns {
		return api.Written[api.ProjectView]{}, &api.Error{Code: api.Invalid, Field: "parallel_turns",
			Message: fmt.Sprintf("Parallel Turns is %d, outside the range", in.ParallelTurns),
			Fix:     fmt.Sprintf("give a whole number from %d to %d", domain.MinParallelTurns, domain.MaxParallelTurns)}
	}
	var before, after api.ProjectView
	err := c.store.Update(func(w store.Writer) error {
		if err := foundation.Writable(w, key); err != nil {
			return err
		}
		p, _ := w.Project(key)
		before = c.projectView(p)
		if p.ParallelTurnsOrDefault() == in.ParallelTurns {
			after = before
			return nil
		}
		p.ParallelTurns = in.ParallelTurns
		after = c.projectView(p)
		return w.PutProject(p)
	})
	if err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	return acknowledgeProject(before, after, in.Full, c.now())
}
