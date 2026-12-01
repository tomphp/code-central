// Review detection: whether a Turn ran the code-review skill.

package claude

import (
	"encoding/json"

	"github.com/tomoram/code-central/factory/harness"
)

// calledReview reports whether a tool call is the Skill tool running the
// code-review skill.
func calledReview(tool string, input json.RawMessage) bool {
	if tool != "Skill" {
		return false
	}
	var in struct {
		Skill string `json:"skill"`
	}
	if json.Unmarshal(input, &in) != nil {
		return false
	}
	return harness.IsReviewSkill(in.Skill)
}
