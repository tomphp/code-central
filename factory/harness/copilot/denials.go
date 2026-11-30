// Denials: the calls copilot -p denied, and the --allow-tool rules that
// allow them (docs/research/copilot-cli.md).

package copilot

import (
	"encoding/json"
	"strings"

	"github.com/tomoram/code-central/factory/harness"
)

// deniedCode is the error code of a tool.execution_complete for a call no
// --allow-tool allowed.
const deniedCode = "denied"

type denialRules struct{}

// Denials is how copilot's denied calls become --allow-tool rules.
func (*Harness) Denials() harness.DenialRules { return denialRules{} }

// Rule is the --allow-tool rule that allows the call: a shell command by
// its first word, an MCP server's tool, a file write, and any other tool
// by name.
func (denialRules) Rule(d harness.Denial) string {
	switch {
	case d.Tool == "bash":
		var in struct {
			Command string `json:"command"`
		}
		_ = json.Unmarshal(d.Input, &in)
		if words := strings.Fields(in.Command); len(words) > 0 {
			return "shell(" + words[0] + ":*)"
		}
		return "shell"
	case d.MCPServer != "":
		return d.MCPServer + "(" + strings.TrimPrefix(d.Tool, d.MCPServer+"-") + ")"
	case d.Tool == "edit" || d.Tool == "create":
		return "write"
	}
	return d.Tool
}

func (denialRules) RuleName() string    { return "--allow-tool rule" }
func (denialRules) RuleExample() string { return "shell(npm:*)" }
