// Model Aliases (ADR 0079): Copilot doesn't know Claude Code's aliases,
// so the Harness turns them into Copilot's own model IDs.

package copilot

import "github.com/tomoram/code-central/factory/harness"

// modelIDs is Copilot's model ID for each alias, kept current by hand
// (docs/research/copilot-cli.md, fact 13).
var modelIDs = map[string]string{
	"opus":   "claude-opus-5.5",
	"sonnet": "claude-sonnet-5.5",
	"haiku":  "claude-haiku-5.5",
}

var (
	aliases = []string{"opus", "sonnet", "haiku"}
	efforts = []string{"low", "medium", "high", "xhigh", "max"}
)

// modelID is copilot's ID for model: an alias is translated, anything
// else passes through.
func modelID(model string) string {
	if id, ok := modelIDs[model]; ok {
		return id
	}
	return model
}

// Discover reports the aliases and effort levels the Harness holds,
// warning that copilot has no command to find more.
func (*Harness) Discover(_ string, warnf func(string, ...any)) harness.Accepts {
	warnf("warning: copilot can't list its models or effort levels, so only the aliases opus, sonnet and haiku and the effort levels low to max are offered")
	return harness.Accepts{Efforts: efforts, Aliases: aliases}
}
