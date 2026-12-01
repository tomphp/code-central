// A Turn's token usage: the file --usage-output-file has copilot write
// when a run ends (docs/research/copilot-cli.md, fact 5), as Usage.

package copilot

import (
	"encoding/json"
	"os"
	"slices"
	"time"

	"github.com/tomoram/code-central/api"
	"github.com/tomoram/code-central/factory/harness"
)

// usageFileName is the file in a session's folder that copilot writes its
// token usage to.
const usageFileName = "usage.json"

// usageFile is the part of the usage file the Harness reads.
type usageFile struct {
	ModelMetrics map[string]modelMetric `json:"modelMetrics"`
	AgentMetrics map[string]struct {
		ModelMetrics map[string]modelMetric `json:"modelMetrics"`
	} `json:"agentMetrics"`
}

// modelMetric is one model's tokens; Usage is nil when the file has none.
type modelMetric struct {
	Usage *struct {
		InputTokens      int `json:"inputTokens"`
		OutputTokens     int `json:"outputTokens"`
		CacheReadTokens  int `json:"cacheReadTokens"`
		CacheWriteTokens int `json:"cacheWriteTokens"`
	} `json:"usage"`
}

// mainAgent is the agent copilot names the Turn's own session.
const mainAgent = "main"

// postUsage tells t of the tokens copilot wrote to path, one response per
// agent and model, at now. A model whose tokens the file doesn't hold, or
// a file that is missing or unreadable, posts nothing: no figure is
// recorded as zero.
func postUsage(path string, t harness.Turn, now time.Time) {
	b, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var f usageFile
	if json.Unmarshal(b, &f) != nil {
		return
	}
	if len(f.AgentMetrics) == 0 {
		postModels(t, now, mainAgent, f.ModelMetrics)
		return
	}
	agents := make([]string, 0, len(f.AgentMetrics))
	for agent := range f.AgentMetrics {
		agents = append(agents, agent)
	}
	slices.Sort(agents)
	for _, agent := range agents {
		postModels(t, now, agent, f.AgentMetrics[agent].ModelMetrics)
	}
}

func postModels(t harness.Turn, now time.Time, agent string, models map[string]modelMetric) {
	names := make([]string, 0, len(models))
	for model := range models {
		names = append(names, model)
	}
	slices.Sort(names)
	for _, model := range names {
		u := models[model].Usage
		if u == nil {
			continue
		}
		r := api.UsageResponse{Time: now, Kind: t.UsageKind, Model: model, Tokens: api.Tokens{
			InputTokens:      max(u.InputTokens-u.CacheReadTokens-u.CacheWriteTokens, 0),
			CacheReadTokens:  u.CacheReadTokens,
			CacheWriteTokens: u.CacheWriteTokens,
			OutputTokens:     u.OutputTokens,
		}}
		if agent != mainAgent {
			r.Agent, r.AgentType, r.Kind = agent, agent, subagentKind(agent)
		}
		t.OnUsage(r)
	}
}

// subagentKind is the kind of session an agent other than the main one
// is: a review for the code-review agent, else a subagent.
func subagentKind(agent string) string {
	if agent == "code-review" {
		return "review"
	}
	return "subagent"
}
