// Review detection: whether a Turn ran the code-review agent or skill.

package copilot

import (
	"encoding/json"

	"github.com/tomoram/code-central/factory/harness"
)

// calledReview reports whether a tool call runs code review: the task tool
// starting the code-review agent, or the skill tool running the
// code-review skill.
func calledReview(tool string, arguments json.RawMessage) bool {
	var in struct {
		AgentType string `json:"agent_type"`
		Skill     string `json:"skill"`
	}
	if json.Unmarshal(arguments, &in) != nil {
		return false
	}
	switch tool {
	case "task":
		return in.AgentType == "code-review"
	case "skill":
		return harness.IsReviewSkill(in.Skill)
	}
	return false
}
