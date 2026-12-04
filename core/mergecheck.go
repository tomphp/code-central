package core

import (
	"context"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/core/foundation"
	"github.com/tomoram/code-central/store"
)

// SetMergeCheck is the human's set_merge_check: whether the Project's
// Factories run the Check Command on a real merge's tree before they
// advance a Base. Like the Project's other settings it adds no Move, Edit
// or Comment.
func (c *Core) SetMergeCheck(ctx context.Context, key string, in api.SetMergeCheckInput) (api.Written[api.ProjectView], error) {
	if err := foundation.HumanOnly(ctx, "set_merge_check"); err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	var before, after api.ProjectView
	err := c.store.Update(func(w store.Writer) error {
		if err := foundation.Writable(w, key); err != nil {
			return err
		}
		p, _ := w.Project(key)
		before = c.projectView(p)
		if p.MergeCheck == in.On {
			after = before
			return nil
		}
		p.MergeCheck = in.On
		after = c.projectView(p)
		return w.PutProject(p)
	})
	if err != nil {
		return api.Written[api.ProjectView]{}, err
	}
	return acknowledgeProject(before, after, in.Full, c.now())
}
